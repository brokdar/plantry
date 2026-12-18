import { useLayoutEffect, useRef, useState } from "react"

/** The width a child needs: its macros' parts side by side, else its own. */
function need(el: Element | undefined): number {
  if (!(el instanceof HTMLElement)) return 0
  if (el.dataset.parts === undefined) return el.offsetWidth
  const parts = [...el.children] as HTMLElement[]
  const gap = parseFloat(getComputedStyle(el).columnGap) || 0
  return (
    parts.reduce((sum, p) => sum + p.offsetWidth, 0) +
    gap * Math.max(0, parts.length - 1)
  )
}

/**
 * Whether a tile's bottom row needs two rows (D7): true when kcal, the
 * macros and the markers do not fit side by side in the row's width. It
 * measures again when the row resizes or its content (`key`) changes.
 */
export function useTwoRows(key: string) {
  const ref = useRef<HTMLDivElement | null>(null)
  const [two, setTwo] = useState(false)
  useLayoutEffect(() => {
    const row = ref.current
    if (!row) return
    const measure = () => {
      const kids = [...row.children]
      const gap = parseFloat(getComputedStyle(row).columnGap) || 0
      const total =
        kids.reduce((sum, k) => sum + need(k), 0) +
        gap * Math.max(0, kids.length - 1)
      // jsdom has no layout: everything measures 0, one row.
      setTwo(row.clientWidth > 0 && total > row.clientWidth)
    }
    measure()
    if (typeof ResizeObserver === "undefined") return
    const ro = new ResizeObserver(measure)
    ro.observe(row)
    return () => ro.disconnect()
  }, [key])
  return [ref, two] as const
}
