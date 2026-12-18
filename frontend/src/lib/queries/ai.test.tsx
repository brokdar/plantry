import { QueryClient, QueryClientProvider } from "@tanstack/react-query"
import { act, renderHook, waitFor } from "@testing-library/react"
import React from "react"
import { beforeEach, describe, expect, it, vi } from "vitest"

import { ApiError } from "../api/client"
import { assistantStream } from "../stores/assistant-stream"

import { useAssistantStream, useUndoChange } from "./ai"
import { aiKeys, planKeys, todayKeys } from "./keys"

import "@/lib/i18n"
import { mockChange, mockChangeCell } from "@/test/fixtures"

const toastMock = vi.hoisted(() =>
  Object.assign(vi.fn(), { success: vi.fn(), error: vi.fn() })
)
vi.mock("@/lib/toast", () => ({ toast: toastMock, toastError: vi.fn() }))

function stringToReadable(s: string): ReadableStream<Uint8Array> {
  const enc = new TextEncoder()
  return new ReadableStream({
    start(controller) {
      controller.enqueue(enc.encode(s))
      controller.close()
    },
  })
}

function mockResponse(body: ReadableStream<Uint8Array>): Response {
  return new Response(body, {
    status: 200,
    headers: { "Content-Type": "text/event-stream" },
  })
}

const testStart = "2026-04-14"

function wrapper(qc: QueryClient) {
  return function Wrapper({ children }: { children: React.ReactNode }) {
    return <QueryClientProvider client={qc}>{children}</QueryClientProvider>
  }
}

describe("useAssistantStream", () => {
  beforeEach(() => {
    vi.restoreAllMocks()
    assistantStream.clear()
  })

  it("posts today and the window start with the message", async () => {
    vi.useFakeTimers({ toFake: ["Date"] })
    vi.setSystemTime(new Date(2026, 9, 26, 23, 30))
    try {
      const sse = `event: done\ndata: {"stop_reason":"end_turn","iteration_count":1}\n\n`
      const fetchMock = vi
        .fn()
        .mockResolvedValue(mockResponse(stringToReadable(sse)))
      vi.stubGlobal("fetch", fetchMock)

      const qc = new QueryClient({
        defaultOptions: { mutations: { retry: false } },
      })
      const { result } = renderHook(() => useAssistantStream(), {
        wrapper: wrapper(qc),
      })
      await act(async () => {
        await result.current.mutateAsync({
          message: "plan",
          start: "2026-10-31",
        })
      })

      expect(fetchMock).toHaveBeenCalledTimes(1)
      const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit]
      expect(url).toBe("/api/ai/chat")
      expect(JSON.parse(init.body as string)).toEqual({
        message: "plan",
        today: "2026-10-26",
        start: "2026-10-31",
      })
    } finally {
      vi.useRealTimers()
    }
  })

  it("shows the sent message at once and keeps it when the send fails before streaming", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        new Response(JSON.stringify({ message_key: "error.server" }), {
          status: 500,
        })
      )
    )
    const qc = new QueryClient({
      defaultOptions: { mutations: { retry: false } },
    })
    const { result } = renderHook(() => useAssistantStream(), {
      wrapper: wrapper(qc),
    })
    await act(async () => {
      await result.current
        .mutateAsync({ message: "plan my dinner", start: testStart })
        .catch(() => {})
    })
    const st = assistantStream.get()
    expect(st.pendingUser).toBeNull()
    expect(st.sendError).toEqual({
      text: "plan my dinner",
      messageKey: "error.server",
    })
    expect(st.draft).toBe("plan my dinner")
  })

  it("a network failure reads as a connection error", async () => {
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new TypeError("fail")))
    const qc = new QueryClient({
      defaultOptions: { mutations: { retry: false } },
    })
    const { result } = renderHook(() => useAssistantStream(), {
      wrapper: wrapper(qc),
    })
    await act(async () => {
      await result.current
        .mutateAsync({ message: "hi", start: testStart })
        .catch(() => {})
    })
    expect(assistantStream.get().sendError?.messageKey).toBe("error.network")
  })

  it("a Stop before streaming is not a send error", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(
        (_url: string, init: RequestInit) =>
          new Promise((_res, rej) => {
            init.signal?.addEventListener("abort", () =>
              rej(new DOMException("aborted", "AbortError"))
            )
          })
      )
    )
    const qc = new QueryClient({
      defaultOptions: { mutations: { retry: false } },
    })
    const { result } = renderHook(() => useAssistantStream(), {
      wrapper: wrapper(qc),
    })
    let p: Promise<unknown> = Promise.resolve()
    await act(async () => {
      p = result.current
        .mutateAsync({ message: "hi", start: testStart })
        .catch(() => {})
    })
    expect(assistantStream.get().pendingUser?.text).toBe("hi")
    await act(async () => {
      result.current.abort()
      await p
    })
    expect(assistantStream.get().sendError).toBeNull()
    // The text goes back to the composer: the server may never have stored it.
    expect(assistantStream.get().draft).toBe("hi")
  })

  it("routes deltas into assistantStream, not query cache", async () => {
    const sse =
      `event: message_start\ndata: {"model":"test"}\n\n` +
      `event: assistant_delta\ndata: {"text":"hi "}\n\n` +
      `event: assistant_delta\ndata: {"text":"there"}\n\n` +
      `event: done\ndata: {"stop_reason":"end_turn","iteration_count":1}\n\n`

    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(mockResponse(stringToReadable(sse)))
    )

    const qc = new QueryClient({
      defaultOptions: {
        queries: { retry: false },
        mutations: { retry: false },
      },
    })
    const { result } = renderHook(() => useAssistantStream(), {
      wrapper: wrapper(qc),
    })

    await act(async () => {
      await result.current.mutateAsync({ message: "hi", start: testStart })
    })

    // Buffer preserved after done so the UI can keep showing the last turn.
    expect(assistantStream.get().text).toBe("hi there")
    // No assistant_delta entries ever written to query cache.
    const all = qc.getQueryCache().findAll()
    expect(all.every((q) => !q.queryKey.includes("assistant_delta"))).toBe(true)
  })

  it("F1-AC2: a change event invalidates the plan views once and appends the change", async () => {
    const change = mockChange()
    const sse =
      `event: tool_exec_end\ndata: {"id":"tu_1","name":"apply_changes","status":"ok","duration_ms":5}\n\n` +
      `event: change\ndata: ${JSON.stringify(change)}\n\n` +
      `event: unlock_request\ndata: {"rows":[{"date":"2026-04-15","slot_id":3,"names":["Chili"]}]}\n\n` +
      `event: done\ndata: {"stop_reason":"end_turn","iteration_count":1}\n\n`

    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(mockResponse(stringToReadable(sse)))
    )

    const qc = new QueryClient({
      defaultOptions: {
        queries: { retry: false, staleTime: Infinity },
        mutations: { retry: false },
      },
    })
    const invalidateSpy = vi.spyOn(qc, "invalidateQueries")

    const { result } = renderHook(() => useAssistantStream(), {
      wrapper: wrapper(qc),
    })
    await act(async () => {
      await result.current.mutateAsync({ message: "plan", start: testStart })
    })

    const keys = invalidateSpy.mock.calls.map((c) => c[0]?.queryKey)
    expect(keys.filter((k) => k?.[0] === planKeys.all[0])).toEqual([
      planKeys.all,
    ])
    expect(keys).toContainEqual(todayKeys.all)
    expect(assistantStream.get().changes).toEqual([change])
    expect(assistantStream.get().unlockRequest?.rows[0].names).toEqual([
      "Chili",
    ])
  })

  it("D18: a turn that changed meals offers one Undo for the whole turn, and the next turn drops the marks", async () => {
    const first = mockChange({
      id: 5,
      cells: [mockChangeCell({ key: "2026-04-15|3" })],
    })
    const second = mockChange({
      id: 6,
      cells: [
        mockChangeCell({ key: "2026-04-15|3" }),
        mockChangeCell({ key: "2026-04-16|3" }),
      ],
    })
    const unsaved = mockChange({ id: 0, recorded: false })
    const sse =
      `event: change\ndata: ${JSON.stringify(first)}\n\n` +
      `event: change\ndata: ${JSON.stringify(second)}\n\n` +
      `event: change\ndata: ${JSON.stringify(unsaved)}\n\n` +
      `event: done\ndata: {"stop_reason":"end_turn","iteration_count":1}\n\n`
    const fetchMock = vi.fn((url: string) =>
      Promise.resolve(
        url.includes("/undo")
          ? new Response("{}", { status: 200 })
          : mockResponse(stringToReadable(sse))
      )
    )
    vi.stubGlobal("fetch", fetchMock)
    toastMock.mockClear()
    assistantStream.setReview(
      new Map([["2026-04-10|3", { ...mockChangeCell(), changeId: 2 }]])
    )

    const qc = new QueryClient({
      defaultOptions: { mutations: { retry: false } },
    })
    const { result } = renderHook(() => useAssistantStream(), {
      wrapper: wrapper(qc),
    })
    await act(async () => {
      await result.current.mutateAsync({ message: "plan", start: testStart })
    })

    // The last turn's mark was kept when this turn started.
    expect(assistantStream.get().kept.has("2026-04-10|3@2")).toBe(true)
    // Two cells changed: one toast, one Undo.
    expect(toastMock).toHaveBeenCalledTimes(1)
    const [message, options] = toastMock.mock.calls[0] as [
      string,
      { action: { onClick: () => void } },
    ]
    expect(message).toBe("The assistant changed 2 meals")
    act(() => options.action.onClick())
    await waitFor(() =>
      expect(
        fetchMock.mock.calls.map(([u]) => u).filter((u) => u.includes("/undo"))
      ).toEqual(["/api/ai/changes/6/undo", "/api/ai/changes/5/undo"])
    )
  })

  it("keeps every unrecorded change (id 0) as its own line", async () => {
    const lost = mockChange({ id: 0, recorded: false, undoable: false })
    const sse =
      `event: change\ndata: ${JSON.stringify(lost)}\n\n` +
      `event: change\ndata: ${JSON.stringify({ ...lost, tool: "unlock" })}\n\n` +
      `event: done\ndata: {"stop_reason":"end_turn","iteration_count":1}\n\n`
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(mockResponse(stringToReadable(sse)))
    )
    const qc = new QueryClient({
      defaultOptions: { mutations: { retry: false } },
    })
    const { result } = renderHook(() => useAssistantStream(), {
      wrapper: wrapper(qc),
    })
    await act(async () => {
      await result.current.mutateAsync({ message: "plan", start: testStart })
    })
    expect(assistantStream.get().changes.map((c) => c.tool)).toEqual([
      lost.tool,
      "unlock",
    ])
  })

  it("tool_exec_start sets the status line, tool_exec_end clears it", async () => {
    const sse =
      `event: tool_call_start\ndata: {"id":"tu_1","name":"get_plan"}\n\n` +
      `event: tool_exec_start\ndata: {"id":"tu_1","name":"get_plan"}\n\n`
    const enc = new TextEncoder()
    const readable = new ReadableStream<Uint8Array>({
      start(controller) {
        controller.enqueue(enc.encode(sse))
        controller.close()
      },
    })
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(mockResponse(readable)))
    const qc = new QueryClient({
      defaultOptions: {
        queries: { retry: false },
        mutations: { retry: false },
      },
    })
    const statuses: Array<string | null> = []
    const unsub = assistantStream.subscribe(() =>
      statuses.push(assistantStream.get().status)
    )
    const { result } = renderHook(() => useAssistantStream(), {
      wrapper: wrapper(qc),
    })
    await act(async () => {
      await result.current.mutateAsync({ message: "x", start: testStart })
    })
    unsub()
    expect(statuses).toContain("get_plan")
    expect(assistantStream.get().status).toBeNull()
  })

  it("builds the live step list from the stream and keeps the run id", async () => {
    const fact = {
      run_id: 77,
      seq: 3,
      tool_use_id: "tu_1",
      tool: "get_plan",
      kind: "read",
      text_key: "read_plan",
      params: { from: "2026-04-13", to: "2026-04-19" },
      status: "ok",
      duration_ms: 12,
    }
    const sse =
      `event: conversation_ready\ndata: {"conversation_id":4}\n\n` +
      `event: run_started\ndata: {"run_id":77}\n\n` +
      `event: tool_exec_start\ndata: {"id":"tu_1","name":"get_plan"}\n\n` +
      `event: tool_exec_end\ndata: ${JSON.stringify({ id: "tu_1", name: "get_plan", status: "ok", duration_ms: 12, step: fact })}\n\n` +
      `event: tool_exec_start\ndata: {"id":"tu_2","name":"apply_changes"}\n\n` +
      `event: tool_exec_end\ndata: {"id":"tu_2","name":"apply_changes","status":"error","duration_ms":3}\n\n` +
      `event: tool_exec_start\ndata: {"id":"tu_3","name":"find_foods"}\n\n`
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(mockResponse(stringToReadable(sse)))
    )
    const qc = new QueryClient({
      defaultOptions: { mutations: { retry: false } },
    })
    const { result } = renderHook(() => useAssistantStream(), {
      wrapper: wrapper(qc),
    })
    await act(async () => {
      await result.current.mutateAsync({ message: "x", start: testStart })
    })
    const { steps, runId, errored } = assistantStream.get()
    expect(runId).toBe(77)
    expect(errored).toBe(false)
    expect(steps.map((s) => [s.id, s.tool, s.phase])).toEqual([
      ["tu_1", "get_plan", "done"],
      ["tu_2", "apply_changes", "error"],
      // The stream ended with this one running: it reads as stopped.
      ["tu_3", "find_foods", "stopped"],
    ])
    expect(steps[0].fact?.text_key).toBe("read_plan")
    expect(steps[1].fact).toBeUndefined()
  })

  it("an error event marks the turn failed and stops the running step", async () => {
    const sse =
      `event: tool_exec_start\ndata: {"id":"tu_1","name":"apply_changes"}\n\n` +
      `event: error\ndata: {"message_key":"error.ai.stream_interrupted","message":"x"}\n\n`
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(mockResponse(stringToReadable(sse)))
    )
    const qc = new QueryClient({
      defaultOptions: { mutations: { retry: false } },
    })
    const { result } = renderHook(() => useAssistantStream(), {
      wrapper: wrapper(qc),
    })
    await act(async () => {
      await result.current.mutateAsync({ message: "x", start: testStart })
    })
    expect(assistantStream.get().errored).toBe(true)
    expect(assistantStream.get().steps[0].phase).toBe("stopped")

    // The next turn starts clean.
    assistantStream.reset()
    expect(assistantStream.get().errored).toBe(false)
    expect(assistantStream.get().steps).toEqual([])
  })

  it("invalidates the conversation when the turn fails", async () => {
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new Error("offline")))
    const qc = new QueryClient({
      defaultOptions: { mutations: { retry: false } },
    })
    const invalidateSpy = vi.spyOn(qc, "invalidateQueries")
    const { result } = renderHook(() => useAssistantStream(), {
      wrapper: wrapper(qc),
    })
    await act(async () => {
      await expect(
        result.current.mutateAsync({ message: "x", start: testStart })
      ).rejects.toThrow()
    })
    expect(invalidateSpy.mock.calls.map((c) => c[0]?.queryKey)).toContainEqual(
      aiKeys.all
    )
  })

  it("abort() cancels an in-flight stream", async () => {
    // Build a stream that closes (errors) when the fetch signal aborts, so
    // the reader's read() settles and the async generator terminates.
    const fetchSpy = vi.fn((_url: string, init?: RequestInit) => {
      const signal = init?.signal
      const readable = new ReadableStream<Uint8Array>({
        start(controller) {
          if (signal) {
            signal.addEventListener("abort", () => {
              controller.error(new DOMException("aborted", "AbortError"))
            })
          }
        },
      })
      return Promise.resolve(mockResponse(readable))
    })
    vi.stubGlobal("fetch", fetchSpy)

    const qc = new QueryClient({
      defaultOptions: {
        queries: { retry: false },
        mutations: { retry: false },
      },
    })
    const { result } = renderHook(() => useAssistantStream(), {
      wrapper: wrapper(qc),
    })

    let mutationPromise: Promise<unknown> | undefined
    act(() => {
      mutationPromise = result.current.mutateAsync({
        message: "x",
        start: testStart,
      })
    })
    await waitFor(() => expect(result.current.isStreaming).toBe(true))

    act(() => {
      result.current.abort()
    })

    await expect(mutationPromise).rejects.toBeDefined()
  })
})

describe("useUndoChange", () => {
  beforeEach(() => {
    vi.restoreAllMocks()
    assistantStream.clear()
  })

  function run(res: Response) {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(res))
    const qc = new QueryClient({
      defaultOptions: { mutations: { retry: false } },
    })
    const invalidateSpy = vi.spyOn(qc, "invalidateQueries")
    const hook = renderHook(() => useUndoChange(), { wrapper: wrapper(qc) })
    return { hook, invalidateSpy }
  }

  const json = (status: number, body: unknown) =>
    new Response(JSON.stringify(body), { status })

  it("undone: marks the line and invalidates the plan views", async () => {
    const { hook, invalidateSpy } = run(
      json(200, { plate_ids: [12], session_ids: [4] })
    )
    await act(async () => {
      await hook.result.current.mutateAsync({ id: 5 })
    })
    expect(assistantStream.get().lineStates[5]).toBe("undone")
    const keys = invalidateSpy.mock.calls.map((c) => c[0]?.queryKey)
    expect(keys).toContainEqual(planKeys.all)
  })

  it("F1-AC3: 409 change_stale maps to the line state stale", async () => {
    const { hook, invalidateSpy } = run(
      json(409, { message_key: "error.ai.change_stale", status: 409 })
    )
    await act(async () => {
      await hook.result.current.mutateAsync({ id: 5 })
    })
    expect(assistantStream.get().lineStates[5]).toBe("stale")
    expect(
      invalidateSpy.mock.calls.map((c) => c[0]?.queryKey)
    ).not.toContainEqual(planKeys.all)
  })

  it("cells: posts the keys and marks the group, not the line", async () => {
    const { hook } = run(
      json(200, { plate_ids: [12], session_ids: [], cells: ["2026-11-24|3"] })
    )
    await act(async () => {
      await hook.result.current.mutateAsync({
        id: 5,
        cells: [{ key: "2026-11-24|3", group: 1 }],
      })
    })
    const [, init] = vi.mocked(fetch).mock.calls[0]
    expect(JSON.parse(init?.body as string)).toEqual({
      cells: ["2026-11-24|3"],
    })
    expect(assistantStream.get().groupStates["5:1"]).toBe("undone")
    expect(assistantStream.get().lineStates[5]).toBeUndefined()
  })

  it("cells: a 409 change_stale marks only that group", async () => {
    const { hook } = run(
      json(409, { message_key: "error.ai.change_stale", status: 409 })
    )
    await act(async () => {
      await hook.result.current.mutateAsync({
        id: 5,
        cells: [{ key: "2026-11-24|3", group: 2 }],
      })
    })
    expect(assistantStream.get().groupStates["5:2"]).toBe("stale")
  })

  it("409 change_undone maps to the line state undone", async () => {
    const { hook } = run(
      json(409, { message_key: "error.ai.change_undone", status: 409 })
    )
    await act(async () => {
      await hook.result.current.mutateAsync({ id: 5 })
    })
    expect(assistantStream.get().lineStates[5]).toBe("undone")
  })

  it("409 change_not_undoable maps to the line state nothing_to_undo", async () => {
    const { hook, invalidateSpy } = run(
      json(409, { message_key: "error.ai.change_not_undoable", status: 409 })
    )
    await act(async () => {
      await hook.result.current.mutateAsync({ id: 5 })
    })
    expect(assistantStream.get().lineStates[5]).toBe("nothing_to_undo")
    expect(
      invalidateSpy.mock.calls.map((c) => c[0]?.queryKey)
    ).not.toContainEqual(planKeys.all)
  })

  it("other errors clear the line state and reject", async () => {
    const { hook } = run(
      json(404, { message_key: "error.not_found", status: 404 })
    )
    await act(async () => {
      await expect(
        hook.result.current.mutateAsync({ id: 5 })
      ).rejects.toBeInstanceOf(ApiError)
    })
    expect(assistantStream.get().lineStates[5]).toBeUndefined()
  })
})
