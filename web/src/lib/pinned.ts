/**
 * 置顶状态（v3 侧栏）：会话与知识库（项目）均可置顶。
 * 接口文档暂无置顶端点——按 UI 态存储于 localStorage，与服务端数据在渲染层合并；
 * 后端提供端点后仅需替换本模块实现（key 与读写函数签名不变）。
 */

const CONV_KEY = 'wp-pinned-convs';
const KB_KEY = 'wp-pinned-kbs';

/**
 * 模块级读缓存（js-cache-storage）：isConvPinned/isKbPinned 在侧栏每行渲染时调用，
 * 避免反复 JSON.parse localStorage；写入时同步失效缓存。
 */
const cache = new Map<string, number[]>();

function readIds(key: string): number[] {
  const hit = cache.get(key);
  if (hit) return hit;
  let ids: number[] = [];
  try {
    const raw = localStorage.getItem(key);
    if (raw) {
      const parsed = JSON.parse(raw) as unknown;
      if (Array.isArray(parsed)) {
        ids = parsed.filter((x): x is number => typeof x === 'number' && Number.isFinite(x));
      }
    }
  } catch {
    ids = [];
  }
  cache.set(key, ids);
  return ids;
}

function writeIds(key: string, ids: number[]): void {
  cache.set(key, ids);
  try {
    localStorage.setItem(key, JSON.stringify(ids));
  } catch {
    /* 隐私模式静默失败 */
  }
}

/* ---------- 会话置顶 ---------- */

export function pinnedConvIds(): number[] {
  return readIds(CONV_KEY);
}

export function isConvPinned(cId: number | null | undefined): boolean {
  if (typeof cId !== 'number') return false;
  return pinnedConvIds().includes(cId);
}

/** 置顶：新置顶插到最前；取消：移除。返回操作后的状态。 */
export function toggleConvPinned(cId: number): boolean {
  const ids = pinnedConvIds();
  const idx = ids.indexOf(cId);
  if (idx >= 0) {
    ids.splice(idx, 1);
    writeIds(CONV_KEY, ids);
    return false;
  }
  writeIds(CONV_KEY, [cId, ...ids]);
  return true;
}

/* ---------- 项目（知识库）置顶 ---------- */

export function pinnedKbIds(): number[] {
  return readIds(KB_KEY);
}

export function isKbPinned(kbId: number | null | undefined): boolean {
  if (typeof kbId !== 'number') return false;
  return pinnedKbIds().includes(kbId);
}

export function toggleKbPinned(kbId: number): boolean {
  const ids = pinnedKbIds();
  const idx = ids.indexOf(kbId);
  if (idx >= 0) {
    ids.splice(idx, 1);
    writeIds(KB_KEY, ids);
    return false;
  }
  writeIds(KB_KEY, [kbId, ...ids]);
  return true;
}
