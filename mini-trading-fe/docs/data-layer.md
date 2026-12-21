# Data layer

Screens use hooks from `src/hooks` and nothing else. They never call `fetch`, open a socket, handle
tokens or import a store.

## How it fits together

```text
src/app/_layout.tsx
  ApplicationProvider            starts everything when mounted, stops it when unmounted
    createDeviceRuntime          reads .env and the real device features
      createAppRuntime           creates and connects every service
```

| Part | Job |
|---|---|
| `src/runtime/platform.ts` | Everything used from the device. Tests replace it as a whole |
| `src/auth`, `src/storage` | Signs in as a guest, renews tokens, saves them in SecureStore |
| `src/api` | Requests, and checks on what comes back |
| `src/query` | Cache, retries and paging, with TanStack Query |
| `src/streaming`, `src/stores` | The socket, subscriptions, live prices and connection status |

## Hooks

| Hook | Gives |
|---|---|
| `useInstruments()`, `useInstrumentSymbols()`, `useInstrument(symbol)` | The list, its symbols, or one instrument |
| `useWatchlist()`, `useWatchlistSymbols()`, `useIsWatchlisted(symbol)` | The saved symbols |
| `useAddToWatchlist()`, `useRemoveFromWatchlist()` | Changes to the watchlist |
| `useWatchlistMutationState(symbol)` | Whether a change is waiting or failed |
| `usePriceHistory(symbol, period)` | Bars, and `loadOlder()` |
| `useStockChart(symbol, period, isActive)` | Everything one chart needs. See below |
| `useQuoteSubscriptions(symbols, active, channels?)` | Nothing: it asks for live prices, and other channels for a page about one symbol |
| `useLiveQuote(symbol)`, `usePriceChange(symbol)` | The live price of one symbol |
| `useSessionStatus()`, `useConnectionStatus()`, `useUpstreamStatus()` | Sign-in, our connection, and the backend's market data |

## Example

```tsx
function List({ symbols }: { symbols: readonly InstrumentSymbol[] }) {
  // Virtualized: only rows near the screen are mounted.
  return <FlatList data={symbols} windowSize={1} renderItem={({ item }) => <Row symbol={item} />} />;
}

function Row({ symbol }: { symbol: InstrumentSymbol }) {
  // The row asks for its own price while mounted, because the backend's live prices are limited.
  useQuoteSubscriptions([symbol], true);
  // Renders only when this symbol's price changes.
  const { quote } = useLiveQuote(symbol);
  return <Text>{quote?.price ?? '–'}</Text>;
}
```

### Keeping prices while a page is open

Wrap a page in `QuoteScopeBoundary`. A symbol that a row asked for keeps its last price in the store after the row is released (it scrolled away), so the price is still there when it returns, and the next snapshot refreshes it. The prices are dropped when the page unmounts. Outside a boundary, a released symbol is forgotten at once. A kept price is stale until the symbol is subscribed again.

## The stock chart

`StockChart` draws what `useStockChart` gives it. Candles don't pass through React:

```text
Query (history) ─┐
                 ├─ chart coordinator ── one batch per frame ── StockChartDom (Lightweight Charts)
connection ──────┘
```

| Part | Job |
|---|---|
| `src/domain/chart` | Rules without side effects: minutes, buckets, merging, combining |
| `src/streaming/chart/chart-coordinator.ts` | Joins one symbol's history with its live data |
| `src/components/chart/stock-chart-dom.tsx` | The web page that holds the chart. A WebView on iOS and Android |
| `src/components/chart/stock-chart.tsx` | The frame, and every state drawn over it |

- **Focus:** the page asks for `prices`, `quotes` and `bars` only while it is in front. A list row that
  needs the same price keeps it. A refused channel is asked for again on the next visit.
- **Older history** uses `resolution` and `before` set to the oldest page's returned `from`.
  When fewer than ten candles remain to the left, a backward gesture requests up to 200 earlier
  candles across gaps. A refresh queues one scroll. A failed page waits for “Try again”.
  “No older prices” appears at the oldest visible candle only after the backend confirms exhaustion.
  Deploy the cursor-capable bars API (0.3.0) before updating the app. Fixed windows still supply live candle parts.
- **Live candles:** prices move only the minute that is still open. Its finished candle then replaces
  it, and so does a later correction. 5-minute, 30-minute and 1-hour candles are built from minutes,
  and weeks from days. Daily and weekly candles move with the backend's daily candle, not with prices.
- **After an interruption:** finished minutes aren't sent again, so they are loaded, from the last
  minute held. If that is more than 2,000 minutes, the period is loaded again.
- **What can be missing:** each state is shown by itself over the chart, and the history stays.

## Configuration

Copy `.env.example` to `.env`. `EXPO_PUBLIC_WS_URL` is the complete address, such as
`ws://localhost:8080/v1/stream`. Reload the app after a change.

- The Android emulator reaches your computer at `10.0.2.2`, not `localhost`.
- A real phone needs your computer's network address.

## Known limits

- **Web:** the backend doesn't send CORS headers, so a browser on another address can't call it. The
  stream also needs that address in the backend's `ALLOWED_ORIGINS`.
- **Crypto:** has history but no live prices. The symbol reports `symbol_unavailable`.
- **A connection that dies silently** can go unnoticed for about 15 minutes, because the backend sends
  no heartbeat.
