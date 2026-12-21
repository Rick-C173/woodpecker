/** 认证与路由守卫：未登录、首登强制改密、非管理员 403、退出登录。 */

import { test, expect } from './fixtures';
import { createUser } from './helpers/api';
import { openAs } from './helpers/browser';
import { uniqueName, uniquePassword } from './helpers/env';

test.describe('认证与守卫 @core', () => {
  test('未登录访问受保护页 → 登录页并携带 from', async ({ page }) => {
    await page.goto('/kbs');
    await expect(page).toHaveURL(/\/login\?from=%2Fkbs$/);
    await expect(page.getByRole('button', { name: '登录', exact: true })).toBeVisible();
  });

  test('首登强制改密：只能停留在改密页，改密后重新登录', async ({ page, api, adminToken, track }) => {
    const username = uniqueName('first-login');
    const initial = uniquePassword();
    const created = await createUser(api, adminToken, { username, password: initial });
    track.addUser(created.id);
    const nextPassword = uniquePassword();

    await page.goto('/login');
    await page.getByPlaceholder('登录名、邮箱或手机号').fill(username);
    await page.getByPlaceholder('密码').fill(initial);
    await page.getByRole('button', { name: '登录', exact: true }).click();
    await expect(page).toHaveURL(/\/change-password$/);

    // 强制改密拦截：访问其他页面仍被拉回
    await page.goto('/kbs');
    await expect(page).toHaveURL(/\/change-password$/);

    await page.getByLabel('当前密码').fill(initial);
    await page.getByLabel('新密码（至少 8 位）').fill(nextPassword);
    await page.getByLabel('确认新密码').fill(nextPassword);
    await page.getByRole('button', { name: '确认修改' }).click();
    await expect(page).toHaveURL(/\/login$/);

    await page.getByPlaceholder('登录名、邮箱或手机号').fill(username);
    await page.getByPlaceholder('密码').fill(nextPassword);
    await page.getByRole('button', { name: '登录', exact: true }).click();
    await expect(page).toHaveURL(/\/$/);
    await expect(page.getByTestId('chat-home')).toBeVisible();
  });

  test('非管理员访问 /platform/users → 403 无权访问', async ({ browser, newUser }) => {
    const user = await newUser({ prefix: 'nonadmin' });
    const { context, page } = await openAs(browser, user.auth, '/platform/users');
    await expect(page.getByRole('heading', { name: '无权访问' })).toBeVisible();
    await expect(page.getByText('当前账号无权访问此页面，请联系管理员。')).toBeVisible();
    await expect(page).toHaveURL(/\/platform\/users$/);
    await context.close();
  });

  test('退出登录后回到登录页，受保护页不可再访问', async ({ browser, adminAuth }) => {
    const { context, page } = await openAs(browser, adminAuth, '/');
    await expect(page.getByTestId('chat-home')).toBeVisible();

    await page.getByTestId('user-menu-trigger').click();
    await page.getByRole('menuitem', { name: '退出登录' }).click();
    // 退出由 AuthEventBridge 统一导航，带 from=%2F
    await expect(page).toHaveURL(/\/login(\?|$)/);

    await page.goto('/kbs');
    await expect(page).toHaveURL(/\/login\?from=%2Fkbs$/);
    await context.close();
  });
});
