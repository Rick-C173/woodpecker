import * as React from 'react';
import { cn } from '@/lib/utils';

/** shadcn/ui Input（对齐设计系统：--input 边界 ≥3:1，焦点 = 实色边框 + 2px 强调环）。 */
const Input = React.forwardRef<HTMLInputElement, React.ComponentProps<'input'>>(
  ({ className, type = 'text', ...props }, ref) => (
    <input
      ref={ref}
      type={type}
      className={cn(
        'flex h-[var(--control-h)] w-full rounded-[var(--control-radius)] border border-[var(--input)] bg-[var(--card)] px-[var(--control-px)] py-1 text-sm text-[var(--foreground)] shadow-none transition-colors placeholder:text-[var(--faint)] focus-visible:border-[var(--accent-text)] focus-visible:shadow-[var(--ring)] focus-visible:outline-none disabled:cursor-not-allowed disabled:opacity-50',
        className,
      )}
      {...props}
    />
  ),
);
Input.displayName = 'Input';

export { Input };
