import type { Area } from "react-easy-crop"

/** Every food photo has this shape. */
export const PHOTO_ASPECT = 4 / 3

// What the server stores at most; a smaller crop is never enlarged.
const MAX_OUTPUT_WIDTH = 1200
// The server encodes once more, so keep this pass invisible.
const JPEG_QUALITY = 0.95

/** Cuts area out of the image at src. An area that reaches past the image
 *  (the whole of a tall photo) gets white there. */
export async function renderCrop(
  src: string,
  area: Area,
  aspect: number
): Promise<Blob> {
  const image = new Image()
  image.src = src
  await image.decode()

  const canvas = document.createElement("canvas")
  canvas.width = Math.min(MAX_OUTPUT_WIDTH, Math.round(area.width))
  canvas.height = Math.round(canvas.width / aspect)
  const ctx = canvas.getContext("2d")
  if (!ctx) throw new Error("canvas 2d unavailable")
  ctx.fillStyle = "white"
  ctx.fillRect(0, 0, canvas.width, canvas.height)
  ctx.imageSmoothingQuality = "high"
  const scale = canvas.width / area.width
  ctx.drawImage(
    image,
    -area.x * scale,
    -area.y * scale,
    image.naturalWidth * scale,
    image.naturalHeight * scale
  )

  return new Promise((resolve, reject) => {
    canvas.toBlob(
      (blob) => (blob ? resolve(blob) : reject(new Error("toBlob failed"))),
      "image/jpeg",
      JPEG_QUALITY
    )
  })
}

/** The middle of the photo, cut to the shape. */
export async function cropMiddle(photo: Blob, aspect: number): Promise<Blob> {
  const src = URL.createObjectURL(photo)
  try {
    const image = new Image()
    image.src = src
    await image.decode()
    const area = middle(image.naturalWidth, image.naturalHeight, aspect)
    return await renderCrop(src, area, aspect)
  } finally {
    URL.revokeObjectURL(src)
  }
}

/** The largest centred area of this aspect. */
export function middle(width: number, height: number, aspect: number): Area {
  const w = Math.min(width, height * aspect)
  const h = w / aspect
  return { x: (width - w) / 2, y: (height - h) / 2, width: w, height: h }
}

/** The zoom at which the whole image is inside a crop of this aspect. */
export function wholeZoom(width: number, height: number, aspect: number) {
  const ratio = width / height / aspect
  return Math.min(ratio, 1 / ratio)
}
