import {
  useMutation,
  useQuery,
  useQueryClient,
  type QueryClient,
} from "@tanstack/react-query"
import { useTranslation } from "react-i18next"

import {
  clearSetting,
  getSystemInfo,
  listSettings,
  setSetting,
  type SettingItem,
  type SettingsList,
} from "../api/settings"

import { PRICE_OVERRIDES_KEY } from "@/lib/api/prices"
import { toastError } from "@/lib/toast"

import { insightKeys, runKeys, settingsKeys } from "./keys"
import { invalidatePlanViews } from "./plan"

const SET_SETTING_KEY = ["settings", "set"] as const

/** Saves run one after another: sent side by side, an older value could reach
 *  the server last. */
const SETTINGS_SCOPE = { id: "settings" }

/** The settings list indexed by key. */
export function useSettingItems() {
  return useQuery({
    queryKey: settingsKeys.list(),
    queryFn: listSettings,
    staleTime: 30_000,
    select: indexSettings,
  })
}

function indexSettings(data: SettingsList): Record<string, SettingItem> {
  return Object.fromEntries(data.items.map((it) => [it.key, it]))
}

export function useSystemInfo() {
  return useQuery({
    queryKey: settingsKeys.system(),
    queryFn: getSystemInfo,
    staleTime: 60_000,
  })
}

export function useSetSetting() {
  const qc = useQueryClient()
  const { t } = useTranslation()
  // While a later save is on its way the list would still hold the value
  // before it: a stepper pressed quickly would jump back and count from there.
  // The last save refetches for all.
  const refetchList = () => {
    if (qc.isMutating({ mutationKey: SET_SETTING_KEY }) <= 1) {
      void qc.invalidateQueries({ queryKey: settingsKeys.all })
    }
  }
  return useMutation({
    mutationKey: SET_SETTING_KEY,
    scope: SETTINGS_SCOPE,
    mutationFn: ({ key, value }: { key: string; value: string }) =>
      setSetting(key, value),
    // Show the new value at once; the invalidation below confirms it. The
    // cache write happens before the first await, so a controlled input
    // re-renders with the new value in the same event (no flicker back).
    onMutate: async ({ key, value }) => {
      const cancelled = qc.cancelQueries({ queryKey: settingsKeys.list() })
      qc.setQueryData<SettingsList>(settingsKeys.list(), (prev) =>
        prev
          ? {
              ...prev,
              items: prev.items.map((it) =>
                it.key === key && !it.is_secret
                  ? { ...it, value, source: "db" }
                  : it
              ),
            }
          : prev
      )
      await cancelled
    },
    onSuccess: (_, { key }) => {
      refetchList()
      return invalidateReaders(qc, key)
    },
    onError: (err) => {
      toastError(err, t)
      refetchList()
    },
  })
}

export function useClearSetting() {
  const qc = useQueryClient()
  const { t } = useTranslation()
  return useMutation({
    scope: SETTINGS_SCOPE,
    mutationFn: (key: string) => clearSetting(key),
    onSuccess: (_, key) => {
      void qc.invalidateQueries({ queryKey: settingsKeys.all })
      return invalidateReaders(qc, key)
    },
    onError: (err) => toastError(err, t),
  })
}

/** Drops what the server derives from a setting: the plan's issues and hints
 *  from every `plan.*` key, the runs' costs from the prices. */
function invalidateReaders(qc: QueryClient, key: string) {
  if (key.startsWith("plan.")) return invalidatePlanViews(qc)
  if (key !== PRICE_OVERRIDES_KEY) return
  void qc.invalidateQueries({ queryKey: runKeys.all })
  void qc.invalidateQueries({ queryKey: insightKeys.all })
}
