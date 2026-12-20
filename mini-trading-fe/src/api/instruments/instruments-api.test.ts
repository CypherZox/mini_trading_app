import { createInstrumentsApi } from '@/api/instruments/instruments-api';
import { jsonResponse } from '@test/fakes/fake-fetch';
import { degradedInstrumentsResponse, instrumentsResponse } from '@test/fixtures/api-responses';
import { createTestApiClient } from '@test/helpers/api-client';
import { captureAppError } from '@test/helpers/capture-error';

const [watched, active] = instrumentsResponse.items;

function setUp(body: unknown) {
  const { client, calls } = createTestApiClient(jsonResponse(200, body));
  return { api: createInstrumentsApi({ client }), calls };
}

describe('getInstruments', () => {
  it('reads the list with its nullable ranking data and time', async () => {
    const { api, calls } = setUp(instrumentsResponse);

    await expect(api.getInstruments()).resolves.toEqual(instrumentsResponse);

    expect(calls).toHaveLength(1);
    expect(calls[0]).toMatchObject({
      url: 'https://api.test/v1/instruments',
      init: { method: 'GET' },
    });
  });

  it('keeps all 24 items in the order received', async () => {
    // Ranks run backwards, so sorting by rank would change the order.
    const items = Array.from({ length: 24 }, (_, index) => ({
      symbol: `S${index}`,
      section: index % 2 === 0 ? 'most_active' : 'watchlist',
      mostActive: { rank: 24 - index, volume: index, tradeCount: index },
    }));
    const { api } = setUp({ ...instrumentsResponse, items });

    expect((await api.getInstruments()).items).toEqual(items);
  });

  it('accepts an empty list', async () => {
    const { api } = setUp({ items: [], mostActiveAsOf: null, warnings: [] });
    await expect(api.getInstruments()).resolves.toEqual({
      items: [],
      mostActiveAsOf: null,
      warnings: [],
    });
  });

  it('keeps zero ranking counts and a null ranking time', async () => {
    const body = {
      items: [
        {
          symbol: 'NVDA',
          section: 'most_active',
          mostActive: { rank: 1, volume: 0, tradeCount: 0 },
        },
      ],
      mostActiveAsOf: null,
      warnings: [],
    };
    const { api } = setUp(body);
    await expect(api.getInstruments()).resolves.toEqual(body);
  });

  it('keeps the warning of a degraded list', async () => {
    const { api } = setUp(degradedInstrumentsResponse);
    await expect(api.getInstruments()).resolves.toEqual(degradedInstrumentsResponse);
  });

  it('leaves out warnings and fields it does not know', async () => {
    const { api } = setUp({
      ...degradedInstrumentsResponse,
      warnings: ['from_the_future', 'most_active_unavailable'],
      extra: true,
    });
    await expect(api.getInstruments()).resolves.toEqual(degradedInstrumentsResponse);
  });

  it.each([
    ['no body', undefined],
    ['items that are not a list', { ...instrumentsResponse, items: {} }],
    ['an item that is not an object', { ...instrumentsResponse, items: [watched, null] }],
    ['an invalid symbol', { ...instrumentsResponse, items: [{ ...watched, symbol: '' }] }],
    ['a missing symbol', { ...instrumentsResponse, items: [{ ...watched, symbol: undefined }] }],
    ['an unknown section', { ...instrumentsResponse, items: [{ ...watched, section: 'new' }] }],
    ['missing ranking data', { ...instrumentsResponse, items: [{ ...active, mostActive: undefined }] }],
    [
      'an incomplete ranking',
      { ...instrumentsResponse, items: [{ ...active, mostActive: { rank: 1, volume: 2 } }] },
    ],
    [
      'a rank below 1',
      { ...instrumentsResponse, items: [{ ...active, mostActive: { rank: 0, volume: 2, tradeCount: 2 } }] },
    ],
    [
      'a fractional rank',
      { ...instrumentsResponse, items: [{ ...active, mostActive: { rank: 1.5, volume: 2, tradeCount: 2 } }] },
    ],
    [
      'a negative volume',
      { ...instrumentsResponse, items: [{ ...active, mostActive: { rank: 1, volume: -1, tradeCount: 2 } }] },
    ],
    [
      'a fractional volume',
      { ...instrumentsResponse, items: [{ ...active, mostActive: { rank: 1, volume: 1.5, tradeCount: 2 } }] },
    ],
    [
      'a negative trade count',
      { ...instrumentsResponse, items: [{ ...active, mostActive: { rank: 1, volume: 2, tradeCount: -1 } }] },
    ],
    [
      'a fractional trade count',
      { ...instrumentsResponse, items: [{ ...active, mostActive: { rank: 1, volume: 2, tradeCount: 1.5 } }] },
    ],
    ['a missing ranking time', { ...instrumentsResponse, mostActiveAsOf: undefined }],
    ['a fractional ranking time', { ...instrumentsResponse, mostActiveAsOf: 1.5 }],
    ['warnings that are not a list', { ...instrumentsResponse, warnings: null }],
  ])('refuses %s', async (_case, body) => {
    const error = await captureAppError(setUp(body).api.getInstruments());
    expect(error.kind).toBe('decoding');
  });
});
