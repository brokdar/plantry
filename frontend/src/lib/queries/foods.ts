import {
  keepPreviousData,
  useQuery,
  useMutation,
  useQueryClient,
  type QueryClient,
} from "@tanstack/react-query"
import { useTranslation } from "react-i18next"
import {
  createFood,
  createVariant,
  deleteFood,
  deletePortion,
  getFood,
  getFoodAttributes,
  getFoodNutrition,
  fixLeafNutrition,
  getNeedsCheck,
  getScaled,
  listFoodMacros,
  listFoods,
  listLabelChecks,
  listPortions,
  listVariants,
  refetchFood,
  revertFoodChange,
  markTrialSeen,
  notForMe,
  type NotForMeReason,
  setAllergens,
  setDietClass,
  setFoodAttributes,
  setNoCook,
  setFoodFavorite,
  archiveFood,
  restoreFood,
  setShopSection,
  syncPortions,
  updateFood,
  upsertPortion,
  type DietClass,
  type AttributePatch,
  type FoodEventUndo,
  type FoodInput,
  type LeafFoodInput,
  type FoodListParams,
} from "@/lib/api/foods"
import type { ShopSection } from "@/lib/api/shopping"
import { ApiError } from "@/lib/api/client"
import { queryClient } from "@/lib/query-client"
import { toast, toastError } from "@/lib/toast"
import {
  foodKeys,
  planKeys,
  setupKeys,
  shoppingKeys,
  substituteKeys,
} from "./keys"
import { invalidatePlanViews, useUndoToast } from "./plan"

export function useFoods(
  params?: FoodListParams,
  options?: { staleTime?: number }
) {
  return useQuery({
    queryKey: foodKeys.list(params ?? {}),
    queryFn: () => listFoods(params),
    staleTime: options?.staleTime,
  })
}

export function useNeedsCheck() {
  return useQuery({
    queryKey: foodKeys.needsCheck(),
    queryFn: getNeedsCheck,
  })
}

/** Writes nutrition onto an existing leaf (legacy fix): every recipe using
 *  it, and the Needs-your-check list, change with it. */
export function useFixLeafNutrition() {
  const { t } = useTranslation()
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, data }: { id: number; data: LeafFoodInput }) =>
      fixLeafNutrition(id, data),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: foodKeys.all })
    },
    onError: (err) => toastError(err, t),
  })
}

/** The ingredients whose label tells what Plantry can't: of the recipes that
 *  are not archived, or of one `recipe`. */
export function useLabelChecks(recipe?: number) {
  return useQuery({
    queryKey: [...foodKeys.labelChecks(), recipe ?? "all"],
    queryFn: () => listLabelChecks(recipe),
  })
}

export function useFood(id: number) {
  return useQuery({
    queryKey: foodKeys.detail(id),
    queryFn: () => getFood(id),
    enabled: id > 0,
  })
}

export function useFoodNutrition(id: number) {
  return useQuery({
    queryKey: foodKeys.nutrition(id),
    queryFn: () => getFoodNutrition(id),
    enabled: id > 0,
  })
}

/** Batch per-portion (composed) or per-100g (leaf) macros for the given food
 *  ids. Pass an empty list to disable. The query key sorts ids so callers
 *  passing the same set in different order share cache. */
export function useFoodMacros(ids: readonly number[]) {
  return useQuery({
    queryKey: foodKeys.macrosBatch(ids),
    queryFn: () => listFoodMacros(ids),
    enabled: ids.length > 0,
  })
}

export function useCreateFood() {
  const { t } = useTranslation()
  return useMutation({
    mutationFn: (input: FoodInput) => createFood(input),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: foodKeys.lists() })
      // The recipe count drives the Generate gate and the guided state.
      void queryClient.invalidateQueries({ queryKey: setupKeys.status() })
    },
    onError: (err) => toastError(err, t),
  })
}

export interface EnsuredLeaf {
  id: number
  name: string
}

/** Creates the leaf, or — when a leaf with that name already exists (409) —
 *  returns the existing one instead. */
async function createLeafOrReuse(input: LeafFoodInput): Promise<EnsuredLeaf> {
  try {
    const food = await createFood(input)
    return { id: food.id, name: food.name }
  } catch (err) {
    if (err instanceof ApiError && err.status === 409 && err.existingId) {
      return { id: err.existingId, name: input.name }
    }
    throw err
  }
}

/** Like useCreateFood for a leaf, but a duplicate name resolves to the
 *  existing leaf instead of failing (and toasting). */
export function useEnsureLeaf() {
  const { t } = useTranslation()
  return useMutation({
    mutationFn: createLeafOrReuse,
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: foodKeys.lists() })
    },
    onError: (err) => toastError(err, t),
  })
}

/** Saves a food. Its name and its ingredients say what it and every recipe
 *  above it contain. The plan is checked for that (H5) and the substitutes are
 *  filtered by it, so all of them refetch. */
export function useUpdateFood() {
  const { t } = useTranslation()
  return useMutation({
    mutationFn: ({ id, data }: { id: number; data: FoodInput }) =>
      updateFood(id, data),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: foodKeys.all })
      void queryClient.invalidateQueries({ queryKey: substituteKeys.all })
      void invalidatePlanViews(queryClient)
    },
    onError: (err) => toastError(err, t),
  })
}

export function useDeleteFood() {
  const { t } = useTranslation()
  return useMutation({
    mutationFn: (id: number) => deleteFood(id),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: foodKeys.lists() })
      void queryClient.invalidateQueries({ queryKey: setupKeys.status() })
    },
    onError: (err) => toastError(err, t),
  })
}

export function useVariants(id: number) {
  return useQuery({
    queryKey: foodKeys.variants(id),
    queryFn: () => listVariants(id),
    enabled: id > 0,
  })
}

/** A recipe's ingredients scaled to `portions`. Keeps showing the previous
 *  list while a new portion count loads, so a stepper doesn't flash. */
export function useScaled(foodId: number, portions: number) {
  return useQuery({
    queryKey: foodKeys.scaled(foodId, portions),
    queryFn: () => getScaled(foodId, portions),
    enabled: foodId > 0 && portions > 0,
    placeholderData: keepPreviousData,
  })
}

/** Moves a leaf to a store section; `null` reverts to the classifier. */
export function useSetShopSection() {
  const { t } = useTranslation()
  return useMutation({
    mutationFn: ({
      id,
      section,
    }: {
      id: number
      section: ShopSection | null
    }) => setShopSection(id, section),
    onSuccess: (_data, { id }) => {
      void queryClient.invalidateQueries({ queryKey: shoppingKeys.all })
      void queryClient.invalidateQueries({ queryKey: foodKeys.lists() })
      void queryClient.invalidateQueries({ queryKey: foodKeys.detail(id) })
    },
    onError: (err) => toastError(err, t),
  })
}

/** Overrides a food's diet class; `null` drops the override (D28). Every
 *  recipe above the food derives its class from it, and the plan's diet
 *  issues (H5) read it, so all foods and the plan refetch. */
export function useSetDietClass() {
  const { t } = useTranslation()
  return useMutation({
    mutationFn: ({
      id,
      dietClass,
    }: {
      id: number
      dietClass: DietClass | null
    }) => setDietClass(id, dietClass),
    onSuccess: () =>
      Promise.all([
        queryClient.invalidateQueries({ queryKey: foodKeys.all }),
        queryClient.invalidateQueries({ queryKey: planKeys.all }),
      ]),
    onError: (err) => toastError(err, t),
  })
}

/** Overrides a food's "needs no cooking" flag (`null` drops the override) and
 *  sets its serving size.
 *  The planner reads it, so foods and the plan refetch. */
export function useSetNoCook() {
  const { t } = useTranslation()
  return useMutation({
    mutationFn: ({
      id,
      value,
      servingG,
    }: {
      id: number
      value: boolean | null
      servingG?: number | null
    }) => setNoCook(id, value, servingG),
    onSuccess: () =>
      Promise.all([
        queryClient.invalidateQueries({ queryKey: foodKeys.all }),
        queryClient.invalidateQueries({ queryKey: planKeys.all }),
      ]),
    onError: (err) => toastError(err, t),
  })
}

/** Recipes show what their ingredients hold, the plan is checked for it (H5)
 *  and the substitutes are filtered by it, so all of them refetch. */
const invalidateAllergens = (qc: QueryClient) =>
  Promise.all([
    qc.invalidateQueries({ queryKey: foodKeys.all }),
    qc.invalidateQueries({ queryKey: substituteKeys.all }),
    invalidatePlanViews(qc),
  ])

/** The next try takes the last failure off the screen. */
const ALLERGENS_FAILED_ID = "allergens-failed"

/** Stores the user's word on what an ingredient contains. The ingredient itself
 *  is saved by then, which the error says. */
export function useSetAllergens() {
  const { t } = useTranslation()
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({
      id,
      words,
    }: {
      id: number
      name: string
      words: Record<string, boolean | null>
    }) => setAllergens(id, words),
    onMutate: () => {
      toast.dismiss(ALLERGENS_FAILED_ID)
    },
    onSuccess: () => invalidateAllergens(qc),
    onError: (err, { name }) => {
      toast.error(t("allergens.save_failed", { name }), {
        description:
          err instanceof ApiError ? t(err.messageKey, err.params) : undefined,
        id: ALLERGENS_FAILED_ID,
        duration: 10_000,
      })
    },
  })
}

/** Stores one answer read from a label; `null` takes it back. Answers run one
 *  after another, so a quick change of mind is what stays. */
export function useAnswerLabel() {
  const { t } = useTranslation()
  const qc = useQueryClient()
  return useMutation({
    scope: { id: "label-answers" },
    mutationFn: ({
      id,
      allergen,
      contains,
    }: {
      id: number
      name: string
      allergen: string
      contains: boolean | null
    }) => setAllergens(id, { [allergen]: contains }),
    // Not awaited: the next answer waits for this one.
    onSuccess: () => void invalidateAllergens(qc),
    onError: (err, { name }) => {
      toast.error(t("allergens.label.save_failed", { name }), {
        description:
          err instanceof ApiError ? t(err.messageKey, err.params) : undefined,
      })
    },
  })
}

export function useSetFoodFavorite() {
  const { t } = useTranslation()
  return useMutation({
    mutationFn: ({ id, favorite }: { id: number; favorite: boolean }) =>
      setFoodFavorite(id, favorite),
    onSuccess: (_data, { id }) => {
      void queryClient.invalidateQueries({ queryKey: foodKeys.lists() })
      void queryClient.invalidateQueries({ queryKey: foodKeys.detail(id) })
    },
    onError: (err) => toastError(err, t),
  })
}

/** Hide a recipe from planning, or restore it (LIB-4). The plan candidates
 *  change, so the plan views refetch too. */
export function useSetFoodArchived() {
  const { t } = useTranslation()
  return useMutation({
    mutationFn: ({ id, archived }: { id: number; archived: boolean }) =>
      archived ? archiveFood(id) : restoreFood(id),
    onSuccess: (_data, { id }) =>
      Promise.all([
        queryClient.invalidateQueries({ queryKey: foodKeys.lists() }),
        queryClient.invalidateQueries({ queryKey: foodKeys.detail(id) }),
        queryClient.invalidateQueries({ queryKey: planKeys.all }),
      ]),
    onError: (err) => toastError(err, t),
  })
}

/** "Not for me" on a library recipe: hides it and offers Undo. */
export function useNotForMe() {
  const { t } = useTranslation()
  const offerUndo = useUndoToast()
  const revert = useMutation({
    mutationFn: (undo: FoodEventUndo) => revertFoodChange(undo),
    onSuccess: () =>
      Promise.all([
        queryClient.invalidateQueries({ queryKey: foodKeys.all }),
        queryClient.invalidateQueries({ queryKey: planKeys.all }),
      ]),
    onError: (err) => toastError(err, t),
  })
  return useMutation({
    mutationFn: ({ id, reason }: { id: number; reason: NotForMeReason }) =>
      notForMe(id, reason),
    onSuccess: async (res) => {
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: foodKeys.all }),
        queryClient.invalidateQueries({ queryKey: planKeys.all }),
      ])
      offerUndo(t("recipe_detail.not_for_me.done"), () =>
        revert.mutate(res.undo)
      )
    },
    onError: (err) => toastError(err, t),
  })
}

export function useCreateVariant() {
  const { t } = useTranslation()
  return useMutation({
    mutationFn: (id: number) => createVariant(id),
    onSuccess: (_data, id) => {
      void queryClient.invalidateQueries({ queryKey: foodKeys.variants(id) })
      void queryClient.invalidateQueries({ queryKey: foodKeys.detail(id) })
      void queryClient.invalidateQueries({ queryKey: foodKeys.lists() })
      void queryClient.invalidateQueries({ queryKey: setupKeys.status() })
    },
    onError: (err) => toastError(err, t),
  })
}

export function useSyncPortions() {
  const { t } = useTranslation()
  return useMutation({
    mutationFn: (id: number) => syncPortions(id),
    onSuccess: (_data, id) => {
      void queryClient.invalidateQueries({ queryKey: foodKeys.portions(id) })
      void queryClient.invalidateQueries({ queryKey: foodKeys.detail(id) })
    },
    onError: (err) => toastError(err, t),
  })
}

export function useRefetchFood() {
  const { t } = useTranslation()
  return useMutation({
    mutationFn: ({ id, lang }: { id: number; lang?: string }) =>
      refetchFood(id, lang),
    onSuccess: (_data, variables) => {
      void queryClient.invalidateQueries({ queryKey: foodKeys.lists() })
      void queryClient.invalidateQueries({
        queryKey: foodKeys.detail(variables.id),
      })
    },
    onError: (err) => toastError(err, t),
  })
}

export function usePortions(foodId: number) {
  return useQuery({
    queryKey: foodKeys.portions(foodId),
    queryFn: () => listPortions(foodId),
    enabled: foodId > 0,
  })
}

export function useUpsertPortion() {
  const { t } = useTranslation()
  return useMutation({
    mutationFn: ({
      foodId,
      data,
    }: {
      foodId: number
      data: { unit: string; grams: number }
    }) => upsertPortion(foodId, data),
    onSuccess: (_, { foodId }) => {
      void queryClient.invalidateQueries({
        queryKey: foodKeys.portions(foodId),
      })
    },
    onError: (err) => toastError(err, t),
  })
}

export function useDeletePortion() {
  const { t } = useTranslation()
  return useMutation({
    mutationFn: ({ foodId, unit }: { foodId: number; unit: string }) =>
      deletePortion(foodId, unit),
    onSuccess: (_, { foodId }) => {
      void queryClient.invalidateQueries({
        queryKey: foodKeys.portions(foodId),
      })
    },
    onError: (err) => toastError(err, t),
  })
}

/** A food's recipe attributes (derived, the assistant's and the user's). */
export function useFoodAttributes(id: number) {
  return useQuery({
    queryKey: foodKeys.attributes(id),
    queryFn: () => getFoodAttributes(id),
  })
}

/** Sets or resets attributes as the user's; a change offers Undo through the
 *  food change log. */
export function useSetFoodAttributes(id: number) {
  const { t } = useTranslation()
  const offerUndo = useUndoToast()
  const qc = useQueryClient()
  const invalidate = () =>
    qc.invalidateQueries({ queryKey: foodKeys.attributes(id) })
  const revert = useMutation({
    mutationFn: (undo: FoodEventUndo) => revertFoodChange(undo),
    onSuccess: invalidate,
    onError: (err) => toastError(err, t),
  })
  return useMutation({
    mutationFn: (patch: AttributePatch) => setFoodAttributes(id, patch),
    onSuccess: (res) => {
      qc.setQueryData(foodKeys.attributes(id), res)
      const undo = res.undo
      if (undo) {
        offerUndo(t("attributes.changed"), () => revert.mutate(undo))
      }
    },
    onError: (err) => toastError(err, t),
  })
}

/** Opening a recipe on trial clears its To try badge (NEW-3). */
export function useMarkTrialSeen() {
  return useMutation({
    mutationFn: (id: number) => markTrialSeen(id),
    onSuccess: () =>
      queryClient.invalidateQueries({ queryKey: foodKeys.lists() }),
  })
}
