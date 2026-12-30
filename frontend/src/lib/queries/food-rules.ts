import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { useTranslation } from "react-i18next"

import { ApiError } from "@/lib/api/client"
import {
  listFoodRules,
  putFoodRules,
  type FoodRule,
} from "@/lib/api/food-rules"
import { toastError } from "@/lib/toast"

import { foodRuleKeys } from "./keys"
import { invalidatePlanViews, useUndoToast } from "./plan"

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

/** The server refused the list because of the rule being saved. */
export class FoodRuleRefused extends ApiError {
  /** The rule it equals or contradicts. */
  other?: FoodRule

  constructor(err: ApiError, other?: FoodRule) {
    super(err.status, err.messageKey, err.existingId, err.params)
    this.other = other
  }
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
  const items = stored.filter((_, n) => n !== i)
  if (next) items.splice(i >= 0 ? i : (at ?? items.length), 0, next)
  try {
    return (await putFoodRules(items)).items
  } catch (err) {
    if (
      !(err instanceof ApiError) ||
      !err.messageKey.startsWith("error.food_rule.")
    )
      throw err
    const { rule, other } = err.params ?? {}
    throw new FoodRuleRefused(
      err,
      [rule, other].map((n) => items[Number(n) - 1]).find((r) => r !== next)
    )
  }
}

/** `quiet` leaves a refusal to the caller; any other error is a toast. */
function useChangeRules(quiet: boolean) {
  const qc = useQueryClient()
  const { t } = useTranslation()
  return useMutation({
    scope: { id: "food-rules" },
    mutationFn: changeRules,
    onSuccess: (items) => {
      qc.setQueryData(foodRuleKeys.all, items)
      return invalidatePlanViews(qc)
    },
    onError: (err) => {
      if (!quiet || !(err instanceof FoodRuleRefused)) toastError(err, t)
    },
  })
}

/** Adds or replaces a rule; the form shows a refusal beside its fields. */
export const useSaveFoodRule = () => useChangeRules(true)

/** Removes the rule at a place; Undo puts it back there. */
export function useRemoveFoodRule() {
  const { t } = useTranslation()
  const offer = useUndoToast()
  const { mutate, mutateAsync, isPending } = useChangeRules(false)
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
