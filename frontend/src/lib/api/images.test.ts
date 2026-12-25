import { afterEach, expect, it, vi } from "vitest"

import { fetchFirstImage, getStoredImage } from "./images"

afterEach(() => vi.unstubAllGlobals())

function server(ok: string[]) {
  const fetched: string[] = []
  vi.stubGlobal("fetch", async (_: string, init: RequestInit) => {
    const { url } = JSON.parse(init.body as string) as { url: string }
    fetched.push(url)
    return ok.includes(url)
      ? new Response(url)
      : Response.json({ message_key: "error.image.too_large" }, { status: 400 })
  })
  return fetched
}

it("falls back to the next version of a photo", async () => {
  const fetched = server(["small"])
  const blob = await fetchFirstImage(["full", null, "small", "never"])
  expect(await blob.text()).toBe("small")
  expect(fetched).toEqual(["full", "small"])
})

it("asks for the same URL once and reports why the last one failed", async () => {
  const fetched = server([])
  await expect(fetchFirstImage(["a", "a"])).rejects.toMatchObject({
    messageKey: "error.image.too_large",
  })
  expect(fetched).toEqual(["a"])
})

it("tells a photo that is gone from one that cannot be read now", async () => {
  vi.stubGlobal("fetch", async () => new Response(null, { status: 404 }))
  expect(await getStoredImage("/images/a.jpg")).toBeNull()
  vi.stubGlobal("fetch", async () => new Response(null, { status: 503 }))
  await expect(getStoredImage("/images/a.jpg")).rejects.toMatchObject({
    status: 503,
  })
})
