import { Link } from "@tanstack/react-router"
import { ChevronRight } from "lucide-react"
import { useRef, useState } from "react"
import { useTranslation } from "react-i18next"

import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { notesTooLong } from "@/lib/api/profile"
import { useChefSpend, useStartLibraryLabelling } from "@/lib/queries/chef"
import { usePatchProfile, useProfile } from "@/lib/queries/profile"
import { useSetSetting, useSettingItems } from "@/lib/queries/settings"

import { AIProviderControls } from "../AIProviderControls"
import { ChefOnDialog } from "../ChefOnDialog"
import { ChefSites } from "../ChefSites"
import { NoteRules } from "../NoteRules"
import { NotesInput } from "../NotesInput"
import { formatUSD } from "../insights/format"
import { PricesEditor } from "../PricesEditor"
import { NumberField, SettingsGroup, Switch } from "../controls"
import { useSavedNote, useSettingField } from "../setting-field"
import { SettingRow } from "../SettingRow"
import { SectionSkeleton } from "./HouseholdSection"

export function AssistantSection() {
  const { t } = useTranslation()
  const { data } = useSettingItems()
  if (!data) return <SectionSkeleton />
  // A usable provider: one set, with a key unless it is the fake (the
  // backend's rule for building a client).
  const provider = data["ai.provider"]?.value ?? ""
  const hasKey =
    provider === "fake" ||
    (provider !== "" && (data["ai.api_key"]?.source ?? "default") !== "default")

  const chefOn = data["chef.enabled"]?.value === "true"

  return (
    <div className="flex flex-col gap-10">
      <SettingsGroup title={t("settings_page.assistant.connection_group")}>
        <AIProviderControls />
      </SettingsGroup>

      {hasKey && (
        <SettingsGroup>
          <ChefRow />
          <ChefCapRow />
        </SettingsGroup>
      )}

      {hasKey && chefOn && (
        <>
          <SettingsGroup title={t("settings_page.assistant.sites_title")}>
            <ChefSites />
          </SettingsGroup>
          <SettingsGroup>
            <LibraryReviewRow />
          </SettingsGroup>
        </>
      )}

      <SettingsGroup>
        <NotesRow hasKey={hasKey} />
        <DailySuggestionRow />
        <RetentionRow />
      </SettingsGroup>

      <SettingsGroup>
        <SettingRow
          label={t("settings_page.insights.title")}
          description={t("settings_page.assistant.insights_effect")}
        >
          <Button asChild variant="outline" className="self-start">
            <Link to="/settings/assistant/insights" data-testid="insights-link">
              {t("settings_page.assistant.insights_open")}
              <ChevronRight strokeWidth={1.5} aria-hidden />
            </Link>
          </Button>
        </SettingRow>
      </SettingsGroup>

      <PricesEditor />

      <SettingsGroup title={t("settings_page.ai.advanced_title")}>
        <RateLimitRow />
        <FakeScriptRow />
      </SettingsGroup>
    </div>
  )
}

/** `chef.enabled` (ON-1) and this month's capped spend against the cap.
 *  Turning it on asks first with the library labelling estimate (ON-2). */
function ChefRow() {
  const { t, i18n } = useTranslation()
  const field = useSettingField("chef.enabled", "false")
  const on = field.value === "true"
  const { data: spend } = useChefSpend()
  const [asking, setAsking] = useState(false)
  const setSetting = useSetSetting()
  const startLabelling = useStartLibraryLabelling()

  async function turnOn() {
    await setSetting.mutateAsync({ key: "chef.enabled", value: "true" })
    await startLabelling.mutateAsync()
    setAsking(false)
  }

  return (
    <SettingRow
      label={t("settings_page.assistant.chef_label")}
      description={t(
        on
          ? "settings_page.assistant.chef_effect_on"
          : "settings_page.assistant.chef_effect_off"
      )}
      item={field.item}
      onClearOverride={field.clear}
      saved={field.saved}
      htmlFor="setting-chef-enabled"
    >
      <div className="flex flex-col gap-2">
        <Switch
          id="setting-chef-enabled"
          checked={on}
          onChange={(next) => (next ? setAsking(true) : field.save("false"))}
        />
        {spend && (
          <p className="text-small text-ink-muted" data-testid="chef-spend">
            {t(
              spend.at_cap
                ? "settings_page.assistant.chef_spend_at_cap"
                : "settings_page.assistant.chef_spend",
              {
                spent: formatUSD(spend.spent_usd, i18n),
                cap: formatUSD(spend.cap_usd, i18n),
              }
            )}
          </p>
        )}
      </div>
      <ChefOnDialog
        open={asking}
        onOpenChange={setAsking}
        pending={setSetting.isPending || startLabelling.isPending}
        onConfirm={() => void turnOn().catch(() => setAsking(false))}
      />
    </SettingRow>
  )
}

/** `chef.library_review_enabled` (LIB-1): the monthly card on Recipes. */
function LibraryReviewRow() {
  const { t } = useTranslation()
  const field = useSettingField("chef.library_review_enabled", "false")
  const on = field.value === "true"
  return (
    <SettingRow
      label={t("settings_page.assistant.review_label")}
      description={t(
        on
          ? "settings_page.assistant.review_effect_on"
          : "settings_page.assistant.review_effect_off"
      )}
      item={field.item}
      onClearOverride={field.clear}
      saved={field.saved}
      htmlFor="setting-library-review"
    >
      <Switch
        id="setting-library-review"
        checked={on}
        onChange={(next) => field.save(String(next))}
      />
    </SettingRow>
  )
}

/** `chef.monthly_cap` (COST-1) in whole US dollars. */
function ChefCapRow() {
  const { t } = useTranslation()
  const field = useSettingField("chef.monthly_cap", "5")
  const cap = Math.round(Number(field.value))
  return (
    <SettingRow
      label={t("settings_page.assistant.chef_cap_label")}
      description={t("settings_page.assistant.chef_cap_effect")}
      item={field.item}
      onClearOverride={field.clear}
      saved={field.saved}
      htmlFor="setting-chef-cap"
    >
      <NumberField
        id="setting-chef-cap"
        value={cap}
        min={0}
        max={1000}
        suffix={t("settings_page.assistant.chef_cap_unit")}
        onCommit={(n) => field.save(String(n))}
        testId="chef-cap-input"
      />
    </SettingRow>
  )
}

/** `profile.system_prompt`, saved on blur; a text over the limit stays in the
 *  field instead. With a provider the food rules in it can be found. */
function NotesRow({ hasKey }: { hasKey: boolean }) {
  const { t } = useTranslation()
  const { data: profile } = useProfile()
  const { data: items } = useSettingItems()
  const patch = usePatchProfile()
  const { saved, markSaved } = useSavedNote()
  const [draft, setDraft] = useState<string | null>(null)
  const stored = profile?.system_prompt ?? ""
  const text = draft ?? stored
  const saving = useRef<Promise<unknown>>(Promise.resolve())

  function commit() {
    if (draft === null || notesTooLong(draft, stored)) return
    setDraft(null)
    if (draft === stored) return
    const save = patch
      .mutateAsync({ system_prompt: draft.trim() === "" ? null : draft })
      .then(markSaved)
    saving.current = save
    save.catch(() => {
      // The hook has said it, and the field shows the stored notes again.
      if (saving.current === save) saving.current = Promise.resolve()
    })
  }

  return (
    <SettingRow
      label={t("settings_page.assistant.notes_label")}
      // The Chef's search, which then finds the new recipes, reads no notes.
      description={t(
        items?.["chef.enabled"]?.value === "true"
          ? "settings_page.assistant.notes_effect_chef"
          : "settings_page.assistant.notes_effect"
      )}
      saved={saved}
      htmlFor="assistant-notes"
    >
      <NotesInput
        id="assistant-notes"
        value={text}
        stored={stored}
        disabled={!profile}
        onChange={setDraft}
        onBlur={commit}
      />
      {hasKey && text.trim() !== "" && (
        <NoteRules
          text={text}
          unsaved={text !== stored}
          blocked={notesTooLong(text, stored)}
          save={() => {
            commit() // a tap does not take the focus from the field everywhere
            return saving.current
          }}
        />
      )}
    </SettingRow>
  )
}

function DailySuggestionRow() {
  const { t } = useTranslation()
  const field = useSettingField("discovery.daily_enabled", "true")
  const on = field.value === "true"
  return (
    <SettingRow
      label={t("settings_page.assistant.daily_label")}
      description={t(
        on
          ? "settings_page.assistant.daily_effect_on"
          : "settings_page.assistant.daily_effect_off"
      )}
      item={field.item}
      onClearOverride={field.clear}
      saved={field.saved}
      htmlFor="setting-daily-suggestion"
    >
      <Switch
        id="setting-daily-suggestion"
        checked={on}
        onChange={(next) => field.save(String(next))}
      />
    </SettingRow>
  )
}

function RetentionRow() {
  const { t } = useTranslation()
  const field = useSettingField("ai.run_retention_days", "180")
  const days = Number(field.value)
  return (
    <SettingRow
      label={t("settings_page.assistant.retention_label")}
      description={t("settings_page.assistant.retention_effect", {
        count: days,
      })}
      item={field.item}
      onClearOverride={field.clear}
      saved={field.saved}
      htmlFor="setting-run-retention"
    >
      <NumberField
        id="setting-run-retention"
        value={days}
        min={7}
        max={3650}
        suffix={t("settings_page.days_unit", { count: days })}
        onCommit={(n) => field.save(String(n))}
        testId="run-retention-input"
      />
    </SettingRow>
  )
}

function RateLimitRow() {
  const { t } = useTranslation()
  const field = useSettingField("ai.rate_limit_per_min", "10")
  const perMin = Number(field.value)
  return (
    <SettingRow
      label={t("settings_page.ai.rate_limit_label")}
      description={t("settings_page.assistant.rate_limit_effect", {
        count: perMin,
      })}
      item={field.item}
      onClearOverride={field.clear}
      saved={field.saved}
      htmlFor="setting-rate-limit"
    >
      <NumberField
        id="setting-rate-limit"
        value={perMin}
        min={0}
        max={10000}
        onCommit={(n) => field.save(String(n))}
        testId="ai-rate-limit-input"
      />
    </SettingRow>
  )
}

function FakeScriptRow() {
  const { t } = useTranslation()
  const field = useSettingField("ai.fake_script", "")
  const [draft, setDraft] = useState<string | null>(null)
  const text = draft ?? field.value

  function commit() {
    if (draft === null) return
    setDraft(null)
    if (draft !== field.value) field.save(draft)
  }

  return (
    <SettingRow
      label={t("settings_page.ai.fake_script_label")}
      description={t("settings_page.ai.fake_script_description")}
      item={field.item}
      onClearOverride={field.clear}
      saved={field.saved}
      htmlFor="setting-fake-script"
    >
      <Input
        id="setting-fake-script"
        value={text}
        onChange={(e) => setDraft(e.target.value)}
        onBlur={commit}
        placeholder="/path/to/fake.jsonl"
        className="pointer-coarse:h-11"
        data-testid="ai-fake-script-input"
      />
    </SettingRow>
  )
}
