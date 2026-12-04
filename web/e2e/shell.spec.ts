/** 侧栏折叠、分割线/头像对齐、命令面板与移动端抽屉。 */

import { test, expect } from './fixtures';
import { openAs } from './helpers/browser';

test.describe('应用壳层 @core', () => {
  test('桌面：折叠后分割线居中、头像 hover 区与头像对齐', async ({ browser, adminAuth }) => {
    const { context, page } = await openAs(browser, adminAuth, '/');
    const sidebar = page.getByTestId('sidebar');
    await expect(sidebar).toBeVisible();

    const expanded = await sidebar.boundingBox();
    expect(expanded).not.toBeNull();
    expect(expanded!.width).toBeGreaterThan(100);

    await page.getByTestId('sidebar-toggle').click();
    await expect
      .poll(async () => (await sidebar.boundingBox())?.width ?? 0)
      .toBeLessThan(80);
    const collapsed = await sidebar.boundingBox();
    expect(collapsed).not.toBeNull();

    // 分组分割线占满内宽且水平居中
    const divider = page.getByTestId('nav-group-divider').first();
    await expect(divider).toBeVisible();
    const dividerBox = await divider.boundingBox();
    expect(dividerBox).not.toBeNull();
    expect(dividerBox!.width).toBeGreaterThan(20);
    expect(
      Math.abs(
        dividerBox!.x + dividerBox!.width / 2 - (collapsed!.x + collapsed!.width / 2),
      ),
    ).toBeLessThanOrEqual(1.5);

    // 折叠态头像触发器：hover 底色范围与头像中心对齐
    const trigger = page.getByTestId('user-menu-trigger');
    const avatar = trigger.getByTestId('user-avatar');
    await expect(avatar).toBeVisible();
    const triggerBox = await trigger.boundingBox();
    const avatarBox = await avatar.boundingBox();
    expect(triggerBox).not.toBeNull();
    expect(avatarBox).not.toBeNull();
    expect(
      Math.abs(
        triggerBox!.x + triggerBox!.width / 2 - (avatarBox!.x + avatarBox!.width / 2),
      ),
    ).toBeLessThanOrEqual(1.5);
    expect(avatarBox!.x).toBeGreaterThanOrEqual(triggerBox!.x - 0.5);
    expect(avatarBox!.x + avatarBox!.width).toBeLessThanOrEqual(
      triggerBox!.x + triggerBox!.width + 0.5,
    );

    await page.getByTestId('sidebar-toggle').click();
    await expect.poll(async () => (await sidebar.boundingBox())?.width ?? 0).toBeGreaterThan(100);
    await context.close();
  });

  test('命令面板：Ctrl/Cmd+K 打开，Esc 关闭', async ({ browser, adminAuth }) => {
    const { context, page } = await openAs(browser, adminAuth, '/');
    await expect(page.getByTestId('chat-home')).toBeVisible();
    const shortcut = process.platform === 'darwin' ? 'Meta+K' : 'Control+K';
    await page.keyboard.press(shortcut);
    await expect(page.getByTestId('command-palette')).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(page.getByTestId('command-palette')).toBeHidden();
    await context.close();
  });
});

test.describe('移动端导航 @core', () => {
  test.use({ viewport: { width: 390, height: 844 } });

  test('抽屉可打开，点击遮罩可关闭', async ({ browser, adminAuth }) => {
    const { context, page } = await openAs(browser, adminAuth, '/');
    const sidebar = page.getByTestId('sidebar');
    await expect(sidebar).toBeVisible();
    const closedBox = await sidebar.boundingBox();
    expect(closedBox).not.toBeNull();
    expect(closedBox!.x).toBeLessThan(0);

    await page.getByTestId('sidebar-mobile-toggle').click();
    await expect(page.getByTestId('sidebar-backdrop')).toBeVisible();
    await expect.poll(async () => (await sidebar.boundingBox())?.x ?? -1).toBeGreaterThanOrEqual(0);

    await page.getByTestId('sidebar-backdrop').click({ position: { x: 380, y: 400 } });
    await expect(page.getByTestId('sidebar-backdrop')).toHaveCount(0);
    await expect.poll(async () => (await sidebar.boundingBox())?.x ?? 0).toBeLessThan(0);
    await context.close();
  });
});
