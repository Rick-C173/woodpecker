/**
 * 运维监控（/backoffice/ops，P1）：DB/Redis 探针、队列深度、Worker、近 24h 摄取任务。
 * 只读运维元数据；不含知识库正文与密钥。
 */

import { Activity, Database, HardDrive, Server } from 'lucide-react';
import { PageHeader } from '@/components/shared/page-header';
import { QueryBoundary } from '@/components/states/query-boundary';
import { Skeleton } from '@/components/ui/skeleton';
import { useOpsOverview } from '@/hooks/use-admin';
import { cn } from '@/lib/utils';

function Panel({ title, icon: Icon, children }: { title: string; icon: React.ComponentType<{ className?: string }>; children: React.ReactNode }) {
  return (
    <section className="rounded-[var(--radius)] border border-[var(--border)] bg-[var(--card)] p-4 shadow-[var(--shadow)]">
      <h2 className="mb-3 flex items-center gap-2 text-sm font-semibold">
        <Icon className="size-4 text-[var(--muted)]" aria-hidden />
        {title}
      </h2>
      {children}
    </section>
  );
}

function CheckLine({ label, ok, latency, error }: { label: string; ok: boolean; latency: number; error?: string }) {
  return (
    <div className="flex items-start justify-between gap-3 border-b border-[var(--border)] py-2 last:border-b-0">
      <div>
        <p className="text-sm">{label}</p>
        {error ? <p className="mt-0.5 break-all font-mono text-[11px] text-[var(--destructive)]">{error}</p> : null}
      </div>
      <div className="text-right">
        <span
          className={cn(
            'text-xs font-medium',
            ok ? 'text-[var(--accent)]' : 'text-[var(--destructive)]',
          )}
        >
          {ok ? '正常' : '异常'}
        </span>
        <p className="text-[11px] text-[var(--faint)]">{latency} ms</p>
      </div>
    </div>
  );
}

function Stat({ label, value }: { label: string; value: React.ReactNode }) {
  return (
    <div className="rounded-[var(--radius-sm)] border border-[var(--border)] px-3 py-2">
      <p className="text-xs text-[var(--faint)]">{label}</p>
      <p className="mt-1 text-lg font-semibold tabular-nums">{value}</p>
    </div>
  );
}

function formatBytes(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  const units = ['KB', 'MB', 'GB', 'TB'];
  let v = bytes / 1024;
  let i = 0;
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024;
    i += 1;
  }
  return `${v.toFixed(1)} ${units[i]}`;
}

export function BackofficeOpsPage() {
  const overview = useOpsOverview();

  return (
    <div className="w-full max-w-5xl">
      <PageHeader
        title="运维监控"
        description="数据库、Redis、asynq 队列与 Worker 的实时状态；摄取任务近 24 小时统计。"
      />
      <QueryBoundary
        query={overview}
        skeleton={
          <div className="grid gap-3 lg:grid-cols-2">
            {Array.from({ length: 4 }, (_, i) => (
              <Skeleton key={i} className="h-40 w-full" />
            ))}
          </div>
        }
      >
        {(data) => (
          <div className="grid gap-3 lg:grid-cols-2">
            <Panel title="数据库" icon={Database}>
              <CheckLine label="连接探针" ok={data.db.ok} latency={data.db.latency_ms} error={data.db.error} />
              <div className="mt-3 grid grid-cols-3 gap-2">
                <Stat label="打开连接" value={data.db.open_connections ?? 0} />
                <Stat label="使用中" value={data.db.in_use ?? 0} />
                <Stat label="空闲" value={data.db.idle ?? 0} />
              </div>
            </Panel>

            <Panel title="Redis" icon={Server}>
              <CheckLine label="Ping" ok={data.redis.ok} latency={data.redis.latency_ms} error={data.redis.error} />
              <p className="mt-2 text-xs text-[var(--faint)]">队列与默认模型配置缓存共用 Redis。</p>
            </Panel>

            <Panel title="队列与 Worker" icon={Activity}>
              {data.queue.error ? (
                <p className="break-all font-mono text-xs text-[var(--destructive)]">{data.queue.error}</p>
              ) : (
                <div className="grid grid-cols-2 gap-2 sm:grid-cols-3">
                  <Stat label="排队" value={data.queue.pending} />
                  <Stat label="运行中" value={data.queue.active} />
                  <Stat label="计划" value={data.queue.scheduled} />
                  <Stat label="重试" value={data.queue.retry} />
                  <Stat label="归档" value={data.queue.archived} />
                  <Stat label="在线 Worker" value={data.workers_online} />
                </div>
              )}
            </Panel>

            <Panel title="摄取任务（近 24h）" icon={HardDrive}>
              <div className="grid grid-cols-2 gap-2 sm:grid-cols-3">
                <Stat label="排队" value={data.ingest.queued} />
                <Stat label="运行中" value={data.ingest.running} />
                <Stat label="失败" value={data.ingest.failed_24h} />
                <Stat label="成功" value={data.ingest.success_24h} />
                <Stat label="总任务" value={data.ingest.total_24h} />
                <Stat label="上传目录" value={formatBytes(data.storage.upload_dir_bytes)} />
              </div>
              {data.storage.error ? (
                <p className="mt-2 break-all font-mono text-xs text-[var(--destructive)]">{data.storage.error}</p>
              ) : null}
            </Panel>
          </div>
        )}
      </QueryBoundary>
    </div>
  );
}
