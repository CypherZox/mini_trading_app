# Feature 004: Data model

**No schema change.** The table was created by feature 003's migration `000002_create_watchlist_items`, and nothing here needs a new migration.

## `watchlist_items` (existing)

| Column | Type | Rule | Enforced by |
|---|---|---|---|
| `user_id` | `uuid` | `NOT NULL REFERENCES users(id) ON DELETE CASCADE` | Database |
| `symbol` | `text` | `NOT NULL`, `CHECK (symbol <> '')`. Also 1–15 characters of `A–Z 0–9 . -`, upper-case, not only dots | Database for non-empty; service (`NormalizeSymbol`) for the format (research R5) |
| `created_at` | `timestamptz` | `NOT NULL DEFAULT now()`. Never updated, so a re-add keeps the original time | Database default; `ON CONFLICT DO NOTHING` |

- **Primary key** `(user_id, symbol)`: one row per symbol per user, which makes a repeated add harmless.
- **Index** `(user_id, created_at DESC)`: serves "newest first". The tie-break `symbol ASC` sorts at most 24 rows.
- **Limit:** at most 24 rows per `user_id` (`MaxItems`). Enforced by `Add` under a per-user row lock (research R1), not by the schema.

## Domain types (`watchlist/model.go`)

| Type | Fields | Notes |
|---|---|---|
| `Item` | `Symbol string`, `AddedAt time.Time` | One row |
| `MaxItems` | `const = 24` | Same value as `instruments.HomeListSize` |
| `ErrInvalidSymbol` | sentinel | 400 `invalid_symbol` |
| `ErrWatchlistFull` | sentinel | 409 `watchlist_full` |
| `ErrUserNotFound` | sentinel | 401 `unauthorized` (research R8) |

## States of one symbol for one user

```text
absent  --Add (count < 24)-->  present
absent  --Add (count = 24)-->  absent, ErrWatchlistFull
present --Add-->               present (unchanged, same AddedAt)
present --Remove-->            absent
absent  --Remove-->            absent (no-op)
```

## API shape

```json
{ "items": [ { "symbol": "NVDA", "addedAt": 1766000000000 } ] }
```

`items` is always an array, `[]` when empty. `addedAt` is milliseconds since the epoch, like every time in this API. Full schema: [`contracts/watchlist.openapi.yaml`](./contracts/watchlist.openapi.yaml).
