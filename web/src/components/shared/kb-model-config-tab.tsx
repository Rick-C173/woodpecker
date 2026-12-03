/**
 * 知识库级模型配置（二期）：管理员设置重排（rerank）模型覆盖。
 * 说明：rerank 在查询期对召回候选重新排序，切换即时生效、无需重建索引；
 * 向量（embedding）是索引期模型，切换需重建索引，放三期。
 */

import { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { toast } from 'sonner';
import { ExternalLink, Info, SlidersHorizontal } from 'lucide-react';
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
import { useKBRerankConfig, useUpdateKBRerankConfig } from '@/hooks/use-kb-model-config';

const GLOBAL = 'global';

export function KbModelConfigTab({ kbId }: { kbId: number }) {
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
    <div className="max-w-2xl space-y-4">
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
              to="/admin/models"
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
                  <SelectItem
                    key={item.id}
                    value={String(item.id)}
                    disabled={!item.enabled}
                  >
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

      <section className="rounded-[var(--radius)] border border-[var(--border)] bg-[var(--card)] p-4 text-xs text-[var(--muted)]">
        <h4 className="mb-1 text-sm font-semibold text-[var(--foreground)]">关于向量模型</h4>
        向量（embedding）是索引期模型，同一知识库的向量必须来自同一模型；切换需要重建索引，
        因此按知识库覆盖放在三期，本期只开放重排模型。
      </section>
    </div>
  );
}
