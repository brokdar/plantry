import { Sparkles } from "lucide-react"
import { useTranslation } from "react-i18next"

import { Button } from "@/components/ui/button"
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from "@/components/ui/tooltip"

/**
 * The floating "Assistent" button, bottom right over the board (D18). It
 * opens the assistant for the whole week and hides while the panel is open.
 * Without an AI provider it stays, disabled, with the reason as tooltip.
 */
export function AssistantFab({
  enabled,
  onOpen,
}: {
  enabled: boolean
  onOpen: () => void
}) {
  const { t } = useTranslation()
  return (
    <TooltipProvider delayDuration={200}>
      <Tooltip>
        <TooltipTrigger asChild>
          <Button
            type="button"
            variant="outline"
            onClick={enabled ? onOpen : undefined}
            aria-disabled={!enabled || undefined}
            aria-label={t("plan.toolbar.ask")}
            data-assistant-toggle=""
            data-testid="assistant-fab"
            className="fixed right-5 bottom-[calc(var(--tab-bar-inset,0px)+1rem)] z-30 h-12 animate-in gap-2 rounded-full border-line bg-panel-raised px-[18px] text-[15px] font-bold text-ink shadow-sheet duration-200 ease-out fade-in-0 zoom-in-95 aria-disabled:opacity-60 md:bottom-5"
          >
            <Sparkles strokeWidth={1.75} aria-hidden="true" />
            {t("assistant.title")}
          </Button>
        </TooltipTrigger>
        {!enabled && (
          <TooltipContent>{t("assistant.disabled_reason")}</TooltipContent>
        )}
      </Tooltip>
    </TooltipProvider>
  )
}
