# Implementation Plan: App Composition

**Branch**: `011-app-composition` | **Date**: 2026-12-20 | **Spec**: [spec.md](./spec.md)

## Summary

One function that connects the services, one provider that runs them, and the last hook.

## Technical Context

**Language/Version**: TypeScript 6.0, strict

**Primary Dependencies**: already installed

**Storage**: SecureStore on phones, memory on the web

**Testing**: Jest 30 with the complete app, and a fake backend and device

**Target Platform**: iOS, Android, web

**Project Type**: Mobile app with web support

**Constraints**: no visual change; no backend change

## Constitution Check

| Principle | Status |
|---|---|
| I, XI | Pass: the runtime only connects and switches |
| II, III | Not affected |
| IV, V | Pass: the device is one parameter, and nothing is created at module level |
| VI | Pass: contexts carry no tokens |
| VII, VIII, IX | Pass: earlier services, unchanged |
| X, XII | Pass: tests first |

## Project Structure

```text
src/runtime/platform.ts                       Device features
src/runtime/create-app-runtime.ts             Connects every service
src/runtime/create-device-runtime.ts          With the real device and .env
src/storage/credentials/platform-storage*.ts  Storage per platform
src/providers/application-provider.tsx        Runs the services
src/hooks/session/use-session-status.ts       The last hook
test/integration/application.test.tsx         Scenarios IT-001 to IT-016
docs/data-layer.md                            How to use it
```

Details: [research.md](./research.md), [contract](./contracts/application.md).
