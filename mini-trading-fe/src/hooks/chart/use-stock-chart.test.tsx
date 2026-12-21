import { act, renderHook, waitFor } from '@testing-library/react-native';
import { useEffect } from 'react';

import type { HistoryPeriod } from '@/domain/history/history';
import type { ChartBatch } from '@/domain/chart/chart-batch';
import { useStockChart } from '@/hooks/chart/use-stock-chart';
import { periodBarsResponse } from '@test/fixtures/api-responses';
import { symbol } from '@test/fixtures/domain';
import { createTestApplication } from '@test/helpers/application';
import { settlePromises } from '@test/helpers/settle';

const PERIODS = ['1D', '1W', '1M', '3M', '1Y', '5Y'] as const;

async function setUp(period: HistoryPeriod = '1D') {
  const app = createTestApplication();
  const batches: ChartBatch[] = [];
  const hook = await renderHook(
    (props: { raw: string; period: HistoryPeriod }) => {
      const chart = useStockChart(symbol(props.raw), props.period, true);
      const { attach } = chart;
      // As the chart does, so that another symbol's session is listened to as well.
      useEffect(() => attach((batch) => batches.push(batch)), [attach]);
      return chart;
    },
    { wrapper: app.wrapper, initialProps: { raw: 'AAPL', period } },
  );
  const requests = () =>
    app.backend.urls
      .filter((url) => url.includes('/bars'))
      .map((url) => url.replace('https://api.test/v1/instruments/', ''));
  const frame = () => act(async () => app.frames.runFrame());
  const loadOlder = () => act(async () => hook.result.current.loadOlder());
  return { app, ...hook, batches, requests, frame, loadOlder };
}

it.each(PERIODS)('asks for %s by its period only', async (period) => {
  const { result, requests } = await setUp(period);
  await waitFor(() => expect(result.current.bars).toHaveLength(1));
  expect(requests()[0]).toBe(`AAPL/bars?period=${period}`);
});

it('gives a key for the next older page only while it can be asked for', async () => {
  const { app, result, loadOlder } = await setUp();
  expect(result.current.olderKey).toBeNull();
  await waitFor(() => expect(result.current.olderKey).toBe(`AAPL|1D|${periodBarsResponse.from}`));

  // An empty page is not the end: the key still changes, so that the chart may ask again.
  app.backend.reply('GET /v1/instruments/AAPL/bars', 200, {
    ...periodBarsResponse,
    period: null,
    from: periodBarsResponse.from - 57600,
    to: periodBarsResponse.from,
    points: [],
  });
  await loadOlder();
  await waitFor(() => expect(result.current.olderKey).toBe(`AAPL|1D|${periodBarsResponse.from - 57600}`));
  expect(result.current.hasOlder).toBe(true);

  app.backend.reply('GET /v1/instruments/AAPL/bars', 400, {
    error: { code: 'window_too_large', message: 'No', requestId: 'R' },
  });
  await loadOlder();
  await waitFor(() => expect(result.current.olderError).not.toBeNull());
  expect(result.current.olderKey).toBeNull();
});

it('gives no key to a page that is not in front', async () => {
  const app = createTestApplication();
  const { result } = await renderHook(() => useStockChart(symbol('AAPL'), '1D', false), {
    wrapper: app.wrapper,
  });
  await waitFor(() => expect(result.current.bars).toHaveLength(1));
  expect(result.current.olderKey).toBeNull();
});

it('shows only the current selection after quick changes', async () => {
  const { rerender, batches, frame, result } = await setUp();
  await rerender({ raw: 'MSFT', period: '1D' });
  await rerender({ raw: 'AAPL', period: '1W' });
  await rerender({ raw: 'AAPL', period: '1D' });
  await waitFor(() => expect(result.current.bars).toHaveLength(1));
  await act(settlePromises);
  await frame();
  expect(batches.at(-1)).toMatchObject({ kind: 'replace', selection: 'AAPL|1D' });
});

it('releases its frame when it unmounts', async () => {
  const { app, unmount, result } = await setUp();
  await waitFor(() => expect(result.current.bars).toHaveLength(1));
  await unmount();
  expect(app.leftovers()).toEqual({ sockets: 0, listeners: 0, timers: 0, frames: 0 });
});
