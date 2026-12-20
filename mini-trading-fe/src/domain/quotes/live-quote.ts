import type { InstrumentSymbol } from '@/domain/symbols/normalize-symbol';
import type { UnixMilliseconds } from '@/domain/time';

export interface LiveQuote {
  readonly symbol: InstrumentSymbol;
  readonly price: number;
  /** Whether the price is the last trade or, before the first trade, the quote midpoint. */
  readonly basis: 'trade' | 'quote';
  readonly bid: number | null;
  readonly ask: number | null;
  /** Null until known. */
  readonly previousClose: number | null;
  /** Time of the trade or quote behind the price. It decides which quote is newer. */
  readonly asOf: UnixMilliseconds;
  readonly sentAt: UnixMilliseconds;
  readonly source: 'ws' | 'api';
}
