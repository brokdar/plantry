import { Info, Plus, X } from "lucide-react"
import { useRef, useState } from "react"
import { useTranslation } from "react-i18next"

import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import {
  charCount,
  CHIP_MAX,
  CHIPS_MAX,
  DIET_TYPES,
  type DietType,
} from "@/lib/api/profile"

import { CharCount } from "./CharCount"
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

/** Allergies and restrictions as removable chips (`dietary_restrictions`),
 *  each with the allergen groups plans are checked for because of it. A chip
 *  that names none is pointed out: only the assistant reads it. */
export function AllergiesInput({
  value,
  onChange,
  allergens,
  unknownHint,
}: {
  value: string[]
  onChange: (next: string[]) => void
  /** Chip to allergen codes, `[]` for a chip naming none. Nothing is said
   *  about a chip that is missing: its answer is not known (yet). */
  allergens: Record<string, string[]> | undefined
  /** How to rule out a single food instead, after the notice. */
  unknownHint: React.ReactNode
}) {
  const { t, i18n } = useTranslation()
  const [draft, setDraft] = useState("")
  const inputRef = useRef<HTMLInputElement>(null)

  const full = value.length >= CHIPS_MAX

  function add() {
    const trimmed = draft.trim()
    if (!trimmed || value.includes(trimmed) || full) return
    onChange([...value, trimmed])
    setDraft("")
    inputRef.current?.focus()
  }

  const list = new Intl.ListFormat(i18n.language, { type: "conjunction" })
  const unknown = value.filter((tag) => allergens?.[tag]?.length === 0)

  return (
    <div className="flex flex-col gap-2">
      {value.length > 0 && (
        <ul className="flex flex-wrap gap-2">
          {value.map((tag) => (
            <li
              key={tag}
              className="flex max-w-full items-center gap-1 rounded-cell border border-line bg-panel py-0.5 pr-0.5 pl-2 text-body text-ink"
            >
              <span className="flex min-w-0 flex-wrap items-baseline gap-x-2">
                <span className="min-w-0 wrap-anywhere">{tag}</span>
                {!!allergens?.[tag]?.length && (
                  <span className="text-small text-ink-muted">
                    {t("settings_page.household.allergies_checked_as", {
                      groups: list.format(
                        allergens[tag].map((code) =>
                          t(`settings_page.household.allergen.${code}`, {
                            defaultValue: code,
                          })
                        )
                      ),
                    })}
                  </span>
                )}
              </span>
              <button
                type="button"
                onClick={() => onChange(value.filter((r) => r !== tag))}
                className="flex size-6 shrink-0 items-center justify-center rounded-cell text-ink-muted hover:text-danger pointer-coarse:size-11"
                aria-label={t("profile.remove_restriction", { tag })}
              >
                <X className="size-4" strokeWidth={1.5} aria-hidden />
              </button>
            </li>
          ))}
        </ul>
      )}
      {/* Always mounted, so screen readers announce the notice; out of the
          flow while empty, so it takes no gap. */}
      <div
        role="status"
        data-testid="allergies-unchecked"
        className="empty:absolute"
      >
        {unknown.length > 0 && (
          <div className="flex items-start gap-2 text-small text-ink">
            <Info
              className="mt-0.5 size-4 shrink-0 text-ink-muted"
              strokeWidth={1.5}
              aria-hidden
            />
            <p className="min-w-0 wrap-anywhere">
              {t("settings_page.household.allergies_unchecked", {
                count: unknown.length,
                names: list.format(
                  unknown.map((name) =>
                    t("settings_page.household.allergies_quoted", { name })
                  )
                ),
              })}{" "}
              {unknownHint}
            </p>
          </div>
        )}
      </div>
      <div className="flex gap-2">
        <Input
          ref={inputRef}
          value={draft}
          maxLength={CHIP_MAX}
          disabled={full}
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
          disabled={full}
          className="pointer-coarse:h-11"
        >
          <Plus data-icon="inline-start" strokeWidth={1.5} aria-hidden />
          {t("profile.add_restriction")}
        </Button>
      </div>
      <CharCount count={charCount(draft)} max={CHIP_MAX} />
      {full && (
        <p className="text-small text-ink-muted" data-testid="chips-full">
          {t("settings_page.household.allergies_full", {
            max: CHIPS_MAX,
            // An old list may hold more; the new entry needs a place too.
            count: value.length - CHIPS_MAX + 1,
          })}
        </p>
      )}
    </div>
  )
}
