import { createRouter } from "@tanstack/react-router"

import { setRouteResolver } from "@/lib/client-events"
import { rememberPage } from "@/lib/problem-report"

import { routeTree } from "./routeTree.gen"

export const router = createRouter({
  routeTree,
  defaultPreload: "intent",
  scrollRestoration: true,
})

// Failure reports carry the matched route pattern, never the real path.
setRouteResolver(() => {
  const full = router.state.matches.at(-1)?.fullPath
  if (!full) return "unknown"
  return full.length > 1 ? full.replace(/\/$/, "") : full
})
router.subscribe("onResolved", rememberPage)

declare module "@tanstack/react-router" {
  interface Register {
    router: typeof router
  }
}

declare module "@tanstack/history" {
  interface HistoryState {
    /** AppShell moves focus to `<main>` on arrival (e.g. from the setup
     *  wizard, which renders without the shell). */
    focusMain?: boolean
  }
}
