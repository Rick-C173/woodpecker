/**
 * 当前用户可见的功能开关。
 * - 登录后 GET /features；首登未改密也允许读取；
 * - 公开注册页 GET /auth/features，只暴露 self_register；
 * - 接口失败时按内置安全默认降级，避免阻断主流程。
 */

import { useQuery } from '@tanstack/react-query';
import { api } from '@/api/client';

export type FeatureKey =
  | 'self_register'
  | 'file_preview'
  | 'model_selection'
  | 'auto_sync'
  | 'mcp'
  | 'global_search'
  | 'feedback';

const FALLBACK_FLAGS: Record<FeatureKey, boolean> = {
  self_register: false,
  file_preview: true,
  model_selection: true,
  auto_sync: true,
  mcp: true,
  global_search: true,
  feedback: true,
};

export function useFeatureFlags(enabled = true) {
  return useQuery({
    queryKey: ['features', 'effective'],
    enabled,
    staleTime: 30_000,
    queryFn: async (): Promise<Record<FeatureKey, boolean>> => {
      const { data } = await api.GET('/api/v1/features', {});
      return { ...FALLBACK_FLAGS, ...(data?.flags as Partial<Record<FeatureKey, boolean>> | undefined) };
    },
  });
}

export function useFeatureFlag(key: FeatureKey, enabled = true): boolean {
  const { data } = useFeatureFlags(enabled);
  return data?.[key] ?? FALLBACK_FLAGS[key];
}

/** 登录/注册页公开读取；失败时默认关闭自助注册。 */
export function usePublicSelfRegister(enabled = true) {
  return useQuery({
    queryKey: ['features', 'public'],
    enabled,
    staleTime: 30_000,
    queryFn: async (): Promise<boolean> => {
      const { data } = await api.GET('/api/v1/auth/features', {});
      return data?.self_register === true;
    },
  });
}
