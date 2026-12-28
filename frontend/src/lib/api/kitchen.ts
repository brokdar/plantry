import { apiFetch } from "./client"

export type Skill = "beginner" | "home_cook" | "confident"
export const SKILLS: readonly Skill[] = ["beginner", "home_cook", "confident"]

export type Heat = "none" | "mild" | "medium" | "hot"
export const HEATS: readonly Heat[] = ["none", "mild", "medium", "hot"]

/** The checklist, in display order (KIT-3). */
export const EQUIPMENT_TOOLS = [
  "oven",
  "stovetop",
  "microwave",
  "air_fryer",
  "pressure_cooker",
  "slow_cooker",
  "blender",
  "food_processor",
  "stand_mixer",
  "wok",
  "grill",
] as const
export type EquipmentTool = (typeof EQUIPMENT_TOOLS)[number]

/** What the kitchen minutes count of a recipe's time: its preparation
 *  time (the default) or preparation and cooking time together. */
export type MinutesCount = "preparation" | "total"
export const MINUTES_COUNTS: readonly MinutesCount[] = ["preparation", "total"]

export interface KitchenFood {
  id: number
  name: string
}

/** The settings half of `/api/kitchen`; the PUT body is a full replace. */
export interface KitchenSettings {
  minutes_weekday: number
  minutes_weekend: number
  /** The minutes of each day, Monday first, in place of the two above;
   *  [] while the household gave none. A PUT without them keeps the
   *  stored ones, [] clears them. */
  minutes_by_day?: number[]
  minutes_count: MinutesCount
  /** The days of the week the household cooks on, 0 = Monday … 6 =
   *  Sunday, at least one (every day by default). A PUT without them
   *  keeps the stored days. */
  cook_days?: number[]
  /** null while unknown; an unknown skill counts as home cook. */
  skill: Skill | null
  /** The tools present; one not listed counts as absent. */
  equipment: EquipmentTool[]
  /** null while unknown. */
  heat: Heat | null
}

export interface Kitchen extends KitchenSettings {
  minutes_by_day: number[]
  cook_days: number[]
  /** Foods always at home, by name. */
  basics: KitchenFood[]
}

export function getKitchen(): Promise<Kitchen> {
  return apiFetch("/kitchen")
}

export function updateKitchen(input: KitchenSettings): Promise<Kitchen> {
  return apiFetch("/kitchen", { method: "PUT", body: JSON.stringify(input) })
}

export function addBasic(foodId: number): Promise<void> {
  return apiFetch(`/kitchen/basics/${foodId}`, { method: "PUT" })
}

export function removeBasic(foodId: number): Promise<void> {
  return apiFetch(`/kitchen/basics/${foodId}`, { method: "DELETE" })
}
