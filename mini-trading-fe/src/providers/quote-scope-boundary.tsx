import { useEffect, useState, type PropsWithChildren } from 'react';

import { useRequiredContext } from '@/providers/required-context';
import { QuoteScopeContext, QuoteSubscriptionsContext } from '@/providers/streaming-contexts';

/**
 * Marks a page as the owner of the prices below it. Rows that stop asking for a symbol, because
 * they scrolled away, keep its last price in the store, so it is still there when they come back.
 * The prices are forgotten when the page unmounts.
 */
export function QuoteScopeBoundary({ children }: PropsWithChildren) {
  const scopes = useRequiredContext(QuoteSubscriptionsContext, 'QuoteScopeBoundary');
  // Made while rendering, because the rows below subscribe in their own effects, which run before
  // this component's. `openScope` registers nothing until a row asks, so a render that React
  // throws away leaves nothing behind.
  const [scope] = useState(() => scopes.openScope());
  useEffect(() => () => scope.close(), [scope]);
  return <QuoteScopeContext value={scope}>{children}</QuoteScopeContext>;
}
