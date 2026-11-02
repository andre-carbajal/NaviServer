import type { Schema } from '../../types/plugins';

const inputClass =
  'tw:w-full tw:rounded-lg tw:border tw:border-border tw:bg-bg-dark tw:p-2 tw:text-text-main';
export function SchemaForm({
  schema,
  value,
  onChange,
  prefix = 'configuration',
  hiddenKeys = [],
}: {
  schema: Schema;
  value: Record<string, unknown>;
  onChange: (value: Record<string, unknown>) => void;
  prefix?: string;
  hiddenKeys?: string[];
}) {
  return (
    <div className="tw:grid tw:gap-4">
      {Object.entries(schema.properties ?? {})
        .filter(([key]) => !hiddenKeys.includes(key))
        .map(([key, field]) => {
          const id = `${prefix}.${key}`;
          const current = value[key];
          const required = schema.required?.includes(key) ?? false;
          const set = (next: unknown) => onChange({ ...value, [key]: next });
          if (field.type === 'object')
            return (
              <fieldset
                key={key}
                className="tw:rounded tw:border tw:border-border tw:p-3"
              >
                <legend>{field.title ?? key}</legend>
                <SchemaForm
                  schema={field}
                  value={(current as Record<string, unknown>) ?? {}}
                  onChange={set}
                  prefix={id}
                />
              </fieldset>
            );
          return (
            <div key={key} className="tw:grid tw:gap-1">
              <label htmlFor={id} className="tw:grid tw:gap-1">
                <span>
                  {field.title ?? key}
                  {required ? ' *' : ''}
                </span>
                {field.enum ? (
                  <select
                    id={id}
                    className={inputClass}
                    required={required}
                    value={JSON.stringify(current) ?? ''}
                    onChange={(event) =>
                      set(
                        event.target.value === ''
                          ? undefined
                          : JSON.parse(event.target.value),
                      )
                    }
                  >
                    <option value="">Select…</option>
                    {field.enum.map((option) => (
                      <option
                        key={JSON.stringify(option)}
                        value={JSON.stringify(option)}
                      >
                        {String(option)}
                      </option>
                    ))}
                  </select>
                ) : field.type === 'boolean' ? (
                  <input
                    id={id}
                    type="checkbox"
                    checked={current === true}
                    onChange={(event) => set(event.target.checked)}
                  />
                ) : field.type === 'array' ? (
                  <textarea
                    id={id}
                    className={inputClass}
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
                    type={
                      field.secret
                        ? 'password'
                        : field.type === 'string'
                          ? 'text'
                          : 'number'
                    }
                    autoComplete={field.secret ? 'new-password' : undefined}
                    placeholder={
                      field.secret && current === '[REDACTED]'
                        ? 'Unchanged — enter to replace'
                        : undefined
                    }
                    value={
                      current === '[REDACTED]' ? '' : String(current ?? '')
                    }
                    min={field.minimum}
                    max={field.maximum}
                    minLength={field.minLength}
                    maxLength={field.maxLength}
                    step={field.type === 'integer' ? 1 : 'any'}
                    onChange={(event) =>
                      set(
                        field.type === 'string'
                          ? event.target.value
                          : event.target.value === ''
                            ? undefined
                            : Number(event.target.value),
                      )
                    }
                    aria-describedby={`${id}-help`}
                  />
                )}
              </label>
              <small id={`${id}-help`} className="tw:text-text-muted">
                {field.description}
                {field.type === 'array' ? ' Enter a JSON array.' : ''}
                {field.secret && current === '[REDACTED]'
                  ? ' Saved value is hidden; leave blank to keep it.'
                  : ''}
              </small>
              {field.secret && current === '[REDACTED]' && (
                <button
                  type="button"
                  className="tw:justify-self-start tw:text-sm tw:text-text-muted tw:underline"
                  aria-label={`Clear saved value for ${field.title ?? key}`}
                  onClick={() => set('')}
                >
                  Clear saved value
                </button>
              )}
            </div>
          );
        })}
    </div>
  );
}
