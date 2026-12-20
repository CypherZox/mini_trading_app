import type { UnixMilliseconds } from '@/domain/time';

export type Clock = () => UnixMilliseconds;
