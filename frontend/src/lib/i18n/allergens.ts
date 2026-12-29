import type { TFunction } from "i18next"

/** An allergen group as something an ingredient contains. The settings say
 *  what a chip is checked as ("all dairy"), which reads wrong for dairy and
 *  lactose here, so those two have their own words. */
export function allergenName(code: string, t: TFunction): string {
  return t(
    [`allergens.name.${code}`, `settings_page.household.allergen.${code}`],
    { defaultValue: code }
  )
}
