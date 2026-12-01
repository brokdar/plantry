import { ChevronRight } from "lucide-react"
import { useId, useState } from "react"
import { useTranslation } from "react-i18next"

import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import {
  ACTIVITY_LEVELS,
  type ActivityLevel,
  type Goal,
  type Profile,
  type ProfileInput,
  type Sex,
} from "@/lib/api/profile"
import {
  defaultProteinGPerKg,
  estimateKcal,
  type KcalEstimate,
} from "@/lib/nutrition-estimate"
import { macroSumValid } from "@/lib/nutrition-targets"

import { OptionCards } from "./controls"

/*
 * The nutrition block of Settings → You & household and the setup wizard:
 * one decision read top down, goal → daily kcal target → details (body data,
 * protein, fat and carbs). The goal and the target are one profile, so the
 * planner, the board and the assistant all judge the same numbers.
 */

/** Goals in the order people read them: less, same, more. */
const GOAL_ORDER: readonly Goal[] = ["lose", "maintain", "gain"]

/** The nutrition goal as three cards. */
export function GoalPicker({
  value,
  onChange,
}: {
  value: Goal
  onChange: (next: Goal) => void
}) {
  const { t } = useTranslation()
  return (
    <OptionCards
      name="nutrition-goal-mode"
      legend={t("settings_page.household.policy.goal_label")}
      value={value}
      onChange={onChange}
      columns={3}
      options={GOAL_ORDER.map((g) => ({
        value: g,
        label: t(`settings_page.household.policy.goal.${g}`),
      }))}
    />
  )
}

/** A whole or decimal number that saves on blur; empty clears it. A value
 *  outside min..max, or one `accept` refuses, is dropped and the stored value
 *  shows again. */
function NumberField({
  label,
  value,
  unit,
  min,
  max,
  step,
  placeholder,
  onCommit,
  accept,
  emphasis = false,
}: {
  label: string
  value: number | null
  unit?: string
  min: number
  max: number
  step: number
  placeholder?: string
  onCommit: (next: number | null) => void
  accept?: (next: number | null) => boolean
  /** The label reads as a step heading (the daily target). */
  emphasis?: boolean
}) {
  const [draft, setDraft] = useState<string | null>(null)
  const text = draft ?? (value == null ? "" : String(value))

  function commit() {
    if (draft == null) return
    setDraft(null)
    const next = draft.trim() === "" ? null : Number(draft)
    if (next === value) return
    if (next != null && !(Number.isFinite(next) && next >= min && next <= max))
      return
    if (accept && !accept(next)) return
    onCommit(next)
  }

  return (
    <label className="flex flex-col gap-1">
      <span
        className={
          emphasis
            ? "text-body font-semibold text-ink"
            : "text-small text-ink-muted"
        }
      >
        {label}
      </span>
      <span className="flex items-center gap-2">
        <Input
          type="number"
          inputMode="decimal"
          min={min}
          max={max}
          step={step}
          value={text}
          placeholder={placeholder}
          onChange={(e) => setDraft(e.target.value)}
          onBlur={commit}
          onKeyDown={(e) => {
            if (e.key === "Enter") e.currentTarget.blur()
          }}
          className="w-28 tabular-nums pointer-coarse:h-11"
        />
        {unit && <span className="text-small text-ink-muted">{unit}</span>}
      </span>
    </label>
  )
}

/**
 * The daily kcal target: the user's own number. With an estimate it offers
 * the estimate for the goal as a suggestion with a one-click apply; it never
 * writes the suggestion by itself, so a typed target stays until the user
 * takes the suggestion.
 */
export function KcalTargetField({
  value,
  estimate,
  missingHint,
  onCommit,
}: {
  value: number | null
  estimate: KcalEstimate | null
  /** Shown when there is no estimate (null: nothing). */
  missingHint?: string
  onCommit: (next: number | null) => void
}) {
  const { t, i18n } = useTranslation()
  const nf = new Intl.NumberFormat(i18n.language)

  return (
    <div className="flex flex-col gap-2">
      <NumberField
        label={t("settings_page.household.policy.target_label")}
        emphasis
        unit={t("units.kcal")}
        value={value}
        min={1}
        max={10000}
        step={10}
        placeholder={t("profile.kcal_target_placeholder")}
        onCommit={onCommit}
      />
      <div data-testid="kcal-suggestion" className="flex flex-col gap-1">
        {estimate ? (
          <>
            {estimate.target === value ? (
              <p className="text-small text-ink">
                {t("settings_page.household.policy.suggestion_matches", {
                  target: nf.format(estimate.target),
                })}
              </p>
            ) : (
              <p className="flex flex-wrap items-center gap-x-3 gap-y-1 text-body text-ink">
                <span className="tabular-nums">
                  {t("settings_page.household.policy.suggestion", {
                    target: nf.format(estimate.target),
                  })}
                </span>
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  className="pointer-coarse:h-11"
                  onClick={() => onCommit(estimate.target)}
                >
                  {t("settings_page.household.policy.suggestion_apply")}
                </Button>
              </p>
            )}
            <p className="text-small text-ink-muted">
              {t("settings_page.household.policy.suggestion_basis", {
                maintenance: nf.format(estimate.maintenance),
              })}
            </p>
          </>
        ) : (
          missingHint && (
            <p className="text-small text-ink-muted">{missingHint}</p>
          )
        )}
      </div>
    </div>
  )
}

/** One step of the block: a small heading over its controls. */
function Step({
  title,
  hint,
  children,
}: {
  title: string
  hint?: string
  children: React.ReactNode
}) {
  const id = useId()
  return (
    <section aria-labelledby={id} className="flex flex-col gap-3">
      <div className="flex flex-col gap-0.5">
        <h3 id={id} className="text-body font-semibold text-ink">
          {title}
        </h3>
        {hint && <p className="text-small text-ink-muted">{hint}</p>}
      </div>
      {children}
    </section>
  )
}

const UNSET = "unset"

/**
 * Settings → You & household: goal, daily kcal target with the estimate as
 * suggestion, optional body data, exactly one protein control (g per kg with
 * a weight, else a share of the kcal) and fat and carbs behind a disclosure.
 * Every field saves on its own.
 */
export function NutritionFields({
  profile,
  onSave,
}: {
  profile: Profile
  onSave: (input: ProfileInput) => void
}) {
  const { t, i18n } = useTranslation()
  const nf = new Intl.NumberFormat(i18n.language, { maximumFractionDigits: 1 })
  const [macroError, setMacroError] = useState(false)
  const estimate = estimateKcal(profile, profile.goal)
  const weight = profile.weight_kg
  const factor = defaultProteinGPerKg(profile.goal)
  const effectiveFactor = profile.protein_g_per_kg ?? factor

  // The server refuses shares over 100 % together; say so instead of a toast.
  const macroFits =
    (key: "protein_pct" | "fat_pct" | "carbs_pct") => (next: number | null) => {
      const ok = macroSumValid({ ...profile, [key]: next })
      setMacroError(!ok)
      return ok
    }
  const macroErrorLine = macroError && (
    <p role="alert" className="text-small text-danger">
      {t("settings_page.household.macro_sum_invalid")}
    </p>
  )

  return (
    <div className="flex flex-col gap-6">
      <GoalPicker value={profile.goal} onChange={(goal) => onSave({ goal })} />

      <KcalTargetField
        value={profile.kcal_target}
        estimate={estimate}
        missingHint={t("settings_page.household.policy.estimate_missing")}
        onCommit={(kcal_target) => onSave({ kcal_target })}
      />

      <Step
        title={t("settings_page.household.policy.body_label")}
        hint={t("settings_page.household.policy.body_effect")}
      >
        <div className="flex flex-wrap gap-x-6 gap-y-3">
          <NumberField
            label={t("settings_page.household.policy.weight")}
            unit={t("units.kg")}
            value={weight}
            min={20}
            max={500}
            step={0.1}
            onCommit={(weight_kg) => onSave({ weight_kg })}
          />
          <NumberField
            label={t("settings_page.household.policy.height")}
            unit={t("units.cm")}
            value={profile.height_cm}
            min={50}
            max={280}
            step={1}
            onCommit={(height_cm) => onSave({ height_cm })}
          />
          <NumberField
            label={t("settings_page.household.policy.birth_year")}
            value={profile.birth_year}
            min={1900}
            max={new Date().getFullYear()}
            step={1}
            onCommit={(birth_year) => onSave({ birth_year })}
          />
        </div>
        <OptionCards
          name="body-sex"
          showLegend
          legend={t("settings_page.household.policy.sex_label")}
          value={(profile.sex ?? UNSET) as Sex | typeof UNSET}
          onChange={(v) => onSave({ sex: v === UNSET ? null : v })}
          columns={3}
          options={[
            {
              value: "female" as const,
              label: t("settings_page.household.policy.sex.female"),
            },
            {
              value: "male" as const,
              label: t("settings_page.household.policy.sex.male"),
            },
            {
              value: UNSET,
              label: t("settings_page.household.policy.sex.unset"),
            },
          ]}
        />
        <OptionCards
          name="body-activity"
          showLegend
          legend={t("settings_page.household.policy.activity_label")}
          value={
            profile.activity_level == null
              ? null
              : String(profile.activity_level)
          }
          onChange={(v) =>
            onSave({ activity_level: Number(v) as ActivityLevel })
          }
          columns={3}
          options={ACTIVITY_LEVELS.map((a) => ({
            value: String(a),
            label: t(
              `settings_page.household.policy.activity.${String(a).replace(".", "_")}`
            ),
            detail: <span>{`× ${a}`}</span>,
          }))}
        />
      </Step>

      <Step title={t("settings_page.household.policy.protein_label")}>
        {weight != null ? (
          <>
            <NumberField
              label={t("settings_page.household.policy.protein_per_kg")}
              unit="g/kg"
              value={profile.protein_g_per_kg}
              placeholder={nf.format(factor)}
              min={0.8}
              max={2.2}
              step={0.1}
              onCommit={(protein_g_per_kg) => onSave({ protein_g_per_kg })}
            />
            <p className="text-small text-ink-muted tabular-nums">
              {t(
                profile.protein_g_per_kg == null
                  ? "settings_page.household.policy.protein_per_kg_default"
                  : "settings_page.household.policy.protein_per_kg_set",
                {
                  factor: nf.format(factor),
                  grams: Math.round(effectiveFactor * weight),
                }
              )}
            </p>
          </>
        ) : (
          <>
            <NumberField
              label={t("profile.protein_pct")}
              unit="%"
              value={profile.protein_pct}
              min={0}
              max={100}
              step={1}
              accept={macroFits("protein_pct")}
              onCommit={(protein_pct) => onSave({ protein_pct })}
            />
            <p className="text-small text-ink-muted">
              {t("settings_page.household.policy.protein_pct_hint")}
            </p>
          </>
        )}
      </Step>

      <details
        className="group flex flex-col"
        open={profile.fat_pct != null || profile.carbs_pct != null}
      >
        <summary className="flex min-h-11 w-fit cursor-pointer list-none items-center gap-1.5 rounded-cell text-body font-semibold text-ink [&::-webkit-details-marker]:hidden">
          <ChevronRight
            className="size-4 text-ink-muted transition-transform duration-150 ease-out group-open:rotate-90"
            strokeWidth={1.5}
            aria-hidden
          />
          {t("settings_page.household.policy.advanced_label")}
        </summary>
        <div className="flex flex-col gap-3 pt-2 pl-5.5">
          <p className="text-small text-ink-muted">
            {t("settings_page.household.policy.advanced_hint")}
          </p>
          <div className="flex flex-wrap gap-x-6 gap-y-3">
            <NumberField
              label={t("profile.fat_pct")}
              unit="%"
              value={profile.fat_pct}
              min={0}
              max={100}
              step={1}
              accept={macroFits("fat_pct")}
              onCommit={(fat_pct) => onSave({ fat_pct })}
            />
            <NumberField
              label={t("profile.carbs_pct")}
              unit="%"
              value={profile.carbs_pct}
              min={0}
              max={100}
              step={1}
              accept={macroFits("carbs_pct")}
              onCommit={(carbs_pct) => onSave({ carbs_pct })}
            />
          </div>
        </div>
      </details>
      {macroErrorLine}
    </div>
  )
}
