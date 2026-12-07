/**
 * 业务设置（/platform/settings，P1）：摄取排除规则（glob 每行一条，支持恢复默认清单）。
 * 自助注册等基础设施开关归后台管理员；每次保存记审计 setting.update。
 */

import { useEffect, useRef, useState } from 'react';
import { RotateCcw, Save } from 'lucide-react';
import { toast } from 'sonner';
import { QueryBoundary } from '@/components/states/query-boundary';
import { Skeleton } from '@/components/ui/skeleton';
import { PageHeader } from '@/components/shared/page-header';
import { Button } from '@/components/ui/button';
import { Textarea } from '@/components/ui/textarea';
import { usePatchPlatformSettings, usePlatformSettings } from '@/hooks/use-admin';

export function PlatformSettingsPage() {
  const settings = usePlatformSettings();
  const patchSettings = usePatchPlatformSettings();

  const [rulesText, setRulesText] = useState('');
  const [loaded, setLoaded] = useState(false);
  // P1-5：载入时快照基线，用于「未保存更改」提示
  const baselineRef = useRef('');

  useEffect(() => {
    if (settings.data && !loaded) {
      const next = (settings.data.exclusion_rules ?? []).join('\n');
      setRulesText(next);
      baselineRef.current = JSON.stringify({ rulesText: next });
      setLoaded(true);
    }
  }, [settings.data, loaded]);

  const dirty = loaded && JSON.stringify({ rulesText }) !== baselineRef.current;

  const handleSave = () => {
    const rules = rulesText
      .split('\n')
      .map((line) => line.trim())
      .filter((line) => line.length > 0);
    patchSettings.mutate(
      { exclusion_rules: rules },
      {
        onSuccess: () => {
          toast.success('设置已保存（已记入审计）');
          baselineRef.current = JSON.stringify({ rulesText });
        },
        onError: (e) => toast.error(e instanceof Error ? e.message : '保存失败'),
      },
    );
  };

  const handleResetRules = () => {
    // 传空数组=清空自定义，回到内置默认清单（后端语义）
    patchSettings.mutate(
      { exclusion_rules: [] },
      {
        onSuccess: () => {
          toast.success('已清空自定义规则，内置敏感文件保护仍生效');
          setRulesText('');
          setLoaded(false);
        },
        onError: (e) => toast.error(e instanceof Error ? e.message : '操作失败'),
      },
    );
  };

  return (
    <div className="w-full max-w-3xl">
      <PageHeader
        title="业务设置"
        description="摄取排除规则；每次保存均记录审计（setting.update）。"
      />

      <QueryBoundary
        query={settings}
        skeleton={
          <div className="space-y-3">
            <Skeleton className="h-8 w-1/3" />
            <Skeleton className="h-40 w-full" />
            <Skeleton className="h-10 w-2/3" />
          </div>
        }
      >
        {(data) => (
          <div className="space-y-6">
            <section className="rounded-[var(--radius)] border border-[var(--border)] bg-[var(--card)] p-4 shadow-[var(--shadow)]">
              <div className="mb-3 flex items-center justify-between">
                <div>
                  <h2 className="text-base font-semibold">摄取排除规则</h2>
                  <p className="text-xs text-[var(--muted)]">
                    追加 glob 规则，每行一条；.env、私钥/证书、secret 等内置敏感文件始终排除，自定义规则不能关闭这些保护。
                  </p>
                </div>
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={handleResetRules}
                  disabled={patchSettings.isPending}
                  title="清空自定义规则；内置敏感文件排除仍然生效"
                >
                  <RotateCcw aria-hidden="true" />
                  恢复默认清单
                </Button>
              </div>
              <Textarea
                value={rulesText}
                onChange={(e) => setRulesText(e.target.value)}
                rows={8}
                className="resize-y font-mono text-xs"
                placeholder={'**/README*\n**/package-lock.json\n**/*.min.js'}
                aria-label="排除规则（每行一条 glob）"
                data-testid="exclusion-rules"
              />
              {data.exclusion_rules_customized === false ? (
                <p className="mt-2 text-xs text-[var(--faint)]">
                  当前没有追加规则；内置敏感文件排除始终生效。编辑保存只会增加自定义排除项。
                </p>
              ) : (
                <p className="mt-2 text-xs text-[var(--faint)]">
                  当前为追加规则；清空并保存（或点「恢复默认清单」）只移除这些追加项，不会关闭内置敏感文件保护。
                </p>
              )}
            </section>

            <div className="sticky bottom-0 z-10 -mx-4 flex items-center justify-end gap-3 border-t border-[var(--border)] bg-[var(--card)] px-4 py-3 sm:-mx-4">
              {dirty ? (
                <span
                  className="mr-auto inline-flex items-center gap-1.5 text-xs text-[var(--warning-text)]"
                  data-testid="settings-dirty-hint"
                >
                  <span className="size-1.5 rounded-full bg-[var(--warning)]" aria-hidden="true" />
                  有未保存的更改
                </span>
              ) : null}
              <Button onClick={handleSave} disabled={patchSettings.isPending} data-testid="save-settings">
                <Save aria-hidden="true" />
                {patchSettings.isPending ? '保存中…' : '保存设置'}
              </Button>
            </div>
          </div>
        )}
      </QueryBoundary>
    </div>
  );
}
