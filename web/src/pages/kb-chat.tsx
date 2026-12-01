/**
 * 聊天页（F5 核心，/kbs/:kbId/chat 与 /kbs/:kbId/chat/:cId 复用）：
 * - 左侧：会话列表侧栏（标题 + 相对时间、新建、重命名 inline 编辑、删除二次确认）；
 * - 右侧：消息历史 + SSE 流式问答（chatStore 状态机驱动，use-chat 消费 lib/sse.ts）；
 * - 引用抽屉（uiStore 开关 + 聚焦 seq）；点踩 dialog（4 原因单选可撤销）；
 * - 页面切换 / 会话切换：abort 进行中的流（interrupted 落库，服务端权威数据回填）。
 */

import { useEffect, useRef, useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import {
  ArrowLeft,
  ChevronRight,
  MessageSquarePlus,
  MessagesSquare,
  PanelLeftOpen,
  Pencil,
  Trash2,
  X,
} from 'lucide-react';
import { toast } from 'sonner';
import { ChatInput } from '@/components/chat/chat-input';
import { ChatWindow } from '@/components/chat/chat-window';
import { CitationsDrawer } from '@/components/chat/citations-drawer';
import { FeedbackDialog } from '@/components/chat/feedback-dialog';
import { ConfirmDialog } from '@/components/shared/confirm-dialog';
import { useKbDetail } from '@/hooks/use-kbs';
import { useDebouncedValue } from '@/hooks/use-debounced-value';
import { QueryBoundary } from '@/components/states/query-boundary';
import { EmptyState } from '@/components/states/empty-state';
import { Skeleton } from '@/components/ui/skeleton';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import {
  type ConversationItem,
  useChatStream,
  useConversationDetail,
  useConversations,
  useCreateConversation,
  useDeleteConversation,
  useRenameConversation,
  useSetFeedback,
  useUnsetFeedback,
} from '@/hooks/use-chat';
import type { FeedbackReason } from '@/lib/chat-events';
import { normalizeCitations } from '@/lib/chat-events';
import { fromNow } from '@/lib/time';
import { cn } from '@/lib/utils';
import { type Citation, useChatStore, useChatStreamView } from '@/stores/chat-store';
import { useUiStore } from '@/stores/ui-store';

function toastError(e: unknown): void {
  toast.error(e instanceof Error ? e.message : '操作失败，请稍后重试');
}

/* ---------------------- 会话列表：搜索 + 时间分组（Slack 式） ---------------------- */

type TimeGroup = 'today' | 'yesterday' | 'week' | 'earlier';
const GROUP_ORDER: TimeGroup[] = ['today', 'yesterday', 'week', 'earlier'];
const GROUP_LABELS: Record<TimeGroup, string> = {
  today: '今天',
  yesterday: '昨天',
  week: '7 天内',
  earlier: '更早',
};

/** 按最近更新时间归组（本地时区自然日边界）。 */
function timeGroup(iso: string | null | undefined): TimeGroup {
  if (!iso) return 'earlier';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return 'earlier';
  const now = new Date();
  const startOfToday = new Date(now.getFullYear(), now.getMonth(), now.getDate()).getTime();
  const day = 86_400_000;
  if (d.getTime() >= startOfToday) return 'today';
  if (d.getTime() >= startOfToday - day) return 'yesterday';
  if (d.getTime() >= startOfToday - 7 * day) return 'week';
  return 'earlier';
}

/** 会话列表项：标题 + 相对时间；hover 出现重命名/删除；inline 重命名输入。 */
function ConversationListItem({
  conversation,
  active,
  editing,
  onStartEdit,
  onCancelEdit,
  onCommitRename,
  onDelete,
}: {
  conversation: ConversationItem;
  active: boolean;
  editing: boolean;
  onStartEdit: () => void;
  onCancelEdit: () => void;
  onCommitRename: (title: string) => void;
  onDelete: () => void;
}) {
  const [draft, setDraft] = useState(conversation.title ?? '');
  const inputRef = useRef<HTMLInputElement | null>(null);

  // 进入编辑态时聚焦
  useEffect(() => {
    if (editing) inputRef.current?.focus();
  }, [editing]);

  if (editing) {
    return (
      <div className="flex items-center gap-1 px-1.5 py-1">
        <input
          ref={inputRef}
          value={draft}
          onChange={(e) => setDraft(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter' && !e.nativeEvent.isComposing) {
              const title = draft.trim();
              if (title.length > 0) onCommitRename(title);
              else onCancelEdit();
            } else if (e.key === 'Escape') {
              onCancelEdit();
            }
          }}
          className="h-8 w-full rounded-[var(--radius)] border border-[var(--border-strong)] bg-[var(--card)] px-2 text-[13px] outline-none"
          aria-label="会话名称"
        />
        <button
          type="button"
          className="flex size-7 flex-none cursor-pointer items-center justify-center rounded-[var(--radius)] text-[var(--muted)] transition-colors hover:bg-[var(--primary-soft)] hover:text-[var(--primary)] focus-visible:outline focus-visible:outline-2 focus-visible:outline-[var(--primary)]"
          onClick={() => onCancelEdit()}
          aria-label="取消重命名"
        >
          <X className="size-3.5" aria-hidden="true" />
        </button>
      </div>
    );
  }

  return (
    <div
      className={cn(
        'group relative rounded-[var(--radius)] focus-visible:outline focus-visible:outline-2 focus-visible:outline-[var(--accent-text)]',
        active && 'ring-1 ring-[var(--border-strong)]',
      )}
    >
      <span className="absolute inset-0 rounded-[var(--radius)]" aria-hidden="true" />
      <div
        className={cn(
          'flex h-9 items-center gap-2 rounded-[var(--radius)] px-3 transition-colors',
          active
            ? 'bg-[var(--primary-soft)] text-[var(--primary)]'
            : 'text-[var(--muted)] hover:bg-[var(--primary-soft)]',
        )}
      >
        <MessagesSquare className="size-4 flex-none" aria-hidden="true" />
        <span className="min-w-0 flex-1 truncate text-[13px]" title={conversation.title ?? ''}>
          {conversation.title ?? '新会话'}
        </span>
        <span className="flex-none text-[11px] tabular-nums text-[var(--faint)] group-hover:hidden">
          {fromNow(conversation.updated_at) || ''}
        </span>
        {/* 操作常驻渲染（P1-1）：低调显示，hover/focus-in 提亮——不再依赖 display:none 的 hover-only */}
        <span className="flex flex-none items-center gap-0.5 opacity-0 transition-opacity focus-within:opacity-100 group-hover:opacity-100">
          <button
            type="button"
            className="flex size-7 cursor-pointer items-center justify-center rounded text-[var(--muted)] transition-colors hover:bg-[var(--primary-soft)] hover:text-[var(--primary)] focus-visible:opacity-100 focus-visible:outline focus-visible:outline-2 focus-visible:outline-[var(--accent-text)]"
            onClick={onStartEdit}
            title="重命名"
            aria-label={`重命名会话 ${conversation.title ?? ''}`}
          >
            <Pencil className="size-3.5" aria-hidden="true" />
          </button>
          <button
            type="button"
            className="flex size-7 cursor-pointer items-center justify-center rounded text-[var(--muted)] transition-colors hover:bg-[var(--destructive-soft)] hover:text-[var(--destructive)] focus-visible:opacity-100 focus-visible:outline focus-visible:outline-2 focus-visible:outline-[var(--accent-text)]"
            onClick={onDelete}
            title="删除会话"
            aria-label={`删除会话 ${conversation.title ?? ''}`}
          >
            <Trash2 className="size-3.5" aria-hidden="true" />
          </button>
        </span>
      </div>
    </div>
  );
}

export function KbChatPage() {
  const { kbId, cId } = useParams();
  const navigate = useNavigate();
  const kbIdNum = Number(kbId);
  const cIdNum = Number(cId ?? 0);
  const kbValid = Number.isFinite(kbIdNum) && kbIdNum > 0;
  const convSelected = Number.isFinite(cIdNum) && cIdNum > 0;

  const view = useChatStreamView();
  const drawerOpen = useUiStore((s) => s.citationsDrawerOpen);
  const drawerSeq = useUiStore((s) => s.citationsSeq);
  const openCitation = useUiStore((s) => s.openCitation);
  const closeCitationsDrawer = useUiStore((s) => s.closeCitationsDrawer);

  const kbDetail = useKbDetail(kbIdNum);
  const conversations = useConversations(kbIdNum, kbValid);
  const [convSearch, setConvSearch] = useState('');
  const debouncedConvSearch = useDebouncedValue(convSearch.trim().toLowerCase(), 200);
  const detail = useConversationDetail(cIdNum, convSelected);

  const createConv = useCreateConversation(kbIdNum);
  const deleteConv = useDeleteConversation(kbIdNum);
  const renameConv = useRenameConversation(kbIdNum);
  const setFeedback = useSetFeedback(cIdNum);
  const unsetFeedback = useUnsetFeedback(cIdNum);
  const { send, stop } = useChatStream(kbIdNum, cIdNum);

  const [editingId, setEditingId] = useState<number | null>(null);
  const [pendingDelete, setPendingDelete] = useState<ConversationItem | null>(null);
  // P0-1：<md 屏会话列表为 off-canvas 抽屉
  const [convSidebarOpen, setConvSidebarOpen] = useState(false);
  const [feedbackTarget, setFeedbackTarget] = useState<{
    id: number;
    feedback: { reason?: number; comment?: string } | null;
  } | null>(null);
  // P0-1：抽屉数据源随消息——点击行内徽标 / chip 时由消息自带引用写入（见 handleCitationClick）
  const [drawerSource, setDrawerSource] = useState<Citation[] | null>(null);

  // 会话切换：重置 chatStore 瞬态；离开页面 / 切换会话时 abort 进行中的流（interrupted）
  useEffect(() => {
    useChatStore.getState().reset();
    setDrawerSource(null);
    closeCitationsDrawer();
    return () => {
      const s = useChatStore.getState();
      if (s.status === 'streaming') s.stop();
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [cIdNum]);

  // P0-1：引用点击统一入口——记下本次数据源再开抽屉（seq 聚焦逻辑不变）
  const handleCitationClick = (seq: number, citations: Citation[]) => {
    setDrawerSource(citations);
    openCitation(seq);
  };

  const handleCreateConversation = () => {
    createConv.mutate(undefined, {
      onSuccess: (item) => {
        toast.success('已新建会话');
        navigate(`/kbs/${kbIdNum}/chat/${item.id}`);
      },
      onError: toastError,
    });
  };

  const handleDeleteConversation = () => {
    const targetId = pendingDelete?.id;
    if (targetId === undefined || pendingDelete === null) return;
    const target = pendingDelete;
    deleteConv.mutate(targetId, {
      onSuccess: () => {
        toast.success('会话已删除');
        setPendingDelete(null);
        if (target.id === cIdNum) {
          useChatStore.getState().reset();
          navigate(`/kbs/${kbIdNum}/chat`, { replace: true });
        }
      },
      onError: toastError,
    });
  };

  const handleCommitRename = (cIdTarget: number, title: string) => {
    renameConv.mutate(
      { cId: cIdTarget, title },
      {
        onSuccess: () => toast.success('已重命名'),
        onError: toastError,
      },
    );
    setEditingId(null);
  };

  const handleSubmitFeedback = (messageId: number, reason: FeedbackReason, comment: string) => {
    setFeedback.mutate(
      { messageId, reason, comment: comment || undefined },
      {
        onSuccess: () => {
          toast.success('反馈已记录，感谢帮助改进');
          setFeedbackTarget(null);
        },
        onError: toastError,
      },
    );
  };

  const handleRevokeFeedback = (messageId: number) => {
    unsetFeedback.mutate(messageId, {
      onSuccess: () => toast.success('已撤销点踩'),
      onError: toastError,
    });
  };

  // 引用抽屉数据源（P0-1）：优先用点击消息自带的引用（drawerSource）；
  // 兜底：流式期间取 chatStore（citations 帧），否则取最后一条回答的落库引用
  const messages = detail.data?.messages ?? [];
  const lastAssistant = [...messages].reverse().find((m) => m.role === 'assistant');
  const drawerCitations =
    drawerSource ??
    (view.status !== 'idle' ? view.citations : normalizeCitations(lastAssistant?.citations));

  return (
    <div className="flex h-full min-h-0" data-testid="kb-chat-page">
      {/* 移动端会话栏遮罩（<md） */}
      {convSidebarOpen && (
        <div
          className="fixed inset-0 z-40 bg-black/40 md:hidden"
          aria-hidden="true"
          onClick={() => setConvSidebarOpen(false)}
          data-testid="conversation-backdrop"
        />
      )}
      {/* 左侧：会话列表侧栏（<md 为 off-canvas 抽屉） */}
      <aside
        className={cn(
          'fixed inset-y-0 left-0 z-50 flex w-60 flex-none flex-col border-r border-[var(--border)] bg-[var(--card)] transition-transform duration-200',
          'md:static md:z-auto md:translate-x-0',
          convSidebarOpen ? 'translate-x-0 shadow-[var(--shadow-hover)]' : '-translate-x-full',
        )}
      >
        <div className="flex items-center justify-between border-b border-[var(--border)] px-3 py-3">
          <h2 className="text-sm font-semibold">会话</h2>
          <div className="flex items-center gap-1">
            <Button
              variant="outline"
              size="sm"
              onClick={handleCreateConversation}
              disabled={createConv.isPending || !kbValid}
              title="新建会话"
              data-testid="new-conversation"
            >
              <MessageSquarePlus aria-hidden="true" />
              新会话
            </Button>
            <button
              type="button"
              onClick={() => setConvSidebarOpen(false)}
              aria-label="关闭会话列表"
              className="flex size-8 items-center justify-center rounded-[var(--radius)] text-[var(--muted)] transition-colors hover:bg-[var(--hover-bg)] hover:text-[var(--foreground)] md:hidden"
            >
              <X className="size-4" aria-hidden="true" />
            </button>
          </div>
        </div>
        <div className="px-1.5 pb-1">
          <Input
            value={convSearch}
            onChange={(e) => setConvSearch(e.target.value)}
            placeholder="搜索会话"
            aria-label="搜索会话"
            className="h-8 text-[13px]"
            data-testid="conversation-search"
          />
        </div>
        <div className="flex-1 space-y-0.5 overflow-y-auto px-1.5 py-2">
          <QueryBoundary
            query={conversations}
            skeleton={
              <div className="space-y-1.5 px-1.5">
                {Array.from({ length: 4 }, (_, i) => (
                  <Skeleton key={i} className="h-9 w-full" />
                ))}
              </div>
            }
            empty={
              <p className="px-3 py-6 text-center text-xs text-[var(--faint)]">
                还没有会话，点上方「新会话」开始提问
              </p>
            }
          >
            {(items) => {
              const kw = debouncedConvSearch;
              const filtered = kw
                ? items.filter((c) => (c.title ?? '').toLowerCase().includes(kw))
                : items;
              const groups: Record<TimeGroup, typeof items> = {
                today: [],
                yesterday: [],
                week: [],
                earlier: [],
              };
              for (const c of filtered) groups[timeGroup(c.updated_at)].push(c);
              return filtered.length === 0 ? (
                <p className="px-3 py-6 text-center text-xs text-[var(--faint)]">
                  {kw ? '未找到匹配的会话' : '还没有会话，点上方「新会话」开始提问'}
                </p>
              ) : (
                <>
                  {GROUP_ORDER.map((g) =>
                    groups[g].length > 0 ? (
                      <div key={g}>
                        <p className="px-2 pb-0.5 pt-2 text-[11px] font-semibold tracking-wide text-[var(--faint)]">
                          {GROUP_LABELS[g]}
                        </p>
                        {groups[g].map((c) => (
                          <div
                            key={c.id}
                            role="button"
                            tabIndex={0}
                            className="cursor-pointer"
                            onClick={() => {
                              if (editingId === null) {
                                setConvSidebarOpen(false); // 移动端选中后收起抽屉
                                navigate(`/kbs/${kbIdNum}/chat/${c.id}`);
                              }
                            }}
                            onKeyDown={(e) => {
                              if ((e.key === 'Enter' || e.key === ' ') && editingId === null) {
                                navigate(`/kbs/${kbIdNum}/chat/${c.id}`);
                              }
                            }}
                            data-testid="conversation-item"
                          >
                            <ConversationListItem
                              conversation={c}
                              active={c.id === cIdNum}
                              editing={editingId === c.id}
                              onStartEdit={() => setEditingId(c.id ?? null)}
                              onCancelEdit={() => setEditingId(null)}
                              onCommitRename={(title) => handleCommitRename(c.id ?? 0, title)}
                              onDelete={() => setPendingDelete(c)}
                            />
                          </div>
                        ))}
                      </div>
                    ) : null,
                  )}
                </>
              );
            }}
          </QueryBoundary>
        </div>
      </aside>

      {/* 右侧：消息区 + 引用抽屉 */}
      <section className="relative flex min-w-0 flex-1 flex-col overflow-hidden">
        {!convSelected ? (
          <div className="relative flex flex-1 items-center justify-center px-6">
            {/* 移动端会话栏开关（未选会话分支） */}
            <button
              type="button"
              onClick={() => setConvSidebarOpen(true)}
              aria-label="打开会话列表"
              className="absolute left-3 top-3 flex size-8 items-center justify-center rounded-[var(--radius)] text-[var(--muted)] transition-colors hover:bg-[var(--primary-soft)] hover:text-[var(--primary)] md:hidden"
            >
              <PanelLeftOpen className="size-4" aria-hidden="true" />
            </button>
            <EmptyState
              icon={MessagesSquare}
              title="向知识库提问"
              description="新建或选择一个会话，即可基于库内文档与代码进行问答，回答附引用来源。"
              action={{ label: '新建会话', onClick: handleCreateConversation }}
            />
          </div>
        ) : (
          <>
            <div className="flex h-12 flex-none items-center gap-3 border-b border-[var(--border)] bg-[var(--card)] px-4">
              {/* 移动端会话栏开关（已选会话分支） */}
              <button
                type="button"
                onClick={() => setConvSidebarOpen(true)}
                aria-label="打开会话列表"
                className="flex size-8 flex-none items-center justify-center rounded-[var(--radius)] text-[var(--muted)] transition-colors hover:bg-[var(--primary-soft)] hover:text-[var(--primary)] md:hidden"
              >
                <PanelLeftOpen className="size-4" aria-hidden="true" />
              </button>
              <Link
                to={`/kbs/${kbIdNum}`}
                className="flex-none rounded-[var(--radius)] p-1.5 text-[var(--muted)] transition-colors hover:bg-[var(--primary-soft)] hover:text-[var(--primary)]"
                aria-label="返回知识库详情"
                title="返回知识库详情"
              >
                <ArrowLeft className="size-4" aria-hidden="true" />
              </Link>
              <span
                className="max-w-40 flex-none truncate text-sm text-[var(--muted)]"
                title={kbDetail.data?.name ?? ''}
              >
                {kbDetail.data?.name ?? ''}
              </span>
              <ChevronRight className="size-3.5 flex-none text-[var(--faint)]" aria-hidden="true" />
              <div className="min-w-0 flex-1 truncate text-sm font-semibold">
                {detail.data?.title ?? '会话'}
              </div>
              {view.status === 'streaming' ? (
                <span className="flex-none text-xs text-[var(--primary)]">回答生成中…</span>
              ) : null}
            </div>

            <QueryBoundary
              query={detail}
              skeleton={
                <div className="mx-auto flex w-full max-w-3xl flex-1 flex-col gap-4 px-4 py-4">
                  <Skeleton className="h-10 w-1/2 self-end" />
                  <Skeleton className="h-24 w-3/4 self-start" />
                  <Skeleton className="h-10 w-1/3 self-end" />
                  <Skeleton className="h-32 w-3/4 self-start" />
                </div>
              }
            >
              {() => (
                <ChatWindow
                  kbId={kbIdNum}
                  conversationId={cIdNum}
                  messages={messages}
                  onCitationClick={handleCitationClick}
                  onRegenerate={(messageId) => void send({ regenerateMessageId: messageId })}
                  onContinue={(m) =>
                    void send({ continueMessageId: m.id ?? 0, baseContent: m.content ?? '' })
                  }
                  onFeedback={(m) =>
                    setFeedbackTarget({
                      id: m.id ?? 0,
                      feedback: m.feedback
                        ? { reason: m.feedback.reason, comment: m.feedback.comment }
                        : null,
                    })
                  }
                  onRevokeFeedback={handleRevokeFeedback}
                  onRetry={(content) => void send({ content })}
                />
              )}
            </QueryBoundary>

            <ChatInput
              streaming={view.status === 'streaming'}
              onSend={(content) => void send({ content })}
              onStop={stop}
            />

            <CitationsDrawer
              kbId={kbIdNum}
              citations={drawerCitations}
              open={drawerOpen && drawerCitations.length > 0}
              seq={drawerSeq}
              onSelect={openCitation}
              onClose={closeCitationsDrawer}
            />
          </>
        )}
      </section>

      {/* 删除会话二次确认 */}
      <ConfirmDialog
        open={pendingDelete !== null}
        onOpenChange={(open) => {
          if (!open) setPendingDelete(null);
        }}
        title="删除会话"
        description={`将删除会话「${pendingDelete?.title ?? ''}」及其全部消息与反馈记录，不可恢复。`}
        confirmLabel="删除"
        busy={deleteConv.isPending}
        onConfirm={handleDeleteConversation}
      />

      {/* 点踩 dialog（四原因单选，其他必填说明；重复提交覆盖） */}
      <FeedbackDialog
        open={feedbackTarget !== null}
        onOpenChange={(open) => {
          if (!open) setFeedbackTarget(null);
        }}
        message={
          feedbackTarget
            ? {
                id: feedbackTarget.id,
                feedback: feedbackTarget.feedback,
              }
            : null
        }
        onSubmit={handleSubmitFeedback}
        busy={setFeedback.isPending}
      />
    </div>
  );
}
