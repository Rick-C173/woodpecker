/**
 * 文件预览弹窗（一期）：
 * - Markdown 渲染（react-markdown，复用站点样式）；
 * - 代码按语言包成 fenced block，复用 Markdown 的 shiki 高亮链路；
 * - HTML 用 sandbox="" 的 iframe（禁止脚本、禁止同源访问）；
 * - 其余纯文本用 <pre> 保留换行。
 * 内容来源由后端标注：raw=原始文件，indexed=入库索引快照。
 */

import { FileText, Loader2 } from 'lucide-react';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog';
import { Markdown } from '@/components/shared/markdown';
import { useFilePreview } from '@/hooks/use-documents';

export interface PreviewFileTarget {
  id: number;
  path: string;
  language?: string | null;
  status?: string | null;
}

/** 常见扩展名 → shiki 语言 id；未命中再按后端展示语言名兜底。 */
const EXT_LANG: Record<string, string> = {
  go: 'go',
  ts: 'typescript',
  tsx: 'tsx',
  js: 'javascript',
  jsx: 'javascript',
  mjs: 'javascript',
  cjs: 'javascript',
  py: 'python',
  java: 'java',
  sql: 'sql',
  yaml: 'yaml',
  yml: 'yaml',
  json: 'json',
  sh: 'bash',
  bash: 'bash',
  zsh: 'bash',
  css: 'css',
  html: 'html',
  htm: 'html',
};

function extOf(path: string): string {
  const name = path.split('/').pop() ?? path;
  const idx = name.lastIndexOf('.');
  return idx >= 0 ? name.slice(idx + 1).toLowerCase() : '';
}

function isMarkdown(path: string, language?: string | null): boolean {
  const ext = extOf(path);
  if (ext === 'md' || ext === 'markdown') return true;
  return /markdown/i.test(language ?? '');
}

function isHtml(path: string, language?: string | null): boolean {
  const ext = extOf(path);
  if (ext === 'html' || ext === 'htm') return true;
  return /^(html|html5)$/i.test(language ?? '');
}

function codeLangOf(path: string, language?: string | null): string | null {
  const ext = extOf(path);
  if (EXT_LANG[ext]) return EXT_LANG[ext];
  const l = (language ?? '').trim().toLowerCase();
  if (!l) return null;
  const aliases: Record<string, string> = {
    golang: 'go',
    typescript: 'typescript',
    javascript: 'javascript',
    python: 'python',
    java: 'java',
    sql: 'sql',
    yaml: 'yaml',
    json: 'json',
    shell: 'bash',
    bash: 'bash',
    css: 'css',
    html: 'html',
    tsx: 'tsx',
  };
  return aliases[l] ?? null;
}

/** 选择比内容中最长反引号串更长的围栏，避免提前闭合。 */
function fenceFor(content: string): string {
  let longest = 0;
  for (const m of content.matchAll(/`+/g)) longest = Math.max(longest, m[0].length);
  return '`'.repeat(Math.max(4, longest + 1));
}

export function FilePreviewDialog({
  kbId,
  docId,
  file,
  onOpenChange,
}: {
  kbId: number;
  docId: number;
  file: PreviewFileTarget | null;
  onOpenChange: (open: boolean) => void;
}) {
  const open = file !== null;
  const query = useFilePreview(kbId, docId, file?.id ?? 0, open);
  const data = query.data;

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-4xl">
        <DialogHeader>
          <DialogTitle className="flex items-center gap-2 pr-6">
            <FileText className="size-4 shrink-0" aria-hidden="true" />
            <span className="truncate font-mono text-sm" title={file?.path}>
              {file?.path ?? '文件预览'}
            </span>
          </DialogTitle>
          <DialogDescription className="flex flex-wrap items-center gap-2">
            <span>{file?.language || '文本文件'}</span>
            {data ? (
              <>
                <span aria-hidden="true">·</span>
                <span>{data.source === 'raw' ? '原始文件' : '索引快照'}</span>
                {data.truncated ? (
                  <>
                    <span aria-hidden="true">·</span>
                    <span className="text-[var(--warning-text)]">内容已截断（超过 512KB）</span>
                  </>
                ) : null}
              </>
            ) : null}
          </DialogDescription>
        </DialogHeader>

        <div className="max-h-[70vh] min-h-40 overflow-auto rounded-[var(--radius)] border border-[var(--border)] bg-[var(--card)] p-4">
          {query.isLoading ? (
            <p className="flex items-center gap-2 text-sm text-[var(--muted)]">
              <Loader2 className="size-4 animate-spin" aria-hidden="true" />
              加载预览…
            </p>
          ) : query.isError ? (
            <p className="text-sm text-[var(--destructive)]">
              {query.error instanceof Error ? query.error.message : '预览加载失败'}
            </p>
          ) : data ? (
            <PreviewBody
              content={data.content ?? ''}
              path={data.path ?? file?.path ?? ''}
              language={data.language}
            />
          ) : null}
        </div>
      </DialogContent>
    </Dialog>
  );
}

function PreviewBody({
  content,
  path,
  language,
}: {
  content: string;
  path: string;
  language?: string;
}) {
  if (isMarkdown(path, language)) {
    return <Markdown content={content} />;
  }
  if (isHtml(path, language)) {
    // sandbox=""：禁用脚本、表单与同源访问；srcDoc 内容视为不可信。
    return (
      <iframe
        title={`预览：${path}`}
        sandbox=""
        srcDoc={content}
        referrerPolicy="no-referrer"
        className="h-[60vh] w-full rounded-[var(--radius)] border border-[var(--border)] bg-white"
      />
    );
  }
  const lang = codeLangOf(path, language);
  if (lang) {
    const fence = fenceFor(content);
    return <Markdown content={`${fence}${lang}\n${content}\n${fence}`} />;
  }
  return (
    <pre className="whitespace-pre-wrap break-words font-mono text-xs leading-relaxed text-[var(--code-fg)]">
      {content}
    </pre>
  );
}
