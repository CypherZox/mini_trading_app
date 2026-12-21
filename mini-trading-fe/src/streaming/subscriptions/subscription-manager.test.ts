import type { InstrumentSymbol } from '@/domain/symbols/normalize-symbol';
import type { SubscriptionMessage } from '@/streaming/protocol/messages';
import { createSubscriptionManager } from '@/streaming/subscriptions/subscription-manager';
import { symbol } from '@test/fixtures/domain';

const AAPL = symbol('AAPL');
const MSFT = symbol('MSFT');
const NVDA = symbol('NVDA');
const settle = () => Promise.resolve();

function setUp({ isReady = true } = {}) {
  const sent: string[] = [];
  const messages: SubscriptionMessage[] = [];
  const demand: string[] = [];
  const show = (sign: string, symbols: readonly InstrumentSymbol[]) =>
    symbols.length > 0 ? [`${sign}${symbols.join(',')}`] : [];
  const manager = createSubscriptionManager({
    send(message) {
      messages.push(message);
      sent.push(...show(message.type === 'subscribe' ? '+' : '-', message.symbols));
    },
    onDemandChange({ added, removed }) {
      demand.push(...show('-', removed), ...show('+', added));
    },
  });
  if (isReady) manager.onReady();
  const take = (list: string[]) => list.splice(0);
  return { manager, messages, takeSent: () => take(sent), takeDemand: () => take(demand) };
}

describe('demand', () => {
  it('subscribes once for two consumers, until the last one leaves', async () => {
    const { manager, takeSent, takeDemand } = setUp();
    const first = manager.acquire([AAPL, MSFT, AAPL]);
    const second = manager.acquire([AAPL]);
    await settle();
    expect(takeSent()).toEqual(['+AAPL,MSFT']);

    first.release();
    await settle();
    expect(takeSent()).toEqual(['-MSFT']);

    second.release();
    second.release();
    await settle();
    expect(takeSent()).toEqual(['-AAPL']);
    expect(takeDemand()).toEqual(['+AAPL,MSFT', '-MSFT', '-AAPL']);
  });

  it('sends only the difference, removals first', async () => {
    const { manager, takeSent } = setUp();
    const handle = manager.acquire([AAPL, MSFT]);
    await settle();
    takeSent();

    handle.update([MSFT, NVDA]);
    await settle();
    expect(takeSent()).toEqual(['-AAPL', '+NVDA']);

    handle.update([NVDA, MSFT]);
    await settle();
    expect(takeSent()).toEqual([]);
  });

  it('sends nothing when a symbol moves between consumers', async () => {
    const { manager, takeSent, takeDemand } = setUp();
    const leaving = manager.acquire([AAPL]);
    await settle();
    takeSent();
    takeDemand();

    leaving.release();
    manager.acquire([AAPL]);
    await settle();

    expect(takeSent()).toEqual([]);
    expect(takeDemand()).toEqual([]);
  });

  it('ignores an update after release', async () => {
    const { manager, takeSent } = setUp();
    const handle = manager.acquire([]);
    handle.release();
    handle.update([AAPL]);
    await settle();
    expect(takeSent()).toEqual([]);
  });

  it('splits large changes into messages of at most 30 symbols', async () => {
    const { manager, messages } = setUp();
    const handle = manager.acquire(Array.from({ length: 65 }, (_, index) => symbol(`S${index}`)));
    await settle();
    expect(messages.map(({ type, symbols }) => [type, symbols.length])).toEqual([
      ['subscribe', 30],
      ['subscribe', 30],
      ['subscribe', 5],
    ]);
    messages.length = 0;
    handle.release();
    await settle();
    expect(messages.map(({ symbols }) => symbols.length)).toEqual([30, 30, 5]);
  });
});

describe('connection', () => {
  it('waits until ready, and reports demand at once', async () => {
    const { manager, takeSent, takeDemand } = setUp({ isReady: false });
    manager.acquire([AAPL]);
    await settle();
    expect(takeSent()).toEqual([]);
    expect(takeDemand()).toEqual(['+AAPL']);

    manager.onReady();
    expect(takeSent()).toEqual(['+AAPL']);
  });

  it('restores only what is wanted after a reconnect', async () => {
    const { manager, takeSent, takeDemand } = setUp();
    const handle = manager.acquire([AAPL, MSFT]);
    await settle();
    manager.onDisconnected();
    takeSent();
    takeDemand();
    handle.update([MSFT, NVDA]);
    await settle();
    expect(takeSent()).toEqual([]);
    expect(takeDemand()).toEqual(['-AAPL', '+NVDA']);

    manager.onReady();
    await settle();
    expect(takeSent()).toEqual(['+MSFT,NVDA']);
    expect(takeDemand()).toEqual([]);
  });
});

describe('refused symbols', () => {
  async function setUpRefused() {
    const harness = setUp();
    const accepted = harness.manager.acquire([AAPL]);
    const refused = harness.manager.acquire([MSFT, NVDA]);
    await settle();
    harness.manager.onRefused([MSFT, NVDA]);
    await settle();
    expect(harness.takeSent()).toEqual(['+AAPL,MSFT,NVDA']);
    return { ...harness, accepted, refused };
  }

  it('are requested again once after an accepted symbol is released', async () => {
    const { manager, accepted, takeSent } = await setUpRefused();
    accepted.release();
    await settle();
    expect(takeSent()).toEqual(['-AAPL', '+MSFT,NVDA']);

    manager.onRefused([NVDA]);
    await settle();
    expect(takeSent()).toEqual([]);
  });

  it('are not requested when only refused symbols are released or others are added', async () => {
    const { manager, refused, takeSent } = await setUpRefused();
    refused.update([NVDA]);
    await settle();
    expect(takeSent()).toEqual(['-MSFT']);
    manager.acquire([symbol('TSLA')]);
    await settle();
    expect(takeSent()).toEqual(['+TSLA']);
  });

  it('are requested again after a reconnect', async () => {
    const { manager, takeSent } = await setUpRefused();
    manager.onDisconnected();
    manager.onReady();
    await settle();
    expect(takeSent()).toEqual(['+AAPL,MSFT,NVDA']);
  });

  it('are forgotten once nobody wants them', async () => {
    const { accepted, refused, takeSent } = await setUpRefused();
    refused.release();
    await settle();
    takeSent();
    accepted.release();
    await settle();
    expect(takeSent()).toEqual(['-AAPL']);
  });
});

describe('channels', () => {
  const DETAIL = ['prices', 'quotes', 'bars'] as const;

  it('asks for every channel of one symbol in one message, and releases them', async () => {
    const { manager, messages } = setUp();
    const detail = manager.acquire([AAPL], DETAIL);
    await settle();
    detail.release();
    await settle();
    expect(messages).toEqual([
      { type: 'subscribe', symbols: ['AAPL'], channels: ['prices', 'quotes', 'bars'] },
      { type: 'unsubscribe', symbols: ['AAPL'], channels: ['prices', 'quotes', 'bars'] },
    ]);
  });

  it('leaves the channel out for prices only, as list rows need', async () => {
    const { manager, messages } = setUp();
    manager.acquire([AAPL]);
    await settle();
    expect(messages).toEqual([{ type: 'subscribe', symbols: ['AAPL'] }]);
  });

  it('adds and removes only what a list row does not already hold', async () => {
    const { manager, messages, takeDemand } = setUp();
    manager.acquire([AAPL, MSFT]);
    await settle();
    messages.length = 0;
    takeDemand();

    const detail = manager.acquire([AAPL], DETAIL);
    await settle();
    detail.release();
    await settle();
    expect(messages).toEqual([
      { type: 'subscribe', symbols: ['AAPL'], channels: ['quotes', 'bars'] },
      { type: 'unsubscribe', symbols: ['AAPL'], channels: ['quotes', 'bars'] },
    ]);
    // The price of the symbol was wanted all along.
    expect(takeDemand()).toEqual([]);
  });

  it('keeps the list prices when the list leaves and the detail page stays', async () => {
    const { manager, messages } = setUp();
    const list = manager.acquire([AAPL, MSFT]);
    manager.acquire([AAPL], DETAIL);
    await settle();
    messages.length = 0;
    list.release();
    await settle();
    expect(messages).toEqual([{ type: 'unsubscribe', symbols: ['MSFT'] }]);
  });

  it('moves to another symbol, releasing the old one first', async () => {
    const { manager, messages } = setUp();
    const detail = manager.acquire([AAPL], DETAIL);
    await settle();
    messages.length = 0;
    detail.update([NVDA]);
    await settle();
    expect(messages.map(({ type, symbols }) => [type, symbols])).toEqual([
      ['unsubscribe', ['AAPL']],
      ['subscribe', ['NVDA']],
    ]);
  });

  it('restores every channel after a reconnect', async () => {
    const { manager, messages } = setUp();
    manager.acquire([MSFT]);
    manager.acquire([AAPL], DETAIL);
    await settle();
    messages.length = 0;
    manager.onDisconnected();
    manager.onReady();
    expect(messages).toEqual([
      { type: 'subscribe', symbols: ['MSFT'] },
      { type: 'subscribe', symbols: ['AAPL'], channels: ['prices', 'quotes', 'bars'] },
    ]);
  });

  it('asks again only when the page releases its channels and wants them again', async () => {
    const { manager, messages } = setUp();
    const list = manager.acquire([MSFT]);
    const detail = manager.acquire([AAPL], DETAIL);
    await settle();
    messages.length = 0;
    list.release();
    await settle();
    expect(messages).toEqual([{ type: 'unsubscribe', symbols: ['MSFT'] }]);

    messages.length = 0;
    detail.update([]);
    await settle();
    detail.update([AAPL]);
    await settle();
    expect(messages).toEqual([
      { type: 'unsubscribe', symbols: ['AAPL'], channels: ['prices', 'quotes', 'bars'] },
      { type: 'subscribe', symbols: ['AAPL'], channels: ['prices', 'quotes', 'bars'] },
    ]);
  });
});
