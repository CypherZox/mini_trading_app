import type { LiveQuote } from '@/domain/quotes/live-quote';
import { normalizeSymbol, type InstrumentSymbol } from '@/domain/symbols/normalize-symbol';
import { unixMilliseconds } from '@/domain/time';
import { AppError } from '@/shared/errors/app-error';
import { isInteger } from '@/shared/validation/is-integer';
import { isRecord } from '@/shared/validation/is-record';
import type { ServerMessage } from '@/streaming/protocol/messages';

const isNumberOrNull = (value: unknown): value is number | null =>
  value === null || typeof value === 'number';

function decodeQuote(value: unknown): LiveQuote {
  if (!isRecord(value)) throw new Error('Expected a quote');
  const { symbol, price, basis, bid, ask, previousClose, asOf, sentAt, source } = value;
  const normalizedSymbol = typeof symbol === 'string' ? normalizeSymbol(symbol) : null;
  if (
    normalizedSymbol === null ||
    typeof price !== 'number' ||
    (basis !== 'trade' && basis !== 'quote') ||
    !isNumberOrNull(bid) ||
    !isNumberOrNull(ask) ||
    !isNumberOrNull(previousClose) ||
    !isInteger(asOf) ||
    !isInteger(sentAt) ||
    (source !== 'ws' && source !== 'api')
  ) {
    throw new Error('Expected a quote');
  }
  return {
    symbol: normalizedSymbol,
    price,
    basis,
    bid,
    ask,
    previousClose,
    asOf: unixMilliseconds(asOf),
    sentAt: unixMilliseconds(sentAt),
    source,
  };
}

function decodeList(value: unknown): readonly unknown[] {
  if (!Array.isArray(value)) throw new Error('Expected a list');
  return value;
}

/** Leaves out text that isn't a symbol, because the app can't have subscribed to it. */
function decodeSymbols(value: unknown): readonly InstrumentSymbol[] {
  return decodeList(value).flatMap((item) => {
    const symbol = typeof item === 'string' ? normalizeSymbol(item) : null;
    return symbol === null ? [] : [symbol];
  });
}

function decodeParsed(message: unknown): ServerMessage | null {
  if (!isRecord(message) || typeof message.type !== 'string') throw new Error('Expected a type');
  switch (message.type) {
    case 'ready':
      return { type: 'ready' };
    case 'snapshot':
    case 'quotes':
      return { type: message.type, quotes: decodeList(message.data).map(decodeQuote) };
    case 'status': {
      const { upstream } = message;
      if (upstream !== 'live' && upstream !== 'reconnecting' && upstream !== 'unavailable') {
        throw new Error('Expected a status');
      }
      return { type: 'status', upstream };
    }
    case 'unavailable':
      return { type: 'unavailable', symbols: decodeSymbols(message.symbols) };
    case 'error': {
      const { code, message: text, symbols = [] } = message;
      if (typeof code !== 'string' || typeof text !== 'string') throw new Error('Expected an error');
      return { type: 'error', code, message: text, symbols: decodeSymbols(symbols) };
    }
    default:
      return null;
  }
}

/**
 * Returns null for a type that this version doesn't know. Throws an AppError when the message
 * can't be read.
 */
export function decodeServerMessage(data: unknown): ServerMessage | null {
  try {
    if (typeof data !== 'string') throw new Error('Expected text');
    return decodeParsed(JSON.parse(data));
  } catch {
    // The original error is dropped on purpose: it can quote the message.
    throw new AppError({
      kind: 'protocol',
      code: 'invalid_message',
      message: 'A live data message could not be read',
    });
  }
}
