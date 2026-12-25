/** The smaller copies the server makes of a stored image (imagestore). */
type ImageWidth = 160 | 480 | 800

/** The stored image's own width: nothing larger is ever saved. */
const FULL_WIDTH = 1200

export function imageURL(
  path: string | null | undefined,
  version?: string | number | null,
  width?: ImageWidth
): string | undefined {
  if (!path) return undefined
  const query = new URLSearchParams()
  if (width) query.set("w", String(width))
  if (version) query.set("v", String(version))
  const suffix = query.size ? `?${query}` : ""
  return `/images/${path}${suffix}`
}

/** Every size of a stored image for `srcSet`; pair it with `sizes`. */
export function imageSrcSet(
  path: string,
  version?: string | number | null
): string {
  const smaller = ([160, 480, 800] as const).map(
    (w) => `${imageURL(path, version, w)} ${w}w`
  )
  return [...smaller, `${imageURL(path, version)} ${FULL_WIDTH}w`].join(", ")
}
