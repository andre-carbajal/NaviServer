import {
  Download,
  LoaderCircle,
  Settings2,
  SlidersHorizontal,
  Trash2,
} from 'lucide-react';
import { v4 as uuidv4 } from 'uuid';

import { useCallback, useEffect, useRef, useState } from 'react';

import { usePluginJob } from '../../hooks/usePluginJob';
import { api } from '../../services/api';
import { pluginsApi } from '../../services/plugins';
import type { Server, ServerVersionUpdateResult } from '../../types';
import type { ConfigurationResult, Schema } from '../../types/plugins';
import { getApiErrorMessage } from '../../utils/apiError';
import { isFutureMinecraftVersion } from '../../utils/serverDetail';
import { SchemaForm } from '../plugins/SchemaForm';
import { Button } from '../ui/Button';
import { Select } from '../ui/FormField';
import { Modal } from '../ui/Modal';

interface PluginConfigurationTabProps {
  server: Server;
  typeName: string;
  schema: Schema | null;
  config: ConfigurationResult | null;
  onConfigChange: (next: ConfigurationResult) => void;
  allocatedPortKeys: string[];
  admin: boolean;
  canEditSettings: boolean;
  busy: boolean;
  onRefreshServer: () => Promise<void>;
  onDeleteServer: () => void;
  onError: (message: string) => void;
}

export function PluginConfigurationTab({
  server,
  typeName,
  schema,
  config,
  onConfigChange,
  allocatedPortKeys,
  admin,
  canEditSettings,
  busy,
  onRefreshServer,
  onDeleteServer,
  onError,
}: PluginConfigurationTabProps) {
  const isServerStopped = server.status === 'STOPPED';
  const isRecipe = Boolean(server.recipeId);
  const canApplySettings = canEditSettings && isServerStopped;

  const [savedSnapshot, setSavedSnapshot] = useState<string>('');
  const [isSaving, setIsSaving] = useState(false);
  const [savedFeedback, setSavedFeedback] = useState('');

  const [versionOptions, setVersionOptions] = useState<string[]>([]);
  const [selectedVersion, setSelectedVersion] = useState('');
  const [loadingVersions, setLoadingVersions] = useState(false);
  const [isUpdatingVersion, setIsUpdatingVersion] = useState(false);
  const [versionUpdateJobId, setVersionUpdateJobId] = useState<string | null>(
    null,
  );
  const [isCancellingUpdate, setIsCancellingUpdate] = useState(false);
  const [cancelRequested, setCancelRequested] = useState(false);
  const [isVersionModalOpen, setIsVersionModalOpen] = useState(false);
  const [versionModalTitle, setVersionModalTitle] = useState('');
  const [versionUpdateResult, setVersionUpdateResult] =
    useState<ServerVersionUpdateResult | null>(null);
  const [versionUpdateError, setVersionUpdateError] = useState('');

  const versionUpdateRequestRef = useRef<{
    serverId: string;
    version: string;
    requestId: string;
  } | null>(null);

  const currentConfigJSON = config ? JSON.stringify(config.configuration) : '';

  useEffect(() => {
    if (config && savedSnapshot === '') {
      setSavedSnapshot(JSON.stringify(config.configuration));
    }
  }, [config, savedSnapshot]);

  const hasUnsavedChanges =
    Boolean(config) &&
    savedSnapshot !== '' &&
    currentConfigJSON !== savedSnapshot;

  const loadVersionOptions = useCallback(async () => {
    if (
      !canEditSettings ||
      isRecipe ||
      typeof api.getServerVersionOptions !== 'function'
    ) {
      return;
    }
    try {
      setLoadingVersions(true);
      const res = await api.getServerVersionOptions(server.id);
      const futureVersions = (res?.data?.versions ?? []).filter((version) =>
        isFutureMinecraftVersion(version, server.version),
      );
      setVersionOptions(futureVersions);
      setSelectedVersion((prev) =>
        prev && futureVersions.includes(prev) ? prev : futureVersions[0] || '',
      );
    } catch {
      setVersionOptions([]);
      setSelectedVersion('');
    } finally {
      setLoadingVersions(false);
    }
  }, [canEditSettings, isRecipe, server.id, server.version]);

  useEffect(() => {
    void loadVersionOptions();
  }, [loadVersionOptions]);

  const onVersionJobSucceeded = useCallback(
    () => void onRefreshServer(),
    [onRefreshServer],
  );
  const { job: versionJob, pollError: versionPollError } = usePluginJob(
    versionUpdateJobId,
    onVersionJobSucceeded,
  );

  useEffect(() => {
    if (!versionJob || versionJob.state === 'running') return;

    versionUpdateRequestRef.current = null;
    setIsUpdatingVersion(false);
    setIsCancellingUpdate(false);
    setCancelRequested(false);
    const result = versionJob.result as ServerVersionUpdateResult | undefined;
    if (versionJob.state === 'succeeded' && result?.version) {
      setVersionModalTitle('Version Updated');
      setVersionUpdateError('');
      setVersionUpdateResult(result);
      void Promise.all([onRefreshServer(), loadVersionOptions()]);
      return;
    }

    const recovery = result?.reconciliationRequired
      ? ' The automatic backup could not be restored; inspect the server and backup before retrying.'
      : result?.restored
        ? ' The pre-update backup was restored.'
        : '';
    setVersionModalTitle('Version Update Failed');
    setVersionUpdateError(
      `${versionJob.error || 'The operation did not complete.'}${recovery}`,
    );
    if (result?.restored || result?.reconciliationRequired) {
      void Promise.all([onRefreshServer(), loadVersionOptions()]);
    }
  }, [loadVersionOptions, onRefreshServer, versionJob]);

  const handleSave = async () => {
    if (!config) return;
    setIsSaving(true);
    setSavedFeedback('');
    onError('');
    try {
      await pluginsApi.saveConfiguration(
        server.id,
        config.configuration,
        config.revision,
      );
      const response = await pluginsApi.configuration(server.id);
      onConfigChange(response.data);
      setSavedSnapshot(JSON.stringify(response.data.configuration));
      setSavedFeedback('Settings saved successfully.');
      void loadVersionOptions();
    } catch (err) {
      onError(getApiErrorMessage(err, 'Failed to save configuration.'));
    } finally {
      setIsSaving(false);
    }
  };

  const handleVersionUpdate = async () => {
    if (!selectedVersion) return;
    let acceptedAsyncJob = false;
    try {
      setVersionUpdateResult(null);
      setVersionUpdateError('');
      setVersionUpdateJobId(null);
      setCancelRequested(false);
      setVersionModalTitle('Updating Server Version');
      setIsVersionModalOpen(true);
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
        includeDependencies: false,
        requestId: versionUpdateRequestRef.current.requestId,
      });
      if ('id' in result.data && 'status' in result.data) {
        acceptedAsyncJob = true;
        setVersionUpdateJobId(result.data.id);
        return;
      }
      versionUpdateRequestRef.current = null;
      setVersionUpdateResult(result.data);
      setVersionModalTitle('Version Updated');
      await Promise.all([onRefreshServer(), loadVersionOptions()]);
    } catch (err) {
      setVersionModalTitle('Version Update Failed');
      setVersionUpdateError(
        getApiErrorMessage(err, 'Failed to update server version.'),
      );
    } finally {
      if (!acceptedAsyncJob) {
        setIsUpdatingVersion(false);
      }
    }
  };

  const handleCancelVersionUpdate = async () => {
    if (!versionUpdateJobId || isCancellingUpdate) return;
    setIsCancellingUpdate(true);
    try {
      await pluginsApi.cancelJob(versionUpdateJobId);
      setCancelRequested(true);
    } catch (err) {
      setVersionUpdateError(
        getApiErrorMessage(err, 'Failed to cancel version update.'),
      );
    } finally {
      setIsCancellingUpdate(false);
    }
  };

  return (
    <div className="tw:flex tw:flex-col tw:gap-5">
      {canEditSettings && schema && config && (
        <form
          className="tw:overflow-hidden tw:rounded-xl tw:border tw:border-border tw:bg-bg-card"
          onSubmit={(event) => {
            event.preventDefault();
            void handleSave();
          }}
        >
          <div className="tw:flex tw:items-center tw:gap-3 tw:border-b tw:border-border tw:p-5">
            <div className="tw:flex tw:h-9 tw:w-9 tw:shrink-0 tw:items-center tw:justify-center tw:rounded-lg tw:border tw:border-primary/25 tw:bg-primary/10 tw:text-primary">
              <SlidersHorizontal size={18} />
            </div>
            <div>
              <h2 className="tw:m-0 tw:text-base tw:font-semibold tw:text-text-main">
                Server Configuration
              </h2>
              <p className="tw:m-0 tw:text-xs tw:text-text-muted">
                Configure {typeName} gameplay, network, and server options
              </p>
            </div>
          </div>

          <div className="tw:p-5">
            <SchemaForm
              schema={schema}
              value={config.configuration}
              onChange={(configuration) => {
                setSavedFeedback('');
                onConfigChange({ ...config, configuration });
              }}
              hiddenKeys={allocatedPortKeys}
              disabled={busy || isSaving || !canApplySettings}
            />
          </div>

          <div className="tw:flex tw:flex-wrap tw:items-center tw:justify-between tw:gap-3 tw:border-t tw:border-border tw:bg-bg-dark/40 tw:px-5 tw:py-3.5">
            <div className="tw:text-xs tw:text-text-muted">
              {!isServerStopped ? (
                <span className="tw:font-medium tw:text-[var(--badge-amber-text)]">
                  Stop the server first to modify configuration settings.
                </span>
              ) : savedFeedback ? (
                <span className="tw:font-medium tw:text-[var(--badge-emerald-text)]">
                  {savedFeedback}
                </span>
              ) : hasUnsavedChanges ? (
                <span className="tw:font-medium tw:text-primary">
                  Unsaved configuration changes.
                </span>
              ) : (
                <span>Configuration settings are up to date.</span>
              )}
            </div>
            <Button
              type="submit"
              disabled={
                busy || isSaving || !canApplySettings || !hasUnsavedChanges
              }
            >
              <Settings2 size={16} />
              {isSaving ? 'Saving...' : 'Save Settings'}
            </Button>
          </div>
        </form>
      )}

      {canEditSettings && !isRecipe && (
        <div className="tw:flex tw:flex-col tw:gap-4 tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-5">
          <div className="tw:flex tw:flex-wrap tw:items-center tw:justify-between tw:gap-3">
            <div className="tw:flex tw:items-center tw:gap-3">
              <div className="tw:flex tw:h-9 tw:w-9 tw:shrink-0 tw:items-center tw:justify-center tw:rounded-lg tw:border tw:border-primary/25 tw:bg-primary/10 tw:text-primary">
                <Download size={18} />
              </div>
              <div>
                <h3 className="tw:m-0 tw:text-base tw:font-semibold tw:text-text-main">
                  Server Version
                </h3>
                <p className="tw:m-0 tw:text-xs tw:text-text-muted">
                  Update the {typeName} version for this server
                </p>
              </div>
            </div>
            <span className="tw:rounded-md tw:bg-primary/15 tw:px-2.5 tw:py-1 tw:font-mono tw:text-xs tw:font-semibold tw:text-primary">
              Current: {server.version}
            </span>
          </div>

          <div className="tw:flex tw:flex-col tw:gap-2.5">
            <div className="tw:flex tw:flex-wrap tw:items-end tw:gap-2.5">
              <label className="tw:flex tw:min-w-[200px] tw:flex-1 tw:flex-col tw:gap-1.5">
                <span className="tw:text-xs tw:font-medium tw:text-text-muted">
                  Select New Version
                </span>
                <Select
                  value={selectedVersion}
                  onChange={(e) => setSelectedVersion(e.target.value)}
                  disabled={
                    !canApplySettings || isUpdatingVersion || loadingVersions
                  }
                >
                  {loadingVersions ? (
                    <option value="">Checking available versions…</option>
                  ) : versionOptions.length > 0 ? (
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
                  loadingVersions ||
                  !selectedVersion
                }
              >
                {isUpdatingVersion ? (
                  <LoaderCircle size={15} className="tw:animate-spin" />
                ) : (
                  <Download size={15} />
                )}
                {isUpdatingVersion ? 'Updating...' : 'Update Version'}
              </Button>
            </div>
            <p className="tw:m-0 tw:text-xs tw:text-text-muted">
              {!isServerStopped
                ? 'Stop the server first to update its version.'
                : 'A pre-update backup is created automatically before applying the new version.'}
            </p>
          </div>
        </div>
      )}

      {admin && (
        <section className="tw:flex tw:flex-wrap tw:items-center tw:justify-between tw:gap-4 tw:rounded-xl tw:border tw:border-danger/35 tw:bg-danger/5 tw:p-5">
          <div className="tw:grid tw:gap-1">
            <h2 className="tw:m-0 tw:text-base tw:font-semibold tw:text-red-300">
              Delete Server
            </h2>
            <p className="tw:m-0 tw:text-sm tw:text-text-muted">
              Permanently remove this server and all its files. Stop the server
              first before deleting.
            </p>
          </div>
          <Button
            variant="danger"
            disabled={busy || !isServerStopped}
            onClick={onDeleteServer}
          >
            <Trash2 size={16} />
            Delete
          </Button>
        </section>
      )}

      <Modal
        isOpen={isVersionModalOpen}
        onClose={() => {
          if (!isUpdatingVersion) setIsVersionModalOpen(false);
        }}
        title={versionModalTitle || 'Server Version Update'}
      >
        <div className="tw:grid tw:gap-4">
          {isUpdatingVersion && (
            <div className="tw:grid tw:gap-2.5">
              <p className="tw:m-0 tw:text-sm tw:text-text-main">
                {versionJob?.message ||
                  `Updating ${server.name} to ${selectedVersion}…`}
              </p>
              <progress
                aria-label="Version update progress"
                className="tw:h-2 tw:w-full tw:accent-primary"
                max={100}
                value={
                  versionJob?.progress === undefined
                    ? undefined
                    : Math.min(100, Math.max(0, versionJob.progress))
                }
              />
              {versionPollError && (
                <p className="tw:m-0 tw:text-xs tw:text-red-300">
                  {versionPollError}
                </p>
              )}
            </div>
          )}
          {versionUpdateResult && (
            <div className="tw:grid tw:gap-1.5 tw:rounded-lg tw:border tw:border-emerald-500/30 tw:bg-emerald-500/10 tw:p-3.5 tw:text-sm tw:text-[var(--badge-emerald-text)]">
              <p className="tw:m-0 tw:font-semibold">
                Updated to {versionUpdateResult.version}
              </p>
              {versionUpdateResult.backupName && (
                <p className="tw:m-0 tw:text-xs tw:text-text-muted">
                  Pre-update backup: {versionUpdateResult.backupName}
                </p>
              )}
            </div>
          )}
          {versionUpdateError && (
            <p
              role="alert"
              className="tw:m-0 tw:rounded-lg tw:border tw:border-danger/40 tw:bg-danger/10 tw:p-3.5 tw:text-sm tw:text-red-200"
            >
              {versionUpdateError}
            </p>
          )}
          <div className="tw:flex tw:justify-end tw:gap-2">
            {isUpdatingVersion && versionUpdateJobId && (
              <Button
                type="button"
                variant="secondary"
                disabled={isCancellingUpdate || cancelRequested}
                onClick={() => void handleCancelVersionUpdate()}
              >
                {cancelRequested ? 'Cancellation requested…' : 'Cancel'}
              </Button>
            )}
            {!isUpdatingVersion && (
              <Button
                type="button"
                onClick={() => setIsVersionModalOpen(false)}
              >
                Close
              </Button>
            )}
          </div>
        </div>
      </Modal>
    </div>
  );
}
