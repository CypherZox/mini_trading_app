import { act, renderHook, waitFor } from '@testing-library/react-native';

import type { Credentials } from '@/auth/session/credentials';
import { unixMilliseconds } from '@/domain/time';
import { usePriceHistory } from '@/hooks/history/use-price-history';
import { useInstruments } from '@/hooks/instruments/use-instruments';
import { useSessionStatus } from '@/hooks/session/use-session-status';
import { useConnectionStatus } from '@/hooks/streaming/use-connection-status';
import { useLiveQuote } from '@/hooks/streaming/use-live-quote';
import { useQuoteSubscriptions } from '@/hooks/streaming/use-quote-subscriptions';
import { useAddToWatchlist } from '@/hooks/watchlist/use-add-to-watchlist';
import { useWatchlist } from '@/hooks/watchlist/use-watchlist';
import { useWatchlistMutationState } from '@/hooks/watchlist/use-watchlist-mutation-state';
import {
  degradedInstrumentsResponse,
  errorResponses,
  periodBarsResponse,
} from '@test/fixtures/api-responses';
import { createCredentials, MINUTE_MS } from '@test/fixtures/credentials';
import { createLiveQuote, symbol } from '@test/fixtures/domain';
import { createTestApplication } from '@test/helpers/application';
import { settlePromises } from '@test/helpers/settle';

const AAPL = symbol('AAPL');
const MSFT = symbol('MSFT');
const BOTH = [AAPL, MSFT];
const GUEST = 'POST /v1/auth/guest';
const REFRESH = 'POST /v1/auth/refresh';
const quoteAt = (asOf: number, overrides = {}) =>
  createLiveQuote({ asOf: unixMilliseconds(asOf), price: asOf, ...overrides });

describe('the session', () => {
  const useStartup = () => ({
    session: useSessionStatus(),
    connection: useConnectionStatus(),
    instruments: useInstruments(),
    watchlist: useWatchlist(),
  });

  async function start(saved?: Credentials, isKnown = true, savedAgoMs = 0) {
    const app = createTestApplication();
    if (saved !== undefined) {
      await app.save(saved);
      if (isKnown) app.backend.accept(saved);
      app.timer.advanceBy(savedAgoMs);
    }
    const hook = await renderHook(useStartup, { wrapper: app.wrapper });
    return { ...app, ...hook };
  }

  async function startLoaded(...options: Parameters<typeof start>) {
    const app = await start(...options);
    await waitFor(() => expect(app.result.current.instruments.isSuccess).toBe(true));
    await waitFor(() => expect(app.result.current.watchlist.isSuccess).toBe(true));
    await app.becomeReady();
    expect(app.result.current.session).toEqual({ state: 'success' });
    expect(app.result.current.connection).toEqual({ status: 'ready', error: null });
    expect(app.sockets.sockets).toHaveLength(1);
    const { backend, sockets } = app;
    return {
      ...app,
      signIns: () => [backend.count(GUEST), backend.count(REFRESH)],
      sentTokens: () => sockets.latest().sent,
    };
  }

  it('IT-001: a first launch signs in once for REST and one socket', async () => {
    const { signIns, sentTokens } = await startLoaded();
    expect(signIns()).toEqual([1, 0]);
    expect(sentTokens()).toEqual([{ type: 'auth', token: 'access-1' }]);
  });

  it('IT-002: a saved session is used as it is', async () => {
    const { signIns, sentTokens } = await startLoaded(createCredentials('saved'));
    expect(signIns()).toEqual([0, 0]);
    expect(sentTokens()).toEqual([{ type: 'auth', token: 'access-saved' }]);
  });

  it('IT-003: an expired access token is refreshed once', async () => {
    const { signIns } = await startLoaded(createCredentials('saved'), true, 16 * MINUTE_MS);
    expect(signIns()).toEqual([0, 1]);
  });

  it('IT-004: REST and the socket share one renewal', async () => {
    const { signIns, sentTokens, timer, result, sockets } = await startLoaded();
    await act(async () => {
      timer.advanceBy(15 * MINUTE_MS - 30_000);
      await Promise.all([result.current.instruments.refetch(), result.current.watchlist.refetch()]);
    });
    expect(signIns()).toEqual([1, 1]);
    expect(sentTokens().slice(1)).toEqual([{ type: 'auth', token: 'access-2' }]);
    expect(sockets.sockets).toHaveLength(1);
  });

  it('IT-005: a refused refresh token leads to a new guest session', async () => {
    const { signIns } = await startLoaded(createCredentials('old'), false, 16 * MINUTE_MS);
    expect(signIns()).toEqual([1, 1]);
  });

  it('IT-006: a refresh whose answer was lost is never sent again', async () => {
    const app = createTestApplication();
    await app.save(createCredentials('saved'));
    app.timer.advanceBy(16 * MINUTE_MS);
    app.backend.loseAnswer(REFRESH);
    const { result } = await renderHook(
      () => ({ session: useSessionStatus(), connection: useConnectionStatus() }),
      { wrapper: app.wrapper },
    );
    await waitFor(() => expect(result.current.connection.status).toBe('reconnecting'));
    expect(result.current.session).toMatchObject({ state: 'error' });

    await act(async () => app.timer.advanceBy(1000));
    await app.becomeReady();

    expect(result.current.session).toEqual({ state: 'success' });
    expect(app.backend.requests).toEqual([REFRESH, GUEST]);
  });

  it('IT-014: the background closes the socket, and the foreground opens one', async () => {
    const { sockets, appState, focus, result, becomeReady, timer } = await startLoaded();
    await act(async () => appState.become('background'));
    expect(sockets.openCount()).toBe(0);
    expect(timer.pendingCount()).toBe(0);
    expect(result.current.connection.status).toBe('suspended');

    await act(async () => appState.become('active'));
    await becomeReady();
    expect(result.current.connection.status).toBe('ready');
    expect(sockets.openCount()).toBe(1);
    expect(focus.setFocused.mock.calls).toEqual([[false], [true]]);
  });
});

describe('instruments and the watchlist', () => {
  const useLists = () => ({
    instruments: useInstruments(),
    watchlist: useWatchlist(),
    add: useAddToWatchlist(),
    change: useWatchlistMutationState(AAPL),
  });

  it('IT-007: a degraded list keeps its metadata and warnings', async () => {
    const { wrapper, backend } = createTestApplication();
    backend.reply('GET /v1/instruments', 200, degradedInstrumentsResponse);
    const { result } = await renderHook(useInstruments, { wrapper });
    await waitFor(() => expect(result.current.data).toEqual(degradedInstrumentsResponse));
  });

  async function setUpLists() {
    const app = createTestApplication();
    const { result } = await renderHook(useLists, { wrapper: app.wrapper });
    await waitFor(() => expect(result.current.instruments.isSuccess).toBe(true));
    await waitFor(() => expect(result.current.watchlist.isSuccess).toBe(true));
    const symbols = () => result.current.watchlist.data?.items.map((item) => item.symbol);
    return { ...app, result, symbols };
  }

  it('IT-008: an addition replaces the watchlist and loads the instruments again', async () => {
    const { result, symbols, backend } = await setUpLists();
    expect(symbols()).toEqual([]);
    await act(async () => result.current.add.mutate(AAPL));
    await waitFor(() => expect(symbols()).toEqual(['AAPL']));
    await waitFor(() => expect(backend.count('GET /v1/instruments')).toBe(2));
    expect(backend.count('GET /v1/watchlist')).toBe(1);
  });

  it('IT-009: a full watchlist stays as it was', async () => {
    const { result, symbols, backend } = await setUpLists();
    backend.reply('PUT /v1/watchlist/AAPL', 409, errorResponses.watchlistFull);
    await act(async () => result.current.add.mutate(AAPL));
    await waitFor(() =>
      expect(result.current.change).toMatchObject({
        isPending: false,
        error: { code: 'watchlist_full' },
      }),
    );
    expect(symbols()).toEqual([]);
  });
});

describe('live prices', () => {
  async function setUpPrices() {
    const app = createTestApplication();
    const runtime = app.createRuntime();
    const { result } = await renderHook(
      () => {
        useQuoteSubscriptions(BOTH, true);
        useQuoteSubscriptions([AAPL], true);
        return { aapl: useLiveQuote(AAPL), msft: useLiveQuote(MSFT) };
      },
      { wrapper: app.wrapPrepared(runtime) },
    );
    await app.becomeReady();
    return { ...app, runtime, result };
  }

  it('IT-010: two consumers of a symbol share one subscription', async () => {
    const { subscriptions } = await setUpPrices();
    expect(subscriptions()).toEqual([{ type: 'subscribe', symbols: ['AAPL', 'MSFT'] }]);
  });

  it('IT-011: a burst is stored once, in one frame', async () => {
    const { sockets, frames, runtime, result } = await setUpPrices();
    const stored = jest.fn();
    runtime.liveQuotesStore.subscribe(stored);
    for (let asOf = 1; asOf <= 100; asOf += 1) {
      sockets.latest().receive({ type: 'quotes', data: [quoteAt(asOf)] });
    }
    expect(frames.pendingCount()).toBe(1);
    expect(stored).not.toHaveBeenCalled();

    await act(async () => frames.runFrame());
    expect(stored).toHaveBeenCalledTimes(1);
    expect(result.current.aapl.quote?.price).toBe(100);
  });

  it('IT-012: an older snapshot after a reconnect is ignored', async () => {
    const { deliver, sockets, timer, becomeReady, result, subscriptions } = await setUpPrices();
    await deliver({ type: 'quotes', data: [quoteAt(5000)] });
    await act(async () => {
      sockets.latest().drop();
      timer.advanceBy(1000);
    });
    await becomeReady();
    expect(sockets.sockets).toHaveLength(2);
    expect(subscriptions()).toEqual([{ type: 'subscribe', symbols: ['AAPL', 'MSFT'] }]);

    await deliver({ type: 'snapshot', data: [quoteAt(4000), quoteAt(4000, { symbol: MSFT })] });
    expect(result.current.aapl.quote?.price).toBe(5000);
    expect(result.current.msft.quote?.price).toBe(4000);
  });

  it('IT-013: a refused symbol does not stop the others', async () => {
    const { deliver, result } = await setUpPrices();
    await deliver({ type: 'error', code: 'symbol_limit', message: 'Full', symbols: ['MSFT'] });
    await deliver({ type: 'quotes', data: [quoteAt(1)] });
    expect(result.current.msft).toMatchObject({ status: 'error', error: { code: 'symbol_limit' } });
    expect(result.current.aapl).toMatchObject({ status: 'success', quote: { price: 1 } });
  });
});

describe('price history', () => {
  const BARS = 'GET /v1/instruments/AAPL/bars';

  async function setUpHistory() {
    const app = createTestApplication();
    const { result } = await renderHook(() => usePriceHistory(AAPL, '1D'), {
      wrapper: app.wrapper,
    });
    await waitFor(() => expect(result.current.bars).toHaveLength(1));
    const loadOlder = () => act(async () => result.current.loadOlder());
    const queries = () =>
      app.backend.urls.filter((url) => url.includes('/bars')).map((url) => url.split('?')[1]);
    return { ...app, result, loadOlder, queries };
  }

  it('IT-015: older pages follow the window that the backend returned', async () => {
    const { backend, result, loadOlder, queries } = await setUpHistory();
    const moved = { ...periodBarsResponse, period: null, from: 1797500000, to: 1797550000 };
    const [point] = periodBarsResponse.points;
    backend.reply(BARS, 200, { ...moved, points: [{ ...point, time: moved.from }] });
    await loadOlder();
    await waitFor(() => expect(result.current.bars).toHaveLength(2));
    await loadOlder();
    await waitFor(() => expect(queries()).toHaveLength(3));

    expect(queries()).toEqual([
      'period=1D',
      'resolution=5Min&from=1797526800&to=1797584400',
      'resolution=5Min&from=1797450000&to=1797500000',
    ]);
    await act(settlePromises);
  });

  it('IT-016: a failed older page leaves the loaded bars', async () => {
    const { backend, result, loadOlder } = await setUpHistory();
    backend.reply(BARS, 400, errorResponses.windowTooLarge);
    await loadOlder();
    await waitFor(() => expect(result.current.olderError?.code).toBe('window_too_large'));
    expect(result.current).toMatchObject({ bars: periodBarsResponse.points, error: null });
  });
});
