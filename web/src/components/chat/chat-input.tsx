/**
 * ChatInput：提问输入（受控 textarea，非 RHF 表单——架构 §1.4）。
 * Enter 发送、Shift+Enter 换行；流式期间禁用输入、发送按钮变「停止」（正方形图标）。
 * variant='hero'：问答首页/空会话的大输入卡片（无底部分隔线，独立描边容器）。
 */

import { useState, type KeyboardEvent, type ReactNode } from 'react';
import { ArrowUp, Square } from 'lucide-react';
import { Button } from '@/components/ui/button';
import { Textarea } from '@/components/ui/textarea';
import { cn } from '@/lib/utils';

export interface ChatInputProps {
  /** 流式进行中：输入禁用、显示停止按钮 */
  streaming: boolean;
  disabled?: boolean;
  /** 挂载即聚焦（问答首页 / 未选会话） */
  autoFocus?: boolean;
  /** 覆盖默认占位文案 */
  placeholder?: string;
  /** bar=底部输入条（默认）；hero=独立输入卡片（首页） */
  variant?: 'bar' | 'hero';
  /** 输入框下方工具区（如模型选择器） */
  toolbar?: ReactNode;
  onSend: (content: string) => void;
  onStop: () => void;
}

const MAX_CONTENT_LENGTH = 4000; // 后端契约：提问内容 ≤4000 字符

export function ChatInput({
  streaming,
  disabled = false,
  autoFocus = false,
  placeholder,
  variant = 'bar',
  toolbar,
  onSend,
  onStop,
}: ChatInputProps) {
  const [value, setValue] = useState('');
  const isHero = variant === 'hero';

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
    <div className={isHero ? 'w-full' : 'border-t border-[var(--border)] bg-[var(--card)] px-4 py-3'}>
      <div
        className={cn(
          'mx-auto w-full',
          isHero
            ? 'rounded-[var(--radius-lg)] border border-[var(--border-strong)] bg-[var(--card)] p-2 shadow-[var(--shadow)] transition-colors focus-within:border-[var(--accent-text)]'
            : 'max-w-3xl',
        )}
      >
        <div className="flex w-full items-end gap-2">
          <Textarea
            value={value}
            onChange={(e) => setValue(e.target.value)}
            onKeyDown={handleKeyDown}
            disabled={streaming || disabled}
            autoFocus={autoFocus}
            rows={2}
            maxLength={MAX_CONTENT_LENGTH}
            placeholder={
              placeholder ??
              (streaming ? '回答生成中…' : '向知识库提问（Enter 发送，Shift+Enter 换行）')
            }
            className={cn(
              'max-h-40 min-h-[44px] flex-1 resize-none',
              isHero &&
                'border-0 bg-transparent shadow-none focus-visible:border-transparent focus-visible:shadow-none',
            )}
            aria-label="提问输入"
            data-testid="chat-input"
          />
          {streaming ? (
            <Button
              variant="outline"
              size="icon"
              onClick={onStop}
              title="停止生成（已生成部分将保留）"
              aria-label="停止生成"
              data-testid="chat-stop"
              className="size-11 flex-none"
            >
              <Square aria-hidden="true" />
            </Button>
          ) : (
            <Button
              size="icon"
              onClick={send}
              disabled={!canSend}
              title="发送"
              aria-label="发送"
              data-testid="chat-send"
              className="size-11 flex-none"
            >
              <ArrowUp aria-hidden="true" />
            </Button>
          )}
        </div>
        {toolbar ? (
          <div className="mt-1.5 flex flex-wrap items-center justify-end gap-2">{toolbar}</div>
        ) : null}
        {value.length > 0 ? (
          <p className="mt-1 text-right text-[11px] text-[var(--faint)]">
            {value.length}/{MAX_CONTENT_LENGTH}
          </p>
        ) : null}
      </div>
    </div>
  );
}
