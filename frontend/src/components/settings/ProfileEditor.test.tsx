import { render, screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { describe, expect, it, vi } from "vitest"

import "@/lib/i18n"
import { AllergiesInput, DietTypePicker } from "./ProfileEditor"

describe("DietTypePicker", () => {
  it("offers the four diet types", async () => {
    const onChange = vi.fn()
    render(<DietTypePicker value="omnivore" onChange={onChange} />)
    for (const name of ["Vegan", "Vegetarian", "Pescetarian", "Omnivore"]) {
      expect(screen.getByRole("radio", { name })).toBeInTheDocument()
    }
    await userEvent.click(screen.getByRole("radio", { name: "Pescetarian" }))
    expect(onChange).toHaveBeenCalledWith("pescetarian")
  })
})

describe("AllergiesInput", () => {
  it("adds and removes chips", async () => {
    const onChange = vi.fn()
    const user = userEvent.setup()
    const { rerender } = render(
      <AllergiesInput value={[]} onChange={onChange} />
    )
    await user.type(
      screen.getByLabelText("Allergies and restrictions"),
      "gluten{Enter}"
    )
    expect(onChange).toHaveBeenLastCalledWith(["gluten"])

    rerender(<AllergiesInput value={["gluten"]} onChange={onChange} />)
    await user.click(screen.getByRole("button", { name: "Remove gluten" }))
    expect(onChange).toHaveBeenLastCalledWith([])
  })
})
