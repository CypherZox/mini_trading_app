# Implementation Plan: Shared HTTP Client

**Branch**: `003-http-client` | **Date**: 2026-12-20 | **Spec**: [spec.md](./spec.md)

## Summary

Two factories: a transport that makes one call and normalizes every failure, and an API client that
adds authorization and recovers once. Both are tested with fakes only.

## Technical Context

**Language/Version**: TypeScript 6.0, strict

**Primary Dependencies**: none added; the platform's `fetch` is injected

**Storage**: N/A

**Testing**: Jest 30, with a fake `fetch`, a manual timer and a fake token provider

**Target Platform**: iOS, Android, web

**Project Type**: Mobile app with web support

**Performance Goals**: N/A

**Constraints**: no endpoint knowledge, no retries, no credentials in errors

## Constitution Check

| Principle | Status |
|---|---|
| I | Pass: transport and authorization are separate |
| II, III | Pass: no business logic |
| IV, V | Pass: `fetch`, timer and tokens are parameters; no instances |
| VI | Pass: the client holds no state or credentials |
| VII | Pass: decoders are supplied by adapters |
| VIII | Pass: established here |
| IX | Not applicable |
| X, XI, XII | Pass: tests first, no added library |

## Project Structure

```text
src/shared/errors/app-error.ts         AppError
src/shared/scheduling/timeout.ts       ScheduleTimeout type
src/api/http/http-transport.ts         createHttpTransport, decodeEmpty
src/api/http/http-error.ts             Reads a failed response into an AppError
src/api/http/cancellation.ts           waitUnlessCancelled, shared by both factories
src/api/http/api-client.ts             createApiClient, AccessTokenProvider
src/config/environment.ts              EnvironmentError now extends AppError
test/fakes/                            fake fetch, manual timer
test/helpers/                          deferred promise, error capture
```

Details: [research.md](./research.md), [contract](./contracts/http-client.md). The error and request
models are in the contract, so there is no separate `data-model.md`.
