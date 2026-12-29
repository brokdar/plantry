import { describe, expect, it } from "vitest"

import {
  allergenState,
  changedWords,
  withChanges,
  type AllergenState,
  type AllergenWords,
} from "./allergens"

// The same cases as the backend's gates.Allergens.
describe("allergenState", () => {
  it.each<[string, AllergenWords, string[] | undefined, AllergenState]>([
    ["celery", {}, ["celery"], "name"],
    ["celery", {}, [], "nothing"],
    ["celery", {}, undefined, "unknown"],
    ["celery", { celery: false }, ["celery"], "said"],
    ["celery", { celery: true }, undefined, "said"],
    // Milk sugar comes with milk.
    ["lactose", { dairy: true }, [], "dairy"],
    ["lactose", { dairy: false }, ["dairy", "lactose"], "no_dairy"],
    ["lactose", { dairy: true }, undefined, "dairy"],
    ["lactose", { dairy: true, lactose: false }, [], "said"],
    ["dairy", { lactose: true }, [], "lactose"],
    ["dairy", { lactose: true, dairy: false }, [], "said"],
    // "No lactose" says nothing about dairy.
    ["dairy", { lactose: false }, ["dairy"], "name"],
    ["dairy", { lactose: false }, [], "nothing"],
    // Nothing else follows from dairy.
    ["egg", { dairy: true }, [], "nothing"],
  ])("%s with %j, names show %j: %s", (code, words, inName, want) => {
    expect(allergenState(code, words, inName)).toBe(want)
  })
})

describe("changedWords", () => {
  it.each<[AllergenWords, AllergenWords, ReturnType<typeof changedWords>]>([
    [{}, {}, undefined],
    [{ celery: true }, { celery: true }, undefined],
    [{}, { celery: true, egg: false }, { egg: false, celery: true }],
    [{ celery: true, egg: true }, { egg: true }, { celery: null }],
    [{ celery: true }, { celery: false }, { celery: false }],
  ])("%j to %j: %j", (from, to, want) => {
    expect(changedWords(from, to)).toEqual(want)
  })
})

it("withChanges sets, replaces and takes back", () => {
  expect(
    withChanges(
      { dairy: true, egg: true, soy: false },
      { celery: true, egg: null, soy: true }
    )
  ).toEqual({ dairy: true, soy: true, celery: true })
})
