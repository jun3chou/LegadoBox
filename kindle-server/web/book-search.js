/* Legado Book Search Sub-Pane (Integrated in View 2: Sources / Search) */
const BS = {
  sources: [],
  sourcesLoaded: false,
  sourcesLoading: false,
  sourcesError: '',
  running: false,
  abortCtrl: null,
  searchGen: 0,
  query: '',
  scope: '',
  page: 1,
  lastPageAdded: 0,
  searched: false,
  errorMsg: '',
  results: [],
  resultKeys: new Set(),
  stats: null,
  addingKeys: new Set(),
  detailCache: {},
  tocCache: {},
  modalIdx: -1,
  modalDetailLoading: false,
  modalTocLoading: false,
  modalTocExpanded: false,
};

const BS_ICON_SEARCH = '<svg class="ic ic-xs" viewBox="0 0 24 24"><circle cx="11" cy="11" r="7"/><line x1="21" y1="21" x2="16.65" y2="16.65"/></svg>';
const BS_ICON_STOP = '<svg class="ic ic-xs" viewBox="0 0 24 24"><rect x="6" y="6" width="12" height="12" rx="2"/></svg>';

function bsEmptyStats() {
  return {
    batches: 0,
    total: 0,
    scanned: 0,
    successful: 0,
    failed: 0,
    unfinished: 0,
    truncated: false,
    webViewRequired: 0,
    jsTimedOut: 0,
    loginRequired: 0,
    oversizedResponses: 0,
    rateLimited: 0,
  };
}

function bsBookKey(item) {
  if (!item) return '';
  return `${item.source || ''}\x00${item.bookUrl || ''}`;
}

function bsInvalidateSearchSources() {
  BS.sourcesLoaded = false;
}

function bsSyncFromManageSources(items) {
  if (!Array.isArray(items)) return;
  BS.sources = items
    .map(it => ({
      source: it.source || it.url || '',
      name: it.name || it.source || it.url || '',
      enabled: !!it.enabled,
      url: it.url || '',
      capabilities: Array.isArray(it.capabilities) ? it.capabilities : [],
    }))
    .filter(it => !!it.source);
  BS.sourcesLoaded = true;
  BS.sourcesError = '';
  initBookSearchScope();
  renderBookSearchIdle();
}

function initBookSearchScope() {
  if (typeof setCSelectOptions !== 'function') return;
  const opts = [{ value: '', label: '全部启用书源' }];
  const enabled = BS.sources.filter(it => it.enabled);
  if (BS.sourcesLoaded) {
    opts[0].label = enabled.length > 0 ? `全部启用书源 (${enabled.length})` : '全部启用书源 (0)';
    for (const it of enabled) {
      opts.push({
        value: it.source,
        label: it.name || it.source,
      });
    }
  }
  const prev = typeof getCSelectValue === 'function' ? getCSelectValue('bookSearchScope') : BS.scope;
  setCSelectOptions('bookSearchScope', opts, prev, (val) => {
    BS.scope = val || '';
  });
  BS.scope = getCSelectValue('bookSearchScope') || '';
}

initBookSearchScope();

function switchSourcesMode(mode, idx) {
  const next = mode === 'search' ? 'search' : 'sources';
  S.sourcesMode = next;
  if (typeof closePopovers === 'function') closePopovers();

  const ind = document.getElementById('sourcesModeInd');
  const activeIdx = idx !== undefined ? idx : (next === 'search' ? 1 : 0);
  if (ind) ind.style.transform = `translateX(${activeIdx * 100}%)`;
  document.querySelectorAll('#sourcesModeSeg button').forEach((b, i) => {
    b.classList.toggle('active', (next === 'sources' && i === 0) || (next === 'search' && i === 1));
  });

  const managePane = document.getElementById('sourcesManagePane');
  const searchPane = document.getElementById('sourcesSearchPane');
  const manageActs = document.getElementById('srcManageActions');
  const searchActs = document.getElementById('bookSearchActions');
  if (managePane) managePane.style.display = next === 'sources' ? 'block' : 'none';
  if (searchPane) searchPane.style.display = next === 'search' ? 'block' : 'none';
  if (manageActs) manageActs.style.display = next === 'sources' ? 'flex' : 'none';
  if (searchActs) searchActs.style.display = next === 'search' ? 'flex' : 'none';

  if (next === 'search') {
    syncBookSearchRunningState(isLegadoLocked());
    loadSearchSources(false);
  }
}

function syncBookSearchRunningState(running) {
  const alertEl = document.getElementById('searchRunningAlert');
  if (alertEl) alertEl.style.display = running ? 'flex' : 'none';

  if (running && BS.running) {
    stopBookSearch(true);
  }

  const refBtn = document.getElementById('searchSourcesRefreshBtn');
  if (refBtn) {
    refBtn.disabled = running || BS.sourcesLoading;
  }
  const linkBtn = document.getElementById('bsPreviewLinkBtn');
  if (linkBtn) {
    linkBtn.disabled = running;
  }

  syncBookSearchButton();
  if (BS.modalIdx >= 0) renderBookDetailModalButtons();
}

function syncBookSearchButton() {
  const btn = document.getElementById('bookSearchGoBtn');
  if (!btn) return;
  if (BS.running) {
    btn.disabled = false;
    btn.classList.add('is-stop');
    btn.innerHTML = `${BS_ICON_STOP}<span>停止</span>`;
    return;
  }
  btn.classList.remove('is-stop');
  btn.disabled = isLegadoLocked();
  btn.innerHTML = `${BS_ICON_SEARCH}<span>搜书</span>`;
}

function onBookSearchInput() {
  syncClearBtn('bookSearchInput', 'bookSearchInputClear');
}

function clearBookSearchInput() {
  const inp = document.getElementById('bookSearchInput');
  if (!inp) return;
  inp.value = '';
  syncClearBtn('bookSearchInput', 'bookSearchInputClear');
  inp.focus();
}

function onBookSearchBtnClick() {
  if (BS.running) {
    stopBookSearch(false);
  } else {
    startBookSearch({ appendNextPage: false });
  }
}

async function loadSearchSources(force) {
  if (!S.authenticated) return;
  if (isLegadoLocked()) {
    renderBookSearchIdle();
    return;
  }
  if (BS.sourcesLoading) return;
  if (BS.sourcesLoaded && !force) {
    initBookSearchScope();
    renderBookSearchIdle();
    return;
  }

  BS.sourcesLoading = true;
  BS.sourcesError = '';
  const refBtn = document.getElementById('searchSourcesRefreshBtn');
  if (refBtn) {
    refBtn.disabled = true;
    refBtn.classList.add('is-spinning');
  }

  try {
    const r = await fetch('/api/search/sources', { cache: 'no-store' });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok) {
      if (r.status === 409 && d.code === 'legado_running') {
        refreshStatus();
      }
      throw new Error(d.error || '读取开源阅读书源失败');
    }
    BS.sources = Array.isArray(d.items) ? d.items : [];
    BS.sourcesLoaded = true;
    BS.sourcesError = '';
    initBookSearchScope();
    if (force) {
      const enabledCount = BS.sources.filter(it => it.enabled).length;
      toast(`已刷新书源（${enabledCount}/${BS.sources.length} 条启用）`, 'ok');
    }
  } catch (e) {
    BS.sourcesError = e.message || '读取开源阅读书源失败';
    if (force) toast(BS.sourcesError, 'err');
  } finally {
    BS.sourcesLoading = false;
    if (refBtn) {
      refBtn.disabled = isLegadoLocked();
      refBtn.classList.remove('is-spinning');
    }
    renderBookSearchIdle();
  }
}

function stopBookSearch(silent) {
  BS.searchGen++;
  if (BS.abortCtrl) {
    try { BS.abortCtrl.abort(); } catch {}
    BS.abortCtrl = null;
  }
  const wasRunning = BS.running;
  BS.running = false;
  syncBookSearchButton();
  renderBookSearchStatus(wasRunning && !silent ? '已停止搜索' : '');
  renderBookSearchMore();
}

async function startBookSearch(opts) {
  const appendNextPage = !!(opts && opts.appendNextPage);
  const inp = document.getElementById('bookSearchInput');
  const key = (inp ? inp.value : BS.query).trim();
  if (!appendNextPage && /^https?:\/\/\S+$/i.test(key)) {
    previewBookLinkText(key);
    return;
  }
  if (!key) {
    toast('请输入书名或作者关键词', 'warn');
    if (inp) inp.focus();
    return;
  }
  if (isLegadoLocked()) {
    toast('开源阅读运行中，请先退出后再搜书', 'warn');
    return;
  }

  if (BS.abortCtrl) {
    try { BS.abortCtrl.abort(); } catch {}
    BS.abortCtrl = null;
  }

  BS.searchGen++;
  const myGen = BS.searchGen;
  const scope = (typeof getCSelectValue === 'function' ? getCSelectValue('bookSearchScope') : BS.scope) || '';

  if (!appendNextPage) {
    BS.query = key;
    BS.scope = scope;
    BS.page = 1;
    BS.results = [];
    BS.resultKeys = new Set();
    BS.stats = bsEmptyStats();
  } else {
    BS.page += 1;
  }

  BS.searched = true;
  BS.errorMsg = '';
  BS.lastPageAdded = 0;
  BS.running = true;
  BS.abortCtrl = new AbortController();
  syncBookSearchButton();
  renderBookSearchStatus();
  renderBookSearchResults();
  renderBookSearchMore();

  let offset = 0;
  let batches = 0;
  const maxBatches = 60;
  let aborted = false;

  try {
    while (batches < maxBatches) {
      if (BS.searchGen !== myGen || !BS.abortCtrl || BS.abortCtrl.signal.aborted) {
        aborted = true;
        break;
      }

      const r = await fetch('/api/search', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        signal: BS.abortCtrl.signal,
        body: JSON.stringify({
          key: BS.query,
          source: BS.scope,
          page: BS.page,
          sourceOffset: offset,
        }),
      });

      if (BS.searchGen !== myGen) {
        aborted = true;
        break;
      }
      if (r.status === 401) {
        showAuthGate();
        aborted = true;
        break;
      }

      const d = await r.json().catch(() => ({}));
      if (!r.ok || !d.ok) {
        if (r.status === 409 && d.code === 'legado_running') {
          refreshStatus();
        }
        if (d.code === 'source_unavailable') {
          BS.sourcesLoaded = false;
        }
        throw new Error(d.error || '搜书请求失败');
      }

      const incoming = Array.isArray(d.books) ? d.books : [];
      for (const b of incoming) {
        const k = bsBookKey(b);
        if (!k || BS.resultKeys.has(k)) continue;
        BS.resultKeys.add(k);
        BS.results.push(b);
        BS.lastPageAdded += 1;
      }

      const st = d.stats || {};
      batches += 1;
      BS.stats.batches += 1;
      if (st.total > 0) {
        BS.stats.total = Math.max(BS.stats.total, st.total);
      }
      BS.stats.successful += st.successful || 0;
      BS.stats.failed += st.failed || 0;
      BS.stats.unfinished += st.unfinished || 0;
      BS.stats.scanned += (st.successful || 0) + (st.failed || 0) + (st.unfinished || 0);
      if (st.truncated) BS.stats.truncated = true;
      BS.stats.webViewRequired += st.webViewRequired || 0;
      BS.stats.jsTimedOut += st.jsTimedOut || 0;
      BS.stats.loginRequired += st.loginRequired || 0;
      BS.stats.oversizedResponses += st.oversizedResponses || 0;
      BS.stats.rateLimited += st.rateLimited || 0;

      renderBookSearchStatus();
      renderBookSearchResults();

      if (!d.hasMore || !(d.nextSourceOffset > offset)) {
        break;
      }
      offset = d.nextSourceOffset;
    }
  } catch (e) {
    if (e && e.name === 'AbortError') {
      aborted = true;
    } else if (BS.searchGen === myGen) {
      BS.errorMsg = e.message || '搜书失败';
      toast(BS.errorMsg, 'err');
    }
  } finally {
    if (BS.searchGen === myGen) {
      BS.running = false;
      BS.abortCtrl = null;
      syncBookSearchButton();
      if (appendNextPage && !aborted && !BS.errorMsg && BS.lastPageAdded === 0) {
        toast('没有更多结果了', 'ok');
      }
      renderBookSearchStatus(aborted ? '已停止搜索' : '');
      renderBookSearchResults();
      renderBookSearchMore();
    }
  }
}

function loadNextSearchPage() {
  if (BS.running || !BS.scope || !BS.query) return;
  startBookSearch({ appendNextPage: true });
}

function renderBookSearchStatus(stoppedReason) {
  const box = document.getElementById('bookSearchStatus');
  const txt = document.getElementById('bookSearchStatusText');
  const bar = document.getElementById('bookSearchProgBar');
  const chips = document.getElementById('bookSearchDiagChips');
  if (!box || !txt || !bar || !chips) return;

  if (!BS.searched && !BS.errorMsg) {
    box.style.display = 'none';
    return;
  }

  box.style.display = 'block';
  box.classList.toggle('is-err', !!BS.errorMsg);

  const st = BS.stats || bsEmptyStats();
  if (BS.errorMsg) {
    txt.textContent = BS.errorMsg;
    bar.style.display = 'none';
  } else if (BS.running) {
    bar.style.display = 'block';
    const enabledTotal = BS.scope ? 1 : (BS.sourcesLoaded ? BS.sources.filter(x => x.enabled).length : st.total);
    if (st.batches === 0) {
      txt.textContent = BS.scope ? '正在搜索所选书源…' : '正在调用开源阅读书源分批搜索…';
    } else if (enabledTotal > 0) {
      txt.textContent = `正在搜索（已扫描 ${Math.min(st.scanned, enabledTotal)}/${enabledTotal} 源 · 命中 ${BS.results.length} 条）…`;
    } else {
      txt.textContent = `正在搜索（已完成 ${st.batches} 批 · 命中 ${BS.results.length} 条）…`;
    }
  } else {
    bar.style.display = 'none';
    const prefix = stoppedReason ? `${stoppedReason} · ` : '';
    const parts = [];
    if (st.scanned > 0) parts.push(`扫描 ${st.scanned} 源`);
    if (st.successful > 0 || st.failed > 0) parts.push(`成功 ${st.successful} / 失败 ${st.failed}`);
    parts.push(`共 ${BS.results.length} 条结果`);
    txt.textContent = prefix + parts.join(' · ');
  }

  const diag = [];
  if (st.webViewRequired > 0) diag.push(`需 WebView ${st.webViewRequired}`);
  if (st.loginRequired > 0) diag.push(`需登录 ${st.loginRequired}`);
  if (st.jsTimedOut > 0) diag.push(`JS 超时 ${st.jsTimedOut}`);
  if (st.rateLimited > 0) diag.push(`限流 ${st.rateLimited}`);
  if (st.oversizedResponses > 0) diag.push(`响应过大 ${st.oversizedResponses}`);
  if (st.truncated) diag.push('结果已截断');

  if (diag.length > 0) {
    chips.style.display = 'flex';
    chips.innerHTML = diag.map(label => `<span class="chip sm">${esc(label)}</span>`).join('');
  } else {
    chips.style.display = 'none';
    chips.innerHTML = '';
  }
}

function renderBookSearchIdle() {
  if (BS.searched) return;
  const listEl = document.getElementById('bookSearchList');
  const metaRow = document.getElementById('bookSearchMetaRow');
  const moreWrap = document.getElementById('bookSearchMoreWrap');
  if (metaRow) metaRow.style.display = 'none';
  if (moreWrap) moreWrap.style.display = 'none';
  if (!listEl) return;

  if (isLegadoLocked()) {
    listEl.innerHTML = '<div class="bs-empty-box"><div>请先退出 Kindle 上的开源阅读，即可直接使用书源搜书并加入书架</div></div>';
    return;
  }
  if (BS.sourcesError) {
    listEl.innerHTML = `<div class="bs-empty-box">
      <div>${esc(BS.sourcesError)}</div>
      <div class="bs-empty-actions">
        <button type="button" class="btn btn-soft btn-xs" onclick="loadSearchSources(true)">重新检测</button>
      </div>
    </div>`;
    return;
  }
  if (BS.sourcesLoaded) {
    const enabledCount = BS.sources.filter(x => x.enabled).length;
    if (enabledCount === 0) {
      listEl.innerHTML = `<div class="bs-empty-box">
        <div>开源阅读库内暂无已启用的书源</div>
        <div class="bs-empty-actions">
          <button type="button" class="btn btn-xs" onclick="switchSourcesMode('sources', 0)">去书源管理同步</button>
          <button type="button" class="btn btn-soft btn-xs" onclick="loadSearchSources(true)">刷新</button>
        </div>
      </div>`;
      return;
    }
    listEl.innerHTML = `<div class="bs-empty-box">
      <div>已就绪 ${enabledCount} 条启用书源（共 ${BS.sources.length} 条），输入书名或作者即可开始搜索</div>
    </div>`;
    return;
  }
  listEl.innerHTML = '<div class="bs-empty-box">正在读取开源阅读书源列表…</div>';
}

function renderBookSearchMore() {
  const wrap = document.getElementById('bookSearchMoreWrap');
  const btn = document.getElementById('bookSearchMoreBtn');
  if (!wrap || !btn) return;
  const show = !BS.running && BS.searched && !BS.errorMsg && !!BS.scope && BS.results.length > 0 && BS.lastPageAdded > 0;
  wrap.style.display = show ? 'flex' : 'none';
  if (show) {
    btn.disabled = isLegadoLocked();
    btn.textContent = `加载第 ${BS.page + 1} 页`;
  }
}

function renderBookSearchResults() {
  const tabCnt = document.getElementById('searchTabCount');
  if (tabCnt) tabCnt.textContent = BS.results.length > 0 ? String(BS.results.length) : '';

  if (!BS.searched) {
    renderBookSearchIdle();
    return;
  }

  const metaRow = document.getElementById('bookSearchMetaRow');
  const metaTxt = document.getElementById('bookSearchMetaText');
  const listEl = document.getElementById('bookSearchList');
  if (!listEl) return;

  if (BS.results.length === 0) {
    if (metaRow) metaRow.style.display = 'none';
    if (BS.running) {
      listEl.innerHTML = '<div class="empty">正在检索书源结果…</div>';
    } else if (BS.errorMsg) {
      listEl.innerHTML = `<div class="bs-empty-box">
        <div>${esc(BS.errorMsg)}</div>
        <div class="bs-empty-actions">
          <button type="button" class="btn btn-soft btn-xs" onclick="startBookSearch({appendNextPage:false})">重试</button>
        </div>
      </div>`;
    } else {
      listEl.innerHTML = '<div class="empty">未搜索到相关书籍，可尝试更换关键词或检查书源</div>';
    }
    return;
  }

  if (metaRow && metaTxt) {
    metaRow.style.display = 'flex';
    const scopeLbl = BS.scope ? (BS.sources.find(s => s.source === BS.scope)?.name || BS.scope) : '全部启用书源';
    metaTxt.textContent = `“${BS.query}” · ${scopeLbl} · ${BS.results.length} 条`;
  }

  listEl.innerHTML = BS.results.map((b, idx) => {
    const k = bsBookKey(b);
    const adding = BS.addingKeys.has(k);
    const metaParts = [];
    metaParts.push(b.author || '未知作者');
    metaParts.push(b.sourceName || b.source || '未知书源');
    if (b.kind) metaParts.push(b.kind);
    if (b.wordCount) metaParts.push(b.wordCount);

    let actHtml;
    if (b.onShelf) {
      actHtml = `<button type="button" class="btn btn-soft btn-xs" onclick="event.stopPropagation();jumpToShelfFromSearch(${idx})">去书架</button>`;
    } else {
      actHtml = `<button type="button" class="btn btn-xs" ${adding || isLegadoLocked() ? 'disabled' : ''} onclick="event.stopPropagation();quickAddSearchBook(${idx})">${adding ? '加入中…' : '+ 书架'}</button>`;
    }

    return `<div class="bs-res-row" onclick="openBookSearchDetail(${idx})">
      <div class="bs-res-main">
        <div class="bs-res-head">
          <span class="bs-res-title">${esc(b.name || '未命名')}</span>
          ${b.onShelf ? '<span class="chip ok sm">已在书架</span>' : ''}
        </div>
        <div class="bs-res-meta">${esc(metaParts.join(' · '))}</div>
        ${b.lastChapter ? `<div class="bs-res-chap">最新：${esc(b.lastChapter)}</div>` : ''}
      </div>
      <div class="bs-res-actions">${actHtml}</div>
    </div>`;
  }).join('');
}

function bsMergeBookData(target, patch) {
  if (!target || !patch) return target;
  for (const field of ['name', 'author', 'source', 'sourceName', 'bookUrl', 'tocUrl', 'coverUrl', 'coverFile', 'lastChapter', 'wordCount', 'kind', 'intro', 'shelfId']) {
    if (patch[field]) target[field] = patch[field];
  }
  if (patch.hasCover !== undefined) target.hasCover = !!patch.hasCover;
  if (patch.onShelf !== undefined) target.onShelf = !!patch.onShelf;
  return target;
}

function jumpToShelfFromSearch(idx) {
  const item = BS.results[idx];
  if (!item) return;
  closeModal('bookSearchDetailModal');
  if (item.shelfId) {
    openBookInShelfById(item.shelfId);
    return;
  }
  if (S.shelfMode !== 'books') switchShelfMode('books', 0);
  if (S.shelfMultiMode) toggleShelfMultiMode(true);
  S.shelfFilter = 'all';
  const inp = document.getElementById('shelfSearch');
  if (inp) {
    inp.value = item.name || '';
    syncClearBtn('shelfSearch', 'shelfSearchClear');
  }
  document.getElementById('shelfSegInd').style.transform = 'translateX(0%)';
  document.querySelectorAll('#shelfFilterSeg button').forEach((b, i) => b.classList.toggle('active', i === 0));
  if (S.tab === 1) renderShelf();
  else switchTab(1);
}

async function quickAddSearchBook(idx) {
  const item = BS.results[idx];
  if (!item || item.onShelf) return;
  if (isLegadoLocked()) {
    toast('开源阅读运行中，请先退出后再加入书架', 'warn');
    return;
  }
  const k = bsBookKey(item);
  if (BS.addingKeys.has(k)) return;
  const cached = BS.detailCache[k];
  const payload = cached ? bsMergeBookData({ ...item }, cached) : item;

  BS.addingKeys.add(k);
  renderBookSearchResults();
  if (BS.modalIdx === idx) renderBookDetailModalButtons();

  try {
    const r = await fetch('/api/search/add', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        source: payload.source,
        name: payload.name,
        author: payload.author,
        bookUrl: payload.bookUrl,
        tocUrl: payload.tocUrl || '',
        coverFile: payload.coverFile || '',
      }),
    });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok) {
      if (r.status === 409 && d.code === 'legado_running') refreshStatus();
      throw new Error(d.error || '加入书架失败');
    }

    const patch = {
      onShelf: true,
      shelfId: d.id || item.shelfId || '',
      source: d.source || payload.source,
      bookUrl: d.bookUrl || payload.bookUrl,
      tocUrl: d.tocUrl || payload.tocUrl,
      coverFile: d.coverFile || payload.coverFile,
      hasCover: d.hasCover !== undefined ? !!d.hasCover : payload.hasCover,
    };
    bsMergeBookData(item, patch);
    if (BS.detailCache[k]) bsMergeBookData(BS.detailCache[k], patch);

    toast(d.added === false ? `《${item.name}》已在书架中` : `已加入书架：《${item.name}》`, 'ok');
    loadBooks();
    refreshStatus();
  } catch (e) {
    toast(e.message || '加入书架失败', 'err');
  } finally {
    BS.addingKeys.delete(k);
    renderBookSearchResults();
    if (BS.modalIdx === idx) renderBookDetailModal();
  }
}

function submitBookDetailAdd() {
  if (BS.modalIdx < 0 || BS.modalIdx >= BS.results.length) return;
  const item = BS.results[BS.modalIdx];
  if (item.onShelf) {
    jumpToShelfFromSearch(BS.modalIdx);
    return;
  }
  quickAddSearchBook(BS.modalIdx);
}

function renderBookDetailModalButtons() {
  const idx = BS.modalIdx;
  if (idx < 0 || idx >= BS.results.length) return;
  const item = BS.results[idx];
  const k = bsBookKey(item);
  const adding = BS.addingKeys.has(k);
  const locked = isLegadoLocked();

  const addBtn = document.getElementById('bsDetailAddBtn');
  if (addBtn) {
    if (item.onShelf) {
      addBtn.disabled = false;
      addBtn.textContent = '去书架查看';
    } else if (adding) {
      addBtn.disabled = true;
      addBtn.textContent = '加入中…';
    } else {
      addBtn.disabled = locked;
      addBtn.textContent = locked ? '请先退出阅读' : '加入书架';
    }
  }

  const tocBtn = document.getElementById('bsDetailTocBtn');
  if (tocBtn) {
    const tocKey = `${item.source || ''}\x00${item.tocUrl || item.bookUrl || ''}`;
    const hasToc = !!BS.tocCache[tocKey];
    tocBtn.disabled = locked || BS.modalTocLoading;
    tocBtn.textContent = BS.modalTocLoading ? '获取中…' : (hasToc ? '刷新目录' : '获取目录');
  }
}

function renderBookDetailToc() {
  const idx = BS.modalIdx;
  if (idx < 0 || idx >= BS.results.length) return;
  const item = BS.results[idx];
  const tocKey = `${item.source || ''}\x00${item.tocUrl || item.bookUrl || ''}`;
  const cached = BS.tocCache[tocKey];
  const cntEl = document.getElementById('bsDetailTocCount');
  const listEl = document.getElementById('bsDetailTocList');
  if (!cntEl || !listEl) return;

  if (!cached) {
    cntEl.textContent = '';
    listEl.style.display = 'none';
    listEl.innerHTML = '';
    return;
  }

  const chaps = cached.chapters || [];
  cntEl.textContent = `（共 ${cached.total || chaps.length} 章）`;
  listEl.style.display = 'block';
  if (!chaps.length) {
    listEl.innerHTML = '<div class="bs-toc-row" style="color:var(--muted)">暂无目录章节</div>';
    return;
  }

  if (!BS.modalTocExpanded && chaps.length > 120) {
    const head = chaps.slice(0, 80);
    const tail = chaps.slice(-20);
    const headHtml = head.map((c, i) => `<div class="bs-toc-row">${i + 1}. ${esc(c.title || c.url || '未命名章节')}</div>`).join('');
    const tailHtml = tail.map((c, i) => `<div class="bs-toc-row">${chaps.length - tail.length + i + 1}. ${esc(c.title || c.url || '未命名章节')}</div>`).join('');
    listEl.innerHTML = headHtml
      + `<div class="bs-toc-expand"><button type="button" class="btn btn-soft btn-xs" onclick="expandAllDetailToc()">展开中间 ${chaps.length - 100} 章</button></div>`
      + tailHtml;
  } else {
    listEl.innerHTML = chaps.map((c, i) => `<div class="bs-toc-row">${i + 1}. ${esc(c.title || c.url || '未命名章节')}</div>`).join('');
  }
}

function expandAllDetailToc() {
  BS.modalTocExpanded = true;
  renderBookDetailToc();
}

function bsBuildTypoCover(item) {
  return `<div class="book-typo" style="padding:10px 8px">
    <div class="book-typo-title" style="font-size:12px">${esc(item.name || '书籍')}</div>
    <div class="book-typo-author" style="font-size:10px">${esc(item.author || item.sourceName || '')}</div>
  </div>`;
}

function bsOnCoverError(img, idx) {
  const wrap = img && img.parentElement;
  const item = BS.results[idx];
  if (!wrap) return;
  wrap.innerHTML = bsBuildTypoCover(item || {});
}

function renderBookDetailModal() {
  const idx = BS.modalIdx;
  if (idx < 0 || idx >= BS.results.length) return;
  const raw = BS.results[idx];
  const k = bsBookKey(raw);
  const item = BS.detailCache[k] ? bsMergeBookData({ ...raw }, BS.detailCache[k]) : raw;

  document.getElementById('bsModalHeaderTitle').textContent = item.name || '书籍详情';
  document.getElementById('bsDetailName').textContent = item.name || '未命名';
  document.getElementById('bsDetailAuthor').textContent = item.author || '未知作者';

  const badges = [];
  badges.push(`<span class="chip sm">${esc(item.sourceName || item.source || '未知书源')}</span>`);
  if (item.kind) badges.push(`<span class="chip sm">${esc(item.kind)}</span>`);
  if (item.wordCount) badges.push(`<span class="chip sm">${esc(item.wordCount)}</span>`);
  if (item.onShelf) badges.push('<span class="chip ok sm">已在书架</span>');
  document.getElementById('bsDetailBadges').innerHTML = badges.join('');

  const lastEl = document.getElementById('bsDetailLast');
  if (lastEl) {
    lastEl.textContent = item.lastChapter ? `最新：${item.lastChapter}` : '';
    lastEl.style.display = item.lastChapter ? 'block' : 'none';
  }

  const coverEl = document.getElementById('bsDetailCover');
  if (coverEl) {
    if (item.hasCover && item.coverFile) {
      coverEl.innerHTML = `<img src="/api/shelf/cover?file=${encodeURIComponent(item.coverFile)}" alt="${esc(item.name || '')}" onerror="bsOnCoverError(this, ${idx})">`;
    } else {
      coverEl.innerHTML = bsBuildTypoCover(item);
    }
  }

  const loadEl = document.getElementById('bsDetailLoading');
  if (loadEl) loadEl.style.display = BS.modalDetailLoading ? 'inline' : 'none';

  const introEl = document.getElementById('bsDetailIntro');
  if (introEl) {
    introEl.textContent = item.intro || (BS.modalDetailLoading ? '正在加载简介…' : '暂无简介');
  }

  renderBookDetailToc();
  renderBookDetailModalButtons();
}

async function openBookSearchDetail(idx) {
  const item = BS.results[idx];
  if (!item) return;
  BS.modalIdx = idx;
  BS.modalTocExpanded = false;
  BS.modalTocLoading = false;

  const k = bsBookKey(item);
  const hasCached = !!BS.detailCache[k];
  BS.modalDetailLoading = !hasCached && !isLegadoLocked();
  renderBookDetailModal();
  openModal('bookSearchDetailModal');

  if (hasCached || isLegadoLocked()) return;

  try {
    const r = await fetch('/api/search/detail', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        source: item.source,
        bookUrl: item.bookUrl,
        fetchCover: true,
      }),
    });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok) {
      if (r.status === 409 && d.code === 'legado_running') refreshStatus();
      throw new Error(d.error || '获取详情失败');
    }
    if (d.book) {
      BS.detailCache[k] = d.book;
      bsMergeBookData(item, d.book);
      renderBookSearchResults();
    }
  } catch (e) {
    if (BS.modalIdx === idx) toast(e.message || '获取详情失败', 'warn');
  } finally {
    if (BS.modalIdx === idx) {
      BS.modalDetailLoading = false;
      renderBookDetailModal();
    }
  }
}

async function loadBookDetailToc() {
  const idx = BS.modalIdx;
  if (idx < 0 || idx >= BS.results.length) return;
  if (isLegadoLocked()) {
    toast('开源阅读运行中，请先退出后再获取目录', 'warn');
    return;
  }
  if (BS.modalTocLoading) return;

  const item = BS.results[idx];
  const k = bsBookKey(item);
  const merged = BS.detailCache[k] ? bsMergeBookData({ ...item }, BS.detailCache[k]) : item;
  const tocUrl = merged.tocUrl || merged.bookUrl;
  const tocKey = `${merged.source || ''}\x00${tocUrl || ''}`;
  const isRefresh = !!BS.tocCache[tocKey];

  BS.modalTocLoading = true;
  BS.modalTocExpanded = false;
  renderBookDetailModalButtons();

  try {
    const r = await fetch('/api/search/toc', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        source: merged.source,
        tocUrl,
        bookUrl: merged.bookUrl,
        refresh: isRefresh,
      }),
    });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok) {
      if (r.status === 409 && d.code === 'legado_running') refreshStatus();
      throw new Error(d.error || '获取目录失败');
    }
    BS.tocCache[tocKey] = {
      total: d.total || 0,
      chapters: Array.isArray(d.chapters) ? d.chapters : [],
    };
    renderBookDetailToc();
  } catch (e) {
    toast(e.message || '获取目录失败', 'err');
  } finally {
    BS.modalTocLoading = false;
    renderBookDetailModalButtons();
  }
}

function openBookLinkModal() {
  if (isLegadoLocked()) {
    toast('开源阅读运行中，请先退出后再解析书籍链接', 'warn');
    return;
  }
  const inp = document.getElementById('bookLinkInput');
  if (inp) inp.value = '';
  const btn = document.getElementById('bookLinkSubmitBtn');
  if (btn) { btn.disabled = false; btn.textContent = '解析预览'; }
  openModal('bookLinkModal');
  setTimeout(() => inp?.focus(), 60);
}

async function submitBookLinkPreview() {
  const inp = document.getElementById('bookLinkInput');
  const text = (inp ? inp.value : '').trim();
  if (!text) {
    toast('请粘贴书籍链接或分享文本', 'warn');
    inp?.focus();
    return;
  }
  await previewBookLinkText(text, true);
}

async function previewBookLinkText(text, fromModal) {
  if (isLegadoLocked()) {
    toast('开源阅读运行中，请先退出后再解析书籍链接', 'warn');
    return;
  }
  const btn = document.getElementById('bookLinkSubmitBtn');
  if (fromModal && btn) {
    btn.disabled = true;
    btn.textContent = '解析中…';
  }
  toast('正在解析书籍链接…');
  try {
    const r = await fetch('/api/search/preview-link', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ text }),
    });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok || !d.book) {
      if (r.status === 409 && d.code === 'legado_running') refreshStatus();
      throw new Error(d.error || '未能从链接匹配到书籍');
    }
    if (fromModal) closeModal('bookLinkModal');
    const book = d.book;
    const k = bsBookKey(book);
    BS.detailCache[k] = book;
    let idx = BS.results.findIndex(it => bsBookKey(it) === k);
    if (idx < 0) {
      BS.results.unshift(book);
      BS.resultKeys.add(k);
      idx = 0;
    } else {
      bsMergeBookData(BS.results[idx], book);
    }
    BS.searched = true;
    renderBookSearchResults();
    BS.modalIdx = idx;
    BS.modalTocExpanded = false;
    BS.modalTocLoading = false;
    BS.modalDetailLoading = false;
    renderBookDetailModal();
    openModal('bookSearchDetailModal');
  } catch (e) {
    toast(e.message || '链接解析失败', 'err');
  } finally {
    if (btn) {
      btn.disabled = false;
      btn.textContent = '解析预览';
    }
  }
}
