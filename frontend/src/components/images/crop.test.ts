import { expect, it } from "vitest"

import { wholeZoom } from "./crop"

it("zooms out until the whole photo is in the frame", () => {
  expect(wholeZoom(1200, 900, 4 / 3)).toBeCloseTo(1)
  expect(wholeZoom(600, 900, 4 / 3)).toBeCloseTo(0.5)
  expect(wholeZoom(2400, 900, 4 / 3)).toBeCloseTo(0.5)
})
