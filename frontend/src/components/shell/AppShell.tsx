import { useRouterState } from "@tanstack/react-router"
import { useEffect, useRef, useState } from "react"
import { useTranslation } from "react-i18next"

import { useIsPhone } from "@/components/plan/use-is-phone"
import { Toaster } from "@/components/ui/sonner"
import { focusPageStart } from "@/lib/focus"
import { useProfile } from "@/lib/queries/profile"

import { MobileBottomNav } from "./MobileBottomNav"
import { OfflineBanner } from "./OfflineBanner"
import { SideNav } from "./SideNav"
import { TipLayer } from "./TipLayer"

type AppShellProps = {
  children: React.ReactNode
}

export function AppShell({ children }: AppShellProps) {
  const { t, i18n } = useTranslation()
  const { data: profile } = useProfile()
  const mainRef = useRef<HTMLElement>(null)
  const focusMain = useRouterState({
    select: (s) => s.location.state.focusMain === true,
  })

  // A navigation that asks for it (Finish in the setup wizard) lands focus on
  // the page, not on <body>.
  useEffect(() => {
    if (focusMain) mainRef.current?.focus()
  }, [focusMain])

  // Moving to another section lands focus on the new page, not on the link
  // that was used (WCAG 2.4.3). Within a section (the wizard over the board,
  // search params) focus is left to the page. The resolved location, not the
  // pending one: `location` changes before the new route has rendered, so
  // focus landed on the old page's h1, which then unmounted (focus on body).
  const section = useRouterState({
    select: (s) =>
      (s.resolvedLocation ?? s.location).pathname.split("/")[1] ?? "",
  })
  const lastSection = useRef(section)
  useEffect(() => {
    if (lastSection.current === section) return
    lastSection.current = section
    // A navigation that asks for focusMain gets <main> (the effect above).
    if (!focusMain) focusPageStart()
  }, [section, focusMain])

  // Toasts sit bottom centre, clear of page headings, header actions and
  // the plan's assistant button (bottom right). On phones they float above
  // the tab bar, and on /plan also above the assistant button.
  const phone = useIsPhone()
  const onPlan = useRouterState({
    select: (s) => s.location.pathname === "/plan",
  })
  const phoneOffset = {
    bottom: `calc(var(--tab-bar-inset) + ${onPlan ? "5.25rem" : "0.75rem"})`,
    left: "1rem",
    right: "1rem",
  }

  const [collapsed, setCollapsed] = useState(
    () => localStorage.getItem("sidenav-collapsed") === "true"
  )

  function handleToggle() {
    setCollapsed((prev) => {
      const next = !prev
      localStorage.setItem("sidenav-collapsed", String(next))
      return next
    })
  }

  // Apply the user's saved locale to i18n once the profile loads. Without
  // this the LanguageDetector fallback (browser language) wins even when the
  // user explicitly picked a different language in settings.
  useEffect(() => {
    const saved = profile?.locale
    if (!saved) return
    const current = i18n.language.split("-")[0]
    if (saved !== current) void i18n.changeLanguage(saved)
  }, [profile?.locale, i18n])

  return (
    <div className="flex min-h-svh bg-ground text-ink">
      <a
        href="#main"
        className="sr-only focus:not-sr-only focus:fixed focus:top-4 focus:left-4 focus:z-50 focus:rounded-lg focus:bg-primary focus:px-4 focus:py-2 focus:text-sm focus:font-bold focus:text-on-accent focus:shadow-sheet focus:outline-none"
      >
        {t("common.skip_to_content")}
      </a>
      <SideNav collapsed={collapsed} onToggle={handleToggle} />
      <div className="flex min-w-0 flex-1 flex-col pb-[var(--tab-bar-inset)] md:pb-0">
        <OfflineBanner />
        <main
          id="main"
          ref={mainRef}
          tabIndex={-1}
          className="flex-1 outline-none"
        >
          {children}
        </main>
      </div>
      <MobileBottomNav />
      <TipLayer />
      <Toaster
        position="bottom-center"
        offset={phone ? phoneOffset : "1.5rem"}
        mobileOffset={phoneOffset}
      />
    </div>
  )
}
