// With the Box simulator running, set BOX_SIM_URL and run node --test tests/web/medals.test.mjs
import test, { before, after } from 'node:test';
import assert from 'node:assert/strict';
import { chromium } from 'playwright';

const base = process.env.BOX_SIM_URL;
let browser;
before(async () => {
  if (!base) return;
  assert.match(base, /^http:\/\/(localhost|127\.0\.0\.1):\d+\/?$/);
  browser = await chromium.launch(
    process.platform === 'darwin' ? { channel: 'chromium', args: ['--enable-gpu', '--use-angle=metal'] } : {}
  );
});
after(async () => browser?.close());
const run = (name, fn) => test(name, { skip: !base }, fn);

async function setup(t, width = 390, disableGL = false) {
  const p = await browser.newPage({ viewport: { width, height: 810 }, hasTouch: true, isMobile: true });
  p.setDefaultTimeout(6500);
  const errors = [],
    requests = [];
  p.on('pageerror', (e) => errors.push(e.message));
  p.on('request', (req) => requests.push(new URL(req.url()).pathname));
  if (disableGL)
    await p.addInitScript(() => {
      const get = HTMLCanvasElement.prototype.getContext;
      HTMLCanvasElement.prototype.getContext = function (k, ...args) {
        return k === 'webgl2' ? null : get.call(this, k, ...args);
      };
    });
  t.after(async () => {
    await p.close();
    assert.deepEqual(errors, []);
  });
  await p.goto(base);
  await p.waitForFunction(() => S.authenticated && S.readingStats?.ok);
  assert(!requests.some((p) => p.includes('reading-medals')));
  const n = requests.filter((x) => x === '/api/reading-stats').length;
  await p.click('#openMedalsBtn');
  await p.waitForSelector('#mdFeature button');
  assert.equal(requests.filter((x) => x === '/api/reading-stats').length, n);
  return p;
}
const act = (name) => '#medalModal [data-action="' + name + '"]';
run('lazy collection, drag, flip, signature and return without a new stats request', async (t) => {
  const p = await setup(t);
  assert.equal(await p.locator('#medalModal [data-family]').count(), 4);
  await p.click(act('feature'));
  await p.waitForSelector('#mdSurface[data-renderer="webgl2"]');
  const frame = () =>
    p.locator('.glPreview').evaluate(async (c) => {
      const blob = await new Promise((resolve) => c.toBlob(resolve));
      const digest = await crypto.subtle.digest('SHA-256', await blob.arrayBuffer());
      return [...new Uint8Array(digest)].join('-');
    });
  const first = await frame();
  await p.waitForTimeout(350);
  assert.notEqual(await frame(), first, 'the scene animates without a drag');
  const rect = await p.locator('#mdSurface').boundingBox();
  await p.mouse.move(rect.x + 20, rect.y + 60);
  await p.mouse.down();
  await p.mouse.move(rect.x + 90, rect.y + 85, { steps: 6 });
  await p.mouse.up();
  await p.waitForTimeout(750);
  await p.click(act('name'));
  await p.fill('#mdName', '木棉');
  await p.click('#mdSignature [type=submit]');
  await p.waitForFunction(() => document.querySelector('#mdStage [data-action=flip]').textContent === '看正面');
  await p.click(act('flip'));
  await p.waitForFunction(() => document.querySelector('#mdStage [data-action=flip]').textContent === '看背面');
  await p.goBack();
  await p.waitForSelector('#mdShelf');
  await p.keyboard.press('Escape');
  await p.waitForSelector('#medalModal', { state: 'detached' });
  await p.click('#openMedalsBtn');
  await p.click(act('name'));
  assert.equal(await p.inputValue('#mdName'), '木棉');
});
run('320px, dark theme, Canvas fallback, all four families and hidden previews', async (t) => {
  const p = await setup(t, 320, true);
  await p.evaluate(() => (document.documentElement.dataset.theme = 'dark'));
  for (const [family, count] of [
    ['week', 52],
    ['month', 12],
    ['hours', 35],
    ['secret', 30],
  ]) {
    await p.click('[data-family=' + family + ']');
    assert((await p.locator('#mdGrid button').count()) >= count);
    assert(
      await p
        .locator('#medalModal .md-card, #mdShelf, #mdGrid')
        .evaluateAll((list) => list.every((e) => e.scrollWidth <= e.clientWidth + 1))
    );
    const target =
      family === 'secret'
        ? p.locator('#mdGrid .md-item:not(.earned)').first()
        : p.locator('#mdGrid .md-item').first();
    await target.click();
    if (family === 'secret') {
      await p.click(act('reveal'));
    }
    await p.waitForSelector('#mdSurface[data-renderer=canvas2d] canvas.cpuPreview');
    assert(await p.isDisabled(act('play')));
    await p.click(act('back'));
    await p.check('#mdOnly');
    assert.equal(await p.locator('#mdGrid button:not(.earned)').count(), 0);
    await p.uncheck('#mdOnly');
  }
});
run('existing stats refresh updates awards and handles an empty ledger', async (t) => {
  const p = await setup(t);
  await p.evaluate(() => {
    S.readingStats = { ok: true, today: '20260102', format: 'v2', daily: [], totalSec: 0 };
    renderReadingStatsCard();
  });
  await p.waitForFunction(() => document.querySelector('#mdCount').textContent.includes(' 0 /'));
  await p.evaluate(() => {
    S.readingStats = {
      ...S.readingStats,
      hasData: true,
      totalSec: 10800,
      daily: ['20251229', '20251230', '20251231'].map((date) => ({ date, sec: 3600 })),
    };
    renderReadingStatsCard();
  });
  await p.waitForSelector('[data-id="week-2026-W01"].earned');
  await p.selectOption('#mdYear', '2025');
  await p.click('[data-family=hours]');
  assert.equal(await p.locator('#mdGrid .earned').count(), 2);
  await p.click('[data-id=hours-3]');
  assert.match(await p.innerText('#mdInfo'), /2025.12.31/);
});
