import { Sparkles, X } from "lucide-react"
import { useTranslation } from "react-i18next"

import { Button } from "@/components/ui/button"
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet"

interface PanelShellProps {
  /** Below 768 px: a modal bottom sheet; otherwise a floating `aside`. */
  phone: boolean
  open: boolean
  onClose: () => void
  /** Header controls: history, new conversation. */
  actions: React.ReactNode
  /** What the conversation is about: the meal, day or week (D18). */
  context?: React.ReactNode
  children: React.ReactNode
}

/**
 * The shells of the assistant. From 768 px a non-modal `aside` floating over
 * the board's right edge (D18: never docked, the board keeps its width): no
 * dialog, no focus trap, no scroll lock; Escape closes it while focus is
 * inside. On phones a bottom sheet with a grab handle.
 */
export function PanelShell({
  phone,
  open,
  onClose,
  actions,
  context,
  children,
}: PanelShellProps) {
  const { t } = useTranslation()

  if (phone) {
    return (
      <Sheet open={open} onOpenChange={(next) => !next && onClose()}>
        <SheetContent
          side="bottom"
          showCloseButton={false}
          className="gap-0 rounded-t-sheet bg-panel-raised p-0 text-ink shadow-sheet data-[side=bottom]:h-[92dvh]"
          data-testid="assistant-panel"
        >
          <div
            aria-hidden="true"
            className="mx-auto mt-2 h-1 w-10 shrink-0 rounded-full bg-line"
          />
          <SheetHeader className="px-4 pt-1 pb-2">
            <div className="flex items-center gap-2">
              <SheetTitle className="flex items-center gap-2 font-heading text-h3">
                <Sparkles className="size-4" aria-hidden="true" />
                {t("assistant.title")}
              </SheetTitle>
              <div className="ml-auto flex items-center gap-1">{actions}</div>
              <CloseButton onClose={onClose} />
            </div>
            {/* Short on a phone so the transcript starts high: the note
                shows in the empty conversation instead. */}
            <SheetDescription className="sr-only">
              {t("assistant.description")}
            </SheetDescription>
          </SheetHeader>
          {context}
          {children}
        </SheetContent>
      </Sheet>
    )
  }

  if (!open) return null
  return (
    <aside
      aria-label={t("assistant.title")}
      data-testid="assistant-panel"
      onKeyDown={(e) => {
        // A popover inside (history) takes its own Escape first.
        if (e.key === "Escape" && !e.defaultPrevented) {
          e.preventDefault()
          onClose()
        }
      }}
      className="fixed top-[calc(var(--plan-toolbar-bottom,0px)+1rem)] right-4 bottom-4 z-40 flex w-[min(420px,calc(100vw-2rem))] animate-in flex-col overflow-hidden rounded-[16px] border border-line bg-panel-raised text-ink shadow-sheet duration-200 ease-out fade-in-0 slide-in-from-right-4 motion-reduce:slide-in-from-right-0"
    >
      <header className="flex items-center gap-2 border-b border-line py-2 pr-2 pl-4">
        <h2 className="flex items-center gap-2 font-heading text-[16px] font-bold">
          <Sparkles className="size-4" aria-hidden="true" />
          {t("assistant.title")}
        </h2>
        <p className="sr-only">{t("assistant.description")}</p>
        <div className="ml-auto flex items-center gap-1">{actions}</div>
        <CloseButton onClose={onClose} />
      </header>
      {context}
      {children}
    </aside>
  )
}

function CloseButton({ onClose }: { onClose: () => void }) {
  const { t } = useTranslation()
  return (
    <Button
      type="button"
      variant="ghost"
      size="icon"
      onClick={onClose}
      aria-label={t("assistant.close")}
      data-testid="assistant-close"
      className="size-11 md:pointer-fine:size-9"
    >
      <X strokeWidth={1.5} aria-hidden="true" />
    </Button>
  )
}
