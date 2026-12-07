/**
 * 管理端 queries/mutations（架构 §1.2 失效纪律；API设计 §3.2/§3.3/§3.4）。
 * 管理端列表 staleTime 15s；写操作成功后按资源前缀 invalidate。
 */

import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import type { components } from '@/api/schema';
import { api } from '@/api/client';
import { qk } from '@/lib/queryKeys';

type AdminUserItem = components['schemas']['service.AdminUserItem'];
type CreateUserResp = components['schemas']['handler.createUserResp'];
type CreateUserReq = components['schemas']['handler.createUserReq'];
type PatchUserReq = components['schemas']['handler.patchUserReq'];
type ResetPasswordResp = components['schemas']['handler.resetPasswordResp'];
type ModelServiceItem = components['schemas']['service.ModelServiceItem'];
type ModelEntryItem = components['schemas']['service.ModelEntryItem'];
type AuditRow = components['schemas']['repo.AuditRow'];
type FeedbackAdminRow = components['schemas']['repo.FeedbackAdminRow'];

/* 生成类型字段全为可选（swag 不写 required），这里按后端契约收敛为必填，便于页面直接使用。 */
export interface OpsCheckView {
  ok: boolean;
  latency_ms: number;
  error?: string;
  open_connections?: number;
  in_use?: number;
  idle?: number;
}
export interface OpsOverviewView {
  db: OpsCheckView;
  redis: OpsCheckView;
  queue: { pending: number; active: number; scheduled: number; retry: number; archived: number; error?: string };
  workers_online: number;
  ingest: { queued: number; running: number; failed_24h: number; success_24h: number; total_24h: number };
  checks: {
    smtp_configured: boolean;
    oidc_configured: boolean;
    model_service_configured: boolean;
    has_kb: boolean;
    self_register: boolean;
  };
  storage: { upload_dir_bytes: number; error?: string };
  version: string;
  commit?: string;
  build_time?: string;
  env: string;
  started_at: string;
  uptime_seconds: number;
}
export interface FeatureFlagView {
  key: string;
  enabled: boolean;
  description: string;
  updated_at?: string;
}
export interface EmailHealthView {
  configured: boolean;
  host?: string;
  port?: number;
  from?: string;
  username?: string;
  pending_invites: number;
  failed_invites_24h: number;
  error?: string;
}
export interface PlatformOverviewView {
  users_total: number;
  users_active: number;
  kbs_total: number;
  documents_total: number;
  documents_ready: number;
  documents_failed: number;
  documents_processing: number;
  conversations_total: number;
  feedbacks_total: number;
  model_services_enabled: number;
  checklist: {
    has_kb: boolean;
    has_document: boolean;
    has_member: boolean;
    has_conversation: boolean;
    smtp_configured: boolean;
    model_service_configured: boolean;
  };
  recent_feedbacks: FeedbackAdminRow[];
}

/* ---------------- 用户管理（FR-13） ---------------- */

export interface AdminUsersFilters {
  q: string;
  /** 1=启用 2=禁用；null=全部 */
  status: number | null;
  page: number;
}

export interface AdminUsersPage {
  items: AdminUserItem[];
  total: number;
  page: number;
  page_size: number;
}

export function useAdminUsers(filters: AdminUsersFilters, enabled = true) {
  return useQuery({
    queryKey: [...qk.admin.users, filters],
    queryFn: async (): Promise<AdminUsersPage> => {
      const { data, response } = await api.GET('/api/v1/admin/platform/users', {
        params: {
          query: {
            q: filters.q || undefined,
            status: filters.status ?? undefined,
            page: filters.page,
          },
        },
      });
      if (!response.ok) throw new Error('用户列表加载失败');
      return {
        items: data?.items ?? [],
        total: data?.total ?? 0,
        page: data?.page ?? 1,
        page_size: data?.page_size ?? 20,
      };
    },
    staleTime: 15_000,
    placeholderData: keepPreviousData,
    enabled,
  });
}

/** 创建用户：响应含一次性初始密码（仅此一次展示）。 */
export function useCreateUser() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (body: CreateUserReq): Promise<CreateUserResp> => {
      const { data, response } = await api.POST('/api/v1/admin/platform/users', { body });
      if (!response.ok || !data) throw new Error('创建用户失败');
      return data;
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: qk.admin.users });
    },
  });
}

/** 禁用/启用、设/撤管理员（USER_002/003 由后端 422 返回，调用方 toast e.message）。 */
export function usePatchUser() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async ({ id, body }: { id: number; body: PatchUserReq }): Promise<void> => {
      const { response } = await api.PATCH('/api/v1/admin/platform/users/{id}', {
        params: { path: { id } },
        body,
      });
      if (!response.ok) throw new Error('操作失败');
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: qk.admin.users });
    },
  });
}

/** 重置密码：响应含一次性初始密码。 */
export function useResetPassword() {
  return useMutation({
    mutationFn: async (id: number): Promise<ResetPasswordResp> => {
      const { data, response } = await api.POST('/api/v1/admin/platform/users/{id}/reset-password', {
        params: { path: { id } },
      });
      if (!response.ok || !data) throw new Error('重置密码失败');
      return data;
    },
  });
}

/* ---------------- 模型服务与条目（FR-12） ---------------- */

export function useModelServices(enabled = true) {
  return useQuery({
    queryKey: [...qk.admin.models, 'services'],
    queryFn: async (): Promise<ModelServiceItem[]> => {
      const { data, response } = await api.GET('/api/v1/admin/platform/model-services', {});
      if (!response.ok) throw new Error('模型服务列表加载失败');
      return data?.items ?? [];
    },
    staleTime: 15_000,
    enabled,
  });
}

export interface ModelEntriesFilters {
  service_id: number | null;
  purpose: string | null;
}

export function useModelEntries(filters: ModelEntriesFilters, enabled = true) {
  return useQuery({
    queryKey: [...qk.admin.models, 'entries', filters],
    queryFn: async (): Promise<ModelEntryItem[]> => {
      const { data, response } = await api.GET('/api/v1/admin/platform/model-entries', {
        params: {
          query: {
            service_id: filters.service_id ?? undefined,
            purpose: filters.purpose ?? undefined,
          },
        },
      });
      if (!response.ok) throw new Error('模型条目列表加载失败');
      return data?.items ?? [];
    },
    staleTime: 15_000,
    enabled,
  });
}

export interface CreateModelServiceReq {
  name: string;
  base_url: string;
  /** AES-GCM 加密落库、永不回显 */
  api_key?: string;
}

export function useCreateModelService() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (body: CreateModelServiceReq): Promise<ModelServiceItem> => {
      const { data, response } = await api.POST('/api/v1/admin/platform/model-services', { body });
      if (!response.ok || !data) throw new Error('创建模型服务失败');
      return data;
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: qk.admin.models });
    },
  });
}

export interface PatchModelServiceReq {
  /** key 字段缺省=不修改 */
  api_key?: string;
  base_url?: string;
  enabled?: boolean;
  name?: string;
}

export function usePatchModelService() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async ({
      id,
      body,
    }: {
      id: number;
      body: PatchModelServiceReq;
    }): Promise<ModelServiceItem> => {
      const { data, response } = await api.PATCH('/api/v1/admin/platform/model-services/{id}', {
        params: { path: { id } },
        body,
      });
      if (!response.ok || !data) throw new Error('修改模型服务失败');
      return data;
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: qk.admin.models });
    },
  });
}

export function useDeleteModelService() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (id: number): Promise<void> => {
      const { response } = await api.DELETE('/api/v1/admin/platform/model-services/{id}', {
        params: { path: { id } },
      });
      if (!response.ok) throw new Error('删除模型服务失败');
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: qk.admin.models });
    },
  });
}

/** 测试连接：响应 {chat, embedding, rerank}，值 "ok" 或 "err: <原因>"。 */
export type ModelTestResult = { chat?: string; embedding?: string; rerank?: string };

export function useTestModelService() {
  return useMutation({
    mutationFn: async (id: number): Promise<ModelTestResult> => {
      const { data, response } = await api.POST('/api/v1/admin/platform/model-services/{id}/test', {
        params: { path: { id } },
      });
      if (!response.ok || !data) throw new Error('测试连接失败');
      return { chat: data.chat, embedding: data.embedding, rerank: data.rerank };
    },
  });
}

export interface CreateModelEntryReq {
  service_id: number;
  /** chat|embedding|rerank */
  purpose: string;
  model_name: string;
  /** 模型参数对象（temperature/top_p/dimensions/top_n 等），后端存 JSON 串 */
  params?: Record<string, unknown>;
  /** true 直接设为该用途默认（同用途唯一默认，原默认让位） */
  is_default?: boolean;
}

export function useCreateModelEntry() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (body: CreateModelEntryReq): Promise<ModelEntryItem> => {
      const { data, response } = await api.POST('/api/v1/admin/platform/model-entries', { body });
      if (!response.ok || !data) throw new Error('创建模型条目失败');
      return data;
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: qk.admin.models });
    },
  });
}

export interface PatchModelEntryReq {
  is_default?: boolean;
  model_name?: string;
  params?: Record<string, unknown>;
  purpose?: string;
}

export function usePatchModelEntry() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async ({
      id,
      body,
    }: {
      id: number;
      body: PatchModelEntryReq;
    }): Promise<ModelEntryItem> => {
      const { data, response } = await api.PATCH('/api/v1/admin/platform/model-entries/{id}', {
        params: { path: { id } },
        body,
      });
      if (!response.ok || !data) throw new Error('修改模型条目失败');
      return data;
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: qk.admin.models });
    },
  });
}

export function useDeleteModelEntry() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (id: number): Promise<void> => {
      const { response } = await api.DELETE('/api/v1/admin/platform/model-entries/{id}', {
        params: { path: { id } },
      });
      if (!response.ok) throw new Error('删除模型条目失败');
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: qk.admin.models });
    },
  });
}

/* ---------------- 业务设置（平台管理员，仅排除规则） ---------------- */

type PlatformSettingsView = components['schemas']['service.PlatformSettingsView'];

export function usePlatformSettings(enabled = true) {
  return useQuery({
    queryKey: qk.admin.settings,
    queryFn: async (): Promise<PlatformSettingsView> => {
      const { data, response } = await api.GET('/api/v1/admin/platform/settings', {});
      if (!response.ok || !data) throw new Error('设置加载失败');
      return data;
    },
    staleTime: 15_000,
    enabled,
  });
}

/** 更新业务设置（记审计 setting.update；至少提供 exclusion_rules）。 */
export function usePatchPlatformSettings() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (body: { exclusion_rules: string[] }): Promise<void> => {
      const { response } = await api.PATCH('/api/v1/admin/platform/settings', { body });
      if (!response.ok) throw new Error('保存设置失败');
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: qk.admin.settings });
      // 设置变更记审计：审计查询页需要能筛出最新记录
      void qc.invalidateQueries({ queryKey: qk.admin.audit });
    },
  });
}

/* ---------------- 审计查询（FR-15） ---------------- */

export interface AuditLogsFilters {
  user_id: number | null;
  action: string;
  object_type: string;
  /** RFC3339 UTC（已由调用方从 datetime-local 转换） */
  from: string | null;
  /** RFC3339 UTC 排他边界 */
  to: string | null;
  page: number;
}

export interface AuditLogsPage {
  items: AuditRow[];
  total: number;
  page: number;
  page_size: number;
}

export type AuditScope = 'system' | 'platform';

export function useAuditLogs(filters: AuditLogsFilters, scope: AuditScope = 'platform', enabled = true) {
  return useQuery({
    queryKey: [...qk.admin.audit, scope, filters],
    queryFn: async (): Promise<AuditLogsPage> => {
      const params = {
        query: {
          user_id: filters.user_id ?? undefined,
          action: filters.action || undefined,
          object_type: filters.object_type || undefined,
          from: filters.from ?? undefined,
          to: filters.to ?? undefined,
          page: filters.page,
        },
      };
      const { data, response } =
        scope === 'system'
          ? await api.GET('/api/v1/admin/system/audit-logs', { params })
          : await api.GET('/api/v1/admin/platform/audit-logs', { params });
      if (!response.ok) throw new Error('审计日志加载失败');
      return {
        items: data?.items ?? [],
        total: data?.total ?? 0,
        page: data?.page ?? 1,
        page_size: data?.page_size ?? 20,
      };
    },
    staleTime: 15_000,
    placeholderData: keepPreviousData,
    enabled,
  });
}

/* ---------------- 反馈列表（FR-14 管理侧） ---------------- */

export interface FeedbacksFilters {
  kb_id: number | null;
  /** 1-4；null=全部 */
  reason: number | null;
  from: string | null;
  to: string | null;
  page: number;
}

export interface FeedbacksPage {
  items: FeedbackAdminRow[];
  total: number;
  page: number;
  page_size: number;
}

/** 反馈统计（G5）：总量 / 近 7 / 30 天 + 原因分布 + 按库 Top-10。 */
export function useFeedbackStats() {
  return useQuery({
    queryKey: qk.admin.feedbacksStats,
    queryFn: async () => {
      const { data, response } = await api.GET('/api/v1/admin/platform/feedbacks/stats', {});
      if (!response.ok) throw new Error('反馈统计加载失败');
      return {
        total: data?.total ?? 0,
        last_7_days: data?.last_7_days ?? 0,
        last_30_days: data?.last_30_days ?? 0,
        by_reason: data?.by_reason ?? [],
        by_kb: data?.by_kb ?? [],
      };
    },
  });
}

export function useFeedbacks(filters: FeedbacksFilters, enabled = true) {
  return useQuery({
    queryKey: [...qk.admin.feedbacks, filters],
    queryFn: async (): Promise<FeedbacksPage> => {
      const { data, response } = await api.GET('/api/v1/admin/platform/feedbacks', {
        params: {
          query: {
            kb_id: filters.kb_id ?? undefined,
            reason: filters.reason ?? undefined,
            from: filters.from ?? undefined,
            to: filters.to ?? undefined,
            page: filters.page,
          },
        },
      });
      if (!response.ok) throw new Error('反馈列表加载失败');
      return {
        items: data?.items ?? [],
        total: data?.total ?? 0,
        page: data?.page ?? 1,
        page_size: data?.page_size ?? 20,
      };
    },
    staleTime: 15_000,
    placeholderData: keepPreviousData,
    enabled,
  });
}

/* ---------------- 后台：功能开关 / 运维概览 / 邮件健康 ---------------- */

/** 添加用户（邀请）逐邮箱结果。 */
export interface InviteResultView {
  email: string;
  ok: boolean;
  sent?: boolean;
  link?: string;
  error?: string;
}

export function useFeatureFlags(enabled = true) {
  return useQuery({
    queryKey: ['admin', 'feature-flags'],
    queryFn: async (): Promise<FeatureFlagView[]> => {
      const { data, response } = await api.GET('/api/v1/admin/system/feature-flags', {});
      if (!response.ok) throw new Error('功能开关加载失败');
      return (data?.items ?? []) as FeatureFlagView[];
    },
    staleTime: 15_000,
    enabled,
  });
}

export function usePatchFeatureFlags() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (flags: Record<string, boolean>): Promise<void> => {
      const { response } = await api.PATCH('/api/v1/admin/system/feature-flags', {
        body: { flags },
      });
      if (!response.ok) throw new Error('保存功能开关失败');
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['admin', 'feature-flags'] });
    },
  });
}

export function useOpsOverview(enabled = true) {
  return useQuery({
    queryKey: ['admin', 'ops', 'overview'],
    queryFn: async (): Promise<OpsOverviewView> => {
      const { data, response } = await api.GET('/api/v1/admin/system/ops/overview', {});
      if (!response.ok || !data) throw new Error('运维概览加载失败');
      return data as OpsOverviewView;
    },
    staleTime: 10_000,
    enabled,
  });
}

export function useEmailHealth(enabled = true) {
  return useQuery({
    queryKey: ['admin', 'email-health'],
    queryFn: async (): Promise<EmailHealthView> => {
      const { data, response } = await api.GET('/api/v1/admin/system/email-health', {});
      if (!response.ok || !data) throw new Error('邮件健康加载失败');
      return data as EmailHealthView;
    },
    staleTime: 30_000,
    enabled,
  });
}

/** 反馈聚合（后台只读，不含正文）。 */
export interface SystemFeedbackStatsView {
  total: number;
  last_7_days: number;
  last_30_days: number;
}

export function useSystemFeedbackStats(enabled = true) {
  return useQuery({
    queryKey: ['admin', 'feedback-stats'],
    queryFn: async (): Promise<SystemFeedbackStatsView> => {
      const { data, response } = await api.GET('/api/v1/admin/system/feedback-stats', {});
      if (!response.ok || !data) throw new Error('反馈统计加载失败');
      return {
        total: data.total ?? 0,
        last_7_days: data.last_7_days ?? 0,
        last_30_days: data.last_30_days ?? 0,
      };
    },
    staleTime: 30_000,
    enabled,
  });
}

/* ---------------- 平台首页 / 添加用户（邀请） ---------------- */

export function usePlatformOverview(enabled = true) {
  return useQuery({
    queryKey: ['admin', 'platform', 'overview'],
    queryFn: async (): Promise<PlatformOverviewView> => {
      const { data, response } = await api.GET('/api/v1/admin/platform/overview', {});
      if (!response.ok || !data) throw new Error('平台概览加载失败');
      return data as PlatformOverviewView;
    },
    staleTime: 15_000,
    enabled,
  });
}

export interface CreateInviteReq {
  emails: string[];
  role?: 'user' | 'tenant_admin';
  username?: string;
  display_name?: string;
  phone?: string;
  /** false=只生成激活链接不发邮件；不传=按 SMTP 配置 */
  send_email?: boolean;
}

/** 添加用户（邀请）：返回逐邮箱结果与一次性激活链接。 */
export function useCreateInvite() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (body: CreateInviteReq): Promise<InviteResultView[]> => {
      const { data, response } = await api.POST('/api/v1/admin/platform/invitations', { body });
      if (!response.ok) throw new Error('邀请创建失败');
      return (data?.results ?? []) as InviteResultView[];
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: qk.admin.users });
      void qc.invalidateQueries({ queryKey: ['admin', 'platform', 'overview'] });
    },
  });
}
