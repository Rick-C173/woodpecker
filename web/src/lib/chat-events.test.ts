/**
 * chat-events 纯逻辑单测（F5 验收：SSE 事件到 store 的映射、点踩 payload 组装、
 * 行内引用分段）。不依赖 DOM / 网络环境。
 */

import { describe, expect, it } from 'vitest';
import {
  buildCitationSeqMap,
  buildFeedbackPayload,
  normalizeCitationItems,
  normalizeCitations,
  normalizeDeltaContent,
  normalizeDoneMessageId,
  normalizeErrorBody,
  splitInlineCitations,
  splitPathLinks,
  type RawCitation,
} from './chat-events';
import type { Citation } from '@/stores/chat-store';

describe('buildFeedbackPayload（点踩 payload 组装）', () => {
  it('原因 1-3 不带说明：comment 字段省略', () => {
    const r = buildFeedbackPayload(1, '   ');
    expect(r).toEqual({ ok: true, payload: { reason: 1 } });
  });

  it('原因 1-3 带说明：去重首尾空白后携带', () => {
    const r = buildFeedbackPayload(2, ' 引用 [1] 与代码不符  ');
    expect(r).toEqual({ ok: true, payload: { reason: 2, comment: '引用 [1] 与代码不符' } });
  });

  it('原因 4（其他）说明必填：空串拒绝', () => {
    const r = buildFeedbackPayload(4, '   ');
    expect(r).toEqual({ ok: false, error: '选择「其他」时请填写补充说明' });
  });

  it('原因 4（其他）带说明：通过', () => {
    const r = buildFeedbackPayload(4, '回答偏向设计文档而非实现');
    expect(r).toEqual({ ok: true, payload: { reason: 4, comment: '回答偏向设计文档而非实现' } });
  });

  it('非法 reason 拒绝', () => {
    // @ts-expect-error 故意传非法值验证运行时防御
    const r = buildFeedbackPayload(9, 'x');
    expect(r).toEqual({ ok: false, error: '请选择点踩原因' });
  });
});

describe('SSE 事件帧归一化', () => {
  it('normalizeDeltaContent：合法 delta 提取 content', () => {
    expect(normalizeDeltaContent({ content: '该接口在 ' })).toBe('该接口在 ');
  });

  it('normalizeDeltaContent：结构非法返回 null（静默忽略）', () => {
    expect(normalizeDeltaContent({ wrong: 1 })).toBeNull();
    expect(normalizeDeltaContent('raw string')).toBeNull();
    expect(normalizeDeltaContent(null)).toBeNull();
  });

  it('normalizeCitationItems：完整字段透传（含阶段二 source_index）', () => {
    const items = normalizeCitationItems({
      items: [
        {
          seq: 1,
          source_index: 1,
          document_id: 12,
          file_path: 'internal/handler/auth.go',
          line_start: 45,
          line_end: 62,
          heading_path: null,
          source_url: null,
          snippet: 'func Login(c *gin.Context)...',
        },
      ],
    });
    expect(items).toEqual([
      {
        seq: 1,
        source_index: 1,
        document_id: 12,
        file_path: 'internal/handler/auth.go',
        line_start: 45,
        line_end: 62,
        heading_path: null,
        source_url: null,
        snippet: 'func Login(c *gin.Context)...',
      },
    ]);
  });

  it('normalizeCitationItems：字段缺省归一化，seq 缺省按顺序补号、source_index 缺省 0', () => {
    const items = normalizeCitationItems({ items: [{ file_path: 'a.go' }, { snippet: 'x' }] });
    expect(items[0].seq).toBe(1);
    expect(items[0].line_start).toBeNull();
    expect(items[0].document_id).toBe(0);
    expect(items[0].source_index).toBe(0);
    expect(items[1].seq).toBe(2);
    expect(items[1].file_path).toBeNull();
  });

  it('normalizeCitationItems：非 JSON / 缺 items / 非数组 → 空数组', () => {
    expect(normalizeCitationItems(undefined)).toEqual([]);
    expect(normalizeCitationItems({})).toEqual([]);
    expect(normalizeCitationItems({ items: 'nope' })).toEqual([]);
  });

  it('normalizeDoneMessageId：合法帧提取 message_id', () => {
    expect(normalizeDoneMessageId({ message_id: 8821 })).toBe(8821);
    expect(normalizeDoneMessageId({})).toBeNull();
    expect(normalizeDoneMessageId('x')).toBeNull();
  });

  it('normalizeDoneMessageId：error 帧可选 message_id 复用同一归一化', () => {
    // 上游中途报错但非空部分已落库：error 帧携带 message_id，前端据此转 interrupted。
    expect(normalizeDoneMessageId({ code: 'LLM_001', message: 'stream reset', message_id: 77 })).toBe(77);
    // 零文本断流/检索失败：无 message_id，保持 error + 重试卡。
    expect(normalizeDoneMessageId({ code: 'LLM_001', message: 'stream reset' })).toBeNull();
    expect(normalizeDoneMessageId({ message_id: 0 })).toBe(0);
    expect(normalizeDoneMessageId({ message_id: '77' })).toBeNull();
  });

  it('normalizeErrorBody：error 帧字段补齐兜底', () => {
    expect(normalizeErrorBody({ code: 'LLM_001', message: '模型服务不可用' })).toEqual({
      code: 'LLM_001',
      message: '模型服务不可用',
      request_id: null,
    });
    expect(normalizeErrorBody({})).toEqual({
      code: 'INTERNAL',
      message: '模型服务返回异常',
      request_id: null,
    });
    expect(normalizeErrorBody('garbage')).toBeNull();
  });
});

describe('splitInlineCitations（行内引用分段）', () => {
  it('混合文本与引用编号', () => {
    const segs = splitInlineCitations('限流在 middleware 中实现[1]，锁在 auth.go[12] 里。');
    expect(segs).toEqual([
      { type: 'text', value: '限流在 middleware 中实现', seq: null },
      { type: 'cite', value: '[1]', seq: 1 },
      { type: 'text', value: '，锁在 auth.go', seq: null },
      { type: 'cite', value: '[12]', seq: 12 },
      { type: 'text', value: ' 里。', seq: null },
    ]);
  });

  it('开头即为引用编号', () => {
    const segs = splitInlineCitations('[2] 开头的引用');
    expect(segs).toEqual([
      { type: 'cite', value: '[2]', seq: 2 },
      { type: 'text', value: ' 开头的引用', seq: null },
    ]);
  });

  it('无引用编号：整段为 text', () => {
    const segs = splitInlineCitations('依据不足的普通回答。');
    expect(segs).toEqual([{ type: 'text', value: '依据不足的普通回答。', seq: null }]);
  });

  it('空串返回空数组', () => {
    expect(splitInlineCitations('')).toEqual([]);
  });

  it('三位数 [123] 不误匹配（白名单 1-2 位）', () => {
    const segs = splitInlineCitations('数组下标 arr[123] 保持原样');
    expect(segs).toEqual([{ type: 'text', value: '数组下标 arr[123] 保持原样', seq: null }]);
  });
});

describe('normalizeCitations（落库引用 → 抽屉形状，P0-1）', () => {
  it('字段缺省归一化：null 补齐、seq 缺省按位置补、source_index 缺省 0（旧数据）', () => {
    const r = normalizeCitations([
      { document_id: 7, file_path: 'a.go', line_start: 9, line_end: 16, snippet: 'x' },
      { seq: 3, document_id: 8, heading_path: '部署 > 配置' },
    ] as RawCitation[]);
    expect(r[0]).toEqual({
      seq: 1, source_index: 0, document_id: 7, file_path: 'a.go', line_start: 9, line_end: 16,
      heading_path: null, source_url: null, snippet: 'x',
    });
    expect(r[1]).toEqual({
      seq: 3, source_index: 0, document_id: 8, file_path: null, line_start: null, line_end: null,
      heading_path: '部署 > 配置', source_url: null, snippet: '',
    });
  });

  it('source_index 透传（阶段二契约）', () => {
    const r = normalizeCitations([{ seq: 2, source_index: 4, document_id: 1 } as RawCitation]);
    expect(r[0].source_index).toBe(4);
  });

  it('undefined / null / 空数组 → 空数组', () => {
    expect(normalizeCitations(undefined)).toEqual([]);
    expect(normalizeCitations(null)).toEqual([]);
    expect(normalizeCitations([])).toEqual([]);
  });
});

describe('buildCitationSeqMap（资料编号 → Seq 映射，P0-2 / 阶段二 source_index）', () => {
  // mkCite：构造带 source_index 的引用条目
  const mk = (seq: number, source_index: number) =>
    ({ seq, source_index, document_id: 1, snippet: '' } as Citation);

  it('快路径：全部条目有 source_index → 直接映射（无需正文解析）', () => {
    const m = buildCitationSeqMap('见[2]与[4]，另见[5]。', [mk(1, 2), mk(2, 4), mk(3, 5)]);
    expect(m).toEqual(new Map([[2, 1], [4, 2], [5, 3]]));
  });

  it('快路径：正文与 source_index 无关也能映射（后端 Seq 权威）', () => {
    const m = buildCitationSeqMap('正文没有任何编号', [mk(1, 3), mk(2, 1)]);
    expect(m).toEqual(new Map([[3, 1], [1, 2]]));
  });

  it('慢路径（旧数据无 source_index）：非连续编号按首次出现顺序映射', () => {
    const legacy = [
      { seq: 1, source_index: 0, document_id: 1, snippet: '' },
      { seq: 2, source_index: 0, document_id: 1, snippet: '' },
      { seq: 3, source_index: 0, document_id: 1, snippet: '' },
    ] as Citation[];
    const m = buildCitationSeqMap('见[2]与[4]，另见[5]。', legacy);
    expect(m).toEqual(new Map([[2, 1], [4, 2], [5, 3]]));
  });

  it('慢路径：重复编号去重，首次出现定序', () => {
    const legacy = [
      { seq: 1, source_index: 0, document_id: 1, snippet: '' },
      { seq: 2, source_index: 0, document_id: 1, snippet: '' },
    ] as Citation[];
    const m = buildCitationSeqMap('[3] 开头，[3] 再现，然后 [1]。', legacy);
    expect(m).toEqual(new Map([[3, 1], [1, 2]]));
  });

  it('慢路径：distinct 编号数与引用条数不符 → null（越界引用被后端过滤的兜底）', () => {
    const legacy = [{ seq: 1, source_index: 0, document_id: 1, snippet: '' }] as Citation[];
    expect(buildCitationSeqMap('正文 [2] 与代码 s[0]', legacy)).toBeNull();
    expect(buildCitationSeqMap('正文 [1] [2] [3]', [...legacy, { seq: 2, source_index: 0, document_id: 1, snippet: '' } as Citation])).toBeNull();
  });

  it('慢路径：无引用编号或引用条数为 0 → null', () => {
    const legacy = [{ seq: 1, source_index: 0, document_id: 1, snippet: '' }] as Citation[];
    expect(buildCitationSeqMap('没有任何编号', legacy)).toBeNull();
    expect(buildCitationSeqMap('正文 [1]', [])).toBeNull();
    expect(buildCitationSeqMap('正文 [1]', null)).toBeNull();
  });

  it('混合（部分条目有 source_index）→ 降级慢路径，不产生错误映射', () => {
    const mixed = [mk(1, 2), { seq: 2, source_index: 0, document_id: 1, snippet: '' } as Citation];
    const m = buildCitationSeqMap('见[2]与[4]。', mixed);
    // mixed 条数 2，正文 distinct 2 → 启发式映射（Seq 来自条目）
    expect(m).toEqual(new Map([[2, 1], [4, 2]]));
  });
});

describe('splitPathLinks（回答内文件路径联动，G12）', () => {
  const links = [
    { path: 'internal/rag/chunker.go', href: '/kbs/1/documents/2' },
    { path: 'chunker.go', href: '/kbs/1/documents/2' },
  ];

  it('文本中的引用路径成链，其余保持 text', () => {
    const segs = splitPathLinks('详见 internal/rag/chunker.go 的实现。', links);
    expect(segs).toEqual([
      { type: 'text', value: '详见 ', href: null },
      { type: 'path', value: 'internal/rag/chunker.go', href: '/kbs/1/documents/2' },
      { type: 'text', value: ' 的实现。', href: null },
    ]);
  });

  it('同一位置多路径可匹配时最长优先（internal/… 优先于裸文件名）', () => {
    const segs = splitPathLinks('chunker.go 与 internal/rag/chunker.go', links);
    expect(segs.filter((s) => s.type === 'path').map((s) => s.value)).toEqual([
      'chunker.go',
      'internal/rag/chunker.go',
    ]);
  });

  it('引用之外的路径不成链（杜绝误链）', () => {
    const segs = splitPathLinks('参考 not-in-list.go 与 README.md', links);
    expect(segs).toEqual([{ type: 'text', value: '参考 not-in-list.go 与 README.md', href: null }]);
  });

  it('links 为空 / 文本为空 → 原样返回', () => {
    expect(splitPathLinks('任意文本', undefined)).toEqual([
      { type: 'text', value: '任意文本', href: null },
    ]);
    expect(splitPathLinks('', links)).toEqual([]);
    expect(splitPathLinks('任意文本', [])).toEqual([
      { type: 'text', value: '任意文本', href: null },
    ]);
  });

  it('路径中的正则元字符（.）不破坏匹配', () => {
    const segs = splitPathLinks('见 a.go 和 ab.go', [
      { path: 'a.go', href: '/d/1' },
      { path: 'ab.go', href: '/d/2' },
    ]);
    const paths = segs.filter((s) => s.type === 'path').map((s) => s.value);
    expect(paths).toEqual(['a.go', 'ab.go']);
    expect(segs.find((s) => s.value === 'ab.go')?.href).toBe('/d/2');
  });
});
