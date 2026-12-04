/**
 * 用户头像：有上传头像时显示图片，否则回退「首字母圆形头像」（沿用侧栏既有样式）。
 *
 * 头像接口要求登录，图片经 lib/avatar 用 Bearer 拉取后转 object URL；
 * 加载失败（如被吊销 token）同样回退首字母，避免出现破图。
 * name 传昵称或登录名，首字符按完整码点取（避免拆开 emoji / 代理对）。
 */

import { useEffect, useState } from 'react';

import { cn } from '@/lib/utils';
import { getAvatarUrl } from '@/lib/avatar';
import { initialOf } from '@/lib/display';

interface UserAvatarProps {
  /** 用户 ID；缺省（如未登录）直接显示首字母。 */
  userId?: number;
  /** 用于回退首字母的名称：昵称优先，无昵称传登录名。 */
  name?: string | null;
  /** 直径（px），与既有侧栏头像一致默认 32。 */
  size?: number;
  /** 版本号：上传/移除头像后自增，触发重新拉取。 */
  version?: number;
  className?: string;
}

export function UserAvatar({ userId, name, size = 32, version = 0, className }: UserAvatarProps) {
  const [url, setUrl] = useState<string | null>(null);
  const [broken, setBroken] = useState(false);

  useEffect(() => {
    let alive = true;
    setBroken(false);
    if (!userId) {
      setUrl(null);
      return () => {
        alive = false;
      };
    }
    void getAvatarUrl(userId).then((u) => {
      if (alive) setUrl(u);
    });
    return () => {
      alive = false;
    };
  }, [userId, version]);

  const style = { width: size, height: size, fontSize: Math.max(11, Math.round(size * 0.4)) };

  if (url && !broken) {
    return (
      <img
        src={url}
        alt=""
        aria-hidden
        data-testid="user-avatar"
        style={style}
        onError={() => setBroken(true)}
        className={cn('shrink-0 rounded-full object-cover', className)}
      />
    );
  }

  return (
    <span
      aria-hidden
      data-testid="user-avatar"
      style={style}
      className={cn(
        'flex shrink-0 items-center justify-center rounded-full bg-[var(--accent)] font-semibold text-[var(--on-accent)]',
        className,
      )}
    >
      {initialOf(name)}
    </span>
  );
}
