import { CircleHelp, Trash2 } from 'lucide-react';

import type { Schema } from '../../types/plugins';

const inputClass =
  'tw:box-border tw:w-full tw:rounded-lg tw:border tw:border-[var(--border-input)] tw:bg-[var(--bg-input)] tw:px-3.5 tw:py-2.5 tw:text-[0.95rem] tw:text-text-main tw:outline-none tw:transition-colors tw:placeholder:text-text-muted tw:focus:border-primary tw:disabled:cursor-not-allowed tw:disabled:opacity-60';

const toggleCardClass =
  'tw:flex tw:cursor-pointer tw:items-center tw:gap-2.5 tw:rounded-lg tw:border tw:border-border tw:bg-bg-dark/40 tw:px-3 tw:py-2.5 tw:text-sm tw:text-text-main tw:transition-colors tw:hover:border-primary/40 tw:has-[:disabled]:cursor-not-allowed tw:has-[:disabled]:opacity-60';

const ACRONYMS: Record<string, string> = {
  ip: 'IP',
  lan: 'LAN',
  udp: 'UDP',
  tcp: 'TCP',
  id: 'ID',
  url: 'URL',
  api: 'API',
  ram: 'RAM',
  cpu: 'CPU',
  nethernet: 'NetherNet',
  raknet: 'RakNet',
};

function humanizeIdentifier(raw: string): string {
  const spaced = raw
    .replace(/([a-z0-9])([A-Z])/g, '$1 $2')
    .replace(/[-_]+/g, ' ')
    .trim();
  if (!spaced) return raw;
  return spaced
    .split(/\s+/)
    .map((word) => {
      const lower = word.toLowerCase();
      if (ACRONYMS[lower]) return ACRONYMS[lower];
      return lower.charAt(0).toUpperCase() + lower.slice(1);
    })
    .join(' ');
}

function formatEnumOption(option: unknown): string {
  const text = String(option);
  const lower = text.toLowerCase();
  if (ACRONYMS[lower]) return ACRONYMS[lower];
  if (/^[a-z][a-z0-9_-]*$/.test(text)) {
    return humanizeIdentifier(text);
  }
  return text;
}

const getInputType = (field: Schema): 'password' | 'text' | 'number' => {
  if (field.secret) return 'password';
  return field.type === 'string' ? 'text' : 'number';
};

const formatInputValue = (value: unknown): string => {
  if (value === '[REDACTED]' || value === undefined || value === null) {
    return '';
  }
  if (
    typeof value === 'string' ||
    typeof value === 'number' ||
    typeof value === 'boolean'
  ) {
    return String(value);
  }
  return '';
};

const parseFieldInput = (field: Schema, rawValue: string) => {
  if (field.type === 'string') return rawValue;
  return rawValue === '' ? undefined : Number(rawValue);
};

export function SchemaForm({
  schema,
  value,
  onChange,
  prefix = 'configuration',
  hiddenKeys = [],
  disabled = false,
}: {
  schema: Schema;
  value: Record<string, unknown>;
  onChange: (value: Record<string, unknown>) => void;
  prefix?: string;
  hiddenKeys?: string[];
  disabled?: boolean;
}) {
  const entries = Object.entries(schema.properties ?? {}).filter(
    ([key]) => !hiddenKeys.includes(key),
  );
  const valueFields = entries.filter(
    ([, field]) => field.type !== 'boolean' && field.type !== 'object',
  );
  const booleanFields = entries.filter(([, field]) => field.type === 'boolean');
  const objectFields = entries.filter(([, field]) => field.type === 'object');

  return (
    <div className="tw:grid tw:gap-4">
      {valueFields.length > 0 && (
        <div className="tw:grid tw:grid-cols-1 tw:gap-3.5 tw:sm:grid-cols-2">
          {valueFields.map(([key, field]) => {
            const id = `${prefix}.${key}`;
            const current = value[key];
            const required = schema.required?.includes(key) ?? false;
            const label = field.title ?? humanizeIdentifier(key);
            const set = (next: unknown) => onChange({ ...value, [key]: next });
            return (
              <div
                key={key}
                className={`tw:grid tw:content-start tw:gap-1.5 ${field.type === 'array' ? 'tw:sm:col-span-2' : ''}`}
              >
                <label
                  htmlFor={id}
                  className="tw:grid tw:gap-1.5 tw:text-xs tw:font-medium tw:text-text-muted"
                >
                  <span className="tw:inline-flex tw:items-center tw:gap-1.5">
                    <span>
                      {label}
                      {required ? ' *' : ''}
                    </span>
                    {field.description && (
                      <span title={field.description}>
                        <CircleHelp size={13} aria-hidden="true" />
                      </span>
                    )}
                  </span>
                  {field.enum ? (
                    <select
                      id={id}
                      className={inputClass}
                      required={required}
                      disabled={disabled}
                      value={JSON.stringify(current) ?? ''}
                      onChange={(event) =>
                        set(
                          event.target.value === ''
                            ? undefined
                            : JSON.parse(event.target.value),
                        )
                      }
                    >
                      {(current === undefined ||
                        !field.enum.some(
                          (option) =>
                            JSON.stringify(option) === JSON.stringify(current),
                        )) && <option value="">Select…</option>}
                      {field.enum.map((option) => (
                        <option
                          key={JSON.stringify(option)}
                          value={JSON.stringify(option)}
                        >
                          {field.enumLabels?.[String(option)] ??
                            formatEnumOption(option)}
                        </option>
                      ))}
                    </select>
                  ) : field.type === 'array' ? (
                    <textarea
                      id={id}
                      className={inputClass}
                      disabled={disabled}
                      value={
                        typeof current === 'string'
                          ? current
                          : JSON.stringify(current ?? [])
                      }
                      onChange={(event) => {
                        try {
                          set(
                            event.target.value === ''
                              ? undefined
                              : JSON.parse(event.target.value),
                          );
                        } catch {
                          set(event.target.value);
                        }
                      }}
                      aria-describedby={`${id}-help`}
                    />
                  ) : (
                    <input
                      id={id}
                      className={inputClass}
                      required={required && !field.secret}
                      disabled={disabled}
                      type={getInputType(field)}
                      autoComplete={field.secret ? 'new-password' : undefined}
                      placeholder={
                        field.secret && current === '[REDACTED]'
                          ? 'Unchanged — enter to replace'
                          : undefined
                      }
                      value={formatInputValue(current)}
                      min={field.minimum}
                      max={field.maximum}
                      minLength={field.minLength}
                      maxLength={field.maxLength}
                      step={field.type === 'integer' ? 1 : 'any'}
                      onChange={(event) =>
                        set(parseFieldInput(field, event.target.value))
                      }
                      aria-describedby={`${id}-help`}
                    />
                  )}
                </label>
                {(field.type === 'array' ||
                  (field.secret && current === '[REDACTED]')) && (
                  <div className="tw:flex tw:flex-wrap tw:items-center tw:justify-between tw:gap-2">
                    <small
                      id={`${id}-help`}
                      className="tw:text-xs tw:text-text-muted"
                    >
                      {field.type === 'array' ? 'Enter a JSON array.' : ''}
                      {field.secret && current === '[REDACTED]'
                        ? ' Saved value is hidden; leave blank to keep it.'
                        : ''}
                    </small>
                    {field.secret && current === '[REDACTED]' && (
                      <button
                        type="button"
                        disabled={disabled}
                        className="tw:inline-flex tw:shrink-0 tw:cursor-pointer tw:items-center tw:gap-1.5 tw:rounded-lg tw:border tw:border-red-500/30 tw:bg-red-500/10 tw:px-2.5 tw:py-1 tw:text-xs tw:font-medium tw:text-[var(--badge-red-text)] tw:transition-colors tw:hover:border-red-500/50 tw:hover:bg-red-500/20 tw:disabled:cursor-not-allowed tw:disabled:opacity-60"
                        aria-label={`Clear saved value for ${label}`}
                        onClick={() => set('')}
                      >
                        <Trash2 size={13} />
                        <span>Clear saved value</span>
                      </button>
                    )}
                  </div>
                )}
              </div>
            );
          })}
        </div>
      )}

      {booleanFields.length > 0 && (
        <div className="tw:grid tw:grid-cols-1 tw:gap-2 tw:pt-1 tw:sm:grid-cols-2">
          {booleanFields.map(([key, field]) => {
            const id = `${prefix}.${key}`;
            const current = value[key];
            const required = schema.required?.includes(key) ?? false;
            const label = field.title ?? humanizeIdentifier(key);
            const set = (next: unknown) => onChange({ ...value, [key]: next });
            return (
              <label key={key} htmlFor={id} className={toggleCardClass}>
                <input
                  id={id}
                  type="checkbox"
                  disabled={disabled}
                  checked={current === true}
                  onChange={(event) => set(event.target.checked)}
                  className="tw:h-4 tw:w-4 tw:shrink-0 tw:cursor-pointer tw:accent-primary"
                />
                <span title={field.description}>
                  {label}
                  {required ? ' *' : ''}
                </span>
              </label>
            );
          })}
        </div>
      )}

      {objectFields.map(([key, field]) => {
        const id = `${prefix}.${key}`;
        const current = value[key];
        const label = field.title ?? humanizeIdentifier(key);
        const set = (next: unknown) => onChange({ ...value, [key]: next });
        return (
          <fieldset
            key={key}
            className="tw:m-0 tw:rounded-xl tw:border tw:border-border tw:bg-bg-dark/40 tw:p-4"
          >
            <legend className="tw:px-1.5 tw:text-sm tw:font-semibold tw:text-text-main">
              {label}
            </legend>
            <SchemaForm
              schema={field}
              value={(current as Record<string, unknown>) ?? {}}
              onChange={set}
              prefix={id}
              disabled={disabled}
            />
          </fieldset>
        );
      })}
    </div>
  );
}
