import { useRef } from "react"
import { useMutation, useQueryClient } from "@tanstack/react-query"
import { useTranslation } from "react-i18next"
import { toast } from "sonner"

import {
  deleteFoodImage,
  fetchFirstImage,
  getStoredImage,
  uploadFoodImage,
} from "@/lib/api/images"

import type { LeafFood } from "@/lib/api/foods"
import { imageURL } from "@/lib/image-url"
import { toastError } from "@/lib/toast"

import { foodKeys } from "./keys"
import { useUndoToast } from "./plan"

function invalidateFor(qc: ReturnType<typeof useQueryClient>, id: number) {
  void qc.invalidateQueries({ queryKey: foodKeys.detail(id) })
  void qc.invalidateQueries({ queryKey: foodKeys.lists() })
}

export function useUploadImage() {
  const qc = useQueryClient()
  const { t } = useTranslation()
  return useMutation({
    mutationFn: ({ id, file }: { id: number; file: Blob }) =>
      uploadFoodImage(id, file),
    onSuccess: (_, { id }) => invalidateFor(qc, id),
    onError: (err) => toastError(err, t),
  })
}

export function useDeleteImage() {
  const qc = useQueryClient()
  const { t } = useTranslation()
  return useMutation({
    mutationFn: ({ id }: { id: number }) => deleteFoodImage(id),
    onSuccess: (_, { id }) => invalidateFor(qc, id),
    onError: (err) => toastError(err, t),
  })
}

/** Replaces the photo of an ingredient, with Undo. */
export function useReplacePhoto(onUndone: (food: LeafFood) => void) {
  const qc = useQueryClient()
  const { t } = useTranslation()
  const offer = useUndoToast()
  const offered = useRef<string | number | undefined>(undefined)
  const restore = useMutation({
    mutationFn: async ({
      food,
      before,
    }: {
      food: LeafFood
      before: Blob | null
    }) => {
      if (before) await uploadFoodImage(food.id, before)
      else await deleteFoodImage(food.id)
    },
    onSuccess: (_, { food }) => {
      invalidateFor(qc, food.id)
      onUndone(food)
    },
    onError: (err) => toastError(err, t),
  })
  return useMutation({
    mutationFn: async ({ food, photo }: { food: LeafFood; photo: Blob }) => {
      const url = imageURL(food.image_path, food.updated_at)
      const before = url ? await getStoredImage(url) : null
      await uploadFoodImage(food.id, photo)
      return before
    },
    onSuccess: (before, { food }) => {
      invalidateFor(qc, food.id)
      // One toast at a time. Not by a shared id: a toast that is fading out
      // would take the new one with it.
      if (offered.current !== undefined) toast.dismiss(offered.current)
      offered.current = offer(
        t("photo.round.replaced", { name: food.name }),
        () => restore.mutate({ food, before })
      )
    },
    onError: (err) => toastError(err, t),
  })
}

export function useFetchImage() {
  return useMutation({
    mutationFn: ({ urls }: { urls: (string | null | undefined)[] }) =>
      fetchFirstImage(urls),
  })
}
