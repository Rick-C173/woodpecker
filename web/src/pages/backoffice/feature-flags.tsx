/**
 * 功能开关（/backoffice/feature-flags，P1）：后台管理员运行时启停可选能力。
 * 每次切换立即 PATCH（逐项审计 feature_flag.update）；后端在对应入口强制校验。
 */

import { toast } from 'sonner';
import { ToggleLeft } from 'lucide-react';
import { PageHeader } from '@/components/shared/page-header';
import { QueryBoundary } from '@/components/states/query-boundary';
import { Skeleton } from '@/components/ui/skeleton';
import { Switch } from '@/components/ui/switch';
import { useFeatureFlags, usePatchFeatureFlags } from '@/hooks/use-admin';
import { useAuth } from '@/hooks/use-auth';
import { adminRoleOf } from '@/lib/auth';

const CONFIRM_HINTS: Record<string, string> = {
  self_register: '关闭后登录页自助注册立即失效；已注册账号不受影响。',
  file_preview: '关闭后文档文件预览接口返回 403，前端入口隐藏。',
  model_selection: '关闭后问答页模型选择不可用，使用系统默认模型。',
  auto_sync: '关闭后 Git 定时同步开关接口不可用；webhook 触发不受影响。',
  mcp: '关闭后 /api/v1/mcp 端点不可用。',
  global_search: '关闭后顶栏跨域搜索入口隐藏。',
  feedback: '关闭后问答点踩与反馈写入接口返回 403。',
};

export function BackofficeFeatureFlagsPage() {
  const { user } = useAuth();
  const readOnly = adminRoleOf(user) === 3;
  const flags = useFeatureFlags();
  const patch = usePatchFeatureFlags();

  const toggle = (key: string, enabled: boolean) => {
    patch.mutate(
      { [key]: enabled },
      {
        onSuccess: () => toast.success(`${enabled ? '已开启' : '已关闭'}：${key}`),
        onError: (e) => toast.error(e instanceof Error ? e.message : '保存失败'),
      },
    );
  };

  return (
    <div className="w-full max-w-4xl">
      <PageHeader
        title="功能开关"
        description="运行时启停可选能力；每次变更记入审计（feature_flag.update），后端入口同步生效。"
      />
      {readOnly ? (
        <p className="mb-3 rounded-[var(--radius-sm)] border border-[var(--border)] bg-[var(--hover-bg)] px-3 py-2 text-xs text-[var(--muted)]">
          运维员工为只读角色，只能查看开关状态，修改请由后台管理员操作。
        </p>
      ) : null}
      <QueryBoundary
        query={flags}
        skeleton={
          <div className="space-y-2">
            {Array.from({ length: 5 }, (_, i) => (
              <Skeleton key={i} className="h-16 w-full" />
            ))}
          </div>
        }
        empty={
          <div className="rounded-[var(--radius)] border border-[var(--border)] bg-[var(--card)] p-8 text-center text-sm text-[var(--muted)]">
            <ToggleLeft className="mx-auto mb-2 size-6 text-[var(--faint)]" aria-hidden />
            暂无功能开关
          </div>
        }
      >
        {(items) => (
          <ul className="space-y-2">
            {items.map((item) => (
              <li
                key={item.key}
                className="flex items-start justify-between gap-4 rounded-[var(--radius)] border border-[var(--border)] bg-[var(--card)] px-4 py-3 shadow-[var(--shadow)]"
              >
                <div className="min-w-0">
                  <p className="flex items-center gap-2 text-sm font-medium">
                    <span>{item.description || item.key}</span>
                    <code className="rounded bg-[var(--hover-bg)] px-1.5 py-0.5 font-mono text-[11px] text-[var(--faint)]">
                      {item.key}
                    </code>
                  </p>
                  <p className="mt-1 text-xs text-[var(--faint)]">{CONFIRM_HINTS[item.key] ?? ''}</p>
                </div>
                <div className="flex shrink-0 items-center gap-2">
                  <span className="text-xs text-[var(--muted)]">{item.enabled ? '已开启' : '已关闭'}</span>
                  <Switch
                    checked={item.enabled}
                    disabled={patch.isPending || readOnly}
                    onCheckedChange={(checked) => toggle(item.key, checked)}
                    aria-label={`${item.description || item.key} 开关`}
                  />
                </div>
              </li>
            ))}
          </ul>
        )}
      </QueryBoundary>
    </div>
  );
}
