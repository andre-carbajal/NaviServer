import {
  ArrowDown,
  ArrowUp,
  Clock,
  Edit,
  History,
  Play,
  Plus,
  RefreshCw,
  Trash2,
} from 'lucide-react';

import React, { useCallback, useEffect, useState } from 'react';

import { api } from '../../services/api';
import type {
  Schedule,
  ScheduleInput,
  ScheduleRun,
  ScheduleRunStatus,
  ScheduleStatus,
  ScheduleTask,
  ScheduleTaskAction,
} from '../../types';
import { getApiErrorMessage } from '../../utils/apiError';
import ConfirmationModal from '../ConfirmationModal';
import { Button } from '../ui/Button';
import { INPUT_CLASS } from '../ui/FormField';
import { Modal } from '../ui/Modal';

interface CronPreset {
  id: 'hourly' | 'daily' | 'weekly' | 'custom';
  label: string;
  expression: string;
}

const CRON_PRESETS: CronPreset[] = [
  { id: 'hourly', label: 'Every hour', expression: '0 * * * *' },
  { id: 'daily', label: 'Daily at 4 AM', expression: '0 4 * * *' },
  { id: 'weekly', label: 'Weekly', expression: '0 4 * * 0' },
  { id: 'custom', label: 'Custom', expression: '' },
];

const TASK_ACTION_OPTIONS: Array<{ value: ScheduleTaskAction; label: string }> =
  [
    { value: 'send_command', label: 'Send Command' },
    { value: 'power_action', label: 'Power Action' },
    { value: 'create_backup', label: 'Create Backup' },
    { value: 'delay', label: 'Delay (seconds)' },
  ];

const POWER_ACTIONS = ['start', 'stop', 'restart', 'kill'] as const;

const detectPresetId = (cron: string): CronPreset['id'] => {
  const trimmed = cron.trim();
  const match = CRON_PRESETS.find(
    (preset) => preset.id !== 'custom' && preset.expression === trimmed,
  );
  return match ? match.id : 'custom';
};

const formatDateTime = (value?: string | null): string => {
  if (!value) return 'Never';
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  return date.toLocaleString();
};

const getStatusBadgeClasses = (status: ScheduleStatus | ScheduleRunStatus) => {
  switch (status) {
    case 'success':
      return 'tw:bg-emerald-500/15 tw:text-[var(--badge-emerald-text)] tw:border-emerald-500/30';
    case 'failed':
      return 'tw:bg-red-500/15 tw:text-[var(--badge-red-text)] tw:border-red-500/30';
    case 'running':
      return 'tw:bg-blue-500/15 tw:text-primary tw:border-primary/30';
    case 'skipped':
      return 'tw:bg-amber-500/15 tw:text-[var(--badge-amber-text)] tw:border-amber-500/30';
    default:
      return 'tw:bg-[var(--bg-elevated)] tw:text-text-muted tw:border-border';
  }
};

const defaultPayloadForAction = (action: ScheduleTaskAction): string => {
  switch (action) {
    case 'power_action':
      return 'restart';
    case 'delay':
      return '10';
    case 'create_backup':
      return '';
    case 'send_command':
    default:
      return '';
  }
};

const createEmptyTask = (sequenceOrder: number): ScheduleTask => ({
  sequence_order: sequenceOrder,
  action: 'send_command',
  payload: '',
  continue_on_failure: false,
});

interface SchedulesPanelProps {
  serverId: string;
}

export const SchedulesPanel: React.FC<SchedulesPanelProps> = ({ serverId }) => {
  const [schedules, setSchedules] = useState<Schedule[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [statusNotice, setStatusNotice] = useState<{
    type: 'success' | 'error';
    message: string;
  } | null>(null);

  const [isFormOpen, setIsFormOpen] = useState(false);
  const [editingSchedule, setEditingSchedule] = useState<Schedule | null>(null);
  const [name, setName] = useState('');
  const [cronExpression, setCronExpression] = useState('0 4 * * *');
  const [presetId, setPresetId] = useState<CronPreset['id']>('daily');
  const [enabled, setEnabled] = useState(true);
  const [onlyWhenOnline, setOnlyWhenOnline] = useState(false);
  const [tasks, setTasks] = useState<ScheduleTask[]>([createEmptyTask(1)]);
  const [formError, setFormError] = useState('');
  const [isSaving, setIsSaving] = useState(false);

  const [runningScheduleId, setRunningScheduleId] = useState<string | null>(
    null,
  );
  const [togglingScheduleId, setTogglingScheduleId] = useState<string | null>(
    null,
  );
  const [scheduleToDelete, setScheduleToDelete] = useState<Schedule | null>(
    null,
  );

  const [historySchedule, setHistorySchedule] = useState<Schedule | null>(null);
  const [runs, setRuns] = useState<ScheduleRun[]>([]);
  const [loadingRuns, setLoadingRuns] = useState(false);
  const [runsError, setRunsError] = useState('');

  const fetchSchedules = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const response = await api.listSchedules(serverId);
      setSchedules(response.data?.schedules ?? []);
    } catch (err) {
      setError(getApiErrorMessage(err, 'Failed to load schedules.'));
    } finally {
      setLoading(false);
    }
  }, [serverId]);

  useEffect(() => {
    void fetchSchedules();
  }, [fetchSchedules]);

  const openCreateModal = () => {
    setEditingSchedule(null);
    setName('');
    setCronExpression('0 4 * * *');
    setPresetId('daily');
    setEnabled(true);
    setOnlyWhenOnline(false);
    setTasks([createEmptyTask(1)]);
    setFormError('');
    setIsFormOpen(true);
  };

  const openEditModal = (schedule: Schedule) => {
    const sortedTasks = [...(schedule.tasks ?? [])]
      .sort((a, b) => a.sequence_order - b.sequence_order)
      .map((task, idx) => ({ ...task, sequence_order: idx + 1 }));

    setEditingSchedule(schedule);
    setName(schedule.name);
    setCronExpression(schedule.cron_expression);
    setPresetId(detectPresetId(schedule.cron_expression));
    setEnabled(schedule.enabled);
    setOnlyWhenOnline(schedule.only_when_online);
    setTasks(sortedTasks.length > 0 ? sortedTasks : [createEmptyTask(1)]);
    setFormError('');
    setIsFormOpen(true);
  };

  const handleSelectPreset = (preset: CronPreset) => {
    setPresetId(preset.id);
    if (preset.id !== 'custom') {
      setCronExpression(preset.expression);
    }
  };

  const handleCronChange = (value: string) => {
    setCronExpression(value);
    setPresetId(detectPresetId(value));
  };

  const handleAddTask = () => {
    setTasks((prev) => [...prev, createEmptyTask(prev.length + 1)]);
  };

  const handleRemoveTask = (index: number) => {
    setTasks((prev) =>
      prev
        .filter((_, idx) => idx !== index)
        .map((task, idx) => ({ ...task, sequence_order: idx + 1 })),
    );
  };

  const handleMoveTask = (index: number, direction: -1 | 1) => {
    setTasks((prev) => {
      const targetIndex = index + direction;
      if (targetIndex < 0 || targetIndex >= prev.length) return prev;
      const next = [...prev];
      const [moved] = next.splice(index, 1);
      next.splice(targetIndex, 0, moved);
      return next.map((task, idx) => ({ ...task, sequence_order: idx + 1 }));
    });
  };

  const handleTaskChange = (index: number, patch: Partial<ScheduleTask>) => {
    setTasks((prev) =>
      prev.map((task, idx) => {
        if (idx !== index) return task;
        if (patch.action && patch.action !== task.action) {
          return {
            ...task,
            ...patch,
            payload: defaultPayloadForAction(patch.action),
          };
        }
        return { ...task, ...patch };
      }),
    );
  };

  const handleSubmitForm = async (e: React.FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    const trimmedName = name.trim();
    const trimmedCron = cronExpression.trim();

    if (!trimmedName) {
      setFormError('Schedule name is required.');
      return;
    }
    if (!trimmedCron) {
      setFormError('Cron expression is required.');
      return;
    }
    if (tasks.length === 0) {
      setFormError('Add at least one task to the schedule.');
      return;
    }

    for (let i = 0; i < tasks.length; i += 1) {
      const task = tasks[i];
      if (task.action === 'send_command' && !task.payload.trim()) {
        setFormError(`Task #${i + 1}: Command cannot be empty.`);
        return;
      }
      if (task.action === 'delay') {
        const seconds = Number(task.payload);
        if (!Number.isInteger(seconds) || seconds <= 0) {
          setFormError(
            `Task #${i + 1}: Delay must be a positive whole number of seconds.`,
          );
          return;
        }
      }
    }

    const payload: ScheduleInput = {
      name: trimmedName,
      cron_expression: trimmedCron,
      enabled,
      only_when_online: onlyWhenOnline,
      tasks: tasks.map((task, idx) => ({
        ...(task.id ? { id: task.id } : {}),
        sequence_order: idx + 1,
        action: task.action,
        payload: task.payload.trim(),
        continue_on_failure: task.continue_on_failure,
      })),
    };

    setIsSaving(true);
    setFormError('');
    try {
      if (editingSchedule) {
        await api.updateSchedule(serverId, editingSchedule.id, payload);
        setStatusNotice({
          type: 'success',
          message: `Updated schedule "${trimmedName}".`,
        });
      } else {
        await api.createSchedule(serverId, payload);
        setStatusNotice({
          type: 'success',
          message: `Created schedule "${trimmedName}".`,
        });
      }
      setIsFormOpen(false);
      await fetchSchedules();
    } catch (err) {
      setFormError(getApiErrorMessage(err, 'Failed to save schedule.'));
    } finally {
      setIsSaving(false);
    }
  };

  const handleToggleEnabled = async (schedule: Schedule) => {
    setTogglingScheduleId(schedule.id);
    setStatusNotice(null);
    try {
      await api.updateSchedule(serverId, schedule.id, {
        name: schedule.name,
        cron_expression: schedule.cron_expression,
        enabled: !schedule.enabled,
        only_when_online: schedule.only_when_online,
        tasks: (schedule.tasks ?? []).map((task, idx) => ({
          ...(task.id ? { id: task.id } : {}),
          sequence_order: task.sequence_order || idx + 1,
          action: task.action,
          payload: task.payload,
          continue_on_failure: task.continue_on_failure,
        })),
      });
      await fetchSchedules();
    } catch (err) {
      setStatusNotice({
        type: 'error',
        message: getApiErrorMessage(err, 'Failed to update schedule status.'),
      });
    } finally {
      setTogglingScheduleId(null);
    }
  };

  const handleRunNow = async (schedule: Schedule) => {
    setRunningScheduleId(schedule.id);
    setStatusNotice(null);
    try {
      const response = await api.runSchedule(serverId, schedule.id);
      const run = response.data?.run;
      setStatusNotice({
        type: run?.status === 'failed' ? 'error' : 'success',
        message: run
          ? `Triggered "${schedule.name}" — status: ${run.status}.`
          : `Triggered "${schedule.name}".`,
      });
      await fetchSchedules();
    } catch (err) {
      setStatusNotice({
        type: 'error',
        message: getApiErrorMessage(err, 'Failed to run schedule.'),
      });
    } finally {
      setRunningScheduleId(null);
    }
  };

  const handleConfirmDelete = async () => {
    if (!scheduleToDelete) return;
    const target = scheduleToDelete;
    setScheduleToDelete(null);
    try {
      await api.deleteSchedule(serverId, target.id);
      setStatusNotice({
        type: 'success',
        message: `Deleted schedule "${target.name}".`,
      });
      await fetchSchedules();
    } catch (err) {
      setStatusNotice({
        type: 'error',
        message: getApiErrorMessage(err, 'Failed to delete schedule.'),
      });
    }
  };

  const fetchRuns = useCallback(
    async (schedule: Schedule) => {
      setLoadingRuns(true);
      setRunsError('');
      try {
        const response = await api.listScheduleRuns(serverId, schedule.id);
        setRuns(response.data?.runs ?? []);
      } catch (err) {
        setRunsError(getApiErrorMessage(err, 'Failed to load run history.'));
      } finally {
        setLoadingRuns(false);
      }
    },
    [serverId],
  );

  const openHistoryModal = (schedule: Schedule) => {
    setHistorySchedule(schedule);
    setRuns([]);
    void fetchRuns(schedule);
  };

  return (
    <div className="tw:flex tw:flex-col tw:gap-4">
      <div className="tw:flex tw:flex-wrap tw:items-center tw:justify-between tw:gap-3 tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-4">
        <div>
          <h2 className="tw:m-0 tw:flex tw:items-center tw:gap-2 tw:text-lg tw:font-semibold">
            <Clock size={18} className="tw:text-primary" />
            Schedules
          </h2>
          <p className="tw:mb-0 tw:mt-1 tw:text-sm tw:text-text-muted">
            Automate recurring commands, power actions, and backups with cron
            schedules.
          </p>
        </div>
        <div className="tw:flex tw:items-center tw:gap-2">
          <Button
            variant="secondary"
            className="tw:min-w-[39px]"
            onClick={() => void fetchSchedules()}
            aria-label="Refresh schedules"
          >
            <RefreshCw size={15} />
          </Button>
          <Button onClick={openCreateModal}>
            <Plus size={16} />
            Create Schedule
          </Button>
        </div>
      </div>

      {statusNotice && (
        <div
          role={statusNotice.type === 'error' ? 'alert' : 'status'}
          className={`tw:rounded-xl tw:border tw:px-4 tw:py-3 tw:text-sm ${
            statusNotice.type === 'error'
              ? 'tw:border-red-500/30 tw:bg-red-500/10 tw:text-[var(--badge-red-text)]'
              : 'tw:border-emerald-500/30 tw:bg-emerald-500/10 tw:text-[var(--badge-emerald-text)]'
          }`}
        >
          {statusNotice.message}
        </div>
      )}

      {error && (
        <div
          role="alert"
          className="tw:rounded-xl tw:border tw:border-red-500/30 tw:bg-red-500/10 tw:p-4 tw:text-sm tw:text-[var(--badge-red-text)]"
        >
          {error}
        </div>
      )}

      {loading ? (
        <div className="tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-6 tw:text-center tw:text-sm tw:text-text-muted">
          Loading schedules...
        </div>
      ) : schedules.length === 0 ? (
        <div className="tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-8 tw:text-center">
          <p className="tw:m-0 tw:text-sm tw:text-text-muted">
            No schedules configured for this server yet.
          </p>
        </div>
      ) : (
        <div className="tw:flex tw:flex-col tw:gap-3">
          {schedules.map((schedule) => (
            <div
              key={schedule.id}
              className="tw:flex tw:flex-col tw:gap-3 tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-4"
            >
              <div className="tw:flex tw:flex-wrap tw:items-start tw:justify-between tw:gap-3">
                <div className="tw:flex tw:min-w-0 tw:flex-col tw:gap-1.5">
                  <div className="tw:flex tw:flex-wrap tw:items-center tw:gap-2">
                    <span className="tw:text-base tw:font-semibold tw:text-text-main">
                      {schedule.name}
                    </span>
                    <code className="tw:rounded tw:bg-primary/15 tw:px-2 tw:py-0.5 tw:font-mono tw:text-xs tw:text-primary">
                      {schedule.cron_expression}
                    </code>
                    <span
                      className={`tw:rounded-full tw:border tw:px-2 tw:py-0.5 tw:text-xs tw:font-medium tw:capitalize ${getStatusBadgeClasses(schedule.last_status)}`}
                    >
                      {schedule.last_status}
                    </span>
                    {schedule.only_when_online && (
                      <span className="tw:rounded-full tw:border tw:border-border tw:bg-[var(--bg-elevated)] tw:px-2 tw:py-0.5 tw:text-xs tw:text-text-muted">
                        Online only
                      </span>
                    )}
                  </div>
                  <div className="tw:flex tw:flex-wrap tw:items-center tw:gap-x-4 tw:gap-y-1 tw:text-xs tw:text-text-muted">
                    <span>Tasks: {(schedule.tasks ?? []).length}</span>
                    <span>
                      Last run: {formatDateTime(schedule.last_run_at)}
                    </span>
                    <span>
                      Next run: {formatDateTime(schedule.next_run_at)}
                    </span>
                  </div>
                </div>

                <div className="tw:flex tw:flex-wrap tw:items-center tw:gap-2">
                  <label className="tw:inline-flex tw:cursor-pointer tw:items-center tw:gap-2 tw:rounded-lg tw:border tw:border-border tw:bg-[var(--bg-elevated)] tw:px-2.5 tw:py-1.5 tw:text-xs tw:text-text-main">
                    <input
                      type="checkbox"
                      checked={schedule.enabled}
                      disabled={togglingScheduleId === schedule.id}
                      onChange={() => void handleToggleEnabled(schedule)}
                      aria-label={`Enable ${schedule.name}`}
                    />
                    <span>{schedule.enabled ? 'Enabled' : 'Disabled'}</span>
                  </label>
                  <Button
                    variant="secondary"
                    className="tw:min-h-[32px] tw:px-3 tw:py-1.5 tw:text-xs"
                    disabled={runningScheduleId === schedule.id}
                    onClick={() => void handleRunNow(schedule)}
                  >
                    <Play size={14} />
                    {runningScheduleId === schedule.id
                      ? 'Running...'
                      : 'Run Now'}
                  </Button>
                  <Button
                    variant="secondary"
                    className="tw:min-h-[32px] tw:px-3 tw:py-1.5 tw:text-xs"
                    onClick={() => openHistoryModal(schedule)}
                  >
                    <History size={14} />
                    History
                  </Button>
                  <Button
                    variant="secondary"
                    className="tw:min-h-[32px] tw:min-w-[32px] tw:px-2.5 tw:py-1.5 tw:text-xs"
                    aria-label={`Edit ${schedule.name}`}
                    onClick={() => openEditModal(schedule)}
                  >
                    <Edit size={14} />
                  </Button>
                  <Button
                    variant="danger"
                    className="tw:min-h-[32px] tw:min-w-[32px] tw:px-2.5 tw:py-1.5 tw:text-xs"
                    aria-label={`Delete ${schedule.name}`}
                    onClick={() => setScheduleToDelete(schedule)}
                  >
                    <Trash2 size={14} />
                  </Button>
                </div>
              </div>
            </div>
          ))}
        </div>
      )}

      <Modal
        isOpen={isFormOpen}
        onClose={() => setIsFormOpen(false)}
        title={editingSchedule ? 'Edit Schedule' : 'Create Schedule'}
        contentClassName="tw:max-w-[680px]"
      >
        <form
          onSubmit={handleSubmitForm}
          className="tw:flex tw:flex-col tw:gap-4"
        >
          {formError && (
            <div
              role="alert"
              className="tw:rounded-lg tw:border tw:border-red-500/30 tw:bg-red-500/10 tw:px-3 tw:py-2 tw:text-sm tw:text-[var(--badge-red-text)]"
            >
              {formError}
            </div>
          )}

          <div>
            <label
              htmlFor="schedule-name"
              className="tw:mb-1.5 tw:block tw:text-xs tw:font-medium tw:text-text-muted"
            >
              Schedule Name
            </label>
            <input
              id="schedule-name"
              type="text"
              className={INPUT_CLASS}
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="e.g. Nightly Backup & Restart"
              required
            />
          </div>

          <div>
            <span className="tw:mb-1.5 tw:block tw:text-xs tw:font-medium tw:text-text-muted">
              Schedule Frequency
            </span>
            <div className="tw:mb-2 tw:flex tw:flex-wrap tw:gap-2">
              {CRON_PRESETS.map((preset) => (
                <button
                  key={preset.id}
                  type="button"
                  onClick={() => handleSelectPreset(preset)}
                  className={`tw:cursor-pointer tw:rounded-lg tw:border tw:px-3 tw:py-1.5 tw:text-xs tw:font-medium tw:transition-colors ${
                    presetId === preset.id
                      ? 'tw:border-primary tw:bg-primary/15 tw:text-primary'
                      : 'tw:border-border tw:bg-[var(--bg-elevated)] tw:text-text-muted tw:hover:text-text-main'
                  }`}
                >
                  {preset.label}
                </button>
              ))}
            </div>
            <label
              htmlFor="schedule-cron"
              className="tw:mb-1 tw:block tw:text-xs tw:text-text-muted"
            >
              Cron Expression (5-field standard cron)
            </label>
            <input
              id="schedule-cron"
              type="text"
              className={`${INPUT_CLASS} tw:font-mono`}
              value={cronExpression}
              onChange={(e) => handleCronChange(e.target.value)}
              placeholder="0 4 * * *"
              required
            />
          </div>

          <div className="tw:flex tw:flex-wrap tw:gap-5">
            <label className="tw:inline-flex tw:cursor-pointer tw:items-center tw:gap-2 tw:text-sm tw:text-text-main">
              <input
                type="checkbox"
                checked={enabled}
                onChange={(e) => setEnabled(e.target.checked)}
              />
              <span>Enabled</span>
            </label>
            <label className="tw:inline-flex tw:cursor-pointer tw:items-center tw:gap-2 tw:text-sm tw:text-text-main">
              <input
                type="checkbox"
                checked={onlyWhenOnline}
                onChange={(e) => setOnlyWhenOnline(e.target.checked)}
              />
              <span>Only run when server is online</span>
            </label>
          </div>

          <div className="tw:flex tw:flex-col tw:gap-2.5">
            <div className="tw:flex tw:items-center tw:justify-between">
              <span className="tw:text-sm tw:font-semibold tw:text-text-main">
                Task Chain ({tasks.length})
              </span>
              <Button
                type="button"
                variant="secondary"
                className="tw:px-3 tw:py-1 tw:text-xs"
                onClick={handleAddTask}
              >
                <Plus size={14} />
                Add Task
              </Button>
            </div>

            {tasks.map((task, idx) => (
              <div
                key={`task-${idx}`}
                className="tw:flex tw:flex-col tw:gap-2.5 tw:rounded-lg tw:border tw:border-border tw:bg-[var(--bg-elevated)]/60 tw:p-3"
              >
                <div className="tw:flex tw:items-center tw:justify-between tw:gap-2">
                  <span className="tw:font-mono tw:text-xs tw:font-semibold tw:text-primary">
                    Step #{idx + 1}
                  </span>
                  <div className="tw:flex tw:items-center tw:gap-1">
                    <button
                      type="button"
                      disabled={idx === 0}
                      onClick={() => handleMoveTask(idx, -1)}
                      aria-label={`Move task ${idx + 1} up`}
                      className="tw:flex tw:h-7 tw:w-7 tw:cursor-pointer tw:items-center tw:justify-center tw:rounded tw:border tw:border-border tw:bg-[var(--bg-input)] tw:text-text-muted tw:disabled:cursor-not-allowed tw:disabled:opacity-40 tw:hover:text-text-main"
                    >
                      <ArrowUp size={14} />
                    </button>
                    <button
                      type="button"
                      disabled={idx === tasks.length - 1}
                      onClick={() => handleMoveTask(idx, 1)}
                      aria-label={`Move task ${idx + 1} down`}
                      className="tw:flex tw:h-7 tw:w-7 tw:cursor-pointer tw:items-center tw:justify-center tw:rounded tw:border tw:border-border tw:bg-[var(--bg-input)] tw:text-text-muted tw:disabled:cursor-not-allowed tw:disabled:opacity-40 tw:hover:text-text-main"
                    >
                      <ArrowDown size={14} />
                    </button>
                    <button
                      type="button"
                      disabled={tasks.length <= 1}
                      onClick={() => handleRemoveTask(idx)}
                      aria-label={`Remove task ${idx + 1}`}
                      className="tw:flex tw:h-7 tw:w-7 tw:cursor-pointer tw:items-center tw:justify-center tw:rounded tw:border tw:border-border tw:bg-[var(--bg-input)] tw:text-text-muted tw:disabled:cursor-not-allowed tw:disabled:opacity-40 tw:hover:text-danger"
                    >
                      <Trash2 size={14} />
                    </button>
                  </div>
                </div>

                <div className="tw:grid tw:grid-cols-1 tw:gap-2.5 tw:sm:grid-cols-2">
                  <div>
                    <label
                      htmlFor={`task-action-${idx}`}
                      className="tw:mb-1 tw:block tw:text-xs tw:text-text-muted"
                    >
                      Action
                    </label>
                    <select
                      id={`task-action-${idx}`}
                      className={INPUT_CLASS}
                      value={task.action}
                      onChange={(e) =>
                        handleTaskChange(idx, {
                          action: e.target.value as ScheduleTaskAction,
                        })
                      }
                    >
                      {TASK_ACTION_OPTIONS.map((opt) => (
                        <option key={opt.value} value={opt.value}>
                          {opt.label}
                        </option>
                      ))}
                    </select>
                  </div>

                  <div>
                    <label
                      htmlFor={`task-payload-${idx}`}
                      className="tw:mb-1 tw:block tw:text-xs tw:text-text-muted"
                    >
                      {task.action === 'send_command'
                        ? 'Command'
                        : task.action === 'power_action'
                          ? 'Power Action'
                          : task.action === 'delay'
                            ? 'Seconds'
                            : 'Backup Name (Optional)'}
                    </label>
                    {task.action === 'power_action' ? (
                      <select
                        id={`task-payload-${idx}`}
                        className={INPUT_CLASS}
                        value={task.payload || 'restart'}
                        onChange={(e) =>
                          handleTaskChange(idx, { payload: e.target.value })
                        }
                      >
                        {POWER_ACTIONS.map((action) => (
                          <option key={action} value={action}>
                            {action}
                          </option>
                        ))}
                      </select>
                    ) : task.action === 'delay' ? (
                      <input
                        id={`task-payload-${idx}`}
                        type="number"
                        min={1}
                        step={1}
                        className={INPUT_CLASS}
                        value={task.payload}
                        onChange={(e) =>
                          handleTaskChange(idx, { payload: e.target.value })
                        }
                        placeholder="10"
                      />
                    ) : (
                      <input
                        id={`task-payload-${idx}`}
                        type="text"
                        className={INPUT_CLASS}
                        value={task.payload}
                        onChange={(e) =>
                          handleTaskChange(idx, { payload: e.target.value })
                        }
                        placeholder={
                          task.action === 'send_command'
                            ? 'say Server restarting soon'
                            : 'Optional backup name'
                        }
                      />
                    )}
                  </div>
                </div>

                <label className="tw:inline-flex tw:cursor-pointer tw:items-center tw:gap-2 tw:text-xs tw:text-text-muted">
                  <input
                    type="checkbox"
                    checked={task.continue_on_failure}
                    onChange={(e) =>
                      handleTaskChange(idx, {
                        continue_on_failure: e.target.checked,
                      })
                    }
                  />
                  <span>Continue chain if this task fails</span>
                </label>
              </div>
            ))}
          </div>

          <div className="tw:mt-2 tw:flex tw:justify-end tw:gap-2.5">
            <Button
              type="button"
              variant="secondary"
              onClick={() => setIsFormOpen(false)}
              disabled={isSaving}
            >
              Cancel
            </Button>
            <Button type="submit" disabled={isSaving}>
              {isSaving
                ? 'Saving...'
                : editingSchedule
                  ? 'Save Schedule'
                  : 'Create Schedule'}
            </Button>
          </div>
        </form>
      </Modal>

      <Modal
        isOpen={!!historySchedule}
        onClose={() => setHistorySchedule(null)}
        title={
          historySchedule
            ? `Run History: ${historySchedule.name}`
            : 'Run History'
        }
        contentClassName="tw:max-w-[720px]"
      >
        <div className="tw:flex tw:flex-col tw:gap-3">
          <div className="tw:flex tw:justify-end">
            <Button
              variant="secondary"
              className="tw:px-3 tw:py-1.5 tw:text-xs"
              disabled={loadingRuns || !historySchedule}
              onClick={() => historySchedule && void fetchRuns(historySchedule)}
            >
              <RefreshCw size={14} />
              Refresh
            </Button>
          </div>

          {runsError && (
            <div
              role="alert"
              className="tw:rounded-lg tw:border tw:border-red-500/30 tw:bg-red-500/10 tw:px-3 tw:py-2 tw:text-sm tw:text-[var(--badge-red-text)]"
            >
              {runsError}
            </div>
          )}

          {loadingRuns ? (
            <div className="tw:py-6 tw:text-center tw:text-sm tw:text-text-muted">
              Loading run history...
            </div>
          ) : runs.length === 0 ? (
            <div className="tw:py-6 tw:text-center tw:text-sm tw:text-text-muted">
              No runs recorded yet.
            </div>
          ) : (
            <div className="tw:overflow-x-auto">
              <table className="tw:w-full tw:border-collapse tw:text-sm tw:[&_th]:border-b tw:[&_th]:border-border tw:[&_th]:px-3 tw:[&_th]:py-2 tw:[&_th]:text-left tw:[&_th]:text-xs tw:[&_th]:font-semibold tw:[&_th]:text-text-muted tw:[&_th]:uppercase tw:[&_td]:border-b tw:[&_td]:border-border tw:[&_td]:px-3 tw:[&_td]:py-2.5 tw:[&_tr:last-child_td]:border-b-0">
                <thead>
                  <tr>
                    <th>Status</th>
                    <th>Trigger</th>
                    <th>Started</th>
                    <th>Finished</th>
                    <th>Tasks</th>
                    <th>Error</th>
                  </tr>
                </thead>
                <tbody>
                  {runs.map((run) => (
                    <tr key={run.id}>
                      <td>
                        <span
                          className={`tw:rounded-full tw:border tw:px-2 tw:py-0.5 tw:text-xs tw:font-medium tw:capitalize ${getStatusBadgeClasses(run.status)}`}
                        >
                          {run.status}
                        </span>
                      </td>
                      <td className="tw:capitalize tw:text-xs tw:text-text-muted">
                        {run.trigger}
                      </td>
                      <td className="tw:whitespace-nowrap tw:text-xs tw:text-text-muted">
                        {formatDateTime(run.started_at)}
                      </td>
                      <td className="tw:whitespace-nowrap tw:text-xs tw:text-text-muted">
                        {run.finished_at
                          ? formatDateTime(run.finished_at)
                          : '-'}
                      </td>
                      <td className="tw:text-xs">{run.tasks_executed}</td>
                      <td className="tw:max-w-[200px] tw:truncate tw:text-xs tw:text-[var(--badge-red-text)]">
                        {run.error_message || '-'}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </div>
      </Modal>

      <ConfirmationModal
        isOpen={!!scheduleToDelete}
        onClose={() => setScheduleToDelete(null)}
        onConfirm={handleConfirmDelete}
        title="Delete Schedule"
        message={
          scheduleToDelete
            ? `Are you sure you want to delete "${scheduleToDelete.name}"?`
            : ''
        }
        confirmText="Delete"
        isDangerous
      />
    </div>
  );
};
