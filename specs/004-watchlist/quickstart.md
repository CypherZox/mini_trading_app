# Feature 004: Quickstart

How to check the watchlist end to end. Shapes are in [`contracts/watchlist.openapi.yaml`](./contracts/watchlist.openapi.yaml); rules are in [`data-model.md`](./data-model.md).

## Prerequisites

- Feature 003's prerequisites: Docker, and `DATABASE_URL` and `JWT_SIGNING_KEY` in `backend-service/.env`.
- `jq`.

## 1. Automated checks

```sh
cd backend-service
make check     # no Postgres needed; Postgres tests are skipped
make test-db   # includes the 25-concurrent-adds test: exactly 24 rows, exactly one "full"
```

## 2. Manual scenarios

```sh
docker compose up -d --wait postgres && make run
# in another terminal
B=localhost:8080
TOKEN=$(curl -s -X POST $B/v1/auth/guest | jq -r .accessToken)
H="Authorization: Bearer $TOKEN"
```

| # | Command | Expected |
|---|---|---|
| 1 | `curl -s $B/v1/watchlist -H "$H" \| jq` | `200`, `{"items":[]}` on a fresh database |
| 2 | `curl -s -X PUT $B/v1/watchlist/aapl -H "$H" \| jq` | `200`, one item `AAPL` with an `addedAt` |
| 3 | `curl -s -X PUT $B/v1/watchlist/BRK.B -H "$H" \| jq '.items[].symbol'` | `"BRK.B"`, then `"AAPL"` (newest first) |
| 4 | Repeat 2 | `200`, same list; `AAPL` keeps its `addedAt` |
| 5 | `curl -si -X PUT "$B/v1/watchlist/AA%20PL" -H "$H"` | `400 invalid_symbol` |
| 6 | `curl -si -X PUT $B/v1/watchlist/ABCDEFGHIJKLMNOP -H "$H"` (16 characters) | `400 invalid_symbol` |
| 7 | `for s in A B C D E F G H I J K L M N O P Q R S T U V; do curl -s -o /dev/null -X PUT $B/v1/watchlist/$s -H "$H"; done` | 24 items in total |
| 8 | `curl -si -X PUT $B/v1/watchlist/MSFT -H "$H"` | `409 watchlist_full`; the message mentions 24 |
| 9 | Repeat 2 with a full list | `200`, unchanged |
| 10 | `curl -s -X DELETE $B/v1/watchlist/a -H "$H" \| jq '.items \| length'` | `23` |
| 11 | Repeat 10 | `200`, still `23` |
| 12 | `curl -si $B/v1/watchlist` (no token) | `401 unauthorized`, `WWW-Authenticate: Bearer` |
| 13 | `curl -si "$B/v1/watchlist?userId=someone" -H "$H"` | Same list as 1–11; the query is ignored |
| 14 | Any response above | `Cache-Control: no-store` and `X-Request-ID` |
| 15 | Server log after all of the above | Lines carry `user_id` and `symbol`, never a token or `Authorization` header |

After feature 002 is wired: `GET /v1/instruments` starts with your watchlist symbols, newest first.
