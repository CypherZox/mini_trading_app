import { normalizeSymbol } from '@/domain/symbols/normalize-symbol';
import { unixMilliseconds } from '@/domain/time';
import type { Watchlist, WatchlistItem } from '@/domain/watchlist/watchlist';
import { isInteger } from '@/shared/validation/is-integer';
import { isRecord } from '@/shared/validation/is-record';

function decodeItem(value: unknown): WatchlistItem {
  if (
    !isRecord(value) ||
    typeof value.symbol !== 'string' ||
    !isInteger(value.addedAt)
  ) {
    throw new Error('Expected a watchlist item');
  }
  const symbol = normalizeSymbol(value.symbol);
  if (symbol === null) throw new Error('Expected a valid symbol');
  return { symbol, addedAt: unixMilliseconds(value.addedAt) };
}

/** Throws unless every item can be read: leaving one out would hide a symbol from the user. */
export function decodeWatchlist(body: unknown): Watchlist {
  if (!isRecord(body) || !Array.isArray(body.items)) throw new Error('Expected a watchlist');
  return { items: body.items.map(decodeItem) };
}
