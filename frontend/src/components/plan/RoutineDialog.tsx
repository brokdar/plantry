import { useState } from "react"
import { useTranslation } from "react-i18next"

import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import type { BoardCell } from "@/lib/plan/board"
import { useCreatePreset } from "@/lib/queries/presets"
import { toast } from "@/lib/toast"

/** "Als Routine speichern" from the tile menu (D13): names the routine and
 *  saves the meal as one. */
export function RoutineDialog({
  cell,
  onClose,
  onCloseAutoFocus,
}: {
  cell: BoardCell | null
  onClose: () => void
  onCloseAutoFocus?: (e: Event) => void
}) {
  return (
    <Dialog open={cell !== null} onOpenChange={(o) => !o && onClose()}>
      <DialogContent
        data-testid="routine-dialog"
        onCloseAutoFocus={onCloseAutoFocus}
      >
        {cell?.plate && (
          <RoutineForm key={cell.key} cell={cell} onClose={onClose} />
        )}
      </DialogContent>
    </Dialog>
  )
}

function RoutineForm({
  cell,
  onClose,
}: {
  cell: BoardCell
  onClose: () => void
}) {
  const { t } = useTranslation()
  const create = useCreatePreset()
  const [name, setName] = useState(cell.mainName ?? "")
  function save(e: React.FormEvent) {
    e.preventDefault()
    const trimmed = name.trim()
    if (!trimmed) return
    create.mutate(
      { name: trimmed, plate_ids: [cell.plate!.id] },
      {
        onSuccess: () => {
          toast.success(t("plan.sheet.routine_saved", { name: trimmed }))
          onClose()
        },
      }
    )
  }
  return (
    <form onSubmit={save} className="flex flex-col gap-4">
      <DialogHeader>
        <DialogTitle>{t("plan.menu.routine_save")}</DialogTitle>
        <DialogDescription>{t("plan.menu.routine_tip")}</DialogDescription>
      </DialogHeader>
      <label className="flex flex-col gap-1">
        <span className="text-small text-ink">
          {t("plan.sheet.routine_name")}
        </span>
        <Input
          value={name}
          onChange={(e) => setName(e.target.value)}
          className="h-11 md:pointer-fine:h-9"
          autoFocus
          data-testid="routine-name"
        />
      </label>
      <DialogFooter>
        <Button type="button" variant="outline" onClick={onClose}>
          {t("common.cancel")}
        </Button>
        <Button type="submit" disabled={!name.trim() || create.isPending}>
          {t("plan.sheet.save_routine")}
        </Button>
      </DialogFooter>
    </form>
  )
}
