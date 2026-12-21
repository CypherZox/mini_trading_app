import { useEffect, useMemo, useSyncExternalStore } from 'react';

import type { HistoryPeriod } from '@/domain/history/history';
import type { InstrumentSymbol } from '@/domain/symbols/normalize-symbol';
import { usePriceHistory } from '@/hooks/history/use-price-history';
import { useRequiredContext } from '@/providers/required-context';
import { ChartSessionsContext } from '@/providers/streaming-contexts';

/**
 * Everything that one chart needs. Candles don't pass through React: they go from the
 * coordinator to the listener given to `attach`, at most once per frame. `isActive` is false
 * while another page covers this one.
 */
export function useStockChart(symbol: InstrumentSymbol, period: HistoryPeriod, isActive: boolean) {
  const sessions = useRequiredContext(ChartSessionsContext, 'useStockChart');
  const session = useMemo(() => sessions.open(symbol), [sessions, symbol]);
  const live = useSyncExternalStore(session.subscribe, session.getState);
  const history = usePriceHistory(symbol, period, isActive);
  const { bars, resolution, oldestFrom, hasOlder, isLoadingOlder, olderError } = history;

  useEffect(() => {
    session.setHistory(
      period,
      bars === undefined || resolution === undefined ? null : { bars, resolution },
    );
  }, [session, period, bars, resolution]);

  useEffect(() => {
    if (!isActive) return;
    session.start();
    return () => session.stop();
  }, [session, isActive]);

  const canLoadOlder =
    isActive && oldestFrom !== undefined && bars !== undefined && bars.length > 0 &&
    hasOlder && !isLoadingOlder && !olderError;

  return {
    /** The history without live changes. Undefined until loaded. */
    bars,
    isLoading: history.isLoading,
    error: history.error,
    hasOlder,
    isLoadingOlder,
    olderError,
    isFetching: history.isFetching,
    /** Names the next older page, so that a chart asks for each one once. Null when it must not. */
    olderKey: canLoadOlder ? `${symbol}|${period}|${oldestFrom}` : null,
    /** How live the candles are. It changes with the connection, not with each price. */
    live,
    attach: session.attach,
    loadOlder: history.loadOlder,
    reload: () => void history.refetch(),
  };
}

export type StockChartData = ReturnType<typeof useStockChart>;
