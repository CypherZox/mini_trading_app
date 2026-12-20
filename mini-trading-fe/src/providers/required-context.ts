import { use, type Context } from 'react';

/** For hooks in src/hooks only. `hookName` is the public hook named in the error. */
export function useRequiredContext<T>(context: Context<T | null>, hookName: string): T {
  const value = use(context);
  if (value === null) throw new Error(`${hookName} must be used inside ApplicationProvider`);
  return value;
}
