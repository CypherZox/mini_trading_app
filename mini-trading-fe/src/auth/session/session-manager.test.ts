import type { Credentials } from '@/auth/session/credentials';
import { createSessionManager } from '@/auth/session/session-manager';
import { unixMilliseconds } from '@/domain/time';
import { AppError } from '@/shared/errors/app-error';
import { createCredentialStorage } from '@/storage/credentials/credential-storage';
import { createMemoryStorage } from '@/storage/credentials/memory-storage';
import { createCredentials, DAY_MS, MINUTE_MS } from '@test/fixtures/credentials';
import { captureAppError } from '@test/helpers/capture-error';
import { createDeferred } from '@test/helpers/deferred';

const networkError = new AppError({ kind: 'network', code: 'network_failure', message: 'Offline' });
const httpError = (status: number, code: string, retryAfterMs: number | null = null) =>
  new AppError({ kind: 'http', status, code, message: code, retryAfterMs });
const storageError = new AppError({ kind: 'storage', code: 'broken', message: 'Broken' });

async function setUp(saved: Credentials | null = null) {
  let time = 0;
  const credentialStorage = createCredentialStorage({ storage: createMemoryStorage() });
  if (saved) await credentialStorage.write(saved);
  const storage = {
    read: jest.fn(credentialStorage.read),
    write: jest.fn(credentialStorage.write),
    clear: jest.fn(credentialStorage.clear),
  };
  let issued = 0;
  const issue = async () => createCredentials(`new-${++issued}`, time);
  const authApi = {
    signInGuest: jest.fn(issue),
    refresh: jest.fn((_refreshToken: string) => issue()),
  };
  const createManager = () =>
    createSessionManager({ authApi, storage, now: () => unixMilliseconds(time) });
  return {
    session: createManager(),
    restartApp: createManager,
    authApi,
    storage,
    readSaved: credentialStorage.read,
    setTime: (value: number) => {
      time = value;
    },
  };
}

const twenty = <T>(call: () => Promise<T>) => Promise.all(Array.from({ length: 20 }, call));

describe('starting a session', () => {
  it('signs in and saves the credentials when nothing is saved', async () => {
    const { session, authApi, readSaved } = await setUp();

    await expect(session.getAccessToken()).resolves.toBe('access-new-1');

    expect(authApi.signInGuest).toHaveBeenCalledTimes(1);
    expect(authApi.refresh).not.toHaveBeenCalled();
    expect((await readSaved())?.accessToken).toBe('access-new-1');
  });

  it('restores a usable session without a network call', async () => {
    const { session, authApi, storage } = await setUp(createCredentials('saved'));

    await expect(session.getAccessToken()).resolves.toBe('access-saved');
    await expect(session.getAccessToken()).resolves.toBe('access-saved');

    expect(authApi.signInGuest).not.toHaveBeenCalled();
    expect(authApi.refresh).not.toHaveBeenCalled();
    expect(storage.read).toHaveBeenCalledTimes(1);
  });

  it('signs in when the refresh token has expired', async () => {
    const { session, authApi, setTime } = await setUp(createCredentials('saved'));
    setTime(31 * DAY_MS);

    await session.getAccessToken();

    expect(authApi.refresh).not.toHaveBeenCalled();
    expect(authApi.signInGuest).toHaveBeenCalledTimes(1);
  });

  it('makes one sign-in for twenty simultaneous callers', async () => {
    const { session, authApi } = await setUp();

    const tokens = await twenty(() => session.getAccessToken());

    expect(new Set(tokens)).toEqual(new Set(['access-new-1']));
    expect(authApi.signInGuest).toHaveBeenCalledTimes(1);
  });
});

describe('renewing a session', () => {
  it('refreshes 30 seconds before expiry, and not earlier', async () => {
    const { session, authApi, setTime } = await setUp(createCredentials('saved'));

    setTime(15 * MINUTE_MS - 30_001);
    await expect(session.getAccessToken()).resolves.toBe('access-saved');

    setTime(15 * MINUTE_MS - 30_000);
    await expect(session.getAccessToken()).resolves.toBe('access-new-1');
    expect(authApi.refresh.mock.calls).toEqual([['refresh-saved']]);
  });

  it('refreshes once when twenty callers report the same rejected token', async () => {
    const { session, authApi } = await setUp(createCredentials('saved'));
    await session.getAccessToken();

    const tokens = await twenty(() => session.renewAccessToken('access-saved'));

    expect(new Set(tokens)).toEqual(new Set(['access-new-1']));
    expect(authApi.refresh).toHaveBeenCalledTimes(1);
  });

  it('does not refresh for a late report of a replaced token', async () => {
    const { session, authApi } = await setUp(createCredentials('saved'));
    await session.getAccessToken();
    await session.renewAccessToken('access-saved');

    await expect(session.renewAccessToken('access-saved')).resolves.toBe('access-new-1');

    expect(authApi.refresh).toHaveBeenCalledTimes(1);
  });

  it('uses each refresh token once and saves its replacement', async () => {
    const { session, authApi, readSaved } = await setUp(createCredentials('saved'));
    await session.getAccessToken();
    await session.renewAccessToken('access-saved');
    await session.renewAccessToken('access-new-1');

    expect(authApi.refresh.mock.calls).toEqual([['refresh-saved'], ['refresh-new-1']]);
    expect((await readSaved())?.refreshToken).toBe('refresh-new-2');
  });

  it('removes the saved refresh token before sending it', async () => {
    const { session, authApi, readSaved } = await setUp(createCredentials('saved'));
    let savedDuringRefresh: Credentials | null | undefined;
    authApi.refresh.mockImplementationOnce(async () => {
      savedDuringRefresh = await readSaved();
      return createCredentials('new');
    });
    await session.getAccessToken();

    await session.renewAccessToken('access-saved');

    expect(savedDuringRefresh).toBeNull();
  });

  it('signs in after a restart that interrupted a refresh', async () => {
    const { session, restartApp, authApi } = await setUp(createCredentials('saved'));
    const neverAnswered = createDeferred<Credentials>();
    const refreshSent = createDeferred<void>();
    authApi.refresh.mockImplementationOnce(() => {
      refreshSent.resolve();
      return neverAnswered.promise;
    });
    await session.getAccessToken();
    void session.renewAccessToken('access-saved');
    await refreshSent.promise;

    await expect(restartApp().getAccessToken()).resolves.toBe('access-new-1');

    expect(authApi.refresh).toHaveBeenCalledTimes(1);
    expect(authApi.signInGuest).toHaveBeenCalledTimes(1);
  });
});

describe('recovering from a failed refresh', () => {
  async function setUpWithRejectedToken() {
    const context = await setUp(createCredentials('saved'));
    await context.session.getAccessToken();
    return { ...context, renew: () => context.session.renewAccessToken('access-saved') };
  }

  it.each(['invalid_refresh_token', 'refresh_token_reused'])(
    'signs in once after %s',
    async (code) => {
      const { authApi, renew, readSaved } = await setUpWithRejectedToken();
      authApi.refresh.mockRejectedValueOnce(httpError(401, code));

      await expect(renew()).resolves.toBe('access-new-1');

      expect(authApi.signInGuest).toHaveBeenCalledTimes(1);
      expect((await readSaved())?.refreshToken).toBe('refresh-new-1');
    },
  );

  it('does not loop when the sign-in after a refusal fails too', async () => {
    const { authApi, renew } = await setUpWithRejectedToken();
    authApi.refresh.mockRejectedValueOnce(httpError(401, 'refresh_token_reused'));
    authApi.signInGuest.mockRejectedValueOnce(networkError);

    expect(await captureAppError(renew())).toBe(networkError);

    expect(authApi.refresh).toHaveBeenCalledTimes(1);
    expect(authApi.signInGuest).toHaveBeenCalledTimes(1);
  });

  it.each([
    ['a lost connection', networkError],
    ['a server failure', httpError(500, 'internal')],
    ['a timeout', new AppError({ kind: 'timeout', code: 'request_timeout', message: 'Slow' })],
    ['an unreadable answer', new AppError({ kind: 'decoding', code: 'bad', message: 'Bad' })],
  ])('never sends the token again after %s', async (_case, failure) => {
    const { session, authApi, renew } = await setUpWithRejectedToken();
    authApi.refresh.mockRejectedValueOnce(failure);

    expect(await captureAppError(renew())).toBe(failure);
    expect(authApi.signInGuest).not.toHaveBeenCalled();
    expect(session.getStatus()).toEqual({ state: 'error', error: failure });

    await expect(session.getAccessToken()).resolves.toBe('access-new-1');
    expect(authApi.refresh).toHaveBeenCalledTimes(1);
    expect(authApi.signInGuest).toHaveBeenCalledTimes(1);
  });

  it('keeps a rate-limited token, which was not used, and waits before sending it', async () => {
    const { session, authApi, renew, setTime } = await setUpWithRejectedToken();
    const failure = httpError(429, 'rate_limited', 5000);
    authApi.refresh.mockRejectedValueOnce(failure);
    expect(await captureAppError(renew())).toBe(failure);

    setTime(4999);
    expect(await captureAppError(session.getAccessToken())).toBe(failure);
    expect(authApi.refresh).toHaveBeenCalledTimes(1);

    setTime(5000);
    await expect(session.getAccessToken()).resolves.toBe('access-new-1');
    expect(authApi.refresh.mock.calls).toEqual([['refresh-saved'], ['refresh-saved']]);
    expect(authApi.signInGuest).not.toHaveBeenCalled();
  });
});

describe('recovering from a failed sign-in', () => {
  it('gives every waiting caller the same error, after one attempt', async () => {
    const { session, authApi } = await setUp();
    authApi.signInGuest.mockRejectedValueOnce(networkError);

    const errors = await twenty(() => captureAppError(session.getAccessToken()));

    expect(new Set(errors)).toEqual(new Set([networkError]));
    expect(authApi.signInGuest).toHaveBeenCalledTimes(1);
  });

  it('waits out a rate limit', async () => {
    const { session, authApi, setTime } = await setUp();
    authApi.signInGuest.mockRejectedValueOnce(httpError(429, 'rate_limited', 5000));
    await session.ensureSession();

    setTime(4999);
    await session.ensureSession();
    expect(authApi.signInGuest).toHaveBeenCalledTimes(1);
    expect(session.getStatus().state).toBe('error');

    setTime(5000);
    await session.ensureSession();
    expect(session.getStatus()).toEqual({ state: 'success' });
  });

  it('turns an unexpected exception into an application error', async () => {
    const { session, authApi } = await setUp();
    authApi.signInGuest.mockRejectedValueOnce(new Error('access-leaked'));

    const error = await captureAppError(session.getAccessToken());

    expect(error).toMatchObject({ kind: 'authentication', code: 'session_failed' });
    expect(error.message).not.toContain('access-leaked');
  });
});

describe('recovering from a storage failure', () => {
  it('signs in on the next attempt after a failed read', async () => {
    const { session, storage, authApi } = await setUp(createCredentials('saved'));
    storage.read.mockRejectedValue(storageError);

    expect(await captureAppError(session.getAccessToken())).toBe(storageError);
    expect(authApi.signInGuest).not.toHaveBeenCalled();

    await expect(session.getAccessToken()).resolves.toBe('access-new-1');
  });

  it('continues from memory after a failed write', async () => {
    const { session, storage, authApi } = await setUp();
    storage.write.mockRejectedValue(storageError);

    expect(await captureAppError(session.getAccessToken())).toBe(storageError);
    expect(session.getStatus()).toEqual({ state: 'error', error: storageError });

    await expect(session.getAccessToken()).resolves.toBe('access-new-1');
    expect(session.getStatus()).toEqual({ state: 'success' });
    expect(authApi.signInGuest).toHaveBeenCalledTimes(1);
  });

  it('does not send a refresh token that it could not remove', async () => {
    const { session, storage, authApi } = await setUp(createCredentials('saved'));
    await session.getAccessToken();
    storage.clear.mockRejectedValue(storageError);

    expect(await captureAppError(session.renewAccessToken('access-saved'))).toBe(storageError);
    expect(authApi.refresh).not.toHaveBeenCalled();

    await expect(session.getAccessToken()).resolves.toBe('access-new-1');
    expect(authApi.refresh).not.toHaveBeenCalled();
  });
});

describe('public status', () => {
  it('goes from idle to loading to success', async () => {
    const { session } = await setUp();
    const states = [session.getStatus().state];
    session.subscribe(() => states.push(session.getStatus().state));

    await session.ensureSession();

    expect(states).toEqual(['idle', 'loading', 'success']);
  });

  it('reports a failure without rejecting, and recovers on retry', async () => {
    const { session, authApi } = await setUp();
    authApi.signInGuest.mockRejectedValueOnce(networkError);
    const states: string[] = [];
    session.subscribe(() => states.push(session.getStatus().state));

    await session.ensureSession();
    await session.ensureSession();

    expect(states).toEqual(['loading', 'error', 'loading', 'success']);
  });

  it('stays the same object while renewing in the background', async () => {
    const { session } = await setUp(createCredentials('saved'));
    await session.ensureSession();
    const status = session.getStatus();
    const listener = jest.fn();
    session.subscribe(listener);

    await session.renewAccessToken('access-saved');

    expect(listener).not.toHaveBeenCalled();
    expect(session.getStatus()).toBe(status);
  });

  it('shares the operation with a listener that asks for a token at once', async () => {
    const { session, authApi } = await setUp();
    const tokens: Promise<string>[] = [];
    session.subscribe(() => tokens.push(session.getAccessToken()));

    await session.ensureSession();

    expect(await Promise.all(tokens)).toEqual(['access-new-1', 'access-new-1']);
    expect(authApi.signInGuest).toHaveBeenCalledTimes(1);
  });

  it('stops notifying after unsubscribing', async () => {
    const { session } = await setUp();
    const listener = jest.fn();
    session.subscribe(listener)();

    await session.ensureSession();

    expect(listener).not.toHaveBeenCalled();
  });

  it('contains no credentials or expiry times', async () => {
    const { session } = await setUp();
    await session.ensureSession();
    expect(JSON.stringify([session, session.getStatus()])).toBe('[{},{"state":"success"}]');
  });
});

describe('access grants', () => {
  const renewAt = (issuedAt: number) => issuedAt + 15 * MINUTE_MS - 30_000;

  it('say when to renew, and renew at that moment', async () => {
    const { session, authApi, setTime } = await setUp(createCredentials('saved'));
    await expect(session.getAccessGrant()).resolves.toEqual({
      accessToken: 'access-saved',
      renewAt: renewAt(0),
    });

    setTime(renewAt(0));

    await expect(session.getAccessGrant()).resolves.toEqual({
      accessToken: 'access-new-1',
      renewAt: renewAt(renewAt(0)),
    });
    expect(authApi.refresh).toHaveBeenCalledTimes(1);
  });

  it('replace a rejected token once', async () => {
    const { session, authApi } = await setUp(createCredentials('saved'));
    await session.getAccessGrant();

    const grants = await twenty(() => session.renewAccessGrant('access-saved'));

    expect(new Set(grants.map((grant) => grant.accessToken))).toEqual(new Set(['access-new-1']));
    expect(authApi.refresh).toHaveBeenCalledTimes(1);
  });

  it('are announced when anyone renews, until unsubscribed', async () => {
    const { session } = await setUp(createCredentials('saved'));
    const listener = jest.fn();
    const stop = session.onAccessTokenRenewed(listener);
    await session.getAccessToken();
    expect(listener).not.toHaveBeenCalled();

    await session.renewAccessToken('access-saved');
    expect(listener.mock.calls).toEqual([[{ accessToken: 'access-new-1', renewAt: renewAt(0) }]]);

    stop();
    await session.renewAccessToken('access-new-1');
    expect(listener).toHaveBeenCalledTimes(1);
  });
});
