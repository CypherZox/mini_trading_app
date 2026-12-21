import { useEffect, useImperativeHandle } from 'react';
import { View } from 'react-native';

import type { StockChartDomProps } from '@/components/chart/stock-chart-dom';
import type { ChartBatch } from '@/domain/chart/chart-batch';
import type { ChartPoint } from '@/domain/chart/chart-point';

/**
 * Stands in for the web page that holds the chart. Use it with
 * `jest.mock('@/components/chart/stock-chart-dom', () => jest.requireActual('@test/fakes/fake-chart-dom'))`.
 * Everything that crosses to the page is copied through JSON, as Expo does.
 */
export const chartDom = {
  batches: [] as ChartBatch[],
  props: null as StockChartDomProps | null,
  renders: 0,
  reset() {
    this.batches = [];
    this.props = null;
    this.renders = 0;
  },
  /** The candles on the chart after every batch so far. */
  points(): readonly ChartPoint[] {
    let datasetId = '';
    let points = new Map<number, ChartPoint>();
    for (const batch of this.batches) {
      if (batch.kind === 'replace') {
        datasetId = batch.datasetId;
        points = new Map(batch.points.map((item) => [item.time, item]));
      } else if (batch.datasetId === datasetId) {
        for (const { kind, point } of batch.operations) {
          const last = [...points.keys()].at(-1) ?? -Infinity;
          const isValid = kind === 'updateLast' ? point.time >= last : points.has(point.time);
          if (!isValid) throw new Error(`Lightweight Charts would refuse ${kind} ${point.time}`);
          points.set(point.time, point);
        }
      }
    }
    return [...points.values()];
  },
  replaces: () => chartDom.batches.filter(({ kind }) => kind === 'replace').length,
};

export default function FakeChartDom(props: StockChartDomProps) {
  const { ref } = props;
  useEffect(() => {
    chartDom.renders += 1;
    chartDom.props = props;
  });
  useImperativeHandle(
    ref,
    () => ({
      apply: (batch) => {
        chartDom.batches.push(JSON.parse(JSON.stringify(batch)) as ChartBatch);
      },
    }),
    [],
  );
  return <View testID="chart-dom" />;
}
