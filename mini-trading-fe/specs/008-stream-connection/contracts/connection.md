# Contract: Stream Connection

Backend contract: [stream.asyncapi.yaml](../../../../specs/001-live-quotes/contracts/stream.asyncapi.yaml)

## `createConnectionManager({ auth, openSocket, store, scheduleTimeout, now, random })`

| Operation | Works in | Meaning |
|---|---|---|
| `start()` | `idle`, `error` | Connects |
| `suspend()` | All but `idle` | Closes and releases everything until `resume()` |
| `resume()` | `suspended` | Connects at once |
| `stop()` | Any | Closes, releases everything and returns to `idle` |
| `send(message)` | `ready` | Sends `subscribe` or `unsubscribe`. Returns false when not ready |
| `subscribe(listener)` | Any | `onReady`, `onDisconnected`, `onMessage`. Returns a function that unsubscribes |

In any other state an operation does nothing. Listeners receive `snapshot`, `quotes`, `unavailable`
and symbol errors. The manager handles the other messages itself.

## `createAppLifecycle({ appState, connection, focus })`

`start()` and `stop()`. `appState` is React Native's `AppState`, and `focus` is Query's `focusManager`.

| App state | Connection | Query |
|---|---|---|
| `background` | `suspend()` | Holds retries |
| `active`, after the background | `start()` or `resume()` | Reads old data again, and continues retries |
| `inactive` (iOS) and others | Unchanged | Unchanged |

## Connection state

| Field | Values |
|---|---|
| `connection` | `idle`, `connecting`, `authenticating`, `ready`, `reconnecting`, `suspended`, `error` |
| `upstream` | `unknown` unless ready, then `live`, `reconnecting` or `unavailable` |
| `error` | The latest problem or null. Cleared when ready, suspended or stopped |

| Error code | Kind | Connection afterwards |
|---|---|---|
| `connection_lost`, `connection_timeout` | `network`, `timeout` | `reconnecting` |
| `unauthorized`, `token_expired` | `authentication` | `reconnecting`, then `error` after a second in a row |
| `socket_unavailable` | `configuration` | `error` |
| `bad_request`, `invalid_message` | `protocol` | Unchanged |
| A session error | As raised | `reconnecting` |
