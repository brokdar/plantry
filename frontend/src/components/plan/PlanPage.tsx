import { TipsProvider } from "@/components/tips/Tips"
import { useNavigate } from "@tanstack/react-router"
import { useEffect, useEffectEvent, useMemo, useRef, useState } from "react"
import { useTranslation } from "react-i18next"

import { BatchHighlightProvider } from "@/components/batch/BatchHighlightProvider"
import { CookStrip } from "@/components/batch/CookStrip"
import { AssistantPanel } from "@/components/assistant/AssistantPanel"
import { CopyFromWeekDialog } from "@/components/plan/CopyFromWeekDialog"
import { Button } from "@/components/ui/button"
import type { Plan, ReplanCell } from "@/lib/api/plan"
import { chefPlanning } from "@/lib/chef-settings"
import { inWindow, windowStartFor } from "@/lib/assistant/cells"
import { buildBoard, type BoardCell } from "@/lib/plan/board"
import {
  assistantStream,
  useFocusRequest,
  useReview,
} from "@/lib/stores/assistant-stream"
import {
  isAcceptShortcut,
  isAssistantShortcut,
  isCheatsheetShortcut,
} from "@/lib/plan/keynav"
import { replanFrom } from "@/lib/plan/replan"
import { getRegeneratePreview, setAway, type MealCell } from "@/lib/api/meal"
import { useSetAway } from "@/lib/queries/meal"
import { slotLabel } from "@/lib/slot-label"
import { useGenerate, useRegenerate, useRun } from "@/lib/queries/generation"
import {
  useAccept,
  useClearWindow,
  useDiscard,
  usePlan,
  usePlanDay,
  useRevertUndo,
} from "@/lib/queries/plan"
import { usePlanOpened } from "@/lib/queries/assistant-did"
import { useSettingItems } from "@/lib/queries/settings"
import { useTips } from "@/lib/queries/tips"
import { cn } from "@/lib/utils"

import { Board } from "./Board"
import { AssistantDid } from "./AssistantDid"
import { BoardSkeleton } from "./BoardSkeleton"
import { DiscardDialog } from "./DiscardDialog"
import { DraftBar } from "./DraftBar"
import { EmptyWindow } from "./EmptyWindow"
import { GenerationProgress } from "./GenerationProgress"
import { useAlsoChangedConfirm, type DayAction } from "./MealActions"
import { PlanSheet, type SheetState } from "./PlanSheet"
import { PlanToolbar } from "./PlanToolbar"
import { ReplanSheet } from "./ReplanSheet"
import { ShortcutsDialog } from "./ShortcutsDialog"
import { ThemeBar } from "./ThemeBar"
import { useIsPhone, useIsWide } from "./use-is-phone"
import { WeekLedger } from "./WeekLedger"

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
  return (
    <div
      className={cn(
        "mx-auto flex w-full max-w-[96rem] flex-col gap-4 px-4 py-6 md:px-8 md:py-8",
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
  const [shortcutsOpen, setShortcutsOpen] = useState(false)
  const [discardOpen, setDiscardOpen] = useState(false)
  // The re-plan sheet, the cells it opened with (UX §5.10) and the board
  // cell it was opened from, which gets focus back when it closes.
  const [replan, setReplan] = useState<{
    open: boolean
    cells: ReplanCell[]
    origin?: string
  }>({ open: false, cells: [] })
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
  const wide = useIsWide()
  const settings = useSettingItems()
  // Until the settings load the provider is unknown, not missing: the toggle
  // and `A` work and the panel waits instead of flashing "no provider".
  const providerKnown = settings.data !== undefined
  const assistantEnabled =
    !providerKnown || Boolean(settings.data?.["ai.provider"]?.value)
  // One overlay at a time on a phone: a plate sheet hides the panel.
  const assistantShown = assistant && !(phone && sheet !== null)
  const assistantKeep = assistantShown ? (1 as const) : undefined
  const clearWindow = useClearWindow()
  const slotNames = new Map(
    plan.slots.map((s) => [s.id, slotLabel(t, s.name_key)])
  )
  const slotName = (id: number) => slotNames.get(id) ?? ""
  const { confirm, describe, dialog } = useAlsoChangedConfirm(plan, slotName)
  const away = useSetAway(describe)
  const planDay = usePlanDay()
  const offerRevert = useRevertUndo()
  // The regenerate-day run whose Undo is offered once it finishes.
  const undoRun = useRef<number | null>(null)
  const accept = useAccept()
  const discard = useDiscard()
  const generate = useGenerate()
  const regenerate = useRegenerate()
  const { window: win } = plan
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
  const running =
    runId !== undefined &&
    !runQuery.isError &&
    runQuery.data?.status !== "ok" &&
    runQuery.data?.status !== "error" &&
    runQuery.data?.status !== "partial"
  // The draft run's notes are shown for a generation only: a regenerate's
  // "notes" are the request text ("A different side for Tuesday dinner.").
  const draftRun = useRun(plan.draft?.run_id ?? undefined)
  const toolbarDraft = board.draft
    ? {
        notes: draftRun.data?.kind === "generate" ? board.draft.notes : null,
      }
    : null
  const canReview = board.draft !== null && !board.readOnly
  // The first day a re-plan may touch; null for a past window.
  const from = replanFrom(win)

  const rangeLabel = new Intl.DateTimeFormat(i18n.language, {
    day: "numeric",
    month: "short",
  }).formatRange(parseDate(win.start), parseDate(win.end))

  function acceptAndShop() {
    if (!canReview || running || accept.isPending) return
    const range = { from: win.start, to: win.end }
    accept.mutate(range, {
      onSuccess: () => void navigate({ to: "/shop", search: range }),
    })
  }

  const onKey = useEffectEvent((e: KeyboardEvent) => {
    if (isCheatsheetShortcut(e)) {
      e.preventDefault()
      setShortcutsOpen(true)
    } else if (isAssistantShortcut(e)) {
      if (!assistantEnabled) return
      e.preventDefault()
      setAssistant(!assistantShown)
    } else if (isAcceptShortcut(e) && canReview) {
      e.preventDefault()
      acceptAndShop()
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
    if (sheetCell.current) focusCell(`[data-cell-key="${sheetCell.current}"]`)
  }

  function openCell(cell: BoardCell) {
    // A past window has nothing to do in a cell without a plate.
    if (board.readOnly && !cell.plate) return
    changeSheet({ key: cell.key })
  }

  function openReplan(cells: ReplanCell[], origin?: string) {
    replanOpen.current = true
    setReplan({ open: true, cells, origin })
  }

  /** Mark as No plate: a confirmed plate from today on goes through the
   *  re-plan sheet (its ingredients may be bought, D34); anything else is
   *  marked at once with Undo. */
  function markCell(cell: BoardCell) {
    if (cell.state === "confirmed" && from !== null && cell.date >= from) {
      openReplan([{ date: cell.date, slot_id: cell.slotId }], cell.key)
      return
    }
    awayCells({ cells: [{ date: cell.date, slot_id: cell.slotId }] })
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

  return (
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
            onToggleAssistant={() => setAssistant(!assistantShown)}
            onCopyWeek={() => setCopyOpen(true)}
            onClear={() => clearWindow.mutate({ from: win.start, to: win.end })}
            onShortcuts={() => setShortcutsOpen(true)}
            draft={toolbarDraft}
            draftPlates={plan.draft?.plates ?? 0}
            running={running}
            accepting={accept.isPending}
            onAcceptAndShop={acceptAndShop}
            onRegenerateWeek={() => generate.mutate({ start: win.start })}
            onDiscard={() => setDiscardOpen(true)}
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
            enabled={chefPlanning(settings.data) && !board.readOnly}
          />
          <AssistantDid start={win.start} enabled={chefOn} />
          {plan.week && <WeekLedger week={plan.week} soft={plan.soft} />}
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
            {/* Phones keep the strip; the grid draws the batch lines. */}
            {phone && <CookStrip batches={board.cookStrip} />}
            <div
              ref={boardRef}
              // The overlay panel (768-1279 px) covers the board's right
              // edge: a focused cell scrolls clear of it.
              className={cn(
                assistantShown &&
                  !phone &&
                  !wide &&
                  "[&_[data-cell-focus]]:[scroll-margin-inline-end:380px]"
              )}
            >
              <Board
                plan={plan}
                slotName={slotName}
                onDayAction={board.readOnly || running ? undefined : dayAction}
                board={board}
                targets={plan.targets}
                label={t("plan.board.label", { range: rangeLabel })}
                onOpenCell={openCell}
                onMarkNoPlate={markCell}
                // While a run goes, R/S and the quick actions wait for it.
                onReplace={running ? undefined : replace}
                onDifferentSide={running ? undefined : differentSide}
              />
            </div>
          </BatchHighlightProvider>
          {canReview && (
            <DraftBar
              summary={board.summary}
              disabled={running || accept.isPending}
              onAccept={acceptAndShop}
            />
          )}
          <DiscardDialog
            open={discardOpen}
            onOpenChange={setDiscardOpen}
            plates={plan.draft?.plates ?? 0}
            pending={discard.isPending}
            onDiscard={() =>
              discard.mutate(
                { from: win.start, to: win.end },
                { onSuccess: () => setDiscardOpen(false) }
              )
            }
          />
          <CopyFromWeekDialog
            open={copyOpen}
            onOpenChange={setCopyOpen}
            targetStart={win.start}
            defaultSourceStart={win.prev_start}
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
            onMarkNoPlate={markCell}
            onRegenerateDay={regenerateDay}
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
              onCloseAutoFocus={(e) => {
                if (!replan.origin) return
                e.preventDefault()
                focusCell(`[data-cell-key="${replan.origin}"]`)
              }}
            />
          )}
        </PageFrame>
        <AssistantPanel
          open={assistantShown}
          phone={phone}
          docked={wide}
          enabled={assistantEnabled && providerKnown}
          loading={!providerKnown}
          plan={plan}
          onClose={() => setAssistant(false)}
        />
      </div>
    </TipsProvider>
  )
}
