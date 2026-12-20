import { useEffect, useRef } from 'react';

import type { InstrumentSymbol } from '@/domain/symbols/normalize-symbol';
import { useRequiredContext } from '@/providers/required-context';
import { QuoteSubscriptionsContext } from '@/providers/streaming-contexts';
import type { SubscriptionHandle } from '@/streaming/subscriptions/subscription-manager';

const NO_SYMBOLS: readonly InstrumentSymbol[] = [];

/**
 * Asks for live prices of the symbols that are visible, while mounted and `active`. Call it once
 * per list, not once per row. The array doesn't need to be memoized.
 */
export function useQuoteSubscriptions(
  symbols: readonly InstrumentSymbol[],
  active: boolean,
): void {
  const subscriptions = useRequiredContext(QuoteSubscriptionsContext, 'useQuoteSubscriptions');
  const handle = useRef<SubscriptionHandle | null>(null);

  useEffect(() => {
    const acquired = subscriptions.acquire(NO_SYMBOLS);
    handle.current = acquired;
    return () => acquired.release();
  }, [subscriptions]);

  // Must come after the effect above, which supplies the handle.
  useEffect(() => {
    handle.current?.update(active ? symbols : NO_SYMBOLS);
  }, [subscriptions, symbols, active]);
}
