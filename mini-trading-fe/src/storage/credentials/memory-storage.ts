import type { KeyValueStorage } from '@/storage/credentials/credential-storage';

/**
 * Keeps values until the page reloads. The web app uses it because browsers have no storage that
 * scripts injected into the page can't read.
 */
export function createMemoryStorage(): KeyValueStorage {
  const items = new Map<string, string>();
  return {
    getItem: async (key) => items.get(key) ?? null,
    setItem: async (key, value) => {
      items.set(key, value);
    },
    deleteItem: async (key) => {
      items.delete(key);
    },
  };
}
