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
  const colorRevision = typeof bagSync !== 'undefined' ? bagSync.revision : 0;
  const shelf = readShelfSection(shelfData, '/api/shelf', reuse, data => {
    // An older GET must not undo an acknowledged color change.
    if (typeof bagSync !== 'undefined' && colorRevision === bagSync.revision && typeof applyBagColors === 'function') applyBagColors(data);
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
