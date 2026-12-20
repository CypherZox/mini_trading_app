# Contract: Environment

`createEnvironment(values)` in `src/config/environment.ts`. It never reads `process.env`.

| Variable | Result field | Accepted |
|---|---|---|
| `EXPO_PUBLIC_API_URL` | `apiUrl` | `http://`, `https://` |
| `EXPO_PUBLIC_WS_URL` | `wsUrl` | `ws://`, `wss://`; the complete endpoint, including its path |

Success returns a frozen object with trimmed values. Failure throws `EnvironmentError`, whose
`issues` list every problem as `{ variable, reason }`:

| Reason | Meaning |
|---|---|
| `missing` | Undefined, empty or only whitespace |
| `invalid_url` | Can't be parsed as an absolute URL |
| `unsupported_protocol` | Doesn't start with an accepted protocol |

The rejected value never appears in the error.

The caller (milestone 011) must write `process.env.EXPO_PUBLIC_API_URL` in full. Expo replaces that
exact text when bundling; destructuring and `process.env[name]` are not replaced.
