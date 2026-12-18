import { X } from "lucide-react"
import type { ReactNode } from "react"
import { useTranslation } from "react-i18next"

import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from "@/components/ui/dialog"
import { cn } from "@/lib/utils"

/**
 * The plan's overlay frame (plan redesign D14, D15, D3): a centred panel over
 * the board, up to 960 px wide; on a phone a full-height sheet from the
 * bottom. One close button top right; Escape and the scrim close it, and
 * focus returns to what opened it.
 */
export function PlanOverlay({
  open,
  onOpenChange,
  title,
  description,
  hideTitle = false,
  children,
  className,
  testId,
  onCloseAutoFocus,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  title: string
  /** Read to screen readers; shown when not hidden by the content. */
  description?: string
  /** The content renders its own heading (the detail overlay). */
  hideTitle?: boolean
  children: ReactNode
  className?: string
  testId?: string
  onCloseAutoFocus?: (e: Event) => void
}) {
  const { t } = useTranslation()
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        showCloseButton={false}
        data-testid={testId}
        onCloseAutoFocus={onCloseAutoFocus}
        className={cn(
          "flex max-h-[92dvh] w-[min(960px,calc(100vw-2rem))] max-w-none flex-col gap-0 overflow-hidden rounded-[16px] bg-panel p-0 text-ink ring-0 sm:max-w-none",
          // Phones: a full-height sheet from the bottom.
          "max-sm:top-auto max-sm:bottom-0 max-sm:left-0 max-sm:h-[94dvh] max-sm:max-h-[94dvh] max-sm:w-full max-sm:translate-x-0 max-sm:translate-y-0 max-sm:rounded-b-none max-sm:data-open:zoom-in-100 max-sm:data-open:slide-in-from-bottom-8",
          "duration-200 ease-out motion-reduce:data-open:zoom-in-100",
          className
        )}
      >
        <DialogTitle className={cn(hideTitle && "sr-only")}>
          {!hideTitle && (
            <span className="block px-6 pt-6 pr-16 text-[22px] leading-tight font-bold text-ink max-sm:px-4 max-sm:pt-5 max-sm:text-[19px]">
              {title}
            </span>
          )}
          {hideTitle && title}
        </DialogTitle>
        <DialogDescription
          className={cn(
            "px-6 pt-2 text-[14px] text-ink-muted max-sm:px-4",
            (hideTitle || !description) && "sr-only"
          )}
        >
          {description ?? title}
        </DialogDescription>
        <DialogClose asChild>
          <button
            type="button"
            aria-label={t("common.close")}
            data-testid="overlay-close"
            className="absolute top-4 right-4 z-10 grid size-9 place-items-center rounded-full bg-panel/94 text-ink shadow-sm hover:bg-panel-sunken focus-visible:ring-2 focus-visible:ring-accent focus-visible:outline-none pointer-coarse:size-11"
          >
            <X className="size-[18px]" strokeWidth={2} aria-hidden />
          </button>
        </DialogClose>
        {children}
      </DialogContent>
    </Dialog>
  )
}
