import { Undo2 } from "lucide-react"
import { useTranslation } from "react-i18next"

import { Button } from "@/components/ui/button"
import {
  cellBrief,
  cellChipText,
  cellLongName,
  cellShortName,
  diffText,
  type CellGroup,
  type CellText,
} from "@/lib/assistant/cells"
import type { ChangeCell } from "@/lib/domain/assistantEvents"
import type { ChangeLineState } from "@/lib/stores/assistant-stream"
import { cn } from "@/lib/utils"

interface CellRowProps {
  group: CellGroup
  /** The window the board shows: chips outside it carry the month. */
  window: { start: string; end: string }
  slotKeys?: ReadonlyMap<number, string>
  /** The group's line state (store), over the server's; null: applied. */
  state: ChangeLineState | null
  /** Keep is offered (latest turn, cell not kept yet). */
  keepable: boolean
  /** The change header says the state once for every group: no caption. */
  hideState?: boolean
  /** Undo is offered (the change can be undone at all). */
  undoable: boolean
  onJump: (cell: ChangeCell) => void
  onKeep: (group: CellGroup) => void
  onUndo: (group: CellGroup) => void
}

/** The group's state from the server when no line state overrides it. */
function effective(
  state: ChangeLineState | null,
  server: CellGroup["state"]
): ChangeLineState | null {
  if (state) return state
  return server === "applied" ? null : server
}

/** One undo group of a change in the panel: a chip per cell that jumps to
 *  it on the board, the diff text, and Keep / Undo for the group (UX §5.6).
 *  A group of several cells has one Undo that names the others. */
export function CellRow({
  group,
  window,
  slotKeys,
  state: lineState,
  keepable,
  hideState,
  undoable,
  onJump,
  onKeep,
  onUndo,
}: CellRowProps) {
  const { t, i18n } = useTranslation()
  const ctx: CellText = { t, i18n, slotKeys }
  const state = effective(lineState, group.state)
  const first = group.cells[0]
  const others = group.cells.slice(1).map((c) => cellBrief(c, ctx))
  const diff = group.cells.map((c) => diffText(c, ctx)).join("; ")
  const done = state === "undone"
  const actions = state === null || state === "undoing"
  const trail = (
    <div className="flex shrink-0 items-center gap-1.5">
      {!hideState && done && (
        <span className="text-caption text-ink-muted">
          {t("assistant.undone")}
        </span>
      )}
      {!hideState && state === "stale" && (
        <span
          data-testid="assistant-cell-stale"
          className="text-caption text-ink"
        >
          {t("assistant.cell.state_stale")}
        </span>
      )}
      {!hideState && state === "confirmed" && (
        <span
          data-testid="assistant-cell-blocked"
          className="text-caption text-ink-muted"
        >
          {t("assistant.cell.state_confirmed")}
        </span>
      )}
      {!hideState && state === "nothing_to_undo" && (
        <span className="text-caption text-ink-muted">
          {t("assistant.cell.state_nothing")}
        </span>
      )}
      {actions && keepable && state === null && (
        <Button
          type="button"
          variant="ghost"
          size="sm"
          data-testid="assistant-cell-keep"
          className="h-11 md:pointer-fine:h-7"
          aria-label={t("assistant.cell.keep_name", {
            cell: cellShortName(first, ctx),
          })}
          onClick={() => onKeep(group)}
        >
          {t("assistant.cell.keep")}
        </Button>
      )}
      {actions && undoable && (
        <Button
          type="button"
          variant="outline"
          size="sm"
          disabled={state === "undoing"}
          data-testid="assistant-cell-undo"
          className="h-11 md:pointer-fine:h-7"
          aria-label={t("assistant.cell.undo_name", {
            cell: cellShortName(first, ctx),
            diff,
          })}
          onClick={() => onUndo(group)}
        >
          <Undo2 className="mr-1.5 size-3.5" aria-hidden="true" />
          {state === "undoing"
            ? t("assistant.undoing")
            : others.length > 0
              ? t("assistant.cell.undo_group", {
                  cells: others.join(", "),
                })
              : t("assistant.undo")}
        </Button>
      )}
    </div>
  )
  return (
    <div
      data-testid="assistant-cell-row"
      data-state={state ?? "applied"}
      className="flex flex-col gap-1 py-1.5"
    >
      {group.cells.map((cell, i) => (
        <div key={cell.key} className="flex min-w-0 flex-col gap-1">
          <div className="flex min-w-0 items-center justify-between gap-x-3">
            <button
              type="button"
              data-testid="assistant-cell-chip"
              aria-label={t("assistant.cell.chip_name", {
                cell: cellLongName(cell, ctx),
              })}
              onClick={() => onJump(cell)}
              className="shrink-0 rounded-tag bg-panel-sunken px-2 py-3 text-caption font-semibold text-ink tabular-nums hover:bg-line focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none md:pointer-fine:py-0.5"
            >
              {cellChipText(cell, window, ctx)}
            </button>
            {i === 0 && trail}
          </div>
          <span
            data-testid="assistant-cell-diff"
            className={cn(
              "min-w-0 text-small break-words",
              done ? "text-ink-muted line-through" : "text-ink"
            )}
          >
            {diffText(cell, ctx)}
          </span>
        </div>
      ))}
    </div>
  )
}
