import { Loader2 } from "lucide-react"
import { useState } from "react"
import { useTranslation } from "react-i18next"

import { statusKey } from "@/lib/assistant/change-text"

interface StatusLineProps {
  streaming: boolean
  /** Name of the tool executing right now, or null. */
  status: string | null
  /** The turn ended in an error or a Stop: no "Reply ready". */
  failed?: boolean
}

/** One muted line under the transcript: what the assistant is doing, in
 *  words ("Reading your plan…"), never a tool name. */
export function StatusLine({ streaming, status, failed }: StatusLineProps) {
  const { t } = useTranslation()
  // A finished reply is announced once ("Reply ready"), visually hidden.
  const [ready, setReady] = useState(false)
  const [was, setWas] = useState(streaming)
  if (was !== streaming) {
    setWas(streaming)
    setReady(was && !streaming && !failed)
  }
  return (
    <div
      data-testid="assistant-status"
      role="status"
      aria-live="polite"
      className="min-h-5 px-4 text-small text-ink-muted"
    >
      {ready && <span className="sr-only">{t("assistant.reply_ready")}</span>}
      {streaming && (
        <span className="inline-flex items-center gap-2">
          <Loader2 className="size-4 animate-spin" aria-hidden="true" />
          {status ? t(statusKey(status)) : t("assistant.status.thinking")}
        </span>
      )}
    </div>
  )
}
