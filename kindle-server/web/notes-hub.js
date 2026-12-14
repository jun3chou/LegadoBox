/* All-Shelf Notes & Highlights Hub (Bookmarks Excluded, Paginated) */
let _notesHubLock = false;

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
    renderNotesHub();
    return;
  }
  _notesHubLock = true;
  const listEl = document.getElementById('notesHubList');
  if (listEl && !S.notesHub) {
    listEl.innerHTML = '<div class="empty">正在汇总全书架笔记…</div>';
  }
  try {
    const r = await fetch('/api/annotations', { cache: 'no-store' });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok) throw new Error(d.error || '加载全书架笔记失败');
    S.notesHub = d;
    renderNotesHub();
    return true;
  } catch (e) {
    if (listEl) listEl.innerHTML = `<div class="empty">${esc(e.message || '加载失败')}</div>`;
  } finally {
    _notesHubLock = false;
  }
}

function setNotesKindFilter(kind, idx) {
  S.notesKind = kind || 'all';
  S.notesPage = 1;
  const ind = document.getElementById('notesKindInd');
  if (ind) ind.style.transform = `translateX(${(idx || 0) * 100}%)`;
  document.querySelectorAll('#notesKindSeg button').forEach((b, i) => b.classList.toggle('active', i === idx));
  renderNotesHub();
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
  S.notesBookId = S.notesBookId === bookId ? '' : (bookId || '');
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
  if (!hub) return { items: [], filtered: [] };
  const items = (hub.items || []).filter(it => it.kind === 'note' || it.kind === 'highlight');
  const q = (document.getElementById('notesSearch')?.value || '').trim().toLowerCase();
  const filtered = items.filter(it => {
    if (S.notesKind !== 'all' && it.kind !== S.notesKind) return false;
    if (S.notesBookId && it.bookId !== S.notesBookId) return false;
    if (!q) return true;
    return (it.bookName || '').toLowerCase().includes(q)
      || (it.author || '').toLowerCase().includes(q)
      || (it.chapterTitle || '').toLowerCase().includes(q)
      || (it.quote || '').toLowerCase().includes(q)
      || (it.note || '').toLowerCase().includes(q);
  });
  return { items, filtered };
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

  const { items, filtered } = getFilteredNotesItems();
  const notesCnt = items.filter(it => it.kind === 'note').length;
  const hlCnt = items.filter(it => it.kind === 'highlight').length;
  const totalCnt = items.length;

  const setText = (id, text) => {
    const el = document.getElementById(id);
    if (el) el.textContent = text;
  };
  setText('notesTabCount', String(totalCnt));
  setText('notesAllCnt', String(totalCnt));
  setText('notesOnlyCnt', String(notesCnt));
  setText('hlOnlyCnt', String(hlCnt));

  const expBtn = document.getElementById('notesExportBtn');
  if (expBtn) {
    const idsParam = S.notesBookId ? `&ids=${encodeURIComponent(S.notesBookId)}` : '';
    expBtn.href = `/api/annotations?format=md${idsParam}`;
    expBtn.style.pointerEvents = totalCnt > 0 ? '' : 'none';
    expBtn.style.opacity = totalCnt > 0 ? '' : '0.45';
  }

  const books = (hub.books || []).filter(b => ((b.notes || 0) + (b.highlights || 0)) > 0);
  if (S.notesBookId && !books.some(b => b.bookId === S.notesBookId)) {
    S.notesBookId = '';
  }
  const pillsEl = document.getElementById('notesBookPills');
  if (pillsEl) {
    if (books.length <= 1) {
      pillsEl.style.display = 'none';
      pillsEl.innerHTML = '';
    } else {
      pillsEl.style.display = 'flex';
      const allBtn = `<button type="button" class="notes-book-pill${!S.notesBookId ? ' active' : ''}" onclick="selectNotesBookFilter('')">全部 (${totalCnt})</button>`;
      const bookBtns = books.map(b => {
        const bCnt = (b.notes || 0) + (b.highlights || 0);
        return `<button type="button" class="notes-book-pill${S.notesBookId === b.bookId ? ' active' : ''}" data-book-id="${esc(b.bookId)}" onclick="selectNotesBookFilter(this.dataset.bookId)">${esc(b.bookName || b.bookId)} · ${bCnt}</button>`;
      }).join('');
      pillsEl.innerHTML = allBtn + bookBtns;
    }
  }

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
    const loc = it.chapterTitle || (it.page > 0 ? `第 ${it.page} 页` : `#${it.index}`);
    const kindLbl = it.kind === 'note' ? '笔记' : '划线';
    const quoteHtml = it.quote ? `<div class="notes-hub-quote">${esc(it.quote)}</div>` : '';
    const noteHtml = it.note ? `<div class="notes-hub-note">${esc(it.note)}</div>` : '';
    return `<div class="notes-hub-card">
      <div class="notes-hub-head">
        <button type="button" class="notes-hub-book-btn" data-book-id="${esc(it.bookId)}" onclick="openBookInShelfById(this.dataset.bookId)" title="定位到书架书籍">
          <span>《${esc(it.bookName || it.bookId)}》</span>
          <svg class="ic ic-xs" style="flex-shrink:0;color:var(--muted)" viewBox="0 0 24 24"><polyline points="9 18 15 12 9 6"/></svg>
        </button>
        <span class="notes-kind-badge is-${esc(it.kind)}">${kindLbl}</span>
      </div>
      ${loc ? `<div class="notes-hub-loc">${esc(loc)}</div>` : ''}
      ${quoteHtml}
      ${noteHtml}
    </div>`;
  }).join('');
}
