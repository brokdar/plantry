import { render, screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { describe, expect, it, vi } from "vitest"

import { Dialog, DialogContent, DialogTitle } from "./dialog"

function Harness({ onOpenChange }: { onOpenChange: (open: boolean) => void }) {
  return (
    <>
      <Dialog open onOpenChange={onOpenChange}>
        <DialogContent>
          <DialogTitle>Meal</DialogTitle>
        </DialogContent>
      </Dialog>
      <section data-sonner-toaster="">
        <button>Undo</button>
      </section>
      <button>elsewhere</button>
    </>
  )
}

describe("a toast over an open dialog", () => {
  it("takes a click without closing the dialog", async () => {
    const onOpenChange = vi.fn()
    render(<Harness onOpenChange={onOpenChange} />)
    // The body is pointer-events: none under a modal; the toast opts back in.
    await userEvent.click(screen.getByText("Undo"), {
      pointerEventsCheck: 0,
    })
    expect(onOpenChange).not.toHaveBeenCalled()
    // Anywhere else outside still closes it.
    await userEvent.click(screen.getByText("elsewhere"), {
      pointerEventsCheck: 0,
    })
    expect(onOpenChange).toHaveBeenCalledWith(false)
  })
})
