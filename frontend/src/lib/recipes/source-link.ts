/** Only http(s) sources become links; the host is the visible label. */
export function sourceLink(
  url: string | null | undefined
): { href: string; host: string } | null {
  if (!url) return null
  try {
    const parsed = new URL(url)
    if (parsed.protocol !== "http:" && parsed.protocol !== "https:") return null
    return { href: url, host: parsed.hostname.replace(/^www\./, "") }
  } catch {
    return null
  }
}
