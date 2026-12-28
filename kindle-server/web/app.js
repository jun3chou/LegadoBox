const TAB_KEYS = ['status', 'shelf', 'sources', 'manage'];
const IS_COMPANION_APP = /LegadoBoxCompanion\b/i.test(navigator.userAgent || '');
function getCompanionBridge() {
  return (typeof window !== 'undefined' && window.LegadoCompanion) ? window.LegadoCompanion : null;
}
// The host supplies data only. Both the online and bundled pages own their UI.
window.onCompanionInsets = function(top, bottom) {
  const root = document.documentElement;
  root.classList.add('companion');
  root.style.setProperty('--companion-safe-top', Math.max(0, top) + 'px');
  root.style.setProperty('--companion-safe-bottom', Math.max(0, bottom) + 'px');
  if (typeof window._syncPtrPosition === 'function') window._syncPtrPosition();
};
window.onCompanionPageReady = function(top, bottom, profileId, pendingColor) {
  window.onCompanionInsets(top, bottom);
  if (profileId && typeof syncCompanionAppearance === 'function') {
    syncCompanionAppearance(profileId, pendingColor);
  }
  return true;
};
function getCompanionClientMeta() {
  try {
    const bridge = getCompanionBridge();
    if (!bridge) return { clientName: '', clientKey: '' };
    const clientName = typeof bridge.getClientName === 'function' ? String(bridge.getClientName() || '').trim() : '';
    const clientKey = typeof bridge.getClientKey === 'function' ? String(bridge.getClientKey() || '').trim() : '';
    return { clientName, clientKey };
  } catch {
    return { clientName: '', clientKey: '' };
  }
}
function getCompanionMetaHeaders() {
  const meta = getCompanionClientMeta();
  const headers = {};
  if (meta.clientName) headers['X-LegadoBox-Client-Name'] = encodeURIComponent(meta.clientName);
  if (meta.clientKey) headers['X-LegadoBox-Client-Key'] = meta.clientKey;
  return headers;
}
function notifyCompanionClientTokenBound(token) {
  const tok = typeof token === 'string' ? token.trim() : '';
  if (!tok) return;
  try {
    const bridge = getCompanionBridge();
    if (bridge && typeof bridge.onClientTokenBound === 'function') {
      bridge.onClientTokenBound(tok);
    }
  } catch {}
}
function normalizePageSize(v) {
  const n = Number(v);
  return [10, 20, 50, 100].includes(n) ? n : 20;
}
const SHELF_LAZY_BATCH = 24;
function normalizeShelfOrder(v) {
  return v === 'manual' || v === 'title' ? v : 'recent';
}
function normalizeMgmtTab(name) {
  if (name === 'files') return 'files';
  if (name === 'sync' || name === 'system' || name === 'settings') return 'settings';
  return 'wallpaper';
}
function resolveInitialTab() {
  const h = (location.hash || '').replace(/^#/, '').toLowerCase();
  const hi = TAB_KEYS.indexOf(h);
  if (hi >= 0) return hi;
  const saved = parseInt(localStorage.getItem('kd_tab') || '0', 10);
  return (saved >= 0 && saved < TAB_KEYS.length) ? saved : 0;
}

const S = {
  tab: resolveInitialTab(),
  themePref: localStorage.getItem('kd_theme') || 'auto',
  srcMode: 'merge',
  srcTextMode: 'merge',
  srcFilter: 'all',
  online: true,
  authenticated: false,
  requirePin: true,
  securityPin: '',
  legadoAutoStartLoaded: false,
  legadoAutoStartEnabled: false,
  legadoAutoStartInstalled: false,
  status: null,
  readingStats: null,
  readingStatsSig: '',
  readingImportStatus: null,
  readingImportSig: '',
  statsChartMode: 'week',
  chartPeriodStart: '',
  statsRankMode: 'recent',
  chartSelectedIdx: -1,
  statsExpandedBookId: null,
  statsExpandedBookShowAll: false,
  statsRankShowAll: false,
  shelf: [],
  shelfGroups: [],
  shelfOrder: 'recent',
  shelfGroupId: '',
  shelfSupports040: false,
  shelfMode: 'books',
  bookcaseSession: null,
  shelfMultiMode: false,
  shelfBeforeMulti: null,
  shelfSelectedIds: [],
  shelfFilter: 'all',
  shelfVisibleCount: SHELF_LAZY_BATCH,
  shelfJumpToSelected: false,
  shelfScrollToSelected: false,
  shelfPendingInspect: '',
  get shelfLoading() { return !!shelfData.pending; },
  shelfSelectedId: null,
  shelfCoverTargetId: null,
  shelfEditingId: null,
  shelfInspecting: false,
  shelfRootVisibleCount: SHELF_LAZY_BATCH,
  shelfSnapshotTotal: null,
  mgmtTab: normalizeMgmtTab(localStorage.getItem('kd_mgmt_tab')),
  notesHub: null,
  notesKind: 'all',
  notesBookId: '',
  reportPeriod: 'year',
  reportTheme: 'paper',
  reportShowQuote: true,
  reportQuotes: [],
  reportQuoteIdx: 0,
  inboxItems: [],
  sourcesBacking: '',
  sourcesHasInboxFile: false,
  sourcesLocked: false,
  sourcesLoading: false,
  sources: [],
  srcVisibleCount: 30,
  srcTestStatus: {},
  srcRowMenuIndex: null,
  srcFilter: 'all',
  wallpapers: [],
  wpSettings: { mode: 0, rotate: false, name: '' },
  wpSaving: false,
  imgIdx: -1,
  imgEink: false,
  wpPendingFiles: [],
  wpCropMode: 'center',
  wpCropEink: false,
  fonts: [],
  fontPreviewName: null,
  fontLoadingName: null,
  fontLoaded: {},
  fontSampleText: localStorage.getItem('kd_font_sample') || '纵浪大化中，不喜亦不惧。',
  shotBlobUrl: '',
  shotBlob: null,
  selfUpdateInfo: null,
  selfUpdateManualChecking: false,
  legadoRemote: null,
  legadoRemoteChecking: false,
  legadoRemoteError: '',
  syncCfg: null,
  syncPeers: [],
  syncPeersLoadedAt: 0,
  syncPeersScanning: false,
  syncPeersScannedOnce: false,
  trustedClients: [],
  pairTarget: null,
  pairModalMode: 'sync',
  batchUpdate: {
    running: false,
    autoStopLegado: false,
    boxSelected: {},
    legSelected: {},
    rowStatus: {},
    release: null,
    checking: false,
    changelogOpen: false,
    legRelease: null,
    legChecking: false,
    legChangelogOpen: false
  },
  wpReceiptAuto: null,
  wpCalendarAuto: null,
  wpUiTabOverride: '',
  wpOptimisticTab: '',
  wpOptimisticCustomName: '',
  wpOptimisticRotate: null,
  wpLoadingLabel: '',
  _wpShellKey: '',
  _wpScreenKey: '',
  shelfAnnBookId: null,
  shelfAnnCache: {},
  webdavCfg: null,
  confirmFn: null,
  legadoCtrlState: '',
  deviceLight: null,
  lastNonZeroLight: 10,
  lastNonZeroWarmth: 10,
  lightTimer: null,
  warmthTimer: null,
  lightGen: 0,
  warmthGen: 0,
  ctrlBusy: false,
  isBusy: false,
  pullRefreshing: false,
  legadoUpdating: false,
  inboxImporting: false,
  pollTimer: null,
  toastTimer: null
};

/* Per-Host UI Snapshot (Stale-While-Revalidate) */
const UI_SNAP_KEY = 'kd_ui_snap_v1:' + (location.host || 'local');
const UI_SNAP_TTL_MS = 7 * 24 * 60 * 60 * 1000;
let _uiSnapMem = null;
let _uiSnapSaveTimer = null;
let _uiSnapHydrated = false;

function readUiSnapshot() {
  try {
    const raw = localStorage.getItem(UI_SNAP_KEY);
    if (!raw) return null;
    const obj = JSON.parse(raw);
    if (!obj || typeof obj !== 'object') return null;
    if (obj.savedAt && (Date.now() - obj.savedAt) > UI_SNAP_TTL_MS) {
      localStorage.removeItem(UI_SNAP_KEY);
      return null;
    }
    return obj;
  } catch {
    return null;
  }
}

function flushUiSnapshot() {
  if (!_uiSnapMem) return;
  try {
    const copy = Object.assign({}, _uiSnapMem, { savedAt: Date.now() });
    let raw = JSON.stringify(copy);
    if (raw.length > 120000 && copy.files) {
      delete copy.files;
      raw = JSON.stringify(copy);
    }
    if (raw.length > 120000 && copy.shelf) {
      delete copy.shelf;
      raw = JSON.stringify(copy);
    }
    if (raw.length <= 160000) {
      localStorage.setItem(UI_SNAP_KEY, raw);
    }
  } catch {}
}

function saveUiSnapshotPatch(section, value) {
  if (!section) return;
  if (!_uiSnapMem) _uiSnapMem = readUiSnapshot() || {};
  _uiSnapMem[section] = value;
  if (_uiSnapSaveTimer) clearTimeout(_uiSnapSaveTimer);
  _uiSnapSaveTimer = setTimeout(() => {
    _uiSnapSaveTimer = null;
    flushUiSnapshot();
  }, 120);
}
window.saveUiSnapshotPatch = saveUiSnapshotPatch;

function saveUiSnapshotSummary(key, value) {
  if (!key) return;
  if (!_uiSnapMem) _uiSnapMem = readUiSnapshot() || {};
  const next = Object.assign({}, _uiSnapMem.summaries || {});
  next[key] = value;
  saveUiSnapshotPatch('summaries', next);
}
window.saveUiSnapshotSummary = saveUiSnapshotSummary;

function clearUiSnapshot() {
  _uiSnapMem = null;
  if (_uiSnapSaveTimer) {
    clearTimeout(_uiSnapSaveTimer);
    _uiSnapSaveTimer = null;
  }
  try { localStorage.removeItem(UI_SNAP_KEY); } catch {}
}

function compactStatusForSnap(d) {
  if (!d || typeof d !== 'object') return null;
  const keys = [
    'deviceName', 'deviceAlias', 'model', 'modelCode', 'modelFamily', 'serialTail',
    'firmware', 'legadoVersion', 'legadoRunning', 'uptimeSec', 'batteryLevel',
    'batteryStatus', 'batteryTempC', 'wifiSsid', 'wifiSignalDbm', 'ip', 'mdnsHost',
    'memTotalBytes', 'memAvailBytes', 'loadAvg', 'totalBytes', 'freeBytes',
    'recentBook', 'readingTime', 'finishedCount', 'shelfCount',
    'totalAnnotationsCount', 'inboxBooksCount', 'customFontsCount',
    'selfUpdate', 'version', 'mode', 'idleTimeoutSec', 'idleRemainingSec',
    'knownPeersCount', 'lanSyncEnabled', 'pendingReadingFlush', 'requirePin',
    'kindleScreenSize', 'screenWidth', 'screenHeight', 'legadoFrontlight', 'legadoWarmth'
  ];
  const out = {};
  for (let i = 0; i < keys.length; i++) {
    const k = keys[i];
    if (d[k] !== undefined) out[k] = d[k];
  }
  return out;
}

function compactBookForSnap(b) {
  if (!b) return null;
  return {
    id: b.id,
    name: b.name,
    author: b.author || '',
    hasCover: !!b.hasCover,
    coverFile: b.coverFile || '',
    finished: !!b.finished,
    pinned: !!b.pinned,
    unreadChapters: b.unreadChapters || 0,
    progressPct: b.progressPct || 0,
    isLocal: !!b.isLocal,
    cloudOnly: !!b.cloudOnly,
    lastOpened: b.lastOpened,
    manualRank: typeof b.manualRank === 'number' && b.manualRank > 0 ? b.manualRank : undefined,
    recentOrder: typeof b.recentOrder === 'number' && b.recentOrder > 0 ? b.recentOrder : undefined,
    wordCount: b.wordCount || undefined,
    fileSize: b.fileSize || undefined,
    chapterTotal: b.chapterTotal || undefined,
    chapterIndex: b.chapterIndex || undefined,
    pageMode: b.pageMode || undefined,
    groupIds: Array.isArray(b.groupIds) ? b.groupIds : undefined
  };
}

function compactReadingBookForSnap(bk, keepDays) {
  if (!bk) return null;
  const out = {
    id: bk.id,
    name: bk.name,
    author: bk.author || '',
    totalSec: bk.totalSec || 0,
    recentSec: bk.recentSec || 0,
    hasCover: !!bk.hasCover,
    coverFile: bk.coverFile || '',
    activeDays: bk.activeDays || 0,
    inShelf: !!bk.inShelf
  };
  if (Array.isArray(bk.daily) && keepDays > 0) {
    out.daily = bk.daily.slice(-keepDays);
  }
  return out;
}

function compactReadingStatsForSnap(d) {
  if (!d) return null;
  return {
    ok: true,
    hasData: !!d.hasData,
    format: d.format || 'v2',
    today: d.today || '',
    todaySec: d.todaySec || 0,
    weekSec: d.weekSec || 0,
    totalSec: d.totalSec || 0,
    avgDailySec: d.avgDailySec || 0,
    currentStreak: d.currentStreak || 0,
    longestStreak: d.longestStreak || 0,
    totalDays: d.totalDays || 0,
    daily: Array.isArray(d.daily) ? d.daily.slice(-400) : [],
    years: Array.isArray(d.years) ? d.years.slice(-10) : [],
    books: Array.isArray(d.books) ? d.books.slice(0, 20).map(b => compactReadingBookForSnap(b, 45)).filter(Boolean) : [],
    topBooksRecent: Array.isArray(d.topBooksRecent) ? d.topBooksRecent.slice(0, 10).map(b => compactReadingBookForSnap(b, 0)).filter(Boolean) : [],
    topBooksTotal: Array.isArray(d.topBooksTotal) ? d.topBooksTotal.slice(0, 10).map(b => compactReadingBookForSnap(b, 0)).filter(Boolean) : []
  };
}

function renderShelfPlaceholders() {
  const grid = document.getElementById('shelfGrid');
  if (!grid || S.shelf.length > 0 || grid.children.length > 0) return;
  const cols = getShelfGridCols();
  const count = cols * 2;
  let html = '';
  for (let i = 0; i < count; i++) {
    html += '<div class="book-card is-placeholder"><div class="book-cover"></div><div class="book-title"></div><div class="book-author"></div></div>';
  }
  grid.innerHTML = html;
}

function hydrateUiSnapshot() {
  if (_uiSnapHydrated) return true;
  const snap = readUiSnapshot();
  if (!snap) return false;
  _uiSnapHydrated = true;
  const de = document.documentElement;
  de.classList.add('is-hydrating');

  try {
    if (snap.status) {
      applyStatusData(snap.status, true);
    }
    if (snap.readingStats && snap.readingStats.ok) {
      S.readingStats = snap.readingStats;
      renderReadingStatsCard();
    }
    if (snap.shelf && Array.isArray(snap.shelf.items)) {
      S.shelf = snap.shelf.items;
      S.shelfGroups = Array.isArray(snap.shelf.groups) ? snap.shelf.groups : [];
      S.shelfOrder = normalizeShelfOrder(snap.shelf.shelfOrder);
      S.shelfSupports040 = !!snap.shelf.supports040;
      S.shelfSnapshotTotal = typeof snap.shelf.totalCount === 'number' ? snap.shelf.totalCount : snap.shelf.items.length;
      renderShelf();
    } else {
      renderShelfPlaceholders();
    }
    if (snap.wallpapers && typeof snap.wallpapers === 'object') {
      S.wallpapers = Array.isArray(snap.wallpapers.items) ? snap.wallpapers.items : [];
      if (snap.wallpapers.settings) S.wpSettings = snap.wallpapers.settings;
      if (snap.wallpapers.receiptAuto !== undefined) S.wpReceiptAuto = snap.wallpapers.receiptAuto;
      if (snap.wallpapers.calendarAuto !== undefined) S.wpCalendarAuto = snap.wallpapers.calendarAuto;
      if (snap.wallpapers.systemScreensaver !== undefined) S.wpSystemScreensaver = snap.wallpapers.systemScreensaver;
      if (typeof renderWallpaperShowcase === 'function') renderWallpaperShowcase(false);
    }
    if (snap.sync && typeof snap.sync === 'object') {
      S.syncCfg = { lanSyncEnabled: !!snap.sync.lanSyncEnabled, readingDevices: [] };
      S.syncPeers = Array.isArray(snap.sync.peers) ? snap.sync.peers : [];
      renderSyncConfig();
      if (S.syncPeers.length) renderSyncPeers();
    }
    if (snap.webdav && typeof snap.webdav === 'object') {
      S.webdavCfg = { configured: !!snap.webdav.configured };
      syncWebdavReadonlyState();
    }
    if (snap.security && typeof snap.security === 'object') {
      S.requirePin = !!snap.security.requirePin;
      S.trustedClients = Array.isArray(snap.security.trustedClients) ? snap.security.trustedClients : [];
      renderSecurityCard();
    }
    if (snap.summaries && typeof snap.summaries === 'object') {
      const sum = snap.summaries;
      const setSum = (id, key) => {
        const el = document.getElementById(id);
        if (el && sum[key]) el.textContent = sum[key];
      };
      setSum('dictRowSummary', 'dict');
      setSum('fontsRowSummary', 'fonts');
      setSum('readingImportRowSummary', 'readingImport');
      const riChip = document.getElementById('readingImportMatchChip');
      if (riChip && sum.readingImportWarn) {
        riChip.textContent = sum.readingImportWarn;
        riChip.style.display = 'inline-flex';
      }
    }
    if (snap.files && typeof window.hydrateFilesSnapshot === 'function') {
      window.hydrateFilesSnapshot(snap.files);
    }
  } finally {
    requestAnimationFrame(() => requestAnimationFrame(() => {
      de.classList.remove('is-hydrating');
    }));
  }
  return true;
}

const ICON_SUN = '<circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M2 12h2M20 12h2M6.34 17.66l-1.41 1.41M19.07 4.93l-1.41 1.41"/>';
const ICON_MOON = '<path d="M21 12.79A9 9 0 1 1 11.21 3 7 7 0 0 0 21 12.79z"/>';
const ICON_AUTO = '<circle cx="12" cy="12" r="9"/><path d="M12 3v18"/><path d="M12 3a9 9 0 0 1 0 18z" fill="currentColor"/>';

let _themeVtSeq = 0;
let _themeBridgeTimer = null;
let _themeFadeTimer = null;
let _themeSafetyTimer = null;

function resolveThemePref(pref) {
  const sysDark = window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches;
  return pref === 'auto' ? (sysDark ? 'dark' : 'light') : pref;
}

function syncCompanionTheme(resolved) {
  const cb = getCompanionBridge();
  if (cb && typeof cb.syncTheme === 'function') {
    try { cb.syncTheme(resolved); } catch {}
  }
}

function applyTheme({ deferBridge = false } = {}) {
  const resolved = resolveThemePref(S.themePref);
  document.documentElement.setAttribute('data-theme', resolved);
  document.documentElement.style.colorScheme = resolved === 'dark' ? 'dark' : 'light';
  document.getElementById('metaTheme').setAttribute('content', resolved === 'dark' ? '#0b0c0e' : '#ffffff');
  document.getElementById('metaColorScheme').setAttribute('content', resolved === 'dark' ? 'dark' : 'only light');
  document.getElementById('metaStatusBar').setAttribute('content', resolved === 'dark' ? 'black-translucent' : 'default');
  const icon = S.themePref === 'auto' ? ICON_AUTO : (S.themePref === 'dark' ? ICON_MOON : ICON_SUN);
  const themeIcon = document.getElementById('themeIcon');
  if (themeIcon) themeIcon.innerHTML = icon;
  const themeBtn = document.getElementById('themeBtn');
  if (themeBtn) themeBtn.title = S.themePref === 'auto' ? '主题：自动' : (S.themePref === 'dark' ? '主题：深色模式' : '主题：浅色模式');
  document.querySelectorAll('#menuThemeSeg button[data-theme-pref]').forEach((btn) => {
    const active = btn.dataset.themePref === S.themePref;
    btn.classList.toggle('is-active', active);
    btn.setAttribute('aria-pressed', active ? 'true' : 'false');
  });
  if (!deferBridge) syncCompanionTheme(resolved);
  return resolved;
}

function getThemeOrigin(pref, e) {
  if (e && typeof e.clientX === 'number' && typeof e.clientY === 'number' && (e.clientX > 0 || e.clientY > 0)) {
    return { x: e.clientX, y: e.clientY };
  }
  const btn = document.querySelector(`#menuThemeSeg button[data-theme-pref="${pref}"]`) || document.getElementById('connBtn');
  if (btn && typeof btn.getBoundingClientRect === 'function') {
    const r = btn.getBoundingClientRect();
    if (r.width > 0 || r.height > 0) {
      return { x: r.left + r.width / 2, y: r.top + r.height / 2 };
    }
  }
  return { x: Math.max(0, window.innerWidth - 48), y: 32 };
}

function runThemeTransition(origin, applyFn, resolved, changed) {
  const root = document.documentElement;
  const prefersReduced = window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
  clearTimeout(_themeBridgeTimer);
  clearTimeout(_themeFadeTimer);
  clearTimeout(_themeSafetyTimer);
  const seq = ++_themeVtSeq;

  if (!changed || prefersReduced) {
    root.classList.remove('is-theme-vt', 'is-theme-transitioning', 'is-theme-fade');
    applyFn();
    syncCompanionTheme(resolved);
    return;
  }

  if (typeof document.startViewTransition === 'function') {
    root.classList.remove('is-theme-fade');
    root.classList.add('is-theme-vt', 'is-theme-transitioning');
    const x = origin.x;
    const y = origin.y;
    const endRadius = Math.hypot(Math.max(x, window.innerWidth - x), Math.max(y, window.innerHeight - y));
    let vt = null;
    try {
      vt = document.startViewTransition(() => { applyFn(); });
    } catch {
      root.classList.remove('is-theme-vt', 'is-theme-transitioning');
      applyFn();
      syncCompanionTheme(resolved);
      return;
    }
    _themeBridgeTimer = setTimeout(() => {
      if (seq === _themeVtSeq) syncCompanionTheme(resolved);
    }, 160);
    const cleanup = () => {
      if (seq !== _themeVtSeq) return;
      clearTimeout(_themeSafetyTimer);
      root.classList.remove('is-theme-vt', 'is-theme-transitioning');
    };
    _themeSafetyTimer = setTimeout(cleanup, 900);
    if (vt && vt.ready && typeof vt.ready.then === 'function') {
      vt.ready.then(() => {
        if (seq !== _themeVtSeq || typeof root.animate !== 'function') return;
        const anim = root.animate(
          {
            clipPath: [
              `circle(0px at ${x}px ${y}px)`,
              `circle(${endRadius}px at ${x}px ${y}px)`,
            ],
          },
          {
            duration: 400,
            easing: 'cubic-bezier(0.22, 1, 0.36, 1)',
            pseudoElement: '::view-transition-new(root)',
          }
        );
        if (anim && anim.finished && typeof anim.finished.catch === 'function') {
          anim.finished.catch(() => {});
        }
      }).catch(() => {});
    }
    if (vt && vt.finished && typeof vt.finished.then === 'function') {
      vt.finished.then(cleanup, cleanup);
    } else {
      cleanup();
    }
    return;
  }

  root.classList.add('is-theme-fade');
  void root.offsetWidth;
  applyFn();
  syncCompanionTheme(resolved);
  _themeFadeTimer = setTimeout(() => {
    if (seq === _themeVtSeq) root.classList.remove('is-theme-fade');
  }, 280);
}

function setThemePref(pref, e) {
  if (e) e.stopPropagation();
  if (pref !== 'auto' && pref !== 'light' && pref !== 'dark') return;
  const prevResolved = document.documentElement.getAttribute('data-theme') || resolveThemePref(S.themePref);
  const nextResolved = resolveThemePref(pref);
  const origin = getThemeOrigin(pref, e);
  S.themePref = pref;
  localStorage.setItem('kd_theme', S.themePref);
  runThemeTransition(origin, () => applyTheme({ deferBridge: true }), nextResolved, prevResolved !== nextResolved);
  toast(S.themePref === 'auto' ? '已切换：自动' : (S.themePref === 'dark' ? '已切换：深色模式' : '已切换：浅色模式'));
}
function cycleTheme() {
  const order = ['auto', 'light', 'dark'];
  setThemePref(order[(order.indexOf(S.themePref) + 1) % 3]);
}
if (window.matchMedia) {
  window.matchMedia('(prefers-color-scheme: dark)').addEventListener('change', () => {
    if (S.themePref === 'auto') applyTheme();
  });
}
applyTheme();
{
  const _cb = getCompanionBridge();
  if (_cb && typeof _cb.notifyBridgeReady === 'function') {
    try { _cb.notifyBridgeReady(); } catch {}
  }
  if (_cb) renderMenuPeers();
}

function fmtBytes(b) {
  if (!b || b <= 0) return '0 B';
  const u = ['B','KB','MB','GB','TB'];
  let i = 0; while (b >= 1024 && i < u.length - 1) { b /= 1024; i++; }
  return (i === 0 ? b : b.toFixed(1)) + ' ' + u[i];
}
function fmtUptime(sec) {
  if (!sec || sec <= 0) return '-';
  const d = Math.floor(sec / 86400), h = Math.floor((sec % 86400) / 3600), m = Math.floor((sec % 3600) / 60);
  if (d > 0) return `${d}天${h}时`;
  if (h > 0) return `${h}时${m}分`;
  return `${m}分钟`;
}
function fmtReadingTime(sec) {
  if (!sec || sec <= 0) return '0 分钟';
  if (sec < 60) return `${sec} 秒`;
  const totalMin = Math.floor(sec / 60);
  const h = Math.floor(totalMin / 60);
  const m = totalMin % 60;
  if (h > 0) return m > 0 ? `${h} 小时 ${m} 分` : `${h} 小时`;
  return `${m} 分钟`;
}
function fmtKpiReadingTimeHtml(sec) {
  if (!sec || sec <= 0) return '0<span class="kpi-u">分钟</span>';
  if (sec < 60) return `${sec}<span class="kpi-u">秒</span>`;
  const totalMin = Math.floor(sec / 60);
  const h = Math.floor(totalMin / 60);
  const m = totalMin % 60;
  if (h && m) {
    const size = h >= 10000 ? ' is-longest' : h >= 1000 ? ' is-long' : '';
    const prefix = h < 1000 ? '<span class="kpi-hour-prefix">小</span>' : '';
    return `<span class="kpi-duration${size}">${h}<span class="kpi-u">${prefix}时</span>${m}<span class="kpi-u">分</span></span>`;
  }
  if (h) return `${h}<span class="kpi-u">小时</span>`;
  return `${m}<span class="kpi-u">分钟</span>`;
}
function esc(s) {
  return String(s || '').replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
}

function toast(text, type = '', durationMs = 0) {
  const wrap = document.getElementById('toastWrap');
  if (S.toastTimer) {
    clearTimeout(S.toastTimer);
    S.toastTimer = null;
  }
  wrap.innerHTML = '';
  const el = document.createElement('div');
  el.className = 'toast ' + type;
  el.textContent = text;
  wrap.appendChild(el);
  requestAnimationFrame(() => el.classList.add('is-open'));
  const dur = durationMs > 0 ? durationMs : ((type === 'err' || type === 'warn') ? 3800 : 1800);
  S.toastTimer = setTimeout(() => {
    el.classList.remove('is-open');
    setTimeout(() => { if (el.parentNode === wrap) el.remove(); }, 240);
  }, dur);
}

async function copyText(text, label = '已复制') {
  try {
    if (navigator.clipboard && window.isSecureContext) {
      await navigator.clipboard.writeText(text);
    } else {
      const ta = document.createElement('textarea');
      ta.value = text;
      ta.style.position = 'fixed';
      ta.style.opacity = '0';
      document.body.appendChild(ta);
      ta.select();
      document.execCommand('copy');
      ta.remove();
    }
    toast(label + '：' + text, 'ok');
  } catch {
    toast('复制失败，请手动复制', 'err');
  }
}

/* Smooth Tab Switching & Persistence */
function persistTab(idx) {
  localStorage.setItem('kd_tab', String(idx));
  const targetHash = '#' + TAB_KEYS[idx];
  if (location.hash !== targetHash && history && history.replaceState) {
    history.replaceState(null, '', targetHash);
  }
}
// Only navigation reuses successful live reads. A snapshot never starts the clock.
const TAB_FRESH_MS = 30000;
const TAB_MOTION_MS = 290;
const shelfData = {}, inboxData = {};
let statsFreshUntil = 0;

// A stalled connection must not keep subsequent visits tied to the same read.
function fetchTabData(url) {
  return fetch(url, { cache: 'no-store', signal: window.AbortSignal?.timeout?.(30000) });
}

function resetTabReads() {
  statsFreshUntil = 0;
  _statsReqLock = null;
  for (const section of [shelfData, inboxData]) {
    section.pending = null;
    section.until = 0;
  }
}

function loadTabData(idx, reuse = false) {
  if (!S.authenticated) return;
  if (idx === 0 && (!reuse || Date.now() >= statsFreshUntil)) {
    loadReadingStats(false);
  }
  if (idx === 1) {
    loadBooks({ reuse });
    if (S.shelfMode === 'notes' && typeof loadAllNotesHub === 'function') loadAllNotesHub(false);
  }
  if (idx === 2) {
    loadSources();
    if (typeof enterDiscoverSearchView === 'function') {
      enterDiscoverSearchView();
    } else if (typeof loadSearchSources === 'function') {
      loadSearchSources(false);
    }
  }
  if (idx === 3) {
    setMgmtTab(S.mgmtTab);
    loadWallpapers(); loadSecuritySettings(); loadSyncPanel(); loadWebdavConfig();
    if (S.mgmtTab !== 'settings') loadSettingsRows(false);
  }
}
// Keep page changes independent of the optional icon animation.
const navReducedMotion = window.matchMedia('(prefers-reduced-motion: reduce)');
const navAnimations = [];
function stopNavMotion() {
  for (const animation of navAnimations) animation.cancel();
  navAnimations.length = 0;
}
navReducedMotion.addEventListener?.('change', stopNavMotion);

function playNavIcon(idx) {
  stopNavMotion();
  const icon = document.querySelector('.nav-btn.active .nav-icon');
  if (navReducedMotion.matches || !icon?.animate || document.hidden) return;
  function run(selector, frames, duration, delay) {
    icon.querySelectorAll(selector).forEach((part, i) => {
      navAnimations.push(part.animate(frames, {
        duration, delay: delay + i * 60, easing: 'cubic-bezier(.32,.08,.18,1)'
      }));
    });
  }
  if (idx === 0) {
    run('.nav-needle', [
      { transform: 'rotate(-75deg)' },
      { transform: 'rotate(9deg)', offset: .72 },
      { transform: 'rotate(0)' }
    ], 440, 0);
  } else if (idx === 1) {
    run('.nav-spine', [
      { transform: 'translateY(3px)' }, { transform: 'translateY(-3px)', offset: .45 }, { transform: 'none' }
    ], 370, 35);
    run('.nav-lean', [
      { transform: 'none' }, { transform: 'rotate(-8deg)', offset: .32 },
      { transform: 'rotate(11deg)', offset: .64 }, { transform: 'none' }
    ], 410, 105);
  } else if (idx === 2) {
    run('.nav-lens', [
      { transform: 'translate(0,0)' },
      { transform: 'translate(-3.5px,-2px) scale(1.06)', offset: .36 },
      { transform: 'translate(.5px,-1px)', offset: .8 },
      { transform: 'none' }
    ], 510, 0);
  } else if (idx === 3) {
    run('.nav-line', [{ transform: 'scaleX(.05)', opacity: 0 }, { transform: 'none', opacity: 1 }], 310, 60);
  }
}

function syncNav(idx) {
  document.querySelectorAll('.nav-btn').forEach((b, i) => {
    b.classList.toggle('active', i === idx);
    if (i === idx) b.setAttribute('aria-current', 'page');
    else b.removeAttribute('aria-current');
  });
}

let _bootRaf1 = 0;
let _bootRaf2 = 0;
function syncInitialTabVisual() {
  if (_bootRaf1) { cancelAnimationFrame(_bootRaf1); _bootRaf1 = 0; }
  if (_bootRaf2) { cancelAnimationFrame(_bootRaf2); _bootRaf2 = 0; }
  const de = document.documentElement;
  const idx = S.tab;
  const mgmtKeys = ['wallpaper', 'files', 'settings'];
  const normMgmt = normalizeMgmtTab(S.mgmtTab);
  S.mgmtTab = normMgmt;
  const mgmtIdx = Math.max(0, mgmtKeys.indexOf(normMgmt));
  de.setAttribute('data-init-tab', String(idx));
  de.setAttribute('data-init-mgmt', mgmtKeys[mgmtIdx]);
  de.classList.add('is-booting');

  syncNav(idx);
  for (let i = 0; i < TAB_KEYS.length; i++) {
    const v = document.getElementById('view' + i);
    if (!v) continue;
    v.classList.toggle('is-visible', i === idx);
    v.classList.toggle('is-active', i === idx);
    v.classList.remove('is-leaving');
  }

  const mgmtInd = document.getElementById('mgmtTabInd');
  if (mgmtInd) mgmtInd.style.transform = `translateX(${mgmtIdx * 100}%)`;
  document.querySelectorAll('#mgmtTabSeg button').forEach((b, i) => b.classList.toggle('active', i === mgmtIdx));
  mgmtKeys.forEach((k, i) => {
    document.getElementById('mgmtPane_' + k)?.classList.toggle('is-active', i === mgmtIdx);
  });

  if (mgmtInd) void mgmtInd.offsetWidth;

  _bootRaf1 = requestAnimationFrame(() => {
    _bootRaf1 = 0;
    _bootRaf2 = requestAnimationFrame(() => {
      _bootRaf2 = 0;
      de.classList.remove('is-booting');
      de.removeAttribute('data-init-tab');
      de.removeAttribute('data-init-mgmt');
    });
  });
}
function syncFilesViewportLock() {
  const lock = S.tab === 3 && S.mgmtTab === 'files';
  const de = document.documentElement;
  const wasLocked = de.classList.contains('fm-viewport-lock');
  if (lock && !wasLocked) {
    window.scrollTo(0, 0);
  }
  de.classList.toggle('fm-viewport-lock', lock);
}
function applyInitialTab() {
  syncInitialTabVisual();
  syncFilesViewportLock();
  persistTab(S.tab);
  loadTabData(S.tab);
}
// Keep the outgoing view out of the flex layout and retire it before another switch.
let finishTabMotion = null;
navReducedMotion.addEventListener?.('change', () => finishTabMotion?.());

function transitionTab(oldV, newV, direction) {
  finishTabMotion?.();
  oldV.classList.remove('is-active');
  newV.classList.add('is-visible', 'is-active');
  if (navReducedMotion.matches || document.hidden || !newV.animate) {
    oldV.classList.remove('is-visible');
    return;
  }

  oldV.classList.add('is-leaving');
  oldV.inert = true;
  const options = { duration: TAB_MOTION_MS, easing: 'cubic-bezier(.32,.12,.26,1)' };
  const centered = { transform: 'translateX(0)', opacity: 1 };
  const offset = sign => ({ transform: 'translateX(' + sign * 20 + 'px)', opacity: 0 });
  const exit = oldV.animate([centered, offset(-direction)], options);
  const enter = newV.animate([offset(direction), centered], options);
  finishTabMotion = () => {
    exit.onfinish = null;
    exit.cancel();
    enter.cancel();
    oldV.classList.remove('is-visible', 'is-leaving');
    oldV.inert = false;
    finishTabMotion = null;
  };
  exit.onfinish = finishTabMotion;
}

function switchTab(idx) {
  if (idx < 0 || idx >= TAB_KEYS.length) return;
  if (idx === S.tab) return playNavIcon(idx);
  cancelPendingMedal();
  subPaneMotion?.cancel();
  if (S.tab === 3 && S.mgmtTab === 'files') {
    if (typeof saveFilesViewMemory === 'function') saveFilesViewMemory();
    if (typeof closeFilesPopovers === 'function') closeFilesPopovers();
  }
  if (S.tab === 1) {
    shelfDrag.cancel();
    if (S.shelfSelectedId) closeShelfMezzanine();
    if (shelfFolderOpen()) closeShelfFolder(true);
    S.shelfPendingInspect = '';
    clearTimeout(shelfInspectTimer);
    exitShelfBookcase({ changingTab: true });
  }
  if (S.tab === 2 && typeof pauseWebdavBooks === 'function') pauseWebdavBooks();
  const direction = Math.sign(idx - S.tab);
  const oldV = document.getElementById('view' + S.tab);
  const newV = document.getElementById('view' + idx);
  S.tab = idx;
  persistTab(idx);
  syncFilesViewportLock();
  syncNav(idx);
  playNavIcon(idx);

  transitionTab(oldV, newV, direction);
  if (idx === 1 && (S.shelfSelectedId || useBookcaseView())) renderShelf();
  loadTabData(idx, true);
}
window.addEventListener('hashchange', () => {
  const h = (location.hash || '').replace(/^#/, '').toLowerCase();
  const idx = TAB_KEYS.indexOf(h);
  if (idx >= 0 && idx !== S.tab) switchTab(idx);
});

/* Custom Dropdown Engine & Popover Menus */
const CSEL = {};
const CSEL_CHECK_SVG = '<svg class="ic ic-xs csel-check" viewBox="0 0 24 24"><polyline points="20 6 9 17 4 12"/></svg>';

function closeAllCSelects(exceptId = '') {
  Object.keys(CSEL).forEach(k => {
    if (k !== exceptId) {
      document.getElementById(k)?.classList.remove('is-open');
      const btn = document.getElementById(k + 'Btn');
      if (btn?.getAttribute('aria-haspopup') === 'menu') btn.setAttribute('aria-expanded', 'false');
      if (btn && document.activeElement === btn) btn.blur();
    }
  });
}
function toggleCSelect(id, e) {
  if (e) e.stopPropagation();
  const root = document.getElementById(id);
  const btn = document.getElementById(id + 'Btn');
  if (!root || (btn && btn.disabled)) return;
  document.getElementById('serviceMenu').classList.remove('is-open');
  closeSrcRowMenu();
  if (typeof closeDiscoverTuneMenu === 'function') closeDiscoverTuneMenu();
  if (typeof closeShelfTypeMenu === 'function') closeShelfTypeMenu();
  closeAllCSelects(id);
  const open = root.classList.toggle('is-open');
  if (btn?.getAttribute('aria-haspopup') === 'menu') btn.setAttribute('aria-expanded', open ? 'true' : 'false');
  if (!open && btn && document.activeElement === btn) btn.blur();
}
function setCSelectOptions(id, options, preferredVal, onChange) {
  const opts = options || [];
  let val = preferredVal;
  if (!opts.some(o => o.value === val)) {
    val = opts.length ? opts[0].value : '';
  }
  CSEL[id] = { options: opts, value: val, onChange };
  const menu = document.getElementById(id + 'Menu');
  if (menu) {
    menu.innerHTML = opts.map((o, idx) => `<button type="button" class="csel-opt${o.value === val ? ' is-active' : ''}" onclick="pickCSelect('${id}', ${idx})"><span class="csel-opt-t">${esc(o.label)}</span>${CSEL_CHECK_SVG}</button>`).join('');
  }
  const active = opts.find(o => o.value === val);
  const lbl = document.getElementById(id + 'Label');
  if (lbl) lbl.textContent = active ? active.label : '-';
}
function setCSelectValue(id, val) {
  const st = CSEL[id];
  if (!st || !st.options.some(o => o.value === val)) return;
  st.value = val;
  const menu = document.getElementById(id + 'Menu');
  if (menu) {
    menu.querySelectorAll('.csel-opt').forEach((el, idx) => {
      el.classList.toggle('is-active', st.options[idx]?.value === val);
    });
  }
  const active = st.options.find(o => o.value === val);
  const lbl = document.getElementById(id + 'Label');
  if (lbl && active) lbl.textContent = active.label;
}
function getCSelectValue(id) {
  return CSEL[id]?.value ?? '';
}
function setCSelectDisabled(id, disabled) {
  const btn = document.getElementById(id + 'Btn');
  if (btn) btn.disabled = !!disabled;
  if (disabled) document.getElementById(id)?.classList.remove('is-open');
}
function pickCSelect(id, idx) {
  const st = CSEL[id];
  if (!st || !st.options[idx]) return;
  const nextVal = st.options[idx].value;
  const changed = nextVal !== st.value;
  setCSelectValue(id, nextVal);
  document.getElementById(id)?.classList.remove('is-open');
  const btn = document.getElementById(id + 'Btn');
  if (btn && document.activeElement === btn) btn.blur();
  if (changed && typeof st.onChange === 'function') st.onChange(nextVal);
}

const SHELF_FILTER_LABELS = { all: '全部', local: '本地', cloud: '云端', online: '在线', finished: '已读完' };

function syncShelfTypeUI(val) {
  const mode = SHELF_FILTER_LABELS[val] ? val : 'all';
  const lbl = document.getElementById('shelfTypeLabel');
  if (lbl) lbl.textContent = SHELF_FILTER_LABELS[mode];
  document.querySelectorAll('#shelfFilterPills .dtune-fmt-pill').forEach(btn => {
    btn.classList.toggle('is-active', btn.dataset.filter === mode);
  });
}

function pickShelfFilter(val) {
  closeShelfTypeMenu();
  setShelfFilter(val);
}

function closeShelfTypeMenu() {
  const root = document.getElementById('shelfType');
  const btn = document.getElementById('shelfTypeBtn');
  root?.classList.remove('is-open');
  btn?.setAttribute('aria-expanded', 'false');
  if (btn && document.activeElement === btn) btn.blur();
}

function toggleShelfTypeMenu(e) {
  if (e) e.stopPropagation();
  closeAllCSelects();
  document.getElementById('serviceMenu')?.classList.remove('is-open');
  document.getElementById('deviceCtrlMenu')?.classList.remove('is-open');
  closeSrcRowMenu();
  if (typeof closeDiscoverTuneMenu === 'function') closeDiscoverTuneMenu();
  const root = document.getElementById('shelfType');
  const btn = document.getElementById('shelfTypeBtn');
  if (!root || (btn && btn.disabled)) return;
  if (typeof sync040RunningUI === 'function') sync040RunningUI(isLegadoLocked());
  const open = root.classList.toggle('is-open');
  btn?.setAttribute('aria-expanded', open ? 'true' : 'false');
  if (!open && btn && document.activeElement === btn) btn.blur();
}

function closeUpdateMenu(restoreFocus = false) {
  const menu = document.querySelector('.update-menu.is-open');
  if (!menu) return;
  const button = menu.previousElementSibling;
  menu.classList.remove('is-open');
  menu.inert = true;
  button.setAttribute('aria-expanded', 'false');
  if (restoreFocus) button.focus({ preventScroll: true });
}

function toggleUpdateMenu(button) {
  const menu = document.getElementById(button.getAttribute('aria-controls'));
  const opening = !menu.classList.contains('is-open');
  closePopovers();
  if (!opening) return;
  const panel = document.getElementById('mgmtPane_settings').getBoundingClientRect();
  const nav = document.getElementById('navBar').getBoundingClientRect();
  const anchor = button.getBoundingClientRect();
  const bottom = nav.top > panel.top ? Math.min(panel.bottom, nav.top) : panel.bottom;
  const below = bottom - anchor.bottom;
  menu.classList.toggle('opens-up', below < menu.offsetHeight + 6 && anchor.top - panel.top > below);
  menu.inert = false;
  menu.classList.add('is-open');
  button.setAttribute('aria-expanded', 'true');
}

function closePopovers() {
  closeUpdateMenu();
  document.getElementById('serviceMenu').classList.remove('is-open');
  document.getElementById('deviceCtrlMenu')?.classList.remove('is-open');
  closeSrcRowMenu();
  if (typeof closeDiscoverTuneMenu === 'function') closeDiscoverTuneMenu();
  closeShelfTypeMenu();
  if (typeof closeFilesPopovers === 'function') closeFilesPopovers();
  closeAllCSelects();
}
function toggleMenu(e) {
  e.stopPropagation();
  closeAllCSelects();
  document.getElementById('deviceCtrlMenu')?.classList.remove('is-open');
  closeSrcRowMenu();
  if (typeof closeDiscoverTuneMenu === 'function') closeDiscoverTuneMenu();
  closeShelfTypeMenu();
  const menu = document.getElementById('serviceMenu');
  const open = menu.classList.toggle('is-open');
  if (open) {
    renderMenuPeers();
    syncLegadoAutoStartUI();
    if (S.online) loadLegadoAutoStart();
    const hasMultiHistory = (S.syncPeers && S.syncPeers.length > 0)
      || ((S.status?.knownPeersCount || 0) > 0)
      || !!(S.status?.lanSyncEnabled || S.syncCfg?.lanSyncEnabled);
    if (!IS_COMPANION_APP && hasMultiHistory && S.online && !S.syncPeersScanning && (Date.now() - (S.syncPeersLoadedAt || 0) > 60000)) {
      loadSyncPeers(false);
    }
  }
}
function closeSrcRowMenu() {
  document.getElementById('srcRowMenu')?.classList.remove('is-open');
  document.querySelectorAll('#sourcesList .src-row-more.is-open').forEach(b => b.classList.remove('is-open'));
  S.srcRowMenuIndex = null;
}
document.addEventListener('click', (e) => {
  if (!e.target.closest('.update-more')) closeUpdateMenu();
  if (!e.target.closest('.csel')) {
    closeAllCSelects();
  }
  if (!e.target.closest('#connBtn') && !e.target.closest('#serviceMenu')) {
    document.getElementById('serviceMenu').classList.remove('is-open');
  }
  if (!e.target.closest('#topDeviceCtrlBtn') && !e.target.closest('#deviceCtrlMenu')) {
    document.getElementById('deviceCtrlMenu')?.classList.remove('is-open');
  }
  if (!e.target.closest('#srcRowMenu') && !e.target.closest('.src-row-more')) {
    closeSrcRowMenu();
  }
  if (!e.target.closest('#discoverTuneBtn') && !e.target.closest('#discoverTuneMenu')) {
    if (typeof closeDiscoverTuneMenu === 'function') closeDiscoverTuneMenu();
  }
  if (!e.target.closest('#shelfType')) {
    closeShelfTypeMenu();
  }
  if (!e.target.closest('#fmUploadBtn') && !e.target.closest('#fmUploadMenu')
    && !e.target.closest('#fmMoreBtn') && !e.target.closest('#fmMoreMenu')
    && !e.target.closest('#fileRowMenu') && !e.target.closest('.fm-row-actions')) {
    if (typeof closeFilesPopovers === 'function') closeFilesPopovers();
  }
});

/* Modals with Open/Close Animation & Background Scroll Lock */
const _openModals = new Set();
const modalExits = new WeakMap();
let _modalTouchStartY = 0;
function syncModalScrollLock() {
  // CSS hides the bars during a preview or prompt. Clear their open state
  // too, so closing the overlay cannot bring them back.
  if (_openModals.size && S.bookcaseSession) showBookcaseTools(false);
  document.documentElement.classList.toggle('is-modal-open', _openModals.size > 0);
}
// Scope shared confirmations to the page that opened them.
const settingsDialogs = new Set([
  'fontsModal', 'dictModal', 'phoneCacheModal', 'btMapperModal', 'legadoStorageModal',
  'webdavModal', 'exchangeModal', 'androidBooksModal', 'readingImportModal',
  'pairPinModal', 'batchUpdateModal', 'releaseModal', 'cloudLibrary', 'qrModal'
]);
const findDialogs = new Set([
  'sourcesManageModal', 'srcTextModal', 'bookLinkModal', 'bookSearchDetailModal',
  'zlibModal', 'zlibDownloadedModal', 'zlibDetailModal', 'webdavBooksModal',
  'kmoeModal', 'kmoeComicModal', 'kmoeWarnModal', 'kmoeCoverModal', 'kmoeFollowedModal'
]);
// Multi-view switchable sheets use a compact-stable mid height; long list browsers use a tall height.
const midFixedSettingsDialogs = new Set([
  'dictModal', 'readingImportModal', 'releaseModal', 'legadoStorageModal', 'webdavBooksModal'
]);
const tallFixedSettingsDialogs = new Set([
  'cloudLibrary', 'sourcesManageModal', 'zlibDownloadedModal', 'kmoeFollowedModal'
]);
const settingsSheets = new WeakMap();
function prepareSettingsSheet(el) {
  settingsSheets.get(el)?.dispose();
  const enabled = el.id === 'medalModal' || el.id === 'reportModal' || el.id === 'quoteCardModal' ||
    (S.tab === 2 && findDialogs.has(el.id)) ||
    (S.tab === 3 && S.mgmtTab === 'settings' && settingsDialogs.has(el.id));
  el.classList.toggle('settings-sheet', enabled);
  const isMidFixed = enabled && midFixedSettingsDialogs.has(el.id);
  const isTallFixed = enabled && tallFixedSettingsDialogs.has(el.id);
  const fixedHeight = isMidFixed || isTallFixed;
  el.classList.toggle('is-fixed-sheet', fixedHeight);
  el.classList.toggle('is-mid-sheet', isMidFixed);
  if (!enabled) return;
  const card = el.querySelector('.modal-card');
  const viewport = window.visualViewport;
  let previous = 0, motion, frame;
  function fit() {
    const height = Math.round(viewport?.height || innerHeight);
    const top = Math.round(viewport?.offsetTop || 0);
    el.style.setProperty('--sheet-top', top + 'px');
    el.style.setProperty('--sheet-height', height + 'px');
    el.classList.toggle('short-sheet', height < 460);
    previous = 0;
    motion?.cancel();
    cancelAnimationFrame(frame);
    frame = requestAnimationFrame(() => {
      const field = document.activeElement;
      if (card.contains(field) && field.matches('input, textarea')) {
        field.scrollIntoView({ block: 'nearest', inline: 'nearest' });
      }
    });
  }
  fit();
  viewport?.addEventListener('resize', fit);
  viewport?.addEventListener('scroll', fit);
  window.addEventListener('resize', fit);
  // Keep height intrinsic. Animate only between two measured sizes, never
  // pin a height after the transition or measure our own intermediate frames.
  function resize() {
    if (fixedHeight || motion || !el.classList.contains('is-open')) return;
    const next = card.offsetHeight, from = previous;
    previous = next;
    if (!from || Math.abs(next - from) < 2 || navReducedMotion.matches || !card.animate) return;
    motion = card.animate([{ height: from + 'px' }, { height: next + 'px' }],
      { duration: 210, easing: 'cubic-bezier(.22,1,.36,1)' });
    motion.onfinish = () => { motion = null; resize(); };
    motion.oncancel = () => { motion = null; };
  }
  const observer = window.ResizeObserver && new ResizeObserver(resize);
  observer?.observe(card);
  // If a tab changes mid-transition, start from the visible height.
  function resizeFrom(height) {
    if (motion) {
      motion.onfinish = motion.oncancel = null;
      motion.cancel();
      motion = null;
    }
    previous = height;
    resize();
  }
  function dispose() {
    observer?.disconnect();
    motion?.cancel();
    cancelAnimationFrame(frame);
    viewport?.removeEventListener('resize', fit);
    viewport?.removeEventListener('scroll', fit);
    window.removeEventListener('resize', fit);
    settingsSheets.delete(el);
  }
  settingsSheets.set(el, { resizeFrom, dispose });
}
const SELF_HISTORY_MODALS = new Set(['shelfDetail', 'shelfFolderModal', 'medalModal']);
let boxModalSelfBack = false;
let boxModalPopTimer = 0;

function hasRegularModalLayer() {
  if (_openModals.has('shelfDetail') || _openModals.has('medalModal') || (typeof shelfFolderOpen === 'function' && shelfFolderOpen())) {
    return false;
  }
  for (const id of _openModals) {
    if (!SELF_HISTORY_MODALS.has(id)) return true;
  }
  return false;
}

function pushBoxModalHistory() {
  try {
    if (!history.state?.boxModal) history.pushState({ boxModal: true }, '');
  } catch {}
}

function scheduleBoxModalHistoryCleanup() {
  clearTimeout(boxModalPopTimer);
  boxModalPopTimer = setTimeout(() => {
    boxModalPopTimer = 0;
    if (!hasRegularModalLayer() && history.state?.boxModal) {
      boxModalSelfBack = true;
      try { history.back(); } catch { boxModalSelfBack = false; }
    }
  }, 0);
}

function dismissTopModalLayer() {
  const releaseMenu = document.getElementById('releaseMenu');
  if (releaseMenu && releaseMenu.getAttribute('aria-hidden') === 'false') {
    document.getElementById('releaseSelect')?.click();
    return true;
  }
  const vocabExport = document.getElementById('vocabExport');
  if (vocabExport?.open) {
    vocabExport.open = false;
    return true;
  }
  const discoverTune = document.getElementById('discoverTuneMenu');
  if (discoverTune?.classList.contains('is-open') && typeof closeDiscoverTuneMenu === 'function') {
    closeDiscoverTuneMenu();
    return true;
  }
  if (document.getElementById('shelfType')?.classList.contains('is-open')) {
    closeShelfTypeMenu();
    return true;
  }
  const srcRowMenu = document.getElementById('srcRowMenu');
  if (srcRowMenu?.classList.contains('is-open')) {
    closeSrcRowMenu();
    return true;
  }
  if (document.getElementById('sourcesManageModal')?.classList.contains('is-open') && S.srcBatchMode) {
    setSourceBatchMode(false);
    return true;
  }
  let topId = '';
  for (const id of _openModals) {
    if (!SELF_HISTORY_MODALS.has(id)) topId = id;
  }
  if (!topId) return false;
  if (topId === 'readingImportModal' && typeof window.stepBackReadingImport === 'function' && window.stepBackReadingImport()) {
    return true;
  }
  if (topId === 'legadoStorageModal' && document.getElementById('stBackBtn')?.style.display !== 'none') {
    showStoragePane('overview');
    return true;
  }
  if (topId === 'webdavBooksModal' && document.getElementById('wdModalBackBtn')?.style.display !== 'none' && typeof window.showWebdavModalListView === 'function') {
    window.showWebdavModalListView();
    return true;
  }
  if (topId === 'releaseModal') {
    document.getElementById('releaseClose')?.click();
    return true;
  }
  if (topId === 'cloudLibrary') {
    document.querySelector('#cloudLibrary header [data-cloud="back"]')?.click();
    return true;
  }
  const closers = {
    batchUpdateModal: () => closeBatchUpdateModal(),
    sourcesManageModal: () => closeSourcesManageModal(),
    wpCropModal: () => closeWpCropModal(),
    readingImportModal: () => window.closeReadingImportModal?.(),
    zlibModal: () => window.closeZlibModal?.(),
    kmoeModal: () => window.closeKmoeModal?.(),
    webdavBooksModal: () => window.closeWebdavBooksModal?.(),
  };
  if (closers[topId]) closers[topId]();
  else closeModal(topId);
  return true;
}

function openModal(id) {
  const el = document.getElementById(id);
  if (!el) return;
  modalExits.delete(el);
  prepareSettingsSheet(el);
  _openModals.add(id);
  syncModalScrollLock();
  if (!SELF_HISTORY_MODALS.has(id) && hasRegularModalLayer()) {
    clearTimeout(boxModalPopTimer);
    pushBoxModalHistory();
  }
  el.classList.add('is-visible');
  if (id === 'shelfDetail' || el.classList.contains('shelf-sheet') || el.classList.contains('settings-sheet')) {
    el.querySelector('.modal-card').scrollTop = 0;
  }
  requestAnimationFrame(() => {
    if (!_openModals.has(id)) return;
    // Establish the starting position even when open and paint share a frame.
    el.querySelector('.modal-card')?.getBoundingClientRect();
    el.classList.add('is-open');
  });
}
function closeModal(id) {
  if (id === 'batteryTrendModal') batteryDetails.close();
  if (id === 'shelfGroupsModal' && L040.groupBusy) return;
  if (id === 'bookGroupsModal' && document.getElementById('bookGroupsDone').disabled) return;
  const el = document.getElementById(id);
  _openModals.delete(id);
  syncModalScrollLock();
  if (!SELF_HISTORY_MODALS.has(id) && !hasRegularModalLayer() && history.state?.boxModal) {
    scheduleBoxModalHistoryCleanup();
  }
  if (!el) return;
  settingsSheets.get(el)?.dispose();
  el.classList.remove('is-open');
  // Let the panel finish its actual travel, including interrupted openings.
  // An older exit must never clear a reopened dialog or its replacement.
  const panel = el.querySelector('.modal-card');
  const exit = panel?.getAnimations?.().find(a => a.transitionProperty === 'transform');
  const hide = () => {
    if (modalExits.get(el) !== hide) return;
    modalExits.delete(el);
    el.classList.remove('is-visible', 'settings-sheet', 'short-sheet', 'is-fixed-sheet', 'is-mid-sheet');
    el.style.removeProperty('--sheet-top');
    el.style.removeProperty('--sheet-height');
    if (id === 'shelfDetail') document.getElementById('shelfDetailBody').textContent = '';
  };
  modalExits.set(el, hide);
  if (exit?.finished) exit.finished.then(hide, hide);
  else if (panel && (exit || !panel.getAnimations) && !navReducedMotion.matches) setTimeout(hide, 300);
  else hide();
}
function findModalScrollableTarget(target, card) {
  let cur = target;
  const boundary = card.parentElement.matches('.shelf-sheet, .settings-sheet') ? card.parentElement : card;
  while (cur && cur !== boundary) {
    const st = getComputedStyle(cur);
    const oy = st.overflowY;
    const ox = st.overflowX;
    const canY = (oy === 'auto' || oy === 'scroll') && cur.scrollHeight > cur.clientHeight + 1;
    const canX = (ox === 'auto' || ox === 'scroll') && cur.scrollWidth > cur.clientWidth + 1;
    if (canY || canX) return { el: cur, canY, canX };
    cur = cur.parentElement;
  }
  return null;
}
document.addEventListener('touchstart', (e) => {
  if (!document.documentElement.classList.contains('is-modal-open')) return;
  if (e.touches && e.touches.length > 0) {
    _modalTouchStartY = e.touches[0].clientY;
  }
}, { passive: true });
document.addEventListener('touchmove', (e) => {
  if (!document.documentElement.classList.contains('is-modal-open')) return;
  const target = e.target;
  if (!(target instanceof Element)) {
    e.preventDefault();
    return;
  }
  if (target.closest('input[type="range"], canvas')) return;
  if (target.closest('#shelfBookMoreMenu.is-open')) return;
  const card = target.closest('.modal-backdrop.is-visible .modal-card');
  if (!card) {
    e.preventDefault();
    return;
  }
  const hit = findModalScrollableTarget(target, card);
  if (!hit) {
    e.preventDefault();
    return;
  }
  if (hit.canY && e.touches && e.touches.length > 0) {
    const dy = e.touches[0].clientY - _modalTouchStartY;
    const el = hit.el;
    if ((el.scrollTop <= 0 && dy > 0) || (el.scrollTop + el.clientHeight >= el.scrollHeight - 1 && dy < 0)) {
      e.preventDefault();
    }
  }
}, { passive: false });
document.addEventListener('wheel', (e) => {
  if (!document.documentElement.classList.contains('is-modal-open')) return;
  const target = e.target;
  if (!(target instanceof Element)) {
    e.preventDefault();
    return;
  }
  if (target.closest('#shelfBookMoreMenu.is-open')) return;
  const card = target.closest('.modal-backdrop.is-visible .modal-card');
  if (!card) {
    e.preventDefault();
    return;
  }
  const hit = findModalScrollableTarget(target, card);
  if (!hit) {
    e.preventDefault();
    return;
  }
  if (hit.canY) {
    const el = hit.el;
    if ((el.scrollTop <= 0 && e.deltaY < 0) || (el.scrollTop + el.clientHeight >= el.scrollHeight - 1 && e.deltaY > 0)) {
      e.preventDefault();
    }
  }
}, { passive: false });
function openConfirm(title, desc, btnText, isDanger, fn, opt) {
  document.getElementById('confirmTitle').textContent = title;
  document.getElementById('confirmDesc').textContent = desc;
  const ok = document.getElementById('confirmOkBtn');
  ok.previousElementSibling.style.display = opt?.notice ? 'none' : '';
  ok.style.gridColumn = opt?.notice ? '1 / -1' : '';
  ok.textContent = btnText;
  ok.className = 'btn ' + (isDanger ? 'btn-danger' : '');
  const optWrap = document.getElementById('confirmOptWrap');
  const optCheck = document.getElementById('confirmOptCheck');
  const optLabel = document.getElementById('confirmOptLabel');
  if (optWrap && optCheck && optLabel) {
    if (opt && opt.label) {
      optLabel.textContent = opt.label;
      optCheck.checked = !!opt.checked;
      optWrap.style.display = 'flex';
    } else {
      optCheck.checked = false;
      optWrap.style.display = 'none';
    }
  }
  S.confirmFn = fn;
  openModal('confirmModal');
}
function runConfirm() {
  const fn = S.confirmFn;
  const optChecked = !!document.getElementById('confirmOptCheck')?.checked;
  closeModal('confirmModal');
  if (fn) fn(optChecked);
}

async function openQrModal() {
  document.getElementById('serviceMenu')?.classList.remove('is-open');
  const urls = getAccessUrls();
  document.getElementById('qrUrlText').textContent = urls.ipUrl;
  const mdnsRow = document.getElementById('qrMdnsRow');
  const mdnsText = document.getElementById('qrMdnsText');
  if (mdnsRow && mdnsText) {
    if (urls.mdnsUrl) {
      mdnsText.textContent = urls.mdnsUrl;
      mdnsRow.style.display = 'flex';
    } else {
      mdnsRow.style.display = 'none';
    }
  }
  document.getElementById('qrModalImg').src = '/api/qr.png?pair=1&t=' + Date.now();
  if (S.status?.requirePin && !S.securityPin) {
    await loadSecuritySettings();
  }
  const pinChip = document.getElementById('qrPinChip');
  const pinVal = document.getElementById('qrPinVal');
  if (pinChip && pinVal) {
    if (S.requirePin && S.securityPin) {
      pinVal.textContent = S.securityPin;
      pinChip.style.display = 'flex';
    } else {
      pinChip.style.display = 'none';
    }
  }
  openModal('qrModal');
}
function refreshQrPairCode() {
  const img = document.getElementById('qrModalImg');
  if (img) {
    img.src = '/api/qr.png?pair=1&refresh=1&t=' + Date.now();
  }
  toast('已刷新一次性绑定码', 'ok');
}
const ICON_LOCK_XS = '<svg class="ic ic-xs" viewBox="0 0 24 24"><rect x="3" y="11" width="18" height="11" rx="2"/><path d="M7 11V7a5 5 0 0 1 10 0v4"/></svg>';
const ICON_LOCK_SM = '<svg class="ic ic-sm" viewBox="0 0 24 24"><rect x="3" y="11" width="18" height="11" rx="2"/><path d="M7 11V7a5 5 0 0 1 10 0v4"/></svg>';
const ICON_UPLOAD_SM = '<svg class="ic ic-sm" viewBox="0 0 24 24"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="17 8 12 3 7 8"/><line x1="12" y1="3" x2="12" y2="15"/></svg>';
const ICON_UPLOAD_XS = '<svg class="ic ic-xs" viewBox="0 0 24 24"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="17 8 12 3 7 8"/><line x1="12" y1="3" x2="12" y2="15"/></svg>';

const ICON_EXIT_XS = '<svg class="ic ic-xs" viewBox="0 0 24 24"><path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4"/><polyline points="16 17 21 12 16 7"/><line x1="21" y1="12" x2="9" y2="12"/></svg>';

function toggleAcc(id) {
  const el = document.getElementById(id);
  const open = el.classList.toggle('is-open');
  localStorage.setItem('kd_acc_' + id, open ? '1' : '0');
}
function restoreAccState(id, defaultOpen) {
  const saved = localStorage.getItem('kd_acc_' + id);
  const open = saved === null ? !!defaultOpen : (saved === '1');
  document.getElementById(id).classList.toggle('is-open', open);
}
function isLegadoLocked() {
  return !!(S.status && S.status.legadoRunning);
}
// Keep book edits locked. Only the version with verified shelf locking can
// manage groups and pins while the reader is open.
function shelfGroupsLocked(running = isLegadoLocked()) {
  return running && S.status?.legadoVersion !== '0.7.1';
}
function isLegadoInstalled() {
  return !!(S.status && String(S.status.legadoVersion || '').trim());
}
// Keep the revision visible even when a narrow screen hides the branch and date.
function splitTestVersion(version) {
  return version.match(/^(\d+(?:\.\d+){1,3})(-.*?\b)(r\d+)\b(.*)$/i);
}
function renderSettingsVersion(id, version) {
  const el = document.getElementById(id);
  const value = String(version || '').trim().replace(/^v/i, '');
  const full = value ? 'v' + value : '未安装';
  if (el.textContent === full) return;
  el.classList.toggle('is-missing', !value);
  const parts = splitTestVersion(value);
  el.title = full;
  el.closest('.release-row').classList.toggle('has-build', !!parts);
  if (!parts) {
    el.textContent = full;
    return;
  }
  const [, base, branch, revision, date] = parts;
  el.innerHTML = 'v' + esc(base) + '<span class="build-detail">' + esc(branch) + '</span>' +
    '<strong class="build-revision">' + esc(revision) + '</strong><span class="build-detail">' + esc(date) + '</span>';
}
function syncRunningLockUI(running) {
  const retryBtn = document.getElementById('retryImportBtn');
  if (retryBtn) {
    if (S.inboxImporting) {
      retryBtn.disabled = true;
      retryBtn.innerHTML = '解析中…';
    } else {
      retryBtn.disabled = S.isBusy;
      retryBtn.innerHTML = '重试解析';
    }
  }
  const legadoBusy = !!S.legadoUpdating;
  const installed = !S.status || isLegadoInstalled();
  const upBtn = document.getElementById('upUploadBtn');
  if (upBtn) {
    upBtn.disabled = legadoBusy;
    upBtn.setAttribute('aria-disabled', String(running || legadoBusy));
    upBtn.classList.toggle('is-locked', running && !legadoBusy);
    upBtn.innerHTML = `${running ? ICON_LOCK_XS : ICON_UPLOAD_XS}<span>${installed ? '本地更新' : '本地安装'}</span>`;
  }
  const upCheckBtn = document.getElementById('upCheckBtn');
  if (upCheckBtn) {
    const busy = !!S.legadoRemoteChecking || legadoBusy;
    upCheckBtn.disabled = busy;
    upCheckBtn.setAttribute('aria-disabled', String(running || busy));
    upCheckBtn.classList.toggle('is-locked', running && !busy);
    upCheckBtn.innerHTML = S.legadoRemoteChecking
      ? '检查中…'
      : (running ? `${ICON_LOCK_XS}<span>检查更新</span>` : '检查更新');
  }
  const upRecheckBtn = document.getElementById('upRecheckBtn');
  if (upRecheckBtn) {
    const busy = !!S.legadoRemoteChecking || legadoBusy;
    upRecheckBtn.disabled = busy;
    upRecheckBtn.setAttribute('aria-disabled', String(running || busy));
    upRecheckBtn.classList.toggle('is-locked', running && !busy);
    upRecheckBtn.classList.toggle('is-spinning', !!S.legadoRemoteChecking);
  }
  const upRemoteBtn = document.getElementById('upRemoteBtn');
  if (upRemoteBtn) {
    const busy = legadoBusy || !!S.legadoRemoteChecking;
    upRemoteBtn.disabled = busy;
    upRemoteBtn.setAttribute('aria-disabled', String(running || busy));
    upRemoteBtn.classList.toggle('is-locked', running && !busy);
    const label = legadoBusy ? (installed ? '更新中…' : '安装中…')
      : S.legadoRemoteChecking ? '检查中…' : (installed ? '立即更新' : '在线安装');
    upRemoteBtn.innerHTML = (running && !busy) ? `${ICON_LOCK_XS}<span>${label}</span>` : label;
  }
  const saveAllBtn = document.getElementById('davCfgSaveAllBtn');
  if (saveAllBtn) {
    saveAllBtn.disabled = isLanSyncEnabled();
    saveAllBtn.textContent = '保存';
  }
  const mezz = document.getElementById('shelfMezz');
  if (mezz) {
    mezz.querySelectorAll('[data-lock-title]').forEach(btn => {
      btn.disabled = btn.matches('[data-shelf-group], [data-live-edit]') ? shelfGroupsLocked(running) : running;
      btn.title = btn.disabled ? '开源阅读运行中，已锁定' : btn.dataset.lockTitle;
    });
    const saveBtn = mezz.querySelector('#renameSaveBtn');
    if (saveBtn) {
      saveBtn.disabled = shelfGroupsLocked(running);
      saveBtn.innerHTML = saveBtn.disabled ? `${ICON_LOCK_XS}<span>已锁定</span>` : '保存';
    }
  }
  updateShelfBatchBar();
  syncLegadoControlUI();
  syncDeviceCtrlActions();
  syncSourcesRunningUI(running);
  if (typeof syncBookSearchRunningState === 'function') syncBookSearchRunningState(running);
  if (typeof sync040RunningUI === 'function') sync040RunningUI(running);
  if (typeof syncDictRunningUI === 'function') syncDictRunningUI(running);
  if (S.legadoStorage && document.getElementById('legadoStorageModal')?.classList.contains('is-visible')) {
    renderLegadoStorageModal();
  }
  syncLegadoAutoStartUI();
}

function syncSourcesRunningUI(running) {
  const refBtn = document.getElementById('srcRefreshBtn');
  if (refBtn) refBtn.disabled = !!S.sourcesLoading;
  document.querySelectorAll('#sourcesList .switch').forEach(sw => {
    sw.disabled = false;
    const isOn = sw.classList.contains('is-on');
    sw.title = isOn ? '已启用，点击禁用' : '已禁用，点击启用';
  });
}

function syncLegadoControlUI() {
  const running = isLegadoLocked();
  const state = S.legadoCtrlState;
  const busy = !!state || !!S.isBusy;

  const launch = document.getElementById('heroLegadoOpenBtn');
  launch.hidden = !isLegadoInstalled() && !running && !state;
  launch.disabled = busy || S.legadoUpdating || !S.online || !_statusEverOk;
  launch.classList.toggle('is-running', running && state !== 'starting');
  launch.querySelector('span').textContent = state === 'starting' ? '打开中…'
    : state === 'stopping' ? '退出中…' : running ? '退出阅读' : '打开阅读';

  const stopAlertBtn = document.getElementById('runningAlertStopBtn');
  if (stopAlertBtn) {
    stopAlertBtn.disabled = busy;
    stopAlertBtn.textContent = state === 'stopping' ? '退出中…' : '退出';
  }

  const srcStopBtn = document.getElementById('srcAlertStopBtn');
  if (srcStopBtn) {
    srcStopBtn.disabled = busy;
    srcStopBtn.textContent = state === 'stopping' ? '退出中…' : '退出';
  }

  const searchStopBtn = document.getElementById('searchAlertStopBtn');
  if (searchStopBtn) {
    searchStopBtn.disabled = busy;
    searchStopBtn.textContent = state === 'stopping' ? '退出中…' : '退出';
  }
}

function onHeroLegadoAction() {
  if (isLegadoLocked()) stopLegadoApp();
  else if (isLegadoInstalled()) runLegadoControl(true);
}

function stopLegadoApp() {
  if (S.legadoCtrlState || S.isBusy || !S.online) return;
  openConfirm(
    '退出开源阅读',
    '将安全退出 Kindle 上的开源阅读，当前阅读进度与时长会自动保存并返回原厂主页。确定退出吗？',
    '确认退出',
    false,
    () => runLegadoControl(false)
  );
}

async function runLegadoControl(start) {
  if (S.legadoCtrlState || S.isBusy || !S.online || !_statusEverOk || (start && S.legadoUpdating)) return;
  const action = start ? '打开' : '退出';
  S.legadoCtrlState = start ? 'starting' : 'stopping';
  syncLegadoControlUI();
  try {
    const r = await fetch(start ? '/api/legado/start' : '/api/legado/stop', { method: 'POST' });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || d.ok === false) {
      toast(d.error || action + '开源阅读失败', 'err');
      return;
    }
    toast(d.message || (start ? '开源阅读已打开' : '开源阅读已安全退出'), 'ok');
  } catch {
    toast('请求' + action + '开源阅读失败，请检查网络连接', 'err');
  } finally {
    await refreshStatus();
    S.legadoCtrlState = '';
    syncLegadoControlUI();
  }
}

function renderFrontlightIcon(val) {
  const n = Number(val) || 0;
  if (n <= 0) {
    return {
      cls: 'is-off',
      svg: '<svg class="ic ic-sm" viewBox="0 0 24 24"><circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M2 12h2M20 12h2M6.34 17.66l-1.41 1.41M19.07 4.93l-1.41 1.41"/><line x1="3" y1="3" x2="21" y2="21"/></svg>'
    };
  }
  if (n <= 8) {
    return {
      cls: 'is-low',
      svg: '<svg class="ic ic-sm" viewBox="0 0 24 24"><circle cx="12" cy="12" r="3.5"/><path d="M12 4v2M12 18v2M4 12h2M18 12h2"/></svg>'
    };
  }
  if (n <= 16) {
    return {
      cls: 'is-mid',
      svg: '<svg class="ic ic-sm" viewBox="0 0 24 24"><circle cx="12" cy="12" r="4"/><path d="M12 2v2.2M12 19.8V22M4.93 4.93l1.56 1.56M17.51 17.51l1.56 1.56M2 12h2.2M19.8 12H22M6.49 17.51l-1.56 1.56M19.07 4.93l-1.56 1.56"/></svg>'
    };
  }
  return {
    cls: 'is-high',
    svg: '<svg class="ic ic-sm" viewBox="0 0 24 24"><circle cx="12" cy="12" r="4.3" fill="currentColor"/><path d="M12 1.5v2.8M12 19.7v2.8M4.58 4.58l1.98 1.98M17.44 17.44l1.98 1.98M1.5 12h2.8M19.7 12h2.8M6.56 17.44l-1.98 1.98M19.42 4.58l-1.98 1.98"/></svg>'
  };
}

function renderWarmthIcon(val) {
  const n = Number(val) || 0;
  if (n <= 0) {
    return {
      cls: 'is-cool',
      svg: '<svg class="ic ic-sm" viewBox="0 0 24 24"><path d="M12 2v20M4.93 6.5l14.14 11M19.07 6.5L4.93 17.5"/><path d="M9.5 4.5L12 7l2.5-2.5M9.5 19.5L12 17l2.5 2.5"/></svg>'
    };
  }
  if (n <= 12) {
    return {
      cls: 'is-warm-low',
      svg: '<svg class="ic ic-sm" viewBox="0 0 24 24"><path d="M20.5 13.5A8.5 8.5 0 0 1 10.5 3.5a8.5 8.5 0 1 0 10 10z"/></svg>'
    };
  }
  return {
    cls: 'is-warm-high',
    svg: '<svg class="ic ic-sm" viewBox="0 0 24 24"><path d="M20.5 13.5A8.5 8.5 0 0 1 10.5 3.5a8.5 8.5 0 1 0 10 10z" fill="currentColor"/><path d="M17 4v3M15.5 5.5h3"/></svg>'
  };
}

function updateSliderVisual(kind, val, maxVal) {
  const max = maxVal > 0 ? maxVal : 24;
  const v = Math.max(0, Math.min(max, Number(val) || 0));
  const pct = Math.round((v / max) * 100) + '%';
  if (kind === 'light') {
    const range = document.getElementById('ctrlLightRange');
    const valEl = document.getElementById('ctrlLightVal');
    const iconBtn = document.getElementById('ctrlLightIconBtn');
    if (range) {
      range.max = String(max);
      range.value = String(v);
      range.style.setProperty('--pct', pct);
    }
    if (valEl) valEl.textContent = v === 0 ? '已关' : `${v}/${max}`;
    if (iconBtn) {
      const icon = renderFrontlightIcon(v);
      iconBtn.className = `ctrl-icon-btn ${icon.cls}`;
      iconBtn.innerHTML = icon.svg;
    }
    if (v > 0) S.lastNonZeroLight = v;
  } else {
    const range = document.getElementById('ctrlWarmthRange');
    const valEl = document.getElementById('ctrlWarmthVal');
    const iconBtn = document.getElementById('ctrlWarmthIconBtn');
    if (range) {
      range.max = String(max);
      range.value = String(v);
      range.style.setProperty('--pct', pct);
    }
    if (valEl) valEl.textContent = v === 0 ? '冷白' : `${v}/${max}`;
    if (iconBtn) {
      const icon = renderWarmthIcon(v);
      iconBtn.className = `ctrl-icon-btn ${icon.cls}`;
      iconBtn.innerHTML = icon.svg;
    }
    if (v > 0) S.lastNonZeroWarmth = v;
  }
}

function applyDeviceLightUI(light) {
  if (!light) return;
  S.deviceLight = light;
  const lightRow = document.getElementById('ctrlLightRow');
  const warmthRow = document.getElementById('ctrlWarmthRow');
  const sep = document.getElementById('ctrlLightSep');
  const hasLight = !!light.hasFrontlight;
  const hasWarmth = !!light.hasWarmth;

  if (lightRow) lightRow.style.display = hasLight ? 'block' : 'none';
  if (warmthRow) warmthRow.style.display = hasWarmth ? 'block' : 'none';
  if (sep) sep.style.display = (hasLight || hasWarmth) ? 'block' : 'none';

  if (hasLight) updateSliderVisual('light', light.frontlight, light.maxFrontlight || 24);
  if (hasWarmth) updateSliderVisual('warmth', light.warmth, light.maxWarmth || 24);
}

function syncDeviceCtrlActions() {
  const running = isLegadoLocked();
  const refreshBtn = document.getElementById('ctrlRefreshBtn');
  if (refreshBtn) {
    refreshBtn.disabled = running || S.ctrlBusy;
    refreshBtn.title = running ? '开源阅读运行中，请在阅读器内刷新' : '触发一次全屏黑底白闪清除残影';
  }
  const lockBtn = document.getElementById('ctrlLockBtn');
  if (lockBtn) {
    lockBtn.disabled = S.ctrlBusy;
  }
}

async function loadDeviceLight() {
  const r = await fetch('/api/device/light', { cache: 'no-store' }).catch(() => null);
  if (!r) return;
  if (r.status === 401) { showAuthGate(); return; }
  const d = await r.json().catch(() => null);
  if (r.ok && d && d.light) applyDeviceLightUI(d.light);
}

function toggleDeviceCtrlMenu(e) {
  if (!S.online) return;
  e.stopPropagation();
  closeAllCSelects();
  document.getElementById('serviceMenu')?.classList.remove('is-open');
  document.getElementById('srcImportMenu')?.classList.remove('is-open');
  document.getElementById('srcMoreMenu')?.classList.remove('is-open');
  closeSrcRowMenu();
  if (typeof closeDiscoverTuneMenu === 'function') closeDiscoverTuneMenu();
  closeShelfTypeMenu();
  const menu = document.getElementById('deviceCtrlMenu');
  if (!menu) return;
  const open = menu.classList.toggle('is-open');
  if (open) {
    syncDeviceCtrlActions();
    if (S.deviceLight) applyDeviceLightUI(S.deviceLight);
    loadDeviceLight();
  }
}

async function commitDeviceLight(kind, val) {
  const isLight = kind === 'light';
  const gen = isLight ? ++S.lightGen : ++S.warmthGen;
  const payload = isLight ? { frontlight: Number(val) } : { warmth: Number(val) };
  try {
    const r = await fetch('/api/device/light', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload)
    });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || d.ok === false) {
      toast(d.error || '调节失败', 'err');
      loadDeviceLight();
      return;
    }
    const latestGen = isLight ? S.lightGen : S.warmthGen;
    if (d.light && gen === latestGen) {
      applyDeviceLightUI(d.light);
    }
  } catch {
    toast('设置灯光失败，请检查网络连接', 'err');
  }
}

function onFrontlightInput(raw) {
  const val = Number(raw);
  const max = S.deviceLight?.maxFrontlight || 24;
  updateSliderVisual('light', val, max);
  if (S.deviceLight) S.deviceLight.frontlight = val;
  clearTimeout(S.lightTimer);
  S.lightTimer = setTimeout(() => commitDeviceLight('light', val), 180);
}

function onFrontlightCommit(raw) {
  clearTimeout(S.lightTimer);
  commitDeviceLight('light', Number(raw));
}

function toggleFrontlightQuick() {
  const max = S.deviceLight?.maxFrontlight || 24;
  const cur = Number(document.getElementById('ctrlLightRange')?.value || 0);
  const next = cur > 0 ? 0 : (S.lastNonZeroLight > 0 ? S.lastNonZeroLight : Math.min(10, max));
  updateSliderVisual('light', next, max);
  if (S.deviceLight) S.deviceLight.frontlight = next;
  clearTimeout(S.lightTimer);
  commitDeviceLight('light', next);
}

function onWarmthInput(raw) {
  const val = Number(raw);
  const max = S.deviceLight?.maxWarmth || 24;
  updateSliderVisual('warmth', val, max);
  if (S.deviceLight) S.deviceLight.warmth = val;
  clearTimeout(S.warmthTimer);
  S.warmthTimer = setTimeout(() => commitDeviceLight('warmth', val), 180);
}

function onWarmthCommit(raw) {
  clearTimeout(S.warmthTimer);
  commitDeviceLight('warmth', Number(raw));
}

function toggleWarmthQuick() {
  const max = S.deviceLight?.maxWarmth || 24;
  const cur = Number(document.getElementById('ctrlWarmthRange')?.value || 0);
  const next = cur > 0 ? 0 : (S.lastNonZeroWarmth > 0 ? S.lastNonZeroWarmth : Math.min(10, max));
  updateSliderVisual('warmth', next, max);
  if (S.deviceLight) S.deviceLight.warmth = next;
  clearTimeout(S.warmthTimer);
  commitDeviceLight('warmth', next);
}

async function triggerKindleRefresh() {
  if (S.ctrlBusy || isLegadoLocked()) return;
  S.ctrlBusy = true;
  syncDeviceCtrlActions();
  try {
    const r = await fetch('/api/device/refresh', { method: 'POST' });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || d.ok === false) {
      toast(d.error || '全刷失败', 'err');
      return;
    }
    toast(d.message || '已触发屏幕全刷', 'ok');
  } catch {
    toast('请求全刷失败，请检查网络连接', 'err');
  } finally {
    S.ctrlBusy = false;
    syncDeviceCtrlActions();
  }
}

function confirmKindleLock() {
  document.getElementById('deviceCtrlMenu')?.classList.remove('is-open');
  openConfirm(
    '锁屏休眠',
    '将立即向 Kindle 发送锁屏休眠指令，设备进入屏保后 Wi-Fi 可能随后断开。确定锁屏吗？',
    '立即锁屏',
    false,
    async () => {
      if (S.ctrlBusy) return;
      S.ctrlBusy = true;
      syncDeviceCtrlActions();
      try {
        const r = await fetch('/api/device/lock', { method: 'POST' });
        if (r.status === 401) { showAuthGate(); return; }
        const d = await r.json().catch(() => ({}));
        if (!r.ok || d.ok === false) {
          toast(d.error || '锁屏失败', 'err');
          return;
        }
        toast(d.message || '已发送锁屏休眠指令', 'ok');
      } catch {
        toast('请求锁屏失败，请检查网络连接', 'err');
      } finally {
        S.ctrlBusy = false;
        syncDeviceCtrlActions();
      }
    }
  );
}

function getAccessUrls() {
  const ip = (S.status && S.status.ip) || location.hostname || '127.0.0.1';
  const port = (S.status && S.status.port) || location.port || 9527;
  const mdnsHost = (S.status && S.status.mdnsHost) || '';
  return {
    ipPort: `${ip}:${port}`,
    ipUrl: `http://${ip}:${port}`,
    mdnsHost,
    mdnsPort: mdnsHost ? `${mdnsHost}:${port}` : '',
    mdnsUrl: mdnsHost ? `http://${mdnsHost}:${port}` : ''
  };
}
function copyLanUrl() {
  document.getElementById('serviceMenu').classList.remove('is-open');
  copyText(getAccessUrls().ipUrl, '已复制访问地址');
}
function copyMdnsUrl() {
  const mdnsUrl = getAccessUrls().mdnsUrl;
  if (!mdnsUrl) return;
  document.getElementById('serviceMenu').classList.remove('is-open');
  copyText(mdnsUrl, '已复制固定域名');
}
function getTopbarDeviceLabel(d) {
  if (!d) return '在线';
  if (d.mode === 'daemon') return '常驻';
  const mins = Math.max(1, Math.ceil((d.idleRemainingSec || 0) / 60));
  return `${mins}m`;
}
function syncOfflineLockUI(online) {
  document.documentElement.classList.toggle('is-offline', !online);
  if (!online) {
    resetTabReads();
    document.getElementById('deviceCtrlMenu')?.classList.remove('is-open');
    syncLegadoControlUI();
  }
  syncLegadoAutoStartUI();
  renderMenuPeers();
}

/* Status Metric Cards & Battery Trend */
function openStorageFiles() {
  if (!S.online) return;
  openMgmtTab('files');
}

function openBatteryTrendModal() {
  if (S.online) batteryDetails.open();
}

const batteryDetails = (() => {
  const panel = document.getElementById('batteryTrendModal');
  const $ = (sel) => panel.querySelector(sel);
  const plot = $('#batPlot'),
    svg = $('#batGraph');
  const ranges = ['since_charge', '24h', '7d'];
  let history = null,
    live = null,
    points = [],
    current = -1,
    pressed = false;
  const gapSeconds = 9000;
  const bolt =
    '<svg viewBox="0 0 16 20" aria-hidden="true"><path fill="currentColor" d="M9.7.8 1 11h5.6l-1 8.2L15 7.7H9.1Z"/></svg>';
  const check = '<svg class="ic" viewBox="0 0 24 24"><path d="m4 12 5 5L20 6"/></svg>';
  function metric(label, num, unit = '', cl = '') {
    return (
      '<div class="measure"><span>' +
      label +
      '</span><b class="' +
      cl +
      '">' +
      num +
      (unit ? '<small>' + unit + '</small>' : '') +
      '</b></div>'
    );
  }
  function fact(icon, label, value) {
    return (
      '<div class="fact"><span class="metriclabel"><svg class="ic" viewBox="0 0 24 24">' +
      icon +
      '</svg>' +
      label +
      '</span><b>' +
      value +
      '</b></div>'
    );
  }

  const isCharging = (d) => String(d.batteryStatus).toLowerCase() === 'charging';
  const isFull = (d) => String(d.batteryStatus).toLowerCase() === 'full';
  const validLevel = (n) => Number.isFinite(n) && n >= 0 && n <= 100;
  const watts = (d) =>
    isCharging(d) && Number.isFinite(d.batteryCurrentMa) && d.batteryVoltageMv > 0
      ? ((d.batteryCurrentMa * d.batteryVoltageMv) / 1e6).toFixed(2)
      : null;
  const pad = (v) => String(v).padStart(2, '0');
  function stamp(t, format) {
    const date = new Date(t * 1000);
    const day = date.getMonth() + 1 + '/' + date.getDate();
    const time = pad(date.getHours()) + ':' + pad(date.getMinutes());
    return format === 'day'
      ? day
      : format === 'time'
        ? time
        : format === 'short'
          ? date.getDate() + '日' + pad(date.getHours()) + '时'
          : day + ' ' + time;
  }
  function duration(sec) {
    if (!(sec >= 0)) return '—';
    if (sec < 60) return '不足 1 分钟';
    const d = Math.floor(sec / 86400),
      h = Math.floor(sec / 3600) % 24,
      m = Math.floor(sec / 60) % 60;
    const unit = (n, label) => (n ? n + '<small>' + label + '</small>' : '');
    return d ? unit(d, '天') + unit(h, '小时') : unit(h, '小时') + unit(m, '分钟');
  }
  function renderSummary(d) {
    const w = watts(d);
    document.getElementById('batPower').innerHTML = w !== null ? bolt + w + ' W' : '';
    document.getElementById('mBatState').textContent = isFull(d) ? '已充满' : isCharging(d) ? '充电中' : '';
  }
  const historyTime = d => d.windowEnd + Math.floor((performance.now() - d.receivedAt) / 1000);

  // While the dialog is open, reuse status updates. Never poll history, or
  // persist the browser's observations as Kindle samples.
  function advanceSession(status) {
    const d = history;
    if (!d || !validLevel(status.batteryLevel)) return;
    const now = historyTime(d);
    const connected = isCharging(status) || isFull(status);
    if (connected !== d.currentCharging) {
      if (connected) {
        d.chargeStartAt = now;
        d.chargeStartLevel = status.batteryLevel;
        d.chargeFullAt = 0;
      } else {
        d.hasChargeRecord = true;
        d.lastChargeAt = now;
        d.lastChargeLevel = status.batteryLevel;
      }
      d.currentCharging = connected;
    }
    if (isFull(status) && !d.chargeFullAt && !isFull(live)) d.chargeFullAt = now;
  }
  function update(d, fromHistory = false) {
    renderSummary(d);
    if (!_openModals.has('batteryTrendModal')) return;
    if (!fromHistory) advanceSession(d);
    live = d;
    const active = isCharging(d),
      full = isFull(d),
      w = watts(d);
    $('.hero').dataset.mode = active || full ? 'charge' : 'use';
    $('#batLevel').innerHTML = validLevel(d.batteryLevel) ? d.batteryLevel + '<small>%</small>' : '—';
    $('.pill').innerHTML = active
      ? bolt + '充电中'
      : full
        ? check + '已充满'
        : String(d.batteryStatus).toLowerCase() === 'discharging'
          ? '使用电池'
          : '未充电';
    $('.therm').hidden = !(Number.isFinite(d.batteryTempC) && (d.batteryTempValid || d.batteryTempC !== 0));
    $('#batTemp').textContent = d.batteryTempC + ' °C';
    const ma = d.batteryCurrentMa,
      mv = d.batteryVoltageMv;
    $('#batReadings').hidden = !active;
    $('#batReadings').innerHTML = active
      ? [
          w !== null ? metric('功率', w, 'W', 'powerVal') : '',
          Number.isFinite(ma)
            ? metric('电流', Math.round(ma), 'mA')
            : metric('电流', '暂无读数', '', 'unavailable'),
          mv > 0 ? metric('电压', (mv / 1000).toFixed(2), 'V') : metric('电压', '暂无读数', '', 'unavailable'),
        ].join('')
      : '';
    stats();
  }
  function stats() {
    const d = history;
    const connected = isCharging(live) || isFull(live);
    $('.footer').hidden = !d || connected !== d.currentCharging;
    if ($('.footer').hidden) return;
    const now = historyTime(d),
      level = live.batteryLevel;
    const footer = $('#batStats'),
      context = $('#batContext');
    footer.className = connected ? 'chargeStats' : 'useStats';
    $('h3').textContent = connected ? '本次充电' : '续航统计';
    $('#batExplain').textContent = '';
    if (connected) {
      const start = d.chargeStartAt,
        initial = d.chargeStartLevel,
        full = isFull(live);
      const end = full ? d.chargeFullAt : now;
      const known = start > 0 && validLevel(initial);
      context.textContent = known ? stamp(start, 'time') + ' 开始' : '起始时间未知';
      footer.innerHTML =
        metric('起始电量', known ? initial + '<small>%</small>' : '—') +
        metric(
          '充入电量',
          known && validLevel(level) && level >= initial ? '+' + (level - initial) + '<small>%</small>' : '—',
        ) +
        metric('充电时长', known && end >= start ? duration(end - start) : '—');
      if (!full && watts(live) === null) $('#batExplain').textContent = '读数不完整，暂时无法计算功率。';
      else if (known) $('#batExplain').textContent = '起始电量与时长按采样记录估算';
      return;
    }
    // The summary always describes the discharge cycle, even when the chart range changes.
    const has = d.hasChargeRecord && d.lastChargeAt > 0 && validLevel(d.lastChargeLevel);
    const elapsed = has ? now - d.lastChargeAt : -1;
    const drop = has && validLevel(level) && level <= d.lastChargeLevel ? d.lastChargeLevel - level : null;
    const daily = elapsed >= 14400 && drop >= 2 ? (drop * 86400) / elapsed : 0;
    const days = daily > 0 ? level / daily : 0;
    context.textContent = has ? '自上次充至 ' + d.lastChargeLevel + '%' : '暂无充电记录';
    footer.innerHTML =
      fact('<circle cx="12" cy="12" r="9"/><path d="M12 6v6l4 2"/>', '已使用', duration(elapsed)) +
      fact(
        '<path d="M3 5l7 7 4-4 7 9M14 17h7v-7"/>',
        '累计耗电',
        drop === null ? '—' : drop + '<small>%</small>',
      ) +
      fact(
        '<path d="M4 20V9m8 11V4m8 16v-7"/>',
        '日均耗电',
        daily ? daily.toFixed(1) + '<small>%</small>' : '—',
      ) +
      fact(
        '<rect x="2" y="6" width="17" height="12" rx="3"/><path d="M22 10v4M6 10v4m4-4v4"/>',
        '预计可用',
        days > 0 ? '约 ' + (days >= 1 ? days.toFixed(1) + '<small>天</small>' : duration(days * 86400)) : '—',
      );
    if (!daily && has) $('#batExplain').textContent = '记录不足，暂不估算续航';
  }
  function message(text) {
    $('#batMessage').hidden = !text;
    $('#batMessage').textContent = text;
    $('.legend').hidden = plot.hidden = !!text;
  }
  const card = document.getElementById('metricBatCard');
  const buttons = Array.from(panel.querySelectorAll('#batRange button'));
  const charts = new Map();
  let pending = null;
  let selected = -1;
  let motion = null;

  function cancelRequest() {
    if (!pending) return;
    const { controller } = pending;
    finishRequest();
    controller.abort();
  }

  function finishRequest() {
    clearTimeout(pending.delay);
    clearTimeout(pending.timeout);
    pending.target.removeAttribute('aria-busy');
    pending = null;
  }

  // Keep the current frame intact until both the next range and its points are ready.
  function present(i, chart, opening) {
    const changed = i !== selected;
    selected = i;
    $('#batRange').style.setProperty('--range-index', i);
    buttons.forEach((el, k) => el.setAttribute('aria-pressed', k === i));
    motion?.cancel();
    draw(chart);
    if (!opening && changed && !navReducedMotion.matches && !document.hidden) {
      motion = $('#batChart').animate?.([
        { transform: 'scale(.985)', opacity: 0.78 },
        { transform: 'scale(1)', opacity: 1 }
      ], { duration: 180, easing: 'cubic-bezier(.22,1,.36,1)' });
    }
  }

  async function load(i, opening = false) {
    if (pending?.index === i) return;
    cancelRequest();
    // Only reuse plot data within this dialog. Live readings never roll back on a cache hit.
    const chart = charts.get(i);
    if (chart && performance.now() - chart.receivedAt < 30000 && chart.samples.length >= 2 &&
        chart.currentLevel === live?.batteryLevel && chart.currentStatus === live?.batteryStatus) {
      if (i !== selected) present(i, chart, false);
      return;
    }
    const target = opening ? card : buttons[i];
    const controller = new AbortController();
    const timeout = setTimeout(() => controller.abort(), 8000);
    const delay = setTimeout(() => target.setAttribute('aria-busy', 'true'), 150);
    const request = { index: i, target, controller, timeout, delay };
    pending = request;
    try {
      const r = await fetch('/api/battery/history?range=' + ranges[i], {
        cache: 'no-store', signal: controller.signal
      });
      if (pending !== request) return;
      if (r.status === 401) {
        showAuthGate();
        return;
      }
      if (!r.ok) throw new Error();
      const d = await r.json();
      if (pending !== request || !S.online) return;
      if (!d.ok) throw new Error();
      if (opening && (S.tab !== 3 || !card.closest('details').open || _openModals.size || document.hidden)) return;
      d.samples = (d.samples || []).filter(p => validLevel(p.pct) && Number.isFinite(p.t) && p.t >= d.windowStart && p.t <= d.windowEnd);
      d.receivedAt = performance.now();
      history = d;
      charts.set(i, d);
      // openModal schedules the entrance for the next frame. Measure and draw
      // synchronously before that frame, including after a rapid close/reopen.
      if (opening) {
        openModal('batteryTrendModal');
        $('.settings-modal-body').scrollTop = 0;
      }
      update({
        batteryLevel: d.currentLevel,
        batteryStatus: d.currentStatus,
        batteryTempC: d.currentTempC,
        batteryTempValid: d.currentTempValid,
        batteryCurrentMa: d.currentMa,
        batteryVoltageMv: d.currentVoltageMv,
      }, true);
      present(i, d, opening);
    } catch (e) {
      if (pending === request) toast('电量记录加载失败，请重试', 'warn');
    } finally {
      if (pending === request) finishRequest();
    }
  }
  function open() {
    if (pending || _openModals.has('batteryTrendModal')) return;
    load(isCharging(S.status) || isFull(S.status) ? 1 : 0, true);
  }
  function close() {
    cancelRequest();
    charts.clear();
    selected = -1;
    history = null;
    live = null;
    points = [];
    pressed = false;
  }
  buttons.forEach((el, i) => (el.onclick = () => load(i)));
  // A tap elsewhere while the initial request is pending must not open a late dialog.
  document.addEventListener('pointerdown', e => {
    if (pending?.target === card && !card.contains(e.target)) cancelRequest();
  }, true);
  document.addEventListener('keydown', e => {
    if (e.key !== 'Escape') return;
    if (pending?.target === card) cancelRequest();
    else if (Array.from(_openModals).pop() === panel.id) {
      e.stopPropagation();
      closeModal(panel.id);
    }
  }, true);
  window.addEventListener('resize', () => {
    const chart = charts.get(selected);
    if (chart) draw(chart);
  });
  function draw(chart) {
    const { samples: data, windowStart: start, windowEnd: end } = chart;
    points = [];
    if (!Array.isArray(data) || data.length < 2 || !(end > start)) {
      message('电量记录不足，稍后再来看看');
      return;
    }
    message('');
    current = -1;
    $('#batBubble').hidden = true;
    const span = end - start;
    const runs = [];
    for (let i = 1; i < data.length; i++) {
      const a = data[i - 1],
        b = data[i];
      if (b.t - a.t > gapSeconds || (!a.reading && !b.reading)) continue;
      const prev = runs[runs.length - 1];
      if (prev && prev[1] === a.t) prev[1] = b.t;
      else runs.push([a.t, b.t]);
    }
    const W = plot.clientWidth;
    if (!W) return;
    const H = window.innerHeight < 660 ? 154 : 184,
      L = 35,
      R = W - 8,
      T = 13,
      B = H - 43;
    const low = Math.min(...data.map((p) => p.pct)),
      high = Math.max(...data.map((p) => p.pct));
    const step = [2, 3, 4, 5, 10, 15, 20, 25].find((s) => s * 4 >= high - low + 2) || 25;
    const top = Math.max(
        4 * step,
        Math.min(
          100,
          Math.max(high, Math.min(low + 4 * step, Math.round(((high + low) / 2 + 2 * step) / step) * step)),
        ),
      ),
      bottom = top - 4 * step;
    const X = (t) => L + ((R - L) * (t - start)) / span,
      Y = (v) => T + ((top - v) * (B - T)) / (top - bottom);
    points = data.map((p) => ({
      t: p.t,
      v: p.pct,
      charge: !!p.charging,
      read: !!p.reading,
      full: p.full,
      x: X(p.t),
      y: Y(p.pct),
    }));
    svg.setAttribute('viewBox', '0 0 ' + W + ' ' + H);
    svg.setAttribute('height', H);
    const gradient = color => `<linearGradient id="bat${color}" x1="0" y1="0" x2="0" y2="1">
      <stop stop-color="var(--${color})" stop-opacity=".20"/>
      <stop offset="1" stop-color="var(--${color})" stop-opacity=".015"/>
    </linearGradient>`;
    let out = `<defs>${gradient('line')}${gradient('electric')}</defs>`;
    const line = (x, y, x2, y2, color, width, extra = '') =>
      `<line x1="${x}" y1="${y}" x2="${x2}" y2="${y2}" stroke="${color}" stroke-width="${width}" ${extra}/>`;
    const label = (x, y, value, anchor) =>
      `<text x="${x}" y="${y}" fill="var(--muted)" font-size="10.5" text-anchor="${anchor}">${value}</text>`;
    for (let i = 0; i <= 4; i++) {
      const v = top - i * step,
        y = Y(v);
      out +=
        line(L, y, R, y, 'var(--bgline)', 1, i === 4 ? '' : 'stroke-dasharray="3 3"') +
        label(L - 7, y + 3.5, v + '%', 'end');
    }
    const count = span < 240 ? 2 : W < 295 || (span > 86400 && span < 345600) ? 4 : 5;
    for (let i = 0; i < count; i++) {
      const t = start + (span * i) / (count - 1);
      const fmt = span >= 86400 * Math.max(2, count - 1) ? 'day' : span > 86400 ? 'short' : 'time';
      const txt = i === count - 1 ? '现在' : stamp(t, fmt);
      out += label(X(t), H - 4, txt, i === 0 ? 'start' : i === count - 1 ? 'end' : 'middle');
    }
    let segs = [],
      hasGap = false,
      hasCharge = false;
    for (let i = 1; i < points.length; i++) {
      const p = points[i - 1],
        q = points[i],
        gap = q.t - p.t > gapSeconds,
        c = gap ? 'gap' : q.charge && (p.charge || q.v > p.v) ? 'electric' : 'line';
      hasGap = hasGap || gap;
      hasCharge = hasCharge || c === 'electric';
      if (gap || !segs.length || segs[segs.length - 1].c !== c) segs.push({ c, pts: [p] });
      segs[segs.length - 1].pts.push(q);
    }
    for (const { c, pts } of segs) {
      const a = pts[0],
        b = pts[pts.length - 1];
      if (c === 'gap') {
        out += line(a.x, a.y, b.x, b.y, 'var(--muted)', 1.5, 'stroke-dasharray="3 4"');
        continue;
      }
      const clean = pts.filter(
        (p, i) => !i || i === pts.length - 1 || pts[i - 1].v !== p.v || pts[i + 1].v !== p.v,
      );
      const d = 'M' + clean.map((p) => p.x.toFixed(2) + ' ' + p.y.toFixed(2)).join(' L');
      out += `<path d="${d} L${b.x} ${B} H${a.x}Z" fill="url(#bat${c})"/>
        <path d="${d}" stroke="var(--${c})" fill="none" stroke-linejoin="round" stroke-linecap="round" stroke-width="2.25"/>`;
    }
    out += line(L, B + 11, R, B + 11, 'var(--bgline)', 3, 'stroke-linecap="round"');
    for (const [a, b] of runs)
      out += line(X(a), B + 11, X(b), B + 11, 'var(--gold)', 4, 'stroke-linecap="round"');
    const last = points[points.length - 1],
      endColor = last.charge ? 'var(--electric)' : 'var(--line)';
    svg.innerHTML = out + `
      <circle cx="${last.x}" cy="${last.y}" r="7" opacity=".16" fill="${endColor}"/>
      <circle cx="${last.x}" cy="${last.y}" r="4.5" stroke="var(--card)" stroke-width="1.6" fill="${endColor}"/>
      <g id="batMarker" visibility="hidden">
        <line y1="${T}" y2="${B + 14}" stroke="var(--text2)" stroke-dasharray="3 3" opacity=".65"/>
        <circle r="5" stroke="var(--card)" stroke-width="2"/>
      </g>`;
    const key = (name, color) =>
      `<span class="key"><i ${color ? 'style="background:var(--' + color + ')"' : 'class="missing"'}></i>${name}</span>`;
    $('.legend').innerHTML =
      key('电量', 'line') +
      (hasCharge ? key('充电', 'electric') : '') +
      (runs.length ? key('阅读', 'gold') : '') +
      (hasGap ? key('无记录') : '');
    plot.setAttribute('aria-valuemin', '0');
    plot.setAttribute('aria-valuemax', points.length - 1);
    reset();
  }

  function reset() {
    if (!points.length) return;
    current = -1;
    $('#batBubble').hidden = true;
    $('#batMarker')?.setAttribute('visibility', 'hidden');
    plot.setAttribute('aria-valuenow', points.length - 1);
    plot.setAttribute(
      'aria-valuetext',
      stamp(points[points.length - 1].t) + ' ' + points[points.length - 1].v + '%',
    );
  }
  function show(i) {
    const p = points[i];
    if (!p) return;
    current = i;
    const mark = $('#batMarker'),
      bubble = $('#batBubble');
    mark.setAttribute('visibility', 'visible');
    mark.setAttribute('transform', 'translate(' + p.x + ' 0)');
    mark.lastElementChild.removeAttribute('visibility');
    mark.lastElementChild.setAttribute('cy', p.y);
    mark.lastElementChild.setAttribute('fill', p.charge ? 'var(--electric)' : 'var(--line)');
    const state = (p.charge ? (p.full ? ' · 已充满' : ' · 充电') : '') + (p.read ? ' · 阅读' : '');
    bubble.innerHTML = stamp(p.t) + '<b>' + p.v + '%' + state + '</b>';
    bubble.hidden = false;
    bubble.style.left =
      Math.max(0, Math.min(plot.clientWidth - bubble.offsetWidth, p.x - bubble.offsetWidth / 2)) + 'px';
    bubble.style.top = (p.y < 48 ? p.y + 12 : p.y - 42) + 'px';
    plot.setAttribute('aria-valuenow', i);
    plot.setAttribute('aria-valuetext', bubble.textContent);
  }
  function pick(e) {
    if (!points.length) return;
    const x = e.clientX - plot.getBoundingClientRect().left;
    let i = points.findIndex((p) => p.x >= x);
    if (i < 0) i = points.length - 1;
    if (i > 0 && points[i].t - points[i - 1].t > gapSeconds && x - points[i - 1].x > 2 && points[i].x - x > 2) {
      const a = points[i - 1],
        b = points[i],
        t = a.t + ((b.t - a.t) * (x - a.x)) / (b.x - a.x);
      const bubble = $('#batBubble'),
        mark = $('#batMarker');
      mark.setAttribute('visibility', 'visible');
      mark.setAttribute('transform', 'translate(' + x + ' 0)');
      mark.lastElementChild.setAttribute('visibility', 'hidden');
      bubble.hidden = false;
      bubble.innerHTML = stamp(t) + '<b>无记录</b>';
      bubble.style.left =
        Math.max(0, Math.min(plot.clientWidth - bubble.offsetWidth, x - bubble.offsetWidth / 2)) + 'px';
      bubble.style.top = '4px';
      current = i;
      plot.setAttribute('aria-valuenow', i);
      plot.setAttribute('aria-valuetext', bubble.textContent);
      return;
    }
    if (i > 0 && x - points[i - 1].x < points[i].x - x) i--;
    show(i);
  }
  plot.onpointerdown = (e) => {
    pressed = true;
    try { plot.setPointerCapture(e.pointerId); } catch {}
    pick(e);
  };
  plot.onpointermove = (e) => {
    if (pressed || e.pointerType === 'mouse') pick(e);
  };
  plot.onpointerup = () => (pressed = false);
  plot.onpointercancel = () => {
    pressed = false;
    reset();
  };
  plot.onpointerleave = (e) => {
    if (!pressed && e.pointerType === 'mouse') reset();
  };
  plot.onkeydown = (e) => {
    if (['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(e.key)) {
      e.preventDefault();
      const last = points.length - 1,
        index = current === -1 ? last : current;
      show(
        e.key === 'End'
          ? last
          : e.key === 'Home'
            ? 0
            : Math.max(0, Math.min(last, index + (e.key === 'ArrowLeft' ? -1 : 1))),
      );
    }
  };
  panel.addEventListener('pointerdown', (e) => {
    if (!plot.contains(e.target)) reset();
  });

  return { open, close, update };
})();

function syncLegadoAutoStartUI() {
  const item = document.getElementById('legadoAutoStartItem');
  const badge = document.getElementById('legadoAutoStartBadge');
  if (!item || !badge) return;
  if (!S.legadoAutoStartLoaded) {
    badge.textContent = '-';
    badge.className = 'chip sm';
  } else if (!S.legadoAutoStartInstalled) {
    badge.textContent = '未安装';
    badge.className = 'chip sm';
  } else {
    const on = !!S.legadoAutoStartEnabled;
    badge.textContent = S.legadoStartPending ? '维护中' : S.legadoHookMissing ? '待恢复' : on ? '已开' : '已关';
    badge.className = on ? 'chip sm ok' : 'chip sm';
  }
  const locked = isLegadoLocked();
  item.disabled = !S.online || (S.legadoAutoStartLoaded && !S.legadoAutoStartInstalled);
  item.style.opacity = locked ? '0.55' : '';
  item.title = locked
    ? '开源阅读运行中，请先退出后再调整'
    : '打开开源阅读时静默启动，非操作状态退出后 2 分钟自动关闭';
  if (typeof syncBtMapperKeepAliveUI === 'function') syncBtMapperKeepAliveUI();
}

async function loadLegadoAutoStart() {
  const item = document.getElementById('legadoAutoStartItem');
  if (!item) return;
  try {
    const r = await fetch('/api/legado/autostart', { cache: 'no-store' });
    if (!r.ok) return;
    const d = await r.json().catch(() => ({}));
    if (d.ok) {
      S.legadoAutoStartLoaded = true;
      S.legadoAutoStartEnabled = !!d.enabled;
      S.legadoAutoStartInstalled = !!d.installed;
      S.legadoHookMissing = !!d.enabled && d.hookActive === false;
      S.legadoStartPending = !!d.pending;
      syncLegadoAutoStartUI();
    }
  } catch {}
}

async function toggleLegadoAutoStart(repair = false) {
  document.getElementById('serviceMenu')?.classList.remove('is-open');
  if (!S.online) return;
  if (isLegadoLocked()) {
    toast('开源阅读运行中，请先退出后再调整随阅读启停', 'warn');
    return;
  }
  if (S.legadoAutoStartLoaded && !S.legadoAutoStartInstalled) {
    toast('未检测到开源阅读安装目录', 'warn');
    return;
  }
  if (S.legadoStartPending) return toast('请先完成原生升级或恢复','warn');
  if (S.legadoHookMissing && !repair) {
    openConfirm('恢复随阅读启停', '设置已开启，但启动脚本缺少入口。确定补回吗？', '恢复', false,
      () => toggleLegadoAutoStart(true));
    return;
  }
  const prev = !!S.legadoAutoStartEnabled;
  const next = repair || !prev;
  S.legadoAutoStartEnabled = next;
  syncLegadoAutoStartUI();
  try {
    const r = await fetch('/api/legado/autostart', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ enabled: next }),
    });
    if (r.status === 401) {
      S.legadoAutoStartEnabled = prev;
      syncLegadoAutoStartUI();
      showAuthGate();
      return;
    }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok) throw new Error(d.error || '设置失败');
    S.legadoAutoStartLoaded = true;
    S.legadoAutoStartEnabled = !!d.enabled;
    S.legadoAutoStartInstalled = !!d.installed;
      S.legadoHookMissing = !!d.enabled && d.hookActive === false;
      S.legadoStartPending = !!d.pending;
    syncLegadoAutoStartUI();
    toast(S.legadoAutoStartEnabled
      ? (S.status?.mode === 'daemon' ? '已开启随阅读启停（当前为常驻模式）' : '已开启随阅读启停：退出阅读后 2 分钟无操作自动关闭')
      : '已关闭随阅读启停', 'ok');
  } catch (e) {
    S.legadoAutoStartEnabled = prev;
    syncLegadoAutoStartUI();
    toast(e.message || '设置失败', 'err');
  }
}
function getMenuCurrentDeviceName(d) {
  if (!d) return 'Kindle';
  if (d.deviceAlias) return d.deviceAlias.trim();
  const dn = (d.deviceName || '').trim();
  if (dn && dn.toLowerCase() !== 'kindle') return dn;
  const code = [d.modelCode, d.serialTail].filter(Boolean).join(' · ');
  return code || d.model || dn || 'Kindle';
}

/* Auth Gate & Security Settings */
function showAuthGate(deviceName) {
  cancelPendingMedal();
  resetTabReads();
  S.shelfPendingInspect = '';
  exitShelfBookcase();
  S.authenticated = false;
  stopPolling();
  const gate = document.getElementById('authGate');
  const sub = document.getElementById('authGateSub');
  const errEl = document.getElementById('authGateErr');
  if (sub) {
    sub.textContent = deviceName
      ? `请输入「${deviceName}」屏幕二维码上的 4 位数字验证码`
      : '请输入 Kindle 屏幕二维码上的 4 位数字验证码';
  }
  if (errEl) errEl.textContent = '';
  clearPinInputs();
  gate.classList.add('is-open');
  setTimeout(() => document.querySelector('#pinBoxes .pin-digit')?.focus(), 50);
}
function hideAuthGate() {
  S.authenticated = true;
  document.getElementById('authGate')?.classList.remove('is-open');
}
function getPinDigitsBy(containerId) {
  return Array.from(document.querySelectorAll(`#${containerId} .pin-digit`));
}
function getPinValueBy(containerId) {
  return getPinDigitsBy(containerId).map(el => el.value).join('');
}
function clearPinInputsBy(containerId) {
  getPinDigitsBy(containerId).forEach(el => { el.value = ''; });
}
function shakePinBoxesBy(containerId) {
  const boxes = document.getElementById(containerId);
  if (!boxes) return;
  boxes.classList.remove('is-shake');
  void boxes.offsetWidth;
  boxes.classList.add('is-shake');
}
function bindPinBoxGroup(containerId, errElId, onSubmit) {
  const inputs = getPinDigitsBy(containerId);
  const clearErr = () => {
    const errEl = document.getElementById(errElId);
    if (errEl) errEl.textContent = '';
  };
  inputs.forEach((inp, idx) => {
    inp.addEventListener('input', () => {
      const digits = inp.value.replace(/\D/g, '');
      clearErr();
      if (!digits) { inp.value = ''; return; }
      if (digits.length > 1) {
        for (let k = 0; k < digits.length && idx + k < inputs.length; k++) {
          inputs[idx + k].value = digits[k];
        }
        const nextIdx = Math.min(inputs.length - 1, idx + digits.length);
        inputs[nextIdx].focus();
      } else {
        inp.value = digits;
        if (idx < inputs.length - 1) inputs[idx + 1].focus();
      }
      if (getPinValueBy(containerId).length === 4) onSubmit();
    });
    inp.addEventListener('keydown', (e) => {
      if (e.key === 'Backspace' && !inp.value && idx > 0) {
        inputs[idx - 1].value = '';
        inputs[idx - 1].focus();
      } else if (e.key === 'Enter') {
        onSubmit();
      }
    });
    inp.addEventListener('paste', (e) => {
      const txt = (e.clipboardData?.getData('text') || '').replace(/\D/g, '');
      if (!txt) return;
      e.preventDefault();
      clearErr();
      for (let k = 0; k < inputs.length; k++) {
        inputs[k].value = txt[k] || '';
      }
      const focusIdx = Math.min(inputs.length - 1, Math.max(0, txt.length - 1));
      inputs[focusIdx].focus();
      if (getPinValueBy(containerId).length === 4) onSubmit();
    });
  });
}
function getPinDigits() {
  return getPinDigitsBy('pinBoxes');
}
function getPinValue() {
  return getPinValueBy('pinBoxes');
}
function clearPinInputs() {
  clearPinInputsBy('pinBoxes');
}
function initPinInputs() {
  bindPinBoxGroup('pinBoxes', 'authGateErr', submitPinAuth);
  bindPinBoxGroup('pairPinBoxes', 'pairPinErr', submitPairPeer);
}
async function submitPinAuth() {
  const pin = getPinValue();
  const errEl = document.getElementById('authGateErr');
  const boxes = document.getElementById('pinBoxes');
  const btn = document.getElementById('authSubmitBtn');
  if (!/^\d{4}$/.test(pin)) {
    errEl.textContent = '请输入完整的 4 位数字验证码';
    boxes.classList.remove('is-shake'); void boxes.offsetWidth; boxes.classList.add('is-shake');
    return;
  }
  btn.disabled = true;
  btn.textContent = '验证中…';
  const ctrl = typeof AbortController === 'function' ? new AbortController() : null;
  const abortTimer = ctrl ? setTimeout(() => ctrl.abort(), 10000) : null;
  try {
    const trustDevice = !!document.getElementById('authTrustCheck')?.checked;
    const meta = getCompanionClientMeta();
    const payload = { pin, trustDevice };
    if (meta.clientName) payload.clientName = meta.clientName;
    if (meta.clientKey) payload.clientKey = meta.clientKey;
    const r = await fetch('/api/auth/verify', {
      method: 'POST',
      headers: Object.assign({ 'Content-Type': 'application/json' }, getCompanionMetaHeaders()),
      body: JSON.stringify(payload),
      signal: ctrl ? ctrl.signal : undefined
    });
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok) {
      errEl.textContent = d.error || '验证码错误';
      boxes.classList.remove('is-shake'); void boxes.offsetWidth; boxes.classList.add('is-shake');
      if (r.status !== 429) {
        clearPinInputs();
        getPinDigits()[0]?.focus();
      }
      return;
    }
    notifyCompanionClientTokenBound(d.clientToken);
    hideAuthGate();
    if (!hydrateUiSnapshot()) renderShelfPlaceholders();
    applyInitialTab();
    await refreshStatus();
    startPolling();
    if (S.tab === 3) {
      loadSecuritySettings(); loadSyncPanel(); loadWebdavConfig(); loadFonts();
      if (typeof loadNativeDict === 'function' && isLegadoVersion070Plus()) loadNativeDict(false);
      if (isLegadoVersion070Plus()) loadLegadoStorage();
    }
  } catch (e) {
    errEl.textContent = (e && e.name === 'AbortError')
      ? '验证超时，请确认 Kindle 未休眠且在同一局域网后重试'
      : '无法连接 Kindle，请确认在同一局域网';
  } finally {
    if (abortTimer) clearTimeout(abortTimer);
    btn.disabled = false;
    btn.textContent = '进入 LegadoBox';
  }
}
async function logoutPinSession() {
  await fetch('/api/auth/logout', { method: 'POST' }).catch(() => {});
  clearUiSnapshot();
  S.securityPin = '';
  showAuthGate(S.status?.model || S.status?.deviceName || '');
}
function renderSecurityCard() {
  const sw = document.getElementById('secPinSwitch');
  const panel = document.getElementById('secPinPanel');
  const valEl = document.getElementById('secPinValue');
  if (!sw || !panel || !valEl) return;
  sw.classList.toggle('is-on', !!S.requirePin);
  sw.setAttribute('aria-checked', S.requirePin ? 'true' : 'false');
  panel.classList.toggle('is-open', !!S.requirePin);
  valEl.textContent = S.securityPin || '----';
  renderTrustedClients();
}
function fmtClientTime(unixSec) {
  if (!unixSec) return '刚刚';
  const d = new Date(unixSec * 1000);
  const diffMin = Math.max(0, Math.floor((Date.now() - d.getTime()) / 60000));
  if (diffMin < 2) return '刚刚活跃';
  if (diffMin < 60) return `${diffMin} 分钟前`;
  if (diffMin < 24 * 60) return `${Math.floor(diffMin / 60)} 小时前`;
  const m = String(d.getMonth() + 1).padStart(2, '0');
  const day = String(d.getDate()).padStart(2, '0');
  return `${m}-${day}`;
}
function renderTrustedClients() {
  const wrap = document.getElementById('secClientsWrap');
  const list = document.getElementById('secClientsList');
  const title = document.getElementById('secClientsTitle');
  const allBtn = document.getElementById('secClientsRevokeAllBtn');
  if (!wrap || !list) return;
  const clients = Array.isArray(S.trustedClients) ? S.trustedClients : [];
  if (!S.requirePin || clients.length === 0) {
    wrap.style.display = 'none';
    list.innerHTML = '';
    return;
  }
  wrap.style.display = 'block';
  if (title) title.textContent = `已信任设备 (${clients.length})`;
  if (allBtn) allBtn.style.display = clients.length > 1 ? 'inline-flex' : 'none';
  list.innerHTML = clients.map(c => {
    const idAttr = esc(c.id);
    return `<div class="sec-client-row">
      <div class="sec-client-info">
        <div class="sec-client-name">
          <span>${esc(c.name || '已绑定设备')}</span>
          ${c.current ? '<span class="chip sm ok">本机</span>' : ''}
        </div>
        <div class="sec-client-meta">${esc(fmtClientTime(c.lastSeenUnix || c.createdUnix))}</div>
      </div>
      <button class="btn btn-soft btn-xs" type="button" onclick="revokeTrustedClient('${idAttr}')">移除</button>
    </div>`;
  }).join('');
}
async function loadSecuritySettings() {
  try {
    const r = await fetch('/api/settings/security', { cache: 'no-store', headers: getCompanionMetaHeaders() });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json();
    if (r.ok && d.ok) {
      S.requirePin = !!d.requirePin;
      S.securityPin = d.pin || '';
      S.trustedClients = Array.isArray(d.trustedClients) ? d.trustedClients : [];
      renderSecurityCard();
      saveUiSnapshotPatch('requirePin', !!S.requirePin);
      saveUiSnapshotPatch('security', { requirePin: !!S.requirePin, trustedClients: S.trustedClients });
      return true;
    }
  } catch {}
}
async function revokeTrustedClient(id) {
  if (!id || S.isBusy) return;
  S.isBusy = true;
  try {
    const r = await fetch('/api/settings/security/clients?id=' + encodeURIComponent(id), { method: 'DELETE' });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json();
    if (!r.ok || !d.ok) throw new Error(d.error || '移除失败');
    S.trustedClients = Array.isArray(d.trustedClients) ? d.trustedClients : [];
    renderTrustedClients();
    saveUiSnapshotPatch('security', { requirePin: !!S.requirePin, trustedClients: S.trustedClients });
    toast('已移除设备信任', 'ok');
  } catch (e) {
    toast(e.message, 'err');
  } finally {
    S.isBusy = false;
  }
}
function revokeAllTrustedClients() {
  openConfirm('移除全部已信任设备', '移除后所有已绑定手机和浏览器下次需重新验证，确定继续吗？', '全部移除', true, async () => {
    try {
      const r = await fetch('/api/settings/security/clients?all=1', { method: 'DELETE' });
      if (r.status === 401) { showAuthGate(); return; }
      const d = await r.json();
      if (!r.ok || !d.ok) throw new Error(d.error || '移除失败');
      S.trustedClients = [];
      renderTrustedClients();
      toast('已移除全部已信任设备', 'ok');
    } catch (e) {
      toast(e.message, 'err');
    }
  });
}
async function togglePinSetting() {
  if (S.isBusy) return;
  const next = !S.requirePin;
  S.isBusy = true;
  try {
    const r = await fetch('/api/settings/security', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ requirePin: next })
    });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json();
    if (!r.ok || !d.ok) throw new Error(d.error || '设置失败');
    S.requirePin = !!d.requirePin;
    S.securityPin = d.pin || '';
    S.trustedClients = Array.isArray(d.trustedClients) ? d.trustedClients : S.trustedClients;
    renderSecurityCard();
    saveUiSnapshotPatch('requirePin', !!S.requirePin);
    saveUiSnapshotPatch('security', { requirePin: !!S.requirePin, trustedClients: S.trustedClients });
    toast(S.requirePin ? `已开启验证码保护（${S.securityPin}）` : '已关闭验证码保护', 'ok');
    refreshStatus();
  } catch (e) {
    toast(e.message, 'err');
  } finally {
    S.isBusy = false;
  }
}
async function rotateSecurityPin() {
  if (S.isBusy || !S.requirePin) return;
  S.isBusy = true;
  const btn = document.getElementById('secRotateBtn');
  if (btn) btn.disabled = true;
  try {
    const r = await fetch('/api/settings/security', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ requirePin: true, rotatePin: true })
    });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json();
    if (!r.ok || !d.ok) throw new Error(d.error || '刷新失败');
    S.requirePin = !!d.requirePin;
    S.securityPin = d.pin || '';
    S.trustedClients = Array.isArray(d.trustedClients) ? d.trustedClients : S.trustedClients;
    renderSecurityCard();
    saveUiSnapshotPatch('requirePin', !!S.requirePin);
    saveUiSnapshotPatch('security', { requirePin: !!S.requirePin, trustedClients: S.trustedClients });
    toast('已生成新验证码：' + S.securityPin, 'ok');
  } catch (e) {
    toast(e.message, 'err');
  } finally {
    S.isBusy = false;
    if (btn) btn.disabled = false;
  }
}

/* Status Telemetry */
let _statusReqInFlight = null;
let _statusFastRetryTimer = null;
function clearStatusFastRetry() {
  if (_statusFastRetryTimer) {
    clearTimeout(_statusFastRetryTimer);
    _statusFastRetryTimer = null;
  }
}
let _statusEverOk = false;
// Only trust the live page's device, never a snapshot cached for this IP.
let _pageDeviceId = '';
window.onCompanionConnection = function(online) {
  if (online) {
    refreshStatus(2000);
    startPolling();
  } else if (!S.restarting) {
    S.statusFailStreak = 2;
    markStatusOffline();
  }
};
function markStatusOffline() {
  if (_openModals.has('batteryTrendModal')) closeModal('batteryTrendModal');
  S.online = false;
  syncOfflineLockUI(false);
  document.getElementById('connDot').classList.remove('warn');
  document.getElementById('connDot').classList.add('offline');
  document.getElementById('connText').textContent = '离线';
}
function connLog(msg) {
  try { console.info('[LBConn] t=' + Math.round(performance.now()) + 'ms ' + msg); } catch (_) {}
}
connLog('page boot');
async function probeHealthAlive(timeoutMs = 2500) {
  const ctrl = typeof AbortController === 'function' ? new AbortController() : null;
  const timer = ctrl ? setTimeout(() => ctrl.abort(), timeoutMs) : null;
  try {
    const r = await fetch('/api/health', {
      cache: 'no-store',
      signal: ctrl ? ctrl.signal : undefined
    });
    if (!r.ok) return false;
    const d = await r.json();
    if (!d?.ok) return false;
    if (!_pageDeviceId) return true;
    if (d.deviceId) return d.deviceId === _pageDeviceId;
    return !!d.bootId && d.bootId === S.status?.bootId;
  } catch {
    return false;
  } finally {
    if (timer) clearTimeout(timer);
  }
}

function refreshStatus(timeoutMs = 8000) {
  if (S.restarting) return Promise.resolve();
  if (_statusReqInFlight) return _statusReqInFlight;
  clearStatusFastRetry();
  _statusReqInFlight = (async () => {
    let effTimeout = S.isBusy ? Math.max(timeoutMs, 12000) : timeoutMs;
    if (!_statusEverOk) effTimeout = Math.max(effTimeout, 10000);
    const _t0 = Date.now();
    const ctrl = typeof AbortController === 'function' ? new AbortController() : null;
    const abortTimer = ctrl ? setTimeout(() => ctrl.abort(), effTimeout) : null;
    try {
      const r = await fetch('/api/status?passive=1', {
        cache: 'no-store',
        signal: ctrl ? ctrl.signal : undefined
      });
      if (r.status === 401) {
        showAuthGate(S.status?.model || S.status?.deviceName || '');
        return;
      }
      if (!r.ok) throw new Error('status error');
      const d = await r.json();
      if (!d?.ok) throw new Error('invalid status');
      if (S.restarting) return;
      if (_pageDeviceId && d.deviceId !== _pageDeviceId) {
        markStatusOffline();
        return;
      }
      if (d.deviceId) _pageDeviceId = d.deviceId;
      _statusEverOk = true;
      applyStatusData(d, false);
      saveUiSnapshotPatch('requirePin', !!d.requirePin);
      saveUiSnapshotPatch('status', compactStatusForSnap(d));
      return d;
    } catch (_e) {
      connLog(`status FAIL err=${_e && (_e.name || _e.message)} took=${Date.now() - _t0}ms timeout=${effTimeout} online=${S.online} everOk=${_statusEverOk} streak=${S.statusFailStreak || 0} restarting=${!!S.restarting} busy=${!!S.isBusy}`);
      if (S.restarting) return;
      if (S.isBusy && S.online) {
        return;
      }
      if (_e && _e.name === 'AbortError' && await probeHealthAlive(2500)) {
        connLog('status timeout but /api/health ok; stay online');
        S.statusFailStreak = 0;
        return;
      }
      S.statusFailStreak = (S.statusFailStreak || 0) + 1;
      // Freshly loaded page (e.g. right after update reload): be lenient while the service warms up.
      const inGrace = S.online || !_statusEverOk;
      const graceLimit = _statusEverOk ? 2 : 3;
      if (inGrace && S.statusFailStreak < graceLimit) {
        if (!document.hidden && !_statusFastRetryTimer) {
          _statusFastRetryTimer = setTimeout(() => {
            _statusFastRetryTimer = null;
            if (!document.hidden && (S.online || !_statusEverOk) && S.statusFailStreak > 0) {
              refreshStatus(8000);
            }
          }, 800);
        }
        return;
      }
      markStatusOffline();
      connLog('-> OFFLINE (web refreshStatus)');
    } finally {
      if (abortTimer) clearTimeout(abortTimer);
      _statusReqInFlight = null;
    }
  })();
  return _statusReqInFlight;
}

function applyStatusData(d, isSnapshot) {
  if (!d) return;
  connLog(`applyStatus snapshot=${!!isSnapshot} wasOnline=${S.online}`);
  if (!isSnapshot) {
    const wasOffline = !S.online;
    if (S.status) {
      if (S.status.shelfCount !== d.shelfCount || S.status.finishedCount !== d.finishedCount ||
          S.status.recentBook?.id !== d.recentBook?.id) shelfData.until = 0;
      if (S.status.totalAnnotationsCount !== d.totalAnnotationsCount) {
        S.notesHub = null;
        shelfData.until = 0;
      }
      if (S.status.inboxBooksCount !== d.inboxBooksCount) inboxData.until = 0;
    }
    S.statusFailStreak = 0;
    S.online = true;
    syncOfflineLockUI(true);
    document.getElementById('offlineBanner')?.classList.remove('is-open');
    // A pull owns its tab requests and waits for them, even on reconnection.
    if (wasOffline && !S.pullRefreshing) {
      toast('已重新连接 Kindle', 'ok');
      const now = Date.now();
      if (now - (S._lastReconnectReloadAt || 0) > 15000) {
        S._lastReconnectReloadAt = now;
        if (S.tab === 3) {
          const curMgmt = typeof normalizeMgmtTab === 'function' ? normalizeMgmtTab(S.mgmtTab) : (S.mgmtTab || 'wallpaper');
          if (curMgmt === 'wallpaper') loadWallpapers();
          else if (curMgmt === 'files' && typeof loadFilesDir === 'function') loadFilesDir(S.filesPath || '', false);
          else loadTabData(3);
        } else {
          loadTabData(S.tab);
        }
      }
    }
  }
  S.status = d;
  if (typeof d.requirePin === 'boolean') S.requirePin = d.requirePin;

    const dot = document.getElementById('connDot');
    dot.classList.remove('offline', 'warn');
    const connBtn = document.getElementById('connBtn');
    const devLabel = getTopbarDeviceLabel(d);
    document.getElementById('connText').textContent = devLabel;
    if (connBtn) {
      const modeTip = d.mode === 'daemon' ? '常驻在线' : `约 ${Math.max(1, Math.ceil((d.idleRemainingSec || 0) / 60))} 分钟后休眠`;
      connBtn.title = `${d.deviceAlias || d.model || d.deviceName || 'Kindle'} · ${modeTip}`;
    }

    // On-demand banners
    const runningAlert = document.getElementById('runningAlert');
    if (runningAlert) runningAlert.style.display = d.legadoRunning ? 'flex' : 'none';
    const inboxCnt = d.inboxBooksCount || 0;
    const inboxAlert = document.getElementById('inboxAlert');
    if (inboxCnt > 0) {
      inboxAlert.style.display = 'flex';
      document.getElementById('inboxAlertText').textContent = `待导入书箱有 ${inboxCnt} 本电子书尚未入书架`;
    } else {
      inboxAlert.style.display = 'none';
    }

    // Device overview
    const modelBase = d.model || d.deviceName || 'Kindle';
    const alias = (d.deviceAlias || '').trim();
    document.getElementById('devModel').textContent = alias || modelBase;
    const codeEl = document.getElementById('chipCode');
    if (codeEl) codeEl.style.display = 'none';
    const chipFwEl = document.getElementById('chipFw');
    if (chipFwEl) chipFwEl.textContent = d.firmware || 'KindleOS';
    const legadoVerText = d.legadoVersion ? ('v' + d.legadoVersion.replace(/^v/i, '')) : '未安装';
    const chipLegEl = document.getElementById('chipLegado');
    if (chipLegEl) chipLegEl.textContent = '开源阅读 ' + legadoVerText + (d.legadoRunning ? ' · 运行中' : '');
    document.getElementById('chipUptime').textContent = '已运行 ' + fmtUptime(d.uptimeSec);

    // Management tab versions
    if (d.version) renderSettingsVersion('selfCurVer', d.version);
    renderSettingsVersion('upCurVer', d.legadoVersion);
    syncLegadoMissingNotice(d);
    if (typeof renderLegadoRemoteUI === 'function') renderLegadoRemoteUI();
    const frs = document.getElementById('fontsRowSummary');
    if (frs && typeof d.customFontsCount === 'number' && !S.fonts.length) {
      frs.textContent = d.customFontsCount > 0 ? (d.customFontsCount + ' 套') : '暂无';
    }

    renderMenuPeers();

    const bat = d.batteryLevel;
    const hasBattery = Number.isFinite(bat) && bat >= 0;
    const charging = d.batteryStatus === 'Charging';
    document.getElementById('topBattery').textContent = hasBattery ? bat + '%' : '';
    document.getElementById('mBat').textContent = hasBattery ? bat + '%' : '-';
    batteryDetails.update(d);
    const barBat = document.getElementById('barBat');
    barBat.style.width = (hasBattery ? Math.min(100, bat) : 0) + '%';
    if (!hasBattery || charging || bat > 25) barBat.style.background = '';
    else barBat.style.background = bat <= 15 ? 'var(--err)' : 'var(--warn)';

    const hasDisk = d.totalBytes > 0 && Number.isFinite(d.freeBytes) && d.freeBytes >= 0;
    const freeText = hasDisk ? fmtBytes(d.freeBytes) : '-';
    document.getElementById('mFree').textContent = freeText;
    document.getElementById('summaryStorage').textContent = freeText;
    document.getElementById('mDiskUsed').textContent = hasDisk
      ? `已用 ${fmtBytes(d.totalBytes - d.freeBytes)} / ${fmtBytes(d.totalBytes)}` : '-';
    document.getElementById('barDisk').style.width = (hasDisk ? Math.min(100, d.freeBytes * 100 / d.totalBytes) : 0) + '%';

    const hasMemory = d.memTotalBytes > 0 && Number.isFinite(d.memAvailBytes) && d.memAvailBytes >= 0;
    const memUsed = Math.max(0, d.memTotalBytes - d.memAvailBytes);
    const memorySize = bytes => fmtBytes(bytes).replace('.0 ', ' ');
    document.getElementById('mMem').textContent = hasMemory ? Math.round(memUsed * 100 / d.memTotalBytes) + '%' : '-';
    document.getElementById('mMemTotal').textContent = hasMemory
      ? `${memorySize(memUsed)} / ${memorySize(d.memTotalBytes)}` : '';

    // Reading Time Card
    const rt = d.readingTime || {};
    const readTodayEl = document.getElementById('mReadToday');
    if (readTodayEl) {
      readTodayEl.innerHTML = fmtKpiReadingTimeHtml(rt.todaySec);
      readTodayEl.classList.toggle('is-zero', !(rt.todaySec > 0));
    }
    const readTotalEl = document.getElementById('mReadTotal');
    if (readTotalEl) {
      readTotalEl.innerHTML = fmtKpiReadingTimeHtml(rt.totalSec);
      readTotalEl.classList.toggle('is-zero', !(rt.totalSec > 0));
    }
    const finEl = document.getElementById('mReadFinished');
    const finCnt = d.finishedCount || 0;
    if (finEl) {
      finEl.innerHTML = `${finCnt}<span class="kpi-u">本</span>`;
      finEl.classList.toggle('is-zero', finCnt === 0);
    }

    const rtSig = `${fmtYmdDate(new Date())}|${rt.date || ''}|${rt.todaySec || 0}|${rt.totalSec || 0}|${rt.hasData ? 1 : 0}|${d.shelfCount || 0}|${d.pendingReadingFlush ? 1 : 0}`;
    const pendStrip = document.getElementById('readingSyncPendingStrip');
    if (pendStrip) pendStrip.classList.toggle('is-open', !!d.pendingReadingFlush);
    const annCnt = d.totalAnnotationsCount || 0;
    const notesTabEl = document.getElementById('notesTabCount');
    if (notesTabEl) notesTabEl.textContent = String(annCnt);
    const shelfTabEl = document.getElementById('shelfTabCount');
    if (shelfTabEl && !S.shelf.length && typeof d.shelfCount === 'number') {
      shelfTabEl.textContent = String(d.shelfCount);
    }
    if (!isSnapshot) {
      if (!S.readingStats || S.readingStatsSig !== rtSig) {
        const changed = S.readingStatsSig && S.readingStatsSig !== rtSig;
        S.readingStatsSig = rtSig;
        if (changed) statsFreshUntil = 0;
        if (!(S.pullRefreshing && S.tab === 0) && Date.now() >= statsFreshUntil) loadReadingStats(false);
      }
      const riSig = `${d.shelfCount || 0}|${d.pendingReadingFlush ? 1 : 0}|${d.legadoRunning ? 1 : 0}`;
      if (!S.readingImportStatus || S.readingImportSig !== riSig) {
        S.readingImportSig = riSig;
        if (typeof loadReadingImportStatus === 'function') loadReadingImportStatus(false);
      }
    }

    renderRecentBook(d.recentBook);

    // Service menu mode state
    const isDaemon = d.mode === 'daemon';
    document.getElementById('modeMenuLabel').textContent = '后台常驻';
    const modeBadge = document.getElementById('modeMenuBadge');
    if (modeBadge) {
      modeBadge.textContent = isDaemon ? '已开' : '已关';
      modeBadge.className = isDaemon ? 'chip sm ok' : 'chip sm';
    }

    syncRunningLockUI(!!d.legadoRunning);
    if (typeof syncLegadoStorageRow === 'function') {
      syncLegadoStorageRow();
    }
    if (typeof syncDictSettingRow === 'function') {
      syncDictSettingRow();
    }
    if (typeof syncBtMapperKeepAliveUI === 'function') {
      syncBtMapperKeepAliveUI();
    }
    if (typeof renderWallpaperShowcase === 'function') {
      renderWallpaperShowcase(false);
    }
    if (!S.selfUpdateManualChecking) {
      if (d.selfUpdate?.result) {
        applySelfUpdateResult(d.selfUpdate.result, false);
      } else {
        const dot = document.getElementById('navUpdateDot');
        if (dot) dot.classList.remove('is-on');
        const setDot = document.getElementById('settingsTabDot');
        if (setDot) setDot.classList.remove('is-on');
        const banner = document.getElementById('settingsUpdateBanner');
        if (banner) banner.style.display = 'none';
      }
    }
}

async function retryConnection() {
  const btn = document.getElementById('offlineRetryBtn');
  if (btn) { btn.disabled = true; btn.textContent = '重连中…'; }
  try {
    return await refreshStatus();
  } finally {
    if (btn) { btn.disabled = false; btn.textContent = '立即重试'; }
  }
}

let shelfInspectTimer;
function openBookInShelfById(bookId) {
  if (!bookId) return;
  const fromNotes = S.tab === 1 && S.shelfMode === 'notes';
  if (S.shelfMode !== 'books') switchShelfMode('books', { animate: false });
  if (S.shelfMultiMode) toggleShelfMultiMode(true);
  S.shelfFilter = 'all';
  document.getElementById('shelfSearch').value = '';
  syncClearBtn('shelfSearch', 'shelfSearchClear');
  syncShelfTypeUI('all');
  S.shelfGroupId = '';
  // Reuse the current page and its decoded covers for a note on this page.
  // Folded books, other pages, changed filters and in-flight loads need normal lookup.
  if (fromNotes && !S.shelfLoading && renderedShelf?.items === S.shelf &&
      renderedShelf.key === shelfViewKey() && selectedShelfCard(bookId)) {
    S.shelfScrollToSelected = true;
    return toggleShelfBook(bookId);
  }
  // A partial snapshot may not include the target. Navigation cancels the lookup.
  S.shelfPendingInspect = bookId;
  S.shelfSelectedId = S.shelfEditingId = null;
  if (S.tab === 1) renderShelf();
  else switchTab(1);
}

function openShelfNotesHub() {
  switchShelfMode('notes');
  if (S.tab !== 1) switchTab(1);
}

let subPaneMotion;
navReducedMotion.addEventListener?.('change', () => subPaneMotion?.cancel());

function animateSubPane(pane, direction) {
  subPaneMotion?.cancel();
  if (!direction || navReducedMotion.matches || document.hidden || !pane?.animate) return;
  subPaneMotion = pane.animate([
    { transform: `translateX(${direction * 12}px)`, opacity: .28 },
    { transform: 'translateX(0)', opacity: 1 }
  ], { duration: 240, easing: 'cubic-bezier(.32,.12,.26,1)' });
}

function switchShelfMode(mode, { animate = true } = {}) {
  const next = mode === 'notes' ? 'notes' : 'books';
  const changed = S.shelfMode !== next;
  if (changed) closeAllCSelects();
  if (next !== 'books' && S.shelfMultiMode) toggleShelfMultiMode(true);
  if (next !== 'books') exitShelfBookcase();
  S.shelfMode = next;
  const ind = document.getElementById('shelfModeInd');
  const activeIndex = next === 'notes' ? 1 : 0;
  if (ind) ind.style.transform = `translateX(${activeIndex * 100}%)`;
  document.querySelectorAll('#shelfModeSeg button').forEach((b, i) => {
    b.classList.toggle('active', i === activeIndex);
    b.setAttribute('aria-pressed', String(i === activeIndex));
  });
  const booksPane = document.getElementById('shelfBooksPane');
  const notesPane = document.getElementById('shelfNotesPane');
  const inboxCard = document.getElementById('inboxCard');
  const upBtn = document.getElementById('shelfUploadBtn');
  const expBtn = document.getElementById('notesExportBtn');
  if (booksPane) booksPane.style.display = next === 'books' ? 'block' : 'none';
  if (notesPane) notesPane.style.display = next === 'notes' ? 'block' : 'none';
  if (upBtn) upBtn.style.display = next === 'books' ? 'inline-flex' : 'none';
  updateBookcaseEntry();
  if (next !== 'books') {
    closeShelfTypeMenu();
    S.shelfPendingInspect = '';
  } else if (S.tab === 1 && useBookcaseView()) {
    renderShelf();
  }
  if (expBtn) expBtn.style.display = next === 'notes' ? 'inline-flex' : 'none';
  if (inboxCard && next === 'notes') inboxCard.style.display = 'none';
  else if (inboxCard && next === 'books') inboxCard.style.display = S.inboxItems.length ? 'block' : 'none';
  if (next === 'notes' && typeof loadAllNotesHub === 'function') {
    loadAllNotesHub(false);
  }
  const pane = next === 'notes' ? notesPane : booksPane;
  if (changed && S.tab === 1) animateSubPane(pane, animate ? (activeIndex ? 1 : -1) : 0);
}

function renderRecentDuration(book) {
  const stats = S.readingStats;
  const duration = document.getElementById('recentDuration');
  const books = stats?.books?.length ? stats.books : stats?.topBooksTotal || [];
  let match = book?.id && books.find(b => b.id === book.id);
  // Imported or merged editions can have a different ID. A title alone is ambiguous.
  if (!match && book?.name && book.author?.trim()) {
    const candidates = books.filter(b => b.name?.trim() === book.name.trim() && b.author?.trim() === book.author.trim());
    if (candidates.length === 1) match = candidates[0];
  }
  const seconds = match?.totalSec || 0;
  duration.hidden = !(seconds > 0);
  duration.textContent = seconds > 0 ? '累计 ' + fmtReadingTime(seconds) : '';
}

function renderRecentBook(book) {
  const card = document.getElementById('recentBookCard');
  const hasBook = !!book?.id;
  card.classList.remove('is-placeholder');
  card.disabled = !hasBook;
  renderRecentDuration(book);
  card.style.display = hasBook ? 'flex' : 'none';
  document.getElementById('recentEmptyRow').style.display = hasBook ? 'none' : 'flex';
  if (!hasBook) return;

  const name = book.name || '未命名书籍';
  const thumb = document.getElementById('recentThumb');
  const src = book.hasCover && book.coverFile ? '/api/shelf/cover?file=' + encodeURIComponent(book.coverFile) : '';
  if (src) {
    if (thumb.firstElementChild?.getAttribute('src') !== src) {
      const img = new Image();
      img.alt = '';
      img.src = src;
      thumb.textContent = '';
      thumb.append(img);
    }
  } else {
    const initials = Array.from(name).slice(0, 4).join('');
    if (thumb.textContent !== initials) {
      const label = document.createElement('span');
      label.textContent = initials;
      thumb.textContent = '';
      thumb.append(label);
    }
  }
  document.getElementById('recentName').textContent = name;
  document.getElementById('recentAuthor').textContent = shelfAuthorLabel(book);
  const sub = document.getElementById('recentSub');
  const chapter = book.chapterIndex > 0 && book.chapterTotal > 0 ? `第 ${book.chapterIndex}/${book.chapterTotal} 章` : '';
  sub.textContent = book.chapterTitle?.trim() || chapter;
  sub.hidden = !sub.textContent;
  sub.parentElement.classList.toggle('has-chapter', !sub.hidden);
  const progress = book.finished ? 100 : Math.min(100, Math.max(0, book.progressPct || 0));
  document.getElementById('recentBarWrap').hidden = progress === 0;
  document.getElementById('recentBar').style.width = progress + '%';
  document.getElementById('recentPct').textContent = book.finished ? '已读完' : progress + '%';
  const quote = document.getElementById('recentQuote');
  quote.textContent = book.context?.trim() || '';
  quote.hidden = !quote.textContent;

  const phoneBtn = document.getElementById('heroPhoneReadBtn');
  if (phoneBtn) {
    const canPhoneRead = !!(window.LegadoCompanion?.openLocalReader && book.isLocal && book.hasLocalFile && !book.pageMode);
    phoneBtn.hidden = !canPhoneRead;
    if (canPhoneRead && window.LegadoCompanion?.notifyRecentLocalBook) {
      try { window.LegadoCompanion.notifyRecentLocalBook(book.id); } catch (_) {}
    }
  }
}

function getLocalReaderPayload() {
  try {
    if (window.LegadoCompanion?.getLocalReaderStateJson) {
      const obj = JSON.parse(window.LegadoCompanion.getLocalReaderStateJson() || '{}');
      return obj && typeof obj === 'object' ? obj : { books: {}, stats: {}, fonts: [] };
    }
  } catch (_) {}
  return { books: {}, stats: {}, fonts: [] };
}

function getLocalReaderState() {
  return getLocalReaderPayload().books || {};
}

function refreshPhoneCacheSettingRow() {
  const row = document.getElementById('phoneCacheSettingRow');
  if (!row) return;
  const supported = !!window.LegadoCompanion?.deleteCachedBook;
  row.style.display = supported ? '' : 'none';
  if (!supported) return;
  const data = getLocalReaderPayload();
  const books = Object.values(data.books || {});
  const fonts = Array.isArray(data.fonts) ? data.fonts : [];
  const totalBytes = Number(data.stats?.totalBytes || 0);
  const sum = document.getElementById('phoneCacheRowSummary');
  if (sum) {
    sum.textContent = (books.length || fonts.length)
      ? `${books.length} 本 · ${fmtBytes(totalBytes)}`
      : '暂无缓存';
  }
}

function openPhoneCacheModal() {
  if (!window.LegadoCompanion?.deleteCachedBook) return;
  renderPhoneCacheModal();
  openModal('phoneCacheModal');
}

function renderPhoneCacheModal() {
  const list = document.getElementById('phoneCacheList');
  if (!list) return;
  const data = getLocalReaderPayload();
  const books = Object.values(data.books || {}).sort((a, b) => Number(b.lastOpenedAt || b.cachedAt || 0) - Number(a.lastOpenedAt || a.cachedAt || 0));
  const fonts = Array.isArray(data.fonts) ? data.fonts : [];
  const totalBytes = Number(data.stats?.totalBytes || 0);
  const badge = document.getElementById('phoneCacheCount');
  if (badge) {
    badge.textContent = (books.length || fonts.length)
      ? `${books.length} 本 · ${fmtBytes(totalBytes)}`
      : '0 本';
  }
  refreshPhoneCacheSettingRow();
  if (!books.length && !fonts.length) {
    list.innerHTML = '<div class="empty">暂无手机离线缓存</div>';
    return;
  }
  const bookRows = books.map(item => {
    const meta = [];
    if (item.format) meta.push(String(item.format).toUpperCase());
    if (item.localBytes > 0) meta.push(fmtBytes(item.localBytes));
    meta.push(item.finished ? '已读完' : `进度 ${Math.min(100, Math.max(0, Number(item.progressPct || 0)))}%`);
    const dirtyTag = item.dirty ? ' · <span style="color:#d97706;font-weight:600">待同步</span>' : '';
    return `<div class="list-row" style="gap:10px">
      <div style="min-width:0;flex:1">
        <div style="font-size:13.5px;font-weight:600;white-space:nowrap;overflow:hidden;text-overflow:ellipsis">${esc(item.name || item.bookId)}</div>
        <div style="font-size:11.5px;color:var(--muted);margin-top:2px">${esc(meta.join(' · '))}${dirtyTag}</div>
      </div>
      <button type="button" class="btn btn-soft btn-xs" data-book-id="${esc(item.bookId)}" data-dirty="${item.dirty ? '1' : '0'}" onclick="removePhoneCachedBook(this.dataset.bookId, this.dataset.dirty === '1')">移除</button>
    </div>`;
  }).join('');
  const fontRows = fonts.length
    ? `<div style="font-size:11.5px;font-weight:600;color:var(--muted);padding:10px 2px 4px">已缓存字体</div>` + fonts.map(f => `<div class="list-row" style="gap:10px">
        <div style="min-width:0;flex:1">
          <div style="font-size:13.5px;font-weight:600;white-space:nowrap;overflow:hidden;text-overflow:ellipsis">${esc(f.displayName || f.name)}</div>
          <div style="font-size:11.5px;color:var(--muted);margin-top:2px">${fmtBytes(f.size || 0)}</div>
        </div>
        <button type="button" class="btn btn-soft btn-xs" data-font-name="${esc(f.name)}" onclick="removePhoneCachedFont(this.dataset.fontName)">移除</button>
      </div>`).join('')
    : '';
  list.innerHTML = bookRows + fontRows;
}

function removePhoneCachedBook(bookId, dirty) {
  if (!bookId || !window.LegadoCompanion?.deleteCachedBook) return;
  if (dirty && !confirm('这本书有尚未同步到 Kindle 的进度或笔记，移除后将丢失。确定移除吗？')) return;
  window.LegadoCompanion.deleteCachedBook(bookId);
}

function removePhoneCachedFont(fontName) {
  if (!fontName || !window.LegadoCompanion?.deleteCachedFont) return;
  window.LegadoCompanion.deleteCachedFont(fontName);
}

function openRecentOnPhone() {
  const rb = S.status?.recentBook;
  if (rb?.id) openBookOnPhone(rb.id);
}

function openBookOnPhone(bookId) {
  if (bookId && window.LegadoCompanion?.openLocalReader) {
    window.LegadoCompanion.openLocalReader(bookId);
  }
}

function cacheBookOnPhone(bookId) {
  if (bookId && window.LegadoCompanion?.cacheBookForOffline) {
    window.LegadoCompanion.cacheBookForOffline(bookId);
  }
}

window.onLocalReaderStateChanged = function() {
  refreshPhoneCacheSettingRow();
  if (_openModals.has('phoneCacheModal')) renderPhoneCacheModal();
  if (S.shelfSelectedId && _openModals.has('shelfDetail')) {
    const body = document.getElementById('shelfDetailBody');
    if (!body || (S.shelfEditingId && body.querySelector('#renameInput'))) return;
    const b = S.shelf.find(x => x.id === S.shelfSelectedId);
    if (b) {
      body.innerHTML = `<div id="shelfMezz">${buildShelfMezzHtml(b)}</div>`;
      paintShelfMiniatures(body);
    }
  }
};
if (document.readyState === 'loading') {
  document.addEventListener('DOMContentLoaded', refreshPhoneCacheSettingRow, { once: true });
} else {
  refreshPhoneCacheSettingRow();
}

async function openRecentInShelf() {
  const rb = S.status?.recentBook;
  if (!rb || !rb.id) return;
  openBookInShelfById(rb.id);
}

/* Reading Stats (KPIs, Trend Chart, Reading Rank) */
let _statsReqLock = null;
async function loadReadingStats(force) {
  if (!S.authenticated) return false;
  if (_statsReqLock && !force) return _statsReqLock;
  statsFreshUntil = 0;
  const request = fetchTabData('/api/reading-stats').then(async r => {
    if (request !== _statsReqLock) return false;
    if (r.status === 401) { showAuthGate(); return false; }
    const data = r.ok && await r.json();
    if (!data?.ok || request !== _statsReqLock) return false;
    if (JSON.stringify(S.readingStats) !== JSON.stringify(data)) {
      S.readingStats = data;
      renderReadingStatsCard();
      saveUiSnapshotPatch('readingStats', compactReadingStatsForSnap(data));
    }
    statsFreshUntil = Date.now() + TAB_FRESH_MS;
    return true;
  }).catch(() => false).finally(() => {
    if (_statsReqLock === request) _statsReqLock = null;
  });
  _statsReqLock = request;
  return request;
}

function parseYmdLocal(ymd) {
  if (!ymd || ymd.length !== 8) return null;
  return new Date(Number(ymd.slice(0, 4)), Number(ymd.slice(4, 6)) - 1, Number(ymd.slice(6, 8)));
}

function fmtYmdDate(d) {
  const y = d.getFullYear();
  const m = String(d.getMonth() + 1).padStart(2, '0');
  const day = String(d.getDate()).padStart(2, '0');
  return `${y}${m}${day}`;
}

function fmtYmdHuman(ymd) {
  if (!ymd || ymd.length !== 8) return '-';
  const dt = parseYmdLocal(ymd);
  const wds = ['周日', '周一', '周二', '周三', '周四', '周五', '周六'];
  return `${ymd.slice(0, 4)}-${ymd.slice(4, 6)}-${ymd.slice(6, 8)} ${dt ? wds[dt.getDay()] : ''}`;
}

function heatmapLevel(sec) {
  if (!sec || sec <= 0) return 0;
  if (sec < 900) return 1;
  if (sec < 2700) return 2;
  if (sec < 5400) return 3;
  return 4;
}

function renderReadingStatsCard() {
  const card = document.getElementById('readingStatsCard');
  const d = S.readingStats;
  if (!card || !d) return;
  renderRecentDuration(S.status?.recentBook);
  card.style.display = 'flex';

  const badges = [];
  if (d.currentStreak > 0) badges.push(`<span class="chip ok sm">连续 ${d.currentStreak} 天</span>`);
  document.getElementById('statsBadges').innerHTML = badges.join('');

  const setKpi = (id, html, zero) => {
    const el = document.getElementById(id);
    if (!el) return;
    el.innerHTML = html;
    el.classList.toggle('is-zero', !!zero);
  };
  if (d.hasData) {
    setKpi('mReadToday', fmtKpiReadingTimeHtml(d.todaySec), !(d.todaySec > 0));
    setKpi('mReadTotal', fmtKpiReadingTimeHtml(d.totalSec), !(d.totalSec > 0));
  }
  setKpi('stWeek', fmtKpiReadingTimeHtml(d.weekSec), !(d.weekSec > 0));
  setKpi('stAvg', fmtKpiReadingTimeHtml(d.avgDailySec), !(d.avgDailySec > 0));
  setKpi('stStreak', `${d.longestStreak || 0}<span class="kpi-u">天</span>`, !(d.longestStreak > 0));

  const noticeEl = document.getElementById('statsNotice');
  const richBody = document.getElementById('statsRichBody');
  if (richBody) richBody.classList.remove('is-placeholder');

  if (!d.hasData || d.format === 'none') {
    noticeEl.style.display = 'flex';
    noticeEl.textContent = '暂无阅读记录';
    richBody.style.display = 'none';
    return;
  }
  if (d.format === 'v1') {
    noticeEl.style.display = 'flex';
    noticeEl.textContent = '当前为旧版统计格式，升级开源阅读 0.3.0 后可查看趋势与排行';
    richBody.style.display = 'none';
    return;
  }

  noticeEl.style.display = 'none';
  richBody.classList.remove('is-placeholder');
  richBody.style.display = 'flex';

  renderStatsBarChart(d);
  renderStatsRank(d);
}

function switchStatsChartMode(mode, idx) {
  S.statsChartMode = mode;
  S.chartPeriodStart = '';
  S.chartSelectedIdx = -1;
  document.getElementById('statsChartInd').style.transform = `translateX(${idx * 100}%)`;
  document.querySelectorAll('#statsChartSeg button').forEach((b, i) => b.classList.toggle('active', i === idx));
  if (S.readingStats) renderStatsBarChart(S.readingStats);
}

// Use the device's calendar day and local calendar arithmetic, including at DST boundaries.
function chartStart(date, mode, offset = 0) {
  const year = date.getFullYear(), month = date.getMonth();
  if (mode === 'year') return new Date(year + offset, 0, 1);
  if (mode === 'month') return new Date(year, month + offset, 1);
  return new Date(year, month, date.getDate() - (date.getDay() + 6) % 7 + offset * 7);
}

function moveChartPeriod(offset) {
  const d = S.readingStats;
  if (!d || S.statsChartMode === 'total') return;
  const start = parseYmdLocal(S.chartPeriodStart || d.today) || new Date();
  S.chartPeriodStart = offset ? fmtYmdDate(chartStart(start, S.statsChartMode, offset)) : '';
  S.chartSelectedIdx = -1;
  renderStatsBarChart(d);
}

function renderChartPeriod(d, mode) {
  const controls = document.getElementById('chartPeriod');
  controls.hidden = mode === 'total';
  if (controls.hidden) return;
  const today = parseYmdLocal(d.today) || new Date();
  const current = fmtYmdDate(chartStart(today, mode));
  const firstDay = (d.daily || []).reduce((first, day) =>
    day.sec > 0 && day.date < first ? day.date : first, fmtYmdDate(today));
  const first = fmtYmdDate(chartStart(parseYmdLocal(firstDay) || today, mode));
  const requested = S.chartPeriodStart || current;
  const key = requested < first ? first : requested > current ? current : requested;
  const start = parseYmdLocal(key);
  const isCurrent = key === current;
  S.chartPeriodStart = isCurrent ? '' : key;
  const unit = { week: '周', month: '月', year: '年' }[mode];
  const prev = document.getElementById('chartPrev');
  const next = document.getElementById('chartNext');
  const reset = document.getElementById('chartCurrent');
  prev.disabled = key === first;
  next.disabled = reset.disabled = isCurrent;
  prev.setAttribute('aria-label', '上一' + unit);
  next.setAttribute('aria-label', '下一' + unit);
  reset.textContent = (isCurrent ? '本' : '回本') + unit;
  let label = start.getFullYear() + ' 年';
  if (mode === 'week') {
    const end = new Date(start);
    end.setDate(start.getDate() + 6);
    const md = date => (date.getMonth() + 1) + '.' + String(date.getDate()).padStart(2, '0');
    const mdPad = date => String(date.getMonth() + 1).padStart(2, '0') + '.' + String(date.getDate()).padStart(2, '0');
    const ymd = date => date.getFullYear() + '.' + mdPad(date);
    if (start.getFullYear() !== end.getFullYear()) {
      label = ymd(start) + ' – ' + ymd(end);
    } else if (start.getFullYear() !== today.getFullYear()) {
      label = ymd(start) + ' – ' + mdPad(end);
    } else {
      label = md(start) + ' – ' + md(end);
    }
  } else if (mode === 'month') label += ' ' + (start.getMonth() + 1) + ' 月';
  document.getElementById('chartPeriodLabel').textContent = label;
  return start;
}

const minReadingSeconds = 60;

// Group the visible period once. Scrubbing then only needs to display an existing bucket.
function fillChartBooks(buckets, books, today) {
  const groups = new Map(buckets.map(b => [b.key, new Map()]));
  const length = buckets[0].key.length;
  for (const book of books) {
    const name = String(book.name || book.id || '').trim();
    const sums = new Map();
    for (const day of book.daily || []) {
      if (!day?.date || day.date > today || !(day.sec > 0)) continue;
      const key = day.date.slice(0, length);
      if (groups.has(key)) sums.set(key, (sums.get(key) || 0) + day.sec);
    }
    for (const [key, sec] of sums) {
      const group = groups.get(key);
      const row = group.get(name) || { name, sec: 0, totalSec: 0 };
      row.sec += sec;
      row.totalSec += book.totalSec || 0;
      group.set(name, row);
    }
  }
  for (const b of buckets) {
    // Apply the threshold after aggregation. Hidden books still account for their time.
    const booksInPeriod = [...groups.get(b.key).values()];
    b.unattributed = b.sec - booksInPeriod.reduce((sum, book) => sum + book.sec, 0);
    b.books = booksInPeriod.filter(book => book.sec >= minReadingSeconds)
      .sort((a, b) => b.sec - a.sec || b.totalSec - a.totalSec);
    if (b.sec < minReadingSeconds) b.sec = 0;
  }
}

function buildChartBuckets(d, mode, start) {
  const today = d.today || fmtYmdDate(new Date());
  const buckets = [];
  if (mode === 'total') {
    const years = (d.years || []).slice(-10);
    if (!years.length) years.push({ year: today.slice(0, 4), sec: d.totalSec || 0 });
    for (const y of years) {
      const key = String(y.year);
      buckets.push({ key, label: key, title: key + '年', sec: y.sec, isCurrent: key === today.slice(0, 4) });
    }
  } else {
    const year = start.getFullYear(), month = start.getMonth();
    const byMonth = mode === 'year';
    const count = byMonth ? 12 : mode === 'week' ? 7 : new Date(year, month + 1, 0).getDate();
    const length = byMonth ? 6 : 8;
    const totals = new Map();
    for (const day of d.daily || []) {
      if (!day.date || day.date > today) continue;
      const key = day.date.slice(0, length);
      totals.set(key, (totals.get(key) || 0) + day.sec);
    }
    for (let i = 0; i < count; i++) {
      const n = i + 1;
      const date = byMonth ? new Date(year, i, 1) : new Date(year, month, start.getDate() + i);
      const key = fmtYmdDate(date).slice(0, length);
      const isCurrent = key === today.slice(0, length);
      let label;
      if (byMonth) label = n + '月';
      else if (mode === 'week') label = '周' + '一二三四五六日'[i];
      else label = n === 1 || n === count || (n % 5 === 0 && count - n >= 3) ? (month + 1) + '/' + n : '';
      const title = byMonth ? year + '年' + label : fmtYmdHuman(key);
      buckets.push({ key, label, title: title + (isCurrent ? (byMonth ? '（本月）' : '（今日）') : ''),
        sec: totals.get(key) || 0, isCurrent });
    }
  }
  fillChartBooks(buckets, d.books?.length ? d.books : d.topBooksTotal || [], today);
  return buckets;
}

function defaultStatsBarIdx(buckets) {
  if (!buckets || !buckets.length) return -1;
  const curIdx = buckets.findIndex(b => b.isCurrent);
  if (curIdx >= 0) return curIdx;
  for (let i = buckets.length - 1; i >= 0; i--) if (buckets[i].sec > 0) return i;
  return buckets.length - 1;
}

let _lastChartBuckets = [];
function renderStatsBarChart(d) {
  const start = renderChartPeriod(d, S.statsChartMode);
  const buckets = buildChartBuckets(d, S.statsChartMode, start);
  _lastChartBuckets = buckets;
  const maxSec = Math.max(1, ...buckets.map(b => b.sec));
  const barsEl = document.getElementById('chartBars');
  barsEl.classList.toggle('is-wide', buckets.length <= 12);
  barsEl.setAttribute('aria-valuemax', buckets.length - 1);

  if (S.chartSelectedIdx >= buckets.length) S.chartSelectedIdx = -1;
  barsEl.innerHTML = buckets.map((b, i) => {
    const pct = b.sec > 0 ? Math.max(6, Math.round((b.sec / maxSec) * 100)) : 3;
    const zeroCls = b.sec > 0 ? '' : ' is-zero';
    return `<div class="chart-col" data-idx="${i}" title="${esc(b.title)} · ${fmtReadingTime(b.sec)}">
      <div class="chart-bar-wrap"><div class="chart-bar${zeroCls}" style="height:${pct}%"></div></div>
      <div class="chart-lbl">${esc(b.label)}</div>
    </div>`;
  }).join('');

  restoreStatsBarReadout();
}

function updateChartReadout(idx) {
  const ro = document.getElementById('chartReadout');
  const b = _lastChartBuckets[idx];
  if (!ro || !b) return;
  ro.innerHTML = `<span><strong>${esc(b.title)}</strong></span><span class="chart-readout-val">${b.sec > 0 ? fmtReadingTime(b.sec) : '0 分钟'}</span>`;
}

function renderChartBooks(idx) {
  const el = document.getElementById('chartBooks');
  const b = _lastChartBuckets[idx];
  if (!el) return;
  const books = b?.books || [];
  const unattributed = b?.unattributed || 0;
  const limit = 5;
  const shown = books.slice(0, limit);
  let html = shown.map(bk => `<div class="chart-book-row">
    <span class="chart-book-dot"></span>
    <span class="chart-book-name">${esc(bk.name)}</span>
    <span class="chart-book-dur">${fmtReadingTime(bk.sec)}</span>
  </div>`).join('');
  if (books.length > limit) {
    const rest = books.slice(limit);
    const restSec = rest.reduce((acc, it) => acc + (it.sec || 0), 0);
    html += `<div class="chart-book-more"><span>其余 ${rest.length} 本</span><span>${fmtReadingTime(restSec)}</span></div>`;
  }
  if (unattributed >= minReadingSeconds) {
    html += `<div class="chart-book-more"><span>未归属书目时长</span><span>${fmtReadingTime(unattributed)}</span></div>`;
  }
  el.innerHTML = html;
  el.classList.toggle('is-open', !!html);
}

function previewStatsBar(idx) {
  const bars = document.getElementById('chartBars');
  const col = bars.children[idx];
  const b = _lastChartBuckets[idx];
  if (!b || !col || col.classList.contains('is-selected')) return;
  bars.querySelector('.is-selected')?.classList.remove('is-selected');
  col.classList.add('is-selected');
  bars.setAttribute('aria-valuenow', idx);
  bars.setAttribute('aria-valuetext', b.title + '，' + fmtReadingTime(b.sec));
  updateChartReadout(idx);
  renderChartBooks(idx);
}

function restoreStatsBarReadout() {
  previewStatsBar(S.chartSelectedIdx < 0 ? defaultStatsBarIdx(_lastChartBuckets) : S.chartSelectedIdx);
}

function selectStatsBar(idx) {
  if (!_lastChartBuckets[idx]) return;
  S.chartSelectedIdx = idx;
  previewStatsBar(idx);
}

(function bindChartSelection(bars) {
  let drag;
  function indexAt(x) {
    const rect = bars.getBoundingClientRect();
    const count = _lastChartBuckets.length;
    return Math.max(0, Math.min(count - 1, Math.floor((x - rect.left) * count / rect.width)));
  }
  bars.onpointerdown = e => {
    if (!e.isPrimary || e.button !== 0 || !_lastChartBuckets.length) return;
    drag = { id: e.pointerId, x: e.clientX, y: e.clientY, moving: false };
    bars.setPointerCapture(e.pointerId);
  };
  bars.onpointermove = e => {
    if (!drag) {
      if (e.pointerType === 'mouse' && !e.buttons) previewStatsBar(indexAt(e.clientX));
      return;
    }
    if (drag.id !== e.pointerId) return;
    if (!drag.moving) {
      const dx = Math.abs(e.clientX - drag.x);
      if (dx < 4 || dx < Math.abs(e.clientY - drag.y)) return;
      drag.moving = true;
    }
    previewStatsBar(indexAt(e.clientX));
  };
  bars.onpointerup = e => {
    if (drag?.id !== e.pointerId) return;
    if (drag.moving || Math.abs(e.clientY - drag.y) < 8) selectStatsBar(indexAt(e.clientX));
    drag = null;
  };
  bars.onpointercancel = bars.onlostpointercapture = e => {
    if (drag?.id !== e.pointerId) return;
    drag = null;
    restoreStatsBarReadout();
  };
  bars.onpointerleave = () => { if (!drag) restoreStatsBarReadout(); };
  bars.onkeydown = e => {
    const current = Number(bars.getAttribute('aria-valuenow'));
    const last = _lastChartBuckets.length - 1;
    const idx = { ArrowLeft: current - 1, ArrowRight: current + 1, Home: 0, End: last }[e.key];
    if (idx == null) return;
    e.preventDefault();
    selectStatsBar(Math.max(0, Math.min(last, idx)));
  };
})(document.getElementById('chartBars'));

function fmtRankDayLabel(ymd, todayStr) {
  if (!ymd || ymd.length !== 8) return '-';
  if (todayStr && ymd === todayStr) return '今日';
  const todayDt = parseYmdLocal(todayStr || fmtYmdDate(new Date()));
  if (todayDt) {
    const yest = new Date(todayDt);
    yest.setDate(todayDt.getDate() - 1);
    if (ymd === fmtYmdDate(yest)) return '昨天';
  }
  if (todayStr && ymd.slice(0, 4) === todayStr.slice(0, 4)) {
    const dt = parseYmdLocal(ymd);
    const wds = ['周日', '周一', '周二', '周三', '周四', '周五', '周六'];
    const wd = dt ? wds[dt.getDay()] : '';
    return `${ymd.slice(4, 6)}-${ymd.slice(6, 8)}${wd ? ' ' + wd : ''}`;
  }
  return `${ymd.slice(0, 4)}-${ymd.slice(4, 6)}-${ymd.slice(6, 8)}`;
}

function toggleRankBookDetail(bookId) {
  if (!bookId) return;
  if (S.statsExpandedBookId === bookId) {
    S.statsExpandedBookId = null;
    S.statsExpandedBookShowAll = false;
  } else {
    S.statsExpandedBookId = bookId;
    S.statsExpandedBookShowAll = false;
  }
  if (S.readingStats) renderStatsRank(S.readingStats);
}

function toggleRankBookShowAll(event) {
  if (event) event.stopPropagation();
  S.statsExpandedBookShowAll = !S.statsExpandedBookShowAll;
  if (S.readingStats) renderStatsRank(S.readingStats);
}

function toggleStatsRankShowAll() {
  S.statsRankShowAll = !S.statsRankShowAll;
  if (S.readingStats) renderStatsRank(S.readingStats);
}

function switchStatsRankMode(mode, idx) {
  S.statsRankMode = mode;
  S.statsRankShowAll = false;
  S.statsExpandedBookShowAll = false;
  document.getElementById('statsRankInd').style.transform = `translateX(${idx * 100}%)`;
  document.querySelectorAll('#statsRankSeg button').forEach((b, i) => b.classList.toggle('active', i === idx));
  if (S.readingStats) renderStatsRank(S.readingStats);
}

const rankPreviewSize = 5;
function renderStatsRank(d) {
  const listEl = document.getElementById('statsRankList');
  if (!listEl) return;
  const isRecent = S.statsRankMode === 'recent';
  const todayStr = d.today || fmtYmdDate(new Date());
  const cutoff = parseYmdLocal(todayStr) || new Date();
  cutoff.setDate(cutoff.getDate() - 29);
  const firstDay = fmtYmdDate(cutoff);
  const inScope = day => day && day.sec > 0 && (!isRecent || (day.date >= firstDay && day.date <= todayStr));
  const seconds = b => isRecent ? b.recentSec : b.totalSec;
  const hasBooks = Array.isArray(d.books) && d.books.length > 0;
  const source = hasBooks ? d.books : (isRecent ? d.topBooksRecent : d.topBooksTotal);
  // The server's recent sum has a lower bound only. Ignore future entries after clock corrections.
  const allItems = [];
  for (let book of source || []) {
    if (isRecent && book.daily?.length && book.daily[book.daily.length - 1].date > todayStr) {
      const recentSec = book.daily.reduce((sum, day) => sum + (inScope(day) ? day.sec : 0), 0);
      book = { ...book, recentSec };
    }
    if (seconds(book) >= minReadingSeconds) allItems.push(book);
  }
  if (isRecent && hasBooks) {
    allItems.sort((a, b) => seconds(b) - seconds(a) || String(b.lastDate || '').localeCompare(String(a.lastDate || '')));
  }
  const items = S.statsRankShowAll ? allItems : allItems.slice(0, rankPreviewSize);
  if (S.statsExpandedBookId && !items.some(it => it.id === S.statsExpandedBookId)) {
    S.statsExpandedBookId = null;
    S.statsExpandedBookShowAll = false;
  }
  if (!items.length) {
    const scope = isRecent ? '近30天' : '';
    listEl.innerHTML = `<div class="stats-notice">${scope}暂无阅读满 1 分钟的书籍</div>`;
    return;
  }
  const maxSec = Math.max(...allItems.map(seconds));
  const rowsHtml = items.map((b, idx) => {
    const val = seconds(b);
    const pct = Math.max(4, Math.round((val / maxSec) * 100));
    const coverHtml = b.hasCover && b.coverFile
      ? `<img src="/api/shelf/cover?file=${encodeURIComponent(b.coverFile)}" loading="lazy" alt="${esc(b.name)}">`
      : `<span>${esc((b.name || '书').slice(0, 2))}</span>`;
    const expanded = S.statsExpandedBookId === b.id;
    const days = (expanded || (isRecent && !b.author)) && Array.isArray(b.daily) ? b.daily.filter(inScope) : [];
    const activeDays = isRecent ? days.length : b.activeDays;
    const subText = b.author || (activeDays > 0 ? `读过 ${activeDays} 天` : '');
    const subHtml = subText ? `<div class="rank-sub">${esc(subText)}</div>` : '';

    let detailHtml = '';
    if (expanded) {
      days.sort((x, y) => String(y.date || '').localeCompare(String(x.date || '')));
      const dailySum = days.reduce((acc, it) => acc + (it.sec || 0), 0);
      const extraSec = isRecent ? 0 : Math.max(0, (b.totalSec || 0) - dailySum);
      const todayEntry = days.find(it => it.date === todayStr);
      let headSummary = extraSec > 0 ? '外部导入历史时长（无按日明细）' : '暂无按日明细';
      if (days.length > 0) {
        if (todayEntry) {
          headSummary = `今日 ${fmtReadingTime(todayEntry.sec)} · 共读 ${days.length} 天`;
        } else {
          const recent = days[0].date || '';
          const recentFmt = recent.length === 8
            ? (recent.slice(0, 4) === todayStr.slice(0, 4) ? `${recent.slice(4, 6)}-${recent.slice(6, 8)}` : `${recent.slice(0, 4)}-${recent.slice(4, 6)}-${recent.slice(6, 8)}`)
            : '-';
          headSummary = `共读 ${days.length} 天 · 最近 ${recentFmt}`;
        }
      }
      const shelfBtn = b.inShelf
        ? `<button type="button" class="rank-shelf-link" data-book-id="${esc(b.id)}" onclick="event.stopPropagation(); openBookInShelfById(this.dataset.bookId)">在书架查看 ›</button>`
        : '';
      const delBtn = `<button type="button" class="rank-del-link" data-book-id="${esc(b.id)}" data-book-name="${esc(b.name || b.id)}" onclick="event.stopPropagation(); confirmDeleteReadingBook(this.dataset.bookId, this.dataset.bookName)">删除记录</button>`;
      let daysBodyHtml = '';
      if (days.length > 0) {
        const maxDaySec = Math.max(1, ...days.map(it => it.sec || 0));
        const shownDays = S.statsExpandedBookShowAll ? days : days.slice(0, 7);
        const dayRows = shownDays.map(it => {
          const dpct = (it.sec || 0) > 0 ? Math.max(4, Math.round((it.sec / maxDaySec) * 100)) : 0;
          return `<div class="rank-day-row">
            <span class="rank-day-date">${esc(fmtRankDayLabel(it.date, todayStr))}</span>
            <div class="rank-day-bar"><i style="width:${dpct}%"></i></div>
            <span class="rank-day-dur">${fmtReadingTime(it.sec)}</span>
          </div>`;
        }).join('');
        const moreBtn = days.length > 7
          ? `<button type="button" class="rank-days-toggle" onclick="toggleRankBookShowAll(event)">${S.statsExpandedBookShowAll ? '收起' : `展开全部 ${days.length} 天`}</button>`
          : '';
        daysBodyHtml = `<div class="rank-days">${dayRows}</div>${moreBtn}`;
      }
      if (days.length > 0 && extraSec >= 60) {
        daysBodyHtml += `<div class="chart-book-more" style="margin-top:6px;padding-left:0"><span>另含外部导入 / 无日期历史时长</span><span>${fmtReadingTime(extraSec)}</span></div>`;
      }
      detailHtml = `<div class="rank-detail">
        <div class="rank-detail-head"><span>${esc(headSummary)}</span><div class="rank-detail-actions">${shelfBtn}${delBtn}</div></div>
        ${daysBodyHtml}
      </div>`;
    }

    return `<div class="rank-item${expanded ? ' is-expanded' : ''}">
      <div class="rank-row" role="button" tabindex="0" aria-expanded="${expanded ? 'true' : 'false'}" data-book-id="${esc(b.id)}" onclick="toggleRankBookDetail(this.dataset.bookId)" onkeydown="if(event.key==='Enter'||event.key===' '){event.preventDefault();toggleRankBookDetail(this.dataset.bookId)}" title="${expanded ? '收起每日明细' : '查看每日阅读时长'}">
        <span class="rank-no${idx < 3 ? ' is-top' : ''}">${idx + 1}</span>
        <div class="rank-cover">${coverHtml}</div>
        <div class="rank-meta">
          <div class="rank-name">${esc(b.name || b.id)}</div>
          ${subHtml}
          <div class="rank-bar"><i style="width:${pct}%"></i></div>
        </div>
        <span class="rank-dur">${fmtReadingTime(val)}</span>
        <svg class="ic ic-xs rank-chev" viewBox="0 0 24 24"><polyline points="6 9 12 15 18 9"/></svg>
      </div>
      ${detailHtml}
    </div>`;
  }).join('');
  const listToggleHtml = allItems.length > rankPreviewSize
    ? `<button type="button" class="rank-list-toggle" onclick="toggleStatsRankShowAll()">${S.statsRankShowAll ? '收起排行' : `展开全部 ${allItems.length} 本`}</button>`
    : '';
  listEl.innerHTML = rowsHtml + listToggleHtml;
}

function confirmDeleteReadingBook(bookId, bookName) {
  if (!bookId) return;
  const label = bookName || bookId;
  openConfirm(
    '删除阅读记录',
    `确定删除「${label}」的阅读记录吗？仅移除该书记录，保留每日与总阅读时长，删除前会自动创建备份快照。`,
    '删除记录',
    true,
    async () => {
      try {
        const r = await fetch('/api/reading-stats/book/delete', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ bookId, name: bookName || '' })
        });
        if (r.status === 401) { showAuthGate(); return; }
        const data = await r.json().catch(() => ({}));
        if (!r.ok || !data.ok) {
          toast(data?.error || '删除阅读记录失败', 'err');
          return;
        }
        S.statsExpandedBookId = null;
        S.statsExpandedBookShowAll = false;
        await loadReadingStats(true);
        if (typeof loadReadingImportStatus === 'function') loadReadingImportStatus(true);
        toast(
          data.peerResidual
            ? '已删除本机记录（其他设备的同步记录需在对应设备删除）'
            : '已删除该书阅读记录，阅读时长已保留',
          'ok'
        );
      } catch {
        toast('删除阅读记录失败', 'err');
      }
    }
  );
}

function openFinishedInShelf() {
  S.shelfPendingInspect = '';
  if (S.shelfMode !== 'books') switchShelfMode('books');
  if (S.shelfMultiMode) toggleShelfMultiMode(true);
  S.shelfFilter = 'finished';
  S.shelfVisibleCount = SHELF_LAZY_BATCH;
  document.getElementById('shelfSearch').value = '';
  syncClearBtn('shelfSearch', 'shelfSearchClear');
  S.shelfGroupId = '';
  syncShelfTypeUI('finished');
  S.shelfSelectedId = null;
  S.shelfEditingId = null;
  if (S.tab === 1) renderShelf();
  else switchTab(1);
}

/* Upload Helper with Speed, Progress & Optional Parsing State */
function xhrPost(url, file, wrapId, nameId, pctId, barId, opts = {}) {
  return new Promise((resolve, reject) => {
    const wrap = document.getElementById(wrapId);
    const nameEl = document.getElementById(nameId);
    const pctEl = document.getElementById(pctId);
    const barEl = document.getElementById(barId);
    const trackEl = opts.trackId ? document.getElementById(opts.trackId) : null;
    if (trackEl) trackEl.classList.remove('is-indeterminate');
    if (wrap._hideTimer) { clearTimeout(wrap._hideTimer); wrap._hideTimer = null; }

    wrap.classList.add('is-open');
    nameEl.textContent = opts.displayName || file.name;
    pctEl.textContent = '0%';
    barEl.style.width = '0%';

    const fd = new FormData();
    fd.append('file', file);
    const startT = Date.now();
    const x = new XMLHttpRequest();
    x.open('POST', url);
    if (opts.headers) {
      Object.entries(opts.headers).forEach(([k, v]) => {
        if (v !== undefined && v !== null) x.setRequestHeader(k, String(v));
      });
    }
    let enteredParsing = false;
    let settled = false;
    let lastProgressAt = Date.now();
    let stallTimer = null;
    let stallErrMsg = '';
    const cleanupWatch = () => {
      if (stallTimer) {
        clearInterval(stallTimer);
        stallTimer = null;
      }
    };
    const enterParsing = () => {
      if (enteredParsing || !opts.parsingText) return;
      enteredParsing = true;
      cleanupWatch();
      if (typeof opts.onUploadDone === 'function') opts.onUploadDone();
      nameEl.textContent = opts.parsingText;
      pctEl.textContent = opts.parsingLabel || '解析中…';
      barEl.style.width = '100%';
      if (trackEl) trackEl.classList.add('is-indeterminate');
    };
    if (typeof opts.onXhr === 'function') opts.onXhr(x);
    if (opts.stallMs > 0) {
      stallTimer = setInterval(async () => {
        if (settled || enteredParsing) return;
        if (Date.now() - lastProgressAt < opts.stallMs) return;
        const ctrl = typeof AbortController === 'function' ? new AbortController() : null;
        const t = ctrl ? setTimeout(() => ctrl.abort(), 3000) : null;
        try {
          const pr = await fetch('/api/status?passive=1', {
            cache: 'no-store',
            signal: ctrl ? ctrl.signal : undefined
          });
          if (!pr.ok) throw new Error('probe failed');
          lastProgressAt = Date.now();
          if (!settled && !enteredParsing) {
            nameEl.textContent = '传输较慢，正在等待 Kindle 写入…';
          }
        } catch {
          if (!settled && !enteredParsing) {
            stallErrMsg = '连接已中断，Kindle 可能已休眠或断网，请唤醒设备后重试';
            x.abort();
          }
        } finally {
          if (t) clearTimeout(t);
        }
      }, 3000);
    }
    x.upload.onprogress = (e) => {
      lastProgressAt = Date.now();
      if (!e.lengthComputable) return;
      const p = Math.round(e.loaded * 100 / e.total);
      const sec = Math.max(0.2, (Date.now() - startT) / 1000);
      const spd = fmtBytes(e.loaded / sec) + '/s';
      barEl.style.width = p + '%';
      pctEl.textContent = `${p}% · ${spd}`;
      if (p >= 100) enterParsing();
    };
    x.upload.onload = () => enterParsing();
    x.onload = () => {
      settled = true;
      cleanupWatch();
      if (trackEl) trackEl.classList.remove('is-indeterminate');
      if (!opts.keepOpen) {
        wrap._hideTimer = setTimeout(() => { wrap.classList.remove('is-open'); wrap._hideTimer = null; }, 350);
      }
      try {
        const d = JSON.parse(x.responseText || '{}');
        if (x.status >= 200 && x.status < 300 && d.ok) resolve(d);
        else reject(new Error(d.error || '请求失败'));
      } catch { reject(new Error('响应解析失败')); }
    };
    x.onerror = () => {
      settled = true;
      cleanupWatch();
      if (trackEl) trackEl.classList.remove('is-indeterminate');
      if (wrap._hideTimer) { clearTimeout(wrap._hideTimer); wrap._hideTimer = null; }
      wrap.classList.remove('is-open');
      reject(new Error(stallErrMsg || '网络连接中断'));
    };
    x.onabort = () => {
      settled = true;
      cleanupWatch();
      if (trackEl) trackEl.classList.remove('is-indeterminate');
      if (wrap._hideTimer) { clearTimeout(wrap._hideTimer); wrap._hideTimer = null; }
      wrap.classList.remove('is-open');
      reject(new Error(stallErrMsg || '已取消上传'));
    };
    x.ontimeout = () => {
      settled = true;
      cleanupWatch();
      if (trackEl) trackEl.classList.remove('is-indeterminate');
      if (wrap._hideTimer) { clearTimeout(wrap._hideTimer); wrap._hideTimer = null; }
      wrap.classList.remove('is-open');
      reject(new Error('请求超时，Kindle 可能已休眠或断网'));
    };
    x.send(fd);
  });
}

/* Bookshelf */
function setShelfFilter(mode) {
  S.shelfPendingInspect = '';
  S.shelfFilter = mode;
  syncShelfTypeUI(mode);
  S.shelfVisibleCount = SHELF_LAZY_BATCH;
  renderShelf();
}
function onShelfSearchInput() {
  S.shelfPendingInspect = '';
  syncClearBtn('shelfSearch', 'shelfSearchClear');
  S.shelfVisibleCount = SHELF_LAZY_BATCH;
  renderShelf();
}
function clearShelfSearch() {
  S.shelfPendingInspect = '';
  const inp = document.getElementById('shelfSearch');
  if (!inp) return;
  inp.value = '';
  syncClearBtn('shelfSearch', 'shelfSearchClear');
  S.shelfVisibleCount = SHELF_LAZY_BATCH;
  renderShelf();
  inp.focus();
}

// Local imports can be cloud-only on this device after a LAN sync.
// Keep source information intact for the reader's source-specific actions.
function shelfBookType(book) {
  return book.cloudOnly ? 'cloud' : book.isLocal ? 'local' : 'online';
}

function shelfAuthorLabel(book) {
  return book.author || {cloud:'云端书籍', local:'本地书籍', online:'在线书源'}[shelfBookType(book)];
}

function buildShelfRecentRankMap(books) {
  const rankMap = new Map();
  const sorted = books.map((book, index) => ({ book, index }));
  sorted.sort((a, b) => {
    const oa = typeof a.book.recentOrder === 'number' && a.book.recentOrder > 0 ? a.book.recentOrder : 0;
    const ob = typeof b.book.recentOrder === 'number' && b.book.recentOrder > 0 ? b.book.recentOrder : 0;
    if (oa && ob && oa !== ob) return oa - ob;
    const openedDiff = (b.book.lastOpened || 0) - (a.book.lastOpened || 0);
    if (openedDiff) return openedDiff;
    return a.index - b.index;
  });
  sorted.forEach((entry, idx) => rankMap.set(entry.book, idx + 1));
  return rankMap;
}

function getFilteredShelf() {
  const q = (document.getElementById('shelfSearch').value || '').trim().toLowerCase();
  const arr = S.shelf.filter(b => {
    if (S.shelfFilter !== 'all' && S.shelfFilter !== 'finished' && S.shelfFilter !== shelfBookType(b)) return false;
    if (S.shelfFilter === 'finished' && !b.finished) return false;
    if (S.shelfGroupId && (!Array.isArray(b.groupIds) || !b.groupIds.includes(S.shelfGroupId))) return false;
    if (!q) return true;
    return (b.name || '').toLowerCase().includes(q) || (b.author || '').toLowerCase().includes(q);
  });
  const orderMode = normalizeShelfOrder(S.shelfOrder);
  const recentRank = buildShelfRecentRankMap(arr);
  arr.sort((a, b) => {
    if (!!a.pinned !== !!b.pinned) return a.pinned ? -1 : 1;
    if (orderMode === 'manual') {
      const ra = typeof a.manualRank === 'number' && a.manualRank > 0 ? a.manualRank : 0;
      const rb = typeof b.manualRank === 'number' && b.manualRank > 0 ? b.manualRank : 0;
      if (ra !== rb) return ra > 0 && (!rb || ra < rb) ? -1 : 1;
    } else if (orderMode === 'title') {
      const na = a.name || '';
      const nb = b.name || '';
      if (na !== nb) return na < nb ? -1 : 1;
    }
    return recentRank.get(a) - recentRank.get(b);
  });
  return arr;
}

function getShelfPageState() {
  const books = getFilteredShelf();
  // Search, management, recent-book lookup and the read-only offline snapshot
  // need the complete, deduplicated list. Only the home grid folds books away.
  const home = S.shelfGroups.length && !S.shelfGroupId && S.shelfFilter === 'all' &&
    !document.getElementById('shelfSearch').value.trim() && !S.shelfMultiMode &&
    !useBookcaseView() && !S.shelfInspecting && typeof savedDevice === 'undefined';
  const list = home ? shelfHomeItems(books) : books;
  let visibleCount = Math.max(SHELF_LAZY_BATCH, S.shelfVisibleCount || SHELF_LAZY_BATCH);
  if (S.shelfJumpToSelected && S.shelfSelectedId && S.shelf.length > 0) {
    const idx = list.findIndex(b => b.id === S.shelfSelectedId);
    if (idx >= 0) {
      visibleCount = Math.max(visibleCount, Math.ceil((idx + 1) / SHELF_LAZY_BATCH) * SHELF_LAZY_BATCH);
      S.shelfVisibleCount = visibleCount;
    }
    S.shelfJumpToSelected = false;
  }
  visibleCount = Math.min(list.length, visibleCount);
  const pageItems = list.slice(0, visibleCount);
  const hasMore = visibleCount < list.length;
  // Reuse only the cover slots of books folded away in the visible slice.
  const available = new Set();
  if (home) {
    const hasImage = b => b.hasCover && b.coverFile;
    const originals = books.slice(0, visibleCount).filter(hasImage);
    const visible = new Set(pageItems.filter(hasImage).map(b => b.id));
    for (const b of originals) {
      if (available.size + visible.size >= originals.length) break;
      if (!visible.has(b.id)) available.add(b.id);
    }
  }
  return { list, pageItems, visibleCount, hasMore, available, start: 0, totalPages: 1 };
}

function getShelfGridCols() {
  const grid = document.getElementById('shelfGrid');
  if (grid && grid.offsetParent !== null) {
    const tpl = getComputedStyle(grid).gridTemplateColumns || '';
    const cols = tpl.trim().split(/\s+/).filter(t => t && !t.startsWith('repeat(')).length;
    if (cols > 0) return cols;
  }
  const w = window.innerWidth;
  if (w >= 820) return 5;
  if (w >= 600) return 4;
  return 3;
}

function useBookcaseView() {
  return !!S.bookcaseSession;
}

function updateBookcaseEntry() {
  const available = S.shelfMode === 'books' && !S.shelfMultiMode &&
    typeof window.renderShelfBookcase === 'function';
  document.getElementById('bookcaseOpenBtn').hidden = !available;
}

// Keep the cabinet above the grid in both directions. Measure the entry on
// the grid side of the swap, after scroll restoration when leaving.
let bookcaseTransition;
function measureBookcaseEntry() {
  const r = document.getElementById('bookcaseOpenBtn').getBoundingClientRect();
  const root = document.documentElement;
  const w = root.clientWidth, h = root.clientHeight;
  if (!w || !h || !r.width || !r.height || r.bottom < 0 || r.top > h) return;
  // Fit the whole cabinet inside the button, including on tall phone screens.
  const scale = Math.min((r.width - 4) / w, (r.height - 4) / h);
  root.style.setProperty('--bc-entry-x', (r.left + r.width / 2) / w * 100 + '%');
  root.style.setProperty('--bc-entry-y', (r.top + r.height / 2) / h * 100 + '%');
  root.style.setProperty('--bc-entry-scale', String(scale));
}

async function transitionBookcase(enter, fromHistory = false, confirmed = false) {
  if (!enter && !confirmed && S.bookcaseSession?.dirty) {
    pushBookcaseHistory();
    document.getElementById('bcExitHint').textContent = '书柜布局有改动，是否保存到 Kindle？';
    openModal('bcExitPrompt');
    document.getElementById('bcSaveExit').focus({preventScroll:true});
    return;
  }
  // Let the viewport settle before measuring the return to the shelf button.
  const session = S.bookcaseSession;
  if (!enter && session?.native && document.fullscreenElement === document.documentElement) {
    if (session.closing) return;
    session.closing = true;
    await document.exitFullscreen().catch(() => {});
    if (S.bookcaseSession !== session) return;
  }
  const change = () => enter ? enterShelfBookcase({fromHistory}) : exitShelfBookcase();
  bookcaseTransition?.skipTransition();
  const root = document.documentElement;
  if (document.hidden || window.matchMedia('(prefers-reduced-motion: reduce)').matches) {
    change();
    return;
  }
  if (enter) measureBookcaseEntry();
  root.classList.add('bc-switching');
  const done = () => {
    if (bookcaseTransition !== transition) return;
    bookcaseTransition = null;
    root.classList.remove('bc-switching');
    if (enter && useBookcaseView()) window.resumeBookcaseSamples?.();
  };
  let transition;
  if (document.startViewTransition) {
    transition = bookcaseTransition = document.startViewTransition(() => {
      change();
      if (!enter) measureBookcaseEntry();
      if (useBookcaseView() !== enter) transition.skipTransition();
    });
    // A cancelled transition still performs the swap, but rejects ready.
    transition.ready.catch(() => {});
    transition.finished.then(done, done);
    return;
  }
  // Older WebViews only have one live view. Keep the actual cabinet mounted
  // until its closing animation finishes, including when Back interrupts it.
  const shell = document.querySelector('.shell');
  const direction = enter ? 'bc-expand' : 'bc-collapse';
  const finish = () => {
    if (bookcaseTransition !== transition) return;
    shell.classList.remove(direction);
    done();
    if (!enter) change();
  };
  transition = bookcaseTransition = {skipTransition:finish};
  if (enter) change();
  if (!useBookcaseView()) return finish();
  shell.classList.add(direction);
  const motion = shell.getAnimations?.().find(a => a.animationName === 'bc-unfold');
  if (motion?.finished) motion.finished.then(finish, finish);
  else finish();
}

const bookcaseToolbar = document.getElementById('bookcaseToolbar');
function showBookcaseTools(show = true) {
  const session = S.bookcaseSession;
  if (!session) return;
  clearTimeout(session.hideTools);
  bookcaseToolbar.classList.toggle('is-shown', show);
  document.getElementById('bookcaseTop').classList.toggle('is-shown', show);
  if (!show) return;
  session.hideTools = setTimeout(() => {
    if (CSS.supports('selector(:focus-visible)') &&
        document.querySelector('#bookcaseTop :focus-visible, #bookcaseToolbar :focus-visible')) return;
    showBookcaseTools(false);
  }, 3000);
}
bookcaseToolbar.addEventListener('click', e => {
  e.stopPropagation();
  if (e.target.closest('[data-wood]')) showBookcaseTools();
});
bookcaseToolbar.addEventListener('focusout', e => {
  if (bookcaseToolbar.contains(e.relatedTarget) || !bookcaseToolbar.classList.contains('is-shown')) return;
  showBookcaseTools();
});

const bookcaseFullscreenBtn = document.getElementById('bookcaseFullscreenBtn');
function syncBookcaseFullscreen() {
  const root = document.documentElement;
  const active = S.bookcaseSession?.native && document.fullscreenElement === root;
  bookcaseFullscreenBtn.hidden = IS_COMPANION_APP || !document.fullscreenEnabled ||
    !root.requestFullscreen || !document.exitFullscreen || (!!document.fullscreenElement && !active);
  bookcaseFullscreenBtn.classList.toggle('is-fullscreen', active);
  bookcaseFullscreenBtn.title = active ? '退出全屏' : '进入全屏';
  bookcaseFullscreenBtn.setAttribute('aria-label', bookcaseFullscreenBtn.title);
  bookcaseFullscreenBtn.querySelector('span').textContent = active ? '缩小' : '全屏';
}

async function toggleBookcaseFullscreen() {
  const session = S.bookcaseSession;
  if (!session || session.closing || session.pendingFullscreen || bookcaseFullscreenBtn.hidden) return;
  showBookcaseTools();
  session.pendingFullscreen = true;
  const root = document.documentElement;
  try {
    if (session.native && document.fullscreenElement === root) {
      await document.exitFullscreen();
    } else if (!document.fullscreenElement) {
      session.native = true;
      await root.requestFullscreen();
      if (S.bookcaseSession !== session && document.fullscreenElement === root) await document.exitFullscreen();
    }
  } catch {
    session.native = document.fullscreenElement === root;
    if (S.bookcaseSession === session) toast(session.native ? '请按 Esc 退出全屏' : '浏览器未允许全屏', 'warn');
  } finally {
    session.pendingFullscreen = false;
    if (S.bookcaseSession === session) syncBookcaseFullscreen();
  }
}
bookcaseFullscreenBtn.addEventListener('click', toggleBookcaseFullscreen);

// Browser Esc and the window controls leave the cabinet and its history entry intact.
document.addEventListener('fullscreenchange', () => {
  const session = S.bookcaseSession;
  if (!session || session.closing) return;
  const owned = session.native;
  session.native = owned && document.fullscreenElement === document.documentElement;
  syncBookcaseFullscreen();
  if (!owned || _openModals.size) return;
  showBookcaseTools();
  if (window.matchMedia('(prefers-reduced-motion: reduce)').matches) return;
  const stage = document.getElementById('shelfBookcase');
  session.zoom?.cancel();
  session.zoom = stage.animate?.([
    { transform: session.native ? 'scale(.985)' : 'scale(1.015)', opacity: .78 },
    { transform: 'scale(1)', opacity: 1 }
  ], { duration: 260, easing: 'cubic-bezier(.2,.75,.25,1)' });
});

function enterShelfBookcase({ fromHistory = false } = {}) {
  if (useBookcaseView() || S.tab !== 1 || S.shelfMode !== 'books' ||
      S.shelfMultiMode || !window.renderShelfBookcase) return;
  closePopovers();
  if (!getFilteredShelf().length) {
    toast(S.shelf.length ? '当前筛选下没有书籍' : '书架暂无藏书', 'warn');
    return;
  }
  const view = document.getElementById('view1');
  const session = { visibleCount: S.shelfVisibleCount, scroll: view.scrollTop, native: false, piles: new Map() };
  S.bookcaseSession = session;
  S.shelfPendingInspect = '';
  closeShelfMezzanine();
  document.documentElement.classList.add('is-bookcase');
  renderShelf();
  if (!useBookcaseView()) return;
  view.scrollTop = 0;
  document.getElementById('shelfBookcase').focus({ preventScroll: true });
  syncBookcaseFullscreen();
  showBookcaseTools();
  if (!fromHistory) pushBookcaseHistory();
}

function exitShelfBookcase({ changingTab = false } = {}) {
  const session = S.bookcaseSession;
  if (!session) return;
  showBookcaseTools(false);
  session.zoom?.cancel();
  S.bookcaseSession = null;
  S.shelfPendingInspect = '';
  S.shelfVisibleCount = session.visibleCount || SHELF_LAZY_BATCH;
  closeShelfMezzanine();
  document.documentElement.classList.remove('is-bookcase');
  if (session.native && document.fullscreenElement === document.documentElement) {
    document.exitFullscreen().catch(() => {});
  }
  if (!changingTab && history.state?.bookcase) history.back();
  renderShelf();
  document.getElementById('view1').scrollTop = session.scroll;
  if (!changingTab) document.getElementById('bookcaseOpenBtn').focus({ preventScroll: true });
}

// Dismiss only the top layer, whether Back comes from a WebView or the keyboard.
function dismissBookcaseLayer() {
  if (window.cancelBookcaseDrag?.()) return true;
  const modal = Array.from(_openModals).pop();
  if (modal === 'bcInspectOverlay') {
    window.closeBookcaseInspect(false);
  } else if (modal) {
    closeModal(modal);
  } else if (document.getElementById('shelfBookMoreMenu')?.classList.contains('is-open')) {
    closeShelfBookMoreMenu();
  } else if (S.shelfEditingId) {
    cancelBookRename();
  } else if (S.shelfSelectedId) {
    closeShelfMezzanine();
  } else {
    return false;
  }
  return true;
}

function pushBookcaseHistory() {
  try {
    if (!history.state?.bookcase) history.pushState({ bookcase: true }, '');
  } catch {}
}

// A reload starts on the grid. Consume the temporary same-page entry as on exit.
if (history.state?.bookcase && history.length > 1 && performance.getEntriesByType('navigation')[0]?.type === 'reload') {
  history.back();
}

window.addEventListener('popstate', event => {
  if (boxModalSelfBack) {
    boxModalSelfBack = false;
    if (hasRegularModalLayer()) pushBoxModalHistory();
    return;
  }
  if (shelfHistoryClosing && !event.state?.shelfDetail) {
    shelfHistoryClosing = false;
    if (_openModals.has('shelfDetail')) pushShelfDetailHistory();
    return;
  }
  if (_openModals.has('shelfDetail') && !event.state?.shelfDetail) {
    dismissShelfDetailLayer();
    if (_openModals.has('shelfDetail')) pushShelfDetailHistory();
    return;
  }
  if (shelfFolderOpen() && !folderClosing && !event.state?.shelfFolder) {
    const top = Array.from(_openModals).pop();
    if (top !== 'shelfFolderModal' || S.shelfMultiMode || !bagPalette.hidden) {
      if (top !== 'shelfFolderModal') closeModal(top);
      else if (S.shelfMultiMode) toggleShelfMultiMode(true);
      else setBagPalette(false);
      try { history.pushState({shelfFolder:true}, ''); } catch {}
    } else closeShelfFolder(false, true);
    return;
  }
  if (!event.state?.boxModal && hasRegularModalLayer()) {
    dismissTopModalLayer();
    if (hasRegularModalLayer()) pushBoxModalHistory();
    return;
  }
  if (event.state?.bookcase) {
    if (S.authenticated) transitionBookcase(true, true);
  } else if (useBookcaseView()) {
    if (dismissBookcaseLayer()) pushBookcaseHistory();
    else transitionBookcase(false);
  }
});

// Handle Escape before the document-level shelf menu listener closes a second layer.
window.addEventListener('keydown', e => {
  if (e.key === 'Tab' && (_openModals.has('shelfDetail') || shelfFolderOpen() || document.querySelector('.shelf-sheet.is-open'))) {
    const menu = document.querySelector('#shelfBookMoreMenu.is-open');
    const layer = menu || document.getElementById(Array.from(_openModals).pop());
    const buttons = Array.from(layer.querySelectorAll('button:enabled, a[href], input:enabled, textarea:enabled'))
      .filter(el => !el.closest('[inert]') && el.getClientRects().length);
    const idx = buttons.indexOf(document.activeElement);
    if (buttons.length && (idx < 0 || (e.shiftKey ? idx === 0 : idx === buttons.length - 1))) {
      e.preventDefault();
      buttons[e.shiftKey ? buttons.length - 1 : 0].focus();
    }
    return;
  }
  if (e.key === 'Escape' && !e.isComposing) {
    const top = Array.from(_openModals).pop();
    const sheet = top && document.getElementById(top);
    if (sheet?.classList.contains('shelf-sheet')) {
      e.preventDefault();
      e.stopPropagation();
      if (top === 'shelfGroupsModal' && L040.groupSelection) setGroupSelection(false);
      else if (top === 'shelfGroupsModal' && L040.groupEditingId) cancelRenameShelfGroup();
      else if (sheet.querySelector('.grp-create-row:not([hidden])')) showGroupCreator(top === 'bookGroupsModal', false);
      else closeModal(top);
      return;
    }
    if (S.tab === 1 && S.shelfMultiMode && !top && !document.querySelector('.csel.is-open')) {
      e.preventDefault();
      e.stopPropagation();
      toggleShelfMultiMode(true);
      return;
    }
  }
  if (_openModals.has('shelfDetail') && e.key === 'Escape') {
    e.preventDefault();
    e.stopPropagation();
    if (!e.repeat) dismissShelfDetailLayer();
    return;
  }
  if (!useBookcaseView()) return;
  if (e.key === 'Tab' && !_openModals.size && !bookcaseToolbar.classList.contains('is-shown')) {
    e.preventDefault();
    showBookcaseTools();
    bookcaseToolbar.querySelector('[aria-pressed="true"]').focus({preventScroll:true});
    return;
  }
  if (e.key !== 'Escape') return;
  e.preventDefault();
  e.stopPropagation();
  if (e.repeat) return;
  if (S.bookcaseSession.native) toggleBookcaseFullscreen();
  else if (!dismissBookcaseLayer()) transitionBookcase(false);
}, true);

function shelfCoverImage(b) {
  return b.hasCover && b.coverFile
    ? `<img src="/api/shelf/cover?file=${encodeURIComponent(b.coverFile)}" loading="lazy" alt="" onerror="this.hidden=true">` : '';
}

function activeShelfGrid() {
  return document.getElementById(shelfFolderOpen() ? 'shelfFolderGrid' : 'shelfGrid');
}

// Keep a running pocket animation attached across the worker reply. A concurrent
// edit, page change or mismatched cover always wins over the temporary preview.
function reconcileShelfDrop(grid, cards, drop) {
  const template = document.createElement('template');
  template.innerHTML = cards;
  const next = Array.from(template.content.children);
  if (!next.some(card => card.dataset.bookId === drop.id)) drop.card.remove();
  const layers = card => Array.from(card.querySelectorAll('.folder-book:not(.is-retiring)'), el =>
    [el.dataset.coverId || el.dataset.preview, el.dataset.slot, el.dataset.coverFile]);
  next.forEach((card, index) => {
    const old = grid.children[index];
    if (!old) return grid.append(card);
    if (old.isEqualNode(card)) return;
    if (old.classList.contains('shelf-folder') && old.dataset.groupId === card.dataset.groupId &&
        old.title === card.title && old.firstElementChild.dataset.bag === card.firstElementChild.dataset.bag &&
        JSON.stringify(layers(old)) === JSON.stringify(layers(card))) {
      old.querySelector('.book-author').replaceWith(card.querySelector('.book-author'));
    } else old.replaceWith(card);
  });
  while (grid.children.length > next.length) grid.lastElementChild.remove();
}

const SHELF_CHECK_SVG = '<span class="book-check" aria-hidden="true"><svg class="ic ic-xs" viewBox="0 0 24 24"><polyline points="20 6 9 17 4 12"/></svg></span>';
let shelfLazyObserver = null;
let shelfLazyScroller = null;
let shelfLazyState = null;

function renderShelfCardHtml(b, selSet, available) {
  if (b.group) return shelfFolderCard(b, available);
  const isSel = !S.shelfMultiMode && b.id === S.shelfSelectedId;
  const isMultiSel = S.shelfMultiMode && selSet.has(b.id);
  const coverHtml = shelfCoverImage(b);
  const progress = !b.finished && b.progressPct > 0 ? `${Math.min(100, b.progressPct)}%` : '';
  const author = shelfAuthorLabel(b);
  const state = S.shelfMultiMode ? `aria-pressed="${isMultiSel}"` : 'aria-haspopup="dialog"';
  return `<button type="button" class="book-card shelf-item${b.finished ? ' is-finished' : ''}${isSel ? ' is-selected' : ''}${isMultiSel ? ' is-multi-sel' : ''}" data-book-id="${esc(b.id)}" ${state} onclick="toggleShelfBook(this.dataset.bookId, event)">
      <span class="book-cover">
        ${shelfCoverArt(b)}
        ${coverHtml}
        ${b.finished ? '<span class="finished-mark"><span>已读完</span></span>' : ''}
        ${SHELF_CHECK_SVG}
      </span>
      <span class="book-title">${esc(b.name)}</span>
      <span class="book-author"><span>${esc(author)}</span>${progress ? `<strong>${progress}</strong>` : ''}</span>
    </button>`;
}

function loadMoreShelfItems() {
  const st = shelfLazyState;
  if (!st || !st.grid?.isConnected || st.rendered >= st.list.length) return;
  const nextEnd = Math.min(st.list.length, st.rendered + SHELF_LAZY_BATCH);
  const batch = st.list.slice(st.rendered, nextEnd);
  if (!batch.length) return;
  const selSet = new Set(S.shelfSelectedIds);
  const html = batch.map(b => renderShelfCardHtml(b, selSet, st.available)).join('');
  st.grid.insertAdjacentHTML('beforeend', html);
  st.rendered = nextEnd;
  S.shelfVisibleCount = Math.max(S.shelfVisibleCount || SHELF_LAZY_BATCH, nextEnd);
  if (st.sentinel) st.sentinel.hidden = st.rendered >= st.list.length;
  if (st.grid.id === 'shelfFolderGrid') {
    for (const img of st.grid.querySelectorAll('.book-cover img:not(.cover-ready)')) {
      const ready = () => img.classList.add('cover-ready');
      if (img.complete && img.naturalWidth) ready();
      else img.addEventListener('load', ready, {once:true});
    }
  }
  if (st.grid.querySelector('.folder-book[data-preview]')) paintShelfMiniatures(st.grid);
  if (typeof window.__onShelfBatchAppend === 'function') window.__onShelfBatchAppend();
  updateShelfBatchBar();
}

function onShelfLazyScroll() {
  const st = shelfLazyState;
  const scroller = shelfLazyScroller;
  if (!st || !scroller || st.rendered >= st.list.length) return;
  if (scroller.scrollTop + scroller.clientHeight >= scroller.scrollHeight - 360) {
    loadMoreShelfItems();
  }
}

function observeShelfLazy(scroller, sentinel, hasMore) {
  if (shelfLazyObserver) {
    shelfLazyObserver.disconnect();
    shelfLazyObserver = null;
  }
  if (shelfLazyScroller && shelfLazyScroller !== scroller) {
    shelfLazyScroller.removeEventListener('scroll', onShelfLazyScroll);
  }
  if (sentinel) sentinel.hidden = !hasMore;
  if (!hasMore || !scroller || !sentinel) {
    shelfLazyScroller = null;
    return;
  }
  shelfLazyScroller = scroller;
  scroller.removeEventListener('scroll', onShelfLazyScroll);
  scroller.addEventListener('scroll', onShelfLazyScroll, { passive: true });
  if (typeof IntersectionObserver === 'function') {
    shelfLazyObserver = new IntersectionObserver((entries) => {
      if (entries.some(e => e.isIntersecting)) loadMoreShelfItems();
    }, { root: scroller, rootMargin: '320px 0px' });
    shelfLazyObserver.observe(sentinel);
  }
}

// A shortcut can change the filter or query while the shelf is hidden.
let renderedShelf;
function shelfViewKey() {
  return JSON.stringify([S.shelfFilter, S.shelfGroupId, document.getElementById('shelfSearch').value]);
}

function renderShelf(drop = null) {
  shelfDrag.cancel();
  if (folderDraft) return;
  if (shelfFolderOpen() && !S.shelfGroupId) return closeShelfFolder(true);
  if (typeof closeShelfBookMoreMenu === 'function') closeShelfBookMoreMenu();
  if (typeof sync040RunningUI === 'function') sync040RunningUI(isLegadoLocked());
  syncShelfTypeUI(S.shelfFilter);
  updateBookcaseEntry();
  const { list, pageItems, hasMore, available } = getShelfPageState();
  renderedShelf = { items: S.shelf, key: shelfViewKey() };
  const grid = activeShelfGrid();
  const sentinel = document.getElementById(shelfFolderOpen() ? 'shelfFolderLazySentinel' : 'shelfLazySentinel');
  const scroller = shelfFolderOpen() ? document.getElementById('shelfFolderBody') : document.getElementById('view1');
  const bookcase = document.getElementById('shelfBookcase');
  const q = (document.getElementById('shelfSearch').value || '').trim();
  const isFiltered = S.shelfFilter !== 'all' || !!S.shelfGroupId || q.length > 0;
  const tabCntEl = document.getElementById('shelfTabCount');
  const displayTotal = (!isFiltered && typeof S.shelfSnapshotTotal === 'number' && S.shelfSnapshotTotal > S.shelf.length)
    ? S.shelfSnapshotTotal
    : S.shelf.length;
  if (shelfFolderOpen()) {
    const group = S.shelfGroups.find(g => g.id === S.shelfGroupId);
    document.getElementById('shelfFolderName').textContent = group?.name || '';
    document.getElementById('shelfFolderCount').textContent = list.length + ' 本';
    document.getElementById('shelfFolderSelect').hidden = S.shelfMultiMode || !list.length;
    if (S.shelfSelectedIds.length) {
      const members = new Set(S.shelf.filter(b => b.groupIds?.includes(S.shelfGroupId)).map(b => b.id));
      S.shelfSelectedIds = S.shelfSelectedIds.filter(id => members.has(id));
    }
  } else if (tabCntEl) tabCntEl.textContent = isFiltered ? `${list.length}/${S.shelf.length}` : `${displayTotal}`;

  if (useBookcaseView() && !list.length) return exitShelfBookcase();
  if (useBookcaseView()) {
    if (S.tab !== 1 || S.shelfMode !== 'books' || !document.getElementById('view1')?.classList.contains('is-active')) return;
    try {
      bookcase.style.display = '';
      const ready = window.renderShelfBookcase(list);
      grid.style.display = 'none';
      shelfLazyState = null;
      observeShelfLazy(scroller, sentinel, false);
      updateShelfBatchBar();
      if (ready && S.shelfPendingInspect && !S.shelfLoading) {
        const id = S.shelfPendingInspect;
        S.shelfPendingInspect = '';
        if (!window.openBookcaseInspectById(id)) toast('书架中未找到这本书', 'warn');
      }
      return;
    } catch (error) {
      console.warn('书柜加载失败，显示卡片', error);
      return exitShelfBookcase();
    }
  }
  if (!S.shelfLoading && S.shelfPendingInspect && S.tab === 1) {
    const target = S.shelfPendingInspect;
    S.shelfPendingInspect = '';
    if (S.shelf.some(b => b.id === target)) {
      if (!list.some(b => b.id === target)) S.shelfInspecting = true;
      S.shelfSelectedId = target;
      S.shelfJumpToSelected = S.shelfScrollToSelected = true;
      return renderShelf();
    }
    toast('书架中未找到这本书', 'warn');
  }
  window.suspendBookcase?.();
  if (bookcase) bookcase.style.display = 'none';
  const restoreGrid = grid.style.display === 'none' || folderClosing;
  grid.style.display = '';
  grid.classList.remove('is-list');
  grid.classList.toggle('is-multi-mode', !!S.shelfMultiMode);

  if (S.shelfSelectedId && !pageItems.some(b => b.id === S.shelfSelectedId)) {
    closeShelfMezzanine();
  }
  if (!S.shelf.length && !list.length && !S.shelfGroupId) {
    grid.innerHTML = '<div class="empty" style="grid-column:1/-1">点击右上角「＋」传书，或直接拖入电子书</div>';
    shelfLazyState = null;
    observeShelfLazy(scroller, sentinel, false);
    updateShelfBatchBar();
    return;
  }
  if (!list.length) {
    const emptyGroup = S.shelfGroupId && !q && S.shelfFilter === 'all';
    grid.innerHTML = `<div class="empty" style="grid-column:1/-1">${emptyGroup ? '此分组暂无书籍' : '没有符合条件的书籍'}</div>`;
    shelfLazyState = null;
    observeShelfLazy(scroller, sentinel, false);
    updateShelfBatchBar();
    return;
  }

  const selSet = new Set(S.shelfSelectedIds);
  const cards = pageItems.map(b => renderShelfCardHtml(b, selSet, available)).join('');

  if (drop?.target?.parentElement === grid) {
    reconcileShelfDrop(grid, cards, drop);
  } else if (restoreGrid) {
    // Compare in an inert template so unchanged covers stay decoded while
    // returning from a folder or the cabinet after background edits.
    const template = document.createElement('template');
    template.innerHTML = cards;
    const next = template.content.children;
    if (grid.children.length !== next.length ||
        Array.from(next).some((card, i) => !card.isEqualNode(grid.children[i]))) {
      grid.textContent = '';
      grid.append(template.content);
    }
  } else {
    grid.innerHTML = cards;
  }
  shelfLazyState = { list, available, rendered: pageItems.length, grid, sentinel };
  observeShelfLazy(scroller, sentinel, hasMore);
  updateShelfBatchBar();
  if (grid.id === 'shelfFolderGrid') {
    for (const img of grid.querySelectorAll('.book-cover img')) {
      const ready = () => img.classList.add('cover-ready');
      if (img.complete && img.naturalWidth) ready();
      else img.addEventListener('load', ready, {once:true});
    }
  }
  if (grid.querySelector('.folder-book[data-preview]')) paintShelfMiniatures(grid);
  if (!S.shelfMultiMode && S.tab === 1 && S.shelfSelectedId) {
    const book = pageItems.find(b => b.id === S.shelfSelectedId);
    if (book) showShelfDetail(book);
  }
}

function toggleShelfMultiMode(forceOff) {
  S.shelfPendingInspect = '';
  const next = forceOff ? false : !S.shelfMultiMode;
  const scroller = shelfFolderOpen() ? folderBody : document.getElementById('view1');
  const query = document.getElementById('shelfSearch').value;
  const before = S.shelfBeforeMulti;
  const restore = !next && before && before.group === S.shelfGroupId &&
    before.filter === S.shelfFilter && before.query === query;
  if (next) {
    exitShelfBookcase();
    setBagPalette(false);
    S.shelfBeforeMulti = {group:S.shelfGroupId, visibleCount:S.shelfVisibleCount, filter:S.shelfFilter, query, top:scroller.scrollTop};
  } else {
    if (restore) S.shelfVisibleCount = before.visibleCount || SHELF_LAZY_BATCH;
    S.shelfBeforeMulti = null;
  }
  S.shelfMultiMode = next;
  if (next) {
    closeShelfMezzanine();
  } else {
    S.shelfSelectedIds = [];
  }
  renderShelf();
  if (restore) scroller.scrollTop = before.top;
}

function toggleShelfItemSelection(bookId) {
  const idx = S.shelfSelectedIds.indexOf(bookId);
  if (idx >= 0) S.shelfSelectedIds.splice(idx, 1);
  else S.shelfSelectedIds.push(bookId);
  syncShelfSelection();
}

function syncShelfSelection() {
  const grid = activeShelfGrid();
  if (grid) {
    const selSet = new Set(S.shelfSelectedIds);
    grid.querySelectorAll('.shelf-item').forEach(el => {
      el.classList.toggle('is-multi-sel', selSet.has(el.dataset.bookId));
      el.setAttribute('aria-pressed', String(selSet.has(el.dataset.bookId)));
    });
  }
  updateShelfBatchBar();
}

function shelfSelectPageAll() {
  const { list } = getShelfPageState();
  const books = list.filter(b => !b.group);
  const sel = new Set(S.shelfSelectedIds);
  const allSelected = books.length > 0 && books.every(b => sel.has(b.id));
  if (allSelected) {
    books.forEach(b => sel.delete(b.id));
  } else {
    books.forEach(b => sel.add(b.id));
  }
  S.shelfSelectedIds = Array.from(sel);
  syncShelfSelection();
}

function shelfClearSelection() {
  S.shelfSelectedIds = [];
  syncShelfSelection();
}

function openShelfBatchMenu() {
  setBatchExportOpen(false);
  openModal('shelfBatchMoreMenu');
}

function setBatchExportOpen(open) {
  const button = document.getElementById('batchExportToggle');
  const options = document.getElementById('batchExportChoices');
  button.setAttribute('aria-expanded', String(open));
  options.inert = !open;
}

function updateShelfBatchBar() {
  const byId = id => document.getElementById(id);
  const bar = byId('shelfBatchBar');
  const dock = byId('shelfBatchActions');
  bar.hidden = dock.hidden = !S.shelfMultiMode;
  if (!S.shelfMultiMode) {
    if (_openModals.has('shelfBatchMoreMenu')) closeModal('shelfBatchMoreMenu');
    return;
  }

  const count = S.shelfSelectedIds.length;
  const { list } = getShelfPageState();
  const books = list.filter(b => !b.group);
  const selSet = new Set(S.shelfSelectedIds);
  const all = books.length > 0 && books.every(b => selSet.has(b.id));
  byId('shelfPageAll').disabled = !books.length;
  byId('shelfPageAll').textContent = all ? '取消全选' : '全选';
  byId('shelfBatchCount').textContent = `已选 ${count} 本`;
  byId('shelfBatchClear').disabled = !count;
  byId('shelfBatchClear').setAttribute('aria-label', count ? `已选 ${count} 本，清空选择` : '已选 0 本');

  const ids = new Set(S.shelfSelectedIds);
  const selected = S.shelf.filter(b => ids.has(b.id));
  const unpinned = selected.some(b => !b.pinned);
  const unfinished = selected.some(b => !b.finished);
  const inGroup = !!S.shelfGroupId;
  const locked = isLegadoLocked();
  for (const button of document.querySelectorAll('#shelfBatchActions button, #shelfBatchMoreMenu button[id]')) {
    const readOnly = ['batchExportToggle','batchExportBooksBtn','batchExportNotesBtn','batchMoreBtn'].includes(button.id);
    const groupAction = ['batchSyncInfoBtn','batchGroupBooksBtn','batchPinToggleBtn','batchFolderPinBtn','batchUnpinBooksMenuBtn','batchRemoveFromGroupBtn'].includes(button.id);
    button.disabled = !count || (!readOnly && (groupAction ? shelfGroupsLocked() : locked));
  }
  const pinText = !count || unpinned ? '置顶' : '取消置顶';
  byId('batchPinToggleBtn').hidden = inGroup;
  byId('batchFolderPinBtn').hidden = !inGroup;
  byId('batchPinToggleBtn').querySelector('span').textContent = pinText;
  byId('batchFolderPinBtn').querySelector('span').textContent = pinText;
  byId('batchRemoveFromGroupBtn').hidden = !inGroup;
  byId('batchFinishToggleBtn').querySelector('span').textContent = !count || unfinished ? '标为读完' : '取消读完';
  byId('batchUnpinBooksMenuBtn').hidden = !(unpinned && selected.some(b => b.pinned));
  byId('batchUnfinishBooksMenuBtn').hidden = !(unfinished && selected.some(b => b.finished));
  byId('batchSwitchBooksBtn').hidden = !selected.some(b => !b.isLocal);
  byId('batchExportBooksBtn').hidden = !selected.some(b => b.hasLocalFile);
  byId('batchDeleteLocalBtn').hidden = !selected.some(b => b.hasLocalFile);
  byId('shelfBatchMoreMenuTitle').textContent = `已选 ${count} 本`;
}

function batchToggleShelfPinned() {
  if (!S.shelfSelectedIds.length || shelfGroupsLocked()) return;
  const selSet = new Set(S.shelfSelectedIds);
  const hasUnpinned = S.shelf.some(b => selSet.has(b.id) && !b.pinned);
  batchSetShelfPinned(hasUnpinned);
}

function batchToggleShelfFinished() {
  if (!S.shelfSelectedIds.length || isLegadoLocked()) return;
  const selSet = new Set(S.shelfSelectedIds);
  const hasUnfinished = S.shelf.some(b => selSet.has(b.id) && !b.finished);
  batchSetShelfFinished(hasUnfinished);
}

async function runShelfBatchDownload(action, filename) {
  try {
    toast('正在打包下载…');
    const r = await fetch('/api/shelf/batch', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ action, ids: S.shelfSelectedIds })
    });
    if (r.status === 401) { showAuthGate(); return; }
    if (!r.ok) {
      const errData = await r.json().catch(() => ({}));
      throw new Error(errData.error || '批量导出失败');
    }
    const blob = await r.blob();
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = filename;
    document.body.appendChild(a);
    a.click();
    a.remove();
    setTimeout(() => URL.revokeObjectURL(url), 1500);
    toast('导出已开始', 'ok');
  } catch (e) {
    toast(e.message, 'err');
  }
}

function batchExportShelfBooks() {
  if (!S.shelfSelectedIds.length) return;
  runShelfBatchDownload('exportBooks', '书架书籍批量导出.zip');
}

function batchExportShelfNotes() {
  if (!S.shelfSelectedIds.length) return;
  runShelfBatchDownload('exportAnnotations', '书架笔记批量导出.zip');
}

function batchSyncShelfInfo() {
  const ids = S.shelfSelectedIds.slice();
  if (!ids.length || shelfGroupsLocked() || S.isBusy) return;
  if (ids.length > 200) { toast('每次最多选择 200 本', 'warn'); return; }
  openConfirm('补同步书籍信息', '将这 ' + ids.length + ' 本书在本机的书名、作者和已有封面加入下次同步。仅补齐旧版未记录的修改，保留新版编辑，不上传原书。', '加入同步', false, async () => {
    S.isBusy = true;
    try {
      toast('正在整理书籍信息…');
      const r = await fetch('/api/shelf/batch', {
        method: 'POST', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ action: 'sync-info', ids })
      });
      if (r.status === 401) { showAuthGate(); return; }
      const d = await r.json();
      if (!r.ok || !d.ok) throw new Error(d.error || '补同步失败');
      toast(d.queued ? '已将 ' + d.queued + ' 本书的信息加入下次同步' : '所选书籍已有同步记录', 'ok');
      toggleShelfMultiMode(true);
    } catch (e) { toast(e.message, 'err'); }
    finally { S.isBusy = false; }
  });
}

function batchDeleteLocalBooks() {
  const ids = S.shelfSelectedIds.slice();
  if (!ids.length || isLegadoLocked()) return;
  const selSet = new Set(ids);
  const localIds = S.shelf.filter(b => selSet.has(b.id) && b.hasLocalFile).map(b => b.id);
  if (!localIds.length) return;
  const skipped = ids.length - localIds.length;
  const desc = skipped > 0
    ? `仅删除其中 ${localIds.length} 本本地书的本机副本并移出本机书架（跳过 ${skipped} 本无本地副本的书），不影响其他已同步设备，保留阅读进度和笔记。`
    : `仅删除所选 ${localIds.length} 本书的本机副本并移出本机书架，不影响其他已同步设备，保留阅读进度和笔记。`;
  openConfirm('仅删本机副本', desc, `删除副本 (${localIds.length})`, true, async () => {
    try {
      const r = await fetch('/api/shelf/batch', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ action: 'delete-local', ids: localIds })
      });
      if (r.status === 401) { showAuthGate(); return; }
      const d = await r.json().catch(() => ({}));
      if (!r.ok || !d.ok) throw new Error(d.error || '删除本地副本失败');
      const removedSet = new Set(localIds);
      S.shelf = S.shelf.filter(b => !removedSet.has(b.id));
      S.shelfSelectedIds = S.shelfSelectedIds.filter(id => !removedSet.has(id));
      if (!S.shelfSelectedIds.length) S.shelfMultiMode = false;
      loadBooks();
      refreshStatus();
      toast(`已删除 ${d.deleted || localIds.length} 本本地副本（不影响其他设备，进度与笔记已保留）`, 'ok');
    } catch (e) {
      toast(e.message, 'err');
    }
  });
}

function batchDeleteShelfBooks() {
  const ids = S.shelfSelectedIds.slice();
  if (!ids.length || isLegadoLocked()) return;
  openConfirm('从书架移除书籍', `确定将所选 ${ids.length} 本书籍移出书架吗？同步后将从所有已同步设备的书架一并移出，保留本地原书、阅读进度与笔记。`, `移出 (${ids.length})`, true, async (purge) => {
    try {
      const r = await fetch('/api/shelf/batch', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ action: 'delete', ids, purge: !!purge })
      });
      if (r.status === 401) { showAuthGate(); return; }
      const d = await r.json().catch(() => ({}));
      if (!r.ok || !d.ok) throw new Error(d.error || '批量移除失败');
      const removedSet = new Set(ids);
      S.shelf = S.shelf.filter(b => !removedSet.has(b.id));
      S.shelfSelectedIds = [];
      S.shelfMultiMode = false;
      loadBooks();
      refreshStatus();
      toast(purge ? `已移出并彻底清理 ${d.deleted || ids.length} 本书籍` : `已从书架移出 ${d.deleted || ids.length} 本书籍（进度与原书已保留）`, 'ok');
    } catch (e) {
      toast(e.message, 'err');
    }
  }, { label: '同时彻底删除本机原书、阅读进度与笔记', checked: false });
}

// The same typeset cover is used for missing images and off-page previews.
function shelfCoverArt(book) {
  const name = book.name || '无题';
  const tone = (name.charCodeAt(0) + name.length) % 6;
  return `<span aria-hidden="true" class="shelf-art tone-${tone}"><span>${esc(name)}</span></span>`;
}

function shelfMiniature(book, cls) {
  return `<span class="${cls}" aria-hidden="true" data-preview="${esc(book.id)}">${shelfCoverArt(book)}</span>`;
}

// A new pocket can show two books even when the current page only freed one
// image slot. Keep small copies of loaded covers, never request extra images.
const bagThumbnails = new Map();
function bagCoverWidth() {
  // Size for the actual display density, with a bounded cost on high-DPI phones.
  return Math.min(384, Math.max(192, Math.ceil(112 * (window.devicePixelRatio || 1))));
}
// Keep transparent pixels over the same colored artwork as the shelf image.
function drawShelfThumbnail(image, canvas, width) {
  return drawCroppedImageToCanvas(image, canvas, width, width * 1.5, 'center', true);
}
function rememberBagCovers(ids) {
  for (const img of activeShelfGrid().querySelectorAll('.book-cover img')) {
    const id = img.closest('[data-book-id]')?.dataset.bookId;
    if (!ids.includes(id) || !img.naturalWidth) continue;
    const canvas = document.createElement('canvas');
    if (!drawShelfThumbnail(img, canvas, bagCoverWidth())) continue;
    bagThumbnails.delete(id);
    bagThumbnails.set(id, {file:new URL(img.src).searchParams.get('file'), canvas});
    if (bagThumbnails.size > 12) bagThumbnails.delete(bagThumbnails.keys().next().value);
  }
}

function paintShelfMiniatures(container) {
  if (!container || container.hidden || !container.children.length) return;
  const images = new Map();
  for (const img of activeShelfGrid().querySelectorAll('.book-cover img, .folder-book img')) {
    images.set(img.parentElement.dataset.coverId || img.closest('.shelf-item').dataset.bookId, img);
  }
  for (const target of container.querySelectorAll('[data-preview]')) {
    const cached = bagThumbnails.get(target.dataset.preview);
    const image = (cached && cached.file === target.dataset.coverFile && cached.canvas) ||
      images.get(target.dataset.preview);
    if (!image) continue;
    const draw = () => {
      if (!target.isConnected || (!image.naturalWidth && image.tagName !== 'CANVAS')) return;
      const canvas = document.createElement('canvas');
      const w = target.classList.contains('folder-book') || target.closest('.shelf-drag-ghost, #shelfFolderGrid')
        ? bagCoverWidth() : 192;
      if (!drawShelfThumbnail(image, canvas, w)) return;
      target.querySelector('canvas')?.remove();
      target.append(canvas);
    };
    if (image.complete || image.tagName === 'CANVAS') draw();
    else image.addEventListener('load', draw, {once:true});
  }
}

function shelfFolderOpen() {
  return _openModals.has('shelfFolderModal');
}

// Keep the home grid mounted. Share the controls, including page size and
// multi-select, so edits in a folder use the same actions as the main shelf.
const folderModal = document.getElementById('shelfFolderModal');
const folderBody = document.getElementById('shelfFolderBody');
const folderCard = folderModal.querySelector('.modal-card');
let folderAnchor = null;
let folderClosing = false;
let folderDraft = null;
function positionShelfFolder() {
  const from = folderAnchor.getBoundingClientRect();
  const to = folderCard.getBoundingClientRect();
  const x = from.left + from.width / 2 - to.left - to.width / 2;
  const y = from.top + from.height / 2 - to.top - to.height / 2;
  const scale = Math.min(.55, from.width / to.width, from.height / to.height);
  folderCard.style.setProperty('--fold', `translate(${x}px,${y}px) scale(${scale})`);
}

const folderName = document.getElementById('shelfFolderName');
const folderInput = document.getElementById('shelfFolderNameInput');
const bagColor = document.getElementById('shelfBagColor');
const bagPalette = document.getElementById('shelfBagPalette');
// Draw from the mounted card, including its cached thumbnails. Opening
// the color picker must never request a new cover from the reader.
function buildBagPreview(anchor = folderAnchor) {
  const preview = document.createElement('div');
  preview.className = 'folder-pocket';
  preview.dataset.size = anchor.dataset.size;
  preview.dataset.bag = anchor.dataset.bag;
  preview.setAttribute('aria-hidden','true');
  for (const src of anchor.querySelectorAll('.folder-book:not(.is-retiring)')) {
    const layer = document.createElement('span');
    layer.className = 'folder-book';
    layer.dataset.slot = src.dataset.slot;
    const image = src.querySelector('img, canvas');
    const art = src.querySelector('.shelf-art');
    if (art) layer.append(art.cloneNode(true));
    if (image) {
      const canvas = document.createElement('canvas');
      if (image.tagName === 'CANVAS') {
        canvas.width = image.width;
        canvas.height = image.height;
        canvas.getContext('2d').drawImage(image, 0, 0);
        layer.append(canvas);
      } else {
        const draw = () => {
          if (image.naturalWidth && drawShelfThumbnail(image, canvas, bagCoverWidth())) layer.append(canvas);
        };
        if (image.complete) draw();
        else image.addEventListener('load', draw, {once:true});
      }
    }
    preview.append(layer);
  }
  preview.append(anchor.querySelector('.bag-lip').cloneNode());
  return preview;
}

function bagSwatches(color) {
  return '<div class="bag-swatches">' + Object.entries(bagColors).map(([key,label]) =>
    `<button type="button" class="bag-color" data-bag="${key}" title="${label}" aria-label="${label}" aria-pressed="${key === color}"></button>`
  ).join('') + '</div>';
}
function setBagPalette(open) {
  bagPalette.hidden = !open;
  bagColor.setAttribute('aria-expanded', String(open));
  if (!open) {
    bagPalette.textContent = '';
    return;
  }
  bagPalette.innerHTML = bagSwatches(bagColor.dataset.bag);
  bagPalette.prepend(buildBagPreview());
}
bagColor.onclick = () => setBagPalette(bagPalette.hidden);
bagPalette.onclick = event => {
  const color = event.target.closest('button')?.dataset.bag;
  if (!color || !S.shelfGroupId) return;
  chooseBagColor(S.shelfGroupId, color);
};
function editFolderName() {
  if (shelfGroupsLocked()) return toast('请先退出开源阅读再重命名', 'warn');
  setBagPalette(false);
  folderName.hidden = true;
  folderInput.hidden = false;
  folderInput.value = folderInput.defaultValue = folderName.textContent;
  folderInput.focus({preventScroll:true});
  folderInput.select();
}
folderName.onclick = editFolderName;
folderInput.onkeydown = event => {
  if (event.isComposing || !['Enter','Escape'].includes(event.key)) return;
  event.preventDefault();
  event.stopPropagation();
  if (event.key === 'Escape') folderInput.value = '';
  folderInput.blur();
  folderName.focus({preventScroll:true});
};
folderInput.onblur = async () => {
  folderName.hidden = false;
  folderInput.hidden = true;
  const name = folderInput.value.trim();
  if (folderDraft) {
    folderDraft.name = name || folderDraft.initial;
    folderName.textContent = folderDraft.name;
    return;
  }
  await renameFolder(S.shelfGroupId, name, folderInput.defaultValue);
};

async function renameFolder(group, name, original) {
  if (!group || !name || name === original || shelfGroupsLocked()) return;
  if (S.shelfGroups.some(g => g.id !== group && g.name === name)) return toast('分组名称已存在', 'warn');
  folderName.disabled = true;
  try {
    const data = await requestShelfEdit({action:'rename',group,name}, original);
    if (!data) return;
    // Renaming must not rebuild the grid under a tap or reset the book selection.
    const current = S.shelfGroups.find(g => g.id === group);
    if (!current) return;
    current.name = data.groups?.find(g => g.id === group)?.name || name;
    if (S.shelfGroupId === group) folderName.textContent = current.name;
    const card = Array.from(document.querySelectorAll('#shelfGrid .shelf-folder')).find(el => el.dataset.groupId === group);
    if (card) card.title = card.querySelector('.book-title').textContent = current.name;
  } catch (e) {
    toast(e.message || '重命名失败', 'err');
  } finally {
    folderName.disabled = false;
  }
}

function setFolderDraft(draft) {
  folderDraft = draft;
  folderBody.inert = bagColor.disabled = document.getElementById('shelfFolderSelect').disabled = !!draft;
  folderModal.setAttribute('aria-busy', String(!!draft));
}

function openShelfFolder(anchor, draft = null) {
  if (shelfFolderOpen()) return;
  closePopovers();
  folderAnchor = anchor.querySelector(draft ? '.book-cover' : '.folder-pocket');
  bagColor.dataset.bag = folderAnchor.dataset.bag || 'blue';
  setBagPalette(false);
  // The real controls follow the folder. Keep a non-interactive copy behind
  // the backdrop so typing and filtering inside never change the home view.
  const slot = document.getElementById('shelfFilterSlot');
  const filters = slot.firstElementChild;
  const backdrop = filters.cloneNode(true);
  backdrop.inert = true;
  backdrop.setAttribute('aria-hidden', 'true');
  backdrop.querySelector('.csel-menu').remove();
  for (const el of backdrop.querySelectorAll('[id], [onclick], [oninput]')) {
    el.removeAttribute('id');
    el.removeAttribute('onclick');
    el.removeAttribute('oninput');
  }
  filters.replaceWith(backdrop);
  folderBody.prepend(filters);
  folderCard.prepend(document.getElementById('shelfBatchBar'));
  folderCard.append(document.getElementById('shelfBatchActions'));
  S.shelfRootVisibleCount = S.shelfVisibleCount || SHELF_LAZY_BATCH;
  S.shelfVisibleCount = SHELF_LAZY_BATCH;
  if (draft) {
    // Reuse the two mounted covers. Nothing is published to the shelf model
    // until both worker operations have succeeded.
    setFolderDraft(draft);
    folderName.textContent = draft.initial;
    document.getElementById('shelfFolderCount').textContent = '创建中…';
    document.getElementById('shelfFolderSelect').hidden = false;
    const grid = document.getElementById('shelfFolderGrid');
    grid.innerHTML = draft.books.map(book => `<div class="book-card">
      ${shelfMiniature(book, 'book-cover')}<span class="book-title">${esc(book.name)}</span>
      <span class="book-author">${esc(book.author || '')}</span></div>`).join('');
    paintShelfMiniatures(grid);
  }
  openModal('shelfFolderModal');
  if (draft) editFolderName();
  else setShelfGroupFilter(anchor.dataset.groupId);
  folderBody.scrollTop = 0;
  positionShelfFolder();
  folderModal.classList.add('fold-ready');
  // Commit the collapsed pose before openModal adds is-open on the next frame.
  folderCard.getBoundingClientRect();
  if (!draft) document.getElementById('shelfFolderBack').focus({preventScroll:true});
  try { history.pushState({shelfFolder:true}, ''); } catch {}
}

function closeShelfFolder(immediate = false, fromHistory = false) {
  if (!shelfFolderOpen() || folderClosing) return;
  shelfDrag.cancel();
  folderClosing = true;
  folderInput.blur();
  closePopovers();
  const id = S.shelfGroupId;
  if (!fromHistory && history.state?.shelfFolder) history.back();
  function finish() {
    if (!folderClosing) return;
    clearTimeout(timer);
    folderCard.removeEventListener('transitionend', ended);
    // Retain decoded home covers. Drawing them again would turn image layers
    // into canvas previews and force a rebuild of the grid on every close.
    const missing = Array.from(folderAnchor.querySelectorAll('.folder-book'))
      .filter(el => !el.querySelector('img')?.naturalWidth && !el.querySelector('canvas'))
      .map(el => el.dataset.preview || el.dataset.coverId);
    if (missing.length) rememberBagCovers(missing);
    closeModal('shelfFolderModal');
    folderModal.classList.remove('fold-ready','is-visible','is-closing','is-extracting');
    const slot = document.getElementById('shelfFilterSlot');
    slot.firstElementChild.replaceWith(folderBody.querySelector('.shelf-filter-bar'));
    document.querySelector('#view1 .shelf-card-head').before(document.getElementById('shelfBatchBar'));
    document.querySelector('main.views').after(document.getElementById('shelfBatchActions'));
    document.getElementById('shelfFolderGrid').textContent = '';
    const folderSentinel = document.getElementById('shelfFolderLazySentinel');
    if (folderSentinel) folderSentinel.hidden = true;
    setFolderDraft(null);
    setBagPalette(false);
    folderAnchor = null;
    S.shelfMultiMode = false;
    S.shelfBeforeMulti = null;
    S.shelfSelectedIds = [];
    S.shelfVisibleCount = S.shelfRootVisibleCount || SHELF_LAZY_BATCH;
    setShelfGroupFilter('');
    folderClosing = false;
    const target = Array.from(document.querySelectorAll('#shelfGrid .shelf-folder')).find(el => el.dataset.groupId === id);
    target?.focus({preventScroll:true});
  }
  const ended = e => { if (e.target === folderCard && e.propertyName === 'transform') finish(); };
  let timer;
  if (immediate || navReducedMotion.matches || document.hidden || !folderModal.classList.contains('is-open')) return finish();
  if (!folderModal.classList.contains('is-extracting') && !folderCard.getAnimations?.().length) positionShelfFolder();
  folderModal.classList.remove('is-extracting');
  folderModal.classList.add('is-closing');
  folderCard.addEventListener('transitionend', ended);
  folderModal.classList.remove('is-open');
  const exit = folderCard.getAnimations?.().find(a => a.transitionProperty === 'transform');
  if (folderCard.getAnimations && !exit) return finish();
  timer = setTimeout(finish, 260);
}

// Only claim a gesture after the hold. Until then the browser owns scrolling,
// and a short press still uses the card's ordinary click/keyboard action.
const shelfDrag = (() => {
  const home = document.getElementById('shelfGrid');
  const view = document.getElementById('view1');
  const grids = [home, document.getElementById('shelfFolderGrid')];
  let drag, saving = false, suppressClick = false;

  function allowed(card) {
    return !saving && !S.shelfMultiMode && !S.shelfLoading && !shelfGroupsLocked() &&
      S.online && S.authenticated && !S.pullRefreshing && !useBookcaseView() &&
      (S.shelfSupports040 || S.shelfGroups.length || isLegadoVersion040Plus()) &&
      card.isConnected && card.parentElement === activeShelfGrid() &&
      (shelfFolderOpen() ? !folderClosing && _openModals.size === 1 :
        !_openModals.size && S.shelfFilter === 'all' && !document.getElementById('shelfSearch').value.trim());
  }

  function start(event, point, pointer) {
    const card = event.target.closest('.shelf-item[data-book-id]');
    if (!card || !allowed(card) || drag) return;
    const d = drag = {card, pointer, group:S.shelfGroupId, id:card.dataset.bookId,
      x:point.clientX, y:point.clientY, startX:point.clientX, startY:point.clientY};
    d.timer = setTimeout(() => {
      // Inertial scrolling may have moved another book beneath a stationary finger.
      if (!allowed(card) || !card.contains(document.elementFromPoint(d.x, d.y))) return cancel();
      closePopovers();
      if (pointer != null) {
        try { card.setPointerCapture(pointer); } catch { return cancel(); }
      }
      const book = S.shelf.find(b => b.id === d.id);
      if (!book) return cancel();
      const box = card.querySelector('.book-cover').getBoundingClientRect();
      d.width = Math.min(100, box.width * .88);
      d.ghost = document.createElement('div');
      d.ghost.className = 'shelf-drag-ghost';
      d.ghost.style.width = d.width + 'px';
      d.ghost.setAttribute('aria-hidden', 'true');
      d.ghost.innerHTML = shelfMiniature(book, 'book-cover');
      document.body.append(d.ghost);
      paintShelfMiniatures(d.ghost);
      d.hint = document.createElement('div');
      d.hint.className = 'shelf-drop-hint';
      d.hint.setAttribute('role', 'status');
      document.body.append(d.hint);
      card.classList.add('is-lifted');
      document.body.classList.add('shelf-dragging');
      if (d.group) folderModal.classList.add('is-extracting');
      position(d);
    }, 360);
  }

  function position(d) {
    const left = Math.max(3, Math.min(innerWidth - d.width - 3, d.x - d.width / 2));
    const top = Math.max(3, d.y - d.width * 1.12);
    d.ghost.style.transform = `translate3d(${left}px,${top}px,0)`;
    let target = null;
    if (d.group) {
      const r = folderCard.getBoundingClientRect();
      if (d.moved && (d.x < r.left || d.x > r.right || d.y < r.top || d.y > r.bottom)) target = folderModal;
    } else {
      const hit = document.elementFromPoint(d.x, d.y)?.closest('#shelfGrid > .shelf-item');
      if (hit && hit !== d.card) target = hit;
    }
    if (target === d.target) return;
    d.target?.classList.remove('is-drop-target');
    d.target = target;
    target?.classList.add('is-drop-target');
    d.ghost.classList.toggle('can-drop', !!target);
    d.hint.classList.toggle('can-drop', !!target);
    d.hint.textContent = d.group ? (target ? '松开移出分组' : '拖到文件夹外移出') :
      !target ? '拖到另一本书或文件夹' : target.dataset.groupId ? '加入「' + target.title + '」' : '松开新建分组';
  }

  // Scroll the shelf only while a held cover is near a scrollable edge.
  function scroll(d) {
    d.raf = 0;
    const rect = view.getBoundingClientRect();
    const edge = d.y - rect.top < 48 ? -1 : rect.bottom - d.y < 66 ? 1 : 0;
    if (!edge) return;
    const prev = view.scrollTop;
    view.scrollTop += edge * 6;
    if (prev === view.scrollTop) return;
    position(d);
    d.raf = requestAnimationFrame(() => scroll(d));
  }

  function move(point) {
    const d = drag;
    d.x = point.clientX;
    d.y = point.clientY;
    if (Math.hypot(d.x - d.startX, d.y - d.startY) > 9) d.moved = true;
    if (!d.ghost) {
      if (d.moved) cancel();
      return;
    }
    position(d);
    if (d.moved && !d.group && !d.raf) d.raf = requestAnimationFrame(() => scroll(d));
  }

  function finish(drop) {
    const d = drag;
    if (!d) return;
    drag = null;
    clearTimeout(d.timer);
    if (!d.ghost) return;
    cancelAnimationFrame(d.raf);
    suppressClick = true;
    const valid = drop && d.target && d.moved && allowed(d.card) && d.group === S.shelfGroupId;
    const dest = valid ? (d.group ? d.hint : d.target.firstElementChild) : d.card.querySelector('.book-cover');
    const from = d.ghost.getBoundingClientRect(), to = dest.getBoundingClientRect();
    d.hint.remove();
    d.card.classList.remove('is-lifted');
    d.target?.classList.remove('is-drop-target');
    document.body.classList.remove('shelf-dragging');
    if (!valid) folderModal.classList.remove('is-extracting');
    if (valid && !d.group) {
      if (d.target.dataset.groupId) previewInsert(d);
      else d.ghost.style.visibility = 'hidden';
      d.ghost.classList.add('is-pending');
    } else if (navReducedMotion.matches || !d.ghost.animate || !to.width) d.ghost.remove();
    else {
      const x = to.left + (to.width - from.width) / 2;
      const y = to.top + (to.height - from.height) / 2;
      const anim = d.ghost.animate([
        {transform:d.ghost.style.transform, opacity:1},
        {transform:`translate(${x}px,${y}px) scale(${valid ? .36 : to.width/from.width})`, opacity:0}
      ], {duration:180,easing:'cubic-bezier(.2,.72,.24,1)'});
      anim.onfinish = anim.oncancel = () => d.ghost.remove();
    }
    if (valid) save(d);
  }

  // Only the artwork changes before confirmation. Membership, counts and
  // saved fan positions still come exclusively from the worker response.
  function previewInsert(d) {
    const pocket = d.target.querySelector('.folder-pocket');
    const previous = Array.from(pocket.querySelectorAll('.folder-book:not(.is-retiring)'));
    d.prior = previous.map(el => ({id:el.dataset.coverId || el.dataset.preview, slot:Number(el.dataset.slot)}));
    if (d.prior.some(item => item.id === d.id)) return;
    const incoming = d.ghost.firstElementChild;
    const book = S.shelf.find(b => b.id === d.id);
    incoming.className = 'folder-book';
    incoming.dataset.coverFile = book?.hasCover && book.coverFile || '';
    incoming.dataset.slot = previous.length === 3 ? d.prior[0].slot :
      [0,1,2].find(slot => !d.prior.some(item => item.slot === slot));
    const motion = !navReducedMotion.matches;
    const poses = motion && previous.length < 3 ? previous.map(el => getComputedStyle(el).transform) : [];
    if (previous.length === 3) {
      const retiring = previous[0];
      retiring.classList.remove('is-entering');
      if (motion) {
        retiring.classList.add('is-retiring');
        retiring.addEventListener('animationend', () => retiring.remove(), {once:true});
      } else retiring.remove();
    }
    pocket.dataset.size = Math.min(3, previous.length + 1);
    pocket.querySelector('.bag-lip').before(incoming);
    for (const [index, transform] of poses.entries()) {
      const el = previous[index];
      el.animate?.([{transform}, {transform:getComputedStyle(el).transform}],
        {duration:260, easing:'cubic-bezier(.2,.74,.23,1)'});
    }
    if (motion) {
      incoming.classList.add('is-entering');
      incoming.addEventListener('animationend', () => incoming.classList.remove('is-entering'), {once:true});
    }
  }

  function renderDrop(d, group) {
    if (d.draft) {
      const draft = d.draft;
      if (folderDraft === draft && !folderClosing) {
        setFolderDraft(null);
        const items = shelfHomeItems(getFilteredShelf());
        const idx = items.findIndex(item => item.group?.id === group);
        if (idx < 0) return closeShelfFolder(true);
        S.shelfRootVisibleCount = Math.max(S.shelfRootVisibleCount || SHELF_LAZY_BATCH, Math.ceil((idx + 1) / SHELF_LAZY_BATCH) * SHELF_LAZY_BATCH);
        // The backdrop stays mounted. Rebuild the real home grid on close.
        const template = document.createElement('template');
        template.innerHTML = shelfFolderCard(items[idx], new Set());
        const folder = template.content.firstElementChild;
        d.target.replaceWith(folder);
        d.card.remove();
        folderAnchor = folder.querySelector('.folder-pocket');
        paintShelfMiniatures(folder);
        setShelfGroupFilter(group);
        if (!folderInput.hidden) {
          folderInput.defaultValue = draft.initial;
          draft.name = '';
        }
      } else if (!folderClosing) renderShelf();
      if (draft.name) renameFolder(group, draft.name, draft.initial);
      return;
    }
    if (S.tab !== 1 || shelfFolderOpen() || !d.target.isConnected || S.shelfMultiMode ||
        S.shelfFilter !== 'all' || document.getElementById('shelfSearch').value.trim()) return renderShelf();
    renderShelf(d);
  }

  async function save(d) {
    saving = true;
    let confirmed = false;
    if (!d.group) d.target.inert = true;
    d.card.classList.add('is-saving');
    try {
      if (!d.group && d.target.dataset.bookId) {
        const names = new Set(S.shelfGroups.map(g => g.name));
        let initial = '新建分组';
        for (let n = 2; names.has(initial); n++) initial = '新建分组 ' + n;
        const pair = d.card.compareDocumentPosition(d.target) & Node.DOCUMENT_POSITION_FOLLOWING
          ? [d.card, d.target] : [d.target, d.card];
        const books = pair.map(card => S.shelf.find(book => book.id === card.dataset.bookId));
        if (!books.every(Boolean)) throw new Error('书架已变化，请刷新后重试');
        rememberBagCovers(books.map(book => book.id));
        d.draft = {initial, books};
        openShelfFolder(d.target, d.draft);
      }
      const result = await saveShelfDrop(d.id, d.group, d.target.dataset.groupId, d.target.dataset.bookId, d.prior, d.draft?.initial);
      if (!result) return;
      const {group, name, created} = result;
      if (d.group && S.shelfGroupId === d.group && shelfFolderOpen()) closeShelfFolder();
      else renderDrop(d, group);
      confirmed = true;
      refreshStatus();
      if (d.group) toast('已移出当前分组', 'ok');
      else if (!created && navReducedMotion.matches) toast('已加入「' + name + '」', 'ok');
    } catch (e) {
      toast(e.message || '分组操作失败', 'err');
    } finally {
      if (!confirmed) {
        if (d.draft && folderDraft === d.draft) closeShelfFolder(true);
        else renderShelf();
      }
      folderModal.classList.remove('is-extracting');
      if (!d.group) d.target.inert = false;
      if (!d.group) d.ghost.remove();
      d.card.classList.remove('is-saving');
      saving = false;
    }
  }

  function cancel() { finish(false); }
  for (const grid of grids) {
    grid.addEventListener('lostpointercapture', e => { if (drag?.pointer === e.pointerId) cancel(); });
    grid.addEventListener('dragstart', e => e.preventDefault());
    grid.addEventListener('contextmenu', e => { if (drag) e.preventDefault(); });
    grid.addEventListener('pointerdown', e => {
      if (e.pointerType !== 'touch' && e.isPrimary && e.button === 0) start(e, e, e.pointerId);
    });
    grid.addEventListener('touchstart', e => {
      if (e.touches.length === 1) start(e, e.touches[0], null);
    }, {passive:true});
    grid.addEventListener('touchmove', e => {
      if (drag?.pointer !== null || e.touches.length !== 1) return;
      if (drag.ghost) {
        e.preventDefault();
        e.stopPropagation();
      }
      move(e.touches[0]);
    }, {passive:false});
    grid.addEventListener('touchend', e => {
      if (drag?.pointer !== null) return;
      if (drag.ghost) {
        e.preventDefault();
        move(e.changedTouches[0]);
      }
      finish(true);
    }, {passive:false});
    grid.addEventListener('touchcancel', cancel);
  }
  window.addEventListener('pointerdown', e => {
    suppressClick = false;
    if (!e.isPrimary) cancel();
  }, true);
  window.addEventListener('pointermove', e => { if (drag?.pointer === e.pointerId) move(e); });
  window.addEventListener('pointerup', e => {
    if (drag?.pointer !== e.pointerId) return;
    move(e);
    finish(true);
  });
  window.addEventListener('pointercancel', e => {
    if (drag?.pointer === e.pointerId || (drag?.pointer === null && e.pointerType === 'touch')) cancel();
  });
  window.addEventListener('click', e => {
    if (!suppressClick || !e.detail) return;
    suppressClick = false;
    e.preventDefault();
    e.stopImmediatePropagation();
  }, true);
  window.addEventListener('keydown', e => {
    if (drag && e.key === 'Escape') {
      e.stopImmediatePropagation();
      cancel();
    }
  }, true);
  window.addEventListener('blur', cancel);
  window.addEventListener('resize', cancel);
  document.addEventListener('visibilitychange', cancel);
  return {cancel};
})();

function toggleShelfBook(bookId, ev) {
  ev?.stopPropagation();
  if (S.shelfMultiMode) return toggleShelfItemSelection(bookId);
  const book = S.shelf.find(b => b.id === bookId);
  if (!book) return;
  S.shelfPendingInspect = '';
  closePopovers();
  S.shelfSelectedId = book.id;
  S.shelfEditingId = S.shelfAnnBookId = null;
  showShelfDetail(book);
}

function selectedShelfCard(id = S.shelfSelectedId) {
  return Array.from(activeShelfGrid().querySelectorAll('.shelf-item'))
    .find(card => card.dataset.bookId === id);
}

function showShelfDetail(book) {
  const card = selectedShelfCard();
  if (!card) return;
  if (S.shelfScrollToSelected) {
    card.scrollIntoView({block:'center', behavior:'instant'});
    S.shelfScrollToSelected = false;
  }
  for (const animation of activeShelfGrid().getAnimations?.({subtree:true}) || []) {
    if (animation.effect?.target?.classList.contains('shelf-item')) animation.cancel();
  }
  card.classList.add('is-selected');
  const body = document.getElementById('shelfDetailBody');
  const opening = !_openModals.has('shelfDetail');
  if (!opening && S.shelfEditingId && body.querySelector('#renameInput')) return;
  body.innerHTML = `<div id="shelfMezz">${buildShelfMezzHtml(book)}</div>`;
  paintShelfMiniatures(body);
  if (!opening) return;
  body.scrollTop = 0;
  openModal('shelfDetail');
  document.getElementById('shelfDetailClose').focus({preventScroll:true});
  pushShelfDetailHistory();
}

// history.back() resolves asynchronously. A fast second tap must not
// dismiss the newly opened book when the old entry finally pops.
let shelfHistoryClosing = false;
function pushShelfDetailHistory() {
  try {
    if (!history.state?.shelfDetail) history.pushState({shelfDetail:true}, '');
  } catch {}
}

function closeShelfMezzanine() {
  if (typeof closeShelfBookMoreMenu === 'function') closeShelfBookMoreMenu();
  const card = S.shelfSelectedId ? selectedShelfCard() : null;
  S.shelfSelectedId = S.shelfEditingId = S.shelfAnnBookId = null;
  S.shelfScrollToSelected = S.shelfJumpToSelected = false;
  card?.classList.remove('is-selected');
  if (!_openModals.has('shelfDetail')) return;
  closeModal('shelfDetail');
  if (!_openModals.size || shelfFolderOpen()) card?.focus({preventScroll:true});
  if (S.shelfInspecting) {
    S.shelfInspecting = false;
    renderShelf();
  }
  if (history.state?.shelfDetail && !shelfHistoryClosing) {
    shelfHistoryClosing = true;
    history.back();
  }
}

function dismissShelfDetailLayer() {
  const top = Array.from(_openModals).pop();
  if (top === 'legadoMissingModal') return;
  if (top !== 'shelfDetail') closeModal(top);
  else if (document.getElementById('shelfBookMoreMenu').classList.contains('is-open')) closeShelfBookMoreMenu();
  else if (S.shelfEditingId) cancelBookRename();
  else closeShelfMezzanine();
}

function buildShelfMezzHtml(b) {
  const isEditing = S.shelfEditingId === b.id;
  const locked = shelfGroupsLocked();

  let progHtml = '';
  const progParts = [];
  if (b.finished) progParts.push('已读完');
  else if (b.progressPct > 0) progParts.push(`已读 ${b.progressPct}%`);
  if (b.chapterIndex > 0 && b.chapterTotal > 0) {
    progParts.push(`第 ${b.chapterIndex}/${b.chapterTotal} ${b.pageMode ? '页' : '章'}`);
  }
  if (b.chapterTitle) progParts.push(b.chapterTitle);
  if (progParts.length > 0) {
    const pct = b.finished ? 100 : Math.max(0, Math.min(100, b.progressPct || 0));
    progHtml = `<div class="mezz-prog">
      <div class="mezz-prog-meta"><span>${esc(progParts.join(' · '))}</span></div>
      ${pct > 0 ? `<div class="bar"><i style="width:${pct}%${b.finished ? ';background:var(--ok)' : ''}"></i></div>` : ''}
    </div>`;
  }

  const quoteHtml = b.context ? `<div class="mezz-quote">“${esc(b.context)}”</div>` : '';

  if (isEditing) {
    const clearSvg = '<svg class="ic ic-xs" viewBox="0 0 24 24"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>';
    const canResetCover = b.hasCover || !b.isLocal;
    return `<div class="mezz-edit-form">
      <div class="mezz-edit-field">
        <label for="renameInput">书名</label>
        <div class="clearable-wrap">
          <textarea class="input mezz-textarea" id="renameInput" rows="2" maxlength="200" oninput="syncClearBtn('renameInput','renameClearBtn')" onkeydown="onRenameKey(event)">${esc(b.name)}</textarea>
          <button type="button" class="input-clear${b.name ? ' is-visible' : ''}" id="renameClearBtn" title="清空书名" onclick="clearField('renameInput','renameClearBtn')">${clearSvg}</button>
        </div>
      </div>
      <div class="mezz-edit-field">
        <label for="authorInput">作者</label>
        <div class="clearable-wrap">
          <input class="input" id="authorInput" value="${esc(b.author || '')}" maxlength="200" placeholder="未知作者" oninput="syncClearBtn('authorInput','authorClearBtn')" onkeydown="onRenameKey(event)">
          <button type="button" class="input-clear${b.author ? ' is-visible' : ''}" id="authorClearBtn" title="清空作者" onclick="clearField('authorInput','authorClearBtn')">${clearSvg}</button>
        </div>
      </div>
      <div class="mezz-edit-field">
        <label>封面</label>
        <div class="mezz-edit-cover-acts">
          <button type="button" class="btn btn-soft btn-xs" data-live-edit data-lock-title="更换封面" ${locked ? 'disabled title="开源阅读运行中，已锁定"' : 'title="更换封面"'} onclick="triggerShelfCoverUpload()">更换封面</button>
          ${canResetCover ? `<button type="button" class="btn btn-soft btn-xs" data-live-edit data-lock-title="恢复原封面" ${locked ? 'disabled title="开源阅读运行中，已锁定"' : 'title="恢复原封面"'} onclick="resetShelfBookCover('${esc(b.id)}')">恢复原封面</button>` : ''}
        </div>
      </div>
      <div class="mezz-edit-btns">
        <button class="btn btn-soft btn-xs" onclick="cancelBookRename()">取消</button>
        <button class="btn btn-xs" id="renameSaveBtn" ${locked ? 'disabled' : ''} onclick="saveBookRename()">${locked ? `${ICON_LOCK_XS}<span>已锁定</span>` : '保存'}</button>
      </div>
    </div>
    ${progHtml}
    ${quoteHtml}`;
  }

  const groups = (b.groupIds || []).map(id => S.shelfGroups.find(g => g.id === id)?.name).filter(Boolean);
  const type = shelfBookType(b);
  const meta = [{cloud:'云端', local:'本地', online:'在线'}[type]];
  if (type === 'online' && b.skipShelfRefresh) meta.push('免刷新');
  if (b.unreadChapters > 0) meta.push(`${b.unreadChapters} 新章`);
  if (groups.length) meta.push(groups.join('、'));
  const annBtnHtml = `<button class="mezz-ic-btn${S.shelfAnnBookId === b.id ? ' is-on' : ''}" id="shelfAnnBtn" title="查看划线与笔记" onclick="toggleShelfAnnotations(S.shelfSelectedId)"><svg class="ic" viewBox="0 0 24 24"><path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z"/><line x1="8" y1="9" x2="16" y2="9"/><line x1="8" y1="13" x2="13" y2="13"/></svg><span>笔记${b.annotationsCount ? ' ' + b.annotationsCount : ''}</span></button>`;
  const pinBtnTitle = b.pinned ? '取消置顶' : '置顶书籍';
  const pinBtnHtml = `<button class="mezz-ic-btn${b.pinned ? ' is-on' : ''}" data-shelf-group data-lock-title="${pinBtnTitle}" ${shelfGroupsLocked() ? 'disabled title="开源阅读运行中，已锁定"' : `title="${pinBtnTitle}"`} onclick="toggleBookPinned(S.shelfSelectedId, ${!b.pinned})"><svg class="ic" viewBox="0 0 24 24"><path d="M12 17v5"/><path d="M9 10.76a2 2 0 0 1-1.11 1.79l-1.78.9A2 2 0 0 0 5 15.24V16a1 1 0 0 0 1 1h12a1 1 0 0 0 1-1v-.76a2 2 0 0 0-1.11-1.79l-1.78-.9A2 2 0 0 1 15 10.76V7a1 1 0 0 1 1-1 2 2 0 0 0 0-4H8a2 2 0 0 0 0 4 1 1 0 0 1 1 1z"/></svg><span>${b.pinned ? '取消置顶' : '置顶'}</span></button>`;
  const grpBtnHtml = `<button class="mezz-ic-btn" data-shelf-group data-lock-title="调整分组" ${shelfGroupsLocked() ? 'disabled title="开源阅读运行中，已锁定"' : 'title="调整分组"'} onclick="openBookGroupsModal([S.shelfSelectedId])"><svg class="ic" viewBox="0 0 24 24"><use href="#shelfGroupIcon"/></svg><span>分组</span></button>`;
  const moreBtnHtml = `<button type="button" class="mezz-ic-btn" id="shelfMoreBtn" title="更多操作" aria-haspopup="menu" aria-expanded="false" onclick="toggleShelfBookMoreMenu(event, S.shelfSelectedId)"><svg class="ic" viewBox="0 0 24 24"><circle cx="5" cy="12" r="1.8" fill="currentColor" stroke="none"/><circle cx="12" cy="12" r="1.8" fill="currentColor" stroke="none"/><circle cx="19" cy="12" r="1.8" fill="currentColor" stroke="none"/></svg><span>更多</span></button>`;

  const canPhoneRead = !!(window.LegadoCompanion?.openLocalReader && b.isLocal && b.hasLocalFile && !b.pageMode);
  let phoneBarHtml = '';
  if (canPhoneRead) {
    const cachedInfo = getLocalReaderState()[b.id];
    const cacheBtnLabel = cachedInfo ? '更新离线缓存' : '缓存到手机';
    phoneBarHtml = `<div class="mezz-reader-bar">
      <button type="button" class="btn" onclick="openBookOnPhone('${esc(b.id)}')">手机阅读</button>
      <button type="button" class="btn btn-soft" onclick="cacheBookOnPhone('${esc(b.id)}')">${cacheBtnLabel}</button>
    </div>`;
  }

  return `<div class="detail-summary">
      ${shelfMiniature(b, 'detail-cover')}
      <div class="detail-info">
        <div class="mezz-title">${esc(b.name || '-')}</div>
        <div class="mezz-author">${esc(b.author || '未知作者')}</div>
        <div class="detail-meta">${esc(meta.join(' · '))}</div>
      </div>
    </div>
    ${progHtml}
    ${quoteHtml}
    ${phoneBarHtml}
    <div class="mezz-actions">${annBtnHtml}${grpBtnHtml}${pinBtnHtml}${moreBtnHtml}</div>
    ${buildShelfAnnPanelHtml(b.id)}`;
}

function buildShelfAnnContentHtml(bookId) {
  const data = S.shelfAnnCache[bookId];
  if (!data) {
    return `<div class="ann-stats">正在加载划线与笔记…</div>`;
  }
  const items = (data.items || []).filter(it => it.kind !== 'bookmark');
  const notesCnt = items.filter(it => it.kind === 'note').length;
  const hlCnt = items.filter(it => it.kind !== 'note').length;
  const summary = items.length > 0
    ? `共 ${items.length} 条（笔记 ${notesCnt} · 划线 ${hlCnt}）`
    : '暂无划线或笔记';
  const toolbar = `<div class="ann-toolbar">
    <button class="btn btn-soft btn-xs" type="button" onclick="copyShelfAnnotationsMd('${esc(bookId)}')">复制</button>
    <a class="btn btn-soft btn-xs" href="/api/annotations?format=md&ids=${encodeURIComponent(bookId)}" download>导出</a>
  </div>`;
  const listHtml = items.map(it => {
    const kindLbl = it.kind === 'note' ? '笔记' : '划线';
    const loc = it.chapterTitle || (it.page > 0 ? `第 ${it.page} 页` : '');
    return `<div class="ann-item">
      <div class="ann-meta">
        <span class="chip sm">${kindLbl}</span>
        ${loc ? `<span>${esc(loc)}</span>` : ''}
      </div>
      ${it.quote ? `<div class="ann-quote">${esc(it.quote)}</div>` : ''}
      ${it.note ? `<div class="ann-note">${esc(it.note)}</div>` : ''}
    </div>`;
  }).join('');
  return `<div class="ann-head"><span class="ann-stats">${summary}</span>${items.length > 0 ? toolbar : ''}</div>
    ${listHtml ? `<div class="ann-list">${listHtml}</div>` : ''}`;
}

function buildShelfAnnPanelHtml(bookId) {
  const isOpen = S.shelfAnnBookId === bookId;
  return `<div class="ann-collapse${isOpen ? ' is-open' : ''}" id="shelfAnnCollapse" data-book-id="${esc(bookId)}">
    <div class="ann-collapse-inner">
      <div class="ann-panel" id="shelfAnnPanel">${isOpen ? buildShelfAnnContentHtml(bookId) : ''}</div>
    </div>
  </div>`;
}

let _annCollapseTimer = null;
async function toggleShelfAnnotations(bookId) {
  const collapse = document.getElementById('shelfAnnCollapse');
  const panel = document.getElementById('shelfAnnPanel');
  const btn = document.getElementById('shelfAnnBtn');

  if (S.shelfAnnBookId === bookId) {
    S.shelfAnnBookId = null;
    if (btn) btn.classList.remove('is-on');
    if (collapse) {
      collapse.classList.remove('is-open');
      if (_annCollapseTimer) clearTimeout(_annCollapseTimer);
      _annCollapseTimer = setTimeout(() => {
        _annCollapseTimer = null;
        if (S.shelfAnnBookId !== bookId && collapse && !collapse.classList.contains('is-open') && panel) {
          panel.innerHTML = '';
        }
      }, 300);
    }
    return;
  }

  if (_annCollapseTimer) { clearTimeout(_annCollapseTimer); _annCollapseTimer = null; }
  S.shelfAnnBookId = bookId;
  if (btn) btn.classList.add('is-on');

  const prevCached = S.shelfAnnCache[bookId];
  if (panel) panel.innerHTML = buildShelfAnnContentHtml(bookId);
  if (collapse) {
    void collapse.offsetHeight;
    requestAnimationFrame(() => {
      if (S.shelfAnnBookId === bookId && collapse.dataset.bookId === bookId) {
        collapse.classList.add('is-open');
      }
    });
  }

  try {
    const r = await fetch('/api/shelf/annotations?id=' + encodeURIComponent(bookId), { cache: 'no-store' });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json();
    if (!r.ok || !d.ok) throw new Error(d.error || '读取标注失败');
    const changed = !prevCached || JSON.stringify(prevCached) !== JSON.stringify(d);
    S.shelfAnnCache[bookId] = d;
    if (S.shelfAnnBookId === bookId && S.shelfSelectedId === bookId && changed) {
      const curPanel = document.getElementById('shelfAnnPanel');
      if (curPanel) {
        const oldList = curPanel.querySelector('.ann-list');
        const prevScrollTop = oldList ? oldList.scrollTop : 0;
        curPanel.innerHTML = buildShelfAnnContentHtml(bookId);
        const newList = curPanel.querySelector('.ann-list');
        if (newList && prevScrollTop > 0) newList.scrollTop = prevScrollTop;
      }
    }
  } catch (e) {
    toast(e.message, 'err');
  }
}

async function copyShelfAnnotationsMd(bookId) {
  try {
    const r = await fetch('/api/shelf/annotations?id=' + encodeURIComponent(bookId) + '&format=md', { cache: 'no-store' });
    if (!r.ok) throw new Error('获取 Markdown 失败');
    const txt = await r.text();
    await copyText(txt, '已复制 Markdown 标注笔记');
  } catch (e) {
    toast(e.message, 'err');
  }
}

function syncClearBtn(inputId, btnId) {
  const inp = document.getElementById(inputId);
  const btn = document.getElementById(btnId);
  if (inp && btn) btn.classList.toggle('is-visible', inp.value.length > 0);
}
function clearField(inputId, btnId) {
  const inp = document.getElementById(inputId);
  if (!inp) return;
  inp.value = '';
  syncClearBtn(inputId, btnId);
  inp.focus();
}

function startBookRename() {
  if (!S.shelfSelectedId || shelfGroupsLocked()) return;
  if (typeof closeShelfBookMoreMenu === 'function') closeShelfBookMoreMenu();
  S.shelfEditingId = S.shelfSelectedId;
  const mezz = document.getElementById('shelfMezz');
  const b = S.shelf.find(x => x.id === S.shelfSelectedId);
  if (mezz && b) {
    S.shelfEditOriginal = { id:b.id, name:b.name || '', author:b.author || '', source:b.source || '', bookUrl:b.bookUrl || '' };
    mezz.innerHTML = buildShelfMezzHtml(b);
    const inp = document.getElementById('renameInput');
    if (inp) {
      inp.focus();
      const end = inp.value.length;
      if (inp.setSelectionRange) inp.setSelectionRange(end, end);
    }
  }
}
function cancelBookRename() {
  S.shelfEditingId = null;
  const mezz = document.getElementById('shelfMezz');
  const b = S.shelf.find(x => x.id === S.shelfSelectedId);
  if (mezz && b) showShelfDetail(b);
}
function onRenameKey(e) {
  if (e.key === 'Enter') { e.preventDefault(); saveBookRename(); }
  if (e.key === 'Escape') { e.stopPropagation(); cancelBookRename(); }
}
async function saveBookRename() {
  const inp = document.getElementById('renameInput');
  const authInp = document.getElementById('authorInput');
  const btn = document.getElementById('renameSaveBtn');
  const bookId = S.shelfSelectedId;
  if (!inp || !bookId || shelfGroupsLocked() || S.shelfEditOriginal?.id !== bookId) return;
  const nextName = inp.value.replace(/[\r\n]+/g, ' ').trim();
  const nextAuthor = authInp ? authInp.value.trim() : '';
  if (!nextName) { toast('书籍名称不能为空', 'warn'); inp.focus(); return; }
  if (btn) btn.disabled = true;
  try {
    const r = await fetch('/api/shelf', {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ id: bookId, name: nextName, author: nextAuthor, expected: S.shelfEditOriginal })
    });
    const d = await r.json();
    if (!r.ok || !d.ok) throw new Error(d.error || '修改失败');
    const idx = S.shelf.findIndex(x => x.id === bookId);
    if (idx >= 0 && d.book) S.shelf[idx] = d.book;
    if (S.shelfEditingId === bookId) S.shelfEditingId = null;
    toast(d.syncWarning || '已保存修改', d.syncWarning ? 'warn' : 'ok');
    renderShelf();
    refreshStatus();
  } catch (e) {
    toast(e.message, 'err');
    if (btn) btn.disabled = shelfGroupsLocked();
  }
}

function drawCroppedImageToCanvas(img, canvas, targetW, targetH, mode = 'center', preserveAlpha = false) {
  const sw = img.naturalWidth || img.width;
  const sh = img.naturalHeight || img.height;
  if (!sw || !sh) return false;

  canvas.width = targetW;
  canvas.height = targetH;
  const ctx = canvas.getContext('2d');
  if (preserveAlpha) {
    ctx.clearRect(0, 0, targetW, targetH);
  } else {
    ctx.fillStyle = '#ffffff';
    ctx.fillRect(0, 0, targetW, targetH);
  }

  const srcRatio = sw / sh;
  const dstRatio = targetW / targetH;
  if (mode === 'contain') {
    let dw = targetW, dh = targetH, dx = 0, dy = 0;
    if (srcRatio > dstRatio) {
      dh = targetW / srcRatio;
      dy = (targetH - dh) / 2;
    } else if (srcRatio < dstRatio) {
      dw = targetH * srcRatio;
      dx = (targetW - dw) / 2;
    }
    ctx.drawImage(img, 0, 0, sw, sh, dx, dy, dw, dh);
    return true;
  }

  let sx = 0, sy = 0, cw = sw, ch = sh;
  if (srcRatio > dstRatio) {
    cw = sh * dstRatio;
    sx = (sw - cw) / 2;
  } else if (srcRatio < dstRatio) {
    ch = sw / dstRatio;
    sy = mode === 'top' ? 0 : (sh - ch) / 2;
  }
  ctx.drawImage(img, sx, sy, cw, ch, 0, 0, targetW, targetH);
  return true;
}

async function cropImageToBlob(file, targetW, targetH, quality = 0.9, mode = 'center') {
  const url = URL.createObjectURL(file);
  try {
    const img = new Image();
    await new Promise((resolve, reject) => {
      img.onload = resolve;
      img.onerror = reject;
      img.src = url;
    });
    const canvas = document.createElement('canvas');
    if (!drawCroppedImageToCanvas(img, canvas, targetW, targetH, mode)) return null;
    return await new Promise(res => canvas.toBlob(res, 'image/jpeg', quality));
  } catch {
    return null;
  } finally {
    URL.revokeObjectURL(url);
  }
}

function detectImageAlpha(img) {
  const sw = img.naturalWidth || img.width;
  const sh = img.naturalHeight || img.height;
  if (!sw || !sh) return false;
  const scale = Math.min(1, 128 / Math.max(sw, sh));
  const cw = Math.max(1, Math.round(sw * scale));
  const ch = Math.max(1, Math.round(sh * scale));
  const probe = document.createElement('canvas');
  probe.width = cw;
  probe.height = ch;
  const ctx = probe.getContext('2d');
  ctx.clearRect(0, 0, cw, ch);
  ctx.drawImage(img, 0, 0, cw, ch);
  const data = ctx.getImageData(0, 0, cw, ch).data;
  for (let i = 3; i < data.length; i += 4) {
    if (data[i] < 250) return true;
  }
  return false;
}

async function cropWallpaperImage(file, targetW, targetH, quality = 0.9, mode = 'center') {
  const url = URL.createObjectURL(file);
  try {
    const img = new Image();
    await new Promise((resolve, reject) => {
      img.onload = resolve;
      img.onerror = reject;
      img.src = url;
    });
    const isPngFile = /\.png$/i.test(file.name || '') || file.type === 'image/png';
    const hasAlpha = isPngFile && detectImageAlpha(img);
    const canvas = document.createElement('canvas');
    if (!drawCroppedImageToCanvas(img, canvas, targetW, targetH, mode, hasAlpha)) return null;
    const mime = hasAlpha ? 'image/png' : 'image/jpeg';
    const blob = await new Promise(res => canvas.toBlob(res, mime, hasAlpha ? undefined : quality));
    return blob ? { blob, isPng: hasAlpha } : null;
  } catch {
    return null;
  } finally {
    URL.revokeObjectURL(url);
  }
}

function triggerShelfCoverUpload() {
  if (!S.shelfSelectedId || shelfGroupsLocked()) return;
  S.shelfCoverTargetId = S.shelfSelectedId;
  document.getElementById('shelfCoverInput').click();
}

async function handleShelfCoverFile(files) {
  const bookId = S.shelfCoverTargetId || S.shelfSelectedId;
  if (!files?.length || !bookId || S.isBusy) {
    S.shelfCoverTargetId = null;
    document.getElementById('shelfCoverInput').value = '';
    return;
  }
  if (shelfGroupsLocked()) {
    toast('开源阅读运行中，请退出后再修改封面', 'warn');
    S.shelfCoverTargetId = null;
    document.getElementById('shelfCoverInput').value = '';
    return;
  }
  const f = files[0];
  S.isBusy = true;
  try {
    toast('正在处理并上传封面…');
    const blob = await cropImageToBlob(f, 360, 480, 0.88);
    const fd = new FormData();
    if (blob) {
      const base = (f.name || 'cover').replace(/\.[^.]+$/, '');
      fd.append('file', blob, base + '.jpg');
    } else {
      fd.append('file', f);
    }
    const r = await fetch('/api/shelf/cover?id=' + encodeURIComponent(bookId), { method: 'POST', body: fd });
    const d = await r.json();
    if (!r.ok || !d.ok) throw new Error(d.error || '上传封面失败');
    bagThumbnails.delete(bookId);
    const idx = S.shelf.findIndex(x => x.id === bookId);
    if (idx >= 0 && d.book) S.shelf[idx] = d.book;
    toast(d.syncWarning || '封面已更新', d.syncWarning ? 'warn' : 'ok');
    renderShelf();
    refreshStatus();
  } catch (e) {
    toast(e.message, 'err');
  } finally {
    S.isBusy = false;
    S.shelfCoverTargetId = null;
    document.getElementById('shelfCoverInput').value = '';
  }
}

function confirmDeleteShelfBook() {
  if (!S.shelfSelectedId || isLegadoLocked()) return;
  const b = S.shelf.find(x => x.id === S.shelfSelectedId);
  if (!b) return;
  const bookId = b.id;
  openConfirm('从书架移除', `确定将「${b.name || '此书'}」移出书架吗？同步后将从所有已同步设备的书架一并移出，保留本地原书、阅读进度与笔记。`, '移出', true, async (purge) => {
    try {
      const r = await fetch('/api/shelf?id=' + encodeURIComponent(bookId) + (purge ? '&purge=1' : ''), { method: 'DELETE' });
      const d = await r.json();
      if (!r.ok || !d.ok) throw new Error(d.error || '移除失败');
      closeShelfMezzanine();
      S.shelf = S.shelf.filter(x => x.id !== bookId);
      toast(purge ? '已移出书架并彻底清理相关文件' : '已移出书架（进度与原书已保留）', 'ok');
      loadBooks();
      refreshStatus();
    } catch (e) {
      toast(e.message, 'err');
    }
  }, { label: '同时彻底删除本机原书、阅读进度与笔记', checked: false });
}

// Each section can paint, fail and retry independently. A forced read supersedes
// an older response even if it arrives while the new response is being parsed.
function readShelfSection(section, url, reuse, apply) {
  if (reuse && section.pending) return section.pending;
  if (reuse && Date.now() < section.until) return Promise.resolve(true);
  section.until = 0;
  // Local group operations replace the arrays, and cover/rename edits replace
  // individual books. Do not roll back a completed edit with an older GET.
  const books = section === shelfData ? S.shelf.slice() : null;
  const groups = S.shelfGroups;
  const request = fetchTabData(url).then(async r => {
    if (request !== section.pending) return false;
    if (r.status === 401) { showAuthGate(); return false; }
    return r.ok && r.json();
  }).catch(() => null).then(data => {
    if (request !== section.pending) return false;
    section.pending = null;
    if (!data?.ok || !Array.isArray(data.items)) return false;
    if (books && (groups !== S.shelfGroups || books.length !== S.shelf.length ||
        books.some((book, i) => book !== S.shelf[i]))) return false;
    apply(data);
    section.until = Date.now() + TAB_FRESH_MS;
    return true;
  });
  section.pending = request;
  return request;
}

async function loadBooks({ reuse = false } = {}) {
  const target = S.shelfPendingInspect;
  if (target && !S.shelf.some(b => b.id === target)) shelfData.until = 0;
  const colorRevision = bagSync.revision;
  const shelf = readShelfSection(shelfData, '/api/shelf', reuse, data => {
    // An older GET must not undo an acknowledged color change.
    if (colorRevision === bagSync.revision) applyBagColors(data);
    applyShelfData(data);
  });
  const inbox = readShelfSection(inboxData, '/api/books?target=legado', reuse, applyInboxData);
  if (reuse && target && !S.shelfLoading) {
    // Keep the nav tappable during the transition, including a brief chance
    // to cancel an accidental shortcut when motion is disabled.
    clearTimeout(shelfInspectTimer);
    shelfInspectTimer = setTimeout(() => {
      if (S.tab === 1 && S.shelfPendingInspect === target && !S.shelfLoading) renderShelf();
    }, navReducedMotion.matches ? 150 : TAB_MOTION_MS);
  } else if (reuse && renderedShelf && renderedShelf.key !== shelfViewKey()) {
    renderShelf();
  }
  const ok = await shelf;
  if (!ok && !S.shelfLoading && S.shelfPendingInspect && S.authenticated) {
    if (S.shelf.some(b => b.id === S.shelfPendingInspect)) renderShelf();
    else {
      S.shelfPendingInspect = '';
      toast('书架未加载，请重试', 'warn');
    }
  }
  // Pull-to-refresh reports the combined result even though painting is independent.
  return (await inbox) && ok;
}

function applyShelfData(sd) {
  const nextOrder = normalizeShelfOrder(sd.shelfOrder);
  const unchanged = renderedShelf?.items === S.shelf && S.shelfSnapshotTotal === null &&
    S.shelfSupports040 === !!sd.supports040 &&
    S.shelfOrder === nextOrder &&
    JSON.stringify(S.shelf) === JSON.stringify(sd.items) &&
    JSON.stringify(S.shelfGroups) === JSON.stringify(sd.groups || []);
  if (!unchanged) {
    S.shelfSnapshotTotal = null;
    S.shelf = sd.items || [];
    S.shelfGroups = Array.isArray(sd.groups) ? sd.groups : [];
    S.shelfOrder = nextOrder;
    S.shelfSupports040 = !!sd.supports040;
    if (S.shelfGroupId && !S.shelfGroups.some(g => g.id === S.shelfGroupId)) {
      S.shelfGroupId = '';
    }
    if (S.shelfSelectedIds.length) {
      const existingIds = new Set(S.shelf.map(b => b.id));
      S.shelfSelectedIds = S.shelfSelectedIds.filter(id => existingIds.has(id));
    }
    renderShelf();
    saveUiSnapshotPatch('shelf', {
      items: S.shelf.slice(0, 60).map(compactBookForSnap).filter(Boolean),
      totalCount: S.shelf.length,
      groups: S.shelfGroups,
      shelfOrder: S.shelfOrder,
      supports040: S.shelfSupports040
    });
  } else if (S.shelfPendingInspect || renderedShelf.key !== shelfViewKey()) {
    renderShelf();
  }
  if (typeof loadReadingImportStatus === 'function') loadReadingImportStatus(false);
}

function applyInboxData(idata) {
  if (JSON.stringify(S.inboxItems) === JSON.stringify(idata.items)) return;
  S.inboxItems = idata.items;
  const card = document.getElementById('inboxCard');
  if (!S.inboxItems.length) {
    card.style.display = 'none';
  } else {
    card.style.display = S.shelfMode === 'notes' ? 'none' : 'block';
    document.getElementById('booksListCount').textContent = S.inboxItems.length + ' 本';
    document.getElementById('booksList').innerHTML = S.inboxItems.map((it, idx) => `
      <div class="list-row">
        <div class="list-main">
          <svg class="ic ic-sm" viewBox="0 0 24 24"><path d="M4 19.5A2.5 2.5 0 0 1 6.5 17H20"/><path d="M6.5 2H20v20H6.5A2.5 2.5 0 0 1 4 19.5v-15A2.5 2.5 0 0 1 6.5 2z"/></svg>
          <div class="list-name">${esc(it.name)}</div>
        </div>
        <div class="row-actions">
          <span class="list-meta">${fmtBytes(it.size)}</span>
          <a class="mini-btn" title="下载" href="/api/books/download?target=legado&name=${encodeURIComponent(it.name)}">
            <svg class="ic ic-sm" viewBox="0 0 24 24"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="7 10 12 15 17 10"/><line x1="12" y1="15" x2="12" y2="3"/></svg>
          </a>
          <button class="mini-btn del" title="删除" onclick="deleteBook(${idx})">
            <svg class="ic ic-sm" viewBox="0 0 24 24"><polyline points="3 6 5 6 21 6"/><path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/><path d="M10 11v6M14 11v6"/></svg>
          </button>
        </div>
      </div>`).join('');
  }
}

function getLegadoBookLimit(name) {
  const low = String(name || '').trim().toLowerCase();
  if (low.endsWith('.fb2.zip')) return { maxBytes: 16 * 1024 * 1024, mult: 3 };
  const dot = low.lastIndexOf('.');
  const ext = dot >= 0 ? low.slice(dot) : '';
  const is070 = isLegadoVersion070Plus();
  if (ext === '.epub' || ext === '.pdf' || ext === '.cbz') return { maxBytes: 4 * 1024 * 1024 * 1024 - 1, mult: 2 };
  if (ext === '.mobi' || ext === '.azw3') return { maxBytes: (is070 ? 512 : 32) * 1024 * 1024, mult: 3 };
  if (ext === '.txt') return { maxBytes: (is070 ? 256 : 16) * 1024 * 1024, mult: 3 };
  if (['.fb2', '.fbz', '.html', '.htm', '.docx', '.rtf'].includes(ext)) return { maxBytes: 16 * 1024 * 1024, mult: 3 };
  return null;
}

function hideBookImportSummary() {
  const box = document.getElementById('bookImportSummary');
  if (box) { box.style.display = 'none'; box.innerHTML = ''; }
}

function renderBookImportSummary(items) {
  const box = document.getElementById('bookImportSummary');
  if (!box) return;
  if (!items || !items.length) { hideBookImportSummary(); return; }
  const rowsHtml = items.map(it => {
    const cls = it.status === 'failed' ? 'is-err' : (it.status === 'unchanged' || it.status === 'skipped' || it.status === 'pending' ? 'is-warn' : 'is-ok');
    const msg = it.reason || (it.status === 'unchanged' ? '已在书架中' : (it.status === 'pending' ? '已放入待导入书箱' : '已加入书架'));
    return `<div class="import-item ${cls}">
      <span class="import-item-name" title="${esc(it.name)}">${esc(it.name || '未知文件')}</span>
      <span class="import-item-msg">${esc(msg)}</span>
    </div>`;
  }).join('');
  box.innerHTML = `<div class="import-summary-head">
      <span>传书与导入结果（${items.length} 本）</span>
      <button class="btn btn-soft btn-xs" type="button" onclick="hideBookImportSummary()">收起</button>
    </div>
    <div class="import-summary-list">${rowsHtml}</div>`;
  box.style.display = 'flex';
}

async function handleBookFiles(files) {
  if (!files?.length || S.isBusy) return;
  S.isBusy = true;
  const arr = Array.from(files);
  let uploadedCount = 0;
  let failedNames = [];
  const outcomes = [];
  const uploadedNames = [];
  const freeBytes = S.status?.freeBytes || 0;
  const wrap = document.getElementById('bookProgWrap');
  const nameEl = document.getElementById('bookProgName');
  const pctEl = document.getElementById('bookProgPct');
  const barEl = document.getElementById('bookProgBar');
  const trackEl = document.getElementById('bookProgTrack');
  hideBookImportSummary();
  try {
    for (let i = 0; i < arr.length; i++) {
      const f = arr[i];
      const lim = getLegadoBookLimit(f.name);
      if (!lim) {
        failedNames.push(f.name);
        outcomes.push({ name: f.name, status: 'failed', reason: '开源阅读暂不支持此格式' });
        continue;
      }
      if (f.size > lim.maxBytes) {
        failedNames.push(f.name);
        outcomes.push({ name: f.name, status: 'failed', reason: `超过单文件上限 (${fmtBytes(lim.maxBytes)})` });
        continue;
      }
      const need = f.size * lim.mult + 16 * 1024 * 1024;
      if (freeBytes > 0 && freeBytes < need) {
        failedNames.push(f.name);
        outcomes.push({ name: f.name, status: 'failed', reason: `空间不足（需 ${fmtBytes(need)}，剩余 ${fmtBytes(freeBytes)}）` });
        continue;
      }
      const label = arr.length > 1 ? `(${i + 1}/${arr.length}) ${f.name}` : f.name;
      try {
        await xhrPost(
          '/api/books?target=legado&autoImport=0&filename=' + encodeURIComponent(f.name),
          f,
          'bookProgWrap', 'bookProgName', 'bookProgPct', 'bookProgBar',
          { displayName: label, headers: { 'X-File-Size': String(f.size) } }
        );
        uploadedCount++;
        uploadedNames.push(f.name);
      } catch (e) {
        failedNames.push(f.name);
        outcomes.push({ name: f.name, status: 'failed', reason: e?.message || '上传失败' });
      }
    }

    if (uploadedCount > 0) {
      wrap.classList.add('is-open');
      trackEl.classList.add('is-indeterminate');
      nameEl.textContent = `正在解析入书架 (${uploadedCount} 本)，请稍候…`;
      pctEl.textContent = '解析中…';
      barEl.style.width = '100%';

      let importRes = null;
      S.inboxImporting = true;
      syncRunningLockUI(isLegadoLocked());
      try {
        const r = await fetch('/api/books/import', { method: 'POST' });
        importRes = await r.json().catch(() => ({}));
      } catch {} finally {
        S.inboxImporting = false;
      }

      trackEl.classList.remove('is-indeterminate');
      wrap.classList.remove('is-open');

      if (importRes?.items?.length) {
        importRes.items.forEach(it => outcomes.push(it));
      } else if (importRes && importRes.autoImported) {
        const st = (importRes.importedCount || 0) === 0 && (importRes.unchangedCount || 0) > 0 ? 'unchanged' : 'imported';
        uploadedNames.forEach(nm => outcomes.push({ name: nm, status: st }));
      } else {
        const rs = importRes?.fallbackReason || '已放入待导入书箱';
        uploadedNames.forEach(nm => outcomes.push({ name: nm, status: 'pending', reason: rs }));
      }

      const warnEl = document.getElementById('inboxWarn');
      if (importRes && importRes.autoImported) {
        warnEl.classList.remove('is-open');
        const failSuffix = failedNames.length ? `（${failedNames.length} 本失败）` : '';
        if ((importRes.importedCount || 0) > 0) {
          toast(`已自动解析并加入书架 (${importRes.importedCount} 本)${failSuffix}`, failedNames.length ? 'warn' : 'ok');
        } else if ((importRes.unchangedCount || 0) > 0) {
          toast(`书籍已在书架中（无需重复导入）${failSuffix}`, failedNames.length ? 'warn' : 'ok');
        } else {
          toast(`已自动解析并加入书架${failSuffix}`, failedNames.length ? 'warn' : 'ok');
        }
      } else {
        const reason = importRes?.fallbackReason || '自动解析失败，请在开源阅读手动点击「导入 → USB 导入」';
        document.getElementById('inboxWarnText').textContent = reason;
        warnEl.classList.add('is-open');
        let msg = reason;
        if (failedNames.length) {
          msg = (importRes?.importedCount || 0) > 0
            ? `${reason}（另 ${failedNames.length} 本未上传）`
            : `部分上传失败 (${failedNames.length} 本)，其余已放入书箱`;
        }
        toast(msg, 'warn');
      }
      if (arr.length > 1 || failedNames.length > 0 || importRes?.items?.length) {
        renderBookImportSummary(outcomes);
      }
      await Promise.all([loadBooks(), refreshStatus()]);
    } else if (failedNames.length) {
      renderBookImportSummary(outcomes);
      toast(`${failedNames[0]}：${outcomes[0]?.reason || '上传失败'}`, 'err');
    }
  } finally {
    trackEl.classList.remove('is-indeterminate');
    wrap.classList.remove('is-open');
    S.isBusy = false;
    document.getElementById('bookInput').value = '';
  }
}

async function retryInboxImport() {
  if (S.isBusy) return;
  S.isBusy = true;
  S.inboxImporting = true;
  const btn = document.getElementById('retryImportBtn');
  if (btn) {
    btn.disabled = true;
    btn.innerHTML = '解析中…';
  }
  try {
    const r = await fetch('/api/books/import', { method: 'POST' });
    const d = await r.json();
    const warnEl = document.getElementById('inboxWarn');
    if (d.autoImported) {
      warnEl.classList.remove('is-open');
      if ((d.importedCount || 0) > 0) {
        toast(`已自动解析并加入书架 (${d.importedCount} 本)`, 'ok');
      } else if ((d.unchangedCount || 0) > 0) {
        toast('书籍已在书架中（无需重复导入）', 'ok');
      } else {
        toast('已自动解析并加入书架', 'ok');
      }
    } else {
      if (d.items?.length) renderBookImportSummary(d.items);
      let reason = d.fallbackReason || '自动解析失败，请在开源阅读手动点击「导入 → USB 导入」';
      if (!d.fallbackReason && ((d.importedCount || 0) > 0 || (d.unchangedCount || 0) > 0)) {
        reason = `已入架 ${(d.importedCount || 0) + (d.unchangedCount || 0)} 本，另有 ${d.failedCount || '部分'} 本解析失败并留在待导入书箱`;
      }
      const detailText = String(d.detail || '').trim();
      if (detailText && !detailText.startsWith('{') && !reason.includes(detailText) && reason.includes('可能因开源阅读版本更新')) {
        reason += `（${detailText}）`;
      }
      document.getElementById('inboxWarnText').textContent = reason;
      warnEl.classList.add('is-open');
      toast(reason, 'warn');
    }
    await Promise.all([loadBooks(), refreshStatus()]);
  } catch (e) { toast('请求失败: ' + e.message, 'err'); }
  finally {
    S.inboxImporting = false;
    S.isBusy = false;
    syncRunningLockUI(isLegadoLocked());
  }
}

function deleteBook(idx) {
  const it = S.inboxItems[idx];
  if (!it) return;
  openConfirm('删除待导入文件', `确定要删除「${it.name}」吗？`, '删除', true, async () => {
    const r = await fetch(`/api/books?target=legado&name=${encodeURIComponent(it.name)}`, { method: 'DELETE' });
    const d = await r.json();
    if (d.ok) { toast('已删除 ' + it.name); loadBooks(); refreshStatus(); }
    else toast(d.error || '删除失败', 'err');
  });
}

/* Sources & Pagination */
function pickSourceFile() {
  S.srcMode = 'merge';
  document.getElementById('srcInput')?.click();
}
function setSourceBatchMode(on) {
  S.srcBatchMode = !!on;
  const toggleBtn = document.getElementById('srcBatchToggleBtn');
  const importBtn = document.getElementById('srcImportBtn');
  const batchBar = document.getElementById('srcBatchBar');
  if (toggleBtn) {
    toggleBtn.textContent = S.srcBatchMode ? '完成' : '批量';
    toggleBtn.classList.toggle('is-active', S.srcBatchMode);
    toggleBtn.setAttribute('aria-pressed', S.srcBatchMode ? 'true' : 'false');
  }
  if (importBtn) importBtn.hidden = S.srcBatchMode;
  if (batchBar) batchBar.hidden = !S.srcBatchMode;
}
function toggleSourceBatchMode() {
  closeSrcRowMenu();
  setSourceBatchMode(!S.srcBatchMode);
}
function syncSourceGroupSelect() {
  const wrap = document.getElementById('srcGroupFilter');
  const prev = getCSelectValue('srcGroupFilter');
  const groups = Array.from(new Set(S.sources.map(it => (it.group || '').trim()).filter(Boolean))).sort();
  if (!groups.length) {
    wrap.style.display = 'none';
    setCSelectOptions('srcGroupFilter', [{ value: '', label: '全部' }], '', onSourceFilterChange);
    return;
  }
  wrap.style.display = 'inline-flex';
  const opts = [{ value: '', label: '全部' }].concat(groups.map(g => ({ value: g, label: g })));
  setCSelectOptions('srcGroupFilter', opts, prev, onSourceFilterChange);
}
function setSourceStatusFilter(mode, idx) {
  S.srcFilter = mode;
  document.querySelectorAll('#srcFilterSeg button').forEach((b, i) => {
    const active = i === idx;
    b.classList.toggle('active', active);
    b.setAttribute('aria-selected', active ? 'true' : 'false');
  });
  onSourceFilterChange();
}
function onSourceSearchInput() {
  syncClearBtn('srcSearch', 'srcSearchClear');
  onSourceFilterChange();
}
function clearSourceSearch() {
  const inp = document.getElementById('srcSearch');
  if (!inp) return;
  inp.value = '';
  syncClearBtn('srcSearch', 'srcSearchClear');
  onSourceFilterChange();
  inp.focus();
}
function onSourceFilterChange() {
  S.srcVisibleCount = 30;
  closeSrcRowMenu();
  renderSources();
}
function loadMoreSources() {
  S.srcVisibleCount = (S.srcVisibleCount || 30) + 30;
  closeSrcRowMenu();
  renderSources();
}
function formatSourceSubText(it) {
  const parts = [];
  if (it.group) parts.push(it.group);
  const raw = it.url || it.source || '';
  if (raw) {
    try {
      const host = new URL(raw).hostname.replace(/^www\./i, '');
      parts.push(host || raw);
    } catch (_) {
      parts.push(raw);
    }
  }
  return parts.join(' · ') || '无链接';
}

function updateSourceCountText() {
  const en = S.sources.filter(x => x.enabled).length;
  const el = document.getElementById('srcListCount');
  if (el) el.textContent = S.sources.length ? `(${en}/${S.sources.length})` : '';
}

function openSourcesManageModal() {
  closePopovers();
  S.srcVisibleCount = 30;
  setSourceBatchMode(false);
  openModal('sourcesManageModal');
  loadSources(false);
}

function closeSourcesManageModal() {
  setSourceBatchMode(false);
  closeSrcRowMenu();
  closeAllCSelects();
  closeModal('sourcesManageModal');
  if (typeof BS !== 'undefined' && !BS.sourcesLoaded && typeof loadSearchSources === 'function') {
    loadSearchSources(false);
  }
}

function updateSourceSizeWarning(msg) {
  const warn = document.getElementById('srcSizeWarn');
  const txt = document.getElementById('srcSizeWarnText');
  if (!warn || !txt) return;
  if (msg) {
    txt.textContent = msg;
    warn.classList.add('is-open');
  } else {
    warn.classList.remove('is-open');
  }
}

async function loadSources(showToast) {
  if (S.sourcesLoading) return;
  S.sourcesLoading = true;
  const refBtn = document.getElementById('srcRefreshBtn');
  if (refBtn) {
    refBtn.disabled = true;
    refBtn.classList.add('is-spinning');
  }
  try {
    const r = await fetch('/api/sources', { cache: 'no-store' }).catch(() => null);
    if (!r) return;
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok) {
      if (r.status === 409 && d.code === 'legado_running') refreshStatus();
      if (showToast) toast(d.error || '读取书源失败', 'err');
      return;
    }
    S.sources = Array.isArray(d.items) ? d.items : [];
    S.sourcesBacking = d.backing || '';
    S.sourcesHasInboxFile = !!d.hasInboxFile;
    S.sourcesLocked = !!d.locked;

    const noteEl = document.getElementById('srcBackingNote');
    if (noteEl) {
      if (d.backing === 'inbox' && S.sources.length > 0) {
        noteEl.textContent = '暂存书源，点底部「导入书源」可同步至开源阅读';
        noteEl.style.display = 'block';
      } else {
        noteEl.textContent = '';
        noteEl.style.display = 'none';
      }
    }

    updateSourceSizeWarning(d.sizeWarning || '');
    updateSourceCountText();
    syncSourceGroupSelect();
    renderSources();
    syncSourcesRunningUI(isLegadoLocked());

    if (d.backing === 'worker' && typeof bsSyncFromManageSources === 'function') {
      bsSyncFromManageSources(S.sources);
    }
    if (d.guardNotice && showToast) {
      toast(d.guardNotice, 'warn');
    } else if (showToast) {
      const en = S.sources.filter(x => x.enabled).length;
      toast(`已刷新书源（${en}/${S.sources.length} 条启用）`, 'ok');
    }
    return true;
  } finally {
    S.sourcesLoading = false;
    if (refBtn) {
      refBtn.disabled = false;
      refBtn.classList.remove('is-spinning');
    }
  }
}

function getFilteredSources() {
  const q = (document.getElementById('srcSearch').value || '').trim().toLowerCase();
  const grp = getCSelectValue('srcGroupFilter') || '';
  return S.sources.filter(it => {
    if (S.srcFilter === 'enabled' && !it.enabled) return false;
    if (S.srcFilter === 'disabled' && it.enabled) return false;
    if (grp && (it.group || '').trim() !== grp) return false;
    if (!q) return true;
    return (it.name || '').toLowerCase().includes(q)
      || (it.group || '').toLowerCase().includes(q)
      || (it.url || '').toLowerCase().includes(q);
  });
}

function promptStopLegadoForSources() {
  openConfirm(
    '退出开源阅读',
    '开源阅读运行中，删除书源需先退出开源阅读。是否立即退出？',
    '退出开源阅读',
    false,
    () => stopLegadoApp()
  );
}

function openSrcRowMenu(index, btn, e) {
  if (e) e.stopPropagation();
  const menu = document.getElementById('srcRowMenu');
  const card = menu?.closest('.sources-modal-card');
  if (!menu || !card || !btn) return;
  if (S.srcRowMenuIndex === index && menu.classList.contains('is-open')) {
    closeSrcRowMenu();
    return;
  }
  closeAllCSelects();
  closeSrcRowMenu();

  const is060 = isLegadoVersion060Plus();
  const pulseIc = '<svg class="ic ic-xs" viewBox="0 0 24 24"><polyline points="22 12 18 12 15 20 9 4 6 12 2 12"/></svg>';
  const copyIc = '<svg class="ic ic-xs" viewBox="0 0 24 24"><rect x="9" y="9" width="12" height="12" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/></svg>';
  const trashIc = '<svg class="ic ic-xs" viewBox="0 0 24 24"><polyline points="3 6 5 6 21 6"/><path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/></svg>';
  menu.innerHTML = `
    ${is060 ? `<button type="button" class="popover-item" onclick="closeSrcRowMenu();testSingleSource(${index})">${pulseIc}<span>测活</span></button>` : ''}
    <button type="button" class="popover-item" onclick="closeSrcRowMenu();copySourceUrl(${index})">${copyIc}<span>复制链接</span></button>
    ${is060 ? `<div class="popover-sep"></div><button type="button" class="popover-item danger" onclick="closeSrcRowMenu();deleteSingleSource(${index})">${trashIc}<span>删除</span></button>` : ''}
  `;
  S.srcRowMenuIndex = index;
  btn.classList.add('is-open');
  menu.classList.add('is-open');

  const cardRect = card.getBoundingClientRect();
  const btnRect = btn.getBoundingClientRect();
  const menuW = menu.offsetWidth || 138;
  const menuH = menu.offsetHeight || 120;
  let left = btnRect.right - cardRect.left - menuW;
  left = Math.max(12, Math.min(cardRect.width - menuW - 12, left));
  let top = btnRect.bottom - cardRect.top + 6;
  const footH = card.querySelector('.src-modal-foot')?.offsetHeight || 70;
  if (top + menuH > cardRect.height - footH - 8) {
    top = Math.max(52, btnRect.top - cardRect.top - menuH - 6);
  }
  menu.style.left = `${left}px`;
  menu.style.top = `${top}px`;
}

function renderSources() {
  const list = getFilteredSources();
  const box = document.getElementById('sourcesList');
  const moreWrap = document.getElementById('srcLoadMoreWrap');
  const moreBtn = document.getElementById('srcLoadMoreBtn');
  const toggleBtn = document.getElementById('srcBatchToggleBtn');
  const enBtn = document.getElementById('srcBatchEnBtn');
  const disBtn = document.getElementById('srcBatchDisBtn');
  const delBtn = document.getElementById('srcBatchDelBtn');
  const is060 = isLegadoVersion060Plus();
  if (toggleBtn) toggleBtn.hidden = !list.length;
  if (!list.length && S.srcBatchMode) setSourceBatchMode(false);
  if (delBtn) delBtn.hidden = !is060;
  if (list.length > 0) {
    if (enBtn) enBtn.setAttribute('aria-label', `全部启用当前筛选 (${list.length} 条)`);
    if (disBtn) disBtn.setAttribute('aria-label', `全部禁用当前筛选 (${list.length} 条)`);
    if (delBtn) delBtn.setAttribute('aria-label', `删除当前筛选 (${list.length} 条)`);
  }
  const importBtn = document.getElementById('srcImportBtn');
  const batchBar = document.getElementById('srcBatchBar');
  if (importBtn) importBtn.hidden = !!S.srcBatchMode;
  if (batchBar) batchBar.hidden = !S.srcBatchMode;

  if (!list.length) {
    box.innerHTML = S.sources.length ? '<div class="empty">没有符合筛选条件的书源</div>' : '';
    if (moreWrap) moreWrap.hidden = true;
    return;
  }

  const limit = S.srcVisibleCount || 30;
  const slice = list.slice(0, limit);
  const remain = list.length - slice.length;
  if (moreWrap && moreBtn) {
    moreWrap.hidden = remain <= 0;
    if (remain > 0) moreBtn.textContent = `加载更多（剩余 ${remain} 条）`;
  }

  const moreIc = '<svg class="ic ic-sm" viewBox="0 0 24 24"><circle cx="5" cy="12" r="1.4" fill="currentColor" stroke="none"/><circle cx="12" cy="12" r="1.4" fill="currentColor" stroke="none"/><circle cx="19" cy="12" r="1.4" fill="currentColor" stroke="none"/></svg>';
  box.innerHTML = slice.map(it => {
    const subText = formatSourceSubText(it);
    const fullLink = it.url || it.source || subText;
    const swTitle = it.enabled ? '已启用，点击禁用' : '已禁用，点击启用';
    const st = (S.srcTestStatus || {})[it.index];
    const stMark = st === 'ok' ? '<span class="src-mark is-ok">可用</span>'
      : st === 'err' ? '<span class="src-mark is-err">失败</span>'
      : st === 'busy' ? '<span class="src-mark is-busy">测活中</span>' : '';
    return `<div class="src-row">
      <div class="src-main">
        <div class="src-top">
          <div class="list-name">${esc(it.name || fullLink)}</div>
          ${it.hasReview ? '<span class="src-mark">章评</span>' : ''}
          ${stMark}
        </div>
        <div class="src-sub" onclick="copySourceUrl(${it.index})" title="${esc(fullLink)}">${esc(subText)}</div>
      </div>
      <div class="row-actions">
        <button type="button" class="src-row-more" title="书源操作" aria-label="书源操作" onclick="openSrcRowMenu(${it.index}, this, event)">${moreIc}</button>
        <button class="switch${it.enabled ? ' is-on' : ''}" role="switch" aria-checked="${it.enabled ? 'true' : 'false'}" title="${swTitle}" onclick="toggleSourceEnabled(${it.index})"></button>
      </div>
    </div>`;
  }).join('');
}

function copySourceUrl(index) {
  const it = S.sources.find(x => x.index === index);
  const linkTxt = it && (it.url || it.source);
  if (!linkTxt) return;
  copyText(linkTxt, '已复制书源链接');
}

function formatSourceImportToast(d) {
  const skipTxt = (d.skipped || 0) > 0 ? `，跳过 ${d.skipped} 条无效项` : '';
  const protTxt = (d.protected || 0) > 0 ? `，保留本机修改 ${d.protected} 条` : '';
  if (d.autoImported) {
    return {
      msg: `已合并保存并入库开源阅读（新增 ${d.added} / 更新 ${d.updated}${protTxt}${skipTxt}）`,
      kind: d.sizeWarning ? 'warn' : 'ok',
    };
  }
  const reason = d.fallbackReason || '请在开源阅读「搜书 → 书源管理 → 导入书源」手动导入';
  return {
    msg: `已暂存 ${d.total} 条${skipTxt}，${reason}`,
    kind: 'warn',
  };
}

async function syncSourcesToLegado() {
  if (S.isBusy) return;
  S.isBusy = true;
  try {
    const r = await fetch('/api/sources/import', { method: 'POST' });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json();
    if (!r.ok || !d.ok) throw new Error(d.error || '同步失败');
    if (d.autoImported) {
      if (typeof bsInvalidateSearchSources === 'function') bsInvalidateSearchSources();
      const wi = d.workerImport || {};
      const stats = [];
      if (wi.importedCount > 0) stats.push(`新增 ${wi.importedCount}`);
      if (wi.updatedCount > 0) stats.push(`更新 ${wi.updatedCount}`);
      if (wi.totalCount > 0) stats.push(`库内共 ${wi.totalCount} 条`);
      const suffix = stats.length ? `（${stats.join('，')}）` : '';
      toast(`已同步入库到开源阅读${suffix}`, 'ok');
      loadSources(false);
      refreshStatus();
    } else {
      toast(d.fallbackReason || '未能自动同步，请在开源阅读手动导入', 'warn');
    }
  } catch (e) {
    toast(e.message, 'err');
  } finally {
    S.isBusy = false;
  }
}

async function toggleSourceEnabled(index) {
  const it = S.sources.find(x => x.index === index);
  if (!it) return;
  const nextEnabled = !it.enabled;
  try {
    const r = await fetch('/api/sources', {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        source: it.source || '',
        index: it.index,
        url: it.url || '',
        enabled: nextEnabled,
      })
    });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok) {
      if (r.status === 409 && (d.code === 'low_memory' || d.code === 'legado_import_busy')) {
        toast(d.error || '当前暂不可操作，请稍后再试', 'warn');
        return;
      }
      if (r.status === 409 && d.code === 'legado_running') refreshStatus();
      throw new Error(d.error || '切换失败');
    }
    it.enabled = nextEnabled;
    if (d.backing === 'worker' || d.autoImported) {
      if ((d.backing === 'worker' || S.sourcesBacking === 'worker') && typeof bsSyncFromManageSources === 'function') {
        bsSyncFromManageSources(S.sources);
      } else if (typeof bsInvalidateSearchSources === 'function') {
        bsInvalidateSearchSources();
      }
      toast((it.name || '书源') + (nextEnabled ? ' 已启用' : ' 已禁用'), 'ok');
    } else if (d.fallbackReason) {
      toast((it.name || '书源') + (nextEnabled ? ' 已启用（仅写入暂存文件）：' : ' 已禁用（仅写入暂存文件）：') + d.fallbackReason, 'warn');
    } else {
      toast((it.name || '书源') + (nextEnabled ? ' 已启用' : ' 已禁用'), 'ok');
    }
    updateSourceCountText();
    renderSources();
    refreshStatus();
  } catch (e) {
    toast(e.message, 'err');
  }
}

async function handleSourceFile(files) {
  if (!files?.length || S.isBusy) return;
  S.isBusy = true;
  try {
    const fd = new FormData(); fd.append('file', files[0]);
    const r = await fetch('/api/sources?mode=merge', { method: 'POST', body: fd });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json();
    if (!r.ok || !d.ok) throw new Error(d.error || '导入失败');
    const fb = formatSourceImportToast(d);
    toast(fb.msg, fb.kind);
    if (d.autoImported && typeof bsInvalidateSearchSources === 'function') bsInvalidateSearchSources();
    updateSourceSizeWarning(d.sizeWarning || '');
    S.srcPage = 1;
    loadSources(); refreshStatus();
  } catch (e) { toast(e.message, 'err'); }
  finally { S.isBusy = false; document.getElementById('srcInput').value = ''; }
}

function syncSrcSubscribeVisibility() {
  const wrap = document.getElementById('srcSubscribeWrap');
  const chk = document.getElementById('srcSubscribeCheck');
  const val = (document.getElementById('srcTextInput')?.value || '').trim();
  const show = isLegadoVersion070Plus() && /^https?:\/\/\S+$/i.test(val);
  if (wrap) wrap.style.display = show ? 'flex' : 'none';
  if (!show && chk) chk.checked = false;
}
function openSrcTextModal() {
  syncSrcSubscribeVisibility();
  openModal('srcTextModal');
  setTimeout(() => document.getElementById('srcTextInput')?.focus(), 80);
}
async function submitSrcTextImport() {
  if (S.isBusy) return;
  const val = (document.getElementById('srcTextInput').value || '').trim();
  if (!val) { toast('请先输入书源 JSON 文本或订阅链接', 'warn'); return; }
  const btn = document.getElementById('srcTextOkBtn');
  btn.disabled = true;
  btn.textContent = '导入中…';
  S.isBusy = true;
  try {
    const isUrl = /^https?:\/\/\S+$/i.test(val);
    const subscribe = isUrl && isLegadoVersion070Plus() && !!document.getElementById('srcSubscribeCheck')?.checked;
    const payload = isUrl ? { url: val, mode: 'merge', subscribe } : { rawJson: val, mode: 'merge' };
    const r = await fetch('/api/sources', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload)
    });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json();
    if (!r.ok || !d.ok) throw new Error(d.error || '导入失败');
    closeModal('srcTextModal');
    document.getElementById('srcTextInput').value = '';
    const fb = formatSourceImportToast(d);
    toast(fb.msg, fb.kind);
    if (d.autoImported && typeof bsInvalidateSearchSources === 'function') bsInvalidateSearchSources();
    updateSourceSizeWarning(d.sizeWarning || '');
    S.srcPage = 1;
    loadSources(); refreshStatus();
  } catch (e) {
    toast(e.message, 'err');
  } finally {
    S.isBusy = false;
    btn.disabled = false;
    btn.textContent = '导入';
  }
}

async function testSingleSource(index, btn) {
  const it = S.sources.find(x => x.index === index);
  const src = it && (it.source || it.url);
  if (!src || S.isBusy) return;
  if (!S.srcTestStatus) S.srcTestStatus = {};
  S.srcTestStatus[index] = 'busy';
  renderSources();
  try {
    const r = await fetch('/api/sources/test', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ source: src, key: '凡人修仙传' })
    });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok) throw new Error(d.error || '测活失败');
    if (d.passed) {
      S.srcTestStatus[index] = 'ok';
      toast(`「${it.name || src}」测活通过`, 'ok');
    } else {
      S.srcTestStatus[index] = 'err';
      toast(`「${it.name || src}」测活未通过${d.failure ? '：' + d.failure : ''}`, 'warn', 4200);
    }
  } catch (e) {
    delete S.srcTestStatus[index];
    toast(e.message || '测活失败', 'err');
  } finally {
    renderSources();
  }
}

function deleteSingleSource(index) {
  const it = S.sources.find(x => x.index === index);
  if (!it || S.isBusy) return;
  const src = it.source || it.url || '';
  if (!src) return;
  if (isLegadoLocked()) {
    promptStopLegadoForSources();
    return;
  }
  openConfirm('删除书源', `确定从开源阅读永久删除书源「${it.name || src}」吗？`, '删除', true, async () => {
    S.isBusy = true;
    try {
      const r = await fetch('/api/sources/batch', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ action: 'delete', sources: [src], indices: [it.index] })
      });
      if (r.status === 401) { showAuthGate(); return; }
      const d = await r.json().catch(() => ({}));
      if (!r.ok || !d.ok) throw new Error(d.error || '删除失败');
      if (typeof bsInvalidateSearchSources === 'function') bsInvalidateSearchSources();
      toast('已删除书源', 'ok');
      loadSources(true); refreshStatus();
    } catch (e) {
      toast(e.message || '删除失败', 'err');
    } finally {
      S.isBusy = false;
    }
  });
}

async function runSourceBatch(action) {
  if (action !== 'enable' && action !== 'disable' && action !== 'delete') return;
  const list = getFilteredSources();
  if (!list.length || S.isBusy) return;
  if (action === 'delete') {
    if (isLegadoLocked()) {
      promptStopLegadoForSources();
      return;
    }
    const sources = list.map(x => x.source || x.url || '').filter(Boolean);
    const indices = list.map(x => x.index);
    if (!sources.length) return;
    openConfirm('批量删除书源', `确定从开源阅读删除当前筛选的 ${list.length} 条书源吗？`, '删除', true, async () => {
      S.isBusy = true;
      try {
        const r = await fetch('/api/sources/batch', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ action: 'delete', sources, indices })
        });
        if (r.status === 401) { showAuthGate(); return; }
        const d = await r.json().catch(() => ({}));
        if (!r.ok || !d.ok) {
          if (r.status === 409 && d.code === 'legado_running') refreshStatus();
          throw new Error(d.error || '批量删除失败');
        }
        if (typeof bsInvalidateSearchSources === 'function') bsInvalidateSearchSources();
        toast(`已删除 ${d.affected} 条书源`, d.failed > 0 ? 'warn' : 'ok');
        setSourceBatchMode(false);
        loadSources(true); refreshStatus();
      } catch (e) {
        toast(e.message || '批量删除失败', 'err');
      } finally {
        S.isBusy = false;
      }
    });
    return;
  }
  const wantEnabled = action === 'enable';
  const targets = list.filter(x => !!x.enabled !== wantEnabled);
  if (!targets.length) {
    toast(wantEnabled ? '当前筛选的书源均已启用' : '当前筛选的书源均已禁用', 'ok');
    return;
  }
  const sources = targets.map(x => x.source || x.url || '').filter(Boolean);
  const indices = targets.map(x => x.index);
  S.isBusy = true;
  try {
    const r = await fetch('/api/sources/batch', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ action, sources, indices })
    });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok) {
      if (r.status === 409 && (d.code === 'low_memory' || d.code === 'legado_import_busy')) {
        toast(d.error || '当前暂不可操作，请稍后再试', 'warn');
        return;
      }
      if (r.status === 409 && d.code === 'legado_running') refreshStatus();
      throw new Error(d.error || '批量操作失败');
    }
    const verb = wantEnabled ? '启用' : '禁用';
    if (d.backing === 'worker' || d.autoImported) {
      if (typeof bsInvalidateSearchSources === 'function') bsInvalidateSearchSources();
      const failNote = d.failed > 0 ? `，${d.failed} 条失败` : '';
      toast(`已批量${verb} ${d.affected} 条书源${failNote}`, d.failed > 0 ? 'warn' : 'ok');
    } else if (d.fallbackReason) {
      toast(`已批量${verb} ${d.affected} 条（仅写入暂存文件）：${d.fallbackReason}`, 'warn');
    } else {
      toast(`已批量${verb} ${d.affected} 条书源`, 'ok');
    }
    setSourceBatchMode(false);
    loadSources(); refreshStatus();
  } catch (e) {
    toast(e.message, 'err');
  } finally {
    S.isBusy = false;
  }
}

/* LegadoBox Self-Update */
function formatReleaseNotes(raw) {
  const lines = String(raw || '').replace(/\r\n/g, '\n').split('\n');
  const inline = (s) => esc(s)
    .replace(/`([^`]+)`/g, '<code>$1</code>')
    .replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>');
  const out = [];
  for (const line of lines) {
    const t = line.trim();
    if (!t) continue;
    let m = t.match(/^#{1,6}\s+(.+)$/);
    if (m) { out.push(`<div class="rn-h">${inline(m[1])}</div>`); continue; }
    m = t.match(/^[-*+]\s+(.+)$/);
    if (m) { out.push(`<div class="rn-li">${inline(m[1])}</div>`); continue; }
    out.push(`<div class="rn-p">${inline(t)}</div>`);
  }
  return out.join('');
}

function availableReleaseVersion(d, installed = true) {
  if (!d?.downloadUrl || (installed && !d.hasUpdate)) return '';
  return String(d.latestVersion || '').trim().replace(/^v/i, '');
}

function renderUpdateActions(prefix, d, installed = true) {
  const next = document.getElementById(prefix + 'NextVer');
  const row = next.closest('.release-row');
  const version = availableReleaseVersion(d, installed);
  const ready = !!version;
  row.classList.toggle('has-update', ready);
  next.hidden = !ready;
  next.textContent = ready ? 'v' + version : '';
  row.querySelector('.release-link').hidden = !installed && !ready;
  row.querySelector('.chip').style.display = installed && d?.latestVersion && !d.hasUpdate ? 'inline-flex' : 'none';
  document.getElementById(prefix + 'CheckBtn').style.display = ready ? 'none' : 'inline-flex';
  document.getElementById(prefix + 'RemoteBtn').style.display = ready ? 'inline-flex' : 'none';
  return version;
}

function applySelfUpdateResult(d, showToast) {
  const navDot = document.getElementById('navUpdateDot');
  const setDot = document.getElementById('settingsTabDot');
  const setBanner = document.getElementById('settingsUpdateBanner');
  const setBannerText = document.getElementById('settingsUpdateBannerText');

  S.selfUpdateInfo = d || null;
  const version = renderUpdateActions('self', d);
  if (navDot) navDot.classList.toggle('is-on', !!version);
  if (setDot) setDot.classList.toggle('is-on', !!version);
  if (setBanner) setBanner.style.display = version ? 'flex' : 'none';
  if (setBannerText && version) setBannerText.textContent = `LegadoBox 有新版本 v${version}`;
  if (!version && showToast && d) toast(d.message || '当前已是最新版本', d.hasUpdate ? 'warn' : 'ok');
}

async function checkSelfUpdate() {
  const checkBtn = document.getElementById('selfCheckBtn');
  const recheckBtn = document.getElementById('selfRecheckBtn');
  const remoteBtn = document.getElementById('selfRemoteBtn');

  S.selfUpdateManualChecking = true;
  checkBtn.disabled = true;
  checkBtn.textContent = remoteBtn.textContent = '检查中…';
  recheckBtn.disabled = true;
  recheckBtn.classList.add('is-spinning');
  remoteBtn.disabled = true;
  try {
    const r = await fetch('/api/self-update/check', { cache: 'no-store' });
    const d = await r.json();
    if (!r.ok || !d.ok) throw new Error(d.error || '检查更新失败');
    applySelfUpdateResult(d, true);
  } catch (e) {
    toast(e.message, 'err');
  } finally {
    S.selfUpdateManualChecking = false;
    checkBtn.disabled = false;
    checkBtn.textContent = '检查更新';
    remoteBtn.textContent = '立即更新';
    recheckBtn.disabled = false;
    recheckBtn.classList.remove('is-spinning');
    remoteBtn.disabled = false;
  }
}

async function runRemoteSelfUpdate() {
  if (S.isBusy || !S.selfUpdateInfo?.downloadUrl) return;
  const info = S.selfUpdateInfo;
  openConfirm('在线更新 LegadoBox', `确定更新到 v${info.latestVersion} 吗？更新后服务会自动重启（约 3~5 秒）。`, '立即更新', false, async () => {
    S.isBusy = true;
    const btn = document.getElementById('selfRemoteBtn');
    const recheckBtn = document.getElementById('selfRecheckBtn');
    const uploadBtn = document.getElementById('selfUploadBtn');
    const wrap = document.getElementById('selfUpProgWrap');
    const track = document.getElementById('selfUpProgTrack');
    btn.disabled = true;
    recheckBtn.disabled = true;
    if (uploadBtn) uploadBtn.disabled = true;
    wrap.classList.add('is-open');
    track.classList.add('is-indeterminate');
    document.getElementById('selfUpProgName').textContent = '正在从加速源下载并校验…';
    document.getElementById('selfUpProgPct').textContent = '进行中';
    try {
      const r = await fetch('/api/self-update/remote', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ url: info.downloadUrl, sha256: info.expectedSha256 || '' })
      });
      const d = await r.json();
      if (!r.ok || !d.ok) throw new Error(d.error || '更新失败');
      toast(d.message || '更新成功，正在重启服务…', 'ok');
      waitForSelfRestart(S.status?.bootId || '', { forceReload: true, prevVersion: S.status?.version || '' });
    } catch (e) {
      toast(e.message, 'err');
      btn.disabled = false;
      recheckBtn.disabled = false;
      if (uploadBtn) uploadBtn.disabled = false;
    } finally {
      S.isBusy = false;
      track.classList.remove('is-indeterminate');
      wrap.classList.remove('is-open');
    }
  });
}

function waitForSelfRestart(prevBootId, opts = {}) {
  stopPolling();
  S.restarting = true;
  connLog('waitForSelfRestart start');
  const prev = prevBootId || S.status?.bootId || '';
  const forceReload = !!opts.forceReload;
  const prevVersion = opts.prevVersion || S.status?.version || '';
  let sawDisconnect = false;
  let tries = 0;
  let cancelled = false;
  document.getElementById('connDot').classList.add('warn');
  document.getElementById('connText').textContent = '重启中';

  const scheduleNext = (delayMs) => {
    if (cancelled) return;
    setTimeout(probeOnce, delayMs);
  };

  const probeOnce = async () => {
    if (cancelled) return;
    tries++;
    if (tries > 60) {
      cancelled = true;
      S.restarting = false;
      toast('重启耗时较长，请稍后手动刷新', 'warn');
      return;
    }
    const ctrl = typeof AbortController === 'function' ? new AbortController() : null;
    const abortTimer = ctrl ? setTimeout(() => ctrl.abort(), 1000) : null;
    try {
      let r = await fetch('/api/health', {
        cache: 'no-store',
        signal: ctrl ? ctrl.signal : undefined
      });
      if (r.status === 404) {
        r = await fetch('/api/status?passive=1', {
          cache: 'no-store',
          signal: ctrl ? ctrl.signal : undefined
        });
      }
      if (r.status === 401) {
        cancelled = true;
        location.reload();
        return;
      }
      if (r.ok) {
        const d = await r.json().catch(() => null);
        if (_pageDeviceId && d?.deviceId && d.deviceId !== _pageDeviceId) {
          cancelled = true;
          S.restarting = false;
          markStatusOffline();
          return;
        }
        const booted = (prev && d?.bootId && d.bootId !== prev) || (sawDisconnect && (!prev || !d?.bootId)) || (!prev && tries >= 3);
        if (booted) {
          cancelled = true;
          const versionChanged = !!(prevVersion && d?.version && d.version !== prevVersion);
          if (forceReload || versionChanged) {
            location.reload();
            return;
          }
          S.restarting = false;
          S.online = true;
          await refreshStatus();
          startPolling();
          toast('服务已重启', 'ok');
          return;
        }
      }
    } catch {
      sawDisconnect = true;
    } finally {
      if (abortTimer) clearTimeout(abortTimer);
    }
    scheduleNext(350);
  };

  scheduleNext(350);
}

function handleSelfUpdateFile(file) {
  if (!file || S.isBusy) return;
  openConfirm('本地更新 LegadoBox', `确定使用「${file.name}」更新 LegadoBox 吗？更新后服务会自动重启（约 2~3 秒）。`, '立即更新', false, async () => {
    S.isBusy = true;
    const uploadBtn = document.getElementById('selfUploadBtn');
    if (uploadBtn) uploadBtn.disabled = true;
    try {
      const d = await xhrPost('/api/self-update', file, 'selfUpProgWrap', 'selfUpProgName', 'selfUpProgPct', 'selfUpProgBar', {
        trackId: 'selfUpProgTrack',
        parsingText: '正在校验并安装更新…'
      });
      toast(d.message || '更新成功，正在重启服务…', 'ok');
      waitForSelfRestart(S.status?.bootId || '', { forceReload: true, prevVersion: S.status?.version || '' });
    } catch (e) {
      toast(e.message, 'err');
      if (uploadBtn) uploadBtn.disabled = false;
    } finally {
      S.isBusy = false;
    }
  });
}

/* Legado Update, Rollback, Wallpapers, Fonts */
function setLegadoUpdateNote(text, kind = '') {
  const el = document.getElementById('upResultNote');
  if (!el) return;
  el.className = 'up-result-note';
  if (!text) {
    el.textContent = '';
    return;
  }
  el.textContent = text;
  el.classList.add('is-open');
  if (kind === 'ok') el.classList.add('is-ok');
  else if (kind === 'err') el.classList.add('is-err');
}
let _legadoUpdateXhr = null;
function cancelLegadoUpdateUpload() {
  if (_legadoUpdateXhr) {
    try { _legadoUpdateXhr.abort(); } catch {}
    _legadoUpdateXhr = null;
  }
}

async function pollLegadoUpdateJob(jobId) {
  const wrap = document.getElementById('upProgWrap');
  const nameEl = document.getElementById('upProgName');
  const pctEl = document.getElementById('upProgPct');
  const barEl = document.getElementById('upProgBar');
  const trackEl = document.getElementById('upProgTrack');
  if (trackEl) trackEl.classList.remove('is-indeterminate');
  if (wrap) wrap.classList.add('is-open');

  let failStreak = 0;
  while (true) {
    const ctrl = typeof AbortController === 'function' ? new AbortController() : null;
    const t = ctrl ? setTimeout(() => ctrl.abort(), 4000) : null;
    try {
      const r = await fetch('/api/update/status', {
        cache: 'no-store',
        signal: ctrl ? ctrl.signal : undefined
      });
      if (r.status === 401) { showAuthGate(); throw new Error('登录状态已过期，请重新验证'); }
      const d = await r.json().catch(() => ({}));
      if (!r.ok || !d.ok) throw new Error(d.error || '查询更新进度失败');
      failStreak = 0;
      const job = d.job;
      if (!job || (jobId && job.id !== jobId)) {
        throw new Error('更新任务状态已重置，请查看当前版本');
      }
      if (nameEl && job.detail) nameEl.textContent = job.detail;
      if (typeof job.progress === 'number') {
        const pct = Math.max(0, Math.min(100, job.progress));
        if (pctEl) pctEl.textContent = `${pct}%`;
        if (barEl) barEl.style.width = `${pct}%`;
      }
      if (job.status === 'done') {
        if (wrap) setTimeout(() => wrap.classList.remove('is-open'), 450);
        return job.result || {};
      }
      if (job.status === 'error') {
        if (wrap) wrap.classList.remove('is-open');
        throw new Error(job.error || job.detail || '更新失败');
      }
    } catch (e) {
      if (e && e.message && (
        e.message.includes('登录状态') || e.message.includes('更新任务') ||
        e.message.includes('校验') || e.message.includes('缺少') ||
        e.message.includes('正在运行') || e.message.includes('失败') ||
        e.message.includes('CNB') || e.message.includes('空间不足') ||
        e.message.includes('超时') || e.message.includes('停滞') ||
        e.message.includes('无数据') || e.message.includes('不支持') ||
        e.message.includes('压缩包')
      )) {
        if (wrap) wrap.classList.remove('is-open');
        throw e;
      }
      failStreak++;
      if (failStreak >= 3) {
        if (wrap) wrap.classList.remove('is-open');
        throw new Error('与 Kindle 失去连接（设备可能已休眠或断网），请唤醒 Kindle 后查看当前版本或重试');
      }
    } finally {
      if (t) clearTimeout(t);
    }
    await new Promise(res => setTimeout(res, 900));
  }
}

function syncLegadoMissingNotice(statusData) {
  const missing = !!(statusData && !String(statusData.legadoVersion || '').trim());
  const banner = document.getElementById('legadoMissingBanner');
  if (banner) banner.style.display = missing ? 'flex' : 'none';
  if (!missing) {
    S.legadoMissingAcknowledged = false;
    closeModal('legadoMissingModal');
    return;
  }
  const authOpen = document.getElementById('authGate')?.classList.contains('is-open');
  if (!authOpen && !S.legadoMissingAcknowledged && !S.legadoUpdating) {
    openModal('legadoMissingModal');
    if (!S.legadoRemote && !S.legadoRemoteChecking && !S.legadoRemoteError) {
      checkLegadoRemoteUpdate(false);
    }
  }
}

function renderLegadoRemoteUI() {
  const d = S.legadoRemote;
  const installed = !S.status || isLegadoInstalled();
  // Local installation can change the current version without a new remote check.
  if (d?.hasUpdate && d.latestVersion && S.status?.legadoVersion &&
      d.latestVersion.replace(/^v/i, '') === S.status.legadoVersion.replace(/^v/i, '')) {
    S.legadoRemote = { ...d, currentVersion: S.status.legadoVersion, installed: true, hasUpdate: false };
  }
  renderUpdateActions('up', S.legadoRemote, installed);
  const error = document.getElementById('upSourceError');
  error.classList.toggle('is-open', !!S.legadoRemoteError);
  if (S.legadoRemoteError) {
    error.textContent = '无法连接 CNB 下载源，可点右侧箭头选择「本地' + (installed ? '更新' : '安装') + '」。';
  }

  const modalOnlineBtn = document.getElementById('legadoMissingOnlineBtn');
  const modalGoBtn = document.getElementById('legadoMissingGoBtn');
  const bannerText = document.getElementById('legadoMissingBannerText');
  if (modalOnlineBtn && modalGoBtn) {
    if (!installed && d && d.downloadUrl) {
      modalOnlineBtn.style.display = 'inline-flex';
      modalOnlineBtn.disabled = !!S.legadoUpdating;
      modalOnlineBtn.textContent = `在线安装 v${String(d.latestVersion || '').replace(/^v/i, '')}`;
      modalGoBtn.classList.add('btn-soft');
      modalGoBtn.textContent = '或本地上传安装包';
    } else {
      modalOnlineBtn.style.display = 'none';
      modalGoBtn.classList.remove('btn-soft');
      modalGoBtn.textContent = '前往设置';
    }
  }
  if (bannerText && !installed) {
    if (d && d.downloadUrl) {
      bannerText.textContent = `未检测到开源阅读，可前往设置一键在线安装 v${String(d.latestVersion || '').replace(/^v/i, '')}`;
    } else if (S.legadoRemoteError) {
      bannerText.textContent = '未检测到开源阅读（CNB 暂不可达），请前往设置上传本地安装包';
    } else {
      bannerText.textContent = '未检测到开源阅读，请准备好安装包后前往设置上传安装';
    }
  }

  syncRunningLockUI(isLegadoLocked());
}

function promptStopLegadoForUpdate() {
  if (typeof closeUpdateMenu === 'function') closeUpdateMenu(false);
  openConfirm(
    '开源阅读运行中',
    '更新前需先退出 Kindle 上的开源阅读，是否现在退出？',
    '退出开源阅读',
    false,
    () => stopLegadoApp()
  );
}

function triggerLegadoLocalUpload() {
  if (isLegadoLocked()) {
    promptStopLegadoForUpdate();
    return;
  }
  if (S.legadoUpdating) return;
  if (typeof closeUpdateMenu === 'function') closeUpdateMenu(false);
  document.getElementById('upInput')?.click();
}

async function checkLegadoRemoteUpdate(force = false) {
  if (force && isLegadoLocked()) {
    promptStopLegadoForUpdate();
    return;
  }
  if (S.legadoRemoteChecking) return;
  if (!force && S.legadoRemote) {
    renderLegadoRemoteUI();
    return;
  }
  S.legadoRemoteChecking = true;
  if (force) S.legadoRemoteError = '';
  renderLegadoRemoteUI();
  try {
    const r = await fetch(force ? '/api/legado/remote-check?force=1' : '/api/legado/remote-check', { cache: 'no-store' });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok) throw new Error(d.error || '无法连接 CNB 下载源');
    S.legadoRemote = d;
    S.legadoRemoteError = '';
    if (force) {
      toast(d.message || '检查完成', d.hasUpdate ? 'warn' : 'ok');
    }
  } catch (e) {
    S.legadoRemote = null;
    S.legadoRemoteError = e?.message || '无法连接 CNB 下载源，请改用本地上传';
    if (force) {
      toast(S.legadoRemoteError, 'warn');
    }
  } finally {
    S.legadoRemoteChecking = false;
    renderLegadoRemoteUI();
  }
}

async function runRemoteLegadoUpdate() {
  if (S.isBusy || S.legadoUpdating || !S.legadoRemote?.downloadUrl) return;
  if (isLegadoLocked()) {
    promptStopLegadoForUpdate();
    return;
  }
  const info = S.legadoRemote;
  const installed = isLegadoInstalled();
  const fmtVer = (v) => (v && v !== 'none' && v !== 'unknown') ? ('v' + String(v).replace(/^v/i, '')) : v;
  const prevVer = (S.status?.legadoVersion || '').trim();
  const wrap = document.getElementById('upProgWrap');
  const nameEl = document.getElementById('upProgName');
  const pctEl = document.getElementById('upProgPct');
  const barEl = document.getElementById('upProgBar');
  const trackEl = document.getElementById('upProgTrack');
  const cancelBtn = document.getElementById('upCancelBtn');

  setLegadoUpdateNote('');
  S.isBusy = true;
  S.legadoUpdating = true;
  syncRunningLockUI(isLegadoLocked());
  if (cancelBtn) cancelBtn.style.display = 'none';
  if (wrap) wrap.classList.add('is-open');
  if (trackEl) trackEl.classList.remove('is-indeterminate');
  if (nameEl) nameEl.textContent = '正在连接 CNB 下载安装包…';
  if (pctEl) pctEl.textContent = '2%';
  if (barEl) barEl.style.width = '2%';

  try {
    const r = await fetch('/api/legado/remote-update?async=1', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        url: info.downloadUrl,
        sha256: info.expectedSha256 || '',
        assetSize: info.assetSize || 0
      })
    });
    if (r.status === 401) { showAuthGate(); throw new Error('登录状态已过期，请重新验证'); }
    const upRes = await r.json().catch(() => ({}));
    if (!r.ok || !upRes.ok) {
      throw new Error(upRes.error || (installed ? '在线更新失败' : '在线安装失败'));
    }
    const d = (upRes && upRes.async && upRes.job)
      ? await pollLegadoUpdateJob(upRes.job.id)
      : upRes;
    const extraNote = Array.isArray(d.newTopDirs) && d.newTopDirs.length
      ? `（含自动同步新增目录：${d.newTopDirs.join('、')}）`
      : '';
    const msg = ((d.oldVersion && d.oldVersion !== 'none')
      ? `更新完成：${fmtVer(d.oldVersion)} → ${fmtVer(d.newVersion)}（旧程序已轻量备份）`
      : `安装完成：${fmtVer(d.newVersion)}`) + extraNote;
    toast(msg, 'ok', 4200);
    setLegadoUpdateNote(msg, 'ok');
    S.legadoRemote = null;
    await refreshStatus();
    checkLegadoRemoteUpdate(false);
  } catch (e) {
    if (wrap) wrap.classList.remove('is-open');
    const errMsg = e?.message || (prevVer ? '在线更新失败' : '在线安装失败');
    toast(errMsg, 'err');
    setLegadoUpdateNote((prevVer ? '更新失败：' : '安装失败：') + errMsg + '（可改用本地上传）', 'err');
  } finally {
    S.legadoUpdating = false;
    S.isBusy = false;
    syncRunningLockUI(isLegadoLocked());
    renderLegadoRemoteUI();
  }
}

function startOnlineLegadoInstallFromModal() {
  if (!S.legadoRemote?.downloadUrl) return;
  S.legadoMissingAcknowledged = true;
  closeModal('legadoMissingModal');
  goToLegadoInstallEntry();
  setTimeout(() => runRemoteLegadoUpdate(), 260);
}

function goToLegadoInstallEntry() {
  switchTab(3);
  if (typeof setMgmtTab === 'function') setMgmtTab('settings', 2);
  setTimeout(() => {
    const el = document.getElementById('sysLegadoItem');
    if (!el) return;
    el.scrollIntoView({ behavior: 'smooth', block: 'center' });
    el.classList.remove('is-highlight-pulse');
    void el.offsetWidth;
    el.classList.add('is-highlight-pulse');
    setTimeout(() => el.classList.remove('is-highlight-pulse'), 2300);
  }, 220);
}

function ackLegadoMissingAndGo() {
  S.legadoMissingAcknowledged = true;
  closeModal('legadoMissingModal');
  goToLegadoInstallEntry();
}

async function handleUpdateFile(files) {
  if (!files?.length || S.isBusy) return;
  if (isLegadoLocked()) {
    toast('开源阅读运行中，请退出后再更新', 'warn');
    document.getElementById('upInput').value = '';
    return;
  }
  const fmtVer = (v) => (v && v !== 'none' && v !== 'unknown') ? ('v' + String(v).replace(/^v/i, '')) : v;
  const prevVer = (S.status?.legadoVersion || '').trim();
  const cancelBtn = document.getElementById('upCancelBtn');
  setLegadoUpdateNote('');
  S.isBusy = true;
  S.legadoUpdating = true;
  syncRunningLockUI(isLegadoLocked());
  try {
    toast('正在上传安装包…');
    if (cancelBtn) cancelBtn.style.display = 'inline-flex';
    const upRes = await xhrPost('/api/update?async=1', files[0], 'upProgWrap', 'upProgName', 'upProgPct', 'upProgBar', {
      trackId: 'upProgTrack',
      keepOpen: true,
      stallMs: 12000,
      parsingText: '正在准备解压安装包…',
      parsingLabel: '准备中…',
      onXhr: (x) => { _legadoUpdateXhr = x; },
      onUploadDone: () => {
        _legadoUpdateXhr = null;
        if (cancelBtn) cancelBtn.style.display = 'none';
      }
    });
    _legadoUpdateXhr = null;
    if (cancelBtn) cancelBtn.style.display = 'none';
    const d = (upRes && upRes.async && upRes.job)
      ? await pollLegadoUpdateJob(upRes.job.id)
      : upRes;
    const extraNote = Array.isArray(d.newTopDirs) && d.newTopDirs.length
      ? `（含自动同步新增目录：${d.newTopDirs.join('、')}）`
      : '';
    const msg = ((d.oldVersion && d.oldVersion !== 'none')
      ? `更新完成：${fmtVer(d.oldVersion)} → ${fmtVer(d.newVersion)}（旧程序已轻量备份）`
      : `安装完成：${fmtVer(d.newVersion)}`) + extraNote;
    toast(msg, 'ok', 4200);
    setLegadoUpdateNote(msg, 'ok');
    await refreshStatus();
  } catch (e) {
    if (e?.message === '网络连接中断') {
      await refreshStatus();
      const curVer = (S.status?.legadoVersion || '').trim();
      if (curVer && curVer !== prevVer) {
        const msg = (prevVer && prevVer !== 'none')
          ? `更新完成：${fmtVer(prevVer)} → ${fmtVer(curVer)}（旧程序已轻量备份）`
          : `安装完成：${fmtVer(curVer)}`;
        toast(msg, 'ok', 4200);
        setLegadoUpdateNote(msg, 'ok');
        return;
      }
    }
    const errMsg = e?.message || (prevVer ? '更新失败' : '安装失败');
    toast(errMsg, errMsg === '已取消上传' ? 'warn' : 'err');
    setLegadoUpdateNote((errMsg === '已取消上传' ? '' : (prevVer ? '更新失败：' : '安装失败：')) + errMsg, errMsg === '已取消上传' ? '' : 'err');
  } finally {
    _legadoUpdateXhr = null;
    if (cancelBtn) cancelBtn.style.display = 'none';
    S.legadoUpdating = false;
    S.isBusy = false;
    document.getElementById('upInput').value = '';
    syncRunningLockUI(isLegadoLocked());
  }
}
function syncLegadoStorageRow() {
  const row = document.getElementById('legadoStorageRow');
  if (!row) return;
  const show = isLegadoVersion070Plus();
  row.style.display = show ? '' : 'none';
  if (show && S.legadoStorage) {
    renderLegadoStorageModal();
  }
}

function showStoragePane(pane) {
  const overview = pane === 'overview';
  const marks = pane === 'marks';
  document.getElementById('stOverview').style.display = overview ? '' : 'none';
  document.getElementById('stCleanup').style.display = pane === 'cleanup' ? '' : 'none';
  document.getElementById('stMarks').style.display = marks ? '' : 'none';
  document.getElementById('stTitle').textContent = overview ? '存储与备份' : marks ? '检查旧标注' : '清理缓存与备份';
  document.getElementById('stBackBtn').style.display = overview ? 'none' : '';
  document.getElementById('legadoStorageChip').style.display = overview ? '' : 'none';
  document.querySelector('#legadoStorageModal .settings-modal-body').scrollTop = 0;
  if (marks) checkNativeMarks();
  if (pane === 'cleanup') renderStorageCleanup();
}

function renderStorageCleanup() {
  const st = S.legadoStorage;
  if (!st?.supported || document.getElementById('stCleanup').style.display === 'none') return;
  const disabled = st.legadoRunning || isLegadoLocked() || S.legadoStorageBusy || st.restorePending;
  function row(id, label, bytes, action, group) {
    const item = document.createElement('div');
    item.className = 'dict-pack-row';
    item.innerHTML = `<div class="dict-pack-info">
      <div class="dict-pack-title">${label}</div>
      <div class="dict-pack-meta">${fmtBytes(bytes || 0)}</div></div>`;
    const button = document.createElement('button');
    button.id = id;
    button.className = 'btn btn-soft btn-sm';
    button.textContent = '清理';
    button.setAttribute('aria-label', '清理' + label);
    button.disabled = !!disabled || (action === 'clear_backup' && !(st.backupClearable ?? st.backupReady));
    button.onclick = () => runLegadoStorageAction(action, group);
    item.appendChild(button);
    return item;
  }
  const cacheRows = document.getElementById('stCacheRows');
  cacheRows.textContent = '';
  cacheRows.append(
    row('stClearCacheBtn', '正文缓存', st.cacheBytes, 'clear_cache'),
    row('stClearMetaBtn', '章节与书源元信息', st.metadataBytes, 'clear_metadata')
  );
  const groups = st.backupGroups;
  const rows = [];
  if (groups) {
    for (const [key, label] of Object.entries({snapshots:'本机备份（含上一份）', copies:'恢复前副本', temporary:'临时快照'})) {
      if (groups[key] == null) continue;
      const id = key === 'snapshots' ? 'stClearBackupBtn' : 'clear-' + key;
      rows.push(row(id, label, groups[key], 'clear_backup', key));
    }
  } else if (st.backupClearable || st.backupReady) {
    rows.push(row('stClearBackupBtn', '本机备份', st.backupBytes, 'clear_backup'));
  }
  const backupRows = document.getElementById('stBackupRows');
  backupRows.textContent = '';
  backupRows.append(...rows);
  document.getElementById('stBackupSection').style.display = rows.length ? '' : 'none';
}

function openLegadoStorageModal() {
  showStoragePane('overview');
  openModal('legadoStorageModal');
  loadLegadoStorage();
}

async function loadLegadoStorage() {
  try {
    const r = await fetch('/api/legado/storage', { cache: 'no-store' });
    if (r.status === 401) { showAuthGate(); return false; }
    const d = await r.json().catch(() => null);
    if (!r.ok || !d?.ok) return false;
    S.legadoStorage = d;
    renderLegadoStorageModal();
    return true;
  } catch { return false; }
}

function formatBackupTimeLabel(ts) {
  const n = Number(ts || 0);
  if (!Number.isFinite(n) || n <= 0) return '';
  const d = new Date(n * 1000);
  const pad = v => String(v).padStart(2, '0');
  return `${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

function renderLegadoStorageModal() {
  const st = S.legadoStorage;
  const sumEl = document.getElementById('legadoStorageSummary');
  if (!st || !st.supported) {
    if (sumEl) sumEl.textContent = '-';
    return;
  }
  const dataBytes = st.dataBytes || 0;
  const backupBytes = st.backupBytes || 0;
  const totalFootprint = dataBytes + backupBytes;
  const dataTxt = fmtBytes(dataBytes);
  const footprintTxt = fmtBytes(totalFootprint);
  if (sumEl) {
    if (st.backupReady) {
      sumEl.textContent = `${footprintTxt} · 已备份`;
    } else if (st.backupClearable) {
      sumEl.textContent = `${footprintTxt} · 未完成备份`;
    } else {
      sumEl.textContent = `${dataTxt} · 未备份`;
    }
  }

  const chip = document.getElementById('legadoStorageChip');
  if (chip) chip.textContent = footprintTxt;

  const running = !!(st.legadoRunning || isLegadoLocked());
  const busy = !!S.legadoStorageBusy;
  const alertEl = document.getElementById('legadoStorageRunningAlert');
  if (alertEl) alertEl.style.display = running ? 'flex' : 'none';

  const statsEl = document.getElementById('legadoStorageStats');
  if (statsEl) {
    const hasBackup = !!(st.backupReady || st.backupClearable);
    const bakLabel = st.backupReady
      ? fmtBytes(backupBytes)
      : (st.backupClearable ? `${fmtBytes(backupBytes)}（未完成）` : '暂无备份');
    const bakTime = hasBackup ? formatBackupTimeLabel(st.backupModTime) : '';
    const bakSub = bakTime ? `<div class="storage-stat-sub">${st.backupSource === "previous" ? "上一份可恢复" : "备份于"} ${esc(bakTime)}</div>` : '';
    statsEl.innerHTML = `
      <div class="storage-stat"><div class="storage-stat-lbl">阅读数据</div><div class="storage-stat-val">${esc(dataTxt)}</div></div>
      <div class="storage-stat"><div class="storage-stat-lbl">正文缓存</div><div class="storage-stat-val">${esc(fmtBytes(st.cacheBytes || 0))}</div></div>
      <div class="storage-stat"><div class="storage-stat-lbl">章节与书源元信息</div><div class="storage-stat-val">${esc(fmtBytes(st.metadataBytes || 0))}</div></div>
      <div class="storage-stat"><div class="storage-stat-lbl">备份及副本合计</div><div class="storage-stat-val">${esc(bakLabel)}</div>${bakSub}</div>`;
  }

  const locked = running || busy || st.restorePending;
  document.getElementById('stBackupBtn').disabled = !!locked;
  document.getElementById('stRestoreBtn').disabled = locked || !st.backupReady;
  document.getElementById('stMarksBtn').disabled = busy;
  renderStorageCleanup();
  const expSec = document.getElementById('legadoExportsSection');
  const expList = document.getElementById('legadoExportsList');
  const exports = Array.isArray(st.exports) ? st.exports : [];
  if (expSec) expSec.style.display = exports.length > 0 ? '' : 'none';
  if (expList && exports.length > 0) {
    expList.innerHTML = exports.map(f => `
      <div class="dict-pack-row">
        <div class="dict-pack-info">
          <div class="dict-pack-title"><span>${esc(f.name)}</span></div>
          <div class="dict-pack-meta">${esc(fmtBytes(f.size || 0))}</div>
        </div>
        <a class="btn btn-soft btn-xs" href="/api/legado/exports/download?file=${encodeURIComponent(f.name)}" download="${esc(f.name)}">下载</a>
      </div>`).join('');
  }
}

function runLegadoStorageAction(action, group) {
  if (S.legadoStorageBusy || isLegadoLocked() || S.legadoStorage?.legadoRunning || S.legadoStorage?.restorePending) return;
  const actionLabels = {
    clear_cache: '正在清理正文缓存…',
    clear_metadata: '正在清理元信息缓存…',
    backup: '正在备份并校验，请勿关机…',
    restore: '正在校验并恢复，请勿关机…',
    clear_backup: '正在清理本机备份…',
  };
  const execAction = async () => {
    S.legadoStorageBusy = true;
    renderLegadoStorageModal();
    const wrap = document.getElementById('legadoStorageProgWrap');
    const track = document.getElementById('legadoStorageProgTrack');
    const nameEl = document.getElementById('legadoStorageProgName');
    const pctEl = document.getElementById('legadoStorageProgPct');
    const barEl = document.getElementById('legadoStorageProgBar');
    const startedAt = Date.now();
    if (wrap && track && nameEl && pctEl && barEl) {
      wrap.classList.add('is-open');
      track.classList.add('is-indeterminate');
      barEl.style.width = '100%';
      nameEl.textContent = actionLabels[action] || '正在处理…';
      pctEl.textContent = '0s';
    }
    const timer = setInterval(() => {
      if (pctEl) pctEl.textContent = `${Math.max(0, Math.floor((Date.now() - startedAt) / 1000))}s`;
    }, 1000);
    try {
      const r = await fetch('/api/legado/storage', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ action, group }),
      });
      if (r.status === 401) { showAuthGate(); return; }
      const d = await r.json().catch(() => ({}));
      if (!r.ok || !d.ok) {
        if (r.status === 409 && d.code === 'legado_running') refreshStatus();
        throw new Error(d.error || '操作失败');
      }
      if (d.storage) S.legadoStorage = d.storage;
      renderLegadoStorageModal();
      toast(d.message || '操作已完成', 'ok');
      refreshStatus();
    } catch (e) {
      toast(e.message || '操作失败', 'err');
    } finally {
      clearInterval(timer);
      S.legadoStorageBusy = false;
      if (track) track.classList.remove('is-indeterminate');
      if (wrap) wrap.classList.remove('is-open');
      renderLegadoStorageModal();
    }
  };

  if (action === 'clear_cache') {
    openConfirm('清理正文缓存', '将删除在线书籍的离线正文、章节目录、简介和书源缓存，并重置下载记录。书架、阅读进度和封面保留。', '清理', true, execAction);
  } else if (action === 'clear_metadata') {
    openConfirm('清理元信息缓存', '将删除章节目录、简介和书源缓存。保留正文和封面。', '清理', true, execAction);
  } else if (action === 'restore') {
    const source = S.legadoStorage?.backupSource === 'previous' ? '上一份备份' : '最新备份';
    openConfirm('恢复本机备份', `确定从本机${source}恢复阅读数据吗？当前未备份的变动将被覆盖。`, '确认恢复', true, execAction);
  } else if (action === 'clear_backup') {
    const target = {snapshots:'本机备份（含上一份，清理后无法从备份恢复）',copies:'历次恢复前保留的原数据副本',temporary:'临时快照'}[group] || '本机备份';
    const title = {copies:'清理恢复前副本', temporary:'清理临时快照'}[group] || '清理本机备份';
    openConfirm(title, '确认删除' + target + '吗？当前阅读数据保留。', '清理', true, execAction);
  } else {
    execAction();
  }
}

function renderWallpaperSettingsUI() {
  if (typeof renderWallpaperShowcase === 'function') {
    renderWallpaperShowcase(false);
  }
}

function renderWallpapersGrid() {
  if (typeof renderWallpaperShowcase === 'function') {
    renderWallpaperShowcase(false);
  }
}

async function loadWallpapers() {
  const r = await fetch('/api/wallpapers', { cache: 'no-store' }).catch(() => null);
  if (!r) return;
  if (r.status === 401) { showAuthGate(); return; }
  const d = await r.json();
  if (!r.ok || !d?.ok) return false;
  S.wallpapers = d.items || [];
  S.wpReceiptAuto = d.receiptAuto || null;
  S.wpCalendarAuto = d.calendarAuto || null;
  S.wpSystemScreensaver = d.systemScreensaver || null;
  if (d.settings && typeof d.settings.mode === 'number') {
    S.wpSettings = {
      mode: d.settings.mode,
      rotate: !!d.settings.rotate,
      name: d.settings.name || '',
    };
  } else {
    S.wpSettings = {
      mode: d.activeName ? 2 : 0,
      rotate: false,
      name: d.activeName || '',
    };
  }
  if (S.wallpapers.length > 0 && S.wpUiTabOverride === 'custom' && S.wpSettings.mode === 2) {
    S.wpUiTabOverride = '';
  }
  if (typeof renderWallpaperShowcase === 'function') {
    renderWallpaperShowcase(false);
  }
  saveUiSnapshotPatch('wallpapers', {
    items: S.wallpapers.slice(0, 24),
    settings: S.wpSettings,
    receiptAuto: S.wpReceiptAuto,
    calendarAuto: S.wpCalendarAuto,
    systemScreensaver: S.wpSystemScreensaver
  });
  return true;
}

function syncRunModePillFromStatus(d) {
  if (!d || typeof d.mode !== 'string') return;
  if (S.status) {
    S.status.mode = d.mode;
    if (typeof d.idleTimeoutSec === 'number') S.status.idleTimeoutSec = d.idleTimeoutSec;
    if (typeof d.idleRemainingSec === 'number') S.status.idleRemainingSec = d.idleRemainingSec;
  }
  const connText = document.getElementById('connText');
  const connBtn = document.getElementById('connBtn');
  if (connText && S.online && S.status) {
    connText.textContent = getTopbarDeviceLabel(S.status);
  }
  if (connBtn && S.status) {
    const modeTip = d.mode === 'daemon' ? '常驻在线' : `约 ${Math.max(1, Math.ceil((d.idleRemainingSec || 0) / 60))} 分钟后休眠`;
    connBtn.title = `${S.status.deviceAlias || S.status.model || S.status.deviceName || 'Kindle'} · ${modeTip}`;
  }
  const badge = document.getElementById('modeMenuBadge');
  if (badge) {
    const isDaemon = d.mode === 'daemon';
    badge.textContent = isDaemon ? '已开' : '已关';
    badge.className = isDaemon ? 'chip sm ok' : 'chip sm';
  }
}

async function patchWallpaperSettings(payload, okMsg, opts = {}) {
  const silent = !!opts.silent;
  const isStale = () => typeof opts.isCurrentGen === 'function' && !opts.isCurrentGen();
  if (!silent && S.wpSaving) return null;
  if (!silent) {
    S.wpSaving = true;
    if (typeof renderWallpaperShowcase === 'function') renderWallpaperShowcase(false);
  }
  try {
    const r = await fetch('/api/wallpapers', {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    });
    if (r.status === 401) { showAuthGate(); return { ok: false, aborted: true }; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok) throw new Error(d.error || '更新壁纸设置失败');
    if (isStale()) return { ok: false, aborted: true };
    if (d.receiptAuto) {
      S.wpReceiptAuto = d.receiptAuto;
    }
    if (d.calendarAuto) {
      S.wpCalendarAuto = d.calendarAuto;
    }
    if (d.settings) {
      S.wpSettings = {
        mode: d.settings.mode,
        rotate: !!d.settings.rotate,
        name: d.settings.name || '',
      };
    }
    S.wpUiTabOverride = '';
    const activeName = (S.wpSettings.mode === 2 ? S.wpSettings.name : '') || d.activeName || '';
    S.wallpapers.forEach(w => {
      w.active = !!activeName && w.name.toLowerCase() === activeName.toLowerCase();
    });
    if (d.status) {
      syncRunModePillFromStatus(d.status);
    }
    if (!silent) {
      if (typeof renderWallpaperShowcase === 'function') renderWallpaperShowcase(true);
      if (S.imgIdx >= 0 && document.getElementById('imgModal')?.classList.contains('is-open')) {
        updateLightboxContent(S.imgIdx);
      }
      if (okMsg) toast(okMsg, 'ok');
    }
    return { ok: true, data: d };
  } catch (e) {
    if (silent) throw e;
    toast(e.message || '更新壁纸设置失败', 'err');
    return { ok: false, error: e };
  } finally {
    if (!silent) {
      S.wpSaving = false;
      if (typeof renderWallpaperShowcase === 'function') renderWallpaperShowcase(false);
    }
  }
}

function setWallpaperMode(mode) {
  const cur = S.wpSettings || { mode: 0, rotate: false, name: '' };
  if (cur.mode === mode) return;
  if (mode === 2 && !S.wallpapers.length) {
    toast('请先上传至少一张自定义壁纸', 'warn');
  }
  const labels = { 0: '已切到系统壁纸，锁屏即生效', 1: '已切到书籍封面，锁屏即生效', 2: '已切到自定义壁纸，锁屏即生效' };
  patchWallpaperSettings({ mode }, labels[mode] || '已更新壁纸模式');
}

function toggleWallpaperRotate() {
  const next = !(S.wpSettings && S.wpSettings.rotate);
  patchWallpaperSettings(
    { mode: 2, rotate: next },
    next ? '已开启每次休眠轮换壁纸' : '已关闭轮换，固定使用当前壁纸'
  );
}

function selectWallpaper(idx) {
  const it = S.wallpapers[idx];
  if (!it) return;
  patchWallpaperSettings(
    { mode: 2, rotate: false, name: it.name },
    '已设为当前休眠壁纸：' + it.name.replace(/\.[^.]+$/, '')
  );
}

function setPreviewImgAsActive() {
  const it = S.wallpapers[S.imgIdx];
  if (!it) return;
  const wasRotate = !!(S.wpSettings && S.wpSettings.mode === 2 && S.wpSettings.rotate);
  const shortName = it.name.replace(/\.[^.]+$/, '');
  patchWallpaperSettings(
    { mode: 2, rotate: false, name: it.name },
    wasRotate ? `已关闭轮换并固定为：${shortName}` : `已设为当前休眠壁纸：${shortName}`
  );
}

function updateLightboxContent(idx) {
  const it = S.wallpapers[idx];
  if (!it) return;
  S.imgIdx = idx;
  const cfg = S.wpSettings || { mode: 0, rotate: false, name: '' };
  const isCurrent = cfg.mode === 2 && !cfg.rotate && (it.active || (cfg.name && it.name.toLowerCase() === cfg.name.toLowerCase()));
  const img = document.getElementById('imgModalEl');
  img.src = '/api/wallpapers/file?name=' + encodeURIComponent(it.name) + '&v=' + encodeURIComponent(it.modTime || it.size || '');
  img.classList.toggle('is-eink', S.imgEink);
  document.getElementById('imgEinkBtn').className = 'btn btn-xs ' + (S.imgEink ? '' : 'btn-soft');
  document.getElementById('imgMetaName').textContent = it.name;
  document.getElementById('imgMetaSize').textContent = fmtBytes(it.size);
  document.getElementById('imgActiveChip').style.display = isCurrent ? 'inline-flex' : 'none';
  const setBtn = document.getElementById('imgSetActiveBtn');
  if (setBtn) {
    setBtn.style.display = isCurrent ? 'none' : 'inline-flex';
    setBtn.textContent = (cfg.mode === 2 && cfg.rotate) ? '固定为此壁纸' : '设为当前壁纸';
  }
  const total = S.wallpapers.length;
  const prevBtn = document.getElementById('imgPrevBtn');
  const nextBtn = document.getElementById('imgNextBtn');
  const ctr = document.getElementById('imgMetaCounter');
  if (prevBtn) prevBtn.style.display = total > 1 ? 'inline-grid' : 'none';
  if (nextBtn) nextBtn.style.display = total > 1 ? 'inline-grid' : 'none';
  if (ctr) {
    if (total > 1) { ctr.style.display = 'inline'; ctr.textContent = `${idx + 1} / ${total}`; }
    else { ctr.style.display = 'none'; }
  }
}
function previewImg(idx) {
  if (!S.wallpapers[idx]) return;
  updateLightboxContent(idx);
  openModal('imgModal');
}
function stepPreviewImg(delta) {
  const total = S.wallpapers.length;
  if (total <= 1) return;
  const next = (S.imgIdx + delta + total) % total;
  updateLightboxContent(next);
}
function toggleImgEink() {
  S.imgEink = !S.imgEink;
  document.getElementById('imgModalEl').classList.toggle('is-eink', S.imgEink);
  document.getElementById('imgEinkBtn').className = 'btn btn-xs ' + (S.imgEink ? '' : 'btn-soft');
}
function deletePreviewImg() {
  const idx = S.imgIdx;
  if (idx < 0) return;
  closeModal('imgModal');
  deleteWallpaper(idx);
}
function parseKindleScreenSize() {
  const raw = S.status?.screen || '';
  const m = raw.match(/(\d+)\s*[xX×]\s*(\d+)/);
  if (m) {
    const w = parseInt(m[1], 10), h = parseInt(m[2], 10);
    if (w >= 400 && h >= 400 && w <= 3000 && h <= 4000) return { w, h };
  }
  return { w: 1072, h: 1448 };
}
function renderWpCropPreview() {
  const file = S.wpPendingFiles[0];
  const canvas = document.getElementById('wpCropCanvas');
  if (!file || !canvas) return;
  const { w, h } = parseKindleScreenSize();
  const prevW = 240;
  const prevH = Math.round(prevW * (h / w));
  const url = URL.createObjectURL(file);
  const img = new Image();
  img.onload = () => {
    drawCroppedImageToCanvas(img, canvas, prevW, prevH, S.wpCropMode);
    URL.revokeObjectURL(url);
  };
  img.onerror = () => URL.revokeObjectURL(url);
  img.src = url;
  canvas.classList.toggle('is-eink', S.wpCropEink);
  document.getElementById('wpCropEinkBtn').className = 'btn btn-xs ' + (S.wpCropEink ? '' : 'btn-soft');
}
function setWpCropMode(mode, idx) {
  S.wpCropMode = mode;
  document.getElementById('wpCropSegInd').style.transform = `translateX(${idx * 100}%)`;
  document.querySelectorAll('#wpCropModeSeg button').forEach((b, i) => b.classList.toggle('active', i === idx));
  renderWpCropPreview();
}
function toggleWpCropEink() {
  S.wpCropEink = !S.wpCropEink;
  document.getElementById('wpCropCanvas')?.classList.toggle('is-eink', S.wpCropEink);
  document.getElementById('wpCropEinkBtn').className = 'btn btn-xs ' + (S.wpCropEink ? '' : 'btn-soft');
}
function closeWpCropModal() {
  S.wpPendingFiles = [];
  document.getElementById('wpInput').value = '';
  closeModal('wpCropModal');
}
function handleWallpaperFiles(files) {
  if (!files?.length || S.isBusy) return;
  S.wpPendingFiles = Array.from(files);
  S.wpCropMode = 'center';
  document.getElementById('wpCropSegInd').style.transform = 'translateX(0%)';
  document.querySelectorAll('#wpCropModeSeg button').forEach((b, i) => b.classList.toggle('active', i === 0));
  const { w, h } = parseKindleScreenSize();
  const n = S.wpPendingFiles.length;
  document.getElementById('wpCropTitle').textContent = n > 1 ? `壁纸裁剪与预览 (共 ${n} 张)` : '壁纸裁剪与预览';
  document.getElementById('wpCropSub').textContent = `目标分辨率 ${w}×${h}` + (n > 1 ? '（将对全部图片应用相同裁切方式）' : '');
  openModal('wpCropModal');
  renderWpCropPreview();
}
async function confirmWallpaperUpload() {
  if (!S.wpPendingFiles.length || S.isBusy) return;
  const files = S.wpPendingFiles.slice();
  const mode = S.wpCropMode;
  closeModal('wpCropModal');
  S.wpPendingFiles = [];

  S.isBusy = true;
  const { w, h } = parseKindleScreenSize();
  let okCount = 0;
  let errCount = 0;
  let lastUploadedName = '';
  try {
    for (let i = 0; i < files.length; i++) {
      const f = files[i];
      const disp = files.length > 1 ? `(${i + 1}/${files.length}) ${f.name}` : f.name;
      try {
        let uploadFile = f;
        const cropped = await cropWallpaperImage(f, w, h, 0.90, mode);
        if (cropped && cropped.blob) {
          const base = (f.name || 'wallpaper').replace(/\.[^.]+$/, '');
          uploadFile = cropped.isPng
            ? new File([cropped.blob], base + '.png', { type: 'image/png' })
            : new File([cropped.blob], base + '.jpg', { type: 'image/jpeg' });
        }
        const uploadUrl = files.length > 1 ? '/api/wallpapers?batch=1' : '/api/wallpapers';
        const upRes = await xhrPost(uploadUrl, uploadFile, 'wpProgWrap', 'wpProgName', 'wpProgPct', 'wpProgBar', { displayName: disp });
        if (upRes && upRes.fileName) lastUploadedName = upRes.fileName;
        okCount++;
      } catch {
        errCount++;
      }
    }
    if (lastUploadedName) {
      S.wpUiTabOverride = '';
      await patchWallpaperSettings({ mode: 2, rotate: false, name: lastUploadedName, disableAuto: true }, '');
    }
    if (okCount > 0 && errCount === 0) toast(`壁纸已适配并设为当前休眠壁纸 (${okCount} 张)`, 'ok');
    else if (okCount > 0) toast(`已上传 ${okCount} 张，${errCount} 张失败`, 'warn');
    else toast('壁纸上传失败', 'err');
    await loadWallpapers();
    refreshStatus();
  } finally {
    S.isBusy = false;
    document.getElementById('wpInput').value = '';
  }
}
function deleteWallpaper(idx) {
  const it = S.wallpapers[idx];
  if (!it) return;
  openConfirm('删除壁纸', `删除自定义壁纸「${it.name}」？`, '删除', true, async () => {
    const r = await fetch('/api/wallpapers?name=' + encodeURIComponent(it.name), { method: 'DELETE' });
    const d = await r.json();
    if (d.ok) {
      if (S.wallpapers.length <= 1) {
        S.wpUiTabOverride = 'custom';
      }
      toast('已删除');
      await loadWallpapers();
      refreshStatus();
    } else toast(d.error || '删除失败', 'err');
  });
}

function fontDisplayInfo(fileName) {
  const dot = fileName.lastIndexOf('.');
  const base = dot > 0 ? fileName.slice(0, dot) : fileName;
  const ext = dot > 0 ? fileName.slice(dot + 1).toUpperCase() : '';
  return { base, ext };
}

const DEFAULT_FONT_SAMPLE = '纵浪大化中，不喜亦不惧。';
function onFontSampleInput(inp) {
  S.fontSampleText = inp.value;
  localStorage.setItem('kd_font_sample', S.fontSampleText);
  const resetBtn = document.getElementById('fontSampleResetBtn');
  if (resetBtn) {
    resetBtn.style.display = S.fontSampleText !== DEFAULT_FONT_SAMPLE ? 'inline-flex' : 'none';
  }
}
function resetFontSample() {
  S.fontSampleText = DEFAULT_FONT_SAMPLE;
  localStorage.setItem('kd_font_sample', S.fontSampleText);
  renderFontsList();
}
function renderFontsList() {
  const box = document.getElementById('fontsList');
  if (!box) return;
  if (!S.fonts.length) { box.innerHTML = '<div class="empty">暂无自定义字体</div>'; return; }
  box.innerHTML = S.fonts.map((it, idx) => {
    const label = it.displayName || fontDisplayInfo(it.name).base;
    const isPrev = S.fontPreviewName === it.name;
    const fam = S.fontLoaded[it.name] || '';
    const isLoading = S.fontLoadingName === it.name && !fam;
    let sampleHtml = '';
    if (isPrev) {
      if (fam) {
        const showReset = S.fontSampleText !== DEFAULT_FONT_SAMPLE;
        sampleHtml = `<div class="font-sample">
          <div class="font-sample-input-row">
            <input class="font-sample-input" style="font-family:'${fam}',sans-serif" value="${esc(S.fontSampleText)}" placeholder="输入自定义测试文字…" oninput="onFontSampleInput(this)">
            <button type="button" class="btn btn-soft btn-xs" id="fontSampleResetBtn" style="display:${showReset ? 'inline-flex' : 'none'};flex-shrink:0" onclick="resetFontSample()">重置</button>
          </div>
          <div class="font-sample-sub" style="font-family:'${fam}',sans-serif">LegadoBox · ABC 0123 · 📖 ✨ 🌙 ☕</div>
        </div>`;
      } else {
        sampleHtml = `<div class="font-sample">
          <div class="font-loading">${isLoading ? '<span class="spin-dot"></span>' : ''}<span>正在加载字体样张（约 ${fmtBytes(it.size)}）…</span></div>
        </div>`;
      }
    }
    const roleLabel = it.roleHint === '正文优先字体'
      ? '正文优先'
      : (it.roleHint === '菜单优先字体' ? '菜单优先' : it.roleHint);
    const roleChip = roleLabel ? `<span class="chip sm">${esc(roleLabel)}</span>` : '';
    const protChip = (it.protected || it.name === 'LXGWWenKai-Regular.ttf') ? '<span class="chip sm warn">启动必需</span>' : '';
    return `<div class="font-row-wrap">
      <div class="list-row font-list-row">
        <div class="font-info">
          <div class="list-name" title="${esc(it.name)}">${esc(label)}</div>
          <div class="font-sub">
            <span class="list-meta">${fmtBytes(it.size)}</span>
            ${roleChip}${protChip}
          </div>
        </div>
        <div class="row-actions">
          <button class="mini-btn" title="样字预览" onclick="previewFont(${idx})">
            <svg class="ic ic-sm" viewBox="0 0 24 24"><path d="M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z"/><circle cx="12" cy="12" r="3"/></svg>
          </button>
          <button class="mini-btn del" title="删除字体" onclick="deleteFont(${idx})"><svg class="ic ic-sm" viewBox="0 0 24 24"><polyline points="3 6 5 6 21 6"/><path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/></svg></button>
        </div>
      </div>${sampleHtml}
    </div>`;
  }).join('');
}

async function previewFont(idx) {
  const it = S.fonts[idx];
  if (!it) return;
  if (S.fontPreviewName === it.name) {
    S.fontPreviewName = null;
    renderFontsList();
    return;
  }
  S.fontPreviewName = it.name;
  if (!S.fontLoaded[it.name]) {
    S.fontLoadingName = it.name;
    renderFontsList();
    try {
      const fam = 'LBF_' + idx + '_' + Date.now();
      const ff = new FontFace(fam, `url(/api/fonts/file?name=${encodeURIComponent(it.name)})`);
      await ff.load();
      document.fonts.add(ff);
      S.fontLoaded[it.name] = fam;
    } catch {
      toast('字体预览加载失败', 'warn');
    } finally {
      if (S.fontLoadingName === it.name) S.fontLoadingName = null;
      if (S.fontPreviewName === it.name) renderFontsList();
    }
  } else {
    renderFontsList();
  }
}

async function loadFonts() {
  const r = await fetch('/api/fonts', { cache: 'no-store' }).catch(() => null);
  if (!r) return;
  if (r.status === 401) { showAuthGate(); return; }
  const d = await r.json();
  if (!r.ok || !d?.ok) return false;
  S.fonts = d.items || [];
  const fc = document.getElementById('fontCount');
  if (fc) fc.textContent = S.fonts.length + ' 个';
  const frs = document.getElementById('fontsRowSummary');
  if (frs) {
    const label = S.fonts.length ? (S.fonts.length + ' 套') : '暂无';
    frs.textContent = label;
    saveUiSnapshotSummary('fonts', label);
  }
  renderFontsList();
  return true;
}
function openFontsModal() {
  openModal('fontsModal');
  loadFonts();
}
async function handleFontFile(files) {
  if (!files?.length || S.isBusy) return;
  const arr = Array.from(files);
  S.isBusy = true;
  let okCount = 0;
  let errMsg = '';
  try {
    for (let i = 0; i < arr.length; i++) {
      const f = arr[i];
      const disp = arr.length > 1 ? `(${i + 1}/${arr.length}) ${f.name}` : f.name;
      try {
        await xhrPost('/api/fonts', f, 'fontProgWrap', 'fontProgName', 'fontProgPct', 'fontProgBar', { displayName: disp });
        okCount++;
      } catch (e) {
        errMsg = e.message;
      }
    }
    if (okCount > 0 && !errMsg) {
      toast(arr.length > 1 ? `已上传 ${okCount} 套字体` : '字体已上传：' + arr[0].name, 'ok');
    } else if (okCount > 0) {
      toast(`已上传 ${okCount} 套字体，部分失败`, 'warn');
    } else if (errMsg) {
      toast(errMsg, 'err');
    }
    loadFonts(); refreshStatus();
  } finally {
    S.isBusy = false;
    document.getElementById('fontInput').value = '';
  }
}
function isLegadoVersion040Plus() {
  const v = String(S.status?.legadoVersion || '').trim().replace(/^v/i, '').split(/[-+ ]/)[0];
  const p = v.split('.').map(n => parseInt(n, 10));
  if (p.length < 2 || Number.isNaN(p[0]) || Number.isNaN(p[1])) return false;
  if (p[0] !== 0) return p[0] > 0;
  return p[1] >= 4;
}
function isLegadoVersion050Plus() {
  const v = String(S.status?.legadoVersion || '').trim().replace(/^v/i, '').split(/[-+ ]/)[0];
  const p = v.split('.').map(n => parseInt(n, 10));
  if (p.length < 2 || Number.isNaN(p[0]) || Number.isNaN(p[1])) return false;
  if (p[0] !== 0) return p[0] > 0;
  return p[1] >= 5;
}
function isLegadoVersion060Plus() {
  const v = String(S.status?.legadoVersion || '').trim().replace(/^v/i, '').split(/[-+ ]/)[0];
  const p = v.split('.').map(n => parseInt(n, 10));
  if (p.length < 2 || Number.isNaN(p[0]) || Number.isNaN(p[1])) return false;
  if (p[0] !== 0) return p[0] > 0;
  return p[1] >= 6;
}
function isLegadoVersion070Plus() {
  const v = String(S.status?.legadoVersion || '').trim().replace(/^v/i, '').split(/[-+ ]/)[0];
  const p = v.split('.').map(n => parseInt(n, 10));
  if (p.length < 2 || Number.isNaN(p[0]) || Number.isNaN(p[1])) return false;
  if (p[0] !== 0) return p[0] > 0;
  return p[1] >= 7;
}

function deleteFont(idx) {
  const it = S.fonts[idx];
  if (!it) return;
  const isProtected = !!(it.protected || it.name === 'LXGWWenKai-Regular.ttf');
  const requireForce = isProtected && isLegadoVersion040Plus();
  const opt = requireForce
    ? { label: '我已知晓删除后开源阅读 0.4.0 将无法启动，仍要强制删除', checked: false }
    : undefined;
  const desc = requireForce
    ? `「${it.displayName || it.name}」是开源阅读 0.4.0 启动必需的默认正文字体，确定要删除吗？`
    : `删除自装字体「${it.displayName || it.name}」？`;
  openConfirm('删除字体', desc, '删除', true, async (forceChecked) => {
    if (requireForce && !forceChecked) {
      toast('请先勾选确认风险后再删除默认正文字体', 'warn');
      return;
    }
    const q = '/api/fonts?name=' + encodeURIComponent(it.name) + (forceChecked ? '&force=1' : '');
    const r = await fetch(q, { method: 'DELETE' });
    const d = await r.json();
    if (d.ok) { toast('已删除'); loadFonts(); refreshStatus(); }
    else toast(d.error || '删除失败', 'err');
  }, opt);
}

/* Kindle Remote Screenshot (Topbar Trigger + Modal) */
let _shotBusy = false;

function canNativeSharePng(blob) {
  if (!blob || typeof navigator === 'undefined') return false;
  if (typeof navigator.share !== 'function' || typeof navigator.canShare !== 'function') return false;
  try {
    const file = new File([blob], 'kindle-screenshot.png', { type: 'image/png' });
    return !!navigator.canShare({ files: [file] });
  } catch {
    return false;
  }
}

async function captureKindleScreenshot() {
  if (!S.online) return;
  if (_shotBusy) return;
  _shotBusy = true;
  openModal('screenshotModal');

  const topBtn = document.getElementById('topScreenshotBtn');
  const retryBtn = document.getElementById('screenshotRetryBtn');
  const saveBtn = document.getElementById('screenshotSaveBtn');
  const shareBtn = document.getElementById('screenshotShareBtn');
  const loadingEl = document.getElementById('screenshotLoading');
  const img = document.getElementById('screenshotImg');
  const metaEl = document.getElementById('screenshotMeta');

  if (topBtn) topBtn.disabled = true;
  if (retryBtn) { retryBtn.disabled = true; retryBtn.textContent = '截图中…'; }
  if (!S.shotBlobUrl) {
    if (saveBtn) saveBtn.disabled = true;
    if (shareBtn) { shareBtn.disabled = true; shareBtn.style.display = 'none'; }
    if (loadingEl) { loadingEl.style.display = 'block'; loadingEl.textContent = '正在截取 Kindle 屏幕…'; }
    if (img) img.style.display = 'none';
    if (metaEl) metaEl.textContent = '正在获取图像…';
  } else if (metaEl) {
    metaEl.textContent = '正在重新截取…';
  }

  try {
    const r = await fetch('/api/screenshot?t=' + Date.now(), { cache: 'no-store' });
    if (r.status === 401) { closeModal('screenshotModal'); showAuthGate(); return; }
    if (!r.ok) {
      let msg = '截取失败';
      try { const j = await r.json(); if (j && j.error) msg = j.error; } catch {}
      throw new Error(msg);
    }
    const blob = await r.blob();
    if (!blob || blob.size === 0) throw new Error('截图数据为空');
    if (S.shotBlobUrl) URL.revokeObjectURL(S.shotBlobUrl);
    S.shotBlob = blob;
    S.shotBlobUrl = URL.createObjectURL(blob);
    const shareOk = canNativeSharePng(blob);
    if (shareBtn) {
      shareBtn.style.display = shareOk ? 'inline-flex' : 'none';
      shareBtn.disabled = !shareOk;
    }
    const nowStr = new Date().toTimeString().slice(0, 8);
    if (img) {
      img.onload = () => {
        if (metaEl) {
          const baseMeta = `${nowStr} · ${img.naturalWidth}×${img.naturalHeight} · ${fmtBytes(blob.size)}`;
          metaEl.textContent = shareOk ? baseMeta : `${baseMeta} · 长按图片可转发`;
        }
      };
      img.src = S.shotBlobUrl;
      img.style.display = 'block';
    }
    if (loadingEl) loadingEl.style.display = 'none';
    if (saveBtn) saveBtn.disabled = false;
  } catch (e) {
    const msg = e.message || '截取失败';
    if (!S.shotBlobUrl && loadingEl) {
      loadingEl.style.display = 'block';
      loadingEl.textContent = msg;
    }
    if (metaEl) metaEl.textContent = msg;
    toast(msg, 'err');
  } finally {
    _shotBusy = false;
    if (topBtn) topBtn.disabled = false;
    if (retryBtn) { retryBtn.disabled = false; retryBtn.textContent = '重新截图'; }
  }
}

async function shareScreenshot() {
  if (!S.shotBlob || !canNativeSharePng(S.shotBlob)) {
    toast('当前环境不支持直接分享，可长按图片转发或保存图片');
    return;
  }
  const ts = new Date().toISOString().replace(/[-:T]/g, '').slice(0, 14);
  const file = new File([S.shotBlob], `kindle-screenshot-${ts}.png`, { type: 'image/png' });
  try {
    await navigator.share({
      files: [file],
      title: 'Kindle 屏幕截图'
    });
  } catch (e) {
    if (e && e.name === 'AbortError') return;
    toast('分享失败，请改用保存图片或长按转发', 'err');
  }
}

function downloadScreenshot() {
  if (!S.shotBlobUrl) return;
  const a = document.createElement('a');
  a.href = S.shotBlobUrl;
  const ts = new Date().toISOString().replace(/[-:T]/g, '').slice(0, 14);
  a.download = `kindle-screenshot-${ts}.png`;
  document.body.appendChild(a);
  a.click();
  a.remove();
}

/* Service Actions */
async function showQrOnKindle() {
  const r = await fetch('/api/show-qr', { method: 'POST' }).catch(() => null);
  if (r && r.status === 401) { showAuthGate(); return; }
  if (r && r.ok) toast('已在 Kindle 屏幕显示二维码', 'ok');
  else toast('触发失败', 'err');
}
async function toggleRunMode() {
  document.getElementById('serviceMenu').classList.remove('is-open');
  const next = S.status?.mode === 'daemon' ? 'manual' : 'daemon';
  const r = await fetch('/api/mode?mode=' + next, { method: 'POST' }).catch(() => null);
  if (r && r.status === 401) { showAuthGate(); return; }
  if (r && r.ok) {
    toast(next === 'daemon' ? '已切换为常驻后台模式' : '已切换为 15 分钟无操作自动关闭', 'ok');
    refreshStatus();
  }
}
function confirmRestart() {
  document.getElementById('serviceMenu').classList.remove('is-open');
  openConfirm('重启服务', '重启约需 2~3 秒，将保持当前运行模式并重新加载最新程序。确定重启吗？', '立即重启', false, async () => {
    const prevBootId = S.status?.bootId || '';
    const prevVersion = S.status?.version || '';
    const r = await fetch('/api/restart', { method: 'POST' }).catch(() => null);
    if (!r) { toast('请求重启失败', 'err'); return; }
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || d.ok === false) { toast(d.error || '重启失败', 'err'); return; }
    toast('正在重启服务…', 'ok');
    waitForSelfRestart(prevBootId, { forceReload: false, prevVersion });
  });
}
function confirmShutdown() {
  document.getElementById('serviceMenu').classList.remove('is-open');
  const defaultAirplane = localStorage.getItem('kd_shutdown_airplane') === '1';
  openConfirm(
    '关闭服务',
    '关闭后需重新在 Kindle 书库点击「开源阅读工具箱」开启。确定关闭吗？',
    '关闭服务',
    true,
    async (airplaneMode) => {
      const enableAirplane = !!airplaneMode;
      localStorage.setItem('kd_shutdown_airplane', enableAirplane ? '1' : '0');
      await fetch('/api/shutdown', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ airplaneMode: enableAirplane })
      }).catch(() => {});
      stopPolling();
      S.online = false;
      syncOfflineLockUI(false);
      toast(enableAirplane ? 'LegadoBox 已关闭，并正在开启飞行模式' : 'LegadoBox 服务已关闭');
      document.getElementById('connDot').classList.add('offline');
      document.getElementById('connText').textContent = '已关闭';
      const banner = document.getElementById('offlineBanner');
      if (banner) {
        document.getElementById('offlineBannerText').textContent = enableAirplane
          ? '服务已关闭并开启飞行模式'
          : '服务已关闭，请在 Kindle 重启';
        banner.classList.add('is-open');
      }
    },
    { label: '同时开启飞行模式（省电）', checked: defaultAirplane }
  );
}

/* Full-Page Smart Drag & Drop */
let dragDepth = 0;
function showDropOverlay() {
  const ov = document.getElementById('dropOverlay');
  const titleEl = document.getElementById('dropOverlayTitle');
  const subEl = document.getElementById('dropOverlaySub');
  if (S.tab === 1) {
    titleEl.textContent = '松手上传电子书到开源阅读';
    subEl.textContent = '支持 TXT · EPUB · MOBI · AZW3 · PDF · CBZ · FB2 · DOCX 等';
  } else if (S.tab === 2) {
    titleEl.textContent = '松手导入 Legado 书源';
    subEl.textContent = '默认以「合并去重」导入 sources.json';
  } else if (S.tab === 3 && S.mgmtTab === 'files') {
    titleEl.textContent = '松手上传到当前目录';
    subEl.textContent = S.filesPath ? ('/' + S.filesPath) : '/mnt/us';
  } else if (S.tab === 3) {
    titleEl.textContent = '松手上传更新包、壁纸、字体或词典';
    subEl.textContent = '自动按文件后缀识别（.zip / .png .jpg / .ttf .otf .ttc / .tsv）';
  } else {
    titleEl.textContent = '松手智能识别并上传';
    subEl.textContent = '支持电子书、书源 JSON、更新包 ZIP、壁纸、字体与词典';
  }
  ov.classList.add('is-visible');
  requestAnimationFrame(() => ov.classList.add('is-open'));
}
function hideDropOverlay() {
  const ov = document.getElementById('dropOverlay');
  ov.classList.remove('is-open');
  setTimeout(() => { if (!ov.classList.contains('is-open')) ov.classList.remove('is-visible'); }, 200);
}
function extOf(name) {
  const i = (name || '').lastIndexOf('.');
  return i >= 0 ? name.slice(i).toLowerCase() : '';
}
function routeDroppedFiles(files) {
  if (!S.authenticated) return;
  const arr = Array.from(files || []);
  if (!arr.length) return;

  const buckets = { books: [], sources: [], fonts: [], dicts: [], wallpapers: [], selfZips: [], legadoZips: [], unknown: [] };
  for (const f of arr) {
    const ext = extOf(f.name);
    const low = (f.name || '').toLowerCase();
    if (low.endsWith('.fb2.zip') || ['.txt', '.epub', '.azw3', '.mobi', '.pdf', '.fb2', '.fbz', '.html', '.htm', '.docx', '.rtf', '.cbz'].includes(ext)) buckets.books.push(f);
    else if (ext === '.json') buckets.sources.push(f);
    else if (ext === '.tsv') buckets.dicts.push(f);
    else if (ext === '.ttf' || ext === '.otf' || ext === '.ttc') buckets.fonts.push(f);
    else if (ext === '.png' || ext === '.jpg' || ext === '.jpeg') buckets.wallpapers.push(f);
    else if (ext === '.zip') {
      if (low.includes('legado-box') || low.includes('legadobox')) buckets.selfZips.push(f);
      else buckets.legadoZips.push(f);
    } else {
      buckets.unknown.push(f);
    }
  }

  if (buckets.unknown.length) {
    toast(`未识别的文件类型：${buckets.unknown.map(f => f.name).join(', ')}`, 'warn');
  }

  if (buckets.books.length) {
    if (S.tab !== 1) switchTab(1);
    handleBookFiles(buckets.books);
    return;
  }
  if (buckets.sources.length) {
    openSourcesManageModal();
    S.srcMode = 'merge';
    handleSourceFile(buckets.sources);
    return;
  }
  if (buckets.dicts.length) {
    openMgmtTab('settings');
    if (typeof openDictModal === 'function') openDictModal();
    if (typeof handleDictFile === 'function') handleDictFile(buckets.dicts);
    return;
  }
  if (buckets.fonts.length) {
    openMgmtTab('settings');
    openFontsModal();
    handleFontFile(buckets.fonts);
    return;
  }
  if (buckets.wallpapers.length) {
    openMgmtTab('wallpaper');
    handleWallpaperFiles(buckets.wallpapers);
    return;
  }
  if (buckets.selfZips.length) {
    openMgmtTab('settings');
    handleSelfUpdateFile(buckets.selfZips[0]);
    return;
  }
  if (buckets.legadoZips.length) {
    openMgmtTab('settings');
    handleUpdateFile(buckets.legadoZips);
  }
}

window.addEventListener('dragenter', (e) => {
  if (!S.authenticated || !e.dataTransfer || !Array.from(e.dataTransfer.types || []).includes('Files')) return;
  e.preventDefault();
  dragDepth++;
  if (dragDepth === 1) showDropOverlay();
});
window.addEventListener('dragover', (e) => {
  if (!S.authenticated || !e.dataTransfer || !Array.from(e.dataTransfer.types || []).includes('Files')) return;
  e.preventDefault();
});
window.addEventListener('dragleave', (e) => {
  if (dragDepth > 0) dragDepth--;
  if (dragDepth <= 0) { dragDepth = 0; hideDropOverlay(); }
});
window.addEventListener('drop', (e) => {
  e.preventDefault();
  dragDepth = 0;
  hideDropOverlay();
  if (!S.authenticated) return;
  if (S.tab === 3 && S.mgmtTab === 'files' && typeof handleFilesDrop === 'function') {
    handleFilesDrop(e.dataTransfer);
    return;
  }
  if (e.dataTransfer?.files?.length) routeDroppedFiles(e.dataTransfer.files);
});

/* Lightbox Swipe Gesture */
(function initLightboxSwipe() {
  const stage = document.getElementById('imgModalStage');
  if (!stage) return;
  let startX = 0;
  let startY = 0;
  stage.addEventListener('touchstart', (e) => {
    if (!e.touches || e.touches.length !== 1) return;
    startX = e.touches[0].clientX;
    startY = e.touches[0].clientY;
  }, { passive: true });
  stage.addEventListener('touchend', (e) => {
    if (!e.changedTouches || !e.changedTouches.length) return;
    const dx = e.changedTouches[0].clientX - startX;
    const dy = e.changedTouches[0].clientY - startY;
    if (Math.abs(dx) > 40 && Math.abs(dx) > Math.abs(dy)) {
      stepPreviewImg(dx > 0 ? -1 : 1);
    }
  }, { passive: true });
})();

/* Keyboard shortcuts */
window.addEventListener('keydown', (e) => {
  if (document.getElementById('imgModal')?.classList.contains('is-open')) {
    if (e.key === 'ArrowLeft') { e.preventDefault(); stepPreviewImg(-1); return; }
    if (e.key === 'ArrowRight') { e.preventDefault(); stepPreviewImg(1); return; }
  }
  if (e.key !== 'Escape') return;
  if (document.querySelector('.update-menu.is-open')) { closeUpdateMenu(true); return; }
  if (S.shelfEditingId) { cancelBookRename(); return; }
  if (document.getElementById('wpCropModal')?.classList.contains('is-open')) {
    closeWpCropModal();
    return;
  }
  for (const id of ['fileNameModal', 'fileMoveModal', 'filePreviewModal', 'confirmModal', 'qrModal', 'imgModal', 'wpManageModal', 'srcTextModal', 'pairPinModal']) {
    if (document.getElementById(id)?.classList.contains('is-open')) {
      closeModal(id);
      return;
    }
  }
  if (document.getElementById('sourcesManageModal')?.classList.contains('is-open')) {
    if (S.srcBatchMode) setSourceBatchMode(false);
    else closeSourcesManageModal();
    return;
  }
  const sm = document.getElementById('serviceMenu');
  const srm = document.getElementById('srcRowMenu');
  const dtm = document.getElementById('discoverTuneMenu');
  const st = document.getElementById('shelfType');
  const fmu = document.getElementById('fmUploadMenu');
  const fmm = document.getElementById('fmMoreMenu');
  const frm = document.getElementById('fileRowMenu');
  const anyCsel = !!document.querySelector('.csel.is-open');
  if (sm?.classList.contains('is-open')
    || srm?.classList.contains('is-open') || dtm?.classList.contains('is-open')
    || st?.classList.contains('is-open')
    || fmu?.classList.contains('is-open') || fmm?.classList.contains('is-open') || frm?.classList.contains('is-open') || anyCsel) {
    closePopovers();
    return;
  }
  if (Array.from(_openModals).pop() === 'shelfFolderModal') {
    if (!bagPalette.hidden) setBagPalette(false);
    else if (S.shelfMultiMode) toggleShelfMultiMode(true);
    else closeShelfFolder();
  } else if (S.tab === 1 && S.shelfMode === 'books' && S.shelfGroupId && !_openModals.size && !S.shelfMultiMode) setShelfGroupFilter('');
});

/* Visibility-aware Polling (Battery Saver) */
function startPolling() {
  if (S.restarting) return;
  stopPolling();
  S.pollTimer = setInterval(() => {
    if (!document.hidden) refreshStatus();
  }, 12000);
}
function stopPolling() {
  if (S.pollTimer) { clearInterval(S.pollTimer); S.pollTimer = null; }
  clearStatusFastRetry();
}
document.addEventListener('visibilitychange', () => {
  if (document.hidden) {
    stopPolling();
  } else if (S.authenticated) {
    refreshStatus();
    startPolling();
  }
});

window.addEventListener('online', () => {
  if (S.authenticated) refreshStatus();
});
window.addEventListener('offline', () => {
  if (S.authenticated && S.online) refreshStatus(2000);
});

syncShelfTypeUI(S.shelfFilter || 'all');

initPinInputs();

// Android can omit click even for a stationary tap immediately after a swipe.
// Activate short taps on touchend and leave swipes to the banner's pointer handlers.
(function initMedalTouch() {
  const button = document.getElementById('openMedalsBtn');
  const swipeDistance = 30;
  let start;
  const reset = () => { start = null; };
  function isDrag(from, point) {
    const dx = Math.abs(point.clientX - from.x);
    const dy = Math.abs(point.clientY - from.y);
    return dx >= swipeDistance || (dy > 8 && dy >= dx);
  }
  button.addEventListener('touchstart', e => {
    start = e.touches.length === 1 && !button.disabled
      ? { x: e.touches[0].clientX, y: e.touches[0].clientY, time: e.timeStamp } : null;
  }, { passive: true });
  button.addEventListener('pointercancel', reset);
  button.addEventListener('touchcancel', reset);
  button.addEventListener('touchmove', e => {
    if (start && (e.touches.length !== 1 || isDrag(start, e.touches[0]))) reset();
  }, { passive: true });
  button.addEventListener('touchend', e => {
    const from = start;
    reset();
    if (!from || e.touches.length || e.defaultPrevented || e.timeStamp - from.time > 500) return;
    if (isDrag(from, e.changedTouches[0]) || S.tab !== 0 || document.hidden) return;
    // Suppress the native follow-up click when the browser would still send one.
    if (e.cancelable) e.preventDefault();
    button.click();
  }, { passive: false });
})();

let pendingMedalEntry = null;
function cancelPendingMedal() {
  pendingMedalEntry?.removeAttribute('aria-busy');
  pendingMedalEntry = null;
}

// The initial snapshot can be interactive before auth returns. Replay only
// the latest intent through the normal launcher, once its card is ready.
async function bootstrapApp() {
  const entries = ['openMedalsBtn', 'medalShortcut'].map(id => document.getElementById(id));
  function remember(e) {
    if (S.authenticated || S.tab !== 0 || document.hidden) return;
    cancelPendingMedal();
    pendingMedalEntry = e.currentTarget;
    pendingMedalEntry.setAttribute('aria-busy', 'true');
  }
  entries.forEach(entry => entry.addEventListener('click', remember));
  document.addEventListener('pointerdown', cancelPendingMedal, true);
  document.addEventListener('keydown', cancelPendingMedal, true);
  document.addEventListener('visibilitychange', cancelPendingMedal);
  window.addEventListener('pagehide', cancelPendingMedal);
  let entry;
  try {
    const verified = await authenticateAndStart();
    if (!verified || !pendingMedalEntry) return;
    if (!S.readingStats?.ok) await _statsReqLock;
    entry = pendingMedalEntry;
  } finally {
    entries.forEach(el => el.removeEventListener('click', remember));
    document.removeEventListener('pointerdown', cancelPendingMedal, true);
    document.removeEventListener('keydown', cancelPendingMedal, true);
    document.removeEventListener('visibilitychange', cancelPendingMedal);
    window.removeEventListener('pagehide', cancelPendingMedal);
    cancelPendingMedal();
  }
  if (entry && S.authenticated && S.tab === 0 && !document.hidden) entry.click();
}

async function authenticateAndStart() {
  const params = new URLSearchParams(location.search || '');
  const pairCode = (params.get('pair') || '').trim();
  const handoffTicket = (params.get('ticket') || '').trim();
  if (pairCode || handoffTicket) {
    params.delete('pair');
    params.delete('ticket');
    const qs = params.toString();
    const cleanUrl = location.pathname + (qs ? '?' + qs : '') + (location.hash || '');
    try { history.replaceState(null, '', cleanUrl); } catch {}
  }

  let authErrHint = '';
  let verified = false;
  const ctrl = typeof AbortController === 'function' ? new AbortController() : null;
  const abortTimer = ctrl ? setTimeout(() => ctrl.abort(), 10000) : null;
  try {
    const meta = getCompanionClientMeta();
    const metaHeaders = getCompanionMetaHeaders();
    if (pairCode) {
      const pairBody = { code: pairCode };
      if (meta.clientName) pairBody.clientName = meta.clientName;
      if (meta.clientKey) pairBody.clientKey = meta.clientKey;
      const pr = await fetch('/api/auth/pair', {
        method: 'POST',
        headers: Object.assign({ 'Content-Type': 'application/json' }, metaHeaders),
        body: JSON.stringify(pairBody),
        signal: ctrl ? ctrl.signal : undefined
      });
      const pd = await pr.json().catch(() => ({}));
      if (pr.ok && pd.ok) {
        notifyCompanionClientTokenBound(pd.clientToken);
        hideAuthGate();
        if (!hydrateUiSnapshot()) renderShelfPlaceholders();
        applyInitialTab();
        refreshStatus();
        startPolling();
        toast('已绑定此设备，后续免输验证码', 'ok');
        return true;
      }
      authErrHint = pd.error || '绑定码已失效，请输入 4 位验证码';
    } else if (handoffTicket) {
      const ticketBody = { ticket: handoffTicket, trustDevice: true };
      if (meta.clientName) ticketBody.clientName = meta.clientName;
      if (meta.clientKey) ticketBody.clientKey = meta.clientKey;
      const tr = await fetch('/api/auth/ticket', {
        method: 'POST',
        headers: Object.assign({ 'Content-Type': 'application/json' }, metaHeaders),
        body: JSON.stringify(ticketBody),
        signal: ctrl ? ctrl.signal : undefined
      });
      const td = await tr.json().catch(() => ({}));
      if (tr.ok && td.ok) {
        notifyCompanionClientTokenBound(td.clientToken);
        hideAuthGate();
        if (!hydrateUiSnapshot()) renderShelfPlaceholders();
        applyInitialTab();
        refreshStatus();
        startPolling();
        return true;
      }
      authErrHint = td.error || '跳转票据已失效，请输入 4 位验证码';
    }

    const r = await fetch('/api/auth/status', {
      cache: 'no-store',
      headers: metaHeaders,
      signal: ctrl ? ctrl.signal : undefined
    });
    const d = await r.json();
    if (d.ok && d.deviceId) _pageDeviceId = d.deviceId;
    S.requirePin = !!d.requirePin;
    S.authenticated = !!d.authenticated;
    verified = r.ok && d.ok && S.authenticated;
    if (S.requirePin && !S.authenticated) {
      showAuthGate(d.deviceName || '');
      if (authErrHint) {
        const errEl = document.getElementById('authGateErr');
        if (errEl) errEl.textContent = authErrHint;
      }
      return;
    }
  } catch {} finally {
    if (abortTimer) clearTimeout(abortTimer);
  }
  hideAuthGate();
  if (!hydrateUiSnapshot()) renderShelfPlaceholders();
  applyInitialTab();
  refreshStatus();
  startPolling();
  return verified;
}
syncInitialTabVisual();
bootstrapApp();
(function initSnapshotPreHydrate() {
  const run = () => {
    const snap = readUiSnapshot();
    if (snap && !snap.requirePin) {
      hydrateUiSnapshot();
    } else {
      renderShelfPlaceholders();
    }
  };
  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', run, { once: true });
  } else {
    run();
  }
})();

/* LAN Sync & WebDav Config Linkage */
function isLanSyncEnabled() {
  return !!(S.syncCfg && S.syncCfg.lanSyncEnabled);
}

function syncWebdavReadonlyState() {
  const on = isLanSyncEnabled();
  document.getElementById('cloudLibrarySource').textContent = on ? '局域网书库'
    : S.webdavCfg?.configured && !S.webdavCfg.matchesBox ? '外部 WebDAV' : '未配置';
  const sw = document.getElementById('lanSyncSwitch');
  const body = document.getElementById('lanSyncBody');
  if (sw) {
    sw.classList.toggle('is-on', on);
    sw.setAttribute('aria-checked', on ? 'true' : 'false');
  }
  if (body) body.classList.toggle('is-open', on);

  const row = document.getElementById('webdavSettingRow');
  if (row) row.classList.toggle('is-readonly', on);
  const modal = document.getElementById('webdavModal');
  if (modal) {
    modal.querySelectorAll('.settings-modal-body input, .settings-modal-body button, #davCfgSaveAllBtn').forEach(el => {
      el.disabled = on;
    });
  }

  const chip = document.getElementById('webdavCfgChip');
  const rowSyncBtn = document.getElementById('webdavRowSyncBtn');
  if (on) {
    if (chip) {
      chip.style.display = 'inline-flex';
      chip.textContent = '局域网同步中';
      chip.className = 'chip sm ok';
    }
    if (rowSyncBtn) rowSyncBtn.style.display = 'none';
  } else if (S.webdavCfg?.configured) {
    if (chip) chip.style.display = 'none';
    if (rowSyncBtn) rowSyncBtn.style.display = 'inline-flex';
  } else {
    if (chip) {
      chip.style.display = 'inline-flex';
      chip.textContent = '未配置';
      chip.className = 'settings-val';
    }
    if (rowSyncBtn) rowSyncBtn.style.display = 'none';
  }
  const modalSyncBtn = document.getElementById('davManualSyncBtn');
  const modalActions = document.getElementById('webdavModalActions');
  const showModalSync = !on && !!S.webdavCfg?.configured;
  if (modalSyncBtn) modalSyncBtn.style.display = showModalSync ? 'inline-flex' : 'none';
  if (modalActions) modalActions.classList.toggle('is-3col', showModalSync);
}

function openWebdavModal() {
  if (isLanSyncEnabled()) {
    toast('「局域网同步」已开启，关闭上方开关后可编辑 WebDAV 配置', 'warn');
    return;
  }
  syncRunningLockUI(isLegadoLocked());
  loadWebdavConfig();
  openModal('webdavModal');
}

function openExchangeModal() {
  if (typeof sync040RunningUI === 'function') sync040RunningUI(isLegadoLocked());
  openModal('exchangeModal');
}

async function loadSyncPanel(waitPeers = true) {
  if (!await loadSyncConfig()) return false;
  if (!isLanSyncEnabled()) return true;
  const p = loadSyncPeers(false);
  if (!waitPeers) { p.catch(() => {}); return true; }
  return p;
}

async function loadSyncConfig() {
  try {
    const r = await fetch('/api/sync/config', { cache: 'no-store' });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json();
    if (!r.ok || !d.ok) return;
    S.syncCfg = d;
    renderSyncConfig();
    saveUiSnapshotPatch('sync', {
      lanSyncEnabled: isLanSyncEnabled(),
      peers: (S.syncPeers || []).slice(0, 10)
    });
    return true;
  } catch {}
}

function renderSyncConfig() {
  const c = S.syncCfg;
  if (!c) return;
  syncWebdavReadonlyState();

  const wrap = document.getElementById('syncReadingContribWrap');
  const listEl = document.getElementById('syncReadingDevList');
  const pendBadge = document.getElementById('syncReadingPendingBadge');
  const devs = (c.readingDevices || []).filter(dv => !dv.isExternal);
  if (wrap && listEl) {
    if (devs.length > 1) {
      wrap.style.display = 'flex';
      if (pendBadge) pendBadge.style.display = c.pendingReadingFlush ? 'inline-flex' : 'none';
      listEl.innerHTML = devs.map(dv => {
        const isPhone = String(dv.deviceId || '').startsWith('phone:');
        const displayName = isPhone ? String(dv.deviceName || '手机').replace(/（手机）$/, '') : (dv.deviceName || '');
        const roleBadge = dv.isSelf ? ' <span class="chip sm ok">本机</span>' : (isPhone ? ' <span class="chip sm">手机</span>' : '');
        const subRaw = isPhone && dv.modelCode === '手机阅读' ? '' : [dv.modelCode, dv.serialTail].filter(Boolean).join(' · ');
        const sub = subRaw && subRaw !== displayName.trim() ? subRaw : '';
        return `<div class="sync-dev-row">
          <div style="min-width:0">
            <div style="font-weight:600">${esc(displayName)}${roleBadge}</div>
            ${sub ? `<div style="font-size:11px;color:var(--muted)">${esc(sub)}</div>` : ''}
          </div>
          <div style="text-align:right;font-size:12px;white-space:nowrap">
            <div style="font-weight:600">今日 ${fmtReadingTime(dv.todaySec)}</div>
            <div style="font-size:11px;color:var(--muted)">累计 ${fmtReadingTime(dv.totalSec)}</div>
          </div>
        </div>`;
      }).join('');
    } else {
      wrap.style.display = 'none';
    }
  }
}

async function doToggleLanSync(next) {
  if (S.isBusy) return;
  S.isBusy = true;
  try {
    const r = await fetch('/api/sync/apply-legado-webdav', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ enabled: next })
    });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json();
    if (!r.ok || !d.ok) throw new Error(d.error || '切换失败');
    if (S.syncCfg) {
      S.syncCfg.lanSyncEnabled = !!d.lanSyncEnabled;
      S.syncCfg.legadoWebdav = d.legadoWebdav;
    } else {
      S.syncCfg = { lanSyncEnabled: !!d.lanSyncEnabled, legadoWebdav: d.legadoWebdav, readingDevices: [] };
    }
    await loadWebdavConfig();
    renderSyncConfig();
    toast(d.message || (next ? '已开启局域网同步' : '已关闭局域网同步'), 'ok');
    if (next) loadSyncPeers(false);
  } catch (e) {
    toast(e.message, 'err');
  } finally {
    S.isBusy = false;
  }
}

async function toggleLanSync() {
  if (S.isBusy) return;
  const next = !isLanSyncEnabled();
  if (next && S.status?.mode !== 'daemon') {
    openConfirm(
      '需要切换为常驻后台',
      '开启「局域网同步」需要 LegadoBox 保持后台常驻运行，以便其他设备随时发现并同步。确定切换为「常驻后台」并开启局域网同步吗？',
      '切换并开启',
      false,
      async () => {
        const modeResp = await fetch('/api/mode?mode=daemon', { method: 'POST' }).catch(() => null);
        if (modeResp && modeResp.status === 401) { showAuthGate(); return; }
        if (!modeResp || !modeResp.ok) {
          toast('切换常驻后台失败，请重试', 'err');
          return;
        }
        if (S.status) S.status.mode = 'daemon';
        await doToggleLanSync(true);
        refreshStatus();
      }
    );
    return;
  }
  await doToggleLanSync(next);
}

let syncPeersRequest = null;
function loadSyncPeers(manual) {
  if (!syncPeersRequest) {
    syncPeersRequest = fetchSyncPeers(manual).finally(() => { syncPeersRequest = null; });
  }
  return syncPeersRequest;
}

async function fetchSyncPeers(manual) {
  const btn = document.getElementById('syncScanBtn');
  if (btn) { btn.disabled = true; btn.textContent = '扫描中…'; }
  S.syncPeersScanning = true;
  renderMenuPeers();
  try {
    const url = manual ? '/api/sync/peers?manual=1' : '/api/sync/peers';
    const r = await fetch(url, { cache: 'no-store' });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json();
    if (!r.ok || !d.ok) throw new Error(d.error || '扫描失败');
    S.syncPeers = d.peers || [];
    S.syncPeersLoadedAt = Date.now();
    S.syncPeersScannedOnce = true;
    renderSyncPeers();
    renderMenuPeers();
    saveUiSnapshotPatch('sync', {
      lanSyncEnabled: isLanSyncEnabled(),
      peers: (S.syncPeers || []).slice(0, 10)
    });
    if (manual) {
      const onlineCnt = S.syncPeers.filter(p => p.online).length;
      toast(onlineCnt > 0 ? `发现 ${onlineCnt} 台在线 Kindle` : '暂未发现其他在线 Kindle', onlineCnt > 0 ? 'ok' : '');
    }
    return true;
  } catch (e) {
    if (manual) toast(e.message, 'err');
  } finally {
    S.syncPeersScanning = false;
    if (btn) { btn.disabled = false; btn.textContent = '扫描'; }
    renderMenuPeers();
  }
}

function renderMenuPeers() {
  const wrap = document.getElementById('menuSwitchSec');
  if (!wrap) return;
  if (IS_COMPANION_APP) {
    const cb = getCompanionBridge();
    const sep = wrap.nextElementSibling;
    if (cb && typeof cb.openDeviceSwitcher === 'function') {
      wrap.style.display = '';
      if (sep && sep.classList.contains('popover-sep')) sep.style.display = '';
      wrap.innerHTML = `<button class="popover-item" type="button" onclick="closePopovers();window.LegadoCompanion.openDeviceSwitcher()">
        <span class="popover-item-l">
          <svg class="ic ic-sm" viewBox="0 0 24 24"><rect x="4" y="3" width="16" height="18" rx="2"/><line x1="9" y1="18" x2="15" y2="18"/></svg>
          <span>切换 Kindle</span>
        </span>
      </button>
      <button class="popover-item" type="button" onclick="closePopovers();if(window.LegadoCompanion.openQrScanner)window.LegadoCompanion.openQrScanner()">
        <span class="popover-item-l">
          <svg class="ic ic-sm" viewBox="0 0 24 24"><path d="M3 7V5a2 2 0 0 1 2-2h2M17 3h2a2 2 0 0 1 2 2v2M21 17v2a2 2 0 0 1-2 2h-2M7 21H5a2 2 0 0 1-2-2v-2"/><line x1="7" y1="12" x2="17" y2="12"/></svg>
          <span>扫码绑定</span>
        </span>
      </button>`;
      return;
    }
    wrap.style.display = 'none';
    if (sep && sep.classList.contains('popover-sep')) sep.style.display = 'none';
    return;
  }
  wrap.style.display = '';
  const sep = wrap.nextElementSibling;
  if (sep && sep.classList.contains('popover-sep')) sep.style.display = '';
  const peers = S.syncPeers || [];
  const curName = getMenuCurrentDeviceName(S.status);
  if (peers.length === 0) {
    const rightTag = !S.online
      ? '<span class="menu-peer-tag">当前离线</span>'
      : (S.syncPeersScanning
        ? '<span class="menu-peer-tag">扫描中…</span>'
        : (S.syncPeersScannedOnce ? '<span class="menu-peer-tag">仅本机</span>' : ''));
    wrap.innerHTML = `<button class="popover-item menu-scan-only-btn" type="button" ${(S.syncPeersScanning || !S.online) ? 'disabled' : ''} onclick="event.stopPropagation();loadSyncPeers(true)">
      <span class="popover-item-l">
        <svg class="ic ic-sm" viewBox="0 0 24 24"><path d="M5 12.55a11 11 0 0 1 14.08 0"/><path d="M8.53 16.11a6 6 0 0 1 6.95 0"/><line x1="12" y1="20" x2="12.01" y2="20"/></svg>
        <span>${S.syncPeersScanning ? '正在扫描…' : '扫描其他 Kindle'}</span>
      </span>
      ${rightTag}
    </button>`;
    return;
  }

  const rowsHtml = [
    `<div class="menu-peer-row is-current">
      <span class="menu-peer-l">
        <span class="menu-peer-dot ${S.online ? 'is-on' : ''}"></span>
        <span class="menu-peer-name">${esc(curName)}</span>
      </span>
      <span class="menu-peer-tag">${S.online ? '当前' : '当前 · 离线'}</span>
    </div>`
  ];
  peers.forEach((p, idx) => {
    const label = p.deviceAlias || p.deviceName || p.modelCode || p.ip;
    const canDirect = !!buildDirectPeerUrl(p);
    if (p.online) {
      rowsHtml.push(`<button class="menu-peer-row" type="button" onclick="switchToPeerByIndex(${idx})">
        <span class="menu-peer-l">
          <span class="menu-peer-dot is-on"></span>
          <span class="menu-peer-name">${esc(label)}</span>
        </span>
        <span class="menu-peer-tag">${!S.online ? '直连' : (p.needsPin ? '需验证' : '切换')}</span>
      </button>`);
    } else if (!S.online && canDirect) {
      rowsHtml.push(`<button class="menu-peer-row is-offline-try" type="button" onclick="switchToPeerByIndex(${idx})">
        <span class="menu-peer-l">
          <span class="menu-peer-dot"></span>
          <span class="menu-peer-name">${esc(label)}</span>
        </span>
        <span class="menu-peer-tag">直连</span>
      </button>`);
    } else {
      rowsHtml.push(`<div class="menu-peer-row is-offline">
        <span class="menu-peer-l">
          <span class="menu-peer-dot"></span>
          <span class="menu-peer-name">${esc(label)}</span>
        </span>
        <span class="menu-peer-tag">未发现</span>
      </div>`);
    }
  });

  wrap.innerHTML = `<div class="menu-switch-head">
      <span>切换 Kindle</span>
      <button class="menu-switch-scan" type="button" title="刷新设备列表" ${(S.syncPeersScanning || !S.online) ? 'disabled' : ''} onclick="event.stopPropagation();loadSyncPeers(true)">
        <svg class="ic ic-xs" viewBox="0 0 24 24"><polyline points="23 4 23 10 17 10"/><path d="M20.49 15a9 9 0 1 1-2.12-9.36L23 10"/></svg>
      </button>
    </div>
    <div class="menu-switch-list">${rowsHtml.join('')}</div>${
      peers.some(p => p.online)
        ? `<button class="popover-item menu-batch-update-btn" type="button" ${!S.online ? 'disabled' : ''} onclick="closePopovers();openBatchUpdateModal()" style="margin-top:4px">
            <span class="popover-item-l">
              <svg class="ic ic-sm" viewBox="0 0 24 24"><polyline points="23 4 23 10 17 10"/><polyline points="1 20 1 14 7 14"/><path d="M3.51 9a9 9 0 0 1 14.85-3.36L23 10M1 14l4.64 4.36A9 9 0 0 0 20.49 15"/></svg>
              <span>批量更新多台 Kindle</span>
            </span>
          </button>`
        : ''
    }`;
  const settingsBuBtn = document.getElementById('settingsBatchUpdateBtn');
  if (settingsBuBtn) {
    settingsBuBtn.style.display = (!IS_COMPANION_APP && peers.some(p => p.online)) ? '' : 'none';
  }
}

let lanRunController = null;
let lanTransferStart = 0;

function renderSyncPeers() {
  const list = document.getElementById('syncPeersList');
  if (!list) return;
  const peers = S.syncPeers || [];
  const allBtn = document.getElementById('syncAllPeersBtn');
  const syncableCount = peers.filter(p => p.online && !p.needsPin).length;
  if (allBtn) allBtn.disabled = !!lanRunController || syncableCount === 0;
  list.inert = !!lanRunController;
  const checkBtn = document.getElementById('lanCheckBtn');
  if (checkBtn) checkBtn.disabled = !!lanRunController;

  if (peers.length === 0) {
    list.innerHTML = '<div class="empty" style="padding:12px 10px">暂无其他 Kindle，请确认对方已开启 LegadoBox 且在同一 Wi-Fi 下</div>';
    return;
  }
  list.innerHTML = peers.map((p, idx) => {
    const idTag = [p.modelCode, p.serialTail].filter(Boolean).join(' · ');
    const showIdTag = idTag && idTag !== (p.deviceName || '').trim();
    const metaParts = [p.online ? esc(p.ip) : `上次地址 ${esc(p.ip)}`];
    if (p.online) {
      metaParts.push(`今日 ${fmtReadingTime(p.todaySec)} / 累计 ${fmtReadingTime(p.totalSec)}`);
    } else if (p.lastSyncStatus) {
      metaParts.push(esc(p.lastSyncStatus));
    }

    let actionHtml = '';
    if (p.online && p.needsPin) {
      actionHtml = `<button class="btn btn-xs" type="button" onclick="openPairPeerModal(${idx},'sync')">输 PIN 同步</button>`;
    } else if (p.online) {
      actionHtml = `<button class="btn btn-xs" type="button" onclick="runSyncPeer(${idx},'auto')">同步</button>`;
    } else {
      actionHtml = `<span class="chip sm">未发现</span><button class="btn btn-soft btn-xs" type="button" onclick="removeKnownPeer(${idx})">移除</button>`;
    }

    return `<div class="sync-peer-card">
      <div class="sync-peer-head">
        <div class="sync-peer-title">
          <span class="sync-peer-dot ${p.online ? 'is-on' : ''}"></span>
          <span class="sync-peer-name">${esc(p.deviceName)}</span>
          ${showIdTag ? `<span class="chip sm">${esc(idTag)}</span>` : ''}
        </div>
        <div class="sync-peer-actions">${actionHtml}</div>
      </div>
      <div class="sync-peer-meta">${metaParts.join(' · ')}</div>
    </div>`;
  }).join('');
}

async function removeKnownPeer(idx) {
  const p = S.syncPeers?.[idx];
  if (!p?.deviceId) return;
  try {
    const r = await fetch('/api/sync/peers?deviceId=' + encodeURIComponent(p.deviceId), { method: 'DELETE' });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json();
    if (!r.ok || !d.ok) throw new Error(d.error || '移除失败');
    await loadSyncPeers(false);
  } catch (e) {
    toast(e.message, 'err');
  }
}

function formatUrlHostPort(host, port) {
  const h = String(host || '').trim();
  if (!h) return '';
  const p = Number(port) > 0 ? Number(port) : 9527;
  const wrapped = (h.includes(':') && !h.startsWith('[')) ? `[${h}]` : h;
  return `http://${wrapped}:${p}/`;
}

function buildDirectPeerUrl(peer, curHostname) {
  if (!peer) return '';
  const port = Number(peer.port) > 0 ? Number(peer.port) : 9527;
  const mdnsUrl = formatUrlHostPort(peer.mdnsHost, port);
  const ipUrl = formatUrlHostPort(peer.ip, port);
  const host = typeof curHostname === 'string'
    ? curHostname
    : (typeof location !== 'undefined' ? (location.hostname || '') : '');
  const preferMdns = host.toLowerCase().endsWith('.local') && !!mdnsUrl;
  return preferMdns ? mdnsUrl : (ipUrl || mdnsUrl);
}

function switchToPeerByIndex(idx) {
  const p = S.syncPeers?.[idx];
  if (!p) return;
  document.getElementById('serviceMenu')?.classList.remove('is-open');
  if (!S.online) {
    const directUrl = buildDirectPeerUrl(p);
    if (directUrl) {
      location.href = directUrl;
    } else {
      toast('未记录目标设备地址，无法切换', 'err');
    }
    return;
  }
  if (p.needsPin) {
    openPairPeerModal(idx, 'switch');
    return;
  }
  switchToPeer(p.deviceId, idx);
}

async function switchToPeer(deviceId, idx) {
  const peers = S.syncPeers || [];
  const peerIdx = typeof idx === 'number' ? idx : peers.findIndex(item => item.deviceId === deviceId);
  const p = peers[peerIdx];
  if (!p) return;
  if (!S.online) {
    const directUrl = buildDirectPeerUrl(p);
    if (directUrl) {
      location.href = directUrl;
    } else {
      toast('未记录目标设备地址，无法切换', 'err');
    }
    return;
  }
  const ctrl = typeof AbortController === 'function' ? new AbortController() : null;
  const abortTimer = ctrl ? setTimeout(() => ctrl.abort(), 3500) : null;
  try {
    const r = await fetch('/api/sync/peers/handoff', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ deviceId: p.deviceId, ip: p.ip, port: p.port || 9527 }),
      signal: ctrl ? ctrl.signal : undefined
    });
    if (r.status === 401) {
      const d = await r.json().catch(() => ({}));
      if (d.needsPin) {
        openPairPeerModal(peerIdx, 'switch');
        return;
      }
      showAuthGate();
      return;
    }
    const d = await r.json();
    if (!r.ok || !d.ok) throw new Error(d.error || '切换失败');
    const preferMdns = location.hostname.endsWith('.local') && d.mdnsUrl;
    const targetUrl = preferMdns ? d.mdnsUrl : (d.ipUrl || d.mdnsUrl);
    if (!targetUrl) throw new Error('未获取到目标设备地址');
    location.href = targetUrl;
  } catch (e) {
    const fallbackUrl = buildDirectPeerUrl(p);
    if (fallbackUrl) {
      location.href = fallbackUrl;
      return;
    }
    toast(e.message || '切换失败', 'err');
  } finally {
    if (abortTimer) clearTimeout(abortTimer);
  }
}

function openPairPeerModal(idx, mode = 'sync') {
  const p = S.syncPeers?.[idx];
  if (!p) return;
  S.pairModalMode = mode === 'switch' ? 'switch' : (mode === 'batch' ? 'batch' : 'sync');
  S.pairTarget = { deviceId: p.deviceId, ip: p.ip, port: p.port || 9527, name: p.deviceName, idx };
  const isSwitch = S.pairModalMode === 'switch';
  const isBatch = S.pairModalMode === 'batch';
  document.getElementById('pairModalTitle').textContent = `${isSwitch ? '验证并切换' : (isBatch ? '验证并允许批量更新' : '验证并同步')}「${p.deviceName || p.ip}」`;
  document.getElementById('pairModalDesc').textContent = `输入目标 Kindle 屏幕上的 4 位验证码（验证一次后后续免输）。`;
  const btn = document.getElementById('pairPinSubmitBtn');
  if (btn) btn.textContent = isSwitch ? '验证并切换' : (isBatch ? '验证并保存' : '验证并同步');
  clearPinInputsBy('pairPinBoxes');
  const errEl = document.getElementById('pairPinErr');
  if (errEl) errEl.textContent = '';
  openModal('pairPinModal');
  setTimeout(() => getPinDigitsBy('pairPinBoxes')[0]?.focus(), 80);
}

async function submitPairPeer() {
  if (!S.pairTarget) return;
  const btn = document.getElementById('pairPinSubmitBtn');
  if (btn && btn.disabled) return;
  const targetId = S.pairTarget.deviceId;
  const targetIdx = S.pairTarget.idx;
  const isSwitch = S.pairModalMode === 'switch';
  const isBatch = S.pairModalMode === 'batch';
  const pin = getPinValueBy('pairPinBoxes');
  const errEl = document.getElementById('pairPinErr');
  if (!/^\d{4}$/.test(pin)) {
    if (errEl) errEl.textContent = '请输入完整的 4 位数字验证码';
    shakePinBoxesBy('pairPinBoxes');
    return;
  }
  if (errEl) errEl.textContent = '';
  if (btn) { btn.disabled = true; btn.textContent = isSwitch ? '切换中…' : (isBatch ? '验证中…' : '同步中…'); }
  try {
    const r = await fetch('/api/sync/peers/pair', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        ip: S.pairTarget.ip,
        port: S.pairTarget.port,
        pin
      })
    });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json();
    if (!r.ok || !d.ok) throw new Error(d.error || '验证码错误');
    closeModal('pairPinModal');
    if (typeof targetIdx === 'number' && S.syncPeers?.[targetIdx]) {
      S.syncPeers[targetIdx].needsPin = false;
    }
    if (isSwitch) {
      await switchToPeer(targetId, targetIdx);
    } else if (isBatch) {
      S.batchUpdate.boxSelected[targetId] = true;
      const p = S.syncPeers?.[targetIdx];
      if (!p?.legadoRunning || S.batchUpdate.autoStopLegado) {
        S.batchUpdate.legSelected[targetId] = true;
      }
      renderMenuPeers();
      renderBatchUpdateModal();
      toast('已配对，可参与批量更新', 'ok');
    } else {
      await executeSyncRun([targetId], 'auto');
    }
  } catch (e) {
    if (errEl) errEl.textContent = e.message || '验证码错误';
    shakePinBoxesBy('pairPinBoxes');
    clearPinInputsBy('pairPinBoxes');
    setTimeout(() => getPinDigitsBy('pairPinBoxes')[0]?.focus(), 60);
  } finally {
    if (btn) { btn.disabled = false; btn.textContent = isSwitch ? '验证并切换' : (isBatch ? '验证并保存' : '验证并同步'); }
  }
}

async function runSyncPeer(idx, direction) {
  const p = S.syncPeers?.[idx];
  if (!p?.deviceId) return;
  await executeSyncRun([p.deviceId], direction, idx);
}

async function runSyncAllPeers() {
  await executeSyncRun([], 'auto');
}

function cancelSyncRun() {
  lanRunController?.abort();
}

function showSyncProgress(event) {
  const status = document.getElementById('lanRunStatus');
  const meter = document.getElementById('lanRunMeter');
  const prefix = event.peers > 1 ? '设备 ' + event.peer + '/' + event.peers + ' · ' : '';
  let text = prefix + event.phase;
  if (event.files) {
    text += ' ' + event.done + '/' + event.files;
    if (event.total) text += ' · ' + fmtBytes(event.bytes) + ' / ' + fmtBytes(event.total);
    if (event.phase === '传输') {
      if (!lanTransferStart) lanTransferStart = performance.now();
      const elapsed = (performance.now() - lanTransferStart) / 1000;
      if (elapsed >= 1 && event.bytes) text += ' · ' + fmtBytes(event.bytes / elapsed) + '/s';
    }
    meter.max = event.total || event.files;
    meter.value = event.total ? event.bytes : event.done;
  } else {
    lanTransferStart = 0;
    meter.removeAttribute('value');
  }
  status.textContent = text;
  document.getElementById('lanRunCancel').disabled = event.phase === '提交';
}

async function readSyncResult(response) {
  if (!response.headers.get('Content-Type')?.includes('application/x-ndjson')) return response.json();
  const reader = response.body.getReader();
  const decoder = new TextDecoder();
  let pending = '';
  try {
    while (true) {
      const { value, done } = await reader.read();
      pending += decoder.decode(value, { stream: !done });
      const lines = pending.split('\n');
      pending = done ? '' : lines.pop();
      for (const line of lines) {
        if (!line.trim()) continue;
        const event = JSON.parse(line);
        if (typeof event.ok === 'boolean') return event;
        showSyncProgress(event);
      }
      if (done) throw new Error('同步连接中断，请重试');
    }
  } finally {
    reader.releaseLock();
  }
}

function renderLibraryCheck(result, report) {
  const groups = [
    ['local', '本机正文已校验'], ['store', 'WebDAV 有完整原件'],
    ['part', '暂存文件可恢复'], ['cloud', '云端书目 · 按需下载'], ['missing', '尚未找到原书'], ['unknown', '未能核实']
  ];
  const books = report.books || [];
  result.textContent = '已检查 ' + books.length + ' 本本地书';
  if (report.skipped) result.append(' · 跳过 ' + report.skipped + ' 条无校验值记录');
  if (report.incomplete) result.append(' · 部分文件无法读取');
  for (const [source, label] of groups) {
    const items = books.filter(b => b.source === source);
    if (!items.length) continue;
    const group = document.createElement('details');
    const summary = document.createElement('summary');
    summary.style.cursor = 'pointer';
    summary.textContent = label + ' · ' + items.length;
    group.append(summary);
    const names = document.createElement('div');
    names.style.whiteSpace = 'pre-line';
    names.textContent = items.map(b => b.name).join('\n');
    group.append(names);
    result.append(group);
  }
}

async function checkLanLibrary() {
  if (lanRunController) return;
  const run = lanRunController = new AbortController();
  const result = document.getElementById('lanCheckResult');
  const panel = document.getElementById('lanRunProgress');
  result.replaceChildren();
  panel.hidden = false;
  showSyncProgress({ phase: '读取书架…' });
  renderSyncPeers();
  try {
    const response = await fetch('/api/sync/library-check', {
      method: 'POST', headers: { Accept: 'application/x-ndjson' }, signal: run.signal
    });
    if (response.status === 401) { showAuthGate(); return; }
    const data = await readSyncResult(response);
    if (!response.ok || !data.ok) throw new Error(data.error || '书库检查失败');
    renderLibraryCheck(result, data.report);
  } catch (e) {
    result.textContent = run.signal.aborted ? '已取消检查' : e.message;
  } finally {
    panel.hidden = true;
    lanRunController = null;
    renderSyncPeers();
  }
}

function lanSyncNotice(d) {
  const lines = [];
  if (d.localReading?.hint) lines.push('本机\n' + d.localReading.hint);
  let deferred = false;
  for (const o of d.outcomes || []) {
    const issues = [];
    if (!o.ok) issues.push(o.error || '同步失败');
    if (o.ok && o.keptShelfOrder) issues.push('已同步，书架排序有冲突，已各自保留');
    if (o.ok && o.deferredOriginals > 0) {
      deferred = true;
      const local = o.deferredLocal || 0;
      if (local) issues.push('本机新增 ' + local + ' 项按需下载书目');
      if (o.deferredOriginals > local) issues.push('对端新增 ' + (o.deferredOriginals - local) + ' 项按需下载书目');
    }
    if (o.readingHint) issues.push(o.readingHint);
    const name = o.deviceName || o.deviceId;
    if (issues.length) lines.push((name ? name + '\n' : '') + issues.join('\n'));
  }
  if (deferred) lines.push('原设备在线时，点书架封面或从「导入 → 云端书库」下载。打开后可保存离线副本。');
  return lines.join('\n\n');
}

async function executeSyncRun(deviceIds, direction, peerIdx) {
  if (lanRunController) return;
  const run = lanRunController = new AbortController();
  const panel = document.getElementById('lanRunProgress');
  panel.hidden = false;
  showSyncProgress({ phase: '连接设备…' });
  renderSyncPeers();
  const btn = document.getElementById('syncAllPeersBtn');
  if (btn) { btn.disabled = true; btn.textContent = '同步中…'; }
  try {
    const r = await fetch('/api/sync/run', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Accept: 'application/x-ndjson' },
      signal: run.signal,
      body: JSON.stringify({
        deviceIds, direction,
        listed: deviceIds.length ? undefined : (S.syncPeers || []).filter(p => p.online && !p.needsPin).map(p => p.deviceId)
      })
    });
    const d = await readSyncResult(r);
    panel.hidden = true;
    if (r.status === 401 || d.status === 401) {
      if (typeof peerIdx === 'number' && S.syncPeers?.[peerIdx]) {
        openPairPeerModal(peerIdx);
        toast('请重新输入对方 4 位验证码', 'warn');
        return;
      }
      throw new Error(d.error || '需要输入对方 4 位验证码');
    }
    const okList = (d.outcomes || []).filter(o => o.ok);
    const kept = okList.filter(o => o.keptShelfOrder);
    const failed = !r.ok || !d.ok;
    const pending = d.localReading?.hint || okList.some(o => o.readingHint);
    if (failed || pending) {
      if (failed && !(d.outcomes || []).some(o => !o.ok)) throw new Error(d.error || '同步失败');
      const details = lanSyncNotice(d);
      const title = failed ? (d.syncedPeers ? '部分设备同步失败' : '同步失败') : '同步库已更新，部分内容待完成';
      openConfirm(title, '', '关闭', false, null, { notice: true });
      const body = document.createElement('span');
      body.style.cssText = 'display:block;text-align:left;white-space:pre-wrap;overflow-wrap:anywhere;max-height:min(52vh, calc(100vh - 180px));overflow-y:auto';
      body.textContent = details;
      document.getElementById('confirmDesc').append(body);
      if (!okList.length) return;
    } else if (kept.length) {
      toast('同步完成，已保留各自的书架排序', 'ok');
    } else if (okList.some(o => o.deferredOriginals)) {
      toast('同步完成，原设备在线时点书架封面按需下载', 'ok');
    } else if (okList.length === 1) {
      toast(`${okList[0].deviceName}：${okList[0].summary}`, 'ok');
    } else {
      toast(`已同步 ${d.syncedPeers} 台 Kindle`, 'ok');
    }
    if (typeof invalidateFilesCache === 'function') invalidateFilesCache();
    if (d.localReading?.applied) {
      S.notesHub = null;
      shelfData.until = 0;
      if (S.tab === 1 && S.shelfMode === 'notes' && typeof loadAllNotesHub === 'function') await loadAllNotesHub(true);
    }
    await Promise.all([refreshStatus(), loadReadingStats(true), loadSyncPanel()]);
  } catch (e) {
    if (run.signal.aborted) toast('已取消同步，已提交的内容保留', 'warn');
    else toast(e.message, 'err');
  } finally {
    lanRunController = null;
    panel.hidden = true;
    if (btn) { btn.textContent = '全部同步'; }
    renderSyncPeers();
  }
}

/* WebDav Config */
function setSwitchState(id, on) {
  const el = document.getElementById(id);
  if (!el) return;
  el.classList.toggle('is-on', !!on);
  el.setAttribute('aria-checked', on ? 'true' : 'false');
}

function getSwitchState(id) {
  return document.getElementById(id)?.classList.contains('is-on') || false;
}

function toggleDavCfgSwitch(id) {
  if (isLanSyncEnabled()) return;
  setSwitchState(id, !getSwitchState(id));
}

async function loadWebdavConfig() {
  try {
    const r = await fetch('/api/webdav-config', { cache: 'no-store' });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json();
    if (!r.ok || !d.ok) return;
    S.webdavCfg = d.config;
    if (d.config?.warning) toast(d.config.warning,'warn');
    renderWebdavConfig();
    saveUiSnapshotPatch('webdav', { configured: !!(d.config && d.config.configured) });
    return true;
  } catch {}
}

const DAV_PASS_MASK = '••••••••';

function onDavPassFocus(el) {
  if (el && el.dataset.unchanged === '1') {
    el.select();
  }
}

function onDavPassInput(el) {
  if (el) el.dataset.unchanged = '0';
}

function renderWebdavConfig() {
  const c = S.webdavCfg;
  if (!c) return;
  const urlInp = document.getElementById('davCfgUrl');
  if (urlInp && document.activeElement !== urlInp) urlInp.value = c.url || '';
  const userInp = document.getElementById('davCfgUser');
  if (userInp && document.activeElement !== userInp) userInp.value = c.username || '';
  const passInp = document.getElementById('davCfgPass');
  if (passInp && document.activeElement !== passInp) {
    passInp.placeholder = '请输入密码';
    if (c.hasPassword) {
      passInp.value = DAV_PASS_MASK;
      passInp.dataset.unchanged = '1';
    } else {
      passInp.value = '';
      passInp.dataset.unchanged = '0';
    }
  }
  setSwitchState('davCfgAutoSync', c.autoSync !== false);
  setSwitchState('davCfgAllowHttp', !!c.allowHttp);

  const is060 = isLegadoVersion060Plus();
  const scBox = document.getElementById('davSyncContentBox');
  if (scBox) scBox.style.display = is060 ? 'flex' : 'none';
  const sc = c.syncContent || {};
  setSwitchState('davCfgSyncLibrary', sc.library !== false);
  setSwitchState('davCfgSyncShelfData', sc.shelfData !== false);
  setSwitchState('davCfgSyncAnnotations', sc.annotations !== false);

  syncWebdavReadonlyState();
}

async function saveWebdavConfig() {
  if (isLanSyncEnabled()) {
    toast('「局域网同步」已开启，关闭上方开关后可编辑 WebDAV 配置', 'warn');
    return;
  }
  const passInp = document.getElementById('davCfgPass');
  const passVal = passInp?.value || '';
  const keepPassword = !!(passInp && passInp.dataset.unchanged === '1' && passVal === DAV_PASS_MASK);
  const is060 = isLegadoVersion060Plus();
  const payload = {
    url: (document.getElementById('davCfgUrl')?.value || '').trim(),
    username: (document.getElementById('davCfgUser')?.value || '').trim(),
    password: keepPassword ? '' : passVal,
    keepPassword,
    autoSync: getSwitchState('davCfgAutoSync'),
    allowHttp: getSwitchState('davCfgAllowHttp')
  };
  if (is060) {
    payload.syncContent = {
      library: getSwitchState('davCfgSyncLibrary'),
      shelfData: getSwitchState('davCfgSyncShelfData'),
      annotations: getSwitchState('davCfgSyncAnnotations')
    };
  }
  try {
    const r = await fetch('/api/webdav-config', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload)
    });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json();
    if (!r.ok || !d.ok) throw new Error(d.error || '保存失败');
    S.webdavCfg = d.config;
    if (d.config?.warning) toast(d.config.warning,'warn');
    renderWebdavConfig();
    loadSyncConfig();
    closeModal('webdavModal');
    if (d.historyPending) {
      toast('配置已保存，手机时长未补齐，请点「立即同步」重试', 'warn');
      return;
    }
    toast(isLegadoLocked() ? 'WebDAV 配置已保存，开源阅读下次同步即生效' : 'WebDAV 配置已保存', 'ok');
  } catch (e) {
    toast(e.message, 'err');
  }
}

function webDavOutcome(result = {}) {
  const messages = { no_content:'未开启任何同步内容', unconfigured:'尚未配置 WebDAV',
    disabled:'同步已关闭', busy:'同步正在使用中', failed:'同步失败', deferred:'已推迟，请稍后重试',
    partial:'部分未完成', skipped:'已跳过' };
  const issues = [];
  if (result.status && result.status !== 'synced') issues.push(messages[result.status] || '无法确认同步状态');
  if (result.conflicts > 0) issues.push(result.conflicts + ' 本书有进度冲突，请在 Kindle 的开源阅读中打开对应书籍');
  if (result.missingLocal > 0) issues.push(result.missingLocal + ' 本缺少本地文件');
  for (const [field,label] of [['shelfData','分组与置顶'],['annotations','标注'],['readingStats','阅读时长']]) {
    const item = result[field];
    if (!item) continue;
    if (item.status && item.status !== 'synced' || item.skipped > 0 || item.failed) {
      issues.push(label + (messages[item.status] || '未完成') + (item.skipped > 0 ? '（跳过 ' + item.skipped + '）' : ''));
    }
  }
  if (result.coversFailed) issues.push('封面未同步完整');
  if (issues.length) return [issues.join('，'), result.status === 'failed' ? 'err' : 'warn'];
  return result.status === 'synced' ? ['WebDAV 云端同步完成','ok'] : ['未返回可确认的同步结果','warn'];
}

async function runManualWebDavSync(triggerBtn) {
  if (isLegadoLocked()) {
    toast('开源阅读运行中，请先退出后再触发云端同步', 'warn');
    return;
  }
  const btn = triggerBtn || document.getElementById('davManualSyncBtn');
  const prevText = btn ? btn.textContent : '立即同步';
  if (btn) { btn.disabled = true; btn.textContent = '同步中…'; }
  try {
    const r = await fetch('/api/webdav/sync', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({})
    });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok) {
      if (r.status === 409 && d.code === 'legado_running') refreshStatus();
      throw new Error(d.error || '云端同步失败');
    }
    if (typeof apply040ShelfPayload === 'function') apply040ShelfPayload(d);
    if (typeof renderShelf === 'function') renderShelf();
    if (typeof loadSources === 'function') loadSources(false);
    refreshStatus();
    toast(...webDavOutcome(d.result));
  } catch (e) {
    toast(e.message || '云端同步失败', 'err');
  } finally {
    if (btn) { btn.disabled = false; btn.textContent = prevText || '立即同步'; }
  }
}

/* Management Tab 3-Way Sub-Tabs */
function loadSettingsRows(includeReadingImport) {
  const tasks = [loadFonts()];
  if (typeof loadBtMapperStatus === 'function') tasks.push(loadBtMapperStatus(false));
  if (typeof loadNativeDict === 'function' && isLegadoVersion070Plus()) tasks.push(loadNativeDict(false));
  if (isLegadoVersion070Plus()) tasks.push(loadLegadoStorage());
  if (includeReadingImport && typeof loadReadingImportStatus === 'function') tasks.push(loadReadingImportStatus(false));
  return tasks;
}

function setMgmtTab(name, idx) {
  const keys = ['wallpaper', 'files', 'settings'];
  const next = normalizeMgmtTab(name);
  const targetIdx = idx !== undefined ? idx : keys.indexOf(next);
  const direction = Math.sign(targetIdx - keys.indexOf(S.mgmtTab));
  document.getElementById('deviceCard').open = false;
  if (S.mgmtTab === 'files' && next !== 'files') {
    if (typeof saveFilesViewMemory === 'function') saveFilesViewMemory();
    if (typeof closeFilesPopovers === 'function') closeFilesPopovers();
  }
  S.mgmtTab = next;
  localStorage.setItem('kd_mgmt_tab', next);
  syncFilesViewportLock();
  const ind = document.getElementById('mgmtTabInd');
  if (ind) ind.style.transform = `translateX(${targetIdx * 100}%)`;
  document.querySelectorAll('#mgmtTabSeg button').forEach((b, i) => b.classList.toggle('active', i === targetIdx));
  keys.forEach(k => {
    document.getElementById('mgmtPane_' + k)?.classList.toggle('is-active', k === next);
  });
  if (direction && S.tab === 3) animateSubPane(document.getElementById('mgmtPane_' + next), direction);
  if (next === 'files' && typeof loadFilesDir === 'function') {
    loadFilesDir(S.filesPath || '', false);
  }
  if (next === 'settings') {
    loadSettingsRows(true);
    if (typeof checkLegadoRemoteUpdate === 'function' && !S.legadoRemote && !S.legadoRemoteChecking && !S.legadoRemoteError) {
      checkLegadoRemoteUpdate(false);
    }
  }
}

function openMgmtTab(name) {
  if (S.tab !== 3) {
    S.mgmtTab = normalizeMgmtTab(name);
    localStorage.setItem('kd_mgmt_tab', S.mgmtTab);
    switchTab(3);
    return;
  }
  setMgmtTab(name);
}

/* Full-Page Pull-To-Refresh (Frameless cycling mini Kindle silhouettes) */
(function initPullToRefresh() {
  const THRESHOLD = 66;
  const HOLD_Y = 64;
  const MAX_PULL = 112;

  const PTR_KINDLE_VARIANTS = [
    {
      id: 'kt6-matcha',
      screen: { x: 6.8, y: 4.5, w: 10.4, h: 12.6, rx: 0.9 },
      check: 'M9.3 10.9l1.8 1.8 3.6-3.8',
      body: `<rect x="4.5" y="2.2" width="15" height="19.6" rx="2.6" fill="#8DAA7E" stroke="rgba(255,255,255,0.42)" stroke-width="0.7"/>
        <rect x="6.8" y="4.5" width="10.4" height="12.6" rx="0.9" fill="#F4F2EC" stroke="#6B855D" stroke-width="0.5"/>
        <path d="M8.6 7.8h6.8M8.6 10.4h5.6M8.6 13h4.2" stroke="#9AA396" stroke-width="1" stroke-linecap="round"/>
        <rect x="10" y="18.9" width="4" height="1" rx="0.5" fill="rgba(34,48,28,0.42)"/>`,
    },
    {
      id: 'oasis-champagne',
      screen: { x: 4.5, y: 5.5, w: 11.4, h: 13, rx: 0.9 },
      check: 'M7.5 12.1l1.9 1.9 3.8-4',
      body: `<rect x="2.4" y="3.5" width="19.2" height="17" rx="2.4" fill="#CBB899" stroke="rgba(255,255,255,0.48)" stroke-width="0.7"/>
        <rect x="4.5" y="5.5" width="11.4" height="13" rx="0.9" fill="#F4F2EC" stroke="#A69476" stroke-width="0.45"/>
        <path d="M6.4 9h7.6M6.4 11.7h6.4M6.4 14.4h5" stroke="#A8A193" stroke-width="1" stroke-linecap="round"/>
        <rect x="18" y="8.2" width="1.6" height="3.1" rx="0.8" fill="#8C7A5C"/>
        <rect x="18" y="12.7" width="1.6" height="3.1" rx="0.8" fill="#8C7A5C"/>`,
    },
    {
      id: 'pw6-raspberry',
      screen: { x: 5.9, y: 3.9, w: 12.2, h: 14.2, rx: 1 },
      check: 'M9.2 11.1l1.9 1.9 3.8-4',
      body: `<rect x="4" y="2" width="16" height="20" rx="2.8" fill="#A3405E" stroke="rgba(255,255,255,0.34)" stroke-width="0.7"/>
        <rect x="5.9" y="3.9" width="12.2" height="14.2" rx="1" fill="#F4F2EC"/>
        <path d="M7.9 7.2h8.2M7.9 9.8h6.8M7.9 12.4h7.4M7.9 15h4.5" stroke="#A89BA0" stroke-width="1" stroke-linecap="round"/>
        <rect x="10.2" y="19.6" width="3.6" height="0.95" rx="0.48" fill="rgba(255,235,240,0.62)"/>`,
    },
    {
      id: 'scribe-jade',
      screen: { x: 5.6, y: 5.2, w: 9.8, h: 13.6, rx: 0.7 },
      check: 'M7.9 12.1l1.7 1.7 3.5-3.7',
      body: `<rect x="2.2" y="2.4" width="16.2" height="19.2" rx="2.4" fill="#53766B" stroke="rgba(255,255,255,0.36)" stroke-width="0.7"/>
        <rect x="3.9" y="3.8" width="12.8" height="16.4" rx="1.2" fill="#F4F2EC"/>
        <rect x="5.6" y="5.2" width="9.8" height="13.6" rx="0.7" fill="#EAE7DE" stroke="#CBC7BC" stroke-width="0.45"/>
        <path d="M7.3 8.4h6.4M7.3 11h5.1M7.3 13.6h5.8" stroke="#9AA39F" stroke-width="0.95" stroke-linecap="round"/>
        <rect x="19.8" y="3.5" width="2.1" height="14.5" rx="1" fill="#46685D" stroke="rgba(255,255,255,0.28)" stroke-width="0.5"/>
        <path d="M19.8 18h2.1l-1.05 2.4z" fill="#E6E4DC"/>`,
    },
    {
      id: 'kt7-alpine',
      screen: { x: 6.4, y: 4.1, w: 11.2, h: 13.6, rx: 1 },
      check: 'M9.3 11l1.8 1.8 3.6-3.8',
      body: `<rect x="4.5" y="2.2" width="15" height="19.6" rx="2.6" fill="#7496B6" stroke="rgba(255,255,255,0.44)" stroke-width="0.7"/>
        <rect x="6.4" y="4.1" width="11.2" height="13.6" rx="1" fill="#F4F2EC"/>
        <path d="M8.3 7.5h7.4M8.3 10.1h6.2M8.3 12.7h4.8" stroke="#96A4B2" stroke-width="1" stroke-linecap="round"/>
        <rect x="8.3" y="15.3" width="7.4" height="1.1" rx="0.55" fill="#DCE4EC"/>
        <rect x="8.3" y="15.3" width="4.4" height="1.1" rx="0.55" fill="#5B80A3"/>
        <rect x="10" y="19.1" width="4" height="0.95" rx="0.48" fill="rgba(24,42,58,0.42)"/>`,
    },
    {
      id: 'voyage-black',
      screen: { x: 7.2, y: 4.4, w: 9.6, h: 13.6, rx: 0.8 },
      check: 'M9.3 11.3l1.8 1.8 3.6-3.8',
      body: `<rect x="4" y="2" width="16" height="20" rx="2.6" fill="#2E323A" stroke="rgba(255,255,255,0.34)" stroke-width="0.8"/>
        <rect x="7.2" y="4.4" width="9.6" height="13.6" rx="0.8" fill="#F4F2EC"/>
        <path d="M8.8 7.8h6.4M8.8 10.5h5.2M8.8 13.2h5.8" stroke="#9CA3AF" stroke-width="0.95" stroke-linecap="round"/>
        <circle cx="5.6" cy="8.7" r="0.65" fill="rgba(255,255,255,0.58)"/>
        <rect x="5.3" y="11" width="0.6" height="4.2" rx="0.3" fill="rgba(255,255,255,0.58)"/>
        <circle cx="18.4" cy="8.7" r="0.65" fill="rgba(255,255,255,0.58)"/>
        <rect x="18.1" y="11" width="0.6" height="4.2" rx="0.3" fill="rgba(255,255,255,0.58)"/>
        <rect x="10.2" y="19.6" width="3.6" height="0.9" rx="0.45" fill="rgba(255,255,255,0.42)"/>`,
    },
  ];

  let startX = 0;
  let startY = 0;
  let tracking = false;
  let pulling = false;
  let pullY = 0;
  let springTimer = null;
  let snapTimer = null;
  let ptrVariantIdx = 0;
  let ptrCycleTimer = null;
  let ptrCycleIntervalMs = 0;

  function renderPtrKindle(idx, mode = 'normal', animateSwap = false) {
    const slot = document.getElementById('ptrKindle');
    if (!slot) return;
    const v = PTR_KINDLE_VARIANTS[((idx % PTR_KINDLE_VARIANTS.length) + PTR_KINDLE_VARIANTS.length) % PTR_KINDLE_VARIANTS.length];
    const doneOverlay = mode === 'done'
      ? `<rect x="${v.screen.x}" y="${v.screen.y}" width="${v.screen.w}" height="${v.screen.h}" rx="${v.screen.rx}" fill="var(--ok)"/>
         <path d="${v.check}" stroke="#ffffff" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" fill="none"/>`
      : '';
    slot.innerHTML = `<svg class="ptr-kindle-svg" viewBox="0 0 24 24" data-variant="${v.id}" aria-hidden="true">${v.body}${doneOverlay}</svg>`;
    if (animateSwap) {
      slot.classList.remove('is-swap');
      void slot.offsetWidth;
      slot.classList.add('is-swap');
    } else {
      slot.classList.remove('is-swap');
    }
  }

  function startPtrCycle(intervalMs) {
    const reduced = window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    const effective = reduced ? 650 : intervalMs;
    if (ptrCycleTimer && ptrCycleIntervalMs === effective) return;
    stopPtrCycle();
    ptrCycleIntervalMs = effective;
    ptrCycleTimer = setInterval(() => {
      const bg = document.getElementById('ptrBg');
      if (bg && bg.classList.contains('is-done')) return;
      ptrVariantIdx = (ptrVariantIdx + 1) % PTR_KINDLE_VARIANTS.length;
      renderPtrKindle(ptrVariantIdx, 'normal', !reduced);
    }, effective);
  }

  function stopPtrCycle() {
    if (ptrCycleTimer) {
      clearInterval(ptrCycleTimer);
      ptrCycleTimer = null;
    }
    ptrCycleIntervalMs = 0;
  }

  renderPtrKindle(ptrVariantIdx, 'normal', false);

  function pullBlocked() {
    return useBookcaseView() || S.isBusy || S.restarting || document.hidden ||
      document.documentElement.classList.contains('is-modal-open') ||
      !!document.querySelector('.modal-backdrop.is-open, .popover.is-open, .auth-gate.is-open, .wp-lightbox.is-open');
  }

  function syncPtrPosition() {
    const bg = document.getElementById('ptrBg');
    const views = document.querySelector('main.views');
    if (!bg || !views) return;
    bg.style.top = `${views.offsetTop}px`;
  }
  window._syncPtrPosition = syncPtrPosition;
  window.addEventListener('resize', syncPtrPosition, { passive: true });

  function canStartPull(target) {
    if (S.pullRefreshing || pullBlocked()) return false;
    if (target && target.closest && target.closest('.nav-wrap, .topbar')) return false;
    let el = target && target.nodeType === 1 ? target : (target ? target.parentElement : null);
    while (el && el !== document.body && el !== document.documentElement) {
      if (el.scrollTop > 1 && el.scrollHeight > el.clientHeight + 1) {
        return false;
      }
      el = el.parentElement;
    }
    if ((window.scrollY || document.documentElement.scrollTop || 0) > 1) return false;
    return true;
  }

  function applyPullVisual(y, isRefreshingState) {
    const shell = document.querySelector('.shell');
    const views = document.querySelector('main.views');
    const bg = document.getElementById('ptrBg');
    const txt = document.getElementById('ptrText');
    if (!shell || !views || !bg) return;
    syncPtrPosition();
    const doneState = bg.classList.contains('is-done');

    const yPx = y > 0.5 ? `${y.toFixed(1)}px` : '0px';
    shell.style.setProperty('--ptr-y', yPx);
    views.style.transform = y > 0.5 ? `translate3d(0, ${yPx}, 0)` : '';
    shell.classList.toggle('is-pulling', y > 0.5 && !isRefreshingState);
    shell.classList.toggle('is-ptr-refreshing', !!isRefreshingState);

    const progress = Math.max(0, Math.min(1, y / THRESHOLD));
    bg.style.opacity = y > 2 ? String(Math.min(1, progress * 1.15)) : '0';
    bg.classList.toggle('is-ready', !isRefreshingState && y >= THRESHOLD);
    bg.classList.toggle('is-refreshing', !!isRefreshingState);
    bg.classList.toggle('is-wobbling', y > 4 && !doneState);

    if (!doneState) {
      if (isRefreshingState) {
        startPtrCycle(320);
      } else if (y > 4) {
        startPtrCycle(y >= THRESHOLD ? 320 : 380);
      } else {
        stopPtrCycle();
      }
    }
    if (txt && !doneState) {
      if (isRefreshingState) {
        txt.textContent = '正在刷新';
      } else if (y >= THRESHOLD) {
        txt.textContent = '松手刷新';
      } else {
        txt.textContent = '下拉刷新';
      }
    }
  }

  function springBack() {
    const shell = document.querySelector('.shell');
    const bg = document.getElementById('ptrBg');
    stopPtrCycle();
    if (!shell) return;
    clearTimeout(springTimer);
    clearTimeout(snapTimer);
    shell.classList.remove('is-ptr-snap');
    shell.classList.add('is-ptr-spring');
    applyPullVisual(0, false);
    if (bg) {
      bg.classList.remove('is-wobbling');
      bg.style.opacity = '0';
    }
    springTimer = setTimeout(() => {
      shell.classList.remove('is-ptr-spring');
      shell.style.removeProperty('--ptr-y');
    }, 300);
  }

  function refreshVisibleTab() {
    if (S.tab === 0) return [loadReadingStats(true)];
    if (S.tab === 1) {
      const tasks = [loadBooks()];
      if (S.shelfMode === 'notes' && typeof loadAllNotesHub === 'function') tasks.push(loadAllNotesHub(true));
      return tasks;
    }
    if (S.tab === 2) {
      if (typeof ZL !== 'undefined' && ZL.engine === 'webdav' && typeof loadWebdavStatus === 'function') {
        return [loadWebdavStatus(true)];
      }
      return [loadSources(false)];
    }
    if (S.mgmtTab === 'files') return [loadFilesDir(S.filesPath || '', true)];
    if (S.mgmtTab === 'wallpaper') return [loadWallpapers()];
    return [loadSecuritySettings(), loadSyncPanel(false), loadWebdavConfig(), ...loadSettingsRows(true)];
  }

  async function runRefreshAction() {
    const startAt = Date.now();
    const wasOnline = !!S.online;
    let message = '刷新失败';
    let success = false;
    let timer;
    const statusDeadline = new Promise(resolve => { timer = setTimeout(() => resolve(null), 4200); });
    try {
      const status = await Promise.race([wasOnline ? refreshStatus(3500) : retryConnection(), statusDeadline]);
      clearTimeout(timer);
      timer = null;
      if (status === null) { message = '刷新超时'; return; }
      if (!status || !S.authenticated) {
        if (!S.online) message = '仍未连上 Kindle';
        return;
      }
      // Compare against the HTML we loaded, not S.status, which polling can overwrite.
      const page = document.documentElement.dataset;
      if ((page.uiHash && status.uiHash && page.uiHash !== status.uiHash) ||
          (page.boxVersion && status.version && page.boxVersion !== status.version)) {
        if (pullBlocked()) {
          message = '操作完成后请再次下拉';
        } else {
          message = '正在更新页面…';
          location.reload();
        }
        return;
      }
      const tabDeadline = new Promise(resolve => { timer = setTimeout(() => resolve(null), 5500); });
      const results = await Promise.race([Promise.allSettled(refreshVisibleTab()), tabDeadline]);
      if (results === null) { message = '刷新超时'; return; }
      success = results.every(r => r.status === 'fulfilled' && r.value) && S.authenticated && S.online;
      message = success ? '刷新成功' : '部分数据未刷新';
    } catch (_) {
      message = '刷新失败';
    } finally {
      clearTimeout(timer);
      const elapsed = Date.now() - startAt;
      const wait = Math.max(0, 480 - elapsed);
      setTimeout(() => {
        stopPtrCycle();
        const bg = document.getElementById('ptrBg');
        const txt = document.getElementById('ptrText');
        if (bg) {
          bg.classList.remove('is-refreshing', 'is-wobbling');
          bg.classList.toggle('is-done', success);
        }
        if (success) renderPtrKindle(ptrVariantIdx, 'done', false);
        if (txt) txt.textContent = message;
        setTimeout(() => {
          S.pullRefreshing = false;
          springBack();
          setTimeout(() => {
            if (bg) bg.classList.remove('is-done');
            renderPtrKindle(ptrVariantIdx, 'normal', false);
          }, 320);
        }, 650);
      }, wait);
    }
  }

  document.addEventListener('touchstart', (e) => {
    if (!e.touches || e.touches.length !== 1) return;
    if (!canStartPull(e.target)) {
      tracking = false;
      return;
    }
    startX = e.touches[0].clientX;
    startY = e.touches[0].clientY;
    tracking = true;
    pulling = false;
    pullY = 0;
    const shell = document.querySelector('.shell');
    clearTimeout(springTimer);
    clearTimeout(snapTimer);
    syncPtrPosition();
    if (shell) shell.classList.remove('is-ptr-spring', 'is-ptr-snap');
  }, { passive: true });

  document.addEventListener('touchmove', (e) => {
    if (!tracking || S.pullRefreshing || !e.touches || e.touches.length !== 1) return;
    const dx = e.touches[0].clientX - startX;
    const dy = e.touches[0].clientY - startY;
    if (!pulling) {
      if (dy < 0 || Math.abs(dx) > Math.abs(dy)) {
        tracking = false;
        return;
      }
      if (dy > 8 && Math.abs(dy) > Math.abs(dx) * 1.25) {
        if (!canStartPull(e.target)) {
          tracking = false;
          return;
        }
        pulling = true;
      } else {
        return;
      }
    }
    e.preventDefault();
    const effective = Math.max(0, dy - 8);
    pullY = Math.min(MAX_PULL, effective * 0.48);
    applyPullVisual(pullY, false);
  }, { passive: false });

  function finishTouch() {
    if (!tracking) return;
    tracking = false;
    if (!pulling) return;
    pulling = false;
    if (pullY >= THRESHOLD) {
      S.pullRefreshing = true;
      const shell = document.querySelector('.shell');
      clearTimeout(snapTimer);
      if (shell) {
        shell.classList.remove('is-ptr-spring');
        shell.classList.add('is-ptr-snap');
      }
      applyPullVisual(HOLD_Y, true);
      snapTimer = setTimeout(() => {
        if (shell) shell.classList.remove('is-ptr-snap');
      }, 260);
      runRefreshAction();
    } else {
      springBack();
    }
  }

  document.addEventListener('touchend', finishTouch, { passive: true });
  document.addEventListener('touchcancel', finishTouch, { passive: true });
})();

/* Horizontal Swipe Switching for Shelf (Books/Notes) & Device Sub-Tabs */
(function initSubTabSwipe() {
  const MGMT_KEYS = ['wallpaper', 'files', 'settings'];
  let active = false;
  let lock = '';
  let startX = 0;
  let startY = 0;
  let startT = 0;
  let lastDx = 0;
  let lastOffset = 0;
  let tab = -1;
  let curIdx = 0;
  let maxIdx = 0;
  let paneEl = null;

  function swipeBlocked() {
    return S.pullRefreshing || S.isBusy || S.restarting || document.hidden ||
      document.documentElement.classList.contains('is-modal-open') ||
      !!document.querySelector('.modal-backdrop.is-open, .popover.is-open, .auth-gate.is-open, .wp-lightbox.is-open, .csel.is-open');
  }

  function hasHorizScroller(target, boundary) {
    let el = target && target.nodeType === 1 ? target : target?.parentElement;
    while (el && el !== boundary && el !== document.body) {
      const ox = getComputedStyle(el).overflowX;
      if ((ox === 'auto' || ox === 'scroll') && el.scrollWidth > el.clientWidth + 2) return true;
      el = el.parentElement;
    }
    return false;
  }

  function shouldIgnoreTarget(target, curTab) {
    if (!target?.closest) return false;
    if (target.closest('input, textarea, select, [contenteditable], .nav-wrap, .topbar, .shelf-batch-actions, .csel-menu, [data-no-swipe]')) return true;
    if (curTab === 1) {
      if (useBookcaseView() || S.shelfMultiMode) return true;
      if (target.closest('#shelfModeSeg')) return true;
      return hasHorizScroller(target, document.getElementById('view1'));
    }
    if (curTab === 3) {
      if (target.closest('#wpDeviceStage, #wpAppearanceBar, #wpModePillBar, .wp-filmstrip, #fmCrumb, #deviceCard, #mgmtTabSeg')) return true;
      return hasHorizScroller(target, document.getElementById('view3'));
    }
    return true;
  }

  function getActivePane(curTab) {
    if (curTab === 1) return document.getElementById(S.shelfMode === 'notes' ? 'shelfNotesPane' : 'shelfBooksPane');
    if (curTab === 3) return document.getElementById('mgmtPane_' + S.mgmtTab);
    return null;
  }

  document.addEventListener('touchstart', (e) => {
    active = false;
    lock = '';
    lastDx = 0;
    lastOffset = 0;
    paneEl = null;
    if (!e.touches || e.touches.length !== 1) return;
    if ((S.tab !== 1 && S.tab !== 3) || swipeBlocked()) return;
    if (shouldIgnoreTarget(e.target, S.tab)) return;
    const viewEl = document.getElementById(S.tab === 1 ? 'view1' : 'view3');
    if (!viewEl?.contains(e.target)) return;
    tab = S.tab;
    if (tab === 1) {
      curIdx = S.shelfMode === 'notes' ? 1 : 0;
      maxIdx = 1;
    } else {
      curIdx = Math.max(0, MGMT_KEYS.indexOf(S.mgmtTab));
      maxIdx = MGMT_KEYS.length - 1;
    }
    paneEl = getActivePane(tab);
    if (!paneEl) return;
    startX = e.touches[0].clientX;
    startY = e.touches[0].clientY;
    startT = Date.now();
    active = true;
  }, { passive: true });

  document.addEventListener('touchmove', (e) => {
    if (!active || !e.touches || e.touches.length !== 1) return;
    const dx = e.touches[0].clientX - startX;
    const dy = e.touches[0].clientY - startY;
    if (!lock) {
      if (Math.hypot(dx, dy) < 10) return;
      if (Math.abs(dx) > Math.abs(dy) * 1.35) {
        if (swipeBlocked()) { active = false; return; }
        lock = 'h';
      } else {
        lock = 'v';
        active = false;
        return;
      }
    }
    if (lock !== 'h') return;
    e.preventDefault();
    lastDx = dx;
    if (navReducedMotion.matches || !paneEl) return;
    const step = dx < 0 ? 1 : -1;
    const hasNeighbor = curIdx + step >= 0 && curIdx + step <= maxIdx;
    lastOffset = hasNeighbor
      ? Math.max(-36, Math.min(36, dx * 0.22))
      : Math.max(-14, Math.min(14, dx * 0.08));
    paneEl.style.transform = `translate3d(${lastOffset.toFixed(1)}px, 0, 0)`;
    paneEl.style.opacity = hasNeighbor ? String((1 - Math.min(0.18, Math.abs(lastOffset) / 180)).toFixed(3)) : '1';
  }, { passive: false });

  function finishSwipe(cancelled) {
    if (!active) return;
    const wasH = lock === 'h';
    const dx = lastDx;
    const off = lastOffset;
    const el = paneEl;
    const curTab = tab;
    const idx = curIdx;
    const max = maxIdx;
    const elapsed = Date.now() - startT;
    active = false;
    lock = '';
    paneEl = null;
    if (!wasH || !el) return;
    el.style.transform = '';
    el.style.opacity = '';
    const step = dx < 0 ? 1 : -1;
    const nextIdx = idx + step;
    const hasNeighbor = nextIdx >= 0 && nextIdx <= max;
    const triggered = !cancelled && hasNeighbor &&
      (Math.abs(dx) >= 48 || (Math.abs(dx) >= 28 && elapsed < 260));
    if (triggered && S.tab === curTab && !swipeBlocked()) {
      if (curTab === 1) switchShelfMode(nextIdx === 1 ? 'notes' : 'books', { animate: true });
      else if (curTab === 3) setMgmtTab(MGMT_KEYS[nextIdx], nextIdx);
      return;
    }
    if (!navReducedMotion.matches && Math.abs(off) > 1 && el.animate) {
      el.animate([
        { transform: `translate3d(${off.toFixed(1)}px, 0, 0)`, opacity: el.style.opacity || 1 },
        { transform: 'translate3d(0, 0, 0)', opacity: 1 }
      ], { duration: 180, easing: 'cubic-bezier(.22,.75,.25,1)' });
    }
  }

  document.addEventListener('touchend', () => finishSwipe(false), { passive: true });
  document.addEventListener('touchcancel', () => finishSwipe(true), { passive: true });
})();

/* Batch Update Modal (Multi-Kindle Host Relay) */
function collectBatchDevices() {
  const selfName = getMenuCurrentDeviceName(S.status);
  const selfDev = {
    isSelf: true,
    deviceId: 'self',
    name: selfName,
    version: S.status?.version || '',
    legadoVersion: S.status?.legadoVersion || '',
    legadoRunning: !!(S.status?.legadoRunning),
    needsPin: false,
    peerIdx: -1,
    ip: S.status?.ip || '',
    port: S.status?.port || 9527
  };
  const out = [selfDev];
  (S.syncPeers || []).forEach((p, idx) => {
    if (!p || !p.online) return;
    out.push({
      isSelf: false,
      deviceId: p.deviceId,
      name: p.deviceAlias || p.deviceName || p.modelCode || p.ip,
      version: p.version || '',
      legadoVersion: p.legadoVersion || '',
      legadoRunning: !!p.legadoRunning,
      needsPin: !!p.needsPin,
      peerIdx: idx,
      ip: p.ip || '',
      port: p.port || 9527
    });
  });
  return out;
}

function openBatchUpdateModal() {
  const bu = S.batchUpdate;
  bu.rowStatus = {};
  const devs = collectBatchDevices();
  devs.forEach(d => {
    if (bu.boxSelected[d.deviceId] === undefined) {
      bu.boxSelected[d.deviceId] = !d.needsPin;
    }
    if (bu.legSelected[d.deviceId] === undefined) {
      bu.legSelected[d.deviceId] = !d.needsPin && (!d.legadoRunning || bu.autoStopLegado);
    }
  });
  openModal('batchUpdateModal');
  renderBatchUpdateModal();
  loadSyncPeers(false).then(() => {
    if (document.getElementById('batchUpdateModal')?.classList.contains('is-open')) {
      const freshDevs = collectBatchDevices();
      freshDevs.forEach(d => {
        if (bu.boxSelected[d.deviceId] === undefined) bu.boxSelected[d.deviceId] = !d.needsPin;
        if (bu.legSelected[d.deviceId] === undefined) bu.legSelected[d.deviceId] = !d.needsPin && (!d.legadoRunning || bu.autoStopLegado);
      });
      renderBatchUpdateModal();
    }
  }).catch(() => {});
  checkBatchBoxRelease(false);
  checkBatchLegadoRelease(false);
}

function closeBatchUpdateModal() {
  if (S.batchUpdate?.running) {
    toast('批量更新进行中，请稍候', 'warn');
    return;
  }
  closeModal('batchUpdateModal');
}

function toggleBatchChangelog() {
  S.batchUpdate.changelogOpen = !S.batchUpdate.changelogOpen;
  renderBatchUpdateModal();
}

function toggleBatchLegChangelog() {
  S.batchUpdate.legChangelogOpen = !S.batchUpdate.legChangelogOpen;
  renderBatchUpdateModal();
}

async function checkBatchBoxRelease(force) {
  const bu = S.batchUpdate;
  if (bu.checking) return;
  if (!force && bu.release) {
    renderBatchUpdateModal();
    return;
  }
  bu.checking = true;
  renderBatchUpdateModal();
  try {
    const r = await fetch('/api/self-update/check', { cache: 'no-store' });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json();
    if (!r.ok || !d.ok) throw new Error(d.error || '检查更新失败');
    bu.release = d;
  } catch (e) {
    if (force) toast(e.message || '检查更新失败', 'err');
  } finally {
    bu.checking = false;
    renderBatchUpdateModal();
  }
}

async function checkBatchLegadoRelease(force) {
  const bu = S.batchUpdate;
  if (bu.legChecking) return;
  if (!force && bu.legRelease) {
    renderBatchUpdateModal();
    return;
  }
  bu.legChecking = true;
  renderBatchUpdateModal();
  try {
    const r = await fetch(force ? '/api/legado/remote-check?force=1' : '/api/legado/remote-check', { cache: 'no-store' });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok) throw new Error(d.error || '无法连接 CNB 下载源');
    bu.legRelease = d;
    if (!S.legadoRemote) S.legadoRemote = d;
  } catch (e) {
    bu.legRelease = null;
    if (force) toast((e?.message || '无法连接 CNB 下载源') + '（可使用本地安装包更新）', 'warn');
  } finally {
    bu.legChecking = false;
    renderBatchUpdateModal();
  }
}

function toggleBatchAutoStop() {
  const bu = S.batchUpdate;
  if (bu.running) return;
  bu.autoStopLegado = !bu.autoStopLegado;
  if (!bu.autoStopLegado) {
    collectBatchDevices().forEach(d => {
      if (d.legadoRunning) bu.legSelected[d.deviceId] = false;
    });
  }
  renderBatchUpdateModal();
}

function toggleBatchDevice(scope, devId) {
  const bu = S.batchUpdate;
  if (bu.running) return;
  const devs = collectBatchDevices();
  const d = devs.find(x => x.deviceId === devId);
  if (!d) return;
  if (d.needsPin) {
    openPairPeerModal(d.peerIdx, 'batch');
    return;
  }
  if (scope === 'box') {
    bu.boxSelected[devId] = !bu.boxSelected[devId];
  } else {
    if (d.legadoRunning && !bu.autoStopLegado) {
      toast('请先开启「自动停止运行中的开源阅读」', 'warn');
      return;
    }
    bu.legSelected[devId] = !bu.legSelected[devId];
  }
  renderBatchUpdateModal();
}

function toggleBatchSelectAll(scope) {
  const bu = S.batchUpdate;
  if (bu.running) return;
  const devs = collectBatchDevices();
  if (scope === 'box') {
    const eligible = devs.filter(d => !d.needsPin);
    const allOn = eligible.length > 0 && eligible.every(d => !!bu.boxSelected[d.deviceId]);
    eligible.forEach(d => { bu.boxSelected[d.deviceId] = !allOn; });
  } else {
    const eligible = devs.filter(d => !d.needsPin && (!d.legadoRunning || bu.autoStopLegado));
    const allOn = eligible.length > 0 && eligible.every(d => !!bu.legSelected[d.deviceId]);
    eligible.forEach(d => { bu.legSelected[d.deviceId] = !allOn; });
  }
  renderBatchUpdateModal();
}

function renderBatchUpdateModal() {
  const modal = document.getElementById('batchUpdateModal');
  if (!modal) return;
  const bu = S.batchUpdate;
  const devs = collectBatchDevices();

  const badge = document.getElementById('buReleaseBadge');
  const chToggle = document.getElementById('buChangelogToggle');
  const chBody = document.getElementById('buChangelogBody');
  if (badge) {
    if (bu.checking) {
      badge.textContent = '检查更新…';
      badge.className = 'bu-badge';
    } else if (bu.release?.latestVersion) {
      badge.textContent = `最新 v${bu.release.latestVersion.replace(/^v/i, '')}`;
      badge.className = bu.release.hasUpdate ? 'bu-badge is-info' : 'bu-badge is-ok';
    } else {
      badge.textContent = '未能获取版本';
      badge.className = 'bu-badge is-warn';
    }
  }
  const notes = (bu.release?.releaseNotes || '').trim();
  if (chToggle && chBody) {
    if (notes) {
      chToggle.style.display = '';
      chToggle.textContent = bu.changelogOpen ? '更新日志 ▴' : '更新日志 ▾';
      chBody.style.display = bu.changelogOpen ? '' : 'none';
      chBody.textContent = notes;
    } else {
      chToggle.style.display = 'none';
      chBody.style.display = 'none';
    }
  }

  const legBadge = document.getElementById('buLegReleaseBadge');
  const legChToggle = document.getElementById('buLegChangelogToggle');
  const legChBody = document.getElementById('buLegChangelogBody');
  if (legBadge) {
    if (bu.legChecking) {
      legBadge.textContent = '检查更新…';
      legBadge.className = 'bu-badge';
    } else if (bu.legRelease?.latestVersion) {
      legBadge.textContent = `最新 v${bu.legRelease.latestVersion.replace(/^v/i, '')}`;
      legBadge.className = bu.legRelease.hasUpdate ? 'bu-badge is-info' : 'bu-badge is-ok';
    } else {
      legBadge.textContent = 'CNB 不可达 · 可用本地包';
      legBadge.className = 'bu-badge is-warn';
    }
  }
  const legNotes = (bu.legRelease?.releaseNotes || '').trim();
  if (legChToggle && legChBody) {
    if (legNotes) {
      legChToggle.style.display = '';
      legChToggle.textContent = bu.legChangelogOpen ? '更新日志 ▴' : '更新日志 ▾';
      legChBody.style.display = bu.legChangelogOpen ? '' : 'none';
      legChBody.textContent = legNotes;
    } else {
      legChToggle.style.display = 'none';
      legChBody.style.display = 'none';
    }
  }

  const sw = document.getElementById('buAutoStopSwitch');
  const hint = document.getElementById('buAutoStopHint');
  if (sw) {
    sw.classList.toggle('is-on', !!bu.autoStopLegado);
    sw.setAttribute('aria-checked', bu.autoStopLegado ? 'true' : 'false');
    sw.disabled = !!bu.running;
  }
  if (hint) {
    hint.textContent = bu.autoStopLegado ? '已开启：推送前将先自动退出阅读' : '关闭时将自动跳过正在阅读的机器';
  }

  const checkSvg = '<svg class="ic ic-xs" viewBox="0 0 24 24"><polyline points="20 6 9 17 4 12"/></svg>';
  const renderRows = (scope) => devs.map(d => {
    const map = scope === 'box' ? bu.boxSelected : bu.legSelected;
    const blockedRunning = scope === 'legado' && d.legadoRunning && !bu.autoStopLegado;
    const disabled = d.needsPin || blockedRunning;
    const selected = !disabled && !!map[d.deviceId];
    const st = bu.rowStatus[`${scope}:${d.deviceId}`];
    const verTxt = scope === 'box'
      ? (d.version ? `v${d.version.replace(/^v/i, '')}` : '未知版本')
      : (d.legadoVersion ? `v${d.legadoVersion.replace(/^v/i, '')}` : '未安装');

    let rightHtml = '';
    if (st) {
      const cls = st.state === 'ok' ? 'is-ok' : (st.state === 'err' ? 'is-err' : (st.state === 'run' ? 'is-run' : ''));
      rightHtml = `<span class="bu-status-tag ${cls}" title="${esc(st.text)}">${esc(st.text)}</span>`;
    } else if (d.needsPin) {
      rightHtml = `<button class="bu-chip-btn" type="button" onclick="event.stopPropagation();openPairPeerModal(${d.peerIdx},'batch')">去配对</button>`;
    } else if (blockedRunning) {
      rightHtml = `<span class="bu-status-tag">阅读中跳过</span>`;
    }

    return `<div class="bu-dev-row ${selected ? 'is-selected' : ''} ${disabled ? 'is-disabled' : ''}" onclick="toggleBatchDevice('${scope}','${esc(d.deviceId)}')">
      <div class="bu-dev-l">
        <span class="bu-check">${selected ? checkSvg : ''}</span>
        <div class="bu-dev-meta">
          <div class="bu-dev-name">${esc(d.name)}</div>
          <div class="bu-dev-sub">
            <span>${esc(verTxt)}</span>
            ${d.isSelf ? '<span class="bu-badge">本机</span>' : ''}
            ${scope === 'legado' && d.legadoRunning ? '<span class="bu-badge is-warn">阅读中</span>' : ''}
            ${d.needsPin ? '<span class="bu-badge is-warn">需验证</span>' : ''}
          </div>
        </div>
      </div>
      <div class="bu-dev-r">${rightHtml}</div>
    </div>`;
  }).join('');

  const boxListEl = document.getElementById('buBoxDevList');
  const legListEl = document.getElementById('buLegDevList');
  if (boxListEl) boxListEl.innerHTML = renderRows('box');
  if (legListEl) legListEl.innerHTML = renderRows('legado');

  const boxEligible = devs.filter(d => !d.needsPin);
  const boxChecked = boxEligible.filter(d => !!bu.boxSelected[d.deviceId]);
  const legEligible = devs.filter(d => !d.needsPin && (!d.legadoRunning || bu.autoStopLegado));
  const legChecked = legEligible.filter(d => !!bu.legSelected[d.deviceId]);

  const boxAllBtn = document.getElementById('buBoxSelectAllBtn');
  if (boxAllBtn) {
    boxAllBtn.textContent = (boxEligible.length > 0 && boxChecked.length === boxEligible.length) ? '取消全选' : '全选';
    boxAllBtn.disabled = !!bu.running || boxEligible.length === 0;
  }
  const legAllBtn = document.getElementById('buLegSelectAllBtn');
  if (legAllBtn) {
    legAllBtn.textContent = (legEligible.length > 0 && legChecked.length === legEligible.length) ? '取消全选' : '全选';
    legAllBtn.disabled = !!bu.running || legEligible.length === 0;
  }
  const recheckBtn = document.getElementById('buRecheckBtn');
  if (recheckBtn) recheckBtn.disabled = !!bu.running || !!bu.checking;
  const legRecheckBtn = document.getElementById('buLegRecheckBtn');
  if (legRecheckBtn) legRecheckBtn.disabled = !!bu.running || !!bu.legChecking;

  const boxOnlineBtn = document.getElementById('buBoxOnlineBtn');
  const boxLocalBtn = document.getElementById('buBoxLocalBtn');
  const legOnlineBtn = document.getElementById('buLegOnlineBtn');
  const legLocalBtn = document.getElementById('buLegLocalBtn');
  const closeBtn = document.getElementById('buCloseBtn');

  if (boxOnlineBtn) {
    boxOnlineBtn.disabled = !!bu.running || boxChecked.length === 0 || !bu.release?.downloadUrl;
    boxOnlineBtn.textContent = boxChecked.length > 0 ? `在线更新 (${boxChecked.length} 台)` : '在线更新';
  }
  if (boxLocalBtn) boxLocalBtn.disabled = !!bu.running || boxChecked.length === 0;
  if (legOnlineBtn) {
    legOnlineBtn.disabled = !!bu.running || legChecked.length === 0 || !bu.legRelease?.downloadUrl;
    legOnlineBtn.textContent = legChecked.length > 0 ? `在线更新 (${legChecked.length} 台)` : '在线更新';
  }
  if (legLocalBtn) legLocalBtn.disabled = !!bu.running || legChecked.length === 0;
  if (closeBtn) closeBtn.disabled = !!bu.running;
}

function stageBatchZipFile(file, scope) {
  return new Promise((resolve, reject) => {
    const wrap = document.getElementById(scope === 'box' ? 'buBoxProgWrap' : 'buLegProgWrap');
    const nameEl = document.getElementById(scope === 'box' ? 'buBoxProgName' : 'buLegProgName');
    const pctEl = document.getElementById(scope === 'box' ? 'buBoxProgPct' : 'buLegProgPct');
    const barEl = document.getElementById(scope === 'box' ? 'buBoxProgBar' : 'buLegProgBar');
    if (wrap) wrap.classList.add('is-open');
    if (nameEl) nameEl.textContent = `正在上传 ${file.name} 到宿主…`;
    if (pctEl) pctEl.textContent = '0%';
    if (barEl) barEl.style.width = '0%';

    const xhr = new XMLHttpRequest();
    xhr.open('POST', '/api/batch-update/stage');
    xhr.setRequestHeader('X-Filename', encodeURIComponent(file.name));
    xhr.upload.onprogress = (ev) => {
      if (ev.lengthComputable && ev.total > 0) {
        const pct = Math.min(99, Math.round((ev.loaded * 100) / ev.total));
        if (pctEl) pctEl.textContent = `${pct}%`;
        if (barEl) barEl.style.width = `${pct}%`;
      }
    };
    xhr.onload = () => {
      if (wrap) wrap.classList.remove('is-open');
      let d = {};
      try { d = JSON.parse(xhr.responseText || '{}'); } catch {}
      if (xhr.status === 401) {
        showAuthGate();
        reject(new Error('需要重新验证'));
        return;
      }
      if (xhr.status >= 200 && xhr.status < 300 && d.ok && d.stageId) {
        resolve(d.stageId);
      } else {
        reject(new Error(d.error || '上传安装包失败'));
      }
    };
    xhr.onerror = () => {
      if (wrap) wrap.classList.remove('is-open');
      reject(new Error('上传安装包时网络断开'));
    };
    xhr.send(file);
  });
}

function handleBatchBoxFile(files) {
  const f = files && files[0];
  if (!f) return;
  if (!f.name.toLowerCase().endsWith('.zip')) {
    toast('请选择 .zip 格式的 LegadoBox 安装包', 'warn');
    return;
  }
  runBatchUpdateFlow('box_local', { file: f });
}

function handleBatchLegadoFile(files) {
  const f = files && files[0];
  if (!f) return;
  if (!f.name.toLowerCase().endsWith('.zip')) {
    toast('请选择 .zip 格式的开源阅读安装包', 'warn');
    return;
  }
  runBatchUpdateFlow('legado_local', { file: f });
}

async function runBatchUpdateFlow(kind, opts = {}) {
  const bu = S.batchUpdate;
  if (bu.running) return;
  const scope = (kind === 'legado_local' || kind === 'legado_remote') ? 'legado' : 'box';
  const devs = collectBatchDevices();
  const selMap = scope === 'box' ? bu.boxSelected : bu.legSelected;
  const selected = devs.filter(d => {
    if (d.needsPin) return false;
    if (scope === 'legado' && d.legadoRunning && !bu.autoStopLegado) return false;
    return !!selMap[d.deviceId];
  });
  if (selected.length === 0) {
    toast('请先选择至少一台设备', 'warn');
    return;
  }

  const queue = selected.filter(d => !d.isSelf).concat(selected.filter(d => d.isSelf));
  if (kind === 'box_remote' && !bu.release?.downloadUrl) {
    toast('未获取到在线更新包地址，请先点重检', 'warn');
    return;
  }
  if (kind === 'legado_remote' && !bu.legRelease?.downloadUrl) {
    toast('未获取到 CNB 在线安装包地址，请点重检或使用本地安装包更新', 'warn');
    return;
  }

  bu.running = true;
  queue.forEach(d => {
    bu.rowStatus[`${scope}:${d.deviceId}`] = { state: 'wait', text: '排队中' };
  });
  renderBatchUpdateModal();

  let stageId = '';
  let okCount = 0;
  let failCount = 0;
  let selfRestarting = false;

  try {
    if (kind === 'box_local' || kind === 'legado_local') {
      if (!opts.file) throw new Error('未选择安装包');
      stageId = await stageBatchZipFile(opts.file, scope);
    }

    for (const d of queue) {
      bu.rowStatus[`${scope}:${d.deviceId}`] = {
        state: 'run',
        text: (kind === 'box_remote' || kind === 'legado_remote') ? '下载更新中…' : '推送更新中…'
      };
      renderBatchUpdateModal();

      const payload = {
        kind,
        deviceId: d.deviceId,
        ip: d.ip,
        port: d.port,
        stageId,
        autoStopLegado: !!bu.autoStopLegado
      };
      if (kind === 'box_remote') {
        payload.url = bu.release.downloadUrl;
        payload.sha256 = bu.release.expectedSha256 || '';
      } else if (kind === 'legado_remote') {
        payload.url = bu.legRelease.downloadUrl;
        payload.sha256 = bu.legRelease.expectedSha256 || '';
      }

      try {
        const r = await fetch('/api/batch-update/run', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(payload)
        });
        if (r.status === 401) {
          showAuthGate();
          throw new Error('会话已过期');
        }
        const res = await r.json().catch(() => ({}));
        if (!r.ok || !res.ok) {
          if (res.needsPin && d.peerIdx >= 0 && S.syncPeers?.[d.peerIdx]) {
            S.syncPeers[d.peerIdx].needsPin = true;
          }
          throw new Error(res.error || `更新失败 (${r.status})`);
        }
        okCount++;
        const doneText = d.isSelf && scope === 'box'
          ? '已写入，重启中…'
          : (res.newVersion ? `已更新 v${String(res.newVersion).replace(/^v/i, '')}` : '已完成');
        bu.rowStatus[`${scope}:${d.deviceId}`] = { state: 'ok', text: doneText };
        if (d.isSelf && scope === 'box') {
          selfRestarting = true;
        }
      } catch (err) {
        failCount++;
        bu.rowStatus[`${scope}:${d.deviceId}`] = { state: 'err', text: err.message || '失败' };
      }
      renderBatchUpdateModal();
    }

    if (selfRestarting) {
      toast(`批量更新完成（成功 ${okCount} 台${failCount ? `，失败 ${failCount} 台` : ''}），本机正在重启…`, failCount ? 'warn' : 'ok');
      waitForSelfRestart(S.status?.bootId || '', { forceReload: true, prevVersion: S.status?.version || '' });
    } else if (failCount === 0) {
      toast(`已成功更新 ${okCount} 台 Kindle`, 'ok');
    } else {
      toast(`批量更新完成：成功 ${okCount} 台，失败 ${failCount} 台`, 'warn');
    }
  } catch (e) {
    toast(e.message || '批量更新失败', 'err');
  } finally {
    if (stageId && !selfRestarting) {
      fetch(`/api/batch-update/stage?stageId=${encodeURIComponent(stageId)}`, { method: 'DELETE' }).catch(() => {});
    }
    bu.running = false;
    renderBatchUpdateModal();
    if (!selfRestarting) {
      refreshStatus();
      loadSyncPeers(false).catch(() => {});
    }
  }
}

async function checkNativeMarks(repair) {
  const list = document.getElementById('nativeMarkIssues');
  const retry = document.getElementById('stRecheckBtn');
  if (retry.disabled || S.legadoStorageBusy) return;
  retry.disabled = true;
  list.textContent = '';
  async function submit(payload) {
    const response = await fetch('/api/reader/repair', {
      method: 'POST', headers: {'Content-Type':'application/json'},
      body: JSON.stringify(payload)
    });
    const data = await response.json();
    if (!response.ok || !data.ok) throw new Error(data.error || '检查失败');
    return data;
  }
  try {
    if (repair) {
      retry.textContent = '正在备份并修复…';
      await submit(repair);
      toast('已备份并修复本书标注', 'ok');
    }
    retry.textContent = '正在检查…';
    const {rows} = await submit({});
    if (!rows.length) list.innerHTML = '<div class="sync-box">当前书架未发现异常标注</div>';
    for (const row of rows) {
      const line = document.createElement('div');
      line.className = 'dict-pack-row';
      line.innerHTML = `<div class="dict-pack-info" style="overflow-wrap:anywhere">
        <div class="dict-pack-title">${esc(row.name)}</div>
        <div class="dict-pack-meta">${esc(row.error || row.count + ' 条可修复')}</div></div>`;
      if (row.revision) {
        const fix = document.createElement('button');
        fix.className = 'btn btn-soft btn-sm';
        fix.textContent = '备份并修复';
        fix.onclick = () => openConfirm('修复本书标注', '先保存原件，再按原文补全书签或缩短超限前后文。笔记全文保留。', '修复', false,
          () => checkNativeMarks({id: row.id, revision: row.revision}));
        line.appendChild(fix);
      }
      list.appendChild(line);
    }
  } catch (e) {
    list.innerHTML = `<div class="sync-box">${esc(e.message)}</div>`;
  } finally {
    retry.disabled = false;
    retry.textContent = '重新检查';
  }
}
