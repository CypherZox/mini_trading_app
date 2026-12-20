import type { InstrumentSymbol } from '@/domain/symbols/normalize-symbol';
import type { UnixMilliseconds } from '@/domain/time';

export interface WatchlistItem {
  readonly symbol: InstrumentSymbol;
  readonly addedAt: UnixMilliseconds;
}

export interface Watchlist {
  /** In backend order, newest added first. */
  readonly items: readonly WatchlistItem[];
}
