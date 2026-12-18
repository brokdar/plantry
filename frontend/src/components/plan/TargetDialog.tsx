import { useState } from "react"
import { useTranslation } from "react-i18next"

import { todayISO } from "@/lib/dates"
import type { Board, BoardCell } from "@/lib/plan/board"
import { cn } from "@/lib/utils"

import { PlanOverlay } from "./PlanOverlay"
import { useIsPhone } from "./use-is-phone"

export type TargetMode = "move" | "copy"

/**
 * "Verschieben nach …" / "Kopieren nach …" (plan redesign D13, D17): the week
 * as a 7×3 grid of targets, the phone's way to move a meal. Moving onto a
 * taken slot swaps the two meals; a copy goes to a free slot. Past days and
 * slots without a meal plan are off.
 */
export function TargetDialog({
  board,
  cell,
  mode,
  where,
  onClose,
  onChoose,
  onCloseAutoFocus,
}: {
  board: Board
  cell: BoardCell | null
  mode: TargetMode
  /** "Mi Abendessen" for a cell. */
  where: (cell: BoardCell) => string
  onClose: () => void
  onChoose: (from: BoardCell, to: BoardCell) => void
  onCloseAutoFocus?: (e: Event) => void
}) {
  const { t } = useTranslation()
  const today = todayISO()
  // While it closes, the overlay keeps the last meal (no empty frame).
  const [last, setLast] = useState(cell)
  if (cell && cell !== last) setLast(cell)
  const from = cell ?? last
  const name = from ? where(from) : ""
  // Phones: a day per row and the slots across, so the grid fits 390 px.
  const phone = useIsPhone()
  const lines = phone
    ? board.days.map((d) => ({
        key: d.date,
        header: `${d.weekdayShort} ${d.dayNumber}`,
        cells: d.cells,
      }))
    : board.rows.map((r) => ({
        key: String(r.slotId),
        header: r.name,
        cells: r.cells,
      }))
  const slotOf = (id: number) =>
    board.rows.find((r) => r.slotId === id)?.name ?? ""
  const usable = (c: BoardCell) =>
    !!from &&
    c.key !== from.key &&
    c.mode === "plan" &&
    c.date >= today &&
    (mode === "move" || c.plate === null)
  return (
    <PlanOverlay
      open={cell !== null}
      onOpenChange={(o) => !o && onClose()}
      title={t(`plan.target.title_${mode}`, { cell: name })}
      description={t(`plan.target.body_${mode}`)}
      testId="target-dialog"
      onCloseAutoFocus={onCloseAutoFocus}
    >
      <div className="overflow-auto px-6 pt-4 pb-6 max-sm:px-4">
        <div
          role="grid"
          aria-label={t(`plan.target.title_${mode}`, { cell: name })}
          className="grid gap-1.5"
          style={{
            gridTemplateColumns: `auto repeat(${lines[0]?.cells.length ?? 1}, minmax(0, 1fr))`,
          }}
        >
          {lines.map((line) => (
            <div role="row" key={line.key} className="contents">
              <div
                role="rowheader"
                className="self-center pr-2 text-[13px] font-semibold text-ink-muted"
              >
                {line.header}
              </div>
              {line.cells.map((c) => {
                const day = board.days.find((d) => d.date === c.date)
                const label =
                  c.mainName ??
                  (c.mode === "plan"
                    ? t("plan.target.free")
                    : (c.presetName ?? t("plan.tile.not_eating")))
                const ok = usable(c)
                return (
                  <button
                    key={c.key}
                    type="button"
                    role="gridcell"
                    disabled={!ok}
                    aria-current={c.key === from?.key ? "true" : undefined}
                    data-testid="target-cell"
                    data-target-key={c.key}
                    onClick={() => {
                      if (!cell) return
                      onChoose(cell, c)
                      onClose()
                    }}
                    className={cn(
                      "flex min-h-14 flex-col items-start gap-0.5 rounded-[10px] border p-2 text-left text-[12.5px] transition-colors duration-150 ease-out focus-visible:ring-2 focus-visible:ring-accent focus-visible:outline-none pointer-coarse:min-h-16",
                      ok
                        ? "border-line bg-panel hover:border-accent hover:bg-panel-sunken"
                        : "border-transparent bg-panel-sunken text-ink-muted opacity-60",
                      c.key === from?.key && "border-ink opacity-100"
                    )}
                  >
                    <b className="text-[12px] text-ink">
                      {phone ? slotOf(c.slotId) : day?.weekdayShort}
                    </b>
                    <span
                      className={cn(
                        "line-clamp-2",
                        c.plate ? "text-ink" : "text-ink-muted"
                      )}
                    >
                      {label}
                    </span>
                  </button>
                )
              })}
            </div>
          ))}
        </div>
      </div>
    </PlanOverlay>
  )
}
