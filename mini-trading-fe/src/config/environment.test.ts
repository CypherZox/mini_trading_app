import {
  createEnvironment,
  EnvironmentError,
  type EnvironmentIssue,
  type EnvironmentValues,
} from '@/config/environment';
import { AppError } from '@/shared/errors/app-error';

const validValues: EnvironmentValues = {
  EXPO_PUBLIC_API_URL: 'https://api.example.test',
  EXPO_PUBLIC_WS_URL: 'wss://api.example.test/v1/stream',
};

function captureError(values: EnvironmentValues): EnvironmentError {
  try {
    createEnvironment(values);
  } catch (error) {
    if (error instanceof EnvironmentError) return error;
    throw error;
  }
  throw new Error('Expected createEnvironment to throw');
}

describe('createEnvironment', () => {
  it('returns the supplied addresses', () => {
    expect(createEnvironment(validValues)).toEqual({
      apiUrl: 'https://api.example.test',
      wsUrl: 'wss://api.example.test/v1/stream',
    });
  });

  it('accepts unencrypted protocols for local development', () => {
    const environment = createEnvironment({
      EXPO_PUBLIC_API_URL: 'http://localhost:8080',
      EXPO_PUBLIC_WS_URL: 'ws://localhost:8080/v1/stream',
    });

    expect(environment.apiUrl).toBe('http://localhost:8080');
    expect(environment.wsUrl).toBe('ws://localhost:8080/v1/stream');
  });

  it('trims surrounding whitespace', () => {
    const environment = createEnvironment({
      ...validValues,
      EXPO_PUBLIC_API_URL: '  https://api.example.test\n',
    });

    expect(environment.apiUrl).toBe('https://api.example.test');
  });

  it('is immutable', () => {
    expect(Object.isFrozen(createEnvironment(validValues))).toBe(true);
  });

  it.each<[string, Partial<EnvironmentValues>, EnvironmentIssue]>([
    [
      'an undefined value',
      { EXPO_PUBLIC_API_URL: undefined },
      { variable: 'EXPO_PUBLIC_API_URL', reason: 'missing' },
    ],
    [
      'a blank value',
      { EXPO_PUBLIC_WS_URL: '   ' },
      { variable: 'EXPO_PUBLIC_WS_URL', reason: 'missing' },
    ],
    [
      'an unparseable URL',
      { EXPO_PUBLIC_API_URL: 'not a url' },
      { variable: 'EXPO_PUBLIC_API_URL', reason: 'invalid_url' },
    ],
    [
      'a URL without a host',
      { EXPO_PUBLIC_WS_URL: 'wss://' },
      { variable: 'EXPO_PUBLIC_WS_URL', reason: 'invalid_url' },
    ],
    [
      'a socket protocol for the REST API',
      { EXPO_PUBLIC_API_URL: 'wss://api.example.test' },
      { variable: 'EXPO_PUBLIC_API_URL', reason: 'unsupported_protocol' },
    ],
    [
      'an HTTP protocol for the stream',
      { EXPO_PUBLIC_WS_URL: 'https://api.example.test/v1/stream' },
      { variable: 'EXPO_PUBLIC_WS_URL', reason: 'unsupported_protocol' },
    ],
    [
      'a host and port without a protocol',
      { EXPO_PUBLIC_API_URL: 'localhost:8080' },
      { variable: 'EXPO_PUBLIC_API_URL', reason: 'unsupported_protocol' },
    ],
    [
      'a protocol without slashes',
      { EXPO_PUBLIC_API_URL: 'http:api.example.test' },
      { variable: 'EXPO_PUBLIC_API_URL', reason: 'unsupported_protocol' },
    ],
  ])('rejects %s', (_case, override, expectedIssue) => {
    const error = captureError({ ...validValues, ...override });

    expect(error.issues).toEqual([expectedIssue]);
    expect(error.message).toContain(expectedIssue.variable);
  });

  it('reports every problem at once', () => {
    const error = captureError({
      EXPO_PUBLIC_API_URL: undefined,
      EXPO_PUBLIC_WS_URL: 'https://api.example.test',
    });

    expect(error.issues).toEqual([
      { variable: 'EXPO_PUBLIC_API_URL', reason: 'missing' },
      { variable: 'EXPO_PUBLIC_WS_URL', reason: 'unsupported_protocol' },
    ]);
  });

  it('is an application error in the configuration category', () => {
    const error = captureError({ ...validValues, EXPO_PUBLIC_API_URL: '' });

    expect(error).toBeInstanceOf(AppError);
    expect(error).toMatchObject({ kind: 'configuration', code: 'invalid_environment' });
  });

  it('does not repeat the rejected value', () => {
    const error = captureError({
      ...validValues,
      EXPO_PUBLIC_API_URL: 'ftp://user:pasted-secret@example.test',
    });

    expect(error.message).not.toContain('pasted-secret');
  });
});
