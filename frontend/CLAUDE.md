# Frontend

React SPA with TanStack Router (file routes) and TanStack Query, Tailwind with design tokens, shadcn/ui, react-i18next (en and de). Run commands from `frontend/`. The checks and when to run them are in the root `CLAUDE.md`. The full reference (routes, data layer, per-screen behavior, design tokens, testing) is [`docs/dev/frontend.md`](../docs/dev/frontend.md); read the section of the area you change.

```bash
bun run dev                    # dev server on 5173, proxies /api to :8080
bunx vitest related --run <files>
E2E_LANE=N bun run e2e -- <spec>   # named specs only; spawns its own backend and frontend
```

## Rules

- **Server data lives in TanStack Query only**, never in a client store. Calls go through `apiFetch` (`src/lib/api/client.ts`); hooks and key factories are in `src/lib/queries/`.
- **A mutation hook owns its invalidation and its error toast;** call sites do neither. A plan mutation returns `invalidatePlanViews(qc)` from `onSuccess`.
- **Undo uses the shared hooks** (`useUndoableRemoval`, `useRevertUndo`, `useUndoToast`), never one built per screen. Where Undo does not exist (a mid-week re-plan) the reference says so.
- **Read the plan through the read models** `usePlan` and `useToday`; do not rebuild them from raw plates.
- **No hardcoded user-visible string**, units included: add the key to both en and de (`src/lib/i18n/`); `keys.test.ts` checks parity.
- **Never edit `src/routeTree.gen.ts`** (generated). `src/components/ui/` is generated shadcn: wrap it, do not edit it.
- **Forms:** `react-hook-form` and `zod`, schemas in `src/lib/schemas/`.
- **Design:** use the token names (`bg-ground`, `bg-panel`, `text-ink`, `border-line`, `bg-accent` with `text-on-accent`, the `text-*` type scale, `rounded-cell`), never raw colours. Calm UI: colour only with meaning. Tokens and the full list: `DESIGN.md` and "Design system" in the reference. For design work load the `impeccable` skill.
- **Units vocabulary** must be seeded (`initUnitsVocabulary` in `__root.tsx`) before conversion helpers run.
- **React lint rules:** no ref access during render, no setState in effects (reset in event handlers), prefer `useDeferredValue` to a debounce effect, isolate `Date.now()` in a `useState` initializer.
- `bun run check` runs eslint, typecheck, knip (unused files, exports, dependencies fail) `check-legacy.sh` and the unit suite; never run it or the whole unit suite by hand.

## Tests

- Vitest: mock at `@/lib/api/*`, render with `renderWithRouter` from `@/test/render`, use fixtures from `@/test/fixtures`, query with `findBy*`. `maxWorkers: 4` stays.
- Playwright: seed through `API` from `e2e/helpers.ts`, never a literal `localhost:8080`; unique names (`crypto.randomUUID().slice(0,8)`); after a submit `waitForResponse` on the API call, never `waitForURL` or `waitForTimeout`; `toHaveCount(0)` for absent elements.
- A spec that runs a real generation or changes global settings or AI state belongs to its own project (`global-settings`, `ai-serial` in `playwright.config.ts`). Never open the assistant with `?assistant=1`.
- A worktree needs its own `bun install`; use `E2E_LANE` 1-9 there. Details under "Testing" in the reference.

## Where to read

| You change                                                                                                                   | Section of `docs/dev/frontend.md` |
| ---------------------------------------------------------------------------------------------------------------------------- | --------------------------------- |
| A route, navigation                                                                                                          | Routing                           |
| Queries, plan views, Undo, generation, plan wizard, recipe attributes, discovery, import check, live signal, assistant store | Data layer                        |
| Colours, type, shape, shadcn names                                                                                           | Design system                     |
| Strings                                                                                                                      | i18n                              |
| `src/lib/domain`, dates, targets                                                                                             | Utility modules                   |
| Specs and unit tests                                                                                                         | Testing                           |
| Lint and unit-test pitfalls, units vocabulary                                                                                | Gotchas                           |
