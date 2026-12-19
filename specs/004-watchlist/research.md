# Feature 004: Research

Decisions behind [`plan.md`](./plan.md). Each has the decision, why, and what else was considered.

## R1. How the 24 limit survives concurrent adds

- **Decision:** `Add` runs in one transaction that starts with `SELECT 1 FROM users WHERE id = $1 FOR NO KEY UPDATE`. That row lock is held until commit, so two adds for the same user run one after the other. Inside the lock, one query counts the user's rows and checks whether the symbol is already there; if the count is 24 or more and the symbol is new, the repository returns `ErrWatchlistFull`; otherwise it runs `INSERT … ON CONFLICT (user_id, symbol) DO NOTHING`.
- **Why a row lock on `users`, and why `FOR NO KEY UPDATE`:**
  - The lock is exactly per user, and the key is the user's own row. Nothing has to be hashed or reserved.
  - It also proves the user exists. A valid token whose user row is gone, for example after a local database reset, is reported instead of failing on the foreign key (R8).
  - `FOR NO KEY UPDATE` conflicts with itself, so adds are serialised. Unlike `FOR UPDATE`, it doesn't conflict with the `FOR KEY SHARE` lock that Postgres takes on `users` for every foreign-key insert. Sign-in (feature 003) inserting a `refresh_tokens` row for the same user is therefore never blocked by a watchlist add.
- **Alternatives:**
  - `pg_advisory_xact_lock` keyed by user. Rejected: a UUID has to be squeezed into a 64-bit key, so two users could share a lock by collision; it shares a key space with feature 003's lock (3003001); and it doesn't prove the user exists.
  - `SERIALIZABLE` isolation with retries. Rejected: correct, but every caller needs retry code for serialisation failures, which is more complex than one lock.
  - A database trigger or `CHECK` that counts rows. Rejected: a `CHECK` can't count other rows, and a trigger still needs the same lock to be safe under concurrency.
- **Gotcha:** under `READ COMMITTED`, each statement sees rows committed before it starts. The count runs after the lock wait, so it sees the other transaction's insert. A test with 25 concurrent adds proves it (SC-001).

## R2. Where the limit rule lives (constitution I)

- **Decision:** the service owns the rule's value, `MaxItems = 24`, and passes it to `repository.Add(ctx, userID, symbol, MaxItems)`. The repository enforces it inside the locked transaction and returns `ErrWatchlistFull`.
- **Why:** the check and the insert must be in the same transaction as the lock, or the limit can be broken under concurrency. Feature 003's `InTx(func(Tx) error)` pattern would let the service write the steps, but here there are only three statements, and the plan's input asks for them in the repository. Passing the limit in keeps the number out of SQL.
- **Alternative:** feature 003's `InTx` with `Tx` methods (`LockUser`, `CountAndContains`, `Insert`). Rejected as more code for no gain here; it stays the pattern for multi-step rules such as token rotation.

## R3. Remove

- **Decision:** a single `DELETE FROM watchlist_items WHERE user_id = $1 AND symbol = $2`. No lock and no explicit transaction.
- **Why:** removing can't break the limit, and deleting a missing row is already a no-op (FR-021).

## R4. Returning the whole list after a change (FR-040)

- **Decision:** after `Add` or `Remove` succeeds, the service calls `List` and returns it.
- **Why:** simple, and the list reflects every change committed so far, including any concurrent one, which is what "the list after the request" means. SC-003 is checked by comparing the returned list with a fresh `GET`.
- **Alternative:** returning the list from inside the add transaction. Rejected: it adds a query under the lock for no visible difference.

## R5. Symbol validation

- **Decision:** a pure function `NormalizeSymbol(s string) (string, error)` in `service.go`. It accepts `^[A-Za-z0-9.-]{1,15}$`, refuses symbols made only of dots, and returns the upper-case form. The check runs on the raw input before upper-casing, so non-ASCII letters are refused rather than mapped by Unicode case rules.
- **Why:** FR-030 and FR-031. Checking ASCII first avoids characters such as `ß` or `ı` changing under `strings.ToUpper`.
- **Routing note:** `net/http`'s `ServeMux` cleans paths before matching, so `/v1/watchlist/.` and `/v1/watchlist/..` are redirected (`307`, verified with a throwaway program) and never reach the handler. The dot-only rule is kept as defence in depth. An encoded slash (`%2F`) reaches the handler as `/` and is refused by the pattern.
- **Alternative:** a database `CHECK` on the format. Rejected: the service already checks before any write, the rule may change, and changing a `CHECK` needs a migration (constitution VIII).

## R6. Error codes and messages

| Case | Status | Code | Message |
|---|---|---|---|
| Badly formed symbol | 400 | `invalid_symbol` | `Use 1 to 15 letters, digits, "." or "-".` |
| A new symbol when 24 are saved | 409 | `watchlist_full` | `Your watchlist can hold up to 24 symbols. Remove one to add another.` |
| No valid access token | 401 | `unauthorized` | From `RequireAuth` (feature 003) |
| User row missing (R8) | 401 | `unauthorized` | `Sign in again.` |
| Anything else | 500 | `internal` | `Something went wrong. Try again.` |

`409` because the request is well formed but conflicts with the watchlist's current state; 002's `dtos.md` already names `409 watchlist_full`.

## R7. Caching (FR-053)

- **Decision:** every watchlist response, errors included, gets `Cache-Control: no-store`. Feature 003's unexported `noStore` middleware moves to `pkg/middleware.NoStore`, and `auth/routes.go` uses it. Behaviour is unchanged, and auth's handler tests already check the header.
- **Alternative:** `private`. Rejected: `no-store` is already what the app sees from auth, and the data is cheap to fetch again.

## R8. A valid token whose user no longer exists

- **Decision:** `Add` reports `ErrUserNotFound` when the user-row lock finds no row, and the handler answers `401 unauthorized`, so the app signs in again. `List` and `Remove` don't check: they return an empty list or do nothing.
- **Why:** in development, the database is often reset while a 15-minute access token is still valid. A clear `401` is better than a foreign-key `500`.

## R9. Feature 002's watchlist reader

- **Decision:** `watchlist.Service` has `Symbols(ctx, userID) ([]string, error)`, which matches `instruments.WatchlistReader`. Binding it, `func(s watchlist.Service) instruments.WatchlistReader { return s }` in `app.go`, stays 002's wiring task (T024–T025), so neither feature imports the other.
- **Why:** constitution II. The consumer declares the interface; `app.go` connects them.

## R10. Tests

- **Postgres:** rows for the ordering tests are inserted with explicit `created_at` values through the test pool. Separate transactions can get the same `now()` to the microsecond, so relying on it would make the test flaky.
- **Service:** generated `Repository` mock; no time logic, so no `synctest`.
- **Handler:** requests go through the real routes, with `RequireAuth` and a stub verifier, and a generated `Service` mock.
