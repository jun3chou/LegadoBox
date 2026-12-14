/* Kindle File Manager (/mnt/us) */
(function () {
  'use strict';

  const FM_ICON_FOLDER = '<svg class="ic ic-sm" viewBox="0 0 24 24"><path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"/></svg>';
  const FM_ICON_FILE = '<svg class="ic ic-sm" viewBox="0 0 24 24"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><polyline points="14 2 14 8 20 8"/></svg>';
  const FM_ICON_TEXT = '<svg class="ic ic-sm" viewBox="0 0 24 24"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><polyline points="14 2 14 8 20 8"/><line x1="16" y1="13" x2="8" y2="13"/><line x1="16" y1="17" x2="8" y2="17"/></svg>';
  const FM_ICON_LOCK = '<svg class="ic ic-xs" viewBox="0 0 24 24"><rect x="3" y="11" width="18" height="11" rx="2"/><path d="M7 11V7a5 5 0 0 1 10 0v4"/></svg>';
  const FM_ICON_DL = '<svg class="ic ic-sm" viewBox="0 0 24 24"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="7 10 12 15 17 10"/><line x1="12" y1="15" x2="12" y2="3"/></svg>';
  const FM_ICON_MORE = '<svg class="ic ic-sm" viewBox="0 0 24 24"><circle cx="12" cy="5" r="1.4" fill="currentColor"/><circle cx="12" cy="12" r="1.4" fill="currentColor"/><circle cx="12" cy="19" r="1.4" fill="currentColor"/></svg>';
  const FM_ICON_CHECK = '<svg class="ic ic-xs" viewBox="0 0 24 24"><polyline points="20 6 9 17 4 12"/></svg>';
  const FM_ICON_CHEV = '<svg class="ic ic-xs fm-crumb-sep" viewBox="0 0 24 24"><polyline points="9 18 15 12 9 6"/></svg>';
  const FM_ICON_HOME = '<svg class="ic ic-xs" viewBox="0 0 24 24"><path d="M3 9l9-7 9 7v11a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/></svg>';

  const FM_STATE = {
    loaded: false,
    hydrated: false,
    loading: false,
    path: '',
    readOnly: false,
    writeBlockedReason: '',
    items: [],
    sort: localStorage.getItem('kd_files_sort') || 'name',
    showHidden: localStorage.getItem('kd_files_hidden') === '1',
    multiMode: false,
    selectedPaths: [],
    rowMenuPath: '',
    dirViewMemory: {},
    nameMode: 'mkdir',
    nameTargetPath: '',
    movePaths: [],
    moveDir: '',
    moveDirs: [],
    moveReadOnly: false,
    previewPath: '',
    previewName: '',
    previewMode: 'head',
    previewTruncated: false,
    previewWrap: localStorage.getItem('kd_files_wrap') !== '0',
    previewContent: ''
  };

  let _fmDismissTimer = 0;
  let _fmSuppressGhostClickUntil = 0;

  if (typeof S === 'object' && S) {
    S.filesPath = '';
  }

  function fmtShortTime(ts) {
    if (!ts || ts <= 0) return '';
    const d = new Date(ts * 1000);
    const pad = (n) => (n < 10 ? '0' + n : '' + n);
    const now = new Date();
    const mm = pad(d.getMonth() + 1);
    const dd = pad(d.getDate());
    const hh = pad(d.getHours());
    const mi = pad(d.getMinutes());
    if (d.getFullYear() === now.getFullYear()) {
      return `${mm}-${dd} ${hh}:${mi}`;
    }
    return `${d.getFullYear()}-${mm}-${dd}`;
  }

  function getParentRel(rel) {
    if (!rel) return '';
    const idx = rel.lastIndexOf('/');
    return idx >= 0 ? rel.slice(0, idx) : '';
  }

  function pathDepth(rel) {
    if (!rel) return 0;
    return rel.split('/').filter(Boolean).length;
  }

  function computeNavDir(prevPath, nextPath, wasLoaded) {
    if (!wasLoaded || nextPath === prevPath) return 'none';
    if (prevPath === '' || nextPath.startsWith(prevPath + '/') || pathDepth(nextPath) > pathDepth(prevPath)) {
      return 'forward';
    }
    return 'back';
  }

  function getFmListRenderTarget() {
    return document.getElementById('fmListInner') || document.getElementById('fmList');
  }

  function saveFilesViewMemory() {
    if (!FM_STATE.loaded) return;
    const listEl = document.getElementById('fmList');
    if (!listEl || listEl.clientHeight <= 0) return;
    const searchEl = document.getElementById('fmSearch');
    FM_STATE.dirViewMemory[FM_STATE.path] = {
      scrollTop: listEl.scrollTop,
      query: searchEl ? searchEl.value : ''
    };
  }

  function isAnyFmPopoverOpen() {
    return ['fmUploadMenu', 'fmMoreMenu', 'fileRowMenu'].some(id =>
      document.getElementById(id)?.classList.contains('is-open')
    );
  }

  function syncFmMenuBackdrop() {
    document.getElementById('fmMenuBackdrop')?.classList.toggle('is-open', isAnyFmPopoverOpen());
  }

  function positionFixedPopover(menu, anchorEl, width) {
    if (!menu || !anchorEl) return;
    const rect = anchorEl.getBoundingClientRect();
    const menuW = width || 180;
    const left = Math.max(12, Math.min(window.innerWidth - menuW - 12, rect.right - menuW));
    menu.style.left = left + 'px';
    menu.style.right = 'auto';
    menu.style.width = menuW + 'px';
    const menuH = Math.max(menu.offsetHeight || 0, 120);
    const spaceBelow = window.innerHeight - rect.bottom - 12;
    if (spaceBelow < menuH && rect.top > menuH + 12) {
      menu.style.top = 'auto';
      menu.style.bottom = (window.innerHeight - rect.top + 6) + 'px';
      menu.style.transformOrigin = 'bottom right';
    } else {
      menu.style.bottom = 'auto';
      menu.style.top = (rect.bottom + 6) + 'px';
      menu.style.transformOrigin = 'top right';
    }
  }

  function closeFilesPopovers() {
    document.getElementById('fmUploadMenu')?.classList.remove('is-open');
    document.getElementById('fmMoreMenu')?.classList.remove('is-open');
    document.getElementById('fileRowMenu')?.classList.remove('is-open');
    document.getElementById('fmMenuBackdrop')?.classList.remove('is-open');
    FM_STATE.rowMenuPath = '';
  }

  function toggleFmUploadMenu(e) {
    if (e) e.stopPropagation();
    if (FM_STATE.readOnly) {
      toast(FM_STATE.writeBlockedReason || '当前目录只读', 'warn');
      return;
    }
    const menu = document.getElementById('fmUploadMenu');
    if (!menu) return;
    if (menu.classList.contains('is-open')) {
      closeFilesPopovers();
      return;
    }
    if (typeof closeAllCSelects === 'function') closeAllCSelects();
    document.getElementById('serviceMenu')?.classList.remove('is-open');
    document.getElementById('fmMoreMenu')?.classList.remove('is-open');
    document.getElementById('fileRowMenu')?.classList.remove('is-open');
    FM_STATE.rowMenuPath = '';
    positionFixedPopover(menu, e?.currentTarget || document.getElementById('fmUploadBtn'), 180);
    menu.classList.add('is-open');
    syncFmMenuBackdrop();
  }

  function toggleFmMoreMenu(e) {
    if (e) e.stopPropagation();
    const menu = document.getElementById('fmMoreMenu');
    if (!menu) return;
    if (menu.classList.contains('is-open')) {
      closeFilesPopovers();
      return;
    }
    if (typeof closeAllCSelects === 'function') closeAllCSelects();
    document.getElementById('serviceMenu')?.classList.remove('is-open');
    document.getElementById('fmUploadMenu')?.classList.remove('is-open');
    document.getElementById('fileRowMenu')?.classList.remove('is-open');
    FM_STATE.rowMenuPath = '';
    syncFmMoreMenuUI();
    positionFixedPopover(menu, e?.currentTarget || document.getElementById('fmMoreBtn'), 192);
    menu.classList.add('is-open');
    syncFmMenuBackdrop();
  }

  function syncFmMoreMenuUI() {
    ['name', 'time', 'size'].forEach((k) => {
      const el = document.getElementById('fmSortChk_' + k);
      if (el) el.style.opacity = FM_STATE.sort === k ? '1' : '0';
    });
    const mEl = document.getElementById('fmMultiChk');
    if (mEl) mEl.style.opacity = FM_STATE.multiMode ? '1' : '0';
    const hEl = document.getElementById('fmHiddenChk');
    if (hEl) hEl.style.opacity = FM_STATE.showHidden ? '1' : '0';
  }

  function setFilesSort(mode) {
    FM_STATE.sort = ['name', 'time', 'size'].includes(mode) ? mode : 'name';
    localStorage.setItem('kd_files_sort', FM_STATE.sort);
    closeFilesPopovers();
    renderFilesList();
  }

  function toggleFilesHidden() {
    FM_STATE.showHidden = !FM_STATE.showHidden;
    localStorage.setItem('kd_files_hidden', FM_STATE.showHidden ? '1' : '0');
    closeFilesPopovers();
    loadFilesDir(FM_STATE.path, true);
  }

  function invalidateFilesCache() {
    FM_STATE.loaded = false;
  }

  async function loadFilesDir(relPath, force) {
    if (typeof S === 'object' && S && !S.authenticated) return;
    const target = relPath === undefined || relPath === null ? FM_STATE.path : String(relPath);
    if (FM_STATE.loading && !force) return;
    if (FM_STATE.loaded && !force && target === FM_STATE.path) {
      const mem = FM_STATE.dirViewMemory[FM_STATE.path];
      renderFilesView('none', mem ? mem.scrollTop : undefined);
      return;
    }

    const prevPath = FM_STATE.path;
    const wasLoaded = FM_STATE.loaded;
    const listEl = document.getElementById('fmList');
    const searchEl = document.getElementById('fmSearch');
    if (wasLoaded && target !== prevPath) {
      FM_STATE.dirViewMemory[prevPath] = {
        scrollTop: listEl ? listEl.scrollTop : 0,
        query: searchEl ? searchEl.value : ''
      };
    }
    const sameDirScrollTop = (wasLoaded && target === prevPath && listEl) ? listEl.scrollTop : 0;

    FM_STATE.loading = true;
    closeFilesPopovers();
    const renderEl = getFmListRenderTarget();
    if (renderEl && !FM_STATE.loaded && !FM_STATE.hydrated) {
      renderEl.innerHTML = renderFilesSkeleton();
    }
    try {
      const url = `/api/files?path=${encodeURIComponent(target)}&showHidden=${FM_STATE.showHidden ? '1' : '0'}`;
      const r = await fetch(url, { cache: 'no-store' });
      if (r.status === 401) {
        if (typeof showAuthGate === 'function') showAuthGate();
        return;
      }
      const d = await r.json().catch(() => ({}));
      if (!r.ok || !d.ok) throw new Error(d.error || '加载目录失败');

      const nextPath = d.path || '';
      const navDir = computeNavDir(prevPath, nextPath, wasLoaded);

      FM_STATE.loaded = true;
      FM_STATE.path = nextPath;
      FM_STATE.readOnly = !!d.readOnly;
      FM_STATE.writeBlockedReason = d.writeBlockedReason || '';
      FM_STATE.items = Array.isArray(d.items) ? d.items : [];
      if (typeof S === 'object' && S) S.filesPath = FM_STATE.path;

      let desiredScrollTop = sameDirScrollTop;
      if (navDir === 'forward') {
        if (searchEl) searchEl.value = '';
        if (typeof syncClearBtn === 'function') syncClearBtn('fmSearch', 'fmSearchClear');
        desiredScrollTop = 0;
      } else if (navDir === 'back') {
        const mem = FM_STATE.dirViewMemory[nextPath];
        if (searchEl) searchEl.value = mem ? (mem.query || '') : '';
        if (typeof syncClearBtn === 'function') syncClearBtn('fmSearch', 'fmSearchClear');
        desiredScrollTop = mem ? mem.scrollTop : 0;
      }

      // Drop stale selections when directory reloads
      const validSet = new Set(FM_STATE.items.filter(it => !it.protected).map(it => it.path));
      FM_STATE.selectedPaths = FM_STATE.selectedPaths.filter(p => validSet.has(p));

      renderFilesView(navDir, desiredScrollTop);
      if (FM_STATE.path === '' && typeof window.saveUiSnapshotPatch === 'function') {
        window.saveUiSnapshotPatch('files', {
          path: '',
          readOnly: FM_STATE.readOnly,
          items: FM_STATE.items.slice(0, 40)
        });
      }
      return true;
    } catch (e) {
      const targetEl = getFmListRenderTarget();
      if (targetEl) targetEl.innerHTML = `<div class="empty">${esc(e.message || '加载失败')}</div>`;
      toast(e.message || '加载目录失败', 'err');
    } finally {
      FM_STATE.loading = false;
    }
  }

  function getSortedFilteredFiles() {
    const q = (document.getElementById('fmSearch')?.value || '').trim().toLowerCase();
    const list = FM_STATE.items.filter(it => !q || (it.name || '').toLowerCase().includes(q));
    list.sort((a, b) => {
      if (!!a.isDir !== !!b.isDir) return a.isDir ? -1 : 1;
      if (FM_STATE.sort === 'time') {
        if ((a.modTime || 0) !== (b.modTime || 0)) return (b.modTime || 0) - (a.modTime || 0);
      } else if (FM_STATE.sort === 'size') {
        if (!a.isDir && !b.isDir && (a.size || 0) !== (b.size || 0)) return (b.size || 0) - (a.size || 0);
      }
      return (a.name || '').localeCompare(b.name || '', undefined, { sensitivity: 'base' });
    });
    return list;
  }

  function renderFilesBreadcrumb() {
    const el = document.getElementById('fmCrumb');
    if (!el) return;
    const parts = FM_STATE.path ? FM_STATE.path.split('/').filter(Boolean) : [];
    const segs = [`<button type="button" class="fm-crumb-btn${parts.length === 0 ? ' is-cur' : ''}" title="/mnt/us" onclick="loadFilesDir('', true)">${FM_ICON_HOME}</button>`];
    let acc = '';
    parts.forEach((seg, idx) => {
      acc = acc ? `${acc}/${seg}` : seg;
      const isLast = idx === parts.length - 1;
      segs.push(FM_ICON_CHEV);
      segs.push(`<button type="button" class="fm-crumb-btn${isLast ? ' is-cur' : ''}" data-path="${esc(acc)}" onclick="loadFilesDir(this.dataset.path, true)">${esc(seg)}</button>`);
    });
    el.innerHTML = segs.join('');
    requestAnimationFrame(() => { el.scrollLeft = el.scrollWidth; });
  }

  function updateFilesToolbarState() {
    const upBtn = document.getElementById('fmUpBtn');
    if (upBtn) upBtn.disabled = !FM_STATE.path;

    const uploadBtn = document.getElementById('fmUploadBtn');
    if (uploadBtn) {
      uploadBtn.disabled = FM_STATE.readOnly;
      uploadBtn.title = FM_STATE.readOnly ? (FM_STATE.writeBlockedReason || '只读目录') : '上传';
    }
    const mkdirBtn = document.getElementById('fmMkdirBtn');
    if (mkdirBtn) {
      mkdirBtn.disabled = FM_STATE.readOnly;
      mkdirBtn.title = FM_STATE.readOnly ? (FM_STATE.writeBlockedReason || '只读目录') : '新建文件夹';
    }
    const lockChip = document.getElementById('fmLockChip');
    if (lockChip) {
      if (FM_STATE.readOnly) {
        lockChip.style.display = 'inline-flex';
        lockChip.title = FM_STATE.writeBlockedReason || '只读目录';
      } else {
        lockChip.style.display = 'none';
      }
    }
    syncFmMoreMenuUI();
    updateFilesBatchBar();
  }

  function updateFilesBatchBar() {
    const bar = document.getElementById('fmBatchBar');
    if (!bar) return;
    bar.style.display = FM_STATE.multiMode ? 'flex' : 'none';
    if (!FM_STATE.multiMode) return;
    const cntEl = document.getElementById('fmBatchCount');
    if (cntEl) cntEl.textContent = `已选 ${FM_STATE.selectedPaths.length}`;
    const hasSel = FM_STATE.selectedPaths.length > 0;
    const mvBtn = document.getElementById('fmBatchMoveBtn');
    const delBtn = document.getElementById('fmBatchDelBtn');
    if (mvBtn) mvBtn.disabled = !hasSel;
    if (delBtn) delBtn.disabled = !hasSel;
  }

  function renderFilesList(navDir, desiredScrollTop) {
    const listEl = document.getElementById('fmList');
    const innerEl = getFmListRenderTarget();
    const cntEl = document.getElementById('fmCount');
    if (!innerEl) return;

    const list = getSortedFilteredFiles();
    if (cntEl) cntEl.textContent = `${list.length} 项`;
    updateFilesToolbarState();

    if (!list.length) {
      innerEl.innerHTML = `<div class="empty">${FM_STATE.items.length ? '无匹配项' : '空文件夹'}</div>`;
    } else {
      const selSet = new Set(FM_STATE.selectedPaths);
      innerEl.innerHTML = list.map((it) => {
        const selected = selSet.has(it.path);
        const ico = it.isDir ? FM_ICON_FOLDER : (it.previewable ? FM_ICON_TEXT : FM_ICON_FILE);
        const tStr = fmtShortTime(it.modTime);
        const metaParts = [];
        if (!it.isDir) metaParts.push(fmtBytes(it.size));
        if (tStr) metaParts.push(tStr);
        const lockBadge = it.protected ? `<span class="fm-lock-tag" title="${esc(it.protectReason || '受保护')}">${FM_ICON_LOCK}</span>` : '';

        const dlBtn = !it.isDir
          ? `<a class="mini-btn" title="下载" href="/api/files/download?path=${encodeURIComponent(it.path)}" onclick="event.stopPropagation()">${FM_ICON_DL}</a>`
          : '';
        const moreBtn = `<button type="button" class="mini-btn" title="操作" data-path="${esc(it.path)}" onclick="openFileRowMenu(this.dataset.path, event)">${FM_ICON_MORE}</button>`;
        const checkHtml = FM_STATE.multiMode
          ? `<span class="fm-check${selected ? ' is-sel' : ''}${it.protected ? ' is-dis' : ''}">${selected ? FM_ICON_CHECK : ''}</span>`
          : '';

        return `<div class="fm-row${selected ? ' is-sel' : ''}${it.isDir ? ' is-dir' : ''}${it.previewable ? ' is-prev' : ''}" data-path="${esc(it.path)}" onclick="onFileRowClick(this.dataset.path)">
          <div class="fm-row-main">
            ${checkHtml}
            <span class="fm-ico${it.isDir ? ' is-dir' : ''}">${ico}</span>
            <div class="fm-info">
              <div class="fm-name" title="${esc(it.name)}">${esc(it.name)}</div>
              <div class="fm-sub">${metaParts.join(' · ')}${lockBadge}</div>
            </div>
          </div>
          ${FM_STATE.multiMode ? '' : `<div class="fm-row-actions">${dlBtn}${moreBtn}</div>`}
        </div>`;
      }).join('');
    }

    if (listEl && typeof desiredScrollTop === 'number') {
      const clamped = Math.max(0, desiredScrollTop);
      listEl.scrollTop = clamped;
      requestAnimationFrame(() => {
        if (!listEl) return;
        const maxTop = Math.max(0, listEl.scrollHeight - listEl.clientHeight);
        listEl.scrollTop = Math.min(clamped, maxTop);
        saveFilesViewMemory();
      });
    }

    if (innerEl !== listEl) {
      innerEl.classList.remove('is-anim-forward', 'is-anim-back');
      if (navDir === 'forward' || navDir === 'back') {
        void innerEl.offsetWidth;
        innerEl.classList.add(navDir === 'forward' ? 'is-anim-forward' : 'is-anim-back');
      }
    }
  }

  function renderFilesView(navDir, desiredScrollTop) {
    renderFilesBreadcrumb();
    renderFilesList(navDir, desiredScrollTop);
  }

  function findItemByPath(relPath) {
    return FM_STATE.items.find(it => it.path === relPath) || null;
  }

  function onFileRowClick(relPath) {
    closeFilesPopovers();
    const it = findItemByPath(relPath);
    if (!it) return;
    if (FM_STATE.multiMode) {
      if (it.protected) {
        toast(it.protectReason || '受保护项目不可批量修改', 'warn');
        return;
      }
      const idx = FM_STATE.selectedPaths.indexOf(it.path);
      if (idx >= 0) FM_STATE.selectedPaths.splice(idx, 1);
      else FM_STATE.selectedPaths.push(it.path);
      renderFilesList();
      return;
    }
    if (it.isDir) {
      loadFilesDir(it.path, true);
    } else if (it.previewable) {
      openFilePreview(it.path);
    }
  }

  function goFilesUp() {
    if (!FM_STATE.path) return;
    loadFilesDir(getParentRel(FM_STATE.path), true);
  }

  function onFilesSearchInput() {
    if (typeof syncClearBtn === 'function') syncClearBtn('fmSearch', 'fmSearchClear');
    renderFilesList();
    saveFilesViewMemory();
  }

  function clearFilesSearch() {
    const inp = document.getElementById('fmSearch');
    if (!inp) return;
    inp.value = '';
    if (typeof syncClearBtn === 'function') syncClearBtn('fmSearch', 'fmSearchClear');
    renderFilesList();
    saveFilesViewMemory();
    inp.focus();
  }

  function toggleFilesMultiMode() {
    FM_STATE.multiMode = !FM_STATE.multiMode;
    FM_STATE.selectedPaths = [];
    closeFilesPopovers();
    renderFilesList();
  }

  function filesSelectAllFiltered() {
    const selectable = getSortedFilteredFiles().filter(it => !it.protected).map(it => it.path);
    if (!selectable.length) return;
    const allSel = selectable.every(p => FM_STATE.selectedPaths.includes(p));
    FM_STATE.selectedPaths = allSel ? [] : selectable;
    renderFilesList();
  }

  /* Row Action Popover */
  function openFileRowMenu(relPath, e) {
    if (e) e.stopPropagation();
    const it = findItemByPath(relPath);
    const menu = document.getElementById('fileRowMenu');
    if (!it || !menu) return;

    if (menu.classList.contains('is-open') && FM_STATE.rowMenuPath === relPath) {
      closeFilesPopovers();
      return;
    }

    document.getElementById('serviceMenu')?.classList.remove('is-open');
    document.getElementById('fmUploadMenu')?.classList.remove('is-open');
    document.getElementById('fmMoreMenu')?.classList.remove('is-open');
    if (typeof closeAllCSelects === 'function') closeAllCSelects();

    const protectNote = it.protected
      ? `<div class="popover-note">${FM_ICON_LOCK}<span>${esc(it.protectReason || '受保护，无法修改')}</span></div><div class="popover-sep"></div>`
      : '';
    const actPreview = it.previewable
      ? `<button type="button" class="popover-item" data-path="${esc(it.path)}" onclick="rowMenuPreview(this.dataset.path)"><span class="popover-item-l">${FM_ICON_TEXT}<span>预览</span></span></button>`
      : '';
    const actDl = !it.isDir
      ? `<a class="popover-item" style="text-decoration:none" href="/api/files/download?path=${encodeURIComponent(it.path)}" onclick="closeFilesPopovers()"><span class="popover-item-l">${FM_ICON_DL}<span>下载</span></span></a>`
      : '';
    const disAttr = it.protected ? ' disabled' : '';
    const actRename = `<button type="button" class="popover-item"${disAttr} data-path="${esc(it.path)}" onclick="rowMenuRename(this.dataset.path)"><span class="popover-item-l"><svg class="ic ic-sm" viewBox="0 0 24 24"><path d="M12 20h9"/><path d="M16.5 3.5a2.121 2.121 0 0 1 3 3L7 19l-4 1 1-4L16.5 3.5z"/></svg><span>重命名</span></span></button>`;
    const actMove = `<button type="button" class="popover-item"${disAttr} data-path="${esc(it.path)}" onclick="rowMenuMove(this.dataset.path)"><span class="popover-item-l"><svg class="ic ic-sm" viewBox="0 0 24 24"><path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"/><polyline points="12 11 16 15 12 19"/><line x1="8" y1="15" x2="16" y2="15"/></svg><span>移动</span></span></button>`;
    const actDel = `<button type="button" class="popover-item danger"${disAttr} data-path="${esc(it.path)}" onclick="rowMenuDelete(this.dataset.path)"><span class="popover-item-l"><svg class="ic ic-sm" viewBox="0 0 24 24"><polyline points="3 6 5 6 21 6"/><path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/></svg><span>删除</span></span></button>`;

    menu.innerHTML = [
      protectNote,
      actPreview,
      actDl,
      (actPreview || actDl ? '<div class="popover-sep"></div>' : ''),
      actRename,
      actMove,
      '<div class="popover-sep"></div>',
      actDel
    ].join('');

    FM_STATE.rowMenuPath = relPath;
    const btn = e?.currentTarget;
    if (btn) {
      positionFixedPopover(menu, btn, it.protected ? 196 : 164);
    }
    menu.classList.add('is-open');
    syncFmMenuBackdrop();
  }

  function rowMenuPreview(p) { closeFilesPopovers(); openFilePreview(p); }
  function rowMenuRename(p) { closeFilesPopovers(); openFileRenameModal(p); }
  function rowMenuMove(p) { closeFilesPopovers(); openFileMoveModal([p]); }
  function rowMenuDelete(p) { closeFilesPopovers(); confirmDeleteFiles([p]); }

  function bindSwipeClose(el) {
    if (!el) return;
    let startX = 0;
    let startY = 0;
    let tracking = false;
    el.addEventListener('wheel', () => {
      if (isAnyFmPopoverOpen()) closeFilesPopovers();
    }, { passive: true });
    el.addEventListener('touchstart', (e) => {
      if (!isAnyFmPopoverOpen() || !e.touches || !e.touches.length) return;
      tracking = true;
      startX = e.touches[0].clientX;
      startY = e.touches[0].clientY;
    }, { passive: true });
    el.addEventListener('touchmove', (e) => {
      if (!tracking || !e.touches || !e.touches.length) return;
      const dx = Math.abs(e.touches[0].clientX - startX);
      const dy = Math.abs(e.touches[0].clientY - startY);
      if (dx > 10 || dy > 10) {
        tracking = false;
        _fmSuppressGhostClickUntil = Date.now() + 350;
        clearTimeout(_fmDismissTimer);
        _fmDismissTimer = setTimeout(() => { _fmDismissTimer = 0; }, 350);
        closeFilesPopovers();
      }
    }, { passive: true });
    el.addEventListener('touchend', () => { tracking = false; }, { passive: true });
    el.addEventListener('touchcancel', () => { tracking = false; }, { passive: true });
  }

  function initFmMenuDismissListeners() {
    const backdrop = document.getElementById('fmMenuBackdrop');
    if (backdrop) {
      backdrop.addEventListener('click', (e) => {
        e.preventDefault();
        e.stopPropagation();
        closeFilesPopovers();
      });
      bindSwipeClose(backdrop);
    }
    ['fmUploadMenu', 'fmMoreMenu', 'fileRowMenu'].forEach((id) => {
      const m = document.getElementById(id);
      if (!m) return;
      m.addEventListener('click', (e) => e.stopPropagation());
      bindSwipeClose(m);
    });
    document.addEventListener('click', (e) => {
      if (Date.now() < _fmSuppressGhostClickUntil) {
        e.preventDefault();
        e.stopPropagation();
      }
    }, true);
    const listEl = document.getElementById('fmList');
    if (listEl) {
      listEl.addEventListener('scroll', () => {
        if (isAnyFmPopoverOpen()) closeFilesPopovers();
        if (FM_STATE.loaded && listEl.clientHeight > 0) saveFilesViewMemory();
      }, { passive: true });
    }
    window.addEventListener('resize', () => {
      if (isAnyFmPopoverOpen()) closeFilesPopovers();
    });
  }

  initFmMenuDismissListeners();

  /* Upload Files & Folders */
  function pickUploadFiles() {
    closeFilesPopovers();
    if (FM_STATE.readOnly) { toast(FM_STATE.writeBlockedReason || '当前目录只读', 'warn'); return; }
    document.getElementById('fmFileInput')?.click();
  }

  function pickUploadDir() {
    closeFilesPopovers();
    if (FM_STATE.readOnly) { toast(FM_STATE.writeBlockedReason || '当前目录只读', 'warn'); return; }
    document.getElementById('fmDirInput')?.click();
  }

  function handleFilesInput(fileList, isDirInput) {
    if (!fileList || !fileList.length) return;
    const queue = Array.from(fileList).map(f => ({
      file: f,
      relPath: isDirInput && f.webkitRelativePath ? f.webkitRelativePath : ''
    }));
    uploadFilesQueue(queue);
  }

  function readAllDirEntries(dirReader) {
    return new Promise((resolve) => {
      const all = [];
      function step() {
        dirReader.readEntries((batch) => {
          if (!batch || !batch.length) resolve(all);
          else { all.push(...batch); step(); }
        }, () => resolve(all));
      }
      step();
    });
  }

  async function collectEntryFiles(entry, prefix, out) {
    if (!entry) return;
    if (entry.isFile) {
      await new Promise((resolve) => {
        entry.file((f) => {
          out.push({ file: f, relPath: prefix ? `${prefix}/${f.name}` : '' });
          resolve();
        }, () => resolve());
      });
    } else if (entry.isDirectory) {
      const nextPrefix = prefix ? `${prefix}/${entry.name}` : entry.name;
      const children = await readAllDirEntries(entry.createReader());
      for (const ch of children) {
        await collectEntryFiles(ch, nextPrefix, out);
      }
    }
  }

  async function handleFilesDrop(dataTransfer) {
    if (!dataTransfer) return;
    if (FM_STATE.readOnly) {
      toast(FM_STATE.writeBlockedReason || '当前目录只读', 'warn');
      return;
    }
    const items = dataTransfer.items ? Array.from(dataTransfer.items) : [];
    const entries = items.map(it => (typeof it.webkitGetAsEntry === 'function' ? it.webkitGetAsEntry() : null)).filter(Boolean);
    if (entries.length) {
      const queue = [];
      for (const ent of entries) {
        await collectEntryFiles(ent, '', queue);
      }
      if (queue.length) {
        await uploadFilesQueue(queue);
        return;
      }
    }
    if (dataTransfer.files && dataTransfer.files.length) {
      const queue = Array.from(dataTransfer.files).map(f => ({ file: f, relPath: '' }));
      await uploadFilesQueue(queue);
    }
  }

  async function uploadFilesQueue(queue) {
    if (!queue || !queue.length) return;
    if (typeof S === 'object' && S && S.isBusy) {
      toast('后台正在执行传输任务，请稍候', 'warn');
      return;
    }
    if (typeof S === 'object' && S) S.isBusy = true;

    let okCount = 0;
    let firstErr = '';
    const targetDir = FM_STATE.path;
    try {
      for (let i = 0; i < queue.length; i++) {
        const item = queue[i];
        const name = item.relPath || item.file.name;
        const label = queue.length > 1 ? `(${i + 1}/${queue.length}) ${name}` : name;
        let url = `/api/files/upload?path=${encodeURIComponent(targetDir)}&filename=${encodeURIComponent(item.file.name)}`;
        if (item.relPath) url += `&relPath=${encodeURIComponent(item.relPath)}`;
        try {
          await xhrPost(url, item.file, 'fmProgWrap', 'fmProgName', 'fmProgPct', 'fmProgBar', {
            displayName: label,
            headers: { 'X-File-Size': String(item.file.size) }
          });
          okCount++;
        } catch (e) {
          if (!firstErr) firstErr = e?.message || '上传失败';
        }
      }
      if (okCount > 0 && !firstErr) {
        toast(`已上传 ${okCount} 个文件`, 'ok');
      } else if (okCount > 0 && firstErr) {
        toast(`已上传 ${okCount} 个，部分失败：${firstErr}`, 'warn');
      } else {
        toast(firstErr || '上传失败', 'err');
      }
      await loadFilesDir(targetDir, true);
      if (typeof refreshStatus === 'function') refreshStatus();
    } finally {
      if (typeof S === 'object' && S) S.isBusy = false;
    }
  }

  /* New Folder & Rename Modal */
  function openFileMkdirModal() {
    closeFilesPopovers();
    if (FM_STATE.readOnly) { toast(FM_STATE.writeBlockedReason || '当前目录只读', 'warn'); return; }
    FM_STATE.nameMode = 'mkdir';
    FM_STATE.nameTargetPath = FM_STATE.path;
    document.getElementById('fmNameTitle').textContent = '新建文件夹';
    const inp = document.getElementById('fmNameInput');
    inp.value = '';
    inp.placeholder = '文件夹名称';
    openModal('fileNameModal');
    setTimeout(() => inp.focus(), 60);
  }

  function openFileRenameModal(relPath) {
    const it = findItemByPath(relPath);
    if (!it) return;
    if (it.protected) { toast(it.protectReason || '受保护项目不可重命名', 'warn'); return; }
    FM_STATE.nameMode = 'rename';
    FM_STATE.nameTargetPath = it.path;
    document.getElementById('fmNameTitle').textContent = '重命名';
    const inp = document.getElementById('fmNameInput');
    inp.value = it.name;
    inp.placeholder = '输入新名称';
    openModal('fileNameModal');
    setTimeout(() => {
      inp.focus();
      const dot = !it.isDir ? it.name.lastIndexOf('.') : -1;
      if (dot > 0) inp.setSelectionRange(0, dot);
      else inp.select();
    }, 60);
  }

  function openMoveMkdirModal() {
    if (FM_STATE.moveReadOnly) { toast('目标目录只读', 'warn'); return; }
    FM_STATE.nameMode = 'move-mkdir';
    FM_STATE.nameTargetPath = FM_STATE.moveDir;
    document.getElementById('fmNameTitle').textContent = '新建文件夹';
    const inp = document.getElementById('fmNameInput');
    inp.value = '';
    inp.placeholder = '文件夹名称';
    openModal('fileNameModal');
    setTimeout(() => inp.focus(), 60);
  }

  async function submitFileNameModal() {
    const inp = document.getElementById('fmNameInput');
    const btn = document.getElementById('fmNameOkBtn');
    const val = (inp?.value || '').trim();
    if (!val) {
      toast('名称不能为空', 'warn');
      inp?.focus();
      return;
    }
    if (btn) btn.disabled = true;
    try {
      const isMkdir = FM_STATE.nameMode === 'mkdir' || FM_STATE.nameMode === 'move-mkdir';
      const endpoint = isMkdir ? '/api/files/mkdir' : '/api/files/rename';
      const payload = isMkdir
        ? { path: FM_STATE.nameTargetPath, name: val }
        : { path: FM_STATE.nameTargetPath, newName: val };
      const r = await fetch(endpoint, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload)
      });
      if (r.status === 401) { closeModal('fileNameModal'); if (typeof showAuthGate === 'function') showAuthGate(); return; }
      const d = await r.json().catch(() => ({}));
      if (!r.ok || !d.ok) throw new Error(d.error || '操作失败');
      closeModal('fileNameModal');
      toast(isMkdir ? '文件夹已创建' : '已重命名', 'ok');
      if (FM_STATE.nameMode === 'move-mkdir') {
        await loadMoveDir(d.path || FM_STATE.moveDir);
      }
      await loadFilesDir(FM_STATE.path, true);
      if (typeof refreshStatus === 'function') refreshStatus();
    } catch (e) {
      toast(e.message || '操作失败', 'err');
    } finally {
      if (btn) btn.disabled = false;
    }
  }

  /* Move Target Directory Picker Modal */
  function openFileMoveModal(paths) {
    closeFilesPopovers();
    const list = (paths || []).filter(Boolean);
    if (!list.length) return;
    FM_STATE.movePaths = list;
    openModal('fileMoveModal');
    loadMoveDir(FM_STATE.path);
  }

  function batchMoveSelectedFiles() {
    openFileMoveModal(FM_STATE.selectedPaths.slice());
  }

  async function loadMoveDir(relPath) {
    const listEl = document.getElementById('fmMoveList');
    if (listEl) listEl.innerHTML = '<div class="empty">加载中…</div>';
    try {
      const r = await fetch(`/api/files?path=${encodeURIComponent(relPath || '')}&dirsOnly=1&showHidden=0`, { cache: 'no-store' });
      if (r.status === 401) { closeModal('fileMoveModal'); if (typeof showAuthGate === 'function') showAuthGate(); return; }
      const d = await r.json().catch(() => ({}));
      if (!r.ok || !d.ok) throw new Error(d.error || '加载失败');
      FM_STATE.moveDir = d.path || '';
      FM_STATE.moveDirs = Array.isArray(d.items) ? d.items : [];
      FM_STATE.moveReadOnly = !!d.readOnly;

      const pathEl = document.getElementById('fmMovePath');
      if (pathEl) pathEl.textContent = FM_STATE.moveDir ? ('/' + FM_STATE.moveDir) : '/mnt/us';

      const upBtn = document.getElementById('fmMoveUpBtn');
      if (upBtn) upBtn.disabled = !FM_STATE.moveDir;
      const mkdirBtn = document.getElementById('fmMoveMkdirBtn');
      if (mkdirBtn) mkdirBtn.disabled = FM_STATE.moveReadOnly;

      const okBtn = document.getElementById('fmMoveOkBtn');
      const allSameParent = FM_STATE.movePaths.every(p => getParentRel(p) === FM_STATE.moveDir);
      const intoSelf = FM_STATE.movePaths.some(p => FM_STATE.moveDir === p || FM_STATE.moveDir.startsWith(p + '/'));
      if (okBtn) okBtn.disabled = FM_STATE.moveReadOnly || allSameParent || intoSelf;

      if (listEl) {
        const dirs = FM_STATE.moveDirs.filter(it => !FM_STATE.movePaths.includes(it.path));
        if (!dirs.length) {
          listEl.innerHTML = '<div class="empty" style="padding:18px 8px">无子文件夹</div>';
        } else {
          listEl.innerHTML = dirs.map(it => `<button type="button" class="fm-move-row" data-path="${esc(it.path)}" onclick="loadMoveDir(this.dataset.path)">${FM_ICON_FOLDER}<span>${esc(it.name)}</span></button>`).join('');
        }
      }
    } catch (e) {
      if (listEl) listEl.innerHTML = `<div class="empty">${esc(e.message || '加载失败')}</div>`;
    }
  }

  function goMoveDirUp() {
    if (!FM_STATE.moveDir) return;
    loadMoveDir(getParentRel(FM_STATE.moveDir));
  }

  async function submitFileMove() {
    const btn = document.getElementById('fmMoveOkBtn');
    if (btn) btn.disabled = true;
    try {
      const r = await fetch('/api/files/move', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ paths: FM_STATE.movePaths, targetDir: FM_STATE.moveDir })
      });
      if (r.status === 401) { closeModal('fileMoveModal'); if (typeof showAuthGate === 'function') showAuthGate(); return; }
      const d = await r.json().catch(() => ({}));
      if (!r.ok || !d.ok) throw new Error(d.error || '移动失败');
      closeModal('fileMoveModal');
      if (d.failed > 0) {
        toast(`已移动 ${d.moved} 项，${d.failed} 项失败`, 'warn');
      } else {
        toast(`已移动 ${d.moved} 项`, 'ok');
      }
      FM_STATE.selectedPaths = [];
      FM_STATE.multiMode = false;
      await loadFilesDir(FM_STATE.path, true);
      if (typeof refreshStatus === 'function') refreshStatus();
    } catch (e) {
      toast(e.message || '移动失败', 'err');
    } finally {
      if (btn) btn.disabled = false;
    }
  }

  /* Delete (Single & Batch) */
  function confirmDeleteFiles(paths) {
    const list = (paths || []).filter(Boolean);
    if (!list.length) return;
    const msg = list.length === 1
      ? `确定删除「${list[0].split('/').pop()}」？此操作不可撤销。`
      : `确定删除所选 ${list.length} 项？此操作不可撤销。`;
    openConfirm('删除确认', msg, '删除', true, async () => {
      try {
        const r = await fetch('/api/files/delete', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ paths: list })
        });
        if (r.status === 401) { if (typeof showAuthGate === 'function') showAuthGate(); return; }
        const d = await r.json().catch(() => ({}));
        if (!r.ok || !d.ok) throw new Error(d.error || '删除失败');
        if (d.failed > 0) {
          toast(`已删除 ${d.deleted} 项，${d.failed} 项受保护或失败`, 'warn');
        } else {
          toast(`已删除 ${d.deleted} 项`, 'ok');
        }
        FM_STATE.selectedPaths = [];
        if (FM_STATE.multiMode) FM_STATE.multiMode = false;
        await loadFilesDir(FM_STATE.path, true);
        if (typeof refreshStatus === 'function') refreshStatus();
      } catch (e) {
        toast(e.message || '删除失败', 'err');
      }
    });
  }

  function batchDeleteSelectedFiles() {
    confirmDeleteFiles(FM_STATE.selectedPaths.slice());
  }

  /* Read-Only Text & Log Preview Modal */
  async function openFilePreview(relPath, modeOverride) {
    const low = relPath.toLowerCase();
    const defaultMode = low.endsWith('.log') ? 'tail' : 'head';
    const mode = modeOverride || defaultMode;
    FM_STATE.previewPath = relPath;
    FM_STATE.previewMode = mode;

    const titleEl = document.getElementById('fmPrevTitle');
    const metaEl = document.getElementById('fmPrevMeta');
    const modeBtn = document.getElementById('fmPrevModeBtn');
    const bodyEl = document.getElementById('fmPrevBody');
    const dlBtn = document.getElementById('fmPrevDlBtn');
    const wrapBtn = document.getElementById('fmPrevWrapBtn');

    const baseName = relPath.split('/').pop() || relPath;
    if (titleEl) titleEl.textContent = baseName;
    if (metaEl) metaEl.textContent = '加载中…';
    if (modeBtn) modeBtn.style.display = 'none';
    if (bodyEl) {
      bodyEl.textContent = '';
      bodyEl.classList.toggle('is-nowrap', !FM_STATE.previewWrap);
    }
    if (wrapBtn) wrapBtn.classList.toggle('primary', FM_STATE.previewWrap);
    if (dlBtn) dlBtn.href = `/api/files/download?path=${encodeURIComponent(relPath)}`;

    if (!document.getElementById('filePreviewModal')?.classList.contains('is-open')) {
      openModal('filePreviewModal');
    }

    try {
      const r = await fetch(`/api/files/preview?path=${encodeURIComponent(relPath)}&mode=${encodeURIComponent(mode)}`, { cache: 'no-store' });
      if (r.status === 401) { closeModal('filePreviewModal'); if (typeof showAuthGate === 'function') showAuthGate(); return; }
      const d = await r.json().catch(() => ({}));
      if (!r.ok || !d.ok) throw new Error(d.error || '预览失败');

      FM_STATE.previewTruncated = !!d.truncated;
      FM_STATE.previewContent = d.content || '';
      FM_STATE.previewMode = d.mode || mode;

      if (metaEl) {
        const parts = [fmtBytes(d.size)];
        if (d.truncated) parts.push(`${d.mode === 'tail' ? '末尾' : '开头'} ${fmtBytes(d.shownBytes)}`);
        parts.push(`${d.lineCount || 0} 行`);
        metaEl.textContent = parts.join(' · ');
      }
      if (modeBtn) {
        if (d.truncated) {
          modeBtn.style.display = 'inline-flex';
          modeBtn.textContent = d.mode === 'tail' ? '看开头' : '看末尾';
        } else {
          modeBtn.style.display = 'none';
        }
      }
      if (bodyEl) {
        bodyEl.textContent = d.content ? d.content : '（空文件）';
        if (d.mode === 'tail') {
          requestAnimationFrame(() => { bodyEl.scrollTop = bodyEl.scrollHeight; });
        } else {
          bodyEl.scrollTop = 0;
        }
      }
    } catch (e) {
      if (metaEl) metaEl.textContent = '无法预览';
      if (bodyEl) bodyEl.textContent = e.message || '预览失败';
    }
  }

  function toggleFilePreviewMode() {
    if (!FM_STATE.previewPath) return;
    const next = FM_STATE.previewMode === 'tail' ? 'head' : 'tail';
    openFilePreview(FM_STATE.previewPath, next);
  }

  function toggleFilePreviewWrap() {
    FM_STATE.previewWrap = !FM_STATE.previewWrap;
    localStorage.setItem('kd_files_wrap', FM_STATE.previewWrap ? '1' : '0');
    document.getElementById('fmPrevBody')?.classList.toggle('is-nowrap', !FM_STATE.previewWrap);
    document.getElementById('fmPrevWrapBtn')?.classList.toggle('primary', FM_STATE.previewWrap);
  }

  async function copyFilePreviewContent() {
    if (!FM_STATE.previewContent) {
      toast('内容为空', 'warn');
      return;
    }
    try {
      if (navigator.clipboard && window.isSecureContext) {
        await navigator.clipboard.writeText(FM_STATE.previewContent);
      } else {
        const ta = document.createElement('textarea');
        ta.value = FM_STATE.previewContent;
        ta.style.position = 'fixed';
        ta.style.opacity = '0';
        document.body.appendChild(ta);
        ta.select();
        document.execCommand('copy');
        ta.remove();
      }
      toast('已复制到剪贴板', 'ok');
    } catch {
      toast('复制失败', 'err');
    }
  }

  function renderFilesSkeleton() {
    let html = '';
    const widths = [52, 66, 44, 58, 48, 62];
    for (let i = 0; i < widths.length; i++) {
      html += `<div class="fm-skel-row"><span class="fm-skel-ico"></span><div class="fm-skel-body"><span class="skel-line" style="width:${widths[i]}%"></span><span class="skel-line" style="width:28%;height:9px"></span></div></div>`;
    }
    return html;
  }

  function hydrateFilesSnapshot(snapFiles) {
    if (FM_STATE.loaded || !snapFiles || !Array.isArray(snapFiles.items)) return;
    FM_STATE.hydrated = true;
    FM_STATE.path = '';
    FM_STATE.readOnly = !!snapFiles.readOnly;
    FM_STATE.items = snapFiles.items;
    renderFilesView('none');
  }

  window.hydrateFilesSnapshot = hydrateFilesSnapshot;
  window.invalidateFilesCache = invalidateFilesCache;
  window.loadFilesDir = loadFilesDir;
  window.saveFilesViewMemory = saveFilesViewMemory;
  window.closeFilesPopovers = closeFilesPopovers;
  window.toggleFmUploadMenu = toggleFmUploadMenu;
  window.toggleFmMoreMenu = toggleFmMoreMenu;
  window.setFilesSort = setFilesSort;
  window.toggleFilesHidden = toggleFilesHidden;
  window.onFileRowClick = onFileRowClick;
  window.openFileRowMenu = openFileRowMenu;
  window.rowMenuPreview = rowMenuPreview;
  window.rowMenuRename = rowMenuRename;
  window.rowMenuMove = rowMenuMove;
  window.rowMenuDelete = rowMenuDelete;
  window.goFilesUp = goFilesUp;
  window.onFilesSearchInput = onFilesSearchInput;
  window.clearFilesSearch = clearFilesSearch;
  window.toggleFilesMultiMode = toggleFilesMultiMode;
  window.filesSelectAllFiltered = filesSelectAllFiltered;
  window.pickUploadFiles = pickUploadFiles;
  window.pickUploadDir = pickUploadDir;
  window.handleFilesInput = handleFilesInput;
  window.handleFilesDrop = handleFilesDrop;
  window.openFileMkdirModal = openFileMkdirModal;
  window.openMoveMkdirModal = openMoveMkdirModal;
  window.openFileRenameModal = openFileRenameModal;
  window.submitFileNameModal = submitFileNameModal;
  window.openFileMoveModal = openFileMoveModal;
  window.batchMoveSelectedFiles = batchMoveSelectedFiles;
  window.loadMoveDir = loadMoveDir;
  window.goMoveDirUp = goMoveDirUp;
  window.submitFileMove = submitFileMove;
  window.batchDeleteSelectedFiles = batchDeleteSelectedFiles;
  window.openFilePreview = openFilePreview;
  window.toggleFilePreviewMode = toggleFilePreviewMode;
  window.toggleFilePreviewWrap = toggleFilePreviewWrap;
  window.copyFilePreviewContent = copyFilePreviewContent;
})();
