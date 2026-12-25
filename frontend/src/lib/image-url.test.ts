import { describe, expect, it } from "vitest"

import { imageSrcSet, imageURL } from "./image-url"

describe("imageURL", () => {
  it("adds the width and the version", () => {
    expect(imageURL(null)).toBeUndefined()
    expect(imageURL("foods/7.jpg")).toBe("/images/foods/7.jpg")
    expect(imageURL("foods/7.jpg", null, 160)).toBe("/images/foods/7.jpg?w=160")
    expect(imageURL("foods/7.jpg", "2026-01-02 03:04", 480)).toBe(
      "/images/foods/7.jpg?w=480&v=2026-01-02+03%3A04"
    )
  })

  it("lists every size, the stored image last", () => {
    expect(imageSrcSet("foods/7.jpg", 5)).toBe(
      "/images/foods/7.jpg?w=160&v=5 160w, " +
        "/images/foods/7.jpg?w=480&v=5 480w, " +
        "/images/foods/7.jpg?w=800&v=5 800w, " +
        "/images/foods/7.jpg?v=5 1200w"
    )
  })
})
