import type { ChartHandle, ChartSeries } from '@/components/chart/chart-renderer';

interface Range {
  readonly from: number;
  readonly to: number;
}
interface FakePoint {
  readonly time: number;
}

/**
 * The parts of a Lightweight Charts chart that the app uses, following the library's rules: times
 * must ascend, a plain update can't change the past, and the view is positioned by index.
 */
export function createFakeChart() {
  let data: FakePoint[] = [];
  let range: Range | null = null;
  let width = 340;
  const listeners = new Set<(range: Range | null) => void>();
  const calls: string[] = [];
  const options: Record<string, unknown>[] = [];
  let isRemoved = false;

  function moveTo(next: Range | null): void {
    range = next;
    for (const listener of [...listeners]) listener(range);
  }

  const series = {
    setData(points: readonly FakePoint[]) {
      points.forEach((item, index) => {
        const before = points[index - 1];
        if (before !== undefined && before.time >= item.time) throw new Error('Not ascending');
      });
      calls.push(`setData ${points.length}`);
      const added = points.length - data.length;
      data = [...points];
      // The library holds the distance from the newest candle, so a prepend moves the indexes.
      if (range !== null && points.length > 0) {
        moveTo({ from: range.from + added, to: range.to + added });
      }
    },
    update(item: FakePoint, historicalUpdate = false) {
      const last = data.at(-1);
      calls.push(`${historicalUpdate ? 'updateHistorical' : 'update'} ${item.time}`);
      if (historicalUpdate) {
        const index = data.findIndex(({ time }) => time === item.time);
        if (index === -1) throw new Error('Cannot insert in the past');
        data[index] = item;
        return;
      }
      if (last !== undefined && item.time < last.time) throw new Error('Cannot update oldest data');
      if (last !== undefined && item.time === last.time) {
        data[data.length - 1] = item;
        return;
      }
      const wasAtLiveEdge = range !== null && range.to >= data.length - 1;
      data.push(item);
      if (wasAtLiveEdge && range !== null) moveTo({ from: range.from + 1, to: range.to + 1 });
    },
    barsInLogicalRange: ({ from, to }: Range) =>
      data.length === 0 ? null : { barsBefore: from, barsAfter: data.length - 1 - to },
  };

  const timeScale = {
    getVisibleLogicalRange: () => range,
    setVisibleLogicalRange: (next: Range) => {
      calls.push('setVisibleLogicalRange');
      moveTo(next);
    },
    fitContent() {
      calls.push('fitContent');
      moveTo({ from: -0.5, to: data.length - 0.5 });
    },
    width: () => width,
    subscribeVisibleLogicalRangeChange: (listener: (range: Range | null) => void) => {
      listeners.add(listener);
    },
    unsubscribeVisibleLogicalRangeChange: (listener: (range: Range | null) => void) => {
      listeners.delete(listener);
    },
  };

  return {
    chart: {
      timeScale: () => timeScale,
      applyOptions: (next: Record<string, unknown>) => {
        options.push(next);
      },
      remove: () => {
        isRemoved = true;
      },
    } as unknown as ChartHandle,
    series: series as unknown as ChartSeries,
    calls,
    options,
    data: () => data,
    range: () => range,
    /** The view moves, for whatever reason. */
    moveTo,
    resize(nextWidth: number, next: Range) {
      width = nextWidth;
      moveTo(next);
    },
    listenerCount: () => listeners.size,
    isRemoved: () => isRemoved,
  };
}
