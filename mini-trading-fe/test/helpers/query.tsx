import { QueryClientProvider } from '@tanstack/react-query';
import type { PropsWithChildren } from 'react';

import { createQueryClient } from '@/query/client/create-query-client';

/** A fresh cache for one test. Retries are immediate, and no clean-up timer is left running. */
export function createTestQueryClient() {
  return createQueryClient({ retryDelay: () => 0, gcTimeMs: Infinity });
}

export function createQueryWrapper(queryClient = createTestQueryClient()) {
  function wrapper({ children }: PropsWithChildren) {
    return <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>;
  }
  return { queryClient, wrapper };
}
