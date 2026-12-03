/**
 * 对话模型选择器（一期）：输入框内 chip + 分组弹层（系统模型 / 我的模型）。
 * 只负责展示与回调；选择态与目录由 useChatModelSelection 提供。
 */

import { useNavigate } from 'react-router-dom';
import { Check, ChevronDown, Settings2, Sparkles, UserRound } from 'lucide-react';
import type { UseQueryResult } from '@tanstack/react-query';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu';
import type { ChatModelCatalog, ChatModelItem } from '@/hooks/use-chat-models';
import { cn } from '@/lib/utils';

export interface ModelSelectorProps {
  catalog: UseQueryResult<ChatModelCatalog>;
  selectedId: number | null;
  selected: ChatModelItem | null;
  onChange: (id: number) => void;
  disabled?: boolean;
}

export function ModelSelector({
  catalog,
  selectedId,
  selected,
  onChange,
  disabled = false,
}: ModelSelectorProps) {
  const navigate = useNavigate();
  const system = catalog.data?.system ?? [];
  const mine = catalog.data?.mine ?? [];
  const label = selected?.model_name ?? (catalog.isPending ? '模型加载中…' : '默认模型');

  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <button
          type="button"
          disabled={disabled}
          data-testid="model-selector"
          aria-label="选择对话模型"
          className="inline-flex h-8 max-w-full items-center gap-1.5 rounded-full border border-[var(--border)] bg-[var(--card)] px-3 text-xs text-[var(--muted)] transition-colors hover:border-[var(--border-strong)] hover:bg-[var(--hover-bg)] hover:text-[var(--foreground)] disabled:cursor-not-allowed disabled:opacity-50"
        >
          {selected?.owner === 'user' ? (
            <UserRound className="size-3.5 shrink-0" aria-hidden="true" />
          ) : (
            <Sparkles className="size-3.5 shrink-0" aria-hidden="true" />
          )}
          <span className="truncate">{label}</span>
          {selected?.owner === 'user' ? (
            <span className="rounded-full bg-[var(--accent-weak)] px-1.5 py-0.5 text-[10px] font-medium text-[var(--accent-text)]">
              我的
            </span>
          ) : null}
          <ChevronDown className="size-3.5 shrink-0 opacity-60" aria-hidden="true" />
        </button>
      </DropdownMenuTrigger>

      <DropdownMenuContent align="end" className="w-72">
        <DropdownMenuLabel className="text-[11px] uppercase tracking-wide text-[var(--faint)]">
          系统模型
        </DropdownMenuLabel>
        {system.length === 0 ? (
          <p className="px-2 py-1.5 text-xs text-[var(--faint)]">管理员尚未配置系统模型</p>
        ) : (
          system.map((m) => (
            <ModelItem key={m.id} item={m} active={m.id === selectedId} onSelect={onChange} />
          ))
        )}

        <DropdownMenuSeparator />
        <DropdownMenuLabel className="text-[11px] uppercase tracking-wide text-[var(--faint)]">
          我的模型
        </DropdownMenuLabel>
        {mine.length === 0 ? (
          <p className="px-2 py-1.5 text-xs text-[var(--faint)]">
            还没有自定义模型，添加后仅自己可用
          </p>
        ) : (
          mine.map((m) => (
            <ModelItem key={m.id} item={m} active={m.id === selectedId} onSelect={onChange} />
          ))
        )}

        <DropdownMenuSeparator />
        <DropdownMenuItem onSelect={() => navigate('/settings/models')}>
          <Settings2 aria-hidden="true" />
          管理我的模型
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

function ModelItem({
  item,
  active,
  onSelect,
}: {
  item: ChatModelItem;
  active: boolean;
  onSelect: (id: number) => void;
}) {
  return (
    <DropdownMenuItem
      onSelect={() => onSelect(item.id ?? 0)}
      className={cn('items-start gap-2', active && 'text-[var(--accent-text)]')}
    >
      <Check
        className={cn('mt-0.5 shrink-0', active ? 'opacity-100' : 'opacity-0')}
        aria-hidden="true"
      />
      <span className="min-w-0 flex-1">
        <span className="block truncate font-medium">{item.model_name}</span>
        <span className="block truncate text-[11px] text-[var(--faint)]">
          {item.service_name}
          {item.is_default ? ' · 默认' : ''}
        </span>
      </span>
    </DropdownMenuItem>
  );
}
