import { useMutation, useQueryClient } from "@tanstack/react-query"
import { useTranslation } from "react-i18next"

import { deleteFeedback, putFeedback } from "@/lib/api/feedback"
import type { PlateFeedbackStatus } from "@/lib/api/feedback"
import { setFoodFavorite } from "@/lib/api/foods"
import { foodKeys } from "@/lib/queries/keys"
import { invalidatePlanViews, UNDO_MS } from "@/lib/queries/plan"
import { toast, toastError } from "@/lib/toast"

type Change =
  | { kind: "favorite"; foodId: number; favorite: boolean }
  | {
      kind: "rating"
      plateId: number
      /** The new rating; null takes it back. */
      status: PlateFeedbackStatus | null
    }

function apply(c: Change): Promise<unknown> {
  if (c.kind === "favorite") return setFoodFavorite(c.foodId, c.favorite)
  return c.status === null
    ? deleteFeedback(c.plateId)
    : putFeedback(c.plateId, { status: c.status })
}

/**
 * The tile's quick actions (D12): the recipe's favourite and the meal's
 * rating. Each change says what it did in a toast with Undo, which applies
 * the opposite change.
 */
export function useTileActions() {
  const { t } = useTranslation()
  const qc = useQueryClient()
  const change = useMutation({
    mutationFn: ({ next }: { next: Change; undo: Change | null }) =>
      apply(next),
    onSuccess: (_res, { next, undo }) => {
      void invalidatePlanViews(qc)
      void qc.invalidateQueries({ queryKey: foodKeys.all })
      const message =
        next.kind === "favorite"
          ? t(next.favorite ? "plan.tile.fav_set" : "plan.tile.fav_unset")
          : t(
              next.status === null
                ? "plan.tile.rate_unset"
                : `plan.tile.rate_set_${next.status}`
            )
      toast(message, {
        duration: UNDO_MS,
        action: undo
          ? {
              label: t("common.undo"),
              onClick: () => change.mutate({ next: undo, undo: null }),
            }
          : undefined,
      })
    },
    onError: (err) => toastError(err, t),
  })

  return {
    pending: change.isPending,
    setFavorite(foodId: number, favorite: boolean) {
      change.mutate({
        next: { kind: "favorite", foodId, favorite },
        undo: { kind: "favorite", foodId, favorite: !favorite },
      })
    },
    /** Sets `status`, or takes the rating back when `status` is the one
     *  given (`current`). */
    rate(
      plateId: number,
      status: PlateFeedbackStatus,
      current: PlateFeedbackStatus | null
    ) {
      const next = current === status ? null : status
      change.mutate({
        next: { kind: "rating", plateId, status: next },
        undo: { kind: "rating", plateId, status: current },
      })
    },
  }
}
