import { decodeServerMessage } from '@/streaming/protocol/decode-server-message';
import { encodeClientMessage } from '@/streaming/protocol/messages';
import { createLiveQuote, symbol } from '@test/fixtures/domain';
import { captureAppError } from '@test/helpers/capture-error';

const decode = (message: unknown) => decodeServerMessage(JSON.stringify(message));
const quote = createLiveQuote();

describe('encodeClientMessage', () => {
  it('writes each message as the contract defines it', () => {
    const symbols = [symbol('AAPL'), symbol('BRK.B')];
    expect(JSON.parse(encodeClientMessage({ type: 'auth', token: 'token' }))).toEqual({
      type: 'auth',
      token: 'token',
    });
    expect(JSON.parse(encodeClientMessage({ type: 'subscribe', symbols }))).toEqual({
      type: 'subscribe',
      symbols: ['AAPL', 'BRK.B'],
    });
  });
});

describe('decodeServerMessage', () => {
  it('reads ready', () => {
    expect(decode({ type: 'ready' })).toEqual({ type: 'ready' });
  });

  it.each(['snapshot', 'quotes'])('reads %s', (type) => {
    const quotes = [
      quote,
      createLiveQuote({ bid: null, ask: null, previousClose: null, basis: 'quote', source: 'api' }),
    ];
    expect(decode({ type, data: quotes })).toEqual({ type, quotes });
    expect(decode({ type, data: [] })).toEqual({ type, quotes: [] });
  });

  it.each(['live', 'reconnecting', 'unavailable'])('reads the status %s', (upstream) => {
    expect(decode({ type: 'status', upstream })).toEqual({ type: 'status', upstream });
  });

  it('reads unavailable symbols', () => {
    expect(decode({ type: 'unavailable', symbols: ['BTCUSD'] })).toEqual({
      type: 'unavailable',
      symbols: ['BTCUSD'],
    });
  });

  it('reads an error, without symbols that the app cannot have sent', () => {
    expect(decode({ type: 'error', code: 'token_expired', message: 'Sign in again.' })).toEqual({
      type: 'error',
      code: 'token_expired',
      message: 'Sign in again.',
      symbols: [],
    });
    expect(
      decode({ type: 'error', code: 'invalid_symbol', message: 'No', symbols: ['$', 'NFLX'] }),
    ).toMatchObject({ symbols: ['NFLX'] });
  });

  it.each(['bars', 'from_the_future'])('ignores the type %s', (type) => {
    expect(decode({ type })).toBeNull();
  });

  it.each([
    ['binary data', new ArrayBuffer(1)],
    ['text that is not JSON', 'secret {'],
    ['a list', '[]'],
    ['null', 'null'],
    ['no type', '{}'],
    ['quotes without data', '{"type":"quotes"}'],
    ['a quote that is not an object', '{"type":"quotes","data":["secret"]}'],
    ...(
      ['symbol', 'price', 'basis', 'bid', 'ask', 'previousClose', 'asOf', 'sentAt', 'source'] as const
    ).map((field): [string, string] => [
      `a quote without ${field}`,
      JSON.stringify({ type: 'quotes', data: [{ ...quote, [field]: undefined }] }),
    ]),
    ['an invalid quote symbol', JSON.stringify({ type: 'quotes', data: [{ ...quote, symbol: '$' }] })],
    ['a time with a fraction', JSON.stringify({ type: 'quotes', data: [{ ...quote, asOf: 1.5 }] })],
    ['an unknown status', '{"type":"status","upstream":"secret"}'],
    ['unavailable without symbols', '{"type":"unavailable"}'],
    ['an error without a code', '{"type":"error","message":"secret"}'],
    ['an error without a message', '{"type":"error","code":"secret"}'],
    ['error symbols that are not a list', '{"type":"error","code":"a","message":"b","symbols":1}'],
  ])('refuses %s without quoting it', async (_case, data) => {
    const error = await captureAppError((async () => decodeServerMessage(data))());
    expect(error).toMatchObject({ kind: 'protocol', code: 'invalid_message' });
    expect(error.cause).toBeUndefined();
    expect(error.message).not.toContain('secret');
  });
});
