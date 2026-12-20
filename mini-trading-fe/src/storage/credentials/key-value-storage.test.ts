import * as ExpoSecureStore from 'expo-secure-store';

import { createMemoryStorage } from '@/storage/credentials/memory-storage';
import {
  createSecureStoreStorage,
  type SecureStoreModule,
} from '@/storage/credentials/secure-store-storage';

function createFakeSecureStore() {
  const items = new Map<string, string>();
  return {
    AFTER_FIRST_UNLOCK_THIS_DEVICE_ONLY: 42,
    getItemAsync: jest.fn(async (key: string) => items.get(key) ?? null),
    setItemAsync: jest.fn(async (key: string, value: string) => void items.set(key, value)),
    deleteItemAsync: jest.fn(async (key: string) => void items.delete(key)),
  } satisfies SecureStoreModule;
}

describe.each([
  ['memory storage', createMemoryStorage],
  ['secure store storage', () => createSecureStoreStorage(createFakeSecureStore())],
])('%s', (_name, createStorage) => {
  it('returns null for a key without a value', async () => {
    await expect(createStorage().getItem('key')).resolves.toBeNull();
  });

  it('returns the latest value', async () => {
    const storage = createStorage();
    await storage.setItem('key', 'one');
    await storage.setItem('key', 'two');
    await expect(storage.getItem('key')).resolves.toBe('two');
  });

  it('deletes a value, and accepts deleting one that is absent', async () => {
    const storage = createStorage();
    await storage.setItem('key', 'one');
    await storage.deleteItem('key');
    await storage.deleteItem('key');
    await expect(storage.getItem('key')).resolves.toBeNull();
  });

  it('shares nothing with another instance', async () => {
    await createStorage().setItem('key', 'one');
    await expect(createStorage().getItem('key')).resolves.toBeNull();
  });
});

describe('secure store storage', () => {
  it('keeps values on this device, readable after the first unlock', async () => {
    const secureStore = createFakeSecureStore();
    await createSecureStoreStorage(secureStore).setItem('key', 'value');
    expect(secureStore.setItemAsync).toHaveBeenCalledWith('key', 'value', {
      keychainAccessible: 42,
    });
  });

  it('accepts the installed Expo module', () => {
    expect(createSecureStoreStorage(ExpoSecureStore)).toBeDefined();
  });
});
