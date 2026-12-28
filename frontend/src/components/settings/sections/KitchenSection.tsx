import { X } from "lucide-react"
import { useTranslation } from "react-i18next"

import { Skeleton } from "@/components/ui/skeleton"
import {
  EQUIPMENT_TOOLS,
  MINUTES_COUNTS,
  SKILLS,
  type EquipmentTool,
  type Kitchen,
} from "@/lib/api/kitchen"
import { useKitchen, useSetBasic } from "@/lib/queries/kitchen"

import { OptionCards, SettingsGroup } from "../controls"
import { CookDaysRow, CookTimeRow } from "../CookingTimeRows"
import { FoodPicker } from "../FoodPicker"
import { HeatPicker } from "../KitchenFields"
import { useKitchenRow } from "../setting-field"
import { SettingRow } from "../SettingRow"

export function KitchenSection() {
  const { data: kitchen } = useKitchen()
  if (!kitchen) {
    return (
      <div className="flex flex-col gap-4" aria-hidden>
        <Skeleton className="h-16 w-full" />
        <Skeleton className="h-16 w-full" />
        <Skeleton className="h-16 w-full" />
      </div>
    )
  }
  return <KitchenFields kitchen={kitchen} />
}

function KitchenFields({ kitchen }: { kitchen: Kitchen }) {
  const { t } = useTranslation()
  const count = useKitchenRow()
  const skill = useKitchenRow()
  const equipment = useKitchenRow()
  const heat = useKitchenRow()

  return (
    <div className="flex flex-col gap-8">
      <SettingsGroup title={t("settings_page.kitchen.time_group")}>
        <CookDaysRow days={kitchen.cook_days} />
        <CookTimeRow kitchen={kitchen} />
        <SettingRow
          label={t("settings_page.kitchen.count_label")}
          description={t(
            `settings_page.kitchen.count_effect.${kitchen.minutes_count}`
          )}
          saved={count.saved}
        >
          <OptionCards
            name="kitchen-minutes-count"
            legend={t("settings_page.kitchen.count_label")}
            columns={2}
            options={MINUTES_COUNTS.map((c) => ({
              value: c,
              label: t(`settings_page.kitchen.count.${c}`),
            }))}
            value={kitchen.minutes_count}
            onChange={(next) => count.save({ minutes_count: next })}
          />
        </SettingRow>
      </SettingsGroup>

      <SettingsGroup title={t("settings_page.kitchen.kitchen_group")}>
        <SettingRow
          label={t("settings_page.kitchen.skill_label")}
          // The server sends an unset skill or heat as "".
          description={t(
            `settings_page.kitchen.skill_effect.${kitchen.skill || "unknown"}`
          )}
          saved={skill.saved}
        >
          <OptionCards
            name="kitchen-skill"
            legend={t("settings_page.kitchen.skill_label")}
            columns={3}
            options={SKILLS.map((s) => ({
              value: s,
              label: t(`settings_page.kitchen.skill.${s}`),
            }))}
            value={kitchen.skill}
            onChange={(next) => skill.save({ skill: next })}
          />
        </SettingRow>
        <SettingRow
          label={t("settings_page.kitchen.equipment_label")}
          description={t("settings_page.kitchen.equipment_effect")}
          saved={equipment.saved}
        >
          <EquipmentChecklist
            value={kitchen.equipment}
            onChange={(tool, present) =>
              equipment.save((stored) => ({
                equipment: EQUIPMENT_TOOLS.filter((x) =>
                  x === tool ? present : stored.equipment.includes(x)
                ),
              }))
            }
          />
        </SettingRow>
        <SettingRow
          label={t("settings_page.kitchen.heat_label")}
          description={t(
            `settings_page.kitchen.heat_effect.${kitchen.heat || "unknown"}`
          )}
          saved={heat.saved}
        >
          <HeatPicker
            name="kitchen-heat"
            value={kitchen.heat}
            onChange={(next) => heat.save({ heat: next })}
          />
        </SettingRow>
      </SettingsGroup>

      <SettingsGroup title={t("settings_page.kitchen.home_group")}>
        <SettingRow
          label={t("settings_page.kitchen.basics_label")}
          description={t("settings_page.kitchen.basics_effect")}
        >
          <BasicsList basics={kitchen.basics} />
        </SettingRow>
      </SettingsGroup>
    </div>
  )
}

function EquipmentChecklist({
  value,
  onChange,
}: {
  value: EquipmentTool[]
  onChange: (tool: EquipmentTool, present: boolean) => void
}) {
  const { t } = useTranslation()
  return (
    <fieldset>
      <legend className="sr-only">
        {t("settings_page.kitchen.equipment_label")}
      </legend>
      <ul className="grid grid-cols-2 gap-x-4 sm:grid-cols-3">
        {EQUIPMENT_TOOLS.map((tool) => {
          const id = `kitchen-tool-${tool}`
          const present = value.includes(tool)
          return (
            <li key={tool}>
              <label
                htmlFor={id}
                className="flex min-h-11 cursor-pointer items-center gap-3 text-body text-ink"
              >
                <input
                  id={id}
                  type="checkbox"
                  checked={present}
                  onChange={() => onChange(tool, !present)}
                  className="size-5 cursor-pointer accent-accent dark:scheme-dark"
                />
                {t(`settings_page.kitchen.tool.${tool}`)}
              </label>
            </li>
          )
        })}
      </ul>
    </fieldset>
  )
}

function BasicsList({ basics }: { basics: Kitchen["basics"] }) {
  const { t } = useTranslation()
  const setBasic = useSetBasic()

  return (
    <div className="flex flex-col gap-3">
      {basics.length === 0 ? (
        <p className="text-small text-ink-muted">
          {t("settings_page.kitchen.basics_empty")}
        </p>
      ) : (
        <ul className="flex flex-wrap gap-2" data-testid="kitchen-basics">
          {basics.map((b) => (
            <li
              key={b.id}
              className="flex items-center gap-1 rounded-cell border border-line bg-panel py-0.5 pr-0.5 pl-2 text-body text-ink"
            >
              {b.name}
              <button
                type="button"
                onClick={() => setBasic.mutate({ id: b.id, atHome: false })}
                className="flex size-6 items-center justify-center rounded-cell text-ink-muted hover:text-danger pointer-coarse:size-11"
                aria-label={t("settings_page.kitchen.basics_remove", {
                  name: b.name,
                })}
              >
                <X className="size-4" strokeWidth={1.5} aria-hidden />
              </button>
            </li>
          ))}
        </ul>
      )}
      <FoodPicker
        listed={basics}
        addLabel={(name) => t("settings_page.kitchen.basics_add", { name })}
        onAdd={(id) => setBasic.mutate({ id, atHome: true })}
      />
    </div>
  )
}
