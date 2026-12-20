import { useStore } from 'zustand';

import type { InstrumentSymbol } from '@/domain/symbols/normalize-symbol';
import { useRequiredContext } from '@/providers/required-context';
import { LiveQuotesStoreContext } from '@/providers/streaming-contexts';
import { selectLiveQuote, type LiveQuoteState } from '@/stores/live-quotes/live-quotes-store';

/** Reads one symbol. It doesn't subscribe to it: `useQuoteSubscriptions` does. */
export function useLiveQuote(symbol: InstrumentSymbol): LiveQuoteState {
  const store = useRequiredContext(LiveQuotesStoreContext, 'useLiveQuote');
  return useStore(store, (state) => selectLiveQuote(state, symbol));
}
