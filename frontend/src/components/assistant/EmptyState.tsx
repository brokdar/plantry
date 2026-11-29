import { useTranslation } from "react-i18next"

const CAPABILITIES = [
  "plan_day",
  "swap_meal",
  "portions",
  "lighter",
  "move_cook",
] as const

/** What the assistant can do, in a few lines (the empty conversation). */
export function EmptyState({ readOnly }: { readOnly: boolean }) {
  const { t } = useTranslation()
  return (
    <section data-testid="assistant-empty" className="space-y-2">
      <h3 className="text-body font-semibold text-ink">
        {t("assistant.empty.title")}
      </h3>
      {readOnly ? (
        <p className="text-small text-pretty text-ink-muted">
          {t("assistant.empty.read_only")}
        </p>
      ) : (
        <>
          <ul className="list-disc space-y-1 pl-5 text-small text-ink marker:text-ink-muted">
            {CAPABILITIES.map((key) => (
              <li key={key}>{t(`assistant.empty.can.${key}`)}</li>
            ))}
          </ul>
          {/* The phone header hides the description to start the
              transcript higher. */}
          <p className="text-small text-pretty text-ink-muted md:hidden">
            {t("assistant.description")}
          </p>
        </>
      )}
    </section>
  )
}
