# Quickstart: 005 Price history

How to check the feature end to end. Contract: [`contracts/bars.openapi.yaml`](contracts/bars.openapi.yaml). Rules: [`research.md`](research.md) R3–R8.

## 1. Prerequisites

- Features 003 and 004 built; Postgres running (`docker compose up -d`).
- `.env` has `ALPACA_API_KEY`, `ALPACA_SECRET_KEY` and `DATABASE_URL` (the values `make run` already needs). `ALPACA_TRADING_URL` is optional (defaults to the paper host).
- Port 8080 free (stop any older server first).

## 2. Automated checks

```sh
make generate && test -z "$(gofmt -l .)" && make vet && make build && make test
make test-db
```

No test calls Alpaca: the sdk is tested against `httptest` servers, and the resolver uses fixed times and a recorded calendar fixture.

## 3. Manual scenarios

```sh
make run
TOKEN=$(curl -s -X POST localhost:8080/v1/auth/guest | jq -r .accessToken)
bars() { curl -s "localhost:8080/v1/instruments/$1/bars?$2" -H "Authorization: Bearer $TOKEN"; }
iso() { jq -r '"\(.resolution) \(.from|todate) → \(.to|todate) n=\(.points|length) hasMore=\(.hasMore)"'; }
```

| # | Steps | Expected |
|---|---|---|
| 1 | `bars AAPL period=1D \| iso` | `5Min`; `from` is the latest session's pre-market start (09:00Z in winter, 08:00Z in summer); every point inside the window, ascending |
| 2 | On a weekend: `bars AAPL period=1D \| iso` | Friday's session (or the last trading day), `to` at its after-hours end |
| 3 | `bars AAPL period=1W \| jq '[.points[].time \| todate[0:10]] \| unique'` | Exactly five dates, no weekends or holidays |
| 4 | `bars btcusd period=1D \| jq '.symbol, .resolution, ((.to-.from)/3600)'` | `"BTCUSD"`, `"5Min"`, about 24 (rounding can add up to one bar) |
| 5 | `bars BRK.B period=1Y \| jq '.resolution, (.points\|length)'` | `"1Day"`, about 250 |
| 6 | Scroll back: take `from` of #5 as `F`, then `bars AAPL "resolution=1Day&from=$((F-31536000))&to=$F" \| iso` | Window ends at `F`, all points before `F` |
| 7 | Weekend window: `bars AAPL "resolution=1Hour&from=<Sat 12:00Z>&to=<Sun 12:00Z>" \| iso` | Moved back to end at Friday's after-hours end, same 24 h length |
| 8 | Same weekend window for `BTCUSD` | Not moved |
| 9 | `bars NOSUCHSYM period=1M \| jq -c '{hasMore, points}'` | `{"hasMore":false,"points":[]}` with status 200 |
| 10 | `bars AAPL "resolution=5Min&from=1700000000&to=1800000000" \| jq -r .error.code` | `window_too_large` |
| 11 | `bars AAPL "period=1D&resolution=5Min"`, `bars AAPL ""`, `period=2D`, `resolution=2Min&from=1&to=2`, `resolution=5Min&from=2&to=1`, `bars 'A%20B' period=1D` | `invalid_query`, `invalid_query`, `invalid_period`, `invalid_resolution`, `invalid_window`, `invalid_symbol` |
| 12 | With `LOG_LEVEL=debug`, repeat #1 within a minute | Same body; the log shows one `upstream bars fetched` line for both requests |
| 13 | Restart with `ALPACA_DATA_URL=http://127.0.0.1:9`, then `bars BTCUSD period=1D` | 503 `market_data_unavailable` with `Retry-After` (caches don't survive a restart). The cached-copy path is covered by repository tests |
| 14 | `curl -si localhost:8080/v1/instruments/AAPL/bars?period=1D` (no token) | 401 `unauthorized`, `Cache-Control: no-store` |

For every response: `Cache-Control: no-store`, an `X-Request-ID`, and no Alpaca names (`BTC/USD`, `next_page_token`, `trade_count`, `us_equity`) in the body or logs.
