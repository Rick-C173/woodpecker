import { defineConfig, devices } from '@playwright/test';

/**
 * Playwright e2e：
 *   - @core：认证守卫、知识库权限、应用壳层、五步冒烟（PR 门禁）
 *   - @nightly：管理端等低频但重要的链路（nightly / 手动全量）
 * 运行前置：后端已在 :8080（bin/woodpecker-e2e --mode=all），本地账号经
 * E2E_USERNAME / E2E_PASSWORD 注入；测试数据通过 API 创建并在用例结束后清理。
 * 开发机运行：E2E_PASSWORD=root npm run test:e2e（webServer 复用已在跑的 vite）。
 */
export default defineConfig({
  testDir: './e2e',
  // 单 worker：避免共享 E2E 库上的默认模型/限流相互干扰；用例本身通过独立数据隔离
  fullyParallel: false,
  workers: 1,
  timeout: 120_000,
  // Windows 实测：测试失败后 worker 收尾偶发静止（browser.close 成功后不汇报、
  // 不退出，runner 干等，上游 microsoft/playwright#39736/#39753 同族）。
  // 安全网：到点后 runner 强杀 worker 并打印失败报告，替代无限挂死。
  globalTimeout: 20 * 60_000,
  expect: { timeout: 10_000 },
  reporter: [['list']],
  outputDir: 'test-results',
  use: {
    baseURL: process.env.E2E_WEB_ORIGIN ?? 'http://localhost:5173',
    // Windows 实测：retain-on-failure 在失败收尾（打包 trace.zip）处挂死
    // （上游已知问题 microsoft/playwright#38276）——本机保持 off，CI（Linux）保留失败现场
    trace: process.env.CI ? 'retain-on-failure' : 'off',
    screenshot: 'only-on-failure',
    // Windows 实测：headful（channel chrome）在后台会话/无交互桌面的 shell 中
    // worker 挂死（globalTimeout 到点强杀）；headless + 关 GPU 参数组合稳定。
    headless: true,
    launchOptions: {
      args: ['--disable-gpu', '--no-sandbox'],
    },
    viewport: { width: 1280, height: 800 },
  },
  webServer: {
    command: 'npm run dev',
    url: 'http://localhost:5173',
    reuseExistingServer: true,
    timeout: 60_000,
  },
  projects: [
    {
      name: 'chromium',
      use: {
        ...devices['Desktop Chrome'],
        // Windows 实测：playwright 自带 chromium（headless shell 与完整版）的
        // worker 都会中途挂死且 timeout 失效；本机 Chrome 频道稳定（同 browser_use）。
        // CI（Linux）没有 Chrome，使用 playwright install 的 chromium。
        channel: process.env.CI ? undefined : 'chrome',
      },
    },
  ],
});
