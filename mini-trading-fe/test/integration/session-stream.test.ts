import { createAuthApi } from '@/api/auth/auth-api';
import { createApiClient } from '@/api/http/api-client';
import { createHttpTransport, type FetchFunction } from '@/api/http/http-transport';
import { createSessionManager } from '@/auth/session/session-manager';
import { createCredentialStorage } from '@/storage/credentials/credential-storage';
import { createMemoryStorage } from '@/storage/credentials/memory-storage';
import { createConnectionStore } from '@/stores/connection/connection-store';
import { createConnectionManager } from '@/streaming/connection/connection-manager';
import { jsonResponse } from '@test/fakes/fake-fetch';
import { createFakeSockets } from '@test/fakes/fake-sockets';
import { createManualTimer } from '@test/fakes/manual-timer';
import { createCredentials, MINUTE_MS } from '@test/fixtures/credentials';
import { settlePromises } from '@test/helpers/settle';

function setUp() {
  const timer = createManualTimer();
  const { scheduleTimeout, now } = timer;
  const fake = createFakeSockets();
  const authCalls: string[] = [];
  let issued = 0;
  const fetch: FetchFunction = async (url, { headers }) => {
    const path = url.replace('https://api.test', '');
    if (path === '/items') {
      const isCurrent = headers.Authorization === `Bearer access-${issued}`;
      return jsonResponse(isCurrent ? 200 : 401, {
        error: { code: 'unauthorized', message: 'Sign in again.' },
      });
    }
    authCalls.push(path);
    issued += 1;
    return jsonResponse(200, { tokenType: 'Bearer', ...createCredentials(`${issued}`, now()) });
  };
  const transport = createHttpTransport({ fetch, baseUrl: 'https://api.test', scheduleTimeout });
  const session = createSessionManager({
    authApi: createAuthApi({ transport }),
    storage: createCredentialStorage({ storage: createMemoryStorage() }),
    now,
  });
  const client = createApiClient({ transport, accessTokens: session, scheduleTimeout });
  const manager = createConnectionManager({
    auth: session,
    openSocket: fake.openSocket,
    store: createConnectionStore(),
    scheduleTimeout,
    now,
    random: () => 1,
  });
  const getItems = () => client.request({ method: 'GET', path: '/items', decode: () => 'items' });
  const revoke = () => {
    issued += 1;
  };
  return { ...fake, timer, authCalls, manager, getItems, revoke };
}

async function setUpReady() {
  const harness = setUp();
  harness.manager.start();
  await Promise.all([harness.getItems(), settlePromises()]);
  harness.latest().open();
  harness.latest().receive({ type: 'ready' });
  return harness;
}

describe('one session for REST and the socket', () => {
  it('signs in once for both', async () => {
    const { authCalls, latest } = await setUpReady();
    expect(authCalls).toEqual(['/v1/auth/guest']);
    expect(latest().sent).toEqual([{ type: 'auth', token: 'access-1' }]);
  });

  it('refreshes once when both need it at the same moment', async () => {
    const { authCalls, latest, timer, getItems, sockets } = await setUpReady();

    timer.advanceBy(15 * MINUTE_MS - 30_000);
    await Promise.all([getItems(), getItems(), settlePromises()]);

    expect(authCalls).toEqual(['/v1/auth/guest', '/v1/auth/refresh']);
    expect(latest().sent.slice(1)).toEqual([{ type: 'auth', token: 'access-2' }]);
    expect(sockets).toHaveLength(1);
  });

  it('gives the socket a token that REST had to renew', async () => {
    const { latest, getItems, revoke, sockets } = await setUpReady();
    revoke();

    await getItems();

    expect(latest().sent.slice(1)).toEqual([{ type: 'auth', token: 'access-3' }]);
    expect(sockets).toHaveLength(1);
  });
});
