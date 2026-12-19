# Feature 003: Quickstart

How to check that guest auth works end to end. Shapes are in [`contracts/auth.openapi.yaml`](./contracts/auth.openapi.yaml); rules are in [`data-model.md`](./data-model.md).

## Prerequisites

- Docker, for the Postgres service in `docker-compose.yml`.
- `backend-service/.env` has, besides the Alpaca keys:
  - `DATABASE_URL=postgres://trading:trading@localhost:5432/trading?sslmode=disable` (the compose defaults)
  - `JWT_SIGNING_KEY=` the output of `openssl rand -base64 32`
- `jq`, for the manual steps.

## 1. Automated checks

```sh
cd backend-service
make check     # generate, vet, race tests, gofmt: no Postgres needed; Postgres tests are skipped
make test-db   # starts Postgres and runs everything, including the Postgres tests
```

Expected: both pass. `make test-db` includes the 20-concurrent-guest test, which creates exactly one user.

## 2. Startup checks

| Change to `.env` | Expected |
|---|---|
| Remove `JWT_SIGNING_KEY` | Startup fails and names `JWT_SIGNING_KEY` |
| `JWT_SIGNING_KEY=c2hvcnQ=` (5 bytes) | Startup fails: "at least 32 bytes". The value isn't printed |
| Remove `DATABASE_URL` | Startup fails and names `DATABASE_URL` |
| `DATABASE_URL` pointing at nothing | Startup fails at the ping, before listening |
| All correct, first start | Logs show the migrations applied, then `http server listening` |

## 3. Manual scenarios

```sh
docker compose up -d --wait postgres && make run
# in another terminal
B=localhost:8080
PAIR=$(curl -s -X POST $B/v1/auth/guest); echo "$PAIR" | jq
REFRESH=$(echo "$PAIR" | jq -r .refreshToken)
```

| # | Steps | Expected |
|---|---|---|
| 1 | `curl -si -X POST $B/v1/auth/guest` | 200, `Cache-Control: no-store`, all five fields; times in ms |
| 2 | Call guest twice, then `docker compose exec postgres psql -U trading -c 'select count(*) from users'` | `1` |
| 3 | Decode the access token's middle part (`cut -d. -f2 \| base64 -d`) | Only `iss`, `aud`, `sub`, `iat`, `nbf`, `exp` (15 minutes after `iat`) and `jti`; the header has `alg: HS256` and `kid` |
| 4 | `curl -s -X POST $B/v1/auth/refresh -d "{\"refreshToken\":\"$REFRESH\"}"` | 200 with a new pair. Save its refresh token as `NEW` |
| 5 | Repeat step 4 with the old `$REFRESH` | 401 `refresh_token_reused` |
| 6 | Refresh with `$NEW` | 401 `refresh_token_reused`, because step 5 revoked the family |
| 7 | `-d '{"refreshToken":"x","extra":1}'` | 400 `invalid_request` |
| 8 | A body over 4 KB | 400 `invalid_request` |
| 9 | Logout with any token, valid or not | 204 both times |
| 10 | 11 quick refresh calls with a burst of 10 | The 11th is 429 with `Retry-After` |
| 11 | Check the server log for steps 1–10 | `user_id` and `family_id` appear; no token, `Authorization` value or request body does |

## 4. Protected routes

`RequireAuth` has no route of its own in this feature. Its behaviour is covered by `pkg/middleware/auth_test.go`. Once feature 002's wiring lands, `curl $B/v1/instruments` without a token returns 401 `unauthorized` with `WWW-Authenticate: Bearer`, and with `-H "Authorization: Bearer <accessToken>"` returns the list.
