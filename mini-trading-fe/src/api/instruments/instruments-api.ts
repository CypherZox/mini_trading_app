import type { ApiClient } from '@/api/http/api-client';
import { decodeInstrumentList } from '@/api/instruments/decode-instrument-list';
import type { InstrumentList } from '@/domain/instruments/instrument';

export interface InstrumentsApi {
  /** The user's watchlist followed by the most active stocks, as the backend ordered them. */
  getInstruments(signal?: AbortSignal): Promise<InstrumentList>;
}

export interface InstrumentsApiDependencies {
  readonly client: ApiClient;
}

export function createInstrumentsApi({ client }: InstrumentsApiDependencies): InstrumentsApi {
  return {
    getInstruments: (signal) =>
      client.request({
        method: 'GET',
        path: '/v1/instruments',
        signal,
        decode: decodeInstrumentList,
      }),
  };
}
