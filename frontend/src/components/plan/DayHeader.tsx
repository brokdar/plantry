import { ArrowDown, ArrowUp, Info, TriangleAlert } from "lucide-react"
import { useState } from "react"
import { useTranslation } from "react-i18next"

import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover"
import type { Issue, VerdictFigure } from "@/lib/api/plan"
import type { BoardDay } from "@/lib/plan/board"
import { formatDate, formatNumber } from "@/lib/plan/format"
import { hintLine, hintText, isOpenHint } from "@/lib/plan/hints"
import { issueLine, issueText } from "@/lib/plan/issues"
import { calmOf, figureNumbers, figureOf, stateWord } from "@/lib/plan/verdict"
import { tip } from "@/lib/tip"
import { cn } from "@/lib/utils"

import { HintList } from "./HintList"
import { KeepIssue } from "./KeepIssue"
import { LightMark } from "./LightMark"
import { DayMenu, type DayAction } from "./MealActions"

/** The bar spans 140 % of the target; the mark sits at 100 %. */
const BAR_SPAN = 1.4

/**
 * A day's header above its column (plan redesign D9): day and date ("Heute"
 * in green for today) with the day menu; planned kcal against the day's
 * target, an amber arrow only when the server's verdict of the day
 * (`PlanDay.verdict`, the planner's own check) says its energy is off; a thin
 * neutral bar that turns amber with it; and the day's macros in grey. In-range
 * days stay quiet, and so does a day whose energy hint the user kept (a grey
 * arrow). A day under its energy minimum names the minimum in its tooltip,
 * kept or not. A day the check does not judge (a meal still open, nutrition data
 * missing) shows its numbers without a verdict. The header compares no number
 * itself. The numbers carry tooltips; on touch a tap opens the same text. A
 * broken rule of the day as a whole shows a warning mark that explains it,
 * a preference the day does not meet a smaller grey hint mark.
 */
export function DayHeader({
  day,
  slotNames,
  onAction,
  keepStart,
  noticed = false,
}: {
  day: BoardDay
  /** Names of the slots by id, for the skipped meals in the tooltip. */
  slotNames: Map<number, string>
  onAction?: (date: string, action: DayAction) => void
  /** The plan window's start: the day's broken rules can be kept and taken
   *  back. Absent on a read-only board. */
  keepStart?: string
  /** The open edit notice is about this day. */
  noticed?: boolean
}) {
  const { t, i18n } = useTranslation()
  const n = (v: number) => formatNumber(v, i18n)
  const planned = day.cells.some((c) => c.plate)
  const nutrition = day.nutrition
  const target = planned ? (nutrition?.target_kcal ?? null) : null
  // The day's energy and protein as the check judged them; undefined on a
  // day it does not judge.
  const kcal = figureOf(nutrition?.verdict, "kcal")
  const protein = figureOf(nutrition?.verdict, "protein")
  const off = kcal && kcal.state !== "ok" ? kcal : undefined
  const calm = calmOf(kcal)
  // The minimum of a day under it, from the rule the check broke.
  const floor = kcal?.hard
    ? day.issues.find((i) => i.code === kcal.code)?.params?.floor_kcal
    : undefined
  const label = formatDate(day.date, i18n, {
    weekday: "long",
    day: "numeric",
    month: "long",
  })
  const month = formatDate(day.date, i18n, { month: "short" })
  const skipped = day.cells
    .filter((c) => c.mode === "none")
    .map((c) => slotNames.get(c.slotId) ?? "")

  let kcalTip = ""
  let macroTip = ""
  if (nutrition && target) {
    const macros = nutrition.macros
    kcalTip = tip(
      t("plan.day.kcal_tip_title", { day: label, kcal: n(macros.kcal) }),
      skipped.length > 0
        ? t("plan.day.kcal_tip_target_skipped", {
            target: n(target),
            skipped: skipped.join(", "),
          })
        : t("plan.day.kcal_tip_target", { target: n(target) }),
      kcal
        ? t(`plan.day.kcal_tip_${kcal.state}`, {
            ...figureNumbers(kcal, i18n),
            pct: n(Math.abs((macros.kcal / target - 1) * 100)),
          })
        : t("plan.day.kcal_tip_unjudged"),
      typeof floor === "number" &&
        t("plan.day.kcal_tip_floor", { floor: n(floor) }),
      calm === "kept" && t("plan.kept.state")
    )
    macroTip = tip(
      t("plan.day.macro_tip_title", {
        day: formatDate(day.date, i18n, { weekday: "long" }),
      }),
      protein
        ? t("plan.day.macro_tip_protein", {
            ...figureNumbers(protein, i18n),
            fit: stateWord(protein, i18n),
          })
        : t("plan.day.macro_tip_protein_plain", { value: n(macros.protein) }),
      t("plan.day.macro_tip_carbs", { value: n(macros.carbs) }),
      t("plan.day.macro_tip_fat", { value: n(macros.fat) }),
      t("plan.day.macro_tip_week")
    )
  }

  return (
    <div
      role="columnheader"
      aria-label={label}
      data-testid="day-header"
      data-date={day.date}
      data-today={day.isToday ? "" : undefined}
      data-edit-notice={noticed ? "" : undefined}
      // The ring: the open edit notice is about this day.
      className="group/day relative flex snap-start flex-col gap-0.5 rounded-md px-0.5 pb-1 transition-shadow duration-200 ease-out data-edit-notice:ring-2 data-edit-notice:ring-warning data-edit-notice:ring-offset-2 data-edit-notice:ring-offset-ground motion-reduce:transition-none"
    >
      <div className="flex min-h-8 items-center gap-1.5">
        <span
          className={cn(
            "text-[15px] font-bold",
            day.isToday ? "text-accent" : "text-ink"
          )}
          aria-current={day.isToday ? "date" : undefined}
        >
          {day.weekdayShort} {day.dayNumber}.{" "}
          <small className="text-[13px] font-medium text-ink-muted">
            {day.isToday ? t("plan.day.today") : month}
          </small>
        </span>
        {day.light && <LightMark label={day.light} hearty={day.hearty} />}
        <DayIssues day={day} keepStart={keepStart} />
        <DayHints day={day} keepStart={keepStart} />
        {onAction && (
          <span className="ml-auto opacity-100 transition-opacity duration-150 group-focus-within/day:opacity-100 pointer-fine:opacity-0 pointer-fine:group-hover/day:opacity-100">
            <DayMenu
              label={`${day.weekday} ${day.dayNumber}`}
              canPlan={day.cells.some((c) => c.mode === "none")}
              onAction={(a) => onAction(day.date, a)}
            />
          </span>
        )}
      </div>
      {nutrition && target ? (
        <DayFigures kcalTip={kcalTip} macroTip={macroTip}>
          <span
            data-tip={kcalTip}
            data-testid="day-kcal"
            data-fit={kcal?.state ?? "unjudged"}
            data-calm={calm}
            className="flex items-center gap-0.5 text-[13px] text-ink-muted tabular-nums"
          >
            <b className="font-semibold text-ink">{n(nutrition.macros.kcal)}</b>
            &nbsp;/ {n(target)} kcal
            {off && <OffArrow figure={off} />}
          </span>
          <span
            aria-hidden="true"
            className="relative mt-1 h-1 rounded-full bg-panel-sunken"
          >
            <i
              className={cn(
                "absolute inset-y-0 left-0 rounded-full transition-[width] duration-200 ease-out",
                off && !calm ? "bg-warning" : "bg-ink/28"
              )}
              style={{
                width: `${Math.min((nutrition.macros.kcal / target / BAR_SPAN) * 100, 100)}%`,
              }}
            />
            <b
              className="absolute -inset-y-0.5 w-0.5 rounded-sm bg-ink/45"
              style={{ left: `${100 / BAR_SPAN}%` }}
            />
          </span>
          <span
            data-tip={macroTip}
            className="text-[12px] text-ink-muted tabular-nums"
          >
            {t("plan.day.macros", {
              protein: n(nutrition.macros.protein),
              carbs: n(nutrition.macros.carbs),
              fat: n(nutrition.macros.fat),
            })}
          </span>
        </DayFigures>
      ) : (
        <span className="text-[13px] text-ink-muted">
          {planned && nutrition
            ? t("plan.day.kcal_only", { kcal: n(nutrition.macros.kcal) })
            : " "}
        </span>
      )}
    </div>
  )
}

/**
 * The warning mark of a day that breaks a rule as a whole (too many cooking
 * times, kcal under the floor), with the rule in words: a tooltip under a
 * fine pointer, a popover that also offers to keep it or take that back
 * (`keepStart`), and the mark's accessible name. Once the user kept every
 * rule of the day the mark is grey and says so.
 */
function DayIssues({ day, keepStart }: { day: BoardDay; keepStart?: string }) {
  const { t, i18n } = useTranslation()
  const [open, setOpen] = useState(false)
  if (day.issues.length === 0) return null
  const kept = day.issues.every((issue) => issue.accepted)
  const title = t(kept ? "plan.kept.state" : "plan.tile.attention")
  const said = (issue: Issue, text: string) =>
    issue.accepted ? t("plan.kept.line", { text }) : text
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <button
          type="button"
          aria-label={day.issues
            .map((i) => said(i, issueLine(i, i18n)))
            .join(" ")}
          data-tip={tip(
            title,
            ...day.issues.map((i) =>
              kept ? issueText(i, i18n) : said(i, issueText(i, i18n))
            ),
            kept && t("plan.kept.tip")
          )}
          data-testid={kept ? "day-kept" : "day-warning"}
          // Nothing to do in the popover: a mouse has the tooltip.
          onClick={(e) => {
            if (
              !keepStart &&
              e.detail > 0 &&
              !matchMedia("(pointer: coarse)").matches
            ) {
              e.preventDefault()
            }
          }}
          // 24 px to see; on touch an invisible 44 px hit area around it.
          className={cn(
            "relative grid size-6 place-items-center rounded-md focus-visible:ring-2 focus-visible:ring-accent focus-visible:outline-none pointer-coarse:after:absolute pointer-coarse:after:-inset-2.5 pointer-coarse:after:content-['']",
            kept ? "text-ink-muted" : "text-warning"
          )}
        >
          <TriangleAlert className="size-4" strokeWidth={2} aria-hidden />
        </button>
      </PopoverTrigger>
      <PopoverContent
        className="w-72 text-small"
        data-testid="day-warning-popover"
      >
        {/* A kept rule says so on its own line, beside its way back. */}
        {!kept && <b className="mb-1 block">{title}</b>}
        <ul className="flex flex-col gap-3">
          {day.issues.map((issue, i) => {
            const id = `day-issue-${day.date}-${i}`
            return (
              <li key={id} className="flex flex-col items-start gap-1.5">
                <span id={id} className="text-ink-muted">
                  {issueText(issue, i18n)}
                </span>
                <KeepIssue start={keepStart} issue={issue} describedBy={id} />
              </li>
            )
          })}
        </ul>
      </PopoverContent>
    </Popover>
  )
}

/**
 * The hint mark of a day that misses a preference as a whole (its calories
 * outside the range, too little protein): grey and smaller than a warning,
 * one mark however many hints. The hints are its tooltip and accessible
 * name, and its popover offers to keep each or take that back. Once every
 * hint of the day is kept the mark is gone; the week summary lists them.
 */
function DayHints({ day, keepStart }: { day: BoardDay; keepStart?: string }) {
  const { t, i18n } = useTranslation()
  const [open, setOpen] = useState(false)
  const hints = day.hints.filter(isOpenHint)
  if (hints.length === 0) return null
  const title = t("plan.hint.title", { count: hints.length })
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <button
          type="button"
          aria-label={[
            title,
            ...hints.map((h) => hintLine(h, i18n, { weekday: "long" })),
          ].join(" ")}
          data-tip={tip(title, ...hints.map((h) => hintText(h, i18n)))}
          data-testid="day-hint"
          // Nothing to do in the popover: a mouse has the tooltip.
          onClick={(e) => {
            if (
              !keepStart &&
              e.detail > 0 &&
              !matchMedia("(pointer: coarse)").matches
            ) {
              e.preventDefault()
            }
          }}
          // 20 px to see; on touch an invisible 44 px hit area around it.
          className="relative grid size-5 place-items-center rounded-md text-ink-muted hover:text-ink focus-visible:ring-2 focus-visible:ring-accent focus-visible:outline-none pointer-coarse:after:absolute pointer-coarse:after:-inset-3 pointer-coarse:after:content-['']"
        >
          <Info className="size-3.5" strokeWidth={2} aria-hidden />
        </button>
      </PopoverTrigger>
      <PopoverContent
        className="w-72 text-small"
        data-testid="day-hint-popover"
      >
        <b className="mb-1 block">{title}</b>
        <HintList
          hints={day.hints.map((issue) => ({ issue, where: null }))}
          keepStart={keepStart}
          id={`day-hint-${day.date}`}
        />
      </PopoverContent>
    </Popover>
  )
}

/** The arrow of a figure that is off: amber while it needs a look, grey
 *  once the user kept it. Its name says which ("too little, kept on
 *  purpose"). */
function OffArrow({ figure }: { figure: VerdictFigure }) {
  const { i18n } = useTranslation()
  const Icon = figure.state === "low" ? ArrowDown : ArrowUp
  return (
    <span
      className={cn(
        "inline-flex",
        calmOf(figure) ? "text-ink-muted" : "text-warning"
      )}
      role="img"
      aria-label={stateWord(figure, i18n)}
    >
      <Icon className="size-3.5" strokeWidth={2} aria-hidden="true" />
    </span>
  )
}

/**
 * The day's figures. Fine pointers read their tooltips; on touch a tap opens
 * a small popover with the same text (D11).
 */
function DayFigures({
  kcalTip,
  macroTip,
  children,
}: {
  kcalTip: string
  macroTip: string
  children: React.ReactNode
}) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <button
          type="button"
          aria-label={t("plan.day.figures")}
          // A mouse click has the tooltips; touch and the keyboard open
          // the popover.
          onClick={(e) => {
            if (e.detail > 0 && !matchMedia("(pointer: coarse)").matches) {
              e.preventDefault()
            }
          }}
          className="flex flex-col items-stretch gap-0.5 rounded-md text-left focus-visible:ring-2 focus-visible:ring-accent focus-visible:outline-none"
        >
          {children}
        </button>
      </PopoverTrigger>
      <PopoverContent className="w-72 text-small" data-testid="day-popover">
        {[kcalTip, macroTip].map((text) => (
          <p key={text} className="mb-2 last:mb-0">
            {text.split("|").map((l, i) =>
              i === 0 ? (
                <b key={i} className="block">
                  {l}
                </b>
              ) : (
                <span key={i} className="block text-ink-muted">
                  {l}
                </span>
              )
            )}
          </p>
        ))}
      </PopoverContent>
    </Popover>
  )
}
