import React from 'react';

export const INPUT_CLASS =
  'tw:box-border tw:w-full tw:rounded-lg tw:border tw:border-[var(--border-input)] tw:bg-[var(--bg-input)] tw:px-3 tw:py-2 tw:text-sm tw:text-text-main tw:outline-none tw:transition-colors tw:placeholder:text-text-muted tw:focus:border-primary tw:disabled:cursor-not-allowed tw:disabled:opacity-60';

export const CHECKBOX_CLASS =
  "tw:grid tw:h-4 tw:w-4 tw:shrink-0 tw:cursor-pointer tw:appearance-none tw:place-content-center tw:rounded tw:border tw:border-[var(--border-input)] tw:bg-[var(--bg-input)] tw:p-0 tw:transition-colors tw:before:flex tw:before:h-[0.65em] tw:before:w-[0.65em] tw:before:items-center tw:before:justify-center tw:before:leading-none tw:before:scale-0 tw:before:origin-center tw:before:content-['✓'] tw:before:text-[10px] tw:before:font-bold tw:before:text-white tw:checked:border-primary tw:checked:bg-primary tw:checked:before:scale-100 tw:focus-visible:outline-2 tw:focus-visible:outline-offset-2 tw:focus-visible:outline-primary tw:disabled:cursor-not-allowed tw:disabled:opacity-60";

export type FieldLabelProps = React.LabelHTMLAttributes<HTMLLabelElement>;

export const FieldLabel: React.FC<FieldLabelProps> = ({
  className = '',
  children,
  ...props
}) => (
  <label
    className={`tw:mb-1.5 tw:block tw:text-xs tw:font-medium tw:text-text-muted ${className}`.trim()}
    {...props}
  >
    {children}
  </label>
);

export type InputProps = React.InputHTMLAttributes<HTMLInputElement>;

export const Input = React.forwardRef<HTMLInputElement, InputProps>(
  ({ className = '', ...props }, ref) => (
    <input
      ref={ref}
      className={`${INPUT_CLASS} ${className}`.trim()}
      {...props}
    />
  ),
);
Input.displayName = 'Input';

export type SelectProps = React.SelectHTMLAttributes<HTMLSelectElement>;

export const Select = React.forwardRef<HTMLSelectElement, SelectProps>(
  ({ className = '', children, ...props }, ref) => (
    <select
      ref={ref}
      className={`${INPUT_CLASS} ${className}`.trim()}
      {...props}
    >
      {children}
    </select>
  ),
);
Select.displayName = 'Select';

export type TextareaProps = React.TextareaHTMLAttributes<HTMLTextAreaElement>;

export const Textarea = React.forwardRef<HTMLTextAreaElement, TextareaProps>(
  ({ className = '', ...props }, ref) => (
    <textarea
      ref={ref}
      className={`${INPUT_CLASS} ${className}`.trim()}
      {...props}
    />
  ),
);
Textarea.displayName = 'Textarea';

export interface CheckboxProps extends Omit<
  React.InputHTMLAttributes<HTMLInputElement>,
  'type'
> {
  label?: React.ReactNode;
  wrapperClassName?: string;
}

export const Checkbox = React.forwardRef<HTMLInputElement, CheckboxProps>(
  ({ className = '', label, wrapperClassName = '', ...props }, ref) => {
    const input = (
      <input
        ref={ref}
        type="checkbox"
        className={`${CHECKBOX_CLASS} ${className}`.trim()}
        {...props}
      />
    );

    if (label === undefined) {
      return input;
    }

    return (
      <label
        className={`tw:inline-flex tw:cursor-pointer tw:items-center tw:gap-2 tw:text-sm tw:text-text-main ${wrapperClassName}`.trim()}
      >
        {input}
        <span>{label}</span>
      </label>
    );
  },
);
Checkbox.displayName = 'Checkbox';
