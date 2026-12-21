import type { HistoryResolution } from '@/domain/history/history';
import { unixSeconds, type UnixSeconds } from '@/domain/time';

const DAY_SECONDS = 86_400;

export const RESOLUTION_SECONDS: Readonly<Record<HistoryResolution, number>> = {
  '1Min': 60,
  '5Min': 300,
  '30Min': 1800,
  '1Hour': 3600,
  '1Day': DAY_SECONDS,
  '1Week': 7 * DAY_SECONDS,
};

export const isIntraday = (resolution: HistoryResolution): boolean =>
  resolution !== '1Day' && resolution !== '1Week';

/**
 * The start of the chart candle that holds a minute, or a day for `1Day` and `1Week`. `anchor` is
 * the time of any intraday bar from the backend, which decides where candles start.
 */
export function getBucket(
  resolution: HistoryResolution,
  time: UnixSeconds,
  anchor: UnixSeconds,
): UnixSeconds {
  if (resolution === '1Day') return time;
  if (resolution === '1Week') {
    // A day is keyed by midnight in New York, which is the same date in UTC, and 1 January 1970
    // was a Thursday. Clocks change on Sundays, so the days of a trading week are 24 hours apart.
    const daysSinceMonday = (Math.floor(time / DAY_SECONDS) + 3) % 7;
    return unixSeconds(time - daysSinceMonday * DAY_SECONDS);
  }
  const size = RESOLUTION_SECONDS[resolution];
  return unixSeconds(anchor + Math.floor((time - anchor) / size) * size);
}
