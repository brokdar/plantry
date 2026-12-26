import {
  act,
  render as rtlRender,
  screen,
  waitFor,
  within,
} from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { beforeEach, describe, expect, test, vi } from "vitest"

import "@/lib/i18n"

vi.mock("@/lib/queries/ai", () => ({
  useConversationTitles: vi.fn(() => new Map()),
  useAssistantStream: vi.fn(),
  useConversation: vi.fn(),
  useConversations: vi.fn(),
  useDeleteConversation: vi.fn(),
  useUndoChange: vi.fn(),
}))
vi.mock("@/lib/queries/settings", () => ({
  useSettingItems: () => ({ data: {} }),
}))
vi.mock("@/lib/queries/foods", () => ({
  useFood: () => ({ data: undefined }),
}))

import {
  useAssistantStream,
  useConversation,
  useConversations,
  useDeleteConversation,
  useUndoChange,
} from "@/lib/queries/ai"
import { assistantStream } from "@/lib/stores/assistant-stream"
import type { ConversationChange, StepFact } from "@/lib/domain/assistantEvents"
import { mockChange, mockChangeCell, mockPlan } from "@/test/fixtures"
import { createHookWrapper, renderWithRouter } from "@/test/render"

import { AssistantPanel } from "./AssistantPanel"

/** The panel's Undo toast reads the query client (the edit notice's Keep). */
const render = (ui: React.ReactElement) =>
  rtlRender(ui, { wrapper: createHookWrapper() })

function stubQueries(opts: {
  isStreaming?: boolean
  isError?: boolean
  messages?: {
    id: number
    role: "user" | "assistant"
    text: string
    toolUse?: { id: string; name: string }
  }[]
  changes?: ConversationChange[]
  steps?: StepFact[]
  /** Stored messages as the API returns them, instead of `messages`. */
  raw?: unknown[]
  conversations?: { id: number; created_at: string; updated_at: string }[]
}) {
  const undo = vi.fn()
  vi.mocked(useUndoChange).mockReturnValue({
    mutate: undo,
  } as unknown as ReturnType<typeof useUndoChange>)
  const mutateAsync = vi.fn().mockResolvedValue(undefined)
  vi.mocked(useAssistantStream).mockReturnValue({
    mutateAsync,
    abort: vi.fn(),
    isStreaming: opts.isStreaming ?? false,
    isError: opts.isError ?? false,
  } as unknown as ReturnType<typeof useAssistantStream>)
  vi.mocked(useConversation).mockReturnValue({
    data: (opts.raw || opts.messages) && {
      messages:
        opts.raw ??
        opts.messages!.map((m) => ({
          id: m.id,
          role: m.role,
          content: [
            { type: "text", text: m.text },
            ...(m.toolUse
              ? [
                  {
                    type: "tool_use",
                    tool_use_id: m.toolUse.id,
                    tool_use_name: m.toolUse.name,
                  },
                ]
              : []),
          ],
          created_at: "2025-06-10T12:00:00Z",
        })),
      changes: opts.changes ?? [],
      steps: opts.steps,
    },
  } as unknown as ReturnType<typeof useConversation>)
  vi.mocked(useConversations).mockReturnValue({
    data: { items: opts.conversations ?? [], total: 0 },
  } as unknown as ReturnType<typeof useConversations>)
  vi.mocked(useDeleteConversation).mockReturnValue({
    mutate: vi.fn(),
  } as unknown as ReturnType<typeof useDeleteConversation>)
  return { mutateAsync, undo }
}

function renderPanel(
  props: Partial<React.ComponentProps<typeof AssistantPanel>> = {}
) {
  const onClose = vi.fn()
  render(
    <AssistantPanel
      open
      phone={false}
      enabled
      plan={mockPlan}
      onClose={onClose}
      {...props}
    />
  )
  return { onClose }
}

beforeEach(() => {
  vi.clearAllMocks()
  act(() => {
    assistantStream.clear()
  })
})

describe("AssistantPanel shell", () => {
  test("is an aside, not a dialog, from 768 px", () => {
    stubQueries({})
    renderPanel()
    expect(
      screen.getByRole("complementary", { name: "Assistant" })
    ).toBeInTheDocument()
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument()
  })

  test("is a modal sheet on a phone", async () => {
    stubQueries({})
    renderPanel({ phone: true })
    expect(await screen.findByRole("dialog")).toBeInTheDocument()
  })

  test("Escape inside the aside and the close button close it", async () => {
    stubQueries({})
    const user = userEvent.setup()
    const { onClose } = renderPanel()
    await user.keyboard("{Escape}")
    expect(onClose).toHaveBeenCalledTimes(1)
    await user.click(screen.getByRole("button", { name: "Close assistant" }))
    expect(onClose).toHaveBeenCalledTimes(2)
  })

  test("renders nothing when closed", () => {
    stubQueries({})
    renderPanel({ open: false })
    expect(screen.queryByTestId("assistant-panel")).not.toBeInTheDocument()
  })

  test("without a provider it says so, links to Settings and disables the composer", async () => {
    stubQueries({})
    renderWithRouter(
      <AssistantPanel
        open
        phone={false}
        enabled={false}
        plan={mockPlan}
        onClose={vi.fn()}
      />
    )
    expect(await screen.findByText(/No AI provider/)).toBeInTheDocument()
    expect(
      screen.getByRole("link", { name: "Choose one in Settings → Assistant" })
    ).toHaveAttribute("href", "/settings/assistant")
    expect(screen.getByTestId("assistant-composer-input")).toBeDisabled()
    expect(screen.queryByTestId("assistant-chips")).not.toBeInTheDocument()
  })
})

describe("AssistantPanel suggestion chips", () => {
  test("a chip fills the composer and does not send", async () => {
    const { mutateAsync } = stubQueries({})
    const user = userEvent.setup()
    renderPanel()
    await user.click(screen.getByRole("button", { name: "No fish this week" }))
    expect(screen.getByTestId("assistant-composer-input")).toHaveValue(
      "No fish this week"
    )
    expect(mutateAsync).not.toHaveBeenCalled()
  })

  test("are gone once the conversation has turns", () => {
    stubQueries({ messages: [{ id: 1, role: "user", text: "hi" }] })
    act(() => assistantStream.setConversation(1))
    renderPanel()
    expect(screen.queryByTestId("assistant-chips")).not.toBeInTheDocument()
  })
})

describe("AssistantPanel empty state and follow-ups", () => {
  test("an empty conversation lists what the assistant can do", () => {
    stubQueries({})
    renderPanel()
    const list = screen.getByTestId("assistant-empty")
    expect(list.querySelectorAll("li")).toHaveLength(5)
    expect(list).toHaveTextContent("Move a cook day")
    expect(screen.getByTestId("assistant-chips")).toBeInTheDocument()
  })

  test("a past week offers only the asking chip, no change chips", () => {
    stubQueries({})
    const past = {
      ...mockPlan,
      window: { ...mockPlan.window, today: "2099-01-01" },
    }
    renderPanel({ plan: past })
    expect(screen.getByTestId("assistant-chips")).toHaveTextContent(
      "What is planned this week?"
    )
    expect(
      screen.queryByRole("button", { name: "Lighter dinners" })
    ).not.toBeInTheDocument()
    expect(screen.getByTestId("assistant-empty")).toHaveTextContent(
      "This week is over"
    )
  })

  test("follow-up chips show after a finished reply and fill the composer", async () => {
    stubQueries({
      messages: [
        { id: 1, role: "user", text: "plan" },
        { id: 2, role: "assistant", text: "Done." },
      ],
    })
    act(() => assistantStream.setConversation(1))
    const user = userEvent.setup()
    renderPanel()
    expect(screen.queryByTestId("assistant-chips")).not.toBeInTheDocument()
    await user.click(
      within(screen.getByTestId("assistant-followups")).getByRole("button", {
        name: "Make the rest of the week lighter",
      })
    )
    expect(screen.getByTestId("assistant-composer-input")).toHaveValue(
      "Make the rest of the week lighter"
    )
  })

  test("no follow-ups while streaming, after a user message or in a past week", () => {
    stubQueries({
      isStreaming: true,
      messages: [
        { id: 1, role: "user", text: "plan" },
        { id: 2, role: "assistant", text: "Done." },
      ],
    })
    act(() => assistantStream.setConversation(1))
    const { unmount } = render(
      <AssistantPanel
        open
        phone={false}
        enabled
        plan={mockPlan}
        onClose={vi.fn()}
      />
    )
    expect(screen.queryByTestId("assistant-followups")).not.toBeInTheDocument()
    unmount()
    stubQueries({ messages: [{ id: 1, role: "user", text: "plan" }] })
    renderPanel()
    expect(screen.queryByTestId("assistant-followups")).not.toBeInTheDocument()
  })

  test("a past week's follow-ups only ask", () => {
    stubQueries({
      messages: [
        { id: 1, role: "user", text: "what was planned" },
        { id: 2, role: "assistant", text: "Pasta." },
      ],
    })
    act(() => assistantStream.setConversation(1))
    renderPanel({
      plan: {
        ...mockPlan,
        window: { ...mockPlan.window, today: "2099-01-01" },
      },
    })
    const list = screen.getByTestId("assistant-followups")
    expect(list.querySelectorAll("button")).toHaveLength(1)
    expect(list).toHaveTextContent("What is planned this week?")
  })
})

describe("AssistantPanel styling", () => {
  test("the user's message is a neutral bubble, not green; replies are unboxed", () => {
    stubQueries({
      messages: [
        { id: 1, role: "user", text: "hi" },
        { id: 2, role: "assistant", text: "**Hello** there" },
      ],
    })
    act(() => assistantStream.setConversation(1))
    renderPanel()
    const user = screen.getByTestId("assistant-message-user").firstElementChild!
    expect(user.className).toContain("bg-panel-sunken")
    expect(user.className).not.toContain("bg-accent")
    const reply = screen.getByTestId("assistant-message-assistant")
    expect(reply.className).not.toContain("bg-")
    expect(reply.querySelector("strong")).toHaveTextContent("Hello")
  })
})

describe("AssistantPanel after a reload", () => {
  const preview = [
    {
      id: 2,
      role: "assistant",
      content: [
        { type: "text", text: "Please say yes." },
        { type: "tool_use", tool_use_id: "p", tool_use_name: "unlock" },
      ],
      created_at: "2025-06-10T12:00:00Z",
    },
    {
      id: 3,
      role: "tool",
      content: [
        {
          type: "tool_result",
          tool_result_id: "p",
          tool_result_content: JSON.stringify({
            status: "needs_user_confirmation",
            rows: [{ date: "2026-10-31", slot_id: 3, names: ["Chili"] }],
          }),
        },
      ],
      created_at: "2025-06-10T12:00:00Z",
    },
  ]

  test("reopens the most recent conversation when it opens with the panel", () => {
    stubQueries({
      raw: preview,
      conversations: [
        {
          id: 4,
          created_at: "2025-06-09T10:00:00Z",
          updated_at: "2025-06-09T10:00:00Z",
        },
        {
          id: 9,
          created_at: "2025-06-10T10:00:00Z",
          updated_at: "2025-06-10T10:00:00Z",
        },
      ],
    })
    renderPanel()
    expect(assistantStream.get().conversationId).toBe(9)
  })

  test("does not pick a conversation when the panel is opened later", () => {
    stubQueries({
      conversations: [
        {
          id: 4,
          created_at: "2025-06-09T10:00:00Z",
          updated_at: "2025-06-09T10:00:00Z",
        },
      ],
    })
    renderPanel({ open: false })
    expect(assistantStream.get().conversationId).toBeNull()
  })

  test("a stored unlock preview nobody answered shows the card", () => {
    stubQueries({ raw: preview })
    act(() => assistantStream.setConversation(1))
    renderPanel()
    expect(screen.getByTestId("assistant-unlock-card")).toHaveTextContent(
      "Chili"
    )
  })

  test("the card is gone once the user answered", () => {
    stubQueries({
      raw: [
        ...preview,
        {
          id: 4,
          role: "user",
          content: [{ type: "text", text: "Yes, unpin" }],
          created_at: "2025-06-10T12:01:00Z",
        },
      ],
    })
    act(() => assistantStream.setConversation(1))
    renderPanel()
    expect(
      screen.queryByTestId("assistant-unlock-card")
    ).not.toBeInTheDocument()
  })
})

describe("AssistantPanel composer", () => {
  test("sends the typed message for the window, without a mode", async () => {
    const { mutateAsync } = stubQueries({})
    act(() => {
      assistantStream.setDraft("plan my dinner")
    })
    renderPanel()
    act(() => {
      screen.getByTestId("assistant-composer-submit").click()
    })
    await waitFor(() => {
      expect(mutateAsync).toHaveBeenCalledWith({
        conversationId: undefined,
        start: mockPlan.window.start,
        message: "plan my dinner",
        userCount: 0,
      })
    })
  })
})

describe("AssistantPanel optimistic message and send errors", () => {
  test("the sent message shows at once in a new conversation", () => {
    stubQueries({})
    act(() => {
      assistantStream.setPendingUser({ text: "plan my dinner", userCount: 0 })
    })
    renderPanel()
    expect(screen.getByTestId("assistant-message-user")).toHaveTextContent(
      "plan my dinner"
    )
    expect(screen.queryByTestId("assistant-chips")).not.toBeInTheDocument()
  })

  test("in an existing conversation it shows until the transcript holds it, with no duplicate", () => {
    stubQueries({
      messages: [
        { id: 1, role: "user", text: "first" },
        { id: 2, role: "assistant", text: "ok" },
      ],
    })
    act(() => {
      assistantStream.setConversation(1)
      assistantStream.setPendingUser({ text: "second", userCount: 1 })
    })
    renderPanel()
    expect(screen.getAllByTestId("assistant-message-user")).toHaveLength(2)
    expect(screen.getByText("second")).toBeInTheDocument()
  })

  test("is hidden once the refetched transcript holds the message", () => {
    stubQueries({
      messages: [
        { id: 1, role: "user", text: "first" },
        { id: 2, role: "user", text: "second" },
      ],
    })
    act(() => {
      assistantStream.setConversation(1)
      assistantStream.setPendingUser({ text: "second", userCount: 1 })
    })
    renderPanel()
    expect(screen.getAllByText("second")).toHaveLength(1)
  })

  test("a failed send shows the error with Retry, and Retry sends the text again", async () => {
    const { mutateAsync } = stubQueries({})
    act(() => {
      assistantStream.setSendError({
        text: "plan my dinner",
        messageKey: "error.server",
      })
    })
    renderPanel()
    expect(screen.getByTestId("assistant-send-error")).toHaveTextContent(
      "Something went wrong."
    )
    await userEvent.click(screen.getByTestId("assistant-send-retry"))
    expect(mutateAsync).toHaveBeenCalledWith(
      expect.objectContaining({ message: "plan my dinner" })
    )
  })
})

describe("AssistantPanel transcript", () => {
  function openConversation() {
    act(() => {
      assistantStream.setConversation(1)
      assistantStream.appendText("Dinner is planned.")
    })
  }

  test("shows the final reply once after the stream completes", async () => {
    stubQueries({
      messages: [
        { id: 1, role: "user", text: "plan my dinner" },
        { id: 2, role: "assistant", text: "Dinner is planned." },
      ],
    })
    openConversation()
    renderPanel()
    expect(await screen.findByText("Dinner is planned.")).toBeInTheDocument()
    expect(screen.getAllByText("Dinner is planned.")).toHaveLength(1)
  })

  test("shows the streamed text and the status line while streaming", async () => {
    stubQueries({
      isStreaming: true,
      messages: [{ id: 1, role: "user", text: "plan my dinner" }],
    })
    openConversation()
    act(() => assistantStream.setStatus("get_plan"))
    renderPanel()
    expect(await screen.findByText("Dinner is planned.")).toBeInTheDocument()
    expect(screen.getByTestId("assistant-status")).toHaveTextContent(
      "Reading your plan…"
    )
    expect(screen.queryByText(/get_plan/)).not.toBeInTheDocument()
  })

  test("keeps the streamed text when the stream failed", async () => {
    stubQueries({
      isError: true,
      messages: [{ id: 1, role: "user", text: "plan my dinner" }],
    })
    openConversation()
    renderPanel()
    expect(await screen.findByText("Dinner is planned.")).toBeInTheDocument()
  })
})

describe("AssistantPanel changes (F3-AC4)", () => {
  const live = () => ({ ...mockChange(), undone_at: null })
  const oneChange = {
    messages: [
      { id: 1, role: "user" as const, text: "chili 6" },
      {
        id: 2,
        role: "assistant" as const,
        text: "Done.",
        toolUse: { id: "tu_1", name: "apply_changes" },
      },
    ],
  }

  test("a failed tool call shows one failure line, not a change", () => {
    stubQueries({
      raw: [
        {
          id: 2,
          role: "assistant",
          content: [
            {
              type: "tool_use",
              tool_use_id: "r1",
              tool_use_name: "regenerate",
            },
          ],
          created_at: "2025-06-10T12:00:00Z",
        },
        {
          id: 3,
          role: "tool",
          content: [
            {
              type: "tool_result",
              tool_result_id: "r1",
              tool_result_is_error: true,
            },
          ],
          created_at: "2025-06-10T12:00:00Z",
        },
      ],
    })
    act(() => assistantStream.setConversation(1))
    renderPanel()
    expect(screen.getAllByTestId("assistant-failure")).toHaveLength(1)
    expect(screen.getByTestId("assistant-failure")).toHaveTextContent(
      "Nothing was changed"
    )
    expect(screen.queryByTestId("assistant-change")).not.toBeInTheDocument()
  })

  test("past failures are not live regions; a failure of the streaming turn is", () => {
    stubQueries({
      isStreaming: true,
      raw: [
        {
          id: 2,
          role: "assistant",
          content: [
            {
              type: "tool_use",
              tool_use_id: "r1",
              tool_use_name: "regenerate",
            },
          ],
          created_at: "2025-06-10T12:00:00Z",
        },
        {
          id: 3,
          role: "tool",
          content: [
            {
              type: "tool_result",
              tool_result_id: "r1",
              tool_result_is_error: true,
            },
          ],
          created_at: "2025-06-10T12:00:00Z",
        },
      ],
    })
    act(() => {
      assistantStream.setConversation(1)
      assistantStream.addFailure({ id: "live1", tool: "regenerate" })
    })
    renderPanel()
    const [past, live] = screen.getAllByTestId("assistant-failure")
    expect(past).not.toHaveAttribute("role")
    expect(live).toHaveAttribute("role", "status")
  })

  test("a failure after applied changes reads as partial and sits after the change lines", () => {
    stubQueries({})
    act(() => {
      assistantStream.addChange({ ...mockChange(), id: 7 })
      assistantStream.addFailure({ id: "f1", tool: "regenerate" })
    })
    renderPanel()
    const failure = screen.getByTestId("assistant-failure")
    expect(failure).toHaveTextContent("the other changes were applied")
    expect(failure).not.toHaveClass("text-danger")
    const change = screen.getByTestId("assistant-change")
    expect(
      change.compareDocumentPosition(failure) & Node.DOCUMENT_POSITION_FOLLOWING
    ).toBeTruthy()
  })

  test("a failure alone keeps the alarm wording", () => {
    stubQueries({})
    act(() => {
      assistantStream.addFailure({ id: "f1", tool: "regenerate" })
    })
    renderPanel()
    expect(screen.getByTestId("assistant-failure")).toHaveTextContent(
      "Nothing was changed"
    )
  })

  test("the status line is a polite live region and announces a finished reply", () => {
    stubQueries({ isStreaming: true })
    const { rerender } = render(
      <AssistantPanel
        open
        phone={false}
        enabled
        plan={mockPlan}
        onClose={vi.fn()}
      />
    )
    const status = screen.getByTestId("assistant-status")
    expect(status).toHaveAttribute("role", "status")
    expect(status).toHaveAttribute("aria-live", "polite")
    stubQueries({ isStreaming: false })
    rerender(
      <AssistantPanel
        open
        phone={false}
        enabled
        plan={mockPlan}
        onClose={vi.fn()}
      />
    )
    expect(screen.getByTestId("assistant-status")).toHaveTextContent(
      "Reply ready"
    )
  })

  test("a stale undo shows 'Changed since' and no button", () => {
    stubQueries({ ...oneChange, changes: [live()] })
    act(() => {
      assistantStream.setConversation(1)
      assistantStream.setLineState(5, "stale")
    })
    renderPanel()
    const line = screen.getByTestId("assistant-change")
    expect(line).toHaveTextContent("Chili 6 portions (2026-11-03)")
    expect(line).toHaveTextContent("Changed since")
    expect(
      screen.queryByTestId("assistant-change-undo")
    ).not.toBeInTheDocument()
  })

  test("a change that could not be saved says so and has no Undo", () => {
    stubQueries({ ...oneChange })
    act(() => {
      assistantStream.setConversation(1)
      assistantStream.addChange(
        mockChange({ id: 0, recorded: false, undoable: false })
      )
    })
    renderPanel()
    const line = screen.getByTestId("assistant-change")
    expect(line).toHaveTextContent("Chili 6 portions (2026-11-03)")
    expect(screen.getByTestId("assistant-change-unrecorded")).toHaveTextContent(
      "Couldn't be saved, undo not possible"
    )
    expect(
      screen.queryByTestId("assistant-change-undo")
    ).not.toBeInTheDocument()
  })

  test("a change with nothing to undo ends in 'Nothing to undo'", () => {
    stubQueries({ ...oneChange, changes: [live()] })
    act(() => {
      assistantStream.setConversation(1)
      assistantStream.setLineState(5, "nothing_to_undo")
    })
    renderPanel()
    expect(screen.getByTestId("assistant-change-nothing")).toHaveTextContent(
      "Nothing to undo"
    )
    expect(
      screen.queryByTestId("assistant-change-undo")
    ).not.toBeInTheDocument()
  })

  test("a change line has Undo that undoes that change", async () => {
    const { undo } = stubQueries({ ...oneChange, changes: [live()] })
    const user = userEvent.setup()
    act(() => assistantStream.setConversation(1))
    renderPanel()
    await user.click(screen.getByTestId("assistant-change-undo"))
    expect(undo).toHaveBeenCalledWith({ id: 5 })
  })

  test("a persisted undone change is marked undone without a button", () => {
    stubQueries({
      ...oneChange,
      changes: [{ ...mockChange(), undone_at: "2026-11-01T09:04:00Z" }],
    })
    act(() => assistantStream.setConversation(1))
    renderPanel()
    expect(screen.getByTestId("assistant-change")).toHaveAttribute(
      "data-state",
      "undone"
    )
    expect(
      screen.queryByTestId("assistant-change-undo")
    ).not.toBeInTheDocument()
  })

  test("Z1-AC3: a change whose rows are confirmed says so and has no Undo", () => {
    stubQueries({
      ...oneChange,
      changes: [{ ...live(), undo_blocked: "confirmed" }],
    })
    act(() => assistantStream.setConversation(1))
    renderPanel()
    expect(screen.getByTestId("assistant-change-blocked")).toHaveTextContent(
      "Pinned, undo is no longer possible"
    )
    expect(
      screen.queryByTestId("assistant-change-undo")
    ).not.toBeInTheDocument()
  })

  test("Z1-AC4: a single undone change is captioned Undone once, not on its line", () => {
    stubQueries({
      ...oneChange,
      changes: [{ ...mockChange(), undone_at: "2026-11-01T09:04:00Z" }],
    })
    act(() => assistantStream.setConversation(1))
    renderPanel()
    expect(screen.getAllByText("Undone")).toHaveLength(1)
    expect(screen.getByTestId("assistant-turn-undone")).toBeInTheDocument()
  })

  test("Z1-AC4: the turn is captioned Undone once all its changes are undone", () => {
    const undone = "2026-11-01T09:04:00Z"
    const call = (id: string) => ({
      type: "tool_use",
      tool_use_id: id,
      tool_use_name: "apply_changes",
    })
    stubQueries({
      raw: [
        {
          id: 2,
          role: "assistant",
          content: [{ type: "text", text: "Done." }, call("a"), call("b")],
          created_at: "2025-06-10T12:00:00Z",
        },
      ],
      changes: [
        { ...mockChange(), undone_at: undone },
        { ...mockChange({ id: 6 }), undone_at: undone },
      ],
    })
    act(() => assistantStream.setConversation(1))
    renderPanel()
    expect(screen.getByTestId("assistant-turn-undone")).toHaveTextContent(
      "Undone"
    )
  })

  test("Z1-AC4: no caption while a change of the turn is still live", () => {
    stubQueries({ ...oneChange, changes: [live()] })
    act(() => assistantStream.setConversation(1))
    renderPanel()
    expect(
      screen.queryByTestId("assistant-turn-undone")
    ).not.toBeInTheDocument()
  })

  test("the live region reads the change sentence", () => {
    stubQueries({})
    act(() => {
      assistantStream.addChange(
        mockChange({
          text_key: "set_session_portions",
          params: { name: "Chili", portions: 6, frozen: 2 },
        })
      )
    })
    renderPanel()
    expect(screen.getByTestId("assistant-live")).toHaveTextContent(
      "Chili: 6 portions, 2 frozen"
    )
    expect(screen.getByTestId("assistant-change-text")).toHaveTextContent(
      "Chili: 6 portions, 2 frozen"
    )
  })

  test("no Keep all when no cell of the turn is left to keep", () => {
    stubQueries({})
    act(() =>
      assistantStream.addChange(
        mockChange({ id: 5, cells: [mockChangeCell()] })
      )
    )
    act(() => {
      assistantStream.setConversation(1)
      assistantStream.markConversation(1)
    })
    renderPanel()
    expect(screen.getByTestId("assistant-turn-keep-all")).toBeInTheDocument()
    act(() => assistantStream.setLineState(5, "undone"))
    expect(screen.queryByTestId("assistant-turn-keep-all")).toBeNull()
  })

  test("a Keep all announcement gives way to the next change", async () => {
    stubQueries({})
    const cell = mockChangeCell()
    const change = (id: number) =>
      mockChange({ id, cells: [{ ...cell, key: `k${id}` }] })
    act(() => assistantStream.addChange(change(5)))
    act(() => {
      assistantStream.setConversation(1)
      assistantStream.markConversation(1)
    })
    renderPanel()
    // Keep all announces, then a newer change is announced instead.
    await userEvent.click(screen.getByTestId("assistant-turn-keep-all"))
    const live = screen.getByTestId("assistant-live")
    expect(live).toHaveTextContent("Kept")
    act(() =>
      assistantStream.addChange(
        mockChange({
          id: 6,
          text_key: "set_session_portions",
          params: { name: "Chili", portions: 6, frozen: 2 },
        })
      )
    )
    expect(live).toHaveTextContent("Chili: 6 portions, 2 frozen")
  })

  test("no element shows a raw tool name", () => {
    stubQueries({ ...oneChange, changes: [live()] })
    act(() => {
      assistantStream.setConversation(1)
      assistantStream.setStatus("apply_changes")
    })
    renderPanel({})
    expect(screen.queryByText(/apply_changes/)).not.toBeInTheDocument()
    expect(document.body.textContent).not.toMatch(/apply_changes/)
  })

  test("an unlock request shows the card and Yes, unpin sends that text", async () => {
    const { mutateAsync } = stubQueries({})
    const user = userEvent.setup()
    act(() => {
      assistantStream.setUnlockRequest({
        rows: [{ date: "2026-11-02", slot_id: 3, names: ["Chili", "Rice"] }],
      })
    })
    renderPanel()
    expect(screen.getByTestId("assistant-unlock-card")).toHaveTextContent(
      "Monday dinner (Chili, Rice)"
    )
    await user.click(screen.getByRole("button", { name: "Yes, unpin" }))
    expect(mutateAsync).toHaveBeenCalledWith(
      expect.objectContaining({ message: "Yes, unpin" })
    )
  })
})

describe("AssistantPanel steps and Details (PR D)", () => {
  const turn = [
    { id: 1, role: "user" as const, text: "plan my dinner" },
    {
      id: 2,
      role: "assistant" as const,
      text: "Dinner is planned.",
      toolUse: { id: "tu_1", name: "apply_changes" },
    },
  ]
  const fact = (over: Partial<StepFact> = {}): StepFact => ({
    run_id: 31,
    seq: 2,
    tool_use_id: "tu_1",
    tool: "apply_changes",
    kind: "write",
    text_key: "apply_changes",
    params: { count: 2 },
    status: "ok",
    duration_ms: 2000,
    ...over,
  })

  test("lists the live steps while the turn runs, with no tool names", async () => {
    stubQueries({
      isStreaming: true,
      messages: [{ id: 1, role: "user", text: "plan my dinner" }],
    })
    act(() => {
      assistantStream.setConversation(1)
      assistantStream.startStep("a", "get_plan")
      assistantStream.endStep("a", false)
      assistantStream.startStep("b", "apply_changes")
    })
    renderPanel()
    const list = await screen.findByTestId("assistant-steps")
    expect(within(list).getAllByTestId("assistant-step")).toHaveLength(2)
    expect(list).toHaveTextContent("Updating your plan…")
    expect(list.textContent).not.toMatch(/get_plan|apply_changes/)
  })

  test("a finished turn folds into Details under its reply", async () => {
    const user = userEvent.setup()
    stubQueries({ messages: turn, steps: [fact()] })
    act(() => assistantStream.setConversation(1))
    renderPanel()
    expect(screen.queryByTestId("assistant-steps")).toBeNull()
    const toggle = await screen.findByTestId("assistant-details-toggle")
    expect(toggle).toHaveTextContent("Details · 1 step · 2 s")
    await user.click(toggle)
    expect(screen.getByTestId("assistant-details-changed")).toHaveTextContent(
      "Made 2 changes to your plan"
    )
    expect(screen.getByTestId("assistant-details-insights")).toHaveAttribute(
      "href",
      "/settings/assistant/insights?run=31"
    )
  })

  test("a failure line explains itself behind Why?", async () => {
    const user = userEvent.setup()
    stubQueries({
      raw: [
        {
          id: 1,
          role: "user",
          content: [{ type: "text", text: "x" }],
          created_at: "2025-06-10T12:00:00Z",
        },
        {
          id: 2,
          role: "assistant",
          content: [
            { type: "text", text: "Sorry." },
            {
              type: "tool_use",
              tool_use_id: "tu_1",
              tool_use_name: "apply_changes",
            },
          ],
          created_at: "2025-06-10T12:00:00Z",
        },
        {
          id: 3,
          role: "tool",
          content: [
            {
              type: "tool_result",
              tool_result_id: "tu_1",
              tool_result_is_error: true,
              tool_result_content: "{}",
            },
          ],
          created_at: "2025-06-10T12:00:00Z",
        },
      ],
      steps: [fact({ status: "error", message_key: "error.ai.refused" })],
    })
    act(() => assistantStream.setConversation(1))
    renderPanel()
    const why = await screen.findByTestId("assistant-failure-why")
    expect(why).toHaveAttribute("aria-expanded", "false")
    expect(screen.queryByTestId("assistant-failure-reason")).toBeNull()
    await user.click(why)
    expect(screen.getByTestId("assistant-failure-reason")).toHaveTextContent(
      "The assistant declined this request"
    )
  })

  test("a turn that died shows Stopped and never announces Reply ready", async () => {
    stubQueries({
      isError: false,
      messages: [{ id: 1, role: "user", text: "x" }],
    })
    act(() => {
      assistantStream.setConversation(1)
      assistantStream.startStep("a", "apply_changes")
      assistantStream.setErrored(true)
      assistantStream.stopRunning()
    })
    renderPanel()
    expect(await screen.findByTestId("assistant-steps")).toHaveTextContent(
      "Stopped"
    )
    expect(screen.getByTestId("assistant-status")).not.toHaveTextContent(
      "Reply ready"
    )
  })

  test("a reply from before facts lists its calls and says fewer details are kept", async () => {
    const user = userEvent.setup()
    stubQueries({ messages: turn })
    act(() => assistantStream.setConversation(1))
    renderPanel()
    await user.click(await screen.findByTestId("assistant-details-toggle"))
    expect(screen.getByTestId("assistant-details-legacy")).toBeInTheDocument()
    expect(screen.queryByTestId("assistant-details-insights")).toBeNull()
  })
})
