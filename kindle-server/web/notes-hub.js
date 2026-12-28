/* All-Shelf Notes & Highlights Hub + Single-Quote Share Card Generator */
let _notesHubLock = null;
let displayedNotesHub;
let _notesPageItems = [];

const NOTES_KIND_LABELS = { all: '全部', note: '笔记', highlight: '划线' };

function normalizeNotesPageSize(v) {
  if (v === null || v === undefined || v === '') return 10;
  const n = Number(v);
  return [10, 20, 50, 0].includes(n) ? n : 10;
}

S.notesPage = 1;
S.notesPageSize = normalizeNotesPageSize(localStorage.getItem('kd_notes_page_size'));

if (typeof setCSelectOptions === 'function') {
  setCSelectOptions('notesPageSize', [
    { value: '10', label: '10 条/页' },
    { value: '20', label: '20 条/页' },
    { value: '50', label: '50 条/页' },
    { value: '0', label: '全部' }
  ], String(S.notesPageSize), onNotesPageSizeChange);
}

async function loadAllNotesHub(force) {
  if (!S.authenticated) return;
  if (_notesHubLock && !force) return;
  if (S.notesHub && !force) {
    if (displayedNotesHub !== S.notesHub) renderNotesHub();
    return;
  }
  const request = _notesHubLock = fetch('/api/annotations', { cache: 'no-store' });
  const listEl = document.getElementById('notesHubList');
  if (listEl && !S.notesHub) {
    listEl.innerHTML = '<div class="empty">正在汇总全书架笔记…</div>';
  }
  try {
    const r = await request;
    if (request !== _notesHubLock) return;
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (request !== _notesHubLock) return;
    if (!r.ok || !d.ok) throw new Error(d.error || '加载全书架笔记失败');
    S.notesHub = d;
    renderNotesHub();
    return true;
  } catch (e) {
    if (request === _notesHubLock && listEl && !S.notesHub) listEl.innerHTML = `<div class="empty">${esc(e.message || '加载失败')}</div>`;
  } finally {
    if (request === _notesHubLock) _notesHubLock = null;
  }
}

let notesKindMotion;
navReducedMotion.addEventListener?.('change', () => notesKindMotion?.cancel());

function closeNotesFilterMenu() {
  const root = document.getElementById('notesBook');
  const btn = document.getElementById('notesBookBtn');
  root?.classList.remove('is-open');
  btn?.setAttribute('aria-expanded', 'false');
  if (btn && document.activeElement === btn) btn.blur();
}

let _notesSearchTimer = 0;

function setNotesKindFilter(kind) {
  const nextKind = NOTES_KIND_LABELS[kind] ? kind : 'all';
  const prevKind = NOTES_KIND_LABELS[S.notesKind] ? S.notesKind : 'all';
  closeNotesFilterMenu();
  if (prevKind === nextKind) return;
  notesKindMotion?.cancel();
  S.notesKind = nextKind;
  S.notesPage = 1;
  renderNotesHub();
  const list = document.getElementById('notesHubList');
  if (!navReducedMotion.matches && !document.hidden && list?.animate) {
    notesKindMotion = list.animate([
      { opacity: 0.35 },
      { opacity: 1 }
    ], { duration: 160, easing: 'ease-out' });
  }
}

function pickNotesBookFilter(idx) {
  const st = CSEL.notesBook;
  if (!st || !st.options[idx]) return;
  const nextVal = st.options[idx].value;
  st.value = nextVal;
  closeNotesFilterMenu();
  if (S.notesBookId === nextVal) return;
  S.notesBookId = nextVal;
  S.notesPage = 1;
  renderNotesHub();
}

function onNotesSearchInput() {
  syncClearBtn('notesSearch', 'notesSearchClear');
  S.notesPage = 1;
  clearTimeout(_notesSearchTimer);
  if ((S.notesHub?.items?.length || 0) > 200) {
    _notesSearchTimer = setTimeout(() => {
      _notesSearchTimer = 0;
      renderNotesHub();
    }, 120);
  } else {
    renderNotesHub();
  }
}

function clearNotesSearch() {
  const inp = document.getElementById('notesSearch');
  if (!inp) return;
  clearTimeout(_notesSearchTimer);
  _notesSearchTimer = 0;
  inp.value = '';
  syncClearBtn('notesSearch', 'notesSearchClear');
  S.notesPage = 1;
  renderNotesHub();
  inp.focus();
}

function selectNotesBookFilter(bookId) {
  S.notesBookId = bookId;
  S.notesPage = 1;
  renderNotesHub();
}

function onNotesPageSizeChange(val) {
  const raw = (val !== undefined && val !== null) ? val : getCSelectValue('notesPageSize');
  S.notesPageSize = normalizeNotesPageSize(raw);
  localStorage.setItem('kd_notes_page_size', String(S.notesPageSize));
  S.notesPage = 1;
  renderNotesHub();
}

function getFilteredNotesItems() {
  const hub = S.notesHub;
  if (!hub) return { items: [], matches: [], filtered: [] };
  const items = (hub.items || []).filter(it => it.kind === 'note' || it.kind === 'highlight');
  const q = (document.getElementById('notesSearch')?.value || '').trim().toLowerCase();
  const matches = items.filter(it => {
    if (S.notesBookId && it.bookId !== S.notesBookId) return false;
    if (!q) return true;
    return (it.bookName || '').toLowerCase().includes(q)
      || (it.author || '').toLowerCase().includes(q)
      || (it.chapterTitle || '').toLowerCase().includes(q)
      || (it.quote || '').toLowerCase().includes(q)
      || (it.note || '').toLowerCase().includes(q);
  });
  const kind = NOTES_KIND_LABELS[S.notesKind] ? S.notesKind : 'all';
  const filtered = kind === 'all' ? matches : matches.filter(it => it.kind === kind);
  return { items, matches, filtered };
}

function setNotesPage(delta) {
  const { filtered } = getFilteredNotesItems();
  const totalPages = S.notesPageSize > 0 ? Math.max(1, Math.ceil(filtered.length / S.notesPageSize)) : 1;
  const next = Math.max(1, Math.min(totalPages, S.notesPage + delta));
  if (next === S.notesPage) return;
  S.notesPage = next;
  renderNotesHub();
  document.getElementById('view1')?.scrollIntoView({ behavior: 'smooth', block: 'start' });
}

function buildNotesFilterMenuHtml(opts) {
  const kindSection = `<div class="dtune-sec-title">标注类型</div>
    <div class="dtune-fmt-grid notes-kind-grid" id="notesKindSeg" role="group" aria-label="标注类型">
      <button type="button" class="dtune-fmt-pill" data-kind="all" aria-pressed="true" onclick="setNotesKindFilter('all')">全部<span id="notesAllCnt">0</span></button>
      <button type="button" class="dtune-fmt-pill" data-kind="note" aria-pressed="false" onclick="setNotesKindFilter('note')">笔记<span id="notesOnlyCnt">0</span></button>
      <button type="button" class="dtune-fmt-pill" data-kind="highlight" aria-pressed="false" onclick="setNotesKindFilter('highlight')">划线<span id="hlOnlyCnt">0</span></button>
    </div>`;
  if (opts.length <= 2) return kindSection;
  const bookRows = opts.map((o, idx) =>
    `<button type="button" class="csel-opt${o.value === S.notesBookId ? ' is-active' : ''}" onclick="pickNotesBookFilter(${idx})"><span class="csel-opt-t">${esc(o.label)}</span><span class="notes-book-cnt">${o.count}</span>${CSEL_CHECK_SVG}</button>`
  ).join('');
  return `${kindSection}<div class="dtune-sep"></div><div class="dtune-sec-title">按书籍筛选</div><div class="notes-book-scroll">${bookRows}</div>`;
}

function renderNotesHub() {
  const hub = S.notesHub;
  if (!hub) return;

  const books = (hub.books || []).filter(b => b.notes || b.highlights);
  if (books.length < 2 || !books.some(b => b.bookId === S.notesBookId)) S.notesBookId = '';
  const totalCnt = books.reduce((sum, b) => sum + (b.notes || 0) + (b.highlights || 0), 0);
  const opts = [
    { value: '', label: '全部', count: totalCnt },
    ...books.map(b => ({
      value: b.bookId,
      label: b.bookName || b.bookId,
      count: (b.notes || 0) + (b.highlights || 0)
    }))
  ];
  CSEL.notesBook = { options: opts, value: S.notesBookId, onChange: selectNotesBookFilter };

  const menu = document.getElementById('notesBookMenu');
  if (menu && (displayedNotesHub !== hub || !document.getElementById('notesKindSeg'))) {
    menu.innerHTML = buildNotesFilterMenuHtml(opts);
    displayedNotesHub = hub;
  }

  const root = document.getElementById('notesBook');
  if (root) root.hidden = false;

  const kind = NOTES_KIND_LABELS[S.notesKind] ? S.notesKind : 'all';
  const { items, matches, filtered } = getFilteredNotesItems();
  const notesCnt = matches.filter(it => it.kind === 'note').length;
  const tabCntEl = document.getElementById('notesTabCount');
  if (tabCntEl) tabCntEl.textContent = items.length;
  const allCntEl = document.getElementById('notesAllCnt');
  const noteCntEl = document.getElementById('notesOnlyCnt');
  const hlCntEl = document.getElementById('hlOnlyCnt');
  if (allCntEl) allCntEl.textContent = matches.length;
  if (noteCntEl) noteCntEl.textContent = notesCnt;
  if (hlCntEl) hlCntEl.textContent = matches.length - notesCnt;

  document.querySelectorAll('#notesKindSeg button[data-kind]').forEach(btn => {
    const active = btn.dataset.kind === kind;
    btn.classList.toggle('is-active', active);
    btn.setAttribute('aria-pressed', String(active));
  });
  if (menu) {
    menu.querySelectorAll('.notes-book-scroll .csel-opt').forEach((btn, idx) => {
      btn.classList.toggle('is-active', opts[idx]?.value === S.notesBookId);
    });
  }

  const activeBook = opts.find(o => o.value === S.notesBookId);
  const bookLabel = S.notesBookId && activeBook ? activeBook.label : '';
  const kindLabel = kind !== 'all' ? NOTES_KIND_LABELS[kind] : '';
  const lbl = document.getElementById('notesBookLabel');
  if (lbl) {
    lbl.textContent = (bookLabel && kindLabel) ? `${bookLabel}·${kindLabel}` : (bookLabel || kindLabel || '全部');
  }

  const expBtn = document.getElementById('notesExportBtn');
  const idsParam = S.notesBookId ? `&ids=${encodeURIComponent(S.notesBookId)}` : '';
  if (items.length) expBtn.href = `/api/annotations?format=md${idsParam}`;
  else expBtn.removeAttribute('href');
  expBtn.title = S.notesBookId ? '导出本书全部笔记和划线' : '导出全书架笔记和划线';
  expBtn.setAttribute('aria-disabled', String(!items.length));

  const listEl = document.getElementById('notesHubList');
  const pager = document.getElementById('notesPager');
  if (!listEl) return;
  if (!items.length) {
    _notesPageItems = [];
    listEl.innerHTML = '<div class="empty">书架中暂无划线或笔记</div>';
    if (pager) pager.style.display = 'none';
    return;
  }

  if (!filtered.length) {
    _notesPageItems = [];
    listEl.innerHTML = '<div class="empty">没有符合检索条件的划线或笔记</div>';
    if (pager) pager.style.display = 'none';
    return;
  }

  const totalPages = S.notesPageSize > 0 ? Math.max(1, Math.ceil(filtered.length / S.notesPageSize)) : 1;
  if (S.notesPage > totalPages) S.notesPage = totalPages;
  if (S.notesPage < 1) S.notesPage = 1;
  const start = S.notesPageSize > 0 ? (S.notesPage - 1) * S.notesPageSize : 0;
  const pageItems = S.notesPageSize > 0 ? filtered.slice(start, start + S.notesPageSize) : filtered;
  _notesPageItems = pageItems;

  if (pager) {
    if (filtered.length > 10) {
      pager.style.display = 'flex';
      document.getElementById('notesPageInfo').textContent = `${S.notesPage} / ${totalPages}`;
      document.getElementById('notesPrevBtn').disabled = S.notesPage <= 1;
      document.getElementById('notesNextBtn').disabled = S.notesPage >= totalPages;
    } else {
      pager.style.display = 'none';
    }
  }

  listEl.innerHTML = pageItems.map((it, idx) => {
    const loc = it.chapterTitle || (it.page > 0 ? `第 ${it.page} 页` : '');
    const title = it.bookName || it.bookId;
    const mark = it.quote ? '<span class="notes-hub-mark" aria-hidden="true">“</span>' : '';
    const quote = it.quote ? `<blockquote class="notes-hub-quote">${esc(it.quote)}</blockquote>` : '';
    const note = it.note ? `<div class="notes-hub-note">
      <svg class="ic ic-sm" viewBox="0 0 24 24" aria-label="笔记" role="img"><path d="M4 16 16.5 3.5a2.8 2.8 0 0 1 4 4L8 20l-5 1zM14 6l4 4M13 21h8"/></svg>
      <span>${esc(it.note)}</span></div>` : '';
    return `<article class="notes-hub-card" aria-label="${it.kind === 'note' ? '笔记' : '划线'}">
      ${mark}${quote}${note}
      <div class="notes-hub-foot">
        <button type="button" class="notes-hub-book-btn" data-book-id="${esc(it.bookId)}" onclick="openBookInShelfById(this.dataset.bookId)" title="在书架查看《${esc(title)}》">
          <svg class="ic ic-sm" viewBox="0 0 24 24" aria-hidden="true"><path d="M12 6C9 4 6 4 2 5v14q5-2 10 1 5-3 10-1V5q-6-1.5-10 1v14"/></svg>
          <span class="notes-hub-title">${esc(title)}</span>
          ${loc ? `<span aria-hidden="true">·</span><span class="notes-hub-loc">${esc(loc)}</span>` : ''}
          <svg class="ic ic-xs" viewBox="0 0 24 24" aria-hidden="true"><polyline points="9 18 15 12 9 6"/></svg>
        </button>
        <button type="button" class="notes-hub-share-btn" onclick="openQuoteCardModal(${idx})" aria-label="制作书摘卡片">
          <svg class="ic ic-xs" viewBox="0 0 24 24" aria-hidden="true"><rect x="3" y="4" width="18" height="16" rx="3.5"/><path d="M7.5 10h6M7.5 14h9"/><path d="M16.5 7.5v3M15 9h3"/></svg>
          <span>制卡</span>
        </button>
      </div>
    </article>`;
  }).join('');
}

/* =========================================================================
 * Single-Quote Share Card Generator (1080px Canvas, 4 Templates)
 * ========================================================================= */
const QC_STYLES = ['paper', 'receipt', 'ambient', 'dark'];
const QC_SANS = '-apple-system, BlinkMacSystemFont, "PingFang SC", "Microsoft YaHei", "Noto Sans CJK SC", sans-serif';
const QC_SERIF = '"Songti SC", "STSong", "Noto Serif SC", "Source Han Serif SC", "SimSun", Georgia, serif';
const QC_NO_LINE_START = new Set(Array.from('，。！？；：、》」】）’”.,!?;:)]}'));

let _qcStyle = 'paper';
try {
  const saved = localStorage.getItem('kd_quote_card_style');
  if (QC_STYLES.includes(saved)) _qcStyle = saved;
} catch {}
let _qcItem = null;
let _qcShowNote = true;
let _qcShowCover = true;
let _qcTypewriterState = 'idle';
let _qcTypewriterPromise = null;
const _qcCoverCache = Object.create(null);

function qcTypewriterFont() {
  if (_qcTypewriterState === 'ready') return '"ReceiptTypewriter", ui-monospace, Menlo, monospace';
  return 'ui-monospace, "SF Mono", Menlo, monospace';
}

function ensureQuoteTypewriterFont() {
  if (_qcTypewriterState === 'ready') return Promise.resolve();
  if (_qcTypewriterPromise) return _qcTypewriterPromise;
  if (typeof FontFace !== 'function' || !document.fonts) {
    _qcTypewriterState = 'err';
    return Promise.resolve();
  }
  const existing = [...document.fonts].find(f => f.family.replace(/['"]/g, '') === 'ReceiptTypewriter' && f.status === 'loaded');
  if (existing) {
    _qcTypewriterState = 'ready';
    return Promise.resolve();
  }
  _qcTypewriterState = 'loading';
  const ff = new FontFace('ReceiptTypewriter', 'url("/assets/receipt-typewriter.woff2")');
  _qcTypewriterPromise = ff.load().then(loaded => {
    document.fonts.add(loaded);
    _qcTypewriterState = 'ready';
    if (document.getElementById('quoteCardModal')?.classList.contains('is-open')) renderQuoteCard();
  }).catch(() => {
    _qcTypewriterState = 'err';
  });
  return _qcTypewriterPromise;
}

function getQcCoverCached(coverFile) {
  if (!coverFile) return null;
  const cached = _qcCoverCache[coverFile];
  if (cached) return cached.status === 'ok' ? cached.img : null;
  const img = new Image();
  img.crossOrigin = 'anonymous';
  _qcCoverCache[coverFile] = { status: 'loading', img };
  img.onload = () => {
    _qcCoverCache[coverFile].status = 'ok';
    if (document.getElementById('quoteCardModal')?.classList.contains('is-open')) renderQuoteCard();
  };
  img.onerror = () => {
    _qcCoverCache[coverFile].status = 'err';
  };
  img.src = '/api/shelf/cover?file=' + encodeURIComponent(coverFile);
  return null;
}

function qcFormatToday(sep = '.') {
  const now = new Date();
  const y = now.getFullYear();
  const m = String(now.getMonth() + 1).padStart(2, '0');
  const d = String(now.getDate()).padStart(2, '0');
  return `${y}${sep}${m}${sep}${d}`;
}

function qcRoundRectPath(ctx, x, y, w, h, r) {
  const rad = Math.max(0, Math.min(r, w / 2, h / 2));
  ctx.beginPath();
  ctx.moveTo(x + rad, y);
  ctx.lineTo(x + w - rad, y);
  ctx.quadraticCurveTo(x + w, y, x + w, y + rad);
  ctx.lineTo(x + w, y + h - rad);
  ctx.quadraticCurveTo(x + w, y + h, x + w - rad, y + h);
  ctx.lineTo(x + rad, y + h);
  ctx.quadraticCurveTo(x, y + h, x, y + h - rad);
  ctx.lineTo(x, y + rad);
  ctx.quadraticCurveTo(x, y, x + rad, y);
  ctx.closePath();
}

function qcFillRoundRect(ctx, x, y, w, h, r, fill, stroke, strokeWidth = 2) {
  qcRoundRectPath(ctx, x, y, w, h, r);
  if (fill) {
    ctx.fillStyle = fill;
    ctx.fill();
  }
  if (stroke) {
    ctx.strokeStyle = stroke;
    ctx.lineWidth = strokeWidth;
    ctx.stroke();
  }
}

function qcDrawRule(ctx, x1, y, x2, color, width = 2) {
  ctx.beginPath();
  ctx.moveTo(x1, y);
  ctx.lineTo(x2, y);
  ctx.strokeStyle = color;
  ctx.lineWidth = width;
  ctx.stroke();
}

function qcWrapLines(ctx, text, maxW, maxLines = 0) {
  const paragraphs = String(text || '').replace(/\r\n/g, '\n').split('\n');
  const lines = [];
  for (let p = 0; p < paragraphs.length; p++) {
    const para = paragraphs[p];
    if (!para) {
      if (lines.length && p < paragraphs.length - 1) lines.push('');
      continue;
    }
    const chars = Array.from(para);
    let line = '';
    for (let i = 0; i < chars.length; i++) {
      const ch = chars[i];
      const test = line + ch;
      if (line && ctx.measureText(test).width > maxW) {
        if (QC_NO_LINE_START.has(ch) && Array.from(line).length > 1) {
          lines.push(test);
          line = '';
        } else {
          lines.push(line);
          line = ch;
        }
        if (maxLines && lines.length >= maxLines) {
          let last = lines[lines.length - 1];
          while (last.length > 1 && ctx.measureText(last + '…').width > maxW) last = last.slice(0, -1);
          lines[lines.length - 1] = last + '…';
          return lines;
        }
      } else {
        line = test;
      }
    }
    if (line) {
      lines.push(line);
      if (maxLines && lines.length >= maxLines) {
        if (p < paragraphs.length - 1) {
          let last = lines[lines.length - 1];
          while (last.length > 1 && ctx.measureText(last + '…').width > maxW) last = last.slice(0, -1);
          lines[lines.length - 1] = last + '…';
        }
        return lines;
      }
    }
  }
  return lines.length ? lines : [''];
}

function qcLayoutBody(ctx, text, maxW, fontFamily, fontWeight, sizes) {
  for (let i = 0; i < sizes.length; i++) {
    const size = sizes[i];
    ctx.font = `${fontWeight} ${size}px ${fontFamily}`;
    const lines = qcWrapLines(ctx, text, maxW);
    const lastLen = lines.length ? Array.from(lines[lines.length - 1].trim()).length : 0;
    if (lines.length === 1 || lastLen >= 3 || i === sizes.length - 1) {
      return { size, lineHeight: Math.round(size * 1.82), lines };
    }
  }
}

function extractCoverAmbientPalette(img) {
  const fallback = {
    a: 'rgba(163, 189, 214, 0.52)',
    b: 'rgba(242, 214, 186, 0.58)',
    c: 'rgba(214, 224, 236, 0.65)',
    bg: '#eceff4'
  };
  if (!img) return fallback;
  try {
    const c = document.createElement('canvas');
    c.width = 16;
    c.height = 16;
    const g = c.getContext('2d');
    g.drawImage(img, 0, 0, 16, 16);
    const data = g.getImageData(0, 0, 16, 16).data;
    let r1 = 0, g1 = 0, b1 = 0, n1 = 0;
    let r2 = 0, g2 = 0, b2 = 0, n2 = 0;
    for (let y = 0; y < 16; y++) {
      for (let x = 0; x < 16; x++) {
        const idx = (y * 16 + x) * 4;
        if (data[idx + 3] < 120) continue;
        if (y < 8) {
          r1 += data[idx]; g1 += data[idx + 1]; b1 += data[idx + 2]; n1++;
        } else {
          r2 += data[idx]; g2 += data[idx + 1]; b2 += data[idx + 2]; n2++;
        }
      }
    }
    if (!n1 && !n2) return fallback;
    const mix = (r, gVal, bVal, w) => [
      Math.round(r * (1 - w) + 244 * w),
      Math.round(gVal * (1 - w) + 246 * w),
      Math.round(bVal * (1 - w) + 249 * w)
    ];
    const t = mix(r1 / (n1 || 1), g1 / (n1 || 1), b1 / (n1 || 1), 0.56);
    const bt = mix(r2 / (n2 || 1), g2 / (n2 || 1), b2 / (n2 || 1), 0.54);
    const mid = mix((t[0] + bt[0]) / 2, (t[1] + bt[1]) / 2, (t[2] + bt[2]) / 2, 0.72);
    return {
      a: `rgba(${t[0]}, ${t[1]}, ${t[2]}, 0.58)`,
      b: `rgba(${bt[0]}, ${bt[1]}, ${bt[2]}, 0.54)`,
      c: `rgba(${mid[0]}, ${mid[1]}, ${mid[2]}, 0.70)`,
      bg: '#eef0f4'
    };
  } catch {
    return fallback;
  }
}

function drawQcMiniCover(ctx, img, x, y, w, h, title, author) {
  ctx.save();
  ctx.shadowColor = 'rgba(0,0,0,0.18)';
  ctx.shadowBlur = 18;
  ctx.shadowOffsetY = 7;
  qcFillRoundRect(ctx, x, y, w, h, 10, '#1e232a');
  ctx.restore();

  ctx.save();
  qcRoundRectPath(ctx, x, y, w, h, 10);
  ctx.clip();
  if (img) {
    const scale = Math.max(w / img.naturalWidth, h / img.naturalHeight);
    const dw = img.naturalWidth * scale;
    const dh = img.naturalHeight * scale;
    ctx.drawImage(img, x + (w - dw) / 2, y + (h - dh) / 2, dw, dh);
  } else {
    const grad = ctx.createLinearGradient(x, y, x + w, y + h);
    grad.addColorStop(0, '#2c333c');
    grad.addColorStop(0.55, '#1e232a');
    grad.addColorStop(1, '#14181e');
    ctx.fillStyle = grad;
    ctx.fillRect(x, y, w, h);
    ctx.strokeStyle = 'rgba(255,255,255,0.14)';
    ctx.lineWidth = 2;
    qcRoundRectPath(ctx, x + 7, y + 7, w - 14, h - 14, 6);
    ctx.stroke();

    const shortTitle = Array.from(String(title || '书摘')).slice(0, 6).join('');
    ctx.fillStyle = '#f3efe6';
    ctx.textAlign = 'center';
    ctx.textBaseline = 'middle';
    ctx.font = `600 ${Math.round(w * 0.19)}px ${QC_SERIF}`;
    const line1 = shortTitle.slice(0, 2);
    const line2 = shortTitle.slice(2, 4);
    if (line2) {
      ctx.fillText(line1, x + w / 2, y + h * 0.34);
      ctx.fillText(line2, x + w / 2, y + h * 0.50);
    } else {
      ctx.fillText(line1 || '书', x + w / 2, y + h * 0.42);
    }
    ctx.beginPath();
    ctx.moveTo(x + w * 0.25, y + h * 0.67);
    ctx.quadraticCurveTo(x + w / 2, y + h * 0.80, x + w * 0.75, y + h * 0.67);
    ctx.strokeStyle = 'rgba(229, 212, 181, 0.62)';
    ctx.lineWidth = 3.5;
    ctx.lineCap = 'round';
    ctx.stroke();
    if (author) {
      ctx.fillStyle = 'rgba(255,255,255,0.48)';
      ctx.font = `500 ${Math.round(w * 0.095)}px ${QC_SANS}`;
      ctx.fillText(Array.from(author).slice(0, 4).join(''), x + w / 2, y + h * 0.86);
    }
  }
  ctx.fillStyle = 'rgba(0,0,0,0.22)';
  ctx.fillRect(x + 9, y, 2, h);
  ctx.restore();
}

function drawQcSawtooth(ctx, x, y, width, height, count, fill, flipTop) {
  const tw = width / count;
  ctx.beginPath();
  if (flipTop) {
    ctx.moveTo(x, y + height);
    for (let i = 0; i < count; i++) {
      ctx.lineTo(x + (i + 0.5) * tw, y);
      ctx.lineTo(x + (i + 1) * tw, y + height);
    }
    ctx.closePath();
  } else {
    ctx.moveTo(x, y);
    for (let i = 0; i < count; i++) {
      ctx.lineTo(x + (i + 0.5) * tw, y + height);
      ctx.lineTo(x + (i + 1) * tw, y);
    }
    ctx.closePath();
  }
  ctx.fillStyle = fill;
  ctx.fill();
}

function drawQcBarcode(ctx, cx, y, width, height, seedStr) {
  const base = [2, 1, 3, 1, 1, 2, 1, 2, 3, 1, 2, 1, 1, 3, 1, 2, 1, 2, 1, 3, 2, 1, 1, 2, 1, 3, 1, 1, 2, 2, 1, 3, 1, 2, 1, 1, 2, 3, 1, 1, 2];
  let seed = 0;
  const s = String(seedStr || 'legadobox');
  for (let i = 0; i < s.length; i++) seed = (seed * 31 + s.charCodeAt(i)) % 997;
  const bars = base.map((v, i) => ((v + (seed >> (i % 5))) & 1) ? v : Math.max(1, ((v + 1) % 3) + 1));
  const totalUnits = bars.reduce((a, b) => a + b + 0.45, -0.45);
  const unit = width / totalUnits;
  let x = cx - width / 2;
  ctx.fillStyle = '#232528';
  bars.forEach((w, i) => {
    const bw = w * unit;
    if (i % 2 === 0) ctx.fillRect(x, y, bw, height);
    x += bw + 0.45 * unit;
  });
}

function buildQuoteCardModel() {
  if (!_qcItem) return null;
  const rawQuote = String(_qcItem.quote || '').trim();
  const rawNote = String(_qcItem.note || '').trim();
  const body = rawQuote || rawNote;
  const note = rawQuote && _qcShowNote ? rawNote : '';
  const shelfBook = Array.isArray(S.shelf) ? S.shelf.find(b => b.id === _qcItem.bookId) : null;
  const bookName = _qcItem.bookName || shelfBook?.name || _qcItem.bookId || '我的书摘';
  const author = _qcItem.author || shelfBook?.author || '';
  const coverFile = (shelfBook?.hasCover && shelfBook.coverFile) ? shelfBook.coverFile : '';
  const coverImg = _qcShowCover && coverFile ? getQcCoverCached(coverFile) : null;
  return {
    body,
    note,
    bookName,
    author,
    sub: author,
    showCover: _qcShowCover,
    coverImg,
    dateDot: qcFormatToday('.'),
    datePlain: qcFormatToday('')
  };
}

function drawQuoteCardPaper(canvas, m) {
  const W = 1080;
  const padX = 114;
  const maxW = W - padX * 2;
  const tmp = canvas.getContext('2d');
  const len = Array.from(m.body).length;
  const sizes = len <= 42 ? [54, 50, 46] : (len <= 96 ? [48, 44, 41, 38] : [42, 39, 36]);
  const layout = qcLayoutBody(tmp, m.body, maxW, QC_SERIF, 500, sizes);
  const bodySize = layout.size;
  const bodyLH = layout.lineHeight;
  const bodyLines = layout.lines;

  let noteLines = [];
  const noteSize = 31;
  const noteLH = Math.round(noteSize * 1.58);
  if (m.note) {
    tmp.font = `500 ${noteSize}px ${QC_SANS}`;
    noteLines = qcWrapLines(tmp, m.note, maxW - 150);
  }
  const noteH = m.note ? (noteLines.length * noteLH + 64) : 0;
  const bodyBlockH = bodyLines.length * bodyLH;
  const contentH = 260 + bodyBlockH + (m.note ? 66 + noteH : 0) + 120 + 210;
  const H = Math.max(1440, contentH);
  canvas.width = W;
  canvas.height = H;

  const ctx = canvas.getContext('2d');
  ctx.fillStyle = '#f9faf6';
  ctx.fillRect(0, 0, W, H);
  qcFillRoundRect(ctx, 50, 50, W - 100, H - 100, 34, null, '#dce5de', 3);

  ctx.textBaseline = 'alphabetic';
  ctx.fillStyle = '#14766b';
  ctx.textAlign = 'left';
  ctx.font = 'bold 164px Georgia, serif';
  ctx.fillText('“', 102, 224);

  ctx.fillStyle = '#6b7f7e';
  ctx.textAlign = 'right';
  ctx.font = `600 28px ${QC_SANS}`;
  ctx.fillText(m.dateDot, W - 110, 152);

  let y = 326;
  ctx.fillStyle = '#132f36';
  ctx.textAlign = 'left';
  ctx.font = `500 ${bodySize}px ${QC_SERIF}`;
  bodyLines.forEach(line => {
    ctx.fillText(line, padX, y);
    y += bodyLH;
  });

  if (m.note) {
    const ny = y + 34;
    qcFillRoundRect(ctx, padX, ny, maxW, noteH, 26, '#e8f2ec');
    qcFillRoundRect(ctx, padX + 32, ny + 30, 80, 42, 10, '#14766b');
    ctx.fillStyle = '#ffffff';
    ctx.textAlign = 'center';
    ctx.textBaseline = 'middle';
    ctx.font = `700 25px ${QC_SANS}`;
    ctx.fillText('批注', padX + 72, ny + 51);
    ctx.textBaseline = 'alphabetic';
    ctx.fillStyle = '#14544c';
    ctx.textAlign = 'left';
    ctx.font = `500 ${noteSize}px ${QC_SANS}`;
    noteLines.forEach((line, i) => {
      ctx.fillText(line, padX + 132, ny + 61 + i * noteLH);
    });
  }

  const ruleY = H - 270;
  qcDrawRule(ctx, padX, ruleY, W - padX, '#dce5de', 2.5);

  const footY = ruleY + 52;
  let metaX = padX;
  if (m.showCover) {
    drawQcMiniCover(ctx, m.coverImg, padX, footY - 4, 104, 140, m.bookName, m.author);
    metaX = padX + 134;
  }
  ctx.textAlign = 'left';
  ctx.fillStyle = '#132f36';
  ctx.font = `700 36px ${QC_SANS}`;
  const titleLine = qcWrapLines(ctx, `《${m.bookName}》`, W - metaX - 310, 1)[0];
  ctx.fillText(titleLine, metaX, footY + (m.sub ? 54 : 76));
  if (m.sub) {
    ctx.fillStyle = '#607478';
    ctx.font = `500 28px ${QC_SANS}`;
    const subLine = qcWrapLines(ctx, m.sub, W - metaX - 310, 1)[0];
    ctx.fillText(subLine, metaX, footY + 102);
  }

  ctx.textAlign = 'right';
  ctx.fillStyle = '#7c8f8e';
  ctx.font = `600 24px ${QC_SANS}`;
  ctx.fillText('LEGADO PLUS', W - padX, footY + 54);
  ctx.fillText('× LEGADOBOX', W - padX, footY + 94);
}

function drawQuoteCardReceipt(canvas, m) {
  const W = 1080;
  const cardX = 56;
  const cardW = W - cardX * 2;
  const padX = cardX + 70;
  const maxW = W - padX * 2;
  const tmp = canvas.getContext('2d');
  const len = Array.from(m.body).length;
  const sizes = len <= 42 ? [50, 46, 42] : (len <= 96 ? [44, 41, 38, 35] : [38, 35, 33]);
  const layout = qcLayoutBody(tmp, m.body, maxW, QC_SERIF, 500, sizes);
  const bodySize = layout.size;
  const bodyLH = layout.lineHeight;
  const bodyLines = layout.lines;

  let noteLines = [];
  const noteSize = 29;
  const noteLH = Math.round(noteSize * 1.56);
  if (m.note) {
    tmp.font = `500 ${noteSize}px ${QC_SANS}`;
    noteLines = qcWrapLines(tmp, m.note, maxW - 124);
  }
  const noteH = m.note ? (noteLines.length * noteLH + 16) : 0;
  const contentH = 348 + bodyLines.length * bodyLH + (m.note ? 60 + noteH : 0) + 470;
  const H = Math.max(1440, contentH);
  canvas.width = W;
  canvas.height = H;

  const ctx = canvas.getContext('2d');
  ctx.fillStyle = '#e5e7eb';
  ctx.fillRect(0, 0, W, H);

  const topY = 58;
  const botY = H - 58;
  const toothH = 24;
  ctx.save();
  ctx.shadowColor = 'rgba(15, 23, 42, 0.14)';
  ctx.shadowBlur = 32;
  ctx.shadowOffsetY = 14;
  ctx.fillStyle = '#fcfbf8';
  ctx.fillRect(cardX, topY + toothH, cardW, botY - topY - toothH * 2);
  ctx.restore();
  drawQcSawtooth(ctx, cardX, topY, cardW, toothH, 28, '#fcfbf8', true);
  drawQcSawtooth(ctx, cardX, botY - toothH, cardW, toothH, 28, '#fcfbf8', false);

  ctx.textAlign = 'center';
  ctx.fillStyle = '#18181b';
  ctx.font = `700 42px ${qcTypewriterFont()}`;
  ctx.fillText('READING EXCERPT', W / 2, topY + 114);
  ctx.fillStyle = '#52525b';
  ctx.font = `400 26px ${qcTypewriterFont()}`;
  ctx.fillText(`NO. ${m.datePlain} · 01`, W / 2, topY + 160);

  ctx.save();
  ctx.setLineDash([12, 10]);
  qcDrawRule(ctx, padX, topY + 204, W - padX, '#d4d4d8', 3.5);
  ctx.restore();

  let y = topY + 290;
  ctx.textAlign = 'left';
  ctx.fillStyle = '#18181b';
  ctx.font = `500 ${bodySize}px ${QC_SERIF}`;
  bodyLines.forEach(line => {
    ctx.fillText(line, padX, y);
    y += bodyLH;
  });

  if (m.note) {
    const ny = y + 30;
    qcFillRoundRect(ctx, padX, ny, 96, 42, 8, null, '#3f3f46', 2.5);
    ctx.fillStyle = '#18181b';
    ctx.textAlign = 'center';
    ctx.textBaseline = 'middle';
    ctx.font = `700 23px ${qcTypewriterFont()}`;
    ctx.fillText('NOTE', padX + 48, ny + 21);
    ctx.textBaseline = 'alphabetic';
    ctx.textAlign = 'left';
    ctx.fillStyle = '#3f3f46';
    ctx.font = `500 ${noteSize}px ${QC_SANS}`;
    noteLines.forEach((line, i) => {
      ctx.fillText(line, padX + 120, ny + 30 + i * noteLH);
    });
  }

  const dashY2 = botY - 332;
  ctx.save();
  ctx.setLineDash([12, 10]);
  qcDrawRule(ctx, padX, dashY2, W - padX, '#d4d4d8', 3.5);
  ctx.restore();

  const metaRows = [
    ['BOOK', `《${m.bookName}》`, true],
    ...(m.author ? [['AUTHOR', m.author, false]] : [])
  ];
  let my = dashY2 + 64;
  metaRows.forEach(([k, v, bold]) => {
    ctx.textAlign = 'left';
    ctx.fillStyle = '#71717a';
    ctx.font = `400 26px ${qcTypewriterFont()}`;
    ctx.fillText(k, padX, my);
    ctx.textAlign = 'right';
    ctx.fillStyle = bold ? '#18181b' : '#3f3f46';
    ctx.font = `${bold ? '700' : '500'} ${bold ? 32 : 29}px ${QC_SANS}`;
    const line = qcWrapLines(ctx, v, maxW - 190, 1)[0];
    ctx.fillText(line, W - padX, my);
    my += 46;
  });

  drawQcBarcode(ctx, W / 2, botY - 156, 560, 74, m.bookName + m.datePlain);
  ctx.textAlign = 'center';
  ctx.fillStyle = '#52525b';
  ctx.font = `400 23px ${qcTypewriterFont()}`;
  ctx.fillText('LEGADO PLUS × LEGADOBOX', W / 2, botY - 48);
}

function drawQuoteCardAmbient(canvas, m) {
  const W = 1080;
  const cardX = 72;
  const cardY = 82;
  const cardW = W - cardX * 2;
  const padX = cardX + 70;
  const maxW = W - padX * 2;
  const tmp = canvas.getContext('2d');
  const len = Array.from(m.body).length;
  const sizes = len <= 42 ? [50, 46, 42] : (len <= 96 ? [44, 41, 38, 35] : [38, 35, 33]);
  const layout = qcLayoutBody(tmp, m.body, maxW, QC_SANS, 500, sizes);
  const bodySize = layout.size;
  const bodyLH = layout.lineHeight;
  const bodyLines = layout.lines;

  let noteLines = [];
  const noteSize = 29;
  const noteLH = Math.round(noteSize * 1.56);
  if (m.note) {
    tmp.font = `500 ${noteSize}px ${QC_SANS}`;
    noteLines = qcWrapLines(tmp, m.note, maxW - 110);
  }
  const noteH = m.note ? (noteLines.length * noteLH + 56) : 0;
  const cardH = Math.max(1236, (m.showCover ? 444 : 406) + bodyLines.length * bodyLH + (m.note ? 68 + noteH : 0) + 88);
  const H = cardY + cardH + 122;
  canvas.width = W;
  canvas.height = H;

  const ctx = canvas.getContext('2d');
  const pal = extractCoverAmbientPalette(m.coverImg);
  ctx.fillStyle = pal.bg;
  ctx.fillRect(0, 0, W, H);
  const drawGlow = (cx, cy, r, color) => {
    const g = ctx.createRadialGradient(cx, cy, 0, cx, cy, r);
    g.addColorStop(0, color);
    g.addColorStop(1, 'rgba(255,255,255,0)');
    ctx.fillStyle = g;
    ctx.fillRect(0, 0, W, H);
  };
  drawGlow(W * 0.14, H * 0.12, W * 0.72, pal.a);
  drawGlow(W * 0.90, H * 0.82, W * 0.74, pal.b);
  drawGlow(W * 0.84, H * 0.14, W * 0.62, pal.c);

  ctx.save();
  ctx.shadowColor = 'rgba(15, 23, 42, 0.09)';
  ctx.shadowBlur = 46;
  ctx.shadowOffsetY = 20;
  qcFillRoundRect(ctx, cardX, cardY, cardW, cardH, 60, 'rgba(255, 255, 255, 0.94)');
  ctx.restore();

  let metaX = padX;
  if (m.showCover) {
    drawQcMiniCover(ctx, m.coverImg, padX, cardY + 66, 102, 138, m.bookName, m.author);
    metaX = padX + 134;
  }
  ctx.textAlign = 'left';
  ctx.fillStyle = '#0f172a';
  ctx.font = `700 38px ${QC_SANS}`;
  ctx.fillText(qcWrapLines(ctx, `《${m.bookName}》`, W - metaX - padX, 1)[0], metaX, cardY + (m.sub ? 124 : 148));
  if (m.sub) {
    ctx.fillStyle = '#64748b';
    ctx.font = `500 29px ${QC_SANS}`;
    ctx.fillText(qcWrapLines(ctx, m.sub, W - metaX - padX, 1)[0], metaX, cardY + 172);
  }

  const ruleY = cardY + (m.showCover ? 248 : 210);
  qcDrawRule(ctx, padX, ruleY, W - padX, 'rgba(15, 23, 42, 0.07)', 2.5);

  ctx.fillStyle = 'rgba(15, 23, 42, 0.14)';
  ctx.font = 'bold 138px Georgia, serif';
  ctx.fillText('“', padX - 8, ruleY + 124);

  let y = ruleY + 196;
  ctx.fillStyle = '#111827';
  ctx.font = `500 ${bodySize}px ${QC_SANS}`;
  bodyLines.forEach(line => {
    ctx.fillText(line, padX, y);
    y += bodyLH;
  });

  if (m.note) {
    const ny = cardY + cardH - 64 - noteH;
    qcFillRoundRect(ctx, padX, ny, maxW, noteH, 32, '#f3f4f6');
    ctx.fillStyle = '#64748b';
    ctx.font = `600 27px ${QC_SANS}`;
    ctx.fillText('✎', padX + 34, ny + 54);
    ctx.fillStyle = '#374151';
    ctx.font = `500 ${noteSize}px ${QC_SANS}`;
    noteLines.forEach((line, i) => {
      ctx.fillText(line, padX + 78, ny + 54 + i * noteLH);
    });
  }

  ctx.textAlign = 'center';
  ctx.fillStyle = 'rgba(51, 65, 85, 0.72)';
  ctx.font = `500 26px ${QC_SANS}`;
  ctx.fillText(`${m.dateDot} · LEGADO PLUS × LEGADOBOX`, W / 2, cardY + cardH + 68);
}

function drawQuoteCardDark(canvas, m) {
  const W = 1080;
  const padX = 96;
  const maxW = W - padX * 2;
  const tmp = canvas.getContext('2d');
  const len = Array.from(m.body).length;
  const sizes = len <= 42 ? [54, 50, 46] : (len <= 96 ? [48, 44, 41, 38] : [42, 39, 36]);
  const layout = qcLayoutBody(tmp, m.body, maxW, QC_SERIF, 400, sizes);
  const bodySize = layout.size;
  const bodyLH = layout.lineHeight;
  const bodyLines = layout.lines;

  let noteLines = [];
  const noteSize = 31;
  const noteLH = Math.round(noteSize * 1.58);
  if (m.note) {
    tmp.font = `400 ${noteSize}px ${QC_SANS}`;
    noteLines = qcWrapLines(tmp, m.note, maxW - 110);
  }
  const noteH = m.note ? (noteLines.length * noteLH + 62) : 0;
  const H = Math.max(1440, 328 + bodyLines.length * bodyLH + (m.note ? 68 + noteH : 0) + 360);
  canvas.width = W;
  canvas.height = H;

  const ctx = canvas.getContext('2d');
  ctx.fillStyle = '#13161c';
  ctx.fillRect(0, 0, W, H);
  const glow = (cx, cy, r, color) => {
    const g = ctx.createRadialGradient(cx, cy, 0, cx, cy, r);
    g.addColorStop(0, color);
    g.addColorStop(1, 'rgba(19, 22, 28, 0)');
    ctx.fillStyle = g;
    ctx.fillRect(0, 0, W, H);
  };
  glow(W * 0.90, H * 0.08, W * 0.68, 'rgba(212, 175, 122, 0.17)');
  glow(W * 0.10, H * 0.90, W * 0.68, 'rgba(100, 116, 139, 0.16)');

  ctx.textAlign = 'left';
  ctx.fillStyle = '#d4af7a';
  ctx.font = 'bold 170px Georgia, serif';
  ctx.fillText('“', padX - 8, 226);

  ctx.textAlign = 'right';
  ctx.fillStyle = 'rgba(237, 234, 226, 0.45)';
  ctx.font = `500 28px ${QC_SANS}`;
  ctx.fillText(m.dateDot, W - padX, 148);

  let y = 328;
  ctx.textAlign = 'left';
  ctx.fillStyle = '#f3efe6';
  ctx.font = `400 ${bodySize}px ${QC_SERIF}`;
  bodyLines.forEach(line => {
    ctx.fillText(line, padX, y);
    y += bodyLH;
  });

  if (m.note) {
    const ny = y + 36;
    qcFillRoundRect(ctx, padX, ny, maxW, noteH, 28, 'rgba(255, 255, 255, 0.06)', 'rgba(255, 255, 255, 0.08)', 2);
    ctx.beginPath();
    ctx.arc(padX + 42, ny + 48, 8, 0, Math.PI * 2);
    ctx.fillStyle = '#d4af7a';
    ctx.fill();
    ctx.fillStyle = 'rgba(237, 234, 226, 0.82)';
    ctx.font = `400 ${noteSize}px ${QC_SANS}`;
    noteLines.forEach((line, i) => {
      ctx.fillText(line, padX + 74, ny + 58 + i * noteLH);
    });
  }

  const ruleY = H - 266;
  const rg = ctx.createLinearGradient(padX, ruleY, W - padX, ruleY);
  rg.addColorStop(0, 'rgba(212, 175, 122, 0.50)');
  rg.addColorStop(1, 'rgba(255, 255, 255, 0.10)');
  qcDrawRule(ctx, padX, ruleY, W - padX, rg, 2.5);

  const footY = ruleY + 50;
  let metaX = padX;
  if (m.showCover) {
    drawQcMiniCover(ctx, m.coverImg, padX, footY, 104, 140, m.bookName, m.author);
    metaX = padX + 134;
  }
  ctx.textAlign = 'left';
  ctx.fillStyle = '#f3efe6';
  ctx.font = `600 36px ${QC_SANS}`;
  ctx.fillText(qcWrapLines(ctx, `《${m.bookName}》`, W - metaX - 310, 1)[0], metaX, footY + (m.sub ? 56 : 78));
  if (m.sub) {
    ctx.fillStyle = 'rgba(237, 234, 226, 0.52)';
    ctx.font = `500 28px ${QC_SANS}`;
    ctx.fillText(qcWrapLines(ctx, m.sub, W - metaX - 310, 1)[0], metaX, footY + 104);
  }
  ctx.textAlign = 'right';
  ctx.fillStyle = 'rgba(237, 234, 226, 0.38)';
  ctx.font = `500 24px ${QC_SANS}`;
  ctx.fillText('LEGADO PLUS', W - padX, footY + 56);
  ctx.fillText('× LEGADOBOX', W - padX, footY + 96);
}

function renderQuoteCard() {
  const canvas = document.getElementById('quoteCardCanvas');
  const m = buildQuoteCardModel();
  if (!canvas || !m) return;
  if (_qcStyle === 'receipt') drawQuoteCardReceipt(canvas, m);
  else if (_qcStyle === 'ambient') drawQuoteCardAmbient(canvas, m);
  else if (_qcStyle === 'dark') drawQuoteCardDark(canvas, m);
  else drawQuoteCardPaper(canvas, m);
  const label = `《${m.bookName}》书摘分享卡片`;
  canvas.setAttribute('aria-label', label);
}

function syncQuoteCardControls() {
  document.querySelectorAll('#qcStyleBar .qc-style-pill').forEach(btn => {
    const active = btn.dataset.style === _qcStyle;
    btn.classList.toggle('is-active', active);
    btn.setAttribute('aria-selected', String(active));
  });
  const hasSeparateNote = !!(_qcItem && String(_qcItem.quote || '').trim() && String(_qcItem.note || '').trim());
  const noteWrap = document.getElementById('qcNoteToggleWrap');
  if (noteWrap) noteWrap.hidden = !hasSeparateNote;
  const hideCoverToggle = _qcStyle === 'receipt';
  const coverWrap = document.getElementById('qcCoverToggleWrap');
  if (coverWrap) coverWrap.hidden = hideCoverToggle;
  const togglesRow = document.querySelector('#quoteCardModal .qc-toggles');
  if (togglesRow) togglesRow.hidden = !hasSeparateNote && hideCoverToggle;
  const noteSw = document.getElementById('qcShowNote');
  if (noteSw) noteSw.checked = _qcShowNote;
  const covSw = document.getElementById('qcShowCover');
  if (covSw) covSw.checked = _qcShowCover;
}

function openQuoteCardModal(idx) {
  const it = _notesPageItems[idx];
  if (!it) return;
  closeNotesFilterMenu();
  _qcItem = it;
  _qcShowNote = true;
  syncQuoteCardControls();
  openModal('quoteCardModal');
  const wrap = document.querySelector('#quoteCardModal .qc-preview-wrap');
  if (wrap) wrap.scrollTop = 0;
  ensureQuoteTypewriterFont();
  renderQuoteCard();
}

function setQuoteCardStyle(style) {
  if (!QC_STYLES.includes(style) || _qcStyle === style) return;
  _qcStyle = style;
  try { localStorage.setItem('kd_quote_card_style', style); } catch {}
  syncQuoteCardControls();
  if (style === 'receipt') ensureQuoteTypewriterFont();
  renderQuoteCard();
}

function toggleQuoteCardOption(key, checked) {
  if (key === 'note') _qcShowNote = !!checked;
  else if (key === 'cover') _qcShowCover = !!checked;
  renderQuoteCard();
}

function getQuoteCardFileName() {
  const base = String(_qcItem?.bookName || _qcItem?.bookId || 'excerpt')
    .replace(/[\\/:*?"<>|\s]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .slice(0, 24) || 'excerpt';
  return `legadobox-quote-${base}-${_qcStyle}.png`;
}

function triggerCanvasDownload(canvas, fileName, okMsg, onDone) {
  canvas.toBlob(blob => {
    if (!blob) {
      toast('图片导出失败', 'err');
      return;
    }
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = fileName;
    document.body.appendChild(a);
    a.click();
    a.remove();
    setTimeout(() => URL.revokeObjectURL(url), 1500);
    toast(okMsg, 'ok');
    if (typeof onDone === 'function') onDone();
  }, 'image/png');
}

function saveQuoteCardPng() {
  const canvas = document.getElementById('quoteCardCanvas');
  if (!canvas || !_qcItem) return;
  const fileName = getQuoteCardFileName();
  const bridge = (typeof window !== 'undefined') ? window.LegadoCompanion : null;
  if (bridge?.saveDownloadedDataUrl) {
    try {
      bridge.saveDownloadedDataUrl(canvas.toDataURL('image/png'), fileName, 'image/png');
      closeModal('quoteCardModal');
    } catch {
      toast('图片导出失败', 'err');
    }
    return;
  }
  triggerCanvasDownload(canvas, fileName, '保存成功', () => closeModal('quoteCardModal'));
}

async function shareQuoteCardPng() {
  const canvas = document.getElementById('quoteCardCanvas');
  if (!canvas || !_qcItem) return;
  const fileName = getQuoteCardFileName();
  const bridge = (typeof window !== 'undefined') ? window.LegadoCompanion : null;
  if (bridge?.shareImageDataUrl) {
    try {
      bridge.shareImageDataUrl(canvas.toDataURL('image/png'), fileName, 'image/png');
    } catch {
      toast('分享失败', 'err');
    }
    return;
  }
  if (typeof navigator !== 'undefined' && typeof navigator.share === 'function' && typeof File === 'function') {
    const blob = await new Promise(resolve => canvas.toBlob(resolve, 'image/png'));
    if (!blob) {
      toast('图片导出失败', 'err');
      return;
    }
    const file = new File([blob], fileName, { type: 'image/png' });
    if (!navigator.canShare || navigator.canShare({ files: [file] })) {
      try {
        await navigator.share({ files: [file], title: `《${_qcItem.bookName || '书摘'}》` });
        return;
      } catch (e) {
        if (e?.name === 'AbortError') return;
      }
    }
  }
  triggerCanvasDownload(canvas, fileName, '当前浏览器不支持直接分享，已保存图片');
}
