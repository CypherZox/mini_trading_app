import { useEffect, useState } from 'react';

import type { InstrumentSymbol } from '@/domain/symbols/normalize-symbol';
import { useLatestWatchlistChange } from '@/hooks/watchlist/use-latest-watchlist-change';

/** Matches the watchlist contract: an error stays until the next change, or five minutes. */
const ERROR_LIFETIME_MS = 5 * 60_000;

/** The state of a symbol's latest change, whichever component made it. */
export function useWatchlistMutationState(symbol: InstrumentSymbol) {
  const change = useLatestWatchlistChange(symbol);
  const error = change?.error ?? null;
  const submittedAt = change?.submittedAt ?? 0;
  // Kept in state, because React Compiler reuses results that were computed from the clock.
  const [expiredSubmittedAt, setExpiredSubmittedAt] = useState<number | null>(null);

  useEffect(() => {
    if (error === null) return;
    const remainingMs = submittedAt + ERROR_LIFETIME_MS - Date.now();
    const timer = setTimeout(() => setExpiredSubmittedAt(submittedAt), Math.max(remainingMs, 0));
    return () => clearTimeout(timer);
  }, [error, submittedAt]);

  return {
    isPending: change?.isPending ?? false,
    error: expiredSubmittedAt === submittedAt ? null : error,
  };
}
