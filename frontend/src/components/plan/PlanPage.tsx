import { TipsProvider } from "@/components/tips/Tips"
import { useQueryClient } from "@tanstack/react-query"
import { useNavigate } from "@tanstack/react-router"
import { useEffect, useEffectEvent, useMemo, useRef, useState } from "react"
import { useTranslation } from "react-i18next"

import { BatchHighlightProvider } from "@/components/batch/BatchHighlightProvider"
import { AssistantPanel } from "@/components/assistant/AssistantPanel"
import type { ChatFocus } from "@/lib/domain/assistantEvents"
import { CopyFromWeekDialog } from "@/components/plan/CopyFromWeekDialog"
import { ShoppingOverlay } from "@/components/shop/ShoppingOverlay"
import { Button } from "@/components/ui/button"
import type { Plan, PlanCell, ReplanCell } from "@/lib/api/plan"
import { chefPlanning } from "@/lib/chef-settings"
import { inWindow, windowStartFor } from "@/lib/assistant/cells"
import { buildBoard, type BoardCell } from "@/lib/plan/board"
import { editEmphasis } from "@/lib/plan/issues"
import {
  assistantStream,
  useFocusRequest,
  useReview,
} from "@/lib/stores/assistant-stream"
import { useEditHighlight } from "@/lib/stores/edit-notice"
import { isAssistantShortcut, isCheatsheetShortcut } from "@/lib/plan/keynav"
import { replanFrom } from "@/lib/plan/replan"
import {
  getRegeneratePreview,
  movePlate,
  setAway,
  type MealCell,
  type Undo,
} from "@/lib/api/meal"
import { useCopyPlate, useMovePlate, useSetAway } from "@/lib/queries/meal"
import { weekdayShort } from "@/lib/plan/format"
import { slotLabel } from "@/lib/slot-label"
import { useGenerate, useRegenerate, useRun } from "@/lib/queries/generation"
import {
  afterCellChange,
  planCell,
  restoreCell,
  useClearWindow,
  useConfirm,
  usePlan,
  usePlanDay,
  usePlanMeal,
  useRevertUndo,
  useUnlock,
} from "@/lib/queries/plan"
import { useDeletePlate } from "@/lib/queries/plates"
import { usePlanOpened } from "@/lib/queries/assistant-did"
import { useSettingItems } from "@/lib/queries/settings"
import { useTips } from "@/lib/queries/tips"
import { toastError } from "@/lib/toast"
import { cn } from "@/lib/utils"

import { Board } from "./Board"
import { AssistantDid } from "./AssistantDid"
import { AssistantFab } from "./AssistantFab"
import { BoardSkeleton } from "./BoardSkeleton"
import { EmptyWindow } from "./EmptyWindow"
import { GenerationProgress } from "./GenerationProgress"
import { PickerDialog, type PickerTab } from "./PickerDialog"
import { PlanCommandsProvider, type TileCommand } from "./plan-commands"
import { RoutineDialog } from "./RoutineDialog"
import { TargetDialog, type TargetMode } from "./TargetDialog"
import { useAlsoChangedConfirm, type DayAction } from "./MealActions"
import { PlanSheet, type SheetState } from "./PlanSheet"
import { PlanToolbar } from "./PlanToolbar"
import { ReplanSheet } from "./ReplanSheet"
import { ShortcutsDialog } from "./ShortcutsDialog"
import { ThemeBar } from "./ThemeBar"
import { useIsPhone } from "./use-is-phone"
import { WeekSummary } from "./WeekSummary"

interface PlanPageProps {
  /** The window start from the URL; undefined opens the anchored window. */
  start?: string
  /** A cell to open its sheet for (`date|slotId`), from `?cell=`. */
  cell?: string
  /** A day to focus (its first cell), from `?day=`. */
  day?: string
  /** The generation the board follows (D35), from `?run=`. */
  run?: number
  /** The assistant panel is open, from `?assistant=1` (D15). */
  assistant?: boolean
}

/**
 * `/plan`: the plan board for one window (UX §5.5, D3). One query
 * (`GET /api/plan`) feeds the toolbar, the cook strip and the board.
 */
export function PlanPage({ start, cell, day, run, assistant }: PlanPageProps) {
  const { t } = useTranslation()
  const plan = usePlan(start)

  if (plan.isPending) {
    return (
      <PageFrame>
        <BoardSkeleton />
      </PageFrame>
    )
  }
  if (plan.isError) {
    return (
      <PageFrame>
        <div role="alert" className="flex flex-col items-start gap-3">
          <p className="text-body text-ink">{t("plan.board.error")}</p>
          <Button variant="outline" onClick={() => void plan.refetch()}>
            {t("common.retry")}
          </Button>
        </div>
      </PageFrame>
    )
  }
  return (
    <PlanView
      plan={plan.data}
      anchored={!start}
      initialCell={cell}
      initialDay={day}
      run={run}
      assistant={assistant === true}
    />
  )
}

function PageFrame({
  children,
  className,
}: {
  children: React.ReactNode
  className?: string
}) {
  // pb-24: the last row scrolls clear of the floating Assistant button
  // (48 px, 16–20 px above the bottom), so its markers stay tappable.
  return (
    <div
      className={cn(
        "mx-auto flex w-full max-w-[96rem] flex-col gap-4 px-4 pt-6 pb-24 md:px-8 md:pt-8",
        className
      )}
    >
      {children}
    </div>
  )
}

function parseDate(iso: string) {
  const [y, m, d] = iso.split("-").map(Number)
  return new Date(y, m - 1, d)
}

function PlanView({
  plan,
  anchored,
  initialCell,
  initialDay,
  run,
  assistant,
}: {
  plan: Plan
  anchored: boolean
  initialCell?: string
  initialDay?: string
  run?: number
  assistant: boolean
}) {
  const { t, i18n } = useTranslation()
  // The cells the assistant changed, marked "was X" until kept or undone.
  const review = useReview()
  const board = useMemo(
    () => buildBoard(plan, i18n, review),
    [plan, i18n, review]
  )
  const boardRef = useRef<HTMLDivElement>(null)
  const [copyOpen, setCopyOpen] = useState(false)
  // Tiles a week hint marks (D10); null marks none.
  const [marked, setMarked] = useState<ReadonlySet<string> | null>(null)
  // The meals the open edit notice is about, outlined while it is open.
  const notice = useEditHighlight()
  const noticed = useMemo(
    () => (notice ? editEmphasis(board, notice.issues) : null),
    [board, notice]
  )
  const [shortcutsOpen, setShortcutsOpen] = useState(false)
  const [shoppingOpen, setShoppingOpen] = useState(false)
  // The tile menu's overlays (D13, D14): the picker, the move/copy target
  // grid and the routine name, each for one cell (by key, so they follow
  // every refetch).
  // `restore`: the cell was switched back to Plan to open the picker; its
  // mode before, which closing without a pick (or the pick's Undo) brings
  // back.
  const [picker, setPicker] = useState<{
    key: string
    tab: PickerTab
    restore?: PlanCell
  } | null>(null)
  // The tile whose menu opened an overlay: focus returns to it (§3).
  const menuTile = useRef<string | null>(null)
  const [target, setTarget] = useState<{
    key: string
    mode: TargetMode
  } | null>(null)
  const [routineKey, setRoutineKey] = useState<string | null>(null)
  const [themeRequest, setThemeRequest] = useState(0)
  // The re-plan sheet, the cells it opened with (UX §5.10) and the board
  // cell it was opened from, which gets focus back when it closes.
  const [replan, setReplan] = useState<{
    open: boolean
    cells: ReplanCell[]
    origin?: string
    /** "Auswärts essen": the cell whose note opens once it went through. */
    note?: string
  }>({ open: false, cells: [] })
  const replanNote = useRef<string | null>(null)
  const replanOpen = useRef(false)
  // Needs attention: the next cell to step to, and the cell the last press
  // focused (the next press opens its sheet).
  const [attention, setAttention] = useState<{
    index: number
    focused: string | null
  }>({ index: 0, focused: null })
  const [sheet, setSheet] = useState<SheetState | null>(
    initialCell ? { key: initialCell } : null
  )
  // The cell the sheet was opened for: focus returns to it on close.
  const sheetCell = useRef<string | null>(initialCell ?? null)
  const navigate = useNavigate()
  const phone = useIsPhone()
  const settings = useSettingItems()
  // Until the settings load the provider is unknown, not missing: the toggle
  // and `A` work and the panel waits instead of flashing "no provider".
  const providerKnown = settings.data !== undefined
  const assistantEnabled =
    !providerKnown || Boolean(settings.data?.["ai.provider"]?.value)
  // One overlay at a time on a phone: a plate sheet hides the panel.
  const assistantShown = assistant && !(phone && sheet !== null)
  const assistantKeep = assistantShown ? (1 as const) : undefined
  // The meal the assistant was opened from; null for the whole week.
  // `start` is the week it was in: another week drops it, since the
  // backend refuses a focus outside the shown window.
  const [focusState, setAssistantFocus] = useState<{
    value: ChatFocus
    label: string
    start: string
  } | null>(null)
  const clearWindow = useClearWindow()
  const slotNames = new Map(
    plan.slots.map((s) => [s.id, slotLabel(t, s.name_key)])
  )
  const slotName = (id: number) => slotNames.get(id) ?? ""
  const { confirm, describe, dialog } = useAlsoChangedConfirm(plan, slotName)
  const away = useSetAway(describe)
  const planDay = usePlanDay()
  const planMeal = usePlanMeal()
  const qc = useQueryClient()
  const pin = useConfirm()
  const unpin = useUnlock()
  const deletePlate = useDeletePlate(describe)
  const movePlateMutation = useMovePlate(describe)
  const copyPlate = useCopyPlate()
  const offerRevert = useRevertUndo()
  // The regenerate-day run whose Undo is offered once it finishes.
  const undoRun = useRef<number | null>(null)
  // A re-plan that started a run: one Undo for both once the run is done.
  const undoReplan = useRef<{ run: number; undo: Undo } | null>(null)
  const generate = useGenerate()
  const regenerate = useRegenerate()
  const { window: win } = plan
  const assistantFocus = focusState?.start === win.start ? focusState : null
  const windowSearch = anchored ? undefined : win.start
  // The Chef is on when the window's tips say so (P11: opening the page is
  // a planning session).
  const chefOn = useTips(win.start).data?.on === true
  usePlanOpened(win.start, chefOn)

  /** Opens or closes the assistant (`?assistant=1`), keeping the rest of
   *  the URL. Closing from inside the panel returns focus to the toggle. */
  function setAssistant(open: boolean) {
    void navigate({
      to: "/plan",
      search: (prev) => ({ ...prev, assistant: open ? 1 : undefined }),
      replace: true,
    })
    if (!open) {
      // A closed panel forgets its meal: the next open is about the week.
      setAssistantFocus(null)
      requestAnimationFrame(() =>
        document.querySelector<HTMLElement>("[data-assistant-toggle]")?.focus()
      )
    }
  }

  // The generation the board follows: the one in the URL, else one the
  // server says is running for this window (a reload re-attaches, D35).
  const runId = run ?? plan.running_run_id ?? undefined
  const runQuery = useRun(runId)
  const finished = runQuery.data
  useEffect(() => {
    if (!finished || finished.id !== undoRun.current) return
    if (finished.status !== "ok" && finished.status !== "partial") return
    undoRun.current = null
    offerRevert(finished.undo, t("plan.meal.undo.regenerated"))
  }, [finished, offerRevert, t])
  useEffect(() => {
    const pending = undoReplan.current
    if (!finished || finished.id !== pending?.run) return
    if (finished.status === "ok" || finished.status === "partial") {
      // The run first: it filled the cells the re-plan freed.
      undoReplan.current = null
      offerRevert(
        finished.undo ? [finished.undo, pending.undo] : pending.undo,
        t("plan.replan.done_filled")
      )
    } else if (finished.status === "error") {
      undoReplan.current = null
      offerRevert(pending.undo, t("plan.replan.done"))
    }
  }, [finished, offerRevert, t])
  const running =
    runId !== undefined &&
    !runQuery.isError &&
    runQuery.data?.status !== "ok" &&
    runQuery.data?.status !== "error" &&
    runQuery.data?.status !== "partial"
  // The first day a re-plan may touch; null for a past window.
  const from = replanFrom(win)

  const rangeLabel = new Intl.DateTimeFormat(i18n.language, {
    day: "numeric",
    month: "short",
  }).formatRange(parseDate(win.start), parseDate(win.end))

  const onKey = useEffectEvent((e: KeyboardEvent) => {
    if (isCheatsheetShortcut(e)) {
      e.preventDefault()
      setShortcutsOpen(true)
    } else if (isAssistantShortcut(e)) {
      if (!assistantEnabled) return
      e.preventDefault()
      setAssistant(!assistantShown)
    }
  })

  useEffect(() => {
    const listener = (e: KeyboardEvent) => onKey(e)
    window.addEventListener("keydown", listener)
    return () => window.removeEventListener("keydown", listener)
  }, [])

  const altSeq = useRef(0)
  const nextAltSeq = () => ++altSeq.current

  /** Something else (keyboard R, quick action): the plate sheet on the
   *  meal's alternatives list. */
  function replace(cell: BoardCell) {
    if (!cell.plate) return
    changeSheet({ key: cell.key, alt: "meal", altSeq: nextAltSeq() })
  }

  /** Change side (keyboard S, quick action): the side's alternatives. */
  function differentSide(cell: BoardCell) {
    if (cell.sideComponentId === null) return
    changeSheet({ key: cell.key, alt: "side", altSeq: nextAltSeq() })
  }

  /** Drops `?run=` once the run is over, so a reload doesn't announce it
   *  again. */
  function runFinished() {
    if (run === undefined) return
    void navigate({
      to: "/plan",
      search: { start: windowSearch, assistant: assistantKeep },
      replace: true,
    })
  }

  // Today's week strip opens the board at a day: focus its first cell.
  useEffect(() => {
    if (!initialDay) return
    const el = boardRef.current?.querySelector<HTMLElement>(
      `[data-cell-key^="${initialDay}|"] [data-cell-focus]`
    )
    el?.scrollIntoView({ block: "nearest", inline: "nearest" })
    el?.focus()
  }, [initialDay])

  // A chip in the assistant panel asks to show a changed cell: switch to its
  // week when it is outside this one, then focus it and replay the pulse. On
  // a phone the panel closes first (one overlay at a time).
  const focusRequest = useFocusRequest()
  // The week a pending request navigated to: another week on a later run
  // means the user paged by hand, so the request is dropped.
  const focusTarget = useRef<{ seq: number; start: string } | null>(null)
  useEffect(() => {
    if (!focusRequest) {
      focusTarget.current = null
      return
    }
    const { key } = focusRequest
    const date = key.split("|")[0]
    const outside = !inWindow(date, win)
    const target = focusTarget.current
    if (target?.seq === focusRequest.seq && target.start !== win.start) {
      assistantStream.clearFocusRequest()
      return
    }
    if (outside || (phone && assistantShown)) {
      focusTarget.current = {
        seq: focusRequest.seq,
        start: outside ? windowStartFor(date, win) : win.start,
      }
      void navigate({
        to: "/plan",
        search: (prev) => ({
          ...prev,
          start: outside ? windowStartFor(date, win) : prev.start,
          assistant: phone ? undefined : prev.assistant,
        }),
        replace: !outside,
      })
      return
    }
    const el = boardRef.current?.querySelector<HTMLElement>(
      `[data-cell-key="${key}"] [data-cell-focus]`
    )
    if (!el) {
      // The week rendered without the cell: nothing to focus, drop it.
      if (boardRef.current?.querySelector("[data-cell-key]")) {
        assistantStream.clearFocusRequest()
      }
      return
    }
    el.scrollIntoView({ block: "nearest", inline: "nearest" })
    el.focus()
    assistantStream.pulseCell(key)
    assistantStream.clearFocusRequest()
  }, [focusRequest, win, phone, assistantShown, navigate, board])

  // A new edit notice brings its meal into view, once.
  const noticeShown = useRef(0)
  useEffect(() => {
    if (!notice || noticeShown.current === notice.seq) return
    const el = boardRef.current?.querySelector("[data-edit-notice]")
    if (!el) return
    noticeShown.current = notice.seq
    el.scrollIntoView({ block: "nearest", inline: "nearest" })
  }, [notice, noticed])

  function focusCell(selector: string) {
    const el = boardRef.current?.querySelector<HTMLElement>(
      `${selector} [data-cell-focus]`
    )
    el?.scrollIntoView({ block: "nearest", inline: "nearest" })
    el?.focus()
  }

  /** The attention count steps through the cells: one press focuses the
   *  next cell, the press after it opens that cell's sheet. */
  function nextWarning() {
    const keys = board.warningCells
    if (keys.length === 0) return
    const { index, focused } = attention
    if (focused && keys.includes(focused)) {
      setAttention({ index, focused: null })
      changeSheet({ key: focused })
      return
    }
    const i = index % keys.length
    focusCell(`[data-cell-key="${keys[i]}"]`)
    setAttention({ index: i + 1, focused: keys[i] })
  }

  /** Opens, switches or closes the sheet. A cell before this window (the
   *  cook cell of a leftover's batch) opens in the previous window. */
  function changeSheet(next: SheetState | null) {
    if (next && next.key.split("|")[0] < win.start) {
      void navigate({
        to: "/plan",
        search: {
          start: win.prev_start,
          cell: next.key,
          assistant: phone ? undefined : assistantKeep,
        },
      })
      return
    }
    if (next) sheetCell.current = next.key
    else if (initialCell) {
      // Drop `?cell=` so a reload does not reopen the sheet.
      void navigate({
        to: "/plan",
        search: { start: windowSearch, assistant: assistantKeep },
        replace: true,
      })
    }
    // One overlay at a time on a phone: the plate sheet replaces the panel.
    if (next && phone && assistant) setAssistant(false)
    setSheet(next)
  }

  function returnFocus() {
    // Mark as No plate moved on to the re-plan sheet: focus stays there.
    if (replanOpen.current) return
    // The overlay hands focus back only once its exit animation ends; by
    // then a menu may have opened (a day's ⋯): taking focus from it would
    // close it again.
    const active = document.activeElement
    if (active && active !== document.body) return
    if (document.querySelector('[role="menu"]')) return
    if (sheetCell.current) focusCell(`[data-cell-key="${sheetCell.current}"]`)
  }

  function openCell(cell: BoardCell) {
    // A past window has nothing to do in a cell without a plate.
    if (board.readOnly && !cell.plate) return
    changeSheet({ key: cell.key })
  }

  function openReplan(cells: ReplanCell[], origin?: string, note?: string) {
    replanOpen.current = true
    replanNote.current = null
    setReplan({ open: true, cells, origin, note })
  }

  /** Mark as No plate: a confirmed plate from today on goes through the
   *  re-plan sheet (its ingredients may be bought, D34); anything else is
   *  marked at once with Undo. */
  function markCell(cell: BoardCell, withNote = false) {
    if (cell.state === "confirmed" && from !== null && cell.date >= from) {
      openReplan(
        [{ date: cell.date, slot_id: cell.slotId }],
        cell.key,
        withNote ? cell.key : undefined
      )
      return
    }
    awayFromMenu(cell, withNote)
  }

  /** Away (a cell or a day) with the also-changed preview first. */
  function awayCells(input: { cells: MealCell[] } | { date: string }) {
    confirm(
      () => setAway(input, true).then((r) => r.also_changed),
      () => away.mutate(input)
    )
  }

  /** Regenerate day: the preview first; when other days change, ask. The
   *  run's Undo is offered once it finishes. */
  function regenerateDay(date: string) {
    confirm(
      () => getRegeneratePreview(win.start, date).then((r) => r.also_changed),
      () =>
        regenerate.mutate(
          { scope: { kind: "day", date }, start: win.start },
          {
            onSuccess: ({ run_id }) => {
              undoRun.current = run_id
            },
          }
        )
    )
  }

  /** The day header's menu. A confirmed plate from the re-plan start on
   *  routes Away all day to the re-plan sheet, as No plate does. */
  function dayAction(date: string, action: DayAction) {
    if (action === "regenerate") {
      regenerateDay(date)
      return
    }
    if (action === "plan") {
      planDay.mutate(plan.cells.filter((c) => c.date === date))
      return
    }
    const confirmed = plan.cells.filter(
      (c) =>
        c.date === date &&
        c.plate?.state === "confirmed" &&
        from !== null &&
        c.date >= from
    )
    if (confirmed.length > 0) {
      openReplan(
        plan.cells
          .filter((c) => c.date === date && c.mode === "plan")
          .map((c) => ({ date: c.date, slot_id: c.slot_id }))
      )
      return
    }
    awayCells({ date })
  }

  const cellByKey = (key: string | null | undefined) =>
    key
      ? board.days.flatMap((d) => d.cells).find((c) => c.key === key)
      : undefined
  const where = (cell: BoardCell) =>
    `${weekdayShort(cell.date, i18n)} ${slotName(cell.slotId)}`

  /** Opens the assistant about a meal, or the whole week without one
   *  (D18). */
  function ask(cell?: BoardCell) {
    if (!assistantEnabled) return
    setAssistantFocus(
      cell
        ? {
            value: { date: cell.date, slot_id: cell.slotId },
            label: cell.mainName
              ? `${where(cell)} · ${cell.mainName}`
              : where(cell),
            start: win.start,
          }
        : null
    )
    setAssistant(true)
  }

  /** Away from the tile menu; "Auswärts essen" opens the cell for its note
   *  once the slot has no meal plan. */
  function awayFromMenu(cell: BoardCell, withNote: boolean) {
    const input = { cells: [{ date: cell.date, slot_id: cell.slotId }] }
    confirm(
      () => setAway(input, true).then((r) => r.also_changed),
      () =>
        away.mutate(input, {
          onSuccess: () => {
            if (withNote) changeSheet({ key: cell.key })
          },
        })
    )
  }

  /** A tile menu's command (D13). */
  function runCommand(cell: BoardCell, command: TileCommand) {
    menuTile.current = cell.key
    switch (command) {
      case "detail":
        return openCell(cell)
      case "replace":
        return setPicker({ key: cell.key, tab: "recipe" })
      case "choose":
        return openPicker(cell, "recipe")
      case "leftover":
        return openPicker(cell, "rest")
      case "use_routine":
        return openPicker(cell, "routine")
      case "side":
        return cell.sideComponentId !== null
          ? differentSide(cell)
          : openCell(cell)
      case "ask": {
        const raw = rawCell(cell)
        // A slot without a meal plan is planned first (with Undo).
        if (cell.mode !== "plan" && raw)
          return planMeal.mutate(raw, { onSuccess: () => ask(cell) })
        return ask(cell)
      }
      case "move":
      case "copy":
        return setTarget({ key: cell.key, mode: command })
      case "pin": {
        if (!cell.plate) return
        const t = { kind: "plate" as const, id: cell.plate.id }
        return cell.state === "confirmed" ? unpin.mutate(t) : pin.mutate(t)
      }
      case "routine":
        return setRoutineKey(cell.key)
      // Pinned or not, the same flow; only a pinned meal from the re-plan
      // start on asks first (its food may be bought, D34).
      case "none":
        return markCell(cell)
      case "out":
        return markCell(cell, true)
      case "remove":
        if (cell.plate) deletePlate.mutate(cell.plate.id)
        return
      case "plan_again": {
        const raw = rawCell(cell)
        if (raw) planMeal.mutate(raw)
        return
      }
    }
  }

  const rawCell = (cell: BoardCell) =>
    plan.cells.find((c) => c.date === cell.date && c.slot_id === cell.slotId)

  /** The picker on an empty slot. A slot without a meal plan (not eating,
   *  away) is switched back to Plan first, as the server places nothing
   *  there; closing the picker without a pick brings its mode back. */
  function openPicker(cell: BoardCell, tab: PickerTab) {
    const raw = rawCell(cell)
    if (cell.mode === "plan" || !raw) {
      setPicker({ key: cell.key, tab })
      return
    }
    planCell(raw)
      .then(() => afterCellChange(qc))
      .then(
        () => setPicker({ key: cell.key, tab, restore: raw }),
        (err: unknown) => toastError(err, t)
      )
  }

  function closePicker(placed: boolean) {
    const prev = picker?.restore
    setPicker(null)
    if (placed || !prev) return
    restoreCell(prev)
      .then(() => afterCellChange(qc))
      .catch((err: unknown) => toastError(err, t))
  }

  /** Overlays opened from a tile menu give focus back to the tile. */
  function focusMenuTile(e: Event) {
    const key = menuTile.current
    if (!key) return
    e.preventDefault()
    menuTile.current = null
    focusCell(`[data-cell-key="${key}"]`)
  }

  /** Moves (a taken target swaps) or copies a meal from the target grid. */
  function placeFromGrid(from: BoardCell, to: BoardCell, mode: TargetMode) {
    if (!from.plate) return
    const id = from.plate.id
    const cell = { date: to.date, slot_id: to.slotId }
    if (mode === "copy") {
      copyPlate.mutate({ id, cells: [cell], as: "fresh" })
      return
    }
    const input = {
      ...cell,
      occupant: to.plate ? ("swap" as const) : undefined,
    }
    confirm(
      () => movePlate(id, input, true).then((r) => r.also_changed),
      () => movePlateMutation.mutate({ id, input })
    )
  }

  const pickerCell = cellByKey(picker?.key) ?? null
  const targetCell = cellByKey(target?.key) ?? null
  const themesOn = chefPlanning(settings.data) && !board.readOnly

  return (
    <PlanCommandsProvider
      value={{ run: runCommand, canAsk: assistantEnabled && !running }}
    >
      <TipsProvider date={win.start}>
        <div className="flex w-full">
          <PageFrame className="min-w-0 flex-1">
            <PlanToolbar
              window={win}
              stats={plan.stats}
              summary={board.summary}
              rangeLabel={rangeLabel}
              readOnly={board.readOnly}
              warningCount={board.warningCells.length}
              onNextWarning={nextWarning}
              assistantOpen={assistantShown}
              assistantEnabled={assistantEnabled}
              onCopyWeek={() => setCopyOpen(true)}
              onClear={() =>
                clearWindow.mutate({ from: win.start, to: win.end })
              }
              onShortcuts={() => setShortcutsOpen(true)}
              onShopping={() => setShoppingOpen(true)}
              running={running}
              onRegenerateWeek={() => generate.mutate({ start: win.start })}
              onAddTheme={
                themesOn ? () => setThemeRequest((n) => n + 1) : undefined
              }
              // Re-plan from today: only the current window (D33).
              onReplan={
                win.is_current && !board.readOnly
                  ? () => openReplan([])
                  : undefined
              }
              progress={
                runId !== undefined && (
                  <GenerationProgress
                    key={runId}
                    run={runQuery.data}
                    failed={runQuery.isError}
                    attention={board.warningCells.length}
                    onFinished={runFinished}
                  />
                )
              }
            />
            <ThemeBar
              start={win.start}
              enabled={themesOn}
              addRequest={themeRequest}
            />
            <AssistantDid start={win.start} enabled={chefOn} />
            <WeekSummary
              // A new window starts with no hint pinned.
              key={win.start}
              plan={plan}
              board={board}
              followed={run}
              freezing={
                settings.data?.["plan.freezing_enabled"]?.value === "true"
              }
              onMark={(keys) => setMarked(keys ? new Set(keys) : null)}
              onAsk={
                assistantEnabled
                  ? (text) => {
                      assistantStream.setDraft(text)
                      ask()
                    }
                  : undefined
              }
            />
            <BatchHighlightProvider>
              {board.empty && !board.readOnly && !running && (
                <EmptyWindow
                  start={win.start}
                  onPlanByHand={() =>
                    focusCell('[data-cell-mode="plan"][data-cell-empty]')
                  }
                  onCopyWeek={() => setCopyOpen(true)}
                  assistantEnabled={assistantEnabled}
                />
              )}
              <div
                ref={boardRef}
                // The assistant's marks last until the next touch of the
                // board (D18).
                onPointerDownCapture={() => assistantStream.keepMarked()}
                onKeyDownCapture={() => assistantStream.keepMarked()}
                // The assistant floats over the board's right edge: a
                // focused cell scrolls clear of it.
                className={cn(
                  assistantShown &&
                    !phone &&
                    "[&_[data-cell-focus]]:[scroll-margin-inline-end:440px]"
                )}
              >
                <Board
                  plan={plan}
                  slotName={slotName}
                  onDayAction={
                    board.readOnly || running ? undefined : dayAction
                  }
                  board={board}
                  label={t("plan.board.label", { range: rangeLabel })}
                  onOpenCell={openCell}
                  onMarkNoPlate={markCell}
                  // While a run goes, R/S and the quick actions wait for it.
                  onReplace={running ? undefined : replace}
                  onDifferentSide={running ? undefined : differentSide}
                  marked={marked}
                  noticed={noticed}
                />
              </div>
            </BatchHighlightProvider>
            <CopyFromWeekDialog
              open={copyOpen}
              onOpenChange={setCopyOpen}
              targetStart={win.start}
              defaultSourceStart={win.prev_start}
            />
            <PickerDialog
              plan={plan}
              cell={pickerCell}
              where={where}
              tab={picker?.tab ?? "recipe"}
              onClose={closePicker}
              onAsk={assistantEnabled ? (c) => ask(c) : undefined}
              restore={
                picker?.restore ? () => restoreCell(picker.restore!) : undefined
              }
              describe={describe}
              onCloseAutoFocus={focusMenuTile}
            />
            <TargetDialog
              board={board}
              cell={targetCell}
              mode={target?.mode ?? "move"}
              where={where}
              onClose={() => setTarget(null)}
              onChoose={(from, to) =>
                placeFromGrid(from, to, target?.mode ?? "move")
              }
              onCloseAutoFocus={focusMenuTile}
            />
            <RoutineDialog
              cell={cellByKey(routineKey) ?? null}
              onClose={() => setRoutineKey(null)}
              onCloseAutoFocus={focusMenuTile}
            />
            <ShoppingOverlay
              range={{ from: win.start, to: win.end }}
              open={shoppingOpen}
              onClose={() => setShoppingOpen(false)}
            />
            <ShortcutsDialog
              open={shortcutsOpen}
              onOpenChange={setShortcutsOpen}
            />
            <PlanSheet
              plan={plan}
              board={board}
              state={sheet}
              running={running}
              onChange={changeSheet}
              onClosed={returnFocus}
            />
            {dialog}
            {from !== null && (
              <ReplanSheet
                open={replan.open}
                onOpenChange={(open) => {
                  replanOpen.current = open
                  setReplan((r) => ({ ...r, open }))
                }}
                plan={plan}
                from={from}
                initialCells={replan.cells}
                onDone={(res) => {
                  replanNote.current = replan.note ?? null
                  if (res.run_id !== null)
                    undoReplan.current = { run: res.run_id, undo: res.undo }
                }}
                onCloseAutoFocus={(e) => {
                  if (!replan.origin) return
                  e.preventDefault()
                  // "Auswärts essen" went through: its note comes next.
                  const note = replanNote.current
                  replanNote.current = null
                  if (note) changeSheet({ key: note })
                  else focusCell(`[data-cell-key="${replan.origin}"]`)
                }}
              />
            )}
          </PageFrame>
          {!assistantShown && (
            <AssistantFab enabled={assistantEnabled} onOpen={() => ask()} />
          )}
          <AssistantPanel
            open={assistantShown}
            phone={phone}
            focus={assistantFocus}
            onClearFocus={() => setAssistantFocus(null)}
            enabled={assistantEnabled && providerKnown}
            loading={!providerKnown}
            plan={plan}
            onClose={() => setAssistant(false)}
          />
        </div>
      </TipsProvider>
    </PlanCommandsProvider>
  )
}
