import type { components } from '@/api/generated/auth';
import type { HttpTransport } from '@/api/http/http-transport';
import { parseCredentials, type Credentials } from '@/auth/session/credentials';
import { isRecord } from '@/shared/validation/is-record';

type RefreshTokenRequest = components['schemas']['RefreshTokenRequest'];
type TokenPair = components['schemas']['TokenPair'];

const TOKEN_TYPE: TokenPair['tokenType'] = 'Bearer';

export interface AuthApi {
  signInGuest(): Promise<Credentials>;
  /** Uses up the refresh token, whatever the outcome, except when it is rate limited. */
  refresh(refreshToken: string): Promise<Credentials>;
}

export interface AuthApiDependencies {
  /** Not the API client: a refused refresh must not start another one. */
  readonly transport: HttpTransport;
}

function decodeTokenPair(body: unknown): Credentials {
  const credentials =
    isRecord(body) && body.tokenType === TOKEN_TYPE ? parseCredentials(body) : null;
  if (credentials === null) throw new Error('Expected a token pair');
  return credentials;
}

export function createAuthApi({ transport }: AuthApiDependencies): AuthApi {
  return {
    signInGuest: () =>
      transport.send({ method: 'POST', path: '/v1/auth/guest', decode: decodeTokenPair }),

    refresh: (refreshToken) =>
      transport.send({
        method: 'POST',
        path: '/v1/auth/refresh',
        body: { refreshToken } satisfies RefreshTokenRequest,
        decode: decodeTokenPair,
      }),
  };
}
