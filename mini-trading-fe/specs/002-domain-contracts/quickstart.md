# Quickstart: Backend Contracts and Domain

No backend is needed. Run from `mini-trading-fe/`.

```bash
npm ci
npm run check:api
npm run typecheck
npm run lint
npm test -- --runInBand
```

All must pass. After a backend contract changes, run `npm run gen:api` and commit the result.

| Change (undo it afterwards) | Expected failure |
|---|---|
| Edit a file in `src/api/generated/` | `check:api` names the file |
| Import `react`, or use `Date`, in a file in `src/domain/` | `lint` |
| Import a generated type outside `src/api/` | `lint` |
