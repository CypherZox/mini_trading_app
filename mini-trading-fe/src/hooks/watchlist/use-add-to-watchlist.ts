import { useMutation } from '@tanstack/react-query';

import { useFeatureApi } from '@/providers/feature-api-context';
import { addToWatchlistOptions } from '@/query/watchlist/watchlist-mutation-options';

export function useAddToWatchlist() {
  const { watchlist } = useFeatureApi('useAddToWatchlist');
  return useMutation(addToWatchlistOptions(watchlist));
}
