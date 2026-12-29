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
  bindPinBoxGroup('pairPinBoxes', 'pairPinErr', () => submitPairPeer());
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
    setTimeout(run, 0);
  }
})();
