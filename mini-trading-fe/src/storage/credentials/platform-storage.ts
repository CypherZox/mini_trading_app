import * as SecureStore from 'expo-secure-store';

import type { KeyValueStorage } from '@/storage/credentials/credential-storage';
import { createSecureStoreStorage } from '@/storage/credentials/secure-store-storage';

/** For iOS and Android. The web app gets platform-storage.web.ts instead. */
export function createPlatformStorage(): KeyValueStorage {
  return createSecureStoreStorage(SecureStore);
}
