import type { HistoryApi } from '@/api/history/history-api';
import type { BarsPage, HistoryResolution } from '@/domain/history/history';
import { unixSeconds } from '@/domain/time';
import { createHistoryWindows } from '@/query/history/history-window-query-options';
import { AppError } from '@/shared/errors/app-error';
import { DAY, OPEN_TIME } from '@test/fixtures/chart';
import { createBar, createBarsPage, symbol } from '@test/fixtures/domain';
import { captureAppError } from '@test/helpers/capture-error';
import { createTestQueryClient } from '@test/helpers/query';

const AAPL = symbol('AAPL');
const page = createBarsPage(OPEN_TIME, OPEN_TIME + 60, [createBar(OPEN_TIME)]);
const windowOf = (from: number, to: number, resolution: HistoryResolution = '1Min') => ({
  resolution,
  from: unixSeconds(from),
  to: unixSeconds(to),
});

function setUp() {
  const getBars = jest.fn<Promise<BarsPage>, Parameters<HistoryApi['getBars']>>();
  getBars.mockResolvedValue(page);
  const queryClient = createTestQueryClient();
  const windows = createHistoryWindows({ queryClient, api: { getBars } });
  return { getBars, queryClient, windows };
}

it.each([
  ['minutes of the current candle', windowOf(OPEN_TIME, OPEN_TIME + 90)],
  ['days of the current week', windowOf(OPEN_TIME - 4 * DAY, OPEN_TIME, '1Day')],
])('loads the %s', async (_case, window) => {
  const { getBars, windows } = setUp();
  await expect(windows.load(AAPL, window).promise).resolves.toEqual(page);
  expect(getBars.mock.calls.map(([item, request]) => [item, request])).toEqual([[AAPL, window]]);
});

it.each([
  ['an empty window', windowOf(OPEN_TIME, OPEN_TIME)],
  ['a window that ends before it starts', windowOf(OPEN_TIME, OPEN_TIME - 60)],
  ['more than 2,000 bars', windowOf(OPEN_TIME, OPEN_TIME + 2001 * 60)],
  ['more than 2,000 after rounding to whole bars', windowOf(OPEN_TIME + 30, OPEN_TIME + 2000 * 60 + 30)],
])('refuses %s without a request', async (_case, window) => {
  const { getBars, windows } = setUp();
  const error = await captureAppError(windows.load(AAPL, window).promise);
  expect(error).toMatchObject({ kind: 'request', code: 'invalid_window' });
  expect(getBars).not.toHaveBeenCalled();
});

it('accepts exactly 2,000 bars', async () => {
  const { windows } = setUp();
  await expect(
    windows.load(AAPL, windowOf(OPEN_TIME, OPEN_TIME + 2000 * 60)).promise,
  ).resolves.toEqual(page);
});

it('tries again after a passing failure, as every other query does', async () => {
  const { getBars, windows } = setUp();
  getBars.mockRejectedValueOnce(new AppError({ kind: 'network', code: 'offline', message: 'No' }));
  await expect(windows.load(AAPL, windowOf(OPEN_TIME, OPEN_TIME + 60)).promise).resolves.toEqual(page);
  expect(getBars).toHaveBeenCalledTimes(2);
});

it('aborts the request when it is cancelled', async () => {
  const { getBars, windows } = setUp();
  getBars.mockReturnValue(new Promise(() => {}));
  const request = windows.load(AAPL, windowOf(OPEN_TIME, OPEN_TIME + 60));
  const settled = request.promise.catch(() => 'cancelled');
  await Promise.resolve();
  request.cancel();
  await expect(settled).resolves.toBe('cancelled');
  expect(getBars.mock.lastCall?.[2]?.aborted).toBe(true);
});

it('loads again each time and keeps nothing afterwards', async () => {
  const { getBars, windows, queryClient } = setUp();
  const window = windowOf(OPEN_TIME, OPEN_TIME + 60);
  await windows.load(AAPL, window).promise;
  await windows.load(AAPL, window).promise;
  expect(getBars).toHaveBeenCalledTimes(2);
  await new Promise((resolve) => setTimeout(resolve, 5));
  expect(queryClient.getQueryCache().getAll()).toEqual([]);
});

it('loads a period again', async () => {
  const { windows, queryClient } = setUp();
  const invalidate = jest.spyOn(queryClient, 'invalidateQueries');
  await windows.reloadPeriod(AAPL, '1D');
  expect(invalidate).toHaveBeenCalledWith({ queryKey: ['bars', 'AAPL', '1D'], exact: true });
});
