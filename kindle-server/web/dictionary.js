/* 0.7.0+ Native Offline Dictionary & Vocabulary */
S.dictNativeStatus = S.dictNativeStatus || null;
S.vocabItems = S.vocabItems || [];
S.dictTab = S.dictTab || 'packs';
S.dictBusy = false;
S.dictIndexFailed = false;

function isDictModalOpen() {
  return !!document.getElementById('dictModal')?.classList.contains('is-visible');
}

function syncDictSettingRow() {
  const row = document.getElementById('dictSettingRow');
  if (!row) return;
  const show = typeof isLegadoVersion070Plus === 'function' && isLegadoVersion070Plus();
  row.style.display = show ? '' : 'none';
  if (show && S.dictNativeStatus) {
    updateDictRowSummary(S.dictNativeStatus);
  }
}

function updateDictRowSummary(st) {
  const el = document.getElementById('dictRowSummary');
  const chip = document.getElementById('dictCountChip');
  const items = st?.items || [];
  const pending = st?.pendingFiles || [];
  let label = '内置中英';
  if (items.length > 0) {
    label = `${items.length} 本`;
  } else if (pending.length > 0) {
    label = `待索引 ${pending.length}`;
  }
  if (el) {
    el.textContent = st ? label : '-';
    if (st && typeof window.saveUiSnapshotSummary === 'function') {
      window.saveUiSnapshotSummary('dict', label);
    }
  }
  if (chip) {
    chip.textContent = items.length > 0 ? `${items.length} 本` : '仅内置';
  }
}

function setDictTab(tab, idx) {
  S.dictTab = tab === 'vocab' ? 'vocab' : 'packs';
  const targetIdx = S.dictTab === 'vocab' ? 1 : 0;
  const ind = document.getElementById('dictSegInd');
  if (ind) ind.style.transform = `translateX(${targetIdx * 100}%)`;
  document.querySelectorAll('#dictTabSeg button').forEach((b, i) => b.classList.toggle('active', i === targetIdx));
  const packsPane = document.getElementById('dictPacksPane');
  const vocabPane = document.getElementById('dictVocabPane');
  if (packsPane) packsPane.style.display = targetIdx === 0 ? 'flex' : 'none';
  if (vocabPane) vocabPane.style.display = targetIdx === 1 ? 'flex' : 'none';
  const uploadBtn = document.getElementById('dictUploadBtn');
  const countChip = document.getElementById('dictCountChip');
  if (uploadBtn) uploadBtn.style.display = targetIdx === 0 ? '' : 'none';
  if (countChip) countChip.style.display = targetIdx === 0 ? '' : 'none';
  if (targetIdx === 1) loadVocabulary();
}

function syncDictRunningUI() {
  if (isDictModalOpen()) renderDictNativeSection();
}

function renderDictNativeSection() {
  const listEl = document.getElementById('dictNativeList');
  const tipEl = document.getElementById('dictNativePendingTip');
  const alertEl = document.getElementById('dictRunningAlert');
  if (!listEl) return;

  const nst = S.dictNativeStatus;
  updateDictRowSummary(nst);

  const busy = !!S.dictBusy;
  if (alertEl) alertEl.style.display = 'none';

  const idxBtn = document.getElementById('dictNativeIndexBtn');
  const upBtn = document.getElementById('dictUploadBtn');
  if (idxBtn) idxBtn.disabled = busy;
  if (upBtn) upBtn.disabled = busy;

  const pending = nst?.pendingFiles || [];
  if (tipEl) {
    if (pending.length > 0) {
      tipEl.style.display = '';
      tipEl.textContent = `待索引文件：${pending.slice(0, 3).join('、')}${pending.length > 3 ? ` 等 ${pending.length} 项` : ''}`;
    } else {
      tipEl.style.display = 'none';
    }
  }

  const items = nst?.items || [];
  if (!items.length) {
    listEl.innerHTML = '<div class="empty" style="padding:12px 10px">暂无自定义词典（内置中英词典可用），可点击右上角「上传」StarDict / TSV / TXT / U8</div>';
  } else {
    listEl.innerHTML = items.map(it => {
      const meta = [
        it.format,
        it.entries > 0 ? `${it.entries.toLocaleString()} 词` : '',
        it.size > 0 ? fmtBytes(it.size) : '',
      ].filter(Boolean).join(' · ');
      const prefChip = it.preferred ? '<span class="chip ok sm">优先</span>' : '';
      const prefBtn = it.preferred
        ? ''
        : `<button type="button" class="btn btn-soft btn-xs" ${busy ? 'disabled' : ''} onclick="runNativeDictAction('prefer', '${esc(it.id)}')">优先</button>`;
      const remBtn = `<button type="button" class="mini-btn del" title="移除词典" ${busy ? 'disabled' : ''} onclick="confirmRemoveNativeDict('${esc(it.id)}', '${esc(it.name || it.id)}')"><svg class="ic ic-xs" viewBox="0 0 24 24"><polyline points="3 6 5 6 21 6"/><path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/></svg></button>`;
      return `<div class="dict-pack-row${it.preferred ? ' is-active' : ''}">
        <div class="dict-pack-info">
          <div class="dict-pack-title"><span>${esc(it.name || it.id)}</span>${prefChip}</div>
          <div class="dict-pack-meta">${esc(meta || '-')}</div>
        </div>
        <div class="dict-pack-actions">${prefBtn}${remBtn}</div>
      </div>`;
    }).join('');
  }
  renderDictInboxSection(nst, busy);
}

function renderDictInboxSection(nst, busy) {
  const sec = document.getElementById('dictInboxSection');
  const listEl = document.getElementById('dictInboxList');
  const chip = document.getElementById('dictInboxCountChip');
  if (!sec || !listEl) return;
  const entries = Array.isArray(nst?.inboxEntries) ? nst.inboxEntries : [];
  const hasDir = entries.some(it => !!it.isDir);
  const hasPending = Array.isArray(nst?.pendingFiles) && nst.pendingFiles.length > 0;
  if (!entries.length || (!S.dictIndexFailed && !hasDir && !hasPending)) {
    sec.style.display = 'none';
    listEl.innerHTML = '';
    return;
  }
  sec.style.display = '';
  if (chip) chip.textContent = `${entries.length} 项`;
  listEl.innerHTML = entries.map(it => {
    const encName = encodeURIComponent(it.name || '').replace(/'/g, '%27');
    const dirChip = it.isDir ? '<span class="chip warn sm">目录不支持</span>' : '';
    const meta = [it.size > 0 ? fmtBytes(it.size) : '', it.isDir ? '请删除或平铺文件到收件箱' : ''].filter(Boolean).join(' · ');
    const delBtn = `<button type="button" class="mini-btn del" title="删除文件" ${busy ? 'disabled' : ''} onclick="confirmDeleteNativeDictInbox(decodeURIComponent('${encName}'), ${it.isDir ? 'true' : 'false'})"><svg class="ic ic-xs" viewBox="0 0 24 24"><polyline points="3 6 5 6 21 6"/><path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/></svg></button>`;
    return `<div class="dict-pack-row">
      <div class="dict-pack-info">
        <div class="dict-pack-title"><span>${esc(it.name)}${it.isDir ? '/' : ''}</span>${dirChip}</div>
        <div class="dict-pack-meta">${esc(meta || '-')}</div>
      </div>
      <div class="dict-pack-actions">${delBtn}</div>
    </div>`;
  }).join('');
}

function confirmDeleteNativeDictInbox(name, isDir) {
  if (S.dictBusy || !name) return;
  openConfirm('删除收件箱文件', `确定删除「${name}${isDir ? '/' : ''}」吗？`, '删除', true, () => {
    deleteNativeDictInbox(name);
  });
}

async function deleteNativeDictInbox(name) {
  if (S.dictBusy || !name) return;
  S.dictBusy = true;
  renderDictNativeSection();
  try {
    const r = await fetch('/api/dictionary/native/inbox?name=' + encodeURIComponent(name), { method: 'DELETE' });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok) throw new Error(d.error || '删除失败');
    if (d.status) {
      S.dictNativeStatus = d.status;
      updateDictRowSummary(d.status);
    }
    toast(d.message || '已删除', 'ok');
  } catch (e) {
    toast(e.message || '删除失败', 'err');
  } finally {
    S.dictBusy = false;
    renderDictNativeSection();
  }
}

async function loadNativeDict(refreshWorker = false) {
  if (typeof isLegadoVersion070Plus !== 'function' || !isLegadoVersion070Plus()) return false;
  try {
    const url = '/api/dictionary/native' + (refreshWorker ? '?refresh=1' : '');
    const r = await fetch(url, { cache: 'no-store' });
    if (r.status === 401) { showAuthGate(); return false; }
    const d = await r.json().catch(() => null);
    if (!r.ok || !d?.ok) return false;
    S.dictNativeStatus = d;
    updateDictRowSummary(d);
    if (isDictModalOpen()) renderDictNativeSection();
    return true;
  } catch { return false; }
}

function openDictModal() {
  S.dictIndexFailed = false;
  setDictTab(S.dictTab || 'packs', S.dictTab === 'vocab' ? 1 : 0);
  renderDictNativeSection();
  openModal('dictModal');
  loadNativeDict(true);
}

async function handleNativeDictFile(files) {
  const list = Array.from(files || []);
  if (!list.length || S.dictBusy) return;
  const hasStarDictSidecars = list.length > 1 && list.some(f => /\.(ifo|idx|idx\.gz|dict|dict\.dz|dz|syn)$/i.test(f.name || ''));
  S.dictBusy = true;
  if (isDictModalOpen()) renderDictNativeSection();
  try {
    for (let i = 0; i < list.length; i++) {
      const f = list[i];
      const isLast = i === list.length - 1;
      const stageBatch = hasStarDictSidecars && !isLast;
      const query = hasStarDictSidecars ? (isLast ? '?commitBatch=1' : '?stageOnly=1') : '';
      const d = await xhrPost('/api/dictionary/native/upload' + query, f, 'dictProgWrap', 'dictProgName', 'dictProgPct', 'dictProgBar', {
        trackId: 'dictProgTrack',
        displayName: `(${i + 1}/${list.length}) ${f.name}`,
        parsingText: stageBatch ? '正在暂存词典文件…' : '正在上传并建立词典索引…',
        parsingLabel: stageBatch ? '暂存中…' : '索引中…',
        keepOpen: !isLast,
      });
      if (d.status) {
        S.dictNativeStatus = d.status;
        updateDictRowSummary(d.status);
      }
      S.dictIndexFailed = !!d.staged;
      if (isLast) {
        toast(d.message || '词典处理完成', d.staged ? 'warn' : 'ok');
      }
    }
  } catch (e) {
    S.dictIndexFailed = true;
    toast(e.message || '上传词典失败', 'err');
    loadNativeDict(false);
  } finally {
    S.dictBusy = false;
    if (isDictModalOpen()) renderDictNativeSection();
  }
}

function confirmRemoveNativeDict(id, name) {
  if (S.dictBusy) return;
  openConfirm('移除词典', `确定移除词典「${name || id}」吗？`, '移除', true, () => {
    runNativeDictAction('remove', id);
  });
}

async function runNativeDictAction(action, id) {
  if (S.dictBusy) return;
  S.dictBusy = true;
  renderDictNativeSection();
  const isIndexing = action === 'auto' || action === 'import';
  const wrap = document.getElementById('dictProgWrap');
  const track = document.getElementById('dictProgTrack');
  const nameEl = document.getElementById('dictProgName');
  const pctEl = document.getElementById('dictProgPct');
  const barEl = document.getElementById('dictProgBar');
  const startedAt = Date.now();
  let timer = null;
  if (isIndexing && wrap && track && nameEl && pctEl && barEl) {
    wrap.classList.add('is-open');
    track.classList.add('is-indeterminate');
    barEl.style.width = '100%';
    nameEl.textContent = '正在建立词典索引，请稍候…';
    pctEl.textContent = '0s';
    timer = setInterval(() => {
      if (pctEl) pctEl.textContent = `${Math.max(0, Math.floor((Date.now() - startedAt) / 1000))}s`;
    }, 1000);
  }
  try {
    const r = await fetch('/api/dictionary/native/action', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ action, id: id || '' }),
    });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok) {
      if (r.status === 409 && d.code === 'legado_running') refreshStatus();
      S.dictIndexFailed = true;
      if (d.status) {
        S.dictNativeStatus = d.status;
        updateDictRowSummary(d.status);
        renderDictNativeSection();
      } else {
        loadNativeDict(false);
      }
      throw new Error(d.error || '操作失败');
    }
    S.dictIndexFailed = false;
    if (d.status) {
      S.dictNativeStatus = d.status;
      updateDictRowSummary(d.status);
    }
    toast(d.message || '操作已完成', 'ok');
  } catch (e) {
    S.dictIndexFailed = true;
    toast(e.message || '操作失败', 'err');
  } finally {
    if (timer) clearInterval(timer);
    S.dictBusy = false;
    if (isIndexing && track && wrap) {
      track.classList.remove('is-indeterminate');
      wrap.classList.remove('is-open');
    }
    renderDictNativeSection();
  }
}

async function loadVocabulary() {
  const listEl = document.getElementById('dictVocabList');
  if (listEl && !S.vocabItems.length) {
    listEl.innerHTML = '<div class="empty" style="padding:14px 8px">正在加载生词本…</div>';
  }
  try {
    const r = await fetch('/api/vocabulary', { cache: 'no-store' });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => null);
    if (!r.ok || !d || !d.ok) return;
    S.vocabItems = Array.isArray(d.items) ? d.items : [];
    renderVocabulary();
  } catch {}
}

function renderVocabulary() {
  const listEl = document.getElementById('dictVocabList');
  if (!listEl) return;
  const q = (document.getElementById('vocabSearchInput')?.value || '').trim().toLowerCase();
  const filtered = (S.vocabItems || []).filter(it => {
    if (!q) return true;
    return (it.term || '').toLowerCase().includes(q) ||
      (it.meaning || '').toLowerCase().includes(q) ||
      (it.book || '').toLowerCase().includes(q);
  });
  if (!filtered.length) {
    listEl.innerHTML = `<div class="empty" style="padding:16px 8px">${q ? '没有匹配的生词记录' : '暂无生词记录，在开源阅读长按查词后将自动收录'}</div>`;
    return;
  }
  listEl.innerHTML = filtered.slice(0, 200).map(it => {
    const hitsChip = it.hits > 1 ? `<span class="chip sm">${it.hits} 次</span>` : '';
    const bookChip = it.book ? `<span class="chip sm">${esc(it.book)}</span>` : '';
    return `<div class="vocab-row">
      <div class="vocab-main">
        <div class="vocab-head"><span class="vocab-term">${esc(it.term)}</span>${hitsChip}${bookChip}</div>
        ${it.meaning ? `<div class="vocab-meaning">${esc(it.meaning)}</div>` : ''}
      </div>
    </div>`;
  }).join('');
}
