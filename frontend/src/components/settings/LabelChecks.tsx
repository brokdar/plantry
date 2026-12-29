import { useRef, useState } from "react"
import { X } from "lucide-react"
import { useTranslation } from "react-i18next"

import { useIsPhone } from "@/components/plan/use-is-phone"
import { Button } from "@/components/ui/button"
import {
  Sheet,
  SheetClose,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet"
import type { LabelCheck } from "@/lib/api/foods"
import { allergenName } from "@/lib/i18n/allergens"
import { useAnswerLabel, useLabelChecks } from "@/lib/queries/foods"
import { cn } from "@/lib/utils"

/** The recipes named under an ingredient; the others are counted. */
const RECIPES_SHOWN = 3

const TEXT_BUTTON =
  "w-fit rounded-sm text-left text-small focus-visible:ring-2 focus-visible:ring-accent focus-visible:outline-none pointer-coarse:min-h-11"

const UNDERLINED = "text-ink underline underline-offset-2"

/** The quiet line under the household's allergies: how many ingredients only
 *  the label can settle, opening the list to answer. Nothing open, no line:
 *  that is no "all safe", and no text may say so. */
export function LabelChecks() {
  const { t, i18n } = useTranslation()
  const phone = useIsPhone()
  const checks = useLabelChecks()
  const [open, setOpen] = useState(false)
  // As it was when the list opened: an answered row stays until it closes.
  const [rows, setRows] = useState<LabelCheck[]>([])
  const place = useRef<HTMLDivElement>(null)
  const line = useRef<HTMLButtonElement>(null)

  const items = checks.data?.items ?? []
  const or = new Intl.ListFormat(i18n.language, { type: "disjunction" })
  const allergens = [...new Set(items.flatMap((i) => i.allergens))]

  return (
    <div ref={place} tabIndex={-1} className="outline-none empty:absolute">
      {checks.isError && (
        <p className="text-small text-ink-muted">
          {t("allergens.label.load_failed")}{" "}
          <button
            type="button"
            className={cn(TEXT_BUTTON, UNDERLINED)}
            onClick={() => void checks.refetch()}
          >
            {t("common.retry")}
          </button>
        </p>
      )}
      {items.length > 0 && (
        <button
          ref={line}
          type="button"
          className={cn(TEXT_BUTTON, "text-ink-muted")}
          onClick={() => {
            setRows(items)
            setOpen(true)
          }}
          data-testid="label-checks"
        >
          {t("allergens.label.line", {
            count: items.length,
            allergens: or.format(allergens.map((c) => allergenName(c, t))),
          })}{" "}
          <span className={UNDERLINED}>
            {t("allergens.label.open", { count: items.length })}
          </span>
        </button>
      )}
      <Sheet open={open} onOpenChange={setOpen}>
        <SheetContent
          side={phone ? "bottom" : "right"}
          showCloseButton={false}
          className={cn(
            "flex flex-col gap-0 bg-panel p-0 text-ink shadow-sheet",
            phone
              ? "max-h-[90dvh] rounded-t-sheet"
              : "w-full sm:max-w-md md:max-w-md"
          )}
          onCloseAutoFocus={(e) => {
            // The line is gone once everything is answered.
            e.preventDefault()
            ;(line.current ?? place.current)?.focus()
          }}
          data-testid="label-checks-sheet"
        >
          <SheetClose asChild>
            <Button
              type="button"
              variant="ghost"
              className="absolute top-3 right-3 size-11 md:pointer-fine:size-8"
              aria-label={t("common.close")}
            >
              <X strokeWidth={1.5} aria-hidden />
            </Button>
          </SheetClose>
          <SheetHeader className="gap-1 px-4 pt-5 pr-14 pb-3 md:px-6">
            <SheetTitle className="font-heading text-h2 font-normal text-ink">
              {t("allergens.label.title")}
            </SheetTitle>
            <SheetDescription className="text-small text-ink-muted">
              {t("allergens.label.intro")}
            </SheetDescription>
          </SheetHeader>
          <LabelCheckList rows={rows} />
        </SheetContent>
      </Sheet>
    </div>
  )
}

/** Mounted while the sheet is open, so the next time starts without answers. */
function LabelCheckList({ rows }: { rows: LabelCheck[] }) {
  const { t } = useTranslation()
  const answer = useAnswerLabel()
  // `<food>:<allergen>` to the answer shown, and to the one stored: a save
  // that fails goes back to it.
  const [answers, setAnswers] = useState<Record<string, boolean | null>>({})
  const stored = useRef<Record<string, boolean | null>>({})

  function set(row: LabelCheck, allergen: string, contains: boolean) {
    const key = `${row.food_id}:${allergen}`
    const next = answers[key] === contains ? null : contains
    setAnswers((a) => ({ ...a, [key]: next }))
    answer
      .mutateAsync({
        id: row.food_id,
        name: row.name,
        allergen,
        contains: next,
      })
      .then(
        () => {
          stored.current[key] = next
        },
        () =>
          setAnswers((a) =>
            a[key] === next ? { ...a, [key]: stored.current[key] ?? null } : a
          )
      )
  }

  return (
    <div className="min-h-0 overflow-y-auto px-4 pb-6 md:px-6">
      <ul className="flex flex-col divide-y divide-line border-y border-line">
        {rows.map((row) => (
          <li key={row.food_id} className="flex flex-col gap-3 py-4">
            <div>
              <h3 className="text-body font-semibold wrap-anywhere text-ink">
                {row.name}
              </h3>
              <UsedIn recipes={row.recipes} />
            </div>
            {row.allergens.map((code) => (
              <div
                key={code}
                role="group"
                aria-label={t("allergens.label.question", {
                  name: row.name,
                  allergen: allergenName(code, t),
                })}
                className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2"
              >
                <span className="text-body text-ink first-letter:uppercase">
                  {allergenName(code, t)}
                </span>
                <span className="flex gap-2">
                  {[true, false].map((contains) => {
                    const chosen =
                      answers[`${row.food_id}:${code}`] === contains
                    return (
                      <Button
                        key={String(contains)}
                        type="button"
                        variant={chosen ? "default" : "outline"}
                        className="min-h-9 pointer-coarse:min-h-11"
                        aria-pressed={chosen}
                        onClick={() => set(row, code, contains)}
                      >
                        {t(
                          contains
                            ? "allergens.contains"
                            : "allergens.contains_not"
                        )}
                      </Button>
                    )
                  })}
                </span>
              </div>
            ))}
          </li>
        ))}
      </ul>
      <p className="mt-4 text-small text-ink-muted">
        {t("allergens.label.take_back")} {t("allergens.label.others")}
      </p>
    </div>
  )
}

function UsedIn({ recipes }: Pick<LabelCheck, "recipes">) {
  const { t, i18n } = useTranslation()
  const list = new Intl.ListFormat(i18n.language, { type: "conjunction" })
  const names = recipes.slice(0, RECIPES_SHOWN).map((r) => r.name)
  const more = recipes.length - names.length
  if (more > 0) names.push(t("allergens.label.more_recipes", { count: more }))
  return (
    <p className="text-small wrap-anywhere text-ink-muted">
      {t("allergens.label.used_in", { recipes: list.format(names) })}
    </p>
  )
}
