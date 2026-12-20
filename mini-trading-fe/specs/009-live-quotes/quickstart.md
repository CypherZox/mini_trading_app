# Quickstart: Live Quotes

No backend is needed. Run from `mini-trading-fe/`.

```bash
npm test -- src/streaming src/stores src/hooks/streaming src/domain/quotes
npm run check:api
npm run typecheck
npm run lint
npm test -- --runInBand
```

All must pass.
