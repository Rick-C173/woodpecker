/**
 * 知识库详情页（F3/F4）：头部信息 + Tab（文档列表 / 成员管理[管理员或库管理者]）。
 * - 文档 tab：接入按钮（编辑者+）+ DocumentTable（3s 轮询自动启停）
 * - 成员 tab：成员列表、添加用户（user_id + role）、改角色、移除（二次确认）
 * - 非成员访问（后端 404 NOT_FOUND，R6 不可见原则）→ EmptyState「知识库不存在或无权访问」
 * 删库入口统一在列表页（输入库名确认），详情页不重复提供。
 */

import { useEffect, useState } from 'react';
import { Link, useParams, useSearchParams } from 'react-router-dom';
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
import { useKbDetail } from '@/hooks/use-kbs';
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

/* ------------------------------ 页面 ------------------------------ */

export function KbDetailPage() {
  const { kbId } = useParams();
  const kbIdNum = Number(kbId);
  const detail = useKbDetail(kbIdNum);

  // R6 权限：my_role（库详情返回）+ is_admin（登录态）→ 按钮显隐唯一依据
  const { isAdmin, mayIngest, mayManageContent, mayManageMembers } = useRole(
    detail.data?.my_role,
  );

  const [tab, setTab] = useState<'documents' | 'members' | 'model-config'>('documents');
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

            {/* Tab 切换：文档列表 / 成员管理 / 模型配置（shadcn Tabs，下划线风格） */}
            <Tabs value={tab} onValueChange={(v) => setTab(v as typeof tab)}>
              <TabsList className="mb-4 h-auto w-full justify-start gap-1 overflow-x-auto rounded-none border-b border-[var(--border)] bg-transparent p-0">
                <TabsTrigger
                  value="documents"
                  className="flex-none rounded-none border-b-2 border-transparent bg-transparent px-3 pb-2 pt-1 data-[state=active]:border-[var(--accent)] data-[state=active]:bg-transparent data-[state=active]:shadow-none"
                >
                  文档列表
                </TabsTrigger>
                {mayManageMembers ? (
                  <TabsTrigger
                    value="members"
                    className="flex-none rounded-none border-b-2 border-transparent bg-transparent px-3 pb-2 pt-1 data-[state=active]:border-[var(--accent)] data-[state=active]:bg-transparent data-[state=active]:shadow-none"
                  >
                    成员管理
                  </TabsTrigger>
                ) : null}
                {isAdmin ? (
                  <TabsTrigger
                    value="model-config"
                    className="flex-none rounded-none border-b-2 border-transparent bg-transparent px-3 pb-2 pt-1 data-[state=active]:border-[var(--accent)] data-[state=active]:bg-transparent data-[state=active]:shadow-none"
                  >
                    模型配置
                  </TabsTrigger>
                ) : null}
              </TabsList>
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
                <TabsContent value="model-config">
                  <KbModelConfigTab kbId={kbIdNum} />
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
