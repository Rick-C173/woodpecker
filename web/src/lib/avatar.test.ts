// @vitest-environment jsdom
/**
 * lib/avatar.ts 单测：带令牌拉取、缓存命中、失效重取、清空缓存与世代隔离。
 * fetch 用桩替换；object URL 只替换两个方法（不整体替换 URL，避免破坏 jsdom 内部）。
 */

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { clearAvatarCache, getAvatarUrl, invalidateAvatar } from './avatar';
import { clearAuth, setAuth } from './auth';

/** 记录每次请求的 URL 与 Authorization 头。 */
const calls: { url: string; auth: string | null }[] = [];
let nextStatus = 200;
const createdUrls: string[] = [];
let urlSeq = 0;

beforeEach(() => {
  calls.length = 0;
  createdUrls.length = 0;
  urlSeq = 0;
  nextStatus = 200;

  vi.stubGlobal(
    'fetch',
    vi.fn(async (input: string, init?: RequestInit) => {
      calls.push({
        url: String(input),
        auth: (init?.headers as Record<string, string> | undefined)?.['Authorization'] ?? null,
      });
      return {
        ok: nextStatus < 400,
        status: nextStatus,
        blob: async () => new Blob(['png-bytes'], { type: 'image/png' }),
      } as unknown as Response;
    }),
  );

  URL.createObjectURL = () => {
    const url = `blob:avatar-${urlSeq++}`;
    createdUrls.push(url);
    return url;
  };
  URL.revokeObjectURL = (url: string) => {
    const i = createdUrls.indexOf(url);
    if (i >= 0) createdUrls.splice(i, 1);
  };

  setAuth('token-abc', {
    user_id: 1,
    username: 'alice',
    is_admin: false,
    must_change_password: false,
  });
});

afterEach(() => {
  clearAvatarCache();
  clearAuth();
  vi.unstubAllGlobals();
});

describe('getAvatarUrl', () => {
  it('带 Bearer 拉取并返回 object URL', async () => {
    const url = await getAvatarUrl(7);
    expect(url).toMatch(/^blob:avatar-/);
    expect(calls).toHaveLength(1);
    expect(calls[0].url).toBe('/api/v1/users/7/avatar');
    expect(calls[0].auth).toBe('Bearer token-abc');
  });

  it('同一用户重复取用缓存，不再发请求', async () => {
    const first = await getAvatarUrl(7);
    const second = await getAvatarUrl(7);
    expect(second).toBe(first);
    expect(calls).toHaveLength(1);
  });

  it('并发请求同一头像只发一次', async () => {
    const [a, b] = await Promise.all([getAvatarUrl(9), getAvatarUrl(9)]);
    expect(a).toBe(b);
    expect(calls).toHaveLength(1);
  });

  it('404（未上传头像）返回 null，供组件回退首字母', async () => {
    nextStatus = 404;
    expect(await getAvatarUrl(3)).toBeNull();
  });

  it('未登录返回 null 且不发请求', async () => {
    clearAuth();
    calls.length = 0;
    expect(await getAvatarUrl(4)).toBeNull();
    expect(calls).toHaveLength(0);
  });

  it('非法用户 ID 直接返回 null', async () => {
    expect(await getAvatarUrl(0)).toBeNull();
    expect(await getAvatarUrl(Number.NaN)).toBeNull();
    expect(calls).toHaveLength(0);
  });
});

describe('invalidateAvatar / clearAvatarCache', () => {
  it('失效后重新拉取并返回新的 object URL', async () => {
    const first = await getAvatarUrl(7);
    const second = await invalidateAvatar(7);
    expect(second).not.toBe(first);
    expect(calls).toHaveLength(2);
  });

  it('清空后旧缓存失效并回收 object URL', async () => {
    const first = await getAvatarUrl(7);
    expect(createdUrls).toContain(first);
    clearAvatarCache();
    expect(createdUrls).not.toContain(first as string);
    const second = await getAvatarUrl(7);
    expect(second).not.toBe(first);
    expect(calls).toHaveLength(2);
  });

  it('清空后在途请求的结果不写入缓存（世代隔离）', async () => {
    const pending = getAvatarUrl(11);
    clearAvatarCache();
    expect(await pending).toBeNull();
    // 世代已切换：再取一次会重新发请求，而不是复用在途结果
    await getAvatarUrl(11);
    expect(calls).toHaveLength(2);
  });
});
