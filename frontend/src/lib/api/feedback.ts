import { apiFetch } from "./client"

/** D17; "Didn't eat it" went with the ledger (plan redesign D4). */
export type PlateFeedbackStatus = "loved" | "disliked"

/** Feedback as embedded in Plate JSON (`plate.feedback`). */
export interface PlateFeedback {
  status: PlateFeedbackStatus
  note: string | null
  rated_at: string
}

/** PUT /api/plates/{id}/feedback response. */
export interface FeedbackRecord {
  plate_id: number
  status: PlateFeedbackStatus
  note?: string | null
  rated_at: string
  /** Trial recipes the disliked rating archived (NEW-4). */
  archived_trials?: { food_id: number; name: string }[]
}

export interface PutFeedbackInput {
  status: PlateFeedbackStatus
  note?: string | null
}

export function putFeedback(
  plateId: number,
  input: PutFeedbackInput
): Promise<FeedbackRecord> {
  return apiFetch(`/plates/${plateId}/feedback`, {
    method: "PUT",
    body: JSON.stringify(input),
  })
}

export function deleteFeedback(plateId: number): Promise<void> {
  return apiFetch(`/plates/${plateId}/feedback`, { method: "DELETE" })
}
