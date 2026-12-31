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
  await p.waitForFunction(() => S.authenticated && S.readingStatsSig && S.readingStats?.ok && !_statsReqLock);
  assert(!requests.some((p) => p.includes('reading-medals')));
  const n = requests.filter((x) => x === '/api/reading-stats').length;
  await p.click('#openMedalsBtn');
  await p.waitForSelector('#mdDetail');
  await p.click(act('back'));
  await p.waitForSelector('#mdFeature button');
  await p.waitForFunction(() => {
    const canvas = document.querySelector('#mdFeature canvas');
    return canvas?.getContext('2d').getImageData(80, 80, 1, 1).data[3] > 0;
  });
  assert.equal(requests.filter((x) => x === '/api/reading-stats').length, n);
  return p;
}
const act = (name) => '#medalModal [data-action="' + name + '"]';
// Check pixels as well as CSS, since a shared surface can retain an old frame.
async function checkMedalColor(p, won) {
  await p.waitForSelector('#mdSurface[role=' + (won ? 'button' : 'img') + '][data-face="正面"]');
  const { filter, spread, opaque } = await p.locator('#mdSurface canvas:visible').evaluate((canvas) => {
    const sample = document.createElement('canvas');
    sample.width = sample.height = 64;
    const ctx = sample.getContext('2d');
    ctx.drawImage(canvas, 0, 0, 64, 64);
    const pixels = ctx.getImageData(0, 0, 64, 64).data;
    let spread = 0, opaque = 0;
    for (let i = 0; i < pixels.length; i += 4) {
      if (pixels[i + 3] < 250) continue;
      opaque++;
      const [r, g, b] = pixels.subarray(i, i + 3);
      spread = Math.max(spread, Math.max(r, g, b) - Math.min(r, g, b));
    }
    return { filter: getComputedStyle(canvas).filter, spread, opaque };
  });
  assert.doesNotMatch(filter, /grayscale/);
  assert(opaque > 1000, 'front is drawn');
  assert(won ? spread > 30 : spread <= 2, 'unexpected color spread ' + spread);
}

run('lazy collection, drag, flip, signature and return without a new stats request', async (t) => {
  const p = await setup(t);
  assert.equal(await p.locator('#medalModal [data-family]').count(), 4);
  await p.click('[data-family=week]');
  await p.locator('#mdGrid .earned').first().click();
  await p.waitForSelector('#mdSurface[role=button][data-renderer="webgl2"]');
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
run('locked medals stay grey and still while arrows update the detail in place', async (t) => {
  const p = await setup(t);
  await p.setViewportSize({ width: 390, height: 580 });
  await p.evaluate(() => {
    S.readingStats = {
      ok: true, today: '20260109', format: 'v2', hasData: true, totalSec: 10800,
      daily: ['20251229', '20251230', '20251231'].map((date) => ({ date, sec: 3600 })),
    };
    renderReadingStatsCard();
  });
  await p.click('[data-family=week]');
  const item = p.locator('[data-id="week-2026-W02"]');
  assert.doesNotMatch(await item.innerText(), /远山新霁/);
  assert.doesNotMatch(await item.getAttribute('aria-label'), /远山新霁/);
  assert.doesNotMatch(await p.innerText('#mdFeature'), /远山新霁/);
  await p.click(act('feature'));
  await p.waitForSelector('#mdSurface[role=img][data-face="正面"]');
  assert.equal(await p.innerText('#mdInfo h2'), '第 2 周');
  const canvas = p.locator('#mdSurface canvas:visible');
  await checkMedalColor(p, false);
  const frame = () => canvas.evaluate(c => c.toDataURL());
  const first = await frame();
  const rect = await canvas.boundingBox();
  await p.touchscreen.tap(rect.x + 40, rect.y + 60);
  await p.mouse.move(rect.x + 60, rect.y + 60);
  await p.mouse.down();
  await p.mouse.move(rect.x + 180, rect.y + 100, { steps: 4 });
  await p.mouse.up();
  await p.dispatchEvent('#mdSurface', 'keydown', { key: 'Enter' });
  await p.click(act('name'));
  await p.fill('#mdName', '木棉');
  await p.click('#mdSignature [type=submit]');
  await p.waitForTimeout(450);
  assert.ok((await frame()) === first, 'touch, keyboard and signature cannot move a locked medal');
  const layout = await p.evaluate(() => {
    const detail = document.querySelector('#mdDetail');
    const nodes = [...detail.querySelectorAll('#mdStage, button, #mdInfo h2, .md-goals, .md-condition')];
    detail.scrollTop = 36;
    const before = nodes.map(n => n.getBoundingClientRect().top);
    const next = detail.querySelector('[data-action=next]');
    next.focus({ preventScroll: true });
    next.click();
    return {
      scroll: detail.scrollTop,
      stable: nodes.every((n, i) => n.isConnected && n.getBoundingClientRect().top === before[i]),
      animations: detail.getAnimations({ subtree: true }).length, focused: document.activeElement === next,
    };
  });
  assert.deepEqual(layout, { scroll: 36, stable: true, animations: 0, focused: true });
  await p.waitForSelector('#mdSurface[role=button][data-face="正面"]');
  assert.equal(await p.innerText('#mdInfo h2'), '月落松林');
  await checkMedalColor(p, true);
  await p.click(act('prev'));
  await p.waitForSelector('#mdSurface[role=img][data-face="正面"]');
  assert.ok((await frame()) === first, 'returning to the locked medal restores its still front');
});

for (const disableGL of [false, true]) {
  run('hour details separate earned and upcoming goals, ' + (disableGL ? 'Canvas' : 'WebGL'), async (t) => {
    const p = await setup(t, disableGL ? 320 : 393, disableGL);
    if (disableGL) await p.evaluate(() => document.documentElement.dataset.theme = 'dark');
    const setTotal = (totalSec) => p.evaluate((totalSec) => {
      S.readingStats = { ok: true, today: '20261218', format: 'v2', hasData: true, totalSec, daily: [] };
      renderReadingStatsCard();
    }, totalSec);
    await setTotal(45 * 3600 + 26 * 60);
    await p.click('[data-family=hours]');
    await p.click('[data-id=hours-20]');
    await checkMedalColor(p, true);
    assert.equal(await p.getAttribute('#mdSurface', 'data-renderer'), disableGL ? 'canvas2d' : 'webgl2');
    assert.equal(await p.innerText('#mdGoal'), '已达成 20 小时');
    assert.match(await p.innerText('#mdConditions'), /45 小时 26 分钟/);
    assert.deepEqual(await p.locator('.md-target > *').allTextContents(), ['下一枚 · 50 小时', '还差 4 小时 34 分钟']);
    const width = await p.locator('#mdProgress i').evaluate(el => parseFloat(el.style.width));
    assert(Math.abs(width - 90.8667) < 0.001);
    assert(await p.locator('.md-goals').evaluate(el => el.scrollWidth <= el.clientWidth));
    await p.click(act('next'));
    assert.equal(await p.innerText('#mdGoal'), '已达成 30 小时');
    await p.click(act('next'));
    await checkMedalColor(p, false);
    assert.equal(await p.innerText('#mdMedalName'), '50 小时');
    assert.equal(await p.innerText('#mdGoal'), '目标 50 小时');
    await p.click(act('prev'));
    await checkMedalColor(p, true);
    await p.click(act('next'));
    await checkMedalColor(p, false);
    await setTotal(50 * 3600);
    await checkMedalColor(p, true);
    assert.equal(await p.innerText('#mdGoal'), '已达成 50 小时');
    assert.deepEqual(await p.locator('.md-target > *').allTextContents(), ['下一枚 · 75 小时', '还差 25 小时']);
    await setTotal(10000 * 3600);
    await p.waitForSelector('#mdProgress', { state: 'hidden' });
    assert.equal(await p.locator('.md-target').count(), 0);
    assert.equal(await p.innerText('#mdGoal'), '已达成 50 小时');
  });
}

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
  await p.click('[data-family=week]');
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
  await p.click('#mdYearButton');
  assert.equal(await p.locator('#mdYears [aria-selected=true]').innerText(), '2026 年');
  await p.keyboard.press('Escape');
  assert.ok(await p.locator('#mdYears').isHidden());
  await p.click('#mdYearButton');
  await p.click('#mdYears [data-year="2025"]');
  assert.equal(await p.locator('#mdYearLabel').innerText(), '2025 年');
  await p.waitForSelector('[data-id="week-2025-W01"]');
  await p.click('[data-family=hours]');
  assert.equal(await p.locator('#mdGrid .earned').count(), 2);
  await p.click('[data-id=hours-3]');
  assert.match(await p.innerText('#mdInfo'), /2025.12.31/);
});

run('first tap, slight drift after a swipe, and reopening a closing medal sheet', async t => {
  const p = await browser.newPage({viewport:{width:390,height:844},hasTouch:true,isMobile:true});
  t.after(() => p.close());
  p.setDefaultTimeout(5000);
  const requests = [];
  p.on('request', r => requests.push(new URL(r.url()).pathname));
  await p.goto(base);
  await p.waitForFunction(() => S.readingStats?.ok && !_statsReqLock);
  await p.evaluate(() => {
    window.contextStarts = [];
    const get = HTMLCanvasElement.prototype.getContext;
    HTMLCanvasElement.prototype.getContext = function (type, ...args) {
      if (type === 'webgl2' && this.closest('#mdSurface')) {
        window.contextStarts.push(!!this.closest('#medalModal.is-open'));
      }
      return get.call(this, type, ...args);
    };
  });
  const stats = () => requests.filter(path => path === '/api/reading-stats').length;
  const before = stats();
  const button = p.locator('#openMedalsBtn');
  const cdp = await p.context().newCDPSession(p);
  const touch = async dx => {
    const box = await button.boundingBox();
    const x = box.x + box.width / 2, y = box.y + 24;
    const send = (type, touchPoints) => cdp.send('Input.dispatchTouchEvent', {type,touchPoints});
    await send('touchStart', [{x,y}]);
    await send('touchMove', [{x:x+dx,y}]);
    await send('touchEnd', []);
  };
  assert(!requests.some(path => path.includes('reading-medals')));
  await touch(11);
  await p.waitForSelector('#mdSurface[data-face]');
  assert.deepEqual(await p.evaluate(() => window.contextStarts), [true]);
  await p.click(act('close'));
  await p.waitForSelector('#medalModal', {state:'detached'});
  const family = () => p.getAttribute('#medalBanner', 'data-medal-family');
  const old = await family();
  await touch(-80);
  assert.notEqual(await family(), old);
  assert.equal(await p.locator('#medalModal').count(), 0);
  await touch(-11);
  await p.waitForSelector('#medalModal.is-open');
  assert.equal(await p.getAttribute('#medalModal', 'data-medal-family'), await family());
  await p.locator('#medalModal .md-card').evaluate(async el => {
    await Promise.all(el.getAnimations().map(a => a.finished));
    el.querySelector('[data-action=close]').click();
    document.getElementById('openMedalsBtn').click();
  });
  await p.waitForSelector('#medalModal.is-open');
  assert.equal(await p.locator('#medalModal').count(), 1);
  assert.equal(stats(), before);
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
  await p.waitForSelector('#mdDetail');
  assert(await p.isHidden('#mdLibrary'));
  assert.equal(await card.evaluate((el) => el.getAnimations({ subtree: true }).length), 0);
  await p.click(act('back'));
  await p.click('[data-family=week]');
  await p.locator('#mdGrid .earned').first().click();
  await p.press('#mdSurface', 'Enter');
  await p.waitForSelector('#mdSurface[data-face="背面"]');
});

run('weekly banner follows the gallery calendar and the three-of-five progress before lazy loading', async (t) => {
  const page = await browser.newPage({ viewport: { width: 320, height: 800 }, isMobile: true, hasTouch: true });
  t.after(() => page.close());
  const assets = [];
  page.on('request', (r) => assets.push(new URL(r.url()).pathname));
  await page.goto(base);
  await page.waitForFunction(() => S.authenticated && S.readingStatsSig && S.readingStats?.ok && !_statsReqLock);
  assert.equal(await page.locator('#statsKpis + #medalBanner #openMedalsBtn').count(), 1);
  assert.equal(await page.locator('.stats-head-actions #openMedalsBtn').count(), 0);
  assert.equal(await page.locator('#openMedalsBtn > svg').count(), 0);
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
  assert(await progress.evaluate(el =>
    el.getBoundingClientRect().right < document.querySelector('#mbDots').getBoundingClientRect().left
  ));
  await simulate('20261217', days);
  assert.equal(await page.innerText('#weeklyName'), '周纪念章 · 第 51 周');
  assert.equal(await page.innerText('#weeklyHint'), '2/3 · 再读 18 分钟');
  assert(Math.abs(await fraction() - 2 / 3) < .001);
  assert.match(await coin.evaluate(el => getComputedStyle(el).filter), /saturate/);
  const pendingFilter = await coin.evaluate(el => getComputedStyle(el).filter);
  const height = () => page.locator('#openMedalsBtn').evaluate(el => el.offsetHeight);
  const pendingHeight = await height();
  await simulate('20261217', [...days, { date: '20261217', sec: 47 * 60 }]);
  assert.equal(await page.innerText('#weeklyName'), '冰湖星轨 · 第 51 周');
  assert.equal(await page.innerText('#weeklyHint'), '✓ 已获得');
  assert(await progress.isHidden());
  assert.equal(await height(), pendingHeight);
  const earnedFilter = await coin.evaluate(el => getComputedStyle(el).filter);
  assert(!earnedFilter.includes('saturate'));
  assert(earnedFilter.includes('drop-shadow'));
  await simulate('20270101', []);
  assert.equal(await page.textContent('#weeklyStamp'), '2026 ✦ W53');
  assert.match(await page.innerText('#weeklyHint'), /^0\/3/);
  assert.equal(await fraction(), 0);
  assert.equal(await coin.evaluate(el => getComputedStyle(el).filter), pendingFilter);
  await simulate('20270104', []);
  assert.equal(await page.textContent('#weeklyStamp'), '2027 ✦ W01');
  assert(!assets.some((path) => path.includes('reading-medals')));
  await page.tap('#openMedalsBtn');
  await page.waitForSelector('#mdDetail');
  assert.equal(await page.innerText('#mdInfo h2'), '第 1 周');

  // Compare the lightweight status preview to the full catalogue, including
  // years with a different number of Thursdays in each season.
  await page.click(act('close'));
  await page.waitForSelector('#medalModal', { state: 'detached' });
  await page.click('#mbDots button:first-child');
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
        const period = '第 ' + n + ' 周';
        const title = (p.won ? m.name : '周纪念章') + ' · ' + period;
        if (document.querySelector('#weeklyName').textContent !== title ||
            document.querySelector('.weekly-coin').style.getPropertyValue('--enamel') !== m.enamel ||
            !hint.startsWith(p.won ? '✓ 已获得' : p.passed + '/3') ||
            (remaining && !evaluate(m, rows, today).current.earned)) mismatches.push(m.id);
      }
    }
    return mismatches;
  });
  assert.deepEqual(differences, []);
});

run('weekly detail fits the goals with a small bottom inset and scrolls on short screens', async t => {
  const page = await browser.newPage({ viewport: {width: 390, height: 960}, isMobile: true, reducedMotion: 'reduce' });
  t.after(() => page.close());
  page.setDefaultTimeout(6500);
  await page.route('**/api/reading-stats', route => route.fulfill({json: {
    ok: true, today: '20261224', daily: [{ date: '20261224', sec: 60 }], totalSec: 60
  }}));
  await page.goto(base);
  await page.waitForSelector('#medalBanner[data-medal-family=week] #openMedalsBtn');
  await page.click('#openMedalsBtn');
  await page.waitForSelector('#mdDetail .md-goals');
  const gap = await page.locator('.md-goals').evaluate(el => innerHeight - el.getBoundingClientRect().bottom);
  assert.ok(gap >= 12 && gap <= 20, 'bottom gap: ' + gap);
  await page.setViewportSize({ width: 390, height: 490 });
  await page.waitForFunction(() => {
    const detail = document.getElementById('mdDetail');
    detail.scrollTop = detail.scrollHeight;
    const bottom = detail.querySelector('.md-goals').getBoundingClientRect().bottom;
    return detail.scrollTop > 0 && bottom <= innerHeight && bottom > innerHeight - 21;
  });
  await page.click(act('back'));
  await page.waitForSelector('#mdShelf');
  assert.ok(await page.locator('#mdShelf').evaluate(el => el.scrollHeight > el.clientHeight && el.clientHeight > 100));
});

run('medal dialogs slide without blur or scale and bottom sheets travel their full height', async (t) => {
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
      const backdrop = getComputedStyle(el.parentElement);
      return { gap: innerHeight - rect.bottom, height: rect.height, dy: matrix.f, scale: matrix.a,
        blur: backdrop.backdropFilter, fade: backdrop.transitionDuration };
    });
    assert.equal(exit.blur, 'none');
    assert.equal(exit.fade, '0s');
    assert.equal(exit.scale, 1);
    assert(Math.abs(exit.gap) < 1 && Math.abs(exit.dy - exit.height) < 1);
    await p.waitForSelector('#medalModal', { state: 'detached' });
  }
});

run('smart picks, touch swipes, tab reset, direct navigation and hidden awards', async (t) => {
  const p = await browser.newPage({ viewport: { width: 320, height: 780 }, isMobile: true, hasTouch: true });
  t.after(() => p.close());
  p.setDefaultTimeout(5000);
  const errors = [], assets = [];
  p.on('pageerror', err => errors.push(err.message));
  p.on('request', r => assets.push(new URL(r.url()).pathname));
  await p.goto(base);
  await p.waitForFunction(() => S.authenticated && S.readingStatsSig && S.readingStats?.ok && !_statsReqLock);
  const banner = p.locator('#medalBanner');
  const family = () => banner.getAttribute('data-medal-family');
  const update = (today, rows, totalHours = 0) => p.evaluate(({today, rows, totalHours}) => {
    const daily = rows.map(([date, minutes]) => ({date, sec: minutes * 60}));
    S.readingStats = {ok:true, today, daily, totalSec:totalHours * 3600, format:'v2', hasData:true};
    renderReadingStatsCard();
  }, {today, rows, totalHours});
  const touch = await p.context().newCDPSession(p);
  async function swipe(dx) {
    await banner.evaluate(b => b.scrollIntoView({ block: 'center', behavior: 'instant' }));
    const box = await banner.boundingBox();
    const x = box.x + box.width / 2, y = box.y + 23;
    for (let i = 0; i <= 5; i++)
      await touch.send('Input.dispatchTouchEvent', {
        type: i === 0 ? 'touchStart' : 'touchMove', touchPoints: [{x: x + dx * i / 5, y}]
      });
    await touch.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] });
    assert.equal(await p.locator('#medalModal').count(), 0);
  }
  const won = [['20261214',60], ['20261215',60], ['20261216',60]];
  await update('20261216', won);
  assert.equal(await family(), 'week');
  assert.equal(await p.innerText('#weeklyHint'), '✓ 已获得');
  await update('20261217', won);
  assert.equal(await family(), 'month');
  assert.equal(await p.innerText('#mbRating'), '☆☆☆☆');
  assert.equal(await p.innerText('#weeklyName'), '月纪念章 · 12 月');
  await update('20261217', [['20261201',3000], ...won]);
  assert.equal(await family(), 'hours');
  assert.equal(await p.innerText('#weeklyName'), '累计阅读 75 小时');
  await update('20261217', [['20261201',3000], ...won], 1300);
  assert.equal(await p.locator('#mbGems .lit').count(), 3);
  assert.equal(await p.locator('#mbGems i').count(), 5);
  await update('20261217', [['20261201',3000], ...won], 9900);
  assert.equal(await p.locator('#mbGems .lit').count(), 9);
  assert.equal(await p.locator('#mbGems i').count(), 10);
  assert.equal(await banner.evaluate(el => el.offsetHeight), 68);
  await update('20261217', [['20261201',3000], ...won], 10000);
  assert.match(await p.innerText('#weeklyHint'), /最高阶段/);
  await update('20261217', [['20261216',1]]);
  assert.equal(await family(), 'secret');
  assert.match(await p.innerText('#weeklyName'), /极限打卡/);
  await update('20260423', [['20260423',60]]);
  assert.equal(await family(), 'secret');
  assert.match(await p.innerText('#weeklyName'), /以书为友/);
  await swipe(-90);
  assert.equal(await family(), 'week');
  await update('20260423', [['20260423',65]]);
  assert.equal(await family(), 'week', 'manual selection survives refreshed stats');
  await swipe(82);
  assert.equal(await family(), 'secret');
  assert(!assets.some(path => path.includes('reading-medals')));
  const close = async () => {
    await p.click(act('close'));
    await p.waitForSelector('#medalModal', {state:'detached'});
  };
  const palettes = new Set();
  for (const [i, key] of ['week', 'month', 'hours', 'secret'].entries()) {
    await p.locator('#mbDots button').nth(i).tap();
    assert.equal(await family(), key);
    const bannerTitle = await p.innerText('#weeklyName');
    if (key === 'week') assert.equal(bannerTitle, '周纪念章 · 第 17 周');
    if (key === 'month') assert.equal(bannerTitle, '月纪念章 · 4 月');
    const title = bannerTitle.replace(/^(周纪念章 · |月纪念章 · |累计阅读 )/, '').split(' · ')[0];
    await p.tap('#openMedalsBtn');
    await p.waitForSelector('#mdDetail');
    assert.equal(await p.innerText('#mdInfo h2'), title);
    assert.equal(await p.getAttribute('#medalModal', 'data-medal-family'), key);
    const palette = await p.evaluate(() => ['#medalBanner','#mdStage','#mdFeature button'].map(
      selector => getComputedStyle(document.querySelector(selector)).getPropertyValue('--medal-a')
    ));
    assert.equal(new Set(palette).size, 1);
    palettes.add(palette[0]);
    await close();
  }
  assert.equal(palettes.size, 4);
  await update('20261217', []);
  assert.equal(await family(), 'secret');
  assert.equal(await p.innerText('#weeklyName'), '隐藏彩蛋');
  await p.tap('#openMedalsBtn');
  await p.waitForSelector('#mdLibrary');
  assert.equal(await p.locator('#mdGrid canvas').count(), 0);
  await close();
  await banner.hover();
  await p.mouse.wheel(64, 0);
  await p.waitForSelector('#medalBanner[data-medal-family=week]');
  await p.press('#openMedalsBtn', 'ArrowLeft');
  assert.equal(await family(), 'secret');
  await p.press('#openMedalsBtn', 'ArrowLeft');
  assert.equal(await family(), 'hours');
  await p.evaluate(() => switchTab(1));
  await p.waitForSelector('#view1.is-active');
  await p.evaluate(() => switchTab(0));
  await p.waitForSelector('#view0.is-active');
  await update('20261217', []);
  assert.equal(await family(), 'week');
  assert.deepEqual(errors, []);
});

run('hide and restore the banner from detail and library independently of the report', async (t) => {
  const p = await browser.newPage({ viewport: { width: 320, height: 660 }, isMobile: true, hasTouch: true });
  t.after(() => p.close());
  p.setDefaultTimeout(6500);
  const requests = [];
  p.on('request', (r) => requests.push(new URL(r.url()).pathname));
  const ready = () => p.waitForFunction(() => S.authenticated && S.readingStatsSig && S.readingStats?.ok && !_statsReqLock);
  const close = async (entry) => {
    await p.tap(act('close'));
    await p.waitForSelector('#medalModal', {state:'detached'});
    assert.equal(await p.evaluate(() => document.activeElement.id), entry);
  };
  const banner = p.locator('#medalBanner');
  const shortcut = p.locator('#medalShortcut');
  const option = p.locator('#mdBannerToggle');
  await p.goto(base);
  await ready();
  assert(await banner.isVisible());
  assert(await shortcut.isHidden());
  const before = await p.locator('#statsRichBody').boundingBox();
  await p.tap('#openMedalsBtn');
  await p.waitForSelector('#mdDetail');
  await p.tap(act('more'));
  assert.equal(await option.innerText(), '隐藏勋章横幅');
  await p.keyboard.press('Escape');
  assert(await option.isHidden());
  assert(await p.isVisible('#mdDetail'));
  await p.tap(act('more'));
  await option.tap();
  await close('medalShortcut');
  assert(await banner.isHidden());
  assert(await shortcut.isVisible());
  assert((await p.locator('#statsRichBody').boundingBox()).y < before.y);
  requests.length = 0;
  await p.reload();
  await ready();
  assert(await banner.isHidden());
  assert(await shortcut.isVisible());
  assert(!requests.some(path => path.includes('reading-medals')));
  await p.tap('#openReportBtn');
  await p.waitForSelector('#reportSaveBtn:enabled');
  const reportToggle = p.locator('#reportShowMedals');
  assert(await reportToggle.isChecked());
  await reportToggle.tap();
  await p.tap('#reportModal [aria-label="关闭"]');
  await p.waitForSelector('#reportModal', {state:'hidden'});
  await shortcut.tap();
  await p.waitForSelector('#mdLibrary');
  await p.tap(act('more'));
  assert.equal(await option.innerText(), '显示勋章横幅');
  await option.tap();
  await close('openMedalsBtn');
  assert(await banner.isVisible());
  assert(await shortcut.isHidden());
  await p.reload();
  await ready();
  assert(await banner.isVisible());
  assert(await shortcut.isHidden());
  await p.tap('#openReportBtn');
  await p.waitForSelector('#reportSaveBtn:enabled');
  assert(!(await reportToggle.isChecked()));
});

run('report uses earned designs without loading 3D, exports the preview and keeps management import', async (t) => {
  const p = await browser.newPage({ viewport: { width: 320, height: 568 }, hasTouch: true, isMobile: true });
  t.after(() => p.close());
  const requests = [], errors = [];
  p.on('request', req => requests.push(new URL(req.url()).pathname));
  p.on('pageerror', e => errors.push(e.message));
  p.setDefaultTimeout(6500);
  const stats = {ok:true, today:'20270101', daily:[
    {date:'20261230', sec:3600}, {date:'20261231', sec:3600}, {date:'20270101', sec:3600},
    {date:'2027-01-01', sec:60}, {date:'20270102', sec:3600}
  ]};
  await p.route('**/api/reading-stats', route => route.fulfill({json:stats}));
  await p.goto(new URL('/#status', base).href);
  await p.waitForFunction(() => S.authenticated && S.readingStats?.today === '20270101' && !_statsReqLock);
  assert.equal(await p.locator('#readingStatsCard #openReadingImportBtn').count(), 0);
  const count = () => requests.filter(v => v === '/api/reading-stats').length;
  const before = count();
  await p.evaluate(() => {
    S.notesHub = {items:[{quote:'月光落进书里。'}, {quote:'春风又绿江南岸。', note:'江南的春天'}]};
    S.reportQuotes = [];
    S.reportShowQuote = true;
  });
  await p.click('#openReportBtn');
  await p.waitForSelector('#reportSaveBtn:enabled');
  assert.equal(await p.locator('#reportPeriodSeg').count(), 0);
  const toggle = p.getByRole('switch', { name: '展示勋章' });
  assert(await toggle.isChecked());
  const annual = await p.evaluate(() => computeReportData());
  assert.equal(annual.activeDays, 1);
  assert.equal(annual.periodSec, 3600);
  assert(annual.awards.some(a => a.id === 'week-2026-W53' && a.date === '2027-01-01'));
  assert(annual.awards.some(a => a.id === 'hours-3' && a.count === 1));
  const height = () => p.locator('#reportCanvas').evaluate(el => el.height);
  const h = await height();
  await p.click('#reportToggleQuoteBtn');
  assert(await height() < h);
  await p.click('#reportToggleQuoteBtn');
  await p.click('#reportNextQuoteBtn');
  assert.equal(await p.evaluate(() => S.reportQuoteIdx), 1);
  const withMedals = await height();
  assert.match(await p.getAttribute('#reportCanvas', 'aria-label'), /枚勋章/);
  await toggle.tap();
  assert(!await toggle.isChecked());
  assert(await height() < withMedals);
  assert.doesNotMatch(await p.getAttribute('#reportCanvas', 'aria-label'), /勋章/);
  assert.equal(await p.evaluate(() => S.reportQuoteIdx), 1);
  assert(await p.evaluate(() => {
    const card = document.querySelector('.report-modal-card');
    return card.scrollWidth <= card.clientWidth && card.getBoundingClientRect().bottom <= innerHeight;
  }));
  const [download] = await Promise.all([p.waitForEvent('download'), p.click('#reportSaveBtn')]);
  assert.equal(download.suggestedFilename(), 'legadobox-report-year.png');
  const { readFile } = await import('node:fs/promises');
  const png = await readFile(await download.path());
  assert.equal(png.readUInt32BE(16), 1080);
  assert.equal(png.readUInt32BE(20), await height());
  await p.click('#reportModal .mini-btn');
  await p.click('#openReportBtn');
  assert(!await toggle.isChecked());
  await toggle.tap();
  assert.equal(await height(), withMedals);
  assert.match(await p.getAttribute('#reportCanvas', 'aria-label'), /枚勋章/);
  await p.evaluate(() => {
    S.readingStats = {today:'20271231', totalSec:3600};
    renderReadingReport();
  });
  assert(await toggle.isDisabled());
  assert(!await toggle.isChecked());
  assert.doesNotMatch(await p.getAttribute('#reportCanvas', 'aria-label'), /勋章/);
  assert.equal(await p.evaluate(() => readingReportSummary({today:'20271231', daily:[]}).awards.length), 0);
  assert.equal(count(), before);
  assert(!requests.some(v => v.includes('reading-medals')));
  await p.click('#reportModal .mini-btn');
  await p.click('.nav-btn[onclick="switchTab(3)"]');
  await p.click('#mgmtTabSeg button:last-child');
  await p.click('#readingImportSettingRow');
  await p.waitForSelector('#readingImportModal.is-open .ri-platform-card');
  assert.deepEqual(errors, []);
});

run('B+C pending claim banner, tap-to-flip ribbon rain, star-up queue, local persistence and import baseline', async (t) => {
  const p = await browser.newPage({ viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true, deviceScaleFactor: 2 });
  t.after(() => p.close());
  p.setDefaultTimeout(7500);
  const errors = [], assets = [];
  p.on('pageerror', (e) => errors.push(e.message));
  p.on('request', (r) => {
    if (/\/reading-medals\.(js|css)$/.test(r.url())) assets.push(new URL(r.url()).pathname);
  });

  // 1. Initial load creates silent baseline (no unclaimed banner, no lazy load)
  const baseStats = {
    ok: true,
    today: '20261220',
    format: 'v2',
    hasData: true,
    totalSec: 9 * 3600,
    daily: Array.from({ length: 8 }, (_, i) => ({ date: '202612' + String(i + 1).padStart(2, '0'), sec: 3600 })),
  };
  let serveStats = baseStats;
  let simMedals = null;
  await p.route('**/api/status*', async (route) => {
    const resp = await route.fetch();
    const json = await resp.json();
    if (simMedals) json.medals = simMedals;
    else delete json.medals;
    await route.fulfill({ response: resp, json });
  });
  await p.route('**/api/medals/state', async (route) => {
    if (route.request().method() === 'POST') {
      const body = route.request().postDataJSON() || {};
      const next = simMedals ? { ...simMedals, seen: { ...(simMedals.seen || {}) } } : { v: 1, lastToday: '', seen: {} };
      if (typeof body.lastToday === 'string' && (!next.lastToday || body.lastToday > next.lastToday)) {
        next.lastToday = body.lastToday;
      }
      if (body.seen && typeof body.seen === 'object') {
        for (const [k, v] of Object.entries(body.seen)) {
          next.seen[k] = Math.max(Number(next.seen[k] || 0), Number(v || 0));
        }
      }
      if (typeof body.nickname === 'string') next.nickname = body.nickname;
      simMedals = next;
    }
    await route.fulfill({ json: { ok: true, medals: simMedals } });
  });
  await p.route('**/api/reading-stats', (route) => route.fulfill({ json: serveStats }));
  await p.goto(base);
  await p.waitForFunction(() => S.authenticated && S.readingStats?.today === '20261220' && !_statsReqLock);
  assert.equal(await p.locator('#medalBanner.is-unclaimed').count(), 0);
  assert.equal(await p.locator('#medalShortcut.is-unclaimed').count(), 0);
  assert.ok(await p.locator('#mbClaimTag').isHidden());
  assert.deepEqual(assets, []);

  // 2. Advance day and earn: month star-up (1* -> 2*), hours-10, and Christmas secret
  const nextStats = {
    ok: true,
    today: '20261225',
    format: 'v2',
    hasData: true,
    totalSec: 16 * 3600,
    daily: [
      ...baseStats.daily,
      { date: '20261209', sec: 3600 },
      { date: '20261210', sec: 3600 },
      { date: '20261211', sec: 3600 },
      { date: '20261212', sec: 3600 },
      { date: '20261213', sec: 3600 },
      { date: '20261214', sec: 3600 },
      { date: '20261215', sec: 3600 },
      { date: '20261225', sec: 3600 },
    ],
  };
  await p.evaluate((st) => {
    S.readingStats = st;
    renderReadingStatsCard();
  }, nextStats);
  await p.waitForSelector('#medalBanner.is-unclaimed');
  assert.ok(await p.locator('#mbClaimTag').isVisible());
  assert.match(await p.innerText('#mbClaimTag'), /拆封 · \d+/);
  assert.equal(await p.locator('#medalShortcut.is-unclaimed').count(), 1);
  // Still lazy! No medal JS/CSS downloaded until tapped.
  assert.deepEqual(assets, []);

  // 3. Cancel while unrevealed keeps unclaimed state intact
  await p.click('#openMedalsBtn');
  await p.waitForSelector('#medalClaimOverlay[data-mode="claim"]');
  assert.equal(await p.locator('#medalClaimOverlay .modal-card').count(), 0);
  await p.waitForSelector('#mcSurface[data-face="背面"]');
  await p.click('#medalClaimOverlay [data-mc="close"]');
  await p.waitForSelector('#medalClaimOverlay', { state: 'detached' });
  assert.equal(await p.locator('#medalBanner.is-unclaimed').count(), 1);

  // 4. Open again, tap medal to flip -> ribbon canvas paints non-empty pixels
  await p.click('#openMedalsBtn');
  await p.waitForSelector('#medalClaimOverlay #mcSurface[data-face="背面"]');
  await p.click('#mcSurface');
  await p.waitForSelector('#mcSurface[data-face="正面"]');
  await p.waitForTimeout(550);
  const ribbonOpaque = await p.locator('#mcRibbonCanvas').evaluate((c) => {
    const ctx = c.getContext('2d');
    const data = ctx.getImageData(0, 0, c.width, Math.min(c.height, 420)).data;
    let count = 0;
    for (let i = 3; i < data.length; i += 16) if (data[i] > 20) count++;
    return count;
  });
  assert(ribbonOpaque > 20, 'expected ribbon confetti pixels, got ' + ribbonOpaque);
  assert.equal(await p.innerText('#mcName'), '圣诞来信');

  // 5. Advance past second secret egg ('书架积灰') to month star-up (2*) and verify copy
  await p.click('#mcPrimaryBtn');
  await p.waitForFunction(() => document.querySelector('#mcEyebrow')?.textContent?.includes('2 / 3'));
  await p.click('#mcPrimaryBtn'); // flip 书架积灰
  await p.waitForSelector('#mcSurface[data-face="正面"]');
  await p.waitForFunction(() => document.querySelector('#mcName')?.textContent === '书架积灰');
  await p.click('#mcPrimaryBtn');
  await p.waitForFunction(() => document.querySelector('#mcEyebrow')?.textContent?.includes('月章升星'));
  await p.click('#mcPrimaryBtn'); // flip star-up medal
  await p.waitForSelector('#mcSurface[data-face="正面"]');
  await p.waitForFunction(() => document.querySelector('#mcRating')?.textContent?.includes('★★☆☆'));

  // 6. Claim final item -> closes overlay and clears unclaimed state
  await p.click('#mcPrimaryBtn');
  await p.waitForSelector('#medalClaimOverlay', { state: 'detached' });
  assert.equal(await p.locator('#medalBanner.is-unclaimed').count(), 0);
  assert.equal(await p.locator('#medalShortcut.is-unclaimed').count(), 0);

  // 7. Reloading with same stats does NOT re-trigger claim banner
  serveStats = nextStats;
  await p.reload();
  await p.waitForFunction(() => S.authenticated && S.readingStats?.today === '20261225' && !_statsReqLock);
  assert.equal(await p.locator('#medalBanner.is-unclaimed').count(), 0);

  // 8. Import baseline absorption suppresses unclaimed banner for newly imported history
  const importedStats = {
    ...nextStats,
    today: '20261226',
    totalSec: 25 * 3600,
  };
  await p.evaluate((st) => {
    S.readingStats = st;
    renderReadingStatsCard();
    window.absorbMedalClaimBaseline();
  }, importedStats);
  assert.equal(await p.locator('#medalBanner.is-unclaimed').count(), 0);
  assert.deepEqual(errors, []);
});

run('gallery detail opens frameless fullscreen 3D inspect for earned medals and returns safely on Escape', async (t) => {
  const p = await setup(t);
  await p.evaluate(() => {
    S.readingStats = {
      ok: true,
      today: '20260109',
      format: 'v2',
      hasData: true,
      totalSec: 10800,
      daily: ['20251229', '20251230', '20251231'].map((date) => ({ date, sec: 3600 })),
    };
    renderReadingStatsCard();
  });
  await p.click('[data-family=week]');
  // Locked medal keeps fullscreen button disabled (not hidden)
  await p.click('[data-id="week-2026-W02"]');
  assert.ok(await p.locator(act('fullscreen')).isDisabled());
  // Earned medal enables fullscreen frameless 3D inspect without ribbons
  await p.click(act('back'));
  await p.click('[data-id="week-2026-W01"]');
  assert.ok(await p.locator(act('fullscreen')).isEnabled());
  await p.click(act('fullscreen'));
  await p.waitForSelector('#medalClaimOverlay[data-mode="inspect"] #mcSurface[data-face="正面"]');
  assert.equal(await p.locator('#medalClaimOverlay .modal-card').count(), 0);
  await p.waitForTimeout(350);
  const ribbonPixels = await p.locator('#mcRibbonCanvas').evaluate((c) => {
    const ctx = c.getContext('2d');
    const data = ctx.getImageData(0, 0, c.width, c.height).data;
    let count = 0;
    for (let i = 3; i < data.length; i += 64) if (data[i] > 0) count++;
    return count;
  });
  assert.equal(ribbonPixels, 0);
  await p.keyboard.press('Escape');
  await p.waitForSelector('#medalClaimOverlay', { state: 'detached' });
  // Underlying medal gallery detail remains open
  assert.ok(await p.locator('#medalModal.is-open #mdDetail').isVisible());
  await p.waitForSelector('#mdSurface[data-face="正面"]');
});

run('panel height stays stable across banner detail, gallery tabs, details, arrows and signature form', async (t) => {
  const p = await browser.newPage({ viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true });
  t.after(() => p.close());
  p.setDefaultTimeout(6500);
  const errors = [];
  p.on('pageerror', (e) => errors.push(e.message));
  await p.route('**/api/reading-stats', (route) => route.fulfill({
    json: {
      ok: true,
      today: '20261224',
      format: 'v2',
      hasData: true,
      totalSec: 12 * 3600,
      daily: [
        { date: '20261221', sec: 3600 },
        { date: '20261222', sec: 3600 },
        { date: '20261223', sec: 3600 },
        { date: '20261224', sec: 3600 },
      ],
    },
  }));
  await p.goto(base);
  await p.waitForFunction(() => S.authenticated && S.readingStats?.today === '20261224' && !_statsReqLock);
  const samples = [];
  const sample = async (label) => {
    await p.waitForTimeout(220);
    const h = await p.locator('#medalModal .md-card').evaluate((el) => el.getBoundingClientRect().height);
    samples.push({ label, h });
  };

  await p.click('#openMedalsBtn');
  await p.waitForSelector('#medalModal.is-open #mdDetail .md-goals');
  await sample('banner-detail');

  await p.click(act('back'));
  await p.waitForSelector('#mdShelf');
  await sample('gallery-initial');

  for (const family of ['week', 'month', 'hours', 'secret']) {
    await p.click('[data-family=' + family + ']');
    await sample('tab-' + family);
  }

  for (const family of ['secret', 'month', 'week']) {
    await p.click('[data-family=' + family + ']');
    await p.locator('#mdGrid .md-item').first().click();
    await p.waitForSelector('#mdDetail .md-goals');
    await sample('detail-' + family);
    const bottomGap = await p.evaluate(() => {
      const card = document.querySelector('#medalModal .md-card').getBoundingClientRect();
      const goals = document.querySelector('#mdDetail .md-goals').getBoundingClientRect();
      return card.bottom - goals.bottom;
    });
    assert.ok(bottomGap >= 12 && bottomGap <= 24, family + ' goals bottom gap: ' + bottomGap);
    if (family === 'week') {
      await p.click(act('next'));
      await sample('detail-week-next');
      await p.click(act('prev'));
      await sample('detail-week-prev');
      await p.click(act('name'));
      await p.waitForSelector('#mdSignature:not([hidden])');
      await sample('detail-signature-open');
      await p.click(act('name'));
      await sample('detail-signature-close');
    }
    await p.click(act('back'));
    await p.waitForSelector('#mdShelf');
  }

  const heights = samples.map((s) => s.h);
  const diff = Math.max(...heights) - Math.min(...heights);
  assert.ok(diff <= 1, 'expected <=1px panel height diff, got ' + diff + ': ' + JSON.stringify(samples));
  assert.deepEqual(errors, []);
});
