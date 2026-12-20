# Quickstart: Guest Authentication and Secure Storage

No backend or device is needed. Run from `mini-trading-fe/`.

```bash
npm test -- src/auth src/api/auth src/storage test/integration
npm run check:api
npm run typecheck
npm run lint
npm test -- --runInBand
```

All must pass. Real device storage is first exercised in milestone 011, when the app starts using it.
