import type { AppStateStatus } from 'react-native';

import type { ConnectionManager } from '@/streaming/connection/connection-manager';

/** The parts of React Native's `AppState` that are used. */
export interface AppStateSource {
  readonly currentState: string | null | undefined;
  addEventListener(
    type: 'change',
    listener: (state: AppStateStatus) => void,
  ): { remove(): void };
}

/** Query's `focusManager`. Undefined gives the decision back to Query. */
export interface FocusTarget {
  setFocused(isFocused: boolean | undefined): void;
}

export interface AppLifecycle {
  /** Connects, or waits for the foreground when the app was launched in the background. */
  start(): void;
  /** Releases everything. The lifecycle can be started again. */
  stop(): void;
}

export interface AppLifecycleDependencies {
  readonly appState: AppStateSource;
  readonly connection: Pick<ConnectionManager, 'start' | 'suspend' | 'resume' | 'stop'>;
  readonly focus: FocusTarget;
}

/** In the background, closes the connection and holds Query's retries. Continues both on return. */
export function createAppLifecycle({
  appState,
  connection,
  focus,
}: AppLifecycleDependencies): AppLifecycle {
  let subscription: { remove(): void } | null = null;
  let isInBackground = false;

  function handleChange(state: string | null | undefined): void {
    // iOS is "inactive" for moments such as Control Center, on the way out, and on the way back.
    if (state !== 'active' && state !== 'background') return;
    const wasInBackground = isInBackground;
    isInBackground = state === 'background';
    if (isInBackground === wasInBackground) return;

    if (isInBackground) {
      connection.suspend();
    } else {
      // One of the two applies: it was never started, or it was suspended.
      connection.start();
      connection.resume();
    }
    focus.setFocused(!isInBackground);
  }

  return {
    start() {
      if (subscription !== null) return;
      subscription = appState.addEventListener('change', handleChange);
      handleChange(appState.currentState);
      if (!isInBackground) connection.start();
    },

    stop() {
      subscription?.remove();
      subscription = null;
      connection.stop();
      // Query's focus is global, so it must not stay paused after this.
      if (isInBackground) focus.setFocused(undefined);
      isInBackground = false;
    },
  };
}
