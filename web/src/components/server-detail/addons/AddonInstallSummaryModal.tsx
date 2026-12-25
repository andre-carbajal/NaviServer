import React from 'react';

import type { AddonInstallDependency, AddonSearchResult } from '../../../types';
import { Button } from '../../ui/Button';
import { Modal } from '../../ui/Modal';

interface AddonInstallSummaryModalProps {
  isOpen: boolean;
  onClose: () => void;
  selectedInstallEntries: [string, AddonSearchResult][];
  selectedVersionByKey: Record<string, string>;
  onSelectVersion: (key: string, versionId: string) => void;
  resolveChosenVersion: (
    key: string,
    result: AddonSearchResult,
  ) => NonNullable<AddonSearchResult['latest']> | null;
  loadingSummaryVersions: boolean;
  includeDependencies: boolean;
  previewDependencies: AddonInstallDependency[];
  loadingInstallPreview: boolean;
  summaryVersionsReady: boolean;
  installDependencyError: string | null;
  canInstall: boolean;
  onInstallSelected: () => void;
}

export const AddonInstallSummaryModal: React.FC<
  AddonInstallSummaryModalProps
> = ({
  isOpen,
  onClose,
  selectedInstallEntries,
  selectedVersionByKey,
  onSelectVersion,
  resolveChosenVersion,
  loadingSummaryVersions,
  includeDependencies,
  previewDependencies,
  loadingInstallPreview,
  summaryVersionsReady,
  installDependencyError,
  canInstall,
  onInstallSelected,
}) => {
  const selectedInstallCount = selectedInstallEntries.length;

  return (
    <Modal
      isOpen={isOpen}
      onClose={onClose}
      title={`Install Summary (${selectedInstallCount})`}
      contentClassName="tw:max-w-[760px] tw:max-h-[78vh]"
    >
      {loadingSummaryVersions && (
        <p className="tw:col-span-full tw:m-0 tw:text-[0.85rem] tw:text-text-muted">
          Loading compatible versions...
        </p>
      )}
      <ul className="tw:m-0 tw:flex tw:list-none tw:flex-col tw:gap-2 tw:p-0 tw:[&_li]:rounded-lg tw:[&_li]:border tw:[&_li]:border-border tw:[&_li]:p-2 tw:[&_small]:block tw:[&_small]:text-text-muted">
        {selectedInstallEntries.map(([key, result]) => {
          const version = resolveChosenVersion(key, result);
          return (
            <li key={key}>
              <div className="tw:mb-2 tw:flex tw:items-center tw:gap-2.5">
                {result.iconUrl ? (
                  <img
                    src={result.iconUrl}
                    alt={`${result.projectName} icon`}
                    className="tw:h-7 tw:w-7 tw:rounded-md tw:object-cover"
                  />
                ) : (
                  <div className="tw:h-7 tw:w-7 tw:rounded-md tw:bg-white/8" />
                )}
                <div>
                  <strong>{result.projectName}</strong>
                  <small>
                    {result.source} • {version?.versionLabel || 'latest'}
                  </small>
                </div>
              </div>
              <select
                aria-label="Select version"
                className="tw:box-border tw:w-full tw:rounded-lg tw:border tw:border-[rgb(32,36,43)] tw:bg-bg-dark tw:px-4 tw:py-3 tw:text-[0.95rem] tw:text-gray-200 tw:outline-none tw:transition-all tw:duration-200 tw:ease-[ease] tw:focus:border-bg-dark tw:focus:shadow-[0_0_0_3px_rgba(59,130,246,0.1)] tw:placeholder:text-gray-400 tw:max-[769px]:px-3 tw:max-[769px]:py-2.5 tw:max-[769px]:text-base"
                value={selectedVersionByKey[key] || ''}
                onChange={(e) => onSelectVersion(key, e.target.value)}
              >
                {(result.versions || []).length === 0 && (
                  <option value="">
                    {result.latest ? 'Latest' : 'No versions'}
                  </option>
                )}
                {(result.versions || []).map((option) => (
                  <option key={option.versionId} value={option.versionId}>
                    {option.versionLabel} ({option.releaseType})
                  </option>
                ))}
              </select>
            </li>
          );
        })}
      </ul>
      {includeDependencies && (
        <section className="tw:mt-4 tw:border-t tw:border-border tw:pt-[14px]">
          <div className="tw:mb-2">
            <strong>
              Required dependencies ({previewDependencies.length})
            </strong>
          </div>
          {!installDependencyError &&
            (loadingSummaryVersions ||
              loadingInstallPreview ||
              !summaryVersionsReady) && (
              <p className="tw:col-span-full tw:m-0 tw:text-[0.85rem] tw:text-text-muted">
                Checking required dependencies...
              </p>
            )}
          {installDependencyError && (
            <p className="tw:m-0 tw:text-red-200">{installDependencyError}</p>
          )}
          {!installDependencyError &&
            !loadingSummaryVersions &&
            !loadingInstallPreview &&
            summaryVersionsReady &&
            previewDependencies.length === 0 && (
              <p className="tw:col-span-full tw:m-0 tw:text-[0.85rem] tw:text-text-muted">
                All required dependencies are already installed.
              </p>
            )}
          {previewDependencies.length > 0 && !installDependencyError && (
            <ul className="tw:m-0 tw:flex tw:list-none tw:flex-col tw:gap-1.5 tw:p-0">
              {previewDependencies.map((dependency) => (
                <li
                  key={`${dependency.source}:${dependency.projectId}`}
                  className="tw:flex tw:items-center tw:gap-2.5 tw:rounded-lg tw:border tw:border-border tw:bg-white/2 tw:px-2.5 tw:py-2 tw:[&_div]:min-w-0 tw:[&_small]:block tw:[&_small]:text-text-muted tw:[&_small]:[overflow-wrap:anywhere]"
                >
                  {dependency.iconUrl ? (
                    <img
                      src={dependency.iconUrl}
                      alt={`${dependency.name || dependency.projectId} icon`}
                      className="tw:h-7 tw:w-7 tw:rounded-md tw:object-cover"
                    />
                  ) : (
                    <div className="tw:h-7 tw:w-7 tw:rounded-md tw:bg-white/8" />
                  )}
                  <div>
                    <strong>{dependency.name || dependency.projectId}</strong>
                    <small>
                      {dependency.source} •{' '}
                      {dependency.versionLabel || 'compatible version'}
                    </small>
                    {dependency.filename && (
                      <small>{dependency.filename}</small>
                    )}
                  </div>
                </li>
              ))}
            </ul>
          )}
        </section>
      )}
      <div className="tw:mt-4 tw:flex tw:flex-wrap tw:justify-end tw:gap-2.5 tw:max-[480px]:flex-col tw:max-[480px]:[&_button]:w-full">
        <Button variant="secondary" onClick={onClose}>
          Back
        </Button>
        <Button onClick={onInstallSelected} disabled={!canInstall}>
          Install selected
        </Button>
      </div>
    </Modal>
  );
};
