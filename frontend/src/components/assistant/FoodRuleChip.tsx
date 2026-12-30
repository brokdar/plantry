import { useRef, useState } from "react"
import { useTranslation } from "react-i18next"

import { SettingNote } from "@/components/settings/controls"
import { Button } from "@/components/ui/button"
import type { FoodRule, FoodRuleOffer } from "@/lib/api/food-rules"
import { foodRuleSentence } from "@/lib/food-rule-text"
import {
  FoodRuleRefused,
  foodRuleKey,
  foodRuleRefusal,
  useFoodRules,
  useSaveFoodRule,
} from "@/lib/queries/food-rules"
import { useTimeSlots } from "@/lib/queries/slots"

/** A lasting wish of the user as the food rule it would be. Only a tap saves it;
 *  one that is a saved rule, also after a reload, is not offered again. */
export function FoodRuleChip({ offer }: { offer: FoodRuleOffer }) {
  const { t, i18n } = useTranslation()
  const box = useRef<HTMLDivElement>(null)
  const [dismissed, setDismissed] = useState(false)
  const rules = useFoodRules()
  const slots = useTimeSlots().data?.items
  // The buttons go with the tap: the focus stays at the rule.
  const save = useSaveFoodRule(() => box.current?.focus())
  const { food, weekdays, slot_id } = offer
  // Without its meal the sentence would say every meal.
  const slotGone = slot_id !== null && !slots?.some((s) => s.id === slot_id)
  if (dismissed || rules.isPending || !slots || slotGone) return null

  const rule: FoodRule = {
    rule: offer.want ? "want" : "never",
    food,
    weekdays,
    slot_id,
  }
  const key = (r: FoodRule) => foodRuleKey(r).toLowerCase()
  const saved = rules.data?.some((r) => key(r) === key(rule)) ?? false
  return (
    <div
      ref={box}
      tabIndex={-1}
      data-testid="assistant-food-rule"
      data-state={saved ? "saved" : "offered"}
      className="flex flex-col gap-2 rounded-cell border border-line bg-panel px-3 py-2 text-small text-ink outline-none"
    >
      {!saved && <p>{t("assistant.food_rule.ask")}</p>}
      <p className="text-body font-semibold wrap-anywhere">
        {foodRuleSentence(rule, slots, i18n)}
      </p>
      <SettingNote link="household" testId="assistant-food-rule-allergy">
        {!saved &&
          offer.allergen &&
          t("settings_page.assistant.note_rules.maybe_allergy")}
      </SettingNote>
      <SettingNote tone="info" link="taste" testId="assistant-food-rule-saved">
        {saved && t("assistant.food_rule.saved")}
      </SettingNote>
      {!saved && save.error instanceof FoodRuleRefused && (
        <p role="alert" className="text-danger">
          {foodRuleRefusal(save.error, slots, i18n)}
        </p>
      )}
      {!saved && (
        <div className="flex flex-wrap gap-2">
          <Button
            type="button"
            size="sm"
            className="pointer-coarse:h-11"
            disabled={save.isPending}
            onClick={() => save.mutate({ next: rule })}
          >
            {t("assistant.food_rule.keep")}
          </Button>
          <Button
            type="button"
            size="sm"
            variant="outline"
            className="pointer-coarse:h-11"
            disabled={save.isPending}
            onClick={() => {
              // The chip goes: the focus stays at the reply it stood under.
              box.current?.parentElement?.focus()
              setDismissed(true)
            }}
          >
            {t("assistant.food_rule.dismiss")}
          </Button>
        </div>
      )}
    </div>
  )
}
