import type { HistoryPeriod, HistoryWindow } from '@/domain/history/history';
import type { InstrumentSymbol } from '@/domain/symbols/normalize-symbol';

/** The only source of Query keys. Never put credentials in a key: keys are easy to log. */
export const queryKeys = {
  instruments: () => ['instruments'] as const,
  watchlist: () => ['watchlist'] as const,
  bars: (symbol: InstrumentSymbol, period: HistoryPeriod) => ['bars', symbol, period] as const,
  barWindow: (symbol: InstrumentSymbol, { resolution, from, to }: HistoryWindow) =>
    ['bars', symbol, resolution, from, to] as const,
};
