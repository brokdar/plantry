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
  plate-card:
    backgroundColor: "{colors.panel}"
    textColor: "{colors.ink}"
    rounded: "{rounded.cell}"
    height: "84px"
    padding: "10px"
  plate-card-cook:
    backgroundColor: "{colors.batch-1-tint}"
    textColor: "{colors.ink}"
    rounded: "{rounded.cell}"
  batch-pill-cook:
    backgroundColor: "{colors.batch-1}"
    textColor: "{colors.on-accent}"
    typography: "{typography.caption}"
    rounded: "{rounded.pill}"
    padding: "1px 8px"
  batch-pill-leftover:
    backgroundColor: "{colors.panel}"
    textColor: "{colors.batch-1}"
    typography: "{typography.caption}"
    rounded: "{rounded.pill}"
    padding: "1px 8px"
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
- The Tint-Means-Cook Rule. A batch tint background marks the cell where the batch is cooked.
- The Meaningful State Rule. State colours appear only where they carry meaning, and always with an icon or a word.
- The One Face Rule. Hierarchy comes from weight and size, never from a second typeface or a letter-spaced label.
- The Sentence-Case Rule. Labels use sentence case.
- The Whisper Rule. Cards carry at most the 1 px whisper; only overlays carry the soft sheet shadow.
- The Linked Highlight Rule. Pointing at or focusing any card, pill or lane outlines every cell of that batch in its colour (a 2 px ring offset 2 px over ground, fading in over 200 ms), keeps its lane at full strength, and dims the other lanes to 30 % and the other cells to 50 %.
Elevation:
- Card whisper: --shadow-card
- Soft sheet shadow: --shadow-soft
Don't:
- Don't reintroduce a serif, a second typeface, all-caps or letter-spaced labels.
- Don't use batch colours for state, category or decoration, or tell batches apart by colour alone.
- Don't add gradients, glass or blur, shimmer, hover lifts or zooms, coloured halos or hard offset shadows.
- Don't make tall vertical photo cards on the board; keep cards compact (about 84 px).
- Don't add a third shadow style or give cards more than the whisper; cards take `shadow-card`, overlays `shadow-sheet`.
- Don't use emoji in the UI or centred spinners.
- Don't use the shadcn names in app code, or add a per-macro or chart palette.
Components (18): Buttons, Navigation (`SideNav`), Plan card (`PlateCell`), Batch pills (`BatchBadge`), Cook strip (`CookStrip`), Day meter (`DayMeter`), Other screens, Focus, Motion, Voice, shadcn names, Primary Button, Plan card (cook), Batch pills, Batch lane, Day meter, Nav item, Review panel
Map: frontend/src/index.css
Map: docs/UX_DESIGN_SPEC.md
Map: frontend/src/test/tokens.test.ts
Map: frontend/src/lib/plan/batch-colours.ts
Map: frontend/src/components/ui/button.tsx
Full: .impeccable/design-full.md (read a section when you need its detail)
