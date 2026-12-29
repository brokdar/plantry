import { useTranslation } from "react-i18next"

import { Textarea } from "@/components/ui/textarea"
import { charCount, NOTES_MAX, notesTooLong } from "@/lib/api/profile"

import { CharCount } from "./CharCount"

/** The notes to the assistant with their limit, shared by Settings and the
 *  setup wizard. The owner saves, and never while `notesTooLong` says so. */
export function NotesInput({
  id,
  value,
  stored,
  disabled,
  onChange,
  onBlur,
}: {
  id: string
  value: string
  /** The notes as saved: old ones may be over the limit. */
  stored: string
  disabled?: boolean
  onChange: (next: string) => void
  onBlur?: () => void
}) {
  const { t, i18n } = useTranslation()
  const count = charCount(value)
  const blocked = notesTooLong(value, stored)
  const number = new Intl.NumberFormat(i18n.language)

  return (
    <div className="flex flex-col gap-2">
      <Textarea
        id={id}
        rows={4}
        // A long text scrolls inside, so its count and message stay in view.
        className="max-h-72"
        placeholder={t("settings_page.assistant.notes_placeholder")}
        value={value}
        disabled={disabled}
        aria-invalid={blocked}
        aria-describedby={`${id}-count ${id}-limit`}
        onChange={(e) => onChange(e.target.value)}
        onBlur={onBlur}
        data-testid={id}
      />
      <CharCount id={`${id}-count`} count={count} max={NOTES_MAX} />
      {/* Always mounted, so screen readers announce the message; out of the
          flow while empty, so it takes no gap. */}
      <p
        id={`${id}-limit`}
        role="status"
        className="text-small text-ink empty:absolute"
      >
        {count > NOTES_MAX &&
          t(
            blocked
              ? "settings_page.assistant.notes_blocked"
              : "settings_page.assistant.notes_old_long",
            { max: number.format(NOTES_MAX) }
          )}
      </p>
    </div>
  )
}
