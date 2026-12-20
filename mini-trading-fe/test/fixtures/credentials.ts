import type { Credentials } from '@/auth/session/credentials';
import { unixMilliseconds } from '@/domain/time';

export const MINUTE_MS = 60_000;
export const DAY_MS = 24 * 60 * MINUTE_MS;

/** A pair as the backend issues it: 15 minutes for access and 30 days for refresh. */
export function createCredentials(name: string, issuedAt = 0): Credentials {
  return {
    accessToken: `access-${name}`,
    accessTokenExpiresAt: unixMilliseconds(issuedAt + 15 * MINUTE_MS),
    refreshToken: `refresh-${name}`,
    refreshTokenExpiresAt: unixMilliseconds(issuedAt + 30 * DAY_MS),
  };
}
