import { ArrowLeft, Check, ChevronRight } from 'lucide-react';
import { Link, useNavigate, useSearchParams } from 'react-router-dom';

import { useCallback, useEffect, useRef, useState } from 'react';

import { PluginIcon } from '../components/plugins/PluginIcon';
import { PluginScreen } from '../components/plugins/PluginScreen';
import { SchemaForm } from '../components/plugins/SchemaForm';
import { Button } from '../components/ui/Button';
import { useAuth } from '../context/AuthContext';
import { useOptionalUploads } from '../context/UploadContext';
import { usePluginJob } from '../hooks/usePluginJob';
import { apiInstance } from '../services/api';
import { pluginsApi } from '../services/plugins';
import type { ContributionGroup, ServerType } from '../types/plugins';
import { getApiErrorMessage } from '../utils/apiError';
import { supportsCapabilities } from '../utils/pluginCapabilities';
import { schemaDefaults } from '../utils/pluginSchema';
import { generateUuid } from '../utils/uuid';

export default function CreatePluginServer({
  embedded = false,
  onQueued,
}: {
  embedded?: boolean;
  onQueued?: () => void;
}) {
  const { user } = useAuth();
  const navigate = useNavigate();
  const uploadContext = useOptionalUploads();
  const trackJob = uploadContext?.trackJob;
  const [contributions, setContributions] = useState<ContributionGroup[]>([]);
  const [contributionsLoading, setContributionsLoading] = useState(true);
  const [contributionsError, setContributionsError] = useState(false);
  const [contributionRetry, setContributionRetry] = useState(0);
  const [draftValid, setDraftValid] = useState(false);
  useEffect(() => {
    let active = true;
    void pluginsApi
      .contributions()
      .then((response) => {
        if (active) setContributions(response.data ?? []);
      })
      .catch(() => {
        if (active) {
          setContributionsError(true);
          setDraftValid(false);
        }
      })
      .finally(() => {
        if (active) setContributionsLoading(false);
      });
    return () => {
      active = false;
    };
  }, [contributionRetry]);
  const [typesLoading, setTypesLoading] = useState(true);
  const [types, setTypes] = useState<ServerType[]>([]);
  const [selection, setSelection] = useState('');
  const [name, setName] = useState('');
  const [version, setVersion] = useState('');
  const [configuration, setConfiguration] = useState<Record<string, unknown>>(
    {},
  );
  const [submitting, setSubmitting] = useState(false);
  const [searchParams, setSearchParams] = useSearchParams();
  const jobId = searchParams.get('job');
  const onSucceeded = useCallback(
    (serverId: string) => {
      void navigate(`/servers/${serverId}`);
    },
    [navigate],
  );
  const { job, pollError } = usePluginJob(
    user?.role === 'admin' ? jobId : null,
    onSucceeded,
  );
  const [cancelRequested, setCancelRequested] = useState(false);
  const busy =
    submitting || Boolean(jobId && (!job || job.state === 'running'));
  const [error, setError] = useState('');
  const [requirements, setRequirements] = useState<
    { id: string; title: string; url: string; version: string }[]
  >([]);
  const [accepted, setAccepted] = useState<string[]>([]);
  const [consentReady, setConsentReady] = useState(false);
  const requestIdentity = useRef<{ payload: string; id: string } | null>(null);
  const selected = types.find(
    (type) => `${type.pluginId}/${type.typeId}` === selection,
  );
  const consentSatisfied = requirements.every((requirement) =>
    accepted.includes(requirement.id),
  );
  const isRecipe = selected?.pluginId === 'game-recipes';
  const creationReady =
    isRecipe || (!contributionsLoading && !contributionsError);
  const customGroup = contributions.find(
    (group) => group.pluginId === (selected?.providerId ?? selected?.pluginId),
  );
  const customScreen = customGroup?.ui?.find(
    (item) =>
      item.scope === 'create' &&
      item.typeId === selected?.typeId &&
      supportsCapabilities(selected?.capabilities, item.requiresCapabilities),
  );
  const custom = Boolean(customScreen);
  const creationCompatible = isRecipe || custom;
  const allocatedPortKeys =
    selected?.portAllocations
      ?.map((allocation) => allocation.configKey)
      .filter((key): key is string => Boolean(key)) ?? [];
  useEffect(() => {
    void pluginsApi
      .types()
      .then((response) => setTypes(response.data ?? []))
      .catch((error) =>
        setError(getApiErrorMessage(error, 'Could not load server types.')),
      )
      .finally(() => setTypesLoading(false));
  }, []);
  useEffect(() => {
    let active = true;
    if (!selected) return;
    if (selected.pluginId === 'game-recipes' && !selected.recipe) {
      setError(
        'The recipe type has no immutable revision pin. Refresh the catalog.',
      );
      setConsentReady(false);
      return;
    }
    const requirementsRequest = selected.recipe
      ? pluginsApi.recipeTerms(selected.recipe)
      : apiInstance.get<
          { id: string; title: string; url: string; version: string }[]
        >(
          `/plugins/${encodeURIComponent(selected.pluginId)}/consent-requirements`,
          { params: { typeId: selected.typeId } },
        );
    void requirementsRequest
      .then((response) => {
        if (active) {
          setRequirements(response.data ?? []);
          setConsentReady(true);
        }
      })
      .catch(() => {
        if (active) {
          setError(
            'Could not load required agreements. Installation is blocked until requirements can be checked.',
          );
          setConsentReady(false);
        }
      });
    return () => {
      active = false;
    };
  }, [selected]);
  const selectServerType = (type: ServerType | undefined) => {
    setDraftValid(false);
    setSelection(type ? `${type.pluginId}/${type.typeId}` : '');
    setName('');
    setVersion('');
    setConfiguration(type ? schemaDefaults(type.configuration) : {});
    setRequirements([]);
    setAccepted([]);
    setConsentReady(false);
    setError('');
  };
  const step = selected ? 2 : 1;
  if (user?.role !== 'admin')
    return (
      <p
        role="alert"
        className="tw:m-0 tw:rounded-lg tw:border tw:border-danger/40 tw:bg-danger/10 tw:px-3.5 tw:py-2.5 tw:text-sm tw:text-red-200"
      >
        Creating servers requires an administrator.
      </p>
    );
  return (
    <section
      className={
        embedded
          ? 'tw:grid tw:gap-4'
          : 'tw:mx-auto tw:grid tw:max-w-3xl tw:gap-4 tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-6'
      }
    >
      {!embedded && <h1 className="tw:m-0">Create server</h1>}
      {!typesLoading && types.length > 0 && !jobId && (
        <nav
          aria-label="Server creation steps"
          className="tw:flex tw:items-center tw:gap-3 tw:text-xs tw:font-medium"
        >
          <button
            type="button"
            disabled={busy || step === 1}
            onClick={() => selectServerType(undefined)}
            className={`tw:inline-flex tw:items-center tw:gap-2 tw:border-0 tw:bg-transparent tw:p-0 tw:text-xs tw:font-medium ${step === 1 ? 'tw:text-text-main' : 'tw:cursor-pointer tw:text-text-muted tw:hover:text-text-main'} tw:disabled:cursor-default`}
          >
            <span
              className={`tw:flex tw:h-5 tw:w-5 tw:items-center tw:justify-center tw:rounded-full tw:text-[11px] tw:font-semibold ${step === 1 ? 'tw:bg-primary tw:text-white' : 'tw:bg-emerald-500/20 tw:text-[var(--badge-emerald-text)]'}`}
            >
              {step > 1 ? <Check size={12} aria-hidden="true" /> : '1'}
            </span>
            <span>Server type</span>
          </button>
          <span className="tw:h-px tw:flex-1 tw:bg-border" aria-hidden="true" />
          <span
            className={`tw:inline-flex tw:items-center tw:gap-2 ${step === 2 ? 'tw:text-text-main' : 'tw:text-text-muted'}`}
          >
            <span
              className={`tw:flex tw:h-5 tw:w-5 tw:items-center tw:justify-center tw:rounded-full tw:text-[11px] tw:font-semibold ${step === 2 ? 'tw:bg-primary tw:text-white' : 'tw:border tw:border-border tw:bg-bg-dark tw:text-text-muted'}`}
            >
              2
            </span>
            <span>Configuration</span>
          </span>
        </nav>
      )}
      {typesLoading && (
        <p
          role="status"
          className="tw:m-0 tw:rounded-lg tw:border tw:border-border tw:bg-bg-dark/60 tw:px-3.5 tw:py-2.5 tw:text-sm tw:text-text-muted"
        >
          Loading available games…
        </p>
      )}
      {!typesLoading && types.length === 0 && (
        <div className="tw:grid tw:gap-2 tw:rounded-xl tw:border tw:border-border tw:bg-bg-dark/60 tw:p-4 tw:text-sm tw:text-text-muted">
          <p className="tw:m-0">
            No server types are available. Install or repair a game plugin to
            continue.
          </p>
          <Link
            to="/plugins"
            className="tw:justify-self-start tw:font-medium tw:text-primary tw:underline tw:hover:text-primary-hover"
          >
            Manage plugins
          </Link>
        </div>
      )}
      {error && (
        <p
          role="alert"
          className="tw:m-0 tw:rounded-lg tw:border tw:border-danger/40 tw:bg-danger/10 tw:px-3.5 tw:py-2.5 tw:text-sm tw:text-red-200"
        >
          {error}
        </p>
      )}
      {jobId && (
        <section
          aria-label="Server preparation progress"
          className="tw:grid tw:gap-3 tw:rounded-xl tw:border tw:border-border tw:bg-bg-dark/60 tw:p-4"
        >
          <p
            role="status"
            className="tw:m-0 tw:text-sm tw:font-medium tw:text-text-main"
          >
            Preparation {job?.state ?? 'checking'}
            {job?.state === 'running' && job.message ? ` — ${job.message}` : ''}
          </p>
          {(!job || job.state === 'running') && (
            <>
              <progress
                aria-label="Preparation progress"
                className="tw:h-2 tw:w-full tw:accent-primary"
                max={100}
                value={
                  job?.progress === undefined
                    ? undefined
                    : Math.min(100, Math.max(0, job.progress))
                }
              />
              <Button
                variant="secondary"
                className="tw:justify-self-start"
                disabled={cancelRequested}
                onClick={async () => {
                  setCancelRequested(true);
                  try {
                    await pluginsApi.cancelJob(jobId);
                  } catch (error) {
                    setCancelRequested(false);
                    setError(
                      getApiErrorMessage(error, 'Cancellation request failed.'),
                    );
                  }
                }}
              >
                {cancelRequested
                  ? 'Cancellation requested…'
                  : 'Cancel preparation'}
              </Button>
            </>
          )}
          {pollError && (
            <p
              role="alert"
              className="tw:m-0 tw:rounded-lg tw:border tw:border-danger/40 tw:bg-danger/10 tw:px-3.5 tw:py-2.5 tw:text-sm tw:text-red-200"
            >
              {pollError} No provisioning request will be replayed.
            </p>
          )}
          {job?.state === 'failed' && (
            <div
              role="alert"
              className="tw:grid tw:gap-1.5 tw:rounded-lg tw:border tw:border-danger/40 tw:bg-danger/10 tw:px-3.5 tw:py-2.5 tw:text-sm tw:text-red-200"
            >
              <h2 className="tw:m-0 tw:text-base tw:font-semibold">
                {job.errorCode === 'unsupported_host'
                  ? 'This game server cannot run on this system'
                  : 'Server preparation failed'}
              </h2>
              <p className="tw:m-0">
                {job.error ??
                  'Operation failed; inspect plugin availability and existing data before retrying.'}
              </p>
            </div>
          )}
          {job?.state === 'cancelled' && (
            <p className="tw:m-0 tw:text-sm tw:text-text-muted">
              Preparation cancelled. No automatic retry.
            </p>
          )}
          {job?.state === 'interrupted' && (
            <p
              role="alert"
              className="tw:m-0 tw:rounded-lg tw:border tw:border-danger/40 tw:bg-danger/10 tw:px-3.5 tw:py-2.5 tw:text-sm tw:text-red-200"
            >
              Preparation interrupted. Review the server and files before
              starting another operation; no automatic retry.
            </p>
          )}
        </section>
      )}
      {selected && !isRecipe && contributionsLoading && (
        <p
          role="status"
          className="tw:m-0 tw:rounded-lg tw:border tw:border-border tw:bg-bg-dark/60 tw:px-3.5 tw:py-2.5 tw:text-sm tw:text-text-muted"
        >
          Checking available creation screens…
        </p>
      )}
      {selected && !isRecipe && contributionsError && (
        <div
          role="alert"
          className="tw:grid tw:gap-2 tw:rounded-lg tw:border tw:border-danger/40 tw:bg-danger/10 tw:px-3.5 tw:py-2.5 tw:text-sm tw:text-red-200"
        >
          <p className="tw:m-0">
            Could not check plugin creation screens. Creation is blocked until
            they can be checked.
          </p>
          <Button
            type="button"
            variant="secondary"
            className="tw:justify-self-start"
            onClick={() => {
              setDraftValid(false);
              setContributionsError(false);
              setContributionsLoading(true);
              setContributionRetry((attempt) => attempt + 1);
            }}
          >
            Retry
          </Button>
        </div>
      )}
      {selected && !isRecipe && creationReady && !custom && (
        <p
          role="alert"
          className="tw:m-0 tw:rounded-lg tw:border tw:border-danger/40 tw:bg-danger/10 tw:px-3.5 tw:py-2.5 tw:text-sm tw:text-red-200"
        >
          Compatibility error: this plugin does not declare a creation screen
          for the selected server type. Update the plugin to a compatible
          version.
        </p>
      )}
      <form
        className="tw:grid tw:gap-4"
        onSubmit={async (event) => {
          event.preventDefault();
          if (
            !selected ||
            !consentReady ||
            !consentSatisfied ||
            busy ||
            !creationReady ||
            !creationCompatible ||
            (custom && !draftValid)
          )
            return;
          setSubmitting(true);
          setError('');
          try {
            const creationConfiguration = { ...configuration };
            for (const key of allocatedPortKeys)
              delete creationConfiguration[key];
            const payload = {
              name,
              pluginId: selected.pluginId,
              typeId: selected.typeId,
              version: isRecipe ? '' : version,
              configuration: creationConfiguration,
              recipe: selected.recipe,
              consent: requirements
                .filter((requirement) => accepted.includes(requirement.id))
                .map((requirement) => ({
                  id: requirement.id,
                  version: requirement.version,
                })),
            };
            const fingerprint = JSON.stringify(payload);
            if (requestIdentity.current?.payload !== fingerprint) {
              requestIdentity.current = {
                payload: fingerprint,
                id: generateUuid(),
              };
            }
            const response = await pluginsApi.create({
              ...payload,
              requestId: requestIdentity.current.id,
            });
            if (response.data.status !== 'running' || !response.data.id)
              throw new Error('Invalid operation response.');
            setCancelRequested(false);
            if (trackJob) {
              trackJob({
                id: response.data.id,
                kind: 'server-create',
                name: name.trim() || selected.name,
                message: 'Preparing server...',
                cancellable: true,
                onSuccess: (completedJob) => {
                  window.dispatchEvent(
                    new CustomEvent('naviserver:servers-refresh'),
                  );
                  if (!embedded && completedJob.result?.id) {
                    void navigate(`/servers/${completedJob.result.id}`);
                  }
                },
              });
              if (onQueued) {
                onQueued();
              } else {
                void navigate('/');
              }
              return;
            }
            setSearchParams({ job: response.data.id }, { replace: true });
          } catch (error) {
            setError(getApiErrorMessage(error, 'Server preparation failed.'));
          } finally {
            setSubmitting(false);
          }
        }}
      >
        <fieldset disabled={busy} className="tw:contents">
          {step === 1 ? (
            embedded ? (
              <div className="tw:grid tw:gap-2" aria-label="Available games">
                {types.map((type) => (
                  <button
                    key={`${type.pluginId}/${type.typeId}`}
                    type="button"
                    aria-pressed={false}
                    onClick={() => selectServerType(type)}
                    className="tw:flex tw:cursor-pointer tw:items-center tw:justify-between tw:rounded-lg tw:border tw:border-border tw:bg-bg-dark tw:px-4 tw:py-3 tw:text-left tw:text-text-main tw:transition-colors tw:hover:border-primary/60 tw:hover:bg-primary/5"
                  >
                    <span className="tw:flex tw:min-w-0 tw:items-center tw:gap-3">
                      <PluginIcon
                        key={`${type.pluginId}/${type.pluginVersion}/${type.icon}`}
                        pluginId={type.pluginId}
                        version={type.pluginVersion}
                        icon={type.icon}
                        name={type.name}
                        className="tw:h-10 tw:w-10"
                      />
                      <span className="tw:font-semibold">{type.name}</span>
                    </span>
                    <span className="tw:inline-flex tw:items-center tw:gap-1 tw:text-xs tw:text-text-muted">
                      Select game
                      <ChevronRight size={14} aria-hidden="true" />
                    </span>
                  </button>
                ))}
              </div>
            ) : (
              <label className="tw:grid tw:gap-1.5 tw:text-[0.9rem] tw:font-medium tw:text-text-muted">
                Server type
                <select
                  className="tw:box-border tw:w-full tw:rounded-lg tw:border tw:border-border tw:bg-bg-dark tw:px-3.5 tw:py-2.5 tw:text-[0.95rem] tw:text-text-main tw:outline-none tw:transition-colors tw:focus:border-primary"
                  required
                  value={selection}
                  onChange={(event) => {
                    const type = types.find(
                      (item) =>
                        `${item.pluginId}/${item.typeId}` ===
                        event.target.value,
                    );
                    selectServerType(type);
                  }}
                >
                  <option value="">Select server type…</option>
                  {types.map((type) => (
                    <option
                      key={`${type.pluginId}/${type.typeId}`}
                      value={`${type.pluginId}/${type.typeId}`}
                    >
                      {type.name}
                    </option>
                  ))}
                </select>
              </label>
            )
          ) : (
            selected && (
              <div className="tw:flex tw:items-center tw:justify-between tw:gap-3 tw:rounded-lg tw:border tw:border-border tw:bg-bg-dark/60 tw:px-3.5 tw:py-2.5">
                <span className="tw:flex tw:min-w-0 tw:items-center tw:gap-3">
                  <PluginIcon
                    key={`${selected.pluginId}/${selected.pluginVersion}/${selected.icon}`}
                    pluginId={selected.pluginId}
                    version={selected.pluginVersion}
                    icon={selected.icon}
                    name={selected.name}
                    className="tw:h-9 tw:w-9"
                  />
                  <span className="tw:truncate tw:font-semibold tw:text-text-main">
                    {selected.name}
                  </span>
                </span>
                <Button
                  type="button"
                  variant="secondary"
                  disabled={busy}
                  onClick={() => selectServerType(undefined)}
                  className="tw:shrink-0 tw:px-3 tw:py-1.5 tw:text-xs"
                >
                  <ArrowLeft size={14} aria-hidden="true" />
                  Change
                </Button>
              </div>
            )
          )}
          {step === 2 && selected && creationReady && (
            <>
              {isRecipe && selected?.recipe && (
                <p className="tw:m-0 tw:text-sm tw:text-text-muted">
                  Recipe revision {selected.recipe.version} · SHA-256{' '}
                  {selected.recipe.digest.slice(0, 12)}
                </p>
              )}
              {custom && customScreen && customGroup ? (
                <PluginScreen
                  key={`${selection}/${customGroup.version}/${customScreen.id}`}
                  pluginId={customGroup.pluginId}
                  version={customGroup.version}
                  contribution={customScreen}
                  recipe={selected?.recipe}
                  disabled={busy}
                  onDraft={(draft, valid) => {
                    setName(draft.name);
                    setVersion(draft.version);
                    setConfiguration(draft.configuration);
                    setDraftValid(valid);
                  }}
                />
              ) : isRecipe && selected ? (
                <>
                  <label className="tw:grid tw:gap-1.5 tw:text-[0.9rem] tw:font-medium tw:text-text-muted">
                    Name
                    <input
                      required
                      className="tw:box-border tw:w-full tw:rounded-lg tw:border tw:border-border tw:bg-bg-dark tw:px-3.5 tw:py-2.5 tw:text-[0.95rem] tw:text-text-main tw:outline-none tw:transition-colors tw:focus:border-primary"
                      value={name}
                      onChange={(event) => setName(event.target.value)}
                    />
                  </label>
                  <SchemaForm
                    schema={selected.configuration}
                    value={configuration}
                    onChange={setConfiguration}
                    hiddenKeys={allocatedPortKeys}
                  />
                </>
              ) : null}
              {requirements.map((requirement) => (
                <label
                  key={requirement.id}
                  className="tw:flex tw:cursor-pointer tw:items-start tw:gap-2.5 tw:rounded-lg tw:border tw:border-border tw:bg-bg-dark/60 tw:px-3.5 tw:py-2.5 tw:text-sm tw:text-text-main"
                >
                  <input
                    type="checkbox"
                    required
                    className="tw:mt-0.5 tw:h-4 tw:w-4 tw:shrink-0 tw:cursor-pointer tw:accent-primary"
                    checked={accepted.includes(requirement.id)}
                    onChange={(event) =>
                      setAccepted((previous) =>
                        event.target.checked
                          ? [...previous, requirement.id]
                          : previous.filter((id) => id !== requirement.id),
                      )
                    }
                  />
                  <span>
                    {requirement.title}{' '}
                    <a
                      href={requirement.url}
                      target="_blank"
                      rel="noopener noreferrer"
                      className="tw:font-medium tw:text-primary tw:underline tw:hover:text-primary-hover"
                    >
                      Read terms ({requirement.version})
                    </a>
                  </span>
                </label>
              ))}
            </>
          )}
        </fieldset>
        {step === 2 && selected && (
          <Button
            type="submit"
            disabled={
              busy ||
              !selected ||
              !consentReady ||
              !consentSatisfied ||
              !creationReady ||
              !creationCompatible ||
              (custom && !draftValid)
            }
          >
            {busy
              ? 'Preparing server…'
              : isRecipe
                ? 'Prepare from recipe'
                : 'Install server'}
          </Button>
        )}
      </form>
    </section>
  );
}
