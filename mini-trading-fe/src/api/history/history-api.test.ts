import { createHistoryApi, type HistoryRequest } from '@/api/history/history-api';
import type { HistoryPeriod } from '@/domain/history/history';
import { unixSeconds } from '@/domain/time';
import { jsonResponse } from '@test/fakes/fake-fetch';
import {
  emptyWindowBarsResponse,
  errorResponses,
  periodBarsResponse,
} from '@test/fixtures/api-responses';
import { symbol } from '@test/fixtures/domain';
import { createTestApiClient } from '@test/helpers/api-client';
import { captureAppError } from '@test/helpers/capture-error';

const [point] = periodBarsResponse.points;

function setUp(status: number, body: unknown) {
  const { client, calls } = createTestApiClient(jsonResponse(status, body));
  return { api: createHistoryApi({ client }), calls };
}

describe('getBars', () => {
  it.each<HistoryPeriod>(['1D', '1W', '1M', '3M', '1Y', '5Y'])(
    'asks for %s by its period only',
    async (period) => {
      const response = { ...periodBarsResponse, period };
      const { api, calls } = setUp(200, response);

      await expect(api.getBars(symbol('AAPL'), { period })).resolves.toEqual(response);

      expect(calls).toHaveLength(1);
      expect(calls[0]).toMatchObject({
        url: `https://api.test/v1/instruments/AAPL/bars?period=${period}`,
        init: { method: 'GET' },
      });
    },
  );

  it('uses only resolution and before for an older page', async () => {
    const { api, calls } = setUp(200, periodBarsResponse);
    await api.getBars(symbol('SPCX'), { resolution: '30Min', before: unixSeconds(1797584400) });
    expect(calls[0]?.url).toBe(
      'https://api.test/v1/instruments/SPCX/bars?resolution=30Min&before=1797584400',
    );
  });

  it('asks for a window by its resolution and limits, and keeps an empty page', async () => {
    const { api, calls } = setUp(200, emptyWindowBarsResponse);
    const window = {
      resolution: '1Hour',
      from: unixSeconds(1300000000),
      to: unixSeconds(1302592000),
    } as const;

    await expect(api.getBars(symbol('BTCUSD'), window)).resolves.toEqual(emptyWindowBarsResponse);

    expect(calls[0]?.url).toBe(
      'https://api.test/v1/instruments/BTCUSD/bars?resolution=1Hour&from=1300000000&to=1302592000',
    );
  });

  it('keeps a fractional volume', async () => {
    const { api } = setUp(200, { ...periodBarsResponse, points: [{ ...point, volume: 0.0173 }] });
    expect((await api.getBars(symbol('BTCUSD'), { period: '1D' })).points[0]?.volume).toBe(0.0173);
  });

  it('does not allow a period together with a window', () => {
    // @ts-expect-error The backend refuses a mixture.
    const mixed: HistoryRequest = { period: '1D', resolution: '1Day', from: 1, to: 2 };
    expect(mixed).toBeDefined();
  });

  it('exposes the backend error', async () => {
    const { api } = setUp(400, errorResponses.windowTooLarge);
    expect(await captureAppError(api.getBars(symbol('AAPL'), { period: '1D' }))).toMatchObject({
      status: 400,
      code: 'window_too_large',
    });
  });

  const withPoint = (change: object) => ({
    ...periodBarsResponse,
    points: [{ ...point, ...change }],
  });
  it.each<[string, unknown]>([
    ['no body', undefined],
    ['an invalid symbol', { ...periodBarsResponse, symbol: '$' }],
    ['an unknown period', { ...periodBarsResponse, period: '2D' }],
    ['a missing period', { ...periodBarsResponse, period: undefined }],
    ['an unknown resolution', { ...periodBarsResponse, resolution: '2Min' }],
    ['a start with a fraction', { ...periodBarsResponse, from: 1.5 }],
    ['a missing end', { ...periodBarsResponse, to: undefined }],
    ['a window without length', { ...periodBarsResponse, to: periodBarsResponse.from }],
    ['a missing hasMore', { ...periodBarsResponse, hasMore: undefined }],
    ['points that are not a list', { ...periodBarsResponse, points: {} }],
    ['a point that is not an object', { ...periodBarsResponse, points: [1] }],
    ['a time with a fraction', withPoint({ time: 1.5 })],
    ['a trade count with a fraction', withPoint({ tradeCount: 1.5 })],
    ...['time', 'open', 'high', 'low', 'close', 'volume', 'tradeCount', 'vwap'].map(
      (field): [string, unknown] => [`a point without ${field}`, withPoint({ [field]: undefined })],
    ),
  ])('refuses %s', async (_case, body) => {
    const error = await captureAppError(setUp(200, body).api.getBars(symbol('AAPL'), { period: '1D' }));
    expect(error.kind).toBe('decoding');
  });
});
