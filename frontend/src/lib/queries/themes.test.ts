import { beforeEach, describe, expect, it } from "vitest"

import i18n from "@/lib/i18n"

import { themeLabel } from "./themes"

describe("themeLabel", () => {
  beforeEach(async () => {
    await i18n.changeLanguage("de")
  })

  it("shows a season and a cuisine in the app language", () => {
    expect(themeLabel("cabbage", i18n.t)).toBe("Kohl")
    expect(themeLabel("pumpkin", i18n.t)).toBe("Kürbis")
    expect(themeLabel("japanese", i18n.t)).toBe("Japanisch")
    expect(themeLabel("Middle Eastern", i18n.t)).toBe("Orientalisch")
  })

  it("keeps what the user typed otherwise", () => {
    expect(themeLabel("one-pot", i18n.t)).toBe("One-pot")
    expect(themeLabel("neutral", i18n.t)).toBe("Neutral")
  })

  it("reads English too", async () => {
    await i18n.changeLanguage("en")
    expect(themeLabel("cabbage", i18n.t)).toBe("Cabbage")
  })
})
