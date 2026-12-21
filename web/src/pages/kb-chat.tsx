/**
 * 统一问答页（v3，设计文档 §4.4.2；/chat、/chat/:cId、/ 为同一界面）：
 * - 空态（新对话）：居中大字标 + 浮岛输入 + 上下文条（知识库 / 模型胶囊）。发送即建会话并携首问进入阅读态。
 * - 阅读态：文档式回答 + 折叠「依据」+ 常驻操作行 + sticky 输入浮岛（上下文条：库切换 / 模型）。
 * - 数据流沿用 use-chat / chat-store / use-chat-models：SSE 流式、done 后换权威数据、错误卡重试。
 */

import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { Link, useLocation, useNavigate, useParams, useSearchParams } from 'react-router-dom';
import { ChevronDown, FolderKanban, Info, LibraryBig, Sparkles, ArrowUp } from 'lucide-react';
import { toast } from 'sonner';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { api } from '@/api/client';
import { Textarea } from '@/components/ui/textarea';
import { ChatComposer } from '@/components/chat/composer';
import { ChatReadingView } from '@/components/chat/reading';
import { ModelSelector } from '@/components/chat/model-selector';
import { FeedbackDialog } from '@/components/chat/feedback-dialog';
import { QueryBoundary } from '@/components/states/query-boundary';
import { EmptyState } from '@/components/states/empty-state';
import { Skeleton } from '@/components/ui/skeleton';
import { Button } from '@/components/ui/button';
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select';
import {
  useChatStream,
  useConversationDetail,
  useSetFeedback,
  useUnsetFeedback,
  type MessageItem,
} from '@/hooks/use-chat';
import { qk } from '@/lib/queryKeys';
import { useChatModelSelection } from '@/hooks/use-chat-models';
import { useKbDetail, useKbsList } from '@/hooks/use-kbs';
import type { FeedbackReason } from '@/lib/chat-events';
import { fromNow } from '@/lib/time';
import { getRecentKbIds } from '@/lib/recent-kbs';
import { useChatStreamView, useChatStore } from '@/stores/chat-store';
import type { components } from '@/api/schema';

type KBItem = components['schemas']['service.KBItem'];

function toastError(e: unknown): void {
  toast.error(e instanceof Error ? e.message : '操作失败，请稍后重试');
}

/** 知识库切换胶囊（Radix Select，pill 样式）。 */
function KbPill({
  kbs,
  value,
  onSwitch,
}: {
  kbs: KBItem[];
  value: number;
  onSwitch: (kbId: number) => void;
}) {
  return (
    <Select value={String(value)} onValueChange={(v) => onSwitch(Number(v))}>
      <SelectTrigger
        size="sm"
        aria-label="切换知识库"
        data-testid="kb-switcher"
        className="h-8 gap-1.5 rounded-full border-[var(--line-strong)] bg-[var(--surface)] px-3 text-[12.5px] text-[var(--muted)] shadow-none hover:border-[var(--ink-3)] hover:text-[var(--foreground)]"
      >
        <SelectValue placeholder="知识库" />
        <ChevronDown className="size-3.5 opacity-60" aria-hidden="true" />
      </SelectTrigger>
      <SelectContent>
        {kbs.map((kb) => (
          <SelectItem key={kb.id} value={String(kb.id)}>
            {kb.name ?? '未命名知识库'}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}

export function KbChatPage() {
  const { cId } = useParams();
  const navigate = useNavigate();
  const location = useLocation();
  const [searchParams] = useSearchParams();
  const cIdNum = Number(cId ?? 0);
  const convSelected = Number.isFinite(cIdNum) && cIdNum > 0;
  const kbFromQuery = Number(searchParams.get('kb') ?? 0);

  // 首问可携带模型；0/未携带时使用本地记录或系统默认
  const pendingModelEntryId =
    (location.state as { modelEntryId?: number } | null)?.modelEntryId ?? null;
  const {
    catalog: modelCatalog,
    selectedId: modelEntryId,
    selected: selectedModel,
    select: selectModel,
    selectionEnabled: modelSelectionEnabled,
  } = useChatModelSelection(pendingModelEntryId);
  const systemDefaultModel =
    modelCatalog.data?.system?.find((m) => m.is_default) ?? modelCatalog.data?.system?.[0] ?? null;

  const view = useChatStreamView();

  // 会话详情先于知识库派生：/chat/:cId 的知识库来自会话属性（kb_id）
  const detail = useConversationDetail(cIdNum, convSelected);
  const kbIdNum = convSelected
    ? Number(detail.data?.kb_id ?? kbFromQuery ?? 0)
    : Number.isFinite(kbFromQuery) && kbFromQuery > 0
      ? kbFromQuery
      : 0;
  const kbValid = Number.isFinite(kbIdNum) && kbIdNum > 0;

  const kbDetail = useKbDetail(kbIdNum, kbValid);
  const kbList = useKbsList(true);
  const kbOptions = kbList.data ?? [];
  const kbName =
    (kbOptions.find((k) => k.id === kbIdNum) ?? kbDetail.data)?.name ?? '';

  // 空态默认选库：最近访问 → 第一个可访问库（无 URL 参数时）
  const defaultKbId = useMemo(() => {
    if (convSelected || kbOptions.length === 0) return 0;
    const recent = getRecentKbIds().find((id) => kbOptions.some((k) => k.id === id));
    return recent ?? kbOptions[0]?.id ?? 0;
  }, [convSelected, kbOptions]);
  const emptyKbId = kbFromQuery > 0 ? kbFromQuery : defaultKbId;

  const qc = useQueryClient();
  const createConv = useMutation({
    mutationFn: async (kbId: number) => {
      const { data, response } = await api.POST('/api/v1/kbs/{kb}/conversations', {
        params: { path: { kb: kbId } },
      });
      if (!response.ok || !data) throw new Error('新建会话失败');
      return data;
    },
    onSuccess: (_item, kbId) => {
      void qc.invalidateQueries({ queryKey: qk.kbs.conversations(kbId) });
    },
  });
  const setFeedback = useSetFeedback(cIdNum);
  const unsetFeedback = useUnsetFeedback(cIdNum);
  const { send, stop } = useChatStream(kbIdNum, cIdNum);

  // 未选会话时直接提问：会话创建中禁用输入，避免重复提交
  const [startingConversation, setStartingConversation] = useState(false);
  const [draft, setDraft] = useState('');
  const [feedbackTarget, setFeedbackTarget] = useState<{
    id: number;
    feedback: { reason?: number; comment?: string } | null;
  } | null>(null);

  // 会话切换/卸载：中断进行中的流（interrupted 落库，服务端权威数据回填）
  useEffect(() => {
    return () => {
      const s = useChatStore.getState();
      if (s.status === 'streaming') s.stop();
    };
  }, [cIdNum]);

  /**
   * 首问消费：等会话详情就绪后发送一次（避免 StrictMode 双执行）。
   */
  const pendingPrompt = (location.state as { prompt?: string } | null)?.prompt ?? null;
  const consumedPrompt = useRef(false);
  useEffect(() => {
    if (!pendingPrompt || consumedPrompt.current) return;
    if (!detail.isSuccess || detail.data?.id !== cIdNum) return;
    consumedPrompt.current = true;
    navigate(location.pathname, { replace: true, state: null });
    void send({
      content: pendingPrompt,
      modelEntryId: pendingModelEntryId ?? modelEntryId ?? undefined,
    });
  }, [
    pendingPrompt,
    pendingModelEntryId,
    modelEntryId,
    detail.isSuccess,
    detail.data?.id,
    cIdNum,
    navigate,
    location.pathname,
    send,
  ]);

  /** 空态发送：先建会话，再带首问进入阅读态（由 pendingPrompt effect 发送）。 */
  const handleEmptySend = (content: string) => {
    if (emptyKbId <= 0) {
      toast.error('请先选择知识库');
      return;
    }
    setStartingConversation(true);
    createConv.mutate(emptyKbId, {
      onSuccess: (item) => {
        navigate(`/chat/${item.id}`, {
          state: { prompt: content, modelEntryId: modelEntryId ?? undefined },
        });
      },
      onError: toastError,
      onSettled: () => setStartingConversation(false),
    });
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

  const handleRevokeFeedback = useCallback(
    (messageId: number) => {
      unsetFeedback.mutate(messageId, {
        onSuccess: () => toast.success('已撤销点踩'),
        onError: toastError,
      });
    },
    [unsetFeedback],
  );

  // 阅读态回调记忆化（rerender-functional-setstate）：配合 memo(AnswerBlock)，
  // 流式 buffer 每帧更新时历史消息不重放 Markdown 解析。
  const handleRegenerate = useCallback(
    (messageId: number) => {
      void send({ regenerateMessageId: messageId, modelEntryId: modelEntryId ?? undefined });
    },
    [send, modelEntryId],
  );
  const handleContinue = useCallback(
    (m: MessageItem) => {
      void send({
        continueMessageId: m.id ?? 0,
        baseContent: m.content ?? '',
        modelEntryId: modelEntryId ?? undefined,
      });
    },
    [send, modelEntryId],
  );
  const handleFeedback = useCallback((m: MessageItem) => {
    setFeedbackTarget({
      id: m.id ?? 0,
      feedback: m.feedback ? { reason: m.feedback.reason, comment: m.feedback.comment } : null,
    });
  }, []);
  const handleRetry = useCallback(
    (content: string) => {
      void send({ content, modelEntryId: modelEntryId ?? undefined });
    },
    [send, modelEntryId],
  );
  const systemModelId = systemDefaultModel?.id;
  const handleUseSystemModel = useMemo(
    () =>
      systemModelId !== undefined
        ? (content: string) => {
            selectModel(systemModelId);
            void send({ content, modelEntryId: systemModelId });
          }
        : undefined,
    [systemModelId, selectModel, send],
  );

  // 无可用知识库：引导创建（不再重定向，避免 / 循环）
  if (!convSelected && kbOptions.length === 0) {
    return (
      <div className="flex min-h-[calc(100vh-3.5rem)] w-full flex-col items-center justify-center px-6 py-10">
        <div className="w-full max-w-[560px]">
          <EmptyState
            icon={FolderKanban}
            title="还没有可访问的知识库"
            description="先创建一个知识库并接入内容，就能开始问答。"
            action={
              <Link to="/kbs">
                <Button>去创建知识库</Button>
              </Link>
            }
          />
        </div>
      </div>
    );
  }

  /* ---------------- 空态（新对话） ---------------- */
  if (!convSelected) {
    return (
      <div
        className="flex min-h-[calc(100vh-3.5rem)] w-full flex-col items-center justify-center px-6 py-10"
        data-testid="kb-chat-page"
      >
        <div className="w-full max-w-[840px] text-center">
          <h1 className="text-[52px] font-extrabold leading-[1.2] tracking-[0.04em]">啄木鸟</h1>
          <p className="mt-2.5 font-mono text-[11px] tracking-[0.3em] text-[var(--faint)]">
            WOODPECKER · 可追溯的团队知识问答
          </p>

          <div className="mt-8 rounded-[var(--radius-island)] border border-[var(--border)] bg-[var(--card)] px-4 pb-2.5 pt-3.5 text-left shadow-[var(--shadow-pop)] transition-colors focus-within:border-[var(--border-strong)]">
            <Textarea
              rows={1}
              value={draft}
              onChange={(e) => setDraft(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === 'Enter' && !e.shiftKey && !e.nativeEvent.isComposing) {
                  e.preventDefault();
                  if (draft.trim().length > 0) handleEmptySend(draft.trim());
                }
              }}
              disabled={startingConversation}
              maxLength={4000}
              placeholder="向知识库提问…"
              aria-label="提问输入"
              data-testid="chat-input"
              className="min-h-[26px] w-full resize-none border-0 bg-transparent px-0 text-base leading-[1.7] shadow-none focus-visible:border-0 focus-visible:ring-0"
            />
            <div className="mt-2 flex items-center gap-1.5">
              <span className="min-w-0 flex-1 truncate text-[11.5px] text-[var(--faint)]">
                {startingConversation ? '正在创建会话…' : 'Enter 发送 · Shift+Enter 换行'}
              </span>
              <Button
                size="icon"
                aria-label="发送"
                data-testid="chat-send"
                disabled={startingConversation || draft.trim().length === 0}
                onClick={() => handleEmptySend(draft.trim())}
                className="size-9 flex-none rounded-full"
              >
                <ArrowUp aria-hidden="true" />
              </Button>
            </div>
          </div>

          <div className="mt-3 flex flex-wrap items-center justify-center gap-2">
            {emptyKbId > 0 ? (
              <KbPill
                kbs={kbOptions}
                value={emptyKbId}
                onSwitch={(id) => navigate(`/chat?kb=${id}`)}
              />
            ) : null}
            {modelSelectionEnabled ? (
              <ModelSelector
                catalog={modelCatalog}
                selectedId={modelEntryId}
                selected={selectedModel}
                onChange={selectModel}
                disabled={startingConversation}
              />
            ) : null}
          </div>
        </div>
      </div>
    );
  }

  /* ---------------- 阅读态 ---------------- */
  const messages = detail.data?.messages ?? [];
  const title = detail.data?.title || '新对话';
  const emptyConv = messages.length === 0 && view.status !== 'streaming';
  const kbEmptyLibrary = kbDetail.isSuccess && (kbDetail.data?.document_count ?? 0) === 0;

  return (
    <div data-testid="kb-chat-page">
      <QueryBoundary
        query={detail}
        skeleton={
          <div className="mx-auto flex w-full max-w-[760px] flex-col gap-4 px-6 py-8 sm:px-10">
            <Skeleton className="h-10 w-1/2 self-end" />
            <Skeleton className="h-24 w-3/4 self-start" />
            <Skeleton className="h-10 w-1/3 self-end" />
            <Skeleton className="h-32 w-3/4 self-start" />
          </div>
        }
      >
        {() => (
          <>
            <article className="mx-auto w-full max-w-[760px] px-6 pt-7 sm:px-10">
              <header className="mb-7">
                <Link
                  to={`/kbs/${kbIdNum}`}
                  className="inline-flex items-center gap-1.5 text-[12.5px] text-[var(--faint)] hover:text-[var(--accent-text)]"
                >
                  <LibraryBig className="size-3.5" aria-hidden="true" />
                  {kbName || '知识库'}
                </Link>
                <h1 className="mt-2.5 text-[22px] font-bold leading-[1.4]">{title}</h1>
                <div className="mt-2 flex items-center gap-3 text-xs text-[var(--faint)]">
                  <span className="tabular-nums">{messages.length} 条消息</span>
                  {selectedModel ? (
                    <>
                      <span>·</span>
                      <span className="font-mono">{selectedModel.model_name}</span>
                    </>
                  ) : null}
                  {messages.length > 0 && messages[messages.length - 1]?.created_at ? (
                    <>
                      <span>·</span>
                      <span>更新于 {fromNow(messages[messages.length - 1]?.created_at)}</span>
                    </>
                  ) : null}
                </div>
              </header>

              {emptyConv ? (
                <EmptyState
                  icon={Sparkles}
                  title={`向「${kbName}」提问`}
                  description="直接在下方输入问题即可开始，回答附带引用来源。"
                />
              ) : (
                <ChatReadingView
                  kbId={kbIdNum}
                  messages={messages}
                  view={view}
                  feedbackEnabled
                  onRegenerate={handleRegenerate}
                  onContinue={handleContinue}
                  onFeedback={handleFeedback}
                  onRevokeFeedback={handleRevokeFeedback}
                  onRetry={handleRetry}
                  onUseSystemModel={handleUseSystemModel}
                />
              )}
            </article>

            {kbEmptyLibrary ? (
              <div className="mx-auto w-full max-w-[840px] px-6 sm:px-10">
                <div className="mb-1 flex items-start gap-2 rounded-xl border border-[var(--border-strong)] bg-[var(--primary-soft)] px-3 py-2 text-xs text-[var(--muted)]">
                  <Info className="mt-0.5 size-3.5 shrink-0" aria-hidden="true" />
                  <span>
                    本库暂无文档或文档尚未就绪，回答可能为空。可先
                    <Link to={`/kbs/${kbIdNum}`} className="mx-1 font-medium text-[var(--accent-text)] hover:underline">
                      接入知识源
                    </Link>
                    后再提问。
                  </span>
                </div>
              </div>
            ) : null}
          </>
        )}
      </QueryBoundary>

      <ChatComposer
        streaming={view.status === 'streaming'}
        disabled={!kbValid}
        placeholder={emptyConv ? '输入问题开始新的对话…' : undefined}
        context={
          <>
            <KbPill kbs={kbOptions} value={kbIdNum} onSwitch={(id) => navigate(`/chat?kb=${id}`)} />
            {modelSelectionEnabled ? (
              <ModelSelector
                catalog={modelCatalog}
                selectedId={modelEntryId}
                selected={selectedModel}
                onChange={selectModel}
                disabled={view.status === 'streaming'}
              />
            ) : null}
            <span className="ml-auto hidden text-[11.5px] text-[var(--faint)] sm:inline">
              回答附带引用原文
            </span>
          </>
        }
        onSend={(content) => {
          if (convSelected) void send({ content, modelEntryId: modelEntryId ?? undefined });
        }}
        onStop={stop}
      />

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
