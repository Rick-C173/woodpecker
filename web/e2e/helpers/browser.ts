/** 按指定账号打开独立浏览器上下文（用于多角色权限用例）。 */

import type { Browser, BrowserContext, Page } from '@playwright/test';

import { WEB_ORIGIN } from './env';
import type { AuthResult } from './api';
import { storageStateFor } from './storage';

export async function newContextAs(browser: Browser, auth: AuthResult): Promise<BrowserContext> {
  return browser.newContext({
    baseURL: WEB_ORIGIN,
    storageState: storageStateFor(auth),
  });
}

export async function openAs(
  browser: Browser,
  auth: AuthResult,
  path = '/',
): Promise<{ context: BrowserContext; page: Page }> {
  const context = await newContextAs(browser, auth);
  const page = await context.newPage();
  await page.goto(path);
  return { context, page };
}
