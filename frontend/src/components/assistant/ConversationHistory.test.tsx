import { act, screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { beforeEach, describe, expect, test, vi } from "vitest"

import { renderWithRouter } from "@/test/render"

const offer = vi.fn()
vi.mock("@/lib/queries/plan", () => ({
  UNDO_MS: 6000,
  useUndoToast: () => offer,
}))
vi.mock("@/lib/queries/ai", () => ({
  useConversationTitles: vi.fn(() => new Map()),
  useConversations: vi.fn(),
  useDeleteConversation: vi.fn(),
}))

import {
  useConversations,
  useConversationTitles,
  useDeleteConversation,
} from "@/lib/queries/ai"
import { assistantStream } from "@/lib/stores/assistant-stream"

import { ConversationHistory } from "./ConversationHistory"

function stubConversations(
  items: Array<{ id: number; title?: string; created_at: string }>
) {
  vi.mocked(useConversations).mockReturnValue({
    data: { items, total: items.length },
  } as unknown as ReturnType<typeof useConversations>)
  const mutate = vi.fn()
  vi.mocked(useDeleteConversation).mockReturnValue({
    mutate,
  } as unknown as ReturnType<typeof useDeleteConversation>)
  return { mutate }
}

beforeEach(() => {
  vi.clearAllMocks()
  assistantStream.clear()
})

describe("ConversationHistory", () => {
  test("renders empty state when no conversations exist", async () => {
    stubConversations([])
    renderWithRouter(<ConversationHistory />)

    await userEvent.click(
      await screen.findByRole("button", { name: /Open history/ })
    )
    expect(await screen.findByText("No conversations yet.")).toBeInTheDocument()
  })

  test("shows the first message as a short title with the time", async () => {
    stubConversations([{ id: 7, created_at: "2024-01-01T12:00:00Z" }])
    vi.mocked(useConversationTitles).mockReturnValue(
      new Map([[7, "Make the chili 6 portions"]])
    )
    renderWithRouter(<ConversationHistory />)
    await userEvent.click(
      await screen.findByRole("button", { name: /Open history/ })
    )
    const row = await screen.findByTestId("assistant-history-item-7")
    expect(row).toHaveTextContent("Make the chili 6 portions")
    expect(row).toHaveTextContent("Jan 1")
  })

  test("reads the conversation titles only while the popover is open", async () => {
    stubConversations([{ id: 7, created_at: "2024-01-01T12:00:00Z" }])
    renderWithRouter(<ConversationHistory />)
    const lastEnabled = () =>
      vi.mocked(useConversationTitles).mock.calls.at(-1)?.[1]
    await screen.findByRole("button", { name: /Open history/ })
    expect(lastEnabled()).toBe(false)
    await userEvent.click(screen.getByRole("button", { name: /Open history/ }))
    await screen.findByTestId("assistant-history-item-7")
    expect(lastEnabled()).toBe(true)
  })

  test("selecting a conversation sets it active", async () => {
    stubConversations([
      { id: 7, title: "planning Tuesday", created_at: "2024-01-01T12:00:00Z" },
    ])
    renderWithRouter(<ConversationHistory />)

    await userEvent.click(
      await screen.findByRole("button", { name: /Open history/ })
    )
    await userEvent.click(
      await screen.findByRole("button", { name: /Open conversation/ })
    )
    expect(assistantStream.get().conversationId).toBe(7)
  })

  async function openAndDelete(setup: ReturnType<typeof userEvent.setup>) {
    await setup.click(
      await screen.findByRole("button", { name: /Open history/ })
    )
    await setup.click(
      await screen.findByRole("button", {
        name: "Delete conversation: old chat",
      })
    )
  }

  test("delete hides the row, offers Undo and deletes after the toast runs out", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true })
    try {
      const { mutate } = stubConversations([
        { id: 9, title: "old chat", created_at: "2024-01-01T12:00:00Z" },
      ])
      renderWithRouter(<ConversationHistory />)
      await openAndDelete(
        userEvent.setup({ advanceTimers: vi.advanceTimersByTime })
      )
      expect(screen.queryByTestId("assistant-history-item-9")).toBeNull()
      expect(offer).toHaveBeenCalledWith(
        "Conversation deleted",
        expect.any(Function)
      )
      expect(mutate).not.toHaveBeenCalled()
      act(() => {
        vi.advanceTimersByTime(6000)
      })
      expect(mutate).toHaveBeenCalledWith(9, expect.any(Object))
    } finally {
      vi.useRealTimers()
    }
  })

  test("Undo brings the row back and never deletes", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true })
    try {
      const { mutate } = stubConversations([
        { id: 9, title: "old chat", created_at: "2024-01-01T12:00:00Z" },
      ])
      renderWithRouter(<ConversationHistory />)
      await openAndDelete(
        userEvent.setup({ advanceTimers: vi.advanceTimersByTime })
      )
      act(() => {
        offer.mock.calls[0][1]()
      })
      expect(screen.getByTestId("assistant-history-item-9")).toBeInTheDocument()
      act(() => {
        vi.advanceTimersByTime(7000)
      })
      expect(mutate).not.toHaveBeenCalled()
    } finally {
      vi.useRealTimers()
    }
  })

  test("closing the panel commits a pending delete", async () => {
    const { mutate } = stubConversations([
      { id: 9, title: "old chat", created_at: "2024-01-01T12:00:00Z" },
    ])
    const { unmount } = renderWithRouter(<ConversationHistory />)
    await openAndDelete(userEvent.setup())
    expect(mutate).not.toHaveBeenCalled()
    unmount()
    expect(mutate).toHaveBeenCalledWith(9, expect.any(Object))
  })

  test("the trigger names the count in words", async () => {
    stubConversations([
      { id: 1, title: "a", created_at: "2024-01-01T12:00:00Z" },
      { id: 2, title: "b", created_at: "2024-01-02T12:00:00Z" },
    ])
    renderWithRouter(<ConversationHistory />)
    expect(
      await screen.findByRole("button", {
        name: "Open history, 2 conversations",
      })
    ).toBeInTheDocument()
  })

  test("falls back to date when no title", async () => {
    stubConversations([{ id: 11, created_at: "2024-03-15T09:30:00Z" }])
    renderWithRouter(<ConversationHistory />)

    await userEvent.click(
      await screen.findByRole("button", { name: /Open history/ })
    )
    // Label falls back to a formatted date — assert the item is rendered.
    expect(
      await screen.findByTestId("assistant-history-item-11")
    ).toBeInTheDocument()
  })
})
