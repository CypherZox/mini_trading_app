import {
  createCredentialStorage,
  type KeyValueStorage,
} from '@/storage/credentials/credential-storage';
import { createMemoryStorage } from '@/storage/credentials/memory-storage';
import { createCredentials } from '@test/fixtures/credentials';
import { captureAppError } from '@test/helpers/capture-error';

const credentials = createCredentials('one');

/** Records the single key in use, so that the tests don't repeat its name. */
function setUp() {
  const items = createMemoryStorage();
  const keys = new Set<string>();
  const storage: KeyValueStorage = {
    ...items,
    setItem: (key, value) => {
      keys.add(key);
      return items.setItem(key, value);
    },
  };
  return { credentialStorage: createCredentialStorage({ storage }), items, keys };
}

async function saveRaw(change: (saved: string) => string) {
  const { credentialStorage, items, keys } = setUp();
  await credentialStorage.write(credentials);
  const [key = ''] = keys;
  await items.setItem(key, change((await items.getItem(key)) ?? ''));
  return credentialStorage;
}

describe('createCredentialStorage', () => {
  it('returns null when nothing is saved', async () => {
    await expect(setUp().credentialStorage.read()).resolves.toBeNull();
  });

  it('reads back what was written, as one record with a key SecureStore accepts', async () => {
    const { credentialStorage, keys } = setUp();
    await credentialStorage.write(credentials);

    await expect(credentialStorage.read()).resolves.toEqual(credentials);
    expect([...keys]).toEqual([expect.stringMatching(/^[\w.-]+$/)]);
  });

  it('replaces and clears the record', async () => {
    const { credentialStorage } = setUp();
    const replacement = createCredentials('two');
    await credentialStorage.write(credentials);
    await credentialStorage.write(replacement);
    await expect(credentialStorage.read()).resolves.toEqual(replacement);

    await credentialStorage.clear();
    await expect(credentialStorage.read()).resolves.toBeNull();
  });

  it.each<[string, (saved: string) => string]>([
    ['truncated', (saved) => saved.slice(0, -5)],
    ['empty', () => ''],
    ['of another type', () => 'null'],
    ['from another version', (saved) => saved.replace(/"version":\d+/, '"version":999')],
    ['without credentials', (saved) => saved.replace(/"credentials":\{.*\}\}/, '"credentials":null}')],
    ['missing a token', (saved) => saved.replace('refresh-one', '')],
  ])('treats a record that is %s as absent', async (_case, change) => {
    const credentialStorage = await saveRaw(change);
    await expect(credentialStorage.read()).resolves.toBeNull();
  });

  it.each([
    ['read', 'credentials_read_failed'],
    ['write', 'credentials_write_failed'],
    ['clear', 'credentials_clear_failed'],
  ] as const)('reports a failing %s without its details', async (operation, code) => {
    const fail = () => Promise.reject(new Error('Failed for refresh-one'));
    const credentialStorage = createCredentialStorage({
      storage: { getItem: fail, setItem: fail, deleteItem: fail },
    });

    const error = await captureAppError(credentialStorage[operation](credentials));

    expect(error).toMatchObject({ kind: 'storage', code });
    expect(error.message).not.toContain('refresh-one');
    expect(error.cause).toBeUndefined();
  });
});
