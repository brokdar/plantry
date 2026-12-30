import { TriangleAlert } from "lucide-react"
import { useState } from "react"
import { useTranslation } from "react-i18next"

import { Button } from "@/components/ui/button"
import { failureReason, type Step, type TurnSteps } from "@/lib/assistant/steps"
import type { ToolFailure, Transcript } from "@/lib/assistant/transcript"
import type { Change } from "@/lib/domain/assistantEvents"
import type { ChangeLineState } from "@/lib/stores/assistant-stream"
import { cn } from "@/lib/utils"

import { ChangeLine, type CellsContext } from "./ChangeLine"
import { FoodRuleChip } from "./FoodRuleChip"
import { Markdown } from "./Markdown"
import { RecipeChangeLine } from "./RecipeChangeLine"
import { StatementChips } from "./StatementChips"
import { StepList } from "./StepList"
import { TurnDetails } from "./TurnDetails"

interface MessageProps {
  role: "user" | "assistant" | "error"
  text: string
}

function Message({ role, text }: MessageProps) {
  const { t } = useTranslation()
  if (role === "assistant") {
    return (
      <div data-testid="assistant-message-assistant">
        <Markdown text={text} />
      </div>
    )
  }
  if (role === "error") {
    return (
      <div
        data-testid="assistant-message-error"
        className="flex items-start gap-2 rounded-cell border border-line bg-panel-sunken px-3 py-2 text-small text-danger"
      >
        <TriangleAlert className="mt-0.5 size-4 shrink-0" aria-hidden="true" />
        <p className="min-w-0 break-words whitespace-pre-wrap">
          <span className="font-semibold">{t("assistant.error_label")}</span>{" "}
          {text}
        </p>
      </div>
    )
  }
  return (
    <div data-testid="assistant-message-user" className="flex justify-end">
      <p className="max-w-[85%] rounded-cell bg-panel-sunken px-3 py-2 text-body break-words whitespace-pre-wrap text-ink">
        {text}
      </p>
    </div>
  )
}

/** One line for a tool call that failed. `partial`: the turn also applied
 *  changes, so it reads muted instead of as an alarm. `live`: the turn is
 *  streaming now, so screen readers hear it (past failures are silent). */
function FailureLine({
  partial,
  live,
  step,
}: {
  partial: boolean
  live: boolean
  /** The step that failed: its reason sits behind "Why?". */
  step?: Step
}) {
  const { t } = useTranslation()
  const [why, setWhy] = useState(false)
  return (
    <div
      data-testid="assistant-failure"
      data-partial={partial || undefined}
      role={live ? "status" : undefined}
      className={cn(
        "rounded-cell border border-line bg-panel px-3 py-2 text-small",
        partial ? "text-ink-muted" : "text-danger"
      )}
    >
      <div className="flex items-center gap-2">
        <TriangleAlert className="size-4 shrink-0" aria-hidden="true" />
        <span className="min-w-0 flex-1">
          {partial ? t("assistant.failed_partial") : t("assistant.failed")}
        </span>
        {step && (
          <button
            type="button"
            data-testid="assistant-failure-why"
            aria-expanded={why}
            onClick={() => setWhy((v) => !v)}
            className="min-h-11 shrink-0 rounded-tag px-1.5 text-caption underline underline-offset-2 focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none md:pointer-fine:min-h-7"
          >
            {t("assistant.failure.why")}
          </button>
        )}
      </div>
      {step && why && (
        <p
          data-testid="assistant-failure-reason"
          className="mt-1 pl-6 text-caption text-ink-muted"
        >
          {failureReason(step, t)}
        </p>
      )}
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
  /** The steps of the turn in flight, listed while it runs. */
  liveSteps?: Step[]
  /** The steps of each stored user turn, for its Details. */
  turnSteps?: TurnSteps[]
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
  /** Lists each change's cells as rows (absent in tests of the legacy line). */
  cells?: CellsContext
  /** The latest plan-changing turn's marks: Keep all clears them. */
  keepAll?: { changeIds: ReadonlySet<number>; onKeepAll: () => void }
}

/** The transcript: persisted turns with their change lines, then the
 *  in-flight changes and reply. */
export function MessageList({
  transcript,
  liveChanges,
  liveFailures,
  liveSteps = [],
  turnSteps = [],
  streamText,
  streaming,
  pendingUser = null,
  sendError = null,
  onRetry,
  lineState,
  onUndo,
  cells,
  keepAll,
}: MessageListProps) {
  const { t } = useTranslation()
  const failures = (
    list: ToolFailure[],
    partial: boolean,
    live = false,
    steps: Step[] = []
  ) =>
    list.map((f) => (
      <FailureLine
        key={f.id}
        partial={partial}
        live={live}
        step={steps.find((s) => s.id === f.id && s.phase === "error")}
      />
    ))
  // Details sit under the last stored turn at or before the user turn's last
  // assistant message, unless the live list shows that turn's steps now.
  const showLive = liveSteps.length > 0
  // A failed call's step: from the user turn that holds the message.
  const stepsOf = (messageId: number): Step[] =>
    turnSteps
      .filter((ts) => ts.messageId >= messageId)
      .sort((a, b) => a.messageId - b.messageId)[0]?.steps ?? []
  const cellCounts = new Map<number, number>()
  for (const x of transcript.turns) {
    for (const c of x.changes) {
      if (c.cells?.length) cellCounts.set(c.id, c.cells.length)
    }
  }
  const detailsAt = new Map<number, TurnSteps>()
  if (!showLive || streaming) {
    for (const ts of turnSteps) {
      let at: number | null = null
      for (const x of transcript.turns) {
        if (x.message.id <= ts.messageId) at = x.message.id
      }
      if (at !== null) detailsAt.set(at, ts)
    }
  }
  const lines = (changes: Change[], hideUndoneLabel = false) =>
    changes.map((c, i) => (
      <ChangeLine
        key={c.recorded ? c.id : `unrecorded-${i}`}
        change={c}
        state={lineState(c)}
        onUndo={onUndo}
        hideUndoneLabel={hideUndoneLabel}
        cells={cells}
      />
    ))
  const keepAllButton = (changes: Change[]) =>
    keepAll && changes.some((c) => keepAll.changeIds.has(c.id)) ? (
      <div className="flex justify-end">
        <Button
          type="button"
          variant="ghost"
          size="sm"
          data-testid="assistant-turn-keep-all"
          className="h-11 md:pointer-fine:h-7"
          onClick={keepAll.onKeepAll}
        >
          {t("assistant.turn.keep_all")}
        </Button>
      </div>
    ) : null
  return (
    <>
      {transcript.turns.map(
        ({
          message: m,
          text,
          changes,
          failures: fails,
          partial,
          recipeChanges,
          statements,
        }) => (
          <div key={m.id} tabIndex={-1} className="space-y-2 outline-none">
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
            {keepAllButton(changes)}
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
            {statements.map(({ id, statement }) =>
              statement.kind === "food_rule" ? (
                <FoodRuleChip key={id} offer={statement} />
              ) : (
                <StatementChips key={id} statement={statement} />
              )
            )}
            {failures(fails, partial, false, stepsOf(m.id))}
            {detailsAt.has(m.id) && (
              <TurnDetails
                steps={detailsAt.get(m.id)!.steps}
                runId={detailsAt.get(m.id)!.runId}
                legacy={detailsAt.get(m.id)!.legacy}
                cellCounts={cellCounts}
              />
            )}
          </div>
        )
      )}
      {transcript.rest.length > 0 && (
        <div className="space-y-2">
          {lines(transcript.rest)}
          {keepAllButton(transcript.rest)}
        </div>
      )}
      {pendingUser !== null && <Message role="user" text={pendingUser} />}
      {sendError !== null && onRetry && (
        <SendError messageKey={sendError} onRetry={onRetry} />
      )}
      {(streaming ||
        streamText !== "" ||
        liveChanges.length > 0 ||
        liveFailures.length > 0 ||
        showLive) && (
        <div data-testid="assistant-streaming" className="space-y-2">
          <StepList steps={liveSteps} />
          {lines(liveChanges)}
          {keepAllButton(liveChanges)}
          {failures(liveFailures, liveChanges.length > 0, true, liveSteps)}
          {streamText !== "" && <Message role="assistant" text={streamText} />}
        </div>
      )}
    </>
  )
}
