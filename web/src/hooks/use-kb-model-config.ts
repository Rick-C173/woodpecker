/**
 * 知识库级模型配置（二期）：重排模型覆盖。
 * - GET /kbs/{kb}/model-config：当前覆盖 + 可选 rerank 条目（含启用状态）；
 * - PATCH：设置/清空覆盖（null=跟随全局默认），查询期生效、无需重建索引。
 */

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { api } from '@/api/client';
import { qk } from '@/lib/queryKeys';
import type { components } from '@/api/schema';

export type KBRerankConfig = components['schemas']['service.KBRerankConfig'];

export function useKBRerankConfig(kbId: number) {
  return useQuery({
    queryKey: qk.kbs.modelConfig(kbId),
    queryFn: async (): Promise<KBRerankConfig> => {
      const { data } = await api.GET('/api/v1/kbs/{kb}/model-config', {
        params: { path: { kb: kbId } },
      });
      // 缺省字段即「跟随全局默认」，与后端 null 语义一致
      return data ?? { items: [] };
    },
    enabled: Number.isFinite(kbId) && kbId > 0,
    staleTime: 30_000,
  });
}

// ================= 三期：知识库级向量模型 =================

export type KBEmbeddingConfig = components['schemas']['service.KBEmbeddingConfig'];

export function useKBEmbeddingConfig(kbId: number) {
  return useQuery({
    queryKey: qk.kbs.embeddingConfig(kbId),
    queryFn: async (): Promise<KBEmbeddingConfig> => {
      const { data } = await api.GET('/api/v1/kbs/{kb}/embedding-config', {
        params: { path: { kb: kbId } },
      });
      return data ?? { items: [], pending_chunks: 0 };
    },
    enabled: Number.isFinite(kbId) && kbId > 0,
    staleTime: 30_000,
  });
}

export function useUpdateKBEmbeddingConfig(kbId: number) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (embeddingEntryId: number | null): Promise<void> => {
      const body: { embedding_entry_id?: number } = {};
      if (embeddingEntryId !== null) body.embedding_entry_id = embeddingEntryId;
      const { response } = await api.PATCH('/api/v1/kbs/{kb}/embedding-config', {
        params: { path: { kb: kbId } },
        body,
      });
      if (!response.ok) throw new Error('保存失败，请稍后重试');
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: qk.kbs.embeddingConfig(kbId) });
    },
  });
}

/** 全库重建索引（切换向量模型后使用），返回入队文档数。 */
export function useReindexKB(kbId: number) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (): Promise<number> => {
      const { data, response } = await api.POST('/api/v1/kbs/{kb}/reindex', {
        params: { path: { kb: kbId } },
      });
      if (!response.ok) throw new Error('重建索引失败，请稍后重试');
      return data?.enqueued ?? 0;
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: qk.kbs.embeddingConfig(kbId) });
    },
  });
}

export function useUpdateKBRerankConfig(kbId: number) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (rerankEntryId: number | null): Promise<void> => {
      // null → 省略字段（后端按 nil 处理为清空覆盖）
      const body: { rerank_entry_id?: number } = {};
      if (rerankEntryId !== null) body.rerank_entry_id = rerankEntryId;
      const { response } = await api.PATCH('/api/v1/kbs/{kb}/model-config', {
        params: { path: { kb: kbId } },
        body,
      });
      if (!response.ok) throw new Error('保存失败，请稍后重试');
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: qk.kbs.modelConfig(kbId) });
    },
  });
}
