import { queryOptions } from '@tanstack/react-query';

import type { WatchlistApi } from '@/api/watchlist/watchlist-api';
import { queryKeys } from '@/query/client/query-keys';

export function watchlistQueryOptions(api: WatchlistApi) {
  return queryOptions({
    queryKey: queryKeys.watchlist(),
    queryFn: ({ signal }) => api.getWatchlist(signal),
    // The user can change it on another device, so each new consumer reads it again.
    staleTime: 0,
  });
}
