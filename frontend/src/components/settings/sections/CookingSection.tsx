import { Fragment, useMemo } from "react"
import { useTranslation } from "react-i18next"

import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { newDishesPerWeek } from "@/lib/chef-settings"
import { useKitchen } from "@/lib/queries/kitchen"
import { useSettingItems } from "@/lib/queries/settings"
import { usePatchSlot, useTimeSlots } from "@/lib/queries/slots"
import { slotLabel } from "@/lib/slot-label"

import {
  NumberField,
  OptionCards,
  SettingNote,
  SettingsGroup,
  Stepper,
  Switch,
} from "../controls"
import { cookDaysText, NO_DAY_LIMIT, WEEK } from "../cooking-days"
import {
  useSavedNote,
  useSettingField,
  type SettingField,
} from "../setting-field"
import { SettingRow } from "../SettingRow"
import { useCookingConflicts } from "../use-cooking-conflicts"
import { SectionSkeleton } from "./HouseholdSection"

type AnchorValue = "today" | "next_shopping_day"

const ANCHORS: AnchorValue[] = ["today", "next_shopping_day"]

/** `plan.max_dish_meals_per_day`; "3" is no limit. */
const DAY_DISH_LIMITS = ["1", "2", "3"]

/** `same_dish_days` of a meal; 0 leaves it to the planner. */
const SAME_DISH_DAYS = [0, 2, 3, 4, 5]

/** Leftovers past this many days get the food-safety warning. */
const SAFE_KEEP_DAYS = 4

// 2023-01-02 is a known Monday; offset i (0=Mon…6=Sun) gives the right date.
function localWeekdayName(i: number, locale: string): string {
  return new Intl.DateTimeFormat(locale, { weekday: "long" }).format(
    new Date(2023, 0, 2 + i)
  )
}

export function CookingSection() {
  const { data } = useSettingItems()
  if (!data) return <SectionSkeleton />
  return <CookingFields />
}

function CookingFields() {
  const { t, i18n } = useTranslation()

  const occasions = useSettingField("plan.max_cook_occasions_per_day", "1")
  const weekDays = useSettingField(
    "plan.max_cook_days_per_week",
    String(NO_DAY_LIMIT)
  )
  const batch = useSettingField("plan.batch_cooking", "true")
  const variation = useSettingField("chef.batch_variation", "true")
  const keep = useSettingField("plan.default_keep_days", "3")
  const freezing = useSettingField("plan.freezing_enabled", "false")
  const freezerKeep = useSettingField("plan.freezer_keep_days", "90")
  const variety = useSettingField("plan.variety_weeks", "3")
  const maxDish = useSettingField("plan.max_dish_meals_per_week", "3")
  const dayDish = useSettingField("plan.max_dish_meals_per_day", "3")
  const exploreField = useSettingField("chef.new_dishes_per_week", "1")
  const { data: items } = useSettingItems()
  const explore = { ...exploreField, value: String(newDishesPerWeek(items)) }
  const shopping = useSettingField("plan.shopping_day", "0")
  const anchor = useSettingField("plan.anchor", "next_shopping_day")

  // Locale-aware weekday names, 0=Monday…6=Sunday.
  const weekdayOptions = useMemo(
    () =>
      Array.from({ length: 7 }, (_, i) => ({
        value: String(i),
        label: localWeekdayName(i, i18n.language),
      })),
    [i18n.language]
  )

  const { data: kitchen } = useKitchen()
  const conflicts = useCookingConflicts()
  // The kitchen is worth the way only when its days are the reason.
  const kitchenLink =
    kitchen && kitchen.cook_days.length < WEEK.length && !conflicts.limited
      ? "kitchen"
      : undefined
  const weekLimit = Number(weekDays.value)

  const days = (count: number) => t("settings_page.days", { count })
  const weeks = (count: number) => t("settings_page.weeks", { count })

  const keepDays = Number(keep.value)
  const shoppingDayName = localWeekdayName(
    Number(shopping.value),
    i18n.language
  )
  const planAnchor = anchor.value as AnchorValue
  const batchOn = batch.value === "true"
  const variationOn = variation.value === "true"
  const freezingOn = freezing.value === "true"

  return (
    <div className="flex flex-col gap-10">
      <SettingsGroup title={t("settings_page.cooking.cooking_group")}>
        <StepperRow
          field={occasions}
          label={t("settings_page.cooking.occasions_label")}
          effectKey="settings_page.cooking.occasions_effect"
          min={1}
          max={3}
        />
        <SettingRow
          label={t("settings_page.cooking.week_days_label")}
          description={cookDaysText(
            t,
            weekLimit >= NO_DAY_LIMIT
              ? t("settings_page.cooking.week_days_effect_none")
              : t("settings_page.cooking.week_days_effect", {
                  count: weekLimit,
                }),
            weekLimit
          )}
          item={weekDays.item}
          onClearOverride={weekDays.clear}
          saved={weekDays.saved}
        >
          <Stepper
            label={t("settings_page.cooking.week_days_label")}
            value={weekLimit}
            min={1}
            max={NO_DAY_LIMIT}
            format={(n) =>
              n >= NO_DAY_LIMIT
                ? t("settings_page.cooking.week_days_none")
                : String(n)
            }
            onChange={(next) => weekDays.save(String(next))}
          />
          <SettingNote tone="info" link="kitchen" testId="week-days-conflict">
            {conflicts.limitWithoutEffect}
          </SettingNote>
        </SettingRow>
        <SettingRow
          label={t("settings_page.cooking.batch_label")}
          description={t(
            batchOn
              ? "settings_page.cooking.batch_effect_on"
              : "settings_page.cooking.batch_effect_off"
          )}
          item={batch.item}
          onClearOverride={batch.clear}
          saved={batch.saved}
          htmlFor="setting-batch-cooking"
        >
          <Switch
            id="setting-batch-cooking"
            checked={batchOn}
            onChange={(next) => batch.save(String(next))}
          />
          <SettingNote link={kitchenLink} testId="batch-conflict">
            {conflicts.noLeftovers}
          </SettingNote>
        </SettingRow>
        <SettingRow
          label={t("settings_page.cooking.batch_variation_label")}
          description={t(
            variationOn
              ? "settings_page.cooking.batch_variation_effect_on"
              : "settings_page.cooking.batch_variation_effect_off"
          )}
          item={variation.item}
          onClearOverride={variation.clear}
          saved={variation.saved}
          htmlFor="setting-batch-variation"
        >
          <Switch
            id="setting-batch-variation"
            checked={variationOn}
            onChange={(next) => variation.save(String(next))}
          />
        </SettingRow>
      </SettingsGroup>

      <SettingsGroup title={t("settings_page.cooking.leftovers_group")}>
        <StepperRow
          field={keep}
          label={t("settings_page.cooking.keep_label")}
          effectKey="settings_page.cooking.keep_effect"
          min={1}
          max={7}
          format={days}
        >
          <SettingNote testId="keep-days-warning">
            {keepDays > SAFE_KEEP_DAYS &&
              t("settings_page.cooking.keep_warning")}
          </SettingNote>
        </StepperRow>
        <TakesLeftoversRow>
          <SettingNote link={kitchenLink} testId="takes-leftovers-conflict">
            {conflicts.freshMeals}
          </SettingNote>
          <SettingNote testId="sessions-conflict">
            {conflicts.waitingMeals}
          </SettingNote>
        </TakesLeftoversRow>
        <SameDishRow>
          <SettingNote tone="info" testId="same-dish-batch-conflict">
            {conflicts.sameDishWithoutEffect}
          </SettingNote>
          <SettingNote testId="same-dish-keep-conflict">
            {conflicts.sameDishTooLong}
          </SettingNote>
        </SameDishRow>
        <SettingRow
          label={t("settings_page.cooking.freezing_label")}
          description={t(
            freezingOn
              ? "settings_page.cooking.freezing_effect_on"
              : "settings_page.cooking.freezing_effect_off"
          )}
          item={freezing.item}
          onClearOverride={freezing.clear}
          saved={freezing.saved}
          htmlFor="setting-freezing"
        >
          <Switch
            id="setting-freezing"
            checked={freezingOn}
            onChange={(next) => freezing.save(String(next))}
          />
          <SettingNote link={kitchenLink} testId="freezing-conflict">
            {conflicts.tooLongBreak}
          </SettingNote>
        </SettingRow>
        {freezingOn && (
          <SettingRow
            label={t("settings_page.cooking.freezer_keep_label")}
            description={t("settings_page.cooking.freezer_keep_effect", {
              count: Number(freezerKeep.value),
            })}
            item={freezerKeep.item}
            onClearOverride={freezerKeep.clear}
            saved={freezerKeep.saved}
            htmlFor="setting-freezer-keep"
          >
            <NumberField
              id="setting-freezer-keep"
              value={Number(freezerKeep.value)}
              min={1}
              max={365}
              suffix={t("settings_page.days_unit", {
                count: Number(freezerKeep.value),
              })}
              onCommit={(n) => freezerKeep.save(String(n))}
              testId="freezer-keep-input"
            />
          </SettingRow>
        )}
      </SettingsGroup>

      <SettingsGroup title={t("settings_page.cooking.variety_group")}>
        <StepperRow
          field={variety}
          label={t("settings_page.cooking.variety_label")}
          effectKey="settings_page.cooking.variety_effect"
          min={0}
          max={8}
          format={weeks}
        />
        <StepperRow
          field={explore}
          label={t("settings_page.cooking.explore_label")}
          effectKey="settings_page.cooking.explore_effect"
          min={0}
          max={3}
        />
        <StepperRow
          field={maxDish}
          label={t("settings_page.cooking.max_dish_label")}
          effectKey="settings_page.cooking.max_dish_effect"
          min={1}
          max={14}
        />
        <SettingRow
          label={t("settings_page.cooking.day_dish_label")}
          description={t(
            `settings_page.cooking.day_dish_effect.${dayDish.value}`
          )}
          item={dayDish.item}
          onClearOverride={dayDish.clear}
          saved={dayDish.saved}
        >
          <OptionCards
            name="day-dish"
            legend={t("settings_page.cooking.day_dish_label")}
            columns={3}
            options={DAY_DISH_LIMITS.map((value) => ({
              value,
              label: t(`settings_page.cooking.day_dish.${value}`),
            }))}
            value={dayDish.value}
            onChange={dayDish.save}
          />
        </SettingRow>
      </SettingsGroup>

      <SettingsGroup title={t("settings_page.cooking.calendar_group")}>
        <SettingRow
          label={t("settings.shopping_day")}
          description={t("settings_page.cooking.shopping_effect", {
            day: shoppingDayName,
          })}
          item={shopping.item}
          onClearOverride={shopping.clear}
          saved={shopping.saved}
        >
          <ChoiceSelect
            value={shopping.value}
            onChange={shopping.save}
            options={weekdayOptions}
            testId="plan-shopping-day-select"
            label={t("settings.shopping_day")}
          />
        </SettingRow>

        <SettingRow
          label={t("settings.plan_anchor")}
          description={t(`settings_page.cooking.anchor_effect.${planAnchor}`, {
            day: shoppingDayName,
          })}
          item={anchor.item}
          onClearOverride={anchor.clear}
          saved={anchor.saved}
        >
          <fieldset className="flex flex-col gap-1">
            <legend className="sr-only">{t("settings.plan_anchor")}</legend>
            {ANCHORS.map((value) => (
              <label
                key={value}
                className="flex min-h-11 cursor-pointer items-center gap-3 md:min-h-9"
                data-testid={`plan-anchor-option-${value}`}
              >
                <input
                  type="radio"
                  name="plan-anchor"
                  value={value}
                  checked={planAnchor === value}
                  onChange={() => anchor.save(value)}
                  className="size-4 accent-accent"
                  data-testid={`plan-anchor-radio-${value}`}
                />
                <span className="text-body text-ink">
                  {t(`settings.plan_anchor_${value}`)}
                </span>
              </label>
            ))}
          </fieldset>
        </SettingRow>
      </SettingsGroup>
    </div>
  )
}

/** Which meals may eat from a batch: a switch per active meal. */
function TakesLeftoversRow({ children }: { children: React.ReactNode }) {
  const { t } = useTranslation()
  const { data: slots } = useTimeSlots(true)
  const patchSlot = usePatchSlot()
  const { saved, markSaved } = useSavedNote()
  if (!slots || slots.items.length === 0) return null
  return (
    <SettingRow
      label={t("settings_page.cooking.takes_label")}
      description={t("settings_page.cooking.takes_effect")}
      saved={saved}
    >
      <fieldset>
        <legend className="sr-only">
          {t("settings_page.cooking.takes_label")}
        </legend>
        <ul className="flex flex-col">
          {slots.items.map((s) => {
            const id = `takes-leftovers-${s.id}`
            return (
              <li key={s.id} className="flex items-center gap-3">
                <Switch
                  id={id}
                  checked={s.takes_batch !== false}
                  onChange={(next) =>
                    patchSlot(s.id, { takes_batch: next }, markSaved)
                  }
                />
                <label
                  htmlFor={id}
                  className="cursor-pointer py-2 text-body text-ink"
                >
                  {slotLabel(t, s.name_key)}
                </label>
              </li>
            )
          })}
        </ul>
      </fieldset>
      {children}
    </SettingRow>
  )
}

/** For how many days in a row a meal eats one dish: a choice per active lunch
 *  or dinner, not available for one that takes no leftovers. */
function SameDishRow({ children }: { children: React.ReactNode }) {
  const { t } = useTranslation()
  const { data: slots } = useTimeSlots(true)
  const patchSlot = usePatchSlot()
  const { saved, markSaved } = useSavedNote()
  const meals = slots?.items.filter((s) => s.kind === "meal") ?? []
  if (meals.length === 0) return null
  return (
    <SettingRow
      label={t("settings_page.cooking.same_dish_label")}
      description={t("settings_page.cooking.same_dish_effect")}
      saved={saved}
    >
      <fieldset>
        <legend className="sr-only">
          {t("settings_page.cooking.same_dish_label")}
        </legend>
        <div className="grid grid-cols-[auto_minmax(0,12rem)] items-center justify-start gap-x-4 gap-y-2">
          {meals.map((s) => {
            const id = `same-dish-days-${s.id}`
            const fresh = s.takes_batch === false
            const label = slotLabel(t, s.name_key)
            return (
              <Fragment key={s.id}>
                <label htmlFor={id} className="text-body text-ink">
                  {label}
                </label>
                <ChoiceSelect
                  id={id}
                  testId={id}
                  label={label}
                  disabled={fresh}
                  describedBy={fresh ? `${id}-why` : undefined}
                  value={String(s.same_dish_days ?? 0)}
                  onChange={(next) =>
                    patchSlot(s.id, { same_dish_days: Number(next) }, markSaved)
                  }
                  options={SAME_DISH_DAYS.map((count) => ({
                    value: String(count),
                    label:
                      count === 0
                        ? t("settings_page.cooking.same_dish_none")
                        : t("settings_page.days", { count }),
                  }))}
                />
              </Fragment>
            )
          })}
        </div>
      </fieldset>
      {meals
        .filter((s) => s.takes_batch === false)
        .map((s) => (
          <p
            key={s.id}
            id={`same-dish-days-${s.id}-why`}
            className="text-small text-ink-muted"
          >
            {t("settings_page.cooking.same_dish_fresh", {
              meal: slotLabel(t, s.name_key),
            })}
          </p>
        ))}
      {children}
    </SettingRow>
  )
}

/** A setting edited with − / +, whose effect line takes the count. */
function StepperRow({
  field,
  label,
  effectKey,
  min,
  max,
  format,
  children,
}: {
  field: SettingField
  label: string
  effectKey: string
  min: number
  max: number
  format?: (value: number) => string
  children?: React.ReactNode
}) {
  const { t } = useTranslation()
  const value = Number(field.value)
  return (
    <SettingRow
      label={label}
      description={t(effectKey, { count: value })}
      item={field.item}
      onClearOverride={field.clear}
      saved={field.saved}
    >
      <Stepper
        label={label}
        value={value}
        min={min}
        max={max}
        format={format}
        onChange={(next) => field.save(String(next))}
      />
      {children}
    </SettingRow>
  )
}

function ChoiceSelect({
  value,
  onChange,
  options,
  testId,
  label,
  id,
  disabled,
  describedBy,
}: {
  value: string
  onChange: (value: string) => void
  options: { value: string; label: string }[]
  testId: string
  label: string
  id?: string
  disabled?: boolean
  describedBy?: string
}) {
  return (
    <Select value={value} onValueChange={onChange} disabled={disabled}>
      <SelectTrigger
        id={id}
        className="w-full max-w-60 pointer-coarse:data-[size=default]:h-11"
        data-testid={testId}
        aria-label={label}
        aria-describedby={describedBy}
      >
        <SelectValue />
      </SelectTrigger>
      <SelectContent>
        <SelectGroup>
          {options.map((opt) => (
            <SelectItem
              key={opt.value}
              value={opt.value}
              className="pointer-coarse:min-h-11"
            >
              {opt.label}
            </SelectItem>
          ))}
        </SelectGroup>
      </SelectContent>
    </Select>
  )
}
