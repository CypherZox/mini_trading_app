import type { InstrumentSymbol } from '@/domain/symbols/normalize-symbol';
import type { UnixMilliseconds } from '@/domain/time';

export type InstrumentSection = 'watchlist' | 'most_active';

export type InstrumentWarning = 'most_active_unavailable';

export interface MostActive {
  readonly rank: number;
  readonly volume: number;
  readonly tradeCount: number;
}

export interface Instrument {
  readonly symbol: InstrumentSymbol;
  readonly section: InstrumentSection;
  /** Null for a watchlist symbol that isn't in the ranking. */
  readonly mostActive: MostActive | null;
}

export interface InstrumentList {
  /** In backend order. */
  readonly items: readonly Instrument[];
  /** Null when the ranking wasn't available or wasn't needed. */
  readonly mostActiveAsOf: UnixMilliseconds | null;
  readonly warnings: readonly InstrumentWarning[];
}
