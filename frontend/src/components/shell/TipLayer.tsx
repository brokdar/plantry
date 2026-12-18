import { useEffect, useRef, useState } from "react"
import { createPortal } from "react-dom"

/** Hover delay before a tooltip shows (D11). */
const DELAY_MS = 250
/** Gap between the element and the tooltip. */
const GAP = 8

interface Shown {
  lines: string[]
  x: number
  y: number
  /** Above the element (default) or below it when there is no room. */
  below: boolean
}

function tipTarget(node: EventTarget | null): HTMLElement | null {
  return node instanceof Element
    ? node.closest<HTMLElement>("[data-tip]")
    : null
}

/**
 * Shows the `data-tip` of the element under a mouse pointer (after 250 ms)
 * or with keyboard focus, first line bold. It hides on scroll, blur, pointer
 * leave and Escape, and never shows for touch or pen: there the detail
 * overlay and the day popover carry the same text (D11). Mounted once in the
 * app shell.
 */
export function TipLayer() {
  const [shown, setShown] = useState<Shown | null>(null)
  const timer = useRef<number | undefined>(undefined)
  const current = useRef<HTMLElement | null>(null)

  useEffect(() => {
    function place(el: HTMLElement) {
      const text = el.dataset.tip
      if (!text) return
      const r = el.getBoundingClientRect()
      const below = r.top < 96
      setShown({
        lines: text.split("|"),
        x: r.left + r.width / 2,
        y: below ? r.bottom + GAP : r.top - GAP,
        below,
      })
    }
    function hide() {
      window.clearTimeout(timer.current)
      current.current = null
      setShown(null)
    }
    function onOver(e: PointerEvent) {
      if (e.pointerType !== "mouse") return
      const el = tipTarget(e.target)
      if (el === current.current) return
      hide()
      if (!el) return
      current.current = el
      timer.current = window.setTimeout(() => place(el), DELAY_MS)
    }
    function onFocus(e: FocusEvent) {
      const el = tipTarget(e.target)
      // Only keyboard focus: a click's focus is not a request for help.
      if (!el || !(e.target as Element).matches(":focus-visible")) return
      hide()
      current.current = el
      place(el)
    }
    function onKey(e: KeyboardEvent) {
      if (e.key === "Escape" && current.current) hide()
    }
    document.addEventListener("pointerover", onOver)
    document.addEventListener("pointerdown", hide)
    document.addEventListener("focusin", onFocus)
    document.addEventListener("focusout", hide)
    document.addEventListener("keydown", onKey)
    window.addEventListener("scroll", hide, { capture: true, passive: true })
    return () => {
      window.clearTimeout(timer.current)
      document.removeEventListener("pointerover", onOver)
      document.removeEventListener("pointerdown", hide)
      document.removeEventListener("focusin", onFocus)
      document.removeEventListener("focusout", hide)
      document.removeEventListener("keydown", onKey)
      window.removeEventListener("scroll", hide, { capture: true })
    }
  }, [])

  if (!shown) return null
  return createPortal(
    <div
      role="tooltip"
      data-testid="tip"
      className="pointer-events-none fixed z-[70] max-w-[300px] animate-in rounded-lg bg-ink px-3 py-2 text-small leading-snug text-ground shadow-sheet duration-150 fade-in-0 motion-reduce:animate-none"
      style={{
        left: Math.min(Math.max(shown.x, 160), window.innerWidth - 160),
        top: shown.y,
        transform: `translate(-50%, ${shown.below ? "0" : "-100%"})`,
      }}
    >
      {shown.lines.map((l, i) =>
        i === 0 ? (
          <b key={i} className="block font-bold">
            {l}
          </b>
        ) : (
          <span key={i} className="block">
            {l}
          </span>
        )
      )}
    </div>,
    document.body
  )
}
