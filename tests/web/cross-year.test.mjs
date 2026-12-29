import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import vm from 'node:vm';
import { fileURLToPath } from 'node:url';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../..');
const receiptCode = fs.readFileSync(path.join(root, 'kindle-server/web/receipt-wallpaper.js'), 'utf8');
const offlineCode = fs.readFileSync(path.join(root, 'android-app/app/src/main/assets/offline-entry.js'), 'utf8');
const appCode = [
  fs.readFileSync(path.join(root, 'kindle-server/web/app.js'), 'utf8'),
  fs.readFileSync(path.join(root, 'kindle-server/web/app-stats.js'), 'utf8'),
].join('\n');

function makeRecordingCtx() {
  const texts = [];
  const ctx = {
    save() {}, restore() {}, beginPath() {}, closePath() {}, moveTo() {}, lineTo() {},
    quadraticCurveTo() {}, bezierCurveTo() {}, arc() {}, arcTo() {}, ellipse() {}, clip() {}, rect() {}, fill() {}, stroke() {},
    fillRect() {}, strokeRect() {}, setLineDash() {}, drawImage() {},
    translate() {}, scale() {}, rotate() {},
    measureText(s) { return { width: String(s).length * 12 }; },
    fillText(text) { texts.push(String(text)); },
    createLinearGradient() { return { addColorStop() {} }; },
    createRadialGradient() { return { addColorStop() {} }; },
    fillStyle: '', strokeStyle: '', font: '', textAlign: 'left', lineWidth: 1, globalAlpha: 1,
  };
  return { ctx, texts };
}

function loadReceiptSandbox(fixedIso, S) {
  const RealDate = Date;
  class MockDate extends RealDate {
    constructor(...args) {
      if (args.length === 0) super(fixedIso);
      else super(...args);
    }
    static now() { return new RealDate(fixedIso).getTime(); }
  }
  const noopEl = {
    dataset: {}, style: {}, classList: { add() {}, remove() {}, toggle() {}, contains() { return false; } },
    addEventListener() {}, appendChild() {}, querySelector() { return null; }, querySelectorAll() { return []; },
  };
  const sandbox = {
    console, Math, Number, String, Boolean, Array, Object, Map, Set, RegExp, JSON, Promise,
    Date: MockDate,
    setTimeout, clearTimeout,
    S,
    document: {
      getElementById() { return noopEl; },
      querySelector() { return null; },
      querySelectorAll() { return []; },
      createElement() { return { ...noopEl, getContext() { return makeRecordingCtx().ctx; } }; },
    },
    window: {},
    navigator: {},
    fetch: async () => ({ ok: false, status: 500, json: async () => ({}) }),
    fillRoundRect() {},
    drawRule() {},
    showAuthGate() {},
    toast() {},
  };
  vm.createContext(sandbox);
  vm.runInContext(receiptCode, sandbox, { filename: 'receipt-wallpaper.js' });
  return sandbox;
}

test('receipt-wallpaper live preview preserves real zero values in 2027 and formats cross-year ranges', () => {
  const real2027Stats = {
    ok: true,
    hasData: true,
    today: '20270101',
    todaySec: 0,
    weekSec: 7200,
    monthSec: 0,
    totalSec: 18000,
    activeDays: 5,
    currentStreak: 0,
    longestStreak: 5,
    avgDailySec: 3600,
    daily: [{ date: '20261231', sec: 7200 }],
    years: [{ year: 2026, sec: 18000 }],
    books: [{
      id: 'b2026', name: '旧年之书', author: '作者甲',
      totalSec: 18000, yearSec: 0, lastDate: '20261231',
      daily: [{ date: '20261231', sec: 7200 }],
    }],
  };
  const S = {
    status: {
      readingTime: { hasData: true, date: '20270101', todaySec: 0, totalSec: 18000 },
      recentBook: { id: 'b2026', name: '旧年之书', author: '作者甲', progressPct: 50 },
    },
    readingStats: real2027Stats,
    shelf: [],
    wpReceiptAuto: {},
  };

  // 2027-01-01 real empty new year
  const sb = loadReceiptSandbox('2027-01-01T09:00:00', S);
  const data = sb.collectReceiptLivePreviewData();
  assert.equal(data.todaySec, 0);
  assert.equal(data.weekSec, 7200);
  assert.equal(data.monthSec, 0);
  assert.equal(data.currentStreak, 0);
  assert.equal(data.longestStreak, 5);

  const pulse = makeRecordingCtx();
  sb.drawLiveReadingPulse(pulse.ctx, 1072, 1448, {
    pulseRange: 'year', pulseTopMode: 'year', pulseShowTodayWeek: true, pulseShowCurrent: true, pulseShowTop: true,
  }, data);
  assert.ok(pulse.texts.includes('0 分钟'), `expected '0 分钟' in ${pulse.texts.join(' | ')}`);
  assert.ok(pulse.texts.includes('年内活跃 0 天'));
  assert.ok(pulse.texts.includes('暂无年度阅读书目记录'));
  assert.ok(!pulse.texts.includes('百年孤独'));
  assert.ok(!pulse.texts.includes('年内活跃 12 天'));
  const topHeadingIdx = pulse.texts.indexOf('年度书目排行');
  assert.ok(topHeadingIdx >= 0);
  assert.ok(!pulse.texts.slice(topHeadingIdx).some(t => t.includes('旧年之书')));

  const billMonth = makeRecordingCtx();
  sb.drawLivePeriodBill(billMonth.ctx, 1072, 1448, { billPeriod: 'month', billLimit: 5 }, data);
  assert.ok(billMonth.texts.includes('本月书单暂无阅读记录'));
  assert.ok(!billMonth.texts.includes('百年孤独'));

  const billWeek = makeRecordingCtx();
  sb.drawLivePeriodBill(billWeek.ctx, 1072, 1448, { billPeriod: 'week', billLimit: 5 }, data);
  assert.ok(billWeek.texts.some(t => t.includes('2026.12.28 – 2027.01.03')), billWeek.texts.join(' | '));

  const cal = makeRecordingCtx();
  sb.drawLiveReadingCalendar(cal.ctx, 1072, 1448, { calWeekStart: 'mon', calMaxBars: 2 }, data);
  assert.ok(cal.texts.some(t => t.includes('本月阅读 0 天') && t.includes('0 本书')), cal.texts.join(' | '));
  assert.ok(!cal.texts.includes('百年孤独'));

  // 2026-12-28 cross-year week label
  const sb28 = loadReceiptSandbox('2026-12-28T10:00:00', S);
  const bill28 = makeRecordingCtx();
  sb28.drawLivePeriodBill(bill28.ctx, 1072, 1448, { billPeriod: 'week', billLimit: 5 }, sb28.collectReceiptLivePreviewData());
  assert.ok(bill28.texts.some(t => t.includes('2026.12.28 – 2027.01.03')));

  // Demo mode without S.readingStats still populates preview fixtures
  const sbDemo = loadReceiptSandbox('2027-01-01T09:00:00', { status: {}, shelf: [], wpReceiptAuto: {} });
  const demoBill = makeRecordingCtx();
  sbDemo.drawLivePeriodBill(demoBill.ctx, 1072, 1448, { billPeriod: 'month', billLimit: 5 }, sbDemo.collectReceiptLivePreviewData());
  assert.ok(demoBill.texts.includes('百年孤独'));
});

function runOfflineEntry({ fixedIso, snap, offlineLibrary }) {
  const RealDate = Date;
  class MockDate extends RealDate {
    constructor(...args) {
      if (args.length === 0) super(fixedIso);
      else super(...args);
    }
    static now() { return new RealDate(fixedIso).getTime(); }
  }
  const makeEl = () => ({
    style: {}, className: '', textContent: '', innerHTML: '',
    firstElementChild: { prepend() {} },
    prepend() {}, append() {}, appendChild() {}, remove() {}, querySelector() { return makeEl(); }, querySelectorAll: () => [],
    addEventListener() {}, setAttribute() {},
  });
  const elements = new Map();
  const getEl = (id) => {
    if (!elements.has(id)) elements.set(id, makeEl());
    return elements.get(id);
  };
  let rendered = 0;
  const S = { authenticated: false, status: null, readingStats: null, shelf: [] };
  const sandbox = {
    console, Math, Number, String, Boolean, Array, Object, Map, Set, RegExp, JSON, Promise,
    Date: MockDate,
    setTimeout, clearTimeout,
    savedDevice: {
      deviceId: 'd1', name: 'Kindle', model: 'KT6', modelCode: 'KT6',
      serialTail: '1234', firmware: '5.20.2', shelfCount: 1, trusted: true, requirePin: false, lastSeen: 0,
    },
    offlineLibrary,
    readUiSnapshot: () => snap,
    S,
    loadTabData: () => {}, startPolling: () => {}, refreshStatus: () => {}, retryConnection: () => {},
    getFilteredShelf: () => [],
    applyStatusData(st) { S.status = st; },
    markStatusOffline() {},
    renderStatusCard() {}, renderReadingStatsCard() { rendered++; }, renderShelf() {}, renderRecentBook() {},
    renderDeviceCard() {}, switchTab() {}, updateConnState() {}, updateRecentBookCard() {},
    location: { href: '' },
    document: {
      head: makeEl(),
      body: makeEl(),
      getElementById: getEl,
      createElement: makeEl,
      querySelector: makeEl,
      querySelectorAll: () => [],
      addEventListener() {},
    },
    window: {},
  };
  vm.createContext(sandbox);
  vm.runInContext(offlineCode, sandbox, { filename: 'offline-entry.js' });
  return { S, status: sandbox.S.status, rendered };
}

test('offline-entry advances today, updates years, and resets stale period totals across year/week boundary', () => {
  const baseSnap = {
    savedAt: new Date('2026-12-31T20:00:00').getTime(),
    requirePin: false,
    status: {
      serialTail: '1234',
      modelCode: 'KT6',
      readingTime: { hasData: true, date: '20261231', todaySec: 3600, weekSec: 7200, totalSec: 10000 },
      recentBook: { id: 'b1', name: '测试书' },
    },
    readingStats: {
      ok: true,
      hasData: true,
      today: '20261231',
      todaySec: 3600,
      weekSec: 7200,
      monthSec: 9000,
      totalSec: 10000,
      activeDays: 2,
      currentStreak: 2,
      longestStreak: 2,
      avgDailySec: 3600,
      daily: [
        { date: '20261230', sec: 3600 },
        { date: '20261231', sec: 3600 },
      ],
      years: [{ year: 2026, sec: 10000 }],
      books: [{
        id: 'b1', name: '测试书', totalSec: 10000, yearSec: 10000, lastDate: '20261231',
        daily: [{ date: '20261231', sec: 3600 }],
      }],
    },
  };

  // Same ISO week (2026-W53), cross-year 2026-12-31 -> 2027-01-01
  const ny = runOfflineEntry({
    fixedIso: '2027-01-01T10:00:00',
    snap: baseSnap,
    offlineLibrary: {
      books: { b1: { bookId: 'b1', name: '测试书', pendingReadingSec: 1800, pendingYearSec: 1800, dirty: true } },
      stats: { pendingTodaySec: 1800, pendingWeekSec: 1800, pendingTotalSec: 1800, pendingDays: { '20270101': 1800 } },
      fonts: [],
    },
  });
  assert.equal(ny.S.readingStats.today, '20270101');
  assert.equal(ny.S.readingStats.todaySec, 1800);
  assert.equal(ny.S.readingStats.monthSec, 1800);
  assert.equal(ny.S.readingStats.weekSec, 9000); // 12/30 + 12/31 + 01/01
  assert.equal(ny.S.readingStats.totalSec, 11800);
  assert.deepEqual(ny.S.readingStats.years.map(y => [y.year, y.sec]), [[2026, 10000], [2027, 1800]]);
  assert.equal(ny.S.readingStats.books[0].yearSec, 1800);
  assert.equal(ny.S.readingStats.currentStreak, 3);
  assert.equal(ny.S.status.readingTime.todaySec, 1800);
  assert.equal(ny.S.status.readingTime.weekSec, 9000);

  // New ISO week (2027-W01), cross-year 2026-12-31 -> 2027-01-04
  const w1 = runOfflineEntry({
    fixedIso: '2027-01-04T10:00:00',
    snap: baseSnap,
    offlineLibrary: {
      books: { b1: { bookId: 'b1', name: '测试书', pendingReadingSec: 600, pendingYearSec: 600, dirty: true } },
      stats: { pendingTodaySec: 600, pendingWeekSec: 600, pendingTotalSec: 600, pendingDays: { '20270104': 600 } },
      fonts: [],
    },
  });
  assert.equal(w1.S.readingStats.today, '20270104');
  assert.equal(w1.S.readingStats.todaySec, 600);
  assert.equal(w1.S.readingStats.weekSec, 600); // Must NOT add 2026-W53 weekSec
  assert.equal(w1.S.readingStats.monthSec, 600);
  assert.equal(w1.S.readingStats.currentStreak, 1);
});

function extractFunction(src, name) {
  const marker = `function ${name}(`;
  const start = src.indexOf(marker);
  assert.ok(start >= 0, `function ${name} not found`);
  const bodyStart = src.indexOf('{', start);
  let depth = 0;
  for (let i = bodyStart; i < src.length; i++) {
    if (src[i] === '{') depth++;
    else if (src[i] === '}') {
      depth--;
      if (depth === 0) return src.slice(start, i + 1);
    }
  }
  throw new Error(`unclosed function ${name}`);
}

test('app.js renderChartPeriod adds year for cross-year and past-year weeks while keeping current-year format', () => {
  const els = new Map();
  const getEl = (id) => {
    if (!els.has(id)) els.set(id, { hidden: false, disabled: false, textContent: '', attrs: {}, setAttribute(k, v) { this.attrs[k] = v; } });
    return els.get(id);
  };
  const S = { chartPeriodStart: '' };
  const sandbox = {
    Date, Math, Number, String, Array, Object,
    S,
    document: { getElementById: getEl },
  };
  vm.createContext(sandbox);
  vm.runInContext([
    extractFunction(appCode, 'parseYmdLocal'),
    extractFunction(appCode, 'fmtYmdDate'),
    extractFunction(appCode, 'chartStart'),
    extractFunction(appCode, 'renderChartPeriod'),
  ].join('\n\n'), sandbox, { filename: 'app-chart-period.js' });

  const daily = [{ date: '20261214', sec: 1200 }, { date: '20261228', sec: 1200 }, { date: '20270101', sec: 1200 }];

  sandbox.S.chartPeriodStart = '';
  sandbox.renderChartPeriod({ today: '20261228', daily }, 'week');
  assert.equal(getEl('chartPeriodLabel').textContent, '2026.12.28 – 2027.01.03');

  sandbox.S.chartPeriodStart = '';
  sandbox.renderChartPeriod({ today: '20270101', daily }, 'week');
  assert.equal(getEl('chartPeriodLabel').textContent, '2026.12.28 – 2027.01.03');

  sandbox.S.chartPeriodStart = '20261214';
  sandbox.renderChartPeriod({ today: '20270105', daily }, 'week');
  assert.equal(getEl('chartPeriodLabel').textContent, '2026.12.14 – 12.20');

  sandbox.S.chartPeriodStart = '';
  sandbox.renderChartPeriod({ today: '20261214', daily }, 'week');
  assert.equal(getEl('chartPeriodLabel').textContent, '12.14 – 12.20');
});

test('app.js rtSig includes local date so midnight rollover triggers one stats refresh without extra same-day polls', () => {
  const sigMatch = appCode.match(/const rtSig = `[^`]+`;/);
  assert.ok(sigMatch, 'rtSig assignment not found in app.js');
  assert.ok(sigMatch[0].includes('fmtYmdDate(new Date())'), `expected fmtYmdDate(new Date()) in ${sigMatch[0]}`);

  const RealDate = Date;
  let nowIso = '2026-12-31T23:59:00';
  class MockDate extends RealDate {
    constructor(...args) {
      if (args.length === 0) super(nowIso);
      else super(...args);
    }
    static now() { return new RealDate(nowIso).getTime(); }
  }
  const S = {
    readingStats: { ok: true, today: '20261231' },
    readingStatsSig: '',
    pullRefreshing: false,
    tab: 0,
  };
  let statsFreshUntil = 0;
  let calls = 0;
  const sandbox = {
    Date: MockDate, Number, String, Boolean,
    S,
    statsFreshUntil,
    loadReadingStats() { calls++; },
  };
  vm.createContext(sandbox);
  vm.runInContext(extractFunction(appCode, 'fmtYmdDate'), sandbox);
  const checkPoll = (d) => {
    const rt = d.readingTime || {};
    sandbox.d = d;
    sandbox.rt = rt;
    sandbox.statsFreshUntil = statsFreshUntil;
    vm.runInContext(`(() => {
      ${sigMatch[0]}
      if (!S.readingStats || S.readingStatsSig !== rtSig) {
        const changed = S.readingStatsSig && S.readingStatsSig !== rtSig;
        S.readingStatsSig = rtSig;
        if (changed) statsFreshUntil = 0;
        if (!(S.pullRefreshing && S.tab === 0) && Date.now() >= statsFreshUntil) loadReadingStats(false);
      }
    })()`, sandbox);
    statsFreshUntil = sandbox.statsFreshUntil;
  };
  const payload = {
    shelfCount: 10,
    pendingReadingFlush: false,
    readingTime: { hasData: true, date: '20261230', todaySec: 0, totalSec: 3600 },
  };

  checkPoll(payload);
  assert.equal(calls, 1);

  nowIso = '2026-12-31T23:59:30';
  checkPoll(payload);
  assert.equal(calls, 1);

  nowIso = '2027-01-01T00:01:00';
  checkPoll(payload);
  assert.equal(calls, 2);
});
