import { act, renderHook, waitFor } from '@testing-library/react-native';

import type { HistoryRequest } from '@/api/history/history-api';
import type { BarsPage, HistoryPeriod } from '@/domain/history/history';
import type { InstrumentSymbol } from '@/domain/symbols/normalize-symbol';
import { usePriceHistory } from '@/hooks/history/use-price-history';
import { AppError } from '@/shared/errors/app-error';
import { createBar, createBarsPage, symbol } from '@test/fixtures/domain';
import { createDeferred } from '@test/helpers/deferred';
import { createFeatureWrapper } from '@test/helpers/feature-api';
import { createQueryWrapper } from '@test/helpers/query';

const AAPL = symbol('AAPL');
const tooLarge = new AppError({ kind: 'http', status: 400, code: 'window_too_large', message: 'No' });
const newest = createBarsPage(1000, 1600, [createBar(1000), createBar(1300)]);
const older = createBarsPage(400, 1000, [createBar(400), createBar(700)]);

async function setUp(first: BarsPage = newest) {
  const getBars = jest.fn<
    Promise<BarsPage>,
    [InstrumentSymbol, HistoryRequest, AbortSignal | undefined]
  >();
  getBars.mockResolvedValueOnce(first);
  const { wrapper, queryClient } = createFeatureWrapper({
    history: { getBars: (...request) => getBars(request[0], request[1], request[2]) },
  });
  const hook = await renderHook(
    ({ raw, period }: { raw: string; period: HistoryPeriod }) =>
      usePriceHistory(symbol(raw), period),
    { wrapper, initialProps: { raw: 'AAPL', period: '1D' } },
  );
  const times = () => hook.result.current.bars?.map((bar) => bar.time);
  const requests = () => getBars.mock.calls.map(([, request]) => request);
  const loadOlder = () => act(async () => hook.result.current.loadOlder());
  return { ...hook, getBars, times, requests, loadOlder, queryClient };
}

async function setUpLoaded(first: BarsPage = newest) {
  const harness = await setUp(first);
  await waitFor(() => expect(harness.result.current.isLoading).toBe(false));
  return harness;
}

describe('the first page', () => {
  it('loads the period with the resolution chosen by the backend', async () => {
    const { result, getBars } = await setUp();
    expect(result.current).toMatchObject({ isLoading: true, bars: undefined, hasOlder: false });

    await waitFor(() => expect(result.current.isLoading).toBe(false));

    expect(getBars.mock.calls.map(([item, request]) => [item, request])).toEqual([
      [AAPL, { period: '1D' }],
    ]);
    expect(result.current).toMatchObject({
      bars: newest.points,
      resolution: '5Min',
      error: null,
      hasOlder: true,
      isLoadingOlder: false,
      olderError: null,
    });
  });

  it('treats an empty history as a success with nothing older', async () => {
    const { result, loadOlder, getBars } = await setUpLoaded(createBarsPage(1000, 1600, []));
    expect(result.current).toMatchObject({ bars: [], error: null, hasOlder: false });
    await loadOlder();
    expect(getBars).toHaveBeenCalledTimes(1);
  });

  it('keeps an empty first window when the backend still reports older bars', async () => {
    const { result, loadOlder, getBars } = await setUpLoaded({
      ...createBarsPage(1000, 1600, []),
      hasMore: true,
    });
    expect(result.current).toMatchObject({ bars: [], error: null, hasOlder: true });

    getBars.mockResolvedValueOnce(createBarsPage(400, 1000, [createBar(400)]));
    await loadOlder();
    await waitFor(() => expect(result.current.bars).toEqual([createBar(400)]));
    expect(getBars).toHaveBeenCalledTimes(2);
  });

  it('shows a failure, and recovers', async () => {
    const { wrapper } = (() => {
      const getBars = jest.fn<Promise<BarsPage>, []>();
      getBars.mockRejectedValueOnce(tooLarge).mockResolvedValueOnce(newest);
      return createFeatureWrapper({ history: { getBars } });
    })();
    const { result } = await renderHook(() => usePriceHistory(AAPL, '1D'), { wrapper });
    await waitFor(() => expect(result.current.error).toBe(tooLarge));
    expect(result.current).toMatchObject({ isLoading: false, bars: undefined, olderError: null });

    await act(async () => {
      await result.current.refetch();
    });

    await waitFor(() => expect(result.current.bars).toEqual(newest.points));
    expect(result.current.error).toBeNull();
  });

  it('keeps the bars when loading them again fails', async () => {
    const { result, getBars, times } = await setUpLoaded();
    getBars.mockRejectedValueOnce(tooLarge);
    await act(async () => {
      await result.current.refetch();
    });
    await waitFor(() => expect(result.current.error).toBe(tooLarge));
    expect(result.current.olderError).toBeNull();
    expect(times()).toEqual([1000, 1300]);
  });

  it('never shows one symbol or period as another, and cancels the old request', async () => {
    const { result, rerender, getBars, times } = await setUpLoaded();
    getBars.mockReturnValue(new Promise(() => {}));

    await rerender({ raw: 'MSFT', period: '1D' });
    expect(result.current).toMatchObject({ isLoading: true, bars: undefined });
    const signal = getBars.mock.lastCall?.[2];

    await rerender({ raw: 'AAPL', period: '1W' });
    expect(result.current.bars).toBeUndefined();
    expect(signal?.aborted).toBe(true);

    await rerender({ raw: 'AAPL', period: '1D' });
    expect(times()).toEqual([1000, 1300]);
    expect(getBars).toHaveBeenCalledTimes(3);
  });
});

describe('older pages', () => {
  it('continue from the returned window with its resolution, until nothing is older', async () => {
    const { result, getBars, loadOlder, requests, times } = await setUpLoaded();
    // The backend moves this window: 300 to 900 instead of 400 to 1000.
    getBars.mockResolvedValueOnce(createBarsPage(300, 900, [createBar(300), createBar(600)]));
    await loadOlder();
    await waitFor(() => expect(times()).toEqual([300, 600, 1000, 1300]));

    getBars.mockResolvedValueOnce({ ...createBarsPage(-300, 300, []), hasMore: true });
    await loadOlder();
    await waitFor(() => expect(result.current.hasOlder).toBe(true));
    expect(times()).toEqual([300, 600, 1000, 1300]);

    getBars.mockResolvedValueOnce(createBarsPage(-900, -300, []));
    await loadOlder();
    await waitFor(() => expect(result.current.hasOlder).toBe(false));

    expect(requests().slice(1)).toEqual([
      { resolution: '5Min', from: 400, to: 1000 },
      { resolution: '5Min', from: -300, to: 300 },
      { resolution: '5Min', from: -900, to: -300 },
    ]);
    expect(times()).toEqual([300, 600, 1000, 1300]);
    await loadOlder();
    expect(getBars).toHaveBeenCalledTimes(4);
  });

  it('prefer the newer page where they overlap', async () => {
    const { result, getBars, loadOlder, times } = await setUpLoaded();
    getBars.mockResolvedValueOnce(
      createBarsPage(400, 1300, [createBar(700), createBar(1000, { close: -1 })]),
    );
    await loadOlder();
    await waitFor(() => expect(times()).toEqual([700, 1000, 1300]));
    expect(result.current.bars?.[1]).toEqual(createBar(1000));
  });

  it('are requested once for many calls', async () => {
    const { result, getBars } = await setUpLoaded();
    const answer = createDeferred<BarsPage>();
    getBars.mockReturnValueOnce(answer.promise);

    await act(async () => {
      result.current.loadOlder();
      result.current.loadOlder();
    });
    await waitFor(() => expect(result.current.isLoadingOlder).toBe(true));
    await act(async () => result.current.loadOlder());
    expect(getBars).toHaveBeenCalledTimes(2);
    expect(getBars.mock.lastCall?.[2]?.aborted).toBe(false);
    expect(result.current).toMatchObject({ isLoading: false, bars: newest.points });

    await act(async () => answer.resolve(older));
    await waitFor(() => expect(result.current.bars).toHaveLength(4));
    expect(result.current.isLoadingOlder).toBe(false);
  });

  it('keep the loaded bars when one fails, and can be tried again', async () => {
    const { result, getBars, loadOlder, requests, times } = await setUpLoaded();
    getBars.mockRejectedValueOnce(tooLarge);
    await loadOlder();
    await waitFor(() => expect(result.current.olderError).toBe(tooLarge));
    expect(result.current).toMatchObject({ error: null, hasOlder: true, isLoadingOlder: false });
    expect(times()).toEqual([1000, 1300]);

    getBars.mockResolvedValueOnce(older);
    await loadOlder();
    await waitFor(() => expect(times()).toEqual([400, 700, 1000, 1300]));
    expect(result.current.olderError).toBeNull();
    expect(requests()[1]).toEqual(requests()[2]);
  });

  it.each([
    ['the same window', createBarsPage(1000, 1600, [createBar(1000)])],
    ['a newer window', createBarsPage(1200, 1800, [createBar(1200)])],
  ])('are refused when the backend returns %s', async (_case, page) => {
    const { result, getBars, loadOlder, times } = await setUpLoaded();
    getBars.mockResolvedValueOnce(page);
    await loadOlder();
    await waitFor(() =>
      expect(result.current.olderError).toMatchObject({
        kind: 'protocol',
        code: 'history_not_older',
      }),
    );
    expect(times()).toEqual([1000, 1300]);
    expect(getBars).toHaveBeenCalledTimes(2);
  });

  it('stay in the cache as they were received', async () => {
    const { getBars, loadOlder, times, queryClient } = await setUpLoaded();
    getBars.mockResolvedValueOnce(older);
    await loadOlder();
    await waitFor(() => expect(times()).toHaveLength(4));
    expect(queryClient.getQueryData(['bars', 'AAPL', '1D'])).toMatchObject({
      pages: [newest, older],
    });
  });

  it('are merged again only when they change', async () => {
    const { result, rerender } = await setUpLoaded();
    const { bars } = result.current;
    await rerender({ raw: 'AAPL', period: '1D' });
    expect(result.current.bars).toBe(bars);
  });
});

it('usePriceHistory names the missing provider', async () => {
  const logged = jest.spyOn(console, 'error').mockImplementation(() => {});
  await expect(
    (async () =>
      renderHook(() => usePriceHistory(AAPL, '1D'), { wrapper: createQueryWrapper().wrapper }))(),
  ).rejects.toThrow('usePriceHistory must be used inside ApplicationProvider');
  logged.mockRestore();
});
