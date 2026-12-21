import { useInfiniteQuery } from '@tanstack/react-query';
import { useEffect, useState } from 'react';

import type { HistoryPeriod } from '@/domain/history/history';
import type { InstrumentSymbol } from '@/domain/symbols/normalize-symbol';
import { useFeatureApi } from '@/providers/feature-api-context';
import { historyQueryOptions } from '@/query/history/history-query-options';

/** The bars of one symbol and period, which grow into the past with `loadOlder`. */
export function usePriceHistory(symbol: InstrumentSymbol, period: HistoryPeriod, active = true) {
  const { history } = useFeatureApi('usePriceHistory');
  const {
    data,
    error,
    isPending,
    isFetching,
    hasNextPage,
    isFetchingNextPage,
    isFetchNextPageError,
    fetchNextPage,
    refetch,
  } = useInfiniteQuery(historyQueryOptions(history, symbol, period));

  // An infinite query shares one fetch across all pages. Calling fetchNextPage while
  // refetching would join that request and silently lose the scroll.
  const selection = `${symbol}|${period}`;
  const [requested, setRequested] = useState<{ selection: string } | null>(null);
  const pending = active && requested?.selection === selection && hasNextPage;
  if (requested && !pending) setRequested(null);
  useEffect(() => {
    if (!pending || isFetching) return;
    void fetchNextPage({ cancelRefetch: false }).then(() => {
      setRequested((current) => current === requested ? null : current);
    });
  }, [requested, pending, isFetching, fetchNextPage]);

  return {
    /** Oldest first. Undefined until loaded. */
    bars: data?.bars,
    /** Chosen by the backend for the period. */
    resolution: data?.resolution,
    oldestFrom: data?.oldestFrom,
    isFetching,
    isLoading: isPending,
    error: isFetchNextPageError ? null : error,
    hasOlder: hasNextPage,
    isLoadingOlder: pending || isFetchingNextPage,
    olderError: isFetchNextPageError ? error : null,
    /** Coalesce duplicate requests, even before the next render. */
    loadOlder() {
      if (active && hasNextPage && !isFetchingNextPage) {
        setRequested((current) => current ?? { selection });
      }
    },
    refetch: () => refetch(),
  };
}
