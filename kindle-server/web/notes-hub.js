/* All-Shelf Notes & Highlights Hub (Bookmarks Excluded, Paginated) */
let _notesHubLock = null;
let displayedNotesHub;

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

function setNotesKindFilter(kind, idx) {
  const seg = document.getElementById('notesKindSeg');
  const buttons = [...seg.querySelectorAll('button')];
  const previous = buttons.findIndex(b => b.getAttribute('aria-pressed') === 'true');
  if (previous === idx) return;
  notesKindMotion?.cancel();
  seg.style.setProperty('--kind-index', idx);
  S.notesKind = kind || 'all';
  S.notesPage = 1;
  buttons.forEach((b, i) => b.setAttribute('aria-pressed', String(i === idx)));
  renderNotesHub();
  const list = document.getElementById('notesHubList');
  if (!navReducedMotion.matches && !document.hidden && list.animate) {
    notesKindMotion = list.animate([
      { transform: 'translateX(' + (idx > previous ? 8 : -8) + 'px)', opacity: .45 },
      { transform: 'translateX(0)', opacity: 1 }
    ], { duration: 200, easing: 'cubic-bezier(.22,.75,.25,1)' });
  }
}

function onNotesSearchInput() {
  syncClearBtn('notesSearch', 'notesSearchClear');
  S.notesPage = 1;
  renderNotesHub();
}

function clearNotesSearch() {
  const inp = document.getElementById('notesSearch');
  if (!inp) return;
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
  const filtered = S.notesKind === 'all' ? matches : matches.filter(it => it.kind === S.notesKind);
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

function renderNotesHub() {
  const hub = S.notesHub;
  if (!hub) return;

  if (displayedNotesHub !== hub) {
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
    if (menu) {
      menu.innerHTML = `<div class="dtune-sec-title">按书籍筛选</div><div class="notes-book-scroll">${opts.map((o, idx) =>
        `<button type="button" class="csel-opt${o.value === S.notesBookId ? ' is-active' : ''}" onclick="pickCSelect('notesBook', ${idx})"><span class="csel-opt-t">${esc(o.label)}</span><span class="notes-book-cnt">${o.count}</span>${CSEL_CHECK_SVG}</button>`
      ).join('')}</div>`;
    }
    const active = opts.find(o => o.value === S.notesBookId);
    const lbl = document.getElementById('notesBookLabel');
    if (lbl) lbl.textContent = active ? active.label : '全部';
    document.getElementById('notesBook').hidden = books.length < 2;
    displayedNotesHub = hub;
  }

  const { items, matches, filtered } = getFilteredNotesItems();
  const notesCnt = matches.filter(it => it.kind === 'note').length;
  document.getElementById('notesTabCount').textContent = items.length;
  document.getElementById('notesAllCnt').textContent = matches.length;
  document.getElementById('notesOnlyCnt').textContent = notesCnt;
  document.getElementById('hlOnlyCnt').textContent = matches.length - notesCnt;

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
    listEl.innerHTML = '<div class="empty">书架中暂无划线或笔记</div>';
    if (pager) pager.style.display = 'none';
    return;
  }

  if (!filtered.length) {
    listEl.innerHTML = '<div class="empty">没有符合检索条件的划线或笔记</div>';
    if (pager) pager.style.display = 'none';
    return;
  }

  const totalPages = S.notesPageSize > 0 ? Math.max(1, Math.ceil(filtered.length / S.notesPageSize)) : 1;
  if (S.notesPage > totalPages) S.notesPage = totalPages;
  if (S.notesPage < 1) S.notesPage = 1;
  const start = S.notesPageSize > 0 ? (S.notesPage - 1) * S.notesPageSize : 0;
  const pageItems = S.notesPageSize > 0 ? filtered.slice(start, start + S.notesPageSize) : filtered;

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

  listEl.innerHTML = pageItems.map(it => {
    const loc = it.chapterTitle || (it.page > 0 ? `第 ${it.page} 页` : '');
    const title = it.bookName || it.bookId;
    const quote = it.quote ? `<blockquote class="notes-hub-quote">${esc(it.quote)}</blockquote>` : '';
    const note = it.note ? `<div class="notes-hub-note">
      <svg class="ic ic-sm" viewBox="0 0 24 24" aria-label="笔记" role="img"><path d="M4 16 16.5 3.5a2.8 2.8 0 0 1 4 4L8 20l-5 1zM14 6l4 4M13 21h8"/></svg>
      <span>${esc(it.note)}</span></div>` : '';
    return `<article class="notes-hub-card" aria-label="${it.kind === 'note' ? '笔记' : '划线'}">
      ${quote}${note}
      <button type="button" class="notes-hub-book-btn" data-book-id="${esc(it.bookId)}" onclick="openBookInShelfById(this.dataset.bookId)" title="在书架查看《${esc(title)}》">
        <svg class="ic ic-sm" viewBox="0 0 24 24" aria-hidden="true"><path d="M12 6C9 4 6 4 2 5v14q5-2 10 1 5-3 10-1V5q-6-1.5-10 1v14"/></svg>
        <span class="notes-hub-title">${esc(title)}</span>
        ${loc ? `<span aria-hidden="true">·</span><span class="notes-hub-loc">${esc(loc)}</span>` : ''}
        <svg class="ic ic-xs" viewBox="0 0 24 24" aria-hidden="true"><polyline points="9 18 15 12 9 6"/></svg>
      </button>
    </article>`;
  }).join('');
}
