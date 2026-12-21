# Tasks: Design System

**Input**: [spec.md](./spec.md), [plan.md](./plan.md), [research.md](./research.md), [data-model.md](./data-model.md), [contracts/](./contracts/)

- [x] T001 Add Mulish and the watchlist star in `assets/images/watchlist-star.svg`
- [x] T002 [P] Test formatters in `src/domain/format/`
- [x] T003 [US1] Add tokens in `src/theme/tokens.ts` citing `data-model.md` `Color`, `Type`, `Space` and `Radius`, including `Space.tradeTop`
- [x] T004 [US1] Test shared controls in `src/components/ui/`
- [x] T005 [US1] Implement `AppText`, `Screen`, `SegmentedTabs`, `ListCard`, `ChangeBadge` and `InstrumentRow`
- [x] T006 [US2] Test the Trade page in `src/components/trade/trade-screen.test.tsx`
- [x] T007 [US2] Implement the Trade page and `src/app/index.tsx`
- [x] T008 Load fonts and hide the stack header in `src/app/_layout.tsx`
- [x] T009 Run all gates

## Dependencies

T001 → T003 → T004 → T005 → T006 → T007 → T008 → T009. T002 can run with T003.

## Evidence (2026-12-20)

| Check | Result |
|---|---|
| All gates | Pass. 48 suites, 535 tests |
| Web Trade page | Title, tabs and heading match the frame. Live rows need the backend; the browser is blocked by CORS, as `docs/data-layer.md` already notes |
