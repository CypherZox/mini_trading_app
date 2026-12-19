# Quickstart §3 results: 003 Guest authentication

Run on 2026-12-19 against a local build (`./bin/trading`, port 18093, `LOG_LEVEL=debug`) with the database from `.env`. No token values were printed: the run kept them in shell variables and reported only status codes, field names and comparisons. It did not touch Alpaca.

| # | Expected | Result |
|---|---|---|
| 1 | 200, `no-store`, five fields, times in ms | **Pass**: 200, `Cache-Control: no-store`, `accessToken`, `accessTokenExpiresAt`, `refreshToken`, `refreshTokenExpiresAt`, `tokenType`; expiry has 13 digits (ms) |
| 2 | One user after two sign-ins | **Not checked as written**. The documented `psql` runs in the Docker Postgres, but `.env`'s `DATABASE_URL` points to another database: the Docker one has no `users` table. Indirect evidence: all 3 sign-ins in the run logged the same `user_id`. Still to run: the count against `DATABASE_URL` |
| 3 | Claims and header | **Pass**: header `alg` (HS256), `kid`, `typ`; payload `aud`, `exp`, `iat`, `iss`, `jti`, `nbf`, `sub`; `exp − iat` = 900 s |
| 4 | Refresh → new pair | **Pass**: 200; the new refresh token differs from the old |
| 5 | Old token again → reused | **Pass**: 401 `refresh_token_reused` |
| 6 | New token after reuse → reused | **Pass**: 401 `refresh_token_reused` (family revoked) |
| 7 | Unknown field → 400 | **Pass**: 400 `invalid_request` |
| 8 | Body over 4 KB → 400 | **Pass**: 400 `invalid_request` |
| 9 | Logout 204 for valid and unknown tokens | **Pass**: 204 with an empty body for both. Refreshing with the logged-out token then gives 401 `refresh_token_reused` |
| 10 | 11th quick refresh → 429 | **Pass**: ten 401s, then 429 with `Retry-After: 2` |
| 11 | Logs carry IDs, never secrets | **Pass**: none of the 9 issued token values appear in the log; no `Authorization`, `refreshToken` or body field; `user_id` on 7 lines, `family_id` on 8; no error lines |

The server stopped cleanly on SIGINT (exit 0).
