/**
 * 登录后统一壳（v3 现代工作台，设计文档 §4.2）：
 * - 侧栏与知识库/详情/问答四页同构：品牌字标 / 导航 / 📌置顶分组 / 项目折叠分组 / 用户卡。
 * - 项目 = 知识库：每组可折叠，会话挂组下；行 hover 直出 📌 置顶 / 🗑 删除；项目行 hover 出
 *   📌 置顶项目 / ⊕ 新建对话。置顶为 UI 态（lib/pinned，接口暂无端点）。
 * - 顶栏：模式感知面包屑（问答空态=「问答」，阅读态=「库 › 会话标题」）+ 搜索 + 通知 + 新建 + 头像。
 * - 管理路由（/backoffice、/platform）沿用既有分组导航，仅换激活项。
 * - 移动端（<lg）侧栏隐藏，导航经命令面板（Ctrl K）。
 */

import { Fragment, useEffect, useMemo, useState } from 'react';
import { Link, NavLink, Outlet, useLocation, useNavigate } from 'react-router-dom';
import {
  ArrowLeft,
  Bell,
  Bird,
  ChevronDown,
  FolderPlus,
  KeyRound,
  LibraryBig,
  LogOut,
  MessageCircle,
  Pin,
  Plus,
  Search,
  Trash2,
  Upload,
  UserPlus,
  UserRound,
  Bot,
} from 'lucide-react';
import { useQueryClient } from '@tanstack/react-query';
import { useMutation } from '@tanstack/react-query';
import { toast } from 'sonner';
import { useUiStore } from '@/stores/ui-store';
import { useAuth } from '@/hooks/use-auth';
import { useKbsList } from '@/hooks/use-kbs';
import { useConversations, type ConversationItem } from '@/hooks/use-chat';
import { adminRoleOf, isLoggedIn } from '@/lib/auth';
import { clearAvatarCache } from '@/lib/avatar';
import { clearKbIconCache } from '@/lib/kb-icon';
import { displayNameOf } from '@/lib/display';
import { fromNow } from '@/lib/time';
import { isConvPinned, isKbPinned, toggleConvPinned, toggleKbPinned } from '@/lib/pinned';
import { api } from '@/api/client';
import { qk } from '@/lib/queryKeys';
import {
  useMarkAllNotificationsRead,
  useMarkNotificationRead,
  useNotifications,
} from '@/hooks/use-notifications';
import { useFeatureFlag } from '@/hooks/use-feature-flags';
import type { components } from '@/api/schema';
import { UserAvatar } from '@/components/shared/user-avatar';
import { KbAvatar } from '@/components/shared/kb-avatar';
import { ConfirmDialog } from '@/components/shared/confirm-dialog';
import { useTheme, THEME_PREFERENCES } from '@/components/theme/theme-provider';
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
import { adminNavGroups, ADMIN_LABELS } from './admin-shell';
import { cn } from '@/lib/utils';

type KBItem = components['schemas']['service.KBItem'];
type NotificationItem = components['schemas']['service.NotificationItem'];

/** 侧栏项目分组最多展示数（更多走 /kbs）。 */
const SIDEBAR_KB_LIMIT = 6;

const SIDE_ITEM =
  'flex h-9 items-center gap-2.5 rounded-lg px-2.5 text-[13px] no-underline transition-colors';
const SIDE_ITEM_ON = 'bg-[var(--primary-soft)] font-semibold text-[var(--accent-text)]';
const GROUP_SUMMARY =
  'group/sum flex h-[34px] list-none items-center gap-2 rounded-lg px-2 text-xs font-semibold text-[var(--muted)] cursor-pointer select-none transition-colors hover:bg-[var(--surface-2)] hover:text-[var(--foreground)] [&::-webkit-details-marker]:hidden';
const GROUP_ACTS_BTN =
  'flex size-6 items-center justify-center rounded-md text-[var(--muted)] transition-colors hover:bg-[var(--primary-soft)] hover:text-[var(--accent-text)]';
const CONV_ROW =
  'group/row ml-2 flex h-9 items-center gap-2 rounded-lg py-0 pl-3 pr-2 text-[13px] no-underline text-[var(--muted)] transition-colors hover:bg-[var(--surface-2)] hover:text-[var(--foreground)]';
const CONV_ROW_ON =
  'bg-[var(--primary-soft)] font-semibold text-[var(--accent-text)] hover:bg-[var(--primary-soft)] hover:text-[var(--accent-text)]';
const ROW_ACT_BTN =
  'flex size-6 items-center justify-center rounded-md text-[var(--muted)] transition-colors hover:bg-[var(--primary-soft)] hover:text-[var(--accent-text)]';
const ROW_DEL_BTN =
  'flex size-6 items-center justify-center rounded-md text-[var(--muted)] transition-colors hover:bg-[var(--destructive-soft)] hover:text-[var(--destructive)]';

/** 单条会话行：标题 + 相对时间；hover 直出 📌 / 🗑。 */
function ConvRow({
  title,
  time,
  to,
  active,
  pinned,
  onPin,
  onDelete,
}: {
  title: string;
  time: string;
  to: string;
  active?: boolean;
  pinned?: boolean;
  onPin: () => void;
  onDelete: () => void;
}) {
  return (
    <NavLink to={to} className={cn(CONV_ROW, active && CONV_ROW_ON)}>
      <span className="min-w-0 flex-1 truncate" title={title}>
        {title}
      </span>
      <span className="shrink-0 text-[11px] tabular-nums text-[var(--faint)] group-hover/row:hidden">
        {time}
      </span>
      <span className="hidden shrink-0 items-center gap-0.5 group-hover/row:flex">
        <button
          type="button"
          className={ROW_ACT_BTN}
          data-act="pin"
          title={pinned ? '取消置顶' : '置顶'}
          aria-label={pinned ? '取消置顶' : '置顶'}
          onClick={(e) => {
            e.preventDefault();
            e.stopPropagation();
            onPin();
          }}
        >
          <Pin className={cn('size-3.5', pinned && 'text-[var(--wood)]')} aria-hidden="true" />
        </button>
        <button
          type="button"
          className={ROW_DEL_BTN}
          data-act="del"
          title="删除"
          aria-label="删除"
          onClick={(e) => {
            e.preventDefault();
            e.stopPropagation();
            onDelete();
          }}
        >
          <Trash2 className="size-3.5" aria-hidden="true" />
        </button>
      </span>
    </NavLink>
  );
}

interface PinnedEntry {
  cId: number;
  kbId: number;
  title: string;
  time: string;
}

/** 📌置顶分组：跨项目的置顶会话（lib/pinned × 各库会话缓存）。 */
function PinnedGroup({
  entries,
  activeCId,
  onUnpin,
  onDelete,
}: {
  entries: PinnedEntry[];
  activeCId: number | null;
  onUnpin: (cId: number) => void;
  onDelete: (e: PinnedEntry) => void;
}) {
  return (
    <details className="kb-group" open>
      <summary className={GROUP_SUMMARY}>
        <Pin className="size-3.5 shrink-0 text-[var(--faint)]" aria-hidden="true" />
        <span>置顶</span>
        <span className="ml-auto text-[11px] font-normal tabular-nums text-[var(--faint)]">
          {entries.length}
        </span>
        <ChevronDown className="size-3.5 shrink-0 rotate-0 text-[var(--faint)] transition-transform [[open]>&]:rotate-180" aria-hidden="true" />
      </summary>
      <div className="mt-1 space-y-0.5">
        {entries.length === 0 ? (
          <p className="px-3 pb-2 pt-1 text-[11.5px] text-[var(--faint)]">暂无置顶会话</p>
        ) : (
          entries.map((en) => (
            <ConvRow
              key={en.cId}
              title={en.title}
              time={fromNow(en.time) || ''}
              to={`/chat/${en.cId}`}
              active={en.cId === activeCId}
              pinned
              onPin={() => onUnpin(en.cId)}
              onDelete={() => onDelete(en)}
            />
          ))
        )}
      </div>
    </details>
  );
}

/** 项目分组（单个知识库）：可折叠；行 hover 操作；⊕ 新建对话。 */
function KbSidebarGroup({
  kb,
  activeCId,
  defaultOpen,
  onNewConversation,
  onPinConversation,
  onDeleteConversation,
  creating,
}: {
  kb: KBItem;
  activeCId: number | null;
  defaultOpen: boolean;
  onNewConversation: () => void;
  onPinConversation: (c: ConversationItem) => void;
  onDeleteConversation: (c: ConversationItem) => void;
  creating: boolean;
}) {
  const conversations = useConversations(kb.id ?? 0);
  const items = conversations.data ?? [];
  const pinned = isKbPinned(kb.id);
  const [open, setOpen] = useState(defaultOpen);

  return (
    <details
      className="kb-group"
      open={open}
      onToggle={(e) => setOpen((e.currentTarget as HTMLDetailsElement).open)}
    >
      <summary className={GROUP_SUMMARY} title={kb.name ?? ''}>
        <KbAvatar kbId={kb.id} name={kb.name} icon={kb.icon} size={16} className="rounded-[4px]" />
        <span className="min-w-0 flex-1 truncate">{kb.name}</span>
        {pinned ? <Pin className="size-3 shrink-0 text-[var(--wood)]" aria-hidden="true" /> : null}
        <span className="hidden items-center gap-0.5 group-hover/sum:flex">
          <button
            type="button"
            className={GROUP_ACTS_BTN}
            data-act="pin-group"
            title={pinned ? '取消置顶项目' : '置顶项目'}
            aria-label={pinned ? '取消置顶项目' : '置顶项目'}
            onClick={(e) => {
              e.preventDefault();
              e.stopPropagation();
              toggleKbPinned(kb.id ?? 0);
            }}
          >
            <Pin className="size-3.5" aria-hidden="true" />
          </button>
          <button
            type="button"
            className={GROUP_ACTS_BTN}
            data-act="new"
            title="新建对话"
            aria-label="新建对话"
            disabled={creating || (kb.my_role !== 'owner' && kb.my_role !== 'editor')}
            onClick={(e) => {
              e.preventDefault();
              e.stopPropagation();
              onNewConversation();
            }}
          >
            <Plus className="size-3.5" aria-hidden="true" />
          </button>
        </span>
        <span className="ml-auto text-[11px] font-normal tabular-nums text-[var(--faint)] group-hover/sum:hidden">
          {conversations.isPending ? '…' : items.length}
        </span>
        <ChevronDown
          className={cn(
            'size-3.5 shrink-0 text-[var(--faint)] transition-transform',
            open && 'rotate-180',
          )}
          aria-hidden="true"
        />
      </summary>
      <div className="mt-1 space-y-0.5">
        {conversations.isPending ? (
          <p className="px-3 pb-2 pt-1 text-[11.5px] text-[var(--faint)]">加载中…</p>
        ) : items.length === 0 ? (
          <p className="px-3 pb-2 pt-1 text-[11.5px] text-[var(--faint)]">暂无会话</p>
        ) : (
          items.map((c) => {
            const pinnedConv = isConvPinned(c.id);
            return (
              <ConvRow
                key={c.id}
                title={c.title || '未命名对话'}
                time={fromNow(c.updated_at) || ''}
                to={`/chat/${c.id}`}
                active={c.id === activeCId}
                pinned={pinnedConv}
                onPin={() => onPinConversation(c)}
                onDelete={() => onDeleteConversation(c)}
              />
            );
          })
        )}
      </div>
    </details>
  );
}

/** 用户卡（侧栏底部）：头像 + 名称/角色 → 下拉（资料/Token/模型/改密/外观/退出）。 */
function SideUser() {
  const { user, logout } = useAuth();
  const navigate = useNavigate();
  const displayName = displayNameOf(user);
  const role = adminRoleOf(user);
  const roleName =
    role === 1 ? '后台管理员' : role === 2 ? '平台管理员' : role === 3 ? '运维员工（只读）' : '普通用户';
  const modelSelectionEnabled = useFeatureFlag('model_selection');
  const { theme, setTheme } = useTheme();
  const { density, setDensity } = useDensity();

  const handleLogout = () => {
    clearAvatarCache();
    clearKbIconCache();
    logout();
    toast.success('已退出登录');
    navigate('/login', { replace: true });
  };

  const segBtn = (active: boolean) =>
    cn(
      'h-7 rounded-lg px-2 text-xs transition-colors',
      active
        ? 'bg-[var(--accent-action)] font-medium text-[var(--on-accent)]'
        : 'text-[var(--muted)] hover:bg-[var(--surface-2)] hover:text-[var(--foreground)]',
    );

  return (
    <div className="shrink-0 p-2">
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <button
            type="button"
            data-testid="user-menu-trigger"
            aria-label="用户菜单"
            className="flex w-full items-center gap-2.5 rounded-[10px] p-2 text-left transition-colors hover:bg-[var(--surface-2)]"
          >
            <UserAvatar userId={user?.user_id} name={displayName} size={30} />
            <span className="min-w-0 flex-1 leading-tight">
              <span className="block truncate text-[13px] font-semibold">{displayName}</span>
              <span className="block text-[11px] text-[var(--faint)]">{roleName}</span>
            </span>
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
          <div className="space-y-2 px-2 pb-2">
            <div className="flex items-center gap-1">
              <span className="w-8 shrink-0 text-xs text-[var(--faint)]">明暗</span>
              {THEME_PREFERENCES.map((p) => (
                <button
                  key={p}
                  type="button"
                  className={segBtn(theme === p)}
                  aria-pressed={theme === p}
                  onClick={() => setTheme(p)}
                >
                  {p === 'system' ? '跟随系统' : p === 'light' ? '浅色' : '深色'}
                </button>
              ))}
            </div>
            <div className="flex items-center gap-1">
              <span className="w-8 shrink-0 text-xs text-[var(--faint)]">密度</span>
              {DENSITIES.map((d) => (
                <button
                  key={d}
                  type="button"
                  className={segBtn(density === d)}
                  aria-pressed={density === d}
                  onClick={() => setDensity(d)}
                >
                  {densityLabel(d)}
                </button>
              ))}
            </div>
          </div>
          <DropdownMenuSeparator />
          <DropdownMenuItem variant="destructive" onSelect={handleLogout}>
            <LogOut aria-hidden />
            退出登录
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
    </div>
  );
}

/** 顶栏通知下拉。 */
function NotificationBell() {
  const navigate = useNavigate();
  const notifications = useNotifications(isLoggedIn());
  const markNotificationRead = useMarkNotificationRead();
  const markAllNotificationsRead = useMarkAllNotificationsRead();
  const unreadCount = notifications.data?.unread_count ?? 0;
  const handleNotification = (n: NotificationItem) => {
    if (!n.read && typeof n.id === 'number') markNotificationRead.mutate(n.id);
    if (n.link) navigate(n.link);
  };

  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <button
          type="button"
          data-testid="notifications-trigger"
          aria-label={unreadCount > 0 ? `通知（${unreadCount} 条未读）` : '通知'}
          className="relative flex size-8 flex-none items-center justify-center rounded-lg text-[var(--muted)] transition-colors hover:bg-[var(--surface-2)] hover:text-[var(--foreground)]"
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
                    (n.read ? 'bg-transparent' : 'bg-[var(--wood)]')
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
  );
}

/** 读取会话标题/库信息（从 react-query 缓存，不发起额外请求）。 */
function useConversationCrumb(cId: number | null, pathname: string) {
  const qc = useQueryClient();
  const kbs = useKbsList(isLoggedIn());
  const [info, setInfo] = useState<{ kbId: number; kbName: string; title: string } | null>(null);

  useEffect(() => {
    if (cId === null) {
      setInfo(null);
      return;
    }
    const detail = qc.getQueryData<{ kb_id?: number; title?: string }>(qk.conversations.detail(cId));
    let kbId = detail?.kb_id ?? 0;
    let title = detail?.title ?? '';
    // detail 未就绪时从各库会话缓存反查
    for (const kb of kbs.data ?? []) {
      const list = qc.getQueryData<ConversationItem[]>(qk.kbs.conversations(kb.id ?? 0));
      const hit = list?.find((c) => c.id === cId);
      if (hit) {
        kbId = kb.id ?? 0;
        title = hit.title || '未命名对话';
        break;
      }
    }
    const kbName = (kbs.data ?? []).find((k) => k.id === kbId)?.name ?? '';
    setInfo(kbId > 0 ? { kbId, kbName, title: title || '对话' } : null);
  }, [cId, pathname, kbs.data, qc]);

  return info;
}

function ShellInner() {
  const { user } = useAuth();
  const navigate = useNavigate();
  const { pathname } = useLocation();
  const setCommandOpen = useUiStore((s) => s.setCommandOpen);
  const qc = useQueryClient();
  const globalSearchEnabled = useFeatureFlag('global_search');
  const kbs = useKbsList(isLoggedIn());
  const role = adminRoleOf(user);
  const isAdminRoute =
    pathname.startsWith('/backoffice') || pathname.startsWith('/platform') || pathname.startsWith('/admin');

  // 会话路由参数
  const chatMatch = /^\/chat\/(\d+)/.exec(pathname);
  const activeCId = chatMatch ? Number(chatMatch[1]) : null;
  const crumb = useConversationCrumb(activeCId, pathname);
  const isOnChat = pathname === '/' || pathname.startsWith('/chat');

  // 会话删除（侧栏 🗑）：带二次确认
  const [pendingDelete, setPendingDelete] = useState<{ cId: number; kbId: number; title: string } | null>(null);
  const deleteConv = useMutation({
    mutationFn: async ({ cId }: { cId: number; kbId: number }) => {
      const { response } = await api.DELETE('/api/v1/conversations/{c}', {
        params: { path: { c: cId } },
      });
      if (!response.ok) throw new Error('删除会话失败');
    },
    onSuccess: (_d, vars) => {
      toast.success('对话已删除');
      void qc.invalidateQueries({ queryKey: qk.kbs.conversations(vars.kbId) });
      if (activeCId === vars.cId) navigate('/chat', { replace: true });
    },
    onError: (e) => toast.error(e instanceof Error ? e.message : '删除失败，请稍后重试'),
  });

  // 会话置顶（UI 态）：写 localStorage 后以 bump 触发重排
  const [pinBump, setPinBump] = useState(0);
  const togglePin = (cId: number) => {
    toggleConvPinned(cId);
    setPinBump((n) => n + 1);
  };

  // 项目（知识库）排序：置顶在前，其余保持服务端顺序
  const sortedKbs = useMemo(() => {
    void pinBump;
    void pathname;
    const all = kbs.data ?? [];
    const pinIds = new Set(
      all.filter((k) => isKbPinned(k.id)).map((k) => k.id ?? 0),
    );
    return [...all.filter((k) => pinIds.has(k.id ?? 0)), ...all.filter((k) => !pinIds.has(k.id ?? 0))];
  }, [kbs.data, pinBump, pathname]);

  const sidebarKbs = sortedKbs.slice(0, SIDEBAR_KB_LIMIT);

  // 置顶会话条目：从各库会话缓存收集
  const pinnedEntries = useMemo(() => {
    void pinBump;
    void pathname;
    const out: PinnedEntry[] = [];
    for (const kb of kbs.data ?? []) {
      const list = qc.getQueryData<ConversationItem[]>(qk.kbs.conversations(kb.id ?? 0)) ?? [];
      for (const c of list) {
        if (c.id !== undefined && isConvPinned(c.id)) {
          out.push({ cId: c.id, kbId: kb.id ?? 0, title: c.title || '未命名对话', time: c.updated_at ?? '' });
        }
      }
    }
    return out;
  }, [kbs.data, qc, pinBump, pathname]);

  // 新建会话：分流到各分组组件（此处聚合 create 状态提示）
  const createConv = useMutation({
    mutationFn: async (kbId: number) => {
      const { data, response } = await api.POST('/api/v1/kbs/{kb}/conversations', {
        params: { path: { kb: kbId } },
      });
      if (!response.ok || !data) throw new Error('新建会话失败');
      return data;
    },
    onSuccess: (item, kbId) => {
      void qc.invalidateQueries({ queryKey: qk.kbs.conversations(kbId) });
      navigate(`/chat/${item.id}`);
    },
    onError: (e) => toast.error(e instanceof Error ? e.message : '新建会话失败，请稍后重试'),
  });

  // 全局新建入口（可建库角色）
  const editableKb = useMemo(() => {
    const all = kbs.data ?? [];
    if (role === 1 || role === 3) return null;
    if (role === 2) return all[0] ?? null;
    return all.find((kb) => kb.my_role === 'owner' || kb.my_role === 'editor') ?? null;
  }, [kbs.data, role]);
  const showCreateMenu = role === 2 || editableKb !== null;

  // 面包屑
  const crumbKbName =
    pathname.startsWith('/kbs/') && !pathname.includes('/documents/') && !pathname.includes('/search')
      ? (kbs.data ?? []).find((k) => `/kbs/${k.id}` === pathname)?.name ?? ''
      : '';
  let crumbView: { label: string; to?: string }[] = [];
  if (isOnChat) {
    crumbView =
      activeCId && crumb
        ? [
            { label: crumb.kbName || '知识库', to: `/kbs/${crumb.kbId}` },
            { label: crumb.title },
          ]
        : [{ label: '问答' }];
  } else if (pathname === '/kbs') {
    crumbView = [{ label: '知识库' }];
  } else if (/^\/kbs\/\d+\/documents\/\d+/.test(pathname)) {
    crumbView = [{ label: '知识库', to: '/kbs' }, { label: crumbKbName || '知识库详情', to: pathname.replace(/\/documents\/\d+$/, '') }, { label: '文档' }];
  } else if (/^\/kbs\/\d+\/search$/.test(pathname)) {
    crumbView = [{ label: '知识库', to: '/kbs' }, { label: crumbKbName || '知识库详情', to: pathname.replace(/\/search$/, '') }, { label: '检索' }];
  } else if (/^\/kbs\/\d+$/.test(pathname)) {
    crumbView = [{ label: '知识库', to: '/kbs' }, { label: crumbKbName || '知识库详情' }];
  } else if (pathname.startsWith('/settings/')) {
    const map: Record<string, string> = {
      '/settings/profile': '个人资料',
      '/settings/tokens': 'API Token',
      '/settings/models': '我的模型',
    };
    crumbView = [{ label: map[pathname] ?? '设置' }];
  } else if (isAdminRoute) {
    const label = ADMIN_LABELS[pathname];
    crumbView =
      pathname === '/backoffice' || pathname === '/platform'
        ? [{ label: pathname === '/backoffice' ? '后台管理' : '平台管理' }]
        : [
            {
              label: pathname.startsWith('/backoffice') ? '后台管理' : '平台管理',
              to: pathname.startsWith('/backoffice') ? '/backoffice' : '/platform',
            },
            ...(label ? [{ label }] : []),
          ];
  } else if (pathname === '/change-password') {
    crumbView = [{ label: '修改密码' }];
  } else if (pathname === '/login' || pathname === '/register' || pathname === '/setup') {
    crumbView = [];
  } else {
    crumbView = [];
  }

  return (
    <div className="flex h-screen bg-[var(--background)] text-[var(--foreground)]">
      {/* ---------- 侧栏（<lg 隐藏，导航走命令面板） ---------- */}
      <aside
        data-testid="sidebar"
        className="sticky top-0 hidden h-screen w-[240px] shrink-0 flex-col overflow-y-auto bg-[var(--background)] lg:flex"
      >
        <div className="flex h-14 shrink-0 items-center gap-2.5 px-4">
          <span
            className="flex size-7 shrink-0 items-center justify-center rounded-lg bg-[var(--accent-action)] text-[var(--on-accent)]"
            aria-hidden
          >
            <Bird className="size-4" />
          </span>
          <span className="text-[15px] font-bold">啄木鸟</span>
        </div>

        {isAdminRoute ? (
          <nav className="px-3 pb-2">
            <NavLink to="/kbs" className={cn(SIDE_ITEM, 'mb-2 text-[var(--muted)] hover:bg-[var(--surface-2)] hover:text-[var(--foreground)]')}>
              <ArrowLeft className="size-4 shrink-0" aria-hidden="true" />
              返回知识库
            </NavLink>
            {adminNavGroups(role === 1 ? 'sysadmin' : role === 2 ? 'tenant_admin' : role === 3 ? 'ops_viewer' : null).map(
              (group) => (
                <div key={group.label} className="mb-2">
                  <p className="px-2.5 pb-1 pt-3 text-[11px] font-semibold tracking-wide text-[var(--faint)]">
                    {group.label}
                  </p>
                  {group.items.map((item) => (
                    <NavLink
                      key={item.to}
                      to={item.to}
                      end={item.end}
                      className={({ isActive }) => cn(SIDE_ITEM, isActive ? SIDE_ITEM_ON : 'text-[var(--muted)] hover:bg-[var(--surface-2)] hover:text-[var(--foreground)]')}
                    >
                      <item.icon className="size-4 shrink-0" aria-hidden="true" />
                      {item.label}
                    </NavLink>
                  ))}
                </div>
              ),
            )}
          </nav>
        ) : (
          <nav className="px-3 pb-2">
            <NavLink
              to="/"
              end
              className={({ isActive }) => cn(SIDE_ITEM, isActive ? SIDE_ITEM_ON : 'text-[var(--muted)] hover:bg-[var(--surface-2)] hover:text-[var(--foreground)]')}
            >
              <MessageCircle className="size-4 shrink-0" aria-hidden="true" />
              问答
            </NavLink>
            <NavLink
              to="/kbs"
              className={({ isActive }) => cn(SIDE_ITEM, isActive ? SIDE_ITEM_ON : 'text-[var(--muted)] hover:bg-[var(--surface-2)] hover:text-[var(--foreground)]')}
            >
              <LibraryBig className="size-4 shrink-0" aria-hidden="true" />
              知识库
            </NavLink>
          </nav>
        )}

        {!isAdminRoute ? (
          <div className="min-h-0 flex-1 overflow-y-auto px-3 pb-2">
            <PinnedGroup
              entries={pinnedEntries}
              activeCId={activeCId}
              onUnpin={togglePin}
              onDelete={setPendingDelete}
            />
            <p className="mt-3 flex items-center justify-between px-2 pb-1 text-[11px] font-semibold tracking-wide text-[var(--faint)]">
              项目
              <Link to="/kbs" className="font-normal normal-case text-[var(--faint)] hover:text-[var(--accent-text)]">
                全部 {kbs.data?.length ?? 0} →
              </Link>
            </p>
            {kbs.isPending ? (
              <p className="px-3 py-2 text-xs text-[var(--faint)]">加载中…</p>
            ) : sidebarKbs.length === 0 ? (
              <p className="px-3 py-2 text-xs text-[var(--faint)]">还没有知识库</p>
            ) : (
              sidebarKbs.map((kb, i) => (
                <KbSidebarGroup
                  key={kb.id}
                  kb={kb}
                  activeCId={activeCId}
                  defaultOpen={i === 0}
                  creating={createConv.isPending}
                  onNewConversation={() => createConv.mutate(kb.id ?? 0)}
                  onPinConversation={(c) => togglePin(c.id ?? 0)}
                  onDeleteConversation={(c) =>
                    setPendingDelete({ cId: c.id ?? 0, kbId: kb.id ?? 0, title: c.title || '未命名对话' })
                  }
                />
              ))
            )}
          </div>
        ) : (
          <div className="min-h-0 flex-1" />
        )}

        <SideUser />
      </aside>

      {/* ---------- 右列：顶栏 + 内容 ---------- */}
      <div className="flex min-w-0 flex-1 flex-col">
        <header className="flex h-14 shrink-0 items-center gap-3 px-6">
          {crumbView.length > 0 ? (
            <nav className="flex min-w-0 items-center gap-1.5 text-[13px] text-[var(--faint)]" aria-label="面包屑">
              {crumbView.map((c, i) => {
                const last = i === crumbView.length - 1;
                return (
                  <Fragment key={`${c.label}-${i}`}>
                    {last ? (
                      <span className="truncate font-semibold text-[var(--foreground)]">{c.label}</span>
                    ) : c.to ? (
                      <Link to={c.to} className="shrink-0 hover:text-[var(--foreground)] hover:underline">
                        {c.label}
                      </Link>
                    ) : (
                      <span className="shrink-0">{c.label}</span>
                    )}
                    {!last ? (
                      <span className="shrink-0 text-[var(--border-strong)]" aria-hidden>
                        /
                      </span>
                    ) : null}
                  </Fragment>
                );
              })}
            </nav>
          ) : (
            <div className="flex-1" />
          )}
          {globalSearchEnabled ? (
            <button
              type="button"
              onClick={() => setCommandOpen(true)}
              data-testid="command-palette-trigger"
              aria-label="打开命令面板（Ctrl+K）"
              className="ml-auto flex h-8 w-56 items-center gap-2 rounded-lg border border-[var(--border)] px-2.5 text-[13px] text-[var(--faint)] transition-colors hover:border-[var(--border-strong)] hover:text-[var(--muted)]"
            >
              <Search className="size-3.5" aria-hidden />
              <span className="flex-1 whitespace-nowrap text-left">搜索或跳转…</span>
              <kbd className="rounded border border-[var(--border)] px-1 font-mono text-[10px]">Ctrl K</kbd>
            </button>
          ) : (
            <div className="ml-auto" />
          )}
          <div className="flex items-center gap-1">
            <NotificationBell />
            {showCreateMenu ? (
              <DropdownMenu>
                <DropdownMenuTrigger asChild>
                  <button
                    type="button"
                    data-testid="global-create"
                    aria-label="新建"
                    className="flex size-8 flex-none items-center justify-center rounded-lg text-[var(--muted)] transition-colors hover:bg-[var(--surface-2)] hover:text-[var(--foreground)]"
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
          </div>
        </header>
        <main className="min-w-0 flex-1 overflow-auto">
          <Outlet />
        </main>
      </div>

      <ConfirmDialog
        open={pendingDelete !== null}
        onOpenChange={(open) => {
          if (!open) setPendingDelete(null);
        }}
        title="删除对话"
        description={`将删除对话「${pendingDelete?.title ?? ''}」及其全部消息与反馈记录，不可恢复。`}
        confirmLabel="删除"
        busy={deleteConv.isPending}
        onConfirm={() => {
          if (!pendingDelete) return;
          deleteConv.mutate({ cId: pendingDelete.cId, kbId: pendingDelete.kbId });
          setPendingDelete(null);
        }}
      />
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
