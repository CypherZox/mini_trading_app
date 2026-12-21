import { unixMilliseconds } from '@/domain/time';
import { createLiveQuote, symbol } from '@test/fixtures/domain';
import { createLiveCandle } from '@test/fixtures/stream-bars';
import { createLiveQuotesHarness } from '@test/helpers/live-quotes';
import { settlePromises } from '@test/helpers/settle';

const AAPL = symbol('AAPL');
const MSFT = symbol('MSFT');
const quotes = (...data: readonly unknown[]) => ({ type: 'quotes', data });
const refusal = (code: string, ...symbols: readonly string[]) => ({
  type: 'error',
  code,
  message: 'Refused',
  symbols,
});

async function setUp() {
  const harness = createLiveQuotesHarness();
  const handle = harness.liveQuotes.acquire([AAPL, MSFT]);
  await harness.connect();
  return { ...harness, handle };
}

describe('createLiveQuotes', () => {
  it('subscribes, loads and shows the first price', async () => {
    const { store, deliver, subscriptions } = await setUp();
    expect(subscriptions()).toEqual([{ type: 'subscribe', symbols: ['AAPL', 'MSFT'] }]);
    expect(store.read(AAPL).status).toBe('loading');

    await deliver({ type: 'snapshot', data: [createLiveQuote()] });

    expect(store.read(AAPL)).toEqual({ status: 'success', quote: createLiveQuote(), error: null });
    expect(store.read(MSFT).status).toBe('loading');
  });

  it('keeps prices through a reconnect, and refuses an older snapshot', async () => {
    const { store, deliver, latest, timer, becomeReady, subscriptions } = await setUp();
    const newest = createLiveQuote({ asOf: unixMilliseconds(5000), price: 5 });
    await deliver(quotes(newest));

    latest().drop();
    expect(store.read(AAPL)).toMatchObject({ status: 'success', quote: newest });
    timer.advanceBy(1000);
    await becomeReady();
    expect(subscriptions()).toEqual([{ type: 'subscribe', symbols: ['AAPL', 'MSFT'] }]);

    await deliver({
      type: 'snapshot',
      data: [createLiveQuote({ asOf: unixMilliseconds(4000), price: 4 })],
    });
    expect(store.read(AAPL).quote).toEqual(newest);
  });

  it.each([
    ['symbol_unavailable', { type: 'unavailable', symbols: ['MSFT'] }],
    ['symbol_limit', refusal('symbol_limit', 'MSFT')],
    ['invalid_symbol', refusal('invalid_symbol', 'MSFT')],
  ])('limits %s to its symbol, until a price arrives', async (code, message) => {
    const { store, deliver } = await setUp();
    await deliver(message);
    expect(store.read(MSFT)).toMatchObject({ status: 'error', quote: null, error: { code } });
    expect(store.read(AAPL).status).toBe('loading');

    await deliver(quotes(createLiveQuote(), createLiveQuote({ symbol: MSFT })));
    expect(store.read(AAPL).status).toBe('success');
    expect(store.read(MSFT)).toMatchObject({ status: 'success', error: null });
  });

  it('does not let a waiting quote hide a later failure', async () => {
    const { store, latest, frames } = await setUp();
    latest().receive(quotes(createLiveQuote()));
    latest().receive({ type: 'unavailable', symbols: ['AAPL'] });
    frames.runFrame();
    expect(store.read(AAPL).status).toBe('error');
  });

  it('asks again for a refused symbol when another is released', async () => {
    const { deliver, handle, subscriptions } = await setUp();
    await deliver(refusal('symbol_limit', 'MSFT'));
    handle.update([MSFT]);
    await settlePromises();
    expect(subscriptions().slice(1)).toEqual([
      { type: 'unsubscribe', symbols: ['AAPL'] },
      { type: 'subscribe', symbols: ['MSFT'] },
    ]);
  });

  it('forgets released symbols, with their waiting quotes', async () => {
    const { store, latest, handle, frames, deliver } = await setUp();
    latest().receive(quotes(createLiveQuote()));
    handle.release();
    await settlePromises();
    expect(store.getState().quotes.size).toBe(0);
    expect(frames.pendingCount()).toBe(0);

    await deliver(quotes(createLiveQuote()));
    expect(store.getState().quotes.size).toBe(0);
  });

  it('cancels the waiting frame when suspended, and restores demand on return', async () => {
    const { connection, latest, frames, becomeReady, subscriptions } = await setUp();
    latest().receive(quotes(createLiveQuote()));
    connection.suspend();
    expect(frames.pendingCount()).toBe(0);

    connection.resume();
    await becomeReady();
    expect(subscriptions()).toEqual([{ type: 'subscribe', symbols: ['AAPL', 'MSFT'] }]);
  });

  it('listens only while started, and can be started again', async () => {
    const { liveQuotes, connection, latest, frames, store, becomeReady, subscriptions } =
      await setUp();
    latest().receive(quotes(createLiveQuote()));
    liveQuotes.stop();
    liveQuotes.stop();
    expect(frames.pendingCount()).toBe(0);
    latest().receive(quotes(createLiveQuote()));
    expect(frames.pendingCount()).toBe(0);
    expect(store.read(AAPL).status).toBe('loading');

    connection.stop();
    liveQuotes.start();
    liveQuotes.start();
    connection.start();
    await becomeReady();
    expect(subscriptions()).toHaveLength(1);
  });

  describe('scopes', () => {
    it('keeps the price of a released symbol while its scope is open, and drops it on close', async () => {
      const { liveQuotes, store, deliver, connect } = createLiveQuotesHarness();
      await connect();
      const scope = liveQuotes.openScope();
      const handle = scope.acquire([AAPL, MSFT]);
      await settlePromises();
      await deliver({ type: 'snapshot', data: [createLiveQuote()] });

      handle.update([MSFT]);
      await settlePromises();
      expect(store.read(AAPL)).toMatchObject({ status: 'success', quote: createLiveQuote() });

      handle.release();
      scope.close();
      await settlePromises();
      expect(store.getState().quotes.size).toBe(0);
    });

    it('shows the kept price while the symbol is asked for again, then refreshes it', async () => {
      const { liveQuotes, store, deliver, connect, subscriptions } = createLiveQuotesHarness();
      await connect();
      const scope = liveQuotes.openScope();
      const handle = scope.acquire([AAPL]);
      await settlePromises();
      await deliver(quotes(createLiveQuote({ price: 10 })));
      handle.update([]);
      await settlePromises();

      handle.update([AAPL]);
      await settlePromises();
      expect(store.read(AAPL)).toMatchObject({ status: 'success', quote: { price: 10 } });
      expect(subscriptions().map((message) => (message as { type: string }).type)).toEqual([
        'subscribe',
        'unsubscribe',
        'subscribe',
      ]);

      await deliver({
        type: 'snapshot',
        data: [createLiveQuote({ price: 11, asOf: unixMilliseconds(1797584409000) })],
      });
      expect(store.read(AAPL)).toMatchObject({ quote: { price: 11 } });
    });

    it('keeps a symbol until every scope that saw it is closed', async () => {
      const { liveQuotes, store, deliver, connect } = createLiveQuotesHarness();
      await connect();
      const first = liveQuotes.openScope();
      const second = liveQuotes.openScope();
      const firstHandle = first.acquire([AAPL]);
      const secondHandle = second.acquire([AAPL]);
      await settlePromises();
      await deliver(quotes(createLiveQuote()));

      firstHandle.release();
      first.close();
      await settlePromises();
      expect(store.read(AAPL).status).toBe('success');

      secondHandle.release();
      second.close();
      await settlePromises();
      expect(store.read(AAPL).status).toBe('idle');
    });

    it('opens again when it is asked after closing, as StrictMode does', async () => {
      const { liveQuotes, store, deliver, connect } = createLiveQuotesHarness();
      await connect();
      const scope = liveQuotes.openScope();
      scope.acquire([AAPL]).release();
      scope.close();
      const handle = scope.acquire([AAPL]);
      await settlePromises();
      await deliver(quotes(createLiveQuote()));
      handle.update([]);
      await settlePromises();
      expect(store.read(AAPL).status).toBe('success');
    });
  });
});

describe('a refused channel', () => {
  it.each(['quotes', 'bars'])('leaves the price usable when %s has no room', async (channel) => {
    const { store, deliver } = await setUp();
    await deliver(quotes(createLiveQuote()));
    await deliver({ ...refusal('symbol_limit', 'AAPL', 'MSFT'), channel });
    expect(store.read(AAPL)).toMatchObject({ status: 'success', error: null });
    expect(store.read(MSFT).status).toBe('loading');

    await deliver(quotes(createLiveQuote({ price: 400, asOf: unixMilliseconds(1797584409000) })));
    expect(store.read(AAPL)).toMatchObject({ quote: { price: 400 } });
  });

  it('is not asked for again when room is freed, only when the page asks again', async () => {
    const { liveQuotes, handle, deliver, subscriptions } = await setUp();
    const detail = liveQuotes.acquire([AAPL], ['prices', 'quotes', 'bars']);
    await settlePromises();
    await deliver({ ...refusal('symbol_limit', 'AAPL'), channel: 'bars' });
    handle.release();
    await settlePromises();
    expect(subscriptions().slice(2)).toEqual([{ type: 'unsubscribe', symbols: ['MSFT'] }]);

    detail.update([]);
    await settlePromises();
    detail.update([AAPL]);
    await settlePromises();
    expect(subscriptions().at(-1)).toMatchObject({ type: 'subscribe', channels: { length: 3 } });
  });

  it('does not disturb prices with candles', async () => {
    const { store, deliver } = await setUp();
    await deliver({ type: 'bars', data: [createLiveCandle()] });
    expect(store.read(AAPL).status).toBe('loading');
  });
});
