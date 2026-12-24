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
    { id: 'first', name: '春日', file: '春日.txt', author: '张三', modified: 300, size: 1234, onShelf: true },
    { id: 'other', name: '书 <b> & 山', file: '文章/书.epub', modified: 100, size: 987654, removed: true },
    { id: 'locked', name: '只读', file: '只读.pdf', modified: 0, size: 99, readOnly: true }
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
        writes.push(req.postDataJSON());
        return ok({ deleted: ['first'], warning: '其他原书未确认删除' });
      }
      loads++;
      return ok({ library: { mode, host: mode === 'lan' ? '本机 Box' : 'dav.test', directory: 'legado/books/', books: mode === 'none' ? [] : books } });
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
  const transition = selector => loc(selector).evaluate(e => getComputedStyle(e).transitionProperty);
  assert.match(await transition('#cloudLibrary .modal-card'), /transform/);
  assert.equal(await loc('#cloudLibrary select, #cloudConfirm input, #cloudLibrary input[type=checkbox]').count(), 0);
  assert.equal(await loc('#cloudLibrary .modal-card').evaluate(e => e.scrollWidth <= e.clientWidth), true);
  assert.match(await loc('#cloudOrigin').textContent(), /本机 Box/);
  await tap('sort');
  await loc('[data-sort="size"]').tap();
  assert.match(await loc('.cloud-book').first().innerText(), /书 <b> & 山/);
  await loc('.cloud-book').first().tap();
  await loc('#cloudConfirm.is-open').waitFor();
  assert.match(await transition('#cloudConfirm .modal-card'), /transform/);
  assert.equal(await loc('#cloudDetach').isVisible(), false);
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
  await tap('detach');
  await tap('commit');
  await loc('#cloudConfirm').waitFor({ state: 'hidden' });
  assert.deepEqual(writes, [{ ids: ['first', 'other'], remove: true }]);
  assert.match(await loc('#cloudFeedback').innerText(), /已删除 1 本.*未确认/);
  assert.equal(await loc('.cloud-book').count(), 2);
  await tap('back');
  await loc('#cloudLibrary').waitFor({ state: 'hidden' });
  await page.emulateMedia({ colorScheme: 'dark', reducedMotion: 'reduce' });
  mode = 'dav';
  await loc('#cloudLibraryRow').tap();
  await loc('#cloudHero.external').waitFor();
  assert.equal(await loc('#cloudLibrary .modal-card').evaluate(e => getComputedStyle(e).transitionDuration), '0s');
  assert.match(await loc('#cloudOrigin').textContent(), /外部 WebDAV · dav.test/);
  mode = 'none';
  await tap('refresh');
  await loc('.cloud-empty button').waitFor();
  assert.equal(await loc('.cloud-book').count(), 0);
  await loc('.cloud-empty button').tap();
  await loc('#cloudLibrary').waitFor({ state: 'hidden' });
  assert.equal(loads, 3);
  mode = 'lan';
  books.push(...Array.from({ length: 180 }, (_, i) => ({
    name: '文集' + i, file: 'book-' + i + '.txt', id: 'book' + i, size: 20, modified: 10
  })));
  await loc('#cloudLibraryRow').tap();
  await loc('.cloud-book').first().waitFor();
  assert.equal(await loc('.cloud-book').count(), 60);
  await tap('select');
  await tap('all');
  assert.match(await loc('#cloudPicked').textContent(), /182 本/);
  await tap('remove');
  await loc('#cloudPrompt').waitFor();
  assert.match(await loc('#cloudPrompt').textContent(), /182 本/);
  await tap('cancel');
  assert.equal(writes.length, 1);
  assert.equal(loads, 4);
  assert.deepEqual(errors, []);
});
