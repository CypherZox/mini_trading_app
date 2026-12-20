import { createApiClient } from '@/api/http/api-client';
import { createHttpTransport } from '@/api/http/http-transport';
import {
  createFakeFetch,
  jsonResponse,
  untilAborted,
  type FakeReply,
} from '@test/fakes/fake-fetch';
import { createManualTimer } from '@test/fakes/manual-timer';
import { errorResponses } from '@test/fixtures/api-responses';
import { createDeferred } from '@test/helpers/deferred';
import { createTestQueryClient } from '@test/helpers/query';

const queryKey = ['items'];

function setUp(...replies: readonly FakeReply[]) {
  const timer = createManualTimer();
  const { fetch, calls } = createFakeFetch(...replies);
  const client = createApiClient({
    transport: createHttpTransport({
      fetch,
      baseUrl: 'https://api.test',
      scheduleTimeout: timer.scheduleTimeout,
    }),
    accessTokens: {
      getAccessToken: async () => 'token',
      renewAccessToken: async () => 'renewed',
    },
  });
  const queryFn = ({ signal }: { signal: AbortSignal }) =>
    client.request({ method: 'GET', path: '/items', signal, decode: (body) => body });
  return { queryClient: createTestQueryClient(), queryFn, calls, timer };
}

describe('queries with the HTTP client', () => {
  it('cancels the network call and leaves no timer when a query is cancelled', async () => {
    const started = createDeferred<void>();
    const { queryClient, queryFn, calls, timer } = setUp(({ signal }) => {
      started.resolve();
      return untilAborted(signal);
    });
    const result = queryClient.fetchQuery({ queryKey, queryFn }).catch(() => 'cancelled');
    await started.promise;

    await queryClient.cancelQueries({ queryKey });

    await expect(result).resolves.toBe('cancelled');
    expect(calls[0]?.init.signal.aborted).toBe(true);
    expect(timer.pendingCount()).toBe(0);
    expect(calls).toHaveLength(1);
  });

  it('retries a busy backend and then succeeds', async () => {
    const busy = jsonResponse(503, errorResponses.marketDataBusy, { 'Retry-After': '1' });
    const { queryClient, queryFn, calls } = setUp(busy, busy, jsonResponse(200, 'items'));

    await expect(queryClient.fetchQuery({ queryKey, queryFn })).resolves.toBe('items');

    expect(calls).toHaveLength(3);
  });

  it('renews authorization inside one attempt, without using a retry', async () => {
    const { queryClient, queryFn, calls } = setUp(
      jsonResponse(401, errorResponses.unauthorizedWithoutRequestId),
      jsonResponse(401, errorResponses.unauthorizedWithoutRequestId),
    );

    await expect(queryClient.fetchQuery({ queryKey, queryFn })).rejects.toMatchObject({
      code: 'unauthorized',
    });

    expect(calls).toHaveLength(2);
  });
});
