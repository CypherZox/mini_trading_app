import type { Bar } from '@/domain/history/history';
import type { InstrumentSymbol } from '@/domain/symbols/normalize-symbol';

/** A candle from the stream. It means the same as a history bar with the same time. */
export interface LiveCandle extends Bar {
  readonly symbol: InstrumentSymbol;
  /** `daily` is today's running candle, and its time is the start of the trading day. */
  readonly kind: 'minute' | 'daily';
  /** A correction. It takes the place of the earlier candle with the same time. */
  readonly revised: boolean;
}
