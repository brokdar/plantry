import { createContext, use } from "react"

import type { BoardCell } from "@/lib/plan/board"

/** What a tile's ⋯ menu (D13) asks the page to do with its cell. */
export type TileCommand =
  | "detail"
  | "replace"
  | "side"
  | "ask"
  | "move"
  | "copy"
  | "pin"
  | "routine"
  | "none"
  | "out"
  | "remove"
  | "choose"
  | "leftover"
  | "use_routine"
  | "plan_again"

export interface PlanCommands {
  run: (cell: BoardCell, command: TileCommand) => void
  /** An AI provider is set: "Assistent fragen" shows. */
  canAsk: boolean
}

const PlanCommandsContext = createContext<PlanCommands | null>(null)

export const PlanCommandsProvider = PlanCommandsContext.Provider

/** The page's tile commands; null outside the plan page (no menu then). */
export function usePlanCommands(): PlanCommands | null {
  return use(PlanCommandsContext)
}
