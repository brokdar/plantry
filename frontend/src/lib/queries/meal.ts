import {
  useIsMutating,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query"
import { useTranslation } from "react-i18next"

import {
  copyPlate,
  getAlternatives,
  getWeekHelp,
  moveCook,
  movePlate,
  replaceComponent,
  setAway,
  type AlsoChanged,
  type Alternative,
  type AlternativesInput,
  type AwayInput,
  type MealCell,
  type MoveInput,
  type Undo,
} from "@/lib/api/meal"
import type { EditIssues } from "@/lib/api/plan"
import {
  addPlateComponent,
  deletePlateComponent,
  updatePlateComponent,
} from "@/lib/api/plates"
import { toastError } from "@/lib/toast"

import { mealKeys } from "./keys"
import {
  actionIssues,
  emptyUndo,
  invalidatePlanViews,
  mergeUndo,
  useRevertUndo,
} from "./plan"

// Meal-level actions (meal editing slice 5). Each hook owns its invalidation
// and error toast and offers one Undo through the revert token. `describe`
// turns the response's also_changed into the toast's second line.

export type DescribeAlsoChanged = (list: AlsoChanged[]) => string | undefined

/** POST /api/plates/{id}/move, with Undo. */
export function useMovePlate(describe?: DescribeAlsoChanged) {
  const qc = useQueryClient()
  const { t } = useTranslation()
  const offerRevert = useRevertUndo()
  return useMutation({
    mutationFn: ({ id, input }: { id: number; input: MoveInput }) =>
      movePlate(id, input),
    onSuccess: (res, { input }) => {
      offerRevert(
        res.undo,
        t(
          input.occupant === "swap"
            ? "plan.meal.undo.swapped"
            : "plan.meal.undo.moved"
        ),
        describe?.(res.also_changed),
        res.issues
      )
      return invalidatePlanViews(qc)
    },
    onError: (err) => toastError(err, t),
  })
}

/** POST /api/plates/{id}/copy, with Undo. */
export function useCopyPlate() {
  const qc = useQueryClient()
  const { t } = useTranslation()
  const offerRevert = useRevertUndo()
  return useMutation({
    mutationFn: ({
      id,
      cells,
      as,
    }: {
      id: number
      cells: MealCell[]
      as: "fresh" | "leftover"
    }) => copyPlate(id, cells, as),
    onSuccess: (res) => {
      offerRevert(res.undo, t("plan.meal.undo.copied"), undefined, res.issues)
      return invalidatePlanViews(qc)
    },
    onError: (err) => toastError(err, t),
  })
}

/** POST /api/cook-sessions/{id}/move-cook, with Undo; a refusal shows the
 *  backend's message. */
export function useMoveCook() {
  const qc = useQueryClient()
  const { t } = useTranslation()
  const offerRevert = useRevertUndo()
  return useMutation({
    mutationFn: ({ id, cell }: { id: number; cell: MealCell }) =>
      moveCook(id, cell),
    onSuccess: (res) => {
      offerRevert(
        res.undo,
        t("plan.meal.undo.cook_moved"),
        undefined,
        res.issues
      )
      return invalidatePlanViews(qc)
    },
    onError: (err) => toastError(err, t),
  })
}

/** POST /api/availability/away (a cell or a whole day), with Undo. */
export function useSetAway(describe?: DescribeAlsoChanged) {
  const qc = useQueryClient()
  const { t } = useTranslation()
  const offerRevert = useRevertUndo()
  return useMutation({
    mutationFn: (input: AwayInput) => setAway(input),
    onSuccess: (res, input) => {
      offerRevert(
        res.undo,
        t("date" in input ? "plan.meal.undo.day_away" : "plan.meal.undo.away"),
        describe?.(res.also_changed),
        res.issues
      )
      void qc.invalidateQueries({ queryKey: ["availability"] })
      return invalidatePlanViews(qc)
    },
    onError: (err) => toastError(err, t),
  })
}

/** The ranked alternatives for a plate (writes nothing). */
export function useAlternatives(
  start: string,
  input: AlternativesInput | null
) {
  return useQuery({
    queryKey: mealKeys.alternatives(start, input),
    queryFn: () => getAlternatives(start, input!),
    enabled: input !== null,
  })
}

const APPLY_KEY = ["apply-alternative"]

/** An alternative or a way is being saved, by whatever part of the screen. */
export function useIsApplying() {
  return useIsMutating({ mutationKey: APPLY_KEY }) > 0
}

/** What helps the week (writes nothing). Always asked anew when it opens, and
 *  again after every plan change while it is open. */
export function useWeekHelp(start: string) {
  return useQuery({
    queryKey: mealKeys.ways(start),
    queryFn: () => getWeekHelp(start),
    staleTime: 0,
    gcTime: 0,
  })
}

/**
 * Applies an alternative's ops as one action with one Undo. A swap, or an
 * add from a batch with the remove of what it replaces, is one replace;
 * an add alone adds, another amount is one update; every other remove follows. The calls run in order
 * and the Undo covers the whole sequence (first to last token). When a
 * later call fails, the calls before it stay committed: the Undo covers that
 * applied part, worded "Only part of the change was applied", and the error
 * shows as well.
 */
export function useApplyAlternative(describe?: DescribeAlsoChanged) {
  const qc = useQueryClient()
  const { t } = useTranslation()
  const offerRevert = useRevertUndo()
  return useMutation({
    mutationKey: APPLY_KEY,
    mutationFn: async ({
      plateId,
      alt,
    }: {
      plateId: number
      alt: Pick<Alternative, "ops">
    }) => {
      const tokens: Undo[] = []
      const also: AlsoChanged[] = []
      const issues: EditIssues[] = []
      let failure: unknown
      try {
        for (const call of alternativeCalls(plateId, alt)) {
          const res = await call()
          tokens.push(res.undo)
          also.push(...(res.also_changed ?? []))
          issues.push(res.issues)
        }
      } catch (err) {
        // Calls before the failing one are committed: keep their tokens so
        // the applied part can still be undone.
        if (!tokens.some((u) => !emptyUndo(u))) throw err
        failure = err
      }
      return { undo: mergeUndo(tokens), also_changed: also, issues, failure }
    },
    onSuccess: async (res) => {
      // A remove may close what the add before it opened: the notice names
      // only what stands after the whole change.
      const refreshed = invalidatePlanViews(qc)
      const issues = await actionIssues(qc, res.issues, refreshed)
      if (res.failure !== undefined) {
        offerRevert(
          res.undo,
          t("plan.meal.undo.partial"),
          describe?.(res.also_changed),
          issues
        )
        toastError(res.failure, t)
      } else {
        offerRevert(
          res.undo,
          t("plan.meal.undo.replaced"),
          describe?.(res.also_changed),
          issues
        )
      }
      return refreshed
    },
    onError: (err) => {
      void invalidatePlanViews(qc)
      toastError(err, t)
    },
  })
}

type Step = () => Promise<{
  undo: Undo
  also_changed?: AlsoChanged[]
  issues: EditIssues
}>

/** The calls that apply an alternative's ops (exported for its test). */
export function alternativeCalls(
  plateId: number,
  alt: Pick<Alternative, "ops">
): Step[] {
  const steps: Step[] = []
  const ops = [...alt.ops]
  const swap = ops.find((o) => o.op === "swap")
  const replace = ops.find((o) => o.op === "replace")
  const add = ops.find((o) => o.op === "add")
  let replacedId: number | undefined
  if (replace) {
    // A cook_at alternative names the cell the new dish cooks on; a session
    // alternative the batch it eats from. Either is exactly one replace.
    replacedId = replace.plate_component_id
    steps.push(() =>
      replaceComponent(plateId, {
        plate_component_id: replace.plate_component_id,
        food_id: replace.food_id,
        cook_at: replace.cook_at,
        ...(replace.session_id ? { session_id: replace.session_id } : {}),
        ...qty(replace),
      })
    )
  } else if (swap) {
    replacedId = swap.plate_component_id
    steps.push(() =>
      replaceComponent(plateId, {
        plate_component_id: swap.plate_component_id,
        food_id: swap.food_id,
        ...qty(swap),
      })
    )
  } else if (add) {
    steps.push(() =>
      addPlateComponent(
        plateId,
        add.amount != null && add.unit
          ? { food_id: add.food_id, amount: add.amount, unit: add.unit }
          : {
              food_id: add.food_id,
              portions: add.portions,
              cook_session_id: add.session_id,
              cook_at: add.cook_at,
            }
      )
    )
  }
  for (const o of ops) {
    if (o.op === "set_quantity") {
      steps.push(() =>
        updatePlateComponent(plateId, o.plate_component_id, qty(o))
      )
    }
    if (o.op !== "remove" || o.plate_component_id === replacedId) continue
    steps.push(() => deletePlateComponent(plateId, o.plate_component_id))
  }
  return steps
}

function qty(o: { portions?: number; amount?: number; unit?: string }) {
  if (o.amount != null && o.unit) return { amount: o.amount, unit: o.unit }
  if (o.portions != null) return { portions: o.portions }
  return {}
}
