export interface Schema {
  type: 'object' | 'array' | 'string' | 'number' | 'integer' | 'boolean';
  title?: string;
  description?: string;
  section?: 'gameplay' | 'performance';
  properties?: Record<string, Schema>;
  required?: string[];
  items?: Schema;
  enum?: unknown[];
  enumLabels?: Record<string, string>;
  default?: unknown;
  minimum?: number;
  maximum?: number;
  minLength?: number;
  maxLength?: number;
  secret?: boolean;
}
interface MetricDescriptor {
  id: string;
  name: string;
  type: string;
  unit?: string;
}
export interface ConsentRequirement {
  id: string;
  title: string;
  url: string;
  version: string;
}
export interface Capabilities {
  console: boolean;
  files: boolean;
  backups: boolean;
  players: boolean;
  addons: boolean;
  tunnels?: boolean;
  metrics?: MetricDescriptor[];
}
interface PortAllocation {
  name: string;
  protocol: 'tcp' | 'udp';
  configKey?: string;
  countConfigKey?: string;
  host?: string;
  hostConfigKey?: string;
  when?: Record<string, unknown>;
  port?: number;
  count?: number;
  primary?: boolean;
}
export interface UIContribution {
  id: string;
  title: string;
  titles?: Record<string, string>;
  scope: 'global' | 'server' | 'create';
  path: string;
  operations?: string[];
  resources?: string[];
  typeId?: string;
  placement?:
    | 'after:overview'
    | 'after:console'
    | 'after:files'
    | 'after:addons'
    | 'end';
  icon?: string;
  requiresCapabilities?: string[];
}
export interface ServerType {
  pluginId: string;
  pluginVersion?: string;
  providerId?: string;
  typeId: string;
  name: string;
  icon?: string;
  iconFile?: string;
  configuration: Schema;
  capabilities: Capabilities;
  portAllocations?: PortAllocation[];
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
    icon?: string;
    platforms: { os: string; arch: string }[];
    types: {
      id: string;
      name: string;
      icon?: string;
      configuration: Schema;
      capabilities: Capabilities;
    }[];
    pluginConfiguration?: Schema;
    ui?: UIContribution[];
  };
  source: string;
  version: string;
  status: string;
  /** Bundled default plugin that the daemon refuses to remove. */
  required?: boolean;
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
  portAllocations?: PortAllocation[];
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
}

export interface OfficialPluginPlatform {
  os: string;
  arch: string;
}

export interface OfficialPlugin {
  id: string;
  name: string;
  description: string;
  repository: string;
  required: boolean;
  platforms: OfficialPluginPlatform[];
  compatible: boolean;
  installed: boolean;
  installedVersion?: string;
}

export interface PluginUpdateStatus {
  pluginId: string;
  currentVersion: string;
  latestVersion?: string;
  updateAvailable: boolean;
  checkedAt?: string;
  error?: string;
}
