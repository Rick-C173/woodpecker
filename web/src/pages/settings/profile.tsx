/**
 * 个人资料页（/settings/profile）：头像 / 昵称 / 手机号 / 邮箱改绑。
 *
 * 规则与后端一致（internal/service/profile.go）：
 * - 登录名只读，不可修改（全局唯一）；
 * - 头像可上传（JPEG/PNG/GIF/WebP，≤2MB），未上传时显示首字母头像；
 * - 手机号是登录身份之一：更换需输入当前密码（SSO 账号免密），全局唯一；
 * - 邮箱改绑走验证码：发送 → 输入 6 位码 → 生效；验证通过前旧邮箱照常可用；
 *   SSO 账号的邮箱由身份提供商管理，不提供改绑入口。
 */

import { useEffect, useRef, useState } from 'react';
import { useForm } from 'react-hook-form';
import { zodResolver } from '@hookform/resolvers/zod';
import { z } from 'zod';
import { toast } from 'sonner';
import { Camera, MailCheck, ShieldAlert, Trash2, X } from 'lucide-react';

import { PageHeader } from '@/components/shared/page-header';
import { ConfirmDialog } from '@/components/shared/confirm-dialog';
import { QueryBoundary } from '@/components/states/query-boundary';
import { UserAvatar } from '@/components/shared/user-avatar';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Skeleton } from '@/components/ui/skeleton';
import {
  useCancelEmailChange,
  useClearPhone,
  useConfirmEmailChange,
  useProfile,
  useRemoveAvatar,
  useRequestEmailChange,
  useSetPhone,
  useUpdateDisplayName,
  useUploadAvatar,
  type ProfileItem,
} from '@/hooks/use-profile';

/** auth_source=2 表示 SSO 账号（无本地密码）。 */
const AUTH_SOURCE_OIDC = 2;
/** 验证码重发冷却（与后端 EmailCodeResendGap 一致）。 */
const RESEND_COOLDOWN_MS = 60_000;

const displayNameSchema = z.object({
  display_name: z
    .string()
    .trim()
    .max(32, '昵称不能超过 32 个字符')
    .refine((v) => !/[\r\n]/.test(v), '昵称不能包含换行'),
});

const phoneSchema = z.object({
  phone: z
    .string()
    .trim()
    .regex(/^(\+?86)?[\s-]?1[3-9]\d{9}$/, '请输入有效的中国大陆手机号'),
  password: z.string(),
});

function SectionCard({
  title,
  description,
  children,
}: {
  title: string;
  description?: string;
  children: React.ReactNode;
}) {
  return (
    <section className="rounded-[var(--radius)] border border-[var(--border)] bg-[var(--card)] p-5">
      <h2 className="text-sm font-semibold text-[var(--foreground)]">{title}</h2>
      {description ? (
        <p className="mt-1 text-xs text-[var(--muted)]">{description}</p>
      ) : null}
      <div className="mt-4">{children}</div>
    </section>
  );
}

/** 表单错误提示（与改密页同款）。 */
function FieldError({ message }: { message?: string }) {
  if (!message) return null;
  return <p className="text-xs text-[var(--destructive)]">{message}</p>;
}

function AvatarSection({ profile }: { profile: ProfileItem }) {
  const upload = useUploadAvatar();
  const remove = useRemoveAvatar();
  const inputRef = useRef<HTMLInputElement>(null);
  const [version, setVersion] = useState(0);
  const userId = profile.user_id ?? 0;

  const onPick = (file: File | undefined) => {
    if (!file) return;
    if (file.size > 2 * 1024 * 1024) {
      toast.error('头像不能超过 2MB');
      return;
    }
    upload.mutate(file, {
      onSuccess: () => {
        setVersion((v) => v + 1);
        toast.success('头像已更新');
      },
      onError: (e) => toast.error(e instanceof Error ? e.message : '上传头像失败'),
    });
  };

  return (
    <SectionCard title="头像" description="支持 JPEG / PNG / GIF / WebP，不超过 2MB；服务端会裁剪为正方形。">
      <div className="flex items-center gap-4">
        <UserAvatar
          userId={userId}
          name={profile.display_name || profile.username}
          size={64}
          version={version}
        />
        <input
          ref={inputRef}
          type="file"
          accept="image/png,image/jpeg,image/gif,image/webp"
          className="hidden"
          onChange={(e) => {
            onPick(e.target.files?.[0]);
            e.target.value = '';
          }}
        />
        <Button
          type="button"
          variant="outline"
          size="sm"
          disabled={upload.isPending}
          onClick={() => inputRef.current?.click()}
        >
          <Camera aria-hidden="true" />
          {upload.isPending ? '上传中…' : profile.has_avatar ? '更换头像' : '上传头像'}
        </Button>
        {profile.has_avatar ? (
          <Button
            type="button"
            variant="ghost"
            size="sm"
            className="text-[var(--destructive)]"
            disabled={remove.isPending}
            onClick={() =>
              remove.mutate(undefined, {
                onSuccess: () => {
                  setVersion((v) => v + 1);
                  toast.success('已恢复默认头像');
                },
                onError: (e) => toast.error(e instanceof Error ? e.message : '移除失败'),
              })
            }
          >
            <Trash2 aria-hidden="true" />
            移除
          </Button>
        ) : null}
      </div>
    </SectionCard>
  );
}

function NicknameSection({ profile }: { profile: ProfileItem }) {
  const update = useUpdateDisplayName();
  const form = useForm<z.infer<typeof displayNameSchema>>({
    resolver: zodResolver(displayNameSchema),
    defaultValues: { display_name: profile.display_name ?? '' },
  });

  // 资料刷新后同步表单初值（首次加载时 profile 才到位）
  useEffect(() => {
    form.reset({ display_name: profile.display_name ?? '' });
  }, [profile.display_name, form]);

  return (
    <SectionCard title="昵称" description="展示给其他成员的名称；留空则显示登录名。允许与他人重名。">
      <form
        className="flex max-w-md items-end gap-3"
        noValidate
        onSubmit={form.handleSubmit(async (values) => {
          try {
            await update.mutateAsync(values.display_name ?? '');
            toast.success('昵称已保存');
          } catch (e) {
            toast.error(e instanceof Error ? e.message : '保存失败');
          }
        })}
      >
        <div className="flex-1 space-y-1.5">
          <Label htmlFor="profile-nickname">昵称</Label>
          <Input
            id="profile-nickname"
            maxLength={32}
            placeholder={profile.username}
            {...form.register('display_name')}
          />
          <FieldError message={form.formState.errors.display_name?.message} />
        </div>
        <Button type="submit" disabled={update.isPending || !form.formState.isDirty}>
          {update.isPending ? '保存中…' : '保存'}
        </Button>
      </form>
    </SectionCard>
  );
}

function PhoneSection({ profile }: { profile: ProfileItem }) {
  const setPhone = useSetPhone();
  const clearPhone = useClearPhone();
  const [confirmOpen, setConfirmOpen] = useState(false);
  const isOidc = profile.auth_source === AUTH_SOURCE_OIDC;
  const form = useForm<z.infer<typeof phoneSchema>>({
    resolver: zodResolver(phoneSchema),
    defaultValues: { phone: profile.phone ?? '', password: '' },
  });

  useEffect(() => {
    form.reset({ phone: profile.phone ?? '', password: '' });
  }, [profile.phone, form]);

  return (
    <SectionCard
      title="手机号"
      description={
        isOidc
          ? 'SSO 账号无本地密码，更换手机号无需密码确认。手机号同样可用于登录。'
          : '手机号可用于登录，全局唯一。更换需输入当前密码确认。'
      }
    >
      <div className="mb-3 text-sm text-[var(--foreground)]">
        当前：
        <span className="font-mono">{profile.phone ?? '未设置'}</span>
      </div>
      <form
        className="flex max-w-2xl flex-wrap items-end gap-3"
        noValidate
        onSubmit={form.handleSubmit(async (values) => {
          try {
            await setPhone.mutateAsync({ phone: values.phone, password: values.password });
            toast.success('手机号已更新');
            form.reset({ phone: values.phone, password: '' });
          } catch (e) {
            toast.error(e instanceof Error ? e.message : '设置失败');
          }
        })}
      >
        <div className="w-52 space-y-1.5">
          <Label htmlFor="profile-phone">新手机号</Label>
          <Input id="profile-phone" inputMode="tel" placeholder="13800138000" {...form.register('phone')} />
          <FieldError message={form.formState.errors.phone?.message} />
        </div>
        {isOidc ? null : (
          <div className="w-52 space-y-1.5">
            <Label htmlFor="profile-phone-password">当前密码</Label>
            <Input
              id="profile-phone-password"
              type="password"
              autoComplete="current-password"
              {...form.register('password')}
            />
            <FieldError message={form.formState.errors.password?.message} />
          </div>
        )}
        <Button type="submit" disabled={setPhone.isPending || !form.formState.isDirty}>
          {setPhone.isPending ? '保存中…' : '保存'}
        </Button>
        {profile.phone ? (
          <Button
            type="button"
            variant="ghost"
            className="text-[var(--destructive)]"
            disabled={clearPhone.isPending}
            onClick={() => setConfirmOpen(true)}
          >
            <X aria-hidden="true" />
            清除
          </Button>
        ) : null}
      </form>

      <ConfirmDialog
        open={confirmOpen}
        onOpenChange={setConfirmOpen}
        title="清除手机号"
        description={`清除后 ${profile.phone ?? ''} 不再作为登录身份，其他账号可以绑定该号码。`}
        confirmLabel="清除"
        busy={clearPhone.isPending}
        onConfirm={() =>
          clearPhone.mutate(undefined, {
            onSuccess: () => {
              setConfirmOpen(false);
              toast.success('手机号已清除');
            },
            onError: (e) => toast.error(e instanceof Error ? e.message : '清除失败'),
          })
        }
      />
    </SectionCard>
  );
}

function EmailSection({ profile }: { profile: ProfileItem }) {
  const request = useRequestEmailChange();
  const confirm = useConfirmEmailChange();
  const cancel = useCancelEmailChange();
  const [email, setEmail] = useState('');
  const [code, setCode] = useState('');
  const [cooldownUntil, setCooldownUntil] = useState(0);
  const [now, setNow] = useState(() => Date.now());

  // 冷却倒计时（每秒刷新，仅在有冷却时挂载）
  useEffect(() => {
    if (cooldownUntil <= Date.now()) return;
    const timer = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(timer);
  }, [cooldownUntil]);

  const cooldownLeft = Math.max(0, Math.ceil((cooldownUntil - now) / 1000));
  const isOidc = profile.auth_source === AUTH_SOURCE_OIDC;

  if (isOidc) {
    return (
      <SectionCard title="邮箱" description="SSO 账号的邮箱由身份提供商管理。">
        <div className="flex items-start gap-2 rounded-[var(--radius-sm)] bg-[var(--muted-bg)] px-3 py-2 text-xs text-[var(--muted)]">
          <ShieldAlert className="mt-0.5 size-3.5 shrink-0" aria-hidden="true" />
          <span>
            当前邮箱：<span className="font-mono">{profile.email ?? '未设置'}</span>
            。如需变更请在身份提供商侧修改后重新登录。
          </span>
        </div>
      </SectionCard>
    );
  }

  const sendCode = async () => {
    if (!email.trim()) {
      toast.error('请先填写新邮箱');
      return;
    }
    try {
      await request.mutateAsync(email.trim());
      setCooldownUntil(Date.now() + RESEND_COOLDOWN_MS);
      setNow(Date.now());
      toast.success('验证码已发送，请在 10 分钟内完成验证');
    } catch (e) {
      toast.error(e instanceof Error ? e.message : '发送失败');
    }
  };

  const submitCode = async () => {
    try {
      await confirm.mutateAsync(code.trim());
      setEmail('');
      setCode('');
      setCooldownUntil(0);
      toast.success('邮箱已更新');
    } catch (e) {
      toast.error(e instanceof Error ? e.message : '验证失败');
    }
  };

  return (
    <SectionCard
      title="邮箱"
      description="邮箱可用于登录与接收通知。改绑需验证新邮箱：验证通过前当前邮箱继续生效。"
    >
      <div className="mb-3 text-sm text-[var(--foreground)]">
        当前：<span className="font-mono">{profile.email ?? '未设置'}</span>
        {profile.pending_email ? (
          <span className="ml-2 rounded bg-[var(--muted-bg)] px-1.5 py-0.5 text-xs text-[var(--muted)]">
            待验证：{profile.pending_email}
          </span>
        ) : null}
      </div>

      <div className="flex max-w-2xl flex-wrap items-end gap-3">
        <div className="w-64 space-y-1.5">
          <Label htmlFor="profile-email">新邮箱</Label>
          <Input
            id="profile-email"
            type="email"
            placeholder="name@corp.com"
            value={email}
            onChange={(e) => setEmail(e.target.value)}
          />
        </div>
        <Button
          type="button"
          variant="outline"
          disabled={request.isPending || cooldownLeft > 0}
          onClick={() => void sendCode()}
        >
          <MailCheck aria-hidden="true" />
          {cooldownLeft > 0 ? `${cooldownLeft}s 后可重发` : request.isPending ? '发送中…' : '发送验证码'}
        </Button>
      </div>

      {profile.pending_email ? (
        <div className="mt-4 flex max-w-2xl flex-wrap items-end gap-3">
          <div className="w-40 space-y-1.5">
            <Label htmlFor="profile-email-code">验证码</Label>
            <Input
              id="profile-email-code"
              inputMode="numeric"
              maxLength={6}
              placeholder="6 位数字"
              value={code}
              onChange={(e) => setCode(e.target.value.replace(/\D/g, ''))}
            />
          </div>
          <Button
            type="button"
            disabled={confirm.isPending || code.length !== 6}
            onClick={() => void submitCode()}
          >
            {confirm.isPending ? '验证中…' : '确认改绑'}
          </Button>
          <Button
            type="button"
            variant="ghost"
            disabled={cancel.isPending}
            onClick={() =>
              cancel.mutate(undefined, {
                onSuccess: () => {
                  setEmail('');
                  setCode('');
                  setCooldownUntil(0);
                  toast.success('已放弃本次改绑');
                },
                onError: (e) => toast.error(e instanceof Error ? e.message : '取消失败'),
              })
            }
          >
            <X aria-hidden="true" />
            放弃
          </Button>
        </div>
      ) : null}
    </SectionCard>
  );
}

export function SettingsProfilePage() {
  const profile = useProfile();

  return (
    <div className="w-full px-8 py-7">
      <PageHeader
        title="个人资料"
        description="登录名创建后不可修改；昵称、头像、手机号与邮箱可自行维护。"
      />

      <QueryBoundary
        query={profile}
        skeleton={
          <div className="space-y-4">
            {Array.from({ length: 4 }, (_, i) => (
              <Skeleton key={i} className="h-28 w-full" />
            ))}
          </div>
        }
      >
        {(data) =>
          data ? (
            <div className="space-y-4">
              <SectionCard title="登录名" description="全局唯一，创建后不可修改；可用于登录。">
                <div className="text-sm font-mono text-[var(--foreground)]">{data.username}</div>
              </SectionCard>
              <AvatarSection profile={data} />
              <NicknameSection profile={data} />
              <PhoneSection profile={data} />
              <EmailSection profile={data} />
            </div>
          ) : null
        }
      </QueryBoundary>
    </div>
  );
}
