import type { ChartPoint } from '@/domain/chart/chart-point';

export const toChartPoint = ({ time, open, high, low, close }: ChartPoint): ChartPoint => ({
  time,
  open,
  high,
  low,
  close,
});

/** One candle per time, oldest first. `replacements` win, and can add times that history lacks. */
export function toChartPoints(
  history: readonly ChartPoint[],
  replacements: readonly ChartPoint[] = [],
): readonly ChartPoint[] {
  const pointsByTime = new Map<number, ChartPoint>();
  for (const bar of [...history, ...replacements]) pointsByTime.set(bar.time, toChartPoint(bar));
  return [...pointsByTime.values()].sort((a, b) => a.time - b.time);
}
