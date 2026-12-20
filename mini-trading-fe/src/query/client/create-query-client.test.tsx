import { QueryObserver, useQuery } from '@tanstack/react-query';
import { act, renderHook, waitFor } from '@testing-library/react-native';

import { createQueryClient } from '@/query/client/create-query-client';
import { AppError } from '@/shared/errors/app-error';
import { createDeferred } from '@test/helpers/deferred';
import { createQueryWrapper, createTestQueryClient } from '@test/helpers/query';

const queryKey = ['items'];
const unavailable = (retryAfterMs: number | null) =>
  new AppError({ kind: 'http', status: 503, code: 'busy', message: 'Busy', retryAfterMs });
const badRequest = new AppError({ kind: 'http', status: 400, code: 'bad', message: 'Bad' });

describe('retries', () => {
  beforeEach(() => jest.useFakeTimers());
  afterEach(() => jest.useRealTimers());

  it('waits as long as the server asks before each of two retries', async () => {
    const queryClient = createQueryClient({ gcTimeMs: Infinity });
    const failure = unavailable(5000);
    const queryFn = jest.fn(() => Promise.reject(failure));
    const result = queryClient.fetchQuery({ queryKey, queryFn }).catch((error: unknown) => error);

    await jest.advanceTimersByTimeAsync(4999);
    expect(queryFn).toHaveBeenCalledTimes(1);
    await jest.advanceTimersByTimeAsync(1);
    expect(queryFn).toHaveBeenCalledTimes(2);
    await jest.advanceTimersByTimeAsync(5000);
    expect(queryFn).toHaveBeenCalledTimes(3);

    await expect(result).resolves.toBe(failure);
    await jest.advanceTimersByTimeAsync(60_000);
    expect(queryFn).toHaveBeenCalledTimes(3);
  });

  it('uses 1 and 2 seconds otherwise', async () => {
    const queryClient = createQueryClient({ gcTimeMs: Infinity });
    const queryFn = jest
      .fn<Promise<string>, []>()
      .mockRejectedValueOnce(unavailable(null))
      .mockRejectedValueOnce(unavailable(null))
      .mockResolvedValueOnce('items');
    const result = queryClient.fetchQuery({ queryKey, queryFn });

    await jest.advanceTimersByTimeAsync(1000);
    expect(queryFn).toHaveBeenCalledTimes(2);
    await jest.advanceTimersByTimeAsync(1999);
    expect(queryFn).toHaveBeenCalledTimes(2);
    await jest.advanceTimersByTimeAsync(1);

    await expect(result).resolves.toBe('items');
  });

  it('removes unused data after five minutes', async () => {
    const queryClient = createQueryClient();
    await queryClient.fetchQuery({ queryKey, queryFn: async () => 'items' });

    await jest.advanceTimersByTimeAsync(5 * 60_000 - 1);
    expect(queryClient.getQueryData(queryKey)).toBe('items');
    await jest.advanceTimersByTimeAsync(1);
    expect(queryClient.getQueryData(queryKey)).toBeUndefined();
  });

  it('fetches again only once data is 30 seconds old', async () => {
    const queryClient = createQueryClient({ gcTimeMs: Infinity });
    const queryFn = jest.fn(async () => 'items');
    const fetch = () => queryClient.fetchQuery({ queryKey, queryFn });

    await fetch();
    await jest.advanceTimersByTimeAsync(29_999);
    await fetch();
    expect(queryFn).toHaveBeenCalledTimes(1);

    await jest.advanceTimersByTimeAsync(1);
    await fetch();
    expect(queryFn).toHaveBeenCalledTimes(2);
  });
});

describe('failures that are not retried', () => {
  it('calls once for an invalid request', async () => {
    const queryFn = jest.fn(() => Promise.reject(badRequest));
    await expect(createTestQueryClient().fetchQuery({ queryKey, queryFn })).rejects.toBe(
      badRequest,
    );
    expect(queryFn).toHaveBeenCalledTimes(1);
  });

  it('calls once for a failed mutation', async () => {
    const queryClient = createTestQueryClient();
    const mutationFn = jest.fn(() => Promise.reject(unavailable(null)));
    const mutation = queryClient.getMutationCache().build(queryClient, { mutationFn });

    await expect(mutation.execute(undefined)).rejects.toBeInstanceOf(AppError);

    expect(mutationFn).toHaveBeenCalledTimes(1);
    queryClient.clear();
  });
});

describe('sharing', () => {
  it('makes one request for two hooks with the same key', async () => {
    const { wrapper } = createQueryWrapper();
    const queryFn = jest.fn(async () => 'items');

    const { result } = await renderHook(
      () => [useQuery({ queryKey, queryFn }), useQuery({ queryKey, queryFn })],
      { wrapper },
    );
    await waitFor(() => expect(result.current[0]?.isSuccess).toBe(true));

    expect(result.current.map((query) => query.data)).toEqual(['items', 'items']);
    expect(queryFn).toHaveBeenCalledTimes(1);
  });

  it('shares nothing between clients', async () => {
    const first = createTestQueryClient();
    const second = createTestQueryClient();

    await first.fetchQuery({ queryKey, queryFn: async () => 'items' });

    expect(second.getQueryData(queryKey)).toBeUndefined();
  });
});

describe('hook results', () => {
  it('keeps loaded data when fetching it again fails', async () => {
    const { wrapper } = createQueryWrapper();
    const queryFn = jest
      .fn<Promise<string>, []>()
      .mockResolvedValueOnce('items')
      .mockRejectedValueOnce(badRequest);
    const { result } = await renderHook(() => useQuery({ queryKey, queryFn }), { wrapper });
    await waitFor(() => expect(result.current.isSuccess).toBe(true));

    await act(async () => {
      await result.current.refetch();
    });

    await waitFor(() => expect(result.current.isRefetchError).toBe(true));
    expect(result.current.data).toBe('items');
    // Compiles only because AppError is registered as the error type.
    expect(result.current.error?.code).toBe('bad');
  });

  it('shows old data while fetching it again', async () => {
    const queryClient = createTestQueryClient();
    const refreshed = createDeferred<string>();
    queryClient.setQueryData(queryKey, 'old', { updatedAt: 1 });
    const { wrapper } = createQueryWrapper(queryClient);

    const { result } = await renderHook(
      () => useQuery({ queryKey, queryFn: () => refreshed.promise }),
      { wrapper },
    );
    expect(result.current).toMatchObject({ data: 'old', isFetching: true, isPending: false });

    await act(async () => refreshed.resolve('new'));
    await waitFor(() => expect(result.current.data).toBe('new'));
  });
});

describe('clean-up', () => {
  it('cancels a request only when its last consumer leaves', async () => {
    const queryClient = createTestQueryClient();
    let requestSignal: AbortSignal | undefined;
    const options = {
      queryKey,
      queryFn: ({ signal }: { signal: AbortSignal }) => {
        requestSignal = signal;
        return new Promise<string>(() => {});
      },
    };
    const leaveFirst = new QueryObserver(queryClient, options).subscribe(() => {});
    const leaveSecond = new QueryObserver(queryClient, options).subscribe(() => {});

    leaveFirst();
    expect(requestSignal?.aborted).toBe(false);
    leaveSecond();
    expect(requestSignal?.aborted).toBe(true);
  });

  it('leaves no data behind when cleared', async () => {
    const queryClient = createTestQueryClient();
    await queryClient.fetchQuery({ queryKey, queryFn: async () => 'items' });
    queryClient.clear();
    expect(queryClient.getQueryCache().getAll()).toEqual([]);
  });
});
