import {
  ArrowUp,
  ChevronRight,
  Download,
  Edit2,
  File as FileIcon,
  Folder,
  FolderUp,
  Home,
  Plus,
  RefreshCw,
  Terminal,
  Trash2,
  Upload,
} from 'lucide-react';

import React, { useCallback, useEffect, useState } from 'react';

import { useUploads } from '../../context/UploadContext';
import { useModalDialog } from '../../hooks/useModalDialog';
import { api } from '../../services/api';
import type { FileEntry, ServerSFTPInfo } from '../../types';
import { getApiErrorMessage } from '../../utils/apiError';
import {
  formatFileSize,
  getParentServerPath,
  isEditableFile,
  joinServerPath,
} from '../../utils/fileExplorer';
import {
  type UploadEntry,
  getDroppedUploadEntries,
  getRootFolders,
  getUploadEntries,
} from '../../utils/uploadEntries';
import { Button } from '../ui/Button';
import { CopyButton } from '../ui/CopyButton';
import { Modal } from '../ui/Modal';
import FileEditor from './FileEditor';

interface FileExplorerProps {
  serverId: string;
}

const FileExplorer: React.FC<FileExplorerProps> = ({ serverId }) => {
  const [currentPath, setCurrentPath] = useState('/');
  const [files, setFiles] = useState<FileEntry[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [editingFile, setEditingFile] = useState<string | null>(null);
  const [creatingDir, setCreatingDir] = useState(false);
  const [newDirName, setNewDirName] = useState('');
  const [filePendingDelete, setFilePendingDelete] = useState<FileEntry | null>(
    null,
  );
  const [deletingFile, setDeletingFile] = useState(false);
  const [sftpInfo, setSftpInfo] = useState<ServerSFTPInfo | null>(null);
  const [showSFTPPanel, setShowSFTPPanel] = useState(false);
  const { showAlert, showConfirm, modalDialog } = useModalDialog();
  const fileInputRef = React.useRef<HTMLInputElement>(null);
  const folderInputRef = React.useRef<HTMLInputElement>(null);
  const { enqueueUploads } = useUploads();

  const loadFiles = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const response = await api.listFiles(serverId, currentPath);
      setFiles(response.data || []);
    } catch (err: unknown) {
      setError(getApiErrorMessage(err, 'Failed to load files'));
    } finally {
      setLoading(false);
    }
  }, [serverId, currentPath]);

  useEffect(() => {
    const loadTimer = window.setTimeout(() => {
      void loadFiles();
    }, 0);
    return () => window.clearTimeout(loadTimer);
  }, [loadFiles]);

  useEffect(() => {
    let active = true;
    const fetchSFTPInfo = async () => {
      if (!api.getServerSFTPInfo) return;
      try {
        const response = await api.getServerSFTPInfo(serverId);
        if (active) {
          setSftpInfo(response.data ?? null);
        }
      } catch {
        if (active) {
          setSftpInfo(null);
        }
      }
    };
    void fetchSFTPInfo();
    return () => {
      active = false;
    };
  }, [serverId]);

  const handleUp = () => {
    if (currentPath === '/') return;
    const parentPath = getParentServerPath(currentPath);
    setCurrentPath(parentPath);
  };

  const handleFileClick = (file: FileEntry) => {
    if (file.isDirectory) {
      const newPath = joinServerPath(currentPath, file.name);
      setCurrentPath(newPath);
    } else {
      if (!isEditableFile(file.name)) {
        void showAlert({
          title: 'Cannot Edit File',
          message: 'This file type cannot be edited.',
          variant: 'danger',
        });
        return;
      }
      const filePath = joinServerPath(currentPath, file.name);
      setEditingFile(filePath);
    }
  };

  const handleDelete = (file: FileEntry) => {
    setFilePendingDelete(file);
  };

  const handleConfirmDelete = async () => {
    if (!filePendingDelete || deletingFile) return;

    const filePath = joinServerPath(currentPath, filePendingDelete.name);

    setDeletingFile(true);
    try {
      await api.deleteFile(serverId, filePath);
      setFilePendingDelete(null);
      void loadFiles();
    } catch (err: unknown) {
      setError(getApiErrorMessage(err, 'Failed to delete file'));
    } finally {
      setDeletingFile(false);
    }
  };

  const handleCreateDir = async () => {
    if (!newDirName) return;
    const newPath = joinServerPath(currentPath, newDirName);

    try {
      await api.createDirectory(serverId, newPath);
      setCreatingDir(false);
      setNewDirName('');
      await loadFiles();
    } catch (err: unknown) {
      await showAlert({
        title: 'Action Failed',
        message: getApiErrorMessage(err, 'Failed to create directory'),
        variant: 'danger',
      });
    }
  };

  const [isDragging, setIsDragging] = useState(false);

  const handleUploadEntries = async (entries: UploadEntry[]) => {
    if (entries.length === 0) return;

    for (const folderName of getRootFolders(entries)) {
      if (files.some((file) => file.name === folderName && file.isDirectory)) {
        await showAlert({
          title: 'Folder Already Exists',
          message: `A folder named "${folderName}" already exists. Please delete it or rename it before uploading.`,
          variant: 'danger',
        });
        return;
      }
    }

    const shouldUpload = await showConfirm({
      title: 'Upload Files',
      message:
        entries.length === 1
          ? `Are you sure you want to upload ${entries[0].file.name}?`
          : `Are you sure you want to upload ${entries.length} items?`,
      confirmText: 'Upload',
    });
    if (!shouldUpload) return;

    try {
      const lastEntryIndex = entries.length - 1;
      await enqueueUploads(
        entries.map((entry, index) => ({
          input: {
            file: entry.file,
            name: entry.file.name,
            target: {
              kind: 'server-file',
              serverId,
              directoryPath: currentPath,
              relativePath: entry.relativePath,
            },
            contentType: entry.file.type,
          },
          callbacks:
            index === lastEntryIndex
              ? { onComplete: () => void loadFiles() }
              : undefined,
        })),
      );
    } catch (err: unknown) {
      await showAlert({
        title: 'Upload Failed',
        message: getApiErrorMessage(err, 'Failed to queue file'),
        variant: 'danger',
      });
    }
  };

  const handleUploadClick = () => {
    fileInputRef.current?.click();
  };

  const handleFolderClick = () => {
    folderInputRef.current?.click();
  };

  const handleFileChange = async (e: React.ChangeEvent<HTMLInputElement>) => {
    if (e.target.files?.length) {
      await handleUploadEntries(getUploadEntries(e.target.files));
      if (fileInputRef.current) fileInputRef.current.value = '';
    }
  };

  const handleFolderChange = async (e: React.ChangeEvent<HTMLInputElement>) => {
    if (e.target.files?.length) {
      await handleUploadEntries(getUploadEntries(e.target.files));
      if (folderInputRef.current) folderInputRef.current.value = '';
    }
  };

  const handleDragOver = (e: React.DragEvent) => {
    e.preventDefault();
    e.stopPropagation();
    setIsDragging(true);
  };

  const handleDragLeave = (e: React.DragEvent) => {
    e.preventDefault();
    e.stopPropagation();
    setIsDragging(false);
  };

  const handleDrop = async (e: React.DragEvent) => {
    e.preventDefault();
    e.stopPropagation();
    setIsDragging(false);

    try {
      await handleUploadEntries(
        await getDroppedUploadEntries(e.dataTransfer.items),
      );
    } catch (err: unknown) {
      const errorMessage =
        err instanceof Error ? err.message : 'Failed to read dropped files';
      await showAlert({
        title: 'Upload Failed',
        message: errorMessage,
        variant: 'danger',
      });
    }
  };

  const handleDownload = async (file: FileEntry) => {
    try {
      const filePath = joinServerPath(currentPath, file.name);
      const response = await api.downloadFile(
        serverId,
        filePath,
        file.isDirectory,
      );
      const url = window.URL.createObjectURL(new Blob([response.data]));
      const link = document.createElement('a');
      link.href = url;
      const downloadName = file.isDirectory ? `${file.name}.zip` : file.name;
      link.setAttribute('download', downloadName);
      document.body.appendChild(link);
      link.click();
      link.remove();
    } catch {
      await showAlert({
        title: 'Download Failed',
        message: 'Failed to download.',
        variant: 'danger',
      });
    }
  };

  if (editingFile) {
    return (
      <FileEditor
        serverId={serverId}
        filePath={editingFile}
        onClose={() => {
          setEditingFile(null);
          void loadFiles();
        }}
      />
    );
  }

  const pathParts = currentPath.split('/').filter(Boolean);

  return (
    <div
      className="tw:relative tw:flex tw:h-[600px] tw:flex-col tw:rounded-lg tw:border tw:border-border tw:bg-bg-card tw:shadow-sm tw:max-[1025px]:h-auto tw:max-[1025px]:min-h-[360px] tw:max-[1025px]:flex-1"
      onDragOver={handleDragOver}
      onDragLeave={handleDragLeave}
      onDrop={handleDrop}
      style={{
        borderColor: isDragging ? 'var(--primary)' : 'var(--border-color)',
        boxShadow: isDragging ? '0 0 0 2px rgba(100, 108, 255, 0.2)' : 'none',
      }}
    >
      {modalDialog}
      <Modal
        isOpen={filePendingDelete !== null}
        onClose={() => {
          if (!deletingFile) setFilePendingDelete(null);
        }}
        title={`Delete ${filePendingDelete?.isDirectory ? 'Folder' : 'File'}`}
        contentClassName="tw:max-w-[440px]!"
      >
        <div className="tw:flex tw:flex-col tw:gap-5">
          <div className="tw:flex tw:items-start tw:gap-3.5 tw:rounded-xl tw:border tw:border-red-500/30 tw:bg-red-500/10 tw:p-3.5">
            <div className="tw:flex tw:h-9 tw:w-9 tw:shrink-0 tw:items-center tw:justify-center tw:rounded-lg tw:border tw:border-red-500/30 tw:bg-red-500/15 tw:text-[var(--badge-red-text)]">
              <Trash2 size={18} />
            </div>
            <div className="tw:min-w-0 tw:text-sm tw:leading-relaxed">
              <p className="tw:m-0 tw:font-medium tw:text-text-main">
                Delete <strong>{filePendingDelete?.name || 'this item'}</strong>
                ?
              </p>
              <p className="tw:m-0 tw:mt-1 tw:text-xs tw:text-[var(--badge-red-text)]">
                This action cannot be undone.
              </p>
            </div>
          </div>
          <div className="tw:flex tw:justify-end tw:gap-2.5 tw:border-t tw:border-border/60 tw:pt-4 tw:max-[640px]:flex-col tw:max-[640px]:[&_button]:w-full">
            <Button
              variant="secondary"
              onClick={() => setFilePendingDelete(null)}
              disabled={deletingFile}
            >
              Cancel
            </Button>
            <Button
              variant="danger"
              onClick={handleConfirmDelete}
              disabled={deletingFile}
            >
              <Trash2 size={15} />
              {deletingFile ? 'Deleting...' : 'Delete'}
            </Button>
          </div>
        </div>
      </Modal>
      {isDragging && (
        <div className="tw:pointer-events-none tw:absolute tw:inset-0 tw:z-50 tw:flex tw:items-center tw:justify-center tw:rounded-lg tw:bg-primary/10 tw:backdrop-blur-[2px]">
          <div className="tw:flex tw:flex-col tw:items-center tw:gap-2.5 tw:text-[1.2rem] tw:font-bold tw:text-text-main">
            <Upload size={48} />
            <span>Drop files to upload</span>
          </div>
        </div>
      )}
      <div className="tw:flex tw:flex-wrap tw:items-center tw:justify-between tw:gap-2 tw:border-b tw:border-border tw:p-3 tw:sm:p-4">
        <div className="tw:flex tw:min-w-0 tw:flex-1 tw:items-center tw:gap-2 tw:overflow-hidden tw:text-sm tw:text-text-muted tw:max-[769px]:gap-1 tw:max-[769px]:text-xs">
          <button
            type="button"
            onClick={() => setCurrentPath('/')}
            className="tw:flex tw:shrink-0 tw:cursor-pointer tw:items-center tw:border-0 tw:bg-transparent tw:p-0 tw:text-inherit tw:hover:text-text-main"
          >
            <Home className="tw:w-4 tw:h-4" size={16} />
          </button>
          {pathParts.map((part, index) => {
            const path = '/' + pathParts.slice(0, index + 1).join('/');
            return (
              <React.Fragment key={path}>
                <ChevronRight
                  className="tw:h-4 tw:w-4 tw:shrink-0 tw:text-text-muted/60"
                  size={16}
                />
                <button
                  type="button"
                  onClick={() => setCurrentPath(path)}
                  className="tw:flex tw:max-w-[150px] tw:cursor-pointer tw:items-center tw:overflow-hidden tw:border-0 tw:bg-transparent tw:p-0 tw:text-ellipsis tw:whitespace-nowrap tw:text-inherit tw:hover:text-text-main tw:max-[769px]:px-1"
                >
                  {part}
                </button>
              </React.Fragment>
            );
          })}
        </div>
        <div className="tw:flex tw:flex-wrap tw:items-center tw:gap-1.5 tw:sm:gap-2">
          {sftpInfo?.enabled && (
            <button
              type="button"
              onClick={() => setShowSFTPPanel((prev) => !prev)}
              aria-expanded={showSFTPPanel}
              className={`tw:inline-flex tw:cursor-pointer tw:items-center tw:gap-1.5 tw:rounded-md tw:border tw:px-2.5 tw:py-1.5 tw:text-xs tw:font-medium tw:transition-all tw:duration-200 ${
                showSFTPPanel
                  ? 'tw:border-primary/40 tw:bg-primary/15 tw:text-primary'
                  : 'tw:border-border tw:bg-[var(--bg-elevated)] tw:text-text-main tw:hover:border-primary/40 tw:hover:bg-[var(--bg-elevated-hover)]'
              }`}
              title="SFTP Connection Details"
            >
              <Terminal size={14} />
              <span>SFTP Connection</span>
            </button>
          )}
          <button
            type="button"
            onClick={() => void loadFiles()}
            className="tw:flex tw:cursor-pointer tw:items-center tw:justify-center tw:rounded-md tw:border-0 tw:bg-transparent tw:p-2 tw:text-text-muted tw:transition-all tw:duration-200 tw:hover:bg-[var(--bg-elevated)] tw:hover:text-text-main tw:disabled:cursor-not-allowed tw:disabled:bg-transparent tw:disabled:opacity-50 tw:disabled:text-text-muted"
            title="Refresh"
          >
            <RefreshCw
              size={16}
              className={loading ? 'tw:animate-spin' : undefined}
            />
          </button>
          <button
            type="button"
            onClick={handleUp}
            disabled={currentPath === '/'}
            className="tw:flex tw:cursor-pointer tw:items-center tw:justify-center tw:rounded-md tw:border-0 tw:bg-transparent tw:p-2 tw:text-text-muted tw:transition-all tw:duration-200 tw:hover:bg-[var(--bg-elevated)] tw:hover:text-text-main tw:disabled:cursor-not-allowed tw:disabled:bg-transparent tw:disabled:opacity-50 tw:disabled:text-text-muted"
            title="Go Up"
          >
            <ArrowUp size={16} />
          </button>
          <button
            type="button"
            onClick={() => setCreatingDir(true)}
            className="tw:flex tw:cursor-pointer tw:items-center tw:justify-center tw:rounded-md tw:border-0 tw:bg-transparent tw:p-2 tw:text-text-muted tw:transition-all tw:duration-200 tw:hover:bg-[var(--bg-elevated)] tw:hover:text-text-main tw:disabled:cursor-not-allowed tw:disabled:bg-transparent tw:disabled:opacity-50 tw:disabled:text-text-muted"
            title="New Folder"
          >
            <Plus size={16} />
          </button>
          <button
            type="button"
            onClick={handleUploadClick}
            className="tw:flex tw:cursor-pointer tw:items-center tw:justify-center tw:rounded-md tw:border-0 tw:bg-transparent tw:p-2 tw:text-text-muted tw:transition-all tw:duration-200 tw:hover:bg-[var(--bg-elevated)] tw:hover:text-text-main tw:disabled:cursor-not-allowed tw:disabled:bg-transparent tw:disabled:opacity-50 tw:disabled:text-text-muted"
            title="Upload File"
          >
            <Upload size={16} />
          </button>
          <button
            type="button"
            onClick={handleFolderClick}
            className="tw:flex tw:cursor-pointer tw:items-center tw:justify-center tw:rounded-md tw:border-0 tw:bg-transparent tw:p-2 tw:text-text-muted tw:transition-all tw:duration-200 tw:hover:bg-[var(--bg-elevated)] tw:hover:text-text-main tw:disabled:cursor-not-allowed tw:disabled:bg-transparent tw:disabled:opacity-50 tw:disabled:text-text-muted"
            title="Upload Folder"
          >
            <FolderUp size={16} />
          </button>
          <input
            type="file"
            aria-label="Upload files"
            ref={fileInputRef}
            onChange={handleFileChange}
            className="tw:hidden"
            multiple
          />
          <input
            type="file"
            aria-label="Upload folder"
            ref={folderInputRef}
            onChange={handleFolderChange}
            className="tw:hidden"
            {...({
              webkitdirectory: '',
              directory: '',
            } as React.InputHTMLAttributes<HTMLInputElement> & {
              webkitdirectory?: string;
            })}
          />
        </div>
      </div>

      {sftpInfo?.enabled && showSFTPPanel && (
        <section
          aria-label="SFTP Connection Details"
          className="tw:border-b tw:border-border tw:bg-[var(--bg-elevated)]/60 tw:p-4"
        >
          <div className="tw:mb-3 tw:flex tw:flex-wrap tw:items-center tw:justify-between tw:gap-2">
            <div className="tw:flex tw:items-center tw:gap-2">
              <Terminal size={16} className="tw:shrink-0 tw:text-primary" />
              <strong className="tw:text-sm tw:text-text-main">
                SFTP Connection
              </strong>
              <span
                className={`tw:rounded-full tw:border tw:px-2 tw:py-0.5 tw:text-xs tw:font-semibold ${
                  sftpInfo.can_write
                    ? 'tw:border-emerald-500/30 tw:bg-emerald-500/15 tw:text-[var(--badge-emerald-text)]'
                    : 'tw:border-amber-500/30 tw:bg-amber-500/15 tw:text-[var(--badge-amber-text)]'
                }`}
              >
                {sftpInfo.can_write ? 'Read/Write' : 'Read-Only'}
              </span>
            </div>
            <CopyButton
              text={`sftp://${sftpInfo.username}@${sftpInfo.host}:${sftpInfo.port}`}
              className="tw:min-h-[32px]! tw:px-2.5 tw:py-1 tw:text-xs"
            >
              Copy sftp:// URI
            </CopyButton>
          </div>

          <div className="tw:grid tw:grid-cols-1 tw:gap-2.5 tw:sm:grid-cols-3">
            <div className="tw:rounded-lg tw:border tw:border-border tw:bg-bg-card tw:p-2.5">
              <div className="tw:mb-1 tw:text-[0.7rem] tw:font-semibold tw:tracking-wider tw:text-text-muted tw:uppercase">
                Host
              </div>
              <div className="tw:flex tw:items-center tw:justify-between tw:gap-2">
                <code className="tw:truncate tw:font-mono tw:text-xs tw:text-text-main">
                  {sftpInfo.host}
                </code>
                <CopyButton
                  text={sftpInfo.host}
                  className="tw:min-h-[28px]! tw:px-2 tw:py-1 tw:text-xs"
                  aria-label="Copy SFTP host"
                />
              </div>
            </div>

            <div className="tw:rounded-lg tw:border tw:border-border tw:bg-bg-card tw:p-2.5">
              <div className="tw:mb-1 tw:text-[0.7rem] tw:font-semibold tw:tracking-wider tw:text-text-muted tw:uppercase">
                Port
              </div>
              <div className="tw:flex tw:items-center tw:justify-between tw:gap-2">
                <code className="tw:font-mono tw:text-xs tw:text-text-main">
                  {sftpInfo.port}
                </code>
                <CopyButton
                  text={String(sftpInfo.port)}
                  className="tw:min-h-[28px]! tw:px-2 tw:py-1 tw:text-xs"
                  aria-label="Copy SFTP port"
                />
              </div>
            </div>

            <div className="tw:rounded-lg tw:border tw:border-border tw:bg-bg-card tw:p-2.5">
              <div className="tw:mb-1 tw:text-[0.7rem] tw:font-semibold tw:tracking-wider tw:text-text-muted tw:uppercase">
                Username
              </div>
              <div className="tw:flex tw:items-center tw:justify-between tw:gap-2">
                <code className="tw:truncate tw:font-mono tw:text-xs tw:text-text-main">
                  {sftpInfo.username}
                </code>
                <CopyButton
                  text={sftpInfo.username}
                  className="tw:min-h-[28px]! tw:px-2 tw:py-1 tw:text-xs"
                  aria-label="Copy SFTP username"
                />
              </div>
            </div>
          </div>

          <div className="tw:mt-2.5 tw:grid tw:grid-cols-1 tw:gap-2.5 tw:md:grid-cols-2">
            <div className="tw:rounded-lg tw:border tw:border-border tw:bg-bg-card tw:p-2.5">
              <div className="tw:mb-1 tw:text-[0.7rem] tw:font-semibold tw:tracking-wider tw:text-text-muted tw:uppercase">
                Connection URI
              </div>
              <div className="tw:flex tw:items-center tw:justify-between tw:gap-2">
                <code className="tw:truncate tw:font-mono tw:text-xs tw:text-primary">
                  {`sftp://${sftpInfo.username}@${sftpInfo.host}:${sftpInfo.port}`}
                </code>
                <CopyButton
                  text={`sftp://${sftpInfo.username}@${sftpInfo.host}:${sftpInfo.port}`}
                  className="tw:min-h-[28px]! tw:px-2 tw:py-1 tw:text-xs"
                  aria-label="Copy SFTP URI"
                />
              </div>
            </div>

            {sftpInfo.host_fingerprint && (
              <div className="tw:rounded-lg tw:border tw:border-border tw:bg-bg-card tw:p-2.5">
                <div className="tw:mb-1 tw:text-[0.7rem] tw:font-semibold tw:tracking-wider tw:text-text-muted tw:uppercase">
                  Host Fingerprint
                </div>
                <div className="tw:flex tw:items-center tw:justify-between tw:gap-2">
                  <code className="tw:truncate tw:font-mono tw:text-xs tw:text-text-main">
                    {sftpInfo.host_fingerprint}
                  </code>
                  <CopyButton
                    text={sftpInfo.host_fingerprint}
                    className="tw:min-h-[28px]! tw:px-2 tw:py-1 tw:text-xs"
                    aria-label="Copy SFTP host fingerprint"
                  />
                </div>
              </div>
            )}
          </div>
        </section>
      )}

      {error && (
        <div className="tw:border-b tw:border-red-500/30 tw:bg-red-500/10 tw:p-4 tw:text-sm tw:text-[var(--badge-red-text)]">
          {error}
        </div>
      )}

      {creatingDir && (
        <div className="tw:flex tw:flex-wrap tw:items-center tw:gap-2 tw:border-b tw:border-border tw:bg-[var(--bg-elevated)] tw:p-2.5">
          <Folder size={16} className="tw:ml-1 tw:shrink-0 tw:text-primary" />
          <input
            type="text"
            aria-label="New folder name"
            value={newDirName}
            onChange={(e) => setNewDirName(e.target.value)}
            placeholder="New folder name..."
            className="tw:box-border tw:min-w-[140px] tw:flex-1 tw:rounded-lg tw:border tw:border-[var(--border-input)] tw:bg-[var(--bg-input)] tw:px-2.5 tw:py-1.5 tw:text-sm tw:text-text-main tw:outline-none tw:transition-all tw:duration-200 tw:ease-[ease] tw:focus:border-primary tw:placeholder:text-text-muted"
            onKeyDown={(e) => {
              if (e.key === 'Enter') void handleCreateDir();
              if (e.key === 'Escape') setCreatingDir(false);
            }}
          />
          <div className="tw:flex tw:shrink-0 tw:items-center tw:gap-2">
            <button
              type="button"
              onClick={() => void handleCreateDir()}
              className="tw:whitespace-nowrap tw:inline-flex tw:cursor-pointer tw:items-center tw:justify-center tw:gap-2 tw:rounded-lg tw:border tw:border-transparent tw:bg-primary tw:px-3 tw:py-1.5 tw:text-xs tw:leading-[1.5] tw:font-semibold tw:text-white tw:transition-all tw:duration-200"
            >
              Create
            </button>
            <button
              type="button"
              onClick={() => setCreatingDir(false)}
              className="tw:whitespace-nowrap tw:inline-flex tw:cursor-pointer tw:items-center tw:justify-center tw:gap-2 tw:rounded-lg tw:border tw:border-border tw:bg-[var(--bg-input)] tw:px-3 tw:py-1.5 tw:text-xs tw:leading-[1.5] tw:font-semibold tw:text-text-main tw:transition-all tw:duration-200"
            >
              Cancel
            </button>
          </div>
        </div>
      )}

      <div className="file-list-container tw:flex-1 tw:overflow-auto">
        {loading && (!files || files.length === 0) ? (
          <div className="tw:flex tw:h-full tw:min-h-[160px] tw:items-center tw:justify-center tw:text-text-muted">
            Loading...
          </div>
        ) : (
          <table className="tw:w-full tw:border-collapse tw:text-left tw:text-sm tw:[&_thead]:sticky tw:[&_thead]:top-0 tw:[&_thead]:z-10 tw:[&_thead]:bg-bg-sidebar tw:[&_thead]:text-xs tw:[&_thead]:text-text-muted tw:[&_thead]:uppercase tw:[&_th]:border-b tw:[&_th]:border-border tw:[&_th]:px-4 tw:[&_th]:py-2 tw:[&_th]:font-medium tw:[&_td]:border-b tw:[&_td]:border-border/70 tw:[&_td]:px-4 tw:[&_td]:py-3 tw:max-[769px]:[&_th]:px-2 tw:max-[769px]:[&_th]:py-1.5 tw:max-[769px]:[&_th]:text-[0.7rem] tw:max-[769px]:[&_td]:p-2 tw:max-[769px]:[&_td]:text-[0.8rem]">
            <thead>
              <tr>
                <th className="tw:w-8" aria-label="File type"></th>
                <th>Name</th>
                <th className="tw:w-32 tw:whitespace-nowrap">Size</th>
                <th className="tw:w-48 tw:whitespace-nowrap">Last Modified</th>
                <th className="tw:w-24">Actions</th>
              </tr>
            </thead>
            <tbody>
              {currentPath !== '/' && (
                <tr
                  className="tw:group tw:cursor-pointer tw:transition-colors tw:duration-200 tw:hover:bg-[var(--bg-elevated)]"
                  onClick={handleUp}
                >
                  <td className="tw:text-center">
                    <Folder size={16} className="tw:text-primary" />
                  </td>
                  <td className="tw:font-medium tw:text-primary">..</td>
                  <td className="tw:text-text-muted">-</td>
                  <td className="tw:text-text-muted">-</td>
                  <td aria-label="No actions available"></td>
                </tr>
              )}
              {(files || []).map((file) => (
                <tr
                  key={file.name}
                  className="tw:group tw:cursor-pointer tw:transition-colors tw:duration-200 tw:hover:bg-[var(--bg-elevated)]"
                  onClick={() => handleFileClick(file)}
                >
                  <td className="tw:text-center">
                    {file.isDirectory ? (
                      <Folder size={16} className="tw:text-primary" />
                    ) : (
                      <FileIcon size={16} className="tw:text-text-muted" />
                    )}
                  </td>
                  <td
                    className={`tw:max-w-[200px] tw:break-all tw:sm:max-w-none ${
                      file.isDirectory
                        ? 'tw:font-medium tw:text-primary'
                        : 'tw:text-text-main'
                    }`}
                  >
                    {file.name}
                  </td>
                  <td className="tw:whitespace-nowrap tw:text-text-muted">
                    {file.isDirectory ? '-' : formatFileSize(file.size)}
                  </td>
                  <td className="tw:whitespace-nowrap tw:text-text-muted">
                    {new Date(file.lastModified).toLocaleString()}
                  </td>
                  <td>
                    <div className="tw:flex tw:items-center tw:gap-1.5 tw:opacity-100 tw:transition-opacity tw:duration-200 tw:min-[1025px]:opacity-0 tw:min-[1025px]:group-hover:opacity-100 tw:min-[1025px]:group-focus-within:opacity-100 tw:[@media(hover:none)]:opacity-100">
                      {!file.isDirectory && isEditableFile(file.name) && (
                        <button
                          type="button"
                          onClick={(event) => {
                            event.stopPropagation();
                            handleFileClick(file);
                          }}
                          className="tw:cursor-pointer tw:rounded-sm tw:border-0 tw:bg-transparent tw:p-1 tw:text-text-muted tw:transition-all tw:duration-200 tw:hover:bg-[var(--bg-elevated-hover)] tw:hover:text-text-main"
                          title="Edit"
                        >
                          <Edit2 size={14} />
                        </button>
                      )}
                      <button
                        type="button"
                        onClick={(event) => {
                          event.stopPropagation();
                          void handleDownload(file);
                        }}
                        className="tw:cursor-pointer tw:rounded-sm tw:border-0 tw:bg-transparent tw:p-1 tw:text-text-muted tw:transition-all tw:duration-200 tw:hover:bg-[var(--bg-elevated-hover)] tw:hover:text-text-main"
                        title="Download"
                      >
                        <Download size={14} />
                      </button>
                      <button
                        type="button"
                        onClick={(event) => {
                          event.stopPropagation();
                          handleDelete(file);
                        }}
                        className="tw:cursor-pointer tw:rounded-sm tw:border-0 tw:bg-transparent tw:p-1 tw:text-text-muted tw:transition-all tw:duration-200 tw:hover:bg-[var(--bg-elevated-hover)] tw:hover:text-[var(--badge-red-text)]"
                        title="Delete"
                      >
                        <Trash2 size={14} />
                      </button>
                    </div>
                  </td>
                </tr>
              ))}
              {(!files || files.length === 0) && !loading && (
                <tr>
                  <td
                    colSpan={5}
                    className="tw:p-8 tw:text-center tw:text-text-muted"
                  >
                    Folder is empty
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        )}
      </div>
    </div>
  );
};

export default FileExplorer;
