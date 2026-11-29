import { beforeEach, describe, expect, it, vi } from "vitest"

import { mockChange } from "@/test/fixtures"

import { assistantStream } from "./assistant-stream"

describe("assistantStream", () => {
  beforeEach(() => assistantStream.clear())

  it("keeps change line states when a new turn starts", () => {
    assistantStream.setLineState(5, "stale")
    assistantStream.setDraft("next")
    assistantStream.appendText("hi")
    assistantStream.reset()
    expect(assistantStream.get().lineStates).toEqual({ 5: "stale" })
    expect(assistantStream.get().text).toBe("")
    expect(assistantStream.get().draft).toBe("next")
  })

  it("drops a repeated recorded change but keeps each unrecorded one", () => {
    assistantStream.addChange(mockChange({ id: 5 }))
    assistantStream.addChange(mockChange({ id: 5 }))
    const lost = mockChange({ id: 0, recorded: false, undoable: false })
    assistantStream.addChange(lost)
    assistantStream.addChange(lost)
    expect(assistantStream.get().changes.map((c) => c.id)).toEqual([5, 0, 0])
  })
})

describe("assistantStream cell review state", () => {
  beforeEach(() => sessionStorage.clear())

  it("keep adds to the set and mirrors it to sessionStorage", () => {
    assistantStream.keep(["a|1@5", "b|2@5"])
    expect([...assistantStream.get().kept]).toEqual(["a|1@5", "b|2@5"])
    expect(
      JSON.parse(sessionStorage.getItem("plantry.assistant.kept")!)
    ).toEqual(["a|1@5", "b|2@5"])
  })

  it("still works when sessionStorage throws", () => {
    vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
      throw new Error("blocked")
    })
    expect(() => assistantStream.keep(["a|1@5"])).not.toThrow()
    expect(assistantStream.get().kept.has("a|1@5")).toBe(true)
    vi.restoreAllMocks()
  })

  it("sets and drops group states", () => {
    assistantStream.setGroupState(5, 2, "undoing")
    expect(assistantStream.get().groupStates["5:2"]).toBe("undoing")
    assistantStream.setGroupState(5, 2, null)
    expect(assistantStream.get().groupStates).toEqual({})
  })

  it("focus requests carry a growing seq so the same cell repeats", () => {
    assistantStream.requestFocus("a|1")
    const first = assistantStream.get().focusRequest!.seq
    assistantStream.requestFocus("a|1")
    expect(assistantStream.get().focusRequest!.seq).toBeGreaterThan(first)
    assistantStream.clearFocusRequest()
    expect(assistantStream.get().focusRequest).toBeNull()
  })
})
