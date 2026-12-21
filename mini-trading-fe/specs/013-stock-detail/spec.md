# Feature Specification: Stock Detail Screen

**Feature Branch**: `012-design-system` (carried over; branch it before committing)
**Status**: In review
**Design**: Figma `6daVgRqDsyxW7TVfe06od4`, node `1:2` ("chart")

## Scope

Build the stock detail page from the design, with two deliberate cuts:

> **Superseded by [014-stock-chart](../014-stock-chart/spec.md):** the chart is no longer empty, and the tabs are now `1D 1W 1M 3M 1Y 5Y` (default `1D`) and select real history. This concerns the first decision below, US3 and FR-004's "empty". Everything else still applies.

- **The chart is left empty.** The frame keeps its place and size; nothing is drawn in it.
- **No Sell / Buy buttons.**

## User Stories

### US1 — See one symbol (P1)

From the Trade page I tap a row and see that symbol's live price, its move since the previous close, and a stats card.

**Scenarios**

1. Given the Trade list, when I tap a row, then the detail page for that symbol opens.
2. Given the page is open and a quote arrives, then the large price and the pill (`+$3.95 (1.62%)`, green; `−$3.95 (1.62%)`, red) show it, followed by "Today".
3. Given no quote has arrived yet, then the price and the pill show a dash / are hidden. Nothing is invented.
4. Given the page is open, then the symbol's price is subscribed while the page is mounted and released when I leave.
5. Given I tap back, then I return to the previous page (or Trade when there is none).
6. Given an unusable symbol in the URL, then a "Symbol not found" message and a back button show.

### US2 — Watchlist from the header (P2)

The header's right button shows whether the symbol is on my watchlist, and toggles it.

**Scenarios**

1. Given the symbol is on the watchlist, the button shows the filled green star; otherwise an outline star.
2. Tapping it adds or removes the symbol using the existing watchlist mutations.

### US3 — Period tabs (P3)

The tabs `5m 15m 1H 4H 1D 1W` select a period (default `15m`). The selection has no effect yet, because the chart is empty.

## Requirements

- **FR-001** The page MUST match the frame: 20 px side padding, 96 px top padding (same as the Trade title), 18 px gap, Mulish type, and the tokens already in `src/theme/tokens.ts` plus the new ones in `data-model.md`. Named spacing MUST come from those tokens.
- **FR-002** Every number shown MUST come from the backend through the data-layer hooks. Where the backend contract has no value, the page MUST show `–`. It MUST NOT invent one.
- **FR-003** Stats card: Open, Day high, Day low, Prev. close, Volume, Market cap in a 3 × 2 grid.
- **FR-004** The chart frame MUST be an empty container with the design's size and border (`space.chartHeight`, `color.chartSurface`, 16 radius).
- **FR-005** The screen reads data through hooks only (`useInstrument`, `useLiveQuote`, `usePriceChange`, `useIsWatchlisted`, `useAddToWatchlist`, `useRemoveFromWatchlist`, `useQuoteSubscriptions`). It has no network or store code.
- **FR-006** Navigation lives in `src/app/`. The detail component receives `onBack` so it stays testable without a router. Trade rows receive `onOpen`.

## Known gaps against the design (backend authority)

| Design shows | Backend today | Page does |
|---|---|---|
| "Tesla Inc · NASDAQ" | No name or exchange in the instruments contract | Subtitle omitted |
| Open, Day high, Day low | Not in any contract | `–` |
| Market cap | Not in any contract | `–` |
| Prev. close | `previousClose` on the live quote | Shown |
| Volume | `mostActive.volume`, only for ranked symbols | Shown when ranked, else `–` |

## Success Criteria

- All gates pass (`typecheck`, `lint`, `test`).
- The page renders for a ranked symbol, an unranked symbol and an invalid symbol, with and without a quote.
