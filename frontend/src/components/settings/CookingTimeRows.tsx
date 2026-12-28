import { useId } from "react"
import { useTranslation } from "react-i18next"

import { Button } from "@/components/ui/button"
import type { Kitchen } from "@/lib/api/kitchen"
import { useUndoToast } from "@/lib/queries/plan"
import { cn } from "@/lib/utils"

import { SettingNote } from "./controls"
import {
  cookDaysText,
  cooksOnWeekdays,
  minutesOfWeek,
  setCookDay,
  WEEK,
} from "./cooking-days"
import { MinutesPicker } from "./KitchenFields"
import { useKitchenRow } from "./setting-field"
import { SettingRow } from "./SettingRow"
import { useCookingConflicts } from "./use-cooking-conflicts"

/** More notes than this under one setting are not read. */
const MAX_NOTES = 2

/** The days the household cooks on, as seven toggles in one line. */
export function CookDaysRow({ days }: { days: number[] }) {
  const { t } = useTranslation()
  const { saved, save } = useKitchenRow()
  const conflicts = useCookingConflicts()
  // In the order of the meals they leave empty, counted on planned weeks: a
  // fresh meal on every day without cooking, the leftover meals at the end of
  // a long break, and least what a second cooking session would add to those.
  const notes = [
    conflicts.noLeftovers,
    conflicts.freshMeals,
    conflicts.tooLongBreak,
    conflicts.waitingMeals,
  ]
    .filter((note) => note !== null)
    .slice(0, MAX_NOTES)
  const lastId = useId()
  const onlyOne = days.length === 1
  return (
    <SettingRow
      label={t("settings_page.kitchen.days_label")}
      description={cookDaysText(
        t,
        t(
          days.length === WEEK.length
            ? "settings_page.kitchen.days_effect_all"
            : "settings_page.kitchen.days_effect"
        ),
        days.length
      )}
      saved={saved}
    >
      <fieldset>
        <legend className="sr-only">
          {t("settings_page.kitchen.days_label")}
        </legend>
        <div className="grid max-w-md grid-cols-7 gap-1">
          {WEEK.map((day) => {
            const cooks = days.includes(day)
            const stays = cooks && onlyOne
            return (
              <label
                key={day}
                className={cn(
                  "relative flex min-h-11 cursor-pointer items-center justify-center rounded-lg border text-body font-semibold transition-colors duration-150 ease-out",
                  "has-[:focus-visible]:outline-2 has-[:focus-visible]:outline-offset-2 has-[:focus-visible]:outline-accent",
                  cooks
                    ? "border-accent bg-accent/10 text-ink"
                    : "border-line bg-panel text-ink-muted hover:border-ink-muted",
                  stays && "cursor-not-allowed"
                )}
              >
                <input
                  type="checkbox"
                  checked={cooks}
                  aria-label={t(`availability.weekday_long.${day}`)}
                  aria-disabled={stays || undefined}
                  aria-describedby={stays ? lastId : undefined}
                  onChange={() => {
                    if (stays) return
                    save((k) => ({
                      cook_days: setCookDay(k.cook_days, day, !cooks),
                    }))
                  }}
                  // Covers the day, so a finger exploring with a screen
                  // reader finds it at its full size.
                  className="absolute inset-0 cursor-[inherit] appearance-none opacity-0"
                />
                <span aria-hidden>
                  {t(`availability.weekday_short.${day}`)}
                </span>
              </label>
            )
          })}
        </div>
      </fieldset>
      {onlyOne && (
        <p id={lastId} className="text-small text-ink-muted">
          {t("settings_page.kitchen.days_last", {
            day: t(`availability.weekday_long.${days[0]}`),
          })}
        </p>
      )}
      <SettingNote
        link={notes.length === 1 ? "cooking" : undefined}
        testId="cook-days-conflict"
      >
        {notes[0]}
      </SettingNote>
      <SettingNote link="cooking" testId="cook-days-conflict-2">
        {notes[1]}
      </SettingNote>
    </SettingRow>
  )
}

/** The kitchen minutes: one time for weekdays and one for the weekend, or on
 *  demand one for each cooking day. */
export function CookTimeRow({ kitchen }: { kitchen: Kitchen }) {
  const { t } = useTranslation()
  const { saved, save } = useKitchenRow()
  const offerUndo = useUndoToast()
  const byDay = kitchen.minutes_by_day.length > 0
  const minutes = minutesOfWeek(kitchen)

  function backToWeek() {
    let dropped = kitchen.minutes_by_day
    save(
      (k) => {
        // Last called with the stored kitchen: the times that really go.
        dropped = k.minutes_by_day
        return { minutes_by_day: [] }
      },
      () =>
        offerUndo(t("settings_page.kitchen.time_dropped"), () =>
          save({ minutes_by_day: dropped })
        )
    )
  }

  return (
    <SettingRow
      label={t("settings_page.kitchen.time_label")}
      description={t(
        byDay
          ? "settings_page.kitchen.time_effect_by_day"
          : "settings_page.kitchen.time_effect"
      )}
      saved={saved}
    >
      <fieldset>
        <legend className="sr-only">
          {t("settings_page.kitchen.time_label")}
        </legend>
        <div className="grid grid-cols-[auto_minmax(0,12rem)] items-center justify-start gap-x-4 gap-y-2">
          {byDay ? (
            kitchen.cook_days.map((day) => (
              <MinutesLine
                key={day}
                id={`kitchen-minutes-day-${day}`}
                label={t(`availability.weekday_long.${day}`)}
                value={minutes[day]!}
                onChange={(next) =>
                  save((k) => ({
                    minutes_by_day: minutesOfWeek(k).map((m, d) =>
                      d === day ? next : m
                    ),
                  }))
                }
              />
            ))
          ) : (
            <>
              {cooksOnWeekdays(kitchen.cook_days) && (
                <MinutesLine
                  id="kitchen-minutes-weekday"
                  label={t("settings_page.kitchen.time_weekday")}
                  value={kitchen.minutes_weekday}
                  onChange={(minutes_weekday) => save({ minutes_weekday })}
                />
              )}
              {/* Also without a weekend cooking day: a batch day gets it. */}
              <MinutesLine
                id="kitchen-minutes-weekend"
                label={t("settings_page.kitchen.time_weekend")}
                value={kitchen.minutes_weekend}
                onChange={(minutes_weekend) => save({ minutes_weekend })}
              />
            </>
          )}
        </div>
      </fieldset>
      <Button
        type="button"
        variant="link"
        className="self-start px-0 text-accent pointer-coarse:h-11"
        data-testid="kitchen-minutes-mode"
        onClick={
          byDay
            ? backToWeek
            : () => save((k) => ({ minutes_by_day: minutesOfWeek(k) }))
        }
      >
        {t(
          byDay
            ? "settings_page.kitchen.time_same"
            : "settings_page.kitchen.time_by_day"
        )}
      </Button>
    </SettingRow>
  )
}

function MinutesLine({
  id,
  label,
  value,
  onChange,
}: {
  id: string
  label: string
  value: number
  onChange: (next: number) => void
}) {
  return (
    <>
      <label htmlFor={id} className="text-body text-ink">
        {label}
      </label>
      <MinutesPicker id={id} value={value} onChange={onChange} />
    </>
  )
}
