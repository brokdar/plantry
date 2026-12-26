import {
  ArrowDown,
  ArrowUp,
  ChevronDown,
  Clock,
  CookingPot,
  Info,
  Plus,
  Sparkles,
  type LucideIcon,
} from "lucide-react"
import { useEffect, useEffectEvent, useId, useState } from "react"
import { useTranslation } from "react-i18next"

import type { Plan } from "@/lib/api/plan"
import { todayISO } from "@/lib/dates"
import type { Board } from "@/lib/plan/board"
import { dayFit, fitOf, type Fit, type MacroKey } from "@/lib/plan/fit"
import { formatNumber } from "@/lib/plan/format"
import { isOpenHint } from "@/lib/plan/hints"
import { tip } from "@/lib/tip"
import { cn } from "@/lib/utils"

import { HintList } from "./HintList"

/** A hint button's tiles, or the assistant request it opens. */
type WeekHint =
  | { kind: "mark"; id: string; keys: string[] }
  | { kind: "ask"; id: string; text: string }

interface Figure {
  key: MacroKey
  value: number
  target: number
  fit: Fit
}

/**
 * The week summary card (plan redesign D10): a one-sentence verdict, the
 * average per day against the target (an amber arrow only when off), and
 * neutral hint buttons computed from the plan, each hidden at 0. Pointing at
 * a hint marks its tiles; "Eiweiß erhöhen" opens the assistant with that
 * request. Below them, folded, the soft hints about the week as a whole
 * (its averages, meat, fish, a dish too often) and every hint the user
 * kept, each with Keep or its way back.
 */
export function WeekSummary({
  plan,
  board,
  onMark,
  onAsk,
}: {
  plan: Plan
  board: Board
  /** The tiles to mark, or null to mark none. */
  onMark: (keys: string[] | null) => void
  /** Absent when the assistant is off. */
  onAsk?: (text: string) => void
}) {
  const { t, i18n } = useTranslation()
  const n = (v: number) => formatNumber(v, i18n)
  const today = todayISO()
  // A clicked hint keeps its tiles marked; pointing at another shows its
  // tiles meanwhile. The marks follow the hints as they are now: a hint
  // that is gone (its count reached 0) marks nothing.
  const [pinned, setPinned] = useState<string | null>(null)
  const [pointed, setPointed] = useState<string | null>(null)

  const fits = board.days.flatMap((d) =>
    d.nutrition && d.cells.some((c) => c.plate)
      ? [dayFit(d.nutrition, plan.targets)].filter((f) => f !== null)
      : []
  )
  const planned = fits.length
  const kcalOff = fits.filter((f) => f.fit.kcal !== "ok").length
  const proteinLow = fits.filter((f) => f.fit.protein === "low").length

  const figures: Figure[] = []
  if (planned > 0) {
    for (const key of ["kcal", "protein", "carbs", "fat"] as const) {
      const value = fits.reduce((s, f) => s + f.value[key], 0) / planned
      const target = fits.reduce((s, f) => s + f.target[key], 0) / planned
      figures.push({ key, value, target, fit: fitOf(key, value, target) })
    }
  }

  let verdict: string
  if (planned === 0) {
    verdict = plan.targets
      ? t("plan.week.verdict_empty")
      : t("plan.week.verdict_no_target")
  } else if (kcalOff === 0 && proteinLow === 0) {
    verdict = t("plan.week.verdict_fits")
  } else {
    verdict = [
      kcalOff === 0
        ? t("plan.week.verdict_kcal_ok")
        : t("plan.week.verdict_kcal_off", { count: kcalOff }),
      proteinLow > 0 &&
        t("plan.week.verdict_protein_low", { count: proteinLow, planned }),
    ]
      .filter(Boolean)
      .join(" ")
  }

  const cells = board.days.flatMap((d) => d.cells)
  const open = cells.filter(
    (c) => !c.plate && c.mode === "plan" && c.date >= today
  )
  const expiring = cells.filter((c) => c.eatToday)
  const cooks = cells.filter((c) => c.badge?.variant === "cook")
  const hints: (WeekHint & { icon: LucideIcon; label: string; tip: string })[] =
    []
  if (!board.readOnly && open.length > 0) {
    hints.push({
      kind: "mark",
      id: "open",
      keys: open.map((c) => c.key),
      icon: Plus,
      label: t("plan.week.hint_open", { count: open.length }),
      tip: tip(t("plan.week.hint_open_title"), t("plan.week.hint_open_tip")),
    })
  }
  if (expiring.length > 0) {
    hints.push({
      kind: "mark",
      id: "expiring",
      keys: expiring.map((c) => c.key),
      icon: Clock,
      label: t("plan.week.hint_expiring", { count: expiring.length }),
      tip: tip(
        t("plan.week.hint_expiring_title"),
        t("plan.week.hint_expiring_tip")
      ),
    })
  }
  if (cooks.length > 0) {
    hints.push({
      kind: "mark",
      id: "cook",
      keys: cooks.map((c) => c.key),
      icon: CookingPot,
      label: t("plan.week.hint_cook", { count: cooks.length }),
      tip: tip(t("plan.week.hint_cook_title"), t("plan.week.hint_cook_tip")),
    })
  }
  if (onAsk && !board.readOnly && planned > 0 && proteinLow * 2 >= planned) {
    hints.push({
      kind: "ask",
      id: "protein",
      text: t("plan.week.ask_protein"),
      icon: Sparkles,
      label: t("plan.week.hint_protein"),
      tip: tip(
        t("plan.week.hint_protein_title"),
        t("plan.week.hint_protein_tip")
      ),
    })
  }

  const markHint = (id: string | null) => {
    const h = hints.find((x) => x.id === id)
    return h?.kind === "mark" ? h : undefined
  }
  // A pinned hint that is gone is unpinned: it does not come back pressed.
  if (pinned !== null && !markHint(pinned)) setPinned(null)
  const marking = (markHint(pointed) ?? markHint(pinned))?.keys.join(",") ?? ""
  const report = useEffectEvent((keys: string) =>
    onMark(keys ? keys.split(",") : null)
  )
  useEffect(() => report(marking), [marking])

  return (
    <section
      aria-label={t("plan.week.label")}
      data-testid="week-summary"
      className="flex flex-wrap items-center gap-x-6 gap-y-2 rounded-[12px] border border-line bg-panel px-[18px] py-3.5"
    >
      <p
        data-testid="week-verdict"
        className="flex-[1_1_100%] text-[17px] leading-snug font-bold text-ink"
      >
        {verdict}
      </p>
      {figures.length > 0 && (
        <div className="flex flex-wrap gap-x-[18px] gap-y-1 text-[13.5px] text-ink-muted tabular-nums">
          <span>{t("plan.week.avg_per_day")}</span>
          {figures.map((f) => {
            const unit = f.key === "kcal" ? "kcal" : "g"
            const label = t(`plan.week.fig_${f.key}`)
            return (
              <span
                key={f.key}
                tabIndex={0}
                data-testid={`week-fig-${f.key}`}
                data-fit={f.fit}
                data-tip={tip(
                  t("plan.week.fig_tip_title", {
                    label,
                    value: n(f.value),
                    unit,
                  }),
                  t("plan.week.fig_tip_target", { target: n(f.target), unit }),
                  t(`plan.week.fig_tip_${f.fit}`)
                )}
                className="inline-flex items-center gap-0.5 rounded focus-visible:ring-2 focus-visible:ring-accent focus-visible:outline-none"
              >
                {label}&nbsp;
                <b className="font-semibold text-ink">{n(f.value)}</b>
                &nbsp;/ {n(f.target)} {unit}
                {f.fit !== "ok" && (
                  <span
                    role="img"
                    aria-label={t(`plan.day.fit_${f.fit}`)}
                    className="inline-flex text-warning"
                  >
                    {f.fit === "low" ? (
                      <ArrowDown className="size-3.5" strokeWidth={2} />
                    ) : (
                      <ArrowUp className="size-3.5" strokeWidth={2} />
                    )}
                  </span>
                )}
              </span>
            )
          })}
        </div>
      )}
      {hints.length > 0 && (
        <div className="ml-auto flex flex-wrap gap-1.5">
          {hints.map((h) => {
            const Icon = h.icon
            const pressed = h.kind === "mark" && pinned === h.id
            return (
              <button
                key={h.id}
                type="button"
                data-testid={`week-hint-${h.id}`}
                data-tip={h.tip}
                aria-pressed={h.kind === "mark" ? pressed : undefined}
                onPointerEnter={() => h.kind === "mark" && setPointed(h.id)}
                onPointerLeave={() => setPointed(null)}
                onClick={() => {
                  if (h.kind === "ask") {
                    onAsk?.(h.text)
                    return
                  }
                  setPinned(pressed ? null : h.id)
                  // Unpinning clears the marks at once, pointer or not.
                  setPointed(null)
                }}
                className={cn(
                  "inline-flex min-h-[30px] items-center gap-1.5 rounded-full border border-line bg-panel px-2.5 text-[13px] font-medium text-ink-muted transition-colors duration-150 ease-out",
                  "hover:bg-panel-sunken hover:text-ink focus-visible:ring-2 focus-visible:ring-accent focus-visible:outline-none active:bg-line",
                  "pointer-coarse:min-h-11",
                  pressed &&
                    "border-ink bg-ink text-ground hover:bg-ink hover:text-ground"
                )}
              >
                <Icon
                  className="size-4"
                  strokeWidth={1.75}
                  aria-hidden="true"
                />
                {h.label}
              </button>
            )
          })}
        </div>
      )}
      <WeekHints board={board} />
    </section>
  )
}

/**
 * The week's hints behind one quiet line ("3 hints for the week, 1 kept
 * hint"): closed until asked for, so a week with several stays calm.
 */
function WeekHints({ board }: { board: Board }) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const id = useId()
  const hints = board.weekHints
  if (hints.length === 0) return null
  const openCount = hints.filter((h) => isOpenHint(h.issue)).length
  const keptCount = hints.length - openCount
  const parts = [
    openCount > 0 && t("plan.hint.week", { count: openCount }),
    keptCount > 0 && t("plan.hint.kept", { count: keptCount }),
  ].filter((p) => p !== false)
  return (
    <div className="flex flex-[1_1_100%] flex-col items-start gap-2 text-small">
      <button
        type="button"
        aria-expanded={open}
        aria-controls={id}
        data-testid="soft-hints"
        onClick={() => setOpen(!open)}
        className="-mx-1 inline-flex min-h-[30px] items-center gap-1.5 rounded-md px-1 text-[13px] font-medium text-ink-muted transition-colors duration-150 ease-out hover:text-ink focus-visible:ring-2 focus-visible:ring-accent focus-visible:outline-none pointer-coarse:min-h-11"
      >
        <Info className="size-4" strokeWidth={1.75} aria-hidden="true" />
        {parts.join(", ")}
        <ChevronDown
          className={cn(
            "size-4 transition-transform duration-150 ease-out motion-reduce:transition-none",
            open && "rotate-180"
          )}
          strokeWidth={1.75}
          aria-hidden="true"
        />
      </button>
      {open && (
        <div
          id={id}
          role="region"
          aria-label={t("plan.hint.list")}
          data-testid="soft-hint-list"
          className="max-w-[70ch]"
        >
          <HintList
            hints={hints}
            keepStart={board.readOnly ? undefined : board.start}
            id={`${id}-hint`}
          />
        </div>
      )}
    </div>
  )
}
