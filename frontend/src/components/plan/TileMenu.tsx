import {
  Ban,
  Bookmark,
  Building2,
  CalendarPlus,
  Copy,
  CookingPot,
  Eye,
  Heart,
  Lock,
  LockOpen,
  MapPin,
  MoreHorizontal,
  MoveRight,
  Plus,
  Repeat,
  Sparkles,
  ThumbsDown,
  ThumbsUp,
  Trash2,
  type LucideIcon,
} from "lucide-react"
import { Fragment } from "react"
import { useTranslation } from "react-i18next"

import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { todayISO } from "@/lib/dates"
import type { BoardCell } from "@/lib/plan/board"
import { tip } from "@/lib/tip"
import { cn } from "@/lib/utils"

import { usePlanCommands, type TileCommand } from "./plan-commands"
import { useTileActions } from "./use-tile-actions"

interface Item {
  icon: LucideIcon
  label: string
  run: () => void
  tip?: string
  danger?: boolean
  testId: string
}

/**
 * The tile's ⋯ menu (plan redesign D13), top right on the photo: every
 * action on a meal, an empty slot or a slot without a meal. Shows on hover
 * and focus with a fine pointer, always on touch.
 */
export function TileMenu({
  cell,
  readOnly,
  where,
  open,
  onOpenChange,
}: {
  cell: BoardCell
  readOnly: boolean
  /** "Di Abendessen": the menu's name. */
  where: string
  /** The tile opens it from the keyboard too (Shift+F10, Menu key). */
  open?: boolean
  onOpenChange?: (open: boolean) => void
}) {
  const { t } = useTranslation()
  const commands = usePlanCommands()
  const actions = useTileActions()
  if (!commands) return null
  const run = (c: TileCommand) => () => commands.run(cell, c)
  const item = (
    testId: string,
    icon: LucideIcon,
    label: string,
    command: TileCommand,
    extra: Partial<Item> = {}
  ): Item => ({ testId, icon, label, run: run(command), ...extra })

  const groups: Item[][] = []
  const plate = cell.plate
  if (plate) {
    const rateable = cell.date <= todayISO()
    const feedback: Item[] = []
    if (cell.mainFoodId !== null) {
      feedback.push({
        testId: "menu-fav",
        icon: Heart,
        label: t(cell.favorite ? "plan.menu.fav_remove" : "plan.menu.fav_add"),
        tip: tip(t("plan.tile.fav"), t("plan.menu.fav_tip")),
        run: () => actions.setFavorite(cell.mainFoodId!, !cell.favorite),
      })
    }
    if (rateable) {
      for (const status of ["loved", "disliked"] as const) {
        const set = cell.rating === status
        feedback.push({
          testId: `menu-rate-${status}`,
          icon: status === "loved" ? ThumbsUp : ThumbsDown,
          label: t(`plan.menu.${status}${set ? "_undo" : ""}`),
          tip: tip(
            t(`plan.tile.rate_${status}`),
            t(`plan.tile.rate_${status}_tip`)
          ),
          run: () => actions.rate(plate.id, status, cell.rating ?? null),
        })
      }
    }
    if (readOnly) {
      groups.push([item("menu-detail", Eye, t("plan.menu.detail"), "detail")])
      groups.push(feedback)
    } else {
      groups.push([
        item("menu-detail", Eye, t("plan.menu.detail"), "detail"),
        item("menu-replace", Repeat, t("plan.menu.replace"), "replace"),
        item("menu-side", Plus, t("plan.menu.side"), "side"),
        ...(commands.canAsk
          ? [item("menu-ask", Sparkles, t("plan.menu.ask"), "ask")]
          : []),
      ])
      groups.push(feedback)
      const pinned = cell.state === "confirmed"
      groups.push([
        item("menu-move", MoveRight, t("plan.menu.move"), "move"),
        item("menu-copy", Copy, t("plan.menu.copy"), "copy"),
        item(
          "menu-pin",
          pinned ? LockOpen : Lock,
          t(pinned ? "plan.review.unpin" : "plan.review.pin"),
          "pin",
          { tip: tip(t("plan.tile.pinned"), t("plan.tile.pinned_tip")) }
        ),
        item("menu-routine", Bookmark, t("plan.menu.routine_save"), "routine", {
          tip: tip(t("plan.menu.routine_save"), t("plan.menu.routine_tip")),
        }),
      ])
      groups.push([
        item("menu-none", Ban, t("plan.menu.none"), "none", {
          tip: tip(t("plan.menu.none"), t("plan.menu.none_tip")),
        }),
        item("menu-out", MapPin, t("plan.menu.out"), "out", {
          tip: tip(t("plan.menu.out"), t("plan.menu.out_tip")),
        }),
      ])
      groups.push([
        item("menu-remove", Trash2, t("plan.menu.remove"), "remove", {
          danger: true,
        }),
      ])
    }
  } else if (!readOnly) {
    groups.push([
      item("menu-choose", Plus, t("plan.menu.choose"), "choose"),
      item("menu-leftover", CookingPot, t("plan.menu.leftover"), "leftover"),
      item(
        "menu-use-routine",
        Building2,
        t("plan.menu.use_routine"),
        "use_routine"
      ),
      ...(commands.canAsk
        ? [item("menu-fill", Sparkles, t("plan.menu.fill"), "ask")]
        : []),
    ])
    if (cell.mode === "plan") {
      groups.push([
        item("menu-none", Ban, t("plan.menu.none"), "none", {
          tip: tip(t("plan.menu.none"), t("plan.menu.none_tip")),
        }),
        item("menu-out", MapPin, t("plan.menu.out"), "out", {
          tip: tip(t("plan.menu.out"), t("plan.menu.out_tip")),
        }),
      ])
    } else {
      groups.push([
        item(
          "menu-plan-again",
          CalendarPlus,
          t("plan.menu.plan_again"),
          "plan_again"
        ),
        item("menu-note", Eye, t("plan.menu.note"), "detail"),
      ])
    }
  }
  const shown = groups.filter((g) => g.length > 0)
  if (shown.length === 0) return null

  return (
    <DropdownMenu modal={false} open={open} onOpenChange={onOpenChange}>
      <DropdownMenuTrigger asChild>
        <button
          type="button"
          aria-label={t("plan.menu.label", { cell: where })}
          data-testid="tile-menu"
          data-tip={tip(t("plan.menu.tip_title"), t("plan.menu.tip"))}
          className={cn(
            "absolute top-2 right-2 z-[3] grid size-7 place-items-center rounded-full bg-white/94 text-[#18201b] shadow-sm transition-opacity duration-150 ease-out",
            "hover:bg-white focus-visible:ring-2 focus-visible:ring-accent focus-visible:outline-none data-[state=open]:opacity-100",
            // Hover devices: on hover and focus; touch: always (no hover).
            "pointer-fine:opacity-0 pointer-fine:group-focus-within/tile:opacity-100 pointer-fine:group-hover/tile:opacity-100",
            "pointer-coarse:size-9",
            // Without a photo the button sits on the panel.
            !plate && "bg-panel-sunken text-ink-muted"
          )}
        >
          <MoreHorizontal className="size-4" strokeWidth={2} aria-hidden />
        </button>
      </DropdownMenuTrigger>
      <DropdownMenuContent
        align="end"
        className="min-w-[230px] rounded-[12px] p-1.5"
        data-testid="tile-menu-content"
        aria-label={t("plan.menu.label", { cell: where })}
        onCloseAutoFocus={(e) => {
          // Focus goes back to the tile, not the ⋯ button (§3). An overlay
          // the command opened gives it back when it closes.
          e.preventDefault()
          if (document.querySelector('[role="dialog"]')) return
          document
            .querySelector<HTMLElement>(
              `[data-cell-key="${cell.key}"] [data-cell-focus]`
            )
            ?.focus()
        }}
      >
        {shown.map((g, i) => (
          <Fragment key={i}>
            {i > 0 && <DropdownMenuSeparator />}
            {g.map((it) => (
              <DropdownMenuItem
                key={it.testId}
                data-testid={it.testId}
                data-tip={it.tip}
                variant={it.danger ? "destructive" : "default"}
                onSelect={it.run}
                className="min-h-10 gap-2.5 px-2.5 text-[14px] pointer-coarse:min-h-11"
              >
                <it.icon strokeWidth={1.75} aria-hidden />
                {it.label}
              </DropdownMenuItem>
            ))}
          </Fragment>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
