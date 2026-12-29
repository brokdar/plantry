import { useTranslation } from "react-i18next"

import { cn } from "@/lib/utils"

/** "1,950 of 2,000 characters", shown once a text is near its limit. */
export function CharCount({
  id,
  count,
  max,
}: {
  id?: string
  count: number
  max: number
}) {
  const { t, i18n } = useTranslation()
  if (count < max * 0.9) return null
  const number = new Intl.NumberFormat(i18n.language)
  return (
    <p
      id={id}
      data-testid="char-count"
      className={cn(
        "text-small tabular-nums",
        count > max ? "text-danger" : "text-ink-muted"
      )}
    >
      {t("settings_page.char_count", {
        used: number.format(count),
        max: number.format(max),
      })}
    </p>
  )
}
