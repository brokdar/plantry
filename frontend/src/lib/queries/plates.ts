import { useMutation, useQueryClient } from "@tanstack/react-query"
import { useTranslation } from "react-i18next"

import {
  addPlateComponent,
  createPlate,
  deletePlate,
  deletePlateComponent,
  updatePlate,
  updatePlateComponent,
  type ComponentInput,
  type CreatePlateInput,
  type UpdatePlateComponentInput,
  type UpdatePlateInput,
} from "@/lib/api/plates"
import { restorePlan } from "@/lib/api/plan"
import { mergeEditIssues } from "@/lib/plan/issues"
import { toastError } from "@/lib/toast"

import {
  invalidatePlanViews,
  toastUndoError,
  useEditNotice,
  useRevertUndo,
} from "./plan"
import type { DescribeAlsoChanged } from "./meal"

// ── Plate mutations for the new screens (§3.1) ───────────────────────
// Each invalidates exactly the plan views (planKeys, todayKeys, shoppingKeys)
// and passes the response's `issues` to the edit notice.

/** A new plate. It shows no toast of its own; when it breaks a rule, the
 *  edit notice's Undo takes the plate out again. */
export function useCreatePlate() {
  const qc = useQueryClient()
  const { t } = useTranslation()
  const notice = useEditNotice()
  return useMutation({
    mutationFn: (input: CreatePlateInput) => createPlate(input),
    onSuccess: (plate) => {
      notice(
        plate.issues,
        () =>
          void deletePlate(plate.id)
            .then(() => invalidatePlanViews(qc))
            .catch((err: unknown) => toastUndoError(err, t))
      )
      return invalidatePlanViews(qc)
    },
    onError: (err) => toastError(err, t),
  })
}

/** Add to plan over a draft plate: deletes the draft, then creates the new
 *  plate in its cell. If the create fails, the draft is restored, so the
 *  cell is never left empty by a failed replace. */
export function useReplaceDraftPlate() {
  const qc = useQueryClient()
  const { t } = useTranslation()
  const notice = useEditNotice()
  return useMutation({
    mutationFn: async ({
      draftId,
      input,
    }: {
      draftId: number
      input: CreatePlateInput
    }) => {
      const gone = await deletePlate(draftId)
      try {
        const plate = await createPlate(input)
        return {
          plate,
          removed: gone.removed,
          issues: mergeEditIssues([gone.issues, plate.issues]),
        }
      } catch (err) {
        await restorePlan(gone.removed)
        throw err
      }
    },
    onSuccess: ({ plate, removed, issues }) => {
      // Undo: the new plate out, the draft back.
      notice(
        issues,
        () =>
          void deletePlate(plate.id)
            .then(() => restorePlan(removed))
            .then(() => invalidatePlanViews(qc))
            .catch((err: unknown) => toastUndoError(err, t))
      )
      return invalidatePlanViews(qc)
    },
    onError: (err) => {
      void invalidatePlanViews(qc)
      toastError(err, t)
    },
  })
}

/** Move (date, slot), eaters and note. No Undo toast of its own (the
 *  eaters stepper offers one); a broken rule shows the edit notice. */
export function useUpdatePlate() {
  const qc = useQueryClient()
  const { t } = useTranslation()
  const offerRevert = useRevertUndo()
  return useMutation({
    mutationFn: ({ id, input }: { id: number; input: UpdatePlateInput }) =>
      updatePlate(id, input),
    onSuccess: (res) => {
      offerRevert(res.undo, null, undefined, res.issues)
      return invalidatePlanViews(qc)
    },
    onError: (err) => toastError(err, t),
  })
}

/** Deletes the plate and offers Undo through the revert token; `describe`
 *  turns the response's also_changed into the toast's second line. */
export function useDeletePlate(describe?: DescribeAlsoChanged) {
  const qc = useQueryClient()
  const { t } = useTranslation()
  const offerRevert = useRevertUndo()
  return useMutation({
    mutationFn: (id: number) => deletePlate(id),
    onSuccess: (res) => {
      offerRevert(
        res.undo,
        t("plan.undo.plate_removed"),
        describe?.(res.also_changed),
        res.issues
      )
      return invalidatePlanViews(qc)
    },
    onError: (err) => toastError(err, t),
  })
}

export function useAddComponent() {
  const qc = useQueryClient()
  const { t } = useTranslation()
  const offerRevert = useRevertUndo()
  return useMutation({
    mutationFn: ({
      plateId,
      input,
    }: {
      plateId: number
      input: ComponentInput
    }) => addPlateComponent(plateId, input),
    onSuccess: (res) => {
      offerRevert(
        res.undo,
        t("plan.meal.undo.component_added"),
        undefined,
        res.issues
      )
      return invalidatePlanViews(qc)
    },
    onError: (err) => toastError(err, t),
  })
}

/** Swap (`food_id`) or quantity (`portions` | `amount` + `unit`). */
export function useUpdateComponent() {
  const qc = useQueryClient()
  const { t } = useTranslation()
  const offerRevert = useRevertUndo()
  return useMutation({
    mutationFn: ({
      plateId,
      componentId,
      input,
    }: {
      plateId: number
      componentId: number
      input: UpdatePlateComponentInput
    }) => updatePlateComponent(plateId, componentId, input),
    onSuccess: (res) => {
      offerRevert(
        res.undo,
        t("plan.meal.undo.component_changed"),
        undefined,
        res.issues
      )
      return invalidatePlanViews(qc)
    },
    onError: (err) => toastError(err, t),
  })
}

export function useRemoveComponent() {
  const qc = useQueryClient()
  const { t } = useTranslation()
  const offerRevert = useRevertUndo()
  return useMutation({
    mutationFn: ({
      plateId,
      componentId,
    }: {
      plateId: number
      componentId: number
    }) => deletePlateComponent(plateId, componentId),
    onSuccess: (res) => {
      offerRevert(
        res.undo,
        t("plan.meal.undo.component_removed"),
        undefined,
        res.issues
      )
      return invalidatePlanViews(qc)
    },
    onError: (err) => toastError(err, t),
  })
}
