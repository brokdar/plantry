import { Link } from "@tanstack/react-router"
import { ChevronDown, ClipboardCopy, ShoppingCart } from "lucide-react"
import { useMemo, useState } from "react"
import { useTranslation } from "react-i18next"

import { Button } from "@/components/ui/button"
import { ApiError } from "@/lib/api/client"
import type {
  ShoppingList,
  ShoppingRange,
  ShoppingSection,
} from "@/lib/api/shopping"
import { useWakeLock } from "@/lib/hooks/useWakeLock"
import { useKitchen } from "@/lib/queries/kitchen"
import { usePlan } from "@/lib/queries/plan"
import { useShoppingList } from "@/lib/queries/shopping"
import { toast } from "@/lib/toast"
import { cn } from "@/lib/utils"
import { copyText } from "@/lib/clipboard"

import { shoppingText } from "./CopyAsText"
import { countItems, splitAtHome, useTicked, useUsedIn } from "./shop-list"
import { RangePicker } from "./RangePicker"
import { SectionList } from "./SectionList"
import type { UsedInContext } from "./ShoppingRow"

interface ShopPageProps {
  /** The range from the URL; without it the server's default for the
   *  anchored window. */
  range?: ShoppingRange
  onRangeChange: (range: ShoppingRange) => void
}

/**
 * `/shop` (UX §5.7): everything to buy for a range in one walk through the
 * store. `GET /api/shopping-list` renders the list; `GET /api/plan` for the
 * range's window adds batch colours and slot names to the "used in" rows.
 */
export function ShopPage({ range, onRangeChange }: ShopPageProps) {
  const { t } = useTranslation()
  const query = useShoppingList(range)

  if (query.isPending) {
    return (
      <Frame>
        <div
          role="status"
          aria-label={t("shop.loading")}
          className="flex flex-col gap-8"
          data-testid="shop-skeleton"
        >
          <div className="flex flex-col gap-2">
            <Block className="h-9 w-72" />
            <Block className="h-4 w-40" />
          </div>
          {[0, 1].map((s) => (
            <div key={s} className="flex flex-col gap-2">
              <Block className="h-6 w-32" />
              {[0, 1, 2].map((i) => (
                <Block key={i} className="h-11" />
              ))}
            </div>
          ))}
        </div>
      </Frame>
    )
  }
  if (query.isError) {
    return (
      <ShopError
        error={query.error}
        range={range}
        onRangeChange={onRangeChange}
        onRetry={() => void query.refetch()}
      />
    )
  }
  return <ShopLoaded list={query.data} onRangeChange={onRangeChange} />
}

/**
 * The list failed. A refused range (4xx) names the problem and has no Retry,
 * since retrying cannot help; the range picker stays, its presets anchored
 * on the current window, so another range is one tap away.
 */
function ShopError({
  error,
  range,
  onRangeChange,
  onRetry,
}: {
  error: Error
  range?: ShoppingRange
  onRangeChange: (range: ShoppingRange) => void
  onRetry: () => void
}) {
  const { t } = useTranslation()
  const current = usePlan().data?.window
  const refused =
    error instanceof ApiError && error.status >= 400 && error.status < 500
  const planWindow = current && { from: current.start, to: current.end }

  return (
    <Frame>
      <div className="flex flex-col gap-6">
        {planWindow && (
          <header>
            <RangePicker
              range={range ?? planWindow}
              window={planWindow}
              onChange={onRangeChange}
            />
          </header>
        )}
        <div role="alert" className="flex flex-col items-start gap-3">
          <p className="text-body text-ink">
            {refused ? t(error.messageKey) : t("shop.error")}
          </p>
          {!refused && (
            <Button variant="outline" onClick={onRetry}>
              {t("common.retry")}
            </Button>
          )}
        </div>
      </div>
    </Frame>
  )
}

function ShopLoaded({
  list,
  onRangeChange,
}: {
  list: ShoppingList
  onRangeChange: (range: ShoppingRange) => void
}) {
  const { t, i18n } = useTranslation()
  const { range } = list
  const planWindow = { from: range.window_start, to: range.window_end }
  const [ticked, toggle, clearTicked] = useTicked(list)
  const [inStore, setInStore] = useState(false)
  useWakeLock(inStore)
  const usedIn = useUsedIn(range.window_start)
  const { data: kitchen } = useKitchen()
  const { buy, home } = useMemo(
    () =>
      splitAtHome(
        list.sections,
        kitchen?.basics.map((b) => b.id)
      ),
    [list.sections, kitchen]
  )
  const buyCount = countItems(buy)
  const homeCount = countItems(home)

  const tickedCount = [...ticked].filter((id) =>
    buy.some((s) => s.items.some((i) => i.food_id === id))
  ).length
  const allDone = buyCount > 0 && tickedCount === buyCount

  async function copy() {
    try {
      await copyText(shoppingText(buy, ticked, i18n))
      toast.success(t("shop.copied"))
    } catch {
      toast.error(t("shop.copy_failed"))
    }
  }

  return (
    <Frame>
      <div className="flex flex-col gap-6">
        <header className="flex flex-wrap items-end justify-between gap-x-6 gap-y-3">
          <div className="flex min-w-0 flex-col gap-1">
            <RangePicker
              range={{ from: range.from, to: range.to }}
              window={planWindow}
              onChange={onRangeChange}
            />
            <p
              className="text-small text-ink-muted tabular-nums"
              data-testid="shop-count"
            >
              {t("shop.items", { count: buyCount })}
              {buyCount > 0 && ` · ${t("shop.ticked", { count: tickedCount })}`}
            </p>
          </div>
          {buyCount > 0 && (
            <div className="flex items-center gap-2">
              <Button
                variant={inStore ? "default" : "outline"}
                aria-pressed={inStore}
                onClick={() => setInStore((v) => !v)}
                className="h-11 gap-2 px-3 lg:hidden"
              >
                <ShoppingCart strokeWidth={1.5} aria-hidden="true" />
                {t("shop.in_store")}
              </Button>
              <Button
                variant="outline"
                onClick={() => void copy()}
                className="hidden h-11 gap-2 px-3 md:inline-flex md:pointer-fine:h-9"
              >
                <ClipboardCopy strokeWidth={1.5} aria-hidden="true" />
                {t("shop.copy")}
              </Button>
            </div>
          )}
        </header>

        {list.count === 0 ? (
          <div
            className="flex flex-col items-start gap-3 rounded-lg border border-line bg-panel p-6"
            data-testid="shop-empty"
          >
            <p className="font-heading text-h3 text-ink">{t("shop.empty")}</p>
            <Button asChild className="h-11 md:pointer-fine:h-9">
              <Link to="/plan" search={{ start: range.window_start }}>
                {t("shop.go_to_plan")}
              </Link>
            </Button>
          </div>
        ) : (
          <>
            {allDone && (
              <p
                role="status"
                className="font-heading text-h3 text-success"
                data-testid="shop-all-done"
              >
                {t("shop.all_done", { count: buyCount })}
              </p>
            )}
            {buyCount > 0 && (
              <SectionList
                sections={buy}
                ticked={ticked}
                onToggle={toggle}
                usedIn={usedIn}
                large={inStore}
              />
            )}
            {homeCount > 0 && (
              <AtHomeGroup
                sections={home}
                count={homeCount}
                ticked={ticked}
                onToggle={toggle}
                usedIn={usedIn}
                large={inStore}
              />
            )}
            <div
              className={cn(
                "flex items-center gap-2",
                inStore &&
                  "sticky bottom-[var(--tab-bar-inset)] -mx-4 border-t border-line bg-ground px-4 py-3"
              )}
            >
              {tickedCount > 0 && (
                <Button
                  variant="outline"
                  onClick={clearTicked}
                  className="h-11 md:pointer-fine:h-9"
                >
                  {t("shop.clear_ticked")}
                </Button>
              )}
              {inStore && (
                <Button
                  onClick={() => setInStore(false)}
                  className="ml-auto h-11"
                >
                  {t("shop.in_store_exit")}
                </Button>
              )}
            </div>
          </>
        )}
      </div>
    </Frame>
  )
}

/** "Probably at home": the basics on the list, collapsed until opened. */
export function AtHomeGroup({
  sections,
  count,
  ticked,
  onToggle,
  usedIn,
  large,
}: {
  sections: readonly ShoppingSection[]
  count: number
  ticked: ReadonlySet<number>
  onToggle: (foodId: number) => void
  usedIn: UsedInContext
  large: boolean
}) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  return (
    <section data-testid="shop-at-home" className="flex flex-col gap-3">
      <Button
        variant="ghost"
        aria-expanded={open}
        aria-controls="shop-at-home-list"
        aria-label={t("shop.at_home_toggle", { count })}
        onClick={() => setOpen((v) => !v)}
        className="h-11 w-full justify-between px-0 text-h3 font-semibold text-ink"
      >
        <span aria-hidden="true">
          {t("shop.at_home_group")}{" "}
          <span className="text-small font-normal text-ink-muted tabular-nums">
            {count}
          </span>
        </span>
        <ChevronDown
          strokeWidth={1.5}
          aria-hidden="true"
          className={cn(
            "transition-transform duration-150 ease-out",
            open && "rotate-180"
          )}
        />
      </Button>
      {open && (
        <div id="shop-at-home-list">
          <SectionList
            sections={sections}
            ticked={ticked}
            onToggle={onToggle}
            usedIn={usedIn}
            large={large}
            atHome
          />
        </div>
      )}
    </section>
  )
}

function Frame({ children }: { children: React.ReactNode }) {
  return (
    <div className="mx-auto w-full max-w-5xl px-4 py-6 md:px-8 md:py-8">
      {children}
    </div>
  )
}

function Block({ className }: { className: string }) {
  return (
    <div
      className={cn("animate-pulse rounded-cell bg-panel-sunken", className)}
    />
  )
}
