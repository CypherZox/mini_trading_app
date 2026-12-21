import { QueryClientProvider } from '@tanstack/react-query';
import { useEffect, useState, type PropsWithChildren } from 'react';

import { FeatureApiContext } from '@/providers/feature-api-context';
import { SessionContext } from '@/providers/session-context';
import {
  ChartSessionsContext,
  ConnectionStoreContext,
  LiveQuotesStoreContext,
  QuoteSubscriptionsContext,
} from '@/providers/streaming-contexts';
import type { AppRuntime } from '@/runtime/create-app-runtime';

export interface ApplicationProviderProps {
  /** Called once per mounted provider. A different function later has no effect. */
  readonly createRuntime: () => AppRuntime;
}

/** Runs the services while mounted, and gives hooks access to them. */
export function ApplicationProvider({
  createRuntime,
  children,
}: PropsWithChildren<ApplicationProviderProps>) {
  const [runtime] = useState(createRuntime);

  // In an effect, because React may render without mounting, and the web server never mounts.
  useEffect(() => {
    runtime.start();
    return () => runtime.stop();
  }, [runtime]);

  return (
    <QueryClientProvider client={runtime.queryClient}>
      <FeatureApiContext value={runtime.featureApi}>
        <SessionContext value={runtime.session}>
          <ConnectionStoreContext value={runtime.connectionStore}>
            <LiveQuotesStoreContext value={runtime.liveQuotesStore}>
              <QuoteSubscriptionsContext value={runtime.subscriptions}>
                <ChartSessionsContext value={runtime.chartSessions}>{children}</ChartSessionsContext>
              </QuoteSubscriptionsContext>
            </LiveQuotesStoreContext>
          </ConnectionStoreContext>
        </SessionContext>
      </FeatureApiContext>
    </QueryClientProvider>
  );
}
