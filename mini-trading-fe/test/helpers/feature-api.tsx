import { QueryClientProvider } from '@tanstack/react-query';
import type { PropsWithChildren } from 'react';

import { FeatureApiContext, type FeatureApi } from '@/providers/feature-api-context';
import { createTestQueryClient } from '@test/helpers/query';

async function unexpectedCall(): Promise<never> {
  throw new Error('This test did not expect this API call');
}

const unusedApi: FeatureApi = {
  instruments: { getInstruments: unexpectedCall },
  watchlist: { getWatchlist: unexpectedCall, add: unexpectedCall, remove: unexpectedCall },
  history: { getBars: unexpectedCall },
};

/** Provides the given APIs and a fresh cache. Calling an API that wasn't given fails. */
export function createFeatureWrapper(overrides: Partial<FeatureApi>) {
  const queryClient = createTestQueryClient();
  const featureApi = { ...unusedApi, ...overrides };
  function wrapper({ children }: PropsWithChildren) {
    return (
      <QueryClientProvider client={queryClient}>
        <FeatureApiContext value={featureApi}>{children}</FeatureApiContext>
      </QueryClientProvider>
    );
  }
  return { queryClient, wrapper };
}
