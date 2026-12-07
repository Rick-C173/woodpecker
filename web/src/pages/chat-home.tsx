/**
 * 问答首页（核心任务入口）：登录后默认落点。
 * - 首屏即可输入问题，不再经过「列表 → 详情 → 问答 → 新建会话」；
 * - 发送时自动创建会话并带初始问题跳转聊天页（kb-chat 负责消费 prompt）；
 * - 知识库选择器默认最近访问/第一个可访问库，仅一个库时省略下拉；
 * - 模型选择：系统模型 + 我的模型（仅对话），选择随首问带入聊天页。
 */

import { useEffect, useMemo, useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { toast } from 'sonner';
import { FolderKanban, LibraryBig, MessageCircle } from 'lucide-react';
import { ChatInput } from '@/components/chat/chat-input';
import { ModelSelector } from '@/components/chat/model-selector';
import { EmptyState } from '@/components/states/empty-state';
import { QueryBoundary } from '@/components/states/query-boundary';
import { Button } from '@/components/ui/button';
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select';
import { Skeleton } from '@/components/ui/skeleton';
import { useAuth } from '@/hooks/use-auth';
import { useCreateConversation, useRecentConversations } from '@/hooks/use-chat';
import { useChatModelSelection } from '@/hooks/use-chat-models';
import { useKbsList } from '@/hooks/use-kbs';
import { getRecentKbIds } from '@/lib/recent-kbs';
import { fromNow } from '@/lib/time';

export function ChatHomePage() {
  const navigate = useNavigate();
  const { user } = useAuth();
  const kbs = useKbsList();
  const items = useMemo(() => kbs.data ?? [], [kbs.data]);
  const {
    catalog,
    selectedId,
    selected: selectedModel,
    select,
    selectionEnabled,
  } = useChatModelSelection();
  const recent = useRecentConversations(5);
  const recentItems = recent.data ?? [];

  const [kbId, setKbId] = useState<number | null>(null);
  const [starting, setStarting] = useState(false);

  // 默认选库：最近访问过且仍有权限的库 → 列表第一个
  useEffect(() => {
    if (kbId !== null || items.length === 0) return;
    const recent = getRecentKbIds().find((id) => items.some((kb) => kb.id === id));
    setKbId(recent ?? items[0]?.id ?? null);
  }, [items, kbId]);

  const selected = items.find((kb) => kb.id === kbId) ?? null;
  const createConv = useCreateConversation(kbId ?? 0);

  const submit = (content: string) => {
    if (kbId === null) {
      toast.error('请先选择知识库');
      return;
    }
    setStarting(true);
    createConv.mutate(undefined, {
      onSuccess: (item) => {
        // 会话创建成功后再进入聊天页，由页面消费 prompt 并发起首轮提问
        navigate(`/chat/${item.id}`, { state: { prompt: content, modelEntryId: selectedId } });
      },
      onError: (e) => toast.error(e instanceof Error ? e.message : '创建会话失败，请稍后重试'),
      onSettled: () => setStarting(false),
    });
  };

  return (
    <div
      className="flex min-h-full flex-col items-center justify-center px-4 py-10"
      data-testid="chat-home"
    >
      <div className="w-full max-w-2xl">
        <div className="mb-6 text-center">
          <span
            className="mb-3 inline-flex size-10 items-center justify-center rounded-[var(--radius)] bg-[var(--accent-weak)] text-[var(--accent-text)]"
            aria-hidden="true"
          >
            <MessageCircle className="size-5" />
          </span>
          <h1 className="text-xl font-semibold">向知识库提问</h1>
          <p className="mt-1 text-sm text-[var(--muted)]">
            基于库内文档与代码回答，回答附带引用来源。
          </p>
        </div>

        <QueryBoundary
          query={kbs}
          skeleton={<Skeleton className="h-[92px] w-full" />}
          empty={
            <EmptyState
              icon={FolderKanban}
              title={user?.is_admin ? '还没有知识库' : '还没有可访问的知识库'}
              description={
                user?.is_admin
                  ? '先创建一个知识库并接入内容，就能开始问答。'
                  : '被授权或全员可见的知识库会出现在这里。'
              }
              action={
                user?.is_admin ? (
                  <Link to="/kbs">
                    <Button>去创建知识库</Button>
                  </Link>
                ) : undefined
              }
            />
          }
        >
          {() => (
            <>
              <ChatInput
                variant="hero"
                autoFocus
                disabled={starting || kbId === null}
                streaming={false}
                placeholder={starting ? '正在创建会话…' : '输入问题，Enter 发送…'}
                onSend={submit}
                onStop={() => {}}
                toolbar={
                  selectionEnabled ? (
                    <ModelSelector
                      catalog={catalog}
                      selectedId={selectedId}
                      selected={selectedModel}
                      onChange={select}
                      disabled={starting}
                    />
                  ) : null
                }
              />
              <div className="mt-3 flex flex-wrap items-center justify-center gap-2 text-sm">
                <LibraryBig className="size-4 text-[var(--faint)]" aria-hidden="true" />
                {items.length > 1 ? (
                  <Select
                    value={kbId === null ? undefined : String(kbId)}
                    onValueChange={(v) => setKbId(Number(v))}
                  >
                    <SelectTrigger className="h-8 w-64 max-w-full" aria-label="选择知识库">
                      <SelectValue placeholder="选择知识库" />
                    </SelectTrigger>
                    <SelectContent>
                      {items.map((kb) => (
                        <SelectItem key={kb.id} value={String(kb.id)}>
                          {kb.name ?? '未命名知识库'}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                ) : (
                  <span className="text-[var(--muted)]">{selected?.name ?? '—'}</span>
                )}
                <span className="text-xs text-[var(--faint)]">
                  {selected ? `${selected.document_count ?? 0} 个文档` : ''}
                </span>
              </div>
            </>
          )}
        </QueryBoundary>

        {recentItems.length > 0 ? (
          <section className="mt-8 text-left">
            <h2 className="mb-2 px-1 text-xs font-medium text-[var(--faint)]">继续上次提问</h2>
            <ul className="divide-y divide-[var(--border)] overflow-hidden rounded-[var(--radius)] border border-[var(--border)] bg-[var(--card)]">
              {recentItems.map((c) => (
                <li key={c.id}>
                  <Link
                    to={`/chat/${c.id}`}
                    className="flex items-center gap-3 px-3 py-2.5 text-sm transition-colors hover:bg-[var(--hover-bg)]"
                  >
                    <MessageCircle
                      className="size-4 shrink-0 text-[var(--faint)]"
                      aria-hidden="true"
                    />
                    <span className="min-w-0 flex-1 truncate">{c.title || '未命名对话'}</span>
                    <span className="hidden max-w-32 flex-none truncate text-xs text-[var(--muted)] sm:inline">
                      {c.kb_name}
                    </span>
                    <span className="flex-none text-xs text-[var(--faint)]">
                      {fromNow(c.updated_at)}
                    </span>
                  </Link>
                </li>
              ))}
            </ul>
          </section>
        ) : null}

        <p className="mt-10 text-center text-xs text-[var(--faint)]">
          需要管理资料？进入
          <Link to="/kbs" className="mx-1 text-[var(--accent-text)] hover:underline">
            知识库管理
          </Link>
          ，或按 Ctrl K 快速跳转。
        </p>
      </div>
    </div>
  );
}
