import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import type { i18n } from "i18next"
import { useTranslation } from "react-i18next"

import { ApiError } from "@/lib/api/client"
import {
  listFoodRules,
  putFoodRules,
  suggestFoodRules,
  type FoodRule,
} from "@/lib/api/food-rules"
import type { TimeSlot } from "@/lib/api/slots"
import { foodRuleSentence } from "@/lib/food-rule-text"
import { toast, toastError } from "@/lib/toast"

import { foodRuleKeys } from "./keys"
import { invalidatePlanViews, useUndoToast } from "./plan"
import { useTimeSlots } from "./slots"

/** Always read again when shown: a new recipe changes what a rule matches, a
 *  deleted meal takes its rules with it. */
export function useFoodRules() {
  return useQuery({
    queryKey: foodRuleKeys.all,
    queryFn: async () => (await listFoodRules()).items,
    staleTime: 0,
  })
}

/** Two rules of a list never have the same key: the server refuses them. */
export const foodRuleKey = (r: FoodRule) =>
  [r.rule, r.food, r.slot_id, ...r.weekdays].join("|")

/** The server refused the list because of its rules. */
export class FoodRuleRefused extends ApiError {
  /** The saved rules at fault: the one the new rule equals or contradicts, or
   *  two that contradict each other (a lunch switched off can do that). */
  saved: FoodRule[]

  constructor(err: ApiError, saved: FoodRule[]) {
    super(err.status, err.messageKey, err.existingId, err.params)
    this.saved = saved
  }

  get reason() {
    return this.messageKey.replace("error.food_rule.", "")
  }
}

/** A refusal in words, with the saved rules at fault as sentences. */
export function foodRuleRefusal(
  { reason, saved }: FoodRuleRefused,
  slots: TimeSlot[],
  i18n: i18n
): string {
  if (reason === "too_many") return i18n.t("error.food_rule.too_many")
  const [rule, other] = saved.map((r) => foodRuleSentence(r, slots, i18n))
  return i18n.t(
    `settings_page.taste.rules.refused.${other ? "saved_clash" : reason}`,
    { rule, other }
  )
}

interface Change {
  /** The rule to replace or, without `next`, to remove. */
  was?: FoodRule
  next?: FoodRule
  /** The place of a rule that replaces none; the end without it. */
  at?: number
}

/** The PUT takes the whole list, so the change is applied to the list as the
 *  server has it now. */
async function changeRules({ was, next, at }: Change) {
  const stored: FoodRule[] = (await listFoodRules()).items
  const i = was
    ? stored.findIndex((r) => foodRuleKey(r) === foodRuleKey(was))
    : -1
  if (was && i < 0)
    throw new ApiError(409, "settings_page.taste.rules.changed_elsewhere")
  const items = stored.filter((_, n) => n !== i)
  if (next) items.splice(i >= 0 ? i : (at ?? items.length), 0, next)
  try {
    const saved = (await putFoodRules(items)).items
    return { items: saved, rule: next && saved[items.indexOf(next)] }
  } catch (err) {
    if (
      !(err instanceof ApiError) ||
      !err.messageKey.startsWith("error.food_rule.")
    )
      throw err
    const { rule, other } = err.params ?? {}
    throw new FoodRuleRefused(
      err,
      [other, rule]
        .flatMap((n) => items[Number(n) - 1] ?? [])
        .filter((r) => r !== next)
    )
  }
}

/** With `onSaved`, a caller's form shows a refusal; any other error is a toast.
 *  It gets the rule as saved, together with the new list. */
function useChangeRules(onSaved?: (rule: FoodRule) => void) {
  const qc = useQueryClient()
  const { t, i18n } = useTranslation()
  const slots = useTimeSlots().data?.items ?? []
  return useMutation({
    scope: { id: "food-rules" },
    mutationFn: changeRules,
    onSuccess: ({ items, rule }) => {
      qc.setQueryData(foodRuleKeys.all, items)
      if (rule) onSaved?.(rule)
      return invalidatePlanViews(qc)
    },
    onError: (err) => {
      // The list may be another one by now.
      void qc.invalidateQueries({ queryKey: foodRuleKeys.all })
      if (!(err instanceof FoodRuleRefused)) toastError(err, t)
      else if (!onSaved) toast.error(foodRuleRefusal(err, slots, i18n))
    },
  })
}

/** Adds or replaces a rule; the form shows a refusal beside its fields. */
export const useSaveFoodRule = (onSaved: (rule: FoodRule) => void) =>
  useChangeRules(onSaved)

/** The food rules in the stored notes to the assistant; a model reads them. */
export function useSuggestFoodRules() {
  const { t } = useTranslation()
  return useMutation({
    mutationFn: () => suggestFoodRules(),
    onError: (err) => toastError(err, t),
  })
}

/** Removes the rule at a place; Undo puts it back there. */
export function useRemoveFoodRule() {
  const { t } = useTranslation()
  const offer = useUndoToast()
  const { mutate, mutateAsync, isPending } = useChangeRules()
  function remove(rule: FoodRule, at: number, onRemoved: () => void) {
    mutateAsync({ was: rule }).then(
      () => {
        offer(t("settings_page.taste.rules.removed"), () =>
          mutate({ next: rule, at })
        )
        onRemoved()
      },
      () => {} // onError has said it
    )
  }
  return { remove, isPending }
}
