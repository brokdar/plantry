import { useEffect, useLayoutEffect, useRef, useState } from "react"
import { Link } from "@tanstack/react-router"
import { useTranslation } from "react-i18next"
import { Apple, ChevronLeft, Images, Loader2 } from "lucide-react"

import { cropMiddle, PHOTO_ASPECT } from "@/components/images/crop"
import { PhotoPicker } from "@/components/images/PhotoPicker"
import { photoWords } from "@/components/images/photo-words"
import { Button } from "@/components/ui/button"
import { Skeleton } from "@/components/ui/skeleton"
import type { LeafFood } from "@/lib/api/foods"
import type { WebPhoto } from "@/lib/api/photos"
import { useLocalStorageState } from "@/lib/hooks/useLocalStorageState"
import { imageURL } from "@/lib/image-url"
import { useFoods } from "@/lib/queries/foods"
import { useReplacePhoto } from "@/lib/queries/images"
import { useLoadPhoto, usePhotoSearch } from "@/lib/queries/photos"
import { toastError } from "@/lib/toast"

const ALL = { kind: "leaf", sort: "name", limit: 10000, offset: 0 } as const
const OFFERED = 4
const KEYCAP =
  "hidden min-w-6 place-items-center rounded-cell border border-line bg-panel px-1.5 py-0.5 text-caption font-semibold text-ink pointer-fine:grid"

/** One ingredient after another with photos to choose from: a tap or a key
 *  replaces the photo and goes on to the next. */
export function PhotoRound() {
  const { t } = useTranslation()
  const { data, isError } = useFoods(ALL)
  return (
    <div className="mx-auto flex max-w-5xl flex-col gap-5 px-4 py-6 md:px-8 md:py-10">
      <div className="flex flex-col gap-1">
        <Link
          to="/recipes/ingredients"
          className="inline-flex items-center gap-1 self-start text-small text-ink-muted hover:text-ink pointer-coarse:min-h-11"
        >
          <ChevronLeft className="size-3" aria-hidden />
          {t("ingredient.breadcrumb_back")}
        </Link>
        <h1 className="text-h1 font-bold text-ink">{t("photo.round.title")}</h1>
      </div>
      {data ? (
        <Round foods={data.items as LeafFood[]} />
      ) : isError ? (
        <p role="alert" className="text-body text-ink-muted">
          {t("error.server")}
        </p>
      ) : (
        <Skeleton className="h-96 w-full rounded-lg" />
      )}
    </div>
  )
}

/** The ids of those not seen yet, first the ones without a photo. */
function toSee(foods: LeafFood[], seen: ReadonlySet<number>): number[] {
  const open = foods.filter((f) => !seen.has(f.id))
  return [
    ...open.filter((f) => !f.image_path),
    ...open.filter((f) => f.image_path),
  ].map((f) => f.id)
}

function Round({ foods }: { foods: LeafFood[] }) {
  const { t, i18n } = useTranslation()
  // Stored too, so a round can be left and taken up again.
  const [stored, store] = useLocalStorageState<string>(
    "plantry:photo-round",
    ""
  )
  const [seen, setSeen] = useState<ReadonlySet<number>>(
    () => new Set(stored.split(",").filter(Boolean).map(Number))
  )
  useEffect(() => store([...seen].join(",")), [seen, store])
  // The order stays while photos change and the list reloads.
  const [queue, setQueue] = useState(() => toSee(foods, seen))
  const [replaced, setReplaced] = useState(0)
  const [taking, setTaking] = useState<string | null>(null)
  const [picking, setPicking] = useState<LeafFood | null>(null)
  const [broken, setBroken] = useState<ReadonlySet<string>>(new Set())

  // Always the first one not seen: Undo makes an earlier one that again.
  const round = queue.flatMap((id) => foods.find((f) => f.id === id) ?? [])
  const [food, following] = round.filter((f) => !seen.has(f.id)) as (
    | LeafFood
    | undefined
  )[]
  const words = food ? photoWords(food.name) : ""
  const lang = i18n.language.slice(0, 2)
  const search = usePhotoSearch(words, lang)
  // The next one is searched ahead, so its photos are there at once.
  usePhotoSearch(following ? photoWords(following.name) : "", lang)
  const photos = (search.data?.photos ?? [])
    .filter((p) => !broken.has(p.url))
    .slice(0, OFFERED)

  const loadPhoto = useLoadPhoto()
  const replace = useReplacePhoto((undone) => {
    setReplaced((n) => n - 1)
    setSeen((ids) => new Set([...ids].filter((id) => id !== undone.id)))
  })
  const busy = taking !== null || replace.isPending

  function done(id: number) {
    setSeen((ids) => new Set(ids).add(id))
  }

  async function save(of: LeafFood, photo: Blob) {
    await replace.mutateAsync({ food: of, photo })
    setReplaced((n) => n + 1)
    setPicking(null)
    done(of.id)
  }

  async function take(of: LeafFood, web: WebPhoto) {
    setTaking(web.url)
    try {
      const photo = await cropMiddle(await loadPhoto(web), PHOTO_ASPECT)
      // A failed upload is reported by the mutation.
      await save(of, photo).catch(() => undefined)
    } catch (err) {
      toastError(err, t)
    } finally {
      setTaking(null)
    }
  }

  // The button that was pressed is gone with its ingredient.
  const section = useRef<HTMLElement | null>(null)
  const shownId = food?.id
  useEffect(() => {
    if (document.activeElement === document.body)
      section.current?.focus({ preventScroll: true })
  }, [shownId])

  // A layout effect: a key never meets the listener of the one before.
  useLayoutEffect(() => {
    function onKey(e: KeyboardEvent) {
      if (
        !food ||
        busy ||
        picking ||
        e.repeat ||
        e.ctrlKey ||
        e.metaKey ||
        e.altKey
      )
        return
      if (
        e.target instanceof Element &&
        e.target.closest("input, textarea, select, [role=dialog]")
      )
        return
      const photo = /^[1-4]$/.test(e.key) ? photos[Number(e.key) - 1] : null
      if (photo) void take(food, photo)
      else if (e.key === "ArrowRight") done(food.id)
    }
    window.addEventListener("keydown", onKey)
    return () => window.removeEventListener("keydown", onKey)
  })

  if (foods.length === 0) {
    return (
      <p className="text-body text-ink-muted">
        {t("recipes.ingredients.empty_body")}
      </p>
    )
  }
  if (!food) {
    return (
      <div className="flex flex-col items-start gap-3 rounded-lg border border-line bg-panel p-6">
        <h2 className="text-h3 font-semibold text-ink">
          {t("photo.round.finished")}
        </h2>
        <p className="text-body text-ink-muted">
          {t("photo.round.count", { count: replaced })}
        </p>
        <Button
          variant="outline"
          className="min-h-11"
          onClick={() => {
            setSeen(new Set())
            setQueue(toSee(foods, new Set()))
            setReplaced(0)
          }}
        >
          {t("photo.round.again")}
        </Button>
      </div>
    )
  }

  const note = search.isError
    ? "error.photo.search_failed"
    : search.data?.configured === false
      ? "photo.off"
      : "photo.none"
  const shape = { aspectRatio: PHOTO_ASPECT }
  return (
    <section
      ref={section}
      tabIndex={-1}
      aria-label={food.name}
      className="flex flex-col gap-4 rounded-lg border border-line bg-panel p-4 outline-none md:p-6"
      data-testid="photo-round"
    >
      <div className="grid gap-4 md:grid-cols-[minmax(0,2fr)_minmax(0,3fr)] md:gap-6">
        <div className="flex items-center gap-4 md:flex-col md:items-stretch">
          <div
            className="grid w-28 shrink-0 place-items-center overflow-hidden rounded-cell bg-panel-sunken text-ink-muted md:order-2 md:w-full"
            style={shape}
          >
            {food.image_path ? (
              <img
                src={imageURL(food.image_path, food.updated_at, 800)}
                alt={t("photo.round.current")}
                className="size-full object-cover"
              />
            ) : (
              <Apple className="size-6" strokeWidth={1.5} aria-hidden />
            )}
          </div>
          <div className="min-w-0" aria-live="polite">
            <p className="text-small text-ink-muted tabular-nums">
              {t("photo.round.progress", {
                at: round.indexOf(food) + 1,
                total: round.length,
              })}
            </p>
            <h2 className="text-h3 font-semibold break-words text-ink">
              {food.name}
            </h2>
          </div>
        </div>

        {search.isFetching ? (
          <div
            className="grid grid-cols-2 content-start gap-3"
            role="status"
            aria-label={t("photo.searching")}
          >
            {Array.from({ length: OFFERED }).map((_, i) => (
              <Skeleton key={i} className="rounded-cell" style={shape} />
            ))}
          </div>
        ) : photos.length === 0 ? (
          <p role="status" className="text-body text-ink-muted">
            {t(note)}
          </p>
        ) : (
          <ul className="grid grid-cols-2 content-start gap-3">
            {photos.map((p, i) => (
              <li key={p.url}>
                <button
                  type="button"
                  disabled={busy}
                  aria-label={t("photo.option", {
                    number: i + 1,
                    site: p.site,
                  })}
                  aria-keyshortcuts={String(i + 1)}
                  onClick={() => void take(food, p)}
                  className="relative block w-full overflow-hidden rounded-cell bg-panel-sunken ring-offset-2 ring-offset-panel hover:ring-2 hover:ring-accent focus-visible:ring-2 focus-visible:ring-accent focus-visible:outline-none"
                  style={shape}
                >
                  <img
                    src={p.thumb_url}
                    alt=""
                    referrerPolicy="no-referrer"
                    onError={() => setBroken((b) => new Set(b).add(p.url))}
                    className="size-full object-cover"
                  />
                  <span className={`absolute top-2 left-2 ${KEYCAP}`}>
                    {i + 1}
                  </span>
                  {taking === p.url && (
                    <span className="absolute inset-0 grid place-items-center">
                      <span className="grid size-9 place-items-center rounded-full bg-panel text-ink">
                        <Loader2 className="size-4 animate-spin" aria-hidden />
                      </span>
                    </span>
                  )}
                </button>
              </li>
            ))}
          </ul>
        )}
      </div>

      <div className="flex flex-wrap items-center gap-2 md:justify-end">
        <Button
          variant="outline"
          className="h-11 max-md:flex-1"
          disabled={busy}
          onClick={() => setPicking(food)}
        >
          <Images data-icon="inline-start" strokeWidth={1.5} aria-hidden />
          {t("photo.more_label")}
        </Button>
        <Button
          className="h-11 max-md:flex-1"
          disabled={busy}
          aria-keyshortcuts="ArrowRight"
          onClick={() => done(food.id)}
        >
          {t(food.image_path ? "photo.round.keep" : "photo.round.skip")}
          <span className={KEYCAP} aria-hidden>
            →
          </span>
        </Button>
      </div>
      <PhotoPicker
        open={picking !== null}
        onClose={() => setPicking(null)}
        name={picking ? photoWords(picking.name) : ""}
        aspect={PHOTO_ASPECT}
        onPick={async (photo) => {
          if (picking) await save(picking, photo)
        }}
      />
    </section>
  )
}
