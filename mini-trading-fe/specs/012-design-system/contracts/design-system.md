# Contract: Design System

## Tokens

`src/theme/tokens.ts` exports `color`, `space`, `radius` and `type`.

## Controls

| Control | Role |
|---|---|
| `AppText` | Text in one named type style |
| `Screen` | Dark page with left and right safe-area insets and 20 point side padding. No top inset |
| `SegmentedTabs` | Most active / Watchlist |
| `ListCard` | Bordered list |
| `InstrumentRow` | One symbol |
| `ChangeBadge` | Signed percent. 8 px horizontal padding, start-aligned with the price |

## Trade page

Shows Most active by default. Watchlist shows saved symbols. Rows use live prices. The Trade title starts 96 px from the top. Each row subscribes to its own symbol while mounted. The list is virtualized (`windowSize` 1, `initialNumToRender` 1), so only rows near the screen are mounted and subscribed. While another page covers Trade, it asks for none.
