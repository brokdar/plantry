import { Plus, X } from "lucide-react"
import { useRef, useState } from "react"
import { useTranslation } from "react-i18next"

import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { DIET_TYPES, type DietType } from "@/lib/api/profile"

import { OptionCards } from "./controls"

/*
 * Controlled profile editors shared by Settings → You & household and the
 * setup wizard. They hold no server state: the owner decides when to save.
 */

/** Diet type as four cards. */
export function DietTypePicker({
  value,
  onChange,
}: {
  value: DietType
  onChange: (next: DietType) => void
}) {
  const { t } = useTranslation()
  return (
    <OptionCards
      name="diet-type"
      legend={t("settings_page.household.diet_label")}
      value={value}
      onChange={onChange}
      options={DIET_TYPES.map((d) => ({
        value: d,
        label: t(`settings_page.household.diet.${d}`),
      }))}
    />
  )
}

/** Allergies and restrictions as removable chips (`dietary_restrictions`). */
export function AllergiesInput({
  value,
  onChange,
}: {
  value: string[]
  onChange: (next: string[]) => void
}) {
  const { t } = useTranslation()
  const [draft, setDraft] = useState("")
  const inputRef = useRef<HTMLInputElement>(null)

  function add() {
    const trimmed = draft.trim()
    if (!trimmed || value.includes(trimmed)) return
    onChange([...value, trimmed])
    setDraft("")
    inputRef.current?.focus()
  }

  return (
    <div className="flex flex-col gap-2">
      {value.length > 0 && (
        <ul className="flex flex-wrap gap-2">
          {value.map((tag) => (
            <li
              key={tag}
              className="flex items-center gap-1 rounded-cell border border-line bg-panel py-0.5 pr-0.5 pl-2 text-body text-ink"
            >
              {tag}
              <button
                type="button"
                onClick={() => onChange(value.filter((r) => r !== tag))}
                className="flex size-6 items-center justify-center rounded-cell text-ink-muted hover:text-danger pointer-coarse:size-11"
                aria-label={t("profile.remove_restriction", { tag })}
              >
                <X className="size-4" strokeWidth={1.5} aria-hidden />
              </button>
            </li>
          ))}
        </ul>
      )}
      <div className="flex gap-2">
        <Input
          ref={inputRef}
          value={draft}
          onChange={(e) => setDraft(e.target.value)}
          placeholder={t("profile.restriction_placeholder")}
          aria-label={t("settings_page.household.allergies_label")}
          onKeyDown={(e) => {
            if (e.key === "Enter") {
              e.preventDefault()
              add()
            }
          }}
          className="max-w-xs pointer-coarse:h-11"
        />
        <Button
          type="button"
          variant="outline"
          onClick={add}
          className="pointer-coarse:h-11"
        >
          <Plus data-icon="inline-start" strokeWidth={1.5} aria-hidden />
          {t("profile.add_restriction")}
        </Button>
      </div>
    </div>
  )
}
