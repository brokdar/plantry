import { fireEvent, render, screen, within } from "@testing-library/react"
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
      <AllergiesInput
        value={[]}
        onChange={onChange}
        allergens={undefined}
        unknownHint=""
      />
    )
    await user.type(
      screen.getByLabelText("Allergies and restrictions"),
      "gluten{Enter}"
    )
    expect(onChange).toHaveBeenLastCalledWith(["gluten"])

    rerender(
      <AllergiesInput
        value={["gluten"]}
        onChange={onChange}
        allergens={{ gluten: ["gluten"] }}
        unknownHint=""
      />
    )
    await user.click(screen.getByRole("button", { name: "Remove gluten" }))
    expect(onChange).toHaveBeenLastCalledWith([])
  })

  it("counts a long entry and takes no more than 30", () => {
    show(Array.from({ length: 29 }, (_, i) => `chip ${i}`))
    const input = screen.getByLabelText("Allergies and restrictions")
    fireEvent.change(input, { target: { value: "ä".repeat(89) } })
    expect(screen.queryByTestId("char-count")).toBeNull()
    fireEvent.change(input, { target: { value: "ä".repeat(95) } })
    expect(screen.getByTestId("char-count")).toHaveTextContent(
      "95 of 100 characters"
    )
    expect(input).toHaveAttribute("maxlength", "100")
    expect(screen.queryByTestId("chips-full")).toBeNull()
  })

  it("asks to remove an entry once the list is full", () => {
    show(Array.from({ length: 30 }, (_, i) => `chip ${i}`))
    expect(screen.getByLabelText("Allergies and restrictions")).toBeDisabled()
    expect(screen.getByRole("button", { name: "Add" })).toBeDisabled()
    expect(screen.getByRole("button", { name: "Remove chip 3" })).toBeEnabled()
    expect(screen.getByTestId("chips-full")).toHaveTextContent(
      "The list takes 30 entries. Remove one to add another."
    )
  })

  it("says how many entries of an old, longer list must go", () => {
    show(Array.from({ length: 33 }, (_, i) => `chip ${i}`))
    expect(screen.getByTestId("chips-full")).toHaveTextContent(
      "The list takes 30 entries. Remove 4 to add another."
    )
  })

  function show(value: string[], allergens?: Record<string, string[]>) {
    render(
      <AllergiesInput
        value={value}
        onChange={vi.fn()}
        allergens={allergens}
        unknownHint="Use Never."
      />
    )
    return screen.getAllByRole("listitem").map((li) => li.textContent)
  }

  it("says which allergens each chip is checked as, lactose apart from milk", () => {
    expect(
      show(["Walnüsse", "Weizen und Ei", "Milk", "Lactose"], {
        Walnüsse: ["nuts"],
        "Weizen und Ei": ["egg", "gluten"],
        Milk: ["dairy"],
        Lactose: ["lactose"],
      })
    ).toEqual([
      "Walnüssechecked as tree nuts",
      "Weizen und Eichecked as egg and gluten",
      "Milkchecked as all dairy",
      "Lactosechecked as lactose (lactose-free dairy not included)",
    ])
    expect(screen.getByRole("status")).toBeEmptyDOMElement()
  })

  it("points out the chips plans are not checked for", () => {
    expect(
      show(["peanuts", "no pork", "Lachs"], {
        peanuts: ["peanut"],
        "no pork": [],
        Lachs: [],
      })
    ).toEqual(["peanutschecked as peanuts", "no pork", "Lachs"])
    const notice = within(screen.getByRole("status"))
    expect(
      notice.getByText(
        "“no pork” and “Lachs” name no allergen Plantry knows, so plans are not checked for them. Only the assistant reads them. Use Never."
      )
    ).toBeInTheDocument()
  })

  it("claims nothing for a chip whose answer is not known", () => {
    expect(show(["peanuts", "Lachs"], { peanuts: ["peanut"] })).toEqual([
      "peanutschecked as peanuts",
      "Lachs",
    ])
    expect(screen.getByRole("status")).toBeEmptyDOMElement()
  })

  it("claims nothing while no answer is known", () => {
    expect(show(["peanuts", "Lachs"])).toEqual(["peanuts", "Lachs"])
    expect(screen.getByRole("status")).toBeEmptyDOMElement()
  })
})
