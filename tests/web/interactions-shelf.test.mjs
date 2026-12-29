import { assert, EventEmitter, once, test, openBox, origin, browser } from './interactions-harness.mjs';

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
    S.shelf = Array.from({ length: 25 }, (_, i) => ({
      id: 's' + i, name: '藏书' + i, author: '作者', isLocal: true, lastOpened: 25 - i,
      pinned: i === 0, groupIds: i === 0 ? ['a', 'b'] : i === 24 ? ['a'] : ['stale'],
      hasCover: i === 0 || i === 24, coverFile: i + '.png', progressPct: 18
    }));
    renderShelf();
  });
  await page.locator('.shelf-folder canvas').nth(1).waitFor();
  assert.equal(await page.locator('.folder-book:not(:has(canvas, img)) .shelf-art').count(), 1);
  assert.equal(await page.locator('#view1').evaluate(v => v.scrollWidth <= v.clientWidth), true);
  assert.equal(await page.locator('#shelfGrid > .shelf-item').count(), 24);
  assert.equal(await page.locator('#shelfGrid > .shelf-folder').count(), 2);
  assert.equal(await page.locator('#shelfGrid > [data-book-id="s24"]').count(), 0);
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
  await page.evaluate(() => loadMoreShelfItems());
  assert.equal(await page.locator('#shelfGrid > .shelf-item').count(), 27);
  assert.equal(await page.locator('#shelfGrid > .shelf-folder').count(), 3);
  const emptyFolder = page.locator('.shelf-folder[data-group-id="c"]');
  await emptyFolder.scrollIntoViewIfNeeded();
  const afterLazy = await layout();
  await emptyFolder.tap();
  assert.match(await page.locator('#shelfFolderGrid').innerText(), /暂无书籍/);
  await page.locator('#shelfFolderBack').tap();
  await closed();
  assert.deepEqual(await page.evaluate(() => window.foldTransitions), [true, false]);
  assert.deepEqual(await layout(), afterLazy);
  await page.evaluate(() => { document.getElementById('view1').scrollTop = 0; });
  const backgroundSearch = page.locator('#shelfFilterSlot input');
  const originalSearch = await backgroundSearch.boundingBox();
  await page.locator('.shelf-folder').first().tap();
  assert.equal(await contents.count(), 2);
  assert.deepEqual(await backgroundSearch.boundingBox(), originalSearch);
  assert.equal(await page.locator('#shelfSearch').count(), 1);
  assert.equal(await backgroundSearch.evaluate(el => !!el.closest('[inert]')), true);
  await page.locator('#shelfSearch').fill('藏书24');
  assert.equal(await backgroundSearch.inputValue(), '');
  assert.equal(await contents.count(), 1);
  await page.locator('#shelfTypeBtn').tap();
  await page.locator('#shelfTypeMenu button', { hasText: '在线' }).tap();
  assert.equal(await contents.count(), 0);
  await page.touchscreen.tap(5, 10);
  await closed();
  assert.deepEqual(await page.evaluate(() => [S.shelfGroupId, S.shelfVisibleCount, S.shelfFilter]), ['', 27, 'all']);
  assert.equal(await page.locator('#shelfSearch').inputValue(), '');
  assert.equal(await backgroundSearch.evaluate(el => !!el.closest('[inert]')), false);
  await page.locator('#shelfSearch').fill('藏书24');
  assert.equal(await card.getAttribute('data-book-id'), 's24');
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
  assert.deepEqual(await page.evaluate(() => S.shelfSelectedIds), ['s24']);
  assert.equal(await page.locator('#shelfFolderSelect').isVisible(), false);
  await page.evaluate(() => {
    S.shelf[24].groupIds = [];
    renderShelf();
  });
  assert.deepEqual(await page.evaluate(() => S.shelfSelectedIds), []);
  await page.locator('#shelfBatchDoneBtn').tap();
  await page.goBack();
  await closed();
  await page.evaluate(() => loadMoreShelfItems());
  assert.equal(await page.locator('#shelfGrid > [data-book-id="s24"]').count(), 1);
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
