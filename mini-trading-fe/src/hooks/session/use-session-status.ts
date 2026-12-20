import { useSyncExternalStore } from 'react';

import type { SessionStatus } from '@/auth/session/session-manager';
import { useRequiredContext } from '@/providers/required-context';
import { SessionContext } from '@/providers/session-context';

/** Sign-in happens by itself. This only tells how it went. */
export function useSessionStatus(): SessionStatus {
  const { subscribe, getStatus } = useRequiredContext(SessionContext, 'useSessionStatus');
  // The third argument is for the web server, which renders before any sign-in.
  return useSyncExternalStore(subscribe, getStatus, getStatus);
}
