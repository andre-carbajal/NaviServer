import type { FormEventHandler, KeyboardEventHandler } from 'react';

import type { Server } from '../../types';
import { Button } from '../ui/Button';
import { INPUT_CLASS } from '../ui/FormField';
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
  <div className="tw:flex tw:h-full tw:min-w-0 tw:flex-col tw:gap-2.5 tw:overflow-x-hidden tw:max-[1025px]:h-auto">
    <h2 className="tw:m-0 tw:text-lg tw:font-semibold">Console</h2>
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
      <p
        role="alert"
        className="tw:m-0 tw:text-sm tw:text-[var(--badge-red-text)]"
      >
        {commandError}
      </p>
    )}
    <form
      onSubmit={onSubmit}
      className="tw:grid tw:min-w-0 tw:grid-cols-[minmax(0,1fr)_auto] tw:gap-2 tw:max-[1025px]:w-full tw:max-[1025px]:grid-cols-[minmax(0,1fr)_minmax(72px,auto)]"
    >
      <input
        type="text"
        aria-label="Server console command"
        value={command}
        onChange={(event) => onCommandChange(event.target.value)}
        onKeyDown={onKeyDown}
        className={`${INPUT_CLASS} tw:min-w-0 tw:py-2.5`}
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
        className="tw:shrink-0 tw:max-[1025px]:min-w-[72px] tw:max-[1025px]:px-2.5"
      >
        Send
      </Button>
    </form>
  </div>
);
