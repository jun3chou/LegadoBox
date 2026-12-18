// Run against the local Box simulator with BOX_SIM_URL set.
import test, { before, after } from 'node:test';
import assert from 'node:assert/strict';
import { chromium } from 'playwright';

const base = process.env.BOX_SIM_URL;
let browser;
before(async () => {
  if (!base) return;
  assert.match(base, /^http:\/\/(localhost|127\.0\.0\.1):\d+\/?$/);
  browser = await chromium.launch(process.platform === 'darwin' ? { channel: 'chromium' } : {});
});
after(() => browser?.close());
const run = (name, fn) => test(name, { skip: !base }, fn);

async function setup(t, holdAuth = false) {
  const page = await browser.newPage({
    viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true, deviceScaleFactor: 3
  });
  page.setDefaultTimeout(6500);
  const errors = [], assets = [];
  let release;
  const gate = new Promise(resolve => { release = resolve; });
  if (holdAuth) await page.route('**/api/auth/status*', async route => {
    const response = await gate;
    if (response) await route.fulfill({ json: response });
    else await route.continue();
  });
  t.after(async () => {
    release();
    await page.close();
    assert.deepEqual(errors, []);
  });
  page.on('pageerror', e => errors.push(e.message));
  page.on('request', req => {
    if (/\/reading-medals\.(js|css)$/.test(req.url())) assets.push(req.url());
  });
  await page.goto(base, { waitUntil: 'domcontentloaded' });
  if (!holdAuth) await page.waitForFunction(() => S.authenticated && S.readingStats?.ok && !_statsReqLock);
  const button = page.locator('#openMedalsBtn');
  await button.waitFor();
  await button.evaluate(el => {
    window.activations = 0;
    el.addEventListener('click', () => { if (S.authenticated) window.activations++; });
  });
  const cdp = await page.context().newCDPSession(page);
  const send = (type, touchPoints) => cdp.send('Input.dispatchTouchEvent', { type, touchPoints });
  async function gesture(offsets, end = 'touchEnd') {
    const box = await button.boundingBox();
    const x = box.x + box.width / 2, y = box.y + 25;
    await send('touchStart', [{ x, y }]);
    for (const [dx, dy = 0] of offsets) await send('touchMove', [{ x: x + dx, y: y + dy }]);
    await send(end, []);
  }
  return { page, button, gesture, assets, release };
}

run('touch drift below the swipe threshold activates the displayed card exactly once', async t => {
  const { page, gesture } = await setup(t);
  let count = 0;
  for (const dx of [20, -29, 11, 0]) {
    const family = await page.getAttribute('#medalBanner', 'data-medal-family');
    await gesture(dx ? [[dx, 2]] : []);
    await page.waitForSelector('#medalModal.is-open');
    assert.equal(await page.getAttribute('#medalModal', 'data-medal-family'), family);
    assert.equal(await page.evaluate(() => window.activations), ++count);
    await page.click('#medalModal [data-action=close]');
    await page.waitForSelector('#medalModal', { state: 'detached' });
  }
});

run('an immediate stationary tap after a swipe opens the new card without a browser click', async t => {
  const { page, button, gesture } = await setup(t);
  const family = () => page.getAttribute('#medalBanner', 'data-medal-family');
  const before = await family();
  // Android can deliver the next touch sequence without a compatibility click.
  // Desktop Chromium normally sends it, so suppress that event at capture time.
  await button.evaluate(el => {
    el.addEventListener('click', e => {
      if (e.isTrusted) e.stopImmediatePropagation();
    }, true);
  });
  await gesture([[-35], [-80], [-105]]);
  await gesture([]);
  const selected = await family();
  assert.notEqual(selected, before);
  await page.waitForSelector('#medalModal.is-open');
  assert.equal(await page.getAttribute('#medalModal', 'data-medal-family'), selected);
  assert.equal(await page.evaluate(() => window.activations), 1);
});

run('swipe, drag back, cancellation and vertical scroll do not load medals', async t => {
  const { page, gesture, assets } = await setup(t);
  const family = () => page.getAttribute('#medalBanner', 'data-medal-family');
  const before = await family();
  await gesture([[-30]]);
  assert.notEqual(await family(), before);
  await gesture([[55], [20]]);
  await gesture([[20]], 'touchCancel');
  await gesture([[3, -65]]);
  await page.waitForFunction(() => document.getElementById('view0').scrollTop > 0);
  assert.equal(await page.evaluate(() => window.activations), 0);
  assert.deepEqual(assets, []);
});

run('taps during startup wait for authentication and coalesce into one card opening', async t => {
  const { page, button, gesture, assets, release } = await setup(t, true);
  await gesture([]);
  assert.equal(await button.getAttribute('aria-busy'), 'true');
  await gesture([[-20]]);
  assert.deepEqual(assets, []);
  release();
  await page.waitForSelector('#mdDetail');
  assert.equal(await page.evaluate(() => window.activations), 1);
  assert.equal(assets.length, 2);
});

for (const reason of ['leave and return', 'pagehide', 'PIN required', 'invalid response']) {
  run('discard pending medal tap on ' + reason, async t => {
    const { page, button, gesture, assets, release } = await setup(t, true);
    await gesture([]);
    assert.equal(await button.getAttribute('aria-busy'), 'true');
    if (reason === 'leave and return') await page.evaluate(() => { switchTab(1); switchTab(0); });
    if (reason === 'pagehide') await page.evaluate(() => window.dispatchEvent(new Event('pagehide')));
    if (reason === 'PIN required') release({ ok: true, requirePin: true, authenticated: false });
    else if (reason === 'invalid response') release({ ok: false });
    else release();
    if (reason === 'PIN required') await page.waitForSelector('#authGate.is-open');
    else await page.waitForFunction(() => S.authenticated && S.readingStats?.ok && !_statsReqLock);
    assert.equal(await button.getAttribute('aria-busy'), null);
    assert.equal(await page.evaluate(() => window.activations), 0);
    assert.deepEqual(assets, []);
  });
}
