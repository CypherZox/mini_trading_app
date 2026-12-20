import { QueryClient } from '@tanstack/react-query';

import { getRetryDelay, shouldRetry } from '@/query/client/retry-policy';
import type { AppError } from '@/shared/errors/app-error';

const DEFAULT_STALE_TIME_MS = 30_000;
const DEFAULT_GC_TIME_MS = 5 * 60_000;

declare module '@tanstack/react-query' {
  interface Register {
    /** Types the error of every query and mutation. Adapters must raise nothing else. */
    defaultError: AppError;
  }
}

export interface QueryClientOptions {
  /** How long data counts as fresh. */
  readonly staleTimeMs?: number;
  /** How long data stays in memory after its last consumer leaves. */
  readonly gcTimeMs?: number;
  readonly retryDelay?: (failureCount: number, error: unknown) => number;
}

/** Create one per application provider, and one per test. */
export function createQueryClient({
  staleTimeMs = DEFAULT_STALE_TIME_MS,
  gcTimeMs = DEFAULT_GC_TIME_MS,
  retryDelay = getRetryDelay,
}: QueryClientOptions = {}): QueryClient {
  return new QueryClient({
    defaultOptions: {
      queries: { staleTime: staleTimeMs, gcTime: gcTimeMs, retry: shouldRetry, retryDelay },
      // A write whose answer was lost may have succeeded, so repeating it is the user's decision.
      mutations: { gcTime: gcTimeMs, retry: false },
    },
  });
}
