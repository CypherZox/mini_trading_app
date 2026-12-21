import type { InstrumentSymbol } from '@/domain/symbols/normalize-symbol';
import type { UnixSeconds } from '@/domain/time';

export type HistoryPeriod = '1D' | '1W' | '1M' | '3M' | '1Y' | '5Y';

/** The backend accepts `1Min` only in an explicit window and never chooses it for a period. */
export type HistoryResolution = '1Min' | '5Min' | '30Min' | '1Hour' | '1Day' | '1Week';

export interface HistoryCursor {
  readonly resolution: Exclude<HistoryResolution, '1Min'>;
  /** Exclusive start time of the oldest loaded page. */
  readonly before: UnixSeconds;
}

export interface HistoryWindow {
  readonly resolution: HistoryResolution;
  /** Inclusive. */
  readonly from: UnixSeconds;
  /** Exclusive. */
  readonly to: UnixSeconds;
}

export interface Bar {
  readonly time: UnixSeconds;
  readonly open: number;
  readonly high: number;
  readonly low: number;
  readonly close: number;
  /** Fractional for crypto. */
  readonly volume: number;
  readonly tradeCount: number;
  readonly vwap: number;
}

/** The window is the one the backend used, which can differ from the one requested. */
export interface BarsPage extends HistoryWindow {
  readonly symbol: InstrumentSymbol;
  /** Null for an explicit window. */
  readonly period: HistoryPeriod | null;
  readonly hasMore: boolean;
  readonly points: readonly Bar[];
}
