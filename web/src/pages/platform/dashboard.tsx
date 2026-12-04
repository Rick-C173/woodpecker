/**
 * 平台概览（/platform，P1）：业务计数、新手引导检查清单、最近反馈。
 * 数据来自 GET /admin/platform/overview（含反馈摘要，仅平台管理员可见）。
 */

import { Link } from 'react-router-dom';
import {
  BookOpen,
  CheckCircle2,
  Circle,
  FileText,
  LibraryBig,
  MessageSquareWarning,
  UserPlus,
  Users,
} from 'lucide-react';
import { PageHeader } from '@/components/shared/page-header';
import { QueryBoundary } from '@/components/states/query-boundary';
import { Skeleton } from '@/components/ui/skeleton';
import { buttonVariants } from '@/components/ui/button';
import { usePlatformOverview } from '@/hooks/use-admin';
import { formatDateTime } from '@/lib/time';
import { cn } from '@/lib/utils';

function StatCard({
  label,
  value,
  hint,
  icon: Icon,
}: {
  label: string;
  value: React.ReactNode;
  hint?: string;
  icon: React.ComponentType<{ className?: string }>;
}) {
  return (
    <div className="rounded-[var(--radius)] border border-[var(--border)] bg-[var(--card)] p-4 shadow-[var(--shadow)]">
      <div className="flex items-center justify-between">
        <p className="text-xs text-[var(--faint)]">{label}</p>
        <Icon className="size-4 text-[var(--faint)]" aria-hidden />
      </div>
      <p className="mt-1 text-2xl font-semibold tabular-nums">{value}</p>
      {hint ? <p className="mt-0.5 text-[11px] text-[var(--faint)]">{hint}</p> : null}
    </div>
  );
}

const REASON_LABEL: Record<number, string> = { 1: '答案不相关', 2: '引用错误', 3: '内容过时', 4: '其他' };

export function PlatformDashboardPage() {
  const overview = usePlatformOverview();

  return (
    <div className="w-full max-w-5xl">
      <PageHeader
        title="平台概览"
        description="用户、知识库与内容概况；按引导清单完成首个知识库的接入。"
        actions={
          <Link to="/platform/users" className={cn(buttonVariants({ variant: 'outline', size: 'sm' }))}>
            <UserPlus aria-hidden />
            添加用户
          </Link>
        }
      />
      <QueryBoundary
        query={overview}
        skeleton={
          <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
            {Array.from({ length: 4 }, (_, i) => (
              <Skeleton key={i} className="h-24 w-full" />
            ))}
          </div>
        }
      >
        {(data) => (
          <div className="space-y-4">
            <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
              <StatCard
                label="用户"
                value={data.users_total}
                hint={`${data.users_active} 个启用`}
                icon={Users}
              />
              <StatCard label="知识库" value={data.kbs_total} icon={LibraryBig} />
              <StatCard
                label="文档"
                value={data.documents_total}
                hint={`${data.documents_ready} 就绪 · ${data.documents_failed} 失败`}
                icon={FileText}
              />
              <StatCard
                label="反馈"
                value={data.feedbacks_total}
                hint={`${data.conversations_total} 个会话`}
                icon={MessageSquareWarning}
              />
            </div>

            <div className="grid gap-3 lg:grid-cols-2">
              <section className="rounded-[var(--radius)] border border-[var(--border)] bg-[var(--card)] p-4 shadow-[var(--shadow)]">
                <h2 className="mb-3 text-sm font-semibold">新手引导</h2>
                <ul className="space-y-2 text-sm">
                  {[
                    ['创建知识库', data.checklist?.has_kb, '/kbs'],
                    ['接入知识源', data.checklist?.has_document, '/kbs'],
                    ['邀请成员', data.checklist?.has_member, '/platform/invitations'],
                    ['开始问答', data.checklist?.has_conversation, '/'],
                  ].map(([label, done, to]) => (
                    <li key={String(label)} className="flex items-center justify-between gap-2">
                      <span className="inline-flex items-center gap-2 text-[var(--muted)]">
                        {done ? (
                          <CheckCircle2 className="size-4 text-[var(--accent)]" aria-hidden />
                        ) : (
                          <Circle className="size-4 text-[var(--faint)]" aria-hidden />
                        )}
                        {label}
                      </span>
                      <Link to={String(to)} className="text-xs text-[var(--accent-text)] hover:underline">
                        {done ? '查看' : '去完成'}
                      </Link>
                    </li>
                  ))}
                </ul>
                <div className="mt-3 grid grid-cols-2 gap-2 text-xs text-[var(--muted)]">
                  <span className={cn('rounded-[var(--radius-sm)] border border-[var(--border)] px-2.5 py-1.5', !data.checklist?.smtp_configured && 'text-[var(--faint)]')}>
                    邮件：{data.checklist?.smtp_configured ? '已配置' : '未配置'}
                  </span>
                  <span className={cn('rounded-[var(--radius-sm)] border border-[var(--border)] px-2.5 py-1.5', !data.checklist?.model_service_configured && 'text-[var(--faint)]')}>
                    模型服务：{data.checklist?.model_service_configured ? '已配置' : '未配置'}
                  </span>
                </div>
              </section>

              <section className="rounded-[var(--radius)] border border-[var(--border)] bg-[var(--card)] p-4 shadow-[var(--shadow)]">
                <div className="mb-3 flex items-center justify-between">
                  <h2 className="text-sm font-semibold">最近反馈</h2>
                  <Link to="/platform/feedbacks" className="text-xs text-[var(--accent-text)] hover:underline">
                    全部反馈 →
                  </Link>
                </div>
                {(data.recent_feedbacks ?? []).length === 0 ? (
                  <p className="flex items-center gap-2 py-6 text-sm text-[var(--faint)]">
                    <BookOpen className="size-4" aria-hidden />
                    暂无反馈
                  </p>
                ) : (
                  <ul className="space-y-2">
                    {(data.recent_feedbacks ?? []).map((f) => (
                      <li key={f.id} className="rounded-[var(--radius-sm)] border border-[var(--border)] px-3 py-2">
                        <div className="flex items-center justify-between gap-2 text-xs text-[var(--faint)]">
                          <span>{f.username || '—'} · {REASON_LABEL[f.reason ?? 0] ?? '反馈'}</span>
                          <span>{formatDateTime(f.created_at) || ''}</span>
                        </div>
                        <p className="mt-1 line-clamp-2 text-sm text-[var(--muted)]">{f.message_text || '（无摘要）'}</p>
                      </li>
                    ))}
                  </ul>
                )}
              </section>
            </div>
          </div>
        )}
      </QueryBoundary>
    </div>
  );
}
