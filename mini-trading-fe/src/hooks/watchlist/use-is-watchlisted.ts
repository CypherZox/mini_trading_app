import { useQuery } from '@tanstack/react-query';

import type { InstrumentSymbol } from '@/domain/symbols/normalize-symbol';
import { useLatestWatchlistChange } from '@/hooks/watchlist/use-latest-watchlist-change';
import { useFeatureApi } from '@/providers/feature-api-context';
import { watchlistQueryOptions } from '@/query/watchlist/watchlist-query-options';

/** Includes a change that is still waiting. Undefined until membership is known. */
export function useIsWatchlisted(symbol: InstrumentSymbol): boolean | undefined {
  const { watchlist } = useFeatureApi('useIsWatchlisted');
  const { data: isConfirmed } = useQuery({
    ...watchlistQueryOptions(watchlist),
    select: ({ items }) => items.some((item) => item.symbol === symbol),
  });
  const change = useLatestWatchlistChange(symbol);
  return change?.isPending ? change.isAdd : isConfirmed;
}
