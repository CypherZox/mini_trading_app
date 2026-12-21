# Contract: Chart Coordinator and Renderer

## Detail screen

```text
StockDetailScreen({ symbol, onBack, isFocused })
```

The route reads `useIsFocused()` and passes a boolean, matching `src/app/index.tsx`. The screen keeps the existing header, stats, period tabs and quote scope. Chart rendering is a child so header quote updates do not recreate the chart.

Period tabs: `1D`, `1W`, `1M`, `3M`, `1Y`, `5Y`. Default `1D`.

Preserved frame: `testID="chart-area"`, height `space.chartHeight`, `radius.card`, `color.chartSurface`, existing border.

## Coordinator

Created by factory, owned by the focused detail session, disposed on blur or unmount.

Dependencies, all injected:

- clock
- animation-frame scheduler
- connection subscribe / store reader
- period history snapshot from Query
- explicit-window fetcher through Query
- generation identity

Lifecycle when a symbol becomes active:

1. Start buffering live events.
2. The detail page acquires prices, quotes and bars (`useQuoteSubscriptions`).
3. Read period history from Query.
4. Read the returned resolution.
5. Fetch required constituent windows.
6. Merge constituents with buffered live data.
7. Publish the initial chart projection.
8. Publish later incremental batches, at most once per frame.

History still loads when the socket is down. A late result whose generation does not match is ignored.

Published batch operations:

| Kind | When |
|---|---|
| `replace` | First data, period change, remount replay, or a missing historical insert |
| `updateLast` | Same last timestamp, or a newly appended last candle |
| `updateHistorical` | Existing earlier timestamp |

## DOM renderer

Local `'use dom'` component. Serializable props only. Candles are **not** props: see "Order across the bridge".

Inbound:

| Prop | Rule |
|---|---|
| `theme` | Colours: background, text, grid, rising, falling |
| `olderKey` | `symbol\|period\|oldestFrom`. Names the older page that may be asked for, or null |
| `firstTime` | The oldest candle that page comes before |
| `dom` | Expo's DOM WebView (do not set `useExpoDOMWebView: false`), `scrollEnabled: false` and a background |

### Order across the bridge

Every candle goes through one imperative command, `apply(batch)`. Props travel on another path, so a
full dataset sent as a prop could overtake a live update, or be overtaken by one.

| Batch | Fields |
|---|---|
| `replace` | `datasetId`, `selection` (`symbol\|period`), `isIntraday`, `points`. Fits the view when `selection` changes, otherwise keeps the candle in view |
| `update` | `datasetId`, `operations` (`updateLast` or `updateHistorical`, oldest first) |

Outbound native actions, top-level and asynchronous:

| Action | Rule |
|---|---|
| `onReady` | Chart exists and has a usable size |
| `onNearHistoryStart` | `barsBefore < 10`, after local guards. Returns whether the app accepted the request |
| `onHistoryEdge` | Oldest candle timestamp when reached by a user gesture, null when leaving |
| `onOpenAttribution` | The logo was pressed. The app opens the link, so the WebView doesn't leave the chart |
| `onRendererFailure` | The chart could not start or draw. It is removed, and "Try again" makes a new one |

Incremental commands use `useDOMImperativeHandle`: apply a batch only when `datasetId` is current. Nothing is sent before `onReady`. Each `onReady` (also after the system reloads a WebView) gets everything again.

Library calls, matching installed 5.4.0:

```text
createChart(container, { autoSize: true, layout: { attributionLogo: true, ... } })
chart.addSeries(CandlestickSeries, options)
series.setData(...)
series.update(...)
series.update(..., true)
chart.timeScale().subscribeVisibleLogicalRangeChange(...)
series.barsInLogicalRange(range)?.barsBefore
chart.remove()
```

`fitContent` only when initializing a new selection. Live updates and prepends do not reset zoom. Follow new candles only at the live edge.

## Older-history guards

Do not request when any of these hold: inactive screen, null range, empty dataset, initial fit, programmatic restore, request already in flight, `hasOlder=false`, `olderError` waiting for explicit retry, stale `datasetId`.

The chart asks once per `olderKey`, which is recorded before the asynchronous bridge returns. `olderKey` can arrive before the candles it belongs to, so the chart also waits until its oldest candle is `firstTime`. A deliberate backward drag may also ask at the scroll limit when no range change fires. Rejected bridge calls release the guard. Rearm after the requested dataset is applied and the user continues toward older history.

On prepend, restore the captured candle timestamp and fractional logical offset using the real index change after deduplication.

## Attribution

Keep the TradingView logo. Show the NOTICE attribution and a working link to https://www.tradingview.com/ on the detail chart.
