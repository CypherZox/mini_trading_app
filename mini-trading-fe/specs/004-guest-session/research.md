# Research: Guest Authentication and Secure Storage

## R1. Removing the record marks the refresh token as consumed

- **Decision**: delete the saved record before sending the refresh token; save the new pair after.
- **Rationale**: a separate "consumed" flag would lead to the same next step, signing in. Deleting
  leaves nothing that could be reused by mistake.

## R2. What each refresh failure means

| Outcome | Was the token used? | Next |
|---|---|---|
| `invalid_refresh_token`, `refresh_token_reused` | It is no longer valid | Sign in, in the same operation |
| 429 | No: the limiter runs before the handler | Keep it in memory, and wait for `Retry-After` |
| Network, timeout, decoding, 5xx, anything else | Unknown | Surface the error; the next attempt signs in |

## R3. Storage failures

- **Decision**: surface the failure once, and leave a state from which the next attempt can succeed.

| Failure | Next attempt |
|---|---|
| Reading | Signs in, without reading again |
| Removing the record before a refresh | Signs in. The refresh token was never sent |
| Saving after sign-in or refresh | Uses the pair held in memory |

- **Rationale**: a permanently broken store would otherwise lock the user out. Saving can't leave
  an old refresh token behind, because it was removed first.

## R4. Keychain accessibility

- **Decision**: `AFTER_FIRST_UNLOCK_THIS_DEVICE_ONLY`.
- **Rationale**: "this device only" stops a backup from copying the refresh token to a second
  device. Both would use it, and the backend would revoke the session. "After first unlock" lets
  iOS start the app while the phone is locked; the default would fail the read.
- On Android, the Expo config plugin already excludes SecureStore from Auto Backup.

## R5. SecureStore facts (SDK 58 documentation)

- It supports Android and iOS only, so web needs another adapter.
- iOS can keep entries after the app is uninstalled. A reinstalled app may restore an old session,
  which the expiry and refusal rules already handle.
- Some older iOS versions refused values above about 2048 bytes. The record is far smaller.

## R6. Expiry is checked on demand

- **Decision**: no renewal timer here.
- **Rationale**: timers stop while the app is suspended. The socket, which needs renewal while idle,
  gets its own in milestone 008.

## Known limitation

Expiry compares the backend's timestamps with the device clock. If that clock is more than about 15
minutes ahead, every new token looks expired, and each request causes a refresh, up to the rate
limit. A clock that is behind is handled by the normal `401` recovery.

The fix is to count the token's lifetime from when the device received it. The lifetime is already
in the access token (`exp` minus `iat`), but FR-004 keeps tokens opaque to the app. The alternative
is for the backend to return the lifetime beside the token. Neither is done in this milestone.
