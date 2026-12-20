# Implementation Plan: Guest Authentication and Secure Storage

**Branch**: `004-guest-session` | **Date**: 2026-12-20 | **Spec**: [spec.md](./spec.md)

## Summary

An auth API, a credential store with two adapters, and a session manager that shares one operation
between all callers and implements the HTTP client's `AccessTokenProvider`.

## Technical Context

**Language/Version**: TypeScript 6.0, strict

**Primary Dependencies**: `expo-secure-store` 58 (already installed)

**Storage**: SecureStore on iOS and Android; memory on web

**Testing**: Jest 30 with fake auth, storage and clock, plus integration with the HTTP client

**Target Platform**: iOS, Android, web

**Project Type**: Mobile app with web support

**Constraints**: credentials stay private; no timers; no automatic retries

## Constitution Check

| Principle | Status |
|---|---|
| I | Pass: endpoints, persistence and session decisions are separate |
| II, III | Pass: identity and expiry come from the backend; tokens are opaque |
| IV, V | Pass: clock, storage and API are parameters; state lives inside the factory |
| VI | Pass: credentials stay in the auth module; the status has none |
| VII | Pass: the API and storage decode and validate only |
| VIII | Pass: no retries; one bounded sign-in after a refused refresh |
| IX | Not applicable |
| X, XI, XII | Pass: tests first, no added library |

## Project Structure

```text
src/api/auth/auth-api.ts                        createAuthApi
src/auth/session/credentials.ts                 Credentials, parseCredentials
src/auth/session/session-manager.ts             createSessionManager
src/storage/credentials/credential-storage.ts   createCredentialStorage, KeyValueStorage
src/storage/credentials/memory-storage.ts       createMemoryStorage
src/storage/credentials/secure-store-storage.ts createSecureStoreStorage
src/shared/validation/is-record.ts              Moved from the HTTP client
src/shared/scheduling/clock.ts                  Clock type
test/integration/session-http.test.ts           Session with the real HTTP client
```

Details: [research.md](./research.md), [contract](./contracts/session.md).
