import { AppError } from '@/shared/errors/app-error';

export type EnvironmentVariable = 'EXPO_PUBLIC_API_URL' | 'EXPO_PUBLIC_WS_URL';

export type EnvironmentValues = Readonly<Record<EnvironmentVariable, string | undefined>>;

export interface Environment {
  readonly apiUrl: string;
  /** The complete stream endpoint, including its path. */
  readonly wsUrl: string;
}

export type EnvironmentIssueReason = 'missing' | 'invalid_url' | 'unsupported_protocol';

export interface EnvironmentIssue {
  readonly variable: EnvironmentVariable;
  readonly reason: EnvironmentIssueReason;
}

export class EnvironmentError extends AppError {
  readonly issues: readonly EnvironmentIssue[];

  constructor(issues: readonly EnvironmentIssue[]) {
    // Names the variables but never their values, in case a secret was pasted into one.
    const summary = issues.map(({ variable, reason }) => `${variable} (${reason})`).join(', ');
    super({
      kind: 'configuration',
      code: 'invalid_environment',
      message: `Invalid environment configuration: ${summary}`,
    });
    this.name = 'EnvironmentError';
    this.issues = issues;
  }
}

const HTTP_PREFIXES = ['http://', 'https://'] as const;
const WEBSOCKET_PREFIXES = ['ws://', 'wss://'] as const;

function findUrlProblem(
  url: string,
  allowedPrefixes: readonly string[],
): EnvironmentIssueReason | null {
  if (url === '') return 'missing';
  try {
    new URL(url);
  } catch {
    return 'invalid_url';
  }
  // Compares the text rather than URL.protocol, because the parser also accepts "http:host".
  const lowerCaseUrl = url.toLowerCase();
  return allowedPrefixes.some((prefix) => lowerCaseUrl.startsWith(prefix))
    ? null
    : 'unsupported_protocol';
}

/** Validates the supplied values. Reading `process.env` is the caller's job. */
export function createEnvironment(values: EnvironmentValues): Environment {
  const apiUrl = values.EXPO_PUBLIC_API_URL?.trim() ?? '';
  const wsUrl = values.EXPO_PUBLIC_WS_URL?.trim() ?? '';

  const issues: EnvironmentIssue[] = [];
  const apiProblem = findUrlProblem(apiUrl, HTTP_PREFIXES);
  if (apiProblem) issues.push({ variable: 'EXPO_PUBLIC_API_URL', reason: apiProblem });
  const wsProblem = findUrlProblem(wsUrl, WEBSOCKET_PREFIXES);
  if (wsProblem) issues.push({ variable: 'EXPO_PUBLIC_WS_URL', reason: wsProblem });

  if (issues.length > 0) throw new EnvironmentError(issues);
  return Object.freeze({ apiUrl, wsUrl });
}
