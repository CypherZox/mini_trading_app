import type { FetchFunction, FetchResponse } from '@/api/http/http-transport';
import type { Credentials } from '@/auth/session/credentials';
import type { Clock } from '@/shared/scheduling/clock';
import { jsonResponse } from '@test/fakes/fake-fetch';
import { instrumentsResponse, periodBarsResponse } from '@test/fixtures/api-responses';
import { createCredentials } from '@test/fixtures/credentials';

/** Follows the backend's rules for sessions and the watchlist. Other answers are fixed. */
export function createFakeBackend(now: Clock) {
  const requests: string[] = [];
  const urls: string[] = [];
  const replies = new Map<string, (query: URLSearchParams) => FetchResponse | Promise<FetchResponse>>();
  let issued = 0;
  let current: Credentials | null = null;
  let watchlist: readonly string[] = [];

  const refuse = (code: string) =>
    jsonResponse(401, { error: { code, message: code, requestId: 'R' } });
  function issue(): FetchResponse {
    issued += 1;
    current = createCredentials(`${issued}`, now());
    return jsonResponse(200, { tokenType: 'Bearer', ...current });
  }
  const sendWatchlist = () =>
    jsonResponse(200, { items: watchlist.map((symbol) => ({ symbol, addedAt: 1797469140059 })) });

  const fetch: FetchFunction = async (url, { method, headers, body }) => {
    const path = url.replace('https://api.test', '').replace(/\?.*/, '');
    const request = `${method} ${path}`;
    requests.push(request);
    urls.push(url);
    const reply = replies.get(request);
    if (reply !== undefined) return reply(new URL(url).searchParams);
    if (path === '/v1/auth/guest') return issue();
    if (path === '/v1/auth/refresh') {
      const isCurrent = body === JSON.stringify({ refreshToken: current?.refreshToken });
      return isCurrent ? issue() : refuse('refresh_token_reused');
    }
    if (headers.Authorization !== `Bearer ${current?.accessToken}`) return refuse('unauthorized');
    if (path === '/v1/instruments') return jsonResponse(200, instrumentsResponse);
    if (path === '/v1/watchlist') return sendWatchlist();
    if (path.startsWith('/v1/watchlist/')) {
      const symbol = path.replace('/v1/watchlist/', '');
      const others = watchlist.filter((item) => item !== symbol);
      watchlist = method === 'PUT' ? [symbol, ...others] : others;
      return sendWatchlist();
    }
    if (path.endsWith('/bars')) return jsonResponse(200, periodBarsResponse);
    throw new Error(`The fake backend has no ${request}`);
  };

  return {
    fetch,
    /** Each as "GET /path", without the query. */
    requests,
    urls,
    count: (request: string) => requests.filter((item) => item === request).length,
    /** Answers this request with this from now on. */
    reply(request: string, status: number, body: unknown) {
      replies.set(request, () => jsonResponse(status, body));
    },
    /** Answers this request from now on, depending on its query. */
    replyTo(request: string, answer: (query: URLSearchParams) => unknown) {
      replies.set(request, (query) => jsonResponse(200, answer(query)));
    },
    /** Answers this request, from now on, when the promise settles. */
    replyLater(request: string, answer: Promise<FetchResponse>) {
      replies.set(request, () => answer);
    },
    /** The request arrives, but its answer is lost. */
    loseAnswer(request: string) {
      replies.set(request, () => Promise.reject(new Error('Connection lost')));
    },
    /** Makes these the only valid credentials, as if issued earlier. */
    accept(credentials: Credentials) {
      current = credentials;
    },
  };
}
