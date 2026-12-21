import { act, render, renderHook, waitFor } from '@testing-library/react-native';
import { StrictMode, type PropsWithChildren } from 'react';

import { useInstruments } from '@/hooks/instruments/use-instruments';
import { useSessionStatus } from '@/hooks/session/use-session-status';
import { useConnectionStatus } from '@/hooks/streaming/use-connection-status';
import { useQuoteSubscriptions } from '@/hooks/streaming/use-quote-subscriptions';
import { ApplicationProvider } from '@/providers/application-provider';
import { symbol } from '@test/fixtures/domain';
import { createTestApplication } from '@test/helpers/application';
import { settlePromises } from '@test/helpers/settle';

const VISIBLE = [symbol('AAPL')];

function useEverything() {
  useQuoteSubscriptions(VISIBLE, true);
  return {
    session: useSessionStatus(),
    connection: useConnectionStatus(),
    instruments: useInstruments(),
  };
}

describe('ApplicationProvider', () => {
  it('does nothing while the services are created', async () => {
    const app = createTestApplication();
    app.createRuntime();
    await settlePromises();
    expect(app.backend.requests).toEqual([]);
    expect(app.storageReads()).toBe(0);
    expect(app.leftovers()).toEqual({ sockets: 0, listeners: 0, timers: 0, frames: 0 });
  });

  it('IT-017: keeps one of everything under StrictMode, and nothing after unmounting', async () => {
    const app = createTestApplication();
    const wrapper = ({ children }: PropsWithChildren) => (
      <StrictMode>
        <app.wrapper>{children}</app.wrapper>
      </StrictMode>
    );
    for (const mount of [1, 2]) {
      const { result, unmount } = await renderHook(useEverything, { wrapper });
      await waitFor(() => expect(result.current.instruments.isSuccess).toBe(true));
      await app.becomeReady();
      expect(result.current.connection.status).toBe('ready');
      expect(app.sockets.openCount()).toBe(1);
      expect(app.appState.listenerCount()).toBe(1);
      expect(app.subscriptions()).toEqual([{ type: 'subscribe', symbols: ['AAPL'] }]);
      expect(app.backend.count('POST /v1/auth/guest')).toBe(1);

      app.sockets.latest().receive({ type: 'quotes', data: [] });
      await unmount();
      await act(settlePromises);
      expect(app.leftovers()).toEqual({ sockets: 0, listeners: 0, timers: 0, frames: 0 });
      expect(mount).toBe(app.sockets.sockets.length);
    }
  });

  it('keeps the same services when it renders again', async () => {
    const app = createTestApplication();
    const createRuntime = jest.fn(app.createRuntime);
    // A new function each time, as an inline one in a layout would be.
    const tree = () => (
      <ApplicationProvider createRuntime={() => createRuntime()}>{null}</ApplicationProvider>
    );
    const { rerender } = await render(tree());
    await rerender(tree());
    expect(createRuntime).toHaveBeenCalledTimes(1);
  });

  it('IT-018: shares nothing between two providers', async () => {
    const [first, second] = [createTestApplication(), createTestApplication()];
    second.backend.reply('GET /v1/instruments', 403, {
      error: { code: 'forbidden', message: 'No', requestId: 'R' },
    });
    const one = await renderHook(useEverything, { wrapper: first.wrapper });
    const two = await renderHook(useEverything, { wrapper: second.wrapper });
    await waitFor(() => expect(one.result.current.instruments.isSuccess).toBe(true));
    await waitFor(() => expect(two.result.current.instruments.isError).toBe(true));
    await first.becomeReady();

    expect(one.result.current.connection.status).toBe('ready');
    expect(two.result.current.connection.status).toBe('connecting');
    await one.unmount();
    expect(second.sockets.openCount()).toBe(1);
  });

  it('gives hooks no way to reach a token', async () => {
    const app = createTestApplication();
    const runtime = app.createRuntime();
    expect(Object.keys(runtime.session).sort()).toEqual(['getStatus', 'subscribe']);
    expect(Object.keys(runtime.subscriptions).sort()).toEqual(['acquire', 'openScope']);
  });
});

describe('useSessionStatus', () => {
  it('follows the session', async () => {
    const app = createTestApplication();
    const seen: string[] = [];
    const { result } = await renderHook(
      () => {
        const status = useSessionStatus();
        seen.push(status.state);
        return status;
      },
      { wrapper: app.wrapper },
    );
    await waitFor(() => expect(result.current).toEqual({ state: 'success' }));
    expect([...new Set(seen)]).toEqual(['idle', 'loading', 'success']);
  });

  it('names the missing provider', async () => {
    const logged = jest.spyOn(console, 'error').mockImplementation(() => {});
    await expect((async () => renderHook(useSessionStatus))()).rejects.toThrow(
      'useSessionStatus must be used inside ApplicationProvider',
    );
    logged.mockRestore();
  });
});
