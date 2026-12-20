import { act } from '@testing-library/react-native';
import type { PropsWithChildren } from 'react';

import { unixMilliseconds } from '@/domain/time';
import {
  ConnectionStoreContext,
  LiveQuotesStoreContext,
  QuoteSubscriptionsContext,
} from '@/providers/streaming-contexts';
import { createConnectionStore } from '@/stores/connection/connection-store';
import { createLiveQuotesStore } from '@/stores/live-quotes/live-quotes-store';
import { createConnectionManager } from '@/streaming/connection/connection-manager';
import { createLiveQuotes } from '@/streaming/quotes/live-quotes';
import { createFakeSockets } from '@test/fakes/fake-sockets';
import { createManualFrames } from '@test/fakes/manual-frames';
import { createManualTimer } from '@test/fakes/manual-timer';
import { settlePromises } from '@test/helpers/settle';

/** The real live data services on a fake socket, with providers for hooks. */
export function createLiveQuotesHarness() {
  const sockets = createFakeSockets();
  const frames = createManualFrames();
  const timer = createManualTimer();
  const connectionStore = createConnectionStore();
  const store = createLiveQuotesStore();
  const getAccessGrant = async () => ({
    accessToken: 'token',
    renewAt: unixMilliseconds(870_000),
  });
  const connection = createConnectionManager({
    auth: { getAccessGrant, renewAccessGrant: getAccessGrant, onAccessTokenRenewed: () => () => {} },
    openSocket: sockets.openSocket,
    store: connectionStore,
    scheduleTimeout: timer.scheduleTimeout,
    now: timer.now,
    random: () => 1,
  });
  const liveQuotes = createLiveQuotes({
    connection,
    store,
    scheduleFrame: frames.scheduleFrame,
  });

  function wrapper({ children }: PropsWithChildren) {
    return (
      <ConnectionStoreContext value={connectionStore}>
        <LiveQuotesStoreContext value={store}>
          <QuoteSubscriptionsContext value={liveQuotes}>{children}</QuoteSubscriptionsContext>
        </LiveQuotesStoreContext>
      </ConnectionStoreContext>
    );
  }

  async function becomeReady() {
    await settlePromises();
    sockets.latest().open();
    sockets.latest().receive({ type: 'ready' });
    await settlePromises();
  }

  return {
    ...sockets,
    frames,
    timer,
    connection,
    connectionStore,
    store,
    liveQuotes,
    wrapper,
    becomeReady,
    /** The messages sent on the latest socket, without authentication. */
    subscriptions: () =>
      sockets
        .latest()
        .sent.filter((message) => (message as { type: string }).type !== 'auth'),
    async connect() {
      liveQuotes.start();
      connection.start();
      await becomeReady();
    },
    /** Delivers a message and runs the next frame, inside React's `act`. */
    deliver: (message: unknown) =>
      act(async () => {
        sockets.latest().receive(message);
        frames.runFrame();
      }),
  };
}
