import type { ChartBatch } from '@/domain/chart/chart-batch';
import type { LiveCandle } from '@/domain/chart/live-candle';
import { toChartPoints } from '@/domain/chart/to-chart-points';
import type { Bar, BarsPage, HistoryResolution, HistoryWindow } from '@/domain/history/history';
import type { LiveQuote } from '@/domain/quotes/live-quote';
import { unixMilliseconds, unixSeconds } from '@/domain/time';
import { createConnectionStore } from '@/stores/connection/connection-store';
import { createChartCoordinator } from '@/streaming/chart/chart-coordinator';
import type { ConnectionListener } from '@/streaming/connection/connection-manager';
import type { MarketMessage, StreamErrorMessage } from '@/streaming/protocol/messages';
import { createManualFrames } from '@test/fakes/manual-frames';
import { createBarSeries, DAY, FIVE_MINUTES, OPEN_TIME, ohlc, point } from '@test/fixtures/chart';
import { createBarsPage, createLiveQuote, symbol } from '@test/fixtures/domain';
import { createLiveCandle } from '@test/fixtures/stream-bars';
import { createChartClock } from '@test/helpers/chart-clock';
import { createDeferred, type Deferred } from '@test/helpers/deferred';
import { settlePromises } from '@test/helpers/settle';

const AAPL = symbol('AAPL');
type Prices = readonly [number, number, number, number];

/** The current 5-minute candle starts at OPEN_TIME, and it is 2 minutes and 10 seconds old. */
const NOW = OPEN_TIME + 130;
const PREVIOUS = OPEN_TIME - FIVE_MINUTES;

function setUp({ isReady = true, now = NOW } = {}) {
  const frames = createManualFrames();
  const clock = createChartClock(now);
  const store = createConnectionStore();
  if (isReady) store.setState({ connection: 'ready', upstream: 'live' });
  const listeners = new Set<ConnectionListener>();
  const requests: (Deferred<BarsPage> & { window: HistoryWindow; isCancelled: boolean })[] = [];
  const reloads: Deferred<void>[] = [];
  const batches: ChartBatch[] = [];
  const chart = new Map<number, unknown>();

  const coordinator = createChartCoordinator({
    symbol: AAPL,
    connection: {
      subscribe(listener) {
        listeners.add(listener);
        return () => void listeners.delete(listener);
      },
    },
    connectionStore: store,
    windows: {
      load(_symbol, window) {
        const request = { ...createDeferred<BarsPage>(), window, isCancelled: false };
        requests.push(request);
        return {
          promise: request.promise,
          cancel: () => {
            request.isCancelled = true;
          },
        };
      },
      reloadPeriod() {
        const reload = createDeferred<void>();
        reloads.push(reload);
        return reload.promise;
      },
    },
    scheduleFrame: frames.scheduleFrame,
    now: clock.now,
  });

  coordinator.attach((batch) => {
    batches.push(batch);
    if (batch.kind === 'replace') {
      chart.clear();
      for (const item of batch.points) chart.set(item.time, item);
      return;
    }
    for (const { kind, point: item } of batch.operations) {
      const last = [...chart.keys()].at(-1) ?? -Infinity;
      const isAccepted = kind === 'updateLast' ? item.time >= last : chart.has(item.time);
      if (!isAccepted) throw new Error(`The library refuses ${kind} at ${item.time}`);
      chart.set(item.time, item);
    }
  });

  const receive = (message: MarketMessage) => {
    for (const listener of [...listeners]) listener.onMessage(message);
  };
  const harness = {
    coordinator,
    frames,
    clock,
    store,
    batches,
    requests,
    reloads,
    listenerCount: () => listeners.size,
    receive,
    price: (time: number, price: number, overrides: Partial<LiveQuote> = {}) =>
      receive({
        type: 'quotes',
        quotes: [createLiveQuote({ price, asOf: unixMilliseconds(time * 1000), ...overrides })],
      }),
    candle: (time: number, prices: Prices, overrides: Partial<LiveCandle> = {}) =>
      receive({ type: 'bars', candles: [createLiveCandle({ ...ohlc(time, prices), ...overrides })] }),
    load(bars: readonly Bar[], resolution: HistoryResolution = '5Min') {
      const period = { '5Min': '1D', '30Min': '1W', '1Hour': '1M', '1Day': '3M', '1Week': '5Y' } as const;
      coordinator.setHistory(period[resolution as keyof typeof period], { bars, resolution });
    },
    /** Answers the newest window request with these bars. */
    async answer(bars: readonly Bar[], moved: Partial<BarsPage> = {}) {
      const request = requests.at(-1)!;
      const { from, to, resolution } = request.window;
      request.resolve({ ...createBarsPage(from, to, bars), resolution, ...moved });
      await settlePromises();
    },
    async fail() {
      requests.at(-1)!.reject(new Error('No'));
      await settlePromises();
    },
    windows: () => requests.map(({ window }) => [window.resolution, window.from, window.to]),
    frame: () => frames.runFrame(),
    /** What the chart shows after the next frame. */
    shown() {
      frames.runFrame();
      return [...chart.values()];
    },
    take() {
      frames.runFrame();
      return batches.splice(0);
    },
    disconnect() {
      store.setState({ connection: 'reconnecting', upstream: 'unknown' });
      for (const listener of [...listeners]) listener.onDisconnected();
    },
    connect() {
      store.setState({ connection: 'ready', upstream: 'live' });
      for (const listener of [...listeners]) listener.onReady();
    },
  };
  return harness;
}

const HISTORY = [ohlc(PREVIOUS, [10, 12, 9, 11]), ohlc(OPEN_TIME, [11, 12, 10, 11])];
const MINUTES = [ohlc(OPEN_TIME, [11, 12, 10, 11]), ohlc(OPEN_TIME + 60, [11, 11.5, 10.5, 11])];

/** Open on 1D, with the current candle's two finished minutes loaded. */
async function setUpLive() {
  const harness = setUp();
  harness.coordinator.start();
  harness.load(HISTORY);
  await harness.answer(MINUTES);
  harness.take();
  return harness;
}

describe('history', () => {
  it('is drawn as soon as it loads, without a connection or minutes', () => {
    const { coordinator, take, load } = setUp({ isReady: false });
    coordinator.start();
    coordinator.setHistory('1D', null);
    expect(take()).toMatchObject([{ kind: 'replace', points: [] }]);
    load(HISTORY);
    expect(take()).toEqual([
      {
        kind: 'replace',
        datasetId: expect.any(String),
        selection: 'AAPL|1D',
        isIntraday: true,
        points: toChartPoints(HISTORY),
      },
    ]);
  });

  it('grows with an older page in the same dataset, and is sent once', async () => {
    const { take, load } = await setUpLive();
    const longer = [...createBarSeries(3, PREVIOUS - FIVE_MINUTES), ...HISTORY];
    load(longer);
    load(longer);
    const batches = take();
    expect(batches).toMatchObject([{ kind: 'replace', points: { length: 5 } }]);
    load(longer);
    expect(take()).toEqual([]);
  });

  it('starts a new dataset for another period and for a return to the first one', () => {
    const { coordinator, take } = setUp();
    coordinator.start();
    const ids = (['1D', '1Y', '1D'] as const).map((period) => {
      coordinator.setHistory(period, { bars: HISTORY, resolution: '5Min' });
      return take().at(-1)?.datasetId;
    });
    expect(new Set(ids).size).toBe(3);
  });

  it('is sent again, with live changes, to a chart that was made again', async () => {
    const { coordinator, frame, price } = await setUpLive();
    price(OPEN_TIME + 125, 20);
    frame();
    const again: ChartBatch[] = [];
    coordinator.attach((batch) => again.push(batch));
    frame();
    expect(again).toMatchObject([{ kind: 'replace', points: [{}, { high: 20, close: 20 }] }]);
  });

  it('leaves no frame, request or listener behind, and can be started again', () => {
    const { coordinator, take, frames, load, listenerCount, requests, price } = setUp();
    coordinator.start();
    coordinator.start();
    load(HISTORY);
    expect(listenerCount()).toBe(1);
    coordinator.stop();
    expect(frames.pendingCount()).toBe(0);
    expect(listenerCount()).toBe(0);
    expect(requests[0]?.isCancelled).toBe(true);
    price(OPEN_TIME + 125, 20);
    load([...HISTORY]);
    expect(take()).toEqual([]);

    coordinator.start();
    expect(take()).toMatchObject([{ kind: 'replace', points: { length: 2 } }]);
    expect(requests).toHaveLength(2);
  });
});

describe('joining history and live data', () => {
  it('loads the minutes of the current candle, up to now', () => {
    const { coordinator, load, windows } = setUp();
    coordinator.start();
    load(HISTORY);
    expect(windows()).toEqual([['1Min', OPEN_TIME, NOW]]);
  });

  it('holds prices and candles until history and minutes are there', async () => {
    const { coordinator, price, candle, load, answer, shown } = setUp();
    coordinator.start();
    coordinator.setHistory('1D', null);
    price(OPEN_TIME + 121, 30);
    candle(OPEN_TIME + 60, [11, 25, 11, 24]);
    expect(shown()).toEqual([]);
    load(HISTORY);
    expect(shown()).toEqual(toChartPoints(HISTORY));

    // The answer is older than the candle that arrived while it was on its way.
    await answer(MINUTES);
    expect(shown()).toEqual([
      point(PREVIOUS, [10, 12, 9, 11]),
      point(OPEN_TIME, [11, 30, 10, 30]),
    ]);
  });

  it('builds the current candle from its minutes, instead of adding to the partial bar', async () => {
    const { coordinator, load, answer, shown } = setUp();
    coordinator.start();
    load([HISTORY[0]!, ohlc(OPEN_TIME, [11, 99, 1, 50])]);
    await answer(MINUTES);
    expect(shown().at(-1)).toEqual(point(OPEN_TIME, [11, 12, 10, 11]));
  });

  it('continues the open minute from what the server already knew of it', async () => {
    const { coordinator, load, answer, price, shown } = setUp();
    coordinator.start();
    load(HISTORY);
    await answer([...MINUTES, ohlc(OPEN_TIME + 120, [11, 14, 11, 13])]);
    expect(shown().at(-1)).toEqual(point(OPEN_TIME, [11, 14, 10, 13]));
    // Still open, so prices move it and its candle replaces it.
    price(OPEN_TIME + 131, 12);
    expect(shown().at(-1)).toEqual(point(OPEN_TIME, [11, 14, 10, 12]));
  });

  it('keeps the bar when the server moved the window away from the candle’s start', async () => {
    const { coordinator, load, answer, shown } = setUp();
    coordinator.start();
    load(HISTORY);
    await answer([ohlc(OPEN_TIME + 60, [0, 0, 0, 0])], { from: unixSeconds(OPEN_TIME + 60) });
    expect(shown()).toEqual(toChartPoints(HISTORY));
  });

  it('never applies live data of another symbol', async () => {
    const { price, candle, take } = await setUpLive();
    price(OPEN_TIME + 125, 20, { symbol: symbol('MSFT') });
    candle(OPEN_TIME + 120, [1, 1, 1, 1], { symbol: symbol('MSFT') });
    expect(take()).toEqual([]);
  });

  it('ignores a late answer for an earlier selection, also after returning to it', async () => {
    const { coordinator, load, requests, shown } = setUp();
    coordinator.start();
    load(HISTORY);
    load(HISTORY, '30Min');
    load(HISTORY);
    expect(requests.map(({ isCancelled }) => isCancelled)).toEqual([true, true, false]);
    requests[0]!.resolve(
      createBarsPage(OPEN_TIME, NOW, [ohlc(OPEN_TIME, [99, 99, 99, 99])]),
    );
    await settlePromises();
    expect(shown()).toEqual(toChartPoints(HISTORY));
  });

  it('keeps applying live data while older history loads and arrives', async () => {
    const { price, load, shown } = await setUpLive();
    price(OPEN_TIME + 125, 20);
    load([ohlc(PREVIOUS - FIVE_MINUTES, [1, 2, 1, 2]), ...HISTORY]);
    price(OPEN_TIME + 126, 21);
    expect(shown()).toEqual([
      point(PREVIOUS - FIVE_MINUTES, [1, 2, 1, 2]),
      point(PREVIOUS, [10, 12, 9, 11]),
      point(OPEN_TIME, [11, 21, 10, 21]),
    ]);
  });

  it('goes on with history and later candles when the minutes cannot be loaded', async () => {
    const { coordinator, load, fail, shown, clock, price, requests } = setUp();
    coordinator.start();
    load(HISTORY);
    await fail();
    expect(coordinator.getState().recovery).toBe('failed');
    price(OPEN_TIME + 125, 99);
    // The start of this candle is unknown, so it isn't guessed.
    expect(shown()).toEqual(toChartPoints(HISTORY));
    expect(requests).toHaveLength(1);

    clock.set(OPEN_TIME + FIVE_MINUTES + 1);
    price(OPEN_TIME + FIVE_MINUTES, 15);
    expect(shown().at(-1)).toEqual(point(OPEN_TIME + FIVE_MINUTES, [15, 15, 15, 15]));
  });

  it('asks for the minutes again when the next one finishes after a failure', async () => {
    const { coordinator, load, fail, answer, candle, windows, shown } = setUp();
    coordinator.start();
    load(HISTORY);
    await fail();
    candle(OPEN_TIME + 120, [11, 13, 11, 13]);
    expect(windows()).toHaveLength(2);
    await answer(MINUTES);
    expect(shown().at(-1)).toEqual(point(OPEN_TIME, [11, 13, 10, 13]));
    expect(coordinator.getState().recovery).toBe('none');
  });

  it('does not loop when candles waited for minutes that failed', async () => {
    const { coordinator, load, fail, candle, requests } = setUp();
    coordinator.start();
    load(HISTORY);
    candle(OPEN_TIME + 60, [11, 13, 11, 13]);
    await fail();
    expect(requests).toHaveLength(1);
  });
});

describe('live candles', () => {
  it('moves only the open minute with prices', async () => {
    const { price, take } = await setUpLive();
    price(OPEN_TIME + 121, 13);
    price(OPEN_TIME + 122, 8);
    price(OPEN_TIME + 123, 9);
    expect(take()).toMatchObject([
      { kind: 'update', operations: [{ kind: 'updateLast', point: point(OPEN_TIME, [11, 13, 8, 9]) }] },
    ]);
  });

  it('replaces the open minute completely with its candle', async () => {
    const { price, candle, shown } = await setUpLive();
    price(OPEN_TIME + 121, 50);
    price(OPEN_TIME + 122, 1);
    expect(shown().at(-1)).toEqual(point(OPEN_TIME, [11, 50, 1, 1]));
    candle(OPEN_TIME + 120, [11, 12.5, 10.8, 12]);
    expect(shown().at(-1)).toEqual(point(OPEN_TIME, [11, 12.5, 10, 12]));
    // A price of that minute that arrives now is too late.
    price(OPEN_TIME + 123, 60);
    expect(shown().at(-1)).toEqual(point(OPEN_TIME, [11, 12.5, 10, 12]));
  });

  it('keeps a finished minute from prices until its candle arrives', async () => {
    const { clock, price, shown } = await setUpLive();
    price(OPEN_TIME + 170, 30);
    clock.set(OPEN_TIME + 181);
    price(OPEN_TIME + 180, 12);
    expect(shown().at(-1)).toEqual(point(OPEN_TIME, [11, 30, 10, 12]));
  });

  it('starts the next candle, and leaves a gap where nothing was traded', async () => {
    const { clock, candle, take } = await setUpLive();
    clock.set(OPEN_TIME + 3 * FIVE_MINUTES);
    const later = OPEN_TIME + 2 * FIVE_MINUTES;
    candle(later, [20, 21, 19, 20]);
    expect(take()).toMatchObject([
      { kind: 'update', operations: [{ kind: 'updateLast', point: point(later, [20, 21, 19, 20]) }] },
    ]);
  });

  it('applies a correction at its own time, also when it lowers the high', async () => {
    const { clock, candle, take, requests } = await setUpLive();
    const next = OPEN_TIME + FIVE_MINUTES;
    candle(OPEN_TIME + 120, [11, 40, 11, 12]);
    clock.set(next + 61);
    candle(next, [12, 13, 12, 13]);
    take();

    candle(OPEN_TIME + 120, [11, 12.5, 11, 12], { revised: true });
    expect(take()).toMatchObject([
      {
        kind: 'update',
        operations: [{ kind: 'updateHistorical', point: point(OPEN_TIME, [11, 12.5, 10, 12]) }],
      },
    ]);
    expect(requests).toHaveLength(1);
  });

  it('loads the minutes of an older candle that is corrected', async () => {
    const { candle, windows, answer, take } = await setUpLive();
    candle(PREVIOUS + 60, [10, 10.5, 10, 10.2], { revised: true });
    candle(PREVIOUS + 120, [10, 10.6, 10, 10.4], { revised: true });
    expect(windows().slice(1)).toEqual([['1Min', PREVIOUS, OPEN_TIME]]);
    await answer([
      ohlc(PREVIOUS, [10, 10.1, 9.9, 10]),
      ohlc(PREVIOUS + 60, [10, 12, 9, 11]),
      ohlc(OPEN_TIME, [0, 0, 0, 0]),
    ]);
    expect(take()).toMatchObject([
      {
        kind: 'update',
        operations: [{ kind: 'updateHistorical', point: point(PREVIOUS, [10, 10.6, 9.9, 10.4]) }],
      },
    ]);
  });

  it('keeps an older candle when its minutes cannot be loaded', async () => {
    const { candle, fail, take } = await setUpLive();
    candle(PREVIOUS + 60, [10, 10.5, 10, 10.2], { revised: true });
    await fail();
    expect(take()).toEqual([]);
  });

  it('ignores a correction from before the loaded history', async () => {
    const { candle, requests, take } = await setUpLive();
    candle(PREVIOUS - DAY, [1, 1, 1, 1], { revised: true });
    expect(requests).toHaveLength(1);
    expect(take()).toEqual([]);
  });

  it('adds a candle that history lacks by drawing everything again', async () => {
    const { candle, answer, take, coordinator } = setUp();
    coordinator.start();
    const before = PREVIOUS - FIVE_MINUTES;
    coordinator.setHistory('1D', { bars: [ohlc(before, [1, 2, 1, 2]), HISTORY[1]!], resolution: '5Min' });
    await answer(MINUTES);
    take();
    candle(PREVIOUS, [10, 11, 10, 11]);
    await answer([]);
    expect(take()).toMatchObject([
      { kind: 'replace', points: [{ time: before }, { time: PREVIOUS }, { time: OPEN_TIME }] },
    ]);
  });

  it('holds a bounded number of minutes, and can still correct the candle before', async () => {
    const { candle, clock, frame, shown, requests } = await setUpLive();
    for (let minute = 2; minute < 600; minute += 1) {
      clock.set(OPEN_TIME + (minute + 1) * 60);
      candle(OPEN_TIME + minute * 60, [11, 12, 10, 11]);
      frame();
    }
    // Minute 595 starts the current candle, and the one before is still held.
    candle(OPEN_TIME + 590 * 60, [11, 77, 10, 11], { revised: true });
    expect(shown().at(-2)).toEqual(point(OPEN_TIME + 590 * 60, [11, 77, 10, 11]));
    expect(requests).toHaveLength(1);
    // An older one isn't, so it is loaded.
    candle(OPEN_TIME + 300 * 60, [11, 77, 10, 11], { revised: true });
    expect(requests).toHaveLength(2);
  });
});

describe('days and weeks', () => {
  const DAY_START = OPEN_TIME - 10 * 3600;
  const daily = (time: number, prices: Prices) =>
    createLiveCandle({ ...ohlc(time, prices), kind: 'daily' });

  it('shows the running day, and not prices, on a daily chart', async () => {
    const { coordinator, load, receive, price, take, requests } = setUp();
    coordinator.start();
    load([ohlc(DAY_START - DAY, [9, 10, 8, 9]), ohlc(DAY_START, [10, 11, 9, 10])], '1Day');
    expect(requests).toHaveLength(0);
    expect(take()).toMatchObject([{ kind: 'replace', isIntraday: false }]);

    receive({ type: 'bars', candles: [daily(DAY_START, [10, 15, 9, 14])] });
    receive({ type: 'bars', candles: [createLiveCandle(ohlc(OPEN_TIME, [1, 99, 1, 1]))] });
    price(OPEN_TIME + 125, 99);
    expect(take()).toMatchObject([
      { operations: [{ kind: 'updateLast', point: point(DAY_START, [10, 15, 9, 14]) }] },
    ]);
  });

  it('combines the days of the week, replacing today', async () => {
    const { coordinator, load, receive, answer, shown, windows } = setUp();
    coordinator.start();
    // OPEN_TIME is a Friday.
    const monday = DAY_START - 4 * DAY;
    load([ohlc(monday - 7 * DAY, [5, 6, 4, 5]), ohlc(monday, [10, 11, 9, 10])], '1Week');
    expect(windows()).toEqual([['1Day', monday, NOW]]);
    receive({ type: 'bars', candles: [daily(DAY_START, [12, 20, 12, 19])] });
    await answer([
      ohlc(monday, [10, 11, 9, 10.5]),
      ohlc(monday + DAY, [10.5, 12, 8, 12]),
      ohlc(DAY_START, [12, 13, 12, 12.5]),
    ]);
    expect(shown()).toEqual([
      point(monday - 7 * DAY, [5, 6, 4, 5]),
      point(monday, [10, 20, 8, 19]),
    ]);
  });
});

describe('frames', () => {
  it('sends one batch for many prices', async () => {
    const { price, batches, frames } = await setUpLive();
    for (let index = 0; index < 500; index += 1) price(OPEN_TIME + 120 + index / 100, 10 + index);
    expect(frames.pendingCount()).toBe(1);
    expect(batches).toHaveLength(0);
    frames.runFrame();
    expect(batches).toHaveLength(1);
    expect(batches[0]).toMatchObject({ operations: [{ point: { high: 509, close: 509 } }] });
    expect(frames.pendingCount()).toBe(0);
  });

  it('keeps every candle of one frame, each in its latest version, oldest first', async () => {
    const { candle, clock, take } = await setUpLive();
    clock.set(OPEN_TIME + 4 * FIVE_MINUTES);
    const times = [1, 2, 3].map((count) => OPEN_TIME + count * FIVE_MINUTES);
    for (const time of times) candle(time, [1, 5, 1, 2]);
    candle(times[0]!, [1, 3, 1, 2], { revised: true });
    candle(OPEN_TIME + 120, [11, 14, 11, 14]);
    expect(take()).toMatchObject([
      {
        kind: 'update',
        operations: [
          { kind: 'updateLast', point: point(OPEN_TIME, [11, 14, 10, 14]) },
          { kind: 'updateLast', point: point(times[0]!, [1, 3, 1, 2]) },
          { kind: 'updateLast', point: point(times[1]!, [1, 5, 1, 2]) },
          { kind: 'updateLast', point: point(times[2]!, [1, 5, 1, 2]) },
        ],
      },
    ]);
  });

  it('sends nothing when the candle looks the same', async () => {
    const { price, take } = await setUpLive();
    price(OPEN_TIME + 121, 11);
    take();
    price(OPEN_TIME + 122, 11);
    expect(take()).toEqual([]);
  });

  it('never sends the whole dataset for a price or a finished minute', async () => {
    const { price, candle, frame, batches, clock } = await setUpLive();
    for (let minute = 2; minute < 60; minute += 1) {
      clock.set(OPEN_TIME + minute * 60 + 30);
      price(OPEN_TIME + minute * 60 + 1, 10 + minute);
      frame();
      clock.set(OPEN_TIME + minute * 60 + 61);
      candle(OPEN_TIME + minute * 60, [10, 80, 10, 10 + minute]);
      frame();
    }
    expect(batches.length).toBeGreaterThan(50);
    expect(batches.every((batch) => batch.kind === 'update' && batch.operations.length === 1)).toBe(true);
  });
});

describe('recovery', () => {
  it('keeps history while disconnected, then loads what was missed', async () => {
    const { coordinator, disconnect, connect, clock, windows, answer, shown } = await setUpLive();
    const before = shown();
    disconnect();
    expect(coordinator.getState()).toMatchObject({ connection: 'interrupted' });
    expect(shown()).toEqual(before);

    const next = OPEN_TIME + FIVE_MINUTES;
    clock.set(next + 130);
    connect();
    expect(coordinator.getState()).toMatchObject({ connection: 'live', recovery: 'loading' });
    // From the last minute held, which may have been corrected meanwhile.
    expect(windows().at(-1)).toEqual(['1Min', OPEN_TIME + 60, next + 130]);
    await answer([
      ohlc(OPEN_TIME + 60, [11, 11.2, 10.5, 11]),
      ohlc(OPEN_TIME + 240, [11, 16, 11, 15]),
      ohlc(next, [15, 17, 15, 16]),
      ohlc(next + 60, [16, 18, 16, 17]),
    ]);
    expect(coordinator.getState()).toMatchObject({ connection: 'live', recovery: 'none' });
    expect(shown()).toEqual([
      point(PREVIOUS, [10, 12, 9, 11]),
      point(OPEN_TIME, [11, 16, 10, 15]),
      point(next, [15, 18, 15, 17]),
    ]);
  });

  it('loads what was missed when the market data returns on the same connection', async () => {
    const { coordinator, store, windows, clock } = await setUpLive();
    store.setState({ upstream: 'reconnecting' });
    expect(coordinator.getState().connection).toBe('interrupted');
    clock.set(NOW + 120);
    store.setState({ upstream: 'live' });
    expect(coordinator.getState()).toMatchObject({ connection: 'live', recovery: 'loading' });
    expect(windows()).toHaveLength(2);
  });

  it('applies what arrives while it loads, after the answer', async () => {
    const { disconnect, connect, candle, answer, shown, clock } = await setUpLive();
    disconnect();
    clock.set(OPEN_TIME + 200);
    connect();
    candle(OPEN_TIME + 120, [11, 13, 11, 13]);
    await answer([...MINUTES.slice(1), ohlc(OPEN_TIME + 120, [11, 99, 11, 99])]);
    expect(shown().at(-1)).toEqual(point(OPEN_TIME, [11, 13, 10, 13]));
  });

  it('has one load running when several causes overlap', async () => {
    const { disconnect, connect, store, requests, answer, shown } = await setUpLive();
    disconnect();
    connect();
    store.setState({ upstream: 'reconnecting' });
    store.setState({ upstream: 'live' });
    expect(requests.slice(1).map(({ isCancelled }) => isCancelled)).toEqual([true, false]);
    await answer(MINUTES);
    expect(shown().at(-1)).toEqual(point(OPEN_TIME, [11, 12, 10, 11]));
    expect(requests).toHaveLength(3);
  });

  it('loads the minutes since the first try when the connection was ready only later', async () => {
    const { coordinator, load, answer, connect, windows, clock } = setUp({ isReady: false });
    coordinator.start();
    expect(coordinator.getState().connection).toBe('connecting');
    load(HISTORY);
    await answer(MINUTES);
    clock.set(NOW + 5);
    connect();
    expect(windows()).toEqual([
      ['1Min', OPEN_TIME, NOW],
      ['1Min', OPEN_TIME + 60, NOW + 5],
    ]);
  });

  it('loads the period again after a gap that is too long for one window', async () => {
    const { coordinator, disconnect, connect, clock, reloads, requests, load, windows, answer } =
      await setUpLive();
    disconnect();
    const monday = OPEN_TIME + 3 * DAY;
    clock.set(monday + 70);
    connect();
    expect(reloads).toHaveLength(1);
    expect(requests).toHaveLength(1);
    reloads[0]!.resolve();
    await settlePromises();
    // History has no bar near now yet, so only the current candle's minutes are loaded.
    expect(windows().at(-1)).toEqual(['1Min', monday, monday + 70]);
    load([...HISTORY, ohlc(monday, [20, 21, 20, 21])]);
    await answer([ohlc(monday, [20, 22, 20, 22])]);
    expect(coordinator.getState().recovery).toBe('none');
    expect(reloads).toHaveLength(1);
  });

  it('keeps the chart when recovery fails, says so, and recovers the next time', async () => {
    const { coordinator, disconnect, connect, fail, answer, shown } = await setUpLive();
    const before = shown();
    disconnect();
    connect();
    await fail();
    expect(shown()).toEqual(before);
    expect(coordinator.getState()).toMatchObject({ connection: 'live', recovery: 'failed' });
    disconnect();
    connect();
    await answer(MINUTES);
    expect(coordinator.getState().recovery).toBe('none');
  });

  it('reloads days after an interruption of a daily chart', async () => {
    const { coordinator, load, disconnect, connect, windows, answer, shown } = setUp();
    const day = OPEN_TIME - 10 * 3600;
    coordinator.start();
    load([ohlc(day, [10, 11, 9, 10])], '1Day');
    disconnect();
    connect();
    expect(windows()).toEqual([['1Day', day, NOW]]);
    await answer([ohlc(day, [10, 13, 9, 12])]);
    expect(shown()).toEqual([point(day, [10, 13, 9, 12])]);
  });
});

describe('refused and missing channels', () => {
  const refusal = (channel: StreamErrorMessage['channel'], item = 'AAPL'): MarketMessage => ({
    type: 'error',
    code: 'symbol_limit',
    message: 'Full',
    symbols: [symbol(item)],
    channel,
  });

  it('goes on with prices when candles are refused', async () => {
    const { coordinator, receive, price, shown, clock } = await setUpLive();
    receive(refusal('bars', 'MSFT'));
    expect(coordinator.getState().candles).toBe('available');
    receive(refusal('bars'));
    expect(coordinator.getState().candles).toBe('refused');
    price(OPEN_TIME + 121, 30);
    clock.set(OPEN_TIME + 185);
    price(OPEN_TIME + 182, 12);
    expect(shown().at(-1)).toEqual(point(OPEN_TIME, [11, 30, 10, 12]));
  });

  it('prefers loaded history to a finished candle that only prices know', async () => {
    const { receive, price, shown, clock, load } = await setUpLive();
    receive(refusal('bars'));
    price(OPEN_TIME + 121, 30);
    const next = OPEN_TIME + FIVE_MINUTES;
    clock.set(next + 5);
    price(next + 1, 12);
    shown();
    load([HISTORY[0]!, ohlc(OPEN_TIME, [11, 28, 10, 12]), ohlc(next, [12, 12, 12, 12])]);
    expect(shown().slice(1)).toEqual([
      point(OPEN_TIME, [11, 28, 10, 12]),
      point(next, [12, 12, 12, 12]),
    ]);
  });

  it('loads what was missed when a refused channel starts to send', async () => {
    const { coordinator, receive, candle, requests } = await setUpLive();
    receive(refusal('bars'));
    candle(OPEN_TIME + 120, [11, 12, 11, 12]);
    expect(coordinator.getState().candles).toBe('available');
    expect(requests).toHaveLength(2);
  });

  it('goes on with candles when the bid and ask are refused', async () => {
    const { coordinator, receive, candle, shown } = await setUpLive();
    receive(refusal('quotes'));
    expect(coordinator.getState().candles).toBe('available');
    candle(OPEN_TIME + 120, [11, 13, 11, 13]);
    expect(shown().at(-1)).toEqual(point(OPEN_TIME, [11, 13, 10, 13]));
  });

  it('draws a symbol that has only history', async () => {
    const { coordinator, load, receive, answer, shown } = setUp();
    coordinator.start();
    receive({ type: 'unavailable', symbols: [AAPL] });
    load(HISTORY);
    await answer([]);
    expect(shown()).toEqual(toChartPoints(HISTORY));
    expect(coordinator.getState().candles).toBe('unavailable');
  });

  it('forgets a refusal when the page comes back, and keeps it across periods', async () => {
    const { coordinator, receive, load } = await setUpLive();
    receive(refusal('bars'));
    load(HISTORY, '30Min');
    expect(coordinator.getState().candles).toBe('refused');
    coordinator.stop();
    coordinator.start();
    expect(coordinator.getState().candles).toBe('available');
  });
});

it('announces its state only when it changes', async () => {
  const { coordinator, price, disconnect, frame } = await setUpLive();
  const changed = jest.fn();
  const unsubscribe = coordinator.subscribe(changed);
  price(OPEN_TIME + 121, 30);
  frame();
  expect(changed).not.toHaveBeenCalled();
  disconnect();
  expect(changed).toHaveBeenCalled();
  unsubscribe();
  changed.mockClear();
  coordinator.stop();
  coordinator.start();
  expect(changed).not.toHaveBeenCalled();
});
