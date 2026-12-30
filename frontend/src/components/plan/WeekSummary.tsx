import {
  ArrowDown,
  ArrowUp,
  ChevronDown,
  CookingPot,
  Hourglass,
  Info,
  Lightbulb,
  NotebookText,
  Plus,
  type LucideIcon,
} from "lucide-react"
import {
  useEffect,
  useEffectEvent,
  useId,
  useRef,
  useState,
  type ReactNode,
} from "react"
import { useTranslation } from "react-i18next"

import type { Plan, PlannerNote } from "@/lib/api/plan"
import { todayISO } from "@/lib/dates"
import type { Board } from "@/lib/plan/board"
import { formatAmount } from "@/lib/plan/format"
import { isOpenHint } from "@/lib/plan/hints"
import {
  calmOf,
  figureNumbers,
  stateWord,
  weekSentence,
} from "@/lib/plan/verdict"
import type { DescribeAlsoChanged } from "@/lib/queries/meal"
import { tip } from "@/lib/tip"
import { cn } from "@/lib/utils"

import { HintList } from "./HintList"
import { WeekHelp } from "./WeekHelp"

/** A hint button's tiles, or the list of what helps it opens. */
type WeekHint =
  | { kind: "mark"; id: string; keys: string[] }
  | { kind: "help"; id: string }

/**
 * The week summary card (plan redesign D10): a one-sentence verdict, the
 * average per day against the target (an arrow only when off: amber, or grey
 * for a near miss and for what the user kept), and neutral hint buttons
 * computed from the plan, each hidden at 0. Sentence, figures and arrows
 * render the server's verdict (`plan.verdict`, the planner's own check);
 * nothing here compares a number with a target. Pointing at
 * a hint marks its tiles; "Was hilft?", on a week that is off or not judged,
 * opens what the server found that helps (`WeekHelp`). Below them, folded, the soft hints about the week as a whole
 * (its averages, meat, fish, a dish too often) and every hint the user
 * kept, each with Keep or its way back, and what the planner noted when it
 * planned the week.
 */
export function WeekSummary({
  plan,
  board,
  followed,
  freezing,
  running,
  describe,
  onMark,
}: {
  plan: Plan
  board: Board
  /** The run the board was opened with (`?run=`). */
  followed?: number
  /** `plan.freezing_enabled`: freezing is among the ways out. */
  freezing: boolean
  /** The planner is planning this week: nothing to apply to it now. */
  running?: boolean
  /** Words for what else an applied change did (its toast). */
  describe?: DescribeAlsoChanged
  /** The tiles to mark, or null to mark none. */
  onMark: (keys: string[] | null) => void
}) {
  const { t, i18n } = useTranslation()
  const today = todayISO()
  // A clicked hint keeps its tiles marked; pointing at another shows its
  // tiles meanwhile. The marks follow the hints as they are now: a hint
  // that is gone (its count reached 0) marks nothing.
  const [pinned, setPinned] = useState<string | null>(null)
  const [pointed, setPointed] = useState<string | null>(null)
  const [helpOpen, setHelpOpen] = useState(false)
  const helpId = useId()
  // The meal of the way pointed at.
  const [wayCell, setWayCell] = useState<string | null>(null)
  const section = useRef<HTMLElement>(null)
  const sentenceRef = useRef<HTMLParagraphElement>(null)
  const note = plan.planner_note
  // The newest note that is no news here: the one the board opened on, unless
  // it opened to show that run.
  const [known] = useState(note && note.run_id !== followed ? note.run_id : 0)
  // How the user left the note of a run: it stays so when the note goes and
  // comes back (the week cleared, then Undo).
  const [toggled, setToggled] = useState<{ run: number; open: boolean }>()

  const cells = board.days.flatMap((d) => d.cells)
  const verdict = plan.verdict
  const figures = verdict?.figures ?? []
  const planned = cells.some((c) => c.plate)
  const sentence = weekSentence(verdict, planned, i18n)
  const helpable =
    !board.readOnly &&
    !running &&
    planned &&
    (verdict?.state === "off" || verdict?.state === "unjudged")
  // A week that fits again closes the list: it is asked only on a tap.
  if (helpOpen && !helpable) setHelpOpen(false)
  const open = cells.filter(
    (c) => !c.plate && c.mode === "plan" && c.date >= today
  )
  // Batches with portions no meal eats that are good no longer than this week:
  // what still keeps after it is for the next one, and what is past its day
  // nobody can save any more (so a past week shows none).
  const spoiling = plan.sessions.filter(
    (s) =>
      s.spare_unfrozen > 0 &&
      s.use_by >= plan.window.today &&
      s.use_by <= plan.window.end
  )
  // How often the week cooks, as the cooking limit counts it: a meal made
  // without heat (muesli) is prepared, not cooked.
  const cooks = cells.filter(
    (c) => c.badge?.variant === "cook" && !c.badge.noHeat
  )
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
  if (spoiling.length > 0) {
    const count = spoiling.reduce((sum, s) => sum + s.spare_unfrozen, 0)
    hints.push({
      kind: "mark",
      id: "spoil",
      // The meal a batch is cooked with (from its links: `cookOf` leaves out
      // routines), where its portions are changed. Without one here (cooked
      // the week before, or ahead of its first meal) the meals it feeds, and
      // for a batch that feeds none any more the place it was cooked at.
      keys: spoiling.flatMap((s) => {
        const meals = cells.filter((c) => c.sessionIds.includes(s.id))
        const cook = meals.filter((c) =>
          s.links.some((l) => l.kind === "fresh" && l.plate_id === c.plate?.id)
        )
        if (meals.length === 0) return [`${s.cook_date}|${s.cook_slot_id}`]
        return (cook.length > 0 ? cook : meals).map((c) => c.key)
      }),
      icon: Hourglass,
      label: t("plan.week.hint_spoil", {
        count,
        amount: formatAmount(count, i18n),
      }),
      tip: tip(
        t("plan.week.hint_spoil_title"),
        t(
          freezing && spoiling.some((s) => s.freezable === true)
            ? "plan.week.hint_spoil_tip_freeze"
            : "plan.week.hint_spoil_tip"
        )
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
  if (helpable) {
    hints.push({
      kind: "help",
      id: "help",
      icon: Lightbulb,
      label: t("plan.week.hint_help"),
      tip: tip(t("plan.week.hint_help"), t("plan.week.hint_help_tip")),
    })
  }

  const markHint = (id: string | null) => {
    const h = hints.find((x) => x.id === id)
    return h?.kind === "mark" ? h : undefined
  }
  // A pinned hint that is gone is unpinned: it does not come back pressed.
  if (pinned !== null && !markHint(pinned)) setPinned(null)
  const marking =
    wayCell ?? (markHint(pointed) ?? markHint(pinned))?.keys.join(",") ?? ""
  const report = useEffectEvent((keys: string) =>
    onMark(keys ? keys.split(",") : null)
  )
  useEffect(() => report(marking), [marking])

  /** The row that was used is gone: the focus goes to the week's sentence,
   *  unless the user has moved on. */
  function focusSentence() {
    const active = document.activeElement
    if (active === document.body || section.current?.contains(active)) {
      sentenceRef.current?.focus({ preventScroll: true })
    }
  }

  return (
    <section
      ref={section}
      aria-label={t("plan.week.label")}
      data-testid="week-summary"
      className="flex flex-wrap items-center gap-x-6 gap-y-2 rounded-[12px] border border-line bg-panel px-[18px] py-3.5"
    >
      <p
        ref={sentenceRef}
        tabIndex={-1}
        data-testid="week-verdict"
        className="flex-[1_1_100%] text-[17px] leading-snug font-bold text-ink outline-none"
      >
        {sentence}
      </p>
      {figures.length > 0 && (
        <div className="flex flex-wrap gap-x-[18px] gap-y-1 text-[13.5px] text-ink-muted tabular-nums">
          <span>{t("plan.week.avg_per_day")}</span>
          {figures.map((f) => {
            const label = t(`plan.week.fig_${f.quantity}`)
            const nums = figureNumbers(f, i18n)
            const calm = calmOf(f)
            const word = stateWord(f, i18n)
            return (
              <span
                key={f.quantity}
                tabIndex={0}
                data-testid={`week-fig-${f.quantity}`}
                data-fit={f.state}
                data-calm={calm}
                data-tip={tip(
                  t(`plan.week.fig_tip_title_${f.unit}`, { label, ...nums }),
                  t(`plan.week.fig_tip_range_${f.quantity}`, nums),
                  word.charAt(0).toLocaleUpperCase(i18n.language) +
                    word.slice(1) +
                    "."
                )}
                className="inline-flex items-center gap-0.5 rounded focus-visible:ring-2 focus-visible:ring-accent focus-visible:outline-none"
              >
                {label}&nbsp;
                <b className="font-semibold text-ink">{nums.value}</b>
                &nbsp;/{" "}
                {f.unit === "pct"
                  ? t("plan.week.fig_share", nums)
                  : `${nums.target} ${t(`units.${f.unit}`)}`}
                {f.state !== "ok" && (
                  <span
                    role="img"
                    aria-label={word}
                    className={cn(
                      "inline-flex",
                      calm ? "text-ink-muted" : "text-warning"
                    )}
                  >
                    {f.state === "low" ? (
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
            const pressed = h.kind === "mark" ? pinned === h.id : helpOpen
            return (
              <button
                key={h.id}
                type="button"
                data-testid={`week-hint-${h.id}`}
                data-tip={h.tip}
                aria-pressed={h.kind === "mark" ? pressed : undefined}
                aria-expanded={h.kind === "help" ? pressed : undefined}
                aria-controls={h.kind === "help" ? helpId : undefined}
                onPointerEnter={() => h.kind === "mark" && setPointed(h.id)}
                onPointerLeave={() => setPointed(null)}
                onClick={() => {
                  if (h.kind === "help") {
                    setHelpOpen(!pressed)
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
      {helpOpen && helpable && (
        <WeekHelp
          id={helpId}
          plan={plan}
          describe={describe}
          onPoint={setWayCell}
          onApplied={focusSentence}
        />
      )}
      <WeekHints board={board} />
      {note && (
        <WeekNote
          note={note}
          fresh={note.wish_lines > 0 && note.run_id > known}
          toggled={toggled?.run === note.run_id ? toggled.open : undefined}
          onToggle={(open) => setToggled({ run: note.run_id, open })}
        />
      )}
    </section>
  )
}

/** One quiet line of the card that opens to what it names. */
function Foldout({
  id,
  icon: Icon,
  label,
  region = label,
  testId,
  listTestId,
  open,
  onToggle,
  children,
}: {
  id: string
  icon: LucideIcon
  label: string
  /** The accessible name of the opened part, where the label is no name. */
  region?: string
  testId: string
  listTestId: string
  open: boolean
  onToggle: () => void
  children: ReactNode
}) {
  return (
    <div className="flex flex-[1_1_100%] flex-col items-start gap-2 text-small">
      <button
        type="button"
        aria-expanded={open}
        aria-controls={id}
        data-testid={testId}
        onClick={onToggle}
        className="-mx-1 inline-flex min-h-[30px] items-center gap-1.5 rounded-md px-1 text-[13px] font-medium text-ink-muted transition-colors duration-150 ease-out hover:text-ink focus-visible:ring-2 focus-visible:ring-accent focus-visible:outline-none pointer-coarse:min-h-11"
      >
        <Icon className="size-4" strokeWidth={1.75} aria-hidden="true" />
        {label}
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
          aria-label={region}
          data-testid={listTestId}
          tabIndex={-1}
          className="max-w-[70ch] outline-none"
        >
          {children}
        </div>
      )}
    </div>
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
    <Foldout
      id={id}
      icon={Info}
      label={parts.join(", ")}
      region={t("plan.hint.list")}
      testId="soft-hints"
      listTestId="soft-hint-list"
      open={open}
      onToggle={() => setOpen(!open)}
    >
      <HintList
        hints={hints}
        keepStart={board.readOnly ? undefined : board.start}
        id={`${id}-hint`}
      />
    </Foldout>
  )
}

/**
 * What the planner noted when it planned the week, with the day it did: the
 * plan may have been edited since. `fresh`, a run with a wish just now, opens
 * it once, so a wish read wrong is seen where the plan is; with the lines about
 * the wish only, as all of them push the plan far down on a phone. `toggled` is
 * how the user left it.
 */
function WeekNote({
  note,
  fresh,
  toggled,
  onToggle,
}: {
  note: PlannerNote
  fresh: boolean
  toggled?: boolean
  onToggle: (open: boolean) => void
}) {
  const { t, i18n } = useTranslation()
  const open = toggled ?? fresh
  const lines = toggled ? note.lines : note.lines.slice(0, note.wish_lines)
  const more = note.lines.length - lines.length
  const date = new Intl.DateTimeFormat(i18n.language, {
    day: "numeric",
    month: "long",
  }).format(new Date(note.planned_at))
  return (
    <Foldout
      id={useId()}
      icon={NotebookText}
      label={t("plan.week.note")}
      testId="week-note"
      listTestId="week-note-list"
      open={open}
      onToggle={() => onToggle(!open)}
    >
      <p className="mb-1.5 text-ink-muted">
        {t("plan.week.note_date", { date })}
      </p>
      <ul className="flex flex-col gap-1.5 wrap-anywhere text-ink">
        {lines.map((line, i) => (
          <li key={i}>{line}</li>
        ))}
      </ul>
      {more > 0 && (
        <button
          type="button"
          onClick={(e) => {
            // The button goes: the focus stays with the note.
            e.currentTarget.parentElement?.focus()
            onToggle(true)
          }}
          className="-mx-1 mt-1.5 inline-flex min-h-[30px] items-center rounded-md px-1 text-[13px] font-medium text-ink-muted transition-colors duration-150 ease-out hover:text-ink focus-visible:ring-2 focus-visible:ring-accent focus-visible:outline-none pointer-coarse:min-h-11"
        >
          {t("plan.hint.more", { n: more })}
        </button>
      )}
    </Foldout>
  )
}
