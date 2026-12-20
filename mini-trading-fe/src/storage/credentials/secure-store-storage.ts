import type * as SecureStore from 'expo-secure-store';

import type { KeyValueStorage } from '@/storage/credentials/credential-storage';

/** The parts of `expo-secure-store` in use. It works on iOS and Android only. */
export type SecureStoreModule = Pick<
  typeof SecureStore,
  'AFTER_FIRST_UNLOCK_THIS_DEVICE_ONLY' | 'deleteItemAsync' | 'getItemAsync' | 'setItemAsync'
>;

export function createSecureStoreStorage(secureStore: SecureStoreModule): KeyValueStorage {
  return {
    getItem: (key) => secureStore.getItemAsync(key),
    setItem: (key, value) =>
      secureStore.setItemAsync(key, value, {
        // "This device only" stops a backup from copying a single-use refresh token to a second
        // device. "After first unlock" lets iOS start the app while the phone is locked.
        keychainAccessible: secureStore.AFTER_FIRST_UNLOCK_THIS_DEVICE_ONLY,
      }),
    deleteItem: (key) => secureStore.deleteItemAsync(key),
  };
}
