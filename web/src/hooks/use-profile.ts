/**
 * 个人资料域 queries/mutations（昵称 / 手机号 / 邮箱改绑 / 头像）。
 *
 * 纪律：
 * - 保存成功后同步本地登录态（updateAuthUser），侧栏昵称即时刷新，无需重新登录；
 * - 头像变更走 invalidateAvatar 失效 object URL 缓存，并 bump 页面内的 version 触发重取；
 * - 错误由 client 中间件统一抛 ApiError（文案见 lib/errors.ts），页面只负责展示。
 */

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import { api } from '@/api/client';
import { invalidateAvatar } from '@/lib/avatar';
import { updateAuthUser } from '@/lib/auth';
import { qk } from '@/lib/queryKeys';
import type { components } from '@/api/schema';

export type ProfileItem = components['schemas']['service.ProfileItem'];

/** 当前用户资料。 */
export function useProfile(enabled = true) {
  return useQuery({
    queryKey: qk.profile.me,
    queryFn: async (): Promise<ProfileItem | null> => {
      const { data } = await api.GET('/api/v1/auth/me');
      return data ?? null;
    },
    staleTime: 30_000,
    enabled,
  });
}

/** 资料变更后的统一收尾：刷新查询 + 同步本地登录态里的昵称。 */
function useProfileSync() {
  const qc = useQueryClient();
  return (item: ProfileItem) => {
    updateAuthUser({ display_name: item.display_name ?? '' });
    void qc.invalidateQueries({ queryKey: qk.profile.me });
  };
}

/** 修改昵称（留空清除）。 */
export function useUpdateDisplayName() {
  const sync = useProfileSync();
  return useMutation({
    mutationFn: async (displayName: string): Promise<ProfileItem> => {
      const { data, response } = await api.PATCH('/api/v1/auth/me', {
        body: { display_name: displayName },
      });
      if (!response.ok || !data) throw new Error('保存昵称失败');
      return data;
    },
    onSuccess: sync,
  });
}

/** 设置/更换手机号（需当前密码；SSO 账号后端免密）。 */
export function useSetPhone() {
  const sync = useProfileSync();
  return useMutation({
    mutationFn: async (body: { phone: string; password: string }): Promise<ProfileItem> => {
      const { data, response } = await api.PUT('/api/v1/auth/me/phone', { body });
      if (!response.ok || !data) throw new Error('设置手机号失败');
      return data;
    },
    onSuccess: sync,
  });
}

/** 清除手机号。 */
export function useClearPhone() {
  const sync = useProfileSync();
  return useMutation({
    mutationFn: async (): Promise<ProfileItem> => {
      const { data, response } = await api.DELETE('/api/v1/auth/me/phone');
      if (!response.ok || !data) throw new Error('清除手机号失败');
      return data;
    },
    onSuccess: sync,
  });
}

/** 发起邮箱改绑：向新邮箱发送 6 位验证码（60 秒冷却）。 */
export function useRequestEmailChange() {
  const sync = useProfileSync();
  return useMutation({
    mutationFn: async (email: string): Promise<ProfileItem> => {
      const { data, response } = await api.POST('/api/v1/auth/email/change-requests', {
        body: { email },
      });
      if (!response.ok || !data) throw new Error('发送验证码失败');
      return data;
    },
    onSuccess: sync,
  });
}

/** 确认邮箱改绑（验证码正确即生效）。 */
export function useConfirmEmailChange() {
  const sync = useProfileSync();
  return useMutation({
    mutationFn: async (code: string): Promise<ProfileItem> => {
      const { data, response } = await api.POST('/api/v1/auth/email/confirm', { body: { code } });
      if (!response.ok || !data) throw new Error('验证失败');
      return data;
    },
    onSuccess: sync,
  });
}

/** 放弃进行中的邮箱改绑。 */
export function useCancelEmailChange() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (): Promise<void> => {
      const { response } = await api.DELETE('/api/v1/auth/email/change-requests');
      if (!response.ok) throw new Error('取消失败');
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: qk.profile.me });
    },
  });
}

/** 上传头像：成功后失效 object URL 缓存（组件据 version 重取）。 */
export function useUploadAvatar() {
  const sync = useProfileSync();
  return useMutation({
    mutationFn: async (file: File): Promise<ProfileItem> => {
      const form = new FormData();
      form.append('file', file, file.name);
      const { data, response } = await api.PUT('/api/v1/auth/me/avatar', {
        // 契约把 multipart file 声明为 { file: string }（binary），运行时传 FormData
        // 由浏览器自动补 boundary，禁止手工设置 Content-Type
        body: form as unknown as { file: string },
      });
      if (!response.ok || !data) throw new Error('上传头像失败');
      return data;
    },
    onSuccess: async (item) => {
      sync(item);
      if (item.user_id) await invalidateAvatar(item.user_id);
    },
  });
}

/** 移除头像（恢复首字母）。 */
export function useRemoveAvatar() {
  const sync = useProfileSync();
  return useMutation({
    mutationFn: async (): Promise<ProfileItem> => {
      const { data, response } = await api.DELETE('/api/v1/auth/me/avatar');
      if (!response.ok || !data) throw new Error('移除头像失败');
      return data;
    },
    onSuccess: async (item) => {
      sync(item);
      if (item.user_id) await invalidateAvatar(item.user_id);
    },
  });
}
