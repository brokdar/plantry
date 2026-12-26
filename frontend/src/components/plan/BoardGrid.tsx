import { use, useState, type KeyboardEvent } from "react"

import { HighlightedContext } from "@/components/batch/batch-highlight"
import type { PlanTargets } from "@/lib/api/plan"
import type { Board, BoardCell } from "@/lib/plan/board"
import type { Emphasis } from "@/lib/plan/issues"
import {
  cellShortcut,
  handleGridArrowKey,
  readCellPos,
} from "@/lib/plan/keynav"
import { cn } from "@/lib/utils"

import { DayHeader } from "./DayHeader"
import { type DayAction } from "./MealActions"
import { PlateCell } from "./PlateCell"

/** Seven day columns: the whole week where it fits, a scroll with a snap per
 *  day below; on phones one day per screen width (D5, D21). */
const COLUMNS =
  "grid-cols-[repeat(7,minmax(148px,1fr))] max-[700px]:grid-cols-[repeat(7,calc(100vw-72px))]"

export interface BoardLayoutProps {
  board: Board
  targets: PlanTargets | null
  /** Accessible name of the board ("Meal plan, 31 Oct – 6 Nov"). */
  label: string
  onOpenCell: (cell: BoardCell) => void
  /** Keyboard N on a cell. */
  onMarkNoPlate: (cell: BoardCell) => void
  /** Replace an unpinned meal: keyboard R. */
  onReplace?: (cell: BoardCell) => void
  /** Different side on an unpinned meal: keyboard S. */
  onDifferentSide?: (cell: BoardCell) => void
  /** The day header's menu; absent on a read-only board. */
  onDayAction?: (date: string, action: DayAction) => void
  /** Tiles a week hint marks (D10); the others step back. */
  marked?: ReadonlySet<string> | null
  /** The meals and days the open edit notice is about. */
  noticed?: Emphasis | null
}

/**
 * The week board as an ARIA grid (plan redesign D5): seven day columns with
 * their headers (D9), the slots as rows, each slot's name a small label above
 * its row so the tiles get the width. Every tile has one size (D6). Arrow
 * keys move between tiles (one tab stop), Enter opens, N marks No plate, R
 * replaces an unpinned meal and S changes its side.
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
  marked,
  noticed,
  phone = false,
}: BoardLayoutProps & { phone?: boolean }) {
  const rows = board.rows
  const [focusKey, setFocusKey] = useState<string | null>(null)
  const highlighted = use(HighlightedContext)
  const tabKey =
    focusKey && rows.some((r) => r.cells.some((c) => c.key === focusKey))
      ? focusKey
      : rows[0]?.cells[0]?.key
  const slotNames = new Map(rows.map((r) => [r.slotId, r.name]))
  const dayTarget = new Map(
    board.days.map((d) => [d.date, d.nutrition?.target_kcal ?? null])
  )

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
    // Below 1300 px the week scrolls sideways and snaps per day.
    <div className="-mx-1 snap-x snap-mandatory scroll-px-1 overflow-x-auto overscroll-x-contain px-1 pt-1 pb-2">
      <div
        role="grid"
        aria-label={label}
        aria-readonly={board.readOnly || undefined}
        onKeyDown={onKeyDown}
        data-highlight-active={highlighted ? "" : undefined}
        data-marking={marked ? "" : undefined}
        data-board-phone={phone ? "" : undefined}
        className={cn("grid min-w-max gap-2", COLUMNS)}
      >
        <div role="row" className="contents">
          {board.days.map((day) => (
            <DayHeader
              key={day.date}
              day={day}
              targets={targets}
              slotNames={slotNames}
              onAction={onDayAction}
              keepStart={board.readOnly ? undefined : board.start}
              noticed={noticed?.days.has(day.date) ?? false}
            />
          ))}
        </div>
        {rows.map((row, ri) => (
          <div key={row.slotId} role="row" className="contents">
            <div
              role="rowheader"
              className={cn(
                "col-span-full -mb-0.5 px-0.5 pt-1.5 text-[13px] font-semibold text-ink-muted",
                phone && "sr-only"
              )}
            >
              {row.name}
            </div>
            {row.cells.map((cell, ci) => (
              <PlateCell
                key={cell.key}
                cell={cell}
                slotName={row.name}
                readOnly={board.readOnly}
                dnd
                onOpen={onOpenCell}
                pos={`${ri}-${ci}`}
                tabStop={cell.key === tabKey}
                onFocusCell={setFocusKey}
                dayTargetKcal={dayTarget.get(cell.date)}
                marked={marked?.has(cell.key) ?? false}
                noticed={noticed?.cells.has(cell.key) ?? false}
              />
            ))}
          </div>
        ))}
      </div>
    </div>
  )
}
