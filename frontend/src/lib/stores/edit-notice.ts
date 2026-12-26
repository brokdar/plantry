// The issues of the open edit notice, for the board to emphasise. UI state
// only: the issues themselves come with each edit's response.

import { useSyncExternalStore } from "react"

import type { Issue } from "@/lib/api/plan"

export interface EditHighlight {
  issues: Issue[]
  /** Grows with every notice: a new one scrolls its meal into view. */
  seq: number
}

let state: EditHighlight | null = null
let seq = 0
const listeners = new Set<() => void>()

function set(next: EditHighlight | null) {
  state = next
  for (const l of listeners) l()
}

export const editHighlight = {
  /** Emphasises the issues' meals; returns the handle to end it with. */
  show(issues: Issue[]): number {
    set({ issues, seq: ++seq })
    return seq
  },
  /** Ends the emphasis; with `only`, just when that notice is still the
   *  open one (a closing notice must not end its successor's). */
  clear(only?: number) {
    if (state === null || (only !== undefined && state.seq !== only)) return
    set(null)
  },
  subscribe(l: () => void) {
    listeners.add(l)
    return () => listeners.delete(l)
  },
  get: () => state,
}

export function useEditHighlight(): EditHighlight | null {
  return useSyncExternalStore(editHighlight.subscribe, editHighlight.get)
}
