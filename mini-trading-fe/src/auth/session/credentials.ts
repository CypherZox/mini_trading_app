import { unixMilliseconds, type UnixMilliseconds } from '@/domain/time';
import { isRecord } from '@/shared/validation/is-record';

/** Private to the network layer. It must never reach a hook, a store or the Query cache. */
export interface Credentials {
  readonly accessToken: string;
  readonly accessTokenExpiresAt: UnixMilliseconds;
  readonly refreshToken: string;
  readonly refreshTokenExpiresAt: UnixMilliseconds;
}

/** Returns null unless every field is present and usable. */
export function parseCredentials(value: unknown): Credentials | null {
  if (!isRecord(value)) return null;
  const { accessToken, accessTokenExpiresAt, refreshToken, refreshTokenExpiresAt } = value;
  if (
    typeof accessToken !== 'string' ||
    typeof refreshToken !== 'string' ||
    typeof accessTokenExpiresAt !== 'number' ||
    typeof refreshTokenExpiresAt !== 'number' ||
    accessToken === '' ||
    refreshToken === ''
  ) {
    return null;
  }
  return {
    accessToken,
    accessTokenExpiresAt: unixMilliseconds(accessTokenExpiresAt),
    refreshToken,
    refreshTokenExpiresAt: unixMilliseconds(refreshTokenExpiresAt),
  };
}
