import { render, screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { beforeEach, describe, expect, it } from "vitest"

import i18n from "@/lib/i18n"
import { buildBoard, type BoardDay } from "@/lib/plan/board"
import { mockPlan } from "@/test/fixtures"

import { DayHeader } from "./DayHeader"

const targets = mockPlan.targets

function dayWith(kcal: number, isToday = false): BoardDay {
  const day = buildBoard(mockPlan, i18n).days.find((d) =>
    d.cells.some((c) => c.plate)
  )!
  return {
    ...day,
    isToday,
    nutrition: {
      ...day.nutrition!,
      target_kcal: 2000,
      macros: { kcal, protein: 120, carbs: 230, fat: 70 },
    },
  }
}

function renderHeader(day: BoardDay) {
  render(<DayHeader day={day} targets={targets} slotNames={new Map()} />)
}

beforeEach(async () => {
  await i18n.changeLanguage("en")
})

describe("DayHeader", () => {
  it("stays quiet on a day in range: no arrow, a neutral bar", () => {
    renderHeader(dayWith(2100))
    const kcal = screen.getByTestId("day-kcal")
    expect(kcal).toHaveAttribute("data-fit", "ok")
    expect(kcal).toHaveTextContent("2,100 / 2,000 kcal")
    expect(kcal.querySelector('[role="img"]')).toBeNull()
    expect(kcal.getAttribute("data-tip")).toMatch(
      /\|On target: at most 10 % above or below\.$/
    )
  })

  it("marks a day more than 10 % off with an amber arrow and says how far", () => {
    renderHeader(dayWith(1500))
    const kcal = screen.getByTestId("day-kcal")
    expect(kcal).toHaveAttribute("data-fit", "low")
    expect(kcal.querySelector('[role="img"]')).toHaveAccessibleName(
      "too little"
    )
    expect(kcal.getAttribute("data-tip")).toMatch(/25 % below target/)
  })

  it("stays without a warning mark on a day that breaks no rule", () => {
    renderHeader(dayWith(2000))
    expect(screen.queryByTestId("day-warning")).not.toBeInTheDocument()
  })

  it("marks a day that breaks a rule as a whole and says which", () => {
    const day = dayWith(2000)
    renderHeader({
      ...day,
      issues: [
        {
          rule: "H2",
          code: "too_many_cook_occasions",
          severity: "violation",
          date: day.date,
          params: { count: 2, max: 1 },
        },
      ],
    })
    const mark = screen.getByTestId("day-warning")
    expect(mark).toHaveAccessibleName(
      `${day.weekday}: 2 cooking occasions on this day; your limit is 1.`
    )
    expect(mark).toHaveAttribute(
      "data-tip",
      "Please check|2 cooking occasions on this day; your limit is 1."
    )
  })

  it("opens the explanation from the keyboard", async () => {
    const day = dayWith(2000)
    renderHeader({
      ...day,
      issues: [
        {
          rule: "H9",
          code: "kcal_below_floor",
          severity: "violation",
          date: day.date,
          params: { kcal: 900, floor_kcal: 1500 },
        },
      ],
    })
    screen.getByTestId("day-warning").focus()
    await userEvent.keyboard("{Enter}")
    expect(await screen.findByTestId("day-warning-popover")).toHaveTextContent(
      "at least 1500 kcal are needed"
    )
  })

  it("says Today in the accent colour for today", () => {
    renderHeader(dayWith(2000, true))
    expect(screen.getByText("Today")).toBeInTheDocument()
    expect(screen.getByTestId("day-header")).toHaveAttribute("data-today")
  })
})
