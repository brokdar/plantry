import { QueryClient } from "@tanstack/react-query"
import { act, renderHook, waitFor } from "@testing-library/react"
import { beforeEach, describe, expect, it, vi } from "vitest"

import { mockProfile } from "@/test/fixtures"
import { createHookWrapper, invalidatedBy } from "@/test/render"

vi.mock("@/lib/api/taste", async (orig) => ({
  ...(await orig<typeof import("@/lib/api/taste")>()),
  addNever: vi.fn(),
  confirmStatement: vi.fn(),
  makeItemNever: vi.fn(),
  removeNever: vi.fn(),
}))
vi.mock("@/lib/api/profile", async (orig) => ({
  ...(await orig<typeof import("@/lib/api/profile")>()),
  getProfile: vi.fn(),
  updateProfile: vi.fn(),
}))

import { getProfile, updateProfile, type Profile } from "@/lib/api/profile"
import { confirmStatement } from "@/lib/api/taste"

import { planKeys, shoppingKeys, tasteKeys, todayKeys } from "./keys"
import { usePatchProfile, useProfile } from "./profile"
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
    ).toEqual(expect.arrayContaining(all))
  })

  // The server adds a chip when no food has the word's name. A profile save
  // sends the whole cached profile, so a stale copy would drop that chip.
  it("a profile save after a health statement keeps the chip it added", async () => {
    let stored: Profile = { ...mockProfile, dietary_restrictions: ["peanuts"] }
    vi.mocked(getProfile).mockImplementation(async () => stored)
    vi.mocked(updateProfile).mockImplementation(async (input) => {
      stored = { ...stored, ...input } as Profile
      return stored
    })
    vi.mocked(confirmStatement).mockImplementation(async () => {
      stored = { ...stored, dietary_restrictions: ["peanuts", "fructose"] }
      return null
    })
    const wrapper = createHookWrapper(
      new QueryClient({ defaultOptions: { queries: { retry: false } } })
    )
    // Settings was open before: the profile is cached, with nobody watching.
    const settings = renderHook(() => useProfile(), { wrapper })
    await waitFor(() => expect(settings.result.current.data).toBeDefined())
    settings.unmount()

    const { result } = renderHook(
      () => ({ confirm: useConfirmStatement(), patch: usePatchProfile() }),
      { wrapper }
    )
    await act(() =>
      result.current.confirm.mutateAsync({
        statement: { kind: "health", word: "fructose" },
        scope: "always",
      })
    )
    await act(() => result.current.patch.mutateAsync({ diet_type: "vegan" }))
    expect(updateProfile).toHaveBeenCalledWith(
      expect.objectContaining({
        diet_type: "vegan",
        dietary_restrictions: ["peanuts", "fructose"],
      })
    )
  })
})
