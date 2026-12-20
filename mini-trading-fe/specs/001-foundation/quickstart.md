# Quickstart: Project Foundation

No backend, simulator or `.env` file is needed. Run from `mini-trading-fe/`.

```bash
npm ci
npm run typecheck
npm run lint
npm test -- --runInBand
```

All must pass. To confirm that the checks catch faults, try each of these and then undo it:

| Change | Expected failure |
|---|---|
| Remove `noUncheckedIndexedAccess` from `tsconfig.json` | `typecheck`: unused `@ts-expect-error` in `test/harness.test.tsx` |
| Add `export const x: any = 1;` to a file in `src/` or `test/` | `lint`: `no-explicit-any` |
| Call `fetch('https://example.com')` in a test | `test`: "Real network access is blocked in tests" |
