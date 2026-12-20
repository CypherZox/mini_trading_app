import { createWatchlistApi, type WatchlistApi } from '@/api/watchlist/watchlist-api';
import { jsonResponse } from '@test/fakes/fake-fetch';
import { errorResponses, watchlistResponse } from '@test/fixtures/api-responses';
import { symbol } from '@test/fixtures/domain';
import { createTestApiClient } from '@test/helpers/api-client';
import { captureAppError } from '@test/helpers/capture-error';

const [newest] = watchlistResponse.items;

function setUp(status: number, body: unknown) {
  const { client, calls } = createTestApiClient(jsonResponse(status, body));
  return { api: createWatchlistApi({ client }), calls };
}

describe('watchlist operations', () => {
  it.each<[string, string, string, (api: WatchlistApi) => Promise<unknown>]>([
    ['getWatchlist', 'GET', '/v1/watchlist', (api) => api.getWatchlist()],
    ['add', 'PUT', '/v1/watchlist/BRK.B', (api) => api.add(symbol('brk.b'))],
    ['remove', 'DELETE', '/v1/watchlist/BRK.B', (api) => api.remove(symbol('brk.b'))],
  ])('%s sends %s %s and returns the whole list', async (_name, method, path, run) => {
    const { api, calls } = setUp(200, watchlistResponse);

    await expect(run(api)).resolves.toEqual(watchlistResponse);

    expect(calls).toHaveLength(1);
    expect(calls[0]).toMatchObject({ url: `https://api.test${path}`, init: { method } });
    expect(calls[0]?.init.body).toBeUndefined();
  });

  it('accepts an empty list', async () => {
    await expect(setUp(200, { items: [] }).api.getWatchlist()).resolves.toEqual({ items: [] });
  });

  it('exposes the backend error', async () => {
    const { api } = setUp(409, errorResponses.watchlistFull);
    expect(await captureAppError(api.add(symbol('AAPL')))).toMatchObject({
      status: 409,
      code: 'watchlist_full',
    });
  });

  it.each([
    ['no body', undefined],
    ['items that are not a list', { items: null }],
    ['an item that is not an object', { items: [newest, 'AAPL'] }],
    ['an invalid symbol', { items: [{ ...newest, symbol: '$' }] }],
    ['a missing symbol', { items: [{ ...newest, symbol: undefined }] }],
    ['a time with a fraction', { items: [{ ...newest, addedAt: 1.5 }] }],
    ['a missing time', { items: [{ ...newest, addedAt: undefined }] }],
  ])('refuses %s', async (_case, body) => {
    expect((await captureAppError(setUp(200, body).api.getWatchlist())).kind).toBe('decoding');
  });
});
