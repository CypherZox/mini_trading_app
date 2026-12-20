import { useMutation } from '@tanstack/react-query';

import { useFeatureApi } from '@/providers/feature-api-context';
import { removeFromWatchlistOptions } from '@/query/watchlist/watchlist-mutation-options';

export function useRemoveFromWatchlist() {
  const { watchlist } = useFeatureApi('useRemoveFromWatchlist');
  return useMutation(removeFromWatchlistOptions(watchlist));
}
