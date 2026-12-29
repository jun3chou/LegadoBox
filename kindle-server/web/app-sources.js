/* Sources & Pagination */
function pickSourceFile() {
  S.srcMode = 'merge';
  document.getElementById('srcInput')?.click();
}
function setSourceBatchMode(on) {
  S.srcBatchMode = !!on;
  const toggleBtn = document.getElementById('srcBatchToggleBtn');
  const importBtn = document.getElementById('srcImportBtn');
  const batchBar = document.getElementById('srcBatchBar');
  if (toggleBtn) {
    toggleBtn.textContent = S.srcBatchMode ? '完成' : '批量';
    toggleBtn.classList.toggle('is-active', S.srcBatchMode);
    toggleBtn.setAttribute('aria-pressed', S.srcBatchMode ? 'true' : 'false');
  }
  if (importBtn) importBtn.hidden = S.srcBatchMode;
  if (batchBar) batchBar.hidden = !S.srcBatchMode;
}
function toggleSourceBatchMode() {
  closeSrcRowMenu();
  setSourceBatchMode(!S.srcBatchMode);
}
function syncSourceGroupSelect() {
  const wrap = document.getElementById('srcGroupFilter');
  const prev = getCSelectValue('srcGroupFilter');
  const groups = Array.from(new Set(S.sources.map(it => (it.group || '').trim()).filter(Boolean))).sort();
  if (!groups.length) {
    wrap.style.display = 'none';
    setCSelectOptions('srcGroupFilter', [{ value: '', label: '全部' }], '', onSourceFilterChange);
    return;
  }
  wrap.style.display = 'inline-flex';
  const opts = [{ value: '', label: '全部' }].concat(groups.map(g => ({ value: g, label: g })));
  setCSelectOptions('srcGroupFilter', opts, prev, onSourceFilterChange);
}
function setSourceStatusFilter(mode, idx) {
  S.srcFilter = mode;
  document.querySelectorAll('#srcFilterSeg button').forEach((b, i) => {
    const active = i === idx;
    b.classList.toggle('active', active);
    b.setAttribute('aria-selected', active ? 'true' : 'false');
  });
  onSourceFilterChange();
}
function onSourceSearchInput() {
  syncClearBtn('srcSearch', 'srcSearchClear');
  onSourceFilterChange();
}
function clearSourceSearch() {
  const inp = document.getElementById('srcSearch');
  if (!inp) return;
  inp.value = '';
  syncClearBtn('srcSearch', 'srcSearchClear');
  onSourceFilterChange();
  inp.focus();
}
function onSourceFilterChange() {
  S.srcVisibleCount = 30;
  closeSrcRowMenu();
  renderSources();
}
function loadMoreSources() {
  S.srcVisibleCount = (S.srcVisibleCount || 30) + 30;
  closeSrcRowMenu();
  renderSources();
}
function formatSourceSubText(it) {
  const parts = [];
  if (it.group) parts.push(it.group);
  const raw = it.url || it.source || '';
  if (raw) {
    try {
      const host = new URL(raw).hostname.replace(/^www\./i, '');
      parts.push(host || raw);
    } catch (_) {
      parts.push(raw);
    }
  }
  return parts.join(' · ') || '无链接';
}

function updateSourceCountText() {
  const en = S.sources.filter(x => x.enabled).length;
  const el = document.getElementById('srcListCount');
  if (el) el.textContent = S.sources.length ? `(${en}/${S.sources.length})` : '';
}

function openSourcesManageModal() {
  closePopovers();
  S.srcVisibleCount = 30;
  setSourceBatchMode(false);
  openModal('sourcesManageModal');
  loadSources(false);
}

function closeSourcesManageModal() {
  setSourceBatchMode(false);
  closeSrcRowMenu();
  closeAllCSelects();
  closeModal('sourcesManageModal');
  if (typeof BS !== 'undefined' && !BS.sourcesLoaded && typeof loadSearchSources === 'function') {
    loadSearchSources(false);
  }
}

function updateSourceSizeWarning(msg) {
  const warn = document.getElementById('srcSizeWarn');
  const txt = document.getElementById('srcSizeWarnText');
  if (!warn || !txt) return;
  if (msg) {
    txt.textContent = msg;
    warn.classList.add('is-open');
  } else {
    warn.classList.remove('is-open');
  }
}

async function loadSources(showToast) {
  if (S.sourcesLoading) return;
  S.sourcesLoading = true;
  const refBtn = document.getElementById('srcRefreshBtn');
  if (refBtn) {
    refBtn.disabled = true;
    refBtn.classList.add('is-spinning');
  }
  try {
    const r = await fetch('/api/sources', { cache: 'no-store' }).catch(() => null);
    if (!r) return;
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok) {
      if (r.status === 409 && d.code === 'legado_running') refreshStatus();
      if (showToast) toast(d.error || '读取书源失败', 'err');
      return;
    }
    S.sources = Array.isArray(d.items) ? d.items : [];
    S.sourcesBacking = d.backing || '';
    S.sourcesHasInboxFile = !!d.hasInboxFile;
    S.sourcesLocked = !!d.locked;

    const noteEl = document.getElementById('srcBackingNote');
    if (noteEl) {
      if (d.backing === 'inbox' && S.sources.length > 0) {
        noteEl.textContent = '暂存书源，点底部「导入书源」可同步至开源阅读';
        noteEl.style.display = 'block';
      } else {
        noteEl.textContent = '';
        noteEl.style.display = 'none';
      }
    }

    updateSourceSizeWarning(d.sizeWarning || '');
    updateSourceCountText();
    syncSourceGroupSelect();
    renderSources();
    syncSourcesRunningUI(isLegadoLocked());

    if (d.backing === 'worker' && typeof bsSyncFromManageSources === 'function') {
      bsSyncFromManageSources(S.sources);
    }
    if (d.guardNotice && showToast) {
      toast(d.guardNotice, 'warn');
    } else if (showToast) {
      const en = S.sources.filter(x => x.enabled).length;
      toast(`已刷新书源（${en}/${S.sources.length} 条启用）`, 'ok');
    }
    return true;
  } finally {
    S.sourcesLoading = false;
    if (refBtn) {
      refBtn.disabled = false;
      refBtn.classList.remove('is-spinning');
    }
  }
}

function getFilteredSources() {
  const q = (document.getElementById('srcSearch').value || '').trim().toLowerCase();
  const grp = getCSelectValue('srcGroupFilter') || '';
  return S.sources.filter(it => {
    if (S.srcFilter === 'enabled' && !it.enabled) return false;
    if (S.srcFilter === 'disabled' && it.enabled) return false;
    if (grp && (it.group || '').trim() !== grp) return false;
    if (!q) return true;
    return (it.name || '').toLowerCase().includes(q)
      || (it.group || '').toLowerCase().includes(q)
      || (it.url || '').toLowerCase().includes(q);
  });
}

function promptStopLegadoForSources() {
  openConfirm(
    '退出开源阅读',
    '开源阅读运行中，删除书源需先退出开源阅读。是否立即退出？',
    '退出开源阅读',
    false,
    () => stopLegadoApp()
  );
}

function openSrcRowMenu(index, btn, e) {
  if (e) e.stopPropagation();
  const menu = document.getElementById('srcRowMenu');
  const card = menu?.closest('.sources-modal-card');
  if (!menu || !card || !btn) return;
  if (S.srcRowMenuIndex === index && menu.classList.contains('is-open')) {
    closeSrcRowMenu();
    return;
  }
  closeAllCSelects();
  closeSrcRowMenu();

  const is060 = isLegadoVersion060Plus();
  const pulseIc = '<svg class="ic ic-xs" viewBox="0 0 24 24"><polyline points="22 12 18 12 15 20 9 4 6 12 2 12"/></svg>';
  const copyIc = '<svg class="ic ic-xs" viewBox="0 0 24 24"><rect x="9" y="9" width="12" height="12" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/></svg>';
  const trashIc = '<svg class="ic ic-xs" viewBox="0 0 24 24"><polyline points="3 6 5 6 21 6"/><path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/></svg>';
  menu.innerHTML = `
    ${is060 ? `<button type="button" class="popover-item" onclick="closeSrcRowMenu();testSingleSource(${index})">${pulseIc}<span>测活</span></button>` : ''}
    <button type="button" class="popover-item" onclick="closeSrcRowMenu();copySourceUrl(${index})">${copyIc}<span>复制链接</span></button>
    ${is060 ? `<div class="popover-sep"></div><button type="button" class="popover-item danger" onclick="closeSrcRowMenu();deleteSingleSource(${index})">${trashIc}<span>删除</span></button>` : ''}
  `;
  S.srcRowMenuIndex = index;
  btn.classList.add('is-open');
  menu.classList.add('is-open');

  const cardRect = card.getBoundingClientRect();
  const btnRect = btn.getBoundingClientRect();
  const menuW = menu.offsetWidth || 138;
  const menuH = menu.offsetHeight || 120;
  let left = btnRect.right - cardRect.left - menuW;
  left = Math.max(12, Math.min(cardRect.width - menuW - 12, left));
  let top = btnRect.bottom - cardRect.top + 6;
  const footH = card.querySelector('.src-modal-foot')?.offsetHeight || 70;
  if (top + menuH > cardRect.height - footH - 8) {
    top = Math.max(52, btnRect.top - cardRect.top - menuH - 6);
  }
  menu.style.left = `${left}px`;
  menu.style.top = `${top}px`;
}

function renderSources() {
  const list = getFilteredSources();
  const box = document.getElementById('sourcesList');
  const moreWrap = document.getElementById('srcLoadMoreWrap');
  const moreBtn = document.getElementById('srcLoadMoreBtn');
  const toggleBtn = document.getElementById('srcBatchToggleBtn');
  const enBtn = document.getElementById('srcBatchEnBtn');
  const disBtn = document.getElementById('srcBatchDisBtn');
  const delBtn = document.getElementById('srcBatchDelBtn');
  const is060 = isLegadoVersion060Plus();
  if (toggleBtn) toggleBtn.hidden = !list.length;
  if (!list.length && S.srcBatchMode) setSourceBatchMode(false);
  if (delBtn) delBtn.hidden = !is060;
  if (list.length > 0) {
    if (enBtn) enBtn.setAttribute('aria-label', `全部启用当前筛选 (${list.length} 条)`);
    if (disBtn) disBtn.setAttribute('aria-label', `全部禁用当前筛选 (${list.length} 条)`);
    if (delBtn) delBtn.setAttribute('aria-label', `删除当前筛选 (${list.length} 条)`);
  }
  const importBtn = document.getElementById('srcImportBtn');
  const batchBar = document.getElementById('srcBatchBar');
  if (importBtn) importBtn.hidden = !!S.srcBatchMode;
  if (batchBar) batchBar.hidden = !S.srcBatchMode;

  if (!list.length) {
    box.innerHTML = S.sources.length ? '<div class="empty">没有符合筛选条件的书源</div>' : '';
    if (moreWrap) moreWrap.hidden = true;
    return;
  }

  const limit = S.srcVisibleCount || 30;
  const slice = list.slice(0, limit);
  const remain = list.length - slice.length;
  if (moreWrap && moreBtn) {
    moreWrap.hidden = remain <= 0;
    if (remain > 0) moreBtn.textContent = `加载更多（剩余 ${remain} 条）`;
  }

  const moreIc = '<svg class="ic ic-sm" viewBox="0 0 24 24"><circle cx="5" cy="12" r="1.4" fill="currentColor" stroke="none"/><circle cx="12" cy="12" r="1.4" fill="currentColor" stroke="none"/><circle cx="19" cy="12" r="1.4" fill="currentColor" stroke="none"/></svg>';
  box.innerHTML = slice.map(it => {
    const subText = formatSourceSubText(it);
    const fullLink = it.url || it.source || subText;
    const swTitle = it.enabled ? '已启用，点击禁用' : '已禁用，点击启用';
    const st = (S.srcTestStatus || {})[it.index];
    const stMark = st === 'ok' ? '<span class="src-mark is-ok">可用</span>'
      : st === 'err' ? '<span class="src-mark is-err">失败</span>'
      : st === 'busy' ? '<span class="src-mark is-busy">测活中</span>' : '';
    return `<div class="src-row">
      <div class="src-main">
        <div class="src-top">
          <div class="list-name">${esc(it.name || fullLink)}</div>
          ${it.hasReview ? '<span class="src-mark">章评</span>' : ''}
          ${stMark}
        </div>
        <div class="src-sub" onclick="copySourceUrl(${it.index})" title="${esc(fullLink)}">${esc(subText)}</div>
      </div>
      <div class="row-actions">
        <button type="button" class="src-row-more" title="书源操作" aria-label="书源操作" onclick="openSrcRowMenu(${it.index}, this, event)">${moreIc}</button>
        <button class="switch${it.enabled ? ' is-on' : ''}" role="switch" aria-checked="${it.enabled ? 'true' : 'false'}" title="${swTitle}" onclick="toggleSourceEnabled(${it.index})"></button>
      </div>
    </div>`;
  }).join('');
}

function copySourceUrl(index) {
  const it = S.sources.find(x => x.index === index);
  const linkTxt = it && (it.url || it.source);
  if (!linkTxt) return;
  copyText(linkTxt, '已复制书源链接');
}

function formatSourceImportToast(d) {
  const skipTxt = (d.skipped || 0) > 0 ? `，跳过 ${d.skipped} 条无效项` : '';
  const protTxt = (d.protected || 0) > 0 ? `，保留本机修改 ${d.protected} 条` : '';
  if (d.autoImported) {
    return {
      msg: `已合并保存并入库开源阅读（新增 ${d.added} / 更新 ${d.updated}${protTxt}${skipTxt}）`,
      kind: d.sizeWarning ? 'warn' : 'ok',
    };
  }
  const reason = d.fallbackReason || '请在开源阅读「搜书 → 书源管理 → 导入书源」手动导入';
  return {
    msg: `已暂存 ${d.total} 条${skipTxt}，${reason}`,
    kind: 'warn',
  };
}

async function syncSourcesToLegado() {
  if (S.isBusy) return;
  S.isBusy = true;
  try {
    const r = await fetch('/api/sources/import', { method: 'POST' });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json();
    if (!r.ok || !d.ok) throw new Error(d.error || '同步失败');
    if (d.autoImported) {
      if (typeof bsInvalidateSearchSources === 'function') bsInvalidateSearchSources();
      const wi = d.workerImport || {};
      const stats = [];
      if (wi.importedCount > 0) stats.push(`新增 ${wi.importedCount}`);
      if (wi.updatedCount > 0) stats.push(`更新 ${wi.updatedCount}`);
      if (wi.totalCount > 0) stats.push(`库内共 ${wi.totalCount} 条`);
      const suffix = stats.length ? `（${stats.join('，')}）` : '';
      toast(`已同步入库到开源阅读${suffix}`, 'ok');
      loadSources(false);
      refreshStatus();
    } else {
      toast(d.fallbackReason || '未能自动同步，请在开源阅读手动导入', 'warn');
    }
  } catch (e) {
    toast(e.message, 'err');
  } finally {
    S.isBusy = false;
  }
}

async function toggleSourceEnabled(index) {
  const it = S.sources.find(x => x.index === index);
  if (!it) return;
  const nextEnabled = !it.enabled;
  try {
    const r = await fetch('/api/sources', {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        source: it.source || '',
        index: it.index,
        url: it.url || '',
        enabled: nextEnabled,
      })
    });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok) {
      if (r.status === 409 && (d.code === 'low_memory' || d.code === 'legado_import_busy')) {
        toast(d.error || '当前暂不可操作，请稍后再试', 'warn');
        return;
      }
      if (r.status === 409 && d.code === 'legado_running') refreshStatus();
      throw new Error(d.error || '切换失败');
    }
    it.enabled = nextEnabled;
    if (d.backing === 'worker' || d.autoImported) {
      if ((d.backing === 'worker' || S.sourcesBacking === 'worker') && typeof bsSyncFromManageSources === 'function') {
        bsSyncFromManageSources(S.sources);
      } else if (typeof bsInvalidateSearchSources === 'function') {
        bsInvalidateSearchSources();
      }
      toast((it.name || '书源') + (nextEnabled ? ' 已启用' : ' 已禁用'), 'ok');
    } else if (d.fallbackReason) {
      toast((it.name || '书源') + (nextEnabled ? ' 已启用（仅写入暂存文件）：' : ' 已禁用（仅写入暂存文件）：') + d.fallbackReason, 'warn');
    } else {
      toast((it.name || '书源') + (nextEnabled ? ' 已启用' : ' 已禁用'), 'ok');
    }
    updateSourceCountText();
    renderSources();
    refreshStatus();
  } catch (e) {
    toast(e.message, 'err');
  }
}

async function handleSourceFile(files) {
  if (!files?.length || S.isBusy) return;
  S.isBusy = true;
  try {
    const fd = new FormData(); fd.append('file', files[0]);
    const r = await fetch('/api/sources?mode=merge', { method: 'POST', body: fd });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json();
    if (!r.ok || !d.ok) throw new Error(d.error || '导入失败');
    const fb = formatSourceImportToast(d);
    toast(fb.msg, fb.kind);
    if (d.autoImported && typeof bsInvalidateSearchSources === 'function') bsInvalidateSearchSources();
    updateSourceSizeWarning(d.sizeWarning || '');
    S.srcPage = 1;
    loadSources(); refreshStatus();
  } catch (e) { toast(e.message, 'err'); }
  finally { S.isBusy = false; document.getElementById('srcInput').value = ''; }
}

function syncSrcSubscribeVisibility() {
  const wrap = document.getElementById('srcSubscribeWrap');
  const chk = document.getElementById('srcSubscribeCheck');
  const val = (document.getElementById('srcTextInput')?.value || '').trim();
  const show = isLegadoVersion070Plus() && /^https?:\/\/\S+$/i.test(val);
  if (wrap) wrap.style.display = show ? 'flex' : 'none';
  if (!show && chk) chk.checked = false;
}
function openSrcTextModal() {
  syncSrcSubscribeVisibility();
  openModal('srcTextModal');
  setTimeout(() => document.getElementById('srcTextInput')?.focus(), 80);
}
async function submitSrcTextImport() {
  if (S.isBusy) return;
  const val = (document.getElementById('srcTextInput').value || '').trim();
  if (!val) { toast('请先输入书源 JSON 文本或订阅链接', 'warn'); return; }
  const btn = document.getElementById('srcTextOkBtn');
  btn.disabled = true;
  btn.textContent = '导入中…';
  S.isBusy = true;
  try {
    const isUrl = /^https?:\/\/\S+$/i.test(val);
    const subscribe = isUrl && isLegadoVersion070Plus() && !!document.getElementById('srcSubscribeCheck')?.checked;
    const payload = isUrl ? { url: val, mode: 'merge', subscribe } : { rawJson: val, mode: 'merge' };
    const r = await fetch('/api/sources', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload)
    });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json();
    if (!r.ok || !d.ok) throw new Error(d.error || '导入失败');
    closeModal('srcTextModal');
    document.getElementById('srcTextInput').value = '';
    const fb = formatSourceImportToast(d);
    toast(fb.msg, fb.kind);
    if (d.autoImported && typeof bsInvalidateSearchSources === 'function') bsInvalidateSearchSources();
    updateSourceSizeWarning(d.sizeWarning || '');
    S.srcPage = 1;
    loadSources(); refreshStatus();
  } catch (e) {
    toast(e.message, 'err');
  } finally {
    S.isBusy = false;
    btn.disabled = false;
    btn.textContent = '导入';
  }
}

async function testSingleSource(index, btn) {
  const it = S.sources.find(x => x.index === index);
  const src = it && (it.source || it.url);
  if (!src || S.isBusy) return;
  if (!S.srcTestStatus) S.srcTestStatus = {};
  S.srcTestStatus[index] = 'busy';
  renderSources();
  try {
    const r = await fetch('/api/sources/test', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ source: src, key: '凡人修仙传' })
    });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok) throw new Error(d.error || '测活失败');
    if (d.passed) {
      S.srcTestStatus[index] = 'ok';
      toast(`「${it.name || src}」测活通过`, 'ok');
    } else {
      S.srcTestStatus[index] = 'err';
      toast(`「${it.name || src}」测活未通过${d.failure ? '：' + d.failure : ''}`, 'warn', 4200);
    }
  } catch (e) {
    delete S.srcTestStatus[index];
    toast(e.message || '测活失败', 'err');
  } finally {
    renderSources();
  }
}

function deleteSingleSource(index) {
  const it = S.sources.find(x => x.index === index);
  if (!it || S.isBusy) return;
  const src = it.source || it.url || '';
  if (!src) return;
  if (isLegadoLocked()) {
    promptStopLegadoForSources();
    return;
  }
  openConfirm('删除书源', `确定从开源阅读永久删除书源「${it.name || src}」吗？`, '删除', true, async () => {
    S.isBusy = true;
    try {
      const r = await fetch('/api/sources/batch', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ action: 'delete', sources: [src], indices: [it.index] })
      });
      if (r.status === 401) { showAuthGate(); return; }
      const d = await r.json().catch(() => ({}));
      if (!r.ok || !d.ok) throw new Error(d.error || '删除失败');
      if (typeof bsInvalidateSearchSources === 'function') bsInvalidateSearchSources();
      toast('已删除书源', 'ok');
      loadSources(true); refreshStatus();
    } catch (e) {
      toast(e.message || '删除失败', 'err');
    } finally {
      S.isBusy = false;
    }
  });
}

async function runSourceBatch(action) {
  if (action !== 'enable' && action !== 'disable' && action !== 'delete') return;
  const list = getFilteredSources();
  if (!list.length || S.isBusy) return;
  if (action === 'delete') {
    if (isLegadoLocked()) {
      promptStopLegadoForSources();
      return;
    }
    const sources = list.map(x => x.source || x.url || '').filter(Boolean);
    const indices = list.map(x => x.index);
    if (!sources.length) return;
    openConfirm('批量删除书源', `确定从开源阅读删除当前筛选的 ${list.length} 条书源吗？`, '删除', true, async () => {
      S.isBusy = true;
      try {
        const r = await fetch('/api/sources/batch', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ action: 'delete', sources, indices })
        });
        if (r.status === 401) { showAuthGate(); return; }
        const d = await r.json().catch(() => ({}));
        if (!r.ok || !d.ok) {
          if (r.status === 409 && d.code === 'legado_running') refreshStatus();
          throw new Error(d.error || '批量删除失败');
        }
        if (typeof bsInvalidateSearchSources === 'function') bsInvalidateSearchSources();
        toast(`已删除 ${d.affected} 条书源`, d.failed > 0 ? 'warn' : 'ok');
        setSourceBatchMode(false);
        loadSources(true); refreshStatus();
      } catch (e) {
        toast(e.message || '批量删除失败', 'err');
      } finally {
        S.isBusy = false;
      }
    });
    return;
  }
  const wantEnabled = action === 'enable';
  const targets = list.filter(x => !!x.enabled !== wantEnabled);
  if (!targets.length) {
    toast(wantEnabled ? '当前筛选的书源均已启用' : '当前筛选的书源均已禁用', 'ok');
    return;
  }
  const sources = targets.map(x => x.source || x.url || '').filter(Boolean);
  const indices = targets.map(x => x.index);
  S.isBusy = true;
  try {
    const r = await fetch('/api/sources/batch', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ action, sources, indices })
    });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok) {
      if (r.status === 409 && (d.code === 'low_memory' || d.code === 'legado_import_busy')) {
        toast(d.error || '当前暂不可操作，请稍后再试', 'warn');
        return;
      }
      if (r.status === 409 && d.code === 'legado_running') refreshStatus();
      throw new Error(d.error || '批量操作失败');
    }
    const verb = wantEnabled ? '启用' : '禁用';
    if (d.backing === 'worker' || d.autoImported) {
      if (typeof bsInvalidateSearchSources === 'function') bsInvalidateSearchSources();
      const failNote = d.failed > 0 ? `，${d.failed} 条失败` : '';
      toast(`已批量${verb} ${d.affected} 条书源${failNote}`, d.failed > 0 ? 'warn' : 'ok');
    } else if (d.fallbackReason) {
      toast(`已批量${verb} ${d.affected} 条（仅写入暂存文件）：${d.fallbackReason}`, 'warn');
    } else {
      toast(`已批量${verb} ${d.affected} 条书源`, 'ok');
    }
    setSourceBatchMode(false);
    loadSources(); refreshStatus();
  } catch (e) {
    toast(e.message, 'err');
  } finally {
    S.isBusy = false;
  }
}
