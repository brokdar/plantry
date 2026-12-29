import { useTranslation } from "react-i18next"

/** The labels to check could not be loaded: without this it would look like
 *  nothing is open. */
export function LabelChecksFailed({ onRetry }: { onRetry: () => void }) {
  const { t } = useTranslation()
  return (
    <p className="text-small text-ink-muted">
      {t("allergens.label.load_failed")}{" "}
      <button
        type="button"
        className="w-fit rounded-sm text-left text-ink underline underline-offset-2 focus-visible:ring-2 focus-visible:ring-accent focus-visible:outline-none pointer-coarse:min-h-11"
        onClick={onRetry}
      >
        {t("common.retry")}
      </button>
    </p>
  )
}
