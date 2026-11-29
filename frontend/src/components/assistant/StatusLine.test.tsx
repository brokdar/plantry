import { act, render, screen } from "@testing-library/react"
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"

import "@/lib/i18n"

import { StatusLine } from "./StatusLine"

describe("StatusLine", () => {
  beforeEach(() => vi.useFakeTimers())
  afterEach(() => vi.useRealTimers())

  it("words the running tool in plain language", () => {
    render(<StatusLine streaming status="get_plan" />)
    const line = screen.getByTestId("assistant-status")
    expect(line).toHaveTextContent("Reading your plan…")
    expect(line).not.toHaveTextContent("get_plan")
  })

  it("counts the elapsed time only after five seconds, hidden from screen readers", () => {
    render(<StatusLine streaming status={null} />)
    expect(screen.queryByTestId("assistant-elapsed")).toBeNull()
    act(() => vi.advanceTimersByTime(4000))
    expect(screen.queryByTestId("assistant-elapsed")).toBeNull()
    act(() => vi.advanceTimersByTime(3000))
    const elapsed = screen.getByTestId("assistant-elapsed")
    expect(elapsed).toHaveTextContent("7 s")
    expect(elapsed).toHaveAttribute("aria-hidden", "true")
  })

  it("starts over with the next turn", () => {
    const { rerender } = render(<StatusLine streaming status={null} />)
    act(() => vi.advanceTimersByTime(8000))
    expect(screen.getByTestId("assistant-elapsed")).toBeInTheDocument()
    rerender(<StatusLine streaming={false} status={null} />)
    expect(screen.queryByTestId("assistant-elapsed")).toBeNull()
    rerender(<StatusLine streaming status={null} />)
    expect(screen.queryByTestId("assistant-elapsed")).toBeNull()
  })

  it("announces Reply ready after a finished turn, never after a failed one", () => {
    const { rerender } = render(<StatusLine streaming status={null} />)
    rerender(<StatusLine streaming={false} status={null} />)
    expect(screen.getByTestId("assistant-status")).toHaveTextContent(
      "Reply ready"
    )

    const failed = render(<StatusLine streaming status={null} failed />)
    failed.rerender(<StatusLine streaming={false} status={null} failed />)
    expect(failed.container).not.toHaveTextContent("Reply ready")
  })
})
