import {
  keepPreviousData,
  useMutation,
  useQuery,
  useQueryClient,
  type QueryClient,
} from "@tanstack/react-query"
import { useNavigate } from "@tanstack/react-router"
import type { TFunction } from "i18next"
import { TriangleAlert } from "lucide-react"
import { createElement } from "react"
import { useTranslation } from "react-i18next"

import {
  clearAvailabilityOverride,
  getAvailabilityRange,
  setAvailabilityOverride,
} from "@/lib/api/availability"
import { ApiError } from "@/lib/api/client"
import { revertPlan, type Undo } from "@/lib/api/meal"
import { todayISO } from "@/lib/dates"
import {
  acceptIssue,
  clearPlan,
  getPlan,
  getReplanPreview,
  replan,
  restorePlan,
  unacceptIssue,
  type EditIssues,
  type Issue,
  type Plan,
  type PlanCell,
  type ReplanCell,
  type ReplanInput,
  type SoftIssue,
} from "@/lib/api/plan"
import {
  confirmPlate,
  unlockPlate,
  type PlanSnapshot,
  type RemovedResponse,
} from "@/lib/api/plates"
import { confirmSession, unlockSession } from "@/lib/api/sessions"
import type { Formatter } from "@/lib/plan/format"
import { editHintLine, softEditIssues } from "@/lib/plan/hints"
import {
  editNoticeText,
  hardEditIssues,
  mergeEditIssues,
  standingEditIssues,
} from "@/lib/plan/issues"
import { editHighlight } from "@/lib/stores/edit-notice"
import { toast, toastError } from "@/lib/toast"

import {
  availabilityKeys,
  mealKeys,
  planKeys,
  shoppingKeys,
  todayKeys,
} from "./keys"

/** Every plan mutation refreshes the read models and the shopping list.
 *  Returned from `onSuccess`, the mutation stays pending until the active
 *  views have refetched, so a control showing a pending value never flashes
 *  back to the old one. It never rejects: the change is already saved, so
 *  a failed refetch must not turn the mutation into an error (each view
 *  shows its own load error). */
export function invalidatePlanViews(qc: QueryClient): Promise<unknown> {
  // An invalidation lets a first request under way finish: it would answer
  // with the ways of the plan before the change.
  void qc.cancelQueries({ queryKey: mealKeys.ways() })
  return Promise.all([
    qc.invalidateQueries({ queryKey: planKeys.all }),
    qc.invalidateQueries({ queryKey: todayKeys.all }),
    qc.invalidateQueries({ queryKey: shoppingKeys.all }),
  ]).catch(() => undefined)
}

/** The board's read model. Without `start` the server opens the anchored
 *  window. */
export function usePlan(start?: string) {
  return useQuery({
    queryKey: planKeys.window(start),
    queryFn: () => getPlan(start),
  })
}

export function useRestorePlan() {
  const qc = useQueryClient()
  const { t } = useTranslation()
  return useMutation({
    mutationFn: (snapshot: PlanSnapshot) => restorePlan(snapshot),
    onSuccess: () => invalidatePlanViews(qc),
    onError: (err) => toastError(err, t),
  })
}

/** How long Undo stays on offer after a removal (UX §6). */
export const UNDO_MS = 6000

export type RemovalVerb = "plate_removed" | "batch_removed" | "plan_cleared"

const REMOVAL_MESSAGE_KEYS: Record<RemovalVerb, string> = {
  plate_removed: "plan.undo.plate_removed",
  batch_removed: "plan.undo.batch_removed",
  plan_cleared: "plan.undo.plan_cleared",
}

/** One notice at a time: the next edit's replaces it. */
const EDIT_NOTICE_ID = "plan-edit-notice"

/** The start of the plan window that holds `date`: a loaded one, else the
 *  anchored window (an edit made on Today). */
async function windowStart(qc: QueryClient, date: string): Promise<string> {
  const holds = (plan: Plan | undefined): plan is Plan =>
    !!plan && plan.window.start <= date && date <= plan.window.end
  for (const query of qc
    .getQueryCache()
    .findAll({ queryKey: planKeys.windows() })) {
    const plan = query.state.data as Plan | undefined
    if (holds(plan)) return plan.window.start
  }
  const plan = await qc.fetchQuery({
    queryKey: planKeys.window(),
    queryFn: () => getPlan(),
  })
  if (!holds(plan)) throw new Error("no plan window holds the issue")
  return plan.window.start
}

/**
 * The notice's Keep: the user accepts every rule it names, each as its own
 * request, and the plan is read again so the marks turn calm. One that
 * cannot be accepted stays open and the user is told; nothing is assumed.
 */
async function keepIssues(qc: QueryClient, f: Formatter, issues: Issue[]) {
  const today = todayISO()
  const results = await Promise.allSettled(
    issues.map(async (issue) =>
      acceptIssue(await windowStart(qc, issue.date ?? ""), issue, today)
    )
  )
  await invalidatePlanViews(qc)
  if (results.some((r) => r.status === "rejected")) {
    toast.error(f.t("plan.kept.failed"))
  }
}

/** "Keep it" on one open issue of the board (plate sheet, day header): the
 *  break stays visible, marked as kept, and no longer needs attention. */
export function useKeepIssue() {
  const qc = useQueryClient()
  const { t } = useTranslation()
  return useMutation({
    mutationFn: ({
      start,
      issue,
    }: {
      start: string
      issue: Issue | SoftIssue
    }) => acceptIssue(start, issue, todayISO()),
    onSuccess: () => invalidatePlanViews(qc),
    onError: () => {
      // The issue may have closed meanwhile: show the plan as it is.
      void invalidatePlanViews(qc)
      toast.error(t("plan.kept.failed"))
    },
  })
}

/** "Don't keep": takes the accept back; the issue needs attention again. */
export function useUnkeepIssue() {
  const qc = useQueryClient()
  const { t } = useTranslation()
  return useMutation({
    mutationFn: ({
      start,
      issue,
    }: {
      start: string
      issue: Issue | SoftIssue
    }) => unacceptIssue(start, issue),
    onSuccess: () => invalidatePlanViews(qc),
    onError: (err) => {
      void invalidatePlanViews(qc)
      toastError(err, t)
    },
  })
}

/**
 * The single place a hand edit's `issues` are read. When the edit broke a
 * hard rule or made one worse, the notice names it in the user's words and
 * stays until they choose: Keep (the edit stands and its rules are accepted,
 * `keepIssues`) or Undo. The board
 * emphasises the meals meanwhile (`editHighlight`). An edit that broke
 * nothing ends a notice still open; `issues` undefined is no plan edit and
 * changes nothing. Returns whether the notice is shown. Soft hints never
 * raise it; beside a broken rule it says in one line how many the edit
 * opened (`softEditIssues`), and Keep accepts the rules only.
 */
function showEditNotice(
  qc: QueryClient,
  f: Formatter,
  issues: EditIssues | undefined,
  o: { undo?: () => void; description?: string; onClose?: () => void } = {}
): boolean {
  if (!issues) return false
  const hard = hardEditIssues(issues)
  if (hard.length === 0) {
    if (editHighlight.get()) toast.dismiss(EDIT_NOTICE_ID)
    return false
  }
  const { title, more } = editNoticeText(hard, f)
  const hints = softEditIssues(issues).length
  const shown = editHighlight.show(hard)
  const close = () => {
    editHighlight.clear(shown)
    o.onClose?.()
  }
  const { undo } = o
  toast(title, {
    id: EDIT_NOTICE_ID,
    testId: "edit-notice",
    icon: createElement(TriangleAlert, {
      className: "size-4 text-warning",
      strokeWidth: 2,
      "aria-hidden": true,
    }),
    description: [
      ...more,
      hints > 0 && f.t("plan.notice.hints", { count: hints }),
      o.description,
    ]
      .filter(Boolean)
      .join(" "),
    duration: Infinity,
    // An edit that cannot be taken back is only acknowledged.
    cancel: {
      label: f.t(undo ? "plan.notice.keep" : "common.close"),
      onClick: () => {
        close()
        if (undo) void keepIssues(qc, f, hard)
      },
    },
    action: undo && {
      label: f.t("common.undo"),
      onClick: () => {
        undo()
        close()
      },
    },
    onDismiss: close,
  })
  return true
}

/**
 * The issues of an action made of several calls (`calls`: each call's own,
 * in order), for the edit notice. One call's are the action's. With more, a
 * later call may have closed what an earlier one opened (a dish added, then
 * the old one removed), so the union is checked against the plan after the
 * action: `refreshed` is the action's `invalidatePlanViews`, and the weeks
 * that hold the days of its issues, hard and soft, are read from the board's
 * cache once it has settled (a week not on screen is refetched; one that is
 * not loaded or cannot be read leaves its issues as reported). An action
 * whose issues name no day cannot be placed in a week and stays as reported.
 */
export async function actionIssues(
  qc: QueryClient,
  calls: (EditIssues | undefined)[],
  refreshed: Promise<unknown>
): Promise<EditIssues | undefined> {
  const sent = calls.filter((c) => c !== undefined)
  if (sent.length <= 1) return sent[0]
  const merged = mergeEditIssues(sent)
  const dates = [...hardEditIssues(merged), ...softEditIssues(merged)].flatMap(
    (i) => i.date ?? []
  )
  if (dates.length === 0) return merged
  await refreshed
  const plans: Plan[] = []
  for (const query of qc
    .getQueryCache()
    .findAll({ queryKey: planKeys.windows() })) {
    const holds = (plan: Plan | undefined) =>
      plan && dates.some((d) => plan.window.start <= d && d <= plan.window.end)
    if (!holds(query.state.data as Plan | undefined)) continue
    if (query.state.isInvalidated) {
      await qc
        .refetchQueries({ queryKey: query.queryKey, exact: true })
        .catch(() => undefined)
    }
    const plan = query.state.data as Plan | undefined
    if (!query.state.isInvalidated && plan) plans.push(plan)
  }
  return standingEditIssues(merged, plans)
}

/** The edit notice for a plan edit that has no Undo toast of its own;
 *  `undo`, when the edit can be taken back, is the notice's Undo. An edit
 *  that only opened a hint says so in a toast that goes by itself. */
export function useEditNotice() {
  const qc = useQueryClient()
  const { t, i18n } = useTranslation()
  return (issues: EditIssues | undefined, undo?: () => void) => {
    const run = undo && once(undo)
    if (showEditNotice(qc, i18n, issues, { undo: run })) return true
    const hint = editHintLine(softEditIssues(issues), i18n)
    if (hint !== null) {
      toast(hint, {
        testId: "edit-hint",
        duration: UNDO_MS,
        action: run && { label: t("common.undo"), onClick: run },
      })
    }
    return false
  }
}

/** Runs `fn` on the first call only (a double click on Undo). */
function once(fn: () => void): () => void {
  let done = false
  return () => {
    blurActive()
    if (done) return
    done = true
    fn()
  }
}

/** Sonner gives focus back to where it was (the tile) only when focus
 *  leaves the toast. Left on the fading button, the next click elsewhere (a
 *  tile's ⋯) lost its focus to that return and the menu closed at once. */
function blurActive() {
  if (document.activeElement instanceof HTMLElement)
    document.activeElement.blur()
}

/**
 * The undo toast every undoable plan action shares (UX §6): the returned
 * function shows `message` for UNDO_MS with an Undo action that runs `undo`
 * once, and not after the toast has closed. With the `issues` of a plan
 * edit that broke a rule it is the edit notice instead (`showEditNotice`),
 * with the same Undo. An edit that only opened a hint keeps this toast,
 * which names the most important one in a line of its own (`editHintLine`)
 * and goes by itself as always.
 */
export function useUndoToast() {
  const qc = useQueryClient()
  const { t, i18n } = useTranslation()
  return function offer(
    message: string,
    undo: () => void,
    description?: string,
    /** `id` replaces an earlier toast of the same id (a run of stepper
     *  clicks shows one); `onClose` runs when the toast goes; `issues` is
     *  the edit's own from its response. */
    opts?: { id?: string; onClose?: () => void; issues?: EditIssues }
  ) {
    let closed = false
    const close = () => {
      closed = true
      opts?.onClose?.()
    }
    const run = () => {
      blurActive()
      if (closed) return
      closed = true
      undo()
    }
    if (
      showEditNotice(qc, i18n, opts?.issues, {
        undo: run,
        description,
        onClose: close,
      })
    )
      return EDIT_NOTICE_ID
    const hint = editHintLine(softEditIssues(opts?.issues), i18n)
    return toast(message, {
      id: opts?.id,
      testId: hint === null ? undefined : "edit-hint",
      // The hint is a line of its own under what else changed.
      description: [description, hint].filter(Boolean).join("\n") || undefined,
      descriptionClassName: "whitespace-pre-line",
      duration: UNDO_MS,
      action: { label: t("common.undo"), onClick: run },
      onDismiss: close,
      onAutoClose: close,
    })
  }
}

/** Restore refuses a cell that was planned or marked No plate since. */
const UNDO_CONFLICT_KEYS = new Set([
  "error.plan.cell_occupied",
  "error.plate.cell_unavailable",
])

/** A failed Undo names the conflict instead of the generic restore error. */
export function toastUndoError(err: unknown, t: TFunction) {
  if (err instanceof ApiError && UNDO_CONFLICT_KEYS.has(err.messageKey)) {
    toast.error(t("plan.undo.conflict"))
    return
  }
  toastError(err, t)
}

/**
 * The single undo helper for removing mutations (D22). The returned function
 * takes the `{removed}` body, shows the undo toast named after what happened
 * and, on Undo, restores the snapshot and confirms it. An empty snapshot
 * offers nothing.
 */
export function useUndoableRemoval() {
  const qc = useQueryClient()
  const { t } = useTranslation()
  const offer = useUndoToast()
  const notice = useEditNotice()
  const restore = useMutation({
    mutationFn: (snapshot: PlanSnapshot) => restorePlan(snapshot),
    onSuccess: () => {
      toast.success(t("plan.undo.restored"))
      return invalidatePlanViews(qc)
    },
    onError: (err) => toastUndoError(err, t),
  })

  return function offerUndo(
    { removed, issues }: RemovedResponse & { issues?: EditIssues },
    verb: RemovalVerb
  ) {
    if (removed.plates.length === 0 && removed.sessions.length === 0) {
      notice(issues)
      return
    }
    offer(
      t(REMOVAL_MESSAGE_KEYS[verb]),
      () => restore.mutate(removed),
      undefined,
      { issues }
    )
  }
}

/** A revert token that undoes nothing (no events, no cells). */
export function emptyUndo(undo: Undo | undefined | null): boolean {
  return !undo || (undo.first_event_id === 0 && undo.cells.length === 0)
}

/** One token for several edits made in a row: the event range from the
 *  first to the last, and every cell. */
export function mergeUndo(tokens: Undo[]): Undo {
  const real = tokens.filter((u) => u.first_event_id > 0)
  return {
    first_event_id: real[0]?.first_event_id ?? 0,
    last_event_id: real.at(-1)?.last_event_id ?? 0,
    cells: tokens.flatMap((u) => u.cells),
  }
}

/**
 * The revert-token form of the shared undo toast (hand edits since meal
 * editing 2b): `offerRevert(undo, message, description?)` shows the undo
 * toast and Undo calls `POST /api/plan/revert`. A stale token (409
 * `error.plan.change_stale`) shows its message. An empty token offers
 * nothing. `issues` is the edit's own: a broken rule turns the toast into
 * the edit notice. A `message` of null is an edit that shows no Undo toast
 * (a note, the eaters): only its notice, with the token as its Undo.
 */
export function useRevertUndo() {
  const qc = useQueryClient()
  const { t } = useTranslation()
  const offer = useUndoToast()
  const notice = useEditNotice()
  const revert = useMutation({
    // Several tokens are taken back in order, newest first (a re-plan's
    // run, then the re-plan).
    mutationFn: async (undo: Undo | Undo[]) => {
      for (const u of [undo].flat()) {
        if (!emptyUndo(u)) await revertPlan(u)
      }
    },
    onSuccess: () => {
      toast.success(t("plan.undo.restored"))
      return invalidatePlanViews(qc)
    },
    onError: (err) => {
      void invalidatePlanViews(qc)
      toastUndoError(err, t)
    },
  })
  return function offerRevert(
    undo: Undo | Undo[] | undefined,
    message: string | null,
    description?: string,
    issues?: EditIssues
  ) {
    if (!undo || [undo].flat().every((u) => emptyUndo(u))) {
      notice(issues)
      return
    }
    if (message === null) {
      notice(issues, () => revert.mutate(undo))
      return
    }
    offer(message, () => revert.mutate(undo), description, { issues })
  }
}

/** Clear window: removes every plate in [from, to] and offers Undo. */
export function useClearWindow() {
  const qc = useQueryClient()
  const { t } = useTranslation()
  const offerUndo = useUndoableRemoval()
  return useMutation({
    mutationFn: ({ from, to }: { from: string; to: string }) =>
      clearPlan(from, to),
    onSuccess: (res) => {
      void invalidatePlanViews(qc)
      offerUndo(res, "plan_cleared")
    },
    onError: (err) => toastError(err, t),
  })
}

/**
 * "Plan this meal" on a No plate cell. A date override is dropped so the
 * cell falls back to its weekday default; only when that default is `none`
 * too does it get an explicit `plan` override, so dates are not pinned
 * needlessly.
 */
export function usePlanMeal() {
  const qc = useQueryClient()
  const { t } = useTranslation()
  const offer = useUndoToast()
  return useMutation({
    mutationFn: planCell,
    onSuccess: async (calls, cell) => {
      const refreshed = invalidatePlanViews(qc)
      void qc.invalidateQueries({ queryKey: availabilityKeys.ranges() })
      const issues = await actionIssues(qc, calls, refreshed)
      // Undo brings the cell's mode and note back.
      offer(
        t("plan.meal.undo.planned"),
        () =>
          restoreCell(cell)
            .then(() => afterCellChange(qc))
            .catch((err: unknown) => toastUndoError(err, t)),
        undefined,
        { issues }
      )
    },
    onError: (err) => toastError(err, t),
  })
}

/** Reloads what a cell's mode feeds: the plan views and availability. */
export function afterCellChange(qc: ReturnType<typeof useQueryClient>) {
  void qc.invalidateQueries({ queryKey: availabilityKeys.ranges() })
  return invalidatePlanViews(qc)
}

/** "Plan this day" in the day header: every No plate cell of the day goes
 *  back to Plan, as "Plan this meal" does per cell. */
export function usePlanDay() {
  const qc = useQueryClient()
  const { t } = useTranslation()
  const notice = useEditNotice()
  return useMutation({
    // The calls are sequential and not rolled back: when one fails, the cells
    // before it stay set to Plan and the result says how many.
    mutationFn: async (cells: PlanCell[]) => {
      const todo = cells.filter((c) => c.mode === "none")
      const calls: (EditIssues | undefined)[] = []
      let done = 0
      try {
        for (const c of todo) {
          calls.push(...(await planCell(c)))
          done++
        }
      } catch (err) {
        if (done === 0) throw err
        return { done, calls, total: todo.length, failure: err }
      }
      return { done, calls, total: todo.length, failure: undefined }
    },
    onSuccess: async (res) => {
      void qc.invalidateQueries({ queryKey: availabilityKeys.ranges() })
      const refreshed = invalidatePlanViews(qc)
      notice(await actionIssues(qc, res.calls, refreshed))
      if (res.failure !== undefined) {
        toastError(res.failure, t)
        toast.error(
          t("plan.meal.day_partial", { done: res.done, total: res.total })
        )
      }
      return refreshed
    },
    onError: (err) => {
      void invalidatePlanViews(qc)
      toastError(err, t)
    },
  })
}

/** Sets a No plate cell back to Plan (see usePlanMeal); returns the issues
 *  of each call it made (`actionIssues`). */
export async function planCell(
  cell: PlanCell
): Promise<(EditIssues | undefined)[]> {
  const calls: (EditIssues | undefined)[] = []
  if (cell.source === "override") {
    calls.push(
      (await clearAvailabilityOverride(cell.date, cell.slot_id))?.issues
    )
    const { items } = await getAvailabilityRange(cell.date, cell.date)
    const resolved = items.find((c) => c.slot_id === cell.slot_id)
    // A cell the range doesn't resolve gets the explicit override.
    if (resolved && resolved.mode !== "none") return calls
  }
  const set = await setAvailabilityOverride(cell.date, cell.slot_id, {
    mode: "plan",
  })
  return [...calls, set.issues]
}

/** Undoes planCell: the cell gets back the mode, routine and note it had,
 *  as its own override or, when it had none, from its weekday default. */
export async function restoreCell(prev: PlanCell) {
  if (prev.source === "override") {
    await setAvailabilityOverride(prev.date, prev.slot_id, {
      mode: prev.mode,
      preset_id: prev.preset_id,
      note: prev.note,
    })
    return
  }
  await clearAvailabilityOverride(prev.date, prev.slot_id)
}

/** The reason on a No plate cell ("Eating out"); empty clears it. */
export function useSetNoPlateNote() {
  const qc = useQueryClient()
  const { t } = useTranslation()
  const notice = useEditNotice()
  return useMutation({
    mutationFn: ({ cell, note }: { cell: PlanCell; note: string | null }) =>
      setAvailabilityOverride(cell.date, cell.slot_id, { mode: "none", note }),
    onSuccess: (res) => {
      notice(res.issues)
      void invalidatePlanViews(qc)
      void qc.invalidateQueries({ queryKey: availabilityKeys.ranges() })
    },
    onError: (err) => toastError(err, t),
  })
}

// ── Pin ("Festhalten", plan redesign D2) ──────────────────────────────

/** A plate or a session: either pins or unpins its batch closure (the
 *  server's confirm and unlock). A pinned meal survives re-planning and the
 *  assistant's changes. */
export interface StateTarget {
  kind: "plate" | "session"
  id: number
}

/**
 * Pin: the target's whole batch closure becomes pinned, with the shared undo
 * toast. Undo unpins the same closure.
 */
export function useConfirm() {
  const qc = useQueryClient()
  const { t } = useTranslation()
  const offer = useUndoToast()
  return useMutation({
    mutationFn: ({ kind, id }: StateTarget) =>
      kind === "plate" ? confirmPlate(id) : confirmSession(id),
    onSuccess: (rows, target) => {
      // Undo unpins without a toast of its own: an Undo is not undone.
      offer(
        t("plan.state.confirmed", { count: rows.plate_ids.length }),
        () =>
          void (
            target.kind === "plate"
              ? unlockPlate(target.id)
              : unlockSession(target.id)
          )
            .then(() => invalidatePlanViews(qc))
            .catch((err: unknown) => toastUndoError(err, t)),
        undefined,
        { issues: rows.issues }
      )
      return invalidatePlanViews(qc)
    },
    onError: (err) => toastError(err, t),
  })
}

/** Unpin: the target's whole batch closure is no longer pinned, with the
 *  shared undo toast; Undo pins it again. */
export function useUnlock() {
  const qc = useQueryClient()
  const { t } = useTranslation()
  const offer = useUndoToast()
  return useMutation({
    mutationFn: ({ kind, id }: StateTarget) =>
      kind === "plate" ? unlockPlate(id) : unlockSession(id),
    onSuccess: (rows, target) => {
      offer(
        t("plan.state.unpinned", { count: rows.plate_ids.length }),
        () =>
          void (
            target.kind === "plate"
              ? confirmPlate(target.id)
              : confirmSession(target.id)
          )
            .then(() => invalidatePlanViews(qc))
            .catch((err: unknown) => toastUndoError(err, t)),
        undefined,
        { issues: rows.issues }
      )
      return invalidatePlanViews(qc)
    },
    onError: (err) => toastError(err, t),
  })
}

// ── Mid-week re-plan (§3.2) ───────────────────────────────────────────

/** What re-planning [from, to] would touch. `enabled` false while the
 *  sheet is closed; a changed cell choice keeps the last preview shown
 *  until the new one arrives. */
export function useReplanPreview(
  from: string,
  to: string,
  noneCells: ReplanCell[] = [],
  enabled = true
) {
  return useQuery({
    queryKey: planKeys.replanPreview(from, to, noneCells),
    queryFn: () => getReplanPreview(from, to, noneCells),
    enabled,
    placeholderData: keepPreviousData,
  })
}

/** Re-plan: marks the cells No plate, removes what they free up and, with
 *  `regenerate`, attaches the board to the started run (`?run=`). */
export function useReplan() {
  const qc = useQueryClient()
  const { t } = useTranslation()
  const navigate = useNavigate()
  return useMutation({
    mutationFn: (input: ReplanInput) => replan(input),
    onSuccess: async ({ run_id }) => {
      // The No-plate cells are availability overrides.
      void qc.invalidateQueries({ queryKey: availabilityKeys.ranges() })
      await invalidatePlanViews(qc)
      if (run_id !== null) {
        await navigate({
          to: "/plan",
          search: (prev) => ({ ...prev, run: run_id }),
        })
      }
    },
    onError: (err) => toastError(err, t),
  })
}
