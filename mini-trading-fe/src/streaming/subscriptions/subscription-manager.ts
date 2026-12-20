import { getSubscriptionDiff, type SubscriptionDiff } from '@/domain/symbols/get-subscription-diff';
import type { InstrumentSymbol } from '@/domain/symbols/normalize-symbol';
import type { SubscriptionMessage } from '@/streaming/protocol/messages';

const MAX_SYMBOLS_PER_MESSAGE = 30;

/** One consumer's demand. */
export interface SubscriptionHandle {
  /** Replaces the symbols that this consumer wants. */
  update(symbols: readonly InstrumentSymbol[]): void;
  /** Ends this consumer's demand. Later calls do nothing. */
  release(): void;
}

export interface QuoteSubscriptions {
  acquire(symbols: readonly InstrumentSymbol[]): SubscriptionHandle;
}

export interface SubscriptionManager extends QuoteSubscriptions {
  /** The backend has no subscriptions from this connection yet. */
  onReady(): void;
  onDisconnected(): void;
  /** The backend had no room for these symbols. */
  onRefused(symbols: readonly InstrumentSymbol[]): void;
}

export interface SubscriptionManagerDependencies {
  /** Called only between `onReady` and `onDisconnected`. */
  readonly send: (message: SubscriptionMessage) => void;
  /** Reports symbols wanted by the first consumer, or no longer wanted by any. */
  readonly onDemandChange: (change: SubscriptionDiff) => void;
}

export function createSubscriptionManager({
  send,
  onDemandChange,
}: SubscriptionManagerDependencies): SubscriptionManager {
  const consumers = new Set<{ symbols: readonly InstrumentSymbol[] }>();
  let demanded: ReadonlySet<InstrumentSymbol> = new Set();
  /** Symbols in the backend's hands, including refused ones. */
  let subscribed: ReadonlySet<InstrumentSymbol> = new Set();
  const refused = new Set<InstrumentSymbol>();
  let isReady = false;
  let isUpdateScheduled = false;

  function sendInBatches(
    type: SubscriptionMessage['type'],
    symbols: readonly InstrumentSymbol[],
  ): void {
    for (let start = 0; start < symbols.length; start += MAX_SYMBOLS_PER_MESSAGE) {
      send({ type, symbols: symbols.slice(start, start + MAX_SYMBOLS_PER_MESSAGE) });
    }
  }

  function updateDemand(): void {
    const next = new Set([...consumers].flatMap(({ symbols }) => symbols));
    const change = getSubscriptionDiff(demanded, next);
    demanded = next;
    if (change.added.length > 0 || change.removed.length > 0) onDemandChange(change);
  }

  function updateSubscriptions(): void {
    if (!isReady) return;
    const { added, removed } = getSubscriptionDiff(subscribed, demanded);
    subscribed = demanded;

    const hasFreedRoom = removed.some((symbol) => !refused.has(symbol));
    for (const symbol of removed) refused.delete(symbol);
    const requestedAgain = hasFreedRoom ? [...refused] : [];
    if (hasFreedRoom) refused.clear();

    // Removals first, because they make room for the additions.
    sendInBatches('unsubscribe', removed);
    sendInBatches('subscribe', [...added, ...requestedAgain]);
  }

  /**
   * Waits for the current code to finish. When one component replaces another, React releases the
   * old demand and then acquires the new one, and only the difference matters.
   */
  function scheduleUpdate(): void {
    if (isUpdateScheduled) return;
    isUpdateScheduled = true;
    queueMicrotask(() => {
      isUpdateScheduled = false;
      updateDemand();
      updateSubscriptions();
    });
  }

  function forgetSubscriptions(): void {
    subscribed = new Set();
    refused.clear();
  }

  return {
    acquire(symbols) {
      const consumer = { symbols };
      consumers.add(consumer);
      scheduleUpdate();
      return {
        update(next) {
          consumer.symbols = next;
          scheduleUpdate();
        },
        release() {
          consumers.delete(consumer);
          scheduleUpdate();
        },
      };
    },

    onReady() {
      forgetSubscriptions();
      isReady = true;
      updateSubscriptions();
    },

    onDisconnected() {
      isReady = false;
      forgetSubscriptions();
    },

    onRefused(symbols) {
      for (const symbol of symbols) if (subscribed.has(symbol)) refused.add(symbol);
    },
  };
}
