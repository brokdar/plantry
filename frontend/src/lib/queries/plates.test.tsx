import { beforeEach, describe, expect, it, vi } from "vitest"
import { invalidatedBy } from "@/test/render"
import {
  mockPlate as makePlate,
  mockRemovedBatch,
  edited,
  noIssues,
} from "@/test/fixtures"

vi.mock("@/lib/api/plates", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/lib/api/plates")>()),
  addPlateComponent: vi.fn(),
  createPlate: vi.fn(),
  deletePlate: vi.fn(),
  deletePlateComponent: vi.fn(),
  updatePlate: vi.fn(),
  updatePlateComponent: vi.fn(),
}))

import {
  addPlateComponent,
  createPlate,
  deletePlate,
  deletePlateComponent,
  updatePlate,
  updatePlateComponent,
} from "@/lib/api/plates"

const toastMock = vi.hoisted(() =>
  Object.assign(vi.fn(), { success: vi.fn(), error: vi.fn(), warning: vi.fn() })
)
vi.mock("@/lib/toast", () => ({ toast: toastMock, toastError: vi.fn() }))

import { editHighlight } from "@/lib/stores/edit-notice"

import { planKeys, shoppingKeys, todayKeys } from "./keys"
import {
  useAddComponent,
  useCreatePlate,
  useDeletePlate,
  useRemoveComponent,
  useUpdateComponent,
  useUpdatePlate,
} from "./plates"

const PLAN_VIEWS = [planKeys.all, todayKeys.all, shoppingKeys.all]

// F1-AC2: the new plate mutations invalidate exactly the plan views.
describe("plate mutations (§3.1) invalidate the plan views", () => {
  beforeEach(() => {
    vi.clearAllMocks()
    editHighlight.clear()
  })

  it("useCreatePlate", async () => {
    vi.mocked(createPlate).mockResolvedValueOnce(noIssues(makePlate()))
    const input = {
      date: "2026-11-01",
      slot_id: 3,
      eaters: 2,
      components: [{ food_id: 42 }],
    }
    expect(await invalidatedBy(() => useCreatePlate(), input)).toEqual(
      PLAN_VIEWS
    )
    expect(createPlate).toHaveBeenCalledWith(input)
  })

  it("useUpdatePlate", async () => {
    vi.mocked(updatePlate).mockResolvedValueOnce(edited(makePlate()))
    expect(
      await invalidatedBy(() => useUpdatePlate(), {
        id: 1,
        input: { eaters: 3 },
      })
    ).toEqual(PLAN_VIEWS)
    expect(updatePlate).toHaveBeenCalledWith(1, { eaters: 3 })
  })

  it("useDeletePlate also offers Undo", async () => {
    vi.mocked(deletePlate).mockResolvedValueOnce(edited(mockRemovedBatch))
    expect(await invalidatedBy(() => useDeletePlate(), 1)).toEqual(PLAN_VIEWS)
    expect(deletePlate).toHaveBeenCalledWith(1)
    expect(toastMock).toHaveBeenCalledWith(
      "Plate removed",
      expect.objectContaining({ duration: 6000 })
    )
  })

  it("useDeletePlate says what else changed", async () => {
    const moved = {
      session_id: 7,
      date: "2026-11-03",
      slot_id: 3,
      what: "cook_moved" as const,
    }
    vi.mocked(deletePlate).mockResolvedValueOnce({
      ...edited(mockRemovedBatch),
      also_changed: [moved],
    })
    const describe = vi.fn(() => "Chili is now cooked on Tuesday")
    await invalidatedBy(() => useDeletePlate(describe), 1)
    expect(describe).toHaveBeenCalledWith([moved])
    expect(toastMock).toHaveBeenCalledWith(
      "Plate removed",
      expect.objectContaining({
        description: "Chili is now cooked on Tuesday",
      })
    )
  })

  it("useCreatePlate: a broken rule shows the notice; its Undo takes the plate out", async () => {
    const plate = makePlate()
    vi.mocked(createPlate).mockResolvedValueOnce({
      ...plate,
      issues: {
        new: [
          {
            rule: "H2",
            code: "too_many_cook_occasions",
            severity: "violation",
            date: "2026-11-02",
            params: { count: 2, max: 1 },
          },
        ],
        worsened: [],
        checked: true,
      },
    })
    vi.mocked(deletePlate).mockResolvedValueOnce(edited(mockRemovedBatch))
    await invalidatedBy(() => useCreatePlate(), {
      date: "2026-11-02",
      slot_id: 3,
      components: [{ food_id: 42 }],
    })
    const [title, opts] = toastMock.mock.calls.at(-1)! as [
      string,
      { duration: number; action: { onClick: () => void } },
    ]
    expect(title).toBe(
      "Monday: 2 cooking occasions on this day; your limit is 1."
    )
    expect(opts.duration).toBe(Infinity)
    opts.action.onClick()
    expect(deletePlate).toHaveBeenCalledWith(plate.id)
  })

  it("a caller with its own Undo gets no notice from the hook, so that Undo raises none", async () => {
    const broke = {
      new: [
        {
          rule: "H2" as const,
          code: "too_many_cook_occasions",
          severity: "violation" as const,
          date: "2026-11-02",
          params: { count: 2, max: 1 },
        },
      ],
      worsened: [],
      checked: true,
    }
    vi.mocked(updatePlate).mockResolvedValueOnce(
      edited(makePlate(), undefined, broke)
    )
    await invalidatedBy(() => useUpdatePlate({ ownUndo: true }), {
      id: 1,
      input: { eaters: 2 },
    })
    vi.mocked(createPlate).mockResolvedValueOnce({
      ...makePlate(),
      issues: broke,
    })
    await invalidatedBy(() => useCreatePlate({ ownUndo: true }), {
      date: "2026-11-02",
      slot_id: 3,
      components: [{ food_id: 42 }],
    })
    expect(toastMock).not.toHaveBeenCalled()
    expect(editHighlight.get()).toBeNull()
  })

  it("useAddComponent", async () => {
    vi.mocked(addPlateComponent).mockResolvedValueOnce(edited(makePlate()))
    const input = { food_id: 42, portions: 1, cook_session_id: 7 }
    expect(
      await invalidatedBy(() => useAddComponent(), { plateId: 2, input })
    ).toEqual(PLAN_VIEWS)
    expect(addPlateComponent).toHaveBeenCalledWith(2, input)
  })

  it("useUpdateComponent", async () => {
    vi.mocked(updatePlateComponent).mockResolvedValueOnce(edited(makePlate()))
    expect(
      await invalidatedBy(() => useUpdateComponent(), {
        plateId: 2,
        componentId: 10,
        input: { portions: 1.5 },
      })
    ).toEqual(PLAN_VIEWS)
    expect(updatePlateComponent).toHaveBeenCalledWith(2, 10, { portions: 1.5 })
  })

  it("useRemoveComponent", async () => {
    vi.mocked(deletePlateComponent).mockResolvedValueOnce(edited(makePlate()))
    expect(
      await invalidatedBy(() => useRemoveComponent(), {
        plateId: 2,
        componentId: 10,
      })
    ).toEqual(PLAN_VIEWS)
    expect(deletePlateComponent).toHaveBeenCalledWith(2, 10)
  })
})
