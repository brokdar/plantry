/** The first image in a paste or a drop. */
export function imageFileFrom(data: DataTransfer | null): File | null {
  return (
    Array.from(data?.files ?? []).find((f) => f.type.startsWith("image/")) ??
    null
  )
}
