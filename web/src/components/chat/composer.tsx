/**
 * 输入浮岛（v3，设计文档 §5.4）：大圆角 24、surface 底、shadow-pop；
 * Enter 发送、Shift+Enter 换行；流式期间禁用输入、发送钮变停止。
 * context 插槽：浮岛上方一行上下文胶囊（知识库 / 模型选择）。
 */

import { useState, type KeyboardEvent, type ReactNode } from 'react';
import { ArrowUp, Square } from 'lucide-react';
import { cn } from '@/lib/utils';

const MAX_CONTENT_LENGTH = 4000; // 后端契约：提问内容 ≤4000 字符

export interface ChatComposerProps {
  streaming: boolean;
  disabled?: boolean;
  autoFocus?: boolean;
  placeholder?: string;
  /** 浮岛上方上下文条（知识库/模型胶囊等） */
  context?: ReactNode;
  onSend: (content: string) => void;
  onStop: () => void;
}

export function ChatComposer({
  streaming,
  disabled = false,
  autoFocus = false,
  placeholder,
  context,
  onSend,
  onStop,
}: ChatComposerProps) {
  const [value, setValue] = useState('');
  const canSend = !streaming && !disabled && value.trim().length > 0;

  const send = () => {
    const content = value.trim();
    if (!canSend || content.length === 0) return;
    onSend(content);
    setValue('');
  };

  const handleKeyDown = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (e.key === 'Enter' && !e.shiftKey && !e.nativeEvent.isComposing) {
      e.preventDefault();
      send();
    }
  };

  return (
    <div className="sticky bottom-0 w-full bg-[linear-gradient(to_top,var(--background)_62%,transparent)] px-6 pb-4 pt-6 sm:px-10">
      <div className="mx-auto w-full max-w-[840px]">
        {context ? <div className="mb-2.5 flex flex-wrap items-center gap-2">{context}</div> : null}
        <div
          className={cn(
            'rounded-[var(--radius-island)] border bg-[var(--surface)] px-4 pb-2 pt-3 shadow-[var(--shadow-pop)] transition-colors',
            'focus-within:border-[var(--border-strong)]',
          )}
          data-testid="chat-composer"
        >
          <textarea
            value={value}
            onChange={(e) => setValue(e.target.value)}
            onKeyDown={handleKeyDown}
            disabled={streaming || disabled}
            autoFocus={autoFocus}
            rows={1}
            maxLength={MAX_CONTENT_LENGTH}
            placeholder={
              placeholder ?? (streaming ? '回答生成中…' : '输入问题，Enter 发送…')
            }
            className="block min-h-[26px] w-full resize-none bg-transparent text-[15px] leading-[1.7] text-[var(--foreground)] outline-none placeholder:text-[var(--faint)]"
            aria-label="提问输入"
            data-testid="chat-input"
          />
          <div className="mt-1.5 flex items-center gap-1.5">
            <span className="min-w-0 flex-1 truncate text-[11.5px] text-[var(--faint)]">
              {value.length > 0 ? `${value.length}/${MAX_CONTENT_LENGTH}` : 'Enter 发送 · Shift+Enter 换行'}
            </span>
            {streaming ? (
              <button
                type="button"
                onClick={onStop}
                title="停止生成（已生成部分将保留）"
                aria-label="停止生成"
                data-testid="chat-stop"
                className="flex size-8 flex-none items-center justify-center rounded-full border border-[var(--border-strong)] text-[var(--muted)] transition-colors hover:bg-[var(--surface-2)] hover:text-[var(--foreground)]"
              >
                <Square className="size-3.5" aria-hidden="true" />
              </button>
            ) : (
              <button
                type="button"
                onClick={send}
                disabled={!canSend}
                title="发送"
                aria-label="发送"
                data-testid="chat-send"
                className="flex size-8 flex-none items-center justify-center rounded-full bg-[var(--accent-action)] text-white transition-colors hover:bg-[var(--accent-action-hover)] disabled:opacity-35"
              >
                <ArrowUp className="size-4" aria-hidden="true" />
              </button>
            )}
          </div>
        </div>
      </div>
    </div>
  );
}
