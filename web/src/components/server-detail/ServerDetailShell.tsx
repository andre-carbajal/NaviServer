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
    <div className="tw:flex tw:min-w-0 tw:flex-col tw:gap-4">
      {header}
      <div className="tw:grid tw:min-w-0 tw:grid-cols-[minmax(0,1fr)_240px] tw:items-start tw:gap-4 tw:max-[1024px]:flex tw:max-[1024px]:flex-col tw:max-[1024px]:gap-2.5">
        <section
          className={`server-v2-content tw:min-w-0 tw:max-[1024px]:flex tw:max-[1024px]:flex-col ${contentClassName}`.trim()}
        >
          {children}
        </section>
        {navigation}
      </div>
    </div>
  );
}
