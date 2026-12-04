/** E2E 环境变量与唯一数据生成。 */

export const WEB_ORIGIN = process.env.E2E_WEB_ORIGIN ?? 'http://localhost:5173';
export const API_URL = process.env.E2E_API_URL ?? 'http://127.0.0.1:8080/api/v1';
export const ADMIN_USERNAME = process.env.E2E_USERNAME ?? 'root';
export const ADMIN_PASSWORD = process.env.E2E_PASSWORD ?? '';

/** 管理员凭证必填：缺失时给出明确错误，避免静默跑出一堆 401。 */
export function requireAdminPassword(): string {
  if (!ADMIN_PASSWORD) {
    throw new Error(
      'E2E_PASSWORD 未设置：本地执行 `E2E_PASSWORD=root npx playwright test`（CI 由 workflow env 注入）',
    );
  }
  return ADMIN_PASSWORD;
}

let seq = 0;

/** 唯一名称（用户名/知识库名）：时间戳 + 进程内序号 + 随机串，避免并行与重复运行冲突。 */
export function uniqueName(prefix: string): string {
  seq += 1;
  return `e2e-${prefix}-${Date.now().toString(36)}-${seq}-${Math.random().toString(36).slice(2, 6)}`;
}

/** 满足 ≥8 位的一次性密码。 */
export function uniquePassword(): string {
  return `E2e-${Math.random().toString(36).slice(2, 10)}-9`;
}

/** 唯一测试邮箱（邀请用例）。 */
export function uniqueEmail(prefix = 'invite'): string {
  return `${uniqueName(prefix)}@example.com`;
}
