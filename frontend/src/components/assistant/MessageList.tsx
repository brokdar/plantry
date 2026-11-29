import { TriangleAlert } from "lucide-react"
import ReactMarkdown from "react-markdown"
import remarkGfm from "remark-gfm"
import { useTranslation } from "react-i18next"

import { Button } from "@/components/ui/button"
import type { ToolFailure, Transcript } from "@/lib/assistant/transcript"
import type { Change } from "@/lib/domain/assistantEvents"
import type { ChangeLineState } from "@/lib/stores/assistant-stream"
import { cn } from "@/lib/utils"

import { ChangeLine } from "./ChangeLine"
import { RecipeChangeLine } from "./RecipeChangeLine"
import { StatementChips } from "./StatementChips"

interface MessageProps {
  role: "user" | "assistant" | "error"
  text: string
}

function Message({ role, text }: MessageProps) {
  const isUser = role === "user"
  return (
    <div
      data-testid={`assistant-message-${role}`}
      className={cn("flex", isUser ? "justify-end" : "justify-start")}
    >
      <div
        className={cn(
          "max-w-[85%] rounded-lg px-3 py-2 text-sm",
          isUser && "bg-primary text-primary-foreground",
          role === "assistant" && "bg-muted",
          role === "error" && "bg-destructive/15 text-destructive"
        )}
      >
        {isUser ? (
          <p className="break-words whitespace-pre-wrap">{text}</p>
        ) : (
          <div className="prose prose-sm dark:prose-invert max-w-none break-words">
            <ReactMarkdown
              remarkPlugins={[remarkGfm]}
              // react-markdown sanitizes by default; skipHtml prevents raw HTML.
              skipHtml
            >
              {text || " "}
            </ReactMarkdown>
          </div>
        )}
      </div>
    </div>
  )
}

/** One line for a tool call that failed. `partial`: the turn also applied
 *  changes, so it reads muted instead of as an alarm. `live`: the turn is
 *  streaming now, so screen readers hear it (past failures are silent). */
function FailureLine({ partial, live }: { partial: boolean; live: boolean }) {
  const { t } = useTranslation()
  return (
    <div
      data-testid="assistant-failure"
      data-partial={partial || undefined}
      role={live ? "status" : undefined}
      className={cn(
        "flex items-center gap-2 rounded-cell border border-line bg-panel px-3 py-2 text-small",
        partial ? "text-ink-muted" : "text-danger"
      )}
    >
      <TriangleAlert className="size-4 shrink-0" aria-hidden="true" />
      {partial ? t("assistant.failed_partial") : t("assistant.failed")}
    </div>
  )
}

/** The message could not be sent: its text is back in the composer. */
function SendError({
  messageKey,
  onRetry,
}: {
  messageKey: string
  onRetry: () => void
}) {
  const { t } = useTranslation()
  return (
    <div
      data-testid="assistant-send-error"
      role="alert"
      className="flex flex-wrap items-center gap-2 rounded-cell border border-line bg-panel px-3 py-2 text-small text-danger"
    >
      <TriangleAlert className="size-4 shrink-0" aria-hidden="true" />
      <span className="min-w-0 flex-1">{t(messageKey)}</span>
      <Button
        type="button"
        size="sm"
        variant="outline"
        onClick={onRetry}
        data-testid="assistant-send-retry"
      >
        {t("assistant.retry")}
      </Button>
    </div>
  )
}

interface MessageListProps {
  transcript: Transcript
  /** Changes applied by the turn in flight that the conversation does not
   *  hold yet. */
  liveChanges: Change[]
  /** Failed tool calls of the turn in flight, likewise. */
  liveFailures: ToolFailure[]
  /** The reply being streamed, shown until it is persisted. */
  streamText: string
  streaming: boolean
  /** The message just sent, until the transcript holds it. */
  pendingUser?: string | null
  /** Message key of a send that failed before streaming. */
  sendError?: string | null
  onRetry?: () => void
  lineState: (change: Change) => ChangeLineState | null
  onUndo: (id: number) => void
}

/** The transcript: persisted turns with their change lines, then the
 *  in-flight changes and reply. */
export function MessageList({
  transcript,
  liveChanges,
  liveFailures,
  streamText,
  streaming,
  pendingUser = null,
  sendError = null,
  onRetry,
  lineState,
  onUndo,
}: MessageListProps) {
  const { t } = useTranslation()
  const failures = (list: ToolFailure[], partial: boolean, live = false) =>
    list.map((f) => <FailureLine key={f.id} partial={partial} live={live} />)
  const lines = (changes: Change[], hideUndoneLabel = false) =>
    changes.map((c, i) => (
      <ChangeLine
        key={c.recorded ? c.id : `unrecorded-${i}`}
        change={c}
        state={lineState(c)}
        onUndo={onUndo}
        hideUndoneLabel={hideUndoneLabel}
      />
    ))
  return (
    <>
      {transcript.turns.map(
        ({
          message: m,
          text,
          changes,
          failures: fails,
          recipeChanges,
          statements,
        }) => (
          <div key={m.id} className="space-y-2">
            {text !== "" && (
              <Message
                role={
                  m.role === "assistant"
                    ? "assistant"
                    : m.role === "user"
                      ? "user"
                      : "error"
                }
                text={text}
              />
            )}
            {lines(changes, true)}
            {changes.length > 0 &&
              changes.every((c) => lineState(c) === "undone") && (
                <p
                  data-testid="assistant-turn-undone"
                  className="px-1 text-caption text-ink-muted"
                >
                  {t("assistant.undone")}
                </p>
              )}
            {recipeChanges.map((c) => (
              <RecipeChangeLine key={c.id} change={c} />
            ))}
            {statements.map((s) => (
              <StatementChips key={s.id} statement={s.statement} />
            ))}
            {failures(fails, changes.length + recipeChanges.length > 0)}
          </div>
        )
      )}
      {transcript.rest.length > 0 && (
        <div className="space-y-2">{lines(transcript.rest)}</div>
      )}
      {pendingUser !== null && <Message role="user" text={pendingUser} />}
      {sendError !== null && onRetry && (
        <SendError messageKey={sendError} onRetry={onRetry} />
      )}
      {(streaming ||
        streamText !== "" ||
        liveChanges.length > 0 ||
        liveFailures.length > 0) && (
        <div data-testid="assistant-streaming" className="space-y-2">
          {lines(liveChanges)}
          {failures(liveFailures, liveChanges.length > 0, true)}
          {streamText !== "" && <Message role="assistant" text={streamText} />}
        </div>
      )}
    </>
  )
}
