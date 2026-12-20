import { useQuery } from '@tanstack/react-query';

import { useFeatureApi } from '@/providers/feature-api-context';
import { instrumentsQueryOptions } from '@/query/instruments/instruments-query-options';

/** The whole list. A list with warnings is still a success, so check `data.warnings`. */
export function useInstruments() {
  const { instruments } = useFeatureApi('useInstruments');
  return useQuery(instrumentsQueryOptions(instruments));
}
