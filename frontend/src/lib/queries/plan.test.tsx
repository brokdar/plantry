import { QueryClient } from "@tanstack/react-query"
import { act, renderHook, waitFor } from "@testing-library/react"
import { beforeEach, describe, expect, it, vi } from "vitest"

import { ApiError } from "@/lib/api/client"
import { revertPlan } from "@/lib/api/meal"
import {
  mockPlan,
  mockRemovedBatch,
  mockReplanPreview,
  mockTodayByVerdict,
  mockNoIssues,
  noIssues,
} from "@/test/fixtures"
import { createHookWrapper, invalidatedBy } from "@/test/render"

vi.mock("@/lib/api/plan", async (orig) => ({
  // The issue codes the notice has copy for.
  ...(await orig<typeof import("@/lib/api/plan")>()),
  getPlan: vi.fn(),
  acceptIssue: vi.fn(),
  unacceptIssue: vi.fn(),
  clearPlan: vi.fn(),
  restorePlan: vi.fn(),
  getReplanPreview: vi.fn(),
  replan: vi.fn(),
}))
vi.mock("@/lib/api/meal", () => ({
  revertPlan: vi.fn(),
}))
vi.mock("@/lib/api/plates", () => ({
  confirmPlate: vi.fn(),
  unlockPlate: vi.fn(),
}))
vi.mock("@/lib/api/sessions", () => ({
  confirmSession: vi.fn(),
  unlockSession: vi.fn(),
}))
const navigateMock = vi.hoisted(() => vi.fn())
vi.mock("@tanstack/react-router", () => ({ useNavigate: () => navigateMock }))
vi.mock("@/lib/api/availability", () => ({
  getAvailabilityRange: vi.fn(),
  setAvailabilityOverride: vi.fn(),
  clearAvailabilityOverride: vi.fn(),
}))
vi.mock("@/lib/api/today", () => ({ getToday: vi.fn() }))

const toastMock = vi.hoisted(() =>
  Object.assign(vi.fn(), {
    success: vi.fn(),
    error: vi.fn(),
    dismiss: vi.fn(),
  })
)
const toastErrorMock = vi.hoisted(() => vi.fn())
vi.mock("@/lib/toast", () => ({
  toast: toastMock,
  toastError: toastErrorMock,
}))

import {
  clearAvailabilityOverride,
  getAvailabilityRange,
  setAvailabilityOverride,
} from "@/lib/api/availability"
import {
  acceptIssue,
  clearPlan,
  getPlan,
  getReplanPreview,
  replan,
  restorePlan,
  unacceptIssue,
} from "@/lib/api/plan"
import { confirmPlate, unlockPlate } from "@/lib/api/plates"
import { confirmSession, unlockSession } from "@/lib/api/sessions"
import { getToday } from "@/lib/api/today"

import type { EditIssues, Issue, SoftIssue } from "@/lib/api/plan"
import { editHighlight } from "@/lib/stores/edit-notice"

import { availabilityKeys, planKeys, shoppingKeys, todayKeys } from "./keys"
import {
  actionIssues,
  UNDO_MS,
  useEditNotice,
  useClearWindow,
  useKeepIssue,
  useUnkeepIssue,
  useConfirm,
  emptyUndo,
  mergeUndo,
  usePlan,
  usePlanDay,
  usePlanMeal,
  useRevertUndo,
  useReplan,
  useReplanPreview,
  useRestorePlan,
  useSetNoPlateNote,
  useUndoableRemoval,
  useUnlock,
} from "./plan"
import { useToday } from "./today"

const PLAN_VIEWS = [planKeys.all, todayKeys.all, shoppingKeys.all]

interface UndoToastOptions {
  duration: number
  action: { label: string; onClick: () => void }
  onDismiss: () => void
  onAutoClose: () => void
}

function lastToast(): { message: string; opts: UndoToastOptions } {
  const call = toastMock.mock.calls.at(-1)!
  return { message: call[0] as string, opts: call[1] as UndoToastOptions }
}

beforeEach(() => {
  vi.clearAllMocks()
  vi.mocked(restorePlan).mockResolvedValue({ plate_ids: [1, 2, 3] })
})

const replanUndo = { first_event_id: 5, last_event_id: 7, cells: [] }
describe("read models", () => {
  it("usePlan(start) fetches that window", async () => {
    vi.mocked(getPlan).mockResolvedValue(mockPlan)
    const { result } = renderHook(() => usePlan("2026-10-31"), {
      wrapper: createHookWrapper(),
    })
    await waitFor(() => expect(result.current.isSuccess).toBe(true))
    expect(getPlan).toHaveBeenCalledWith("2026-10-31")
    expect(result.current.data?.cells).toHaveLength(21)
  })

  it("usePlan() asks for the anchored window", async () => {
    vi.mocked(getPlan).mockResolvedValue(mockPlan)
    const { result } = renderHook(() => usePlan(), {
      wrapper: createHookWrapper(),
    })
    await waitFor(() => expect(result.current.isSuccess).toBe(true))
    expect(getPlan).toHaveBeenCalledWith(undefined)
  })

  it("useToday(date, today) fetches that date", async () => {
    vi.mocked(getToday).mockResolvedValue(mockTodayByVerdict.nothing_to_cook)
    const { result } = renderHook(() => useToday("2026-11-02", "2026-11-01"), {
      wrapper: createHookWrapper(),
    })
    await waitFor(() => expect(result.current.isSuccess).toBe(true))
    expect(getToday).toHaveBeenCalledWith("2026-11-02", "2026-11-01")
    expect(result.current.data?.verdict.kind).toBe("nothing_to_cook")
  })

  it("useToday refetches the same date when the real today moves on", async () => {
    vi.mocked(getToday).mockResolvedValue(mockTodayByVerdict.nothing_to_cook)
    const { result, rerender } = renderHook(
      ({ today }) => useToday("2026-11-02", today),
      { wrapper: createHookWrapper(), initialProps: { today: "2026-11-01" } }
    )
    await waitFor(() => expect(result.current.isSuccess).toBe(true))
    rerender({ today: "2026-11-02" })
    await waitFor(() =>
      expect(getToday).toHaveBeenLastCalledWith("2026-11-02", "2026-11-02")
    )
  })
})

describe("plan mutations invalidate the plan views (F1-AC2)", () => {
  it("useRestorePlan", async () => {
    expect(
      await invalidatedBy(() => useRestorePlan(), mockRemovedBatch.removed)
    ).toEqual(PLAN_VIEWS)
    expect(restorePlan).toHaveBeenCalledWith(mockRemovedBatch.removed)
  })

  it("useClearWindow, offering Undo", async () => {
    vi.mocked(clearPlan).mockResolvedValue(noIssues(mockRemovedBatch))
    expect(
      await invalidatedBy(() => useClearWindow(), {
        from: "2026-10-31",
        to: "2026-11-06",
      })
    ).toEqual(PLAN_VIEWS)
    expect(clearPlan).toHaveBeenCalledWith("2026-10-31", "2026-11-06")
    expect(lastToast().message).toBe("Plan cleared")
  })

  it("a failed restore toasts the error", async () => {
    const err = new ApiError(409, "error.plan.cell_occupied")
    vi.mocked(restorePlan).mockRejectedValue(err)
    const { result } = renderHook(() => useRestorePlan(), {
      wrapper: createHookWrapper(),
    })
    act(() => result.current.mutate(mockRemovedBatch.removed))
    await waitFor(() => expect(toastErrorMock).toHaveBeenCalled())
    expect(toastErrorMock.mock.calls[0][0]).toBe(err)
  })
})

// F1-AC3
describe("useUndoableRemoval", () => {
  function offer() {
    const { result } = renderHook(() => useUndoableRemoval(), {
      wrapper: createHookWrapper(),
    })
    act(() => result.current(mockRemovedBatch, "batch_removed"))
    return lastToast()
  }

  it("shows a 6 s toast named after the removal", () => {
    const { message, opts } = offer()
    expect(message).toBe("Batch removed")
    expect(opts.duration).toBe(6000)
    expect(opts.action.label).toBe("Undo")
  })

  it("Undo restores the snapshot once", async () => {
    const { opts } = offer()
    act(() => {
      opts.action.onClick()
      opts.action.onClick()
    })
    await waitFor(() => expect(restorePlan).toHaveBeenCalledTimes(1))
    expect(restorePlan).toHaveBeenCalledWith(mockRemovedBatch.removed)
  })

  it.each(["onAutoClose", "onDismiss"] as const)(
    "does nothing once the toast closed (%s)",
    async (close) => {
      const { opts } = offer()
      act(() => {
        opts[close]()
        opts.action.onClick()
      })
      await Promise.resolve()
      expect(restorePlan).not.toHaveBeenCalled()
    }
  )

  it("confirms a successful Undo", async () => {
    const { opts } = offer()
    act(() => opts.action.onClick())
    await waitFor(() =>
      expect(toastMock.success).toHaveBeenCalledWith("Restored")
    )
    expect(toastErrorMock).not.toHaveBeenCalled()
  })

  it.each(["error.plan.cell_occupied", "error.plate.cell_unavailable"])(
    "names the conflict when the cell changed since (%s)",
    async (key) => {
      vi.mocked(restorePlan).mockRejectedValue(new ApiError(409, key))
      const { opts } = offer()
      act(() => opts.action.onClick())
      await waitFor(() =>
        expect(toastMock.error).toHaveBeenCalledWith(
          "Can't undo: that meal was changed in the meantime."
        )
      )
      expect(toastErrorMock).not.toHaveBeenCalled()
      expect(toastMock.success).not.toHaveBeenCalled()
    }
  )

  it("offers nothing for an empty snapshot", () => {
    const { result } = renderHook(() => useUndoableRemoval(), {
      wrapper: createHookWrapper(),
    })
    act(() =>
      result.current({ removed: { plates: [], sessions: [] } }, "plan_cleared")
    )
    expect(toastMock).not.toHaveBeenCalled()
  })
})

describe("the edit notice", () => {
  const undo = { first_event_id: 4, last_event_id: 9, cells: [] }
  // 2026-11-02 is a Monday.
  const cooks: Issue = {
    rule: "H2",
    code: "too_many_cook_occasions",
    severity: "violation",
    date: "2026-11-02",
    params: { count: 2, max: 1 },
  }
  const broke: EditIssues = { new: [cooks], worsened: [], checked: true }

  interface NoticeOptions {
    id: string
    duration: number
    description: string
    cancel: { label: string; onClick: () => void }
    action?: { label: string; onClick: () => void }
    onDismiss: () => void
  }
  const notice = () => {
    const call = toastMock.mock.calls.at(-1)!
    return { title: call[0] as string, opts: call[1] as NoticeOptions }
  }

  function revertUndo() {
    return renderHook(() => useRevertUndo(), { wrapper: createHookWrapper() })
      .result.current
  }

  beforeEach(() => editHighlight.clear())

  it("an edit that breaks a rule names it and stays until Keep or Undo", () => {
    const offer = revertUndo()
    act(() => offer(undo, "Moved", "Lasagne will now be cooked", broke))
    expect(toastMock).toHaveBeenCalledTimes(1)
    const { title, opts } = notice()
    expect(title).toBe(
      "Monday: 2 cooking occasions on this day; your limit is 1."
    )
    expect(opts.description).toBe("Lasagne will now be cooked")
    expect(opts.duration).toBe(Infinity)
    expect(opts.cancel.label).toBe("Keep")
    expect(opts.action?.label).toBe("Undo")
    // The board emphasises the meals for as long as it is open.
    expect(editHighlight.get()?.issues).toEqual([cooks])
  })

  /** A client whose board has loaded the week of the issues. */
  function boardClient() {
    const qc = new QueryClient({
      defaultOptions: { queries: { retry: false, staleTime: Infinity } },
    })
    qc.setQueryData(planKeys.window(mockPlan.window.start), mockPlan)
    return qc
  }
  const kcal: Issue = {
    rule: "H9",
    code: "kcal_below_floor",
    severity: "violation",
    date: "2026-11-03",
    params: { kcal: 900, floor_kcal: 1500 },
  }

  it("Keep leaves the edit and ends the emphasis", () => {
    vi.mocked(acceptIssue).mockResolvedValue({ accepted: true })
    vi.mocked(getPlan).mockResolvedValue(mockPlan)
    const offer = revertUndo()
    act(() => offer(undo, "Moved", undefined, broke))
    act(() => notice().opts.cancel.onClick())
    expect(revertPlan).not.toHaveBeenCalled()
    expect(editHighlight.get()).toBeNull()
  })

  it("Keep accepts every rule the notice names, each in its plan week", async () => {
    vi.mocked(acceptIssue).mockResolvedValue({ accepted: true })
    vi.mocked(getPlan).mockResolvedValue(mockPlan)
    const qc = boardClient()
    const invalidate = vi.spyOn(qc, "invalidateQueries")
    const offer = renderHook(() => useRevertUndo(), {
      wrapper: createHookWrapper(qc),
    }).result.current
    act(() =>
      offer(undo, "Moved", undefined, {
        new: [cooks],
        worsened: [kcal],
        checked: true,
      })
    )
    act(() => notice().opts.cancel.onClick())
    expect(revertPlan).not.toHaveBeenCalled()
    expect(editHighlight.get()).toBeNull()
    // One request per rule, each for the plan week that holds its day.
    await waitFor(() => expect(acceptIssue).toHaveBeenCalledTimes(2))
    expect(acceptIssue).toHaveBeenCalledWith(
      mockPlan.window.start,
      cooks,
      expect.any(String)
    )
    expect(acceptIssue).toHaveBeenCalledWith(
      mockPlan.window.start,
      kcal,
      expect.any(String)
    )
    // Then the plan is read again, so the marks turn calm.
    await waitFor(() =>
      expect(invalidate.mock.calls.map((c) => c[0]?.queryKey)).toEqual(
        PLAN_VIEWS
      )
    )
    expect(toastMock.error).not.toHaveBeenCalled()
  })

  it("a Keep that fails says so and reads the plan again", async () => {
    vi.mocked(acceptIssue)
      .mockResolvedValueOnce({ accepted: true })
      .mockRejectedValueOnce(new ApiError(404, "error.not_found"))
    vi.mocked(getPlan).mockResolvedValue(mockPlan)
    const qc = boardClient()
    const invalidate = vi.spyOn(qc, "invalidateQueries")
    const offer = renderHook(() => useRevertUndo(), {
      wrapper: createHookWrapper(qc),
    }).result.current
    act(() =>
      offer(undo, "Moved", undefined, {
        new: [cooks, kcal],
        worsened: [],
        checked: true,
      })
    )
    act(() => notice().opts.cancel.onClick())
    await waitFor(() =>
      expect(toastMock.error).toHaveBeenCalledWith(
        "Couldn't keep it. The problem is still open."
      )
    )
    expect(invalidate.mock.calls.map((c) => c[0]?.queryKey)).toEqual(PLAN_VIEWS)
  })

  it("Keep on Today, with no week loaded, accepts in the anchored window", async () => {
    vi.mocked(acceptIssue).mockResolvedValue({ accepted: true })
    vi.mocked(getPlan).mockResolvedValue(mockPlan)
    const offer = revertUndo()
    act(() => offer(undo, "Moved", undefined, broke))
    act(() => notice().opts.cancel.onClick())
    await waitFor(() =>
      expect(acceptIssue).toHaveBeenCalledWith(
        mockPlan.window.start,
        cooks,
        expect.any(String)
      )
    )
    expect(getPlan).toHaveBeenCalledWith()
  })

  it("Undo and a dismissed notice accept nothing", async () => {
    vi.mocked(revertPlan).mockResolvedValue({ plate_ids: [1], session_ids: [] })
    const offer = revertUndo()
    act(() => offer(undo, "Moved", undefined, broke))
    act(() => notice().opts.onDismiss())
    act(() => offer(undo, "Moved", undefined, broke))
    act(() => notice().opts.action!.onClick())
    await waitFor(() => expect(revertPlan).toHaveBeenCalledTimes(1))
    expect(acceptIssue).not.toHaveBeenCalled()
  })

  it("Undo reverts once and ends the emphasis", async () => {
    vi.mocked(revertPlan).mockResolvedValue({ plate_ids: [1], session_ids: [] })
    const offer = revertUndo()
    act(() => offer(undo, "Moved", undefined, broke))
    const { opts } = notice()
    act(() => {
      opts.action!.onClick()
      opts.action!.onClick()
    })
    await waitFor(() => expect(revertPlan).toHaveBeenCalledTimes(1))
    expect(revertPlan).toHaveBeenCalledWith(undo)
    expect(editHighlight.get()).toBeNull()
  })

  it.each<[string, EditIssues]>([
    [
      "a soft hint",
      {
        new: [
          {
            rule: "S3",
            code: "protein_low",
            severity: "soft",
            date: "2026-11-02",
            params: {},
          },
        ],
        worsened: [],
        checked: true,
      },
    ],
    ["an edit the server could not check", { ...broke, checked: false }],
    ["an edit that broke nothing", mockNoIssues],
  ])("%s keeps the plain Undo toast", (_name, issues) => {
    const offer = revertUndo()
    act(() => offer(undo, "Moved", undefined, issues))
    const { message, opts } = lastToast()
    expect(message).toBe("Moved")
    expect(opts.duration).toBe(UNDO_MS)
    expect(editHighlight.get()).toBeNull()
  })

  it("the next edit ends a notice still open", () => {
    const offer = revertUndo()
    act(() => offer(undo, "Moved", undefined, broke))
    expect(toastMock.dismiss).not.toHaveBeenCalled()
    act(() => offer(undo, "Moved", undefined, mockNoIssues))
    expect(toastMock.dismiss).toHaveBeenCalledWith("plan-edit-notice")
    // Sonner then reports the dismissal.
    const first = toastMock.mock.calls[0][1] as NoticeOptions
    act(() => first.onDismiss())
    expect(editHighlight.get()).toBeNull()
  })

  it("a closing notice does not end its successor's emphasis", () => {
    const offer = revertUndo()
    act(() => offer(undo, "Moved", undefined, broke))
    const first = notice().opts
    act(() => offer(undo, "Moved", undefined, broke))
    act(() => first.onDismiss())
    expect(editHighlight.get()?.issues).toEqual([cooks])
  })

  it("an edit without an Undo toast shows the notice with its token as Undo", async () => {
    vi.mocked(revertPlan).mockResolvedValue({ plate_ids: [1], session_ids: [] })
    const offer = revertUndo()
    act(() => offer(undo, null, undefined, mockNoIssues))
    expect(toastMock).not.toHaveBeenCalled()
    act(() => offer(undo, null, undefined, broke))
    act(() => notice().opts.action!.onClick())
    await waitFor(() => expect(revertPlan).toHaveBeenCalledWith(undo))
  })

  it("an edit that cannot be taken back is only acknowledged", () => {
    const { result } = renderHook(() => useEditNotice(), {
      wrapper: createHookWrapper(),
    })
    let shown = false
    act(() => {
      shown = result.current(broke)
    })
    expect(shown).toBe(true)
    const { opts } = notice()
    expect(opts.action).toBeUndefined()
    expect(opts.cancel.label).toBe("Close")
    expect(opts.duration).toBe(Infinity)
    // Close is no Keep.
    act(() => opts.cancel.onClick())
    expect(acceptIssue).not.toHaveBeenCalled()
  })

  it("the removal Undo turns into the notice too", async () => {
    const { result } = renderHook(() => useUndoableRemoval(), {
      wrapper: createHookWrapper(),
    })
    act(() =>
      result.current({ ...mockRemovedBatch, issues: broke }, "plate_removed")
    )
    expect(notice().title).toMatch(/^Monday: 2 cooking occasions/)
    act(() => notice().opts.action!.onClick())
    await waitFor(() =>
      expect(restorePlan).toHaveBeenCalledWith(mockRemovedBatch.removed)
    )
  })
})

describe("keeping a broken rule", () => {
  const issue: Issue = {
    rule: "H2",
    code: "too_many_cook_occasions",
    severity: "violation",
    date: "2026-11-02",
    params: { count: 2, max: 1 },
    accepted: false,
  }
  const vars = { start: "2026-10-31", issue }

  it("useKeepIssue accepts it and refreshes the plan views", async () => {
    vi.mocked(acceptIssue).mockResolvedValue({ accepted: true })
    expect(await invalidatedBy(() => useKeepIssue(), vars)).toEqual(PLAN_VIEWS)
    expect(acceptIssue).toHaveBeenCalledWith(
      "2026-10-31",
      issue,
      expect.any(String)
    )
  })

  it("useKeepIssue says so when it fails: the rule stays open", async () => {
    vi.mocked(acceptIssue).mockRejectedValue(
      new ApiError(404, "error.not_found")
    )
    const { result } = renderHook(() => useKeepIssue(), {
      wrapper: createHookWrapper(),
    })
    act(() => result.current.mutate(vars))
    await waitFor(() =>
      expect(toastMock.error).toHaveBeenCalledWith(
        "Couldn't keep it. The problem is still open."
      )
    )
  })

  it("useUnkeepIssue takes it back and refreshes the plan views", async () => {
    vi.mocked(unacceptIssue).mockResolvedValue({ accepted: false })
    expect(await invalidatedBy(() => useUnkeepIssue(), vars)).toEqual(
      PLAN_VIEWS
    )
    expect(unacceptIssue).toHaveBeenCalledWith("2026-10-31", issue)
  })

  it("useUnkeepIssue shows its error", async () => {
    const err = new ApiError(500, "error.server")
    vi.mocked(unacceptIssue).mockRejectedValue(err)
    const { result } = renderHook(() => useUnkeepIssue(), {
      wrapper: createHookWrapper(),
    })
    act(() => result.current.mutate(vars))
    await waitFor(() =>
      expect(toastErrorMock).toHaveBeenCalledWith(err, expect.anything())
    )
  })
})

describe("useRevertUndo", () => {
  const undo = { first_event_id: 4, last_event_id: 9, cells: [] }

  function offer(token = undo) {
    const { result } = renderHook(() => useRevertUndo(), {
      wrapper: createHookWrapper(),
    })
    act(() => result.current(token, "Moved", "Lasagne will now be cooked"))
    return toastMock.mock.calls.at(-1)
  }

  it("shows the undo toast with the also-changed line; Undo reverts once", async () => {
    vi.mocked(revertPlan).mockResolvedValue({ plate_ids: [1], session_ids: [] })
    offer()
    const { message, opts } = lastToast()
    expect(message).toBe("Moved")
    expect((opts as unknown as { description: string }).description).toBe(
      "Lasagne will now be cooked"
    )
    act(() => {
      opts.action.onClick()
      opts.action.onClick()
    })
    await waitFor(() => expect(revertPlan).toHaveBeenCalledTimes(1))
    expect(revertPlan).toHaveBeenCalledWith(undo)
    await waitFor(() =>
      expect(toastMock.success).toHaveBeenCalledWith("Restored")
    )
  })

  it("a stale token shows its message", async () => {
    vi.mocked(revertPlan).mockRejectedValue(
      new ApiError(409, "error.plan.change_stale")
    )
    offer()
    act(() => lastToast().opts.action.onClick())
    await waitFor(() => expect(toastErrorMock).toHaveBeenCalled())
    expect((toastErrorMock.mock.calls[0][0] as ApiError).messageKey).toBe(
      "error.plan.change_stale"
    )
  })

  it("offers nothing for an empty token", () => {
    expect(offer({ first_event_id: 0, last_event_id: 0, cells: [] })).toBe(
      undefined
    )
  })
})

describe("mergeUndo / emptyUndo", () => {
  it("spans the first to the last event and keeps every cell", () => {
    const cell = { date: "2026-11-02", slot_id: 1, before: null, after: null }
    expect(
      mergeUndo([
        { first_event_id: 3, last_event_id: 4, cells: [] },
        { first_event_id: 0, last_event_id: 0, cells: [cell] },
        { first_event_id: 7, last_event_id: 9, cells: [] },
      ])
    ).toEqual({ first_event_id: 3, last_event_id: 9, cells: [cell] })
    expect(emptyUndo({ first_event_id: 0, last_event_id: 0, cells: [] })).toBe(
      true
    )
    expect(emptyUndo(undefined)).toBe(true)
  })
})

describe("usePlanDay", () => {
  it("puts every No plate cell of the day back to Plan", async () => {
    vi.mocked(clearAvailabilityOverride).mockResolvedValue(undefined)
    vi.mocked(getAvailabilityRange).mockResolvedValue({ items: [] })
    vi.mocked(setAvailabilityOverride).mockResolvedValue({
      issues: mockNoIssues,
      cell: {} as never,
      removed: null,
    })
    const cells = [
      {
        ...mockPlan.cells[0],
        mode: "none" as const,
        source: "default" as const,
      },
      { ...mockPlan.cells[1], mode: "plan" as const },
    ]
    const { result } = renderHook(() => usePlanDay(), {
      wrapper: createHookWrapper(),
    })
    await act(async () => {
      await result.current.mutateAsync(cells)
    })
    expect(setAvailabilityOverride).toHaveBeenCalledTimes(1)
    expect(setAvailabilityOverride).toHaveBeenCalledWith(
      cells[0].date,
      cells[0].slot_id,
      { mode: "plan" }
    )
  })
})

describe("usePlanDay partial failure", () => {
  const noneCells = [0, 1, 2].map((i) => ({
    ...mockPlan.cells[0],
    slot_id: 100 + i,
    mode: "none" as const,
    source: "default" as const,
  }))

  it("reports how many cells were set when a later one fails", async () => {
    vi.mocked(setAvailabilityOverride)
      .mockResolvedValueOnce({
        cell: {} as never,
        removed: null,
        issues: mockNoIssues,
      })
      .mockRejectedValueOnce(new ApiError(500, "error.internal"))
    const { result } = renderHook(() => usePlanDay(), {
      wrapper: createHookWrapper(),
    })
    await act(async () => {
      await result.current.mutateAsync(noneCells)
    })
    expect(setAvailabilityOverride).toHaveBeenCalledTimes(2)
    expect(toastErrorMock).toHaveBeenCalledTimes(1)
    expect(toastMock.error).toHaveBeenCalledWith(
      "1 of 3 meals set back to plan"
    )
  })

  it("a failure on the first cell is just the error", async () => {
    vi.mocked(setAvailabilityOverride).mockRejectedValueOnce(
      new ApiError(500, "error.internal")
    )
    const { result } = renderHook(() => usePlanDay(), {
      wrapper: createHookWrapper(),
    })
    await act(async () => {
      await result.current.mutateAsync(noneCells).catch(() => {})
    })
    expect(toastErrorMock).toHaveBeenCalledTimes(1)
    expect(toastMock.error).not.toHaveBeenCalled()
  })
})

describe("No plate cell actions", () => {
  const none = {
    ...mockPlan.cells[0],
    mode: "none" as const,
    note: "Eating out",
  }
  const resolved = (mode: "plan" | "none") => ({
    items: [
      {
        date: none.date,
        slot_id: none.slot_id,
        mode,
        source: "default" as const,
        preset_id: null,
        preset_name: null,
        note: null,
      },
    ],
  })

  it("Plan this meal drops a date override when the default plans", async () => {
    vi.mocked(clearAvailabilityOverride).mockResolvedValue(undefined)
    vi.mocked(getAvailabilityRange).mockResolvedValue(resolved("plan"))
    const keys = await invalidatedBy(() => usePlanMeal(), {
      ...none,
      source: "override" as const,
    })
    expect(clearAvailabilityOverride).toHaveBeenCalledWith(
      none.date,
      none.slot_id
    )
    expect(setAvailabilityOverride).not.toHaveBeenCalled()
    expect(keys).toEqual([...PLAN_VIEWS, availabilityKeys.ranges()])
  })

  it("Plan this meal puts a plan override when the default is No plate", async () => {
    vi.mocked(clearAvailabilityOverride).mockResolvedValue(undefined)
    vi.mocked(getAvailabilityRange).mockResolvedValue(resolved("none"))
    await invalidatedBy(() => usePlanMeal(), {
      ...none,
      source: "override" as const,
    })
    expect(setAvailabilityOverride).toHaveBeenCalledWith(
      none.date,
      none.slot_id,
      { mode: "plan" }
    )
  })

  it("Plan this meal puts a plan override when the cell can't be resolved", async () => {
    vi.mocked(clearAvailabilityOverride).mockResolvedValue(undefined)
    vi.mocked(getAvailabilityRange).mockResolvedValue({ items: [] })
    await invalidatedBy(() => usePlanMeal(), {
      ...none,
      source: "override" as const,
    })
    expect(setAvailabilityOverride).toHaveBeenCalledWith(
      none.date,
      none.slot_id,
      { mode: "plan" }
    )
  })

  it("Plan this meal on a weekday default puts a plan override directly", async () => {
    await invalidatedBy(() => usePlanMeal(), none)
    expect(clearAvailabilityOverride).not.toHaveBeenCalled()
    expect(setAvailabilityOverride).toHaveBeenCalledWith(
      none.date,
      none.slot_id,
      { mode: "plan" }
    )
  })

  it("Edit note keeps the cell No plate", async () => {
    const keys = await invalidatedBy(() => useSetNoPlateNote(), {
      cell: none,
      note: "At grandma's",
    })
    expect(setAvailabilityOverride).toHaveBeenCalledWith(
      none.date,
      none.slot_id,
      { mode: "none", note: "At grandma's" }
    )
    expect(keys).toEqual([...PLAN_VIEWS, availabilityKeys.ranges()])
  })
})

// ── Phase 3: draft / confirmed, accept, discard, re-plan ──────────────

const ACCEPTED = { plate_ids: [1, 2, 3], session_ids: [7] }

describe("pin and unpin act on the closure", () => {
  it.each([
    ["plate", confirmPlate, unlockPlate],
    ["session", confirmSession, unlockSession],
  ] as const)("%s target", async (kind, confirm, unlock) => {
    vi.mocked(confirm).mockResolvedValue(noIssues(ACCEPTED))
    vi.mocked(unlock).mockResolvedValue(noIssues(ACCEPTED))
    expect(await invalidatedBy(() => useConfirm(), { kind, id: 7 })).toEqual(
      PLAN_VIEWS
    )
    expect(confirm).toHaveBeenCalledWith(7)
    expect(await invalidatedBy(() => useUnlock(), { kind, id: 7 })).toEqual(
      PLAN_VIEWS
    )
    expect(unlock).toHaveBeenCalledWith(7)
  })

  it("F2-AC2: Pin offers a 6 s Undo that unpins the same target", async () => {
    vi.mocked(confirmPlate).mockResolvedValue(noIssues(ACCEPTED))
    vi.mocked(unlockPlate).mockResolvedValue(noIssues(ACCEPTED))
    await invalidatedBy(() => useConfirm(), { kind: "plate", id: 2 })
    const { message, opts } = lastToast()
    expect(message).toBe("3 meals pinned.")
    expect(opts.duration).toBe(UNDO_MS)
    opts.action.onClick()
    await waitFor(() => expect(unlockPlate).toHaveBeenCalledWith(2))
  })

  it("Unpin offers a 6 s Undo that pins the same target again", async () => {
    vi.mocked(confirmSession).mockResolvedValue(noIssues(ACCEPTED))
    vi.mocked(unlockSession).mockResolvedValue(noIssues(ACCEPTED))
    await invalidatedBy(() => useUnlock(), { kind: "session", id: 7 })
    const { message, opts } = lastToast()
    expect(message).toBe("3 meals no longer pinned.")
    expect(opts.duration).toBe(UNDO_MS)
    opts.action.onClick()
    await waitFor(() => expect(confirmSession).toHaveBeenCalledWith(7))
  })
})

describe("re-plan", () => {
  const input = {
    from: "2026-11-04",
    to: "2026-11-06",
    unlock_confirmed: true,
    spare: "freeze" as const,
    regenerate: true,
  }

  it("useReplanPreview fetches the range with the asked No-plate cells", async () => {
    vi.mocked(getReplanPreview).mockResolvedValue(mockReplanPreview)
    const cells = [{ date: "2026-11-05", slot_id: 3 }]
    const { result } = renderHook(
      () => useReplanPreview("2026-11-04", "2026-11-06", cells),
      { wrapper: createHookWrapper() }
    )
    await waitFor(() => expect(result.current.data).toEqual(mockReplanPreview))
    expect(getReplanPreview).toHaveBeenCalledWith(
      "2026-11-04",
      "2026-11-06",
      cells
    )
  })

  it("useReplanPreview waits while disabled", () => {
    renderHook(() => useReplanPreview("2026-11-04", "2026-11-06", [], false), {
      wrapper: createHookWrapper(),
    })
    expect(getReplanPreview).not.toHaveBeenCalled()
  })

  it("useReplan with a started run attaches the board to it", async () => {
    vi.mocked(replan).mockResolvedValue({
      ...mockRemovedBatch,
      undo: replanUndo,
      run_id: 14,
      unassigned: 0,
    })
    expect(await invalidatedBy(() => useReplan(), input)).toEqual([
      availabilityKeys.ranges(),
      ...PLAN_VIEWS,
    ])
    expect(replan).toHaveBeenCalledWith(input)
    expect(navigateMock).toHaveBeenCalledTimes(1)
    const { to, search } = navigateMock.mock.calls[0][0]
    expect(to).toBe("/plan")
    expect(search({ start: "2026-10-31" })).toEqual({
      start: "2026-10-31",
      run: 14,
    })
  })

  it("useReplan without a run stays on the board", async () => {
    vi.mocked(replan).mockResolvedValue({
      ...mockRemovedBatch,
      undo: replanUndo,
      run_id: null,
      unassigned: 0,
    })
    await invalidatedBy(() => useReplan(), { ...input, regenerate: false })
    expect(navigateMock).not.toHaveBeenCalled()
  })

  it("a failed refresh after the saved re-plan is no mutation error; the board still opens the run", async () => {
    vi.mocked(replan).mockResolvedValue({
      ...mockRemovedBatch,
      undo: replanUndo,
      run_id: 14,
      unassigned: 0,
    })
    const qc = new QueryClient({
      defaultOptions: {
        queries: { retry: false },
        mutations: { retry: false },
      },
    })
    vi.spyOn(qc, "invalidateQueries").mockRejectedValue(new Error("offline"))
    const { result } = renderHook(() => useReplan(), {
      wrapper: createHookWrapper(qc),
    })
    await act(async () => {
      await result.current.mutateAsync(input)
    })
    await waitFor(() => expect(result.current.isSuccess).toBe(true))
    expect(toastErrorMock).not.toHaveBeenCalled()
    expect(navigateMock).toHaveBeenCalledTimes(1)
  })
})

describe("an edit that opens a hint", () => {
  const undo = { first_event_id: 4, last_event_id: 9, cells: [] }
  const dish: SoftIssue = {
    rule: "S8",
    code: "dish_repeats_exceeded",
    severity: "soft",
    params: { food_id: 51, name: "Chili", meals: 4, max: 3 },
  }
  // 2026-11-02 is a Monday.
  const protein: SoftIssue = {
    rule: "S3",
    code: "protein_below_target",
    severity: "soft",
    date: "2026-11-02",
    params: { protein_g: 92.4, target_g: 165 },
  }
  const cooks: Issue = {
    rule: "H2",
    code: "too_many_cook_occasions",
    severity: "violation",
    date: "2026-11-02",
    params: { count: 2, max: 1 },
  }
  const opened = (...issues: (Issue | SoftIssue)[]): EditIssues => ({
    new: issues,
    worsened: [],
    checked: true,
  })
  interface HintToast {
    testId?: string
    description?: string
    duration: number
    cancel?: unknown
    action?: { label: string; onClick: () => void }
  }
  const last = () => {
    const call = toastMock.mock.calls.at(-1)!
    return { message: call[0] as string, opts: call[1] as HintToast }
  }
  const offerRevert = () =>
    renderHook(() => useRevertUndo(), { wrapper: createHookWrapper() }).result
      .current

  beforeEach(() => editHighlight.clear())

  it("keeps the normal Undo toast, with one more line naming the hint", async () => {
    vi.mocked(revertPlan).mockResolvedValue({ plate_ids: [1], session_ids: [] })
    const offer = offerRevert()
    act(() => offer(undo, "Added", undefined, opened(dish)))
    expect(toastMock).toHaveBeenCalledTimes(1)
    const { message, opts } = last()
    expect(message).toBe("Added")
    expect(opts.description).toBe(
      "Hint: Chili is the main dish of 4 meals this week; your limit is 3."
    )
    // It goes by itself like any Undo toast: no notice, no Keep, no ring.
    expect(opts.duration).toBe(UNDO_MS)
    expect(opts.cancel).toBeUndefined()
    expect(opts.testId).toBe("edit-hint")
    expect(editHighlight.get()).toBeNull()
    act(() => opts.action!.onClick())
    await waitFor(() => expect(revertPlan).toHaveBeenCalledWith(undo))
  })

  it("names the most important hint and counts the others, under what else changed", () => {
    const offer = offerRevert()
    act(() =>
      offer(undo, "Moved", "Lasagne will now be cooked", opened(dish, protein))
    )
    expect(last().opts.description).toBe(
      "Lasagne will now be cooked\nHint for Monday: 92.4 g protein, target 165 g. +1 more"
    )
  })

  it("an edit without hints is the toast it always was", () => {
    const offer = offerRevert()
    act(() => offer(undo, "Moved", undefined, mockNoIssues))
    expect(last().opts.description).toBeUndefined()
    expect(last().opts.testId).toBeUndefined()
  })

  it("beside a broken rule the notice wins and counts the hints in one line", () => {
    const offer = offerRevert()
    act(() =>
      offer(
        undo,
        "Moved",
        "Lasagne will now be cooked",
        opened(dish, cooks, protein)
      )
    )
    expect(toastMock).toHaveBeenCalledTimes(1)
    const { message, opts } = last()
    expect(message).toBe(
      "Monday: 2 cooking occasions on this day; your limit is 1."
    )
    expect(opts.description).toBe("Also 2 hints. Lasagne will now be cooked")
    expect(opts.duration).toBe(Infinity)
    // Only the broken rule is emphasised.
    expect(editHighlight.get()?.issues).toEqual([cooks])
  })

  it("an action of several calls names no hint a later call closed", async () => {
    const qc = new QueryClient({
      defaultOptions: { queries: { retry: false, staleTime: Infinity } },
    })
    // The plan after the action: the dish hint stands, the day's is gone.
    qc.setQueryData(planKeys.window(mockPlan.window.start), {
      ...mockPlan,
      soft: [dish],
    })
    // Call 1 took the old side off, call 2 put the new one on.
    expect(
      await actionIssues(
        qc,
        [opened(protein, dish), mockNoIssues],
        Promise.resolve()
      )
    ).toEqual(opened(dish))
  })

  it("the notice's Keep accepts the broken rule, not the hints", async () => {
    vi.mocked(acceptIssue).mockResolvedValue({ accepted: true })
    const qc = new QueryClient({
      defaultOptions: { queries: { retry: false, staleTime: Infinity } },
    })
    qc.setQueryData(planKeys.window(mockPlan.window.start), mockPlan)
    const { result } = renderHook(() => useRevertUndo(), {
      wrapper: createHookWrapper(qc),
    })
    act(() => result.current(undo, "Moved", undefined, opened(dish, cooks)))
    act(() => (last().opts.cancel as { onClick: () => void }).onClick())
    await waitFor(() => expect(acceptIssue).toHaveBeenCalledTimes(1))
    expect(acceptIssue).toHaveBeenCalledWith(
      mockPlan.window.start,
      cooks,
      expect.any(String)
    )
  })

  it("an edit without an Undo toast says the hint in a toast that goes by itself", async () => {
    vi.mocked(revertPlan).mockResolvedValue({ plate_ids: [1], session_ids: [] })
    const offer = offerRevert()
    act(() => offer(undo, null, undefined, opened(protein)))
    const { message, opts } = last()
    expect(message).toBe("Hint for Monday: 92.4 g protein, target 165 g.")
    expect(opts.duration).toBe(UNDO_MS)
    act(() => opts.action!.onClick())
    await waitFor(() => expect(revertPlan).toHaveBeenCalledWith(undo))
  })

  it("an edit that cannot be taken back still says its hint, without Undo", () => {
    const { result } = renderHook(() => useEditNotice(), {
      wrapper: createHookWrapper(),
    })
    let shown = true
    act(() => {
      shown = result.current(opened(dish))
    })
    // No notice: a hint never blocks.
    expect(shown).toBe(false)
    expect(last().message).toMatch(/^Hint: Chili is the main dish/)
    expect(last().opts.action).toBeUndefined()
    expect(last().opts.duration).toBe(UNDO_MS)
  })

  it("says nothing when the server could not check the edit", () => {
    const { result } = renderHook(() => useEditNotice(), {
      wrapper: createHookWrapper(),
    })
    act(() => {
      result.current({ ...opened(dish), checked: false })
    })
    expect(toastMock).not.toHaveBeenCalled()
  })
})
