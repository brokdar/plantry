import { beforeEach, describe, expect, it, vi } from "vitest"

import { invalidatedBy } from "@/test/render"

vi.mock("@/lib/api/taste", async (orig) => ({
  ...(await orig<typeof import("@/lib/api/taste")>()),
  addNever: vi.fn(),
  confirmStatement: vi.fn(),
  makeItemNever: vi.fn(),
  removeNever: vi.fn(),
}))

import { planKeys, shoppingKeys, tasteKeys, todayKeys } from "./keys"
import { useConfirmStatement, useTasteEdits } from "./taste"

describe("the never list", () => {
  beforeEach(() => vi.clearAllMocks())

  const all = [tasteKeys.all, planKeys.all, todayKeys.all, shoppingKeys.all]

  it.each(["addNever", "removeNever", "makeNever"] as const)(
    "%s refreshes the plan views, whose check reads it",
    async (edit) => {
      expect(await invalidatedBy(() => useTasteEdits()[edit], 9)).toEqual(all)
    }
  )

  it("a confirmed health statement refreshes them too", async () => {
    expect(
      await invalidatedBy(useConfirmStatement, {
        statement: { kind: "health", word: "peanuts" },
        scope: "always",
      })
    ).toEqual(all)
  })
})
