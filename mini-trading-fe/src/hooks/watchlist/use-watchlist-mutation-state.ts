import type { InstrumentSymbol } from '@/domain/symbols/normalize-symbol';
import { useLatestWatchlistChange } from '@/hooks/watchlist/use-latest-watchlist-change';

/** The state of a symbol's latest change, whichever component made it. */
export function useWatchlistMutationState(symbol: InstrumentSymbol) {
  const change = useLatestWatchlistChange(symbol);
  return { isPending: change?.isPending ?? false, error: change?.error ?? null };
}
