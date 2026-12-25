import { createFileRoute } from "@tanstack/react-router"

import { PhotoRound } from "@/components/ingredients/PhotoRound"

export const Route = createFileRoute("/recipes/ingredients/photos")({
  component: PhotoRound,
})
