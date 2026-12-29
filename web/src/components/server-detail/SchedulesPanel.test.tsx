import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'bun:test';

import { api } from '../../services/api';
import type { Schedule, ScheduleRun } from '../../types';
import { SchedulesPanel } from './SchedulesPanel';

vi.mock('../../services/api', () => ({
  api: {
    listSchedules: vi.fn(),
    createSchedule: vi.fn(),
    updateSchedule: vi.fn(),
    deleteSchedule: vi.fn(),
    runSchedule: vi.fn(),
    listScheduleRuns: vi.fn(),
  },
}));

const sampleSchedule: Schedule = {
  id: 'sched-1',
  server_id: 'srv-1',
  name: 'Nightly Backup',
  cron_expression: '0 4 * * *',
  enabled: true,
  only_when_online: true,
  last_run_at: '2026-04-01T04:00:00Z',
  next_run_at: '2026-04-02T04:00:00Z',
  last_status: 'success',
  tasks: [
    {
      id: 't1',
      sequence_order: 1,
      action: 'send_command',
      payload: 'say Backing up world',
      continue_on_failure: false,
    },
    {
      id: 't2',
      sequence_order: 2,
      action: 'create_backup',
      payload: 'nightly',
      continue_on_failure: true,
    },
  ],
  created_at: '2026-03-01T00:00:00Z',
  updated_at: '2026-04-01T04:00:00Z',
};

const sampleRuns: ScheduleRun[] = [
  {
    id: 'run-1',
    schedule_id: 'sched-1',
    server_id: 'srv-1',
    status: 'success',
    trigger: 'cron',
    started_at: '2026-04-01T04:00:00Z',
    finished_at: '2026-04-01T04:00:12Z',
    tasks_executed: 2,
  },
  {
    id: 'run-2',
    schedule_id: 'sched-1',
    server_id: 'srv-1',
    status: 'failed',
    trigger: 'manual',
    started_at: '2026-03-31T12:00:00Z',
    finished_at: '2026-03-31T12:00:02Z',
    error_message: 'server offline',
    tasks_executed: 0,
  },
];

describe('SchedulesPanel', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(api.listSchedules).mockResolvedValue({
      data: { schedules: [sampleSchedule] },
    } as never);
    vi.mocked(api.createSchedule).mockResolvedValue({
      data: { schedule: sampleSchedule },
    } as never);
    vi.mocked(api.updateSchedule).mockResolvedValue({
      data: { schedule: { ...sampleSchedule, enabled: false } },
    } as never);
    vi.mocked(api.deleteSchedule).mockResolvedValue({
      data: { deleted: true },
    } as never);
    vi.mocked(api.runSchedule).mockResolvedValue({
      data: {
        run: {
          ...sampleRuns[0],
          id: 'run-now',
          trigger: 'manual',
        },
      },
    } as never);
    vi.mocked(api.listScheduleRuns).mockResolvedValue({
      data: { runs: sampleRuns },
    } as never);
  });

  afterEach(() => {
    cleanup();
  });

  it('loads and displays schedules with status and cron expression', async () => {
    render(<SchedulesPanel serverId="srv-1" />);

    expect(await screen.findByText('Nightly Backup')).toBeTruthy();
    expect(screen.getByText('0 4 * * *')).toBeTruthy();
    expect(screen.getByText('success')).toBeTruthy();
    expect(screen.getByText('Online only')).toBeTruthy();
    expect(screen.getByText('Tasks: 2')).toBeTruthy();
  });

  it('creates a schedule with cron preset and reordered task chain', async () => {
    render(<SchedulesPanel serverId="srv-1" />);
    await screen.findByText('Nightly Backup');

    fireEvent.click(screen.getByRole('button', { name: /Create Schedule/i }));
    const dialog = screen.getByRole('dialog');

    fireEvent.change(within(dialog).getByLabelText('Schedule Name'), {
      target: { value: 'Hourly Announce & Restart' },
    });
    fireEvent.click(within(dialog).getByRole('button', { name: 'Every hour' }));
    expect(
      (within(dialog).getByLabelText(/Cron Expression/i) as HTMLInputElement)
        .value,
    ).toBe('0 * * * *');

    // Fill Task 1 (send_command)
    fireEvent.change(within(dialog).getByLabelText('Command'), {
      target: { value: 'say Restarting now' },
    });

    // Add Task 2 (power_action) and move it up to position 1
    fireEvent.click(within(dialog).getByRole('button', { name: /Add Task/i }));
    const actionSelects = within(dialog).getAllByLabelText('Action');
    fireEvent.change(actionSelects[1], { target: { value: 'power_action' } });
    fireEvent.click(
      within(dialog).getByRole('button', { name: 'Move task 2 up' }),
    );

    fireEvent.click(
      within(dialog).getByRole('button', { name: 'Create Schedule' }),
    );

    await waitFor(() => {
      expect(api.createSchedule).toHaveBeenCalledWith('srv-1', {
        name: 'Hourly Announce & Restart',
        cron_expression: '0 * * * *',
        enabled: true,
        only_when_online: false,
        tasks: [
          {
            sequence_order: 1,
            action: 'power_action',
            payload: 'restart',
            continue_on_failure: false,
          },
          {
            sequence_order: 2,
            action: 'send_command',
            payload: 'say Restarting now',
            continue_on_failure: false,
          },
        ],
      });
    });
  });

  it('toggles schedule enabled state, triggers Run Now, and loads run history', async () => {
    render(<SchedulesPanel serverId="srv-1" />);
    await screen.findByText('Nightly Backup');

    fireEvent.click(screen.getByLabelText('Enable Nightly Backup'));
    await waitFor(() => {
      expect(api.updateSchedule).toHaveBeenCalledWith(
        'srv-1',
        'sched-1',
        expect.objectContaining({ enabled: false }),
      );
    });

    fireEvent.click(screen.getByRole('button', { name: /Run Now/i }));
    await waitFor(() => {
      expect(api.runSchedule).toHaveBeenCalledWith('srv-1', 'sched-1');
    });
    expect(
      await screen.findByText(/Triggered "Nightly Backup" — status: success/i),
    ).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: /History/i }));
    expect(await screen.findByText('server offline')).toBeTruthy();
    expect(api.listScheduleRuns).toHaveBeenCalledWith('srv-1', 'sched-1');
  });

  it('deletes a schedule after confirmation', async () => {
    render(<SchedulesPanel serverId="srv-1" />);
    await screen.findByText('Nightly Backup');

    fireEvent.click(
      screen.getByRole('button', { name: 'Delete Nightly Backup' }),
    );
    const confirmDialog = screen.getByRole('dialog');
    fireEvent.click(
      within(confirmDialog).getByRole('button', { name: 'Delete' }),
    );

    await waitFor(() => {
      expect(api.deleteSchedule).toHaveBeenCalledWith('srv-1', 'sched-1');
    });
  });
});
