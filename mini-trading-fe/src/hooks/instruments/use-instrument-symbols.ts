import { useQuery } from '@tanstack/react-query';

import type { InstrumentList } from '@/domain/instruments/instrument';
import { useFeatureApi } from '@/providers/feature-api-context';
import { instrumentsQueryOptions } from '@/query/instruments/instruments-query-options';

const selectSymbols = ({ items }: InstrumentList) => items.map(({ symbol }) => symbol);

/** The symbols in backend order. Ranking updates don't render its consumers. */
export function useInstrumentSymbols() {
  const { instruments } = useFeatureApi('useInstrumentSymbols');
  return useQuery({ ...instrumentsQueryOptions(instruments), select: selectSymbols });
}
