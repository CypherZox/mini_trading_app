import { getRetryDelay, shouldRetry } from '@/query/client/retry-policy';
import { AppError, type AppErrorKind } from '@/shared/errors/app-error';

const ofKind = (kind: AppErrorKind) => new AppError({ kind, code: kind, message: kind });
const ofStatus = (status: number, retryAfterMs: number | null = null) =>
  new AppError({ kind: 'http', code: 'code', message: 'message', status, retryAfterMs });

describe('shouldRetry', () => {
  it.each([
    ['a network failure', ofKind('network')],
    ['a timeout', ofKind('timeout')],
    ['429', ofStatus(429)],
    ['500', ofStatus(500)],
    ['502 from a proxy', ofStatus(502)],
    ['503', ofStatus(503)],
  ])('allows two retries after %s', (_case, error) => {
    expect([0, 1, 2].map((failureCount) => shouldRetry(failureCount, error))).toEqual([
      true,
      true,
      false,
    ]);
  });

  it.each([
    ['400', ofStatus(400)],
    ['401', ofStatus(401)],
    ['404', ofStatus(404)],
    ['409', ofStatus(409)],
    ['a response that could not be read', ofKind('decoding')],
    ['a cancellation', ofKind('cancelled')],
    ['a request that could not be built', ofKind('request')],
    ['a session failure', ofKind('authentication')],
    ['a storage failure', ofKind('storage')],
    ['a configuration mistake', ofKind('configuration')],
    ['an unexpected exception', new TypeError('A bug')],
  ])('never retries after %s', (_case, error) => {
    expect(shouldRetry(0, error)).toBe(false);
  });
});

describe('getRetryDelay', () => {
  it('waits 1 second and then 2 when the server asks for nothing', () => {
    expect([0, 1].map((failureCount) => getRetryDelay(failureCount, ofStatus(503)))).toEqual([
      1000, 2000,
    ]);
  });

  it('waits exactly as long as the server asks', () => {
    expect(getRetryDelay(0, ofStatus(429, 60_000))).toBe(60_000);
    expect(getRetryDelay(1, ofStatus(429, 1000))).toBe(1000);
  });
});
