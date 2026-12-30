import { Download, Loader2, RefreshCw, Upload } from 'lucide-react';

import React, {
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
} from 'react';

import { api } from '../../services/api';
import type {
  Addon,
  AddonCategory,
  AddonInstallDependency,
  AddonReleaseType,
  AddonSearchResult,
  AddonSource,
  Server,
} from '../../types';
import { mergeAddonResults } from '../../utils/addons';
import { getApiErrorMessage } from '../../utils/apiError';
import { Button } from '../ui/Button';
import { AddonInstallModal } from './addons/AddonInstallModal';
import { AddonInstallSummaryModal } from './addons/AddonInstallSummaryModal';
import { AddonInstalledList } from './addons/AddonInstalledList';

interface AddonsPanelProps {
  server: Server;
  canManage: boolean;
  confirmAction: (
    title: string,
    message: string,
    confirmText: string,
  ) => Promise<boolean>;
}

const SEARCH_BATCH_SIZE = 20;

const buildAddonSearchKey = (
  source: 'modrinth' | 'curseforge',
  query: string,
  gameVersion: string,
  categories: string[],
  releaseTypes: AddonReleaseType[],
): string =>
  `${source}\n${query}\n${gameVersion}\n${[...categories].sort().join(',')}\n${[...releaseTypes].sort().join(',')}`;

const fetchHydratedVersions = async (
  serverId: string,
  entries: Array<[string, AddonSearchResult]>,
  gameVersion: string,
  releaseTypes: AddonReleaseType[],
) =>
  Promise.all(
    entries.map(async ([key, result]) => {
      const response = await api.getAddonVersions(serverId, {
        source: result.source as Exclude<AddonSource, 'manual'>,
        projectId: result.projectId,
        ...(gameVersion ? { gameVersion } : {}),
        ...(releaseTypes.length > 0 ? { releaseTypes } : {}),
      });
      return {
        key,
        versions: response.data.versions || [],
      };
    }),
  );

const fetchInstallPreviewDependencies = async (
  serverId: string,
  selectedEntries: Array<[string, AddonSearchResult]>,
  resolveChosenVersion: (
    key: string,
    result: AddonSearchResult,
  ) => AddonSearchResult['latest'] | null,
): Promise<AddonInstallDependency[]> => {
  const responses = await Promise.all(
    selectedEntries.map(async ([key, result]) => {
      if (result.source !== 'modrinth' && result.source !== 'curseforge') {
        throw new Error(`Unsupported addon source: ${result.source}`);
      }
      const version = resolveChosenVersion(key, result);
      if (!version) {
        throw new Error(
          `No compatible version found for ${result.projectName}`,
        );
      }
      const response = await api.previewAddonInstall(serverId, {
        source: result.source,
        projectId: result.projectId,
        versionId: result.source === 'modrinth' ? version.versionId : undefined,
        fileId: result.source === 'curseforge' ? version.fileId : undefined,
      });
      return response.data.dependencies || [];
    }),
  );

  const selectedRootKeys = new Set(
    selectedEntries.map(([, result]) => `${result.source}:${result.projectId}`),
  );
  const dependencyMap = new Map<string, AddonInstallDependency>();
  for (const dependencies of responses) {
    for (const dependency of dependencies) {
      const dependencyKey = `${dependency.source}:${dependency.projectId}`;
      if (!selectedRootKeys.has(dependencyKey)) {
        dependencyMap.set(dependencyKey, dependency);
      }
    }
  }
  return Array.from(dependencyMap.values());
};

const AddonsPanel: React.FC<AddonsPanelProps> = ({
  server,
  canManage,
  confirmAction,
}) => {
  const [loading, setLoading] = useState(true);
  const [items, setItems] = useState<Addon[]>([]);
  const [addonType, setAddonType] = useState<'mod' | 'plugin'>('mod');
  const [error, setError] = useState<string | null>(null);
  const [searchQuery, setSearchQuery] = useState('');
  const [searchSource, setSearchSource] = useState<'modrinth' | 'curseforge'>(
    'modrinth',
  );
  const [availableVersions, setAvailableVersions] = useState<string[]>(() =>
    server.version ? [server.version] : [],
  );
  const [selectedGameVersion, setSelectedGameVersion] = useState<string>(
    server.version || '',
  );
  const [hideInstalled, setHideInstalled] = useState(false);
  const [selectedReleaseTypes, setSelectedReleaseTypes] = useState<
    AddonReleaseType[]
  >([]);
  const [availableCategories, setAvailableCategories] = useState<
    AddonCategory[]
  >([]);
  const [loadingCategories, setLoadingCategories] = useState(false);
  const [categoriesError, setCategoriesError] = useState<string | null>(null);
  const [selectedCategories, setSelectedCategories] = useState<string[]>([]);
  const [showFiltersMobile, setShowFiltersMobile] = useState(false);
  const [searching, setSearching] = useState(false);
  const [searchingMore, setSearchingMore] = useState(false);
  const [searchResults, setSearchResults] = useState<AddonSearchResult[]>([]);
  const [searchError, setSearchError] = useState<string | null>(null);
  const [searchOffset, setSearchOffset] = useState(0);
  const [searchHasMore, setSearchHasMore] = useState(false);
  const [includeDependencies, setIncludeDependencies] = useState(true);
  const [actionKey, setActionKey] = useState<string | null>(null);
  const [isInstallOpen, setIsInstallOpen] = useState(false);
  const [isInstallSummaryOpen, setIsInstallSummaryOpen] = useState(false);
  const [loadingSummaryVersions, setLoadingSummaryVersions] = useState(false);
  const [loadingInstallPreview, setLoadingInstallPreview] = useState(false);
  const [installPreviewError, setInstallPreviewError] = useState<string | null>(
    null,
  );
  const [summaryVersionsError, setSummaryVersionsError] = useState<
    string | null
  >(null);
  const [previewDependencies, setPreviewDependencies] = useState<
    AddonInstallDependency[]
  >([]);
  const [selectedInstalls, setSelectedInstalls] = useState<
    Record<string, AddonSearchResult>
  >({});
  const [selectedVersionByKey, setSelectedVersionByKey] = useState<
    Record<string, string>
  >({});
  const [hydratedVersionKeyState, setHydratedVersionKeyState] = useState<
    Record<string, boolean>
  >({});
  const searchRequestRef = useRef(0);
  const lastBaseSearchKey = useRef('');
  const searchResultsRef = useRef<HTMLDivElement | null>(null);
  const hydratedVersionKeys = useRef<Set<string>>(null!);
  const installPreviewRequestRef = useRef(0);

  if (hydratedVersionKeys.current === null) {
    hydratedVersionKeys.current = new Set();
  }

  const isStopped = server.status === 'STOPPED';

  const loadAddons = useCallback(
    async (useSync = false) => {
      setLoading(true);
      setError(null);
      try {
        const response = useSync
          ? await api.syncAddons(server.id)
          : await api.listAddons(server.id);
        const data = response.data;
        setItems(data.items || []);
        setAddonType(data.addonType || 'mod');
      } catch (err) {
        setError(getApiErrorMessage(err, 'Failed to load addons'));
      } finally {
        setLoading(false);
      }
    },
    [server.id],
  );

  useEffect(() => {
    const loadTimer = window.setTimeout(() => {
      void loadAddons(false);
    }, 0);
    return () => window.clearTimeout(loadTimer);
  }, [loadAddons]);

  const runAction = async (key: string, action: () => Promise<unknown>) => {
    setActionKey(key);
    setError(null);
    try {
      await action();
      await loadAddons(true);
    } catch (err) {
      setError(getApiErrorMessage(err, 'Action failed'));
    } finally {
      setActionKey(null);
    }
  };

  const handleSearch = useCallback(
    async (overrides?: {
      query?: string;
      source?: 'modrinth' | 'curseforge';
      gameVersion?: string;
      categories?: string[];
      releaseTypes?: AddonReleaseType[];
      offset?: number;
      append?: boolean;
    }) => {
      const query =
        overrides?.query !== undefined
          ? overrides.query.trim()
          : searchQuery.trim();
      const source = overrides?.source ?? searchSource;
      const gameVersion = overrides?.gameVersion ?? selectedGameVersion;
      const categories = overrides?.categories ?? selectedCategories;
      const releaseTypes = overrides?.releaseTypes ?? selectedReleaseTypes;
      const offset = overrides?.offset ?? 0;
      const append = overrides?.append ?? false;
      const requestId = ++searchRequestRef.current;

      if (!append) {
        lastBaseSearchKey.current = buildAddonSearchKey(
          source,
          query,
          gameVersion,
          categories,
          releaseTypes,
        );
      }

      if (append) {
        setSearchingMore(true);
      } else {
        setSearching(true);
      }
      setSearchError(null);
      setError(null);

      try {
        const response = await api.searchAddons(server.id, {
          query,
          source,
          offset,
          limit: SEARCH_BATCH_SIZE,
          ...(gameVersion ? { gameVersion } : {}),
          ...(categories.length > 0 ? { categories } : {}),
          ...(releaseTypes.length > 0 ? { releaseTypes } : {}),
        });
        if (searchRequestRef.current !== requestId) return;

        const nextItems = response.data.items || [];
        setSearchResults((prev) =>
          append ? mergeAddonResults(prev, nextItems) : nextItems,
        );
        setSearchOffset(response.data.nextOffset || offset + nextItems.length);
        setSearchHasMore(Boolean(response.data.hasMore));
      } catch (err) {
        if (searchRequestRef.current !== requestId) return;
        setSearchError(getApiErrorMessage(err, 'Search failed'));
        if (!append) {
          setSearchResults([]);
          setSearchOffset(0);
        }
        setSearchHasMore(false);
      } finally {
        if (searchRequestRef.current === requestId) {
          setSearchingMore(false);
          setSearching(false);
        }
      }
    },
    [
      searchQuery,
      searchSource,
      selectedGameVersion,
      selectedCategories,
      selectedReleaseTypes,
      server.id,
    ],
  );

  useEffect(() => {
    if (!isInstallOpen) return;
    let active = true;
    if (!api.getServerVersionOptions) {
      setAvailableVersions(server.version ? [server.version] : []);
      return;
    }
    api
      .getServerVersionOptions(server.id)
      .then((res) => {
        if (!active) return;
        const list = Array.isArray(res.data?.versions) ? res.data.versions : [];
        const unique = server.version
          ? [server.version, ...list.filter((v) => v !== server.version)]
          : list;
        setAvailableVersions(unique);
      })
      .catch(() => {
        if (!active) return;
        setAvailableVersions(server.version ? [server.version] : []);
      });
    return () => {
      active = false;
    };
  }, [isInstallOpen, server.id, server.version]);

  useEffect(() => {
    if (!isInstallOpen || !api.getAddonCategories) return;
    let active = true;
    setLoadingCategories(true);
    setCategoriesError(null);
    api
      .getAddonCategories(server.id, searchSource)
      .then((res) => {
        if (!active) return;
        setAvailableCategories(res.data?.categories || []);
      })
      .catch((err) => {
        if (!active) return;
        setAvailableCategories([]);
        setCategoriesError(getApiErrorMessage(err, '') || null);
      })
      .finally(() => {
        if (active) setLoadingCategories(false);
      });
    return () => {
      active = false;
    };
  }, [isInstallOpen, searchSource, server.id]);

  const openInstallModal = () => {
    const defaultVersion = server.version || '';
    setSearchSource('modrinth');
    setSearchQuery('');
    setSelectedGameVersion(defaultVersion);
    setHideInstalled(false);
    setSelectedReleaseTypes([]);
    setSelectedCategories([]);
    setShowFiltersMobile(false);
    setSearchResults([]);
    setSearchError(null);
    setSearchOffset(0);
    setSearchHasMore(false);
    setSelectedInstalls({});
    setSelectedVersionByKey({});
    setHydratedVersionKeyState({});
    setPreviewDependencies([]);
    setInstallPreviewError(null);
    setSummaryVersionsError(null);
    hydratedVersionKeys.current.clear();
    setIsInstallOpen(true);
    void handleSearch({
      query: '',
      source: 'modrinth',
      gameVersion: defaultVersion,
      categories: [],
      releaseTypes: [],
    });
  };

  const handleManualSearch = () => {
    setSearchOffset(0);
    setSearchHasMore(false);
    void handleSearch({
      query: searchQuery.trim(),
      source: searchSource,
    });
  };

  const toggleReleaseType = (rt: AddonReleaseType) => {
    setSelectedReleaseTypes((prev) =>
      prev.includes(rt) ? prev.filter((item) => item !== rt) : [...prev, rt],
    );
    hydratedVersionKeys.current.clear();
    setHydratedVersionKeyState({});
  };

  const toggleCategory = (categoryId: string) => {
    setSelectedCategories((prev) =>
      prev.includes(categoryId)
        ? prev.filter((item) => item !== categoryId)
        : [...prev, categoryId],
    );
  };

  const clearFilters = () => {
    setSelectedGameVersion(server.version || '');
    setHideInstalled(false);
    setSelectedReleaseTypes([]);
    setSelectedCategories([]);
    hydratedVersionKeys.current.clear();
    setHydratedVersionKeyState({});
  };

  const activeFilterCount =
    (selectedGameVersion && selectedGameVersion !== server.version ? 1 : 0) +
    (hideInstalled ? 1 : 0) +
    selectedReleaseTypes.length +
    selectedCategories.length;

  useEffect(() => {
    if (!isInstallOpen) return;
    const query = searchQuery.trim();
    const searchKey = buildAddonSearchKey(
      searchSource,
      query,
      selectedGameVersion,
      selectedCategories,
      selectedReleaseTypes,
    );
    if (searchKey === lastBaseSearchKey.current) return;

    const timeout = window.setTimeout(() => {
      setSearchOffset(0);
      setSearchHasMore(false);
      void handleSearch({
        query,
        source: searchSource,
        gameVersion: selectedGameVersion,
        categories: selectedCategories,
        releaseTypes: selectedReleaseTypes,
      });
    }, 300);
    return () => window.clearTimeout(timeout);
  }, [
    handleSearch,
    isInstallOpen,
    searchQuery,
    searchSource,
    selectedGameVersion,
    selectedCategories,
    selectedReleaseTypes,
  ]);

  const loadMoreSearchResults = useCallback(() => {
    if (searching || searchingMore || !searchHasMore) return;
    void handleSearch({
      query: searchQuery.trim(),
      source: searchSource,
      offset: searchOffset,
      append: true,
    });
  }, [
    handleSearch,
    searchHasMore,
    searchOffset,
    searchQuery,
    searchSource,
    searching,
    searchingMore,
  ]);

  useEffect(() => {
    if (!isInstallOpen || searching || searchingMore || !searchHasMore) return;
    const resultsElement = searchResultsRef.current;
    if (!resultsElement) return;
    const hasScrollableOverflow =
      resultsElement.scrollHeight > resultsElement.clientHeight + 8;
    if (!hasScrollableOverflow) {
      loadMoreSearchResults();
    }
  }, [
    isInstallOpen,
    loadMoreSearchResults,
    searchHasMore,
    searchResults.length,
    searching,
    searchingMore,
  ]);

  const title = addonType === 'plugin' ? 'Plugins' : 'Mods';
  const addonLabel = addonType === 'plugin' ? 'plugin' : 'mod';

  const toggleAddon = async (addon: Addon) => {
    if (!addon.disabled) {
      const confirmed = await confirmAction(
        `Disable ${addonLabel}`,
        `Disable ${addon.projectName || addon.name}?`,
        'Disable',
      );
      if (!confirmed) return;
    }

    await runAction(`toggle-${addon.id}`, () =>
      api.setAddonDisabled(server.id, addon.id, {
        disabled: !addon.disabled,
      }),
    );
  };

  const deleteAddon = async (addon: Addon) => {
    const confirmed = await confirmAction(
      `Delete ${addonLabel}`,
      `Delete ${addon.projectName || addon.name}?`,
      'Delete',
    );
    if (!confirmed) return;

    await runAction(`delete-${addon.id}`, () =>
      api.deleteAddon(server.id, addon.id),
    );
  };

  const updateAddon = async (addon: Addon) => {
    const confirmed = await confirmAction(
      `Update ${addonLabel}`,
      `Update ${addon.projectName || addon.name} to ${addon.latest?.versionLabel || 'the latest version'}?`,
      'Update',
    );
    if (!confirmed) return;

    await runAction(`update-${addon.id}`, () =>
      api.updateAddon(server.id, addon.id, {
        includeDependencies,
      }),
    );
  };

  const updateAllAddons = async () => {
    const addonTitle = title.toLowerCase();
    const confirmed = await confirmAction(
      `Update all ${addonTitle}`,
      `Update all installed ${addonTitle} with available updates?`,
      'Update all',
    );
    if (!confirmed) return;

    await runAction('update-all', () =>
      api.updateAllAddons(server.id, {
        includeDependencies,
      }),
    );
  };

  const selectedInstallEntries = useMemo(
    () => Object.entries(selectedInstalls),
    [selectedInstalls],
  );
  const selectedInstallCount = selectedInstallEntries.length;
  const selectedInstallKey = selectedInstallEntries
    .map(([key]) => key)
    .sort((a, b) => a.localeCompare(b))
    .join('|');
  const installedProjectKeys = useMemo(() => {
    const keys = new Set<string>();
    for (const addon of items) {
      if (addon.projectId) {
        keys.add(`${addon.source}-${addon.projectId}`);
      }
    }
    return keys;
  }, [items]);
  const visibleSearchResults = useMemo(() => {
    if (!hideInstalled) return searchResults;
    return searchResults.filter(
      (result) =>
        !installedProjectKeys.has(`${result.source}-${result.projectId}`),
    );
  }, [hideInstalled, installedProjectKeys, searchResults]);
  const resolveChosenVersion = useCallback(
    (key: string, result: AddonSearchResult) => {
      const versionId = selectedVersionByKey[key];
      if (!versionId) return result.latest || null;
      return (
        result.versions?.find((version) => version.versionId === versionId) ||
        result.latest ||
        null
      );
    },
    [selectedVersionByKey],
  );
  const selectedVersionSignature = selectedInstallEntries
    .map(
      ([key, result]) =>
        `${key}:${selectedVersionByKey[key] || result.latest?.versionId || ''}`,
    )
    .sort((a, b) => a.localeCompare(b))
    .join('|');
  const summaryVersionsReady = selectedInstallEntries.every(
    ([key]) => hydratedVersionKeyState[key],
  );
  const selectedVersionsReady =
    summaryVersionsReady &&
    selectedInstallEntries.every(([key, result]) =>
      Boolean(resolveChosenVersion(key, result)),
    );
  const installDependencyError = installPreviewError || summaryVersionsError;

  const applyHydratedVersions = useCallback(
    (
      updates: Array<{
        key: string;
        versions: NonNullable<AddonSearchResult['versions']>;
      }>,
    ) => {
      for (const update of updates) {
        hydratedVersionKeys.current.add(update.key);
      }
      setSelectedInstalls((prev) => {
        const next = { ...prev };
        for (const update of updates) {
          const current = next[update.key];
          if (!current) continue;
          next[update.key] = {
            ...current,
            latest: update.versions[0] || current.latest,
            versions: update.versions,
          };
        }
        return next;
      });
      setSelectedVersionByKey((prev) => {
        const next = { ...prev };
        for (const update of updates) {
          if (!next[update.key] && update.versions[0]) {
            next[update.key] = update.versions[0].versionId;
          }
        }
        return next;
      });
      setHydratedVersionKeyState((prev) => {
        const next = { ...prev };
        for (const update of updates) {
          next[update.key] = true;
        }
        return next;
      });
    },
    [],
  );

  useEffect(() => {
    if (!isInstallSummaryOpen || selectedInstallKey === '') return;
    const entriesToHydrate = Object.entries(selectedInstalls).filter(
      ([key]) => !hydratedVersionKeys.current.has(key),
    );
    if (entriesToHydrate.length === 0) return;

    let cancelled = false;
    void fetchHydratedVersions(
      server.id,
      entriesToHydrate,
      selectedGameVersion,
      selectedReleaseTypes,
    )
      .then((updates) => {
        if (!cancelled) applyHydratedVersions(updates);
      })
      .catch((err: unknown) => {
        if (cancelled) return;
        setError(getApiErrorMessage(err, 'Failed to load versions'));
        setSummaryVersionsError(
          getApiErrorMessage(err, 'Failed to load compatible versions'),
        );
      })
      .finally(() => {
        if (!cancelled) setLoadingSummaryVersions(false);
      });

    return () => {
      cancelled = true;
    };
  }, [
    applyHydratedVersions,
    isInstallSummaryOpen,
    selectedGameVersion,
    selectedInstallKey,
    selectedInstalls,
    selectedReleaseTypes,
    server.id,
  ]);

  useEffect(() => {
    const requestId = ++installPreviewRequestRef.current;
    const shouldPreview =
      isInstallSummaryOpen &&
      includeDependencies &&
      selectedInstallKey !== '' &&
      summaryVersionsReady &&
      !loadingSummaryVersions;

    if (!shouldPreview) {
      const resetTimer = window.setTimeout(() => {
        if (installPreviewRequestRef.current !== requestId) return;
        setLoadingInstallPreview(false);
        setInstallPreviewError(null);
        setPreviewDependencies([]);
      }, 0);
      return () => window.clearTimeout(resetTimer);
    }

    let cancelled = false;
    const previewTimer = window.setTimeout(() => {
      setLoadingInstallPreview(true);
      setInstallPreviewError(null);
      setPreviewDependencies([]);

      void fetchInstallPreviewDependencies(
        server.id,
        selectedInstallEntries,
        resolveChosenVersion,
      )
        .then((dependencies) => {
          if (!cancelled && installPreviewRequestRef.current === requestId) {
            setPreviewDependencies(dependencies);
          }
        })
        .catch((err: unknown) => {
          if (!cancelled && installPreviewRequestRef.current === requestId) {
            setInstallPreviewError(
              getApiErrorMessage(err, 'Failed to preview dependencies'),
            );
          }
        })
        .finally(() => {
          if (!cancelled && installPreviewRequestRef.current === requestId) {
            setLoadingInstallPreview(false);
          }
        });
    }, 0);

    return () => {
      cancelled = true;
      window.clearTimeout(previewTimer);
    };
  }, [
    includeDependencies,
    isInstallSummaryOpen,
    loadingSummaryVersions,
    selectedInstallKey,
    selectedInstallEntries,
    selectedVersionSignature,
    resolveChosenVersion,
    server.id,
    summaryVersionsReady,
  ]);

  const handleToggleSelectInstall = (
    key: string,
    result: AddonSearchResult,
    checked: boolean,
  ) => {
    if (checked) {
      setSelectedInstalls((prev) => ({ ...prev, [key]: result }));
      setSelectedVersionByKey((prev) => ({
        ...prev,
        [key]: result.latest?.versionId || '',
      }));
      return;
    }
    setSelectedInstalls((prev) => {
      const next = { ...prev };
      delete next[key];
      return next;
    });
    hydratedVersionKeys.current.delete(key);
    setHydratedVersionKeyState((prev) => {
      const next = { ...prev };
      delete next[key];
      return next;
    });
    setSelectedVersionByKey((prev) => {
      const next = { ...prev };
      delete next[key];
      return next;
    });
  };

  const handleInstallSelected = () => {
    const bulkInstallKey = `install-bulk-${Date.now()}`;
    void runAction(bulkInstallKey, async () => {
      for (const [key, result] of selectedInstallEntries) {
        const version = resolveChosenVersion(key, result);
        if (!version) continue;
        await api.installAddon(server.id, {
          source: result.source as Exclude<AddonSource, 'manual'>,
          projectId: result.projectId,
          versionId:
            result.source === 'modrinth' ? version.versionId : undefined,
          fileId: result.source === 'curseforge' ? version.fileId : undefined,
          includeDependencies,
        });
      }
      setIsInstallSummaryOpen(false);
      setIsInstallOpen(false);
      setSelectedInstalls({});
      setSelectedVersionByKey({});
    });
  };

  return (
    <div className="tw:grid tw:min-w-0 tw:gap-4">
      <div className="tw:box-border tw:min-w-0 tw:rounded-[14px] tw:border tw:border-border tw:bg-bg-card tw:p-[14px]">
        <div className="tw:mb-4 tw:flex tw:items-center tw:gap-3 tw:[&_h3]:m-0 tw:[&_h3]:text-[1.1rem] tw:[&_p]:mt-0.5 tw:[&_p]:mb-0 tw:[&_p]:text-[0.9rem] tw:[&_p]:text-text-muted">
          <div className="tw:flex tw:h-10 tw:w-10 tw:items-center tw:justify-center tw:rounded-xl tw:border tw:border-border tw:bg-white/4">
            <Upload size={18} />
          </div>
          <div>
            <h3>{title} Manager</h3>
            <p>Install, update and remove {title.toLowerCase()}.</p>
          </div>
        </div>

        {!isStopped && (
          <p className="tw:col-span-full tw:m-0 tw:text-[0.85rem] tw:text-text-muted">
            Stop the server to install, remove or update {title.toLowerCase()}.
          </p>
        )}

        {!canManage && (
          <p className="tw:col-span-full tw:m-0 tw:text-[0.85rem] tw:text-text-muted">
            You need console permission to manage {title.toLowerCase()}.
          </p>
        )}

        <div className="tw:mt-3 tw:flex tw:flex-wrap tw:items-center tw:gap-2.5">
          <Button
            variant="secondary"
            onClick={() => void loadAddons(true)}
            disabled={loading || actionKey !== null}
          >
            {loading ? (
              <Loader2 size={14} className="tw:animate-spin" />
            ) : (
              <RefreshCw size={14} />
            )}
            Sync
          </Button>
          <label className="tw:flex tw:items-center tw:gap-2 tw:text-[0.9rem] tw:text-text-muted">
            <input
              type="checkbox"
              className="tw:grid tw:h-5 tw:w-5 tw:shrink-0 tw:cursor-pointer tw:appearance-none tw:place-content-center tw:rounded tw:border tw:border-[rgb(32,36,43)] tw:bg-bg-dark tw:p-0 tw:before:flex tw:before:h-[0.65em] tw:before:w-[0.65em] tw:before:items-center tw:before:justify-center tw:before:leading-none tw:before:scale-0 tw:before:origin-center tw:before:content-['✓'] tw:before:text-xs tw:before:font-bold tw:before:text-white tw:checked:border-blue-500 tw:checked:bg-blue-500 tw:checked:before:scale-100 tw:disabled:cursor-not-allowed tw:disabled:opacity-60"
              checked={includeDependencies}
              onChange={(e) => setIncludeDependencies(e.target.checked)}
            />{' '}
            Include dependencies
          </label>
          <Button
            variant="secondary"
            onClick={() => void updateAllAddons()}
            disabled={!canManage || !isStopped || actionKey !== null}
          >
            {actionKey === 'update-all' ? (
              <Loader2 size={14} className="tw:animate-spin" />
            ) : (
              <Download size={14} />
            )}
            Update all
          </Button>
          <Button
            onClick={openInstallModal}
            disabled={!canManage || !isStopped || actionKey !== null}
          >
            Install {title}
          </Button>
        </div>

        {error && <p className="tw:mt-2 tw:text-red-400">{error}</p>}
      </div>

      <AddonInstallModal
        isOpen={isInstallOpen}
        onClose={() => setIsInstallOpen(false)}
        title={title}
        serverVersion={server.version}
        searchQuery={searchQuery}
        onSearchQueryChange={setSearchQuery}
        onManualSearch={handleManualSearch}
        searchSource={searchSource}
        onSearchSourceChange={(nextSource) => {
          setSearchSource(nextSource);
          setSelectedCategories([]);
          setSearchResults([]);
          setSearchError(null);
          setSearchOffset(0);
          setSearchHasMore(false);
        }}
        searching={searching}
        searchingMore={searchingMore}
        searchHasMore={searchHasMore}
        searchError={searchError}
        availableVersions={availableVersions}
        selectedGameVersion={selectedGameVersion}
        onGameVersionChange={(version) => {
          setSelectedGameVersion(version);
          hydratedVersionKeys.current.clear();
          setHydratedVersionKeyState({});
        }}
        hideInstalled={hideInstalled}
        onHideInstalledChange={setHideInstalled}
        selectedReleaseTypes={selectedReleaseTypes}
        onToggleReleaseType={toggleReleaseType}
        availableCategories={availableCategories}
        loadingCategories={loadingCategories}
        categoriesError={categoriesError}
        selectedCategories={selectedCategories}
        onToggleCategory={toggleCategory}
        activeFilterCount={activeFilterCount}
        onClearFilters={clearFilters}
        showFiltersMobile={showFiltersMobile}
        onToggleFiltersMobile={() => setShowFiltersMobile((prev) => !prev)}
        visibleSearchResults={visibleSearchResults}
        installedProjectKeys={installedProjectKeys}
        selectedInstalls={selectedInstalls}
        onToggleSelectInstall={handleToggleSelectInstall}
        searchResultsRef={searchResultsRef}
        onLoadMore={loadMoreSearchResults}
        selectedInstallCount={selectedInstallCount}
        onOpenSummary={() => {
          const needsVersionHydration = selectedInstallEntries.some(
            ([key]) => !hydratedVersionKeys.current.has(key),
          );
          setLoadingSummaryVersions(needsVersionHydration);
          setInstallPreviewError(null);
          setSummaryVersionsError(null);
          setIsInstallSummaryOpen(true);
        }}
        canOpenSummary={
          selectedInstallCount > 0 &&
          actionKey === null &&
          canManage &&
          isStopped
        }
      />

      <AddonInstalledList
        title={title}
        items={items}
        loading={loading}
        canManage={canManage}
        isStopped={isStopped}
        actionKey={actionKey}
        onToggle={(addon) => void toggleAddon(addon)}
        onUpdate={(addon) => void updateAddon(addon)}
        onDelete={(addon) => void deleteAddon(addon)}
      />

      <AddonInstallSummaryModal
        isOpen={isInstallSummaryOpen}
        onClose={() => setIsInstallSummaryOpen(false)}
        selectedInstallEntries={selectedInstallEntries}
        selectedVersionByKey={selectedVersionByKey}
        onSelectVersion={(key, versionId) => {
          setSummaryVersionsError(null);
          setSelectedVersionByKey((prev) => ({
            ...prev,
            [key]: versionId,
          }));
        }}
        resolveChosenVersion={resolveChosenVersion}
        loadingSummaryVersions={loadingSummaryVersions}
        includeDependencies={includeDependencies}
        previewDependencies={previewDependencies}
        loadingInstallPreview={loadingInstallPreview}
        summaryVersionsReady={summaryVersionsReady}
        installDependencyError={installDependencyError}
        canInstall={
          selectedInstallCount > 0 &&
          actionKey === null &&
          selectedVersionsReady &&
          !(
            includeDependencies &&
            (loadingInstallPreview || Boolean(installDependencyError))
          )
        }
        onInstallSelected={handleInstallSelected}
      />
    </div>
  );
};

export default AddonsPanel;
