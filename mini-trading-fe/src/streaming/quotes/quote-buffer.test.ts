import { unixMilliseconds } from '@/domain/time';
import type { LiveQuote } from '@/domain/quotes/live-quote';
import type { InstrumentSymbol } from '@/domain/symbols/normalize-symbol';
import { createQuoteBuffer } from '@/streaming/quotes/quote-buffer';
import { createManualFrames } from '@test/fakes/manual-frames';
import { createLiveQuote, symbol } from '@test/fixtures/domain';

const AAPL = symbol('AAPL');
const MSFT = symbol('MSFT');
const at = (asOf: number, overrides: Partial<LiveQuote> = {}) =>
  createLiveQuote({ asOf: unixMilliseconds(asOf), ...overrides });

function setUp() {
  const frames = createManualFrames();
  const wanted = new Set<InstrumentSymbol>([AAPL, MSFT]);
  const stored = new Map<InstrumentSymbol, LiveQuote>();
  const commit = jest.fn((quotes: readonly LiveQuote[]) => {
    for (const quote of quotes) stored.set(quote.symbol, quote);
  });
  const buffer = createQuoteBuffer({
    scheduleFrame: frames.scheduleFrame,
    isWanted: (item) => wanted.has(item),
    readStored: (item) => stored.get(item) ?? null,
    commit,
  });
  return { ...frames, wanted, stored, commit, buffer };
}

describe('createQuoteBuffer', () => {
  it('stores only the newest of 100 quotes, in one frame', () => {
    const { buffer, commit, runFrame, pendingCount } = setUp();
    for (let time = 1; time <= 100; time += 1) buffer.add([at(time)]);
    expect(commit).not.toHaveBeenCalled();
    expect(pendingCount()).toBe(1);

    runFrame();

    expect(commit.mock.calls).toEqual([[[at(100)]]]);
    expect(pendingCount()).toBe(0);
  });

  it('stores all changed symbols together', () => {
    const { buffer, commit, runFrame } = setUp();
    buffer.add([at(1)]);
    buffer.add([at(1, { symbol: MSFT })]);
    runFrame();
    expect(commit.mock.calls).toEqual([[[at(1), at(1, { symbol: MSFT })]]]);
  });

  it('refuses a quote older than the waiting one or the stored one', () => {
    const { buffer, commit, runFrame, pendingCount } = setUp();
    buffer.add([at(5)]);
    buffer.add([at(4)]);
    runFrame();
    expect(commit.mock.calls).toEqual([[[at(5)]]]);

    buffer.add([at(4)]);
    expect(pendingCount()).toBe(0);
  });

  it('prefers the later arrival when times are equal', () => {
    const { buffer, stored, runFrame } = setUp();
    buffer.add([at(5, { bid: 1 })]);
    buffer.add([at(5, { bid: 2 })]);
    runFrame();
    expect(stored.get(AAPL)?.bid).toBe(2);
    buffer.add([at(5, { bid: 3 })]);
    runFrame();
    expect(stored.get(AAPL)?.bid).toBe(3);
  });

  it('ignores symbols that are not wanted', () => {
    const { buffer, wanted, pendingCount } = setUp();
    wanted.delete(AAPL);
    buffer.add([at(1)]);
    expect(pendingCount()).toBe(0);
  });

  it('leaves quotes that arrive while storing for the next frame', () => {
    const { buffer, commit, runFrame, pendingCount } = setUp();
    commit.mockImplementationOnce(() => buffer.add([at(2)]));
    buffer.add([at(1)]);
    runFrame();
    expect(commit).toHaveBeenCalledTimes(1);
    expect(pendingCount()).toBe(1);
    runFrame();
    expect(commit).toHaveBeenLastCalledWith([at(2)]);
  });

  it('forgets removed symbols, and stores nothing when none are left', () => {
    const { buffer, commit, runFrame, pendingCount } = setUp();
    buffer.add([at(1), at(1, { symbol: MSFT })]);
    buffer.remove([AAPL]);
    runFrame();
    expect(commit.mock.calls).toEqual([[[at(1, { symbol: MSFT })]]]);

    buffer.add([at(2)]);
    buffer.remove([AAPL]);
    expect(pendingCount()).toBe(0);
  });

  it('cancels the waiting frame when cleared, and works afterwards', () => {
    const { buffer, commit, runFrame, pendingCount } = setUp();
    buffer.add([at(1)]);
    buffer.clear();
    expect(pendingCount()).toBe(0);
    buffer.add([at(2)]);
    runFrame();
    expect(commit.mock.calls).toEqual([[[at(2)]]]);
  });
});
