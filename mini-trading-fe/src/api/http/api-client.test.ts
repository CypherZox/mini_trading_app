import { createApiClient, type AccessTokenProvider } from '@/api/http/api-client';
import { createHttpTransport, type HttpRequest } from '@/api/http/http-transport';
import {
  createFakeFetch,
  jsonResponse,
  untilAborted,
  type FakeReply,
} from '@test/fakes/fake-fetch';
import { createManualTimer } from '@test/fakes/manual-timer';
import { captureAppError } from '@test/helpers/capture-error';
import { createDeferred } from '@test/helpers/deferred';

const getItems: HttpRequest<unknown> = { method: 'GET', path: '/items', decode: (body) => body };

const unauthorized = jsonResponse(401, {
  error: { code: 'unauthorized', message: 'Sign in again.' },
});

function setUp(
  replies: readonly FakeReply[],
  overrides: Partial<AccessTokenProvider> = {},
) {
  const { fetch, calls } = createFakeFetch(...replies);
  const timer = createManualTimer();
  const accessTokens = {
    getAccessToken: jest.fn(overrides.getAccessToken ?? (async () => 'first')),
    renewAccessToken: jest.fn(overrides.renewAccessToken ?? (async () => 'second')),
  };
  const client = createApiClient({
    transport: createHttpTransport({
      fetch,
      baseUrl: 'https://api.test',
      scheduleTimeout: timer.scheduleTimeout,
    }),
    accessTokens,
    scheduleTimeout: timer.scheduleTimeout,
  });
  const sentTokens = () => calls.map((call) => call.init.headers.Authorization);
  return { client, accessTokens, calls, sentTokens, timer };
}

describe('createApiClient', () => {
  it('sends the access token', async () => {
    const { client, sentTokens, accessTokens } = setUp([jsonResponse(200, { ok: true })]);

    await expect(client.request(getItems)).resolves.toEqual({ ok: true });

    expect(sentTokens()).toEqual(['Bearer first']);
    expect(accessTokens.renewAccessToken).not.toHaveBeenCalled();
  });

  it('renews the rejected token and repeats the whole request once', async () => {
    const { client, sentTokens, accessTokens, calls } = setUp([unauthorized, jsonResponse(200, 1)]);

    await expect(
      client.request({ ...getItems, method: 'PUT', query: { a: 1 }, body: { b: 2 } }),
    ).resolves.toBe(1);

    expect(accessTokens.renewAccessToken.mock.calls).toEqual([['first']]);
    expect(sentTokens()).toEqual(['Bearer first', 'Bearer second']);
    expect(calls[1]).toMatchObject({
      url: 'https://api.test/items?a=1',
      init: { method: 'PUT', body: '{"b":2}' },
    });
  });

  it('surfaces a second unauthorized response', async () => {
    const { client, accessTokens, calls } = setUp([unauthorized, unauthorized]);

    const error = await captureAppError(client.request(getItems));

    expect(error).toMatchObject({ status: 401, code: 'unauthorized' });
    expect(calls).toHaveLength(2);
    expect(accessTokens.renewAccessToken).toHaveBeenCalledTimes(1);
  });

  it.each([
    [401, 'refresh_token_reused'],
    [429, 'rate_limited'],
    [503, 'market_data_busy'],
  ])('neither renews nor repeats after %i %s', async (status, code) => {
    const { client, accessTokens, calls } = setUp([
      jsonResponse(status, { error: { code, message: code } }, { 'Retry-After': '2' }),
    ]);

    expect(await captureAppError(client.request(getItems))).toMatchObject({
      code,
      retryAfterMs: 2000,
    });
    expect(calls).toHaveLength(1);
    expect(accessTokens.renewAccessToken).not.toHaveBeenCalled();
  });

  it('surfaces a failed renewal without repeating the request', async () => {
    const failure = new Error('Renewal failed');
    const { client, calls } = setUp([unauthorized], {
      renewAccessToken: () => Promise.reject(failure),
    });

    await expect(client.request(getItems)).rejects.toBe(failure);
    expect(calls).toHaveLength(1);
  });

  it('keeps the tokens out of the error', async () => {
    const { client } = setUp([unauthorized, unauthorized]);
    const error = await captureAppError(client.request(getItems));
    expect(`${error.stack} ${JSON.stringify(error)}`).not.toMatch(/Bearer|first|second/);
  });

  it('surfaces a request that cannot be constructed as an AppError', async () => {
    const circular: Record<string, unknown> = { token: 'secret-token' };
    circular.self = circular;
    const { client, calls } = setUp([]);

    const error = await captureAppError(
      client.request({ ...getItems, method: 'POST', body: circular }),
    );

    expect(error).toMatchObject({ kind: 'request', code: 'invalid_request' });
    expect(error.cause).toBeUndefined();
    expect(`${error.stack} ${JSON.stringify(error)}`).not.toMatch(/secret-token|Bearer|first/);
    expect(calls).toHaveLength(0);
  });
});

describe('cancelling a protected request', () => {
  it('asks for no token when already cancelled', async () => {
    const { client, accessTokens } = setUp([]);
    const error = await captureAppError(
      client.request({ ...getItems, signal: AbortSignal.abort() }),
    );

    expect(error.kind).toBe('cancelled');
    expect(accessTokens.getAccessToken).not.toHaveBeenCalled();
  });

  it('stops waiting for a token without affecting another caller', async () => {
    const token = createDeferred<string>();
    const { client, calls } = setUp([jsonResponse(200, 'other')], {
      getAccessToken: () => token.promise,
    });
    const controller = new AbortController();
    const removeListener = jest.spyOn(controller.signal, 'removeEventListener');
    const cancelled = captureAppError(
      client.request({ ...getItems, signal: controller.signal }),
    );
    const other = client.request(getItems);

    controller.abort();
    expect((await cancelled).kind).toBe('cancelled');
    expect(removeListener).toHaveBeenCalledTimes(1);

    token.resolve('first');
    await expect(other).resolves.toBe('other');
    expect(calls).toHaveLength(1);
  });

  it('stops waiting for a renewal and does not repeat the request', async () => {
    const renewal = createDeferred<string>();
    const renewalStarted = createDeferred<void>();
    const { client, calls } = setUp([unauthorized], {
      renewAccessToken: () => {
        renewalStarted.resolve();
        return renewal.promise;
      },
    });
    const controller = new AbortController();
    const result = captureAppError(client.request({ ...getItems, signal: controller.signal }));
    await renewalStarted.promise;

    controller.abort();
    expect((await result).kind).toBe('cancelled');

    renewal.resolve('second');
    await renewal.promise;
    expect(calls).toHaveLength(1);
  });

  it('cancels the repeated request', async () => {
    const repeated = createDeferred<void>();
    const { client } = setUp([
      unauthorized,
      ({ signal }) => {
        repeated.resolve();
        return untilAborted(signal);
      },
    ]);
    const controller = new AbortController();
    const result = captureAppError(client.request({ ...getItems, signal: controller.signal }));
    await repeated.promise;

    controller.abort();

    expect((await result).kind).toBe('cancelled');
  });
});

describe('timing out a protected request', () => {
  it('stops waiting for a token after 10 seconds and leaves no timer or listener', async () => {
    const token = createDeferred<string>();
    const { client, accessTokens, calls, timer } = setUp([], {
      getAccessToken: () => token.promise,
    });
    const controller = new AbortController();
    const removeListener = jest.spyOn(controller.signal, 'removeEventListener');
    const result = captureAppError(client.request({ ...getItems, signal: controller.signal }));

    timer.advanceBy(9999);
    expect(accessTokens.getAccessToken).toHaveBeenCalledTimes(1);
    timer.advanceBy(1);

    expect(await result).toMatchObject({ kind: 'timeout', code: 'request_timeout' });
    expect(calls).toHaveLength(0);
    expect(timer.pendingCount()).toBe(0);
    expect(removeListener).toHaveBeenCalledTimes(1);
  });

  it('stops waiting for a token without affecting another caller', async () => {
    const token = createDeferred<string>();
    const { client, calls, timer } = setUp([jsonResponse(200, 'other')], {
      getAccessToken: () => token.promise,
    });
    const timedOut = captureAppError(client.request(getItems));

    timer.advanceBy(10_000);
    expect((await timedOut).kind).toBe('timeout');
    expect(calls).toHaveLength(0);

    const other = client.request(getItems);
    token.resolve('first');
    await expect(other).resolves.toBe('other');
    expect(calls).toHaveLength(1);
  });

  it('stops waiting for a renewal and does not repeat the request', async () => {
    const renewal = createDeferred<string>();
    const renewalStarted = createDeferred<void>();
    const { client, calls, timer } = setUp([unauthorized], {
      renewAccessToken: () => {
        renewalStarted.resolve();
        return renewal.promise;
      },
    });
    const result = captureAppError(client.request(getItems));
    await renewalStarted.promise;

    timer.advanceBy(10_000);
    expect((await result).kind).toBe('timeout');

    renewal.resolve('second');
    await renewal.promise;
    expect(calls).toHaveLength(1);
    expect(timer.pendingCount()).toBe(0);
  });
});
