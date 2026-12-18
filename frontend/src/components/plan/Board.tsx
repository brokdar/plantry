import {
  DndContext,
  DragOverlay,
  MouseSensor,
  pointerWithin,
  TouchSensor,
  useSensor,
  useSensors,
  type DragEndEvent,
  type DragStartEvent,
} from "@dnd-kit/core"
import { useRef, useState } from "react"
import { useTranslation } from "react-i18next"

import { useBatchHighlight } from "@/components/batch/batch-highlight"
import { movePlate, type Occupant } from "@/lib/api/meal"
import type { Plan } from "@/lib/api/plan"
import type { BoardCell } from "@/lib/plan/board"
import { useCopyPlate, useMovePlate } from "@/lib/queries/meal"
import { toast } from "@/lib/toast"

import { BoardGrid, type BoardLayoutProps } from "./BoardGrid"
import { useAlsoChangedConfirm } from "./MealActions"
import { TileGhost } from "./TileGhost"
import { useIsPhone } from "./use-is-phone"

function cellOf(data: unknown): BoardCell | undefined {
  return (data as { cell?: BoardCell } | undefined)?.cell
}

/**
 * The board: the week grid, one day per screen width on phones (D21). Owns
 * drag and drop (D17): a drag moves the plate onto an empty cell and swaps
 * it with the meal of a taken one, both with Undo and the also-changed
 * preview when other meals change. Holding Ctrl, ⌘ or ⌥ when the drag
 * starts copies the plate as a fresh meal through restore (empty cells
 * only). Drops onto No plate cells are refused before any request. The
 * dragged tile follows the pointer as a lifted copy; its cell keeps a
 * dashed placeholder.
 */
export function Board({
  plan,
  slotName,
  ...props
}: BoardLayoutProps & { plan: Plan; slotName: (id: number) => string }) {
  const { t } = useTranslation()
  const phone = useIsPhone()
  const { confirm, describe, dialog } = useAlsoChangedConfirm(plan, slotName)
  const move = useMovePlate(describe)
  const copyPlate = useCopyPlate()
  const copy = useRef(false)
  const [dragged, setDragged] = useState<BoardCell | null>(null)
  const { hold } = useBatchHighlight()

  const sensors = useSensors(
    // A short move separates a drag from a click that opens the cell.
    useSensor(MouseSensor, { activationConstraint: { distance: 6 } }),
    // Touch needs a press-and-hold so swiping still scrolls.
    useSensor(TouchSensor, {
      activationConstraint: { delay: 250, tolerance: 5 },
    })
  )

  /** Moves `from`'s plate to `to` (a taken `to` swaps), previewing what
   *  else changes first. */
  function moveTo(from: BoardCell, to: BoardCell, occupant?: Occupant) {
    const id = from.plate!.id
    const input = { date: to.date, slot_id: to.slotId, occupant }
    confirm(
      () => movePlate(id, input, true).then((r) => r.also_changed),
      () => move.mutate({ id, input })
    )
  }

  function onDragStart(e: DragStartEvent) {
    const a = e.activatorEvent as MouseEvent | TouchEvent | null
    copy.current = !!a && (a.ctrlKey || a.metaKey || a.altKey)
    const cell = cellOf(e.active.data.current) ?? null
    setDragged(cell)
    // The batch stays highlighted for the whole drag (D17).
    if (cell?.badge)
      hold({ sessionId: cell.badge.sessionId, colour: cell.badge.colour })
  }

  function onDragEnd(e: DragEndEvent) {
    setDragged(null)
    hold(null)
    const from = cellOf(e.active.data.current)
    const to = cellOf(e.over?.data.current)
    if (!from?.plate || !to || to.key === from.key) return
    if (to.mode === "none") {
      toast.error(t("plan.dnd.reject_no_plate"))
      return
    }
    if (to.plate) {
      if (copy.current) {
        toast.error(t("plan.dnd.reject_occupied"))
        return
      }
      moveTo(from, to, "swap")
      return
    }
    if (copy.current) {
      // The same copy as the menu's, with Undo.
      copyPlate.mutate({
        id: from.plate.id,
        cells: [{ date: to.date, slot_id: to.slotId }],
        as: "fresh",
      })
    } else {
      moveTo(from, to)
    }
  }

  return (
    <DndContext
      sensors={sensors}
      collisionDetection={pointerWithin}
      onDragStart={onDragStart}
      onDragEnd={onDragEnd}
      onDragCancel={() => {
        setDragged(null)
        hold(null)
      }}
    >
      <BoardGrid {...props} phone={phone} />
      <DragOverlay
        // No fly-back: the meal lands where it was dropped (the tile FLIPs
        // there once the move is saved; a cancelled drag just reappears).
        dropAnimation={null}
      >
        {dragged && <TileGhost cell={dragged} />}
      </DragOverlay>
      {dialog}
    </DndContext>
  )
}
