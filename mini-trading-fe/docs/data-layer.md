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
| `useQuoteSubscriptions(symbols, active)` | Nothing: it asks for live prices |
| `useLiveQuote(symbol)`, `usePriceChange(symbol)` | The live price of one symbol |
| `useSessionStatus()`, `useConnectionStatus()`, `useUpstreamStatus()` | Sign-in, our connection, and the backend's market data |

## Example

```tsx
function List({ visible }: { visible: readonly InstrumentSymbol[] }) {
  // Once per list. Only visible rows, because the backend has room for 15 symbols.
  useQuoteSubscriptions(visible, true);
  return visible.map((symbol) => <Row key={symbol} symbol={symbol} />);
}

function Row({ symbol }: { symbol: InstrumentSymbol }) {
  // Renders only when this symbol's price changes.
  const { quote } = useLiveQuote(symbol);
  return <Text>{quote?.price ?? '–'}</Text>;
}
```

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
