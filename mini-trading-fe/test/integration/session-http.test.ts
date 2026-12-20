import { createAuthApi } from '@/api/auth/auth-api';
import { createApiClient, type ApiRequest } from '@/api/http/api-client';
import { createHttpTransport, type FetchFunction } from '@/api/http/http-transport';
import { createSessionManager } from '@/auth/session/session-manager';
import { unixMilliseconds } from '@/domain/time';
import { createCredentialStorage } from '@/storage/credentials/credential-storage';
import { createMemoryStorage } from '@/storage/credentials/memory-storage';
import { jsonResponse } from '@test/fakes/fake-fetch';
import { createManualTimer } from '@test/fakes/manual-timer';
import { createCredentials } from '@test/fixtures/credentials';

const getItems: ApiRequest<unknown> = { method: 'GET', path: '/items', decode: (body) => body };

/** Follows the backend's rules: one valid access token, and single-use refresh tokens. */
function createFakeBackend() {
  let issued = 0;
  let current = createCredentials('none');
  const calls: string[] = [];
  const issue = () => {
    issued += 1;
    current = createCredentials(`${issued}`);
    return jsonResponse(200, { tokenType: 'Bearer', ...current });
  };
  const refuse = (code: string) => jsonResponse(401, { error: { code, message: code } });

  const fetch: FetchFunction = async (url, { headers, body }) => {
    const path = url.replace('https://api.test', '');
    calls.push(path);
    if (path === '/v1/auth/guest') return issue();
    if (path === '/v1/auth/refresh') {
      const isCurrent = body === JSON.stringify({ refreshToken: current.refreshToken });
      return isCurrent ? issue() : refuse('refresh_token_reused');
    }
    return headers.Authorization === `Bearer ${current.accessToken}`
      ? jsonResponse(200, 'items')
      : refuse('unauthorized');
  };

  return {
    fetch,
    countCalls: (path: string) => calls.filter((call) => call === path).length,
    revokeAccessToken: () => {
      current = { ...current, accessToken: 'revoked' };
    },
  };
}

function setUp() {
  const backend = createFakeBackend();
  const { scheduleTimeout } = createManualTimer();
  const transport = createHttpTransport({
    fetch: backend.fetch,
    baseUrl: 'https://api.test',
    scheduleTimeout,
  });
  const session = createSessionManager({
    authApi: createAuthApi({ transport }),
    storage: createCredentialStorage({ storage: createMemoryStorage() }),
    now: () => unixMilliseconds(0),
  });
  const client = createApiClient({ transport, accessTokens: session, scheduleTimeout });
  return { backend, client };
}

const twentyRequests = (client: ReturnType<typeof createApiClient>) =>
  Promise.all(Array.from({ length: 20 }, () => client.request(getItems)));

describe('session with the HTTP client', () => {
  it('signs in once for twenty first requests', async () => {
    const { backend, client } = setUp();

    await expect(twentyRequests(client)).resolves.toEqual(Array(20).fill('items'));

    expect(backend.countCalls('/v1/auth/guest')).toBe(1);
    expect(backend.countCalls('/items')).toBe(20);
  });

  it('refreshes once when twenty requests are unauthorized, and repeats each once', async () => {
    const { backend, client } = setUp();
    await client.request(getItems);
    backend.revokeAccessToken();

    await expect(twentyRequests(client)).resolves.toEqual(Array(20).fill('items'));

    expect(backend.countCalls('/v1/auth/refresh')).toBe(1);
    expect(backend.countCalls('/v1/auth/guest')).toBe(1);
    expect(backend.countCalls('/items')).toBe(1 + 20 * 2);
  });
});
