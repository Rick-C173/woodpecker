/**
 * 对话模型目录与用户私有模型（对话模型选择一期）。
 * - GET /chat-models：system（管理员配置）+ mine（本人私有）；
 * - /me/chat-models：增删改与连通性测试（API Key 不回显）。
 */

import { useEffect, useMemo, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { api } from '@/api/client';
import { qk } from '@/lib/queryKeys';
import { getSelectedChatModelId, setSelectedChatModelId } from '@/lib/chat-model';
import type { components } from '@/api/schema';
import { useFeatureFlag } from '@/hooks/use-feature-flags';

export type ChatModelItem = components['schemas']['service.ChatModelItem'];
export type ChatModelCatalog = components['schemas']['service.ChatModelCatalog'];
export type UserChatModelItem = components['schemas']['service.UserChatModelItem'];

/** 对话模型目录（系统 + 我的）。 */
export function useChatModels(enabled = true) {
  const selectionEnabled = useFeatureFlag('model_selection');
  return useQuery({
    queryKey: qk.chatModels.catalog,
    enabled: enabled && selectionEnabled,
    queryFn: async (): Promise<ChatModelCatalog> => {
      const { data } = await api.GET('/api/v1/chat-models');
      return { system: data?.system ?? [], mine: data?.mine ?? [] };
    },
    staleTime: 30_000,
  });
}

/**
 * 选择态：本地记录 → 目录校正 → 默认系统模型。
 * preferredId 用于首页带模型进入聊天页时的一次性覆盖。
 */
export function useChatModelSelection(preferredId?: number | null) {
  const selectionEnabled = useFeatureFlag('model_selection');
  const catalog = useChatModels(selectionEnabled);
  // 只持久化「显式选择」；未选择时动态跟随系统默认（管理员改默认后自动生效）
  const [explicitId, setExplicitId] = useState<number | null>(
    () => preferredId ?? getSelectedChatModelId(),
  );

  useEffect(() => {
    if (preferredId !== undefined && preferredId !== null && preferredId > 0) {
      setExplicitId(preferredId);
      setSelectedChatModelId(preferredId);
    }
  }, [preferredId]);

  // 选择失效（模型被删/停用）：清除本地记录，回退动态系统默认
  useEffect(() => {
    if (!catalog.data || explicitId === null) return;
    const all = [...(catalog.data.system ?? []), ...(catalog.data.mine ?? [])];
    if (all.some((m) => m.id === explicitId)) return;
    setExplicitId(null);
    setSelectedChatModelId(null);
  }, [catalog.data, explicitId]);

  const defaultId =
    catalog.data?.system?.find((m) => m.is_default)?.id ??
    catalog.data?.system?.[0]?.id ??
    catalog.data?.mine?.[0]?.id ??
    null;
  const selectedId = explicitId ?? defaultId;

  const selected = useMemo(() => {
    if (selectedId === null) return null;
    const all = [...(catalog.data?.system ?? []), ...(catalog.data?.mine ?? [])];
    return all.find((m) => m.id === selectedId) ?? null;
  }, [catalog.data, selectedId]);

  const select = (id: number | null) => {
    setExplicitId(id);
    setSelectedChatModelId(id);
  };

  return { catalog, selectedId: selectionEnabled ? selectedId : null, selected: selectionEnabled ? selected : null, select, selectionEnabled };
}

/** 我的模型管理列表（含 Base URL / 参数 / 时间）。 */
export function useMyChatModels() {
  const enabled = useFeatureFlag('model_selection');
  return useQuery({
    queryKey: qk.chatModels.mine,
    enabled,
    queryFn: async (): Promise<UserChatModelItem[]> => {
      const { data } = await api.GET('/api/v1/me/chat-models');
      return data?.items ?? [];
    },
    staleTime: 0,
  });
}

export interface UserChatModelInput {
  name: string;
  base_url: string;
  /** 新增必填；编辑时传空字符串表示不修改 */
  api_key: string;
  model_name: string;
  params?: Record<string, unknown>;
}

/** 新增我的对话模型。 */
export function useCreateUserChatModel() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (body: UserChatModelInput): Promise<UserChatModelItem> => {
      const { data, response } = await api.POST('/api/v1/me/chat-models', { body });
      if (!response.ok || !data) throw new Error('添加模型失败');
      return data;
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: qk.chatModels.catalog });
      void qc.invalidateQueries({ queryKey: qk.chatModels.mine });
    },
  });
}

/** 修改我的对话模型（api_key 缺省不修改）。 */
export function useUpdateUserChatModel() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async ({
      id,
      ...body
    }: UserChatModelInput & { id: number }): Promise<UserChatModelItem> => {
      const { data, response } = await api.PATCH('/api/v1/me/chat-models/{id}', {
        params: { path: { id } },
        body,
      });
      if (!response.ok || !data) throw new Error('保存模型失败');
      return data;
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: qk.chatModels.catalog });
      void qc.invalidateQueries({ queryKey: qk.chatModels.mine });
    },
  });
}

/** 删除我的对话模型。 */
export function useDeleteUserChatModel() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (id: number): Promise<void> => {
      const { response } = await api.DELETE('/api/v1/me/chat-models/{id}', {
        params: { path: { id } },
      });
      if (!response.ok) throw new Error('删除模型失败');
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: qk.chatModels.catalog });
      void qc.invalidateQueries({ queryKey: qk.chatModels.mine });
    },
  });
}

/** 测试我的对话模型连通性，返回 "ok" 或 "err: 原因"。 */
export function useTestUserChatModel() {
  return useMutation({
    mutationFn: async (id: number): Promise<string> => {
      const { data, response } = await api.POST('/api/v1/me/chat-models/{id}/test', {
        params: { path: { id } },
      });
      if (!response.ok) throw new Error('测试失败');
      return data?.chat ?? 'ok';
    },
  });
}
