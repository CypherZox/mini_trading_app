import { createStore, type StoreApi } from 'zustand/vanilla';

import type { AppError } from '@/shared/errors/app-error';

export type ConnectionStatus =
  | 'idle'
  | 'connecting'
  | 'authenticating'
  | 'ready'
  | 'reconnecting'
  | 'suspended'
  | 'error';

/** The backend's own market data source. It can be down while the connection is ready. */
export type UpstreamStatus = 'unknown' | 'live' | 'reconnecting' | 'unavailable';

export interface ConnectionState {
  readonly connection: ConnectionStatus;
  readonly upstream: UpstreamStatus;
  readonly error: AppError | null;
}

export type ConnectionStore = StoreApi<ConnectionState>;

/** Only holds state. The connection manager is the only writer. */
export function createConnectionStore(): ConnectionStore {
  return createStore<ConnectionState>()(() => ({
    connection: 'idle',
    upstream: 'unknown',
    error: null,
  }));
}
