import { apiFetch } from "./client"
import type { FailedCall } from "./failed-calls"

export const PROBLEM_CATEGORIES = [
  "wrong_data",
  "wrong_plan",
  "not_working",
  "confusing",
  "other",
] as const

export type ProblemCategory = (typeof PROBLEM_CATEGORIES)[number]

export const PROBLEM_NOTE_MAX = 2000

export type ProblemReportInput = {
  category: ProblemCategory
  note: string
  path: string
  route: string
  viewport: string
  bundle: string
  errors: FailedCall[]
}

export function sendProblemReport(
  input: ProblemReportInput
): Promise<{ id: number }> {
  return apiFetch("/problem-reports", {
    method: "POST",
    body: JSON.stringify(input),
  })
}
