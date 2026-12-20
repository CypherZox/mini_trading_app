import { unixMilliseconds } from '@/domain/time';
import { AppError } from '@/shared/errors/app-error';
import { createConnectionStore, type ConnectionState } from '@/stores/connection/connection-store';
import {
  createConnectionManager,
  type AccessGrant,
} from '@/streaming/connection/connection-manager';
import { createFakeSockets } from '@test/fakes/fake-sockets';
import { createManualTimer } from '@test/fakes/manual-timer';
import { createLiveQuote, symbol } from '@test/fixtures/domain';
import { createDeferred } from '@test/helpers/deferred';
import { settlePromises } from '@test/helpers/settle';

const RENEW_AT = 870_000;
const grantOf = (accessToken: string, renewAt = RENEW_AT): AccessGrant => ({
  accessToken,
  renewAt: unixMilliseconds(renewAt),
});
const auth = (token: string) => ({ type: 'auth', token });
const refusal = (code: string) => ({ type: 'error', code, message: 'Sign in again.' });
const subscription = { type: 'subscribe', symbols: [symbol('AAPL')] } as const;

function setUp() {
  const timer = createManualTimer();
  const fake = createFakeSockets();
  const store = createConnectionStore();
  let announce: ((grant: AccessGrant) => void) | null = null;
  const session = {
    getAccessGrant: jest.fn(async () => grantOf('first')),
    renewAccessGrant: jest.fn(async (_rejectedToken: string) => grantOf('renewed')),
    onAccessTokenRenewed: jest.fn((listener: (grant: AccessGrant) => void) => {
      announce = listener;
      return () => {
        announce = null;
      };
    }),
  };
  const openSocket = jest.fn(fake.openSocket);
  const manager = createConnectionManager({
    auth: session,
    openSocket,
    store,
    scheduleTimeout: timer.scheduleTimeout,
    now: timer.now,
    random: () => 1,
  });
  const listener = { onReady: jest.fn(), onDisconnected: jest.fn(), onMessage: jest.fn() };
  manager.subscribe(listener);

  return {
    ...fake,
    timer,
    store,
    session,
    openSocket,
    manager,
    listener,
    connection: () => store.getState().connection,
    announce: (grant: AccessGrant) => announce?.(grant),
    isListening: () => announce !== null,
    async start() {
      manager.start();
      await settlePromises();
    },
    async becomeReady() {
      fake.latest().open();
      fake.latest().receive({ type: 'ready' });
      await settlePromises();
    },
    async wait(durationMs: number) {
      timer.advanceBy(durationMs);
      await settlePromises();
    },
  };
}

async function setUpReady() {
  const harness = setUp();
  await harness.start();
  await harness.becomeReady();
  return harness;
}

describe('connecting', () => {
  it('does nothing until it is started', async () => {
    const { session, sockets, store, timer } = setUp();
    await settlePromises();
    expect(session.onAccessTokenRenewed).not.toHaveBeenCalled();
    expect(session.getAccessGrant).not.toHaveBeenCalled();
    expect(sockets).toHaveLength(0);
    expect(timer.pendingCount()).toBe(0);
    expect(store.getState()).toEqual({ connection: 'idle', upstream: 'unknown', error: null });
  });

  it('goes through each state and authenticates first', async () => {
    const { start, latest, store, sockets, manager, listener } = setUp();
    const states: ConnectionState['connection'][] = [];
    store.subscribe(({ connection }) => states.push(connection));

    await start();
    manager.start();
    await settlePromises();
    expect(sockets).toHaveLength(1);
    expect(latest().sent).toEqual([]);
    expect(manager.send(subscription)).toBe(false);

    latest().open();
    expect(latest().sent).toEqual([auth('first')]);
    expect(manager.send(subscription)).toBe(false);
    expect(listener.onReady).not.toHaveBeenCalled();

    latest().receive({ type: 'ready' });
    expect(listener.onReady).toHaveBeenCalledTimes(1);
    expect(manager.send(subscription)).toBe(true);
    expect(latest().sent).toEqual([auth('first'), subscription]);
    expect(states).toEqual(['connecting', 'authenticating', 'ready']);
    expect(store.getState().upstream).toBe('live');
  });

  it('lets a listener send as soon as it is ready', async () => {
    const { start, becomeReady, latest, manager, listener } = setUp();
    listener.onReady.mockImplementation(() => manager.send(subscription));
    await start();
    await becomeReady();
    expect(latest().sent).toEqual([auth('first'), subscription]);
  });

  it('reports a socket that cannot be created, and can be started again', async () => {
    const { openSocket, start, store, timer, sockets } = setUp();
    openSocket.mockImplementationOnce(() => {
      throw new Error('wss://user:secret@host');
    });

    await start();
    expect(store.getState()).toMatchObject({
      connection: 'error',
      error: { kind: 'configuration', code: 'socket_unavailable' },
    });
    expect(store.getState().error?.cause).toBeUndefined();
    expect(timer.pendingCount()).toBe(0);

    await start();
    expect(sockets).toHaveLength(1);
  });
});

describe('staying authenticated', () => {
  it('renews on the same socket, without waiting for another ready', async () => {
    const { session, wait, latest, sockets, connection, manager, listener } = await setUpReady();
    session.getAccessGrant.mockResolvedValue(grantOf('second', 2 * RENEW_AT));

    await wait(RENEW_AT - 1);
    expect(latest().sent).toHaveLength(1);
    await wait(1);

    expect(latest().sent).toEqual([auth('first'), auth('second')]);
    expect(connection()).toBe('ready');
    expect(manager.send(subscription)).toBe(true);

    session.getAccessGrant.mockResolvedValue(grantOf('third', 3 * RENEW_AT));
    await wait(RENEW_AT);
    expect(latest().sent.at(-1)).toEqual(auth('third'));
    expect(sockets).toHaveLength(1);
    expect(listener.onDisconnected).not.toHaveBeenCalled();
  });

  it('sends a token renewed elsewhere once, and renews by its new time', async () => {
    const { announce, latest, wait, session, timer } = await setUpReady();

    announce(grantOf('second', 2 * RENEW_AT));
    announce(grantOf('second', 2 * RENEW_AT));

    expect(latest().sent).toEqual([auth('first'), auth('second')]);
    expect(timer.pendingCount()).toBe(1);
    await wait(RENEW_AT);
    expect(session.getAccessGrant).toHaveBeenCalledTimes(1);
  });

  it('sends only the newest token when it changes while opening', async () => {
    const { start, announce, latest } = setUp();
    await start();
    announce(grantOf('second'));
    expect(latest().sent).toEqual([]);

    latest().open();

    expect(latest().sent).toEqual([auth('second')]);
  });

  it('holds a token that changes while authenticating until ready', async () => {
    const { start, announce, latest } = setUp();
    await start();
    latest().open();
    announce(grantOf('second'));
    expect(latest().sent).toEqual([auth('first')]);

    latest().receive({ type: 'ready' });

    expect(latest().sent).toEqual([auth('first'), auth('second')]);
  });

  it('waits at least a second when a token is already due', async () => {
    const { start, becomeReady, session, wait } = setUp();
    session.getAccessGrant.mockResolvedValue(grantOf('first', 0));
    await start();
    await becomeReady();

    await wait(999);
    expect(session.getAccessGrant).toHaveBeenCalledTimes(1);
    await wait(1);
    expect(session.getAccessGrant).toHaveBeenCalledTimes(2);
  });

  it('keeps the socket when a renewal fails, and recovers when it expires', async () => {
    const { session, wait, connection, latest, store, sockets } = await setUpReady();
    session.getAccessGrant.mockRejectedValueOnce(
      new AppError({ kind: 'network', code: 'network_failure', message: 'Offline' }),
    );
    await wait(RENEW_AT);
    expect(connection()).toBe('ready');

    latest().receive(refusal('token_expired'));
    expect(store.getState()).toMatchObject({
      connection: 'reconnecting',
      error: { kind: 'authentication', code: 'token_expired' },
    });
    await wait(1000);

    expect(session.renewAccessGrant).toHaveBeenCalledWith('first');
    expect(sockets).toHaveLength(2);
    latest().open();
    expect(latest().sent).toEqual([auth('renewed')]);
  });
});

describe('recovering', () => {
  it('schedules one reconnect after an unexpected close', async () => {
    const { latest, sockets, listener, store, timer, wait, becomeReady } = await setUpReady();

    latest().drop();
    latest().drop();

    expect(store.getState()).toMatchObject({
      connection: 'reconnecting',
      upstream: 'unknown',
      error: { kind: 'network', code: 'connection_lost' },
    });
    expect(listener.onDisconnected).toHaveBeenCalledTimes(1);
    expect(timer.pendingCount()).toBe(1);

    await wait(1000);
    expect(sockets).toHaveLength(2);
    await becomeReady();
    expect(store.getState()).toEqual({ connection: 'ready', upstream: 'live', error: null });
    expect(listener.onReady).toHaveBeenCalledTimes(2);
  });

  it('waits longer after each failure, and starts over after a success', async () => {
    const { start, latest, sockets, wait, becomeReady, listener } = setUp();
    await start();
    for (const delay of [1000, 2000, 4000]) {
      latest().drop();
      const count = sockets.length;
      await wait(delay - 1);
      expect(sockets).toHaveLength(count);
      await wait(1);
      expect(sockets).toHaveLength(count + 1);
    }
    expect(listener.onDisconnected).not.toHaveBeenCalled();

    await becomeReady();
    latest().drop();
    await wait(1000);
    expect(sockets).toHaveLength(5);
  });

  it.each([
    ['never opens', false],
    ['opens but never becomes ready', true],
  ])('gives up after 10 seconds on a socket that %s', async (_case, opens) => {
    const { start, latest, store, wait, openCount } = setUp();
    await start();
    if (opens) latest().open();

    await wait(9999);
    expect(openCount()).toBe(1);
    await wait(1);

    expect(store.getState()).toMatchObject({
      connection: 'reconnecting',
      error: { kind: 'timeout', code: 'connection_timeout' },
    });
    expect(openCount()).toBe(0);
  });

  it('ignores everything from a replaced socket', async () => {
    const { latest, wait, becomeReady, store, sockets, listener, timer } = await setUpReady();
    const old = latest();
    old.drop();
    await wait(1000);
    await becomeReady();
    const before = store.getState();
    const pending = timer.pendingCount();

    old.open();
    old.receive({ type: 'ready' });
    old.receive({ type: 'quotes', data: [createLiveQuote()] });
    old.receive(refusal('unauthorized'));
    old.drop();

    expect(store.getState()).toBe(before);
    expect(timer.pendingCount()).toBe(pending);
    expect(listener.onMessage).not.toHaveBeenCalled();
    expect(old.sent).toHaveLength(1);
    expect(sockets).toHaveLength(2);
  });

  it('stops after two refusals in a row', async () => {
    const { start, latest, wait, store, sockets, timer, session, openCount } = setUp();
    await start();
    latest().open();
    latest().receive(refusal('unauthorized'));
    await wait(1000);
    expect(session.renewAccessGrant.mock.calls).toEqual([['first']]);
    latest().open();
    latest().receive(refusal('unauthorized'));

    expect(store.getState()).toMatchObject({
      connection: 'error',
      error: { kind: 'authentication', code: 'unauthorized' },
    });
    expect(timer.pendingCount()).toBe(0);
    expect(openCount()).toBe(0);

    await start();
    expect(sockets).toHaveLength(3);
    expect(session.renewAccessGrant).toHaveBeenLastCalledWith('renewed');
  });

  it('counts refusals again after a success', async () => {
    const { latest, wait, becomeReady, connection } = await setUpReady();
    latest().receive(refusal('token_expired'));
    await wait(1000);
    await becomeReady();

    latest().receive(refusal('token_expired'));

    expect(connection()).toBe('reconnecting');
  });

  it('still replaces a refused token when the first try to renew it fails', async () => {
    const { latest, wait, session } = await setUpReady();
    session.renewAccessGrant.mockRejectedValueOnce(
      new AppError({ kind: 'network', code: 'network_failure', message: 'Offline' }),
    );
    latest().receive(refusal('unauthorized'));
    await wait(1000);
    await wait(2000);
    expect(session.renewAccessGrant.mock.calls).toEqual([['first'], ['first']]);
  });

  it('retries a session failure no sooner than the backend allows', async () => {
    const { start, session, store, wait, sockets } = setUp();
    const limited = new AppError({
      kind: 'http',
      status: 429,
      code: 'rate_limited',
      message: 'Slow down',
      retryAfterMs: 45_000,
    });
    session.getAccessGrant.mockRejectedValueOnce(limited);
    await start();
    expect(store.getState()).toMatchObject({ connection: 'reconnecting', error: limited });

    await wait(44_999);
    expect(session.getAccessGrant).toHaveBeenCalledTimes(1);
    await wait(1);
    expect(sockets).toHaveLength(1);
  });
});

describe('messages', () => {
  it.each([
    ['snapshot', { type: 'snapshot', data: [createLiveQuote()] }],
    ['quotes', { type: 'quotes', data: [createLiveQuote()] }],
    ['unavailable', { type: 'unavailable', symbols: ['AAPL'] }],
    ['symbol_limit', { type: 'error', code: 'symbol_limit', message: 'Full', symbols: ['AAPL'] }],
    ['invalid_symbol', { type: 'error', code: 'invalid_symbol', message: 'No', symbols: ['AAPL'] }],
  ])('passes on %s and keeps the connection', async (_case, message) => {
    const { latest, listener, store } = await setUpReady();
    latest().receive(message);
    expect(listener.onMessage).toHaveBeenCalledTimes(1);
    expect(store.getState()).toEqual({ connection: 'ready', upstream: 'live', error: null });
  });

  it('follows the market data state without reconnecting', async () => {
    const { latest, store, sockets, listener, timer } = await setUpReady();
    const pending = timer.pendingCount();
    for (const upstream of ['reconnecting', 'unavailable', 'live']) {
      latest().receive({ type: 'status', upstream });
      expect(store.getState()).toMatchObject({ connection: 'ready', upstream, error: null });
    }
    expect(sockets).toHaveLength(1);
    expect(timer.pendingCount()).toBe(pending);
    expect(listener.onMessage).not.toHaveBeenCalled();
  });

  it.each([
    ['bad_request', JSON.stringify({ type: 'error', code: 'bad_request', message: 'Bad' })],
    ['invalid_message', 'not json'],
  ])('reports %s and keeps the connection', async (code, data) => {
    const { latest, store, listener } = await setUpReady();
    latest().receiveRaw(data);
    expect(store.getState()).toMatchObject({
      connection: 'ready',
      error: { kind: 'protocol', code },
    });
    expect(listener.onMessage).not.toHaveBeenCalled();
  });

  it('ignores unknown types, and market data before ready', async () => {
    const { start, latest, listener, store } = setUp();
    await start();
    latest().open();
    const before = store.getState();
    latest().receive({ type: 'quotes', data: [createLiveQuote()] });
    latest().receive({ type: 'from_the_future' });
    expect(listener.onMessage).not.toHaveBeenCalled();
    expect(store.getState()).toBe(before);
  });

  it('stops notifying a listener that unsubscribed', async () => {
    const { manager, latest } = await setUpReady();
    const other = { onReady: jest.fn(), onDisconnected: jest.fn(), onMessage: jest.fn() };
    manager.subscribe(other)();
    latest().receive({ type: 'quotes', data: [createLiveQuote()] });
    expect(other.onMessage).not.toHaveBeenCalled();
  });
});

describe('suspending and stopping', () => {
  type Harness = ReturnType<typeof setUp>;
  const states: [string, (harness: Harness) => Promise<void>][] = [
    ['connecting', (harness) => harness.start()],
    [
      'authenticating',
      async (harness) => {
        await harness.start();
        harness.latest().open();
      },
    ],
    [
      'ready',
      async (harness) => {
        await harness.start();
        await harness.becomeReady();
      },
    ],
    [
      'reconnecting',
      async (harness) => {
        await harness.start();
        harness.latest().drop();
      },
    ],
  ];

  it.each(states)('releases everything while %s, and resumes with one socket', async (state, reach) => {
    const harness = setUp();
    await reach(harness);
    expect(harness.connection()).toBe(state);
    const count = harness.sockets.length;

    harness.manager.suspend();
    harness.manager.suspend();
    expect(harness.store.getState()).toEqual({
      connection: 'suspended',
      upstream: 'unknown',
      error: null,
    });
    expect(harness.openCount()).toBe(0);
    expect(harness.timer.pendingCount()).toBe(0);
    expect(harness.manager.send(subscription)).toBe(false);
    expect(harness.listener.onDisconnected).toHaveBeenCalledTimes(state === 'ready' ? 1 : 0);

    harness.manager.start();
    harness.manager.resume();
    harness.manager.resume();
    await settlePromises();
    expect(harness.sockets).toHaveLength(count + 1);
    await harness.becomeReady();
    expect(harness.connection()).toBe('ready');
  });

  it.each(states)('stops while %s, and can start again', async (_state, reach) => {
    const harness = setUp();
    await reach(harness);
    const count = harness.sockets.length;

    harness.manager.stop();
    harness.manager.stop();
    expect(harness.connection()).toBe('idle');
    expect(harness.timer.pendingCount()).toBe(0);
    expect(harness.isListening()).toBe(false);

    await harness.start();
    expect(harness.sockets).toHaveLength(count + 1);
    expect(harness.isListening()).toBe(true);
  });

  it.each(['suspend', 'stop'] as const)('opens no socket after %s during sign-in', async (action) => {
    const { start, session, manager, sockets, timer } = setUp();
    const pending = createDeferred<AccessGrant>();
    session.getAccessGrant.mockReturnValueOnce(pending.promise);
    await start();

    manager[action]();
    pending.resolve(grantOf('first'));
    await settlePromises();

    expect(sockets).toHaveLength(0);
    expect(timer.pendingCount()).toBe(0);
  });

  it('ignores a sign-in failure that arrives after suspending', async () => {
    const { start, session, manager, connection, timer } = setUp();
    const pending = createDeferred<AccessGrant>();
    session.getAccessGrant.mockReturnValueOnce(pending.promise);
    await start();
    manager.suspend();
    pending.reject(new Error('late'));
    await settlePromises();
    expect(connection()).toBe('suspended');
    expect(timer.pendingCount()).toBe(0);
  });

  it('does not use a renewal that arrives after suspending', async () => {
    const { session, manager, wait, latest, timer } = await setUpReady();
    const pending = createDeferred<AccessGrant>();
    session.getAccessGrant.mockReturnValueOnce(pending.promise);
    await wait(RENEW_AT);
    manager.suspend();
    pending.resolve(grantOf('second'));
    await settlePromises();
    expect(latest().sent).toHaveLength(1);
    expect(timer.pendingCount()).toBe(0);
  });

  it('does nothing when suspended or resumed before starting', async () => {
    const { manager, connection, sockets } = setUp();
    manager.suspend();
    manager.resume();
    await settlePromises();
    expect(connection()).toBe('idle');
    expect(sockets).toHaveLength(0);
  });

  it('never exposes a token', async () => {
    const { store, manager, latest } = await setUpReady();
    latest().receive(refusal('unauthorized'));
    const { error } = store.getState();
    expect(`${JSON.stringify([store.getState(), manager])}${error?.stack}`).not.toMatch(/first/);
  });
});
