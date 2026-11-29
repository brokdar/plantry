import { useTranslation } from "react-i18next"

import {
  buildChips,
  buildFollowUps,
  freezeCandidate,
  type Chip,
} from "@/lib/assistant/chips"
import type { Plan } from "@/lib/api/plan"
import { useFood } from "@/lib/queries/foods"
import { useSettingItems } from "@/lib/queries/settings"

interface ChipsProps {
  plan: Plan
  /** A chip fills the composer; it never sends. */
  onPick: (text: string) => void
  /** The window is over: only chips that ask, none that change. */
  readOnly?: boolean
}

function ChipList({
  chips,
  onPick,
  testId,
}: {
  chips: Chip[]
  onPick: (text: string) => void
  testId: string
}) {
  const { t } = useTranslation()
  return (
    <ul
      aria-label={t("assistant.chips.label")}
      data-testid={testId}
      className="flex flex-wrap gap-2"
    >
      {chips.map((chip) => (
        <li key={chip.id}>
          <button
            type="button"
            onClick={() => onPick(chip.text)}
            className="inline-flex min-h-11 items-center rounded-tag border border-line bg-panel px-3 text-small text-ink transition-colors duration-150 hover:bg-panel-sunken focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none md:pointer-fine:min-h-8"
          >
            {chip.text}
          </button>
        </li>
      ))}
    </ul>
  )
}

/** Starting points for an empty conversation, from the plan (D18). */
export function SuggestionChips({ plan, onPick, readOnly }: ChipsProps) {
  const { i18n } = useTranslation()
  const settings = useSettingItems()
  const freezing = settings.data?.["plan.freezing_enabled"]?.value === "true"
  const candidate = freezeCandidate(plan)
  const food = useFood(freezing && candidate ? candidate.food_id : 0)
  const chips = buildChips(
    plan,
    {
      freezing,
      freezable: food.data?.kind === "composed" && food.data.freezable === true,
      readOnly,
    },
    i18n
  )
  return <ChipList chips={chips} onPick={onPick} testId="assistant-chips" />
}

/** Up to three next requests after a finished reply. */
export function FollowUpChips({ plan, onPick, readOnly }: ChipsProps) {
  const { i18n } = useTranslation()
  const chips = buildFollowUps(plan, { readOnly }, i18n)
  return <ChipList chips={chips} onPick={onPick} testId="assistant-followups" />
}
