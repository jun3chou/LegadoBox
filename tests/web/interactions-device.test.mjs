import { assert, EventEmitter, once, test, openBox, origin, browser } from './interactions-harness.mjs';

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

  // 2. 未安装开源阅读时隐藏入口；安装后「存储与备份」位于「访问安全」紧上方
  await tab(3);
  await page.locator('#mgmtTabSeg button').filter({ hasText: '设置' }).tap();
  state.status.legadoVersion = '';
  await page.evaluate(() => refreshStatus());
  await page.waitForFunction(() => document.getElementById('legadoStorageRow')?.style.display === 'none' && document.getElementById('dictSettingRow')?.style.display === 'none');
  const hiddenWhenMissing = await page.evaluate(() => ({
    storageHidden: document.getElementById('legadoStorageRow')?.style.display === 'none',
    dictHidden: document.getElementById('dictSettingRow')?.style.display === 'none',
  }));
  assert.equal(hiddenWhenMissing.storageHidden, true);
  assert.equal(hiddenWhenMissing.dictHidden, true);

  await page.evaluate(() => { S.legadoMissingAcknowledged = true; closeModal('legadoMissingModal'); });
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
