/**
 * 认证信息存取（localStorage，架构 §4.1）。
 * - token 与用户信息分开两个 key；刷新页面直接读 localStorage 恢复登录态，
 *   不额外调 /me 类接口校验——首次 401 时由 client 全局兜底踢出。
 * - 全局事件总线：client 中间件在 401 / AUTH_007 时广播，路由层统一导航。
 */

export type AdminRole = 0 | 1 | 2 | 3;

export interface AuthUser {
  user_id: number;
  username: string;
  is_admin: boolean;
  /** 管理员角色：0=普通用户 1=后台管理员 2=平台管理员 3=运维员工（只读）。旧会话缺失按 is_admin 推导。 */
  role?: AdminRole;
  must_change_password: boolean;
  /** 昵称（可选）：旧版本登录时没有该字段，读取时不能当必填校验，否则老会话会被判为未登录。 */
  display_name?: string;
}

/** 有效管理员角色（兼容旧 localStorage：is_admin=true 且无 role → 后台管理员）。 */
export function adminRoleOf(user: AuthUser | null | undefined): AdminRole {
  if (!user) return 0;
  if (user.role === 1 || user.role === 2 || user.role === 3) return user.role;
  return user.is_admin ? 1 : 0;
}

export function isAdminUser(user: AuthUser | null | undefined): boolean {
  return adminRoleOf(user) !== 0;
}

export function isSysAdmin(user: AuthUser | null | undefined): boolean {
  return adminRoleOf(user) === 1;
}

export function isTenantAdmin(user: AuthUser | null | undefined): boolean {
  return adminRoleOf(user) === 2;
}

/** 运维员工：可进入后台只读查看，不可执行写操作。 */
export function isOpsViewer(user: AuthUser | null | undefined): boolean {
  return adminRoleOf(user) === 3;
}

/** 可进入后台（后台管理员或运维员工只读）。 */
export function isBackofficeUser(user: AuthUser | null | undefined): boolean {
  const role = adminRoleOf(user);
  return role === 1 || role === 3;
}

const TOKEN_KEY = 'wp-token';
const USER_KEY = 'wp-user';

/** 全局认证事件：401 → 'logout'（清 token 跳登录带 redirect）；403 AUTH_007 → 'change-password' */
export type AuthEvent = 'logout' | 'change-password';

type AuthListener = () => void;
type AuthEventListener = (event: AuthEvent) => void;

const listeners = new Set<AuthListener>();
const eventListeners = new Set<AuthEventListener>();

function safeGet(key: string): string | null {
  try {
    return localStorage.getItem(key);
  } catch {
    return null;
  }
}

function safeSet(key: string, value: string): void {
  try {
    localStorage.setItem(key, value);
  } catch {
    /* 隐私模式静默失败 */
  }
}

function safeRemove(key: string): void {
  try {
    localStorage.removeItem(key);
  } catch {
    /* 静默失败 */
  }
}

function notify(): void {
  for (const fn of listeners) fn();
}

export function getToken(): string | null {
  return safeGet(TOKEN_KEY);
}

export function getAuthUser(): AuthUser | null {
  const raw = safeGet(USER_KEY);
  if (!raw) return null;
  try {
    const parsed = JSON.parse(raw) as Partial<AuthUser>;
    if (
      typeof parsed.user_id === 'number' &&
      typeof parsed.username === 'string' &&
      typeof parsed.is_admin === 'boolean' &&
      typeof parsed.must_change_password === 'boolean'
    ) {
      return {
        user_id: parsed.user_id,
        username: parsed.username,
        is_admin: parsed.is_admin,
        role:
          parsed.role === 1 || parsed.role === 2 || parsed.role === 3
            ? parsed.role
            : parsed.is_admin
              ? 1
              : 0,
        must_change_password: parsed.must_change_password,
        // 昵称是可选的：缺失/非字符串一律按未设置处理（不能因为它导致登录态失效）
        display_name: typeof parsed.display_name === 'string' ? parsed.display_name : undefined,
      };
    }
    return null;
  } catch {
    return null;
  }
}

/**
 * 局部更新已登录用户资料（如改完昵称后刷新顶栏显示）：
 * token 不变，仅合并字段并通知订阅者——跨标签页要重新登录才同步，同标签页内即时生效。
 */
export function updateAuthUser(patch: Partial<AuthUser>): void {
  const current = getAuthUser();
  if (!current) return;
  safeSet(USER_KEY, JSON.stringify({ ...current, ...patch }));
  notify();
}

export function isLoggedIn(): boolean {
  return getToken() !== null && getAuthUser() !== null;
}

/** 登录成功后写入认证信息（token 与用户信息分开两个 key）。 */
export function setAuth(token: string, user: AuthUser): void {
  safeSet(TOKEN_KEY, token);
  safeSet(USER_KEY, JSON.stringify(user));
  notify();
}

/** 清空认证信息（登出 / 401 全局兜底）。 */
export function clearAuth(): void {
  safeRemove(TOKEN_KEY);
  safeRemove(USER_KEY);
  notify();
}

/** 订阅登录态变化（AuthProvider / 守卫用）。 */
export function subscribeAuth(listener: AuthListener): () => void {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

/** 全局认证事件：client 中间件广播，路由层监听导航。 */
export function emitAuthEvent(event: AuthEvent): void {
  for (const fn of eventListeners) fn(event);
}

export function onAuthEvent(listener: AuthEventListener): () => void {
  eventListeners.add(listener);
  return () => eventListeners.delete(listener);
}

/** 当前页面路径（登录 redirect 参数用）。 */
export function currentPathWithFrom(): string {
  const path = typeof window !== 'undefined' ? window.location.pathname : '/';
  return `/login?from=${encodeURIComponent(path)}`;
}
