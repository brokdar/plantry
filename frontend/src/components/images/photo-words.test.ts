import { expect, it } from "vitest"

import { photoWords } from "./photo-words"

it.each([
  ["NOA Hummus Natur", "Noa", "Hummus Natur"],
  [
    "Barilla Tomatensoße Basilico 400 g",
    "Barilla, Barilla SpA",
    "Tomatensoße Basilico",
  ],
  ["Kichererbsen - Müller's", "Müller's", "Kichererbsen"],
  ["Milka", "Milka", "Milka"],
  ["Jagdwurst", "Ja", "Jagdwurst"],
  ["Tomaten 1,5kg, gehackt", "", "Tomaten, gehackt"],
  ["Tofu (Natur)", "C++ (", "Tofu (Natur)"],
])("%s by %s is searched as %s", (name, brand, words) => {
  expect(photoWords(name, brand)).toBe(words)
})
