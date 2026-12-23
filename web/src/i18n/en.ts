export const en = {
  // Navigation & Layout
  'nav.primaryAriaLabel': 'Primary navigation',
  'nav.openNavigation': 'Open navigation',
  'nav.closeNavigation': 'Close navigation',
  'nav.dashboard': 'Dashboard',
  'nav.backups': 'Backups',
  'nav.security': 'Security',
  'nav.auditLogs': 'Audit Logs',
  'nav.webhooks': 'Webhooks',
  'nav.tunnels': 'Tunnels',
  'nav.users': 'Users',
  'nav.settings': 'Settings',
  'nav.plugins': 'Plugins',
  'nav.logout': 'Logout',
  'nav.updateAvailable': 'Update Available',
  'nav.update': 'Update',
  'nav.apiDocs': 'API Docs (OpenAPI)',

  // Theme & Language
  'theme.label': 'Theme',
  'theme.dark': 'Dark',
  'theme.light': 'Light',
  'theme.system': 'System',
  'language.label': 'Language',
  'language.en': 'English',
  'language.es': 'Español',
  'language.switchAriaLabel': 'Switch language',

  // Login
  'login.title': 'Login',
  'login.firstTimeSetup': 'First Time Setup',
  'login.username': 'Username',
  'login.password': 'Password',
  'login.signingIn': 'Signing in...',
  'login.createAdminAccount': 'Create Admin Account',
  'login.alreadyHaveAccount': 'Already have an account? Login',
  'login.needSetup': 'Need to setup? (First run only)',
  'login.usernameSpacesError': 'Username cannot contain spaces',
  'login.twoFactorTitle': 'Two-Factor Verification',
  'login.twoFactorSubtitle':
    'Enter the 6-digit code from your authenticator app or a one-time recovery code.',
  'login.twoFactorCodeLabel': 'Authentication or Recovery Code',
  'login.verifying': 'Verifying...',
  'login.verify': 'Verify',
  'login.backToLogin': 'Back to login',

  // Settings
  'settings.loading': 'Loading settings...',
  'settings.title': 'Settings',
  'settings.appearanceTitle': 'Appearance & Preferences',
  'settings.appearanceDescription':
    'Customize the interface language, color theme, and developer tools.',
  'settings.apiDocsDescription':
    'Explore the interactive OpenAPI specification for the NaviServer REST API.',
  'settings.portPoolTitle': 'Global Port Pool (All Plugins)',
  'settings.portPoolDescription':
    'NaviServer assigns ports automatically to servers from every plugin using this shared range. Ports must be whole numbers from 1 to 65535.',
  'settings.startPort': 'Start Port',
  'settings.endPort': 'End Port',
  'settings.saving': 'Saving...',
  'settings.saveChanges': 'Save Changes',
  'settings.save': 'Save',
  'settings.publicAddressTitle': 'Public Address',
  'settings.publicAddressDescription':
    'Configure the IP address or hostname displayed for server connections. This address is used in the server list and public share links, allowing users to connect using a specific network interface (e.g., VPN, public IP).',
  'settings.consoleLogBufferTitle': 'Console Log Buffer',
  'settings.consoleLogBufferDescription':
    'Define how many lines of console logs should be kept in memory per server while it is running.',
  'settings.linesToKeep': 'Lines to keep in memory',
  'settings.useZeroToDisable': '(use 0 to disable)',
  'settings.estimatedMemory': 'Estimated memory usage:',
  'settings.backupStorageTitle': 'Backup Storage',
  'settings.backupStorageDescription':
    'Choose where NaviServer stores server backups. Store backups locally on disk or upload them to an S3-compatible object storage provider (AWS S3, Cloudflare R2, MinIO).',
  'settings.backupLocal': 'Local',
  'settings.backupS3': 'S3-Compatible',
  'settings.backupSave': 'Save Backup Storage',
  'settings.backupTest': 'Test Connection',
  'settings.backupTesting': 'Testing...',
  'settings.sftpTitle': 'Embedded SFTP Server',
  'settings.sftpDescription':
    'Allow authorized users to browse and transfer server files over SFTP using their NaviServer credentials or SSH public keys.',
  'settings.sftpRunning': 'Running',
  'settings.sftpStopped': 'Stopped',
  'settings.sftpEnable': 'Enable embedded SFTP server',
  'settings.sftpBindAddress': 'Bind Address',
  'settings.sftpPort': 'SFTP Port',
  'settings.sftpSave': 'Save SFTP Settings',
  'settings.systemTitle': 'System',
  'settings.systemDescription': 'Manage the NaviServer Daemon process.',
  'settings.restartDaemon': 'Restart Daemon',
  'settings.restarting': 'Restarting...',

  // Security
  'security.title': 'Security',
  'security.subtitle':
    'Manage two-factor authentication, active login sessions, personal API keys, and SSH public keys for SFTP.',
  'security.loading': 'Loading security settings...',
  'security.twoFactorTitle': 'Two-Factor Authentication (TOTP)',
  'security.activeSessionsTitle': 'Active Sessions',
  'security.apiKeysTitle': 'Personal API Keys',
  'security.sshKeysTitle': 'SSH Keys (for SFTP)',

  // Audit Logs / Webhooks / Tunnels
  'auditLogs.title': 'Audit Logs',
  'auditLogs.adminRequired':
    'Administrator access is required to view global audit logs.',
  'webhooks.title': 'Webhooks',
  'webhooks.adminRequired':
    'Administrator access is required to manage global webhooks.',
  'tunnels.title': 'Tunnels',
  'tunnels.adminRequired':
    'Administrator access is required to manage tunnels.',

  // Server Detail Tabs
  'serverTabs.ariaLabel': 'Server sections',
  'serverTabs.performance': 'Performance',
  'serverTabs.overview': 'Overview',
  'serverTabs.console': 'Console',
  'serverTabs.files': 'Files',
  'serverTabs.players': 'Players',
  'serverTabs.backups': 'Backups',
  'serverTabs.schedules': 'Schedules',
  'serverTabs.webhooks': 'Webhooks',
  'serverTabs.auditLogs': 'Audit Logs',
  'serverTabs.settings': 'Settings',
  'serverTabs.configuration': 'Configuration',
  'serverTabs.plugins': 'Plugins',
  'serverTabs.mods': 'Mods',

  // Egg Importer
  'eggImporter.button': 'Import Pelican/Pterodactyl Egg',
  'eggImporter.title': 'Import Pelican / Pterodactyl Egg',
  'eggImporter.description':
    'Paste or upload a Pelican/Pterodactyl Egg (.json or .yaml) to generate a NaviServer Game Recipe v2 preview.',
  'eggImporter.formatLabel': 'Input Format',
  'eggImporter.formatAuto': 'Auto-detect',
  'eggImporter.formatJson': 'JSON',
  'eggImporter.formatYaml': 'YAML',
  'eggImporter.uploadLabel': 'Upload Egg File (.json, .yaml, .yml)',
  'eggImporter.contentLabel': 'Egg Content',
  'eggImporter.contentPlaceholder':
    'Paste Pelican or Pterodactyl Egg JSON or YAML here...',
  'eggImporter.convertButton': 'Convert to Recipe v2',
  'eggImporter.converting': 'Converting...',
  'eggImporter.convertedFields': 'Converted Fields',
  'eggImporter.warnings': 'Warnings & Manual Steps',
  'eggImporter.recipePreview': 'Game Recipe v2 JSON Preview',
  'eggImporter.copyJson': 'Copy JSON',
  'eggImporter.downloadJson': 'Download JSON',
  'eggImporter.emptyError': 'Please paste or upload an Egg file first.',
  'eggImporter.convertError': 'Failed to convert Egg file.',
} as const;

export type TranslationKey = keyof typeof en;
