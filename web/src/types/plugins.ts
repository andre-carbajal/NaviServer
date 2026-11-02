export interface Schema {
  type: 'object' | 'array' | 'string' | 'number' | 'integer' | 'boolean';
  title?: string;
  description?: string;
  properties?: Record<string, Schema>;
  required?: string[];
  items?: Schema;
  enum?: unknown[];
  default?: unknown;
  minimum?: number;
  maximum?: number;
  minLength?: number;
  maxLength?: number;
  secret?: boolean;
}
export interface MetricDescriptor {
  id: string;
  name: string;
  type: string;
  unit?: string;
}
export interface Capabilities {
  console: boolean;
  files: boolean;
  backups: boolean;
  players: boolean;
  addons: boolean;
  metrics?: MetricDescriptor[];
}
export interface UIContribution {
  id: string;
  title: string;
  scope: 'global' | 'server' | 'create';
  path: string;
  operations?: string[];
  resources?: string[];
  typeId?: string;
  requiresCapabilities?: string[];
}
export interface ServerType {
  pluginId: string;
  providerId?: string;
  typeId: string;
  name: string;
  configuration: Schema;
  capabilities: Capabilities;
  recipe?: RecipeRef;
}
export interface RecipeRef {
  id: string;
  version: string;
  digest: string;
}
export interface PluginRecord {
  manifest: {
    id: string;
    name: string;
    version: string;
    platforms: { os: string; arch: string }[];
    types: {
      id: string;
      name: string;
      configuration: Schema;
      capabilities: Capabilities;
    }[];
    pluginConfiguration?: Schema;
    ui?: UIContribution[];
  };
  source: string;
  version: string;
  status: string;
  deferred?: string;
  updatePolicy: { automatic: boolean; intervalHours: number };
  ui?: UIContribution[];
}
export interface ContributionGroup {
  pluginId: string;
  version: string;
  ui: UIContribution[];
}
export interface ConfigurationResult {
  configuration: Record<string, unknown>;
  revision: number;
  schema?: Schema;
}

export interface PluginJob {
  id: string;
  kind: string;
  pluginId: string;
  serverId?: string;
  state: 'running' | 'succeeded' | 'failed' | 'cancelled' | 'interrupted';
  progress?: number;
  message?: string;
  result?: { id?: string; [key: string]: unknown };
  errorCode?: string;
  error?: string;
}

export interface OperationAccepted {
  id: string;
  status: string;
}

export interface CreationDraft {
  name: string;
  version: string;
  configuration: Record<string, unknown>;
  importPath?: string;
}
