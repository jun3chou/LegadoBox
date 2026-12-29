const bridge = window.BoxReader || null;
const $ = (id) => document.getElementById(id);

const state = {
  bookId: '',
  name: '',
  author: '',
  format: 'txt',
  online: false,
  chapters: [],
  txtParts: false,
  progress: { chapter: '', chapterIndex: 0, offset: 0, context: '', finished: false },
  annotations: [],
  fonts: [],
  settings: {
    theme: 'sepia',
    fontSize: 19,
    lineHeight: 1.85,
    marginH: 25,
    marginTop: 8,
    marginBottom: 8,
    fontFamily: 'system-serif',
    pageMode: 'paged',
    screenDirection: 'system',
    landscapeLayout: 'spread',
    volumeTurn: true,
    keepScreenOn: true,
    firstLineIndent: true,
    paragraphSpacing: true,
    activeType: -1,
    customTypes: [null, null],
    paperStyle: 'pure',
    tapLeftNext: false,
    followSystemDark: false,
    bionicReading: false,
    showTopStatus: true,
    showClock: true,
    showProgress: true,
    fontWeight: 400,
    chapterStyle: 'landscape',
    showLine: false,
    turnSpeed: 'normal',
    motion: true,
    pullBookmark: true,
    pinchFont: true,
    swipeProgress: true,
    twoTapNight: true,
    haptic: true
  },
  syncStatus: 'offline',
  lastSyncError: '',
  syncedAnchor: null,
  pendingBackJumpAction: null,
  systemDark: false,
  lastDayTheme: 'light',
  readingSecIsTotal: false,
  progSliderMode: 'chapter',
  tocReversed: false,
  searchQuery: '',
  searchResults: [],
  searchLoading: false,
  chapterIndex: 0,
  pageIndex: 0,
  totalPages: 1,
  spread: false,
  pageStep: 360,
  plainText: '',
  normText: '',
  normToPlain: [],
  textMap: [],
  hudOpen: false,
  hudPanelOpen: null,
  drawerTab: 'toc',
  pendingSel: null,
  draftNoteTarget: null,
  editingAnnId: null,
  bookReadingSec: 0,
  phoneReadingSec: 0,
  activeSeconds: 0,
  lastActivityMs: Date.now(),
  brightness: 0.5,
  lastJumpFrom: null,
  progressTouched: false,
  bionicWrapped: false,
  statusMode: (() => {
    try { return localStorage.getItem('rb_status_mode') === 'book' ? 'book' : 'chapter'; } catch (_) { return 'chapter'; }
  })()
};

let scrollFrame = 0;
let saveTimer = null;
let toastTimer = null;
let brightTimer = null;
let selCheckTimer = null;
let flashTimer = null;
const defaultSettings = { ...state.settings };
const maxVerticalMargin = 120;
function verticalMargins(source) {
  // Both the current settings and custom presets used to store one margin.
  const legacy = Number.isFinite(source.marginV) ? Math.min(40, source.marginV) : defaultSettings.marginTop;
  const margin = value => Math.max(0, Math.min(maxVerticalMargin, Math.round(Number.isFinite(value) ? value : legacy)));
  return { marginTop: margin(source.marginTop), marginBottom: margin(source.marginBottom) };
}
const typeKeys = ['fontSize', 'marginH', 'fontWeight', 'fontFamily', 'lineHeight', 'firstLineIndent', 'paragraphSpacing'];
function typographyOf(source) {
  const values = verticalMargins(source);
  for (const key of typeKeys) {
    const value = source[key];
    values[key] = typeof value === typeof defaultSettings[key] ? value : defaultSettings[key];
  }
  return values;
}
const presets = [[17, 1.6, 20, 4], [19, 1.85, 25, 8], [21, 2, 30, 12]];
const footerPresets = { mini: [false, false, true], classic: [true, true, true], hidden: [false, false, false] };
const reducedMotion = window.matchMedia('(prefers-reduced-motion: reduce)');
const animateTurns = () => state.settings.pageMode !== 'instant' && !reducedMotion.matches;
const isNight = theme => theme === 'dark' || theme === 'black';
let bookmarkSource, bookmarkLayout, bookmarkList, bookmarkPoints;
let syncAnchorTimer = null;
let pendingSyncFlash = false;
let chapAnimSeq = 0;
let initialRestoreAnchor = null;
// A resize event arrives after the columns have already reflowed. Keep the
// position of the last navigation independent of the current viewport.
let readingPosition = null;
let scrollCandidate = null;
let layoutWidth = 0, layoutHeight = 0;
let ignoreScrollUntilMs = 0;
let lastHapticMs = 0;
let curlLayout = 0;
// Navigation rows can share a spine document or TXT part. Keep state.chapters and all
// persisted progress, annotation and preload indices in Kindle coordinates.
const toc = [];
const bookmarkTocRows = new WeakMap();
let tocGroups = null;
let txtToc = false;
let tocIndex = 0;
let nativeCurlSeq = 0;
let nativeCurlActive = false;
let nativeCurlOrigin = null;
let nativeCurlTarget = null;
let nativeCurlWatchdog = null;
// Bound the tail of a burst so tapping cannot leave seconds of automatic turns.
const queuedCurlTaps = [];
const maxQueuedCurlTaps = 3;
let searchTimer = null;
let preloadTimer = null;
let lookupReqSeq = 0;
let lookupTargetQuery = '';
let lookupSearchMode = false;
let lookupSearchLoading = false;
const loadedFontFaces = new Set();
const chapterCache = new Map();

function formatReadingDuration(totalSec) {
  const sec = Math.max(0, Number(totalSec || 0));
  if (sec <= 0) return '0 分钟';
  const mins = Math.max(1, Math.round(sec / 60));
  if (mins < 60) return `${mins} 分钟`;
  const hrs = Math.floor(mins / 60);
  const rem = mins % 60;
  if (hrs >= 10 || (hrs > 0 && window.innerWidth < 380)) return hrs + '时' + (rem ? rem + '分' : '');
  return rem > 0 ? `${hrs} 小时 ${rem} 分` : `${hrs} 小时`;
}

function readEpubToc() {
  if (state.format !== 'epub' || !bridge.loadEpubResourceText) return null;
  const parser = new DOMParser();
  function xml(path) {
    const text = bridge.loadEpubResourceText(path);
    if (!text || text.length > 2 * 1024 * 1024) return null;
    const doc = parser.parseFromString(text, 'application/xml');
    return doc.querySelector('parsererror') ? null : doc;
  }
  function resolve(base, href) {
    if (!href || /^(?:[a-z][\w+.-]*:|\/\/)/i.test(href.trim())) return null;
    try {
      const url = new URL(href, 'https://reader.local/' + base);
      if (url.origin !== 'https://reader.local') return null;
      return { path: decodeURIComponent(url.pathname.slice(1)), fragment: decodeURIComponent(url.hash.slice(1)) };
    } catch (_) { return null; }
  }
  try {
    const opf = xml('META-INF/container.xml')?.querySelector('rootfile')?.getAttribute('full-path');
    const pkg = opf && xml(opf);
    if (!pkg) return null;
    const paths = new Map();
    state.chapters.forEach((ch, index) => {
      const path = ch.path?.replace(/\\/g, '/').replace(/^\/+/, '');
      if (!path) return;
      paths.set(path, index);
      const relative = resolve(opf, path);
      if (relative) paths.set(relative.path, index);
    });
    const manifest = [...pkg.querySelectorAll('manifest > item')];
    const nav = manifest.find(el => el.getAttribute('properties')?.split(/\s+/).includes('nav'));
    const id = pkg.querySelector('spine')?.getAttribute('toc');
    const ncx = (id && manifest.find(el => el.id === id))
      || manifest.find(el => el.getAttribute('media-type') === 'application/x-dtbncx+xml');
    for (const source of [nav, ncx]) {
      const path = resolve(opf, source?.getAttribute('href'))?.path;
      const doc = path && xml(path);
      if (!doc) continue;
      const groups = state.chapters.map(() => []);
      const seen = new Set();
      function add(href, label) {
        const target = resolve(path, href);
        const index = paths.get(target?.path);
        const title = label?.replace(/\s+/g, ' ').trim();
        if (index == null || !title) return;
        const key = index + '#' + target.fragment;
        if (seen.has(key)) return;
        seen.add(key);
        groups[index].push({ index, title, fragment: target.fragment });
      }
      if (source === nav) {
        const list = [...doc.querySelectorAll('nav')].find(el =>
          el.getAttribute('epub:type')?.split(/\s+/).includes('toc') || el.getAttribute('role') === 'doc-toc');
        list?.querySelectorAll('a[href]').forEach(a => add(a.getAttribute('href'), a.textContent));
      } else {
        for (const point of doc.querySelectorAll('navMap navPoint')) {
          add(point.querySelector(':scope > content')?.getAttribute('src'),
            point.querySelector(':scope > navLabel > text')?.textContent);
        }
      }
      if (groups.some(group => group.length > 1)) return groups;
    }
  } catch (_) { /* A missing or malformed navigation file must not block reading. */ }
  return null;
}

function readTxtToc(rows) {
  const groups = state.chapters.map(() => []);
  const first = rows[0];
  if (first.index || first.paragraph) groups[0].push({ index: 0, title: '开篇' });
  for (const row of rows) {
    row.fragment = 'txt-heading-' + row.paragraph;
    groups[row.index].push(row);
  }
  return groups;
}

function markTxtHeadings(index) {
  const paragraphs = $('content').children;
  for (const row of tocGroups[index]) {
    if (!row.fragment) continue;
    const p = paragraphs[row.paragraph];
    if (!p) continue;
    const heading = document.createElement('h2');
    heading.id = row.fragment;
    heading.textContent = p.textContent;
    p.replaceWith(heading);
  }
}

function searchTitle(hit) {
  if (txtToc) {
    const group = tocGroups[hit.chapterIndex];
    let number = group.previous;
    for (const row of group) {
      if (row.searchOffset > hit.offset) break;
      number = row.number;
    }
    return toc[number].title;
  }
  return hit.chapterTitle || `第 ${(hit.chapterIndex || 0) + 1} 章`;
}

function loadChapterCached(idx) {
  if (chapterCache.has(idx)) {
    const val = chapterCache.get(idx);
    chapterCache.delete(idx);
    chapterCache.set(idx, val);
    return val;
  }
  if (!bridge || !bridge.loadChapter) return null;
  const res = JSON.parse(bridge.loadChapter(idx));
  if (res && res.ok) {
    chapterCache.set(idx, res);
    if (chapterCache.size > 3) {
      const oldest = chapterCache.keys().next().value;
      chapterCache.delete(oldest);
    }
  }
  return res;
}

function scheduleAdjacentPreload() {
  clearTimeout(preloadTimer);
  if (state.settings.pageMode === 'scroll') return;
  const nearEnd = state.totalPages <= 3 || state.pageIndex >= state.totalPages - 2;
  const nearStart = state.pageIndex <= 1;
  let target = -1;
  if (nearEnd && state.chapterIndex + 1 < state.chapters.length && !chapterCache.has(state.chapterIndex + 1)) {
    target = state.chapterIndex + 1;
  } else if (nearStart && state.chapterIndex > 0 && !chapterCache.has(state.chapterIndex - 1)) {
    target = state.chapterIndex - 1;
  }
  if (target < 0) return;
  preloadTimer = setTimeout(() => {
    try { loadChapterCached(target); } catch (_) {}
  }, 180);
}

function triggerHapticTick() {
  if (!state.settings.haptic) return;
  const now = Date.now();
  if (now - lastHapticMs < 32) return;
  lastHapticMs = now;
  if (bridge && bridge.hapticTick) {
    try { bridge.hapticTick(); return; } catch (_) {}
  }
  try { navigator.vibrate && navigator.vibrate(6); } catch (_) {}
}

function openSheet(id) {
  const el = $(id);
  if (!el) return;
  if (id === 'moreSheet') {
    $('readerApp').classList.add('settings-open');
    $('bottomHud').inert = true;
    showOptionsPage(false, false);
  }
  el.classList.add('is-open');
  el.setAttribute('aria-hidden', 'false');
  if (id === 'moreSheet' || id === 'drawerSheet') syncTopMenu();
}

let lastEditableFocused = false;
function isEditableTarget(node) {
  if (!node) return false;
  const el = node.nodeType === 1 ? node : node.parentElement;
  if (!el || !el.closest) return false;
  const target = el.closest('input, textarea, [contenteditable="true"], [contenteditable=""]');
  if (!target) return false;
  return !target.disabled && !target.readOnly;
}
function syncEditableFocus(focused) {
  const next = !!focused;
  if (next === lastEditableFocused) return;
  lastEditableFocused = next;
  if (bridge && typeof bridge.setEditableFocused === 'function') {
    try { bridge.setEditableFocused(next); } catch (_) {}
  }
}
document.addEventListener('touchstart', (e) => {
  if (isEditableTarget(e.target)) syncEditableFocus(true);
}, { capture: true, passive: true });
document.addEventListener('pointerdown', (e) => {
  if (isEditableTarget(e.target)) syncEditableFocus(true);
}, { capture: true, passive: true });
document.addEventListener('focusin', (e) => {
  syncEditableFocus(isEditableTarget(e.target));
}, true);
document.addEventListener('focusout', () => {
  setTimeout(() => syncEditableFocus(isEditableTarget(document.activeElement)), 0);
}, true);

function closeSheet(id) {
  const el = $(id);
  if (!el) return;
  if (document.activeElement && el.contains(document.activeElement)) {
    try { document.activeElement.blur(); } catch (_) {}
    syncEditableFocus(false);
  }
  // Leave the current page in place until the whole sheet is offscreen.
  if (id === 'moreSheet') {
    $('readerApp').classList.remove('settings-open');
    $('bottomHud').inert = !state.hudOpen;
  }
  if (id === 'conflictModal' && el.classList.contains('is-open')) {
    touchActivity();
    state.conflictClosedAt = Date.now();
  }
  el.classList.remove('is-open');
  el.setAttribute('aria-hidden', 'true');
  if (id === 'noteModal') {
    state.editingAnnId = null;
    state.draftNoteTarget = null;
  }
  if (id === 'moreSheet' || id === 'drawerSheet') syncTopMenu();
  if (id === 'drawerSheet') {
    clearTimeout(searchTimer);
    if (state.searchLoading && bridge && bridge.searchBook) bridge.searchBook('');
    state.searchLoading = false;
  }
  if (id === 'lookupSheet') {
    lookupSearchMode = false;
  }
}

function isSheetOpen(id) {
  const el = $(id);
  return !!(el && el.classList.contains('is-open'));
}

function showToast(msg, type) {
  const el = $('toast');
  if (!el || !msg) return;
  if (state.hudOpen) syncHudHeightVar();
  el.textContent = msg;
  el.classList.remove('is-ok', 'is-warn', 'is-err');
  if (type === 'ok' || type === 'warn' || type === 'err') {
    el.classList.add('is-' + type);
  }
  el.classList.add('is-open');
  el.setAttribute('aria-hidden', 'false');
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => {
    el.classList.remove('is-open');
    el.setAttribute('aria-hidden', 'true');
  }, 2400);
}

function touchActivity() {
  state.lastActivityMs = Date.now();
}

function updateClock() {
  const d = new Date();
  const hh = String(d.getHours()).padStart(2, '0');
  const mm = String(d.getMinutes()).padStart(2, '0');
  $('statusClock').textContent = `${hh}:${mm}`;
}

function updateDeviceStatus(ds) {
  if (!ds || typeof ds !== 'object') return;
  const wifiEl = $('sysWifiIcon');
  const batWrap = $('sysBatWrap');
  const batFill = $('sysBatFill');
  if (wifiEl) {
    wifiEl.toggleAttribute('hidden', typeof ds.wifi !== 'boolean');
    wifiEl.classList.toggle('is-off', !ds.wifi);
    wifiEl.setAttribute('aria-label', ds.wifi ? 'Wi-Fi 已连接' : 'Wi-Fi 未连接');
  }
  const pct = Number.isFinite(ds.batteryPct) ? Math.min(100, ds.batteryPct) : -1;
  if (pct >= 0 && batWrap && batFill) {
    const charging = !!ds.charging;
    const low = !charging && pct <= 15;
    const powerSave = !charging && !low && !!ds.powerSave;
    batWrap.removeAttribute('hidden');
    // The inset bar spans 15.5 SVG units. Keep a sliver visible down to 1%.
    batFill.setAttribute('width', String(pct === 0 ? 0 : Math.max(1.2, 15.5 * pct / 100)));
    batWrap.classList.toggle('is-charging', charging);
    batWrap.classList.toggle('is-low', low);
    batWrap.classList.toggle('is-powersave', powerSave);
    const label = charging ? '充电中' : low ? '低电量' : powerSave ? '省电模式' : '电量';
    batWrap.setAttribute('aria-label', label + ' ' + pct + '%');
  } else if (batWrap) {
    batWrap.setAttribute('hidden', '');
  }
}

function fontCssName(fileName) {
  return 'kf_' + String(fileName).replace(/[^a-zA-Z0-9]/g, '_');
}

function ensureFontFace(fileName) {
  if (!fileName || loadedFontFaces.has(fileName)) return;
  loadedFontFaces.add(fileName);
  const cssName = fontCssName(fileName);
  const style = document.createElement('style');
  style.textContent = `@font-face{font-family:"${cssName}";src:url("https://reader.local/fonts/${encodeURIComponent(fileName)}");font-display:block;}`;
  document.head.appendChild(style);
}

function isCustomFont(fontId) {
  return !!(fontId && fontId !== 'system-sans' && fontId !== 'system-serif');
}

function waitForCustomFont(fileName, timeoutMs) {
  if (!isCustomFont(fileName)) return Promise.resolve();
  ensureFontFace(fileName);
  if (!document.fonts || !document.fonts.load) return Promise.resolve();
  const cssName = fontCssName(fileName);
  return Promise.race([
    document.fonts.load(`16px "${cssName}"`).catch(() => {}),
    new Promise((resolve) => setTimeout(resolve, timeoutMs || 450))
  ]);
}

function relayoutAfterFontChange(fontName) {
  if (!isCustomFont(fontName)) return;
  waitForCustomFont(fontName, 450).then(() => {
    const anchor = initialRestoreAnchor || readingPosition || computeCurrentPosition();
    layoutPages();
    if (anchor && (anchor.offset > 0 || anchor.context || anchor.tocRow)) {
      jumpToProgress(anchor);
    }
    syncSlidersToState();
  });
}

function resolveFontDisplayName(id) {
  if (!id || id === 'system-sans') return '系统黑体';
  if (id === 'system-serif') return '系统宋体';
  const found = state.fonts.find(f => f.name === id);
  if (found && found.displayName) return found.displayName;
  return String(id).replace(/\.(ttf|otf|woff2?)$/i, '');
}

function setSliderVisual(trackId, fillId, thumbId, ratio, thumbText) {
  const r = Math.max(0, Math.min(1, ratio));
  const track = $(trackId);
  const fill = $(fillId);
  const thumb = $(thumbId);
  if (!track || !fill || !thumb) return;
  const position = 'calc(' + (r * 100) + '% + ' + (9 - r * 18) + 'px)';
  thumb.style.left = position;
  fill.style.width = position;
  if (trackId === 'chapTrack') return;
  const value = trackId === 'brightTrack' ? Math.round(state.brightness * 100) : thumbText;
  const label = String(value) + (trackId === 'brightTrack' ? '%' : '');
  track.setAttribute('aria-valuenow', String(value));
  thumb.dataset.value = label;
  $(trackId.replace('Track', 'Pct')).textContent = label;
}

function bindSlider(trackId, opts) {
  const track = $(trackId);
  if (!track) return;
  const prefix = trackId.replace('Track', '');
  if (opts.onStep) {
    $(prefix + 'DecBtn').onclick = () => opts.onStep(-1);
    $(prefix + 'IncBtn').onclick = () => opts.onStep(1);
  }
  let pointer = null;
  let rect;
  let frame = 0;
  function applyAt(e, commit) {
    const ratio = Math.max(0, Math.min(1, (e.clientX - rect.left - 9) / Math.max(1, rect.width - 18)));
    opts.onInput(ratio);
    if (commit && opts.onCommit) opts.onCommit(ratio);
  }
  track.addEventListener('pointerdown', e => {
    if (pointer !== null || !e.isPrimary) return;
    e.preventDefault();
    touchActivity();
    pointer = e.pointerId;
    rect = track.getBoundingClientRect();
    track.classList.add('is-dragging');
    track.setPointerCapture(pointer);
    applyAt(e, false);
  });
  track.addEventListener('pointermove', e => {
    if (pointer !== e.pointerId) return;
    cancelAnimationFrame(frame);
    frame = requestAnimationFrame(() => applyAt(e, false));
  });
  function finish(e) {
    if (pointer !== e.pointerId) return;
    pointer = null;
    cancelAnimationFrame(frame);
    track.classList.remove('is-dragging');
    if (e.type === 'pointerup') applyAt(e, true);
    else if (trackId === 'chapTrack') syncSlidersToState();
    else if (opts.onCommit) opts.onCommit();
  }
  ['pointerup', 'pointercancel', 'lostpointercapture'].forEach(name => track.addEventListener(name, finish));
  track.addEventListener('keydown', e => {
    const step = { ArrowLeft: -1, ArrowDown: -1, ArrowRight: 1, ArrowUp: 1 }[e.key];
    if (!step) return;
    e.preventDefault();
    if (opts.onStep) opts.onStep(step);
    else if (trackId === 'chapTrack') $(step < 0 ? 'hudPrevBtn' : 'hudNextBtn').click();
  });
}

function updateSegment(id, index) {
  const bar = $(id);
  bar.style.setProperty('--count', bar.children.length);
  bar.style.setProperty('--active', Math.max(0, index));
  bar.classList.toggle('is-custom', index < 0);
  Array.from(bar.children).forEach((btn, n) => {
    btn.classList.toggle('is-active', n === index);
    btn.setAttribute('aria-pressed', String(n === index));
  });
}

let layoutSignature = '';
function applySettingsToDom() {
  const s = state.settings;
  // Colors, feedback and button preferences do not change pagination.
  const signature = [s.pageMode, s.landscapeLayout, s.fontSize, s.lineHeight, s.marginH, s.marginTop, s.marginBottom, s.fontWeight, s.fontFamily,
    s.firstLineIndent, s.paragraphSpacing, s.bionicReading, s.chapterStyle, s.showTopStatus, s.showClock,
    s.showProgress, s.showLine].join('|');
  const relayout = layoutSignature !== signature;
  layoutSignature = signature;
  const anchor = relayout && state.textMap.length ? initialRestoreAnchor || readingPosition || computeCurrentPosition() : null;
  if (s.theme && !isNight(s.theme)) state.lastDayTheme = s.theme;
  const effTheme = (s.followSystemDark && state.systemDark && !isNight(s.theme)) ? 'dark' : (s.theme || 'light');
  document.documentElement.setAttribute('data-theme', effTheme);
  document.documentElement.classList.toggle('night', isNight(effTheme));
  document.documentElement.dataset.title = s.chapterStyle;
  document.documentElement.classList.toggle('no-motion', !s.motion);
  $('toggleNight').querySelector('span').textContent = isNight(effTheme) ? '日间' : '夜间';
  document.documentElement.setAttribute('data-paper', s.paperStyle || 'pure');

  const root = document.documentElement.style;
  root.setProperty('--rb-font-size', s.fontSize + 'px');
  root.setProperty('--rb-line-height', String(s.lineHeight));
  root.setProperty('--rb-pad-x', s.marginH + 'px');
  root.setProperty('--rb-pad-top', s.marginTop + 'px');
  root.setProperty('--rb-pad-bottom', s.marginBottom + 'px');

  let ff = '-apple-system, BlinkMacSystemFont, "SF Pro Text", "PingFang SC", "Noto Sans CJK SC", sans-serif';
  if (s.fontFamily === 'system-serif') {
    ff = '"Songti SC", "STSong", "Noto Serif CJK SC", Georgia, serif';
  } else if (s.fontFamily && s.fontFamily !== 'system-sans') {
    ensureFontFace(s.fontFamily);
    ff = `"${fontCssName(s.fontFamily)}", -apple-system, "PingFang SC", sans-serif`;
  }
  root.setProperty('--rb-font-family', ff);
  const fw = Number(s.fontWeight) || 400;
  root.setProperty('--rb-font-weight', String(fw));
  // Many CJK faces only ship regular and bold. Add a subtle intermediate
  // stroke within each weight range without changing text metrics.
  const extraWeight = fw > 500 ? (fw - 550) * .0016 : (fw - 400) * .0028;
  root.setProperty('--rb-extra-weight', Math.max(0, extraWeight) + 'px');
  root.setProperty('--rb-paragraph-gap', s.paragraphSpacing ? '.72em' : '0px');

  const app = $('readerApp');
  const mode = s.pageMode;
  const isScroll = mode === 'scroll';
  app.classList.toggle('is-scroll', isScroll);
  app.classList.toggle('is-paged', !isScroll);
  app.classList.toggle('is-no-indent', !s.firstLineIndent);
  app.classList.toggle('is-bionic', !!s.bionicReading);
  app.classList.toggle('is-weight-700', fw >= 700);
  const showTop = s.showTopStatus !== false;
  const showClock = s.showClock !== false;
  const showProgress = s.showProgress !== false;
  app.classList.toggle('is-hide-top-status', !showTop);
  app.classList.toggle('is-hide-clock', !showClock);
  app.classList.toggle('is-hide-progress', !showProgress);
  app.classList.toggle('is-hide-bottom-bar', !showClock && !showProgress && !s.showLine);
  $('readingLine').hidden = !s.showLine;
  $('scrollNav').hidden = !isScroll;
  $('tapLeftNextSwitch').closest('.rb-setting-row').hidden = isScroll;
  if (relayout && !isScroll) $('viewport').scrollTop = 0;

  $('bionicSwitch').setAttribute('aria-checked', String(s.bionicReading));
  updateSegment('screenDirection', ['system', 'portrait', 'left', 'right'].indexOf(s.screenDirection));
  updateSegment('landscapeLayout', s.landscapeLayout === 'single' ? 0 : 1);
  $('landscapeLayout').parentElement.hidden = isScroll;
  updateSegment('pageModeSeg', ['instant', 'paged', 'curl', 'scroll'].indexOf(mode));
  updateSegment('presets', s.activeType >= 0 ? presets.length + s.activeType : presets.findIndex(([size, lh, mg, mgV]) =>
    s.fontSize === size && s.lineHeight === lh && s.marginH === mg && s.marginTop === mgV && s.marginBottom === mgV));
  updateSegment('footerPreset', s.showLine ? -1 : Object.values(footerPresets).findIndex(
    ([top, clock, progress]) => top === showTop && clock === showClock && progress === showProgress));
  updateSegment('chapterStyle', ['landscape', 'center', 'plain'].indexOf(s.chapterStyle));
  const speed = ['slow', 'normal', 'fast'].indexOf(s.turnSpeed);
  updateSegment('turnSpeed', speed);
  $('turnSpeed').parentElement.hidden = isScroll || mode === 'instant';
  const gestureCount = ['pullBookmark', 'pinchFont', 'swipeProgress', 'twoTapNight'].filter(k => s[k]).length
    + (!isScroll && s.tapLeftNext ? 1 : 0);
  $('speedCaption').textContent = $('turnSpeed').parentElement.hidden
    ? `${gestureCount} 项手势`
    : `${gestureCount} 项手势 · ${['舒缓', '标准', '快速'][speed]}翻页`;
  const footerCount = [showTop, showClock, showProgress, !!s.showLine].filter(Boolean).length;
  const footerCaption = $('footerCustomCaption');
  if (footerCaption) footerCaption.textContent = footerCount ? `${footerCount} 项已开` : '全部隐藏';
  const weightLabel = fw <= 350 ? '较细' : fw >= 600 ? '加粗' : fw >= 500 ? '中等' : '常规';
  const typeAdvCaption = $('typeAdvancedCaption');
  if (typeAdvCaption) {
    typeAdvCaption.textContent = `边距 ${s.marginH}/${s.marginTop}${s.marginBottom !== s.marginTop ? '/' + s.marginBottom : ''} · ${weightLabel}`;
  }
  ['motion', 'haptic', 'showLine', 'pullBookmark', 'pinchFont', 'swipeProgress', 'twoTapNight'].forEach(k => $(k + 'Switch').setAttribute('aria-checked', String(s[k])));

  $('volTurnSwitch').setAttribute('aria-checked', String(!!s.volumeTurn));
  $('keepScreenSwitch').setAttribute('aria-checked', String(!!s.keepScreenOn));
  $('tapLeftNextSwitch').setAttribute('aria-checked', String(!!s.tapLeftNext));
  const sysDarkSw = $('followSysDarkSwitch');
  if (sysDarkSw) sysDarkSw.setAttribute('aria-checked', String(!!s.followSystemDark));
  const showTopSw = $('showTopStatusSwitch');
  if (showTopSw) showTopSw.setAttribute('aria-checked', String(s.showTopStatus !== false));
  const showClockSw = $('showClockSwitch');
  if (showClockSw) showClockSw.setAttribute('aria-checked', String(s.showClock !== false));
  const showProgSw = $('showProgressSwitch');
  if (showProgSw) showProgSw.setAttribute('aria-checked', String(s.showProgress !== false));
  $('indentToggleBtn').setAttribute('aria-checked', String(!!s.firstLineIndent));
  $('spacingToggleBtn').setAttribute('aria-checked', String(s.paragraphSpacing));
  $('curFontLabel').textContent = resolveFontDisplayName(s.fontFamily);

  document.querySelectorAll('#themeSwatches .rb-theme-card').forEach(btn => {
    btn.classList.toggle('is-active', btn.dataset.themeVal === effTheme);
  });
  document.querySelectorAll('#paperSwatches .rb-paper-chip').forEach(btn => {
    btn.classList.toggle('is-active', btn.dataset.paperVal === (s.paperStyle || 'pure'));
  });

  if (!relayout) return;
  layoutPages();
  if (anchor) {
    initialRestoreAnchor = anchor;
    if (anchor.offset || anchor.context || anchor.tocRow) jumpToProgress(anchor);
  }
}

function syncSlidersToState() {
  const s = state.settings;
  setSliderVisual('weightTrack', 'weightFill', 'weightThumb', (s.fontWeight - 300) / 400, s.fontWeight);
  setSliderVisual('fontTrack', 'fontFill', 'fontThumb', (s.fontSize - 13) / (30 - 13), s.fontSize);
  setSliderVisual('mgTrack', 'mgFill', 'mgThumb', (s.marginH - 12) / (44 - 12), s.marginH);
  setSliderVisual('mgTopTrack', 'mgTopFill', 'mgTopThumb', s.marginTop / maxVerticalMargin, s.marginTop);
  setSliderVisual('mgBottomTrack', 'mgBottomFill', 'mgBottomThumb', s.marginBottom / maxVerticalMargin, s.marginBottom);
  setSliderVisual('lhTrack', 'lhFill', 'lhThumb', (s.lineHeight - 1.4) / (2.4 - 1.4), s.lineHeight);

  const isPageMode = state.progSliderMode === 'page' && s.pageMode !== 'scroll';
  $('progModeBtn').hidden = s.pageMode === 'scroll';
  const index = isPageMode ? state.pageIndex : tocIndex;
  const count = isPageMode ? state.totalPages : toc.length;
  const unit = isPageMode ? '页' : '章';
  $('hudPrevBtn').disabled = index === 0;
  $('hudNextBtn').disabled = index >= count - 1;
  $('hudPrevBtn').setAttribute('aria-label', '上一' + unit);
  $('hudNextBtn').setAttribute('aria-label', '下一' + unit);
  $('chapTrack').setAttribute('aria-label', isPageMode ? '本章页码' : '章节进度');
  $('chapTrack').setAttribute('aria-valuemin', '1');
  $('chapTrack').setAttribute('aria-valuemax', String(count));
  $('chapTrack').setAttribute('aria-valuenow', String(index + 1));
  $('progressPosition').textContent = (index + 1) + ' / ' + count + ' ' + unit;
  $('progPreview').textContent = $('runningChap').textContent;
  if (isPageMode) {
    const totalP = Math.max(1, state.totalPages);
    const pRatio = totalP > 1 ? state.pageIndex / (totalP - 1) : 1;
    setSliderVisual('chapTrack', 'chapFill', 'chapThumb', pRatio, `${state.pageIndex + 1}`);
  } else {
    const chRatio = count > 1 ? index / (count - 1) : 1;
    setSliderVisual('chapTrack', 'chapFill', 'chapThumb', chRatio, '');
  }

  const progModeBtn = $('progModeBtn');
  const progModeLabel = $('progModeLabel');
  if (progModeBtn && progModeLabel) {
    progModeBtn.classList.toggle('is-active', isPageMode);
    progModeLabel.textContent = isPageMode ? '按页调节' : '按章调节';
  }

  const br = Math.max(0.02, Math.min(1, state.brightness));
  setSliderVisual('brightTrack', 'brightFill', 'brightThumb', (br - 0.02) / 0.98, '');
}

function persistSettings() {
  applySettingsToDom();
  savePreferences();
}

function savePreferences() {
  const s = state.settings;
  if (s.activeType >= 0) s.customTypes[s.activeType] = typographyOf(s);
  if (bridge && bridge.saveSettings) {
    bridge.saveSettings(JSON.stringify(state.settings));
  }
}
