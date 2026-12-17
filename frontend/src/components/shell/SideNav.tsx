import { useEffect, useState } from "react"
import { Link, useLocation } from "@tanstack/react-router"
import { ChevronLeft, Leaf, MessageSquareWarning, Settings } from "lucide-react"
import { useTranslation } from "react-i18next"

import { openProblemReport } from "@/lib/problem-report"
import { cn } from "@/lib/utils"
import { GeneratePlanButton } from "./GeneratePlanButton"
import { usePrimaryNav } from "./primary-nav"
import { SideNavItem } from "./SideNavItem"

function useIsLg() {
  const [isLg, setIsLg] = useState(
    () => window.matchMedia("(min-width: 1024px)").matches
  )
  useEffect(() => {
    const mq = window.matchMedia("(min-width: 1024px)")
    const handler = (e: MediaQueryListEvent) => setIsLg(e.matches)
    mq.addEventListener("change", handler)
    return () => mq.removeEventListener("change", handler)
  }, [])
  return isLg
}

/** The docked assistant panel (380 px, from 1280 px) leaves the board too
 *  narrow below 1600 px: the nav shrinks to its icon rail meanwhile. */
function useDockedAssistantRail() {
  const open = useLocation({
    select: (l) =>
      l.pathname === "/plan" &&
      ((l.search as { assistant?: unknown }).assistant === 1 ||
        (l.search as { assistant?: unknown }).assistant === "1"),
  })
  const [narrow, setNarrow] = useState(
    () =>
      window.matchMedia("(min-width: 1280px) and (max-width: 1599.98px)")
        .matches
  )
  useEffect(() => {
    const mq = window.matchMedia(
      "(min-width: 1280px) and (max-width: 1599.98px)"
    )
    const handler = (e: MediaQueryListEvent) => setNarrow(e.matches)
    mq.addEventListener("change", handler)
    return () => mq.removeEventListener("change", handler)
  }, [])
  return open && narrow
}

type SideNavProps = {
  collapsed: boolean
  onToggle: () => void
}

export function SideNav({ collapsed, onToggle }: SideNavProps) {
  const { t } = useTranslation()
  const isLg = useIsLg()
  const panelRail = useDockedAssistantRail()
  const isRail = !isLg || collapsed || panelRail
  const items = usePrimaryNav()
  const settingsActive = useLocation({
    select: (l) => l.pathname.startsWith("/settings"),
  })
  // The width animates only once the user toggles it: on load the persisted
  // state renders at its final width instead of visibly settling.
  const [animate, setAnimate] = useState(false)

  return (
    <div
      className={cn(
        "hide-scrollbar hidden h-screen shrink-0 flex-col overflow-y-auto md:flex",
        "sticky top-0 left-0 border-r border-line bg-panel",
        animate && "transition-[width] duration-200",
        isRail ? "w-20 px-3 pt-8 pb-10" : "w-52 py-8 pr-0 pl-3"
      )}
      data-testid="sidenav"
      data-collapsed={isRail}
    >
      {isRail ? (
        <div className="mb-8 flex justify-center">
          <Link
            to="/"
            aria-label={t("nav.brand")}
            className="flex size-10 items-center justify-center rounded-lg bg-accent text-on-accent"
          >
            <Leaf className="size-5" aria-hidden />
          </Link>
        </div>
      ) : (
        <Link
          to="/"
          aria-label={t("nav.brand")}
          className="mb-10 block px-4"
          data-testid="sidenav-brand"
        >
          <span className="font-heading text-xl font-bold tracking-tight text-ink">
            {t("nav.brand")}
          </span>
        </Link>
      )}

      <nav
        aria-label={t("nav.primary")}
        className={cn("flex flex-1 flex-col", isRail ? "gap-2" : "gap-1 pr-4")}
      >
        {items.map((item) => (
          <SideNavItem
            key={item.id}
            to={item.to}
            label={t(item.labelKey)}
            icon={item.icon}
            active={item.active}
            variant={isRail ? "rail" : "default"}
          />
        ))}
      </nav>

      <div
        className={cn(
          "mt-auto flex flex-col items-center gap-3 pt-4",
          !isRail && "pr-4"
        )}
      >
        <GeneratePlanButton variant={isRail ? "rail" : "default"} />
        {isRail ? (
          <Link
            to="/settings"
            aria-label={t("nav.settings")}
            title={t("nav.settings")}
            aria-current={settingsActive ? "page" : undefined}
            data-active={settingsActive}
            className="flex size-10 items-center justify-center rounded-lg text-ink-muted transition-colors duration-150 ease-out hover:bg-panel-sunken hover:text-ink focus-visible:ring-2 focus-visible:ring-accent focus-visible:outline-none data-[active=true]:bg-accent/10 data-[active=true]:text-accent"
            data-testid="sidenav-settings"
          >
            <Settings className="size-5" strokeWidth={1.5} aria-hidden />
          </Link>
        ) : (
          <div className="w-full">
            <SideNavItem
              to="/settings"
              label={t("nav.settings")}
              icon={Settings}
              active={settingsActive}
            />
          </div>
        )}
        <button
          type="button"
          onClick={openProblemReport}
          aria-label={isRail ? t("problem.entry") : undefined}
          title={isRail ? t("problem.entry") : undefined}
          className={cn(
            "flex items-center text-ink-muted transition-colors duration-150 ease-out hover:bg-panel-sunken hover:text-ink focus-visible:ring-2 focus-visible:ring-accent focus-visible:outline-none",
            isRail
              ? "size-10 justify-center rounded-lg"
              : "w-full gap-3 rounded-lg py-2 pr-2 pl-4 text-left text-sm"
          )}
          data-testid="sidenav-report-problem"
        >
          <MessageSquareWarning
            className="size-5 shrink-0"
            strokeWidth={1.5}
            aria-hidden
          />
          {!isRail && <span>{t("problem.entry")}</span>}
        </button>
        {isLg && !panelRail && (
          <button
            type="button"
            onClick={() => {
              setAnimate(true)
              onToggle()
            }}
            aria-label={
              collapsed ? t("nav.expand_sidebar") : t("nav.collapse_sidebar")
            }
            className="flex size-8 items-center justify-center rounded-lg text-ink-muted transition-colors hover:bg-panel-sunken hover:text-ink"
          >
            <ChevronLeft
              className={cn(
                "size-4 transition-transform duration-200",
                collapsed && "rotate-180"
              )}
              strokeWidth={1.5}
              aria-hidden
            />
          </button>
        )}
      </div>
    </div>
  )
}
