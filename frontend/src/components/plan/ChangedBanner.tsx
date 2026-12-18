import { History, Undo2 } from "lucide-react"
import { useTranslation } from "react-i18next"

import { Button } from "@/components/ui/button"
import { keptKey } from "@/lib/assistant/cells"
import type { BoardCell } from "@/lib/plan/board"
import { useUndoChange } from "@/lib/queries/ai"
import { assistantStream } from "@/lib/stores/assistant-stream"

/** On a plate the assistant changed: what it was, with Keep and Undo (the
 *  same actions as the panel row, and the touch path when the panel is
 *  closed). Renders nothing for an unchanged cell. */
export function ChangedBanner({
  cell,
  onDone,
}: {
  cell: BoardCell
  /** After Undo: the plate is not what the sheet shows any more. */
  onDone?: () => void
}) {
  const { t } = useTranslation()
  const undo = useUndoChange()
  const changed = cell.changed
  if (!changed) return null
  return (
    <div
      data-testid="plate-changed-banner"
      className="flex flex-wrap items-center gap-x-3 gap-y-2 rounded-cell border border-line bg-panel-sunken px-3 py-2 text-small text-ink"
    >
      <History
        className="size-4 shrink-0 text-ink-muted"
        strokeWidth={2}
        aria-hidden="true"
      />
      <p className="min-w-0 flex-1">
        {changed.kind === "cook"
          ? t("plan.sheet.changed_banner_cook", { food: changed.before })
          : changed.before
            ? t("plan.sheet.changed_banner", { before: changed.before })
            : t("plan.sheet.changed_banner_new")}
      </p>
      <div className="flex shrink-0 gap-2">
        <Button
          type="button"
          variant="ghost"
          size="sm"
          data-testid="plate-changed-keep"
          onClick={() =>
            assistantStream.keep([keptKey(cell.key, changed.changeId)])
          }
        >
          {t("assistant.cell.keep")}
        </Button>
        <Button
          type="button"
          variant="outline"
          size="sm"
          data-testid="plate-changed-undo"
          disabled={undo.isPending}
          onClick={() =>
            undo.mutate(
              {
                id: changed.changeId,
                cells: [{ key: cell.key, group: changed.group }],
              },
              { onSuccess: () => onDone?.() }
            )
          }
        >
          <Undo2
            strokeWidth={1.5}
            className="mr-1.5 size-3.5"
            aria-hidden="true"
          />
          {t("assistant.undo")}
        </Button>
      </div>
    </div>
  )
}
