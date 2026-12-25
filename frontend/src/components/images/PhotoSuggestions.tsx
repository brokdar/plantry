import { useState } from "react"
import { useTranslation } from "react-i18next"
import { Loader2 } from "lucide-react"

import { Skeleton } from "@/components/ui/skeleton"
import type { WebPhoto } from "@/lib/api/photos"
import { usePhotoSearch } from "@/lib/queries/photos"
import { cn } from "@/lib/utils"

import { PHOTO_ASPECT } from "./crop"
import { useObjectUrl } from "./use-object-url"

const TILES = 4
const TILE =
  "relative block w-full overflow-hidden rounded-cell bg-panel-sunken ring-offset-2 ring-offset-panel focus-visible:ring-2 focus-visible:ring-accent focus-visible:outline-none aria-pressed:ring-2 aria-pressed:ring-accent"

export interface PhotoSuggestionsProps {
  /** What to search for. */
  words: string
  /** The product's own photo, offered first; undefined while it loads. */
  product: Blob | null | undefined
  /** The photo in use: the URL of a web photo, or "product". */
  chosen: string | null
  /** The URL of the web photo that is loading. */
  taking: string | null
  onTake: (photo: WebPhoto) => void
  onTakeProduct: () => void
}

/** The product's photo and the first web photos of the food: one tap takes
 *  one. Without web photos it only offers the way back to the product's. */
export function PhotoSuggestions({
  words,
  product,
  chosen,
  taking,
  onTake,
  onTakeProduct,
  onMore,
}: PhotoSuggestionsProps & { onMore: () => void }) {
  const { t, i18n } = useTranslation()
  const [broken, setBroken] = useState<ReadonlySet<string>>(new Set())
  const productSrc = useObjectUrl(product)
  const search = usePhotoSearch(words, i18n.language.slice(0, 2))
  const shown = product === null ? TILES : TILES - 1
  const photos = (search.data?.photos ?? [])
    .filter((p) => !broken.has(p.url))
    .slice(0, shown)
  const wayBack = !!product && chosen !== "product"
  if (!search.isFetching && photos.length === 0 && !wayBack) return null

  const shape = { aspectRatio: PHOTO_ASPECT }
  const waiting = <Skeleton className="rounded-cell" style={shape} />
  return (
    <div className="flex flex-col gap-2" data-testid="photo-suggestions">
      <p className="text-small text-ink-muted">{t("photo.suggestions")}</p>
      <ul className="grid grid-cols-5 gap-2" aria-busy={search.isFetching}>
        {product !== null && (
          <li>
            {productSrc ? (
              <button
                type="button"
                disabled={taking !== null}
                aria-label={t("photo.product")}
                aria-pressed={chosen === "product"}
                onClick={onTakeProduct}
                className={TILE}
                style={shape}
              >
                <img
                  src={productSrc}
                  alt=""
                  className="size-full object-cover"
                />
              </button>
            ) : (
              waiting
            )}
          </li>
        )}
        {search.isFetching
          ? Array.from({ length: shown }).map((_, i) => (
              <li key={i}>{waiting}</li>
            ))
          : photos.map((p, i) => (
              <li key={p.url}>
                <button
                  type="button"
                  disabled={taking !== null}
                  aria-label={t("photo.option", {
                    number: i + 1,
                    site: p.site,
                  })}
                  aria-pressed={chosen === p.url}
                  onClick={() => onTake(p)}
                  className={TILE}
                  style={shape}
                >
                  <img
                    src={p.thumb_url}
                    alt=""
                    referrerPolicy="no-referrer"
                    onError={() => setBroken((b) => new Set(b).add(p.url))}
                    className="size-full object-cover"
                  />
                  {taking === p.url && (
                    <span className="absolute inset-0 grid place-items-center">
                      <span className="grid size-8 place-items-center rounded-full bg-panel text-ink">
                        <Loader2 className="size-4 animate-spin" aria-hidden />
                      </span>
                    </span>
                  )}
                </button>
              </li>
            ))}
        <li>
          <button
            type="button"
            aria-label={t("photo.more_label")}
            onClick={onMore}
            className={cn(TILE, "text-small font-semibold text-ink")}
            style={shape}
          >
            {t("photo.more")}
          </button>
        </li>
      </ul>
    </div>
  )
}
