import { queryOptions, type QueryClient } from '@tanstack/react-query';

import type { HistoryApi } from '@/api/history/history-api';
import { fitsInOneWindow } from '@/domain/history/fits-in-one-window';
import type { BarsPage, HistoryPeriod, HistoryWindow } from '@/domain/history/history';
import type { InstrumentSymbol } from '@/domain/symbols/normalize-symbol';
import { queryKeys } from '@/query/client/query-keys';
import { AppError } from '@/shared/errors/app-error';

/** The bars of an explicit window. `to` must not be after now. */
export function historyWindowQueryOptions(
  api: HistoryApi,
  symbol: InstrumentSymbol,
  window: HistoryWindow,
) {
  return queryOptions({
    queryKey: queryKeys.barWindow(symbol, window),
    queryFn: async ({ signal }: { signal: AbortSignal }) => {
      if (!fitsInOneWindow(window)) {
        throw new AppError({
          kind: 'request',
          code: 'invalid_window',
          message: 'A window of prices must hold from 1 to 2,000 bars',
        });
      }
      return api.getBars(symbol, window, signal);
    },
    // It is asked for because it has changed, and the chart keeps what it needs of the answer.
    staleTime: 0,
    gcTime: 0,
  });
}

export interface WindowRequest {
  readonly promise: Promise<BarsPage>;
  /** Aborts the request. The promise then rejects. */
  cancel(): void;
}

/** History that the live chart asks for by itself. */
export interface HistoryWindows {
  load(symbol: InstrumentSymbol, window: HistoryWindow): WindowRequest;
  /** Loads a period's pages again. Resolves when they are in the cache, or have failed. */
  reloadPeriod(symbol: InstrumentSymbol, period: HistoryPeriod): Promise<void>;
}

export interface HistoryWindowsDependencies {
  readonly queryClient: QueryClient;
  readonly api: HistoryApi;
}

export function createHistoryWindows({
  queryClient,
  api,
}: HistoryWindowsDependencies): HistoryWindows {
  return {
    load(symbol, window) {
      const options = historyWindowQueryOptions(api, symbol, window);
      return {
        promise: queryClient.fetchQuery(options),
        cancel: () =>
          void queryClient.cancelQueries({ queryKey: options.queryKey, exact: true }),
      };
    },
    reloadPeriod: (symbol, period) =>
      queryClient.invalidateQueries({ queryKey: queryKeys.bars(symbol, period), exact: true }),
  };
}
