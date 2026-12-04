/**
 * 邮件发送健康（/backoffice/email-health，P1，只读）：SMTP 配置概要 + 待接受邀请/近 24h 失败。
 * 不展示密码；配置由平台管理员在 /platform/email 维护。
 */

import { Link } from 'react-router-dom';
import { CheckCircle2, Mail, XCircle } from 'lucide-react';
import { PageHeader } from '@/components/shared/page-header';
import { QueryBoundary } from '@/components/states/query-boundary';
import { Skeleton } from '@/components/ui/skeleton';
import { buttonVariants } from '@/components/ui/button';
import { useEmailHealth } from '@/hooks/use-admin';
import { cn } from '@/lib/utils';

export function BackofficeEmailHealthPage() {
  const health = useEmailHealth();

  return (
    <div className="w-full max-w-3xl">
      <PageHeader
        title="邮件发送健康"
        description="只读视图：SMTP 是否配置、待接受邀请与近 24 小时发送失败数。"
      />
      <QueryBoundary query={health} skeleton={<Skeleton className="h-48 w-full" />}>
        {(data) => (
          <div className="space-y-3">
            <section className="rounded-[var(--radius)] border border-[var(--border)] bg-[var(--card)] p-4 shadow-[var(--shadow)]">
              <div className="flex items-center justify-between gap-3">
                <div className="flex items-center gap-2 text-sm font-semibold">
                  <Mail className="size-4 text-[var(--muted)]" aria-hidden />
                  SMTP 配置
                </div>
                {data.configured ? (
                  <span className="inline-flex items-center gap-1.5 rounded-full bg-[var(--accent-soft)] px-2.5 py-0.5 text-xs font-medium text-[var(--accent)]">
                    <CheckCircle2 className="size-3.5" aria-hidden /> 已配置
                  </span>
                ) : (
                  <span className="inline-flex items-center gap-1.5 rounded-full bg-[var(--destructive-soft)] px-2.5 py-0.5 text-xs font-medium text-[var(--destructive)]">
                    <XCircle className="size-3.5" aria-hidden /> 未配置
                  </span>
                )}
              </div>
              {data.configured ? (
                <dl className="mt-3 grid gap-2 text-sm sm:grid-cols-2">
                  <div className="flex items-center justify-between rounded-[var(--radius-sm)] border border-[var(--border)] px-3 py-2">
                    <dt className="text-[var(--muted)]">主机</dt>
                    <dd className="font-mono text-xs">{data.host}:{data.port}</dd>
                  </div>
                  <div className="flex items-center justify-between rounded-[var(--radius-sm)] border border-[var(--border)] px-3 py-2">
                    <dt className="text-[var(--muted)]">发件人</dt>
                    <dd className="truncate text-xs" title={data.from}>{data.from}</dd>
                  </div>
                </dl>
              ) : (
                <p className="mt-3 text-xs text-[var(--muted)]">
                  尚未配置 SMTP，邀请将只生成激活链接。
                  <Link to="/platform/email" className="ml-1 underline">前往平台邮件配置 →</Link>
                </p>
              )}
              {data.error ? (
                <p className="mt-2 break-all font-mono text-xs text-[var(--destructive)]">{data.error}</p>
              ) : null}
            </section>

            <section className="grid gap-3 sm:grid-cols-2">
              <div className="rounded-[var(--radius)] border border-[var(--border)] bg-[var(--card)] p-4 shadow-[var(--shadow)]">
                <p className="text-xs text-[var(--faint)]">待接受邀请</p>
                <p className="mt-1 text-2xl font-semibold tabular-nums">{data.pending_invites}</p>
              </div>
              <div className="rounded-[var(--radius)] border border-[var(--border)] bg-[var(--card)] p-4 shadow-[var(--shadow)]">
                <p className="text-xs text-[var(--faint)]">近 24h 发送失败</p>
                <p className={cn('mt-1 text-2xl font-semibold tabular-nums', data.failed_invites_24h > 0 && 'text-[var(--destructive)]')}>
                  {data.failed_invites_24h}
                </p>
              </div>
            </section>

            <div>
              <Link to="/backoffice/ops" className={cn(buttonVariants({ variant: 'outline', size: 'sm' }))}>
                查看运维监控
              </Link>
            </div>
          </div>
        )}
      </QueryBoundary>
    </div>
  );
}
