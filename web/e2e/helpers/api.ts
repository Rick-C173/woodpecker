/**
 * E2E API 辅助：通过真实 HTTP 接口准备账号/知识库/成员关系，避免用 UI 做数据准备。
 * 响应约定见 md/API设计.md §1：成功直接返回对象，错误为 {code,message,request_id}。
 */

import type { APIRequestContext, APIResponse } from '@playwright/test';

import { API_URL, uniqueName, uniquePassword } from './env';

export interface AuthResult {
  token: string;
  user_id: number;
  username: string;
  is_admin: boolean;
  must_change_password: boolean;
  display_name?: string;
}

export interface CreatedUser {
  id: number;
  username: string;
  is_admin: boolean;
  initial_password: string;
  must_change_password: boolean;
}

export interface ReadyUser {
  id: number;
  username: string;
  password: string;
  auth: AuthResult;
}

export interface KB {
  id: number;
  name: string;
  visibility?: number;
  my_role?: string;
  document_count?: number;
}

function authHeaders(token: string): Record<string, string> {
  return { Authorization: `Bearer ${token}` };
}

async function parse<T>(res: APIResponse, action: string): Promise<T> {
  if (!res.ok()) {
    const text = await res.text().catch(() => '');
    throw new Error(`${action}失败: HTTP ${res.status()} ${text}`);
  }
  return (await res.json()) as T;
}

export async function login(
  request: APIRequestContext,
  username: string,
  password: string,
): Promise<AuthResult> {
  const res = await request.post(`${API_URL}/auth/login`, { data: { username, password } });
  return parse<AuthResult>(res, `登录 ${username}`);
}

export async function changePassword(
  request: APIRequestContext,
  token: string,
  oldPassword: string,
  newPassword: string,
): Promise<void> {
  const res = await request.post(`${API_URL}/auth/password`, {
    headers: authHeaders(token),
    data: { old_password: oldPassword, new_password: newPassword },
  });
  if (!res.ok()) {
    const text = await res.text().catch(() => '');
    throw new Error(`修改初始密码失败: HTTP ${res.status()} ${text}`);
  }
}

export async function createUser(
  request: APIRequestContext,
  adminToken: string,
  body: { username: string; password?: string; is_admin?: boolean },
): Promise<CreatedUser> {
  const res = await request.post(`${API_URL}/platform/users`, {
    headers: authHeaders(adminToken),
    data: body,
  });
  return parse<CreatedUser>(res, `创建用户 ${body.username}`);
}

export async function patchUser(
  request: APIRequestContext,
  adminToken: string,
  userID: number,
  body: { status?: number; is_admin?: boolean },
): Promise<void> {
  const res = await request.patch(`${API_URL}/platform/users/${userID}`, {
    headers: authHeaders(adminToken),
    data: body,
  });
  if (!res.ok()) {
    const text = await res.text().catch(() => '');
    throw new Error(`更新用户 ${userID} 失败: HTTP ${res.status()} ${text}`);
  }
}

/**
 * 创建一个可正常登录的用户：创建（must_change_password=true）→ 用初始密码登录 →
 * 改密 → 用新密码重新登录。返回的 auth 可直接注入 localStorage。
 */
export async function createReadyUser(
  request: APIRequestContext,
  adminToken: string,
  opts?: { prefix?: string; isAdmin?: boolean },
): Promise<ReadyUser> {
  const username = uniqueName(opts?.prefix ?? 'user');
  const initial = uniquePassword();
  const created = await createUser(request, adminToken, {
    username,
    password: initial,
    is_admin: opts?.isAdmin ?? false,
  });
  const first = await login(request, username, initial);
  const password = uniquePassword();
  await changePassword(request, first.token, initial, password);
  const auth = await login(request, username, password);
  return { id: created.id, username, password, auth };
}

export async function createKb(
  request: APIRequestContext,
  adminToken: string,
  body: { name: string; description?: string; visibility?: number },
): Promise<KB> {
  const res = await request.post(`${API_URL}/kbs`, {
    headers: authHeaders(adminToken),
    data: body,
  });
  return parse<KB>(res, `创建知识库 ${body.name}`);
}

export async function deleteKb(
  request: APIRequestContext,
  adminToken: string,
  kbID: number,
): Promise<void> {
  await request.delete(`${API_URL}/kbs/${kbID}`, { headers: authHeaders(adminToken) });
}

export async function addKbMember(
  request: APIRequestContext,
  token: string,
  kbID: number,
  userID: number,
  role: 'owner' | 'editor' | 'member',
): Promise<void> {
  const res = await request.post(`${API_URL}/kbs/${kbID}/members`, {
    headers: authHeaders(token),
    data: { user_id: userID, role },
  });
  if (!res.ok()) {
    const text = await res.text().catch(() => '');
    throw new Error(`添加成员失败: HTTP ${res.status()} ${text}`);
  }
}

/** 按用户名查用户 ID（UI 创建用户后登记清理用）。 */
export async function findUserId(
  request: APIRequestContext,
  adminToken: string,
  username: string,
): Promise<number | undefined> {
  const res = await request.get(
    `${API_URL}/platform/users?q=${encodeURIComponent(username)}&page_size=100`,
    { headers: authHeaders(adminToken) },
  );
  const body = await parse<{ items: Array<{ id: number; username: string }> }>(
    res,
    `查询用户 ${username}`,
  );
  return body.items.find((u) => u.username === username)?.id;
}

/** 清理：禁用测试用户（账号不支持硬删除；E2E 库在 CI 中本身是一次性的）。 */
export async function disableUser(
  request: APIRequestContext,
  adminToken: string,
  userID: number,
): Promise<void> {
  await patchUser(request, adminToken, userID, { status: 2 });
}
