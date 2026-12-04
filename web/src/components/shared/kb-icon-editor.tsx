/**
 * 知识库图标编辑器：内置图标库（12 个图标 × 6 色）或上传图片（≤1MB）。
 * 复用 use-kbs 的图标 mutation；上传/内置/移除后同步失效列表与详情，并刷新本地预览。
 */

import { useEffect, useRef, useState, type ChangeEvent } from 'react';
import { toast } from 'sonner';
import { Upload } from 'lucide-react';
import { Button } from '@/components/ui/button';
import { Label } from '@/components/ui/label';
import { KbAvatar, type KbIconMeta } from '@/components/shared/kb-avatar';
import { invalidateKbIcon } from '@/lib/kb-icon';
import { KB_ICON_COLORS, KB_ICON_OPTIONS } from '@/lib/kb-icons';
import { useRemoveKbIcon, useSetBuiltinKbIcon, useUploadKbIcon } from '@/hooks/use-kbs';
import { cn } from '@/lib/utils';

export function KbIconEditor({
  kbId,
  name,
  icon,
}: {
  kbId: number;
  name?: string | null;
  icon?: KbIconMeta | null;
}) {
  const upload = useUploadKbIcon(kbId);
  const setBuiltin = useSetBuiltinKbIcon(kbId);
  const remove = useRemoveKbIcon(kbId);
  const inputRef = useRef<HTMLInputElement>(null);
  const [version, setVersion] = useState(0);
  const [kind, setKind] = useState<string | undefined>(icon?.kind);
  const [selectedKey, setSelectedKey] = useState(icon?.key ?? '');
  const [color, setColor] = useState(icon?.color || KB_ICON_COLORS[0]);

  useEffect(() => {
    setKind(icon?.kind);
    setSelectedKey(icon?.key ?? '');
    if (icon?.color) setColor(icon.color);
  }, [icon?.kind, icon?.key, icon?.color]);

  const busy = upload.isPending || setBuiltin.isPending || remove.isPending;
  const preview: KbIconMeta | null =
    kind === 'builtin' && selectedKey
      ? { kind: 'builtin', key: selectedKey, color }
      : kind === 'upload'
        ? { kind: 'upload' }
        : null;

  const applyBuiltin = async (key: string, nextColor: string) => {
    const prev = { kind, key: selectedKey, color };
    setKind('builtin');
    setSelectedKey(key);
    setColor(nextColor);
    try {
      await setBuiltin.mutateAsync({ key, color: nextColor });
      await invalidateKbIcon(kbId);
      setVersion((v) => v + 1);
      toast.success('图标已更新');
    } catch (err) {
      setKind(prev.kind);
      setSelectedKey(prev.key);
      setColor(prev.color);
      toast.error(err instanceof Error ? err.message : '设置图标失败');
    }
  };

  const handleFile = async (e: ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    e.target.value = '';
    if (!file) return;
    if (file.size > 1 << 20) {
      toast.error('图标不能超过 1MB');
      return;
    }
    try {
      await upload.mutateAsync(file);
      await invalidateKbIcon(kbId);
      setKind('upload');
      setSelectedKey('');
      setVersion((v) => v + 1);
      toast.success('图标已更新');
    } catch (err) {
      toast.error(err instanceof Error ? err.message : '图标上传失败');
    }
  };

  const handleRemove = async () => {
    try {
      await remove.mutateAsync();
      await invalidateKbIcon(kbId);
      setKind(undefined);
      setSelectedKey('');
      setVersion((v) => v + 1);
      toast.success('图标已移除');
    } catch (err) {
      toast.error(err instanceof Error ? err.message : '移除图标失败');
    }
  };

  return (
    <div className="space-y-4">
      <div className="flex items-center gap-3">
        <KbAvatar kbId={kbId} name={name} icon={preview} version={version} size={48} />
        <div className="min-w-0">
          <p className="text-sm font-medium">知识库图标</p>
          <p className="text-xs text-[var(--faint)]">选一个内置图标，或上传自己的图片。</p>
        </div>
        <div className="ml-auto flex items-center gap-2">
          <input
            ref={inputRef}
            type="file"
            accept="image/png,image/jpeg,image/gif,image/webp"
            className="hidden"
            onChange={handleFile}
          />
          <Button
            type="button"
            size="sm"
            variant="outline"
            disabled={busy}
            onClick={() => inputRef.current?.click()}
          >
            <Upload aria-hidden="true" />
            {upload.isPending ? '上传中…' : '上传图片'}
          </Button>
          {preview ? (
            <Button
              type="button"
              size="sm"
              variant="ghost"
              className="text-[var(--destructive)]"
              disabled={busy}
              onClick={handleRemove}
            >
              {remove.isPending ? '移除中…' : '移除'}
            </Button>
          ) : null}
        </div>
      </div>

      <div className="space-y-2">
        <Label>内置图标</Label>
        <div className="grid grid-cols-6 gap-2 sm:grid-cols-8">
          {KB_ICON_OPTIONS.map((opt) => {
            const Icon = opt.icon;
            const active = kind === 'builtin' && selectedKey === opt.key;
            return (
              <button
                key={opt.key}
                type="button"
                title={opt.label}
                aria-label={opt.label}
                aria-pressed={active}
                disabled={busy}
                onClick={() => void applyBuiltin(opt.key, color)}
                className={cn(
                  'flex aspect-square items-center justify-center rounded-[var(--radius)] border transition-colors',
                  active
                    ? 'border-[var(--accent-text)] bg-[var(--accent-weak)] text-[var(--accent-text)]'
                    : 'border-[var(--border)] text-[var(--muted)] hover:border-[var(--border-strong)] hover:text-[var(--foreground)]',
                )}
              >
                <Icon className="size-5" />
              </button>
            );
          })}
        </div>
      </div>

      <div className="space-y-2">
        <Label>图标颜色</Label>
        <div className="flex flex-wrap items-center gap-2">
          {KB_ICON_COLORS.map((c) => {
            const active = color.toLowerCase() === c.toLowerCase();
            return (
              <button
                key={c}
                type="button"
                aria-label={`颜色 ${c}`}
                aria-pressed={active}
                disabled={busy || kind !== 'builtin' || !selectedKey}
                onClick={() => void applyBuiltin(selectedKey, c)}
                style={{ backgroundColor: c }}
                className={cn(
                  'size-7 rounded-full border-2 transition-transform disabled:cursor-not-allowed disabled:opacity-50',
                  active
                    ? 'scale-110 border-[var(--foreground)]'
                    : 'border-transparent hover:scale-105',
                )}
              />
            );
          })}
          <span className="text-xs text-[var(--faint)]">先选内置图标，再换颜色。</span>
        </div>
      </div>
    </div>
  );
}
