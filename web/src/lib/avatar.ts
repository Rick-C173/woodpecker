/**
 * 头像加载：后端头像接口要求登录，而 <img src> 带不了 Authorization 头，
 * 因此统一用 fetch（带 Bearer）取回 blob 再转成本地 object URL 交给 <img>。
 *
 * 缓存策略：按用户 ID 缓存 object URL，重复渲染不再发请求；
 * 上传/移除头像后调 invalidateAvatar 失效并重新拉取；全局登出（含 401 兜底）调 clearAvatarCache。
 */

import { getToken } from './auth';

/** userId → object URL。 */
const cache = new Map<number, string>();
/** userId → 进行中的请求（同一头像并发渲染只发一次请求）。 */
const inflight = new Map<number, Promise<string | null>>();
/** 世代号：清空缓存后，旧请求回来也不再写入（避免跨账号串头像）。 */
let generation = 0;

function avatarUrl(userId: number): string {
  return `/api/v1/users/${userId}/avatar`;
}

/**
 * 取用户头像的本地 object URL。
 * 无头像（404）、未登录、网络失败统一返回 null——调用方回退首字母头像。
 */
export async function getAvatarUrl(userId: number): Promise<string | null> {
  if (!Number.isFinite(userId) || userId <= 0) return null;
  const cached = cache.get(userId);
  if (cached) return cached;
  const pending = inflight.get(userId);
  if (pending) return pending;

  const gen = generation;
  const task = (async (): Promise<string | null> => {
    const token = getToken();
    if (!token) return null;
    try {
      const res = await fetch(avatarUrl(userId), {
        headers: { Authorization: `Bearer ${token}` },
      });
      if (!res.ok) return null;
      const blob = await res.blob();
      // 清空发生在请求期间：丢弃结果，不写入新世代缓存
      if (gen !== generation) return null;
      const url = URL.createObjectURL(blob);
      cache.set(userId, url);
      return url;
    } catch {
      return null;
    } finally {
      if (gen === generation) inflight.delete(userId);
    }
  })();

  inflight.set(userId, task);
  return task;
}

/** 头像已变更（上传/移除）：失效缓存并返回新的 object URL（无头像返回 null）。 */
export async function invalidateAvatar(userId: number): Promise<string | null> {
  const old = cache.get(userId);
  if (old) URL.revokeObjectURL(old);
  cache.delete(userId);
  inflight.delete(userId);
  return getAvatarUrl(userId);
}

/** 清空全部头像缓存（登出 / 切换账号），并回收 object URL。 */
export function clearAvatarCache(): void {
  generation += 1;
  for (const url of cache.values()) URL.revokeObjectURL(url);
  cache.clear();
  inflight.clear();
}
