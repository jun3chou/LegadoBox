/* WebDAV Books Browser & Downloader */
const WD_PWD_MASK = '••••••••';
const WD_ICON_REFRESH = '<svg class="ic ic-sm" viewBox="0 0 24 24"><polyline points="23 4 23 10 17 10"/><path d="M20.49 15a9 9 0 1 1-2.12-9.36L23 10"/></svg>';
const WD_ICON_SPIN = '<svg class="ic ic-sm is-spin" viewBox="0 0 24 24"><path d="M21 12a9 9 0 1 1-6.22-8.56"/></svg>';

const WD = {
  statusLoaded: false,
  configured: false,
  activeId: '',
  sources: [],
  currentPath: '/',
  items: [],
  filter: '',
  loading: false,
  listError: '',
  activeTask: null,
  cancelPending: false,
  pollTimer: 0,
  statusSeq: 0,
  listSeq: 0,
  listController: null,
  switchQueue: Promise.resolve(),
  starting: false,
  pollSeq: 0,
  retryMs: 0,
  testSeq: 0,
  savingOrder: false,
  // Modal state
  modalView: 'list',
  editingId: '',
  useDevice: false,
  deviceRevision: '',
  deviceSeq: 0,
  pwdDirty: false,
  pwdCleared: false,
  advOpen: false,
  formInsecure: false,
  initialSnap: null,
  modalTesting: false,
  modalSaving: false,
  // Long-press drag reorder state
  drag: null,
};

function escWd(s) {
  return esc(s);
}

function getWebdavSourceById(id) {
  return WD.sources.find(s => s.id === id) || null;
}

function syncWebdavRefreshButton() {
  if (typeof ZL === 'undefined' || ZL.engine !== 'webdav') return;
  const btn = document.getElementById('discoverSearchGoBtn');
  if (!btn) return;
  btn.classList.remove('is-stop');
  btn.disabled = !!WD.loading;
  btn.title = '刷新当前目录';
  btn.setAttribute('aria-label', '刷新当前目录');
  btn.innerHTML = WD.loading ? WD_ICON_SPIN : WD_ICON_REFRESH;
}

function syncWebdavSourceSelect() {
  const selEl = document.getElementById('webdavSourceSel');
  if (selEl) {
    const show = typeof ZL !== 'undefined' && ZL.engine === 'webdav' && WD.configured && WD.sources.length >= 2;
    selEl.style.display = show ? '' : 'none';
  }
  if (typeof setCSelectOptions !== 'function') return;
  const opts = WD.sources.map(s => ({ value: s.id, label: s.name || s.hostHint || 'WebDAV' }));
  setCSelectOptions('webdavSourceSel', opts, WD.activeId, (val) => {
    switchWebdavActiveSource(val);
  });
}

function webdavVisible() {
  return !document.hidden && S.tab === 2 && ZL.engine === 'webdav' && S.authenticated;
}

function abortWebdavList() {
  WD.listSeq++;
  WD.listController?.abort();
  WD.listController = null;
  WD.loading = false;
}

function pauseWebdavBooks() {
  WD.statusSeq++;
  WD.pollSeq++;
  clearTimeout(WD.pollTimer);
  abortWebdavList();
}

document.addEventListener('visibilitychange', () => {
  if (document.hidden) pauseWebdavBooks();
  else if (webdavVisible()) loadWebdavStatus(true);
});

function resetWebdavFilter() {
  WD.filter = '';
  if (ZL.engine === 'webdav') {
    document.getElementById('discoverQueryInput').value = '';
    syncClearBtn('discoverQueryInput', 'discoverQueryClear');
  }
}

function resetWebdavList() {
  abortWebdavList();
  WD.items = [];
  WD.currentPath = '/';
  WD.listError = '';
  resetWebdavFilter();
}

function applyWebdavSources(d) {
  const old = getWebdavSourceById(WD.activeId);
  WD.statusLoaded = true;
  WD.sources = Array.isArray(d.sources) ? d.sources : [];
  WD.activeId = d.activeId || WD.sources[0]?.id || '';
  WD.configured = WD.sources.length > 0;
  const next = getWebdavSourceById(WD.activeId);
  if (!next || old?.id !== next.id || old?.revision !== next.revision ||
      old?.url !== next.url || old?.username !== next.username) resetWebdavList();
}

function switchWebdavActiveSource(id) {
  if (!id || id === WD.activeId) return;
  ++WD.statusSeq;
  WD.activeId = id;
  resetWebdavList();
  syncWebdavSourceSelect();
  loadWebdavDir('/');
  // Serialize the small preference writes even when switching rapidly.
  WD.switchQueue = WD.switchQueue.then(async () => {
    const r = await fetch('/api/webdav-books/active', {
      method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ id }),
    });
    if (!r.ok) throw new Error();
  }).catch(() => {
    if (WD.activeId !== id) return;
    toast('切换书库失败，请重新选择', 'err');
    loadWebdavStatus(true);
  });
}

function renderWebdavManagePill() {
  const pill = document.getElementById('webdavManagePill');
  const txt = document.getElementById('webdavManagePillText');
  if (pill) {
    pill.classList.toggle('is-ready', WD.configured);
    pill.style.display = WD.statusLoaded && !WD.configured ? 'none' : '';
  }
  if (txt) txt.textContent = WD.configured ? `管理 (${WD.sources.length})` : '未配置';
}

function renderWebdavEntryState() {
  renderWebdavManagePill();
  syncWebdavSourceSelect();
  const emptyBox = document.getElementById('webdavEmptyBox');
  const readyBox = document.getElementById('webdavReadyBox');
  if (!emptyBox || !readyBox) return;

  if (!WD.statusLoaded) {
    emptyBox.style.display = 'none';
    readyBox.style.display = 'none';
    return;
  }
  if (!WD.configured) {
    emptyBox.style.display = 'flex';
    readyBox.style.display = 'none';
  } else {
    emptyBox.style.display = 'none';
    readyBox.style.display = 'block';
    renderWebdavList();
  }
  if (typeof syncDiscoverUnifiedBar === 'function') syncDiscoverUnifiedBar();
}

async function loadWebdavStatus(fetchDir) {
  const seq = ++WD.statusSeq;
  const pollSeq = WD.pollSeq;
  try {
    await WD.switchQueue;
    if (seq !== WD.statusSeq) return false;
    const r = await fetch('/api/webdav-books/status', { cache: 'no-store' });
    const d = await r.json();
    if (seq !== WD.statusSeq) return false;
    if (r.status === 401) { showAuthGate(); return false; }
    if (!r.ok || !d.ok) throw new Error();
    applyWebdavSources(d);
    if (pollSeq === WD.pollSeq) {
      WD.activeTask = d.task || null;
      WD.cancelPending = false;
      scheduleWebdavTaskPoll();
    }
    renderWebdavEntryState();
    if (fetchDir && WD.configured && webdavVisible()) return loadWebdavDir(WD.currentPath);
    return true;
  } catch (_) {
    if (seq === WD.statusSeq && webdavVisible()) toast('读取书库配置失败，请下拉重试', 'err');
    return false;
  }
}

function refreshWebdavDir() {
  return loadWebdavStatus(true);
}

async function loadWebdavDir(targetPath) {
  WD.statusSeq++;
  const source = getWebdavSourceById(WD.activeId);
  if (!WD.configured || !source) return false;
  abortWebdavList();
  const seq = WD.listSeq;
  const controller = new AbortController();
  WD.listController = controller;
  WD.loading = true;
  WD.listError = '';
  syncWebdavRefreshButton();
  renderWebdavStatusBanner('');
  if (!WD.items.length) renderWebdavList();
  try {
    const q = new URLSearchParams({ id: source.id, path: targetPath || '/', revision: source.revision || '' });
    const r = await fetch('/api/webdav-books/list?' + q, { cache: 'no-store', signal: controller.signal });
    const d = await r.json();
    if (seq !== WD.listSeq || source.id !== WD.activeId) return false;
    if (r.status === 401) { showAuthGate(); return false; }
    if (!r.ok || !d.ok || d.sourceId !== source.id || (source.revision && source.revision !== d.revision)) {
      WD.listError = d.error || '书库已变更，请刷新后重试';
      WD.items = [];
      return false;
    }
    WD.currentPath = d.path || '/';
    WD.items = (d.items || []).map((it, index) => ({
      ...it, index, sourceId: source.id, revision: source.revision || '',
    }));
    return true;
  } catch (_) {
    if (seq === WD.listSeq) {
      WD.items = [];
      WD.listError = '读取目录失败，请检查网络后重试';
    }
    return false;
  } finally {
    if (seq === WD.listSeq) {
      WD.loading = false;
      WD.listController = null;
      syncWebdavRefreshButton();
      renderWebdavList();
    }
  }
}

function onWebdavFilterInput() {
  const inp = document.getElementById('discoverQueryInput');
  WD.filter = (inp?.value || '').trim();
  renderWebdavList();
}

function navigateWebdavPath(nextPath) {
  resetWebdavFilter();
  loadWebdavDir(nextPath || '/');
}

function renderWebdavBreadcrumbs() {
  const el = document.getElementById('webdavBreadcrumbs');
  if (!el) return;
  const parts = (WD.currentPath || '/').split('/').filter(Boolean);
  const crumbs = [{ label: '根目录', path: '/' }];
  let acc = '';
  parts.forEach(p => {
    acc += '/' + p;
    crumbs.push({ label: p, path: acc });
  });
  const parent = document.getElementById('wdParent');
  parent.hidden = crumbs.length === 1;
  parent.onclick = () => navigateWebdavPath(crumbs[crumbs.length - 2].path);
  el.innerHTML = crumbs.map((c, idx) => {
    const sep = idx > 0 ? '<span class="wd-crumb-sep">/</span>' : '';
    const current = idx === crumbs.length - 1;
    return `${sep}<button type="button" class="wd-crumb-btn${current ? ' is-current' : ''}" data-crumb="${idx}">${escWd(c.label)}</button>`;
  }).join('');
  el.onclick = e => {
    const btn = e.target.closest('[data-crumb]');
    if (btn) navigateWebdavPath(crumbs[Number(btn.dataset.crumb)].path);
  };
  el.scrollLeft = el.scrollWidth;
}

function renderWebdavStatusBanner(msg) {
  const box = document.getElementById('webdavStatusBox');
  const txt = document.getElementById('webdavStatusText');
  if (!box || !txt) return;
  if (!msg) {
    box.style.display = 'none';
    return;
  }
  box.style.display = 'block';
  txt.textContent = msg;
}

function getFilteredWebdavItems() {
  const q = (WD.filter || '').trim().toLowerCase();
  if (!q) return WD.items;
  return WD.items.filter(it => String(it.name || '').toLowerCase().includes(q));
}

function webdavBusy(t) {
  return t?.state === 'downloading' || t?.state === 'importing';
}

function webdavTaskMatches(it, task) {
  return task && it.sourceId === task.sourceId && it.path === task.path &&
    (!it.revision || task.revision === it.revision);
}

function renderWebdavActiveTaskBar(visibleItems) {
  const bar = document.getElementById('webdavActiveTaskBar');
  const titleEl = document.getElementById('webdavTaskTitle');
  const metaEl = document.getElementById('webdavTaskMeta');
  const cancelBtn = document.getElementById('webdavTaskCancelBtn');
  const progEl = document.getElementById('webdavTaskProg');
  const fillEl = document.getElementById('webdavTaskProgFill');
  if (!bar || !titleEl || !metaEl || !cancelBtn || !progEl || !fillEl) return;

  const task = WD.activeTask;
  const isActive = webdavBusy(task);
  const inMainList = isActive && visibleItems.some(it => webdavTaskMatches(it, task));
  if (!isActive || inMainList) {
    bar.style.display = 'none';
    return;
  }

  bar.style.display = 'flex';
  titleEl.textContent = task.title || '电子书';
  if (task.state === 'downloading') {
    metaEl.textContent = WD.cancelPending
      ? '取消中…'
      : (task.message || (task.percent > 0 ? '下载中 ' + task.percent + '%' : '准备下载…'));
    if (task.percent > 0) {
      progEl.classList.remove('is-indeterminate');
      fillEl.style.width = Math.min(99, task.percent) + '%';
    } else {
      progEl.classList.add('is-indeterminate');
      fillEl.style.width = '';
    }
    cancelBtn.style.display = '';
    cancelBtn.disabled = !!WD.cancelPending;
    cancelBtn.textContent = WD.cancelPending ? '取消中…' : '取消';
  } else {
    metaEl.textContent = task.message || '正在加入书架…';
    progEl.classList.add('is-indeterminate');
    fillEl.style.width = '';
    cancelBtn.style.display = 'none';
  }
}

function buildWebdavRowActionHtml(it, idx, task, busyOther) {
  const isCurrent = webdavTaskMatches(it, task);
  if (isCurrent && task.state === 'downloading') {
    const pct = task.percent > 0 ? task.percent : 8;
    if (WD.cancelPending) {
      return `<button type="button" class="btn btn-soft btn-xs zlib-dl-btn is-busy" disabled><span class="zlib-dl-prog" style="width:${pct}%"></span><span class="zlib-dl-lbl">取消中…</span></button>`;
    }
    return `<button type="button" class="btn btn-soft btn-xs zlib-dl-btn is-busy is-cancellable" title="点击取消下载" onclick="cancelWebdavDownload()"><span class="zlib-dl-prog" style="width:${pct}%"></span><span class="zlib-dl-lbl">${task.percent > 0 ? task.percent + '%' : '下载中'}</span><svg class="ic ic-xs zlib-dl-x" viewBox="0 0 24 24" aria-hidden="true"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg></button>`;
  }
  if (isCurrent && task.state === 'importing') {
    return `<button type="button" class="btn btn-soft btn-xs zlib-dl-btn is-busy" disabled><span class="zlib-dl-prog" style="width:100%"></span><span class="zlib-dl-lbl">导入中…</span></button>`;
  }
  if (it.imported || it.pendingImport) {
    const lbl = it.imported ? '已在书架' : '待导入';
    return `<span class="zlib-done-tag">${lbl}</span>`;
  }
  return `<button type="button" class="btn btn-soft btn-xs zlib-dl-btn" ${busyOther ? 'disabled' : ''} onclick="startWebdavDownload(${idx})">下载</button>`;
}

function renderWebdavList() {
  renderWebdavBreadcrumbs();
  const visible = getFilteredWebdavItems();
  const countEl = document.getElementById('webdavDirCount');
  if (countEl) countEl.textContent = WD.listError ? '' : `${visible.length} 项`;

  renderWebdavActiveTaskBar(visible);

  if (WD.listError) {
    renderWebdavStatusBanner(WD.listError);
    const listEl = document.getElementById('webdavList');
    if (listEl) listEl.innerHTML = '';
    return;
  }
  renderWebdavStatusBanner('');

  const listEl = document.getElementById('webdavList');
  if (!listEl) return;
  if (WD.loading && !WD.items.length) {
    listEl.innerHTML = '<div class="zlib-home-note">正在读取目录…</div>';
    return;
  }
  if (visible.length === 0) {
    listEl.innerHTML = `<div class="zlib-home-note">${WD.filter ? '当前目录没有匹配项' : '该目录下暂无支持的电子书'}</div>`;
    return;
  }

  const task = WD.activeTask;
  const isBusy = webdavBusy(task) || WD.starting;
  listEl.onclick = e => {
    const dir = e.target.closest('[data-wd-dir]');
    if (dir) {
      const it = WD.items[Number(dir.dataset.wdDir)];
      if (it?.type === 'dir') navigateWebdavPath(it.path);
      return;
    }
    const title = e.target.closest('.wd-book-title');
    if (title) title.setAttribute('aria-expanded', String(title.getAttribute('aria-expanded') !== 'true'));
  };
  listEl.innerHTML = visible.map((it) => {
    if (it.type === 'dir') {
      return `
        <button type="button" class="wd-dir-row" data-wd-dir="${it.index}">
          <div class="wd-dir-left">
            <div class="wd-dir-icon">
              <svg class="ic ic-sm" viewBox="0 0 24 24"><path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"/></svg>
            </div>
            <div class="wd-dir-name">${escWd(it.name)}</div>
          </div>
          <svg class="ic ic-xs" style="color:var(--muted)" viewBox="0 0 24 24"><polyline points="9 18 15 12 9 6"/></svg>
        </button>
      `;
    }
    const busyOther = isBusy && !webdavTaskMatches(it, task);
    const metaParts = [it.ext, it.sizeText, it.modTime].filter(Boolean);
    const actionHtml = buildWebdavRowActionHtml(it, it.index, task, busyOther);
    const name = it.name.replace(/\.(?:fb2\.zip|epub|pdf|cbz|mobi|azw3|txt|fb2|fbz|html?|docx|rtf)$/i, '') || it.name;
    const tail = name.match(/(?:第?[零〇一二三四五六七八九十百千上下中末终0-9]+[册部卷集篇]|[（(【\[][^）)】\]]{1,8}[）)】\]]|(?:vol\.?\s*)?\d{1,5})$/i)?.[0] || '';
    const stem = name.slice(0, name.length - tail.length);
    return `
      <div class="bs-res-row zlib-res-row">
        <div class="bs-res-main">
          <button type="button" class="wd-book-title" aria-expanded="false" title="${escWd(it.name)}">
            <span class="wd-stem">${escWd(stem)}</span><span class="wd-tail">${escWd(tail)}</span>
            <span class="wd-full">${escWd(it.name)}</span>
          </button>
          <div class="bs-res-meta">${escWd(metaParts.join(' · '))}</div>
        </div>
        <div class="bs-res-act" id="wdAction${it.index}">${actionHtml}</div>
      </div>
    `;
  }).join('');
}

function updateWebdavProgress() {
  const it = WD.items.find(item => webdavTaskMatches(item, WD.activeTask));
  const slot = it && document.getElementById('wdAction' + it.index);
  if (slot) slot.innerHTML = buildWebdavRowActionHtml(it, it.index, WD.activeTask, false);
  renderWebdavActiveTaskBar(slot ? [it] : []);
}

async function startWebdavDownload(idx) {
  const it = WD.items[idx];
  if (!it || it.type !== 'file' || WD.starting || webdavBusy(WD.activeTask)) return;
  if (it.sourceId !== WD.activeId || it.revision !== (getWebdavSourceById(WD.activeId)?.revision || '')) return;
  WD.starting = true;
  WD.pollSeq++;
  WD.cancelPending = false;
  try {
    const r = await fetch('/api/webdav-books/download', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ id: it.sourceId, revision: it.revision, path: it.path, name: it.name, size: it.size || 0 }),
    });
    const d = await r.json();
    if (!r.ok || !d.ok) {
      if (r.status === 401) showAuthGate();
      else toast(d.error || '启动下载失败', 'err');
      if (r.status === 409) loadWebdavStatus(true);
      return;
    }
    WD.activeTask = d.task;
    WD.retryMs = 0;
    scheduleWebdavTaskPoll();
  } catch (_) {
    toast('网络请求失败', 'err');
  } finally {
    WD.starting = false;
    renderWebdavList();
  }
}

async function cancelWebdavDownload() {
  const t = WD.activeTask;
  if (t?.state !== 'downloading' || WD.cancelPending) return;
  WD.cancelPending = true;
  updateWebdavProgress();
  try {
    const r = await fetch('/api/webdav-books/download/cancel?id=' + encodeURIComponent(t.taskId), { method: 'POST' });
    if (!r.ok) throw new Error();
  } catch (_) {
    if (WD.activeTask?.taskId === t.taskId) {
      WD.cancelPending = false;
      toast('取消失败，请重试', 'err');
    }
  }
  if (WD.activeTask?.taskId === t.taskId) pollWebdavTaskOnce();
}

function scheduleWebdavTaskPoll() {
  clearTimeout(WD.pollTimer);
  WD.pollSeq++;
  if (webdavVisible() && webdavBusy(WD.activeTask)) {
    WD.pollTimer = setTimeout(pollWebdavTaskOnce, WD.retryMs || 850);
  }
}

async function pollWebdavTaskOnce() {
  clearTimeout(WD.pollTimer);
  if (!webdavVisible() || !webdavBusy(WD.activeTask)) return;
  const seq = ++WD.pollSeq;
  const tid = WD.activeTask.taskId;
  try {
    const r = await fetch('/api/webdav-books/download/status?id=' + encodeURIComponent(tid), { cache: 'no-store' });
    const d = await r.json();
    if (seq !== WD.pollSeq) return;
    if (r.status === 401) { showAuthGate(); return; }
    if (!r.ok || !d.ok) throw new Error();
    WD.retryMs = 0;
    const t = d.task;
    WD.activeTask = t;
    if (webdavBusy(t)) {
      updateWebdavProgress();
      scheduleWebdavTaskPoll();
      return;
    }
    WD.cancelPending = false;
    if (t?.state === 'done') {
      const it = WD.items.find(item => webdavTaskMatches(item, t));
      if (it) {
        it.imported = !t.pendingImport;
        it.pendingImport = t.pendingImport;
      }
      if (t.pendingImport || !it) toast(t.message || '下载完成', t.pendingImport ? 'warn' : 'ok');
      refreshStatus();
    } else if (t?.state === 'error') {
      toast(t.message || '下载失败', 'err');
    }
    renderWebdavList();
    if (!t) loadWebdavStatus(true);
  } catch (_) {
    if (seq !== WD.pollSeq) return;
    WD.retryMs = Math.min(12000, WD.retryMs ? WD.retryMs * 2 : 1800);
    scheduleWebdavTaskPoll();
  }
}

// ---- Multi-WebDAV Modal (Two-View + Dirty Check) & Long-Press Drag Reorder ----
function openWebdavBooksModal(mode) {
  if (typeof openModal === 'function') {
    openModal('webdavBooksModal');
  } else {
    const modal = document.getElementById('webdavBooksModal');
    if (modal) modal.classList.add('is-visible', 'is-open');
  }
  if (mode === 'add' || WD.sources.length === 0) {
    openWebdavEditView('');
  } else {
    showWebdavModalListView();
  }
}

function resetWebdavEditSession() {
  WD.deviceSeq++;
  WD.useDevice = false;
  WD.deviceRevision = '';
  document.getElementById('wdDeviceInfo')?.replaceChildren();
  invalidateWebdavTest();
  document.getElementById('wdPassInput').value = '';
}

function closeWebdavBooksModal() {
  resetWebdavEditSession();
  if (typeof closeModal === 'function') {
    closeModal('webdavBooksModal');
  } else {
    const modal = document.getElementById('webdavBooksModal');
    if (modal) modal.classList.remove('is-open', 'is-visible');
  }
  cancelWebdavDrag();
}

function showWebdavModalListView() {
  resetWebdavEditSession();
  WD.modalView = 'list';
  cancelWebdavDrag();
  const titleEl = document.getElementById('wdModalTitle');
  const backBtn = document.getElementById('wdModalBackBtn');
  const listView = document.getElementById('wdModalListView');
  const editView = document.getElementById('wdModalEditView');
  const listActs = document.getElementById('wdListActions');
  const editActs = document.getElementById('wdEditActions');
  if (titleEl) titleEl.textContent = 'WebDAV 书库';
  if (backBtn) backBtn.style.display = 'none';
  if (listView) listView.classList.add('is-active');
  if (editView) editView.classList.remove('is-active');
  if (listActs) listActs.style.display = 'grid';
  if (editActs) editActs.style.display = 'none';
  renderWebdavModalSourceList();
}

function openWebdavEditView(id) {
  invalidateWebdavTest();
  WD.modalView = 'edit';
  WD.advOpen = false;
  document.getElementById('wdAdvCollapse').classList.remove('is-open');
  document.getElementById('wdAdvArrow').classList.remove('is-open');
  cancelWebdavDrag();
  if (document.activeElement && typeof document.activeElement.blur === 'function') {
    document.activeElement.blur();
  }
  const listView = document.getElementById('wdModalListView');
  const editView = document.getElementById('wdModalEditView');
  const listActs = document.getElementById('wdListActions');
  const editActs = document.getElementById('wdEditActions');
  const backBtn = document.getElementById('wdModalBackBtn');
  if (listView) listView.classList.remove('is-active');
  if (editView) editView.classList.add('is-active');
  if (listActs) listActs.style.display = 'none';
  if (editActs) editActs.style.display = 'grid';
  if (backBtn) backBtn.style.display = WD.sources.length > 0 ? '' : 'none';
  if (id) {
    selectWebdavSourceForEdit(id);
  } else {
    startAddWebdavSource();
  }
  setupWebdavConnectionMode(getWebdavSourceById(id));
}

function renderWebdavModalSourceList() {
  const listEl = document.getElementById('wdSourceList');
  if (!listEl) return;
  if (WD.sources.length === 0) {
    listEl.innerHTML = '<div class="zlib-home-note" style="padding:18px 4px">暂无书库，点击下方按钮添加</div>';
    return;
  }
  listEl.innerHTML = WD.sources.map(s => `
    <div class="wd-source-item${WD.activeId === s.id ? ' is-selected' : ''}" data-wd-id="${escWd(s.id)}">
      ${WD.sources.length > 1 ? '<span class="wd-grip" title="拖动排序" aria-label="拖动排序，可用上下键移动" role="button" tabindex="0"><svg class="ic ic-sm" viewBox="0 0 24 24"><path d="M5 8h14M5 12h14M5 16h14"/></svg></span>' : ''}
      <div class="wd-source-meta" role="button" tabindex="0" aria-label="编辑${escWd(s.name)}">
        <div class="wd-source-name">${escWd(s.name)}</div>
        <div class="wd-source-url">${s.useDevice ? '引用设备页配置' : escWd(s.hostHint || s.url)}</div>
      </div>
      ${WD.activeId === s.id ? '<svg class="ic ic-sm wd-picked" aria-label="当前书库" viewBox="0 0 24 24"><polyline points="5 12 10 17 19 7"/></svg>' : ''}
      <button type="button" class="wd-source-del" title="删除" aria-label="删除">
        <svg class="ic ic-sm" viewBox="0 0 24 24"><polyline points="3 6 5 6 21 6"/><path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/><path d="M10 11v6"/><path d="M14 11v6"/><path d="M9 6V4a1 1 0 0 1 1-1h4a1 1 0 0 1 1 1v2"/></svg>
      </button>
    </div>
  `).join('');
  bindWebdavSourceDragEvents(listEl);
}

function bindWebdavSourceDragEvents(listEl) {
  listEl.querySelectorAll('.wd-source-item').forEach(item => {
    const id = item.dataset.wdId;
    item.querySelector('.wd-source-del').onclick = () => deleteWebdavSource(id);
    const meta = item.querySelector('.wd-source-meta');
    meta.onclick = () => openWebdavEditView(id);
    meta.onkeydown = e => {
      if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); meta.click(); }
    };
    const grip = item.querySelector('.wd-grip');
    if (!grip) return;
    grip.onkeydown = e => {
      if (WD.savingOrder || !['ArrowUp', 'ArrowDown'].includes(e.key)) return;
      e.preventDefault();
      const next = e.key === 'ArrowUp' ? item.previousElementSibling : item.nextElementSibling;
      if (!next) return;
      if (next === item.previousElementSibling) listEl.insertBefore(item, next);
      else listEl.insertBefore(next, item);
      saveWebdavOrder(listEl);
    };
    grip.onpointerdown = e => {
      if (WD.savingOrder || WD.drag || !e.isPrimary || e.button !== 0) return;
      e.preventDefault();
      const pointer = e.pointerId;
      item.classList.add('is-dragging');
      // Capture on the parent so moving a child never loses the gesture.
      listEl.setPointerCapture(pointer);
      listEl.onpointermove = mv => {
        if (mv.pointerId !== pointer) return;
        const scroller = listEl.closest('.settings-modal-body');
        const bounds = scroller.getBoundingClientRect();
        if (mv.clientY < bounds.top + 24) scroller.scrollTop -= 16;
        if (mv.clientY > bounds.bottom - 24) scroller.scrollTop += 16;
        const before = Array.from(listEl.children).find(el => {
          if (el === item) return false;
          const box = el.getBoundingClientRect();
          return mv.clientY < box.top + box.height / 2;
        });
        if ((before || null) !== item.nextElementSibling) listEl.insertBefore(item, before || null);
      };
      listEl.onpointerup = up => {
        if (up.pointerId !== pointer) return;
        cancelWebdavDrag();
        saveWebdavOrder(listEl);
      };
      listEl.onpointercancel = listEl.onlostpointercapture = () => {
        cancelWebdavDrag();
        renderWebdavModalSourceList();
      };
      WD.drag = { item, listEl, pointer };
    };
  });
}

function cancelWebdavDrag() {
  if (!WD.drag) return;
  const { item, listEl, pointer } = WD.drag;
  WD.drag = null;
  listEl.onpointermove = listEl.onpointerup = listEl.onpointercancel = listEl.onlostpointercapture = null;
  item.classList.remove('is-dragging');
  if (listEl.hasPointerCapture(pointer)) listEl.releasePointerCapture(pointer);
}

async function saveWebdavOrder(listEl) {
  const ids = Array.from(listEl.children, el => el.dataset.wdId);
  if (ids.every((id, i) => id === WD.sources[i]?.id)) return;
  WD.savingOrder = true;
  const seq = ++WD.statusSeq;
  try {
    const r = await fetch('/api/webdav-books/source/reorder', {
      method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ ids }),
    });
    const d = await r.json();
    if (!r.ok || !d.ok || !Array.isArray(d.sources)) throw new Error();
    if (seq === WD.statusSeq) {
      applyWebdavSources(d);
      renderWebdavEntryState();
    }
  } catch (_) {
    toast('排序未保存，请重试', 'err');
  } finally {
    WD.savingOrder = false;
    renderWebdavModalSourceList();
  }
}

function invalidateWebdavTest() {
  WD.testSeq++;
  WD.modalTesting = false;
  const btn = document.getElementById('wdTestBtn');
  syncWebdavSaveBtnState();
  btn.textContent = '测试连接';
  setWebdavFormMsg('');
}

function setWebdavFormMsg(msg, tone) {
  const el = document.getElementById('wdFormMsg');
  if (!el) return;
  if (!msg) {
    el.style.display = 'none';
    el.className = 'wd-form-msg';
    el.textContent = '';
    return;
  }
  el.style.display = 'block';
  el.className = 'wd-form-msg' + (tone === 'ok' ? ' is-ok' : (tone === 'err' ? ' is-err' : ''));
  el.textContent = msg;
}

// Manual credentials stay in their own fields. A linked library only submits
// the revision shown here, never a second copy of the device credentials.
function setupWebdavConnectionMode(source) {
  const form = document.querySelector('#wdModalEditView .sync-box');
  if (!document.getElementById('wdDeviceRow')) {
    form.insertAdjacentHTML('afterbegin', `
      <div class="dav-toggle-row" id="wdDeviceRow">
        <label for="wdDeviceSwitch">使用设备页 WebDAV 配置</label>
        <button type="button" class="switch" role="switch" aria-label="使用设备页 WebDAV 配置"
          aria-checked="false" id="wdDeviceSwitch"></button>
      </div>
      <div class="wd-form-msg" id="wdDeviceInfo" role="status" style="overflow-wrap:anywhere"></div>`);
    document.getElementById('wdDeviceSwitch').onclick = () => setWebdavDeviceMode(!WD.useDevice);
  }
  // Existing accounts keep their connection type. Switching types must not
  // overwrite an independently configured source or expose a stored password.
  document.getElementById('wdDeviceRow').style.display = source ? 'none' : '';
  setWebdavDeviceMode(!!source?.useDevice);
}

async function setWebdavDeviceMode(enabled) {
  const seq = ++WD.deviceSeq;
  invalidateWebdavTest();
  WD.useDevice = enabled;
  WD.deviceRevision = '';
  const toggle = document.getElementById('wdDeviceSwitch');
  toggle.classList.toggle('is-on', enabled);
  toggle.setAttribute('aria-checked', String(enabled));
  const info = document.getElementById('wdDeviceInfo');
  info.replaceChildren();
  info.style.display = enabled ? 'block' : 'none';
  const name = document.getElementById('wdNameInput');
  if (!name.dataset.manualHint) name.dataset.manualHint = name.placeholder;
  name.placeholder = enabled ? '设备 WebDAV' : name.dataset.manualHint;
  const fields = [
    document.getElementById('wdUrlInput').closest('.dav-field'),
    document.getElementById('wdUserInput').closest('.wd-form-grid'),
    document.getElementById('wdAdvCollapse').parentElement,
  ];
  for (const el of fields) el.style.display = enabled ? 'none' : '';
  document.getElementById('wdSaveBtn').textContent = '保存';
  syncWebdavSaveBtnState();
  if (!enabled) return;
  info.textContent = '正在读取设备配置…';
  try {
    const res = await fetch('/api/webdav-books/status?device=1', { cache: 'no-store' });
    const data = await res.json();
    if (seq !== WD.deviceSeq) return;
    if (res.status === 401) { showAuthGate(); return; }
    if (!res.ok || !data.ok || !data.revision || !data.url) {
      throw new Error(data.error || '未能读取设备 WebDAV 配置');
    }
    WD.deviceRevision = data.revision;
    const changed = WD.editingId && WD.initialSnap?.revision !== data.revision;
    info.textContent = changed ? '地址或账号已变更，请确认新配置' : (WD.editingId ? '引用设备页配置' : '');
    for (const value of [data.url, data.username ? '账号 · ' + data.username : '匿名访问']) {
      const line = document.createElement('div');
      line.textContent = value;
      info.append(line);
    }
    if (changed) document.getElementById('wdSaveBtn').textContent = '确认变更';
  } catch (e) {
    if (seq !== WD.deviceSeq) return;
    info.textContent = e.message || '暂时无法读取设备配置';
    const retry = document.createElement('button');
    retry.type = 'button';
    retry.className = 'btn btn-soft btn-xs';
    retry.textContent = '重试';
    retry.onclick = () => setWebdavDeviceMode(true);
    info.append(' ', retry);
  }
  syncWebdavSaveBtnState();
}

function captureWebdavFormSnapshot() {
  return {
    name: (document.getElementById('wdNameInput')?.value || '').trim(),
    url: (document.getElementById('wdUrlInput')?.value || '').trim(),
    username: (document.getElementById('wdUserInput')?.value || '').trim(),
    proxyUrl: (document.getElementById('wdProxyInput')?.value || '').trim(),
    insecure: !!WD.formInsecure,
  };
}

function isWebdavFormDirty() {
  const cur = captureWebdavFormSnapshot();
  if (!WD.editingId) {
    return cur.url.length > 0;
  }
  const snap = WD.initialSnap;
  if (!snap) return true;
  if (cur.name !== snap.name || cur.url !== snap.url || cur.username !== snap.username || cur.proxyUrl !== snap.proxyUrl || cur.insecure !== snap.insecure) {
    return true;
  }
  if (WD.pwdDirty) {
    const passVal = document.getElementById('wdPassInput')?.value || '';
    if (passVal !== '' || WD.pwdCleared) return true;
  }
  return false;
}

function syncWebdavSaveBtnState() {
  const btn = document.getElementById('wdSaveBtn');
  if (!btn) return;
  const test = document.getElementById('wdTestBtn');
  if (WD.useDevice) {
    const changed = WD.editingId && WD.deviceRevision !== WD.initialSnap?.revision;
    test.disabled = WD.modalTesting || WD.modalSaving || !WD.deviceRevision || !!changed;
    btn.disabled = WD.modalSaving || !WD.deviceRevision || !(changed || !WD.editingId || isWebdavFormDirty());
  } else {
    test.disabled = WD.modalTesting || WD.modalSaving;
    btn.disabled = WD.modalSaving || !document.getElementById('wdUrlInput').value.trim() || !isWebdavFormDirty();
  }
  const toggle = document.getElementById('wdDeviceSwitch');
  if (toggle) toggle.disabled = WD.modalSaving;
}

function startAddWebdavSource() {
  WD.editingId = '';
  WD.pwdDirty = true;
  WD.pwdCleared = false;
  WD.formInsecure = false;
  WD.initialSnap = null;
  const titleEl = document.getElementById('wdModalTitle');
  if (titleEl) titleEl.textContent = '新增书库';
  document.getElementById('wdNameInput').value = '';
  document.getElementById('wdUrlInput').value = '';
  document.getElementById('wdUserInput').value = '';
  const passEl = document.getElementById('wdPassInput');
  passEl.value = '';
  passEl.placeholder = '可选';
  document.getElementById('wdPwdClearBtn').style.display = 'none';
  document.getElementById('wdProxyInput').value = '';
  syncWebdavInsecureSwitch();
  setWebdavFormMsg('');
  const saveBtn = document.getElementById('wdSaveBtn');
  if (saveBtn) saveBtn.textContent = '保存';
  syncWebdavSaveBtnState();
}

function selectWebdavSourceForEdit(id) {
  const s = getWebdavSourceById(id);
  if (!s) {
    startAddWebdavSource();
    return;
  }
  WD.editingId = s.id;
  WD.pwdDirty = false;
  WD.pwdCleared = false;
  WD.formInsecure = !!s.insecureSkipVerify;
  const titleEl = document.getElementById('wdModalTitle');
  if (titleEl) titleEl.textContent = '编辑书库';
  document.getElementById('wdNameInput').value = s.name || '';
  document.getElementById('wdUrlInput').value = s.url || '';
  document.getElementById('wdUserInput').value = s.username || '';
  document.getElementById('wdProxyInput').value = s.proxyUrl || '';
  const passEl = document.getElementById('wdPassInput');
  const clearBtn = document.getElementById('wdPwdClearBtn');
  if (s.hasPassword) {
    passEl.value = WD_PWD_MASK;
    passEl.placeholder = '输入新密码以替换';
    if (clearBtn) clearBtn.style.display = 'flex';
  } else {
    passEl.value = '';
    passEl.placeholder = '可选';
    if (clearBtn) clearBtn.style.display = 'none';
  }
  syncWebdavInsecureSwitch();
  setWebdavFormMsg('');
  WD.initialSnap = { ...captureWebdavFormSnapshot(), revision: s.revision };
  const saveBtn = document.getElementById('wdSaveBtn');
  if (saveBtn) saveBtn.textContent = '保存';
  syncWebdavSaveBtnState();
}

function onWebdavPwdFocus() {
  const passEl = document.getElementById('wdPassInput');
  if (WD.editingId && !WD.pwdDirty && passEl && passEl.value === WD_PWD_MASK) {
    passEl.value = '';
  }
}

function onWebdavPwdInput() {
  WD.pwdDirty = true;
  WD.pwdCleared = false;
  syncWebdavSaveBtnState();
}

function onWebdavPwdBlur() {
  const passEl = document.getElementById('wdPassInput');
  const s = getWebdavSourceById(WD.editingId);
  if (s && s.hasPassword && !WD.pwdCleared && passEl && passEl.value === '') {
    WD.pwdDirty = false;
    passEl.value = WD_PWD_MASK;
  }
  syncWebdavSaveBtnState();
}

function clearWebdavSavedPwd() {
  invalidateWebdavTest();
  WD.pwdDirty = true;
  WD.pwdCleared = true;
  const passEl = document.getElementById('wdPassInput');
  const clearBtn = document.getElementById('wdPwdClearBtn');
  if (passEl) {
    passEl.value = '';
    passEl.placeholder = '已清空，可直接输入新密码';
    passEl.focus();
  }
  if (clearBtn) clearBtn.style.display = 'none';
  syncWebdavSaveBtnState();
}

function toggleWebdavAdvanced() {
  WD.advOpen = !WD.advOpen;
  const col = document.getElementById('wdAdvCollapse');
  const arr = document.getElementById('wdAdvArrow');
  if (col) col.classList.toggle('is-open', WD.advOpen);
  if (arr) arr.classList.toggle('is-open', WD.advOpen);
}

function toggleWebdavInsecure() {
  invalidateWebdavTest();
  WD.formInsecure = !WD.formInsecure;
  syncWebdavInsecureSwitch();
  syncWebdavSaveBtnState();
}

function syncWebdavInsecureSwitch() {
  const sw = document.getElementById('wdInsecureSwitch');
  if (!sw) return;
  sw.classList.toggle('is-on', WD.formInsecure);
  sw.setAttribute('aria-checked', String(WD.formInsecure));
}

function webdavPasswordNeedsReset() {
  if (WD.useDevice) return false;
  const source = getWebdavSourceById(WD.editingId);
  if (!source?.hasPassword || WD.pwdDirty) return false;
  const form = captureWebdavFormSnapshot();
  if (form.username !== (source.username || '')) return true;
  try {
    const url = new URL(form.url.includes('://') ? form.url : 'https://' + form.url);
    return url.origin !== new URL(source.url).origin;
  } catch (_) {
    return true;
  }
}

function collectWebdavFormPayload() {
  if (WD.useDevice) {
    return {
      id: WD.editingId, revision: WD.initialSnap?.revision || '',
      name: document.getElementById('wdNameInput').value.trim(),
      deviceRevision: WD.deviceRevision,
    };
  }
  const passEl = document.getElementById('wdPassInput');
  const keepPassword = !!(WD.editingId && !WD.pwdDirty && !webdavPasswordNeedsReset());
  return {
    id: WD.editingId || '',
    revision: WD.initialSnap?.revision || '',
    name: (document.getElementById('wdNameInput')?.value || '').trim(),
    url: (document.getElementById('wdUrlInput')?.value || '').trim(),
    username: (document.getElementById('wdUserInput')?.value || '').trim(),
    password: WD.pwdDirty ? (passEl?.value || '') : '',
    keepPassword,
    insecureSkipVerify: !!WD.formInsecure,
    proxyUrl: (document.getElementById('wdProxyInput')?.value || '').trim(),
  };
}

async function testWebdavSourceForm() {
  if (WD.modalTesting) return;
  if (webdavPasswordNeedsReset()) {
    setWebdavFormMsg('服务器或账号已变更，请重新输入或清空密码', 'err');
    return;
  }
  const payload = collectWebdavFormPayload();
  if (WD.useDevice ? !payload.deviceRevision : !payload.url) {
    setWebdavFormMsg('请先填写 WebDAV 地址', 'err');
    return;
  }
  const btn = document.getElementById('wdTestBtn');
  const seq = ++WD.testSeq;
  WD.modalTesting = true;
  if (btn) { btn.disabled = true; btn.textContent = '测试中…'; }
  setWebdavFormMsg('');
  const started = Date.now();
  let response;
  try {
    response = await fetch('/api/webdav-books/source/test', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    });
    const body = await response.text();
    if (seq !== WD.testSeq) return;
    const status = `HTTP ${response.status}`;
    if (!body.trim()) {
      setWebdavFormMsg(`Kindle 返回了空响应（${status}）`, 'err');
      return;
    }
    let d;
    try {
      d = JSON.parse(body);
    } catch (_) {
      setWebdavFormMsg(`Kindle 返回的测试结果不是有效的 JSON（${status}）`, 'err');
      return;
    }
    if (!response.ok || d?.ok !== true) {
      const reason = typeof d?.error === 'string' && d.error.trim();
      setWebdavFormMsg(reason || `Kindle 未返回有效的测试结果（${status}）`, 'err');
      return;
    }
    setWebdavFormMsg(`连接成功（检测到 ${d.count || 0} 项）`, 'ok');
  } catch (err) {
    if (seq !== WD.testSeq) return;
    const seconds = Math.round((Date.now() - started) / 1000);
    const elapsed = seconds > 0 ? `（已等待 ${seconds} 秒）` : '';
    let reason = '未收到 Kindle 的响应，请检查与 Kindle 的连接';
    if (response) reason = `读取 Kindle 的测试结果时中断（HTTP ${response.status}）`;
    else if (err?.name === 'AbortError') reason = '测试请求已取消';
    else if (err?.name === 'TimeoutError') reason = '等待 Kindle 响应超时';
    else if (navigator.onLine === false) reason = '浏览器已离线，请检查 Wi-Fi 连接';
    setWebdavFormMsg(reason + elapsed, 'err');
  } finally {
    if (seq === WD.testSeq) {
      WD.modalTesting = false;
      btn.disabled = false;
      btn.textContent = '测试连接';
    }
  }
}

async function saveWebdavSourceForm() {
  if (WD.modalSaving) return;
  if (webdavPasswordNeedsReset()) {
    setWebdavFormMsg('服务器或账号已变更，请重新输入或清空密码', 'err');
    return;
  }
  const payload = collectWebdavFormPayload();
  if (WD.useDevice ? !payload.deviceRevision : !payload.url) {
    setWebdavFormMsg('请填写 WebDAV 地址', 'err');
    return;
  }
  const btn = document.getElementById('wdSaveBtn');
  invalidateWebdavTest();
  WD.modalSaving = true;
  syncWebdavSaveBtnState();
  if (btn) { btn.disabled = true; btn.textContent = '保存中…'; }
  setWebdavFormMsg('');
  try {
    const r = await fetch('/api/webdav-books/source/save', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    });
    const d = await r.json();
    if (!r.ok || !d.ok) {
      setWebdavFormMsg(d?.error || '保存失败', 'err');
      return;
    }
    ++WD.statusSeq;
    applyWebdavSources(d);
    renderWebdavEntryState();
    if (webdavVisible() && WD.configured && (WD.activeId === d.savedId || !WD.items.length)) {
      loadWebdavDir(WD.currentPath);
    }
    closeWebdavBooksModal();
  } catch (_) {
    setWebdavFormMsg('网络请求失败', 'err');
  } finally {
    WD.modalSaving = false;
    syncWebdavSaveBtnState();
    if (btn && btn.textContent === '保存中…') {
      btn.textContent = WD.useDevice && WD.editingId && WD.initialSnap?.revision !== WD.deviceRevision ? '确认变更' : '保存';
    }
  }
}

function deleteWebdavSource(id) {
  if (!id) return;
  const s = getWebdavSourceById(id);
  const label = s ? (s.name || s.hostHint || '该书库') : '该书库';
  if (typeof openConfirm === 'function') {
    const message = s?.useDevice ? `移除「${label}」的引用？设备页配置将保留。` : `确定删除「${label}」吗？`;
    openConfirm('删除书库', message, '删除', true, () => {
      performDeleteWebdavSource(id);
    });
    return;
  }
  performDeleteWebdavSource(id);
}

async function performDeleteWebdavSource(id) {
  if (!id) return;
  try {
    const r = await fetch('/api/webdav-books/source/delete', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ id }),
    });
    const d = await r.json();
    if (!r.ok || !d.ok) {
      if (typeof toast === 'function') toast(d?.error || '删除失败', 'err');
      return;
    }
    ++WD.statusSeq;
    const previous = WD.activeId;
    applyWebdavSources(d);
    if (WD.editingId === id) {
      WD.editingId = '';
    }
    if (WD.sources.length === 0) {
      openWebdavEditView('');
    } else {
      renderWebdavModalSourceList();
    }
    renderWebdavEntryState();
    if (webdavVisible() && WD.configured && WD.activeId !== previous) loadWebdavDir('/');
  } catch (_) {
    if (typeof toast === 'function') toast('删除请求失败', 'err');
  }
}
