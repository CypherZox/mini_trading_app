import { createContext, use } from 'react';

import type { InstrumentsApi } from '@/api/instruments/instruments-api';
import type { WatchlistApi } from '@/api/watchlist/watchlist-api';

export interface FeatureApi {
  readonly instruments: InstrumentsApi;
  readonly watchlist: WatchlistApi;
}

/** Its value must stay the same object for as long as the provider is mounted. */
export const FeatureApiContext = createContext<FeatureApi | null>(null);

/** For hooks in src/hooks only. `hookName` is the public hook named in the error. */
export function useFeatureApi(hookName: string): FeatureApi {
  const featureApi = use(FeatureApiContext);
  if (featureApi === null) throw new Error(`${hookName} must be used inside ApplicationProvider`);
  return featureApi;
}
