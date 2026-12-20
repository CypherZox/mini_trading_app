import { createApiClient } from '@/api/http/api-client';
import { createHttpTransport } from '@/api/http/http-transport';
import { createFakeFetch, type FakeReply } from '@test/fakes/fake-fetch';
import { createManualTimer } from '@test/fakes/manual-timer';

/** The real HTTP client, signed in, answering with the given replies in order. */
export function createTestApiClient(...replies: readonly FakeReply[]) {
  const timer = createManualTimer();
  const { scheduleTimeout } = timer;
  const { fetch, calls } = createFakeFetch(...replies);
  const client = createApiClient({
    transport: createHttpTransport({ fetch, baseUrl: 'https://api.test', scheduleTimeout }),
    accessTokens: {
      getAccessToken: async () => 'token',
      renewAccessToken: async () => 'renewed',
    },
    scheduleTimeout,
  });
  return { client, calls, timer };
}
