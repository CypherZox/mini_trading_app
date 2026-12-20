# Contract: HTTP Client

## `createHttpTransport({ fetch, baseUrl, scheduleTimeout, timeoutMs? })`

`send(request)` makes one network call and never retries. Only the auth API uses it directly.

## `createApiClient({ transport, accessTokens, scheduleTimeout, timeoutMs? })`

`request(request)` adds authorization and recovers once from `401 unauthorized`. Waiting for a token uses the same time limit as the transport. When that limit passes, only this caller stops waiting; shared token work continues. `accessTokens` is:

| Operation | Meaning |
|---|---|
| `getAccessToken()` | A usable token |
| `renewAccessToken(rejectedToken)` | A token other than the rejected one. If it was already replaced, return the current one without renewing again |

## Request

| Field | Notes |
|---|---|
| `method` | `GET`, `POST`, `PUT`, `DELETE` |
| `path` | Starts with `/`; the caller encodes its segments |
| `query` | Optional; undefined values are left out |
| `body` | Optional; sent as JSON |
| `signal` | Optional `AbortSignal` |
| `decode` | Turns the parsed body into the result, or throws. An empty body is `undefined`. Use `decodeEmpty` when no content is expected |

## `AppError`

Fields that are unknown are null.

| `kind` | `code` | Raised when |
|---|---|---|
| `http` | The backend's code, or `unrecognized_response` | The status isn't a success |
| `network` | `network_failure` | No complete response arrived |
| `timeout` | `request_timeout` | The time limit passed |
| `cancelled` | `request_cancelled` | The caller cancelled |
| `request` | `invalid_request` | The request could not be constructed |
| `decoding` | `invalid_response` | A success response couldn't be decoded |
| `configuration` | `invalid_environment` | `EnvironmentError`, milestone 001 |
| `authentication`, `storage`, `protocol` | | Reserved for milestones 004 and 008 |
