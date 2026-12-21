import type { ChartPoint } from '@/domain/chart/chart-point';
import type { ProvisionalMinute } from '@/domain/chart/provisional-minute';
import type { Bar } from '@/domain/history/history';
import type { UnixSeconds } from '@/domain/time';

const inTimeOrder = <T extends { readonly time: number }>(items: readonly T[]): readonly T[] =>
  [...items].sort((a, b) => a.time - b.time);

function combinePrices(time: UnixSeconds, items: readonly ChartPoint[]): ChartPoint | null {
  const ordered = inTimeOrder(items);
  const first = ordered[0];
  const last = ordered.at(-1);
  if (first === undefined || last === undefined) return null;
  return {
    time,
    open: first.open,
    high: Math.max(...ordered.map(({ high }) => high)),
    low: Math.min(...ordered.map(({ low }) => low)),
    close: last.close,
  };
}

/** Combines the minutes of an intraday candle, or the days of a week. Null when there are none. */
export function aggregateCandles(time: UnixSeconds, bars: readonly Bar[]): Bar | null {
  const prices = combinePrices(time, bars);
  const last = inTimeOrder(bars).at(-1);
  if (prices === null || last === undefined) return null;
  const sum = (value: (bar: Bar) => number) => bars.reduce((total, bar) => total + value(bar), 0);
  const volume = sum((bar) => bar.volume);
  return {
    ...prices,
    volume,
    tradeCount: sum((bar) => bar.tradeCount),
    vwap: volume === 0 ? last.vwap : sum((bar) => bar.vwap * bar.volume) / volume,
  };
}

export interface BuiltCandle {
  readonly point: ChartPoint;
  /** Part of it comes from live prices only. */
  readonly isProvisional: boolean;
}

/** What to draw for one candle. Only the prices are drawn. */
export function buildCandle(
  time: UnixSeconds,
  bars: readonly Bar[],
  provisional: readonly ProvisionalMinute[],
): BuiltCandle | null {
  const point = combinePrices(time, [...bars, ...provisional]);
  return point === null ? null : { point, isProvisional: provisional.length > 0 };
}
