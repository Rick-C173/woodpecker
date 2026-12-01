import { defineConfig, devices } from '@playwright/test';

/**
 * Playwright e2e（阶段 E）：五步冒烟（登录→建库→上传→搜索→聊天）。
 * 运行前置：后端已在 :8080（bin/woodpecker-e2e.exe --mode=all）+ 本地账号；
 * 凭证经环境变量注入（不进仓库）：E2E_USERNAME / E2E_PASSWORD。
 * 开发机运行：npm run test:e2e（webServer 复用已在跑的 vite，未跑则自动拉起）。
 */
export default defineConfig({
  testDir: './e2e',
  // serial：五个步骤共享一次登录态与同一个新建知识库，禁止并行打乱顺序
  fullyParallel: false,
  timeout: 120_000,
  // Windows 实测：测试失败后 worker 收尾偶发静止（browser.close 成功后不汇报、
  // 不退出，runner 干等，上游 microsoft/playwright#39736/#39753 同族）。
  // 安全网：到点后 runner 强杀 worker 并打印失败报告，替代无限挂死。
  globalTimeout: 15 * 60_000,
  expect: { timeout: 10_000 },
  reporter: [['list']],
  use: {
    baseURL: 'http://localhost:5173',
    // Windows 实测：retain-on-failure 在失败收尾（打包 trace.zip）处挂死
    // （上游已知问题 microsoft/playwright#38276）——失败摘要打不出来、进程不退出；
    // 本机先关 trace，需要排查失败时临时改回
    trace: 'off',
    // Windows 实测：headful（channel chrome）在后台会话/无交互桌面的 shell 中
    // worker 挂死（900s globalTimeout 到点强杀）；headless + 关 GPU 参数组合稳定，
    // --disable-gpu --no-sandbox 规避 headless shell GPU 崩溃问题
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
