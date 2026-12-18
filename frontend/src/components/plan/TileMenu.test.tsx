import { render, screen, within } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { beforeEach, describe, expect, it, vi } from "vitest"

import i18n from "@/lib/i18n"
import { buildBoard, type BoardCell } from "@/lib/plan/board"
import { mockPlan } from "@/test/fixtures"
import { createHookWrapper } from "@/test/render"

import { PlanCommandsProvider } from "./plan-commands"
import { TileMenu } from "./TileMenu"

vi.mock("@/lib/toast", () => ({ toast: vi.fn(), toastError: vi.fn() }))
vi.mock("@/lib/dates", async (orig) => ({
  ...(await orig<typeof import("@/lib/dates")>()),
  todayISO: () => "2026-11-01",
}))

function cell(key: string, patch: Partial<BoardCell> = {}): BoardCell {
  const found = buildBoard(mockPlan, i18n)
    .days.flatMap((d) => d.cells)
    .find((c) => c.key === key)
  if (!found) throw new Error(key)
  return { ...found, ...patch }
}

function renderMenu(c: BoardCell, { readOnly = false, canAsk = true } = {}) {
  const run = vi.fn()
  const Wrapper = createHookWrapper()
  render(
    <Wrapper>
      <PlanCommandsProvider value={{ run, canAsk }}>
        <TileMenu cell={c} readOnly={readOnly} where="Sun Dinner" />
      </PlanCommandsProvider>
    </Wrapper>
  )
  return run
}

async function open() {
  await userEvent.click(
    screen.getByRole("button", { name: "Actions for Sun Dinner" })
  )
  return screen.findByTestId("tile-menu-content")
}

const items = (menu: HTMLElement) =>
  within(menu)
    .getAllByRole("menuitem")
    .map((m) => m.textContent)

beforeEach(async () => {
  await i18n.changeLanguage("en")
})

describe("TileMenu", () => {
  it("lists a pinned meal's actions in the D13 order", async () => {
    renderMenu(cell("2026-11-01|3"))
    expect(items(await open())).toEqual([
      "Details and recipe",
      "Something else …",
      "Change side",
      "Ask the assistant",
      "Mark as favourite",
      "Tasty",
      "Not again",
      "Move to …",
      "Copy to …",
      "Unpin",
      "Save as routine",
      "Not eating",
      "Eating out",
      "Remove",
    ])
  })

  it("rates only from the meal's day on and words a given rating as take back", async () => {
    renderMenu(cell("2026-11-02|3"))
    const later = items(await open())
    expect(later).not.toContain("Tasty")
    await userEvent.keyboard("{Escape}")

    renderMenu(cell("2026-11-01|3", { rating: "loved", favorite: true }))
    const menus = screen.getAllByRole("button", {
      name: "Actions for Sun Dinner",
    })
    await userEvent.click(menus[1])
    const today = items(await screen.findByTestId("tile-menu-content"))
    expect(today).toContain("Take back “Tasty”")
    expect(today).toContain("No longer a favourite")
  })

  it("runs the command of the chosen item for its cell", async () => {
    const c = cell("2026-11-01|3")
    const run = renderMenu(c)
    await open()
    await userEvent.click(screen.getByRole("menuitem", { name: "Move to …" }))
    expect(run).toHaveBeenCalledWith(c, "move")
  })

  it("offers choose, leftover, routine and away on an empty slot", async () => {
    renderMenu(cell("2026-10-31|1"))
    expect(items(await open())).toEqual([
      "Choose a dish …",
      "Eat a leftover …",
      "Use a routine …",
      "Let the assistant fill it",
      "Not eating",
      "Eating out",
    ])
  })

  it("leaves the assistant out without a provider", async () => {
    renderMenu(cell("2026-11-01|3"), { canAsk: false })
    expect(items(await open())).not.toContain("Ask the assistant")
  })

  it("keeps only details and feedback on a past week", async () => {
    renderMenu(cell("2026-11-01|3"), { readOnly: true })
    expect(items(await open())).toEqual([
      "Details and recipe",
      "Mark as favourite",
      "Tasty",
      "Not again",
    ])
  })
})
