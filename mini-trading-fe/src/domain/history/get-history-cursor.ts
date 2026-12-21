import type { BarsPage, HistoryCursor } from '@/domain/history/history';

/** The backend locates earlier candles across gaps in trading. */
export function getHistoryCursor({ hasMore, resolution, from }: BarsPage): HistoryCursor | undefined {
  return hasMore && resolution !== '1Min' ? { resolution, before: from } : undefined;
}
