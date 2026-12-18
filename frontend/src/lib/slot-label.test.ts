import { beforeEach, describe, expect, it } from "vitest"

import i18n from "@/lib/i18n"

import { slotLabel } from "./slot-label"

describe("slotLabel", () => {
  beforeEach(async () => {
    await i18n.changeLanguage("de")
  })

  it("translates a slot key with and without its prefix", () => {
    expect(slotLabel(i18n.t, "slot.breakfast")).toBe("Frühstück")
    // The assistant's change cells send "breakfast".
    expect(slotLabel(i18n.t, "breakfast")).toBe("Frühstück")
  })

  it("title-cases a key it cannot translate", () => {
    expect(slotLabel(i18n.t, "slot.plan-nav-cd997ac8")).toBe(
      "Plan Nav Cd997ac8"
    )
  })
})
