import { Link } from "@tanstack/react-router"
import { ClipboardCopy } from "lucide-react"
import { useMemo } from "react"
import { useTranslation } from "react-i18next"

import { PlanOverlay } from "@/components/plan/PlanOverlay"
import { Button } from "@/components/ui/button"
import type { ShoppingList, ShoppingRange } from "@/lib/api/shopping"
import { useKitchen } from "@/lib/queries/kitchen"
import { useShoppingList } from "@/lib/queries/shopping"
import { toast } from "@/lib/toast"
import { copyText } from "@/lib/clipboard"

import { shoppingText } from "./CopyAsText"
import { SectionList } from "./SectionList"
import { AtHomeGroup } from "./ShopPage"
import { countItems, splitAtHome, useTicked, useUsedIn } from "./shop-list"

/**
 * The plan's shopping list (plan redesign D3) in an overlay over the board:
 * every ingredient of the window's meals, a batch once on its cook day, the
 * basics apart under "Probably at home", the dishes of a line on hover and
 * a copy button. The same list as /shop, which it links to.
 */
export function ShoppingOverlay({
  range,
  open,
  onClose,
}: {
  range: ShoppingRange
  open: boolean
  onClose: () => void
}) {
  const { t } = useTranslation()
  return (
    <PlanOverlay
      open={open}
      onOpenChange={(o) => !o && onClose()}
      title={t("plan.shopping.title")}
      testId="shopping-overlay"
    >
      {open && <Body range={range} />}
    </PlanOverlay>
  )
}

function Body({ range }: { range: ShoppingRange }) {
  const { t } = useTranslation()
  const query = useShoppingList(range)
  return (
    <div className="flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto px-6 pt-4 pb-6 max-sm:px-4">
      {query.data ? (
        <Loaded list={query.data} />
      ) : (
        <>
          <div className="flex justify-end">
            <OpenShop range={range} />
          </div>
          {query.isError ? (
            <p role="alert" className="text-[14px] text-ink">
              {t("shop.error")}
            </p>
          ) : (
            <p role="status" className="text-[14px] text-ink-muted">
              {t("shop.loading")}
            </p>
          )}
        </>
      )}
    </div>
  )
}

/** The full list on /shop: range picker, in-store mode. */
function OpenShop({ range }: { range: ShoppingRange }) {
  const { t } = useTranslation()
  return (
    <Button asChild variant="ghost" className="h-10 px-3">
      <Link to="/shop" search={{ from: range.from, to: range.to }}>
        {t("plan.shopping.open_shop")}
      </Link>
    </Button>
  )
}

function Loaded({ list }: { list: ShoppingList }) {
  const { t, i18n } = useTranslation()
  const [ticked, toggle] = useTicked(list)
  const usedIn = useUsedIn(list.range.window_start)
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

  async function copy() {
    try {
      await copyText(shoppingText(buy, ticked, i18n))
      toast.success(t("shop.copied"))
    } catch {
      toast.error(t("shop.copy_failed"))
    }
  }

  return (
    <>
      <div className="flex flex-wrap items-center justify-between gap-3">
        <p
          className="text-[14px] text-ink-muted tabular-nums"
          data-testid={list.count === 0 ? "shop-empty" : "shop-count"}
        >
          {list.count === 0
            ? t("shop.empty")
            : t("shop.items", { count: buyCount })}
        </p>
        <div className="flex items-center gap-2">
          <OpenShop range={list.range} />
          {buyCount > 0 && (
            <Button
              variant="outline"
              onClick={() => void copy()}
              className="h-10 gap-2 px-3"
              data-testid="shopping-copy"
            >
              <ClipboardCopy strokeWidth={1.5} aria-hidden="true" />
              {t("shop.copy")}
            </Button>
          )}
        </div>
      </div>
      {buyCount > 0 && (
        <SectionList
          sections={buy}
          ticked={ticked}
          onToggle={toggle}
          usedIn={usedIn}
        />
      )}
      {homeCount > 0 && (
        <AtHomeGroup
          sections={home}
          count={homeCount}
          ticked={ticked}
          onToggle={toggle}
          usedIn={usedIn}
          large={false}
        />
      )}
    </>
  )
}
