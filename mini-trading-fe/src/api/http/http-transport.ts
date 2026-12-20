import { waitUnlessCancelled } from '@/api/http/cancellation';
import { createHttpError, secretsFromRequest } from '@/api/http/http-error';
import { AppError } from '@/shared/errors/app-error';
import type { ScheduleTimeout } from '@/shared/scheduling/timeout';

const DEFAULT_TIMEOUT_MS = 10_000;

/** The parts of `fetch` that the transport uses. The platform's `fetch` fits. */
export type FetchFunction = (url: string, init: FetchInit) => Promise<FetchResponse>;

export interface FetchInit {
  readonly method: HttpMethod;
  readonly headers: Record<string, string>;
  readonly body?: string;
  readonly signal: AbortSignal;
}

export interface FetchResponse {
  readonly status: number;
  readonly headers: { get(name: string): string | null };
  text(): Promise<string>;
}

export type HttpMethod = 'GET' | 'POST' | 'PUT' | 'DELETE';

export interface HttpRequest<T> {
  readonly method: HttpMethod;
  /** Relative to the base URL. The caller encodes its segments. */
  readonly path: `/${string}`;
  readonly query?: Readonly<Record<string, string | number | boolean | undefined>>;
  readonly headers?: Readonly<Record<string, string>>;
  /** Sent as JSON. */
  readonly body?: unknown;
  readonly signal?: AbortSignal;
  /** Receives the parsed body, or undefined when it is empty. Throws to refuse it. */
  readonly decode: (body: unknown) => T;
}

export interface HttpTransport {
  /** Makes one network call. Rejects with an AppError. */
  send<T>(request: HttpRequest<T>): Promise<T>;
}

export interface HttpTransportDependencies {
  readonly fetch: FetchFunction;
  readonly baseUrl: string;
  readonly scheduleTimeout: ScheduleTimeout;
  readonly timeoutMs?: number;
}

/** For requests whose success response has no content. */
export function decodeEmpty(body: unknown): void {
  if (body !== undefined) throw new Error('Expected an empty response');
}

function buildUrl(
  baseUrl: string,
  { path, query = {} }: Pick<HttpRequest<unknown>, 'path' | 'query'>,
): string {
  const parameters = Object.entries(query).flatMap(([name, value]) =>
    value === undefined ? [] : [`${encodeURIComponent(name)}=${encodeURIComponent(value)}`],
  );
  const queryString = parameters.length > 0 ? `?${parameters.join('&')}` : '';
  return `${baseUrl.replace(/\/+$/, '')}${path}${queryString}`;
}

function createRequestError(): AppError {
  return new AppError({
    kind: 'request',
    code: 'invalid_request',
    message: 'The request could not be sent',
  });
}

function buildInit<T>(request: HttpRequest<T>, signal: AbortSignal): FetchInit {
  const hasBody = request.body !== undefined;
  return {
    method: request.method,
    headers: {
      Accept: 'application/json',
      ...(hasBody && { 'Content-Type': 'application/json' }),
      ...request.headers,
    },
    ...(hasBody && { body: JSON.stringify(request.body) }),
    signal,
  };
}

function decodeBody<T>(
  text: string,
  decode: HttpRequest<T>['decode'],
  response: { readonly status: number; readonly requestId: string | null },
): T {
  try {
    return decode(text === '' ? undefined : JSON.parse(text));
  } catch {
    // The original error is dropped on purpose: it can quote the body, which may hold tokens.
    throw new AppError({
      kind: 'decoding',
      code: 'invalid_response',
      message: 'The response could not be read',
      ...response,
    });
  }
}

export function createHttpTransport(dependencies: HttpTransportDependencies): HttpTransport {
  // Taken out of the object because browsers refuse to run fetch as another object's method.
  const { fetch, baseUrl, scheduleTimeout, timeoutMs = DEFAULT_TIMEOUT_MS } = dependencies;

  async function readResponse<T>(request: HttpRequest<T>, signal: AbortSignal) {
    let url: string;
    let init: FetchInit;
    try {
      // Built apart from fetch, so a mistake in the request isn't reported as a network failure.
      url = buildUrl(baseUrl, request);
      init = buildInit(request, signal);
    } catch {
      // The original error is dropped on purpose: it can quote the body or query.
      throw createRequestError();
    }
    try {
      const response = await fetch(url, init);
      return {
        status: response.status,
        requestId: response.headers.get('X-Request-ID'),
        retryAfter: response.headers.get('Retry-After'),
        text: await response.text(),
      };
    } catch {
      // The original error is dropped on purpose: it can quote the authorization header.
      throw new AppError({
        kind: 'network',
        code: 'network_failure',
        message: 'The server could not be reached',
      });
    }
  }

  async function readResponseInTime<T>(request: HttpRequest<T>) {
    const controller = new AbortController();
    let cancelTimer = () => {};
    const timedOut = new Promise<never>((_resolve, reject) => {
      cancelTimer = scheduleTimeout(() => {
        reject(
          new AppError({
            kind: 'timeout',
            code: 'request_timeout',
            message: 'The server took too long to respond',
          }),
        );
      }, timeoutMs);
    });
    try {
      return await waitUnlessCancelled(
        () => Promise.race([timedOut, readResponse(request, controller.signal)]),
        request.signal,
      );
    } finally {
      cancelTimer();
      // Stops a call that timed out or was cancelled. It has no effect on a finished one.
      controller.abort();
    }
  }

  return {
    async send(request) {
      const response = await readResponseInTime(request);
      if (response.status < 200 || response.status > 299) {
        throw createHttpError(response, secretsFromRequest(request));
      }
      const { status, requestId } = response;
      return decodeBody(response.text, request.decode, { status, requestId });
    },
  };
}
