# Contract: Application

| Piece | Rule |
|---|---|
| `createAppRuntime({ environment, platform })` | Creates every service. Has no effect outside itself |
| `runtime.start()`, `runtime.stop()` | Can be repeated, in turn |
| `<ApplicationProvider createRuntime>` | Creates one runtime, starts it after mounting, and stops it when unmounting |
| `useSessionStatus()` | `{ state: 'idle' \| 'loading' \| 'success' }` or `{ state: 'error', error }` |

Hooks and their results: [docs/data-layer.md](../../../docs/data-layer.md).
