import { describe, expect, it, vi } from "vitest"

import { ApiError } from "@/lib/api/client"

import { queryClient, retryTransient } from "./query-client"

describe("retryTransient", () => {
  it("never retries a 4xx ApiError", () => {
    for (const status of [400, 404, 409, 422]) {
      expect(retryTransient(0, new ApiError(status, "error.x"))).toBe(false)
    }
  })

  it("retries a 5xx ApiError and a network error up to 3 times", () => {
    for (const err of [new ApiError(500, "error.x"), new TypeError("fetch")]) {
      expect(retryTransient(0, err)).toBe(true)
      expect(retryTransient(2, err)).toBe(true)
      expect(retryTransient(3, err)).toBe(false)
    }
  })

  it("is the default for queries", () => {
    expect(queryClient.getDefaultOptions().queries?.retry).toBe(retryTransient)
  })

  it("lets a mutation fail offline instead of pausing unseen", () => {
    expect(queryClient.getDefaultOptions().mutations?.networkMode).toBe(
      "always"
    )
  })
})

describe("queryClient failure reporting", () => {
  it("reports a non-ApiError query failure and not an ApiError", async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValue(new Response(null, { status: 204 }))
    vi.stubGlobal("fetch", fetchMock)
    const run = (error: Error) =>
      queryClient
        .fetchQuery({
          queryKey: ["report-test", error.message],
          queryFn: () => Promise.reject(error),
          retry: false,
        })
        .catch(() => {})
    await run(new ApiError(500, "error.server"))
    expect(fetchMock).not.toHaveBeenCalled()
    await run(new TypeError("wrong shape"))
    expect(fetchMock).toHaveBeenCalledTimes(1)
    expect(JSON.parse(fetchMock.mock.calls[0][1].body)).toMatchObject({
      kind: "query",
      name: "TypeError",
    })
    vi.unstubAllGlobals()
  })
})
