import { useTranslation } from "react-i18next"

import { AIProviderControls } from "@/components/settings/AIProviderControls"
import { Switch } from "@/components/settings/controls"
import { HeatPicker } from "@/components/settings/KitchenFields"
import { NotesInput } from "@/components/settings/NotesInput"
import { useSettingItems } from "@/lib/queries/settings"

import { SetupField } from "./SetupField"
import type { AssistantDraft } from "./wizard-draft"

/** Provider, key and model save themselves (the Settings controls); the
 *  notes and the daily suggestion are saved on Next. */
export function AssistantStep({
  value,
  storedNotes,
  onChange,
}: {
  value: AssistantDraft
  /** The notes as saved, to tell old ones from a change over the limit. */
  storedNotes: string
  onChange: (next: AssistantDraft) => void
}) {
  const { t } = useTranslation()
  const { data: items } = useSettingItems()
  const key = items?.["ai.api_key"]
  // "Disabled" is no provider value: notes and daily need one to act on.
  const noProvider = !items?.["ai.provider"]?.value
  const hasKey = key?.source === "db" || key?.source === "env"
  const set = (patch: Partial<AssistantDraft>) =>
    onChange({ ...value, ...patch })

  return (
    <div className="flex flex-col">
      {!hasKey && (
        <p
          className="rounded-lg border border-line bg-panel px-4 py-3 text-body text-ink"
          data-testid="setup-assistant-later"
        >
          {t("setup.assistant.later")}
        </p>
      )}
      <div className="border-b border-line py-5">
        <AIProviderControls variant="wizard" />
      </div>

      <SetupField
        label={t("settings_page.kitchen.heat_label")}
        // The server sends an unset heat as "".
        description={t(
          `settings_page.kitchen.heat_effect.${value.heat || "unknown"}`
        )}
      >
        <HeatPicker
          name="setup-heat"
          value={value.heat}
          onChange={(heat) => set({ heat })}
        />
      </SetupField>

      <SetupField
        label={t("settings_page.assistant.notes_label")}
        description={t(
          items?.["chef.enabled"]?.value === "true"
            ? "settings_page.assistant.notes_effect_chef"
            : "settings_page.assistant.notes_effect"
        )}
        htmlFor="setup-assistant-notes"
      >
        {noProvider && <NeedsProvider />}
        <NotesInput
          id="setup-assistant-notes"
          value={value.notes}
          stored={storedNotes}
          disabled={noProvider}
          onChange={(notes) => set({ notes })}
        />
      </SetupField>

      <SetupField
        label={t("settings_page.assistant.daily_label")}
        description={t(
          value.daily
            ? "settings_page.assistant.daily_effect_on"
            : "settings_page.assistant.daily_effect_off"
        )}
        htmlFor="setup-daily-suggestion"
      >
        {noProvider && <NeedsProvider />}
        <Switch
          id="setup-daily-suggestion"
          checked={value.daily}
          disabled={noProvider}
          onChange={(daily) => set({ daily })}
        />
      </SetupField>
    </div>
  )
}

function NeedsProvider() {
  const { t } = useTranslation()
  return (
    <p
      className="text-small text-ink-muted"
      data-testid="setup-assistant-needs-provider"
    >
      {t("setup.assistant.needs_provider")}
    </p>
  )
}
