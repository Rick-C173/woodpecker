/**
 * 持邀注册页（FR-16，公开路由 /register?invite=<token>）：
 * 加载时校验邀请（邮箱只读展示）→ 用户名/密码表单 → /auth/register/invited。
 * 无效/过期/已用分别给出明确提示并引导联系管理员。
 */

import { useEffect, useState } from 'react';
import { Link, useNavigate, useSearchParams } from 'react-router-dom';
import { useForm } from 'react-hook-form';
import { zodResolver } from '@hookform/resolvers/zod';
import { z } from 'zod';
import { ThemeToggleButton } from '@/components/theme/theme-controls';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { setAuth, adminRoleOf, type AuthUser } from '@/lib/auth';
import { api } from '@/api/client';
import { usePublicSelfRegister } from '@/hooks/use-feature-flags';

const registerSchema = z.object({
  username: z.string().min(1, '请输入用户名'),
  password: z.string().refine((v) => Array.from(v).length >= 8, '密码至少 8 位'),
});

type RegisterFormValues = z.infer<typeof registerSchema>;

type LoadState =
  | { kind: 'loading' }
  | { kind: 'valid'; email: string; expires: string; username: string; displayName: string }
  | { kind: 'invalid'; message: string };

/** 注册成功后的落点：普通用户回问答首页，管理员/运维员工进入对应后台。 */
function homeFor(user: AuthUser): string {
  const role = adminRoleOf(user);
  if (role === 1 || role === 3) return '/backoffice';
  if (role === 2) return '/platform';
  return '/';
}

export function RegisterPage() {
  const navigate = useNavigate();
  const [searchParams] = useSearchParams();
  const token = searchParams.get('invite') ?? '';
  const selfRegister = usePublicSelfRegister(!token);
  const [load, setLoad] = useState<LoadState>({ kind: 'loading' });
  const [error, setError] = useState<string | null>(null);

  const form = useForm<RegisterFormValues>({
    resolver: zodResolver(registerSchema),
    defaultValues: { username: '', password: '' },
  });

  useEffect(() => {
    if (!token) {
      // 无邀请参数时等待公开开关；开启后渲染普通自助注册表单。
      return;
    }
    void (async () => {
      try {
        const { data, response } = await api.GET('/api/v1/auth/invitations/{token}', {
          params: { path: { token } },
        });
        if (!response.ok) {
          setLoad({ kind: 'invalid', message: '邀请无效或已过期，请联系管理员重新邀请。' });
          return;
        }
        setLoad({
          kind: 'valid',
          email: data?.email ?? '',
          expires: data?.expires_at ?? '',
          username: data?.username ?? '',
          displayName: data?.display_name ?? '',
        });
        if (data?.username) form.setValue('username', data.username);
      } catch {
        setLoad({ kind: 'invalid', message: '邀请校验失败，请稍后重试或联系管理员。' });
      }
    })();
  }, [token, form]);

  const onSubmit = form.handleSubmit(async (values) => {
    setError(null);
    try {
      const { data, response } = token
        ? await api.POST('/api/v1/auth/register/invited', {
            body: { token, username: values.username, password: values.password },
          })
        : await api.POST('/api/v1/auth/register', {
            body: { username: values.username, password: values.password },
          });
      if (!response.ok || !data?.token) {
        setError('注册失败，请稍后重试');
        return;
      }
      const user: AuthUser = {
        user_id: data.user_id ?? 0,
        username: data.username ?? '',
        is_admin: data.is_admin ?? false,
        role: data.role === 1 || data.role === 2 || data.role === 3 ? data.role : data.is_admin ? 1 : 0,
        must_change_password: data.must_change_password ?? false,
        display_name: data.display_name ?? undefined,
      };
      setAuth(data.token, user);
      navigate(homeFor(user), { replace: true });
    } catch (e) {
      setError(e instanceof Error ? e.message : '注册失败，请稍后重试');
    }
  });

  return (
    <div className="relative flex min-h-svh items-center justify-center px-4">
      <div className="absolute right-4 top-4">
        <ThemeToggleButton />
      </div>
      <div className="w-full max-w-sm rounded-[var(--radius-lg)] border border-[var(--border)] bg-[var(--card)] p-8 shadow-[var(--shadow)]">
        <h1 className="text-lg font-semibold">{token ? '完成注册' : '注册账号'}</h1>

        {!token && selfRegister.isLoading ? (
          <p className="mt-4 text-sm text-[var(--faint)]">检查注册状态…</p>
        ) : null}

        {!token && selfRegister.data === false ? (
          <div className="mt-4 space-y-3">
            <p className="text-sm text-[var(--destructive)]">自助注册未开放，请联系管理员创建账号或使用邀请链接。</p>
            <Link to="/login" className="text-sm underline">返回登录</Link>
          </div>
        ) : null}

        {!token && selfRegister.data === true ? (
          <form className="mt-4 space-y-4" onSubmit={onSubmit} data-testid="self-register-form">
            <div className="grid gap-2">
              <Label htmlFor="reg-username">用户名</Label>
              <Input id="reg-username" {...form.register('username')} placeholder="登录用户名" />
              {form.formState.errors.username ? (
                <p className="text-xs text-[var(--destructive)]">{form.formState.errors.username.message}</p>
              ) : null}
            </div>
            <div className="grid gap-2">
              <Label htmlFor="reg-password">密码（至少 8 位）</Label>
              <Input id="reg-password" type="password" {...form.register('password')} placeholder="自设登录密码" />
              {form.formState.errors.password ? (
                <p className="text-xs text-[var(--destructive)]">{form.formState.errors.password.message}</p>
              ) : null}
            </div>
            {error ? <p className="text-sm text-[var(--destructive)]">{error}</p> : null}
            <Button type="submit" className="w-full" disabled={form.formState.isSubmitting}>
              {form.formState.isSubmitting ? '注册中…' : '注册并登录'}
            </Button>
          </form>
        ) : null}

        {token && load.kind === 'loading' && (
          <p className="mt-4 text-sm text-[var(--faint)]">正在校验邀请…</p>
        )}

        {token && load.kind === 'invalid' && (
          <div className="mt-4 space-y-3">
            <p className="text-sm text-[var(--destructive)]">{load.message}</p>
            <Link to="/login" className="text-sm underline">
              返回登录
            </Link>
          </div>
        )}

        {token && load.kind === 'valid' && (
          <form className="mt-4 space-y-4" onSubmit={onSubmit}>
            <div className="grid gap-2">
              <Label htmlFor="reg-email">受邀邮箱</Label>
              <Input id="reg-email" value={load.email} readOnly disabled />
            </div>
            <div className="grid gap-2">
              <Label htmlFor="reg-username">用户名</Label>
              <Input
                id="reg-username"
                {...form.register('username')}
                placeholder="登录用户名"
                readOnly={Boolean(load.username)}
                disabled={Boolean(load.username)}
              />
              {load.username ? (
                <p className="text-xs text-[var(--faint)]">用户名由邀请锁定，不可修改。</p>
              ) : null}
              {form.formState.errors.username && (
                <p className="text-xs text-[var(--destructive)]">
                  {form.formState.errors.username.message}
                </p>
              )}
            </div>
            {load.displayName ? (
              <div className="grid gap-2">
                <Label>昵称</Label>
                <Input value={load.displayName} readOnly disabled />
              </div>
            ) : null}
            <div className="grid gap-2">
              <Label htmlFor="reg-password">密码（至少 8 位）</Label>
              <Input
                id="reg-password"
                type="password"
                {...form.register('password')}
                placeholder="自设登录密码"
              />
              {form.formState.errors.password && (
                <p className="text-xs text-[var(--destructive)]">
                  {form.formState.errors.password.message}
                </p>
              )}
            </div>
            {error && <p className="text-sm text-[var(--destructive)]">{error}</p>}
            <Button type="submit" className="w-full" disabled={form.formState.isSubmitting}>
              {form.formState.isSubmitting ? '注册中…' : '完成注册'}
            </Button>
            <p className="text-xs text-[var(--faint)]">
              注册后即可登录知识库。遇到问题请联系管理员重新发送邀请。
            </p>
          </form>
        )}
      </div>
    </div>
  );
}
