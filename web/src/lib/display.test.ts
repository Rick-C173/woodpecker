/** lib/display.ts 单测：展示名回退与头像首字符（含 emoji / 中文 / 空白边界）。 */

import { describe, expect, it } from 'vitest';

import { displayNameOf, initialOf } from './display';

describe('displayNameOf', () => {
  it('昵称优先', () => {
    expect(displayNameOf({ display_name: '张三', username: 'zhangsan' })).toBe('张三');
  });

  it('昵称为空或纯空白时回退登录名', () => {
    expect(displayNameOf({ display_name: '', username: 'zhangsan' })).toBe('zhangsan');
    expect(displayNameOf({ display_name: '   ', username: 'zhangsan' })).toBe('zhangsan');
    expect(displayNameOf({ display_name: null, username: 'zhangsan' })).toBe('zhangsan');
  });

  it('两者皆空回退未登录', () => {
    expect(displayNameOf({ display_name: '', username: '' })).toBe('未登录');
    expect(displayNameOf(null)).toBe('未登录');
    expect(displayNameOf(undefined)).toBe('未登录');
  });
});

describe('initialOf', () => {
  it('取首字符并转大写', () => {
    expect(initialOf('zhangsan')).toBe('Z');
    expect(initialOf('张三')).toBe('张');
  });

  it('跳过前导空白', () => {
    expect(initialOf('  rick')).toBe('R');
  });

  it('emoji 不被拆成半个字符', () => {
    expect(initialOf('🐦woodpecker')).toBe('🐦');
  });

  it('空值回退 ?', () => {
    expect(initialOf('')).toBe('?');
    expect(initialOf('   ')).toBe('?');
    expect(initialOf(null)).toBe('?');
    expect(initialOf(undefined)).toBe('?');
  });
});
