import { useQuery } from "@tanstack/react-query"
import {
  Building2,
  ChevronRight,
  Sparkles,
  UtensilsCrossed,
} from "lucide-react"
import { useState } from "react"
import type { TFunction } from "i18next"
import { useTranslation } from "react-i18next"

import { deletePlate } from "@/lib/api/plates"
import { listFoods, type ComposedFood, type Food } from "@/lib/api/foods"
import type { Alternative } from "@/lib/api/meal"
import type { Plan } from "@/lib/api/plan"
import type { Session } from "@/lib/api/sessions"
import { imageURL } from "@/lib/image-url"
import type { BoardCell } from "@/lib/plan/board"
import { formatNumber, weekdayShort } from "@/lib/plan/format"
import { eatableLeftovers } from "@/lib/plan/meal-actions"
import { recipeTime } from "@/lib/recipes/time"
import {
  useAlternatives,
  useApplyAlternative,
  type DescribeAlsoChanged,
} from "@/lib/queries/meal"
import {
  afterCellChange,
  toastUndoError,
  useUndoToast,
} from "@/lib/queries/plan"
import { useCreatePlate } from "@/lib/queries/plates"
import {
  useApplyPreset,
  useApplyResultToasts,
  usePresets,
} from "@/lib/queries/presets"
import { useQueryClient } from "@tanstack/react-query"
import { cn } from "@/lib/utils"

import { BlockedDishes } from "./BlockedDishes"
import { PlanOverlay } from "./PlanOverlay"

export type PickerTab = "recipe" | "rest" | "routine"
type Filter = "protein" | "light" | "fast" | "veg"

interface Row {
  key: string
  name: string
  image: string | null
  kcal: number
  protein: number
  minutes: number | null
  /** Preparation and cooking time apart, where the row knows both. */
  time?: string | null
  /** The day's kcal after the change against its target (%), if known. */
  dayPct: number | null
  pick: () => void
}

const FILTERS: Filter[] = ["protein", "light", "fast", "veg"]
const VEG = new Set(["vegan", "vegetarian"])

/**
 * The picker overlay (plan redesign D14): "Gericht wählen" on an empty slot,
 * "Etwas anderes" on a meal. Tabs Rezept, Rest and Routine. A meal's recipe
 * list comes from the verified alternatives, an empty slot's from the
 * recipe library; filter chips sort or narrow both. Each placement has Undo.
 */
export function PickerDialog({
  plan,
  cell,
  where,
  tab: initialTab,
  onClose,
  onAsk,
  restore,
  describe,
  onCloseAutoFocus,
}: {
  plan: Plan
  cell: BoardCell | null
  /** "Sa Frühstück" for a cell. */
  where: (cell: BoardCell) => string
  tab: PickerTab
  /** `placed`: a pick closed it (or the assistant took over). */
  onClose: (placed: boolean) => void
  onAsk?: (cell: BoardCell) => void
  /** The cell was switched back to Plan to open the picker: a placement's
   *  Undo runs this after it, so one Undo restores both steps. */
  restore?: () => Promise<void>
  /** Words what a replacement changed beyond the meal (a batch now cooked
   *  on another day), for the Undo toast's second line. */
  describe?: DescribeAlsoChanged
  onCloseAutoFocus?: (e: Event) => void
}) {
  const { t, i18n } = useTranslation()
  const open = cell !== null
  // While it closes, the overlay keeps showing the last cell (no empty
  // frame in the fade-out).
  const [last, setLast] = useState({ cell, tab: initialTab })
  if (cell && (cell !== last.cell || initialTab !== last.tab))
    setLast({ cell, tab: initialTab })
  const shown = cell ?? last.cell
  // The tab stays too: a fallback to "recipe" in the fade-out remounted the
  // body and fetched the library again.
  const shownTab = cell ? initialTab : last.tab
  const name = shown ? where(shown) : ""
  const title = shown?.plate
    ? t("plan.picker2.title_replace", { cell: name })
    : t("plan.picker2.title_choose", { cell: name })
  return (
    <PlanOverlay
      open={open}
      onOpenChange={(o) => !o && onClose(false)}
      title={title}
      description={shown ? freeText(plan, shown, t, i18n) : undefined}
      testId="picker"
      onCloseAutoFocus={onCloseAutoFocus}
    >
      {shown && (
        <PickerBody
          key={shown.key + shownTab}
          plan={plan}
          cell={shown}
          initialTab={shownTab}
          done={() => onClose(true)}
          onAsk={onAsk}
          restore={restore}
          describe={describe}
        />
      )}
    </PlanOverlay>
  )
}

function freeText(
  plan: Plan,
  cell: BoardCell,
  t: TFunction,
  f: Parameters<typeof formatNumber>[1]
): string | undefined {
  const day = plan.days.find((d) => d.date === cell.date)
  if (!day?.target_kcal) return undefined
  const free = day.target_kcal - day.macros.kcal + (cell.macros?.kcal ?? 0)
  return t("plan.picker2.free", {
    kcal: formatNumber(Math.max(0, Math.round(free)), f),
  })
}

function PickerBody({
  plan,
  cell,
  initialTab,
  done,
  onAsk,
  restore,
  describe,
}: {
  plan: Plan
  cell: BoardCell
  initialTab: PickerTab
  done: () => void
  onAsk?: (cell: BoardCell) => void
  restore?: () => Promise<void>
  describe?: DescribeAlsoChanged
}) {
  const { t } = useTranslation()
  const [tab, setTab] = useState<PickerTab>(initialTab)
  const [filter, setFilter] = useState<Filter>("protein")
  return (
    <div className="flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto px-6 pt-4 pb-6 max-sm:px-4">
      <div className="flex flex-wrap gap-2" role="group">
        {(["recipe", "rest", "routine"] as const).map((x) => (
          <Chip
            key={x}
            pressed={tab === x}
            onClick={() => setTab(x)}
            testId={`picker-tab-${x}`}
          >
            {t(`plan.picker2.tab_${x}`)}
          </Chip>
        ))}
      </div>
      {tab === "recipe" && (
        <>
          <div className="flex flex-wrap gap-2" role="group">
            {FILTERS.map((f) => (
              <Chip
                key={f}
                pressed={filter === f}
                onClick={() => setFilter(f)}
                testId={`picker-filter-${f}`}
              >
                {t(`plan.picker2.filter_${f}`)}
              </Chip>
            ))}
          </div>
          {cell.plate ? (
            <PlateRecipes
              plan={plan}
              cell={cell}
              filter={filter}
              done={done}
              describe={describe}
            />
          ) : (
            <LibraryRecipes
              plan={plan}
              cell={cell}
              filter={filter}
              done={done}
              restore={restore}
            />
          )}
        </>
      )}
      {tab === "rest" &&
        (cell.plate ? (
          <PlateRests plan={plan} cell={cell} done={done} describe={describe} />
        ) : (
          <EmptyRests plan={plan} cell={cell} done={done} restore={restore} />
        ))}
      {tab === "routine" && (
        <Routines cell={cell} done={done} restore={restore} />
      )}
      {onAsk && (
        <div>
          <button
            type="button"
            data-testid="picker-ask"
            onClick={() => {
              done()
              onAsk(cell)
            }}
            className="inline-flex min-h-10 items-center gap-2 rounded-[10px] border border-line bg-panel px-4 text-[14.5px] text-ink hover:bg-panel-sunken focus-visible:ring-2 focus-visible:ring-accent focus-visible:outline-none pointer-coarse:min-h-11"
          >
            <Sparkles className="size-4" strokeWidth={1.75} aria-hidden />
            {t("plan.picker2.ask")}
          </button>
        </div>
      )}
    </div>
  )
}

function Chip({
  pressed,
  onClick,
  children,
  testId,
}: {
  pressed: boolean
  onClick: () => void
  children: React.ReactNode
  testId: string
}) {
  return (
    <button
      type="button"
      aria-pressed={pressed}
      data-testid={testId}
      onClick={onClick}
      className={cn(
        "inline-flex min-h-9 items-center rounded-full border px-3.5 text-[14px] transition-colors duration-150 ease-out focus-visible:ring-2 focus-visible:ring-accent focus-visible:outline-none pointer-coarse:min-h-11",
        pressed
          ? "border-ink bg-ink font-semibold text-panel"
          : "border-line bg-panel text-ink hover:bg-panel-sunken"
      )}
    >
      {children}
    </button>
  )
}

/** Sorts (or, for vegetarian, keeps the order of) the rows by a chip. */
function sortRows(rows: Row[], filter: Filter): Row[] {
  const by: Record<Filter, (a: Row, b: Row) => number> = {
    protein: (a, b) => b.protein - a.protein,
    veg: (a, b) => b.protein - a.protein,
    light: (a, b) => a.kcal - b.kcal,
    fast: (a, b) => (a.minutes ?? 1e9) - (b.minutes ?? 1e9),
  }
  return [...rows].sort(by[filter])
}

/** The composed recipes of the library, for photos and the empty slot.
 *  Every page: the chips sort by protein, kcal and time on the client, so
 *  a library past one page must not lose its other recipes. */
function useLibrary(veg: boolean) {
  return useQuery({
    queryKey: ["foods", "picker", veg],
    queryFn: async () => {
      const items: Food[] = []
      for (;;) {
        const page = await listFoods({
          kind: "composed",
          role: "main",
          diet: veg ? "vegetarian" : undefined,
          limit: LIBRARY_PAGE,
          offset: items.length,
        })
        items.push(...page.items)
        if (page.items.length === 0 || items.length >= page.total) break
      }
      return { items }
    },
    staleTime: 60_000,
  })
}

const LIBRARY_PAGE = 200

function PlateRecipes({
  plan,
  cell,
  filter,
  done,
  describe,
}: {
  plan: Plan
  cell: BoardCell
  filter: Filter
  done: () => void
  describe?: DescribeAlsoChanged
}) {
  const plate = cell.plate!
  const alts = useAlternatives(plan.window.start, {
    plate_id: plate.id,
    what: "meal",
    limit: 10,
    constraints: filter === "veg" ? { diet: "vegetarian" } : undefined,
  })
  const library = useLibrary(false)
  const apply = useApplyAlternative(describe)
  const images = new Map(
    (library.data?.items ?? []).map((f) => [f.id, f.image_path])
  )
  const rows = (alts.data?.alternatives ?? [])
    .filter((a) => a.source !== "session" && a.source !== "leaf")
    .map(
      (a): Row => ({
        key: `${a.food_id}:${a.source}`,
        name: a.name,
        image: images.get(a.food_id) ?? null,
        kcal: a.plate_kcal,
        protein: a.plate_protein_g,
        minutes: a.total_minutes || null,
        dayPct: a.day_pct ?? null,
        pick: () => {
          apply.mutate({ plateId: plate.id, alt: a })
          done()
        },
      })
    )
  // The dishes a rule blocks, cooked like the rows above (a batch one is
  // under Leftover).
  const blocked = (alts.data?.blocked ?? []).filter(
    (a) => a.source !== "session" && a.source !== "leaf"
  )
  // Nothing clean to cook: the blocked group says so in place of the empty
  // list.
  const only = blocked.length > 0 && rows.length === 0
  return (
    <>
      {!only && (
        <RowList
          rows={sortRows(rows, filter)}
          loading={alts.isPending}
          error={alts.isError}
          empty="plan.picker2.none"
        />
      )}
      {alts.data && (
        <BlockedDishes
          blocked={blocked}
          only={only}
          onPick={(a) => {
            apply.mutate({ plateId: plate.id, alt: a })
            done()
          }}
        />
      )}
    </>
  )
}

function LibraryRecipes({
  plan,
  cell,
  filter,
  done,
  restore,
}: {
  plan: Plan
  cell: BoardCell
  filter: Filter
  done: () => void
  restore?: () => Promise<void>
}) {
  const { t } = useTranslation()
  const library = useLibrary(filter === "veg")
  const place = usePlace(restore)
  const day = plan.days.find((d) => d.date === cell.date)
  const rows = (library.data?.items ?? [])
    .filter((f): f is ComposedFood => f.kind === "composed")
    .filter((f) => filter !== "veg" || VEG.has(f.diet_class))
    .map((f): Row => {
      const kcal = f.per_portion?.kcal ?? 0
      const minutes = (f.prep_minutes ?? 0) + (f.cook_minutes ?? 0)
      return {
        key: String(f.id),
        name: f.name,
        image: f.image_path,
        kcal,
        protein: f.per_portion?.protein ?? 0,
        minutes: minutes || null,
        time: recipeTime(f, t),
        dayPct: day?.target_kcal
          ? ((day.macros.kcal + kcal) / day.target_kcal) * 100
          : null,
        pick: () => {
          place(cell, f.id, f.name)
          done()
        },
      }
    })
  return (
    <RowList
      rows={sortRows(rows, filter).slice(0, 12)}
      loading={library.isPending}
      error={library.isError}
      empty="plan.picker2.none"
    />
  )
}

/** Places a dish (or a leftover) on an empty slot, with Undo. The picker
 *  closes at once, so the toast hangs off the promise, not mutate()'s
 *  callbacks (they are dropped when the picker unmounts). `restore` runs
 *  after the Undo's delete (the cell's mode before the picker). */
function usePlace(restore?: () => Promise<void>) {
  const { t } = useTranslation()
  const create = useCreatePlate({ ownUndo: true })
  const offer = useUndoToast()
  const qc = useQueryClient()
  return (cell: BoardCell, foodId: number, name: string, session?: Session) =>
    void create
      .mutateAsync({
        date: cell.date,
        slot_id: cell.slotId,
        components: [
          {
            food_id: foodId,
            portions: 1,
            ...(session ? { cook_session_id: session.id } : {}),
          },
        ],
      })
      .then(
        (plate) =>
          offer(
            t("plan.picker2.placed", { name }),
            () =>
              void deletePlate(plate.id)
                .then(() => restore?.())
                .then(() => afterCellChange(qc))
                .catch((err: unknown) => toastUndoError(err, t)),
            undefined,
            // A broken rule: the edit notice, with this Undo.
            { issues: plate.issues }
          ),
        // The hook toasts the error.
        () => undefined
      )
}

function EmptyRests({
  plan,
  cell,
  done,
  restore,
}: {
  plan: Plan
  cell: BoardCell
  done: () => void
  restore?: () => Promise<void>
}) {
  const { t, i18n } = useTranslation()
  const place = usePlace(restore)
  const sessions = eatableLeftovers(
    { date: cell.date, slot_id: cell.slotId },
    plan
  )
  const images = new Map(
    (useLibrary(false).data?.items ?? []).map((f) => [f.id, f.image_path])
  )
  if (sessions.length === 0)
    return (
      <p className="text-[14px] text-ink-muted">{t("plan.picker2.no_rest")}</p>
    )
  return (
    <ul className="flex flex-col gap-2">
      {sessions.map((s) => (
        <li key={s.id}>
          <PickRow
            testId="picker-rest"
            name={s.food_name}
            image={images.get(s.food_id) ?? null}
            meta={t("plan.picker2.rest_row", {
              day: weekdayShort(s.cook_date, i18n),
              until: weekdayShort(s.use_by, i18n),
            })}
            onPick={() => {
              place(cell, s.food_id, s.food_name, s)
              done()
            }}
          />
        </li>
      ))}
    </ul>
  )
}

function PlateRests({
  plan,
  cell,
  done,
  describe,
}: {
  plan: Plan
  cell: BoardCell
  done: () => void
  describe?: DescribeAlsoChanged
}) {
  const { t, i18n } = useTranslation()
  const plate = cell.plate!
  const alts = useAlternatives(plan.window.start, {
    plate_id: plate.id,
    what: "meal",
    limit: 10,
  })
  const apply = useApplyAlternative(describe)
  const fromBatch = (a: Alternative) => a.source === "session"
  const rests = (alts.data?.alternatives ?? []).filter(fromBatch)
  const blocked = (alts.data?.blocked ?? []).filter(fromBatch)
  const pick = (a: Alternative) => {
    apply.mutate({ plateId: plate.id, alt: a })
    done()
  }
  if (alts.isPending) return <Loading />
  if (rests.length === 0)
    return blocked.length > 0 ? (
      <BlockedDishes blocked={blocked} only onPick={pick} />
    ) : (
      <p className="text-[14px] text-ink-muted">{t("plan.picker2.no_rest")}</p>
    )
  return (
    <>
      <ul className="flex flex-col gap-2">
        {rests.map((a) => (
          <li key={`${a.food_id}:${a.session_id}`}>
            <PickRow
              testId="picker-rest"
              name={a.name}
              image={null}
              meta={t("plan.picker2.rest_alt", {
                kcal: formatNumber(Math.round(a.plate_kcal), i18n),
              })}
              onPick={() => pick(a)}
            />
          </li>
        ))}
      </ul>
      <BlockedDishes blocked={blocked} only={false} onPick={pick} />
    </>
  )
}

function Routines({
  cell,
  done,
  restore,
}: {
  cell: BoardCell
  done: () => void
  restore?: () => Promise<void>
}) {
  const { t } = useTranslation()
  const presets = usePresets({
    slot_ids: [cell.slotId],
    sort: "recent",
    limit: 20,
  })
  const apply = useApplyPreset()
  const show = useApplyResultToasts()
  const items = presets.data?.items ?? []
  return (
    <div className="flex flex-col gap-3">
      {presets.isPending && <Loading />}
      <ul className="flex flex-col gap-2">
        {items.map((p) => (
          <li key={p.id}>
            <PickRow
              testId="picker-routine"
              name={p.name}
              image={null}
              icon
              meta={p.tags.join(", ")}
              onPick={() =>
                apply.mutate(
                  {
                    presetId: p.id,
                    input: {
                      target_date: cell.date,
                      on_conflict: cell.plate ? "overwrite" : "skip",
                      slot_ids_filter: [cell.slotId],
                    },
                  },
                  {
                    onSuccess: (r) => {
                      show(r, restore)
                      done()
                    },
                  }
                )
              }
            />
          </li>
        ))}
      </ul>
      <p className="text-[14px] text-ink-muted">
        {t("plan.picker2.routine_hint")}
      </p>
    </div>
  )
}

function Loading() {
  const { t } = useTranslation()
  return (
    <p className="text-[14px] text-ink-muted" role="status">
      {t("common.loading")}
    </p>
  )
}

function RowList({
  rows,
  loading,
  error,
  empty,
}: {
  rows: Row[]
  loading: boolean
  error: boolean
  empty: string
}) {
  const { t, i18n } = useTranslation()
  if (loading) return <Loading />
  if (error)
    return (
      <p className="text-[14px] text-ink-muted" role="alert">
        {t("plan.picker2.error")}
      </p>
    )
  if (rows.length === 0)
    return <p className="text-[14px] text-ink-muted">{t(empty)}</p>
  return (
    <ul className="flex flex-col gap-2" data-testid="picker-list">
      {rows.map((r) => (
        <li key={r.key}>
          <PickRow
            testId="picker-row"
            name={r.name}
            image={r.image}
            meta={[
              `${formatNumber(Math.round(r.kcal), i18n)} kcal`,
              `${t("plan.tile.p", { g: Math.round(r.protein) })} g`,
              r.time ??
                (r.minutes
                  ? t("plan.picker2.minutes", { n: r.minutes })
                  : null),
              r.dayPct !== null
                ? t("plan.picker2.day_after", { pct: Math.round(r.dayPct) })
                : null,
            ]
              .filter(Boolean)
              .join(" · ")}
            onPick={r.pick}
          />
        </li>
      ))}
    </ul>
  )
}

function PickRow({
  name,
  image,
  meta,
  onPick,
  testId,
  icon = false,
}: {
  name: string
  image: string | null
  meta: string
  onPick: () => void
  testId: string
  icon?: boolean
}) {
  return (
    <button
      type="button"
      data-testid={testId}
      onClick={onPick}
      className="flex min-h-[78px] w-full items-center gap-4 rounded-[12px] border border-line bg-panel p-1.5 pr-4 text-left transition-colors duration-150 ease-out hover:bg-panel-sunken focus-visible:ring-2 focus-visible:ring-accent focus-visible:outline-none"
    >
      <span className="grid size-16 shrink-0 place-items-center overflow-hidden rounded-[8px] bg-panel-sunken text-ink-muted">
        {image ? (
          <img
            src={imageURL(image, null, 160)}
            alt=""
            className="size-full object-cover"
            loading="lazy"
          />
        ) : icon ? (
          <Building2 className="size-5" strokeWidth={1.5} aria-hidden />
        ) : (
          <UtensilsCrossed className="size-5" strokeWidth={1.5} aria-hidden />
        )}
      </span>
      <span className="flex min-w-0 flex-1 flex-col gap-0.5">
        <b className="truncate text-[15px] font-semibold text-ink">{name}</b>
        <small className="line-clamp-2 text-[13px] text-ink-muted tabular-nums sm:truncate">
          {meta}
        </small>
      </span>
      <ChevronRight
        className="size-4 shrink-0 text-ink-muted"
        strokeWidth={1.75}
        aria-hidden
      />
    </button>
  )
}
