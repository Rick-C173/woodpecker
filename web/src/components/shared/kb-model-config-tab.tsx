/**
 * 知识库级模型配置：
 * - 二期：重排（rerank）模型覆盖，查询期生效、无需重建索引；
 * - 三期：向量（embedding）模型覆盖，索引期模型，切换后需重建索引。
 */

import { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { toast } from 'sonner';
import { ExternalLink, Info, Layers, RefreshCw, SlidersHorizontal } from 'lucide-react';
import { ErrorState } from '@/components/states/error-state';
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
  useKBEmbeddingConfig,
  useKBRerankConfig,
  useReindexKB,
  useUpdateKBEmbeddingConfig,
  useUpdateKBRerankConfig,
} from '@/hooks/use-kb-model-config';

const GLOBAL = 'global';

export function KbModelConfigTab({ kbId }: { kbId: number }) {
  return (
    <div className="max-w-2xl space-y-4">
      <EmbeddingSection kbId={kbId} />
      <RerankSection kbId={kbId} />
      <section className="rounded-[var(--radius)] border border-[var(--border)] bg-[var(--card)] p-4 text-xs text-[var(--muted)]">
        <h4 className="mb-1 text-sm font-semibold text-[var(--foreground)]">生效范围</h4>
        向量与重排配置仅作用于本知识库；对话模型由每个用户在提问时自行选择。修改均记录审计，
        覆盖失效时自动回退全局默认，不会中断检索与问答。
      </section>
    </div>
  );
}

/* ------------------------------ 向量模型（三期） ------------------------------ */

function EmbeddingSection({ kbId }: { kbId: number }) {
  const query = useKBEmbeddingConfig(kbId);
  const update = useUpdateKBEmbeddingConfig(kbId);
  const reindex = useReindexKB(kbId);
  const items = query.data?.items ?? [];
  const current = query.data?.embedding_entry_id ?? null;
  const pending = query.data?.pending_chunks ?? 0;
  const [value, setValue] = useState<string>(GLOBAL);

  useEffect(() => {
    setValue(current === null ? GLOBAL : String(current));
  }, [current]);

  if (query.isPending) {
    return <Skeleton className="h-56 w-full" />;
  }
  if (query.isError) {
    return <ErrorState error={query.error} onRetry={() => void query.refetch()} />;
  }

  const dirty = (current === null ? GLOBAL : String(current)) !== value;

  const save = () => {
    update.mutate(value === GLOBAL ? null : Number(value), {
      onSuccess: () => toast.success('向量模型已保存'),
      onError: (e) => toast.error(e instanceof Error ? e.message : '保存失败，请稍后重试'),
    });
  };

  const runReindex = () => {
    reindex.mutate(undefined, {
      onSuccess: (n) => {
        toast.success(n > 0 ? `已入队 ${n} 个文档重建索引` : '没有需要重建的已就绪文档');
        void query.refetch();
      },
      onError: (e) => toast.error(e instanceof Error ? e.message : '重建索引失败'),
    });
  };

  return (
    <section className="panel space-y-4">
      <div className="flex items-start gap-3">
        <span
          className="flex size-9 shrink-0 items-center justify-center rounded-[var(--radius)] bg-[var(--accent-weak)] text-[var(--accent-text)]"
          aria-hidden="true"
        >
          <Layers className="size-4" />
        </span>
        <div className="min-w-0">
          <h3 className="text-sm font-semibold">向量模型（Embedding）</h3>
          <p className="mt-0.5 text-xs text-[var(--muted)]">
            用于文档切块与查询向量化。切换后旧向量不再参与向量检索，需重建索引恢复完整召回；
            关键词检索不受影响。
          </p>
        </div>
      </div>

      {items.length === 0 ? (
        <div className="rounded-[var(--radius)] border border-dashed border-[var(--border)] px-4 py-5 text-center text-sm text-[var(--muted)]">
          还没有可用的向量模型。
          <Link
            to="/platform/models"
            className="mx-1 inline-flex items-center gap-0.5 text-[var(--accent-text)] hover:underline"
          >
            去模型服务配置
            <ExternalLink className="size-3" aria-hidden="true" />
          </Link>
        </div>
      ) : (
        <div className="space-y-2">
          <label className="text-xs font-medium text-[var(--muted)]" htmlFor="kb-embedding">
            本库使用的向量模型
          </label>
          <Select value={value} onValueChange={setValue}>
            <SelectTrigger
              id="kb-embedding"
              className="w-full max-w-md"
              aria-label="选择向量模型"
            >
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value={GLOBAL}>跟随全局默认</SelectItem>
              {items.map((item) => (
                <SelectItem key={item.id} value={String(item.id)} disabled={!item.enabled}>
                  {item.model_name} · {item.service_name}
                  {item.enabled ? '' : '（服务未启用）'}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          <p className="flex items-start gap-1.5 text-xs text-[var(--faint)]">
            <Info className="mt-0.5 size-3.5 shrink-0" aria-hidden="true" />
            库内向量固定 1024 维，仅支持输出 1024 维的模型；切换后需重建索引。
          </p>
        </div>
      )}

      {pending > 0 ? (
        <div className="flex flex-wrap items-center justify-between gap-2 rounded-[var(--radius)] border border-[var(--border-strong)] bg-[var(--primary-soft)] px-3 py-2 text-xs text-[var(--muted)]">
          <span>有 {pending} 个分块尚未使用当前向量模型，向量检索暂不使用它们。</span>
          <Button size="sm" variant="outline" onClick={runReindex} disabled={reindex.isPending}>
            <RefreshCw className={reindex.isPending ? 'animate-spin' : undefined} aria-hidden="true" />
            {reindex.isPending ? '入队中…' : '重建本库索引'}
          </Button>
        </div>
      ) : null}

      <div className="flex flex-wrap items-center gap-2">
        <Button onClick={save} disabled={!dirty || update.isPending || items.length === 0}>
          {update.isPending ? '保存中…' : '保存'}
        </Button>
        {dirty ? <span className="text-xs text-[var(--faint)]">有未保存的更改</span> : null}
        {pending > 0 ? (
          <span className="text-xs text-[var(--faint)]">建议保存后重建索引</span>
        ) : null}
      </div>
    </section>
  );
}

/* ------------------------------ 重排模型（二期） ------------------------------ */

function RerankSection({ kbId }: { kbId: number }) {
  const query = useKBRerankConfig(kbId);
  const update = useUpdateKBRerankConfig(kbId);
  const items = query.data?.items ?? [];
  const current = query.data?.rerank_entry_id ?? null;
  const [value, setValue] = useState<string>(GLOBAL);

  useEffect(() => {
    setValue(current === null ? GLOBAL : String(current));
  }, [current]);

  if (query.isPending) {
    return <Skeleton className="h-48 w-full" />;
  }
  if (query.isError) {
    return <ErrorState error={query.error} onRetry={() => void query.refetch()} />;
  }

  const dirty = (current === null ? GLOBAL : String(current)) !== value;

  const save = () => {
    update.mutate(value === GLOBAL ? null : Number(value), {
      onSuccess: () => toast.success('重排模型已保存'),
      onError: (e) => toast.error(e instanceof Error ? e.message : '保存失败，请稍后重试'),
    });
  };

  return (
    <section className="panel space-y-4">
      <div className="flex items-start gap-3">
        <span
          className="flex size-9 shrink-0 items-center justify-center rounded-[var(--radius)] bg-[var(--accent-weak)] text-[var(--accent-text)]"
          aria-hidden="true"
        >
          <SlidersHorizontal className="size-4" />
        </span>
        <div className="min-w-0">
          <h3 className="text-sm font-semibold">重排模型（Rerank）</h3>
          <p className="mt-0.5 text-xs text-[var(--muted)]">
            检索先召回 Top 50，再由重排模型对「问题 + 候选片段」重新打分。查询期生效，
            切换后下一条提问立即使用，无需重建索引。
          </p>
        </div>
      </div>

      {items.length === 0 ? (
        <div className="rounded-[var(--radius)] border border-dashed border-[var(--border)] px-4 py-5 text-center text-sm text-[var(--muted)]">
          还没有可用的重排模型。
          <Link
            to="/platform/models"
            className="mx-1 inline-flex items-center gap-0.5 text-[var(--accent-text)] hover:underline"
          >
            去模型服务配置
            <ExternalLink className="size-3" aria-hidden="true" />
          </Link>
        </div>
      ) : (
        <div className="space-y-2">
          <label className="text-xs font-medium text-[var(--muted)]" htmlFor="kb-rerank">
            本库使用的重排模型
          </label>
          <Select value={value} onValueChange={setValue}>
            <SelectTrigger id="kb-rerank" className="w-full max-w-md" aria-label="选择重排模型">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value={GLOBAL}>跟随全局默认（推荐）</SelectItem>
              {items.map((item) => (
                <SelectItem key={item.id} value={String(item.id)} disabled={!item.enabled}>
                  {item.model_name} · {item.service_name}
                  {item.enabled ? '' : '（服务未启用）'}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          <p className="flex items-start gap-1.5 text-xs text-[var(--faint)]">
            <Info className="mt-0.5 size-3.5 shrink-0" aria-hidden="true" />
            覆盖失效（条目删除/服务停用）时自动回退全局默认，不会中断检索与问答。
          </p>
        </div>
      )}

      <div className="flex items-center gap-2">
        <Button onClick={save} disabled={!dirty || update.isPending || items.length === 0}>
          {update.isPending ? '保存中…' : '保存'}
        </Button>
        {dirty ? <span className="text-xs text-[var(--faint)]">有未保存的更改</span> : null}
      </div>
    </section>
  );
}
