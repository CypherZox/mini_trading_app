import { parseCredentials, type Credentials } from '@/auth/session/credentials';
import { AppError } from '@/shared/errors/app-error';
import { isRecord } from '@/shared/validation/is-record';

const RECORD_KEY = 'mini-trading.credentials';
/** Increase it when the record's shape changes. Older records are then ignored. */
const RECORD_VERSION = 1;

/** The platform store that holds the record. */
export interface KeyValueStorage {
  getItem(key: string): Promise<string | null>;
  setItem(key: string, value: string): Promise<void>;
  deleteItem(key: string): Promise<void>;
}

/** Operations reject with an AppError of kind `storage` when the platform store fails. */
export interface CredentialStorage {
  /** Returns null when there is no record, or one that can't be understood. */
  read(): Promise<Credentials | null>;
  write(credentials: Credentials): Promise<void>;
  clear(): Promise<void>;
}

export interface CredentialStorageDependencies {
  readonly storage: KeyValueStorage;
}

function parseRecord(text: string): Credentials | null {
  try {
    const record: unknown = JSON.parse(text);
    return isRecord(record) && record.version === RECORD_VERSION
      ? parseCredentials(record.credentials)
      : null;
  } catch {
    return null;
  }
}

async function reportFailure<T>(operation: 'read' | 'write' | 'clear', work: Promise<T>) {
  try {
    return await work;
  } catch {
    // The original error is dropped on purpose: a platform error could quote the value.
    throw new AppError({
      kind: 'storage',
      code: `credentials_${operation}_failed`,
      message: `The saved session could not be accessed (${operation})`,
    });
  }
}

export function createCredentialStorage({
  storage,
}: CredentialStorageDependencies): CredentialStorage {
  return {
    async read() {
      const text = await reportFailure('read', storage.getItem(RECORD_KEY));
      return text === null ? null : parseRecord(text);
    },
    write: (credentials) =>
      reportFailure(
        'write',
        storage.setItem(RECORD_KEY, JSON.stringify({ version: RECORD_VERSION, credentials })),
      ),
    clear: () => reportFailure('clear', storage.deleteItem(RECORD_KEY)),
  };
}
