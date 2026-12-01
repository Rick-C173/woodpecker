/**
 * 用户展示名相关纯函数（列表页与头像组件共用）。
 *
 * 约定：昵称（display_name）优先，未设置回退登录名（username）；
 * 首字母头像按「码点」取首字符，避免把 emoji / 代理对拆成半个字符。
 */

/** 展示名：昵称优先，空昵称回退登录名；两者皆空返回 '未登录'。 */
export function displayNameOf(item?: {
  display_name?: string | null;
  username?: string | null;
} | null): string {
  const nickname = item?.display_name?.trim();
  if (nickname) return nickname;
  return item?.username?.trim() || '未登录';
}

/** 头像首字符：忽略前导空白，按码点取第一个字符并转大写；空名称回退 '?'。 */
export function initialOf(name?: string | null): string {
  const first = Array.from(name ?? '').find((ch) => ch.trim() !== '');
  return first ? first.toUpperCase() : '?';
}
