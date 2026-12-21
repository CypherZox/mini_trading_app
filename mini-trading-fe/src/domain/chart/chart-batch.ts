import type { ChartPoint } from '@/domain/chart/chart-point';

/** `updateLast` changes the newest candle or adds one after it. */
export type ChartOperation = {
  readonly kind: 'updateLast' | 'updateHistorical';
  readonly point: ChartPoint;
};

/** Everything that changes on the chart in one frame. */
export type ChartBatch =
  | {
      readonly kind: 'replace';
      /** New for every dataset, so that an update for an earlier one can be recognized. */
      readonly datasetId: string;
      /** The same symbol and period keep their position and zoom. */
      readonly selection: string;
      /** Intraday times are shown as New York time, others as the backend's dates. */
      readonly isIntraday: boolean;
      /** Oldest first, one per time. */
      readonly points: readonly ChartPoint[];
    }
  | {
      readonly kind: 'update';
      readonly datasetId: string;
      /** Oldest first. */
      readonly operations: readonly ChartOperation[];
    };
