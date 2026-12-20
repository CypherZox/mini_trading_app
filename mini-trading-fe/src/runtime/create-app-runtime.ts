import type { QueryClient } from '@tanstack/react-query';

import { createAuthApi } from '@/api/auth/auth-api';
import { createHistoryApi } from '@/api/history/history-api';
import { createApiClient } from '@/api/http/api-client';
import { createHttpTransport } from '@/api/http/http-transport';
import { createInstrumentsApi } from '@/api/instruments/instruments-api';
import { createWatchlistApi } from '@/api/watchlist/watchlist-api';
import { createSessionManager } from '@/auth/session/session-manager';
import type { Environment } from '@/config/environment';
import type { FeatureApi } from '@/providers/feature-api-context';
import type { SessionStatusSource } from '@/providers/session-context';
import type { ConnectionStoreReader } from '@/providers/streaming-contexts';
import { createQueryClient } from '@/query/client/create-query-client';
import { createAppLifecycle } from '@/runtime/lifecycle/app-lifecycle';
import type { Platform } from '@/runtime/platform';
import { createCredentialStorage } from '@/storage/credentials/credential-storage';
import { createConnectionStore } from '@/stores/connection/connection-store';
import {
  createLiveQuotesStore,
  type LiveQuotesReader,
} from '@/stores/live-quotes/live-quotes-store';
import { createConnectionManager } from '@/streaming/connection/connection-manager';
import { createSocketTransport } from '@/streaming/connection/socket-transport';
import { createLiveQuotes } from '@/streaming/quotes/live-quotes';
import type { QuoteSubscriptions } from '@/streaming/subscriptions/subscription-manager';

/** The parts that hooks may reach, and the switch that runs everything. */
export interface AppRuntime {
  readonly queryClient: QueryClient;
  readonly featureApi: FeatureApi;
  readonly session: SessionStatusSource;
  readonly connectionStore: ConnectionStoreReader;
  readonly liveQuotesStore: LiveQuotesReader;
  readonly subscriptions: QuoteSubscriptions;
  start(): void;
  /** Releases the socket, timers and listeners. It can be started again. */
  stop(): void;
}

export interface AppRuntimeDependencies {
  readonly environment: Environment;
  readonly platform: Platform;
}

/** The only place that knows how the services fit together. Nothing runs until `start`. */
export function createAppRuntime({ environment, platform }: AppRuntimeDependencies): AppRuntime {
  const { scheduleTimeout, now } = platform;

  const transport = createHttpTransport({
    fetch: platform.fetch,
    baseUrl: environment.apiUrl,
    scheduleTimeout,
  });
  const session = createSessionManager({
    authApi: createAuthApi({ transport }),
    storage: createCredentialStorage({ storage: platform.credentialStorage }),
    now,
  });
  const client = createApiClient({ transport, accessTokens: session, scheduleTimeout });

  const connectionStore = createConnectionStore();
  const connection = createConnectionManager({
    auth: session,
    openSocket: createSocketTransport({
      createSocket: platform.createSocket,
      url: environment.wsUrl,
    }),
    store: connectionStore,
    scheduleTimeout,
    now,
    random: platform.random,
  });

  const liveQuotesStore = createLiveQuotesStore();
  const liveQuotes = createLiveQuotes({
    connection,
    store: liveQuotesStore,
    scheduleFrame: platform.scheduleFrame,
  });
  const lifecycle = createAppLifecycle({
    appState: platform.appState,
    connection,
    focus: platform.focus,
  });

  return {
    queryClient: createQueryClient(),
    featureApi: {
      instruments: createInstrumentsApi({ client }),
      watchlist: createWatchlistApi({ client }),
      history: createHistoryApi({ client }),
    },
    // Not the manager itself, which can return tokens.
    session: { getStatus: session.getStatus, subscribe: session.subscribe },
    connectionStore,
    liveQuotesStore,
    subscriptions: { acquire: liveQuotes.acquire },

    start() {
      // Listens first, so that it can't miss the connection becoming ready.
      liveQuotes.start();
      lifecycle.start();
    },

    stop() {
      lifecycle.stop();
      liveQuotes.stop();
    },
  };
}
