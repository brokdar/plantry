import { render, screen } from "@testing-library/react"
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

  it("says Today in the accent colour for today", () => {
    renderHeader(dayWith(2000, true))
    expect(screen.getByText("Today")).toBeInTheDocument()
    expect(screen.getByTestId("day-header")).toHaveAttribute("data-today")
  })
})
