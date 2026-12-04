/**
 * 知识库图标加载：图标接口要求登录，<img src> 带不了 Authorization 头，
 * 因此照 lib/avatar 用 fetch（Bearer）取 blob 转 object URL。
 *
 * 缓存：按 kbId 缓存 object URL；上传/移除后 invalidateKbIcon；
 * 登出（含 401 兜底）调 clearKbIconCache，避免跨账号串图。
 */

import { getToken } from './auth';

const cache = new Map<number, string>();
const inflight = new Map<number, Promise<string | null>>();
let generation = 0;

function iconUrl(kbId: number): string {
  return `/api/v1/kbs/${kbId}/icon`;
}

/** 取知识库图标的本地 object URL；未设置（404）、未登录、网络失败统一 null。 */
export async function getKbIconUrl(kbId: number): Promise<string | null> {
  if (!Number.isFinite(kbId) || kbId <= 0) return null;
  const cached = cache.get(kbId);
  if (cached) return cached;
  const pending = inflight.get(kbId);
  if (pending) return pending;

  const gen = generation;
  const task = (async (): Promise<string | null> => {
    const token = getToken();
    if (!token) return null;
    try {
      const res = await fetch(iconUrl(kbId), {
        headers: { Authorization: `Bearer ${token}` },
      });
      if (!res.ok) return null;
      const blob = await res.blob();
      if (gen !== generation) return null;
      const url = URL.createObjectURL(blob);
      cache.set(kbId, url);
      return url;
    } catch {
      return null;
    } finally {
      if (gen === generation) inflight.delete(kbId);
    }
  })();

  inflight.set(kbId, task);
  return task;
}

/** 图标已变更（上传/移除）：失效缓存并返回新的 object URL（无图标返回 null）。 */
export async function invalidateKbIcon(kbId: number): Promise<string | null> {
  const old = cache.get(kbId);
  if (old) URL.revokeObjectURL(old);
  cache.delete(kbId);
  inflight.delete(kbId);
  return getKbIconUrl(kbId);
}

/** 清空全部知识库图标缓存（登出 / 切换账号）。 */
export function clearKbIconCache(): void {
  generation += 1;
  for (const url of cache.values()) URL.revokeObjectURL(url);
  cache.clear();
  inflight.clear();
}
