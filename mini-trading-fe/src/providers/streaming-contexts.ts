import { createContext } from 'react';
import type { StoreApi } from 'zustand/vanilla';

import type { ConnectionState } from '@/stores/connection/connection-store';
import type { LiveQuotesReader } from '@/stores/live-quotes/live-quotes-store';
import type { ChartSessions } from '@/streaming/chart/chart-coordinator';
import type { QuoteScopes } from '@/streaming/quotes/live-quotes';
import type { QuoteSubscriptions } from '@/streaming/subscriptions/subscription-manager';

/** Reading only: the connection manager is the one writer. */
export type ConnectionStoreReader = Pick<
  StoreApi<ConnectionState>,
  'getState' | 'getInitialState' | 'subscribe'
>;

// Separate contexts, so that each hook can reach only what it needs.
export const ConnectionStoreContext = createContext<ConnectionStoreReader | null>(null);
export const LiveQuotesStoreContext = createContext<LiveQuotesReader | null>(null);
export const ChartSessionsContext = createContext<ChartSessions | null>(null);
export const QuoteSubscriptionsContext = createContext<QuoteScopes | null>(null);
/** The page's scope, when it has one. `useQuoteSubscriptions` asks through it. */
export const QuoteScopeContext = createContext<QuoteSubscriptions | null>(null);
