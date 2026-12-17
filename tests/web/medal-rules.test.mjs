// node --test tests/web/medal-rules.test.mjs
import assert from 'node:assert/strict';
import test from 'node:test';
import { collection, shift, edition } from '../../kindle-server/web/reading-medals.js';
const stats = (today, entries, totalSec) => ({
  today,
  daily: entries.map(([date, sec]) => ({ date, sec })),
  totalSec,
});
const days = (first, n, seconds) => Array.from({ length: n }, (_, i) => [shift(first, i), seconds]);
const get = (view, id) => view.groups[id.split('-')[0]].find((x) => x.medal.id === id);
test('four editions retain the artwork and identifiers', () => {
  const m = edition(2026);
  assert.deepEqual([...new Set(m.map((x) => x.shape))], ['circle', 'oct', 'hex', 'star']);
  assert.equal(m.length, 130);
  assert.equal(new Set(m.map((x) => x.id)).size, m.length);
  assert.equal(new Set(m.filter((x) => x.period === 'week').map((x) => x.pattern)).size, 53);
  assert.equal(m.find((x) => x.id === 'hours-3000').name, '萤火树屋');
  assert.equal(m.find((x) => x.id === 'hours-10000').top, 'ETERNITY');
});
test('three of five, ISO week year, and no credit for future, duplicate, or invalid days', () => {
  const v = collection(
    stats('20260101', [
      ['20251229', 3600],
      ['20251230', 3600],
      ['20251231', 3600],
      ['20251231', 3600],
      ['20260108', 36000],
      ['20250231', 3000],
    ])
  );
  assert.deepEqual(v.years, [2026, 2025]);
  const weekly = get(v, 'week-2026-W01');
  assert.equal(weekly.date, '2025-12-31');
  assert.equal(weekly.state.days, 3);
  assert.equal(v.total, 10800);
  assert.equal(get(v, 'week-2026-W02').won, false);
  assert.equal(get(v, 'hours-3').date, '2025-12-31');
});
test('monthly upgrades keep the first date, day and duration tracks both work', () => {
  const entries = days('2026-06-01', 28, 60);
  for (const [count, stars] of [
    [6, 0],
    [7, 1],
    [15, 2],
    [22, 3],
    [28, 4],
  ]) {
    const j = get(collection(stats('20260630', entries.slice(0, count))), 'month-2026-06');
    assert.equal(j.state.level, stars);
    assert.equal(j.date, stars ? '2026-06-07' : '');
    if (stars) assert.equal(j.medal.ornament, stars);
  }
  const hot = collection(stats('20260630', days('2026-06-01', 5, 36000)));
  assert.equal(get(hot, 'month-2026-06').state.level, 4);
});
test('cumulative totals are not re-added to daily rows or reset when browsing another year', () => {
  const a = stats('20260130', days('2025-09-01', 120, 36000), 4320000);
  for (const year of [2025, 2026]) {
    const v = collection(a, year);
    assert.equal(v.total, 4320000);
    assert.equal(get(v, 'hours-1000').date, '2025-12-09');
    assert.equal(get(v, 'hours-1000').medal.gems, 2);
    assert(!get(v, 'hours-1500').won);
  }
  const legacy = collection(stats('20260130', [], 36000000));
  assert.equal(legacy.groups.hours.filter((x) => x.won).length, 35);
  assert.equal(get(legacy, 'hours-10000').date, '');
  assert(!legacy.groups.week.some((w) => w.won));
});
test('secret awards settle short days after midnight and handle gaps, lunar and solar holidays', () => {
  const fish = days('2026-02-01', 5, 180);
  assert(!get(collection(stats('20260205', fish)), 'secret-fish').won);
  const view = collection(
    stats('20261217', [...fish, ['20260217', 3600], ['20260423', 3600], ['20260524', 3400]])
  );
  assert.equal(get(view, 'secret-fish').date, '2026-02-05');
  assert.equal(get(view, 'secret-sleep').date, '2026-04-23');
  assert(view.groups.secret.some((i) => i.date === '2026-02-17' && i.medal.name === '开卷大吉'));
  assert(view.groups.secret.some((i) => i.date === '2026-04-23' && i.medal.name === '以书为友'));
});
test('empty records do not award anything', () => {
  const view = collection({ today: '2026-12-17', daily: null, totalSec: 0 });
  assert.equal(
    Object.values(view.groups)
      .flat()
      .filter((m) => m.won).length,
    0
  );
});
test('WebViews without a Chinese calendar keep the same dated festival medals', async () => {
  const other = await import('../../kindle-server/web/reading-medals.js?fallback');
  const expected = [2025, 2026, 2027].map((y) => edition(y).map((m) => m.issue));
  const original = Intl.DateTimeFormat;
  try {
    Intl.DateTimeFormat = function () {
      throw Error('no Chinese calendar');
    };
    assert.deepEqual(
      [2025, 2026, 2027].map((y) => other.edition(y).map((m) => m.issue)),
      expected
    );
  } finally {
    Intl.DateTimeFormat = original;
  }
});

test('2027 changes festival and monthly editions before ISO week one, preserving older awards', () => {
  const rows = [['20260101', 3600], ['20270206', 3600]];
  const january = collection(stats('20270101', rows));
  assert.equal(january.current.weekKey, '2026-W53');
  assert.deepEqual(january.years, [2027, 2026]);
  const next = collection(stats('20270104', rows));
  assert.equal(next.current.weekKey, '2027-W01');
  assert.equal(next.groups.week.length, 52);
  assert.equal(new Set(next.groups.week.map((w) => w.medal.pattern)).size, 52);
  assert.equal(next.groups.month.length, 12);
  assert.equal(next.groups.secret.filter((e) => e.medal.issue).length, 12);
  assert.equal(next.groups.secret.filter((e) => !e.medal.issue).length, 18);
  const feb = collection(stats('20270206', rows));
  const dates = Object.fromEntries(feb.groups.secret.map((e) => [e.medal.name, e.medal.issue]));
  assert.equal(dates['岁岁有书'], '2027-02-05');
  assert.equal(dates['开卷大吉'], '2027-02-06');
  assert.equal(dates['灯火阑珊'], '2027-02-20');
  assert(feb.groups.secret.find((e) => e.medal.name === '开卷大吉').won);
  assert(!feb.groups.secret.find((e) => e.medal.name === '新年第一页').won);
  assert(collection(stats('20270206', rows), 2026).groups.secret.find((e) => e.medal.name === '新年第一页').won);
});
