/**
 * 知识库详情页（F3/F4）：头部信息 + Tab（文档列表 / 成员管理[管理员或库管理者]）。
 * - 文档 tab：接入按钮（编辑者+）+ DocumentTable（3s 轮询自动启停）
 * - 成员 tab：成员列表、添加用户（user_id + role）、改角色、移除（二次确认）
 * - 非成员访问（后端 404 NOT_FOUND，R6 不可见原则）→ EmptyState「知识库不存在或无权访问」
 * 删库入口统一在列表页（输入库名确认），详情页不重复提供。
 */

import { useEffect, useState } from 'react';
import { Link, useNavigate, useParams, useSearchParams } from 'react-router-dom';
import { useForm } from 'react-hook-form';
import { zodResolver } from '@hookform/resolvers/zod';
import { z } from 'zod';
import { toast } from 'sonner';
import { FolderOpen, Globe2, ImageUp, MessageCircle, Plus, Search, Trash2, Users } from 'lucide-react';
import { QueryBoundary } from '@/components/states/query-boundary';
import { EmptyState } from '@/components/states/empty-state';
import { Skeleton } from '@/components/ui/skeleton';
import { RoleBadge } from '@/components/shared/role-badge';
import { KbAvatar } from '@/components/shared/kb-avatar';
import { KbIconEditor } from '@/components/shared/kb-icon-editor';
import { useAuth } from '@/hooks/use-auth';
import { ConfirmDialog } from '@/components/shared/confirm-dialog';
import { DocumentTable } from '@/components/documents/document-table';
import { KbModelConfigTab } from '@/components/shared/kb-model-config-tab';
import { useGroupsList, useGrantGroup, useKBGroupRoles, useRevokeGroup, useUpdateGroupRole } from '@/hooks/use-groups';

type KBGroupRoleItem = components['schemas']['service.KBGroupRoleItem'];
import { IngestWizard } from '@/components/documents/ingest-wizard';
import { Button, buttonVariants } from '@/components/ui/button';
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select';
import { Input } from '@/components/ui/input';
import { NativeSelect } from '@/components/ui/native-select';
import { Label } from '@/components/ui/label';
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog';
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { ApiError } from '@/lib/errors';
import { KB_ROLES, ROLE_LABELS } from '@/lib/role';
import { pushRecentKb } from '@/lib/recent-kbs';
import { fromNow } from '@/lib/time';
import { cn } from '@/lib/utils';
import { useDeleteKb, useKbDetail, useUpdateKb } from '@/hooks/use-kbs';
import { useRole } from '@/hooks/use-role';
import {
  useDocumentsList,
  type DocumentPage,
} from '@/hooks/use-documents';
import {
  useAddMember,
  useMembers,
  useRemoveMember,
  useUpdateMemberRole,
  type MemberRole,
} from '@/hooks/use-members';
import type { components } from '@/api/schema';
import { useConversations } from '@/hooks/use-chat';

type KBItem = components['schemas']['service.KBItem'];

type KBMemberItem = components['schemas']['service.KBMemberItem'];

/* ------------------------------ 成员管理 Tab ------------------------------ */

/** 成员角色下拉（R6：owner=管理者 editor=编辑者 member=成员）。 */
function RoleSelect({
  value,
  disabled,
  onChange,
}: {
  value: string;
  disabled?: boolean;
  onChange: (role: MemberRole) => void;
}) {
  return (
    <NativeSelect
      selectSize="sm"
      value={value}
      disabled={disabled}
      aria-label="成员角色"
      onChange={(e) => onChange(e.target.value as MemberRole)}
    >
      {KB_ROLES.map((r) => (
        <option key={r} value={r}>
          {ROLE_LABELS[r]}
        </option>
      ))}
    </NativeSelect>
  );
}

/** 添加成员 dialog：user_id + role。 */
function AddMemberDialog({
  open,
  onOpenChange,
  kbId,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  kbId: number;
}) {
  const addMember = useAddMember(kbId);
  const [error, setError] = useState<string | null>(null);

  const schema = z.object({
    user_id: z.coerce.number().int().positive('请输入合法的用户 ID'),
    role: z.enum(['owner', 'editor', 'member']),
  });

  const form = useForm<{ user_id: number; role: MemberRole }>({
    resolver: zodResolver(schema),
    defaultValues: { user_id: 0, role: 'member' },
  });

  const onSubmit = form.handleSubmit(async (values) => {
    setError(null);
    try {
      await addMember.mutateAsync(values);
      toast.success('成员已添加');
      onOpenChange(false);
      form.reset({ user_id: 0, role: 'member' });
    } catch (e) {
      // 409 已是成员 / 404 用户不存在 → errors 文案或后端 message
      setError(e instanceof Error ? e.message : '添加失败，请稍后重试');
    }
  });

  const submitting = addMember.isPending;
  const errors = form.formState.errors;

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-sm">
        <DialogHeader>
          <DialogTitle>添加成员</DialogTitle>
          <DialogDescription>按用户 ID 添加并指派库内角色。</DialogDescription>
        </DialogHeader>
        <form className="space-y-4" onSubmit={onSubmit} noValidate>
          <div className="space-y-1.5">
            <Label htmlFor="member-uid">用户 ID *</Label>
            <Input
              id="member-uid"
              type="number"
              min={1}
              placeholder="用户 ID（管理后台用户列表可查）"
              {...form.register('user_id')}
            />
            {errors.user_id ? (
              <p className="text-xs text-[var(--destructive)]">{errors.user_id.message}</p>
            ) : null}
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="member-role">角色</Label>
            <NativeSelect
              id="member-role"
              className="w-full"
              {...form.register('role')}
            >
              {KB_ROLES.map((r) => (
                <option key={r} value={r}>
                  {ROLE_LABELS[r]}（{r}）
                </option>
              ))}
            </NativeSelect>
          </div>
          {error ? (
            <p className="rounded-[var(--radius)] bg-[var(--destructive-soft)] px-3 py-2 text-xs text-[var(--destructive)]">
              {error}
            </p>
          ) : null}
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
              取消
            </Button>
            <Button type="submit" disabled={submitting}>
              {submitting ? '添加中…' : '添加'}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

/** 成员管理 Tab（管理员或库管理者可见；owner 不能变更/移除自己）。 */
function MembersTab({ kbId }: { kbId: number }) {
  const members = useMembers(kbId);
  const updateRole = useUpdateMemberRole(kbId);
  const removeMember = useRemoveMember(kbId);
  const { user } = useAuth();
  const [removing, setRemoving] = useState<KBMemberItem | null>(null);
  const [addOpen, setAddOpen] = useState(false);

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between">
        <p className="text-sm text-[var(--muted)]">
          管理者可删改内容并授权成员，编辑者可补充内容，成员只读（R6）。
        </p>
        <Button onClick={() => setAddOpen(true)}>
          <Plus aria-hidden="true" />
          添加成员
        </Button>
      </div>

      <QueryBoundary
        query={members}
        skeleton={<div className="panel space-y-2"><Skeleton className="h-10 w-full" /><Skeleton className="h-10 w-full" /><Skeleton className="h-10 w-full" /></div>}
        empty={
          <EmptyState
            icon={Users}
            title="暂无成员"
            description="点击「添加成员」授权用户访问本库。"
          />
        }
      >
        {(items) => (
          <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>成员</TableHead>
                  <TableHead className="w-24">用户 ID</TableHead>
                  <TableHead className="w-32">角色</TableHead>
                  <TableHead className="w-36">加入时间</TableHead>
                  <TableHead className="w-24 text-right">操作</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {items.map((m) => {
                  // owner 不能变更/移除自己的角色（R6 扩展保护，后端同样拦截）
                  const isSelf = user?.user_id !== undefined && m.user_id === user.user_id;
                  return (
                  <TableRow key={m.user_id}>
                    <TableCell className="font-medium">
                      {/* 昵称优先，未设置回退登录名；登录名以小字保留（唯一标识） */}
                      <span className="block">{m.display_name || m.username}</span>
                      <span className="block font-mono text-[11px] font-normal text-[var(--faint)]">
                        {m.username}
                        {isSelf ? <span className="ml-1.5">（我）</span> : null}
                      </span>
                    </TableCell>
                  <TableCell className="tabular-nums">{m.user_id}</TableCell>
                  <TableCell>
                    <RoleSelect
                      value={m.role ?? 'member'}
                      disabled={updateRole.isPending || isSelf}
                      onChange={(role) => {
                        updateRole.mutate(
                          { userId: m.user_id as number, role },
                          {
                            onSuccess: () => toast.success('角色已更新'),
                            onError: (e) =>
                              toast.error(e instanceof Error ? e.message : '角色变更失败'),
                          },
                        );
                      }}
                    />
                  </TableCell>
                  <TableCell className="text-xs text-[var(--muted)]">
                    {fromNow(m.created_at) || '—'}
                  </TableCell>
                  <TableCell className="text-right">
                    <Button
                      variant="ghost"
                      size="sm"
                      className="text-[var(--destructive)]"
                      disabled={removeMember.isPending || isSelf}
                      onClick={() => setRemoving(m)}
                    >
                      <Trash2 aria-hidden="true" />
                      移除
                    </Button>
                  </TableCell>
                </TableRow>
                );
              })}
            </TableBody>
          </Table>
        )}
      </QueryBoundary>

      <AddMemberDialog open={addOpen} onOpenChange={setAddOpen} kbId={kbId} />

      {/* 组授权区块（FR-18） */}
      <GroupGrantsSection kbId={kbId} />

      <ConfirmDialog
        open={removing !== null}
        onOpenChange={(open) => {
          if (!open) setRemoving(null);
        }}
        title="移除成员"
        description={`将移除「${removing?.username ?? ''}」对本库的访问，其历史会话保留但立即失访。`}
        confirmLabel="移除"
        busy={removeMember.isPending}
        onConfirm={() => {
          if (removing?.user_id === undefined) return;
          removeMember.mutate(removing.user_id, {
            onSuccess: () => {
              toast.success('成员已移除');
              setRemoving(null);
            },
            onError: (e) => toast.error(e instanceof Error ? e.message : '移除失败'),
          });
        }}
      />
    </div>
  );
}

/* ------------------------------ 组授权区块（FR-18） ------------------------------ */

/** 组授权：列表（组名/角色）+ 授权（组下拉 + 角色下拉）+ 变更/撤销。 */
function GroupGrantsSection({ kbId }: { kbId: number }) {
  const grants = useKBGroupRoles(kbId);
  const groupsQ = useGroupsList();
  const grant = useGrantGroup();
  const updateRole = useUpdateGroupRole();
  const revoke = useRevokeGroup();
  const [groupId, setGroupId] = useState('');
  const [role, setRole] = useState('member');
  // 撤销确认
  const [revoking, setRevoking] = useState<KBGroupRoleItem | null>(null);

  const items = grants.data ?? [];
  // 只能授权未授权的组
  const grantedIds = new Set(items.map((g) => g.group_id));
  const availableGroups = (groupsQ.data ?? []).filter((g) => !grantedIds.has(g.id));

  const handleGrant = () => {
    if (!groupId) return;
    grant.mutate(
      { kbId, groupId: Number(groupId), role },
      {
        onSuccess: () => {
          toast.success('组授权成功');
          setGroupId('');
        },
        onError: (e) => toast.error(e instanceof Error ? e.message : '组授权失败'),
      },
    );
  };

  return (
    <section className="rounded-lg border border-[var(--border)] p-4">
      <div className="mb-3 flex items-center justify-between gap-3">
        <div>
          <h3 className="text-sm font-semibold">组授权</h3>
          <p className="text-xs text-[var(--faint)]">
            组内成员按组角色访问本库（有效角色取直接授权与组授权的最高者）。
          </p>
        </div>
      </div>

      <div className="mb-3 flex flex-wrap items-center gap-2">
        <Select value={groupId} onValueChange={setGroupId}>
          <SelectTrigger className="w-52" aria-label="选择用户组">
            <SelectValue placeholder="选择用户组" />
          </SelectTrigger>
          <SelectContent>
            {availableGroups.map((g) => (
              <SelectItem key={g.id} value={String(g.id)}>
                {g.name}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <Select value={role} onValueChange={setRole}>
          <SelectTrigger className="w-36" aria-label="组角色">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="owner">管理者</SelectItem>
            <SelectItem value="editor">编辑者</SelectItem>
            <SelectItem value="member">成员</SelectItem>
          </SelectContent>
        </Select>
        <Button size="sm" onClick={handleGrant} disabled={!groupId || grant.isPending}>
          {grant.isPending ? '授权中…' : '授权'}
        </Button>
      </div>

      {items.length === 0 ? (
        <p className="py-2 text-center text-sm text-[var(--faint)]">暂无组授权</p>
      ) : (
        <div className="divide-y divide-[var(--border)] rounded-md border border-[var(--border)]">
          {items.map((g) => (
            <div key={g.group_id} className="flex items-center justify-between gap-3 px-3 py-2">
              <span className="text-sm font-medium">{g.name}</span>
              <div className="flex items-center gap-2">
                <RoleSelect
                  value={g.role ?? 'member'}
                  disabled={updateRole.isPending}
                  onChange={(r) =>
                    updateRole.mutate(
                      { kbId, groupId: g.group_id ?? 0, role: r },
                      {
                        onSuccess: () => toast.success('组角色已更新'),
                        onError: (e) => toast.error(e instanceof Error ? e.message : '变更失败'),
                      },
                    )
                  }
                />
                <Button
                  variant="ghost"
                  size="sm"
                  className="text-[var(--destructive)]"
                  disabled={revoke.isPending}
                  onClick={() => setRevoking(g)}
                >
                  <Trash2 aria-hidden="true" />
                  撤销
                </Button>
              </div>
            </div>
          ))}
        </div>
      )}

      <ConfirmDialog
        open={revoking !== null}
        onOpenChange={(open) => {
          if (!open) setRevoking(null);
        }}
        title="撤销组授权"
        description={`将撤销组「${revoking?.name ?? ''}」对本库的授权，组内成员立即失去本库访问。`}
        confirmLabel="撤销"
        busy={revoke.isPending}
        onConfirm={() => {
          if (!revoking) return;
          revoke.mutate(
            { kbId, groupId: revoking.group_id ?? 0 },
            {
              onSuccess: () => {
                toast.success('组授权已撤销');
                setRevoking(null);
              },
              onError: (e) => toast.error(e instanceof Error ? e.message : '撤销失败'),
            },
          );
        }}
      />
    </section>
  );
}

/* ------------------------------ 文档列表 Tab ------------------------------ */

/** 文档列表 Tab（复用 DocumentTable；接入入口按钮按 R6 控制）。 */
function DocumentsTab({
  kbId,
  mayIngest,
  mayManageContent,
  onWizard,
}: {
  kbId: number;
  mayIngest: boolean;
  mayManageContent: boolean;
  onWizard: () => void;
}) {
  const [page, setPage] = useState(1);
  const list = useDocumentsList(kbId, { page });

  return (
    <div className="space-y-4">
      <QueryBoundary
        query={list}
        skeleton={<div className="panel space-y-3"><Skeleton className="h-7 w-1/3" /><Skeleton className="h-14 w-full" /><Skeleton className="h-14 w-full" /><Skeleton className="h-14 w-full" /></div>}
        empty={
          <EmptyState
            icon={FolderOpen}
            title="还没有接入任何知识源"
            description={
              mayIngest
                ? '接入 Git 仓库、上传文件或接入网页，状态就绪后即可检索与问答。'
                : '请联系具备编辑权限的成员接入知识源。'
            }
            action={mayIngest ? { label: '接入知识源', onClick: onWizard } : undefined}
          />
        }
      >
        {(data: DocumentPage) => (
          <>
            <DocumentTable
              kbId={kbId}
              documents={data.items}
              mayIngest={mayIngest}
              mayManageContent={mayManageContent}
            />
            {data.total > data.page_size ? (
              <div className="flex items-center justify-end gap-2 text-sm text-[var(--muted)]">
                <Button
                  variant="outline"
                  size="sm"
                  disabled={page <= 1}
                  onClick={() => setPage((p) => Math.max(1, p - 1))}
                >
                  上一页
                </Button>
                <span className="tabular-nums">
                  第 {data.page} / {Math.max(1, Math.ceil(data.total / data.page_size))} 页 · 共{' '}
                  {data.total} 条
                </span>
                <Button
                  variant="outline"
                  size="sm"
                  disabled={data.page >= Math.ceil(data.total / data.page_size)}
                  onClick={() => setPage((p) => p + 1)}
                >
                  下一页
                </Button>
              </div>
            ) : null}
          </>
        )}
      </QueryBoundary>
    </div>
  );
}

/* ------------------------------ 概览 Tab（v3） ------------------------------ */

const DOC_STATUS_META: Record<string, { label: string; cls: string }> = {
  ready: { label: '已就绪', cls: 'bg-[var(--success-weak)] text-[var(--success-text)]' },
  processing: { label: '处理中', cls: 'bg-[var(--info-bg)] text-[var(--info-text)]' },
  pending: { label: '待处理', cls: 'bg-[var(--muted-bg)] text-[var(--muted-foreground)]' },
  failed: { label: '失败', cls: 'bg-[var(--destructive-soft)] text-[var(--destructive)]' },
};

/** 概览：快速提问 + 文档状态分布 + 最近会话；右列库信息卡。 */
function OverviewPane({ kb, mayIngest, onWizard }: { kb: KBItem; mayIngest: boolean; onWizard: () => void }) {
  const navigate = useNavigate();
  const kbId = kb.id ?? 0;
  const [q, setQ] = useState('');
  const docs = useDocumentsList(kbId, { page: 1 });
  const conversations = useConversations(kbId);
  const docItems = docs.data?.items ?? [];
  const statusCount = (s: string) => docItems.filter((d) => d.status === s).length;
  const total = docItems.length;
  const pct = (n: number) => (total === 0 ? 0 : Math.round((n / total) * 100));
  const readyN = statusCount('ready');
  const procN = statusCount('processing');
  const pendN = statusCount('pending');
  const failN = statusCount('failed');

  return (
    <div className="grid gap-7 md:grid-cols-[minmax(0,1.6fr)_minmax(0,1fr)]">
      <div className="min-w-0">
        <section>
          <h3 className="mb-3 text-[13px] font-bold tracking-wide text-[var(--faint)]">快速提问</h3>
          <div className="flex gap-2">
            <input
              value={q}
              onChange={(e) => setQ(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === 'Enter' && q.trim()) navigate(`/chat?kb=${kbId}`, { state: { prompt: q.trim() } });
              }}
              placeholder={`向「${kb.name ?? ''}」提问，Enter 发送…`}
              aria-label="向本库提问"
              className="h-9 min-w-0 flex-1 rounded-[10px] border border-[var(--line-strong)] bg-[var(--surface)] px-3 text-sm outline-none focus:border-[var(--brand)]"
            />
            <Button onClick={() => q.trim() && navigate(`/chat?kb=${kbId}`, { state: { prompt: q.trim() } })}>
              提问
            </Button>
          </div>
        </section>

        <section className="mt-7">
          <h3 className="mb-3 text-[13px] font-bold tracking-wide text-[var(--faint)]">文档状态</h3>
          <QueryBoundary
            query={docs}
            skeleton={<Skeleton className="h-20 w-full" />}
            empty={
              mayIngest ? (
                <EmptyState
                  icon={FolderOpen}
                  title="还没有接入任何知识源"
                  description="接入 Git 仓库、上传文件或接入网页后即可检索与问答。"
                  action={{ label: '接入知识源', onClick: onWizard }}
                />
              ) : (
                <p className="py-2 text-sm text-[var(--faint)]">暂无文档</p>
              )
            }
          >
            {() => (
              <>
                <div className="mb-3 flex flex-wrap items-center gap-2.5 text-[12.5px]">
                  <span className={cn('badge', DOC_STATUS_META.ready.cls)}>已就绪 {readyN}</span>
                  <span className={cn('badge', DOC_STATUS_META.processing.cls)}>处理中 {procN}</span>
                  <span className={cn('badge', DOC_STATUS_META.pending.cls)}>待处理 {pendN}</span>
                  <span className={cn('badge', DOC_STATUS_META.failed.cls)}>失败 {failN}</span>
                  <div className="flex min-w-24 flex-1 overflow-hidden rounded-full bg-[var(--surface-2)]" aria-hidden="true">
                    <i className="h-2 bg-[var(--success)]" style={{ width: `${pct(readyN)}%` }} />
                    <i className="h-2 bg-[var(--info)]" style={{ width: `${pct(procN)}%` }} />
                    <i className="h-2 bg-[var(--destructive)]" style={{ width: `${pct(failN)}%` }} />
                  </div>
                </div>
                <div className="flex flex-col">
                  {docItems.slice(0, 5).map((d) => {
                    const meta = DOC_STATUS_META[d.status ?? ''] ?? DOC_STATUS_META.pending;
                    return (
                      <Link
                        key={d.id}
                        to={`/kbs/${kbId}/documents/${d.id}`}
                        className="flex items-center gap-2.5 border-b border-[var(--border)] px-1 py-2.5 text-[13.5px] last:border-b-0 hover:bg-[var(--surface)]"
                      >
                        <span className="min-w-0 flex-1 truncate">{d.name}</span>
                        <span className={cn('badge shrink-0', meta.cls)}>{meta.label}</span>
                        <span className="shrink-0 text-xs tabular-nums text-[var(--faint)]">
                          {d.file_count ?? 0} 文件
                        </span>
                      </Link>
                    );
                  })}
                </div>
              </>
            )}
          </QueryBoundary>
        </section>

        <section className="mt-7">
          <h3 className="mb-3 text-[13px] font-bold tracking-wide text-[var(--faint)]">最近会话</h3>
          <QueryBoundary
            query={conversations}
            skeleton={<Skeleton className="h-24 w-full" />}
            empty={<p className="py-2 text-sm text-[var(--faint)]">还没有会话，提问后会出现在这里。</p>}
          >
            {(items) => (
              <div className="flex flex-col">
                {items.slice(0, 4).map((c) => (
                  <Link
                    key={c.id}
                    to={`/chat/${c.id}`}
                    className="flex items-center gap-2.5 border-b border-[var(--border)] px-1 py-2.5 text-[13.5px] last:border-b-0 hover:bg-[var(--surface)]"
                  >
                    <span className="min-w-0 flex-1 truncate">{c.title || '未命名对话'}</span>
                    <span className="shrink-0 text-xs text-[var(--faint)]">{fromNow(c.updated_at)}</span>
                  </Link>
                ))}
              </div>
            )}
          </QueryBoundary>
        </section>
      </div>

      <div className="min-w-0">
        <div className="rounded-xl border border-[var(--border)] bg-[var(--card)] p-5">
          <p className="flex justify-between gap-3 border-b border-dashed border-[var(--border)] py-2 text-[13px] last:border-b-0">
            <span className="text-[var(--faint)]">可见性</span>
            <span className="font-medium">{kb.visibility === 2 ? '全员可见（只读）' : '私有 · 仅成员'}</span>
          </p>
          <p className="flex justify-between gap-3 border-b border-dashed border-[var(--border)] py-2 text-[13px]">
            <span className="text-[var(--faint)]">文档总数</span>
            <span className="font-medium tabular-nums">{kb.document_count ?? 0}</span>
          </p>
          <p className="flex justify-between gap-3 border-b border-dashed border-[var(--border)] py-2 text-[13px]">
            <span className="text-[var(--faint)]">创建于</span>
            <span className="font-medium">{fromNow(kb.created_at) || '—'}</span>
          </p>
          <p className="flex justify-between gap-3 py-2 text-[13px]">
            <span className="text-[var(--faint)]">最近更新</span>
            <span className="font-medium">{fromNow(kb.updated_at) || '—'}</span>
          </p>
        </div>
        <div className="mt-4 rounded-xl border border-[var(--border)] bg-[var(--card)] p-5">
          <p className="mb-2 flex items-center justify-between text-[13px]">
            <span className="font-semibold">模型配置</span>
            <span className="text-xs text-[var(--faint)]">设置 Tab 可覆盖</span>
          </p>
          <p className="text-[12.5px] text-[var(--muted)]">
            未单独覆盖时，向量 / 对话 / 重排模型跟随平台全局默认。
          </p>
        </div>
      </div>
    </div>
  );
}

/* ------------------------------ 设置 Tab（v3） ------------------------------ */

/** 设置：可见性 radio 卡 + 模型覆盖（管理员）+ 危险区（删除库）。 */
function SettingsPane({
  kb,
  isAdmin,
  onDeleted,
}: {
  kb: KBItem;
  isAdmin: boolean;
  onDeleted: () => void;
}) {
  const kbId = kb.id ?? 0;
  const updateKb = useUpdateKb(kbId);
  const deleteKb = useDeleteKb();
  const [visibility, setVisibility] = useState<'1' | '2'>(
    String(kb.visibility ?? 1) === '2' ? '2' : '1',
  );
  const [confirmDelete, setConfirmDelete] = useState(false);

  const radioCard =
    'flex w-full cursor-pointer items-start gap-3 rounded-[10px] border bg-[var(--surface)] px-4 py-3 text-left transition-colors';

  return (
    <div className="max-w-[560px]">
      <h3 className="mb-3 text-sm font-bold">可见性</h3>
      <div className="flex flex-col gap-2">
        <button
          type="button"
          role="radio"
          aria-checked={visibility === '1'}
          className={cn(radioCard, visibility === '1' ? 'border-[var(--brand)] bg-[var(--brand-soft)]' : 'border-[var(--border)] hover:border-[var(--border-strong)]')}
          onClick={() => setVisibility('1')}
        >
          <span
            className={cn(
              'mt-0.5 flex size-4 shrink-0 items-center justify-center rounded-full border-[1.5px]',
              visibility === '1' ? 'border-[var(--brand)]' : 'border-[var(--border-strong)]',
            )}
          >
            {visibility === '1' ? <i className="size-2 rounded-full bg-[var(--brand)]" /> : null}
          </span>
          <span>
            <b className="block text-[13.5px] font-semibold">私有 —— 仅成员可见</b>
            <span className="text-[12.5px] text-[var(--faint)]">只有被授权的成员与组可以浏览和提问。</span>
          </span>
        </button>
        <button
          type="button"
          role="radio"
          aria-checked={visibility === '2'}
          className={cn(radioCard, visibility === '2' ? 'border-[var(--brand)] bg-[var(--brand-soft)]' : 'border-[var(--border)] hover:border-[var(--border-strong)]')}
          onClick={() => setVisibility('2')}
        >
          <span
            className={cn(
              'mt-0.5 flex size-4 shrink-0 items-center justify-center rounded-full border-[1.5px]',
              visibility === '2' ? 'border-[var(--brand)]' : 'border-[var(--border-strong)]',
            )}
          >
            {visibility === '2' ? <i className="size-2 rounded-full bg-[var(--brand)]" /> : null}
          </span>
          <span>
            <b className="block text-[13.5px] font-semibold">全员可见</b>
            <span className="text-[12.5px] text-[var(--faint)]">登录用户可浏览与问答（只读），写操作仍按成员角色控制。</span>
          </span>
        </button>
      </div>
      <Button
        className="mt-4"
        disabled={updateKb.isPending || visibility === String(kb.visibility ?? 1)}
        onClick={() =>
          updateKb
            .mutateAsync({ visibility: Number(visibility) })
            .then(() => toast.success('可见性已更新'))
            .catch((e) => toast.error(e instanceof Error ? e.message : '保存失败'))
        }
      >
        {updateKb.isPending ? '保存中…' : '保存可见性'}
      </Button>

      {isAdmin ? (
        <>
          <h3 className="mb-3 mt-8 text-sm font-bold">模型覆盖</h3>
          <KbModelConfigTab kbId={kbId} />

          <h3 className="mb-3 mt-8 text-sm font-bold text-[var(--destructive)]">危险区</h3>
          <div className="rounded-xl border border-[var(--destructive-soft)] bg-[var(--destructive-soft)] p-4">
            <p className="mb-1.5 text-[13.5px] font-semibold text-[var(--destructive)]">删除知识库</p>
            <p className="mb-3 text-[12.5px] text-[var(--muted)]">
              将级联删除库内全部文档、分块、会话与反馈，不可恢复。需输入库名确认。
            </p>
            <Button
              variant="outline"
              size="sm"
              className="border-[var(--destructive)] text-[var(--destructive)] hover:bg-[var(--destructive)] hover:text-white"
              onClick={() => setConfirmDelete(true)}
            >
              <Trash2 aria-hidden="true" />
              删除知识库…
            </Button>
          </div>
        </>
      ) : null}

      <ConfirmDialog
        open={confirmDelete}
        onOpenChange={setConfirmDelete}
        title="删除知识库"
        description={`将级联删除「${kb.name ?? ''}」内的全部文档、分块、会话与反馈，不可恢复。`}
        confirmLabel="删除"
        confirmName={kb.name}
        confirmNameHint={`输入「${kb.name ?? ''}」以确认删除`}
        busy={deleteKb.isPending}
        onConfirm={() => {
          deleteKb.mutate(kbId, {
            onSuccess: () => {
              toast.success('知识库已删除');
              onDeleted();
            },
            onError: (e) => toast.error(e instanceof Error ? e.message : '删除失败，请稍后重试'),
          });
        }}
      />
    </div>
  );
}

/* ------------------------------ 页面 ------------------------------ */

export function KbDetailPage() {
  const { kbId } = useParams();
  const navigate = useNavigate();
  const kbIdNum = Number(kbId);
  const detail = useKbDetail(kbIdNum);

  // R6 权限：my_role（库详情返回）+ is_admin（登录态）→ 按钮显隐唯一依据
  const { isAdmin, mayIngest, mayManageContent, mayManageMembers } = useRole(
    detail.data?.my_role,
  );

  const [tab, setTab] = useState<'overview' | 'documents' | 'members' | 'settings'>('overview');
  const [searchParams, setSearchParams] = useSearchParams();
  const [wizardOpen, setWizardOpen] = useState(searchParams.get('wizard') === '1');
  const [iconOpen, setIconOpen] = useState(false);

  // 顶栏全局新建 → 接入知识源（/kbs/{id}?wizard=1），仅编辑者+ 生效
  useEffect(() => {
    if (searchParams.get('wizard') === '1' && mayIngest) setWizardOpen(true);
  }, [searchParams, mayIngest]);

  const handleWizardOpenChange = (open: boolean) => {
    setWizardOpen(open);
    if (!open && searchParams.get('wizard')) {
      const next = new URLSearchParams(searchParams);
      next.delete('wizard');
      setSearchParams(next, { replace: true });
    }
  };

  // P1-3：记录最近访问（侧栏「最近访问」分组排序用）
  const visitedKbId = detail.data?.id;
  useEffect(() => {
    if (typeof visitedKbId === 'number' && visitedKbId > 0) pushRecentKb(visitedKbId);
  }, [visitedKbId]);

  // R6 非成员 404（后端不泄露库名存在性）：统一 EmptyState
  const isNotFound =
    detail.isError && detail.error instanceof ApiError && detail.error.status === 404;

  if (isNotFound) {
    return (
      <div className="w-full px-4 py-5 sm:px-8 sm:py-7">
        <EmptyState
          icon={FolderOpen}
          title="知识库不存在或无权访问"
          description="该知识库可能已被删除，或你的账号未被授权访问。"
          action={
            <Link to="/kbs">
              <Button variant="outline">返回知识库列表</Button>
            </Link>
          }
        />
      </div>
    );
  }

  return (
    <div className="w-full px-4 py-5 sm:px-8 sm:py-7">
      <QueryBoundary query={detail} skeleton={<Skeleton className="h-28 w-full" />}>
        {(data) => (
          <>
            {/* 头部：avatar + 名称（demo 定稿：徽标进 meta 行）+ 动作 */}
            <div className="mb-6">
              <div className="flex flex-wrap items-start justify-between gap-3">
                <div className="flex min-w-0 items-start gap-3">
                  <KbAvatar
                    kbId={data.id}
                    name={data.name}
                    icon={data.icon}
                    size={44}
                  />
                  <div className="min-w-0">
                    <h1 className="line-clamp-2 text-xl font-semibold leading-tight" title={data.name ?? ''}>
                      {data.name}
                    </h1>
                    <p className="mt-1 line-clamp-2 text-sm text-[var(--muted)]">
                      {data.description || '暂无描述'}
                    </p>
                  </div>
                </div>
                <div className="flex flex-wrap items-center gap-2">
                  {/* 核心任务优先：问答是唯一主按钮，检索/接入降为次级 */}
                  {mayManageContent ? (
                    <Button variant="outline" onClick={() => setIconOpen(true)}>
                      <ImageUp aria-hidden="true" />
                      图标
                    </Button>
                  ) : null}
                  <Link to={`/chat?kb=${kbIdNum}`} className={buttonVariants()}>
                    <MessageCircle aria-hidden="true" />
                    问答
                  </Link>
                  <Link
                    to={`/kbs/${kbIdNum}/search`}
                    className={buttonVariants({ variant: 'outline' })}
                  >
                    <Search aria-hidden="true" />
                    检索
                  </Link>
                  {mayIngest ? (
                    <Button variant="outline" onClick={() => setWizardOpen(true)}>
                      <Plus aria-hidden="true" />
                      接入知识源
                    </Button>
                  ) : null}
                </div>
              </div>
              <div className="mt-2.5 flex flex-wrap items-center gap-2 text-xs text-[var(--faint)]">
                <RoleBadge role={data.my_role} />
                {data.visibility === 2 ? (
                  <span
                    className="inline-flex items-center gap-1 rounded-full border border-dashed border-[var(--border)] px-2 py-0.5 font-medium"
                    title="全员可见：登录用户可浏览与问答（只读）"
                  >
                    <Globe2 className="size-3" aria-hidden="true" />
                    全员可见
                  </span>
                ) : null}
                <span>{data.document_count ?? 0} 个文档</span>
                <span aria-hidden="true">·</span>
                <span>创建于 {fromNow(data.created_at) || '—'}</span>
                <span aria-hidden="true">·</span>
                <span>最近更新 {fromNow(data.updated_at) || '—'}</span>
              </div>
            </div>

            {/* Tab 切换：概览 / 文档 / 成员 / 设置（shadcn Tabs，下划线风格） */}
            <Tabs value={tab} onValueChange={(v) => setTab(v as typeof tab)}>
              <TabsList className="mb-4 h-auto w-full justify-start gap-1 overflow-x-auto rounded-none border-b border-[var(--border)] bg-transparent p-0">
                <TabsTrigger
                  value="overview"
                  className="flex-none rounded-none border-b-2 border-transparent bg-transparent px-3 pb-2 pt-1 data-[state=active]:border-[var(--accent)] data-[state=active]:bg-transparent data-[state=active]:shadow-none"
                >
                  概览
                </TabsTrigger>
                <TabsTrigger
                  value="documents"
                  className="flex-none rounded-none border-b-2 border-transparent bg-transparent px-3 pb-2 pt-1 data-[state=active]:border-[var(--accent)] data-[state=active]:bg-transparent data-[state=active]:shadow-none"
                >
                  文档
                </TabsTrigger>
                {mayManageMembers ? (
                  <TabsTrigger
                    value="members"
                    className="flex-none rounded-none border-b-2 border-transparent bg-transparent px-3 pb-2 pt-1 data-[state=active]:border-[var(--accent)] data-[state=active]:bg-transparent data-[state=active]:shadow-none"
                  >
                    成员
                  </TabsTrigger>
                ) : null}
                {isAdmin ? (
                  <TabsTrigger
                    value="settings"
                    className="flex-none rounded-none border-b-2 border-transparent bg-transparent px-3 pb-2 pt-1 data-[state=active]:border-[var(--accent)] data-[state=active]:bg-transparent data-[state=active]:shadow-none"
                  >
                    设置
                  </TabsTrigger>
                ) : null}
              </TabsList>
              <TabsContent value="overview">
                <OverviewPane kb={data} mayIngest={mayIngest} onWizard={() => setWizardOpen(true)} />
              </TabsContent>
              <TabsContent value="documents">
                <DocumentsTab
                  kbId={kbIdNum}
                  mayIngest={mayIngest}
                  mayManageContent={mayManageContent}
                  onWizard={() => setWizardOpen(true)}
                />
              </TabsContent>
              {mayManageMembers ? (
                <TabsContent value="members">
                  <MembersTab kbId={kbIdNum} />
                </TabsContent>
              ) : null}
              {isAdmin ? (
                <TabsContent value="settings">
                  <SettingsPane
                    kb={data}
                    isAdmin={isAdmin}
                    onDeleted={() => navigate('/kbs')}
                  />
                </TabsContent>
              ) : null}
            </Tabs>
          </>
        )}
      </QueryBoundary>

      <IngestWizard open={wizardOpen} onOpenChange={handleWizardOpenChange} kbId={kbIdNum} />

      <Dialog open={iconOpen} onOpenChange={setIconOpen}>
        <DialogContent className="sm:max-w-lg">
          <DialogHeader>
            <DialogTitle>知识库图标</DialogTitle>
            <DialogDescription>
              上传图片或选择内置图标；保存后列表、侧栏与详情立即更新。
            </DialogDescription>
          </DialogHeader>
          <KbIconEditor
            kbId={kbIdNum}
            name={detail.data?.name}
            icon={detail.data?.icon}
          />
        </DialogContent>
      </Dialog>
    </div>
  );
}
