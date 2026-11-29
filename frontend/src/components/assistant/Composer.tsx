import { Send, StopCircle } from "lucide-react"
import { useTranslation } from "react-i18next"

import { Button } from "@/components/ui/button"
import {
  assistantStream,
  useAssistantStreamState,
} from "@/lib/stores/assistant-stream"

interface ComposerProps {
  streaming: boolean
  onSubmit: (text: string) => void
  onAbort: () => void
  disabled?: boolean
  /** Lets the panel focus the field (a chip fills it, opening focuses it). */
  inputRef?: React.Ref<HTMLTextAreaElement>
}

export function Composer({
  streaming,
  onSubmit,
  onAbort,
  disabled,
  inputRef,
}: ComposerProps) {
  const { t } = useTranslation()
  const draft = useAssistantStreamState().draft
  const setDraft = assistantStream.setDraft

  function send() {
    const trimmed = draft.trim()
    if (!trimmed || streaming || disabled) return
    onSubmit(trimmed)
    setDraft("")
  }

  function handleKeyDown(e: React.KeyboardEvent<HTMLTextAreaElement>) {
    // Enter sends, Shift+Enter adds a line, Ctrl/Cmd+Enter sends too. Enter
    // that confirms an IME composition is not a send.
    if (e.key !== "Enter" || e.shiftKey || e.nativeEvent.isComposing) return
    e.preventDefault()
    send()
  }

  return (
    <form
      className="flex flex-col gap-2 border-t border-line bg-panel-raised p-3"
      onSubmit={(e) => {
        e.preventDefault()
        send()
      }}
    >
      <div className="flex items-end gap-2">
        <textarea
          ref={inputRef}
          value={draft}
          onChange={(e) => setDraft(e.target.value)}
          onKeyDown={handleKeyDown}
          rows={2}
          disabled={disabled}
          placeholder={t("assistant.composer.placeholder")}
          aria-label={t("assistant.composer.aria_label")}
          data-testid="assistant-composer-input"
          className="max-h-40 min-h-[2.5rem] flex-1 resize-none rounded-cell border border-ink-muted bg-panel-sunken px-3 py-2 text-body text-ink placeholder:text-ink-muted focus-visible:border-accent focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none disabled:opacity-50"
        />
        {streaming ? (
          <Button
            type="button"
            variant="outline"
            onClick={onAbort}
            data-testid="assistant-composer-abort"
            className="h-11 md:pointer-fine:h-8"
          >
            <StopCircle className="mr-1.5 size-4" aria-hidden="true" />
            {t("assistant.composer.abort")}
          </Button>
        ) : (
          <Button
            type="submit"
            size="icon"
            disabled={disabled || draft.trim() === ""}
            aria-label={t("assistant.composer.send")}
            data-testid="assistant-composer-submit"
            className="size-11 md:pointer-fine:size-8"
          >
            <Send className="size-4" aria-hidden="true" />
          </Button>
        )}
      </div>
    </form>
  )
}
