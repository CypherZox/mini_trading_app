import { AppError } from '@/shared/errors/app-error';

export function createCancelledError(): AppError {
  return new AppError({
    kind: 'cancelled',
    code: 'request_cancelled',
    message: 'The request was cancelled',
  });
}

/**
 * Waits for shared work until the signal aborts. Only this caller stops waiting; the work itself
 * continues for everyone else. It isn't started when the signal has already aborted.
 */
export async function waitUnlessCancelled<T>(
  startWork: () => Promise<T>,
  signal: AbortSignal | undefined,
): Promise<T> {
  if (signal === undefined) return startWork();
  if (signal.aborted) throw createCancelledError();

  let onAbort = () => {};
  const cancelled = new Promise<never>((_resolve, reject) => {
    onAbort = () => reject(createCancelledError());
    signal.addEventListener('abort', onAbort);
  });
  try {
    return await Promise.race([cancelled, startWork()]);
  } finally {
    signal.removeEventListener('abort', onAbort);
  }
}
