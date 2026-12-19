# Feature 003: Data model

Migrations are in `backend-service/services/trading/migrations`, with versioned up and down files (research R2). Times are `timestamptz`, and the service supplies them unless a default is shown.

## Tables

### `users` (`000001_create_users`)

| Column | Type | Rule |
|---|---|---|
| `id` | `uuid` | Primary key, `DEFAULT gen_random_uuid()` |
| `created_at` | `timestamptz` | `NOT NULL DEFAULT now()` |

Down: `DROP TABLE users`.

**Rule (service, not schema):** at most one row, enforced by the advisory lock in `Guest` (research R1).

### `watchlist_items` (`000002_create_watchlist_items`)

Created here so the migration isn't empty (research R7). Its code belongs to the watchlist feature.

| Column | Type | Rule |
|---|---|---|
| `user_id` | `uuid` | `NOT NULL REFERENCES users(id) ON DELETE CASCADE` |
| `symbol` | `text` | `NOT NULL`, `CHECK (symbol <> '')` |
| `created_at` | `timestamptz` | `NOT NULL DEFAULT now()` |

Primary key `(user_id, symbol)`. Index `(user_id, created_at DESC)` for "newest first". Down: `DROP TABLE watchlist_items`.

### `refresh_tokens` (`000003_create_refresh_tokens`)

| Column | Type | Rule |
|---|---|---|
| `id` | `uuid` | Primary key, `DEFAULT gen_random_uuid()` |
| `user_id` | `uuid` | `NOT NULL REFERENCES users(id) ON DELETE CASCADE` |
| `family_id` | `uuid` | `NOT NULL`. A new family starts at each guest sign-in; rotations keep it |
| `token_hash` | `bytea` | `NOT NULL UNIQUE`, `CHECK (octet_length(token_hash) = 32)`: SHA-256 of the token. The token itself is never stored |
| `expires_at` | `timestamptz` | `NOT NULL` |
| `used_at` | `timestamptz` | Null until the token is rotated |
| `revoked_at` | `timestamptz` | Null until its family is revoked |
| `created_at` | `timestamptz` | `NOT NULL DEFAULT now()` |

Index `(family_id)`. The unique constraint indexes `token_hash`. Down: `DROP TABLE refresh_tokens`.

## Refresh token states

```
            issue (guest, or rotation)
                    │
                    ▼
                 active ──── expires_at passes ───▶ expired: 401 invalid_refresh_token
                    │
       refresh ─────┤──── logout, or reuse elsewhere in the family ───▶ revoked
                    ▼
                  used ──── presented again ───▶ whole family revoked: 401 refresh_token_reused
```

| Presented token is… | Result |
|---|---|
| unknown | `401 invalid_refresh_token`, nothing written |
| expired (`expires_at <= now`) | `401 invalid_refresh_token`, nothing written. Expiry is checked first, so an old used token is reported as expired rather than reused |
| used, or revoked | Family revoked (`revoked_at = now` where null), committed, then `401 refresh_token_reused` |
| active | `used_at = now`; a new row in the same family; new pair returned |

## Domain types (`auth/model.go`)

| Type | Fields | Notes |
|---|---|---|
| `User` | `ID string`, `CreatedAt time.Time` | |
| `RefreshToken` | `ID`, `UserID`, `FamilyID string`; `Hash []byte`; `ExpiresAt time.Time`; `UsedAt`, `RevokedAt *time.Time` | Mirrors the row |
| `TokenPair` | `AccessToken string`, `AccessTokenExpiresAt time.Time`, `RefreshToken string`, `RefreshTokenExpiresAt time.Time` | Returned by the service; the handler turns times into milliseconds |
| Errors | `ErrInvalidToken`, `ErrInvalidRefreshToken`, `ErrRefreshTokenReused` | Sentinels compared with `errors.Is` |

## Access token claims (not stored)

| Claim | Value |
|---|---|
| header `alg` | `HS256` |
| header `kid` | base64url of the first 8 bytes of SHA-256(key) (research R4) |
| `iss` | `sarwa-mini-trading` |
| `aud` | `["mini-trading-app"]` |
| `sub` | user UUID |
| `iat`, `nbf` | issue time |
| `exp` | `iat` + `ACCESS_TOKEN_TTL` (15 minutes) |
| `jti` | 16 random bytes, base64url |

No other claims and no personal data.
