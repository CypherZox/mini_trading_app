# Quickstart: Stream Connection

No backend is needed. Run from `mini-trading-fe/`.

```bash
npm test -- src/streaming src/stores src/auth src/runtime test/integration/session-stream
npm run check:api
npm run typecheck
npm run lint
npm test -- --runInBand
```

All must pass.
