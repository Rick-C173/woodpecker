/**
 * 知识库图标：上传图片 → 登录态 fetch 转 object URL；内置图标 → 按 key 渲染；
 * 都没有时回退「名称首字符 + 强调色底」。加载失败同样回退，避免破图。
 */

import { useEffect, useState } from 'react';

import { cn } from '@/lib/utils';
import { getKbIconUrl } from '@/lib/kb-icon';
import { kbIconByKey } from '@/lib/kb-icons';
import { initialOf } from '@/lib/display';

export interface KbIconMeta {
  kind?: string;
  key?: string;
  color?: string;
}

interface KbAvatarProps {
  kbId?: number;
  name?: string | null;
  /** KBItem.icon：kind=upload|builtin。 */
  icon?: KbIconMeta | null;
  /** 兼容旧调用：true 时按上传图片拉取（无 icon 元信息时）。 */
  hasIcon?: boolean;
  /** 边长（px），列表默认 40、详情 44。 */
  size?: number;
  /** 上传/移除后自增，触发重新拉取。 */
  version?: number;
  className?: string;
}

export function KbAvatar({
  kbId,
  name,
  icon,
  hasIcon = false,
  size = 40,
  version = 0,
  className,
}: KbAvatarProps) {
  const [url, setUrl] = useState<string | null>(null);
  const [broken, setBroken] = useState(false);
  const builtin = icon?.kind === 'builtin' ? kbIconByKey(icon.key) : null;
  const shouldFetchImage = Boolean(kbId) && (icon?.kind === 'upload' || (!icon && hasIcon));

  useEffect(() => {
    let alive = true;
    setBroken(false);
    if (!shouldFetchImage || !kbId) {
      setUrl(null);
      return () => {
        alive = false;
      };
    }
    void getKbIconUrl(kbId).then((u) => {
      if (alive) setUrl(u);
    });
    return () => {
      alive = false;
    };
  }, [kbId, shouldFetchImage, version]);

  if (builtin) {
    const Icon = builtin;
    const color = icon?.color || 'var(--accent-text)';
    return (
      <span
        aria-hidden
        style={{
          width: size,
          height: size,
          color,
          backgroundColor: `color-mix(in srgb, ${color} 14%, transparent)`,
        }}
        className={cn(
          'flex shrink-0 items-center justify-center rounded-[var(--radius)]',
          className,
        )}
      >
        <Icon style={{ width: Math.round(size * 0.52), height: Math.round(size * 0.52) }} />
      </span>
    );
  }

  if (url && !broken) {
    return (
      <img
        src={url}
        alt=""
        aria-hidden
        style={{ width: size, height: size }}
        onError={() => setBroken(true)}
        className={cn(
          'shrink-0 rounded-[var(--radius)] border border-[var(--border)] object-cover',
          className,
        )}
      />
    );
  }

  return (
    <span
      aria-hidden
      style={{ width: size, height: size, fontSize: Math.max(11, Math.round(size * 0.42)) }}
      className={cn(
        'flex shrink-0 items-center justify-center rounded-[var(--radius)] bg-[var(--accent-weak)] font-semibold text-[var(--accent-text)]',
        className,
      )}
    >
      {initialOf(name)}
    </span>
  );
}
