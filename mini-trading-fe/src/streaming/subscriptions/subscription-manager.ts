import { getSubscriptionDiff, type SubscriptionDiff } from '@/domain/symbols/get-subscription-diff';
import type { InstrumentSymbol } from '@/domain/symbols/normalize-symbol';
import type { StreamChannel, SubscriptionMessage } from '@/streaming/protocol/messages';

const MAX_SYMBOLS_PER_MESSAGE = 30;
const CHANNELS = ['prices', 'quotes', 'bars'] as const;
const PRICES_ONLY: readonly StreamChannel[] = ['prices'];

/** One consumer's demand. */
export interface SubscriptionHandle {
  /** Replaces the symbols that this consumer wants. */
  update(symbols: readonly InstrumentSymbol[]): void;
  /** Ends this consumer's demand. Later calls do nothing. */
  release(): void;
}

export interface QuoteSubscriptions {
  /**
   * `channels` stay the same for as long as the handle lives. Prices only when left out. Other
   * channels are scarce, so they are for a page about one symbol, which must also ask for prices.
   */
  acquire(
    symbols: readonly InstrumentSymbol[],
    channels?: readonly StreamChannel[],
  ): SubscriptionHandle;
}

export interface SubscriptionManager extends QuoteSubscriptions {
  /** The backend has no subscriptions from this connection yet. */
  onReady(): void;
  onDisconnected(): void;
  /** The backend had no room for the prices of these symbols. */
  onRefused(symbols: readonly InstrumentSymbol[]): void;
}

export interface SubscriptionManagerDependencies {
  /** Called only between `onReady` and `onDisconnected`. */
  readonly send: (message: SubscriptionMessage) => void;
  /** Reports symbols whose price is wanted by the first consumer, or no longer by any. */
  readonly onDemandChange: (change: SubscriptionDiff) => void;
}

type SymbolsByChannel = Readonly<Record<StreamChannel, ReadonlySet<InstrumentSymbol>>>;

const createEmptyDemand = (): SymbolsByChannel => ({
  prices: new Set(),
  quotes: new Set(),
  bars: new Set(),
});

/** Symbols that change on the same channels go into the same message. */
function groupByChannels(
  symbolsOf: (channel: StreamChannel) => readonly InstrumentSymbol[],
): { channels: readonly StreamChannel[]; symbols: InstrumentSymbol[] }[] {
  const channelsBySymbol = new Map<InstrumentSymbol, StreamChannel[]>();
  for (const channel of CHANNELS) {
    for (const symbol of symbolsOf(channel)) {
      channelsBySymbol.set(symbol, [...(channelsBySymbol.get(symbol) ?? []), channel]);
    }
  }
  const groups = new Map<string, { channels: StreamChannel[]; symbols: InstrumentSymbol[] }>();
  for (const [symbol, channels] of channelsBySymbol) {
    const key = channels.join();
    const group = groups.get(key);
    if (group === undefined) groups.set(key, { channels, symbols: [symbol] });
    else group.symbols.push(symbol);
  }
  return [...groups.values()];
}

export function createSubscriptionManager({
  send,
  onDemandChange,
}: SubscriptionManagerDependencies): SubscriptionManager {
  const consumers = new Set<{
    symbols: readonly InstrumentSymbol[];
    readonly channels: readonly StreamChannel[];
  }>();
  let demanded = createEmptyDemand();
  /** Symbols in the backend's hands, including refused ones. */
  let subscribed = createEmptyDemand();
  const refused = new Set<InstrumentSymbol>();
  let isReady = false;
  let isUpdateScheduled = false;

  function sendInBatches(
    type: SubscriptionMessage['type'],
    symbolsOf: (channel: StreamChannel) => readonly InstrumentSymbol[],
  ): void {
    for (const { channels, symbols } of groupByChannels(symbolsOf)) {
      for (let start = 0; start < symbols.length; start += MAX_SYMBOLS_PER_MESSAGE) {
        const batch = symbols.slice(start, start + MAX_SYMBOLS_PER_MESSAGE);
        send({ type, symbols: batch, ...(channels.join() === 'prices' ? null : { channels }) });
      }
    }
  }

  function updateDemand(): void {
    const wantedOn = (channel: StreamChannel) =>
      new Set(
        [...consumers].flatMap(({ symbols, channels }) =>
          channels.includes(channel) ? symbols : [],
        ),
      );
    const next = { prices: wantedOn('prices'), quotes: wantedOn('quotes'), bars: wantedOn('bars') };
    const change = getSubscriptionDiff(demanded.prices, next.prices);
    demanded = next;
    if (change.added.length > 0 || change.removed.length > 0) onDemandChange(change);
  }

  function updateSubscriptions(): void {
    if (!isReady) return;
    const changes = {
      prices: getSubscriptionDiff(subscribed.prices, demanded.prices),
      quotes: getSubscriptionDiff(subscribed.quotes, demanded.quotes),
      bars: getSubscriptionDiff(subscribed.bars, demanded.bars),
    };
    const { added, removed } = changes.prices;
    subscribed = demanded;

    const hasFreedRoom = removed.some((symbol) => !refused.has(symbol));
    for (const symbol of removed) refused.delete(symbol);
    const requestedAgain = hasFreedRoom ? [...refused] : [];
    if (hasFreedRoom) refused.clear();

    // Removals first, because they make room for the additions.
    sendInBatches('unsubscribe', (channel) => changes[channel].removed);
    sendInBatches('subscribe', (channel) =>
      channel === 'prices' ? [...added, ...requestedAgain] : changes[channel].added,
    );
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
    subscribed = createEmptyDemand();
    refused.clear();
  }

  return {
    acquire(symbols, channels = PRICES_ONLY) {
      const consumer = { symbols, channels };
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
      for (const symbol of symbols) if (subscribed.prices.has(symbol)) refused.add(symbol);
    },
  };
}
