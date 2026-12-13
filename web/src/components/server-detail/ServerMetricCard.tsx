import type { ReactNode } from 'react';

export function ServerMetricCard({
  icon,
  title,
  children,
}: {
  icon: ReactNode;
  title: string;
  children: ReactNode;
}) {
  return (
    <div className="tw:box-border tw:flex tw:min-h-0 tw:min-w-0 tw:flex-col tw:gap-1 tw:rounded-[14px] tw:border tw:border-border tw:bg-bg-card tw:p-3">
      <div className="tw:inline-flex tw:items-center tw:gap-1.5 tw:text-[0.95rem] tw:font-semibold tw:leading-[1.2] tw:text-text-muted">
        {icon} {title}
      </div>
      <div className="tw:text-[1.05rem] tw:font-bold tw:leading-[1.15] tw:tracking-[-0.01em]">
        {children}
      </div>
    </div>
  );
}
