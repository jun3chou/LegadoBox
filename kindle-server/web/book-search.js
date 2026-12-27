/* Legado Book Search Sub-Pane (Integrated in View 2: Sources / Search) */
const BS_SCOPES_STORAGE_KEY = 'kd_bs_scopes';
const BS_CHECK_SVG = '<svg class="ic ic-xs csel-check" viewBox="0 0 24 24"><polyline points="20 6 9 17 4 12"/></svg>';

function loadSavedBookSearchScopes() {
  try {
    const raw = JSON.parse(localStorage.getItem(BS_SCOPES_STORAGE_KEY) || '[]');
    if (!Array.isArray(raw)) return [];
    return Array.from(new Set(raw.map(x => String(x || '').trim()).filter(Boolean)));
  } catch (_) {
    return [];
  }
}

function saveBookSearchScopes(scopes) {
  try {
    localStorage.setItem(BS_SCOPES_STORAGE_KEY, JSON.stringify(scopes || []));
  } catch (_) {}
}

const BS = {
  sources: [],
  enabledList: [],
  sourcesLoaded: false,
  sourcesLoading: false,
  sourcesError: '',
  running: false,
  abortCtrl: null,
  searchGen: 0,
  query: '',
  scopes: loadSavedBookSearchScopes(),
  activeScopes: [],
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

const BS_ICON_SEARCH = '<svg class="ic ic-sm" viewBox="0 0 24 24"><circle cx="11" cy="11" r="7"/><line x1="21" y1="21" x2="16.65" y2="16.65"/></svg>';
const BS_ICON_STOP = '<svg class="ic ic-sm" viewBox="0 0 24 24"><rect x="6" y="6" width="12" height="12" rx="2"/></svg>';
const DISCOVER_HISTORY_KEY = 'kd_zlib_history';
const DISCOVER_HISTORY_MAX = 6;

// Shared by the four channels. Keep the stylesheet in the versioned search
// asset so opening the page doesn't require a second request to the reader.
function initDiscoverLayout() {
  const style = document.createElement('style');
  style.textContent = `
    #view2 .shelf-card-head { margin-bottom:12px }
    #searchEngineSel { min-width:0 }
    #searchEngineSelBtn {
      font-size:16px; font-weight:650; border:0; width:auto; background:none;
      padding:0; gap:5px; box-shadow:none;
    }
    #searchEngineSelBtn svg { width:16px; height:16px; color:var(--ink) }
    #bookSearchActions { gap:15px }
    #srcImportMenu { right:min(0px, calc(100vw - 380px)) }
    #bookSearchActions button {
      background:none; border:0; padding:0; font-size:12.5px;
      font-weight:500; gap:4px; box-shadow:none;
    }
    #bookSearchActions svg { width:16px; height:16px }
    #unifiedSearchBar { gap:8px; margin-bottom:0 }
    #view2 .bs-controls-row { gap:7px }
    #discoverQueryInputWrap .input, #view2 .bs-controls-row .csel-btn {
      height:38px; border:0; border-radius:999px; background:var(--card);
      font-size:13px; box-shadow:0 1px 3px rgba(15,23,42,0.04);
    }
    html[data-theme="dark"] #discoverQueryInputWrap .input,
    html[data-theme="dark"] #view2 .bs-controls-row .csel-btn {
      background:var(--surface); box-shadow:none;
    }
    #discoverQueryInputWrap .input:focus { box-shadow:inset 0 0 0 1px var(--info) }
    #view2 .bs-controls-row .csel-btn { font-size:12px; padding:0 10px 0 12px }
    #discoverSearchGoBtn:not(.is-stop) { background:var(--accent); color:var(--accent-fg) }
    #discoverSearchGoBtn { width:38px; height:38px; border:0; border-radius:999px; box-shadow:none }
    #discoverSearchGoBtn svg { width:17px; height:17px }
    #view2 .zlib-switch-pane { padding-top:10px }
    #view2 .bs-res-row { border-radius:0; padding:12px 0; gap:9px }
    #view2 .bs-res-row:last-child { padding-bottom:4px }
    #view2 .bs-res-head { flex-wrap:nowrap; align-items:center }
    #view2 .bs-res-row:not(.is-expanded) :is(.bs-res-title,.bs-res-meta) {
      display:block; white-space:nowrap; overflow:hidden; text-overflow:ellipsis;
    }
    #view2 .bs-res-meta { margin-top:4px }
    #view2 :is(.bs-res-actions,.bs-res-act) .btn:where(:not(.is-busy)) {
      color:var(--ink); background:var(--card); border:0; box-shadow:0 1px 3px rgba(15,23,42,0.06);
      min-width:64px; height:32px; padding:0 11px; border-radius:999px;
    }
    html[data-theme="dark"] #view2 :is(.bs-res-actions,.bs-res-act) .btn:where(:not(.is-busy)) {
      background:var(--surface); box-shadow:none;
    }
    #view2 .bs-res-actions .btn.bs-on-shelf {
      background:none; color:var(--ok); padding:0 4px; gap:2px;
    }
    .bs-open, .bs-edition {
      font:inherit; text-align:left; color:inherit; padding:0; border:0;
      background:none; cursor:pointer; min-width:0; width:100%;
    }
    .zlib-edition { flex:1; min-width:0 }
    .zlib-edition .bs-open { display:flex }
    .bs-edition { display:block }
    .bs-edition[aria-expanded=false] .zlib-edition-extra { display:none }
    .zlib-res-row .bs-edition { font-size:12px; color:var(--muted) }
    .bs-edition[aria-expanded=true] { overflow-wrap:anywhere }
    #bookSearchStatus:not(.is-err) { padding:0; border:0; background:none; margin:5px 0 2px }
    #bookSearchStatus .bs-status-top { align-items:baseline; flex-wrap:wrap }
    #bookSearchStatusText { font-weight:600; color:var(--ink); font-size:13px }
    #bookSearchStatus.is-err #bookSearchStatusText { color:var(--err) }
    .bs-summary {
      margin:5px 0 2px; font-size:13px; color:var(--ink); font-weight:600;
    }
    #bsDiagnostics {
      cursor:pointer; border:0; background:none; color:var(--muted);
      padding:6px 0; margin:-6px 0; display:flex; align-items:center; gap:4px; font-size:12px;
    }
    #bsDiagnostics::before { content:""; width:6px; height:6px; border-radius:50%; background:var(--warn) }
    #bsDiagnostics[aria-expanded=true] svg { transform:rotate(90deg) }
    #bookSearchDiagChips { background:var(--card); padding:10px; border-radius:10px; font-size:12px; color:var(--muted); box-shadow:0 1px 3px rgba(15,23,42,0.04) }
    html[data-theme="dark"] #bookSearchDiagChips { background:var(--surface); box-shadow:none }
    #view2 .zlib-home-head { color:var(--ink); font-size:13px; padding:0 }
    #view2 .zlib-home-head span { display:flex; align-items:center; gap:6px }
    #view2 .zlib-hist-chip { border:0; border-radius:999px; padding:7px 12px; max-width:100%; overflow:hidden; white-space:nowrap; text-overflow:ellipsis; background:var(--card); box-shadow:0 1px 3px rgba(15,23,42,0.04) }
    html[data-theme="dark"] #view2 .zlib-hist-chip { background:var(--surface); box-shadow:none }
    #view2 .zlib-hist-chips { gap:8px }
    #view2 .zlib-empty-home { padding:8px 0 3px }
    #view2 .zlib-empty-box { padding:18px 4px 11px; gap:12px }
    #view2 .zlib-empty-box button { background:var(--accent); color:var(--accent-fg); border:0; box-shadow:none; border-radius:999px; min-height:34px; padding:0 16px }
    #view2 .zlib-empty-icon { background:var(--card); border:0; width:48px; height:48px; border-radius:16px; box-shadow:0 1px 3px rgba(15,23,42,0.04) }
    html[data-theme="dark"] #view2 .zlib-empty-icon { background:var(--surface); box-shadow:none }
    #view2 .zlib-empty-icon svg { width:24px; height:24px }
    #view2 .zlib-quota-pill { border:0; background:var(--card); box-shadow:0 1px 3px rgba(15,23,42,0.04) }
    html[data-theme="dark"] #view2 .zlib-quota-pill { background:var(--surface); box-shadow:none }
    #view2 .zlib-empty-box .zlib-quota-dot { display:none }
    #view2 .wd-dir-icon { background:var(--info-soft); color:var(--info) }
    #view2 .wd-dir-row { border-radius:0; padding-inline:0 }
    #view2 .wd-dir-name { white-space:nowrap; overflow:hidden; text-overflow:ellipsis }
    :is(#bookSearchDetailModal,#zlibDetailModal,#kmoeComicModal) .modal-title {
      font-size:16px; font-weight:650; line-height:1.4; min-width:0;
    }
    #bsDetailAddBtn, #zlibDetailDlBtn, #kmoeBatchDlBtn { background:var(--accent); color:var(--accent-fg); border:0 }
    .bs-detail-card .bs-detail-scroll { min-height:0; overflow-y:auto; overscroll-behavior:contain; touch-action:pan-y }
    #bsDetailBadges .chip { max-width:100%; overflow:hidden; text-overflow:ellipsis; display:block }
    #bsDetailAuthor, #kmoeComicMeta { overflow-wrap:anywhere }
    @media (max-width:360px) {
      #bookSearchActions { gap:12px }
      #bookSearchActions button { font-size:12px }
      #bookSearchActions svg { display:none }
      #unifiedSearchBar, #view2 .bs-controls-row { gap:5px }
      #view2 .bs-controls-row .csel-btn { padding:0 8px 0 10px }
      #discoverQueryInputWrap .input:placeholder-shown { padding-right:4px }
    }
  `;
  document.head.append(style);

  document.getElementById('bsPreviewLinkBtn').insertAdjacentHTML('afterbegin',
    '<svg class="ic" aria-hidden="true" viewBox="0 0 24 24"><path d="M10 13a5 5 0 0 0 7 .5l4-4a5 5 0 0 0-7-7l-2.4 2.4 M14 11a5 5 0 0 0-7-.5l-4 4a5 5 0 0 0 7 7l2.4-2.4"/></svg>');
  document.getElementById('bsManageSourcesBtn').insertAdjacentHTML('afterbegin',
    '<svg class="ic" aria-hidden="true" viewBox="0 0 24 24"><path d="M3 4h4v16H3zM9 4h4v16H9zM15 5l4-1 3 15-4 1z"/></svg>');

  document.getElementById('bookSearchStatusText').setAttribute('role', 'status');
  const input = document.getElementById('discoverQueryInput');
  input.onkeydown = event => {
    if (event.key !== 'Enter' || event.isComposing) return;
    event.preventDefault();
    if (ZL.engine === 'webdav') input.blur();
    else onDiscoverSearchGo();
  };
  // Keep header and actions reachable when a long book title or the keyboard
  // leaves little vertical space.
  const top = document.querySelector('#bookSearchDetailModal .bs-detail-top');
  const body = document.createElement('div');
  body.className = 'bs-detail-scroll';
  top.before(body);
  body.append(top, document.querySelector('.bs-detail-intro-wrap'), document.querySelector('.bs-detail-toc-wrap'));

  for (const [id, name] of [['zlib','Z-Library'], ['kmoe','Kmoe 漫画'], ['webdav','WebDAV 书库']]) {
    const empty = document.getElementById(id + 'EmptyBox');
    empty.querySelector('.zlib-empty-title').textContent = '连接 ' + name;
    empty.querySelector('.zlib-empty-sub').remove();
    if (id !== 'webdav') empty.querySelector('button').remove();
  }
  document.getElementById('bookSearchList').insertAdjacentHTML('afterend',
    '<div id="bsSourceGuide" class="bs-empty-box zlib-empty-box" style="display:none"></div>');
}

initDiscoverLayout();

// A single account button moves from the setup prompt to the toolbar on login.
function positionDiscoverAccount(id, configured, loaded) {
  const pill = document.getElementById(id + 'QuotaPill');
  const setup = loaded && !configured;
  const parent = document.getElementById(id + (setup ? 'EmptyBox' : 'SearchActions'));
  if (pill.parentElement !== parent) parent.append(pill);
  if (setup) {
    document.getElementById(id + 'QuotaPillText').textContent = '前往配置';
    pill.setAttribute('aria-label', '前往配置');
  }
}

function discoverCount(count) {
  return `<div class="bs-summary">${count} 条结果</div>`;
}


function loadDiscoverSearchHistory() {
  try {
    const raw = JSON.parse(localStorage.getItem(DISCOVER_HISTORY_KEY) || '[]');
    if (!Array.isArray(raw)) return [];
    return raw.map(x => String(x || '').trim()).filter(Boolean).slice(0, DISCOVER_HISTORY_MAX);
  } catch (_) {
    return [];
  }
}

function saveDiscoverSearchHistory(arr) {
  try {
    localStorage.setItem(DISCOVER_HISTORY_KEY, JSON.stringify((arr || []).slice(0, DISCOVER_HISTORY_MAX)));
  } catch (_) {}
}

function pushDiscoverSearchHistory(q) {
  const clean = String(q || '').trim();
  if (!clean) return;
  const low = clean.toLowerCase();
  const next = [clean].concat(loadDiscoverSearchHistory().filter(x => x.toLowerCase() !== low)).slice(0, DISCOVER_HISTORY_MAX);
  saveDiscoverSearchHistory(next);
  if (typeof ZL !== 'undefined') ZL.history = next;
}

function clearDiscoverSearchHistory() {
  saveDiscoverSearchHistory([]);
  if (typeof ZL !== 'undefined') {
    ZL.history = [];
    if (!ZL.searched && typeof renderZlibEmptyHome === 'function') renderZlibEmptyHome();
  }
  if (typeof KM !== 'undefined') {
    KM.history = [];
    if (!KM.searched && typeof renderKmoeEmptyHome === 'function') renderKmoeEmptyHome();
  }
  if (!BS.searched) renderBookSearchIdle();
}

function pickDiscoverHistory(idx) {
  const q = loadDiscoverSearchHistory()[idx];
  const inp = document.getElementById('discoverQueryInput');
  if (!q || !inp) return;
  inp.value = q;
  onDiscoverQueryInput();
  if (typeof ZL !== 'undefined' && ZL.engine === 'zlib') {
    if (typeof startZlibSearch === 'function') startZlibSearch(1, false);
  } else if (typeof ZL !== 'undefined' && ZL.engine === 'kmoe') {
    if (typeof startKmoeSearch === 'function') startKmoeSearch(1, false);
  } else {
    startBookSearch({ appendNextPage: false });
  }
}

function buildDiscoverHistorySectionHtml() {
  const hist = loadDiscoverSearchHistory();
  if (!hist.length) return '';
  const chips = hist.map((q, idx) =>
    `<button type="button" class="zlib-hist-chip" onclick="pickDiscoverHistory(${idx})">${esc(q)}</button>`
  ).join('');
  return `
    <div class="zlib-home-sec">
      <div class="zlib-home-head">
        <span><svg class="ic ic-sm" viewBox="0 0 24 24" aria-hidden="true"><path d="M3 12a9 9 0 1 0 9-9 9 9 0 0 0-8 5M3 3v5h5M12 7v5l3 2"/></svg>最近搜索</span>
        <button type="button" class="zlib-text-btn" onclick="clearDiscoverSearchHistory()">清空</button>
      </div>
      <div class="zlib-hist-chips">${chips}</div>
    </div>`;
}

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
    verificationRequired: 0,
    loginCheckFailed: 0,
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

function updateBookSearchScopeLabel() {
  const lbl = document.getElementById('bookSearchScopeLabel');
  if (!lbl) return;
  const enabled = BS.enabledList || [];
  if (!BS.scopes.length) {
    lbl.textContent = BS.sourcesLoaded
      ? (enabled.length > 0 ? `全部 (${enabled.length})` : '全部 (0)')
      : '全部书源';
    return;
  }
  if (BS.scopes.length === 1) {
    const found = enabled.find(it => it.source === BS.scopes[0]) || BS.sources.find(it => it.source === BS.scopes[0]);
    lbl.textContent = found ? (found.name || found.source) : BS.scopes[0];
    return;
  }
  lbl.textContent = `已选 ${BS.scopes.length} 源`;
}

function renderBookSearchScopeMenu() {
  const menu = document.getElementById('bookSearchScopeMenu');
  if (!menu) return;
  const enabled = BS.enabledList || [];
  const allLabel = BS.sourcesLoaded
    ? (enabled.length > 0 ? `全部 (${enabled.length})` : '全部 (0)')
    : '全部书源';
  const selSet = new Set(BS.scopes);
  let html = `<button type="button" class="csel-opt${BS.scopes.length === 0 ? ' is-active' : ''}" data-bs-all="1" onclick="selectAllBookSearchScopes(event)"><span class="csel-opt-t">${esc(allLabel)}</span>${BS_CHECK_SVG}</button>`;
  if (enabled.length > 0) {
    html += '<div class="csel-sep"></div>';
    html += enabled.map((it, idx) =>
      `<button type="button" class="csel-opt${selSet.has(it.source) ? ' is-active' : ''}" data-bs-idx="${idx}" onclick="toggleBookSearchScope(${idx}, event)"><span class="csel-opt-t">${esc(it.name || it.source)}</span>${BS_CHECK_SVG}</button>`
    ).join('');
  }
  menu.innerHTML = html;
}

function syncBookSearchScopeActiveClasses() {
  const menu = document.getElementById('bookSearchScopeMenu');
  if (!menu) return;
  const selSet = new Set(BS.scopes);
  const allBtn = menu.querySelector('[data-bs-all]');
  if (allBtn) allBtn.classList.toggle('is-active', BS.scopes.length === 0);
  const enabled = BS.enabledList || [];
  menu.querySelectorAll('[data-bs-idx]').forEach((el) => {
    const idx = Number(el.getAttribute('data-bs-idx'));
    const it = enabled[idx];
    el.classList.toggle('is-active', !!(it && selSet.has(it.source)));
  });
}

function selectAllBookSearchScopes(e) {
  if (e) e.stopPropagation();
  BS.scopes = [];
  saveBookSearchScopes(BS.scopes);
  syncBookSearchScopeActiveClasses();
  updateBookSearchScopeLabel();
  document.getElementById('bookSearchScope')?.classList.remove('is-open');
}

function toggleBookSearchScope(idx, e) {
  if (e) e.stopPropagation();
  const it = (BS.enabledList || [])[idx];
  if (!it || !it.source) return;
  const pos = BS.scopes.indexOf(it.source);
  if (pos >= 0) {
    BS.scopes.splice(pos, 1);
  } else {
    BS.scopes.push(it.source);
  }
  saveBookSearchScopes(BS.scopes);
  syncBookSearchScopeActiveClasses();
  updateBookSearchScopeLabel();
}

function initBookSearchScope() {
  if (typeof CSEL !== 'undefined') {
    CSEL['bookSearchScope'] = { multi: true };
  }
  const enabled = BS.sources.filter(it => it.enabled);
  BS.enabledList = enabled;
  if (BS.sourcesLoaded) {
    const enabledSet = new Set(enabled.map(it => it.source));
    const pruned = BS.scopes.filter(s => enabledSet.has(s));
    if (pruned.length !== BS.scopes.length) {
      BS.scopes = pruned;
      saveBookSearchScopes(BS.scopes);
    }
  }
  renderBookSearchScopeMenu();
  updateBookSearchScopeLabel();
}

initBookSearchScope();

function syncDiscoverUnifiedBar() {
  const bar = document.getElementById('unifiedSearchBar');
  const inp = document.getElementById('discoverQueryInput');
  const scopeEl = document.getElementById('bookSearchScope');
  const extEl = document.getElementById('zlibExtSel');
  const kmoeFmtEl = document.getElementById('kmoeFormatSel');
  const wdSrcEl = document.getElementById('webdavSourceSel');
  const engine = typeof ZL !== 'undefined' ? ZL.engine : 'custom';
  const isZlib = engine === 'zlib';
  const isKmoe = engine === 'kmoe';
  const isWebdav = engine === 'webdav';
  const isCustom = !isZlib && !isKmoe && !isWebdav;
  if (bar) {
    const showBar = isCustom || (isZlib && typeof ZL !== 'undefined' && ZL.configured) || (isKmoe && typeof KM !== 'undefined' && KM.configured) || (isWebdav && typeof WD !== 'undefined' && WD.configured);
    bar.style.display = showBar ? 'flex' : 'none';
  }
  if (scopeEl) scopeEl.style.display = isCustom && (!BS.sourcesLoaded || BS.enabledList.length) ? '' : 'none';
  if (extEl) extEl.style.display = isZlib ? '' : 'none';
  if (kmoeFmtEl) kmoeFmtEl.style.display = isKmoe ? '' : 'none';
  if (wdSrcEl) wdSrcEl.style.display = (isWebdav && typeof WD !== 'undefined' && WD.sources.length >= 2) ? '' : 'none';
  if (inp) {
    inp.enterKeyHint = isWebdav ? 'done' : 'search';
    inp.placeholder = isZlib ? '书名、作者、ISBN' : (isKmoe ? '漫画名、作者' : (isWebdav ? '筛选当前目录' : '书名、作者或链接'));
  }
  if (isZlib) {
    if (typeof syncZlibSearchButton === 'function') syncZlibSearchButton();
  } else if (isKmoe) {
    if (typeof syncKmoeSearchButton === 'function') syncKmoeSearchButton();
  } else if (isWebdav) {
    if (typeof syncWebdavRefreshButton === 'function') syncWebdavRefreshButton();
  } else {
    syncBookSearchButton();
  }
}

function enterDiscoverSearchView() {
  if (typeof closePopovers === 'function') closePopovers();
  syncBookSearchRunningState();
  if (typeof syncSearchEngineUI === 'function') syncSearchEngineUI();
  if (typeof loadZlibStatus === 'function') loadZlibStatus(false);
  if (typeof loadKmoeStatus === 'function') loadKmoeStatus(false);
  if (typeof ZL !== 'undefined' && ZL.engine === 'webdav' && typeof loadWebdavStatus === 'function') loadWebdavStatus(true);
  if (typeof ZL === 'undefined' || (ZL.engine !== 'zlib' && ZL.engine !== 'kmoe' && ZL.engine !== 'webdav')) {
    loadSearchSources(false);
  }
}

syncBookSearchRunningState();

function syncBookSearchRunningState() {
  const alertEl = document.getElementById('searchRunningAlert');
  if (alertEl) alertEl.style.display = 'none';

  const linkBtn = document.getElementById('bsPreviewLinkBtn');
  if (linkBtn) {
    linkBtn.disabled = false;
  }

  syncBookSearchButton();
  if (BS.modalIdx >= 0) renderBookDetailModalButtons();
}

function syncBookSearchButton() {
  if (typeof ZL !== 'undefined' && (ZL.engine === 'zlib' || ZL.engine === 'kmoe' || ZL.engine === 'webdav')) return;
  const btn = document.getElementById('discoverSearchGoBtn');
  if (!btn) return;
  if (BS.running) {
    btn.disabled = false;
    btn.classList.add('is-stop');
    btn.title = '停止搜索';
    btn.setAttribute('aria-label', '停止搜索');
    btn.innerHTML = BS_ICON_STOP;
    return;
  }
  btn.classList.remove('is-stop');
  btn.disabled = false;
  btn.title = '搜索';
  btn.setAttribute('aria-label', '搜索');
  btn.innerHTML = BS_ICON_SEARCH;
}

function onDiscoverQueryInput() {
  syncClearBtn('discoverQueryInput', 'discoverQueryClear');
  if (typeof ZL !== 'undefined' && ZL.engine === 'webdav' && typeof onWebdavFilterInput === 'function') {
    onWebdavFilterInput();
  }
}

function clearDiscoverQueryInput() {
  const inp = document.getElementById('discoverQueryInput');
  if (!inp) return;
  inp.value = '';
  onDiscoverQueryInput();
  if (typeof ZL !== 'undefined' && ZL.engine === 'zlib') {
    ZL.query = '';
    if (ZL.searched) {
      ZL.searched = false;
      ZL.books = [];
      if (typeof setZlibStatusBanner === 'function') setZlibStatusBanner('', false);
      if (typeof renderZlibResults === 'function') renderZlibResults();
    }
  } else if (typeof ZL !== 'undefined' && ZL.engine === 'kmoe') {
    if (typeof KM !== 'undefined') KM.query = '';
    if (typeof KM !== 'undefined' && KM.searched) {
      KM.searched = false;
      KM.books = [];
      if (typeof setKmoeStatusBanner === 'function') setKmoeStatusBanner('', false);
      if (typeof renderKmoeResults === 'function') renderKmoeResults();
    }
  } else if (typeof ZL !== 'undefined' && ZL.engine === 'webdav') {
    if (typeof WD !== 'undefined') {
      WD.filter = '';
      if (typeof renderWebdavList === 'function') renderWebdavList();
    }
  } else {
    if (BS.running) stopBookSearch(true);
    BS.query = '';
    BS.stats = null;
    if (BS.searched) {
      BS.searched = false;
      BS.results = [];
      BS.errorMsg = '';
      renderBookSearchResults();
      renderBookSearchStatus('');
      renderBookSearchMore();
    }
  }
  inp.focus();
}

function onDiscoverSearchGo() {
  if (!S.online) return;
  if (typeof ZL !== 'undefined' && ZL.engine === 'zlib') {
    if (typeof startZlibSearch === 'function') startZlibSearch(1, false);
  } else if (typeof ZL !== 'undefined' && ZL.engine === 'kmoe') {
    if (typeof startKmoeSearch === 'function') startKmoeSearch(1, false);
  } else if (typeof ZL !== 'undefined' && ZL.engine === 'webdav') {
    if (typeof refreshWebdavDir === 'function') refreshWebdavDir();
  } else {
    onBookSearchBtnClick();
  }
}

function isSearchGuardCode(code) {
  return code === 'low_memory' || code === 'legado_import_busy';
}

function makeSearchError(msg, tone) {
  const err = new Error(msg || '请求失败');
  err.toastTone = tone || 'err';
  return err;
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
      if (r.status === 409 && isSearchGuardCode(d.code)) {
        throw makeSearchError(d.error || '当前暂不可读取书源，请稍后再试', 'warn');
      }
      if (r.status === 409 && d.code === 'legado_running') {
        refreshStatus();
      }
      throw makeSearchError(d.error || '读取开源阅读书源失败', 'err');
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
    if (force || e.toastTone === 'warn') toast(BS.sourcesError, e.toastTone || 'err');
  } finally {
    BS.sourcesLoading = false;
    if (refBtn) {
      refBtn.disabled = false;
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
  if (wasRunning) renderBookSearchResults();
  renderBookSearchMore();
}

async function startBookSearch(opts) {
  const appendNextPage = !!(opts && opts.appendNextPage);
  const inp = document.getElementById('discoverQueryInput');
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
  if (inp && !appendNextPage) inp.blur();
  if (!appendNextPage) pushDiscoverSearchHistory(key);

  if (BS.abortCtrl) {
    try { BS.abortCtrl.abort(); } catch {}
    BS.abortCtrl = null;
  }

  BS.searchGen++;
  const myGen = BS.searchGen;
  const scopeList = BS.scopes.slice();

  if (!appendNextPage) {
    BS.query = key;
    BS.activeScopes = scopeList;
    BS.page = 1;
    BS.results = [];
    BS.resultKeys = new Set();
    BS.stats = bsEmptyStats();
  } else {
    BS.page += 1;
  }

  BS.searched = true;
  renderSourceGuide();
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

  const mergeSearchStats = (st) => {
    BS.stats.batches += 1;
    if (!BS.activeScopes.length && st.total > 0) {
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
    BS.stats.verificationRequired += st.verificationRequired || 0;
    BS.stats.loginCheckFailed += st.loginCheckFailed || 0;
  };

  try {
    if (BS.activeScopes.length > 0) {
      BS.stats.total = BS.activeScopes.length;
      let lastSrcErr = null;
      for (let i = 0; i < BS.activeScopes.length; i++) {
        if (BS.searchGen !== myGen || !BS.abortCtrl || BS.abortCtrl.signal.aborted) {
          aborted = true;
          break;
        }
        const src = BS.activeScopes[i];
        const r = await fetch('/api/search', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          signal: BS.abortCtrl.signal,
          body: JSON.stringify({
            key: BS.query,
            source: src,
            page: BS.page,
            sourceOffset: 0,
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
          if (r.status === 409 && isSearchGuardCode(d.code)) {
            throw makeSearchError(d.error || '当前暂不可搜书，请稍后再试', 'warn');
          }
          if (r.status === 409 && d.code === 'legado_running') {
            refreshStatus();
            throw makeSearchError(d.error || '开源阅读运行中，请先退出后再搜书', 'warn');
          }
          if (d.code === 'source_unavailable') {
            BS.sourcesLoaded = false;
          }
          const errObj = makeSearchError(d.error || '搜书请求失败', 'err');
          if (BS.activeScopes.length > 1) {
            lastSrcErr = errObj;
            BS.stats.batches += 1;
            BS.stats.failed += 1;
            BS.stats.scanned += 1;
            renderBookSearchStatus();
            continue;
          }
          throw errObj;
        }

        const incoming = Array.isArray(d.books) ? d.books : [];
        for (const b of incoming) {
          const k = bsBookKey(b);
          if (!k || BS.resultKeys.has(k)) continue;
          BS.resultKeys.add(k);
          BS.results.push(b);
          BS.lastPageAdded += 1;
        }
        mergeSearchStats(d.stats || {});
        renderBookSearchStatus();
        renderBookSearchResults();
      }
      if (!aborted && BS.activeScopes.length > 1 && BS.results.length === 0 && BS.stats.successful === 0 && lastSrcErr) {
        throw lastSrcErr;
      }
    } else {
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
            source: '',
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
          if (r.status === 409 && isSearchGuardCode(d.code)) {
            throw makeSearchError(d.error || '当前暂不可搜书，请稍后再试', 'warn');
          }
          if (r.status === 409 && d.code === 'legado_running') {
            refreshStatus();
          }
          if (d.code === 'source_unavailable') {
            BS.sourcesLoaded = false;
          }
          throw makeSearchError(d.error || '搜书请求失败', 'err');
        }

        const incoming = Array.isArray(d.books) ? d.books : [];
        for (const b of incoming) {
          const k = bsBookKey(b);
          if (!k || BS.resultKeys.has(k)) continue;
          BS.resultKeys.add(k);
          BS.results.push(b);
          BS.lastPageAdded += 1;
        }

        batches += 1;
        mergeSearchStats(d.stats || {});

        renderBookSearchStatus();
        renderBookSearchResults();

        if (!d.hasMore || !(d.nextSourceOffset > offset)) {
          break;
        }
        offset = d.nextSourceOffset;
      }
    }
  } catch (e) {
    if (e && e.name === 'AbortError') {
      aborted = true;
    } else if (BS.searchGen === myGen) {
      BS.errorMsg = e.message || '搜书失败';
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
  if (BS.running || !BS.activeScopes.length || !BS.query) return;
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

  const st = BS.stats || bsEmptyStats();
  const count = BS.results.length;
  box.style.display = 'block';
  box.classList.toggle('is-err', !!BS.errorMsg);
  bar.style.display = BS.running ? 'block' : 'none';
  if (BS.errorMsg) {
    txt.textContent = BS.errorMsg;
  } else if (BS.running) {
    const total = BS.activeScopes.length || BS.enabledList.length || st.total;
    const progress = total ? ` ${Math.min(st.scanned, total)}/${total}` : '…';
    txt.textContent = `正在搜索${progress}${count ? ' · ' + count + ' 条结果' : ''}`;
  } else {
    txt.textContent = (stoppedReason ? stoppedReason + ' · ' : '') + count + ' 条结果';
  }

  document.getElementById('bsDiagnostics')?.remove();
  chips.style.display = 'none';
  chips.replaceChildren();
  if (BS.running) return;
  const diag = [];
  if (st.webViewRequired > 0) diag.push(`需 WebView ${st.webViewRequired}`);
  if (st.loginRequired > 0) diag.push(`需登录 ${st.loginRequired}`);
  if (st.jsTimedOut > 0) diag.push(`JS 超时 ${st.jsTimedOut}`);
  if (st.rateLimited > 0) diag.push(`限流 ${st.rateLimited}`);
  if (st.verificationRequired > 0) diag.push(`需验证码 ${st.verificationRequired}`);
  if (st.loginCheckFailed > 0) diag.push(`登录检查失败 ${st.loginCheckFailed}`);
  if (st.oversizedResponses > 0) diag.push(`响应过大 ${st.oversizedResponses}`);
  if (st.truncated) diag.push('结果已截断');

  if (st.unfinished) diag.push(`未完成 ${st.unfinished}`);
  if (!st.failed && !diag.length) return;
  const button = document.createElement('button');
  button.type = 'button';
  button.id = 'bsDiagnostics';
  button.setAttribute('aria-controls', chips.id);
  button.setAttribute('aria-expanded', 'false');
  button.textContent = st.failed ? `${st.failed} 个书源失败` : '查看搜索详情';
  button.insertAdjacentHTML('beforeend', '<svg class="ic ic-xs" viewBox="0 0 24 24" aria-hidden="true"><path d="m9 6 6 6-6 6"/></svg>');
  chips.textContent = [`扫描 ${st.scanned} 源`, `成功 ${st.successful}`, `失败 ${st.failed}`, ...diag].join(' · ');
  button.onclick = () => {
    const open = button.getAttribute('aria-expanded') !== 'true';
    button.setAttribute('aria-expanded', String(open));
    chips.style.display = open ? 'block' : 'none';
  };
  txt.after(button);
}

function renderSourceGuide() {
  const guide = document.getElementById('bsSourceGuide');
  const empty = BS.sourcesLoaded && !BS.sourcesError && !BS.enabledList.length && !BS.searched;
  guide.style.display = empty ? 'flex' : 'none';
  if (!empty) return;
  const disabled = BS.sources.length > 0;
  guide.innerHTML = `
    <div class="zlib-empty-icon"><svg class="ic" viewBox="0 0 24 24" aria-hidden="true"><path d="M12 6C9 4 6 4 2 5v14c4-1 7-1 10 1 3-2 6-2 10-1V5c-4-1-7-1-10 1v14"/></svg></div>
    <div class="zlib-empty-title">${disabled ? '书源均未启用' : '还没有可用书源'}</div>
    <button type="button" class="btn btn-sm">${disabled ? '启用书源' : '导入书源'}</button>`;
  guide.querySelector('button').onclick = event => {
    openSourcesManageModal();
    if (!disabled) toggleSrcImportMenu(event);
  };
}

function renderBookSearchIdle() {
  syncDiscoverUnifiedBar();
  renderSourceGuide();
  if (BS.searched) return;
  const listEl = document.getElementById('bookSearchList');
  const moreWrap = document.getElementById('bookSearchMoreWrap');
  if (moreWrap) moreWrap.style.display = 'none';
  if (!listEl) return;

  let content = '';
  if (BS.sourcesError) {
    content = `<div class="bs-empty-box" style="padding:18px 12px">
      <div>${esc(BS.sourcesError)}</div>
      <div class="bs-empty-actions">
        <button type="button" class="btn btn-soft btn-xs" onclick="loadSearchSources(true)">重新检测</button>
      </div>
    </div>`;
  } else {
    content = buildDiscoverHistorySectionHtml();
    if (!content && !BS.sourcesLoaded) {
      content = '<div class="zlib-home-note">正在读取开源阅读书源列表…</div>';
    }
  }

  listEl.innerHTML = content ? `<div class="zlib-empty-home">${content}</div>` : '';
}

function renderBookSearchMore() {
  const wrap = document.getElementById('bookSearchMoreWrap');
  const btn = document.getElementById('bookSearchMoreBtn');
  if (!wrap || !btn) return;
  const show = !BS.running && BS.searched && !BS.errorMsg && BS.activeScopes.length > 0 && BS.results.length > 0 && BS.lastPageAdded > 0;
  wrap.style.display = show ? 'flex' : 'none';
  if (show) {
    btn.disabled = false;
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

  const listEl = document.getElementById('bookSearchList');
  if (!listEl) return;
  if (!BS.results.length) {
    if (BS.running) {
      listEl.replaceChildren();
    } else if (BS.errorMsg) {
      listEl.innerHTML = '<div class="bs-empty-box"><button type="button" class="btn btn-soft btn-xs" onclick="startBookSearch({appendNextPage:false})">重试</button></div>';
    } else if (BS.sourcesLoaded && !BS.enabledList.length && !BS.sourcesError) {
      listEl.innerHTML = '<div class="bs-empty-box">暂无可用书源<button type="button" class="btn btn-soft btn-xs" onclick="openSourcesManageModal()">管理书源</button></div>';
    } else {
      const allFailed = BS.stats?.failed && !BS.stats.successful;
      listEl.innerHTML = allFailed
        ? '<div class="bs-empty-box">书源未返回结果<button type="button" class="btn btn-soft btn-xs" onclick="startBookSearch()">重试</button></div>'
        : '<div class="empty">未找到相关书籍，试试其他关键词或书源</div>';
    }
    return;
  }

  listEl.innerHTML = BS.results.map((b, idx) => {
    const k = bsBookKey(b);
    const adding = BS.addingKeys.has(k);
    const meta = [b.author || '未知作者', b.sourceName || b.source || '未知书源'];
    // The shelf dismisses its detail on document clicks outside the shelf.
    const action = b.onShelf
      ? `<button type="button" class="btn btn-xs bs-on-shelf" onclick="event.stopPropagation();jumpToShelfFromSearch(${idx})">去书架 <svg class="ic ic-xs" aria-hidden="true" viewBox="0 0 24 24"><path d="m9 6 6 6-6 6"/></svg></button>`
      : `<button type="button" class="btn btn-xs" ${adding ? 'disabled' : ''} onclick="quickAddSearchBook(${idx})">${adding ? '加入中…' : '加入书架'}</button>`;
    return `<div class="bs-res-row">
      <button type="button" class="bs-res-main bs-open" onclick="openBookSearchDetail(${idx})">
        <span class="bs-res-title">${esc(b.name || '未命名')}</span>
        <span class="bs-res-meta">${esc(meta.join(' · '))}</span>
      </button>
      <div class="bs-res-actions">${action}</div>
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
      if (r.status === 409 && isSearchGuardCode(d.code)) {
        throw makeSearchError(d.error || '当前暂不可加入书架，请稍后再试', 'warn');
      }
      if (r.status === 409 && d.code === 'legado_running') refreshStatus();
      throw makeSearchError(d.error || '加入书架失败', 'err');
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

    let addMsg = d.added === false ? `《${item.name}》已在书架中` : `已加入书架：《${item.name}》`;
    if (d.added !== false && d.legadoRunning) {
      addMsg = `已加入书架：《${item.name}》（进退任意书籍即可刷新书架）`;
    }
    toast(addMsg, 'ok');
    loadBooks();
    refreshStatus();
  } catch (e) {
    toast(e.message || '加入书架失败', e.toastTone || 'err');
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

  const addBtn = document.getElementById('bsDetailAddBtn');
  if (addBtn) {
    if (item.onShelf) {
      addBtn.disabled = false;
      addBtn.textContent = '去书架查看';
    } else if (adding) {
      addBtn.disabled = true;
      addBtn.textContent = '加入中…';
    } else {
      addBtn.disabled = false;
      addBtn.textContent = '加入书架';
    }
  }

  const tocBtn = document.getElementById('bsDetailTocBtn');
  if (tocBtn) {
    const tocKey = `${item.source || ''}\x00${item.tocUrl || item.bookUrl || ''}`;
    const hasToc = !!BS.tocCache[tocKey];
    tocBtn.disabled = BS.modalTocLoading;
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

  document.getElementById('bsModalHeaderTitle').textContent = '书籍详情';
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
  BS.modalDetailLoading = !hasCached;
  renderBookDetailModal();
  openModal('bookSearchDetailModal');
  // Reset after display:none is lifted so the new book starts at its title.
  document.querySelector('#bookSearchDetailModal .bs-detail-scroll').scrollTop = 0;
  document.getElementById('bsDetailIntro').scrollTop = 0;

  if (hasCached) return;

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
        bookName: merged.name || '',
        bookAuthor: merged.author || '',
        refresh: isRefresh,
      }),
    });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok) {
      if (r.status === 409 && isSearchGuardCode(d.code)) {
        throw makeSearchError(d.error || '当前暂不可获取目录，请稍后再试', 'warn');
      }
      if (r.status === 409 && d.code === 'legado_running') refreshStatus();
      throw makeSearchError(d.error || '获取目录失败', 'err');
    }
    BS.tocCache[tocKey] = {
      total: d.total || 0,
      chapters: Array.isArray(d.chapters) ? d.chapters : [],
    };
    renderBookDetailToc();
  } catch (e) {
    toast(e.message || '获取目录失败', e.toastTone || 'err');
  } finally {
    BS.modalTocLoading = false;
    renderBookDetailModalButtons();
  }
}

function openBookLinkModal() {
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
      if (r.status === 409 && isSearchGuardCode(d.code)) {
        throw makeSearchError(d.error || '当前暂不可解析链接，请稍后再试', 'warn');
      }
      if (r.status === 409 && d.code === 'legado_running') refreshStatus();
      throw makeSearchError(d.error || '未能从链接匹配到书籍', 'err');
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
    BS.errorMsg = '';
    renderSourceGuide();
    renderBookSearchStatus();
    renderBookSearchResults();
    openBookSearchDetail(idx);
  } catch (e) {
    toast(e.message || '链接解析失败', e.toastTone || 'err');
  } finally {
    if (btn) {
      btn.disabled = false;
      btn.textContent = '解析预览';
    }
  }
}
