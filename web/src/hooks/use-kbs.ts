/**
 * 知识库域 queries/mutations（架构 §1.2 失效纪律）：
 * 列表/详情 staleTime 30s；写操作成功后按资源前缀 invalidate，不做乐观更新。
 */

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { api } from '@/api/client';
import { qk } from '@/lib/queryKeys';
import type { components } from '@/api/schema';

type KBItem = components['schemas']['service.KBItem'];

/** 我可见的知识库列表（管理员=全部，含 my_role）。 */
export function useKbsList(enabled = true) {
  return useQuery({
    queryKey: qk.kbs.list,
    queryFn: async (): Promise<KBItem[]> => {
      const { data } = await api.GET('/api/v1/kbs', {});
      return data?.items ?? [];
    },
    staleTime: 30_000,
    enabled,
  });
}

/** 知识库详情（非成员 404 → 调用方按 EmptyState 渲染）。 */
export function useKbDetail(kbId: number, enabled = true) {
  return useQuery({
    queryKey: qk.kbs.detail(kbId),
    queryFn: async (): Promise<KBItem> => {
      const { data, response } = await api.GET('/api/v1/kbs/{kb}', {
        params: { path: { kb: kbId } },
      });
      if (!response.ok || !data) {
        throw new Error('知识库加载失败');
      }
      return data;
    },
    staleTime: 30_000,
    enabled: enabled && Number.isFinite(kbId) && kbId > 0,
  });
}

/** 建库（管理员）。KB_001 名称重复不阻止：由调用方以 toast 提示并保留表单。 */
export function useCreateKb() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (body: {
      name: string;
      description?: string;
      /** 1=私有（缺省）2=全员可见（FR-17） */
      visibility?: number;
    }): Promise<KBItem> => {
      const { data, response } = await api.POST('/api/v1/kbs', { body });
      if (!response.ok || !data) throw new Error('创建知识库失败');
      return data;
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: qk.kbs.list });
    },
  });
}

/** 改名/描述/可见性（管理员，FR-17）。 */
export function useUpdateKb(kbId: number) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (body: {
      name?: string;
      description?: string;
      visibility?: number;
    }): Promise<KBItem> => {
      const { data, response } = await api.PATCH('/api/v1/kbs/{kb}', {
        params: { path: { kb: kbId } },
        body,
      });
      if (!response.ok || !data) throw new Error('修改知识库失败');
      return data;
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: qk.kbs.list });
      void qc.invalidateQueries({ queryKey: qk.kbs.detail(kbId) });
    },
  });
}

/** 删除知识库（管理员，级联；二次确认由前端 ConfirmDialog 承担）。 */
export function useDeleteKb() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (kbId: number): Promise<void> => {
      const { response } = await api.DELETE('/api/v1/kbs/{kb}', { params: { path: { kb: kbId } } });
      if (!response.ok) throw new Error('删除知识库失败');
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: qk.kbs.list });
    },
  });
}

/** 上传知识库图标（管理员，multipart，≤1MB）。 */
export function useUploadKbIcon(kbId: number) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (file: File): Promise<void> => {
      const form = new FormData();
      form.append('file', file, file.name);
      const { response } = await api.PUT('/api/v1/kbs/{kb}/icon', {
        params: { path: { kb: kbId } },
        // 契约声明的 multipart 字段为 binary，运行时传 FormData 让浏览器带 boundary
        body: form as never,
      });
      if (!response.ok) throw new Error('图标上传失败');
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: qk.kbs.list });
      void qc.invalidateQueries({ queryKey: qk.kbs.detail(kbId) });
    },
  });
}

/** 设置内置图标（管理员或库内管理者）。 */
export function useSetBuiltinKbIcon(kbId: number) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (body: { key: string; color: string }): Promise<void> => {
      const { response } = await api.PUT('/api/v1/kbs/{kb}/icon/builtin', {
        params: { path: { kb: kbId } },
        body,
      });
      if (!response.ok) throw new Error('设置图标失败');
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: qk.kbs.list });
      void qc.invalidateQueries({ queryKey: qk.kbs.detail(kbId) });
    },
  });
}

/** 移除知识库图标（管理员或库内管理者），回退首字母。 */
export function useRemoveKbIcon(kbId: number) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (): Promise<void> => {
      const { response } = await api.DELETE('/api/v1/kbs/{kb}/icon', {
        params: { path: { kb: kbId } },
      });
      if (!response.ok) throw new Error('移除图标失败');
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: qk.kbs.list });
      void qc.invalidateQueries({ queryKey: qk.kbs.detail(kbId) });
    },
  });
}
