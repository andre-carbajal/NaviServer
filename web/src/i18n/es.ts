import type { TranslationKey } from './en';

export const es: Record<TranslationKey, string> = {
  // Navigation & Layout
  'nav.primaryAriaLabel': 'Navegación principal',
  'nav.openNavigation': 'Abrir navegación',
  'nav.closeNavigation': 'Cerrar navegación',
  'nav.dashboard': 'Panel',
  'nav.backups': 'Copias de seguridad',
  'nav.security': 'Seguridad',
  'nav.auditLogs': 'Registro de auditoría',
  'nav.webhooks': 'Webhooks',
  'nav.tunnels': 'Túneles',
  'nav.users': 'Usuarios',
  'nav.settings': 'Configuración',
  'nav.plugins': 'Plugins',
  'nav.logout': 'Cerrar sesión',
  'nav.updateAvailable': 'Actualización disponible',
  'nav.update': 'Actualizar',
  'nav.apiDocs': 'Documentación API (OpenAPI)',

  // Theme & Language
  'theme.label': 'Tema',
  'theme.dark': 'Oscuro',
  'theme.light': 'Claro',
  'theme.system': 'Sistema',
  'language.label': 'Idioma',
  'language.en': 'English',
  'language.es': 'Español',
  'language.switchAriaLabel': 'Cambiar idioma',

  // Login
  'login.title': 'Iniciar sesión',
  'login.firstTimeSetup': 'Configuración inicial',
  'login.username': 'Usuario',
  'login.password': 'Contraseña',
  'login.signingIn': 'Iniciando sesión...',
  'login.createAdminAccount': 'Crear cuenta de administrador',
  'login.alreadyHaveAccount': '¿Ya tienes una cuenta? Inicia sesión',
  'login.needSetup': '¿Necesitas configurar? (Solo primer inicio)',
  'login.usernameSpacesError': 'El nombre de usuario no puede contener espacios',
  'login.twoFactorTitle': 'Verificación en dos pasos',
  'login.twoFactorSubtitle':
    'Ingresa el código de 6 dígitos de tu aplicación autenticadora o un código de recuperación.',
  'login.twoFactorCodeLabel': 'Código de autenticación o recuperación',
  'login.verifying': 'Verificando...',
  'login.verify': 'Verificar',
  'login.backToLogin': 'Volver al inicio de sesión',

  // Settings
  'settings.loading': 'Cargando configuración...',
  'settings.title': 'Configuración',
  'settings.appearanceTitle': 'Apariencia y preferencias',
  'settings.appearanceDescription':
    'Personaliza el idioma de la interfaz, el tema de color y las herramientas para desarrolladores.',
  'settings.apiDocsDescription':
    'Explora la especificación OpenAPI interactiva de la API REST de NaviServer.',
  'settings.portPoolTitle': 'Rango global de puertos (Todos los plugins)',
  'settings.portPoolDescription':
    'NaviServer asigna puertos automáticamente a servidores de todos los plugins usando este rango compartido. Los puertos deben ser números enteros entre 1 y 65535.',
  'settings.startPort': 'Puerto inicial',
  'settings.endPort': 'Puerto final',
  'settings.saving': 'Guardando...',
  'settings.saveChanges': 'Guardar cambios',
  'settings.save': 'Guardar',
  'settings.publicAddressTitle': 'Dirección pública',
  'settings.publicAddressDescription':
    'Configura la dirección IP o el nombre de host mostrado para conexiones de servidor. Se usa en la lista de servidores y enlaces compartidos.',
  'settings.consoleLogBufferTitle': 'Búfer de registros de consola',
  'settings.consoleLogBufferDescription':
    'Define cuántas líneas de registros de consola se mantendrán en memoria por servidor mientras está en ejecución.',
  'settings.linesToKeep': 'Líneas a mantener en memoria',
  'settings.useZeroToDisable': '(usa 0 para desactivar)',
  'settings.estimatedMemory': 'Uso estimado de memoria:',
  'settings.backupStorageTitle': 'Almacenamiento de copias de seguridad',
  'settings.backupStorageDescription':
    'Elige dónde almacena NaviServer las copias de seguridad: localmente en disco o en un proveedor compatible con S3 (AWS S3, Cloudflare R2, MinIO).',
  'settings.backupLocal': 'Local',
  'settings.backupS3': 'Compatible con S3',
  'settings.backupSave': 'Guardar almacenamiento',
  'settings.backupTest': 'Probar conexión',
  'settings.backupTesting': 'Probando...',
  'settings.sftpTitle': 'Servidor SFTP integrado',
  'settings.sftpDescription':
    'Permite a los usuarios autorizados explorar y transferir archivos de servidores por SFTP usando sus credenciales de NaviServer o claves públicas SSH.',
  'settings.sftpRunning': 'En ejecución',
  'settings.sftpStopped': 'Detenido',
  'settings.sftpEnable': 'Habilitar servidor SFTP integrado',
  'settings.sftpBindAddress': 'Dirección de enlace',
  'settings.sftpPort': 'Puerto SFTP',
  'settings.sftpSave': 'Guardar configuración SFTP',
  'settings.systemTitle': 'Sistema',
  'settings.systemDescription': 'Administra el proceso del demonio NaviServer.',
  'settings.restartDaemon': 'Reiniciar demonio',
  'settings.restarting': 'Reiniciando...',

  // Security
  'security.title': 'Seguridad',
  'security.subtitle':
    'Administra la autenticación en dos pasos, sesiones activas, claves API personales y claves públicas SSH para SFTP.',
  'security.loading': 'Cargando configuración de seguridad...',
  'security.twoFactorTitle': 'Autenticación en dos pasos (TOTP)',
  'security.activeSessionsTitle': 'Sesiones activas',
  'security.apiKeysTitle': 'Claves API personales',
  'security.sshKeysTitle': 'Claves SSH (para SFTP)',

  // Audit Logs / Webhooks / Tunnels
  'auditLogs.title': 'Registro de auditoría',
  'auditLogs.adminRequired':
    'Se requiere acceso de administrador para ver los registros globales de auditoría.',
  'webhooks.title': 'Webhooks',
  'webhooks.adminRequired':
    'Se requiere acceso de administrador para gestionar los webhooks globales.',
  'tunnels.title': 'Túneles',
  'tunnels.adminRequired':
    'Se requiere acceso de administrador para gestionar los túneles.',

  // Server Detail Tabs
  'serverTabs.ariaLabel': 'Secciones del servidor',
  'serverTabs.performance': 'Rendimiento',
  'serverTabs.overview': 'Resumen',
  'serverTabs.console': 'Consola',
  'serverTabs.files': 'Archivos',
  'serverTabs.players': 'Jugadores',
  'serverTabs.backups': 'Copias de seguridad',
  'serverTabs.schedules': 'Programaciones',
  'serverTabs.webhooks': 'Webhooks',
  'serverTabs.auditLogs': 'Auditoría',
  'serverTabs.settings': 'Configuración',
  'serverTabs.configuration': 'Configuración',
  'serverTabs.plugins': 'Plugins',
  'serverTabs.mods': 'Mods',

  // Egg Importer
  'eggImporter.button': 'Importar Egg de Pelican/Pterodactyl',
  'eggImporter.title': 'Importar Egg de Pelican / Pterodactyl',
  'eggImporter.description':
    'Pega o sube un archivo Egg de Pelican/Pterodactyl (.json o .yaml) para generar una vista previa de Game Recipe v2 para NaviServer.',
  'eggImporter.formatLabel': 'Formato de entrada',
  'eggImporter.formatAuto': 'Detección automática',
  'eggImporter.formatJson': 'JSON',
  'eggImporter.formatYaml': 'YAML',
  'eggImporter.uploadLabel': 'Subir archivo Egg (.json, .yaml, .yml)',
  'eggImporter.contentLabel': 'Contenido del Egg',
  'eggImporter.contentPlaceholder':
    'Pega aquí el JSON o YAML de un Egg de Pelican o Pterodactyl...',
  'eggImporter.convertButton': 'Convertir a Recipe v2',
  'eggImporter.converting': 'Convirtiendo...',
  'eggImporter.convertedFields': 'Campos convertidos',
  'eggImporter.warnings': 'Advertencias y pasos manuales',
  'eggImporter.recipePreview': 'Vista previa JSON de Game Recipe v2',
  'eggImporter.copyJson': 'Copiar JSON',
  'eggImporter.downloadJson': 'Descargar JSON',
  'eggImporter.emptyError': 'Primero pega o sube un archivo Egg.',
  'eggImporter.convertError': 'No se pudo convertir el archivo Egg.',
};
