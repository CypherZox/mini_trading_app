import { act, render, userEvent, waitFor } from '@testing-library/react-native';
import type { PropsWithChildren } from 'react';
import { SafeAreaProvider } from 'react-native-safe-area-context';

import { StockDetailScreen } from '@/components/detail/stock-detail-screen';
import { unixMilliseconds } from '@/domain/time';
import { useQuoteSubscriptions } from '@/hooks/streaming/use-quote-subscriptions';
import { chartDom } from '@test/fakes/fake-chart-dom';
import { FIVE_MINUTES, OPEN_TIME, ohlc, point } from '@test/fixtures/chart';
import { createLiveQuote, symbol } from '@test/fixtures/domain';
import { barsMessage, createLiveCandle } from '@test/fixtures/stream-bars';
import { createTestApplication } from '@test/helpers/application';
import { settlePromises } from '@test/helpers/settle';

jest.mock('@/components/chart/stock-chart-dom', () =>
  jest.requireActual('@test/fakes/fake-chart-dom'),
);
afterEach(() => chartDom.reset());

type Prices = readonly [number, number, number, number];
const AAPL = symbol('AAPL');
const BARS = 'GET /v1/instruments/AAPL/bars';
const ALL = ['prices', 'quotes', 'bars'];
const METRICS = {
  frame: { x: 0, y: 0, width: 390, height: 844 },
  insets: { top: 0, left: 0, right: 0, bottom: 0 },
};

/** Every minute from 40 minutes before OPEN_TIME. The backend's bars are made of these. */
const PRICES = Array.from({ length: 60 }, (_, index): Prices => {
  const open = 100 + (index % 7);
  return [open, open + 3, open - 2, open + 1];
});
const FIRST = OPEN_TIME - 40 * 60;
const minute = (time: number) => ohlc(time, PRICES[(time - FIRST) / 60]!);

/** What the backend would return for a 5-minute candle of these minutes. */
function fiveMinutes(start: number, end: number) {
  const inside = [];
  for (let time = start; time < Math.min(start + FIVE_MINUTES, end); time += 60) {
    inside.push(minute(time));
  }
  return ohlc(start, [
    inside[0]!.open,
    Math.max(...inside.map(({ high }) => high)),
    Math.min(...inside.map(({ low }) => low)),
    inside.at(-1)!.close,
  ]);
}

const NOW = OPEN_TIME + 130;

async function open() {
  const app = createTestApplication();
  app.timer.advanceBy(NOW * 1000);
  const nowInSeconds = () => app.timer.now() / 1000;

  app.backend.replyTo(BARS, (query) => {
    const period = query.get('period');
    const before = query.get('before');
    const from = before ? FIRST : period === null ? Number(query.get('from')) : OPEN_TIME - 4 * FIVE_MINUTES;
    const to = before ? Number(before) : period === null ? Number(query.get('to')) : nowInSeconds();
    const isMinutes = query.get('resolution') === '1Min';
    const size = isMinutes ? 60 : FIVE_MINUTES;
    const points = [];
    for (let time = Math.max(FIRST, Math.floor(from / size) * size); time < to; time += size) {
      points.push(isMinutes ? minute(time) : fiveMinutes(time, nowInSeconds()));
    }
    const resolution = isMinutes ? '1Min' : '5Min';
    return { symbol: 'AAPL', period, resolution, from, to, hasMore: points.length > 0, points };
  });

  function Page({ isFocused, hasListRow }: { isFocused: boolean; hasListRow: boolean }) {
    useQuoteSubscriptions([AAPL], hasListRow);
    return <StockDetailScreen symbol={AAPL} onBack={() => {}} isFocused={isFocused} />;
  }
  function Wrapper({ children }: PropsWithChildren) {
    const Application = app.wrapper;
    return (
      <SafeAreaProvider initialMetrics={METRICS}>
        <Application>{children}</Application>
      </SafeAreaProvider>
    );
  }
  const screen = await render(<Page isFocused hasListRow={false} />, { wrapper: Wrapper });
  const settle = () =>
    act(async () => {
      for (let turn = 0; turn < 5; turn += 1) await settlePromises();
      app.frames.runFrame();
    });
  const queries = () =>
    app.backend.urls.filter((url) => url.includes('/bars')).map((url) => url.split('?')[1]);

  return {
    ...screen,
    app,
    settle,
    queries,
    minuteQueries: () => queries().filter((query) => query?.includes('1Min')),
    show: (props: { isFocused: boolean; hasListRow: boolean }) => screen.rerender(<Page {...props} />),
    drawReady: () => act(async () => chartDom.props?.onReady()),
    moveTo: (time: number) => app.timer.advanceBy((time - nowInSeconds()) * 1000),
    price: (time: number, price: number) =>
      app.deliver({
        type: 'quotes',
        data: [createLiveQuote({ price, asOf: unixMilliseconds(time * 1000) })],
      }),
    candle: (time: number, overrides = {}) =>
      app.deliver(barsMessage(createLiveCandle({ ...minute(time), ...overrides }))),
  };
}

/** Open, connected, drawn, with the current candle's minutes. */
async function openLive() {
  const page = await open();
  await page.app.becomeReady();
  await page.drawReady();
  await page.settle();
  await waitFor(() => expect(page.queryByText('Catching up…')).toBeNull());
  await page.settle();
  return page;
}

const expected = (end: number, last = OPEN_TIME) => {
  const candles = [];
  for (let time = OPEN_TIME - 4 * FIVE_MINUTES; time <= last; time += FIVE_MINUTES) {
    const { open: first, high, low, close } = fiveMinutes(time, end);
    candles.push(point(time, [first, high, low, close]));
  }
  return candles;
};

it('draws history while there is no stream at all', async () => {
  const page = await open();
  await page.drawReady();
  await page.settle();
  expect(chartDom.points()).toEqual(expected(NOW));
  expect(page.getByText('Connecting to live prices…')).toBeTruthy();
});

it('follows prices, then candles, then a correction', async () => {
  const page = await openLive();
  await page.price(OPEN_TIME + 131, 500);
  expect(chartDom.points().at(-1)).toMatchObject({ time: OPEN_TIME, high: 500, close: 500 });

  page.moveTo(OPEN_TIME + 181);
  await page.candle(OPEN_TIME + 120);
  expect(chartDom.points()).toEqual(expected(OPEN_TIME + 180));

  await page.candle(OPEN_TIME + 60, { high: 103.5, close: 100, revised: true });
  expect(chartDom.points().at(-1)).toMatchObject({ high: expect.any(Number), time: OPEN_TIME });
  expect(chartDom.replaces()).toBeLessThanOrEqual(2);
});

it('draws the same candles from the stream as the backend returns as history', async () => {
  const page = await openLive();
  for (let time = OPEN_TIME + 120; time < OPEN_TIME + 900; time += 60) {
    page.moveTo(time + 61);
    await page.candle(time);
  }
  expect(chartDom.points()).toEqual(expected(OPEN_TIME + 900, OPEN_TIME + 600));
  expect(page.minuteQueries().length).toBeLessThanOrEqual(2);
});

it('restores the candles missed during a lost connection, on one new socket', async () => {
  const page = await openLive();
  await act(async () => page.app.sockets.latest().drop());
  expect(page.getByText('Live updates paused')).toBeTruthy();
  expect(chartDom.points()).toEqual(expected(NOW));

  const later = OPEN_TIME + FIVE_MINUTES + 185;
  await act(async () => page.moveTo(later));
  await page.app.becomeReady();
  await page.settle();
  await page.settle();
  expect(page.queryByText('Live updates paused')).toBeNull();
  expect(chartDom.points()).toEqual(expected(later, OPEN_TIME + FIVE_MINUTES));
  expect(page.app.sockets.openCount()).toBe(1);
});

it('recovers once after the app comes back to the foreground', async () => {
  const page = await openLive();
  await act(async () => page.app.appState.become('background'));
  const later = OPEN_TIME + FIVE_MINUTES + 65;
  await act(async () => page.moveTo(later));
  const before = page.minuteQueries().length;
  await act(async () => page.app.appState.become('active'));
  await page.app.becomeReady();
  await page.settle();
  await page.settle();
  expect(chartDom.points()).toEqual(expected(later, OPEN_TIME + FIVE_MINUTES));
  expect(page.minuteQueries()).toHaveLength(before + 1);
});

it('loads one older page for many reports, and a failed one only on request', async () => {
  const page = await openLive();
  const older = () => page.queries().filter((query) => query?.includes('resolution=5Min'));
  const key = chartDom.props!.olderKey!;
  await act(async () => {
    for (let count = 0; count < 5; count += 1) void chartDom.props?.onNearHistoryStart(key);
  });
  await page.settle();
  expect(older()).toEqual([`resolution=5Min&before=${OPEN_TIME - 4 * FIVE_MINUTES}`]);
  await page.price(OPEN_TIME + 131, 500);
  expect(chartDom.points().at(0)?.time).toBe(FIRST);
  expect(chartDom.points().at(-1)).toMatchObject({ high: 500 });

  page.app.backend.reply(BARS, 400, {
    error: { code: 'invalid_window', message: 'No', requestId: 'R' },
  });
  const nextKey = chartDom.props!.olderKey!;
  expect(nextKey).not.toBe(key);
  await act(async () => chartDom.props?.onNearHistoryStart(nextKey));
  await page.settle();
  expect(page.getByText("Couldn't load older prices")).toBeTruthy();
  await act(async () => chartDom.props?.onNearHistoryStart(nextKey));
  await page.settle();
  expect(older()).toHaveLength(2);

  page.app.backend.reply(BARS, 200, {
    symbol: 'AAPL',
    period: null,
    resolution: '5Min',
    from: FIRST - 57600,
    to: FIRST,
    hasMore: false,
    points: [],
  });
  await userEvent.setup().press(page.getByRole('button', { name: 'Try again' }));
  await page.settle();
  expect(older()).toHaveLength(3);
  await act(async () => chartDom.props?.onHistoryEdge(FIRST));
  expect(page.getByText('No older prices')).toBeTruthy();
  expect(chartDom.props?.olderKey).toBeNull();
});

it('releases its channels when another page covers it, but not the price of a list row', async () => {
  const page = await openLive();
  expect(page.app.subscriptions()).toEqual([
    { type: 'subscribe', symbols: ['AAPL'], channels: ALL },
  ]);
  await page.show({ isFocused: true, hasListRow: true });
  await page.show({ isFocused: false, hasListRow: true });
  await page.settle();
  expect(page.app.subscriptions().at(-1)).toEqual({
    type: 'unsubscribe',
    symbols: ['AAPL'],
    channels: ['quotes', 'bars'],
  });
  await page.show({ isFocused: true, hasListRow: true });
  await page.settle();
  expect(page.app.subscriptions().at(-1)).toEqual({
    type: 'subscribe',
    symbols: ['AAPL'],
    channels: ['quotes', 'bars'],
  });
  expect(page.app.sockets.sockets).toHaveLength(1);
});

it('shows a refused channel, keeps the price moving, and asks again on the next visit', async () => {
  const page = await openLive();
  await page.app.deliver({
    type: 'error',
    code: 'symbol_limit',
    message: 'Full',
    symbols: ['AAPL'],
    channel: 'bars',
  });
  expect(page.getByText('Live candles unavailable')).toBeTruthy();
  await page.price(OPEN_TIME + 131, 500);
  expect(page.getByText('$500.00')).toBeTruthy();
  expect(chartDom.points().at(-1)).toMatchObject({ high: 500 });

  await page.show({ isFocused: false, hasListRow: false });
  await page.settle();
  await page.show({ isFocused: true, hasListRow: false });
  await page.settle();
  expect(page.app.subscriptions().at(-1)).toMatchObject({ type: 'subscribe', channels: ALL });
  expect(page.queryByText('Live candles unavailable')).toBeNull();
});

it('keeps one socket and no history outside Query, and leaves nothing behind', async () => {
  const page = await openLive();
  const user = userEvent.setup();
  for (const name of ['1W', '1D', '1W', '1D']) await user.press(page.getByRole('tab', { name }));
  await page.settle();
  expect(page.app.sockets.sockets).toHaveLength(1);
  expect(page.app.subscriptions()).toHaveLength(1);
  expect(chartDom.batches.at(-1)).toMatchObject({ selection: 'AAPL|1D' });
  await page.price(OPEN_TIME + 131, 500);
  await page.unmount();
  expect(page.app.leftovers()).toEqual({ sockets: 0, listeners: 0, timers: 0, frames: 0 });
});
