import { useEffect, useState } from "react"
import { useTranslation } from "react-i18next"
import { ImagePlus, Images, Trash2 } from "lucide-react"

import { Button } from "@/components/ui/button"
import { imageURL } from "@/lib/image-url"
import { useDeleteImage, useUploadImage } from "@/lib/queries/images"
import { cn } from "@/lib/utils"

import { PHOTO_ASPECT } from "./crop"
import { imageFileFrom } from "./image-file"
import { PhotoPicker } from "./PhotoPicker"
import {
  PhotoSuggestions,
  type PhotoSuggestionsProps,
} from "./PhotoSuggestions"
import { useObjectUrl } from "./use-object-url"

type BoundProps = {
  mode: "bound"
  entityId: number
  currentImagePath: string | null
}

type StagedProps = {
  mode: "staged"
  stagedBlob: Blob | null
  onStagedChange: (blob: Blob | null) => void
}

export type ImageFieldProps = (BoundProps | StagedProps) & {
  /** The food's name, searched when the picker opens. */
  name: string
  /** Web photos to choose from, right below the photo. */
  suggestions?: PhotoSuggestionsProps
}

/** The photo of a food. A click on it opens the picker; a photo pasted or
 *  dropped here opens it with that photo. */
export function ImageField(props: ImageFieldProps) {
  const { t } = useTranslation()
  const upload = useUploadImage()
  const remove = useDeleteImage()
  const [picker, setPicker] = useState<{ file: File | null } | null>(null)
  const [dragging, setDragging] = useState(false)
  // Replacing the photo keeps its path, so the preview needs a new URL.
  const [version, setVersion] = useState(0)

  const staged = useObjectUrl(props.mode === "staged" ? props.stagedBlob : null)
  const src =
    props.mode === "staged"
      ? staged
      : imageURL(props.currentImagePath, version, 800)

  const open = picker !== null
  useEffect(() => {
    if (open) return // the picker takes pastes itself
    function onPaste(e: ClipboardEvent) {
      const file = imageFileFrom(e.clipboardData)
      if (!file) return
      e.preventDefault()
      setPicker({ file })
    }
    document.addEventListener("paste", onPaste)
    return () => document.removeEventListener("paste", onPaste)
  }, [open])

  async function save(photo: Blob) {
    if (props.mode === "staged") {
      props.onStagedChange(photo)
      return
    }
    await upload.mutateAsync({ id: props.entityId, file: photo })
    setVersion(Date.now())
  }

  function onRemove() {
    if (props.mode === "staged") props.onStagedChange(null)
    else remove.mutate({ id: props.entityId })
  }

  return (
    <>
      <div
        className={cn(
          "flex max-w-md flex-col gap-3 rounded-cell",
          dragging && "outline-2 outline-offset-4 outline-accent outline-dashed"
        )}
        onDragOver={(e) => {
          if (!e.dataTransfer.types.includes("Files")) return
          e.preventDefault()
          setDragging(true)
        }}
        onDragLeave={(e) => {
          if (!e.currentTarget.contains(e.relatedTarget as Node | null))
            setDragging(false)
        }}
        onDrop={(e) => {
          setDragging(false)
          const file = imageFileFrom(e.dataTransfer)
          if (!file) return
          e.preventDefault()
          setPicker({ file })
        }}
      >
        <button
          type="button"
          onClick={() => setPicker({ file: null })}
          className="group relative block w-full overflow-hidden rounded-cell bg-panel-sunken focus-visible:ring-2 focus-visible:ring-accent focus-visible:ring-offset-2 focus-visible:outline-none"
          style={{ aspectRatio: PHOTO_ASPECT }}
          data-testid="photo-open"
        >
          {src ? (
            <>
              <img src={src} alt="" className="size-full object-cover" />
              <span className="absolute right-3 bottom-3 flex items-center gap-2 rounded-[8px] border border-line bg-panel px-3 py-2 text-small font-semibold text-ink group-hover:bg-panel-sunken">
                <Images className="size-4" strokeWidth={1.5} aria-hidden />
                {t("photo.change")}
              </span>
            </>
          ) : (
            <span className="flex size-full flex-col items-center justify-center gap-2 text-body font-semibold text-ink-muted group-hover:text-ink">
              <ImagePlus className="size-7" strokeWidth={1.5} aria-hidden />
              {t("photo.add")}
            </span>
          )}
        </button>
        {props.suggestions && (
          <PhotoSuggestions
            key={props.suggestions.words}
            {...props.suggestions}
            onMore={() => setPicker({ file: null })}
          />
        )}
        {src && (
          <Button
            type="button"
            variant="ghost"
            size="sm"
            className="self-start text-ink-muted pointer-coarse:h-11"
            disabled={remove.isPending}
            onClick={onRemove}
          >
            <Trash2 data-icon="inline-start" strokeWidth={1.5} aria-hidden />
            {t("photo.remove")}
          </Button>
        )}
      </div>
      <PhotoPicker
        open={open}
        onClose={() => setPicker(null)}
        name={props.name}
        file={picker?.file}
        aspect={PHOTO_ASPECT}
        onPick={save}
      />
    </>
  )
}
