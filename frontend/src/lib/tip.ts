/**
 * The app's one tooltip system (plan redesign D11): an element carries its
 * text in `data-tip`, lines separated by "|", and `TipLayer` shows it. The
 * first line is the title. `tip` builds the attribute value and drops empty
 * lines.
 */
export function tip(...lines: (string | null | undefined | false)[]): string {
  return lines
    .filter((l): l is string => typeof l === "string" && l !== "")
    .map((l) => l.replaceAll("|", "/"))
    .join("|")
}
