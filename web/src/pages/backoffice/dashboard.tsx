/**
 * 后台概览（/backoffice，P1）：服务状态、摄取任务概览、配置检查清单、版本与运行信息。
 * 数据来自 GET /admin/system/ops/overview（仅运维元数据，不含业务正文）。
 */

import { Link } from 'react-router-dom';
import {
  Activity,
  CheckCircle2,
  Clock,
  Database,
  Server,
  ShieldCheck,
  ToggleLeft,
  XCircle,
} from 'lucide-react';
import { PageHeader } from '@/components/shared/page-header';
import { QueryBoundary } from '@/components/states/query-boundary';
import { Skeleton } from '@/components/ui/skeleton';
import { buttonVariants } from '@/components/ui/button';
import { useOpsOverview, useSystemFeedbackStats } from '@/hooks/use-admin';
import { formatDateTime } from '@/lib/time';
import { cn } from '@/lib/utils';

function StatusDot({ ok }: { ok: boolean }) {
  return (
    <span
      className={cn(
        'inline-flex items-center gap-1.5 rounded-full px-2.5 py-0.5 text-xs font-medium',
        ok
          ? 'bg-[var(--accent-soft)] text-[var(--accent)]'
          : 'bg-[var(--destructive-soft)] text-[var(--destructive)]',
      )}
    >
      {ok ? <CheckCircle2 className="size-3.5" aria-hidden /> : <XCircle className="size-3.5" aria-hidden />}
      {ok ? '正常' : '异常'}
    </span>
  );
}

function Section({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <section className="rounded-[var(--radius)] border border-[var(--border)] bg-[var(--card)] p-4 shadow-[var(--shadow)]">
      <h2 className="mb-3 text-sm font-semibold">{title}</h2>
      {children}
    </section>
  );
}

function Metric({ label, value, hint }: { label: string; value: React.ReactNode; hint?: string }) {
  return (
    <div className="rounded-[var(--radius-sm)] border border-[var(--border)] bg-[var(--background)] px-3 py-2.5">
      <p className="text-xs text-[var(--faint)]">{label}</p>
      <p className="mt-1 text-xl font-semibold tabular-nums">{value}</p>
      {hint ? <p className="mt-0.5 text-[11px] text-[var(--faint)]">{hint}</p> : null}
    </div>
  );
}

function Uptime({ seconds }: { seconds: number }) {
  const d = Math.floor(seconds / 86400);
  const h = Math.floor((seconds % 86400) / 3600);
  const m = Math.floor((seconds % 3600) / 60);
  if (d > 0) return <>{`${d} 天 ${h} 小时`}</>;
  if (h > 0) return <>{`${h} 小时 ${m} 分`}</>;
  return <>{`${m} 分`}</>;
}

export function BackofficeDashboardPage() {
  const overview = useOpsOverview();
  const feedbackStats = useSystemFeedbackStats();

  return (
    <div className="w-full max-w-5xl">
      <PageHeader
        title="后台概览"
        description="服务健康、摄取任务与配置检查；运维细节见「运维监控」。"
        actions={
          <Link to="/backoffice/ops" className={cn(buttonVariants({ variant: 'outline', size: 'sm' }))}>
            <Activity aria-hidden />
            运维监控
          </Link>
        }
      />

      <QueryBoundary
        query={overview}
        skeleton={
          <div className="grid gap-3 sm:grid-cols-2">
            {Array.from({ length: 4 }, (_, i) => (
              <Skeleton key={i} className="h-28 w-full" />
            ))}
          </div>
        }
      >
        {(data) => (
          <div className="grid gap-3 lg:grid-cols-2">
            <Section title="服务状态">
              <ul className="space-y-2 text-sm">
                <li className="flex items-center justify-between gap-2">
                  <span className="inline-flex items-center gap-2 text-[var(--muted)]">
                    <Database className="size-4" aria-hidden /> 数据库
                  </span>
                  <span className="flex items-center gap-2">
                    <span className="text-xs text-[var(--faint)]">{data.db.latency_ms} ms</span>
                    <StatusDot ok={data.db.ok} />
                  </span>
                </li>
                <li className="flex items-center justify-between gap-2">
                  <span className="inline-flex items-center gap-2 text-[var(--muted)]">
                    <Server className="size-4" aria-hidden /> Redis
                  </span>
                  <span className="flex items-center gap-2">
                    <span className="text-xs text-[var(--faint)]">{data.redis.latency_ms} ms</span>
                    <StatusDot ok={data.redis.ok} />
                  </span>
                </li>
                <li className="flex items-center justify-between gap-2">
                  <span className="inline-flex items-center gap-2 text-[var(--muted)]">
                    <Activity className="size-4" aria-hidden /> 队列（default）
                  </span>
                  <span className="text-xs text-[var(--muted)]">
                    排队 {data.queue.pending} · 运行 {data.queue.active} · 重试 {data.queue.retry}
                  </span>
                </li>
                <li className="flex items-center justify-between gap-2">
                  <span className="inline-flex items-center gap-2 text-[var(--muted)]">
                    <Server className="size-4" aria-hidden /> Worker
                  </span>
                  <span className="text-xs text-[var(--muted)]">{data.workers_online} 个在线实例</span>
                </li>
              </ul>
            </Section>

            <Section title="摄取任务">
              <div className="grid grid-cols-2 gap-2 sm:grid-cols-3">
                <Metric label="排队" value={data.ingest.queued} />
                <Metric label="运行中" value={data.ingest.running} />
                <Metric label="近 24h 失败" value={data.ingest.failed_24h} hint={`共 ${data.ingest.total_24h} 个任务`} />
              </div>
            </Section>

            <Section title="反馈趋势（聚合只读）">
              <div className="grid grid-cols-3 gap-2">
                <Metric label="总量" value={feedbackStats.data?.total ?? '—'} />
                <Metric label="近 7 天" value={feedbackStats.data?.last_7_days ?? '—'} />
                <Metric label="近 30 天" value={feedbackStats.data?.last_30_days ?? '—'} />
              </div>
              <p className="mt-2 text-xs text-[var(--faint)]">
                仅展示数量趋势，反馈正文由平台管理员查看。
              </p>
            </Section>

            <Section title="配置检查清单">
              <ul className="grid gap-2 text-sm sm:grid-cols-2">
                {[
                  ['SMTP 邮件', data.checks.smtp_configured],
                  ['单点登录 OIDC', data.checks.oidc_configured],
                  ['模型服务', data.checks.model_service_configured],
                  ['首个知识库', data.checks.has_kb],
                  ['自助注册', data.checks.self_register],
                ].map(([label, ok]) => (
                  <li key={String(label)} className="flex items-center justify-between gap-2 rounded-[var(--radius-sm)] border border-[var(--border)] px-2.5 py-1.5">
                    <span className="text-[var(--muted)]">{label}</span>
                    {ok ? (
                      <CheckCircle2 className="size-4 text-[var(--accent)]" aria-label="已配置" />
                    ) : (
                      <XCircle className="size-4 text-[var(--faint)]" aria-label="未配置" />
                    )}
                  </li>
                ))}
              </ul>
              <div className="mt-3 flex gap-2">
                <Link to="/backoffice/feature-flags" className={cn(buttonVariants({ variant: 'outline', size: 'sm' }))}>
                  <ToggleLeft aria-hidden />
                  功能开关
                </Link>
                <Link to="/backoffice/settings" className={cn(buttonVariants({ variant: 'ghost', size: 'sm' }))}>
                  系统设置
                </Link>
              </div>
            </Section>

            <Section title="版本与运行信息">
              <ul className="space-y-2 text-sm text-[var(--muted)]">
                <li className="flex items-center justify-between">
                  <span className="inline-flex items-center gap-2"><ShieldCheck className="size-4" aria-hidden /> 版本</span>
                  <span className="font-mono text-xs">{data.version}</span>
                </li>
                <li className="flex items-center justify-between gap-4">
                  <span>提交</span>
                  <span className="truncate font-mono text-xs" title={data.commit}>{data.commit || 'unknown'}</span>
                </li>
                <li className="flex items-center justify-between gap-4">
                  <span>构建时间</span>
                  <span className="text-xs">{formatDateTime(data.build_time) || data.build_time || 'unknown'}</span>
                </li>
                <li className="flex items-center justify-between">
                  <span>环境</span>
                  <span className="font-mono text-xs">{data.env}</span>
                </li>
                <li className="flex items-center justify-between">
                  <span className="inline-flex items-center gap-2"><Clock className="size-4" aria-hidden /> 启动时间</span>
                  <span className="text-xs">{formatDateTime(data.started_at) || '—'}</span>
                </li>
                <li className="flex items-center justify-between">
                  <span>已运行</span>
                  <span className="text-xs"><Uptime seconds={data.uptime_seconds} /></span>
                </li>
              </ul>
            </Section>
          </div>
        )}
      </QueryBoundary>
    </div>
  );
}
