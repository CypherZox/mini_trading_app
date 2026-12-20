import { act } from '@testing-library/react-native';
import type { PropsWithChildren } from 'react';

import type { Credentials } from '@/auth/session/credentials';
import { ApplicationProvider } from '@/providers/application-provider';
import { createAppRuntime, type AppRuntime } from '@/runtime/create-app-runtime';
import { createCredentialStorage } from '@/storage/credentials/credential-storage';
import { createMemoryStorage } from '@/storage/credentials/memory-storage';
import { createFakeAppState } from '@test/fakes/fake-app-state';
import { createFakeBackend } from '@test/fakes/fake-backend';
import { createFakeSockets } from '@test/fakes/fake-sockets';
import { createManualFrames } from '@test/fakes/manual-frames';
import { createManualTimer } from '@test/fakes/manual-timer';
import { settlePromises } from '@test/helpers/settle';

const runtimes: AppRuntime[] = [];

afterEach(() => {
  // Query keeps unused data for five minutes, and its timers would keep Jest waiting.
  for (const { queryClient } of runtimes.splice(0)) queryClient.clear();
});

/** The complete app. Only the backend and the device are fake. */
export function createTestApplication() {
  const timer = createManualTimer();
  const frames = createManualFrames();
  const sockets = createFakeSockets();
  const appState = createFakeAppState();
  const backend = createFakeBackend(timer.now);
  const memory = createMemoryStorage();
  const getItem = jest.fn(memory.getItem);
  const focus = { setFocused: jest.fn() };

  function createRuntime(): AppRuntime {
    const runtime = createAppRuntime({
      environment: { apiUrl: 'https://api.test', wsUrl: 'wss://api.test/v1/stream' },
      platform: {
        fetch: backend.fetch,
        createSocket: sockets.createSocket,
        credentialStorage: { ...memory, getItem },
        scheduleTimeout: timer.scheduleTimeout,
        scheduleFrame: frames.scheduleFrame,
        now: timer.now,
        random: () => 1,
        appState: appState.appState,
        focus,
      },
    });
    runtimes.push(runtime);
    return runtime;
  }

  const wrapWith = (create: () => AppRuntime) =>
    function Wrapper({ children }: PropsWithChildren) {
      return <ApplicationProvider createRuntime={create}>{children}</ApplicationProvider>;
    };

  return {
    createRuntime,
    wrapper: wrapWith(createRuntime),
    /** For a test that also needs the services themselves. */
    wrapPrepared: (runtime: AppRuntime) => wrapWith(() => runtime),
    backend,
    sockets,
    timer,
    frames,
    appState,
    focus,
    storageReads: () => getItem.mock.calls.length,
    /** Saves a session on the device, as an earlier launch would have. */
    save: (credentials: Credentials) =>
      createCredentialStorage({ storage: memory }).write(credentials),
    becomeReady: () =>
      act(async () => {
        await settlePromises();
        sockets.latest().open();
        sockets.latest().receive({ type: 'ready' });
        await settlePromises();
      }),
    deliver: (message: unknown) =>
      act(async () => {
        sockets.latest().receive(message);
        frames.runFrame();
      }),
    /** Messages on the latest socket, without authentication. */
    subscriptions: () =>
      sockets.latest().sent.filter((message) => (message as { type: string }).type !== 'auth'),
    leftovers: () => ({
      sockets: sockets.openCount(),
      listeners: appState.listenerCount(),
      timers: timer.pendingCount(),
      frames: frames.pendingCount(),
    }),
  };
}
