import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { useTranslation } from "react-i18next"

import {
  addBasic,
  getKitchen,
  removeBasic,
  updateKitchen,
  type Kitchen,
  type KitchenSettings,
} from "@/lib/api/kitchen"
import { toastError } from "@/lib/toast"

import { kitchenKeys } from "./keys"
import { invalidatePlanViews } from "./plan"

export function useKitchen() {
  return useQuery({ queryKey: kitchenKeys.detail, queryFn: getKitchen })
}

const PATCH_KITCHEN_KEY = ["kitchen", "patch"] as const

/**
 * Saves some kitchen settings. `PUT /api/kitchen` replaces every setting, so
 * the patch is merged into the kitchen read from the server just before: a
 * cached copy would write back what another place has changed since, or what
 * failed to save here. Unlike `usePatchProfile` the cache changes in the call
 * itself, not in `onMutate` (which waits its turn in the serial queue): its
 * lists are edited from the cached value, so a second click right after the
 * first must already see it. A failure toasts and refetches.
 */
export function usePatchKitchen() {
  const qc = useQueryClient()
  const { t } = useTranslation()
  const isLast = () => qc.isMutating({ mutationKey: PATCH_KITCHEN_KEY }) <= 1
  const m = useMutation({
    mutationKey: PATCH_KITCHEN_KEY,
    scope: { id: "kitchen" },
    mutationFn: async (patch: Partial<KitchenSettings>) => {
      const stored = await getKitchen()
      return updateKitchen({
        minutes_weekday: stored.minutes_weekday,
        minutes_weekend: stored.minutes_weekend,
        minutes_count: stored.minutes_count,
        skill: stored.skill,
        equipment: stored.equipment,
        heat: stored.heat,
        ...patch,
      })
    },
    // The plan check reads the cooking days, the minutes and the equipment.
    onSuccess: (data) => {
      if (isLast()) qc.setQueryData(kitchenKeys.detail, data)
      return invalidatePlanViews(qc)
    },
    // With another patch queued, that one brings the stored kitchen: a
    // refetch now would land after it and show the state before it.
    onError: (err) => {
      toastError(err, t)
      if (isLast()) {
        void qc.invalidateQueries({ queryKey: kitchenKeys.detail })
      }
    },
  })
  const apply = (patch: Partial<KitchenSettings>) => {
    void qc.cancelQueries({ queryKey: kitchenKeys.detail })
    qc.setQueryData<Kitchen>(kitchenKeys.detail, (prev) =>
      prev ? { ...prev, ...patch } : prev
    )
  }
  return {
    mutate: (
      patch: Partial<KitchenSettings>,
      options?: Parameters<typeof m.mutate>[1]
    ) => {
      apply(patch)
      m.mutate(patch, options)
    },
    mutateAsync: (patch: Partial<KitchenSettings>) => {
      apply(patch)
      return m.mutateAsync(patch)
    },
  }
}

/** Marks a food as always at home, or takes it off the list. */
export function useSetBasic() {
  const qc = useQueryClient()
  const { t } = useTranslation()
  return useMutation({
    mutationFn: ({ id, atHome }: { id: number; atHome: boolean }) =>
      atHome ? addBasic(id) : removeBasic(id),
    onSuccess: () => qc.invalidateQueries({ queryKey: kitchenKeys.detail }),
    onError: (err) => toastError(err, t),
  })
}
