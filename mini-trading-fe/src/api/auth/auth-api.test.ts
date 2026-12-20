import { createAuthApi } from '@/api/auth/auth-api';
import { createHttpTransport } from '@/api/http/http-transport';
import { createFakeFetch, jsonResponse, type FakeReply } from '@test/fakes/fake-fetch';
import { createManualTimer } from '@test/fakes/manual-timer';
import { errorResponses, tokenPairResponse } from '@test/fixtures/api-responses';
import { captureAppError } from '@test/helpers/capture-error';

function setUp(...replies: readonly FakeReply[]) {
  const { fetch, calls } = createFakeFetch(...replies);
  const { scheduleTimeout } = createManualTimer();
  const transport = createHttpTransport({ fetch, baseUrl: 'https://api.test', scheduleTimeout });
  return { authApi: createAuthApi({ transport }), calls };
}

const expectedCredentials = {
  accessToken: 'test-access-token',
  accessTokenExpiresAt: 1797609600000,
  refreshToken: 'test-refresh-token',
  refreshTokenExpiresAt: 1800200700000,
};

describe('createAuthApi', () => {
  it('signs in without a body or authorization', async () => {
    const { authApi, calls } = setUp(jsonResponse(200, tokenPairResponse));

    await expect(authApi.signInGuest()).resolves.toEqual(expectedCredentials);

    expect(calls[0]).toMatchObject({
      url: 'https://api.test/v1/auth/guest',
      init: { method: 'POST', headers: { Accept: 'application/json' } },
    });
    expect(calls[0]?.init.body).toBeUndefined();
    expect(calls[0]?.init.headers).not.toHaveProperty('Authorization');
  });

  it('sends the refresh token in the body only', async () => {
    const { authApi, calls } = setUp(jsonResponse(200, tokenPairResponse));

    await expect(authApi.refresh('old-token')).resolves.toEqual(expectedCredentials);

    expect(calls[0]?.url).toBe('https://api.test/v1/auth/refresh');
    expect(calls[0]?.init.body).toBe('{"refreshToken":"old-token"}');
  });

  it('keeps the backend error', async () => {
    const { authApi } = setUp(jsonResponse(401, errorResponses.refreshTokenReused));
    const error = await captureAppError(authApi.refresh('old-token'));
    expect(error.code).toBe('refresh_token_reused');
  });

  it.each([
    ['a missing field', { refreshToken: undefined }],
    ['an empty token', { accessToken: '' }],
    ['an expiry that is not a number', { accessTokenExpiresAt: '1797609600000' }],
    ['another token type', { tokenType: 'MAC' }],
  ])('refuses %s', async (_case, override) => {
    const { authApi } = setUp(jsonResponse(200, { ...tokenPairResponse, ...override }));
    const error = await captureAppError(authApi.signInGuest());
    expect(error.kind).toBe('decoding');
  });
});
