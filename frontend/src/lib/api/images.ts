import { ApiError, apiFetch } from "./client"

export async function uploadFoodImage(
  id: number,
  file: Blob
): Promise<{ image_path: string }> {
  const formData = new FormData()
  formData.append("image", file, "image.jpg")
  const res = await fetch(`/api/foods/${id}/image`, {
    method: "POST",
    body: formData,
  })
  if (!res.ok) {
    const body = await res.json().catch(() => ({}))
    throw new ApiError(res.status, body.message_key || "error.server")
  }
  return res.json()
}

/** A stored photo as a file; null when it is gone. */
export async function getStoredImage(url: string): Promise<Blob | null> {
  const res = await fetch(url)
  if (res.status === 404) return null
  if (!res.ok) throw new ApiError(res.status, "error.server")
  return res.blob()
}

export function deleteFoodImage(id: number): Promise<void> {
  return apiFetch(`/foods/${id}/image`, { method: "DELETE" })
}

export async function fetchImageFromUrl(url: string): Promise<Blob> {
  const res = await fetch("/api/image/fetch-url", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ url }),
  })
  if (!res.ok) {
    const body = await res.json().catch(() => ({}))
    throw new ApiError(
      res.status,
      body.message_key || "error.image.url_fetch_failed"
    )
  }
  return res.blob()
}

/** The first of urls that can be loaded: a photo's original, then smaller
 *  versions of it. */
export async function fetchFirstImage(
  urls: (string | null | undefined)[]
): Promise<Blob> {
  let failure: unknown = new ApiError(400, "error.image.url_invalid")
  for (const url of new Set(urls)) {
    if (!url) continue
    try {
      return await fetchImageFromUrl(url)
    } catch (err) {
      failure = err
    }
  }
  throw failure
}
