import type { OfficialPluginPlatform } from '../../types/plugins';

function OSIcon({ os }: { os: string }) {
  switch (os.toLowerCase()) {
    case 'linux':
      return (
        <svg
          width="13"
          height="13"
          viewBox="0 0 24 24"
          fill="currentColor"
          aria-hidden="true"
          className="tw:shrink-0 tw:text-text-main"
        >
          <path d="M12 2c-2.2 0-3.7 1.8-3.7 4.2 0 .9.2 1.8.5 2.6-.9 1.2-2.2 3.1-2.5 5.2-.2 1.5.2 2.8.9 3.7-.7.4-1.2 1-1.2 1.7 0 1 1 1.6 2.5 1.6 1 0 1.9-.3 2.5-.8.3.1.7.1 1 .1s.7 0 1-.1c.6.5 1.5.8 2.5.8 1.5 0 2.5-.6 2.5-1.6 0-.7-.5-1.3-1.2-1.7.7-.9 1.1-2.2.9-3.7-.3-2.1-1.6-4-2.5-5.2.3-.8.5-1.7.5-2.6C15.7 3.8 14.2 2 12 2zm-1.4 3.5a.7.7 0 1 1 0 1.4.7.7 0 0 1 0-1.4zm2.8 0a.7.7 0 1 1 0 1.4.7.7 0 0 1 0-1.4zM12 7.5c.8 0 1.5.5 1.5 1s-.7 1-1.5 1-1.5-.5-1.5-1 .7-1 1.5-1zm0 3.2c1.6 0 2.8 2.2 2.8 4.7 0 1.4-.7 2.6-2.8 2.6s-2.8-1.2-2.8-2.6c0-2.5 1.2-4.7 2.8-4.7z" />
        </svg>
      );
    case 'darwin':
    case 'macos':
      return (
        <svg
          width="13"
          height="13"
          viewBox="0 0 24 24"
          fill="currentColor"
          aria-hidden="true"
          className="tw:shrink-0 tw:text-text-main"
        >
          <path d="M16.365 1.43c0 1.14-.493 2.27-1.177 3.08-.744.9-1.99 1.57-2.987 1.57-.12 0-.23-.02-.3-.03-.01-.06-.04-.22-.04-.39 0-1.15.572-2.27 1.206-2.98.804-.94 2.142-1.64 3.248-1.68.03.13.05.28.05.43zm4.565 15.71c-.03.07-.463 1.58-1.518 3.12-.945 1.34-1.94 2.71-3.43 2.71-1.517 0-1.9-.88-3.63-.88-1.698 0-2.302.91-3.67.91-1.377 0-2.332-1.26-3.428-2.8-1.287-1.82-2.323-4.63-2.323-7.28 0-4.28 2.797-6.55 5.552-6.55 1.448 0 2.675.95 3.6.95.865 0 2.222-1.01 3.902-1.01.613 0 2.886.06 4.374 2.19-.13.09-2.383 1.37-2.383 4.19 0 3.26 2.854 4.42 2.955 4.45z" />
        </svg>
      );
    case 'windows':
      return (
        <svg
          width="13"
          height="13"
          viewBox="0 0 24 24"
          fill="currentColor"
          aria-hidden="true"
          className="tw:shrink-0 tw:text-text-main"
        >
          <path d="M3 5.5 10.5 4.4v7.1H3V5.5zm8.6-1.3L21 2.8v8.7h-9.4V4.2zM3 12.6h7.5v7.1L3 18.6v-6zm8.6 0H21v8.6l-9.4-1.4v-7.2z" />
        </svg>
      );
    default:
      return <span className="tw:font-semibold">{os}</span>;
  }
}

export function PlatformBadges({
  platforms,
}: {
  platforms: OfficialPluginPlatform[];
}) {
  if (!platforms.length) return null;
  return (
    <div className="tw:flex tw:flex-wrap tw:items-center tw:gap-1.5">
      {platforms.map((platform) => {
        const label = `${platform.os}/${platform.arch}`;
        return (
          <span
            key={label}
            title={label}
            aria-label={label}
            className="tw:inline-flex tw:items-center tw:gap-1.5 tw:rounded-md tw:border tw:border-border tw:bg-[var(--bg-elevated)] tw:px-2 tw:py-0.5 tw:font-mono tw:text-xs tw:text-text-muted"
          >
            <OSIcon os={platform.os} />
            <span>{platform.arch}</span>
          </span>
        );
      })}
    </div>
  );
}
