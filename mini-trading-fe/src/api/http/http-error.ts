import { AppError } from '@/shared/errors/app-error';
import { isRecord } from '@/shared/validation/is-record';

const MILLISECONDS_PER_SECOND = 1000;

interface BackendError {
  readonly code: string;
  readonly message: string;
  readonly requestId: string | null;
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

function addSecret(secrets: string[], value: string): void {
  if (value !== '' && !secrets.includes(value)) secrets.push(value);
}

/** Credentials that this request sent, longest first so a bare token is covered with its header. */
export function secretsFromRequest(request: {
  readonly headers?: Readonly<Record<string, string>>;
  readonly body?: unknown;
}): readonly string[] {
  const secrets: string[] = [];
  for (const [name, value] of Object.entries(request.headers ?? {})) {
    if (name.toLowerCase() !== 'authorization') continue;
    addSecret(secrets, value);
    const bearer = /^Bearer\s+(\S+)/i.exec(value);
    if (bearer?.[1] !== undefined) addSecret(secrets, bearer[1]);
  }
  if (isRecord(request.body) && typeof request.body.refreshToken === 'string') {
    addSecret(secrets, request.body.refreshToken);
  }
  return secrets.sort((left, right) => right.length - left.length);
}

function redactSecrets(text: string, secrets: readonly string[]): string {
  return secrets.reduce((current, secret) => current.split(secret).join('[redacted]'), text);
}

export interface FailedResponse {
  readonly status: number;
  readonly text: string;
  readonly requestId: string | null;
  readonly retryAfter: string | null;
}

export function createHttpError(
  { status, text, requestId, retryAfter }: FailedResponse,
  secrets: readonly string[] = [],
): AppError {
  const backendError = parseBackendError(text);
  const rawMessage = backendError?.message ?? `The request failed with status ${status}`;
  return new AppError({
    kind: 'http',
    status,
    code: backendError?.code ?? 'unrecognized_response',
    message: redactSecrets(rawMessage, secrets),
    requestId: backendError?.requestId ?? requestId,
    retryAfterMs: parseRetryAfter(retryAfter),
  });
}
