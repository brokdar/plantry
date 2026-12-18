/**
 * Copies `text` to the clipboard. `navigator.clipboard` exists only in a
 * secure context (HTTPS or localhost), and Plantry is usually opened over
 * plain HTTP on the LAN, so without it (or when it refuses) the text goes
 * through a hidden textarea and `document.execCommand("copy")`. Rejects
 * when neither works.
 */
export async function copyText(text: string): Promise<void> {
  if (navigator.clipboard?.writeText) {
    try {
      await navigator.clipboard.writeText(text)
      return
    } catch {
      // Refused (no permission, no focus): try the old way below.
    }
  }
  const area = document.createElement("textarea")
  area.value = text
  area.setAttribute("readonly", "")
  area.style.position = "fixed"
  area.style.opacity = "0"
  area.style.pointerEvents = "none"
  const focused = document.activeElement as HTMLElement | null
  // Inside an open dialog: its focus trap would pull focus (and the
  // selection) back from a textarea outside it.
  const host = focused?.closest("[role=dialog]") ?? document.body
  host.append(area)
  area.focus()
  area.select()
  let ok = false
  try {
    ok = document.execCommand("copy")
  } finally {
    area.remove()
    focused?.focus()
  }
  if (!ok) throw new Error("copy refused")
}
