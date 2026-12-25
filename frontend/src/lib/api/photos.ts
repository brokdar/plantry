import { apiFetch } from "./client"

/** A photo found on the web. `url` may be gone or refuse the download. */
export interface WebPhoto {
  url: string
  thumb_url: string
  site: string
  /** 0 when unknown. */
  width: number
  height: number
}

export interface PhotoSearchResponse {
  /** False while no search server is set up. */
  configured: boolean
  photos: WebPhoto[]
}

export function searchPhotos(
  query: string,
  lang: string
): Promise<PhotoSearchResponse> {
  return apiFetch(`/photos/search?${new URLSearchParams({ q: query, lang })}`)
}
