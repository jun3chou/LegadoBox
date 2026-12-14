/* Offline Dictionary Workbench */
S.dictStatus = S.dictStatus || null;
S.dictBusy = false;
S.dictDownloadingPreset = '';

function encDictArg(s) {
  return encodeURIComponent(String(s || '')).replace(/'/g, '%27');
}

function isDictModalOpen() {
  return !!document.getElementById('dictModal')?.classList.contains('is-visible');
}

function defaultDictActivateMode() {
  if (S.dictStatus && !S.dictStatus.supported) return 'none';
  if (S.dictStatus && S.dictStatus.isCustom) return 'merge';
  return 'replace';
}

function updateDictRowSummary(st) {
  const el = document.getElementById('dictRowSummary');
  if (!el) return;
  if (!st) {
    el.textContent = '-';
    return;
  }
  const count = buildDictPackListItems(st).length;
  if (!st.supported && !st.activeExists && count === 0) {
    el.textContent = '需 0.4.0+';
    if (typeof window.saveUiSnapshotSummary === 'function') window.saveUiSnapshotSummary('dict', '需 0.4.0+');
    return;
  }
  const label = count > 0 ? `${count} 本` : '暂无';
  el.textContent = label;
  if (typeof window.saveUiSnapshotSummary === 'function') window.saveUiSnapshotSummary('dict', label);
}

function syncDictRunningUI() {
  const restoreBtn = document.getElementById('dictRestoreBtn');
  if (restoreBtn) {
    restoreBtn.disabled = !!S.dictBusy || !!S.dictDownloadingPreset;
  }
}

function buildDictPackListItems(st) {
  const items = [];
  if (st && (st.hasBuiltinBackup || (!st.isCustom && st.activeExists))) {
    const size = st.builtinSize || (!st.isCustom ? st.activeSize : 0) || 0;
    const entries = st.builtinEntries || (!st.isCustom ? st.activeEntries : 0) || 0;
    items.push({
      id: 'builtin',
      name: '内置 CC-CEDICT（原版）',
      sourceType: 'builtin',
      entries,
      size,
      builtin: true,
    });
  }
  (st?.packs || []).forEach(p => items.push(p));
  return items;
}

function renderDictPacks(st) {
  const box = document.getElementById('dictPacksList');
  if (!box) return;
  const items = buildDictPackListItems(st);
  if (!items.length) {
    box.innerHTML = '<div class="empty" style="padding:12px 10px">暂无词库，可点击右上角「+ 导入」或从下方下载</div>';
    return;
  }

  const presetIdSet = new Set((st?.presets || []).map(p => p.id));
  const activeSet = new Set(st?.activeIds || st?.activeIDs || []);
  const busyAll = !!S.dictBusy || !!S.dictDownloadingPreset;
  const unsupported = !!(st && !st.supported);

  box.innerHTML = items.map(it => {
    const isActive = activeSet.has(it.id);
    const encId = encDictArg(it.id);
    const encName = encDictArg(it.name || it.id);
    const metaParts = [];
    if (it.entries > 0) metaParts.push(`${it.entries.toLocaleString()} 词`);
    if (it.size > 0) metaParts.push(fmtBytes(it.size));

    const candPresetId = (!it.builtin && it.sourceType === 'preset') ? (it.sourceRef || it.id) : '';
    const presetId = presetIdSet.has(candPresetId) ? candPresetId : (presetIdSet.has(it.id) ? it.id : '');

    const updateBtn = presetId
      ? `<button type="button" class="mini-btn" title="更新词库" aria-label="更新词库" ${busyAll ? 'disabled' : ''} onclick="installDictPreset('${esc(presetId)}', true)">
           <svg class="ic ic-xs" viewBox="0 0 24 24"><path d="M4.393 15.269A7 7 0 1 1 15.71 8h1.79a4.5 4.5 0 0 1 2.436 8.284"/><path d="M12 13v8"/><path d="m8 17 4 4 4-4"/></svg>
         </button>`
      : '';
    const delBtn = it.builtin
      ? ''
      : `<button type="button" class="mini-btn del" title="删除词库" aria-label="删除词库" ${busyAll ? 'disabled' : ''} onclick="deleteDictPack(decodeURIComponent('${encId}'), decodeURIComponent('${encName}'))">
           <svg class="ic ic-xs" viewBox="0 0 24 24"><polyline points="3 6 5 6 21 6"/><path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/></svg>
         </button>`;
    const switchBtn = `<button type="button" class="switch ${isActive ? 'is-on' : ''}" role="switch" aria-checked="${isActive ? 'true' : 'false'}" title="${isActive ? '停用词库' : '启用词库'}" aria-label="${esc(it.name || it.id)}" ${(busyAll || unsupported) ? 'disabled' : ''} onclick="toggleDictPackActive(decodeURIComponent('${encId}'))"></button>`;

    return `<div class="dict-pack-row ${isActive ? 'is-active' : ''}">
      <div class="dict-pack-info">
        <div class="dict-pack-title">
          <span>${esc(it.name || it.id)}</span>
        </div>
        <div class="dict-pack-meta">${esc(metaParts.join(' · ') || '-')}</div>
      </div>
      <div class="dict-pack-actions">
        ${updateBtn}
        ${delBtn}
        ${switchBtn}
      </div>
    </div>`;
  }).join('');
}

function renderDictPresets(st) {
  const sec = document.getElementById('dictPresetsSection');
  const box = document.getElementById('dictPresetsList');
  if (!box) return;
  const pending = (st?.presets || []).filter(pr => !pr.installed);
  if (sec) sec.style.display = pending.length ? '' : 'none';
  if (!pending.length) {
    box.innerHTML = '';
    return;
  }
  const busyAll = !!S.dictBusy || !!S.dictDownloadingPreset;
  box.innerHTML = pending.map(pr => {
    const isSelfLoading = S.dictDownloadingPreset === pr.id;
    const btnText = isSelfLoading ? '下载中…' : '下载';
    return `<div class="dict-preset-row">
      <div class="dict-pack-info">
        <div class="dict-pack-title">
          <span>${esc(pr.name)}</span>
        </div>
        <div class="dict-preset-desc">${esc(pr.desc || '')}</div>
      </div>
      <button type="button" class="btn btn-xs" ${busyAll ? 'disabled' : ''} onclick="installDictPreset('${esc(pr.id)}', false)">${btnText}</button>
    </div>`;
  }).join('');
}

function renderDictModal() {
  const st = S.dictStatus;
  if (!st) return;

  const unsupportedEl = document.getElementById('dictUnsupportedAlert');
  if (unsupportedEl) unsupportedEl.style.display = st.supported ? 'none' : 'flex';

  const maxBytes = st.maxSize || (32 * 1024 * 1024);
  const usageChip = document.getElementById('dictUsageChip');
  if (usageChip) {
    usageChip.textContent = st.activeExists
      ? `${fmtBytes(st.activeSize || 0)} / ${fmtBytes(maxBytes)}`
      : '未安装';
    const pct = st.activeExists ? Math.round((st.activeSize || 0) * 100 / maxBytes) : 0;
    usageChip.className = pct >= 80 ? 'chip sm warn' : 'chip sm';
  }

  const restoreBtn = document.getElementById('dictRestoreBtn');
  if (restoreBtn) {
    restoreBtn.style.display = (st.isCustom && st.hasBuiltinBackup) ? 'inline-flex' : 'none';
  }

  const uploadBtn = document.getElementById('dictUploadBtn');
  const busyAll = !!S.dictBusy || !!S.dictDownloadingPreset;
  if (uploadBtn) uploadBtn.disabled = busyAll;

  syncDictRunningUI();
  renderDictPacks(st);
  renderDictPresets(st);
}

function applyDictStatusPayload(st) {
  if (!st) return;
  S.dictStatus = st;
  updateDictRowSummary(st);
  if (isDictModalOpen()) renderDictModal();
}

async function loadDictionary() {
  try {
    const r = await fetch('/api/dictionary', { cache: 'no-store' });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => null);
    if (!r.ok || !d || !d.ok) return;
    applyDictStatusPayload(d);
    return true;
  } catch {}
}

function openDictModal() {
  openModal('dictModal');
  if (S.dictStatus) renderDictModal();
  loadDictionary();
}

async function toggleDictPackActive(id) {
  if (S.dictBusy || S.dictDownloadingPreset || !S.dictStatus) return;
  if (!S.dictStatus.supported) {
    toast('未检测到开源阅读 0.4.0+ 词库目录', 'warn');
    return;
  }
  const activeIds = (S.dictStatus.activeIds || S.dictStatus.activeIDs || []).slice();
  let nextIds;
  if (activeIds.includes(id)) {
    if (activeIds.length <= 1) {
      toast('至少保留一个生效词库', 'warn');
      return;
    }
    nextIds = activeIds.filter(x => x !== id);
  } else {
    nextIds = [...activeIds, id];
  }

  S.dictBusy = true;
  const wrap = document.getElementById('dictProgWrap');
  const track = document.getElementById('dictProgTrack');
  const nameEl = document.getElementById('dictProgName');
  const pctEl = document.getElementById('dictProgPct');
  const barEl = document.getElementById('dictProgBar');
  if (wrap && track && nameEl && pctEl && barEl) {
    wrap.classList.add('is-open');
    track.classList.add('is-indeterminate');
    barEl.style.width = '100%';
    nameEl.textContent = '正在更新生效词库…';
    pctEl.textContent = '应用中';
  }
  renderDictModal();

  try {
    const r = await fetch('/api/dictionary/activate', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ ids: nextIds })
    });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok) throw new Error(d.error || '更新词库失败');
    if (d.status) applyDictStatusPayload(d.status);
    const okMsg = isLegadoLocked()
      ? '词库已生效，开源阅读下次查词即可使用'
      : (d.message || '词库已生效');
    toast(okMsg, 'ok');
    refreshStatus();
  } catch (e) {
    toast(e.message || '更新词库失败', 'err');
  } finally {
    S.dictBusy = false;
    if (track) track.classList.remove('is-indeterminate');
    if (wrap) wrap.classList.remove('is-open');
    if (isDictModalOpen()) renderDictModal();
  }
}

function restoreBuiltinDict() {
  if (S.dictBusy || S.dictDownloadingPreset) return;
  openConfirm('恢复原版词库', '确定恢复开源阅读自带的 CC-CEDICT 原版词库吗？（已导入的词库文件仍会保留，可随时切回）', '恢复原版', false, async () => {
    S.dictBusy = true;
    renderDictModal();
    try {
      const r = await fetch('/api/dictionary/restore', { method: 'POST' });
      if (r.status === 401) { showAuthGate(); return; }
      const d = await r.json().catch(() => ({}));
      if (!r.ok || !d.ok) throw new Error(d.error || '恢复失败');
      if (d.status) applyDictStatusPayload(d.status);
      const okMsg = isLegadoLocked()
        ? '已恢复原版词库，开源阅读下次查词即可使用'
        : (d.message || '已恢复原版词库');
      toast(okMsg, 'ok');
      refreshStatus();
    } catch (e) {
      toast(e.message || '恢复失败', 'err');
    } finally {
      S.dictBusy = false;
      if (isDictModalOpen()) renderDictModal();
    }
  });
}

function deleteDictPack(id, name) {
  if (S.dictBusy || S.dictDownloadingPreset) return;
  openConfirm('删除词库', `确定删除词库「${name || id}」吗？`, '删除', true, async () => {
    S.dictBusy = true;
    renderDictModal();
    try {
      const r = await fetch('/api/dictionary?id=' + encodeURIComponent(id), { method: 'DELETE' });
      if (r.status === 401) { showAuthGate(); return; }
      const d = await r.json().catch(() => ({}));
      if (!r.ok || !d.ok) throw new Error(d.error || '删除失败');
      if (d.status) applyDictStatusPayload(d.status);
      toast(d.message || '词库已删除', 'ok');
      refreshStatus();
    } catch (e) {
      toast(e.message || '删除失败', 'err');
    } finally {
      S.dictBusy = false;
      if (isDictModalOpen()) renderDictModal();
    }
  });
}

async function installDictPreset(presetId, isUpdate) {
  if (S.dictBusy || S.dictDownloadingPreset) return;
  const preset = (S.dictStatus?.presets || []).find(p => p.id === presetId);
  const actionText = isUpdate ? '正在更新' : '正在下载';
  let activateMode = defaultDictActivateMode();
  if (isUpdate) {
    const activeSet = new Set(S.dictStatus?.activeIds || S.dictStatus?.activeIDs || []);
    activateMode = (activeSet.has(presetId) && S.dictStatus?.supported) ? 'merge' : 'none';
  }

  S.dictDownloadingPreset = presetId;
  const wrap = document.getElementById('dictProgWrap');
  const track = document.getElementById('dictProgTrack');
  const nameEl = document.getElementById('dictProgName');
  const pctEl = document.getElementById('dictProgPct');
  const barEl = document.getElementById('dictProgBar');
  const startedAt = Date.now();
  if (wrap && track && nameEl && pctEl && barEl) {
    wrap.classList.add('is-open');
    track.classList.add('is-indeterminate');
    barEl.style.width = '100%';
    nameEl.textContent = `${actionText}「${preset?.name || presetId}」…`;
    pctEl.textContent = '下载中 0s';
  }
  renderDictModal();

  const elapsedTimer = setInterval(() => {
    const el = document.getElementById('dictProgPct');
    if (el) {
      const sec = Math.max(0, Math.floor((Date.now() - startedAt) / 1000));
      el.textContent = `下载中 ${sec}s`;
    }
  }, 1000);
  const abortCtrl = typeof AbortController === 'function' ? new AbortController() : null;
  const abortTimer = abortCtrl ? setTimeout(() => abortCtrl.abort(), 180000) : null;

  try {
    const fetchOpts = {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        presetId,
        activateMode
      })
    };
    if (abortCtrl) fetchOpts.signal = abortCtrl.signal;
    const r = await fetch('/api/dictionary/online', fetchOpts);
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok) throw new Error(d.error || '下载词库失败');
    if (d.status) applyDictStatusPayload(d.status);
    const doneName = d.pack?.name || preset?.name || presetId;
    const doneVerb = isUpdate ? '更新' : '导入';
    toast(d.activateWarning ? `${doneVerb}「${doneName}」完成，请手动启用` : `${doneVerb}「${doneName}」完成`, d.activateWarning ? 'warn' : 'ok', 3200);
    refreshStatus();
  } catch (e) {
    const msg = (e && e.name === 'AbortError') ? '下载超时，请重试' : (e.message || '下载词库失败');
    toast(msg, 'err');
  } finally {
    clearInterval(elapsedTimer);
    if (abortTimer) clearTimeout(abortTimer);
    S.dictDownloadingPreset = '';
    if (track) track.classList.remove('is-indeterminate');
    if (wrap) wrap.classList.remove('is-open');
    if (isDictModalOpen()) renderDictModal();
  }
}

async function handleDictFile(files) {
  const list = Array.from(files || []);
  if (!list.length || S.dictBusy || S.dictDownloadingPreset) return;
  S.dictBusy = true;
  if (isDictModalOpen()) renderDictModal();

  const track = document.getElementById('dictProgTrack');
  const wrap = document.getElementById('dictProgWrap');
  try {
    if (list.length === 1) {
      const file = list[0];
      const mode = defaultDictActivateMode();
      try {
        const d = await xhrPost('/api/dictionary/import?activate=' + encodeURIComponent(mode), file, 'dictProgWrap', 'dictProgName', 'dictProgPct', 'dictProgBar', {
          trackId: 'dictProgTrack',
          parsingText: '正在解析词库…',
          parsingLabel: '处理中…'
        });
        if (d.status) applyDictStatusPayload(d.status);
        const doneName = d.pack?.name || file.name;
        toast(d.activateWarning ? `导入「${doneName}」完成，请手动启用` : `导入「${doneName}」完成`, d.activateWarning ? 'warn' : 'ok', 3200);
        refreshStatus();
      } catch (e) {
        toast(e.message || '导入词库失败', 'err');
      }
      return;
    }

    let okCount = 0;
    let failCount = 0;
    let firstErr = '';
    for (let i = 0; i < list.length; i++) {
      const file = list[i];
      try {
        const d = await xhrPost('/api/dictionary/import?activate=none', file, 'dictProgWrap', 'dictProgName', 'dictProgPct', 'dictProgBar', {
          trackId: 'dictProgTrack',
          displayName: `(${i + 1}/${list.length}) ${file.name}`,
          parsingText: `(${i + 1}/${list.length}) 正在解析「${file.name}」…`,
          parsingLabel: '处理中…',
          keepOpen: i < list.length - 1
        });
        okCount++;
        if (d.status) applyDictStatusPayload(d.status);
      } catch (e) {
        failCount++;
        if (!firstErr) firstErr = e.message || '导入词库失败';
      }
    }
    if (okCount > 0) refreshStatus();
    if (failCount === 0) {
      toast(`导入完成，共 ${okCount} 个词库`, 'ok', 3200);
    } else if (okCount > 0) {
      toast(`导入完成 ${okCount} 个，${failCount} 个失败`, 'warn', 3800);
    } else {
      toast(firstErr || '导入词库失败', 'err');
    }
  } finally {
    S.dictBusy = false;
    if (track) track.classList.remove('is-indeterminate');
    if (list.length > 1 && wrap) {
      if (wrap._hideTimer) { clearTimeout(wrap._hideTimer); wrap._hideTimer = null; }
      wrap.classList.remove('is-open');
    }
    if (isDictModalOpen()) renderDictModal();
  }
}
