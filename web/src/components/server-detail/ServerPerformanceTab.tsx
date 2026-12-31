import { Clock3, Cpu, HardDrive, MemoryStick, PowerOff } from 'lucide-react';
import {
  CartesianGrid,
  Line,
  LineChart,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from 'recharts';

import React, { useEffect, useRef, useState } from 'react';

import { useTheme } from '../../context/ThemeContext';
import {
  type ChartRange,
  RANGE_TO_MS,
  type StatSnapshot,
} from '../../hooks/useServerStatsHistory';
import type { Server, ServerStats } from '../../types';
import { formatBytes } from '../../utils/format';
import { ServerMetricCard } from './ServerMetricCard';

const formatDuration = (seconds: number) => {
  if (!seconds || seconds < 0) return '0s';
  const hrs = Math.floor(seconds / 3600);
  const mins = Math.floor((seconds % 3600) / 60);
  const secs = Math.floor(seconds % 60);

  if (hrs > 0) return `${hrs}h ${mins}m ${secs}s`;
  if (mins > 0) return `${mins}m ${secs}s`;
  return `${secs}s`;
};

interface ServerPerformanceTabProps {
  server: Server;
  allocatedRamMb?: number;
  stats: ServerStats;
  isStatsOffline: boolean;
  chartRange: ChartRange;
  onChartRangeChange: (range: ChartRange) => void;
  visibleHistory: StatSnapshot[];
  rangeStart: number;
  rangeEnd: number;
  ramDomainMax: number;
  formatTimeTick: (timestamp: number) => string;
  extraMetrics?: React.ReactNode;
}

export const ServerPerformanceTab: React.FC<ServerPerformanceTabProps> = ({
  server,
  allocatedRamMb,
  stats,
  isStatsOffline,
  chartRange,
  onChartRangeChange,
  visibleHistory,
  rangeStart,
  rangeEnd,
  ramDomainMax,
  formatTimeTick,
  extraMetrics,
}) => {
  const { resolvedTheme } = useTheme();
  const chartGridStroke =
    resolvedTheme === 'light'
      ? 'rgba(15, 23, 42, 0.12)'
      : 'rgba(255, 255, 255, 0.08)';
  const chartShellRef = useRef<HTMLDivElement>(null);
  const [chartSize, setChartSize] = useState({ width: 0, height: 0 });

  useEffect(() => {
    const node = chartShellRef.current;
    if (!node) return;

    const updateSize = () => {
      const width = node.clientWidth;
      const height = node.clientHeight;
      setChartSize((prev) =>
        prev.width === width && prev.height === height
          ? prev
          : { width, height },
      );
    };

    updateSize();

    if (typeof ResizeObserver === 'undefined') return;
    const observer = new ResizeObserver(() => updateSize());
    observer.observe(node);
    return () => observer.disconnect();
  }, []);

  const isServerOnlineForChart = server.status === 'RUNNING' && !isStatsOffline;

  const performanceEmptyState = (() => {
    switch (server.status) {
      case 'STOPPED':
        return {
          title: 'Server is offline',
          description: 'Start the server to view CPU and RAM performance.',
        };
      case 'STARTING':
        return {
          title: 'Server is starting',
          description: 'Performance data will appear when startup finishes.',
        };
      case 'STOPPING':
        return {
          title: 'Server is stopping',
          description: 'Performance data is unavailable while it shuts down.',
        };
      case 'CREATING':
        return {
          title: 'Server is being created',
          description: 'Performance data will appear when setup finishes.',
        };
      case 'RUNNING':
        return isStatsOffline
          ? {
              title: 'Performance data unavailable',
              description: 'Waiting for the statistics connection to recover.',
            }
          : null;
      default:
        return null;
    }
  })();

  let chartOverlayMessage: string | null = null;
  if (isServerOnlineForChart) {
    if (chartSize.width <= 0 || chartSize.height <= 0) {
      chartOverlayMessage = 'Preparing chart layout...';
    } else if (visibleHistory.length === 0) {
      chartOverlayMessage = 'Waiting for performance data...';
    }
  }

  return (
    <div className="tw:grid tw:grid-cols-2 tw:content-start tw:gap-3 tw:xl:grid-cols-4">
      <ServerMetricCard icon={<Cpu size={16} />} title="CPU Usage">
        {server.status === 'RUNNING'
          ? isStatsOffline
            ? 'Unavailable'
            : `${stats.cpu.toFixed(1)}%`
          : 'Offline'}
      </ServerMetricCard>
      <ServerMetricCard icon={<MemoryStick size={16} />} title="RAM Usage">
        {server.status === 'RUNNING'
          ? isStatsOffline
            ? 'Unavailable'
            : allocatedRamMb && allocatedRamMb > 0
              ? `${(stats.ram / 1024 / 1024).toFixed(0)} MB / ${allocatedRamMb} MB`
              : `${(stats.ram / 1024 / 1024).toFixed(0)} MB`
          : 'Offline'}
      </ServerMetricCard>
      <ServerMetricCard icon={<Clock3 size={16} />} title="Uptime">
        {server.status === 'RUNNING'
          ? isStatsOffline
            ? 'Unavailable'
            : formatDuration(stats.uptimeSeconds)
          : 'Offline'}
      </ServerMetricCard>
      <ServerMetricCard icon={<HardDrive size={16} />} title="Disk">
        {isStatsOffline ? 'Unavailable' : formatBytes(stats.disk)}
      </ServerMetricCard>
      {extraMetrics}

      <div className="tw:col-span-full tw:flex tw:min-w-0 tw:flex-col tw:gap-3 tw:rounded-[14px] tw:border tw:border-border tw:bg-bg-card tw:p-3.5">
        <div className="tw:flex tw:flex-wrap tw:items-center tw:justify-between tw:gap-2.5">
          <h2 className="tw:m-0 tw:whitespace-nowrap tw:text-lg tw:font-semibold tw:leading-[1.2]">
            Performance Graph
          </h2>
          {!performanceEmptyState && (
            <div className="tw:inline-flex tw:flex-wrap tw:gap-1 tw:rounded-full tw:border tw:border-border tw:bg-[var(--bg-elevated)] tw:p-1">
              {(Object.keys(RANGE_TO_MS) as ChartRange[]).map((range) => (
                <button
                  key={range}
                  type="button"
                  className={`tw:inline-flex tw:min-h-[32px] tw:cursor-pointer tw:items-center tw:justify-center tw:rounded-full tw:border-0 tw:bg-transparent tw:px-2.5 tw:py-1 tw:text-xs tw:font-medium tw:transition-colors ${chartRange === range ? 'tw:bg-primary tw:text-white' : 'tw:text-text-muted tw:hover:text-text-main'}`}
                  onClick={() => onChartRangeChange(range)}
                >
                  {range}
                </button>
              ))}
            </div>
          )}
        </div>

        <div
          className="tw:grid tw:min-w-0 tw:grid-cols-1 tw:gap-3"
          ref={chartShellRef}
        >
          {performanceEmptyState ? (
            <div
              className="tw:col-span-full tw:flex tw:min-h-[280px] tw:flex-col tw:items-center tw:justify-center tw:gap-2 tw:rounded-xl tw:border tw:border-border tw:bg-bg-dark tw:p-6 tw:text-center tw:text-text-muted"
              role="status"
            >
              <PowerOff size={32} aria-hidden="true" />
              <strong className="tw:text-[1.05rem] tw:text-text-main">
                {performanceEmptyState.title}
              </strong>
              <span className="tw:max-w-[360px]">
                {performanceEmptyState.description}
              </span>
            </div>
          ) : (
            <>
              <section className="tw:flex tw:min-w-0 tw:flex-col tw:gap-2">
                <h3 className="tw:m-0 tw:text-sm tw:font-semibold tw:text-text-muted">
                  CPU Usage
                </h3>
                <div className="server-v2-chart-shell tw:relative tw:h-[280px] tw:min-h-[250px] tw:min-w-0 tw:overflow-hidden tw:rounded-xl tw:border tw:border-border tw:bg-bg-dark">
                  {chartSize.width > 0 && chartSize.height > 0 ? (
                    <ResponsiveContainer
                      width="100%"
                      height="100%"
                      minWidth={0}
                      minHeight={0}
                      initialDimension={{ width: 1, height: 1 }}
                    >
                      <LineChart
                        data={visibleHistory}
                        margin={{
                          top: 12,
                          right: 28,
                          left: 12,
                          bottom: 12,
                        }}
                      >
                        <CartesianGrid
                          strokeDasharray="3 3"
                          stroke={chartGridStroke}
                        />
                        <XAxis
                          dataKey="ts"
                          type="number"
                          scale="time"
                          domain={[rangeStart, rangeEnd]}
                          stroke="var(--text-muted)"
                          tickFormatter={formatTimeTick}
                          minTickGap={24}
                          padding={{ left: 8, right: 16 }}
                        />
                        <YAxis
                          domain={[0, 100]}
                          tickFormatter={(value) => `${value}%`}
                          stroke="var(--text-muted)"
                          width={60}
                        />
                        <Tooltip
                          labelFormatter={(value) =>
                            formatTimeTick(Number(value))
                          }
                          formatter={(value) => [
                            `${Number(value ?? 0).toFixed(1)}%`,
                            'CPU',
                          ]}
                          contentStyle={{
                            background: 'var(--bg-card)',
                            border: '1px solid var(--border-color)',
                            borderRadius: '8px',
                            color: 'var(--text-main)',
                          }}
                          labelStyle={{ color: 'var(--text-main)' }}
                        />
                        <Line
                          type="monotone"
                          dataKey="cpu"
                          name="CPU"
                          stroke="#60a5fa"
                          strokeWidth={2}
                          dot={false}
                          isAnimationActive={false}
                        />
                      </LineChart>
                    </ResponsiveContainer>
                  ) : null}

                  {chartOverlayMessage && (
                    <div className="tw:absolute tw:inset-0 tw:flex tw:h-full tw:items-center tw:justify-center tw:bg-bg-dark/60 tw:text-text-muted tw:pointer-events-none">
                      {chartOverlayMessage}
                    </div>
                  )}
                </div>
              </section>

              <section className="tw:flex tw:min-w-0 tw:flex-col tw:gap-2">
                <h3 className="tw:m-0 tw:text-sm tw:font-semibold tw:text-text-muted">
                  RAM Usage
                </h3>
                <div className="server-v2-chart-shell tw:relative tw:h-[280px] tw:min-h-[250px] tw:min-w-0 tw:overflow-hidden tw:rounded-xl tw:border tw:border-border tw:bg-bg-dark">
                  {chartSize.width > 0 && chartSize.height > 0 ? (
                    <ResponsiveContainer
                      width="100%"
                      height="100%"
                      minWidth={0}
                      minHeight={0}
                      initialDimension={{ width: 1, height: 1 }}
                    >
                      <LineChart
                        data={visibleHistory}
                        margin={{
                          top: 12,
                          right: 28,
                          left: 12,
                          bottom: 12,
                        }}
                      >
                        <CartesianGrid
                          strokeDasharray="3 3"
                          stroke={chartGridStroke}
                        />
                        <XAxis
                          dataKey="ts"
                          type="number"
                          scale="time"
                          domain={[rangeStart, rangeEnd]}
                          stroke="var(--text-muted)"
                          tickFormatter={formatTimeTick}
                          minTickGap={24}
                          padding={{ left: 8, right: 16 }}
                        />
                        <YAxis
                          domain={[0, ramDomainMax]}
                          tickFormatter={(value) =>
                            `${Math.round(Number(value))}MB`
                          }
                          stroke="var(--text-muted)"
                          width={68}
                        />
                        <Tooltip
                          labelFormatter={(value) =>
                            formatTimeTick(Number(value))
                          }
                          formatter={(value) => [
                            `${Math.round(Number(value ?? 0))} MB`,
                            'RAM',
                          ]}
                          contentStyle={{
                            background: 'var(--bg-card)',
                            border: '1px solid var(--border-color)',
                            borderRadius: '8px',
                            color: 'var(--text-main)',
                          }}
                          labelStyle={{ color: 'var(--text-main)' }}
                        />
                        <Line
                          type="monotone"
                          dataKey="ramMb"
                          name="RAM"
                          stroke="#a855f7"
                          strokeWidth={2}
                          dot={false}
                          isAnimationActive={false}
                        />
                      </LineChart>
                    </ResponsiveContainer>
                  ) : null}

                  {chartOverlayMessage && (
                    <div className="tw:absolute tw:inset-0 tw:flex tw:h-full tw:items-center tw:justify-center tw:bg-bg-dark/60 tw:text-text-muted tw:pointer-events-none">
                      {chartOverlayMessage}
                    </div>
                  )}
                </div>
              </section>
            </>
          )}
        </div>
      </div>
    </div>
  );
};
