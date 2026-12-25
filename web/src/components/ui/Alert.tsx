import React from 'react';

export type AlertVariant = 'error' | 'success' | 'warning' | 'info';

export interface AlertProps extends React.HTMLAttributes<HTMLDivElement> {
  variant?: AlertVariant;
}

const variantClasses: Record<AlertVariant, string> = {
  error:
    'tw:border-red-500/30 tw:bg-red-500/10 tw:text-[var(--badge-red-text)]',
  success:
    'tw:border-emerald-500/30 tw:bg-emerald-500/10 tw:text-[var(--badge-emerald-text)]',
  warning:
    'tw:border-amber-500/30 tw:bg-amber-500/10 tw:text-[var(--badge-amber-text)]',
  info: 'tw:border-primary/30 tw:bg-primary/10 tw:text-text-main',
};

export const Alert: React.FC<AlertProps> = ({
  variant = 'error',
  className = '',
  role,
  children,
  ...props
}) => {
  const defaultRole =
    variant === 'error' || variant === 'warning' ? 'alert' : 'status';

  return (
    <div
      role={role ?? defaultRole}
      className={`tw:rounded-lg tw:border tw:px-3.5 tw:py-2.5 tw:text-sm ${variantClasses[variant]} ${className}`.trim()}
      {...props}
    >
      {children}
    </div>
  );
};
