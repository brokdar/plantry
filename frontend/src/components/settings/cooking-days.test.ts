import { describe, expect, it } from "vitest"

import type { TimeSlot } from "@/lib/api/slots"
import { mockKitchen, mockTimeSlots } from "@/test/fixtures"

import {
  cookingConflicts,
  cooksOnWeekdays,
  minutesOfWeek,
  setCookDay,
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
    expect(setCookDay(every, 3, false)).toEqual([0, 1, 2, 4, 5, 6])
    expect(setCookDay([2, 6], 0, true)).toEqual([0, 2, 6])
    // Another tab did it already: it stays as meant.
    expect(setCookDay([2, 6], 0, false)).toEqual([2, 6])
  })

  it("keeps the last day", () => {
    expect(setCookDay([6], 6, false)).toEqual([6])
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
      sessions: 1,
      batch: true,
      keepDays: 3,
      freezing: false,
      slots: [breakfast, lunch, dinner],
      ...input,
    })

  it("finds none at the defaults, nor in fresh meals cooked every day", () => {
    expect(of({ slots: mockTimeSlots.map(fresh) })).toEqual({
      cookDays: 7,
      limited: false,
      noLeftovers: false,
      freshMeals: [],
      tooLongBreak: 0,
      waitingMeals: [],
      limitWithoutEffect: false,
      sameDishWithoutEffect: false,
      sameDishTooLong: [],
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
    ["Wednesday and Sunday", { days: [2, 6] }, 0],
    ["a weekend, around the week's end", { days: [5, 6] }, 5],
    ["one day", { days: [3] }, 6],
    ["days next to each other at the week's end", { days: [0, 6] }, 5],
    ["a limit Plantry can spread", { limit: 2 }, 0],
    ["a limit it can't", { limit: 1 }, 6],
    ["a limit on days that lie together", { days: [0, 1, 2], limit: 2 }, 4],
    ["leftovers that keep long enough", { days: [5, 6], keepDays: 5 }, 0],
    ["freezing on", { days: [5, 6], freezing: true }, 0],
    ["batch cooking off", { days: [5, 6], batch: false }, 0],
    [
      "no meal that eats leftovers",
      { days: [5, 6], slots: [breakfast, fresh(lunch), fresh(dinner)] },
      0,
    ],
  ])("days without cooking too long for leftovers: %s", (_, input, want) => {
    expect(of(input).tooLongBreak).toBe(want)
  })

  it.each([
    ["a fresh dinner", {}, ["slot.lunch"]],
    ["two sessions", { sessions: 2 }, []],
    ["cooking every day", { days: every }, []],
    ["a weekly limit", { days: every, limit: 3 }, ["slot.lunch"]],
    // The dinner eats what the lunch cooked the same day.
    ["a fresh lunch", { slots: [breakfast, fresh(lunch), dinner] }, []],
    ["both fresh", { slots: [breakfast, fresh(lunch), fresh(dinner)] }, []],
  ])("the meals the one session leaves waiting: %s", (_, input, want) => {
    const got = of({
      days: [2, 6],
      slots: [breakfast, lunch, fresh(dinner)],
      ...input,
    })
    expect(got.waitingMeals.map((s) => s.name_key)).toEqual(want)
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

  const run = (s: TimeSlot, same_dish_days: number) => ({
    ...s,
    same_dish_days,
  })

  it.each([
    ["batch cooking on", {}, false],
    ["batch cooking off", { batch: false }, true],
    ["no meal with days", { batch: false, slots: [run(lunch, 0)] }, false],
    [
      "a meal that is not planned",
      { batch: false, slots: [{ ...run(lunch, 3), active: false }] },
      false,
    ],
  ])("the same dish for days without effect: %s", (_, input, want) => {
    const got = of({ slots: [run(lunch, 5), dinner], ...input })
    expect(got.sameDishWithoutEffect).toBe(want)
  })

  it.each([
    // Cooked at the first of the meals, it lasts for the days after it too.
    ["4 days on leftovers of 3", {}, ["slot.dinner"]],
    ["leftovers of 4 days", { keepDays: 4 }, []],
    ["leftovers of 2 days", { keepDays: 2 }, ["slot.lunch", "slot.dinner"]],
    ["freezing on", { keepDays: 2, freezing: true }, []],
    // Said once: without batch cooking the days do nothing.
    ["batch cooking off", { keepDays: 2, batch: false }, []],
  ])("the same dish for longer than it keeps: %s", (_, input, want) => {
    const got = of({ slots: [run(lunch, 4), run(dinner, 5)], ...input })
    expect(got.sameDishTooLong.map((s) => s.name_key)).toEqual(want)
  })
})
