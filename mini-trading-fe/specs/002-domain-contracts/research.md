# Research: Backend Contracts and Domain

## R1. Generator on TypeScript 6

- **Decision**: `openapi-typescript` 7.13, with an npm `overrides` entry that gives it the
  project's TypeScript.
- **Rationale**: its peer range is `^5.x`, so npm refuses to install it beside TypeScript 6. Its
  output on 6.0.3 was checked for all four contracts. The override applies to this one package.
- **Alternatives rejected**: `--legacy-peer-deps`, which hides every other conflict; downgrading
  TypeScript, which leaves the Expo SDK 58 version.
- **Remove it** when the package accepts TypeScript 6.

## R2. One script for generating and checking

- **Decision**: `scripts/generate-api.mjs`, with `--check` comparing in memory.
- **Rationale**: both modes share the same output, and a check never touches the working tree.
- Generated files are committed, so app builds don't need `../specs`.

## R3. Branded types

- **Decision**: brand `InstrumentSymbol`, `UnixSeconds` and `UnixMilliseconds`.
- **Rationale**: TypeScript compares structure, so two aliases of `number` are interchangeable.
  Brands exist only at compile time and cost nothing at runtime.
- `InstrumentSymbol` avoids hiding JavaScript's built-in `Symbol`.

## R4. Invalid symbols return null

- **Decision**: `normalizeSymbol` returns `InstrumentSymbol | null`.
- **Rationale**: bad input is expected, and the type makes callers handle it.

## R5. Enforcing pure domain code

- **Decision**: lint rules. Domain files may import only `./` and `@/domain/`, and may not use the
  clock, timers, randomness or network globals. Only `src/api/` may import generated types.
- **Rationale**: an allow list also blocks libraries added later, which a list of banned names
  would miss.

## R6. Flattening doesn't depend on page order

- **Decision**: `flattenBars` sorts copies of the pages by window start.
- **Rationale**: the caller doesn't have to know which way the pagination library appends pages.

## Contract notes

- `requestId` is required in the bars error schema and optional in the other three.
- The instruments error schema declares `code` as any string, with no list of values.
- `1Min` was added after the plan was written. It is included because the contract returns it.
