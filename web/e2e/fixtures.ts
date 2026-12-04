/**
 * E2E 自定义 fixture：
 *   - api：独立 APIRequestContext（直连后端 /api/v1）
 *   - adminAuth/adminToken：E2E 管理员登录态
 *   - newUser/newKb：通过 API 造数据，测试结束自动清理（禁用用户 / 删除知识库）
 */

import { test as base, expect, type APIRequestContext } from '@playwright/test';

import {
  createKb,
  createReadyUser,
  deleteKb,
  disableUser,
  login,
  type AuthResult,
  type KB,
  type ReadyUser,
} from './helpers/api';
import { ADMIN_PASSWORD, ADMIN_USERNAME, requireAdminPassword, uniqueName } from './helpers/env';

export interface Track {
  addKb: (id: number) => void;
  addUser: (id: number) => void;
}

interface Fixtures {
  api: APIRequestContext;
  adminAuth: AuthResult;
  adminToken: string;
  track: Track;
  newUser: (opts?: { prefix?: string; isAdmin?: boolean }) => Promise<ReadyUser>;
  newKb: (data?: { name?: string; description?: string; visibility?: number }) => Promise<KB>;
}

export const test = base.extend<Fixtures>({
  api: async ({ playwright }, provide) => {
    const context = await playwright.request.newContext();
    await provide(context);
    await context.dispose();
  },

  adminAuth: async ({ api }, provide) => {
    requireAdminPassword();
    const auth = await login(api, ADMIN_USERNAME, ADMIN_PASSWORD);
    if (!auth.is_admin) {
      throw new Error(`E2E_USERNAME=${ADMIN_USERNAME} 必须是管理员账号`);
    }
    await provide(auth);
  },

  adminToken: async ({ adminAuth }, provide) => {
    await provide(adminAuth.token);
  },

  track: async ({ api, adminToken }, provide) => {
    const kbIDs: number[] = [];
    const userIDs: number[] = [];
    const tracker: Track = {
      addKb: (id) => kbIDs.push(id),
      addUser: (id) => userIDs.push(id),
    };
    await provide(tracker);
    // 后进先出：先删库（级联文档/分块），再禁用账号
    for (const id of [...kbIDs].reverse()) {
      await deleteKb(api, adminToken, id).catch(() => {});
    }
    for (const id of [...userIDs].reverse()) {
      await disableUser(api, adminToken, id).catch(() => {});
    }
  },

  newUser: async ({ api, adminToken, track }, provide) => {
    await provide(async (opts) => {
      const user = await createReadyUser(api, adminToken, opts);
      track.addUser(user.id);
      return user;
    });
  },

  newKb: async ({ api, adminToken, track }, provide) => {
    await provide(async (data) => {
      const kb = await createKb(api, adminToken, {
        name: data?.name ?? uniqueName('kb'),
        description: data?.description,
        visibility: data?.visibility,
      });
      track.addKb(kb.id);
      return kb;
    });
  },
});

export { expect };
