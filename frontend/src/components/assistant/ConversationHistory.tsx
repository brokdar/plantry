import { History, Trash2 } from "lucide-react"
import { useEffect, useRef, useState } from "react"
import { useTranslation } from "react-i18next"

import { Button } from "@/components/ui/button"
import {
  Popover,
  PopoverContent,
  PopoverTitle,
  PopoverTrigger,
} from "@/components/ui/popover"
import { UNDO_MS, useUndoToast } from "@/lib/queries/plan"
import {
  useConversations,
  useConversationTitles,
  useDeleteConversation,
} from "@/lib/queries/ai"
import {
  assistantStream,
  useAssistantStreamState,
} from "@/lib/stores/assistant-stream"

export function ConversationHistory() {
  const { t, i18n } = useTranslation()
  const [open, setOpen] = useState(false)
  const { data } = useConversations()
  const deleteMutation = useDeleteConversation()
  const offerUndo = useUndoToast()
  // Soft delete: a deleted row is hidden at once and the DELETE call waits
  // for the undo toast to run out. Closing the panel commits what is left.
  const [hidden, setHidden] = useState<Set<number>>(new Set())
  const timers = useRef(new Map<number, ReturnType<typeof setTimeout>>())
  const commit = useRef<(id: number) => void>(() => {})
  const activeId = useAssistantStreamState().conversationId
  const setActive = assistantStream.setConversation

  const items = (data?.items ?? []).filter((c) => !hidden.has(c.id))
  const titles = useConversationTitles(
    items.slice(0, 20).map((c) => c.id),
    open
  )

  function handleSelect(id: number) {
    // Another conversation's unlock card, lines and failures do not carry over.
    if (id !== activeId) assistantStream.reset()
    setActive(id)
    setOpen(false)
  }

  useEffect(() => {
    commit.current = (id: number) => {
      const timer = timers.current.get(id)
      if (timer === undefined) return
      clearTimeout(timer)
      timers.current.delete(id)
      deleteMutation.mutate(id, {
        onSettled: () =>
          setHidden((h) => {
            const next = new Set(h)
            next.delete(id)
            return next
          }),
      })
    }
  })

  useEffect(() => {
    const pending = timers.current
    return () => {
      for (const id of [...pending.keys()]) commit.current(id)
    }
  }, [])

  function handleDelete(id: number) {
    const wasActive = activeId === id
    setHidden((h) => new Set(h).add(id))
    if (wasActive) setActive(null)
    timers.current.set(
      id,
      setTimeout(() => commit.current(id), UNDO_MS)
    )
    offerUndo(t("assistant.history.deleted"), () => {
      const timer = timers.current.get(id)
      if (timer === undefined) return
      clearTimeout(timer)
      timers.current.delete(id)
      setHidden((h) => {
        const next = new Set(h)
        next.delete(id)
        return next
      })
      if (wasActive) setActive(id)
    })
  }

  const formatter = new Intl.DateTimeFormat(i18n.language, {
    month: "short",
    day: "numeric",
    hour: "numeric",
    minute: "2-digit",
  })

  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <Button
          type="button"
          variant="outline"
          size="sm"
          data-testid="assistant-history-trigger"
          className="h-11 max-md:min-w-11 max-md:px-2 md:pointer-fine:h-7"
          aria-label={
            items.length > 0
              ? t("assistant.history.open_count", { count: items.length })
              : t("assistant.history.open")
          }
        >
          <History className="size-4 md:mr-1.5" aria-hidden="true" />
          <span className="max-md:sr-only">{t("assistant.history.open")}</span>
          {items.length > 0 && (
            <span className="ml-1 rounded-tag bg-panel-sunken px-1.5 text-caption">
              {items.length}
            </span>
          )}
        </Button>
      </PopoverTrigger>
      <PopoverContent align="start" className="w-80">
        <PopoverTitle>{t("assistant.history.title")}</PopoverTitle>
        {items.length === 0 ? (
          <p className="text-small text-ink-muted">
            {t("assistant.history.empty")}
          </p>
        ) : (
          <ul className="flex max-h-72 flex-col gap-1 overflow-y-auto">
            {items.map((c) => {
              const active = c.id === activeId
              const time = formatter.format(new Date(c.created_at))
              const label =
                c.title && c.title.trim().length > 0
                  ? c.title
                  : (titles.get(c.id) ?? t("assistant.history.untitled"))
              return (
                <li
                  key={c.id}
                  className="flex items-center gap-1"
                  data-testid={`assistant-history-item-${c.id}`}
                >
                  <Button
                    type="button"
                    variant={active ? "secondary" : "ghost"}
                    size="sm"
                    className="h-auto min-h-11 min-w-0 flex-1 flex-col items-start gap-0 py-1.5 text-left md:pointer-fine:min-h-9"
                    aria-label={`${t("assistant.history.select")}: ${label}, ${time}`}
                    onClick={() => handleSelect(c.id)}
                  >
                    <span className="w-full truncate">{label}</span>
                    <span className="text-caption font-normal text-ink-muted">
                      {time}
                    </span>
                  </Button>
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon"
                    className="size-11 shrink-0 text-ink-muted md:pointer-fine:size-8"
                    aria-label={t("assistant.history.delete_named", {
                      title: label,
                    })}
                    onClick={() => handleDelete(c.id)}
                  >
                    <Trash2 className="size-3.5" aria-hidden="true" />
                  </Button>
                </li>
              )
            })}
          </ul>
        )}
      </PopoverContent>
    </Popover>
  )
}
