import type { Bar, BarsPage, HistoryPeriod, HistoryResolution } from '@/domain/history/history';
import { normalizeSymbol } from '@/domain/symbols/normalize-symbol';
import { unixSeconds } from '@/domain/time';
import { isInteger } from '@/shared/validation/is-integer';
import { isRecord } from '@/shared/validation/is-record';

const PERIODS: readonly unknown[] = [
  '1D',
  '1W',
  '1M',
  '3M',
  '1Y',
  '5Y',
] satisfies readonly HistoryPeriod[];
const RESOLUTIONS: readonly unknown[] = [
  '1Min',
  '5Min',
  '30Min',
  '1Hour',
  '1Day',
  '1Week',
] satisfies readonly HistoryResolution[];

const isPeriod = (value: unknown): value is HistoryPeriod => PERIODS.includes(value);
const isResolution = (value: unknown): value is HistoryResolution => RESOLUTIONS.includes(value);

function decodeBar(value: unknown): Bar {
  if (!isRecord(value)) throw new Error('Expected a bar');
  const { time, open, high, low, close, volume, tradeCount, vwap } = value;
  if (
    !isInteger(time) ||
    typeof open !== 'number' ||
    typeof high !== 'number' ||
    typeof low !== 'number' ||
    typeof close !== 'number' ||
    // Crypto volume can be a fraction.
    typeof volume !== 'number' ||
    !isInteger(tradeCount) ||
    typeof vwap !== 'number'
  ) {
    throw new Error('Expected a bar');
  }
  return { time: unixSeconds(time), open, high, low, close, volume, tradeCount, vwap };
}

/** Throws unless the whole page can be read: a missing bar would leave a hole in a chart. */
export function decodeBarsPage(body: unknown): BarsPage {
  if (!isRecord(body)) throw new Error('Expected a page of bars');
  const { symbol: rawSymbol, period, resolution, from, to, hasMore, points } = body;
  const symbol = typeof rawSymbol === 'string' ? normalizeSymbol(rawSymbol) : null;
  if (
    symbol === null ||
    (period !== null && !isPeriod(period)) ||
    !isResolution(resolution) ||
    !isInteger(from) ||
    !isInteger(to) ||
    // The window's length decides how far back the next page goes.
    to <= from ||
    typeof hasMore !== 'boolean' ||
    !Array.isArray(points)
  ) {
    throw new Error('Expected a page of bars');
  }
  return {
    symbol,
    period,
    resolution,
    from: unixSeconds(from),
    to: unixSeconds(to),
    hasMore,
    points: points.map(decodeBar),
  };
}
