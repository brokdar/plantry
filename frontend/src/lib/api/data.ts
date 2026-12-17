import { apiFetch } from "./client"

/** Where an import stands: checked and waiting for the restart, applied,
 *  or not applied (the server kept its data). */
export type ImportState = "pending" | "done" | "failed"

export interface ImportStatus {
  id: string
  state: ImportState
}

/** The export download, a zip of the database and the images. */
export const EXPORT_URL = "/api/data/export"

/** Uploads an export; the server checks it, answers and restarts to apply it. */
export function importData(file: Blob): Promise<ImportStatus> {
  return apiFetch<ImportStatus>("/data/import", {
    method: "POST",
    body: file,
    headers: { "Content-Type": "application/zip" },
  })
}

export function getImportStatus(id: string): Promise<ImportStatus> {
  return apiFetch<ImportStatus>(`/data/import/${encodeURIComponent(id)}`)
}
