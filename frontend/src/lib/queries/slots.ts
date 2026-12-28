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
  type TimeSlotInput,
  type TimeSlotListResponse,
} from "@/lib/api/slots"
import { ApiError } from "@/lib/api/client"
import { queryClient } from "@/lib/query-client"
import { toastError } from "@/lib/toast"

import { slotKeys } from "./keys"
import { invalidatePlanViews } from "./plan"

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

const TAKES_LEFTOVERS_KEY = ["slots", "takes-leftovers"] as const

/**
 * Sets whether a meal takes leftovers. The PUT replaces the slot, so it sends
 * the slot as the server has it now, with this one field changed. The cache
 * changes at once; saves run one after another, and the last one refetches.
 */
export function useSetTakesLeftovers() {
  const qc = useQueryClient()
  const { t } = useTranslation()
  const m = useMutation({
    mutationKey: TAKES_LEFTOVERS_KEY,
    scope: { id: "takes-leftovers" },
    mutationFn: async ({ id, takes }: { id: number; takes: boolean }) => {
      const slot = (await listTimeSlots()).items.find((s) => s.id === id)
      if (!slot) throw new ApiError(404, "error.not_found")
      return updateTimeSlot(id, {
        name_key: slot.name_key,
        icon: slot.icon,
        sort_order: slot.sort_order,
        active: slot.active,
        kind: slot.kind,
        takes_batch: takes,
      })
    },
    onSettled: () => {
      if (qc.isMutating({ mutationKey: TAKES_LEFTOVERS_KEY }) <= 1) {
        return refreshSlots(qc)
      }
    },
    onError: (err) => toastError(err, t),
  })
  return (id: number, takes: boolean, onSuccess: () => void) => {
    void qc.cancelQueries({ queryKey: slotKeys.lists() })
    qc.setQueriesData<TimeSlotListResponse>(
      { queryKey: slotKeys.lists() },
      (prev) =>
        prev && {
          items: prev.items.map((s) =>
            s.id === id ? { ...s, takes_batch: takes } : s
          ),
        }
    )
    m.mutate({ id, takes }, { onSuccess })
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
