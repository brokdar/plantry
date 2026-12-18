import { Link } from "@tanstack/react-router"
import {
  CalendarClock,
  CalendarRange,
  ChevronLeft,
  ChevronRight,
  Eraser,
  Keyboard,
  MessageSquareText,
  MoreHorizontal,
  RefreshCw,
  ShoppingCart,
  Sparkles,
} from "lucide-react"
import { useEffect, useRef } from "react"
import { useTranslation } from "react-i18next"

import { GeneratePlanButton } from "@/components/shell/GeneratePlanButton"
import { Button } from "@/components/ui/button"
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from "@/components/ui/tooltip"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import type { PlanStats, PlanWindow } from "@/lib/api/plan"
import { tip } from "@/lib/tip"
import { windowStartOf } from "@/lib/dates"
import { cn } from "@/lib/utils"

interface PlanToolbarProps {
  window: PlanWindow
  stats: PlanStats
  /** The board's summary line (`Board.summary`). */
  summary: string
  /** "31 Oct – 6 Nov". */
  rangeLabel: string
  readOnly: boolean
  /** Cells that need attention; the count steps through them. */
  warningCount: number
  onNextWarning: () => void
  /** The assistant panel is open (`?assistant=1`); the week links keep it. */
  assistantOpen: boolean
  /** An AI provider is configured; without one the button is disabled. */
  assistantEnabled: boolean
  onToggleAssistant: () => void
  onCopyWeek: () => void
  onClear: () => void
  onShortcuts: () => void
  /** A generation runs for this window: re-planning waits for it. */
  running: boolean
  onRegenerateWeek: () => void
  /** Re-plan from today; only given for the current window. */
  onReplan?: () => void
  /** "Wochenthema hinzufügen …"; only given with the Chef's themes on. */
  onAddTheme?: () => void
  /** The progress bar of a running generation (D35). */
  progress?: React.ReactNode
}

const NAV_LINK =
  "inline-flex min-h-11 items-center justify-center text-small text-ink transition-colors duration-150 ease-out hover:bg-panel-sunken md:pointer-fine:min-h-9"

/** Publishes the toolbar's bottom edge (viewport px) as `--plan-toolbar-bottom`
 *  so the floating assistant panel (768-1279 px) starts below it. */
function usePublishToolbarBottom(ref: React.RefObject<HTMLElement | null>) {
  useEffect(() => {
    const el = ref.current
    if (!el) return
    const root = document.documentElement
    const update = () =>
      root.style.setProperty(
        "--plan-toolbar-bottom",
        `${Math.max(0, Math.round(el.getBoundingClientRect().bottom))}px`
      )
    update()
    const observer = new ResizeObserver(update)
    observer.observe(el)
    window.addEventListener("resize", update)
    window.addEventListener("scroll", update, { capture: true, passive: true })
    return () => {
      observer.disconnect()
      window.removeEventListener("resize", update)
      window.removeEventListener("scroll", update, { capture: true })
      root.style.removeProperty("--plan-toolbar-bottom")
    }
  }, [ref])
}

/**
 * The board header (UX §5.5): the range and its stats, window navigation
 * (previous, "This week", next), the generation progress, and the actions:
 * Assistant, Shop and an overflow menu with Regenerate week, Re-plan from
 * today (the current window), Copy a
 * previous week, Clear this week and the keyboard shortcuts. Past windows
 * lose the editing actions.
 */
export function PlanToolbar({
  window,
  stats,
  summary,
  rangeLabel,
  readOnly,
  warningCount,
  onNextWarning,
  assistantOpen,
  assistantEnabled,
  onToggleAssistant,
  onCopyWeek,
  onClear,
  onShortcuts,
  running,
  onRegenerateWeek,
  onReplan,
  onAddTheme,
  progress,
}: PlanToolbarProps) {
  const { t } = useTranslation()
  const headerRef = useRef<HTMLElement>(null)
  usePublishToolbarBottom(headerRef)
  const keep = assistantOpen ? (1 as const) : undefined

  return (
    <header ref={headerRef} className="flex flex-col gap-3 max-sm:gap-1">
      <div className="flex flex-wrap items-start justify-between gap-x-6 gap-y-3 max-sm:flex-nowrap max-sm:gap-x-1">
        <div className="flex min-w-0 flex-col gap-1">
          <div className="flex min-w-0 flex-wrap items-center gap-x-4 gap-y-2 max-sm:gap-x-1 max-sm:gap-y-0">
            <h1 className="text-h1 text-ink max-sm:text-[17px] max-sm:font-bold">
              {rangeLabel}
            </h1>
            <nav
              aria-label={t("plan.toolbar.weeks")}
              className="flex shrink-0 items-center overflow-hidden rounded-lg border border-line bg-panel max-sm:border-0 max-sm:bg-transparent"
            >
              <Link
                to="/plan"
                search={{ start: window.prev_start, assistant: keep }}
                aria-label={t("plan.toolbar.prev")}
                className={cn(NAV_LINK, "w-11 md:pointer-fine:w-8")}
              >
                <ChevronLeft
                  className="size-4"
                  strokeWidth={1.5}
                  aria-hidden="true"
                />
              </Link>
              <Link
                to="/plan"
                // The window holding today, as on Today, whatever the anchor.
                search={{
                  start: windowStartOf(window.today, window.shopping_day),
                  assistant: keep,
                }}
                aria-current={window.is_current ? "page" : undefined}
                className={cn(
                  NAV_LINK,
                  "rounded-none border-x border-line px-3 max-sm:hidden",
                  window.is_current && "bg-accent/10 font-semibold text-accent"
                )}
              >
                {t("plan.toolbar.this_week")}
              </Link>
              <Link
                to="/plan"
                search={{ start: window.next_start, assistant: keep }}
                aria-label={t("plan.toolbar.next")}
                className={cn(NAV_LINK, "w-11 md:pointer-fine:w-8")}
              >
                <ChevronRight
                  className="size-4"
                  strokeWidth={1.5}
                  aria-hidden="true"
                />
              </Link>
            </nav>
            <p className="flex flex-wrap items-center gap-x-3 gap-y-1 text-small text-ink-muted tabular-nums">
              <span data-testid="plan-summary" className="max-sm:hidden">
                {summary}
              </span>
              {warningCount > 0 && (
                <button
                  type="button"
                  onClick={onNextWarning}
                  data-testid="plan-warnings"
                  className="inline-flex min-h-11 items-center gap-1.5 rounded-lg px-1 font-semibold text-warning hover:underline md:pointer-fine:min-h-6"
                >
                  <span
                    className="size-2 rounded-full bg-warning"
                    aria-hidden="true"
                  />
                  {t("plan.toolbar.warnings", { count: warningCount })}
                </button>
              )}
              {/* A short link to Settings → Assistant in the summary line, so
                  it costs no row of its own; the full reason is its title
                  and the disabled Ask button's tooltip. */}
              {!assistantEnabled && (
                <Link
                  to="/settings/$section"
                  params={{ section: "assistant" }}
                  data-testid="assistant-disabled-reason"
                  title={t("assistant.disabled_reason")}
                  className="underline decoration-ink-muted/40 underline-offset-2 hover:text-ink hover:decoration-current max-sm:hidden"
                >
                  {t("plan.toolbar.assistant_setup")}
                </Link>
              )}
            </p>
          </div>
          {readOnly && (
            <p className="text-small text-ink-muted">
              {t("plan.toolbar.read_only")}
            </p>
          )}
        </div>

        <div className="flex shrink-0 items-center gap-2 max-sm:gap-0">
          {/* Phone only: the rail carries Generate from 768 px up (D31). */}
          <div className="md:hidden">
            <GeneratePlanButton variant="compact" />
          </div>
          {/* Below 640 px Shop is an icon (its name stays for screen
              readers); the assistant keeps its word, so the row still fits
              a phone in German. */}
          <TooltipProvider delayDuration={200}>
            <Tooltip>
              <TooltipTrigger asChild>
                <Button
                  variant="outline"
                  onClick={assistantEnabled ? onToggleAssistant : undefined}
                  aria-disabled={!assistantEnabled || undefined}
                  aria-pressed={assistantEnabled ? assistantOpen : undefined}
                  aria-label={t("plan.toolbar.ask")}
                  data-assistant-toggle=""
                  className="h-11 gap-2 px-3 aria-disabled:opacity-50 aria-pressed:border-ink-muted aria-pressed:bg-panel-sunken max-sm:hidden md:pointer-fine:h-9"
                >
                  <MessageSquareText strokeWidth={1.5} aria-hidden="true" />
                  <span>{t("assistant.title")}</span>
                </Button>
              </TooltipTrigger>
              {!assistantEnabled && (
                <TooltipContent>
                  {t("assistant.disabled_reason")}
                </TooltipContent>
              )}
            </Tooltip>
          </TooltipProvider>
          {/* The week's shopping list (D3); a cart icon on phones. */}
          <Button
            asChild
            variant="ghost"
            className="h-11 gap-2 px-3 max-sm:w-11 max-sm:px-0 md:pointer-fine:h-9"
          >
            <Link
              to="/shop"
              search={{ from: window.start, to: window.end }}
              data-testid="plan-shopping-list"
            >
              <ShoppingCart strokeWidth={1.5} aria-hidden="true" />
              <span className="max-sm:sr-only">
                {t("plan.toolbar.shopping_list")}
              </span>
            </Link>
          </Button>
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button
                variant="ghost"
                aria-label={t("plan.toolbar.more")}
                className="size-11 md:pointer-fine:size-9"
              >
                <MoreHorizontal strokeWidth={1.5} aria-hidden="true" />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent
              align="end"
              className="min-w-[230px] rounded-[12px] p-1.5"
            >
              {/* Phones: the header has one line, so the assistant sits
                  here. */}
              <DropdownMenuItem
                className="sm:hidden"
                disabled={!assistantEnabled}
                onSelect={onToggleAssistant}
              >
                <MessageSquareText strokeWidth={1.5} aria-hidden="true" />
                {t("assistant.title")}
              </DropdownMenuItem>
              {!readOnly && (
                <DropdownMenuItem
                  disabled={running}
                  onSelect={onRegenerateWeek}
                  data-tip={tip(
                    t("plan.review.regenerate_week"),
                    t("plan.week_menu.regenerate_tip")
                  )}
                >
                  <RefreshCw strokeWidth={1.5} aria-hidden="true" />
                  {t("plan.review.regenerate_week")}
                </DropdownMenuItem>
              )}
              {onReplan && (
                <DropdownMenuItem
                  disabled={running}
                  onSelect={onReplan}
                  data-tip={tip(
                    t("plan.replan.open"),
                    t("plan.week_menu.replan_tip")
                  )}
                >
                  <CalendarClock strokeWidth={1.5} aria-hidden="true" />
                  {t("plan.replan.open")}
                </DropdownMenuItem>
              )}
              <DropdownMenuItem disabled={readOnly} onSelect={onCopyWeek}>
                <CalendarRange strokeWidth={1.5} aria-hidden="true" />
                {t("plan.toolbar.copy_week")}
              </DropdownMenuItem>
              {onAddTheme && (
                <DropdownMenuItem
                  disabled={readOnly}
                  onSelect={onAddTheme}
                  data-tip={tip(
                    t("plan.week_menu.theme"),
                    t("plan.week_menu.theme_tip")
                  )}
                >
                  <Sparkles strokeWidth={1.5} aria-hidden="true" />
                  {t("plan.week_menu.theme")}
                </DropdownMenuItem>
              )}
              <DropdownMenuSeparator />
              <DropdownMenuItem
                variant="destructive"
                disabled={readOnly || stats.plates === 0}
                onSelect={onClear}
              >
                <Eraser strokeWidth={1.5} aria-hidden="true" />
                {t("plan.toolbar.clear")}
              </DropdownMenuItem>
              <DropdownMenuItem onSelect={onShortcuts}>
                <Keyboard strokeWidth={1.5} aria-hidden="true" />
                {t("plan.toolbar.shortcuts")}
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
      </div>

      {progress}
    </header>
  )
}
