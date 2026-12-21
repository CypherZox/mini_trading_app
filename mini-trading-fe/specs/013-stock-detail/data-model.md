# Data Model: tokens added for the detail frame

Taken from node `1:2`. The Figma file defines no variables or styles, so values come from the frame.

| Token | Value | Used for |
|---|---|---|
| `color.chartSurface` | `#0E1512` | Chart frame fill |
| `color.periodSelected` | `#1F2C26` | Selected period pill |
| `color.starFilled` | `#6FD49A` | Filled header star (inside the SVG) |
| `space.iconButton` | 44 | Round header buttons |
| `space.detailTop` | 96 | Top padding. Matches the Trade title (56 + 40) |
| `space.detailGap` | 18 | Gap between header, price, chart and stats |
| `space.chartHeight` | 292 | Chart frame height (drawn by feature 014) |
| `type.detailSymbol` | Mulish ExtraBold 18, tracking 0.54 | Header symbol |
| `type.detailPrice` | Mulish ExtraBold 36 / 42, tracking −0.36 | Large price |
| `type.detailChange` | Mulish Bold 14 | Change pill text |
| `type.detailCaption` | Mulish Regular 14, muted | "Today" |
| `type.period` / `type.periodSelected` | Mulish Bold 13, muted / text | Period pills |
| `type.statLabel` | Mulish Regular 12, muted | Stat labels |
| `type.statValue` | Mulish SemiBold 14, text | Stat values |

## Display state

`StockDetailView` is derived, not stored: `price` (live quote or none), `change` (`usePriceChange`), `previousClose` (live quote), `volume` (instrument `mostActive`), `isWatchlisted`. Selected period is local state.
