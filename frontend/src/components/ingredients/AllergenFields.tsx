import { useId, useState } from "react"
import { useTranslation } from "react-i18next"
import { ChevronDown } from "lucide-react"

import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import type { LeafFood } from "@/lib/api/foods"
import {
  ALLERGEN_CODES,
  allergenState,
  type AllergenWords,
} from "@/lib/domain/allergens"
import { allergenName } from "@/lib/i18n/allergens"
import { useProfile } from "@/lib/queries/profile"
import { cn } from "@/lib/utils"

const AUTO = "auto"
const YES = "yes"
const NO = "no"

type AllergenFieldsProps = {
  value: AllergenWords
  onChange: (next: AllergenWords) => void
  /** The saved ingredient; none while it is new. */
  ingredient?: LeafFood
  /** The groups the names show; undefined while they are not known (a new or
   *  changed name). */
  inName: readonly string[] | undefined
  disabled?: boolean
}

/** What an ingredient contains, one row per allergen. Always shown: the
 *  household's allergies first, what the saved ingredient contains and what
 *  the user said about it. The others wait behind a disclosure. Which rows are
 *  where follows the saved ingredient, so no row moves while it is edited. */
export function AllergenFields({
  value,
  onChange,
  ingredient,
  inName,
  disabled,
}: AllergenFieldsProps) {
  const { t } = useTranslation()
  const profile = useProfile().data
  const [open, setOpen] = useState(false)
  // Set by the user behind the disclosure: closing it must not hide them.
  const [kept, setKept] = useState<readonly string[]>([])
  const restId = useId()

  const household = Object.values(profile?.restriction_allergens ?? {}).flat()
  const isKnown = (code: string) =>
    ingredient?.allergen_words?.[code] !== undefined ||
    ingredient?.allergens?.some((a) => a.code === code && a.holds) ||
    kept.includes(code)
  const first = ALLERGEN_CODES.filter((c) => household.includes(c))
  const shown = [
    ...first,
    ...ALLERGEN_CODES.filter((c) => !first.includes(c) && isKnown(c)),
  ]
  const rest = ALLERGEN_CODES.filter((c) => !shown.includes(c))

  function toggle() {
    if (open) setKept([...kept, ...rest.filter((c) => c in value)])
    setOpen(!open)
  }

  function set(code: string, choice: string) {
    const next = { ...value }
    if (choice === AUTO) delete next[code]
    else next[code] = choice === YES
    onChange(next)
  }

  const row = (code: string) => (
    <AllergenRow
      key={code}
      code={code}
      value={value}
      inName={inName}
      onChange={(choice) => set(code, choice)}
      disabled={disabled}
    />
  )
  const list = "flex flex-col divide-y divide-line"
  return (
    <div className="flex flex-col gap-2" data-testid="allergen-fields">
      {shown.length > 0 && <ul className={list}>{shown.map(row)}</ul>}
      {rest.length > 0 && (
        <button
          type="button"
          aria-expanded={open}
          aria-controls={restId}
          onClick={toggle}
          className="-mx-1 inline-flex min-h-9 w-fit items-center gap-1.5 rounded-md px-1 text-small font-medium text-ink-muted transition-colors duration-150 ease-out hover:text-ink focus-visible:ring-2 focus-visible:ring-accent focus-visible:outline-none pointer-coarse:min-h-11"
        >
          {t(shown.length > 0 ? "allergens.more" : "allergens.all")}
          <ChevronDown
            className={cn(
              "size-4 transition-transform duration-150 ease-out motion-reduce:transition-none",
              open && "rotate-180"
            )}
            strokeWidth={1.75}
            aria-hidden
          />
        </button>
      )}
      {open && (
        <ul id={restId} className={list}>
          {rest.map(row)}
        </ul>
      )}
    </div>
  )
}

function AllergenRow({
  code,
  value,
  inName,
  onChange,
  disabled,
}: {
  code: string
  value: AllergenWords
  inName: readonly string[] | undefined
  onChange: (choice: string) => void
  disabled?: boolean
}) {
  const { t } = useTranslation()
  const id = useId()
  const word = value[code]
  const state = allergenState(code, value, inName)
  const contains = word ?? ["dairy", "lactose", "name"].includes(state)
  return (
    <li className="grid grid-cols-[1fr_auto] items-center gap-x-4 gap-y-1 py-3 sm:gap-y-0">
      <span
        id={`${id}-name`}
        className="text-body text-ink first-letter:uppercase"
      >
        {allergenName(code, t)}
      </span>
      <Select
        value={word === undefined ? AUTO : word ? YES : NO}
        onValueChange={onChange}
        disabled={disabled}
      >
        <SelectTrigger
          aria-labelledby={`${id}-name`}
          aria-describedby={`${id}-state`}
          className="min-h-11 w-40 rounded-cell border-line text-body data-[size=default]:h-auto sm:row-span-2 md:pointer-fine:min-h-9"
          data-testid={`allergen-${code}`}
        >
          <SelectValue />
        </SelectTrigger>
        <SelectContent position="popper">
          <SelectItem value={AUTO}>{t("allergens.automatic")}</SelectItem>
          <SelectItem value={YES}>{t("allergens.contains")}</SelectItem>
          <SelectItem value={NO}>{t("allergens.contains_not")}</SelectItem>
        </SelectContent>
      </Select>
      <span
        id={`${id}-state`}
        className={cn(
          "text-small max-sm:col-span-2",
          contains ? "text-ink" : "text-ink-muted"
        )}
      >
        {t(`allergens.state.${state}`)}
      </span>
    </li>
  )
}
