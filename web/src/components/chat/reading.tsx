/**
 * 问答阅读态渲染（v3 统一问答界面，设计文档 §4.4.2）：
 * - 回答 = 文档式排版（Markdown），不套重卡片；正文列 760。
 * - 提问 = 右对齐中性圆角条。
 * - 引用 = 正文 [n] 角标 + 回答下方折叠「依据 · N 条来源」（details）；点 [n] 展开并高亮对应来源卡。
 * - 回答操作行常驻：复制 / 重新生成 / 继续生成 / 点踩（低强调，不依赖 hover）。
 * - 流式：pending 交换块（检索进度 → 增量 + 光标 → 引用 chips → 错误卡 + 重试）。
 * - 数据流沿用 use-chat / chat-store：服务端权威历史 + SSE 瞬态，done 后 refetch 换权威数据。
 */

import { memo, useEffect, useMemo, useRef, useState } from 'react';
import { Link } from 'react-router-dom';
import { toast } from 'sonner';
import {
  Copy,
  FileText,
  Globe,
  Play,
  RotateCcw,
  ThumbsDown,
  Undo2,
} from 'lucide-react';
import { Markdown } from '@/components/shared/markdown';
import {
  Accordion,
  AccordionContent,
  AccordionItem,
  AccordionTrigger,
} from '@/components/ui/accordion';
import { Button } from '@/components/ui/button';
import { formatErrorMessage, formatRequestId } from '@/lib/errors';
import { cn } from '@/lib/utils';
import type { useChatStreamView } from '@/stores/chat-store';
import type { Citation } from '@/stores/chat-store';
import {
  buildCitationSeqMap,
  FEEDBACK_REASON_LABELS,
  normalizeCitations,
  type FeedbackReason,
  type PathLink,
} from '@/lib/chat-events';
import type { MessageItem } from '@/hooks/use-chat';

type ChatStreamView = ReturnType<typeof useChatStreamView>;

/** 来源卡行：编号 + 路径:行号 + 跳转原文。 */
function SourceRow({
  seq,
  citation,
  kbId,
  lit,
}: {
  seq: number;
  citation: Citation;
  kbId: number;
  lit: boolean;
}) {
  const lines =
    citation.line_start !== null && citation.line_start !== undefined && citation.line_start > 0
      ? `:${citation.line_start}${citation.line_end != null && citation.line_end !== citation.line_start ? `-${citation.line_end}` : ''}`
      : '';
  const label = citation.file_path || citation.heading_path || citation.source_url || '引用片段';
  const isUrl = !citation.file_path && citation.source_url;
  const docId = citation.document_id ?? 0;
  return (
    <div
      className={cn(
        'flex gap-3 rounded-xl border bg-[var(--surface)] px-3.5 py-3 transition-colors',
        lit ? 'border-[var(--wood)] bg-[var(--wood-soft)]' : 'border-[var(--border)]',
      )}
      data-src={seq}
    >
      <span
        className={cn(
          'mt-0.5 flex size-[22px] shrink-0 items-center justify-center rounded-md font-mono text-[11px] font-bold',
          lit ? 'bg-[var(--wood)] text-white' : 'bg-[var(--surface-2)] text-[var(--muted)]',
        )}
      >
        {seq}
      </span>
      <div className="min-w-0 flex-1">
        <p className="flex flex-wrap items-center gap-2 font-mono text-[12.5px] font-semibold text-[var(--foreground)]">
          {isUrl ? (
            <Globe className="size-3.5 text-[var(--faint)]" aria-hidden="true" />
          ) : (
            <FileText className="size-3.5 text-[var(--faint)]" aria-hidden="true" />
          )}
          <span className="truncate">{label}</span>
          {lines ? <span className="font-normal text-[var(--wood)]">{lines}</span> : null}
        </p>
        <p className="mt-1 flex items-center gap-3 text-[11.5px] text-[var(--ink-3)]">
          {docId > 0 ? (
            <Link
              to={`/kbs/${kbId}/documents/${docId}`}
              className="font-medium text-[var(--accent-text)] hover:underline"
            >
              跳转原文 →
            </Link>
          ) : citation.source_url ? (
            <a
              href={citation.source_url}
              target="_blank"
              rel="noreferrer noopener"
              className="font-medium text-[var(--accent-text)] hover:underline"
            >
              打开网页 →
            </a>
          ) : null}
        </p>
      </div>
    </div>
  );
}

/** 折叠「依据 · N 条来源」（shadcn Accordion，高度动画）：点正文 [n] 由父级置 open/lit。 */
function ChatSources({
  kbId,
  citations,
  open,
  onOpenChange,
  litSeq,
}: {
  kbId: number;
  citations: Citation[];
  open: boolean;
  onOpenChange: (open: boolean) => void;
  litSeq: number | null;
}) {
  if (citations.length === 0) return null;
  return (
    <Accordion
      type="single"
      collapsible
      value={open ? 'sources' : ''}
      onValueChange={(v) => onOpenChange(v === 'sources')}
      className="mt-5"
    >
      <AccordionItem value="sources" className="border-0">
        <AccordionTrigger
          className="h-8 w-fit flex-none justify-start gap-2 rounded-full border border-[var(--line-strong)] bg-[var(--surface)] px-3.5 py-0 text-[12.5px] font-medium text-[var(--muted)] shadow-none transition-colors hover:border-[var(--ink-3)] hover:bg-[var(--surface)] hover:text-[var(--foreground)] [&>svg]:size-3.5"
          data-testid="citation-chips"
        >
          <span className="font-semibold text-[var(--foreground)]">依据</span>
          <span className="text-[var(--faint)]">· {citations.length} 条来源</span>
          <span
            className={cn(
              'inline-flex size-4 items-center justify-center rounded bg-[var(--wood-soft)] font-mono text-[10px] font-bold text-[var(--wood)]',
              open && 'bg-[var(--wood)] text-white',
            )}
          >
            {citations.length}
          </span>
        </AccordionTrigger>
        <AccordionContent className="pt-3 pb-0">
          <div className="flex flex-col gap-2">
            {citations.map((c) => (
              <SourceRow key={c.seq} seq={c.seq ?? 0} citation={c} kbId={kbId} lit={litSeq === c.seq} />
            ))}
          </div>
        </AccordionContent>
      </AccordionItem>
    </Accordion>
  );
}

/** 回答操作行（常驻，低强调；shadcn Button ghost 保证一致 hover/focus）。 */
function AnswerActions({
  content,
  feedback,
  interrupted,
  busy,
  onRegenerate,
  onContinue,
  onFeedback,
  onRevokeFeedback,
}: {
  content: string;
  feedback?: { reason?: number; comment?: string } | null;
  interrupted: boolean;
  busy: boolean;
  onRegenerate: () => void;
  onContinue: () => void;
  onFeedback: () => void;
  onRevokeFeedback: () => void;
}) {
  const act =
    'h-7 gap-1.5 rounded-lg px-2.5 text-[12.5px] text-[var(--ink-3)] hover:bg-[var(--surface-2)] hover:text-[var(--foreground)] disabled:opacity-50 [&_svg]:size-3.5';
  return (
    <div className="mt-4 flex items-center gap-1">
      <Button
        variant="ghost"
        size="sm"
        className={act}
        title="复制回答"
        onClick={() => {
          void navigator.clipboard
            .writeText(content)
            .then(() => toast.success('已复制'))
            .catch(() => toast.error('复制失败'));
        }}
      >
        <Copy aria-hidden="true" />
        复制
      </Button>
      <Button variant="ghost" size="sm" className={act} disabled={busy} onClick={onRegenerate} title="重新生成（替换该回答）">
        <RotateCcw aria-hidden="true" />
        重新生成
      </Button>
      {interrupted ? (
        <Button variant="ghost" size="sm" className={act} disabled={busy} onClick={onContinue} title="从中断处继续生成">
          <Play aria-hidden="true" />
          继续生成
        </Button>
      ) : null}
      {feedback ? (
        <>
          <span
            className="inline-flex h-7 items-center gap-1.5 px-2 text-[12.5px] text-[var(--muted)]"
            data-testid="feedback-active"
          >
            <ThumbsDown className="size-3.5" aria-hidden="true" />
            已点踩（
            {FEEDBACK_REASON_LABELS[(feedback.reason ?? 0) as FeedbackReason] ?? feedback.reason}）
          </span>
          <Button variant="ghost" size="sm" className={act} onClick={onRevokeFeedback} title="撤销点踩">
            <Undo2 aria-hidden="true" />
            撤销
          </Button>
          <Button variant="ghost" size="sm" className={act} onClick={onFeedback} title="重新选择原因（覆盖上次反馈）">
            重选
          </Button>
        </>
      ) : (
        <Button variant="ghost" size="sm" className={act} disabled={busy} onClick={onFeedback} title="点踩（4 原因单选，可撤销）" data-testid="feedback-button">
          <ThumbsDown aria-hidden="true" />
          点踩
        </Button>
      )}
    </div>
  );
}

/** 会话内错误卡（LLM_001/LLM_002/429 限流/超时均走此处）。 */
function InlineErrorCard({
  code,
  message,
  requestId,
  canRetry,
  onRetry,
  onUseSystemModel,
}: {
  code: string;
  message: string;
  requestId: string | null;
  canRetry: boolean;
  onRetry: () => void;
  onUseSystemModel?: () => void;
}) {
  return (
    <div
      className="mt-2 rounded-xl border border-[var(--destructive)] bg-[var(--destructive-soft)] px-3 py-2"
      data-testid="chat-error-card"
    >
      <p className="text-xs font-medium text-[var(--destructive)]">{message}</p>
      <p className="mt-0.5 font-mono text-[10px] text-[var(--faint)]">
        {code} {formatRequestId(requestId)}
      </p>
      {canRetry ? (
        <div className="mt-1.5 flex flex-wrap items-center gap-2">
          <Button
            variant="destructive"
            size="sm"
            className="h-7 gap-1 rounded-lg px-2 text-xs"
            onClick={onRetry}
          >
            <RotateCcw aria-hidden="true" />
            重试
          </Button>
          {onUseSystemModel ? (
            <Button
              variant="outline"
              size="sm"
              className="h-7 gap-1 rounded-lg px-2 text-xs"
              onClick={onUseSystemModel}
            >
              改用系统模型重试
            </Button>
          ) : null}
        </div>
      ) : null}
    </div>
  );
}

/**
 * 历史回答块（React.memo，rerender-memo 规则）：
 * streaming 期间 view.buffer 每帧变化会触发列表重渲染——memo 后未受影响的消息
 * （message/overriding 均为稳定引用）不再重放 Markdown 解析。
 */
const AnswerBlock = memo(function AnswerBlock({
  kbId,
  message,
  overriding,
  busy,
  feedbackEnabled,
  onRegenerate,
  onContinue,
  onFeedback,
  onRevokeFeedback,
}: {
  kbId: number;
  message: MessageItem;
  overriding?: { content: string; streaming: boolean; interrupted: boolean } | null;
  busy: boolean;
  feedbackEnabled: boolean;
  onRegenerate: (messageId: number) => void;
  onContinue: (m: MessageItem) => void;
  onFeedback: (m: MessageItem) => void;
  onRevokeFeedback: (messageId: number) => void;
}) {
  const streaming = overriding?.streaming ?? false;
  const interrupted = message.interrupted === true || (overriding?.interrupted ?? false);
  const citations = interrupted ? [] : normalizeCitations(message.citations);
  const citeMap = useMemo(() => buildCitationSeqMap(message.content ?? '', citations), [message.content, citations]);
  const pathLinks = useMemo(() => {
    const seen = new Set<string>();
    const links: PathLink[] = [];
    for (const c of citations) {
      if (c.file_path && (c.document_id ?? 0) > 0 && !seen.has(c.file_path)) {
        seen.add(c.file_path);
        links.push({ path: c.file_path, href: `/kbs/${kbId}/documents/${c.document_id}` });
      }
    }
    return links;
  }, [citations, kbId]);
  const feedback = feedbackEnabled ? (message.feedback ?? null) : null;

  const [srcOpen, setSrcOpen] = useState(false);
  const [litSeq, setLitSeq] = useState<number | null>(null);
  const handleCite = (seq: number) => {
    setSrcOpen(true);
    setLitSeq(seq);
  };

  return (
    <div className="a-block msg group" data-testid="message-assistant">
      {streaming && overriding ? (
        <div className="whitespace-pre-wrap break-words text-[15px] leading-[1.75] text-[var(--foreground)]">
          {overriding.content}
          <span className="cursor" aria-hidden="true" />
        </div>
      ) : (
        <>
          <Markdown
            content={message.content ?? ''}
            streaming={false}
            onCite={citations.length > 0 ? handleCite : undefined}
            citeMap={citeMap}
            pathLinks={pathLinks}
          />
          {interrupted ? (
            <p
              className="mt-2 inline-flex items-center rounded-lg bg-[var(--muted-bg)] px-2 py-0.5 text-xs text-[var(--muted)]"
              data-testid="interrupted-tag"
            >
              已停止，部分回答已保留
            </p>
          ) : null}
          <ChatSources
            kbId={kbId}
            citations={citations}
            open={srcOpen}
            onOpenChange={setSrcOpen}
            litSeq={litSeq}
          />
        </>
      )}
      {!streaming ? (
        <AnswerActions
          content={message.content ?? ''}
          feedback={feedback}
          interrupted={interrupted}
          busy={busy}
          onRegenerate={() => onRegenerate(message.id ?? 0)}
          onContinue={() => onContinue(message)}
          onFeedback={() => onFeedback(message)}
          onRevokeFeedback={() => onRevokeFeedback(message.id ?? 0)}
        />
      ) : null}
    </div>
  );
});

/** 提问条（右对齐中性圆角）。 */
function UserQuote({ content, pending }: { content: string; pending?: boolean }) {
  return (
    <div className="msg flex justify-end" data-testid={pending ? 'message-user-pending' : 'message-user'}>
      <div className="max-w-[82%] whitespace-pre-wrap rounded-2xl bg-[var(--surface-2)] px-4 py-2.5 text-[15px] leading-[1.7] text-[var(--foreground)]">
        {content}
      </div>
    </div>
  );
}

export interface ChatReadingViewProps {
  kbId: number;
  messages: MessageItem[];
  view: ChatStreamView;
  feedbackEnabled: boolean;
  onRegenerate: (messageId: number) => void;
  onContinue: (m: MessageItem) => void;
  onFeedback: (m: MessageItem) => void;
  onRevokeFeedback: (messageId: number) => void;
  onRetry: (content: string) => void;
  onUseSystemModel?: (content: string) => void;
}

/** 阅读态主体：历史消息 + pending 交换 + 自动滚动。滚动容器由外层 main 承担。 */
export function ChatReadingView({
  kbId,
  messages,
  view,
  feedbackEnabled,
  onRegenerate,
  onContinue,
  onFeedback,
  onRevokeFeedback,
  onRetry,
  onUseSystemModel,
}: ChatReadingViewProps) {
  const bottomRef = useRef<HTMLDivElement | null>(null);
  const followRef = useRef(true);
  const containerRef = useRef<HTMLDivElement | null>(null);
  const busy = view.status === 'streaming';

  // 流式重演内容块：引用记忆化，buffer 变化时只有活跃消息重渲染
  const streamOverride = useMemo(
    () => ({
      content: view.buffer,
      streaming: view.status === 'streaming',
      interrupted: view.status === 'interrupted',
    }),
    [view.buffer, view.status],
  );

  useEffect(() => {
    const el = containerRef.current;
    if (!el) return;
    const onScroll = () => {
      const distance = el.scrollHeight - el.scrollTop - el.clientHeight;
      followRef.current = distance < 120;
    };
    el.addEventListener('scroll', onScroll, { passive: true });
    return () => el.removeEventListener('scroll', onScroll);
  }, []);

  useEffect(() => {
    if (followRef.current) bottomRef.current?.scrollIntoView({ block: 'end' });
  }, [messages.length, view.buffer, view.status]);

  const rendered = messages.map((m) => {
    const isUser = m.role === 'user';
    // overriding 引用按 buffer/status 记忆化（rerender-memo-with-default-value）：
    // 非活跃消息拿到稳定的 null，配合 memo(AnswerBlock) 跳过重渲染。
    const overriding =
      view.regenerateMessageId === m.id || view.continueMessageId === m.id ? streamOverride : null;
    if (isUser) return <UserQuote key={m.id} content={m.content ?? ''} />;
    return (
      <AnswerBlock
        key={m.id}
        kbId={kbId}
        message={m}
        overriding={overriding}
        busy={busy}
        feedbackEnabled={feedbackEnabled}
        onRegenerate={onRegenerate}
        onContinue={onContinue}
        onFeedback={onFeedback}
        onRevokeFeedback={onRevokeFeedback}
      />
    );
  });

  const question = view.question;
  const showPending =
    view.regenerateMessageId === null &&
    view.continueMessageId === null &&
    question !== null;

  return (
    <div ref={containerRef} data-testid="chat-window">
      {rendered}

      {showPending && question !== null ? (
        <>
          <UserQuote content={question} pending />
          <div className="a-block msg" data-testid="message-assistant-pending">
            {view.status === 'error' ? (
              <>
                {view.buffer.length > 0 ? (
                  <div className="whitespace-pre-wrap break-words text-[15px] leading-[1.75]">
                    {view.buffer}
                  </div>
                ) : null}
                {view.error ? (
                  <InlineErrorCard
                    code={view.error.code}
                    message={formatErrorMessage(view.error)}
                    requestId={view.error.request_id}
                    canRetry={question.length > 0}
                    onRetry={() => onRetry(question)}
                    onUseSystemModel={
                      onUseSystemModel && question.length > 0
                        ? () => onUseSystemModel(question)
                        : undefined
                    }
                  />
                ) : null}
              </>
            ) : view.buffer.length > 0 ? (
              <div className="whitespace-pre-wrap break-words text-[15px] leading-[1.75]">
                {view.buffer}
                {view.status === 'streaming' ? <span className="cursor" aria-hidden="true" /> : null}
              </div>
            ) : view.status === 'streaming' ? (
              <div className="flex items-center gap-2 py-1 text-[13px] text-[var(--faint)]" data-testid="stream-hint">
                <span className="flex gap-1">
                  <i className="size-1.5 animate-pulse rounded-full bg-[var(--wood)]" />
                  <i className="size-1.5 animate-pulse rounded-full bg-[var(--wood)] [animation-delay:150ms]" />
                  <i className="size-1.5 animate-pulse rounded-full bg-[var(--wood)] [animation-delay:300ms]" />
                </span>
                正在检索并生成回答…
              </div>
            ) : null}
            {view.status === 'streaming' && view.citations.length > 0 ? (
              <p className="mt-2 flex flex-wrap gap-1.5">
                {view.citations.map((c) => (
                  <span
                    key={c.seq}
                    className="inline-flex max-w-full items-center gap-1 rounded-full border border-[var(--line-strong)] bg-[var(--surface)] px-2 py-0.5 font-mono text-[11px] text-[var(--muted)]"
                  >
                    <span className="font-bold text-[var(--wood)]">[{c.seq}]</span>
                    <span className="truncate">{c.file_path ?? c.heading_path ?? c.source_url ?? '引用'}</span>
                  </span>
                ))}
              </p>
            ) : null}
          </div>
        </>
      ) : null}

      <div ref={bottomRef} />
    </div>
  );
}
