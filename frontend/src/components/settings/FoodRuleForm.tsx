import { useEffect, useId, useRef, useState } from "react"
import { useTranslation } from "react-i18next"

import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import {
  FOOD_CLASSES,
  WEEKDAYS,
  type FoodClass,
  type FoodRule,
  type Weekday,
} from "@/lib/api/food-rules"
import type { TimeSlot } from "@/lib/api/slots"
import {
  foodClassOf,
  foodRuleSentence,
  isWholeMeal,
} from "@/lib/food-rule-text"
import { FoodRuleRefused, useSaveFoodRule } from "@/lib/queries/food-rules"
import { slotLabel } from "@/lib/slot-label"
import { cn } from "@/lib/utils"

import { OptionCards } from "./controls"

const MAX_FOOD = 60
const ANY_MEAL = "any"

/** What the rule is about: a class, or the words of a dish or ingredient. */
type Topic = FoodClass | "words"

/** Writes one food rule, new or an existing one (`rule`), and says it as a
 *  sentence before it is saved. A refusal stays beside its field. */
export function FoodRuleForm({
  rule,
  slots,
  onClose,
}: {
  rule?: FoodRule
  slots: TimeSlot[]
  onClose: () => void
}) {
  const { t, i18n } = useTranslation()
  const id = useId()
  const save = useSaveFoodRule()
  // As it was when the form opened: a save changes the list before the form
  // closes.
  const [was] = useState(rule)
  const stored = was && FOOD_CLASSES.find((c) => c === was.food)
  const [kind, setKind] = useState(was?.rule ?? "never")
  const [topic, setTopic] = useState<Topic | null>(
    was ? (stored ?? "words") : null
  )
  const [words, setWords] = useState(was && !stored ? was.food : "")
  const [days, setDays] = useState<Weekday[]>(was?.weekdays ?? [])
  const [slotId, setSlotId] = useState(was?.slot_id ?? null)

  const formRef = useRef<HTMLFormElement>(null)
  useEffect(() => formRef.current?.focus(), [])

  const typed = topic === "words" ? words.trim() : (topic ?? "")
  const next: FoodRule = {
    rule: kind,
    food: foodClassOf(typed) ?? typed,
    weekdays: days,
    slot_id: slotId,
  }
  const daily = kind === "never" || isWholeMeal(next.food)

  const refused = save.error instanceof FoodRuleRefused ? save.error : null
  const reason = refused?.messageKey.replace("error.food_rule.", "")
  const other = refused?.other
  const refusal =
    reason === "too_many"
      ? t("error.food_rule.too_many")
      : reason &&
        t(`settings_page.taste.rules.refused.${reason}`, {
          rule: other && foodRuleSentence(other, slots, i18n),
        })
  const place =
    reason === "invalid_food" || reason === "slot_unknown" ? reason : "rule"
  const errorAt = (at: string) =>
    refusal && place === at ? (
      <p id={`${id}-error`} role="alert" className="text-small text-danger">
        {refusal}
      </p>
    ) : null

  /** A change answers the refusal: it goes, what was typed stays. */
  function change<T>(set: (value: T) => void) {
    return (value: T) => {
      if (save.isError) save.reset()
      set(value)
    }
  }

  function setRule(value: FoodRule["rule"]) {
    setKind(value)
    if (value === "never" && topic && isWholeMeal(topic)) setTopic(null)
  }

  function toggle(day: Weekday) {
    setDays(
      WEEKDAYS.filter((d) => (d === day ? !days.includes(d) : days.includes(d)))
    )
  }

  const topics: Topic[] = [
    ...FOOD_CLASSES.filter((c) => kind === "want" || !isWholeMeal(c)),
    "words",
  ]

  return (
    <form
      ref={formRef}
      tabIndex={-1}
      aria-labelledby={`${id}-title`}
      data-testid="food-rule-form"
      className="flex flex-col gap-5 py-4 outline-none"
      onSubmit={(e) => {
        e.preventDefault()
        if (next.food && !save.isPending)
          save.mutate({ was, next }, { onSuccess: onClose })
      }}
    >
      <h4 id={`${id}-title`} className="text-body font-semibold text-ink">
        {t(`settings_page.taste.rules.${was ? "form_edit" : "form_new"}`)}
      </h4>
      <OptionCards
        name={`${id}-kind`}
        legend={t("settings_page.taste.rules.kind_label")}
        showLegend
        columns={2}
        options={(["never", "want"] as const).map((k) => ({
          value: k,
          label: t(`settings_page.taste.rules.kind.${k}`),
        }))}
        value={kind}
        onChange={change(setRule)}
      />
      <div className="flex flex-col gap-2">
        <OptionCards
          name={`${id}-food`}
          legend={t("settings_page.taste.rules.food_label")}
          showLegend
          columns={2}
          options={topics.map((c) => ({
            value: c,
            label: t(`settings_page.taste.rules.food.${c}`),
          }))}
          value={topic}
          onChange={change(setTopic)}
        />
        {topic === "words" && (
          <Input
            value={words}
            maxLength={MAX_FOOD}
            aria-label={t("settings_page.taste.rules.food.words")}
            aria-invalid={reason === "invalid_food" || undefined}
            aria-describedby={
              reason === "invalid_food" ? `${id}-error` : undefined
            }
            placeholder={t("settings_page.taste.rules.words_placeholder")}
            onChange={(e) => change(setWords)(e.target.value)}
            className="pointer-coarse:h-11"
          />
        )}
        {errorAt("invalid_food")}
      </div>
      <div className="flex flex-col gap-1">
        <span id={`${id}-days`} className="text-small text-ink-muted">
          {t(
            `settings_page.taste.rules.days_label.${daily ? "daily" : "weekly"}`
          )}
        </span>
        <div
          role="group"
          aria-labelledby={`${id}-days`}
          className="grid max-w-md grid-cols-4 gap-1 min-[375px]:grid-cols-7"
        >
          {WEEKDAYS.map((day, i) => {
            const on = days.includes(day)
            return (
              <button
                key={day}
                type="button"
                aria-pressed={on}
                aria-label={t(`availability.weekday_long.${i}`)}
                onClick={() => change(toggle)(day)}
                className={cn(
                  "min-h-11 rounded-lg border text-body font-semibold transition-colors duration-150 ease-out focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent",
                  on
                    ? "border-accent bg-accent/10 text-ink"
                    : "border-line bg-panel text-ink-muted hover:border-ink-muted"
                )}
              >
                {t(`availability.weekday_short.${i}`)}
              </button>
            )
          })}
        </div>
      </div>
      <div className="flex flex-col gap-1">
        <label htmlFor={`${id}-meal`} className="text-small text-ink-muted">
          {t("settings_page.taste.rules.meal_label")}
        </label>
        <Select
          value={slotId === null ? ANY_MEAL : String(slotId)}
          onValueChange={change((v: string) =>
            setSlotId(v === ANY_MEAL ? null : Number(v))
          )}
        >
          <SelectTrigger
            id={`${id}-meal`}
            className="w-full max-w-md pointer-coarse:data-[size=default]:h-11"
          >
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectGroup>
              <SelectItem value={ANY_MEAL}>
                {t("settings_page.taste.rules.meal_any")}
              </SelectItem>
              {slots
                .filter((s) => s.active || s.id === was?.slot_id)
                .map((s) => (
                  <SelectItem key={s.id} value={String(s.id)}>
                    {slotLabel(t, s.name_key)}
                    {!s.active &&
                      ` ${t("settings_page.taste.rules.sentence.not_in_use")}`}
                  </SelectItem>
                ))}
            </SelectGroup>
          </SelectContent>
        </Select>
        {errorAt("slot_unknown")}
      </div>
      <div className="flex flex-col gap-1">
        <span className="text-small text-ink-muted">
          {t("settings_page.taste.rules.preview_label")}
        </span>
        <p
          id={`${id}-preview`}
          data-testid="food-rule-preview"
          className="text-body wrap-anywhere text-ink"
        >
          {next.food
            ? foodRuleSentence(next, slots, i18n)
            : t("settings_page.taste.rules.preview_empty")}
        </p>
        {errorAt("rule")}
      </div>
      <div className="flex flex-wrap gap-2">
        <Button
          type="submit"
          disabled={!next.food || save.isPending}
          aria-describedby={`${id}-preview`}
          className="pointer-coarse:h-11"
        >
          {t("common.save")}
        </Button>
        <Button
          type="button"
          variant="outline"
          onClick={onClose}
          className="pointer-coarse:h-11"
        >
          {t("common.cancel")}
        </Button>
      </div>
    </form>
  )
}
