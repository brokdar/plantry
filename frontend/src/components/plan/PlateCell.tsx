import { TipMark } from "@/components/tips/Tips"
import { useDndContext, useDraggable, useDroppable } from "@dnd-kit/core"
import {
  Ban,
  Building2,
  Clock,
  CookingPot,
  Heart,
  Info,
  Sparkles,
  Lock,
  Plus,
  ThumbsDown,
  ThumbsUp,
  TriangleAlert,
  UtensilsCrossed,
  type LucideIcon,
} from "lucide-react"
import { useEffect, useRef, useState } from "react"
import { useTranslation } from "react-i18next"

import {
  useBatchCell,
  useBatchHighlight,
} from "@/components/batch/batch-highlight"
import type { PlateFeedbackStatus } from "@/lib/api/feedback"
import { cellInChange } from "@/lib/assistant/pulse"
import { todayISO } from "@/lib/dates"
import { imageURL } from "@/lib/image-url"
import {
  isKept,
  isOpen,
  type BoardCell,
  type CellBadge,
  type ChangedMark,
} from "@/lib/plan/board"
import { formatAmount, weekdayShort } from "@/lib/plan/format"
import { hintText, isOpenHint } from "@/lib/plan/hints"
import { isCookLimit, issueText } from "@/lib/plan/issues"
import { BATCH_CLASSES, BATCH_HIGHLIGHT_CLASS } from "@/lib/plan/batch-colours"
import {
  assistantStream,
  useLastChange,
  usePulseSeq,
} from "@/lib/stores/assistant-stream"
import { tip } from "@/lib/tip"
import { cn } from "@/lib/utils"

import { useTileMotion } from "./use-tile-motion"
import { TileMenu } from "./TileMenu"
import { useTileActions } from "./use-tile-actions"
import { useTwoRows } from "./use-two-rows"

interface PlateCellProps {
  cell: BoardCell
  /** The slot's name: a chip on the photo where the row label is hidden
   *  (phones, D21). */
  slotName: string
  /** Past windows: no adding, no dragging, no dropping. */
  readOnly: boolean
  /** Drag and drop is on. */
  dnd: boolean
  onOpen: (cell: BoardCell) => void
  /** "row-col" for keyboard navigation. */
  pos?: string
  /** Roving tabindex: whether this cell is the grid's tab stop. */
  tabStop?: boolean
  onFocusCell?: (key: string) => void
  /** The day's kcal target per eater, for the share in the kcal tooltip. */
  dayTargetKcal?: number | null
  /** A week hint marks this tile (D10). */
  marked?: boolean
  /** The open edit notice is about this meal. */
  noticed?: boolean
}

/** Every tile has this size in every state, so nothing moves when the plan
 *  changes (D6). The photo takes the top 108 px. */
const TILE = "h-[236px]"

/**
 * One board tile (plan redesign D6, D7): a photo with the batch badge, the
 * quick pill and the slot chip, then the dish name (2 lines), the sides
 * (1 line) and a bottom row of three fixed zones: kcal, macros and the
 * markers (eat today, pinned, rating). Empty, no-plate and routine cells use
 * the same size. The whole tile opens the cell; it drags with `dnd` and
 * takes drops.
 */
export function PlateCell({
  cell,
  slotName,
  readOnly,
  dnd,
  onOpen,
  pos,
  tabStop,
  onFocusCell,
  dayTargetKcal,
  marked = false,
  noticed = false,
}: PlateCellProps) {
  const { i18n } = useTranslation()
  const batch = useBatchCell(cell.sessionIds, cell.cookOf)
  const { highlight } = useBatchHighlight()
  // Pointing at or focusing a tile brings its batch forward (D8).
  // While a tile is dragged its batch stays highlighted (D17).
  const { active } = useDndContext()
  const pointAtBatch = () => {
    if (active) return
    if (cell.badge) highlight(cell.badge.sessionId, cell.badge.colour)
  }
  // The cell the assistant's last change touched pulses once.
  const pulse = cellInChange(cell, useLastChange())
  // A chip in the panel replays the pulse on its cell: the attribute is
  // reset by hand, since the animation only restarts on a new attribute.
  const chipSeq = usePulseSeq(cell.key)
  const root = useRef<HTMLDivElement | null>(null)
  useEffect(() => {
    const el = root.current
    if (chipSeq === null || !el) return
    el.removeAttribute("data-pulse")
    void el.offsetWidth
    el.setAttribute("data-pulse", "")
    // Played: a remount (week change, layout switch) must not replay it.
    assistantStream.clearPulse(chipSeq)
  }, [chipSeq])
  useTileMotion(
    root,
    cell.plate?.id ?? null,
    `${cell.plate?.id ?? cell.mode}:${cell.mainName}:${cell.sideText}`
  )
  const editable = dnd && !readOnly
  const { setNodeRef: setDropNode, isOver } = useDroppable({
    id: `cell:${cell.key}`,
    data: { cell },
    disabled: !editable,
  })
  const draggable = editable && !!cell.plate
  const {
    setNodeRef: setDragNode,
    listeners,
    isDragging,
  } = useDraggable({
    id: `plate:${cell.key}`,
    data: { cell },
    disabled: !draggable,
  })

  const meal = cell.plate !== null
  const where = `${weekdayShort(cell.date, i18n)} ${slotName}`
  const [menuOpen, setMenuOpen] = useState(false)
  return (
    <div
      role="gridcell"
      ref={(el) => {
        root.current = el
        setDropNode(el)
        return batch.ref(el)
      }}
      data-cell-pos={pos}
      data-cell-key={cell.key}
      data-cell-mode={cell.mode}
      data-cell-empty={meal ? undefined : ""}
      data-highlighted={batch["data-highlighted"]}
      data-over={isOver && !isDragging ? "" : undefined}
      data-pulse={pulse ? "" : undefined}
      data-marked={marked ? "" : undefined}
      data-edit-notice={noticed ? "" : undefined}
      data-assistant-changed={cell.changed ? "" : undefined}
      onPointerEnter={pointAtBatch}
      onFocus={pointAtBatch}
      onKeyDown={(e) => {
        // The context-menu keys open the tile's ⋯ menu (§3).
        if (e.key === "ContextMenu" || (e.shiftKey && e.key === "F10")) {
          e.preventDefault()
          setMenuOpen(true)
        }
      }}
      className={cn(
        "group/tile @container/tile relative flex min-w-0 snap-start flex-col overflow-hidden rounded-[12px] border bg-panel text-left shadow-card select-none [-webkit-touch-callout:none]",
        "transition-[opacity,box-shadow] duration-200 ease-out motion-reduce:transition-opacity",
        // A subtle lift under a fine pointer (PLAN §3); a tap leaves none.
        // The lift is a shadow only: a moving tile moves its own hover area,
        // and a pointer on its edge would flip hover on and off.
        "pointer-fine:hover:shadow-[0_4px_12px_-4px_rgb(16_24_20/0.18)]",
        TILE,
        meal || cell.mode !== "plan"
          ? "border-line"
          : "border-dashed border-line bg-transparent shadow-none",
        // While a batch is highlighted the other tiles step back (D8).
        "[[data-highlight-active]_&:not([data-highlighted])]:opacity-45",
        // A week hint marks its tiles and steps the others back (D10).
        "data-marked:ring-2 data-marked:ring-ink/50 data-marked:ring-offset-2 data-marked:ring-offset-ground [[data-marking]_&:not([data-marked])]:opacity-45",
        // The meal an open edit notice is about: an amber ring for as long
        // as the notice is open (it fades in with the tile's shadow
        // transition, at once under reduced motion), never stepped back
        // and over a batch highlight's colour.
        "data-edit-notice:opacity-100! data-edit-notice:ring-2 data-edit-notice:ring-warning! data-edit-notice:ring-offset-2 data-edit-notice:ring-offset-ground",
        BATCH_HIGHLIGHT_CLASS,
        // A tile the assistant just changed: a calm outline, no colour of
        // its own (D18), until the next board interaction or turn.
        "data-assistant-changed:outline-[1.5px] data-assistant-changed:outline-offset-2 data-assistant-changed:outline-ink/45",
        // The dragged tile follows the pointer (TileGhost); its cell keeps a
        // dashed placeholder of the same size.
        isDragging &&
          "border-dashed border-ink-muted/40 bg-transparent shadow-none [&>*:not([data-cell-focus])]:invisible",
        // Every cell a drop can land on shows it while a tile is dragged.
        active &&
          !isDragging &&
          editable &&
          cell.mode === "plan" &&
          "outline-2 outline-offset-2 outline-accent/35 outline-dashed",
        isOver && !isDragging && "ring-2 ring-accent ring-offset-2"
      )}
    >
      {meal ? (
        <MealContent
          cell={cell}
          slotName={slotName}
          readOnly={readOnly}
          dayTargetKcal={dayTargetKcal}
        />
      ) : (
        <StateContent cell={cell} slotName={slotName} readOnly={readOnly} />
      )}
      <button
        type="button"
        ref={setDragNode}
        // Only the pointer listeners: the tile stays a plain button with its
        // own name and the grid's roving tabindex (no dnd-kit attributes).
        {...(draggable ? listeners : {})}
        aria-label={cell.ariaLabel}
        // The full name and sides, which the tile clamps (D6).
        data-tip={cell.mainName ? tip(cell.mainName, cell.sideText) : undefined}
        tabIndex={tabStop === undefined ? undefined : tabStop ? 0 : -1}
        data-cell-focus=""
        data-testid="plan-cell"
        onFocus={() => onFocusCell?.(cell.key)}
        onClick={() => onOpen(cell)}
        className="absolute inset-0 z-[1] rounded-[12px] focus-visible:ring-2 focus-visible:ring-accent focus-visible:outline-none focus-visible:ring-inset"
      />
      {meal && !readOnly && <QuickPill cell={cell} />}
      <TileMenu
        cell={cell}
        readOnly={readOnly}
        where={where}
        open={menuOpen}
        onOpenChange={setMenuOpen}
      />
    </div>
  )
}

function MealContent({
  cell,
  slotName,
  readOnly,
  dayTargetKcal,
}: {
  cell: BoardCell
  slotName: string
  readOnly: boolean
  dayTargetKcal?: number | null
}) {
  const { t, i18n } = useTranslation()
  const name = cell.mainName ?? t("plan.cell.empty_plate")
  const src = imageURL(cell.mainImage, null, 480)
  const m = cell.macros
  const n = (v: number) =>
    Math.round(v).toLocaleString(i18n.language, { maximumFractionDigits: 0 })
  const macroTip = m
    ? tip(
        cell.sideText ? `${name}, ${cell.sideText}` : name,
        dayTargetKcal
          ? t("plan.tile.kcal_tip_share", {
              kcal: n(m.kcal),
              pct: n((m.kcal / dayTargetKcal) * 100),
              target: n(dayTargetKcal),
            })
          : t("plan.tile.kcal_tip", { kcal: n(m.kcal) }),
        t("plan.tile.macros_tip", {
          protein: n(m.protein),
          carbs: n(m.carbs),
          fat: n(m.fat),
        })
      )
    : undefined
  const [numbers, twoRows] = useTwoRows(
    `${m?.kcal}|${m?.protein}|${m?.carbs}|${m?.fat}|${cell.eatToday}|${cell.state}|${cell.rating}|${cell.warnings.length}`
  )
  return (
    <>
      <div className="relative h-[108px] shrink-0 bg-panel-sunken">
        {src ? (
          <img
            src={src}
            alt=""
            loading="lazy"
            draggable={false}
            className="size-full object-cover"
          />
        ) : (
          <span className="grid size-full place-items-center text-ink-muted">
            <UtensilsCrossed
              className="size-6"
              strokeWidth={1.5}
              aria-hidden="true"
            />
          </span>
        )}
        <SlotChip name={slotName} onPhoto />
        {/* A batch is two meals or more; a single cook needs no badge. */}
        {cell.badge && cell.badge.batchMeals > 1 && (
          <TileBadge badge={cell.badge} />
        )}
      </div>
      <div className="flex min-h-0 flex-1 flex-col gap-[3px] px-[11px] pt-[9px] pb-[10px]">
        <span className="line-clamp-2 text-[14.5px] leading-tight font-semibold text-ink">
          {name}
        </span>
        {cell.changed ? (
          <ChangedCaption mark={cell.changed} />
        ) : (
          <span className="truncate text-[13px] text-ink-muted">
            {cell.sideText ?? " "}
          </span>
        )}
        <div
          data-testid="tile-numbers"
          ref={numbers}
          // One row: kcal left, macros centred, markers right (D7). Only
          // when that row does not fit (narrow tile, long numbers, several
          // markers) kcal and markers go on top and the macros below.
          data-rows={twoRows ? "2" : "1"}
          className={cn(
            "relative z-[2] mt-auto grid items-center gap-x-[3px] text-[11.5px] whitespace-nowrap text-ink-muted tabular-nums",
            "grid-cols-[auto_minmax(0,1fr)_auto] [grid-template-areas:'k_mx_fl']",
            "data-[rows=2]:grid-cols-[minmax(0,1fr)_auto] data-[rows=2]:gap-y-px data-[rows=2]:[grid-template-areas:'k_fl''mx_mx']"
          )}
        >
          {m ? (
            <>
              <b
                className="text-[12px] font-semibold [grid-area:k]"
                data-tip={macroTip}
              >
                {t("plan.tile.kcal", { kcal: n(m.kcal) })}
              </b>
              <span
                data-parts=""
                className={cn(
                  "inline-flex gap-[3px] overflow-hidden [grid-area:mx]",
                  twoRows ? "justify-start" : "justify-center"
                )}
                data-tip={macroTip}
              >
                <span className="shrink-0">
                  {t("plan.tile.p", { g: n(m.protein) })}
                </span>
                <span className="shrink-0">
                  {t("plan.tile.c", { g: n(m.carbs) })}
                </span>
                <span className="shrink-0">
                  {t("plan.tile.f", { g: n(m.fat) })}
                </span>
              </span>
            </>
          ) : (
            <span className="[grid-area:k]" />
          )}
          <Markers cell={cell} readOnly={readOnly} />
        </div>
      </div>
    </>
  )
}

/** The marker zone (D7): fixed at the bottom right, in this order: eat
 *  today, a warning, a hint, pinned, the given rating, a Chef tip. */
function Markers({ cell, readOnly }: { cell: BoardCell; readOnly: boolean }) {
  const { t, i18n } = useTranslation()
  const actions = useTileActions()
  // Only what is wrong with this meal (D7: colour only with meaning): a
  // warning on its plate or batch, an issue of its own cell, or too many
  // cooking times on its day, which this cooking meal causes. Any other
  // issue of the day (kcal under the floor) is the day header's and the
  // detail's.
  const own = cell.warnings.filter(
    (w) => w.issue === null || w.issue.slot_id != null || isCookLimit(w.issue)
  )
  const warning = own.some(isOpen)
  // Everything wrong with it is kept on purpose: the same mark in grey,
  // with the rules it stands for.
  const kept = warning ? [] : own.filter(isKept)
  // A preference the meal does not meet: a grey mark, lower than a warning,
  // gone once the user kept it (the detail still lists it).
  const hints = cell.hints.filter(isOpenHint).map((h) => hintText(h, i18n))
  return (
    <span
      data-markers=""
      className="inline-flex items-center justify-end gap-[3px] [grid-area:fl]"
    >
      {cell.eatToday && cell.badge && (
        <Marker
          icon={Clock}
          testId="tile-eat-today"
          className="rounded-full bg-warning/12 text-warning"
          tip={tip(
            t("plan.tile.eat_today"),
            t("plan.tile.eat_today_tip", {
              cook: cell.badge.cookCell,
              days: cell.badge.keepDays,
            })
          )}
        />
      )}
      {warning && (
        <Marker
          icon={TriangleAlert}
          testId="cell-warning"
          className="text-warning"
          tip={tip(t("plan.tile.attention"), t("plan.tile.attention_tip"))}
        />
      )}
      {kept.length > 0 && (
        <Marker
          icon={TriangleAlert}
          testId="cell-kept"
          tip={tip(
            t("plan.kept.state"),
            ...kept.map((w) => issueText(w.issue!, i18n)),
            t("plan.kept.tip")
          )}
        />
      )}
      {hints.length > 0 && (
        <Marker
          icon={Info}
          testId="cell-hint"
          label={[t("plan.hint.title", { count: hints.length }), ...hints].join(
            " "
          )}
          tip={tip(t("plan.hint.title", { count: hints.length }), ...hints)}
        />
      )}
      {cell.state === "confirmed" && (
        <Marker
          icon={Lock}
          testId="cell-padlock"
          tip={tip(t("plan.tile.pinned"), t("plan.tile.pinned_tip"))}
        />
      )}
      {cell.rating && cell.plate && (
        <button
          type="button"
          disabled={readOnly || actions.pending}
          aria-pressed="true"
          aria-label={t(`plan.tile.rated_${cell.rating}`)}
          data-testid="tile-rating"
          data-tip={tip(
            t(`plan.tile.rated_${cell.rating}`),
            t("plan.tile.rated_tip")
          )}
          onClick={() =>
            actions.rate(cell.plate!.id, cell.rating!, cell.rating)
          }
          // 20 px to see; on touch an invisible 44 px hit area around it.
          className="relative z-[2] grid size-5 place-items-center rounded-md text-ink hover:bg-line disabled:hover:bg-transparent pointer-coarse:after:absolute pointer-coarse:after:-inset-3 pointer-coarse:after:content-['']"
        >
          <RatingIcon status={cell.rating} className="size-[13px]" />
        </button>
      )}
      {cell.plate && !readOnly && <TipMark plateId={cell.plate.id} />}
    </span>
  )
}

function Marker({
  icon: Icon,
  tip: text,
  testId,
  label,
  className,
}: {
  icon: LucideIcon
  tip: string
  testId: string
  /** The accessible name when the tip's title alone does not say it. */
  label?: string
  className?: string
}) {
  return (
    <span
      tabIndex={0}
      data-tip={text}
      data-testid={testId}
      aria-label={label ?? text.split("|")[0]}
      role="img"
      className={cn(
        "relative z-[2] grid size-[18px] place-items-center text-ink-muted focus-visible:ring-2 focus-visible:ring-accent focus-visible:outline-none",
        className
      )}
    >
      <Icon className="size-[13px]" strokeWidth={2} aria-hidden="true" />
    </span>
  )
}

function RatingIcon({
  status,
  className,
}: {
  status: PlateFeedbackStatus
  className?: string
}) {
  const Icon = status === "loved" ? ThumbsUp : ThumbsDown
  return (
    <Icon
      className={cn("fill-current/15", className)}
      strokeWidth={2}
      aria-hidden="true"
    />
  )
}

/**
 * The quick pill (D12) on fine pointers: the recipe's heart and, from the
 * meal's day on, Lecker and Nicht nochmal. It shows on hover and focus; a
 * set heart stays. A given rating sits in the marker zone instead. Touch
 * devices see only a set heart (setting goes through the detail).
 */
function QuickPill({ cell }: { cell: BoardCell }) {
  const { t } = useTranslation()
  const actions = useTileActions()
  const plate = cell.plate!
  const canRate = !cell.rating && cell.date <= todayISO()
  const button =
    "grid size-7 place-items-center rounded-full p-0 text-[#18201b] hover:bg-black/7 focus-visible:ring-2 focus-visible:ring-accent focus-visible:outline-none disabled:opacity-60"
  return (
    <span
      data-testid="tile-quick"
      data-fav={cell.favorite ? "" : undefined}
      className={cn(
        "absolute top-2 left-2 z-[2] flex gap-0.5 rounded-full bg-white/94 p-0.5 transition-opacity duration-150 ease-out",
        cell.favorite ? "opacity-100" : "opacity-0",
        "group-focus-within/tile:opacity-100 pointer-fine:group-hover/tile:opacity-100",
        // Touch: only a set heart shows, and it is not a control there.
        "pointer-coarse:pointer-events-none",
        !cell.favorite && "pointer-coarse:hidden"
      )}
    >
      {cell.mainFoodId !== null && (
        <button
          type="button"
          aria-pressed={cell.favorite}
          aria-label={t("plan.tile.fav")}
          data-testid="tile-fav"
          disabled={actions.pending}
          data-tip={
            cell.favorite
              ? tip(t("plan.tile.fav"), t("plan.tile.fav_on_tip"))
              : tip(t("plan.tile.fav_add"), t("plan.tile.fav_off_tip"))
          }
          onClick={() => actions.setFavorite(cell.mainFoodId!, !cell.favorite)}
          className={button}
        >
          <Heart
            className={cn("size-4", cell.favorite && "fill-current")}
            strokeWidth={2}
            aria-hidden="true"
          />
        </button>
      )}
      {canRate &&
        (["loved", "disliked"] as const).map((status) => (
          <button
            key={status}
            type="button"
            aria-label={t(`plan.tile.rate_${status}`)}
            data-testid={`tile-rate-${status}`}
            disabled={actions.pending}
            data-tip={tip(
              t(`plan.tile.rate_${status}`),
              t(`plan.tile.rate_${status}_tip`)
            )}
            onClick={() => actions.rate(plate.id, status, null)}
            className={cn(
              button,
              // With a set heart only the heart stays until hover.
              cell.favorite &&
                "hidden group-focus-within/tile:grid pointer-fine:group-hover/tile:grid",
              "pointer-coarse:hidden"
            )}
          >
            <RatingIcon status={status} className="size-4" />
          </button>
        ))}
    </span>
  )
}

/**
 * The batch badge (D8): solid batch colour, white text. The cook day shows a
 * pot and "1/N Kochen", a leftover "n/N"; the word drops on narrow tiles.
 */
function TileBadge({ badge }: { badge: CellBadge }) {
  const { t, i18n } = useTranslation()
  const { highlight } = useBatchHighlight()
  const cook = badge.variant === "cook"
  const position = "position" in badge ? badge.position : 1
  const text =
    badge.variant === "cook"
      ? tip(
          t("plan.tile.cook_day"),
          badge.peerCells.length > 0
            ? t("plan.tile.cook_day_tip", {
                portions: formatAmount(badge.portions, i18n),
                others: badge.peerCells.join(", "),
              })
            : t("plan.tile.cook_day_tip_one", {
                portions: formatAmount(badge.portions, i18n),
              }),
          t("plan.tile.cook_day_hover")
        )
      : tip(
          t("plan.tile.leftover", { position, meals: badge.batchMeals }),
          t("plan.tile.leftover_tip", { cook: badge.cookCell })
        )
  return (
    <span
      tabIndex={0}
      role="img"
      data-batch-badge=""
      data-variant={badge.variant}
      data-colour={badge.colour}
      data-testid="tile-badge"
      data-tip={text}
      aria-label={text.split("|")[0]}
      onPointerEnter={() => highlight(badge.sessionId, badge.colour)}
      onFocus={() => highlight(badge.sessionId, badge.colour)}
      className={cn(
        "absolute bottom-2 left-2 z-[2] inline-flex h-6 items-center gap-1 rounded-full px-2 text-[12px] font-bold whitespace-nowrap tabular-nums focus-visible:ring-2 focus-visible:ring-accent focus-visible:outline-none",
        BATCH_CLASSES[badge.colour].solid
      )}
    >
      {cook && (
        <CookingPot className="size-3.5" strokeWidth={2} aria-hidden="true" />
      )}
      {cook ? `1/${badge.batchMeals}` : `${position}/${badge.batchMeals}`}
      {cook && (
        <span className="@max-[150px]/tile:hidden">
          {" "}
          {t("plan.tile.cook_word")}
        </span>
      )}
    </span>
  )
}

/** The slot's name on the tile, only where the row label is hidden
 *  (phones). */
function SlotChip({ name, onPhoto }: { name: string; onPhoto: boolean }) {
  return (
    <span
      aria-hidden="true"
      className={cn(
        "absolute top-2 z-[2] hidden rounded-full px-2 py-0.5 text-[12px] font-bold [[data-board-phone]_&]:block",
        onPhoto
          ? "right-12 bg-white/92 text-[#18201b]"
          : "left-2 bg-panel-sunken text-ink-muted"
      )}
    >
      {name}
    </span>
  )
}

function StateContent({
  cell,
  slotName,
  readOnly,
}: {
  cell: BoardCell
  slotName: string
  readOnly: boolean
}) {
  const { t } = useTranslation()
  let Icon: LucideIcon = Plus
  let title = t("plan.tile.choose")
  let sub: string | null = t("plan.tile.nothing_planned")
  if (cell.mode === "none") {
    Icon = Ban
    title = t("plan.tile.not_eating")
    sub = cell.note
  } else if (cell.mode === "routine") {
    Icon = Building2
    title = cell.presetName ?? t("plan.cell.routine")
    sub = cell.note
  } else if (readOnly) {
    title = t("plan.cell.nothing_planned")
    sub = null
  }
  return (
    <div className="flex size-full flex-col items-center justify-center gap-1.5 p-3 text-center text-ink-muted">
      <SlotChip name={slotName} onPhoto={false} />
      {cell.changed ? (
        <ChangedCaption mark={cell.changed} />
      ) : (
        <>
          <span className="grid size-10 place-items-center rounded-full bg-panel-sunken">
            <Icon className="size-5" strokeWidth={1.5} aria-hidden="true" />
          </span>
          <span className="line-clamp-2 text-[14.5px] leading-tight font-semibold text-ink">
            {title}
          </span>
          {sub && <span className="line-clamp-2 text-[13px]">{sub}</span>}
        </>
      )}
    </div>
  )
}

/** The mark of a cell the assistant changed: "Assistant" and "was X" in
 *  muted text, the old name struck through; no colour of its own (D18). */
function ChangedCaption({ mark }: { mark: ChangedMark }) {
  const { t } = useTranslation()
  return (
    <span
      data-testid="cell-changed"
      className="flex min-w-0 items-center gap-1 text-[13px] text-ink-muted"
    >
      <Sparkles
        className="size-3 shrink-0"
        strokeWidth={2}
        aria-hidden="true"
      />
      <span className="shrink-0 font-semibold text-ink">
        {t("assistant.changed_label")}
      </span>
      <span aria-hidden="true">·</span>
      <span className="min-w-0 truncate">
        {mark.lead}
        {mark.old && <span className="line-through">{mark.old}</span>}
        {mark.trail}
      </span>
    </span>
  )
}
