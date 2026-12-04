/**
 * 文档域 queries/mutations（架构 §1.2 / §4.4）：
 * 列表与详情 staleTime 5s + 函数式 refetchInterval（pending/processing 活跃 → 3s，全终态停）；
 * 一切写操作成功后按文档前缀 invalidate，让新文档立即进入轮询。
 */

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { api } from '@/api/client';
import type { paths } from '@/api/schema';
import { qk } from '@/lib/queryKeys';
import { documentsRefetchInterval } from '@/lib/poll';
import type { components } from '@/api/schema';

type DocumentItem = components['schemas']['service.DocumentItem'];
type DocumentDetail = components['schemas']['service.DocumentDetail'];
type DocumentFilesPage = components['schemas']['service.DocumentFilesPage'];
type FilePreview = components['schemas']['service.FilePreview'];

/** 上传响应：items + rejected（DOC_002 逐个报错）。 */
type UploadResult = NonNullable<
  paths['/api/v1/kbs/{kb}/documents/upload']['post']['responses'][201]['content']['application/json']
>;

/** 文档列表过滤条件（type/status 数字枚举见 API设计 §3.6）。 */
export interface DocumentFilters {
  type?: number;
  status?: number;
  page?: number;
  page_size?: number;
}

export interface DocumentPage {
  items: DocumentItem[];
  total: number;
  page: number;
  page_size: number;
}

const EMPTY_PAGE: DocumentPage = { items: [], total: 0, page: 1, page_size: 20 };

/** 文档列表（分页，新到旧；含 can_* 操作字段）。 */
export function useDocumentsList(kbId: number, filters: DocumentFilters = {}) {
  return useQuery({
    queryKey: qk.kbs.documents(kbId, { ...filters } as Record<string, unknown>),
    queryFn: async (): Promise<DocumentPage> => {
      const { data } = await api.GET('/api/v1/kbs/{kb}/documents', {
        params: { path: { kb: kbId }, query: { ...filters } },
      });
      if (!data) return EMPTY_PAGE;
      return {
        items: data.items ?? [],
        total: data.total ?? 0,
        page: data.page ?? 1,
        page_size: data.page_size ?? 20,
      };
    },
    staleTime: 5_000,
    refetchInterval: documentsRefetchInterval,
    refetchIntervalInBackground: false,
    enabled: Number.isFinite(kbId) && kbId > 0,
  });
}

/** 文档详情（状态、错误、文件清单、任务历史）。 */
export function useDocumentDetail(kbId: number, docId: number) {
  return useQuery({
    queryKey: qk.kbs.document(kbId, docId),
    queryFn: async (): Promise<DocumentDetail> => {
      const { data, response } = await api.GET('/api/v1/kbs/{kb}/documents/{doc}', {
        params: { path: { kb: kbId, doc: docId } },
      });
      if (!response.ok || !data) throw new Error('文档加载失败');
      return data;
    },
    staleTime: 5_000,
    refetchInterval: documentsRefetchInterval,
    refetchIntervalInBackground: false,
    enabled: Number.isFinite(kbId) && kbId > 0 && Number.isFinite(docId) && docId > 0,
  });
}

/** 文档前缀统一失效（覆盖列表任意 filters 与详情）。 */
function useInvalidateDocuments(kbId: number) {
  const qc = useQueryClient();
  return () => {
    void qc.invalidateQueries({ queryKey: ['kbs', kbId, 'documents'] });
  };
}

/** 大仓库文件清单查询选项（按目录懒加载；虚拟树用 useQueries 动态展开）。 */
export function documentFilesQueryOptions(kbId: number, docId: number, parent: string) {
  return {
    queryKey: ['kbs', kbId, 'documents', docId, 'files', parent] as const,
    queryFn: async (): Promise<DocumentFilesPage> => {
      const { data, response } = await api.GET('/api/v1/kbs/{kb}/documents/{doc}/files', {
        params: { path: { kb: kbId, doc: docId }, query: { parent, page_size: 200 } },
      });
      if (!response.ok || !data) throw new Error('文件清单加载失败');
      return {
        parent: data.parent ?? parent,
        dirs: data.dirs ?? [],
        files: data.files ?? [],
        total_files: data.total_files ?? 0,
        page: data.page ?? 1,
        page_size: data.page_size ?? 200,
        lazy: data.lazy ?? false,
        search: data.search ?? false,
      };
    },
    staleTime: 30_000,
  };
}

/** 大仓库文件清单：按目录懒加载（P2）。parent 空=根目录。 */
export function useDocumentFiles(kbId: number, docId: number, parent: string, enabled = true) {
  return useQuery({
    ...documentFilesQueryOptions(kbId, docId, parent),
    enabled: enabled && Number.isFinite(kbId) && kbId > 0 && Number.isFinite(docId) && docId > 0,
  });
}

/** 大仓库文件路径搜索：跨全部目录（P2）。 */
export function useDocumentFileSearch(kbId: number, docId: number, q: string, enabled = true) {
  return useQuery({
    queryKey: ['kbs', kbId, 'documents', docId, 'files-search', q],
    queryFn: async (): Promise<DocumentFilesPage> => {
      const { data, response } = await api.GET('/api/v1/kbs/{kb}/documents/{doc}/files', {
        params: { path: { kb: kbId, doc: docId }, query: { q, page_size: 200 } },
      });
      if (!response.ok || !data) throw new Error('文件搜索失败');
      return {
        parent: '',
        dirs: data.dirs ?? [],
        files: data.files ?? [],
        total_files: data.total_files ?? 0,
        page: data.page ?? 1,
        page_size: data.page_size ?? 200,
        lazy: data.lazy ?? false,
        search: data.search ?? true,
      };
    },
    staleTime: 30_000,
    enabled: enabled && q.trim().length > 0,
  });
}

/** 单文件预览内容（点击时才请求；文件内容在文档生命周期内不变，缓存 5 分钟）。 */
export function useFilePreview(kbId: number, docId: number, fileId: number, enabled = true) {
  return useQuery({
    queryKey: qk.kbs.filePreview(kbId, docId, fileId),
    queryFn: async (): Promise<FilePreview> => {
      const { data, response } = await api.GET(
        '/api/v1/kbs/{kb}/documents/{doc}/files/{file}/content',
        {
          params: { path: { kb: kbId, doc: docId, file: fileId } },
        },
      );
      if (!response.ok || !data) throw new Error('文件预览加载失败');
      return data;
    },
    staleTime: 5 * 60_000,
    enabled: enabled && Number.isFinite(fileId) && fileId > 0,
  });
}

/** Git 接入（编辑者+）：DOC_001/003 错误由调用方 toast 展示。 */
export function useGitIngest(kbId: number) {
  const invalidate = useInvalidateDocuments(kbId);
  return useMutation({
    mutationFn: async (body: {
      repo_url: string;
      git_ref?: string;
      credential?: { kind: 'token' | 'ssh'; secret: string };
      ignore_rules?: string[];
    }): Promise<DocumentItem> => {
      const { data, response } = await api.POST('/api/v1/kbs/{kb}/documents/git', {
        params: { path: { kb: kbId } },
        body,
      });
      if (!response.ok || !data) throw new Error('Git 接入失败');
      return data;
    },
    onSuccess: invalidate,
  });
}

/** 文件上传（编辑者+）：multipart files[]，rejected 逐个报 DOC_002。 */
export function useUploadFiles(kbId: number) {
  const invalidate = useInvalidateDocuments(kbId);
  return useMutation({
    mutationFn: async (files: File[]): Promise<UploadResult> => {
      const form = new FormData();
      for (const f of files) form.append('files[]', f, f.name);
      const { data, response } = await api.POST('/api/v1/kbs/{kb}/documents/upload', {
        params: { path: { kb: kbId } },
        // 契约把 multipart files[] 声明为 { files: string }（binary），运行时传 FormData
        // 让浏览器自动带 multipart boundary，禁止手工设置 Content-Type
        body: form as unknown as { files: string },
      });
      if (!response.ok || !data) throw new Error('文件上传失败');
      return data;
    },
    onSuccess: invalidate,
  });
}

/** 网页接入（编辑者+）。 */
export function useUrlIngest(kbId: number) {
  const invalidate = useInvalidateDocuments(kbId);
  return useMutation({
    mutationFn: async (url: string): Promise<DocumentItem> => {
      const { data, response } = await api.POST('/api/v1/kbs/{kb}/documents/url', {
        params: { path: { kb: kbId } },
        body: { url },
      });
      if (!response.ok || !data) throw new Error('网页接入失败');
      return data;
    },
    onSuccess: invalidate,
  });
}

/** 重试摄取（编辑者+，仅 failed；409 DOC_TASK_RUNNING 由调用方 toast）。 */
export function useRetryDocument(kbId: number) {
  const invalidate = useInvalidateDocuments(kbId);
  return useMutation({
    mutationFn: async (docId: number): Promise<void> => {
      const { response } = await api.POST('/api/v1/kbs/{kb}/documents/{doc}/retry', {
        params: { path: { kb: kbId, doc: docId } },
      });
      if (!response.ok) throw new Error('重试失败');
    },
    onSuccess: invalidate,
  });
}

/** 手动同步（编辑者+，仅 git 类型）。 */
export function useSyncDocument(kbId: number) {
  const invalidate = useInvalidateDocuments(kbId);
  return useMutation({
    mutationFn: async (docId: number): Promise<void> => {
      const { response } = await api.POST('/api/v1/kbs/{kb}/documents/{doc}/sync', {
        params: { path: { kb: kbId, doc: docId } },
      });
      if (!response.ok) throw new Error('同步失败');
    },
    onSuccess: invalidate,
  });
}

/** 开关定时同步（M14，git 类型；成功后 invalidate 拿最新 auto_sync）。 */
export function useSetAutoSync(kbId: number) {
  const invalidate = useInvalidateDocuments(kbId);
  return useMutation({
    mutationFn: async ({ docId, autoSync }: { docId: number; autoSync: boolean }): Promise<void> => {
      const { response } = await api.PATCH('/api/v1/kbs/{kb}/documents/{doc}/auto-sync', {
        params: { path: { kb: kbId, doc: docId } },
        body: { auto_sync: autoSync },
      });
      if (!response.ok) throw new Error('设置失败');
    },
    onSuccess: invalidate,
  });
}

/** 置顶/取消「必读」文档（G1 入门清单，管理者+；成功后 invalidate 拿最新 pinned 排序）。 */
export function useSetPinned(kbId: number) {
  const invalidate = useInvalidateDocuments(kbId);
  return useMutation({
    mutationFn: async ({ docId, pinned }: { docId: number; pinned: boolean }): Promise<void> => {
      const { response } = await api.PATCH('/api/v1/kbs/{kb}/documents/{doc}/pinned', {
        params: { path: { kb: kbId, doc: docId } },
        body: { pinned },
      });
      if (!response.ok) throw new Error('设置失败');
    },
    onSuccess: invalidate,
  });
}

/** 生成/轮换 webhook token（M14）：明文仅本次响应返回。 */
export function useRotateWebhookSecret(kbId: number) {
  const invalidate = useInvalidateDocuments(kbId);
  return useMutation({
    mutationFn: async (docId: number): Promise<{ webhook_token: string; webhook_url: string }> => {
      const { data, response } = await api.POST('/api/v1/kbs/{kb}/documents/{doc}/webhook-secret', {
        params: { path: { kb: kbId, doc: docId } },
      });
      if (!response.ok || !data) throw new Error('生成失败');
      return { webhook_token: data.webhook_token ?? '', webhook_url: data.webhook_url ?? '' };
    },
    onSuccess: invalidate,
  });
}

/** 重建索引（管理者+，仅 ready）。 */
export function useReindexDocument(kbId: number) {
  const invalidate = useInvalidateDocuments(kbId);
  return useMutation({
    mutationFn: async (docId: number): Promise<void> => {
      const { response } = await api.POST('/api/v1/kbs/{kb}/documents/{doc}/reindex', {
        params: { path: { kb: kbId, doc: docId } },
      });
      if (!response.ok) throw new Error('重建索引失败');
    },
    onSuccess: invalidate,
  });
}

/** 删除文档（管理者+，级联清分块/清单/任务）。 */
export function useDeleteDocument(kbId: number) {
  const invalidate = useInvalidateDocuments(kbId);
  return useMutation({
    mutationFn: async (docId: number): Promise<void> => {
      const { response } = await api.DELETE('/api/v1/kbs/{kb}/documents/{doc}', {
        params: { path: { kb: kbId, doc: docId } },
      });
      if (!response.ok) throw new Error('删除文档失败');
    },
    onSuccess: invalidate,
  });
}
