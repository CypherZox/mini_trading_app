import { useInfiniteQuery } from '@tanstack/react-query';

import type { HistoryPeriod } from '@/domain/history/history';
import type { InstrumentSymbol } from '@/domain/symbols/normalize-symbol';
import { useFeatureApi } from '@/providers/feature-api-context';
import { historyQueryOptions } from '@/query/history/history-query-options';

/** The bars of one symbol and period, which grow into the past with `loadOlder`. */
export function usePriceHistory(symbol: InstrumentSymbol, period: HistoryPeriod) {
  const { history } = useFeatureApi('usePriceHistory');
  const {
    data,
    error,
    isPending,
    hasNextPage,
    isFetchingNextPage,
    isFetchNextPageError,
    fetchNextPage,
    refetch,
  } = useInfiniteQuery(historyQueryOptions(history, symbol, period));

  return {
    /** Oldest first. Undefined until loaded. */
    bars: data?.bars,
    /** Chosen by the backend for the period. */
    resolution: data?.resolution,
    isLoading: isPending,
    error: isFetchNextPageError ? null : error,
    hasOlder: hasNextPage,
    isLoadingOlder: isFetchingNextPage,
    olderError: isFetchNextPageError ? error : null,
    /** Does nothing when there is nothing older, or while a request is running. */
    loadOlder() {
      // Without cancelRefetch: false, each call would cancel the running request and start over.
      if (hasNextPage) void fetchNextPage({ cancelRefetch: false });
    },
    refetch: () => refetch(),
  };
}
