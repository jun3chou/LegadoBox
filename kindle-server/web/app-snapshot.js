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
    'knownPeersCount', 'lanSyncEnabled', 'pendingReadingFlush', 'requirePin', 'medals',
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
