import { useQuery } from "@tanstack/react-query"

import { fetchFirstImage } from "@/lib/api/images"
import { searchPhotos, type WebPhoto } from "@/lib/api/photos"

const photoKeys = {
  all: ["photos"] as const,
  search: (query: string, lang: string) =>
    [...photoKeys.all, "search", query, lang] as const,
  file: (url: string) => [...photoKeys.all, "file", url] as const,
}

/** Web photos of a food, best first. Every search asks several engines, so
 *  the same words are not searched twice in a visit. */
export function usePhotoSearch(query: string, lang: string) {
  return useQuery({
    queryKey: photoKeys.search(query, lang),
    queryFn: () => searchPhotos(query, lang),
    enabled: query !== "",
    staleTime: Infinity,
    retry: false,
  })
}

/** The photo itself; its preview when the site refuses the download. */
export function usePhotoFile(photo: WebPhoto | null) {
  return useQuery({
    queryKey: photoKeys.file(photo?.url ?? ""),
    queryFn: () => fetchFirstImage([photo!.url, photo!.thumb_url]),
    enabled: photo !== null,
    staleTime: Infinity,
    retry: false,
  })
}
