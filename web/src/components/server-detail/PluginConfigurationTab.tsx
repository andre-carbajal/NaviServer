import {
  Ban,
  CircleHelp,
  Download,
  Gamepad2,
  Gauge,
  LoaderCircle,
  Settings2,
  Shield,
  SlidersHorizontal,
  Trash2,
  Upload,
} from 'lucide-react';

import {
  type ChangeEvent,
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
} from 'react';

import { useOptionalUploads } from '../../context/UploadContext';
import { usePluginJob } from '../../hooks/usePluginJob';
import { api } from '../../services/api';
import { pluginsApi } from '../../services/plugins';
import type {
  Server,
  ServerVersionOptionsResponse,
  ServerVersionUpdateResult,
} from '../../types';
import type { ConfigurationResult, Schema } from '../../types/plugins';
import { getApiErrorMessage } from '../../utils/apiError';
import {
  isFutureMinecraftVersion,
  isFutureSubVersion,
} from '../../utils/serverDetail';
import { generateUuid } from '../../utils/uuid';
import { SchemaForm } from '../plugins/SchemaForm';
import { Button } from '../ui/Button';
import { Select } from '../ui/FormField';
import { Modal } from '../ui/Modal';

const INTERNAL_CONFIGURATION_KEYS = new Set([
  'includeSnapshots',
  'includeUnstable',
  'loader',
  'version',
  'buildVersion',
  'loaderVersion',
  'installerVersion',
  'server-ip',
  'transport',
  'enable-lan-visibility',
]);

const PERFORMANCE_KEYS = new Set([
  'max-players',
  'view-distance',
  'tick-distance',
  'player-idle-timeout',
  'max-threads',
  'simulation-distance',
  'ram',
  'javaVersion',
]);

function partitionSchema(
  schema: Schema,
  hiddenKeys: string[],
): { gameplay: Schema | null; performance: Schema | null } {
  const properties = schema.properties ?? {};
  const gameplayProps: Record<string, Schema> = {};
  const performanceProps: Record<string, Schema> = {};

  for (const [key, field] of Object.entries(properties)) {
    if (hiddenKeys.includes(key) || INTERNAL_CONFIGURATION_KEYS.has(key)) {
      continue;
    }
    if (field.section === 'performance' || PERFORMANCE_KEYS.has(key)) {
      performanceProps[key] = field;
    } else {
      gameplayProps[key] = field;
    }
  }

  const makeSubSchema = (props: Record<string, Schema>): Schema | null => {
    const keys = Object.keys(props);
    if (keys.length === 0) return null;
    return {
      ...schema,
      properties: props,
      required: schema.required?.filter((key) => keys.includes(key)),
    };
  };

  return {
    gameplay: makeSubSchema(gameplayProps),
    performance: makeSubSchema(performanceProps),
  };
}

interface PluginConfigurationTabProps {
  server: Server;
  schema: Schema | null;
  config: ConfigurationResult | null;
  onConfigChange: (next: ConfigurationResult) => void;
  allocatedPortKeys: string[];
  admin: boolean;
  canEditSettings: boolean;
  busy: boolean;
  supportsCustomIcon: boolean;
  serverIconVersion: number;
  onServerIconChanged: () => void;
  onRefreshServer: () => Promise<void>;
  onOpenDeleteModal: () => void;
}

export function PluginConfigurationTab({
  server,
  schema,
  config,
  onConfigChange,
  allocatedPortKeys,
  admin,
  canEditSettings,
  busy,
  supportsCustomIcon,
  serverIconVersion,
  onServerIconChanged,
  onRefreshServer,
  onOpenDeleteModal,
}: PluginConfigurationTabProps) {
  const uploadContext = useOptionalUploads();
  const isServerStopped = server.status === 'STOPPED';
  const canApplySettings = canEditSettings && isServerStopped;

  const [savedSnapshot, setSavedSnapshot] = useState<string>('');
  const [isSaving, setIsSaving] = useState(false);
  const [isSettingsModalOpen, setIsSettingsModalOpen] = useState(false);
  const [settingsModalTitle, setSettingsModalTitle] = useState('');
  const [settingsModalMessage, setSettingsModalMessage] = useState('');

  const iconInputRef = useRef<HTMLInputElement>(null);
  const iconReaderRef = useRef<FileReader | null>(null);
  const [selectedIconFile, setSelectedIconFile] = useState<File | null>(null);
  const [iconPreview, setIconPreview] = useState<string | null>(null);
  const [iconLoadErrorVersion, setIconLoadErrorVersion] = useState<
    number | null
  >(null);
  const [isUploadingIcon, setIsUploadingIcon] = useState(false);
  const [isDeletingIcon, setIsDeletingIcon] = useState(false);
  const previewLoadError = iconLoadErrorVersion === serverIconVersion;

  const [versionOptions, setVersionOptions] = useState<string[]>([]);
  const [selectedVersion, setSelectedVersion] = useState('');
  const [versionDetails, setVersionDetails] =
    useState<ServerVersionOptionsResponse | null>(null);
  const [selectedLoaderVersion, setSelectedLoaderVersion] = useState('');
  const [selectedBuildVersion, setSelectedBuildVersion] = useState('');
  const [loadingVersions, setLoadingVersions] = useState(false);
  const [hasLoadedVersions, setHasLoadedVersions] = useState(false);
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
  const handledTerminalJobIdRef = useRef<string | null>(null);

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

  const effectiveHiddenKeys = useMemo(
    () => [...new Set([...allocatedPortKeys, ...INTERNAL_CONFIGURATION_KEYS])],
    [allocatedPortKeys],
  );

  const partitioned = useMemo(
    () => (schema ? partitionSchema(schema, effectiveHiddenKeys) : null),
    [effectiveHiddenKeys, schema],
  );
  const hasSplitSections = Boolean(
    partitioned?.gameplay && partitioned?.performance,
  );
  const effectiveSelectedMc = selectedVersion || server.version;
  const selectableLoaderVersions = useMemo(() => {
    const raw = versionDetails?.loaderVersions ?? [];
    const cur = versionDetails?.currentLoaderVersion ?? '';
    if (effectiveSelectedMc === server.version && cur) {
      return raw.filter((v) => isFutureSubVersion(v, cur, raw));
    }
    return raw;
  }, [effectiveSelectedMc, server.version, versionDetails]);
  const selectableBuildVersions = useMemo(() => {
    const raw = versionDetails?.buildVersions ?? [];
    const cur = versionDetails?.currentBuildVersion ?? '';
    if (effectiveSelectedMc === server.version && cur) {
      return raw.filter((v) => isFutureSubVersion(v, cur, raw));
    }
    return raw;
  }, [effectiveSelectedMc, server.version, versionDetails]);

  const loadVersionOptions = useCallback(
    async (targetVersion?: string) => {
      if (
        !canEditSettings ||
        typeof api.getServerVersionOptions !== 'function'
      ) {
        return;
      }
      try {
        setLoadingVersions(true);
        const res = await api.getServerVersionOptions(server.id, targetVersion);
        const details = res?.data;
        setVersionDetails(details ?? null);
        const effectiveMcVersion = targetVersion || server.version;
        const futureVersions = (details?.versions ?? []).filter((version) =>
          isFutureMinecraftVersion(version, server.version),
        );
        const rawLoaderVersions = details?.loaderVersions ?? [];
        const currentLoaderVer = details?.currentLoaderVersion ?? '';
        const availableLoaderVersions =
          effectiveMcVersion === server.version && currentLoaderVer
            ? rawLoaderVersions.filter((v) =>
                isFutureSubVersion(v, currentLoaderVer, rawLoaderVersions),
              )
            : rawLoaderVersions;

        const rawBuildVersions = details?.buildVersions ?? [];
        const currentBuildVer = details?.currentBuildVersion ?? '';
        const availableBuildVersions =
          effectiveMcVersion === server.version && currentBuildVer
            ? rawBuildVersions.filter((v) =>
                isFutureSubVersion(v, currentBuildVer, rawBuildVersions),
              )
            : rawBuildVersions;

        const hasCurrentMcSubUpdate =
          effectiveMcVersion === server.version &&
          (availableLoaderVersions.length > 0 ||
            availableBuildVersions.length > 0);
        const selectableVersions = hasCurrentMcSubUpdate
          ? [
              server.version,
              ...futureVersions.filter((v) => v !== server.version),
            ]
          : futureVersions;
        setVersionOptions(selectableVersions);
        setSelectedVersion((prev) =>
          targetVersion && selectableVersions.includes(targetVersion)
            ? targetVersion
            : prev && selectableVersions.includes(prev)
              ? prev
              : selectableVersions[0] || '',
        );

        setSelectedLoaderVersion((prev) =>
          prev && availableLoaderVersions.includes(prev)
            ? prev
            : availableLoaderVersions[0] || '',
        );
        setSelectedBuildVersion((prev) =>
          prev && availableBuildVersions.includes(prev)
            ? prev
            : availableBuildVersions[0] || '',
        );
      } catch {
        setVersionOptions([]);
        setVersionDetails(null);
        setSelectedVersion('');
        setSelectedLoaderVersion('');
        setSelectedBuildVersion('');
      } finally {
        setLoadingVersions(false);
        setHasLoadedVersions(true);
      }
    },
    [canEditSettings, server.id, server.version],
  );

  useEffect(() => {
    void loadVersionOptions();
  }, [loadVersionOptions]);

  const onRefreshServerRef = useRef(onRefreshServer);
  onRefreshServerRef.current = onRefreshServer;
  const loadVersionOptionsRef = useRef(loadVersionOptions);
  loadVersionOptionsRef.current = loadVersionOptions;

  const { job: versionJob, pollError: versionPollError } =
    usePluginJob(versionUpdateJobId);

  useEffect(() => {
    if (!versionJob || versionJob.state === 'running') return;
    if (handledTerminalJobIdRef.current === versionJob.id) return;
    handledTerminalJobIdRef.current = versionJob.id;

    versionUpdateRequestRef.current = null;
    setIsUpdatingVersion(false);
    setIsCancellingUpdate(false);
    setCancelRequested(false);
    const result = versionJob.result as ServerVersionUpdateResult | undefined;
    if (versionJob.state === 'succeeded' && result?.version) {
      setVersionModalTitle('Version Updated');
      setVersionUpdateError('');
      setVersionUpdateResult(result);
      void (async () => {
        await onRefreshServerRef.current();
        await loadVersionOptionsRef.current();
      })();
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
      void Promise.all([
        onRefreshServerRef.current(),
        loadVersionOptionsRef.current(),
      ]);
    }
  }, [versionJob]);

  const handleSave = async () => {
    if (!config) return;
    setIsSaving(true);
    try {
      await pluginsApi.saveConfiguration(
        server.id,
        config.configuration,
        config.revision,
      );
      const response = await pluginsApi.configuration(server.id);
      onConfigChange(response.data);
      setSavedSnapshot(JSON.stringify(response.data.configuration));
      setSettingsModalTitle('Settings Saved');
      setSettingsModalMessage('Settings saved successfully.');
      setIsSettingsModalOpen(true);
      void loadVersionOptions();
    } catch (err) {
      setSettingsModalTitle('Save Failed');
      setSettingsModalMessage(
        getApiErrorMessage(err, 'Failed to save settings.'),
      );
      setIsSettingsModalOpen(true);
    } finally {
      setIsSaving(false);
    }
  };

  const handleIconSelected = (e: ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;

    iconReaderRef.current?.abort();
    setSelectedIconFile(file);
    const reader = new FileReader();
    iconReaderRef.current = reader;
    reader.onloadend = () => {
      if (iconReaderRef.current !== reader) return;
      setIconPreview(typeof reader.result === 'string' ? reader.result : null);
      setIconLoadErrorVersion(null);
    };
    reader.readAsDataURL(file);
  };

  const handleUploadIcon = async () => {
    if (!selectedIconFile || !uploadContext?.enqueueUpload) return;
    iconReaderRef.current?.abort();
    iconReaderRef.current = null;
    const file = selectedIconFile;
    try {
      setIsUploadingIcon(true);
      await uploadContext.enqueueUpload(
        {
          file,
          name: file.name,
          target: { kind: 'server-icon', serverId: server.id },
          contentType: file.type,
        },
        {
          onComplete: () => {
            setIsUploadingIcon(false);
            setSelectedIconFile(null);
            setIconPreview(null);
            setIconLoadErrorVersion(null);
            onServerIconChanged();
            setSettingsModalTitle('Icon Updated');
            setSettingsModalMessage('Server icon uploaded successfully.');
            setIsSettingsModalOpen(true);
          },
          onError: (message) => {
            setIsUploadingIcon(false);
            setSettingsModalTitle('Icon Upload Failed');
            setSettingsModalMessage(message);
            setIsSettingsModalOpen(true);
          },
        },
      );
    } catch (err) {
      setIsUploadingIcon(false);
      setSettingsModalTitle('Icon Upload Failed');
      setSettingsModalMessage(
        getApiErrorMessage(err, 'Failed to upload server icon.'),
      );
      setIsSettingsModalOpen(true);
    }
  };

  const handleDeleteIcon = async () => {
    iconReaderRef.current?.abort();
    iconReaderRef.current = null;
    try {
      setIsDeletingIcon(true);
      await api.deleteServerIcon(server.id);
      setSelectedIconFile(null);
      setIconPreview(null);
      setIconLoadErrorVersion(null);
      onServerIconChanged();
      setSettingsModalTitle('Icon Removed');
      setSettingsModalMessage('Server icon removed successfully.');
      setIsSettingsModalOpen(true);
    } catch (err) {
      setSettingsModalTitle('Icon Remove Failed');
      setSettingsModalMessage(
        getApiErrorMessage(err, 'Failed to remove server icon.'),
      );
      setIsSettingsModalOpen(true);
    } finally {
      setIsDeletingIcon(false);
    }
  };

  const handleVersionUpdate = async () => {
    if (!selectedVersion) return;
    let acceptedAsyncJob = false;
    try {
      setVersionUpdateResult(null);
      setVersionUpdateError('');
      handledTerminalJobIdRef.current = null;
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
          requestId: generateUuid(),
        };
      }
      const result = await api.updateServerVersion(server.id, {
        version: selectedVersion,
        ...(selectedLoaderVersion &&
        selectedLoaderVersion !== (versionDetails?.currentLoaderVersion ?? '')
          ? { loaderVersion: selectedLoaderVersion }
          : {}),
        ...(selectedBuildVersion &&
        selectedBuildVersion !== (versionDetails?.currentBuildVersion ?? '')
          ? { buildVersion: selectedBuildVersion }
          : {}),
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
        getApiErrorMessage(
          err,
          'Cancellation could not be confirmed. The update may have completed; keep this window open while its state is checked.',
        ),
      );
    } finally {
      setIsCancellingUpdate(false);
    }
  };

  return (
    <div className="tw:flex tw:flex-col tw:gap-4">
      {canEditSettings && schema && config && (
        <form
          className="tw:overflow-hidden tw:rounded-xl tw:border tw:border-border tw:bg-bg-card"
          onSubmit={(event) => {
            event.preventDefault();
            void handleSave();
          }}
        >
          {hasSplitSections &&
          partitioned?.gameplay &&
          partitioned?.performance ? (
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
                <SchemaForm
                  schema={partitioned.gameplay}
                  value={config.configuration}
                  onChange={(configuration) =>
                    onConfigChange({ ...config, configuration })
                  }
                  hiddenKeys={effectiveHiddenKeys}
                  disabled={busy || isSaving || !canApplySettings}
                />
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
                <SchemaForm
                  schema={partitioned.performance}
                  value={config.configuration}
                  onChange={(configuration) =>
                    onConfigChange({ ...config, configuration })
                  }
                  hiddenKeys={effectiveHiddenKeys}
                  disabled={busy || isSaving || !canApplySettings}
                />
              </div>
            </div>
          ) : (
            <>
              <div className="tw:flex tw:items-center tw:gap-3 tw:border-b tw:border-border tw:p-5">
                <div className="tw:flex tw:h-9 tw:w-9 tw:shrink-0 tw:items-center tw:justify-center tw:rounded-lg tw:border tw:border-primary/25 tw:bg-primary/10 tw:text-primary">
                  <SlidersHorizontal size={18} />
                </div>
                <div>
                  <h3 className="tw:m-0 tw:text-base tw:font-semibold tw:text-text-main">
                    Configuration
                  </h3>
                  <p className="tw:m-0 tw:text-xs tw:text-text-muted">
                    General server settings
                  </p>
                </div>
              </div>
              <div className="tw:p-5">
                <SchemaForm
                  schema={schema}
                  value={config.configuration}
                  onChange={(configuration) =>
                    onConfigChange({ ...config, configuration })
                  }
                  hiddenKeys={effectiveHiddenKeys}
                  disabled={busy || isSaving || !canApplySettings}
                />
              </div>
            </>
          )}

          <div className="tw:flex tw:flex-wrap tw:items-center tw:justify-between tw:gap-3 tw:border-t tw:border-border tw:bg-[var(--bg-elevated)]/40 tw:px-5 tw:py-3.5">
            <div className="tw:text-xs tw:text-text-muted">
              {!isServerStopped ? (
                <span className="tw:font-medium tw:text-[var(--badge-amber-text)]">
                  Stop the server first to modify gameplay or performance
                  settings.
                </span>
              ) : hasUnsavedChanges ? (
                <span className="tw:font-medium tw:text-primary">
                  Unsaved changes in Gameplay &amp; Performance.
                </span>
              ) : (
                <span>Gameplay &amp; Performance settings are up to date.</span>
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

      {admin && supportsCustomIcon && (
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

          <div className="tw:flex tw:flex-wrap tw:items-start tw:gap-3.5 tw:max-[640px]:flex-nowrap tw:max-[640px]:gap-2.5">
            <div className="tw:flex tw:h-16 tw:w-16 tw:shrink-0 tw:items-center tw:justify-center tw:overflow-hidden tw:rounded-xl tw:border tw:border-border tw:bg-bg-dark/60">
              {iconPreview ? (
                <img
                  src={iconPreview}
                  alt="Selected server icon"
                  className="tw:h-full tw:w-full tw:object-contain [image-rendering:pixelated]"
                />
              ) : !previewLoadError ? (
                <img
                  src={`${api.getServerIconUrl(server.id)}?v=${serverIconVersion}`}
                  alt="Current server icon"
                  onError={() => setIconLoadErrorVersion(serverIconVersion)}
                  className="tw:h-full tw:w-full tw:object-contain [image-rendering:pixelated]"
                />
              ) : (
                <span className="tw:text-xl tw:font-bold tw:text-text-muted">
                  {server.name.charAt(0).toUpperCase()}
                </span>
              )}
            </div>

            <div className="tw:flex tw:min-w-0 tw:flex-1 tw:flex-col tw:gap-2">
              <input
                ref={iconInputRef}
                type="file"
                aria-label="Server icon image"
                accept="image/png,image/jpeg"
                onChange={handleIconSelected}
                hidden
              />
              <div className="tw:flex tw:flex-wrap tw:justify-start tw:gap-2.5 tw:max-[640px]:flex-col tw:max-[640px]:items-stretch">
                <Button
                  type="button"
                  variant="secondary"
                  onClick={() => {
                    if (iconInputRef.current) {
                      iconInputRef.current.value = '';
                      iconInputRef.current.click();
                    }
                  }}
                  disabled={isUploadingIcon || isDeletingIcon}
                >
                  Choose Image
                </Button>
                <Button
                  type="button"
                  onClick={() => void handleUploadIcon()}
                  disabled={
                    isUploadingIcon || isDeletingIcon || !selectedIconFile
                  }
                >
                  {isUploadingIcon ? 'Uploading...' : 'Upload Icon'}
                </Button>
                {!previewLoadError && !iconPreview && (
                  <Button
                    type="button"
                    variant="danger"
                    onClick={() => void handleDeleteIcon()}
                    disabled={isUploadingIcon || isDeletingIcon}
                  >
                    {isDeletingIcon ? 'Removing...' : 'Remove Icon'}
                  </Button>
                )}
              </div>
              <p className="tw:m-0 tw:text-xs tw:text-text-muted">
                Recommended size: 64x64. Supported formats: PNG, JPG.
              </p>
            </div>
          </div>
        </div>
      )}

      {canEditSettings && (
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
                  <span title="Only versions available for this server are shown.">
                    <CircleHelp size={13} />
                  </span>
                </span>
                <Select
                  value={selectedVersion}
                  onChange={(e) => {
                    const nextVersion = e.target.value;
                    setSelectedVersion(nextVersion);
                    if (
                      (versionDetails?.loaderVersions?.length ?? 0) > 0 ||
                      (versionDetails?.buildVersions?.length ?? 0) > 0
                    ) {
                      void loadVersionOptions(nextVersion);
                    }
                  }}
                  disabled={
                    !canApplySettings || isUpdatingVersion || loadingVersions
                  }
                >
                  {loadingVersions && !hasLoadedVersions ? (
                    <option value="">Loading versions...</option>
                  ) : versionOptions.length > 0 ? (
                    versionOptions.map((option) => (
                      <option key={option} value={option}>
                        {option === server.version
                          ? `${option} (current)`
                          : option}
                      </option>
                    ))
                  ) : (
                    <option value="">No future versions available</option>
                  )}
                </Select>
              </label>
              {(selectedVersion || versionOptions.length > 0) &&
                selectableLoaderVersions.length > 0 && (
                  <label className="tw:flex tw:min-w-[180px] tw:flex-1 tw:flex-col tw:gap-1.5">
                    <span className="tw:inline-flex tw:items-center tw:gap-1.5 tw:text-xs tw:font-medium tw:text-text-muted">
                      Loader Version
                    </span>
                    <Select
                      value={selectedLoaderVersion}
                      onChange={(e) => setSelectedLoaderVersion(e.target.value)}
                      disabled={
                        !canApplySettings ||
                        isUpdatingVersion ||
                        loadingVersions
                      }
                    >
                      {selectableLoaderVersions.map((option) => (
                        <option key={option} value={option}>
                          {option}
                        </option>
                      ))}
                    </Select>
                  </label>
                )}
              {(selectedVersion || versionOptions.length > 0) &&
                selectableBuildVersions.length > 0 && (
                  <label className="tw:flex tw:min-w-[180px] tw:flex-1 tw:flex-col tw:gap-1.5">
                    <span className="tw:inline-flex tw:items-center tw:gap-1.5 tw:text-xs tw:font-medium tw:text-text-muted">
                      Build Version
                    </span>
                    <Select
                      value={selectedBuildVersion}
                      onChange={(e) => setSelectedBuildVersion(e.target.value)}
                      disabled={
                        !canApplySettings ||
                        isUpdatingVersion ||
                        loadingVersions
                      }
                    >
                      {selectableBuildVersions.map((option) => (
                        <option key={option} value={option}>
                          {option}
                        </option>
                      ))}
                    </Select>
                  </label>
                )}
              <Button
                type="button"
                onClick={() => void handleVersionUpdate()}
                disabled={
                  !canApplySettings ||
                  isUpdatingVersion ||
                  loadingVersions ||
                  !selectedVersion ||
                  (selectedVersion === server.version &&
                    selectableLoaderVersions.length === 0 &&
                    selectableBuildVersions.length === 0)
                }
              >
                {isUpdatingVersion ? 'Updating...' : 'Update Version'}
              </Button>
            </div>
            {(hasLoadedVersions || !loadingVersions) &&
              versionOptions.length === 0 && (
                <p className="tw:m-0 tw:text-xs tw:text-text-muted">
                  Current version ({server.version}) is already the latest
                  available.
                </p>
              )}
          </div>
        </div>
      )}

      {admin && (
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
            disabled={busy || !isServerStopped}
          >
            <Trash2 size={15} />
            Delete Server
          </Button>
        </div>
      )}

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
        isOpen={isVersionModalOpen}
        onClose={() => {
          if (!isUpdatingVersion) setIsVersionModalOpen(false);
        }}
        title={versionModalTitle}
        hideCloseButton={isUpdatingVersion}
      >
        <div className="tw:flex tw:flex-col tw:gap-4">
          {isUpdatingVersion && (
            <div className="tw:flex tw:flex-col tw:items-center tw:gap-4 tw:text-center">
              <div className="tw:grid tw:h-14 tw:w-14 tw:place-items-center tw:rounded-[18px] tw:border tw:border-primary/25 tw:bg-primary/15 tw:text-primary">
                <LoaderCircle size={28} className="tw:animate-spin" />
              </div>
              <div>
                <strong className="tw:block tw:text-base tw:text-text-main">
                  Updating to {selectedVersion}
                </strong>
                <p className="tw:mb-0 tw:mt-1.5 tw:text-sm tw:text-text-muted">
                  Creating a backup and updating the server.
                </p>
              </div>
              {versionJob && (
                <div className="tw:w-full tw:text-left">
                  <progress
                    aria-label="Version update progress"
                    className="tw:h-2 tw:w-full tw:appearance-none tw:overflow-hidden tw:rounded-full tw:bg-[var(--bg-elevated)] tw:[&::-webkit-progress-bar]:bg-[var(--bg-elevated)] tw:[&::-webkit-progress-value]:bg-primary tw:[&::-moz-progress-bar]:bg-primary"
                    max={100}
                    value={Math.min(
                      100,
                      Math.max(0, Math.round(versionJob.progress ?? 0)),
                    )}
                  />
                  <p className="tw:mb-0 tw:mt-1.5 tw:text-sm tw:text-text-muted">
                    {cancelRequested
                      ? 'Cancellation requested; waiting for safe restoration.'
                      : versionPollError ||
                        versionJob.message ||
                        'Waiting for update progress.'}
                  </p>
                </div>
              )}
              {versionUpdateError && (
                <p
                  className="tw:m-0 tw:text-left tw:text-sm tw:text-[var(--badge-red-text)]"
                  role="alert"
                >
                  {versionUpdateError}
                </p>
              )}
              <div className="tw:grid tw:w-full tw:gap-2">
                <span className="tw:relative tw:rounded-xl tw:border tw:border-border tw:bg-[var(--bg-elevated)] tw:px-3 tw:py-2.5 tw:pl-[34px] tw:text-left tw:text-sm tw:text-text-main tw:before:absolute tw:before:left-3 tw:before:top-1/2 tw:before:h-2 tw:before:w-2 tw:before:-translate-y-1/2 tw:before:rounded-full tw:before:bg-primary tw:before:shadow-[0_0_0_4px_rgba(79,70,229,0.16)]">
                  Backup server files
                </span>
                <span className="tw:relative tw:rounded-xl tw:border tw:border-border tw:bg-[var(--bg-elevated)] tw:px-3 tw:py-2.5 tw:pl-[34px] tw:text-left tw:text-sm tw:text-text-main tw:before:absolute tw:before:left-3 tw:before:top-1/2 tw:before:h-2 tw:before:w-2 tw:before:-translate-y-1/2 tw:before:rounded-full tw:before:bg-primary tw:before:shadow-[0_0_0_4px_rgba(79,70,229,0.16)]">
                  Install new server version
                </span>
              </div>
            </div>
          )}
          {isUpdatingVersion && versionUpdateJobId && (
            <div className="tw:flex tw:justify-end tw:border-t tw:border-border/60 tw:pt-4">
              <Button
                type="button"
                variant="secondary"
                onClick={() => void handleCancelVersionUpdate()}
                disabled={isCancellingUpdate || cancelRequested}
              >
                {cancelRequested
                  ? 'Canceling safely…'
                  : isCancellingUpdate
                    ? 'Requesting cancellation…'
                    : 'Cancel update'}
              </Button>
            </div>
          )}
          {!isUpdatingVersion && versionUpdateResult && (
            <div className="tw:flex tw:flex-col tw:gap-4">
              <div className="tw:flex tw:items-start tw:gap-3 tw:rounded-2xl tw:border tw:border-emerald-500/25 tw:bg-emerald-500/10 tw:p-3.5 tw:text-[var(--badge-emerald-text)]">
                <Shield size={22} className="tw:shrink-0" />
                <div>
                  <strong className="tw:block tw:text-text-main">
                    Server updated to {versionUpdateResult.version}
                  </strong>
                  <span className="tw:mt-[3px] tw:block tw:text-sm tw:text-text-muted">
                    Backup created before applying changes.
                  </span>
                </div>
              </div>
              {versionUpdateResult.backupName && (
                <div className="tw:grid tw:gap-1.5 tw:rounded-[14px] tw:border tw:border-border tw:bg-[var(--bg-elevated)] tw:p-3">
                  <span className="tw:text-[0.76rem] tw:font-bold tw:tracking-[0.08em] tw:text-text-muted tw:uppercase">
                    Backup
                  </span>
                  <code className="tw:break-words tw:text-sm tw:text-text-main">
                    {versionUpdateResult.backupName}
                  </code>
                </div>
              )}
            </div>
          )}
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
                onClick={() => setIsVersionModalOpen(false)}
              >
                OK
              </Button>
            </div>
          )}
        </div>
      </Modal>
    </div>
  );
}
