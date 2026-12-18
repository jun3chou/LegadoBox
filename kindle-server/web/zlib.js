/* Z-Library Integration (Minimalist Subtraction UI) */
const ZLIB_COVER_MAX_CONCURRENCY = 2;
const ZLIB_ICON_SEARCH = '<svg class="ic ic-sm" viewBox="0 0 24 24"><circle cx="11" cy="11" r="7"/><line x1="21" y1="21" x2="16.65" y2="16.65"/></svg>';
const ZLIB_ICON_SPIN = '<svg class="ic ic-sm is-spin" viewBox="0 0 24 24"><path d="M21 12a9 9 0 1 1-6.22-8.56"/></svg>';
const ZLIB_COVER_FALLBACK_SVG = '<svg class="ic zlib-thumb-ph" viewBox="0 0 24 24" aria-hidden="true"><path d="M4 19.5A2.5 2.5 0 0 1 6.5 17H20"/><path d="M6.5 2H20v20H6.5A2.5 2.5 0 0 1 4 19.5v-15A2.5 2.5 0 0 1 6.5 2z"/></svg>';

function loadZlibSearchHistory() {
  return typeof loadDiscoverSearchHistory === 'function' ? loadDiscoverSearchHistory() : [];
}

const ZL = {
  engine: (() => {
    const saved = localStorage.getItem('kd_search_engine');
    return (saved === 'zlib' || saved === 'kmoe' || saved === 'webdav') ? saved : 'custom';
  })(),
  statusLoaded: false,
  configured: false,
  loggedIn: false,
  domains: [],
  activeDomain: '',
  proxyUrl: '',
  showCover: false,
  accountLabel: '',
  quota: null,
  ext: localStorage.getItem('kd_zlib_ext') || 'epub',
  resultExt: '',
  query: '',
  page: 1,
  totalPages: 0,
  searching: false,
  searched: false,
  books: [],
  history: loadZlibSearchHistory(),
  quotaAutoRefreshed: false,
  downloadedModalOpen: false,
  downloadedLoaded: false,
  downloadedLoading: false,
  downloadedError: '',
  downloadedBooks: [],
  downloadedPage: 1,
  downloadedTotalPages: 0,
  detailCache: {},
  detailBook: null,
  detailSession: null,
  commentCache: new Map(),
  expandedMap: {},
  activeTask: null,
  cancelPending: false,
  pollTimer: 0,
  coverGen: 0,
  coverInFlight: 0,
  coverQueue: [],
  coverActive: [],
  modalAuthMode: 'password',
  modalDomains: [''],
  modalProbeByIdx: {},
  modalAdvOpen: false,
  modalSaving: false,
  modalProbing: false,
};

function initZlibExtSelect() {
  if (typeof setCSelectOptions !== 'function') return;
  const opts = [
    { value: 'epub', label: 'EPUB' },
    { value: 'kindle', label: 'AZW3·MOBI' },
    { value: 'pdf', label: 'PDF' },
    { value: 'all', label: '全部' },
  ];
  setCSelectOptions('zlibExtSel', opts, ZL.ext, (val) => {
    ZL.ext = val || 'epub';
    localStorage.setItem('kd_zlib_ext', ZL.ext);
    if (ZL.searched && (document.getElementById('discoverQueryInput')?.value || '').trim()) {
      startZlibSearch(1, false);
    }
  });
}

function initSearchEngineSelect() {
  if (typeof setCSelectOptions !== 'function') return;
  const opts = [
    { value: 'custom', label: '我的书源' },
    { value: 'zlib', label: 'Z-Library' },
    { value: 'kmoe', label: 'Kmoe 漫画' },
    { value: 'webdav', label: 'WebDAV 书库' },
  ];
  setCSelectOptions('searchEngineSel', opts, ZL.engine, (val) => {
    switchSearchEngine(val);
  });
}

function syncZlibSearchButton() {
  if (ZL.engine !== 'zlib') return;
  const goBtn = document.getElementById('discoverSearchGoBtn');
  if (!goBtn) return;
  goBtn.classList.remove('is-stop');
  goBtn.disabled = !!ZL.searching;
  goBtn.title = '搜索';
  goBtn.setAttribute('aria-label', '搜索');
  goBtn.innerHTML = ZL.searching ? ZLIB_ICON_SPIN : ZLIB_ICON_SEARCH;
}

function syncSearchEngineUI() {
  const isZlib = ZL.engine === 'zlib';
  const isKmoe = ZL.engine === 'kmoe';
  const isWebdav = ZL.engine === 'webdav';
  const isCustom = !isZlib && !isKmoe && !isWebdav;
  if (typeof setCSelectValue === 'function') {
    setCSelectValue('searchEngineSel', ZL.engine);
  } else {
    const lbl = document.getElementById('searchEngineSelLabel');
    if (lbl) lbl.textContent = isZlib ? 'Z-Library' : (isKmoe ? 'Kmoe 漫画' : (isWebdav ? 'WebDAV 书库' : '我的书源'));
  }

  const customPane = document.getElementById('bsCustomPane');
  const zlibPane = document.getElementById('bsZlibPane');
  const kmoePane = document.getElementById('bsKmoePane');
  const webdavPane = document.getElementById('bsWebdavPane');
  if (customPane) customPane.classList.toggle('is-active', isCustom);
  if (zlibPane) zlibPane.classList.toggle('is-active', isZlib);
  if (kmoePane) kmoePane.classList.toggle('is-active', isKmoe);
  if (webdavPane) webdavPane.classList.toggle('is-active', isWebdav);

  const customActs = document.getElementById('bookSearchActions');
  const zlibActs = document.getElementById('zlibSearchActions');
  const kmoeActs = document.getElementById('kmoeSearchActions');
  const webdavActs = document.getElementById('webdavSearchActions');
  if (customActs) customActs.style.display = isCustom ? 'flex' : 'none';
  if (zlibActs) zlibActs.style.display = isZlib ? 'flex' : 'none';
  if (kmoeActs) kmoeActs.style.display = isKmoe ? 'flex' : 'none';
  if (webdavActs) webdavActs.style.display = isWebdav ? 'flex' : 'none';

  renderZlibEntryState();
  if (typeof renderKmoeEntryState === 'function') renderKmoeEntryState();
  if (typeof renderWebdavEntryState === 'function') renderWebdavEntryState();
  if (typeof syncDiscoverUnifiedBar === 'function') syncDiscoverUnifiedBar();
}

function switchSearchEngine(engine) {
  const prev = ZL.engine;
  const next = engine === 'zlib' ? 'zlib' : (engine === 'kmoe' ? 'kmoe' : (engine === 'webdav' ? 'webdav' : 'custom'));
  if (prev === 'webdav' && next !== prev && typeof pauseWebdavBooks === 'function') pauseWebdavBooks();
  ZL.engine = next;
  try { localStorage.setItem('kd_search_engine', next); } catch (_) {}
  if (next !== prev) {
    const inp = document.getElementById('discoverQueryInput');
    if (inp) {
      // Keep an unfinished query when switching to an unused search channel.
      // Directory filters and shared book URLs must never become catalog queries.
      const draft = prev === 'webdav' || /https?:\/\//i.test(inp.value) ? '' : inp.value;
      let nextVal = '';
      if (next === 'zlib') nextVal = ZL.searched ? (ZL.query || '') : draft;
      else if (next === 'kmoe') nextVal = (typeof KM !== 'undefined' && KM.searched) ? (KM.query || '') : draft;
      else if (next === 'webdav') nextVal = (typeof WD !== 'undefined') ? (WD.filter || '') : '';
      else nextVal = (typeof BS !== 'undefined' && BS.searched) ? (BS.query || '') : draft;
      inp.value = nextVal;
      if (typeof onDiscoverQueryInput === 'function') onDiscoverQueryInput();
    }
  }
  syncSearchEngineUI();
  if (next === 'zlib') {
    loadZlibStatus(false);
    if (!ZL.searched && ZL.configured) renderZlibEmptyHome();
  } else if (next === 'kmoe') {
    if (typeof loadKmoeStatus === 'function') loadKmoeStatus(false);
    if (typeof KM !== 'undefined' && !KM.searched && KM.configured && typeof renderKmoeEmptyHome === 'function') {
      renderKmoeEmptyHome();
    }
  } else if (next === 'webdav') {
    if (typeof loadWebdavStatus === 'function') loadWebdavStatus(true);
  } else {
    if (typeof loadSearchSources === 'function') loadSearchSources(false);
    if (typeof BS !== 'undefined' && !BS.searched && typeof renderBookSearchIdle === 'function') {
      renderBookSearchIdle();
    }
  }
}

function formatZlibQuotaLabel() {
  if (!ZL.loggedIn) return '未配置';
  if (ZL.quota && ZL.quota.known) {
    return `余 ${ZL.quota.remaining}/${ZL.quota.limit}`;
  }
  return ZL.accountLabel || '已连接';
}

function isZlibQuotaExhausted() {
  return !!(ZL.quota && ZL.quota.known && Number(ZL.quota.remaining) <= 0);
}

function shouldAutoRefreshZlibQuota() {
  if (!ZL.quota || !ZL.quota.known) return false;
  if (Number(ZL.quota.remaining) <= 0) return true;
  const ts = Number(ZL.quota.updatedAt || 0);
  if (!ts) return true;
  if (Math.floor(Date.now() / 1000) - ts > 3600) return true;
  const prev = new Date(ts * 1000);
  const now = new Date();
  return prev.getFullYear() !== now.getFullYear() || prev.getMonth() !== now.getMonth() || prev.getDate() !== now.getDate();
}

function renderZlibQuotaBadges() {
  const text = formatZlibQuotaLabel();
  const pill = document.getElementById('zlibQuotaPill');
  const pillText = document.getElementById('zlibQuotaPillText');
  if (pill) {
    pill.setAttribute('aria-label', `配置 Z-Library，${text}`);
    pill.classList.toggle('is-ready', ZL.configured);
    pill.classList.toggle('is-exhausted', isZlibQuotaExhausted());
  }
  if (pillText) pillText.textContent = text;
}

function renderZlibEntryState(forceRender) {
  renderZlibQuotaBadges();
  positionDiscoverAccount('zlib', ZL.configured, ZL.statusLoaded);
  const emptyBox = document.getElementById('zlibEmptyBox');
  const readyBox = document.getElementById('zlibReadyBox');
  if (!emptyBox || !readyBox) return;

  if (!ZL.statusLoaded) {
    emptyBox.style.display = 'none';
    readyBox.style.display = 'none';
    return;
  }
  if (!ZL.configured) {
    emptyBox.style.display = 'flex';
    readyBox.style.display = 'none';
  } else {
    const wasHidden = readyBox.style.display === 'none';
    emptyBox.style.display = 'none';
    readyBox.style.display = 'block';
    const listEl = document.getElementById('zlibResultList');
    if (forceRender || wasHidden || !listEl || !listEl.children.length) {
      renderZlibResults();
    } else {
      renderZlibActiveTaskBar();
    }
  }
  if (typeof syncDiscoverUnifiedBar === 'function') syncDiscoverUnifiedBar();
}

async function loadZlibStatus(refreshOnline) {
  try {
    const q = refreshOnline ? '?refresh=1' : '';
    const r = await fetch('/api/zlib/status' + q);
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json();
    if (!r.ok || typeof d?.configured !== 'boolean') return false;
    applyZlibStatusData(d);
    if (!refreshOnline && ZL.configured && !ZL.quotaAutoRefreshed && shouldAutoRefreshZlibQuota()) {
      ZL.quotaAutoRefreshed = true;
      loadZlibStatus(true);
    }
    if (!ZL.activeTask || (ZL.activeTask.state !== 'downloading' && ZL.activeTask.state !== 'importing')) {
      checkZlibActiveDownload();
    }
    return true;
  } catch (_) {}
}

function applyZlibStatusData(d) {
  if (ZL.statusLoaded && (!d.loggedIn || JSON.stringify(ZL.domains) !== JSON.stringify(d.domains || []))) {
    if (ZL.detailSession) closeZlibDetailModal();
    ZL.commentCache.clear();
    ZL.detailCache = {};
  }
  const prevCover = ZL.showCover;
  const prevExhausted = isZlibQuotaExhausted();
  ZL.statusLoaded = true;
  ZL.configured = !!d.configured;
  ZL.loggedIn = !!d.loggedIn;
  ZL.domains = Array.isArray(d.domains) ? d.domains.slice(0, 3) : [];
  ZL.activeDomain = d.activeDomain || '';
  ZL.proxyUrl = d.proxyUrl || '';
  ZL.showCover = !!d.showCover;
  ZL.accountLabel = d.accountLabel || '';
  ZL.quota = d.quota || null;
  let autoDefaulted = false;
  if (!localStorage.getItem('kd_search_engine') && ZL.configured && typeof BS !== 'undefined' && !BS.searched && !BS.running) {
    ZL.engine = 'zlib';
    autoDefaulted = true;
  }
  renderZlibEntryState(prevCover !== ZL.showCover);
  if (autoDefaulted) {
    syncSearchEngineUI();
  }
  if (prevCover !== ZL.showCover && ZL.downloadedModalOpen) {
    renderZlibDownloadedModalBody();
  }
  if (prevExhausted !== isZlibQuotaExhausted()) {
    syncZlibTaskUI();
  }
}

async function checkZlibActiveDownload() {
  try {
    const r = await fetch('/api/zlib/download/status');
    if (!r.ok) return;
    const d = await r.json().catch(() => ({}));
    if (d.task && (d.task.state === 'downloading' || d.task.state === 'importing')) {
      ZL.activeTask = d.task;
      scheduleZlibPoll();
      syncZlibTaskUI();
    }
  } catch (_) {}
}

function pushZlibSearchHistory(q) {
  if (typeof pushDiscoverSearchHistory === 'function') {
    pushDiscoverSearchHistory(q);
  }
}

function clearZlibSearchHistory() {
  if (typeof clearDiscoverSearchHistory === 'function') {
    clearDiscoverSearchHistory();
  }
}

function setZlibStatusBanner(msg, isErr) {
  const box = document.getElementById('zlibStatusBox');
  const txt = document.getElementById('zlibStatusText');
  if (!box || !txt) return;
  if (!msg) {
    box.style.display = 'none';
    box.classList.remove('is-err');
    return;
  }
  txt.textContent = msg;
  box.classList.toggle('is-err', !!isErr);
  box.style.display = 'block';
}

function resetZlibCoverQueue() {
  ZL.coverGen++;
  ZL.coverQueue = [];
  if (Array.isArray(ZL.coverActive)) {
    ZL.coverActive.forEach(entry => {
      if (entry.timer) clearTimeout(entry.timer);
      if (entry.img) {
        entry.img.onload = null;
        entry.img.onerror = null;
        try { entry.img.removeAttribute('src'); } catch (_) {}
      }
    });
  }
  ZL.coverActive = [];
  ZL.coverInFlight = 0;
}

function drainZlibCoverQueue() {
  while (ZL.coverInFlight < ZLIB_COVER_MAX_CONCURRENCY && ZL.coverQueue.length > 0) {
    const item = ZL.coverQueue.shift();
    if (!item || item.gen !== ZL.coverGen || !item.img || !item.img.isConnected) {
      continue;
    }
    const myGen = item.gen;
    const img = item.img;
    ZL.coverInFlight++;
    const activeEntry = { img, timer: 0 };
    ZL.coverActive.push(activeEntry);
    let settled = false;
    const done = () => {
      if (settled) return;
      settled = true;
      if (activeEntry.timer) {
        clearTimeout(activeEntry.timer);
        activeEntry.timer = 0;
      }
      const pos = ZL.coverActive.indexOf(activeEntry);
      if (pos >= 0) ZL.coverActive.splice(pos, 1);
      if (myGen === ZL.coverGen) {
        ZL.coverInFlight = Math.max(0, ZL.coverInFlight - 1);
        drainZlibCoverQueue();
      }
    };
    activeEntry.timer = setTimeout(() => {
      img.onload = null;
      img.onerror = null;
      try { img.remove(); } catch (_) {}
      done();
    }, 10000);
    img.onload = () => {
      img.classList.add('is-loaded');
      done();
    };
    img.onerror = () => {
      try { img.remove(); } catch (_) {}
      done();
    };
    img.removeAttribute('data-cover-src');
    img.src = item.src;
    if (img.complete && img.naturalWidth > 0) {
      img.onload();
    }
  }
}

function enqueueZlibVisibleCovers(rootSel) {
  const gen = ZL.coverGen;
  const imgs = document.querySelectorAll((rootSel || '#zlibResultList') + ' img.zlib-cover-img[data-cover-src]');
  imgs.forEach(img => {
    const src = img.getAttribute('data-cover-src');
    if (src) {
      ZL.coverQueue.push({ img, src, gen });
    }
  });
  drainZlibCoverQueue();
}

function renderZlibSkeleton() {
  const list = document.getElementById('zlibResultList');
  const moreWrap = document.getElementById('zlibMoreWrap');
  if (moreWrap) moreWrap.style.display = 'none';
  if (!list) return;
  resetZlibCoverQueue();
  let html = '';
  for (let i = 0; i < 3; i++) {
    html += `
      <div class="zlib-skel-row">
        <div class="zlib-skel-main">
          <div class="zlib-skel-line w-title"></div>
          <div class="zlib-skel-line w-meta"></div>
        </div>
        <div class="zlib-skel-btn"></div>
      </div>`;
  }
  list.classList.remove('is-loading');
  list.innerHTML = html;
}

function toggleZlibRowExpand(bookId) {
  if (!bookId) return;
  ZL.expandedMap[bookId] = !ZL.expandedMap[bookId];
  const rows = document.querySelectorAll('#zlibResultList .zlib-res-row, #zlibDownloadedList .zlib-res-row');
  rows.forEach(row => {
    if (row.getAttribute('data-book-id') === bookId) {
      row.classList.toggle('is-expanded', !!ZL.expandedMap[bookId]);
      row.querySelector('.bs-edition')?.setAttribute('aria-expanded', String(!!ZL.expandedMap[bookId]));
    }
  });
}

async function startZlibSearch(page, append) {
  const inp = document.getElementById('discoverQueryInput');
  const q = (inp ? inp.value : '').trim();
  if (!q) {
    toast('请输入书名、作者或 ISBN', 'warn');
    inp?.focus();
    return;
  }
  if (ZL.searching) return;

  ZL.searching = true;
  ZL.query = q;
  if (inp && !append) inp.blur();
  if (!append) pushZlibSearchHistory(q);
  const targetPage = page || 1;
  const listEl = document.getElementById('zlibResultList');
  const moreBtn = document.getElementById('zlibMoreBtn');
  syncZlibSearchButton();
  if (!append) {
    ZL.expandedMap = {};
    if (!ZL.books.length) {
      renderZlibSkeleton();
    } else if (listEl) {
      listEl.classList.add('is-loading');
    }
  } else if (moreBtn) {
    moreBtn.disabled = true;
    moreBtn.textContent = '加载中…';
  }
  setZlibStatusBanner('', false);

  try {
    const r = await fetch('/api/zlib/search', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ query: q, ext: ZL.ext, page: targetPage }),
    });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok) {
      throw new Error(d.error || '搜索失败');
    }
    const items = Array.isArray(d.books) ? d.books : [];
    ZL.books = append ? ZL.books.concat(items) : items;
    ZL.page = d.page || targetPage;
    ZL.totalPages = d.totalPages || ZL.page;
    ZL.resultExt = ZL.ext;
    ZL.searched = true;
    renderZlibResults();
  } catch (e) {
    setZlibStatusBanner(e.message || '搜索失败，请检查服务地址或网络', true);
    if (!append && !ZL.books.length) {
      renderZlibResults();
    }
  } finally {
    ZL.searching = false;
    if (listEl) listEl.classList.remove('is-loading');
    syncZlibSearchButton();
    if (moreBtn) {
      moreBtn.disabled = false;
      if (ZL.page < ZL.totalPages) {
        moreBtn.textContent = `加载更多（第 ${ZL.page}/${ZL.totalPages} 页）`;
      }
    }
  }
}

function loadNextZlibPage() {
  if (ZL.searching) return;
  startZlibSearch((ZL.page || 1) + 1, true);
}

function renderZlibActiveTaskBar() {
  const bar = document.getElementById('zlibActiveTaskBar');
  const titleEl = document.getElementById('zlibTaskTitle');
  const metaEl = document.getElementById('zlibTaskMeta');
  const cancelBtn = document.getElementById('zlibTaskCancelBtn');
  const progEl = document.getElementById('zlibTaskProg');
  const fillEl = document.getElementById('zlibTaskProgFill');
  if (!bar || !titleEl || !metaEl || !cancelBtn || !progEl || !fillEl) return;

  const task = ZL.activeTask;
  const isActive = !!(task && (task.state === 'downloading' || task.state === 'importing'));
  const inMainList = !!(isActive && ZL.searched && ZL.books.some(b => b.id === task.bookId));
  if (!isActive || inMainList) {
    bar.style.display = 'none';
    return;
  }

  bar.style.display = 'flex';
  titleEl.textContent = task.title || '电子书';
  if (task.state === 'downloading') {
    metaEl.textContent = ZL.cancelPending
      ? '取消中…'
      : (task.message || (task.percent > 0 ? '下载中 ' + task.percent + '%' : '准备下载…'));
    if (task.percent > 0) {
      progEl.classList.remove('is-indeterminate');
      fillEl.style.width = Math.min(99, task.percent) + '%';
    } else {
      progEl.classList.add('is-indeterminate');
      fillEl.style.width = '';
    }
    cancelBtn.style.display = '';
    cancelBtn.disabled = !!ZL.cancelPending;
    cancelBtn.textContent = ZL.cancelPending ? '取消中…' : '取消';
  } else {
    metaEl.textContent = task.message || '正在加入书架…';
    progEl.classList.add('is-indeterminate');
    fillEl.style.width = '';
    cancelBtn.style.display = 'none';
  }
}

function buildZlibRowActionHtml(b, idx, task, busyOther, listKind) {
  const kind = listKind || (ZL.searched ? 'search' : 'downloaded');
  const isCurrent = task && task.bookId === b.id;
  if (isCurrent && task.state === 'downloading') {
    const pct = task.percent > 0 ? task.percent : 8;
    if (ZL.cancelPending) {
      return `<button type="button" class="btn btn-soft btn-xs zlib-dl-btn is-busy" disabled><span class="zlib-dl-prog" style="width:${pct}%"></span><span class="zlib-dl-lbl">取消中…</span></button>`;
    }
    return `<button type="button" class="btn btn-soft btn-xs zlib-dl-btn is-busy is-cancellable" title="点击取消下载" onclick="cancelZlibDownload()"><span class="zlib-dl-prog" style="width:${pct}%"></span><span class="zlib-dl-lbl">${task.percent > 0 ? task.percent + '%' : '下载中'}</span><svg class="ic ic-xs zlib-dl-x" viewBox="0 0 24 24" aria-hidden="true"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg></button>`;
  }
  if (isCurrent && task.state === 'importing') {
    return `<button type="button" class="btn btn-soft btn-xs zlib-dl-btn is-busy" disabled><span class="zlib-dl-prog" style="width:100%"></span><span class="zlib-dl-lbl">导入中…</span></button>`;
  }
  if (isCurrent && task.state === 'done') {
    const lbl = task.pendingImport ? '待导入' : '已在书架';
    return `<span class="zlib-done-tag">${lbl}</span>`;
  }
  if (b.onShelf) {
    return `<span class="zlib-done-tag">已在书架</span>`;
  }
  if (isZlibQuotaExhausted()) {
    return `<button type="button" class="btn btn-soft btn-xs zlib-dl-btn" disabled title="今日下载次数已用完">下载</button>`;
  }
  return `<button type="button" class="btn btn-soft btn-xs zlib-dl-btn" ${busyOther ? 'disabled' : ''} onclick="startZlibDownload(${idx}, '${kind}')">下载</button>`;
}

function syncZlibTaskUI() {
  renderZlibActiveTaskBar();
  syncZlibDetailButton();
  const task = ZL.activeTask;
  const busyOther = !!(task && (task.state === 'downloading' || task.state === 'importing'));
  const syncContainer = (containerId, books, listKind) => {
    const list = document.getElementById(containerId);
    if (!list || !books.length) return;
    const rows = list.querySelectorAll('.zlib-res-row[data-book-id]');
    if (!rows.length) return;
    rows.forEach((row, idx) => {
      const b = books[idx];
      const act = row.querySelector('.bs-res-actions');
      if (!b || !act) return;
      const html = buildZlibRowActionHtml(b, idx, task, busyOther, listKind);
      if (act.innerHTML !== html) {
        act.innerHTML = html;
      }
    });
  };
  if (ZL.searched) {
    syncContainer('zlibResultList', ZL.books, 'search');
  }
  if (ZL.downloadedModalOpen) {
    syncContainer('zlibDownloadedList', ZL.downloadedBooks, 'downloaded');
  }
}

function buildZlibListRowsHtml(books, listKind, showExtChip) {
  const task = ZL.activeTask;
  const busyOther = !!(task && (task.state === 'downloading' || task.state === 'importing'));
  return books.map((b, idx) => {
    const metaParts = [];
    if (b.author) metaParts.push(b.author);
    if (b.year) metaParts.push(b.year);
    if (b.filesize) metaParts.push(b.filesize);
    const extras = [b.language, b.publisher].filter(Boolean).join(' · ');
    const metaText = metaParts.join(' · ') || '电子书';

    let coverHtml = '';
    if (ZL.showCover) {
      const imgTag = b.cover ? `<img class="zlib-cover-img" data-cover-src="/api/zlib/cover?url=${encodeURIComponent(b.cover)}" alt="">` : '';
      coverHtml = `<div class="zlib-thumb" title="查看详情" onclick="openZlibDetailModal(${idx}, '${listKind}')">${ZLIB_COVER_FALLBACK_SVG}${imgTag}</div>`;
    }

    const actionHtml = buildZlibRowActionHtml(b, idx, task, busyOther, listKind);
    const extBadge = showExtChip ? `<span class="chip sm">${esc(b.extension || 'EPUB')}</span>` : '';
    const expandedCls = ZL.expandedMap[b.id] ? ' is-expanded' : '';

    return `
      <div class="bs-res-row zlib-res-row${expandedCls}" data-book-id="${esc(b.id)}">
        ${coverHtml}
        <div class="zlib-edition">
          <button type="button" class="bs-open bs-res-head" onclick="openZlibDetailModal(${idx}, '${listKind}')">
            <span class="bs-res-title">${esc(b.title || '未命名书籍')}</span>
            ${extBadge}
          </button>
          <button type="button" class="bs-res-main bs-res-meta bs-edition" title="展开版本信息"
            aria-expanded="${!!ZL.expandedMap[b.id]}" onclick="toggleZlibRowExpand(this.closest('[data-book-id]').dataset.bookId)">
            ${esc(metaText)}${extras ? `<span class="zlib-edition-extra"> · ${esc(extras)}</span>` : ''}
          </button>
          <button type="button" class="zlib-row-detail-link" onclick="event.stopPropagation();openZlibDetailModal(${idx}, '${listKind}')">详情与评论 →</button>
        </div>
        <div class="bs-res-actions">${actionHtml}</div>
      </div>
    `;
  }).join('');
}

function buildZlibDownloadedBodyHtml() {
  if (ZL.downloadedLoading && !ZL.downloadedBooks.length) {
    return '<div class="zlib-home-note">正在读取账号下载记录…</div>';
  }
  if (ZL.downloadedError && !ZL.downloadedBooks.length) {
    return `<div class="zlib-home-note">${esc(ZL.downloadedError)}</div>`;
  }
  if (!ZL.downloadedBooks.length) {
    return '<div class="zlib-home-note">暂无下载记录</div>';
  }
  let dlBody = buildZlibListRowsHtml(ZL.downloadedBooks, 'downloaded', true);
  if (ZL.downloadedPage < ZL.downloadedTotalPages) {
    dlBody += `<div class="bs-more-wrap" style="display:flex"><button type="button" class="btn btn-soft btn-sm" id="zlibDlHistMoreBtn" onclick="loadZlibDownloadedHistory(${ZL.downloadedPage + 1}, true, true)">加载更多（第 ${ZL.downloadedPage}/${ZL.downloadedTotalPages} 页）</button></div>`;
  }
  return dlBody;
}

function renderZlibDownloadedModalBody() {
  const bodyEl = document.getElementById('zlibDownloadedList');
  if (!bodyEl) return;
  resetZlibCoverQueue();
  bodyEl.innerHTML = buildZlibDownloadedBodyHtml();
  if (ZL.downloadedModalOpen && ZL.downloadedBooks.length > 0) {
    enqueueZlibVisibleCovers('#zlibDownloadedList');
  }
  renderZlibActiveTaskBar();
}

function openZlibDownloadedModal() {
  ZL.downloadedModalOpen = true;
  renderZlibDownloadedModalBody();
  openModal('zlibDownloadedModal');
  if (ZL.configured && !ZL.downloadedLoaded && !ZL.downloadedLoading) {
    loadZlibDownloadedHistory(1, false, false);
  }
}

function closeZlibDownloadedModal() {
  ZL.downloadedModalOpen = false;
  resetZlibCoverQueue();
  closeModal('zlibDownloadedModal');
  if (ZL.searched && ZL.books.length > 0) {
    enqueueZlibVisibleCovers('#zlibResultList');
  }
  renderZlibActiveTaskBar();
}

async function loadZlibDownloadedHistory(page, append, force) {
  if (!ZL.configured || ZL.downloadedLoading) return;
  const targetPage = page || 1;
  ZL.downloadedLoading = true;
  ZL.downloadedError = '';
  const refBtn = document.getElementById('zlibDlHistRefreshBtn');
  if (refBtn) {
    refBtn.disabled = true;
    refBtn.textContent = '刷新中…';
  }
  const moreBtn = document.getElementById('zlibDlHistMoreBtn');
  if (moreBtn && append) {
    moreBtn.disabled = true;
    moreBtn.textContent = '加载中…';
  }
  if (!append && !ZL.downloadedBooks.length && ZL.downloadedModalOpen) {
    renderZlibDownloadedModalBody();
  }

  try {
    const r = await fetch(`/api/zlib/downloaded?page=${targetPage}&limit=10`);
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok) {
      throw new Error(d.error || '加载下载记录失败');
    }
    const items = Array.isArray(d.books) ? d.books : [];
    ZL.downloadedBooks = append ? ZL.downloadedBooks.concat(items) : items;
    ZL.downloadedPage = d.page || targetPage;
    ZL.downloadedTotalPages = d.totalPages || ZL.downloadedPage;
    ZL.downloadedLoaded = true;
  } catch (e) {
    ZL.downloadedError = e.message || '加载失败';
    ZL.downloadedLoaded = true;
    if (force) toast(ZL.downloadedError, 'warn');
  } finally {
    ZL.downloadedLoading = false;
    const btn = document.getElementById('zlibDlHistRefreshBtn');
    if (btn) {
      btn.disabled = false;
      btn.textContent = '刷新';
    }
    if (ZL.downloadedModalOpen) {
      renderZlibDownloadedModalBody();
    }
  }
}

function renderZlibEmptyHome() {
  const list = document.getElementById('zlibResultList');
  const moreWrap = document.getElementById('zlibMoreWrap');
  if (moreWrap) moreWrap.style.display = 'none';
  if (!list) return;

  resetZlibCoverQueue();

  const histHtml = typeof buildDiscoverHistorySectionHtml === 'function' ? buildDiscoverHistorySectionHtml() : '';
  const html = `<div class="zlib-empty-home">
    ${histHtml}
    <div class="zlib-dl-link-wrap">
      <button type="button" class="zlib-dl-link" id="zlibDlOpenBtn" onclick="openZlibDownloadedModal()">
        <span>下载记录</span>
        <svg class="ic ic-xs" viewBox="0 0 24 24" aria-hidden="true"><polyline points="9 6 15 12 9 18"/></svg>
      </button>
    </div>
  </div>`;

  list.innerHTML = html;
}

function renderZlibResults() {
  renderZlibActiveTaskBar();
  const list = document.getElementById('zlibResultList');
  const moreWrap = document.getElementById('zlibMoreWrap');
  if (!list) return;

  if (!ZL.searched) {
    renderZlibEmptyHome();
    return;
  }

  resetZlibCoverQueue();
  if (!ZL.books.length) {
    list.innerHTML = `<div class="bs-empty-box"><div>未找到匹配电子书，可尝试切换格式或关键词</div></div>`;
    if (moreWrap) moreWrap.style.display = 'none';
    return;
  }

  const effExt = ZL.resultExt || ZL.ext;
  const showExtChip = effExt === 'all' || effExt === 'kindle';
  list.innerHTML = discoverCount(ZL.books.length) + buildZlibListRowsHtml(ZL.books, 'search', showExtChip);

  enqueueZlibVisibleCovers();

  if (moreWrap) {
    const hasMore = ZL.page < ZL.totalPages;
    moreWrap.style.display = hasMore ? 'flex' : 'none';
    const moreBtn = document.getElementById('zlibMoreBtn');
    if (moreBtn && hasMore) {
      moreBtn.textContent = `加载更多（第 ${ZL.page}/${ZL.totalPages} 页）`;
    }
  }
}

function renderZlibDetailBody(detail, loadingDesc, errMsg) {
  const titleEl = document.getElementById('zlibDetailTitle');
  const bodyEl = document.getElementById('zlibDetailBody');
  if (!titleEl || !bodyEl || !detail) return;
  titleEl.textContent = detail.title || '书籍详情';

  let coverHtml = '';
  if (ZL.showCover) {
    const imgTag = detail.cover ? `<img src="/api/zlib/cover?url=${encodeURIComponent(detail.cover)}" alt="" onload="this.classList.add('is-loaded')" onerror="this.remove()">` : '';
    coverHtml = `<div class="zlib-detail-cover">${ZLIB_COVER_FALLBACK_SVG}${imgTag}</div>`;
  }

  const lines = [];
  if (detail.author) lines.push(`<div class="zlib-detail-kv"><strong>作者：</strong>${esc(detail.author)}</div>`);
  if (detail.publisher) lines.push(`<div class="zlib-detail-kv"><strong>出版社：</strong>${esc(detail.publisher)}</div>`);
  const specs = [];
  if (detail.year) specs.push(detail.year);
  if (detail.pages) specs.push(`${detail.pages} 页`);
  if (detail.language) specs.push(detail.language);
  if (detail.extension) specs.push(detail.extension);
  if (detail.filesize) specs.push(detail.filesize);
  if (specs.length) lines.push(`<div class="zlib-detail-kv"><strong>版本：</strong>${esc(specs.join(' · '))}</div>`);
  if (detail.isbn) lines.push(`<div class="zlib-detail-kv"><strong>ISBN：</strong>${esc(detail.isbn)}</div>`);

  let descHtml = '';
  if (detail.description) {
    descHtml = `<div class="zlib-detail-desc">${esc(detail.description)}</div>`;
  } else if (loadingDesc) {
    descHtml = `<div class="zlib-detail-desc is-muted">正在获取书籍简介…</div>`;
  } else if (errMsg) {
    descHtml = `<div class="zlib-detail-desc is-muted">${esc(errMsg)}</div>`;
  } else {
    descHtml = `<div class="zlib-detail-desc is-muted">暂无简介</div>`;
  }

  bodyEl.innerHTML = `
    <div class="zlib-detail-top">
      ${coverHtml}
      <div class="zlib-detail-meta">${lines.join('') || '<div class="zlib-detail-kv">暂无补充信息</div>'}</div>
    </div>
  `;
  document.getElementById('zlibDetailIntro').innerHTML = descHtml;
}

function switchZlibDetailTab(comments) {
  const session = ZL.detailSession;
  if (!session) return;
  const tabs = document.getElementById('zlibDetailTabs');
  tabs.classList.toggle('show-comments', comments);
  tabs.querySelectorAll('button').forEach((btn, i) => {
    const active = (i === 1) === comments;
    btn.classList.toggle('active', active);
    btn.setAttribute('aria-pressed', String(active));
  });
  document.getElementById('zlibDetailIntro').hidden = comments;
  document.getElementById('zlibDetailComments').hidden = !comments;
  if (!comments || session.started) return;
  session.started = true;
  if (session.page) renderZlibComments(session);
  else loadZlibComments();
}

function zlibCommentHtml(row, replyTo) {
  const text = row.text;
  const lines = Array.from(text.slice(0, 220)).slice(0, 110).join('').split('\n', 4).join('\n');
  const long = lines.length < text.length;
  const author = esc(row.name || '匿名读者');
  const name = replyTo ? `${author} 回复 ${esc(replyTo)}` : author;
  return `<div class="zlib-comment-by"><strong>${name}</strong><time>${esc(row.date)}</time></div>
    <div class="zlib-comment-text">${esc(lines)}${long ? '<span>…</span><span hidden>' + esc(text.slice(lines.length)) + '</span>' : ''}</div>
    ${long ? '<button type="button" class="zlib-text-btn" aria-expanded="false" onclick="toggleZlibComment(this)">展开全文</button>' : ''}`;
}

function toggleZlibComment(btn) {
  const expand = btn.getAttribute('aria-expanded') !== 'true';
  const [dots, rest] = btn.previousElementSibling.children;
  dots.hidden = expand;
  rest.hidden = !expand;
  btn.textContent = expand ? '收起' : '展开全文';
  btn.setAttribute('aria-expanded', String(expand));
}

function appendZlibReplies(thread) {
  if (!thread.el || !thread.replies.length) return;
  let details = thread.el.querySelector('details');
  if (!details) {
    details = document.createElement('details');
    details.appendChild(document.createElement('summary'));
    thread.el.appendChild(details);
  }
  details.firstElementChild.textContent = thread.replies.length + ' 条回复';
  const added = thread.replies.slice(details.childElementCount - 1);
  details.insertAdjacentHTML('beforeend', added.map(r =>
    `<div class="zlib-comment-reply">${zlibCommentHtml(r.row, r.to)}</div>`).join(''));
}

function renderZlibComments(session) {
  const { items, nextOffset } = session.page;
  // Parents precede replies. Append only new rows so loading another page
  // preserves the expanded text and open replies in existing threads.
  const changed = new Set();
  for (const row of items.slice(session.byID.size)) {
    const parent = session.byID.get(row.parentId);
    const thread = parent ? parent.thread : { post: row, replies: [] };
    if (parent) {
      thread.replies.push({ row, to: parent.name });
      if (thread.el) changed.add(thread);
    } else session.threads.push(thread);
    session.byID.set(row.id, { thread, name: row.name || '匿名读者' });
  }
  changed.forEach(appendZlibReplies);
  document.getElementById('zlibCommentCount').textContent = items.length + (nextOffset ? '+' : '');
  showMoreZlibComments();
}

function showMoreZlibComments() {
  const s = ZL.detailSession;
  if (!s || !s.page) return;
  const batch = s.threads.slice(s.shown, s.shown + 5);
  const list = document.getElementById('zlibCommentList');
  for (const thread of batch) {
    thread.el = document.createElement('article');
    thread.el.className = 'zlib-comment';
    thread.el.innerHTML = zlibCommentHtml(thread.post);
    appendZlibReplies(thread);
    list.appendChild(thread.el);
  }
  s.shown += batch.length;
  const local = s.shown < s.threads.length;
  const more = local || s.page.nextOffset;
  document.getElementById('zlibCommentStatus').innerHTML = more
    ? `<button type="button" class="btn btn-soft btn-sm" onclick="${local ? 'showMoreZlibComments()' : 'loadZlibComments()'}">加载更多评论</button>`
    : (s.shown ? '' : '暂无评论');
}

async function loadZlibComments() {
  const s = ZL.detailSession;
  if (!s || s.loading) return;
  const status = document.getElementById('zlibCommentStatus');
  const offset = s.page?.nextOffset || 0;
  s.loading = true;
  status.textContent = '正在加载评论…';
  try {
    const r = await fetch('/api/zlib/comments', {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ id: ZL.detailBook.id, offset }), signal: s.controller.signal,
    });
    if (s !== ZL.detailSession) return;
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (s !== ZL.detailSession) return;
    if (!r.ok || !d.ok || !Array.isArray(d.comments)) throw new Error(d.error || '评论加载失败');
    const added = new Map();
    for (const row of d.comments) {
      if (!s.byID.has(row.id)) added.set(row.id, row);
    }
    const nextOffset = added.size && d.nextOffset > offset ? d.nextOffset : 0;
    s.page = { items: (s.page?.items || []).concat(Array.from(added.values())), nextOffset };
    // Small session-only cache. No persistent storage, avatar requests or refresh timer.
    ZL.commentCache.delete(s.key);
    if (s.page.items.length <= 500) ZL.commentCache.set(s.key, s.page);
    if (ZL.commentCache.size > 6) ZL.commentCache.delete(ZL.commentCache.keys().next().value);
    renderZlibComments(s);
  } catch (e) {
    if (s !== ZL.detailSession) return;
    status.innerHTML = esc(e.message || '评论加载失败') +
      '<button type="button" class="btn btn-soft btn-sm" onclick="loadZlibComments()">重试</button>';
  } finally {
    s.loading = false;
  }
}

function syncZlibDetailButton() {
  const btn = document.getElementById('zlibDetailDlBtn');
  const b = ZL.detailBook;
  if (!btn || !b) return;
  const task = ZL.activeTask;
  const isCurrent = task && task.bookId === b.id;
  if (isCurrent && task.state === 'downloading') {
    btn.disabled = true;
    btn.textContent = task.percent > 0 ? `下载中 ${task.percent}%` : '下载中…';
    return;
  }
  if (isCurrent && task.state === 'importing') {
    btn.disabled = true;
    btn.textContent = '导入中…';
    return;
  }
  if (b.onShelf || (isCurrent && task.state === 'done' && !task.pendingImport)) {
    btn.disabled = true;
    btn.textContent = '已在书架';
    return;
  }
  if (isCurrent && task.state === 'done' && task.pendingImport) {
    btn.disabled = true;
    btn.textContent = '待导入';
    return;
  }
  if (isZlibQuotaExhausted()) {
    btn.disabled = true;
    btn.textContent = '今日次数已用完';
    return;
  }
  const busyOther = !!(task && (task.state === 'downloading' || task.state === 'importing'));
  btn.disabled = busyOther;
  btn.textContent = busyOther ? '已有下载任务' : '下载';
}

function closeZlibDetailModal() {
  ZL.detailSession?.controller.abort();
  ZL.detailSession = null;
  ZL.detailBook = null;
  closeModal('zlibDetailModal');
}

async function openZlibDetailModal(idx, listKind) {
  const srcList = listKind === 'downloaded' ? ZL.downloadedBooks : ZL.books;
  const base = srcList[idx];
  if (!base) return;
  const key = `${base.id}:${base.hash}`;
  const cached = ZL.detailCache[key];
  ZL.detailSession?.controller.abort();
  const session = {
    key, controller: new AbortController(), page: ZL.commentCache.get(key),
    threads: [], byID: new Map(), shown: 0,
  };
  ZL.detailSession = session;
  document.getElementById('zlibCommentList').textContent = '';
  document.getElementById('zlibCommentStatus').textContent = '';
  document.getElementById('zlibCommentCount').textContent = session.page
    ? session.page.items.length + (session.page.nextOffset ? '+' : '') : '';
  switchZlibDetailTab(false);
  ZL.detailBook = cached ? Object.assign({}, base, cached, { onShelf: base.onShelf || cached.onShelf }) : Object.assign({}, base);
  renderZlibDetailBody(ZL.detailBook, !cached, '');
  document.getElementById('zlibDetailBody').scrollTop = 0;
  document.getElementById('zlibDetailIntro').scrollTop = 0;
  syncZlibDetailButton();
  openModal('zlibDetailModal');
  if (cached) return;

  try {
    const r = await fetch('/api/zlib/detail', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ id: base.id, hash: base.hash }),
      signal: session.controller.signal,
    });
    if (session !== ZL.detailSession) return;
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok || !d.book) {
      throw new Error(d.error || '详情加载失败');
    }
    if (session !== ZL.detailSession) return;
    ZL.detailCache[key] = d.book;
    ZL.detailBook = Object.assign({}, base, d.book, { onShelf: base.onShelf || d.book.onShelf });
    renderZlibDetailBody(ZL.detailBook, false, '');
    syncZlibDetailButton();
  } catch (e) {
    if (session !== ZL.detailSession) return;
    renderZlibDetailBody(ZL.detailBook, false, e.message || '简介获取失败');
  }
}

function downloadFromZlibDetail() {
  if (!ZL.detailBook) return;
  const book = ZL.detailBook;
  closeZlibDetailModal();
  startZlibDownloadBook(book);
}

async function startZlibDownload(idx, listKind) {
  const srcList = listKind === 'downloaded' ? ZL.downloadedBooks : ZL.books;
  return startZlibDownloadBook(srcList[idx]);
}

async function startZlibDownloadBook(book) {
  if (!book || book.onShelf) return;
  if (isZlibQuotaExhausted()) {
    toast('今日 Z-Library 下载次数已用完', 'warn');
    return;
  }
  if (ZL.activeTask && (ZL.activeTask.state === 'downloading' || ZL.activeTask.state === 'importing')) {
    toast('当前有书籍正在下载，请稍候', 'warn');
    return;
  }

  ZL.cancelPending = false;
  ZL.activeTask = {
    taskId: '',
    bookId: book.id,
    title: book.title,
    state: 'downloading',
    percent: 0,
    message: '准备下载…',
  };
  syncZlibTaskUI();

  try {
    const r = await fetch('/api/zlib/download', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        id: book.id,
        hash: book.hash,
        title: book.title,
        ext: book.extension,
      }),
    });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok) {
      throw new Error(d.error || '发起下载失败');
    }
    const wantCancel = ZL.cancelPending;
    ZL.activeTask = d.task || ZL.activeTask;
    syncZlibTaskUI();
    if (wantCancel) {
      cancelZlibDownload();
      return;
    }
    scheduleZlibPoll();
  } catch (e) {
    ZL.cancelPending = false;
    ZL.activeTask = {
      bookId: book.id,
      state: 'error',
      message: e.message || '下载失败',
    };
    syncZlibTaskUI();
    toast(e.message || '下载失败', 'err');
  }
}

async function cancelZlibDownload() {
  if (!ZL.activeTask || ZL.activeTask.state !== 'downloading') return;
  if (!ZL.activeTask.taskId) {
    ZL.cancelPending = true;
    syncZlibTaskUI();
    return;
  }
  if (ZL.pollTimer) {
    clearTimeout(ZL.pollTimer);
    ZL.pollTimer = 0;
  }
  const tid = ZL.activeTask.taskId;
  ZL.cancelPending = true;
  syncZlibTaskUI();

  try {
    const r = await fetch('/api/zlib/download/cancel', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ taskId: tid }),
    });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (r.ok && d.ok) {
      ZL.activeTask = null;
      ZL.cancelPending = false;
      syncZlibTaskUI();
      if (d.cancelled) toast('已取消下载', 'info');
      return;
    }
    throw new Error(d.error || '无法取消下载');
  } catch (e) {
    ZL.cancelPending = false;
    toast(e.message || '无法取消下载', 'warn');
    syncZlibTaskUI();
    scheduleZlibPoll();
  }
}

function scheduleZlibPoll() {
  if (ZL.pollTimer) {
    clearTimeout(ZL.pollTimer);
    ZL.pollTimer = 0;
  }
  ZL.pollTimer = setTimeout(pollZlibDownloadStatus, 450);
}

async function pollZlibDownloadStatus() {
  ZL.pollTimer = 0;
  const tid = ZL.activeTask?.taskId || '';
  try {
    const r = await fetch('/api/zlib/download/status' + (tid ? '?id=' + encodeURIComponent(tid) : ''));
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (d.quota) {
      ZL.quota = d.quota;
      renderZlibQuotaBadges();
    }
    if (!d.task) {
      syncZlibTaskUI();
      return;
    }
    ZL.activeTask = d.task;
    syncZlibTaskUI();

    if (d.task.state === 'downloading' || d.task.state === 'importing') {
      scheduleZlibPoll();
      return;
    }
    if (d.task.state === 'cancelled') {
      ZL.activeTask = null;
      ZL.cancelPending = false;
      syncZlibTaskUI();
      return;
    }
    if (d.task.state === 'done') {
      if (!d.task.pendingImport && d.task.bookId) {
        ZL.books.forEach(b => {
          if (b.id === d.task.bookId) b.onShelf = true;
        });
        ZL.downloadedBooks.forEach(b => {
          if (b.id === d.task.bookId) b.onShelf = true;
        });
        syncZlibTaskUI();
      }
      toast(d.task.message || '下载完成', d.task.pendingImport ? 'warn' : 'ok');
      if (typeof loadBooks === 'function' && !d.task.pendingImport) loadBooks();
      if (typeof refreshStatus === 'function') refreshStatus(true);
      return;
    }
    if (d.task.state === 'error') {
      toast(d.task.message || '下载失败', 'err');
    }
  } catch (_) {
    scheduleZlibPoll();
  }
}

/* Config Modal */
async function openZlibModal() {
  if (!ZL.statusLoaded) {
    await loadZlibStatus(false);
  }
  ZL.modalAuthMode = 'password';
  ZL.modalDomains = ZL.domains.length ? ZL.domains.slice(0, 3) : [''];
  ZL.modalProbeByIdx = {};
  ZL.modalAdvOpen = false;

  const emailEl = document.getElementById('zlibEmailInput');
  const pwdEl = document.getElementById('zlibPasswordInput');
  const cookieEl = document.getElementById('zlibCookieInput');
  const proxyEl = document.getElementById('zlibProxyInput');
  const coverSw = document.getElementById('zlibCoverSwitch');
  if (emailEl) emailEl.value = '';
  if (pwdEl) pwdEl.value = '';
  if (cookieEl) cookieEl.value = '';
  if (proxyEl) proxyEl.value = ZL.proxyUrl || '';
  if (coverSw) {
    coverSw.classList.toggle('is-on', !!ZL.showCover);
    coverSw.setAttribute('aria-checked', ZL.showCover ? 'true' : 'false');
  }

  syncZlibModalView();
  renderZlibDomainRows(false);
  openModal('zlibModal');
  if (ZL.loggedIn) {
    loadZlibStatus(true).then(() => syncZlibModalView());
  }
}

function closeZlibModal() {
  closeModal('zlibModal');
}

function syncZlibModalView() {
  const inBox = document.getElementById('zlibLoggedInCard');
  const outBox = document.getElementById('zlibLoggedOutCard');
  const saveBtn = document.getElementById('zlibSaveBtn');
  if (inBox) inBox.style.display = ZL.loggedIn ? 'flex' : 'none';
  if (outBox) outBox.style.display = ZL.loggedIn ? 'none' : 'block';
  if (saveBtn) saveBtn.textContent = ZL.loggedIn ? '保存设置' : '登录并保存';

  const accEl = document.getElementById('zlibModalAccount');
  const qEl = document.getElementById('zlibModalQuota');
  if (accEl) accEl.textContent = ZL.accountLabel || '已登录';
  if (qEl) {
    qEl.textContent = (ZL.quota && ZL.quota.known)
      ? `今日剩余 ${ZL.quota.remaining} / ${ZL.quota.limit} 本`
      : '凭证有效';
  }

  const isPwd = ZL.modalAuthMode === 'password';
  const authInd = document.getElementById('zlibAuthInd');
  if (authInd) authInd.style.transform = `translateX(${isPwd ? 0 : 100}%)`;
  document.querySelectorAll('#zlibAuthSeg button').forEach((b, i) => {
    b.classList.toggle('active', (i === 0 && isPwd) || (i === 1 && !isPwd));
  });
  const pwdBox = document.getElementById('zlibAuthPwdFields');
  const ckBox = document.getElementById('zlibAuthCookieFields');
  if (pwdBox) pwdBox.classList.toggle('is-active', isPwd);
  if (ckBox) ckBox.classList.toggle('is-active', !isPwd);

  const advWrap = document.getElementById('zlibAdvCollapse');
  const advArrow = document.getElementById('zlibAdvArrow');
  if (advWrap) advWrap.classList.toggle('is-open', ZL.modalAdvOpen);
  if (advArrow) advArrow.classList.toggle('is-open', ZL.modalAdvOpen);
}

function switchZlibAuthMode(mode) {
  ZL.modalAuthMode = mode === 'cookie' ? 'cookie' : 'password';
  syncZlibModalView();
}

function toggleZlibAdvanced() {
  ZL.modalAdvOpen = !ZL.modalAdvOpen;
  syncZlibModalView();
}

function toggleZlibCoverSwitch() {
  const sw = document.getElementById('zlibCoverSwitch');
  if (!sw) return;
  const next = !sw.classList.contains('is-on');
  sw.classList.toggle('is-on', next);
  sw.setAttribute('aria-checked', next ? 'true' : 'false');
}

function collectZlibDomainInputs() {
  const rows = document.querySelectorAll('#zlibDomainRows .zlib-domain-input');
  const list = [];
  rows.forEach(inp => list.push((inp.value || '').trim()));
  if (!list.length) list.push('');
  ZL.modalDomains = list.slice(0, 3);
  return ZL.modalDomains;
}

function renderZlibDomainRows(animateLast) {
  const wrap = document.getElementById('zlibDomainRows');
  const addBtn = document.getElementById('zlibAddDomainBtn');
  if (!wrap) return;

  if (!ZL.modalDomains.length) ZL.modalDomains = [''];
  if (ZL.modalDomains.length > 3) ZL.modalDomains = ZL.modalDomains.slice(0, 3);

  const canDel = ZL.modalDomains.length > 1;
  wrap.innerHTML = ZL.modalDomains.map((val, idx) => {
    const pr = ZL.modalProbeByIdx[idx];
    let badgeHtml = '';
    if (pr) {
      const cls = pr.pending ? 'is-pending' : (pr.ok ? 'is-ok' : 'is-err');
      badgeHtml = `<span class="zlib-probe-tag ${cls}">${esc(pr.message || (pr.ok ? '可用' : '不可用'))}</span>`;
    }
    const enterCls = (animateLast && idx === ZL.modalDomains.length - 1) ? ' is-entering' : '';
    return `
      <div class="zlib-domain-row${enterCls}" data-idx="${idx}">
        <div class="zlib-domain-field">
          <input class="sync-input zlib-domain-input" type="url" autocapitalize="none" autocorrect="off" spellcheck="false" value="${esc(val)}" placeholder="https://你的镜像地址" oninput="onZlibDomainInput(${idx}, this.value)">
          ${badgeHtml}
        </div>
        ${canDel ? `<button type="button" class="mini-btn zlib-domain-del" title="移除" onclick="removeZlibDomainRow(${idx})"><svg class="ic ic-xs" viewBox="0 0 24 24"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg></button>` : ''}
      </div>
    `;
  }).join('');

  if (animateLast) {
    requestAnimationFrame(() => {
      wrap.querySelectorAll('.zlib-domain-row.is-entering').forEach(el => {
        el.classList.remove('is-entering');
      });
    });
  }

  if (addBtn) {
    addBtn.style.display = ZL.modalDomains.length < 3 ? 'inline-flex' : 'none';
  }
}

function onZlibDomainInput(idx, val) {
  ZL.modalDomains[idx] = val;
  if (ZL.modalProbeByIdx[idx]) {
    delete ZL.modalProbeByIdx[idx];
    const row = document.querySelector(`#zlibDomainRows .zlib-domain-row[data-idx="${idx}"]`);
    row?.querySelector('.zlib-probe-tag')?.remove();
  }
}

function addZlibDomainRow() {
  collectZlibDomainInputs();
  if (ZL.modalDomains.length >= 3) return;
  ZL.modalDomains.push('');
  renderZlibDomainRows(true);
  const inputs = document.querySelectorAll('#zlibDomainRows .zlib-domain-input');
  inputs[inputs.length - 1]?.focus();
}

function removeZlibDomainRow(idx) {
  collectZlibDomainInputs();
  if (ZL.modalDomains.length <= 1) return;
  const row = document.querySelector(`#zlibDomainRows .zlib-domain-row[data-idx="${idx}"]`);
  const commitRemove = () => {
    ZL.modalDomains.splice(idx, 1);
    const shifted = {};
    Object.keys(ZL.modalProbeByIdx).forEach(k => {
      const i = Number(k);
      if (i < idx) shifted[i] = ZL.modalProbeByIdx[i];
      else if (i > idx) shifted[i - 1] = ZL.modalProbeByIdx[i];
    });
    ZL.modalProbeByIdx = shifted;
    renderZlibDomainRows(false);
  };
  if (row) {
    row.classList.add('is-leaving');
    setTimeout(commitRemove, 180);
  } else {
    commitRemove();
  }
}

async function probeZlibDomainsUI() {
  if (ZL.modalProbing) return;
  const rawList = collectZlibDomainInputs();
  const nonEmptyEntries = [];
  rawList.forEach((v, idx) => {
    const trimmed = v.trim();
    if (trimmed) nonEmptyEntries.push({ idx, value: trimmed });
  });
  if (!nonEmptyEntries.length) {
    toast('请先填写至少一个服务地址', 'warn');
    return;
  }

  ZL.modalProbeByIdx = {};
  nonEmptyEntries.forEach(item => {
    ZL.modalProbeByIdx[item.idx] = { pending: true, ok: false, message: '检测中…' };
  });
  renderZlibDomainRows(false);

  const proxyUrl = (document.getElementById('zlibProxyInput')?.value || '').trim();
  const btn = document.getElementById('zlibProbeBtn');
  ZL.modalProbing = true;
  if (btn) {
    btn.disabled = true;
    btn.textContent = '测活中…';
  }
  try {
    const r = await fetch('/api/zlib/probe', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ domains: nonEmptyEntries.map(x => x.value), proxyUrl }),
    });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok) {
      throw new Error(d.error || '测活失败');
    }
    const results = Array.isArray(d.results) ? d.results : [];
    let okCount = 0;
    nonEmptyEntries.forEach((entry, pos) => {
      const item = results[pos];
      if (item) {
        if (item.ok) okCount++;
        ZL.modalProbeByIdx[entry.idx] = item;
      } else {
        ZL.modalProbeByIdx[entry.idx] = { ok: false, message: '未返回结果' };
      }
    });
    renderZlibDomainRows(false);
    if (okCount === nonEmptyEntries.length) {
      toast(`全部 ${okCount} 个地址可用`, 'ok');
    } else if (okCount > 0) {
      toast(`${okCount}/${nonEmptyEntries.length} 个地址可用`, 'warn');
    } else {
      toast('所填地址暂不可用，请检查域名或开启代理', 'err');
    }
  } catch (e) {
    nonEmptyEntries.forEach(entry => {
      ZL.modalProbeByIdx[entry.idx] = { ok: false, message: e.message || '测活失败' };
    });
    renderZlibDomainRows(false);
    toast(e.message || '测活失败', 'err');
  } finally {
    ZL.modalProbing = false;
    if (btn) {
      btn.disabled = false;
      btn.textContent = '测活';
    }
  }
}

async function saveZlibModal() {
  if (ZL.modalSaving) return;
  const domains = collectZlibDomainInputs().filter(Boolean);
  if (!domains.length) {
    toast('请填写至少一个 https:// 服务地址', 'warn');
    return;
  }
  const proxyUrl = (document.getElementById('zlibProxyInput')?.value || '').trim();
  const coverSw = document.getElementById('zlibCoverSwitch');
  const showCover = !!(coverSw && (coverSw.classList.contains('is-on') || coverSw.getAttribute('aria-checked') === 'true'));

  const btn = document.getElementById('zlibSaveBtn');
  ZL.modalSaving = true;
  if (btn) {
    btn.disabled = true;
    btn.textContent = ZL.loggedIn ? '保存中…' : '登录中…';
  }

  try {
    let r;
    if (ZL.loggedIn) {
      r = await fetch('/api/zlib/config', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ domains, proxyUrl, showCover }),
      });
    } else {
      const payload = {
        mode: ZL.modalAuthMode,
        domains,
        proxyUrl,
        showCover,
      };
      if (ZL.modalAuthMode === 'password') {
        payload.email = (document.getElementById('zlibEmailInput')?.value || '').trim();
        payload.password = document.getElementById('zlibPasswordInput')?.value || '';
        if (!payload.email || !payload.password) {
          throw new Error('请输入 Z-Library 邮箱和密码');
        }
      } else {
        payload.cookieText = (document.getElementById('zlibCookieInput')?.value || '').trim();
        if (!payload.cookieText) {
          throw new Error('请粘贴 Cookie 内容');
        }
      }
      r = await fetch('/api/zlib/login', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload),
      });
    }

    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok) {
      throw new Error(d.error || '保存失败');
    }
    const wasConfigured = ZL.configured;
    applyZlibStatusData(d.status || {});
    if (!wasConfigured && ZL.configured) {
      ZL.downloadedModalOpen = false;
      ZL.downloadedLoaded = false;
      ZL.downloadedBooks = [];
    }
    closeZlibModal();
    toast(ZL.loggedIn ? 'Z-Library 配置已保存' : '已保存', 'ok');
  } catch (e) {
    toast(e.message || '保存失败', 'err');
  } finally {
    ZL.modalSaving = false;
    syncZlibModalView();
    if (btn) btn.disabled = false;
  }
}

async function logoutZlib() {
  try {
    const r = await fetch('/api/zlib/logout', { method: 'POST' });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok) {
      throw new Error(d.error || '退出失败');
    }
    ZL.books = [];
    ZL.searched = false;
    ZL.activeTask = null;
    ZL.downloadedModalOpen = false;
    closeModal('zlibDownloadedModal');
    ZL.downloadedLoaded = false;
    ZL.downloadedBooks = [];
    ZL.downloadedError = '';
    ZL.quotaAutoRefreshed = false;
    ZL.detailCache = {};
    applyZlibStatusData(d.status || {});
    ZL.modalDomains = ZL.domains.length ? ZL.domains.slice(0, 3) : [''];
    syncZlibModalView();
    renderZlibDomainRows(false);
    toast('已退出 Z-Library 账号', 'ok');
  } catch (e) {
    toast(e.message || '退出失败', 'err');
  }
}

initSearchEngineSelect();
initZlibExtSelect();
syncSearchEngineUI();
