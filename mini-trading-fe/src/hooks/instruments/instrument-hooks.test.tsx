import { QueryClientProvider } from '@tanstack/react-query';
import { act, renderHook, waitFor } from '@testing-library/react-native';
import type { PropsWithChildren } from 'react';

import { createInstrumentsApi } from '@/api/instruments/instruments-api';
import { useInstrument } from '@/hooks/instruments/use-instrument';
import { useInstrumentSymbols } from '@/hooks/instruments/use-instrument-symbols';
import { useInstruments } from '@/hooks/instruments/use-instruments';
import { FeatureApiContext } from '@/providers/feature-api-context';
import { queryKeys } from '@/query/client/query-keys';
import { jsonResponse, untilAborted, type FakeReply } from '@test/fakes/fake-fetch';
import { errorResponses, instrumentsResponse } from '@test/fixtures/api-responses';
import { symbol } from '@test/fixtures/domain';
import { createTestApiClient } from '@test/helpers/api-client';
import { createQueryWrapper, createTestQueryClient } from '@test/helpers/query';

const [watched, active] = instrumentsResponse.items;
const success = jsonResponse(200, instrumentsResponse);
const busy = jsonResponse(503, errorResponses.marketDataBusy);

function setUp(...replies: readonly FakeReply[]) {
  const { client, calls } = createTestApiClient(...replies);
  const featureApi = { instruments: createInstrumentsApi({ client }) };
  const queryClient = createTestQueryClient();
  function wrapper({ children }: PropsWithChildren) {
    return (
      <QueryClientProvider client={queryClient}>
        <FeatureApiContext value={featureApi}>{children}</FeatureApiContext>
      </QueryClientProvider>
    );
  }
  const refetch = () =>
    act(() => queryClient.refetchQueries({ queryKey: queryKeys.instruments() }));
  return { wrapper, calls, refetch };
}

describe('useInstruments', () => {
  it('goes from loading to the complete list', async () => {
    let answer = () => {};
    const { wrapper } = setUp(
      () =>
        new Promise((resolve) => {
          answer = () => resolve(success);
        }),
    );
    const { result } = await renderHook(() => useInstruments(), { wrapper });
    expect(result.current).toMatchObject({ isPending: true, data: undefined });

    await act(async () => answer());

    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(result.current.data).toEqual(instrumentsResponse);
  });

  it('shows the error after two retries, and recovers when asked again', async () => {
    const { wrapper, calls } = setUp(busy, busy, busy, success);
    const { result } = await renderHook(() => useInstruments(), { wrapper });

    await waitFor(() => expect(result.current.isError).toBe(true));
    expect(result.current.error?.code).toBe('market_data_busy');
    expect(calls).toHaveLength(3);

    await act(async () => {
      await result.current.refetch();
    });
    await waitFor(() => expect(result.current.data).toEqual(instrumentsResponse));
  });
});

describe('leaving', () => {
  it('cancels the request when its last consumer unmounts', async () => {
    const { wrapper, calls } = setUp(({ signal }) => untilAborted(signal));
    const { unmount } = await renderHook(() => useInstruments(), { wrapper });
    await waitFor(() => expect(calls).toHaveLength(1));

    await unmount();

    expect(calls[0]?.init.signal.aborted).toBe(true);
  });
});

describe('selective hooks', () => {
  it('share one request', async () => {
    const { wrapper, calls } = setUp(success);

    const { result } = await renderHook(
      () => ({
        list: useInstruments().data,
        symbols: useInstrumentSymbols().data,
        present: useInstrument(symbol('NVDA')).data,
        absent: useInstrument(symbol('TSLA')).data,
      }),
      { wrapper },
    );
    expect(result.current.absent).toBeUndefined();

    await waitFor(() => expect(result.current.list).toBeDefined());
    expect(result.current).toEqual({
      list: instrumentsResponse,
      symbols: ['BRK.B', 'NVDA'],
      present: active,
      absent: null,
    });
    expect(calls).toHaveLength(1);
  });

  it('render again only when their own part changes', async () => {
    const updated = { ...active, mostActive: { rank: 2, volume: 5, tradeCount: 5 } };
    const { wrapper, refetch } = setUp(
      success,
      jsonResponse(200, { ...instrumentsResponse, mostActiveAsOf: 5, items: [watched, updated] }),
    );
    const renders = { symbols: 0, watched: 0 };
    const symbols = await renderHook(
      () => {
        renders.symbols += 1;
        return useInstrumentSymbols().data;
      },
      { wrapper },
    );
    const unrelated = await renderHook(
      () => {
        renders.watched += 1;
        return useInstrument(symbol('BRK.B')).data;
      },
      { wrapper },
    );
    const changed = await renderHook(() => useInstrument(symbol('NVDA')).data, { wrapper });
    await waitFor(() => expect(changed.result.current).toEqual(active));
    const rendersBefore = { ...renders };

    await refetch();

    await waitFor(() => expect(changed.result.current).toEqual(updated));
    expect(renders).toEqual(rendersBefore);
    expect(symbols.result.current).toEqual(['BRK.B', 'NVDA']);
    expect(unrelated.result.current).toEqual(watched);
  });

  it('follow a changed symbol without another request', async () => {
    const { wrapper, calls } = setUp(success);
    const { result, rerender } = await renderHook(
      ({ raw }: { raw: string }) => useInstrument(symbol(raw)).data,
      { wrapper, initialProps: { raw: 'NVDA' } },
    );
    await waitFor(() => expect(result.current).toEqual(active));

    await rerender({ raw: 'BRK.B' });

    expect(result.current).toEqual(watched);
    expect(calls).toHaveLength(1);
  });
});

describe('outside the provider', () => {
  it.each([
    ['useInstruments', () => useInstruments()],
    ['useInstrumentSymbols', () => useInstrumentSymbols()],
    ['useInstrument', () => useInstrument(symbol('AAPL'))],
  ])('%s names the missing provider', async (name, useHook: () => unknown) => {
    const logged = jest.spyOn(console, 'error').mockImplementation(() => {});
    await expect(
      (async () => renderHook(useHook, { wrapper: createQueryWrapper().wrapper }))(),
    ).rejects.toThrow(`${name} must be used inside ApplicationProvider`);
    logged.mockRestore();
  });
});
