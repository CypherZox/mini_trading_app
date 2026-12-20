import { useQuery } from '@tanstack/react-query';

import { useFeatureApi } from '@/providers/feature-api-context';
import { watchlistQueryOptions } from '@/query/watchlist/watchlist-query-options';

/** The list as the backend last confirmed it, without waiting changes. */
export function useWatchlist() {
  const { watchlist } = useFeatureApi('useWatchlist');
  return useQuery(watchlistQueryOptions(watchlist));
}
