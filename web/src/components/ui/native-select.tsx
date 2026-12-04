import * as React from 'react';
import { cn } from '@/lib/utils';

/**
 * 原生 select 的统一封装：高度/边框/焦点与 Input、SelectTrigger 共用同一组 token
 * （--control-h / --control-px / --control-radius），按密度自动切换 36px / 32px。
 * 仅在需要原生表单语义（react-hook-form register）或表格内轻量选择时使用。
 */
interface NativeSelectProps extends React.ComponentProps<'select'> {
  /** 表格内紧凑场景比默认高度少 4px（避免与原生 size 属性冲突）。 */
  selectSize?: 'sm' | 'default';
}

const NativeSelect = React.forwardRef<HTMLSelectElement, NativeSelectProps>(
  ({ className, selectSize = 'default', children, ...props }, ref) => (
    <select
      ref={ref}
      data-slot="native-select"
      className={cn(
        'h-[var(--control-h)] cursor-pointer rounded-[var(--control-radius)] border border-[var(--input)] bg-[var(--card)] px-[var(--control-px)] text-sm text-[var(--foreground)] shadow-none transition-colors hover:border-[var(--border-strong)] focus-visible:border-[var(--accent-text)] focus-visible:shadow-[var(--ring)] focus-visible:outline-none disabled:cursor-not-allowed disabled:opacity-50 aria-invalid:border-[var(--destructive)]',
        selectSize === 'sm' && 'h-[calc(var(--control-h)-4px)] text-xs',
        className,
      )}
      {...props}
    >
      {children}
    </select>
  ),
);
NativeSelect.displayName = 'NativeSelect';

export { NativeSelect };
