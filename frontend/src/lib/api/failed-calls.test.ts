import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"

import { apiFetch } from "./client"
import { clearFailedCalls, recentFailedCalls } from "./failed-calls"

function jsonResponse(status: number, body: unknown, requestId?: string) {
  return new Response(JSON.stringify(body), {
    status,
    headers: {
      "Content-Type": "application/json",
      ...(requestId ? { "X-Request-Id": requestId } : {}),
    },
  })
}

beforeEach(clearFailedCalls)
afterEach(() => vi.unstubAllGlobals())

describe("apiFetch failed-call memory", () => {
  it("records a failure without its query string, with the request id", async () => {
    vi.stubGlobal(
      "fetch",
      vi
        .fn()
        .mockResolvedValue(
          jsonResponse(
            404,
            { message_key: "error.not_found", status: 404 },
            "req-1"
          )
        )
    )
    await apiFetch("/foods/12?secret=1", { method: "put" }).catch(() => {})
    expect(recentFailedCalls()).toEqual([
      {
        at: expect.stringMatching(/^\d{4}-\d\d-\d\dT/),
        method: "PUT",
        path: "/foods/12",
        status: 404,
        message_key: "error.not_found",
        request_id: "req-1",
      },
    ])
  })

  it("records a network failure as status 0", async () => {
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new TypeError("x")))
    await apiFetch("/plan").catch(() => {})
    expect(recentFailedCalls()[0]).toMatchObject({
      method: "GET",
      path: "/plan",
      status: 0,
      message_key: "error.network",
      request_id: "",
    })
  })

  it("does not record an abort or a success", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockRejectedValue(new DOMException("a", "AbortError"))
    )
    await apiFetch("/plan").catch(() => {})
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(jsonResponse(200, {})))
    await apiFetch("/plan")
    expect(recentFailedCalls()).toEqual([])
  })

  it("keeps only the last 10", async () => {
    vi.stubGlobal(
      "fetch",
      vi
        .fn()
        .mockImplementation(() =>
          Promise.resolve(jsonResponse(500, { message_key: "e", status: 500 }))
        )
    )
    for (let i = 0; i < 12; i++) await apiFetch(`/n/${i}`).catch(() => {})
    const calls = recentFailedCalls()
    expect(calls).toHaveLength(10)
    expect(calls[0].path).toBe("/n/2")
    expect(calls[9].path).toBe("/n/11")
  })
})
