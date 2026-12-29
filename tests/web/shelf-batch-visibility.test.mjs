// node --test tests/web/shelf-batch-visibility.test.mjs
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import test from 'node:test';
import { chromium } from 'playwright';

const asset = name => readFile(new URL('../../kindle-server/web/' + name, import.meta.url), 'utf8');

test('旧版 WebView 首屏隐藏多选栏，书架多选只显示当前可用的操作', async t => {
  const browser = await chromium.launch();
  t.after(() => browser.close());
  const page = await browser.newPage({
    javaScriptEnabled: false, viewport: { width: 390, height: 820 }, isMobile: true,
  });
  // Exercise the real initial markup before any startup code can change hidden attributes.
  page.setDefaultTimeout(4000);
  // An unknown pseudo-class invalidates the whole selector list in legacy WebViews.
  const degrade = css => css.replaceAll(':has(', ':unsupported-has(').replaceAll(':is(', ':unsupported-is(');
  await page.route('**/*', async route => {
    const path = new URL(route.request().url()).pathname;
    if (path === '/') return route.fulfill({ contentType: 'text/html', body: await asset('index.html') });
    if (path.startsWith('/assets/') && path.endsWith('.css')) {
      return route.fulfill({ contentType: 'text/css', body: degrade(await asset(path.slice('/assets/'.length))) });
    }
    return route.abort();
  });
  await page.goto('http://localhost/');
  const dock = page.locator('#shelfBatchActions');
  assert.ok(await dock.isHidden());
  const hits = await page.locator('.nav-btn').evaluateAll(buttons => buttons.map(button => {
    const r = button.getBoundingClientRect();
    return button.contains(document.elementFromPoint(r.x + r.width / 2, r.y + r.height / 2));
  }));
  assert.deepEqual(hits, [true, true, true, true]);

  await page.evaluate(() => {
    document.getElementById('view0').classList.remove('is-active', 'is-visible');
    document.getElementById('view1').classList.add('is-active', 'is-visible');
  });
  const bar = page.locator('#shelfBatchBar');
  assert.ok(await bar.isHidden());
  await page.evaluate(() => {
    document.getElementById('shelfBatchBar').hidden = false;
    document.getElementById('shelfBatchActions').hidden = false;
    document.getElementById('batchRemoveFromGroupBtn').hidden = true;
  });
  assert.ok(await bar.isVisible());
  assert.ok(await page.locator('#view1 .shelf-card-head').isHidden());
  assert.deepEqual(await dock.locator('button:visible').allTextContents(), ['分组', '置顶', '标为读完', '更多']);
});
