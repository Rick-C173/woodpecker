/**
 * 全局搜索（P2）：知识库名称、文档名称、我的会话标题；按权限过滤。
 * 命令面板输入时调用，每类最多 5 条。
 */

import { useQuery } from '@tanstack/react-query';
import { api } from '@/api/client';
import type { components } from '@/api/schema';

type GlobalSearchResult = components['schemas']['service.GlobalSearchResult'];

export interface GlobalSearchData {
  kbs: { id: number; name: string }[];
  documents: { id: number; kb_id: number; name: string; kb_name: string }[];
  conversations: { id: number; kb_id: number; title: string; kb_name: string }[];
}

const EMPTY: GlobalSearchData = { kbs: [], documents: [], conversations: [] };

export function useGlobalSearch(q: string) {
  return useQuery({
    queryKey: ['global-search', q],
    queryFn: async (): Promise<GlobalSearchData> => {
      const { data, response } = await api.GET('/api/v1/search', {
        params: { query: { q, limit: 5 } },
      });
      if (!response.ok) return EMPTY;
      const res = data as GlobalSearchResult | undefined;
      return {
        kbs: (res?.kbs ?? []).map((k) => ({ id: k.id ?? 0, name: k.name ?? '' })),
        documents: (res?.documents ?? []).map((d) => ({
          id: d.id ?? 0,
          kb_id: d.kb_id ?? 0,
          name: d.name ?? '',
          kb_name: d.kb_name ?? '',
        })),
        conversations: (res?.conversations ?? []).map((c) => ({
          id: c.id ?? 0,
          kb_id: c.kb_id ?? 0,
          title: c.title ?? '未命名会话',
          kb_name: c.kb_name ?? '',
        })),
      };
    },
    enabled: q.trim().length > 0,
    staleTime: 10_000,
  });
}
