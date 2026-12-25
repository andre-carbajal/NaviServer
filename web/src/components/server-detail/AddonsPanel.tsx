import type { AxiosError } from 'axios';
import {
  Download,
  Globe,
  Loader2,
  Power,
  RefreshCw,
  Search,
  SlidersHorizontal,
  Trash2,
  Upload,
} from 'lucide-react';

import React, {
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
} from 'react';

import { useTranslation } from '../../i18n';
import { api } from '../../services/api';
import type {
  Addon,
  AddonCategory,
  AddonInstallDependency,
  AddonListResponse,
  AddonReleaseType,
  AddonSearchResult,
  AddonSource,
  Server,
} from '../../types';
import { mergeAddonResults } from '../../utils/addons';
import { Button } from '../ui/Button';
import { Modal } from '../ui/Modal';

const CHECKBOX_CLASS =
  "tw:grid tw:h-4 tw:w-4 tw:shrink-0 tw:cursor-pointer tw:appearance-none tw:place-content-center tw:rounded tw:border tw:border-[var(--border-input)] tw:bg-[var(--bg-input)] tw:p-0 tw:before:flex tw:before:h-[0.65em] tw:before:w-[0.65em] tw:before:items-center tw:before:justify-center tw:before:leading-none tw:before:scale-0 tw:before:origin-center tw:before:content-['✓'] tw:before:text-[10px] tw:before:font-bold tw:before:text-white tw:checked:border-primary tw:checked:bg-primary tw:checked:before:scale-100 tw:disabled:cursor-not-allowed tw:disabled:opacity-60";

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

const PlatformIcon: React.FC<{ source: 'modrinth' | 'curseforge' }> = ({
  source,
}) => {
  if (source === 'curseforge') {
    return (
      <svg
        viewBox="0 0 24 24"
        width="16"
        height="16"
        fill="#f16436"
        aria-hidden="true"
        className="tw:shrink-0"
      >
        <path d="M18.326 9.2145S23.2261 8.4418 24 6.1882h-7.5066V4.4H0l2.0318 2.3576V9.173s5.1267-.2665 7.1098 1.2372c2.7146 2.516-3.053 5.917-3.053 5.917L5.0995 19.6c1.5465-1.4726 4.494-3.3775 9.8983-3.2857-2.0565.65-4.1245 1.6651-5.7344 3.2857h10.9248l-1.0288-3.2726s-7.918-4.6688-.8336-7.1127z" />
      </svg>
    );
  }
  return (
    <svg
      viewBox="0 0 24 24"
      width="16"
      height="16"
      fill="#1bd96a"
      aria-hidden="true"
      className="tw:shrink-0"
    >
      <path d="M12.252.004a11.78 11.768 0 0 0-8.92 3.73 11 10.999 0 0 0-2.17 3.11 11.37 11.359 0 0 0-1.16 5.169c0 1.42.17 2.5.6 3.77.24.759.77 1.899 1.17 2.529a12.3 12.298 0 0 0 8.85 5.639c.44.05 2.54.07 2.76.02.2-.04.22.1-.26-1.7l-.36-1.37-1.01-.06a8.5 8.489 0 0 1-5.18-1.8 5.34 5.34 0 0 1-1.3-1.26c0-.05.34-.28.74-.5a37.572 37.545 0 0 1 2.88-1.629c.03 0 .5.45 1.06.98l1 .97 2.07-.43 2.06-.43 1.47-1.47c.8-.8 1.48-1.5 1.48-1.52 0-.09-.42-1.63-.46-1.7-.04-.06-.2-.03-1.02.18-.53.13-1.2.3-1.45.4l-.48.15-.53.53-.53.53-.93.1-.93.07-.52-.5a2.7 2.7 0 0 1-.96-1.7l-.13-.6.43-.57c.68-.9.68-.9 1.46-1.1.4-.1.65-.2.83-.33.13-.099.65-.579 1.14-1.069l.9-.9-.7-.7-.7-.7-1.95.54c-1.07.3-1.96.53-1.97.53-.03 0-2.23 2.48-2.63 2.97l-.29.35.28 1.03c.16.56.3 1.16.31 1.34l.03.3-.34.23c-.37.23-2.22 1.3-2.84 1.63-.36.2-.37.2-.44.1-.08-.1-.23-.6-.32-1.03-.18-.86-.17-2.75.02-3.73a8.84 8.839 0 0 1 7.9-6.93c.43-.03.77-.08.78-.1.06-.17.5-2.999.47-3.039-.01-.02-.1-.02-.2-.03Zm3.68.67c-.2 0-.3.1-.37.38-.06.23-.46 2.42-.46 2.52 0 .04.1.11.22.16a8.51 8.499 0 0 1 2.99 2 8.38 8.379 0 0 1 2.16 3.449 6.9 6.9 0 0 1 .4 2.8c0 1.07 0 1.27-.1 1.73a9.37 9.369 0 0 1-1.76 3.769c-.32.4-.98 1.06-1.37 1.38-.38.32-1.54 1.1-1.7 1.14-.1.03-.1.06-.07.26.03.18.64 2.56.7 2.78l.06.06a12.07 12.058 0 0 0 7.27-9.4c.13-.77.13-2.58 0-3.4a11.96 11.948 0 0 0-5.73-8.578c-.7-.42-2.05-1.06-2.25-1.06Z" />
    </svg>
  );
};

interface AddonsPanelProps {
  server: Server;
  canManage: boolean;
  confirmAction: (
    title: string,
    message: string,
    confirmText: string,
  ) => Promise<boolean>;
}

const AddonsPanel: React.FC<AddonsPanelProps> = ({
  server,
  canManage,
  confirmAction,
}) => {
  const { t } = useTranslation();
  const SEARCH_BATCH_SIZE = 20;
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
        const data = response.data as AddonListResponse;
        setItems(data.items || []);
        setAddonType(data.addonType || 'mod');
      } catch (err) {
        if (err instanceof Error) {
          setError(err.message);
        } else {
          setError('Failed to load addons');
        }
      } finally {
        setLoading(false);
      }
    },
    [server.id],
  );

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect
    loadAddons(false);
  }, [loadAddons]);

  const runAction = async (key: string, action: () => Promise<unknown>) => {
    setActionKey(key);
    setError(null);
    try {
      await action();
      await loadAddons(true);
    } catch (err) {
      if (err instanceof Error) {
        setError(err.message);
      } else {
        setError('Action failed');
      }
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
        lastBaseSearchKey.current = `${source}\n${query}\n${gameVersion}\n${[...categories].sort().join(',')}\n${[...releaseTypes].sort().join(',')}`;
      }

      if (append) {
        setSearchingMore(true);
      } else {
        setSearching(true);
      }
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
        if (searchRequestRef.current != requestId) {
          return;
        }
        const nextItems = response.data.items || [];
        if (append) {
          setSearchResults((prev) => mergeAddonResults(prev, nextItems));
        } else {
          setSearchResults(nextItems);
        }
        setSearchOffset(response.data.nextOffset || offset + nextItems.length);
        setSearchHasMore(Boolean(response.data.hasMore));
      } catch (err) {
        if (
          err &&
          typeof err === 'object' &&
          'response' in err &&
          (err as AxiosError<string>).response?.data
        ) {
          setError(String((err as AxiosError<string>).response?.data));
        } else if (err instanceof Error) {
          setError(err.message);
        } else {
          setError('Search failed');
        }
      } finally {
        if (searchRequestRef.current === requestId) {
          if (append) {
            setSearchingMore(false);
          } else {
            setSearching(false);
          }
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
      SEARCH_BATCH_SIZE,
    ],
  );

  useEffect(() => {
    if (!isInstallOpen) {
      return;
    }
    let active = true;
    const loaderName = server.loader?.trim();
    if (!loaderName || !api.getLoaderVersions) {
      setAvailableVersions(server.version ? [server.version] : []);
      return;
    }
    api
      .getLoaderVersions(loaderName)
      .then((res) => {
        if (!active) return;
        const list = Array.isArray(res.data) ? res.data : [];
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
  }, [isInstallOpen, server.loader, server.version]);

  useEffect(() => {
    if (!isInstallOpen || !api.getAddonCategories) {
      return;
    }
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
        if (
          err &&
          typeof err === 'object' &&
          'response' in err &&
          (err as AxiosError<string>).response?.data
        ) {
          setCategoriesError(
            String((err as AxiosError<string>).response?.data),
          );
        } else {
          setCategoriesError(null);
        }
      })
      .finally(() => {
        if (active) {
          setLoadingCategories(false);
        }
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
    const query = searchQuery.trim();
    setSearchOffset(0);
    setSearchHasMore(false);
    void handleSearch({
      query,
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
    const defaultVersion = server.version || '';
    setSelectedGameVersion(defaultVersion);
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
    if (!isInstallOpen) {
      return;
    }
    const query = searchQuery.trim();
    const searchKey = `${searchSource}\n${query}\n${selectedGameVersion}\n${[...selectedCategories].sort().join(',')}\n${[...selectedReleaseTypes].sort().join(',')}`;
    if (searchKey === lastBaseSearchKey.current) {
      return;
    }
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
    if (searching || searchingMore || !searchHasMore) {
      return;
    }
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
    if (!isInstallOpen || searching || searchingMore || !searchHasMore) {
      return;
    }
    const resultsElement = searchResultsRef.current;
    if (!resultsElement) {
      return;
    }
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
      if (!addon.projectId) continue;
      keys.add(`${addon.source}-${addon.projectId}`);
    }
    return keys;
  }, [items]);
  const visibleSearchResults = useMemo(() => {
    if (!hideInstalled) {
      return searchResults;
    }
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
  const selectedVersionSignature = Object.entries(selectedInstalls)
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

  useEffect(() => {
    if (!isInstallSummaryOpen || selectedInstallKey === '') {
      return;
    }
    const entriesToHydrate = Object.entries(selectedInstalls).filter(
      ([key]) => !hydratedVersionKeys.current.has(key),
    );
    if (entriesToHydrate.length === 0) {
      return;
    }

    let cancelled = false;
    void Promise.all(
      entriesToHydrate.map(async ([key, result]) => {
        const response = await api.getAddonVersions(server.id, {
          source: result.source as Exclude<AddonSource, 'manual'>,
          projectId: result.projectId,
          ...(selectedGameVersion ? { gameVersion: selectedGameVersion } : {}),
          ...(selectedReleaseTypes.length > 0
            ? { releaseTypes: selectedReleaseTypes }
            : {}),
        });
        return {
          key,
          versions: response.data.versions || [],
        };
      }),
    )
      .then((updates) => {
        if (cancelled) return;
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
      })
      .catch((err: unknown) => {
        if (cancelled) return;
        if (err instanceof Error) {
          setError(err.message);
          setSummaryVersionsError(err.message);
        } else {
          setError('Failed to load versions');
          setSummaryVersionsError('Failed to load compatible versions');
        }
      })
      .finally(() => {
        if (!cancelled) {
          setLoadingSummaryVersions(false);
        }
      });

    return () => {
      cancelled = true;
    };
  }, [
    isInstallSummaryOpen,
    selectedGameVersion,
    selectedInstallKey,
    selectedInstalls,
    selectedReleaseTypes,
    server.id,
  ]);

  useEffect(() => {
    const requestId = ++installPreviewRequestRef.current;
    // This effect resets transient preview state when the selected roots or
    // the dependency checkbox changes. The async request below is still
    // cancelled and guarded by requestId before applying results.
    /* eslint-disable react-hooks/set-state-in-effect */
    if (
      !isInstallSummaryOpen ||
      !includeDependencies ||
      selectedInstallKey === ''
    ) {
      setLoadingInstallPreview(false);
      setInstallPreviewError(null);
      setPreviewDependencies([]);
      return;
    }
    if (!summaryVersionsReady || loadingSummaryVersions) {
      setLoadingInstallPreview(false);
      setInstallPreviewError(null);
      setPreviewDependencies([]);
      return;
    }

    let cancelled = false;
    setLoadingInstallPreview(true);
    setInstallPreviewError(null);
    setPreviewDependencies([]);

    const previewRequests = Object.entries(selectedInstalls).map(
      async ([key, result]) => {
        if (result.source !== 'modrinth' && result.source !== 'curseforge') {
          throw new Error(`Unsupported addon source: ${result.source}`);
        }
        const version = resolveChosenVersion(key, result);
        if (!version) {
          throw new Error(
            `No compatible version found for ${result.projectName}`,
          );
        }
        const response = await api.previewAddonInstall(server.id, {
          source: result.source,
          projectId: result.projectId,
          versionId:
            result.source === 'modrinth' ? version.versionId : undefined,
          fileId: result.source === 'curseforge' ? version.fileId : undefined,
        });
        return response.data.dependencies || [];
      },
    );

    void Promise.all(previewRequests)
      .then((responses) => {
        if (cancelled || installPreviewRequestRef.current !== requestId) {
          return;
        }
        const selectedRootKeys = new Set(
          selectedInstallEntries.map(
            ([, result]) => `${result.source}:${result.projectId}`,
          ),
        );
        const dependencyMap = new Map<string, AddonInstallDependency>();
        for (const dependencies of responses) {
          for (const dependency of dependencies) {
            const dependencyKey = `${dependency.source}:${dependency.projectId}`;
            if (selectedRootKeys.has(dependencyKey)) {
              continue;
            }
            dependencyMap.set(dependencyKey, dependency);
          }
        }
        setPreviewDependencies(Array.from(dependencyMap.values()));
      })
      .catch((err: unknown) => {
        if (cancelled || installPreviewRequestRef.current !== requestId) {
          return;
        }
        if (
          err &&
          typeof err === 'object' &&
          'response' in err &&
          (err as AxiosError<string>).response?.data
        ) {
          setInstallPreviewError(
            String((err as AxiosError<string>).response?.data),
          );
        } else if (err instanceof Error) {
          setInstallPreviewError(err.message);
        } else {
          setInstallPreviewError('Failed to preview dependencies');
        }
      })
      .finally(() => {
        if (!cancelled && installPreviewRequestRef.current === requestId) {
          setLoadingInstallPreview(false);
        }
      });

    return () => {
      cancelled = true;
    };
    /* eslint-enable react-hooks/set-state-in-effect */
  }, [
    includeDependencies,
    isInstallSummaryOpen,
    loadingSummaryVersions,
    selectedInstallKey,
    selectedInstallEntries,
    selectedInstalls,
    selectedVersionSignature,
    resolveChosenVersion,
    server.id,
    summaryVersionsReady,
  ]);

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
            onClick={() => loadAddons(true)}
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

      <Modal
        isOpen={isInstallOpen}
        onClose={() => setIsInstallOpen(false)}
        title={`Install ${title}`}
        contentClassName="tw:max-w-[980px] tw:max-h-[84vh]"
      >
        <div className="tw:mt-2 tw:flex tw:flex-wrap tw:items-center tw:gap-2.5">
          <label className="tw:relative tw:flex tw:min-w-[200px] tw:flex-1 tw:items-center">
            <Search
              size={16}
              className="tw:pointer-events-none tw:absolute tw:left-3 tw:text-text-muted"
            />
            <input
              type="text"
              className="tw:box-border tw:w-full tw:rounded-lg tw:border tw:border-[var(--border-input)] tw:bg-[var(--bg-input)] tw:py-2.5 tw:pl-9 tw:pr-3 tw:text-sm tw:text-text-main tw:outline-none tw:transition-colors tw:focus:border-primary tw:placeholder:text-text-muted"
              value={searchQuery}
              onChange={(e) => setSearchQuery(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === 'Enter') {
                  e.preventDefault();
                  handleManualSearch();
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
              onChange={(e) => {
                const nextSource = e.target.value as 'modrinth' | 'curseforge';
                setSearchSource(nextSource);
                setSelectedCategories([]);
                setSearchOffset(0);
                setSearchHasMore(false);
              }}
            >
              <option value="modrinth">Modrinth</option>
              <option value="curseforge">CurseForge</option>
            </select>
          </div>
          <Button
            type="button"
            variant="secondary"
            className="tw:md:hidden tw:px-3 tw:py-2.5 tw:text-xs"
            onClick={() => setShowFiltersMobile((prev) => !prev)}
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

        <div className="tw:mt-3.5 tw:grid tw:grid-cols-1 tw:gap-4 tw:md:grid-cols-[240px_1fr]">
          <aside
            aria-label={t('addons.filters.title')}
            className={`${showFiltersMobile ? 'tw:flex' : 'tw:hidden tw:md:flex'} tw:max-h-[50vh] tw:flex-col tw:gap-4 tw:overflow-y-auto tw:rounded-xl tw:border tw:border-border tw:bg-bg-dark/40 tw:p-3.5`}
          >
            <div className="tw:flex tw:items-center tw:justify-between tw:gap-2">
              <span className="tw:flex tw:items-center tw:gap-1.5 tw:text-xs tw:font-semibold tw:uppercase tw:tracking-wider tw:text-text-muted">
                <SlidersHorizontal size={13} />
                {t('addons.filters.title')}
              </span>
              {activeFilterCount > 0 && (
                <button
                  type="button"
                  onClick={clearFilters}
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
                onChange={(e) => {
                  setSelectedGameVersion(e.target.value);
                  hydratedVersionKeys.current.clear();
                  setHydratedVersionKeyState({});
                }}
              >
                {availableVersions.map((ver) => (
                  <option key={ver} value={ver}>
                    {ver === server.version
                      ? `${ver} (${t('addons.filters.serverVersionSuffix')})`
                      : ver}
                  </option>
                ))}
              </select>

              <label className="tw:mt-1 tw:flex tw:cursor-pointer tw:items-center tw:gap-2 tw:text-xs tw:text-text-main">
                <input
                  type="checkbox"
                  className={CHECKBOX_CLASS}
                  checked={hideInstalled}
                  onChange={(e) => setHideInstalled(e.target.checked)}
                />
                <span>{t('addons.filters.hideInstalled')}</span>
              </label>
            </div>

            <div className="tw:flex tw:flex-col tw:gap-2 tw:border-t tw:border-border tw:pt-3">
              <span className="tw:text-xs tw:font-semibold tw:text-text-main">
                {t('addons.filters.releaseType')}
              </span>
              <div className="tw:flex tw:flex-col tw:gap-1.5">
                {RELEASE_TYPE_OPTIONS.map((option) => (
                  <label
                    key={option.value}
                    className="tw:flex tw:cursor-pointer tw:items-center tw:gap-2 tw:text-xs tw:text-text-main"
                  >
                    <input
                      type="checkbox"
                      className={CHECKBOX_CLASS}
                      checked={selectedReleaseTypes.includes(option.value)}
                      onChange={() => toggleReleaseType(option.value)}
                    />
                    <span>{t(option.labelKey)}</span>
                  </label>
                ))}
              </div>
            </div>

            <div className="tw:flex tw:min-h-0 tw:flex-col tw:gap-2 tw:border-t tw:border-border tw:pt-3">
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
                <div className="tw:flex tw:max-h-[190px] tw:flex-col tw:gap-1.5 tw:overflow-y-auto tw:pr-1">
                  {availableCategories.map((category) => (
                    <label
                      key={category.id}
                      className="tw:flex tw:cursor-pointer tw:items-center tw:gap-2 tw:text-xs tw:text-text-main"
                    >
                      <input
                        type="checkbox"
                        className={CHECKBOX_CLASS}
                        checked={selectedCategories.includes(category.id)}
                        onChange={() => toggleCategory(category.id)}
                      />
                      <span className="tw:truncate">{category.name}</span>
                    </label>
                  ))}
                </div>
              )}
            </div>
          </aside>

          <div
            ref={searchResultsRef}
            className="tw:max-h-[50vh] tw:min-w-0 tw:overflow-y-auto tw:[&_ul]:m-0 tw:[&_ul]:flex tw:[&_ul]:list-none tw:[&_ul]:flex-col tw:[&_ul]:gap-2.5 tw:[&_ul]:p-0 tw:[&_li]:flex tw:[&_li]:cursor-pointer tw:[&_li]:items-center tw:[&_li]:justify-between tw:[&_li]:gap-3 tw:[&_li]:rounded-[10px] tw:[&_li]:border tw:[&_li]:border-border tw:[&_li]:px-3 tw:[&_li]:py-2.5 tw:[&_li.selected]:border-[#6a7cff] tw:[&_li.selected]:bg-[#6a7cff]/14 tw:[&_li.installed]:opacity-65"
            onScroll={(event) => {
              const target = event.currentTarget;
              const threshold = 64;
              if (
                target.scrollTop + target.clientHeight >=
                target.scrollHeight - threshold
              ) {
                loadMoreSearchResults();
              }
            }}
          >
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
                          const key = resultKey;
                          if (isInstalled) {
                            return;
                          }
                          if (e.target.checked) {
                            setSelectedInstalls((prev) => ({
                              ...prev,
                              [key]: result,
                            }));
                            setSelectedVersionByKey((prev) => ({
                              ...prev,
                              [key]: result.latest?.versionId || '',
                            }));
                            return;
                          }
                          setSelectedInstalls((prev) => {
                            const next = { ...prev };
                            delete next[key];
                            hydratedVersionKeys.current.delete(key);
                            return next;
                          });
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
          </div>
        </div>

        <div className="tw:mt-3 tw:grid tw:grid-cols-[1fr_auto] tw:gap-2.5">
          <Button
            variant="secondary"
            onClick={() => {
              const needsVersionHydration = selectedInstallEntries.some(
                ([key]) => !hydratedVersionKeys.current.has(key),
              );
              setLoadingSummaryVersions(needsVersionHydration);
              setInstallPreviewError(null);
              setSummaryVersionsError(null);
              setIsInstallSummaryOpen(true);
            }}
            disabled={
              selectedInstallCount === 0 ||
              actionKey !== null ||
              !canManage ||
              !isStopped
            }
          >
            Install ({selectedInstallCount})
          </Button>
        </div>
      </Modal>

      <div className="tw:box-border tw:min-w-0 tw:rounded-[14px] tw:border tw:border-border tw:bg-bg-card tw:p-[14px]">
        <h3>Installed {title}</h3>
        {loading && <p>Loading...</p>}
        {!loading && items.length === 0 && (
          <p>No {title.toLowerCase()} found.</p>
        )}
        {!loading && items.length > 0 && (
          <ul className="tw:mt-2.5 tw:flex tw:list-none tw:flex-col tw:gap-2.5 tw:p-0 tw:[&_li]:flex tw:[&_li]:items-center tw:[&_li]:justify-between tw:[&_li]:gap-3 tw:[&_li]:rounded-[10px] tw:[&_li]:border tw:[&_li]:border-border tw:[&_li]:px-3 tw:[&_li]:py-2.5 tw:[&_li.disabled]:opacity-65 tw:[&_small]:block tw:[&_small]:text-text-muted">
            {items.map((addon) => {
              const canUpdate =
                addon.status === 'update_available' && !addon.disabled;
              return (
                <li
                  key={addon.id}
                  className={addon.disabled ? 'tw:opacity-65' : undefined}
                >
                  <div className="tw:flex tw:min-w-0 tw:items-center tw:gap-2.5 tw:[&_div]:min-w-0 tw:[&_strong]:[overflow-wrap:anywhere] tw:[&_small]:[overflow-wrap:anywhere]">
                    {addon.iconUrl ? (
                      <img
                        src={addon.iconUrl}
                        alt={`${addon.projectName || addon.name} icon`}
                        className="tw:h-7 tw:w-7 tw:rounded-md tw:object-cover"
                      />
                    ) : (
                      <div className="tw:h-7 tw:w-7 tw:rounded-md tw:bg-white/8" />
                    )}
                    <div>
                      <strong>{addon.projectName || addon.name}</strong>
                      <small>
                        {addon.source} • {addon.fileName}
                        {addon.versionLabel ? ` • ${addon.versionLabel}` : ''}
                      </small>
                      {addon.disabled && <small>Disabled</small>}
                      {canUpdate && addon.latest && (
                        <small>
                          Update available: {addon.latest.versionLabel}
                        </small>
                      )}
                    </div>
                  </div>
                  <div className="tw:flex tw:shrink-0 tw:gap-2">
                    <Button
                      variant="secondary"
                      onClick={() => void toggleAddon(addon)}
                      disabled={!canManage || !isStopped || actionKey !== null}
                      aria-label={`${addon.disabled ? 'Enable' : 'Disable'} ${addon.projectName || addon.name}`}
                      title={addon.disabled ? 'Enable' : 'Disable'}
                    >
                      {actionKey === `toggle-${addon.id}` ? (
                        <Loader2 size={14} className="tw:animate-spin" />
                      ) : (
                        <Power size={14} />
                      )}
                    </Button>
                    <Button
                      variant="secondary"
                      onClick={() => void updateAddon(addon)}
                      disabled={
                        !canManage ||
                        !isStopped ||
                        !canUpdate ||
                        actionKey !== null
                      }
                      aria-label={`Update ${addon.projectName || addon.name}`}
                    >
                      {actionKey === `update-${addon.id}` ? (
                        <Loader2 size={14} className="tw:animate-spin" />
                      ) : (
                        <Download size={14} />
                      )}
                    </Button>
                    <Button
                      variant="danger"
                      onClick={() => void deleteAddon(addon)}
                      disabled={!canManage || !isStopped || actionKey !== null}
                      aria-label={`Delete ${addon.projectName || addon.name}`}
                    >
                      {actionKey === `delete-${addon.id}` ? (
                        <Loader2 size={14} className="tw:animate-spin" />
                      ) : (
                        <Trash2 size={14} />
                      )}
                    </Button>
                  </div>
                </li>
              );
            })}
          </ul>
        )}
      </div>

      <Modal
        isOpen={isInstallSummaryOpen}
        onClose={() => setIsInstallSummaryOpen(false)}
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
                  className="tw:box-border tw:w-full tw:rounded-lg tw:border tw:border-[rgb(32,36,43)] tw:bg-bg-dark tw:px-4 tw:py-3 tw:text-[0.95rem] tw:text-gray-200 tw:outline-none tw:transition-all tw:duration-200 tw:ease-[ease] tw:focus:border-bg-dark tw:focus:shadow-[0_0_0_3px_rgba(59,130,246,0.1)] tw:placeholder:text-gray-400 tw:max-[769px]:px-3 tw:max-[769px]:py-2.5 tw:max-[769px]:text-base"
                  value={selectedVersionByKey[key] || ''}
                  onChange={(e) => {
                    setSummaryVersionsError(null);
                    setSelectedVersionByKey((prev) => ({
                      ...prev,
                      [key]: e.target.value,
                    }));
                  }}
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
        <div className="tw:mt-3 tw:grid tw:grid-cols-[1fr_auto] tw:gap-2.5">
          <Button
            variant="secondary"
            onClick={() => setIsInstallSummaryOpen(false)}
          >
            Back
          </Button>
          <Button
            onClick={() => {
              const bulkInstallKey = `install-bulk-${Date.now()}`;
              void runAction(bulkInstallKey, async () => {
                for (const [key, result] of selectedInstallEntries) {
                  const version = resolveChosenVersion(key, result);
                  if (!version) continue;
                  await api.installAddon(server.id, {
                    source: result.source as Exclude<AddonSource, 'manual'>,
                    projectId: result.projectId,
                    versionId:
                      result.source === 'modrinth'
                        ? version.versionId
                        : undefined,
                    fileId:
                      result.source === 'curseforge'
                        ? version.fileId
                        : undefined,
                    includeDependencies,
                  });
                }
                setIsInstallSummaryOpen(false);
                setIsInstallOpen(false);
                setSelectedInstalls({});
                setSelectedVersionByKey({});
              });
            }}
            disabled={
              selectedInstallCount === 0 ||
              actionKey !== null ||
              !selectedVersionsReady ||
              (includeDependencies &&
                (loadingInstallPreview || Boolean(installDependencyError)))
            }
          >
            Install selected
          </Button>
        </div>
      </Modal>
    </div>
  );
};

export default AddonsPanel;
