import { focusManager, QueryObserver } from '@tanstack/react-query';
import { AppState } from 'react-native';

import { createAppLifecycle, type AppStateSource } from '@/runtime/lifecycle/app-lifecycle';
import { unixMilliseconds } from '@/domain/time';
import { AppError } from '@/shared/errors/app-error';
import { createConnectionStore } from '@/stores/connection/connection-store';
import { createConnectionManager } from '@/streaming/connection/connection-manager';
import { createFakeAppState } from '@test/fakes/fake-app-state';
import { createFakeSockets } from '@test/fakes/fake-sockets';
import { createManualTimer } from '@test/fakes/manual-timer';
import { createTestQueryClient } from '@test/helpers/query';
import { settlePromises } from '@test/helpers/settle';

/** The lifecycle with the real connection manager and Query's real focus manager. */
function setUp(initialState: 'active' | 'background' = 'active') {
  const fakeAppState = createFakeAppState(initialState);
  const fakeSockets = createFakeSockets();
  const timer = createManualTimer();
  const store = createConnectionStore();
  const getAccessGrant = jest.fn(async () => ({
    accessToken: 'token',
    renewAt: unixMilliseconds(870_000),
  }));
  const connection = createConnectionManager({
    auth: { getAccessGrant, renewAccessGrant: getAccessGrant, onAccessTokenRenewed: () => () => {} },
    openSocket: fakeSockets.openSocket,
    store,
    scheduleTimeout: timer.scheduleTimeout,
    now: timer.now,
    random: () => 1,
  });
  const lifecycle = createAppLifecycle({
    appState: fakeAppState.appState,
    connection,
    focus: focusManager,
  });
  return {
    ...fakeAppState,
    ...fakeSockets,
    timer,
    lifecycle,
    getAccessGrant,
    status: () => store.getState().connection,
    async start() {
      lifecycle.start();
      await settlePromises();
    },
  };
}

afterEach(() => focusManager.setFocused(undefined));

describe('createAppLifecycle', () => {
  it('accepts the platform AppState', () => {
    const platform: AppStateSource = AppState;
    expect(platform.addEventListener).toBeDefined();
  });

  it('does nothing until it is started', async () => {
    const { listenerCount, getAccessGrant } = setUp();
    await settlePromises();
    expect(listenerCount()).toBe(0);
    expect(getAccessGrant).not.toHaveBeenCalled();
  });

  it('connects once, even when started twice', async () => {
    const { start, sockets, listenerCount } = setUp();
    await start();
    await start();
    expect(sockets).toHaveLength(1);
    expect(listenerCount()).toBe(1);
  });

  it('closes the connection in the background and opens one on return', async () => {
    const { start, become, status, openCount, sockets, timer } = setUp();
    await start();

    become('inactive');
    become('background');
    expect(status()).toBe('suspended');
    expect(openCount()).toBe(0);
    expect(timer.pendingCount()).toBe(0);

    become('inactive');
    expect(status()).toBe('suspended');
    become('active');
    await settlePromises();
    expect(sockets).toHaveLength(2);
    expect(openCount()).toBe(1);
  });

  it('keeps the connection through a short interruption on iOS', async () => {
    const { start, become, sockets, openCount } = setUp();
    await start();
    become('inactive');
    expect(openCount()).toBe(1);
    become('active');
    await settlePromises();
    expect(sockets).toHaveLength(1);
  });

  it('waits for the foreground when the app is launched in the background', async () => {
    const { start, become, getAccessGrant, sockets } = setUp('background');
    await start();
    expect(getAccessGrant).not.toHaveBeenCalled();
    expect(focusManager.isFocused()).toBe(false);

    become('active');
    await settlePromises();
    expect(sockets).toHaveLength(1);
    expect(focusManager.isFocused()).toBe(true);
  });

  it('releases everything when stopped, and can start again', async () => {
    const { start, become, lifecycle, status, listenerCount, sockets } = setUp();
    await start();
    become('background');

    lifecycle.stop();
    lifecycle.stop();
    expect(status()).toBe('idle');
    expect(listenerCount()).toBe(0);
    expect(focusManager.isFocused()).toBe(true);

    become('active');
    await start();
    expect(sockets).toHaveLength(2);
    expect(listenerCount()).toBe(1);
  });
});

describe('Query and the app lifecycle', () => {
  async function setUpQuery(staleTime: number) {
    const harness = setUp();
    const queryClient = createTestQueryClient();
    queryClient.mount();
    await harness.start();
    const queryFn = jest.fn(async () => 'items');
    const leave = new QueryObserver(queryClient, {
      queryKey: ['items'],
      queryFn,
      staleTime,
    }).subscribe(() => {});
    await settlePromises();
    const cleanUp = () => {
      leave();
      queryClient.unmount();
      harness.lifecycle.stop();
    };
    return { ...harness, queryClient, queryFn, cleanUp };
  }

  it.each([
    ['reloads old data', 0, 2],
    ['keeps fresh data', 30_000, 1],
  ])('%s on return', async (_case, staleTime, expectedCalls) => {
    const { become, queryFn, cleanUp } = await setUpQuery(staleTime);
    become('background');
    await settlePromises();
    expect(queryFn).toHaveBeenCalledTimes(1);

    become('active');
    await settlePromises();

    expect(queryFn).toHaveBeenCalledTimes(expectedCalls);
    cleanUp();
  });

  it('holds a retry until the app returns', async () => {
    const { become, queryFn, queryClient, cleanUp } = await setUpQuery(30_000);
    const offline = new AppError({ kind: 'network', code: 'network_failure', message: 'Offline' });
    become('background');
    queryFn.mockRejectedValueOnce(offline);
    const reload = queryClient.refetchQueries({ queryKey: ['items'] });
    await settlePromises();
    expect(queryFn).toHaveBeenCalledTimes(2);

    become('active');
    await reload;

    expect(queryFn).toHaveBeenCalledTimes(3);
    cleanUp();
  });
});
