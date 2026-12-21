# Data Model: Design System

## Color

| Token | Value |
|---|---|
| `canvas` | `#050806` |
| `screen` | `#0A110E` |
| `card` | `#121B17` |
| `border` | `#1F2C26` |
| `text` | `#EEF3F0` |
| `muted` | `#8FA197` |
| `tabSelected` | `#BFE8CF` |
| `tabSelectedText` | `#0A2418` |
| `positive` | `#5FD394` |
| `positiveFill` | `#5FD39424` |
| `negative` | `#FF8A82` |
| `negativeFill` | `#FF8A8224` |

## Type

Family: Mulish. Sizes: 20 title, 16 tab and symbol, 15 price, 13 name and caption, 12 volume and change.

## Space

| Token | Value | Used for |
|---|---|---|
| `xxs` | 2 | Tight gaps |
| `xs` | 4 | Small gaps |
| `sm` | 8 | Badge and tab gaps |
| `md` | 12 | Row gaps |
| `lg` | 16 | Card padding |
| `xl` | 20 | Page side padding |
| `xxl` | 24 | Section gaps |
| `screenBottom` | 48 | Bottom padding |
| `header` | 56 | Design header offset |
| `tradeTop` | 96 | Trade title top offset (`header` + 40) |

Screen width in the design is 390. Page padding is 20. The Trade page keeps left and right safe-area insets and does not add the top inset.

## Radius

Card 16. Pill 999.

## InstrumentRow

`symbol`, `watchlisted`, optional `volume`, optional `price`, optional `changePercent`.
