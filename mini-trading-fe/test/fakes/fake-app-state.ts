import type { AppStateStatus } from 'react-native';

import type { AppStateSource } from '@/runtime/lifecycle/app-lifecycle';

/** An app state that changes only when a test says so. */
export function createFakeAppState(currentState: AppStateStatus = 'active') {
  const listeners = new Set<(state: AppStateStatus) => void>();
  const appState = {
    currentState,
    addEventListener(_type: 'change', listener: (state: AppStateStatus) => void) {
      listeners.add(listener);
      return { remove: () => listeners.delete(listener) };
    },
  } satisfies AppStateSource;
  return {
    appState,
    listenerCount: () => listeners.size,
    become(state: AppStateStatus) {
      appState.currentState = state;
      for (const listener of [...listeners]) listener(state);
    },
  };
}
