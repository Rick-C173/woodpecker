/**
 * 知识库列表页（F3）：GET /kbs 三态 + 建库/编辑库（管理员，KB_001 提示但不阻止）+
 * 删库（管理员，输入库名确认）。卡片展示名称/描述/文档数/角色徽标/相对更新时间。
 */

import { useEffect, useState } from 'react';
import { Link, useNavigate, useSearchParams } from 'react-router-dom';
import { useForm } from 'react-hook-form';
import { zodResolver } from '@hookform/resolvers/zod';
import { z } from 'zod';
import { toast } from 'sonner';
import { FolderKanban, Globe2, MessageCircle, Pencil, Plus, Search, Trash2 } from 'lucide-react';
import { QueryBoundary } from '@/components/states/query-boundary';
import { EmptyState } from '@/components/states/empty-state';
import { PageHeader } from '@/components/shared/page-header';
import { RoleBadge } from '@/components/shared/role-badge';
import { ConfirmDialog } from '@/components/shared/confirm-dialog';
import { Button, buttonVariants } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Textarea } from '@/components/ui/textarea';
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog';
import { Skeleton } from '@/components/ui/skeleton';
import { KbAvatar } from '@/components/shared/kb-avatar';
import { KbIconEditor } from '@/components/shared/kb-icon-editor';
import { fromNow } from '@/lib/time';
import { useAuth } from '@/hooks/use-auth';
import { useCreateKb, useDeleteKb, useKbsList, useUpdateKb } from '@/hooks/use-kbs';
import type { components } from '@/api/schema';

type KBItem = components['schemas']['service.KBItem'];

const kbFormSchema = z.object({
  name: z.string().min(1, '请输入知识库名称').max(50, '名称不超过 50 字符'),
  description: z.string().max(500, '描述不超过 500 字符').optional(),
  visibility: z.enum(['1', '2']),
});

type KbFormValues = z.infer<typeof kbFormSchema>;

/** 建库/编辑库共用表单 dialog；KB_001 toast 提示但不关闭不阻止。 */
function KbFormDialog({
  open,
  onOpenChange,
  editing,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** 编辑目标；null = 新建 */
  editing: KBItem | null;
}) {
  const createKb = useCreateKb();
  const updateKb = useUpdateKb(editing?.id ?? 0);

  const form = useForm<KbFormValues>({
    resolver: zodResolver(kbFormSchema),
    defaultValues: { name: '', description: '', visibility: '1' },
  });

  // dialog 每次打开时按目标回填
  const [lastOpen, setLastOpen] = useState(false);
  if (open !== lastOpen) {
    setLastOpen(open);
    if (open) {
      form.reset({
        name: editing?.name ?? '',
        description: editing?.description ?? '',
        visibility: String(editing?.visibility ?? 1) === '2' ? '2' : '1',
      });
    }
  }

  const onSubmit = form.handleSubmit(async (values) => {
    try {
      if (editing) {
        await updateKb.mutateAsync({
          name: values.name,
          description: values.description || undefined,
          visibility: Number(values.visibility),
        });
        toast.success('知识库已更新');
      } else {
        await createKb.mutateAsync({
          name: values.name,
          description: values.description || undefined,
          visibility: Number(values.visibility),
        });
        toast.success('知识库已创建');
      }
      onOpenChange(false);
    } catch (e) {
      // KB_001 名称重复：提示但不阻止（保留表单继续编辑）
      toast.error(e instanceof Error ? e.message : '保存失败，请稍后重试');
    }
  });

  const submitting = createKb.isPending || updateKb.isPending;

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>{editing ? '编辑知识库' : '新建知识库'}</DialogTitle>
          <DialogDescription>
            {editing ? '名称同账号内唯一，不超过 50 字符。' : '创建后可在库内接入 Git 仓库、上传文件或接入网页。'}
          </DialogDescription>
        </DialogHeader>

        <form className="space-y-4" onSubmit={onSubmit} noValidate>
          <div className="space-y-1.5">
            <Label htmlFor="kb-name">名称 *</Label>
            <Input id="kb-name" placeholder="如：订单服务知识库" {...form.register('name')} />
            {form.formState.errors.name ? (
              <p className="text-xs text-[var(--destructive)]">
                {form.formState.errors.name.message}
              </p>
            ) : null}
          </div>

          <div className="space-y-1.5">
            <Label htmlFor="kb-desc">描述</Label>
            <Textarea
              id="kb-desc"
              rows={3}
              placeholder="一句话说明这个库的用途（可选）"
              {...form.register('description')}
            />
          </div>

          <div className="space-y-1.5">
            <Label htmlFor="kb-visibility">可见性</Label>
            <Select value={form.watch('visibility')} onValueChange={(v) => form.setValue('visibility', v as '1' | '2')}>
              <SelectTrigger id="kb-visibility">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="1">私有 —— 仅成员可见</SelectItem>
                <SelectItem value="2">全员可见 —— 登录用户可浏览与问答（只读）</SelectItem>
              </SelectContent>
            </Select>
            <p className="text-xs text-[var(--faint)]">
              全员可见适合公司规范、新人指南等共享内容；写操作仍按成员角色控制。
            </p>
          </div>

          {editing ? (
            <div className="space-y-1.5">
              <Label>图标</Label>
              <KbIconEditor key={editing.id} kbId={editing.id as number} name={editing.name} icon={editing.icon} />
            </div>
          ) : null}

          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)} disabled={submitting}>
              取消
            </Button>
            <Button type="submit" disabled={submitting}>
              {submitting ? '保存中…' : editing ? '保存' : '创建'}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

export function KbsPage() {
  const { user } = useAuth();
  const isAdmin = user?.is_admin ?? false;
  const navigate = useNavigate();
  const [searchParams, setSearchParams] = useSearchParams();
  const list = useKbsList();

  const [formOpen, setFormOpen] = useState(searchParams.get('new') === '1');
  const [editing, setEditing] = useState<KBItem | null>(null);
  const [deleting, setDeleting] = useState<KBItem | null>(null);
  const deleteKb = useDeleteKb();

  // 顶栏全局新建入口：/kbs?new=1 自动打开新建弹窗
  useEffect(() => {
    if (searchParams.get('new') === '1') {
      setEditing(null);
      setFormOpen(true);
    }
  }, [searchParams]);

  const handleFormOpenChange = (open: boolean) => {
    setFormOpen(open);
    if (!open && searchParams.get('new')) {
      const next = new URLSearchParams(searchParams);
      next.delete('new');
      setSearchParams(next, { replace: true });
    }
  };

  // P1-6：客户端搜索 / 可见性筛选 / 排序（列表规模增长后可定位目标库）
  const [kw, setKw] = useState('');
  const [visFilter, setVisFilter] = useState<'all' | '1' | '2'>('all');
  const [sortBy, setSortBy] = useState<'updated' | 'name'>('updated');

  const openCreate = () => {
    setEditing(null);
    setFormOpen(true);
  };

  const openEdit = (kb: KBItem) => {
    setEditing(kb);
    setFormOpen(true);
  };

  return (
    <div className="w-full px-4 py-5 sm:px-8 sm:py-7">
      <PageHeader
        title="知识库"
        description={
          list.data
            ? `你有权限访问 ${list.data.length} 个知识库${
                list.data.some((kb) => kb.visibility === 2)
                  ? `（含 ${list.data.filter((kb) => kb.visibility === 2).length} 个全员可见）`
                  : ''
              }`
            : '按成员授权访问；管理员可见全部库。'
        }
        actions={
          isAdmin ? (
            <Button onClick={openCreate}>
              <Plus aria-hidden="true" />
              新建知识库
            </Button>
          ) : null
        }
      />

      {/* 工具条：搜索 / 可见性 / 排序 */}
      <div className="mb-4 flex flex-wrap items-center gap-2">
        <div className="relative w-full sm:w-64">
          <Search
            className="pointer-events-none absolute left-2.5 top-1/2 size-3.5 -translate-y-1/2 text-[var(--faint)]"
            aria-hidden="true"
          />
          <Input
            value={kw}
            onChange={(e) => setKw(e.target.value)}
            placeholder="搜索知识库名称或描述"
            aria-label="搜索知识库"
            className="pl-8"
            data-testid="kb-search-input"
          />
        </div>
        <Select value={visFilter} onValueChange={(v) => setVisFilter(v as 'all' | '1' | '2')}>
          <SelectTrigger className="w-36" aria-label="可见性筛选">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="all">全部可见性</SelectItem>
            <SelectItem value="1">私有</SelectItem>
            <SelectItem value="2">全员可见</SelectItem>
          </SelectContent>
        </Select>
        <Select value={sortBy} onValueChange={(v) => setSortBy(v as 'updated' | 'name')}>
          <SelectTrigger className="w-32" aria-label="排序方式">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="updated">最近更新</SelectItem>
            <SelectItem value="name">名称</SelectItem>
          </SelectContent>
        </Select>
      </div>

      <QueryBoundary
        query={list}
        skeleton={
          <div className="grid grid-cols-[repeat(auto-fill,minmax(280px,1fr))] gap-4">
            {Array.from({ length: 6 }, (_, i) => (
              <Skeleton key={i} className="h-36 w-full" />
            ))}
          </div>
        }
        empty={
          <EmptyState
            icon={FolderKanban}
            title={isAdmin ? '还没有知识库，创建第一个吧' : '还没有可访问的知识库'}
            description={
              isAdmin
                ? '创建知识库后即可接入代码仓库、文档与网页。'
                : '被授权或全员可见的知识库会出现在这里。'
            }
            action={isAdmin ? { label: '新建知识库', onClick: openCreate } : undefined}
          />
        }
      >
        {(items) => {
          const kwLower = kw.trim().toLowerCase();
          const filtered = items.filter((kb) => {
            if (visFilter !== 'all' && String(kb.visibility ?? 1) !== visFilter) return false;
            if (!kwLower) return true;
            return (
              (kb.name ?? '').toLowerCase().includes(kwLower) ||
              (kb.description ?? '').toLowerCase().includes(kwLower)
            );
          });
          const sorted = [...filtered].sort((a, b) => {
            if (sortBy === 'name') return (a.name ?? '').localeCompare(b.name ?? '', 'zh-Hans-CN');
            return (b.updated_at ?? '').localeCompare(a.updated_at ?? '');
          });
          if (items.length > 0 && sorted.length === 0) {
            return (
              <EmptyState
                icon={FolderKanban}
                title="没有匹配的知识库"
                description="换个关键词，或清空可见性筛选试试。"
              />
            );
          }
          return (
            <div className="grid grid-cols-[repeat(auto-fill,minmax(280px,1fr))] gap-4">
              {sorted.map((kb) => (
                <div
                  key={kb.id}
                  className="kb-card group cursor-pointer"
                  onClick={() => navigate(`/kbs/${kb.id}`)}
                  data-testid="kb-card"
                >
                  {/* 标题行只留 avatar + name：名称为语义链接（键盘可达），整卡点击仅指针便捷入口 */}
                  <div className="flex items-start gap-3">
                    <KbAvatar kbId={kb.id} name={kb.name} icon={kb.icon} size={40} />
                    <h2 className="line-clamp-2 min-w-0 flex-1 text-[15px] font-semibold leading-snug" title={kb.name ?? ''}>
                      <Link
                        to={`/kbs/${kb.id}`}
                        className="hover:underline"
                        onClick={(e) => e.stopPropagation()}
                      >
                        {kb.name}
                      </Link>
                    </h2>
                  </div>
                  <p className="mt-2.5 line-clamp-2 min-h-10 text-[13px] text-[var(--muted)]">
                    {kb.description || '暂无描述'}
                  </p>
                  <div className="mt-3 flex flex-wrap items-center gap-2 text-xs text-[var(--faint)]">
                    <RoleBadge role={kb.my_role} />
                    {kb.visibility === 2 ? (
                      <span
                        className="inline-flex items-center gap-1 rounded-full border border-dashed border-[var(--border)] px-2 py-0.5 font-medium"
                        title="全员可见：登录用户可浏览与问答（只读）"
                      >
                        <Globe2 className="size-3" aria-hidden="true" />
                        全员可见
                      </span>
                    ) : null}
                    <span>{kb.document_count ?? 0} 个文档</span>
                    <span aria-hidden="true">·</span>
                    <span>{fromNow(kb.updated_at) || '—'}</span>
                  </div>
                  <div className="mt-3 flex flex-wrap items-center gap-1 border-t border-[var(--border)] pt-2">
                    {/* 核心任务入口：所有用户都可直接向该库提问 */}
                    <Link
                      to={`/chat?kb=${kb.id}`}
                      onClick={(e) => e.stopPropagation()}
                      aria-label={`向「${kb.name ?? ''}」提问`}
                      className={buttonVariants({ size: 'sm' })}
                    >
                      <MessageCircle aria-hidden="true" />
                      提问
                    </Link>
                    {isAdmin ? (
                      /* 管理操作常驻（P1-1）：不依赖 hover，触屏/键盘可达 */
                      <div className="ml-auto flex items-center gap-1">
                        <Button
                          variant="ghost"
                          size="sm"
                          onClick={(e) => {
                            e.stopPropagation();
                            openEdit(kb);
                          }}
                        >
                          <Pencil aria-hidden="true" />
                          编辑
                        </Button>
                        <Button
                          variant="ghost"
                          size="sm"
                          className="text-[var(--destructive)]"
                          onClick={(e) => {
                            e.stopPropagation();
                            setDeleting(kb);
                          }}
                        >
                          <Trash2 aria-hidden="true" />
                          删除
                        </Button>
                      </div>
                    ) : null}
                  </div>
                </div>
              ))}
            </div>
          );
        }}
      </QueryBoundary>

      <KbFormDialog open={formOpen} onOpenChange={handleFormOpenChange} editing={editing} />

      <ConfirmDialog
        open={deleting !== null}
        onOpenChange={(open) => {
          if (!open) setDeleting(null);
        }}
        title="删除知识库"
        description={`将级联删除「${deleting?.name ?? ''}」内的全部文档、分块、会话与反馈，不可恢复。`}
        confirmLabel="删除"
        confirmName={deleting?.name}
        confirmNameHint={`输入「${deleting?.name ?? ''}」以确认删除`}
        busy={deleteKb.isPending}
        onConfirm={() => {
          if (deleting?.id === undefined) return;
          deleteKb.mutate(deleting.id, {
            onSuccess: () => {
              toast.success('知识库已删除');
              setDeleting(null);
            },
            onError: (e) => toast.error(e instanceof Error ? e.message : '删除失败，请稍后重试'),
          });
        }}
      />
    </div>
  );
}
