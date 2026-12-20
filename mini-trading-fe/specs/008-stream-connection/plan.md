# Implementation Plan: Stream Connection

**Branch**: `008-stream-connection` | **Date**: 2026-12-20 | **Spec**: [spec.md](./spec.md)

## Summary

A message codec, a reconnect policy, a small state store and a manager that owns one socket at a time.

## Technical Context

**Language/Version**: TypeScript 6.0, strict

**Primary Dependencies**: `zustand` 5.1 (already installed)

**Storage**: none

**Testing**: Jest 30 with a fake socket and a manual timer

**Target Platform**: iOS, Android, web

**Project Type**: Mobile app with web support

**Constraints**: no React in `src/streaming`, no socket library

## Constitution Check

| Principle | Status |
|---|---|
| I, XI | Pass: each module has one job; the store only holds state |
| II, III | Pass: no business rules |
| IV, V | Pass: everything is injected; nothing starts in a factory |
| VI | Pass: one of the two planned Zustand stores |
| VII | Pass: prepares live updates without touching them |
| VIII | Pass: bounded recovery; tokens stay private |
| IX | Pass: suspend, resume and stop release everything |
| X, XII | Pass: tests first |

## Project Structure

```text
src/streaming/protocol/messages.ts                 Message types and encoding
src/streaming/protocol/decode-server-message.ts    Validation
src/streaming/connection/socket-transport.ts       Platform WebSocket behind an interface
src/streaming/connection/reconnect-delay.ts        Waits between attempts
src/streaming/connection/connection-manager.ts     Lifecycle and authentication
src/stores/connection/connection-store.ts          Observable state
src/runtime/lifecycle/app-lifecycle.ts             Background and foreground
src/auth/session/session-manager.ts                Access grants and renewal notices
test/fakes/fake-sockets.ts                         Controllable sockets
```

Details: [research.md](./research.md), [contract](./contracts/connection.md).
