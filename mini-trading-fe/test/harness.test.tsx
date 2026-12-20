import { act, renderHook } from '@testing-library/react-native';
import { createContext, useContext, useState, type PropsWithChildren } from 'react';

interface Counter {
  readonly count: number;
  readonly increment: () => void;
}

const CounterContext = createContext<Counter | null>(null);

function CounterProvider({ children }: PropsWithChildren) {
  const [count, setCount] = useState(0);
  const increment = () => setCount((current) => current + 1);
  return <CounterContext value={{ count, increment }}>{children}</CounterContext>;
}

function useCounter(): Counter {
  const counter = useContext(CounterContext);
  if (counter === null) throw new Error('useCounter must be used inside CounterProvider');
  return counter;
}

describe('headless hooks', () => {
  it('reads from a provider wrapper and reacts to updates', async () => {
    const { result } = await renderHook(() => useCounter(), { wrapper: CounterProvider });
    expect(result.current.count).toBe(0);

    await act(() => result.current.increment());

    expect(result.current.count).toBe(1);
  });
});

describe('network access', () => {
  it('blocks the global fetch', () => {
    expect(() => fetch('https://blocked.invalid')).toThrow(
      'Real network access is blocked in tests',
    );
  });

  it('blocks the global WebSocket', () => {
    expect(() => new WebSocket('wss://blocked.invalid')).toThrow(
      'Real network access is blocked in tests',
    );
  });
});

describe('type checking', () => {
  it('treats an array element as possibly undefined', () => {
    const symbols: string[] = [];
    // @ts-expect-error Fails the type check if noUncheckedIndexedAccess is ever turned off.
    const first: string = symbols[0];

    expect(first).toBeUndefined();
  });
});
