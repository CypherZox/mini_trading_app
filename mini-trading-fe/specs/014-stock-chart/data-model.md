# Data Model: Interactive Stock Detail Candlestick Chart

Existing types stay: `Bar`, `BarsPage`, `HistoryPeriod`, `HistoryResolution`, `HistoryWindow`, `LiveQuote`. Backend contracts are referenced, not copied.

## Existing history

| Field | Rule |
|---|---|
| `HistoryPeriod` | `1D` \| `1W` \| `1M` \| `3M` \| `1Y` \| `5Y`. Detail default `1D` |
| `HistoryResolution` | Backend choice for a period: `5Min`, `30Min`, `1Hour`, `1Day`, `1Week`. `1Min` only on explicit windows |
| `Bar.time` | Unix seconds. Never rewritten for display |
| `BarsPage.from` / `to` | Actual window used, `[from, to)` |
| `BarsPage.hasMore` | Older loading stops only when this is `false` |

Period query key remains `['bars', symbol, period]`.

Explicit window query key: `['bars', symbol, resolution, from, to]`.

## Live candle

Decoded from stream `bars.data[]`. Same meaning as a history point, plus kind and revision.

| Field | Rule |
|---|---|
| `symbol` | Normalized |
| `kind` | `minute` or `daily` |
| `time` | Unix seconds. Minute start, or daily New York midnight |
| `open`, `high`, `low`, `close` | Finite numbers |
| `volume` | Number. History crypto volume may be fractional; live stock volume is integral |
| `tradeCount` | Integer |
| `vwap` | Finite number |
| `revised` | `true` replaces or inserts the same `(symbol, kind, time)` |

Identity: `(symbol, kind, time)`. Latest received version wins. Two versions are never summed.

## Provisional minute

Not a complete `Bar`. Created only from accepted live prices for the still-open minute.

| Field | Rule |
|---|---|
| `time` | Minute start from `quote.asOf`, after one milliseconds-to-seconds conversion |
| `open`, `high`, `low`, `close` | First accepted price sets all four. Later prices change close and extend high or low |
| `asOf` | Newest accepted quote time for that minute |

No `volume`, `tradeCount` or `vwap`. A late quote cannot reopen a minute that already has an authoritative candle. A prior-session snapshot cannot seed a new minute.

## Chart point

Serializable renderer input.

| Field | Rule |
|---|---|
| `time` | Unix seconds, unique, ascending |
| `open`, `high`, `low`, `close` | From an authoritative bar, an aggregate, or a provisional overlay on the current bucket |

The renderer never receives fabricated placeholder prices.

## Aggregation

Intraday bucket `[start, start + size)` for `5Min` (300), `30Min` (1800), `1Hour` (3600). Alignment comes from backend bar times.

| Output | Rule |
|---|---|
| `time` | Bucket start |
| `open` | Earliest constituent open |
| `high` | Maximum high |
| `low` | Minimum low |
| `close` | Latest close |
| `volume` | Sum of authoritative volumes |
| `tradeCount` | Sum of authoritative trade counts |
| `vwap` | Volume-weighted; if total volume is 0, latest constituent VWAP |

A bucket with no constituents produces no candle.

Daily chart candle: latest `daily` event whose `time` equals the history `1Day` key.

Weekly chart candle: combine that week's `1Day` bars, after replacing today with the latest daily event. Week starts Monday 00:00 `America/New_York`.

## Coordinator state

Owned by one disposable coordinator instance, not by Query and not by the quote store.

| Field | Rule |
|---|---|
| `generation` | Changes with symbol or period. Stale work is dropped |
| `minutes` | Authoritative minutes for the active symbol, bounded to current and recent correction buckets |
| `days` | Authoritative daily events for the active symbol |
| `provisional` | Minutes that wait for their candle: the open one, and for a moment the one before |
| `buffering` | True from activation, reconnect or foreground until history and required constituents are merged |
| `channelStatus` | Shown as `candles`: available, refused or unavailable. A refused `quotes` channel changes nothing on the chart |
| `chartPoints` | Derived projection published at most once per frame |
| `liveEdge` | Held by the chart itself, which knows the view. Not in the coordinator |

REST history remains in Query. The coordinator reads it; it does not become a second cache of pages.

Live state for the page: `connection` (connecting, live, interrupted), `candles` (above) and `recovery` (none, loading, failed).

New text styles in `src/theme/tokens.ts`: `chartStatus`, `chartAction`, `chartNotice`.

## Viewport anchor

Captured immediately before a prepend.

| Field | Rule |
|---|---|
| `logicalRange` | Visible logical range, including fractions |
| `anchorTime` | Timestamp of a real visible candle |
| `anchorIndex` | Index of that candle before prepend |

After prepend, restore using the new index of `anchorTime` plus the original fractional offset. Do not use raw page length.

## Chart UI state

Independent flags, all drawn inside the unchanged frame:

- initial loading
- successful history
- empty history
- initial history error
- loading older
- older history error
- no additional history
- live connection interruption
- live candle channel unavailable
- renderer initialization failure

Empty history is not the same as no additional history. An empty first window with `hasMore=true` shows Load older.

## Subscription demand

| Consumer | Channels |
|---|---|
| List row | `prices` |
| Focused detail | `prices`, `quotes`, `bars` for one symbol |
| Blurred or unmounted detail | none of its own |

Demand is the union across consumers. Releasing detail must leave a list row's prices in place. Unsubscribing prices also drops quotes on the backend.

## Time

| Value | Unit |
|---|---|
| History and live candle `time` | Unix seconds |
| Explicit window `from` / `to` | Unix seconds |
| `quote.asOf` / `sentAt` | Unix milliseconds |
| Clock | Unix milliseconds |

Convert `asOf` to seconds once, then floor to the minute. Bucket with `asOf`, never `sentAt`.

## Validation

- Reject a live candle that fails the same numeric and time checks as a history point, plus `kind` and `revised`.
- Reject an explicit window unless `from < to`, `to` is not after now, and the aligned length is at most 2,000 bars.
- Ignore unknown stream types, as today. A malformed known message is a protocol error and is not quoted back.
