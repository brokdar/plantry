---
name: Plantry
description: Self-hosted weekly meal planner; a green-neutral board where every batch reads as one coloured line across the week.
colors:
  ground: "#f5f6f4"
  panel: "#ffffff"
  panel-sunken: "#eef0ec"
  panel-raised: "#ffffff"
  ink: "#18201b"
  ink-muted: "#5d6861"
  line: "#e1e4de"
  accent: "#157a3c"
  on-accent: "#ffffff"
  batch-1: "#c2410c"
  batch-1-tint: "#fff1e8"
  batch-2: "#1d4ed8"
  batch-2-tint: "#e9effe"
  batch-3: "#6d28d9"
  batch-3-tint: "#f2ecfe"
  batch-4: "#0f766e"
  batch-4-tint: "#e3f4f1"
  batch-5: "#be185d"
  batch-5-tint: "#fce8f1"
  batch-6: "#9d6006"
  batch-6-tint: "#fbf1dc"
  success: "#2e6b3f"
  warning: "#a15c00"
  danger: "#b42318"
  ground-dark: "#111513"
  panel-dark: "#191e1b"
  panel-sunken-dark: "#0d100e"
  panel-raised-dark: "#212723"
  ink-dark: "#e6ebe7"
  ink-muted-dark: "#a0aaa3"
  line-dark: "#2a312d"
  accent-dark: "#4cc276"
  on-accent-dark: "#0d100e"
  batch-1-dark: "#f08a4b"
  batch-1-tint-dark: "#3a2418"
  batch-2-dark: "#7ea3f5"
  batch-2-tint-dark: "#1c2640"
  batch-3-dark: "#a98bf5"
  batch-3-tint-dark: "#2a2140"
  batch-4-dark: "#3cc7b3"
  batch-4-tint-dark: "#143330"
  batch-5-dark: "#ef7fb0"
  batch-5-tint-dark: "#3a1d2b"
  batch-6-dark: "#e0b341"
  batch-6-tint-dark: "#362c12"
  success-dark: "#6fcf8f"
  warning-dark: "#e3a54f"
  danger-dark: "#f08b7b"
typography:
  h1:
    fontFamily: "Figtree Variable, system-ui, sans-serif"
    fontSize: "1.75rem"
    fontWeight: 700
    letterSpacing: "-0.02em"
  h2:
    fontFamily: "Figtree Variable, system-ui, sans-serif"
    fontSize: "1.4375rem"
    fontWeight: 700
    letterSpacing: "-0.01em"
  h3:
    fontFamily: "Figtree Variable, system-ui, sans-serif"
    fontSize: "1.1875rem"
    fontWeight: 700
    letterSpacing: "-0.01em"
  body:
    fontFamily: "Figtree Variable, system-ui, sans-serif"
    fontSize: "0.9375rem"
    fontWeight: 400
  small:
    fontFamily: "Figtree Variable, system-ui, sans-serif"
    fontSize: "0.8125rem"
    fontWeight: 400
  caption:
    fontFamily: "Figtree Variable, system-ui, sans-serif"
    fontSize: "0.75rem"
    fontWeight: 400
  numeric:
    fontFamily: "Figtree Variable, system-ui, sans-serif"
    fontFeature: "tnum"
rounded:
  button: "8px"
  cell: "10px"
  panel: "11.2px"
  sheet: "16px"
  pill: "9999px"
spacing:
  "1": "4px"
  "2": "8px"
  "3": "12px"
  "4": "16px"
  "6": "24px"
  "8": "32px"
  "12": "48px"
components:
  button-primary:
    backgroundColor: "{colors.accent}"
    textColor: "{colors.on-accent}"
    rounded: "{rounded.button}"
    height: "32px"
    padding: "0 10px"
  plate-tile:
    backgroundColor: "{colors.panel}"
    textColor: "{colors.ink}"
    rounded: "12px"
    height: "236px"
  batch-badge:
    backgroundColor: "{colors.batch-1}"
    textColor: "{colors.on-accent}"
    rounded: "{rounded.pill}"
    height: "24px"
    padding: "0 8px"
  review-panel:
    backgroundColor: "{colors.panel}"
    textColor: "{colors.ink}"
    rounded: "{rounded.panel}"
    padding: "10px 16px"
  nav-item:
    textColor: "{colors.ink-muted}"
    rounded: "{rounded.button}"
  nav-item-active:
    textColor: "{colors.accent}"
    rounded: "{rounded.button}"
---

# Design System: Plantry

<!-- impeccable:design-map -->
Name: Plantry
Colors: primary: accent #157a3c; neutral: ground #f5f6f4; state: success #2e6b3f; batch: batch-1 #c2410c; neutral: panel #ffffff; neutral: panel-sunken #eef0ec; neutral: panel-raised #ffffff (+17 more in the sidecar)
Fonts: Figtree Variable (h1, h2, h3, body, small, caption, numeric)
Type sizes: h1 1.75rem, h2 1.4375rem, h3 1.1875rem, body 0.9375rem, small 0.8125rem, caption 0.75rem
Spacing: 1 4px, 2 8px, 3 12px, 4 16px, 6 24px, 8 32px, 12 48px
Radius: button 8px, cell 10px, panel 11.2px, sheet 16px, pill 9999px
North Star: "The Timetable Board"
Rules:
- The Batches-Only Rule. A batch colour means "this food comes from batch N".
- The One Green Rule. The accent is for actions, selection and focus.
- The Badge Rule. One badge style: solid batch colour, white text; "1/N Cook" with a pot on the cook day, "n/N" on a leftover; a single meal has none.
- The Meaningful State Rule. State colours appear only where they carry meaning, and always with an icon or a word.
- The One Face Rule. Hierarchy comes from weight and size, never from a second typeface or a letter-spaced label.
- The Sentence-Case Rule. Labels use sentence case.
- The Whisper Rule. Cards carry at most the 1 px whisper; only overlays carry the soft sheet shadow.
- The Linked Highlight Rule. Pointing at or focusing a tile outlines every tile of its batch in its colour (2 px ring offset 2 px) and steps the other tiles back to 45 %.
- The Fixed Tile Rule. Every board tile is 236 px with a 108 px photo in every state; text clamps (name 2 lines, sides 1), the bottom row keeps kcal, macros and markers in fixed zones.
- The Quiet Numbers Rule. Numbers are grey; amber (with an arrow or icon) only when a value is more than 10 % off or a leftover must be eaten today.
- The Overlay Rule. Menus pop from their ⋯ anchor; the picker, the move grid and the meal detail are one centred overlay up to 960 px (a full-height sheet on phones), one at a time.
- The One Tooltip Rule. `data-tip` "Title|line": 250 ms for a mouse, at once on focus, never on touch, first line bold.
Elevation:
- Card whisper: --shadow-card
- Soft sheet shadow: --shadow-soft
Don't:
- Don't reintroduce a serif, a second typeface, all-caps or letter-spaced labels.
- Don't use batch colours for state, category or decoration, or tell batches apart by colour alone.
- Don't add gradients, glass or blur, shimmer, zooms, coloured halos or hard offset shadows; the only hover lift is the board tile's soft shadow under a fine pointer (a shadow, never a move: a moving tile moves its own hover area).
- Don't let a tile change size with its state or text.
- Don't add a third shadow style or give cards more than the whisper; cards take `shadow-card`, overlays `shadow-sheet`.
- Don't use emoji in the UI or centred spinners.
- Don't use the shadcn names in app code, or add a per-macro or chart palette.
Components: Buttons, Navigation (`SideNav`, an icon rail with tooltips below 1600 px), Plan tile (`PlateCell`), Batch badge, Day header (`DayHeader`), Week summary (`WeekSummary`), Tooltips (`TipLayer`), Other screens, Focus, Motion, Voice, shadcn names, Nav item, Review panel
Map: frontend/src/index.css
Map: docs/UX_DESIGN_SPEC.md
Map: frontend/src/test/tokens.test.ts
Map: frontend/src/lib/plan/batch-colours.ts
Map: frontend/src/components/ui/button.tsx
Full: .impeccable/design-full.md (read a section when you need its detail)
