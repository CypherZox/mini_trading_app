import type { Brand } from '@/domain/brand';

export type UnixSeconds = Brand<number, 'UnixSeconds'>;
export type UnixMilliseconds = Brand<number, 'UnixMilliseconds'>;

/** Labels a number already in seconds. It doesn't convert. */
export const unixSeconds = (value: number) => value as UnixSeconds;

/** Labels a number already in milliseconds. It doesn't convert. */
export const unixMilliseconds = (value: number) => value as UnixMilliseconds;
