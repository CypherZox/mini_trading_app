import type { AuthApi } from '@/api/auth/auth-api';
import type { AccessTokenProvider } from '@/api/http/api-client';
import type { Credentials } from '@/auth/session/credentials';
import { unixMilliseconds, type UnixMilliseconds } from '@/domain/time';
import { AppError } from '@/shared/errors/app-error';
import type { Clock } from '@/shared/scheduling/clock';
import type { CredentialStorage } from '@/storage/credentials/credential-storage';
import type { AccessGrant, SocketAuthProvider } from '@/streaming/connection/connection-manager';

const DEFAULT_RENEWAL_MARGIN_MS = 30_000;
const ALREADY_EXPIRED = unixMilliseconds(0);

/** Public, so it never holds credentials or expiry times. */
export type SessionStatus =
  | { readonly state: 'idle' | 'loading' | 'success' }
  | { readonly state: 'error'; readonly error: AppError };

export interface SessionManager extends AccessTokenProvider, SocketAuthProvider {
  /** Starts the session, or tries again after an error. Never rejects: see the status. */
  ensureSession(): Promise<void>;
  /** Returns the same object until the status changes. */
  getStatus(): SessionStatus;
  /** Returns a function that unsubscribes. */
  subscribe(listener: () => void): () => void;
}

export interface SessionManagerDependencies {
  readonly authApi: AuthApi;
  readonly storage: CredentialStorage;
  readonly now: Clock;
  readonly renewalMarginMs?: number;
}

function toAppError(error: unknown): AppError {
  return error instanceof AppError
    ? error
    : new AppError({
        kind: 'authentication',
        code: 'session_failed',
        message: 'The session could not be established',
      });
}

function isRefusedRefreshToken(error: unknown): boolean {
  return (
    error instanceof AppError &&
    (error.code === 'invalid_refresh_token' || error.code === 'refresh_token_reused')
  );
}

export function createSessionManager({
  authApi,
  storage,
  now,
  renewalMarginMs = DEFAULT_RENEWAL_MARGIN_MS,
}: SessionManagerDependencies): SessionManager {
  let credentials: Credentials | null = null;
  let hasReadStorage = false;
  let operation: Promise<Credentials> | null = null;
  let rateLimit: { readonly error: AppError; readonly endsAt: number } | null = null;
  let status: SessionStatus = { state: 'idle' };
  const listeners = new Set<() => void>();
  const renewalListeners = new Set<(grant: AccessGrant) => void>();

  function setStatus(next: SessionStatus): void {
    if (next.state === status.state && next.state !== 'error') return;
    status = next;
    for (const listener of [...listeners]) listener();
  }

  const isUsable = (expiresAt: UnixMilliseconds) => expiresAt - renewalMarginMs > now();

  const toGrant = ({ accessToken, accessTokenExpiresAt }: Credentials): AccessGrant => ({
    accessToken,
    renewAt: unixMilliseconds(accessTokenExpiresAt - renewalMarginMs),
  });

  async function adopt(next: Credentials): Promise<Credentials> {
    // Set first: if saving fails, the next attempt continues from memory.
    credentials = next;
    for (const listener of [...renewalListeners]) listener(toGrant(next));
    await storage.write(next);
    return next;
  }

  const signIn = async () => adopt(await authApi.signInGuest());

  async function refresh(current: Credentials): Promise<Credentials> {
    // A refresh token works once, and a second use revokes the session. It is forgotten before it
    // is sent, so that neither a failure nor a restart can send it again.
    credentials = null;
    await storage.clear();

    let next: Credentials;
    try {
      next = await authApi.refresh(current.refreshToken);
    } catch (error) {
      if (isRefusedRefreshToken(error)) return signIn();
      // The limiter answers before the token is looked at, so this one is still unused.
      if (error instanceof AppError && error.status === 429) credentials = current;
      throw error;
    }
    return adopt(next);
  }

  async function establish(): Promise<Credentials> {
    if (!hasReadStorage) {
      // Set first: if reading fails, the next attempt signs in instead of failing again.
      hasReadStorage = true;
      credentials = await storage.read();
    }
    if (credentials === null) return signIn();
    if (isUsable(credentials.accessTokenExpiresAt)) return credentials;
    return isUsable(credentials.refreshTokenExpiresAt) ? refresh(credentials) : signIn();
  }

  async function runOperation(): Promise<Credentials> {
    try {
      const established = await establish();
      rateLimit = null;
      setStatus({ state: 'success' });
      return established;
    } catch (cause) {
      const error = toAppError(cause);
      rateLimit =
        error.retryAfterMs === null ? null : { error, endsAt: now() + error.retryAfterMs };
      setStatus({ state: 'error', error });
      throw error;
    } finally {
      operation = null;
    }
  }

  async function getCredentials(): Promise<Credentials> {
    if (operation !== null) return operation;
    if (
      status.state === 'success' &&
      credentials !== null &&
      isUsable(credentials.accessTokenExpiresAt)
    ) {
      return credentials;
    }
    if (rateLimit !== null && now() < rateLimit.endsAt) throw rateLimit.error;
    // Every caller that arrives before it settles shares this one operation.
    const started = runOperation();
    operation = started;
    // Announced after the operation is shared, because a listener may ask for a token at once.
    // A renewal in the background isn't loading: the session still exists.
    if (status.state !== 'success') setStatus({ state: 'loading' });
    return started;
  }

  async function replaceCredentials(rejectedToken: string): Promise<Credentials> {
    // Anything else means that the rejected token has already been replaced.
    if (credentials?.accessToken === rejectedToken) {
      credentials = { ...credentials, accessTokenExpiresAt: ALREADY_EXPIRED };
    }
    return getCredentials();
  }

  return {
    async getAccessToken() {
      return (await getCredentials()).accessToken;
    },

    async renewAccessToken(rejectedToken) {
      return (await replaceCredentials(rejectedToken)).accessToken;
    },

    async getAccessGrant() {
      return toGrant(await getCredentials());
    },

    async renewAccessGrant(rejectedToken) {
      return toGrant(await replaceCredentials(rejectedToken));
    },

    onAccessTokenRenewed(listener) {
      renewalListeners.add(listener);
      return () => {
        renewalListeners.delete(listener);
      };
    },

    async ensureSession() {
      try {
        await getCredentials();
      } catch {
        // The status already holds the error.
      }
    },

    getStatus: () => status,

    subscribe(listener) {
      listeners.add(listener);
      return () => {
        listeners.delete(listener);
      };
    },
  };
}
