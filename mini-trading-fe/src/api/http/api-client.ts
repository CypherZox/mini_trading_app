import { waitUnlessCancelled } from '@/api/http/cancellation';
import type { HttpRequest, HttpTransport } from '@/api/http/http-transport';
import { AppError } from '@/shared/errors/app-error';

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
}

function isUnauthorized(error: unknown): boolean {
  return error instanceof AppError && error.status === 401 && error.code === 'unauthorized';
}

export function createApiClient({ transport, accessTokens }: ApiClientDependencies): ApiClient {
  function sendWithToken<T>(request: ApiRequest<T>, token: string): Promise<T> {
    return transport.send({ ...request, headers: { Authorization: `Bearer ${token}` } });
  }

  return {
    async request(request) {
      const token = await waitUnlessCancelled(
        () => accessTokens.getAccessToken(),
        request.signal,
      );
      try {
        return await sendWithToken(request, token);
      } catch (error) {
        if (!isUnauthorized(error)) throw error;
      }

      const renewedToken = await waitUnlessCancelled(
        () => accessTokens.renewAccessToken(token),
        request.signal,
      );
      // Outside the try block, so a second unauthorized response reaches the caller.
      return sendWithToken(request, renewedToken);
    },
  };
}
