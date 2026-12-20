import { normalizeSymbol, type InstrumentSymbol } from '@/domain/symbols/normalize-symbol';

// Same cases as the backend's internal/symbol/symbol_test.go.
describe('normalizeSymbol', () => {
  it.each([
    ['AAPL', 'AAPL'],
    ['brk.b', 'BRK.B'],
    ['BTC-USD', 'BTC-USD'],
    ['a', 'A'],
    ['x'.repeat(15), 'X'.repeat(15)],
  ])('accepts %j', (raw, expected) => {
    expect(normalizeSymbol(raw)).toBe(expected);
  });

  it.each([
    '',
    'X'.repeat(16),
    'AA PL',
    '$AAPL',
    '/',
    'a/b',
    '.',
    '..',
    'ÄPPLE',
    'ß',
    'AA\tPL',
    'AAPL\n',
    ' AAPL',
  ])('refuses %j', (raw) => {
    expect(normalizeSymbol(raw)).toBeNull();
  });

  it('is the only way to obtain a symbol', () => {
    // @ts-expect-error Unvalidated text isn't a symbol.
    const symbol: InstrumentSymbol = 'AAPL';

    expect(symbol).toBe('AAPL');
  });
});
