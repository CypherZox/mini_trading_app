import type { FetchFunction, FetchInit, FetchResponse } from '@/api/http/http-transport';

export type FakeReply = FetchResponse | ((init: FetchInit) => Promise<FetchResponse>);

export function textResponse(
  status: number,
  text: string,
  headers: Readonly<Record<string, string>> = {},
): FetchResponse {
  return { status, headers: new Headers(headers), text: async () => text };
}

export function jsonResponse(
  status: number,
  body: unknown,
  headers?: Readonly<Record<string, string>>,
): FetchResponse {
  return textResponse(status, JSON.stringify(body), headers);
}

/** Never settles until it is aborted, as a real stalled request does. */
export function untilAborted(signal: AbortSignal): Promise<never> {
  return new Promise((_resolve, reject) => {
    signal.addEventListener('abort', () => reject(new Error('Aborted')));
  });
}

/** Answers each call with the next reply, and fails on a call that has none. */
export function createFakeFetch(...replies: readonly FakeReply[]) {
  const calls: { readonly url: string; readonly init: FetchInit }[] = [];

  const fetch: FetchFunction = async (url, init) => {
    const reply = replies[calls.length];
    calls.push({ url, init });
    if (reply === undefined) throw new Error(`Unexpected request number ${calls.length}`);
    return typeof reply === 'function' ? reply(init) : reply;
  };

  return { fetch, calls };
}
