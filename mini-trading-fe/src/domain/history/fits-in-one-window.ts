import { RESOLUTION_SECONDS } from '@/domain/chart/bucket';
import type { HistoryWindow } from '@/domain/history/history';

/** The backend refuses a window that holds more bars, after rounding it out to whole bars. */
const MAX_BARS = 2000;

export function fitsInOneWindow({ resolution, from, to }: HistoryWindow): boolean {
  const size = RESOLUTION_SECONDS[resolution];
  return from < to && Math.ceil(to / size) - Math.floor(from / size) <= MAX_BARS;
}
