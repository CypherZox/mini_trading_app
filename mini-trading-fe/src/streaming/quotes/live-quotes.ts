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

export interface LiveQuotes extends QuoteSubscriptions {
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

  const subscriptions = createSubscriptionManager({
    send: (message) => connection.send(message),
    onDemandChange({ added, removed }) {
      buffer.remove(removed);
      store.remove(removed);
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
      case 'error':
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
