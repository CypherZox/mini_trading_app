import * as SecureStore from 'expo-secure-store';

import { createPlatformStorage } from '@/storage/credentials/platform-storage';
import { createPlatformStorage as createWebStorage } from '@/storage/credentials/platform-storage.web';

jest.mock('expo-secure-store', () => ({
  AFTER_FIRST_UNLOCK_THIS_DEVICE_ONLY: 1,
  getItemAsync: jest.fn(async () => 'secure'),
  setItemAsync: jest.fn(),
  deleteItemAsync: jest.fn(),
}));

it('uses SecureStore on a phone', async () => {
  await expect(createPlatformStorage().getItem('key')).resolves.toBe('secure');
  expect(SecureStore.getItemAsync).toHaveBeenCalledWith('key');
});

it('uses memory on the web, without SecureStore', async () => {
  jest.mocked(SecureStore.getItemAsync).mockClear();
  const storage = createWebStorage();
  await storage.setItem('key', 'value');
  await expect(storage.getItem('key')).resolves.toBe('value');
  await expect(createWebStorage().getItem('key')).resolves.toBeNull();
  expect(SecureStore.getItemAsync).not.toHaveBeenCalled();
});
