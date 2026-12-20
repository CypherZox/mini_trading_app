import type { UnixMilliseconds } from '@/domain/time';
import { AppError } from '@/shared/errors/app-error';
import type { Clock } from '@/shared/scheduling/clock';
import type { ScheduleTimeout } from '@/shared/scheduling/timeout';
import type { ConnectionStore } from '@/stores/connection/connection-store';
import { getReconnectDelay } from '@/streaming/connection/reconnect-delay';
import type { OpenSocket, SocketConnection } from '@/streaming/connection/socket-transport';
import { decodeServerMessage } from '@/streaming/protocol/decode-server-message';
import {
  encodeClientMessage,
  type MarketMessage,
  type ServerMessage,
  type SubscriptionMessage,
} from '@/streaming/protocol/messages';

const READY_TIMEOUT_MS = 10_000;
const MIN_RENEWAL_DELAY_MS = 1000;
const MAX_REFUSALS_IN_A_ROW = 2;

/** Private to the network layer, because it holds a token. */
export interface AccessGrant {
  readonly accessToken: string;
  /** From this moment, the session replaces the token when asked for one. */
  readonly renewAt: UnixMilliseconds;
}

export interface SocketAuthProvider {
  getAccessGrant(): Promise<AccessGrant>;
  /** Returns a grant with a token other than the rejected one. */
  renewAccessGrant(rejectedToken: string): Promise<AccessGrant>;
  /** Announces every new token, whoever caused it. Returns a function that unsubscribes. */
  onAccessTokenRenewed(listener: (grant: AccessGrant) => void): () => void;
}

export interface ConnectionListener {
  /** The backend accepts subscriptions, and has none from this connection yet. */
  onReady(): void;
  onDisconnected(): void;
  onMessage(message: MarketMessage): void;
}

export interface ConnectionManager {
  /** Connects when idle, or tries again after an error. */
  start(): void;
  /** Closes the connection until `resume`. For when the app goes to the background. */
  suspend(): void;
  resume(): void;
  /** Releases everything. The manager can be started again. */
  stop(): void;
  /** Returns false, without sending, unless the connection is ready. */
  send(message: SubscriptionMessage): boolean;
  /** Returns a function that unsubscribes. */
  subscribe(listener: ConnectionListener): () => void;
}

export interface ConnectionManagerDependencies {
  readonly auth: SocketAuthProvider;
  readonly openSocket: OpenSocket;
  readonly store: ConnectionStore;
  readonly scheduleTimeout: ScheduleTimeout;
  readonly now: Clock;
  /** From 0 to 1, like `Math.random`. */
  readonly random: () => number;
}

/** One try at being connected, from asking for a token until the socket ends. */
interface Attempt {
  socket: SocketConnection | null;
  grant: AccessGrant | null;
  sentToken: string | null;
  isReady: boolean;
  /** The time limit until ready, and the token renewal after that. */
  cancelTimer: () => void;
}

const createConnectionLostError = () =>
  new AppError({
    kind: 'network',
    code: 'connection_lost',
    message: 'The live data connection was lost',
  });

const createTimeoutError = () =>
  new AppError({
    kind: 'timeout',
    code: 'connection_timeout',
    message: 'The live data connection took too long',
  });

export function createConnectionManager({
  auth,
  openSocket,
  store,
  scheduleTimeout,
  now,
  random,
}: ConnectionManagerDependencies): ConnectionManager {
  /** Everything that belongs to an older attempt is ignored. */
  let current: Attempt | null = null;
  let cancelReconnect = () => {};
  let failureCount = 0;
  let refusalCount = 0;
  let refusedToken: string | null = null;
  let stopListeningForTokens: (() => void) | null = null;
  const listeners = new Set<ConnectionListener>();

  function notify(event: (listener: ConnectionListener) => void): void {
    for (const listener of [...listeners]) event(listener);
  }

  /** The only way out of an attempt, so that nothing it owns is left behind. */
  function disconnect(
    connection: 'idle' | 'suspended' | 'reconnecting' | 'error',
    error: AppError | null = null,
  ): void {
    const ended = current;
    current = null;
    cancelReconnect();
    ended?.cancelTimer();
    ended?.socket?.close();
    store.setState({ connection, upstream: 'unknown', error });
    if (ended?.isReady) notify((listener) => listener.onDisconnected());
  }

  function reconnect(error: AppError): void {
    const delay = Math.max(getReconnectDelay(failureCount, random()), error.retryAfterMs ?? 0);
    failureCount += 1;
    disconnect('reconnecting', error);
    cancelReconnect = scheduleTimeout(() => void connect(), delay);
  }

  /** Sends the attempt's token unless the backend already has it. */
  function authenticate(attempt: Attempt): void {
    if (attempt.grant === null || attempt.grant.accessToken === attempt.sentToken) return;
    attempt.sentToken = attempt.grant.accessToken;
    attempt.socket?.send(encodeClientMessage({ type: 'auth', token: attempt.sentToken }));
  }

  async function renew(attempt: Attempt): Promise<void> {
    try {
      const grant = await auth.getAccessGrant();
      if (attempt === current) applyGrant(attempt, grant);
    } catch {
      // The backend ends the socket when its token expires, and the usual recovery follows.
    }
  }

  /** Before ready it only keeps the grant, because a second auth must wait until then. */
  function applyGrant(attempt: Attempt, grant: AccessGrant): void {
    attempt.grant = grant;
    if (!attempt.isReady) return;
    authenticate(attempt);
    attempt.cancelTimer();
    const delay = Math.max(grant.renewAt - now(), MIN_RENEWAL_DELAY_MS);
    attempt.cancelTimer = scheduleTimeout(() => void renew(attempt), delay);
  }

  function handleReady(attempt: Attempt, grant: AccessGrant): void {
    attempt.isReady = true;
    failureCount = 0;
    refusalCount = 0;
    // The backend sends a status right after this when its source isn't live.
    store.setState({ connection: 'ready', upstream: 'live', error: null });
    applyGrant(attempt, grant);
    notify((listener) => listener.onReady());
  }

  function handleRefusedToken(attempt: Attempt, code: string): void {
    refusedToken = attempt.sentToken;
    refusalCount += 1;
    const error = new AppError({
      kind: 'authentication',
      code,
      message: 'The live data connection was refused',
    });
    if (refusalCount < MAX_REFUSALS_IN_A_ROW) reconnect(error);
    else disconnect('error', error);
  }

  function handleMessage(attempt: Attempt, message: ServerMessage): void {
    if (message.type === 'ready') {
      if (attempt.grant !== null && !attempt.isReady) handleReady(attempt, attempt.grant);
      return;
    }
    if (message.type === 'error') {
      const { code } = message;
      if (code === 'unauthorized' || code === 'token_expired') {
        handleRefusedToken(attempt, code);
        return;
      }
      if (code === 'bad_request') {
        const { message: text } = message;
        store.setState({ error: new AppError({ kind: 'protocol', code, message: text }) });
        return;
      }
    }
    if (!attempt.isReady) return;
    if (message.type === 'status') store.setState({ upstream: message.upstream });
    else notify((listener) => listener.onMessage(message));
  }

  function handleData(attempt: Attempt, data: unknown): void {
    let message: ServerMessage | null;
    try {
      message = decodeServerMessage(data);
    } catch (error) {
      if (error instanceof AppError) store.setState({ error });
      return;
    }
    if (message !== null) handleMessage(attempt, message);
  }

  function open(attempt: Attempt): void {
    try {
      attempt.socket = openSocket({
        onOpen() {
          if (attempt !== current) return;
          store.setState({ connection: 'authenticating' });
          authenticate(attempt);
        },
        onMessage(data) {
          if (attempt === current) handleData(attempt, data);
        },
        onClose() {
          if (attempt === current) reconnect(createConnectionLostError());
        },
      });
    } catch {
      // Trying again can't help: the URL is invalid, or the browser forbids it.
      disconnect(
        'error',
        new AppError({
          kind: 'configuration',
          code: 'socket_unavailable',
          message: 'The live data connection could not be created',
        }),
      );
      return;
    }
    attempt.cancelTimer = scheduleTimeout(() => reconnect(createTimeoutError()), READY_TIMEOUT_MS);
  }

  async function connect(): Promise<void> {
    const attempt: Attempt = {
      socket: null,
      grant: null,
      sentToken: null,
      isReady: false,
      cancelTimer: () => {},
    };
    current = attempt;
    store.setState({ connection: 'connecting' });
    try {
      const grant = await (refusedToken === null
        ? auth.getAccessGrant()
        : auth.renewAccessGrant(refusedToken));
      if (attempt !== current) return;
      attempt.grant = grant;
    } catch (error) {
      if (attempt !== current) return;
      reconnect(error instanceof AppError ? error : createConnectionLostError());
      return;
    }
    refusedToken = null;
    open(attempt);
  }

  function connectFromTheBeginning(): void {
    failureCount = 0;
    refusalCount = 0;
    void connect();
  }

  return {
    start() {
      const { connection } = store.getState();
      if (connection !== 'idle' && connection !== 'error') return;
      stopListeningForTokens ??= auth.onAccessTokenRenewed((grant) => {
        if (current !== null) applyGrant(current, grant);
      });
      connectFromTheBeginning();
    },

    suspend() {
      if (store.getState().connection !== 'idle') disconnect('suspended');
    },

    resume() {
      if (store.getState().connection === 'suspended') connectFromTheBeginning();
    },

    stop() {
      stopListeningForTokens?.();
      stopListeningForTokens = null;
      disconnect('idle');
    },

    send(message) {
      if (!current?.isReady) return false;
      current.socket?.send(encodeClientMessage(message));
      return true;
    },

    subscribe(listener) {
      listeners.add(listener);
      return () => {
        listeners.delete(listener);
      };
    },
  };
}
