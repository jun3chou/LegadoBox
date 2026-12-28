import assert from 'node:assert/strict';
import { test, before, after } from 'node:test';
import { chromium } from 'playwright';

const origin = process.env.BOX_TEST_URL;
assert.match(origin, /^http:\/\/127\.0\.0\.1:\d+$/);
let browser;
before(async () => { browser = await chromium.launch(); });
after(async () => { await browser?.close(); });

const sources = ['青山', '古籍', '远山'].map(name => ({ name, source: name, enabled: true }));
async function openFind(t, items = sources) {
  const page = await browser.newPage({
    viewport: { width: 320, height: 700 }, isMobile: true, hasTouch: true, serviceWorkers: 'block',
  });
  const errors = [], calls = [];
  page.on('pageerror', e => errors.push(e.message));
  page.setDefaultTimeout(5000);
  t.after(async () => {
    await page.close();
    assert.deepEqual(errors, []);
  });
  await page.addInitScript(() => localStorage.setItem('kd_search_engine', 'custom'));
  await page.route('**/*', route => {
    const req = route.request();
    const url = new URL(req.url());
    if (url.origin !== origin) return route.abort();
    calls.push(url.pathname);
    const reply = data => route.fulfill({ json: { ok: true, ...data } });
    switch (url.pathname) {
      case '/api/sources':
      case '/api/search/sources': return reply({ items });
      case '/api/zlib/status':
      case '/api/kmoe/status': return reply({ configured: true, loggedIn: true });
      case '/api/legado/remote-check':
      case '/api/self-update/check': return reply({ hasUpdate: false });
      case '/api/search': return reply({
        books: sources.slice(0, 2).map(({ source }) => ({
          source, bookUrl: 'sample', name: '山海经', author: '佚名', wordCount: '12万字', lastChapter: '海内经',
        })),
        stats: { successful: 2, failed: 1, jsTimedOut: 1 },
      });
      case '/api/search/add': return reply({ added: true, id: 'book-1' });
      case '/api/shelf': return reply({ items: [{ id: 'book-1', name: '山海经', author: '佚名' }] });
      case '/api/search/detail': return reply({ book: { intro: '简介内容' } });
      case '/api/zlib/search': return reply({ books: [{ id: '1', hash: 'a', title: '山海经', publisher: '古籍出版社' }] });
      case '/api/zlib/detail': return reply({ book: { description: '版本简介' } });
      case '/api/kmoe/search': return reply({ books: [{ key: 'm', title: '山海图志', marks: ['完結'] }] });
      case '/api/kmoe/comic': return reply({ comic: { title: '山海图志', volumes: [{ id: 'v1', name: '第一卷' }] } });
      case '/api/webdav-books/status': return reply({ sources: [{ id: 's', name: '样例' }] });
      case '/api/webdav-books/list': return reply({
        sourceId: 's', path: '/', items: ['山海经.epub', '天文.txt'].map(name => ({ name, path: '/' + name, type: 'file' })),
      });
      default: return req.method() === 'GET' ? route.continue() : route.abort();
    }
  });
  await page.goto(origin + '/#sources');
  await page.waitForFunction(() => S.online && BS.sourcesLoaded && ZL.statusLoaded && KM.statusLoaded);
  async function channel(name) {
    const engine = name === 'Z-Library' ? 'zlib' : name === 'Kmoe' ? 'kmoe' : name === 'WebDAV' ? 'webdav' : 'custom';
    await page.locator(`#discoverChanRow .discover-chan-pill[data-engine="${engine}"]`).tap();
  }
  return { page, calls, channel, input: page.locator('#discoverQueryInput') };
}

test('找书保留同书多源，折叠诊断，章节和字数移到详情', async t => {
  const { page, input, calls } = await openFind(t);
  await input.fill('山海');
  await input.press('Enter');
  const rows = page.locator('#bookSearchList .bs-res-row');
  await rows.nth(1).waitFor();
  assert.equal(await rows.count(), 2);
  assert.match(await rows.first().innerText(), /青山/);
  assert.match(await rows.last().innerText(), /古籍/);
  assert.doesNotMatch(await rows.first().innerText(), /海内经|12万/);
  assert.equal(await page.locator('#bookSearchStatusText').innerText(), '2 条结果');
  const diag = page.locator('#bookSearchDiagChips');
  assert.equal(await diag.isVisible(), false);
  await page.locator('#bsDiagnostics').tap();
  assert.match(await diag.innerText(), /JS 超时 1/);
  assert.equal(calls.filter(path => path === '/api/search').length, 1);
  await rows.first().locator('.bs-res-title').tap();
  await page.getByText('简介内容').waitFor();
  assert.match(await page.locator('#bsDetailLast').innerText(), /海内经/);
  assert.match(await page.locator('#bsDetailBadges').innerText(), /12万/);
});

test('空书源能直接打开文件导入，全部停用时可进入批量管理', async t => {
  const { page } = await openFind(t, []);
  const fcPromise = page.waitForEvent('filechooser');
  await page.locator('#bsSourceGuide button', { hasText: '导入书源' }).tap();
  await fcPromise;
  await page.locator('#sourcesManageModal.is-open').waitFor();
  assert.equal(await page.locator('#sourcesList').innerText(), '');
  assert.equal(await page.locator('#srcBatchToggleBtn').isHidden(), true);
  await page.locator('#sourcesManageModal button[title="关闭"]').tap();
  await page.locator('#sourcesManageModal').waitFor({ state: 'hidden' });
  const disabledItems = [{ index: 0, name: '古籍', source: 'a', enabled: false }];
  await page.route(origin + '/api/sources', route => route.fulfill({ json: { ok: true, items: disabledItems } }));
  await page.evaluate(items => bsSyncFromManageSources(items), disabledItems);
  await page.locator('#bsSourceGuide button', { hasText: '启用书源' }).tap();
  await page.locator('#sourcesManageModal.is-open').waitFor();
  await page.locator('#srcBatchToggleBtn').waitFor({ state: 'visible' });
  await page.locator('#srcBatchToggleBtn').tap();
  await page.locator('#srcBatchBar').waitFor({ state: 'visible' });
  assert.equal(await page.locator('#srcImportBtn').isHidden(), true);
  await page.locator('#srcBatchToggleBtn').tap();
  await page.locator('#srcImportBtn').waitFor({ state: 'visible' });
  assert.equal(await page.locator('#srcBatchBar').isHidden(), true);
});

test('切换渠道不自动搜索，点书名直接进入详情，WebDAV 回车不刷新', async t => {
  const { page, input, channel, calls } = await openFind(t);
  await input.fill('山海');
  await channel('Z-Library');
  assert.equal(await input.inputValue(), '山海');
  assert.equal(calls.includes('/api/zlib/search'), false);
  await input.press('Enter');
  await page.locator('#zlibResultList .bs-res-title').tap();
  await page.getByText('版本简介').waitFor();
  assert.equal(calls.includes('/api/zlib/comments'), false);
  await page.locator('#zlibDetailModal .mini-btn').tap();
  await channel('Kmoe');
  assert.equal(calls.includes('/api/kmoe/search'), false);
  await input.press('Enter');
  await page.locator('#kmoeResultList .bs-res-title').tap();
  await page.locator('#kmoeVolList .kmoe-vol-name').waitFor();
  await page.locator('#kmoeComicModal .mini-btn').tap();
  await channel('WebDAV');
  const rows = page.locator('#webdavList .bs-res-row');
  await rows.nth(1).waitFor();
  assert.equal(await input.inputValue(), '');
  await input.fill('天文');
  const seq = await page.evaluate(() => WD.statusSeq);
  await input.press('Enter');
  assert.equal(await rows.count(), 1);
  assert.equal(await page.evaluate(() => WD.statusSeq), seq);
  const refreshed = page.waitForResponse(r => r.url().includes('/api/webdav-books/list?'));
  await page.locator('#discoverSearchGoBtn').tap();
  await refreshed;
  await page.waitForFunction(() => !WD.loading);
  assert.equal(calls.filter(path => path === '/api/webdav-books/list').length, 2);
  await channel('Z-Library');
  assert.equal(await input.inputValue(), '山海');
  assert.equal(calls.filter(path => path === '/api/zlib/search').length, 1);
});

test('加入书架只改变选中书源，去书架后保留选中详情', async t => {
  const { page, input, calls } = await openFind(t);
  await input.fill('山海');
  await input.press('Enter');
  const list = page.locator('#bookSearchList');
  await list.getByRole('button', { name: '加入书架' }).first().tap();
  const jump = list.getByRole('button', { name: '去书架' });
  await jump.waitFor();
  assert.equal(await list.getByRole('button', { name: '加入书架' }).count(), 1);
  assert.equal(calls.includes('/api/search/detail'), false);
  await jump.tap();
  await page.locator('#view1.is-active .shelf-item.is-selected[data-book-id="book-1"]').waitFor();
  assert.equal(await page.locator('#shelfDetail.is-open .mezz-title').innerText(), '山海经');
  await page.getByRole('button', { name: '关闭书籍详情' }).tap();
  await page.locator('#shelfDetail').waitFor({ state: 'hidden' });
  await page.locator('#navBar button').nth(2).tap();
  assert.equal(await input.inputValue(), '山海');
  assert.equal(await list.locator('.bs-res-row').count(), 2);
});

test('WebDAV 测试连接区分设备请求失败、异常响应和服务器错误', async t => {
  const { page, channel } = await openFind(t);
  await page.route(origin + '/api/webdav-books/status*', route =>
    route.fulfill({ json: { ok: true, sources: [] } }));
  await channel('WebDAV');
  await page.locator('#webdavEmptyBox button').tap();
  await page.locator('#wdUrlInput').fill('https://dav.example.test/Books');
  const testBtn = page.locator('#wdTestBtn');
  const msg = page.locator('#wdFormMsg');
  const endpoint = origin + '/api/webdav-books/source/test';
  for (const [response, expected] of [
    [null, '未收到 Kindle 的响应'],
    [{ status: 502, body: '<html>private-detail</html>' }, '不是有效的 JSON（HTTP 502）'],
    [{ status: 204 }, '空响应（HTTP 204）'],
    [{ json: { unrelated: 'private-detail' } }, '未返回有效的测试结果（HTTP 200）'],
    [{ status: 502, json: { ok: false, error: 'Kindle 查询 DNS 超时' } }, 'Kindle 查询 DNS 超时'],
    [{ json: { ok: true, count: 3 } }, '连接成功（检测到 3 项）'],
  ]) {
    await page.route(endpoint, route => response ? route.fulfill(response) : route.abort(), { times: 1 });
    await testBtn.tap();
    await msg.filter({ hasText: expected }).waitFor();
    assert.doesNotMatch(await msg.innerText(), /private-detail/);
    assert.equal(await testBtn.isEnabled(), true);
    assert.equal(await testBtn.innerText(), '测试连接');
  }
});

test('WebDAV 只在选择引用时读取设备配置，测试与保存不携带手填凭据，变更需确认', async t => {
  const { page, channel } = await openFind(t);
  let revision = 'device-a', reads = 0, saved = [];
  const submissions = [];
  await page.route(origin + '/api/webdav-books/**', route => {
    const req = route.request(), url = new URL(req.url());
    const reply = data => route.fulfill({ json: { ok: true, ...data } });
    if (url.searchParams.get('device') === '1') {
      reads++;
      return reply({ revision, url: 'https://dav.example.test/Books', username: revision });
    }
    if (url.pathname.endsWith('/status')) return reply({ sources: saved });
    if (url.pathname.endsWith('/list')) return reply({ sourceId: 'linked', revision, path: '/', items: [] });
    const payload = req.postDataJSON();
    submissions.push(payload);
    if (url.pathname.endsWith('/test')) return reply({ count: 2 });
    if (url.pathname.endsWith('/save')) {
      saved = [{ id: 'linked', name: '设备 WebDAV', useDevice: true, revision }];
      return reply({ sources: saved, activeId: 'linked', savedId: 'linked' });
    }
    return route.abort();
  });
  await channel('WebDAV');
  await page.locator('#webdavEmptyBox button').tap();
  await page.locator('#wdUserInput').fill('manual');
  await page.locator('#wdPassInput').fill('manual-dummy');
  assert.equal(reads, 0);
  await page.locator('#wdDeviceSwitch').tap();
  const info = page.locator('#wdDeviceInfo');
  await info.getByText('https://dav.example.test/Books').waitFor();
  assert.equal(await page.locator('#wdPassInput').isVisible(), false);
  await page.locator('#wdTestBtn').tap();
  await page.locator('#wdFormMsg', { hasText: '连接成功' }).waitFor();
  await page.locator('#wdSaveBtn').tap();
  await page.locator('#webdavBooksModal').waitFor({ state: 'hidden' });
  const expected = { id: '', name: '', revision: '', deviceRevision: revision };
  assert.deepEqual(submissions, [expected, expected]);
  assert.equal(reads, 1);
  revision = 'device-b';
  await page.locator('#discoverTuneBtn').tap();
  await page.locator('#discoverTuneMenu #webdavManageMenuBtn').tap();
  await page.locator('.wd-source-meta').tap();
  await info.getByText('账号 · device-b').waitFor();
  assert.equal(await page.locator('#wdTestBtn').isDisabled(), true);
  await page.locator('#wdSaveBtn', { hasText: '确认变更' }).tap();
  await page.locator('#webdavBooksModal').waitFor({ state: 'hidden' });
  assert.deepEqual(submissions[2], {
    id: 'linked', name: '设备 WebDAV', revision: 'device-a', deviceRevision: 'device-b',
  });
});
