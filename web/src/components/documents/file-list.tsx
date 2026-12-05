/**
 * FileList：文档详情的文件清单。
 * - 平铺模式（upload/url）：表格展示路径/语言/大小/状态/原因；
 * - 目录树模式（git）：按路径层级折叠展示，支持搜索过滤、展开/收起全部；
 * - 大仓库（P2）：文件数超过阈值时按目录懒加载，虚拟滚动只渲染视口行；
 * - 已索引文件提供「预览」入口。
 */

import { useMemo, useRef, useState } from 'react';
import { useQueries } from '@tanstack/react-query';
import { useVirtualizer } from '@tanstack/react-virtual';
import { ChevronRight, Eye, FileCode, Folder, FolderOpen, Search } from 'lucide-react';
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Skeleton } from '@/components/ui/skeleton';
import { FilePreviewDialog, type PreviewFileTarget } from '@/components/documents/file-preview-dialog';
import { FileStatusBadge } from '@/components/shared/status-badge';
import { EmptyState } from '@/components/states/empty-state';
import { useDebouncedValue } from '@/hooks/use-debounced-value';
import { useFeatureFlag } from '@/hooks/use-feature-flags';
import {
  documentFilesQueryOptions,
  useDocumentFileSearch,
  useDocumentFiles,
} from '@/hooks/use-documents';
import { cn } from '@/lib/utils';
import type { components } from '@/api/schema';

type DocumentFileItem = components['schemas']['service.DocumentFileItem'];
type DocumentFilesPage = components['schemas']['service.DocumentFilesPage'];

/** 字节数 → 人类可读（B/KB/MB）。 */
function formatBytes(bytes: number | null | undefined): string {
  const n = bytes ?? 0;
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`;
  return `${(n / (1024 * 1024)).toFixed(1)} MB`;
}

interface TreeNode {
  name: string;
  path: string;
  dirs: Map<string, TreeNode>;
  files: DocumentFileItem[];
}

function buildTree(files: DocumentFileItem[]): TreeNode {
  const root: TreeNode = { name: '', path: '', dirs: new Map(), files: [] };
  for (const f of files) {
    const parts = (f.path ?? '').split('/').filter(Boolean);
    if (parts.length === 0) continue;
    let node = root;
    for (const dir of parts.slice(0, -1)) {
      let child = node.dirs.get(dir);
      if (!child) {
        const path = node.path ? `${node.path}/${dir}` : dir;
        child = { name: dir, path, dirs: new Map(), files: [] };
        node.dirs.set(dir, child);
      }
      node = child;
    }
    node.files.push(f);
  }
  return root;
}

function countFiles(node: TreeNode): number {
  let n = node.files.length;
  for (const child of node.dirs.values()) n += countFiles(child);
  return n;
}

type VisibleRow =
  | { type: 'dir'; depth: number; path: string; name: string; total: number }
  | { type: 'file'; depth: number; file: DocumentFileItem };

function flattenTree(
  node: TreeNode,
  depth: number,
  expanded: Set<string>,
  forceExpand: boolean,
  out: VisibleRow[],
): void {
  const dirs = [...node.dirs.values()].sort((a, b) => a.name.localeCompare(b.name));
  for (const dir of dirs) {
    out.push({ type: 'dir', depth, path: dir.path, name: dir.name, total: countFiles(dir) });
    if (forceExpand || expanded.has(dir.path)) {
      flattenTree(dir, depth + 1, expanded, forceExpand, out);
    }
  }
  const files = [...node.files].sort((a, b) => (a.path ?? '').localeCompare(b.path ?? ''));
  for (const file of files) out.push({ type: 'file', depth, file });
}

function allDirPaths(node: TreeNode, out: Set<string>): Set<string> {
  for (const child of node.dirs.values()) {
    out.add(child.path);
    allDirPaths(child, out);
  }
  return out;
}

/** 懒加载模式：把已展开目录的响应拼成可见行（目录在前、文件在后）。 */
function flattenLazy(
  root: DocumentFilesPage | undefined,
  pages: Map<string, DocumentFilesPage | undefined>,
  expanded: Set<string>,
): VisibleRow[] {
  const out: VisibleRow[] = [];
  const walk = (page: DocumentFilesPage | undefined, depth: number) => {
    if (!page) return;
    for (const dir of page.dirs ?? []) {
      out.push({ type: 'dir', depth, path: dir.path ?? '', name: dir.name ?? '', total: dir.file_count ?? 0 });
      if (expanded.has(dir.path ?? '')) walk(pages.get(dir.path ?? ''), depth + 1);
    }
    for (const file of page.files ?? []) out.push({ type: 'file', depth, file });
  };
  walk(root, 0);
  return out;
}

const ROW_HEIGHT = 36;

/** 虚拟滚动树：只渲染视口附近行（大仓库 10k 文件可用）。 */
function VirtualTree({
  rows,
  expanded,
  keywordActive,
  canPreview,
  onToggleDir,
  onPreview,
  emptyText,
}: {
  rows: VisibleRow[];
  expanded: Set<string>;
  keywordActive: boolean;
  canPreview: boolean;
  onToggleDir: (path: string) => void;
  onPreview: (file: DocumentFileItem) => void;
  emptyText: string;
}) {
  const parentRef = useRef<HTMLDivElement>(null);
  const virtualizer = useVirtualizer({
    count: rows.length,
    getScrollElement: () => parentRef.current,
    estimateSize: () => ROW_HEIGHT,
    overscan: 12,
  });

  if (rows.length === 0) {
    return <p className="py-6 text-center text-sm text-[var(--faint)]">{emptyText}</p>;
  }

  return (
    <div className="overflow-hidden rounded-[var(--radius-sm)] border border-[var(--border)]">
      <div className="flex h-9 items-center gap-2 border-b border-[var(--border)] bg-[var(--background)] px-3 text-[11px] font-medium text-[var(--faint)]">
        <span className="min-w-0 flex-1">路径</span>
        <span className="hidden w-20 shrink-0 sm:block">语言</span>
        <span className="w-20 shrink-0 text-right">大小</span>
        <span className="w-24 shrink-0">状态</span>
        {canPreview ? <span className="w-16 shrink-0 text-right">操作</span> : null}
      </div>
      <div ref={parentRef} className="overflow-auto" style={{ maxHeight: 560 }}>
        <div style={{ height: virtualizer.getTotalSize(), position: 'relative' }}>
          {virtualizer.getVirtualItems().map((vi) => {
            const row = rows[vi.index];
            const key =
              row.type === 'dir' ? `dir:${row.path}` : `file:${row.file.id ?? row.file.path}`;
            return (
              <div
                key={key}
                className={cn(
                  'absolute left-0 top-0 flex w-full items-center gap-2 border-b border-[var(--border)] px-3 text-xs',
                  row.type === 'dir' && 'cursor-pointer hover:bg-[var(--hover-bg)]',
                )}
                style={{ height: vi.size, transform: `translateY(${vi.start}px)` }}
                onClick={row.type === 'dir' ? () => onToggleDir(row.path) : undefined}
              >
                {row.type === 'dir' ? (
                  <>
                    <span className="flex min-w-0 flex-1 items-center gap-1.5" style={{ paddingLeft: row.depth * 16 }}>
                      <ChevronRight
                        className={cn(
                          'size-3.5 shrink-0 text-[var(--faint)] transition-transform',
                          (keywordActive || expanded.has(row.path)) && 'rotate-90',
                        )}
                        aria-hidden
                      />
                      {keywordActive || expanded.has(row.path) ? (
                        <FolderOpen className="size-3.5 shrink-0 text-[var(--muted)]" aria-hidden />
                      ) : (
                        <Folder className="size-3.5 shrink-0 text-[var(--muted)]" aria-hidden />
                      )}
                      <span className="truncate font-mono font-medium text-[var(--foreground)]">{row.name}/</span>
                      <span className="shrink-0 text-[var(--faint)]">{row.total} 个文件</span>
                    </span>
                    <span className="hidden w-20 shrink-0 sm:block" />
                    <span className="w-20 shrink-0" />
                    <span className="w-24 shrink-0" />
                    {canPreview ? <span className="w-16 shrink-0" /> : null}
                  </>
                ) : (
                  <>
                    <span className="flex min-w-0 flex-1 items-center gap-1.5" style={{ paddingLeft: row.depth * 16 + 18 }}>
                      <FileCode className="size-3.5 shrink-0 text-[var(--faint)]" aria-hidden />
                      <span className="truncate font-mono" title={row.file.path ?? ''}>
                        {row.file.path?.split('/').pop()}
                      </span>
                    </span>
                    <span className="hidden w-20 shrink-0 truncate text-[var(--muted)] sm:block">
                      {row.file.language ?? '—'}
                    </span>
                    <span className="w-20 shrink-0 text-right tabular-nums text-[var(--muted)]">
                      {formatBytes(row.file.size)}
                    </span>
                    <span className="w-24 shrink-0">
                      <FileStatusBadge status={row.file.status} />
                    </span>
                    {canPreview ? (
                      <span className="w-16 shrink-0 text-right">
                        {row.file.status === 'indexed' && row.file.id ? (
                          <Button
                            variant="ghost"
                            size="sm"
                            aria-label={`预览 ${row.file.path ?? ''}`}
                            onClick={(e) => {
                              e.stopPropagation();
                              onPreview(row.file);
                            }}
                          >
                            <Eye aria-hidden />
                          </Button>
                        ) : null}
                      </span>
                    ) : null}
                  </>
                )}
              </div>
            );
          })}
        </div>
      </div>
    </div>
  );
}

/** 大仓库懒加载树（P2）：根目录 + 展开目录按需请求；搜索跨全部文件。 */
function LazyTreePanel({
  kbId,
  docId,
  canPreview,
  onPreview,
  filesTotal,
}: {
  kbId: number;
  docId: number;
  canPreview: boolean;
  onPreview: (file: DocumentFileItem) => void;
  filesTotal?: number;
}) {
  const [keyword, setKeyword] = useState('');
  const [expanded, setExpanded] = useState<Set<string>>(new Set());
  const debounced = useDebouncedValue(keyword.trim(), 300);
  const searching = debounced.length > 0;

  const root = useDocumentFiles(kbId, docId, '', !searching);
  const search = useDocumentFileSearch(kbId, docId, debounced, searching);
  const paths = useMemo(() => [...expanded].filter((p) => p.length > 0), [expanded]);
  const dirQueries = useQueries({
    queries: paths.map((p) => documentFilesQueryOptions(kbId, docId, p)),
  });
  const pages = useMemo(() => {
    const m = new Map<string, DocumentFilesPage | undefined>();
    paths.forEach((p, i) => m.set(p, dirQueries[i]?.data));
    return m;
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [paths, dirQueries.map((q) => q.dataUpdatedAt).join(',')]);

  const rows = useMemo(() => {
    if (searching) {
      return (search.data?.files ?? []).map<VisibleRow>((file) => ({ type: 'file', depth: 0, file }));
    }
    return flattenLazy(root.data, pages, expanded);
  }, [searching, search.data, root.data, pages, expanded]);

  const toggleDir = (path: string) => {
    setExpanded((prev) => {
      const next = new Set(prev);
      if (next.has(path)) next.delete(path);
      else next.add(path);
      return next;
    });
  };

  const loading = searching ? search.isLoading : root.isLoading;
  const matched = searching ? (search.data?.total_files ?? 0) : (root.data?.total_files ?? 0);

  return (
    <>
      <div className="mb-3 flex flex-wrap items-center gap-2">
        <div className="relative w-full sm:w-64">
          <Search
            className="pointer-events-none absolute left-2.5 top-1/2 size-3.5 -translate-y-1/2 text-[var(--faint)]"
            aria-hidden
          />
          <Input
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
            placeholder="搜索全部文件路径"
            aria-label="搜索全部文件路径"
            className="pl-8"
          />
        </div>
        <Button variant="ghost" size="sm" onClick={() => setExpanded(new Set())} disabled={searching}>
          收起全部
        </Button>
        <span className="text-xs text-[var(--faint)]">
          {searching
            ? `匹配 ${matched} 个文件${matched > 200 ? '（展示前 200）' : ''}`
            : `共 ${filesTotal ?? 0} 个文件 · 按目录加载`}
        </span>
      </div>
      {loading ? (
        <Skeleton className="h-40 w-full" />
      ) : (
        <VirtualTree
          rows={rows}
          expanded={expanded}
          keywordActive={searching}
          canPreview={canPreview}
          onToggleDir={toggleDir}
          onPreview={onPreview}
          emptyText={searching ? '没有匹配的文件路径。' : '当前目录为空。'}
        />
      )}
      {!searching && (root.data?.total_files ?? 0) > (root.data?.files?.length ?? 0) ? (
        <p className="mt-2 text-xs text-[var(--faint)]">
          当前目录文件较多，仅展示前 200 个；使用搜索可跨全部文件定位。
        </p>
      ) : null}
    </>
  );
}

export function FileList({
  files,
  kbId,
  docId,
  tree = false,
  lazy = false,
  filesTotal,
}: {
  files?: DocumentFileItem[] | null;
  kbId?: number;
  docId?: number;
  /** git 仓库使用目录树折叠；upload/url 保持平铺表格。 */
  tree?: boolean;
  /** 大仓库：按目录懒加载 + 虚拟滚动（DocumentDetail.files_lazy）。 */
  lazy?: boolean;
  filesTotal?: number;
}) {
  const [preview, setPreview] = useState<PreviewFileTarget | null>(null);
  const [keyword, setKeyword] = useState('');
  const [expanded, setExpanded] = useState<Set<string>>(new Set());
  const previewEnabled = useFeatureFlag('file_preview');
  const canPreview = previewEnabled && typeof kbId === 'number' && typeof docId === 'number';
  const list = useMemo(() => files ?? [], [files]);

  const filtered = useMemo(() => {
    const kw = keyword.trim().toLowerCase();
    if (!kw) return list;
    return list.filter((f) => (f.path ?? '').toLowerCase().includes(kw));
  }, [list, keyword]);

  const treeRoot = useMemo(() => buildTree(filtered), [filtered]);
  const rows = useMemo(() => {
    const out: VisibleRow[] = [];
    flattenTree(treeRoot, 0, expanded, keyword.trim().length > 0, out);
    return out;
  }, [treeRoot, expanded, keyword]);

  const openPreview = (file: DocumentFileItem) => {
    if (!file.id) return;
    setPreview({
      id: file.id,
      path: file.path ?? '',
      language: file.language,
      status: file.status,
    });
  };

  const previewButton = (file: DocumentFileItem) =>
    canPreview && file.status === 'indexed' && file.id ? (
      <Button
        variant="ghost"
        size="sm"
        aria-label={`预览 ${file.path ?? ''}`}
        onClick={() => openPreview(file)}
      >
        <Eye aria-hidden="true" />
        预览
      </Button>
    ) : null;

  const toggleDir = (path: string) => {
    setExpanded((prev) => {
      const next = new Set(prev);
      if (next.has(path)) next.delete(path);
      else next.add(path);
      return next;
    });
  };

  // 大仓库（git）：懒加载树完全替代一次性清单。
  if (tree && lazy && canPreview) {
    return (
      <>
        <LazyTreePanel
          kbId={kbId}
          docId={docId}
          canPreview={canPreview}
          onPreview={openPreview}
          filesTotal={filesTotal}
        />
        <FilePreviewDialog
          kbId={kbId}
          docId={docId}
          file={preview}
          onOpenChange={(open) => {
            if (!open) setPreview(null);
          }}
        />
      </>
    );
  }

  if (list.length === 0) {
    return (
      <EmptyState title="暂无文件清单" description="接入文档并完成摄取后，这里会展示文件清单与状态。" />
    );
  }

  return (
    <>
      {tree ? (
        <>
          <div className="mb-3 flex flex-wrap items-center gap-2">
            <div className="relative w-full sm:w-64">
              <Search
                className="pointer-events-none absolute left-2.5 top-1/2 size-3.5 -translate-y-1/2 text-[var(--faint)]"
                aria-hidden="true"
              />
              <Input
                value={keyword}
                onChange={(e) => setKeyword(e.target.value)}
                placeholder="筛选文件路径"
                aria-label="筛选文件路径"
                className="pl-8"
              />
            </div>
            <Button
              variant="ghost"
              size="sm"
              onClick={() => setExpanded(allDirPaths(treeRoot, new Set()))}
            >
              展开全部
            </Button>
            <Button variant="ghost" size="sm" onClick={() => setExpanded(new Set())}>
              收起全部
            </Button>
            <span className="text-xs text-[var(--faint)]">
              {filtered.length} / {list.length} 个文件 · 虚拟滚动
            </span>
          </div>
          <VirtualTree
            rows={rows}
            expanded={expanded}
            keywordActive={keyword.trim().length > 0}
            canPreview={canPreview}
            onToggleDir={toggleDir}
            onPreview={openPreview}
            emptyText="没有匹配的文件路径。"
          />
        </>
      ) : (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>路径</TableHead>
              <TableHead className="w-20">语言</TableHead>
              <TableHead className="w-24 text-right">大小</TableHead>
              <TableHead className="w-24">状态</TableHead>
              <TableHead>原因</TableHead>
              {canPreview ? <TableHead className="w-20 text-right">操作</TableHead> : null}
            </TableRow>
          </TableHeader>
          <TableBody>
            {list.map((f) => (
              <TableRow key={f.id}>
                <TableCell
                  className="max-w-[360px] truncate font-mono text-xs"
                  title={f.path ?? ''}
                >
                  {f.path}
                </TableCell>
                <TableCell className="text-xs text-[var(--muted)]">
                  {f.language ?? '—'}
                </TableCell>
                <TableCell className="text-right text-xs tabular-nums">
                  {formatBytes(f.size)}
                </TableCell>
                <TableCell>
                  <FileStatusBadge status={f.status} />
                </TableCell>
                <TableCell
                  className="max-w-[200px] truncate text-xs text-[var(--muted)]"
                  title={f.error ?? ''}
                >
                  {f.error ?? '—'}
                </TableCell>
                {canPreview ? (
                  <TableCell className="text-right">{previewButton(f)}</TableCell>
                ) : null}
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}

      {canPreview ? (
        <FilePreviewDialog
          kbId={kbId}
          docId={docId}
          file={preview}
          onOpenChange={(open) => {
            if (!open) setPreview(null);
          }}
        />
      ) : null}
    </>
  );
}
