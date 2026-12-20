import { useStore } from 'zustand';

import { useRequiredContext } from '@/providers/required-context';
import { ConnectionStoreContext } from '@/providers/streaming-contexts';

/** The app's own connection. Prices can be old unless `status` is `ready`. */
export function useConnectionStatus() {
  const store = useRequiredContext(ConnectionStoreContext, 'useConnectionStatus');
  const status = useStore(store, ({ connection }) => connection);
  const error = useStore(store, (state) => state.error);
  return { status, error };
}
