import { Link } from "@tanstack/react-router"
import { Plus } from "lucide-react"
import { useEffect, useMemo, useRef, useState } from "react"
import { useTranslation } from "react-i18next"

import { Button } from "@/components/ui/button"
import type { Plan } from "@/lib/api/plan"
import {
  cellShortName,
  keptKey,
  latestTurnChanges,
  reviewSet,
} from "@/lib/assistant/cells"
import { type Step, stepsForTurns } from "@/lib/assistant/steps"
import { buildTranscript } from "@/lib/assistant/transcript"
import type {
  Change,
  ChatFocus,
  ConversationChange,
} from "@/lib/domain/assistantEvents"
import {
  useAssistantStream,
  useConversation,
  useConversations,
  useUndoChange,
} from "@/lib/queries/ai"
import {
  assistantStream,
  useAssistantStreamState,
} from "@/lib/stores/assistant-stream"

import { Composer } from "./Composer"
import type { CellsContext } from "./ChangeLine"
import { ConversationHistory } from "./ConversationHistory"
import { EmptyState } from "./EmptyState"
import { LiveRegion } from "./LiveRegion"
import { MessageList } from "./MessageList"
import { PanelShell } from "./PanelShell"
import { StatusLine } from "./StatusLine"
import { FollowUpChips, SuggestionChips } from "./SuggestionChips"
import { UnlockCard } from "./UnlockCard"
import { useStickToBottom } from "./use-stick-to-bottom"

interface AssistantPanelProps {
  open: boolean
  /** Below 768 px the panel is a bottom sheet. */
  phone: boolean
  /** The meal or day the panel was opened from, with its label; null for
   *  the whole week (D18). Each turn sends it. */
  focus?: { value: ChatFocus; label: string } | null
  /** Back to the whole week. */
  onClearFocus?: () => void
  /** An AI provider is configured. */
  enabled: boolean
  /** The settings are still loading: the provider is not known yet. */
  loading?: boolean
  plan: Plan
  onClose: () => void
}

/**
 * The assistant on `/plan` (UX §5.6): transcript, status line, suggestion
 * chips for an empty conversation and the composer. Each turn sends the
 * window the board shows; conversations are not bound to windows (D19).
 */
const NO_STEPS: Step[] = []

export function AssistantPanel({
  open,
  phone,
  focus = null,
  onClearFocus,
  enabled,
  loading,
  plan,
  onClose,
}: AssistantPanelProps) {
  const { t, i18n } = useTranslation()
  const chatStream = useAssistantStream()
  const stream = useAssistantStreamState()
  const activeConversationId = stream.conversationId
  const { data: conversation } = useConversation(activeConversationId)
  const undo = useUndoChange()
  const inputRef = useRef<HTMLTextAreaElement>(null)
  const transcriptRef = useRef<HTMLDivElement>(null)

  // A reload with the panel open (`?assistant=1`) picks the conversation up
  // where it was: the most recently updated one. Done once; opening the
  // panel later, or "New conversation", starts empty.
  // The list is only read while the panel is open and no conversation is
  // active yet.
  const { data: conversations } = useConversations(
    open && activeConversationId === null
  )
  const restored = useRef(!open)
  useEffect(() => {
    if (restored.current || !conversations) return
    restored.current = true
    if (assistantStream.get().conversationId !== null) return
    const latest = [...conversations.items].sort((a, b) =>
      b.updated_at.localeCompare(a.updated_at)
    )[0]
    if (latest) {
      assistantStream.setConversation(latest.id)
      assistantStream.markConversation(latest.id)
    }
  }, [conversations])

  // The aside has no focus trap to move focus in: put it in the composer.
  useEffect(() => {
    if (open && enabled && !phone) inputRef.current?.focus()
  }, [open, enabled, phone])

  // Once a stream completes, useAssistantStream has refetched the
  // conversation, so the final reply is already persisted. Keep the buffered
  // text only while streaming, or after a failed stream that may not be.
  const showStreamText =
    stream.text !== "" && (chatStream.isStreaming || chatStream.isError)

  const transcript = useMemo(
    () =>
      buildTranscript(
        conversation?.messages ?? [],
        conversation?.changes ?? []
      ),
    [conversation]
  )
  // Each stored user turn's steps, for its Details.
  const turnSteps = useMemo(
    () =>
      stepsForTurns(
        conversation?.messages ?? [],
        conversation?.steps,
        conversation?.changes
      ),
    [conversation]
  )
  // The live step list shows while the turn runs, and after one that died
  // (its running step reads "Stopped"); a finished turn shows Details.
  const liveSteps =
    chatStream.isStreaming || stream.errored ? stream.steps : NO_STEPS
  const userCount = (conversation?.messages ?? []).filter(
    (m) => m.role === "user"
  ).length
  // The just-sent message shows until the refetched conversation holds it.
  const pendingUser =
    stream.pendingUser && userCount <= stream.pendingUser.userCount
      ? stream.pendingUser.text
      : null
  // Changes of the turn in flight until the refetched conversation holds them.
  const liveChanges = useMemo(() => {
    const held = new Set((conversation?.changes ?? []).map((c) => c.id))
    return stream.changes.filter((c) => !held.has(c.id))
  }, [conversation, stream.changes])
  // The board marks the cells of the latest plan-changing turn until they
  // are kept or undone; only for the conversation that made them (a
  // conversation opened from the history shows no marks).
  const marked =
    activeConversationId !== null &&
    stream.markedConversation === activeConversationId
  const review = useMemo(
    () =>
      marked
        ? reviewSet(transcript, liveChanges, stream.kept, {
            lines: stream.lineStates,
            groups: stream.groupStates,
          })
        : new Map(),
    [
      marked,
      transcript,
      liveChanges,
      stream.kept,
      stream.lineStates,
      stream.groupStates,
    ]
  )
  // The latest plan-changing turn's changes: only they offer Keep.
  const latestIds = useMemo(
    () => new Set(latestTurnChanges(transcript, liveChanges).map((c) => c.id)),
    [transcript, liveChanges]
  )
  const slotKeys = useMemo(
    () => new Map(plan.slots.map((s) => [s.id, s.name_key])),
    [plan.slots]
  )
  const latestChangeId = stream.changes.at(-1)?.id ?? null
  // A one-off message is tied to the change that was newest when it was set,
  // so the next applied change is announced again; `seq` re-reads a repeat.
  const [announceState, setAnnounceState] = useState<{
    text: string
    changeId: number | null
    seq: number
  } | null>(null)
  const announce =
    announceState && announceState.changeId === latestChangeId
      ? announceState
      : null
  const setAnnounce = (text: string) =>
    setAnnounceState((prev) => ({
      text,
      changeId: latestChangeId,
      seq: (prev?.seq ?? 0) + 1,
    }))
  const cellsContext: CellsContext = {
    window: plan.window,
    slotKeys,
    groupStates: stream.groupStates,
    keepable: (changeId, key) =>
      latestIds.has(changeId) && review.get(key)?.changeId === changeId,
    onJump: (cell) => assistantStream.requestFocus(cell.key),
    onKeep: (changeId, group) =>
      assistantStream.keep(group.cells.map((c) => keptKey(c.key, changeId))),
    onUndoGroup: (changeId, group) =>
      undo.mutate(
        {
          id: changeId,
          cells: group.cells.map((c) => ({ key: c.key, group: c.group })),
        },
        {
          onSuccess: () => {
            const first = group.cells[0]
            const ctx = { t, i18n }
            const before = first.before.foods[0]?.name
            setAnnounce(
              before
                ? t("assistant.cell.undone_live", {
                    cell: cellShortName(first, ctx),
                    before,
                  })
                : t("assistant.cell.undone_live_empty", {
                    cell: cellShortName(first, ctx),
                  })
            )
          },
        }
      ),
  }
  useEffect(() => {
    assistantStream.setReview(review)
  }, [review])
  useEffect(() => () => assistantStream.setReview(new Map()), [])
  // Failed calls of the turn in flight, until the conversation holds them.
  const liveFailures = useMemo(() => {
    const held = new Set(
      transcript.turns.flatMap((t) => t.failures.map((f) => f.id))
    )
    return stream.failures.filter((f) => !held.has(f.id))
  }, [transcript, stream.failures])
  // The unlock the assistant is waiting on: the one streamed this turn, else
  // the stored preview nobody has answered yet (after a reload).
  const unlockRequest =
    stream.unlockRequest ??
    (chatStream.isStreaming ? null : transcript.pendingUnlock)
  const empty =
    transcript.turns.length === 0 &&
    transcript.rest.length === 0 &&
    liveChanges.length === 0 &&
    liveFailures.length === 0 &&
    !showStreamText &&
    pendingUser === null &&
    stream.sendError === null &&
    !chatStream.isStreaming

  // A window that is over has nothing to change (the board's `readOnly`).
  const readOnly = plan.window.end < plan.window.today
  // Next requests once a reply is finished: the last turn is the
  // assistant's, nothing is in flight and no unlock waits.
  const showFollowUps =
    enabled &&
    !empty &&
    transcript.turns.at(-1)?.message.role === "assistant" &&
    transcript.turns.at(-1)?.text !== "" &&
    transcript.rest.length === 0 &&
    liveChanges.length === 0 &&
    liveFailures.length === 0 &&
    !showStreamText &&
    pendingUser === null &&
    stream.sendError === null &&
    !chatStream.isStreaming &&
    !chatStream.isError &&
    unlockRequest === null

  // Follow new content (lines, the unlock card, the reply) while the user
  // is at the bottom; scrolling up pauses it.
  const followKey = useMemo(
    () => [
      transcript,
      liveChanges,
      liveFailures,
      unlockRequest,
      stream.text,
      stream.status,
      stream.steps,
      chatStream.isStreaming,
      pendingUser,
      stream.sendError,
      showFollowUps,
    ],
    [
      transcript,
      liveChanges,
      liveFailures,
      unlockRequest,
      stream.text,
      stream.status,
      stream.steps,
      chatStream.isStreaming,
      pendingUser,
      stream.sendError,
      showFollowUps,
    ]
  )
  const onTranscriptScroll = useStickToBottom(
    transcriptRef,
    followKey,
    `${activeConversationId}|${open}`
  )

  function lineState(c: Change) {
    return (
      stream.lineStates[c.id] ??
      ((c as ConversationChange).undone_at ? ("undone" as const) : null)
    )
  }

  async function handleSubmit(text: string) {
    try {
      await chatStream.mutateAsync({
        conversationId: activeConversationId ?? undefined,
        start: plan.window.start,
        message: text,
        userCount,
        focus: focus?.value,
      })
    } catch {
      // `error` events are already in the transcript; a failure before
      // streaming is in the store (`sendError`) with a Retry. Keep the panel
      // usable.
    }
  }

  function retry() {
    const failed = stream.sendError
    if (!failed) return
    if (assistantStream.get().draft === failed.text)
      assistantStream.setDraft("")
    void handleSubmit(failed.text)
  }

  function handleNewConversation() {
    restored.current = true
    if (chatStream.isStreaming) chatStream.abort()
    assistantStream.setConversation(null)
    assistantStream.reset()
  }

  function pick(text: string) {
    assistantStream.setDraft(text)
    inputRef.current?.focus()
  }

  return (
    <PanelShell
      phone={phone}
      open={open}
      onClose={onClose}
      context={
        enabled && (
          <div
            data-testid="assistant-context"
            className="flex min-h-11 items-center gap-2 border-b border-line px-4 py-1.5 text-[13px] text-ink-muted"
          >
            <span className="shrink-0">{t("assistant.context.about")}</span>
            <span className="truncate rounded-full bg-accent/10 px-2.5 py-0.5 font-semibold text-accent">
              {focus ? focus.label : t("assistant.context.week")}
            </span>
            {focus && onClearFocus && (
              <Button
                type="button"
                variant="ghost"
                size="sm"
                onClick={onClearFocus}
                className="ml-auto h-7 shrink-0 px-1.5"
              >
                {t("assistant.context.whole_week")}
              </Button>
            )}
          </div>
        )
      }
      actions={
        enabled && (
          <div className="flex items-center gap-1 md:flex-wrap md:gap-2">
            <ConversationHistory />
            {activeConversationId !== null && (
              <Button
                type="button"
                variant="outline"
                size="sm"
                onClick={handleNewConversation}
                data-testid="assistant-new-conversation"
                aria-label={t("assistant.new_conversation")}
                className="h-11 max-md:w-11 max-md:px-0 md:pointer-fine:h-7"
              >
                <Plus className="size-4 md:mr-1.5" aria-hidden="true" />
                <span className="max-md:sr-only">
                  {t("assistant.new_conversation")}
                </span>
              </Button>
            )}
          </div>
        )
      }
    >
      <div
        ref={transcriptRef}
        onScroll={onTranscriptScroll}
        className="min-h-0 flex-1 space-y-3 overflow-y-auto px-4 py-3"
        data-testid="assistant-transcript"
      >
        {!enabled && !loading && (
          <p className="text-small text-ink-muted">
            {t("assistant.provider_missing")}{" "}
            <Link
              to="/settings/$section"
              params={{ section: "assistant" }}
              className="font-semibold text-accent underline-offset-4 hover:underline"
            >
              {t("assistant.provider_missing_link")}
            </Link>
          </p>
        )}
        <MessageList
          transcript={transcript}
          liveChanges={liveChanges}
          liveFailures={liveFailures}
          liveSteps={liveSteps}
          turnSteps={turnSteps}
          streamText={showStreamText ? stream.text : ""}
          streaming={chatStream.isStreaming}
          pendingUser={pendingUser}
          sendError={stream.sendError?.messageKey ?? null}
          onRetry={retry}
          lineState={lineState}
          onUndo={(id) => undo.mutate({ id })}
          cells={cellsContext}
          keepAll={{
            changeIds: new Set(
              [...review.values()]
                .map((c) => c.changeId)
                .filter((id) => latestIds.has(id))
            ),
            onKeepAll: () => {
              assistantStream.keep(
                [...review.values()].map((c) => keptKey(c.key, c.changeId))
              )
              setAnnounce(t("assistant.cell.kept_live"))
            },
          }}
        />
        {unlockRequest && (
          <UnlockCard
            request={unlockRequest}
            slots={plan.slots}
            disabled={chatStream.isStreaming}
            onConfirm={(text) => void handleSubmit(text)}
          />
        )}
        {enabled && empty && <EmptyState readOnly={readOnly} />}
        {enabled && empty && (
          <SuggestionChips plan={plan} onPick={pick} readOnly={readOnly} />
        )}
        {showFollowUps && (
          <FollowUpChips plan={plan} onPick={pick} readOnly={readOnly} />
        )}
      </div>
      <LiveRegion change={stream.changes.at(-1) ?? null} announce={announce} />
      <StatusLine
        streaming={chatStream.isStreaming}
        status={stream.status}
        failed={chatStream.isError || stream.errored}
      />
      <Composer
        streaming={chatStream.isStreaming}
        onSubmit={handleSubmit}
        onAbort={chatStream.abort}
        disabled={!enabled}
        inputRef={inputRef}
      />
    </PanelShell>
  )
}
