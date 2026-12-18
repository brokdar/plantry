import { use, useState, type KeyboardEvent } from "react"
import { useTranslation } from "react-i18next"

import { BatchLanes, LANE_REM } from "@/components/batch/BatchLanes"
import { HighlightedContext } from "@/components/batch/batch-highlight"
import { DayMeter } from "@/components/batch/DayMeter"
import type { PlanTargets } from "@/lib/api/plan"
import { dayMeterTargets } from "@/lib/plan/ledger"
import type { Board, BoardCell } from "@/lib/plan/board"
import {
  cellShortcut,
  handleGridArrowKey,
  readCellPos,
} from "@/lib/plan/keynav"
import { cn } from "@/lib/utils"

import { DayMenu, type DayAction } from "./MealActions"
import { LightMark } from "./LightMark"
import { PlateCell } from "./PlateCell"

/** The meal column plus seven day columns; the batch lanes reuse it so the
 *  lines land on the day columns. */
const COLUMNS =
  "grid-cols-[6rem_repeat(7,calc((100cqw-7rem)/4.5))] lg:grid-cols-[7rem_repeat(7,minmax(0,1fr))]"

export interface BoardLayoutProps {
  board: Board
  targets: PlanTargets | null
  /** Accessible name of the board ("Meal plan, 31 Oct – 6 Nov"). */
  label: string
  onOpenCell: (cell: BoardCell) => void
  /** Keyboard N on a cell. */
  onMarkNoPlate: (cell: BoardCell) => void
  /** Replace an unpinned meal: keyboard R and the hover quick action (D33). */
  onReplace?: (cell: BoardCell) => void
  /** Different side on an unpinned meal: keyboard S and the quick action. */
  onDifferentSide?: (cell: BoardCell) => void
  /** The day header's menu (Away all day, Plan this day, Regenerate day);
   *  absent on a read-only board. */
  onDayAction?: (date: string, action: DayAction) => void
}

/**
 * The board as a real ARIA grid (UX §5.5, §8): days as columns starting on
 * the shopping day, meals as rows, with column and row headers. From 1024 px
 * all seven days fit; between 768 and 1023 px four days show and the rest
 * swipe in, snapping per day, with the day headers and the meal column
 * sticky. Arrow keys move between cells (one tab stop), Enter opens, N marks
 * No plate, R replaces an unpinned meal and S changes its side.
 */
export function BoardGrid({
  board,
  targets,
  label,
  onOpenCell,
  onMarkNoPlate,
  onReplace,
  onDifferentSide,
  onDayAction,
}: BoardLayoutProps) {
  const { t } = useTranslation()
  const rows = board.rows.filter((r) => !r.collapsed)
  const [focusKey, setFocusKey] = useState<string | null>(null)
  const highlighted = use(HighlightedContext)
  const tabKey =
    focusKey && rows.some((r) => r.cells.some((c) => c.key === focusKey))
      ? focusKey
      : rows[0]?.cells[0]?.key

  function onKeyDown(e: KeyboardEvent<HTMLDivElement>) {
    if (handleGridArrowKey(e, { rows: rows.length, cols: board.days.length }))
      return
    const action = cellShortcut(e)
    if (!action || board.readOnly) return
    const pos = readCellPos(e.target)
    const cell = pos ? rows[pos.row]?.cells[pos.col] : undefined
    if (!cell) return
    const unpinned = cell.state === "draft"
    if (action === "no_plate" && cell.mode !== "none") {
      e.preventDefault()
      onMarkNoPlate(cell)
    } else if (action === "replace" && unpinned && onReplace) {
      e.preventDefault()
      onReplace(cell)
    } else if (
      action === "side" &&
      unpinned &&
      cell.sideComponentId !== null &&
      onDifferentSide
    ) {
      e.preventDefault()
      onDifferentSide(cell)
    }
  }

  return (
    // The scroll box: below 1024 px it scrolls sideways (4½ days visible,
    // so the cut-off fifth hints at the rest) and vertically, so the day
    // headers can stick inside it.
    <div className="@container max-h-[70dvh] snap-x snap-mandatory scroll-pl-24 overflow-auto overscroll-x-contain lg:max-h-none lg:overflow-visible">
      <div
        data-highlight-active={highlighted ? "" : undefined}
        className="relative w-fit min-w-full"
      >
        <div
          role="grid"
          aria-label={label}
          aria-readonly={board.readOnly || undefined}
          onKeyDown={onKeyDown}
          className={cn("grid gap-1 p-1", COLUMNS)}
        >
          <div role="row" className="contents">
            <div
              role="columnheader"
              className="sticky top-0 left-0 z-20 bg-ground"
            >
              <span className="sr-only">{t("plan.board.meal_column")}</span>
            </div>
            {board.days.map((day) => (
              <div
                key={day.date}
                role="columnheader"
                aria-label={`${day.weekday} ${day.dayNumber}`}
                className="sticky top-0 z-10 flex h-14 snap-start flex-col gap-0.5 bg-ground px-1 pt-1"
              >
                <span
                  className={cn(
                    "flex items-baseline gap-1.5 text-small",
                    day.isToday
                      ? "font-bold text-accent"
                      : "font-medium text-ink-muted"
                  )}
                  aria-current={day.isToday ? "date" : undefined}
                >
                  <span>{day.weekdayShort}</span>
                  <span
                    className={cn(
                      "text-body font-semibold tabular-nums",
                      day.isToday ? "text-accent" : "text-ink"
                    )}
                  >
                    {day.dayNumber}
                  </span>
                  {day.light && (
                    <LightMark label={day.light} hearty={day.hearty} />
                  )}
                  {onDayAction && (
                    <span className="ml-auto">
                      <DayMenu
                        label={`${day.weekday} ${day.dayNumber}`}
                        onAction={(a) => onDayAction(day.date, a)}
                      />
                    </span>
                  )}
                </span>
                {day.nutrition && (
                  <DayMeter
                    day={day.nutrition}
                    targets={dayMeterTargets(targets, day.nutrition)}
                    className="min-h-8"
                  />
                )}
              </div>
            ))}
          </div>

          {board.cookStrip.length > 0 && (
            <div
              aria-hidden="true"
              className="col-span-full"
              style={{ height: `${board.cookStrip.length * LANE_REM}rem` }}
            />
          )}

          {board.rows.map((row) =>
            row.collapsed ? (
              <div key={row.slotId} role="row" className="contents">
                <div
                  role="rowheader"
                  className="sticky left-0 z-10 flex items-center bg-ground pr-2 text-body font-semibold text-ink-muted"
                >
                  {row.name}
                </div>
                <div
                  role="gridcell"
                  aria-colspan={board.days.length}
                  className="col-span-7 flex min-h-11 items-center rounded-cell px-2 text-small text-ink-muted"
                >
                  {row.collapsed}
                </div>
              </div>
            ) : (
              <div key={row.slotId} role="row" className="contents">
                <div
                  role="rowheader"
                  className="sticky left-0 z-10 flex items-start bg-ground pt-2 pr-2 text-body font-semibold text-ink-muted"
                >
                  {row.name}
                </div>
                {row.cells.map((cell, ci) => (
                  <PlateCell
                    key={cell.key}
                    cell={cell}
                    layout="grid"
                    readOnly={board.readOnly}
                    dnd
                    onOpen={onOpenCell}
                    onReplace={onReplace}
                    onDifferentSide={onDifferentSide}
                    pos={`${rows.indexOf(row)}-${ci}`}
                    tabStop={cell.key === tabKey}
                    onFocusCell={setFocusKey}
                  />
                ))}
              </div>
            )
          )}
        </div>
        <BatchLanes
          batches={board.cookStrip}
          days={board.days}
          columns={COLUMNS}
        />
      </div>
    </div>
  )
}
