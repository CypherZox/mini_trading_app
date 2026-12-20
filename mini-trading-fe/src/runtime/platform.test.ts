import { createPlatform } from '@/runtime/platform';

describe('createPlatform', () => {
  afterEach(() => jest.useRealTimers());

  it('schedules and cancels timers', () => {
    jest.useFakeTimers();
    const { scheduleTimeout } = createPlatform();
    const [kept, cancelled] = [jest.fn(), jest.fn()];
    scheduleTimeout(kept, 1000);
    scheduleTimeout(cancelled, 1000)();
    jest.advanceTimersByTime(1000);
    expect(kept).toHaveBeenCalledTimes(1);
    expect(cancelled).not.toHaveBeenCalled();
  });

  it('schedules and cancels frames', () => {
    jest.useFakeTimers();
    const { scheduleFrame } = createPlatform();
    const [kept, cancelled] = [jest.fn(), jest.fn()];
    scheduleFrame(kept);
    scheduleFrame(cancelled)();
    jest.advanceTimersByTime(100);
    expect(kept).toHaveBeenCalledTimes(1);
    expect(cancelled).not.toHaveBeenCalled();
  });

  it('reads the time in milliseconds', () => {
    jest.useFakeTimers({ now: 1797584400000 });
    expect(createPlatform().now()).toBe(1797584400000);
  });

  it('uses the global fetch and WebSocket only when called', async () => {
    const { fetch, createSocket } = createPlatform();
    const init = { method: 'GET', headers: {}, signal: new AbortController().signal } as const;
    await expect((async () => fetch('https://api.test', init))()).rejects.toThrow('fake fetch');
    expect(() => createSocket('wss://api.test')).toThrow('fake WebSocket');
  });
});
