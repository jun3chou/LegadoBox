// Run alongside medals.test.mjs with BOX_SIM_URL pointing at the local Box simulator.
import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { chromium } from 'playwright';

const base = process.env.BOX_SIM_URL;

test('annual poster draws every earned medal in dated four-column groups', { skip: !base }, async t => {
  assert.match(base, /^http:\/\/(localhost|127\.0\.0\.1):\d+\/?$/);
  const browser = await chromium.launch();
  t.after(() => browser.close());
  const page = await browser.newPage({ viewport: { width: 320, height: 568 }, isMobile: true, hasTouch: true });
  page.setDefaultTimeout(8000);
  const errors = [], requests = [];
  page.on('pageerror', e => errors.push(e.message));
  page.on('request', req => requests.push(new URL(req.url()).pathname));
  const daily = Array.from({ length: 365 }, (_, i) => ({
    date: new Date(Date.UTC(2026, 0, i + 1)).toISOString().slice(0, 10), sec: 7200
  }));
  const stats = { ok: true, today: '20261231', daily, books: [{ id: 'b1', name: '测试书', yearSec: 7200 }] };
  await page.route('**/api/reading-stats', route => route.fulfill({ json: stats }));
  await page.goto(base);
  await page.waitForFunction(() => S.authenticated && S.readingStats?.today === '20261231' && !_statsReqLock);
  const reads = () => requests.filter(path => path === '/api/reading-stats').length;
  const before = reads();
  await page.evaluate(() => {
    S.reportQuotes = [{ quote: '书摘位于书架下方。' }];
    S.reportShowQuote = true;
  });
  await page.tap('#openReportBtn');
  await page.waitForSelector('#reportSaveBtn:enabled');
  const { groups, labels, height } = await page.evaluate(() => {
    const canvas = document.querySelector('#reportCanvas');
    const ctx = canvas.getContext('2d');
    const labels = [];
    const fillText = ctx.fillText;
    ctx.fillText = function (text, x, y, ...args) {
      labels.push({ text, x, y });
      fillText.call(this, text, x, y, ...args);
    };
    try {
      renderReadingReport();
    } finally {
      ctx.fillText = fillText;
    }
    return { groups: computeReportData().awards, labels, height: canvas.height };
  });
  assert.deepEqual(groups.map(g => g.family), ['week', 'month', 'hours', 'secret']);
  assert.equal(groups[0].count, 53);
  assert.equal(groups[1].count, 12);
  const earned = groups.flatMap(g => g.items);
  assert.equal(new Set(earned.map(a => a.id)).size, earned.length);
  const text = labels.map(l => l.text);
  assert(text.includes('共获得 ' + earned.length + ' 枚'));
  const names = ['周纪念章', '月纪念章', '累计阅读', '隐藏彩蛋', '近 26 周阅读足迹'];
  for (const [i, group] of groups.entries()) {
    const dates = group.items.map(a => a.date);
    assert.deepEqual(dates, [...dates].sort());
    const start = text.indexOf(names[i]), end = text.indexOf(names[i + 1]);
    assert(start >= 0 && end > start);
    assert.equal(text[start + 1], group.count + ' 枚');
    const body = labels.slice(start + 2, end);
    assert.equal(body.length, 2 * group.count);
    for (const [j, award] of group.items.entries()) {
      const title = body[j * 2], detail = body[j * 2 + 1];
      assert.equal(title.text, award.title.split(' · ')[0]);
      assert.equal(title.x, detail.x);
      assert(title.y < detail.y && detail.y < labels[end].y);
      if (j >= 4) {
        assert.equal(title.x, body[(j - 4) * 2].x);
        assert(title.y > body[(j - 4) * 2 + 1].y);
      } else if (j) {
        assert.equal(title.y, body[0].y);
        assert(title.x > body[(j - 1) * 2].x);
      }
    }
  }
  for (const detail of ['第 53 周', '12 月  ★★★★', '700 小时', '1 月 1 日']) assert(text.includes(detail));
  assert(text.indexOf('本年书架') > text.indexOf('近 26 周阅读足迹'));
  assert(text.indexOf('书摘位于书架下方。') > text.indexOf('本年书架'));
  assert(labels.at(-1).y < height);
  const [download] = await Promise.all([page.waitForEvent('download'), page.tap('#reportSaveBtn')]);
  const png = await readFile(await download.path());
  assert.equal(png.readUInt32BE(16), 1080);
  assert.equal(png.readUInt32BE(20), height);
  const toggle = page.locator('#reportShowMedals');
  await toggle.tap();
  const canvas = page.locator('#reportCanvas');
  assert(await canvas.evaluate(el => el.height) < height);
  await toggle.tap();
  assert.equal(await canvas.evaluate(el => el.height), height);
  const nextYear = await page.evaluate(() => readingReportSummary({
    today: '20270101', daily: ['20261230', '20261231', '20270101'].map(date => ({ date, sec: 3600 }))
  }).awards.flatMap(g => g.items));
  assert(nextYear.some(a => a.id === 'week-2026-W53'));
  assert(nextYear.every(a => a.date === '2027-01-01' && a.family !== 'month'));
  assert.equal(reads(), before);
  assert(!requests.some(path => path.includes('reading-medals')));
  assert.deepEqual(errors, []);
});
