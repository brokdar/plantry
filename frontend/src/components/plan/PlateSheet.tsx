import { FitPhrase } from "@/components/tips/Tips"
import {
  ArrowLeftRight,
  Bookmark,
  Info,
  MoreHorizontal,
  Sparkles,
  ThumbsDown,
  Trash2,
  Lock,
  LockOpen,
  Plus,
  Copy,
  MoveRight,
  Repeat,
  TriangleAlert,
  X,
} from "lucide-react"
import { useCallback, useEffect, useRef, useState } from "react"
import { useTranslation } from "react-i18next"

import { BatchBadge } from "@/components/batch/BatchBadge"
import { ChangedBanner } from "./ChangedBanner"
import {
  QuantityUnitInput,
  type QuantityUnitValue,
} from "@/components/component/QuantityUnitInput"
import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuSub,
  DropdownMenuSubContent,
  DropdownMenuSubTrigger,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { Textarea } from "@/components/ui/textarea"
import type { PlateFeedbackStatus } from "@/lib/api/feedback"
import type { Plan } from "@/lib/api/plan"
import type { Plate, PlateComponent } from "@/lib/api/plates"
import type { Session, SessionWarning } from "@/lib/api/sessions"
import { todayISO } from "@/lib/dates"
import { colourBatches } from "@/lib/plan/batch-colours"
import { closureCells, type BoardCell } from "@/lib/plan/board"
import { formatAmount, formatNumber } from "@/lib/plan/format"
import { hintText } from "@/lib/plan/hints"
import { issueText } from "@/lib/plan/issues"
import type { DescribeAlsoChanged } from "@/lib/queries/meal"
import { plateMacros } from "@/lib/plan/plate-macros"
import { useClearFeedback, useRecordFeedback } from "@/lib/queries/feedback"
import type { NotForMeReason } from "@/lib/api/foods"
import { useFood, useFoodMacros, useNotForMe } from "@/lib/queries/foods"
import { useConfirm, useUndoToast, useUnlock } from "@/lib/queries/plan"
import {
  useDeletePlate,
  useRemoveComponent,
  useUpdateComponent,
  useUpdatePlate,
} from "@/lib/queries/plates"
import { useUpdateSession } from "@/lib/queries/sessions"
import { cn } from "@/lib/utils"

import { AlternativesPanel, type AlternativesTarget } from "./AlternativesPanel"
import { BatchSection } from "./BatchSection"
import { usePlanCommands, type TileCommand } from "./plan-commands"
import { useAlsoChangedConfirm } from "./MealActions"
import type { PickerTarget } from "./FoodPicker"
import { PrepAheadNote } from "@/components/recipes/PrepAheadNote"
import { ToTryBadge } from "@/components/recipes/ToTryBadge"
import { KeepIssue } from "./KeepIssue"
import { QuantityStepper } from "./QuantityStepper"

const FEEDBACK: PlateFeedbackStatus[] = ["loved", "disliked"]
const NOT_FOR_ME: NotForMeReason[] = [
  "taste",
  "ingredients",
  "too_long",
  "looks_wrong",
]

interface PlateSheetProps {
  cell: BoardCell & { plate: Plate }
  plan: Plan
  /** Past windows: only feedback. */
  readOnly: boolean
  /** A generation runs for this window: regenerating waits for it. */
  running: boolean
  /** `plan.freezing_enabled`. */
  freezing: boolean
  slotName: (slotId: number) => string
  onPick: (target: PickerTarget) => void
  onOpenCell: (key: string) => void
  /** Open straight on an alternatives list (keyboard R and S, the cell's
   *  quick actions): the meal's, or its side's. */
  initialAlt?: "meal" | "side"
  onClose: () => void
}

function sorted(plate: Plate) {
  return [...plate.components].sort((a, b) => a.sort_order - b.sort_order)
}

/**
 * The plate sheet (UX §5.5, D33): the plate's issues, "Why this?", the
 * components with their quantities, swap and remove; eaters; batch controls
 * per recipe; macros for one eater; note; feedback; the review actions
 * (Confirm or Unlock, Replace, Different side, Regenerate day); and Mark as
 * No plate, Save as routine and Delete plate.
 */
export function PlateSheet({
  cell,
  plan,
  readOnly,
  running,
  freezing,
  slotName,
  onPick,
  onOpenCell,
  initialAlt,
  onClose,
}: PlateSheetProps) {
  const { t } = useTranslation()
  const plate = cell.plate
  const components = sorted(plate)
  const colours = new Map(
    colourBatches(plan.sessions, plan.slots).map((b) => [
      b.session.id,
      b.colour,
    ])
  )
  const sessions = new Map(plan.sessions.map((s) => [s.id, s]))
  // The eaters stepper offers its own Undo, through this hook.
  const updatePlate = useUpdatePlate({ ownUndo: true })
  const [eaters, setEaters] = useState<number | null>(null)
  const offerUndo = useUndoToast()
  // The eaters before a run of stepper clicks: one Undo restores them.
  const eatersBefore = useRef<number | null>(null)
  // Feedback is asked only once the plate's day has come.
  const [today] = useState(todayISO)
  const [alt, setAlt] = useState<AlternativesTarget | null>(() => {
    if (initialAlt === "meal")
      return { what: "meal", title: t("plan.alt.something_else") }
    const side = components.find((c) => c.id === cell.sideComponentId)
    return initialAlt === "side" && side
      ? {
          what: "side",
          componentId: side.id,
          title: t("plan.alt.change_side_of", { name: side.food_name }),
        }
      : null
  })
  const { describe } = useAlsoChangedConfirm(plan, slotName)
  // The alternatives work on unpinned meals only (pinned: unpin first).
  const canAlt = !readOnly && plate.state === "draft"

  if (alt) {
    return (
      <div className="flex flex-col gap-5">
        <AlternativesPanel
          plan={plan}
          plateId={plate.id}
          date={plate.date}
          target={alt}
          describe={describe}
          onBack={() => setAlt(null)}
          onDone={onClose}
        />
      </div>
    )
  }

  return (
    <div className="flex flex-col gap-5">
      <ChangedBanner cell={cell} />
      {cell.badge && (
        <div>
          <BatchBadge {...cell.badge} />
        </div>
      )}

      <FitPhrase plateId={plate.id} />
      <SessionWarnings plate={plate} sessions={plan.sessions} />
      <IssueList
        cell={cell}
        keepStart={readOnly ? undefined : plan.window.start}
      />
      {/* The reason is the head's line (D19). */}

      <Macros components={components} />

      <FeedbackBox plate={plate} canRate={plate.date <= today} />

      <section
        className="flex flex-col gap-3"
        aria-labelledby="sheet-components"
      >
        <h3
          id="sheet-components"
          className="font-sans text-small font-semibold text-ink"
        >
          {t("plan.sheet.components")}
        </h3>
        <ul className="flex flex-col gap-4">
          {components.map((c) => {
            const session =
              c.cook_session_id != null
                ? sessions.get(c.cook_session_id)
                : undefined
            return (
              <li
                key={c.id}
                className="flex flex-col gap-2"
                data-testid="sheet-component"
              >
                <ComponentRow
                  plate={plate}
                  component={c}
                  readOnly={readOnly}
                  onPick={onPick}
                />
                {canAlt && (
                  <Button
                    type="button"
                    variant="ghost"
                    className="h-11 self-start text-small md:pointer-fine:h-8"
                    data-testid="change-component"
                    onClick={() =>
                      setAlt(
                        c.position === "main"
                          ? { what: "main", title: t("plan.alt.change_main") }
                          : {
                              what: "side",
                              componentId: c.id,
                              title: t("plan.alt.change_side_of", {
                                name: c.food_name,
                              }),
                            }
                      )
                    }
                  >
                    <Repeat strokeWidth={1.5} aria-hidden />
                    {c.position === "main"
                      ? t("plan.alt.change_main")
                      : t("plan.alt.change_side")}
                  </Button>
                )}
                {session && (
                  <BatchSection
                    session={session}
                    componentId={c.id}
                    colour={colours.get(session.id) ?? null}
                    slotName={slotName}
                    freezing={freezing}
                    readOnly={readOnly}
                    plan={plan}
                    onOpenCell={onOpenCell}
                    onClose={onClose}
                  />
                )}
              </li>
            )
          })}
        </ul>
        {!readOnly && (
          <Button
            type="button"
            variant="outline"
            className="h-11 self-start md:pointer-fine:h-9"
            onClick={() => onPick({ kind: "add", plateId: plate.id })}
          >
            <Plus strokeWidth={1.5} aria-hidden />
            {t("plan.sheet.add_food")}
          </Button>
        )}
        {canAlt && (
          <Button
            type="button"
            variant="outline"
            className="h-11 self-start md:pointer-fine:h-9"
            onClick={() => setAlt({ what: "add", title: t("plan.alt.add") })}
          >
            <Plus strokeWidth={1.5} aria-hidden />
            {t("plan.alt.add")}
          </Button>
        )}
      </section>

      <div className="flex items-center justify-between gap-3">
        <span className="font-sans text-small font-semibold text-ink">
          {t("plan.sheet.eaters")}
        </span>
        <QuantityStepper
          label={t("plan.sheet.eaters")}
          value={eaters ?? plate.eaters}
          min={0.5}
          max={20}
          step={0.5}
          disabled={readOnly}
          testId="sheet-eaters"
          onChange={(next) => {
            setEaters(next)
            const before = eatersBefore.current ?? plate.eaters
            eatersBefore.current = before
            const id = plate.id
            updatePlate.mutate(
              { id, input: { eaters: next } },
              {
                onSettled: () => setEaters(null),
                onSuccess: (res) =>
                  offerUndo(
                    t("plan.meal.undo.eaters"),
                    () => updatePlate.mutate({ id, input: { eaters: before } }),
                    undefined,
                    {
                      id: `eaters-${id}`,
                      onClose: () => (eatersBefore.current = null),
                      issues: res.issues,
                    }
                  ),
              }
            )
          }}
        />
      </div>

      <NoteField key={plate.id} plate={plate} readOnly={readOnly} />

      {!readOnly && (
        <DetailActions
          cell={cell}
          plan={plan}
          running={running}
          onSomethingElse={() =>
            setAlt({ what: "meal", title: t("plan.alt.something_else") })
          }
          onClose={onClose}
          describe={describe}
        />
      )}
    </div>
  )
}

/** The checker's issues on this cell (D22): `plan.issue.<code>` with its
 *  params, a generic line for codes the UI has no copy for. A broken rule
 *  can be kept and taken back here (`keepStart`, the plan window's start);
 *  a kept one is grey. Below them the meal's hints, most important first:
 *  grey with their own mark, kept and taken back the same way. */
function IssueList({
  cell,
  keepStart,
}: {
  cell: BoardCell
  keepStart?: string
}) {
  const { t, i18n } = useTranslation()
  const issues = [
    ...cell.warnings.flatMap((w) => (w.issue ? [w.issue] : [])),
    ...cell.hints,
  ]
  if (issues.length === 0) return null
  return (
    <ul className="flex flex-col gap-2" data-testid="sheet-issues">
      {issues.map((issue, i) => {
        const open = issue.severity === "violation" && !issue.accepted
        const hint = issue.severity === "soft"
        const Icon = hint ? Info : TriangleAlert
        const id = `sheet-issue-${cell.key}-${i}`
        return (
          <li
            key={`${issue.code}-${i}`}
            data-testid={hint ? "sheet-hint" : undefined}
            data-kept={issue.accepted ? "" : undefined}
            className={cn(
              "flex flex-col items-start gap-2 rounded-cell border p-3 text-small text-ink",
              open ? "border-warning/60" : "border-line"
            )}
          >
            <span className="flex items-start gap-2">
              <Icon
                className={cn(
                  "mt-0.5 size-4 shrink-0",
                  open ? "text-warning" : "text-ink-muted"
                )}
                strokeWidth={2}
                aria-hidden
              />
              <span id={id}>
                {hint && (
                  <>
                    <span className="sr-only">
                      {t("plan.hint.title", { count: 1 })}:
                    </span>{" "}
                  </>
                )}
                {hint ? hintText(issue, i18n) : issueText(issue, i18n)}
              </span>
            </span>
            <KeepIssue start={keepStart} issue={issue} describedBy={id} />
          </li>
        )
      })}
    </ul>
  )
}

/**
 * The detail's actions (D15): Etwas anderes, Assistent fragen, Festhalten
 * or Lösen (pinned meals stay when the plan is re-planned or the assistant
 * changes it; both with Undo) and ⋯ with Verschieben, Kopieren, Als Routine
 * speichern, Nicht mein Ding and Aus dem Plan entfernen. Each closes the
 * overlay first: its Undo toast, the move grid or the assistant comes next.
 */
function DetailActions({
  cell,
  plan,
  running,
  onSomethingElse,
  onClose,
  describe,
}: {
  cell: BoardCell & { plate: Plate }
  plan: Plan
  running: boolean
  onSomethingElse: () => void
  onClose: () => void
  describe: DescribeAlsoChanged
}) {
  const { t } = useTranslation()
  const confirm = useConfirm()
  const unlock = useUnlock()
  const deletePlate = useDeletePlate(describe)
  const notForMe = useNotForMe()
  const commands = usePlanCommands()
  const plate = cell.plate
  const pinned = plate.state === "confirmed"
  const target = { kind: "plate", id: plate.id } as const
  const run = (command: TileCommand) => {
    onClose()
    commands?.run(cell, command)
  }

  // Pinning acts on the whole batch closure (D34).
  const closureSize = closureCells(plan, plate.id).length + 1

  const button = "h-11 md:pointer-fine:h-9"
  const icon = "size-4 text-ink-muted"
  return (
    <section
      className="flex flex-col gap-2 border-t border-line pt-4"
      data-testid="sheet-review"
    >
      <p className="flex items-center gap-1.5 text-small text-ink-muted">
        {pinned && (
          <Lock className="size-3 shrink-0" strokeWidth={2} aria-hidden />
        )}
        {t(pinned ? "plan.review.pinned_note" : "plan.review.unpinned_note")}
      </p>
      {closureSize > 1 && (
        <p className="text-small text-ink-muted" data-testid="closure-hint">
          {t(pinned ? "plan.review.unpin_closure" : "plan.review.pin_closure", {
            count: closureSize,
          })}
        </p>
      )}
      <div className="flex flex-wrap gap-2">
        {!pinned && (
          <Button
            type="button"
            variant="outline"
            className={button}
            disabled={running}
            onClick={onSomethingElse}
          >
            <Repeat strokeWidth={1.5} aria-hidden />
            {t("plan.alt.something_else")}
          </Button>
        )}
        {commands?.canAsk && (
          <Button
            type="button"
            variant="outline"
            className={button}
            onClick={() => run("ask")}
          >
            <Sparkles strokeWidth={1.5} aria-hidden />
            {t("plan.detail.ask")}
          </Button>
        )}
        <Button
          type="button"
          variant="outline"
          className={button}
          onClick={() => {
            ;(pinned ? unlock : confirm).mutate(target)
            onClose()
          }}
        >
          {pinned ? (
            <LockOpen strokeWidth={1.5} aria-hidden />
          ) : (
            <Lock strokeWidth={1.5} aria-hidden />
          )}
          {t(pinned ? "plan.review.unpin" : "plan.review.pin")}
        </Button>
        <DropdownMenu modal={false}>
          <DropdownMenuTrigger asChild>
            <Button
              type="button"
              variant="outline"
              className={cn(button, "w-11 px-0 md:pointer-fine:w-9")}
              aria-label={t("plan.detail.more")}
              data-testid="detail-more"
            >
              <MoreHorizontal strokeWidth={1.5} aria-hidden />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent
            align="end"
            className="min-w-[230px] rounded-[12px] p-1.5"
          >
            {commands && (
              <>
                <DropdownMenuItem onSelect={() => run("move")}>
                  <MoveRight className={icon} strokeWidth={1.75} aria-hidden />
                  {t("plan.meal.move_to")}
                </DropdownMenuItem>
                <DropdownMenuItem onSelect={() => run("copy")}>
                  <Copy className={icon} strokeWidth={1.75} aria-hidden />
                  {t("plan.meal.copy_to")}
                </DropdownMenuItem>
                <DropdownMenuItem onSelect={() => run("routine")}>
                  <Bookmark className={icon} strokeWidth={1.75} aria-hidden />
                  {t("plan.sheet.save_routine")}
                </DropdownMenuItem>
              </>
            )}
            {cell.mainFoodId !== null && (
              <DropdownMenuSub>
                <DropdownMenuSubTrigger>
                  <ThumbsDown className={icon} strokeWidth={1.75} aria-hidden />
                  {t("plan.detail.not_mine")}
                </DropdownMenuSubTrigger>
                <DropdownMenuSubContent className="rounded-[12px] p-1.5">
                  {NOT_FOR_ME.map((reason) => (
                    <DropdownMenuItem
                      key={reason}
                      onSelect={() => {
                        notForMe.mutate({ id: cell.mainFoodId!, reason })
                        onClose()
                      }}
                    >
                      {t(`recipe_detail.not_for_me.${reason}`)}
                    </DropdownMenuItem>
                  ))}
                </DropdownMenuSubContent>
              </DropdownMenuSub>
            )}
            <DropdownMenuSeparator />
            <DropdownMenuItem
              variant="destructive"
              onSelect={() => {
                deletePlate.mutate(plate.id)
                onClose()
              }}
            >
              <Trash2 className="size-4" strokeWidth={1.75} aria-hidden />
              {t("plan.detail.remove")}
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </div>
    </section>
  )
}

function ComponentRow({
  plate,
  component: c,
  readOnly,
  onPick,
}: {
  plate: Plate
  component: PlateComponent
  readOnly: boolean
  onPick: (target: PickerTarget) => void
}) {
  const { t } = useTranslation()
  const update = useUpdateComponent()
  const remove = useRemoveComponent()
  const [portions, setPortions] = useState<number | null>(null)
  const recipe = useFood(c.kind === "composed" ? c.food_id : 0).data
  const prepAhead = recipe?.kind === "composed" ? recipe.prep_ahead : undefined

  return (
    <div className="flex flex-col gap-2">
      <div className="flex items-center gap-1">
        <span className="min-w-0 flex-1 font-heading text-h3 text-ink">
          {c.food_name}
          {c.to_try && <ToTryBadge className="ml-2 align-middle" />}
          <PrepAheadNote
            prepAhead={prepAhead}
            className="font-body block text-small font-normal text-ink-muted"
          />
        </span>
        {!readOnly && (
          <>
            <Button
              type="button"
              variant="ghost"
              className="size-11 md:pointer-fine:size-8"
              aria-label={t("plan.sheet.swap", { name: c.food_name })}
              onClick={() =>
                onPick({
                  kind: "swap",
                  plateId: plate.id,
                  componentId: c.id,
                  name: c.food_name,
                })
              }
            >
              <ArrowLeftRight strokeWidth={1.5} aria-hidden />
            </Button>
            <Button
              type="button"
              variant="ghost"
              className="size-11 md:pointer-fine:size-8"
              aria-label={t("plan.sheet.remove", { name: c.food_name })}
              disabled={remove.isPending}
              onClick={() =>
                remove.mutate({ plateId: plate.id, componentId: c.id })
              }
            >
              <X strokeWidth={1.5} aria-hidden />
            </Button>
          </>
        )}
      </div>
      {c.kind === "composed" ? (
        <div className="flex items-center justify-between gap-3">
          <span className="text-small text-ink-muted">
            {t("plan.sheet.portions_per_eater")}
          </span>
          <QuantityStepper
            label={t("plan.sheet.portions_per_eater_of", { name: c.food_name })}
            value={portions ?? c.portions ?? 1}
            min={0.25}
            max={10}
            step={0.25}
            disabled={readOnly}
            testId="sheet-portions"
            onChange={(next) => {
              setPortions(next)
              update.mutate(
                {
                  plateId: plate.id,
                  componentId: c.id,
                  input: { portions: next },
                },
                { onSettled: () => setPortions(null) }
              )
            }}
          />
        </div>
      ) : (
        <LeafQuantity
          // A saved amount remounts the draft from the server's value.
          key={`${c.amount}|${c.unit}`}
          plate={plate}
          component={c}
          readOnly={readOnly}
        />
      )}
    </div>
  )
}

/** A leaf's amount and unit per eater: edited as a draft, then saved. */
function LeafQuantity({
  plate,
  component: c,
  readOnly,
}: {
  plate: Plate
  component: PlateComponent
  readOnly: boolean
}) {
  const { t, i18n } = useTranslation()
  const food = useFood(c.food_id)
  const update = useUpdateComponent()
  const saved: QuantityUnitValue = {
    amount: c.amount ?? 1,
    unit: c.unit ?? "g",
  }
  const [draft, setDraft] = useState(saved)
  const dirty = draft.amount !== saved.amount || draft.unit !== saved.unit

  if (readOnly || !food.data) {
    return (
      <span className="text-small text-ink-muted tabular-nums">
        {formatAmount(saved.amount, i18n)}{" "}
        {t(`units.${saved.unit}`, { defaultValue: saved.unit })}
      </span>
    )
  }
  return (
    <div className="flex flex-col gap-2">
      <QuantityUnitInput food={food.data} value={draft} onChange={setDraft} />
      {dirty && (
        <Button
          type="button"
          className="h-11 self-start md:pointer-fine:h-9"
          disabled={update.isPending}
          onClick={() =>
            update.mutate({
              plateId: plate.id,
              componentId: c.id,
              input: { amount: draft.amount, unit: draft.unit },
            })
          }
        >
          {t("plan.sheet.update_amount")}
        </Button>
      )}
    </div>
  )
}

/** Inline warnings for this plate's batches, with "Cook N more" for a
 *  deficit (D13). */
function SessionWarnings({
  plate,
  sessions,
}: {
  plate: Plate
  sessions: Session[]
}) {
  const { t, i18n } = useTranslation()
  const update = useUpdateSession()
  const items: { session: Session; warning: SessionWarning }[] = []
  for (const s of sessions) {
    const onPlate = s.links.filter((l) => l.plate_id === plate.id)
    if (onPlate.length === 0) continue
    const cooksHere = onPlate.some((l) => l.kind === "fresh")
    for (const w of s.warnings) {
      if (w.plate_id === plate.id || (w.plate_id === null && cooksHere)) {
        items.push({ session: s, warning: w })
      }
    }
  }
  if (items.length === 0) return null

  return (
    <ul className="flex flex-col gap-2" data-testid="sheet-warnings">
      {items.map(({ session, warning }) => {
        const short = session.consumed - session.portions
        return (
          <li
            key={`${session.id}-${warning.code}-${warning.plate_id}`}
            className="flex flex-col gap-2 rounded-cell border border-warning/60 p-3"
          >
            <span className="flex items-start gap-2 text-small text-ink">
              <TriangleAlert
                className="mt-0.5 size-4 shrink-0 text-warning"
                strokeWidth={2}
                aria-hidden
              />
              {t(`plan.warning.${warning.code}`, {
                name: session.food_name,
                count: short,
                amount: formatAmount(short, i18n),
              })}
            </span>
            {warning.code === "deficit" && short > 0 && (
              <Button
                type="button"
                variant="outline"
                className="h-11 self-start md:pointer-fine:h-9"
                disabled={update.isPending}
                onClick={() =>
                  update.mutate({
                    id: session.id,
                    input: {
                      portions: session.consumed,
                      frozen_portions: Math.min(
                        session.frozen_portions,
                        session.consumed
                      ),
                      note: session.note,
                    },
                  })
                }
              >
                {t("plan.warning.cook_more", {
                  count: formatAmount(short, i18n),
                })}
              </Button>
            )}
          </li>
        )
      })}
    </ul>
  )
}

/** kcal, protein, fat and carbs for one eater: composed foods per portion
 *  × portions, leaves per 100 g × grams. Eaters do not change it. */
function Macros({ components }: { components: PlateComponent[] }) {
  const { t, i18n } = useTranslation()
  const ids = [...new Set(components.map((c) => c.food_id))]
  const macros = useFoodMacros(ids)
  if (!macros.data) return null
  const total = plateMacros(components, macros.data.foods)
  const g = t("units.g")
  const cells = [
    { value: total.kcal, unit: t("units.kcal"), label: null, id: "sheet-kcal" },
    { value: total.protein, unit: g, label: t("plan.sheet.protein") },
    { value: total.carbs, unit: g, label: t("plan.sheet.carbs") },
    { value: total.fat, unit: g, label: t("plan.sheet.fat") },
  ]
  return (
    <section aria-labelledby="sheet-macros" className="flex flex-col gap-2">
      <h3
        id="sheet-macros"
        className="font-sans text-small font-semibold text-ink"
      >
        {t("plan.sheet.macros")}
      </h3>
      <dl className="grid grid-cols-4 gap-2 max-sm:grid-cols-2">
        {cells.map((c) => (
          <div
            key={c.unit + (c.label ?? "")}
            className="flex flex-col rounded-[10px] border border-line px-3 py-2"
          >
            <dt className="order-last text-[12px] text-ink-muted">
              {c.label ?? t("plan.sheet.energy")}
            </dt>
            <dd
              className="text-[17px] font-semibold whitespace-nowrap text-ink tabular-nums"
              data-testid={c.id}
            >
              {formatNumber(c.value, i18n)}
              <span className="text-[13px] font-normal text-ink-muted">
                {" "}
                {c.unit}
              </span>
            </dd>
          </div>
        ))}
      </dl>
    </section>
  )
}

/** The plate note, saved on blur and, if still unsaved, when the sheet
 *  closes: Escape unmounts the sheet without a blur. */
function NoteField({ plate, readOnly }: { plate: Plate; readOnly: boolean }) {
  const { t } = useTranslation()
  const { mutate } = useUpdatePlate()
  const [draft, setDraft] = useState(plate.note ?? "")
  // What the server holds, or the last value sent: never send it twice.
  const saved = useRef(plate.note)
  const latest = useRef({ draft, readOnly })
  useEffect(() => {
    latest.current = { draft, readOnly }
  })

  const save = useCallback(
    (text: string) => {
      const note = text.trim() || null
      if (note === saved.current) return
      saved.current = note
      mutate({ id: plate.id, input: { note } })
    },
    [mutate, plate.id]
  )

  useEffect(
    () => () => {
      if (!latest.current.readOnly) save(latest.current.draft)
    },
    [save]
  )

  return (
    <label className="flex flex-col gap-1">
      <span className="font-sans text-small font-semibold text-ink">
        {t("plan.sheet.note")}
      </span>
      <Textarea
        value={draft}
        onChange={(e) => setDraft(e.target.value)}
        readOnly={readOnly}
        rows={2}
        placeholder={t("plan.sheet.note_placeholder")}
        data-testid="sheet-note"
        onBlur={() => save(draft)}
      />
    </label>
  )
}

/** "Wie war's?" (D15): Lecker or Nicht nochmal from the meal's day on (a
 *  second press takes it back); before that a hint. */
function FeedbackBox({ plate, canRate }: { plate: Plate; canRate: boolean }) {
  const { t } = useTranslation()
  const record = useRecordFeedback()
  const clear = useClearFeedback()
  const current = plate.feedback?.status ?? null
  const busy = record.isPending || clear.isPending
  return (
    <section
      aria-labelledby="sheet-feedback"
      className="flex flex-col gap-2 rounded-[12px] bg-panel-sunken px-4 py-3"
    >
      <h3
        id="sheet-feedback"
        className="font-sans text-small font-semibold text-ink"
      >
        {t("plan.sheet.feedback")}
      </h3>
      {!canRate ? (
        <p className="text-small text-ink-muted" data-testid="feedback-later">
          {t("plan.detail.rate_later")}
        </p>
      ) : (
        <div className="flex flex-wrap gap-2">
          {FEEDBACK.map((status) => {
            const active = current === status
            return (
              <button
                key={status}
                type="button"
                aria-pressed={active}
                disabled={busy}
                data-testid={`feedback-${status}`}
                onClick={() =>
                  active
                    ? clear.mutate(plate.id)
                    : record.mutate({ plateId: plate.id, input: { status } })
                }
                className={cn(
                  "inline-flex min-h-11 items-center rounded-full border px-4 text-small transition-colors duration-150 ease-out focus-visible:ring-2 focus-visible:ring-accent focus-visible:ring-offset-2 focus-visible:ring-offset-panel focus-visible:outline-none disabled:opacity-60 md:pointer-fine:min-h-9",
                  active
                    ? "border-accent bg-accent text-on-accent"
                    : "border-line bg-panel text-ink hover:bg-panel-sunken"
                )}
              >
                {t(`plan.feedback.${status}`)}
              </button>
            )
          })}
        </div>
      )}
    </section>
  )
}
