import type { FormEventHandler, KeyboardEventHandler } from 'react';

import type { Server } from '../../types';
import { Button } from '../ui/Button';
import ConsoleView from './ConsoleView';

interface ConsolePanelProps {
  command: string;
  connected: boolean;
  commandError: string;
  logs: string[];
  serverStatus: Server['status'];
  canWrite?: boolean;
  onCommandChange: (value: string) => void;
  onKeyDown: KeyboardEventHandler<HTMLInputElement>;
  onSubmit: FormEventHandler<HTMLFormElement>;
}

export const ConsolePanel = ({
  command,
  connected,
  commandError,
  logs,
  serverStatus,
  canWrite = true,
  onCommandChange,
  onKeyDown,
  onSubmit,
}: ConsolePanelProps) => (
  <div className="tw:flex tw:h-full tw:min-w-0 tw:flex-col tw:gap-2.5 tw:overflow-x-hidden tw:max-[1024px]:h-auto">
    <div className="tw:flex tw:flex-wrap tw:items-center tw:justify-between tw:gap-2">
      <h2 className="tw:m-0">Console</h2>
      <div className="tw:flex tw:flex-wrap tw:items-center tw:gap-3 tw:text-sm">
        <span aria-label={`Server status: ${serverStatus}`}>
          Server {serverStatus}
        </span>
        <span
          className={connected ? 'tw:text-green-400' : 'tw:text-red-300'}
          aria-label={`Console WebSocket ${connected ? 'connected' : 'disconnected'}`}
        >
          {connected ? '● WebSocket connected' : '○ WebSocket disconnected'}
        </span>
      </div>
    </div>
    <p className="tw:m-0 tw:text-xs tw:text-gray-400">
      Console history is buffered in memory and is cleared when NaviServer
      restarts.
    </p>
    <ConsoleView
      emptyMessage={
        serverStatus === 'STOPPED'
          ? 'Server is stopped. No output is available in the console history.'
          : serverStatus === 'RUNNING'
            ? 'Server is running, but no console output is available yet.'
            : `Server is ${serverStatus.toLowerCase()}; no console output is available yet.`
      }
      logs={logs}
    />
    {commandError && (
      <p role="alert" className="tw:m-0 tw:text-sm tw:text-red-300">
        {commandError}
      </p>
    )}
    <form
      onSubmit={onSubmit}
      className="tw:grid tw:min-w-0 tw:grid-cols-[minmax(0,1fr)_auto] tw:gap-2 tw:max-[1024px]:w-full tw:max-[1024px]:grid-cols-[minmax(0,1fr)_minmax(72px,auto)]"
    >
      <input
        type="text"
        aria-label="Server console command"
        value={command}
        onChange={(event) => onCommandChange(event.target.value)}
        onKeyDown={onKeyDown}
        className="tw:box-border tw:w-full tw:rounded-lg tw:border tw:border-[rgb(32,36,43)] tw:bg-bg-dark tw:px-4 tw:py-3 tw:text-[0.95rem] tw:text-gray-200 tw:outline-none tw:transition-all tw:duration-200 tw:ease-[ease] tw:focus:border-bg-dark tw:focus:shadow-[0_0_0_3px_rgba(59,130,246,0.1)] tw:placeholder:text-gray-400 tw:disabled:cursor-not-allowed tw:disabled:opacity-60 tw:max-[1024px]:text-base tw:min-w-0"
        placeholder={
          canWrite
            ? 'Type a command...'
            : 'Read-only console access (console.write required)'
        }
        disabled={!canWrite || !connected || serverStatus !== 'RUNNING'}
      />
      <Button
        type="submit"
        disabled={
          !canWrite ||
          !connected ||
          serverStatus !== 'RUNNING' ||
          !command.trim()
        }
        className="tw:shrink-0 tw:max-[1024px]:min-w-[72px] tw:max-[1024px]:px-2.5"
      >
        Send
      </Button>
    </form>
  </div>
);
