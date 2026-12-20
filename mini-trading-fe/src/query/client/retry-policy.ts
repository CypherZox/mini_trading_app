import { AppError } from '@/shared/errors/app-error';

const MAX_RETRIES = 2;
const FIRST_RETRY_DELAY_MS = 1000;

function isTransient(error: unknown): boolean {
  if (!(error instanceof AppError)) return false;
  if (error.kind === 'network' || error.kind === 'timeout') return true;
  return (
    error.kind === 'http' &&
    error.status !== null &&
    (error.status === 429 || error.status >= 500)
  );
}

/** `failureCount` is the number of earlier failures, so it is 0 for the first one. */
export function shouldRetry(failureCount: number, error: unknown): boolean {
  return failureCount < MAX_RETRIES && isTransient(error);
}

/** Uses the server's delay when there is one, otherwise 1 second and then 2. */
export function getRetryDelay(failureCount: number, error: unknown): number {
  const requestedDelay = error instanceof AppError ? error.retryAfterMs : null;
  return requestedDelay ?? FIRST_RETRY_DELAY_MS * 2 ** failureCount;
}
