// 五步冒烟直跑执行器（cjs）：绕过 @playwright/test runner 的 worker 派生
// （本机 agent shell 实测 runner 在 CDP 握手处挂死，而直接 launch 完全正常）。
// 流程与断言镜像 e2e/smoke.spec.ts；结束用 process.exit 规避 Windows
// browser.close() 挂死（上游已知问题），chrome 残留进程由外层清理。
const { chromium } = require('@playwright/test');

const USERNAME = process.env.E2E_USERNAME || 'root';
const PASSWORD = process.env.E2E_PASSWORD || '';
if (!PASSWORD) {
  console.error('需要 E2E_PASSWORD');
  process.exit(2);
}

const ok = (msg) => console.log(`PASS ${msg}`);

async function main() {
  const browser = await chromium.launch({
    channel: 'chrome',
    headless: true,
    args: ['--disable-gpu', '--no-sandbox'],
  });
  const page = await browser.newPage({ viewport: { width: 1280, height: 800 } });
  page.setDefaultTimeout(15_000);
  const base = 'http://localhost:5173';
  const shot = (n) => page.screenshot({ path: `test-results/${n}.png`, fullPage: true });

  try {
    // ① 登录 → /kbs
    await page.goto(`${base}/login`);
    await page.getByPlaceholder('登录名、邮箱或手机号').fill(USERNAME);
    await page.getByPlaceholder('密码').fill(PASSWORD);
    await page.getByRole('button', { name: '登录', exact: true }).click();
    await page.waitForURL(/\/kbs$/, { timeout: 20_000 });
    await page.getByRole('link', { name: '知识库', exact: true }).waitFor({ state: 'visible' });
    await page.getByTestId('command-palette-trigger').waitFor({ state: 'visible' });
    ok('① 登录进入知识库列表');

    // ② 建库 → 详情（空态与页头可能各有一个「新建知识库」按钮）
    const kbName = `e2e-${Date.now()}`;
    await page.getByRole('button', { name: '新建知识库' }).first().click();
    await page.getByLabel('名称 *').fill(kbName);
    await page.getByRole('button', { name: '创建', exact: true }).click();
    await page.getByRole('dialog').waitFor({ state: 'hidden' });
    await page.getByText(kbName).first().click();
    const kbUrl = page.url();
    if (!/\/kbs\/\d+$/.test(kbUrl)) throw new Error(`详情页 URL 异常: ${kbUrl}`);
    await page.getByRole('heading', { name: kbName }).waitFor({ state: 'visible' });
    ok(`② 建库成功 ${kbName} -> ${kbUrl}`);

    // ③ 上传 sample.md → 摄取至已就绪（worker + embedding 模型）
    await page.getByRole('button', { name: '接入知识源' }).first().click();
    const dialog = page.getByRole('dialog');
    await dialog.getByRole('button', { name: '上传文件' }).click();
    await dialog.locator('input[type="file"]').setInputFiles('e2e/fixtures/sample.md');
    await dialog.getByRole('button', { name: /上传 1 个文件/ }).click();
    const started = Date.now();
    for (;;) {
      const failed = await page
        .getByText('失败')
        .first()
        .isVisible()
        .catch(() => false);
      const ready = await page
        .getByText('已就绪')
        .first()
        .isVisible()
        .catch(() => false);
      if (ready) break;
      if (failed) throw new Error('摄取失败（模型服务或 worker 异常）');
      if (Date.now() - started > 180_000) throw new Error('摄取超时 180s');
      await page.waitForTimeout(2_000);
    }
    ok('③ 文档摄取至已就绪');

    // ④ 检索命中
    await page.goto(`${kbUrl}/search`);
    await page.getByPlaceholder('输入关键词检索（如：限流实现）').fill('啄木鸟冒烟');
    await page
      .getByTestId('search-result-card')
      .first()
      .waitFor({ state: 'visible', timeout: 30_000 });
    const counter = await page.getByText('共', { exact: false }).first().textContent();
    if (!/共 [1-9]\d* 条命中/.test(counter || '')) throw new Error(`命中计数异常: ${counter}`);
    ok(`④ 检索命中（${(counter || '').trim()}）`);

    // ⑤ SSE 问答（带引用）
    await page.goto(`${kbUrl}/chat`);
    await page.getByTestId('new-conversation').click();
    await page.waitForURL(/\/chat\/\d+$/, { timeout: 20_000 });
    await page.getByTestId('chat-input').fill('这份文档的关键词是什么？');
    await page.getByTestId('chat-send').click();
    await page
      .getByTestId('message-assistant-pending')
      .waitFor({ state: 'visible', timeout: 60_000 });
    await page
      .getByTestId('message-assistant-pending')
      .waitFor({ state: 'hidden', timeout: 180_000 });
    const errCards = await page.getByTestId('chat-error-card').count();
    if (errCards !== 0) throw new Error(`出现 ${errCards} 个错误卡片`);
    const winText = await page.getByTestId('chat-window').textContent();
    if (!winText.includes('啄木鸟冒烟')) throw new Error('回答未包含引用关键词');
    ok('⑤ SSE 问答完成且回答含引用内容');

    console.log('SMOKE ALL PASSED');
    process.exit(0);
  } catch (e) {
    console.error(`FAIL: ${e.message.split('\n')[0]}`);
    try {
      await shot('smoke-failure');
    } catch {
      /* ignore */
    }
    process.exit(1);
  }
}

main();
