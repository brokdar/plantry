import { useLayoutEffect, useRef, type RefObject } from "react"

/** The cell element that last showed each plate. Grid cells keep their
 *  place, only their meal changes, so the old cell's position now is where
 *  the plate came from. */
const shownIn = new Map<number, HTMLElement>()

const reduced = () =>
  window.matchMedia?.("(prefers-reduced-motion: reduce)").matches ?? false

function replay(el: HTMLElement) {
  el.removeAttribute("data-pulse")
  void el.offsetWidth
  el.setAttribute("data-pulse", "")
}

/**
 * Motion for a board tile after a change (plan redesign §3):
 * - a plate that moved here from another cell slides in from there (FLIP),
 *   for moves, swaps and their Undo;
 * - a tile whose meal changed pulses once: placed, moved, swapped,
 *   replaced or undone.
 * Nothing plays on mount (week change, layout switch). Reduced motion keeps
 * the pulse (it is off in CSS) and skips the slide.
 */
export function useTileMotion(
  el: RefObject<HTMLElement | null>,
  plateId: number | null,
  signature: string
) {
  const seen = useRef(signature)
  const id = useRef(plateId)
  useLayoutEffect(() => {
    const node = el.current
    id.current = plateId
    if (!node) return
    if (plateId !== null) {
      const from = shownIn.get(plateId)
      shownIn.set(plateId, node)
      if (from && from !== node && from.isConnected && !reduced()) {
        const a = from.getBoundingClientRect()
        const b = node.getBoundingClientRect()
        node.animate(
          [
            {
              transform: `translate(${a.left - b.left}px, ${a.top - b.top}px)`,
            },
            { transform: "none" },
          ],
          { duration: 220, easing: "cubic-bezier(0.2, 0, 0, 1)" }
        )
      }
    }
    if (seen.current === signature) return
    seen.current = signature
    replay(node)
  }, [el, plateId, signature])
  // Forget the cell on unmount only: a change of plate must keep the old
  // entry until the cell the plate moved to has read it.
  useLayoutEffect(() => {
    const node = el.current
    return () => {
      const p = id.current
      if (p !== null && shownIn.get(p) === node) shownIn.delete(p)
    }
  }, [el])
}
