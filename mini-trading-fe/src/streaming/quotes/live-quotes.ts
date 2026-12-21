import type { InstrumentSymbol } from '@/domain/symbols/normalize-symbol';
import { AppError } from '@/shared/errors/app-error';
import type { ScheduleFrame } from '@/shared/scheduling/frame';
import type { LiveQuotesStore } from '@/stores/live-quotes/live-quotes-store';
import type { ConnectionManager } from '@/streaming/connection/connection-manager';
import type { MarketMessage } from '@/streaming/protocol/messages';
import { createQuoteBuffer } from '@/streaming/quotes/quote-buffer';
import {
  createSubscriptionManager,
  type QuoteSubscriptions,
} from '@/streaming/subscriptions/subscription-manager';

/**
 * One page's claim on prices. A symbol that a scope has asked for keeps its last price in the
 * store, even after nobody is subscribed to it, until the scope closes. A scope that is closed and
 * then asked again opens itself again, as React's StrictMode needs.
 */
export interface QuoteScope extends QuoteSubscriptions {
  /** Forgets the prices that no other scope and no subscription still needs. */
  close(): void;
}

export interface QuoteScopes extends QuoteSubscriptions {
  /** Costs nothing until something is asked through it. */
  openScope(): QuoteScope;
}

export interface LiveQuotes extends QuoteScopes {
  /** Listens to the connection. Demand acquired earlier is kept. */
  start(): void;
  /** Stops listening and cancels the waiting frame. It can be started again. */
  stop(): void;
}

export interface LiveQuotesDependencies {
  readonly connection: Pick<ConnectionManager, 'send' | 'subscribe'>;
  readonly store: LiveQuotesStore;
  readonly scheduleFrame: ScheduleFrame;
}

/** Joins the connection, the demand for symbols, the buffer and the store. */
export function createLiveQuotes({
  connection,
  store,
  scheduleFrame,
}: LiveQuotesDependencies): LiveQuotes {
  let stopListening: (() => void) | null = null;

  const buffer = createQuoteBuffer({
    scheduleFrame,
    isWanted: (symbol) => store.read(symbol).status !== 'idle',
    readStored: (symbol) => store.read(symbol).quote,
    commit: store.applyQuotes,
  });

  /** Symbols that some subscription wants now. */
  const demanded = new Set<InstrumentSymbol>();
  /** What each open scope has asked for. */
  const openScopes = new Set<Set<InstrumentSymbol>>();
  const isKept = (symbol: InstrumentSymbol) =>
    [...openScopes].some((asked) => asked.has(symbol));

  function forget(symbols: readonly InstrumentSymbol[]): void {
    buffer.remove(symbols);
    store.remove(symbols);
  }

  const subscriptions = createSubscriptionManager({
    send: (message) => connection.send(message),
    onDemandChange({ added, removed }) {
      for (const symbol of added) demanded.add(symbol);
      for (const symbol of removed) demanded.delete(symbol);
      // A symbol that a page asked for keeps its last price after it is released, so a row that
      // scrolls away and back still shows a price.
      forget(removed.filter((symbol) => !isKept(symbol)));
      if (added.length > 0) store.startLoading(added);
    },
  });

  function markFailed(symbols: readonly InstrumentSymbol[], code: string, message: string): void {
    // A quote that is still waiting is older than this failure, and must not hide it.
    buffer.remove(symbols);
    store.markFailed(symbols, new AppError({ kind: 'protocol', code, message }));
  }

  function handleMessage(message: MarketMessage): void {
    switch (message.type) {
      case 'snapshot':
      case 'quotes':
        buffer.add(message.quotes);
        return;
      case 'unavailable':
        markFailed(message.symbols, 'symbol_unavailable', 'No price is available for this symbol');
        return;
      case 'bars':
        // Candles are for the chart, which listens to the connection itself.
        return;
      case 'error':
        // Only the bid and ask, or the candles, had no room. The price goes on.
        if (message.channel !== undefined) return;
        if (message.code === 'symbol_limit') subscriptions.onRefused(message.symbols);
        markFailed(message.symbols, message.code, message.message);
    }
  }

  function handleDisconnected(): void {
    buffer.clear();
    subscriptions.onDisconnected();
  }

  return {
    acquire: subscriptions.acquire,

    openScope() {
      const asked = new Set<InstrumentSymbol>();
      const ask = (symbols: readonly InstrumentSymbol[]) => {
        openScopes.add(asked);
        for (const symbol of symbols) asked.add(symbol);
      };
      return {
        acquire(symbols, channels) {
          ask(symbols);
          const handle = subscriptions.acquire(symbols, channels);
          return {
            update(next) {
              ask(next);
              handle.update(next);
            },
            release: handle.release,
          };
        },
        close() {
          const closed = [...asked];
          asked.clear();
          openScopes.delete(asked);
          // What is still subscribed is forgotten later, when its subscription is released.
          forget(closed.filter((symbol) => !demanded.has(symbol) && !isKept(symbol)));
        },
      };
    },

    start() {
      stopListening ??= connection.subscribe({
        onReady: subscriptions.onReady,
        onDisconnected: handleDisconnected,
        onMessage: handleMessage,
      });
    },

    stop() {
      stopListening?.();
      stopListening = null;
      handleDisconnected();
    },
  };
}
