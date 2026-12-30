import { Pencil, Plus, X } from "lucide-react"
import { useRef, useState } from "react"
import { useTranslation } from "react-i18next"

import { Button } from "@/components/ui/button"
import type { FoodRule, StoredFoodRule } from "@/lib/api/food-rules"
import type { TimeSlot } from "@/lib/api/slots"
import { foodRuleSentence } from "@/lib/food-rule-text"
import {
  foodRuleKey,
  useFoodRules,
  useRemoveFoodRule,
} from "@/lib/queries/food-rules"
import { useTimeSlots } from "@/lib/queries/slots"

import { SettingNote, SettingsGroup } from "./controls"
import { FoodRuleForm } from "./FoodRuleForm"

/** The most rules a household has (the server checks the same). */
const MAX_RULES = 20

/** Settings → Taste → Food rules: what is never eaten, or wanted, at some
 *  meals of every week, each rule as one sentence. */
export function FoodRulesGroup() {
  const { t } = useTranslation()
  const { data: rules } = useFoodRules()
  const slots = useTimeSlots().data?.items
  const { remove, isPending } = useRemoveFoodRule()
  // The key of the rule in the form, or "new".
  const [open, setOpen] = useState<string | null>(null)
  // The button that opened the last form takes the focus when it is back.
  const [back, setBack] = useState<string | null>(null)
  const addRef = useRef<HTMLButtonElement>(null)
  function close(saved?: FoodRule) {
    setBack(saved && open !== "new" ? foodRuleKey(saved) : open)
    setOpen(null)
  }

  if (!rules || !slots) return null
  const full = rules.length >= MAX_RULES
  // A rule that is gone, changed on another device, has no form any more.
  const editing =
    open === "new" || rules.some((rule) => foodRuleKey(rule) === open)
  return (
    <SettingsGroup
      title={t("settings_page.taste.rules.title")}
      description={t("settings_page.taste.rules.effect")}
    >
      {rules.length === 0 && (
        <p className="py-3 text-small text-ink-muted">
          {t("settings_page.taste.rules.empty")}
        </p>
      )}
      <ul data-testid="food-rules">
        {rules.map((rule, i) => {
          const key = foodRuleKey(rule)
          return open === key ? (
            <li key={key} className="border-b border-line last:border-b-0">
              <FoodRuleForm rule={rule} slots={slots} onClose={close} />
            </li>
          ) : (
            <RuleRow
              key={key}
              rule={rule}
              slots={slots}
              focusEdit={back === key}
              // One form at a time, and nothing else changes beside it.
              editable={!editing}
              onEdit={() => setOpen(key)}
              removable={!editing && !isPending}
              onRemove={() => {
                setBack(null)
                remove(rule, i, () => addRef.current?.focus())
              }}
            />
          )
        })}
      </ul>
      {open === "new" ? (
        <FoodRuleForm slots={slots} onClose={close} />
      ) : (
        <Button
          ref={addRef}
          type="button"
          variant="outline"
          className="mt-3 self-start aria-disabled:opacity-50 pointer-coarse:h-11"
          // Not disabled: it takes the focus back also when the list is full.
          aria-disabled={full || editing || undefined}
          autoFocus={back === "new"}
          onClick={() => {
            if (!full && !editing) setOpen("new")
          }}
        >
          <Plus data-icon="inline-start" strokeWidth={1.5} aria-hidden />
          {t("settings_page.taste.rules.add")}
        </Button>
      )}
      <p className="pt-3 text-small text-ink-muted">
        {t(
          full ? "error.food_rule.too_many" : "settings_page.taste.rules.note"
        )}
      </p>
    </SettingsGroup>
  )
}

function RuleRow({
  rule,
  slots,
  focusEdit,
  editable,
  removable,
  onEdit,
  onRemove,
}: {
  rule: StoredFoodRule
  slots: TimeSlot[]
  focusEdit: boolean
  editable: boolean
  removable: boolean
  onEdit: () => void
  onRemove: () => void
}) {
  const { t, i18n } = useTranslation()
  const sentence = foodRuleSentence(rule, slots, i18n)
  const matches = t(`settings_page.taste.rules.matches.${rule.rule}`, {
    count: rule.dishes,
  })
  return (
    <li
      data-testid="food-rule"
      className="flex flex-col gap-2 border-b border-line py-3 last:border-b-0 sm:flex-row sm:items-center sm:justify-between"
    >
      <div className="flex min-w-0 flex-col">
        <span className="text-body wrap-anywhere text-ink">{sentence}</span>
        {rule.rule === "want" && rule.dishes === 0 ? (
          <SettingNote testId="food-rule-unmatched">{matches}</SettingNote>
        ) : (
          <span className="text-small text-ink-muted">{matches}</span>
        )}
      </div>
      <span className="flex shrink-0 flex-wrap gap-2">
        <Button
          type="button"
          variant="outline"
          size="sm"
          className="pointer-coarse:h-11"
          autoFocus={focusEdit}
          disabled={!editable}
          onClick={onEdit}
          aria-label={t("settings_page.taste.rules.edit_label", {
            rule: sentence,
          })}
        >
          <Pencil data-icon="inline-start" strokeWidth={1.5} aria-hidden />
          {t("settings_page.taste.rules.edit")}
        </Button>
        <Button
          type="button"
          variant="outline"
          size="sm"
          className="pointer-coarse:h-11"
          disabled={!removable}
          onClick={onRemove}
          aria-label={t("settings_page.taste.remove_label", { name: sentence })}
        >
          <X data-icon="inline-start" strokeWidth={1.5} aria-hidden />
          {t("settings_page.taste.remove")}
        </Button>
      </span>
    </li>
  )
}
