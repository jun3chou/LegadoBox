(() => {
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
  let aiReqSeq = 0;
  let aiStreaming = false;
  let aiHistory = [];
  let aiTargetSel = null;
  let aiContextSnippet = '';
  let aiPendingPromptAfterSave = null;
  let aiConfigCache = { provider: 'deepseek', baseUrl: 'https://api.deepseek.com/v1', apiKey: '', model: 'deepseek-chat' };
  const AI_PRESETS = {
    deepseek: { label: 'DeepSeek', baseUrl: 'https://api.deepseek.com/v1', model: 'deepseek-chat' },
    qwen:     { label: '通义千问', baseUrl: 'https://dashscope.aliyuncs.com/compatible-mode/v1', model: 'qwen-plus' },
    zhipu:    { label: '智谱', baseUrl: 'https://open.bigmodel.cn/api/paas/v4', model: 'glm-4-flash' },
    openai:   { label: 'OpenAI', baseUrl: 'https://api.openai.com/v1', model: 'gpt-4o-mini' },
    custom:   { label: '自定义', baseUrl: '', model: '' }
  };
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
      $('readerApp').classList.remove('settings-open', 'motion-open');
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
    if (id === 'aiSheet' && aiStreaming) {
      aiStreaming = false;
      if (bridge && bridge.cancelAi) bridge.cancelAi();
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
    $('speedCaption').textContent = $('turnSpeed').parentElement.hidden ? '' : ['舒缓', '标准', '快速'][speed];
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

  function buildTextMap() {
    const content = $('content');
    const group = tocGroups?.[state.chapterIndex];
    const anchors = new Map();
    if (group) {
      for (const row of group) {
        row.start = 0;
        row.segment = 0;
        if (row.fragment) anchors.set(row.fragment, row);
      }
    }
    const walker = document.createTreeWalker(content, NodeFilter.SHOW_TEXT | (anchors.size ? NodeFilter.SHOW_ELEMENT : 0));
    const map = [];
    let full = '';
    let norm = '';
    const normToPlain = [];
    let node;
    while ((node = walker.nextNode())) {
      if (node.nodeType === Node.ELEMENT_NODE) {
        const key = node.id || node.getAttribute('name');
        const row = anchors.get(key);
        if (row) {
          // Converted MOBI uses empty <a id="..."></a> before the heading.
          row.start = full.length;
          row.segment = map.length;
          anchors.delete(key);
        }
        continue;
      }
      const val = node.nodeValue || '';
      if (!val) continue;
      const start = full.length;
      for (let i = 0; i < val.length; i++) {
        const ch = val[i];
        if (!/\s/.test(ch)) {
          norm += ch;
          normToPlain.push(start + i);
        }
      }
      full += val;
      map.push({ node, start, end: full.length });
    }
    state.plainText = full;
    state.normText = norm;
    state.normToPlain = normToPlain;
    state.textMap = map;
    if (group) {
      for (const row of group) {
        if (!row.start) continue;
        while (row.start < full.length && /\s/.test(full[row.start])) row.start++;
        while (map[row.segment]?.end <= row.start) row.segment++;
        if (!map[row.segment]) row.start = 0;
      }
    }
  }

  function resolveRangeFromOffsets(startOff, endOff) {
    const map = state.textMap;
    if (!map.length) return null;
    let startNode = null, startLocal = 0, endNode = null, endLocal = 0;
    for (const seg of map) {
      // At a paragraph/column boundary the previous text node contributes
      // a zero-width rectangle on the previous page. Use a half-open range.
      if (!startNode && (startOff < seg.end || (startOff === seg.end && startOff === endOff))) {
        startNode = seg.node;
        startLocal = Math.max(0, startOff - seg.start);
      }
      if (endOff <= seg.end) {
        endNode = seg.node;
        endLocal = Math.max(0, endOff - seg.start);
        break;
      }
    }
    if (!startNode || !endNode) return null;
    const range = document.createRange();
    range.setStart(startNode, Math.min(startLocal, startNode.nodeValue.length));
    range.setEnd(endNode, Math.min(endLocal, endNode.nodeValue.length));
    return range;
  }

  function resolveAnnotationChapterIndex(ann) {
    const chap = (ann && ann.chapter ? String(ann.chapter) : '').trim();
    if (!chap) return 0;
    const slash = chap.lastIndexOf('/');
    if (slash >= 0) {
      const tail = chap.slice(slash + 1);
      if (/^\d+$/.test(tail)) return Number(tail);
    }
    if (/^\d+$/.test(chap)) return Number(chap);
    const normChap = chap.replace(/\\/g, '/').replace(/^\/+/, '');
    for (let i = 0; i < state.chapters.length; i++) {
      const c = state.chapters[i];
      if (c.path) {
        const p = String(c.path).replace(/\\/g, '/').replace(/^\/+/, '');
        if (p === normChap || p.endsWith('/' + normChap) || normChap.endsWith('/' + p)) return i;
      }
      if (c.title && String(c.title).trim() === chap) return i;
    }
    return -1;
  }

  function findQuoteSpanInChapter(ann) {
    const quote = ann.quote ? String(ann.quote).trim() : '';
    if (quote) {
      let s = ann.start || 0;
      let e = ann.end || 0;
      if (e > s && s >= 0 && e <= state.plainText.length && state.plainText.slice(s, e) === quote) {
        return { s, e };
      }
      const byteStart = utf8ByteOffsetToCharIndex(state.plainText, s);
      if (state.plainText.slice(byteStart, byteStart + quote.length) === quote) {
        return { s: byteStart, e: byteStart + quote.length };
      }
      const exactIdx = state.plainText.indexOf(quote);
      if (exactIdx >= 0) {
        return { s: exactIdx, e: exactIdx + quote.length };
      }
      const normQ = quote.replace(/\s+/g, '');
      if (normQ && state.normText) {
        const ns = state.normText.indexOf(normQ);
        if (ns >= 0) {
          const ps = state.normToPlain[ns];
          const pe = state.normToPlain[ns + normQ.length - 1] + 1;
          if (ps !== undefined && pe > ps) return { s: ps, e: pe };
        }
        if (normQ.length >= 12) {
          const head = normQ.slice(0, 12);
          const tail = normQ.slice(-8);
          const hs = state.normText.indexOf(head);
          if (hs >= 0) {
            const ts = state.normText.indexOf(tail, hs + head.length);
            if (ts >= 0 && (ts + tail.length - hs) <= normQ.length * 2 + 80) {
              const ps = state.normToPlain[hs];
              const pe = state.normToPlain[ts + tail.length - 1] + 1;
              if (ps !== undefined && pe > ps) return { s: ps, e: pe };
            }
          }
        }
      }
      return null;
    }
    if ((ann.end || 0) > (ann.start || 0) && (ann.start || 0) < state.plainText.length) {
      return { s: ann.start, e: Math.min(ann.end, state.plainText.length) };
    }
    return null;
  }

  function wrapPlainSpanWithMark(s, e, ann) {
    // Wrap per overlapping text-node segment so multi-paragraph quotes never break DOM structure.
    const hits = [];
    for (const seg of state.textMap) {
      if (seg.end <= s || seg.start >= e) continue;
      const localStart = Math.max(0, s - seg.start);
      const localEnd = Math.min(seg.node.nodeValue.length, e - seg.start);
      if (localEnd > localStart) {
        hits.push({ node: seg.node, localStart, localEnd });
      }
    }
    for (let i = hits.length - 1; i >= 0; i--) {
      const h = hits[i];
      try {
        const range = document.createRange();
        range.setStart(h.node, h.localStart);
        range.setEnd(h.node, h.localEnd);
        const mark = document.createElement('mark');
        mark.className = 'rb-hl' + (ann.note ? ' is-note' : '');
        mark.dataset.annId = ann.id;
        mark.appendChild(range.extractContents());
        range.insertNode(mark);
      } catch (_) {}
    }
  }

  function applyAnnotationsToChapter() {
    curlLayout++;
    const chapKey = currentChapterKey();
    const candidates = state.annotations.filter(a => {
      if (a.deleted || isBookmark(a)) return false;
      if (chapKey && a.chapter === chapKey) return true;
      const resolvedIdx = resolveAnnotationChapterIndex(a);
      if (resolvedIdx === state.chapterIndex) return true;
      if (resolvedIdx === -1 && a.quote) return true;
      return false;
    });
    if (!candidates.length) return;

    const resolved = [];
    for (const ann of candidates) {
      const span = findQuoteSpanInChapter(ann);
      if (span && span.e > span.s) {
        resolved.push({ ann, s: span.s, e: span.e });
      }
    }
    if (!resolved.length) return;
    resolved.sort((a, b) => b.s - a.s);
    for (const item of resolved) {
      wrapPlainSpanWithMark(item.s, item.e, item.ann);
    }
    buildTextMap();
  }

  function currentChapterKey() {
    if (state.progress && state.progress.chapter && state.progress.chapter.includes('/')) {
      const prefix = state.progress.chapter.slice(0, state.progress.chapter.lastIndexOf('/') + 1);
      return prefix + state.chapterIndex;
    }
    return String(state.chapterIndex);
  }

  function stripDuplicateLeadingTitle(title) {
    const normTitle = String(title || '').replace(/\s+/g, '');
    if (!normTitle) return;
    const content = $('content');
    let container = content;
    while (container) {
      let firstEl = null;
      for (const child of container.children) {
        if (child.textContent && child.textContent.trim()) {
          firstEl = child;
          break;
        }
      }
      if (!firstEl) return;
      const tag = firstEl.tagName;
      if (tag === 'DIV' || tag === 'SECTION' || tag === 'HEADER') {
        const inner = firstEl.textContent.replace(/\s+/g, '');
        if (inner === normTitle) {
          firstEl.remove();
          return;
        }
        container = firstEl;
        continue;
      }
      const normText = firstEl.textContent.replace(/\s+/g, '');
      if (normText === normTitle && (tag === 'H1' || tag === 'H2' || tag === 'H3' || tag === 'H4' || tag === 'P')) {
        firstEl.remove();
      }
      return;
    }
  }

  function isStandaloneSectionText(text) {
    const t = (text || '').trim();
    if (!t || t.length > 28) return false;
    if (/[。！？，、；：“”"'.,!?;:]$/.test(t)) return false;
    return /^[一二三四五六七八九十百千万零〇两兩]{1,5}$/.test(t)
      || /^[（(][一二三四五六七八九十百0-9]{1,4}[）)]$/.test(t)
      || /^(?:\d{1,3}|[IVXLCDM]{1,6})$/.test(t)
      || /^第[一二三四五六七八九十百千万零〇0-9]{1,6}[节回篇部幕辑卷](?:[\s：:·\-—].*)?$/.test(t);
  }

  function hasBlockChild(el) {
    const re = /^(H1|H2|H3|H4|H5|H6|P|DIV|SECTION|ARTICLE|BLOCKQUOTE|UL|OL|LI|TABLE|FIGURE|PRE|ASIDE)$/;
    for (let i = 0; i < el.children.length; i++) {
      if (re.test(el.children[i].tagName)) return true;
    }
    return false;
  }

  function markFootnoteImages(content) {
    if (!content.querySelector('img')) return;
    for (const link of content.querySelectorAll('a[href*="#"]')) {
      const href = link.getAttribute('href');
      if (!href.startsWith('#') && !href.startsWith('https://reader.local/book-res/')) continue;
      const label = link.textContent.trim();
      const numbered = /^(?:\[\s*\d+\s*\]|【\s*\d+\s*】)$/.test(label);
      let img = link.querySelector('img');
      if (!img && numbered) {
        // Keep a separate icon and its number on one line and in one tap target.
        let prev = link.previousSibling;
        if (!prev && link.parentElement.tagName === 'SUP') prev = link.parentElement.previousSibling;
        while (prev?.nodeType === Node.TEXT_NODE && !prev.textContent.trim()) prev = prev.previousSibling;
        if (prev?.nodeName === 'IMG' && !prev.closest('figure')) {
          img = prev;
          link.prepend(img);
        }
      }
      if (!img) continue;
      const note = img.closest('sup, [role="doc-noteref"], [epub\\:type~="noteref"]')
        || /^(注|注释|脚注)$/.test(img.alt) || /#(?:fn|footnote|endnote|note)[-_]?\d+$/i.test(href);
      if (!numbered && !note) continue;
      img.classList.add('rb-footnote-icon');
      link.classList.add('rb-footnote-ref');
    }
  }

  function markSectionBreaks() {
    const content = $('content');
    if (!content) return;
    const nodes = content.querySelectorAll('h1,h2,h3,h4,p,div,blockquote,ul,ol,table,figure,img,hr');
    let seenBodyContent = false;
    for (const el of nodes) {
      if (el.closest('aside')) continue;
      const tag = el.tagName;
      if (tag === 'DIV' && hasBlockChild(el)) continue;
      const text = (el.textContent || '').trim();
      const inlineBreak = el.style && (
        el.style.breakBefore === 'page'
        || el.style.breakBefore === 'column'
        || el.style.pageBreakBefore === 'always'
      );
      const isHeading = (tag === 'H1' || tag === 'H2' || tag === 'H3' || tag === 'H4') && text.length > 0 && text.length <= 60;
      const isShortSec = (tag === 'P' || tag === 'DIV') && isStandaloneSectionText(text);
      if (isHeading || isShortSec || inlineBreak) {
        if (seenBodyContent) {
          el.classList.add('rb-sec-break');
          seenBodyContent = false;
        }
      } else if (text.length > 0 || tag === 'IMG' || el.querySelector('img')) {
        seenBodyContent = true;
      }
    }
  }

  function setStageX(px, animate) {
    const stage = $('stage');
    if (!stage) return;
    if (animate && animateTurns()) {
      const ms = { slow: 300, normal: 210, fast: 135 }[state.settings.turnSpeed];
      stage.style.transition = 'transform ' + ms + 'ms cubic-bezier(0.22, 1, 0.36, 1)';
      stage.style.transform = `translateX(${px}px)`;
    } else {
      stage.style.transition = 'none';
      stage.style.transform = `translateX(${px}px)`;
      void stage.offsetWidth;
    }
  }

  function layoutPages() {
    curlLayout++;
    chapAnimSeq++;
    const vp = $('viewport');
    const stage = $('stage');
    const heading = $('chapHead');
    // Move the illustration below titles wide enough to reach the sun.
    const titleWidth = heading.textContent.length * parseFloat(getComputedStyle(heading).fontSize) * 1.06;
    heading.parentElement.classList.toggle('is-long', titleWidth > (vp.clientWidth * 0.62 - state.settings.marginH));
    layoutWidth = window.innerWidth;
    layoutHeight = window.innerHeight;
    const settings = state.settings;
    const scroll = settings.pageMode === 'scroll';
    const width = stage.getBoundingClientRect().width;
    const spreadGap = Math.max(38, settings.marginH + 2);
    state.spread = !scroll && layoutWidth > layoutHeight && settings.landscapeLayout === 'spread'
      && (width - spreadGap) / 2 >= Math.max(200, settings.fontSize * 12);
    $('readerApp').classList.toggle('is-spread', state.spread);
    $('readerApp').classList.toggle('is-curl', settings.pageMode === 'curl' && !state.spread);
    if (scroll) {
      stage.style.transition = 'none';
      stage.style.transform = '';
      state.totalPages = 1;
      updateStatusStrip();
      return;
    }
    const gap = state.spread ? spreadGap : Math.max(24, settings.marginH * 2);
    stage.style.setProperty('--rb-columns', state.spread ? '2' : '1');
    stage.style.setProperty('--rb-col-gap', gap + 'px');
    // A page index represents one screen. Two columns and their gutter
    // occupy the same width as a single page, with one gap between screens.
    state.pageStep = width + gap;
    const totalW = stage.scrollWidth;
    state.totalPages = Math.max(1, Math.ceil((totalW - 2) / state.pageStep));
    if (state.pageIndex >= state.totalPages) state.pageIndex = state.totalPages - 1;
    if (state.pageIndex < 0) state.pageIndex = 0;
    // A delayed font or viewport relayout must not put the origin back
    // underneath a half-open leaf. Keep the saved index unchanged until commit.
    if (nativeCurlOrigin?.preview != null) {
      nativeCurlOrigin.preview = Math.min(nativeCurlOrigin.preview, state.totalPages - 1);
    }
    setStageX(-(nativeCurlOrigin?.preview ?? state.pageIndex) * state.pageStep, false);
    updateStatusStrip();
  }

  function findClosestIndex(haystack, needle, hintOffset) {
    if (!haystack || !needle) return -1;
    let best = -1;
    let bestDist = Infinity;
    let pos = 0;
    while (pos <= haystack.length - needle.length) {
      const idx = haystack.indexOf(needle, pos);
      if (idx < 0) break;
      const dist = Math.abs(idx - hintOffset);
      if (dist < bestDist) {
        bestDist = dist;
        best = idx;
      }
      pos = idx + 1;
    }
    return best;
  }

  function findClosestNormPlainIndex(nNeedle, hintPlainOffset) {
    if (!state.normText || !nNeedle) return -1;
    let best = -1;
    let bestDist = Infinity;
    let pos = 0;
    while (pos <= state.normText.length - nNeedle.length) {
      const nIdx = state.normText.indexOf(nNeedle, pos);
      if (nIdx < 0) break;
      const pIdx = state.normToPlain[nIdx];
      if (pIdx !== undefined) {
        const dist = Math.abs(pIdx - hintPlainOffset);
        if (dist < bestDist) {
          bestDist = dist;
          best = pIdx;
        }
      }
      pos = nIdx + 1;
    }
    return best;
  }

  function utf8ByteLen(str, endIdx) {
    if (!str) return 0;
    const limit = Math.max(0, Math.min(str.length, endIdx == null ? str.length : endIdx));
    let bytes = 0;
    for (let i = 0; i < limit; i++) {
      const code = str.charCodeAt(i);
      if (code < 0x80) {
        bytes += 1;
      } else if (code < 0x800) {
        bytes += 2;
      } else if (code >= 0xD800 && code <= 0xDBFF && i + 1 < limit) {
        const next = str.charCodeAt(i + 1);
        if (next >= 0xDC00 && next <= 0xDFFF) {
          bytes += 4;
          i++;
        } else {
          bytes += 3;
        }
      } else {
        bytes += 3;
      }
    }
    return bytes;
  }

  function utf8ByteOffsetToCharIndex(str, byteOffset) {
    if (!str || !byteOffset || byteOffset <= 0) return 0;
    let bytes = 0;
    for (let i = 0; i < str.length; i++) {
      if (bytes >= byteOffset) return i;
      const code = str.charCodeAt(i);
      let step = 3;
      let charStep = 1;
      if (code < 0x80) {
        step = 1;
      } else if (code < 0x800) {
        step = 2;
      } else if (code >= 0xD800 && code <= 0xDBFF && i + 1 < str.length) {
        const next = str.charCodeAt(i + 1);
        if (next >= 0xDC00 && next <= 0xDFFF) {
          step = 4;
          charStep = 2;
        }
      }
      if (bytes + step > byteOffset) return i;
      bytes += step;
      if (charStep === 2) i++;
    }
    return str.length;
  }

  function isSkippedContextNode(node) {
    const parent = node && node.parentElement;
    return !!(parent && parent.closest('rt,rp,aside,sup,script,style'));
  }

  function getEnclosingTextBlock(node) {
    const content = $('content');
    const blockRe = /^(P|H1|H2|H3|H4|H5|H6|LI|BLOCKQUOTE|PRE|TD|TH|DT|DD|FIGCAPTION)$/;
    let el = node && node.parentElement;
    while (el && el !== content) {
      if (blockRe.test(el.tagName)) return el;
      if (el.tagName === 'DIV' && !hasBlockChild(el)) return el;
      el = el.parentElement;
    }
    return content;
  }

  function hasBreakBetween(block, nodeA, nodeB) {
    if (!block || !nodeA || !nodeB || nodeA === nodeB) return false;
    try {
      const r = document.createRange();
      r.setStartAfter(nodeA);
      r.setEndBefore(nodeB);
      const frag = r.cloneContents();
      return !!(frag && frag.querySelector && frag.querySelector('br,hr'));
    } catch (_) {
      return false;
    }
  }

  function extractBlockSnippet(segIdx, localCharIdx) {
    const firstSeg = state.textMap[segIdx];
    if (!firstSeg) return { charOffset: 0, context: '', nonWsLen: 0 };
    const block = getEnclosingTextBlock(firstSeg.node);
    const startLocal = Math.max(0, localCharIdx || 0);
    let raw = (firstSeg.node.nodeValue || '').slice(startLocal);
    let prevNode = firstSeg.node;
    let baseCharOffset = firstSeg.start + startLocal;
    for (let j = segIdx + 1; j < state.textMap.length && raw.length < 64; j++) {
      const nextSeg = state.textMap[j];
      if (isSkippedContextNode(nextSeg.node)) continue;
      if (getEnclosingTextBlock(nextSeg.node) !== block) break;
      if (hasBreakBetween(block, prevNode, nextSeg.node)) break;
      raw += (nextSeg.node.nodeValue || '');
      prevNode = nextSeg.node;
    }
    // Skip leading whitespace while keeping charOffset aligned to the first verbatim char.
    const leadMatch = raw.match(/^[ \t\r\n\u3000\u00A0]+/);
    if (leadMatch) {
      baseCharOffset += leadMatch[0].length;
      raw = raw.slice(leadMatch[0].length);
    }
    // Collapse ASCII whitespace only so ideographic spaces (\u3000) remain intact.
    const collapsed = raw.replace(/[ \t\r\n]+/g, ' ');
    const snippet = collapsed.slice(0, 20).replace(/[ \t\r\n\u3000\u00A0]+$/, '');
    const nonWsLen = snippet.replace(/[ \t\r\n\u3000\u00A0]+/g, '').length;
    return { charOffset: baseCharOffset, context: snippet, nonWsLen, block };
  }

  function clearSyncAnchorHighlights() {
    clearTimeout(syncAnchorTimer);
    syncAnchorTimer = null;
    const vp = $('viewport');
    if (vp) vp.querySelectorAll('.rb-sync-anchor-hl, .rb-sync-anchor-tag').forEach(el => el.remove());
    const appEl = $('readerApp');
    if (appEl) appEl.querySelectorAll('.rb-sync-anchor-tag').forEach(el => el.remove());
  }

  function clampAnchorEndToSameBlock(startOff, endOff) {
    const map = state.textMap;
    if (!map || !map.length || endOff <= startOff) return endOff;
    let startIdx = -1;
    for (let i = 0; i < map.length; i++) {
      if (startOff < map[i].end) {
        startIdx = i;
        break;
      }
    }
    if (startIdx < 0) return endOff;
    const startSeg = map[startIdx];
    const block = getEnclosingTextBlock(startSeg.node);
    let clampedEnd = Math.min(endOff, startSeg.end);
    let prevNode = startSeg.node;
    for (let i = startIdx + 1; i < map.length && map[i].start < endOff; i++) {
      const seg = map[i];
      if (isSkippedContextNode(seg.node)) continue;
      if (getEnclosingTextBlock(seg.node) !== block) break;
      if (hasBreakBetween(block, prevNode, seg.node)) break;
      clampedEnd = Math.min(endOff, seg.end);
      prevNode = seg.node;
    }
    return Math.max(startOff + 1, clampedEnd);
  }

  function flashSyncAnchorRange(startOff, endOff) {
    clearSyncAnchorHighlights();
    const vp = $('viewport');
    if (!vp || endOff <= startOff) return;
    const safeEnd = clampAnchorEndToSameBlock(startOff, endOff);
    requestAnimationFrame(() => {
      const range = resolveRangeFromOffsets(startOff, safeEnd);
      if (!range) return;
      const vpRect = vp.getBoundingClientRect();
      const rects = range.getClientRects();
      const lines = [];
      for (let i = 0; i < rects.length; i++) {
        const rc = rects[i];
        if (rc.width <= 0 || rc.height <= 0) continue;
        if (rc.right < vpRect.left + 2 || rc.left > vpRect.right - 2) continue;
        if (rc.bottom < vpRect.top + 2 || rc.top > vpRect.bottom - 2) continue;
        const visLeft = Math.max(rc.left, vpRect.left + 2);
        const visRight = Math.min(rc.right, vpRect.right - 2);
        if (visRight <= visLeft) continue;
        const last = lines.length > 0 ? lines[lines.length - 1] : null;
        if (last && Math.abs(last.top - rc.top) <= Math.max(6, rc.height * 0.45)) {
          last.left = Math.min(last.left, visLeft);
          last.right = Math.max(last.right, visRight);
          last.top = Math.min(last.top, rc.top);
          last.bottom = Math.max(last.bottom, rc.bottom);
        } else {
          lines.push({ left: visLeft, top: rc.top, right: visRight, bottom: rc.bottom });
        }
      }
      const shown = lines.slice(0, 2);
      if (!shown.length) return;
      for (const ln of shown) {
        const hl = document.createElement('div');
        hl.className = 'rb-sync-anchor-hl';
        hl.style.left = Math.round(ln.left - vpRect.left + vp.scrollLeft - 2) + 'px';
        hl.style.top = Math.round(ln.top - vpRect.top + vp.scrollTop - 1) + 'px';
        hl.style.width = Math.round((ln.right - ln.left) + 4) + 'px';
        hl.style.height = Math.round((ln.bottom - ln.top) + 2) + 'px';
        vp.appendChild(hl);
      }

      const appEl = $('readerPage');
      const appRect = appEl.getBoundingClientRect();
      const tag = document.createElement('div');
      tag.className = 'rb-sync-anchor-tag';
      tag.textContent = '上次读到这里';
      appEl.appendChild(tag);
      const tagW = tag.offsetWidth || 82;
      const tagH = tag.offsetHeight || 22;
      const firstLn = shown[0];
      const topGap = firstLn.top - vpRect.top;
      const anchorX = firstLn.left - appRect.left + Math.min(20, (firstLn.right - firstLn.left) / 2);
      let tagLeft;
      let tagTop;
      if (topGap >= tagH + 10) {
        tagLeft = Math.max(10, Math.min(appRect.width - tagW - 10, anchorX - 18));
        tagTop = firstLn.top - appRect.top - tagH - 6;
      } else {
        const chapEl = $('runningChap');
        const sysEl = $('runningSys');
        const minX = (!appEl.classList.contains('is-chap-top') && chapEl && chapEl.offsetWidth > 0)
          ? Math.round(chapEl.getBoundingClientRect().right - appRect.left + 8)
          : 12;
        const maxX = (sysEl && sysEl.offsetWidth > 0)
          ? Math.round(sysEl.getBoundingClientRect().left - appRect.left - 8)
          : Math.round(appRect.width - 12);
        const avail = maxX - minX;
        if (avail >= tagW) {
          tagLeft = Math.max(minX, Math.min(maxX - tagW, anchorX - 18));
        } else {
          tagLeft = Math.max(10, Math.min(appRect.width - tagW - 10, minX + (avail - tagW) / 2));
        }
        tagTop = Math.max(4, firstLn.top - appRect.top - tagH - 6);
      }
      const arrowX = Math.max(10, Math.min(tagW - 10, anchorX - tagLeft));
      tag.style.left = Math.round(tagLeft) + 'px';
      tag.style.top = Math.round(tagTop) + 'px';
      tag.style.setProperty('--rb-tag-arrow-x', Math.round(arrowX) + 'px');

      syncAnchorTimer = setTimeout(clearSyncAnchorHighlights, 2250);
    });
  }

  function jumpToProgress(prog, opts) {
    clearSyncAnchorHighlights();
    chapAnimSeq++;
    if (!prog) return;
    const stage = $('stage');
    stage.style.transition = 'none';
    void stage.offsetWidth;
    let rect = null;
    let targetOffset = 0;
    let matchLen = 0;
    if (prog.annId) {
      const marks = document.querySelectorAll('mark.rb-hl[data-ann-id]');
      const hitMarks = [];
      for (const m of marks) {
        if (m.dataset.annId === prog.annId) hitMarks.push(m);
      }
      if (hitMarks.length > 0) {
        const rects = hitMarks[0].getClientRects();
        rect = (rects && rects.length > 0) ? rects[0] : hitMarks[0].getBoundingClientRect();
        clearTimeout(flashTimer);
        hitMarks.forEach(m => m.classList.add('is-flash'));
        flashTimer = setTimeout(() => {
          hitMarks.forEach(m => m.classList.remove('is-flash'));
        }, 1200);
      }
    }
    if (!rect) {
      // prog.offset is a UTF-8 byte offset aligned with kindle-legado.
      targetOffset = prog.tocRow ? prog.tocRow.start
        : prog.bookmark ? bookmarkOffset(prog.bookmark) : utf8ByteOffsetToCharIndex(state.plainText, prog.offset || 0);
      matchLen = Math.min(20, Math.max(1, state.plainText.length - targetOffset));
      if (prog.context && state.plainText) {
        const ctx = prog.context.trim();
        let idx = findClosestIndex(state.plainText, ctx, targetOffset);
        if (idx >= 0) {
          matchLen = Math.max(6, Math.min(ctx.length, 32));
        } else if (ctx.length > 14) {
          idx = findClosestIndex(state.plainText, ctx.slice(0, 14), targetOffset);
          if (idx >= 0) matchLen = Math.max(6, Math.min(ctx.length, 32));
        }
        if (idx < 0 && state.normText) {
          const nctx = ctx.replace(/\s+/g, '');
          const nNeedle = nctx.slice(0, Math.min(18, nctx.length));
          idx = findClosestNormPlainIndex(nNeedle, targetOffset);
          if (idx >= 0) matchLen = Math.max(6, Math.min(nNeedle.length, 28));
        }
        if (idx >= 0) targetOffset = idx;
      }
      const range = resolveRangeFromOffsets(targetOffset, Math.min(targetOffset + 1, state.plainText.length));
      if (!range) return;
      const rects = range.getClientRects();
      rect = (rects && rects.length > 0) ? rects[0] : range.getBoundingClientRect();
    }
    const vpRect = $('viewport').getBoundingClientRect();
    if (state.settings.pageMode === 'scroll') {
      ignoreScrollUntilMs = Date.now() + 200;
      const vp = $('viewport');
      if (targetOffset === 0 && !prog.annId) vp.scrollTop = 0;
      else vp.scrollTop += rect.top - vpRect.top - 8;
    } else if (state.pageStep > 0) {
      const stageRect = stage.getBoundingClientRect();
      const relLeft = rect.left - stageRect.left;
      const p = Math.floor(Math.max(0, relLeft + 4) / state.pageStep);
      state.pageIndex = Math.max(0, Math.min(state.totalPages - 1, p));
      setStageX(-(nativeCurlOrigin?.preview ?? state.pageIndex) * state.pageStep, false);
    }
    updateStatusStrip();
    if (opts && opts.flashAnchor && !prog.annId && state.plainText && matchLen > 0) {
      const appEl = $('readerApp');
      if (appEl && appEl.classList.contains('is-font-loading')) {
        pendingSyncFlash = true;
      } else {
        flashSyncAnchorRange(targetOffset, Math.min(state.plainText.length, targetOffset + matchLen));
      }
    }
  }

  const BIONIC_STOPWORDS = new Set([
    '的','了','着','过','地','得','在','和','与','及','或','而','但','却','也','都','就','又','再','才',
    '把','被','给','向','从','到','为','以','于','之','啊','呢','吧','吗','呀','哦','嘛','哈','啦','么',
    '这','那','个','只','些','很','更','最','不','没','有','是','我','你','他','她','它','们','们',
    '一个','这种','那种','这个','那个','什么','怎么','因为','所以','但是','可是','如果','时候','已经',
    '就是','还是','或者','而且','并且','只是','不过','虽然','然而','于是','然后','觉得','知道','可以',
    '不会','没有','不是','自己','我们','他们','她们','它们','你们','里边','里面','上面','下面','旁边',
    '这里','那里','这么','那么','那样','这样','起来','出来','过来','进去','下去','一些','一样','一定',
    '一直','正在','曾经','为了','由于','关于','按照','通过','似乎','好像','仿佛','大概','也许','可能'
  ]);
  const bionicSegmenter = (typeof Intl !== 'undefined' && typeof Intl.Segmenter === 'function')
    ? new Intl.Segmenter('zh-CN', { granularity: 'word' })
    : null;
  const BIONIC_FALLBACK_RE = /[A-Za-z][A-Za-z0-9'’-]*|[\u4e00-\u9fff]+|[^A-Za-z\u4e00-\u9fff]+/g;

  function unwrapBionicSpans() {
    const content = $('content');
    if (!content) {
      state.bionicWrapped = false;
      return;
    }
    const bolds = content.querySelectorAll('b.rb-bio-b');
    if (!bolds.length) {
      state.bionicWrapped = false;
      return;
    }
    const stage = $('stage');
    const prevDisplay = stage ? stage.style.display : '';
    if (stage) stage.style.display = 'none';
    bolds.forEach(b => {
      const parent = b.parentNode;
      if (!parent) return;
      while (b.firstChild) parent.insertBefore(b.firstChild, b);
      parent.removeChild(b);
    });
    content.normalize();
    if (stage) stage.style.display = prevDisplay;
    state.bionicWrapped = false;
  }

  function appendBionicPrefix(frag, word, boldLen) {
    if (boldLen <= 0 || boldLen >= word.length) {
      const el = document.createElement('b');
      el.className = 'rb-bio-b';
      el.textContent = word;
      frag.appendChild(el);
      return;
    }
    const el = document.createElement('b');
    el.className = 'rb-bio-b';
    el.textContent = word.slice(0, boldLen);
    frag.appendChild(el);
    frag.appendChild(document.createTextNode(word.slice(boldLen)));
  }

  function buildBionicFragment(text) {
    const frag = document.createDocumentFragment();
    let changed = false;
    let charsSinceAnchor = 99;
    const handleToken = (s, isWord) => {
      if (!s) return;
      if (!isWord) {
        frag.appendChild(document.createTextNode(s));
        if (/[，。！？；：、.!?;:\n]/.test(s)) charsSinceAnchor = 99;
        return;
      }
      const ch = s.charCodeAt(0);
      if (ch >= 0x4e00 && ch <= 0x9fff) {
        const len = s.length;
        if (len === 1) {
          frag.appendChild(document.createTextNode(s));
          charsSinceAnchor += 1;
        } else if (BIONIC_STOPWORDS.has(s) || (len === 2 && /[着了过]$/.test(s))) {
          frag.appendChild(document.createTextNode(s));
          charsSinceAnchor += len;
        } else if (charsSinceAnchor >= 4) {
          const boldLen = len <= 3 ? len : (len === 4 ? 2 : Math.ceil(len * 0.45));
          appendBionicPrefix(frag, s, boldLen);
          changed = true;
          charsSinceAnchor = 0;
        } else {
          frag.appendChild(document.createTextNode(s));
          charsSinceAnchor += len;
        }
      } else if ((ch >= 65 && ch <= 90) || (ch >= 97 && ch <= 122)) {
        const len = s.length;
        if (len <= 1) {
          frag.appendChild(document.createTextNode(s));
        } else {
          const boldLen = len <= 3 ? 1 : Math.ceil(len * 0.45);
          appendBionicPrefix(frag, s, boldLen);
          changed = true;
        }
        charsSinceAnchor = 0;
      } else {
        frag.appendChild(document.createTextNode(s));
      }
    };

    if (bionicSegmenter) {
      for (const seg of bionicSegmenter.segment(text)) {
        handleToken(seg.segment, !!seg.isWordLike);
      }
    } else {
      BIONIC_FALLBACK_RE.lastIndex = 0;
      let m;
      while ((m = BIONIC_FALLBACK_RE.exec(text)) !== null) {
        const s = m[0];
        const ch = s.charCodeAt(0);
        const isWord = (ch >= 0x4e00 && ch <= 0x9fff) || (ch >= 65 && ch <= 90) || (ch >= 97 && ch <= 122);
        handleToken(s, isWord);
      }
    }
    return changed ? frag : null;
  }

  function buildFragmentFromRanges(text, rangeSpec) {
    if (!text || !rangeSpec) return null;
    const parts = rangeSpec.split(';');
    const frag = document.createDocumentFragment();
    let cursor = 0;
    let changed = false;
    for (let i = 0; i < parts.length; i++) {
      const p = parts[i];
      const comma = p.indexOf(',');
      if (comma <= 0) continue;
      const st = parseInt(p.slice(0, comma), 10);
      const en = parseInt(p.slice(comma + 1), 10);
      if (isNaN(st) || isNaN(en) || st < cursor || en <= st || en > text.length) continue;
      if (st > cursor) {
        frag.appendChild(document.createTextNode(text.slice(cursor, st)));
      }
      const el = document.createElement('b');
      el.className = 'rb-bio-b';
      el.textContent = text.slice(st, en);
      frag.appendChild(el);
      cursor = en;
      changed = true;
    }
    if (!changed) return null;
    if (cursor < text.length) {
      frag.appendChild(document.createTextNode(text.slice(cursor)));
    }
    return frag;
  }

  function applyBionicToChapter() {
    const content = $('content');
    if (!content) return;
    if (state.bionicWrapped) return;
    const t0 = (typeof performance !== 'undefined' && performance.now) ? performance.now() : Date.now();
    const stage = $('stage');
    const prevDisplay = stage ? stage.style.display : '';
    if (stage) stage.style.display = 'none';
    const walker = document.createTreeWalker(content, NodeFilter.SHOW_TEXT, null);
    const targets = [];
    let node;
    while ((node = walker.nextNode())) {
      const val = node.nodeValue || '';
      if (!val || !/[A-Za-z\u4e00-\u9fff]/.test(val)) continue;
      const parent = node.parentElement;
      if (!parent) continue;
      if (parent.closest('h1,h2,h3,h4,h5,h6,rt,rp,script,style,code,pre,b.rb-bio-b')) continue;
      targets.push(node);
    }
    if (bridge && bridge.segmentBionicBatch && targets.length > 0) {
      const joined = targets.map(n => (n.nodeValue || '').replace(/\u0001/g, ' ')).join('\u0001');
      let specs = [];
      try {
        const raw = bridge.segmentBionicBatch(joined) || '';
        specs = raw.split('|');
      } catch (_) {
        specs = [];
      }
      for (let i = 0; i < targets.length; i++) {
        const textNode = targets[i];
        const spec = i < specs.length ? specs[i] : '';
        if (!spec) continue;
        const frag = buildFragmentFromRanges(textNode.nodeValue || '', spec);
        if (frag && textNode.parentNode) {
          textNode.parentNode.replaceChild(frag, textNode);
        }
      }
    } else {
      for (const textNode of targets) {
        const frag = buildBionicFragment(textNode.nodeValue || '');
        if (frag && textNode.parentNode) {
          textNode.parentNode.replaceChild(frag, textNode);
        }
      }
    }
    if (stage) stage.style.display = prevDisplay;
    state.bionicWrapped = true;
    const t1 = (typeof performance !== 'undefined' && performance.now) ? performance.now() : Date.now();
    try { console.log('[bionic] wrapMs=' + Math.round(t1 - t0) + ' nodes=' + targets.length); } catch (_) {}
  }

  function toggleBionicInPlace() {
    const next = !state.settings.bionicReading;
    const needWrap = next && !state.bionicWrapped;
    const anchor = needWrap ? (initialRestoreAnchor || readingPosition || computeCurrentPosition()) : null;
    state.settings.bionicReading = next;
    persistSettings();
    if (needWrap) {
      applyBionicToChapter();
      buildTextMap();
      layoutPages();
      if (anchor && (anchor.offset > 0 || anchor.context || anchor.tocRow)) {
        jumpToProgress(anchor);
      }
    }
    showToast(next ? '已开启仿生阅读' : '已关闭仿生阅读');
  }

  function refreshChapterMarksInPlace() {
    const content = $('content');
    if (!content) return;
    unwrapBionicSpans();
    const marks = content.querySelectorAll('mark.rb-hl');
    marks.forEach(m => {
      const parent = m.parentNode;
      if (!parent) return;
      while (m.firstChild) parent.insertBefore(m.firstChild, m);
      parent.removeChild(m);
    });
    content.normalize();
    buildTextMap();
    applyAnnotationsToChapter();
    state.bionicWrapped = false;
    if (state.settings.bionicReading) {
      applyBionicToChapter();
      buildTextMap();
    }
    updateStatusStrip();
  }

  function firstNonZeroRect(rects) {
    for (let i = 0; i < rects.length; i++) {
      if (rects[i].width > 0 || rects[i].height > 0) return rects[i];
    }
    return null;
  }

  function findCharIndexAtColStart(textNode, stageLeft, pageStart) {
    const str = textNode.nodeValue || '';
    const len = str.length;
    if (len <= 1) return 0;
    let lo = 0, hi = len - 1, ans = 0;
    const cr = document.createRange();
    while (lo <= hi) {
      const mid = (lo + hi) >> 1;
      cr.setStart(textNode, mid);
      cr.setEnd(textNode, Math.min(len, mid + 1));
      const rc = firstNonZeroRect(cr.getClientRects());
      if (!rc) {
        lo = mid + 1;
        continue;
      }
      const localLeft = rc.left - stageLeft;
      if (localLeft >= pageStart - 4) {
        ans = mid;
        hi = mid - 1;
      } else {
        lo = mid + 1;
      }
    }
    return ans;
  }

  function findCharIndexAtScrollTop(textNode, minBottom) {
    const str = textNode.nodeValue || '';
    const len = str.length;
    if (len <= 1) return 0;
    let lo = 0, hi = len - 1, ans = 0;
    const cr = document.createRange();
    while (lo <= hi) {
      const mid = (lo + hi) >> 1;
      cr.setStart(textNode, mid);
      cr.setEnd(textNode, Math.min(len, mid + 1));
      const rc = firstNonZeroRect(cr.getClientRects());
      if (!rc) {
        lo = mid + 1;
        continue;
      }
      if (rc.bottom >= minBottom) {
        ans = mid;
        hi = mid - 1;
      } else {
        lo = mid + 1;
      }
    }
    return ans;
  }

  // Text segments are in document order. Skip whole columns/paragraphs
  // before the viewport, falling back to a linear scan for hidden nodes.
  function firstVisibleCandidate(isScroll, edge, pageIndex) {
    const map = state.textMap;
    if (map.length < 24 || (!isScroll && pageIndex === 0)) return 0;
    const range = document.createRange();
    let lo = 0, hi = map.length;
    while (lo < hi) {
      const mid = (lo + hi) >>> 1;
      range.selectNodeContents(map[mid].node);
      const box = range.getBoundingClientRect();
      if (!box.width && !box.height) break;
      if (isScroll ? box.bottom < edge : box.right <= edge) lo = mid + 1;
      else hi = mid;
    }
    return Math.max(0, lo - 1);
  }

  function computeCurrentPosition() {
    const target = initialRestoreAnchor?.tocRow;
    if (target && target.index === state.chapterIndex) {
      const start = target.start;
      const context = state.plainText.slice(start, start + 24).trim().replace(/[\uD800-\uDBFF]$/, '');
      return { offset: utf8ByteLen(state.plainText, start), context };
    }
    const pos = visibleSnippetAt(state.pageIndex, 0, true);
    return { offset: utf8ByteLen(state.plainText, pos.charOffset), context: pos.context };
  }

  // Look up the actual rendered column or scroll window without moving the book.
  function visibleSnippetAt(pageIndex, scrollDelta, preferUnique = false) {
    const vpRect = $('viewport').getBoundingClientRect();
    const isScroll = $('readerApp').classList.contains('is-scroll');
    const stageEl = $('stage');
    const stageLeft = stageEl ? stageEl.getBoundingClientRect().left : 0;
    const pageStart = pageIndex * state.pageStep;
    const pageEnd = pageStart + Math.max(100, state.pageStep - 4);
    let firstTextIdx = -1;
    let bestCand = null;
    // Search only the visible page. If all its paragraphs repeat, keep
    // the first usable offset instead of advancing to a different page.
    function usable(cand) {
      if (!bestCand || (bestCand.nonWsLen < 6 && cand.nonWsLen > bestCand.nonWsLen)) bestCand = cand;
      if (cand.nonWsLen < 6) return false;
      if (!preferUnique) return true;
      const needle = cand.context.replace(/\s+/g, '');
      const start = state.normText.indexOf(needle);
      return start >= 0 && state.normText.indexOf(needle, start + 1) < 0;
    }

    const first = firstVisibleCandidate(isScroll, isScroll ? vpRect.top + 8 + scrollDelta : stageLeft + pageStart + 2, pageIndex);
    for (let i = first; i < state.textMap.length; i++) {
      const seg = state.textMap[i];
      if (isSkippedContextNode(seg.node)) continue;
      const txt = seg.node.nodeValue || '';
      if (!/\S/.test(txt)) continue;
      if (firstTextIdx < 0) firstTextIdx = i;
      const r = document.createRange();
      r.selectNodeContents(seg.node);
      const rects = r.getClientRects();
      if (isScroll) {
        let firstRc = null;
        let hit = false;
        const minBottom = vpRect.top + 8 + scrollDelta;
        for (let k = 0; k < rects.length; k++) {
          const rc = rects[k];
          if (rc.width <= 0 && rc.height <= 0) continue;
          if (!firstRc) firstRc = rc;
          if (rc.bottom >= minBottom && rc.top < vpRect.bottom + scrollDelta) {
            hit = true;
            break;
          }
        }
        if (bestCand && firstRc && firstRc.top >= vpRect.bottom + scrollDelta) break;
        if (hit && firstRc) {
          let localIdx = 0;
          if (firstRc.bottom < minBottom) {
            localIdx = findCharIndexAtScrollTop(seg.node, minBottom);
          }
          const cand = extractBlockSnippet(i, localIdx);
          if (usable(cand)) return cand;
        }
      } else {
        let firstRc = null;
        let hit = false;
        for (let k = 0; k < rects.length; k++) {
          const rc = rects[k];
          if (rc.width <= 0 && rc.height <= 0) continue;
          if (!firstRc) firstRc = rc;
          const localLeft = rc.left - stageLeft;
          const localRight = rc.right - stageLeft;
          if (localRight > pageStart + 2 && localLeft < pageEnd) {
            hit = true;
            break;
          }
        }
        if (bestCand && firstRc && firstRc.left - stageLeft >= pageEnd) break;
        if (hit && firstRc) {
          let localIdx = 0;
          if (firstRc.left - stageLeft < pageStart - 4) {
            localIdx = findCharIndexAtColStart(seg.node, stageLeft, pageStart);
          }
          const cand = extractBlockSnippet(i, localIdx);
          if (usable(cand)) return cand;
        }
      }
    }
    if (bestCand && bestCand.context) {
      return bestCand;
    }
    if (firstTextIdx >= 0) {
      const fb = extractBlockSnippet(firstTextIdx, 0);
      return fb;
    }
    return { charOffset: 0, context: '' };
  }

  function scheduleSaveProgress() {
    if (nativeCurlActive) return;
    scrollCandidate = null;
    readingPosition = state.settings.pageMode === 'scroll' ? null : measureProgress();
    markSyncPendingIfOnline();
    clearTimeout(saveTimer);
    saveTimer = setTimeout(flushProgressNow, 350);
  }

  let syncedResetTimer = null;

  function showSyncIcon(el, status, label) {
    el.classList.remove('is-offline', 'is-online', 'is-synced', 'is-pending', 'is-syncing', 'is-error');
    el.classList.add('is-' + status);
    el.setAttribute('aria-label', label);
  }

  function showKindleStatus(status) {
    const labels = {
      offline: 'Kindle 离线', online: 'Kindle 在线', synced: '已与 Kindle 同步',
      pending: 'Kindle 待同步', syncing: '正在与 Kindle 同步', error: 'Kindle 同步异常'
    };
    const error = status === 'error' && state.lastSyncError;
    showSyncIcon($('sysKindleSync'), status, error ? '同步异常：' + error : labels[status]);
  }

  function showDavStatus(status, detail = '') {
    const labels = {
      idle: 'WebDAV', synced: '已同步到 WebDAV', pending: 'WebDAV 待同步',
      syncing: '正在与 WebDAV 同步', error: 'WebDAV 同步异常'
    };
    const error = status === 'error' ? detail || 'WebDAV 同步异常' : '';
    showSyncIcon($('sysDavSync'), status, error || labels[status]);
    // Silent open sync must not interrupt reading. Keep the reason with the
    // retry control, including when only one of the two channels succeeded.
    let reason = $('davSyncReason');
    if (!reason && error) {
      reason = document.createElement('small');
      reason.id = 'davSyncReason';
      reason.setAttribute('role', 'status');
      reason.style.cssText = 'font-size:12px;color:var(--rb-muted);text-align:center;overflow-wrap:anywhere';
      $('quickSyncBtn').parentElement.after(reason);
    }
    if (reason) {
      reason.hidden = !error;
      reason.textContent = error;
      if (state.hudOpen) syncHudHeightVar();
    }
  }

  // The menu reports the whole attempt. Neither icon can acknowledge its peer.
  function setSyncStatus(status, result) {
    clearTimeout(syncedResetTimer);
    state.syncStatus = status;
    updateSyncAction();
    let kindle = status;
    let dav = 'idle';
    if (state.dual) {
      if (!state.online) kindle = 'offline';
      if (result && result.dual) {
        const unresolved = result.dualConflict || result.conflict;
        if (state.online) kindle = result.lanPending || unresolved ? 'pending' : 'synced';
        dav = !result.davComplete ? 'error' : unresolved ? 'pending' : 'synced';
      } else if (status === 'error') {
        // Setup failed before the two routes reported separate results.
        kindle = state.online ? 'online' : 'offline';
        dav = 'error';
      } else if (status === 'syncing' || status === 'pending') {
        dav = status;
      }
      showDavStatus(dav, result?.message || state.lastSyncError);
    }
    showKindleStatus(kindle);
    if (kindle === 'synced' || dav === 'synced') {
      syncedResetTimer = setTimeout(() => {
        if (kindle === 'synced') showKindleStatus(state.online ? 'online' : 'offline');
        if (dav === 'synced') showDavStatus('idle');
        if (state.syncStatus === 'synced') {
          state.syncStatus = state.online ? 'online' : 'offline';
          updateSyncAction();
        }
      }, 2500);
    }
  }

  function markSyncPendingIfOnline() {
    if ((state.online || state.dual) && (state.syncStatus === 'online' || state.syncStatus === 'synced')) {
      setSyncStatus('pending');
    }
  }

  function atBookEnd() {
    if (state.chapterIndex < state.chapters.length - 1) return false;
    if (state.settings.pageMode !== 'scroll') return state.pageIndex >= state.totalPages - 1;
    const vp = $('viewport');
    return vp.scrollHeight - vp.clientHeight - vp.scrollTop <= 2;
  }

  function savePosition(pos, localOnly = false) {
    clearTimeout(saveTimer);
    saveTimer = null;
    if (!bridge || !bridge.saveProgress) return false;
    const args = [pos.chapter, pos.chapterIndex, pos.offset, pos.context || '', !!pos.finished];
    const saved = bridge.savePosition ? bridge.savePosition(...args, localOnly) : bridge.saveProgress(...args);
    if (saved === false) {
      showToast('进度保存失败，请检查手机存储', 'err');
      return false;
    }
    state.progress = { ...pos, localOnly };
    return true;
  }

  function flushProgressNow() {
    if (!state.progressTouched || nativeCurlActive) return;
    const pos = currentProgressSnapshot();
    readingPosition = pos;
    const localOnly = detectLargeBackwardJump(pos, state.syncedAnchor);
    if (state.progress && !!state.progress.localOnly === localOnly && state.progress.chapterIndex === pos.chapterIndex
        && state.progress.offset === pos.offset && !!state.progress.finished === pos.finished
        && state.progress.context === pos.context) {
      clearTimeout(saveTimer);
      saveTimer = null;
      return;
    }
    if (savePosition(pos, localOnly)) markSyncPendingIfOnline();
  }

  function chapterWeight(ch) {
    if (!ch) return 0;
    if (typeof ch.length === 'number' && ch.length > 0) return ch.length;
    if (typeof ch.end === 'number' && typeof ch.start === 'number' && ch.end > ch.start) {
      return ch.end - ch.start;
    }
    return 0;
  }

  function computeBookPageStats() {
    const totalCh = Math.max(1, state.chapters.length);
    const chapIdx = Math.max(0, Math.min(totalCh - 1, state.chapterIndex));
    const chapPage = Math.max(1, state.pageIndex + 1);
    const chapPages = Math.max(1, state.totalPages);

    const curW = chapterWeight(state.chapters[chapIdx]);
    let hasAllWeights = curW > 0;
    let totalWeight = 0;
    let beforeWeight = 0;
    if (hasAllWeights) {
      for (let i = 0; i < state.chapters.length; i++) {
        const w = chapterWeight(state.chapters[i]);
        if (w <= 0) { hasAllWeights = false; break; }
        totalWeight += w;
        if (i < chapIdx) beforeWeight += w;
      }
    }

    let bookCurPage;
    let bookTotalPages;
    if (hasAllWeights && totalWeight > 0) {
      const unitPerPage = curW / chapPages;
      bookTotalPages = Math.max(totalCh, Math.round(totalWeight / unitPerPage));
      const pagesBefore = Math.round(beforeWeight / unitPerPage);
      bookCurPage = Math.max(1, Math.min(bookTotalPages, pagesBefore + chapPage));
    } else {
      bookTotalPages = Math.max(1, totalCh * chapPages);
      bookCurPage = Math.max(1, Math.min(bookTotalPages, chapIdx * chapPages + chapPage));
    }

    let ratio = bookCurPage / Math.max(1, bookTotalPages);
    if (state.settings.pageMode === 'scroll') {
      const vp = $('viewport');
      const extent = vp.scrollHeight - vp.clientHeight;
      const within = extent > 0 ? Math.min(1, Math.max(0, vp.scrollTop / extent)) : 1;
      ratio = hasAllWeights && totalWeight > 0 ? (beforeWeight + curW * within) / totalWeight
        : (chapIdx + within) / totalCh;
    }
    const bookPct = atBookEnd() ? 100 : Math.max(0, Math.min(99, Math.round(ratio * 100)));
    return { totalCh, chapIdx, chapPage, chapPages, bookCurPage, bookTotalPages, bookPct };
  }

  function updateSyncAction() {
    const btn = $('quickSyncBtn');
    const busy = state.syncStatus === 'syncing';
    btn.disabled = busy;
    btn.classList.toggle('is-online', !!state.online);
    btn.dataset.sync = state.syncStatus;
    $('quickSyncLabel').textContent = busy ? '同步中' : !state.online && !state.dual ? '尝试同步'
      : state.syncStatus === 'error' ? '重试同步' : state.syncStatus === 'synced' ? '已同步'
      : state.syncStatus === 'pending' ? '待同步' : '同步进度';
  }

  function currentTocIndex() {
    const group = tocGroups?.[state.chapterIndex];
    if (!group) return state.chapterIndex;
    if (!group.length) return group.previous;
    const selected = initialRestoreAnchor?.tocRow;
    if (selected && selected.index === state.chapterIndex) return selected.number;
    // Fonts and images can reflow without a resize. Compare live positions
    // with the top of the scroll window or the end of the visible spread.
    const scroll = state.settings.pageMode === 'scroll';
    const edge = scroll ? $('viewport').getBoundingClientRect().top + 10
      : $('stage').getBoundingClientRect().left + (state.pageIndex + 1) * state.pageStep - 4;
    const range = document.createRange();
    let lo = 0, hi = group.length;
    while (lo < hi) {
      const mid = (lo + hi) >>> 1;
      const row = group[mid];
      const seg = state.textMap[row.segment];
      if (row.start && seg) {
        range.setStart(seg.node, row.start - seg.start);
        range.setEnd(seg.node, row.start - seg.start + 1);
        const rect = range.getBoundingClientRect();
        if ((scroll ? rect.top : rect.left) > edge) {
          hi = mid;
          continue;
        }
      }
      lo = mid + 1;
    }
    // A document may begin midway through a section from the previous file.
    return Math.max(0, group[0].number + lo - 1);
  }

  function openTocRow(number, remember = true) {
    const row = toc[number];
    if (!row || number === tocIndex) return;
    if (remember) recordJumpOrigin();
    if (!row.fragment) return openChapter(row.index, null);
    state.progressTouched = true;
    const anchor = { tocRow: row };
    if (row.index !== state.chapterIndex) return openChapter(row.index, anchor);
    initialRestoreAnchor = anchor;
    jumpToProgress(anchor);
    scheduleSaveProgress();
  }

  function updateStatusStrip() {
    renderBookmark(false, nativeCurlActive ? nativeCurlOrigin?.preview : state.pageIndex);
    if (nativeCurlActive) return;
    tocIndex = currentTocIndex();
    const chapTitle = toc[tocIndex]?.title || `第 ${tocIndex + 1} 章`;
    const st = computeBookPageStats();

    $('runningChap').textContent = chapTitle;
    $('chapSub').textContent = chapTitle + ' · ' + st.bookPct + '%';

    if (state.settings.showLine) $('readingLine').firstElementChild.style.transform = 'scaleX(' + st.bookPct / 100 + ')';
    if (!state.settings.showClock && !state.settings.showTopStatus && state.settings.showProgress) {
      $('statusProg').textContent = st.bookPct + '%';
    } else if (state.statusMode === 'book') {
      $('statusProg').textContent = state.settings.pageMode === 'scroll' ? st.bookPct + '%' : `${st.bookCurPage}/${st.bookTotalPages}·${st.bookPct}%`;
    } else {
      $('statusProg').textContent = state.settings.pageMode !== 'scroll'
        ? `目录 ${tocIndex + 1}/${toc.length} · ${st.chapPage}/${st.chapPages}页`
        : `目录 ${tocIndex + 1}/${toc.length}`;
    }

    const isChapTop = state.settings.pageMode !== 'scroll'
      ? state.pageIndex === 0
      : $('viewport').scrollTop < 48;
    $('readerApp').classList.toggle('is-chap-top', isChapTop);

    const phoneSec = state.phoneReadingSec + state.activeSeconds;
    const totalSec = Math.max(state.bookReadingSec + state.activeSeconds, phoneSec);
    $('statReadMin').textContent = formatReadingDuration(totalSec);
    const readLabelEl = $('statReadLabel');
    if (readLabelEl) readLabelEl.textContent = '本书累计时长';
    const phoneEl = $('statPhoneMin');
    if (phoneEl) phoneEl.textContent = formatReadingDuration(phoneSec);

    const activeAnnCnt = state.annotations.filter(a => !a.deleted && !isBookmark(a)).length;
    $('statAnnCount').textContent = `${activeAnnCnt} 条`;

    updateSyncAction();
    $('prevChapBtn').disabled = tocIndex === 0;
    $('nextChapBtn').disabled = tocIndex >= toc.length - 1;
    $('jumpBackRow').hidden = !state.lastJumpFrom;

    if (state.hudOpen && state.hudPanelOpen) syncSlidersToState();
    if (state.settings.pageMode !== 'scroll') scheduleAdjacentPreload();
  }

  function recordJumpOrigin() {
    state.lastJumpFrom = {
      chapterIndex: state.chapterIndex,
      progress: computeCurrentPosition()
    };
  }

  function openChapter(index, restoreProg, startAtEnd, turnDir, opts) {
    if (missingTxtPart(index)) {
      showToast('上次位置超出当前 TXT 分段范围', 'warn');
      return false;
    }
    clearSyncAnchorHighlights();
    if (!(opts && opts.fromNativeCurl)) cancelNativeCurlIfActive();
    if (!bridge || !bridge.loadChapter) return;
    const idx = Math.max(0, Math.min(Math.max(0, state.chapters.length - 1), index));
    const res = loadChapterCached(idx);
    if (!res || !res.ok) {
      showToast((res && res.error) || '加载章节失败', 'err');
      return;
    }
    readingPosition = scrollCandidate = null;
    state.chapterIndex = res.index;
    state.pageIndex = 0;
    initialRestoreAnchor = restoreProg;
    // A TOC index includes covers, prefaces and other non-chapter entries.
    // Only split an explicit number when the title has a separate name.
    const chapTitle = res.title?.trim() || state.chapters[idx]?.title?.trim() || ('第 ' + (idx + 1) + ' 章');
    const parts = chapTitle.match(/^(第[\s\d０-９〇零一二三四五六七八九十百千万两壹贰叁肆伍陆柒捌玖拾]+[章节回卷篇部集])[\s：:、.·—-]*(.*)$/u);
    const title = parts?.[2].trim();
    $('chapNumber').textContent = title ? parts[1] : '';
    $('chapNumber').hidden = !title;
    $('chapHead').textContent = title || chapTitle;
    bookmarkSource = null;
    $('content').innerHTML = res.html || '';
    if (txtToc) markTxtHeadings(idx);
    else stripDuplicateLeadingTitle(chapTitle);
    if (res.isEpub) markFootnoteImages($('content'));
    markSectionBreaks();
    $('viewport').scrollTop = 0;
    buildTextMap();
    // Do not insert a future heading at an arbitrary file split.
    $('chapHead').parentElement.hidden = txtToc || !!tocGroups?.[idx]?.[0].start;
    applyAnnotationsToChapter();
    state.bionicWrapped = false;
    if (state.settings.bionicReading) {
      applyBionicToChapter();
      buildTextMap();
    }
    layoutPages();
    if (restoreProg) {
      ignoreScrollUntilMs = Date.now() + 200;
      jumpToProgress(restoreProg, opts);
    } else if (startAtEnd && state.settings.pageMode !== 'scroll') {
      state.progressTouched = true;
      state.pageIndex = Math.max(0, state.totalPages - 1);
      setStageX(-state.pageIndex * state.pageStep, false);
      if (!opts?.restoring) scheduleSaveProgress();
    } else {
      state.progressTouched = true;
      if (!opts?.restoring) scheduleSaveProgress();
    }
    const stage = $('stage');
    const dir = turnDir || 0;
    const targetX = -state.pageIndex * state.pageStep;
    const canSlide = !restoreProg
      && (state.settings.pageMode === 'paged' || (state.spread && state.settings.pageMode === 'curl')) && animateTurns()
      && state.pageStep > 0
      && ((dir > 0 && state.pageIndex === 0)
        || (dir < 0 && state.pageIndex === state.totalPages - 1));
    if (canSlide) {
      stage.classList.remove('is-entering');
      const startX = targetX + (dir > 0 ? state.pageStep : -state.pageStep);
      const mySeq = ++chapAnimSeq;
      setStageX(startX, false);
      requestAnimationFrame(() => {
        if (chapAnimSeq !== mySeq) return;
        setStageX(targetX, true);
      });
    } else {
      chapAnimSeq++;
      stage.classList.remove('is-entering');
      if (state.settings.motion && state.settings.pageMode !== 'curl' && animateTurns()) {
        void stage.offsetWidth;
        stage.classList.add('is-entering');
      }
    }
    if (restoreProg && state.progressTouched && !(opts && opts.fromSync)) scheduleSaveProgress();
    updateStatusStrip();
    return true;
  }

  function canUseNativeCurl() {
    return !state.spread && state.settings.pageMode === 'curl' && animateTurns() && !background.busy()
      && !!(bridge && typeof bridge.beginNativeCurl === 'function'
        && typeof bridge.onNativeCurlTargetReady === 'function'
        && typeof bridge.hideNativeCurl === 'function');
  }

  function canTurnDirection(dir) {
    if (dir > 0) {
      return (state.pageIndex + 1 < state.totalPages) || (state.chapterIndex + 1 < state.chapters.length);
    }
    return (state.pageIndex > 0) || (state.chapterIndex > 0);
  }

  function restoreCurlOrigin(origin) {
    if (!origin) return;
    if (origin.chapterIndex !== state.chapterIndex) {
      openChapter(origin.chapterIndex, null, false, 0, { fromNativeCurl: true, restoring: true });
    }
    state.pageIndex = Math.min(state.totalPages - 1, origin.pageIndex);
    state.progressTouched = origin.touched;
    initialRestoreAnchor = origin.anchor;
    readingPosition = origin.position;
    setStageX(-state.pageIndex * state.pageStep, false);
    updateStatusStrip();
    if (state.progressTouched && saveTimer) flushProgressNow();
  }

  function cancelNativeCurlIfActive() {
    queuedCurlTaps.length = 0;
    if (!nativeCurlActive) return;
    clearTimeout(nativeCurlWatchdog);
    nativeCurlWatchdog = null;
    const seq = nativeCurlSeq;
    const origin = nativeCurlOrigin;
    $('readerApp').classList.remove('is-capturing-paper');
    nativeCurlActive = false;
    restoreCurlOrigin(origin);
    nativeCurlOrigin = null;
    nativeCurlTarget = null;
    if (bridge && typeof bridge.hideNativeCurl === 'function') {
      try { bridge.hideNativeCurl(seq); } catch (_) {}
    }
  }

  function startNativeCurl(dir, startX, startY, curX, curY, interactive) {
    if (!canUseNativeCurl()) return false;
    if (!canTurnDirection(dir)) {
      if (!interactive) showToast(dir > 0 ? '已经是最后一页' : '已经是第一页');
      return false;
    }
    if (nativeCurlActive) return true;

    const vw = window.innerWidth || 390;
    const vh = window.innerHeight || 844;
    const vpEl = $('viewport');
    const vpRect = vpEl ? vpEl.getBoundingClientRect() : { top: 0, bottom: vh };
    const topRatio = Math.max(0, Math.min(0.4, vpRect.top / vh));
    const footer = $('statusStrip').getBoundingClientRect();
    const bodyEnd = footer.height ? Math.min(footer.top - 4, vpRect.bottom) : vpRect.bottom;
    const bottomRatio = Math.max(0.6, Math.min(1, bodyEnd / vh));

    const seq = ++nativeCurlSeq;
    nativeCurlActive = true;
    nativeCurlOrigin = { chapterIndex: state.chapterIndex, pageIndex: state.pageIndex,
      touched: state.progressTouched, anchor: initialRestoreAnchor, position: readingPosition };
    // Restrict snapshot reuse to the same layout and stable text-only chapter.
    const stable = !$('stage').querySelector('img,video,canvas') && document.fonts.status === 'loaded';
    const key = stable ? [curlLayout, state.chapterIndex, vw, vh, document.documentElement.dataset.theme,
      JSON.stringify(state.settings), state.annotations.length].join('|') : '';
    const next = state.pageIndex + dir;
    const fromKey = stable ? key + ':' + state.pageIndex : null;
    const toKey = stable && next >= 0 && next < state.totalPages ? key + ':' + next : null;
    nativeCurlTarget = { seq, dir, interactive: !!interactive };

    const sx = Math.max(0, Math.min(1, (Number.isFinite(startX) ? startX : (dir > 0 ? vw * 0.92 : vw * 0.12)) / vw));
    const sy = Math.max(0, Math.min(1, (Number.isFinite(startY) ? startY : vh * 0.72) / vh));
    const cx = Math.max(0, Math.min(1, (Number.isFinite(curX) ? curX : (dir > 0 ? vw * 0.92 : vw * 0.12)) / vw));
    const cy = Math.max(0, Math.min(1, (Number.isFinite(curY) ? curY : vh * 0.72) / vh));

    try {
      // Freeze the origin before changing any visible layers.
      bridge.beginNativeCurl(seq, dir, sx, sy, cx, cy, !!interactive, document.documentElement.dataset.theme || 'light', topRatio, bottomRatio, fromKey, toKey, background.paperKey());
    } catch (_) {
      nativeCurlActive = false;
      nativeCurlOrigin = null;
      nativeCurlTarget = null;
      return false;
    }

    clearTimeout(nativeCurlWatchdog);
    nativeCurlWatchdog = setTimeout(() => {
      if (nativeCurlSeq === seq && nativeCurlActive) {
        cancelNativeCurlIfActive();
      }
    }, 1500);
    return true;
  }

  window.__rbOnCurlCurCaptured = (seq, needPaper = false) => {
    if (seq !== nativeCurlSeq || !nativeCurlActive || !nativeCurlTarget || nativeCurlTarget.seq !== seq) return;
    if (needPaper) {
      // The frozen origin covers this one clean WebView draw. Keep the watchdog
      // armed until the native layer has captured it, even on interruption.
      $('readerApp').classList.add('is-capturing-paper');
      requestAnimationFrame(() => {
        if (nativeCurlTarget?.seq !== seq || !nativeCurlActive) return;
        try { bridge.onNativeCurlPaperReady(seq); } catch (_) { cancelNativeCurlIfActive(); }
      });
      return;
    }
    $('readerApp').classList.remove('is-capturing-paper');
    // Once Java owns the gesture only preparation can time out. A long drag is valid.
    clearTimeout(nativeCurlWatchdog);
    nativeCurlWatchdog = null;
    const dir = nativeCurlTarget.dir;
    nativeCurlTarget = null;

    // Step 2: curBitmap is safely captured on screen — now switch WebView underneath to target page/chapter.
    const next = state.pageIndex + dir;
    if (next >= 0 && next < state.totalPages) {
      nativeCurlOrigin.preview = next;
      renderBookmark(false, next);
      setStageX(-next * state.pageStep, false);
    } else if (!openChapter(state.chapterIndex + dir, null, dir < 0, 0, { fromNativeCurl: true })) {
      cancelNativeCurlIfActive();
      return;
    }

    const st = $('stage');
    if (st) void st.offsetWidth;
    requestAnimationFrame(() => {
      if (nativeCurlSeq !== seq || !nativeCurlActive) return;
      try { bridge.onNativeCurlTargetReady(seq); } catch (_) { cancelNativeCurlIfActive(); }
    });
  };

  window.__rbOnCurlFinish = (seq, committed) => {
    if (seq !== nativeCurlSeq || !nativeCurlActive) return;
    clearTimeout(nativeCurlWatchdog);
    nativeCurlWatchdog = null;
    const origin = nativeCurlOrigin;
    $('readerApp').classList.remove('is-capturing-paper');
    nativeCurlActive = false;
    nativeCurlOrigin = null;
    nativeCurlTarget = null;

    if (committed) {
      if (origin && origin.preview != null) state.pageIndex = origin.preview;
      initialRestoreAnchor = null;
      state.progressTouched = true;
      updateStatusStrip();
      scheduleSaveProgress();
      // Resolve the next direction against the committed page, including
      // chapter boundaries. A stale completion cannot consume another tap.
      while (queuedCurlTaps.length && !nativeCurlActive) {
        const tap = queuedCurlTaps.shift();
        if (!canUseNativeCurl() || state.hudOpen) {
          queuedCurlTaps.length = 0;
          break;
        }
        if (canTurnDirection(tap.dir)) turnPage(tap.dir, tap.x, tap.y);
      }
      if (nativeCurlActive && queuedCurlTaps.length) speedUpCurl();
      return;
    }

    queuedCurlTaps.length = 0;
    restoreCurlOrigin(origin);
    // Android releases the cover after the restored WebView has drawn.
    if (bridge && typeof bridge.hideNativeCurl === 'function') {
      try { bridge.hideNativeCurl(seq); } catch (_) {}
    }
  };

  function speedUpCurl() {
    try { bridge.speedUpNativeCurl?.(nativeCurlSeq); } catch (_) {}
  }

  function turnPage(dir, tapX, tapY) {
    if (nativeCurlActive) {
      if (queuedCurlTaps.length < maxQueuedCurlTaps) {
        queuedCurlTaps.push({dir, x: tapX, y: tapY});
        if (queuedCurlTaps.length === 1) speedUpCurl();
      }
      return;
    }
    clearSyncAnchorHighlights();
    touchActivity();
    chapAnimSeq++;
    if (state.settings.pageMode === 'scroll') {
      ignoreScrollUntilMs = 0;
      const vp = $('viewport');
      if (dir > 0 && vp.scrollTop + vp.clientHeight >= vp.scrollHeight - 2) {
        if (state.chapterIndex + 1 < state.chapters.length) openChapter(state.chapterIndex + 1, null);
      } else if (dir < 0 && vp.scrollTop <= 1) {
        if (state.chapterIndex > 0 && openChapter(state.chapterIndex - 1, null)) vp.scrollTop = vp.scrollHeight;
      } else {
        vp.scrollBy(0, dir * Math.max(1, vp.clientHeight - state.settings.fontSize * state.settings.lineHeight));
      }
      return;
    }
    if (canUseNativeCurl()) {
      const vw = window.innerWidth || 390;
      const vh = window.innerHeight || 844;
      const defX = dir > 0 ? vw * 0.92 : vw * 0.12;
      const defY = vh * 0.72;
      startNativeCurl(dir, tapX !== undefined ? tapX : defX, tapY !== undefined ? tapY : defY,
        tapX !== undefined ? tapX : defX, tapY !== undefined ? tapY : defY, false);
      return;
    }
    const next = state.pageIndex + dir;
    if (next >= 0 && next < state.totalPages) {
      state.progressTouched = true;
      initialRestoreAnchor = null;
      state.pageIndex = next;
      setStageX(-state.pageIndex * state.pageStep, true);
      updateStatusStrip();
      scheduleSaveProgress();
    } else if (dir > 0 && state.chapterIndex + 1 < state.chapters.length) {
      openChapter(state.chapterIndex + 1, null, false, 1);
    } else if (dir < 0 && state.chapterIndex > 0) {
      openChapter(state.chapterIndex - 1, null, true, -1);
    } else {
      showToast(dir > 0 ? '已经是最后一页' : '已经是第一页');
    }
  }

  function syncHudHeightVar() {
    const hud = $('bottomHud');
    const appEl = $('readerApp');
    if (!hud || !appEl) return;
    const bottomGap = parseFloat(window.getComputedStyle(hud).bottom) || 0;
    const h = (hud.offsetHeight || 290) + bottomGap;
    appEl.style.setProperty('--rb-hud-h', Math.round(h) + 'px');
  }

  // Keep the same shell and bottom edge. Only the outgoing and incoming pages
  // overlap during a switch. Rapid reversals start from the current visible height.
  const panelTransitions = new WeakMap();
  function transitionPage(host, next, animate = true, direction = 0) {
    const previous = host.querySelector(':scope > .is-active');
    const moving = animate && state.settings.motion && host.animate && !reducedMotion.matches;
    const from = moving ? host.getBoundingClientRect().height : 0;
    const opacity = moving && previous ? getComputedStyle(previous).opacity : '1';
    // A quick back tap can reverse a push before either page has settled.
    const slide = moving && direction && previous && next;
    const outgoing = slide ? getComputedStyle(previous).transform : null;
    const returning = slide && next.classList.contains('is-leaving');
    const start = slide ? (returning
      ? { opacity: getComputedStyle(next).opacity, transform: getComputedStyle(next).transform }
      : { opacity: 0, transform: 'translateX(' + direction * 30 + 'px)' }) : null;
    const running = panelTransitions.get(host);
    if (running) running.forEach(a => a.cancel());
    panelTransitions.delete(host);
    for (const page of host.children) {
      const active = page === next;
      const leaving = moving && page === previous && !active;
      page.hidden = !active && !leaving;
      page.inert = !active;
      page.setAttribute('aria-hidden', String(!active));
      page.classList.toggle('is-active', active);
      page.classList.toggle('is-leaving', leaving);
    }
    if (next && direction >= 0 && next.classList.contains('rb-hud-panel')) next.scrollTop = 0;
    if (!moving || previous === next) return;
    const to = next ? next.getBoundingClientRect().height : 0;
    const animations = [];
    panelTransitions.set(host, animations);
    if (previous) {
      const fade = slide
        ? previous.animate([{ opacity, transform: outgoing }, { opacity: 0, transform: 'translateX(' + -direction * 24 + 'px)' }],
          { duration: 135, easing: 'ease-out', fill: 'forwards' })
        : previous.animate([{ opacity }, { opacity: 0 }], { duration: 85, fill: 'forwards' });
      fade.onfinish = () => {
        if (panelTransitions.get(host) !== animations) return;
        previous.hidden = true;
        previous.classList.remove('is-leaving');
        fade.cancel();
      };
      animations.push(fade);
    }
    const resize = host.animate([{ height: from + 'px' }, { height: to + 'px' }],
      { duration: 215, easing: 'cubic-bezier(.22,.7,.2,1)' });
    animations.push(resize);
    if (slide) {
      animations.push(next.animate([start, { opacity: 1, transform: 'translateX(0)' }],
        { delay: returning ? 0 : 40, duration: returning ? 215 : 175, easing: 'cubic-bezier(.22,.7,.2,1)', fill: 'backwards' }));
    } else if (next) animations.push(next.animate([{ opacity: 0 }, { opacity: 1 }],
      { delay: previous ? 72 : 30, duration: 140, easing: 'ease-out', fill: 'backwards' }));
    resize.onfinish = resize.oncancel = () => {
      if (panelTransitions.get(host) !== animations) return;
      // A late fade with forwards fill can otherwise keep this page transparent
      // the next time it opens, even after hidden and inert have been reset.
      panelTransitions.delete(host);
      if (previous) {
        previous.hidden = true;
        previous.classList.remove('is-leaving');
      }
      for (const animation of animations) animation.cancel();
    };
  }

  function showOptionsPage(motion, animate = true) {
    $('readerApp').classList.toggle('motion-open', motion);
    const page = $(motion ? 'motionSheet' : 'readingOptions');
    transitionPage(page.parentElement, page, animate);
    $('moreSheet').querySelector('.rb-sheet').setAttribute('aria-label', motion ? '动画与触感' : '阅读设置');
  }

  function syncTopMenu() {
    const visible = state.hudOpen && !state.hudPanelOpen && !isSheetOpen('drawerSheet') && !isSheetOpen('moreSheet');
    const bar = $('topBar');
    bar.classList.toggle('is-open', visible);
    bar.setAttribute('aria-hidden', String(!visible));
    bar.inert = !visible;
    $('readerApp').classList.toggle('has-top-menu', visible);
  }

  function setHud(open) {
    if (open) {
      cancelNativeCurlIfActive();
      clearGesture();
      stopRebound();
      suppressGestureClick = false;
    }
    state.hudOpen = open;
    const hud = $('bottomHud');
    $('readerApp').classList.toggle('is-hud-open', open);
    // Reset the last page only on re-entry so dismissal keeps its full height.
    if (open && state.hudPanelOpen) openHudPanel(null, false);
    hud.classList.toggle('is-open', open);
    hud.setAttribute('aria-hidden', String(!open));
    hud.inert = !open;
    syncTopMenu();
  }

  function openHudPanel(panel, animate = true) {
    const direction = panel === 'background' ? 1 : state.hudPanelOpen === 'background' && panel === 'appearance' ? -1 : 0;
    state.hudPanelOpen = panel;
    const body = $('bottomHud').querySelector('.rb-hud-body');
    const next = panel ? body.querySelector('[data-panel="' + panel + '"]') : null;
    if (next) syncSlidersToState();
    body.classList.toggle('is-appearance', panel === 'appearance' || panel === 'background');
    transitionPage(body, next, animate, direction);
    $('openBackground').setAttribute('aria-expanded', String(panel === 'background'));
    const dockPanel = panel === 'background' ? 'appearance' : panel;
    document.querySelectorAll('.rb-dock-btn[data-panel]').forEach(btn => {
      const active = btn.dataset.panel === dockPanel;
      btn.classList.toggle('is-active', active);
      btn.setAttribute('aria-expanded', String(active));
    });
    syncTopMenu();
  }

  function renderFontList(fonts) {
    if (Array.isArray(fonts)) state.fonts = fonts;
    const list = $('fontList');
    list.innerHTML = '';
    const builtins = [
      { id: 'system-sans', label: '系统黑体', ff: '-apple-system, BlinkMacSystemFont, "PingFang SC", sans-serif' },
      { id: 'system-serif', label: '系统宋体', ff: '"Songti SC", "STSong", "Noto Serif CJK SC", Georgia, serif' }
    ];
    for (const b of builtins) {
      const btn = document.createElement('button');
      btn.type = 'button';
      const active = state.settings.fontFamily === b.id;
      btn.className = 'rb-font-item' + (active ? ' is-active' : '');
      btn.innerHTML = `<span class="rb-font-name" style="font-family:${b.ff}">${b.label}</span><small>${active ? '使用中' : '内置'}</small>`;
      btn.onclick = () => { state.settings.fontFamily = b.id; persistSettings(); renderFontList(); };
      list.appendChild(btn);
    }
    for (const f of state.fonts) {
      const checkName = `${f.displayName || ''} ${f.name || ''}`;
      if (/emoji|symbol|dingbat|wingding|webding|marlett/i.test(checkName) && state.settings.fontFamily !== f.name) {
        continue;
      }
      const btn = document.createElement('button');
      btn.type = 'button';
      const active = state.settings.fontFamily === f.name;
      btn.className = 'rb-font-item' + (active ? ' is-active' : '');
      const sizeStr = (!f.downloaded && f.size > 0) ? ` ${(f.size / 1048576).toFixed(1)}M` : '';
      const status = active ? '使用中' : (f.downloaded ? '已缓存' : (state.online ? `下载${sizeStr}` : '需连 Kindle'));
      let nameStyle = '';
      if (f.downloaded) {
        ensureFontFace(f.name);
        nameStyle = ` style="font-family:'${fontCssName(f.name)}', sans-serif"`;
      }
      btn.innerHTML = `<span class="rb-font-name"${nameStyle}>${escHtml(f.displayName || f.name)}</span><small>${status}</small>`;
      btn.onclick = () => {
        if (f.downloaded) {
          state.settings.fontFamily = f.name;
          persistSettings();
          renderFontList();
          relayoutAfterFontChange(f.name);
        } else if (state.online && bridge && bridge.downloadKindleFont) {
          showToast('正在下载字体…');
          bridge.downloadKindleFont(f.name);
        } else {
          showToast('连接 Kindle 后可下载该字体', 'warn');
        }
      };
      list.appendChild(btn);
    }
    $('curFontLabel').textContent = resolveFontDisplayName(state.settings.fontFamily);
  }

  function highlightSnippetHtml(snippet, query) {
    const safe = escHtml(snippet || '');
    const q = String(query || '').trim();
    if (!q) return safe;
    const escapedQ = q.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
    try {
      return safe.replace(new RegExp(escapedQ, 'gi'), (m) => `<mark class="rb-search-hit">${m}</mark>`);
    } catch (_) {
      return safe;
    }
  }

  function renderDrawerList() {
    const list = $('drawerList');
    if (!list) return;
    list.innerHTML = '';
    const q = (state.searchQuery || '').trim();
    const sortBtn = $('tocSortBtn');
    if (sortBtn) {
      sortBtn.hidden = !(state.drawerTab === 'toc' && !q);
      sortBtn.textContent = state.tocReversed ? '正序' : '倒序';
    }
    const clearBtn = $('drawerSearchClear');
    if (clearBtn) clearBtn.hidden = !q;

    if (q && state.drawerTab === 'toc') {
      if (state.searchLoading) {
        const loading = document.createElement('div');
        loading.style.cssText = 'padding:36px 20px;text-align:center;color:var(--rb-muted);font-size:13.5px';
        loading.textContent = '正在搜索本书…';
        list.appendChild(loading);
        return;
      }
      if (!state.searchResults.length) {
        const empty = document.createElement('div');
        empty.style.cssText = 'padding:36px 20px;text-align:center;color:var(--rb-muted);font-size:13.5px';
        empty.textContent = `未找到包含“${q}”的内容`;
        list.appendChild(empty);
        return;
      }
      for (const hit of state.searchResults) {
        const btn = document.createElement('button');
        btn.type = 'button';
        btn.className = 'rb-search-row';
        const chLabel = searchTitle(hit);
        btn.innerHTML = `<div class="rb-search-chap">${escHtml(chLabel)}</div><div class="rb-search-snip">${highlightSnippetHtml(hit.snippet, hit.query || q)}</div>`;
        btn.onclick = () => {
          closeSheet('drawerSheet');
          recordJumpOrigin();
          setHud(false);
          state.progressTouched = true;
          openChapter(hit.chapterIndex || 0, { offset: hit.offset || 0, context: hit.query || q }, false, 0, { flashAnchor: true });
        };
        list.appendChild(btn);
      }
      return;
    }

    if (state.drawerTab === 'toc') {
      const bookmarks = new Set(state.annotations.filter(isBookmark).map(a => {
        const index = resolveAnnotationChapterIndex(a);
        const group = tocGroups?.[index];
        if (!group) return index;
        if (!group.length || (txtToc && !a.start && group[0].paragraph)) return group.previous;
        if (txtToc && group[0].paragraph) return bookmarkTocRows.get(a);
        if (group.length === 1 || !a.start) return group[0].number;
        // Only the loaded document has an exact native bookmark -> text map.
        // Do not open other files to paint badges, or mark every sibling.
        return bookmarkTocRows.get(a);
      }));
      let curEl = null;
      const rows = state.tocReversed ? [...toc].reverse() : toc;
      for (const row of rows) {
        const btn = document.createElement('button');
        btn.type = 'button';
        const isCur = row.number === tocIndex;
        btn.className = 'rb-toc-row' + (isCur ? ' is-cur' : '');
        btn.classList.toggle('is-bookmarked', bookmarks.has(row.number));
        btn.textContent = row.title || `第 ${row.number + 1} 章`;
        if (isCur) curEl = btn;
        btn.onclick = () => {
          closeSheet('drawerSheet');
          setHud(false);
          openTocRow(row.number);
        };
        list.appendChild(btn);
      }
      if (curEl) {
        requestAnimationFrame(() => {
          try { curEl.scrollIntoView({ block: 'center' }); } catch (_) {}
        });
      }
    } else {
      const needle = q.toLowerCase().replace(/\s/g,'');
      const points = state.drawerTab === 'bookmark';
      const active = state.annotations.filter(a => {
        if (a.deleted || points !== isBookmark(a)) return false;
        const fields = points ? [a.quote, a.after, state.chapters[resolveAnnotationChapterIndex(a)]?.title] : [a.quote, a.note];
        return !needle || fields.some(text => (text || '').replace(/\s/g, '').toLowerCase().includes(needle));
      });
      if (points) active.sort((a, b) => resolveAnnotationChapterIndex(a) - resolveAnnotationChapterIndex(b) || a.start - b.start);
      if (!active.length) {
        const empty = document.createElement('div');
        empty.style.cssText = 'padding:40px 20px;text-align:center;color:var(--rb-muted);font-size:13.5px';
        empty.textContent = points ? (q ? '没有匹配的书签' : '暂无书签，下拉正文即可添加')
          : q ? '没有匹配的划线或笔记' : '暂无划线或想法，长按正文即可添加';
        list.appendChild(empty);
      } else {
        for (const a of active) {
          const btn = document.createElement('button');
          btn.type = 'button';
          btn.className = 'rb-ann-row';
          const resolved = resolveAnnotationChapterIndex(a);
          const chObj = resolved >= 0 ? state.chapters[resolved] : null;
          const chName = (chObj && chObj.title) ? chObj.title : '';
          const isNote = !!(a.note && a.note.trim());
          const metaHtml = `<div class="rb-ann-meta"><span>${escHtml(chName || '正文')}</span><span class="rb-ann-badge${isNote ? ' is-note' : ''}">${points ? '书签' : isNote ? '想法' : '划线'}</span></div>`;
          const excerpt = points ? a.quote || a.after || (a.start ? '位置 ' + a.start : '章节开头') : a.quote;
          btn.innerHTML = `${metaHtml}<div class="rb-ann-quote">${escHtml(excerpt || '')}</div>${isNote ? `<div class="rb-ann-note">${escHtml(a.note)}</div>` : ''}`;
          btn.onclick = () => {
            closeSheet('drawerSheet');
            recordJumpOrigin();
            setHud(false);
            const idx = resolved >= 0 ? resolved : state.chapterIndex;
            state.progressTouched = true;
            openChapter(idx, points ? { offset: a.start, bookmark: a } : { offset: a.start || 0, context: a.quote || '', annId: a.id });
          };
          list.appendChild(btn);
        }
      }
    }
  }

  function openDrawer(tab, focusSearch) {
    clearTimeout(searchTimer);
    if (state.searchLoading && bridge && bridge.searchBook) bridge.searchBook('');
    $('drawerSearchInput').placeholder = tab === 'bookmark' ? '搜索书签或章节' : tab === 'ann' ? '搜索划线或笔记' : '搜索本书关键词';
    state.drawerTab = tab;
    $('tabTocBtn').classList.toggle('is-active', tab === 'toc');
    $('tabBookmarks').classList.toggle('is-active', tab === 'bookmark');
    $('tabAnnBtn').classList.toggle('is-active', tab === 'ann');
    if (!focusSearch) {
      state.searchQuery = '';
      state.searchResults = [];
      state.searchLoading = false;
      const inp = $('drawerSearchInput');
      if (inp) inp.value = '';
    }
    renderDrawerList();
    openSheet('drawerSheet');

    if (focusSearch) {
      setTimeout(() => { if (isSheetOpen('drawerSheet')) $('drawerSearchInput')?.focus(); }, 180);
    }
  }

  function hideSelectionBar() {
    const bar = $('selBar');
    bar.classList.remove('is-open');
    bar.setAttribute('aria-hidden', 'true');
  }

  function showSelectionBarNearRect(rect) {
    const bar = $('selBar');
    const vw = window.innerWidth || 390;
    const vh = window.innerHeight || 844;
    const barW = bar.offsetWidth || 210;
    const barH = bar.offsetHeight || 40;
    const selCx = (rect.left + rect.right) / 2;
    const safe = getComputedStyle(document.documentElement);
    const left = parseFloat(safe.getPropertyValue('--rb-safe-left')) || 0;
    const right = parseFloat(safe.getPropertyValue('--rb-safe-right')) || 0;
    const cx = Math.max(left + barW / 2 + 12, Math.min(vw - right - barW / 2 - 12, selCx));
    const arrowX = Math.max(18, Math.min(barW - 18, selCx - (cx - barW / 2)));
    const safeTop = parseFloat(window.getComputedStyle(document.documentElement).getPropertyValue('--rb-safe-top')) || 0;
    let top = rect.top - barH - 12;
    let isBelow = false;
    if (top < safeTop + 14) {
      isBelow = true;
      top = Math.min(vh - barH - 24, rect.bottom + 28);
    }
    bar.style.setProperty('--rb-sel-arrow-x', `${Math.round(arrowX)}px`);
    bar.style.left = `${Math.round(cx)}px`;
    bar.style.top = `${Math.round(Math.max(12, top))}px`;
    bar.classList.toggle('is-below', isBelow);
    bar.classList.add('is-open');
    bar.setAttribute('aria-hidden', 'false');
  }

  let lastSelKey = '';
  let lastSelectionActiveSent = false;
  let jsTouchDown = false;

  function syncSelectionActive(active) {
    const next = !!active;
    if (next === lastSelectionActiveSent) return;
    lastSelectionActiveSent = next;
    if (bridge && typeof bridge.setSelectionActive === 'function') {
      try { bridge.setSelectionActive(next); } catch (_) {}
    }
  }

  function isUserTouching() {
    if (jsTouchDown) return true;
    if (bridge && typeof bridge.isTouchDown === 'function') {
      try { return !!bridge.isTouchDown(); } catch (_) {}
    }
    return false;
  }

  function getContentSelectionKey() {
    const sel = window.getSelection();
    if (!sel || sel.isCollapsed || sel.rangeCount === 0) return '';
    const range = sel.getRangeAt(0);
    const contentEl = $('content');
    if (!contentEl || !contentEl.contains(range.commonAncestorContainer)) return '';
    const quote = sel.toString().trim();
    if (!quote) return '';
    const start = computeRangeCharOffset(range.startContainer, range.startOffset, false);
    const end = computeRangeCharOffset(range.endContainer, range.endOffset, true);
    const first = quote.charAt(0);
    const last = quote.charAt(quote.length - 1);
    return `${start}:${end}:${quote.length}:${first}:${last}`;
  }

  function scheduleSelectionBarShow(delayMs) {
    clearTimeout(selCheckTimer);
    if (isUserTouching()) return;
    selCheckTimer = setTimeout(() => {
      if (!isUserTouching()) handleSelectionCheck();
    }, delayMs);
  }

  window.__rbOnTouchEnd = () => {
    jsTouchDown = false;
    if (isSheetOpen('selBar')) return;
    const key = getContentSelectionKey();
    if (key) scheduleSelectionBarShow(160);
  };

  document.addEventListener('touchstart', () => { jsTouchDown = true; }, { capture: true, passive: true });
  document.addEventListener('mousedown', () => { jsTouchDown = true; }, { capture: true, passive: true });
  document.addEventListener('touchend', () => { jsTouchDown = false; }, { capture: true, passive: true });
  document.addEventListener('touchcancel', () => { jsTouchDown = false; }, { capture: true, passive: true });
  document.addEventListener('mouseup', () => { jsTouchDown = false; }, { capture: true, passive: true });

  function handleSelectionCheck() {
    const sel = window.getSelection();
    if (!sel || sel.isCollapsed || sel.rangeCount === 0) {
      lastSelKey = '';
      syncSelectionActive(false);
      hideSelectionBar();
      state.pendingSel = null;
      return;
    }
    const range = sel.getRangeAt(0);
    if (!$('content').contains(range.commonAncestorContainer)) {
      lastSelKey = '';
      syncSelectionActive(false);
      hideSelectionBar();
      return;
    }
    const quote = sel.toString().trim();
    if (!quote) {
      lastSelKey = '';
      syncSelectionActive(false);
      hideSelectionBar();
      return;
    }
    if (isUserTouching()) return;
    const start = computeRangeCharOffset(range.startContainer, range.startOffset, false);
    const end = computeRangeCharOffset(range.endContainer, range.endOffset, true);
    let s = Math.min(start, end);
    let e = Math.max(start, end);
    if (e <= s) {
      const idx = state.plainText.indexOf(quote);
      if (idx >= 0) {
        s = idx;
        e = idx + quote.length;
      }
    }
    state.pendingSel = { quote, start: s, end: e };
    showSelectionBarNearRect(range.getBoundingClientRect());
  }

  function computeRangeCharOffset(container, offset, isEnd) {
    if (container.nodeType === Node.TEXT_NODE) {
      const seg = state.textMap.find(s => s.node === container);
      if (seg) return seg.start + offset;
    }
    const children = container.childNodes;
    if (children && children.length) {
      const target = children[Math.max(0, Math.min(children.length - 1, isEnd ? offset - 1 : offset))];
      if (target) {
        const walker = document.createTreeWalker(target, NodeFilter.SHOW_TEXT, null);
        let node = null;
        let last = null;
        while ((node = walker.nextNode())) {
          if (!isEnd) {
            const seg = state.textMap.find(s => s.node === node);
            if (seg) return seg.start;
          }
          last = node;
        }
        if (last) {
          const seg = state.textMap.find(s => s.node === last);
          if (seg) return seg.end;
        }
      }
    }
    return 0;
  }

  function saveSelectedAnnotation(kind, noteText, existingId, draftTarget) {
    if (!bridge || !bridge.saveAnnotation) return;
    const id = existingId || '';
    let quote = '';
    let start = 0;
    let end = 0;
    let chap = currentChapterKey();
    if (existingId) {
      const cur = state.annotations.find(a => a.id === existingId);
      if (!cur) return;
      quote = cur.quote;
      start = cur.start;
      end = cur.end;
      chap = cur.chapter || chap;
    } else if (draftTarget) {
      quote = draftTarget.quote;
      start = draftTarget.start;
      end = draftTarget.end;
      chap = draftTarget.chapter || chap;
    } else if (state.pendingSel) {
      quote = state.pendingSel.quote;
      start = state.pendingSel.start;
      end = state.pendingSel.end;
    } else {
      return;
    }
    if (!existingId && state.plainText && start >= 0 && end > start) {
      start = utf8ByteLen(state.plainText, start);
      end = start + utf8ByteLen(quote, quote.length);
    }
    const raw = bridge.saveAnnotation(id, kind, chap, quote, noteText || '', start, end);
    const updated = JSON.parse(raw || 'null');
    if (!Array.isArray(updated)) {
      showToast('保存失败，请检查手机存储后重试', 'err');
      return false;
    }
    state.annotations = updated;
    state.pendingSel = null;
    window.getSelection()?.removeAllRanges();
    hideSelectionBar();
    refreshChapterMarksInPlace();
    markSyncPendingIfOnline();
    if (utf8ByteLen(noteText || '', (noteText || '').length) > 256 || utf8ByteLen(quote, quote.length) > 2048)
      showToast('超过 Kindle 标注长度限制，全文已保存在手机', 'warn');
    else showToast(kind === 'note' ? '想法已保存' : '已划线', 'ok');
    return true;
  }

  function findElementByIdOrName(root, id) {
    if (!root || !id) return null;
    try {
      const escaped = typeof CSS !== 'undefined' && CSS.escape ? CSS.escape(id) : id.replace(/([^\w-])/g, '\\$1');
      const byId = root.querySelector('#' + escaped);
      if (byId) return byId;
      return root.querySelector('[name="' + id.replace(/"/g, '\\"') + '"]');
    } catch (_) {
      return null;
    }
  }

  function extractFootnoteTextFromRoot(root, fragId) {
    const el = findElementByIdOrName(root, fragId);
    if (!el) return '';
    let container = el;
    let text = (container.textContent || '').trim();
    if (!text && container.parentElement) {
      container = container.parentElement;
      text = (container.textContent || '').trim();
    }
    const block = container.closest ? container.closest('aside, li, p, dd, div') : null;
    if (block && text.length < 6) {
      text = (block.textContent || '').trim();
    }
    return text.replace(/[↩↑⇧]\s*$/g, '').trim();
  }

  function showFootnotePopup(title, bodyText) {
    $('footnoteTitle').textContent = title || '注释';
    $('footnoteBody').textContent = bodyText || '未找到对应注释内容';
    openSheet('footnoteSheet');
  }

  function handleContentLinkClick(link) {
    const rawHref = (link.getAttribute('href') || '').trim();
    if (!rawHref) return false;
    const linkLabel = (link.textContent || '').trim();
    const title = linkLabel ? `注释 ${linkLabel}` : '注释';

    if (rawHref.startsWith('#')) {
      const frag = decodeURIComponent(rawHref.slice(1));
      const text = extractFootnoteTextFromRoot($('content'), frag);
      if (text) {
        showFootnotePopup(title, text);
      } else {
        showToast('未在本章找到对应注释', 'warn');
      }
      return true;
    }

    const prefix = 'https://reader.local/book-res/';
    if (rawHref.startsWith(prefix)) {
      const rest = rawHref.slice(prefix.length);
      const hashIdx = rest.indexOf('#');
      const zipPath = decodeURIComponent(hashIdx >= 0 ? rest.slice(0, hashIdx) : rest);
      const frag = hashIdx >= 0 ? decodeURIComponent(rest.slice(hashIdx + 1)) : '';

      if (frag) {
        let text = '';
        const curChap = state.chapters[state.chapterIndex];
        const curPath = curChap && curChap.path ? String(curChap.path).replace(/\\/g, '/') : '';
        if (curPath && (curPath === zipPath || curPath.endsWith('/' + zipPath) || zipPath.endsWith('/' + curPath))) {
          text = extractFootnoteTextFromRoot($('content'), frag);
        }
        if (!text && bridge && bridge.loadEpubResourceText) {
          const html = bridge.loadEpubResourceText(zipPath);
          if (html) {
            const doc = new DOMParser().parseFromString(html, 'text/html');
            text = extractFootnoteTextFromRoot(doc, frag);
          }
        }
        if (text) {
          showFootnotePopup(title, text);
          return true;
        }
      }

      const normZip = zipPath.replace(/\\/g, '/').replace(/^\/+/, '');
      for (let i = 0; i < state.chapters.length; i++) {
        const cp = state.chapters[i].path ? String(state.chapters[i].path).replace(/\\/g, '/').replace(/^\/+/, '') : '';
        if (cp && (cp === normZip || cp.endsWith('/' + normZip) || normZip.endsWith('/' + cp))) {
          recordJumpOrigin();
          openChapter(i, null, false);
          return true;
        }
      }
      if (frag) {
        showToast('未找到对应注释内容', 'warn');
        return true;
      }
    }
    return false;
  }

  function escHtml(s) {
    return String(s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
  }

  function jumpToChapterPage(index) {
    if (index === state.pageIndex) return;
    recordJumpOrigin();
    clearSyncAnchorHighlights();
    initialRestoreAnchor = null;
    state.progressTouched = true;
    state.pageIndex = index;
    setStageX(-index * state.pageStep, true);
    updateStatusStrip();
    scheduleSaveProgress();
  }

  // Touch & Tap gestures (drag-follow paged + cover slide + anti-conflict brightness)
  let touchStartX = 0, touchStartY = 0, touchTime = 0, draggingBright = false, brightStart = 0.5;
  let brightCandidate = false, dragAxis = '', pageDragging = false, lastDragDx = 0;
  let selActiveBeforeTap = false, selDismissedAt = 0;

  function hasActiveSelection() {
    const sel = window.getSelection();
    return !!(state.pendingSel || isSheetOpen('selBar') || (sel && !sel.isCollapsed));
  }

  function dismissActiveSelection(recordCooldown) {
    clearTimeout(selCheckTimer);
    lastSelKey = '';
    syncSelectionActive(false);
    state.pendingSel = null;
    selDismissedAt = recordCooldown ? Date.now() : 0;
    const sel = window.getSelection();
    if (sel && !sel.isCollapsed) sel.removeAllRanges();
    hideSelectionBar();
  }

  $('viewport').addEventListener('mousedown', () => {
    selActiveBeforeTap = hasActiveSelection();
  }, { passive: true });

  // No timer or second-finger wait on the single-touch path. Only take
  // ownership after a second contact or a directional drag.
  let gesture = null;
  let suppressGestureClick = false;
  let previewFrame = 0;
  let pullCandidate = false;
  let rebound = null;

  function readingTouch(type, handler, passive) {
    for (const id of ['viewport', 'runningHead', 'statusStrip']) {
      $(id).addEventListener(type, handler, { passive });
    }
  }

  function gestureHint(title, text = '', ratio = null, size = null) {
    const el = $('gestureHint');
    el.classList.toggle('is-seeking', ratio !== null);
    el.classList.toggle('is-sizing', size !== null);
    $('gestureTitle').style.fontSize = size ? size + 'px' : '';
    el.classList.add('is-visible');
    $('gestureTitle').textContent = title;
    $('gestureText').textContent = text;
    $('seekRail').hidden = ratio === null;
    if (ratio !== null) $('seekRail').firstElementChild.style.transform = 'scaleX(' + ratio + ')';
  }

  function stopRebound() {
    if (!rebound) return;
    rebound.cancel();
    rebound = null;
  }

  function clearGesture() {
    if (!gesture) return;
    cancelAnimationFrame(previewFrame);
    previewFrame = 0;
    if (gesture.kind === 'bookmark') {
      const page = $('readerPage');
      renderBookmark();
      const transform = page.style.transform;
      page.style.removeProperty('transform');
      if (transform && state.settings.motion && !reducedMotion.matches && page.animate) {
        rebound = page.animate([{ transform }, { transform: 'translateY(0)' }],
          { duration: 220, easing: 'cubic-bezier(.22,.7,.2,1)' });
      }
    }
    gesture = null;
    $('gestureHint').classList.remove('is-visible');
  }

  function startTwoTouch(e) {
    const interrupted = gesture || dragAxis || nativeCurlActive;
    if (pageDragging && !nativeCurlActive) setStageX(-state.pageIndex * state.pageStep, true);
    pageDragging = draggingBright = brightCandidate = false;
    clearGesture();
    suppressGestureClick = true;
    gesture = { kind: 'cancel' };
    if (interrupted || e.touches.length !== 2 || state.hudOpen || selActiveBeforeTap ||
        (!state.settings.pinchFont && !state.settings.twoTapNight)) return;
    const [a, b] = e.touches;
    if (a.target.closest('a, mark, button, #scrollNav') || b.target.closest('a, mark, button, #scrollNav')) return;
    gesture = {
      kind: 'two', chapter: state.chapterIndex, a, b, tap: true,
      distance: Math.hypot(a.clientX - b.clientX, a.clientY - b.clientY),
      size: state.settings.fontSize
    };
  }

  function moveTwoTouch(g, touches) {
    if (touches.length !== 2) {
      g.tap = false;
      return;
    }
    const [a, b] = touches[0].identifier === g.a.identifier ? touches : [touches[1], touches[0]];
    if (Math.hypot(a.clientX - g.a.clientX, a.clientY - g.a.clientY) > 10 ||
        Math.hypot(b.clientX - g.b.clientX, b.clientY - g.b.clientY) > 10) g.tap = false;
    const change = Math.hypot(a.clientX - b.clientX, a.clientY - b.clientY) - g.distance;
    if (!g.pinching && Math.abs(change) < 12) return;
    g.tap = false;
    if (!state.settings.pinchFont) return;
    g.pinching = true;
    const size = Math.max(13, Math.min(30, state.settings.fontSize + Math.round(change / 18)));
    if (size === g.size && g.previewed) return;
    g.size = size;
    g.previewed = true;
    gestureHint('字号 ' + size, '', null, size);
  }

  function moveRibbon(g, dy) {
    const armed = dy >= g.threshold;
    if (armed !== g.armed) {
      if (armed) triggerHapticTick();
      g.armed = armed;
      renderBookmark(armed);
    }
    // Keep the page under the finger, then add resistance beyond the trigger.
    const distance = armed ? g.threshold + Math.min(40, (dy - g.threshold) * .22) : Math.max(0, dy);
    $('readerPage').style.transform = 'translateY(' + distance + 'px)';
  }

  function moveSeek(g, x, dy) {
    const railInset = Math.min(32, window.innerWidth * .08);
    const ratio = Math.max(0, Math.min(1, (x - railInset) / (window.innerWidth - 2 * railInset)));
    const target = Math.round(ratio * g.max);
    const cancel = dy < -48;
    if (g.target === target && g.cancel === cancel) return;
    g.target = target;
    g.cancel = cancel;
    if (previewFrame) return;
    previewFrame = requestAnimationFrame(() => {
      previewFrame = 0;
      if (gesture !== g) return;
      const fraction = g.target / g.max;
      if (g.cancel) return gestureHint('松手取消跳转', '', fraction);
      const delta = g.scroll ? g.target - $('viewport').scrollTop : 0;
      const snippet = visibleSnippetAt(g.scroll ? 0 : g.target, delta);
      const page = g.scroll ? '本章' : (g.target + 1) + ' / ' + (g.max + 1) + ' 页';
      gestureHint(page + ' · ' + Math.round(fraction * 100) + '%', snippet.context || $('runningChap').textContent, fraction);
    });
  }

  function finishGesture(e) {
    if (e.cancelable) e.preventDefault();
    if (e.touches.length) return;
    const g = gesture;
    clearGesture();
    if (state.hudOpen || nativeCurlActive || g.chapter !== state.chapterIndex || hasActiveSelection()) return;
    if (g.kind === 'two') {
      if (g.pinching && g.size !== state.settings.fontSize) {
        state.settings.fontSize = g.size;
        persistSettings();
        triggerHapticTick();
      } else if (g.tap && state.settings.twoTapNight && Date.now() - touchTime <= 280) {
        toggleNightMode();
        triggerHapticTick();
      }
    } else if (g.kind === 'bookmark' && g.armed) {
      toggleBookmark();
    } else if (g.kind === 'seek' && !g.cancel) {
      if (!g.scroll) jumpToChapterPage(g.target);
      else {
        recordJumpOrigin();
        $('viewport').scrollTop = g.target;
      }
    }
  }

  function directionalGesture(e, dx, dy) {
    const s = state.settings;
    const scroll = s.pageMode === 'scroll';
    const pull = pullCandidate && dy > 8 && dy > Math.abs(dx) * 1.35;
    const seek = s.swipeProgress && Math.abs(dx) > 10 && Math.abs(dx) > Math.abs(dy) * 1.4 &&
      (e.currentTarget === $('statusStrip') || touchStartY >= window.innerHeight - 55);
    if ((!pull && !seek) || e.target.closest('a, mark, button:not(#statusRight), #scrollNav')) return null;
    if (pull) {
      const inset = parseFloat(getComputedStyle(document.documentElement).getPropertyValue('--rb-safe-top')) || 0;
      return { kind: 'bookmark', chapter: state.chapterIndex, threshold: Math.max(64, inset + 36) };
    }
    const vp = $('viewport');
    const max = scroll ? vp.scrollHeight - vp.clientHeight : state.totalPages - 1;
    return max > 0 ? { kind: 'seek', chapter: state.chapterIndex, max, scroll } : null;
  }

  readingTouch('touchstart', e => {
    if (e.touches.length > 1) {
      startTwoTouch(e);
      return;
    }
    suppressGestureClick = false;
    clearGesture();
    stopRebound();
    touchActivity();
    ignoreScrollUntilMs = 0;
    selActiveBeforeTap = hasActiveSelection();
    draggingBright = false;
    brightCandidate = false;
    dragAxis = '';
    pageDragging = false;
    lastDragDx = 0;
    if (e.touches.length !== 1) return;
    const t = e.touches[0];
    touchStartX = t.clientX;
    touchStartY = t.clientY;
    touchTime = Date.now();
    // Avoid Xiaomi/Android system edge-back gesture zone (<22px) and require vertical lock before dragging brightness.
    brightCandidate = e.currentTarget === $('viewport') && state.settings.pageMode !== 'scroll' && t.clientX >= 22 && t.clientX <= 64 && !selActiveBeforeTap && !state.hudOpen;
    // Decide at contact. Scrolling back to the start must not arm a bookmark mid-swipe.
    pullCandidate = state.settings.pullBookmark && !brightCandidate &&
      (state.settings.pageMode !== 'scroll' || e.currentTarget !== $('viewport') || $('viewport').scrollTop <= 0);
    if (brightCandidate && bridge && bridge.getBrightness) {
      brightStart = bridge.getBrightness();
      state.brightness = brightStart;
    }
  }, true);

  readingTouch('touchmove', e => {
    if (gesture && (gesture.kind === 'two' || gesture.kind === 'cancel')) {
      if (e.cancelable) e.preventDefault();
      if (gesture.kind === 'two') moveTwoTouch(gesture, e.touches);
      return;
    }
    if (e.touches.length !== 1 || selActiveBeforeTap || state.hudOpen || nativeCurlActive) return;
    const sel = window.getSelection();
    if (sel && !sel.isCollapsed) return;
    const t = e.touches[0];
    const dx = t.clientX - touchStartX;
    const dy = t.clientY - touchStartY;

    if (!gesture && !dragAxis && (e.cancelable || state.settings.pageMode !== 'scroll' || e.currentTarget !== $('viewport'))) {
      gesture = directionalGesture(e, dx, dy);
    }
    if (gesture) {
      suppressGestureClick = true;
      if (e.cancelable) e.preventDefault();
      if (gesture.kind === 'bookmark') moveRibbon(gesture, dy);
      else moveSeek(gesture, t.clientX, dy);
      return;
    }
    if (e.currentTarget !== $('viewport')) return;
    if (!dragAxis) {
      if (brightCandidate && Math.abs(dy) > 14 && Math.abs(dy) > Math.abs(dx) * 1.8) {
        dragAxis = 'bright';
        draggingBright = true;
      } else if (state.settings.pageMode !== 'scroll' && Math.abs(dx) > 10 && Math.abs(dx) > Math.abs(dy) * 1.2) {
        dragAxis = 'page';
        pageDragging = true;
        clearSyncAnchorHighlights();
      } else if (Math.abs(dy) > 14 && Math.abs(dy) > Math.abs(dx) * 1.2) {
        dragAxis = 'scroll';
      }
    }

    if (draggingBright && bridge && bridge.setBrightness) {
      e.preventDefault();
      const next = Math.max(0.02, Math.min(1, brightStart - dy / 320));
      state.brightness = next;
      bridge.setBrightness(next);
      syncSlidersToState();
      const hud = $('brightHud');
      hud.textContent = `亮度 ${Math.round(next * 100)}%`;
      hud.classList.add('is-open');
      hud.setAttribute('aria-hidden', 'false');
      clearTimeout(brightTimer);
      brightTimer = setTimeout(() => {
        hud.classList.remove('is-open');
        hud.setAttribute('aria-hidden', 'true');
      }, 900);
      return;
    }

    if (pageDragging && state.settings.pageMode !== 'scroll') {
      e.preventDefault();
      lastDragDx = dx;
      const vpW = $('viewport').clientWidth || window.innerWidth || 390;
      const dir = dx < 0 ? 1 : -1;
      const atEdge = (dir < 0 && state.pageIndex === 0 && state.chapterIndex === 0)
        || (dir > 0 && state.pageIndex >= state.totalPages - 1 && state.chapterIndex + 1 >= state.chapters.length);
      if (!animateTurns()) return;
      const dampedDx = atEdge ? dx * 0.25 : dx;

      if (!state.spread && state.settings.pageMode === 'curl') {
        if (canUseNativeCurl() && canTurnDirection(dir)) {
          startNativeCurl(dir, touchStartX, touchStartY, t.clientX, t.clientY, true);
          pageDragging = false;
          dragAxis = '';
        }
        return;
      } else {
        const stage = $('stage');
        if (stage) {
          stage.style.transition = 'none';
          stage.style.transform = `translateX(${-state.pageIndex * state.pageStep + dampedDx}px)`;
        }
      }
    }
  }, false);

  readingTouch('touchcancel', () => {
    clearGesture();
    if (pageDragging && !nativeCurlActive) setStageX(-state.pageIndex * state.pageStep, true);
    pageDragging = draggingBright = brightCandidate = false;
    dragAxis = '';
  }, true);

  readingTouch('touchend', e => {
    if (gesture) return finishGesture(e);
    if (suppressGestureClick || e.currentTarget !== $('viewport') || nativeCurlActive) return;
    if (state.hudOpen || e.changedTouches.length !== 1) return;
    const sel = window.getSelection();
    if (selActiveBeforeTap) {
      dismissActiveSelection(true);
      return;
    }
    if (sel && !sel.isCollapsed) {
      scheduleSelectionBarShow(160);
      return;
    }
    if (draggingBright) {
      draggingBright = false;
      brightCandidate = false;
      dragAxis = '';
      return;
    }
    const t = e.changedTouches[0];
    const dx = t.clientX - touchStartX;
    const dt = Date.now() - touchTime;
    const vpW = $('viewport').clientWidth || window.innerWidth || 390;
    const threshold = Math.min(84, vpW * 0.22);
    const velocity = Math.abs(dx) / Math.max(1, dt);
    const commit = Math.abs(dx) > threshold || (Math.abs(dx) > 28 && velocity > 0.45);

    if (pageDragging && state.settings.pageMode !== 'scroll') {
      pageDragging = false;
      dragAxis = '';
      const dir = dx < 0 ? 1 : -1;
      if (!state.spread && state.settings.pageMode === 'curl') {
        if (commit) turnPage(dir, touchStartX, touchStartY);
        return;
      }
      if (commit && canTurnDirection(dir)) {
        turnPage(dir, touchStartX, touchStartY);
      } else {
        setStageX(-state.pageIndex * state.pageStep, true);
      }
      return;
    }

    const dy = t.clientY - touchStartY;
    if (state.settings.pageMode !== 'scroll' && Math.abs(dx) > 42 && Math.abs(dx) > Math.abs(dy) * 1.4 && dt < 500) {
      turnPage(dx < 0 ? 1 : -1, touchStartX, touchStartY);
    }
  }, false);

  function tapTurnDirection(x) {
    if (x < window.innerWidth * 0.3) return state.settings.tapLeftNext ? 1 : -1;
    return x > window.innerWidth * 0.7 ? 1 : 0;
  }

  $('viewport').addEventListener('click', (e) => {
    if (suppressGestureClick || e.target.closest('#scrollNav')) return;
    if (nativeCurlActive) {
      // The preview DOM can contain links or annotations from another page.
      // Only use the tap zone, never activate the obscured content.
      if (state.hudOpen || state.pendingSel || selActiveBeforeTap || hasActiveSelection()) return;
      const dir = tapTurnDirection(e.clientX);
      if (dir) turnPage(dir, e.clientX, e.clientY);
      return;
    }
    touchActivity();
    if (selActiveBeforeTap || state.pendingSel || (selDismissedAt && Date.now() - selDismissedAt < 350)) {
      selActiveBeforeTap = false;
      dismissActiveSelection(false);
      return;
    }
    const sel = window.getSelection();
    if (sel && !sel.isCollapsed) return;
    const link = e.target.closest('a[href]');
    if (link && $('content').contains(link)) {
      e.preventDefault();
      e.stopPropagation();
      if (handleContentLinkClick(link)) return;
    }
    const mark = e.target.closest('mark.rb-hl');
    if (mark) {
      const ann = state.annotations.find(a => a.id === mark.dataset.annId);
      if (ann) {
        state.editingAnnId = ann.id;
        state.draftNoteTarget = null;
        $('noteModalTitle').textContent = ann.note ? '编辑想法' : '添加想法';
        $('noteQuotePreview').textContent = ann.quote || '';
        $('noteTextarea').value = ann.note || '';
        $('noteDeleteBtn').hidden = false;
        openSheet('noteModal');
        return;
      }
    }
    if (state.hudOpen) {
      setHud(false);
      return;
    }
    if (state.settings.pageMode !== 'scroll') {
      const dir = tapTurnDirection(e.clientX);
      if (dir) { turnPage(dir, e.clientX, e.clientY); return; }
    }
    setHud(true);
  });

  $('viewport').addEventListener('scroll', () => {
    touchActivity();
    if (state.settings.pageMode === 'scroll') {
      if (Date.now() >= ignoreScrollUntilMs) {
        clearSyncAnchorHighlights();
        initialRestoreAnchor = null;
        state.progressTouched = true;
        scheduleSaveProgress();
      }
      if (!scrollFrame) scrollFrame = requestAnimationFrame(() => {
        scrollFrame = 0;
        // During an unfinished scroll keep a cheap text anchor. Defer UTF-8
        // conversion and uniqueness checks until rotation or the normal save.
        if (!initialRestoreAnchor && !readingPosition && saveTimer && state.settings.pageMode === 'scroll') {
          const { charOffset, context } = visibleSnippetAt(0, 0);
          scrollCandidate = { charOffset, context, finished: atBookEnd() };
        }
        updateStatusStrip();
      });
    }
  }, { passive: true });

  document.addEventListener('selectionchange', () => {
    clearTimeout(selCheckTimer);
    const key = getContentSelectionKey();
    if (!key) {
      lastSelKey = '';
      syncSelectionActive(false);
      hideSelectionBar();
      state.pendingSel = null;
      return;
    }
    syncSelectionActive(true);
    if (key !== lastSelKey) {
      lastSelKey = key;
      hideSelectionBar();
    }
    scheduleSelectionBarShow(450);
  });

  // Top & Dock controls
  const statusRightBtn = $('statusRight');
  if (statusRightBtn) {
    statusRightBtn.addEventListener('click', (e) => {
      if (suppressGestureClick && e.detail) return;
      e.stopPropagation();
      touchActivity();
      state.statusMode = state.statusMode === 'chapter' ? 'book' : 'chapter';
      try { localStorage.setItem('rb_status_mode', state.statusMode); } catch (_) {}
      updateStatusStrip();
    });
  }

  function currentProgressSnapshot() {
    return readingPosition || measureProgress();
  }

  function measureProgress() {
    const pos = computeCurrentPosition();
    const finished = atBookEnd();
    return {
      chapter: currentChapterKey(),
      chapterIndex: state.chapterIndex,
      offset: pos.offset || 0,
      context: pos.context || '',
      finished
    };
  }

  function computeWeightedPercentForProgress(p) {
    if (!p) return 0;
    if (p.finished) return 100;
    const totalCh = Math.max(1, state.chapters.length);
    const chapIdx = Math.max(0, Math.min(totalCh - 1, Number(p.chapterIndex || 0)));
    const curW = chapterWeight(state.chapters[chapIdx]);
    let hasAllWeights = curW > 0;
    let totalWeight = 0;
    let beforeWeight = 0;
    if (hasAllWeights) {
      for (let i = 0; i < state.chapters.length; i++) {
        const w = chapterWeight(state.chapters[i]);
        if (w <= 0) { hasAllWeights = false; break; }
        totalWeight += w;
        if (i < chapIdx) beforeWeight += w;
      }
    }
    if (hasAllWeights && totalWeight > 0) {
      const ratio = Math.max(0, Math.min(1, Number(p.offset || 0) / curW));
      return Math.max(0, Math.min(100, Math.round(((beforeWeight + curW * ratio) / totalWeight) * 100)));
    }
    return Math.max(0, Math.min(100, Math.round((chapIdx / totalCh) * 100)));
  }

  function missingTxtPart(index) {
    return state.txtParts && index >= state.chapters.length;
  }

  function formatProgressSummary(p) {
    if (!p) return '未知位置';
    const chapIdx = Number(p.chapterIndex || 0);
    if (missingTxtPart(chapIdx)) return `第 ${chapIdx + 1} 章 · 超出当前 TXT 分段范围`;
    if (state.txtParts) return `第 ${chapIdx + 1}/${state.chapters.length} 部分 · ${computeWeightedPercentForProgress(p)}%`;
    const ch = state.chapters[chapIdx];
    const title = (ch && ch.title) ? ch.title : `第 ${chapIdx + 1} 章`;
    const total = state.chapters.length || 1;
    const pct = computeWeightedPercentForProgress(p);
    return `${title} · 第 ${chapIdx + 1}/${total} 章 · ${pct}%`;
  }

  function detectLargeBackwardJump(cur, ref) {
    if (!cur || !ref) return false;
    if (missingTxtPart(ref.chapterIndex)) return true;
    const curIdx = Number(cur.chapterIndex || 0);
    const refIdx = Number(ref.chapterIndex || 0);
    if (refIdx < curIdx) return false;
    if (refIdx - curIdx >= 2) return true;
    const curOff = Number(cur.offset || 0);
    const refOff = Number(ref.offset || 0);
    if (refIdx - curIdx === 1) {
      const prevLen = chapterWeight(state.chapters[curIdx]) || 0;
      const rollback = (prevLen > 0 ? Math.max(0, prevLen - curOff) : 3000) + refOff;
      return rollback >= 3000;
    }
    return (refOff - curOff) >= 9000;
  }

  function openBackJumpModal(mode, cur, ref) {
    state.pendingBackJumpAction = { mode, cur, ref };
    const descEl = $('backJumpDesc');
    const curMetaEl = $('backJumpCurMeta');
    const refMetaEl = $('backJumpRefMeta');
    const localOnlyEl = $('backJumpLocalOnlyMeta');
    const restoreTitleEl = $('backJumpRestoreTitle');
    if (descEl) {
      descEl.textContent = mode === 'exit'
        ? '你当前位置明显早于上次已同步进度，退出前是否用它覆盖双端？'
        : '你当前位置明显早于上次已同步进度，是否确认将双端都同步回这里？';
    }
    if (curMetaEl) curMetaEl.textContent = formatProgressSummary(cur);
    if (refMetaEl) refMetaEl.textContent = formatProgressSummary(ref);
    $('backJumpRestoreBtn').disabled = missingTxtPart(ref.chapterIndex);
    if (localOnlyEl) localOnlyEl.textContent = mode === 'exit' ? '保留当前浏览位置并退出，暂不覆盖 Kindle' : '取消本次同步，仅保留本地位置';
    if (restoreTitleEl) restoreTitleEl.textContent = '回到上次位置';
    if (state.hudOpen) setHud(false);
    openSheet('backJumpModal');
  }

  function executeCloseReader(skipSync) {
    flushProgressNow();
    if (bridge && bridge.recordReadingSeconds && state.activeSeconds > 0) {
      bridge.recordReadingSeconds(state.activeSeconds);
      state.activeSeconds = 0;
    }
    if (bridge && bridge.closeReaderWithOptions) {
      bridge.closeReaderWithOptions(!!skipSync);
    } else if (bridge && bridge.closeReader) {
      bridge.closeReader();
    }
  }

  function executeSyncNow() {
    flushProgressNow();
    if (state.hudOpen) setHud(false);
    if (bridge && bridge.recordReadingSeconds && state.activeSeconds > 0) {
      bridge.recordReadingSeconds(state.activeSeconds);
      state.bookReadingSec += state.activeSeconds;
      state.phoneReadingSec += state.activeSeconds;
      state.activeSeconds = 0;
    }
    if (bridge && bridge.syncNow) {
      setSyncStatus('syncing');
      showToast('正在同步…');
      bridge.syncNow('');
    }
  }

  $('backBtn').onclick = () => {
    const cur = currentProgressSnapshot();
    if ((state.online || state.dual) && state.progressTouched && detectLargeBackwardJump(cur, state.syncedAnchor)) {
      openBackJumpModal('exit', cur, state.syncedAnchor);
      return;
    }
    executeCloseReader(false);
  };

  function triggerSyncNow() {
    const cur = currentProgressSnapshot();
    if ((state.online || state.dual) && detectLargeBackwardJump(cur, state.syncedAnchor)) {
      openBackJumpModal('sync', cur, state.syncedAnchor);
      return;
    }
    executeSyncNow();
  }
  const isBookmark = a => !a.deleted && a.kind === 'bookmark';

  // The native stream has paragraph separators and may include a title hidden
  // by the WebView. Match non-space characters even in repeated paragraphs.
  function bookmarkStream() {
    if (bookmarkSource) return bookmarkSource;
    const chapter = chapterCache.get(state.chapterIndex);
    const text = (chapter && bridge.bookmarkText?.(chapter.html, !!chapter.isEpub)) || state.plainText;
    const base = text.replace(/\s/g, '').indexOf(state.normText);
    bookmarkSource = { text, base };
    return bookmarkSource;
  }

  function bookmarkOffset(a) {
    if (!a.start) return 0;
    const { text, base } = bookmarkStream();
    const pos = utf8ByteOffsetToCharIndex(text, a.start);
    if (base >= 0) {
      const n = text.slice(0, pos).replace(/\s/g, '').length - base;
      return n < 0 ? 0 : state.normToPlain[n] ?? Math.max(0, state.plainText.length - 1);
    }
    const needle = (a.quote || a.after || text.slice(pos, pos + 20)).replace(/\s/g, '');
    const match = findClosestNormPlainIndex(needle, pos);
    return match >= 0 ? match : Math.min(pos, Math.max(0, state.plainText.length - 1));
  }

  function pointAnchor(chapter, text, pos) {
    let end = pos;
    while (end < text.length) {
      const next = end + (text.codePointAt(end) > 65535 ? 2 : 1);
      if (utf8ByteLen(text.slice(pos, next), next - pos) > 96) break;
      end = next;
    }
    const quote = text.slice(pos, end);
    if (!quote) return null;
    return { chapter, start: utf8ByteLen(text, pos), quote,
      before: text.slice(Math.max(0, pos - 48), pos).replace(/^[\uDC00-\uDFFF]/, ''),
      after: text.slice(end, end + 48).replace(/[\uD800-\uDBFF]$/, ''),
      uniqueQuote: text.indexOf(quote) === text.lastIndexOf(quote) };
  }

  function newBookmark() {
    const chapter = state.chapterIndex;
    const scroll = state.settings.pageMode === 'scroll';
    if (scroll ? !$('viewport').scrollTop : !state.pageIndex) {
      return pointAnchor(chapter, bookmarkStream().text, 0);
    }
    const { charOffset, context } = visibleSnippetAt(state.pageIndex, 0);
    if (!context || !charOffset) return null;
    const { text, base } = bookmarkStream();
    let pos = 0;
    if (base >= 0) {
      let remaining = base + state.plainText.slice(0, charOffset).replace(/\s/g, '').length;
      while (pos < text.length) {
        if (!/\s/.test(text[pos]) && remaining-- === 0) break;
        pos++;
      }
    } else {
      pos = findClosestIndex(text, context, charOffset);
      if (pos < 0) pos = charOffset;
    }
    return pointAnchor(chapter, text, pos);
  }

  function pageBookmarks(page = state.pageIndex) {
    const scroll = state.settings.pageMode === 'scroll';
    const vp = $('viewport');
    if (bookmarkLayout !== curlLayout || bookmarkList !== state.annotations) {
      bookmarkLayout = curlLayout;
      bookmarkList = state.annotations;
      bookmarkPoints = [];
      for (const a of state.annotations) {
        if (!isBookmark(a) || resolveAnnotationChapterIndex(a) !== state.chapterIndex) continue;
        let at = 0, bottom = 0;
        if (a.start) {
          const i = bookmarkOffset(a);
          const group = tocGroups?.[state.chapterIndex];
          if (group?.length > 1 || (txtToc && group?.[0]?.paragraph)) {
            let number = Math.max(0, group[0].number - 1);
            for (const row of group) {
              if (row.start > i) break;
              number = row.number;
            }
            bookmarkTocRows.set(a, number);
          }
          const range = resolveRangeFromOffsets(i, i + 1);
          const rect = range && firstNonZeroRect(range.getClientRects());
          if (!rect) continue;
          if (scroll) {
            at = rect.top - vp.getBoundingClientRect().top + vp.scrollTop;
            bottom = at + rect.height;
          } else {
            at = Math.floor(Math.max(0, rect.left - $('stage').getBoundingClientRect().left + 4) / state.pageStep);
          }
        }
        bookmarkPoints.push({ a, at, bottom });
      }
    }
    if (!scroll) return bookmarkPoints.filter(point => point.at === page);
    const top = vp.scrollTop;
    return bookmarkPoints.filter(({ at, bottom }) => bottom >= top && at < top + vp.clientHeight);
  }

  function renderBookmark(previewToggle = false, page = state.pageIndex) {
    const marked = pageBookmarks(page).length > 0;
    $('pageBookmark').hidden = previewToggle ? marked : !marked;
  }

  function writeBookmarks(changes) {
    try {
      const updated = JSON.parse(bridge.updateBookmarks(JSON.stringify(changes)));
      if (!Array.isArray(updated)) return false;
      state.annotations = updated;
      curlLayout++;
      markSyncPendingIfOnline();
      return true;
    } catch (_) { return false; }
  }

  function migrateBookmarks(init) {
    const key = 'rb_marks:' + JSON.stringify([init.deviceId || '', init.bookId]);
    try {
      const old = JSON.parse(localStorage.getItem(key));
      if (!Array.isArray(old)) return;
      const chapters = [...new Set(old)].filter(i => Number.isInteger(i) && state.chapters[i]);
      if (chapters.length && writeBookmarks(chapters.map(chapter => ({ chapter, start: 0 })))) {
        localStorage.removeItem(key);
      }
    } catch (_) { /* Leave the chapter list intact for a later retry. */ }
  }

  function toggleBookmark() {
    const points = pageBookmarks();
    if (points.length) {
      writeBookmarks(points.map(({ a }) => ({ chapter: state.chapterIndex, start: a.start, remove: a.id })));
    } else {
      const point = newBookmark();
      if (point) writeBookmarks([point]);
    }
    renderBookmark();
  }
  $('quickSyncBtn').onclick = triggerSyncNow;
  const progModeBtn = $('progModeBtn');
  if (progModeBtn) {
    progModeBtn.onclick = () => {
      if (state.settings.pageMode === 'scroll') {
        showToast('上下滚动模式下仅支持按章调节', 'warn');
        return;
      }
      state.progSliderMode = state.progSliderMode === 'page' ? 'chapter' : 'page';
      syncSlidersToState();
    };
  }
  const quickSearchBtn = $('quickSearchBtn');
  if (quickSearchBtn) {
    quickSearchBtn.onclick = () => openDrawer('toc', true);
  }

  $('statNotesBtn').onclick = () => openDrawer('ann');
  $('dockTocBtn').onclick = () => openDrawer('toc');
  // Android can drop the compatibility click after a slight finger movement.
  // Recognize a single tap on release and keep click for keyboard and mouse.
  const backgroundRow = $('openBackground');
  const rowSlop = 12;
  let rowTouch = null;
  backgroundRow.onclick = () => {
    if (state.hudOpen && state.hudPanelOpen === 'appearance') openHudPanel('background');
  };
  const withinRowTap = t => rowTouch && t && t.identifier === rowTouch.identifier
    && Math.hypot(t.clientX - rowTouch.clientX, t.clientY - rowTouch.clientY) < rowSlop;
  backgroundRow.addEventListener('touchstart', e => {
    rowTouch = e.touches.length === 1 ? e.touches[0] : null;
  }, { passive: true });
  backgroundRow.addEventListener('touchmove', e => {
    if (e.touches.length !== 1 || !withinRowTap(e.touches[0])) rowTouch = null;
  }, { passive: true });
  backgroundRow.addEventListener('touchcancel', () => { rowTouch = null; }, { passive: true });
  backgroundRow.addEventListener('touchend', e => {
    const tap = !e.touches.length && withinRowTap(e.changedTouches[0]);
    rowTouch = null;
    if (!tap) return;
    if (e.cancelable) e.preventDefault();
    backgroundRow.click();
  }, { passive: false });
  $('backgroundDone').onclick = $('backgroundBack').onclick = () => openHudPanel('appearance');
  const background = window.installReaderBackground({
    state, bridge, savePreferences, showToast,
    invalidateSnapshot: () => { curlLayout++; }
  });
  document.querySelectorAll('.rb-dock-btn[data-panel]').forEach(btn => {
    btn.onclick = () => {
      const p = btn.dataset.panel;
      openHudPanel(state.hudPanelOpen === p ? null : p);
    };
  });
  $('hudPrevBtn').onclick = () => {
    if (state.progSliderMode === 'page' && state.settings.pageMode !== 'scroll') {
      turnPage(-1);
      syncSlidersToState();
    } else openTocRow(tocIndex - 1, false);
  };
  $('hudNextBtn').onclick = () => {
    if (state.progSliderMode === 'page' && state.settings.pageMode !== 'scroll') {
      turnPage(1);
      syncSlidersToState();
    } else openTocRow(tocIndex + 1, false);
  };
  $('prevChapBtn').onclick = () => openTocRow(tocIndex - 1, false);
  $('nextChapBtn').onclick = () => openTocRow(tocIndex + 1, false);
  $('jumpBackBtn').onclick = () => {
    if (!state.lastJumpFrom) return;
    const target = state.lastJumpFrom;
    state.lastJumpFrom = null;
    state.progressTouched = true;
    openChapter(target.chapterIndex, target.progress);
    setHud(false);
  };

  // Reading controls
  let lastDragChapIdx = -1;
  bindSlider('chapTrack', {
    onInput: (ratio) => {
      if (state.progSliderMode === 'page' && state.settings.pageMode !== 'scroll') {
        const total = Math.max(1, state.totalPages);
        const pIdx = Math.round(ratio * (total - 1));
        if (lastDragChapIdx !== pIdx) {
          lastDragChapIdx = pIdx;
          triggerHapticTick();
        }
        setSliderVisual('chapTrack', 'chapFill', 'chapThumb', ratio, `${pIdx + 1}`);
        $('progPreview').textContent = `本章第 ${pIdx + 1} / ${total} 页`;
        $('progressPosition').textContent = (pIdx + 1) + ' / ' + total + ' 页';
        return;
      }
      const total = Math.max(1, toc.length);
      const idx = Math.round(ratio * (total - 1));
      if (lastDragChapIdx !== idx) {
        lastDragChapIdx = idx;
        triggerHapticTick();
      }
      setSliderVisual('chapTrack', 'chapFill', 'chapThumb', ratio, '');
      const ch = toc[idx];
      $('progPreview').textContent = (ch && ch.title) ? ch.title : `第 ${idx + 1} 章`;
      $('progressPosition').textContent = (idx + 1) + ' / ' + total + ' 章';
    },
    onCommit: (ratio) => {
      lastDragChapIdx = -1;
      syncSlidersToState();
      if (state.progSliderMode === 'page' && state.settings.pageMode !== 'scroll') {
        const total = Math.max(1, state.totalPages);
        const pIdx = Math.round(ratio * (total - 1));
        jumpToChapterPage(pIdx);
        return;
      }
      openTocRow(Math.round(ratio * Math.max(0, toc.length - 1)));
    }
  });

  let lastBrightBucket = -1;
  function setBrightness(value) {
    const next = Math.max(0.02, Math.min(1, value));
    const bucket = Math.round(next * 20);
    if (lastBrightBucket !== bucket) triggerHapticTick();
    lastBrightBucket = bucket;
    state.brightness = next;
    if (bridge && bridge.setBrightness) bridge.setBrightness(next);
    syncSlidersToState();
  }
  bindSlider('brightTrack', {
    onInput: ratio => setBrightness(0.02 + ratio * 0.98),
    onStep: delta => setBrightness(state.brightness + delta * 0.05),
    onCommit: () => { lastBrightBucket = -1; }
  });

  function bindTypeSlider(prefix, key, min, max, step) {
    function setValue(value) {
      const next = Math.max(min, Math.min(max, Number(value.toFixed(2))));
      if (next === state.settings[key]) return;
      state.settings[key] = next;
      triggerHapticTick();
      applySettingsToDom();
    }
    bindSlider(prefix + 'Track', {
      onInput: ratio => setValue(min + Math.round(ratio * (max - min) / step) * step),
      onStep: delta => { setValue(state.settings[key] + delta * step); savePreferences(); },
      onCommit: savePreferences
    });
  }
  bindTypeSlider('font', 'fontSize', 13, 30, 1);
  bindTypeSlider('mg', 'marginH', 12, 44, 1);
  bindTypeSlider('mgTop', 'marginTop', 0, maxVerticalMargin, 1);
  bindTypeSlider('mgBottom', 'marginBottom', 0, maxVerticalMargin, 1);
  bindTypeSlider('lh', 'lineHeight', 1.4, 2.4, 0.05);

  bindTypeSlider('weight', 'fontWeight', 300, 700, 50);

  document.querySelectorAll('[data-preset]').forEach(btn => {
    btn.onclick = () => {
      const s = state.settings;
      const index = Number(btn.dataset.preset);
      const oldFont = s.fontFamily;
      if (index < presets.length) {
        s.activeType = -1;
        [s.fontSize, s.lineHeight, s.marginH, s.marginTop] = presets[index];
        s.marginBottom = s.marginTop;
      } else {
        s.activeType = index - presets.length;
        const saved = s.customTypes[s.activeType];
        if (saved) Object.assign(s, typographyOf(saved));
        else showToast('已复制当前排版，调整将自动保存到自定 ' + (s.activeType + 1));
      }
      persistSettings();
      if (s.fontFamily !== oldFont) relayoutAfterFontChange(s.fontFamily);
    };
  });
  $('resetType').onclick = () => {
    state.settings.activeType = -1;
    Object.assign(state.settings, typographyOf(defaultSettings));
    persistSettings();
  };
  $('resetReader').onclick = () => {
    state.settings = { ...defaultSettings, customTypes: state.settings.customTypes };
    background.reset();
    persistSettings();
    closeSheet('moreSheet');
    showToast('已恢复默认阅读设置');
  };
  function selectTheme(theme) {
    if (state.systemDark && state.settings.followSystemDark && !isNight(theme)) {
      state.settings.followSystemDark = false;
      showToast('已关闭深色模式跟随系统');
    }
    state.settings.theme = theme;
    persistSettings();
  }
  function toggleNightMode() {
    selectTheme(isNight(document.documentElement.dataset.theme) ? state.lastDayTheme : 'dark');
  }
  $('toggleNight').onclick = toggleNightMode;
  document.querySelectorAll('#themeSwatches .rb-theme-card').forEach(btn => {
    btn.onclick = () => selectTheme(btn.dataset.themeVal);
  });
  document.querySelectorAll('#paperSwatches .rb-paper-chip').forEach(btn => {
    btn.onclick = () => { state.settings.paperStyle = btn.dataset.paperVal; persistSettings(); };
  });

  $('spacingToggleBtn').onclick = () => {
    state.settings.paragraphSpacing = !state.settings.paragraphSpacing;
    persistSettings();
  };
  $('indentToggleBtn').onclick = () => {
    state.settings.firstLineIndent = !state.settings.firstLineIndent;
    persistSettings();
  };
  $('openFontSheetBtn').onclick = () => {
    renderFontList();
    openSheet('fontSheet');
    if (bridge && bridge.listKindleFonts) bridge.listKindleFonts();
  };
  $('openMoreSheetBtn').onclick = () => {
    const undo = $('undoSyncPosition');
    undo.hidden = true;
    const raw = bridge?.positionBeforeSync?.();
    if (raw) {
      const previous = JSON.parse(raw);
      const chapter = state.chapters[previous.chapterIndex];
      if (chapter) {
        $('undoSyncChapter').textContent = chapter.title || ('第 ' + (previous.chapterIndex + 1) + ' 章');
        undo.hidden = false;
        undo.onclick = () => {
          if (state.syncStatus === 'syncing' || raw !== bridge.positionBeforeSync()) {
            showToast('进度正在更新，请重新打开设置', 'warn');
            return;
          }
          if (!openChapter(previous.chapterIndex, previous, false, 0, { flashAnchor: true, fromSync: true })) return;
          if (!savePosition(previous)) return;
          state.progressTouched = false;
          markSyncPendingIfOnline();
          $('settingsDone').click();
          showToast('已找回同步前的位置', 'ok');
        };
      }
    }
    openSheet('moreSheet');
    $('readingOptions').querySelector('.rb-options').scrollTop = 0;
  };
  document.querySelectorAll('#pageModeSeg button').forEach(btn => {
    btn.onclick = () => {
      state.settings.pageMode = btn.dataset.mode;
      persistSettings();
    };
  });
  $('openMotion').onclick = () => showOptionsPage(true);
  $('motionBack').onclick = () => showOptionsPage(false);
  $('settingsDone').onclick = $('motionDone').onclick = () => {
    setHud(false);
    closeSheet('moreSheet');
  };
  document.querySelectorAll('[data-choice]').forEach(btn => {
    btn.onclick = () => {
      const key = btn.parentElement.id;
      const value = btn.dataset.choice;
      const s = state.settings;
      if (key === 'footerPreset') {
        [s.showTopStatus, s.showClock, s.showProgress] = footerPresets[value];
        s.showLine = false;
      } else {
        s[key] = value;
      }
      persistSettings();
    };
  });
  const switchSettings = {
    pullBookmark: 'pullBookmark', pinchFont: 'pinchFont', swipeProgress: 'swipeProgress', twoTapNight: 'twoTapNight',
    volTurn: 'volumeTurn', keepScreen: 'keepScreenOn', tapLeftNext: 'tapLeftNext',
    showTopStatus: 'showTopStatus', showClock: 'showClock', showProgress: 'showProgress',
    showLine: 'showLine', followSysDark: 'followSystemDark', motion: 'motion', haptic: 'haptic'
  };
  for (const [id, key] of Object.entries(switchSettings)) {
    $(id + 'Switch').onclick = () => {
      state.settings[key] = !state.settings[key];
      triggerHapticTick();
      persistSettings();
    };
  }
  $('bionicSwitch').onclick = toggleBionicInPlace;

  // Drawer & Modal controls
  $('tabTocBtn').onclick = () => openDrawer('toc', false);
  $('tabBookmarks').onclick = () => openDrawer('bookmark', false);
  $('tabAnnBtn').onclick = () => openDrawer('ann', false);
  const tocSortBtn = $('tocSortBtn');
  if (tocSortBtn) {
    tocSortBtn.onclick = () => {
      state.tocReversed = !state.tocReversed;
      renderDrawerList();
    };
  }
  const drawerSearchInput = $('drawerSearchInput');
  if (drawerSearchInput) {
    drawerSearchInput.addEventListener('input', () => {
      const q = drawerSearchInput.value.trim();
      state.searchQuery = q;
      clearTimeout(searchTimer);
      if (state.searchLoading && bridge && bridge.searchBook) bridge.searchBook('');
      if (!q || state.drawerTab !== 'toc') {
        state.searchResults = [];
        state.searchLoading = false;
        renderDrawerList();
        return;
      }
      state.searchLoading = true;
      renderDrawerList();
      searchTimer = setTimeout(() => {
        if (bridge && bridge.searchBook) {
          bridge.searchBook(q);
        }
      }, 220);
    });
  }
  const drawerSearchClear = $('drawerSearchClear');
  if (drawerSearchClear) {
    drawerSearchClear.onclick = () => {
      clearTimeout(searchTimer);
      if (state.searchLoading && bridge && bridge.searchBook) bridge.searchBook('');
      state.searchQuery = '';
      state.searchResults = [];
      state.searchLoading = false;
      if (drawerSearchInput) drawerSearchInput.value = '';
      renderDrawerList();
    };
  }

  // Latch direction once. A gesture that starts in a scrolled list always
  // belongs to the list, including when that gesture reaches its top.
  function bindPanelDrag(panel, close) {
    const drawer = panel.classList.contains('rb-drawer');
    let start = null;
    let dragging = false;
    let offset = 0;
    let frame = 0;
    function paint() {
      frame = 0;
      panel.style.transform = 'translate3d(0,' + offset + 'px,0)';
    }
    function finish(cancelled) {
      start = null;
      if (!dragging) return;
      dragging = false;
      cancelAnimationFrame(frame);
      frame = 0;
      const dismiss = !cancelled && offset >= 68;
      // Remove the inline override and set the destination in one style update.
      // The transition starts at the last painted offset, without snapping back.
      panel.classList.remove('is-dragging');
      panel.style.removeProperty('transform');
      if (dismiss) close();
      offset = 0;
    }
    panel.addEventListener('touchstart', e => {
      finish(true);
      if (e.touches.length !== 1 || e.target.closest('input, textarea, select, [contenteditable], .rb-cap-slider')) return;
      const handle = e.target.closest('.rb-sheet-grabber, .rb-sheet-head, .rb-drawer-head, .rb-dock-bar, .rb-panel-title');
      if (!handle) {
        // Only the drawer header and grabber can dismiss it, even when the list fits on screen.
        if (drawer) return;
        for (let node = e.target; node && node !== panel.parentElement; node = node.parentElement) {
          if (node.scrollTop > 0) return;
        }
      }
      const touch = e.touches[0];
      start = { x: touch.clientX, y: touch.clientY };
    }, { passive: true });
    panel.addEventListener('touchmove', e => {
      if (!start) return;
      if (e.touches.length !== 1) return finish(true);
      const dx = e.touches[0].clientX - start.x;
      const dy = e.touches[0].clientY - start.y;
      if (!dragging) {
        if (e.target.closest('#openBackground') && Math.hypot(dx, dy) < rowSlop) return;
        if (Math.max(Math.abs(dx), Math.abs(dy)) < 6) return;
        // Drawer handles have touch-action: none. After a fling Chromium can
        // still mark their first move non-cancelable.
        if (dy <= Math.abs(dx) || (!drawer && !e.cancelable)) {
          start = null;
          return;
        }
        dragging = true;
        panel.classList.add('is-dragging');
      }
      if (e.cancelable) e.preventDefault();
      offset = Math.max(0, dy);
      if (!frame) frame = requestAnimationFrame(paint);
    }, { passive: false });
    panel.addEventListener('touchend', () => finish(false), { passive: true });
    panel.addEventListener('touchcancel', () => finish(true), { passive: true });
  }
  bindPanelDrag($('bottomHud'), () => setHud(false));
  document.querySelectorAll('.rb-sheet-backdrop').forEach(bd => {
    const panel = bd.querySelector('.rb-sheet');
    if (panel) bindPanelDrag(panel, () => closeSheet(bd.id));
  });
  document.querySelectorAll('[data-close]').forEach(btn => {
    btn.onclick = () => closeSheet(btn.dataset.close);
  });
  document.querySelectorAll('.rb-sheet-backdrop').forEach(bd => {
    bd.addEventListener('click', (e) => {
      if (e.target === bd) closeSheet(bd.id);
    });
  });

  $('selHighlightBtn').onclick = () => saveSelectedAnnotation('highlight', '', '');
  $('selNoteBtn').onclick = () => {
    if (!state.pendingSel) return;
    state.editingAnnId = null;
    state.draftNoteTarget = {
      chapter: currentChapterKey(),
      quote: state.pendingSel.quote,
      start: state.pendingSel.start,
      end: state.pendingSel.end
    };
    $('noteModalTitle').textContent = '写想法';
    $('noteQuotePreview').textContent = state.pendingSel.quote;
    $('noteTextarea').value = '';
    $('noteDeleteBtn').hidden = true;
    openSheet('noteModal');
    setTimeout(() => $('noteTextarea')?.focus(), 80);
  };
  async function copyReaderText(text, message) {
    try {
      if (bridge && bridge.copyText && bridge.copyText(text)) return showToast(message, 'ok');
      await navigator.clipboard.writeText(text);
      showToast(message, 'ok');
    } catch (_) {
      showToast('复制失败，请重试', 'err');
    }
  }

  $('selCopyBtn').onclick = () => {
    if (state.pendingSel && state.pendingSel.quote) {
      const text = state.pendingSel.quote;
      copyReaderText(text, '已复制');
    }
    state.pendingSel = null;
    window.getSelection()?.removeAllRanges();
    hideSelectionBar();
  };

  function escapeTextHtml(s) {
    return String(s || '').replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');
  }

  function renderAiMarkdownSafe(raw) {
    const src = String(raw || '').replace(/\r\n/g, '\n');
    const blocks = src.split(/\n{2,}/);
    const fmtInline = (t) => escapeTextHtml(t)
      .replace(/`([^`\n]+)`/g, '<code>$1</code>')
      .replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>');
    return blocks.map(blk => {
      const lines = blk.split('\n').filter(l => l.trim().length > 0);
      if (!lines.length) return '';
      if (lines.every(l => /^\s*[-*•]\s+/.test(l))) {
        return '<ul>' + lines.map(l => '<li>' + fmtInline(l.replace(/^\s*[-*•]\s+/, '')) + '</li>').join('') + '</ul>';
      }
      return '<p>' + lines.map(fmtInline).join('<br>') + '</p>';
    }).join('');
  }

  function extractSelectionContext(sel) {
    const plain = state.plainText || '';
    if (!sel || !plain) return '';
    const s = Math.max(0, Number(sel.start || 0) - 100);
    const e = Math.min(plain.length, Number(sel.end || 0) + 100);
    return plain.slice(s, e).replace(/\s+/g, ' ').trim();
  }

  function syncAiConfigSummary() {
    const configured = !!(aiConfigCache && aiConfigCache.baseUrl && aiConfigCache.apiKey && aiConfigCache.model);
    const sumEl = $('aiConfigSummary');
    if (sumEl) sumEl.textContent = configured ? aiConfigCache.model : '未配置';
    const chipEl = $('aiModelChip');
    if (chipEl) chipEl.textContent = configured ? aiConfigCache.model : '点击配置';
  }

  function loadAiConfigFromBridge() {
    if (bridge && bridge.getAiConfig) {
      try {
        const obj = JSON.parse(bridge.getAiConfig() || '{}');
        if (obj && typeof obj === 'object') {
          aiConfigCache = {
            provider: obj.provider || 'deepseek',
            baseUrl: obj.baseUrl || '',
            apiKey: obj.apiKey || '',
            model: obj.model || ''
          };
        }
      } catch (_) {}
    }
    syncAiConfigSummary();
    return aiConfigCache;
  }

  function showAiConfigPane(show) {
    const cfgPane = $('aiConfigPane');
    const chatPane = $('aiChatPane');
    if (cfgPane) cfgPane.hidden = !show;
    if (chatPane) chatPane.hidden = show;
    if (show) {
      const cfg = loadAiConfigFromBridge();
      const baseEl = $('aiBaseUrlInput');
      const keyEl = $('aiApiKeyInput');
      const modelEl = $('aiModelInput');
      if (baseEl) baseEl.value = cfg.baseUrl || '';
      if (keyEl) keyEl.value = cfg.apiKey || '';
      if (modelEl) modelEl.value = cfg.model || '';
      document.querySelectorAll('#aiPresets button').forEach(btn => {
        btn.classList.toggle('is-active', btn.dataset.provider === (cfg.provider || 'custom'));
      });
    }
  }

  function switchLookupTab(tab) {
    const isSearch = tab === 'search';
    lookupSearchMode = isSearch;
    $('lookupTabDict').classList.toggle('is-active', !isSearch);
    $('lookupTabSearch').classList.toggle('is-active', isSearch);
    $('lookupDictPane').hidden = isSearch;
    $('lookupSearchPane').hidden = !isSearch;
    if (isSearch && lookupTargetQuery) {
      runLookupBookSearch(lookupTargetQuery);
    }
  }

  function runLookupBookSearch(q) {
    const clean = String(q || '').trim();
    const listEl = $('lookupSearchList');
    if (!clean || !listEl) return;
    lookupSearchLoading = true;
    state.searchQuery = clean;
    listEl.innerHTML = '<div class="rb-lookup-empty">正在检索本书…</div>';
    if (bridge && bridge.searchBook) {
      bridge.searchBook(clean);
    }
  }

  function renderLookupSearchHits(q, results) {
    const listEl = $('lookupSearchList');
    if (!listEl) return;
    lookupSearchLoading = false;
    const hits = Array.isArray(results) ? results : [];
    if (!hits.length) {
      listEl.innerHTML = `<div class="rb-lookup-empty">书中未找到「${escapeTextHtml(q)}」</div>`;
      return;
    }
    listEl.replaceChildren();
    hits.slice(0, 20).forEach(hit => {
      const btn = document.createElement('button');
      btn.type = 'button';
      btn.className = 'rb-search-row';
      const chap = document.createElement('div');
      chap.className = 'rb-search-chap';
      chap.textContent = searchTitle(hit);
      const snip = document.createElement('div');
      snip.className = 'rb-search-snip';
      const raw = String(hit.snippet || '');
      const hitQ = String(hit.query || q);
      const pos = raw.toLowerCase().indexOf(hitQ.toLowerCase());
      if (pos >= 0) {
        snip.append(
          document.createTextNode(raw.slice(0, pos)),
          Object.assign(document.createElement('mark'), { className: 'rb-search-hit', textContent: raw.slice(pos, pos + hitQ.length) }),
          document.createTextNode(raw.slice(pos + hitQ.length))
        );
      } else {
        snip.textContent = raw;
      }
      btn.append(chap, snip);
      btn.onclick = () => {
        closeSheet('lookupSheet');
        recordJumpOrigin();
        setHud(false);
        state.progressTouched = true;
        openChapter(hit.chapterIndex || 0, { offset: hit.offset || 0, context: hitQ }, false, 0, { flashAnchor: true });
      };
      listEl.append(btn);
    });
  }

  function renderLookupDictResult(res) {
    const body = $('lookupDictBody');
    const phEl = $('lookupPhonetic');
    if (!body) return;
    if (res && res.phonetic) {
      phEl.textContent = res.phonetic;
      phEl.hidden = false;
    } else if (phEl) {
      phEl.hidden = true;
    }
    if (!res || !res.ok) {
      body.innerHTML = `<div class="rb-lookup-empty">${escapeTextHtml((res && res.message) || '暂无释义')}</div>`;
      return;
    }
    const parts = [];
    if (Array.isArray(res.glosses) && res.glosses.length) {
      parts.push('<div class="rb-lookup-sec"><div class="rb-lookup-sec-title">简明释义</div>'
        + res.glosses.map(g => `<div class="rb-lookup-gloss"><strong>${escapeTextHtml(g.entry)}</strong>${escapeTextHtml(g.explain)}</div>`).join('')
        + '</div>');
    }
    if (Array.isArray(res.definitions) && res.definitions.length) {
      parts.push('<div class="rb-lookup-sec"><div class="rb-lookup-sec-title">英英释义</div>'
        + res.definitions.map(d => `<div class="rb-lookup-gloss">${d.pos ? `<span class="rb-lookup-pos">${escapeTextHtml(d.pos)}</span>` : ''}${escapeTextHtml(d.text)}${d.example ? `<div class="rb-lookup-example">${escapeTextHtml(d.example)}</div>` : ''}</div>`).join('')
        + '</div>');
    }
    if (res.baike && res.baike.summary) {
      parts.push('<div class="rb-lookup-sec"><div class="rb-lookup-sec-title">百科参考</div>'
        + `<div class="rb-lookup-baike-summary">${escapeTextHtml(res.baike.summary)}</div></div>`);
    }
    body.innerHTML = parts.length ? parts.join('') : '<div class="rb-lookup-empty">暂无释义</div>';
  }

  function openLookupForText(rawText) {
    const clean = String(rawText || '').trim();
    if (!clean) return;
    lookupTargetQuery = clean;
    $('lookupWordTitle').textContent = clean.length > 22 ? clean.slice(0, 22) + '…' : clean;
    $('lookupPhonetic').hidden = true;
    $('lookupGoSearchLabel').textContent = `在本书中搜索「${clean.length > 10 ? clean.slice(0, 10) + '…' : clean}」`;
    $('lookupOpenDrawerLabel').textContent = `在完整搜索中打开「${clean.length > 10 ? clean.slice(0, 10) + '…' : clean}」`;
    $('lookupDictBody').innerHTML = '<div class="rb-lookup-empty">正在查询词典…</div>';
    switchLookupTab('dict');
    openSheet('lookupSheet');
    const reqId = ++lookupReqSeq;
    if (bridge && bridge.lookupWord) {
      bridge.lookupWord(reqId, clean);
    } else {
      renderLookupDictResult({ ok: false, message: '词典查询仅支持在 LegadoBox 手机版中使用' });
    }
  }

  function renderAiMessages() {
    const box = $('aiMessages');
    if (!box) return;
    const shown = aiHistory.filter(m => m.role !== 'system');
    if (!shown.length) {
      box.innerHTML = '<div class="rb-lookup-empty">点上方快捷问法，或直接输入问题。</div>';
      $('aiActions').hidden = true;
      return;
    }
    box.replaceChildren();
    let hasAssistant = false;
    shown.forEach((m, idx) => {
      const div = document.createElement('div');
      div.className = 'rb-ai-msg ' + (m.role === 'user' ? 'is-user' : (m.error ? 'is-err' : 'is-assistant'));
      if (m.role === 'user') {
        div.textContent = m.displayText || m.content;
      } else if (m.error) {
        div.textContent = m.content;
      } else {
        hasAssistant = hasAssistant || !!m.content;
        div.innerHTML = renderAiMarkdownSafe(m.content) + (aiStreaming && idx === shown.length - 1 ? '<span class="rb-ai-cursor"></span>' : '');
      }
      box.append(div);
    });
    $('aiActions').hidden = !hasAssistant || aiStreaming;
    box.scrollTop = box.scrollHeight;
  }

  function setAiStreamingState(active) {
    aiStreaming = active;
    $('aiSendBtn').hidden = active;
    $('aiStopBtn').hidden = !active;
  }

  function sendAiPrompt(userText, displayLabel) {
    const clean = String(userText || '').trim();
    if (!clean) return;
    const cfg = loadAiConfigFromBridge();
    if (!cfg.baseUrl || !cfg.apiKey || !cfg.model) {
      aiPendingPromptAfterSave = { userText: clean, displayLabel };
      showAiConfigPane(true);
      return;
    }
    if (!aiHistory.length) {
      const chapTitle = (state.chapters[state.chapterIndex] && state.chapters[state.chapterIndex].title) || '';
      const sysParts = ['你是一位克制、准确的阅读助手，回答尽量简洁清晰，使用中文。'];
      if (state.name) sysParts.push(`当前书籍：《${state.name}》${state.author ? '（' + state.author + '）' : ''}。`);
      if (chapTitle) sysParts.push(`当前章节：${chapTitle}。`);
      if (aiTargetSel && aiTargetSel.quote) sysParts.push(`用户选中原文：「${aiTargetSel.quote}」`);
      if (aiContextSnippet) sysParts.push(`上下文语境：${aiContextSnippet}`);
      aiHistory.push({ role: 'system', content: sysParts.join('\n') });
    }
    aiHistory.push({ role: 'user', content: clean, displayText: displayLabel || clean });
    aiHistory.push({ role: 'assistant', content: '' });
    setAiStreamingState(true);
    renderAiMessages();
    const reqId = ++aiReqSeq;
    const payload = aiHistory.slice(0, -1).map(m => ({ role: m.role, content: m.content }));
    if (bridge && bridge.askAi) {
      bridge.askAi(reqId, JSON.stringify(payload));
    } else {
      aiHistory[aiHistory.length - 1] = { role: 'assistant', content: 'AI 问答仅支持在 LegadoBox 手机版中使用', error: true };
      setAiStreamingState(false);
      renderAiMessages();
    }
  }

  function openAiForSelection(sel, autoExplain) {
    aiTargetSel = sel ? { ...sel } : null;
    aiContextSnippet = sel ? extractSelectionContext(sel) : '';
    aiHistory = [];
    aiPendingPromptAfterSave = null;
    const qEl = $('aiQuotePreview');
    if (aiTargetSel && aiTargetSel.quote) {
      qEl.textContent = aiTargetSel.quote;
      qEl.hidden = false;
    } else {
      qEl.hidden = true;
    }
    const cfg = loadAiConfigFromBridge();
    const configured = !!(cfg.baseUrl && cfg.apiKey && cfg.model);
    setAiStreamingState(false);
    openSheet('aiSheet');
    if (!configured) {
      aiPendingPromptAfterSave = autoExplain && aiTargetSel
        ? { userText: `请结合语境简要解释这段选文：「${aiTargetSel.quote}」`, displayLabel: '解释含义' }
        : null;
      showAiConfigPane(true);
      return;
    }
    showAiConfigPane(false);
    renderAiMessages();
    if (autoExplain && aiTargetSel && aiTargetSel.quote) {
      sendAiPrompt(`请结合语境简要解释这段选文：「${aiTargetSel.quote}」`, '解释含义');
    }
  }

  if ($('selLookupBtn')) {
    $('selLookupBtn').onclick = () => {
      const sel = state.pendingSel;
      if (!sel || !sel.quote) return;
      aiTargetSel = { ...sel };
      state.pendingSel = null;
      window.getSelection()?.removeAllRanges();
      hideSelectionBar();
      openLookupForText(sel.quote);
    };
  }
  if ($('selAiBtn')) {
    $('selAiBtn').onclick = () => {
      const sel = state.pendingSel;
      if (!sel || !sel.quote) return;
      state.pendingSel = null;
      window.getSelection()?.removeAllRanges();
      hideSelectionBar();
      openAiForSelection(sel, true);
    };
  }
  if ($('lookupTabDict')) $('lookupTabDict').onclick = () => switchLookupTab('dict');
  if ($('lookupTabSearch')) $('lookupTabSearch').onclick = () => switchLookupTab('search');
  if ($('lookupGoSearchBtn')) $('lookupGoSearchBtn').onclick = () => switchLookupTab('search');
  if ($('lookupOpenDrawerBtn')) {
    $('lookupOpenDrawerBtn').onclick = () => {
      const q = lookupTargetQuery;
      closeSheet('lookupSheet');
      openDrawer('toc', false);
      const inp = $('drawerSearchInput');
      if (inp) {
        inp.value = q;
        $('drawerSearchClear').hidden = !q;
        state.searchQuery = q;
        state.searchLoading = true;
        renderDrawerList();
        bridge && bridge.searchBook && bridge.searchBook(q);
      }
    };
  }
  if ($('lookupAskAiBtn')) {
    $('lookupAskAiBtn').onclick = () => {
      const sel = aiTargetSel || { quote: lookupTargetQuery, start: 0, end: 0 };
      closeSheet('lookupSheet');
      openAiForSelection(sel, true);
    };
  }
  if ($('openAiConfigRow')) {
    $('openAiConfigRow').onclick = () => {
      closeSheet('moreSheet');
      aiTargetSel = null;
      aiContextSnippet = '';
      aiPendingPromptAfterSave = null;
      $('aiQuotePreview').hidden = true;
      openSheet('aiSheet');
      showAiConfigPane(true);
    };
  }
  if ($('aiModelChip')) $('aiModelChip').onclick = () => showAiConfigPane(true);
  if ($('aiConfigToggleBtn')) {
    $('aiConfigToggleBtn').onclick = () => showAiConfigPane($('aiConfigPane').hidden);
  }
  if ($('aiConfigCancelBtn')) {
    $('aiConfigCancelBtn').onclick = () => {
      const cfg = loadAiConfigFromBridge();
      if (cfg.baseUrl && cfg.apiKey && cfg.model) showAiConfigPane(false);
      else closeSheet('aiSheet');
    };
  }
  document.querySelectorAll('#aiPresets button').forEach(btn => {
    btn.onclick = () => {
      const p = btn.dataset.provider;
      const preset = AI_PRESETS[p];
      if (!preset) return;
      document.querySelectorAll('#aiPresets button').forEach(b => b.classList.toggle('is-active', b === btn));
      if (preset.baseUrl) $('aiBaseUrlInput').value = preset.baseUrl;
      if (preset.model) $('aiModelInput').value = preset.model;
    };
  });
  if ($('aiKeyToggleBtn')) {
    $('aiKeyToggleBtn').onclick = () => {
      const inp = $('aiApiKeyInput');
      const show = inp.type === 'password';
      inp.type = show ? 'text' : 'password';
      $('aiKeyToggleBtn').textContent = show ? '隐藏' : '显示';
    };
  }
  if ($('aiConfigSaveBtn')) {
    $('aiConfigSaveBtn').onclick = () => {
      const activePresetBtn = document.querySelector('#aiPresets button.is-active');
      const cfg = {
        provider: activePresetBtn ? activePresetBtn.dataset.provider : 'custom',
        baseUrl: ($('aiBaseUrlInput').value || '').trim(),
        apiKey: ($('aiApiKeyInput').value || '').trim(),
        model: ($('aiModelInput').value || '').trim()
      };
      if (!cfg.baseUrl || !cfg.apiKey || !cfg.model) {
        showToast('请完整填写 Base URL、API Key 和模型名', 'warn');
        return;
      }
      if (bridge && bridge.saveAiConfig) bridge.saveAiConfig(JSON.stringify(cfg));
      aiConfigCache = cfg;
      syncAiConfigSummary();
      showToast('AI 配置已保存', 'ok');
      showAiConfigPane(false);
      if (aiPendingPromptAfterSave) {
        const next = aiPendingPromptAfterSave;
        aiPendingPromptAfterSave = null;
        sendAiPrompt(next.userText, next.displayLabel);
      } else {
        renderAiMessages();
      }
    };
  }
  document.querySelectorAll('#aiQuickPrompts button').forEach(btn => {
    btn.onclick = () => {
      if (aiStreaming) return;
      const q = aiTargetSel && aiTargetSel.quote ? `：「${aiTargetSel.quote}」` : '';
      const kind = btn.dataset.prompt;
      if (kind === 'explain') sendAiPrompt(`请简要解释这段文字的含义${q}`, '解释含义');
      else if (kind === 'context') sendAiPrompt(`请结合当前上下文分析这段文字的作用或深意${q}`, '结合语境');
      else if (kind === 'translate') sendAiPrompt(`请把这段文字自然地翻译成中文（若是中文则译为英文）${q}`, '翻译');
      else if (kind === 'background') sendAiPrompt(`请简述这段文字涉及的人物、典故或背景知识${q}`, '人物/背景');
    };
  });
  if ($('aiSendBtn')) {
    $('aiSendBtn').onclick = () => {
      const inp = $('aiFollowInput');
      const val = (inp.value || '').trim();
      if (!val || aiStreaming) return;
      inp.value = '';
      sendAiPrompt(val, val);
    };
  }
  if ($('aiFollowInput')) {
    $('aiFollowInput').addEventListener('keydown', (e) => {
      if (e.key === 'Enter' && !e.isComposing) {
        e.preventDefault();
        $('aiSendBtn').click();
      }
    });
  }
  if ($('aiStopBtn')) {
    $('aiStopBtn').onclick = () => {
      if (bridge && bridge.cancelAi) bridge.cancelAi();
      setAiStreamingState(false);
      renderAiMessages();
    };
  }
  if ($('aiCopyBtn')) {
    $('aiCopyBtn').onclick = () => {
      const last = [...aiHistory].reverse().find(m => m.role === 'assistant' && !m.error && m.content);
      if (!last) return;
      if (bridge && bridge.copyText) bridge.copyText(last.content);
      else if (navigator.clipboard) navigator.clipboard.writeText(last.content).catch(() => {});
      showToast('已复制回答', 'ok');
    };
  }
  if ($('aiSaveNoteBtn')) {
    $('aiSaveNoteBtn').onclick = () => {
      const last = [...aiHistory].reverse().find(m => m.role === 'assistant' && !m.error && m.content);
      if (!last) return;
      if (!aiTargetSel || !aiTargetSel.quote) {
        showToast('当前没有关联的原文选段', 'warn');
        return;
      }
      saveSelectedAnnotation('note', last.content, '', {
        chapter: currentChapterKey(),
        quote: aiTargetSel.quote,
        start: aiTargetSel.start || 0,
        end: aiTargetSel.end || 0
      });
      showToast('已存为想法笔记', 'ok');
      closeSheet('aiSheet');
    };
  }
  const noteCopyBtn = $('noteCopyBtn');
  if (noteCopyBtn) {
    noteCopyBtn.onclick = () => {
      const text = ($('noteQuotePreview') && $('noteQuotePreview').textContent) || '';
      if (!text) return;
      copyReaderText(text, '已复制原文');
    };
  }
  $('noteSaveBtn').onclick = () => {
    const note = $('noteTextarea').value.trim();
    const kind = note ? 'note' : 'highlight';
    const targetId = state.editingAnnId;
    const draft = state.draftNoteTarget;
    if (saveSelectedAnnotation(kind, note, targetId, draft)) closeSheet('noteModal');
  };
  $('noteDeleteBtn').onclick = () => {
    if (!state.editingAnnId || !bridge || !bridge.deleteAnnotation) return;
    const updated = JSON.parse(bridge.deleteAnnotation(state.editingAnnId));
    if (!Array.isArray(updated)) return showToast('删除失败，请重试', 'err');
    state.annotations = updated;
    closeSheet('noteModal');
    refreshChapterMarksInPlace();
    markSyncPendingIfOnline();
  };


  const bjOverwrite = $('backJumpOverwriteBtn');
  if (bjOverwrite) {
    bjOverwrite.onclick = () => {
      const act = state.pendingBackJumpAction;
      state.pendingBackJumpAction = null;
      closeSheet('backJumpModal');
      if (!act) return;
      if (!savePosition(act.cur)) return;
      state.progressTouched = false;
      if (act.mode === 'exit') executeCloseReader(false);
      else executeSyncNow();
    };
  }
  const bjRestore = $('backJumpRestoreBtn');
  if (bjRestore) {
    bjRestore.onclick = () => {
      const act = state.pendingBackJumpAction;
      state.pendingBackJumpAction = null;
      closeSheet('backJumpModal');
      if (!act || !act.ref) return;
      if (!openChapter(act.ref.chapterIndex || 0, act.ref, false, 0, { flashAnchor: true })) return;
      if (!savePosition(act.ref)) return;
      state.lastJumpFrom = null;
      updateStatusStrip();
      state.progressTouched = false;
      showToast('已回到上次位置', 'ok');
    };
  }
  const bjLocalOnly = $('backJumpLocalOnlyBtn');
  if (bjLocalOnly) {
    bjLocalOnly.onclick = () => {
      const act = state.pendingBackJumpAction;
      state.pendingBackJumpAction = null;
      closeSheet('backJumpModal');
      if (!act) return;
      if (!savePosition(act.cur, true)) return;
      state.progressTouched = false;
      if (act.mode === 'exit') executeCloseReader(true);
    };
  }

  // Native callbacks
  window.onBoxReaderVolumeKey = (dir) => {
    if (state.hudOpen || state.pendingSel || document.querySelector('.rb-sheet-backdrop.is-open')
        || isEditableTarget(document.activeElement) || getContentSelectionKey()) return;
    turnPage(dir === 'prev' ? -1 : 1);
  };
  window.onBoxReaderBack = () => {
    if (background.cancelCrop()) return;
    if (nativeCurlActive) { cancelNativeCurlIfActive(); return; }
    if (isSheetOpen('aiSheet')) { closeSheet('aiSheet'); return; }
    if (isSheetOpen('lookupSheet')) { closeSheet('lookupSheet'); return; }
    if (isSheetOpen('backJumpModal')) { state.pendingBackJumpAction = null; closeSheet('backJumpModal'); return; }
    if (isSheetOpen('conflictModal')) { closeSheet('conflictModal'); return; }
    if (isSheetOpen('footnoteSheet')) { closeSheet('footnoteSheet'); return; }
    if (isSheetOpen('fontSheet')) { closeSheet('fontSheet'); return; }
    if (isSheetOpen('moreSheet') && $('motionSheet').classList.contains('is-active')) { showOptionsPage(false); return; }
    if (isSheetOpen('moreSheet')) { closeSheet('moreSheet'); return; }
    if (isSheetOpen('drawerSheet')) { closeSheet('drawerSheet'); return; }
    if (isSheetOpen('noteModal')) { closeSheet('noteModal'); return; }
    if (hasActiveSelection()) { dismissActiveSelection(false); return; }
    if (state.hudOpen && state.hudPanelOpen) {
      openHudPanel(state.hudPanelOpen === 'background' ? 'appearance' : null);
      return;
    }
    if (state.hudOpen) { setHud(false); return; }
    $('backBtn').click();
  };
  window.onBoxReaderFlush = () => {
    cancelNativeCurlIfActive();
    flushProgressNow();
    if (bridge && bridge.recordReadingSeconds && state.activeSeconds > 0) {
      bridge.recordReadingSeconds(state.activeSeconds);
      state.bookReadingSec += state.activeSeconds;
      state.phoneReadingSec += state.activeSeconds;
      state.activeSeconds = 0;
    }
  };
  window.onBoxReaderFontsLoaded = (fonts) => {
    renderFontList(fonts);
  };
  window.onBoxReaderSearchResults = (query, results) => {
    if (String(query || '').trim() !== String(state.searchQuery || '').trim()) return;
    if (isSheetOpen('lookupSheet') && lookupSearchMode) {
      renderLookupSearchHits(query, results);
      return;
    }
    if (state.drawerTab !== 'toc' || !isSheetOpen('drawerSheet')) return;
    state.searchLoading = false;
    state.searchResults = Array.isArray(results) ? results : [];
    renderDrawerList();
  };
  window.onBoxReaderLookupResult = (reqId, res) => {
    if (reqId !== lookupReqSeq) return;
    renderLookupDictResult(res);
  };
  window.onBoxReaderAiDelta = (reqId, chunk) => {
    if (reqId !== aiReqSeq || !aiStreaming) return;
    const last = aiHistory[aiHistory.length - 1];
    if (last && last.role === 'assistant') {
      last.content += String(chunk || '');
      renderAiMessages();
    }
  };
  window.onBoxReaderAiDone = (reqId) => {
    if (reqId !== aiReqSeq) return;
    setAiStreamingState(false);
    const last = aiHistory[aiHistory.length - 1];
    if (last && last.role === 'assistant' && !last.content) {
      last.content = '（未收到回答内容）';
      last.error = true;
    }
    renderAiMessages();
  };
  window.onBoxReaderAiError = (reqId, msg) => {
    if (reqId !== aiReqSeq) return;
    setAiStreamingState(false);
    const last = aiHistory[aiHistory.length - 1];
    if (last && last.role === 'assistant') {
      last.content = msg || '请求失败';
      last.error = true;
    } else {
      aiHistory.push({ role: 'assistant', content: msg || '请求失败', error: true });
    }
    renderAiMessages();
  };
  window.onBoxReaderSystemThemeChanged = (isDark) => {
    const next = !!isDark;
    if (state.systemDark !== next) {
      state.systemDark = next;
      if (state.settings.followSystemDark) applySettingsToDom();
    }
  };
  window.onBoxReaderOnlineChanged = (online) => {
    state.online = !!online;
    if (state.dual) {
      showKindleStatus(!state.online ? 'offline' : state.progressTouched ? 'pending' : 'online');
      updateSyncAction();
      return;
    }
    if (state.online) {
      if (state.syncStatus === 'offline' || state.syncStatus === 'error') {
        state.lastSyncError = '';
        setSyncStatus(state.progressTouched ? 'pending' : 'online');
      }
    } else {
      state.lastSyncError = '';
      setSyncStatus('offline');
    }
    updateStatusStrip();
  };
  window.onBoxReaderFontReady = (name, ok) => {
    if (ok) {
      state.settings.fontFamily = name;
      for (const f of state.fonts) if (f.name === name) f.downloaded = true;
      persistSettings();
      renderFontList();
      relayoutAfterFontChange(name);
      showToast('字体已下载并应用', 'ok');
    } else {
      showToast('字体下载失败', 'err');
    }
  };
  // A native position has no reliable edit time. Compare unrounded locations
  // within the bound book, even if two percentages happen to look identical.
  function compareLocations(a, b) {
    return Number(!!a.finished) - Number(!!b.finished)
      || a.chapterIndex - b.chapterIndex || a.offset - b.offset;
  }

  function conflictPart(tag, name, text) {
    const el = document.createElement(tag);
    el.className = name;
    el.textContent = text;
    return el;
  }

  function showReaderConflict(c) {
    const modal = $('conflictModal');
    const cards = modal.querySelector('.rb-conflict-cards');
    const positions = c.options.every(v => v.progress && Number.isFinite(v.bookPct) && Number.isInteger(v.progress.chapterIndex)
      && v.progress.chapterIndex >= 0 && Number.isFinite(v.progress.offset));
    modal.querySelector('.rb-sheet-head strong').textContent = c.title;
    modal.querySelector('.rb-conflict-desc').textContent = positions
      ? '选择要保留的进度，时长和笔记不受影响。'
      : '其他记录独立同步，稍后处理会保留各版本。';
    cards.replaceChildren();
    for (const version of c.options) {
      const button = document.createElement('button');
      button.type = 'button';
      button.className = 'rb-conflict-card';
      const top = conflictPart('div', 'rb-conflict-top', '');
      top.appendChild(conflictPart('strong', '', version.source));
      button.appendChild(top);
      if (positions) {
        const p = version.progress;
        const chapter = state.chapters[p.chapterIndex];
        const ahead = c.options.length > 1 && c.options.every(other =>
          other === version || compareLocations(p, other.progress) > 0);
        if (ahead) {
          button.classList.add('is-ahead');
          top.appendChild(conflictPart('span', 'rb-conflict-tag', '读得更远'));
        }
        const summary = p.finished ? '已读完' : '全书 ' + version.bookPct + '%';
        top.appendChild(conflictPart('span', 'rb-conflict-percent', summary));
        const title = chapter?.title || version.chapterTitle || ('第 ' + (p.chapterIndex + 1) + ' 章');
        const meta = !p.finished && version.chapterPct >= 0
          ? title + ' · 本章 ' + version.chapterPct + '%' : title;
        button.appendChild(conflictPart('span', 'rb-conflict-meta', meta));
        const excerpt = (p.context || '').replace(/\s+/g, ' ').trim();
        if (excerpt) button.appendChild(conflictPart('span', 'rb-conflict-quote', excerpt));
        else if (!p.finished && p.offset === 0)
          button.appendChild(conflictPart('span', 'rb-conflict-quote', '章首 · 缺少定位原文'));
      } else {
        button.appendChild(conflictPart('span', 'rb-conflict-meta rb-conflict-note', version.text));
      }
      button.onclick = () => {
        closeSheet('conflictModal');
        setSyncStatus('syncing');
        bridge && bridge.syncNow(version.action);
      };
      cards.appendChild(button);
    }
    openSheet('conflictModal');
  }

  window.onBoxReaderSyncStart = () => setSyncStatus('syncing');
  window.onBoxReaderSyncResult = (res) => {
    if (!res) return;
    if (res.reloadTxt) {
      clearTimeout(saveTimer);
      state.progressTouched = false;
      location.reload();
      return;
    }
    if (typeof res.online === 'boolean') {
      state.online = res.online;
    }
    if (typeof res.bookReadingSec === 'number' && res.bookReadingSec >= 0) {
      state.bookReadingSec = res.bookReadingSec;
    }
    if (typeof res.readingSecIsTotal === 'boolean') {
      state.readingSecIsTotal = res.readingSecIsTotal;
    }
    if (typeof res.phoneReadingSec === 'number' && res.phoneReadingSec >= 0) {
      state.phoneReadingSec = res.phoneReadingSec;
    } else if (!state.readingSecIsTotal && typeof res.bookReadingSec === 'number' && res.bookReadingSec >= 0) {
      state.phoneReadingSec = res.bookReadingSec;
    }
    updateStatusStrip();
    if (res.dualConflict || res.conflict) {
      state.lastSyncError = '';
      setSyncStatus('pending', res);
      const c = res.conflict;
      showReaderConflict(res.dualConflict || {
        title: '选择阅读位置',
        options: [
          {source: '手机', action: 'local', progress: c.localProgress, chapterTitle: c.localChapterTitle,
            bookPct: c.localPct, chapterPct: c.localChapterPct},
          {source: 'Kindle', action: 'remote', progress: c.remoteProgress, chapterTitle: c.remoteChapterTitle,
            bookPct: c.remotePct, chapterPct: c.remoteChapterPct}
        ]
      });
      return;
    }
    if (res.ok && (res.hasUnsynced || saveTimer !== null || isSheetOpen('noteModal') || hasActiveSelection())) {
      if (res.remoteProgress) state.syncedAnchor = { ...res.remoteProgress };
      state.lastSyncError = '';
      setSyncStatus('pending', res);
      if (!res.silent) showToast(res.dual ? res.message : '新修改待同步', 'warn');
      return;
    }
    if (res.silent) {
      if (!res.ok) {
        if (res.unreachable) {
          state.lastSyncError = '';
          setSyncStatus('offline', res);
          updateStatusStrip();
          return;
        }
        state.lastSyncError = res.message || '同步未完成';
        setSyncStatus('error', res);
        updateStatusStrip();
        if (res.needsAuth) {
          showToast(res.message || '需要重新验证 Kindle', 'warn');
        }
        return;
      }
      state.lastSyncError = '';
      setSyncStatus(res.partial ? 'pending' : 'synced', res);
      const annsChanged = Array.isArray(res.annotations)
        && JSON.stringify(res.annotations) !== JSON.stringify(state.annotations);
      if (annsChanged) {
        state.annotations = res.annotations;
        if (isSheetOpen('drawerSheet')) renderDrawerList();
      }
      const prev = state.progress || {};
      const next = res.progress;
      const posChanged = !!(next && (
        (next.chapterIndex || 0) !== (prev.chapterIndex || 0)
        || (next.offset || 0) !== (prev.offset || 0)
        || !!next.finished !== !!prev.finished
      ));
      if (next) {
        state.progress = next;
        state.syncedAnchor = { ...next };
      }
      if (posChanged) {
        if (state.hudOpen) setHud(false);
        const opened = openChapter(next.chapterIndex || 0, next, false, 0, { flashAnchor: true, fromSync: true });
        state.progressTouched = false;
        if (opened) showToast(res.dual ? '已更新阅读位置' : '已更新到 Kindle 最新进度', 'ok');
      } else if (annsChanged) {
        refreshChapterMarksInPlace();
      }
      state.progressTouched = false;
      return;
    }
    if (res.ok) {
      state.lastSyncError = '';
      setSyncStatus(res.partial ? 'pending' : 'synced', res);
      const annsChanged = Array.isArray(res.annotations)
        && JSON.stringify(res.annotations) !== JSON.stringify(state.annotations);
      if (annsChanged) {
        state.annotations = res.annotations;
        if (isSheetOpen('drawerSheet')) renderDrawerList();
      }
      if (res.progress) {
        const prev = state.progress || {};
        const next = res.progress;
        const posChanged = !!(
          (next.chapterIndex || 0) !== (prev.chapterIndex || 0)
          || (next.offset || 0) !== (prev.offset || 0)
          || !!next.finished !== !!prev.finished
        );
        state.progress = next;
        state.syncedAnchor = { ...next };
        if (posChanged) {
          if (state.hudOpen) setHud(false);
          if ((next.chapterIndex || 0) === state.chapterIndex) {
            if (annsChanged) refreshChapterMarksInPlace();
            readingPosition = scrollCandidate = null;
            initialRestoreAnchor = next;
            jumpToProgress(next, { flashAnchor: true });
          } else {
            openChapter(next.chapterIndex || 0, next, false, 0, { flashAnchor: true, fromSync: true });
          }
        } else if (annsChanged) {
          refreshChapterMarksInPlace();
        }
        state.progressTouched = false;
      } else if (annsChanged) {
        refreshChapterMarksInPlace();
      }
      updateStatusStrip();
      if (res.partial) {
        showToast(res.message, 'warn');
      } else if (res.legadoRunning) {
        showToast('已同步，Kindle 退回书架重进生效', 'ok');
      } else {
        showToast(res.message || '已同步最新进度', 'ok');
      }
    } else if (res.unreachable) {
      state.lastSyncError = '';
      setSyncStatus('offline', res);
      updateStatusStrip();
      showToast(res.message || 'Kindle 当前离线，进度已暂存本地', 'warn');
    } else {
      state.lastSyncError = res.message || '同步未完成';
      setSyncStatus('error', res);
      updateStatusStrip();
      showToast(res.message || '同步未完成', 'err');
    }
  };

  setInterval(() => {
    updateClock();
    if (bridge && bridge.getDeviceStatus) {
      try { updateDeviceStatus(JSON.parse(bridge.getDeviceStatus())); } catch (_) {}
    }
    // A version picker may stay open indefinitely. Count only full reading
    // intervals after it closes, preserving seconds earned before the conflict.
    if (!document.hidden && !$('conflictModal').classList.contains('is-open')
        && Date.now() - (state.conflictClosedAt || 0) >= 5000 && Date.now() - state.lastActivityMs < 60000) {
      state.activeSeconds += 5;
      if (state.activeSeconds >= 30 && bridge && bridge.recordReadingSeconds) {
        bridge.recordReadingSeconds(state.activeSeconds);
        state.bookReadingSec += state.activeSeconds;
        state.phoneReadingSec += state.activeSeconds;
        state.activeSeconds = 0;
      }
    }
  }, 5000);

  document.addEventListener('visibilitychange', () => {
    if (document.hidden && window.onBoxReaderFlush) window.onBoxReaderFlush();
  });
  window.addEventListener('pagehide', () => {
    if (window.onBoxReaderFlush) window.onBoxReaderFlush();
  });

  function relayoutViewport() {
    if (layoutWidth !== window.innerWidth || layoutHeight !== window.innerHeight) {
      cancelNativeCurlIfActive();
      clearGesture();
      pageDragging = draggingBright = brightCandidate = false;
      dragAxis = '';
    }
    if (!initialRestoreAnchor && !readingPosition && scrollCandidate) {
      readingPosition = {
        chapter: currentChapterKey(), chapterIndex: state.chapterIndex,
        offset: utf8ByteLen(state.plainText, scrollCandidate.charOffset),
        context: scrollCandidate.context, finished: scrollCandidate.finished
      };
    }
    const anchor = initialRestoreAnchor || readingPosition;
    layoutPages();
    if (anchor && (anchor.offset || anchor.context || anchor.annId || anchor.tocRow)) jumpToProgress(anchor);
    syncSlidersToState();
  }

  window.addEventListener('resize', relayoutViewport);
  window.onBoxReaderInsets = (top, bottom, left, right) => {
    const root = document.documentElement.style;
    let changed = false;
    for (const [side, value] of Object.entries({top, bottom, left, right})) {
      const name = '--rb-safe-' + side;
      const px = typeof value === 'number' ? value + 'px' : '';
      if (root.getPropertyValue(name) === px) continue;
      root.setProperty(name, px);
      changed = true;
    }
    if (changed && state.textMap.length) relayoutViewport();
  };

  // Bootstrap
  updateClock();
  if (bridge && bridge.getInitData) {
    const init = JSON.parse(bridge.getInitData());
    if (init && init.ok) {
      state.bookId = init.bookId;
      state.name = init.name;
      state.author = init.author;
      state.format = init.format;
      state.dual = !!init.dual;
      $('sysDavSync').hidden = !state.dual;
      state.online = !!init.online;
      state.chapters = init.chapters || [];
      state.txtParts = !!init.txtParts;
      txtToc = state.txtParts && !!init.txtToc?.length;
      tocGroups = txtToc ? readTxtToc(init.txtToc) : readEpubToc();
      state.chapters.forEach((ch, index) => {
        const group = tocGroups?.[index];
        const fallback = { index, title: ch.title };
        if (txtToc) group.previous = Math.max(0, toc.length - 1);
        else if (group && !group.length) group.push(fallback);
        for (const row of group || [fallback]) {
          row.number = toc.length;
          toc.push(row);
        }
      });
      if (init.aiModel) {
        aiConfigCache.provider = init.aiProvider || aiConfigCache.provider;
        aiConfigCache.model = init.aiModel;
        if (!init.aiConfigured) aiConfigCache.apiKey = '';
      }
      syncAiConfigSummary();
      state.progress = init.progress || state.progress;
      state.syncedAnchor = init.remoteProgress || (init.progress ? { ...init.progress } : null);
      state.annotations = init.annotations || [];
      setSyncStatus(!state.online ? 'offline' : (init.hasUnsynced ? 'pending' : 'online'));
      migrateBookmarks(init);
      state.fonts = init.fonts || [];
      state.bookReadingSec = Number(init.bookReadingSec || 0);
      state.readingSecIsTotal = !!init.readingSecIsTotal;
      state.phoneReadingSec = typeof init.phoneReadingSec === 'number'
        ? Math.max(0, init.phoneReadingSec)
        : (state.readingSecIsTotal ? 0 : state.bookReadingSec);
      state.systemDark = !!init.systemDark;
      if (typeof init.brightness === 'number' && init.brightness >= 0) {
        state.brightness = init.brightness;
      }
      if (init.deviceStatus) {
        updateDeviceStatus(init.deviceStatus);
      }
      window.onBoxReaderInsets(init.safeTopDp, init.safeBottomDp, init.safeLeftDp, init.safeRightDp);
      const settings = init.settings || {};
      state.settings = { ...state.settings, ...settings, ...verticalMargins(settings) };
      delete state.settings.marginV;
      if (state.settings.theme === 'dusk') state.settings.theme = 'black';
      background.restore(init.hasBackgroundPhoto);
      const s = state.settings;
      s.customTypes = [0, 1].map(i => s.customTypes?.[i] || null);
      if (![0, 1].includes(s.activeType) || !s.customTypes[s.activeType]) s.activeType = -1;
      $('bookTitle').textContent = state.name || '阅读';
      const customFont = isCustomFont(state.settings.fontFamily) ? state.settings.fontFamily : '';
      const appEl = $('readerApp');
      if (customFont && appEl) {
        appEl.classList.add('is-font-loading');
      }
      applySettingsToDom();
      const hasResumeAnchor = !!(
        (state.progress.chapterIndex || 0) > 0
        || (state.progress.offset || 0) > 0
        || (state.progress.context && state.progress.context.trim())
      );
      if (missingTxtPart(state.progress.chapterIndex)) {
        // Keep the sync anchor intact. Clamping to the last part can mark the book finished.
        openChapter(0, null, false, 0, { restoring: true });
        showToast('上次位置超出当前 TXT 分段范围，暂从开头阅读', 'warn');
      } else {
        openChapter(state.progress.chapterIndex || 0, state.progress, false, 0, hasResumeAnchor ? { flashAnchor: true } : undefined);
      }
      state.progressTouched = false;
      if (customFont) {
        waitForCustomFont(customFont, 450).then(() => {
          layoutPages();
          if (appEl) appEl.classList.remove('is-font-loading');
          const doFlash = pendingSyncFlash;
          pendingSyncFlash = false;
          if (initialRestoreAnchor) {
            jumpToProgress(initialRestoreAnchor, doFlash ? { flashAnchor: true } : undefined);
          }
        });
      }
      if (document.fonts && document.fonts.ready) {
        document.fonts.ready.then(() => {
          if (!initialRestoreAnchor) return;
          const keepFlash = !!syncAnchorTimer && !(appEl && appEl.classList.contains('is-font-loading'));
          layoutPages();
          jumpToProgress(initialRestoreAnchor, keepFlash ? { flashAnchor: true } : undefined);
        });
      }
      if (init.txtSyncResult) {
        window.onBoxReaderSyncResult(init.txtSyncResult);
      } else if ((state.online || init.dual) && bridge && bridge.syncOnOpen) {
        setSyncStatus('syncing');
        bridge.syncOnOpen();
      }
    }
  }
})();
