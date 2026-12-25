import { useState } from "react"
import Cropper, { type Area } from "react-easy-crop"
import { useTranslation } from "react-i18next"

import { cn } from "@/lib/utils"

import { wholeZoom } from "./crop"

const MAX_ZOOM = 4

/** The photo in its frame: drag to move, zoom in, or show all of it. Mount it
 *  anew (key) for another photo. */
export function PhotoCropper({
  src,
  aspect,
  onArea,
}: {
  src: string
  aspect: number
  onArea: (area: Area) => void
}) {
  const { t } = useTranslation()
  const [crop, setCrop] = useState({ x: 0, y: 0 })
  const [zoom, setZoom] = useState(1)
  const [whole, setWhole] = useState(1)

  function frame(z: number) {
    setCrop({ x: 0, y: 0 })
    setZoom(z)
  }

  return (
    <div className="flex flex-col gap-3">
      <div
        className="relative w-full overflow-hidden rounded-[10px] border border-line"
        style={{ aspectRatio: aspect }}
        data-testid="photo-cropper"
      >
        <Cropper
          image={src}
          crop={crop}
          zoom={zoom}
          minZoom={whole}
          maxZoom={MAX_ZOOM}
          aspect={aspect}
          objectFit="cover"
          // Zoomed out, the photo is smaller than its frame and moves freely.
          restrictPosition={zoom >= 1}
          zoomWithScroll={false}
          onCropChange={setCrop}
          onZoomChange={setZoom}
          onCropAreaChange={(_, pixels) => onArea(pixels)}
          onMediaLoaded={(m) =>
            setWhole(wholeZoom(m.naturalWidth, m.naturalHeight, aspect))
          }
          style={{
            containerStyle: { background: "white" },
            cropAreaStyle: { border: 0, boxShadow: "none" },
          }}
        />
      </div>
      <label className="flex items-center gap-3 text-small text-ink-muted">
        {t("photo.zoom")}
        <input
          type="range"
          min={whole}
          max={MAX_ZOOM}
          step={0.01}
          value={zoom}
          onChange={(e) => setZoom(Number(e.target.value))}
          className="min-w-0 flex-1 accent-accent pointer-coarse:h-8"
        />
      </label>
      {whole < 0.98 && (
        <div className="flex w-fit rounded-[9px] bg-panel-sunken p-[3px]">
          {(
            [
              ["fill", 1],
              ["whole", whole],
            ] as const
          ).map(([mode, z]) => (
            <button
              key={mode}
              type="button"
              aria-pressed={zoom === z}
              onClick={() => frame(z)}
              className={cn(
                "rounded-[7px] px-3 py-1 text-small font-semibold text-ink-muted focus-visible:ring-2 focus-visible:ring-accent focus-visible:outline-none pointer-coarse:py-2.5",
                zoom === z && "bg-panel text-ink shadow-card"
              )}
            >
              {t(`photo.${mode}`)}
            </button>
          ))}
        </div>
      )}
    </div>
  )
}
