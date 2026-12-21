import { decodeBarsPage } from '@/api/history/decode-bars-page';
import type { ApiClient } from '@/api/http/api-client';
import type { BarsPage, HistoryCursor, HistoryPeriod, HistoryWindow } from '@/domain/history/history';
import type { InstrumentSymbol } from '@/domain/symbols/normalize-symbol';

/** Periods, scroll cursors and fixed candle-repair windows are mutually exclusive. */
export type HistoryRequest =
  | {
      readonly period: HistoryPeriod;
      readonly resolution?: never;
      readonly before?: never;
      readonly from?: never;
      readonly to?: never;
    }
  | (HistoryWindow & { readonly period?: never; readonly before?: never })
  | (HistoryCursor & { readonly period?: never; readonly from?: never; readonly to?: never });

export interface HistoryApi {
  getBars(
    symbol: InstrumentSymbol,
    request: HistoryRequest,
    signal?: AbortSignal,
  ): Promise<BarsPage>;
}

export interface HistoryApiDependencies {
  readonly client: ApiClient;
}

export function createHistoryApi({ client }: HistoryApiDependencies): HistoryApi {
  return {
    getBars: (symbol, { period, resolution, from, to, before }, signal) =>
      client.request({
        method: 'GET',
        // A normalized symbol holds only characters that are safe in a path.
        path: `/v1/instruments/${symbol}/bars`,
        query: { period, resolution, from, to, before },
        signal,
        decode: decodeBarsPage,
      }),
  };
}
