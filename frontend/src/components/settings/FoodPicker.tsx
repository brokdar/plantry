import { Plus } from "lucide-react"
import { useDeferredValue, useRef, useState } from "react"
import { useTranslation } from "react-i18next"

import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { useFoods } from "@/lib/queries/foods"

/** Searches the ingredients and adds the tapped one to a list that already
 *  holds `listed` (the basics at home, the never list). */
export function FoodPicker({
  id,
  listed,
  addLabel,
  onAdd,
}: {
  /** id of the search field, for a visible label. */
  id?: string
  listed: { id: number }[]
  /** Accessible name of a match's button ("Add Salt to the basics"). */
  addLabel: (name: string) => string
  onAdd: (foodId: number) => void
}) {
  const { t } = useTranslation()
  const [search, setSearch] = useState("")
  const inputRef = useRef<HTMLInputElement>(null)
  const query = useDeferredValue(search.trim())
  const found = useFoods(
    { kind: "leaf", search: query, limit: 8 },
    { staleTime: 30_000 }
  )
  const taken = new Set(listed.map((f) => f.id))
  const matches = (found.data?.items ?? []).filter((f) => !taken.has(f.id))

  return (
    <>
      <Input
        id={id}
        ref={inputRef}
        type="search"
        value={search}
        onChange={(e) => setSearch(e.target.value)}
        placeholder={t("settings_page.food_picker.placeholder")}
        aria-label={t("settings_page.food_picker.label")}
        className="max-w-xs pointer-coarse:h-11"
      />
      {query !== "" &&
        (matches.length === 0 ? (
          !found.isPending && (
            <p className="text-small text-ink-muted">
              {t("settings_page.food_picker.no_match")}
            </p>
          )
        ) : (
          <ul className="flex flex-wrap gap-2">
            {matches.map((f) => (
              <li key={f.id}>
                <Button
                  type="button"
                  variant="outline"
                  onClick={() => {
                    onAdd(f.id)
                    setSearch("")
                    // The tapped button is gone: keep the focus here.
                    inputRef.current?.focus()
                  }}
                  aria-label={addLabel(f.name)}
                  className="pointer-coarse:h-11"
                >
                  <Plus
                    data-icon="inline-start"
                    strokeWidth={1.5}
                    aria-hidden
                  />
                  {f.name}
                </Button>
              </li>
            ))}
          </ul>
        ))}
    </>
  )
}
