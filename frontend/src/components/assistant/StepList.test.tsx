import { render, screen, within } from "@testing-library/react"
import { describe, expect, it } from "vitest"

import "@/lib/i18n"
import type { Step } from "@/lib/assistant/steps"

import { StepList } from "./StepList"

const step = (i: number, phase: Step["phase"] = "done"): Step => ({
  id: `t${i}`,
  tool: "get_plan",
  phase,
})

describe("StepList", () => {
  it("renders nothing without steps", () => {
    const { container } = render(<StepList steps={[]} />)
    expect(container).toBeEmptyDOMElement()
  })

  it("lists plain sentences with no tool name and is not a live region", () => {
    render(
      <StepList
        steps={[
          step(1),
          { id: "a", tool: "apply_changes", phase: "running" },
          { id: "b", tool: "regenerate", phase: "stopped" },
          { id: "c", tool: "mystery_tool", phase: "error" },
        ]}
      />
    )
    const list = screen.getByTestId("assistant-steps")
    expect(list).not.toHaveAttribute("aria-live")
    expect(list).not.toHaveAttribute("role", "status")
    expect(list.closest("[aria-live]")).toBeNull()
    const rows = within(list).getAllByTestId("assistant-step")
    expect(rows.map((r) => r.dataset.phase)).toEqual([
      "done",
      "running",
      "stopped",
      "error",
    ])
    expect(rows[1]).toHaveTextContent("Updating your plan…")
    expect(rows[2]).toHaveTextContent("Stopped")
    expect(list.textContent).not.toMatch(
      /get_plan|apply_changes|regenerate|mystery_tool/
    )
  })

  it("collapses a long turn to the first two, a count and the last three", () => {
    render(<StepList steps={Array.from({ length: 10 }, (_, i) => step(i))} />)
    expect(screen.getAllByTestId("assistant-step")).toHaveLength(5)
    expect(screen.getByTestId("assistant-steps-more")).toHaveTextContent(
      "5 more steps"
    )
  })
})
