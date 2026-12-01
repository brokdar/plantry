import { useTranslation } from "react-i18next"

import {
  GoalPicker,
  KcalTargetField,
} from "@/components/settings/NutritionPolicyFields"
import type { NutritionTargets } from "@/lib/nutrition-targets"

/** The goal and the daily kcal target, the same controls as Settings. Body
 *  data, protein and the other shares stay in Settings. */
export function NutritionStep({
  value,
  onChange,
}: {
  value: NutritionTargets
  onChange: (next: NutritionTargets) => void
}) {
  const { t } = useTranslation()
  return (
    <div className="flex flex-col gap-6">
      <GoalPicker
        value={value.goal}
        onChange={(goal) => onChange({ ...value, goal })}
      />
      <KcalTargetField
        value={value.kcal_target}
        estimate={null}
        missingHint={t("setup.nutrition.target_hint")}
        onCommit={(kcal_target) => onChange({ ...value, kcal_target })}
      />
    </div>
  )
}
