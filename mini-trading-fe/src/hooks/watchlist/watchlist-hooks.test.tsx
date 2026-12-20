import { act, renderHook, waitFor } from '@testing-library/react-native';

import type { WatchlistApi } from '@/api/watchlist/watchlist-api';
import type { InstrumentList } from '@/domain/instruments/instrument';
import type { InstrumentSymbol } from '@/domain/symbols/normalize-symbol';
import { unixMilliseconds } from '@/domain/time';
import type { Watchlist } from '@/domain/watchlist/watchlist';
import { useInstruments } from '@/hooks/instruments/use-instruments';
import { useAddToWatchlist } from '@/hooks/watchlist/use-add-to-watchlist';
import { useIsWatchlisted } from '@/hooks/watchlist/use-is-watchlisted';
import { useRemoveFromWatchlist } from '@/hooks/watchlist/use-remove-from-watchlist';
import { useWatchlist } from '@/hooks/watchlist/use-watchlist';
import { useWatchlistMutationState } from '@/hooks/watchlist/use-watchlist-mutation-state';
import { useWatchlistSymbols } from '@/hooks/watchlist/use-watchlist-symbols';
import { queryKeys } from '@/query/client/query-keys';
import { AppError, type AppErrorDetails } from '@/shared/errors/app-error';
import { symbol } from '@test/fixtures/domain';
import { createDeferred } from '@test/helpers/deferred';
import { createFeatureWrapper } from '@test/helpers/feature-api';
import { createQueryWrapper } from '@test/helpers/query';

const AAPL = symbol('AAPL');
const MSFT = symbol('MSFT');
const NVDA = symbol('NVDA');

const listOf = (...symbols: readonly InstrumentSymbol[]): Watchlist => ({
  items: symbols.map((item, index) => ({ symbol: item, addedAt: unixMilliseconds(1000 - index) })),
});
const emptyInstruments: InstrumentList = { items: [], mostActiveAsOf: null, warnings: [] };
const failure = (details: Partial<AppErrorDetails>) =>
  new AppError({ kind: 'http', code: 'code', message: 'message', ...details });
const full = failure({ status: 409, code: 'watchlist_full' });

/** A backend whose list is `initial` until a test says otherwise. */
function createFakeApi(initial: Watchlist) {
  return {
    getWatchlist: jest.fn<Promise<Watchlist>, [AbortSignal?]>(async () => initial),
    add: jest.fn<Promise<Watchlist>, [InstrumentSymbol]>(),
    remove: jest.fn<Promise<Watchlist>, [InstrumentSymbol]>(),
  } satisfies WatchlistApi;
}

async function setUp(initial = listOf(NVDA)) {
  const api = createFakeApi(initial);
  const getInstruments = jest.fn(async () => emptyInstruments);
  const { queryClient, wrapper } = createFeatureWrapper({
    watchlist: api,
    instruments: { getInstruments },
  });
  const { result } = await renderHook(
    () => ({
      list: useWatchlist(),
      symbols: useWatchlistSymbols().data,
      instruments: useInstruments().isSuccess,
      hasAapl: useIsWatchlisted(AAPL),
      hasNvda: useIsWatchlisted(NVDA),
      aapl: useWatchlistMutationState(AAPL),
      nvda: useWatchlistMutationState(NVDA),
      add: useAddToWatchlist(),
      remove: useRemoveFromWatchlist(),
    }),
    { wrapper },
  );
  await waitFor(() => expect(result.current.list.isSuccess).toBe(true));
  await waitFor(() => expect(result.current.instruments).toBe(true));
  return { api, getInstruments, queryClient, wrapper, result };
}

describe('reading', () => {
  it('returns the confirmed list and its symbols in backend order', async () => {
    const { result, api } = await setUp(listOf(NVDA, AAPL));

    expect(result.current.list.data).toEqual(listOf(NVDA, AAPL));
    expect(result.current.symbols).toEqual(['NVDA', 'AAPL']);
    expect(api.getWatchlist).toHaveBeenCalledTimes(1);
  });

  it('treats an empty list as a success', async () => {
    const { result } = await setUp(listOf());
    expect(result.current).toMatchObject({ symbols: [], hasAapl: false });
  });

  it('exposes a failed read, and does not guess membership', async () => {
    const api = createFakeApi(listOf());
    const refused = failure({ status: 400 });
    api.getWatchlist.mockRejectedValue(refused);
    const { wrapper } = createFeatureWrapper({ watchlist: api });

    const { result } = await renderHook(
      () => ({ error: useWatchlist().error, hasAapl: useIsWatchlisted(AAPL) }),
      { wrapper },
    );

    await waitFor(() => expect(result.current.error).toBe(refused));
    expect(result.current.hasAapl).toBeUndefined();
  });

  it('shows the old list while a new consumer reads it again', async () => {
    const { api, wrapper } = await setUp();
    const second = createDeferred<Watchlist>();
    api.getWatchlist.mockReturnValueOnce(second.promise);

    const { result } = await renderHook(() => useWatchlistSymbols().data, { wrapper });
    expect(result.current).toEqual(['NVDA']);

    await act(async () => second.resolve(listOf(MSFT)));
    await waitFor(() => expect(result.current).toEqual(['MSFT']));
  });
});

describe('changing', () => {
  it('shows an added symbol at once and replaces the list when the backend answers', async () => {
    const { api, result, getInstruments } = await setUp();
    const answer = createDeferred<Watchlist>();
    api.add.mockReturnValueOnce(answer.promise);

    await act(async () => result.current.add.mutate(AAPL));
    await waitFor(() => expect(result.current.hasAapl).toBe(true));
    expect(result.current).toMatchObject({
      symbols: ['NVDA'],
      aapl: { isPending: true, error: null },
      nvda: { isPending: false, error: null },
    });
    expect(getInstruments).toHaveBeenCalledTimes(1);

    const confirmed = listOf(AAPL, MSFT, NVDA);
    await act(async () => answer.resolve(confirmed));

    await waitFor(() => expect(result.current.aapl.isPending).toBe(false));
    expect(result.current.list.data).toEqual(confirmed);
    expect(result.current.hasAapl).toBe(true);
    expect(getInstruments).toHaveBeenCalledTimes(2);
    expect(api.getWatchlist).toHaveBeenCalledTimes(1);
  });

  it('hides a removed symbol at once, before the list is confirmed', async () => {
    const { api, result } = await setUp();
    const answer = createDeferred<Watchlist>();
    api.remove.mockReturnValueOnce(answer.promise);

    await act(async () => result.current.remove.mutate(NVDA));
    await waitFor(() => expect(result.current.hasNvda).toBe(false));
    expect(result.current.symbols).toEqual(['NVDA']);

    await act(async () => answer.resolve(listOf()));
    await waitFor(() => expect(result.current.symbols).toEqual([]));
  });

  it('never shows the old membership while a change is being confirmed', async () => {
    const { api, wrapper, result } = await setUp();
    const seen: (boolean | undefined)[] = [];
    await renderHook(() => seen.push(useIsWatchlisted(AAPL)), { wrapper });
    api.add.mockResolvedValueOnce(listOf(AAPL, NVDA));

    await act(async () => result.current.add.mutate(AAPL));
    await waitFor(() => expect(result.current.symbols).toEqual(['AAPL', 'NVDA']));

    expect(seen.slice(seen.indexOf(true))).not.toContain(false);
  });

  it('finishes after the component that started it unmounts', async () => {
    const { api, wrapper, result } = await setUp();
    const answer = createDeferred<Watchlist>();
    api.add.mockReturnValueOnce(answer.promise);
    const row = await renderHook(() => useAddToWatchlist(), { wrapper });
    await act(async () => row.result.current.mutate(AAPL));
    await row.unmount();

    await act(async () => answer.resolve(listOf(AAPL, NVDA)));

    await waitFor(() => expect(result.current.symbols).toEqual(['AAPL', 'NVDA']));
  });

  it('knows the intended membership before the list has loaded', async () => {
    const api = createFakeApi(listOf());
    api.getWatchlist.mockReturnValue(new Promise(() => {}));
    api.add.mockReturnValue(new Promise(() => {}));
    const { wrapper } = createFeatureWrapper({ watchlist: api });
    const { result } = await renderHook(
      () => ({ hasAapl: useIsWatchlisted(AAPL), add: useAddToWatchlist() }),
      { wrapper },
    );
    expect(result.current.hasAapl).toBeUndefined();

    await act(async () => result.current.add.mutate(AAPL));

    await waitFor(() => expect(result.current.hasAapl).toBe(true));
  });

  it('does not render consumers of other symbols', async () => {
    const { api, wrapper, result } = await setUp();
    let renders = 0;
    await renderHook(
      () => {
        renders += 1;
        return useIsWatchlisted(NVDA);
      },
      { wrapper },
    );
    await waitFor(() => expect(result.current.list.isFetching).toBe(false));
    const rendersBefore = renders;
    api.add.mockResolvedValueOnce(listOf(AAPL, NVDA));

    await act(async () => result.current.add.mutate(AAPL));
    await waitFor(() => expect(result.current.symbols).toEqual(['AAPL', 'NVDA']));

    expect(renders).toBe(rendersBefore);
  });
});

describe('several changes', () => {
  it('sends them one at a time, and a failure leaves the next one alone', async () => {
    const { api, result } = await setUp();
    const addAnswer = createDeferred<Watchlist>();
    const removeAnswer = createDeferred<Watchlist>();
    const refused = failure({ status: 400 });
    api.add.mockReturnValueOnce(addAnswer.promise);
    api.remove.mockReturnValueOnce(removeAnswer.promise);

    await act(async () => {
      result.current.add.mutate(AAPL);
      result.current.remove.mutate(NVDA);
    });
    await waitFor(() =>
      expect(result.current).toMatchObject({ hasAapl: true, hasNvda: false }),
    );
    expect(api.remove).not.toHaveBeenCalled();

    await act(async () => addAnswer.reject(refused));
    await waitFor(() =>
      expect(result.current).toMatchObject({
        hasAapl: false,
        hasNvda: false,
        aapl: { isPending: false, error: refused },
        nvda: { isPending: true, error: null },
      }),
    );
    expect(api.remove).toHaveBeenCalledTimes(1);

    await act(async () => removeAnswer.resolve(listOf()));
    await waitFor(() => expect(result.current.symbols).toEqual([]));
  });

  it('shows the latest intent for one symbol', async () => {
    const { api, result } = await setUp();
    api.add.mockReturnValueOnce(new Promise(() => {}));

    await act(async () => {
      result.current.add.mutate(NVDA);
      result.current.remove.mutate(NVDA);
    });

    // Differs from both the confirmed list and the first change.
    await waitFor(() => expect(result.current.hasNvda).toBe(false));
  });

  it('forgets an error when the symbol is changed again', async () => {
    const { api, result } = await setUp();
    api.add.mockRejectedValueOnce(failure({ status: 400 }));
    await act(async () => result.current.add.mutate(AAPL));
    await waitFor(() => expect(result.current.aapl.error).not.toBeNull());

    api.add.mockResolvedValueOnce(listOf(AAPL, NVDA));
    await act(async () => result.current.add.mutate(AAPL));

    await waitFor(() => expect(result.current.hasAapl).toBe(true));
    expect(result.current.aapl.error).toBeNull();
  });
});

describe('recovering the true list', () => {
  it('ignores an older read that answers after a change', async () => {
    const { api, queryClient, result } = await setUp();
    const olderRead = createDeferred<Watchlist>();
    api.getWatchlist.mockReturnValueOnce(olderRead.promise);
    api.add.mockResolvedValueOnce(listOf(AAPL, NVDA));
    await act(async () => {
      void queryClient.refetchQueries({ queryKey: queryKeys.watchlist() });
    });

    await act(async () => result.current.add.mutate(AAPL));
    await waitFor(() => expect(result.current.symbols).toEqual(['AAPL', 'NVDA']));
    await act(async () => olderRead.resolve(listOf(NVDA)));

    expect(result.current.symbols).toEqual(['AAPL', 'NVDA']);
    expect(api.getWatchlist.mock.lastCall?.[0]?.aborted).toBe(true);
  });

  it.each([
    ['a lost connection', failure({ kind: 'network' })],
    ['a timeout', failure({ kind: 'timeout' })],
    ['an unreadable answer', failure({ kind: 'decoding' })],
    ['a backend failure', failure({ status: 500 })],
    ['a full watchlist', full],
  ])('reads both lists again after %s, without repeating the change', async (_case, error) => {
    const { api, result, getInstruments } = await setUp();
    api.add.mockRejectedValueOnce(error);
    api.getWatchlist.mockResolvedValueOnce(listOf(AAPL, MSFT));

    await act(async () => result.current.add.mutate(AAPL));

    await waitFor(() => expect(result.current.symbols).toEqual(['AAPL', 'MSFT']));
    expect(result.current.aapl).toEqual({ isPending: false, error });
    expect(api.add).toHaveBeenCalledTimes(1);
    expect(getInstruments).toHaveBeenCalledTimes(2);
  });

  it.each([
    ['an invalid symbol', failure({ status: 400, code: 'invalid_symbol' })],
    ['an unauthorized request', failure({ status: 401, code: 'unauthorized' })],
    ['a rate limit', failure({ status: 429, code: 'rate_limited' })],
  ])('keeps both lists after %s', async (_case, error) => {
    const { api, result, getInstruments } = await setUp();
    api.add.mockRejectedValueOnce(error);

    await act(async () => result.current.add.mutate(AAPL));

    await waitFor(() => expect(result.current.aapl.error).toBe(error));
    expect(result.current).toMatchObject({ hasAapl: false, symbols: ['NVDA'] });
    expect(api.getWatchlist).toHaveBeenCalledTimes(1);
    expect(getInstruments).toHaveBeenCalledTimes(1);
  });

  it('forgets a failed change after five minutes while its starter stays mounted', async () => {
    jest.useFakeTimers();
    const refused = failure({ status: 400, code: 'invalid_symbol' });
    try {
      const { api, result } = await setUp();
      api.add.mockRejectedValueOnce(refused);

      await act(async () => result.current.add.mutate(AAPL));
      await waitFor(() => expect(result.current.aapl.error).toBe(refused));

      await act(async () => {
        await jest.advanceTimersByTimeAsync(4 * 60_000);
      });
      expect(result.current.aapl).toEqual({ isPending: false, error: refused });

      await act(async () => {
        await jest.advanceTimersByTimeAsync(2 * 60_000);
      });
      expect(result.current.aapl).toEqual({ isPending: false, error: null });
    } finally {
      jest.useRealTimers();
    }
  });
});

describe('outside the provider', () => {
  it.each<[string, () => unknown]>([
    ['useWatchlist', () => useWatchlist()],
    ['useWatchlistSymbols', () => useWatchlistSymbols()],
    ['useIsWatchlisted', () => useIsWatchlisted(AAPL)],
    ['useAddToWatchlist', () => useAddToWatchlist()],
    ['useRemoveFromWatchlist', () => useRemoveFromWatchlist()],
  ])('%s names the missing provider', async (name, useHook) => {
    const logged = jest.spyOn(console, 'error').mockImplementation(() => {});
    await expect(
      (async () => renderHook(useHook, { wrapper: createQueryWrapper().wrapper }))(),
    ).rejects.toThrow(`${name} must be used inside ApplicationProvider`);
    logged.mockRestore();
  });
});
