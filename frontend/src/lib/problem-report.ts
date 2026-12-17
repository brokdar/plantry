import { useSyncExternalStore } from "react"

import { recentFailedCalls } from "@/lib/api/failed-calls"
import type {
  ProblemCategory,
  ProblemReportInput,
} from "@/lib/api/problem-reports"
import { currentRoute, entryBundle } from "@/lib/client-events"

// The dialog's open state is a tiny store so any entry point (the rail, the
// palette, the phone settings list, the error pages) can open it without a
// provider: the error pages render outside the app's providers.
let open = false
const listeners = new Set<() => void>()

function set(next: boolean) {
  if (open === next) return
  open = next
  listeners.forEach((l) => l())
}

export function openProblemReport() {
  set(true)
}

export function closeProblemReport() {
  set(false)
}

export function useProblemReportOpen(): boolean {
  return useSyncExternalStore(
    (cb) => {
      listeners.add(cb)
      return () => listeners.delete(cb)
    },
    () => open
  )
}

// On phones the report is opened from the settings list, two taps away from
// the page that was wrong: the report then names the last page before it.
const PHONE_ENTRY = "/settings"
let lastPage: { path: string; route: string } | null = null

const currentPage = () => ({
  path: window.location.pathname + window.location.search,
  route: currentRoute(),
})

/** Called by the router after each navigation. */
export function rememberPage() {
  if (window.location.pathname !== PHONE_ENTRY) lastPage = currentPage()
}

function reportedPage() {
  return window.location.pathname === PHONE_ENTRY && lastPage
    ? lastPage
    : currentPage()
}

/** What a report carries: the page (path with its query), the matched route
 *  pattern, the viewport, the build and this tab's last failed calls. */
export function buildProblemReport(
  category: ProblemCategory,
  note: string
): ProblemReportInput {
  return {
    category,
    note,
    ...reportedPage(),
    viewport: `${window.innerWidth}x${window.innerHeight}`,
    bundle: entryBundle(),
    errors: recentFailedCalls(),
  }
}
