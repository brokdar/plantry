import { QueryClient } from "@tanstack/react-query"
import { act, renderHook, waitFor } from "@testing-library/react"
import { beforeEach, describe, expect, it, vi } from "vitest"

import { createHookWrapper, invalidatedBy } from "@/test/render"

vi.mock("@/lib/api/settings", () => ({
  listSettings: vi.fn(),
  setSetting: vi.fn(),
  clearSetting: vi.fn(),
  getSystemInfo: vi.fn(),
}))

import { clearSetting, setSetting } from "@/lib/api/settings"

import { insightKeys, planKeys, runKeys, settingsKeys } from "./keys"
import { useClearSetting, useSetSetting } from "./settings"

describe("settings mutations", () => {
  beforeEach(() => {
    vi.mocked(setSetting).mockResolvedValue(undefined)
    vi.mocked(clearSetting).mockResolvedValue(undefined)
  })

  it("a price override re-prices runs and insights (F7-AC3)", async () => {
    const keys = await invalidatedBy(useSetSetting, {
      key: "ai.price_overrides",
      value: "{}",
    })
    expect(keys).toContainEqual(runKeys.all)
    expect(keys).toContainEqual(insightKeys.all)

    const cleared = await invalidatedBy(useClearSetting, "ai.price_overrides")
    expect(cleared).toContainEqual(runKeys.all)
    expect(cleared).toContainEqual(insightKeys.all)
  })

  it("other settings leave the run log alone", async () => {
    const keys = await invalidatedBy(useSetSetting, {
      key: "ai.rate_limit_per_min",
      value: "5",
    })
    expect(keys).not.toContainEqual(runKeys.all)
    expect(keys).not.toContainEqual(insightKeys.all)
    expect(keys).not.toContainEqual(planKeys.all)
  })

  it("a plan setting refreshes the plan, whose hints follow it", async () => {
    const change = { key: "plan.max_dish_meals_per_day", value: "1" }
    expect(await invalidatedBy(useSetSetting, change)).toContainEqual(
      planKeys.all
    )
    expect(await invalidatedBy(useClearSetting, change.key)).toContainEqual(
      planKeys.all
    )
  })

  // Sent side by side, the first could reach the server last and win. The
  // list read after it still holds the value before the second: a stepper
  // would jump back.
  it("two quick changes are saved in order, then the list refetches once", async () => {
    const landed: (() => void)[] = []
    vi.mocked(setSetting).mockImplementation(
      () => new Promise((done) => landed.push(done))
    )
    const qc = new QueryClient()
    const spy = vi.spyOn(qc, "invalidateQueries")
    const refetches = () =>
      spy.mock.calls.filter(([f]) => f?.queryKey === settingsKeys.all).length
    const { result } = renderHook(useSetSetting, {
      wrapper: createHookWrapper(qc),
    })
    const key = "plan.max_cook_days_per_week"
    act(() => {
      result.current.mutate({ key, value: "6" })
      result.current.mutate({ key, value: "5" })
    })
    await waitFor(() => expect(landed).toHaveLength(1))
    await act(async () => {})
    expect(setSetting).toHaveBeenCalledTimes(1)
    await act(async () => landed[0]!())
    await waitFor(() => expect(setSetting).toHaveBeenLastCalledWith(key, "5"))
    expect(refetches()).toBe(0)
    await act(async () => landed[1]!())
    await waitFor(() => expect(refetches()).toBe(1))
  })
})
