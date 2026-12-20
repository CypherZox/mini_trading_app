# Research: App Composition

## R1. Start in an effect

- **Decision**: create in `useState`, start in `useEffect`, stop in its cleanup.
- **Rationale**: React may render without mounting, StrictMode creates twice, and the web server never
  mounts. Only an effect runs exactly when the app is really there.

## R2. One function connects everything

- **Decision**: `createAppRuntime` replaces the planned pair of `create-app-dependencies` and runtime.
- **Rationale**: the second would only have passed on the first.

## R3. Storage per platform

- **Decision**: `platform-storage.ts` and `platform-storage.web.ts`. Metro picks one while building.
- **Rationale**: the web build then contains no SecureStore code, which an `if` would keep.

## R4. Environment variables

- Expo replaces the exact text `process.env.EXPO_PUBLIC_NAME`. Brackets or destructuring leave it
  undefined, so `createDeviceRuntime` writes both names in full.

## R5. Backend follow-up

- No CORS headers: an `OPTIONS` request gets 405, so a browser on another address is blocked.
- `/v1/stream` answers 403 to such a browser unless `ALLOWED_ORIGINS` has its address.
- No heartbeat on the stream.
