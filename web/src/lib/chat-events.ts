/**
 * 聊天域纯逻辑（F5）：SSE 事件帧 → chatStore 数据的归一化映射、
 * 点踩 payload 组装（PRD FR-14：四原因单选、其他必填说明）、
 * 回答正文 [n] 行内引用分段（引用徽标渲染用）。
 * 全部为纯函数，便于单测（chat-events.test.ts）。
 */

import type { components } from '@/api/schema';
import type { Citation, ChatErrorBody } from '@/stores/chat-store';

/** 服务端引用条目（service.CitationItem，落库历史消息里的字段可空）。 */
export type RawCitation = components['schemas']['service.CitationItem'];

/* ---------------- 点踩（FR-14） ---------------- */

/** 点踩原因 1-4（API设计.md §3.7：1 答案不相关 2 引用错误 3 内容过时 4 其他）。 */
export type FeedbackReason = 1 | 2 | 3 | 4;

export const FEEDBACK_REASON_LABELS: Record<FeedbackReason, string> = {
  1: '答案不相关',
  2: '引用错误',
  3: '内容过时',
  4: '其他',
};

export const FEEDBACK_REASONS: readonly FeedbackReason[] = [1, 2, 3, 4];

export interface FeedbackPayload {
  reason: FeedbackReason;
  comment?: string;
}

export type FeedbackPayloadResult =
  | { ok: true; payload: FeedbackPayload }
  | { ok: false; error: string };

/**
 * 组装点踩请求体：reason 1-3 说明可选；reason 4（其他）说明必填。
 * comment 首尾去重空白，空串时省略字段。
 */
export function buildFeedbackPayload(
  reason: FeedbackReason,
  comment: string,
): FeedbackPayloadResult {
  if (!FEEDBACK_REASONS.includes(reason)) {
    return { ok: false, error: '请选择点踩原因' };
  }
  const trimmed = comment.trim();
  if (reason === 4 && trimmed.length === 0) {
    return { ok: false, error: '选择「其他」时请填写补充说明' };
  }
  return {
    ok: true,
    payload: trimmed.length > 0 ? { reason, comment: trimmed } : { reason },
  };
}

/* ---------------- SSE 事件 → store 数据归一化 ---------------- */

/**
 * delta 帧 {"content": "..."} → 增量文本；结构非法返回 null（静默忽略）。
 */
export function normalizeDeltaContent(data: unknown): string | null {
  if (typeof data === 'object' && data !== null && 'content' in data) {
    const content = (data as { content?: unknown }).content;
    if (typeof content === 'string') return content;
  }
  return null;
}

/**
 * citations 帧 {"items":[...]} → Citation[]（字段缺省归一化为 null/0）。
 * 非 JSON / 缺 items 返回空数组（「依据不足」场景无 citations 帧，此处仅防御）。
 */
export function normalizeCitationItems(data: unknown): Citation[] {
  if (typeof data !== 'object' || data === null || !('items' in data)) return [];
  const items = (data as { items?: unknown }).items;
  if (!Array.isArray(items)) return [];
  const result: Citation[] = [];
  for (const raw of items) {
    if (typeof raw !== 'object' || raw === null) continue;
    const it = raw as Record<string, unknown>;
    result.push({
      seq: typeof it.seq === 'number' ? it.seq : result.length + 1,
      source_index: typeof it.source_index === 'number' ? it.source_index : 0,
      document_id: typeof it.document_id === 'number' ? it.document_id : 0,
      file_path: typeof it.file_path === 'string' ? it.file_path : null,
      line_start: typeof it.line_start === 'number' ? it.line_start : null,
      line_end: typeof it.line_end === 'number' ? it.line_end : null,
      heading_path: typeof it.heading_path === 'string' ? it.heading_path : null,
      source_url: typeof it.source_url === 'string' ? it.source_url : null,
      snippet: typeof it.snippet === 'string' ? it.snippet : '',
    });
  }
  return result;
}

/** done 帧 {"message_id": n} → 消息 ID；缺失返回 null。 */
export function normalizeDoneMessageId(data: unknown): number | null {
  if (typeof data === 'object' && data !== null && 'message_id' in data) {
    const id = (data as { message_id?: unknown }).message_id;
    if (typeof id === 'number') return id;
  }
  return null;
}

/** error 帧 {"code","message","request_id"} → ChatErrorBody；缺省字段走兜底文案码。 */
export function normalizeErrorBody(data: unknown): ChatErrorBody | null {
  if (typeof data !== 'object' || data === null) return null;
  const it = data as Record<string, unknown>;
  return {
    code: typeof it.code === 'string' ? it.code : 'INTERNAL',
    message: typeof it.message === 'string' ? it.message : '模型服务返回异常',
    request_id: typeof it.request_id === 'string' ? it.request_id : null,
  };
}

/* ---------------- 回答正文 [n] 行内引用分段 ---------------- */

export interface InlineSegment {
  type: 'text' | 'cite';
  value: string;
  /** cite 段的引用序号；text 段为 null */
  seq: number | null;
}

const CITE_PATTERN = /\[(\d{1,2})\]/g;

/**
 * 把回答正文按 [n] 引用编号切成 text / cite 段序列。
 * Markdown 链接语法 [text](url) 经 remark 解析后不会以 "[n]" 文本节点出现，
 * 此处只处理 remark 保留为字面文本的 [n]（与后端 seq 语义一致）。
 */
export function splitInlineCitations(text: string): InlineSegment[] {
  if (text.length === 0) return [];
  const segments: InlineSegment[] = [];
  let last = 0;
  for (const match of text.matchAll(CITE_PATTERN)) {
    const start = match.index ?? 0;
    if (start > last) {
      segments.push({ type: 'text', value: text.slice(last, start), seq: null });
    }
    segments.push({ type: 'cite', value: match[0], seq: Number(match[1]) });
    last = start + match[0].length;
  }
  if (last < text.length) {
    segments.push({ type: 'text', value: text.slice(last), seq: null });
  }
  return segments;
}

/* ---------------- 引用归一化与编号映射（P0-1 / P0-2，md/P0修复方案.md） ---------------- */

/**
 * 服务端引用条目 → 抽屉 Citation（字段缺省归一化，seq 缺省按位置补齐）。
 * 历史消息的落库引用与流式 citations 帧（normalizeCitationItems）共用同一抽屉形状。
 */
export function normalizeCitations(items: RawCitation[] | undefined | null): Citation[] {
  return (items ?? []).map((c, i) => ({
    seq: c.seq ?? i + 1,
    source_index: c.source_index ?? 0,
    document_id: c.document_id ?? 0,
    file_path: c.file_path ?? null,
    line_start: c.line_start ?? null,
    line_end: c.line_end ?? null,
    heading_path: c.heading_path ?? null,
    source_url: c.source_url ?? null,
    snippet: c.snippet ?? '',
  }));
}

/**
 * 构建「资料编号 → 引用 Seq」映射（P0-2 / 阶段二 source_index 契约）。
 *
 * 后端语义（chat.go citationsOf）：正文中的 [n] 是检索资料编号；引用列表 Seq 按
 * 正文首次出现顺序重编号。阶段二起后端在引用条目中回传 source_index（原始资料编号），
 * 前端直接建映射，行内徽标与引用 chips 编号完全一致。
 *
 * 降级路径：source_index 缺失（阶段二前落库的历史引用，值为 0）→ 退回正文启发式
 * 推断——仅当正文 distinct 编号数与引用条数一致时返回映射（模型引用越界被后端过滤
 * 且重新生成也失败时两者不等，返回 null，调用方降级为原样渲染）。
 */
export function buildCitationSeqMap(
  content: string,
  citations: Citation[] | undefined | null,
): Map<number, number> | null {
  const items = citations ?? [];
  if (items.length === 0) return null;
  // 快路径：全部条目携带 source_index（阶段二后的新数据）→ 直接映射
  if (items.every((c) => c.source_index >= 1)) {
    const map = new Map<number, number>();
    for (const c of items) map.set(c.source_index, c.seq);
    return map;
  }
  // 慢路径：旧数据无 source_index → 正文启发式（P0-2 原实现）
  const seen = new Set<number>();
  const order: number[] = [];
  for (const match of content.matchAll(CITE_PATTERN)) {
    const n = Number(match[1]);
    if (!seen.has(n)) {
      seen.add(n);
      order.push(n);
    }
  }
  if (order.length !== items.length) return null;
  const map = new Map<number, number>();
  order.forEach((ref, i) => map.set(ref, items[i].seq));
  return map;
}

/* ---------------- 回答内文件路径联动（G12，md/功能缺口实施方案.md §4） ---------------- */

/** 正文路径成链的来源：引用列表中的 file_path → 来源文档页 href。 */
export interface PathLink {
  /** 文件路径（与正文出现写法一致，如 internal/rag/chunker.go） */
  path: string;
  /** 跳转地址（/kbs/{kb}/documents/{docId}） */
  href: string;
}

export interface PathLinkSegment {
  type: 'text' | 'path';
  value: string;
  /** path 段的跳转地址；text 段为 null */
  href: string | null;
}

/** 转义正则元字符（路径中的 . 等）。 */
function escapeRegExp(s: string): string {
  return s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
}

/**
 * 把文本按已知文件路径切成 text / path 段（G12 回答路径联动）。
 * links 仅来自**本条回答的引用列表**（去重、最长优先）——引用之外的路径一律不命中，
 * 杜绝把普通文本误判成链接；同一位置多路径可匹配时最长优先（a/b.go 优先于 b.go）。
 */
export function splitPathLinks(
  text: string,
  links: PathLink[] | undefined | null,
): PathLinkSegment[] {
  if (text.length === 0) return [];
  const seen = new Map<string, string>();
  for (const l of links ?? []) {
    if (l.path.length > 0 && !seen.has(l.path)) seen.set(l.path, l.href);
  }
  if (seen.size === 0) return [{ type: 'text', value: text, href: null }];
  const sorted = [...seen.entries()].sort((a, b) => b[0].length - a[0].length);
  const re = new RegExp(sorted.map(([p]) => escapeRegExp(p)).join('|'), 'g');
  const segments: PathLinkSegment[] = [];
  let last = 0;
  for (const m of text.matchAll(re)) {
    const start = m.index ?? 0;
    if (start > last) segments.push({ type: 'text', value: text.slice(last, start), href: null });
    segments.push({ type: 'path', value: m[0], href: seen.get(m[0]) ?? null });
    last = start + m[0].length;
  }
  if (last < text.length) segments.push({ type: 'text', value: text.slice(last), href: null });
  return segments;
}
