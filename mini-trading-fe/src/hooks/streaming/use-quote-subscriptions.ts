import { use, useEffect, useRef } from 'react';

import type { InstrumentSymbol } from '@/domain/symbols/normalize-symbol';
import { useRequiredContext } from '@/providers/required-context';
import { QuoteScopeContext, QuoteSubscriptionsContext } from '@/providers/streaming-contexts';
import type { StreamChannel } from '@/streaming/protocol/messages';
import type { SubscriptionHandle } from '@/streaming/subscriptions/subscription-manager';

const NO_SYMBOLS: readonly InstrumentSymbol[] = [];

/**
 * Asks for live prices of the symbols that are visible, while mounted and `active`. Use it in a
 * row of a virtualized list (one symbol) or once for a list that is fully on screen. Consumers
 * are merged, so a symbol that two of them want is asked for once. The array doesn't need to be
 * memoized.
 *
 * `channels` is prices only when left out. A page about one symbol passes a constant with more.
 *
 * Inside a `QuoteScopeBoundary`, a symbol that is released (a row scrolled away) keeps its last
 * price until the page unmounts.
 */
export function useQuoteSubscriptions(
  symbols: readonly InstrumentSymbol[],
  active: boolean,
  channels?: readonly StreamChannel[],
): void {
  const all = useRequiredContext(QuoteSubscriptionsContext, 'useQuoteSubscriptions');
  // Inside a QuoteScopeBoundary, the page's scope keeps the prices of symbols that are released.
  const subscriptions = use(QuoteScopeContext) ?? all;
  const handle = useRef<SubscriptionHandle | null>(null);

  useEffect(() => {
    const acquired = subscriptions.acquire(NO_SYMBOLS, channels);
    handle.current = acquired;
    return () => acquired.release();
  }, [subscriptions, channels]);

  // Must come after the effect above, which supplies the handle.
  useEffect(() => {
    handle.current?.update(active ? symbols : NO_SYMBOLS);
  }, [subscriptions, channels, symbols, active]);
}
