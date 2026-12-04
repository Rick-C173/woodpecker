/** 知识库权限与隔离：非成员不可见、编辑者可读、成员管理仅管理者/管理员可见。 */

import { test, expect } from './fixtures';
import { addKbMember } from './helpers/api';
import { newContextAs, openAs } from './helpers/browser';
import { uniqueName } from './helpers/env';

test.describe('知识库权限与隔离 @core', () => {
  test('私有库：非成员不可见 404，编辑者可访问但不能管理成员', async ({
    browser,
    api,
    adminToken,
    adminAuth,
    newKb,
    newUser,
  }) => {
    const kb = await newKb({ name: uniqueName('perm') });
    const editor = await newUser({ prefix: 'editor' });
    const outsider = await newUser({ prefix: 'outsider' });
    await addKbMember(api, adminToken, kb.id, editor.id, 'editor');

    // 非成员：列表不可见 + 直接访问显示空态
    const outsiderContext = await newContextAs(browser, outsider.auth);
    const outsiderPage = await outsiderContext.newPage();
    const listLoaded = outsiderPage.waitForResponse(
      (r) => r.url().includes('/api/v1/kbs') && r.request().method() === 'GET',
    );
    await outsiderPage.goto('/kbs');
    await listLoaded;
    await expect(outsiderPage.getByText(kb.name, { exact: true })).toHaveCount(0);
    await outsiderPage.goto(`/kbs/${kb.id}`);
    await expect(outsiderPage.getByText('知识库不存在或无权访问')).toBeVisible();
    await outsiderContext.close();

    // 编辑者：可访问详情、可接入文档，但无成员管理 Tab
    const editorView = await openAs(browser, editor.auth, `/kbs/${kb.id}`);
    await expect(editorView.page.getByRole('heading', { name: kb.name })).toBeVisible();
    await expect(editorView.page.getByText('编辑者').first()).toBeVisible();
    await expect(editorView.page.getByRole('button', { name: '接入知识源' }).first()).toBeVisible();
    await expect(editorView.page.getByRole('button', { name: '成员管理' })).toHaveCount(0);
    await editorView.context.close();

    // 管理员：可见成员管理 Tab
    const adminView = await openAs(browser, adminAuth, `/kbs/${kb.id}`);
    await expect(adminView.page.getByRole('button', { name: '成员管理' })).toBeVisible();
    await adminView.context.close();
  });
});
