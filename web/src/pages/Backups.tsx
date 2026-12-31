import {
  Archive,
  Cloud,
  Download,
  Edit,
  FileArchive,
  HardDrive,
  Loader2,
  Plus,
  RotateCcw,
  Search,
  Trash2,
  Upload,
  X,
} from 'lucide-react';
import { useParams } from 'react-router-dom';

import React, { useCallback, useEffect, useRef, useState } from 'react';

import ConfirmationModal from '../components/ConfirmationModal';
import AutomaticBackupSettings, {
  type AutoBackupDraft,
} from '../components/backups/AutomaticBackupSettings';
import CreateBackupModal from '../components/backups/CreateBackupModal';
import EditBackupModal from '../components/backups/EditBackupModal';
import type { RestoreData } from '../components/backups/RestoreBackupModal';
import RestoreBackupModal from '../components/backups/RestoreBackupModal';
import UploadBackupModal from '../components/backups/UploadBackupModal';
import { Button } from '../components/ui/Button';
import { INPUT_CLASS } from '../components/ui/FormField';
import { useAuth } from '../context/AuthContext';
import { useUploads } from '../context/UploadContext';
import { useModalDialog } from '../hooks/useModalDialog';
import { useServers } from '../hooks/useServers';
import { useTranslation } from '../i18n';
import { WS_BASE_URL, api } from '../services/api';
import type { Backup } from '../types';
import {
  type CreatingBackup,
  formatBackupDateTime,
  readCreatingBackups,
  writeCreatingBackups,
} from '../utils/backups';
import {
  type UploadEntry,
  getDroppedUploadEntries,
  getUploadEntries,
} from '../utils/uploadEntries';
import { generateUuid } from '../utils/uuid';

const Backups: React.FC = () => {
  const { id } = useParams<{ id: string }>();
  const { token, user } = useAuth();
  const { t } = useTranslation();
  const { enqueueUploads } = useUploads();
  const [backups, setBackups] = useState<Backup[]>([]);
  const [creatingBackups, setCreatingBackups] = useState<CreatingBackup[]>([]);
  const [isDragging, setIsDragging] = useState(false);
  const { servers, refresh: refreshServers } = useServers();
  const { showAlert, modalDialog } = useModalDialog();
  const [isCreateModalOpen, setCreateModalOpen] = useState(false);
  const [isUploadModalOpen, setUploadModalOpen] = useState(false);
  const [isEditModalOpen, setEditModalOpen] = useState(false);
  const [restoreModalOpen, setRestoreModalOpen] = useState(false);
  const [selectedBackup, setSelectedBackup] = useState<string | null>(null);
  const [backupToEdit, setBackupToEdit] = useState<Backup | null>(null);
  const [backupToDelete, setBackupToDelete] = useState<string | null>(null);
  const [autoBackupDrafts, setAutoBackupDrafts] = useState<
    Record<string, AutoBackupDraft>
  >({});
  const activeSockets = useRef<Set<string>>(null!);
  const wsMap = useRef<Map<string, WebSocket>>(null!);
  const fileInputRef = useRef<HTMLInputElement>(null);

  if (activeSockets.current === null) {
    activeSockets.current = new Set();
  }

  if (wsMap.current === null) {
    wsMap.current = new Map();
  }

  const handleDragOver = (event: React.DragEvent<HTMLDivElement>) => {
    event.preventDefault();
    event.stopPropagation();
    setIsDragging(true);
  };

  const handleDragLeave = (event: React.DragEvent<HTMLDivElement>) => {
    event.preventDefault();
    event.stopPropagation();
    setIsDragging(false);
  };

  const handleDrop = async (event: React.DragEvent<HTMLDivElement>) => {
    event.preventDefault();
    event.stopPropagation();
    setIsDragging(false);
    try {
      await uploadFiles(
        await getDroppedUploadEntries(event.dataTransfer.items),
        id && id !== 'all' ? id : undefined,
      );
    } catch (error) {
      await showAlert({
        title: 'Upload Failed',
        message:
          error instanceof Error
            ? error.message
            : 'Failed to read dropped files',
        variant: 'danger',
      });
    }
  };

  const fetchBackups = useCallback(() => {
    const promise =
      id && id !== 'all' ? api.listBackups(id) : api.listAllBackups();
    promise
      .then((response) => {
        setBackups(response.data || []);
      })
      .catch((error) => {
        console.error('Failed to fetch backups:', error);
        setBackups([]);
      });
  }, [id]);

  useEffect(() => {
    fetchBackups();
  }, [id, fetchBackups]);

  const removeCreatingBackup = useCallback((requestId: string) => {
    setCreatingBackups((prev) => prev.filter((b) => b.requestId !== requestId));
    const newList = readCreatingBackups().filter(
      (b) => b.requestId !== requestId,
    );
    writeCreatingBackups(newList);

    const ws = wsMap.current.get(requestId);
    if (ws) {
      ws.close();
      wsMap.current.delete(requestId);
    }
    activeSockets.current.delete(requestId);
  }, []);

  const trackProgress = useCallback(
    (requestId: string) => {
      if (activeSockets.current.has(requestId) || !token) return;

      activeSockets.current.add(requestId);
      const ws = new WebSocket(
        `${WS_BASE_URL}/ws/progress/${requestId}?token=${token}`,
      );
      wsMap.current.set(requestId, ws);

      ws.onmessage = (event) => {
        try {
          const msgData = JSON.parse(String(event.data)) as {
            progress: number;
            message: string;
          };

          if (msgData.progress >= 100 || msgData.progress === -1) {
            ws.close();
            removeCreatingBackup(requestId);
            fetchBackups();
          } else {
            setCreatingBackups((prev) =>
              prev.map((b) => {
                if (b.requestId === requestId) {
                  return {
                    ...b,
                    progress: msgData.progress,
                    progressMessage: msgData.message,
                  };
                }
                return b;
              }),
            );
          }
        } catch (e) {
          console.error('Error parsing progress message', e);
        }
      };

      ws.onclose = () => {
        activeSockets.current.delete(requestId);
        wsMap.current.delete(requestId);
      };
    },
    [fetchBackups, removeCreatingBackup, token],
  );

  useEffect(() => {
    const restoreTimer = window.setTimeout(() => {
      const list = readCreatingBackups();
      if (list.length === 0) return;

      writeCreatingBackups(list);
      setCreatingBackups(list);
      list.forEach((b) => {
        if (b.requestId) trackProgress(b.requestId);
      });
    }, 0);

    return () => window.clearTimeout(restoreTimer);
  }, [trackProgress, token]);

  const handleCreateBackup = async (serverId: string, name: string) => {
    const requestId = generateUuid();
    const selectedServer = servers.find((s) => s.id === serverId);
    const serverName = selectedServer ? selectedServer.name : 'Unknown';

    const tempBackup: CreatingBackup = {
      name: name || `Backup for ${serverName}`,
      size: 0,
      status: 'CREATING',
      progress: 0,
      requestId: requestId,
      serverId: serverId,
      progressMessage: 'Initializing...',
    };

    setCreatingBackups((prev) => [...prev, tempBackup]);

    const list = readCreatingBackups();
    list.push(tempBackup);
    writeCreatingBackups(list);

    trackProgress(requestId);

    try {
      await api.createBackup(serverId, name, requestId);
    } catch (error) {
      console.error('Failed to initiate backup creation:', error);
      removeCreatingBackup(requestId);
      setCreateModalOpen(false);
      await showAlert({
        title: 'Backup Failed',
        message: 'Failed to start backup creation.',
        variant: 'danger',
      });
    }
  };

  const handleCancelBackup = (requestId: string) => {
    api
      .cancelBackupCreation(requestId)
      .catch((e) => console.error('Error cancelling backup in backend:', e));
    removeCreatingBackup(requestId);
  };

  const handleEditClick = (backup: Backup) => {
    setBackupToEdit(backup);
    setEditModalOpen(true);
  };

  const handleUpdateBackup = async (serverId: string) => {
    if (backupToEdit) {
      try {
        await api.updateBackup(backupToEdit.name, serverId);
        fetchBackups();
      } catch (error) {
        console.error('Failed to update backup association:', error);
      }
    }
  };

  const handleDelete = (backupName: string) => {
    setBackupToDelete(backupName);
  };

  const confirmDelete = async () => {
    if (backupToDelete) {
      try {
        await api.deleteBackup(backupToDelete);
        fetchBackups();
      } catch (error) {
        console.error('Failed to delete backup:', error);
      }
      setBackupToDelete(null);
    }
  };

  const handleRestoreClick = (backupName: string) => {
    setSelectedBackup(backupName);
    setRestoreModalOpen(true);
  };

  const handleRestore = async (backupName: string, data: RestoreData) => {
    await api.restoreBackup(backupName, data);
    await refreshServers();
    setRestoreModalOpen(false);
    setSelectedBackup(null);
    await showAlert({
      title: 'Backup Restored',
      message: 'Backup restored successfully.',
      variant: 'success',
    });
  };

  const handleUploadClick = () => {
    setUploadModalOpen(true);
  };

  const uploadFiles = async (entries: UploadEntry[], serverId?: string) => {
    if (entries.length === 0) return;

    const uploadItems: Parameters<typeof enqueueUploads>[0] = [];
    for (const { file } of entries) {
      const ext = file.name.split('.').pop()?.toLowerCase();
      if (ext !== 'zip' && ext !== 'rar') {
        await showAlert({
          title: 'Invalid Backup File',
          message: `File ${file.name} is not a valid backup file (.zip or .rar only).`,
          variant: 'danger',
        });
        continue;
      }
      uploadItems.push({
        input: {
          file,
          name: file.name,
          target: { kind: 'backup', serverId },
          contentType: file.type,
        },
      });
    }

    try {
      if (uploadItems.length > 0) {
        uploadItems[uploadItems.length - 1].callbacks = {
          onComplete: () => void fetchBackups(),
        };
      }
      await enqueueUploads(uploadItems);
    } catch (error) {
      console.error('Failed to queue backups:', error);
      await showAlert({
        title: 'Upload Failed',
        message: 'Failed to queue backups.',
        variant: 'danger',
      });
    }
    if (fileInputRef.current) fileInputRef.current.value = '';
  };

  const handleFileChange = async (
    event: React.ChangeEvent<HTMLInputElement>,
  ) => {
    const files = event.target.files;
    if (files && files.length > 0) {
      await uploadFiles(
        getUploadEntries(files),
        id && id !== 'all' ? id : undefined,
      );
    }
  };

  const isGlobalView = !id || id === 'all';

  const visibleCreatingBackups = creatingBackups.filter(
    (b) => isGlobalView || b.serverId === id,
  );

  useEffect(() => {
    const draftTimer = window.setTimeout(() => {
      setAutoBackupDrafts((prev) => {
        const next: Record<string, AutoBackupDraft> = {};

        servers.forEach((server) => {
          const serverConfig: Omit<
            AutoBackupDraft,
            'saving' | 'dirty' | 'saved'
          > = {
            enabled: server.autoBackupEnabled ?? false,
            intervalValue: server.autoBackupIntervalValue ?? 24,
            intervalUnit: server.autoBackupIntervalUnit ?? 'hour',
            maxBackups: server.autoBackupMaxBackups ?? 10,
          };

          const existing = prev[server.id];
          if (!existing) {
            next[server.id] = {
              ...serverConfig,
              saving: false,
              dirty: false,
              saved: false,
            };
            return;
          }

          if (existing.dirty || existing.saving) {
            next[server.id] = existing;
            return;
          }

          next[server.id] = {
            ...serverConfig,
            saving: false,
            dirty: false,
            saved: false,
          };
        });

        return next;
      });
    }, 0);

    return () => window.clearTimeout(draftTimer);
  }, [servers]);

  const updateAutoBackupDraft = (
    serverId: string,
    patch: Partial<AutoBackupDraft>,
    markDirty = false,
  ) => {
    setAutoBackupDrafts((prev) => ({
      ...prev,
      [serverId]: {
        ...(prev[serverId] ?? {
          enabled: false,
          intervalValue: 24,
          intervalUnit: 'hour',
          maxBackups: 10,
          saving: false,
          dirty: false,
          saved: false,
        }),
        ...patch,
        dirty: markDirty
          ? true
          : (patch.dirty ?? prev[serverId]?.dirty ?? false),
      },
    }));
  };

  const handleSaveAutoBackup = async (serverId: string) => {
    const draft = autoBackupDrafts[serverId];
    if (!draft) return;

    const value = Number(draft.intervalValue);
    const limit = Number(draft.maxBackups);

    let minutes = value * 24 * 60;
    if (draft.intervalUnit === 'minute') {
      minutes = value;
    } else if (draft.intervalUnit === 'hour') {
      minutes = value * 60;
    }

    if (minutes < 5) {
      await showAlert({
        title: 'Invalid Interval',
        message: 'Automatic backup interval must be at least 5 minutes.',
        variant: 'danger',
      });
      return;
    }
    if (minutes > 30 * 24 * 60) {
      await showAlert({
        title: 'Invalid Interval',
        message: 'Automatic backup interval cannot exceed 30 days.',
        variant: 'danger',
      });
      return;
    }
    if (!Number.isFinite(limit) || limit <= 0) {
      await showAlert({
        title: 'Invalid Backup Limit',
        message: 'Max backups must be greater than 0.',
        variant: 'danger',
      });
      return;
    }

    updateAutoBackupDraft(serverId, { saving: true, saved: false });
    try {
      await api.updateServerAutoBackup(serverId, {
        enabled: draft.enabled,
        intervalValue: value,
        intervalUnit: draft.intervalUnit,
        maxBackups: limit,
      });
      updateAutoBackupDraft(serverId, {
        dirty: false,
        saved: true,
      });
      setTimeout(() => {
        updateAutoBackupDraft(serverId, { saved: false });
      }, 2500);
    } catch (error) {
      console.error('Failed to save auto backup config:', error);
      await showAlert({
        title: 'Save Failed',
        message: 'Failed to save automatic backup configuration.',
        variant: 'danger',
      });
    } finally {
      updateAutoBackupDraft(serverId, { saving: false });
    }
  };

  const [searchQuery, setSearchQuery] = useState('');

  const serverForBackup = (serverId?: string) =>
    serverId ? servers.find((server) => server.id === serverId) : undefined;

  const filteredBackups = backups.filter((backup) => {
    const q = searchQuery.trim().toLowerCase();
    if (!q) return true;
    return (
      backup.name.toLowerCase().includes(q) ||
      (backup.serverName ?? '').toLowerCase().includes(q)
    );
  });

  const totalBackupSizeMb = (
    backups.reduce((sum, b) => sum + (b.size || 0), 0) /
    1024 /
    1024
  ).toFixed(2);

  return (
    <div
      className={`tw:relative tw:flex tw:min-h-full tw:flex-col tw:gap-4 ${isDragging ? 'tw:rounded-xl tw:border-2 tw:border-dashed tw:border-primary tw:shadow-[0_0_0_2px_rgba(100,108,255,0.2)]' : ''}`}
      onDragOver={handleDragOver}
      onDragLeave={handleDragLeave}
      onDrop={handleDrop}
    >
      {modalDialog}
      <div className="tw:mb-5 tw:flex tw:flex-col tw:gap-3 tw:sm:flex-row tw:sm:items-center tw:sm:justify-between">
        <h1 className="tw:m-0">{t('backups.title')}</h1>
        <div className="tw:flex tw:flex-wrap tw:items-center tw:gap-2.5 tw:max-[640px]:w-full">
          <Button
            className="tw:max-[640px]:min-w-0 tw:max-[640px]:flex-1 tw:max-[640px]:justify-center tw:max-[640px]:px-2"
            onClick={handleUploadClick}
            variant="secondary"
            aria-label={t('backups.uploadBackup')}
            title={t('backups.uploadBackup')}
          >
            <Upload size={20} />{' '}
            <span className="tw:max-[640px]:hidden">
              {t('backups.uploadBackup')}
            </span>
          </Button>
          <Button
            className="tw:max-[640px]:min-w-0 tw:max-[640px]:flex-1 tw:max-[640px]:justify-center tw:max-[640px]:px-2"
            onClick={() => setCreateModalOpen(true)}
            aria-label={t('backups.createBackup')}
            title={t('backups.createBackup')}
          >
            <Plus size={20} />{' '}
            <span className="tw:max-[640px]:hidden">
              {t('backups.createBackup')}
            </span>
          </Button>
        </div>
      </div>
      {isDragging && (
        <div className="tw:absolute tw:inset-0 tw:z-50 tw:flex tw:items-center tw:justify-center tw:rounded-xl tw:bg-primary/10 tw:backdrop-blur-sm tw:pointer-events-none">
          <div className="tw:flex tw:flex-col tw:items-center tw:gap-2.5 tw:text-[1.2rem] tw:font-bold tw:text-text-main">
            <Upload size={48} />
            <span>{t('backups.dropHint')}</span>
          </div>
        </div>
      )}
      <AutomaticBackupSettings
        canConfigure={user?.role === 'admin'}
        servers={servers}
        drafts={autoBackupDrafts}
        onUpdate={updateAutoBackupDraft}
        onSave={handleSaveAutoBackup}
      />

      <div className="tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-5">
        <div className="tw:mb-4 tw:flex tw:flex-wrap tw:items-center tw:justify-between tw:gap-3">
          <div className="tw:flex tw:flex-wrap tw:items-center tw:gap-2.5">
            <Archive size={18} className="tw:shrink-0 tw:text-primary" />
            <h2 className="tw:m-0 tw:text-lg tw:font-semibold">
              {t('backups.title')}
            </h2>
            <span className="tw:shrink-0 tw:whitespace-nowrap tw:rounded-full tw:border tw:border-border tw:bg-[var(--bg-elevated)] tw:px-2.5 tw:py-0.5 tw:text-xs tw:font-medium tw:text-text-muted">
              {backups.length} · {totalBackupSizeMb} MB
            </span>
          </div>
          {backups.length > 0 && (
            <div className="tw:relative tw:w-full tw:sm:w-64">
              <Search
                size={14}
                className="tw:pointer-events-none tw:absolute tw:left-3 tw:top-1/2 tw:-translate-y-1/2 tw:text-text-muted"
              />
              <input
                type="search"
                value={searchQuery}
                onChange={(e) => setSearchQuery(e.target.value)}
                placeholder={t('backups.searchPlaceholder')}
                aria-label="Search backups"
                className={`${INPUT_CLASS} tw:pl-8`}
              />
            </div>
          )}
        </div>
        <input
          type="file"
          aria-label="Upload backup files"
          ref={fileInputRef}
          onChange={handleFileChange}
          className="tw:hidden"
          accept=".zip,.rar"
          multiple
        />
        <table className="tw:box-border tw:w-full tw:border-collapse tw:text-sm tw:[&_th]:border-b tw:[&_th]:border-border tw:[&_th]:px-3.5 tw:[&_th]:py-2.5 tw:[&_th]:text-left tw:[&_th]:text-xs tw:[&_th]:font-semibold tw:[&_th]:tracking-[0.05em] tw:[&_th]:text-text-muted tw:[&_th]:uppercase tw:[&_td]:border-b tw:[&_td]:border-border/70 tw:[&_td]:px-3.5 tw:[&_td]:py-3 tw:[&_td]:text-left tw:[&_tr:last-child_td]:border-b-0 tw:[&_tbody_tr]:transition-colors tw:[&_tbody_tr:hover]:bg-[var(--bg-elevated)]/60 tw:max-[1100px]:[&_thead]:hidden tw:max-[1100px]:[&_tbody]:block tw:max-[1100px]:[&_tr]:mb-2.5 tw:max-[1100px]:[&_tr]:block tw:max-[1100px]:[&_tr]:rounded-[10px] tw:max-[1100px]:[&_tr]:border tw:max-[1100px]:[&_tr]:border-border tw:max-[1100px]:[&_tr]:p-2 tw:max-[1100px]:[&_td]:block tw:max-[1100px]:[&_td]:box-border tw:max-[1100px]:[&_td]:w-full tw:max-[1100px]:[&_td]:!border-0 tw:max-[1100px]:[&_td]:!p-[6px_4px] tw:max-[1100px]:[&_td]:before:mb-0.5 tw:max-[1100px]:[&_td]:before:block tw:max-[1100px]:[&_td]:before:text-[0.72rem] tw:max-[1100px]:[&_td]:before:text-text-muted tw:max-[1100px]:[&_td]:before:uppercase tw:max-[1100px]:[&_td]:before:content-[attr(data-label)]">
          <thead>
            <tr>
              <th>{t('common.name')}</th>
              <th>{t('common.server')}</th>
              <th>{t('backups.storage')}</th>
              <th>{t('backups.dateTime')}</th>
              <th>{t('backups.size')}</th>
              <th className="tw:!text-right">{t('common.actions')}</th>
            </tr>
          </thead>
          <tbody>
            {visibleCreatingBackups.map((backup) => (
              <tr key={backup.requestId}>
                <td data-label="Name">
                  <div className="tw:flex tw:min-w-0 tw:items-center tw:gap-2">
                    <Loader2
                      className="tw:shrink-0 tw:animate-spin"
                      size={16}
                    />
                    <div className="tw:min-w-0">
                      <div className="tw:break-all">{backup.name}</div>
                      <div className="tw:text-[0.8em] tw:text-text-muted">
                        {backup.progressMessage}
                      </div>
                    </div>
                  </div>
                  {backup.progress !== undefined && (
                    <div className="tw:mt-1.5 tw:h-1 tw:w-full tw:overflow-hidden tw:rounded tw:bg-[var(--bg-elevated)]">
                      <div
                        className="tw:h-full tw:rounded tw:bg-primary tw:transition-[width] tw:duration-300"
                        style={{ width: `${backup.progress}%` }}
                      />
                    </div>
                  )}
                </td>
                <td data-label="Server">{backup.serverName || '-'}</td>
                <td data-label="Storage">-</td>
                <td data-label="Date & Time">-</td>
                <td data-label="Size">-</td>
                <td data-label="Actions">
                  <div className="tw:flex tw:justify-end tw:gap-1.5">
                    <Button
                      variant="secondary"
                      onClick={() => handleCancelBackup(backup.requestId!)}
                      title="Dismiss / Cancel"
                    >
                      <X size={16} /> Cancel
                    </Button>
                  </div>
                </td>
              </tr>
            ))}
            {filteredBackups.map((backup) => (
              <tr key={backup.name}>
                <td data-label="Name">
                  <div className="tw:flex tw:min-w-0 tw:items-center tw:gap-2">
                    <FileArchive
                      size={16}
                      className="tw:shrink-0 tw:text-primary"
                    />
                    <span className="tw:min-w-0 tw:break-all tw:font-mono tw:text-[0.85rem] tw:text-text-main">
                      {backup.name}
                    </span>
                  </div>
                </td>
                <td data-label="Server">
                  {backup.serverName ? (
                    <div className="tw:flex tw:items-center tw:gap-2">
                      {serverForBackup(backup.serverId) ? (
                        <img
                          src={api.getServerIconUrl(backup.serverId!)}
                          alt="Server icon"
                          className="tw:h-6 tw:w-6 tw:shrink-0 tw:rounded-md tw:object-contain [image-rendering:pixelated]"
                          onError={(event) => {
                            event.currentTarget.style.display = 'none';
                          }}
                        />
                      ) : null}
                      <span>{backup.serverName}</span>
                    </div>
                  ) : (
                    <span className="tw:text-text-muted">None</span>
                  )}
                </td>
                <td data-label="Storage">
                  {backup.storage_backend === 's3' ? (
                    <span className="tw:inline-flex tw:items-center tw:gap-1 tw:rounded-full tw:border tw:border-primary/35 tw:bg-primary/15 tw:px-2.5 tw:py-0.5 tw:text-xs tw:font-medium tw:text-primary">
                      <Cloud size={12} />
                      S3
                    </span>
                  ) : (
                    <span className="tw:inline-flex tw:items-center tw:gap-1 tw:rounded-full tw:border tw:border-border tw:bg-[var(--bg-elevated)] tw:px-2.5 tw:py-0.5 tw:text-xs tw:font-medium tw:text-text-muted">
                      <HardDrive size={12} />
                      Local
                    </span>
                  )}
                </td>
                <td data-label="Date & Time" className="tw:text-text-muted">
                  {formatBackupDateTime(backup.createdAt)}
                </td>
                <td data-label="Size" className="tw:font-mono tw:text-xs">
                  {(backup.size / 1024 / 1024).toFixed(2)} MB
                </td>
                <td data-label="Actions">
                  <div className="tw:flex tw:items-center tw:justify-end tw:gap-1.5">
                    {user?.role === 'admin' && (
                      <button
                        type="button"
                        className="tw:flex tw:min-h-[40px] tw:min-w-[40px] tw:cursor-pointer tw:items-center tw:justify-center tw:rounded-lg tw:border tw:border-transparent tw:bg-transparent tw:p-0 tw:text-text-muted tw:transition-all tw:duration-150 tw:hover:border-border tw:hover:bg-[var(--bg-elevated)] tw:hover:text-text-main"
                        aria-label={t('backups.editAssociation')}
                        title={t('backups.editAssociation')}
                        onClick={() => handleEditClick(backup)}
                      >
                        <Edit size={16} />
                      </button>
                    )}
                    <a
                      className="tw:flex tw:min-h-[40px] tw:min-w-[40px] tw:cursor-pointer tw:items-center tw:justify-center tw:rounded-lg tw:border tw:border-transparent tw:bg-transparent tw:p-0 tw:text-text-muted tw:transition-all tw:duration-150 tw:hover:border-border tw:hover:bg-[var(--bg-elevated)] tw:hover:text-text-main"
                      aria-label={t('backups.download')}
                      title={t('backups.download')}
                      href={api.getBackupDownloadUrl(backup.name)}
                      target="_blank"
                      rel="noreferrer"
                    >
                      <Download size={16} />
                    </a>
                    <button
                      type="button"
                      className="tw:flex tw:min-h-[40px] tw:min-w-[40px] tw:cursor-pointer tw:items-center tw:justify-center tw:rounded-lg tw:border tw:border-transparent tw:bg-transparent tw:p-0 tw:text-text-muted tw:transition-all tw:duration-150 tw:hover:border-border tw:hover:bg-[var(--bg-elevated)] tw:hover:text-text-main"
                      aria-label={t('backups.restore')}
                      title={t('backups.restore')}
                      onClick={() => handleRestoreClick(backup.name)}
                    >
                      <RotateCcw size={16} />
                    </button>
                    <button
                      type="button"
                      className="tw:flex tw:min-h-[40px] tw:min-w-[40px] tw:cursor-pointer tw:items-center tw:justify-center tw:rounded-lg tw:border tw:border-transparent tw:bg-transparent tw:p-0 tw:text-text-muted tw:transition-all tw:duration-150 tw:hover:border-red-500/30 tw:hover:bg-red-500/10 tw:hover:text-[var(--badge-red-text)]"
                      aria-label={t('common.delete')}
                      title={t('common.delete')}
                      onClick={() => handleDelete(backup.name)}
                    >
                      <Trash2 size={16} />
                    </button>
                  </div>
                </td>
              </tr>
            ))}
            {filteredBackups.length === 0 &&
              visibleCreatingBackups.length === 0 && (
                <tr>
                  <td
                    colSpan={6}
                    className="tw:!p-6 tw:!text-center tw:!text-text-muted"
                  >
                    {t('backups.empty')}
                  </td>
                </tr>
              )}
          </tbody>
        </table>
      </div>

      <CreateBackupModal
        isOpen={isCreateModalOpen}
        onClose={() => setCreateModalOpen(false)}
        onCreate={handleCreateBackup}
        servers={servers}
        defaultServerId={!isGlobalView ? id : undefined}
      />

      <UploadBackupModal
        isOpen={isUploadModalOpen}
        onClose={() => setUploadModalOpen(false)}
        onUpload={(file, serverId) => uploadFiles([{ file }], serverId)}
        servers={servers}
        defaultServerId={!isGlobalView ? id : undefined}
      />

      {backupToEdit && (
        <EditBackupModal
          isOpen={isEditModalOpen}
          onClose={() => {
            setEditModalOpen(false);
            setBackupToEdit(null);
          }}
          onUpdate={handleUpdateBackup}
          servers={servers}
          currentServerId={backupToEdit.serverId}
          backupName={backupToEdit.name}
        />
      )}

      {selectedBackup && (
        <RestoreBackupModal
          isOpen={restoreModalOpen}
          onClose={() => {
            setRestoreModalOpen(false);
            setSelectedBackup(null);
          }}
          onRestore={handleRestore}
          backupName={selectedBackup}
          servers={servers}
        />
      )}

      {backupToDelete && (
        <ConfirmationModal
          isOpen={!!backupToDelete}
          onClose={() => setBackupToDelete(null)}
          onConfirm={confirmDelete}
          title="Delete Backup"
          message={`Are you sure you want to delete the backup "${backupToDelete}"? This action cannot be undone.`}
          confirmText="Delete"
          isDangerous={true}
        />
      )}
    </div>
  );
};

export default Backups;
