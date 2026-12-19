# Quickstart: 001 Live quotes

How to check the feature end to end. Contract: [`contracts/stream.asyncapi.yaml`](contracts/stream.asyncapi.yaml). Rules: [`research.md`](research.md).

## 1. Prerequisites

- Features 003 (tokens) and 005 (`internal/symbol`) built; Postgres running.
- `.env` has the Alpaca keys and `DATABASE_URL` that `make run` already needs. `ALPACA_STREAM_URL`, `QUOTE_BACKFILL_INTERVAL` and `ALLOWED_ORIGINS` are optional.
- **Nothing else connected to the Alpaca stream with these keys** (another `make run`, Insomnia, a notebook): Alpaca allows one stream connection per account and the second gets error 406 (research R4).
- A WebSocket client: `npx -y wscat` (downloads wscat on first use). Lines starting `>` are typed; `<` are received.

## 2. Automated checks

```sh
make generate && test -z "$(gofmt -l .)" && make vet && make build && make test
make test-db
```

No test calls Alpaca: the stream is tested against the fake in `sdk/alpaca/alpacatest`, and time-dependent logic runs under `synctest` with fake connections (research R10).

## 3. Manual scenarios

```sh
LOG_LEVEL=debug make run
TOKEN=$(curl -s -X POST localhost:8080/v1/auth/guest | jq -r .accessToken); echo "$TOKEN"
npx -y wscat -c ws://localhost:8080/v1/stream
```

| # | Steps | Expected |
|---|---|---|
| 1 | Start the server, wait 10 s, read the log | No upstream connection logged (FR-001, SC-001) |
| 2 | `> {"type":"auth","token":"<TOKEN>"}` | `< {"type":"ready"}` |
| 3 | `> {"type":"subscribe","symbols":["aapl","msft"]}` | A `snapshot` (possibly empty); the log shows the upstream connecting, authenticating and subscribing 2 symbols |
| 4 | Market closed (evenings, weekends) | Within ~3 s a `quotes` batch with both symbols: `source: "api"`, `basis: "trade"`, `previousClose` set (SC-002) |
| 5 | Market open | `quotes` batches at most every 100 ms with `source: "ws"`; `asOf` never goes backwards for a symbol |
| 6 | Second terminal: another guest, subscribe `AAPL` | Log shows no new upstream subscription for AAPL (SC-004) |
| 7 | `> {"type":"subscribe","symbols":["BTCUSD","ZZZZQX"]}` | After ~10 s: `< {"type":"unavailable","symbols":["BTCUSD","ZZZZQX"]}` once; the log's next stats line shows no further snapshots calls for them (FR-018, SC-005) |
| 8 | Subscribe `BTCUSD` again | Polling restarts; `unavailable` again ~10 s later |
| 9 | `> {"type":"subscribe","symbols":["a b"]}`, `> {"type":"nope"}`, `> not json` | `invalid_symbol` with `["a b"]`, then `bad_request` twice; the socket stays open |
| 10 | Subscribe 16 distinct symbols across both terminals | The symbols past 15 get `error symbol_limit` (research R2) |
| 11 | New terminal, connect and send nothing | Closed after 5 s with `unauthorized` (SC-006) |
| 12 | New terminal, `> {"type":"subscribe","symbols":["AAPL"]}` first | `unauthorized`, then closed |
| 13 | With `ACCESS_TOKEN_TTL=1m` in the environment of `make run`: auth, then wait | `token_expired` after 1 min, then closed (FR-030) |
| 14 | Same, but send a fresh `auth` (new guest token from the same user via `/v1/auth/refresh`) before the minute ends | Socket stays open past the first expiry (FR-029) |
| 15 | `npx -y wscat -c ws://localhost:8080/v1/stream -H "Origin: https://evil.example"` | HTTP 403, no upgrade (research R11) |
| 16 | Close both terminals | Log shows AAPL and MSFT unsubscribed upstream; the upstream connection stays open |
| 17 | Wait one minute | One stats line: trades, quotes, dropped, backfill calls, unavailable, clients, upstream symbols. No line per tick |
| 18 | Stop the server (Ctrl-C) with a client connected | The client sees close 1001; the server exits without "goroutine leak" or timeout errors |

For every scenario: no token, key, query string or raw Alpaca frame in the log; no Alpaca field names (`bp`, `ap`, `prevDailyBar`, `T`) in client messages.
