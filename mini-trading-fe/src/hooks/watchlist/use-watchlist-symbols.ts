import { useQuery } from '@tanstack/react-query';

import type { Watchlist } from '@/domain/watchlist/watchlist';
import { useFeatureApi } from '@/providers/feature-api-context';
import { watchlistQueryOptions } from '@/query/watchlist/watchlist-query-options';

const selectSymbols = ({ items }: Watchlist) => items.map(({ symbol }) => symbol);

/** The confirmed symbols, newest added first. */
export function useWatchlistSymbols() {
  const { watchlist } = useFeatureApi('useWatchlistSymbols');
  return useQuery({ ...watchlistQueryOptions(watchlist), select: selectSymbols });
}
