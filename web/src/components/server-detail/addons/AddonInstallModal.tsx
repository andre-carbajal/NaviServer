import {
  AlertCircle,
  Globe,
  Loader2,
  Search,
  SlidersHorizontal,
} from 'lucide-react';
import { Link } from 'react-router-dom';

import React from 'react';

import { useTranslation } from '../../../i18n';
import type {
  AddonCategory,
  AddonReleaseType,
  AddonSearchResult,
} from '../../../types';
import { Button } from '../../ui/Button';
import { CHECKBOX_CLASS } from '../../ui/FormField';
import { Modal } from '../../ui/Modal';
import { PlatformIcon } from './PlatformIcon';

const RELEASE_TYPE_OPTIONS: {
  value: AddonReleaseType;
  labelKey:
    | 'addons.filters.release'
    | 'addons.filters.beta'
    | 'addons.filters.alpha'
    | 'addons.filters.unknown';
}[] = [
  { value: 'release', labelKey: 'addons.filters.release' },
  { value: 'beta', labelKey: 'addons.filters.beta' },
  { value: 'alpha', labelKey: 'addons.filters.alpha' },
  { value: 'unknown', labelKey: 'addons.filters.unknown' },
];

interface AddonInstallModalProps {
  isOpen: boolean;
  onClose: () => void;
  title: string;
  serverVersion: string | undefined;
  searchQuery: string;
  onSearchQueryChange: (query: string) => void;
  onManualSearch: () => void;
  searchSource: 'modrinth' | 'curseforge';
  onSearchSourceChange: (source: 'modrinth' | 'curseforge') => void;
  searching: boolean;
  searchingMore: boolean;
  searchHasMore: boolean;
  searchError: string | null;
  availableVersions: string[];
  selectedGameVersion: string;
  onGameVersionChange: (version: string) => void;
  hideInstalled: boolean;
  onHideInstalledChange: (hide: boolean) => void;
  selectedReleaseTypes: AddonReleaseType[];
  onToggleReleaseType: (rt: AddonReleaseType) => void;
  availableCategories: AddonCategory[];
  loadingCategories: boolean;
  categoriesError: string | null;
  selectedCategories: string[];
  onToggleCategory: (categoryId: string) => void;
  activeFilterCount: number;
  onClearFilters: () => void;
  showFiltersMobile: boolean;
  onToggleFiltersMobile: () => void;
  visibleSearchResults: AddonSearchResult[];
  installedProjectKeys: Set<string>;
  selectedInstalls: Record<string, AddonSearchResult>;
  onToggleSelectInstall: (
    resultKey: string,
    result: AddonSearchResult,
    checked: boolean,
  ) => void;
  searchResultsRef: React.RefObject<HTMLDivElement | null>;
  onLoadMore: () => void;
  selectedInstallCount: number;
  onOpenSummary: () => void;
  canOpenSummary: boolean;
}

export const AddonInstallModal: React.FC<AddonInstallModalProps> = ({
  isOpen,
  onClose,
  title,
  serverVersion,
  searchQuery,
  onSearchQueryChange,
  onManualSearch,
  searchSource,
  onSearchSourceChange,
  searching,
  searchingMore,
  searchHasMore,
  searchError,
  availableVersions,
  selectedGameVersion,
  onGameVersionChange,
  hideInstalled,
  onHideInstalledChange,
  selectedReleaseTypes,
  onToggleReleaseType,
  availableCategories,
  loadingCategories,
  categoriesError,
  selectedCategories,
  onToggleCategory,
  activeFilterCount,
  onClearFilters,
  showFiltersMobile,
  onToggleFiltersMobile,
  visibleSearchResults,
  installedProjectKeys,
  selectedInstalls,
  onToggleSelectInstall,
  searchResultsRef,
  onLoadMore,
  selectedInstallCount,
  onOpenSummary,
  canOpenSummary,
}) => {
  const { t } = useTranslation();

  const isCurseForgeKeyError =
    Boolean(searchError) &&
    /curseforge/i.test(searchError || '') &&
    /api\s*key/i.test(searchError || '');

  return (
    <Modal
      isOpen={isOpen}
      onClose={onClose}
      title={`Install ${title}`}
      contentClassName="tw:max-w-[980px] tw:max-h-[88vh]"
    >
      <div className="tw:flex tw:h-[min(68vh,620px)] tw:min-h-0 tw:flex-col tw:gap-3.5">
        <div className="tw:flex tw:shrink-0 tw:flex-wrap tw:items-center tw:gap-2.5">
          <label className="tw:relative tw:flex tw:min-w-[200px] tw:flex-1 tw:items-center">
            <Search
              size={16}
              className="tw:pointer-events-none tw:absolute tw:left-3 tw:text-text-muted"
            />
            <input
              type="text"
              className="tw:box-border tw:w-full tw:rounded-lg tw:border tw:border-[var(--border-input)] tw:bg-[var(--bg-input)] tw:py-2.5 tw:pl-9 tw:pr-3 tw:text-sm tw:text-text-main tw:outline-none tw:transition-colors tw:focus:border-primary tw:placeholder:text-text-muted"
              value={searchQuery}
              onChange={(e) => onSearchQueryChange(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === 'Enter') {
                  e.preventDefault();
                  onManualSearch();
                }
              }}
              placeholder={`Search ${title.toLowerCase()}...`}
            />
          </label>
          <div className="tw:relative tw:flex tw:w-[175px] tw:items-center">
            <span className="tw:pointer-events-none tw:absolute tw:left-3 tw:flex tw:items-center">
              <PlatformIcon source={searchSource} />
            </span>
            <select
              aria-label="Platform"
              className="tw:box-border tw:w-full tw:rounded-lg tw:border tw:border-[var(--border-input)] tw:bg-[var(--bg-input)] tw:py-2.5 tw:pl-9 tw:pr-3 tw:text-sm tw:text-text-main tw:outline-none tw:transition-colors tw:focus:border-primary"
              value={searchSource}
              onChange={(e) =>
                onSearchSourceChange(
                  e.target.value as 'modrinth' | 'curseforge',
                )
              }
            >
              <option value="modrinth">Modrinth</option>
              <option value="curseforge">CurseForge</option>
            </select>
          </div>
          <Button
            type="button"
            variant="secondary"
            className="tw:px-3 tw:py-2.5 tw:text-xs tw:md:hidden"
            onClick={onToggleFiltersMobile}
          >
            <SlidersHorizontal size={14} />
            {t('addons.filters.title')}
            {activeFilterCount > 0 && (
              <span className="tw:rounded-full tw:bg-primary/20 tw:px-1.5 tw:py-0.5 tw:text-[11px] tw:font-semibold tw:text-primary">
                {activeFilterCount}
              </span>
            )}
          </Button>
          {searching && (
            <Loader2 size={18} className="tw:shrink-0 tw:animate-spin" />
          )}
        </div>

        <div className="tw:grid tw:min-h-0 tw:flex-1 tw:grid-cols-1 tw:gap-4 tw:md:grid-cols-[240px_1fr]">
          <aside
            aria-label={t('addons.filters.title')}
            className={`${showFiltersMobile ? 'tw:flex' : 'tw:hidden tw:md:flex'} tw:min-h-0 tw:flex-col tw:overflow-hidden tw:rounded-xl tw:border tw:border-border tw:bg-bg-dark/40`}
          >
            <div className="tw:flex tw:min-h-0 tw:flex-1 tw:flex-col tw:gap-4 tw:overflow-y-auto tw:p-3.5">
              <div className="tw:flex tw:items-center tw:justify-between tw:gap-2">
                <span className="tw:flex tw:items-center tw:gap-1.5 tw:text-xs tw:font-semibold tw:uppercase tw:tracking-wider tw:text-text-muted">
                  <SlidersHorizontal size={13} />
                  {t('addons.filters.title')}
                </span>
                {activeFilterCount > 0 && (
                  <button
                    type="button"
                    onClick={onClearFilters}
                    className="tw:cursor-pointer tw:border-0 tw:bg-transparent tw:p-0 tw:text-xs tw:font-medium tw:text-primary hover:tw:underline"
                  >
                    {t('addons.filters.clear')}
                  </button>
                )}
              </div>

              <div className="tw:flex tw:flex-col tw:gap-2">
                <label
                  htmlFor="addon-filter-version"
                  className="tw:text-xs tw:font-semibold tw:text-text-main"
                >
                  {t('addons.filters.version')}
                </label>
                <select
                  id="addon-filter-version"
                  className="tw:box-border tw:w-full tw:rounded-lg tw:border tw:border-[var(--border-input)] tw:bg-[var(--bg-input)] tw:px-2.5 tw:py-2 tw:text-xs tw:text-text-main tw:outline-none tw:focus:border-primary"
                  value={selectedGameVersion}
                  onChange={(e) => onGameVersionChange(e.target.value)}
                >
                  {availableVersions.map((ver) => (
                    <option key={ver} value={ver}>
                      {ver === serverVersion
                        ? `${ver} (${t('addons.filters.serverVersionSuffix')})`
                        : ver}
                    </option>
                  ))}
                </select>

                <label className="tw:mt-1 tw:flex tw:cursor-pointer tw:items-center tw:gap-2 tw:py-1 tw:text-xs tw:text-text-main">
                  <input
                    type="checkbox"
                    className={CHECKBOX_CLASS}
                    checked={hideInstalled}
                    onChange={(e) => onHideInstalledChange(e.target.checked)}
                  />
                  <span>{t('addons.filters.hideInstalled')}</span>
                </label>
              </div>

              <div className="tw:flex tw:flex-col tw:gap-1.5 tw:border-t tw:border-border tw:pt-3">
                <span className="tw:text-xs tw:font-semibold tw:text-text-main">
                  {t('addons.filters.releaseType')}
                </span>
                <div className="tw:flex tw:flex-col tw:gap-0.5">
                  {RELEASE_TYPE_OPTIONS.map((option) => (
                    <label
                      key={option.value}
                      className="tw:flex tw:cursor-pointer tw:items-center tw:gap-2 tw:py-1 tw:text-xs tw:text-text-main"
                    >
                      <input
                        type="checkbox"
                        className={CHECKBOX_CLASS}
                        checked={selectedReleaseTypes.includes(option.value)}
                        onChange={() => onToggleReleaseType(option.value)}
                      />
                      <span>{t(option.labelKey)}</span>
                    </label>
                  ))}
                </div>
              </div>

              <div className="tw:flex tw:flex-col tw:gap-1.5 tw:border-t tw:border-border tw:pt-3">
                <span className="tw:text-xs tw:font-semibold tw:text-text-main">
                  {t('addons.filters.categories')}
                </span>
                {loadingCategories ? (
                  <div className="tw:flex tw:items-center tw:gap-1.5 tw:text-xs tw:text-text-muted">
                    <Loader2 size={12} className="tw:animate-spin" />
                    <span>{t('addons.filters.loadingCategories')}</span>
                  </div>
                ) : categoriesError ? (
                  <p className="tw:m-0 tw:text-xs tw:text-amber-300">
                    {categoriesError}
                  </p>
                ) : availableCategories.length === 0 ? (
                  <p className="tw:m-0 tw:text-xs tw:text-text-muted">
                    {t('addons.filters.noCategories')}
                  </p>
                ) : (
                  <div className="tw:flex tw:flex-col tw:gap-0.5">
                    {availableCategories.map((category) => (
                      <label
                        key={category.id}
                        className="tw:flex tw:cursor-pointer tw:items-center tw:gap-2 tw:py-1 tw:text-xs tw:text-text-main"
                      >
                        <input
                          type="checkbox"
                          className={CHECKBOX_CLASS}
                          checked={selectedCategories.includes(category.id)}
                          onChange={() => onToggleCategory(category.id)}
                        />
                        <span className="tw:truncate">{category.name}</span>
                      </label>
                    ))}
                  </div>
                )}
              </div>
            </div>
            <div className="tw:shrink-0 tw:border-t tw:border-border tw:bg-bg-card/80 tw:p-3 tw:md:hidden">
              <Button
                type="button"
                className="tw:w-full tw:justify-center"
                onClick={onToggleFiltersMobile}
              >
                Apply Filters
              </Button>
            </div>
          </aside>

          <div
            ref={searchResultsRef}
            className={`${showFiltersMobile ? 'tw:hidden tw:md:block' : 'tw:block'} tw:min-h-0 tw:min-w-0 tw:overflow-y-auto tw:[&_ul]:m-0 tw:[&_ul]:flex tw:[&_ul]:list-none tw:[&_ul]:flex-col tw:[&_ul]:gap-2.5 tw:[&_ul]:p-0 tw:[&_li]:flex tw:[&_li]:cursor-pointer tw:[&_li]:items-center tw:[&_li]:justify-between tw:[&_li]:gap-3 tw:[&_li]:rounded-[10px] tw:[&_li]:border tw:[&_li]:border-border tw:[&_li]:px-3 tw:[&_li]:py-2.5 tw:[&_li.selected]:border-[#6a7cff] tw:[&_li.selected]:bg-[#6a7cff]/14 tw:[&_li.installed]:opacity-65`}
            onScroll={(event) => {
              const target = event.currentTarget;
              const threshold = 64;
              if (
                target.scrollTop + target.clientHeight >=
                target.scrollHeight - threshold
              ) {
                onLoadMore();
              }
            }}
          >
            {searchError ? (
              <div
                role="alert"
                className="tw:flex tw:items-start tw:gap-2.5 tw:rounded-xl tw:border tw:border-red-500/35 tw:bg-red-500/10 tw:p-4 tw:text-sm tw:text-red-200"
              >
                <AlertCircle
                  size={18}
                  className="tw:mt-0.5 tw:shrink-0 tw:text-red-400"
                />
                <div className="tw:min-w-0 tw:flex-1">
                  <p className="tw:m-0 tw:font-medium tw:text-red-100">
                    {searchError}
                  </p>
                  {isCurseForgeKeyError && (
                    <p className="tw:m-0 tw:mt-1.5 tw:text-xs tw:text-red-200/90">
                      Configure your CurseForge API key in{' '}
                      <Link
                        to="/plugins"
                        onClick={onClose}
                        className="tw:font-semibold tw:text-primary tw:underline hover:tw:text-primary-hover"
                      >
                        Plugins
                      </Link>
                      .
                    </p>
                  )}
                </div>
              </div>
            ) : (
              <>
                <ul>
                  {visibleSearchResults.map((result) => {
                    const resultKey = `${result.source}-${result.projectId}`;
                    const isInstalled = installedProjectKeys.has(resultKey);
                    let resultDescription =
                      result.projectSlug || result.description || '';
                    if (isInstalled) {
                      resultDescription = 'Already installed';
                    } else if (result.authorName?.trim()) {
                      resultDescription = `by ${result.authorName}`;
                    }

                    return (
                      <li
                        key={resultKey}
                        className={isInstalled ? 'tw:opacity-65' : undefined}
                      >
                        <label className="tw:grid tw:w-full tw:grid-cols-[auto_28px_1fr] tw:items-center tw:gap-2.5">
                          <input
                            type="checkbox"
                            className="tw:grid tw:h-5 tw:w-5 tw:shrink-0 tw:cursor-pointer tw:appearance-none tw:place-content-center tw:rounded tw:border tw:border-[rgb(32,36,43)] tw:bg-bg-dark tw:p-0 tw:before:flex tw:before:h-[0.65em] tw:before:w-[0.65em] tw:before:items-center tw:before:justify-center tw:before:leading-none tw:before:scale-0 tw:before:origin-center tw:before:content-['✓'] tw:before:text-xs tw:before:font-bold tw:before:text-white tw:checked:border-blue-500 tw:checked:bg-blue-500 tw:checked:before:scale-100 tw:disabled:cursor-not-allowed tw:disabled:opacity-60"
                            disabled={isInstalled}
                            checked={Boolean(selectedInstalls[resultKey])}
                            onChange={(e) => {
                              if (isInstalled) {
                                return;
                              }
                              onToggleSelectInstall(
                                resultKey,
                                result,
                                e.target.checked,
                              );
                            }}
                          />
                          {result.iconUrl ? (
                            <img
                              src={result.iconUrl}
                              alt={`${result.projectName} icon`}
                              className="tw:h-7 tw:w-7 tw:rounded-md tw:object-cover"
                            />
                          ) : (
                            <div className="tw:h-7 tw:w-7 tw:rounded-md tw:bg-white/8" />
                          )}
                          <div className="tw:min-w-0 tw:[&_strong]:block tw:[&_small]:block">
                            <strong>{result.projectName}</strong>
                            <small>{resultDescription}</small>
                          </div>
                        </label>
                        {result.projectUrl && (
                          <a
                            href={result.projectUrl}
                            target="_blank"
                            rel="noopener noreferrer"
                            className="tw:inline-flex tw:h-[30px] tw:w-[30px] tw:shrink-0 tw:items-center tw:justify-center tw:rounded-lg tw:border tw:border-border tw:bg-transparent tw:text-text-muted tw:hover:border-[#6a7cff] tw:hover:text-text-main"
                            aria-label={`Open ${result.projectName} page`}
                          >
                            <Globe size={14} />
                          </a>
                        )}
                      </li>
                    );
                  })}
                </ul>

                {searchingMore && (
                  <div className="tw:mt-2.5 tw:flex tw:items-center tw:justify-between tw:gap-2.5 tw:[&_span]:text-[0.9rem] tw:[&_span]:text-text-muted">
                    <span>Loading more...</span>
                  </div>
                )}
                {!searchingMore &&
                  !searchHasMore &&
                  visibleSearchResults.length > 0 && (
                    <div className="tw:mt-2.5 tw:flex tw:items-center tw:justify-between tw:gap-2.5 tw:[&_span]:text-[0.9rem] tw:[&_span]:text-text-muted">
                      <span>End of results</span>
                    </div>
                  )}
              </>
            )}
          </div>
        </div>

        <div className="tw:flex tw:shrink-0 tw:items-center tw:justify-end tw:border-t tw:border-border/60 tw:pt-3">
          <Button
            variant="secondary"
            className="tw:w-full tw:justify-center tw:sm:w-auto"
            onClick={onOpenSummary}
            disabled={!canOpenSummary}
          >
            Install ({selectedInstallCount})
          </Button>
        </div>
      </div>
    </Modal>
  );
};
