/**
 * 登录后主布局（v2 冷静工具风，规划 §4：一套框架，两种模式）：
 * - 侧栏变体按路由切换：用户侧（知识库 / 最近访问 / 个人）↔ /admin/*（管理侧三组导航），
 *   双栏不嵌套；折叠动画为 demo 批准模式——宽度过渡 + 文字 max-width 收起，
 *   图标位置两态恒定（padding/图标/行高不变），无跳动。
 * - 顶栏：命令面板入口（Ctrl+K）+ 面包屑（深度 ≥2 且有跳转意义才展示）；明暗切换收进用户菜单。
 * - 侧栏底部用户菜单：修改密码 / 外观（明暗·配色·密度）/ 退出登录。
 * - 管理端密度：AdminShell 内局部 data-density='compact' 覆盖，不落盘。
 */

import { Fragment, useEffect, useMemo } from 'react';
import { Link, NavLink, Outlet, useLocation, useNavigate } from 'react-router-dom';
import {
  ArrowLeft,
  Bell,
  Bird,
  BookMarked,
  Bot,
  ChevronUp,
  FolderPlus,
  KeyRound,
  LibraryBig,
  LogOut,
  Menu,
  MessageCircle,
  PanelLeftClose,
  PanelLeftOpen,
  Plus,
  Search,
  ShieldCheck,
  Upload,
  UserPlus,
  UserRound,
  X,
} from 'lucide-react';
import { toast } from 'sonner';
import { useUiStore } from '@/stores/ui-store';
import { useAuth } from '@/hooks/use-auth';
import { useKbsList } from '@/hooks/use-kbs';
import { adminRoleOf, isLoggedIn } from '@/lib/auth';
import { clearAvatarCache } from '@/lib/avatar';
import { clearKbIconCache } from '@/lib/kb-icon';
import { displayNameOf } from '@/lib/display';
import { getRecentKbIds } from '@/lib/recent-kbs';
import { fromNow } from '@/lib/time';
import {
  useMarkAllNotificationsRead,
  useMarkNotificationRead,
  useNotifications,
} from '@/hooks/use-notifications';
import { useFeatureFlag } from '@/hooks/use-feature-flags';
import type { components } from '@/api/schema';
import { UserAvatar } from '@/components/shared/user-avatar';
import { KbAvatar } from '@/components/shared/kb-avatar';
import { useTheme, THEME_PREFERENCES } from '@/components/theme/theme-provider';
import { PaletteDots } from '@/components/theme/theme-controls';
import { DensityProvider, useDensity } from '@/components/theme/density-provider';
import { DENSITIES, densityLabel } from '@/components/theme/density';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu';
import {
  Breadcrumb,
  BreadcrumbItem,
  BreadcrumbList,
  BreadcrumbPage,
  BreadcrumbSeparator,
} from '@/components/ui/breadcrumb';
import { adminNavGroups, adminHomeFor, ADMIN_LABELS } from './admin-shell';
import { cn } from '@/lib/utils';

/** 侧栏知识库导航最多展示数（更多走 /kbs 列表页）。 */
const SIDEBAR_KB_LIMIT = 8;

type KBItem = components['schemas']['service.KBItem'];
type NotificationItem = components['schemas']['service.NotificationItem'];

const COLLAPSE_SPAN =
  'min-w-0 overflow-hidden whitespace-nowrap transition-[max-width,opacity] duration-200 ease-[cubic-bezier(0.2,0,0,1)]';

/** 可折叠文字 span：基态展开（移动端抽屉恒展开）；折叠仅在 ≥lg 桌面生效。 */
function CollapsibleSpan({
  collapsed,
  className,
  children,
}: {
  collapsed: boolean;
  className?: string;
  children: React.ReactNode;
}) {
  return (
    <span
      className={cn(
        COLLAPSE_SPAN,
        'max-w-[200px] opacity-100',
        collapsed && 'lg:max-w-0 lg:opacity-0',
        className,
      )}
    >
      {children}
    </span>
  );
}

/**
 * 侧栏导航行：行高/内距/图标位两态恒定，激活态 = accent 弱底 + 强调色文字。
 * quickTo：库条目的「直接提问」快捷入口（hover/focus 显示，桌面折叠态隐藏）。
 */
function NavRow({
  to,
  icon: Icon,
  leading,
  label,
  collapsed,
  end,
  quickTo,
  quickLabel,
  activeWhen,
}: {
  to: string;
  icon: React.ComponentType<{ className?: string; 'aria-hidden'?: boolean | 'true' | 'false' }>;
  /** 自定义图标位（如知识库自定义图标）；提供时替代 icon。 */
  leading?: React.ReactNode;
  label: string;
  collapsed: boolean;
  end?: boolean;
  quickTo?: string;
  quickLabel?: string;
  /** 额外的激活路径判定（如「问答」在 /chat 下也保持高亮） */
  activeWhen?: (pathname: string) => boolean;
}) {
  const { pathname } = useLocation();
  return (
    <div className="group/nav relative">
      <NavLink
        to={to}
        end={end}
        title={label}
        className={({ isActive }) =>
          cn(
            'flex h-[34px] items-center gap-2.5 rounded-[var(--radius-sm)] px-2.5 text-[13px] transition-colors',
            (activeWhen ? activeWhen(pathname) : isActive)
              ? 'bg-[var(--accent-weak)] font-semibold text-[var(--accent)]'
              : 'text-[var(--muted)] hover:bg-[var(--hover-bg)] hover:text-[var(--foreground)]',
            quickTo && (collapsed ? 'pr-8 lg:pr-2.5' : 'pr-8'),
          )
        }
      >
        {leading ?? <Icon className="size-4 shrink-0" aria-hidden={true} />}
        <CollapsibleSpan collapsed={collapsed}>{label}</CollapsibleSpan>
      </NavLink>
      {quickTo && quickLabel ? (
        <Link
          to={quickTo}
          title={quickLabel}
          aria-label={`${quickLabel}：${label}`}
          onClick={(e) => e.stopPropagation()}
          className={cn(
            'absolute right-1.5 top-1/2 flex size-6 -translate-y-1/2 items-center justify-center rounded-[var(--radius-sm)] text-[var(--faint)] opacity-0 transition-opacity hover:bg-[var(--hover-bg)] hover:text-[var(--accent-text)] focus-visible:opacity-100 group-hover/nav:opacity-100 max-lg:opacity-100',
            collapsed && 'lg:hidden',
          )}
        >
          <MessageCircle className="size-3.5" aria-hidden="true" />
        </Link>
      ) : null}
    </div>
  );
}

/** 分组标题：折叠时文字收起、分割线淡入（仅 ≥lg；移动端恒展开）。 */
function NavGroup({ label, collapsed }: { label: string; collapsed: boolean }) {
  return (
    <div
      className={cn(
        'relative flex items-center gap-2 overflow-hidden px-2.5 pb-1 pt-4',
        // 折叠态去掉文字与分割线之间的 gap
        collapsed && 'lg:gap-0',
      )}
    >
      <CollapsibleSpan
        collapsed={collapsed}
        className="text-[11px] font-semibold uppercase tracking-wider text-[var(--faint)]"
      >
        {label}
      </CollapsibleSpan>
      <span
        aria-hidden
        data-testid="nav-group-divider"
        className={cn(
          // 绝对定位铺满分组内宽（外层 nav 与分组自身都有 px，flex 子项只会剩 15px）
          'absolute inset-x-0 top-1/2 h-px -translate-y-1/2 transition-opacity duration-200',
          collapsed
            ? 'bg-[var(--border-strong)] opacity-0 lg:opacity-100'
            : 'bg-[var(--border)] opacity-0',
        )}
      />
    </div>
  );
}

/** 面包屑模型：深度 ≥2 且有跳转意义才返回非 null（规划 §2.2）。 */
function breadcrumbsFor(
  pathname: string,
): Array<{ label: string; to?: string }> | null {
  let m = /^\/kbs\/([^/]+)\/documents\/([^/]+)/.exec(pathname);
  if (m) return [{ label: '知识库', to: '/kbs' }, { label: '文档' }];
  m = /^\/kbs\/([^/]+)\/search/.exec(pathname);
  if (m) return [{ label: '知识库', to: '/kbs' }, { label: '搜索' }];
  m = /^\/kbs\/([^/]+)\/chat/.exec(pathname);
  if (m) return [{ label: '知识库', to: '/kbs' }, { label: '问答' }];
  if (pathname === '/chat' || pathname.startsWith('/chat/')) {
    return [{ label: '知识库', to: '/kbs' }, { label: '问答' }];
  }
  m = /^\/kbs\/([^/]+)/.exec(pathname);
  if (m) return [{ label: '知识库', to: '/kbs' }, { label: '知识库详情' }];
  if (pathname.startsWith('/backoffice')) {
    if (pathname === '/backoffice') return null;
    const label = ADMIN_LABELS[pathname];
    return label
      ? [{ label: '后台管理', to: '/backoffice' }, { label }]
      : [{ label: '后台管理', to: '/backoffice' }];
  }
  if (pathname.startsWith('/platform')) {
    if (pathname === '/platform') return null;
    const label = ADMIN_LABELS[pathname];
    return label
      ? [{ label: '平台管理', to: '/platform' }, { label }]
      : [{ label: '平台管理', to: '/platform' }];
  }
  if (pathname.startsWith('/admin')) {
    return [{ label: '管理后台' }];
  }
  return null;
}

/** 外观设置小节（用户菜单内）：明暗三态 · 配色五点 · 密度双档。 */
function AppearanceSection() {
  const { theme, setTheme } = useTheme();
  const { density, setDensity } = useDensity();
  const segBtn = (active: boolean) =>
    cn(
      'h-7 rounded-[var(--radius-sm)] px-2 text-xs transition-colors',
      active
        ? 'bg-[var(--accent)] font-medium text-[var(--on-accent)]'
        : 'text-[var(--muted)] hover:bg-[var(--hover-bg)] hover:text-[var(--foreground)]',
    );
  return (
    <div className="space-y-2 px-2 pb-2">
      <div className="flex items-center gap-1">
        <span className="w-8 shrink-0 text-xs text-[var(--faint)]">明暗</span>
        {THEME_PREFERENCES.map((p) => (
          <button key={p} type="button" className={segBtn(theme === p)} aria-pressed={theme === p} onClick={() => setTheme(p)}>
            {p === 'system' ? '跟随系统' : p === 'light' ? '浅色' : '深色'}
          </button>
        ))}
      </div>
      <div className="flex items-center gap-3">
        <span className="w-8 shrink-0 text-xs text-[var(--faint)]">配色</span>
        <PaletteDots />
      </div>
      <div className="flex items-center gap-1">
        <span className="w-8 shrink-0 text-xs text-[var(--faint)]">密度</span>
        {DENSITIES.map((d) => (
          <button key={d} type="button" className={segBtn(density === d)} aria-pressed={density === d} onClick={() => setDensity(d)}>
            {densityLabel(d)}
          </button>
        ))}
      </div>
    </div>
  );
}

function ShellInner() {
  const { user, logout } = useAuth();
  const collapsed = useUiStore((s) => s.sidebarCollapsed);
  const toggleSidebar = useUiStore((s) => s.toggleSidebar);
  const mobileNavOpen = useUiStore((s) => s.mobileNavOpen);
  const setMobileNavOpen = useUiStore((s) => s.setMobileNavOpen);
  const setCommandOpen = useUiStore((s) => s.setCommandOpen);
  const { pathname } = useLocation();
  const navigate = useNavigate();

  const isAdminRoute =
    pathname.startsWith('/backoffice') ||
    pathname.startsWith('/platform') ||
    pathname.startsWith('/admin');
  const breadcrumbs = breadcrumbsFor(pathname);

  // 未登录（守卫跳转瞬间）不发列表请求，避免 401 噪音；管理端也需要知识库列表（全局新建入口）
  const kbs = useKbsList(isLoggedIn());
  // 站内通知（P3）：30s 轮询未读数；仅登录后请求
  const notifications = useNotifications(isLoggedIn());
  const globalSearchEnabled = useFeatureFlag('global_search');
  const modelSelectionEnabled = useFeatureFlag('model_selection');
  const markNotificationRead = useMarkNotificationRead();
  const markAllNotificationsRead = useMarkAllNotificationsRead();
  const unreadCount = notifications.data?.unread_count ?? 0;
  const handleNotification = (n: NotificationItem) => {
    if (!n.read && typeof n.id === 'number') markNotificationRead.mutate(n.id);
    if (n.link) navigate(n.link);
  };

  // P1-3：真实「最近访问」——按 localStorage 记录的访问顺序置顶，其余保持服务端顺序
  const orderedKbs = useMemo(() => {
    const all = kbs.data ?? [];
    const recentIds = getRecentKbIds();
    const recents = recentIds
      .map((id) => all.find((kb) => kb.id === id))
      .filter((kb): kb is KBItem => Boolean(kb));
    const rest = all.filter((kb) => kb.id === undefined || !recentIds.includes(kb.id));
    return [...recents, ...rest];
    // pathname 变化时重读 localStorage（详情页访问会更新记录）
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [kbs.data, pathname]);
  const sidebarKbs = orderedKbs.slice(0, SIDEBAR_KB_LIMIT);
  const recentGroupLabel = (kbs.data ?? []).some(
    (kb) => kb.id !== undefined && getRecentKbIds().includes(kb.id),
  )
    ? '最近访问'
    : '我的知识库';

  // 路由变化：收起移动端抽屉
  useEffect(() => {
    setMobileNavOpen(false);
  }, [pathname, setMobileNavOpen]);

  const handleLogout = () => {
    clearAvatarCache(); // 头像 object URL 与登录态同生命周期，避免下一账号看到上一账号头像
    clearKbIconCache();
    logout();
    toast.success('已退出登录');
    navigate('/login', { replace: true });
  };

  // 展示名：昵称优先，未设置回退登录名（资料页保存后经 updateAuthUser 即时刷新）
  const displayName = displayNameOf(user);
  const role = adminRoleOf(user);
  const roleName =
    role === 1 ? '后台管理员' : role === 2 ? '平台管理员' : role === 3 ? '运维员工（只读）' : '普通用户';
  const roleKey = role === 1 ? 'sysadmin' : role === 2 ? 'tenant_admin' : role === 3 ? 'ops_viewer' : null;
  const navGroups = adminNavGroups(roleKey);
  const adminHome = adminHomeFor(roleKey);

  // 顶栏全局新建（P2）：知识库/邀请成员仅平台管理员；接入知识源需至少一个可编辑库。
  const editableKb = useMemo(() => {
    const all = kbs.data ?? [];
    if (role === 1 || role === 3) return null;
    if (role === 2) return all[0] ?? null;
    return all.find((kb) => kb.my_role === 'owner' || kb.my_role === 'editor') ?? null;
  }, [kbs.data, role]);
  const showCreateMenu = role === 2 || editableKb !== null;

  return (
    <div className="flex h-screen bg-[var(--background)] text-[var(--foreground)]">
      {/* ---------- 移动端抽屉遮罩（<lg） ---------- */}
      {mobileNavOpen && (
        <div
          className="fixed inset-0 z-40 bg-black/40 lg:hidden"
          aria-hidden="true"
          onClick={() => setMobileNavOpen(false)}
          data-testid="sidebar-backdrop"
        />
      )}

      {/* ---------- 侧栏（双变体；<lg 为 off-canvas 抽屉） ---------- */}
      <aside
        data-testid="sidebar"
        className={cn(
          'fixed inset-y-0 left-0 z-50 flex h-full w-[min(var(--side-w),85vw)] flex-none flex-col border-r border-[var(--border)] bg-[var(--card)]',
          'transition-[transform,width] duration-200 ease-[cubic-bezier(0.2,0,0,1)]',
          'lg:static lg:z-auto lg:translate-x-0',
          collapsed ? 'lg:w-14' : 'lg:w-[var(--side-w)]',
          mobileNavOpen ? 'translate-x-0 shadow-[var(--shadow-hover)]' : '-translate-x-full',
        )}
      >
        {/* 品牌 */}
        <div className="flex h-12 shrink-0 items-center gap-2 px-2.5">
          <span
            className="flex size-7 shrink-0 items-center justify-center rounded-[var(--radius-sm)] bg-[var(--accent)] text-[var(--on-accent)]"
            aria-hidden
          >
            <Bird className="size-4" />
          </span>
          <CollapsibleSpan collapsed={collapsed} className="text-sm font-bold">
            啄木鸟
          </CollapsibleSpan>
        </div>
        {/* 折叠开关：仅桌面显示（移动端用顶栏菜单键）；位置两态恒定（左对齐），仅图标语义切换 */}
        <div className="hidden h-8 shrink-0 items-center px-2.5 pb-1 lg:flex">
          <button
            type="button"
            onClick={toggleSidebar}
            title={collapsed ? '展开侧栏' : '折叠侧栏'}
            aria-label={collapsed ? '展开侧栏' : '折叠侧栏'}
            aria-expanded={!collapsed}
            data-testid="sidebar-toggle"
            className="flex size-8 items-center justify-center rounded-[var(--radius-sm)] text-[var(--muted)] transition-colors hover:bg-[var(--hover-bg)] hover:text-[var(--foreground)]"
          >
            {collapsed ? <PanelLeftOpen className="size-4" /> : <PanelLeftClose className="size-4" />}
          </button>
        </div>

        {/* 导航区 */}
        <nav className="min-h-0 flex-1 overflow-y-auto px-2.5 pb-2">
          {isAdminRoute ? (
            <>
              <NavRow to="/kbs" icon={ArrowLeft} label="返回知识库" collapsed={collapsed} />
              {navGroups.map((group) => (
                <div key={group.label}>
                  <NavGroup label={group.label} collapsed={collapsed} />
                  {group.items.map((item) => (
                    <NavRow key={item.to} to={item.to} icon={item.icon} label={item.label} collapsed={collapsed} end={item.end} />
                  ))}
                </div>
              ))}
            </>
          ) : (
            <>
              <NavRow
                to="/"
                icon={MessageCircle}
                label="问答"
                collapsed={collapsed}
                end
                activeWhen={(p) => p === '/' || p === '/chat' || p.startsWith('/chat/')}
              />
              <NavRow to="/kbs" icon={LibraryBig} label="知识库" collapsed={collapsed} end />
              {sidebarKbs.length > 0 && (
                <>
                  <NavGroup label={recentGroupLabel} collapsed={collapsed} />
                  {kbs.isLoading ? (
                    <p className="px-2.5 py-1 text-xs text-[var(--faint)]">加载中…</p>
                  ) : (
                    sidebarKbs.map((kb) => (
                      <NavRow
                        key={kb.id}
                        to={`/kbs/${kb.id}`}
                        icon={BookMarked}
                        leading={
                          <KbAvatar
                            kbId={kb.id}
                            name={kb.name}
                            icon={kb.icon}
                            size={18}
                            className="rounded-[4px]"
                          />
                        }
                        label={kb.name ?? ''}
                        collapsed={collapsed}
                        quickTo={`/chat?kb=${kb.id}`}
                        quickLabel="向该库提问"
                      />
                    ))
                  )}
                  {(kbs.data?.length ?? 0) > SIDEBAR_KB_LIMIT && (
                    <NavRow
                      to="/kbs"
                      icon={LibraryBig}
                      label={`查看全部（${kbs.data?.length ?? 0}）`}
                      collapsed={collapsed}
                    />
                  )}
                </>
              )}
              {role !== 0 && (
                <>
                  <NavGroup label="管理" collapsed={collapsed} />
                  <NavRow to={adminHome} icon={ShieldCheck} label="管理后台" collapsed={collapsed} />
                </>
              )}
            </>
          )}
        </nav>

        {/* 用户菜单 */}
        <div className="shrink-0 border-t border-[var(--border)] p-2.5">
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <button
                type="button"
                data-testid="user-menu-trigger"
                aria-label="用户菜单"
                title={user?.username ?? ''}
                className={cn(
                  'flex h-11 w-full items-center gap-2.5 rounded-[var(--radius-sm)] px-1.5 transition-colors hover:bg-[var(--hover-bg)]',
                  // 折叠态只保留头像：隐藏文字/箭头占位并居中，hover 底色与头像对齐
                  collapsed && 'lg:h-9 lg:justify-center lg:gap-0 lg:px-0',
                )}
              >
                <UserAvatar userId={user?.user_id} name={displayName} size={32} />
                <span className={cn('min-w-0 flex-1 text-left', collapsed && 'lg:hidden')}>
                  <CollapsibleSpan collapsed={collapsed} className="block text-[13px] font-semibold leading-tight">
                    {displayName}
                  </CollapsibleSpan>
                  <CollapsibleSpan collapsed={collapsed} className="block text-[11px] leading-tight text-[var(--muted)]">
                    {roleName}
                  </CollapsibleSpan>
                </span>
                <ChevronUp
                  className={cn(
                    'size-3.5 shrink-0 text-[var(--faint)] transition-opacity duration-200',
                    collapsed ? 'lg:hidden' : 'opacity-100',
                  )}
                  aria-hidden
                />
              </button>
            </DropdownMenuTrigger>
            <DropdownMenuContent side="top" align="start" className="w-64">
              <DropdownMenuLabel>
                {displayName} · {roleName}
              </DropdownMenuLabel>
              <DropdownMenuItem onSelect={() => navigate('/settings/profile')}>
                <UserRound aria-hidden />
                个人资料
              </DropdownMenuItem>
              <DropdownMenuItem onSelect={() => navigate('/settings/tokens')}>
                <KeyRound aria-hidden />
                API Token
              </DropdownMenuItem>
              {modelSelectionEnabled ? (
                <DropdownMenuItem onSelect={() => navigate('/settings/models')}>
                  <Bot aria-hidden />
                  我的模型
                </DropdownMenuItem>
              ) : null}
              <DropdownMenuItem onSelect={() => navigate('/change-password')}>
                <KeyRound aria-hidden />
                修改密码
              </DropdownMenuItem>
              <DropdownMenuSeparator />
              <DropdownMenuLabel>外观</DropdownMenuLabel>
              <AppearanceSection />
              <DropdownMenuSeparator />
              <DropdownMenuItem variant="destructive" onSelect={handleLogout}>
                <LogOut aria-hidden />
                退出登录
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
      </aside>

      {/* ---------- 右列：顶栏 + 内容 ---------- */}
      <div className="flex min-w-0 flex-1 flex-col">
        <header className="flex h-12 shrink-0 items-center gap-3 border-b border-[var(--border)] bg-[var(--card)] px-4">
          {/* 移动端导航抽屉开关（<lg） */}
          <button
            type="button"
            onClick={() => setMobileNavOpen(!mobileNavOpen)}
            aria-label={mobileNavOpen ? '关闭导航菜单' : '打开导航菜单'}
            aria-expanded={mobileNavOpen}
            data-testid="sidebar-mobile-toggle"
            className="flex size-8 flex-none items-center justify-center rounded-[var(--radius-sm)] text-[var(--muted)] transition-colors hover:bg-[var(--hover-bg)] hover:text-[var(--foreground)] lg:hidden"
          >
            {mobileNavOpen ? <X className="size-4" aria-hidden /> : <Menu className="size-4" aria-hidden />}
          </button>
          {globalSearchEnabled ? (
            <button
              type="button"
              onClick={() => setCommandOpen(true)}
              data-testid="command-palette-trigger"
              aria-label="打开命令面板（Ctrl+K）"
              className="flex h-8 w-56 items-center gap-2 rounded-[var(--radius-sm)] border border-[var(--border)] px-2.5 text-[13px] text-[var(--faint)] transition-colors hover:border-[var(--border-strong)] hover:text-[var(--muted)]"
            >
              <Search className="size-3.5" aria-hidden />
              <span className="flex-1 text-left">搜索或跳转…</span>
              <kbd className="rounded border border-[var(--border)] px-1 text-[10px]">Ctrl K</kbd>
            </button>
          ) : null}
          {/* 站内通知（P3）：未读角标 + 下拉列表 */}
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <button
                type="button"
                data-testid="notifications-trigger"
                aria-label={unreadCount > 0 ? `通知（${unreadCount} 条未读）` : '通知'}
                title="通知"
                className="relative flex size-8 flex-none items-center justify-center rounded-[var(--radius-sm)] text-[var(--muted)] transition-colors hover:bg-[var(--hover-bg)] hover:text-[var(--foreground)]"
              >
                <Bell className="size-4" aria-hidden />
                {unreadCount > 0 ? (
                  <span className="absolute right-0.5 top-0.5 flex h-4 min-w-4 items-center justify-center rounded-full bg-[var(--destructive)] px-1 text-[9px] font-semibold leading-none text-white">
                    {unreadCount > 99 ? '99+' : unreadCount}
                  </span>
                ) : null}
              </button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end" className="w-80 p-0">
              <div className="flex items-center justify-between border-b border-[var(--border)] px-3 py-2">
                <span className="text-sm font-semibold">通知</span>
                {unreadCount > 0 ? (
                  <button
                    type="button"
                    className="text-xs text-[var(--accent-text)] hover:underline disabled:opacity-50"
                    disabled={markAllNotificationsRead.isPending}
                    onClick={() => markAllNotificationsRead.mutate()}
                  >
                    全部已读
                  </button>
                ) : null}
              </div>
              <div className="max-h-80 overflow-y-auto">
                {(notifications.data?.items ?? []).length === 0 ? (
                  <p className="px-3 py-8 text-center text-sm text-[var(--faint)]">暂无通知</p>
                ) : (
                  (notifications.data?.items ?? []).map((n) => (
                    <DropdownMenuItem
                      key={n.id}
                      className="items-start gap-2 rounded-none border-b border-[var(--border)] px-3 py-2"
                      onSelect={() => handleNotification(n)}
                    >
                      <span
                        className={
                          'mt-1.5 size-1.5 shrink-0 rounded-full ' +
                          (n.read ? 'bg-transparent' : 'bg-[var(--accent)]')
                        }
                        aria-hidden
                      />
                      <span className="min-w-0 flex-1">
                        <span className="flex items-center justify-between gap-2">
                          <span className="truncate text-sm font-medium">{n.title}</span>
                          <span className="shrink-0 text-[10px] text-[var(--faint)]">
                            {fromNow(n.created_at) || ''}
                          </span>
                        </span>
                        {n.body ? (
                          <span className="mt-0.5 line-clamp-2 block text-xs text-[var(--muted)]">
                            {n.body}
                          </span>
                        ) : null}
                      </span>
                    </DropdownMenuItem>
                  ))
                )}
              </div>
            </DropdownMenuContent>
          </DropdownMenu>
          {showCreateMenu ? (
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <button
                  type="button"
                  data-testid="global-create"
                  aria-label="新建"
                  title="新建"
                  className="flex size-8 flex-none items-center justify-center rounded-[var(--radius-sm)] text-[var(--muted)] transition-colors hover:bg-[var(--hover-bg)] hover:text-[var(--foreground)]"
                >
                  <Plus className="size-4" aria-hidden />
                </button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="start" className="w-48">
                {role === 2 ? (
                  <>
                    <DropdownMenuItem onSelect={() => navigate('/kbs?new=1')}>
                      <FolderPlus aria-hidden />
                      新建知识库
                    </DropdownMenuItem>
                    <DropdownMenuItem onSelect={() => navigate('/platform/invitations')}>
                      <UserPlus aria-hidden />
                      邀请成员
                    </DropdownMenuItem>
                  </>
                ) : null}
                {editableKb ? (
                  <DropdownMenuItem onSelect={() => navigate(`/kbs/${editableKb.id}?wizard=1`)}>
                    <Upload aria-hidden />
                    接入知识源
                  </DropdownMenuItem>
                ) : null}
              </DropdownMenuContent>
            </DropdownMenu>
          ) : null}
          {breadcrumbs && (
            <Breadcrumb>
              <BreadcrumbList>
                {breadcrumbs.map((crumb, i) => {
                  const last = i === breadcrumbs.length - 1;
                  return (
                    <Fragment key={crumb.label}>
                      <BreadcrumbItem>
                        {last ? (
                          <BreadcrumbPage>{crumb.label}</BreadcrumbPage>
                        ) : (
                          <NavLink
                            to={crumb.to ?? '#'}
                            className="transition-colors hover:text-[var(--foreground)] hover:underline"
                          >
                            {crumb.label}
                          </NavLink>
                        )}
                      </BreadcrumbItem>
                      {!last && <BreadcrumbSeparator />}
                    </Fragment>
                  );
                })}
              </BreadcrumbList>
            </Breadcrumb>
          )}
        </header>
        <main className="min-w-0 flex-1 overflow-auto">
          <Outlet />
        </main>
      </div>
    </div>
  );
}

export function AppShell() {
  return (
    <DensityProvider>
      <ShellInner />
    </DensityProvider>
  );
}
