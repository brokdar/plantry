import { render, screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"

vi.mock("@/lib/api/problem-reports", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/lib/api/problem-reports")>()),
  sendProblemReport: vi.fn(),
}))
vi.mock("sonner", () => ({ toast: { success: vi.fn(), error: vi.fn() } }))

import { sendProblemReport } from "@/lib/api/problem-reports"
import { clearFailedCalls, recordFailedCall } from "@/lib/api/failed-calls"
import { closeProblemReport, openProblemReport } from "@/lib/problem-report"
import "@/lib/i18n"
import { toast } from "sonner"

import { ProblemReportDialog } from "./ProblemReportDialog"

const send = vi.mocked(sendProblemReport)

beforeEach(() => {
  send.mockReset()
  vi.mocked(toast.success).mockReset()
  vi.mocked(toast.error).mockReset()
  clearFailedCalls()
  openProblemReport()
})
afterEach(closeProblemReport)

describe("ProblemReportDialog", () => {
  it("cannot send before a category is chosen", async () => {
    render(<ProblemReportDialog />)
    expect(await screen.findByRole("button", { name: "Send" })).toBeDisabled()
  })

  it("sends category, note, route data and the last errors, then closes", async () => {
    recordFailedCall({ path: "/foods/1?x=2", status: 500, messageKey: "e" })
    send.mockResolvedValue({ id: 1 })
    const user = userEvent.setup()
    render(<ProblemReportDialog />)
    await user.click(
      await screen.findByRole("radio", { name: "The plan doesn't look right" })
    )
    await user.type(screen.getByRole("textbox"), "  Tuesday is empty ")
    await user.click(screen.getByRole("button", { name: "Send" }))

    await waitFor(() => expect(send).toHaveBeenCalledTimes(1))
    expect(send.mock.calls[0][0]).toMatchObject({
      category: "wrong_plan",
      note: "Tuesday is empty",
      path: window.location.pathname + window.location.search,
      errors: [{ path: "/foods/1", status: 500 }],
    })
    expect(send.mock.calls[0][0].viewport).toMatch(/^\d+x\d+$/)
    await waitFor(() => expect(toast.success).toHaveBeenCalled())
    await waitFor(() =>
      expect(screen.queryByTestId("problem-dialog")).not.toBeInTheDocument()
    )
  })

  it("keeps what was typed when the send fails", async () => {
    send.mockRejectedValue(new Error("down"))
    const user = userEvent.setup()
    render(<ProblemReportDialog />)
    await user.click(
      await screen.findByRole("radio", { name: "Something doesn't work" })
    )
    await user.type(screen.getByRole("textbox"), "it broke")
    await user.click(screen.getByRole("button", { name: "Send" }))

    await waitFor(() => expect(toast.error).toHaveBeenCalled())
    expect(screen.getByTestId("problem-dialog")).toBeInTheDocument()
    expect(screen.getByRole("textbox")).toHaveValue("it broke")
    expect(
      screen.getByRole("radio", { name: "Something doesn't work" })
    ).toBeChecked()
  })

  it("limits the note to 2000 characters", async () => {
    render(<ProblemReportDialog />)
    expect(await screen.findByRole("textbox")).toHaveAttribute(
      "maxlength",
      "2000"
    )
  })
})
