import {
  createHttpTransport,
  decodeEmpty,
  type FetchFunction,
  type HttpRequest,
} from '@/api/http/http-transport';
import {
  createFakeFetch,
  jsonResponse,
  textResponse,
  untilAborted,
  type FakeReply,
} from '@test/fakes/fake-fetch';
import { createManualTimer } from '@test/fakes/manual-timer';
import { captureAppError } from '@test/helpers/capture-error';

const getItems: HttpRequest<unknown> = { method: 'GET', path: '/items', decode: (body) => body };

function setUp(...replies: readonly FakeReply[]) {
  const timer = createManualTimer();
  const fake = createFakeFetch(...replies);
  const transport = createHttpTransport({
    fetch: fake.fetch,
    baseUrl: 'https://api.test',
    scheduleTimeout: timer.scheduleTimeout,
  });
  return { transport, timer, calls: fake.calls };
}

const errorBody = (code: string, requestId?: string) => ({
  error: { code, message: `Message for ${code}`, requestId },
});

describe('request serialization', () => {
  it('encodes the query and leaves out undefined values', async () => {
    const { transport, calls } = setUp(jsonResponse(200, {}));

    await transport.send({
      ...getItems,
      query: { name: 'a b&c', from: 0, all: false, to: undefined },
    });

    expect(calls[0]?.url).toBe('https://api.test/items?name=a%20b%26c&from=0&all=false');
  });

  it('adds no question mark when every query value is undefined', async () => {
    const { transport, calls } = setUp(jsonResponse(200, {}));
    await transport.send({ ...getItems, query: { to: undefined } });
    expect(calls[0]?.url).toBe('https://api.test/items');
  });

  it('joins a base URL that ends with a slash', async () => {
    const { fetch, calls } = createFakeFetch(jsonResponse(200, {}));
    const { scheduleTimeout } = createManualTimer();
    const transport = createHttpTransport({ fetch, baseUrl: 'https://api.test/base/', scheduleTimeout });

    await transport.send(getItems);

    expect(calls[0]?.url).toBe('https://api.test/base/items');
  });

  it('sends a JSON body with its content type', async () => {
    const { transport, calls } = setUp(jsonResponse(200, {}));
    await transport.send({ ...getItems, method: 'POST', body: { a: 1 } });

    expect(calls[0]?.init).toMatchObject({
      method: 'POST',
      body: '{"a":1}',
      headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
    });
  });

  it('sends neither a body nor a content type without one', async () => {
    const { transport, calls } = setUp(jsonResponse(200, {}));
    await transport.send({ ...getItems, method: 'PUT', headers: { 'X-Test': '1' } });

    expect(calls[0]?.init.body).toBeUndefined();
    expect(calls[0]?.init.headers).toEqual({ Accept: 'application/json', 'X-Test': '1' });
  });

  it('does not call fetch as a method of its dependencies, which browsers refuse', async () => {
    const receivers: unknown[] = [];
    const fetch: FetchFunction = async function (this: unknown) {
      receivers.push(this);
      return jsonResponse(200, {});
    };
    const { scheduleTimeout } = createManualTimer();
    const dependencies = { fetch, baseUrl: 'https://api.test', scheduleTimeout };

    await createHttpTransport(dependencies).send(getItems);

    expect(receivers).toHaveLength(1);
    expect(receivers[0]).not.toBe(dependencies);
  });

  it.each([
    [
      'a body that cannot be serialized',
      () => {
        const circular: Record<string, unknown> = { token: 'secret-token' };
        circular.self = circular;
        return { ...getItems, body: circular };
      },
    ],
    [
      'a query that cannot be encoded',
      () => ({ ...getItems, query: { q: '\uD800secret-token' } }),
    ],
  ])('reports %s as a request error, not a network failure', async (_case, createRequest) => {
    const { transport, timer, calls } = setUp();

    const error = await captureAppError(transport.send(createRequest()));

    expect(error).toMatchObject({ kind: 'request', code: 'invalid_request' });
    expect(error.cause).toBeUndefined();
    expect(error.message).not.toContain('secret-token');
    expect(calls).toHaveLength(0);
    expect(timer.pendingCount()).toBe(0);
  });

  it('accepts the platform fetch', () => {
    const platformFetch: FetchFunction = fetch;
    expect(platformFetch).toBeDefined();
  });
});

describe('successful responses', () => {
  it('returns the decoded body', async () => {
    const { transport } = setUp(jsonResponse(200, { count: 2 }));
    const decode = (body: unknown) => JSON.stringify(body).length;
    await expect(transport.send({ ...getItems, decode })).resolves.toBe(11);
  });

  it('accepts an empty response when none is expected', async () => {
    const { transport } = setUp(textResponse(204, ''));
    await expect(transport.send({ ...getItems, decode: decodeEmpty })).resolves.toBeUndefined();
  });

  it.each([
    ['malformed JSON', textResponse(200, '{"token":"secret-token', { 'X-Request-ID': 'r1' })],
    ['content the decoder refuses', jsonResponse(200, 'secret-token', { 'X-Request-ID': 'r1' })],
    ['an empty body where content is expected', textResponse(200, '', { 'X-Request-ID': 'r1' })],
  ])('reports %s without quoting it', async (_case, response) => {
    const { transport } = setUp(response);
    const decode = (body: unknown) => {
      throw new Error(`Refused ${String(body)}`);
    };

    const error = await captureAppError(transport.send({ ...getItems, decode }));

    expect(error).toMatchObject({
      kind: 'decoding',
      code: 'invalid_response',
      status: 200,
      requestId: 'r1',
    });
    expect(error.cause).toBeUndefined();
    expect(error.message).not.toContain('secret-token');
  });

  it('refuses content when none is expected', async () => {
    const { transport } = setUp(jsonResponse(200, {}));
    const error = await captureAppError(transport.send({ ...getItems, decode: decodeEmpty }));
    expect(error.kind).toBe('decoding');
  });
});

describe('error responses', () => {
  it.each([
    [400, 'invalid_request'],
    [400, 'invalid_symbol'],
    [400, 'invalid_period'],
    [400, 'invalid_query'],
    [400, 'invalid_resolution'],
    [400, 'invalid_window'],
    [400, 'window_too_large'],
    [401, 'unauthorized'],
    [401, 'invalid_refresh_token'],
    [401, 'refresh_token_reused'],
    [409, 'watchlist_full'],
    [429, 'rate_limited'],
    [500, 'internal'],
    [503, 'market_data_busy'],
    [503, 'market_data_unavailable'],
    [418, 'a_code_added_later'],
  ])('preserves %i %s', async (status, code) => {
    const { transport, calls } = setUp(jsonResponse(status, errorBody(code, 'body-id')));

    const error = await captureAppError(transport.send(getItems));

    expect(error).toMatchObject({
      kind: 'http',
      status,
      code,
      message: `Message for ${code}`,
      requestId: 'body-id',
      retryAfterMs: null,
    });
    expect(calls).toHaveLength(1);
  });

  it('falls back to the request ID header', async () => {
    const { transport } = setUp(
      jsonResponse(500, errorBody('internal'), { 'X-Request-ID': 'header-id' }),
    );
    expect((await captureAppError(transport.send(getItems))).requestId).toBe('header-id');
  });

  it.each([
    [
      'an access token',
      { Authorization: 'Bearer synthetic-marker' },
      undefined,
    ],
    [
      'a refresh token',
      undefined,
      { refreshToken: 'synthetic-marker' },
    ],
  ] as const)('keeps a structured error without echoing %s', async (_case, headers, body) => {
    const marker = 'synthetic-marker';
    const { transport } = setUp(
      jsonResponse(
        429,
        { error: { code: 'rate_limited', message: `Slow down ${marker}`, requestId: 'r-429' } },
        { 'Retry-After': '3' },
      ),
    );

    const error = await captureAppError(
      transport.send({ ...getItems, method: 'POST', headers, body }),
    );

    expect(error).toMatchObject({
      kind: 'http',
      status: 429,
      code: 'rate_limited',
      requestId: 'r-429',
      retryAfterMs: 3000,
    });
    expect(error.cause).toBeUndefined();
    expect(`${error.message}\n${error.stack}\n${JSON.stringify(error)}`).not.toContain(marker);
  });

  it.each([
    ['3', 3000],
    ['0', 0],
    ['Wed, 21 Oct 2026 07:28:00 GMT', null],
    ['-1', null],
  ])('reads Retry-After %j as %j ms', async (value, expected) => {
    const { transport } = setUp(
      jsonResponse(429, errorBody('rate_limited'), { 'Retry-After': value }),
    );
    expect((await captureAppError(transport.send(getItems))).retryAfterMs).toBe(expected);
  });

  it.each([
    ['a proxy page', '<html>Bad gateway</html>'],
    ['an empty body', ''],
    ['another JSON shape', '{"error":"nope"}'],
    ['an error without a usable code', '{"error":{"code":5,"message":"nope"}}'],
    ['null', 'null'],
  ])('reports %s by its status', async (_case, body) => {
    const { transport } = setUp(textResponse(502, body));
    expect(await captureAppError(transport.send(getItems))).toMatchObject({
      kind: 'http',
      status: 502,
      code: 'unrecognized_response',
    });
  });
});

describe('interrupted requests', () => {
  it.each([
    ['the connection fails', async () => Promise.reject(new TypeError('Bad header: secret-token'))],
    [
      'the body fails',
      async () => ({
        ...textResponse(200, ''),
        text: () => Promise.reject(new Error('secret-token')),
      }),
    ],
  ])('reports a network failure when %s', async (_case, reply) => {
    const { transport, timer } = setUp(reply);

    const error = await captureAppError(transport.send(getItems));

    expect(error).toMatchObject({ kind: 'network', code: 'network_failure' });
    expect(error.cause).toBeUndefined();
    expect(error.message).not.toContain('secret-token');
    expect(timer.pendingCount()).toBe(0);
  });

  it('times out after 10 seconds and aborts the call', async () => {
    const { transport, timer, calls } = setUp(({ signal }) => untilAborted(signal));
    const result = captureAppError(transport.send(getItems));

    timer.advanceBy(9999);
    expect(calls[0]?.init.signal.aborted).toBe(false);
    timer.advanceBy(1);

    expect(await result).toMatchObject({ kind: 'timeout', code: 'request_timeout' });
    expect(calls[0]?.init.signal.aborted).toBe(true);
    expect(timer.pendingCount()).toBe(0);
  });

  it('times out while the body stalls, even if the platform ignores the abort', async () => {
    const { transport, timer } = setUp(async () => ({
      ...textResponse(200, ''),
      text: () => new Promise<string>(() => {}),
    }));
    const result = captureAppError(transport.send(getItems));
    await Promise.resolve();

    timer.advanceBy(10_000);

    expect((await result).kind).toBe('timeout');
  });

  it('reports cancellation separately and removes its timer and listener', async () => {
    const { transport, timer, calls } = setUp(({ signal }) => untilAborted(signal));
    const controller = new AbortController();
    const removeListener = jest.spyOn(controller.signal, 'removeEventListener');
    const result = captureAppError(transport.send({ ...getItems, signal: controller.signal }));

    controller.abort();

    expect(await result).toMatchObject({ kind: 'cancelled', code: 'request_cancelled' });
    expect(calls[0]?.init.signal.aborted).toBe(true);
    expect(timer.pendingCount()).toBe(0);
    expect(removeListener).toHaveBeenCalledTimes(1);
  });

  it('sends nothing when already cancelled', async () => {
    const { transport, timer, calls } = setUp();
    const error = await captureAppError(
      transport.send({ ...getItems, signal: AbortSignal.abort() }),
    );

    expect(error.kind).toBe('cancelled');
    expect(calls).toHaveLength(0);
    expect(timer.pendingCount()).toBe(0);
  });

  it('removes its timer and listener after success', async () => {
    const { transport, timer } = setUp(jsonResponse(200, {}));
    const { signal } = new AbortController();
    const addListener = jest.spyOn(signal, 'addEventListener');
    const removeListener = jest.spyOn(signal, 'removeEventListener');

    await transport.send({ ...getItems, signal });

    expect(timer.pendingCount()).toBe(0);
    expect(addListener).toHaveBeenCalledTimes(1);
    expect(removeListener.mock.calls[0]?.[1]).toBe(addListener.mock.calls[0]?.[1]);
  });
});
