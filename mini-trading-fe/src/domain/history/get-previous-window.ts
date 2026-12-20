import type { HistoryWindow } from '@/domain/history/history';
import { unixSeconds } from '@/domain/time';

/** Returns the window just before this one. Pass the returned window, not the requested one. */
export function getPreviousWindow({ resolution, from, to }: HistoryWindow): HistoryWindow {
  const duration = to - from;
  return { resolution, from: unixSeconds(from - duration), to: from };
}
