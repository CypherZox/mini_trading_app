import { mutationOptions, type QueryClient } from '@tanstack/react-query';

import type { WatchlistApi } from '@/api/watchlist/watchlist-api';
import type { InstrumentSymbol } from '@/domain/symbols/normalize-symbol';
import type { Watchlist } from '@/domain/watchlist/watchlist';
import { queryKeys } from '@/query/client/query-keys';
import type { AppError } from '@/shared/errors/app-error';

export const watchlistMutationKeys = {
  all: ['watchlist'],
  add: ['watchlist', 'add'],
  remove: ['watchlist', 'remove'],
} as const;

/** True when the backend's list may differ from the cached one after a failed change. */
function mayDifferFromCache({ kind, status, code }: AppError): boolean {
  return (
    kind === 'network' ||
    kind === 'timeout' ||
    kind === 'decoding' ||
    (status !== null && status >= 500) ||
    code === 'watchlist_full'
  );
}

async function storeConfirmedList(client: QueryClient, watchlist: Watchlist): Promise<void> {
  const queryKey = queryKeys.watchlist();
  // A read that started before this change could answer later with the older list.
  await client.cancelQueries({ queryKey });
  client.setQueryData(queryKey, watchlist);
  // Not awaited, so the next change doesn't wait for it.
  void client.invalidateQueries({ queryKey: queryKeys.instruments() });
}

function reloadLists(client: QueryClient): void {
  void client.invalidateQueries({ queryKey: queryKeys.watchlist() });
  void client.invalidateQueries({ queryKey: queryKeys.instruments() });
}

function watchlistMutationOptions(
  mutationKey: typeof watchlistMutationKeys.add | typeof watchlistMutationKeys.remove,
  change: (symbol: InstrumentSymbol) => Promise<Watchlist>,
) {
  return mutationOptions({
    mutationKey,
    mutationFn: change,
    // Each answer holds the whole list, so changes run one at a time, in order.
    scope: { id: 'watchlist' },
    onSuccess: (watchlist, _symbol, _result, { client }) => storeConfirmedList(client, watchlist),
    onError: (error, _symbol, _result, { client }) => {
      if (mayDifferFromCache(error)) reloadLists(client);
    },
  });
}

export const addToWatchlistOptions = (api: WatchlistApi) =>
  watchlistMutationOptions(watchlistMutationKeys.add, (symbol) => api.add(symbol));

export const removeFromWatchlistOptions = (api: WatchlistApi) =>
  watchlistMutationOptions(watchlistMutationKeys.remove, (symbol) => api.remove(symbol));
