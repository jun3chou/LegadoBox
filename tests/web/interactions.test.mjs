import assert from 'node:assert/strict';
import { EventEmitter, once } from 'node:events';
import { after, before, test } from 'node:test';
import { chromium } from 'playwright';

const origin = process.env.BOX_TEST_URL;
assert.match(origin, /^http:\/\/127\.0\.0\.1:\d+$/, 'Run via npm test with the temporary Go server');
let browser;
before(async () => { browser = await chromium.launch(); });
after(async () => { await browser?.close(); });

async function openBox(t, { companion = true, deviceScaleFactor = 1, legacy = false } = {}) {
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
    if (legacy && path === '/assets/styles.css') {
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

test('设置弹窗统一贴底，短内容紧凑，长内容独立滚动，二次确认不影响其他页面', async t => {
  const { page, tab } = await openBox(t);
  await page.emulateMedia({ reducedMotion: 'reduce' });
  await tab(3);
  await page.locator('#mgmtTabSeg button').nth(2).tap();
  for (const [width, height] of [[320, 580], [390, 844], [812, 375], [1024, 900]]) {
    await page.setViewportSize({ width, height });
    const results = await page.evaluate(async () => {
      const frame = () => new Promise(requestAnimationFrame);
      const dialogs = ['fontsModal','dictModal','phoneCacheModal','legadoStorageModal','webdavModal',
        'exchangeModal','androidBooksModal','readingImportModal','pairPinModal','batchUpdateModal',
        'releaseModal','cloudLibrary','qrModal'];
      const failures = [];
      for (const id of dialogs) {
        openModal(id);
        await frame();
        const card = document.querySelector('#' + id + ' .modal-card');
        const rect = card.getBoundingClientRect();
        if (Math.abs(rect.bottom - visualViewport.height) > 1 || rect.height > visualViewport.height * .92 + 1 ||
            rect.width > 541 || card.scrollWidth > card.clientWidth + 1 || getComputedStyle(card).borderBottomLeftRadius !== '0px')
          failures.push([id, rect.bottom, rect.height, rect.width, card.scrollWidth]);
        closeModal(id);
      }
      return failures;
    });
    assert.deepEqual(results, [], width + 'px');
  }
  await page.setViewportSize({ width: 390, height: 800 });
  await page.evaluate(() => {
    openModal('fontsModal');
    openConfirm('删除字体', '确定删除？', '删除', true);
  });
  const confirm = page.locator('#confirmModal .modal-card');
  assert.equal(await page.locator('#confirmModal.settings-sheet').count(), 0);
  const short = await confirm.boundingBox();
  assert.ok(short.height < 250);
  assert.ok(short.y + short.height < 800 - 10 && short.x >= 11 && short.width <= 368);
  assert.equal(await confirm.evaluate(el => getComputedStyle(el).borderBottomLeftRadius), '26px');
  await page.evaluate(() => document.getElementById('confirmDesc').textContent = '长说明'.repeat(400));
  const full = await confirm.boundingBox();
  assert.ok(full.height <= 800 * .86 + 1 && full.y + full.height < 800 - 10);
  const ok = page.locator('#confirmOkBtn'), before = await ok.boundingBox();
  assert.ok(await page.locator('#confirmDesc').evaluate(el => { el.scrollTop = 80; return el.scrollTop > 0; }));
  assert.deepEqual(await ok.boundingBox(), before);
  await page.setViewportSize({ width: 1024, height: 800 });
  await page.evaluate(() => { closeModal('confirmModal'); closeModal('fontsModal'); switchTab(1); openConfirm('书架','确认','确定',false); });
  assert.equal(await page.locator('#confirmModal.settings-sheet').count(), 0);
  const standard = await confirm.boundingBox();
  assert.ok(Math.abs(standard.y + standard.height / 2 - 400) < 2);
});

test('生成报告和找书弹窗随内容贴底，长图预览与书籍详情独立滚动', async t => {
  const { page, tab } = await openBox(t);
  await page.emulateMedia({ reducedMotion: 'reduce' });
  await tab(2);
  for (const [width, height] of [[320, 568], [390, 880], [812, 375], [1024, 900]]) {
    await page.setViewportSize({width, height});
    const problems = await page.evaluate(async () => {
      const bad = [];
      for (const id of ['reportModal', 'bookLinkModal', 'sourcesManageModal', 'srcTextModal', 'bookSearchDetailModal',
        'zlibModal', 'zlibDownloadedModal', 'zlibDetailModal', 'webdavBooksModal', 'kmoeModal', 'kmoeComicModal',
        'kmoeWarnModal', 'kmoeCoverModal', 'kmoeFollowedModal']) {
        openModal(id);
        await new Promise(requestAnimationFrame);
        const card = document.querySelector('#' + id + ' .modal-card');
        const rect = card.getBoundingClientRect();
        if (Math.abs(rect.bottom - visualViewport.height) > 1 || rect.height > visualViewport.height * .92 + 1 ||
            card.scrollWidth > card.clientWidth + 1 || rect.width > 541) bad.push([id, rect.bottom, rect.width, card.scrollWidth]);
        if (id === 'zlibDetailModal' && innerHeight > 800 && rect.height > 450) bad.push(['fixed height', rect.height]);
        closeModal(id);
      }
      return bad;
    });
    assert.deepEqual(problems, [], width + 'px');
  }
  await page.setViewportSize({ width: 320, height: 568 });
  await page.evaluate(() => {
    document.getElementById('reportCanvas').height = 5000;
    document.getElementById('bsDetailLast').textContent = '新章节'.repeat(120);
  });
  for (const [id, body, action] of [['reportModal', '.report-preview-wrap', '#reportSaveBtn'],
    ['bookSearchDetailModal', '.bs-detail-scroll', '#bsDetailAddBtn']]) {
    await page.evaluate(id => openModal(id), id);
    const button = page.locator(action);
    const before = await button.boundingBox();
    assert.ok(before.y + before.height <= 568);
    assert.ok(await page.locator('#' + id + ' ' + body).evaluate(el => { el.scrollTop = 50; return el.scrollTop > 0; }));
    assert.deepEqual(await button.boundingBox(), before);
    await page.evaluate(id => closeModal(id), id);
  }
  await page.evaluate(() => {
    BS.results = ['甲', '乙'].map(name => ({ name, source: '书源', bookUrl: name, lastChapter: '新章节'.repeat(120) }));
    for (const item of BS.results) BS.detailCache[bsBookKey(item)] = item;
    return openBookSearchDetail(0);
  });
  const detail = page.locator('#bookSearchDetailModal .bs-detail-scroll');
  assert.ok(await detail.evaluate(el => { el.scrollTop = 120; return el.scrollTop > 0; }));
  await page.locator('#bookSearchDetailModal [title="关闭"]').tap();
  await detail.waitFor({state: 'hidden'});
  await page.evaluate(() => openBookSearchDetail(1));
  assert.equal(await page.locator('#bsDetailName').textContent(), '乙');
  assert.equal(await detail.evaluate(el => el.scrollTop), 0);
});

test('设置底板适配软键盘可视区域，收起后恢复；内容变化动画和关闭清理', async t => {
  const { page, tab } = await openBox(t);
  await page.setViewportSize({ width: 390, height: 750 });
  await tab(3);
  await page.locator('#mgmtTabSeg button').nth(2).tap();
  await page.locator('#webdavSettingRow').tap();
  const card = page.locator('#webdavModal .modal-card');
  await page.waitForFunction(() => document.querySelector('#webdavModal.is-open .modal-card')?.getAnimations().length === 0);
  await page.locator('#davCfgPass').focus();
  await page.evaluate(() => {
    Object.defineProperties(visualViewport, { height: {value: 320, configurable: true}, offsetTop: {value: 40, configurable: true} });
    visualViewport.dispatchEvent(new Event('resize'));
  });
  await page.waitForFunction(() => {
    const field = document.querySelector('#davCfgPass').getBoundingClientRect();
    const body = document.querySelector('#webdavModal .settings-modal-body').getBoundingClientRect();
    return field.top >= body.top - 1 && field.bottom <= body.bottom + 1;
  });
  const small = await card.boundingBox();
  assert.ok(Math.abs(small.y + small.height - 360) < 1 && small.height <= 295);
  const save = await page.locator('#davCfgSaveAllBtn').boundingBox();
  assert.ok(save.y + save.height <= 360);
  await page.evaluate(() => {
    delete visualViewport.height;
    delete visualViewport.offsetTop;
    visualViewport.dispatchEvent(new Event('resize'));
  });
  assert.ok((await card.boundingBox()).height > small.height);
  await page.evaluate(() => { closeModal('webdavModal'); openModal('pairPinModal'); });
  const panel = page.locator('#pairPinModal .modal-card');
  await page.waitForFunction(() => document.querySelector('#pairPinModal.is-open .modal-card')?.getAnimations().length === 0);
  const shortH = (await panel.boundingBox()).height;
  assert.ok(shortH < 320);
  await page.evaluate(() => {
    const p = document.createElement('div');
    p.id = 'testGrowProbe';
    p.style.height = '180px';
    document.querySelector('#pairPinModal .modal-card').appendChild(p);
  });
  await page.waitForFunction(() => document.querySelector('#pairPinModal .modal-card').getAnimations().some(a =>
    a.effect.getKeyframes().some(k => k.height)));
  await page.evaluate(() => { document.getElementById('testGrowProbe')?.remove(); closeModal('pairPinModal'); });
  await panel.waitFor({state:'hidden'});
  assert.equal(await page.locator('.settings-sheet').count(), 0);
});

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
    ['分组与书源', 'false'], ['书签、划线与笔记', 'true']
  ]);
  await modal.getByRole('switch', { name: '分组与书源' }).tap();
  await modal.locator('#davCfgSaveAllBtn').tap();
  await modal.waitFor({ state: 'hidden' });
  assert.deepEqual(saved, {
    url: config.url, username: config.username, password: '', keepPassword: true,
    autoSync: false, allowHttp: false, syncContent: { library: true, shelfData: true, annotations: true }
  });
});

test('四个主页面和设备子页可以通过触摸切换和下拉刷新', async t => {
  const { page, tab, refresh, state } = await openBox(t);
  assert.deepEqual(await page.locator('#navBar button > span:not(.nav-dot)').allTextContents(),
    ['概览', '书架', '找书', '设备']);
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

test('壁纸、文件和设置沿用书架子页的方向和时长，折返、离开与减少动态效果不残留', async t => {
  const {page, tab} = await openBox(t);
  await tab(3);
  await page.waitForFunction(() => !finishTabMotion);
  await page.emulateMedia({reducedMotion:'no-preference'});
  const views = await page.evaluate(() => {
    const buttons = document.querySelectorAll('#mgmtTabSeg button');
    const panes = [...document.querySelectorAll('.mgmt-pane')];
    return [1,2,0,2,1].map(i => {
      buttons[i].click();
      const animations = panes.flatMap(pane => pane.getAnimations());
      const effect = animations[0].effect;
      return [animations.length, effect.target === panes[i], effect.getTiming().duration,
        effect.getKeyframes()[0].transform, getComputedStyle(panes[i]).animationName,
        getComputedStyle(document.getElementById('mgmtTabInd')).transitionDuration,
        document.documentElement.classList.contains('fm-viewport-lock')];
    });
  });
  for (const [i, view] of views.entries()) {
    assert.deepEqual(view, [1,true,240,[2,4].includes(i) ? 'translateX(-12px)' : 'translateX(12px)',
      'none','0.24s',[0,4].includes(i)]);
  }
  await page.evaluate(() => switchTab(1));
  const motions = () => page.locator('.mgmt-pane').evaluateAll(xs => xs.flatMap(x => x.getAnimations()).length);
  assert.equal(await motions(), 0);
  await page.emulateMedia({reducedMotion:'reduce'});
  await tab(3);
  await page.locator('#mgmtTabSeg button').last().tap();
  assert.equal(await motions(), 0);
  assert.equal(await page.locator('#mgmtTabInd').evaluate(el => el.getAnimations().length), 0);
  assert.ok(await page.locator('#mgmtPane_settings').isVisible());
});

test('短时折返复用阅读和书架，过期才重取，数据未变保留卡片和封面', async t => {
  const { page, tab, state } = await openBox(t);
  await page.waitForFunction(() => S.readingStats && !_statsReqLock);
  const now = Date.now();
  await page.clock.setFixedTime(now);
  await tab(1);
  await page.waitForFunction(() => S.shelf.length && !S.shelfLoading && !inboxData.pending);
  const first = await page.locator('#shelfGrid .book-card').first().elementHandle();
  const calls = () => state.calls.filter(path => ['/api/reading-stats', '/api/books', '/api/shelf'].includes(path)).sort();
  state.calls.length = 0;
  await page.clock.setFixedTime(now + 20000);
  await tab(0);
  await tab(1);
  await page.waitForFunction(() => !finishTabMotion);
  assert.deepEqual(calls(), []);
  await page.clock.setFixedTime(now + 31000);
  await tab(0);
  await tab(1);
  await page.waitForFunction(() => !finishTabMotion && !S.shelfLoading && !inboxData.pending && !_statsReqLock);
  assert.deepEqual(calls(), ['/api/books', '/api/reading-stats', '/api/shelf']);
  assert.ok(await first.evaluate(el => el.isConnected));
  await tab(0);
  await page.evaluate(() => openFinishedInShelf());
  await page.locator('#shelfGrid .empty').waitFor();
  await tab(0);
  await page.evaluate(() => openBookInShelfById('b1'));
  await page.locator('#shelfDetail.is-open').waitFor();
  assert.equal(await page.evaluate(() => S.shelfSelectedId), 'b1');
  assert.equal(calls().length, 3);
});

test('收件箱未响应时书架可用，折返不重复请求，失败后只重试收件箱', async t => {
  const { page, tab, state } = await openBox(t);
  let pending;
  let count = 0;
  await page.route('**/api/books?target=legado', route => {
    count++;
    if (count === 1) { pending = route; return; }
    return route.fulfill({json: {ok:true, items:[{name:'书箱.epub', size:120}]}});
  });
  await tab(1);
  await page.locator('#shelfGrid [data-book-id="b1"]').waitFor();
  assert.equal(await page.evaluate(() => S.shelfLoading), false);
  await tab(0);
  await tab(1);
  await page.waitForFunction(() => !finishTabMotion);
  assert.equal(count, 1);
  await pending.fulfill({status:503, json:{ok:false}});
  await page.waitForFunction(() => !inboxData.pending);
  await tab(0);
  await tab(1);
  await page.locator('#inboxCard').waitFor();
  assert.equal(count, 2);
  assert.equal(state.calls.filter(path => path === '/api/shelf').length, 1);
});

test('收件箱先到可见，强制刷新覆盖旧书架请求，状态变更使书架缓存失效', async t => {
  const { page, tab } = await openBox(t);
  // The request event can precede the route callback. Wait for the actual
  // intercepted route before fulfilling it, including on a slow runner.
  const routes = new EventEmitter();
  await page.route('**/api/shelf', route => { routes.emit('shelf', route); });
  async function interceptShelf(trigger) {
    const next = once(routes, 'shelf', { signal: AbortSignal.timeout(8000) });
    const [[route]] = await Promise.all([next, trigger()]);
    return route;
  }
  await page.route('**/api/books?target=legado', route =>
    route.fulfill({json:{ok:true,items:[{name:'先到.epub',size:42}]}}));
  const initial = await interceptShelf(() => tab(1));
  await page.locator('#inboxCard').waitFor();
  assert.ok(await page.evaluate(() => S.shelfLoading));
  const respond = (route, name) => route.fulfill({json:{ok:true,items:[{id:'b',name}]}});
  const refresh = await interceptShelf(() => page.evaluate(() => {
    window.oldRead = shelfData.pending;
    window.newRead = loadBooks();
  }));
  await page.waitForFunction(() => !inboxData.pending);
  await respond(refresh, '新书');
  assert.ok(await page.evaluate(() => window.newRead));
  await respond(initial, '旧书');
  assert.equal(await page.evaluate(() => window.oldRead), false);
  assert.equal(await page.locator('#shelfGrid .book-title').innerText(), '新书');
  await tab(0);
  await page.evaluate(() => applyStatusData({...S.status, shelfCount: S.status.shelfCount + 1}, false));
  const sync = await interceptShelf(() => tab(1));
  await respond(sync, '同步后');
  await page.waitForFunction(() => !S.shelfLoading);
  assert.equal(await page.locator('#shelfGrid .book-title').innerText(), '同步后');

  const beforeEdit = await interceptShelf(() => page.evaluate(() => {
    window.beforeEdit = loadBooks();
    apply040ShelfPayload({items:[{id:'b',name:'编辑后'}], groups:[]});
    renderShelf();
  }));
  await respond(beforeEdit, '旧内容');
  assert.equal(await page.evaluate(() => window.beforeEdit), false);
  assert.equal(await page.locator('#shelfGrid .book-title').innerText(), '编辑后');
});

test('导航只点亮并播放当前图标，支持连点、刷新和减少动态效果', async t => {
  const { page, ready, tab } = await openBox(t);
  await page.setViewportSize({ width: 320, height: 640 });
  await page.emulateMedia({ reducedMotion: 'no-preference' });
  await page.waitForFunction(() => !document.documentElement.classList.contains('is-booting'));
  const bar = page.locator('#navBar');
  const active = bar.locator('button[aria-current="page"]');
  const currentParts = await bar.evaluate(el => {
    const buttons = el.querySelectorAll('button');
    return [0, 1, 2, 3].map(i => {
      buttons[i].click();
      return el.getAnimations({subtree:true})
        .filter(a => a.effect.target.closest('svg') && !a.transitionProperty)
        .map(a => a.effect.target.getAttribute('class')).sort();
    });
  });
  assert.deepEqual(currentParts, [
    ['nav-needle'], ['nav-lean', 'nav-spine', 'nav-spine'], ['nav-lens'], ['nav-line']
  ]);
  await page.locator('#view3.is-active').waitFor();
  assert.equal(await active.innerText(), '设备');
  await page.reload();
  await ready();
  assert.equal(await active.innerText(), '设备');
  await page.emulateMedia({ reducedMotion: 'reduce', colorScheme: 'dark' });
  await tab(1);
  assert.equal(await active.innerText(), '书架');
  assert.equal(await bar.evaluate(el => el.getAnimations({subtree:true}).length), 0);
  assert.equal(await bar.locator('.nav-color:visible').count(), 0);
  assert.equal(await bar.locator('.nav-outline:visible').count(), 4);
  assert.notEqual(await active.evaluate(el => getComputedStyle(el).backgroundColor), 'rgba(0, 0, 0, 0)');
  assert.equal(await bar.locator('.nav-indicator').count(), 0);
});

test('主页面按方向同步轻移，快速折返只保留最后一页', async t => {
  const { page, tab } = await openBox(t);
  await page.emulateMedia({ reducedMotion: 'no-preference' });
  await page.waitForFunction(() => !document.documentElement.classList.contains('is-booting'));
  const views = page.locator('.views');
  const changes = await views.evaluate(root => {
    const buttons = document.querySelectorAll('#navBar button');
    return [2, 1, 2].map(idx => {
      buttons[idx].click();
      const from = root.querySelector('.view.is-leaving');
      const to = root.querySelector('.view.is-active');
      const exit = from.getAnimations()[0].effect;
      const enter = to.getAnimations()[0].effect;
      return [from.id, to.id, from.inert, to.inert, root.querySelectorAll('.view.is-visible').length,
        exit.getTiming().duration, enter.getTiming().duration,
        exit.getKeyframes().at(-1).transform, enter.getKeyframes()[0].transform];
    });
  });
  assert.deepEqual(changes, [
    ['view0', 'view2', true, false, 2, 290, 290, 'translateX(-20px)', 'translateX(20px)'],
    ['view2', 'view1', true, false, 2, 290, 290, 'translateX(20px)', 'translateX(-20px)'],
    ['view1', 'view2', true, false, 2, 290, 290, 'translateX(-20px)', 'translateX(20px)']
  ]);
  await views.locator('.is-leaving').waitFor({ state: 'detached' });
  assert.equal(await views.locator('.view.is-visible').getAttribute('id'), 'view2');
  assert.equal(await views.locator('.view[inert]').count(), 0);
  assert.equal(new URL(page.url()).hash, '#sources');
  await page.emulateMedia({ reducedMotion: 'reduce' });
  await tab(0);
  assert.equal(await views.locator('.view.is-visible').getAttribute('id'), 'view0');
  assert.equal(await views.locator('#view0').evaluate(v => v.getAnimations().length), 0);
});

test('顶栏随常驻和倒计时显示电量，窄屏无遮挡，离线或未知时隐藏', async t => {
  const { page, state } = await openBox(t);
  const battery = page.locator('#connBtn #topBattery');
  const set = (batteryLevel, mode = 'daemon') => page.evaluate(({batteryLevel, mode}) =>
    applyStatusData({...S.status, batteryLevel, mode, idleRemainingSec:900}, true), {batteryLevel, mode});
  await set(100);
  for (const width of [320, 351, 390, 420]) {
    await page.setViewportSize({width, height:740});
    assert.equal(await battery.innerText(), '100%');
    assert.equal(await page.locator('#connText').innerText(), '常驻');
    assert.ok(await page.evaluate(() => {
      const text = document.querySelector('#connText');
      return text.scrollWidth <= text.clientWidth &&
        document.querySelector('.brand-title').getBoundingClientRect().right <=
        document.querySelector('.top-actions').getBoundingClientRect().left;
    }), 'width ' + width);
  }
  await set(0, 'manual');
  assert.equal(await battery.innerText(), '0%');
  assert.equal(await page.locator('#connText').innerText(), '15m');
  await set(-1);
  assert.ok(await battery.isHidden());
  await set(57);
  await page.evaluate(() => markStatusOffline());
  assert.ok(await battery.isHidden());
  assert.ok(!state.calls.includes('/api/battery/history'));
});

test('顶栏合胶囊保留截图与快捷控制，主题切换移入服务菜单', async t => {
  const { page } = await openBox(t);
  await page.setViewportSize({ width: 320, height: 740 });
  assert.equal(await page.locator('#themeBtn').count(), 0);
  const buttons = page.locator('.top-pill-group > .icon-btn');
  assert.equal(await buttons.count(), 2);
  assert.ok(await buttons.evaluateAll(nodes => nodes.every(btn => {
    const icon = btn.querySelector('svg');
    return getComputedStyle(icon).stroke === getComputedStyle(btn).color &&
      btn.offsetWidth === btn.offsetHeight && btn.offsetWidth >= 32;
  })));

  // Open service menu and test theme segmented control.
  await page.locator('#connBtn').tap();
  assert.ok(await page.locator('#serviceMenu').evaluate(el => el.classList.contains('is-open')));
  const themeSeg = page.locator('#menuThemeSeg button[data-theme-pref]');
  assert.equal(await themeSeg.count(), 3);
  for (const pref of ['light', 'dark', 'auto']) {
    await page.locator(`#menuThemeSeg button[data-theme-pref="${pref}"]`).tap();
    await page.waitForFunction(p => localStorage.getItem('kd_theme') === p &&
      document.querySelector(`#menuThemeSeg button[data-theme-pref="${p}"]`)?.getAttribute('aria-pressed') === 'true', pref);
    if (pref === 'light' || pref === 'dark') {
      await page.waitForFunction(p => document.documentElement.getAttribute('data-theme') === p, pref);
    }
    await page.waitForFunction(() => !document.documentElement.classList.contains('is-theme-transitioning'));
  }
  await page.locator('#menuThemeSeg button[data-theme-pref="light"]').tap();
  await page.waitForFunction(() => document.documentElement.getAttribute('data-theme') === 'light' &&
    !document.documentElement.classList.contains('is-theme-transitioning'));
  await page.locator('#connBtn').tap();
  assert.equal(await page.locator('#serviceMenu').evaluate(el => el.classList.contains('is-open')), false);
  // Regression: touch tap must not leave #connBtn stuck with gray hover surface.
  await page.waitForTimeout(260);
  assert.equal(await page.locator('#connBtn').evaluate(el => getComputedStyle(el).backgroundColor), 'rgb(255, 255, 255)');

  await page.locator('#topDeviceCtrlBtn').tap();
  assert.ok(await page.locator('#deviceCtrlMenu').evaluate(el => el.classList.contains('is-open')));
  await page.locator('#topDeviceCtrlBtn').tap();
  assert.equal(await page.locator('#deviceCtrlMenu').evaluate(el => el.classList.contains('is-open')), false);
  await page.waitForTimeout(260);
  assert.equal(await page.locator('#topDeviceCtrlBtn').evaluate(el => getComputedStyle(el).backgroundColor), 'rgba(0, 0, 0, 0)');

  await page.route('**/api/screenshot?*', route => route.fulfill({
    contentType: 'image/svg+xml', body: '<svg xmlns="http://www.w3.org/2000/svg" width="100" height="120"/>',
  }));
  await page.locator('#topScreenshotBtn').tap();
  await page.locator('#screenshotImg').waitFor();
  assert.ok(await page.locator('#screenshotModal').isVisible());
});

test('阅读首页与设备摘要分开，仅点耗电趋势时加载历史', async t => {
  const { page, tab, state } = await openBox(t);
  assert.equal(await page.locator('#view0 #readingHubCard #heroLegadoOpenBtn').count(), 1);
  assert.ok(await page.locator('#view0 #readingStatsCard').isVisible());
  assert.equal(await page.locator('#view0 .device-card').count(), 0);
  assert.equal(state.calls.includes('/api/wallpapers'), false);
  await tab(3);
  assert.deepEqual(await page.locator('#mgmtTabSeg button').allTextContents(), ['壁纸', '文件', '设置']);
  const summary = page.locator('#view3 #deviceCard summary');
  assert.ok(await summary.isVisible());
  assert.equal(await page.locator('#metricBatCard').isVisible(), false);
  await summary.tap();
  await page.locator('#metricBatCard').waitFor();
  assert.equal(await summary.locator('.device-more').innerText(), '收起');
  assert.equal(await summary.locator('#summaryStorage').isVisible(), false);
  assert.deepEqual(await page.locator('#deviceCard .dev-metric-title').allTextContents(), ['电量', '可用存储', '内存占用']);
  assert.equal(await page.locator('#deviceCard #metricWifiCard, #deviceCard #mIp').count(), 0);
  const [battery, storage, memory] = await page.locator('#deviceCard .dev-metrics > *').evaluateAll(
    rows => rows.map(row => ({ left: row.offsetLeft, top: row.offsetTop })));
  assert.ok(battery.top === storage.top && battery.left < storage.left && memory.top > storage.top);
  await page.evaluate(() => applyStatusData({
    ...S.status, totalBytes: 16 * 1024 ** 3, freeBytes: 9 * 1024 ** 3,
    memTotalBytes: 512 * 1024 ** 2, memAvailBytes: 280 * 1024 ** 2,
  }, true));
  assert.equal(await page.locator('#barDisk').evaluate(el => el.style.width), '56.25%');
  assert.equal(await page.locator('#mDiskUsed').innerText(), '已用 7.0 GB / 16.0 GB');
  assert.equal(await page.locator('#mMem').innerText(), '45%');
  assert.equal(await page.locator('#mMemTotal').innerText(), '232 MB / 512 MB');
  assert.equal(state.calls.includes('/api/battery/history'), false);
  await Promise.all([
    page.waitForRequest(r => new URL(r.url()).pathname === '/api/battery/history'),
    page.locator('#metricBatCard').tap(),
  ]);
  await page.locator('#batteryTrendModal.is-open .mini-btn').tap();
  await page.locator('#metricStoreCard').tap();
  await page.locator('#mgmtPane_files.is-active').waitFor();
  assert.equal(await page.locator('#deviceCard').evaluate(el => el.open), false);
  await page.setViewportSize({ width: 640, height: 360 });
  assert.ok(await page.locator('#mgmtPane_files .fm-list').evaluate(el => el.clientHeight >= 80));
});

test('网页端和 LegadoBox 手机版均隐藏 Android 书架互通，其他同步和导入设置可见', async t => {
  for (const companion of [false, true]) {
    const { page, tab } = await openBox(t, { companion });
    await tab(3);
    await page.locator('#mgmtTabSeg button', { hasText: '设置' }).tap();
    await page.locator('#webdavSettingRow').waitFor();
    assert.equal(await page.isVisible('#readingImportSettingRow'), true);
    assert.equal(await page.isVisible('#exchangeSettingRow'), false);
    assert.equal(await page.isVisible('#exchangeModal'), false);
  }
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

test('同步书籍在最近在读、书架、详情和筛选中统一显示为云端', async t => {
  const { page, tab } = await openBox(t);
  await tab(1);
  await page.waitForFunction(() => !S.shelfLoading && S.shelf.length === 2 && !finishTabMotion);
  await page.evaluate(() => {
    S.shelf = [
      { id:'lan', name:'同步书', isLocal:true, cloudOnly:true, finished:true },
      { id:'local', name:'本地书', isLocal:true, remoteFile:'file.epub' },
      { id:'online', name:'在线书', isLocal:false, author:'作者' },
    ];
    renderShelf();
    renderRecentBook(S.shelf[0]);
  });
  assert.equal(await page.locator('#recentAuthor').textContent(), '云端书籍');
  const cards = page.locator('#shelfGrid > [data-book-id]');
  const sync = page.locator('#shelfGrid > [data-book-id="lan"]');
  assert.equal(await sync.locator('.book-cover .is-cloud').count(), 0);
  assert.equal(await sync.locator('.book-author strong').count(), 0);
  assert.doesNotMatch(await sync.locator('.book-author').innerText(), /已读完/);
  const mark = sync.locator('.book-cover .finished-mark');
  assert.equal(await mark.innerText(), '已读完');
  const corner = await mark.boundingBox();
  const cover = await sync.locator('.book-cover').boundingBox();
  assert.ok(Math.abs(cover.x + cover.width - corner.x - corner.width) < 1);
  assert.equal(corner.y, cover.y);
  const angle = await mark.locator('span').evaluate(el => {
    const m = new DOMMatrix(getComputedStyle(el).transform);
    return Math.atan2(m.b, m.a) * 180 / Math.PI;
  });
  assert.ok(Math.abs(angle - 45) < 0.1);
  assert.equal(await cards.locator('.finished-mark').count(), 1);
  assert.equal(await sync.locator('.book-author span').innerText(), '云端书籍');
  await sync.tap();
  assert.equal(await page.locator('#shelfDetail.is-open .detail-meta').innerText(), '云端');
  await page.locator('#shelfDetailClose').tap();
  await page.waitForFunction(() => !shelfHistoryClosing);
  for (const [label, id] of [['本地','local'], ['云端','lan'], ['在线','online'], ['已读完','lan']]) {
    await page.locator('#shelfTypeBtn').tap();
    await page.locator('#shelfTypeMenu button', { hasText: label }).tap();
    assert.deepEqual(await cards.evaluateAll(els => els.map(el => el.dataset.bookId)), [id]);
  }
});

test('书籍和笔记等高，横向切换可中断，减少动态效果时直接显示', async t => {
  const {page, tab, state} = await openBox(t);
  await tab(1);
  await page.waitForFunction(() => !finishTabMotion && S.shelf.length);
  await page.emulateMedia({reducedMotion:'no-preference'});
  for (const width of [320, 390, 420]) {
    await page.setViewportSize({width,height:780});
    const views = await page.evaluate(() => {
      const buttons = document.querySelectorAll('#shelfModeSeg button');
      const rect = el => {
        const r = el.getBoundingClientRect();
        return [r.y, r.height];
      };
      return [1,0,1,0].map(i => {
        buttons[i].click();
        const pane = document.getElementById(buttons[i].getAttribute('aria-controls'));
        const action = document.getElementById(i ? 'notesExportBtn' : 'shelfUploadBtn');
        const effect = pane.getAnimations()[0].effect;
        return {
          header:[...buttons,action].map(rect), content:pane.getBoundingClientRect().y,
          active:buttons[i].getAttribute('aria-pressed'), duration:effect.getTiming().duration,
          start:effect.getKeyframes()[0].transform,
          old:document.getElementById(buttons[1-i].getAttribute('aria-controls')).getAnimations().length
        };
      });
    });
    for (const [i, view] of views.entries()) {
      assert.ok(view.header.every(([y,h]) => y === views[0].header[0][0] && h === 36));
      assert.equal(view.content, views[0].content);
      assert.equal(view.active, 'true');
      assert.equal(view.duration, 240);
      assert.equal(view.start, i % 2 ? 'translateX(-12px)' : 'translateX(12px)');
      assert.equal(view.old, 0);
    }
  }
  await page.emulateMedia({reducedMotion:'reduce'});
  await page.locator('#shelfModeSeg button').last().tap();
  await page.waitForFunction(() => S.notesHub);
  assert.equal(await page.locator('#shelfNotesPane').evaluate(el => el.getAnimations().length), 0);
  assert.equal(state.calls.filter(p => p === '/api/annotations').length, 1);
  assert.ok(await page.locator('#notesHubList .empty').isVisible());
  assert.equal(await page.locator('#notesExportBtn').getAttribute('href'), null);
});

test('全部、笔记、划线收拢进全部按钮菜单并联动筛选与标签回显', async t => {
  const {page, tab, state} = await openBox(t);
  await tab(1);
  await page.locator('#shelfModeSeg button').last().tap();
  await page.waitForFunction(() => S.notesHub);
  assert.equal(await page.locator('#notesBook').isVisible(), true);
  assert.equal(await page.locator('#notesKindSeg').isVisible(), false);
  await page.emulateMedia({reducedMotion:'no-preference'});
  await page.locator('#notesBookBtn').tap();
  assert.equal(await page.locator('#notesBookBtn').getAttribute('aria-expanded'), 'true');
  assert.equal(await page.locator('#notesKindSeg').isVisible(), true);
  await page.locator('#notesKindSeg button[data-kind="note"]').tap();
  const fadeCheck = await page.locator('#notesHubList').evaluate(() => {
    const anims = document.getElementById('notesHubList').getAnimations();
    if (!anims.length) return { ok: true, hasTx: false };
    const kfs = anims[0].effect.getKeyframes();
    return { ok: true, hasTx: kfs.some(k => typeof k.transform === 'string' && k.transform.includes('translateX')) };
  });
  assert.equal(fadeCheck.hasTx, false);
  assert.equal(await page.locator('#notesBookBtn').getAttribute('aria-expanded'), 'false');
  assert.equal(await page.locator('#notesBookLabel').textContent(), '笔记');
  assert.equal(await page.locator('#notesBookBtn').evaluate(el => document.activeElement === el), false);
  await page.locator('#notesBookBtn').tap();
  assert.equal(await page.locator('#notesKindSeg button[data-kind="note"]').getAttribute('aria-pressed'), 'true');
  await page.locator('#notesKindSeg button[data-kind="highlight"]').tap();
  assert.equal(await page.locator('#notesBookLabel').textContent(), '划线');
  await page.emulateMedia({reducedMotion:'reduce'});
  await page.locator('#notesBookBtn').tap();
  await page.locator('#notesKindSeg button[data-kind="all"]').tap();
  assert.equal(await page.locator('#notesBookLabel').textContent(), '全部');
  assert.equal(await page.locator('#notesHubList').evaluate(el => el.getAnimations().length), 0);
  assert.equal(state.calls.filter(p => p === '/api/annotations').length, 1);
});

test('笔记按书籍、类型和正文组合筛选，保留分页、导出与回书架定位', async t => {
  const {page, tab} = await openBox(t);
  const books = [
    {bookId:'b1',bookName:'江南游记',notes:6,highlights:5},
    {bookId:'b2',bookName:'书名'.repeat(80),notes:0,highlights:1}
  ];
  const items = Array.from({length:12}, (_,i) => ({
    ...books[Number(i===11)], chapterTitle:'第一章', kind:i%2?'highlight':'note',
    quote:i===11?'很长的摘录'.repeat(30):'江南'+i, note:i%2?'':'想法 <test> '+i
  }));
  let calls = 0;
  await page.route('**/api/annotations', route => {
    calls++;
    return route.fulfill({json:{ok:true,books,items}});
  });
  await page.setViewportSize({width:320,height:740});
  await page.emulateMedia({colorScheme:'dark', reducedMotion:'reduce'});
  await tab(1);
  const modes = page.locator('#shelfModeSeg button');
  await modes.last().tap();
  const cards = page.locator('.notes-hub-card');
  await cards.first().waitFor();
  assert.equal(await cards.count(),10);
  assert.equal(await cards.first().locator('.notes-hub-note span').innerText(),'想法 <test> 0');
  await page.locator('#notesNextBtn').evaluate(btn => btn.click());
  assert.equal(await cards.count(),2);
  assert.ok(await page.locator('#shelfNotesPane').evaluate(el => el.scrollWidth <= el.clientWidth));
  await page.locator('#notesBookBtn').tap();
  await page.locator('#notesBookMenu .csel-opt').nth(1).tap();
  assert.equal(await page.locator('#notesPageInfo').textContent(),'1 / 2');
  assert.equal(await page.locator('#notesExportBtn').getAttribute('href'),'/api/annotations?format=md&ids=b1');
  await page.locator('#notesBookBtn').tap();
  await page.locator('#notesKindSeg button[data-kind="note"]').tap();
  assert.equal(await page.locator('#notesBookLabel').textContent(),'江南游记·笔记');
  assert.equal(await cards.count(),6);
  await page.locator('#notesSearch').fill('江南2');
  assert.equal(await cards.count(),1);
  assert.deepEqual(await page.locator('#notesKindSeg span').allTextContents(),['1','1','0']);
  const first = await cards.first().elementHandle();
  await modes.first().tap();
  await modes.last().tap();
  assert.equal(calls,1);
  assert.ok(await first.evaluate(el => el.isConnected));
  await page.locator('#notesSearchClear').tap();
  assert.equal(await cards.count(),6);
  await page.emulateMedia({reducedMotion:'no-preference'});
  const original = await page.locator('#shelfGrid [data-book-id="b1"]').elementHandle();
  const paneMotions = await cards.first().locator('.notes-hub-book-btn').evaluate(el => {
    el.click();
    return document.getElementById('shelfBooksPane').getAnimations().length;
  });
  assert.equal(paneMotions, 0);
  assert.ok(await original.evaluate(el => el.isConnected));
  await page.locator('#shelfDetail.is-open').waitFor();
  assert.equal(await page.evaluate(() => S.shelfSelectedId),'b1');
});

test('单条书摘制卡支持4套风格切换、开关与安卓桥接保存/分享', async t => {
  const {page, tab} = await openBox(t);
  await page.route('**/api/annotations', route => route.fulfill({
    json:{
      ok:true,
      books:[{bookId:'b1',bookName:'咸的玩笑',notes:1,highlights:1}],
      items:[
        {bookId:'b1',bookName:'咸的玩笑',author:'刘震云',chapterTitle:'第 7 节',kind:'note',quote:'世上许多事，起初不过是一句玩笑话。',note:'读来透亮。'},
        {bookId:'b1',bookName:'咸的玩笑',author:'刘震云',chapterTitle:'第 12 节',kind:'highlight',quote:'被一句轻飘飘的话绊住了半辈子。',note:''}
      ]
    }
  }));
  await page.evaluate(() => {
    window.__qcCalls = [];
    window.LegadoCompanion = {
      saveDownloadedDataUrl: (url, name, mime) => window.__qcCalls.push({fn:'save', ok:url.startsWith('data:image/png;base64,'), name, mime}),
      shareImageDataUrl: (url, name, mime) => window.__qcCalls.push({fn:'share', ok:url.startsWith('data:image/png;base64,'), name, mime})
    };
  });
  await page.setViewportSize({width:320,height:740});
  await tab(1);
  await page.locator('#shelfModeSeg button').last().tap();
  await page.locator('.notes-hub-share-btn').first().waitFor();
  await page.locator('.notes-hub-share-btn').first().tap();
  await page.locator('#quoteCardModal.is-open').waitFor();
  assert.equal(await page.locator('#qcStyleBar .is-active').getAttribute('data-style'), 'paper');
  assert.equal(await page.locator('#qcNoteToggleWrap').isVisible(), true);
  assert.ok(await page.locator('#quoteCardModal .modal-card').evaluate(el => el.scrollWidth <= el.clientWidth + 1));
  const snapshots = [];
  const heights = [];
  for (const style of ['paper', 'receipt', 'ambient', 'dark']) {
    if (style !== 'paper') await page.locator(`#qcStyleBar button[data-style="${style}"]`).tap();
    assert.equal(await page.locator('#qcCoverToggleWrap').isVisible(), style !== 'receipt');
    const info = await page.evaluate(() => {
      const c = document.getElementById('quoteCardCanvas');
      const card = document.querySelector('#quoteCardModal .modal-card');
      return { w: c.width, h: c.height, urlLen: c.toDataURL('image/png').length, modalH: Math.round(card.getBoundingClientRect().height) };
    });
    assert.equal(info.w, 1080);
    assert.ok(info.h >= 1440);
    assert.ok(info.urlLen > 5000);
    snapshots.push(info.urlLen);
    heights.push(info.modalH);
  }
  assert.ok(new Set(snapshots).size >= 3);
  assert.equal(new Set(heights).size, 1);
  await page.locator('#qcShowNote').evaluate(el => el.click());
  await page.locator('#qcShowCover').evaluate(el => el.click());
  await page.locator('#quoteCardShareBtn').tap();
  await page.locator('#quoteCardSaveBtn').tap();
  const calls = await page.evaluate(() => window.__qcCalls);
  assert.equal(calls.length, 2);
  assert.deepEqual(calls.map(c => [c.fn, c.ok, c.mime]), [
    ['share', true, 'image/png'],
    ['save', true, 'image/png']
  ]);
  await page.waitForFunction(() => !document.getElementById('quoteCardModal').classList.contains('is-open'));
  await page.locator('.notes-hub-share-btn').nth(1).tap();
  await page.locator('#quoteCardModal.is-open').waitFor();
  assert.equal(await page.locator('#qcNoteToggleWrap').isVisible(), false);
});

test('顶栏去箭头、概览胶囊对齐与书架/设备左右滑动切换', async t => {
  const { page, tab } = await openBox(t);
  assert.equal(await page.locator('#connBtn svg').count(), 0);
  await page.waitForFunction(() => S.readingStats);
  const pillHeights = await page.evaluate(() => {
    const h = document.getElementById('heroLegadoOpenBtn');
    const r = document.getElementById('openReportBtn');
    const wasHidden = h.hidden;
    if (wasHidden) h.hidden = false;
    const hh = Math.round(h.getBoundingClientRect().height);
    const rh = Math.round(r.getBoundingClientRect().height);
    if (wasHidden) h.hidden = true;
    return [hh, rh];
  });
  assert.deepEqual(pillHeights, [26, 26]);

  await page.evaluate(() => {
    window.__swipe = (selector, dx, dy = 0) => {
      const target = document.querySelector(selector);
      const rect = target.getBoundingClientRect();
      const x0 = rect.left + rect.width * 0.5;
      const y0 = rect.top + Math.min(80, rect.height * 0.5);
      const mkTouch = (x, y) => new Touch({ identifier: 1, target, clientX: x, clientY: y });
      target.dispatchEvent(new TouchEvent('touchstart', { bubbles: true, cancelable: true, touches: [mkTouch(x0, y0)], changedTouches: [mkTouch(x0, y0)] }));
      target.dispatchEvent(new TouchEvent('touchmove', { bubbles: true, cancelable: true, touches: [mkTouch(x0 + dx * 0.5, y0 + dy * 0.5)], changedTouches: [mkTouch(x0 + dx * 0.5, y0 + dy * 0.5)] }));
      target.dispatchEvent(new TouchEvent('touchmove', { bubbles: true, cancelable: true, touches: [mkTouch(x0 + dx, y0 + dy)], changedTouches: [mkTouch(x0 + dx, y0 + dy)] }));
      target.dispatchEvent(new TouchEvent('touchend', { bubbles: true, cancelable: true, touches: [], changedTouches: [mkTouch(x0 + dx, y0 + dy)] }));
    };
  });

  await tab(1);
  await page.evaluate(() => window.__swipe('#shelfBooksPane', -110));
  assert.equal(await page.evaluate(() => S.shelfMode), 'notes');
  await page.evaluate(() => window.__swipe('#shelfNotesPane', 110));
  assert.equal(await page.evaluate(() => S.shelfMode), 'books');

  await tab(3);
  await page.evaluate(() => setMgmtTab('wallpaper', 0));
  await page.evaluate(() => window.__swipe('#wpDeviceStage', -110));
  assert.equal(await page.evaluate(() => S.mgmtTab), 'wallpaper');
  await page.evaluate(() => window.__swipe('#wpModePillBar', -110));
  assert.equal(await page.evaluate(() => S.mgmtTab), 'wallpaper');
  await page.evaluate(() => window.__swipe('#mgmtPane_wallpaper .wp-showcase-card', -110));
  assert.equal(await page.evaluate(() => S.mgmtTab), 'files');
  await page.evaluate(() => window.__swipe('#mgmtPane_files .fm-card', -110));
  assert.equal(await page.evaluate(() => S.mgmtTab), 'settings');
  await page.evaluate(() => window.__swipe('#mgmtPane_settings .settings-group', 110));
  assert.equal(await page.evaluate(() => S.mgmtTab), 'files');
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

test('详情开合时封面留在原位，快速改选与减少动态效果不残留浮层', async t => {
  const { page, tab } = await openBox(t);
  await tab(1);
  await page.waitForFunction(() => !S.shelfLoading && S.shelf.length === 2 && !finishTabMotion);
  const staysInPlace = await page.evaluate(() => {
    const [first, second] = document.querySelectorAll('.shelf-item');
    const cover = first.querySelector('.book-cover');
    const initial = cover.getBoundingClientRect();
    const unchanged = () => {
      const rect = cover.getBoundingClientRect();
      return rect.left === initial.left && rect.top === initial.top &&
        getComputedStyle(cover).visibility === 'visible' &&
        !document.querySelector('body > .detail-cover');
    };
    first.click();
    const opened = unchanged() && !document.querySelector('#shelfDetail .detail-cover').getAnimations().length;
    // Closing before the first frame has no transition to wait for.
    closeShelfMezzanine();
    const closed = unchanged() && !document.querySelector('#shelfDetail .detail-cover');
    second.click();
    return opened && closed;
  });
  assert.ok(staysInPlace);
  await page.waitForFunction(() => !shelfHistoryClosing);
  assert.equal(await page.locator('#shelfDetail.is-open .mezz-title').innerText(), '山海笔记');
  const timing = await page.locator('#shelfDetail').evaluate(el => {
    const backdrop = getComputedStyle(el);
    const card = getComputedStyle(el.querySelector('.modal-card'));
    return [backdrop.backdropFilter, backdrop.opacity, backdrop.transitionDuration,
      card.opacity, card.transitionProperty, card.transitionDuration];
  });
  assert.deepEqual(timing, ['none','1','0s','1','transform','0.44s']);
  assert.equal(await page.locator('.detail-cover').count(), 1);
  await page.emulateMedia({ reducedMotion: 'reduce' });
  await page.locator('#shelfDetailClose').tap();
  await page.waitForFunction(() => !shelfHistoryClosing);
  assert.equal(await page.evaluate(() => {
    document.querySelector('.shelf-item').click();
    return document.querySelector('#shelfDetail .detail-cover').getAnimations().length;
  }), 0);
  await page.locator('#shelfDetail.is-open').waitFor();
  assert.equal(await page.locator('#shelfDetail .modal-card').evaluate(el => el.getAnimations().length), 0);
  await page.keyboard.press('Escape');
  await page.locator('#shelfDetail').waitFor({ state: 'hidden' });
  assert.equal(await page.locator('.shelf-item .book-cover:visible').count(), 2);
});

for (const running of [false, true]) test((running ? '阅读中 ' : '') + '长按叠书建组、拖入与移出只改目标组，滚动和取消不写入', async t => {
  const {page, tab, state} = await openBox(t);
  if (running) {
    state.status = {legadoVersion:'0.7.1', legadoRunning:true};
    await page.evaluate(st => Object.assign(S.status,st), state.status);
  }
  await tab(1);
  await page.waitForFunction(() => !S.shelfLoading && S.shelf.length === 2 && !finishTabMotion);
  const edits = [];
  const items = Array.from({length:12}, (_,i) => ({
    id:'b'+i, name:'书目'+i, lastOpened:20-i, groupIds:[], isLocal:true
  }));
  const groups = [];
  await page.route('**/api/shelf/edit', route => {
    const data = route.request().postDataJSON();
    edits.push(data);
    if (data.action === 'create') groups.push({id:'g', name:data.name, count:0});
    if (data.action === 'rename') groups[0].name = data.name;
    if (data.action === 'set_membership') {
      for (const b of items.filter(b => data.ids.includes(b.id))) {
        b.groupIds = data.present ? [...b.groupIds, data.group] : b.groupIds.filter(id => id !== data.group);
      }
      groups[0].count = items.filter(b => b.groupIds.includes('g')).length;
    }
    return route.fulfill({json:{ok:true,items,groups}});
  });
  await page.evaluate(books => {
    S.shelf = books;
    S.shelfSupports040 = true;
    renderShelf();
  }, items);
  const cdp = await page.context().newCDPSession(page);
  const touch = (type, pt) => cdp.send('Input.dispatchTouchEvent', {type,touchPoints:pt ? [pt] : []});
  const center = async locator => {
    const b = await locator.boundingBox();
    return {x:b.x + b.width/2, y:b.y + b.height*.4};
  };
  const cards = page.locator('#shelfGrid > [data-book-id]');
  const folder = page.locator('#shelfGrid > .shelf-folder');
  const ghost = page.locator('.shelf-drag-ghost');
  const hold = async el => {
    await el.click({trial:true});
    await touch('touchStart', await center(el));
    await ghost.waitFor();
  };
  const release = async point => {
    await touch('touchMove', point);
    await page.locator('.shelf-drop-hint.can-drop').waitFor();
    await touch('touchEnd');
    await ghost.waitFor({state:'hidden'});
    assert.equal(await page.locator('#shelfDetail.is-open').count(),0);
  };
  await page.evaluate(() => {
    const view = document.getElementById('view1');
    window.scrollSettled = new Promise(resolve => view.addEventListener('scrollend', () => resolve(view.scrollTop), {once:true}));
  });
  const pt = await center(cards.nth(4));
  await touch('touchStart', pt);
  await touch('touchMove', {...pt, y:pt.y-100});
  await touch('touchEnd');
  assert.ok(await page.evaluate(() => window.scrollSettled) > 0);
  await page.evaluate(() => document.getElementById('view1').scrollTop = 0);
  await hold(cards.first());
  await touch('touchCancel');
  await ghost.waitFor({state:'hidden'});
  assert.equal(edits.length,0);
  await hold(cards.first());
  await release(await center(cards.nth(1)));
  await folder.waitFor();
  assert.equal(await cards.count(),10);
  assert.deepEqual(edits[0], {action:'create',name:'新建分组'});
  assert.deepEqual(edits[1], {action:'set_membership', group:'g', ids:['b1','b0'], present:true});
  const name = page.locator('#shelfFolderNameInput');
  const close = async () => {
    await page.locator('#shelfFolderBack').tap();
    await page.locator('#shelfFolderModal').waitFor({state:'hidden'});
  };
  await name.waitFor();
  assert.ok(await name.evaluate(el => document.activeElement === el && el.selectionEnd === el.value.length));
  await name.fill('旅行');
  await name.press('Enter');
  await page.locator('#shelfFolderName', {hasText:'旅行'}).waitFor();
  await page.locator('#shelfBagColor').tap();
  const palette = page.locator('#shelfBagPalette');
  assert.equal(await palette.locator('.folder-book').count(), 2);
  const spine = el => getComputedStyle(el,'::after').backgroundImage;
  const shading = await palette.locator('.folder-book').first().evaluate(spine);
  assert.match(shading, /linear-gradient/);
  assert.equal(await folder.locator('.folder-book').first().evaluate(spine), shading);
  for (const color of ['iris','clay','mint']) {
    await palette.locator('button[data-bag="' + color + '"]').tap();
    assert.ok(await palette.isVisible());
    assert.equal(await palette.locator('.folder-pocket').getAttribute('data-bag'), color);
    assert.equal(await palette.locator('button[aria-pressed=true]').getAttribute('data-bag'), color);
  }
  assert.equal(edits.length, 3);
  await close();
  assert.equal(await folder.locator('.folder-pocket').getAttribute('data-bag'), 'mint');
  assert.deepEqual(edits[2], {action:'rename',group:'g',name:'旅行',...(running ? {expectedName:'新建分组'} : {})});
  await hold(cards.first());
  await release(await center(folder));
  assert.equal(await cards.count(),9);
  assert.deepEqual(edits[3], {action:'set_membership',group:'g',ids:['b2'],present:true});
  await page.locator('.is-entering').waitFor({state:'hidden'});
  const stack = () => folder.locator('.folder-book:not(.is-retiring)').evaluateAll(els =>
    els.map(el => [el.dataset.preview || el.dataset.coverId, el.dataset.slot]));
  const previous = await stack();
  await page.evaluate(() => {
    window.bagMotion = [];
    document.getElementById('shelfGrid').addEventListener('animationstart', e =>
      window.bagMotion.push([e.animationName,e.target.dataset.preview]));
  });
  await hold(cards.first());
  await release(await center(folder));
  await page.locator('.is-entering').waitFor({state:'hidden'});
  assert.deepEqual(await stack(), [...previous.slice(1), ['b3', previous[0][1]]]);
  assert.deepEqual(await page.evaluate(() => window.bagMotion), [['bagRetire','b1'],['bagInsert','b3']]);
  assert.equal(await folder.locator('.folder-pocket').getAttribute('data-bag'), 'mint');
  await folder.tap();
  await page.locator('#shelfFolderName').tap();
  await name.fill('旅行笔记');
  await name.press('Enter');
  await page.locator('#shelfFolderName', {hasText:'旅行笔记'}).waitFor();
  assert.deepEqual(edits[5], {action:'rename',group:'g',name:'旅行笔记',...(running ? {expectedName:'旅行'} : {})});
  const member = page.locator('#shelfFolderGrid [data-book-id="b2"]');
  await member.waitFor();
  await hold(member);
  await release({x:8,y:80});
  await page.locator('#shelfFolderModal').waitFor({state:'hidden'});
  assert.deepEqual(edits[6], {action:'set_membership',group:'g',ids:['b2'],present:false});
  assert.equal(await cards.count(),9);
  assert.equal(await page.locator('.is-lifted,.is-saving,.shelf-drop-hint,.is-extracting,.is-drop-target').count(),0);
  await cards.first().tap();
  await page.locator('#shelfDetail.is-open').waitFor();
  assert.equal(edits.length,7);
});


test('运行中单本菜单按版本开放，查看候选不会触发换源，保存带原信息', async t => {
  const {page, tab, state} = await openBox(t);
  state.status = {legadoVersion:'0.7.1', legadoRunning:true};
  const books = Array.from({length:3}, (_,i) => ({
    id:String(i+1).repeat(32), name:'书籍'+i, author:'作者', lastOpened:100-i,
    source:i===1?'local-book':'s', bookUrl:'url'+i, isLocal:i===1, hasLocalFile:i===1
  }));
  let saved;
  const ops = [];
  await page.route('**/api/shelf', route => {
    if (route.request().method()==='PATCH') {
      saved = route.request().postDataJSON();
      return route.fulfill({json:{ok:true,book:{...books[2], name:saved.name}}});
    }
    return route.fulfill({json:{ok:true,items:books,groups:[],supports040:true,supports070:true}});
  });
  await page.route('**/api/shelf/switch-*', route => {
    ops.push(route.request().url().split('/').pop());
    return route.fulfill({json:{ok:true,items:[{source:'候选',bookUrl:'next'}]}});
  });
  await tab(1);
  await page.waitForFunction(() => !S.shelfLoading && S.shelf.length===3 && !finishTabMotion);
  const setVersion = version => page.evaluate(v => {
    Object.assign(S.status,{legadoRunning:true,legadoVersion:v});
    syncRunningLockUI(true);
  },version);
  const tap = selector => page.locator(selector).tap();
  const action = name => page.locator('#shelfBookMoreMenu button[onclick*="'+name+'"]');
  await setVersion('0.7.1');
  await tap('[data-book-id="'+books[2].id+'"]');
  await tap('#shelfMoreBtn');
  for (const name of ['startBookRename','refreshSingleBookCatalog','openBookSwitchModal',
    'toggleBookSkipShelfRefresh','exportCachedBook','moveShelfBookBefore']) {
    assert.ok(await action(name).first().isEnabled(),name);
  }
  assert.ok(await action('toggleBookFinished').isDisabled());
  assert.ok(await page.locator('#shelfMoreRefreshItem').isDisabled());
  await action('openBookSwitchModal').tap();
  const choice = page.locator('#bookSwitchList .switch-row button');
  await choice.waitFor();
  assert.equal(await choice.innerText(),'仅查看');
  assert.ok(await choice.isDisabled());
  assert.deepEqual(ops,['switch-sources']);
  await page.evaluate(() => closeModal('bookSwitchModal'));
  await setVersion('0.7.0');
  await tap('#shelfMoreBtn');
  for (const name of ['startBookRename','refreshSingleBookCatalog','openBookSwitchModal','exportCachedBook']) {
    assert.ok(await action(name).first().isDisabled(),name);
  }
  await setVersion('0.7.1');
  await tap('#shelfMoreBtn');
  await action('startBookRename').tap();
  assert.equal(await page.locator('#shelfMezz [data-live-edit]:enabled').count(),2);
  await page.locator('#renameInput').fill('新名字');
  await tap('#renameSaveBtn');
  await page.locator('#renameInput').waitFor({state:'hidden'});
  assert.deepEqual(saved.expected,{id:books[2].id, name:'书籍2', author:'作者',source:'s',bookUrl:'url2'});
  assert.equal(saved.name,'新名字');
});

test('运行中只对已验证版本开放分组和置顶，保留进度和删除书籍限制', async t => {
  const {page, tab, state} = await openBox(t);
  state.status = {legadoVersion:'0.7.1', legadoRunning:true};
  await tab(1);
  await page.waitForFunction(() => !S.shelfLoading && S.shelf.length === 2 && !finishTabMotion);
  const apply = st => page.evaluate(status => {
    Object.assign(S.status,status);
    syncRunningLockUI(S.status.legadoRunning);
  }, st);
  await apply(state.status);
  const tap = selector => page.locator(selector).tap();
  await page.evaluate(() => {
    S.shelfGroups = [{id:'g',name:'旅行'}];
    S.shelfSupports040 = true;
    renderShelf();
  });
  await tap('#shelfTypeBtn');
  await tap('#shelfMoreGroupsItem');
  await tap('#shelfGroupsManageList .grp-summary');
  assert.equal(await page.locator('.grp-actions .grp-delete.is-locked').count(), 0);
  await apply({legadoVersion:'0.7.0'});
  await tap('.grp-actions .grp-delete.is-locked');
  await page.getByText('请先退出开源阅读，再删除分组').waitFor();
  assert.ok(await page.locator('#confirmModal').isHidden());
  await apply(state.status);
  assert.ok(await page.getByRole('button',{name:'置顶',exact:true}).isEnabled());
  await page.keyboard.press('Escape');
  await page.locator('#shelfGrid [data-book-id]').first().tap();
  const controls = page.locator('#shelfDetail [data-shelf-group]:enabled');
  assert.equal(await controls.count(),2);
  await apply({legadoVersion:'0.7.0'});
  assert.equal(await controls.count(),0);
  assert.ok(await page.locator('#shelfMoreGroupsItem').isDisabled());
  await apply(state.status);
  assert.equal(await controls.count(),2);
  await page.keyboard.press('Escape');
  await tap('#shelfTypeBtn');
  await tap('#shelfMoreMultiItem');
  await page.locator('#shelfGrid [data-book-id]').first().tap();
  assert.ok(await page.locator('#batchSyncInfoBtn').isEnabled());
  assert.ok(await page.locator('#batchPinToggleBtn').isEnabled());
  assert.ok(await page.locator('#batchGroupBooksBtn').isEnabled());
  assert.ok(await page.locator('#batchFinishToggleBtn').isDisabled());
  assert.ok(await page.locator('#batchDeleteBooksBtn').isDisabled());
  await apply({legadoVersion:'0.7.0'});
  assert.ok(await page.locator('#batchPinToggleBtn').isDisabled());
  assert.ok(await page.locator('#batchGroupBooksBtn').isDisabled());
  await apply({legadoRunning:false});
  assert.ok(await page.locator('#batchFinishToggleBtn').isEnabled());
});

test('书架菜单按书籍类型显示，批量导出原地展开并保留两种下载', async t => {
  const { page, tab } = await openBox(t);
  await tab(1);
  await page.waitForFunction(() => !S.shelfLoading && S.shelf.length === 2 && !finishTabMotion);
  await page.setViewportSize({width:320,height:640});
  const tap = selector => page.locator(selector).tap();
  const actions = [];
  await page.route('**/api/shelf/batch', route => {
    actions.push(route.request().postDataJSON());
    return route.fulfill({contentType:'application/zip', body:Buffer.from('PK')});
  });
  await page.evaluate(() => {
    S.shelfSupports040 = true;
    S.shelf = [
      {id:'local', name:'原书', isLocal:true, hasLocalFile:true, lastOpened:2},
      {id:'other', name:'无文件', isLocal:true, hasLocalFile:false, lastOpened:1}
    ];
    renderShelf();
  });
  const menu = page.locator('#shelfMenuActions button:visible');
  await tap('#shelfTypeBtn');
  assert.deepEqual(await menu.allInnerTexts(), ['多选书籍','分组管理']);
  assert.equal(await page.locator('#shelfMoreGroupsItem use').getAttribute('href'),
    await page.locator('#batchGroupBooksBtn use').getAttribute('href'));
  await page.evaluate(() => {
    S.shelf[1].isLocal = false;
    sync040RunningUI(false);
  });
  assert.deepEqual(await menu.allInnerTexts(), ['多选书籍','分组管理','刷新目录']);
  await tap('#shelfMoreMultiItem');
  await tap('[data-book-id="other"]');
  const choices = page.locator('#batchExportChoices');
  const openExports = async () => {
    await tap('#batchMoreBtn');
    assert.equal(await page.locator('#batchExportToggle').getAttribute('aria-expanded'),'false');
    await tap('#batchExportToggle');
    await choices.locator('#batchExportNotesBtn').waitFor();
    return choices.locator('button:visible').allInnerTexts();
  };
  assert.deepEqual(await openExports(),['笔记']);
  assert.equal(actions.length,0);
  await tap('#batchExportNotesBtn');
  await page.locator('#shelfBatchMoreMenu').waitFor({state:'hidden'});
  assert.deepEqual(actions,[{action:'exportAnnotations',ids:['other']}]);
  await tap('[data-book-id="local"]');
  await page.emulateMedia({reducedMotion:'reduce'});
  assert.deepEqual(await openExports(),['原书','笔记']);
  assert.equal(await choices.evaluate(el => el.getAnimations().length),0);
  await tap('#batchExportToggle');
  assert.ok(await choices.isHidden());
  await tap('#batchExportToggle');
  await tap('#batchExportBooksBtn');
  await page.waitForFunction(() => !document.querySelector('#shelfBatchMoreMenu.is-visible'));
  assert.deepEqual(actions[1],{action:'exportBooks',ids:['other','local']});
});

test('批量仅删本机副本按本地文件显隐并跳过非本地书，移出书架提示跨设备影响', async t => {
  const { page, tab } = await openBox(t);
  await tab(1);
  await page.waitForFunction(() => !S.shelfLoading && S.shelf.length === 2 && !finishTabMotion);
  const tap = selector => page.locator(selector).tap();
  const requests = [];
  let shelfItems = [
    { id: 'local', name: '本地原书', isLocal: true, hasLocalFile: true, lastOpened: 2 },
    { id: 'cloud', name: '无本地副本', isLocal: true, hasLocalFile: false, lastOpened: 1 }
  ];
  await page.route('**/api/shelf', route => route.fulfill({ json: { ok: true, supports040: true, groups: [], items: shelfItems } }));
  await page.route('**/api/shelf/batch', route => {
    const body = route.request().postDataJSON();
    requests.push(body);
    if (body.action === 'delete-local') shelfItems = shelfItems.filter(b => !body.ids.includes(b.id));
    return route.fulfill({ json: { ok: true, deleted: body.ids.length, deletedLocal: body.action === 'delete-local' } });
  });
  await page.evaluate(() => {
    S.shelfSupports040 = true;
    S.shelf = [
      { id: 'local', name: '本地原书', isLocal: true, hasLocalFile: true, lastOpened: 2 },
      { id: 'cloud', name: '无本地副本', isLocal: true, hasLocalFile: false, lastOpened: 1 }
    ];
    sync040RunningUI(false);
    renderShelf();
  });
  await tap('#shelfTypeBtn');
  await tap('#shelfMoreMultiItem');
  // Only non-local book selected -> hide batchDeleteLocalBtn
  await tap('[data-book-id="cloud"]');
  await tap('#batchMoreBtn');
  assert.ok(await page.locator('#batchDeleteLocalBtn').isHidden());
  await tap('#batchDeleteBooksBtn');
  await page.locator('#confirmModal.is-open').waitFor();
  assert.match(await page.locator('#confirmDesc').innerText(), /同步后将从所有已同步设备的书架一并移出/);
  await page.keyboard.press('Escape');
  await page.locator('#confirmModal').waitFor({ state: 'hidden' });
  await page.locator('#shelfBatchMoreMenu').waitFor({ state: 'hidden' });

  // Add local book -> show batchDeleteLocalBtn, disable when running
  await tap('[data-book-id="local"]');
  await page.evaluate(() => { S.status = { ...(S.status || {}), legadoRunning: true }; syncRunningLockUI(true); });
  await tap('#batchMoreBtn');
  assert.ok(await page.locator('#batchDeleteLocalBtn').isVisible());
  assert.ok(await page.locator('#batchDeleteLocalBtn').isDisabled());
  await page.evaluate(() => { S.status = { ...(S.status || {}), legadoRunning: false }; syncRunningLockUI(false); });
  assert.ok(await page.locator('#batchDeleteLocalBtn').isEnabled());
  await tap('#batchDeleteLocalBtn');
  await page.locator('#confirmModal.is-open').waitFor();
  assert.match(await page.locator('#confirmDesc').innerText(), /跳过 1 本无本地副本的书/);
  assert.match(await page.locator('#confirmDesc').innerText(), /不影响其他已同步设备/);
  await tap('#confirmOkBtn');
  await page.waitForFunction(() => S.shelf.length === 1 && S.shelf[0].id === 'cloud');
  assert.deepEqual(requests, [{ action: 'delete-local', ids: ['local'] }]);

  // Single-book detail remove prompt must warn about cross-device removal
  await page.evaluate(() => { toggleShelfMultiMode(false); });
  await tap('[data-book-id="cloud"]');
  await page.locator('#shelfDetail.is-open').waitFor();
  await tap('#shelfMoreBtn');
  await page.locator('#shelfBookMoreMenu button:has-text("从书架移除")').tap();
  await page.locator('#confirmModal.is-open').waitFor();
  assert.match(await page.locator('#confirmDesc').innerText(), /同步后将从所有已同步设备的书架一并移出/);
});

test('透明封面在书架、书夹缩略图、组内和移出后保留原色与彩色底图', async t => {
  const {page, tab, ready} = await openBox(t, {companion:false});
  const book = {id:'art', name:'画册', groupIds:[], hasCover:true, coverFile:'art.png'};
  const shelf = () => ({ok:true, supports040:true, items:[book],
    groups:[{id:'g', name:'画集', count:book.groupIds.length}]});
  await page.route('**/api/shelf', route => route.fulfill({json:shelf()}));
  await page.route('**/api/shelf/edit', route => {
    book.groupIds = route.request().postDataJSON().present ? ['g'] : [];
    return route.fulfill({json:shelf()});
  });
  const png = await page.evaluate(() => {
    const canvas = document.createElement('canvas');
    canvas.width = 80;
    canvas.height = 120;
    const ctx = canvas.getContext('2d');
    ctx.fillStyle = '#f02810';
    ctx.fillRect(0, 48, 80, 24);
    return canvas.toDataURL().split(',')[1];
  });
  await page.route('**/api/shelf/cover?file=art.png', route =>
    route.fulfill({contentType:'image/png', body:Buffer.from(png,'base64')}));
  const home = page.locator('#shelfGrid .book-cover');
  const pocket = page.locator('#shelfGrid .folder-book');
  const inside = page.locator('#shelfFolderGrid .book-cover');
  const membership = present => page.evaluate(present =>
    postShelfEdit({action:'set_membership', group:'g', ids:['art'], present}), present);
  // Sample the composited pixels. Reading the image alone misses CSS and white canvas fills.
  async function colors(cover) {
    await cover.locator('img, canvas').evaluate(el => el.decode?.());
    const shot = await cover.screenshot({animations:'disabled'});
    return page.evaluate(async data => {
      const img = new Image();
      img.src = 'data:image/png;base64,' + data;
      await img.decode();
      const ctx = document.createElement('canvas').getContext('2d');
      ctx.drawImage(img, 0, 0, 100, 150);
      return [51,75].map(y => Array.from(ctx.getImageData(50,y,1,1).data.slice(0,3)));
    }, shot.toString('base64'));
  }
  await tab(1);
  await page.waitForFunction(() => !S.shelfLoading && !finishTabMotion);
  const original = await colors(home);
  assert.deepEqual(original[1], [240,40,16]);
  assert.ok(new Set(original[0]).size > 1);
  await membership(true);
  for (const layer of ['canvas','img']) {
    await pocket.locator(layer).waitFor();
    assert.deepEqual(await colors(pocket), original);
    await pocket.tap();
    await inside.locator('img.cover-ready').waitFor();
    assert.deepEqual(await colors(inside), original);
    if (layer === 'img') await membership(false);
    await page.locator('#shelfFolderBack').tap();
    await page.locator('#shelfFolderModal').waitFor({state:'hidden'});
    if (layer === 'img') assert.deepEqual(await colors(home), original);
    await page.reload();
    await ready();
    await tab(1);
    await page.waitForFunction(() => !S.shelfLoading && !finishTabMotion);
  }
  assert.deepEqual(await colors(home), original);
});

test('叠书封面复用两本原图，慢写入立即入袋，失败恢复原书袋', async t => {
  const {page, tab} = await openBox(t, {deviceScaleFactor:3});
  await tab(1);
  await page.waitForFunction(() => !S.shelfLoading && S.shelf.length === 2 && !finishTabMotion);
  const items = Array.from({length:13}, (_,i) => ({
    id:'c'+i, name:'画册'+i, lastOpened:20-i, groupIds:[], hasCover:true, coverFile:i+'.png'
  }));
  const groups = [];
  const colors = ['red','blue','lime'];
  await page.route('**/api/shelf/cover?*', route => {
    const i = parseInt(new URL(route.request().url()).searchParams.get('file'));
    return route.fulfill({contentType:'image/svg+xml', body:
      '<svg xmlns="http://www.w3.org/2000/svg" width="80" height="120"><rect width="80" height="120" fill="'+(colors[i] || 'gray')+'"/></svg>'});
  });
  let resolveEdit, resolveCreate;
  await page.route('**/api/shelf/edit', async route => {
    const edit = route.request().postDataJSON();
    if (edit.action === 'create') {
      const ok = await new Promise(resolve => { resolveCreate = resolve; });
      if (!ok) return route.fulfill({status:409,json:{error:'暂时无法建组'}});
      groups.push({id:'g',name:edit.name,count:0});
    } else if (edit.action === 'rename') groups[0].name = edit.name;
    else {
      if (edit.ids.length === 1) {
        const ok = await new Promise(resolve => { resolveEdit = resolve; });
        if (!ok) return route.fulfill({status:409,json:{error:'忙碌'}});
      }
      items.filter(b => edit.ids.includes(b.id)).forEach(b => b.groupIds = ['g']);
      groups[0].count += edit.ids.length;
    }
    return route.fulfill({json:{ok:true,items,groups}});
  });
  await page.evaluate(books => {
    S.shelf = books;
    S.shelfSupports040 = true;
    renderShelf();
  }, items);
  const grid = page.locator('#shelfGrid');
  const card = id => grid.locator('[data-book-id="'+id+'"]');
  const folder = grid.locator('.shelf-folder');
  // Lazy images can reject decode() before Chromium starts loading the source.
  const readyCover = async card => {
    const img = card.locator('img');
    await img.waitFor({ state:'visible' });
    await page.waitForFunction(el => el.complete && el.naturalWidth > 0, await img.elementHandle());
    await img.evaluate(el => el.decode());
  };
  const drag = async (from,to) => {
    await readyCover(from);
    const point = async el => {
      const b = await el.boundingBox();
      return [b.x+b.width/2,b.y+b.height*.4];
    };
    await page.mouse.move(...await point(from));
    await page.mouse.down();
    await page.locator('.shelf-drag-ghost').waitFor();
    await page.mouse.move(...await point(to));
    await page.mouse.up();
  };
  const covers = () => folder.locator('.folder-book').evaluateAll(els => els.map(el => [
    el.dataset.preview || el.dataset.coverId,
    ...el.querySelector('canvas').getContext('2d').getImageData(1,1,1,1).data.slice(0,3)
  ]));
  await readyCover(card('c1'));
  const name = page.locator('#shelfFolderNameInput');
  for (const ok of [false,true]) {
    const pending = page.waitForRequest('**/api/shelf/edit');
    await drag(card('c0'),card('c1'));
    await pending;
    await name.waitFor();
    assert.equal(await page.locator('#shelfFolderGrid canvas').count(),2);
    assert.equal(await folder.count(),0);
    await name.fill('图集');
    await name.press('Enter');
    if (!ok) {
      await page.locator('#shelfFolderBack').tap();
      await page.locator('#shelfFolderModal').waitFor({state:'hidden'});
    }
    resolveCreate(ok);
    await page.locator('.shelf-drag-ghost').waitFor({state:'detached'});
    if (!ok) {
      await page.getByText('暂时无法建组').waitFor();
      assert.equal(await folder.count(),0);
      assert.ok(await card('c0').isVisible());
    }
  }
  await page.locator('#shelfFolderName',{hasText:'图集'}).waitFor();
  assert.equal(groups[0].name,'图集');
  assert.ok(await folder.locator('canvas').evaluateAll(els => els.length === 2 && els.every(el => el.width >= 300)));
  const pair = [['c1',0,0,255],['c0',255,0,0]];
  assert.deepEqual(await covers(),pair);
  assert.deepEqual(await page.locator('#shelfFolderGrid .book-cover img').evaluateAll(els =>
    els.map(img => new URL(img.src).searchParams.get('file')).sort()),['0.png','1.png']);
  await page.locator('#shelfFolderBack').tap();
  await page.locator('#shelfFolderModal').waitFor({state:'hidden'});
  assert.deepEqual(await covers(),pair);
  for (const ok of [false,true]) {
    const pending = page.waitForRequest('**/api/shelf/edit');
    await drag(card('c2'),folder);
    await pending;
    await folder.locator('[data-preview="c2"].is-entering').waitFor();
    assert.deepEqual(await page.evaluate(() => S.shelfGroups[0].count),2);
    const pocket = await folder.locator('.folder-pocket').elementHandle();
    resolveEdit(ok);
    await page.locator('.shelf-drag-ghost').waitFor({state:'hidden'});
    assert.equal(await card('c2').count(),ok ? 0 : 1);
    assert.deepEqual(await covers(),ok ? [...pair,['c2',0,255,0]] : pair);
    if (ok) assert.ok(await pocket.evaluate(el => el.isConnected));
  }
});

test('调整分组暂存勾选，先加后移，失败仅重试剩余项，删除分组保留书', async t => {
  const {page, tab} = await openBox(t);
  await tab(1);
  await page.waitForFunction(() => !S.shelfLoading && S.shelf.length === 2 && !finishTabMotion);
  const items = [{id:'book',name:'游记',groupIds:['a']}];
  const groups = ['a','b','c'].map(id => ({id,name:'组'+id,count:Number(id==='a')}));
  const edits = [];
  let reject = true;
  await page.route('**/api/shelf/edit', route => {
    const edit = route.request().postDataJSON();
    edits.push([edit.action,edit.group]);
    if (edit.group === 'a' && reject) {
      reject = false;
      return route.fulfill({status:409,json:{error:'移出遇忙'}});
    }
    const book = items[0];
    if (edit.action === 'delete') groups.splice(groups.findIndex(g => g.id === edit.group),1);
    book.groupIds = edit.present ? [...book.groupIds,edit.group] : book.groupIds.filter(id => id !== edit.group);
    groups.forEach(g => { g.count = Number(book.groupIds.includes(g.id)); });
    return route.fulfill({json:{ok:true,items,groups}});
  });
  await page.evaluate(({items,groups}) => {
    S.shelf = items;
    S.shelfGroups = groups;
    renderShelf();
    toggleShelfMultiMode();
    toggleShelfItemSelection('book');
  },{items,groups});
  const tap = selector => page.locator(selector).tap();
  const toggle = id => tap('#bookGroupsCheckList [data-group-id="'+id+'"] input');
  await tap('#batchGroupBooksBtn');
  await toggle('a');
  await tap('#bookGroupsSecondary');
  await tap('#batchGroupBooksBtn');
  const input = await page.locator('#bookGroupsCheckList input').first().elementHandle();
  assert.ok(await input.isChecked());
  for (const id of ['a','b','c','c']) await toggle(id);
  assert.deepEqual(edits,[]);
  assert.ok(await input.evaluate(el => el.isConnected));
  await tap('#bookGroupsDone');
  await page.getByText('移出遇忙').waitFor();
  assert.deepEqual(edits,[['set_membership','b'],['set_membership','a']]);
  assert.ok(await page.locator('#bookGroupsModal.is-open').isVisible());
  assert.equal(await page.locator('#bookGroupsCheckList [data-group-id="a"] small').innerText(),'0 本');
  await tap('#bookGroupsDone');
  await page.locator('#bookGroupsModal').waitFor({state:'hidden'});
  assert.equal(edits.length,3);
  assert.deepEqual(items[0].groupIds,['b']);
  await tap('#shelfTypeBtn');
  await tap('#shelfMoreGroupsItem');
  const row = page.locator('#shelfGroupsManageList [data-group-id="b"]');
  await row.locator('.grp-summary').tap();
  await row.locator('.grp-delete').tap();
  await page.locator('#confirmModal.is-open').waitFor();
  assert.equal(edits.length,3);
  await tap('#confirmOkBtn');
  await row.waitFor({state:'detached'});
  assert.deepEqual(edits[3],['delete','b']);
  assert.equal(await page.locator('#shelfGrid [data-book-id="book"]').count(),1);
});

test('阅读中长按分组、多选置顶与删除，冲突停止并保留剩余选择', async t => {
  const {page,tab,state} = await openBox(t);
  state.status = {legadoVersion:'0.7.1',legadoRunning:true};
  await tab(1);
  await page.waitForFunction(() => !S.shelfLoading && S.shelf.length === 2 && !finishTabMotion);
  const items = [{id:'x',name:'甲',groupIds:['a','b']},{id:'y',name:'乙',groupIds:['b','c']}];
  const groups = ['a','b','c'].map(id => ({id,name:'组'+id,count:id==='b'?2:1,pinned:id==='a'}));
  const requests = [];
  let conflict = true;
  await page.route('**/api/shelf', route => route.fulfill({json:{ok:true,items,groups,supports040:true}}));
  await page.route('**/api/shelf/edit', async route => {
    const e = route.request().postDataJSON();
    requests.push(e);
    const g = groups.find(g => g.id === e.group);
    if (e.action === 'delete') {
      if (conflict && g.id === 'b') {
        conflict = false;
        g.name = '新名称';
        return route.fulfill({status:409,json:{code:'group_changed',error:'分组已变化，请重新确认'}});
      }
      groups.splice(groups.indexOf(g),1);
      items.forEach(b => { b.groupIds = b.groupIds.filter(id => id !== g.id); });
    } else g.pinned = e.pinned;
    await route.fulfill({json:e.deferRefresh ? {ok:true} : {ok:true,items,groups}});
  });
  await page.evaluate(({items,groups,status}) => {
    Object.assign(S.status,status);
    Object.assign(S,{shelf:items,shelfGroups:groups,shelfSupports040:true});
    renderShelf();
    openShelfGroupsModal();
  }, {items,groups,status:state.status});
  const tap = s => page.locator(s).tap();
  const row = id => page.locator('#shelfGroupsManageList [data-group-id="'+id+'"] .grp-summary');
  const settle = () => page.waitForFunction(() => !L040.groupBusy);
  assert.ok(await page.locator('#grpAll').isHidden());
  await row('b').hover();
  const bounds = await row('b').boundingBox();
  const input = await page.context().newCDPSession(page);
  await input.send('Input.dispatchTouchEvent',{type:'touchStart',touchPoints:[{x:bounds.x+50,y:bounds.y+30}]});
  await page.locator('#shelfGroupsModal.is-picking').waitFor();
  await page.locator('#grpBatch').evaluate(el => Promise.all(el.getAnimations().map(a => a.finished)));
  await input.send('Input.dispatchTouchEvent',{type:'touchEnd',touchPoints:[]});
  assert.equal(await page.locator('.grp-summary[aria-pressed=true]').count(),1);
  assert.equal(await row('b').getAttribute('aria-pressed'),'true');
  await tap('#grpAll');
  assert.equal(await page.locator('#grpAll').innerText(),'取消全选');
  await tap('#grpAll');
  assert.ok(await page.locator('#grpRemove').isDisabled());
  await tap('#grpSelect');
  await tap('#grpSelect');
  await tap('#grpAll');
  assert.equal(requests.length,0);
  await tap('#grpPin');
  await settle();
  assert.deepEqual(requests.map(e => [e.group,!!e.deferRefresh]),[['b',true],['c',false]]);
  assert.equal(await page.locator('#grpSelect').innerText(),'多选');
  await tap('#grpSelect');
  await tap('#grpAll');
  await tap('#grpUnpin');
  await settle();
  assert.equal(groups.some(g => g.pinned),false);
  requests.length = 0;
  await tap('#grpSelect');
  await tap('#grpAll');
  await tap('#grpRemove');
  assert.match(await page.locator('#confirmDesc').innerText(),/3 个分组.*2 本书/);
  assert.equal(requests.length,0);
  await tap('#confirmOkBtn');
  await settle();
  assert.deepEqual(requests.map(e => e.group),['a','b']);
  assert.equal(requests[1].expectedName,'组b');
  assert.deepEqual(requests[1].expectedMembers,['x','y']);
  assert.equal(await page.locator('#shelfGroupsModalTitle').innerText(),'已选 2 个');
  assert.match(await row('b').innerText(),/新名称/);
  await page.emulateMedia({reducedMotion:'reduce'});
  await tap('#grpRemove');
  await tap('#confirmOkBtn');
  await settle();
  assert.deepEqual(requests.map(e => e.group),['a','b','b','c']);
  assert.equal(requests[2].expectedName,'新名称');
  assert.equal(await page.locator('#shelfGroupsManageList .empty').innerText(),'暂无分组');
  assert.ok(await page.locator('#grpSelect').isHidden());
  assert.equal(await page.locator('#shelfGrid > [data-book-id]').count(),2);
});

test('多选跨页保留选择、分组半选、新建并加入与安全移除', async t => {
  const { page, tab } = await openBox(t);
  await tab(1);
  await page.waitForFunction(() => !S.shelfLoading && S.shelf.length === 2 && !finishTabMotion);
  await page.setViewportSize({width:320,height:640});
  const items = Array.from({length:13}, (_,i) => ({
    id:'b'+i, name:'书目'+i, lastOpened:20-i, groupIds:i ? [] : ['a'], isLocal:true
  }));
  const groups = [{id:'a',name:'旅行',count:1}];
  const edits = [];
  let rejectRemoval = true;
  let releaseCreate;
  const creation = new Promise(resolve => { releaseCreate = resolve; });
  await page.route('**/api/shelf/edit', async route => {
    const edit = route.request().postDataJSON();
    if (edit.present === false && rejectRemoval) {
      rejectRemoval = false;
      return route.fulfill({status:409,json:{error:'移出失败，请重试'}});
    }
    edits.push(edit);
    if (edit.action === 'create') {
      await creation;
      groups.push({id:'b', name:edit.name, count:0});
    }
    if (edit.action === 'set_membership') {
      for (const b of items.filter(b => edit.ids.includes(b.id))) {
        b.groupIds = edit.present ? [...new Set([...b.groupIds,edit.group])] : b.groupIds.filter(id => id !== edit.group);
      }
      groups.find(g => g.id === edit.group).count = items.filter(b => b.groupIds.includes(edit.group)).length;
    }
    return route.fulfill({json:{ok:true,items,groups}});
  });
  await page.evaluate(({items,groups}) => {
    S.shelf = items;
    S.shelfGroups = groups;
    renderShelf();
  }, {items,groups});
  const tap = selector => page.locator(selector).tap();
  await tap('#shelfTypeBtn');
  await tap('#shelfMoreMultiItem');
  const buttons = () => page.locator('#shelfBatchActions button:visible').allTextContents();
  assert.deepEqual(await buttons(), ['分组','置顶','标为读完','更多']);
  assert.ok(await page.locator('#batchMoreBtn').isDisabled());
  await tap('#shelfGrid [data-book-id="b0"]');
  await tap('#shelfBatchClear');
  assert.equal(await page.locator('#shelfBatchCount').textContent(), '已选 0 本');
  await tap('#shelfGrid [data-book-id="b0"]');
  await tap('#shelfGrid [data-book-id="b12"]');
  assert.equal(await page.locator('#shelfBatchCount').textContent(), '已选 2 本');
  await tap('#shelfPageAll');
  assert.equal(await page.locator('#shelfPageAll').textContent(), '取消全选');
  assert.equal(await page.locator('#shelfBatchCount').textContent(), '已选 13 本');
  await tap('#shelfPageAll');
  assert.equal(await page.locator('#shelfPageAll').textContent(), '全选');
  assert.equal(await page.locator('#shelfBatchCount').textContent(), '已选 0 本');
  await tap('#shelfGrid [data-book-id="b0"]');
  await tap('#shelfGrid [data-book-id="b12"]');
  await page.evaluate(() => {
    window.moreMotion = [];
    document.querySelector('#shelfBatchMoreMenu .modal-card').addEventListener('transitionrun', e => {
      if (e.target === e.currentTarget && e.propertyName === 'transform')
        window.moreMotion.push(e.target.parentElement.classList.contains('is-open'));
    });
  });
  await tap('#batchMoreBtn');
  assert.ok(await page.locator('#batchDeleteBooksBtn').isVisible());
  assert.ok(await page.locator('#batchSwitchBooksBtn').isHidden());
  await tap('#batchDeleteBooksBtn');
  await page.locator('#confirmModal.is-open').waitFor();
  assert.ok(!await page.locator('#confirmOptCheck').isChecked());
  await page.keyboard.press('Escape');
  await page.locator('#confirmModal').waitFor({state:'hidden'});
  // Escape may dismiss the confirmation before the underlying sheet has finished.
  await page.locator('#shelfBatchMoreMenu').waitFor({state:'hidden'});
  assert.deepEqual(await page.evaluate(() => window.moreMotion), [true, false]);
  await tap('#batchGroupBooksBtn');
  assert.ok(await page.locator('#bookGroupsCheckList input').evaluate(el => el.indeterminate));
  await tap('#bookGroupsModal .grp-add');
  await page.fill('#bookNewGroupName','读书计划');
  await tap('#bookNewGroupBtn');
  assert.ok(await page.locator('#bookGroupsSecondary').isDisabled());
  assert.ok(await page.locator('#bookGroupsDone').isDisabled());
  releaseCreate();
  await page.locator('#bookGroupsCheckList [data-group-id="b"] input:checked').waitFor();
  assert.ok(await page.locator('#bookGroupsSecondary').isEnabled());
  assert.deepEqual(edits, [{action:'create',name:'读书计划'},
    {action:'set_membership',group:'b',ids:['b0','b12'],present:true}]);
  assert.deepEqual(items[0].groupIds,['a','b']);
  await tap('#bookGroupsModal footer button:last-child');
  assert.deepEqual(await page.evaluate(() => [S.shelfMultiMode,S.shelfSelectedIds]), [false,[]]);
  assert.ok(await page.locator('#shelfBatchActions').isHidden());
  await tap('#shelfGrid .shelf-folder[data-group-id="b"]');
  await tap('#shelfFolderSelect');
  await tap('#shelfPageAll');
  assert.deepEqual(await buttons(), ['分组','移出分组','标为读完','更多']);
  await tap('#batchMoreBtn');
  await page.goBack();
  await page.locator('#shelfBatchMoreMenu').waitFor({state:'hidden'});
  assert.ok(await page.locator('#shelfFolderModal.is-open').isVisible());
  await tap('#batchRemoveFromGroupBtn');
  await page.getByText('移出失败，请重试').waitFor();
  assert.deepEqual(await page.evaluate(() => [S.shelfMultiMode,S.shelfSelectedIds]), [true,['b0','b12']]);
  await tap('#batchRemoveFromGroupBtn');
  await page.waitForFunction(() => S.shelfSelectedIds.length === 0);
  assert.deepEqual(await page.evaluate(() => [S.shelfMultiMode,S.shelfGroupId,shelfFolderOpen()]), [false,'b',true]);
  assert.ok(await page.locator('#shelfBatchActions').isHidden());
  assert.ok(await page.locator('#shelfFolderGrid .empty').isVisible());
  assert.deepEqual(items[0].groupIds,['a']);
  assert.equal(items.length,13);
  assert.deepEqual(edits[2],{action:'set_membership',group:'b',ids:['b0','b12'],present:false});
});

test('同屏收纳与置顶、文件夹开合、组内筛选与全局搜索、详情保留位置', async t => {
  const { page, tab } = await openBox(t);
  const covers = [];
  await page.route('**/api/shelf/cover?*', route => {
    covers.push(new URL(route.request().url()).searchParams.get('file'));
    return route.fulfill({ contentType: 'image/svg+xml',
      body: '<svg xmlns="http://www.w3.org/2000/svg" width="80" height="120"><rect width="80" height="120" fill="navy"/></svg>' });
  });
  await tab(1);
  await page.waitForFunction(() => !S.shelfLoading && S.shelf.length === 2 && !finishTabMotion);
  await page.setViewportSize({ width: 320, height: 640 });
  await page.evaluate(() => {
    S.shelfGroups = [{ id: 'a', name: '长分组'.repeat(10), count: 2 },
      { id: 'b', name: '另一个组', count: 1 }, { id: 'c', name: '空组', count: 0 }];
    S.shelf = Array.from({ length: 13 }, (_, i) => ({
      id: 's' + i, name: '藏书' + i, author: '作者', isLocal: true, lastOpened: 13 - i,
      pinned: i === 0, groupIds: i === 0 ? ['a', 'b'] : i === 12 ? ['a'] : ['stale'],
      hasCover: i === 0 || i === 12, coverFile: i + '.png', progressPct: 18
    }));
    renderShelf();
  });
  await page.locator('.shelf-folder canvas').nth(1).waitFor();
  assert.equal(await page.locator('.folder-book:not(:has(canvas, img)) .shelf-art').count(), 1);
  assert.equal(await page.locator('#view1').evaluate(v => v.scrollWidth <= v.clientWidth), true);
  assert.equal(await page.locator('#shelfGrid > .shelf-item').count(), 14);
  assert.equal(await page.locator('#shelfGrid > .shelf-folder').count(), 3);
  assert.equal(await page.locator('#shelfGrid > [data-book-id="s12"]').count(), 0);
  const card = page.locator('#shelfGrid > [data-book-id]').first();
  assert.equal(await card.getAttribute('data-book-id'), 's0');
  const layout = () => page.evaluate(() => [document.getElementById('view1').scrollTop,
    document.getElementById('shelfGrid').offsetHeight, document.querySelectorAll('.shelf-item')[3].offsetTop]);
  const initial = await layout();
  await card.tap();
  await page.locator('#shelfDetail.is-open .detail-cover canvas').waitFor();
  assert.deepEqual(await layout(), initial);
  assert.deepEqual(covers, ['0.png']);
  await page.locator('#shelfMoreBtn').tap();
  await page.keyboard.press('Escape');
  assert.ok(await page.locator('#shelfDetail.is-open').isVisible());
  await page.goBack();
  await page.locator('#shelfDetail').waitFor({ state: 'hidden' });
  assert.deepEqual(await layout(), initial);
  const modal = page.locator('#shelfFolderModal');
  const closed = () => modal.waitFor({ state: 'hidden' });
  const contents = page.locator('#shelfFolderGrid .shelf-item');
  await page.evaluate(() => {
    window.foldTransitions = [];
    document.querySelector('#shelfFolderModal .modal-card').addEventListener('transitionrun', e => {
      if (e.target === e.currentTarget && e.propertyName === 'transform')
        window.foldTransitions.push(e.target.parentElement.classList.contains('is-open'));
    });
  });
  await page.locator('.shelf-folder[data-group-id="c"]').tap();
  assert.match(await page.locator('#shelfFolderGrid').innerText(), /暂无书籍/);
  await page.locator('#shelfFolderBack').tap();
  await closed();
  assert.deepEqual(await page.evaluate(() => window.foldTransitions), [true, false]);
  assert.deepEqual(await layout(), initial);
  const backgroundSearch = page.locator('#shelfFilterSlot input');
  const originalSearch = await backgroundSearch.boundingBox();
  await page.locator('.shelf-folder').first().tap();
  assert.equal(await contents.count(), 2);
  assert.deepEqual(await backgroundSearch.boundingBox(), originalSearch);
  assert.equal(await page.locator('#shelfSearch').count(), 1);
  assert.equal(await backgroundSearch.evaluate(el => !!el.closest('[inert]')), true);
  await page.locator('#shelfSearch').fill('藏书12');
  assert.equal(await backgroundSearch.inputValue(), '');
  assert.equal(await contents.count(), 1);
  await page.locator('#shelfTypeBtn').tap();
  await page.locator('#shelfTypeMenu button', { hasText: '在线' }).tap();
  assert.equal(await contents.count(), 0);
  await page.touchscreen.tap(5, 10);
  await closed();
  assert.deepEqual(await page.evaluate(() => [S.shelfGroupId, S.shelfPage, S.shelfFilter]), ['', 1, 'all']);
  assert.equal(await page.locator('#shelfSearch').inputValue(), '');
  assert.equal(await backgroundSearch.evaluate(el => !!el.closest('[inert]')), false);
  await page.locator('#shelfSearch').fill('藏书12');
  assert.equal(await card.getAttribute('data-book-id'), 's12');
  await page.locator('#shelfSearchClear').tap();
  await page.emulateMedia({ reducedMotion: 'reduce' });
  await page.locator('.shelf-folder').first().tap();
  assert.equal(await modal.evaluate(el => el.getAnimations({subtree:true}).filter(a => a.transitionProperty === 'transform').length), 0);
  await contents.first().tap();
  await page.locator('#shelfDetail.is-open').waitFor();
  await page.goBack();
  await page.locator('#shelfDetail').waitFor({ state: 'hidden' });
  assert.ok(await modal.isVisible());
  await page.locator('#shelfFolderSelect').tap();
  await contents.nth(1).tap();
  assert.deepEqual(await page.evaluate(() => S.shelfSelectedIds), ['s12']);
  assert.equal(await page.locator('#shelfFolderSelect').isVisible(), false);
  await page.evaluate(() => {
    S.shelf[12].groupIds = [];
    renderShelf();
  });
  assert.deepEqual(await page.evaluate(() => S.shelfSelectedIds), []);
  await page.locator('#shelfBatchDoneBtn').tap();
  await page.goBack();
  await closed();
  await page.evaluate(() => setShelfPage(1));
  assert.equal(await page.locator('#shelfGrid > [data-book-id="s12"]').count(), 1);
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

test('最近在读与阅读统计标题一致，章节不重复，封面、进度和摘录随书切换', async t => {
  const { page } = await openBox(t);
  await page.setViewportSize({ width: 320, height: 740 });
  const titleStyle = selector => page.locator(selector).evaluate(el => {
    const title = getComputedStyle(el), icon = getComputedStyle(el.querySelector('svg'));
    return [title.fontSize, title.fontWeight, title.color, title.gap, icon.width, icon.height, icon.stroke];
  });
  assert.deepEqual(await titleStyle('#readingHubCard .card-title'), await titleStyle('#readingStatsCard .card-title'));
  const book = {
    id: 'recent', name: '山海之间', author: '作者', chapterTitle: '第 5 章 · 山海之间',
    chapterIndex: 5, chapterTotal: 16, progressPct: 31, context: '摘录',
  };
  const render = data => page.evaluate(b => renderRecentBook(b), data);
  await render(book);
  assert.equal(await page.locator('#recentSub').innerText(), book.chapterTitle);
  assert.equal(await page.locator('#recentPct').innerText(), '31%');
  assert.equal(await page.locator('#recentQuote').innerText(), '摘录');
  assert.equal(await page.locator('#recentThumb').innerText(), book.name);
  await page.route('**/api/shelf/cover?file=test.png', route => route.fulfill({
    contentType: 'image/svg+xml', body: '<svg xmlns="http://www.w3.org/2000/svg" width="300" height="800"/>',
  }));
  await render({ ...book, name: '长书名'.repeat(20), author: '作者'.repeat(15), chapterTitle: '',
    hasCover: true, coverFile: 'test.png', context: '', finished: true });
  await page.locator('#recentThumb img').evaluate(img => img.decode());
  assert.ok(await page.locator('#recentThumb img').evaluate(img => img.clientHeight === img.parentElement.clientHeight));
  assert.ok(await page.locator('#readingHubCard').evaluate(el => el.scrollWidth <= el.clientWidth));
  assert.equal(await page.locator('#recentSub').innerText(), '第 5/16 章');
  assert.equal(await page.locator('#recentPct').innerText(), '已读完');
  assert.equal(await page.locator('#recentBar').evaluate(el => el.style.width), '100%');
  assert.ok(await page.locator('#recentQuote').isHidden());
  await render({ id: 'new', name: '新书' });
  assert.ok(await page.locator('#recentBarWrap').isHidden());
  assert.ok(await page.locator('#recentSub').isHidden());
  assert.equal(await page.locator('#recentThumb').innerText(), '新书');
  await render(null);
  assert.ok(await page.locator('#recentBookCard').isHidden());
  assert.ok(await page.locator('#recentEmptyRow').isVisible());
});

test('最近在读匹配单书累计时长，统计晚到、切书和同名记录不串时长', async t => {
  const { page } = await openBox(t);
  await page.waitForFunction(() => S.readingStats && !_statsReqLock);
  await page.setViewportSize({ width: 320, height: 740 });
  const duration = page.locator('#recentDuration');
  await page.evaluate(() => {
    S.status.recentBook = { id: 'b', name: '同名', author: '乙', progressPct: 31 };
    renderRecentBook(S.status.recentBook);
    S.readingStats = { ok: true, hasData: true, format: 'v2', totalSec: 50000, books: [
      { id: 'a', name: '同名', author: '甲', totalSec: 60 },
      { id: 'b', name: '同名', author: '乙', totalSec: 31140, recentSec: 90 },
    ] };
    renderReadingStatsCard();
  });
  assert.equal(await duration.innerText(), '累计 8 小时 39 分');
  assert.equal(await page.locator('#recentPct').innerText(), '31%');
  await page.evaluate(() => renderRecentBook({ id: 'import', name: '同名', author: '甲' }));
  assert.equal(await duration.innerText(), '累计 1 分钟');
  assert.ok(await page.locator('#recentBarWrap').isHidden());
  await page.evaluate(() => renderRecentBook({ id: 'other', name: '同名' }));
  assert.ok(await duration.isHidden());
  await page.evaluate(() => {
    S.readingStats.books[1].totalSec = 10000 * 3600 + 59 * 60;
    renderRecentBook({ ...S.status.recentBook, finished: true });
  });
  assert.ok(await page.locator('#readingHubCard').evaluate(el => el.scrollWidth <= el.clientWidth));
  assert.equal(await page.locator('#recentPct').innerText(), '已读完');
  await page.evaluate(() => {
    S.readingStats = { ok: true, hasData: false };
    renderReadingStatsCard();
  });
  assert.ok(await duration.isHidden());
});

test('打开阅读只响应主动操作，不重复启动，退出保留确认，离线和未安装不可启动', async t => {
  const { page, state } = await openBox(t);
  const button = page.locator('#heroLegadoOpenBtn');
  const posts = [];
  state.status = { legadoVersion: '0.7.1', legadoRunning: false };
  await page.route('**/api/legado/{start,stop}', async route => {
    const action = new URL(route.request().url()).pathname.split('/').pop();
    posts.push([route.request().method(), action]);
    state.status.legadoRunning = action === 'start';
    await route.fulfill({ json: { ok: true } });
  });
  await page.evaluate(() => refreshStatus());
  assert.equal(await button.innerText(), '打开阅读');
  assert.deepEqual(posts, []);
  await button.evaluate(btn => { btn.click(); btn.click(); });
  await page.waitForFunction(() => S.status.legadoRunning && !S.legadoCtrlState);
  assert.deepEqual(posts, [['POST', 'start']]);
  assert.equal(await button.innerText(), '退出阅读');
  assert.equal(await page.evaluate(() => S.tab), 0);
  await button.tap();
  await page.locator('#confirmModal button').first().tap();
  assert.equal(posts.length, 1);
  await button.tap();
  await page.locator('#confirmOkBtn').tap();
  await page.waitForFunction(() => !S.status.legadoRunning && !S.legadoCtrlState);
  assert.equal(await button.innerText(), '打开阅读');
  await page.evaluate(() => { markStatusOffline(); onHeroLegadoAction(); });
  assert.ok(await button.isDisabled());
  state.status.legadoVersion = '';
  await page.evaluate(() => refreshStatus());
  assert.ok(await button.isHidden());
  assert.deepEqual(posts, [['POST', 'start'], ['POST', 'stop']]);
});

test('阅读时长按选中周期过滤不足一分钟的柱和书目，短记录不转入未归属时长', async t => {
  const { page } = await openBox(t);
  await page.waitForFunction(() => !!S.readingStats && !_statsReqLock);
  await page.evaluate(() => {
    const days = values => values.map((sec, i) => ({ date: '2026121' + (4 + i), sec }));
    S.readingStats = {
      ok: true, format: 'v2', hasData: true, today: '20261217',
      daily: days([59, 119, 120, 60]), totalSec: 358, years: [{ year: 2026, sec: 358 }],
      books: [
        { id: 'a', name: '跨日', daily: days([59, 1]) },
        { id: 'b', name: '刚满', daily: days([0, 60]) },
        { id: 'c', name: '短时', daily: days([0, 58]) },
        { id: 'd', name: '半分钟', daily: days([0, 0, 30, 30]) },
        { id: 'e', name: '另一半', daily: days([0, 0, 30, 30]) },
      ],
    };
    renderReadingStatsCard();
    selectStatsBar(0);
  });
  const names = () => page.locator('#chartBooks .chart-book-name').allTextContents();
  const more = page.locator('#chartBooks .chart-book-more');
  assert.ok(await page.locator('#chartBars .is-selected .chart-bar.is-zero').count());
  assert.equal(await page.locator('.chart-readout-val').innerText(), '0 分钟');
  assert.ok(await page.locator('#chartBooks').isHidden());
  await page.evaluate(() => selectStatsBar(1));
  assert.deepEqual(await names(), ['刚满']);
  assert.equal(await more.count(), 0);
  await page.evaluate(() => selectStatsBar(2));
  assert.deepEqual(await names(), []);
  assert.match(await more.innerText(), /未归属书目时长\s*1 分钟/);
  await page.evaluate(() => selectStatsBar(3));
  assert.ok(await page.locator('#chartBooks').isHidden());
  for (const [mode, idx] of [['year', 2], ['total', 3]]) {
    await page.evaluate(([mode, idx]) => switchStatsChartMode(mode, idx), [mode, idx]);
    assert.deepEqual(await names(), ['跨日', '刚满', '半分钟', '另一半']);
    assert.match(await more.innerText(), /未归属书目时长\s*1 分钟/);
  }
  assert.deepEqual(await page.evaluate(() => S.readingStats.daily.map(d => d.sec)), [59, 119, 120, 60]);
});

test('阅读排行按当前范围过滤不足一分钟的书，过滤后再编号、分页', async t => {
  const { page } = await openBox(t);
  await page.waitForFunction(() => !!S.readingStats && !_statsReqLock);
  await page.setViewportSize({ width: 320, height: 740 });
  const rows = () => page.locator('#statsRankList .rank-row').evaluateAll(list => list.map(row => row.dataset.bookId));
  const books = [
    { id: 'previous', recentSec: 59, totalSec: 240 },
    { id: 'more', recentSec: 61, totalSec: 120 },
    { id: 'minute', recentSec: 60, totalSec: 60 },
    { id: 'short', recentSec: 59, totalSec: 59 },
  ];
  await page.evaluate(books => {
    S.readingStats = { ...S.readingStats, format: 'v2', hasData: true, books };
    renderReadingStatsCard();
  }, books);
  assert.deepEqual(await page.locator('#statsRichBody .stats-block-title').allTextContents(), ['阅读时长', '阅读排行']);
  assert.equal(await page.locator('.stats-block-title svg.ic-sm').count(), 2);
  assert.ok(await page.locator('.stats-block-head').evaluateAll(headers => headers.every(h =>
    h.firstElementChild.getBoundingClientRect().bottom > h.lastElementChild.getBoundingClientRect().top)));
  assert.deepEqual(await rows(), ['more', 'minute']);
  assert.deepEqual(await page.locator('#statsRankList .rank-no').allTextContents(), ['1', '2']);
  await page.evaluate(() => switchStatsRankMode('total', 1));
  assert.deepEqual(await rows(), ['previous', 'more', 'minute']);
  assert.deepEqual(await page.evaluate(() => S.readingStats.books), books);
  await page.evaluate(books => {
    S.readingStats = { books: [], topBooksRecent: books, topBooksTotal: books };
    renderStatsRank(S.readingStats);
  }, books);
  assert.deepEqual(await rows(), ['previous', 'more', 'minute']);
  await page.evaluate(() => switchStatsRankMode('recent', 0));
  assert.deepEqual(await rows(), ['more', 'minute']);
  await page.evaluate(() => {
    S.readingStats.books = Array.from({ length: 12 }, (_, i) => ({ id: String(i), recentSec: 59 + i }));
    renderStatsRank(S.readingStats);
  });
  assert.deepEqual(await rows(), ['11', '10', '9', '8', '7']);
  assert.equal(await page.locator('.rank-list-toggle').innerText(), '展开全部 11 本');
  await page.evaluate(() => toggleStatsRankShowAll());
  assert.deepEqual(await rows(), Array.from({ length: 11 }, (_, i) => String(11 - i)));
  await page.evaluate(() => renderStatsRank({ books: [{ id: 'short', recentSec: 59 }] }));
  assert.deepEqual(await rows(), []);
  assert.equal(await page.locator('.rank-list-toggle').count(), 0);
});

test('阅读日均与窄屏长时长，近30天按设备日期包含首尾且不混入无日期时长', async t => {
  const { page } = await openBox(t);
  await page.waitForFunction(() => !!S.readingStats && !_statsReqLock);
  await page.setViewportSize({ width: 320, height: 800 });
  await page.evaluate(() => {
    const daily = ['20260130', '20260131', '20260301', '20260302'].map(date => ({ date, sec: 60 }));
    S.readingStats = {
      ok: true, format: 'v2', hasData: true, today: '20260301', daily, totalSec: 123 * 3600 + 45 * 60,
      books: [{ id: 'span', daily, activeDays: 4, recentSec: 180, totalSec: 360 }],
    };
    renderReadingStatsCard();
    toggleRankBookDetail('span');
  });
  assert.equal(await page.locator('#mReadTotal').innerText(), '123时45分');
  assert.equal(await page.locator('.stats-kpi-l:has(+ #stAvg)').innerText(), '阅读日均');
  assert.equal(await page.locator('#statsRankSeg .active').innerText(), '近30天');
  assert.equal(await page.locator('.rank-sub').innerText(), '读过 2 天');
  assert.equal(await page.locator('.rank-dur').innerText(), '2 分钟');
  assert.match(await page.locator('.rank-detail-head').innerText(), /共读 2 天/);
  assert.deepEqual(await page.locator('.rank-day-date').allTextContents(), ['今日', '01-31 周六']);
  assert.equal(await page.locator('.rank-detail .chart-book-more').count(), 0);
  await page.evaluate(() => switchStatsRankMode('total', 1));
  assert.equal(await page.locator('.rank-day-date').count(), 4);
  assert.match(await page.locator('.rank-detail .chart-book-more').innerText(), /无日期历史时长.*2 分钟/s);
  for (const width of [320, 360, 390, 480]) {
    await page.setViewportSize({ width, height: 800 });
    assert.ok(await page.locator('#mReadTotal').evaluate(el => [123, 999, 1234, 10000].every(h => {
      el.innerHTML = fmtKpiReadingTimeHtml(h * 3600 + 59 * 60);
      return el.scrollWidth <= el.clientWidth;
    })), 'duration fits ' + width);
  }
});

test('历史周月年本地切换，闰月滑动和悬停同步选中柱、日期与书目', async t => {
  const { page, state } = await openBox(t);
  await page.waitForFunction(() => !!S.readingStats && !_statsReqLock);
  await page.evaluate(() => {
    const daily = ['20231231', '20240210', '20240229', '20240304'].map(date => ({ date, sec: 600 }));
    S.readingStats = {
      ok: true, format: 'v2', hasData: true, today: '20240304', daily, totalSec: 2400,
      books: daily.map(day => ({ name: day.date, id: day.date, daily: [day], totalSec: day.sec })),
    };
    renderReadingStatsCard();
  });
  const calls = () => state.calls.filter(p => p === '/api/reading-stats').length;
  const before = calls();
  const next = page.locator('#chartNext'), prev = page.locator('#chartPrev');
  const bars = page.locator('#chartBars');
  const check = async (index, date) => {
    assert.equal(await bars.locator('.is-selected').getAttribute('data-idx'), String(index));
    assert.equal(await page.locator('#chartBooks .chart-book-name').innerText(), date);
    assert.ok((await page.locator('#chartReadout').innerText()).replaceAll('-', '').startsWith(date));
  };
  assert.ok(await next.isDisabled());
  await prev.click();
  await check(3, '20240229');
  await next.click();
  await check(0, '20240304');
  await page.locator('#statsChartSeg button').nth(1).click();
  await prev.click();
  assert.equal(await bars.locator('.chart-col').count(), 29);
  await check(28, '20240229');
  await bars.locator('[data-idx="9"]').hover();
  await check(9, '20240210');
  await page.mouse.move(1, 1);
  await check(28, '20240229');

  const cdp = await page.context().newCDPSession(page);
  const box = await bars.boundingBox();
  const touch = (type, day) => cdp.send('Input.dispatchTouchEvent', { type, touchPoints: day ? [{
    x: box.x + box.width * (day - 0.5) / 29, y: box.y + box.height / 2,
  }] : [] });
  await touch('touchStart', 29);
  await touch('touchMove', 10);
  await check(9, '20240210');
  await touch('touchEnd');
  await check(9, '20240210');
  assert.equal(await page.evaluate(() => S.chartSelectedIdx), 9);
  await page.locator('#chartCurrent').click();
  await check(3, '20240304');
  assert.ok(await next.isDisabled());
  await page.locator('#statsChartSeg button').nth(2).click();
  await prev.click();
  assert.ok(await prev.isDisabled());
  assert.match(await page.locator('#chartReadout').innerText(), /2023年12月/);
  await page.locator('#statsChartSeg button').nth(3).click();
  assert.ok(await page.locator('#chartPeriod').isHidden());
  assert.equal(calls(), before);
});

test('阅读时长按自然周、自然月与自然年渲染并默认高亮今日/本月', async t => {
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
  // Move the actual pointer away so re-rendered bars cannot reactivate hover.
  await page.mouse.move(1, 1);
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

test('书架详情不介入进度冲突，手动同步后提示在 Kindle 开源阅读中处理', async t => {
  const {page, tab, state} = await openBox(t, {legacy:true});
  await page.setViewportSize({width:320, height:568});
  state.status.legadoVersion = '0.7.1';
  await page.reload();
  await page.waitForFunction(() => S.status?.legadoVersion === '0.7.1');
  const book = {id:'a'.repeat(32), name:'江南游记', author:'林青', source:'local-book', isLocal:true, syncConflict:true};
  await page.route('**/api/shelf', r => r.fulfill({json:{ok:true, items:[book], groups:[]}}));
  const calls = [];
  page.on('request', request => {
    const path = new URL(request.url()).pathname;
    if (path === '/api/reader/positions' || path === '/api/webdav/sync') calls.push(path);
  });
  await tab(1);
  await page.waitForFunction(() => !S.shelfLoading && !finishTabMotion);
  await page.locator('#view1 .shelf-item[data-book-id="' + book.id + '"]').first().tap();
  const detail = page.locator('#shelfDetail.is-open #shelfDetailBody');
  await detail.waitFor();
  assert.match(await detail.innerText(), /江南游记/);
  assert.doesNotMatch(await detail.innerText(), /检查同步位置|选择阅读位置|解决进度冲突/);
  assert.ok(await detail.evaluate(e => e.scrollWidth <= e.clientWidth + 1));
  await page.locator('#shelfDetailClose').tap();
  await detail.waitFor({state:'hidden'});
  assert.deepEqual(calls, []);

  const config = {configured:true, url:'https://dav.example.org', username:'reader', hasPassword:true};
  await page.route('**/api/webdav-config', r => r.fulfill({json:{ok:true, config}}));
  await page.route('**/api/webdav/sync', r => r.fulfill({json:{ok:true, result:{status:'synced', conflicts:2}}}));
  await tab(3);
  await page.locator('#mgmtTabSeg button').filter({hasText:'设置'}).tap();
  await page.locator('#webdavSettingRow').tap();
  await page.locator('#davManualSyncBtn').tap();
  const warning = page.locator('#toastWrap .toast.warn');
  await warning.waitFor();
  assert.match(await warning.innerText(), /2 本书有进度冲突.*Kindle.*开源阅读.*打开对应书籍/);
  assert.deepEqual(calls, ['/api/webdav/sync']);
});

test('0.7.0 UI 存储维护按组清理，手动检查标注并拦截过期修复', async t => {
  const {page, tab, state, refresh} = await openBox(t);
  const calls = [];
  const st = {ok:true, supported:true, backupReady:true, backupClearable:true, backupSource:'previous',
    backupGroups:{snapshots:2048, copies:1024, temporary:512}};
  await page.route('**/api/legado/storage', r => {
    if (r.request().method() === 'GET') return r.fulfill({json:st});
    calls.push(r.request().postDataJSON());
    delete st.backupGroups.copies;
    return r.fulfill({json:{ok:true, storage:st}});
  });
  await page.route('**/api/reader/repair', r => {
    const req = r.request().postDataJSON();
    calls.push(req);
    return req.id ? r.fulfill({status:409, json:{ok:false, error:'标注已变化'}}) :
      r.fulfill({json:{ok:true,rows:[{id:'one', name:'书名'.repeat(60), revision:'old', count:2}]}});
  });
  state.status.legadoVersion = '0.7.1';
  await tab(3);
  await page.locator('#mgmtTabSeg button').filter({hasText:'设置'}).tap();
  await refresh('刷新成功', '/api/settings/security');
  await page.setViewportSize({width:320,height:568});
  await page.locator('#legadoStorageRow').tap();
  await page.locator('#stRestoreBtn:enabled').waitFor();
  await page.locator('#stCleanupBtn').tap();
  assert.equal(await page.locator('#stBackupRows button').count(), 3);
  assert.equal(calls.length, 0);
  st.legadoRunning = true;
  await page.evaluate(() => loadLegadoStorage());
  assert.equal(await page.locator('#clear-copies').isDisabled(), true);
  assert.equal(await page.locator('#stClearCacheBtn').isDisabled(), true);
  st.legadoRunning = false;
  await page.evaluate(() => loadLegadoStorage());
  await page.locator('#clear-copies').tap();
  await page.locator('#confirmModal.is-open #confirmOkBtn').tap();
  await page.locator('#clear-copies').waitFor({state:'detached'});
  assert.deepEqual(calls, [{action:'clear_backup', group:'copies'}]);
  assert.equal(await page.locator('#stBackupRows button').count(), 2);
  await page.locator('#stBackBtn').tap();
  await page.locator('#stMarksBtn').tap();
  const fix = page.locator('#nativeMarkIssues button');
  await fix.waitFor();
  assert.ok(await page.locator('#nativeMarkIssues').evaluate(e => e.scrollWidth <= e.clientWidth + 1));
  await fix.tap();
  assert.equal(calls.length, 2);
  await page.locator('#confirmModal.is-open #confirmOkBtn').tap();
  await page.getByText('标注已变化', {exact:true}).waitFor();
  assert.deepEqual(calls.at(-1), {id:'one', revision:'old'});
  assert.equal(await fix.count(), 0);
  await page.locator('#stBackBtn').tap();
  await page.locator('#stRestoreBtn').tap();
  await page.locator('#confirmModal.is-open').waitFor();
  assert.match(await page.locator('#confirmDesc').innerText(), /上一份备份/);
});

test('词典与生词本切换不因加载收缩，保留筛选和滚动位置，重新打开会刷新', async t => {
  const { page, state, tab, ready } = await openBox(t);
  await page.setViewportSize({ width: 320, height: 690 });
  state.status.legadoVersion = '0.7.1';
  const packs = Array.from({ length: 12 }, (_, i) => ({ id: 'd' + i, name: '词典' + i, format: 'StarDict' }));
  await page.route('**/api/dictionary/native*', route => route.fulfill({ json: { ok: true, supported: true, items: packs } }));
  let reads = 0, release;
  const pending = new Promise(resolve => { release = resolve; });
  await page.route('**/api/vocabulary', async route => {
    reads++;
    await pending;
    if (reads === 2) return route.fulfill({ status: 500, json: { ok: false } });
    const items = Array.from({ length: reads === 1 ? 55 : 1 }, (_, i) => ({ term: 'vocab' + i, meaning: '释义' }));
    return route.fulfill({ json: { ok: true, items } });
  });
  await page.reload();
  await ready();
  await tab(3);
  await page.locator('#mgmtTabSeg button').nth(2).tap();
  const entry = page.locator('#dictSettingRow');
  assert.equal(await entry.locator('.settings-label').textContent(), '词典与生词本');
  await entry.tap();
  const card = page.locator('#dictModal .modal-card');
  const tabs = card.locator('#dictTabSeg button');
  const settled = () => page.waitForFunction(() =>
    document.querySelector('#dictModal.is-open .modal-card')?.getAnimations().length === 0);
  await card.locator('#dictNativeList .dict-pack-row').first().waitFor();
  await settled();
  assert.equal(await card.locator('h3').textContent(), '词典与生词本');
  const height = await card.evaluate(el => el.offsetHeight);
  await tabs.last().tap();
  await card.getByText('正在读取生词本…').waitFor();
  await settled();
  assert.equal(await card.evaluate(el => el.offsetHeight), height);
  await tabs.first().tap();
  await tabs.last().tap();
  release();
  const list = card.locator('#dictVocabList');
  await list.locator('.vocab-term').first().waitFor();
  await card.locator('#vocabSearchInput').fill('vocab');
  await card.locator('[data-status="review"]').tap();
  await list.evaluate(el => { el.scrollTop = 240; });
  await tabs.first().tap();
  await tabs.last().tap();
  await tabs.last().tap();
  assert.equal(await list.evaluate(el => el.scrollTop), 240);
  assert.equal(await card.locator('#vocabSearchInput').inputValue(), 'vocab');
  assert.equal(await card.locator('[data-status="review"]').getAttribute('aria-pressed'), 'true');
  assert.equal(reads, 1);

  await card.locator('[title="关闭"]').tap();
  await card.waitFor({ state: 'hidden' });
  await entry.tap();
  await list.getByText('重试').tap();
  await list.locator('.vocab-term').waitFor();
  await settled();
  assert.equal(reads, 3);
  assert.equal(await card.evaluate(el => el.offsetHeight), height);
  const motions = await card.evaluate(el => {
    const count = () => el.getAnimations().filter(a => a.effect.getKeyframes().some(k => k.height)).length;
    setDictTab('packs');
    const first = count();
    setDictTab('vocab');
    return [first, count()];
  });
  assert.equal(motions[0], 0);
  assert.equal(motions[1], 0);
});

test('0.7.0 UI 适配与移除回退后移动端布局无错乱或溢出', async t => {
  const { page, tab, state, refresh } = await openBox(t);

  // 1. 回退入口已移除
  assert.equal(await page.locator('#rollbackRow').count(), 0);
  assert.equal(await page.locator('#backupSelect').count(), 0);

  await page.route('**/api/legado/storage', route => {
    if (route.request().method() === 'POST') {
      return route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({
          ok: true,
          action: 'clear_backup',
          message: '已清理本机备份文件',
          storage: {
            ok: true,
            supported: true,
            legadoRunning: false,
            dataBytes: 12 * 1024 * 1024,
            cacheBytes: 4 * 1024 * 1024,
            metadataBytes: 1024 * 1024,
            backupReady: false,
            backupClearable: false,
            backupBytes: 0,
            backupModTime: 0,
            exports: [{ name: 'reading-notes.md', size: 2048, modTime: 1700000000 }],
          },
        }),
      });
    }
    return route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({
        ok: true,
        supported: true,
        legadoRunning: false,
        dataBytes: 12 * 1024 * 1024,
        cacheBytes: 4 * 1024 * 1024,
        metadataBytes: 1024 * 1024,
        backupReady: true,
        backupClearable: true,
        backupBytes: 8 * 1024 * 1024,
        backupModTime: 1700000000,
        exports: [{ name: 'reading-notes.md', size: 2048, modTime: 1700000000 }],
      }),
    });
  });
  await page.route('**/api/dictionary/native*', route => route.fulfill({
    status: 200,
    contentType: 'application/json',
    body: JSON.stringify({
      ok: true,
      supported: true,
      legadoRunning: false,
      items: [{ id: 'oxford', name: '牛津简明词典', format: 'StarDict', entries: 15000, preferred: true }],
      pendingFiles: [],
      inboxEntries: [
        { name: 'unknown', isDir: true, size: 4096 },
        { name: 'xiandaihanyucidian_fix.ifo', isDir: false, size: 189 },
      ],
    }),
  }));
  await page.route('**/api/vocabulary*', route => route.fulfill({
    status: 200,
    contentType: 'application/json',
    body: JSON.stringify({
      ok: true,
      items: [{ term: 'ephemeral', meaning: '短暂的；瞬息的', book: '江南游记', hits: 3 }],
    }),
  }));

  // 2. 低版本隐藏 0.7.0 入口；切至 0.7.0 后「存储与备份」位于「访问安全」紧上方
  await tab(3);
  await page.locator('#mgmtTabSeg button').filter({ hasText: '设置' }).tap();
  const hiddenBefore070 = await page.evaluate(() => ({
    storageHidden: document.getElementById('legadoStorageRow')?.style.display === 'none',
    dictHidden: document.getElementById('dictSettingRow')?.style.display === 'none',
  }));
  assert.equal(hiddenBefore070.storageHidden, true);
  assert.equal(hiddenBefore070.dictHidden, true);

  state.status.legadoVersion = '0.7.0';
  await refresh('刷新成功', '/api/settings/security');
  await page.locator('#legadoStorageRow').waitFor({ state: 'visible' });
  await page.locator('#dictSettingRow').waitFor({ state: 'visible' });
  assert.equal(await page.locator('#dictRowSummary').textContent(), '1 本');
  const orderOk = await page.evaluate(() => {
    const st = document.getElementById('legadoStorageRow');
    const sec = document.getElementById('securityCard');
    return !!(st && sec && (st.compareDocumentPosition(sec) & Node.DOCUMENT_POSITION_FOLLOWING));
  });
  assert.equal(orderOk, true);

  await page.locator('#legadoStorageRow').tap();
  await page.locator('#legadoStorageModal.is-open').waitFor();
  await page.waitForFunction(() => (document.getElementById('legadoExportsList')?.textContent || '').includes('reading-notes.md'));
  const storageMetrics = await page.evaluate(() => {
    const card = document.querySelector('#legadoStorageModal .modal-card');
    return {
      hasTime: (document.getElementById('legadoStorageStats')?.textContent || '').includes('备份于'),
      hasCleanup: !!document.getElementById('stCleanupBtn'),
      hasProgWrap: !!document.getElementById('legadoStorageProgWrap'),
      overflow: card.scrollWidth > card.clientWidth + 2 || card.getBoundingClientRect().height > window.innerHeight,
    };
  });
  assert.equal(storageMetrics.hasTime, true);
  assert.equal(storageMetrics.hasCleanup, true);
  assert.equal(storageMetrics.hasProgWrap, true);
  assert.equal(storageMetrics.overflow, false);
  assert.equal(await page.locator('#legadoStorageSummary').textContent(), '20.0 MB · 已备份');
  assert.equal(await page.locator('#stCleanup').isVisible(), false);
  await page.locator('#stCleanupBtn').tap();
  await page.locator('#stClearBackupBtn').tap();
  await page.locator('#confirmModal.is-open #confirmOkBtn').tap();
  await page.waitForFunction(() => document.getElementById('legadoStorageSummary')?.textContent === '12.0 MB · 未备份');
  assert.equal(await page.locator('#legadoStorageChip').textContent(), '12.0 MB');
  await page.locator('#legadoStorageModal .mini-btn[title="关闭"]').tap();
  await page.waitForFunction(() => !document.querySelector('#legadoStorageModal.is-open'));

  // 3. 词典与生词本（仅 0.7.0 原生词典 + 生词本，无老版控件）切换与滑块动画
  assert.equal(await page.locator('#dictPresetsSection').count(), 0);
  assert.equal(await page.locator('#dictRestoreBtn').count(), 0);
  assert.equal(await page.locator('#dictPacksList').count(), 0);
  await page.locator('#mgmtPane_settings #dictSettingRow').tap();
  await page.locator('#dictModal.is-open').waitFor();
  await page.locator('#dictTabSeg').waitFor({ state: 'visible' });
  await page.locator('#dictInboxSection').waitFor({ state: 'visible' });
  const inboxMetrics = await page.evaluate(() => {
    const sec = document.getElementById('dictInboxSection');
    const card = document.querySelector('#dictModal .modal-card');
    return {
      hasDirWarn: (sec?.textContent || '').includes('目录不支持'),
      delBtns: sec?.querySelectorAll('.mini-btn.del').length || 0,
      overflow: card.scrollWidth > card.clientWidth + 2 || card.getBoundingClientRect().height > window.innerHeight,
    };
  });
  assert.equal(inboxMetrics.hasDirWarn, true);
  assert.equal(inboxMetrics.delBtns, 2);
  assert.equal(inboxMetrics.overflow, false);

  // 正常已索引的常规文件在无异常/无待索引时不显示收件箱列表
  const inboxHiddenWhenClean = await page.evaluate(() => {
    S.dictIndexFailed = false;
    S.dictNativeStatus = {
      ok: true,
      supported: true,
      legadoRunning: false,
      items: [{ id: 'oxford', name: '牛津简明词典', format: 'StarDict', entries: 15000, preferred: true }],
      pendingFiles: [],
      inboxEntries: [{ name: 'xiandaihanyucidian_fix.ifo', isDir: false, size: 189 }],
    };
    renderDictNativeSection();
    return document.getElementById('dictInboxSection')?.style.display === 'none';
  });
  assert.equal(inboxHiddenWhenClean, true);

  await page.locator('#dictTabSeg button').filter({ hasText: '生词本' }).tap();
  await page.locator('#dictVocabPane').waitFor({ state: 'visible' });
  await page.locator('#dictVocabList .vocab-term').waitFor({ state: 'visible' });
  const dictVocabMetrics = await page.evaluate(() => {
    const ind = document.getElementById('dictSegInd');
    const card = document.querySelector('#dictModal .modal-card');
    const upBtn = document.getElementById('dictUploadBtn');
    const chip = document.getElementById('dictCountChip');
    return {
      transform: ind.style.transform,
      uploadHidden: upBtn.style.display === 'none',
      chipRemoved: chip === null,
      overflow: card.scrollWidth > card.clientWidth + 2,
      withinViewport: card.getBoundingClientRect().height <= window.innerHeight,
    };
  });
  assert.equal(dictVocabMetrics.transform, 'translateX(100%)');
  assert.equal(dictVocabMetrics.uploadHidden, true);
  assert.equal(dictVocabMetrics.chipRemoved, true);
  assert.equal(dictVocabMetrics.overflow, false);
  assert.equal(dictVocabMetrics.withinViewport, true);

  await page.locator('#dictTabSeg button').filter({ hasText: '词典' }).tap();
  await page.locator('#dictPacksPane').waitFor({ state: 'visible' });
  const dictPacksMetrics = await page.evaluate(() => {
    const ind = document.getElementById('dictSegInd');
    const upBtn = document.getElementById('dictUploadBtn');
    return {
      transform: ind.style.transform,
      uploadShown: upBtn.style.display !== 'none',
    };
  });
  assert.equal(dictPacksMetrics.transform, 'translateX(0%)');
  assert.equal(dictPacksMetrics.uploadShown, true);

  await page.locator('#dictModal .mini-btn[title="关闭"]').tap();
  await page.waitForFunction(() => !document.querySelector('#dictModal.is-open'));

  // 4. 书架分组置顶、单选分组与书籍更多菜单前移（不超出 420x860 视口）
  await tab(1);
  // 切页立即激活，等书架响应写入后再设置测试分组，避免被空分组覆盖。
  await page.waitForFunction(() => !S.shelfLoading && S.shelf.length >= 2);
  await page.evaluate(() => {
    S.status.legadoVersion = '0.7.0';
    S.shelfGroups = [
      { id: 'g1', name: '常用网文分组名称较长测试省略效果', count: 2, pinned: true },
      { id: 'g2', name: '随笔', count: 1, pinned: false },
    ];
    renderShelf();
    openShelfGroupsModal();
  });
  await page.locator('#shelfGroupsModal.is-open').waitFor();
  const grpMetrics = await page.evaluate(() => {
    const card = document.querySelector('#shelfGroupsModal .modal-card');
    const pinOn = [...card.querySelectorAll('.grp-label small')].filter(el => el.textContent.includes('置顶')).length;
    return { pinOn, overflow: card.scrollWidth > card.clientWidth + 2 };
  });
  assert.equal(grpMetrics.pinOn, 1);
  assert.equal(grpMetrics.overflow, false);
  const firstGroup = page.locator('#shelfGroupsManageList .grp-row').first();
  assert.equal(await firstGroup.locator('.grp-summary').evaluate(el => getComputedStyle(el).borderRadius), '14px');
  await firstGroup.locator('.grp-summary').tap();
  assert.ok(await firstGroup.getByText('取消置顶').isVisible());
  await firstGroup.locator('.bag-color[data-bag="mint"]').tap();
  assert.equal(await firstGroup.locator('.folder-pocket').getAttribute('data-bag'), 'mint');
  assert.equal(await page.locator('#shelfGrid [data-group-id="g1"] .folder-pocket').getAttribute('data-bag'), 'mint');
  await page.locator('#shelfGroupsManageList .grp-summary').last().tap();
  assert.ok(await firstGroup.locator('.grp-tools').isHidden());
  await page.locator('#shelfGroupsModal .mini-btn[title="关闭"]').tap();
  await page.waitForFunction(() => !document.querySelector('#shelfGroupsModal.is-open'));

  // 打开第二本书详情并弹出更多菜单验证「前移一位」与多选分组弹窗（0.7.1 方案 B）
  await page.locator('#view1 .shelf-item[data-book-id]').nth(1).tap();
  await page.locator('#shelfMoreBtn').tap();
  await page.locator('#shelfBookMoreMenu.is-open').waitFor();
  const menuMetrics = await page.evaluate(() => {
    const m = document.getElementById('shelfBookMoreMenu');
    const r = m.getBoundingClientRect();
    return {
      hasMovePrev: m.textContent.includes('前移一位'),
      hasRemoveFromGrp: m.textContent.includes('移出当前分组'),
      inViewport: r.left >= 0 && r.right <= window.innerWidth + 1 && r.top >= 0 && r.bottom <= window.innerHeight + 1,
    };
  });
  assert.equal(menuMetrics.hasMovePrev, true);
  assert.equal(menuMetrics.hasRemoveFromGrp, false);
  assert.equal(menuMetrics.inViewport, true);

  await page.evaluate(() => closeShelfBookMoreMenu());
  await page.locator('#shelfDetail button[title="调整分组"]').tap();
  await page.locator('#bookGroupsModal.is-open').waitFor();
  const bookGrpMetrics = await page.evaluate(() => {
    const card = document.querySelector('#bookGroupsModal .modal-card');
    return {
      radioCount: card.querySelectorAll('input[type="radio"]').length,
      checkboxCount: card.querySelectorAll('input[type="checkbox"]').length,
      overflow: card.scrollWidth > card.clientWidth + 2,
    };
  });
  assert.equal(bookGrpMetrics.radioCount, 0);
  assert.ok(bookGrpMetrics.checkboxCount >= 2);
  assert.equal(bookGrpMetrics.overflow, false);
  await page.locator('#bookGroupsModal .mini-btn[title="关闭"]').tap();
  await page.waitForFunction(() => !document.querySelector('#bookGroupsModal.is-visible'));

  // 分组筛选下，单书菜单与批量操作栏显示「移出当前分组」且词典上传支持 .syn
  const dictAccept = await page.locator('#dictNativeFileInput').getAttribute('accept');
  assert.ok(dictAccept && dictAccept.includes('.syn'));
  await page.evaluate(() => {
    if (S.shelf?.length) S.shelf[0].groupIds = ['g1'];
    setShelfGroupFilter('g1');
  });
  await page.locator('#view1 .shelf-item').first().tap();
  await page.locator('#shelfMoreBtn').tap();
  await page.locator('#shelfBookMoreMenu.is-open').waitFor();
  const inGroupHasRemove = await page.evaluate(() =>
    document.getElementById('shelfBookMoreMenu')?.textContent.includes('移出当前分组')
  );
  assert.equal(inGroupHasRemove, true);
  await page.evaluate(() => {
    closeShelfBookMoreMenu();
    toggleShelfMultiMode(false);
    S.shelfSelectedIds = [S.shelf[0].id];
    updateShelfBatchBar();
  });
  const batchRemoveVisible = await page.locator('#batchRemoveFromGroupBtn').isVisible();
  assert.equal(batchRemoveVisible, true);
  await page.evaluate(() => {
    toggleShelfMultiMode(true);
    setShelfGroupFilter('');
  });

  // 5. 书源链接订阅选项仅在 0.7.0+ 且输入 http(s) 链接时显示
  await page.evaluate(() => openSrcTextModal());
  await page.locator('#srcTextModal.is-open').waitFor();
  await page.locator('#srcTextInput').fill('https://example.com/sources.json');
  await page.locator('#srcSubscribeWrap').waitFor({ state: 'visible' });
  await page.locator('#srcTextInput').fill('[{"bookSourceUrl":"https://a.com"}]');
  await page.waitForFunction(() => document.getElementById('srcSubscribeWrap')?.style.display === 'none');
  const srcOverflow = await page.evaluate(() => {
    const card = document.querySelector('#srcTextModal .modal-card');
    return card.scrollWidth > card.clientWidth + 2;
  });
  assert.equal(srcOverflow, false);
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

test('旧版 WebView 的书架封面可点，详情和更新日志能在屏内打开和关闭', async t => {
  const { page, tab } = await openBox(t, { legacy: true });
  const checkDialog = async (modal, close) => {
    await page.locator(modal + '.is-open').waitFor();
    const bounds = await page.locator(modal).boundingBox();
    assert.deepEqual(bounds, { x: 0, y: 0, ...page.viewportSize() });
    await page.locator(close).tap();
    await page.locator(modal).waitFor({ state: 'hidden' });
  };
  await tab(1);
  const covers = page.locator('#shelfGrid .book-card .book-cover');
  for (const i of [0, 1]) {
    const cover = covers.nth(i);
    await cover.waitFor();
    const rect = await cover.boundingBox();
    assert.ok(Math.abs(rect.height - rect.width * 1.5) < 1);
    await cover.tap();
    await checkDialog('#shelfDetail', '#shelfDetailClose');
  }
  await tab(3);
  await page.locator('#mgmtTabSeg button', { hasText: '设置' }).tap();
  await page.route('**/api/release-notes?app=*', route => route.fulfill({ json: {
    ok: true, items: [{ version: '0.1.2', body: '早期版本说明' }],
  } }));
  for (const app of ['legado', 'box']) {
    await page.locator('[data-releases=' + app + ']').tap();
    await page.locator('#releaseSelect').tap();
    await page.locator('#releaseList button', { hasText: 'v0.1.2' }).tap();
    await page.locator('#releaseText', { hasText: '早期版本说明' }).waitFor();
    await checkDialog('#releaseModal', '#releaseClose');
  }
});

async function openReleases(t) {
  const box = await openBox(t);
  const { page, tab } = box;
  await tab(3);
  await page.locator('#mgmtTabSeg button', { hasText: '设置' }).tap();
  await page.locator('.release-link[data-releases=box]').waitFor();
  return box;
}

test('升级后保留日志，长内容独立滚动，切换版本可恢复原位置并离线回看', async t => {
  const { page, state } = await openReleases(t);
  const link = page.locator('[data-releases=legado]');
  const content = page.locator('#releaseBody');
  const notes = page.locator('#releaseText');
  const picker = page.locator('#releaseSelect');
  const modal = page.locator('#releaseModal');
  const close = async () => {
    await page.locator('#releaseClose').tap();
    await modal.waitFor({ state: 'hidden' });
  };
  let reads = 0;
  await page.route('**/api/release-notes?app=legado', route => {
    reads++;
    const long = '# Kindle-Legado 0.6.1 更新说明\n## 书架与云端\n' +
      '- **同步** <img src=x> 书架内容\n'.repeat(90) + '最后一条' + 'x'.repeat(180);
    return route.fulfill({ json: { ok: true, items: [
      { version: '0.7.0', date: '2026-12-15', body: '新版说明' },
      { version: '0.6.1', date: '2026-12-13', body: long },
      { version: '0.5.0', body: '历史说明' },
    ] } });
  });
  assert.ok(!state.calls.includes('/api/release-notes'));
  for (const width of [320, 350, 360, 375, 390, 412, 432, 600]) {
    await page.setViewportSize({ width, height: 740 });
    const fits = await page.evaluate(() => {
      for (const id of ['upLatestChip', 'selfUpLatestChip']) document.getElementById(id).style.display = 'inline-flex';
      const entries = [...document.querySelectorAll('#mgmtPane_settings .settings-row')].filter(row => row.offsetWidth);
      const first = entries[0].querySelector('.settings-ic').getBoundingClientRect();
      const labelX = entries[0].querySelector('.settings-label').getBoundingClientRect().left;
      if (!entries.every(row => {
        const icon = row.querySelector('.settings-ic');
        const rect = icon.getBoundingClientRect();
        return rect.width > 0 && rect.left === first.left && rect.width === first.width &&
          getComputedStyle(icon).backgroundColor !== 'rgba(0, 0, 0, 0)' &&
          row.querySelector('.settings-label').getBoundingClientRect().left === labelX;
      })) return false;
      return [...document.querySelectorAll('.release-row')].every(row => {
        const r = row.getBoundingClientRect();
        const l = row.querySelector('.release-link').getBoundingClientRect();
        const a = row.querySelector('.settings-row-r').getBoundingClientRect();
        const chip = row.querySelector('.chip').getBoundingClientRect();
        return row.scrollWidth <= row.clientWidth && a.right <= r.right && l.width > 0 &&
          chip.right <= a.left && (l.top >= a.bottom || l.right <= a.left);
      });
    });
    assert.ok(fits, 'update controls overlap at ' + width);
  }
  await page.setViewportSize({ width: 360, height: 720 });
  await link.tap();
  await notes.locator('.rn-h').waitFor();
  assert.equal(await notes.locator('.rn-h').count(), 1);
  assert.equal(await notes.locator('img').count(), 0);
  assert.equal(await page.locator('#releaseVersion').textContent(), 'v0.6.1');
  assert.ok(await page.locator('#releaseCurrent').isVisible());
  assert.ok(await content.evaluate(el => el.scrollWidth === el.clientWidth && el.scrollHeight > el.clientHeight * 3));
  await modal.evaluate(el => Promise.all(el.getAnimations({ subtree: true }).map(a => a.finished)));
  const before = await picker.boundingBox();
  const input = await page.context().newCDPSession(page);
  const touch = (type, y) => input.send('Input.dispatchTouchEvent', {
    type, touchPoints: y ? [{ x: 150, y }] : [],
  });
  await touch('touchStart', 600);
  for (const y of [560, 505, 450, 400, 350]) await touch('touchMove', y);
  await touch('touchEnd');
  await page.waitForFunction(() => document.getElementById('releaseBody').scrollTop > 50);
  await page.evaluate(() => new Promise(resolve => {
    const el = document.getElementById('releaseBody');
    let last = el.scrollTop, stable = 0;
    const tick = () => {
      if (el.scrollTop === last) {
        if (++stable >= 4) return resolve();
      } else {
        last = el.scrollTop;
        stable = 0;
      }
      requestAnimationFrame(tick);
    };
    requestAnimationFrame(tick);
  }));
  // Capture the position at the tap, before any trailing compositor scroll event.
  await picker.evaluate(el => el.addEventListener('click', () => {
    window.positionAtTap = document.getElementById('releaseBody').scrollTop;
  }, { capture: true, once: true }));
  await picker.tap();
  const position = await page.evaluate(() => window.positionAtTap);
  assert.ok(position > 50);
  assert.equal((await picker.boundingBox()).y, before.y);
  await page.locator('#releaseList button', { hasText: 'v0.5.0' }).tap();
  assert.equal(await notes.innerText(), '历史说明');
  assert.equal(await page.locator('#releaseCurrent').isVisible(), false);
  assert.equal(await page.locator('#releaseTop').isVisible(), false);
  await picker.tap();
  await page.locator('#releaseList button', { hasText: 'v0.6.1' }).tap();
  assert.equal(await content.evaluate(el => el.scrollTop), position);
  await page.locator('#releaseTop').tap();
  await page.waitForFunction(() => document.getElementById('releaseBody').scrollTop === 0);
  await close();
  await page.reload();
  await page.waitForFunction(() => S.authenticated && S.online && S.status?.legadoVersion);
  await page.locator('#navBar button').nth(3).tap();
  await page.locator('#mgmtTabSeg button', { hasText: '设置' }).tap();
  await page.evaluate(() => document.documentElement.classList.add('is-offline'));
  await link.tap();
  await notes.locator('.rn-h').waitFor();
  assert.equal(reads, 1);
  await close();
  await page.evaluate(() => document.documentElement.classList.remove('is-offline'));
  await page.evaluate(() => applySelfUpdateResult({
    hasUpdate: true, latestVersion: '99.0.0', downloadUrl: '/never-download', releaseNotes: '待升级版本说明',
  }, false));
  await page.locator('[data-releases=box]').tap();
  await page.waitForFunction(() => document.querySelectorAll('#releaseList button').length === 10);
  assert.equal(await page.locator('#releaseVersion').textContent(), 'v99.0.0');
  assert.equal(await notes.innerText(), '待升级版本说明');
  assert.ok(await page.locator('#releaseAvailable').isVisible());
  await picker.tap();
  await page.locator('#releaseList button', { hasText: '当前版本' }).tap();
  assert.equal(await page.locator('#releaseVersion').textContent(), 'v' + await page.evaluate(() => S.status.version));
  assert.ok(await notes.locator('.rn-h, strong').count() > 0);
  assert.ok(!(await notes.innerText()).includes('待升级版本说明'));
  await close();
  assert.equal(await page.locator('#selfUpNotes, #legadoRemoteNotes').count(), 0);
  assert.ok(await page.locator('#selfRemoteBtn').isVisible());
});

test('紧凑更新菜单保留本地选包和重新检查，新版说明优先于缓存，不重复检查', async t => {
  const { page } = await openReleases(t);
  await page.setViewportSize({ width: 320, height: 700 });
  for (const [prefix, app, path, version, input] of [
    ['up', 'legado', '**/api/legado/remote-check*', '0.7.0', 'upInput'],
    ['self', 'box', '**/api/self-update/check', '9.2.1', 'selfUpInput'],
  ]) {
    const button = name => page.locator('#' + prefix + name);
    const more = button('MoreBtn');
    const menu = button('UpdateMenu');
    const releases = page.locator('[data-releases=' + app + ']');
    let checks = 0;
    await page.route(path, route => route.fulfill({ json: {
      ok: true, hasUpdate: ++checks === 1, latestVersion: version, downloadUrl: '/never-download',
      releaseNotes: '## 新版改动\n- 新版说明 <img src=x>', assetSize: 5242880,
    } }));
    await page.evaluate(({ app, version }) => {
      const current = app === 'box' ? S.status.version : S.status.legadoVersion;
      localStorage.setItem('kd_release_notes_v1_' + app, JSON.stringify({
        saved: Date.now(), current, items: [{ version, body: '旧缓存' }, { version: current, body: '当前说明' }],
      }));
    }, { app, version });
    await more.tap();
    await button('UploadBtn').waitFor();
    assert.equal(await button('RecheckBtn').isVisible(), false);
    const [chooser] = await Promise.all([page.waitForEvent('filechooser'), button('UploadBtn').tap()]);
    assert.equal(await chooser.element().getAttribute('id'), input);
    await menu.waitFor({ state: 'hidden' });
    await button('CheckBtn').tap();
    await button('RemoteBtn').waitFor();
    assert.equal(await button('NextVer').innerText(), 'v' + version);
    await releases.tap();
    await page.locator('#releaseAvailable').waitFor();
    assert.equal(await page.locator('#releaseVersion').innerText(), 'v' + version);
    assert.match(await page.locator('#releaseSize').innerText(), /5\.0 MB/);
    assert.match(await page.locator('#releaseText').innerText(), /新版说明/);
    assert.equal(await page.locator('#releaseText img').count(), 0);
    assert.match(await page.evaluate(app => localStorage.getItem('kd_release_notes_v1_' + app), app), /新版说明/);
    await page.locator('#releaseSelect').tap();
    assert.equal(await page.locator('#releaseList button').count(), 2);
    await page.locator('#releaseList button', { hasText: '当前版本' }).tap();
    assert.equal(await page.locator('#releaseSize').isVisible(), false);
    assert.equal(await page.locator('#releaseText').innerText(), '当前说明');
    await page.locator('#releaseClose').tap();
    await page.locator('#releaseModal').waitFor({ state: 'hidden' });
    assert.equal(checks, 1);
    await more.tap();
    await button('RecheckBtn').waitFor();
    await menu.evaluate(el => Promise.allSettled(el.getAnimations().map(a => a.finished)));
    assert.ok(await menu.evaluate(el => [...el.children].every(b => {
      const r = b.getBoundingClientRect();
      return b.contains(document.elementFromPoint(r.x + r.width / 2, r.y + r.height / 2));
    })), prefix + ' menu covered');
    await page.keyboard.press('Escape');
    assert.equal(await more.getAttribute('aria-expanded'), 'false');
    await more.tap();
    await button('RecheckBtn').tap();
    await button('CheckBtn').waitFor();
    assert.equal(checks, 2);
    assert.equal(await button('NextVer').isVisible(), false);
    assert.equal(await menu.isVisible(), false);
  }
});

test('开源阅读运行中仍可查看新版，缺少说明时显示对应空态，本地升级后恢复当前版', async t => {
  const { page, state } = await openReleases(t);
  const link = page.locator('[data-releases=legado]');
  await page.route('**/api/release-notes?app=legado', route => route.fulfill({ json: {
    ok: true, items: [{ version: '0.6.1', body: '当前版原有说明' }],
  } }));
  state.status.legadoRunning = true;
  await page.evaluate(async () => {
    await refreshStatus();
    S.legadoRemote = { hasUpdate: true, latestVersion: '0.7.0', downloadUrl: '/never-download' };
    renderLegadoRemoteUI();
  });
  assert.equal(await page.locator('#sysLegadoRunningRow').count(), 0);
  assert.ok(await page.locator('#upRemoteBtn').isDisabled());
  await page.locator('#upMoreBtn').tap();
  assert.ok(await page.locator('#upUploadBtn').isDisabled());
  await page.keyboard.press('Escape');
  await page.locator('#upRemoteBtn').click({ force: true });
  await page.locator('#confirmModal.is-open.confirm-island').waitFor();
  assert.equal(await page.locator('#confirmOkBtn').innerText(), '退出开源阅读');
  await page.locator('#confirmModal .btn-soft').tap();
  await page.locator('#confirmModal').waitFor({ state: 'hidden' });
  await link.tap();
  await page.getByText('暂无此版本的更新日志').waitFor();
  assert.equal(await page.locator('#releaseVersion').innerText(), 'v0.7.0');
  assert.ok(await page.locator('#releaseAvailable').isVisible());
  await page.locator('#releaseSelect').tap();
  await page.locator('#releaseList button', { hasText: '当前版本' }).tap();
  assert.equal(await page.locator('#releaseText').innerText(), '当前版原有说明');
  await page.locator('#releaseClose').tap();
  await page.locator('#releaseModal').waitFor({ state: 'hidden' });
  state.status.legadoRunning = false;
  state.status.legadoVersion = '0.7.0';
  await page.evaluate(() => refreshStatus());
  assert.equal(await page.locator('#upNextVer').isVisible(), false);
  assert.ok(await page.locator('#upCheckBtn').isVisible());
  await link.tap();
  await page.locator('#releaseCurrent').waitFor();
  assert.equal(await page.locator('#releaseVersion').innerText(), 'v0.7.0');
  assert.equal(await page.locator('#releaseAvailable').isVisible(), false);
});

test('当前版本没有日志时不冒用新版，未安装时隐藏入口，取回失败可重试', async t => {
  const { page, state } = await openReleases(t);
  const link = page.locator('[data-releases=legado]');
  let failed = true;
  await page.route('**/api/release-notes?app=legado', route => failed ?
    route.fulfill({ status: 502, json: { ok: false } }) :
    route.fulfill({ json: { ok: true, items: [{ version: '0.7.0', body: '新版说明' }] } }));
  await link.tap();
  await page.locator('#releaseRetry').waitFor();
  failed = false;
  await page.locator('#releaseRetry').tap();
  await page.getByText('暂无此版本的更新日志').waitFor();
  await page.locator('#releaseSelect').tap();
  await page.locator('#releaseList button', { hasText: 'v0.7.0' }).tap();
  assert.equal(await page.locator('#releaseText').innerText(), '新版说明');
  await page.keyboard.press('Escape');
  await page.locator('#releaseModal').waitFor({ state: 'hidden' });
  state.status.legadoVersion = '';
  await page.evaluate(() => refreshStatus());
  assert.equal(await link.isVisible(), false);
});

test('测试版序号常显，空、短、长日志和版本列表自适应高度，切换与关闭动画完整', async t => {
  const { page, state, tab } = await openBox(t);
  const version = '4.5.0-release-notes-r151-20261215';
  state.status.version = version;
  await page.reload();
  await page.waitForFunction(v => S.status?.version === v, version);
  await tab(3);
  await page.locator('#mgmtTabSeg button', { hasText: '设置' }).tap();
  const link = page.locator('[data-releases=box]');
  const selector = page.locator('#releaseSelect');
  const modal = page.locator('#releaseModal');
  const body = page.locator('#releaseBody');
  const options = page.locator('#releaseList button');
  const settle = () => modal.evaluate(el => Promise.allSettled(
    el.getAnimations({ subtree: true }).map(a => a.finished)));
  const geometry = () => page.evaluate(() => ['releaseSelect', 'releaseClose', 'releaseBody'].map(id => {
    const { x, y, width, height } = document.getElementById(id).getBoundingClientRect();
    return [x, y, width, height];
  }));
  await page.route('**/api/release-notes?app=box', route => route.fulfill({ json: {
    ok: true, items: Array.from({ length: 10 }, (_, i) => ({
      version: '4.0.' + (10 - i), date: '2026-12-15', body: i === 0 ? '- 书架更新\n'.repeat(120) : '- 修复问题',
    })),
  } }));
  for (const width of [320, 360, 370, 380, 390, 406, 410, 440, 500, 600]) {
    await page.setViewportSize({ width, height: 740 });
    await page.evaluate(() => {
      applySelfUpdateResult({ hasUpdate: false, latestVersion: '4.5.0' }, false);
    });
    assert.equal(await page.locator('#selfCurVer').textContent(), 'v' + version);
    assert.equal(await page.locator('#selfCurVer .build-revision').innerText(), 'r151');
    for (const update of [false, true]) {
      if (update) await page.evaluate(() => applySelfUpdateResult({
        hasUpdate: true, latestVersion: '5.0.0', downloadUrl: '/never', assetSize: 5000000,
      }, false));
      assert.ok(await link.evaluate(el => {
        const row = el.closest('.release-row');
        const rect = sel => row.querySelector(sel).getBoundingClientRect();
        const badge = rect('.build-revision');
        const actions = rect('.settings-row-r');
        const controls = [...row.querySelectorAll('button.btn')].map(b => b.getBoundingClientRect()).filter(b => b.width);
        const versions = rect('.release-versions');
        const link = el.getBoundingClientRect();
        return row.scrollWidth <= row.clientWidth && row.offsetHeight === 68 && controls.length === 2 &&
          controls.every(b => b.height >= 36) && controls[0].right === controls[1].left &&
          badge.width > 0 && versions.right <= actions.left && link.right <= actions.left &&
          (link.right <= versions.left || link.left >= versions.right || link.top < versions.top) &&
          rect('.settings-label').right < actions.left && rect('.chip').right <= actions.left &&
          rect('.release-next').right <= actions.left;
      }), 'version / controls overlap at width ' + width + ', update=' + update);
      assert.equal(await page.locator('#selfNextVer').isVisible(), update);
      assert.equal(await page.locator('#selfRecheckBtn').isVisible(), false);
    }
  }
  await page.setViewportSize({ width: 390, height: 780 });
  await page.evaluate(() => applySelfUpdateResult({ hasUpdate: false, latestVersion: '4.5.0' }, false));
  await link.tap();
  await page.waitForFunction(() => document.querySelectorAll('#releaseList button').length === 10);
  await settle();
  assert.match(await selector.innerText(), /r151/);
  assert.ok((await body.innerText()).includes(version));
  const compact = await geometry();
  assert.ok(compact[2][3] >= 360, 'releaseBody height=' + compact[2][3]);
  const verifySheet = async () => {
    const rect = await modal.locator('.release-sheet').boundingBox();
    assert.ok(Math.abs(rect.y + rect.height - 780) < 1 && rect.height <= 780 * .92 + 1);
  };
  await verifySheet();
  for (const [index, long] of [[1, true], [2, false]]) {
    await selector.tap();
    await settle();
    assert.ok(await page.locator('#releaseList').evaluate(el => el.clientHeight >= 360));
    assert.match(await options.first().innerText(), /r151/);
    await options.nth(index).tap();
    assert.ok(await body.evaluate(el => el.getAnimations().some(a =>
      a.effect.getKeyframes().some(frame => frame.transform?.includes('translateX')))), 'animated change');
    await settle();
    await verifySheet();
    const current = await geometry();
    assert.ok(Math.abs(current[2][3] - compact[2][3]) < 2);
    assert.equal(current[0][0], compact[0][0]);
    assert.equal(await body.evaluate(el => el.scrollHeight > el.clientHeight), long);
  }
  await modal.evaluate(el => {
    window.sheetExit = [];
    for (const name of ['transitionstart', 'transitionend', 'transitioncancel']) {
      el.addEventListener(name, e => {
        if (e.target.matches('.release-sheet') && e.propertyName === 'transform') window.sheetExit.push(name);
      });
    }
  });
  await page.locator('#releaseClose').tap();
  await modal.waitFor({ state: 'hidden' });
  assert.deepEqual(await page.evaluate(() => window.sheetExit), ['transitionstart', 'transitionend']);
});

test('弹窗圆形关闭/无文字返回、底部上传主按钮、阅读导入精简及返回键逐层关闭', async t => {
  const { page, tab } = await openBox(t);
  await page.setViewportSize({ width: 390, height: 800 });
  await tab(3);
  await page.locator('#mgmtTabSeg button').nth(2).tap();

  // Dict & fonts upload moved to bottom primary bar with circular close buttons.
  await page.evaluate(() => openModal('dictModal'));
  await page.locator('#dictModal.is-open').waitFor();
  assert.equal(await page.locator('#dictModal').evaluate(el => el.classList.contains('is-mid-sheet')), true);
  assert.equal(await page.locator('#dictFooter #dictUploadBtn').count(), 1);
  assert.equal(await page.locator('#dictModal .mini-btn[title="关闭"]').evaluate(el => getComputedStyle(el).borderRadius), '50%');
  await page.goBack();
  await page.locator('#dictModal').waitFor({ state: 'hidden' });

  await page.evaluate(() => openModal('fontsModal'));
  await page.locator('#fontsModal.is-open').waitFor();
  assert.equal(await page.locator('#fontsModal').evaluate(el => el.classList.contains('is-fixed-sheet')), false);
  assert.ok(await page.locator('#fontsModal .modal-card').evaluate(el => el.offsetHeight) < 420);
  assert.equal(await page.locator('#fontsModal .modal-foot-full #fontUploadBtn').count(), 1);
  assert.equal(await page.locator('#fontsModal .mini-btn[title="关闭"]').evaluate(el => getComputedStyle(el).borderRadius), '50%');
  await page.goBack();
  await page.locator('#fontsModal').waitFor({ state: 'hidden' });

  await page.evaluate(() => openModal('cloudLibrary'));
  await page.locator('#cloudLibrary.is-open').waitFor();
  const cloudCheck = await page.locator('#cloudLibrary').evaluate(el => ({
    fixed: el.classList.contains('is-fixed-sheet'),
    mid: el.classList.contains('is-mid-sheet'),
    bf: getComputedStyle(el.querySelector('.modal-card')).backdropFilter,
  }));
  assert.equal(cloudCheck.fixed, true);
  assert.equal(cloudCheck.mid, false);
  assert.match(cloudCheck.bf, /blur\(24px\)/);
  await page.goBack();
  await page.locator('#cloudLibrary').waitFor({ state: 'hidden' });

  // Reading data import: no export JSON, no generic JSON, icon-only back, layer-by-layer goBack.
  await page.locator('#readingImportSettingRow').tap();
  await page.locator('#readingImportModal.is-open').waitFor();
  assert.equal(await page.locator('#riExportJsonBtn').count(), 0);
  assert.equal(await page.locator('#riView_generic').count(), 0);
  assert.equal(await page.locator('#riView_platforms').innerText().then(s => s.includes('通用 JSON')), false);
  await page.locator('#riView_platforms button.ri-platform-card').first().tap();
  await page.locator('#riView_weread').waitFor({ state: 'visible' });
  const backBtn = page.locator('#riView_weread .ri-back-btn');
  assert.equal((await backBtn.innerText()).trim(), '');
  assert.equal(await backBtn.evaluate(el => getComputedStyle(el).borderRadius), '50%');
  await page.goBack();
  await page.locator('#riView_platforms').waitFor({ state: 'visible' });
  assert.ok(await page.locator('#readingImportModal.is-open').isVisible());
  await page.goBack();
  await page.locator('#readingImportModal').waitFor({ state: 'hidden' });

  // Nested confirm modal closes first on back, leaving underlying modal open.
  await page.evaluate(() => { openModal('dictModal'); openConfirm('删除', '确定？', '删除', true); });
  await page.locator('#confirmModal.is-open').waitFor();
  await page.goBack();
  await page.locator('#confirmModal').waitFor({ state: 'hidden' });
  assert.ok(await page.locator('#dictModal.is-open').isVisible());
  await page.goBack();
  await page.locator('#dictModal').waitFor({ state: 'hidden' });
});

test('浏览器仅在手动扫描和菜单刷新时加强探测，未发现时标明上次地址', async t => {
  const { page, tab } = await openBox(t, { companion: false });
  const scans = [];
  await page.route('**/api/sync/config', route =>
    route.fulfill({ json: { ok: true, lanSyncEnabled: true } }));
  await page.route('**/api/sync/peers*', route => {
    const query = new URL(route.request().url()).search;
    scans.push(query);
    const peer = { deviceId: 'other', deviceName: 'Other', online: !!query,
      ip: query ? '172.20.10.9' : '192.168.0.5', port: 9527 };
    return route.fulfill({ json: { ok: true, peers: [peer] } });
  });
  await tab(3);
  await page.locator('#mgmtTabSeg button').filter({ hasText: '设置' }).tap();
  const list = page.locator('#syncPeersList');
  await list.getByText('未发现', { exact: true }).waitFor();
  assert.match(await list.innerText(), /上次地址 192\.168\.0\.5/);
  assert.ok(scans.length && scans.every(q => q === ''));
  scans.length = 0;
  await page.locator('#syncScanBtn').tap();
  await list.getByText(/172\.20\.10\.9/).waitFor();
  assert.doesNotMatch(await list.innerText(), /上次地址/);
  await page.locator('#connBtn').tap();
  await page.locator('#menuSwitchSec .menu-switch-scan').tap();
  await page.waitForFunction(() => !S.syncPeersScanning);
  assert.deepEqual(scans, ['?manual=1', '?manual=1']);
});

test('单书上传显示同步目标，区分重复、同名冲突、原书缺失和未知结果', async t => {
  const { page, tab } = await openBox(t);
  await tab(1);
  await page.waitForFunction(() => !S.shelfLoading && S.shelf.length === 2 && !finishTabMotion);
  await page.setViewportSize({ width: 320, height: 640 });
  await page.evaluate(() => {
    S.status.legadoVersion = '0.7.1';
    S.status.legadoRunning = false;
    S.syncCfg = { lanSyncEnabled: false };
    S.shelf = [{ id: 'local', name: '原书', isLocal: true, hasLocalFile: true }];
    renderShelf();
  });
  const target = 'dav.example.org · 阅读/books/';
  let response, uploads = 0;
  await page.route('**/api/android-books/upload', route => {
    assert.equal(route.request().method(), 'POST');
    assert.deepEqual(route.request().postDataJSON(), { id: 'local' });
    uploads++;
    return route.fulfill(response);
  });
  const toast = page.locator('#toastWrap .toast');
  const send = async (status, json, label, message, type) => {
    response = { status, json };
    const before = uploads;
    await page.locator('#shelfMoreBtn').tap();
    const item = page.locator('#shelfBookMoreMenu').getByRole('menuitem', { name: label });
    await item.tap();
    await page.waitForFunction(() => !L040.bookUploadBusy);
    assert.equal(uploads, before + 1);
    assert.match(await toast.innerText(), message);
    assert.equal((await toast.getAttribute('class')).replace('is-open', '').trim(), ('toast ' + type).trim());
    assert.ok(await toast.evaluate(node => node.scrollWidth <= node.clientWidth + 1));
  };
  await page.locator('#shelfGrid [data-book-id="local"]').first().tap();
  const external = '上传到WebDAV 同步书库';
  await send(200, { ok: true, target, result: { status: 'uploaded' } }, external,
    /已上传到 dav\.example\.org · 阅读\/books\//, 'ok');
  await send(200, { ok: true, target, result: { status: 'already_uploaded' } }, external, /已有相同文件，无需重复上传/, '');
  await send(409, { ok: false, target, result: { status: 'name_conflict' } }, external, /同名文件.*未覆盖/, 'warn');
  // Existing Kindle versions can return ok:true for all of these.
  for (const [status, msg] of [['original_missing', /找不到本地原书/], ['changed', /刷新书架/], ['other', /未能确认/]]) {
    await send(200, { ok: true, result: { status } }, external, msg, 'err');
  }
  await send(502, { ok: false, error: 'WebDAV 空间不足' }, external, /WebDAV 空间不足/, 'err');
  await page.evaluate(() => { S.syncCfg.lanSyncEnabled = true; });
  await send(200, { ok: true, target: 'Kindle 本机书库 · legado/books/', result: { status: 'uploaded' } },
    '上传到Kindle 本机书库', /已上传到 Kindle 本机书库 · legado\/books\//, 'ok');
  const before = uploads;
  await page.evaluate(() => Promise.all([uploadBookToAndroidWebDav('local'), uploadBookToAndroidWebDav('local')]));
  assert.equal(uploads, before + 1);
});

test('电池详情按需加载，充电功率、缺失读数、充满和续航随状态变化', async t => {
  const { page, tab } = await openBox(t);
  await tab(3);
  await page.locator('#deviceCard summary').tap();
  const requests = [];
  const now = 1800000000;
  const payload = {
    ok: true, currentLevel: 68, currentStatus: 'Charging', currentCharging: true,
    currentTempC: 29, currentVoltageMv: 3920, currentMa: 820, chargeStartAt: now - 2700, chargeStartLevel: 52,
    windowStart: now - 86400, windowEnd: now, samples: [
      { t: now - 86400, pct: 65 }, { t: now - 84000, pct: 64, reading: true },
      { t: now - 2700, pct: 52, charging: true }, { t: now, pct: 68, charging: true },
    ],
  };
  await page.route('**/api/battery/history?*', route => {
    requests.push(new URL(route.request().url()).searchParams.get('range'));
    return route.fulfill({ json: payload });
  });
  const apply = (status, current, level = 68) => page.evaluate(([batteryStatus, batteryCurrentMa, batteryLevel]) =>
    applyStatusData({ ...S.status, batteryStatus, batteryCurrentMa, batteryLevel, batteryVoltageMv: 3920 }, true),
    [status, current, level]);
  await apply('Charging', 820);
  const text = sel => page.locator(sel).innerText();
  assert.equal(await text('#batPower'), '3.21 W');
  assert.equal(requests.length, 0);
  await page.locator('#metricBatCard').tap();
  await page.locator('#batGraph path').first().waitFor();
  assert.deepEqual(requests, ['24h']);
  assert.match(await text('#batStats'), /45\s*分钟/);
  assert.match(await text('#batReadings'), /820\s*mA/);
  assert.match(await text('#batReadings'), /3\.92\s*V/);
  assert.match(await text('#batteryTrendModal .legend'), /无记录/);
  await page.locator('#batPlot').tap();
  assert.match(await text('#batBubble'), /无记录/);
  await page.locator('#batPlot').press('End');
  assert.match(await text('#batBubble'), /68%/);
  await apply('Charging', 0);
  assert.equal(await text('#batPower'), '0.00 W');
  await apply('Charging', null);
  assert.equal(await text('#batPower'), '');
  assert.match(await text('#batReadings'), /暂无读数/);
  await apply('Full', 820, 100);
  assert.equal(await text('#batteryTrendModal .pill'), '已充满');
  assert.equal(await page.isVisible('#batReadings'), false);
  await apply('Discharging', null);
  assert.equal(await text('#batteryTrendModal h3'), '续航统计');
  assert.ok(await page.isVisible('#batStats'));
  await apply('Charging', 820);
  assert.equal(await text('#batteryTrendModal h3'), '本次充电');
  assert.match(await text('#batStats'), /不足 1 分钟/);
  await apply('Discharging', null);
  assert.equal(requests.length, 1);
  await page.locator('#batteryTrendModal .close').tap();
  Object.assign(payload, { currentCharging: false, currentStatus: 'Discharging', hasChargeRecord: true,
    lastChargeLevel: 96, lastChargeAt: now - 91 * 3600 });
  await page.locator('#metricBatCard').tap();
  await page.locator('.useStats').waitFor();
  assert.match(await text('#batStats'), /9\.2/);
  await page.locator('#batRange button').last().tap();
  await page.locator('#batRange button:last-child[aria-pressed=true]').waitFor();
  assert.deepEqual(requests, ['24h', 'since_charge', '7d']);
  for (const width of [393, 320]) {
    await page.setViewportSize({ width, height: 650 });
    assert.ok(await page.locator('#batteryTrendModal .settings-modal-body').evaluate(el => el.scrollWidth <= el.clientWidth + 1));
  }
  Object.assign(payload, { lastChargeAt: now - 600, samples: [] });
  await page.locator('#batRange button').nth(1).tap();
  await page.getByText('电量记录不足，稍后再来看看').waitFor();
  assert.doesNotMatch(await text('#batStats'), /约/);
});

test('电池详情慢响应整帧打开，切换时保留图表，关闭不被迟到的请求打断', async t => {
  const { page, tab } = await openBox(t);
  await tab(3);
  await page.locator('#deviceCard summary').tap();
  await page.evaluate(() => applyStatusData({ ...S.status, batteryStatus: 'Discharging', batteryLevel: 68 }, true));
  const modal = page.locator('#batteryTrendModal');
  const card = page.locator('#metricBatCard');
  const range = page.locator('#batRange button');
  const history = /\/api\/battery\/history\?/;
  const pending = [];
  const routes = new EventEmitter();
  await page.route(history, route => {
    pending.push(route);
    routes.emit('history', route);
  });
  const request = async el => {
    const count = pending.length;
    // The request event can precede the route callback that populates pending.
    const next = once(routes, 'history', { signal: AbortSignal.timeout(8000) });
    const [[route], sent] = await Promise.all([next, page.waitForRequest(history), el.tap()]);
    assert.equal(route.request(), sent);
    assert.equal(pending.length, count + 1);
    return pending[count];
  };
  const reply = (route, pct) => route.fulfill({ json: {
    ok: true, currentLevel: 68, currentStatus: 'Discharging', currentCharging: false,
    windowStart: 1000, windowEnd: 5000, samples: [{ t: 1000, pct }, { t: 5000, pct: 68 }],
  } });
  const geometry = () => modal.evaluate(el => {
    const height = selector => el.querySelector(selector).offsetHeight;
    return [height('.modal-card'), height('#batPlot'), height('#batStats')];
  });
  const initial = await request(card);
  assert.equal(await modal.isVisible(), false);
  await page.evaluate(() => {
    const el = document.getElementById('batteryTrendModal');
    window.batOpening = new Promise(resolve => {
      const observer = new MutationObserver(() => {
        if (!el.classList.contains('is-visible')) return;
        observer.disconnect();
        resolve(!!el.querySelector('#batGraph path') && el.querySelector('#batStats').offsetHeight > 0);
      });
      observer.observe(el, { attributes: true, attributeFilter: ['class'] });
    });
  });
  await reply(initial, 70);
  assert.ok(await page.evaluate(() => window.batOpening));
  await page.locator('#batteryTrendModal.is-open').waitFor();
  const ready = await geometry();
  const previous = await page.locator('#batGraph').innerHTML();
  const week = await request(range.last());
  assert.equal(await range.first().getAttribute('aria-pressed'), 'true');
  assert.equal(await page.locator('#batGraph').innerHTML(), previous);
  assert.deepEqual(await geometry(), ready);
  await reply(week, 98);
  await page.locator('#batRange button:last-child[aria-pressed=true]').waitFor();
  assert.notEqual(await page.locator('#batGraph').innerHTML(), previous);
  assert.deepEqual(await geometry(), ready);
  await range.first().tap();
  assert.equal(await range.first().getAttribute('aria-pressed'), 'true');
  assert.equal(pending.length, 2);
  const stale = await request(range.nth(1));
  await modal.locator('.close').tap();
  await modal.waitFor({ state: 'hidden' });
  await reply(stale, 80);
  assert.equal(await modal.isVisible(), false);
  await page.emulateMedia({ reducedMotion: 'reduce' });
  const reopen = await request(card);
  await reply(reopen, 74);
  await page.locator('#batteryTrendModal.is-open').waitFor();
  assert.equal(await modal.locator('.modal-card').evaluate(el => el.getAnimations().length), 0);
  await page.keyboard.press('Escape');
  await modal.waitFor({ state: 'hidden' });
});

test('书夹颜色只迁移未设置分组，连续选色合并，旧响应不能覆盖新选择', async t => {
  const {page,tab} = await openBox(t);
  const device = await page.evaluate(() => _pageDeviceId || S.status.deviceId);
  assert.ok(device);
  const colors = {b:'rose'};
  const posts = [];
  await page.route('**/api/shelf', route => route.fulfill({json:{
    ok:true, bagDevice:device, bagColors:colors, supports040:true, items:[],
    groups:[{id:'a',name:'待读'},{id:'b',name:'读完'}]
  }}));
  let settle;
  const gate = new Promise(resolve => {settle=resolve;});
  await page.route('**/api/shelf/colors', async route => {
    const payload = route.request().postDataJSON();
    posts.push(payload);
    if (posts.length === 2) await gate;
    Object.assign(colors,payload.colors);
    for (const [id,color] of Object.entries(payload.legacy)) colors[id] ??= color;
    return route.fulfill({json:{ok:true,bagColors:colors}});
  });
  await page.evaluate(() => {
    for (const id of ['a','b']) writeBag(id,{color:'mint',order:[]});
  });
  await tab(1);
  const bag = id => page.locator('#shelfGrid [data-group-id="'+id+'"] .folder-pocket');
  await bag('a').waitFor();
  await page.waitForFunction(() => bagSync.revision === 1);
  assert.deepEqual(posts,[{device,legacy:{a:'mint'},colors:{}}]);
  assert.equal(await bag('b').getAttribute('data-bag'),'rose');
  await bag('a').tap();
  await page.locator('#shelfBagColor').tap();
  await page.evaluate(() => {
    for (const c of ['iris','clay','honey']) document.querySelector('#shelfBagPalette button[data-bag="'+c+'"]').click();
  });
  await page.waitForFunction(() => bagSync.saving);
  await page.locator('#shelfBagPalette button[data-bag=slate]').tap();
  settle();
  await page.waitForFunction(() => bagSync.revision === 3);
  assert.deepEqual(posts.slice(1).map(body => body.colors),[{a:'honey'},{a:'slate'}]);
  assert.equal(await bag('a').getAttribute('data-bag'),'slate');
  await page.evaluate(() => { localStorage.removeItem(bagStoreKey('a')); localStorage.removeItem(bagStoreKey('b')); });
  await page.goto(origin);
  await page.waitForFunction(() => S.authenticated && S.online);
  await tab(1);
  await page.waitForFunction(() => bagSync.colors.get('a') === 'slate');
  assert.equal(await bag('a').getAttribute('data-bag'),'slate');
  assert.equal(posts.length,3);
});

test('书夹沿原位淡入淡出，慢封面不闪出彩色占位，关闭保留原节点', async t => {
  const {page, tab} = await openBox(t);
  let release;
  const gate = new Promise(resolve => {release=resolve;});
  await page.route('**/api/shelf/cover?*', async route => {
    if (route.request().url().includes('slow')) await gate;
    await route.fulfill({contentType:'image/svg+xml',body:'<svg xmlns="http://www.w3.org/2000/svg" width="100" height="150"><rect width="100" height="150" fill="navy"/></svg>'});
  });
  await tab(1);
  await page.waitForFunction(() => S.shelf.length === 2 && !finishTabMotion);
  await page.evaluate(() => {
    S.shelfGroups=[{id:'g',name:'读完'}];
    S.shelf=Array.from({length:6},(_,i)=>({id:'b'+i,name:'书'+i,groupIds:['g'],hasCover:true,coverFile:i===5?'slow.png':i+'.png'}));
    renderShelf();
    window.anchorBefore=document.querySelector('#shelfGrid .folder-pocket');
    window.fades={card:[],backdrop:[]};
    folderModal.addEventListener('transitionrun',e=>{
      if ((e.target!==folderCard && e.target!==folderModal) || e.propertyName!=='opacity') return;
      const key=e.target===folderCard?'card':'backdrop';
      const effect=e.target.getAnimations().find(a=>a.transitionProperty==='opacity')?.effect;
      if (effect) window.fades[key].push(effect.getKeyframes().map(k=>Number(k.opacity)));
    });
  });
  await page.locator('#shelfGrid .folder-pocket').tap();
  const cover=page.locator('#shelfFolderGrid .book-cover').last();
  await page.waitForFunction(() => folderModal.classList.contains('is-open') && !folderCard.getAnimations().length);
  assert.equal(await cover.locator('.shelf-art').evaluate(el=>getComputedStyle(el).visibility),'hidden');
  release();
  await cover.locator('img.cover-ready').waitFor();
  await page.locator('#shelfFolderBack').tap();
  await page.locator('#shelfFolderModal').waitFor({state:'hidden'});
  assert.deepEqual(await page.evaluate(()=>window.fades),{card:[[0,1],[1,0]],backdrop:[[0,1],[1,0]]});
  assert.ok(await page.evaluate(()=>window.anchorBefore.isConnected));
  await page.locator('#shelfGrid .folder-pocket').tap();
  await page.evaluate(()=>closeShelfFolder());
  await page.locator('#shelfFolderModal').waitFor({state:'hidden'});
  assert.equal(await page.locator('#shelfFilterSlot #shelfSearch').count(),1);
});

test('独立浏览器直接显示概览与无角标的三列书架', async t => {
  const {page, tab} = await openBox(t, {companion:false});
  assert.equal(await page.locator('#navBar .nav-btn').first().innerText(), '概览');
  assert.equal(await page.locator('#navBar .nav-needle').count(), 1);
  await tab(1);
  await page.waitForFunction(() => S.shelf.length === 2 && !finishTabMotion);
  await page.evaluate(() => {
    Object.assign(S.shelf[0], {pinned:true, unreadChapters:3, progressPct:42});
    renderShelf();
  });
  assert.equal(await page.locator('#shelfGrid .book-cover-pills, #shelfGrid .book-prog, #shelfGrid .book-pill').count(), 0);
  assert.equal(await page.locator('#shelfGrid .book-author strong').first().innerText(), '42%');
  const card = page.locator('#shelfGrid .book-cover').first();
  const bounds = await card.boundingBox();
  assert.ok(Math.abs(bounds.height - bounds.width * 1.5) < 1);
  assert.equal(await page.locator('#shelfGrid').evaluate(el => getComputedStyle(el).gridTemplateColumns.split(' ').length), 3);
  assert.equal(await page.locator('#view1 > .stack > .card').first().evaluate(el => getComputedStyle(el).boxShadow), 'none');
});

test('LegadoBox 手机版收到外壳颜色和连接变化，网页负责显示', async t => {
  const { page } = await openBox(t);
  const result = await page.evaluate(() => {
    const colors = [];
    window.LegadoCompanion = {syncShellColor: value => colors.push(value)};
    window.onCompanionPageReady(48, 24, 'kt6', 'matcha');
    window.onCompanionPageReady(48, 24, 'kt6', '');
    window.onCompanionConnection(false);
    return [colors, loadShowcaseAppearanceStore().byProfile.kt6.colorId, S.online,
      document.getElementById('connText').textContent, document.documentElement.classList.contains('is-offline')];
  });
  assert.deepEqual(result, [['matcha', 'matcha'], 'matcha', false, '离线', true]);
});

test('LegadoBox 手机版系统栏安全区覆盖书架、下拉刷新和书夹遮罩', async t => {
  const {page, tab, pull} = await openBox(t);
  await tab(1);
  await page.waitForFunction(() => S.shelf.length === 2 && !finishTabMotion);
  const box = selector => page.locator(selector).first().boundingBox();
  const baseline = await box('.shell .topbar');
  await page.evaluate(() => {
    window.onCompanionPageReady(48, 24, '', '');
    S.shelfGroups = [{id:'g', name:'读完'}];
    S.shelf[0].groupIds = ['g'];
    renderShelf();
  });
  assert.equal((await box('.shell')).y,0);
  const topbarBox = await box('.shell .topbar');
  assert.equal(topbarBox.y,baseline.y+48);
  assert.ok((await box('#ptrBg')).y >= topbarBox.y + topbarBox.height);
  assert.equal((await box('#ptrBg')).y, (await box('main.views')).y);
  const nav = await box('.nav-wrap');
  assert.ok(nav.y+nav.height <= 860-24);
  await page.locator('.shelf-folder').tap();
  const overlay = await box('#shelfFolderModal');
  assert.equal(overlay.y,0);
  assert.equal(overlay.height,860);
  await page.locator('#shelfFolderBack').tap();
  await page.locator('#shelfFolderModal').waitFor({state:'hidden'});
  await page.evaluate(() => window.onCompanionInsets(24, 24));
  assert.equal((await box('.shell .topbar')).y,baseline.y+24);
  await page.evaluate(() => window.onCompanionInsets(48, 24));
  const viewsTopBefore = (await box('main.views')).y;
  await pull();
  await page.waitForSelector('.shell.is-ptr-refreshing:not(.is-ptr-snap)');
  assert.equal((await box('.shell')).y, 0);
  assert.equal((await box('.shell .topbar')).y, baseline.y + 48);
  assert.equal((await box('main.views')).y, viewsTopBefore + 64);
  // The indicator ignores pointer events. Make it hittable to test actual occlusion.
  assert.equal(await page.evaluate(() => {
    const bg = document.querySelector('#ptrBg');
    bg.style.pointerEvents = 'auto';
    const visible = ['#ptrText', '.ptr-ring'].every(selector => {
      const r = bg.querySelector(selector).getBoundingClientRect();
      return [r.top + 1, r.bottom - 1].every(y => bg.contains(document.elementFromPoint(r.x + r.width / 2, y)));
    });
    bg.style.pointerEvents = '';
    return visible;
  }), true);
});

test('常规手机浏览器页签忽略顶部安全区环境变量，独立模式和伴侣端保留', async t => {
  const { page } = await openBox(t, { companion: false });
  const cssRule = await page.evaluate(() => {
    const matched = [];
    for (const sheet of document.styleSheets) {
      let rules;
      try { rules = sheet.cssRules; } catch { continue; }
      for (const rule of rules) {
        if (rule.selectorText === ':root' && rule.style.getPropertyValue('--safe-top')) {
          matched.push(rule.style.getPropertyValue('--safe-top').trim());
        }
        if (rule.cssText && rule.cssText.includes('display-mode: standalone')) {
          matched.push('standalone-media');
        }
        if (rule.selectorText === 'html:fullscreen') {
          matched.push('fullscreen-separate');
        }
      }
    }
    return {
      safeTop: getComputedStyle(document.documentElement).getPropertyValue('--safe-top').trim(),
      matched,
      hasCompanion: document.documentElement.classList.contains('companion'),
      hasStandalone: document.documentElement.classList.contains('is-standalone'),
    };
  });
  assert.equal(cssRule.hasCompanion, false);
  assert.equal(cssRule.hasStandalone, false);
  assert.equal(cssRule.safeTop, '0px');
  assert.equal(cssRule.matched[0], 'var(--companion-safe-top, 0px)');
  assert.ok(cssRule.matched.includes('standalone-media'));
  assert.ok(cssRule.matched.includes('fullscreen-separate'));
});

test('网页书架按 Kindle 排序模式和分组混排规则对齐', async t => {
  const { page, tab } = await openBox(t, { companion: false });
  await tab(1);
  await page.waitForFunction(() => !S.shelfLoading && S.shelf.length === 2 && !finishTabMotion);
  const result = await page.evaluate(() => {
    S.shelfGroups = [
      { id: 'gp', name: '置顶组', pinned: true, manualRank: 5 },
      { id: 'ga', name: '甲组', pinned: false, manualRank: 1 },
      { id: 'ge', name: '空组', pinned: false, manualRank: 2 },
    ];
    S.shelf = [
      { id: 'b_pin', name: '置顶书', isLocal: true, lastOpened: 10, pinned: true, recentOrder: 5, manualRank: 9 },
      { id: 'b_new', name: 'Z最新', isLocal: true, lastOpened: 500, recentOrder: 1, manualRank: 4 },
      { id: 'b_grp', name: 'B组内', isLocal: true, lastOpened: 400, recentOrder: 2, groupIds: ['ga'], manualRank: 6 },
      { id: 'b_t1', name: 'C同时间先', isLocal: true, lastOpened: 300, recentOrder: 3, manualRank: 3 },
      { id: 'b_t2', name: 'A同时间后', isLocal: true, lastOpened: 300, recentOrder: 4, manualRank: 7 },
    ];
    const orderFor = mode => {
      S.shelfOrder = mode;
      return getShelfPageState().list.map(it => it.group ? 'g:' + it.group.id : 'b:' + it.id);
    };
    return {
      recent: orderFor('recent'),
      title: orderFor('title'),
      manual: orderFor('manual'),
    };
  });
  assert.deepEqual(result.recent, ['g:gp', 'b:b_pin', 'b:b_new', 'g:ga', 'b:b_t1', 'b:b_t2', 'g:ge']);
  assert.deepEqual(result.title, ['g:gp', 'b:b_pin', 'b:b_t2', 'b:b_t1', 'b:b_new', 'g:ga', 'g:ge']);
  assert.deepEqual(result.manual, ['g:gp', 'b:b_pin', 'g:ga', 'g:ge', 'b:b_t1', 'b:b_new', 'b:b_t2']);
});

test('局域网同步逐台列出所有失败文件，长路径可滚动且按纯文本显示', async t => {
  const { page } = await openBox(t);
  await page.setViewportSize({ width: 320, height: 568 });
  const files = ['reading_stats_v1.json', 'annotations_v1.json', 'a'.repeat(190) + '.json'];
  await page.route('**/api/sync/run', route => route.fulfill({ json: {
    ok: false, syncedPeers: 1, outcomes: [
      { deviceName: '成功设备', ok: true },
      { deviceName: '设备甲', ok: false, error: files.map(f => 'kindle-legado/legado/' + f + '：冲突').join('\n') },
      { deviceName: '设备乙<img>', ok: false, error: '文件缺失' }
    ]
  }}));
  await page.evaluate(() => runSyncAllPeers());
  const desc = page.locator('#confirmDesc span');
  const msg = await desc.innerText();
  for (const s of [...files, '设备甲', '设备乙<img>', '文件缺失']) assert.ok(msg.includes(s));
  assert.ok(!msg.includes('成功设备'));
  assert.equal(await desc.locator('img').count(), 0);
  assert.ok(await desc.evaluate(el => el.scrollWidth <= el.clientWidth && el.scrollHeight > el.clientHeight));
  await page.locator('#confirmOkBtn').tap();
  await page.locator('#confirmModal').waitFor({ state: 'hidden' });
  await page.evaluate(() => openConfirm('下一次操作', '普通确认', '继续', false));
  assert.equal(await page.locator('#confirmDesc').innerText(), '普通确认');
  await page.locator('#confirmModal .btn-soft').tap();
});

test('局域网同步保留各自排序时提示成功，其他设备失败仍逐台说明', async t => {
  const { page } = await openBox(t);
  const kept = { deviceName: '设备甲', ok: true, keptShelfOrder: true };
  const other = { deviceName: '设备乙', ok: true, summary: '进度已同步' };
  let outcomes = [kept];
  await page.route('**/api/sync/run', route => route.fulfill({ json: {
    ok: outcomes.every(o => o.ok), syncedPeers: outcomes.filter(o => o.ok).length, outcomes
  }}));
  for (outcomes of [[kept], [kept, other], [other]]) {
    await page.evaluate(() => runSyncAllPeers());
    const toast = page.locator('#toastWrap .toast');
    if (outcomes.includes(kept)) {
      assert.equal(await toast.innerText(), '同步完成，已保留各自的书架排序');
      assert.match(await toast.getAttribute('class'), /\bok\b/);
    } else {
      assert.equal(await toast.innerText(), '设备乙：进度已同步');
    }
  }
  outcomes = [kept, { ...other, ok: false, error: '文件缺失' }];
  await page.evaluate(() => runSyncAllPeers());
  const msg = await page.locator('#confirmDesc span').innerText();
  assert.match(msg, /设备乙\n文件缺失/);
  assert.match(msg, /设备甲\n已同步，书架排序有冲突，已各自保留/);
});

test('局域网同步流式进度、重复点击和取消在窄屏可用', async t => {
  const { page, tab } = await openBox(t);
  await page.setViewportSize({ width: 320, height: 568 });
  await tab(3);
  await page.locator('#mgmtTabSeg button', { hasText: '设置' }).tap();
  await page.locator('#webdavSettingRow').waitFor();
  await page.evaluate(() => {
    S.syncCfg = { lanSyncEnabled: true };
    S.syncPeers = [{ deviceId: 'K', deviceName: 'Kindle', ip: 'local', online: true }];
    syncWebdavReadonlyState();
    renderSyncPeers();
    const original = window.fetch;
    window.syncRequests = 0;
    window.fetch = (url, options) => {
      if (url !== '/api/sync/run') return original(url, options);
      window.syncRequests++;
      const event = { phase: '传输', peer: 2, peers: 3, done: 12, files: 93, bytes: 1048576, total: 2097152 };
      const bytes = new TextEncoder().encode(JSON.stringify(event) + '\n');
      const stream = new ReadableStream({ start(controller) {
        controller.enqueue(bytes.slice(0, 12));
        controller.enqueue(bytes.slice(12));
        options.signal.addEventListener('abort', () => {
          window.cancelledSync = true;
          controller.error(new DOMException('cancel', 'AbortError'));
        });
      }});
      return Promise.resolve(new Response(stream, { headers: { 'Content-Type': options.headers.Accept } }));
    };
  });
  await page.locator('#syncAllPeersBtn').tap();
  await page.locator('#lanRunStatus', { hasText: '12/93' }).waitFor();
  assert.match(await page.locator('#lanRunStatus').innerText(), /设备 2\/3.*1\.0 MB \/ 2\.0 MB/);
  assert.equal(await page.locator('#lanRunMeter').evaluate(el => el.position), 0.5);
  assert.equal(await page.locator('#syncAllPeersBtn').isDisabled(), true);
  assert.ok(await page.locator('#lanRunProgress').evaluate(el => el.scrollWidth <= el.clientWidth));
  await page.evaluate(() => runSyncAllPeers());
  assert.equal(await page.evaluate(() => window.syncRequests), 1);
  await page.locator('#lanRunCancel').tap();
  await page.locator('#lanRunProgress').waitFor({ state: 'hidden' });
  assert.equal(await page.evaluate(() => window.cancelledSync), true);
  assert.equal(await page.locator('#syncAllPeersBtn').isEnabled(), true);
});

test('局域网同步收到多条消息或连接提前结束时正确区分结果', async t => {
  const { page } = await openBox(t);
  const result = await page.evaluate(async () => {
    const response = data => new Response(data, { headers: { 'Content-Type': 'application/x-ndjson' } });
    const line = '{"phase":"检查冲突"}\n';
    const ok = await readSyncResult(response(line + '{"ok":true,"syncedPeers":2}\n'));
    const fail = await readSyncResult(response(line + '{"ok":false,"status":401}'));
    const truncated = await readSyncResult(response(line)).catch(error => error.message);
    return [ok.syncedPeers, fail.status, truncated];
  });
  assert.deepEqual(result, [2, 401, '同步连接中断，请重试']);
});

test('书架多选仅为选中的旧版书籍补同步信息', async t => {
  const {page, tab} = await openBox(t);
  await tab(1);
  await page.waitForFunction(() => !S.shelfLoading && S.shelf.length === 2 && !finishTabMotion);
  await page.setViewportSize({width:320,height:640});
  const calls = [];
  await page.route('**/api/shelf/batch', async route => {
    calls.push(route.request().postDataJSON());
    await route.fulfill({json:{ok:true, queued:1}});
  });
  await page.locator('#shelfTypeBtn').tap();
  await page.locator('#shelfMoreMultiItem').tap();
  const card = page.locator('#shelfGrid [data-book-id]').first();
  const id = await card.getAttribute('data-book-id');
  await card.tap();
  await page.locator('#batchMoreBtn').tap();
  await page.locator('#batchSyncInfoBtn').tap();
  await page.locator('#confirmModal.is-open').waitFor();
  assert.match(await page.locator('#confirmDesc').textContent(), /不上传原书/);
  assert.deepEqual(calls, []);
  await page.locator('#confirmOkBtn').tap();
  await page.waitForFunction(() => !S.shelfMultiMode);
  assert.deepEqual(calls, [{action:'sync-info',ids:[id]}]);
});

test('局域网书库检查仅手动触发，分类安全显示并可取消', async t => {
  const { page, tab } = await openBox(t);
  await page.setViewportSize({ width: 320, height: 568 });
  await tab(3);
  await page.locator('#mgmtTabSeg button', { hasText: '设置' }).tap();
  await page.locator('#webdavSettingRow').waitFor();
  await page.evaluate(() => {
    S.syncCfg = { lanSyncEnabled: true };
    S.syncPeers = [];
    syncWebdavReadonlyState();
    renderSyncPeers();
    const original = window.fetch;
    window.libraryChecks = 0;
    window.fetch = (url, options) => {
      if (url !== '/api/sync/library-check') return original(url, options);
      if (++window.libraryChecks > 1) return new Promise((resolve, reject) => {
        options.signal.addEventListener('abort', () => reject(new DOMException('cancel', 'AbortError')));
      });
      const report = { books: ['local', 'store', 'part', 'missing', 'unknown'].map(source => ({
        name: '<img>' + 'x'.repeat(160), source
      })), incomplete: true };
      return Promise.resolve(new Response(JSON.stringify({ ok: true, report }) + '\n',
        { headers: { 'Content-Type': options.headers.Accept } }));
    };
  });
  await page.locator('#lanCheckPanel > summary').tap();
  assert.equal(await page.evaluate(() => window.libraryChecks), 0);
  const button = page.locator('#lanCheckBtn');
  await button.tap();
  const result = page.locator('#lanCheckResult');
  await result.locator('summary', { hasText: '暂存文件可恢复' }).tap();
  assert.equal(await result.locator('summary').count(), 5);
  assert.equal(await result.locator('img').count(), 0);
  assert.ok((await result.innerText()).includes('<img>'));
  assert.ok(await result.evaluate(el => el.scrollWidth <= el.clientWidth));
  await button.tap();
  assert.ok(await button.isDisabled());
  await page.locator('#lanRunCancel').tap();
  await result.getByText('已取消检查').waitFor();
  assert.ok(await button.isEnabled());
});

test('深浅色切换走圆形波纹 View Transition，减弱动态时跳过并清理过渡类', async t => {
  const { page } = await openBox(t);
  await page.locator('#connBtn').tap();
  await page.locator('#serviceMenu.is-open').waitFor();
  const trace = await page.evaluate(async () => {
    const events = [];
    const origVt = document.startViewTransition?.bind(document);
    const origAnim = document.documentElement.animate.bind(document.documentElement);
    document.startViewTransition = (cb) => {
      events.push({ type: 'vt', hasVtClass: document.documentElement.classList.contains('is-theme-vt'),
        hasNoTrans: document.documentElement.classList.contains('is-theme-transitioning') });
      cb();
      return { ready: Promise.resolve(), finished: Promise.resolve() };
    };
    document.documentElement.animate = (keyframes, opts) => {
      events.push({ type: 'anim', clipPath: keyframes.clipPath, duration: opts.duration, pseudo: opts.pseudoElement });
      return { finished: Promise.resolve() };
    };
    const btn = document.querySelector('#menuThemeSeg button[data-theme-pref="dark"]');
    btn.click();
    await new Promise(r => setTimeout(r, 30));
    const afterVt = {
      theme: document.documentElement.getAttribute('data-theme'),
      vtClass: document.documentElement.classList.contains('is-theme-vt'),
      noTrans: document.documentElement.classList.contains('is-theme-transitioning'),
    };
    document.startViewTransition = origVt;
    document.documentElement.animate = origAnim;
    return { events, afterVt };
  });
  assert.equal(trace.events[0].type, 'vt');
  assert.equal(trace.events[0].hasVtClass, true);
  assert.equal(trace.events[0].hasNoTrans, true);
  assert.equal(trace.events[1].type, 'anim');
  assert.match(trace.events[1].clipPath[0], /^circle\(0px at /);
  assert.match(trace.events[1].clipPath[1], /^circle\([\d.]+px at /);
  assert.equal(trace.events[1].duration, 400);
  assert.equal(trace.events[1].pseudo, '::view-transition-new(root)');
  assert.equal(trace.afterVt.theme, 'dark');
  assert.equal(trace.afterVt.vtClass, false);
  assert.equal(trace.afterVt.noTrans, false);

  await page.emulateMedia({ reducedMotion: 'reduce' });
  const reduced = await page.evaluate(() => {
    let vtCalled = false;
    const origVt = document.startViewTransition?.bind(document);
    document.startViewTransition = (cb) => { vtCalled = true; cb(); return { ready: Promise.resolve(), finished: Promise.resolve() }; };
    document.querySelector('#menuThemeSeg button[data-theme-pref="light"]').click();
    const result = {
      vtCalled,
      theme: document.documentElement.getAttribute('data-theme'),
      vtClass: document.documentElement.classList.contains('is-theme-vt'),
      noTrans: document.documentElement.classList.contains('is-theme-transitioning'),
    };
    document.startViewTransition = origVt;
    return result;
  });
  assert.deepEqual(reduced, { vtCalled: false, theme: 'light', vtClass: false, noTrans: false });
});
