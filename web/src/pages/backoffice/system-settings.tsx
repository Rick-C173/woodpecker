/**
 * 系统设置（/backoffice/settings，P1）：运行信息与基础设施配置概览。
 * 自助注册等运行时开关已迁至「功能开关」；排除规则等业务设置归平台管理员。
 */

import { Link } from 'react-router-dom';
import { Cog, ExternalLink } from 'lucide-react';
import { PageHeader } from '@/components/shared/page-header';
import { QueryBoundary } from '@/components/states/query-boundary';
import { Skeleton } from '@/components/ui/skeleton';
import { buttonVariants } from '@/components/ui/button';
import { useOpsOverview } from '@/hooks/use-admin';
import { formatDateTime } from '@/lib/time';
import { cn } from '@/lib/utils';

export function BackofficeSettingsPage() {
  const overview = useOpsOverview();

  return (
    <div className="w-full max-w-3xl">
      <PageHeader
        title="系统设置"
        description="部署与运行信息；运行时能力开关与安全配置分别见「功能开关」「SSO / OIDC」。"
      />
      <QueryBoundary
        query={overview}
        skeleton={<Skeleton className="h-56 w-full" />}
      >
        {(data) => (
          <div className="space-y-3">
            <section className="rounded-[var(--radius)] border border-[var(--border)] bg-[var(--card)] p-4 shadow-[var(--shadow)]">
              <h2 className="mb-3 text-sm font-semibold">运行信息</h2>
              <dl className="grid gap-2 text-sm sm:grid-cols-2">
                <div className="flex items-center justify-between rounded-[var(--radius-sm)] border border-[var(--border)] px-3 py-2">
                  <dt className="text-[var(--muted)]">版本</dt>
                  <dd className="font-mono text-xs">{data.version}</dd>
                </div>
                <div className="flex items-center justify-between rounded-[var(--radius-sm)] border border-[var(--border)] px-3 py-2">
                  <dt className="text-[var(--muted)]">环境</dt>
                  <dd className="font-mono text-xs">{data.env}</dd>
                </div>
                <div className="flex items-center justify-between rounded-[var(--radius-sm)] border border-[var(--border)] px-3 py-2">
                  <dt className="text-[var(--muted)]">启动时间</dt>
                  <dd className="text-xs">{formatDateTime(data.started_at) || '—'}</dd>
                </div>
                <div className="flex items-center justify-between rounded-[var(--radius-sm)] border border-[var(--border)] px-3 py-2">
                  <dt className="text-[var(--muted)]">自助注册</dt>
                  <dd className="text-xs">{data.checks.self_register ? '已开启' : '已关闭'}</dd>
                </div>
              </dl>
            </section>

            <section className="rounded-[var(--radius)] border border-[var(--border)] bg-[var(--card)] p-4 shadow-[var(--shadow)]">
              <h2 className="mb-2 text-sm font-semibold">相关配置</h2>
              <p className="text-xs text-[var(--muted)]">
                自助注册、文件预览、模型选择、Git 自动同步、MCP、全局搜索与反馈由功能开关统一控制；
                SMTP 仅展示发送健康，配置由平台管理员维护。
              </p>
              <div className="mt-3 flex flex-wrap gap-2">
                <Link to="/backoffice/feature-flags" className={cn(buttonVariants({ variant: 'outline', size: 'sm' }))}>
                  <Cog aria-hidden />
                  功能开关
                </Link>
                <Link to="/backoffice/oidc" className={cn(buttonVariants({ variant: 'ghost', size: 'sm' }))}>
                  SSO / OIDC
                </Link>
                <Link to="/backoffice/email-health" className={cn(buttonVariants({ variant: 'ghost', size: 'sm' }))}>
                  邮件发送健康
                  <ExternalLink aria-hidden />
                </Link>
              </div>
            </section>
          </div>
        )}
      </QueryBoundary>
    </div>
  );
}
