import { UtensilsCrossed } from "lucide-react"

import { imageURL } from "@/lib/image-url"
import type { BoardCell } from "@/lib/plan/board"

/**
 * The tile that follows the pointer while it is dragged (D17): the meal's
 * photo, name and sides, lifted with the sheet shadow and a slight scale.
 * dnd-kit sizes it to the tile it came from.
 */
export function TileGhost({ cell }: { cell: BoardCell }) {
  const src = imageURL(cell.mainImage, null, 480)
  return (
    <div
      aria-hidden
      data-testid="tile-ghost"
      className="flex size-full scale-[1.03] cursor-grabbing flex-col overflow-hidden rounded-[12px] border border-line bg-panel shadow-sheet motion-reduce:scale-100"
    >
      <div className="h-[108px] shrink-0 bg-panel-sunken">
        {src ? (
          <img src={src} alt="" className="size-full object-cover" />
        ) : (
          <span className="grid size-full place-items-center text-ink-muted">
            <UtensilsCrossed className="size-6" strokeWidth={1.5} />
          </span>
        )}
      </div>
      <div className="flex flex-col gap-0.5 px-3 pt-2.5">
        <span className="line-clamp-2 text-[14px] leading-snug font-semibold text-ink">
          {cell.mainName}
        </span>
        {cell.sideText && (
          <span className="truncate text-[12.5px] text-ink-muted">
            {cell.sideText}
          </span>
        )}
      </div>
    </div>
  )
}
