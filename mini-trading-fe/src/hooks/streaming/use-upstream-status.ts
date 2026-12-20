import { useStore } from 'zustand';

import { useRequiredContext } from '@/providers/required-context';
import { ConnectionStoreContext } from '@/providers/streaming-contexts';

/** The backend's market data source. It can fail while the app's connection is fine. */
export function useUpstreamStatus() {
  const store = useRequiredContext(ConnectionStoreContext, 'useUpstreamStatus');
  return useStore(store, ({ upstream }) => upstream);
}
