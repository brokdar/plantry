import { act, render, screen, waitFor } from "@testing-library/react"
import {
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  Outlet,
  RouterProvider,
} from "@tanstack/react-router"
import { describe, expect, test, vi } from "vitest"
import "@/lib/i18n"

import { AppShell } from "./AppShell"

vi.mock("@/lib/queries/profile", () => ({
  useProfile: () => ({ data: undefined }),
}))
vi.mock("@/components/plan/use-is-phone", () => ({ useIsPhone: () => false }))
vi.mock("./SideNav", () => ({ SideNav: () => null }))
vi.mock("./MobileBottomNav", () => ({ MobileBottomNav: () => null }))
vi.mock("./OfflineBanner", () => ({ OfflineBanner: () => null }))
vi.mock("@/components/ui/sonner", () => ({ Toaster: () => null }))

// /shop has a loader that resolves later, so the router's pending location
// changes before the Shop page renders: the window in which focus used to
// land on the old page's h1 and then fall to <body> when it unmounted.
function setup() {
  let release!: () => void
  const gate = new Promise<void>((r) => (release = r))
  const root = createRootRoute({
    component: () => (
      <AppShell>
        <Outlet />
      </AppShell>
    ),
  })
  const today = createRoute({
    getParentRoute: () => root,
    path: "/today",
    component: () => <h1>Today</h1>,
  })
  const shop = createRoute({
    getParentRoute: () => root,
    path: "/shop",
    loader: () => gate,
    component: () => <h1>Shop</h1>,
  })
  const router = createRouter({
    routeTree: root.addChildren([today, shop]),
    history: createMemoryHistory({ initialEntries: ["/today"] }),
  })
  render(<RouterProvider router={router} />)
  return { router, release }
}

describe("AppShell section focus", () => {
  test("moving to another section focuses the new page's h1 once it rendered", async () => {
    const { router, release } = setup()
    await screen.findByRole("heading", { name: "Today" })

    let nav!: Promise<void>
    act(() => {
      nav = router.navigate({ to: "/shop" })
    })
    await act(async () => {
      release()
      await nav
    })

    const h1 = await screen.findByRole("heading", { name: "Shop" })
    await waitFor(() => expect(document.activeElement).toBe(h1))
  })

  test("a navigation that asks for focusMain gets <main>", async () => {
    const { router, release } = setup()
    await screen.findByRole("heading", { name: "Today" })
    release()

    await act(async () => {
      await router.navigate({ to: "/shop", state: { focusMain: true } })
    })

    await screen.findByRole("heading", { name: "Shop" })
    await waitFor(() =>
      expect(document.activeElement).toBe(screen.getByRole("main"))
    )
  })
})
