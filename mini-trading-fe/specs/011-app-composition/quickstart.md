# Quickstart: App Composition

Run from `mini-trading-fe/`. The tests need no backend.

```bash
npm test -- application platform
npm run check:api
npm run typecheck
npm run lint
npm test -- --runInBand
```

With the real backend: run `make run` in `backend-service/`, then `npx expo start --ios`. The backend
log shows one `POST /v1/auth/guest` on the first launch, and none after a restart.
