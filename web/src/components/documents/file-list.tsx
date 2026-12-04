/**
 * FileList：文档详情的文件清单。
 * - 平铺模式（upload/url）：表格展示路径/语言/大小/状态/原因；
 * - 目录树模式（git）：按路径层级折叠展示，支持搜索过滤、展开/收起全部；
 * - 已索引文件提供「预览」入口。
 */

import { useMemo, useState } from 'react';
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
import { FilePreviewDialog, type PreviewFileTarget } from '@/components/documents/file-preview-dialog';
import { FileStatusBadge } from '@/components/shared/status-badge';
import { EmptyState } from '@/components/states/empty-state';
import { cn } from '@/lib/utils';
import type { components } from '@/api/schema';

type DocumentFileItem = components['schemas']['service.DocumentFileItem'];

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

export function FileList({
  files,
  kbId,
  docId,
  tree = false,
}: {
  files?: DocumentFileItem[] | null;
  kbId?: number;
  docId?: number;
  /** git 仓库使用目录树折叠；upload/url 保持平铺表格。 */
  tree?: boolean;
}) {
  const [preview, setPreview] = useState<PreviewFileTarget | null>(null);
  const [keyword, setKeyword] = useState('');
  const [expanded, setExpanded] = useState<Set<string>>(new Set());
  const canPreview = typeof kbId === 'number' && typeof docId === 'number';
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

  if (list.length === 0) {
    return (
      <EmptyState title="暂无文件清单" description="接入文档并完成摄取后，这里会展示文件清单与状态。" />
    );
  }

  const toggleDir = (path: string) => {
    setExpanded((prev) => {
      const next = new Set(prev);
      if (next.has(path)) next.delete(path);
      else next.add(path);
      return next;
    });
  };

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

  return (
    <>
      {tree ? (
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
            {filtered.length} / {list.length} 个文件
          </span>
        </div>
      ) : null}

      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>路径</TableHead>
            <TableHead className="w-20">语言</TableHead>
            <TableHead className="w-24 text-right">大小</TableHead>
            <TableHead className="w-24">状态</TableHead>
            {tree ? null : <TableHead>原因</TableHead>}
            {canPreview ? <TableHead className="w-20 text-right">操作</TableHead> : null}
          </TableRow>
        </TableHeader>
        <TableBody>
          {tree
            ? rows.map((row) => {
                if (row.type === 'dir') {
                  const open = keyword.trim().length > 0 || expanded.has(row.path);
                  const FolderIcon = open ? FolderOpen : Folder;
                  return (
                    <TableRow
                      key={`dir:${row.path}`}
                      className="cursor-pointer hover:bg-[var(--hover-bg)]"
                      onClick={() => toggleDir(row.path)}
                    >
                      <TableCell colSpan={canPreview ? 5 : 4}>
                        <span
                          className="flex items-center gap-1.5 font-mono text-xs"
                          style={{ paddingLeft: row.depth * 16 }}
                        >
                          <ChevronRight
                            className={cn(
                              'size-3.5 shrink-0 text-[var(--faint)] transition-transform',
                              open && 'rotate-90',
                            )}
                            aria-hidden="true"
                          />
                          <FolderIcon className="size-3.5 shrink-0 text-[var(--muted)]" aria-hidden="true" />
                          <span className="font-medium text-[var(--foreground)]">{row.name}/</span>
                          <span className="text-[var(--faint)]">{row.total} 个文件</span>
                        </span>
                      </TableCell>
                    </TableRow>
                  );
                }
                const file = row.file;
                return (
                  <TableRow key={`file:${file.id ?? file.path}`}>
                    <TableCell
                      className="max-w-[420px] truncate font-mono text-xs"
                      title={file.path ?? ''}
                    >
                      <span
                        className="flex items-center gap-1.5"
                        style={{ paddingLeft: row.depth * 16 + 18 }}
                      >
                        <FileCode className="size-3.5 shrink-0 text-[var(--faint)]" aria-hidden="true" />
                        <span className="truncate">{file.path?.split('/').pop()}</span>
                      </span>
                    </TableCell>
                    <TableCell className="text-xs text-[var(--muted)]">
                      {file.language ?? '—'}
                    </TableCell>
                    <TableCell className="text-right text-xs tabular-nums">
                      {formatBytes(file.size)}
                    </TableCell>
                    <TableCell>
                      <FileStatusBadge status={file.status} />
                    </TableCell>
                    {canPreview ? (
                      <TableCell className="text-right">{previewButton(file)}</TableCell>
                    ) : null}
                  </TableRow>
                );
              })
            : list.map((f) => (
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

      {tree && rows.length === 0 ? (
        <p className="py-6 text-center text-sm text-[var(--faint)]">没有匹配的文件路径。</p>
      ) : null}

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
