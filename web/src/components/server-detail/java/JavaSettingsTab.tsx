import {
  Ban,
  CircleHelp,
  Download,
  Gamepad2,
  Gauge,
  LoaderCircle,
  Settings2,
  Shield,
  Trash2,
  Upload,
} from 'lucide-react';
import { v4 as uuidv4 } from 'uuid';

import type { ChangeEvent } from 'react';
import React, { useCallback, useEffect, useRef, useState } from 'react';

import { useUploads } from '../../../context/UploadContext';
import { usePluginJob } from '../../../hooks/usePluginJob';
import { api } from '../../../services/api';
import { pluginsApi } from '../../../services/plugins';
import type {
  Server,
  ServerSettings,
  ServerVersionUpdateResult,
} from '../../../types';
import { getApiErrorMessage } from '../../../utils/apiError';
import {
  FALLBACK_RAM_MAX_MB,
  MANAGED_JAVA_VERSIONS,
  RAM_MIN_MB,
  clampRamAllocation,
  isFutureMinecraftVersion,
  normalizeServerSettings,
  readIntPropertyFromContent,
  upsertPropertyLine,
} from '../../../utils/serverDetail';
import { Button } from '../../ui/Button';
import { Input, Select } from '../../ui/FormField';
import { Modal } from '../../ui/Modal';

const SETTINGS_TOGGLE_CLASS =
  'tw:flex tw:cursor-pointer tw:items-center tw:gap-2.5 tw:rounded-lg tw:border tw:border-border tw:bg-bg-dark/40 tw:px-3 tw:py-2.5 tw:text-sm tw:text-text-main tw:transition-colors tw:hover:border-primary/40';

interface JavaSettingsTabProps {
  server: Server;
  canEditSettings: boolean;
  isServerStopped: boolean;
  serverIconVersion: number;
  onIconUpdated: () => void;
  onIconRemoved: () => void;
  onRefreshServer: () => Promise<boolean>;
  isDeletingServer: boolean;
  onOpenDeleteModal: () => void;
}

export const JavaSettingsTab: React.FC<JavaSettingsTabProps> = ({
  server,
  canEditSettings,
  isServerStopped,
  serverIconVersion,
  onIconUpdated,
  onIconRemoved,
  onRefreshServer,
  isDeletingServer,
  onOpenDeleteModal,
}) => {
  const { enqueueUpload } = useUploads();

  const [settingsDraft, setSettingsDraft] = useState<ServerSettings | null>(
    null,
  );
  const [settingsSnapshot, setSettingsSnapshot] =
    useState<ServerSettings | null>(null);
  const [isLoadingSettings, setIsLoadingSettings] = useState(false);
  const [isSavingSettings, setIsSavingSettings] = useState(false);
  const [systemMemoryMb, setSystemMemoryMb] = useState<number | null>(null);
  const [isSettingsModalOpen, setIsSettingsModalOpen] = useState(false);
  const [settingsModalTitle, setSettingsModalTitle] = useState('');
  const [settingsModalMessage, setSettingsModalMessage] = useState('');
  const [selectedSettingsIcon, setSelectedSettingsIcon] = useState<File | null>(
    null,
  );
  const [settingsIconPreview, setSettingsIconPreview] = useState<string | null>(
    null,
  );
  const [settingsIconError, setSettingsIconError] = useState(false);
  const [isUploadingSettingsIcon, setIsUploadingSettingsIcon] = useState(false);
  const [isRemovingSettingsIcon, setIsRemovingSettingsIcon] = useState(false);
  const [isIconUploadModalOpen, setIsIconUploadModalOpen] = useState(false);
  const [iconUploadModalTitle, setIconUploadModalTitle] = useState('');
  const [iconUploadModalMessage, setIconUploadModalMessage] = useState('');
  const [versionOptions, setVersionOptions] = useState<string[]>([]);
  const [selectedVersion, setSelectedVersion] = useState('');
  const [isUpdatingVersion, setIsUpdatingVersion] = useState(false);
  const [versionUpdateJobId, setVersionUpdateJobId] = useState<string | null>(
    null,
  );
  const [isCancellingVersionUpdate, setIsCancellingVersionUpdate] =
    useState(false);
  const [versionUpdateCancelRequested, setVersionUpdateCancelRequested] =
    useState(false);
  const [isVersionUpdateModalOpen, setIsVersionUpdateModalOpen] =
    useState(false);
  const [versionUpdateModalTitle, setVersionUpdateModalTitle] = useState('');
  const [versionUpdateResult, setVersionUpdateResult] =
    useState<ServerVersionUpdateResult | null>(null);
  const [versionUpdateError, setVersionUpdateError] = useState('');

  const settingsIconInputRef = useRef<HTMLInputElement>(null);
  const versionUpdateRequestRef = useRef<{
    serverId: string;
    version: string;
    requestId: string;
  } | null>(null);

  const canApplySettings = canEditSettings && isServerStopped;
  const supportsAddons =
    server.loader !== '' && server.loader.toLowerCase() !== 'vanilla';

  useEffect(() => {
    const resetSettingsIconState = window.setTimeout(() => {
      setSelectedSettingsIcon(null);
      setSettingsIconPreview(null);
      setSettingsIconError(false);
    }, 0);

    return () => window.clearTimeout(resetSettingsIconState);
  }, [server.id]);

  const fetchSettingsData = useCallback(async () => {
    if (!canEditSettings) return;
    try {
      setIsLoadingSettings(true);
      const [settingsRes, versionsRes, resourcesRes] = await Promise.all([
        api.getServerSettings(server.id),
        api.getServerVersionOptions(server.id),
        api.getSystemResources().catch(() => null),
      ]);
      const maxRamMb = resourcesRes?.data.totalMemoryMb ?? settingsRes.data.ram;
      if (resourcesRes) {
        setSystemMemoryMb(resourcesRes.data.totalMemoryMb);
      }
      let normalizedSettings = normalizeServerSettings(
        settingsRes.data,
        maxRamMb,
      );
      if (
        !Number.isFinite(settingsRes.data.spawnProtection) ||
        (settingsRes.data.spawnProtection ?? -1) < 0
      ) {
        try {
          const fileRes = await api.getFileContent(
            server.id,
            '/server.properties',
          );
          const rawContent = String(fileRes.data ?? '');
          const fromFile = readIntPropertyFromContent(
            rawContent,
            'spawn-protection',
          );
          if (fromFile !== null && fromFile >= 0) {
            normalizedSettings = {
              ...normalizedSettings,
              spawnProtection: fromFile,
            };
          }
        } catch (err) {
          console.debug(
            'Unable to read spawn-protection from server.properties fallback:',
            err,
          );
        }
      }
      const currentVersion = settingsRes.data.version || '';
      const futureVersions = (versionsRes.data.versions || []).filter(
        (version) => isFutureMinecraftVersion(version, currentVersion),
      );
      setSettingsSnapshot(normalizedSettings);
      setSettingsDraft(normalizedSettings);
      setVersionOptions(futureVersions);
      setSelectedVersion(futureVersions[0] || '');
    } catch (err) {
      console.error('Failed to load server settings:', err);
    } finally {
      setIsLoadingSettings(false);
    }
  }, [canEditSettings, server.id]);

  useEffect(() => {
    if (!canEditSettings) return;

    const fetchSettingsTimeout = window.setTimeout(() => {
      void fetchSettingsData();
    }, 0);

    return () => window.clearTimeout(fetchSettingsTimeout);
  }, [canEditSettings, fetchSettingsData]);

  const onVersionUpdateJobSucceeded = useCallback(
    (_serverId: string) => void onRefreshServer(),
    [onRefreshServer],
  );
  const { job: versionUpdateJob, pollError: versionUpdatePollError } =
    usePluginJob(versionUpdateJobId, onVersionUpdateJobSucceeded);

  useEffect(() => {
    if (!versionUpdateJob || versionUpdateJob.state === 'running') return;

    versionUpdateRequestRef.current = null;
    setIsUpdatingVersion(false);
    setIsCancellingVersionUpdate(false);
    setVersionUpdateCancelRequested(false);
    const result = versionUpdateJob.result as
      ServerVersionUpdateResult | undefined;
    if (versionUpdateJob.state === 'succeeded' && result?.version) {
      setVersionUpdateModalTitle('Version Updated');
      setVersionUpdateError('');
      setVersionUpdateResult(result);
      void Promise.all([onRefreshServer(), fetchSettingsData()]);
      return;
    }

    const recovery = result?.reconciliationRequired
      ? ' The automatic backup could not be restored; inspect the server and backup before retrying.'
      : result?.restored
        ? ' The pre-update backup was restored.'
        : '';
    setVersionUpdateModalTitle('Version Update Failed');
    setVersionUpdateError(
      `${versionUpdateJob.error || 'The operation did not complete.'}${recovery}`,
    );
    if (result?.restored || result?.reconciliationRequired) {
      void Promise.all([onRefreshServer(), fetchSettingsData()]);
    }
  }, [fetchSettingsData, onRefreshServer, versionUpdateJob]);

  const ramAllocationMaxMb = Math.max(
    RAM_MIN_MB,
    systemMemoryMb ?? server.ram ?? settingsDraft?.ram ?? FALLBACK_RAM_MAX_MB,
  );

  const updateSettingsField = <K extends keyof ServerSettings>(
    field: K,
    value: ServerSettings[K],
  ) => {
    setSettingsDraft((prev) => {
      if (!prev) return prev;

      return {
        ...prev,
        [field]:
          field === 'ram'
            ? clampRamAllocation(Number(value), ramAllocationMaxMb)
            : value,
      };
    });
  };

  const handleSaveSettings = async () => {
    if (!settingsDraft) return;
    try {
      setIsSavingSettings(true);
      const expectedSpawnProtection = settingsDraft.spawnProtection;
      await api.updateServerSettings(server.id, settingsDraft);

      try {
        const refreshed = await api.getServerSettings(server.id);
        const normalized = normalizeServerSettings(
          refreshed.data,
          systemMemoryMb ?? undefined,
        );
        if (normalized.spawnProtection !== expectedSpawnProtection) {
          const fileRes = await api.getFileContent(
            server.id,
            '/server.properties',
          );
          const rawContent = String(fileRes.data ?? '');
          const patched = upsertPropertyLine(
            rawContent,
            'spawn-protection',
            String(expectedSpawnProtection),
          );
          if (patched !== rawContent) {
            await api.saveFileContent(server.id, '/server.properties', patched);
          }
        }
      } catch (err) {
        console.warn(
          'Unable to verify spawn-protection via settings API, skipping fallback patch:',
          err,
        );
      }

      await Promise.all([onRefreshServer(), fetchSettingsData()]);
      setSettingsModalTitle('Settings Saved');
      setSettingsModalMessage('Settings saved successfully.');
      setIsSettingsModalOpen(true);
    } catch (err) {
      console.error('Failed to save settings:', err);
      setSettingsModalTitle('Save Failed');
      setSettingsModalMessage(
        getApiErrorMessage(err, 'Failed to save settings.'),
      );
      setIsSettingsModalOpen(true);
    } finally {
      setIsSavingSettings(false);
    }
  };

  const handleSettingsIconSelected = (e: ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;

    setSelectedSettingsIcon(file);
    const reader = new FileReader();
    reader.onloadend = () => {
      setSettingsIconPreview(reader.result as string);
      setSettingsIconError(false);
    };
    reader.readAsDataURL(file);
  };

  const handleUploadSettingsIcon = async () => {
    if (!selectedSettingsIcon) return;
    const file = selectedSettingsIcon;
    try {
      setIsUploadingSettingsIcon(true);
      await enqueueUpload(
        {
          file,
          name: file.name,
          target: { kind: 'server-icon', serverId: server.id },
          contentType: file.type,
        },
        {
          onComplete: () => {
            setIsUploadingSettingsIcon(false);
            onIconUpdated();
            setSettingsIconError(false);
            setIconUploadModalTitle('Icon Updated');
            setIconUploadModalMessage('Server icon uploaded successfully.');
            setIsIconUploadModalOpen(true);
          },
          onError: (message) => {
            setIsUploadingSettingsIcon(false);
            setIconUploadModalTitle('Icon Upload Failed');
            setIconUploadModalMessage(message);
            setIsIconUploadModalOpen(true);
          },
        },
      );
      setSelectedSettingsIcon(null);
      setSettingsIconPreview(null);
      if (settingsIconInputRef.current) {
        settingsIconInputRef.current.value = '';
      }
    } catch (err) {
      console.error('Failed to upload server icon:', err);
      setIconUploadModalTitle('Icon Upload Failed');
      setIconUploadModalMessage(
        getApiErrorMessage(err, 'Failed to upload server icon.'),
      );
      setIsIconUploadModalOpen(true);
      setIsUploadingSettingsIcon(false);
    }
  };

  const handleRemoveSettingsIcon = async () => {
    if (selectedSettingsIcon && settingsIconError) {
      setSelectedSettingsIcon(null);
      setSettingsIconPreview(null);
      if (settingsIconInputRef.current) {
        settingsIconInputRef.current.value = '';
      }
      return;
    }
    try {
      setIsRemovingSettingsIcon(true);
      await api.deleteServerIcon(server.id);
      setSelectedSettingsIcon(null);
      setSettingsIconPreview(null);
      if (settingsIconInputRef.current) {
        settingsIconInputRef.current.value = '';
      }
      onIconRemoved();
      setSettingsIconError(true);
      setIconUploadModalTitle('Icon Removed');
      setIconUploadModalMessage('Server icon removed successfully.');
      setIsIconUploadModalOpen(true);
    } catch (err) {
      console.error('Failed to remove server icon:', err);
      setIconUploadModalTitle('Icon Removal Failed');
      setIconUploadModalMessage(
        getApiErrorMessage(err, 'Failed to remove server icon.'),
      );
      setIsIconUploadModalOpen(true);
    } finally {
      setIsRemovingSettingsIcon(false);
    }
  };

  const handleVersionUpdate = async () => {
    if (!selectedVersion) return;
    let acceptedAsyncJob = false;
    try {
      setVersionUpdateResult(null);
      setVersionUpdateError('');
      setVersionUpdateJobId(null);
      setVersionUpdateCancelRequested(false);
      setVersionUpdateModalTitle('Updating Server Version');
      setIsVersionUpdateModalOpen(true);
      setIsUpdatingVersion(true);
      if (
        versionUpdateRequestRef.current?.serverId !== server.id ||
        versionUpdateRequestRef.current?.version !== selectedVersion
      ) {
        versionUpdateRequestRef.current = {
          serverId: server.id,
          version: selectedVersion,
          requestId: uuidv4(),
        };
      }
      const result = await api.updateServerVersion(server.id, {
        version: selectedVersion,
        includeDependencies: true,
        requestId: versionUpdateRequestRef.current.requestId,
      });
      if ('id' in result.data && 'status' in result.data) {
        acceptedAsyncJob = true;
        setVersionUpdateJobId(result.data.id);
        return;
      }
      await Promise.all([onRefreshServer(), fetchSettingsData()]);
      versionUpdateRequestRef.current = null;
      setVersionUpdateModalTitle('Version Updated');
      setVersionUpdateResult(result.data);
    } catch (err) {
      console.error('Failed to update server version:', err);
      setVersionUpdateModalTitle('Version Update Failed');
      setVersionUpdateError(
        getApiErrorMessage(err, 'Failed to update server version.'),
      );
    } finally {
      if (!acceptedAsyncJob) setIsUpdatingVersion(false);
    }
  };

  const handleCancelVersionUpdate = async () => {
    if (!versionUpdateJobId || isCancellingVersionUpdate) return;
    try {
      setIsCancellingVersionUpdate(true);
      await pluginsApi.cancelJob(versionUpdateJobId);
      setVersionUpdateCancelRequested(true);
    } catch (err) {
      setVersionUpdateError(
        getApiErrorMessage(
          err,
          'Cancellation could not be confirmed. The update may have completed; keep this window open while its state is checked.',
        ),
      );
    } finally {
      setIsCancellingVersionUpdate(false);
    }
  };

  const renderVersionUpdateProgress = () => (
    <div className="tw:flex tw:flex-col tw:items-center tw:gap-4 tw:text-center">
      <div className="tw:grid tw:h-14 tw:w-14 tw:place-items-center tw:rounded-[18px] tw:border tw:border-white/12 tw:bg-blue-600/18 tw:text-blue-300">
        <LoaderCircle size={28} className="tw:animate-spin" />
      </div>
      <div>
        <strong className="tw:block tw:text-base tw:text-slate-50">
          Updating to {selectedVersion}
        </strong>
        <p className="tw:mb-0 tw:mt-1.5 tw:text-slate-300">
          {supportsAddons
            ? 'Creating a backup, updating the server, and checking addons.'
            : 'Creating a backup and updating the server.'}
        </p>
      </div>
      {versionUpdateJob && (
        <div className="tw:w-full tw:text-left">
          <div
            aria-label="Version update progress"
            aria-valuemax={100}
            aria-valuemin={0}
            aria-valuenow={Math.round(versionUpdateJob.progress ?? 0)}
            className="tw:h-2 tw:overflow-hidden tw:rounded-full tw:bg-slate-700"
            role="progressbar"
          >
            <div
              className="tw:h-full tw:bg-blue-400 tw:transition-[width]"
              style={{ width: `${versionUpdateJob.progress ?? 0}%` }}
            />
          </div>
          <p className="tw:mb-0 tw:mt-1.5 tw:text-sm tw:text-slate-300">
            {versionUpdateCancelRequested
              ? 'Cancellation requested; waiting for safe restoration.'
              : versionUpdatePollError ||
                versionUpdateJob.message ||
                'Waiting for update progress.'}
          </p>
        </div>
      )}
      {versionUpdateError && (
        <p
          className="tw:m-0 tw:text-left tw:text-sm tw:text-red-300"
          role="alert"
        >
          {versionUpdateError}
        </p>
      )}
      <div className="tw:grid tw:w-full tw:gap-2">
        <span className="tw:relative tw:rounded-xl tw:border tw:border-slate-400/18 tw:bg-slate-900/42 tw:px-3 tw:py-2.5 tw:pl-[34px] tw:text-left tw:text-blue-100 tw:before:absolute tw:before:left-3 tw:before:top-1/2 tw:before:h-2 tw:before:w-2 tw:before:-translate-y-1/2 tw:before:rounded-full tw:before:bg-blue-400 tw:before:shadow-[0_0_0_4px_rgba(96,165,250,0.16)]">
          Backup server files
        </span>
        <span className="tw:relative tw:rounded-xl tw:border tw:border-slate-400/18 tw:bg-slate-900/42 tw:px-3 tw:py-2.5 tw:pl-[34px] tw:text-left tw:text-blue-100 tw:before:absolute tw:before:left-3 tw:before:top-1/2 tw:before:h-2 tw:before:w-2 tw:before:-translate-y-1/2 tw:before:rounded-full tw:before:bg-blue-400 tw:before:shadow-[0_0_0_4px_rgba(96,165,250,0.16)]">
          Install new server version
        </span>
        {supportsAddons && (
          <span className="tw:relative tw:rounded-xl tw:border tw:border-slate-400/18 tw:bg-slate-900/42 tw:px-3 tw:py-2.5 tw:pl-[34px] tw:text-left tw:text-blue-100 tw:before:absolute tw:before:left-3 tw:before:top-1/2 tw:before:h-2 tw:before:w-2 tw:before:-translate-y-1/2 tw:before:rounded-full tw:before:bg-blue-400 tw:before:shadow-[0_0_0_4px_rgba(96,165,250,0.16)]">
            Update or disable incompatible addons
          </span>
        )}
      </div>
    </div>
  );

  const renderVersionUpdateResult = () => {
    if (!versionUpdateResult) return null;
    const addons = versionUpdateResult.addons;
    const updatedCount = addons?.updated.length ?? 0;
    const disabledCount = addons?.disabled.length ?? 0;
    const failedCount = addons?.failed.length ?? 0;

    return (
      <div className="tw:flex tw:flex-col tw:gap-4">
        <div className="tw:flex tw:items-start tw:gap-3 tw:rounded-2xl tw:border tw:border-green-500/25 tw:bg-green-500/12 tw:p-3.5 tw:text-green-300">
          <Shield size={22} />
          <div>
            <strong className="tw:block tw:text-slate-50">
              Server updated to {versionUpdateResult.version}
            </strong>
            <span className="tw:mt-[3px] tw:block tw:text-slate-300">
              Backup created before applying changes.
            </span>
          </div>
        </div>
        <div className="tw:grid tw:gap-1.5 tw:rounded-[14px] tw:border tw:border-slate-400/16 tw:bg-slate-900/38 tw:p-3">
          <span className="tw:text-[0.76rem] tw:font-bold tw:tracking-[0.08em] tw:text-slate-400 tw:uppercase">
            Backup
          </span>
          <code className="tw:break-words tw:text-sky-100">
            {versionUpdateResult.backupName}
          </code>
        </div>
        {supportsAddons && (
          <div className="tw:grid tw:grid-cols-3 tw:gap-2.5 tw:max-[480px]:grid-cols-1">
            <div className="tw:rounded-[14px] tw:border tw:border-slate-400/16 tw:bg-slate-900/38 tw:p-3">
              <strong className="tw:block tw:text-xl tw:text-slate-50">
                {updatedCount}
              </strong>
              <span className="tw:mt-[3px] tw:block tw:text-[0.78rem] tw:text-slate-400">
                Addons updated
              </span>
            </div>
            <div className="tw:rounded-[14px] tw:border tw:border-slate-400/16 tw:bg-slate-900/38 tw:p-3">
              <strong className="tw:block tw:text-xl tw:text-slate-50">
                {disabledCount}
              </strong>
              <span className="tw:mt-[3px] tw:block tw:text-[0.78rem] tw:text-slate-400">
                Addons disabled
              </span>
            </div>
            <div className="tw:rounded-[14px] tw:border tw:border-slate-400/16 tw:bg-slate-900/38 tw:p-3">
              <strong className="tw:block tw:text-xl tw:text-slate-50">
                {failedCount}
              </strong>
              <span className="tw:mt-[3px] tw:block tw:text-[0.78rem] tw:text-slate-400">
                Addon failures
              </span>
            </div>
          </div>
        )}
        {failedCount > 0 && addons && (
          <div className="tw:grid tw:gap-2">
            {addons.failed.slice(0, 3).map((failure) => (
              <p
                key={failure.id}
                className="tw:m-0 tw:rounded-xl tw:bg-red-400/12 tw:p-2.5 tw:text-red-200"
              >
                <strong>{failure.name || failure.id}:</strong> {failure.reason}
              </p>
            ))}
          </div>
        )}
      </div>
    );
  };

  return (
    <>
      <div className="tw:flex tw:flex-col tw:gap-4">
        {!canEditSettings && (
          <div className="tw:box-border tw:min-w-0 tw:rounded-[14px] tw:border tw:border-border tw:bg-bg-card tw:p-3.5 tw:[&_h2]:mt-0 tw:[&_h2]:mb-2">
            <h2>Server Settings</h2>
            <p>Only admins can edit server settings.</p>
          </div>
        )}
        {canEditSettings && (isLoadingSettings || !settingsDraft) && (
          <div className="tw:box-border tw:min-w-0 tw:rounded-[14px] tw:border tw:border-border tw:bg-bg-card tw:p-3.5 tw:[&_h2]:mt-0 tw:[&_h2]:mb-2">
            <p>Loading settings...</p>
          </div>
        )}
        {canEditSettings && !isLoadingSettings && settingsDraft && (
          <>
            <div className="tw:overflow-hidden tw:rounded-xl tw:border tw:border-border tw:bg-bg-card">
              <div className="tw:grid tw:grid-cols-1 tw:divide-y tw:divide-border tw:xl:grid-cols-2 tw:xl:divide-x tw:xl:divide-y-0">
                <div className="tw:flex tw:flex-col tw:gap-4 tw:p-5">
                  <div className="tw:flex tw:items-center tw:gap-3">
                    <div className="tw:flex tw:h-9 tw:w-9 tw:shrink-0 tw:items-center tw:justify-center tw:rounded-lg tw:border tw:border-primary/25 tw:bg-primary/10 tw:text-primary">
                      <Gamepad2 size={18} />
                    </div>
                    <div>
                      <h3 className="tw:m-0 tw:text-base tw:font-semibold tw:text-text-main">
                        Gameplay
                      </h3>
                      <p className="tw:m-0 tw:text-xs tw:text-text-muted">
                        General gameplay settings
                      </p>
                    </div>
                  </div>

                  <div className="tw:grid tw:grid-cols-1 tw:gap-3.5 tw:sm:grid-cols-2">
                    <label className="tw:flex tw:flex-col tw:gap-1.5 tw:sm:col-span-2">
                      <span className="tw:inline-flex tw:items-center tw:gap-1.5 tw:text-xs tw:font-medium tw:text-text-muted">
                        Server Name
                        <span title="Display name used across NaviServer.">
                          <CircleHelp size={13} />
                        </span>
                      </span>
                      <Input
                        value={settingsDraft.name}
                        onChange={(e) =>
                          updateSettingsField('name', e.target.value)
                        }
                        disabled={!canApplySettings}
                        minLength={3}
                        maxLength={64}
                      />
                    </label>

                    <label className="tw:flex tw:flex-col tw:gap-1.5">
                      <span className="tw:inline-flex tw:items-center tw:gap-1.5 tw:text-xs tw:font-medium tw:text-text-muted">
                        Game Mode
                        <span title="Default game mode for new players.">
                          <CircleHelp size={13} />
                        </span>
                      </span>
                      <Select
                        value={settingsDraft.gamemode}
                        onChange={(e) =>
                          updateSettingsField(
                            'gamemode',
                            e.target.value as ServerSettings['gamemode'],
                          )
                        }
                        disabled={!canApplySettings}
                      >
                        <option value="survival">Survival</option>
                        <option value="creative">Creative</option>
                        <option value="adventure">Adventure</option>
                        <option value="spectator">Spectator</option>
                      </Select>
                    </label>

                    <label className="tw:flex tw:flex-col tw:gap-1.5">
                      <span className="tw:inline-flex tw:items-center tw:gap-1.5 tw:text-xs tw:font-medium tw:text-text-muted">
                        Difficulty
                        <span title="World difficulty level.">
                          <CircleHelp size={13} />
                        </span>
                      </span>
                      <Select
                        value={settingsDraft.difficulty}
                        onChange={(e) =>
                          updateSettingsField(
                            'difficulty',
                            e.target.value as ServerSettings['difficulty'],
                          )
                        }
                        disabled={!canApplySettings}
                      >
                        <option value="peaceful">Peaceful</option>
                        <option value="easy">Easy</option>
                        <option value="normal">Normal</option>
                        <option value="hard">Hard</option>
                      </Select>
                    </label>

                    <label className="tw:flex tw:flex-col tw:gap-1.5 tw:sm:col-span-2">
                      <span className="tw:inline-flex tw:items-center tw:gap-1.5 tw:text-xs tw:font-medium tw:text-text-muted">
                        Server Message (MOTD)
                        <span title="Server list message players see.">
                          <CircleHelp size={13} />
                        </span>
                      </span>
                      <Input
                        value={settingsDraft.motd}
                        onChange={(e) =>
                          updateSettingsField('motd', e.target.value)
                        }
                        disabled={!canApplySettings}
                      />
                    </label>

                    <label className="tw:flex tw:flex-col tw:gap-1.5 tw:sm:col-span-2">
                      <span className="tw:inline-flex tw:items-center tw:gap-1.5 tw:text-xs tw:font-medium tw:text-text-muted">
                        Spawn Protection
                        <span title="Spawn protection radius in blocks. Set 0 to disable.">
                          <CircleHelp size={13} />
                        </span>
                      </span>
                      <Input
                        type="number"
                        min={0}
                        value={settingsDraft.spawnProtection ?? 16}
                        onChange={(e) =>
                          updateSettingsField(
                            'spawnProtection',
                            Math.max(0, Number(e.target.value)),
                          )
                        }
                        disabled={!canApplySettings}
                      />
                    </label>

                    <div className="tw:grid tw:grid-cols-1 tw:gap-2 tw:pt-1 tw:sm:col-span-2 tw:sm:grid-cols-2">
                      <label
                        className={`${SETTINGS_TOGGLE_CLASS} tw:sm:col-span-2`}
                      >
                        <input
                          type="checkbox"
                          checked={settingsDraft.onlineMode}
                          onChange={(e) =>
                            updateSettingsField('onlineMode', e.target.checked)
                          }
                          disabled={!canApplySettings}
                        />
                        <span title="Verify player accounts with Mojang/Microsoft authentication.">
                          Online Mode
                        </span>
                      </label>

                      <label className={SETTINGS_TOGGLE_CLASS}>
                        <input
                          type="checkbox"
                          checked={settingsDraft.pvp}
                          onChange={(e) =>
                            updateSettingsField('pvp', e.target.checked)
                          }
                          disabled={!canApplySettings}
                        />
                        <span>Enable PvP</span>
                      </label>

                      <label className={SETTINGS_TOGGLE_CLASS}>
                        <input
                          type="checkbox"
                          checked={settingsDraft.allowFlight}
                          onChange={(e) =>
                            updateSettingsField('allowFlight', e.target.checked)
                          }
                          disabled={!canApplySettings}
                        />
                        <span>Allow Flying</span>
                      </label>

                      <label className={SETTINGS_TOGGLE_CLASS}>
                        <input
                          type="checkbox"
                          checked={settingsDraft.enableCommandBlock}
                          onChange={(e) =>
                            updateSettingsField(
                              'enableCommandBlock',
                              e.target.checked,
                            )
                          }
                          disabled={!canApplySettings}
                        />
                        <span>Enable Command Blocks</span>
                      </label>

                      <label className={SETTINGS_TOGGLE_CLASS}>
                        <input
                          type="checkbox"
                          checked={settingsDraft.hardcore}
                          onChange={(e) =>
                            updateSettingsField('hardcore', e.target.checked)
                          }
                          disabled={!canApplySettings}
                        />
                        <span>Hardcore Mode</span>
                      </label>

                      <label className={SETTINGS_TOGGLE_CLASS}>
                        <input
                          type="checkbox"
                          checked={Boolean(settingsDraft.whiteList)}
                          onChange={(e) =>
                            updateSettingsField('whiteList', e.target.checked)
                          }
                          disabled={!canApplySettings}
                        />
                        <span title="Only allow players listed in whitelist.json to join.">
                          Whitelist
                        </span>
                      </label>

                      <label className={SETTINGS_TOGGLE_CLASS}>
                        <input
                          type="checkbox"
                          checked={Boolean(settingsDraft.enforceWhitelist)}
                          onChange={(e) =>
                            updateSettingsField(
                              'enforceWhitelist',
                              e.target.checked,
                            )
                          }
                          disabled={!canApplySettings}
                        />
                        <span title="Kick online players who are not on the whitelist when it is reloaded.">
                          Enforce Whitelist
                        </span>
                      </label>
                    </div>
                  </div>
                </div>

                <div className="tw:flex tw:flex-col tw:gap-4 tw:p-5">
                  <div className="tw:flex tw:items-center tw:gap-3">
                    <div className="tw:flex tw:h-9 tw:w-9 tw:shrink-0 tw:items-center tw:justify-center tw:rounded-lg tw:border tw:border-primary/25 tw:bg-primary/10 tw:text-primary">
                      <Gauge size={18} />
                    </div>
                    <div>
                      <h3 className="tw:m-0 tw:text-base tw:font-semibold tw:text-text-main">
                        Performance
                      </h3>
                      <p className="tw:m-0 tw:text-xs tw:text-text-muted">
                        Optimize server performance settings
                      </p>
                    </div>
                  </div>

                  <div className="tw:grid tw:grid-cols-1 tw:gap-3.5 tw:sm:grid-cols-2">
                    <label className="tw:flex tw:flex-col tw:gap-1.5">
                      <span className="tw:inline-flex tw:items-center tw:gap-1.5 tw:text-xs tw:font-medium tw:text-text-muted">
                        Max Players
                        <span title="Maximum connected players.">
                          <CircleHelp size={13} />
                        </span>
                      </span>
                      <Input
                        type="number"
                        min={1}
                        max={1000}
                        value={settingsDraft.maxPlayers}
                        onChange={(e) =>
                          updateSettingsField(
                            'maxPlayers',
                            Math.max(1, Number(e.target.value)),
                          )
                        }
                        disabled={!canApplySettings}
                      />
                    </label>

                    <label className="tw:flex tw:flex-col tw:gap-1.5">
                      <span className="tw:inline-flex tw:items-center tw:gap-1.5 tw:text-xs tw:font-medium tw:text-text-muted">
                        View Distance
                        <span title="Chunks sent to players.">
                          <CircleHelp size={13} />
                        </span>
                      </span>
                      <Input
                        type="number"
                        min={2}
                        max={32}
                        value={settingsDraft.viewDistance}
                        onChange={(e) =>
                          updateSettingsField(
                            'viewDistance',
                            Math.max(2, Number(e.target.value)),
                          )
                        }
                        disabled={!canApplySettings}
                      />
                    </label>

                    <label className="tw:flex tw:flex-col tw:gap-1.5">
                      <span className="tw:inline-flex tw:items-center tw:gap-1.5 tw:text-xs tw:font-medium tw:text-text-muted">
                        Simulation Distance
                        <span title="Chunks actively simulated.">
                          <CircleHelp size={13} />
                        </span>
                      </span>
                      <Input
                        type="number"
                        min={2}
                        max={32}
                        value={settingsDraft.simulationDistance}
                        onChange={(e) =>
                          updateSettingsField(
                            'simulationDistance',
                            Math.max(2, Number(e.target.value)),
                          )
                        }
                        disabled={!canApplySettings}
                      />
                    </label>

                    <label className="tw:flex tw:flex-col tw:gap-1.5">
                      <span className="tw:inline-flex tw:items-center tw:gap-1.5 tw:text-xs tw:font-medium tw:text-text-muted">
                        RAM Allocation (MB)
                      </span>
                      <Input
                        type="number"
                        min={RAM_MIN_MB}
                        max={ramAllocationMaxMb}
                        step={256}
                        value={settingsDraft.ram}
                        onChange={(e) =>
                          updateSettingsField('ram', Number(e.target.value))
                        }
                        disabled={!canApplySettings}
                      />
                    </label>

                    <label className="tw:flex tw:flex-col tw:gap-1.5 tw:sm:col-span-2">
                      <span className="tw:inline-flex tw:items-center tw:gap-1.5 tw:text-xs tw:font-medium tw:text-text-muted">
                        Java Version
                        <span title="Java runtime used by this server and its managed loader operations.">
                          <CircleHelp size={13} />
                        </span>
                      </span>
                      <Select
                        value={settingsDraft.javaVersion}
                        onChange={(e) =>
                          updateSettingsField(
                            'javaVersion',
                            Number(e.target.value),
                          )
                        }
                        disabled={!canApplySettings}
                      >
                        <option value={0}>
                          Automatic
                          {settingsDraft.requiredJavaVersion > 0
                            ? ` (Java ${settingsDraft.requiredJavaVersion})`
                            : ''}
                        </option>
                        {MANAGED_JAVA_VERSIONS.map((version) => (
                          <option key={version} value={version}>
                            Java {version}
                          </option>
                        ))}
                      </Select>
                      {settingsDraft.javaVersion > 0 &&
                        settingsDraft.requiredJavaVersion > 0 &&
                        settingsDraft.javaVersion <
                          settingsDraft.requiredJavaVersion && (
                          <span className="tw:text-xs tw:text-[var(--badge-amber-text)]">
                            Java {settingsDraft.javaVersion} is below the
                            required Java {settingsDraft.requiredJavaVersion}{' '}
                            version and may fail to start this server.
                          </span>
                        )}
                    </label>
                  </div>
                </div>
              </div>

              <div className="tw:flex tw:flex-wrap tw:items-center tw:justify-between tw:gap-3 tw:border-t tw:border-border tw:bg-bg-dark/40 tw:px-5 tw:py-3.5">
                <div className="tw:text-xs tw:text-text-muted">
                  {!isServerStopped ? (
                    <span className="tw:font-medium tw:text-[var(--badge-amber-text)]">
                      Stop the server first to modify gameplay or performance
                      settings.
                    </span>
                  ) : settingsSnapshot &&
                    JSON.stringify(settingsSnapshot) !==
                      JSON.stringify(settingsDraft) ? (
                    <span className="tw:font-medium tw:text-primary">
                      Unsaved changes in Gameplay &amp; Performance.
                    </span>
                  ) : (
                    <span>
                      Gameplay &amp; Performance settings are up to date.
                    </span>
                  )}
                </div>
                <Button
                  type="button"
                  onClick={() => void handleSaveSettings()}
                  disabled={
                    isSavingSettings ||
                    !canApplySettings ||
                    !settingsSnapshot ||
                    JSON.stringify(settingsSnapshot) ===
                      JSON.stringify(settingsDraft)
                  }
                >
                  <Settings2 size={16} />
                  {isSavingSettings ? 'Saving...' : 'Save Settings'}
                </Button>
              </div>
            </div>

            <div className="tw:grid tw:grid-cols-1 tw:gap-4 tw:xl:grid-cols-2">
              <div className="tw:flex tw:flex-col tw:gap-4 tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-5">
                <div className="tw:flex tw:items-center tw:gap-3">
                  <div className="tw:flex tw:h-9 tw:w-9 tw:shrink-0 tw:items-center tw:justify-center tw:rounded-lg tw:border tw:border-primary/25 tw:bg-primary/10 tw:text-primary">
                    <Upload size={18} />
                  </div>
                  <div>
                    <h3 className="tw:m-0 tw:text-base tw:font-semibold tw:text-text-main">
                      Server Icon
                    </h3>
                    <p className="tw:m-0 tw:text-xs tw:text-text-muted">
                      Upload a new icon for this server
                    </p>
                  </div>
                </div>
                <div className="tw:flex tw:flex-wrap tw:items-center tw:gap-4">
                  <div className="tw:flex tw:h-16 tw:w-16 tw:shrink-0 tw:items-center tw:justify-center tw:overflow-hidden tw:rounded-xl tw:border tw:border-border tw:bg-[var(--bg-elevated)]">
                    {settingsIconPreview && (
                      <img
                        src={settingsIconPreview}
                        alt="Selected server icon"
                        className="tw:h-full tw:w-full tw:object-cover"
                      />
                    )}
                    {!settingsIconPreview && !settingsIconError && (
                      <img
                        src={`${api.getServerIconUrl(server.id)}?v=${serverIconVersion}`}
                        alt="Current server icon"
                        className="tw:h-full tw:w-full tw:object-cover tw:[image-rendering:pixelated]"
                        onError={() => setSettingsIconError(true)}
                      />
                    )}
                    {!settingsIconPreview && settingsIconError && (
                      <span className="tw:text-[1.35rem] tw:font-bold tw:text-text-muted">
                        {server.name.charAt(0).toUpperCase()}
                      </span>
                    )}
                  </div>
                  <div className="tw:flex tw:min-w-0 tw:flex-1 tw:flex-col tw:gap-2">
                    <input
                      ref={settingsIconInputRef}
                      type="file"
                      aria-label="Server icon image"
                      accept="image/png,image/jpeg"
                      onChange={handleSettingsIconSelected}
                      hidden
                    />
                    <div className="tw:flex tw:flex-wrap tw:items-center tw:gap-2">
                      <Button
                        type="button"
                        variant="secondary"
                        onClick={() => {
                          if (settingsIconInputRef.current) {
                            settingsIconInputRef.current.value = '';
                            settingsIconInputRef.current.click();
                          }
                        }}
                        disabled={isUploadingSettingsIcon}
                      >
                        Choose Image
                      </Button>
                      <Button
                        type="button"
                        onClick={() => void handleUploadSettingsIcon()}
                        disabled={
                          isUploadingSettingsIcon ||
                          isRemovingSettingsIcon ||
                          !selectedSettingsIcon
                        }
                      >
                        {isUploadingSettingsIcon
                          ? 'Uploading...'
                          : 'Upload Icon'}
                      </Button>
                      {(!settingsIconError || selectedSettingsIcon) && (
                        <Button
                          type="button"
                          variant="danger"
                          onClick={() => void handleRemoveSettingsIcon()}
                          disabled={
                            isUploadingSettingsIcon || isRemovingSettingsIcon
                          }
                        >
                          <Trash2 size={15} />
                          {isRemovingSettingsIcon
                            ? 'Removing...'
                            : 'Remove Icon'}
                        </Button>
                      )}
                    </div>
                    <p className="tw:m-0 tw:text-xs tw:text-text-muted">
                      Recommended size: 64x64. Supported formats: PNG, JPG.
                    </p>
                  </div>
                </div>
              </div>

              <div className="tw:flex tw:flex-col tw:gap-4 tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-5">
                <div className="tw:flex tw:items-center tw:gap-3">
                  <div className="tw:flex tw:h-9 tw:w-9 tw:shrink-0 tw:items-center tw:justify-center tw:rounded-lg tw:border tw:border-primary/25 tw:bg-primary/10 tw:text-primary">
                    <Download size={18} />
                  </div>
                  <div>
                    <h3 className="tw:m-0 tw:text-base tw:font-semibold tw:text-text-main">
                      Server Version
                    </h3>
                    <p className="tw:m-0 tw:text-xs tw:text-text-muted">
                      Update the Minecraft version for this server
                    </p>
                  </div>
                </div>
                <div className="tw:flex tw:flex-col tw:gap-2.5">
                  <div className="tw:flex tw:flex-wrap tw:items-end tw:gap-2.5">
                    <label className="tw:flex tw:min-w-[200px] tw:flex-1 tw:flex-col tw:gap-1.5">
                      <span className="tw:inline-flex tw:items-center tw:gap-1.5 tw:text-xs tw:font-medium tw:text-text-muted">
                        Select New Version
                        <span title="Only versions available for the current loader are shown.">
                          <CircleHelp size={13} />
                        </span>
                      </span>
                      <Select
                        value={selectedVersion}
                        onChange={(e) => setSelectedVersion(e.target.value)}
                        disabled={!canApplySettings || isUpdatingVersion}
                      >
                        {versionOptions.length > 0 ? (
                          versionOptions.map((option) => (
                            <option key={option} value={option}>
                              {option}
                            </option>
                          ))
                        ) : (
                          <option value="">No future versions available</option>
                        )}
                      </Select>
                    </label>
                    <Button
                      type="button"
                      onClick={() => void handleVersionUpdate()}
                      disabled={
                        !canApplySettings ||
                        isUpdatingVersion ||
                        !selectedVersion ||
                        selectedVersion === server.version
                      }
                    >
                      {isUpdatingVersion ? 'Updating...' : 'Update Version'}
                    </Button>
                  </div>
                  {versionOptions.length === 0 && (
                    <p className="tw:m-0 tw:text-xs tw:text-text-muted">
                      Current version ({server.version}) is already the latest
                      available.
                    </p>
                  )}
                </div>
              </div>
            </div>

            <div className="tw:flex tw:flex-col tw:gap-4 tw:rounded-xl tw:border tw:border-red-500/30 tw:bg-bg-card tw:p-5 tw:sm:flex-row tw:sm:items-center tw:sm:justify-between">
              <div className="tw:flex tw:min-w-0 tw:flex-1 tw:items-start tw:gap-3">
                <div className="tw:flex tw:h-9 tw:w-9 tw:shrink-0 tw:items-center tw:justify-center tw:rounded-lg tw:border tw:border-red-500/30 tw:bg-red-500/10 tw:text-[var(--badge-red-text)]">
                  <Trash2 size={18} />
                </div>
                <div className="tw:min-w-0">
                  <h3 className="tw:m-0 tw:text-base tw:font-semibold tw:text-text-main">
                    Delete Server
                  </h3>
                  <p className="tw:m-0 tw:mt-1 tw:text-xs tw:text-text-muted">
                    Warning: this action cannot be undone. All worlds,
                    configurations, and related files will be deleted.
                  </p>
                  {!isServerStopped && (
                    <p className="tw:m-0 tw:mt-1 tw:text-xs tw:font-medium tw:text-[var(--badge-amber-text)]">
                      Stop the server first before deleting it.
                    </p>
                  )}
                </div>
              </div>
              <Button
                type="button"
                variant="danger"
                className="tw:w-full tw:shrink-0 tw:justify-center tw:sm:w-auto"
                onClick={onOpenDeleteModal}
                disabled={isDeletingServer || !isServerStopped}
              >
                <Trash2 size={15} />
                Delete Server
              </Button>
            </div>
          </>
        )}
      </div>

      <Modal
        isOpen={isSettingsModalOpen}
        onClose={() => setIsSettingsModalOpen(false)}
        title={settingsModalTitle}
        contentClassName="tw:max-w-[440px]!"
      >
        <div className="tw:flex tw:flex-col tw:gap-5">
          <p className="tw:m-0 tw:text-sm tw:leading-relaxed tw:text-text-muted">
            {settingsModalMessage}
          </p>
          <div className="tw:flex tw:justify-end tw:gap-2.5 tw:border-t tw:border-border/60 tw:pt-4 tw:max-[640px]:flex-col tw:max-[640px]:[&_button]:w-full">
            <Button type="button" onClick={() => setIsSettingsModalOpen(false)}>
              OK
            </Button>
          </div>
        </div>
      </Modal>

      <Modal
        isOpen={isVersionUpdateModalOpen}
        onClose={() => {
          if (!isUpdatingVersion) setIsVersionUpdateModalOpen(false);
        }}
        title={versionUpdateModalTitle}
        hideCloseButton={isUpdatingVersion}
      >
        <div className="tw:flex tw:flex-col tw:gap-4">
          {isUpdatingVersion && renderVersionUpdateProgress()}
          {isUpdatingVersion && versionUpdateJobId && (
            <div className="tw:flex tw:justify-end tw:border-t tw:border-border/60 tw:pt-4">
              <Button
                type="button"
                variant="secondary"
                onClick={() => void handleCancelVersionUpdate()}
                disabled={
                  isCancellingVersionUpdate || versionUpdateCancelRequested
                }
              >
                {versionUpdateCancelRequested
                  ? 'Canceling safely…'
                  : isCancellingVersionUpdate
                    ? 'Requesting cancellation…'
                    : 'Cancel update'}
              </Button>
            </div>
          )}
          {!isUpdatingVersion &&
            versionUpdateResult &&
            renderVersionUpdateResult()}
          {!isUpdatingVersion && versionUpdateError && (
            <div className="tw:flex tw:items-start tw:gap-3 tw:rounded-xl tw:border tw:border-red-500/30 tw:bg-red-500/10 tw:p-3.5 tw:text-[var(--badge-red-text)]">
              <Ban size={20} className="tw:mt-0.5 tw:shrink-0" />
              <div className="tw:min-w-0">
                <strong className="tw:block tw:text-sm tw:text-text-main">
                  Update failed
                </strong>
                <span className="tw:mt-1 tw:block tw:text-xs">
                  {versionUpdateError}
                </span>
              </div>
            </div>
          )}
          {!isUpdatingVersion && (
            <div className="tw:flex tw:justify-end tw:gap-2.5 tw:border-t tw:border-border/60 tw:pt-4 tw:max-[640px]:flex-col tw:max-[640px]:[&_button]:w-full">
              <Button
                type="button"
                onClick={() => setIsVersionUpdateModalOpen(false)}
              >
                OK
              </Button>
            </div>
          )}
        </div>
      </Modal>

      <Modal
        isOpen={isIconUploadModalOpen}
        onClose={() => setIsIconUploadModalOpen(false)}
        title={iconUploadModalTitle}
        contentClassName="tw:max-w-[440px]!"
      >
        <div className="tw:flex tw:flex-col tw:gap-5">
          <p className="tw:m-0 tw:text-sm tw:leading-relaxed tw:text-text-muted">
            {iconUploadModalMessage}
          </p>
          <div className="tw:flex tw:justify-end tw:gap-2.5 tw:border-t tw:border-border/60 tw:pt-4 tw:max-[640px]:flex-col tw:max-[640px]:[&_button]:w-full">
            <Button
              type="button"
              variant="primary"
              onClick={() => setIsIconUploadModalOpen(false)}
            >
              OK
            </Button>
          </div>
        </div>
      </Modal>
    </>
  );
};
