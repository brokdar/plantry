import { Loader2 } from "lucide-react"
import { useEffect, useState } from "react"
import { useTranslation } from "react-i18next"

import { stepKey } from "@/lib/assistant/steps"

interface StatusLineProps {
  streaming: boolean
  /** Name of the tool executing right now, or null. */
  status: string | null
  /** The turn ended in an error or a Stop: no "Reply ready". */
  failed?: boolean
}

/** Seconds a turn runs before the counter shows (a short wait needs none). */
const ELAPSED_AFTER_S = 5

/** One muted line under the transcript: what the assistant is doing, in
 *  words ("Reading your plan…"), never a tool name. After a few seconds it
 *  also counts the time the turn has been running. */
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
          {status
            ? t(`assistant.step.${stepKey({ tool: status })}.doing`, {
                defaultValue: t("assistant.step.other.doing"),
              })
            : t("assistant.status.thinking")}
          <Elapsed />
        </span>
      )}
    </div>
  )
}

/** The running time, from when it mounts (the turn starting); hidden from
 *  screen readers so it does not announce every second. */
function Elapsed() {
  const { t } = useTranslation()
  const [seconds, setSeconds] = useState(0)
  useEffect(() => {
    const start = Date.now()
    const id = setInterval(
      () => setSeconds(Math.floor((Date.now() - start) / 1000)),
      1000
    )
    return () => clearInterval(id)
  }, [])
  if (seconds < ELAPSED_AFTER_S) return null
  return (
    <span
      data-testid="assistant-elapsed"
      aria-hidden="true"
      className="tabular-nums"
    >
      {t("assistant.status.elapsed", { seconds })}
    </span>
  )
}
