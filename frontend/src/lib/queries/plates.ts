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
import { toastError } from "@/lib/toast"

import {
  actionIssues,
  invalidatePlanViews,
  toastUndoError,
  useEditNotice,
  useRevertUndo,
} from "./plan"
import type { DescribeAlsoChanged } from "./meal"

// ── Plate mutations for the new screens (§3.1) ───────────────────────
// Each invalidates exactly the plan views (planKeys, todayKeys, shoppingKeys)
// and passes the response's `issues` to the edit notice.

/** A caller that offers the edit's Undo itself passes the response's
 *  `issues` to that toast (`useUndoToast().offer(…, { issues })`). The hook
 *  then raises no notice: not a second one for the edit, and none for the
 *  caller's Undo when it runs through the same hook (an Undo never does). */
interface OwnUndo {
  ownUndo?: boolean
}

/** A new plate. It shows no toast of its own; when it breaks a rule, the
 *  edit notice's Undo takes the plate out again. */
export function useCreatePlate({ ownUndo = false }: OwnUndo = {}) {
  const qc = useQueryClient()
  const { t } = useTranslation()
  const notice = useEditNotice()
  return useMutation({
    mutationFn: (input: CreatePlateInput) => createPlate(input),
    onSuccess: (plate) => {
      if (!ownUndo) {
        notice(
          plate.issues,
          () =>
            void deletePlate(plate.id)
              .then(() => invalidatePlanViews(qc))
              .catch((err: unknown) => toastUndoError(err, t))
        )
      }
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
          calls: [gone.issues, plate.issues],
        }
      } catch (err) {
        await restorePlan(gone.removed)
        throw err
      }
    },
    onSuccess: async ({ plate, removed, calls }) => {
      const refreshed = invalidatePlanViews(qc)
      // Undo: the new plate out, the draft back.
      notice(
        await actionIssues(qc, calls, refreshed),
        () =>
          void deletePlate(plate.id)
            .then(() => restorePlan(removed))
            .then(() => invalidatePlanViews(qc))
            .catch((err: unknown) => toastUndoError(err, t))
      )
      return refreshed
    },
    onError: (err) => {
      void invalidatePlanViews(qc)
      toastError(err, t)
    },
  })
}

/** Move (date, slot), eaters and note. No Undo toast of its own; a broken
 *  rule shows the edit notice, unless the caller has its own Undo (the
 *  eaters stepper). */
export function useUpdatePlate({ ownUndo = false }: OwnUndo = {}) {
  const qc = useQueryClient()
  const { t } = useTranslation()
  const offerRevert = useRevertUndo()
  return useMutation({
    mutationFn: ({ id, input }: { id: number; input: UpdatePlateInput }) =>
      updatePlate(id, input),
    onSuccess: (res) => {
      if (!ownUndo) offerRevert(res.undo, null, undefined, res.issues)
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
