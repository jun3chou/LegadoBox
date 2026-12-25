import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';
import { fileURLToPath } from 'node:url';
const { chromium } = createRequire(import.meta.url)('playwright');

test('设备书库按需加载，选择和排序不请求网络，取消和确认分离', async t => {
  const browser = await chromium.launch();
  t.after(() => browser.close());
  const page = await browser.newPage({ viewport: { width: 320, height: 600 }, isMobile: true, hasTouch: true });
  page.setDefaultTimeout(5000);
  const errors = [], writes = [];
  page.on('pageerror', e => errors.push(e.message));
  page.on('dialog', d => { errors.push(d.message()); d.dismiss(); });
  let loads = 0, mode = 'lan';
  const books = [
    { id: 'first', name: '春日', file: '春日.txt', author: '张三', modified: 300, size: 1234, onShelf: true, local: true },
    { id: 'other', name: '书 <b> & 山', file: '文章/书.epub', modified: 100, size: 987654, removed: true, local: false },
    { id: 'locked', name: '只读', file: '只读.pdf', modified: 0, size: 99, readOnly: true, local: false }
  ];
  await page.route('**/*', async route => {
    const req = route.request();
    const url = new URL(req.url());
    if (url.origin !== 'http://box.test') return route.abort();
    const name = url.pathname;
    if (name === '/' || /^\/assets\/[\w.-]+$/.test(name)) {
      const file = name === '/' ? 'index.html' : name.slice(8);
      return route.fulfill({ path: fileURLToPath(new URL('../../kindle-server/web/' + file, import.meta.url)) });
    }
    const ok = data => route.fulfill({ json: { ok: true, ...data } });
    if (name === '/api/sync/cloud-library') {
      if (req.method() === 'POST') {
        const body = req.postDataJSON();
        writes.push(body);
        if (body.ids.length === 1) return ok({ deleted: body.ids });
        return ok({ deleted: ['first'], warning: '其他原书未确认删除' });
      }
      loads++;
      return ok({ library: { mode, host: mode === 'lan' ? '已配对设备' : 'dav.test', directory: 'legado/books/', books: mode === 'none' ? [] : books } });
    }
    if (name === '/api/status') return ok({ model: 'Kindle', mode: 'daemon', legadoVersion: '0.7.1' });
    if (name === '/api/sync/config') return ok({ lanSyncEnabled: true, readingDevices: [] });
    if (name === '/api/auth/status') return ok({ authenticated: true });
    if (name === '/api/webdav-config') return ok({ config: { configured: true } });
    return ok({ items: [], groups: [], peers: [] });
  });
  await page.goto('http://box.test/');
  const loc = selector => page.locator(selector);
  const tap = cmd => loc('[data-cloud="' + cmd + '"]').tap();
  await loc('#navBar button').nth(3).tap();
  await loc('#mgmtTabSeg button').nth(2).tap();
  await loc('#cloudLibraryRow').waitFor();
  assert.equal(loads, 0);
  await loc('#cloudLibraryRow').tap();
  await loc('#cloudList .cloud-book').first().waitFor();
  const header = loc('#cloudLibrary .fm-preview-head');
  assert.equal(await header.getByRole('heading', { name: '云端书库管理', level: 3 }).count(), 1);
  assert.equal(await header.getByRole('button', { name: '关闭' }).count(), 1);
  assert.ok(await header.evaluate(head => {
    const title = head.querySelector('#cloudTitle');
    const select = head.querySelector('[data-cloud="select"]');
    const close = head.querySelector('[data-cloud="back"]');
    return title.offsetLeft === head.offsetLeft && title.scrollWidth <= title.clientWidth &&
      select.offsetLeft < close.offsetLeft && close.offsetHeight === head.offsetHeight &&
      close.offsetWidth === close.offsetHeight;
  }));
  const checkSpacing = async gap => {
    const spacing = await loc('#cloudList .cloud-book').evaluateAll(rows => {
      const cover = i => rows[i].querySelector('.cloud-cover').getBoundingClientRect();
      const style = getComputedStyle(rows[0]);
      return [Math.round(cover(1).top - cover(0).bottom), style.borderBottomWidth, style.gap];
    });
    assert.deepEqual(spacing, [17, '1px', gap]);
  };
  await checkSpacing('7px');
  const transition = selector => loc(selector).evaluate(e => getComputedStyle(e).transitionProperty);
  assert.match(await transition('#cloudLibrary .modal-card'), /transform/);
  assert.equal(await loc('#cloudLibrary select, #cloudConfirm input, #cloudLibrary input[type=checkbox]').count(), 0);
  assert.equal(await loc('#cloudLibrary .modal-card').evaluate(e => e.scrollWidth <= e.clientWidth), true);
  assert.match(await loc('#cloudOrigin').textContent(), /局域网共享书库 · 共 /);
  assert.match(await loc('#cloudTotals').textContent(), /本机/);
  assert.equal(await loc('#cloudHero').evaluate(e => e.scrollWidth <= e.clientWidth), true);
  assert.equal(await loc('.cloud-book[data-id="first"] em').textContent(), '本机已存');
  assert.match(await loc('.cloud-book[data-id="other"]').innerText(), /仅对端/);
  await tap('sort');
  await loc('[data-sort="size"]').tap();
  assert.match(await loc('.cloud-book').first().innerText(), /书 <b> & 山/);
  await loc('.cloud-book').first().tap();
  await loc('#cloudConfirm.is-open').waitFor();
  assert.match(await transition('#cloudConfirm .modal-card'), /transform/);
  assert.equal(await loc('#cloudDetach').isVisible(), false);
  assert.equal(await loc('#cloudFiles > div > span:last-child').textContent(), '文章/书.epub');
  assert.doesNotMatch(await loc('#cloudConfirm').innerText(), /本机 Box|legado\/books|KB|MB/);
  assert.match(await loc('#cloudImpact').innerText(), /仅存于其他设备.*不占本机空间.*同步删除/);
  await page.keyboard.press('Escape');
  await loc('#cloudConfirm').waitFor({ state: 'hidden' });
  assert.deepEqual(writes, []);
  await tap('select');
  await loc('#cloudQuery').fill('张三');
  await tap('all');
  await tap('clear');
  assert.equal(await loc('.cloud-book[aria-pressed=true]').count(), 1);
  await tap('all');
  assert.equal(await loc('.cloud-book[aria-pressed=true]').count(), 2);
  assert.equal(loads, 1);
  await tap('remove');
  assert.match(await loc('#cloudImpact').innerText(), /含 1 本仅存于对端/);
  assert.match(await loc('#cloudDetach').innerText(), /移出 1 本/);
  assert.equal(await loc('#cloudDetach').getAttribute('aria-checked'), 'false');
  await tap('detach');
  await tap('commit');
  await loc('#cloudConfirm').waitFor({ state: 'hidden' });
  assert.deepEqual(writes, [{ ids: ['first', 'other'], remove: true }]);
  assert.match(await loc('#cloudFeedback').innerText(), /已删除 1 本.*未确认/);
  assert.equal(await loc('.cloud-book').count(), 2);
  assert.equal(await loc('#toastWrap .toast.ok').count(), 0);
  await loc('.cloud-book[data-id="other"]').tap();
  await tap('commit');
  const success = loc('#toastWrap .toast.ok');
  await loc('#toastWrap .toast.ok.is-open').waitFor();
  assert.equal(await success.textContent(), '已删除 1 本云端原书，书架不变');
  assert.equal(await loc('#cloudFeedback').isHidden(), true);
  await success.waitFor({ state: 'detached' });
  assert.equal(await loc('#cloudFeedback').isHidden(), true);
  await tap('back');
  await loc('#cloudLibrary').waitFor({ state: 'hidden' });
  await page.emulateMedia({ colorScheme: 'dark', reducedMotion: 'reduce' });
  mode = 'dav';
  await loc('#cloudLibraryRow').tap();
  await loc('#cloudHero.external').waitFor();
  assert.equal(await loc('#cloudLibrary .modal-card').evaluate(e => getComputedStyle(e).transitionDuration), '0s');
  assert.match(await loc('#cloudOrigin').textContent(), /外部 WebDAV · dav.test/);
  await loc('.cloud-book[data-id="first"]').tap();
  await loc('#cloudConfirm.is-open').waitFor();
  assert.doesNotMatch(await loc('#cloudConfirm').innerText(), /dav\.test|legado\/books|书架《/);
  assert.match(await loc('#cloudImpact').innerText(), /无法再从此书库下载/);
  assert.equal(await loc('#cloudDetach').getAttribute('aria-checked'), 'false');
  await tap('cancel');
  mode = 'none';
  await tap('refresh');
  await loc('.cloud-empty button').waitFor();
  assert.equal(await loc('.cloud-book').count(), 0);
  await loc('.cloud-empty button').tap();
  await loc('#cloudLibrary').waitFor({ state: 'hidden' });
  assert.equal(loads, 3);
  mode = 'lan';
  await page.setViewportSize({ width: 500, height: 800 });
  books.push(...Array.from({ length: 180 }, (_, i) => ({
    name: '文集' + i, file: 'book-' + i + '.txt', id: 'book' + i, size: 20, modified: 10
  })));
  await loc('#cloudLibraryRow').tap();
  await loc('.cloud-book').first().waitFor();
  assert.equal(await loc('.cloud-book').count(), 60);
  await tap('select');
  await checkSpacing('11px');
  await tap('all');
  assert.match(await loc('#cloudPicked').textContent(), /182 本/);
  await tap('remove');
  await loc('#cloudPrompt').waitFor();
  assert.match(await loc('#cloudPrompt').textContent(), /182 本/);
  assert.ok(await loc('#cloudFiles').evaluate(list => {
    const impact = document.getElementById('cloudImpact').getBoundingClientRect();
    const choice = document.getElementById('cloudDetach').getBoundingClientRect();
    const actions = document.querySelector('#cloudConfirm .modal-actions').getBoundingClientRect();
    list.scrollTop = 50;
    return list.scrollTop > 0 && impact.top >= list.getBoundingClientRect().bottom &&
      choice.bottom <= actions.top && actions.bottom <= innerHeight;
  }));
  await tap('cancel');
  assert.equal(writes.length, 2);
  assert.equal(loads, 4);
  assert.deepEqual(errors, []);
});

test('仅可见书目加载封面，优先本机并核对外部文件名，缺图保留占位', async t => {
  const browser = await chromium.launch();
  t.after(() => browser.close());
  const page = await browser.newPage({ viewport: { width: 390, height: 720 } });
  page.setDefaultTimeout(5000);
  const requests = [], errors = [];
  page.on('pageerror', e => errors.push(e.message));
  const key = n => String(n).repeat(64);
  const books = Array.from({ length: 30 }, (_, i) => ({
    id: String(i), name: '样书' + i, file: i + '.epub', modified: 100 - i, size: 32,
    coverKey: i < 5 ? key(i) : '', coverFile: i === 0 ? 'local.png' : i === 1 ? 'bad.png' : '',
    verifyFile: i === 2 || i === 3
  }));
  books[29].coverKey = key(9);
  const asset = file => fileURLToPath(new URL('../../kindle-server/web/' + file, import.meta.url));
  await page.route('**/*', route => {
    const url = new URL(route.request().url());
    if (url.origin !== 'http://box.test') return route.abort();
    const path = url.pathname, q = url.searchParams;
    if (path === '/' || /^\/assets\/[\w.-]+$/.test(path))
      return route.fulfill({ path: asset(path === '/' ? 'index.html' : path.slice(8)) });
    const json = data => route.fulfill({ json: data });
    const png = () => route.fulfill({ path: asset('legado-logo.png') });
    if (path === '/api/sync/cloud-library')
      return json({ ok: true, library: { mode: 'dav', host: 'dav.test', coverSource: 'snapshot', books } });
    if (path === '/api/shelf/cover') {
      requests.push(q.get('file'));
      return q.get('file') === 'local.png' ? png() : route.fulfill({ status: 404 });
    }
    if (path === '/api/sync/cloud-library/cover') {
      assert.equal(q.get('source'), 'snapshot');
      if (q.has('book')) {
        requests.push('verify-' + q.get('book')[0]);
        return json('2.epub');
      }
      if (q.has('image')) {
        requests.push('image-' + q.get('image')[0]);
        return png();
      }
      requests.push('index');
      return json(Object.fromEntries([0, 1, 2, 3, 9].map(n => [key(n), key(n)])));
    }
    return json({ ok: true, authenticated: true, model: 'KT6', legadoVersion: '0.7.1', mode: 'daemon', items: [], groups: [], peers: [], readingDevices: [] });
  });
  await page.goto('http://box.test/');
  await page.locator('#navBar button').nth(3).click();
  await page.locator('#mgmtTabSeg button').nth(2).click();
  await page.locator('#cloudLibraryRow').click();
  const row = i => page.locator('.cloud-book[data-id="' + i + '"]');
  for (const i of [0, 1, 2]) await row(i).locator('canvas').waitFor();
  assert.equal(await row(0).locator('canvas').evaluate(c => c.width), 120);
  await row(0).click();
  await page.locator('#cloudFiles canvas').waitFor();
  await page.locator('[data-cloud="cancel"]').click();
  await page.locator('#cloudConfirm').waitFor({ state: 'hidden' });
  await page.locator('[data-cloud="select"]').click();
  await row(2).locator('canvas').waitFor();
  assert.equal(await row(3).locator('.shelf-art').isVisible(), true);
  assert.equal(await row(4).locator('.shelf-art').isVisible(), true);
  assert.deepEqual([...requests].sort(), ['bad.png', 'image-1', 'image-2', 'index', 'local.png', 'verify-2', 'verify-3']);
  await row(29).scrollIntoViewIfNeeded();
  await row(29).locator('canvas').waitFor();
  assert.equal(requests.at(-1), 'image-9');
  assert.equal(requests.filter(v => v === 'index').length, 1);
  assert.deepEqual(errors, []);
});
