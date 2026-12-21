import { buildCandle, type BuiltCandle } from '@/domain/chart/aggregate-candles';
import { mergeCandles } from '@/domain/chart/authoritative-candle';
import { getBucket, isIntraday, RESOLUTION_SECONDS } from '@/domain/chart/bucket';
import type { ChartBatch, ChartOperation } from '@/domain/chart/chart-batch';
import type { ChartPoint } from '@/domain/chart/chart-point';
import type { LiveCandle } from '@/domain/chart/live-candle';
import { foldQuote, type ProvisionalMinute } from '@/domain/chart/provisional-minute';
import { minuteOf, startOfMinute, toUnixSeconds } from '@/domain/chart/quote-time';
import { toChartPoint, toChartPoints } from '@/domain/chart/to-chart-points';
import { fitsInOneWindow } from '@/domain/history/fits-in-one-window';
import type {
  Bar,
  BarsPage,
  HistoryPeriod,
  HistoryResolution,
  HistoryWindow,
} from '@/domain/history/history';
import type { LiveQuote } from '@/domain/quotes/live-quote';
import type { InstrumentSymbol } from '@/domain/symbols/normalize-symbol';
import { unixMilliseconds, unixSeconds, type UnixSeconds } from '@/domain/time';
import type { HistoryWindows } from '@/query/history/history-window-query-options';
import type { Clock } from '@/shared/scheduling/clock';
import type { ScheduleFrame } from '@/shared/scheduling/frame';
import type { ConnectionState, ConnectionStore } from '@/stores/connection/connection-store';
import type { ConnectionManager } from '@/streaming/connection/connection-manager';
import type { MarketMessage } from '@/streaming/protocol/messages';

export interface ChartHistory {
  /** Oldest first. They stay in the Query cache: this only points at them. */
  readonly bars: readonly Bar[];
  readonly resolution: HistoryResolution;
}

/** How live the chart is. The parts are independent, so each can be shown by itself. */
export interface ChartLiveState {
  /** `connecting` only until the first connection. After that, a break is an interruption. */
  readonly connection: 'connecting' | 'live' | 'interrupted';
  /** `refused`: the backend has no room. `unavailable`: the symbol has no live data at all. */
  readonly candles: 'available' | 'refused' | 'unavailable';
  /** Whether candles from an interruption are still missing. */
  readonly recovery: 'none' | 'loading' | 'failed';
}

export interface ChartCoordinator {
  /** Listens to the connection, and loads what the current candle needs. */
  start(): void;
  /** Releases everything. It can be started again. */
  stop(): void;
  /** Null while the period's history is loading. Another period starts a new dataset. */
  setHistory(period: HistoryPeriod, history: ChartHistory | null): void;
  /** Sends everything from the beginning, then only changes, at most once per frame. */
  attach(listener: (batch: ChartBatch) => void): () => void;
  getState(): ChartLiveState;
  /** Returns a function that unsubscribes. Prices and candles don't change the state. */
  subscribe(listener: () => void): () => void;
}

export interface ChartSessions {
  /** One chart's coordinator. Nothing runs until it is started. */
  open(symbol: InstrumentSymbol): ChartCoordinator;
}

export interface ChartCoordinatorDependencies {
  readonly symbol: InstrumentSymbol;
  /** The app's one connection. Asking for the symbol's channels is the page's job. */
  readonly connection: Pick<ConnectionManager, 'subscribe'>;
  readonly connectionStore: Pick<ConnectionStore, 'getState' | 'subscribe'>;
  readonly windows: HistoryWindows;
  readonly scheduleFrame: ScheduleFrame;
  readonly now: Clock;
}

/**
 * One symbol and period, from being selected until something else is. Work that ends after that
 * finds that its dataset isn't the current one, and is dropped.
 *
 * "Parts" are what a drawn candle is made of: minutes for intraday, and days for `1Day` and `1Week`.
 */
interface Dataset {
  readonly id: string;
  readonly period: HistoryPeriod;
  history: ChartHistory | null;
  historyByTime: ReadonlyMap<number, Bar>;
  /** The finished parts of the newest candles. */
  parts: ReadonlyMap<number, Bar>;
  /** Minutes that still wait for their candle. */
  readonly provisional: Map<number, ProvisionalMinute>;
  /** Every part from this time on is known. A candle that starts earlier can't be built. */
  coveredFrom: number;
  /** Candles that arrived while history or parts were loading, in order of arrival. */
  readonly waiting: Map<string, LiveCandle>;
  /** The load that the waiting candles wait for. */
  loading: { cancel(): void } | null;
  /** Corrected candles that are older than the parts held, by start. */
  readonly repairs: Map<number, { candles: readonly LiveCandle[]; cancel(): void }>;
  /** Candles built here. They take the place of history's bars. */
  readonly built: Map<number, BuiltCandle>;
  /** Starts of candles to build again, and to draw again. */
  readonly toBuild: Set<UnixSeconds>;
  readonly toDraw: Set<UnixSeconds>;
  needsReplace: boolean;
  /** What the listener has. */
  drawn: Map<number, ChartPoint>;
  lastDrawn: number;
}

const FIRST_STATE: ChartLiveState = {
  connection: 'connecting',
  candles: 'available',
  recovery: 'none',
};

const isSamePoint = (a: ChartPoint, b: ChartPoint) =>
  a.open === b.open && a.high === b.high && a.low === b.low && a.close === b.close;

/**
 * Joins one symbol's history with its live prices and candles, following the backend's client
 * rules (specs/006-live-bars/quickstart.md §2).
 */
export function createChartCoordinator({
  symbol,
  connection,
  connectionStore,
  windows,
  scheduleFrame,
  now,
}: ChartCoordinatorDependencies): ChartCoordinator {
  let selected: { period: HistoryPeriod; history: ChartHistory | null } | null = null;
  let generation = 0;
  let current: Dataset | null = null;
  let stopListening: (() => void) | null = null;
  let listener: ((batch: ChartBatch) => void) | null = null;
  let cancelFrame: (() => void) | null = null;
  let state = FIRST_STATE;
  const stateListeners = new Set<() => void>();

  const nowInSeconds = () => toUnixSeconds(now());

  function setState(change: Partial<ChartLiveState>): void {
    const next = { ...state, ...change };
    if (
      next.connection === state.connection &&
      next.candles === state.candles &&
      next.recovery === state.recovery
    ) {
      return;
    }
    state = next;
    for (const changed of [...stateListeners]) changed();
  }

  // Drawing

  function bucketOf({ bars, resolution }: ChartHistory, time: UnixSeconds): UnixSeconds {
    return getBucket(resolution, time, bars[0]?.time ?? unixSeconds(0));
  }

  const isCovered = (dataset: Dataset, bucket: UnixSeconds) =>
    dataset.history?.resolution === '1Day' || bucket >= dataset.coveredFrom;

  function rebuild(dataset: Dataset, history: ChartHistory): void {
    for (const bucket of dataset.toBuild) {
      if (!isCovered(dataset, bucket)) continue;
      const isInside = ({ time }: { readonly time: UnixSeconds }) =>
        bucketOf(history, time) === bucket;
      const candle = buildCandle(
        bucket,
        [...dataset.parts.values()].filter(isInside),
        [...dataset.provisional.values()].filter(isInside),
      );
      if (candle === null) dataset.built.delete(bucket);
      else dataset.built.set(bucket, candle);
      dataset.toDraw.add(bucket);
    }
    dataset.toBuild.clear();
  }

  /** Once another candle has started, history knows more than prices alone do. */
  function isReplacedByHistory({ history, historyByTime }: Dataset, candle: BuiltCandle): boolean {
    const { time } = candle.point;
    const lastTime = history?.bars.at(-1)?.time ?? -Infinity;
    return candle.isProvisional && time < lastTime && historyByTime.has(time);
  }

  function getPoint(dataset: Dataset, bucket: UnixSeconds): ChartPoint | null {
    const candle = dataset.built.get(bucket);
    if (candle !== undefined && !isReplacedByHistory(dataset, candle)) return candle.point;
    const bar = dataset.historyByTime.get(bucket);
    return bar === undefined ? null : toChartPoint(bar);
  }

  function createReplacement(dataset: Dataset): ChartBatch {
    const points = toChartPoints(
      dataset.history?.bars ?? [],
      [...dataset.built.values()]
        .filter((candle) => !isReplacedByHistory(dataset, candle))
        .map((candle) => candle.point),
    );
    dataset.drawn = new Map(points.map((point) => [point.time, point]));
    dataset.lastDrawn = points.at(-1)?.time ?? -Infinity;
    return {
      kind: 'replace',
      datasetId: dataset.id,
      selection: `${symbol}|${dataset.period}`,
      isIntraday: dataset.history !== null && isIntraday(dataset.history.resolution),
      points,
    };
  }

  /** Null when the chart can't make the change in place: it has no way to insert or remove. */
  function createOperations(dataset: Dataset): ChartOperation[] | null {
    const operations: ChartOperation[] = [];
    for (const bucket of [...dataset.toDraw].sort((a, b) => a - b)) {
      const before = dataset.drawn.get(bucket);
      const point = getPoint(dataset, bucket);
      if (point === null) {
        if (before !== undefined) return null;
        continue;
      }
      if (before !== undefined && isSamePoint(before, point)) continue;
      if (before === undefined && bucket < dataset.lastDrawn) return null;
      operations.push({
        kind: bucket >= dataset.lastDrawn ? 'updateLast' : 'updateHistorical',
        point,
      });
      dataset.drawn.set(bucket, point);
      dataset.lastDrawn = Math.max(dataset.lastDrawn, bucket);
    }
    return operations;
  }

  /** Keeps the parts of the current candle and the one before, which corrections can still change. */
  function forgetOldParts(dataset: Dataset, history: ChartHistory): void {
    if (!isIntraday(history.resolution) || dataset.loading !== null) return;
    const newest = Math.max(-Infinity, ...dataset.parts.keys(), ...dataset.provisional.keys());
    if (newest === -Infinity) return;
    const currentStart = bucketOf(history, unixSeconds(newest));
    const keepFrom = bucketOf(history, unixSeconds(currentStart - 1));
    if (keepFrom <= dataset.coveredFrom) return;
    dataset.coveredFrom = keepFrom;
    dataset.parts = new Map([...dataset.parts].filter(([time]) => time >= keepFrom));
    for (const time of dataset.provisional.keys()) {
      if (time < keepFrom) dataset.provisional.delete(time);
    }
  }

  function publish(): void {
    cancelFrame = null;
    const dataset = current;
    if (dataset === null || listener === null) return;
    const { history } = dataset;
    if (history !== null && dataset.loading === null) {
      rebuild(dataset, history);
      forgetOldParts(dataset, history);
    }
    const operations = dataset.needsReplace ? null : createOperations(dataset);
    dataset.needsReplace = false;
    dataset.toDraw.clear();
    if (operations === null) listener(createReplacement(dataset));
    else if (operations.length > 0) listener({ kind: 'update', datasetId: dataset.id, operations });
  }

  function schedulePublish(): void {
    if (listener !== null) cancelFrame ??= scheduleFrame(publish);
  }

  function replaceAll(dataset: Dataset): void {
    dataset.needsReplace = true;
    schedulePublish();
  }

  // Merging

  /** A candle closes its minute and every minute before it, so those no longer wait for theirs. */
  function closeMinutes(dataset: Dataset, history: ChartHistory, last: UnixSeconds): void {
    for (const { time } of [...dataset.provisional.values()]) {
      if (time > last) continue;
      dataset.provisional.delete(time);
      dataset.toBuild.add(bucketOf(history, time));
    }
  }

  function addPrice(dataset: Dataset, quote: LiveQuote): void {
    const { history } = dataset;
    if (history !== null && !isIntraday(history.resolution)) return;
    const time = minuteOf(quote.asOf);
    const lastPart = Math.max(-Infinity, ...dataset.parts.keys());
    const minute = foldQuote(dataset.provisional.get(time) ?? null, quote, {
      now: nowInSeconds(),
      lastCandleTime: lastPart === -Infinity ? null : unixSeconds(lastPart),
    });
    if (minute === null) return;
    dataset.provisional.set(time, minute);
    if (history === null || dataset.loading !== null) return;
    dataset.toBuild.add(bucketOf(history, time));
    schedulePublish();
  }

  function holdCandle(dataset: Dataset, candle: LiveCandle): void {
    const key = `${candle.kind}|${candle.time}`;
    // Deleted first, so that the latest version is also the last in order.
    dataset.waiting.delete(key);
    dataset.waiting.set(key, candle);
  }

  function addCandle(dataset: Dataset, candle: LiveCandle): void {
    const { history } = dataset;
    if (history === null || dataset.loading !== null) {
      holdCandle(dataset, candle);
      return;
    }
    if (isIntraday(history.resolution) !== (candle.kind === 'minute')) return;
    const bucket = bucketOf(history, candle.time);
    if (bucket < (history.bars[0]?.time ?? -Infinity)) return;

    if (isCovered(dataset, bucket)) {
      mergeParts(dataset, history, [candle]);
      schedulePublish();
    } else if (bucket < bucketOf(history, unixSeconds(dataset.coveredFrom))) {
      repair(dataset, history, bucket, candle);
    } else {
      // The current candle, whose earlier minutes failed to load.
      holdCandle(dataset, candle);
      loadParts(dataset, history);
    }
  }

  function mergeParts(dataset: Dataset, history: ChartHistory, bars: readonly Bar[]): void {
    dataset.parts = mergeCandles(dataset.parts, bars);
    for (const bar of bars) {
      dataset.toBuild.add(bucketOf(history, bar.time));
      closeMinutes(dataset, history, bar.time);
    }
  }

  // Loading

  function createWindow(history: ChartHistory, from: UnixSeconds): HistoryWindow {
    const resolution = isIntraday(history.resolution) ? '1Min' : '1Day';
    return { resolution, from, to: nowInSeconds() };
  }

  /** Where the parts of the newest candles start, counted from history alone. */
  function getFirstStart(history: ChartHistory): UnixSeconds {
    const time = nowInSeconds();
    const lastBar = history.bars.at(-1);
    if (lastBar !== undefined && fitsInOneWindow(createWindow(history, lastBar.time))) {
      return lastBar.time;
    }
    // Candles between the last bar and now are history's job. Only the current one is needed.
    return isIntraday(history.resolution)
      ? bucketOf(history, startOfMinute(time))
      : unixSeconds(time - RESOLUTION_SECONDS['1Week']);
  }

  /** From the last part held, which may have been corrected since, if the parts reach up to it. */
  function getNextStart(dataset: Dataset, history: ChartHistory): UnixSeconds {
    const last = Math.max(-Infinity, ...dataset.parts.keys());
    if (last === -Infinity) return getFirstStart(history);
    const time = unixSeconds(last);
    return isCovered(dataset, bucketOf(history, time)) ? time : getFirstStart(history);
  }

  function applyWaiting(dataset: Dataset, history: ChartHistory): void {
    const candles = [...dataset.waiting.values()];
    dataset.waiting.clear();
    for (const candle of candles) {
      // After a failure, one that can't be used must not start another load right away.
      if (isCovered(dataset, bucketOf(history, candle.time))) addCandle(dataset, candle);
    }
    for (const time of dataset.provisional.keys()) {
      dataset.toBuild.add(bucketOf(history, unixSeconds(time)));
    }
    schedulePublish();
  }

  function finishLoad(
    dataset: Dataset,
    history: ChartHistory,
    { from, points }: Pick<BarsPage, 'from' | 'points'>,
  ): void {
    dataset.loading = null;
    dataset.coveredFrom = Math.min(dataset.coveredFrom, from);
    const openMinute = startOfMinute(nowInSeconds());
    const isOpen = ({ time }: Bar) => isIntraday(history.resolution) && time >= openMinute;
    mergeParts(
      dataset,
      history,
      points.filter((bar) => !isOpen(bar)),
    );
    // The open minute isn't finished. Its prices so far are where live prices continue.
    for (const { time, open, high, low, close } of points.filter(isOpen)) {
      const live = dataset.provisional.get(time);
      dataset.provisional.set(time, {
        time,
        open,
        high: Math.max(high, live?.high ?? high),
        low: Math.min(low, live?.low ?? low),
        close: live?.close ?? close,
        asOf: live?.asOf ?? unixMilliseconds(time * 1000),
      });
    }
    setState({ recovery: 'none' });
    applyWaiting(dataset, history);
  }

  function failLoad(dataset: Dataset, history: ChartHistory): void {
    dataset.loading = null;
    // Something before this moment is missing. Candles that start later are complete again.
    dataset.coveredFrom = nowInSeconds();
    setState({ recovery: 'failed' });
    applyWaiting(dataset, history);
  }

  /** Waits for a promise as the dataset's one load. Whatever replaces the load also silences it. */
  function waitFor<T>(
    dataset: Dataset,
    { promise, cancel }: { readonly promise: Promise<T>; cancel(): void },
    onDone: (value: T, history: ChartHistory) => void,
  ): void {
    dataset.loading?.cancel();
    const loading = { cancel };
    dataset.loading = loading;
    const isCurrent = () => dataset === current && dataset.loading === loading;
    promise.then(
      (value) => {
        if (isCurrent() && dataset.history !== null) onDone(value, dataset.history);
      },
      () => {
        if (isCurrent() && dataset.history !== null) failLoad(dataset, dataset.history);
      },
    );
  }

  function loadParts(dataset: Dataset, history: ChartHistory): void {
    const window = createWindow(history, getNextStart(dataset, history));
    if (window.from >= window.to) {
      // The current candle starts right now.
      finishLoad(dataset, history, { from: window.from, points: [] });
      return;
    }
    waitFor(dataset, windows.load(symbol, window), (page, latest) =>
      finishLoad(dataset, latest, page),
    );
  }

  /** Candles that ended during an interruption are never sent again, so they are loaded. */
  function recover(): void {
    const dataset = current;
    if (dataset === null || dataset.history === null) return;
    const { history } = dataset;
    setState({ recovery: 'loading' });
    const window = createWindow(history, getNextStart(dataset, history));
    if (window.from >= window.to || fitsInOneWindow(window)) {
      loadParts(dataset, history);
      return;
    }
    // Too long for one window, so the period itself is loaded again, then the current candle.
    const promise = windows.reloadPeriod(symbol, dataset.period);
    waitFor(dataset, { promise, cancel: () => {} }, (_done, latest) => {
      dataset.parts = new Map();
      dataset.coveredFrom = Infinity;
      loadParts(dataset, latest);
    });
  }

  /** Builds one older candle again from all of its parts, which are no longer held. */
  function repair(
    dataset: Dataset,
    history: ChartHistory,
    bucket: UnixSeconds,
    candle: LiveCandle,
  ): void {
    const running = dataset.repairs.get(bucket);
    if (running !== undefined) {
      running.candles = [...running.candles, candle];
      return;
    }
    const window = createWindow(history, bucket);
    const end = unixSeconds(
      Math.min(window.to, bucket + RESOLUTION_SECONDS[history.resolution]),
    );
    const { promise, cancel } = windows.load(symbol, { ...window, to: end });
    const request = { candles: [candle] as readonly LiveCandle[], cancel };
    dataset.repairs.set(bucket, request);
    const isCurrent = () => dataset === current && dataset.repairs.get(bucket) === request;
    promise.then(
      ({ points }) => {
        if (!isCurrent()) return;
        dataset.repairs.delete(bucket);
        const inside = points.filter(({ time }) => bucketOf(history, time) === bucket);
        const parts = mergeCandles(new Map(), [...inside, ...request.candles]);
        const built = buildCandle(bucket, [...parts.values()], []);
        if (built !== null) dataset.built.set(bucket, built);
        dataset.toDraw.add(bucket);
        schedulePublish();
      },
      // The candle from history stays.
      () => {
        if (isCurrent()) dataset.repairs.delete(bucket);
      },
    );
  }

  // Datasets

  const indexBars = (history: ChartHistory | null) =>
    new Map((history?.bars ?? []).map((bar) => [bar.time, bar]));

  function firstLoad(dataset: Dataset, history: ChartHistory): void {
    if (history.resolution === '1Day') applyWaiting(dataset, history);
    else loadParts(dataset, history);
  }

  function endDataset(): void {
    current?.loading?.cancel();
    for (const request of current?.repairs.values() ?? []) request.cancel();
    current = null;
  }

  function beginDataset(): void {
    endDataset();
    if (selected === null) return;
    const { period, history } = selected;
    generation += 1;
    const dataset: Dataset = {
      id: `${symbol}|${period}|${generation}`,
      period,
      history,
      historyByTime: indexBars(history),
      parts: new Map(),
      provisional: new Map(),
      coveredFrom: Infinity,
      waiting: new Map(),
      loading: null,
      repairs: new Map(),
      built: new Map(),
      toBuild: new Set(),
      toDraw: new Set(),
      needsReplace: true,
      drawn: new Map(),
      lastDrawn: -Infinity,
    };
    current = dataset;
    setState({ recovery: 'none' });
    schedulePublish();
    if (history !== null) firstLoad(dataset, history);
  }

  // The connection

  function followConnection({ connection: status, upstream }: ConnectionState): void {
    const isFirstTry =
      state.connection === 'connecting' &&
      (status === 'idle' || status === 'connecting' || status === 'authenticating');
    if (status === 'ready' && upstream === 'live') setState({ connection: 'live' });
    else if (!isFirstTry) setState({ connection: 'interrupted' });
  }

  function handleMessage(message: MarketMessage): void {
    const dataset = current;
    switch (message.type) {
      case 'snapshot':
      case 'quotes':
        if (dataset === null) return;
        for (const quote of message.quotes) {
          // Every price counts here: the price store keeps only the newest of a frame, which
          // would lose a high or a low between two frames.
          if (quote.symbol === symbol) addPrice(dataset, quote);
        }
        return;
      case 'bars': {
        const candles = message.candles.filter((candle) => candle.symbol === symbol);
        if (candles.length === 0) return;
        const wasMissing = state.candles !== 'available';
        setState({ candles: 'available' });
        if (wasMissing) recover();
        if (dataset !== null) for (const candle of candles) addCandle(dataset, candle);
        return;
      }
      case 'unavailable':
        if (message.symbols.includes(symbol)) setState({ candles: 'unavailable' });
        return;
      case 'error':
        // Without the bid and ask, nothing on the chart changes.
        if (message.channel === 'bars' && message.symbols.includes(symbol)) {
          setState({ candles: 'refused' });
        }
    }
  }

  return {
    start() {
      if (stopListening !== null) return;
      setState(FIRST_STATE);
      followConnection(connectionStore.getState());
      const unsubscribers = [
        connectionStore.subscribe((next, previous) => {
          followConnection(next);
          // A new connection is reported by onReady. Here, only the market data was away.
          const wasReady = previous.connection === 'ready' && next.connection === 'ready';
          if (wasReady && previous.upstream !== 'live' && next.upstream === 'live') recover();
        }),
        connection.subscribe({
          onReady: recover,
          onDisconnected: () => {},
          onMessage: handleMessage,
        }),
      ];
      stopListening = () => {
        for (const unsubscribe of unsubscribers) unsubscribe();
      };
      beginDataset();
    },

    stop() {
      stopListening?.();
      stopListening = null;
      endDataset();
      cancelFrame?.();
      cancelFrame = null;
    },

    setHistory(period, history) {
      selected = { period, history };
      if (stopListening === null) return;
      const dataset = current;
      if (
        dataset === null ||
        dataset.period !== period ||
        history === null ||
        (dataset.history !== null && dataset.history.resolution !== history.resolution)
      ) {
        if (dataset?.period === period && dataset.history === null) return;
        beginDataset();
        return;
      }
      if (dataset.history?.bars === history.bars) return;
      const isFirst = dataset.history === null;
      dataset.history = history;
      dataset.historyByTime = indexBars(history);
      replaceAll(dataset);
      if (isFirst) firstLoad(dataset, history);
    },

    attach(next) {
      listener = next;
      if (current !== null) replaceAll(current);
      return () => {
        if (listener !== next) return;
        listener = null;
        cancelFrame?.();
        cancelFrame = null;
      };
    },

    getState: () => state,

    subscribe(changed) {
      stateListeners.add(changed);
      return () => {
        stateListeners.delete(changed);
      };
    },
  };
}
