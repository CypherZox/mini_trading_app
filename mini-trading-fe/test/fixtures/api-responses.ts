import type { components as Auth } from '@/api/generated/auth';
import type { components as Bars } from '@/api/generated/bars';
import type { components as Instruments } from '@/api/generated/instruments';
import type { components as Watchlist } from '@/api/generated/watchlist';

export const tokenPairResponse: Auth['schemas']['TokenPair'] = {
  tokenType: 'Bearer',
  accessToken: 'test-access-token',
  accessTokenExpiresAt: 1797609600000,
  refreshToken: 'test-refresh-token',
  refreshTokenExpiresAt: 1800200700000,
};

export const instrumentsResponse: Instruments['schemas']['InstrumentList'] = {
  items: [
    { symbol: 'BRK.B', section: 'watchlist', mostActive: null },
    {
      symbol: 'NVDA',
      section: 'most_active',
      mostActive: { rank: 1, volume: 182000000, tradeCount: 1450000 },
    },
  ],
  mostActiveAsOf: 1797584400000,
  warnings: [],
};

export const degradedInstrumentsResponse: Instruments['schemas']['InstrumentList'] = {
  items: [{ symbol: 'BRK.B', section: 'watchlist', mostActive: null }],
  mostActiveAsOf: null,
  warnings: ['most_active_unavailable'],
};

export const watchlistResponse: Watchlist['schemas']['Watchlist'] = {
  items: [
    { symbol: 'NVDA', addedAt: 1797469140059 },
    { symbol: 'BRK.B', addedAt: 1797382740059 },
  ],
};

export const periodBarsResponse: Bars['schemas']['Bars'] = {
  symbol: 'AAPL',
  period: '1D',
  resolution: '5Min',
  from: 1797584400,
  to: 1797642000,
  hasMore: true,
  points: [
    {
      time: 1797584400,
      open: 331.1,
      high: 331.4,
      low: 330.9,
      close: 331.2,
      volume: 1520,
      tradeCount: 41,
      vwap: 331.15,
    },
  ],
};

export const emptyWindowBarsResponse: Bars['schemas']['Bars'] = {
  symbol: 'BTCUSD',
  period: null,
  resolution: '1Hour',
  from: 1300000000,
  to: 1302592000,
  hasMore: false,
  points: [],
};

const requestId = '5GQ3EXAMPLE';

export const errorResponses = {
  refreshTokenReused: {
    error: { code: 'refresh_token_reused', message: 'Sign in again.', requestId },
  } satisfies Auth['schemas']['Error'],
  rateLimited: {
    error: { code: 'rate_limited', message: 'Too many requests.', requestId },
  } satisfies Auth['schemas']['Error'],
  watchlistFull: {
    error: { code: 'watchlist_full', message: 'Your watchlist can hold up to 24 symbols.', requestId },
  } satisfies Watchlist['schemas']['Error'],
  unauthorizedWithoutRequestId: {
    error: { code: 'unauthorized', message: 'Sign in again.' },
  } satisfies Watchlist['schemas']['Error'],
  windowTooLarge: {
    error: { code: 'window_too_large', message: 'Ask for a shorter window.', requestId },
  } satisfies Bars['schemas']['Error'],
  marketDataBusy: {
    error: { code: 'market_data_busy', message: 'Market data is busy.', requestId },
  } satisfies Bars['schemas']['Error'],
};
