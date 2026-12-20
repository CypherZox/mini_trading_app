# Contract: Session

Backend contract: [auth.openapi.yaml](../../../../specs/003-guest-auth/contracts/auth.openapi.yaml)

## `createSessionManager({ authApi, storage, now, renewalMarginMs? })`

| Operation | Audience | Meaning |
|---|---|---|
| `getAccessToken()` | HTTP and socket clients | A usable token, establishing the session if needed |
| `renewAccessToken(rejectedToken)` | HTTP and socket clients | See [003](../../003-http-client/contracts/http-client.md) |
| `getAccessGrant()`, `renewAccessGrant(rejectedToken)` | Socket client (008) | The same, with the time to renew the token |
| `onAccessTokenRenewed(listener)` | Socket client (008) | Private notice of each new token, whoever caused it |
| `ensureSession()` | Startup and retry | Never rejects; the outcome is in the status |
| `getStatus()`, `subscribe(listener)` | Hooks | Public state; the status object changes only when the state does |

## `createAuthApi({ transport })`

`signInGuest()` and `refresh(refreshToken)`. It uses the transport, not the API client, so a refused
refresh can't start another one.

## `createCredentialStorage({ storage })`

`read()`, `write(credentials)`, `clear()`. An unreadable record is the same as none. A failing
platform store rejects with an `AppError` of kind `storage`.

| Code | Operation |
|---|---|
| `credentials_read_failed` | `read` |
| `credentials_write_failed` | `write` |
| `credentials_clear_failed` | `clear` |

Adapters for `KeyValueStorage`: `createSecureStoreStorage` (native), `createMemoryStorage` (web, tests).
