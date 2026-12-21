import type { LiveCandle } from '@/domain/chart/live-candle';
import type { LiveQuote } from '@/domain/quotes/live-quote';
import type { InstrumentSymbol } from '@/domain/symbols/normalize-symbol';

/** `quotes` is the live bid and ask, and `bars` the minute and daily candles. */
export type StreamChannel = 'prices' | 'quotes' | 'bars';

export interface AuthMessage {
  readonly type: 'auth';
  readonly token: string;
}

export interface SubscriptionMessage {
  readonly type: 'subscribe' | 'unsubscribe';
  /** From 1 to 30. */
  readonly symbols: readonly InstrumentSymbol[];
  /** Left out for prices only. */
  readonly channels?: readonly StreamChannel[];
}

export type ClientMessage = AuthMessage | SubscriptionMessage;

export type StreamUpstream = 'live' | 'reconnecting' | 'unavailable';

/** Messages about symbols, which the connection passes on. */
export type MarketMessage =
  | { readonly type: 'snapshot' | 'quotes'; readonly quotes: readonly LiveQuote[] }
  | { readonly type: 'bars'; readonly candles: readonly LiveCandle[] }
  | { readonly type: 'unavailable'; readonly symbols: readonly InstrumentSymbol[] }
  | StreamErrorMessage;

export interface StreamErrorMessage {
  readonly type: 'error';
  /** The backend's code, including ones this app doesn't know. */
  readonly code: string;
  readonly message: string;
  /** Empty unless the error is about certain symbols. */
  readonly symbols: readonly InstrumentSymbol[];
  /** The channel that had no room. Prices go on without it. */
  readonly channel?: Exclude<StreamChannel, 'prices'>;
}

export type ServerMessage =
  | { readonly type: 'ready' }
  | { readonly type: 'status'; readonly upstream: StreamUpstream }
  | MarketMessage;

export function encodeClientMessage(message: ClientMessage): string {
  return JSON.stringify(message);
}
