import { MutationCache, QueryCache, QueryClient } from "@tanstack/react-query"

import { ApiError } from "@/lib/api/client"
import { reportClientError } from "@/lib/client-events"

/** Retries network errors and 5xx up to 3 times; a 4xx won't change on
 *  retry, so it fails at once. */
export function retryTransient(failureCount: number, error: Error): boolean {
  if (error instanceof ApiError && error.status >= 400 && error.status < 500) {
    return false
  }
  return failureCount < 3
}

export const queryClient = new QueryClient({
  // ApiErrors are the server's to record; anything else (a response of the
  // wrong shape, a throwing queryFn) is reported from here.
  queryCache: new QueryCache({
    onError: (error) => reportClientError("query", error),
  }),
  mutationCache: new MutationCache({
    onError: (error) => reportClientError("query", error),
  }),
  defaultOptions: {
    queries: {
      staleTime: 30_000,
      refetchOnWindowFocus: false,
      retry: retryTransient,
    },
    // Offline, a save fails at once (error.network toast) instead of pausing
    // unseen until the connection returns: nothing is queued (online-only).
    mutations: { networkMode: "always" },
  },
})
