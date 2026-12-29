import { assert, EventEmitter, once, test, openBox, origin, browser } from './interactions-harness.mjs';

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
