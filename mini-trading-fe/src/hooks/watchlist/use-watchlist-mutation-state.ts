import { useEffect, useState } from 'react';

import type { InstrumentSymbol } from '@/domain/symbols/normalize-symbol';
import { useLatestWatchlistChange } from '@/hooks/watchlist/use-latest-watchlist-change';

/** Matches the watchlist contract: an error stays until the next change, or five minutes. */
const ERROR_LIFETIME_MS = 5 * 60_000;

function errorHasExpired(submittedAt: number): boolean {
  return Date.now() - submittedAt >= ERROR_LIFETIME_MS;
}

/** The state of a symbol's latest change, whichever component made it. */
export function useWatchlistMutationState(symbol: InstrumentSymbol) {
  const change = useLatestWatchlistChange(symbol);
  const [, setExpiryTick] = useState(0);
  const error = change?.error ?? null;
  const submittedAt = change?.submittedAt ?? 0;
  const isPending = change?.isPending ?? false;
  const expired = error !== null && !isPending && errorHasExpired(submittedAt);

  useEffect(() => {
    if (error === null || isPending || expired) return;
    const remainingMs = submittedAt + ERROR_LIFETIME_MS - Date.now();
    const timer = setTimeout(() => setExpiryTick((tick) => tick + 1), Math.max(remainingMs, 0));
    return () => clearTimeout(timer);
  }, [error, expired, isPending, submittedAt]);

  return { isPending, error: expired ? null : error };
}
