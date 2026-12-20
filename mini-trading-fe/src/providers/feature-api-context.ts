import { createContext } from 'react';

import type { HistoryApi } from '@/api/history/history-api';
import type { InstrumentsApi } from '@/api/instruments/instruments-api';
import type { WatchlistApi } from '@/api/watchlist/watchlist-api';
import { useRequiredContext } from '@/providers/required-context';

export interface FeatureApi {
  readonly instruments: InstrumentsApi;
  readonly watchlist: WatchlistApi;
  readonly history: HistoryApi;
}

/** Its value must stay the same object for as long as the provider is mounted. */
export const FeatureApiContext = createContext<FeatureApi | null>(null);

/** For hooks in src/hooks only. `hookName` is the public hook named in the error. */
export function useFeatureApi(hookName: string): FeatureApi {
  return useRequiredContext(FeatureApiContext, hookName);
}
