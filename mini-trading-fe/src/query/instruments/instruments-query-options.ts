import { queryOptions } from '@tanstack/react-query';

import type { InstrumentsApi } from '@/api/instruments/instruments-api';
import { queryKeys } from '@/query/client/query-keys';

export function instrumentsQueryOptions(api: InstrumentsApi) {
  return queryOptions({
    queryKey: queryKeys.instruments(),
    queryFn: ({ signal }) => api.getInstruments(signal),
  });
}
