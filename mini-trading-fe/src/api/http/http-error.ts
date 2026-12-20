import { AppError } from '@/shared/errors/app-error';

const MILLISECONDS_PER_SECOND = 1000;

interface BackendError {
  readonly code: string;
  readonly message: string;
  readonly requestId: string | null;
}

function isRecord(value: unknown): value is Readonly<Record<string, unknown>> {
  return typeof value === 'object' && value !== null;
}

function parseBackendError(text: string): BackendError | null {
  let body: unknown;
  try {
    body = JSON.parse(text);
  } catch {
    return null;
  }
  if (!isRecord(body) || !isRecord(body.error)) return null;
  const { code, message, requestId } = body.error;
  if (typeof code !== 'string' || typeof message !== 'string') return null;
  return { code, message, requestId: typeof requestId === 'string' ? requestId : null };
}

/** The backend sends whole seconds. The date form of this header isn't supported. */
function parseRetryAfter(value: string | null): number | null {
  return value !== null && /^\d+$/.test(value) ? Number(value) * MILLISECONDS_PER_SECOND : null;
}

export interface FailedResponse {
  readonly status: number;
  readonly text: string;
  readonly requestId: string | null;
  readonly retryAfter: string | null;
}

export function createHttpError({ status, text, requestId, retryAfter }: FailedResponse): AppError {
  const backendError = parseBackendError(text);
  return new AppError({
    kind: 'http',
    status,
    code: backendError?.code ?? 'unrecognized_response',
    message: backendError?.message ?? `The request failed with status ${status}`,
    requestId: backendError?.requestId ?? requestId,
    retryAfterMs: parseRetryAfter(retryAfter),
  });
}
