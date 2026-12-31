import {
  AlertCircle,
  CheckCircle2,
  ChevronDown,
  Loader2,
  UploadCloud,
  X,
} from 'lucide-react';

import { memo, useCallback, useEffect, useRef, useState } from 'react';
import type { UIEvent } from 'react';

import {
  type BackgroundJobTask,
  type UploadTask,
  useUploads,
} from '../../context/UploadContext';

const ROW_HEIGHT_PX = 61;
const OVERSCAN_ROWS = 6;
const DEFAULT_VIEWPORT_HEIGHT_PX = 420;
const COMPLETED_DISMISS_DELAY_MS = 5000;

const statusLabel = (task: UploadTask) => {
  switch (task.status) {
    case 'pending':
      return task.message || 'Pending';
    case 'processing':
      return 'Processing...';
    case 'completed':
      return 'Completed';
    case 'error':
      return task.error || 'Upload failed';
    case 'cancelled':
      return 'Cancelled';
    default:
      return 'Uploading...';
  }
};

interface UploadRowProps {
  task: UploadTask;
  index: number;
  total: number;
  onDismiss: (id: string) => void;
}

const UploadRow = memo(({ task, index, total, onDismiss }: UploadRowProps) => {
  const isActive = task.status === 'uploading' || task.status === 'processing';
  const isTerminal =
    task.status === 'completed' ||
    task.status === 'error' ||
    task.status === 'cancelled';

  return (
    <li
      className="tw:box-border tw:h-[61px] tw:border-t tw:border-border tw:px-3 tw:py-2"
      aria-posinset={index + 1}
      aria-setsize={total}
    >
      <div className="tw:flex tw:items-start tw:gap-2">
        {task.status === 'completed' ? (
          <CheckCircle2
            className="tw:mt-0.5 tw:shrink-0 tw:text-[var(--badge-emerald-text)]"
            size={16}
          />
        ) : task.status === 'error' || task.status === 'cancelled' ? (
          <AlertCircle
            className="tw:mt-0.5 tw:shrink-0 tw:text-[var(--badge-red-text)]"
            size={16}
          />
        ) : (
          <Loader2
            className="tw:mt-0.5 tw:shrink-0 tw:animate-spin tw:text-primary"
            size={16}
          />
        )}
        <div className="tw:min-w-0 tw:flex-1">
          <div className="tw:truncate tw:text-sm tw:text-text-main">
            {task.name}
          </div>
          <div className="tw:text-xs tw:text-text-muted">
            {statusLabel(task)}
          </div>
          {isActive || task.status === 'pending' ? (
            <div className="tw:mt-1.5 tw:flex tw:items-center tw:gap-2">
              <progress
                className="tw:h-1 tw:min-w-0 tw:flex-1 tw:appearance-none tw:overflow-hidden tw:rounded tw:bg-[var(--bg-elevated)] tw:[&::-webkit-progress-bar]:bg-[var(--bg-elevated)] tw:[&::-webkit-progress-value]:bg-primary tw:[&::-moz-progress-bar]:bg-primary"
                aria-label={`${task.name} upload progress`}
                max={100}
                value={task.progress}
              />
              <span className="tw:shrink-0 tw:text-xs tw:text-text-muted">
                {task.progress}%
              </span>
            </div>
          ) : null}
        </div>
        {isTerminal ? (
          <button
            type="button"
            className="tw:flex tw:h-7 tw:w-7 tw:shrink-0 tw:cursor-pointer tw:items-center tw:justify-center tw:rounded tw:border-0 tw:bg-transparent tw:text-text-muted tw:hover:bg-[var(--bg-elevated)] tw:hover:text-text-main"
            aria-label={`Dismiss ${task.name}`}
            onClick={() => onDismiss(task.id)}
          >
            <X size={15} />
          </button>
        ) : null}
      </div>
    </li>
  );
});

UploadRow.displayName = 'UploadRow';

interface VirtualUploadListProps {
  uploads: UploadTask[];
  onDismiss: (id: string) => void;
}

const VirtualUploadList = ({ uploads, onDismiss }: VirtualUploadListProps) => {
  const listRef = useRef<HTMLUListElement>(null);
  const [scrollTop, setScrollTop] = useState(0);
  const [viewportHeight, setViewportHeight] = useState(
    DEFAULT_VIEWPORT_HEIGHT_PX,
  );

  useEffect(() => {
    const list = listRef.current;
    if (!list) return;

    const updateViewportHeight = () => {
      const nextHeight = list.clientHeight || DEFAULT_VIEWPORT_HEIGHT_PX;
      setViewportHeight((current) =>
        current === nextHeight ? current : nextHeight,
      );
    };
    updateViewportHeight();
    if (typeof ResizeObserver === 'undefined') return;

    const observer = new ResizeObserver(updateViewportHeight);
    observer.observe(list);
    return () => observer.disconnect();
  }, []);

  useEffect(() => {
    const list = listRef.current;
    if (!list) return;
    const maxScrollTop = Math.max(0, list.scrollHeight - list.clientHeight);
    if (scrollTop > maxScrollTop) {
      list.scrollTop = maxScrollTop;
      setScrollTop(maxScrollTop);
    }
  }, [scrollTop, uploads.length]);

  const handleScroll = useCallback((event: UIEvent<HTMLUListElement>) => {
    setScrollTop(event.currentTarget.scrollTop);
  }, []);

  const startIndex = Math.max(
    0,
    Math.floor(scrollTop / ROW_HEIGHT_PX) - OVERSCAN_ROWS,
  );
  const endIndex = Math.min(
    uploads.length,
    Math.ceil((scrollTop + viewportHeight) / ROW_HEIGHT_PX) + OVERSCAN_ROWS,
  );
  const visibleUploads = uploads.slice(startIndex, endIndex);

  return (
    <ul
      ref={listRef}
      className="tw:m-0 tw:max-h-[min(420px,60vh)] tw:list-none tw:overflow-y-auto tw:p-0"
      onScroll={handleScroll}
    >
      <li aria-hidden="true" style={{ height: startIndex * ROW_HEIGHT_PX }} />
      {visibleUploads.map((task, offset) => (
        <UploadRow
          key={task.id}
          task={task}
          index={startIndex + offset}
          total={uploads.length}
          onDismiss={onDismiss}
        />
      ))}
      <li
        aria-hidden="true"
        style={{ height: (uploads.length - endIndex) * ROW_HEIGHT_PX }}
      />
    </ul>
  );
};

const jobStatusLabel = (task: BackgroundJobTask) => {
  switch (task.status) {
    case 'completed':
      return task.message || 'Completed';
    case 'error':
      return task.error || 'Operation failed';
    case 'cancelled':
      return 'Cancelled';
    default:
      return (
        task.message ||
        (task.kind === 'server-create'
          ? 'Preparing server...'
          : task.kind === 'plugin-update'
            ? 'Updating plugin...'
            : 'Installing plugin...')
      );
  }
};

const JobRow = memo(
  ({
    task,
    onCancel,
    onDismiss,
  }: {
    task: BackgroundJobTask;
    onCancel?: (id: string) => void;
    onDismiss?: (id: string) => void;
  }) => {
    const isRunning = task.status === 'running';
    const isTerminal = !isRunning;

    return (
      <li className="tw:box-border tw:min-h-[61px] tw:border-t tw:border-border tw:px-3 tw:py-2">
        <div className="tw:flex tw:items-start tw:gap-2">
          {task.status === 'completed' ? (
            <CheckCircle2
              className="tw:mt-0.5 tw:shrink-0 tw:text-[var(--badge-emerald-text)]"
              size={16}
            />
          ) : task.status === 'error' || task.status === 'cancelled' ? (
            <AlertCircle
              className="tw:mt-0.5 tw:shrink-0 tw:text-[var(--badge-red-text)]"
              size={16}
            />
          ) : (
            <Loader2
              className="tw:mt-0.5 tw:shrink-0 tw:animate-spin tw:text-primary"
              size={16}
            />
          )}
          <div className="tw:min-w-0 tw:flex-1">
            <div className="tw:flex tw:items-center tw:justify-between tw:gap-2">
              <div className="tw:truncate tw:text-sm tw:font-medium tw:text-text-main">
                {task.name}
              </div>
              {task.status === 'completed' && task.serverId ? (
                <a
                  href={`/servers/${encodeURIComponent(task.serverId)}`}
                  className="tw:shrink-0 tw:text-xs tw:font-semibold tw:text-primary tw:no-underline tw:hover:underline"
                >
                  Open
                </a>
              ) : null}
            </div>
            <div className="tw:truncate tw:text-xs tw:text-text-muted">
              {jobStatusLabel(task)}
            </div>
            {isRunning ? (
              <div className="tw:mt-1.5 tw:flex tw:items-center tw:gap-2">
                <progress
                  className="tw:h-1 tw:min-w-0 tw:flex-1 tw:appearance-none tw:overflow-hidden tw:rounded tw:bg-[var(--bg-elevated)] tw:[&::-webkit-progress-bar]:bg-[var(--bg-elevated)] tw:[&::-webkit-progress-value]:bg-primary tw:[&::-moz-progress-bar]:bg-primary"
                  aria-label={`${task.name} progress`}
                  max={100}
                  value={task.progress}
                />
                <span className="tw:shrink-0 tw:text-xs tw:text-text-muted">
                  {task.progress}%
                </span>
              </div>
            ) : null}
          </div>
          {isRunning && task.cancellable && onCancel ? (
            <button
              type="button"
              className="tw:flex tw:h-7 tw:w-7 tw:shrink-0 tw:cursor-pointer tw:items-center tw:justify-center tw:rounded tw:border-0 tw:bg-transparent tw:text-text-muted tw:hover:bg-[var(--bg-elevated)] tw:hover:text-text-main"
              aria-label={`Cancel ${task.name}`}
              title={`Cancel ${task.name}`}
              disabled={task.cancelRequested}
              onClick={() => onCancel(task.id)}
            >
              <X size={15} />
            </button>
          ) : null}
          {isTerminal && onDismiss ? (
            <button
              type="button"
              className="tw:flex tw:h-7 tw:w-7 tw:shrink-0 tw:cursor-pointer tw:items-center tw:justify-center tw:rounded tw:border-0 tw:bg-transparent tw:text-text-muted tw:hover:bg-[var(--bg-elevated)] tw:hover:text-text-main"
              aria-label={`Dismiss ${task.name}`}
              onClick={() => onDismiss(task.id)}
            >
              <X size={15} />
            </button>
          ) : null}
        </div>
      </li>
    );
  },
);

JobRow.displayName = 'JobRow';

const UploadTray = () => {
  const {
    uploads,
    jobs = [],
    aggregateProgress,
    activeCount,
    cancelAllUploads,
    dismissUpload,
    cancelJob,
    dismissJob,
  } = useUploads();
  const [expanded, setExpanded] = useState(false);
  const totalCount = uploads.length + jobs.length;
  const previousCount = useRef(totalCount);
  const completedDismissTimers = useRef<Map<string, number>>(new Map());
  const handleDismiss = useCallback(
    (id: string) => {
      void dismissUpload(id);
    },
    [dismissUpload],
  );
  const handleDismissJob = useCallback(
    (id: string) => {
      void dismissJob?.(id);
    },
    [dismissJob],
  );
  const handleCancelJob = useCallback(
    (id: string) => {
      void cancelJob?.(id);
    },
    [cancelJob],
  );

  useEffect(() => {
    if (totalCount > previousCount.current) {
      setExpanded(true);
    }
    previousCount.current = totalCount;
  }, [totalCount]);

  useEffect(() => {
    const completedIds = new Set([
      ...uploads
        .filter((task) => task.status === 'completed')
        .map((task) => `upload:${task.id}`),
      ...jobs
        .filter((task) => task.status === 'completed')
        .map((task) => `job:${task.id}`),
    ]);

    uploads.forEach((task) => {
      const key = `upload:${task.id}`;
      if (
        task.status !== 'completed' ||
        completedDismissTimers.current.has(key)
      ) {
        return;
      }
      completedDismissTimers.current.set(
        key,
        window.setTimeout(() => {
          completedDismissTimers.current.delete(key);
          void dismissUpload(task.id);
        }, COMPLETED_DISMISS_DELAY_MS),
      );
    });

    jobs.forEach((task) => {
      const key = `job:${task.id}`;
      if (
        task.status !== 'completed' ||
        completedDismissTimers.current.has(key)
      ) {
        return;
      }
      completedDismissTimers.current.set(
        key,
        window.setTimeout(() => {
          completedDismissTimers.current.delete(key);
          void dismissJob?.(task.id);
        }, COMPLETED_DISMISS_DELAY_MS),
      );
    });

    completedDismissTimers.current.forEach((timer, id) => {
      if (!completedIds.has(id)) {
        window.clearTimeout(timer);
        completedDismissTimers.current.delete(id);
      }
    });
  }, [dismissJob, dismissUpload, jobs, uploads]);

  useEffect(() => {
    const timers = completedDismissTimers.current;
    return () => {
      timers.forEach((timer) => window.clearTimeout(timer));
      timers.clear();
    };
  }, []);

  if (totalCount === 0) return null;

  const activeJobs = jobs.filter((task) => task.status === 'running').length;
  const combinedActiveCount = activeCount + activeJobs;
  const combinedProgress =
    jobs.length === 0
      ? aggregateProgress
      : Math.round(
          (uploads.reduce((sum, task) => sum + task.progress, 0) +
            jobs.reduce(
              (sum, task) =>
                sum + (task.status === 'completed' ? 100 : task.progress),
              0,
            )) /
            totalCount,
        );
  const headerLabel =
    jobs.length === 0
      ? activeCount > 0
        ? `${activeCount} upload${activeCount === 1 ? '' : 's'} in progress`
        : 'Uploads finished'
      : combinedActiveCount > 0
        ? `${combinedActiveCount} task${combinedActiveCount === 1 ? '' : 's'} in progress`
        : 'Tasks finished';

  return (
    <section
      className="tw:fixed tw:right-5 tw:bottom-5 tw:z-[900] tw:w-[min(380px,calc(100vw-24px))] tw:overflow-hidden tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:shadow-[0_18px_45px_rgba(0,0,0,0.35)] tw:max-[640px]:right-3 tw:max-[640px]:bottom-3"
      aria-label="Upload status"
    >
      <div className="tw:flex tw:items-center tw:border-b tw:border-border">
        <button
          type="button"
          className="tw:flex tw:min-w-0 tw:flex-1 tw:cursor-pointer tw:items-center tw:gap-2.5 tw:border-0 tw:bg-transparent tw:px-3.5 tw:py-3 tw:text-left tw:text-text-main tw:hover:bg-[var(--bg-elevated)]"
          aria-expanded={expanded}
          onClick={() => setExpanded((value) => !value)}
        >
          {combinedActiveCount > 0 ? (
            <Loader2
              className="tw:shrink-0 tw:animate-spin tw:text-primary"
              size={18}
            />
          ) : (
            <UploadCloud className="tw:shrink-0 tw:text-primary" size={18} />
          )}
          <span className="tw:min-w-0 tw:flex-1 tw:text-sm">
            {headerLabel}
            <span className="tw:ml-1 tw:text-text-muted">
              ({combinedProgress}%)
            </span>
          </span>
          <ChevronDown
            className={`tw:shrink-0 tw:transition-transform ${expanded ? 'tw:rotate-180' : ''}`}
            size={16}
          />
        </button>
        {activeCount > 0 && (
          <button
            type="button"
            className="tw:mr-2 tw:flex tw:h-8 tw:shrink-0 tw:cursor-pointer tw:items-center tw:justify-center tw:gap-1 tw:rounded-md tw:border tw:border-danger/40 tw:bg-danger/10 tw:px-2 tw:text-xs tw:font-medium tw:text-[var(--badge-red-text)] tw:hover:bg-danger/20"
            aria-label="Cancel all uploads"
            title="Cancel all uploads"
            onClick={() => void cancelAllUploads()}
          >
            <X size={16} />
            <span>Cancel</span>
          </button>
        )}
      </div>
      {!expanded && (
        <div className="tw:h-1 tw:bg-[var(--bg-elevated)]">
          <div
            className="tw:h-full tw:bg-primary tw:transition-[width] tw:duration-200"
            style={{ width: `${combinedProgress}%` }}
          />
        </div>
      )}
      {expanded && (
        <>
          {jobs.length > 0 && (
            <ul className="tw:m-0 tw:max-h-[min(220px,35vh)] tw:list-none tw:overflow-y-auto tw:p-0">
              {jobs.map((task) => (
                <JobRow
                  key={task.id}
                  task={task}
                  onCancel={handleCancelJob}
                  onDismiss={handleDismissJob}
                />
              ))}
            </ul>
          )}
          {uploads.length > 0 && (
            <VirtualUploadList uploads={uploads} onDismiss={handleDismiss} />
          )}
        </>
      )}
    </section>
  );
};

export default UploadTray;
