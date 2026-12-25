import React from 'react';

type CardPadding = 'none' | 'sm' | 'md' | 'lg';

export interface CardProps extends React.HTMLAttributes<HTMLElement> {
  as?: 'div' | 'section' | 'article';
  padding?: CardPadding;
}

const paddingClasses: Record<CardPadding, string> = {
  none: '',
  sm: 'tw:p-4',
  md: 'tw:p-5',
  lg: 'tw:p-6',
};

export const Card: React.FC<CardProps> = ({
  as: Component = 'div',
  padding = 'md',
  className = '',
  children,
  ...props
}) => (
  <Component
    className={`tw:rounded-xl tw:border tw:border-border tw:bg-bg-card ${paddingClasses[padding]} ${className}`.trim()}
    {...props}
  >
    {children}
  </Component>
);
