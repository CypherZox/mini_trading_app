import { createContext } from 'react';

import type { SessionManager } from '@/auth/session/session-manager';

/** The status only. Tokens stay inside the network layer. */
export type SessionStatusSource = Pick<SessionManager, 'getStatus' | 'subscribe'>;

export const SessionContext = createContext<SessionStatusSource | null>(null);
