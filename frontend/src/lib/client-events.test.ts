import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"

import { ApiError } from "@/lib/api/client"

import {
  parseFrames,
  reportClientError,
  resetClientEventsForTest,
  setRouteResolver,
} from "./client-events"

const fetchMock = vi.fn()

function posted() {
  return fetchMock.mock.calls.map(([url, init]) => ({
    url,
    init,
    body: JSON.parse(init.body as string),
  }))
}

beforeEach(() => {
  resetClientEventsForTest()
  fetchMock.mockReset().mockResolvedValue(new Response(null, { status: 204 }))
  vi.stubGlobal("fetch", fetchMock)
  setRouteResolver(() => "/recipes/$id")
})

afterEach(() => vi.unstubAllGlobals())

describe("parseFrames", () => {
  it("keeps file:line:col only, without origin, path or query", () => {
    const stack = [
      "TypeError: x is undefined",
      "    at f (http://192.168.1.5:8080/assets/index-abc.js?v=2:1:2345)",
      "    at http://host/assets/vendor-def.js:7:8",
      "g@https://host/assets/index-abc.js:3:4",
    ].join("\n")
    expect(parseFrames(stack)).toEqual([
      "index-abc.js:1:2345",
      "vendor-def.js:7:8",
      "index-abc.js:3:4",
    ])
  })

  it("keeps at most 5 frames", () => {
    const stack = Array.from({ length: 9 }, (_, i) => `at a.js:${i}:1`).join(
      "\n"
    )
    expect(parseFrames(stack)).toHaveLength(5)
  })
})

describe("reportClientError", () => {
  it("posts the contract shape with keepalive and the route pattern", () => {
    reportClientError("crash", new TypeError("boom"))
    const [call] = posted()
    expect(call.url).toBe("/api/client-events")
    expect(call.init.keepalive).toBe(true)
    expect(call.init.method).toBe("POST")
    expect(call.body).toMatchObject({
      kind: "crash",
      name: "TypeError",
      message: "boom",
      route: "/recipes/$id",
    })
    expect(Array.isArray(call.body.frames)).toBe(true)
    expect(typeof call.body.bundle).toBe("string")
  })

  it("never reports an ApiError or an abort", () => {
    reportClientError("query", new ApiError(500, "error.server"))
    reportClientError("query", new DOMException("x", "AbortError"))
    expect(fetchMock).not.toHaveBeenCalled()
  })

  it("sends the same name, message and route once", () => {
    reportClientError("crash", new Error("same"))
    reportClientError("unhandled", new Error("same"))
    expect(fetchMock).toHaveBeenCalledTimes(1)
    setRouteResolver(() => "/plan")
    reportClientError("crash", new Error("same"))
    expect(fetchMock).toHaveBeenCalledTimes(2)
  })

  it("does not send the same error object twice", () => {
    const err = new Error("twice")
    reportClientError("crash", err)
    setRouteResolver(() => "/plan")
    reportClientError("route_error", err)
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })

  it("sends at most 20 per page load", () => {
    for (let i = 0; i < 30; i++) reportClientError("query", new Error(`e${i}`))
    expect(fetchMock).toHaveBeenCalledTimes(20)
  })

  it("swallows a failing send without recursing", async () => {
    fetchMock.mockRejectedValue(new TypeError("offline"))
    reportClientError("crash", new Error("a"))
    await Promise.resolve()
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })

  it("reports a thrown non-Error as an Error with its text", () => {
    reportClientError("unhandled", "plain string")
    expect(posted()[0].body).toMatchObject({
      name: "Error",
      message: "plain string",
      frames: [],
    })
  })
})
