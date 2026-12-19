# Feature 002: Quickstart

How to check that the home list works. Shapes are in [`contracts/instruments.openapi.yaml`](./contracts/instruments.openapi.yaml).

## Prerequisites

- Feature 003 is merged: guest sign-in returns a token, and the watchlist routes work.
- `backend-service/.env` has `ALPACA_API_KEY` and `ALPACA_SECRET_KEY`. `ALPACA_DATA_URL` is optional.
- Postgres is running (`docker compose up -d`).

## 1. Automated checks

```sh
cd backend-service
make vet build test
```

Expected: all pass, and no test calls Alpaca. The `merge`, repository, SDK and handler tests listed in plan §7 run here.

## 2. Startup without keys

Unset `ALPACA_API_KEY` and start the server. Expected: it stops at startup with an error that names the missing variable and doesn't print any value.

## 3. Manual scenarios

Start the server, then get a token.

```sh
TOKEN=$(curl -s -X POST localhost:8080/v1/auth/guest | jq -r .accessToken)
list() { curl -s localhost:8080/v1/instruments -H "Authorization: Bearer $TOKEN"; }
```

| # | Steps | Expected |
|---|---|---|
| 1 | `list` with an empty watchlist | 24 items, all `"section":"most_active"`, ranks 1 to 24, `warnings: []` |
| 2 | `PUT /v1/watchlist/TSLA`, then `PUT /v1/watchlist/NVDA`, then `list` | `NVDA`, then `TSLA` (newest first), then 22 most-active items. If `NVDA` is ranked, it carries its rank and appears only once |
| 3 | `list` twice within 60 seconds | Both responses have the same `mostActiveAsOf`, and the logs show one Alpaca call |
| 4 | Fill the watchlist to 24, then `list` | 24 watchlist items, `mostActiveAsOf: null`, and no Alpaca call in the logs |
| 5 | Restart with `ALPACA_DATA_URL=http://127.0.0.1:9` (nothing listens there), then `list` | Status 200, watchlist items only, `warnings: ["most_active_unavailable"]` |
| 6 | `list` without the `Authorization` header | 401 with `"code":"unauthorized"` and an `X-Request-ID` header |

For every response, check that no Alpaca field name (`trade_count`, `last_updated`) or key appears in the body or the logs (FR-043).
