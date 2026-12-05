/**
 * 路由表 + 守卫（架构 §3）。react-router v7 data router，不用 loader/action——
 * 数据获取全部归 TanStack Query；守卫用「路由包装组件 + <Navigate replace>」。
 *
 * 守卫流程：有 token? → 无 → /login?from=当前路径；must_change_password → /change-password
 * （除该页外全部拦截）；/backoffice/* 仅 sysadmin，/platform/* 仅 tenant_admin，
 * 普通用户/错角色 → forbidden 403 页；旧 /admin/* 按角色重定向到新前缀。
 * 双保险：client 中间件对 AUTH_007 全局广播跳改密（AuthEventBridge 统一导航）。
 */

import { Navigate, createBrowserRouter, useLocation, useNavigate, useParams } from 'react-router-dom';
import type { ReactElement } from 'react';
import { useEffect } from 'react';
import { AppShell } from '@/components/layout/app-shell';
import { CommandPaletteHost } from '@/components/layout/command-palette';
import { AdminShell } from '@/components/layout/admin-shell';
import { useAuth } from '@/hooks/use-auth';
import { adminRoleOf, onAuthEvent } from '@/lib/auth';

import { LoginPage } from '@/pages/login';
import { SetupPage } from '@/pages/setup';
import { RegisterPage } from '@/pages/register';
import { ChatHomePage } from '@/pages/chat-home';
import { ChangePasswordPage } from '@/pages/change-password';
import { KbsPage } from '@/pages/kbs';
import { KbDetailPage } from '@/pages/kb-detail';
import { KbDocumentDetailPage } from '@/pages/kb-document-detail';
import { KbSearchPage } from '@/pages/kb-search';
import { KbChatPage } from '@/pages/kb-chat';
import { AdminUsersPage } from '@/pages/admin/users';
import { AdminInvitationsPage } from '@/pages/admin/invitations';
import { AdminEmailSettingsPage } from '@/pages/admin/email-settings';
import { AdminGroupsPage } from '@/pages/admin/groups';
import { AdminOidcSettingsPage } from '@/pages/admin/oidc-settings';
import { AdminModelServicesPage } from '@/pages/admin/model-services';
import { AdminAuditLogsPage } from '@/pages/admin/audit-logs';
import { AdminFeedbacksPage } from '@/pages/admin/feedbacks';
import { BackofficeDashboardPage } from '@/pages/backoffice/dashboard';
import { BackofficeOpsPage } from '@/pages/backoffice/ops';
import { BackofficeFeatureFlagsPage } from '@/pages/backoffice/feature-flags';
import { BackofficeSettingsPage } from '@/pages/backoffice/system-settings';
import { BackofficeEmailHealthPage } from '@/pages/backoffice/email-health';
import { PlatformDashboardPage } from '@/pages/platform/dashboard';
import { PlatformSettingsPage } from '@/pages/platform/settings';
import { NotFoundPage } from '@/pages/not-found';
import { ForbiddenPage } from '@/pages/forbidden';
import { DesignPage } from '@/pages/design';
import { SettingsTokensPage } from '@/pages/settings/tokens';
import { SettingsProfilePage } from '@/pages/settings/profile';
import { SettingsModelsPage } from '@/pages/settings/models';

/** 未登录 → /login?from=当前路径（AuthGuard）。 */
function AuthGuard({ children }: { children: ReactElement }) {
  const { loggedIn, user } = useAuth();
  const location = useLocation();
  if (!loggedIn) {
    return <Navigate replace to={`/login?from=${encodeURIComponent(location.pathname)}`} />;
  }
  // must_change_password：除改密页外全部拦截
  if (user?.must_change_password && location.pathname !== '/change-password') {
    return <Navigate replace to="/change-password" />;
  }
  return children;
}

/** 已登录访问 /login → 问答首页（LoginGuard）。 */
function LoginGuard({ children }: { children: ReactElement }) {
  const { loggedIn } = useAuth();
  if (loggedIn) {
    return <Navigate replace to="/" />;
  }
  return children;
}

/** 后台守卫：后台管理员或运维员工（只读）；平台管理员/普通用户 → forbidden 页。 */
function BackofficeGuard({ children }: { children: ReactElement }) {
  const { user } = useAuth();
  const role = adminRoleOf(user);
  if (role !== 1 && role !== 3) {
    return <ForbiddenPage />;
  }
  return children;
}

/** 平台管理员守卫：仅 tenant_admin。 */
function TenantAdminGuard({ children }: { children: ReactElement }) {
  const { user } = useAuth();
  if (adminRoleOf(user) !== 2) {
    return <ForbiddenPage />;
  }
  return children;
}

/** 旧 /admin/* 按角色重定向到 /backoffice 或 /platform（保留一个版本的兼容）。 */
function legacyAdminTarget(pathname: string, role: 0 | 1 | 2 | 3): string {
  if (role === 1 || role === 3) {
    const map: Record<string, string> = {
      '/admin/oidc': '/backoffice/oidc',
      '/admin/audit': '/backoffice/audit',
      '/admin/settings': '/backoffice/settings',
      '/admin/email': '/backoffice/email-health',
    };
    return map[pathname] ?? '/backoffice';
  }
  if (role === 2) {
    const map: Record<string, string> = {
      '/admin/users': '/platform/users',
      '/admin/invitations': '/platform/invitations',
      '/admin/groups': '/platform/groups',
      '/admin/email': '/platform/email',
      '/admin/models': '/platform/models',
      '/admin/feedbacks': '/platform/feedbacks',
      '/admin/audit': '/platform/audit',
      '/admin/settings': '/platform/settings',
    };
    return map[pathname] ?? '/platform';
  }
  return '/';
}

function LegacyAdminRedirect() {
  const { user } = useAuth();
  const { pathname } = useLocation();
  return <Navigate replace to={legacyAdminTarget(pathname, adminRoleOf(user))} />;
}

/**
 * 根路径：SSO 回跳中转 + 问答首页。
 * - 后端回调 302 到 `/?oidc=<code>`（或 `/?oidc_error=`）→ 透传 /login（登录页负责兑换/提示）；
 * - 无参数时渲染问答首页（核心任务首屏），不再默认跳知识库列表。
 */
function RootRedirect() {
  const params = new URLSearchParams(window.location.search);
  const code = params.get('oidc');
  const oidcError = params.get('oidc_error');
  if (code) {
    return <Navigate replace to={`/login?oidc=${encodeURIComponent(code)}`} />;
  }
  if (oidcError) {
    return <Navigate replace to={`/login?oidc_error=${encodeURIComponent(oidcError)}`} />;
  }
  return (
    <AuthGuard>
      <ChatHomePage />
    </AuthGuard>
  );
}

/** 旧链接兼容：/kbs/:kbId/chat → /chat?kb=:kbId（知识库作为查询属性）。 */
function LegacyKbChatRedirect() {
  const { kbId } = useParams();
  return <Navigate replace to={`/chat?kb=${encodeURIComponent(kbId ?? '')}`} />;
}

/** 旧链接兼容：/kbs/:kbId/chat/:cId → /chat/:cId。 */
function LegacyConversationRedirect() {
  const { cId } = useParams();
  return <Navigate replace to={`/chat/${encodeURIComponent(cId ?? '')}`} />;
}

/** 全局认证事件桥：client 中间件广播 401 / AUTH_007 → 统一导航。 */
function AuthEventBridge() {
  const navigate = useNavigate();
  useEffect(() => {
    return onAuthEvent((event) => {
      if (event === 'logout') {
        navigate(`/login?from=${encodeURIComponent(window.location.pathname)}`, { replace: true });
      } else {
        navigate('/change-password', { replace: true });
      }
    });
  }, [navigate]);
  return null;
}

export const router = createBrowserRouter([
  { path: '/login', element: <LoginGuard><LoginPage /></LoginGuard> },
  { path: '/setup', element: <SetupPage /> }, // 首次启动引导（BOOTSTRAP_MODE=web，公开）
  { path: '/register', element: <RegisterPage /> }, // 自助注册或 FR-16 持邀注册（公开，按 invite 参数区分）
  { path: '/change-password', element: <ChangePasswordPage /> },
  { path: '/design', element: <DesignPage /> }, // 设计系统演示页（阶段 A 验收，公开）
  {
    path: '/',
    element: (
      <>
        <AuthEventBridge />
        <CommandPaletteHost />
        <AppShell />
      </>
    ),
    children: [
      { index: true, element: <RootRedirect /> },
      { path: 'kbs', element: <AuthGuard><KbsPage /></AuthGuard> },
      { path: 'kbs/:kbId', element: <AuthGuard><KbDetailPage /></AuthGuard> },
      {
        path: 'kbs/:kbId/documents/:docId',
        element: <AuthGuard><KbDocumentDetailPage /></AuthGuard>,
      },
      { path: 'kbs/:kbId/search', element: <AuthGuard><KbSearchPage /></AuthGuard> },
      // 问答路由收敛：会话为顶层资源，知识库通过 ?kb= 或会话详情派生
      { path: 'chat', element: <AuthGuard><KbChatPage /></AuthGuard> },
      { path: 'chat/:cId', element: <AuthGuard><KbChatPage /></AuthGuard> },
      {
        path: 'kbs/:kbId/chat',
        element: <AuthGuard><LegacyKbChatRedirect /></AuthGuard>,
      },
      {
        path: 'kbs/:kbId/chat/:cId',
        element: <AuthGuard><LegacyConversationRedirect /></AuthGuard>,
      },
      {
        path: 'settings/profile',
        element: (
          <AuthGuard>
            <SettingsProfilePage />
          </AuthGuard>
        ),
      },
      {
        path: 'settings/models',
        element: (
          <AuthGuard>
            <SettingsModelsPage />
          </AuthGuard>
        ),
      },
      {
        path: 'settings/tokens',
        element: (
          <AuthGuard>
            <SettingsTokensPage />
          </AuthGuard>
        ),
      },
      {
        path: 'backoffice',
        element: (
          <AuthGuard>
            <BackofficeGuard>
              <AdminShell />
            </BackofficeGuard>
          </AuthGuard>
        ),
        children: [
          { index: true, element: <BackofficeDashboardPage /> },
          { path: 'ops', element: <BackofficeOpsPage /> },
          { path: 'feature-flags', element: <BackofficeFeatureFlagsPage /> },
          { path: 'settings', element: <BackofficeSettingsPage /> },
          { path: 'oidc', element: <AdminOidcSettingsPage /> },
          { path: 'audit', element: <AdminAuditLogsPage /> },
          { path: 'email-health', element: <BackofficeEmailHealthPage /> },
        ],
      },
      {
        path: 'platform',
        element: (
          <AuthGuard>
            <TenantAdminGuard>
              <AdminShell />
            </TenantAdminGuard>
          </AuthGuard>
        ),
        children: [
          { index: true, element: <PlatformDashboardPage /> },
          { path: 'users', element: <AdminUsersPage /> },
          { path: 'invitations', element: <AdminInvitationsPage /> },
          { path: 'groups', element: <AdminGroupsPage /> },
          { path: 'email', element: <AdminEmailSettingsPage /> },
          { path: 'models', element: <AdminModelServicesPage /> },
          { path: 'audit', element: <AdminAuditLogsPage /> },
          { path: 'settings', element: <PlatformSettingsPage /> },
          { path: 'feedbacks', element: <AdminFeedbacksPage /> },
        ],
      },
      // 旧 /admin/*：按角色重定向到新分壳（保留一个版本兼容）
      { path: 'admin', element: <AuthGuard><LegacyAdminRedirect /></AuthGuard> },
      { path: 'admin/*', element: <AuthGuard><LegacyAdminRedirect /></AuthGuard> },
      { path: '*', element: <AuthGuard><NotFoundPage /></AuthGuard> },
    ],
  },
]);
