import { createCancelledError, waitUnlessCancelled } from '@/api/http/cancellation';
import type { HttpRequest, HttpTransport } from '@/api/http/http-transport';
import { AppError } from '@/shared/errors/app-error';
import type { ScheduleTimeout } from '@/shared/scheduling/timeout';

const DEFAULT_TIMEOUT_MS = 10_000;

export interface AccessTokenProvider {
  getAccessToken(): Promise<string>;
  /**
   * Returns a token other than the rejected one. If that one was already replaced, it returns the
   * current token without renewing again.
   */
  renewAccessToken(rejectedToken: string): Promise<string>;
}

export type ApiRequest<T> = Omit<HttpRequest<T>, 'headers'>;

export interface ApiClient {
  /** Calls a protected endpoint. Rejects with an AppError. */
  request<T>(request: ApiRequest<T>): Promise<T>;
}

export interface ApiClientDependencies {
  readonly transport: HttpTransport;
  readonly accessTokens: AccessTokenProvider;
  readonly scheduleTimeout: ScheduleTimeout;
  readonly timeoutMs?: number;
}

function isUnauthorized(error: unknown): boolean {
  return error instanceof AppError && error.status === 401 && error.code === 'unauthorized';
}

function createTimeoutError(): AppError {
  return new AppError({
    kind: 'timeout',
    code: 'request_timeout',
    message: 'The server took too long to respond',
  });
}

export function createApiClient({
  transport,
  accessTokens,
  scheduleTimeout,
  timeoutMs = DEFAULT_TIMEOUT_MS,
}: ApiClientDependencies): ApiClient {
  function sendWithToken<T>(request: ApiRequest<T>, token: string): Promise<T> {
    return transport.send({ ...request, headers: { Authorization: `Bearer ${token}` } });
  }

  async function waitForAuthorization<T>(
    startWork: () => Promise<T>,
    signal: AbortSignal | undefined,
  ): Promise<T> {
    if (signal?.aborted) throw createCancelledError();

    let cancelTimer = () => {};
    const timedOut = new Promise<never>((_resolve, reject) => {
      cancelTimer = scheduleTimeout(() => {
        reject(createTimeoutError());
      }, timeoutMs);
    });
    try {
      // The race stops only this caller. Shared token work keeps running for everyone else.
      return await waitUnlessCancelled(
        () => Promise.race([timedOut, startWork()]),
        signal,
      );
    } finally {
      cancelTimer();
    }
  }

  return {
    async request(request) {
      const token = await waitForAuthorization(
        () => accessTokens.getAccessToken(),
        request.signal,
      );
      try {
        return await sendWithToken(request, token);
      } catch (error) {
        if (!isUnauthorized(error)) throw error;
      }

      const renewedToken = await waitForAuthorization(
        () => accessTokens.renewAccessToken(token),
        request.signal,
      );
      // Outside the try block, so a second unauthorized response reaches the caller.
      return sendWithToken(request, renewedToken);
    },
  };
}
