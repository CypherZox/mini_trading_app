import { infiniteQueryOptions, type InfiniteData } from '@tanstack/react-query';

import type { HistoryApi } from '@/api/history/history-api';
import { flattenBars } from '@/domain/history/flatten-bars';
import { getHistoryCursor } from '@/domain/history/get-history-cursor';
import type { BarsPage, HistoryCursor, HistoryPeriod } from '@/domain/history/history';
import type { InstrumentSymbol } from '@/domain/symbols/normalize-symbol';
import { queryKeys } from '@/query/client/query-keys';
import { AppError } from '@/shared/errors/app-error';

/** Null asks for the period itself, which is always the first and newest page. */
type PageParam = HistoryCursor | null;

/** Defined once, so that Query merges the pages only when they change. */
function selectHistory({ pages }: InfiniteData<BarsPage, PageParam>) {
  return {
    bars: flattenBars(pages),
    resolution: pages[0]?.resolution,
    oldestFrom: pages.at(-1)?.from,
  };
}

/** Each "next" page is an older one. */
export function historyQueryOptions(
  api: HistoryApi,
  symbol: InstrumentSymbol,
  period: HistoryPeriod,
) {
  return infiniteQueryOptions({
    queryKey: queryKeys.bars(symbol, period),
    queryFn: async ({ pageParam, signal }: { pageParam: PageParam; signal: AbortSignal }) => {
      const page = await api.getBars(symbol, pageParam ?? { period }, signal);
      // Otherwise the same page could be requested forever.
      if (
        pageParam !== null &&
        (page.from >= pageParam.before || page.resolution !== pageParam.resolution)
      ) {
        throw new AppError({
          kind: 'protocol',
          code: 'history_not_older',
          message: 'The server did not return older prices',
        });
      }
      return page;
    },
    initialPageParam: null as PageParam,
    getNextPageParam: getHistoryCursor,
    select: selectHistory,
  });
}
