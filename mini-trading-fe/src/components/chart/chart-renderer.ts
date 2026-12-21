import type { IChartApi, ISeriesApi, Time, UTCTimestamp } from 'lightweight-charts';

import { createTimeFormat } from '@/components/chart/chart-time-format';
import {
  captureViewport,
  restoreViewport,
  type LogicalRange,
} from '@/components/chart/viewport-anchor';
import type { ChartBatch } from '@/domain/chart/chart-batch';
import type { ChartPoint } from '@/domain/chart/chart-point';

const MIN_CANDLES_BEFORE_VIEW = 10;
/** What a person does to move the view. Kinetic scrolling continues from the last of them. */
const GESTURES = ['pointerdown', 'pointermove', 'touchstart', 'touchmove', 'wheel'] as const;

export type ChartHandle = Pick<IChartApi, 'timeScale' | 'applyOptions' | 'remove'>;
export type ChartSeries = Pick<
  ISeriesApi<'Candlestick'>,
  'setData' | 'update' | 'barsInLogicalRange'
>;

export interface ChartRendererDependencies {
  readonly chart: ChartHandle;
  readonly series: ChartSeries;
  /** Holds the chart. People's gestures and clicks are read from it. */
  readonly container: HTMLElement;
  /** A person is close to the oldest candle. Called at most once per key. */
  readonly onNearHistoryStart: (olderKey: string) => Promise<boolean>;
  readonly onHistoryEdge: (firstTime: number | null) => void;
  readonly onOpenAttribution: () => void;
}

export interface ChartRenderer {
  apply(batch: ChartBatch): void;
  /**
   * Names the older page that may be asked for. Null when none may be. `firstTime` is the oldest
   * candle that the page comes before. The key can arrive before that candle does, and a drag that
   * is still going on would then ask again because of the old ones.
   */
  setOlderKey(olderKey: string | null, firstTime: number | null): void;
  /** Removes the chart and every listener. */
  dispose(): void;
}

const toLibraryPoint = ({ time, ...prices }: ChartPoint) => ({
  // The same number: the library has its own name for Unix seconds.
  time: time as number as UTCTimestamp,
  ...prices,
});

/** Draws batches on one chart, and reports when a person needs older candles. */
export function createChartRenderer({
  chart,
  series,
  container,
  onNearHistoryStart,
  onHistoryEdge,
  onOpenAttribution,
}: ChartRendererDependencies): ChartRenderer {
  const timeScale = chart.timeScale();
  let datasetId: string | null = null;
  let selection: string | null = null;
  let times: number[] = [];
  let olderKey: string | null = null;
  let olderThan: number | null = null;
  let request: object | null = null;
  let visibleEdge: number | null = null;
  let dragStart: { x: number; y: number } | null = null;
  /**
   * Whether a person caused the view's next changes. Fitting, resizing and new candles also change
   * the view, and must not load anything.
   */
  let isMovedByPerson = false;
  let previousFrom: number | null = null;
  let width = timeScale.width();

  function reportEdge(time: number | null): void {
    if (visibleEdge === time) return;
    visibleEdge = time;
    onHistoryEdge(time);
  }

  function replace(batch: ChartBatch & { kind: 'replace' }): void {
    const { points } = batch;
    const anchor =
      batch.selection === selection
        ? captureViewport(times, timeScale.getVisibleLogicalRange())
        : null;
    if (selection !== batch.selection || times[0] !== points[0]?.time) reportEdge(null);
    datasetId = batch.datasetId;
    selection = batch.selection;
    times = points.map(({ time }) => time);
    isMovedByPerson = false;

    const format = createTimeFormat({ isIntraday: batch.isIntraday, getTimes: () => times });
    chart.applyOptions({
      localization: { timeFormatter: (time: Time) => format.crosshair(Number(time)) },
      timeScale: {
        timeVisible: batch.isIntraday,
        tickMarkFormatter: (time: Time, type: number) => format.tick(Number(time), type),
      },
    });
    series.setData(points.map(toLibraryPoint));
    if (anchor !== null && points.length > 0) {
      timeScale.setVisibleLogicalRange(restoreViewport(anchor, times));
    } else if (points.length > 0) {
      timeScale.fitContent();
    }
    previousFrom = timeScale.getVisibleLogicalRange()?.from ?? null;
  }

  async function askForPage(key: string): Promise<void> {
    const attempt = {};
    request = attempt;
    try {
      if (await onNearHistoryStart(key)) return;
    } catch {
      // A failed bridge call must not lock this page for the rest of the gesture.
    }
    if (request === attempt) request = null;
  }

  function checkOlder(range: LogicalRange): void {
    const first = times[0];
    if (first === undefined) return;
    const before = series.barsInLogicalRange(range as never)?.barsBefore;
    if (before === undefined) return;
    reportEdge(before <= 0 ? first : null);
    if (before >= MIN_CANDLES_BEFORE_VIEW || request || !olderKey || first !== olderThan) return;
    void askForPage(olderKey);
  }

  function handleRangeChange(range: LogicalRange | null): void {
    const before = previousFrom;
    previousFrom = range?.from ?? null;
    const nextWidth = timeScale.width();
    if (nextWidth !== width) isMovedByPerson = false;
    width = nextWidth;

    if (range === null || range.from > 0) reportEdge(null);
    if (!isMovedByPerson || range === null || before === null || range.from >= before) return;
    checkOlder(range);
  }

  // A fitted short series can already be at the scroll limit. WebKit may deliver
  // a drag without the library emitting any logical range change.
  const handleGesture = (event: TouchEvent | PointerEvent | WheelEvent) => {
    if (event.type === 'pointermove' && 'buttons' in event && !event.buttons) return;
    isMovedByPerson = true;
    if (event.type === 'wheel') return;
    const point = 'touches' in event
      ? event.touches.length === 1 ? event.touches[0] : undefined
      : event;
    if (!point || event.type === 'touchstart' || event.type === 'pointerdown') {
      dragStart = point ? { x: point.clientX, y: point.clientY } : null;
      return;
    }
    if (!dragStart) return;
    const dx = point.clientX - dragStart.x;
    const dy = Math.abs(point.clientY - dragStart.y);
    if (Math.max(Math.abs(dx), dy) < 8) return;
    dragStart = null;
    if (dx <= dy) return;
    const range = timeScale.getVisibleLogicalRange();
    if (range !== null) checkOlder(range);
  };
  /** In a WebView, following the logo's link would replace the chart with the website. */
  const handleClick = (event: Event) => {
    if (!(event.target instanceof Element) || event.target.closest('a') === null) return;
    event.preventDefault();
    onOpenAttribution();
  };

  timeScale.subscribeVisibleLogicalRangeChange(handleRangeChange);
  for (const gesture of GESTURES) {
    container.addEventListener(gesture, handleGesture, { capture: true, passive: true });
  }
  container.addEventListener('click', handleClick);

  return {
    apply(batch) {
      if (batch.kind === 'replace') {
        replace(batch);
        return;
      }
      if (batch.datasetId !== datasetId) return;
      for (const { kind, point } of batch.operations) {
        const isNewest = point.time > (times.at(-1) ?? -Infinity);
        if (isNewest) {
          times.push(point.time);
          isMovedByPerson = false;
        }
        series.update(toLibraryPoint(point), kind === 'updateHistorical');
      }
    },

    setOlderKey(next, firstTime) {
      olderThan = firstTime;
      if (next === olderKey) return;
      olderKey = next;
      request = null;
    },

    dispose() {
      timeScale.unsubscribeVisibleLogicalRangeChange(handleRangeChange);
      for (const gesture of GESTURES) {
        container.removeEventListener(gesture, handleGesture, { capture: true });
      }
      container.removeEventListener('click', handleClick);
      chart.remove();
    },
  };
}
