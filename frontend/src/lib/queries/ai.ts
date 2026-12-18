import {
  useMutation,
  useQueries,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query"
import { useCallback, useRef } from "react"
import { useTranslation } from "react-i18next"

import {
  deleteConversation,
  getConversation,
  listConversations,
  postChatStream,
  undoChange,
} from "../api/ai"
import { ApiError } from "../api/client"
import { firstUserText, toolFailed } from "../assistant/transcript"
import type {
  ChatEvent,
  ChatFocus,
  ChatRequest,
} from "../domain/assistantEvents"
import {
  assistantStream,
  type ChangeLineState,
} from "../stores/assistant-stream"

import { todayISO } from "@/lib/dates"
import { toastError } from "@/lib/toast"

import { aiKeys } from "./keys"
import { invalidatePlanViews, useUndoToast } from "./plan"

export function useConversations(enabled = true) {
  return useQuery({
    queryKey: aiKeys.conversations(),
    queryFn: () => listConversations(),
    staleTime: 15_000,
    enabled,
  })
}

export function useConversation(id: number | null) {
  return useQuery({
    queryKey: id != null ? aiKeys.conversation(id) : ["ai", "conversation", -1],
    queryFn: () => getConversation(id!),
    enabled: id != null,
  })
}

/** A short title per conversation: its first user message, truncated. The
 *  list endpoint carries no title, so each detail is read (and cached) while
 *  `enabled`; otherwise only what is cached shows. */
export function useConversationTitles(
  ids: number[],
  enabled: boolean
): Map<number, string> {
  const results = useQueries({
    queries: ids.map((id) => ({
      queryKey: aiKeys.conversation(id),
      queryFn: () => getConversation(id),
      staleTime: 60_000,
      enabled,
    })),
  })
  const titles = new Map<number, string>()
  results.forEach((r, i) => {
    const text = r.data ? firstUserText(r.data.messages) : ""
    if (text) titles.set(ids[i], text)
  })
  return titles
}

export function useDeleteConversation() {
  const qc = useQueryClient()
  const { t } = useTranslation()
  return useMutation({
    mutationFn: (id: number) => deleteConversation(id),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: aiKeys.all })
    },
    onError: (err) => toastError(err, t),
  })
}

/**
 * useAssistantStream owns the POST SSE reader lifetime. Calling .mutateAsync()
 * starts a fresh stream; the in-flight turn is mirrored into the
 * assistantStream store for low-overhead per-delta rendering. A `change`
 * event is appended to the store and invalidates the plan views (plan, Today,
 * shopping) once. The conversation query refetches when the stream ends.
 */
export interface AssistantStreamParams {
  conversationId?: number
  /** Start of the window the board shows. */
  start: string
  message: string
  /** User messages the loaded conversation holds now (optimistic bubble). */
  userCount?: number
  /** The meal or day the assistant was opened from (D18). */
  focus?: ChatFocus
}

export function useAssistantStream() {
  const qc = useQueryClient()
  const { t } = useTranslation()
  const offerUndo = useUndoToast()
  const controllerRef = useRef<AbortController | null>(null)

  /** After a turn that changed the plan: one toast whose Undo reverts the
   *  whole turn, newest change first (D18). */
  function offerTurnUndo() {
    const changes = assistantStream
      .get()
      .changes.filter((c) => c.recorded && c.undoable && c.id > 0)
    if (changes.length === 0) return
    const cells = new Set(
      changes.flatMap((c) =>
        c.cells ? c.cells.map((x) => x.key) : c.plate_ids.map(String)
      )
    )
    offerUndo(t("assistant.turn_changed", { count: cells.size }), () => {
      void (async () => {
        try {
          for (const c of [...changes].reverse()) {
            assistantStream.setLineState(c.id, "undoing")
            await undoChange(c.id)
            assistantStream.setLineState(c.id, "undone")
          }
        } catch (err) {
          toastError(err, t)
        } finally {
          await Promise.all([
            invalidatePlanViews(qc),
            qc.invalidateQueries({ queryKey: aiKeys.all }),
          ])
        }
      })()
    })
  }

  const abort = useCallback(() => {
    controllerRef.current?.abort()
    controllerRef.current = null
  }, [])

  const mutation = useMutation({
    mutationFn: async (params: AssistantStreamParams) => {
      controllerRef.current?.abort()
      const ac = new AbortController()
      controllerRef.current = ac

      // A new turn: the last turn's marks leave the board (D18).
      assistantStream.keepMarked()
      assistantStream.reset()
      assistantStream.setPendingUser({
        text: params.message,
        userCount: params.userCount ?? 0,
      })
      let started = false

      const req: ChatRequest = {
        conversation_id: params.conversationId,
        message: params.message,
        today: todayISO(),
        start: params.start,
        focus: params.focus,
      }

      try {
        for await (const evt of postChatStream(req, ac.signal)) {
          started = true
          handleEvent(evt, qc)
        }
        offerTurnUndo()
      } catch (err) {
        // Failed before anything streamed (network, 4xx, 5xx): keep the
        // message. A Stop is not an error.
        if (!started && !ac.signal.aborted) {
          assistantStream.setPendingUser(null)
          assistantStream.setSendError({
            text: params.message,
            messageKey:
              err instanceof ApiError ? err.messageKey : "error.network",
          })
          if (assistantStream.get().draft === "") {
            assistantStream.setDraft(params.message)
          }
        }
        // A Stop before the first event: the server may never have stored
        // the message, so give the text back to the composer.
        if (
          !started &&
          ac.signal.aborted &&
          assistantStream.get().draft === ""
        ) {
          assistantStream.setDraft(params.message)
        }
        throw err
      } finally {
        assistantStream.setStatus(null)
        assistantStream.stopRunning()
        if (controllerRef.current === ac) controllerRef.current = null
      }
      // The buffer is not reset here: the last turn's tool calls and change
      // lines stay visible until the next run starts.
    },
    // Also after an error or abort: the turn may have been stored, and a
    // conversation left stale would bring back an answered unlock preview.
    // A new conversation's first read starts at `conversation_ready`, while the
    // turn is still running. Invalidating alone would join that read when it is
    // still in flight (a query without data is not refetched) and keep its
    // pre-reply answer, so the final reply would never show. Cancel first, so
    // the refetch starts after the stream and reads the whole turn.
    onSettled: async () => {
      await qc.cancelQueries({ queryKey: aiKeys.all })
      await qc.invalidateQueries({ queryKey: aiKeys.all })
      // The refetched transcript holds the message now.
      assistantStream.setPendingUser(null)
    },
  })

  return {
    ...mutation,
    abort,
    isStreaming: mutation.isPending,
  }
}

/** Reverts one change. Maps the line state: 409 `change_stale` -> `stale`,
 *  `change_confirmed` -> `confirmed`,
 *  409 `change_undone` -> `undone`, 409 `change_not_undoable` ->
 *  `nothing_to_undo`; other errors toast. */
export interface UndoInput {
  id: number
  /** The groups to undo, as one cell key each and the group they are in;
   *  absent: the whole change. */
  cells?: { key: string; group: number }[]
}

export function useUndoChange() {
  const qc = useQueryClient()
  const { t } = useTranslation()
  // The line the call acts on: the change's, or the groups' for a cell undo.
  const mark = (input: UndoInput, state: ChangeLineState | null) => {
    if (!input.cells) {
      assistantStream.setLineState(input.id, state)
      return
    }
    for (const g of new Set(input.cells.map((c) => c.group)))
      assistantStream.setGroupState(input.id, g, state)
  }
  return useMutation({
    mutationFn: async (input: UndoInput) => {
      mark(input, "undoing")
      try {
        return await undoChange(
          input.id,
          input.cells?.map((c) => c.key)
        )
      } catch (err) {
        if (err instanceof ApiError && err.status === 409) {
          if (err.messageKey === "error.ai.change_stale") {
            mark(input, "stale")
            return null
          }
          if (err.messageKey === "error.ai.change_confirmed") {
            mark(input, "confirmed")
            void qc.invalidateQueries({ queryKey: aiKeys.all })
            return null
          }
          if (err.messageKey === "error.ai.change_not_undoable") {
            mark(input, "nothing_to_undo")
            return null
          }
          if (err.messageKey === "error.ai.change_undone") {
            // Undone elsewhere: the plan and the conversation moved on.
            mark(input, "undone")
            void invalidatePlanViews(qc)
            void qc.invalidateQueries({ queryKey: aiKeys.all })
            return null
          }
        }
        mark(input, null)
        throw err
      }
    },
    onSuccess: async (res, input) => {
      if (!res) return
      mark(input, "undone")
      await Promise.all([
        invalidatePlanViews(qc),
        qc.invalidateQueries({ queryKey: aiKeys.all }),
      ])
    },
    onError: (err) => toastError(err, t),
  })
}

function handleEvent(evt: ChatEvent, qc: ReturnType<typeof useQueryClient>) {
  switch (evt.type) {
    case "conversation_ready":
      assistantStream.setConversation(evt.data.conversation_id)
      assistantStream.markConversation(evt.data.conversation_id)
      return
    case "run_started":
      assistantStream.setRunId(evt.data.run_id)
      return
    case "message_start":
      assistantStream.resetText()
      return
    case "assistant_delta":
      assistantStream.appendText(evt.data.text)
      return
    case "tool_call_start":
    case "tool_call_delta":
      return
    case "tool_exec_start":
      assistantStream.setStatus(evt.data.name)
      assistantStream.startStep(evt.data.id, evt.data.name)
      return
    case "tool_exec_end":
      assistantStream.setStatus(null)
      assistantStream.endStep(
        evt.data.id,
        evt.data.status === "error",
        evt.data.step
      )
      return
    case "tool_result":
      if (toolFailed(evt.data.is_error, evt.data.output)) {
        assistantStream.addFailure({ id: evt.data.id, tool: evt.data.name })
      }
      return
    case "change":
      assistantStream.addChange(evt.data)
      void invalidatePlanViews(qc)
      return
    case "unlock_request":
      assistantStream.setUnlockRequest(evt.data)
      return
    case "done":
      assistantStream.setStatus(null)
      return
    case "error":
      assistantStream.setStatus(null)
      assistantStream.setErrored(true)
      assistantStream.stopRunning()
      return
  }
}
