import { Link } from "@tanstack/react-router"
import { Check, Loader2, Plus, Search } from "lucide-react"
import { useState } from "react"
import { useTranslation } from "react-i18next"

import { Button } from "@/components/ui/button"
import type { SuggestedFoodRule } from "@/lib/api/food-rules"
import type { TimeSlot } from "@/lib/api/slots"
import { foodRuleSentence } from "@/lib/food-rule-text"
import {
  FoodRuleRefused,
  foodRuleKey,
  foodRuleRefusal,
  useSaveFoodRule,
  useSuggestFoodRules,
} from "@/lib/queries/food-rules"
import { useTimeSlots } from "@/lib/queries/slots"

import { SettingNote } from "./controls"

/** Finds food rules in the saved notes when asked, and offers each as the
 *  sentence it would be. Only a tap saves one, and the notes stay as they are. */
export function NoteRules({
  text,
  unsaved,
  blocked,
  save,
}: {
  /** The text in the field. */
  text: string
  /** It is not saved yet. */
  unsaved: boolean
  /** The text cannot be saved; the field says why. */
  blocked: boolean
  /** Saves the field; settles when the notes are stored. */
  save: () => Promise<unknown>
}) {
  const { t } = useTranslation()
  const find = useSuggestFoodRules()
  const [saving, setSaving] = useState(false)
  const [read, setRead] = useState("")
  const busy = saving || find.isPending
  // What was found in another text than the field holds is out of date.
  const current = !busy && read === text
  const found = current ? find.data : undefined

  function ask() {
    if (busy) return
    setSaving(true)
    setRead(text)
    void save()
      .then(
        () => find.mutate(),
        () => {} // the save has said it
      )
      .finally(() => setSaving(false))
  }

  let status = ""
  if (busy) status = t("settings_page.assistant.note_rules.reading")
  else if (unsaved && !blocked)
    status = t("settings_page.assistant.note_rules.unsaved")
  else if (found)
    status = found.items.length
      ? t("settings_page.assistant.note_rules.found", {
          count: found.items.length,
        })
      : t("settings_page.assistant.note_rules.none")

  return (
    <div className="flex flex-col gap-2">
      <Button
        type="button"
        variant="outline"
        className="h-auto min-h-8 self-start py-1 text-left whitespace-normal aria-disabled:opacity-50 pointer-coarse:min-h-11"
        disabled={blocked}
        // Not disabled: it keeps the focus while the notes are read.
        aria-disabled={busy || undefined}
        onClick={ask}
      >
        {busy ? (
          <Loader2
            data-icon="inline-start"
            className="motion-safe:animate-spin"
            strokeWidth={1.5}
            aria-hidden
          />
        ) : (
          <Search data-icon="inline-start" strokeWidth={1.5} aria-hidden />
        )}
        {t("settings_page.assistant.note_rules.find")}
      </Button>
      {/* Always mounted, so a screen reader hears the answer once. */}
      <p
        role="status"
        data-testid="note-rules-status"
        className="text-small text-ink-muted empty:absolute"
      >
        {status}
      </p>
      <SettingNote link="household" testId="note-rules-allergy">
        {found?.allergy && t("settings_page.assistant.note_rules.allergy")}
      </SettingNote>
      {find.data && find.data.items.length > 0 && (
        // Hidden, not gone: with the text come back, what was added still shows.
        <div hidden={!current}>
          <Suggestions key={find.submittedAt} items={find.data.items} />
        </div>
      )}
    </div>
  )
}

function Suggestions({ items }: { items: SuggestedFoodRule[] }) {
  const { t } = useTranslation()
  const slots = useTimeSlots().data?.items
  const [added, setAdded] = useState(false)
  if (!slots) return null
  return (
    <>
      <ul>
        {items.map((rule) => (
          <SuggestionRow
            key={foodRuleKey(rule)}
            rule={rule}
            slots={slots}
            onAdded={() => setAdded(true)}
          />
        ))}
      </ul>
      <SettingNote tone="info" link="taste" testId="note-rules-added">
        {added && t("settings_page.assistant.note_rules.added_note")}
      </SettingNote>
    </>
  )
}

function SuggestionRow({
  rule: { quote, allergen, ...rule },
  slots,
  onAdded,
}: {
  rule: SuggestedFoodRule
  slots: TimeSlot[]
  onAdded: () => void
}) {
  const { t, i18n } = useTranslation()
  const save = useSaveFoodRule(onAdded)
  const sentence = foodRuleSentence(rule, slots, i18n)
  const state = save.isSuccess ? "added" : "add"
  const Icon = save.isSuccess ? Check : Plus
  return (
    <li
      data-testid="note-rule"
      className="flex flex-col gap-2 border-b border-line py-3 last:border-b-0 sm:flex-row sm:items-center sm:justify-between"
    >
      <div className="flex min-w-0 flex-col">
        <span className="text-body wrap-anywhere text-ink">{sentence}</span>
        <span className="text-small wrap-anywhere text-ink-muted">
          {t("settings_page.assistant.note_rules.quote", { quote })}
        </span>
        {allergen && (
          <span className="text-small text-ink">
            {t("settings_page.assistant.note_rules.maybe_allergy")}{" "}
            <Link
              to="/settings/$section"
              params={{ section: "household" }}
              className="text-accent underline"
            >
              {t("settings_page.open_section", {
                section: t("settings_page.sections.household.title"),
              })}
            </Link>
          </span>
        )}
        {save.error instanceof FoodRuleRefused && (
          <p role="alert" className="text-small text-danger">
            {foodRuleRefusal(save.error, slots, i18n)}
          </p>
        )}
      </div>
      <Button
        type="button"
        variant={save.isSuccess ? "ghost" : "outline"}
        size="sm"
        className="shrink-0 self-start sm:self-auto pointer-coarse:h-11"
        // Not disabled: it keeps the focus when the rule is added.
        aria-disabled={save.isPending || save.isSuccess || undefined}
        aria-label={t(`settings_page.assistant.note_rules.${state}_label`, {
          rule: sentence,
        })}
        onClick={() => {
          if (!save.isPending && !save.isSuccess)
            save.mutate({
              next: {
                rule: rule.rule,
                food: rule.food,
                weekdays: rule.weekdays,
                slot_id: rule.slot_id,
              },
            })
        }}
      >
        <Icon data-icon="inline-start" strokeWidth={1.5} aria-hidden />
        {t(`settings_page.assistant.note_rules.${state}`)}
      </Button>
    </li>
  )
}
