import { useStore } from 'zustand';

import { calculatePriceChange, type PriceChange } from '@/domain/quotes/calculate-price-change';
import type { InstrumentSymbol } from '@/domain/symbols/normalize-symbol';
import { useRequiredContext } from '@/providers/required-context';
import { LiveQuotesStoreContext } from '@/providers/streaming-contexts';
import { selectLiveQuote } from '@/stores/live-quotes/live-quotes-store';

/** The unrounded move since the previous close. Both values are null until it is known. */
export function usePriceChange(symbol: InstrumentSymbol): PriceChange {
  const store = useRequiredContext(LiveQuotesStoreContext, 'usePriceChange');
  // Two plain numbers, so a new bid or ask doesn't render.
  const price = useStore(store, (state) => selectLiveQuote(state, symbol).quote?.price);
  const previousClose = useStore(
    store,
    (state) => selectLiveQuote(state, symbol).quote?.previousClose ?? null,
  );
  return price === undefined
    ? { absolute: null, percentage: null }
    : calculatePriceChange(price, previousClose);
}
