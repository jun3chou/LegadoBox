/* 0.7.0+ Native Offline Dictionary & Vocabulary */
S.dictNativeStatus = S.dictNativeStatus || null;
S.vocabItems = S.vocabItems || [];
S.dictTab = S.dictTab || 'packs';
S.dictBusy = false;
S.dictIndexFailed = false;

function isDictModalOpen() {
  return dictModal.classList.contains('is-visible');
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

const dictModal = document.getElementById('dictModal');
const dictCard = dictModal.querySelector('.dict-modal-card');
function setDictTab(tab) {
  const switching = dictModal.classList.contains('is-open') && tab !== S.dictTab;
  const previousHeight = switching ? dictCard.offsetHeight : 0;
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
  vocabExport.open = false;
  vocabExport.hidden = !targetIdx || !vocabReady || !S.vocabItems.length;
  // Keep the sheet steady until real content replaces the loading message.
  if (targetIdx && !vocabReady && !vocabSaving) {
    if (previousHeight) dictCard.style.height = previousHeight + 'px';
    loadVocabulary();
  } else {
    dictCard.style.removeProperty('height');
  }
  if (switching) settingsSheets.get(dictModal)?.resizeFrom(previousHeight);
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
  vocabReady = false;
  S.dictIndexFailed = false;
  setDictTab(S.dictTab || 'packs');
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

const vocabExport = document.getElementById('vocabExport');
const vocabFilters = document.getElementById('vocabFilters');
const vocabSearch = document.getElementById('vocabSearchInput');
const vocabList = document.getElementById('dictVocabList');
let vocabStatus = 'all';
let vocabMatches = [];
let vocabReady = false;
let vocabLoading = false;
let vocabSaving = false;
const vocabMask = document.getElementById('vocabMask');
const vocabNotice = document.getElementById('vocabNotice');

vocabMask.addEventListener('click', () => {
  const masked = vocabList.classList.toggle('masked');
  vocabMask.setAttribute('aria-pressed', String(masked));
  vocabMask.textContent = masked ? '显示释义' : '隐藏释义';
  if (masked) {
    for (const toggle of vocabList.querySelectorAll('[aria-expanded="true"]')) {
      setVocabExpanded(toggle, false);
    }
  }
});

dictModal.addEventListener('click', e => {
  if (!e.target.closest('#vocabExport summary')) vocabExport.open = false;
});
vocabExport.addEventListener('keydown', e => {
  if (e.key === 'Escape' && vocabExport.open) {
    e.stopPropagation();
    vocabExport.open = false;
    vocabExport.querySelector('summary').focus();
  }
});
vocabFilters.addEventListener('click', e => {
  const button = e.target.closest('button');
  if (!button || button.dataset.status === vocabStatus) return;
  vocabStatus = button.dataset.status;
  renderVocabulary();
});

async function loadVocabulary() {
  if (vocabLoading || vocabSaving) return;
  vocabReady = false;
  vocabLoading = true;
  vocabExport.hidden = true;
  vocabNotice.hidden = true;
  vocabStatus = 'all';
  vocabSearch.value = '';
  vocabSearch.disabled = true;
  vocabFilters.hidden = true;
  vocabList.innerHTML = '<div class="empty" role="status">正在读取生词本…</div>';
  try {
    const r = await fetch('/api/vocabulary', { cache: 'no-store' });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json();
    if (!r.ok || !d?.ok || !Array.isArray(d.items)) throw new Error();
    S.vocabItems = d.items;
    vocabReady = true;
    vocabFilters.hidden = false;
    vocabSearch.disabled = false;
    vocabExport.hidden = S.dictTab !== 'vocab' || !d.items.length;
    renderVocabulary();
  } catch {
    vocabList.innerHTML = '<div class="empty" role="alert">生词本读取失败 <button type="button" class="btn btn-soft btn-xs" onclick="loadVocabulary()">重试</button></div>';
  } finally {
    vocabLoading = false;
    if (dictCard.style.height) {
      const height = dictCard.offsetHeight;
      dictCard.style.removeProperty('height');
      settingsSheets.get(dictModal)?.resizeFrom(height);
    }
  }
}

function renderVocabulary(keepPosition = false) {
  const scroll = keepPosition ? vocabList.scrollTop : 0;
  const loaded = keepPosition ? vocabList.querySelectorAll('.vocab-row').length : 0;
  const q = vocabSearch.value.trim().toLowerCase();
  const matches = q ? S.vocabItems.filter(it =>
    [it.term, it.meaning, it.book, it.example].some(s => s?.toLowerCase().includes(q))
  ) : S.vocabItems;
  const mastered = matches.filter(it => it.mastered).length;
  const counts = { all: matches.length, review: matches.length - mastered, mastered };
  for (const button of vocabFilters.querySelectorAll('button')) {
    const status = button.dataset.status;
    button.setAttribute('aria-pressed', String(status === vocabStatus));
    button.querySelector('span').textContent = counts[status];
  }
  vocabMatches = vocabStatus === 'all' ? matches :
    matches.filter(it => Boolean(it.mastered) === (vocabStatus === 'mastered'));
  vocabList.replaceChildren();
  vocabList.scrollTop = 0;
  if (!vocabMatches.length) {
    const text = q ? '没有匹配的生词' : vocabStatus === 'review' ? '暂无待复习的生词' :
      vocabStatus === 'mastered' ? '暂无已掌握的生词' : '在开源阅读中查词后，点「加入生词本」';
    vocabList.innerHTML = `<div class="empty" role="status">${text}</div>`;
    return;
  }
  appendVocabulary(0, Math.max(50, loaded));
  vocabList.scrollTop = scroll;
}

function appendVocabulary(start, size = 50) {
  const end = Math.min(start + size, vocabMatches.length);
  const rows = vocabMatches.slice(start, end).map((it, i) => `
    <div class="vocab-row" data-index="${start + i}">
      <button type="button" class="vocab-toggle" aria-expanded="false">
        <span class="vocab-term">${esc(it.term)}</span>
        <span class="vocab-state${it.mastered ? ' mastered' : ''}">${it.mastered ? '已掌握' : '待复习'}</span>
        <svg class="ic ic-sm" viewBox="0 0 24 24" aria-hidden="true"><path d="m6 9 6 6 6-6"/></svg>
        <span class="vocab-reveal">查看释义</span>
        <span class="vocab-meaning">${esc(it.meaning || '暂无释义')}</span>
      </button>
      <div class="vocab-detail" aria-hidden="true" inert><div>
        ${it.example ? `<blockquote>${esc(it.example)}</blockquote>` : ''}
        <div class="vocab-meta">${it.book ? `<span>${esc(it.book)}</span>` : ''}<span>查询 ${Number(it.hits) || 1} 次</span></div>
        ${it.revision ? `<div class="vocab-actions">
          <button type="button" class="btn btn-sm btn-danger" data-action="remove">移除</button>
          <button type="button" class="btn btn-sm" data-action="${it.mastered ? 'review' : 'master'}">${it.mastered ? '恢复待复习' : '标记已掌握'}</button>
        </div>` : '<div class="vocab-readonly">此词条仅供查看</div>'}
      </div></div>
    </div>`).join('');
  vocabList.insertAdjacentHTML('beforeend', rows);
  if (end < vocabMatches.length) {
    vocabList.insertAdjacentHTML('beforeend', `<button type="button" class="btn btn-soft btn-sm vocab-more">加载更多 · 还有 ${vocabMatches.length - end} 个</button>`);
    vocabList.lastElementChild.onclick = e => {
      e.currentTarget.remove();
      appendVocabulary(end);
    };
  }
}

function setVocabExpanded(toggle, open) {
  toggle.setAttribute('aria-expanded', String(open));
  const detail = toggle.nextElementSibling;
  detail.setAttribute('aria-hidden', String(!open));
  detail.toggleAttribute('inert', !open);
}

vocabList.addEventListener('click', e => {
  const toggle = e.target.closest('.vocab-toggle');
  if (toggle) {
    setVocabExpanded(toggle, toggle.getAttribute('aria-expanded') !== 'true');
    return;
  }
  const button = e.target.closest('[data-action]');
  if (!button || vocabSaving) return;
  const row = button.closest('.vocab-row');
  const item = vocabMatches[Number(row.dataset.index)];
  const action = button.dataset.action;
  if (action === 'remove') {
    openConfirm('移出生词本', `确定从开源阅读移除「${item.term}」及其查询记录？此操作无法撤销。`, '移除', true,
      () => editVocabulary(item, action));
  } else {
    editVocabulary(item, action);
  }
});

function showVocabNotice(text, label, onClick) {
  vocabNotice.querySelector('span').textContent = text;
  const button = vocabNotice.querySelector('button');
  button.hidden = !label;
  button.onclick = onClick || null;
  button.textContent = label || '';
  vocabNotice.hidden = false;
}

async function editVocabulary(item, action, undo = false) {
  if (vocabSaving || vocabLoading || !S.vocabItems.includes(item)) return;
  vocabSaving = true;
  vocabNotice.hidden = true;
  vocabList.setAttribute('aria-busy', 'true');
  const { term, revision, mastered } = item;
  try {
    const r = await fetch('/api/vocabulary', {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ term, revision, mastered, action }),
    });
    if (r.status === 401) { showAuthGate(); return; }
    const data = await r.json();
    if (!r.ok || !data.ok) {
      showVocabNotice(data.error || '操作未完成', '刷新', loadVocabulary);
      return;
    }
    const removing = action === 'remove';
    const index = vocabMatches.indexOf(item);
    const row = vocabList.querySelector(`.vocab-row[data-index="${index}"]`);
    if (row && (removing || vocabStatus !== 'all') && row.animate &&
        !matchMedia('(prefers-reduced-motion: reduce)').matches) {
      await row.animate([
        { height: row.offsetHeight + 'px', opacity: 1, overflow: 'hidden' },
        { height: '0px', opacity: 0, overflow: 'hidden' },
      ], { duration: 240, easing: 'cubic-bezier(.3,0,.2,1)' }).finished.catch(() => {});
    }
    if (removing) S.vocabItems = S.vocabItems.filter(it => it !== item);
    else item.mastered = action === 'master';
    renderVocabulary(true);
    vocabExport.hidden = S.dictTab !== 'vocab' || !S.vocabItems.length;
    if (removing || undo) {
      showVocabNotice(removing ? `已移除「${term}」` : '已撤销');
    } else {
      showVocabNotice(`「${term}」${item.mastered ? '已掌握' : '已恢复待复习'}`, '撤销',
        () => editVocabulary(item, item.mastered ? 'review' : 'master', true));
    }
  } catch {
    showVocabNotice('未能确认操作结果', '刷新', loadVocabulary);
  } finally {
    vocabList.removeAttribute('aria-busy');
    vocabSaving = false;
  }
}
