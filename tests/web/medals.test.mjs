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
  assert.equal(await p.locator([act('flip'), act('play'), act('reveal')].join(',')).count(), 0);
  await p.waitForTimeout(350);
  assert.notEqual(await frame(), first, 'the scene animates without a drag');
  await p.waitForTimeout(5200);
  const second = await frame();
  await p.waitForTimeout(420);
  assert.notEqual(await frame(), second, 'the scene is still animating after one full cycle');
  const rect = await p.locator('#mdSurface').boundingBox();
  await p.mouse.move(rect.x + 20, rect.y + 60);
  await p.mouse.down();
  await p.mouse.move(rect.x + 90, rect.y + 85, { steps: 6 });
  await p.mouse.up();
  await p.waitForTimeout(750);
  await p.click(act('name'));
  await p.fill('#mdName', '木棉');
  await p.click('#mdSignature [type=submit]');
  await p.waitForSelector('#mdSurface[data-face="背面"]');
  await p.tap('#mdSurface');
  await p.waitForSelector('#mdSurface[data-face="正面"]');
  await p.goBack();
  await p.waitForSelector('#mdShelf');
  await p.keyboard.press('Escape');
  await p.waitForSelector('#medalModal', { state: 'detached' });
  await p.click('#openMedalsBtn');
  await p.click(act('name'));
  assert.equal(await p.inputValue('#mdName'), '木棉');
});
run('320px, dark theme, Canvas fallback, all four families and locked artwork', async (t) => {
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
      assert.equal(await p.locator(act('reveal')).count(), 0);
      assert(await p.isHidden('#mdSurface'));
      assert.equal(await p.innerText('#mdInfo h2'), '隐藏彩蛋');
    } else {
      await p.waitForSelector('#mdSurface[data-renderer=canvas2d] canvas.cpuPreview');
      assert.equal(await p.locator(act('play')).count(), 0);
    }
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

run('sheet and page transitions, rapid return and reduced motion', async (t) => {
  const p = await setup(t);
  const card = p.locator('#medalModal .md-card');
  await card.evaluate((el) => Promise.all(el.getAnimations().map((a) => a.finished)));
  assert.match(await card.evaluate((el) => getComputedStyle(el).transitionProperty), /transform/);
  await p.evaluate(() => {
    const click = (selector) => document.querySelector(selector).click();
    click('[data-family=month]');
    click('#mdGrid .md-item');
    click('#mdStage [data-action=next]');
    click('#medalModal [data-action=back]');
  });
  await p.check('#mdOnly');
  await p.uncheck('#mdOnly');
  const exit = await card.evaluate((el) => {
    el.querySelector('[data-action=close]').click();
    return el.getAnimations().some((anim) => anim.transitionProperty === 'transform');
  });
  assert(exit, 'sheet slides down before removal');
  await p.waitForSelector('#medalModal', { state: 'detached' });
  await p.emulateMedia({ reducedMotion: 'reduce' });
  await p.click('#openMedalsBtn');
  await p.click(act('feature'));
  assert(await p.isHidden('#mdLibrary'));
  assert.equal(await card.evaluate((el) => el.getAnimations({ subtree: true }).length), 0);
  await p.press('#mdSurface', 'Enter');
  await p.waitForSelector('#mdSurface[data-face="背面"]');
});

run('weekly banner follows the gallery calendar and the three-of-five progress before lazy loading', async (t) => {
  const page = await browser.newPage({ viewport: { width: 320, height: 800 }, isMobile: true, hasTouch: true });
  t.after(() => page.close());
  const assets = [];
  page.on('request', (r) => assets.push(new URL(r.url()).pathname));
  await page.goto(base);
  await page.waitForFunction(() => S.authenticated && S.readingStats?.ok);
  assert.equal(await page.locator('#statsKpis + #openMedalsBtn').count(), 1);
  assert.equal(await page.locator('.stats-head-actions #openMedalsBtn').count(), 0);
  assert(await page.locator('#openMedalsBtn').evaluate((b) =>
    b.scrollWidth <= b.clientWidth && b.getBoundingClientRect().bottom <=
      document.querySelector('#statsRichBody').getBoundingClientRect().top
  ));
  const simulate = (today, daily) => page.evaluate(({ today, daily }) => {
    S.readingStats = { ok: true, format: 'v2', hasData: true, today, daily };
    renderReadingStatsCard();
  }, { today, daily });
  const days = [
    { date: '20261214', sec: 67 * 60 },
    { date: '20261215', sec: 66 * 60 },
    { date: '20261217', sec: 29 * 60 },
    { date: '20261217', sec: 5 * 60 },
    { date: '20261218', sec: 180 * 60 },
  ];
  const progress = page.locator('.weekly-track');
  const coin = page.locator('.weekly-coin');
  const fraction = () => progress.evaluate((el) =>
    el.firstElementChild.getBoundingClientRect().width / el.getBoundingClientRect().width);
  await simulate('20261217', days.slice(0, 1));
  assert(Math.abs(await fraction() - 1 / 3) < .001);
  await simulate('20261217', days);
  assert.equal(await page.innerText('#weeklyName'), '冰湖星轨 · 第 51 周');
  assert.equal(await page.innerText('#weeklyHint'), '2/3 · 再读 18 分钟');
  assert(Math.abs(await fraction() - 2 / 3) < .001);
  assert.match(await coin.evaluate(el => getComputedStyle(el).filter), /saturate/);
  const shadow = await coin.evaluate(el => getComputedStyle(el).boxShadow);
  const height = () => page.locator('#openMedalsBtn').evaluate(el => el.offsetHeight);
  const pendingHeight = await height();
  await simulate('20261217', [...days, { date: '20261217', sec: 47 * 60 }]);
  assert.equal(await page.innerText('#weeklyHint'), '✓ 已获得');
  assert(await progress.isHidden());
  assert.equal(await height(), pendingHeight);
  assert.equal(await coin.evaluate(el => getComputedStyle(el).filter), 'none');
  assert.notEqual(await coin.evaluate(el => getComputedStyle(el).boxShadow), shadow);
  await simulate('20270101', []);
  assert.equal(await page.textContent('#weeklyStamp'), '2026 ✦ W53');
  assert.match(await page.innerText('#weeklyHint'), /^0\/3/);
  assert.equal(await fraction(), 0);
  assert.equal(await coin.evaluate(el => getComputedStyle(el).boxShadow), shadow);
  await simulate('20270104', []);
  assert.equal(await page.textContent('#weeklyStamp'), '2027 ✦ W01');
  assert(!assets.some((path) => path.includes('reading-medals')));
  await page.tap('#openMedalsBtn');
  await page.waitForSelector('#mdFeature button');
  assert.equal(await page.innerText('#mdFeature strong'), '月落松林');

  // Compare the lightweight status preview to the full catalogue, including
  // years with a different number of Thursdays in each season.
  await page.click(act('close'));
  await page.waitForSelector('#medalModal', { state: 'detached' });
  const differences = await page.evaluate(async () => {
    const { edition, shift, evaluate, progress } = await import('/assets/reading-medals.js');
    const mismatches = [];
    for (const year of [2025, 2026, 2027, 2028, 2029, 2030]) {
      for (const m of edition(year).filter((m) => m.period === 'week')) {
        const n = Number(m.number);
        const today = shift(m.issue, n % 7);
        const daily = Array.from({ length: n % 7 + 1 }, (_, i) =>
          ({ date: shift(m.issue, i), sec: (n * 321 + i * 259) % 4900 }));
        S.readingStats = { ok: true, today, daily };
        document.querySelector('#stWeek').textContent = m.number;
        await Promise.resolve();
        const hint = document.querySelector('#weeklyHint').textContent;
        const rows = daily.map(({ date, sec }) => [date, sec]);
        const p = progress(m, evaluate(m, rows, today).current);
        const remaining = hint.match(/再读 (\d+) 分钟/);
        if (remaining) rows.at(-1)[1] += Number(remaining[1]) * 60;
        if (document.querySelector('#weeklyName').textContent !== m.name + ' · 第 ' + n + ' 周' ||
            document.querySelector('.weekly-coin').style.getPropertyValue('--enamel') !== m.enamel ||
            !hint.startsWith(p.won ? '✓ 已获得' : p.passed + '/3') ||
            (remaining && !evaluate(m, rows, today).current.earned)) mismatches.push(m.id);
      }
    }
    return mismatches;
  });
  assert.deepEqual(differences, []);
});

run('only bottom-attached sheets slide vertically, floating dialogs scale in place', async (t) => {
  const p = await setup(t, 550);
  const card = p.locator('#medalModal .md-card');
  for (const width of [550, 551, 1040]) {
    if (width !== 550) {
      await p.setViewportSize({ width, height: 810 });
      await p.click('#openMedalsBtn');
    }
    await p.waitForSelector('#medalModal.is-open');
    const exit = await card.evaluate(async (el) => {
      await Promise.all(el.getAnimations().map((animation) => animation.finished));
      const rect = el.getBoundingClientRect();
      el.querySelector('[data-action=close]').click();
      const motion = el.getAnimations().find((a) => a.transitionProperty === 'transform');
      motion.finish();
      const matrix = new DOMMatrixReadOnly(getComputedStyle(el).transform);
      return { gap: innerHeight - rect.bottom, height: rect.height, dy: matrix.f, scale: matrix.a };
    });
    if (width === 550) {
      assert(Math.abs(exit.gap) < 1 && Math.abs(exit.dy - exit.height) < 1);
      assert.equal(exit.scale, 1);
    } else {
      assert(exit.gap > 0);
      assert.equal(exit.dy, 0);
      assert(exit.scale > .9 && exit.scale < 1);
    }
    await p.waitForSelector('#medalModal', { state: 'detached' });
  }
});
