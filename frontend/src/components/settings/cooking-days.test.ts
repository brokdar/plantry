import { describe, expect, it } from "vitest"

import type { TimeSlot } from "@/lib/api/slots"
import { mockKitchen, mockTimeSlots } from "@/test/fixtures"

import {
  cookingConflicts,
  cooksOnWeekdays,
  minutesOfWeek,
  toggleCookDay,
  WEEK,
} from "./cooking-days"

const every = [...WEEK]
const [breakfast, lunch, dinner] = mockTimeSlots as [
  TimeSlot,
  TimeSlot,
  TimeSlot,
]
const fresh = (s: TimeSlot): TimeSlot => ({ ...s, takes_batch: false })

describe("cooking days", () => {
  it("switches a day off and on, Monday first", () => {
    expect(toggleCookDay(every, 3)).toEqual([0, 1, 2, 4, 5, 6])
    expect(toggleCookDay([2, 6], 0)).toEqual([0, 2, 6])
  })

  it("keeps the last day", () => {
    expect(toggleCookDay([6], 6)).toEqual([6])
  })

  it("tells whether a weekday cooks", () => {
    expect(cooksOnWeekdays([2, 6])).toBe(true)
    expect(cooksOnWeekdays([5, 6])).toBe(false)
  })
})

describe("minutesOfWeek", () => {
  it("spreads the weekday and weekend minutes over the days", () => {
    expect(minutesOfWeek(mockKitchen)).toEqual([30, 30, 30, 30, 30, 60, 60])
  })

  it("is the days' own minutes where the household gave them", () => {
    const own = [15, 90, 15, 15, 15, 45, 120]
    expect(minutesOfWeek({ ...mockKitchen, minutes_by_day: own })).toEqual(own)
  })
})

describe("cookingConflicts", () => {
  const of = (input: Partial<Parameters<typeof cookingConflicts>[0]>) =>
    cookingConflicts({
      days: every,
      limit: 7,
      batch: true,
      slots: [breakfast, lunch, dinner],
      ...input,
    })

  it("finds none at the defaults, nor in fresh meals cooked every day", () => {
    expect(of({ slots: mockTimeSlots.map(fresh) })).toEqual({
      cookDays: 7,
      noLeftovers: false,
      freshMeals: [],
      limitWithoutEffect: false,
    })
    expect(of({ batch: false }).noLeftovers).toBe(false)
  })

  it.each([
    ["days without cooking", { days: [2, 6] }, 2],
    ["a limit of cooking days", { limit: 3 }, 3],
  ])("%s need batch cooking", (_, input, cookDays) => {
    expect(of(input).noLeftovers).toBe(false)
    expect(of({ ...input, batch: false })).toMatchObject({
      cookDays,
      noLeftovers: true,
    })
  })

  it("names the lunches and dinners without leftovers when some days don't cook", () => {
    const slots = [fresh(breakfast), lunch, fresh(dinner)]
    const names = (input: Parameters<typeof of>[0]) =>
      of({ slots, ...input }).freshMeals.map((s) => s.name_key)
    // A breakfast without lunch dishes loses nothing on such a day.
    expect(names({ days: [2, 6] })).toEqual(["slot.dinner"])
    expect(names({ limit: 5 })).toEqual(["slot.dinner"])
    // Said once: without batch cooking no meal has leftovers.
    expect(names({ days: [2, 6], batch: false })).toEqual([])
    expect(
      names({ days: [2, 6], slots: [{ ...fresh(dinner), active: false }] })
    ).toEqual([])
  })

  it.each([
    [[2, 6], 1, false],
    [[2, 6], 2, true],
    [[2, 6], 5, true],
    [[2, 6], 7, false],
    [every, 6, false],
  ])("days %j with a limit of %i: without effect %s", (days, limit, want) => {
    expect(of({ days, limit }).limitWithoutEffect).toBe(want)
  })
})
