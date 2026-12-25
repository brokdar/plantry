import { expect, it } from "vitest"

import { middle, wholeZoom } from "./crop"

it("zooms out until the whole photo is in the frame", () => {
  expect(wholeZoom(1200, 900, 4 / 3)).toBeCloseTo(1)
  expect(wholeZoom(600, 900, 4 / 3)).toBeCloseTo(0.5)
  expect(wholeZoom(2400, 900, 4 / 3)).toBeCloseTo(0.5)
})

it("cuts the middle out of a wide and a tall photo", () => {
  expect(middle(2000, 900, 4 / 3)).toEqual({
    x: 400,
    y: 0,
    width: 1200,
    height: 900,
  })
  expect(middle(1200, 1700, 4 / 3)).toEqual({
    x: 0,
    y: 400,
    width: 1200,
    height: 900,
  })
})
