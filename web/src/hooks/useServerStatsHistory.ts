import { useCallback, useEffect, useMemo, useState } from 'react';

import type { ServerStatsSample } from '../types';

export type ChartRange = '1m' | '5m' | '30m' | '1h' | '4h';

export interface StatSnapshot {
  ts: number;
  cpu: number;
  ramMb: number;
}

export const RANGE_TO_MS: Record<ChartRange, number> = {
  '1m': 60 * 1000,
  '5m': 5 * 60 * 1000,
  '30m': 30 * 60 * 1000,
  '1h': 60 * 60 * 1000,
  '4h': 4 * 60 * 60 * 1000,
};

const MAX_HISTORY_WINDOW_MS = RANGE_TO_MS['4h'];

interface UseServerStatsHistoryOptions {
  preloadedHistory: ServerStatsSample[];
  isRunning: boolean;
  cpu: number;
  ramBytes: number;
  serverRamMb?: number;
}

export const useServerStatsHistory = ({
  preloadedHistory,
  isRunning,
  cpu,
  ramBytes,
  serverRamMb,
}: UseServerStatsHistoryOptions) => {
  const [chartRange, setChartRange] = useState<ChartRange>('1m');
  const [statsHistory, setStatsHistory] = useState<StatSnapshot[]>([]);

  useEffect(() => {
    if (!preloadedHistory.length) return;

    const seeded: StatSnapshot[] = preloadedHistory
      .map((sample) => {
        const ts = Date.parse(sample.timestamp);
        if (!Number.isFinite(ts)) return null;
        return {
          ts,
          cpu: sample.cpu_percent,
          ramMb: sample.memory_bytes / 1024 / 1024,
        };
      })
      .filter((item): item is StatSnapshot => item !== null)
      .sort((a, b) => a.ts - b.ts);

    if (!seeded.length) return;

    const seedTimer = window.setTimeout(() => {
      setStatsHistory((prev) => {
        const merged = new Map<number, StatSnapshot>();
        for (const item of seeded) {
          merged.set(item.ts, item);
        }
        for (const item of prev) {
          merged.set(item.ts, item);
        }
        const sorted = Array.from(merged.values()).sort((a, b) => a.ts - b.ts);
        const latestTs = sorted[sorted.length - 1]?.ts ?? Date.now();
        const cutoff = latestTs - MAX_HISTORY_WINDOW_MS;
        return sorted.filter((item) => item.ts >= cutoff);
      });
    }, 0);

    return () => window.clearTimeout(seedTimer);
  }, [preloadedHistory]);

  useEffect(() => {
    if (!isRunning) {
      return;
    }

    const nextSnapshot: StatSnapshot = {
      ts: Date.now(),
      cpu,
      ramMb: ramBytes / 1024 / 1024,
    };

    const snapshotTimeout = window.setTimeout(() => {
      setStatsHistory((prev) => {
        const cutoff = nextSnapshot.ts - MAX_HISTORY_WINDOW_MS;
        const pruned = prev.filter((item) => item.ts >= cutoff);
        return [...pruned, nextSnapshot];
      });
    }, 0);

    return () => window.clearTimeout(snapshotTimeout);
  }, [isRunning, cpu, ramBytes]);

  const selectedRangeMs = RANGE_TO_MS[chartRange];
  const rangeEnd = statsHistory[statsHistory.length - 1]?.ts ?? 0;
  const rangeStart = rangeEnd - selectedRangeMs;

  const visibleHistory = useMemo(() => {
    const inRange = statsHistory.filter(
      (point) => point.ts >= rangeStart && point.ts <= rangeEnd,
    );

    if (inRange.length > 0) {
      return inRange;
    }

    if (statsHistory.length > 0) {
      return [statsHistory[statsHistory.length - 1]];
    }

    return [];
  }, [rangeEnd, rangeStart, statsHistory]);

  const ramDomainMax = useMemo(() => {
    const dataMax = visibleHistory.reduce(
      (acc, point) => Math.max(acc, point.ramMb),
      0,
    );
    return Math.max(serverRamMb || 0, dataMax, 1);
  }, [serverRamMb, visibleHistory]);

  const formatTimeTick = useCallback(
    (timestamp: number) => {
      const includeSeconds = selectedRangeMs <= RANGE_TO_MS['5m'];
      return new Date(timestamp).toLocaleTimeString([], {
        hour: '2-digit',
        minute: '2-digit',
        second: includeSeconds ? '2-digit' : undefined,
        hour12: false,
      });
    },
    [selectedRangeMs],
  );

  return {
    chartRange,
    setChartRange,
    visibleHistory,
    rangeStart,
    rangeEnd,
    ramDomainMax,
    formatTimeTick,
  };
};
