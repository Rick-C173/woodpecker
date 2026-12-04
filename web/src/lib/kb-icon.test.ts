// @vitest-environment jsdom
/** lib/kb-icon.ts 单测：带令牌拉取、缓存命中、失效重取与登出清空。 */

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { clearKbIconCache, getKbIconUrl, invalidateKbIcon } from './kb-icon';
import { clearAuth, setAuth } from './auth';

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
    const url = `blob:kb-${urlSeq++}`;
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
  clearKbIconCache();
  clearAuth();
  vi.unstubAllGlobals();
});

describe('getKbIconUrl', () => {
  it('带 Bearer 拉取并按 kbId 缓存', async () => {
    const first = await getKbIconUrl(7);
    const second = await getKbIconUrl(7);
    expect(first).toMatch(/^blob:kb-/);
    expect(second).toBe(first);
    expect(calls).toHaveLength(1);
    expect(calls[0].url).toBe('/api/v1/kbs/7/icon');
    expect(calls[0].auth).toBe('Bearer token-abc');
  });

  it('未设置图标（404）返回 null', async () => {
    nextStatus = 404;
    expect(await getKbIconUrl(3)).toBeNull();
  });

  it('未登录返回 null 且不发请求', async () => {
    clearAuth();
    calls.length = 0;
    expect(await getKbIconUrl(4)).toBeNull();
    expect(calls).toHaveLength(0);
  });
});

describe('invalidateKbIcon / clearKbIconCache', () => {
  it('失效后重新拉取并返回新的 object URL', async () => {
    const first = await getKbIconUrl(7);
    const second = await invalidateKbIcon(7);
    expect(second).not.toBe(first);
    expect(calls).toHaveLength(2);
  });

  it('清空后回收 object URL', async () => {
    const first = await getKbIconUrl(7);
    expect(createdUrls).toContain(first);
    clearKbIconCache();
    expect(createdUrls).not.toContain(first as string);
  });
});
