/** 管理端关键操作：创建用户（一次性初始密码）与邀请创建/撤销。 */

import { test, expect } from './fixtures';
import { findUserId } from './helpers/api';
import { openAs } from './helpers/browser';
import { uniqueEmail, uniqueName } from './helpers/env';

test.describe('管理端 @nightly', () => {
  test('创建用户展示一次性初始密码，并可禁用', async ({ browser, adminAuth, api, adminToken, track }) => {
    const { context, page } = await openAs(browser, adminAuth, '/platform/users');
    await expect(page.getByRole('heading', { name: '用户管理' })).toBeVisible();

    const username = uniqueName('ui-user');
    await page.getByTestId('create-user').click();
    const createDialog = page.getByRole('dialog');
    await createDialog.getByLabel('用户名').fill(username);
    await createDialog.getByRole('button', { name: '创建', exact: true }).click();

    await expect(page.getByTestId('initial-password-card')).toBeVisible();
    await expect(page.getByText(`用户「${username}」的初始密码`)).toBeVisible();
    await page.keyboard.press('Escape');

    const userID = await findUserId(api, adminToken, username);
    expect(userID, '创建后应能在用户列表查到该账号').toBeTruthy();
    if (userID) track.addUser(userID);

    const row = page.getByTestId('user-row').filter({ hasText: username });
    await expect(row).toBeVisible();
    await row.getByRole('button', { name: '禁用' }).click();
    // 禁用后行内按钮变为「启用」，作为状态已切换的稳定断言
    await expect(row.getByRole('button', { name: '启用' })).toBeVisible();
    await context.close();
  });

  test('创建邀请并撤销', async ({ browser, adminAuth }) => {
    const { context, page } = await openAs(browser, adminAuth, '/platform/invitations');
    await expect(page.getByRole('heading', { name: '邀请管理' })).toBeVisible();

    const email = uniqueEmail();
    await page.locator('#invite-emails').fill(email);
    await page.getByRole('button', { name: '发送邀请' }).click();
    await expect(page.getByText('本次结果')).toBeVisible();
    await expect(page.getByText(email).first()).toBeVisible();

    const row = page.getByRole('row').filter({ hasText: email });
    await expect(row).toBeVisible();
    await row.getByRole('button', { name: '撤销' }).click();
    await page
      .getByRole('dialog')
      .getByRole('button', { name: '撤销', exact: true })
      .click();
    await expect(row.getByText('已撤销')).toBeVisible();
    await context.close();
  });
});
