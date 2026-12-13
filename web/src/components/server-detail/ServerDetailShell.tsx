import type { ReactNode } from 'react';

export function ServerDetailShell({
  header,
  navigation,
  children,
  contentClassName = '',
}: {
  header: ReactNode;
  navigation: ReactNode;
  children: ReactNode;
  contentClassName?: string;
}) {
  return (
    <div className="tw:flex tw:h-full tw:min-w-0 tw:flex-col tw:gap-4">
      {header}
      <div className="tw:grid tw:min-h-0 tw:flex-1 tw:grid-cols-[minmax(0,1fr)_240px] tw:gap-4 tw:max-[1024px]:flex tw:max-[1024px]:flex-col tw:max-[1024px]:gap-2.5">
        <section
          className={`server-v2-content tw:min-h-0 tw:overflow-x-hidden tw:overflow-y-auto tw:pr-3 tw:max-[1024px]:flex tw:max-[1024px]:min-h-0 tw:max-[1024px]:flex-1 tw:max-[1024px]:flex-col tw:max-[1024px]:overflow-visible tw:max-[1024px]:pr-0 ${contentClassName}`.trim()}
        >
          {children}
        </section>
        {navigation}
      </div>
    </div>
  );
}
