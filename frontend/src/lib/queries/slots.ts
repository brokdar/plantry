import {
  useMutation,
  useQuery,
  useQueryClient,
  type QueryClient,
} from "@tanstack/react-query"
import { useTranslation } from "react-i18next"

import {
  listTimeSlots,
  createTimeSlot,
  updateTimeSlot,
  deleteTimeSlot,
  getSlotBands,
  setSlotBands,
  applySlotBandPreset,
  type SlotBand,
  type SlotBandPreset,
  type TimeSlot,
  type TimeSlotInput,
  type TimeSlotListResponse,
} from "@/lib/api/slots"
import { ApiError } from "@/lib/api/client"
import { queryClient } from "@/lib/query-client"
import { slotLabel } from "@/lib/slot-label"
import { toastError } from "@/lib/toast"

import { slotKeys } from "./keys"
import { invalidatePlanViews, useUndoToast } from "./plan"

export function useTimeSlots(activeOnly = false) {
  return useQuery({
    queryKey: slotKeys.list(activeOnly),
    queryFn: () => listTimeSlots(activeOnly),
  })
}

/** The plan has a row per slot, and its check reads their kind, size and
 *  whether they take leftovers. */
function refreshSlots(qc: QueryClient) {
  void qc.invalidateQueries({ queryKey: slotKeys.all })
  return invalidatePlanViews(qc)
}

export function useCreateTimeSlot() {
  const { t } = useTranslation()
  return useMutation({
    mutationFn: (input: TimeSlotInput) => createTimeSlot(input),
    onSuccess: () => refreshSlots(queryClient),
    onError: (err) => toastError(err, t),
  })
}

export function useUpdateTimeSlot() {
  const { t } = useTranslation()
  return useMutation({
    mutationFn: ({ id, data }: { id: number; data: TimeSlotInput }) =>
      updateTimeSlot(id, data),
    onSuccess: () => refreshSlots(queryClient),
    onError: (err) => toastError(err, t),
  })
}

const PATCH_SLOT_KEY = ["slots", "patch"] as const

export type SlotChange = Partial<
  Pick<TimeSlotInput, "kind" | "takes_batch" | "same_dish_days">
>

/** The fields to change, or what makes them from the slot as it is. */
type SlotPatch = SlotChange | ((slot: TimeSlot) => SlotChange)

const slotChange = (patch: SlotPatch, slot: TimeSlot) =>
  typeof patch === "function" ? patch(slot) : patch

/** The change as the server takes it: only a lunch or dinner that takes
 *  leftovers can have the same dish for several days, so for any other meal
 *  those days go in the same save. */
function changeOf(stored: TimeSlot, change: SlotChange): SlotChange {
  const next = { ...stored, ...change }
  if (next.kind === "meal" && next.takes_batch !== false) return change
  return { ...change, same_dish_days: stored.same_dish_days ? 0 : undefined }
}

/**
 * Changes some fields of a meal. The PUT replaces the slot, so the change is
 * applied to the slot as the server has it now. The cache changes at once;
 * saves run one after another, and the last one refetches. When a change ends
 * the same dish for several days, a toast says so and its Undo takes back what
 * the change wrote, as far as nothing newer is there. `onSaved` runs for each
 * call whose change is stored as asked, also when another call follows.
 */
export function usePatchSlot() {
  const qc = useQueryClient()
  const { t } = useTranslation()
  const offerUndo = useUndoToast()
  const m = useMutation({
    mutationKey: PATCH_SLOT_KEY,
    scope: { id: "slots" },
    mutationFn: async ({ id, patch }: { id: number; patch: SlotPatch }) => {
      const stored = (await listTimeSlots()).items.find((s) => s.id === id)
      if (!stored) throw new ApiError(404, "error.not_found")
      const change = slotChange(patch, stored)
      const saved = await updateTimeSlot(id, {
        name_key: stored.name_key,
        icon: stored.icon,
        sort_order: stored.sort_order,
        active: stored.active,
        kind: stored.kind,
        ...changeOf(stored, change),
      })
      return { stored, saved, change }
    },
    onSettled: () => {
      if (qc.isMutating({ mutationKey: PATCH_SLOT_KEY }) <= 1) {
        return refreshSlots(qc)
      }
    },
    onError: (err) => toastError(err, t),
  })
  return function patch(id: number, change: SlotPatch, onSaved?: () => void) {
    void qc.cancelQueries({ queryKey: slotKeys.lists() })
    qc.setQueriesData<TimeSlotListResponse>(
      { queryKey: slotKeys.lists() },
      (prev) =>
        prev && {
          items: prev.items.map((s) =>
            s.id === id ? { ...s, ...changeOf(s, slotChange(change, s)) } : s
          ),
        }
    )
    m.mutateAsync({ id, patch: change }).then(
      ({ stored, saved, change }) => {
        const fields = Object.keys(change) as (keyof SlotChange)[]
        if (fields.length > 0 && fields.every((f) => saved[f] === change[f]))
          onSaved?.()
        const days = stored.same_dish_days
        if (change.same_dish_days !== undefined || !days) return
        if (saved.same_dish_days) return
        // Takes back what this change wrote, never a newer value.
        const undo = (now: TimeSlot): SlotChange => ({
          ...(now.kind === change.kind && { kind: stored.kind }),
          ...(now.takes_batch === change.takes_batch && {
            takes_batch: stored.takes_batch,
          }),
          ...(!now.same_dish_days && { same_dish_days: days }),
        })
        offerUndo(
          t("settings_page.cooking.same_dish_dropped", {
            meal: slotLabel(t, stored.name_key),
            days: t("settings_page.days", { count: days }),
          }),
          () => patch(id, undo, onSaved)
        )
      },
      () => {} // onError has said it
    )
  }
}

export function useDeleteTimeSlot() {
  const { t } = useTranslation()
  return useMutation({
    mutationFn: (id: number) => deleteTimeSlot(id),
    onSuccess: () => refreshSlots(queryClient),
    onError: (err) => toastError(err, t),
  })
}

export function useSlotBands() {
  return useQuery({ queryKey: slotKeys.bands(), queryFn: getSlotBands })
}

export function useSetSlotBands() {
  const { t } = useTranslation()
  return useMutation({
    mutationFn: (items: SlotBand[]) => setSlotBands(items),
    onSuccess: () => refreshSlots(queryClient),
    onError: (err) => toastError(err, t),
  })
}

export function useApplySlotBandPreset() {
  const { t } = useTranslation()
  return useMutation({
    mutationFn: (name: SlotBandPreset) => applySlotBandPreset(name),
    onSuccess: () => refreshSlots(queryClient),
    onError: (err) => toastError(err, t),
  })
}
