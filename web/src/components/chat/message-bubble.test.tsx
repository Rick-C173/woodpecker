// @vitest-environment jsdom
/**
 * MessageBubble 引用接线（P0-1，md/P0修复方案.md §1）：
 * chip 点击随 seq 传出**本条消息**的归一化引用列表；interrupted 消息不渲染引用区。
 * Markdown 依赖 shiki 动态加载，此处 mock 掉（映射逻辑由 chat-events.test.ts 覆盖）。
 */

import { fireEvent, render } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { describe, expect, it, vi } from 'vitest';
import { MessageBubble } from './message-bubble';
import type { MessageItem } from '@/hooks/use-chat';
import type { RawCitation } from '@/lib/chat-events';

vi.mock('@/components/shared/markdown', () => ({
  Markdown: (props: { content?: string }) => <div data-testid="md-mock">{props.content}</div>,
}));

function msg(over: Partial<MessageItem>): MessageItem {
  return {
    id: 11,
    role: 'assistant',
    content: '正文引用 [2] 与 [4]。',
    interrupted: false,
    completion_tokens: 0,
    created_at: '2026-11-28T00:00:00Z',
    citations: [],
    ...over,
  } as MessageItem;
}

const citations: RawCitation[] = [
  { seq: 1, document_id: 1, file_path: 'a.go', line_start: 9, line_end: 16, snippet: 'A' },
  { seq: 2, document_id: 2, heading_path: 'README > 安装', snippet: 'B' },
];

const baseProps = {
  onRegenerate: vi.fn(),
  onContinue: vi.fn(),
  onFeedback: vi.fn(),
  onRevokeFeedback: vi.fn(),
  busy: false,
};

describe('MessageBubble 引用接线（P0-1）', () => {
  it('chip 点击：随 seq 传出本条消息的完整归一化引用（而非只传 seq）', () => {
    const onCitationClick = vi.fn();
    const { getByTestId } = render(
      <MemoryRouter>
        <MessageBubble
          kbId={1}
          message={msg({ citations })}
          onCitationClick={onCitationClick}
          {...baseProps}
        />
      </MemoryRouter>,
    );
    const buttons = getByTestId('citation-chips').querySelectorAll('button');
    expect(buttons.length).toBe(2);
    fireEvent.click(buttons[0]);
    expect(onCitationClick).toHaveBeenCalledTimes(1);
    expect(onCitationClick).toHaveBeenCalledWith(1, [
      {
        seq: 1,
        source_index: 0,
        document_id: 1,
        file_path: 'a.go',
        line_start: 9,
        line_end: 16,
        heading_path: null,
        source_url: null,
        snippet: 'A',
      },
      {
        seq: 2,
        source_index: 0,
        document_id: 2,
        file_path: null,
        line_start: null,
        line_end: null,
        heading_path: 'README > 安装',
        source_url: null,
        snippet: 'B',
      },
    ]);
  });

  it('interrupted 消息显示继续生成按钮，点击回调携带消息', () => {
    const onContinue = vi.fn();
    const { getByTestId } = render(
      <MemoryRouter>
        <MessageBubble
          kbId={1}
          message={msg({ interrupted: true })}
          onCitationClick={vi.fn()}
          {...baseProps}
          onContinue={onContinue}
        />
      </MemoryRouter>,
    );
    fireEvent.click(getByTestId('continue-button'));
    expect(onContinue).toHaveBeenCalledTimes(1);
    expect(onContinue.mock.calls[0][0]).toMatchObject({ id: 11, interrupted: true });
  });

  it('interrupted 消息：不渲染引用区，不产生引用点击', () => {
    const onCitationClick = vi.fn();
    const { container } = render(
      <MemoryRouter>
        <MessageBubble
          kbId={1}
          message={msg({ interrupted: true, citations })}
          onCitationClick={onCitationClick}
          {...baseProps}
        />
      </MemoryRouter>,
    );
    expect(container.querySelector('[data-testid="interrupted-tag"]')).not.toBeNull();
    expect(container.querySelector('[data-testid="citation-chips"]')).toBeNull();
  });
});
