import { render, screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { describe, expect, it } from "vitest"

import "@/lib/i18n"
import type { Step } from "@/lib/assistant/steps"
import type { StepFact } from "@/lib/domain/assistantEvents"

import { TurnDetails } from "./TurnDetails"

const fact = (over: Partial<StepFact>): StepFact => ({
  run_id: 31,
  seq: 2,
  tool_use_id: "t",
  tool: "get_plan",
  kind: "read",
  text_key: "read_plan",
  params: { from: "2026-11-23", to: "2026-11-29" },
  status: "ok",
  duration_ms: 7000,
  ...over,
})
const steps: Step[] = [
  { id: "1", tool: "get_plan", phase: "done", fact: fact({}) },
  {
    id: "2",
    tool: "apply_changes",
    phase: "done",
    fact: fact({
      tool: "apply_changes",
      kind: "write",
      text_key: "apply_changes",
      params: { count: 3 },
      change_id: 9,
      duration_ms: 7000,
      issues: {
        new: [
          {
            rule: "H1",
            code: "missing_plate",
            severity: "violation",
          },
        ],
        resolved: [],
      },
    }),
  },
  {
    id: "3",
    tool: "apply_changes",
    phase: "error",
    fact: fact({
      tool: "apply_changes",
      kind: "write",
      text_key: "apply_changes",
      status: "error",
      message_key: "error.ai.refused",
      duration_ms: 0,
    }),
  },
]

describe("TurnDetails", () => {
  it("renders nothing for a turn without steps", () => {
    const { container } = render(<TurnDetails steps={[]} runId={5} />)
    expect(container).toBeEmptyDOMElement()
  })

  it("is a collapsed disclosure with the step count and seconds", async () => {
    const user = userEvent.setup()
    render(<TurnDetails steps={steps} runId={31} />)
    const toggle = screen.getByTestId("assistant-details-toggle")
    expect(toggle).toHaveTextContent("Details · 3 steps · 14 s")
    expect(toggle).toHaveAttribute("aria-expanded", "false")
    expect(screen.queryByTestId("assistant-details-panel")).toBeNull()

    await user.click(toggle)
    expect(toggle).toHaveAttribute("aria-expanded", "true")
    expect(toggle).toHaveAttribute(
      "aria-controls",
      screen.getByTestId("assistant-details-panel").id
    )
  })

  it("opens to how I got here: read, checked, changed, failed and the Insights link", async () => {
    const user = userEvent.setup()
    render(<TurnDetails steps={steps} runId={31} />)
    await user.click(screen.getByTestId("assistant-details-toggle"))
    const panel = screen.getByTestId("assistant-details-panel")
    expect(panel).toHaveTextContent("How I got here")
    expect(screen.getByTestId("assistant-details-read")).toHaveTextContent(
      "Read your plan for Mon 23 – Sun 29"
    )
    expect(screen.getByTestId("assistant-details-checked")).toHaveTextContent(
      "New: This meal still needs a plate."
    )
    expect(screen.getByTestId("assistant-details-changed")).toHaveTextContent(
      "Made 3 changes to your plan"
    )
    expect(screen.getByTestId("assistant-details-failed")).toHaveTextContent(
      "The assistant declined this request"
    )
    expect(
      screen.getByTestId("assistant-details-failed")
    ).not.toHaveTextContent("Didn't work:")
    expect(screen.getByTestId("assistant-details-insights")).toHaveAttribute(
      "href",
      "/settings/assistant/insights?run=31"
    )
    expect(panel.textContent).not.toMatch(/apply_changes|get_plan/)
    expect(screen.queryByTestId("assistant-details-legacy")).toBeNull()
  })

  it("a legacy turn says fewer details are kept and shows no seconds or link without a run", async () => {
    const user = userEvent.setup()
    render(
      <TurnDetails
        legacy
        runId={null}
        steps={[{ id: "a", tool: "get_plan", phase: "done" }]}
      />
    )
    const toggle = screen.getByTestId("assistant-details-toggle")
    expect(toggle).toHaveTextContent("Details · 1 step")
    expect(toggle).not.toHaveTextContent(/\d s$/)
    await user.click(toggle)
    expect(screen.getByTestId("assistant-details-legacy")).toHaveTextContent(
      "Older reply: fewer details are kept."
    )
    expect(screen.queryByTestId("assistant-details-insights")).toBeNull()
  })
})
