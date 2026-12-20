export type AppErrorKind =
  | 'http'
  | 'network'
  | 'timeout'
  | 'cancelled'
  | 'request'
  | 'decoding'
  | 'authentication'
  | 'storage'
  | 'configuration'
  | 'protocol';

export interface AppErrorDetails {
  readonly kind: AppErrorKind;
  /** The backend's code, including ones this app doesn't know, or a client code. */
  readonly code: string;
  readonly message: string;
  readonly status?: number | null;
  readonly requestId?: string | null;
  readonly retryAfterMs?: number | null;
  /** Must not hold credentials or response bodies. */
  readonly cause?: unknown;
}

/** The one error type that services raise. */
export class AppError extends Error {
  readonly kind: AppErrorKind;
  readonly code: string;
  readonly status: number | null;
  readonly requestId: string | null;
  readonly retryAfterMs: number | null;

  constructor(details: AppErrorDetails) {
    super(details.message, details.cause === undefined ? undefined : { cause: details.cause });
    this.name = 'AppError';
    this.kind = details.kind;
    this.code = details.code;
    this.status = details.status ?? null;
    this.requestId = details.requestId ?? null;
    this.retryAfterMs = details.retryAfterMs ?? null;
  }
}
