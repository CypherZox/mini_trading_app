import { focusManager } from '@tanstack/react-query';
import { AppState } from 'react-native';

import type { FetchFunction } from '@/api/http/http-transport';
import { unixMilliseconds } from '@/domain/time';
import type { AppStateSource, FocusTarget } from '@/runtime/lifecycle/app-lifecycle';
import type { Clock } from '@/shared/scheduling/clock';
import type { ScheduleFrame } from '@/shared/scheduling/frame';
import type { ScheduleTimeout } from '@/shared/scheduling/timeout';
import type { KeyValueStorage } from '@/storage/credentials/credential-storage';
import { createPlatformStorage } from '@/storage/credentials/platform-storage';
import type { PlatformSocket } from '@/streaming/connection/socket-transport';

/** Everything the services use from the device. Tests replace it as a whole. */
export interface Platform {
  readonly fetch: FetchFunction;
  readonly createSocket: (url: string) => PlatformSocket;
  readonly credentialStorage: KeyValueStorage;
  readonly scheduleTimeout: ScheduleTimeout;
  readonly scheduleFrame: ScheduleFrame;
  readonly now: Clock;
  /** From 0 to 1. */
  readonly random: () => number;
  readonly appState: AppStateSource;
  readonly focus: FocusTarget;
}

/** Globals are read when called, because the web server has no WebSocket or animation frames. */
export function createPlatform(): Platform {
  return {
    fetch: (url, init) => fetch(url, init),
    createSocket: (url) => new WebSocket(url),
    credentialStorage: createPlatformStorage(),
    scheduleTimeout(callback, delayMs) {
      const timer = setTimeout(callback, delayMs);
      return () => clearTimeout(timer);
    },
    scheduleFrame(callback) {
      const frame = requestAnimationFrame(() => callback());
      return () => cancelAnimationFrame(frame);
    },
    now: () => unixMilliseconds(Date.now()),
    random: () => Math.random(),
    appState: AppState,
    focus: focusManager,
  };
}
