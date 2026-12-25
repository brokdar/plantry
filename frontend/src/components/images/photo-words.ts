const PACK_SIZE =
  /(^|\s)\d+([.,]\d+)?\s?(g|kg|ml|cl|l|x|stück|stk)(?=$|[\s,.)])/giu

/** The words that find the food itself: a product's name without its brand
 *  and pack size, which would find photos of the package. */
export function photoWords(name: string, brands = ""): string {
  let words = name
  for (const brand of brands.split(",").map((b) => b.trim())) {
    if (!brand) continue
    const literal = brand.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")
    words = words.replace(
      new RegExp(`(^|[^\\p{L}\\p{N}])${literal}(?=$|[^\\p{L}\\p{N}])`, "giu"),
      "$1"
    )
  }
  words = words
    .replace(PACK_SIZE, " ")
    .replace(/\s+(?=[\s,.)])/g, "")
    .replace(/^[\s,;:–-]+|[\s,;:–-]+$/g, "")
  return words || name.trim()
}
