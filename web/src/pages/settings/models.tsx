/**
 * 我的模型（对话模型选择一期）：用户私有对话模型管理。
 * - 仅支持对话用途；API Key 加密保存、永不回显；
 * - 列表展示 名称 / 模型名 / Base URL / 更新时间，支持测试、编辑、删除；
 * - Base URL 的内网限制由服务端校验，前端只做格式提示。
 */

import { useState } from 'react';
import { useForm } from 'react-hook-form';
import { zodResolver } from '@hookform/resolvers/zod';
import { z } from 'zod';
import { toast } from 'sonner';
import { Bot, Pencil, PlugZap, Plus, Trash2 } from 'lucide-react';
import { PageHeader } from '@/components/shared/page-header';
import { QueryBoundary } from '@/components/states/query-boundary';
import { EmptyState } from '@/components/states/empty-state';
import { ConfirmDialog } from '@/components/shared/confirm-dialog';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Textarea } from '@/components/ui/textarea';
import { Skeleton } from '@/components/ui/skeleton';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog';
import {
  type UserChatModelItem,
  useCreateUserChatModel,
  useDeleteUserChatModel,
  useMyChatModels,
  useTestUserChatModel,
  useUpdateUserChatModel,
} from '@/hooks/use-chat-models';
import { fromNow } from '@/lib/time';
import { useFeatureFlag } from '@/hooks/use-feature-flags';

const modelSchema = z.object({
  name: z.string().min(1, '请输入模型名称').max(100, '名称不超过 100 字符'),
  base_url: z
    .string()
    .min(1, '请输入 Base URL')
    .max(500, 'Base URL 不超过 500 字符')
    .refine((v) => /^https?:\/\//i.test(v), 'Base URL 必须以 http:// 或 https:// 开头'),
  api_key: z.string(),
  model_name: z.string().min(1, '请输入模型名').max(200, '模型名不超过 200 字符'),
  params: z.string(),
});

type ModelFormValues = z.infer<typeof modelSchema>;

const EMPTY_FORM: ModelFormValues = {
  name: '',
  base_url: '',
  api_key: '',
  model_name: '',
  params: '',
};

export function SettingsModelsPage() {
  const selectionEnabled = useFeatureFlag('model_selection');
  const list = useMyChatModels();
  const mine = list.data ?? [];
  const createModel = useCreateUserChatModel();
  const updateModel = useUpdateUserChatModel();
  const deleteModel = useDeleteUserChatModel();
  const testModel = useTestUserChatModel();

  const [formOpen, setFormOpen] = useState(false);
  const [editing, setEditing] = useState<UserChatModelItem | null>(null);
  const [deleting, setDeleting] = useState<UserChatModelItem | null>(null);
  const [testingId, setTestingId] = useState<number | null>(null);

  const form = useForm<ModelFormValues>({
    resolver: zodResolver(modelSchema),
    defaultValues: EMPTY_FORM,
  });

  const [lastOpen, setLastOpen] = useState(false);
  if (formOpen !== lastOpen) {
    setLastOpen(formOpen);
    if (formOpen) {
      form.reset(
        editing
          ? {
              name: editing.service_name ?? '',
              base_url: editing.base_url ?? '',
              api_key: '',
              model_name: editing.model_name ?? '',
              params: editing.params && editing.params !== '{}' ? editing.params : '',
            }
          : EMPTY_FORM,
      );
    }
  }

  const openCreate = () => {
    setEditing(null);
    setFormOpen(true);
  };

  const openEdit = (item: UserChatModelItem) => {
    setEditing(item);
    setFormOpen(true);
  };

  const onSubmit = form.handleSubmit(async (values) => {
    if (!editing && values.api_key.trim() === '') {
      form.setError('api_key', { message: '请输入 API Key' });
      return;
    }
    let params: Record<string, unknown> | undefined;
    const raw = values.params.trim();
    if (raw !== '') {
      try {
        const parsed: unknown = JSON.parse(raw);
        if (parsed === null || typeof parsed !== 'object' || Array.isArray(parsed)) {
          throw new Error('not object');
        }
        params = parsed as Record<string, unknown>;
      } catch {
        form.setError('params', { message: 'params 必须是 JSON 对象，如 {"temperature":0.3}' });
        return;
      }
    }

    try {
      if (editing?.id !== undefined) {
        await updateModel.mutateAsync({
          id: editing.id,
          name: values.name,
          base_url: values.base_url,
          api_key: values.api_key,
          model_name: values.model_name,
          params,
        });
        toast.success('模型已保存');
      } else {
        await createModel.mutateAsync({
          name: values.name,
          base_url: values.base_url,
          api_key: values.api_key,
          model_name: values.model_name,
          params,
        });
        toast.success('模型已添加');
      }
      setFormOpen(false);
    } catch (e) {
      toast.error(e instanceof Error ? e.message : '保存失败，请稍后重试');
    }
  });

  const handleTest = (item: UserChatModelItem) => {
    if (item.id === undefined) return;
    setTestingId(item.id);
    testModel.mutate(item.id, {
      onSuccess: (result) => {
        if (result === 'ok') toast.success('连接正常');
        else toast.error(result.replace(/^err:\s*/, '连接失败：'));
      },
      onError: (e) => toast.error(e instanceof Error ? e.message : '测试失败'),
      onSettled: () => setTestingId(null),
    });
  };

  const submitting = createModel.isPending || updateModel.isPending;

  return (
    <div className="w-full px-4 py-5 sm:px-8 sm:py-7">
      <PageHeader
        title="我的模型"
        description="自定义对话模型仅自己可用；API Key 加密保存、不会回显。"
        actions={
          selectionEnabled ? (
            <Button onClick={openCreate}>
              <Plus aria-hidden="true" />
              添加模型
            </Button>
          ) : undefined
        }
      />

      {!selectionEnabled ? (
        <p className="mb-4 rounded-[var(--radius)] border border-[var(--border)] bg-[var(--muted-bg)] px-3 py-2 text-sm text-[var(--muted)]">
          管理员已关闭对话模型选择。问答将使用系统默认模型，私有模型管理暂不可用；已有模型与历史记录仍会保留。
        </p>
      ) : null}

      {selectionEnabled ? (
      <QueryBoundary
        query={list}
        skeleton={
          <div className="space-y-3">
            <Skeleton className="h-24 w-full" />
            <Skeleton className="h-24 w-full" />
          </div>
        }
        emptyWhen={(data) => data.length === 0}
        empty={
          <EmptyState
            icon={Bot}
            title="还没有自定义模型"
            description="添加一个 OpenAI 兼容的对话模型后，就能在提问时选择它。"
            action={{ label: '添加模型', onClick: openCreate }}
          />
        }
      >
        {() => (
          <div className="space-y-3">
            {mine.map((item) => (
              <article
                key={item.id}
                className="rounded-[var(--radius)] border border-[var(--border)] bg-[var(--card)] p-4 shadow-[var(--shadow)]"
              >
                <div className="flex flex-wrap items-start justify-between gap-2">
                  <div className="min-w-0">
                    <h2 className="truncate text-sm font-semibold">{item.service_name}</h2>
                    <p className="mt-0.5 truncate font-mono text-xs text-[var(--muted)]">
                      {item.model_name}
                    </p>
                  </div>
                  <div className="flex flex-wrap items-center gap-1">
                    <Button
                      variant="ghost"
                      size="sm"
                      disabled={testingId === item.id}
                      onClick={() => handleTest(item)}
                    >
                      <PlugZap aria-hidden="true" />
                      {testingId === item.id ? '测试中…' : '测试'}
                    </Button>
                    <Button variant="ghost" size="sm" onClick={() => openEdit(item)}>
                      <Pencil aria-hidden="true" />
                      编辑
                    </Button>
                    <Button
                      variant="ghost"
                      size="sm"
                      className="text-[var(--destructive)]"
                      onClick={() => setDeleting(item)}
                    >
                      <Trash2 aria-hidden="true" />
                      删除
                    </Button>
                  </div>
                </div>
                <p className="mt-2 break-all font-mono text-[11px] text-[var(--faint)]">
                  {item.base_url}
                </p>
                <p className="mt-1 text-[11px] text-[var(--faint)]">
                  Key 已加密 · 更新于 {fromNow(item.updated_at) || '—'}
                </p>
              </article>
            ))}
          </div>
        )}
      </QueryBoundary>
      ) : null}

      <Dialog open={formOpen && selectionEnabled} onOpenChange={setFormOpen}>
        <DialogContent className="sm:max-w-lg">
          <DialogHeader>
            <DialogTitle>{editing ? '编辑模型' : '添加模型'}</DialogTitle>
            <DialogDescription>
              支持 OpenAI 兼容接口；Base URL 不能指向内网或本机地址。
            </DialogDescription>
          </DialogHeader>
          <form className="space-y-3" onSubmit={onSubmit} noValidate>
            <div className="grid gap-3 sm:grid-cols-2">
              <div className="space-y-1.5">
                <Label htmlFor="model-name">名称 *</Label>
                <Input id="model-name" placeholder="如：我的 GLM" {...form.register('name')} />
                {form.formState.errors.name ? (
                  <p className="text-xs text-[var(--destructive)]">
                    {form.formState.errors.name.message}
                  </p>
                ) : null}
              </div>
              <div className="space-y-1.5">
                <Label htmlFor="model-id">模型名 *</Label>
                <Input
                  id="model-id"
                  placeholder="如：glm-4-flash"
                  {...form.register('model_name')}
                />
                {form.formState.errors.model_name ? (
                  <p className="text-xs text-[var(--destructive)]">
                    {form.formState.errors.model_name.message}
                  </p>
                ) : null}
              </div>
            </div>

            <div className="space-y-1.5">
              <Label htmlFor="model-base">Base URL *</Label>
              <Input
                id="model-base"
                placeholder="https://open.bigmodel.cn/api/paas/v4"
                {...form.register('base_url')}
              />
              {form.formState.errors.base_url ? (
                <p className="text-xs text-[var(--destructive)]">
                  {form.formState.errors.base_url.message}
                </p>
              ) : null}
            </div>

            <div className="space-y-1.5">
              <Label htmlFor="model-key">API Key {editing ? '' : '*'}</Label>
              <Input
                id="model-key"
                type="password"
                autoComplete="off"
                placeholder={editing ? '留空表示不修改' : 'sk-...'}
                {...form.register('api_key')}
              />
              {form.formState.errors.api_key ? (
                <p className="text-xs text-[var(--destructive)]">
                  {form.formState.errors.api_key.message}
                </p>
              ) : null}
            </div>

            <div className="space-y-1.5">
              <Label htmlFor="model-params">参数（可选 JSON）</Label>
              <Textarea
                id="model-params"
                rows={2}
                placeholder='如 {"temperature":0.3}'
                {...form.register('params')}
              />
              {form.formState.errors.params ? (
                <p className="text-xs text-[var(--destructive)]">
                  {form.formState.errors.params.message}
                </p>
              ) : null}
            </div>

            <DialogFooter>
              <Button
                type="button"
                variant="outline"
                onClick={() => setFormOpen(false)}
                disabled={submitting}
              >
                取消
              </Button>
              <Button type="submit" disabled={submitting}>
                {submitting ? '保存中…' : '保存'}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>

      <ConfirmDialog
        open={deleting !== null}
        onOpenChange={(open) => {
          if (!open) setDeleting(null);
        }}
        title="删除模型"
        description={`将删除「${deleting?.service_name ?? ''}」，之后提问时会回退到系统默认模型。`}
        confirmLabel="删除"
        busy={deleteModel.isPending}
        onConfirm={() => {
          if (deleting?.id === undefined) return;
          deleteModel.mutate(deleting.id, {
            onSuccess: () => {
              toast.success('模型已删除');
              setDeleting(null);
            },
            onError: (e) => toast.error(e instanceof Error ? e.message : '删除失败'),
          });
        }}
      />
    </div>
  );
}
