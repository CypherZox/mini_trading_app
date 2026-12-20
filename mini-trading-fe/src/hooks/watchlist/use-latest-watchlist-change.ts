import { useMutationState } from '@tanstack/react-query';

import type { InstrumentSymbol } from '@/domain/symbols/normalize-symbol';
import { watchlistMutationKeys } from '@/query/watchlist/watchlist-mutation-options';

/** The newest change to a symbol, made by any component. Undefined when there is none. */
export function useLatestWatchlistChange(symbol: InstrumentSymbol) {
  const changes = useMutationState({
    filters: {
      mutationKey: watchlistMutationKeys.all,
      predicate: ({ state }) => state.variables === symbol,
    },
    select: ({ options, state }) => ({
      isAdd: options.mutationKey?.[1] === watchlistMutationKeys.add[1],
      isPending: state.status === 'pending',
      error: state.error,
      submittedAt: state.submittedAt,
    }),
  });
  // Changes run in order, so if any is waiting, the newest is.
  return changes.at(-1);
}
