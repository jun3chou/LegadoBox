import { assert, EventEmitter, once, test, openBox, origin, browser } from './interactions-harness.mjs';

test('WebDAV 云端同步仅编辑开源阅读的连接参数和三项同步内容', async t => {
  const { page, tab } = await openBox(t);
  const config = {
    configured: true, url: 'https://dav.example.org', username: 'reader', hasPassword: true,
    allowHttp: false, autoSync: false, androidProgress: { directory: 'kept', inlineImages: true },
    syncContent: { library: true, shelfData: false, annotations: true }
  };
  let saved;
  await page.route('**/api/webdav-config', route => {
    if (route.request().method() === 'POST') saved = route.request().postDataJSON();
    return route.fulfill({ json: { ok: true, config } });
  });
  await page.setViewportSize({ width: 320, height: 600 });
  await tab(3);
  await page.locator('#mgmtTabSeg button', { hasText: '设置' }).tap();
  await page.locator('#webdavSettingRow').tap();
  const modal = page.locator('#webdavModal.is-open');
  await modal.locator('#davSyncContentBox').waitFor();
  await page.waitForFunction(() => document.getElementById('davCfgPass').dataset.unchanged === '1');
  assert.equal(await modal.locator('input').count(), 3);
  assert.equal(await modal.locator('[id^=davCfgAp]').count(), 0);
  assert.doesNotMatch(await modal.innerText(), /手机进度互通|段首缩进|繁简转换/);
  assert.deepEqual(await modal.getByRole('switch').evaluateAll(rows => rows.map(r =>
    [r.getAttribute('aria-label'), r.getAttribute('aria-checked')])), [
    ['返回书架后自动同步', 'false'], ['允许 HTTP', 'false'], ['书架、原书与进度', 'true'],
    ['分组与书源', 'false'], ['书签、划线与笔记', 'true'], ['自备字体', 'false'], ['离线词典', 'false']
  ]);
  await modal.getByRole('switch', { name: '分组与书源' }).tap();
  await modal.locator('#davCfgSaveAllBtn').tap();
  await modal.waitFor({ state: 'hidden' });
  assert.deepEqual(saved, {
    url: config.url, username: config.username, password: '', keepPassword: true,
    autoSync: false, allowHttp: false,
    syncContent: { library: true, shelfData: true, annotations: true, fonts: false, dictionaries: false }
  });
});

test('设备页不再加载搜书设置，找书页搜索后仍可管理书源和配置服务', async t => {
  const { page, state, tab } = await openBox(t);
  await page.setViewportSize({ width: 320, height: 700 });
  await tab(3);
  await page.locator('#mgmtTabSeg button', { hasText: '设置' }).tap();
  await page.locator('#mgmtPane_settings #webdavSettingRow').waitFor();
  assert.equal(await page.locator('#view3').getByText(/管理书源|Z-Library|Kmoe/).count(), 0);
  for (const path of ['/api/sources', '/api/zlib/status', '/api/kmoe/status']) {
    assert.ok(!state.calls.includes(path), '设备页不应读取 ' + path);
  }

  await tab(2);
  // T107: unified search bar + 4 channel pills + 1 right tune circle button, no 链接加书
  assert.equal(await page.locator('#bsPreviewLinkBtn').count(), 0);
  const chanCheck = await page.evaluate(() => {
    const bodyBg = getComputedStyle(document.body).backgroundImage;
    const shellBg = getComputedStyle(document.querySelector('.shell')).backgroundColor;
    const pills = Array.from(document.querySelectorAll('#discoverChanRow .discover-chan-pill'));
    const tune = document.getElementById('discoverTuneBtn');
    const items = [...pills, tune].map(el => el.getBoundingClientRect().toJSON());
    return {
      hasAmbient: bodyBg.includes('radial-gradient') && shellBg === 'rgba(0, 0, 0, 0)',
      count: items.length,
      sameRow: items.every(r => Math.abs(r.y + r.height / 2 - (items[0].y + items[0].height / 2)) < 2),
      noOverlap: items.every((r, i) => i === 0 || items[i - 1].right <= r.left + 0.5),
      fits320: items.every(r => r.right <= 320),
    };
  });
  assert.equal(chanCheck.hasAmbient, true, 'body 应启用连续柔光氛围底且 shell 保持透明');
  assert.equal(chanCheck.count, 5);
  assert.equal(chanCheck.sameRow, true, '320px 下 4 渠道胶囊与筛选圆钮应同行');
  assert.equal(chanCheck.noOverlap, true, '320px 下渠道胶囊不应重叠');
  assert.equal(chanCheck.fits320, true, '320px 下渠道行不应溢出');

  await page.route(origin + '/api/search', route => route.fulfill({
    json: { ok: true, books: [{ name: '山海经', source: '示例书源', bookUrl: 'local://sample', lastChapter: '第12章 北海' }] },
  }));
  await page.locator('#discoverQueryInput').fill('山海');
  await page.locator('#discoverSearchGoBtn').tap();
  const result = page.locator('#bookSearchList .bs-res-title', { hasText: '山海经' });
  await result.waitFor();

  await page.locator('#discoverTuneBtn').tap();
  const manage = page.locator('#discoverTuneMenu #bsManageSourcesBtn');
  await manage.waitFor({ state: 'visible' });
  await manage.tap();
  await page.locator('#sourcesManageModal.is-open #srcImportBtn').waitFor();
  assert.equal(await page.locator('#srcPager').count(), 0);
  await page.locator('#sourcesManageModal button[title="关闭"]').tap();
  assert.equal(await page.locator('#discoverQueryInput').inputValue(), '山海');
  assert.ok(await result.isVisible());

  for (const [engine, cfgBtnSel] of [['zlib', '#zlibConfigMenuBtn'], ['kmoe', '#kmoeConfigMenuBtn']]) {
    await page.locator(`#discoverChanRow .discover-chan-pill[data-engine="${engine}"]`).tap();
    await page.locator('#discoverTuneBtn').tap();
    assert.equal(await page.locator('#discoverTuneMenu #bsManageSourcesBtn').count(), 0);
    await page.locator(cfgBtnSel).tap();
    await page.locator(`#${engine}Modal.is-open button[title="关闭"]`).tap();
    await page.locator(`#${engine}Modal`).waitFor({ state: 'hidden' });
  }
});

test('没有启用书源时，切换我的书源与 Z-Library 保持最近搜索位置一致', async t => {
  const { page, tab } = await openBox(t);
  await page.route(origin + '/api/zlib/status*', route => route.fulfill({
    json: { configured: true, loggedIn: true },
  }));
  await page.evaluate(() => pushDiscoverSearchHistory('山海经'));
  await tab(2);
  await page.waitForFunction(() => BS.sourcesLoaded);
  const historyTop = async () => {
    const pane = page.locator('#view2 .zlib-switch-pane.is-active');
    const heading = pane.locator('.zlib-home-head');
    await heading.waitFor();
    await pane.evaluate(el => Promise.all(el.getAnimations().map(a => a.finished)));
    return (await heading.boundingBox()).y;
  };
  const top = await historyTop();
  for (const engine of ['zlib', 'custom']) {
    await page.locator(`#discoverChanRow .discover-chan-pill[data-engine="${engine}"]`).tap();
    assert.ok(Math.abs(await historyTop() - top) < 1, engine + ' 的最近搜索位置发生偏移');
  }
  await page.locator('#bookSearchList').getByRole('button', { name: '清空' }).tap();
  assert.equal(await page.locator('#bookSearchList').evaluate(el => el.offsetHeight), 0);
});

async function openZlibResults(t, { cover = false, detail } = {}) {
  const { page, tab } = await openBox(t);
  const books = ['101', '202'].map(id => ({
    id, hash: 'h' + id, title: '潮汐手记', author: '沈原', year: id === '101' ? '2025' : '2023',
    publisher: '溪岸出版社', extension: 'EPUB', filesize: '2.8 MB', language: '中文',
  }));
  await page.route(origin + '/api/zlib/status*', route => route.fulfill({
    json: { configured: true, loggedIn: true, showCover: cover, accountLabel: 'test' },
  }));
  await page.route(origin + '/api/zlib/search', route => route.fulfill({ json: { ok: true, books } }));
  await page.route(origin + '/api/zlib/detail', detail || (route => {
    const book = books.find(b => b.id === route.request().postDataJSON().id);
    return route.fulfill({ json: { ok: true, book: { ...book, description: '书籍简介', pages: '256', isbn: '9787000012340' } } });
  }));
  await tab(2);
  await page.evaluate(() => switchSearchEngine('zlib'));
  await page.locator('#zlibReadyBox').waitFor();
  await page.locator('#discoverQueryInput').fill('潮汐手记');
  await page.locator('#discoverQueryInput').press('Enter');
  const rows = page.locator('#zlibResultList .zlib-res-row');
  await rows.first().waitFor();
  const modal = page.locator('#zlibDetailModal');
  const comments = modal.locator('button[aria-controls="zlibDetailComments"]');
  const intro = modal.locator('button[aria-controls="zlibDetailIntro"]');
  const close = async () => {
    await modal.locator('.mini-btn').tap();
    await modal.waitFor({ state: 'hidden' });
  };
  return { page, rows, modal, comments, intro, close };
}

test('Z-Library 点击评论后才加载，回复、长评、分页和缓存互不干扰', async t => {
  const { page, rows, modal, comments, intro, close } = await openZlibResults(t);
  const calls = [];
  const text = '可跳转。'.repeat(40) + '<img src=x onerror=alert(1)>';
  const first = Array.from({ length: 6 }, (_, i) => ({
    id: String(i + 1), name: '小满', date: '2026-12-12', text: i ? '评论 ' + i : text,
  }));
  first.push({ id: '7', parentId: '1', name: '<b>甲</b>', text: '目录正常' },
    { id: '8', parentId: '7', name: '乙', text: '脚注也能跳转' });
  await page.route(origin + '/api/zlib/comments', route => {
    const req = route.request().postDataJSON();
    calls.push(req);
    const batch = req.offset ? [first[5], { id: '9', text: '末页' }, { id: '10', parentId: '1', text: '跨页回复' }] : first;
    return route.fulfill({ json: { ok: true, comments: batch, nextOffset: req.offset ? 0 : 8 } });
  });
  await rows.first().locator('.bs-res-main').tap();
  await rows.first().getByText('详情与评论 →').tap();
  await modal.getByText('书籍简介').waitFor();
  assert.deepEqual(calls, []);
  assert.equal(await intro.getAttribute('aria-pressed'), 'true');
  await comments.tap();
  const list = modal.locator('.zlib-comment');
  await list.first().waitFor();
  assert.equal(await list.count(), 5);
  assert.equal(await modal.locator('#zlibCommentCount').textContent(), '8+');
  await list.first().getByText('展开全文').tap();
  assert.equal(await list.first().locator('.zlib-comment-text').first().innerText(), text);
  await list.first().getByText('收起').tap();
  await list.first().locator('summary').tap();
  assert.equal(await list.first().locator('.zlib-comment-reply').count(), 2);
  assert.match(await list.first().innerText(), /乙 回复 <b>甲<\/b>/);
  assert.equal(await modal.locator('#zlibCommentList img, #zlibCommentList b').count(), 0);
  await intro.tap();
  await comments.tap();
  assert.equal(await list.first().locator('details[open]').count(), 1);
  const more = modal.getByText('加载更多评论');
  await more.tap();
  assert.equal(await list.count(), 6);
  assert.deepEqual(calls, [{ id: '101', offset: 0 }]);
  await more.tap();
  await modal.getByText('末页').waitFor();
  assert.equal(await list.count(), 7);
  assert.equal(await modal.locator('#zlibCommentCount').textContent(), '10');
  assert.equal(await list.first().getByText('跨页回复').isVisible(), true);
  assert.equal(await more.count(), 0);
  await close();
  await rows.first().locator('.zlib-row-detail-link').tap();
  await comments.tap();
  await list.first().waitFor();
  assert.deepEqual(calls, [{ id: '101', offset: 0 }, { id: '101', offset: 8 }]);
  for (const [width, height] of [[320, 568], [740, 360], [390, 844]]) {
    await page.setViewportSize({ width, height });
    await page.waitForFunction(expected => {
      const m = document.querySelector('#zlibDetailModal.is-open');
      return window.innerHeight === expected && m &&
        m.style.getPropertyValue('--sheet-height') === expected + 'px' &&
        m.querySelector('.modal-card')?.getAnimations().length === 0;
    }, height);
    const fit = await modal.evaluate(el => {
      const panel = el.querySelector('#zlibDetailComments');
      const footer = el.querySelector('#zlibDetailDlBtn').getBoundingClientRect();
      return panel.clientHeight > 45 && panel.scrollWidth <= panel.clientWidth + 1 &&
        panel.getBoundingClientRect().bottom <= footer.top && footer.bottom <= innerHeight;
    });
    assert.equal(fit, true, 'comments layout at ' + width);
  }
});

test('Z-Library 详情慢响应不抢走评论，切书取消旧请求，失败可重试，下载保持原版本', async t => {
  let late;
  const { page, rows, modal, comments, intro, close } = await openZlibResults(t, {
    cover: true,
    detail: route => {
      const req = route.request().postDataJSON();
      const send = () => route.fulfill({ json: { ok: true, book: { ...req, description: '晚到的简介' } } });
      if (req.id === '101') { late = send; return; }
      return send();
    },
  });
  let attempts = 0;
  await page.route(origin + '/api/zlib/comments', route => {
    if (route.request().postDataJSON().id === '101') return;
    if (++attempts === 1) return route.fulfill({ status: 502, json: { ok: false, error: '评论加载失败' } });
    return route.fulfill({ json: { ok: true, comments: [] } });
  });
  await rows.first().locator('.zlib-thumb').tap();
  const pending = page.waitForRequest(r => r.url().endsWith('/api/zlib/comments'));
  const aborted = page.waitForEvent('requestfailed', r => r.url().endsWith('/api/zlib/comments'));
  await comments.tap();
  await pending;
  await late();
  await modal.getByText('晚到的简介').waitFor({ state: 'attached' });
  assert.equal(await intro.getAttribute('aria-pressed'), 'false');
  assert.equal(await modal.locator('#zlibDetailDlBtn').isEnabled(), true);
  await close();
  await aborted;
  await rows.last().locator('.zlib-thumb').tap();
  await comments.tap();
  await modal.getByText('重试').tap();
  await modal.getByText('暂无评论').waitFor();
  assert.equal(attempts, 2);
  assert.equal(await modal.locator('#zlibCommentCount').textContent(), '0');
  const download = page.waitForRequest(r => r.url().endsWith('/api/zlib/download'));
  await page.route(origin + '/api/zlib/download', route => route.fulfill({ json: { ok: true, task: { state: 'done', bookId: '202' } } }));
  await modal.locator('#zlibDetailDlBtn').tap();
  assert.deepEqual((await download).postDataJSON(), { id: '202', hash: 'h202', title: '潮汐手记', ext: 'EPUB' });
  await modal.waitFor({ state: 'hidden' });
});

test('webdav books multi-source browse, drag reorder, masked password, and download', async t => {
  const mockDavUrl = process.env.BOX_WEBDAV_MOCK_URL;
  assert.ok(mockDavUrl, 'BOX_WEBDAV_MOCK_URL must be set');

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

  await page.route('**/*', async route => {
    const req = route.request();
    const url = new URL(req.url());
    if (url.origin !== origin) return route.abort();
    if (url.pathname === '/api/legado/remote-check' || url.pathname === '/api/self-update/check') {
      return route.fulfill({ json: { ok: true, hasUpdate: false } });
    }
    if (url.pathname === '/api/sources' || url.pathname === '/api/search/sources') {
      return route.fulfill({ json: { ok: true, items: [] } });
    }
    return route.continue();
  });

  await page.goto(origin, { waitUntil: 'domcontentloaded' });
  await page.waitForFunction(() => S.authenticated && S.online);

  // The existing sync configuration is independent of the remote library.
  await page.locator('#navBar button').nth(3).tap();
  await page.locator('#mgmtTabSeg button').nth(2).tap();
  await page.locator('#webdavSettingRow').tap();
  await page.locator('#webdavModal.is-open').waitFor();
  assert.equal(await page.locator('#webdavBooksModal').isVisible(), false);
  await page.locator('#webdavModal button[title="关闭"]').tap();
  await page.locator('#webdavModal').waitFor({ state: 'hidden' });

  // Switch to Discover -> WebDAV 书库
  await page.locator('#navBar button').nth(2).tap();
  await page.locator('#view2.is-active').waitFor();
  await page.locator('#discoverChanRow .discover-chan-pill[data-engine="webdav"]').tap();
  await page.locator('#webdavEmptyBox').waitFor({ state: 'visible' });

  // Open add modal (empty state enters Edit View directly) and save -> closes modal
  await page.locator('#webdavEmptyBox button').tap();
  await page.locator('#webdavBooksModal.is-open').waitFor();
  assert.equal(await page.locator('#wdModalEditView.is-active').count(), 1);
  assert.equal(await page.locator('#wdSaveBtn').isDisabled(), true, 'save disabled before URL entered');

  await page.locator('#wdNameInput').fill('NAS主库');
  await page.locator('#wdUrlInput').fill(mockDavUrl + '/nas');
  await page.locator('#wdUserInput').fill('reader');
  await page.locator('#wdPassInput').fill('secret123');
  assert.equal(await page.locator('#wdSaveBtn').isDisabled(), false);
  await page.locator('#wdSaveBtn').tap();
  await page.waitForFunction(() => WD.sources.length === 1);
  await page.waitForFunction(() => !document.querySelector('#webdavBooksModal.is-open'));

  // Reopen via Tune menu -> List View, add second source -> closes modal
  await page.locator('#discoverTuneBtn').tap();
  await page.locator('#discoverTuneMenu #webdavManageMenuBtn').tap();
  await page.locator('#webdavBooksModal.is-open').waitFor();
  await page.locator('#wdModalListView.is-active').waitFor();
  await page.locator('#wdAddNewBtn').tap();
  await page.locator('#wdModalEditView.is-active').waitFor();

  await page.locator('#wdNameInput').fill('Alist副库');
  await page.locator('#wdUrlInput').fill(mockDavUrl + '/alist');
  await page.locator('#wdUserInput').fill('reader');
  await page.locator('#wdPassInput').fill('secret123');
  await page.locator('#wdSaveBtn').tap();
  await page.waitForFunction(() => WD.sources.length === 2);
  await page.waitForFunction(() => !document.querySelector('#webdavBooksModal.is-open'));

  // Reopen Manage modal: verify List View has no Save button, delete is trash icon, secondary confirm works
  await page.locator('#discoverTuneBtn').tap();
  await page.locator('#discoverTuneMenu #webdavManageMenuBtn').tap();
  await page.locator('#webdavBooksModal.is-open').waitFor();
  await page.locator('#wdModalListView.is-active').waitFor();
  assert.equal(await page.locator('#wdSaveBtn').isVisible(), false, 'list view must not show Save button');

  const listCheck = await page.evaluate(() => {
    const items = Array.from(document.querySelectorAll('#wdSourceList .wd-source-item'));
    const delBtn = items[0].querySelector('.wd-source-del');
    return {
      count: items.length,
      btnCount: items[0].querySelectorAll('button').length,
      delAria: delBtn?.getAttribute('aria-label'),
      hasSvg: !!delBtn?.querySelector('svg'),
    };
  });
  assert.equal(listCheck.count, 2);
  assert.equal(listCheck.btnCount, 1);
  assert.equal(listCheck.delAria, '删除');
  assert.equal(listCheck.hasSvg, true);

  // Tapping trash icon opens confirm modal; canceling preserves both sources
  await page.locator('#wdSourceList .wd-source-item').first().locator('.wd-source-del').tap();
  await page.locator('#confirmModal.is-open').waitFor();
  await page.locator('#confirmModal button', { hasText: '取消' }).tap();
  await page.waitForFunction(() => !document.querySelector('#confirmModal.is-visible'));
  assert.equal(await page.locator('#wdSourceList .wd-source-item').count(), 2);

  // Actual touchscreen input on the grip, not mouse emulation over the row.
  const touchSession = await context.newCDPSession(page);
  const grip = page.locator('#wdSourceList .wd-grip');
  const box1 = await grip.nth(0).boundingBox();
  const box2 = await grip.nth(1).boundingBox();
  const drag = (type, y) => touchSession.send('Input.dispatchTouchEvent', {
    type, touchPoints: y ? [{ x: box2.x + box2.width / 2, y }] : [],
  });
  const start = box2.y + box2.height / 2;
  await drag('touchStart', start);
  for (let step = 1; step <= 6; step++) await drag('touchMove', start + (box1.y + 3 - start) * step / 6);
  await drag('touchEnd');
  await page.waitForFunction(() => WD.sources[0]?.name === 'Alist副库' && !WD.savingOrder);

  // Tap NAS主库 to enter Edit View: must NOT auto-focus any input (no keyboard popup)
  await page.locator('#wdSourceList .wd-source-item', { hasText: 'NAS主库' }).tap();
  await page.locator('#wdModalEditView.is-active').waitFor();
  await page.waitForFunction(() => document.getElementById('wdNameInput').value === 'NAS主库');
  assert.notEqual(await page.evaluate(() => document.activeElement?.tagName), 'INPUT', 'entering edit view must not focus an input');
  assert.equal(await page.locator('#wdPassInput').inputValue(), '••••••••');
  assert.equal(await page.locator('#wdSaveBtn').isDisabled(), true, 'save must be disabled when unedited');
  await page.locator('#wdTestBtn').tap();
  await page.waitForFunction(() => document.getElementById('wdFormMsg')?.textContent?.includes('连接成功'));
  await page.locator('#wdModalEditView .ri-collapse-toggle').tap();
  await page.locator('#wdInsecureSwitch').tap();
  assert.equal(await page.locator('#wdInsecureSwitch.is-on[aria-checked=true]').count(), 1);
  assert.equal(await page.locator('#wdFormMsg').isVisible(), false);
  await page.locator('#wdInsecureSwitch').tap();
  await page.locator('#wdNameInput').fill('NAS主库2');
  assert.equal(await page.locator('#wdSaveBtn').isDisabled(), false, 'save enabled after edit');
  await page.locator('#wdNameInput').fill('NAS主库');
  assert.equal(await page.locator('#wdSaveBtn').isDisabled(), true, 'save disabled again when reverted');

  // Close modal manually via top-right X
  await page.locator('#webdavBooksModal .mini-btn[title="关闭"]').tap();
  await page.waitForFunction(() => !document.querySelector('#webdavBooksModal.is-open'));

  // Switch back to NAS主库 in Tune menu (which reflects reordered list)
  await page.locator('#discoverTuneBtn').tap();
  const selOrder = await page.locator('#discoverTuneMenu .dtune-check').allTextContents();
  assert.equal(selOrder[0].trim(), 'Alist副库');
  await page.locator('#discoverTuneMenu .dtune-check', { hasText: 'NAS主库' }).tap();
  await page.waitForFunction(() => document.getElementById('webdavList')?.textContent?.includes('SlowBook.epub'));

  // Live filter in current directory
  await page.locator('#discoverQueryInput').fill('Slow');
  await page.waitForFunction(() => {
    const txt = document.getElementById('webdavList').textContent;
    return txt.includes('SlowBook.epub') && !txt.includes('Another.epub');
  });
  await page.locator('#discoverQueryClear').tap();
  await page.waitForFunction(() => document.getElementById('webdavList').textContent.includes('Another.epub'));

  // Start downloading SlowBook.epub: inline row shows progress, top task bar stays HIDDEN while row is visible
  const slowRow = page.locator('#webdavList .bs-res-row', { hasText: 'SlowBook.epub' });
  await slowRow.locator('button', { hasText: '下载' }).tap();
  await page.waitForFunction(() => WD.activeTask && WD.activeTask.state === 'downloading');
  assert.equal(await page.locator('#webdavActiveTaskBar').isVisible(), false, 'task bar must stay hidden when book row is visible');

  // Navigate into SciFi subfolder where SlowBook is NOT visible -> top task bar MUST appear
  await page.locator('#webdavList .wd-dir-row', { hasText: 'SciFi' }).tap();
  await page.waitForFunction(() => document.getElementById('webdavList').textContent.includes('三体.epub'));
  if (await page.evaluate(() => WD.activeTask && (WD.activeTask.state === 'downloading' || WD.activeTask.state === 'importing'))) {
    assert.equal(await page.locator('#webdavActiveTaskBar').isVisible(), true, 'task bar must show when active book is not in current view');
  }

  // Wait for download + auto-import completion
  await page.waitForFunction(() => WD.activeTask && WD.activeTask.state === 'done', { timeout: 6000 });
  assert.equal(await page.locator('#webdavActiveTaskBar').isVisible(), false);

  // Return to root via breadcrumb and verify SlowBook shows 已在书架 / 待导入
  await page.locator('#webdavBreadcrumbs button', { hasText: '根目录' }).tap();
  await page.waitForFunction(() => document.getElementById('webdavList').textContent.includes('SlowBook.epub'));
  const doneTag = await page.locator('#webdavList .bs-res-row', { hasText: 'SlowBook.epub' }).locator('.zlib-done-tag').textContent();
  assert.ok(doneTag === '已在书架' || doneTag === '待导入');
});


test('WebDAV 目录切换、带引号的路径、窄屏书名和书架状态', async t => {
  const { page, tab, pull } = await openBox(t);
  const sources = [
    { id: 'a', name: '家庭共享图书馆与个人电子书收藏', revision: 'one' },
    { id: 'b', name: '备用书库', revision: 'two' },
  ];
  let current = 'a';
  let loads = 0;
  let imported = false;
  let release;
  const gate = new Promise(resolve => { release = resolve; });
  t.after(() => release());
  const name = '中国古典文学名著丛书（插图珍藏版）明清小说四大名著全套精装典藏合集 第二册.epub';
  await page.route('**/api/webdav-books/status', route => route.fulfill({
    json: { ok: true, configured: true, sources, activeId: current, task: null },
  }));
  await page.route('**/api/webdav-books/list?*', async route => {
    const query = new URL(route.request().url()).searchParams;
    const id = query.get('id');
    const path = query.get('path');
    loads++;
    if (path === '/slow') await gate;
    const items = id === 'b' ? [{ type: 'file', path: '/B.txt', name: 'B.txt', ext: 'TXT' }] : [
      { type: 'dir', name: "O'Reilly", path: "/O'Reilly" },
      { type: 'dir', name: 'slow', path: '/slow' },
      { type: 'file', name, path: '/' + name, ext: 'EPUB', pendingImport: !imported, imported },
    ];
    await route.fulfill({ json: { ok: true, sourceId: id, revision: query.get('revision'), path, items } });
  });
  await page.setViewportSize({ width: 320, height: 640 });
  await tab(2);
  await page.evaluate(() => switchSearchEngine('webdav'));
  const list = page.locator('#webdavList');
  await list.locator('.wd-book-title').waitFor();
  assert.equal(await list.locator('.wd-tail').innerText(), '第二册');
  assert.equal(await list.locator('.zlib-done-tag').innerText(), '待导入');
  await list.locator('.wd-book-title').tap();
  assert.equal(await list.locator('.wd-full').innerText(), name);
  await page.locator('#discoverTuneBtn').tap();
  const box = await page.locator('#discoverTuneMenu').boundingBox();
  assert.ok(box.x >= 0 && box.x + box.width <= 320);
  await page.locator('#discoverTuneBtn').tap();
  const requested = page.waitForRequest(req => new URL(req.url()).searchParams.get('path') === '/slow');
  await list.locator('.wd-dir-row', { hasText: 'slow' }).tap();
  await requested;
  await list.locator('.wd-dir-row', { hasText: "O'Reilly" }).tap();
  await page.waitForFunction(() => WD.currentPath === "/O'Reilly" && !WD.loading);
  release();
  await page.locator('#webdavBreadcrumbs .is-current').tap();
  await page.waitForFunction(() => !WD.loading);
  assert.equal(await page.evaluate(() => WD.currentPath), "/O'Reilly");
  await page.locator('#wdParent').tap();
  await page.waitForFunction(() => WD.currentPath === '/' && !WD.loading);
  const before = loads;
  imported = true;
  await pull();
  await page.waitForFunction(() => document.getElementById('ptrText').textContent === '刷新成功');
  assert.ok(loads > before);
  assert.equal(await list.locator('.zlib-done-tag').innerText(), '已在书架');
  await page.waitForFunction(() => !S.pullRefreshing);
  current = 'b';
  await tab(0);
  await tab(2);
  await list.locator('.wd-stem', { hasText: 'B' }).waitFor();
  assert.equal(await list.locator('.wd-dir-row').count(), 0);
  assert.equal(await page.evaluate(() => WD.items[0].sourceId), 'b');
});
