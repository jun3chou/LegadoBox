import assert from 'node:assert/strict';
import { EventEmitter, once } from 'node:events';
import { after, before, test } from 'node:test';
import { chromium } from 'playwright';

export { assert, EventEmitter, once, test };

export const origin = process.env.BOX_TEST_URL;
assert.match(origin, /^http:\/\/127\.0\.0\.1:\d+$/, 'Run via npm test with the temporary Go server');
export let browser;
before(async () => { browser = await chromium.launch(); });
after(async () => { await browser?.close(); });

export async function openBox(t, { companion = true, deviceScaleFactor = 1, legacy = false } = {}) {
  const context = await browser.newContext({
    deviceScaleFactor,
    viewport: { width: 420, height: 860 }, isMobile: true, hasTouch: true,
    userAgent: companion ? 'Mozilla/5.0 (Linux; Android 14) AppleWebKit/537.36 Chrome/132 Mobile Safari/537.36 LegadoBoxCompanion/1' : undefined,
    serviceWorkers: 'block',
  });
  const errors = [];
  const page = await context.newPage();
  page.setDefaultTimeout(8000);
  page.on('pageerror', err => errors.push(err.message));
  t.after(async () => {
    await context.close();
    assert.deepEqual(errors, [], 'uncaught browser errors');
  });

  if (legacy) await page.addInitScript(() => {
    delete Element.prototype.replaceChildren;
    delete Element.prototype.getAnimations;
    delete Array.prototype.at;
    delete String.prototype.replaceAll;
  });

  // Only the temporary server may be contacted. Stub endpoints requiring an
  // external catalog, a reader worker or a remote release service.
  const state = { documents: 0, status: {}, failures: new Map(), calls: [] };
  await page.route('**/*', async route => {
    const request = route.request();
    const url = new URL(request.url());
    if (url.origin !== origin || request.method() !== 'GET') return route.abort();
    const path = url.pathname;
    if (legacy && path.startsWith('/assets/styles') && path.endsWith('.css')) {
      const response = await route.fetch();
      const body = (await response.text()).replace(/\b(inset(?:-inline)?|aspect-ratio)\s*:/g, 'unsupported-$1:');
      return route.fulfill({ response, body });
    }
    state.calls.push(path);
    if (state.failures.has(path)) {
      const code = state.failures.get(path);
      if (code === 'stall') return; // Held until this isolated context closes.
      return route.fulfill({ status: code, json: { ok: false } });
    }
    if (path === '/api/legado/remote-check' || path === '/api/self-update/check') {
      return route.fulfill({ json: { ok: true, hasUpdate: false } });
    }
    if (path === '/api/sources' || path === '/api/search/sources') {
      return route.fulfill({ json: { ok: true, items: [] } });
    }
    if (path === '/') state.documents++;
    // Simulate replacing the running binary while the original page is open.
    // Change both responses so a fresh page must settle without a reload loop.
    if (Object.keys(state.status).length && (path === '/' || path === '/api/status')) {
      const response = await route.fetch();
      if (path === '/api/status') {
        return route.fulfill({ json: { ...await response.json(), ...state.status } });
      }
      let html = await response.text();
      for (const [key, attr] of [['uiHash', 'data-ui-hash'], ['version', 'data-box-version']]) {
        if (state.status[key]) {
          html = html.replace(new RegExp(attr + '="[^"]+"'), attr + '="' + state.status[key] + '"');
        }
      }
      return route.fulfill({ response, body: html });
    }
    return route.continue();
  });

  const input = await context.newCDPSession(page);
  async function pull() {
    await page.evaluate(() => window.scrollTo(0, 0));
    const touch = (type, y) => input.send('Input.dispatchTouchEvent', {
      type, touchPoints: y ? [{ x: 160, y }] : [],
    });
    await touch('touchStart', 161);
    for (const y of [198, 242, 316, 375, 413]) await touch('touchMove', y);
    await touch('touchEnd');
  }

  async function ready() {
    await page.waitForFunction(() => S.authenticated && S.online && S.status?.uiHash &&
      S.status.uiHash === document.documentElement.dataset.uiHash &&
      S.status.version === document.documentElement.dataset.boxVersion);
  }

  async function refresh(expected, endpoint) {
    state.calls.length = 0;
    await pull();
    await page.waitForFunction(text => document.querySelector('#ptrText').textContent === text, expected);
    assert.equal((await page.locator('#ptrBg.is-done').count()) === 1, expected === '刷新成功');
    assert.ok(state.calls.includes(endpoint), 'missing request to ' + endpoint);
    await page.waitForFunction(() => !S.pullRefreshing && !document.querySelector('#ptrBg.is-done'));
  }

  async function tab(index) {
    await page.locator('#navBar button').nth(index).tap();
    await page.locator('#view' + index + '.is-active').waitFor();
  }

  await page.goto(origin);
  await ready();
  return { page, state, pull, ready, refresh, tab };
}
