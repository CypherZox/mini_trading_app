# Contract: Instruments

## Hooks

Each returns TanStack Query's own result. `data` is undefined until the first success.

| Hook | `data` |
|---|---|
| `useInstruments()` | `InstrumentList`: `items`, `mostActiveAsOf`, `warnings` |
| `useInstrumentSymbols()` | `InstrumentSymbol[]` in backend order |
| `useInstrument(symbol)` | `Instrument`, or null when the list doesn't contain it |

## Response handling

| Received | Result |
|---|---|
| A missing or wrongly typed field, an invalid symbol, an unknown section | `AppError` of kind `decoding` |
| An unknown warning | Left out |
| An unknown extra field | Left out |

## Provider

`FeatureApiContext` supplies `{ instruments }`. Later milestones add their own API to it.
Outside it, hooks throw `<hook> must be used inside ApplicationProvider`.
