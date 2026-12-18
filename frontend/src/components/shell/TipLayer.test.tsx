import { act, fireEvent, render, screen } from "@testing-library/react"
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"

import { TipLayer } from "./TipLayer"

function renderTarget() {
  render(
    <>
      <button type="button" data-tip="Pinned|Stays when you re-plan.">
        lock
      </button>
      <TipLayer />
    </>
  )
  return screen.getByRole("button", { name: "lock" })
}

function point(el: Element, pointerType: string) {
  // jsdom has no PointerEvent: a mouse event with the pointer type stands in.
  const e = new MouseEvent("pointerover", { bubbles: true })
  Object.defineProperty(e, "pointerType", { value: pointerType })
  el.dispatchEvent(e)
}

beforeEach(() => vi.useFakeTimers())
afterEach(() => vi.useRealTimers())

describe("TipLayer", () => {
  it("shows a mouse tooltip after 250 ms with its first line bold", () => {
    const el = renderTarget()
    act(() => point(el, "mouse"))
    act(() => vi.advanceTimersByTime(200))
    expect(screen.queryByRole("tooltip")).toBeNull()
    act(() => vi.advanceTimersByTime(60))
    const tip = screen.getByRole("tooltip")
    expect(tip.querySelector("b")).toHaveTextContent("Pinned")
    expect(tip).toHaveTextContent("Stays when you re-plan.")
  })

  it("never shows for touch", () => {
    const el = renderTarget()
    act(() => point(el, "touch"))
    act(() => vi.advanceTimersByTime(500))
    expect(screen.queryByRole("tooltip")).toBeNull()
  })

  it("hides on Escape", () => {
    const el = renderTarget()
    act(() => point(el, "mouse"))
    act(() => vi.advanceTimersByTime(300))
    expect(screen.getByRole("tooltip")).toBeInTheDocument()
    fireEvent.keyDown(document, { key: "Escape" })
    expect(screen.queryByRole("tooltip")).toBeNull()
  })
})
