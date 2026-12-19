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
    progress: { chapter: '', chapterIndex: 0, offset: 0, context: '', finished: false },
    annotations: [],
    fonts: [],
    settings: {
      theme: 'light',
      fontSize: 19,
      lineHeight: 1.82,
      marginH: 22,
      fontFamily: 'system-sans',
      pageMode: 'paged',
      volumeTurn: true,
      keepScreenOn: true,
      firstLineIndent: true,
      paperStyle: 'pure',
      tapLeftNext: false
    },
    chapterIndex: 0,
    pageIndex: 0,
    totalPages: 1,
    colStep: 360,
    plainText: '',
    normText: '',
    normToPlain: [],
    textMap: [],
    hudOpen: false,
    activePanel: 'progress',
    drawerTab: 'toc',
    pendingSel: null,
    draftNoteTarget: null,
    editingAnnId: null,
    bookReadingSec: 0,
    activeSeconds: 0,
    lastActivityMs: Date.now(),
    brightness: 0.5,
    lastJumpFrom: null,
    statusMode: (() => {
      try { return localStorage.getItem('rb_status_mode') === 'book' ? 'book' : 'chapter'; } catch (_) { return 'chapter'; }
    })()
  };

  let saveTimer = null;
  let toastTimer = null;
  let brightTimer = null;
  let selCheckTimer = null;
  let flashTimer = null;
  let chapAnimSeq = 0;
  let initialRestoreAnchor = null;
  let lastHapticMs = 0;
  const loadedFontFaces = new Set();

  function triggerHapticTick() {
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
    el.classList.add('is-open');
    el.setAttribute('aria-hidden', 'false');
  }

  function closeSheet(id) {
    const el = $(id);
    if (!el) return;
    el.classList.remove('is-open');
    el.setAttribute('aria-hidden', 'true');
    if (id === 'noteModal') {
      state.editingAnnId = null;
      state.draftNoteTarget = null;
    }
  }

  function isSheetOpen(id) {
    const el = $(id);
    return !!(el && el.classList.contains('is-open'));
  }

  function showToast(msg) {
    const el = $('toast');
    el.textContent = msg;
    el.classList.add('is-open');
    el.setAttribute('aria-hidden', 'false');
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => {
      el.classList.remove('is-open');
      el.setAttribute('aria-hidden', 'true');
    }, 2200);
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
    const batPct = $('sysBatPct');
    if (wifiEl) {
      wifiEl.classList.toggle('is-off', !ds.wifi);
    }
    const pct = typeof ds.batteryPct === 'number' ? ds.batteryPct : -1;
    if (pct >= 0 && batWrap && batFill && batPct) {
      batWrap.hidden = false;
      batFill.style.width = `${Math.max(8, Math.min(100, pct))}%`;
      batWrap.classList.toggle('is-charging', !!ds.charging);
      batWrap.classList.toggle('is-low', !ds.charging && pct <= 15);
      batPct.textContent = `${pct}%`;
    } else if (batWrap) {
      batWrap.hidden = true;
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
    style.textContent = `@font-face{font-family:"${cssName}";src:url("https://reader.local/fonts/${encodeURIComponent(fileName)}");font-display:swap;}`;
    document.head.appendChild(style);
  }

  function resolveFontDisplayName(id) {
    if (!id || id === 'system-sans') return '系统黑体';
    if (id === 'system-serif') return '系统宋体';
    const found = state.fonts.find(f => f.name === id);
    if (found && found.displayName) return found.displayName;
    return String(id).replace(/\.(ttf|otf|woff2?)$/i, '');
  }

  function setCapsuleVisual(trackId, fillId, thumbId, ratio, thumbText) {
    const r = Math.max(0, Math.min(1, ratio));
    const track = $(trackId);
    const fill = $(fillId);
    const thumb = $(thumbId);
    if (!track || !fill || !thumb) return;
    const tw = track.clientWidth || 240;
    const thumbW = thumb.offsetWidth || 34;
    const pad = 4;
    const travel = Math.max(0, tw - thumbW - pad * 2);
    const x = pad + r * travel;
    thumb.style.left = `${x}px`;
    const fillW = tw > 0 ? ((x + thumbW + pad) / tw) * 100 : 0;
    fill.style.width = `${Math.max(14, Math.min(100, fillW))}%`;
    if (thumbText !== undefined && thumbText !== null) {
      thumb.textContent = String(thumbText);
    }
    const leftLabel = track.querySelector('.rb-cap-end-btn.is-left, .rb-cap-inner-ic');
    if (leftLabel) {
      const leftEdge = leftLabel.offsetWidth > 0 ? (leftLabel.offsetLeft + leftLabel.offsetWidth - 4) : 34;
      leftLabel.classList.toggle('is-obscured', x < Math.max(34, leftEdge));
    }
    const rightLabel = track.querySelector('.rb-cap-end-btn.is-right, .rb-cap-end-val');
    if (rightLabel) {
      const rightEdge = rightLabel.offsetWidth > 0 ? (rightLabel.offsetLeft + 4) : (tw - 34);
      rightLabel.classList.toggle('is-obscured', x + thumbW > Math.min(tw - 34, rightEdge));
    }
  }

  function bindCapsuleSlider(trackId, opts) {
    const track = $(trackId);
    if (!track) return;
    const thumb = track.querySelector('.rb-cap-thumb');
    let active = false;
    let moved = false;
    let startX = 0;

    function ratioFromClientX(clientX) {
      const rect = track.getBoundingClientRect();
      const pad = opts.pad ?? 18;
      const usable = Math.max(1, rect.width - pad * 2);
      return Math.max(0, Math.min(1, (clientX - rect.left - pad) / usable));
    }

    function applyAt(clientX, isCommit) {
      const r = ratioFromClientX(clientX);
      if (opts.onInput) opts.onInput(r);
      if (isCommit && opts.onCommit) opts.onCommit(r);
    }

    track.addEventListener('pointerdown', (e) => {
      e.preventDefault();
      touchActivity();
      active = true;
      startX = e.clientX;
      moved = false;
      if (thumb) {
        const tr = thumb.getBoundingClientRect();
        if (tr.width > 0 && e.clientX >= tr.left - 8 && e.clientX <= tr.right + 8) {
          moved = true;
        }
      }
      try { track.setPointerCapture(e.pointerId); } catch (_) {}
      if (moved) applyAt(e.clientX, false);
    });

    track.addEventListener('pointermove', (e) => {
      if (!active) return;
      if (!moved && Math.abs(e.clientX - startX) > 5) {
        moved = true;
      }
      if (moved) applyAt(e.clientX, false);
    });

    function finish(e) {
      if (!active) return;
      active = false;
      try { track.releasePointerCapture(e.pointerId); } catch (_) {}
      if (moved) {
        applyAt(e.clientX, true);
      } else {
        const rect = track.getBoundingClientRect();
        if (opts.onStep && e.clientX - rect.left < 40) {
          opts.onStep(-1);
        } else if (opts.onStep && rect.right - e.clientX < 40) {
          opts.onStep(1);
        } else {
          applyAt(e.clientX, true);
        }
      }
    }

    track.addEventListener('pointerup', finish);
    track.addEventListener('pointercancel', finish);
  }

  function applySettingsToDom() {
    const s = state.settings;
    document.documentElement.setAttribute('data-theme', s.theme || 'light');
    document.documentElement.setAttribute('data-paper', s.paperStyle || 'pure');

    const root = document.documentElement.style;
    root.setProperty('--rb-font-size', s.fontSize + 'px');
    root.setProperty('--rb-line-height', String(s.lineHeight));
    root.setProperty('--rb-pad-x', s.marginH + 'px');

    let ff = '-apple-system, BlinkMacSystemFont, "SF Pro Text", "PingFang SC", "Noto Sans CJK SC", sans-serif';
    if (s.fontFamily === 'system-serif') {
      ff = '"Songti SC", "STSong", "Noto Serif CJK SC", Georgia, serif';
    } else if (s.fontFamily && s.fontFamily !== 'system-sans') {
      ensureFontFace(s.fontFamily);
      ff = `"${fontCssName(s.fontFamily)}", -apple-system, "PingFang SC", sans-serif`;
    }
    root.setProperty('--rb-font-family', ff);

    const app = $('readerApp');
    const mode = (s.pageMode === 'scroll' || s.pageMode === 'curl') ? s.pageMode : 'paged';
    const isScroll = mode === 'scroll';
    app.classList.toggle('is-scroll', isScroll);
    app.classList.toggle('is-paged', !isScroll);
    app.classList.toggle('is-curl', mode === 'curl');
    app.classList.toggle('is-no-indent', !s.firstLineIndent);
    $('scrollNav').hidden = !isScroll;

    document.querySelectorAll('#pageModeSeg button').forEach(btn => {
      btn.classList.toggle('is-active', btn.dataset.mode === mode);
    });

    $('volTurnSwitch').setAttribute('aria-checked', String(!!s.volumeTurn));
    $('keepScreenSwitch').setAttribute('aria-checked', String(!!s.keepScreenOn));
    $('tapLeftNextSwitch').setAttribute('aria-checked', String(!!s.tapLeftNext));
    $('indentToggleBtn').setAttribute('aria-pressed', String(!!s.firstLineIndent));
    $('curFontLabel').textContent = resolveFontDisplayName(s.fontFamily);

    document.querySelectorAll('#themeSwatches .rb-theme-card').forEach(btn => {
      btn.classList.toggle('is-active', btn.dataset.themeVal === s.theme);
    });
    document.querySelectorAll('#paperSwatches .rb-paper-chip').forEach(btn => {
      btn.classList.toggle('is-active', btn.dataset.paperVal === (s.paperStyle || 'pure'));
    });

    syncSlidersToState();
    layoutPages();
  }

  function syncSlidersToState() {
    const s = state.settings;
    setCapsuleVisual('fontTrack', 'fontFill', 'fontThumb', (s.fontSize - 13) / (30 - 13), s.fontSize);
    setCapsuleVisual('mgTrack', 'mgFill', 'mgThumb', (s.marginH - 12) / (40 - 12), '边距');
    setCapsuleVisual('lhTrack', 'lhFill', 'lhThumb', (s.lineHeight - 1.4) / (2.4 - 1.4), '行距');

    const totalCh = Math.max(1, state.chapters.length);
    const chRatio = totalCh > 1 ? state.chapterIndex / (totalCh - 1) : 1;
    setCapsuleVisual('chapTrack', 'chapFill', 'chapThumb', chRatio, '');

    const br = Math.max(0.02, Math.min(1, state.brightness));
    setCapsuleVisual('brightTrack', 'brightFill', 'brightThumb', (br - 0.02) / 0.98, '');
    $('brightPct').textContent = `${Math.round(br * 100)}%`;
  }

  function persistSettings() {
    applySettingsToDom();
    if (bridge && bridge.saveSettings) {
      bridge.saveSettings(JSON.stringify(state.settings));
    }
  }

  function buildTextMap() {
    const content = $('content');
    const walker = document.createTreeWalker(content, NodeFilter.SHOW_TEXT, null);
    const map = [];
    let full = '';
    let norm = '';
    const normToPlain = [];
    let node;
    while ((node = walker.nextNode())) {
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
  }

  function resolveRangeFromOffsets(startOff, endOff) {
    const map = state.textMap;
    if (!map.length) return null;
    let startNode = null, startLocal = 0, endNode = null, endLocal = 0;
    for (const seg of map) {
      if (!startNode && startOff <= seg.end) {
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
    const chapKey = currentChapterKey();
    const candidates = state.annotations.filter(a => {
      if (a.deleted) return false;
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
    if (animate) {
      stage.style.transition = 'transform 0.24s cubic-bezier(0.22, 1, 0.36, 1)';
      stage.style.transform = `translateX(${px}px)`;
    } else {
      stage.style.transition = 'none';
      stage.style.transform = `translateX(${px}px)`;
      void stage.offsetWidth;
    }
  }

  function layoutPages() {
    chapAnimSeq++;
    const vp = $('viewport');
    const stage = $('stage');
    if (state.settings.pageMode === 'scroll') {
      stage.style.transition = 'none';
      stage.style.transform = '';
      state.totalPages = 1;
      updateStatusStrip();
      return;
    }
    const padX = state.settings.marginH;
    const vpStyle = getComputedStyle(vp);
    const vpInnerW = vp.getBoundingClientRect().width
      - (parseFloat(vpStyle.paddingLeft) || 0)
      - (parseFloat(vpStyle.paddingRight) || 0);
    const colW = Math.max(200, vpInnerW > 0 ? vpInnerW : (vp.clientWidth - padX * 2));
    const gap = Math.max(24, padX * 2);
    stage.style.setProperty('--rb-col-w', colW + 'px');
    stage.style.setProperty('--rb-col-gap', gap + 'px');
    state.colStep = colW + gap;
    const totalW = stage.scrollWidth;
    state.totalPages = Math.max(1, Math.ceil((totalW - 2) / state.colStep));
    if (state.pageIndex >= state.totalPages) state.pageIndex = state.totalPages - 1;
    if (state.pageIndex < 0) state.pageIndex = 0;
    setStageX(-state.pageIndex * state.colStep, false);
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

  function jumpToProgress(prog) {
    chapAnimSeq++;
    if (!prog) return;
    const stage = $('stage');
    stage.style.transition = 'none';
    void stage.offsetWidth;
    let rect = null;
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
      let targetOffset = prog.offset || 0;
      if (prog.context && state.plainText) {
        const ctx = prog.context.trim();
        let idx = findClosestIndex(state.plainText, ctx, targetOffset);
        if (idx < 0 && ctx.length > 14) {
          idx = findClosestIndex(state.plainText, ctx.slice(0, 14), targetOffset);
        }
        if (idx < 0 && state.normText) {
          const nctx = ctx.replace(/\s+/g, '');
          const nNeedle = nctx.slice(0, Math.min(18, nctx.length));
          idx = findClosestNormPlainIndex(nNeedle, targetOffset);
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
      $('viewport').scrollTop += (rect.top - vpRect.top - 24);
    } else if (state.colStep > 0) {
      const stageRect = stage.getBoundingClientRect();
      const relLeft = rect.left - stageRect.left;
      const p = Math.floor(Math.max(0, relLeft + 4) / state.colStep);
      state.pageIndex = Math.max(0, Math.min(state.totalPages - 1, p));
      setStageX(-state.pageIndex * state.colStep, false);
    }
    updateStatusStrip();
  }

  function refreshChapterMarksInPlace() {
    const content = $('content');
    if (!content) return;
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

  function computeCurrentPosition() {
    const vpRect = $('viewport').getBoundingClientRect();
    const isScroll = state.settings.pageMode === 'scroll';
    const stageEl = $('stage');
    const stageLeft = stageEl ? stageEl.getBoundingClientRect().left : 0;
    const pageStart = state.pageIndex * state.colStep;
    const pageEnd = pageStart + Math.max(100, state.colStep - 4);
    let firstTextSeg = null;

    for (const seg of state.textMap) {
      const txt = seg.node.nodeValue || '';
      if (!/\S/.test(txt)) continue;
      if (!firstTextSeg) firstTextSeg = seg;
      const r = document.createRange();
      r.selectNodeContents(seg.node);
      const rects = r.getClientRects();
      if (isScroll) {
        for (let i = 0; i < rects.length; i++) {
          const rc = rects[i];
          if (rc.width <= 0 && rc.height <= 0) continue;
          if (rc.bottom >= vpRect.top + 8 && rc.top < vpRect.bottom) {
            const ctx = state.plainText.slice(seg.start, seg.start + 32).replace(/\s+/g, ' ').trim();
            return { offset: seg.start, context: ctx };
          }
        }
      } else {
        let firstRc = null;
        let hit = false;
        for (let i = 0; i < rects.length; i++) {
          const rc = rects[i];
          if (rc.width <= 0 && rc.height <= 0) continue;
          if (!firstRc) firstRc = rc;
          const localLeft = rc.left - stageLeft;
          const localRight = rc.right - stageLeft;
          if (localRight > pageStart + 2 && localLeft < pageEnd) {
            hit = true;
            break;
          }
        }
        if (hit && firstRc) {
          let offset = seg.start;
          if (firstRc.left - stageLeft < pageStart - 4) {
            offset = seg.start + findCharIndexAtColStart(seg.node, stageLeft, pageStart);
          }
          const ctx = state.plainText.slice(offset, offset + 32).replace(/\s+/g, ' ').trim();
          return { offset, context: ctx };
        }
      }
    }
    const fbOff = firstTextSeg ? firstTextSeg.start : 0;
    return { offset: fbOff, context: state.plainText.slice(fbOff, fbOff + 32).replace(/\s+/g, ' ').trim() };
  }

  function scheduleSaveProgress() {
    clearTimeout(saveTimer);
    saveTimer = setTimeout(flushProgressNow, 350);
  }

  function flushProgressNow() {
    if (!bridge || !bridge.saveProgress) return;
    const pos = computeCurrentPosition();
    const finished = state.chapterIndex >= Math.max(0, state.chapters.length - 1)
      && (state.settings.pageMode === 'scroll' || state.pageIndex >= state.totalPages - 1);
    bridge.saveProgress(currentChapterKey(), state.chapterIndex, pos.offset, pos.context, finished);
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

    const bookPct = Math.max(0, Math.min(100, Math.round((bookCurPage / Math.max(1, bookTotalPages)) * 100)));
    return { totalCh, chapIdx, chapPage, chapPages, bookCurPage, bookTotalPages, bookPct };
  }

  function updateStatusStrip() {
    const ch = state.chapters[state.chapterIndex];
    const chapTitle = (ch && ch.title) ? ch.title : `第 ${state.chapterIndex + 1} 章`;
    const st = computeBookPageStats();

    $('runningChap').textContent = chapTitle;
    $('chapSub').textContent = `${chapTitle} · 第 ${st.chapIdx + 1}/${st.totalCh} 章`;

    if (state.statusMode === 'book') {
      $('statusProg').textContent = `${st.bookCurPage}/${st.bookTotalPages}·${st.bookPct}%`;
    } else {
      $('statusProg').textContent = state.settings.pageMode !== 'scroll'
        ? `${st.chapIdx + 1}/${st.totalCh}章 ${st.chapPage}/${st.chapPages}页`
        : `${st.chapIdx + 1}/${st.totalCh}章`;
    }

    const isChapTop = state.settings.pageMode !== 'scroll'
      ? state.pageIndex === 0
      : $('viewport').scrollTop < 48;
    $('readerApp').classList.toggle('is-chap-top', isChapTop);

    $('statPct').textContent = `${st.bookPct}%`;
    $('statChapPos').textContent = `第 ${st.chapIdx + 1} / ${st.totalCh} 章`;

    const totalSec = state.bookReadingSec + state.activeSeconds;
    const mins = totalSec > 0 ? Math.max(1, Math.round(totalSec / 60)) : 0;
    $('statReadMin').textContent = `${mins} 分钟`;

    const activeAnnCnt = state.annotations.filter(a => !a.deleted).length;
    $('statAnnCount').textContent = `${activeAnnCnt} 条`;

    $('syncBtn').classList.toggle('is-online', !!state.online);
    $('syncText').textContent = state.online ? '同步' : '离线';
    $('quickSyncLabel').textContent = state.online ? '同步 Kindle' : '离线已暂存';
    $('jumpBackRow').hidden = !state.lastJumpFrom;

    syncSlidersToState();
  }

  function recordJumpOrigin() {
    state.lastJumpFrom = {
      chapterIndex: state.chapterIndex,
      progress: computeCurrentPosition()
    };
  }

  function openChapter(index, restoreProg, startAtEnd, turnDir) {
    if (!bridge || !bridge.loadChapter) return;
    const idx = Math.max(0, Math.min(Math.max(0, state.chapters.length - 1), index));
    const res = JSON.parse(bridge.loadChapter(idx));
    if (!res || !res.ok) {
      showToast((res && res.error) || '加载章节失败');
      return;
    }
    state.chapterIndex = res.index;
    state.pageIndex = 0;
    const chapTitle = res.title || `第 ${idx + 1} 章`;
    $('chapHead').textContent = chapTitle;
    $('content').innerHTML = res.html || '';
    stripDuplicateLeadingTitle(chapTitle);
    markSectionBreaks();
    $('viewport').scrollTop = 0;
    buildTextMap();
    applyAnnotationsToChapter();
    layoutPages();
    if (restoreProg) {
      initialRestoreAnchor = restoreProg;
      jumpToProgress(restoreProg);
    } else if (startAtEnd && state.settings.pageMode !== 'scroll') {
      initialRestoreAnchor = null;
      state.pageIndex = Math.max(0, state.totalPages - 1);
      setStageX(-state.pageIndex * state.colStep, false);
      scheduleSaveProgress();
    } else {
      initialRestoreAnchor = null;
      scheduleSaveProgress();
    }
    const stage = $('stage');
    const dir = turnDir || 0;
    const targetX = -state.pageIndex * state.colStep;
    const canSlide = !restoreProg
      && state.settings.pageMode === 'paged'
      && state.colStep > 0
      && ((dir > 0 && state.pageIndex === 0)
        || (dir < 0 && state.pageIndex === state.totalPages - 1));
    if (canSlide) {
      stage.classList.remove('is-entering');
      const startX = targetX + (dir > 0 ? state.colStep : -state.colStep);
      const mySeq = ++chapAnimSeq;
      setStageX(startX, false);
      requestAnimationFrame(() => {
        if (chapAnimSeq !== mySeq) return;
        setStageX(targetX, true);
      });
    } else {
      chapAnimSeq++;
      stage.classList.remove('is-entering');
      if (state.settings.pageMode !== 'curl') {
        void stage.offsetWidth;
        stage.classList.add('is-entering');
      }
    }
    updateStatusStrip();
  }

  function playCurlLeaf(dir) {
    const leaf = $('curlLeaf');
    if (!leaf) return;
    leaf.classList.remove('is-curl-next', 'is-curl-prev');
    void leaf.offsetWidth;
    leaf.classList.add(dir > 0 ? 'is-curl-next' : 'is-curl-prev');
  }

  function turnPage(dir) {
    touchActivity();
    initialRestoreAnchor = null;
    chapAnimSeq++;
    if (state.settings.pageMode === 'scroll') return;
    const isCurl = state.settings.pageMode === 'curl';
    const next = state.pageIndex + dir;
    if (next >= 0 && next < state.totalPages) {
      state.pageIndex = next;
      setStageX(-state.pageIndex * state.colStep, !isCurl);
      if (isCurl) playCurlLeaf(dir);
      updateStatusStrip();
      scheduleSaveProgress();
    } else if (dir > 0 && state.chapterIndex + 1 < state.chapters.length) {
      openChapter(state.chapterIndex + 1, null, false, 1);
      if (isCurl) playCurlLeaf(1);
    } else if (dir < 0 && state.chapterIndex > 0) {
      openChapter(state.chapterIndex - 1, null, true, -1);
      if (isCurl) playCurlLeaf(-1);
    } else {
      showToast(dir > 0 ? '已经是最后一页' : '已经是第一页');
    }
  }

  function setHud(open, panel) {
    state.hudOpen = open;
    $('topBar').classList.toggle('is-open', open);
    $('topBar').setAttribute('aria-hidden', String(!open));
    $('bottomHud').classList.toggle('is-open', open);
    $('bottomHud').setAttribute('aria-hidden', String(!open));
    if (open) {
      switchHudPanel(panel || state.activePanel || 'progress');
    }
    if (bridge && bridge.setHudVisible) bridge.setHudVisible(open);
  }

  function switchHudPanel(panel) {
    state.activePanel = panel;
    document.querySelectorAll('.rb-hud-panel').forEach(el => {
      const match = el.dataset.panel === panel;
      el.hidden = !match;
      el.classList.toggle('is-active', match);
    });
    document.querySelectorAll('.rb-dock-btn[data-panel]').forEach(btn => {
      btn.classList.toggle('is-active', btn.dataset.panel === panel);
    });
    requestAnimationFrame(syncSlidersToState);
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
      const btn = document.createElement('button');
      btn.type = 'button';
      const active = state.settings.fontFamily === f.name;
      btn.className = 'rb-font-item' + (active ? ' is-active' : '');
      const status = active ? '使用中' : (f.downloaded ? '已缓存' : (state.online ? '点击下载' : '需连 Kindle'));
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
        } else if (state.online && bridge && bridge.downloadKindleFont) {
          showToast('正在下载字体…');
          bridge.downloadKindleFont(f.name);
        } else {
          showToast('连接 Kindle 后可下载该字体');
        }
      };
      list.appendChild(btn);
    }
    $('curFontLabel').textContent = resolveFontDisplayName(state.settings.fontFamily);
  }

  function openDrawer(tab) {
    state.drawerTab = tab;
    $('tabTocBtn').classList.toggle('is-active', tab === 'toc');
    $('tabAnnBtn').classList.toggle('is-active', tab === 'ann');
    const list = $('drawerList');
    list.innerHTML = '';
    if (tab === 'toc') {
      let curEl = null;
      state.chapters.forEach((ch, idx) => {
        const btn = document.createElement('button');
        btn.type = 'button';
        const isCur = idx === state.chapterIndex;
        btn.className = 'rb-toc-row' + (isCur ? ' is-cur' : '');
        btn.textContent = ch.title || `第 ${idx + 1} 章`;
        if (isCur) curEl = btn;
        btn.onclick = () => {
          closeSheet('drawerSheet');
          if (idx !== state.chapterIndex) recordJumpOrigin();
          setHud(false);
          openChapter(idx, null);
        };
        list.appendChild(btn);
      });
      if (curEl) {
        requestAnimationFrame(() => {
          try { curEl.scrollIntoView({ block: 'center' }); } catch (_) {}
        });
      }
    } else {
      const active = state.annotations.filter(a => !a.deleted);
      if (!active.length) {
        const empty = document.createElement('div');
        empty.style.cssText = 'padding:40px 20px;text-align:center;color:var(--rb-muted);font-size:13.5px';
        empty.textContent = '暂无划线或想法，长按正文即可添加';
        list.appendChild(empty);
      } else {
        for (const a of active) {
          const btn = document.createElement('button');
          btn.type = 'button';
          btn.className = 'rb-ann-row';
          btn.innerHTML = `<div class="rb-ann-quote">${escHtml(a.quote || '')}</div>${a.note ? `<div class="rb-ann-note">${escHtml(a.note)}</div>` : ''}`;
          btn.onclick = () => {
            closeSheet('drawerSheet');
            recordJumpOrigin();
            setHud(false);
            const resolved = resolveAnnotationChapterIndex(a);
            const idx = resolved >= 0 ? resolved : state.chapterIndex;
            openChapter(idx, { offset: a.start || 0, context: a.quote || '', annId: a.id });
          };
          list.appendChild(btn);
        }
      }
    }
    openSheet('drawerSheet');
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
    const cx = Math.max(92, Math.min(vw - 92, (rect.left + rect.right) / 2));
    let top = rect.top - 52;
    if (top < 68) {
      top = Math.min(vh - 96, rect.bottom + 14);
    }
    bar.style.left = `${cx}px`;
    bar.style.top = `${Math.max(48, top)}px`;
    bar.classList.add('is-open');
    bar.setAttribute('aria-hidden', 'false');
  }

  function handleSelectionCheck() {
    const sel = window.getSelection();
    if (!sel || sel.isCollapsed || sel.rangeCount === 0) {
      hideSelectionBar();
      state.pendingSel = null;
      return;
    }
    const range = sel.getRangeAt(0);
    if (!$('content').contains(range.commonAncestorContainer)) {
      hideSelectionBar();
      return;
    }
    const quote = sel.toString().trim();
    if (!quote) {
      hideSelectionBar();
      return;
    }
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
    const raw = bridge.saveAnnotation(id, kind, chap, quote, noteText || '', start, end);
    const updated = JSON.parse(raw || '[]');
    state.annotations = updated;
    state.pendingSel = null;
    window.getSelection()?.removeAllRanges();
    hideSelectionBar();
    refreshChapterMarksInPlace();
    showToast(kind === 'note' ? '想法已保存' : '已划线');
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
        showToast('未在本章找到对应注释');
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
        showToast('未找到对应注释内容');
        return true;
      }
    }
    return false;
  }

  function escHtml(s) {
    return String(s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
  }

  // Touch & Tap gestures
  let touchStartX = 0, touchStartY = 0, touchTime = 0, draggingBright = false, brightStart = 0.5;
  let selActiveBeforeTap = false, selDismissedAt = 0;

  function hasActiveSelection() {
    const sel = window.getSelection();
    return !!(state.pendingSel || isSheetOpen('selBar') || (sel && !sel.isCollapsed));
  }

  function dismissActiveSelection(recordCooldown) {
    clearTimeout(selCheckTimer);
    state.pendingSel = null;
    selDismissedAt = recordCooldown ? Date.now() : 0;
    const sel = window.getSelection();
    if (sel && !sel.isCollapsed) sel.removeAllRanges();
    hideSelectionBar();
  }

  $('viewport').addEventListener('mousedown', () => {
    selActiveBeforeTap = hasActiveSelection();
  }, { passive: true });

  $('viewport').addEventListener('touchstart', (e) => {
    touchActivity();
    initialRestoreAnchor = null;
    selActiveBeforeTap = hasActiveSelection();
    if (e.touches.length !== 1) return;
    const t = e.touches[0];
    touchStartX = t.clientX;
    touchStartY = t.clientY;
    touchTime = Date.now();
    draggingBright = t.clientX < 36 && !selActiveBeforeTap;
    if (draggingBright && bridge && bridge.getBrightness) {
      brightStart = bridge.getBrightness();
      state.brightness = brightStart;
    }
  }, { passive: true });

  $('viewport').addEventListener('touchmove', (e) => {
    if (!draggingBright || e.touches.length !== 1) return;
    const dy = touchStartY - e.touches[0].clientY;
    if (Math.abs(dy) > 12 && bridge && bridge.setBrightness) {
      const next = Math.max(0.02, Math.min(1, brightStart + dy / 320));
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
    }
  }, { passive: true });

  $('viewport').addEventListener('touchend', (e) => {
    if (e.changedTouches.length !== 1) return;
    const sel = window.getSelection();
    if (selActiveBeforeTap) {
      dismissActiveSelection(true);
      return;
    }
    if (sel && !sel.isCollapsed) {
      setTimeout(handleSelectionCheck, 40);
      return;
    }
    const t = e.changedTouches[0];
    const dx = t.clientX - touchStartX;
    const dy = t.clientY - touchStartY;
    const dt = Date.now() - touchTime;
    if (state.settings.pageMode !== 'scroll' && Math.abs(dx) > 42 && Math.abs(dx) > Math.abs(dy) * 1.4 && dt < 500) {
      turnPage(dx < 0 ? 1 : -1);
    }
  }, { passive: true });

  $('viewport').addEventListener('click', (e) => {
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
    const w = $('viewport').clientWidth;
    const x = e.clientX;
    if (state.hudOpen) {
      setHud(false);
      return;
    }
    if (state.settings.pageMode !== 'scroll') {
      if (x < w * 0.3) { turnPage(state.settings.tapLeftNext ? 1 : -1); return; }
      if (x > w * 0.7) { turnPage(1); return; }
    }
    setHud(true, state.activePanel);
  });

  $('viewport').addEventListener('scroll', () => {
    touchActivity();
    if (state.settings.pageMode === 'scroll') {
      updateStatusStrip();
      scheduleSaveProgress();
    }
  }, { passive: true });

  document.addEventListener('selectionchange', () => {
    clearTimeout(selCheckTimer);
    selCheckTimer = setTimeout(handleSelectionCheck, 50);
  });

  // Top & Dock controls
  const statusRightBtn = $('statusRight');
  if (statusRightBtn) {
    statusRightBtn.addEventListener('touchstart', (e) => e.stopPropagation(), { passive: true });
    statusRightBtn.addEventListener('touchend', (e) => e.stopPropagation(), { passive: true });
    statusRightBtn.addEventListener('click', (e) => {
      e.stopPropagation();
      touchActivity();
      state.statusMode = state.statusMode === 'chapter' ? 'book' : 'chapter';
      try { localStorage.setItem('rb_status_mode', state.statusMode); } catch (_) {}
      updateStatusStrip();
    });
  }

  $('backBtn').onclick = () => {
    flushProgressNow();
    if (bridge && bridge.recordReadingSeconds && state.activeSeconds > 0) {
      bridge.recordReadingSeconds(state.activeSeconds);
      state.activeSeconds = 0;
    }
    if (bridge && bridge.closeReader) bridge.closeReader();
  };

  function triggerSyncNow() {
    flushProgressNow();
    if (bridge && bridge.recordReadingSeconds && state.activeSeconds > 0) {
      bridge.recordReadingSeconds(state.activeSeconds);
      state.bookReadingSec += state.activeSeconds;
      state.activeSeconds = 0;
    }
    if (bridge && bridge.syncNow) {
      showToast('正在与 Kindle 同步…');
      bridge.syncNow('');
    }
  }
  $('syncBtn').onclick = triggerSyncNow;
  $('quickSyncBtn').onclick = triggerSyncNow;

  $('statNotesBtn').onclick = () => openDrawer('ann');
  $('dockTocBtn').onclick = () => openDrawer('toc');
  document.querySelectorAll('.rb-dock-btn[data-panel]').forEach(btn => {
    btn.onclick = () => switchHudPanel(btn.dataset.panel);
  });

  $('hudPrevBtn').onclick = () => {
    if (state.chapterIndex > 0) openChapter(state.chapterIndex - 1, null);
  };
  $('hudNextBtn').onclick = () => {
    if (state.chapterIndex + 1 < state.chapters.length) openChapter(state.chapterIndex + 1, null);
  };
  $('prevChapBtn').onclick = () => openChapter(state.chapterIndex - 1, null);
  $('nextChapBtn').onclick = () => openChapter(state.chapterIndex + 1, null);
  $('jumpBackBtn').onclick = () => {
    if (!state.lastJumpFrom) return;
    const target = state.lastJumpFrom;
    state.lastJumpFrom = null;
    openChapter(target.chapterIndex, target.progress);
  };

  // Capsule Sliders
  let lastDragChapIdx = -1;
  bindCapsuleSlider('chapTrack', {
    onInput: (ratio) => {
      const total = Math.max(1, state.chapters.length);
      const idx = Math.round(ratio * (total - 1));
      if (lastDragChapIdx !== idx) {
        lastDragChapIdx = idx;
        triggerHapticTick();
      }
      setCapsuleVisual('chapTrack', 'chapFill', 'chapThumb', ratio, '');
      const ch = state.chapters[idx];
      $('progPreview').textContent = (ch && ch.title) ? ch.title : `第 ${idx + 1} 章`;
      $('progPreview').hidden = false;
    },
    onCommit: (ratio) => {
      lastDragChapIdx = -1;
      $('progPreview').hidden = true;
      const total = Math.max(1, state.chapters.length);
      const idx = Math.round(ratio * (total - 1));
      if (idx !== state.chapterIndex) {
        recordJumpOrigin();
        openChapter(idx, null);
      }
    }
  });

  let lastBrightBucket = -1;
  bindCapsuleSlider('brightTrack', {
    onInput: (ratio) => {
      const next = Math.max(0.02, Math.min(1, 0.02 + ratio * 0.98));
      const bucket = Math.round(next * 20);
      if (lastBrightBucket !== bucket) {
        lastBrightBucket = bucket;
        triggerHapticTick();
      }
      state.brightness = next;
      if (bridge && bridge.setBrightness) bridge.setBrightness(next);
      syncSlidersToState();
    },
    onCommit: () => { lastBrightBucket = -1; }
  });

  bindCapsuleSlider('fontTrack', {
    pad: 22,
    onInput: (ratio) => {
      const next = Math.round(13 + ratio * (30 - 13));
      if (next !== state.settings.fontSize) {
        state.settings.fontSize = next;
        triggerHapticTick();
        applySettingsToDom();
      }
    },
    onCommit: () => persistSettings(),
    onStep: (delta) => {
      const next = Math.max(13, Math.min(30, state.settings.fontSize + delta));
      if (next !== state.settings.fontSize) {
        state.settings.fontSize = next;
        triggerHapticTick();
        persistSettings();
      }
    }
  });

  bindCapsuleSlider('mgTrack', {
    pad: 20,
    onInput: (ratio) => {
      const next = Math.round((12 + ratio * (40 - 12)) / 2) * 2;
      if (next !== state.settings.marginH) {
        state.settings.marginH = next;
        triggerHapticTick();
        applySettingsToDom();
      }
    },
    onCommit: () => persistSettings(),
    onStep: (delta) => {
      const next = Math.max(12, Math.min(40, state.settings.marginH + delta * 2));
      if (next !== state.settings.marginH) {
        state.settings.marginH = next;
        triggerHapticTick();
        persistSettings();
      }
    }
  });

  bindCapsuleSlider('lhTrack', {
    pad: 20,
    onInput: (ratio) => {
      const next = Number((Math.round((1.4 + ratio * (2.4 - 1.4)) / 0.05) * 0.05).toFixed(2));
      if (next !== state.settings.lineHeight) {
        state.settings.lineHeight = next;
        triggerHapticTick();
        applySettingsToDom();
      }
    },
    onCommit: () => persistSettings(),
    onStep: (delta) => {
      const next = Math.max(1.4, Math.min(2.4, Number((state.settings.lineHeight + delta * 0.08).toFixed(2))));
      if (next !== state.settings.lineHeight) {
        state.settings.lineHeight = next;
        triggerHapticTick();
        persistSettings();
      }
    }
  });

  // Appearance & Typography controls
  document.querySelectorAll('#themeSwatches .rb-theme-card').forEach(btn => {
    btn.onclick = () => { state.settings.theme = btn.dataset.themeVal; persistSettings(); };
  });
  document.querySelectorAll('#paperSwatches .rb-paper-chip').forEach(btn => {
    btn.onclick = () => { state.settings.paperStyle = btn.dataset.paperVal; persistSettings(); };
  });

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
    openSheet('moreSheet');
  };
  document.querySelectorAll('#pageModeSeg button').forEach(btn => {
    btn.onclick = () => {
      const m = btn.dataset.mode;
      state.settings.pageMode = (m === 'scroll' || m === 'curl') ? m : 'paged';
      persistSettings();
    };
  });
  $('volTurnSwitch').onclick = () => { state.settings.volumeTurn = !state.settings.volumeTurn; persistSettings(); };
  $('keepScreenSwitch').onclick = () => { state.settings.keepScreenOn = !state.settings.keepScreenOn; persistSettings(); };
  $('tapLeftNextSwitch').onclick = () => { state.settings.tapLeftNext = !state.settings.tapLeftNext; persistSettings(); };

  // Drawer & Modal controls
  $('tabTocBtn').onclick = () => openDrawer('toc');
  $('tabAnnBtn').onclick = () => openDrawer('ann');
  document.querySelectorAll('[data-close]').forEach(btn => {
    btn.onclick = () => closeSheet(btn.dataset.close);
  });
  document.querySelectorAll('.rb-sheet-backdrop').forEach(bd => {
    bd.addEventListener('click', (e) => {
      if (e.target === bd && bd.id !== 'conflictModal') closeSheet(bd.id);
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
  $('selCopyBtn').onclick = () => {
    if (state.pendingSel && state.pendingSel.quote) {
      const text = state.pendingSel.quote;
      let copied = false;
      if (bridge && bridge.copyText) {
        try { copied = !!bridge.copyText(text); } catch (_) {}
      }
      if (!copied && navigator.clipboard) {
        navigator.clipboard.writeText(text).catch(() => {});
      }
      showToast('已复制');
    }
    state.pendingSel = null;
    window.getSelection()?.removeAllRanges();
    hideSelectionBar();
  };
  $('noteSaveBtn').onclick = () => {
    const note = $('noteTextarea').value.trim();
    const kind = note ? 'note' : 'highlight';
    const targetId = state.editingAnnId;
    const draft = state.draftNoteTarget;
    closeSheet('noteModal');
    saveSelectedAnnotation(kind, note, targetId, draft);
  };
  $('noteDeleteBtn').onclick = () => {
    if (!state.editingAnnId || !bridge || !bridge.deleteAnnotation) return;
    const updated = JSON.parse(bridge.deleteAnnotation(state.editingAnnId));
    state.annotations = updated;
    closeSheet('noteModal');
    refreshChapterMarksInPlace();
  };

  $('chooseLocalBtn').onclick = () => { closeSheet('conflictModal'); bridge && bridge.syncNow('local'); };
  $('chooseRemoteBtn').onclick = () => { closeSheet('conflictModal'); bridge && bridge.syncNow('remote'); };

  // Native callbacks
  window.onBoxReaderVolumeKey = (dir) => {
    turnPage(dir === 'prev' ? -1 : 1);
  };
  window.onBoxReaderBack = () => {
    if (isSheetOpen('footnoteSheet')) { closeSheet('footnoteSheet'); return; }
    if (isSheetOpen('fontSheet')) { closeSheet('fontSheet'); return; }
    if (isSheetOpen('moreSheet')) { closeSheet('moreSheet'); return; }
    if (isSheetOpen('drawerSheet')) { closeSheet('drawerSheet'); return; }
    if (isSheetOpen('noteModal')) { closeSheet('noteModal'); return; }
    if (state.hudOpen) { setHud(false); return; }
    $('backBtn').click();
  };
  window.onBoxReaderFlush = () => {
    flushProgressNow();
    if (bridge && bridge.recordReadingSeconds && state.activeSeconds > 0) {
      bridge.recordReadingSeconds(state.activeSeconds);
      state.bookReadingSec += state.activeSeconds;
      state.activeSeconds = 0;
    }
  };
  window.onBoxReaderFontsLoaded = (fonts) => {
    renderFontList(fonts);
  };
  window.onBoxReaderFontReady = (name, ok) => {
    if (ok) {
      state.settings.fontFamily = name;
      for (const f of state.fonts) if (f.name === name) f.downloaded = true;
      persistSettings();
      renderFontList();
      showToast('字体已下载并应用');
    } else {
      showToast('字体下载失败');
    }
  };
  window.onBoxReaderSyncResult = (res) => {
    if (!res) return;
    if (res.conflict) {
      $('conflictLocalInfo').textContent = `${res.conflict.localChapterTitle || '本地'} · ${res.conflict.localPct}%`;
      $('conflictRemoteInfo').textContent = `${res.conflict.remoteChapterTitle || 'Kindle'} · ${res.conflict.remotePct}%`;
      openSheet('conflictModal');
      return;
    }
    if (res.ok) {
      if (Array.isArray(res.annotations)) state.annotations = res.annotations;
      if (res.progress) {
        state.progress = res.progress;
        openChapter(res.progress.chapterIndex || 0, res.progress);
      }
      showToast(res.readingTimeDeltaSec > 0 ? `已同步（+${Math.ceil(res.readingTimeDeltaSec / 60)} 分钟时长）` : '已与 Kindle 同步');
    } else {
      showToast(res.message || '同步未完成');
    }
  };

  setInterval(() => {
    updateClock();
    if (bridge && bridge.getDeviceStatus) {
      try { updateDeviceStatus(JSON.parse(bridge.getDeviceStatus())); } catch (_) {}
    }
    if (!document.hidden && Date.now() - state.lastActivityMs < 60000) {
      state.activeSeconds += 5;
      if (state.activeSeconds >= 30 && bridge && bridge.recordReadingSeconds) {
        bridge.recordReadingSeconds(state.activeSeconds);
        state.bookReadingSec += state.activeSeconds;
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

  window.addEventListener('resize', () => {
    const anchor = initialRestoreAnchor || computeCurrentPosition();
    layoutPages();
    if (anchor && (anchor.offset > 0 || anchor.context)) {
      jumpToProgress(anchor);
    }
    syncSlidersToState();
  });

  // Bootstrap
  updateClock();
  if (bridge && bridge.getInitData) {
    const init = JSON.parse(bridge.getInitData());
    if (init && init.ok) {
      state.bookId = init.bookId;
      state.name = init.name;
      state.author = init.author;
      state.format = init.format;
      state.online = !!init.online;
      state.chapters = init.chapters || [];
      state.progress = init.progress || state.progress;
      state.annotations = init.annotations || [];
      state.fonts = init.fonts || [];
      state.bookReadingSec = Number(init.bookReadingSec || 0);
      if (typeof init.brightness === 'number' && init.brightness >= 0) {
        state.brightness = init.brightness;
      }
      if (init.deviceStatus) {
        updateDeviceStatus(init.deviceStatus);
      }
      if (typeof init.safeTopDp === 'number') {
        document.documentElement.style.setProperty('--rb-safe-top', init.safeTopDp + 'px');
      }
      if (typeof init.safeBottomDp === 'number') {
        document.documentElement.style.setProperty('--rb-safe-bottom', init.safeBottomDp + 'px');
      }
      state.settings = { ...state.settings, ...(init.settings || {}) };
      $('bookTitle').textContent = state.name || '阅读';
      applySettingsToDom();
      openChapter(state.progress.chapterIndex || 0, state.progress);
      if (document.fonts && document.fonts.ready) {
        document.fonts.ready.then(() => {
          if (!initialRestoreAnchor) return;
          layoutPages();
          jumpToProgress(initialRestoreAnchor);
        });
      }
    }
  }
})();
