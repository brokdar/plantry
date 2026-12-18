import { useMemo } from "react"
import { useTranslation } from "react-i18next"

import type { ShoppingList, ShoppingSection } from "@/lib/api/shopping"
import { useLocalStorageState } from "@/lib/hooks/useLocalStorageState"
import { colourBatches } from "@/lib/plan/batch-colours"
import { UNDO_MS, usePlan } from "@/lib/queries/plan"
import { slotLabel } from "@/lib/slot-label"
import { toast } from "@/lib/toast"

import type { ShopBatch, UsedInContext } from "./ShoppingRow"

// The list logic /shop and the plan's shopping overlay (D3) share.

/** Splits the sections into what to buy and the basics at home, keeping walk
 *  order and dropping sections left empty. */
export function splitAtHome(
  sections: readonly ShoppingSection[],
  basics: readonly number[] = []
): { buy: ShoppingSection[]; home: ShoppingSection[] } {
  const atHome = new Set(basics)
  const part = (wantHome: boolean) =>
    sections
      .map((s) => ({
        ...s,
        items: s.items.filter((i) => atHome.has(i.food_id) === wantHome),
      }))
      .filter((s) => s.items.length > 0)
  return { buy: part(false), home: part(true) }
}

export function countItems(sections: readonly ShoppingSection[]): number {
  return sections.reduce((n, s) => n + s.items.length, 0)
}

/**
 * The ticked food ids of this list's range, kept in localStorage under
 * `plantry:purchased:range:{from}:{to}`. Ids no longer on the list are
 * ignored and dropped on the next write.
 */
export function useTicked(
  list: ShoppingList
): [ReadonlySet<number>, (foodId: number) => void, () => void] {
  const { t } = useTranslation()
  const key = `plantry:purchased:range:${list.range.from}:${list.range.to}`
  const [raw, setRaw] = useLocalStorageState<string>(key, "[]")

  const ticked = useMemo(() => {
    const onList = new Set(
      list.sections.flatMap((s) => s.items.map((i) => i.food_id))
    )
    return new Set(parseIds(raw).filter((id) => onList.has(id)))
  }, [raw, list])

  function write(ids: Iterable<number>) {
    setRaw(JSON.stringify([...ids]))
  }

  // Ticks off the list stay saved: an item that leaves the plan comes back
  // ticked when it is planned again.
  function toggle(foodId: number) {
    const next = new Set(parseIds(raw))
    if (next.has(foodId)) next.delete(foodId)
    else next.add(foodId)
    write(next)
  }

  function clear() {
    const before = parseIds(raw)
    write([])
    toast(t("shop.cleared"), {
      duration: UNDO_MS,
      action: { label: t("common.undo"), onClick: () => write(before) },
    })
  }

  return [ticked, toggle, clear]
}

function parseIds(raw: string): number[] {
  try {
    const value: unknown = JSON.parse(raw)
    return Array.isArray(value)
      ? value.filter((v): v is number => typeof v === "number")
      : []
  } catch {
    return []
  }
}

/** Batch colours and slot names of the window the range starts in. Until
 *  the plan loads, and for batches outside that window, rows show no badge. */
export function useUsedIn(windowStart: string): UsedInContext {
  const { t } = useTranslation()
  const plan = usePlan(windowStart).data
  return useMemo(() => {
    const batches = new Map<number, ShopBatch>()
    const slots = new Map<number, string>()
    if (plan) {
      for (const { session, colour } of colourBatches(
        plan.sessions,
        plan.slots
      )) {
        batches.set(session.id, { colour, portions: session.portions })
      }
      for (const slot of plan.slots) {
        slots.set(slot.id, slotLabel(t, slot.name_key))
      }
    }
    return { batches, slotName: (id) => slots.get(id) ?? null }
  }, [plan, t])
}
