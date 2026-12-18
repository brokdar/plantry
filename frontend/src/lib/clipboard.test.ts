import { afterEach, describe, expect, it, vi } from "vitest"

import { copyText } from "./clipboard"

const original = Object.getOwnPropertyDescriptor(navigator, "clipboard")

function setClipboard(value: unknown) {
  Object.defineProperty(navigator, "clipboard", {
    value,
    configurable: true,
  })
}

afterEach(() => {
  if (original) Object.defineProperty(navigator, "clipboard", original)
  else Reflect.deleteProperty(navigator, "clipboard")
  Reflect.deleteProperty(document, "execCommand")
})

function stubExecCommand(ok: boolean) {
  const copied: string[] = []
  const exec = vi.fn(() => {
    copied.push((document.activeElement as HTMLTextAreaElement).value)
    return ok
  })
  Object.defineProperty(document, "execCommand", {
    value: exec,
    configurable: true,
  })
  return { exec, copied }
}

describe("copyText", () => {
  it("uses the Clipboard API when there is one", async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    setClipboard({ writeText })
    const { exec } = stubExecCommand(true)
    await copyText("Milk")
    expect(writeText).toHaveBeenCalledWith("Milk")
    expect(exec).not.toHaveBeenCalled()
  })

  it("copies through a hidden textarea over plain HTTP (no navigator.clipboard)", async () => {
    setClipboard(undefined)
    const { exec, copied } = stubExecCommand(true)
    await copyText("Milk\nEggs")
    expect(exec).toHaveBeenCalledWith("copy")
    expect(copied).toEqual(["Milk\nEggs"])
    expect(document.querySelector("textarea")).toBeNull()
  })

  it("falls back when the Clipboard API refuses", async () => {
    setClipboard({ writeText: vi.fn().mockRejectedValue(new Error("denied")) })
    const { copied } = stubExecCommand(true)
    await copyText("Milk")
    expect(copied).toEqual(["Milk"])
  })

  it("rejects when nothing can copy", async () => {
    setClipboard(undefined)
    stubExecCommand(false)
    await expect(copyText("Milk")).rejects.toThrow()
  })
})
