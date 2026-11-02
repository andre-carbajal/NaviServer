import { Link, useNavigate, useSearchParams } from 'react-router-dom';
import { v4 as uuidv4 } from 'uuid';

import { useCallback, useEffect, useRef, useState } from 'react';

import { PluginIcon } from '../components/plugins/PluginIcon';
import { PluginScreen } from '../components/plugins/PluginScreen';
import { SchemaForm } from '../components/plugins/SchemaForm';
import { Button } from '../components/ui/Button';
import { useAuth } from '../context/AuthContext';
import { usePluginJob } from '../hooks/usePluginJob';
import { apiInstance } from '../services/api';
import { pluginsApi } from '../services/plugins';
import type { ContributionGroup, ServerType } from '../types/plugins';
import { getApiErrorMessage } from '../utils/apiError';
import { supportsCapabilities } from '../utils/pluginCapabilities';
import { schemaDefaults } from '../utils/pluginSchema';

export default function CreatePluginServer({
  embedded = false,
}: {
  embedded?: boolean;
}) {
  const { user } = useAuth();
  const navigate = useNavigate();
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
    (serverId: string) => navigate(`/servers/${serverId}`),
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
      : apiInstance.get(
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
  if (user?.role !== 'admin')
    return <p role="alert">Creating servers requires an administrator.</p>;
  return (
    <section
      className={
        embedded
          ? 'tw:grid tw:gap-4'
          : 'tw:mx-auto tw:max-w-3xl tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-6'
      }
    >
      {!embedded && <h1>Create server</h1>}
      <p className="tw:m-0 tw:text-sm tw:text-text-muted">
        Choose an available game type or an administrator-reviewed recipe, then
        configure its server.
      </p>
      {typesLoading && <p role="status">Loading available games…</p>}
      {!typesLoading && types.length === 0 && (
        <div className="tw:rounded-lg tw:border tw:border-border tw:p-4">
          <p>
            No server types are available. Install or repair a game plugin to
            continue.
          </p>
          <Link to="/plugins" className="tw:text-blue-400">
            Manage plugins
          </Link>
        </div>
      )}
      {error && <p role="alert">{error}</p>}
      {jobId && (
        <section
          aria-label="Server preparation progress"
          className="tw:grid tw:gap-2 tw:rounded-lg tw:border tw:border-border tw:p-4"
        >
          <p role="status">
            Preparation {job?.state ?? 'checking'}
            {job?.state === 'running' && job.message
              ? ` — ${job.message}`
              : ''}
          </p>
          {(!job || job.state === 'running') && (
            <>
              <progress
                aria-label="Preparation progress"
                max={100}
                value={
                  job?.progress === undefined
                    ? undefined
                    : Math.min(100, Math.max(0, job.progress))
                }
              />
              <Button
                variant="secondary"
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
            <p role="alert">
              {pollError} No provisioning request will be replayed.
            </p>
          )}
          {job?.state === 'failed' && (
            <div role="alert">
              <h2>
                {job.errorCode === 'unsupported_host'
                  ? 'This game server cannot run on this system'
                  : 'Server preparation failed'}
              </h2>
              <p>
                {job.error ??
                  'Operation failed; inspect plugin availability and existing data before retrying.'}
              </p>
            </div>
          )}
          {job?.state === 'cancelled' && (
            <p>Preparation cancelled. No automatic retry.</p>
          )}
          {job?.state === 'interrupted' && (
            <p role="alert">
              Preparation interrupted. Review the server and files before
              starting another operation; no automatic retry.
            </p>
          )}
          <details>
            <summary>Operation details</summary>
            <p>Operation ID: {jobId}</p>
          </details>
        </section>
      )}
      {selected && !isRecipe && contributionsLoading && (
        <p role="status">Checking available creation screens…</p>
      )}
      {selected && !isRecipe && contributionsError && (
        <div role="alert">
          <p>
            Could not check plugin creation screens. Creation is blocked until
            they can be checked.
          </p>
          <Button
            type="button"
            variant="secondary"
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
        <p role="alert">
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
              requestIdentity.current = { payload: fingerprint, id: uuidv4() };
            }
            const response = await pluginsApi.create({
              ...payload,
              requestId: requestIdentity.current!.id,
            });
            if (response.data.status !== 'running' || !response.data.id)
              throw new Error('Invalid operation response.');
            setCancelRequested(false);
            setSearchParams({ job: response.data.id }, { replace: true });
          } catch (error) {
            setError(getApiErrorMessage(error, 'Server preparation failed.'));
          } finally {
            setSubmitting(false);
          }
        }}
      >
        <fieldset disabled={busy} className="tw:contents">
          {embedded ? (
            <div className="tw:grid tw:gap-2" aria-label="Available games">
              {types.map((type) => (
                <button
                  key={`${type.pluginId}/${type.typeId}`}
                  type="button"
                  aria-pressed={selection === `${type.pluginId}/${type.typeId}`}
                  onClick={() => {
                    setDraftValid(false);
                    setSelection(`${type.pluginId}/${type.typeId}`);
                    setConfiguration(schemaDefaults(type.configuration));
                    setRequirements([]);
                    setAccepted([]);
                    setConsentReady(false);
                    setError('');
                  }}
                  className={`tw:flex tw:items-center tw:justify-between tw:rounded-lg tw:border tw:px-4 tw:py-3 tw:text-left tw:text-text-main tw:transition-colors ${selection === `${type.pluginId}/${type.typeId}` ? 'tw:border-blue-500 tw:bg-blue-500/10' : 'tw:border-border tw:bg-bg-dark tw:hover:border-blue-400'}`}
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
                  <span className="tw:text-xs tw:text-text-muted">
                    {selection === `${type.pluginId}/${type.typeId}`
                      ? 'Selected'
                      : 'Select game'}
                  </span>
                </button>
              ))}
            </div>
          ) : (
            <>
              {' '}
              <label>
                Server type{' '}
                <select
                  className="tw:rounded tw:border tw:border-border tw:bg-bg-dark tw:p-2 tw:text-text-main"
                  required
                  value={selection}
                  onChange={(event) => {
                    setDraftValid(false);
                    setSelection(event.target.value);
                    const type = types.find(
                      (type) =>
                        `${type.pluginId}/${type.typeId}` ===
                        event.target.value,
                    );
                    setConfiguration(
                      type ? schemaDefaults(type.configuration) : {},
                    );
                    setRequirements([]);
                    setAccepted([]);
                    setConsentReady(false);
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
            </>
          )}
          {(!embedded || selected) && creationReady && (
            <>
              {isRecipe && selected?.recipe && (
                <p className="tw:m-0 tw:text-sm tw:text-text-muted">
                  Recipe revision {selected.recipe.version} · SHA-256{' '}
                  {selected.recipe.digest.slice(0, 12)}
                </p>
              )}
              {!!selected?.portAllocations?.length && (
                <p className="tw:m-0 tw:text-sm tw:text-text-muted">
                  NaviServer manages this server type&apos;s declared ports and
                  overwrites mapped values. Dynamic ports are assigned
                  automatically from the shared Settings range.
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
                  <label>
                    Name{' '}
                    <input
                      required
                      className="tw:w-full tw:rounded-lg tw:border tw:border-border tw:bg-bg-dark tw:p-2 tw:text-text-main"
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
                <label key={requirement.id}>
                  <input
                    type="checkbox"
                    required
                    checked={accepted.includes(requirement.id)}
                    onChange={(event) =>
                      setAccepted((previous) =>
                        event.target.checked
                          ? [...previous, requirement.id]
                          : previous.filter((id) => id !== requirement.id),
                      )
                    }
                  />
                  {requirement.title}{' '}
                  <a
                    href={requirement.url}
                    target="_blank"
                    rel="noopener noreferrer"
                  >
                    Read terms ({requirement.version})
                  </a>
                </label>
              ))}
            </>
          )}
        </fieldset>
        {(!embedded || selected) && (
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
