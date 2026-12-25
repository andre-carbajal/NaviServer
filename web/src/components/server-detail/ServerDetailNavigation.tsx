import type { ReactNode } from 'react';

export interface ServerDetailNavigationItem {
  value: string;
  label: string;
  icon: ReactNode;
}

export function ServerDetailNavigation({
  active,
  items,
  onSelect,
  ariaLabel = 'Server sections',
}: {
  active: string;
  items: ServerDetailNavigationItem[];
  onSelect: (value: string) => void;
  ariaLabel?: string;
}) {
  return (
    <nav
      className="tw:order-[-1] tw:box-border tw:grid tw:h-fit tw:min-w-0 tw:grid-cols-2 tw:gap-2 tw:rounded-[14px] tw:border tw:border-border tw:bg-bg-card tw:p-2 tw:sm:grid-cols-4 tw:sm:p-2.5 tw:min-[1025px]:sticky tw:min-[1025px]:top-0 tw:min-[1025px]:order-none tw:min-[1025px]:flex tw:min-[1025px]:flex-col tw:max-[320px]:grid-cols-1"
      aria-label={ariaLabel}
    >
      {items.map((item) => (
        <button
          key={item.value}
          type="button"
          aria-current={active === item.value ? 'page' : undefined}
          className={`tw:flex tw:min-h-[40px] tw:w-full tw:min-w-0 tw:cursor-pointer tw:items-center tw:gap-2 tw:overflow-hidden tw:rounded-[10px] tw:border tw:border-transparent tw:bg-transparent tw:px-3 tw:py-2 tw:text-left tw:text-text-muted tw:[&_svg]:shrink-0 tw:max-[640px]:px-2.5 tw:max-[640px]:text-[0.9rem] ${active === item.value ? 'tw:!border-primary tw:!bg-[rgba(100,108,255,0.12)] tw:!text-white' : ''}`}
          onClick={() => onSelect(item.value)}
        >
          {item.icon}
          <span className="tw:min-w-0 tw:overflow-hidden tw:text-ellipsis tw:whitespace-nowrap">
            {item.label}
          </span>
        </button>
      ))}
    </nav>
  );
}
