# Quickstart: Interactive Stock Detail Candlestick Chart

Validation guide for feature 014. Design details: [plan.md](./plan.md), [data-model.md](./data-model.md), [contracts](./contracts/README.md).

## Prerequisites

- Node and npm, as in the rest of this app
- `.env` copied from `.env.example`
- Backend reachable at `EXPO_PUBLIC_API_URL` and `EXPO_PUBLIC_WS_URL`
- For a device: Android emulator uses `10.0.2.2`; a phone uses the computer's LAN address

Web remains limited: the backend sends no CORS headers, and the stream origin must be listed in `ALLOWED_ORIGINS`. A browser on another origin cannot complete REST or socket checks.

## Automated checks

From `mini-trading-fe/`:

```bash
npm run check:api
npm run typecheck
npm run lint
npm test -- --runInBand
```

If Watchman cannot start:

```bash
npm test -- --runInBand --watchman=false
```

Automated tests use the existing harness: fake REST, fake sockets, injected clock, manual frames, isolated Query clients, fake chart interfaces and a mock DOM bridge. They must not need a live provider.

## Deterministic scenarios

These match the spec's required scenarios. Each can run with fixtures.

1. Open detail and confirm default `1D` history is requested by period only, then shown as candles.
2. Select `1W`, `1M`, `3M`, `1Y` and `5Y`. Each request names only that period. The chart uses the returned resolution.
3. Switch A→B→A, or change period while a request is in flight. Only the current selection remains.
4. Deliver a quote before history resolves. After history loads, only the provisional open minute moves.
5. Deliver the authoritative minute. It replaces the provisional minute, including volume fields.
6. Deliver a correction that lowers an earlier high. That timestamp changes; later candles do not.
7. Deliver several distinct candles together. All of them remain.
8. Load an overlapping older page. Each time appears once. The anchored candle stays put.
9. Return a page across a trading gap. The next request uses the returned `from` as `before` with the same resolution.
10. Fire repeated near-start events while one older request is in flight. Only one request runs.
11. Return an empty older page with `hasMore=false`. Loading stops. Loaded candles stay.
12. Drop the socket across a candle boundary, then restore it. History stays. Missed candles return. Stale data is not labelled live.
13. Blur and refocus detail. Extra channels release and restore. A list row that still needs prices keeps them.
14. Refuse `bars`, then refuse `quotes` in a separate run. The other channels and history stay usable. The refused channel retries on the next focus.
15. Unmount and remount the chart. No previous chart, listener or frame remains.

Also confirm: empty first window with `hasMore=true` shows Load older; a short series can still request older history on deliberate backward scroll; history-only symbols still chart; period changes do not open another socket or resubscribe.

## SPCX 1W regression check

Start the updated backend before loading the app. Select SPCX and 1W. Drag the chart right
from its initial fitted view. Check that the same candle stays under the viewport anchor when
older candles arrive. Repeat to the oldest candle. Only at that edge should “No older prices”
appear. Drag toward newer candles and check that it disappears.

The local API check on 2026-12-20 returned 70 initial 30-minute candles, ten older pages of
200 and a final page of 62 with `hasMore=false`. A separate request before the oldest candle
returned zero. The first 200 older candles matched a fixed-window read. These counts depend
on the date and feed. The iOS gesture still needs device verification.

## Manual matrix

Run on iOS, Android and web where the backend origin allows it. Record any target that cannot be reached.

Recorded on 2026-12-20, against a deterministic local backend, not the real one. No physical device was used.

- **iOS**: iPhone 17 Pro simulator (iOS 26.5), existing debug build. Touches could not be simulated.
- **Android app**: not checked. There is no Android build, and building one needs SDK platform 37, build tools 37 and NDK 27.1, which are not installed.
- **Android Chrome**: the web version with touches, on a Pixel 9 Pro emulator.
- **Web**: Chrome on macOS, with mouse and wheel.

| Check | iOS | Android app | Android Chrome | Web |
|---|---|---|---|---|
| Default 1D candles, wicks, axes, attribution logo and notice | pass | not checked | pass | pass |
| Logo and notice open the link | not checked | not checked | not checked | pass |
| Frame size, colour, radius and surrounding layout unchanged | pass | not checked | pass | pass |
| Period tabs 1D–5Y, default 1D | default only | not checked | default only | pass |
| Horizontal pan | not checked | not checked | pass | pass |
| Pinch zoom | not checked | not checked | not checked | n/a |
| Crosshair | not checked | not checked | pass | pass |
| Vertical page scroll that starts on the chart | not checked | not checked | pass | n/a |
| Older history prepend keeps the candle under view | not checked | not checked | pass | pass |
| Live last candle updates without refresh | pass | not checked | pass | pass |
| Pan into history: viewport does not jump to now | not checked | not checked | not checked | pass |
| Lost connection, then missed candles return | pass | not checked | not checked | pass |
| Background and return | pass | not checked | not checked | n/a |
| Rotation or resize keeps the chart usable | not checked | not checked | pass | pass |
| Screen reader reads the chart description | not checked | not checked | not checked | label only |

## Expected outcomes

- The empty placeholder is gone. Candles come from backend history.
- Cached history may reappear for a revisited period, but a late previous response never wins.
- Older loading is one request at a time and stops at `hasMore=false`.
- A failed older request keeps the chart and offers retry.
- Live following uses the existing socket. No second connection appears.
- Chart states keep the 292-point frame.

## Out of scope for this validation

Buy/sell, indicators, a volume pane, other chart types, ranking, watchlist behaviour, new backend endpoints, and direct provider connections.
