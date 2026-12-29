import {
  keepPreviousData,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query"
import { useTranslation } from "react-i18next"

import {
  getProfile,
  getRestrictionAllergens,
  profileToInput,
  updateProfile,
  type Profile,
  type ProfileInput,
} from "@/lib/api/profile"
import { toastError } from "@/lib/toast"

import { foodKeys, profileKeys, restrictionAllergensKey } from "./keys"
import { invalidatePlanViews } from "./plan"

export function useProfile() {
  return useQuery({
    queryKey: profileKeys.detail,
    queryFn: getProfile,
  })
}

/** What the plan check reads each unsaved chip as. While a new chip's answer
 *  is on its way the map still holds the other chips, not the new one. */
export function useRestrictionAllergens(chips: string[]) {
  return useQuery({
    queryKey: restrictionAllergensKey(chips),
    queryFn: () => getRestrictionAllergens(chips),
    enabled: chips.length > 0,
    staleTime: Infinity,
    placeholderData: keepPreviousData,
  })
}

const PATCH_PROFILE_KEY = ["profile", "patch"] as const

/**
 * Saves some profile fields. `PUT /api/profile` is a full replace, so the
 * patch is merged into the cached profile. The cache is updated at once (the
 * control shows the new value while the request runs), and patches run one
 * after another so a later one never carries a stale copy of an earlier one.
 * A failure toasts and refetches the stored profile.
 */
export function usePatchProfile() {
  const qc = useQueryClient()
  const { t } = useTranslation()
  return useMutation({
    mutationKey: PATCH_PROFILE_KEY,
    scope: { id: "profile" },
    mutationFn: (patch: ProfileInput) => {
      const current = qc.getQueryData<Profile>(profileKeys.detail)
      if (!current) return updateProfile(patch)
      return updateProfile({ ...profileToInput(current), ...patch })
    },
    // The cache write happens before the first await, so a controlled input
    // re-renders with the new value in the same event.
    onMutate: async (patch) => {
      const cancelled = qc.cancelQueries({ queryKey: profileKeys.detail })
      qc.setQueryData<Profile>(profileKeys.detail, (prev) =>
        prev ? ({ ...prev, ...patch } as Profile) : prev
      )
      await cancelled
    },
    onSuccess: (data, patch) => {
      // A queued patch is already applied to the cache; writing this
      // response would flash its old value until the patch lands.
      if (qc.isMutating({ mutationKey: PATCH_PROFILE_KEY }) <= 1) {
        qc.setQueryData(profileKeys.detail, data)
      }
      // Foods are shown by their name in the user's language.
      if (patch.locale) {
        void qc.invalidateQueries({
          predicate: (q) => q.queryKey[0] !== profileKeys.detail[0],
        })
        return
      }
      if (patch.dietary_restrictions) {
        void qc.invalidateQueries({ queryKey: foodKeys.labelChecks() })
      }
      // The plan check reads nearly every field: diet, allergies, household,
      // goal, targets and body data.
      return invalidatePlanViews(qc)
    },
    onError: (err) => {
      toastError(err, t)
      void qc.invalidateQueries({ queryKey: profileKeys.detail })
    },
  })
}
