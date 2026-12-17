import { ApiError } from "@/lib/api/client"

/** Browser failures the server cannot see, posted to /api/client-events:
 *  crashes, router errors, unhandled errors and query errors that are not an
 *  `ApiError` (the server records those itself). */
export type ClientEventKind = "crash" | "route_error" | "unhandled" | "query"

const MAX_PER_LOAD = 20
const MAX_FRAMES = 5
const MAX_MESSAGE = 500

const sentKeys = new Set<string>()
const seenErrors = new WeakSet<object>()
let routeResolver: () => string = () => "unknown"
let installed = false

/** The router registers itself here (importing it would be a cycle). The
 *  resolver returns the matched route pattern, e.g. `/recipes/$id`. */
export function setRouteResolver(fn: () => string) {
  routeResolver = fn
}

export function currentRoute(): string {
  return routeResolver()
}

function isAbort(error: unknown): boolean {
  return (
    typeof error === "object" &&
    error !== null &&
    (error as { name?: unknown }).name === "AbortError"
  )
}

/** `file:line:col` for each stack line, with the origin, path and query
 *  of the URL dropped. */
export function parseFrames(stack: string | undefined): string[] {
  if (!stack) return []
  const frames: string[] = []
  for (const line of stack.split("\n")) {
    const m = /([^\s()@]+?):(\d+):(\d+)\)?\s*$/.exec(line)
    if (!m) continue
    const file = m[1].split("?")[0].split("#")[0].split("/").pop()
    if (!file) continue
    frames.push(`${file}:${m[2]}:${m[3]}`)
    if (frames.length === MAX_FRAMES) break
  }
  return frames
}

/** The file name of the entry module script (`index-abc.js`). */
export function entryBundle(): string {
  const src = document
    .querySelector<HTMLScriptElement>('script[type="module"][src]')
    ?.getAttribute("src")
  return src?.split("?")[0].split("/").pop() ?? ""
}

export function reportClientError(kind: ClientEventKind, error: unknown) {
  try {
    if (error instanceof ApiError || isAbort(error)) return
    if (typeof error === "object" && error !== null) {
      if (seenErrors.has(error)) return
      seenErrors.add(error)
    }
    const isErr = error instanceof Error
    const name = isErr ? error.name || "Error" : "Error"
    const message = (isErr ? error.message : String(error)).slice(
      0,
      MAX_MESSAGE
    )
    const route = routeResolver()
    const key = `${name}\u0000${message}\u0000${route}`
    if (sentKeys.has(key) || sentKeys.size >= MAX_PER_LOAD) return
    sentKeys.add(key)
    const body = JSON.stringify({
      kind,
      name,
      message,
      route,
      frames: parseFrames(isErr ? error.stack : undefined),
      bundle: entryBundle(),
    })
    // A raw fetch, not apiFetch: a failing report must not record or report
    // itself.
    void fetch("/api/client-events", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body,
      keepalive: true,
    }).catch(() => {})
  } catch {
    // Reporting must never throw.
  }
}

/** Listens for window `error` and `unhandledrejection`, once. */
export function installClientErrorHandlers() {
  if (installed) return
  installed = true
  window.addEventListener("error", (e) => {
    // The browser's note that a layout took two passes, not a failure.
    if (e.message?.startsWith("ResizeObserver loop")) return
    reportClientError("unhandled", e.error ?? e.message)
  })
  window.addEventListener("unhandledrejection", (e) => {
    reportClientError("unhandled", e.reason)
  })
}

/** Test hook: forget what was sent. */
export function resetClientEventsForTest() {
  sentKeys.clear()
  routeResolver = () => "unknown"
}
