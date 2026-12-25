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
      <div className="tw:flex tw:min-w-0 tw:flex-col tw:gap-2.5 tw:min-[1025px]:grid tw:min-[1025px]:grid-cols-[minmax(0,1fr)_240px] tw:min-[1025px]:items-start tw:min-[1025px]:gap-4">
        <section
          className={`server-v2-content tw:w-full tw:min-w-0 ${contentClassName}`.trim()}
        >
          {children}
        </section>
        {navigation}
      </div>
    </div>
  );
}
