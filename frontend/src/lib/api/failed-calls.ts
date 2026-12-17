/** This tab's last failed API calls, in the shape of the problem report's
 *  `errors` list. Kept in memory only; a reload starts empty. */
export type FailedCall = {
  at: string
  method: string
  path: string
  status: number
  message_key: string
  request_id: string
}

const MAX_FAILED_CALLS = 10
const calls: FailedCall[] = []

export function recordFailedCall(call: {
  method?: string
  path: string
  status: number
  messageKey: string
  requestId?: string | null
}) {
  calls.push({
    at: new Date().toISOString(),
    method: (call.method ?? "GET").toUpperCase(),
    path: call.path.split("?")[0],
    status: call.status,
    message_key: call.messageKey,
    request_id: call.requestId ?? "",
  })
  if (calls.length > MAX_FAILED_CALLS) calls.shift()
}

/** The failed calls, oldest first. */
export function recentFailedCalls(): FailedCall[] {
  return [...calls]
}

export function clearFailedCalls() {
  calls.length = 0
}
