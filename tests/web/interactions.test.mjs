import assert from 'node:assert/strict';
import { after, before, test } from 'node:test';
import { chromium } from 'playwright';

const origin = process.env.BOX_TEST_URL;
assert.match(origin, /^http:\/\/127\.0\.0\.1:\d+$/, 'Run via npm test with the temporary Go server');
let browser;
before(async () => { browser = await chromium.launch(); });
after(async () => { await browser?.close(); });

async function openBox(t) {
  const context = await browser.newContext({
    viewport: { width: 420, height: 860 }, isMobile: true, hasTouch: true,
    userAgent: 'Mozilla/5.0 (Linux; Android 14) AppleWebKit/537.36 Chrome/132 Mobile Safari/537.36 LegadoBoxCompanion/1',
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

  // Only the temporary server may be contacted. Stub endpoints requiring an
  // external catalog, a reader worker or a remote release service.
  const state = { documents: 0, status: {}, failures: new Map(), calls: [] };
  await page.route('**/*', async route => {
    const request = route.request();
    const url = new URL(request.url());
    if (url.origin !== origin || request.method() !== 'GET') return route.abort();
    const path = url.pathname;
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

test('四个主页面和管理子页可以通过触摸切换和下拉刷新', async t => {
  const { page, tab, refresh, state } = await openBox(t);
  assert.deepEqual(await page.locator('#navBar button > span:not(.nav-dot)').allTextContents(),
    ['状态', '书架', '发现', '管理']);
  await refresh('刷新成功', '/api/reading-stats');
  await tab(1);
  await refresh('刷新成功', '/api/shelf');
  await tab(2);
  await refresh('刷新成功', '/api/sources');
  await tab(3);
  await refresh('刷新成功', '/api/wallpapers');
  await page.locator('#mgmtTabSeg button').filter({ hasText: '文件' }).tap();
  await refresh('刷新成功', '/api/files');
  await page.locator('#mgmtTabSeg button').filter({ hasText: '设置' }).tap();
  await refresh('刷新成功', '/api/settings/security');
  state.failures.set('/api/fonts', 503);
  await refresh('部分数据未刷新', '/api/fonts');
  assert.equal(state.documents, 1);
});

test('书架搜索、清空和收件箱失败时保留书架', async t => {
  const { page, tab, refresh, state } = await openBox(t);
  await tab(1);
  const titles = page.locator('#view1 .shelf-item .book-title');
  await titles.nth(1).waitFor();
  await page.locator('#shelfSearch').fill('林青');
  await page.waitForFunction(() => document.querySelectorAll('#view1 .shelf-item .book-title').length === 1);
  assert.deepEqual(await titles.allTextContents(), ['江南游记']);
  await page.locator('#shelfSearchClear').tap();
  await titles.nth(1).waitFor();
  state.failures.set('/api/books', 503);
  await refresh('部分数据未刷新', '/api/books');
  assert.equal(await titles.count(), 2);
  state.failures.clear();
  await page.locator('#shelfModeSeg button').filter({ hasText: '笔记' }).tap();
  await page.waitForFunction(() => !!S.notesHub);
  state.failures.set('/api/annotations', 503);
  await refresh('部分数据未刷新', '/api/annotations');
});

for (const [key, next] of [['version', '9.9.9-test'], ['uiHash', '1234567890abcdef12345678']]) {
  test(key + ' 变化时轮询保留页面，下拉重载一次并保留分页', async t => {
    const { page, tab, ready, pull, refresh, state } = await openBox(t);
    await tab(1);
    state.status[key] = next;
    // Exercise the same status callback as the periodic poll without waiting 12 s.
    await page.evaluate(() => refreshStatus());
    assert.equal(await page.evaluate(k => S.status[k], key), next);
    assert.equal(state.documents, 1);
    await Promise.all([page.waitForEvent('load'), pull()]);
    await ready();
    await page.locator('#view1.is-active').waitFor();
    await refresh('刷新成功', '/api/shelf');
    assert.equal(state.documents, 2);
  });
}

test('同一地址换机时保留原设备，原设备返回后能重连', async t => {
  const { page, refresh, state } = await openBox(t);
  const id = await page.evaluate(() => S.status.deviceId);
  assert.ok(id);
  state.status = { deviceId: 'different-device', uiHash: 'other-ui' };
  await refresh('仍未连上 Kindle', '/api/status');
  assert.equal(await page.evaluate(() => S.status.deviceId), id);
  await page.locator('#connDot.offline').waitFor();
  state.status = {};
  await refresh('刷新成功', '/api/reading-stats');
  assert.equal(state.documents, 1);
});

test('状态接口失败时不显示刷新成功', async t => {
  const { refresh, state } = await openBox(t);
  state.failures.set('/api/status', 503);
  await refresh('刷新失败', '/api/status');
});

test('鉴权失效时回到验证页', async t => {
  const { page, refresh, state } = await openBox(t);
  state.failures.set('/api/status', 401);
  await refresh('刷新失败', '/api/status');
  await page.locator('#authGate.is-open').waitFor();
});

test('断线重连后仍等待阅读统计，超时不给成功标记', async t => {
  const { page, refresh, state } = await openBox(t);
  await page.waitForFunction(() => !!S.readingStats);
  await page.evaluate(() => { S.online = false; });
  state.failures.set('/api/reading-stats', 'stall');
  await refresh('刷新超时', '/api/reading-stats');
  assert.equal(await page.evaluate(() => S.online), true);
});

test('阅读时长趋势按自然周、自然月与自然年渲染并默认高亮今日/本月', async t => {
  const { page } = await openBox(t);
  await page.waitForFunction(() => !!S.readingStats);

  // 1. Monday 2026-12-14: natural week (周一..周日), default selected = 周一 (idx 0), mouseleave restores to 今日.
  await page.evaluate(() => {
    S.readingStats = {
      ok: true,
      format: 'v2',
      hasData: true,
      today: '20261214',
      todaySec: 1380,
      weekSec: 1380,
      monthSec: 34200,
      totalSec: 100000,
      activeDays: 10,
      currentStreak: 5,
      longestStreak: 10,
      avgDailySec: 1800,
      daily: [
        { date: '20261201', sec: 1200 },
        { date: '20261213', sec: 3600 },
        { date: '20261214', sec: 1380 },
        { date: '20261215', sec: 2400 },
      ],
      years: [{ year: 2026, sec: 100000 }],
      books: [],
      topBooksTotal: [],
      topBooksRecent: [],
    };
    S.statsChartMode = 'week';
    S.chartSelectedIdx = -1;
    renderReadingStatsCard();
  });

  const weekInfo = await page.evaluate(() => {
    const cols = Array.from(document.querySelectorAll('#chartBars .chart-col'));
    return {
      labels: cols.map(c => c.querySelector('.chart-lbl').textContent),
      selectedIdx: cols.findIndex(c => c.classList.contains('is-selected')),
      readout: document.querySelector('#chartReadout').textContent,
    };
  });
  assert.deepEqual(weekInfo.labels, ['周一', '周二', '周三', '周四', '周五', '周六', '周日']);
  assert.equal(weekInfo.selectedIdx, 0);
  assert.match(weekInfo.readout, /2026-12-14.*今日.*23 分钟/);

  // Hover Sunday then mouseleave -> readout must restore to Monday (今日), not Sunday.
  await page.hover('#chartBars .chart-col[data-idx="6"]');
  await page.dispatchEvent('#chartBars', 'mouseleave');
  const restoredReadout = await page.locator('#chartReadout').textContent();
  assert.match(restoredReadout, /2026-12-14.*今日.*23 分钟/);

  // 2. Natural month (Dec 2026 -> 31 bars, default selected = day 14 -> idx 13, labels include 12/1 and 12/31 without 12/30).
  await page.evaluate(() => switchStatsChartMode('month', 1));
  const monthInfo = await page.evaluate(() => {
    const cols = Array.from(document.querySelectorAll('#chartBars .chart-col'));
    const labels = cols.map(c => c.querySelector('.chart-lbl').textContent);
    return {
      count: cols.length,
      selectedIdx: cols.findIndex(c => c.classList.contains('is-selected')),
      nonEmptyLabels: labels.filter(Boolean),
      readout: document.querySelector('#chartReadout').textContent,
    };
  });
  assert.equal(monthInfo.count, 31);
  assert.equal(monthInfo.selectedIdx, 13);
  assert.ok(monthInfo.nonEmptyLabels.includes('12/1'));
  assert.ok(monthInfo.nonEmptyLabels.includes('12/31'));
  assert.ok(!monthInfo.nonEmptyLabels.includes('12/30'));
  assert.match(monthInfo.readout, /2026-12-14.*今日.*23 分钟/);

  // 3. Natural year (Jan..Dec 2026, mid-year 2026-03-15 selects 3月 and zeroes future months).
  await page.evaluate(() => {
    S.readingStats.today = '20260315';
    S.readingStats.daily = [
      { date: '20260110', sec: 1800 },
      { date: '20260315', sec: 1200 },
      { date: '20260401', sec: 3600 },
    ];
    switchStatsChartMode('year', 2);
  });
  const yearInfo = await page.evaluate(() => {
    const cols = Array.from(document.querySelectorAll('#chartBars .chart-col'));
    return {
      labels: cols.map(c => c.querySelector('.chart-lbl').textContent),
      selectedIdx: cols.findIndex(c => c.classList.contains('is-selected')),
      readout: document.querySelector('#chartReadout').textContent,
      aprZero: cols[3].querySelector('.chart-bar').classList.contains('is-zero'),
    };
  });
  assert.deepEqual(yearInfo.labels, ['1月', '2月', '3月', '4月', '5月', '6月', '7月', '8月', '9月', '10月', '11月', '12月']);
  assert.equal(yearInfo.selectedIdx, 2);
  assert.match(yearInfo.readout, /2026年3月（本月）.*20 分钟/);
  assert.equal(yearInfo.aprZero, true);
});
