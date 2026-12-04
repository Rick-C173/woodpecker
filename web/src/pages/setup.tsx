/**
 * 首次启动引导（BOOTSTRAP_MODE=web）：
 * 一次性 token + 同时创建后台管理员与平台管理员；创建成功后转入登录页。
 * 非 web 模式或系统已初始化时显示说明，不提供表单。
 */

import { useEffect, useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { Bird, ShieldCheck } from 'lucide-react';
import { toast } from 'sonner';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { api } from '@/api/client';

interface SetupStatus {
  mode?: string;
  needs_setup?: boolean;
  web_setup_available?: boolean;
  sysadmin_count?: number;
  tenant_admin_count?: number;
}

export function SetupPage() {
  const navigate = useNavigate();
  const [status, setStatus] = useState<SetupStatus | null>(null);
  const [loading, setLoading] = useState(true);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [form, setForm] = useState({
    token: '',
    sysUsername: '',
    sysEmail: '',
    sysPassword: '',
    tenantUsername: '',
    tenantEmail: '',
    tenantPassword: '',
  });

  useEffect(() => {
    let alive = true;
    api
      .GET('/api/v1/setup/status', {})
      .then(({ data }) => {
        if (alive) setStatus((data ?? null) as SetupStatus | null);
      })
      .catch(() => {
        if (alive) setStatus(null);
      })
      .finally(() => {
        if (alive) setLoading(false);
      });
    return () => {
      alive = false;
    };
  }, []);

  const set = (key: keyof typeof form, value: string) =>
    setForm((prev) => ({ ...prev, [key]: value }));

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    setSubmitting(true);
    try {
      const { response } = await api.POST('/api/v1/setup/bootstrap', {
        body: {
          token: form.token,
          sysadmin: {
            username: form.sysUsername,
            email: form.sysEmail || undefined,
            password: form.sysPassword,
          },
          tenant_admin: {
            username: form.tenantUsername,
            email: form.tenantEmail || undefined,
            password: form.tenantPassword,
          },
        },
      });
      if (!response.ok) {
        setError('初始化失败，请检查 token 与账号信息');
        return;
      }
      toast.success('初始化完成，请登录');
      navigate('/login', { replace: true });
    } catch (err) {
      setError(err instanceof Error ? err.message : '初始化失败，请稍后重试');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="flex min-h-screen items-center justify-center bg-[var(--background)] px-4 py-10">
      <div className="w-full max-w-2xl">
        <div className="mb-6 flex items-center gap-2">
          <span className="flex size-9 items-center justify-center rounded-[var(--radius)] bg-[var(--accent)] text-[var(--on-accent)]">
            <Bird className="size-5" aria-hidden />
          </span>
          <div>
            <h1 className="text-lg font-semibold">初始化 Woodpecker</h1>
            <p className="text-xs text-[var(--muted)]">创建后台管理员与平台管理员（无超级管理员）</p>
          </div>
        </div>

        {loading ? (
          <p className="text-sm text-[var(--muted)]">检查初始化状态…</p>
        ) : !status?.web_setup_available ? (
          <div className="rounded-[var(--radius)] border border-[var(--border)] bg-[var(--card)] p-6 shadow-[var(--shadow)]">
            <div className="flex items-center gap-2 text-sm font-medium">
              <ShieldCheck className="size-4" aria-hidden />
              Web 初始化未开放
            </div>
            <p className="mt-2 text-sm text-[var(--muted)]">
              当前部署未启用 Web 首次引导，或系统已有管理员。请使用部署预置（BOOTSTRAP_MODE=env）或
              <code className="mx-1 rounded bg-[var(--muted-bg)] px-1">adminctl</code>
              完成初始化。
            </p>
            <Link to="/login" className="mt-4 inline-block text-sm text-[var(--accent-text)] hover:underline">
              返回登录
            </Link>
          </div>
        ) : (
          <form
            onSubmit={submit}
            className="space-y-6 rounded-[var(--radius)] border border-[var(--border)] bg-[var(--card)] p-6 shadow-[var(--shadow)]"
          >
            <div className="space-y-1.5">
              <Label htmlFor="setup-token">一次性引导口令 *</Label>
              <Input
                id="setup-token"
                type="password"
                autoComplete="off"
                value={form.token}
                onChange={(e) => set('token', e.target.value)}
                placeholder="BOOTSTRAP_TOKEN"
                required
              />
            </div>

            <div className="grid gap-6 sm:grid-cols-2">
              <AccountFields
                title="后台管理员（运维）"
                prefix="sys"
                values={{ username: form.sysUsername, email: form.sysEmail, password: form.sysPassword }}
                onChange={set}
              />
              <AccountFields
                title="平台管理员（业务）"
                prefix="tenant"
                values={{
                  username: form.tenantUsername,
                  email: form.tenantEmail,
                  password: form.tenantPassword,
                }}
                onChange={set}
              />
            </div>

            {error ? (
              <p className="rounded-[var(--radius)] bg-[var(--destructive-soft)] px-3 py-2 text-xs text-[var(--destructive)]">
                {error}
              </p>
            ) : null}

            <div className="flex items-center justify-between">
              <Link to="/login" className="text-sm text-[var(--muted)] hover:text-[var(--foreground)]">
                返回登录
              </Link>
              <Button type="submit" disabled={submitting}>
                {submitting ? '初始化中…' : '完成初始化'}
              </Button>
            </div>
          </form>
        )}
      </div>
    </div>
  );
}

function AccountFields({
  title,
  prefix,
  values,
  onChange,
}: {
  title: string;
  prefix: 'sys' | 'tenant';
  values: { username: string; email: string; password: string };
  onChange: (key: 'sysUsername' | 'sysEmail' | 'sysPassword' | 'tenantUsername' | 'tenantEmail' | 'tenantPassword', value: string) => void;
}) {
  const usernameKey = `${prefix}Username` as const;
  const emailKey = `${prefix}Email` as const;
  const passwordKey = `${prefix}Password` as const;
  return (
    <section className="space-y-3">
      <h2 className="text-sm font-semibold">{title}</h2>
      <div className="space-y-1.5">
        <Label htmlFor={`${prefix}-username`}>登录名 *</Label>
        <Input
          id={`${prefix}-username`}
          value={values.username}
          onChange={(e) => onChange(usernameKey, e.target.value)}
          required
        />
      </div>
      <div className="space-y-1.5">
        <Label htmlFor={`${prefix}-email`}>邮箱</Label>
        <Input
          id={`${prefix}-email`}
          type="email"
          value={values.email}
          onChange={(e) => onChange(emailKey, e.target.value)}
        />
      </div>
      <div className="space-y-1.5">
        <Label htmlFor={`${prefix}-password`}>初始密码 *</Label>
        <Input
          id={`${prefix}-password`}
          type="password"
          autoComplete="new-password"
          value={values.password}
          onChange={(e) => onChange(passwordKey, e.target.value)}
          required
          minLength={8}
        />
      </div>
    </section>
  );
}
