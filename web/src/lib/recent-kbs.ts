/**
 * 最近访问知识库（P1-3）：localStorage 记录最近进入详情页的库 ID。
 * 仅用于侧栏「最近访问」分组排序展示，不做权限来源；隐私模式静默失败。
 */

const KEY = 'wp-recent-kbs';
const MAX = 10;

/** 最近访问的库 ID（新在前）；脏数据丢弃回退空数组。 */
export function getRecentKbIds(): number[] {
  try {
    const raw = localStorage.getItem(KEY);
    if (!raw) return [];
    const parsed: unknown = JSON.parse(raw);
    if (!Array.isArray(parsed)) return [];
    return parsed
      .filter((v): v is number => typeof v === 'number' && Number.isFinite(v) && v > 0)
      .slice(0, MAX);
  } catch {
    return [];
  }
}

/** 记录一次访问：去重置顶，超出截断。 */
export function pushRecentKb(id: number): void {
  if (!Number.isFinite(id) || id <= 0) return;
  try {
    const next = [id, ...getRecentKbIds().filter((v) => v !== id)].slice(0, MAX);
    localStorage.setItem(KEY, JSON.stringify(next));
  } catch {
    /* 隐私模式静默失败 */
  }
}
