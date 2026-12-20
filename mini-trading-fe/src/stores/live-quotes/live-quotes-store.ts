import { createStore, type StoreApi } from 'zustand/vanilla';

import { isSameQuote } from '@/domain/quotes/is-same-quote';
import type { LiveQuote } from '@/domain/quotes/live-quote';
import type { InstrumentSymbol } from '@/domain/symbols/normalize-symbol';
import type { AppError } from '@/shared/errors/app-error';

export type LiveQuoteState =
  | { readonly status: 'idle' | 'loading'; readonly quote: null; readonly error: null }
  | { readonly status: 'success'; readonly quote: LiveQuote; readonly error: null }
  /** `quote` is the last price before the failure. */
  | { readonly status: 'error'; readonly quote: LiveQuote | null; readonly error: AppError };

export interface LiveQuotesState {
  /** Only symbols that somebody asked for. */
  readonly quotes: ReadonlyMap<InstrumentSymbol, LiveQuoteState>;
}

/** What hooks may use: reading and subscribing. */
export type LiveQuotesReader = Pick<
  StoreApi<LiveQuotesState>,
  'getState' | 'getInitialState' | 'subscribe'
>;

/** Each change is one update, whatever the number of symbols. Unchanged symbols keep their object. */
export interface LiveQuotesStore extends LiveQuotesReader {
  read(symbol: InstrumentSymbol): LiveQuoteState;
  /** A symbol that already has a price keeps it, so asking again doesn't blank it. */
  startLoading(symbols: readonly InstrumentSymbol[]): void;
  applyQuotes(quotes: readonly LiveQuote[]): void;
  /** Keeps the last price. The next quote clears the error. */
  markFailed(symbols: readonly InstrumentSymbol[], error: AppError): void;
  remove(symbols: readonly InstrumentSymbol[]): void;
}

export const IDLE_QUOTE: LiveQuoteState = { status: 'idle', quote: null, error: null };
const LOADING_QUOTE: LiveQuoteState = { status: 'loading', quote: null, error: null };

export const selectLiveQuote = ({ quotes }: LiveQuotesState, symbol: InstrumentSymbol) =>
  quotes.get(symbol) ?? IDLE_QUOTE;

export function createLiveQuotesStore(): LiveQuotesStore {
  const store = createStore<LiveQuotesState>()(() => ({ quotes: new Map() }));
  const { getState, getInitialState, subscribe, setState } = store;

  /** Replaces the state of symbols that are present. `change` returns null to leave one alone. */
  function updatePresent(
    changes: readonly (readonly [InstrumentSymbol, (state: LiveQuoteState) => LiveQuoteState | null])[],
  ): void {
    const next = new Map(getState().quotes);
    let hasChanged = false;
    for (const [symbol, change] of changes) {
      const current = next.get(symbol);
      const changed = current === undefined ? null : change(current);
      if (changed === null) continue;
      next.set(symbol, changed);
      hasChanged = true;
    }
    if (hasChanged) setState({ quotes: next });
  }

  return {
    getState,
    getInitialState,
    subscribe,

    read: (symbol) => selectLiveQuote(getState(), symbol),

    startLoading(symbols) {
      const next = new Map(getState().quotes);
      for (const symbol of symbols) {
        const current = next.get(symbol);
        if (current?.quote == null) next.set(symbol, LOADING_QUOTE);
      }
      setState({ quotes: next });
    },

    applyQuotes(quotes) {
      updatePresent(
        quotes.map((quote) => [
          quote.symbol,
          (state) =>
            state.status === 'success' && isSameQuote(state.quote, quote)
              ? null
              : { status: 'success', quote, error: null },
        ]),
      );
    },

    markFailed(symbols, error) {
      updatePresent(
        symbols.map((symbol) => [symbol, ({ quote }) => ({ status: 'error', quote, error })]),
      );
    },

    remove(symbols) {
      const next = new Map(getState().quotes);
      const removed = symbols.filter((symbol) => next.delete(symbol));
      if (removed.length > 0) setState({ quotes: next });
    },
  };
}
