/**
 * 路由表 + 守卫（架构 §3）。react-router v7 data router，不用 loader/action——
 * 数据获取全部归 TanStack Query；守卫用「路由包装组件 + <Navigate replace>」。
 *
 * 守卫流程：有 token? → 无 → /login?from=当前路径；must_change_password → /change-password
 * （除该页外全部拦截）；路径以 /admin 开头 → 非 is_admin → forbidden 403 页。
 * 双保险：client 中间件对 AUTH_007 全局广播跳改密（AuthEventBridge 统一导航）。
 */

import { Navigate, createBrowserRouter, useLocation, useNavigate, useParams } from 'react-router-dom';
import type { ReactElement } from 'react';
import { useEffect } from 'react';
import { AppShell } from '@/components/layout/app-shell';
import { CommandPaletteHost } from '@/components/layout/command-palette';
import { AdminShell } from '@/components/layout/admin-shell';
import { adminHomeFor } from '@/components/layout/admin-shell';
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
import { AdminSettingsPage } from '@/pages/admin/settings';
import { AdminFeedbacksPage } from '@/pages/admin/feedbacks';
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

/** 管理端守卫（内层）：任一管理员角色；普通用户 → forbidden 页。 */
function AdminGuard({ children }: { children: ReactElement }) {
  const { user } = useAuth();
  if (adminRoleOf(user) === 0) {
    return <ForbiddenPage />;
  }
  return children;
}

/** /admin 索引：按角色落到各自默认页（后台→设置，平台→用户）。 */
function AdminIndexRedirect() {
  const { user } = useAuth();
  const role = adminRoleOf(user);
  return (
    <Navigate
      replace
      to={adminHomeFor(role === 1 ? 'sysadmin' : role === 2 ? 'tenant_admin' : null)}
    />
  );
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
  { path: '/register', element: <RegisterPage /> }, // FR-16 持邀注册（公开）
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
        path: 'admin',
        element: <AdminShell />,
        children: [
          { index: true, element: <AdminIndexRedirect /> },
          {
            path: 'users',
            element: (
              <AuthGuard>
                <AdminGuard><AdminUsersPage /></AdminGuard>
              </AuthGuard>
            ),
          },
          {
            path: 'invitations',
            element: (
              <AuthGuard>
                <AdminGuard><AdminInvitationsPage /></AdminGuard>
              </AuthGuard>
            ),
          },
          {
            path: 'groups',
            element: (
              <AuthGuard>
                <AdminGuard><AdminGroupsPage /></AdminGuard>
              </AuthGuard>
            ),
          },
          {
            path: 'email',
            element: (
              <AuthGuard>
                <AdminGuard><AdminEmailSettingsPage /></AdminGuard>
              </AuthGuard>
            ),
          },
          {
            path: 'oidc',
            element: (
              <AuthGuard>
                <AdminGuard><AdminOidcSettingsPage /></AdminGuard>
              </AuthGuard>
            ),
          },
          {
            path: 'models',
            element: (
              <AuthGuard>
                <AdminGuard><AdminModelServicesPage /></AdminGuard>
              </AuthGuard>
            ),
          },
          {
            path: 'audit',
            element: (
              <AuthGuard>
                <AdminGuard><AdminAuditLogsPage /></AdminGuard>
              </AuthGuard>
            ),
          },
          {
            path: 'settings',
            element: (
              <AuthGuard>
                <AdminGuard><AdminSettingsPage /></AdminGuard>
              </AuthGuard>
            ),
          },
          {
            path: 'feedbacks',
            element: (
              <AuthGuard>
                <AdminGuard><AdminFeedbacksPage /></AdminGuard>
              </AuthGuard>
            ),
          },
        ],
      },
      { path: '*', element: <AuthGuard><NotFoundPage /></AuthGuard> },
    ],
  },
]);
