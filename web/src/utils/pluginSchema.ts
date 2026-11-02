import type { Schema } from '../types/plugins';

export function schemaDefaults(schema: Schema): Record<string, unknown> {
  return Object.fromEntries(
    Object.entries(schema.properties ?? {}).flatMap(([key, field]) =>
      field.default !== undefined
        ? [[key, field.default]]
        : field.type === 'object'
          ? [[key, schemaDefaults(field)]]
          : [],
    ),
  );
}
