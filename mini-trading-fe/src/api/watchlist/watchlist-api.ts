import type { ApiClient } from '@/api/http/api-client';
import { decodeWatchlist } from '@/api/watchlist/decode-watchlist';
import type { InstrumentSymbol } from '@/domain/symbols/normalize-symbol';
import type { Watchlist } from '@/domain/watchlist/watchlist';

/** Every operation returns the whole watchlist as it is afterwards, newest added first. */
export interface WatchlistApi {
  getWatchlist(signal?: AbortSignal): Promise<Watchlist>;
  /** Succeeds without a change when the symbol is already there. */
  add(symbol: InstrumentSymbol): Promise<Watchlist>;
  /** Succeeds without a change when the symbol isn't there. */
  remove(symbol: InstrumentSymbol): Promise<Watchlist>;
}

export interface WatchlistApiDependencies {
  readonly client: ApiClient;
}

const PATH = '/v1/watchlist';

// A normalized symbol holds only characters that are safe in a path, so it isn't encoded.
export function createWatchlistApi({ client }: WatchlistApiDependencies): WatchlistApi {
  return {
    getWatchlist: (signal) =>
      client.request({ method: 'GET', path: PATH, signal, decode: decodeWatchlist }),

    add: (symbol) =>
      client.request({ method: 'PUT', path: `${PATH}/${symbol}`, decode: decodeWatchlist }),

    remove: (symbol) =>
      client.request({ method: 'DELETE', path: `${PATH}/${symbol}`, decode: decodeWatchlist }),
  };
}
