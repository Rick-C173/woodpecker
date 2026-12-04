/**
 * 管理端分壳（P1）：后台管理员（sysadmin）与平台管理员（tenant_admin）两套导航。
 * - BACKOFFICE_NAV_GROUPS：/backoffice/*（运维监控、功能开关、系统设置、OIDC、审计、邮件健康）
 * - PLATFORM_NAV_GROUPS：/platform/*（用户/邀请/组、知识库、模型、反馈、业务设置、业务审计）
 * 两套 Shell 共用 AppShell 的侧栏/顶栏与 tokens，仅导航配置与路由守卫不同。
 * AdminShell 仅负责内容区紧凑密度与留白（局部 data-density 覆盖，不落盘）。
 */

import { Outlet } from 'react-router-dom';
import type { LucideIcon } from 'lucide-react';
import {
  Activity,
  ClipboardList,
  Cog,
  KeyRound,
  LayoutDashboard,
  LibraryBig,
  Mail,
  MailCheck,
  MailPlus,
  MessagesSquare,
  SlidersHorizontal,
  ToggleLeft,
  Users,
  UsersRound,
  Wrench,
} from 'lucide-react';

export type AdminRoleName = 'sysadmin' | 'tenant_admin' | 'ops_viewer';

export interface AdminNavItem {
  to: string;
  label: string;
  icon: LucideIcon;
  /** 仅索引路由需要精确匹配（避免父路径在所有子路由高亮）。 */
  end?: boolean;
}

export interface AdminNavGroup {
  label: string;
  items: AdminNavItem[];
}

/** 后台管理员导航（/backoffice/*）。 */
export const BACKOFFICE_NAV_GROUPS: AdminNavGroup[] = [
  {
    label: '概览',
    items: [
      { to: '/backoffice', label: '概览', icon: LayoutDashboard, end: true },
      { to: '/backoffice/ops', label: '运维监控', icon: Activity },
      { to: '/backoffice/feature-flags', label: '功能开关', icon: ToggleLeft },
      { to: '/backoffice/settings', label: '系统设置', icon: Cog },
    ],
  },
  {
    label: '集成',
    items: [
      { to: '/backoffice/oidc', label: 'SSO / OIDC', icon: KeyRound },
      { to: '/backoffice/email-health', label: '邮件发送健康', icon: MailCheck },
    ],
  },
  {
    label: '治理',
    items: [{ to: '/backoffice/audit', label: '审计日志', icon: ClipboardList }],
  },
];

/** 平台管理员导航（/platform/*）。 */
export const PLATFORM_NAV_GROUPS: AdminNavGroup[] = [
  {
    label: '概览',
    items: [{ to: '/platform', label: '概览', icon: LayoutDashboard, end: true }],
  },
  {
    label: '成员',
    items: [
      { to: '/platform/users', label: '用户管理', icon: Users },
      { to: '/platform/invitations', label: '邀请管理', icon: MailPlus },
      { to: '/platform/groups', label: '用户组', icon: UsersRound },
    ],
  },
  {
    label: '业务',
    items: [
      { to: '/kbs', label: '知识库', icon: LibraryBig },
      { to: '/platform/models', label: '模型服务', icon: Wrench },
      { to: '/platform/feedbacks', label: '反馈列表', icon: MessagesSquare },
    ],
  },
  {
    label: '集成',
    items: [
      { to: '/platform/email', label: '邮件配置', icon: Mail },
      { to: '/platform/settings', label: '业务设置', icon: SlidersHorizontal },
    ],
  },
  {
    label: '治理',
    items: [{ to: '/platform/audit', label: '业务审计', icon: ClipboardList }],
  },
];

/** 按角色过滤导航（运维员工只读复用后台导航；无角色返回空）。 */
export function adminNavGroups(role: AdminRoleName | null): AdminNavGroup[] {
  if (role === 'sysadmin' || role === 'ops_viewer') return BACKOFFICE_NAV_GROUPS;
  if (role === 'tenant_admin') return PLATFORM_NAV_GROUPS;
  return [];
}

/** 角色默认管理页（登录落点/旧 /admin 索引跳转）。 */
export function adminHomeFor(role: AdminRoleName | null): string {
  if (role === 'sysadmin' || role === 'ops_viewer') return '/backoffice';
  if (role === 'tenant_admin') return '/platform';
  return '/';
}

/** 管理端路由 → 页面名（AppShell 顶栏面包屑用）。 */
export const ADMIN_LABELS: Record<string, string> = Object.fromEntries(
  [...BACKOFFICE_NAV_GROUPS, ...PLATFORM_NAV_GROUPS].flatMap((g) =>
    g.items.map((i) => [i.to, i.label]),
  ),
);

/** 管理端壳：compact 密度子树（不落盘）+ 内容留白（移动端收窄）+ Outlet。 */
export function AdminShell() {
  return (
    <div data-density="compact" className="h-full px-4 py-5 sm:px-7 sm:py-6">
      <Outlet />
    </div>
  );
}
