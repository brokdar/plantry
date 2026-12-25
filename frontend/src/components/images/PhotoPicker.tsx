import { useEffect, useState } from "react"
import type { Area } from "react-easy-crop"
import { useTranslation } from "react-i18next"
import { Camera, Check, Loader2, Search, Upload } from "lucide-react"

import { PlanOverlay } from "@/components/plan/PlanOverlay"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Skeleton } from "@/components/ui/skeleton"
import type { WebPhoto } from "@/lib/api/photos"
import { usePhotoFile, usePhotoSearch } from "@/lib/queries/photos"
import { toastError } from "@/lib/toast"
import { cn } from "@/lib/utils"

import { renderCrop } from "./crop"
import { PhotoCropper } from "./PhotoCropper"
import { imageFileFrom } from "./image-file"
import { useObjectUrl } from "./use-object-url"

interface PhotoPickerProps {
  open: boolean
  onClose: () => void
  /** The food's name: the first search. */
  name: string
  /** A photo to start with (pasted or dropped on the field). */
  file?: Blob | null
  aspect: number
  /** Gets the cropped photo. The picker closes when it resolves. */
  onPick: (photo: Blob) => Promise<unknown>
}

/** Search, choose and crop a photo in one place; upload, camera, paste and a
 *  pasted link lead to the same crop. */
export function PhotoPicker({ open, onClose, ...body }: PhotoPickerProps) {
  const { t } = useTranslation()
  return (
    <PlanOverlay
      open={open}
      onOpenChange={(o) => !o && onClose()}
      title={t("photo.title")}
      testId="photo-picker"
    >
      <PickerBody {...body} onClose={onClose} />
    </PlanOverlay>
  )
}

/** The photo in the frame: one from the web, or the user's own file. */
type Choice = { web: WebPhoto } | { file: Blob }

const LINK = /^https?:\/\/\S+$/i

function PickerBody({
  name,
  file,
  aspect,
  onPick,
  onClose,
}: Omit<PhotoPickerProps, "open">) {
  const { t, i18n } = useTranslation()
  const [text, setText] = useState(name)
  const [query, setQuery] = useState(name.trim())
  const [choice, setChoice] = useState<Choice | null>(file ? { file } : null)
  const [broken, setBroken] = useState<ReadonlySet<string>>(new Set())
  // The crop belongs to one photo: it never applies to the next one.
  const [crop, setCrop] = useState<{ src: string; area: Area } | null>(null)
  const [saving, setSaving] = useState(false)

  const search = usePhotoSearch(query, i18n.language.slice(0, 2))
  const photos = (search.data?.photos ?? []).filter((p) => !broken.has(p.url))
  // The best result is in the frame until the user takes another one.
  const chosen: Choice | null =
    choice ?? (photos[0] ? { web: photos[0] } : null)
  const web = chosen && "web" in chosen ? chosen.web : null
  const loaded = usePhotoFile(web)
  const blob = chosen && "file" in chosen ? chosen.file : loaded.data
  const src = useObjectUrl(blob)
  const area = crop && crop.src === src ? crop.area : null

  function submit(value: string) {
    const trimmed = value.trim()
    if (LINK.test(trimmed)) {
      setChoice({
        web: {
          url: trimmed,
          thumb_url: trimmed,
          site: "",
          width: 0,
          height: 0,
        },
      })
      return
    }
    setChoice(null)
    if (trimmed !== query) setQuery(trimmed)
    else if (search.isError) void search.refetch()
  }

  useEffect(() => {
    function onPaste(e: ClipboardEvent) {
      const pasted = imageFileFrom(e.clipboardData)
      const link = e.clipboardData?.getData("text").trim() ?? ""
      if (!pasted && !LINK.test(link)) return
      e.preventDefault()
      setChoice(
        pasted
          ? { file: pasted }
          : {
              web: {
                url: link,
                thumb_url: link,
                site: "",
                width: 0,
                height: 0,
              },
            }
      )
    }
    document.addEventListener("paste", onPaste)
    return () => document.removeEventListener("paste", onPaste)
  }, [])

  async function use() {
    if (!src || !area) return
    setSaving(true)
    try {
      const photo = await renderCrop(src, area, aspect)
      // A failed save is reported by whoever saves; the picker stays open.
      const saved = await onPick(photo).then(
        () => true,
        () => false
      )
      if (saved) onClose()
    } catch (err) {
      toastError(err, t)
    } finally {
      setSaving(false)
    }
  }

  function onFile(e: React.ChangeEvent<HTMLInputElement>) {
    const picked = e.target.files?.[0]
    e.target.value = ""
    if (picked) setChoice({ file: picked })
  }

  return (
    <div
      className="flex min-h-0 flex-1 flex-col pt-4 max-sm:pt-6"
      onDragOver={(e) => e.preventDefault()}
      onDrop={(e) => {
        e.preventDefault()
        const dropped = imageFileFrom(e.dataTransfer)
        if (dropped) setChoice({ file: dropped })
      }}
    >
      <div className="flex gap-2 px-6 pb-4 max-sm:px-4">
        <Input
          type="search"
          value={text}
          onChange={(e) => setText(e.target.value)}
          onKeyDown={(e) => {
            if (e.key !== "Enter") return
            e.preventDefault()
            submit(text)
          }}
          aria-label={t("photo.search")}
          className="h-11 rounded-cell border-line bg-panel text-body md:pointer-fine:h-9"
          data-testid="photo-search"
        />
        <Button
          type="button"
          variant="outline"
          className="h-11 md:pointer-fine:h-9"
          onClick={() => submit(text)}
        >
          <Search data-icon="inline-start" strokeWidth={1.5} aria-hidden />
          {t("photo.search_action")}
        </Button>
      </div>

      <div className="grid min-h-0 flex-1 border-t border-line max-sm:grid-rows-[auto_minmax(0,1fr)] sm:grid-cols-[minmax(0,1fr)_300px]">
        <section
          aria-label={t("photo.preview")}
          className="flex flex-col gap-3 bg-ground p-4 max-sm:border-b max-sm:border-line sm:order-2 sm:overflow-y-auto sm:border-l sm:border-line"
        >
          {src ? (
            <PhotoCropper
              key={src}
              src={src}
              aspect={aspect}
              onArea={(a) => setCrop({ src, area: a })}
            />
          ) : (
            <div
              className="relative grid w-full place-items-center overflow-hidden rounded-[10px] border border-line bg-panel-sunken p-4 text-center text-small text-ink-muted"
              style={{ aspectRatio: aspect }}
            >
              {loaded.isError ? (
                <p role="alert">{t("photo.load_failed")}</p>
              ) : web ? (
                <>
                  <img
                    src={web.thumb_url}
                    alt=""
                    referrerPolicy="no-referrer"
                    className="absolute inset-0 size-full object-cover"
                  />
                  <span className="relative grid size-9 place-items-center rounded-full bg-panel text-ink">
                    <Loader2 className="size-4 animate-spin" aria-hidden />
                    <span className="sr-only">{t("photo.loading")}</span>
                  </span>
                </>
              ) : (
                <p>{t("photo.nothing_chosen")}</p>
              )}
            </div>
          )}
        </section>

        <div className="min-h-0 overflow-y-auto p-4 sm:order-1 sm:min-h-[340px] sm:px-6">
          <Results
            searching={search.isFetching}
            failed={search.isError}
            configured={search.data?.configured ?? true}
            asked={query !== ""}
            photos={photos}
            chosen={web}
            onChoose={(p) => setChoice({ web: p })}
            onBroken={(p) => setBroken((b) => new Set(b).add(p.url))}
          />
        </div>
      </div>

      <div className="flex flex-wrap items-center gap-2 border-t border-line px-6 py-3 max-sm:px-4">
        <FileButton icon={Upload} label={t("photo.upload")} onChange={onFile} />
        <FileButton
          icon={Camera}
          label={t("photo.take")}
          onChange={onFile}
          capture
        />
        <span className="flex-1 text-small text-ink-muted max-sm:hidden">
          {t("photo.paste_hint")}
        </span>
        <Button
          type="button"
          className="h-11 max-sm:ml-auto md:pointer-fine:h-9"
          disabled={!src || !area || saving}
          onClick={() => void use()}
          data-testid="photo-use"
        >
          {saving && <Loader2 className="animate-spin" aria-hidden />}
          {t("photo.use")}
        </Button>
      </div>
    </div>
  )
}

function FileButton({
  icon: Icon,
  label,
  onChange,
  capture = false,
}: {
  icon: typeof Upload
  label: string
  onChange: (e: React.ChangeEvent<HTMLInputElement>) => void
  capture?: boolean
}) {
  return (
    <Button
      asChild
      variant="outline"
      className={cn(
        "h-11 cursor-pointer has-focus-visible:ring-2 has-focus-visible:ring-accent md:pointer-fine:h-9",
        // Only a phone or tablet has a camera to point at food.
        capture && "pointer-fine:hidden"
      )}
    >
      <label>
        <Icon data-icon="inline-start" strokeWidth={1.5} aria-hidden />
        <span className={cn(capture && "max-sm:sr-only")}>{label}</span>
        <input
          type="file"
          accept="image/*"
          capture={capture ? "environment" : undefined}
          className="sr-only"
          onChange={onChange}
        />
      </label>
    </Button>
  )
}

const GRID = "grid grid-cols-3 gap-3"

function Results({
  searching,
  failed,
  configured,
  asked,
  photos,
  chosen,
  onChoose,
  onBroken,
}: {
  searching: boolean
  failed: boolean
  configured: boolean
  asked: boolean
  photos: WebPhoto[]
  chosen: WebPhoto | null
  onChoose: (p: WebPhoto) => void
  onBroken: (p: WebPhoto) => void
}) {
  const { t } = useTranslation()
  if (searching) {
    return (
      <div className={GRID} role="status" aria-label={t("photo.searching")}>
        {Array.from({ length: 9 }).map((_, i) => (
          <Skeleton key={i} className="aspect-[4/3] rounded-cell" />
        ))}
      </div>
    )
  }
  const note = failed
    ? "error.photo.search_failed"
    : !configured
      ? "photo.off"
      : !asked
        ? "error.photo.invalid_query"
        : photos.length === 0
          ? "photo.none"
          : null
  if (note) {
    return (
      <p className="text-body text-ink-muted" role="status">
        {t(note)}
      </p>
    )
  }
  return (
    <ul className={GRID}>
      {photos.map((p, i) => (
        <li key={p.url} className="min-w-0">
          <button
            type="button"
            aria-pressed={chosen?.url === p.url}
            aria-label={t("photo.option", { number: i + 1, site: p.site })}
            onClick={() => onChoose(p)}
            className="relative block aspect-[4/3] w-full overflow-hidden rounded-cell bg-panel-sunken ring-offset-2 ring-offset-panel focus-visible:ring-2 focus-visible:ring-accent focus-visible:outline-none aria-pressed:ring-2 aria-pressed:ring-accent"
          >
            <img
              src={p.thumb_url}
              alt=""
              loading="lazy"
              referrerPolicy="no-referrer"
              onError={() => onBroken(p)}
              className="size-full object-cover"
            />
            {chosen?.url === p.url && (
              <span className="absolute top-1.5 right-1.5 grid size-5 place-items-center rounded-full bg-accent text-on-accent">
                <Check className="size-3" strokeWidth={3} aria-hidden />
              </span>
            )}
          </button>
          <span className="mt-1 block truncate text-caption text-ink-muted max-sm:hidden">
            {p.site}
          </span>
        </li>
      ))}
    </ul>
  )
}
