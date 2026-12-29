/** The allergen groups an ingredient can hold, in the backend's order
 *  (`gates.AllergenCodes`). */
export const ALLERGEN_CODES = [
  "nuts",
  "peanut",
  "dairy",
  "lactose",
  "egg",
  "gluten",
  "fish",
  "shellfish",
  "soy",
  "celery",
  "mustard",
  "sesame",
  "lupin",
] as const

/** What the user said per group: true, the ingredient contains it, false, it
 *  doesn't. A group without a key is automatic. */
export type AllergenWords = Record<string, boolean>

/** Where the answer for one group comes from (`allergens.state.<state>`):
 *  the user's word, their word on dairy or lactose, or the names. `nothing`
 *  is no "free of": the names just don't show it. `unknown`: the names are
 *  not read yet. */
export type AllergenState =
  | "said"
  | "dairy"
  | "no_dairy"
  | "lactose"
  | "name"
  | "nothing"
  | "unknown"

/** `gates.Allergens`' rule for one group, on words that are not saved yet.
 *  `inName` are the groups the names show, undefined while that is not known.
 *  A word about dairy is one about lactose too, and "contains lactose" is
 *  "contains dairy", unless the other one has its own word; "no lactose" says
 *  nothing about dairy. */
export function allergenState(
  code: string,
  words: AllergenWords,
  inName: readonly string[] | undefined
): AllergenState {
  if (words[code] !== undefined) return "said"
  if (code === "lactose" && words.dairy !== undefined) {
    return words.dairy ? "dairy" : "no_dairy"
  }
  if (code === "dairy" && words.lactose) return "lactose"
  if (!inName) return "unknown"
  return inName.includes(code) ? "name" : "nothing"
}

/** `words` with `changes` (what `changedWords` gives) made to them. */
export function withChanges(
  words: AllergenWords,
  changes: Record<string, boolean | null>
): AllergenWords {
  const merged = Object.entries({ ...words, ...changes })
  return Object.fromEntries(
    merged.filter((e): e is [string, boolean] => e[1] !== null)
  )
}

/** What changed between two sets of words, as `PUT /foods/{id}/allergens`
 *  takes it (null takes a word back); undefined when nothing did. */
export function changedWords(
  from: AllergenWords,
  to: AllergenWords
): Record<string, boolean | null> | undefined {
  const changed = ALLERGEN_CODES.filter((c) => from[c] !== to[c])
  if (changed.length === 0) return undefined
  return Object.fromEntries(changed.map((c) => [c, to[c] ?? null]))
}
