import { Check, Undo2 } from "lucide-react"
import { useState } from "react"
import { useTranslation } from "react-i18next"

import { Button } from "@/components/ui/button"
import { changeSentence, hiddenOpCount } from "@/lib/assistant/change-text"
import {
  groupKey,
  groupRows,
  inWindow,
  windowStartFor,
  type CellGroup,
} from "@/lib/assistant/cells"
import type { Change, ChangeCell } from "@/lib/domain/assistantEvents"
import type { ChangeLineState } from "@/lib/stores/assistant-stream"

import { CellRow } from "./CellRow"

/** What a change line needs to list its cells as rows. */
export interface CellsContext {
  /** The window the board shows. */
  window: { start: string; end: string }
  slotKeys: ReadonlyMap<number, string>
  /** Group states from the store, `changeId:group`. */
  groupStates: Readonly<Record<string, ChangeLineState>>
  /** Whether Keep is offered for this cell of this change. */
  keepable: (changeId: number, cellKey: string) => boolean
  onJump: (cell: ChangeCell) => void
  onKeep: (changeId: number, group: CellGroup) => void
  onUndoGroup: (changeId: number, group: CellGroup) => void
}

interface ChangeLineProps {
  change: Change
  /** null while the change can still be undone. */
  state: ChangeLineState | null
  onUndo: (id: number) => void
  /** Persisted turns caption "Undone" once per turn instead of per line. */
  hideUndoneLabel?: boolean
  /** Lists the change's cells as rows; without it, or for a change without
   *  cells, the line is the single sentence with one Undo. */
  cells?: CellsContext
}

/** One applied agent write as a sentence with its Undo (D16). The button
 *  stays until the change is undone or later edits make a revert unsafe.
 *  A change of more than three ops shows the first three and a "+N more"
 *  toggle that expands the full list. */
export function ChangeLine({
  change,
  state,
  onUndo,
  hideUndoneLabel,
  cells,
}: ChangeLineProps) {
  const { t, i18n } = useTranslation()
  const [expanded, setExpanded] = useState(false)
  const hidden = hiddenOpCount(change)
  const sentence = changeSentence(t, i18n, change, { allOps: true })
  const useShort = cells !== undefined && (change.cells?.length ?? 0) > 0
  const shown = useShort
    ? changeSentence(t, i18n, change, { short: true })
    : hidden > 0
      ? changeSentence(t, i18n, change, { allOps: expanded, omitMore: true })
      : sentence
  const blocked =
    state === "confirmed" ||
    (state === null && change.undo_blocked === "confirmed")
  const groups = cells ? groupRows(change) : []
  const withRows = cells !== undefined && groups.length > 0
  // Undo all stays while some group is still open.
  const open =
    !withRows ||
    groups.some((g) => {
      const gs = cells.groupStates[groupKey(change.id, g.group)]
      return (gs ?? (g.state === "applied" ? null : g.state)) === null
    })
  const rowStates = groups.map((g) => {
    const gs = withRows ? cells.groupStates[groupKey(change.id, g.group)] : null
    return gs ?? state ?? (g.state === "applied" ? null : g.state)
  })
  // Every group in the same closed state: the header says it once.
  const uniform =
    withRows &&
    rowStates.length > 0 &&
    rowStates[0] !== null &&
    rowStates.every((x) => x === rowStates[0])
      ? rowStates[0]
      : null
  const outside =
    withRows && change.cells!.every((c) => !inWindow(c.date, cells.window))
      ? change.cells![0]
      : undefined
  const weekOf = outside
    ? new Intl.DateTimeFormat(i18n.language, {
        day: "numeric",
        month: "short",
      }).format(
        new Date(`${windowStartFor(outside.date, cells!.window)}T12:00:00`)
      )
    : null
  return (
    <div
      data-testid="assistant-change"
      data-change-id={change.recorded ? change.id : undefined}
      data-state={state ?? "applied"}
      className="rounded-cell border border-line bg-panel px-3 py-2 text-small text-ink"
    >
      <div className="flex items-center justify-between gap-3">
        <span className="flex min-w-0 items-center gap-2">
          <Check className="size-4 shrink-0 text-success" aria-hidden="true" />
          <span>
            <span
              data-testid="assistant-change-text"
              className={
                state === "undone" ? "text-ink-muted line-through" : ""
              }
            >
              {shown}
            </span>
            {hidden > 0 && !useShort && (
              <button
                type="button"
                data-testid="assistant-change-more"
                aria-expanded={expanded}
                onClick={() => setExpanded((v) => !v)}
                className="ml-1 rounded-tag px-1.5 py-3.5 text-caption text-ink-muted underline underline-offset-2 hover:text-ink focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none md:pointer-fine:py-0.5"
              >
                {expanded
                  ? t("assistant.change.show_less")
                  : t("assistant.change.op_more", { count: hidden })}
              </button>
            )}
          </span>
        </span>
        {uniform === "stale" && state !== "stale" && (
          <span
            data-testid="assistant-change-stale"
            className="max-w-[45%] text-right text-caption text-ink"
          >
            {t("assistant.stale")}
          </span>
        )}
        {uniform === "confirmed" && !blocked && (
          <span
            data-testid="assistant-change-blocked"
            className="max-w-[45%] text-right text-caption text-ink-muted"
          >
            {t("assistant.change.blocked_confirmed")}
          </span>
        )}
        {uniform === "nothing_to_undo" && state !== "nothing_to_undo" && (
          <span
            data-testid="assistant-change-nothing"
            className="max-w-[45%] text-right text-caption text-ink-muted"
          >
            {t("assistant.nothing_to_undo")}
          </span>
        )}
        {(state === "undone" || (uniform === "undone" && state === null)) &&
          !hideUndoneLabel && (
            <span className="shrink-0 text-caption text-ink-muted">
              {t("assistant.undone")}
            </span>
          )}
        {blocked && (
          <span
            data-testid="assistant-change-blocked"
            className="max-w-[45%] text-right text-caption text-ink-muted"
          >
            {t("assistant.change.blocked_confirmed")}
          </span>
        )}
        {state === "stale" && (
          <span
            data-testid="assistant-change-stale"
            className="max-w-[45%] text-right text-caption text-ink"
          >
            {t("assistant.stale")}
          </span>
        )}
        {state === "nothing_to_undo" && (
          <span
            data-testid="assistant-change-nothing"
            className="max-w-[45%] text-right text-caption text-ink-muted"
          >
            {t("assistant.nothing_to_undo")}
          </span>
        )}
        {!change.recorded && (
          <span
            data-testid="assistant-change-unrecorded"
            className="max-w-[45%] text-right text-caption text-ink"
          >
            {t("assistant.not_recorded")}
          </span>
        )}
        {!blocked &&
          open &&
          (state === null || state === "undoing") &&
          change.undoable && (
            <Button
              type="button"
              variant="outline"
              size="sm"
              disabled={state === "undoing"}
              onClick={() => onUndo(change.id)}
              data-testid="assistant-change-undo"
              className="h-11 shrink-0 md:pointer-fine:h-7"
              aria-label={`${t("assistant.undo")}: ${sentence}`}
            >
              <Undo2 className="mr-1.5 size-3.5" aria-hidden="true" />
              {state === "undoing"
                ? t("assistant.undoing")
                : withRows
                  ? t("assistant.change.undo_all")
                  : t("assistant.undo")}
            </Button>
          )}
      </div>
      {weekOf && (
        <p className="mt-1 text-caption text-ink-muted">
          {t("assistant.change.week_of", { date: weekOf })}
        </p>
      )}
      {withRows && (
        <div className="mt-1 divide-y divide-line">
          {groups.map((g) => (
            <CellRow
              key={g.group}
              group={g}
              window={cells.window}
              slotKeys={cells.slotKeys}
              state={cells.groupStates[groupKey(change.id, g.group)] ?? state}
              hideState={
                uniform !== null && !(uniform === "undone" && hideUndoneLabel)
              }
              keepable={g.cells.some((c) => cells.keepable(change.id, c.key))}
              undoable={change.undoable && change.undo_blocked === null}
              onJump={cells.onJump}
              onKeep={(grp) => cells.onKeep(change.id, grp)}
              onUndo={(grp) => cells.onUndoGroup(change.id, grp)}
            />
          ))}
        </div>
      )}
    </div>
  )
}
