import type { KeyValueStorage } from '@/storage/credentials/credential-storage';
import { createMemoryStorage } from '@/storage/credentials/memory-storage';

/** Must export the same names as platform-storage.ts, because TypeScript checks only that file. */
export function createPlatformStorage(): KeyValueStorage {
  return createMemoryStorage();
}
