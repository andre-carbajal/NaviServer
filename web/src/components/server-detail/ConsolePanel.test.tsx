import { cleanup, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'bun:test';

import { ConsolePanel } from './ConsolePanel';

vi.mock('./ConsoleView', () => ({
  default: ({
    emptyMessage,
    logs,
  }: {
    emptyMessage: string;
    logs: string[];
  }) => (
    <div data-testid="console-view">
      {logs.length === 0 ? emptyMessage : logs.join('\n')}
    </div>
  ),
}));

afterEach(cleanup);

const renderPanel = (
  serverStatus: 'STOPPED' | 'RUNNING',
  logs: string[] = [],
  commandError = '',
) =>
  render(
    <ConsolePanel
      command=""
      connected
      commandError={commandError}
      logs={logs}
      serverStatus={serverStatus}
      onCommandChange={() => {}}
      onKeyDown={() => {}}
      onSubmit={(event) => event.preventDefault()}
    />,
  );

describe('ConsolePanel', () => {
  it('distinguishes a stopped server from an empty running console without redundant chrome', () => {
    const { unmount } = renderPanel('STOPPED');

    expect(screen.queryByText('Server STOPPED')).toBeNull();
    expect(screen.queryByText('● WebSocket connected')).toBeNull();
    expect(
      screen.queryByText(
        /Console history is buffered in memory and is cleared when NaviServer restarts/i,
      ),
    ).toBeNull();
    expect(
      screen.getByText(
        'Server is stopped. No output is available in the console history.',
      ),
    ).toBeTruthy();
    expect(
      (
        screen.getByRole('textbox', {
          name: 'Server console command',
        }) as HTMLInputElement
      ).disabled,
    ).toBe(true);

    unmount();
    renderPanel('RUNNING');

    expect(
      screen.getByText(
        'Server is running, but no console output is available yet.',
      ),
    ).toBeTruthy();
    expect(
      (
        screen.getByRole('textbox', {
          name: 'Server console command',
        }) as HTMLInputElement
      ).disabled,
    ).toBe(false);
  });

  it('keeps actual output in the console instead of showing an empty state', () => {
    renderPanel('STOPPED', ['Bedrock Dedicated Server started']);

    expect(screen.getByTestId('console-view').textContent).toBe(
      'Bedrock Dedicated Server started',
    );
    expect(
      screen.queryByText(
        'Server is stopped. No output is available in the console history.',
      ),
    ).toBeNull();
  });

  it('shows rejected command feedback outside the server output', () => {
    renderPanel(
      'STOPPED',
      [],
      'Console command not sent: no server process is accepting console input.',
    );

    expect(screen.getByRole('alert').textContent).toContain(
      'no server process is accepting console input',
    );
    expect(screen.getByTestId('console-view').textContent).toBe(
      'Server is stopped. No output is available in the console history.',
    );
  });
});
