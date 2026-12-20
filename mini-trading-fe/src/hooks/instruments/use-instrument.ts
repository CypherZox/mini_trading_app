import { useQuery } from '@tanstack/react-query';

import type { InstrumentSymbol } from '@/domain/symbols/normalize-symbol';
import { useFeatureApi } from '@/providers/feature-api-context';
import { instrumentsQueryOptions } from '@/query/instruments/instruments-query-options';

/** One instrument from the list. `data` is null when the loaded list doesn't contain it. */
export function useInstrument(symbol: InstrumentSymbol) {
  const { instruments } = useFeatureApi('useInstrument');
  return useQuery({
    ...instrumentsQueryOptions(instruments),
    select: ({ items }) => items.find((instrument) => instrument.symbol === symbol) ?? null,
  });
}
