import { createEnvironment } from '@/config/environment';
import { createAppRuntime, type AppRuntime } from '@/runtime/create-app-runtime';
import { createPlatform } from '@/runtime/platform';

/** The services on the real device and backend. Throws when the environment is incomplete. */
export function createDeviceRuntime(): AppRuntime {
  return createAppRuntime({
    environment: createEnvironment({
      // Written out in full, because Expo replaces exactly this text while it builds the app.
      EXPO_PUBLIC_API_URL: process.env.EXPO_PUBLIC_API_URL,
      EXPO_PUBLIC_WS_URL: process.env.EXPO_PUBLIC_WS_URL,
    }),
    platform: createPlatform(),
  });
}
