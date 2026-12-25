/* Kindle-Legado 0.4.0 Adaptation Helpers (Groups, Pins, Catalog, Switch, Cover Reset, Android Exchange) */
const L040 = {
  groupTargetIds: [],
  groupChanges: new Map(),
  groupEditingId: '',
  groupSelection: null,
  groupBusy: false,
  switchTargetIds: [],
  switchIsSingle: false,
  switchItems: [],
  switchOffset: 0,
  switchHasMore: false,
  switchLoading: false,
  switchStep: 'sources',
  switchBusy: false,
  switchSelectedSourceName: '',
  switchTarget: null,
  switchChapters: [],
  switchShowAllChapters: false,
  switchDescBackup: '',
  exchangeFile: '',
  exchangeToken: '',
  exchangeBusy: false,
  catalogBusy: false,
  androidBooksFolder: '',
  androidBooksBusy: false,
  bookUploadBusy: false,
};

function apply040ShelfPayload(d) {
  if (!d) return;
  if (typeof d.shelfOrder === 'string') {
    S.shelfOrder = normalizeShelfOrder(d.shelfOrder);
  }
  if (Array.isArray(d.items)) {
    S.shelf = d.items;
  }
  if (Array.isArray(d.groups)) {
    S.shelfGroups = d.groups;
    if (S.shelfGroupId && !S.shelfGroups.some(g => g.id === S.shelfGroupId)) {
      S.shelfGroupId = '';
    }
  }
  if (S.shelfSelectedIds && S.shelfSelectedIds.length) {
    const existing = new Set(S.shelf.map(b => b.id));
    S.shelfSelectedIds = S.shelfSelectedIds.filter(id => existing.has(id));
  }
}

// The worker exposes membership, but not the order in which books were added.
// Keep just three ids and their fan positions per folder, local to this device.
const bagColors = {blue:'雾蓝',mint:'青瓷',honey:'蜂蜜',clay:'陶土',rose:'蔷薇',iris:'鸢尾',slate:'青灰'};
function bagStoreKey(id) {
  return 'kd_bag_v1:' + JSON.stringify([_pageDeviceId || S.status?.deviceId || S.status?.serialTail || location.host, id]);
}
function storedBag(id) {
  try {
    const v = JSON.parse(localStorage.getItem(bagStoreKey(id)));
    if (v && Object.hasOwn(bagColors, v.color) && Array.isArray(v.order) && v.order.length <= 3 &&
        v.order.every(item => typeof item?.id === 'string' && [0,1,2].includes(item.slot))) return v;
  } catch {}
  return null;
}
function writeBag(id, bag) {
  try { localStorage.setItem(bagStoreKey(id), JSON.stringify(bag)); } catch {}
}

// The server owns color only. Cover order and the offline copy stay per client.
const bagSync = {device:'', colors:new Map(), pending:new Map(), saving:false, timer:0, revision:0};
function readBag(id) {
  const bag = storedBag(id) || {color:'blue',order:[], defaultOnly:true};
  bag.color = bagSync.colors.get(id) || bag.color;
  return bag;
}

function paintBagColor(id, color) {
  const bag = storedBag(id);
  if (bag?.color !== color || bag?.defaultOnly) writeBag(id, {order:bag?.order || [], color});
  bagSync.colors.set(id, color);
  for (const el of document.querySelectorAll('#shelfGrid .shelf-folder, #shelfGroupsManageList [data-group-id]')) {
    if (el.dataset.groupId !== id) continue;
    const pocket = el.querySelector('.folder-pocket');
    if (pocket) pocket.dataset.bag = color;
    for (const swatch of el.querySelectorAll('.bag-color')) {
      swatch.setAttribute('aria-pressed', String(swatch.dataset.bag === color));
    }
  }
  if (shelfFolderOpen() && S.shelfGroupId === id) {
    bagColor.dataset.bag = color;
    const preview = bagPalette.querySelector('.folder-pocket');
    if (preview) preview.dataset.bag = color;
    for (const swatch of bagPalette.querySelectorAll('button[data-bag]')) {
      swatch.setAttribute('aria-pressed', String(swatch.dataset.bag === color));
    }
  }
}

function scheduleBagSave() {
  clearTimeout(bagSync.timer);
  bagSync.timer = setTimeout(flushBagColors, 320);
}

function chooseBagColor(id, color) {
  if (!id || !Object.hasOwn(bagColors, color)) return;
  paintBagColor(id, color);
  bagSync.pending.set(id, {color, legacy:false});
  if (bagSync.device) scheduleBagSave();
}

function applyBagColors(data) {
  // Old servers and offline snapshots use local preferences only.
  if (!data.bagDevice || !Array.isArray(data.groups)) return;
  if ((_pageDeviceId && data.bagDevice !== _pageDeviceId) ||
      (bagSync.device && data.bagDevice !== bagSync.device)) return;
  bagSync.device = data.bagDevice;
  if (!data.bagColors) return; // Unreadable preferences must not trigger a migration.
  for (const {id} of data.groups) {
    if (bagSync.pending.has(id)) continue;
    const remote = data.bagColors[id];
    if (Object.hasOwn(bagColors, remote)) {
      if (bagSync.colors.get(id) !== remote) paintBagColor(id, remote);
    } else {
      const prior = storedBag(id);
      if (prior && !prior.defaultOnly) bagSync.pending.set(id, {color:prior.color, legacy:true});
    }
  }
  if (bagSync.pending.size && !bagSync.saving) scheduleBagSave();
}

async function flushBagColors() {
  clearTimeout(bagSync.timer);
  if (!bagSync.device || bagSync.saving || !bagSync.pending.size) return;
  const batch = new Map(bagSync.pending);
  const body = {device:bagSync.device, colors:Object.create(null), legacy:Object.create(null)};
  for (const [id, edit] of batch) body[edit.legacy ? 'legacy' : 'colors'][id] = edit.color;
  bagSync.saving = true;
  try {
    const response = await fetch('/api/shelf/colors', {
      method:'POST', headers:{'Content-Type':'application/json'}, body:JSON.stringify(body),
      signal:window.AbortSignal?.timeout?.(8000), keepalive:true
    });
    const data = await response.json();
    if (!response.ok || !data?.ok || !data.bagColors) throw new Error();
    bagSync.revision++;
    for (const [id, edit] of batch) {
      if (bagSync.pending.get(id) !== edit) continue;
      const color = data.bagColors[id];
      if (Object.hasOwn(bagColors, color)) paintBagColor(id, color);
      else if (!edit.legacy) toast('书夹已变化，请刷新书架', 'warn');
    }
  } catch {
    if ([...batch.values()].some(edit => !edit.legacy)) toast('颜色未能保存到 Kindle，请重新选色', 'warn');
  } finally {
    for (const [id, edit] of batch) {
      if (bagSync.pending.get(id) === edit) bagSync.pending.delete(id);
    }
    bagSync.saving = false;
    if (bagSync.pending.size) scheduleBagSave();
  }
}
window.addEventListener('pagehide', flushBagColors);

// Reuse the vacated position at the front of the stack. The two remaining
// covers keep their own angles and coordinates, even after a reload.
function bagOrder(previous, members, added = []) {
  const order = previous.filter(item => members.has(item.id) && !added.includes(item.id));
  const vacant = () => [0,1,2].find(slot => !order.some(item => item.slot === slot));
  for (const id of members) {
    if (order.length === 3) break;
    if (!added.includes(id) && !order.some(item => item.id === id)) order.push({id, slot:vacant()});
  }
  for (const id of added) {
    if (!members.has(id)) continue;
    const slot = order.length === 3 ? order.shift().slot : vacant();
    order.push({id, slot});
  }
  return order;
}
function updateBagOrder(edit, books, previous) {
  const {group, action, ids} = edit;
  if (action === 'delete') {
    bagSync.pending.delete(group);
    bagSync.colors.delete(group);
    try { localStorage.removeItem(bagStoreKey(group)); } catch {}
    return;
  }
  if (!group || !['set_membership','move_to_group'].includes(action)) return;
  const bag = readBag(group);
  const members = new Set(books.filter(b => b.groupIds?.includes(group)).map(b => b.id));
  const existing = new Set(S.shelf.filter(b => b.groupIds?.includes(group)).map(b => b.id));
  const added = ids.filter(id => !existing.has(id) && members.has(id));
  const anchor = Array.from(document.querySelectorAll('#shelfGrid .shelf-folder')).find(el => el.dataset.groupId === group);
  const prior = previous || (anchor ? Array.from(anchor.querySelectorAll('.folder-book:not(.is-retiring)'), el =>
    ({id:el.dataset.coverId || el.dataset.preview,slot:Number(el.dataset.slot)})) : bag.order);
  bag.order = bagOrder(prior, members, added);
  if (added.length) rememberBagCovers(bag.order.map(item => item.id));
  writeBag(group, bag);
}

// A book can live in several folders. Unknown group ids must never hide it.
function shelfHomeItems(books) {
  const recentRank = buildShelfRecentRankMap(books);
  const folders = new Map(S.shelfGroups.map((group, groupIdx) => [
    group.id,
    { group, members: new Map(), bag: readBag(group.id), groupIdx, order: Infinity },
  ]));
  const rootBooks = [];
  for (const book of books) {
    let grouped = false;
    const bookOrder = recentRank.get(book);
    for (const id of book.groupIds || []) {
      const folder = folders.get(id);
      if (!folder) continue;
      grouped = true;
      folder.members.set(book.id, book);
      if (bookOrder < folder.order) folder.order = bookOrder;
    }
    if (book.pinned || !grouped) rootBooks.push(book);
  }
  const tiles = [];
  for (const book of rootBooks) {
    tiles.push({
      item: book,
      pinRank: book.pinned ? 1 : 0,
      order: recentRank.get(book),
      manualRank: typeof book.manualRank === 'number' && book.manualRank > 0 ? book.manualRank : 0,
      title: book.name || '',
    });
  }
  for (const folder of folders.values()) {
    tiles.push({
      item: folder,
      pinRank: folder.group.pinned ? 2 : 0,
      order: folder.members.size ? folder.order : books.length + folder.groupIdx + 1,
      manualRank: typeof folder.group.manualRank === 'number' && folder.group.manualRank > 0 ? folder.group.manualRank : 0,
      title: folder.group.name || '',
    });
  }
  const orderMode = normalizeShelfOrder(S.shelfOrder);
  tiles.sort((a, b) => {
    if (a.pinRank !== b.pinRank) return b.pinRank - a.pinRank;
    if (orderMode === 'manual') {
      if (a.manualRank !== b.manualRank) {
        return a.manualRank > 0 && (!b.manualRank || a.manualRank < b.manualRank) ? -1 : 1;
      }
    } else if (orderMode === 'title') {
      if (a.title !== b.title) return a.title < b.title ? -1 : 1;
    }
    return a.order - b.order;
  });
  return tiles.map(t => t.item);
}

function folderPocket({members, bag}, available = new Set()) {
  const order = bagOrder(bag.order, new Set(members.keys()));
  const covers = order.map(({id,slot}) => {
    const b = members.get(id);
    const file = b.hasCover && b.coverFile || '';
    const direct = available.delete(id) && bagThumbnails.get(id)?.file !== file;
    return `<span class="folder-book" data-slot="${slot}" data-cover-file="${esc(file)}" ${direct ? 'data-cover-id' : 'data-preview'}="${esc(id)}">${shelfCoverArt(b)}${direct ? shelfCoverImage(b) : ''}</span>`;
  }).join('');
  return `<span class="folder-pocket" aria-hidden="true" data-bag="${bag.color}" data-size="${order.length}">${covers}<span class="bag-lip"></span></span>`;
}

function shelfFolderCard(folder, available) {
  const {group, members} = folder;
  return `<button type="button" class="book-card shelf-item shelf-folder" data-group-id="${esc(group.id)}"
    title="${esc(group.name)}" aria-haspopup="dialog" onclick="openShelfFolder(this)">
    ${folderPocket(folder, available)}
    <span class="book-title">${esc(group.name)}</span>
    <span class="book-author"><span>${group.count ?? members.size} 本</span>${group.pinned ? '<strong>置顶</strong>' : ''}</span>
  </button>`;
}

function setShelfGroupFilter(gid) {
  S.shelfPendingInspect = '';
  if (S.shelfSelectedId) closeShelfMezzanine();
  if (gid && !S.shelfGroupId) S.shelfRootPage = S.shelfPage;
  S.shelfGroupId = gid || '';
  S.shelfPage = gid ? 1 : S.shelfRootPage;
  if (!gid) {
    S.shelfFilter = 'all';
    document.getElementById('shelfSearch').value = '';
    syncClearBtn('shelfSearch', 'shelfSearchClear');
  }
  renderShelf();
}

function sync040RunningUI(running) {
  if (document.getElementById('bookSwitchModal')?.classList.contains('is-visible') &&
      L040.switchLocked !== running) {
    const desc = document.getElementById('bookSwitchModalDesc');
    if (desc && L040.switchIsSingle && L040.switchStep === 'sources' && L040.switchItems.length) {
      desc.textContent = L040.switchDescBackup = switchCandidatesDescription(running);
    }
    renderBookSwitchList();
  }
  if (running) closeShelfBookMoreMenu();
  const can040 = !!(S.shelfSupports040 || (S.shelfGroups || []).length > 0 || (typeof isLegadoVersion040Plus === 'function' && isLegadoVersion040Plus()));
  const grpItem = document.getElementById('shelfMoreGroupsItem');
  if (grpItem) {
    grpItem.style.display = can040 ? 'flex' : 'none';
    grpItem.disabled = shelfGroupsLocked(running);
    grpItem.title = grpItem.disabled ? '开源阅读运行中，已锁定' : '管理书架分组';
  }
  for (const btn of document.querySelectorAll('#shelfGroupsManageList .grp-delete')) {
    btn.classList.toggle('is-locked', shelfGroupsLocked(running));
    btn.title = shelfGroupsLocked(running) ? '退出开源阅读后可删除分组' : '';
  }
  const refItem = document.getElementById('shelfMoreRefreshItem');
  const refLbl = document.getElementById('shelfMoreRefreshLbl');
  if (refItem) {
    const hasOnline = (S.shelf || []).some(b => !b.isLocal);
    refItem.style.display = can040 && hasOnline ? 'flex' : 'none';
    refItem.disabled = running || L040.catalogBusy || !hasOnline;
    if (refLbl) refLbl.textContent = L040.catalogBusy ? '刷新中…' : '刷新目录';
    refItem.title = running ? '开源阅读运行中，已锁定' : (hasOnline ? '刷新在线书目录' : '书架暂无在线书籍');
  }
  const exUp = document.getElementById('exchangeUploadBtn');
  const exUpHist = document.getElementById('exchangeUploadHistBtn');
  const exExp = document.getElementById('exchangeExportBtn');
  const exExpAnn = document.getElementById('exchangeExportAnnBtn');
  const exExpHist = document.getElementById('exchangeExportHistBtn');
  const can050 = typeof isLegadoVersion050Plus === 'function' && isLegadoVersion050Plus();
  const can060 = typeof isLegadoVersion060Plus === 'function' && isLegadoVersion060Plus();
  if (exUp) exUp.disabled = running || L040.exchangeBusy;
  if (exUpHist) {
    exUpHist.style.display = can060 ? 'inline-flex' : 'none';
    exUpHist.disabled = running || L040.exchangeBusy;
  }
  if (exExp) exExp.disabled = running || L040.exchangeBusy;
  if (exExpAnn) {
    exExpAnn.style.display = can050 ? 'inline-flex' : 'none';
    exExpAnn.disabled = running || L040.exchangeBusy;
  }
  if (exExpHist) {
    exExpHist.style.display = can060 ? 'inline-flex' : 'none';
    exExpHist.disabled = running || L040.exchangeBusy;
  }
  const abAllBtn = document.getElementById('androidBooksDownloadAllBtn');
  if (abAllBtn) {
    abAllBtn.style.display = can060 ? 'inline-flex' : 'none';
    abAllBtn.disabled = running || L040.androidBooksBusy;
  }
}

async function requestShelfEdit(payload, expectedName) {
  if (payload.action === 'rename' && isLegadoLocked()) payload = {...payload, expectedName};
  const r = await fetch('/api/shelf/edit', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  });
  if (r.status === 401) { showAuthGate(); return null; }
  const d = await r.json().catch(() => ({}));
  if (!r.ok || !d.ok) {
    if (r.status === 409 && d.code === 'legado_running') refreshStatus();
    throw Object.assign(new Error(d.error || '操作失败'), {code:d.code, status:r.status});
  }
  return d;
}

// Reuse the same edits as the group manager. Creation and membership are
// separate worker operations. Keep the intermediate empty folder off screen.
async function saveShelfDrop(id, from, into, other, previous, initial) {
  let group = from || into;
  let name = S.shelfGroups.find(g => g.id === group)?.name;
  const created = !group;
  if (created) {
    name = initial;
    const data = await requestShelfEdit({action:'create', name});
    if (!data) return;
    const added = data.groups?.find(g => g.name === name && !S.shelfGroups.some(old => old.id === g.id));
    apply040ShelfPayload(data);
    if (!added) throw new Error('未能确认新分组，请刷新书架');
    group = added.id;
  }
  const ids = created ? [other, id] : [id];
  try {
    const edit = {action:'set_membership', group, ids, present:!from};
    if (!await saveShelfEdit(edit, undefined, previous)) return;
    return {group, name, created};
  } catch (error) {
    // A lost response may have succeeded. Never delete a possibly populated group.
    if (created) throw new Error('已建「' + name + '」，请刷新确认书籍是否加入');
    throw error;
  }
}

async function saveShelfEdit(payload, expectedName, previous) {
  const d = await requestShelfEdit(payload, expectedName);
  if (!d) return null;
  updateBagOrder(payload, d.items, previous);
  apply040ShelfPayload(d);
  return d;
}

async function postShelfEdit(payload, expectedName) {
  const d = await saveShelfEdit(payload, expectedName);
  if (!d) return null;
  renderShelf();
  refreshStatus();
  return d;
}

async function toggleBookPinned(bookId, pinned) {
  if (!bookId || shelfGroupsLocked()) return;
  try {
    await postShelfEdit({ action: 'set_pinned', pinned: !!pinned, ids: [bookId] });
    toast(pinned ? '已置顶书籍' : '已取消置顶', 'ok');
  } catch (e) {
    toast(e.message || '置顶操作失败', 'err');
  }
}

async function batchSetShelfPinned(pinned) {
  const ids = (S.shelfSelectedIds || []).slice();
  if (!ids.length || shelfGroupsLocked()) return;
  try {
    await postShelfEdit({ action: 'set_pinned', pinned: !!pinned, ids });
    toast(pinned ? `已置顶 ${ids.length} 本书籍` : `已取消 ${ids.length} 本书籍置顶`, 'ok');
  } catch (e) {
    toast(e.message || '批量置顶失败', 'err');
  }
}

async function postShelfFinished(ids, finished) {
  const r = await fetch('/api/shelf/finished', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ ids, finished: !!finished }),
  });
  if (r.status === 401) { showAuthGate(); return null; }
  const d = await r.json().catch(() => ({}));
  if (!r.ok || !d.ok) {
    if (r.status === 409 && d.code === 'legado_running') refreshStatus();
    throw new Error(d.error || '更新已读完状态失败');
  }
  apply040ShelfPayload(d);
  renderShelf();
  refreshStatus();
  if (S.readingStats && typeof loadReadingStats === 'function') loadReadingStats(true);
  return d;
}

async function toggleBookFinished(bookId, finished) {
  if (!bookId || isLegadoLocked()) return;
  try {
    await postShelfFinished([bookId], !!finished);
    toast(finished ? '已标记为已读完' : '已取消已读完标记', 'ok');
  } catch (e) {
    toast(e.message || '更新已读完状态失败', 'err');
  }
}

async function batchSetShelfFinished(finished) {
  const ids = (S.shelfSelectedIds || []).slice();
  if (!ids.length || isLegadoLocked()) return;
  try {
    const d = await postShelfFinished(ids, !!finished);
    if (!d) return;
    const cnt = d.updated || ids.length;
    toast(finished ? `已将 ${cnt} 本书籍标为已读完` : `已取消 ${cnt} 本书籍的已读完标记`, 'ok');
  } catch (e) {
    toast(e.message || '批量更新已读完状态失败', 'err');
  }
}

function showGroupCreator(forBooks, open) {
  const modal = document.getElementById(forBooks ? 'bookGroupsModal' : 'shelfGroupsModal');
  const add = modal.querySelector('.grp-add');
  const row = modal.querySelector('.grp-create-row');
  add.hidden = open;
  add.setAttribute('aria-expanded', String(open));
  row.hidden = !open;
  const input = row.querySelector('input');
  input.value = '';
  if (open) {
    if (!forBooks && L040.groupEditingId) cancelRenameShelfGroup();
    input.focus();
  }
}

function openShelfGroupsModal() {
  if (L040.groupBusy) return;
  L040.groupSelection = null;
  if (shelfGroupsLocked()) return toast('开源阅读运行中，请先退出后再管理分组', 'warn');
  L040.groupEditingId = '';
  showGroupCreator(false, false);
  renderShelfGroupsManageList();
  openModal('shelfGroupsModal');
}

function groupSummary(folder, partial = '', count = folder.group.count ?? folder.members.size) {
  const {group} = folder;
  return `<span class="grp-thumb">${folderPocket(folder)}</span>
    <span class="grp-label"><strong>${esc(group.name)}</strong>
      <small>${count} 本${group.pinned ? ' · 置顶' : ''}${partial ? ' · ' + partial : ''}</small>
    </span>`;
}

// Use mounted artwork when available, and locally typeset covers elsewhere.
function fillGroupPreviews(list) {
  const cards = new Map(Array.from(document.querySelectorAll('#shelfGrid .shelf-folder'),
    el => [el.dataset.groupId, el.querySelector('.folder-pocket')]));
  const ids = pocket => Array.from(pocket.querySelectorAll('.folder-book:not(.is-retiring)'),
    layer => layer.dataset.coverId || layer.dataset.preview);
  for (const row of list.children) {
    const anchor = cards.get(row.dataset.groupId);
    const thumb = row.querySelector('.grp-thumb');
    if (!thumb || !anchor) continue;
    const covers = ids(anchor);
    if (covers.length === Number(thumb.firstElementChild.dataset.size) &&
        ids(thumb).every((id, index) => covers[index] === id)) {
      thumb.replaceChildren(buildBagPreview(anchor));
    }
  }
}

function renderShelfGroupsManageList() {
  const box = document.getElementById('shelfGroupsManageList');
  const folders = shelfHomeItems(S.shelf).filter(item => item.group);
  const canPin = isLegadoVersion070Plus();
  box.innerHTML = folders.map(folder => {
    const g = folder.group;
    if (L040.groupEditingId === g.id) {
      return `<div class="grp-row grp-edit" data-group-id="${esc(g.id)}">
        <input class="input" id="grpRenameInput" aria-label="分组名称" value="${esc(g.name)}" maxlength="40"
          onkeydown="if(event.key==='Enter'&&!event.isComposing)saveRenameShelfGroup(L040.groupEditingId)">
        <button type="button" class="btn btn-soft btn-xs" onclick="cancelRenameShelfGroup()">取消</button>
        <button type="button" class="btn btn-xs" onclick="saveRenameShelfGroup(L040.groupEditingId)">保存</button>
      </div>`;
    }
    return `<div class="grp-row" data-group-id="${esc(g.id)}">
      <button type="button" class="grp-summary" aria-expanded="false" onclick="expandGroupRow(this)">
        ${groupSummary(folder)}
        <svg class="ic ic-sm" viewBox="0 0 24 24"><path d="m6 9 6 6 6-6"/></svg>
      </button>
      <div class="grp-tools" hidden>
        ${bagSwatches(folder.bag.color)}
        <div class="grp-actions">
          <button type="button" onclick="startRenameShelfGroup(this.closest('.grp-row').dataset.groupId)">重命名</button>
          ${canPin ? `<button type="button" onclick="toggleShelfGroupPinned(this.closest('.grp-row').dataset.groupId,${!g.pinned})">${g.pinned ? '取消置顶' : '置顶'}</button>` : ''}
          <button type="button" class="grp-delete${shelfGroupsLocked() ? ' is-locked' : ''}" onclick="deleteShelfGroup(this.closest('.grp-row').dataset.groupId)">删除分组</button>
        </div>
      </div>
    </div>`;
  }).join('') || '<div class="empty">暂无分组</div>';
  fillGroupPreviews(box);
  syncGroupSelection();
}

function expandGroupRow(button) {
  if (L040.groupBusy) return;
  if (L040.groupSelection) {
    const id = button.parentElement.dataset.groupId;
    if (!L040.groupSelection.delete(id)) L040.groupSelection.add(id);
    syncGroupSelection();
    return;
  }
  const tools = button.nextElementSibling;
  const open = tools.hidden;
  for (const other of document.querySelectorAll('#shelfGroupsManageList .grp-summary[aria-expanded="true"]')) {
    other.setAttribute('aria-expanded','false');
    other.nextElementSibling.hidden = true;
  }
  if (!open) return;
  button.setAttribute('aria-expanded','true');
  tools.hidden = false;
  tools.querySelector('.bag-swatches').onclick = event => {
    const color = event.target.closest('button')?.dataset.bag;
    if (!color) return;
    const id = button.parentElement.dataset.groupId;
    chooseBagColor(id, color);
  };
  button.parentElement.scrollIntoView({block:'nearest'});
}

async function createShelfGroup(forBooks = false) {
  if (shelfGroupsLocked()) return;
  const inp = document.getElementById(forBooks ? 'bookNewGroupName' : 'newGroupNameInput');
  const name = inp.value.trim();
  if (!name) { toast('请输入分组名称', 'warn'); inp.focus(); return; }
  if (S.shelfGroups.some(g => g.name === name)) return toast('分组名称已存在', 'warn');
  const btn = document.getElementById(forBooks ? 'bookNewGroupBtn' : 'createGroupBtn');
  if (btn.disabled || (forBooks && document.getElementById('bookGroupsDone').disabled)) return;
  const ids = forBooks ? L040.groupTargetIds.slice() : [];
  const list = document.getElementById(forBooks ? 'bookGroupsCheckList' : 'shelfGroupsManageList');
  btn.disabled = inp.disabled = list.inert = true;
  if (forBooks) {
    document.getElementById('bookGroupsSecondary').disabled = true;
    document.getElementById('bookGroupsDone').disabled = true;
    btn.textContent = '创建中…';
  }
  let created;
  try {
    const data = await requestShelfEdit({action:'create', name});
    if (!data) return;
    created = data.groups?.find(g => g.name === name && !S.shelfGroups.some(old => old.id === g.id));
    apply040ShelfPayload(data);
    showGroupCreator(forBooks, false);
    if (forBooks) {
      if (!created) throw new Error('未能确认新分组，请刷新书架');
      const edit = {action:'set_membership', group:created.id, present:true, ids};
      const result = await requestShelfEdit(edit);
      if (!result) return;
      updateBagOrder(edit, result.items);
      apply040ShelfPayload(result);
    }
  } catch (e) {
    toast(created ? `已建「${name}」，请确认书籍是否加入` : e.message || '新建分组失败', 'err');
  } finally {
    btn.disabled = inp.disabled = list.inert = false;
    if (forBooks) {
      document.getElementById('bookGroupsSecondary').disabled = false;
      document.getElementById('bookGroupsDone').disabled = false;
      btn.textContent = '新建并加入';
    }
    if (created) {
      renderShelf();
      refreshStatus();
      if (forBooks) renderBookGroupsCheckList();
      else renderShelfGroupsManageList();
      Array.from(list.children).find(row => row.dataset.groupId === created.id)?.scrollIntoView({block:'nearest'});
    }
  }
}

function startRenameShelfGroup(gid) {
  showGroupCreator(false, false);
  L040.groupEditingId = gid;
  renderShelfGroupsManageList();
  const inp = document.getElementById('grpRenameInput');
  if (inp) { inp.focus(); inp.select(); }
}

function cancelRenameShelfGroup() {
  L040.groupEditingId = '';
  renderShelfGroupsManageList();
}

async function saveRenameShelfGroup(gid) {
  const inp = document.getElementById('grpRenameInput');
  if (!inp || inp.disabled || shelfGroupsLocked()) return;
  const name = inp.value.trim();
  if (!name) { toast('分组名称不能为空', 'warn'); inp.focus(); return; }
  if (S.shelfGroups.some(g => g.id !== gid && g.name === name)) return toast('分组名称已存在', 'warn');
  if (S.shelfGroups.find(g => g.id === gid)?.name === name) return cancelRenameShelfGroup();
  inp.disabled = true;
  try {
    if (!await postShelfEdit({ action: 'rename', group: gid, name }, inp.defaultValue)) return;
    cancelRenameShelfGroup();
  } catch (e) {
    toast(e.message || '重命名失败', 'err');
  } finally {
    inp.disabled = false;
  }
}

const groupManager = document.getElementById('shelfGroupsModal');
const groupRows = document.getElementById('shelfGroupsManageList');

function syncGroupSelection() {
  const selected = L040.groupSelection;
  const groups = S.shelfGroups;
  const multi = !!selected;
  const picking = document.getElementById('grpSelect');
  const all = document.getElementById('grpAll');
  groupManager.classList.toggle('is-picking', multi);
  groupManager.querySelector('.mini-btn').hidden = multi;
  groupManager.querySelector('.grp-add').inert = multi;
  picking.hidden = !groups.length || !!L040.groupEditingId;
  picking.textContent = multi ? '取消' : '多选';
  all.hidden = !multi;
  document.getElementById('grpBatch').inert = !multi;
  document.getElementById('shelfGroupsModalTitle').textContent = multi ? '已选 ' + selected.size + ' 个' : '分组管理';
  for (const row of groupRows.children) {
    const btn = row.querySelector('.grp-summary');
    if (!btn) continue;
    if (multi) {
      btn.removeAttribute('aria-expanded');
      btn.setAttribute('aria-pressed', String(selected.has(row.dataset.groupId)));
      btn.nextElementSibling.hidden = true;
    } else {
      btn.removeAttribute('aria-pressed');
      btn.setAttribute('aria-expanded', 'false');
    }
  }
  if (!multi) return;
  all.textContent = selected.size === groups.length ? '取消全选' : '全选';
  for (const [id, pin] of [['grpPin', true], ['grpUnpin', false]]) {
    const button = document.getElementById(id);
    button.hidden = !isLegadoVersion070Plus();
    button.disabled = !groups.some(g => selected.has(g.id) && !!g.pinned !== pin);
  }
  document.getElementById('grpRemove').disabled = !selected.size;
}

function setGroupSelection(active, id) {
  if (L040.groupBusy || groupRows.inert || L040.groupEditingId) return;
  showGroupCreator(false, false);
  L040.groupSelection = active ? new Set(id ? [id] : []) : null;
  syncGroupSelection();
}

function selectAllGroups() {
  if (L040.groupBusy || !L040.groupSelection) return;
  L040.groupSelection = new Set(L040.groupSelection.size === S.shelfGroups.length ? [] : S.shelfGroups.map(g => g.id));
  syncGroupSelection();
}

// Keep native vertical scrolling. Suppress only the click generated by the hold.
{
  let hold, held = false;
  function cancelHold() {
    clearTimeout(hold?.timer);
    hold = null;
  }
  groupManager.addEventListener('pointerdown', e => {
    cancelHold();
    held = false;
    const btn = e.target.closest('.grp-summary');
    if (!btn || e.button !== 0 || !e.isPrimary || L040.groupSelection || L040.groupBusy) return;
    hold = {id:e.pointerId, x:e.clientX, y:e.clientY, timer:setTimeout(() => {
      hold = null;
      if (!btn.isConnected || !groupManager.classList.contains('is-open')) return;
      held = true;
      setGroupSelection(true, btn.parentElement.dataset.groupId);
    }, 450)};
  });
  groupRows.addEventListener('pointermove', e => {
    if (hold && (hold.id !== e.pointerId || Math.hypot(e.clientX-hold.x,e.clientY-hold.y) > 9)) cancelHold();
  }, {passive:true});
  for (const event of ['pointerup','pointercancel','pointerleave']) groupRows.addEventListener(event, cancelHold);
  window.addEventListener('blur', cancelHold);
  groupRows.addEventListener('scroll', cancelHold, {passive:true});
  groupRows.addEventListener('contextmenu', e => {
    if (e.target.closest('.grp-summary')) e.preventDefault();
  });
  // The footer slides under the finger. A synthesized tap may land on a
  // different row or a toolbar action, so guard the entire sheet until release.
  groupManager.addEventListener('touchend', e => {
    if (held && e.cancelable) e.preventDefault();
  }, {passive:false});
  groupManager.addEventListener('click', e => {
    if (held && e.detail) {
      e.preventDefault();
      e.stopPropagation();
    }
    held = false;
  }, true);
}

function toggleShelfGroupPinned(group, pinned) {
  return editManagedGroups([{action:'set_group_pinned',group,pinned}]);
}

function pinSelectedGroups(pinned) {
  const edits = S.shelfGroups.filter(g => L040.groupSelection?.has(g.id) && !!g.pinned !== pinned)
    .map(g => ({action:'set_group_pinned',group:g.id,pinned}));
  return editManagedGroups(edits);
}

function deleteShelfGroup(gid) {
  if (L040.groupBusy) return;
  if (shelfGroupsLocked()) return toast('请先退出开源阅读，再删除分组', 'warn');
  const chosen = gid ? new Set([gid]) : L040.groupSelection;
  if (!chosen?.size) return;
  const groups = S.shelfGroups.filter(g => chosen.has(g.id));
  const members = new Map(groups.map(g => [g.id, []]));
  const affected = new Set();
  for (const book of S.shelf) {
    for (const id of book.groupIds || []) {
      if (!members.has(id)) continue;
      members.get(id).push(book.id);
      affected.add(book.id);
    }
  }
  if (groups.length !== chosen.size || S.shelfLoading || S.shelfSnapshotTotal > S.shelf.length ||
      groups.some(g => g.count != null && g.count !== members.get(g.id).length)) {
    return toast('分组已变化，请刷新书架后重试', 'warn');
  }
  // Freeze the exact membership shown to the user, even if the shelf refreshes
  // between confirmation and a later operation in this batch.
  const edits = groups.map(g => ({action:'delete',group:g.id,expectedName:g.name,expectedMembers:members.get(g.id)}));
  const target = groups.length === 1 ? '分组「' + groups[0].name + '」' : '这 ' + groups.length + ' 个分组';
  const summary = affected.size ? '涉及的 ' + affected.size + ' 本书将保留在书架中，其他分组不受影响。' : '不会删除书架中的书籍。';
  openConfirm('删除分组', '确定删除' + target + '吗？' + summary, '删除分组', true, () => editManagedGroups(edits));
}

async function animateGroupChanges(removed) {
  const motion = !navReducedMotion.matches && groupRows.animate && !document.hidden;
  const before = new Map();
  if (motion && removed.size) {
    const exits = [];
    for (const row of groupRows.children) {
      if (!removed.has(row.dataset.groupId)) continue;
      const height = row.offsetHeight;
      row.style.overflow = 'hidden';
      exits.push(row.animate([
        {height:height+'px', opacity:1, transform:'scale(1)'},
        {height:height+'px', opacity:0, transform:'scale(.94)', offset:.42},
        {height:'0px', opacity:0, transform:'scale(.94)'}
      ], {duration:340,easing:'ease-in-out',fill:'forwards'}).finished);
    }
    await Promise.allSettled(exits);
  } else if (motion) {
    for (const row of groupRows.children) before.set(row.dataset.groupId, row.offsetTop);
  }
  renderShelfGroupsManageList();
  if (before.size) {
    for (const row of groupRows.children) {
      const dy = before.get(row.dataset.groupId) - row.offsetTop;
      if (dy) row.animate([{transform:'translateY('+dy+'px)'},{transform:'none'}],
        {duration:300,easing:'cubic-bezier(.2,.8,.25,1)'});
    }
  }
}

async function editManagedGroups(edits) {
  if (L040.groupBusy || !edits.length || !groupManager.classList.contains('is-open')) return;
  const card = groupManager.querySelector('.modal-card');
  const title = document.getElementById('shelfGroupsModalTitle');
  const removed = new Set();
  const action = edits[0].action === 'delete' ? '删除' : edits[0].pinned ? '置顶' : '取消置顶';
  let done = 0;
  L040.groupBusy = card.inert = true;
  card.setAttribute('aria-busy','true');
  try {
    for (const edit of edits) {
      if (shelfGroupsLocked()) throw new Error('请先退出开源阅读再管理分组');
      title.textContent = action + '中…' + (edits.length > 1 ? ' ' + (done+1) + '/' + edits.length : '');
      const more = done + 1 < edits.length;
      const result = await requestShelfEdit(more ? {...edit,deferRefresh:true} : edit);
      if (!result || (!more && (!Array.isArray(result.items) || !Array.isArray(result.groups)))) {
        throw new Error('未能确认结果，请刷新书架');
      }
      if (edit.action === 'delete') {
        removed.add(edit.group);
        updateBagOrder(edit);
      }
      L040.groupSelection?.delete(edit.group);
      done++;
      if (!more) apply040ShelfPayload(result);
    }
    L040.groupSelection = null;
  } catch (e) {
    // The last request might have committed despite a lost response. Read once,
    // never replay it automatically or roll back another device's newer edit.
    if (done || e.code === 'group_changed' || !e.status || e.status >= 500) {
      const fresh = await fetch('/api/shelf', {cache:'no-store'}).then(r => r.ok && r.json()).catch(() => null);
      if (fresh?.ok && Array.isArray(fresh.items) && Array.isArray(fresh.groups)) {
        apply040ShelfPayload(fresh);
        if (L040.groupSelection) {
          const ids = new Set(fresh.groups.map(g => g.id));
          for (const id of L040.groupSelection) if (!ids.has(id)) L040.groupSelection.delete(id);
          if (!L040.groupSelection.size) L040.groupSelection = null;
        }
      } else {
        // Keep acknowledged changes if connectivity fails between steps.
        S.shelfGroups = S.shelfGroups.filter(g => !removed.has(g.id));
        for (const book of S.shelf) {
          if (book.groupIds && removed.size) book.groupIds = book.groupIds.filter(id => !removed.has(id));
        }
        for (const edit of edits.slice(0, done)) {
          const g = S.shelfGroups.find(g => g.id === edit.group);
          if (g) g.pinned = edit.pinned;
        }
        toast('未能核对操作结果，请刷新书架', 'warn');
        return;
      }
    }
    toast((done ? '已完成 ' + done + ' 个，' : '') + (e.message || '操作失败'), 'err');
  } finally {
    try {
      renderShelf();
      if (done) refreshStatus();
      await animateGroupChanges(removed);
    } finally {
      card.removeAttribute('aria-busy');
      L040.groupBusy = card.inert = false;
    }
  }
}

function openBookGroupsModal(bookIds) {
  if (document.getElementById('bookGroupsDone').disabled) return;
  if (shelfGroupsLocked()) {
    toast('开源阅读运行中，请先退出后再调整分组', 'warn');
    return;
  }
  const ids = (Array.isArray(bookIds) ? bookIds : []).filter(Boolean);
  if (!ids.length) return;
  showGroupCreator(true, false);
  L040.groupTargetIds = ids.slice();
  L040.groupChanges.clear();
  const titleEl = document.getElementById('bookGroupsModalTitle');
  const target = ids.length === 1 ? S.shelf.find(b => b.id === ids[0])?.name : '';
  titleEl.textContent = '调整分组 · ' + (target || ids.length + ' 本');
  renderBookGroupsCheckList();
  openModal('bookGroupsModal');
}

async function finishBookGroups() {
  const modal = document.getElementById('bookGroupsModal');
  const done = document.getElementById('bookGroupsDone');
  if (done.disabled) return;
  const changes = L040.groupChanges;
  const ids = L040.groupTargetIds.slice();
  let changed = false;
  if (changes.size) {
    done.disabled = true;
    done.textContent = '保存中…';
    modal.querySelector('.modal-card').inert = true;
    try {
      // The reader accepts one group per operation. Save additions first so a
      // failed destination write never removes a book from its original group.
      const edits = [...changes].sort((a,b) => Number(b[1]) - Number(a[1]));
      for (const [index, [group, present]] of edits.entries()) {
        if (edits.length > 1) done.textContent = `保存中 ${index + 1}/${edits.length}`;
        if (shelfGroupsLocked()) throw new Error('请先退出开源阅读再调整分组');
        const saved = await saveShelfEdit({action:'set_membership', group, present, ids});
        if (!saved) return;
        changed = true;
        changes.delete(group);
      }
    } catch (e) {
      toast(e.message || '调整分组失败', 'err');
      renderBookGroupsCheckList();
      return;
    } finally {
      modal.querySelector('.modal-card').inert = false;
      done.disabled = false;
      done.textContent = '完成';
      if (changed) {
        refreshStatus();
        if (changes.size || !S.shelfMultiMode) renderShelf();
      }
    }
  }
  closeModal('bookGroupsModal');
  if (S.shelfMultiMode) toggleShelfMultiMode(true);
}

function renderBookGroupsCheckList() {
  const box = document.getElementById('bookGroupsCheckList');
  const targets = new Set(L040.groupTargetIds);
  const folders = shelfHomeItems(S.shelf).filter(item => item.group);
  box.innerHTML = folders.map(folder => {
    const inCount = Array.from(folder.members.keys()).filter(id => targets.has(id)).length;
    const change = L040.groupChanges.get(folder.group.id);
    const checked = change ?? (inCount === targets.size);
    const partial = inCount > 0 && inCount < targets.size && change === undefined;
    const total = folder.group.count ?? folder.members.size;
    const projected = change === undefined ? total : total - inCount + (checked ? targets.size : 0);
    return `<label class="grp-check-row" data-group-id="${esc(folder.group.id)}">
      ${groupSummary(folder, partial ? inCount + '/' + targets.size + ' 已加入' : '', projected)}
      <input type="checkbox" ${checked ? 'checked' : ''} ${partial ? 'data-partial' : ''}
        data-in-count="${inCount}" data-total="${total}" onchange="toggleBookGroupMembership(this)">
    </label>`;
  }).join('') || '<div class="empty">暂无分组</div>';
  for (const input of box.querySelectorAll('[data-partial]')) input.indeterminate = true;
  fillGroupPreviews(box);
  syncGroupFooter();
}

async function moveBooksToGroup(gid) {
  if (!L040.groupTargetIds.length || isLegadoLocked()) return;
  try {
    await postShelfEdit({
      action: 'move_to_group',
      group: gid || '',
      ids: L040.groupTargetIds,
    });
    renderBookGroupsCheckList();
    toast(gid ? '已移动至分组' : '已移出分组', 'ok');
  } catch (e) {
    toast(e.message || '调整分组失败', 'err');
    renderBookGroupsCheckList();
  }
}

function syncGroupFooter() {
  document.getElementById('bookGroupsSecondary').textContent = L040.groupChanges.size ? '取消' : '分组管理';
}

function toggleBookGroupMembership(input) {
  const row = input.closest('.grp-check-row');
  const id = row.dataset.groupId;
  const count = Number(input.dataset.inCount);
  const target = input.checked ? L040.groupTargetIds.length : 0;
  if (count === target) L040.groupChanges.delete(id);
  else L040.groupChanges.set(id, input.checked);
  const group = S.shelfGroups.find(g => g.id === id);
  row.querySelector('small').textContent = (Number(input.dataset.total) + target - count) + ' 本' + (group?.pinned ? ' · 置顶' : '');
  syncGroupFooter();
}

async function removeBooksFromCurrentGroup(bookIds, batch = false) {
  const gid = S.shelfGroupId;
  const ids = (Array.isArray(bookIds) ? bookIds : []).filter(Boolean);
  if (!gid || !ids.length || shelfGroupsLocked()) return;
  const grp = (S.shelfGroups || []).find(g => g.id === gid);
  const before = S.shelfBeforeMulti;
  const button = document.getElementById('batchRemoveFromGroupBtn');
  if (batch) button.disabled = true;
  try {
    const saved = await saveShelfEdit({
      action: 'set_membership',
      group: gid,
      present: false,
      ids,
    });
    if (!saved) return;
    if (batch && S.shelfMultiMode && S.shelfBeforeMulti === before && S.shelfGroupId === gid) {
      toggleShelfMultiMode(true);
    } else renderShelf();
    refreshStatus();
    toast(grp?.name ? `已移出当前分组「${grp.name}」` : '已移出当前分组', 'ok');
  } catch (e) {
    toast(e.message || '移出分组失败', 'err');
  } finally {
    if (batch && S.shelfMultiMode) updateShelfBatchBar();
  }
}

function batchRemoveFromCurrentGroup() {
  const ids = (S.shelfSelectedIds || []).slice();
  if (!ids.length) return;
  removeBooksFromCurrentGroup(ids, true);
}

async function resetShelfBookCover(bookId) {
  if (!bookId || shelfGroupsLocked()) return;
  try {
    toast('正在恢复原封面…');
    const r = await fetch('/api/shelf/cover/reset', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ id: bookId }),
    });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok) throw new Error(d.error || '恢复原封面失败');
    bagThumbnails.delete(bookId);
    if (d.book) {
      const idx = S.shelf.findIndex(x => x.id === bookId);
      if (idx >= 0) S.shelf[idx] = d.book;
    } else {
      await loadBooks();
    }
    renderShelf();
    refreshStatus();
    toast(d.syncWarning || '已恢复原封面', d.syncWarning ? 'warn' : 'ok');
  } catch (e) {
    toast(e.message || '恢复原封面失败', 'err');
  }
}

async function refreshSingleBookCatalog(bookId) {
  if (!bookId || shelfGroupsLocked() || L040.catalogBusy) return;
  await runCatalogRefresh({ id: bookId });
}

async function refreshAllShelfCatalog() {
  if (isLegadoLocked() || L040.catalogBusy) return;
  const onlineCount = (S.shelf || []).filter(b => !b.isLocal).length;
  if (!onlineCount) { toast('书架暂无在线书籍', 'warn'); return; }
  await runCatalogRefresh({ allOnline: true });
}

async function runCatalogRefresh(payload) {
  L040.catalogBusy = true;
  sync040RunningUI(isLegadoLocked());
  toast(payload.id ? '正在刷新目录…' : '正在检查在线书籍更新…');
  try {
    const r = await fetch('/api/shelf/refresh-catalog', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok) {
      if (r.status === 409 && d.code === 'legado_running') refreshStatus();
      throw new Error(d.error || '刷新目录失败');
    }
    apply040ShelfPayload(d);
    renderShelf();
    refreshStatus();
    if (payload.id) {
      const one = (d.results || [])[0];
      if (one && one.status === 'failed') {
        toast(`刷新失败：${one.error || '未知错误'}`, 'warn');
      } else if (one && (one.status === 'limited' || one.limitedSource)) {
        let waitTxt = '';
        if (one.retryAfterSeconds > 0) {
          waitTxt = one.retryAfterSeconds >= 60
            ? `（约 ${Math.ceil(one.retryAfterSeconds / 60)} 分钟后可重试）`
            : `（${one.retryAfterSeconds} 秒后可重试）`;
        } else if (one.nextCheckAt) {
          waitTxt = `（限流至 ${one.nextCheckAt}）`;
        }
        toast(`书源限流，本次未刷新${waitTxt}`, 'warn');
      } else if (one && one.unreadChapters > 0) {
        toast(`发现 ${one.unreadChapters} 个未读新章`, 'ok');
      } else {
        toast('目录已刷新，暂无新章节', 'ok');
      }
    } else {
      const skipPart = d.skipped ? `，跳过 ${d.skipped} 本` : '';
      const limitPart = d.limited ? `，${d.limited} 本限流未刷新` : '';
      const msg = `已检查 ${d.checked || 0} 本：${d.updated || 0} 本有新章` + (d.failed ? `，${d.failed} 本失败` : '') + limitPart + skipPart;
      toast(msg, (d.failed || d.limited) ? 'warn' : 'ok');
    }
  } catch (e) {
    toast(e.message || '刷新目录失败', 'err');
  } finally {
    L040.catalogBusy = false;
    sync040RunningUI(isLegadoLocked());
  }
}

async function openBookSwitchModal(bookIds) {
  if (shelfGroupsLocked() || (isLegadoLocked() && bookIds?.length !== 1)) {
    toast('开源阅读运行中，请先退出后再换源', 'warn');
    return;
  }
  const ids = (Array.isArray(bookIds) ? bookIds : []).filter(id => {
    const b = S.shelf.find(x => x.id === id);
    return b && !b.isLocal;
  });
  if (!ids.length) {
    toast('仅在线书源书籍支持换源', 'warn');
    return;
  }
  L040.switchTargetIds = ids;
  L040.switchIsSingle = ids.length === 1;
  L040.switchItems = [];
  L040.switchOffset = 0;
  L040.switchHasMore = false;
  L040.switchLoading = true;
  L040.switchStep = 'sources';
  L040.switchBusy = false;
  L040.switchSelectedSourceName = '';
  L040.switchTarget = null;
  L040.switchChapters = [];
  L040.switchShowAllChapters = false;
  L040.switchDescBackup = '';

  const filterInp = document.getElementById('bookSwitchFilterInput');
  if (filterInp) {
    filterInp.value = '';
    filterInp.placeholder = '筛选书源名称…';
  }
  const titleEl = document.getElementById('bookSwitchModalTitle');
  const descEl = document.getElementById('bookSwitchModalDesc');
  if (L040.switchIsSingle) {
    const b = S.shelf.find(x => x.id === ids[0]);
    if (titleEl) titleEl.textContent = `换源 · ${b ? b.name : ''}`;
    if (descEl) descEl.textContent = '正在搜索同一本书的可用替代书源…';
  } else {
    if (titleEl) titleEl.textContent = `批量换源（${ids.length} 本在线书籍）`;
    if (descEl) descEl.textContent = '选择一个目标书源，系统将按书名和作者自动匹配并尽量接续原阅读位置。';
  }
  L040.switchDescBackup = descEl ? descEl.textContent : '';
  renderBookSwitchList();
  openModal('bookSwitchModal');

  if (L040.switchIsSingle) {
    await fetchSingleSwitchSources(0, false);
  } else {
    await fetchBatchSwitchAllSources();
  }
}

function switchCandidatesDescription(running) {
  const action = running ? '退出开源阅读后可切换' : '点击即可切换';
  return `找到 ${L040.switchItems.length} 个候选书源，${action}${L040.switchExtra || ''}。`;
}

async function fetchSingleSwitchSources(offset, append) {
  L040.switchLoading = true;
  renderBookSwitchList();
  try {
    const r = await fetch('/api/shelf/switch-sources', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ id: L040.switchTargetIds[0], sourceOffset: offset || 0 }),
    });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok) throw new Error(d.error || '搜索替代书源失败');
    const items = Array.isArray(d.items) ? d.items : [];
    if (append) {
      const seen = new Set(L040.switchItems.map(it => `${it.source || ''}\0${it.bookUrl || ''}`));
      for (const it of items) {
        const key = `${it.source || ''}\0${it.bookUrl || ''}`;
        if (!seen.has(key)) {
          seen.add(key);
          L040.switchItems.push(it);
        }
      }
    } else {
      L040.switchItems = items;
    }
    L040.switchOffset = d.nextSourceOffset || 0;
    L040.switchHasMore = !!d.hasMore;
    const st = d.stats || {};
    const descEl = document.getElementById('bookSwitchModalDesc');
    if (descEl) {
      if (L040.switchItems.length) {
        const extraParts = [];
        if (st.unfinished > 0) extraParts.push(`另有 ${st.unfinished} 源未完成`);
        if (st.webViewRequired > 0) extraParts.push(`${st.webViewRequired} 需 WebView`);
        L040.switchExtra = extraParts.length ? `（${extraParts.join(' / ')}）` : '';
        descEl.textContent = switchCandidatesDescription(isLegadoLocked());
      } else {
        const emptyParts = [];
        if (st.unfinished > 0) emptyParts.push(`还有 ${st.unfinished} 源未完成`);
        if (st.webViewRequired > 0) emptyParts.push(`${st.webViewRequired} 需 WebView`);
        const emptyExtra = emptyParts.length ? `（${emptyParts.join(' / ')}）` : '';
        descEl.textContent = L040.switchHasMore
          ? `暂未找到替代书源${emptyExtra}，可点击下方「继续搜索」。`
          : `暂未找到替代书源${emptyExtra}，请检查书源启用状态。`;
      }
      L040.switchDescBackup = descEl.textContent;
    }
  } catch (e) {
    toast(e.message || '搜索替代书源失败', 'err');
  } finally {
    L040.switchLoading = false;
    renderBookSwitchList();
  }
}

async function loadMoreSwitchSources() {
  if (shelfGroupsLocked() || !L040.switchIsSingle || !L040.switchHasMore || L040.switchLoading) return;
  await fetchSingleSwitchSources(L040.switchOffset, true);
}

async function fetchBatchSwitchAllSources() {
  L040.switchLoading = true;
  renderBookSwitchList();
  try {
    const r = await fetch('/api/search/sources', { cache: 'no-store' });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok) throw new Error(d.error || '读取书源列表失败');
    const enabled = (d.items || []).filter(it => it.enabled);
    L040.switchItems = enabled.map(it => ({
      source: it.source,
      sourceName: it.name || it.source,
    }));
  } catch (e) {
    toast(e.message || '读取书源列表失败', 'err');
  } finally {
    L040.switchLoading = false;
    renderBookSwitchList();
  }
}

function renderBookSwitchList() {
  const locked = L040.switchLocked = isLegadoLocked();
  const box = document.getElementById('bookSwitchList');
  const moreBtn = document.getElementById('bookSwitchMoreBtn');
  const backBtn = document.getElementById('bookSwitchBackBtn');
  const filterInp = document.getElementById('bookSwitchFilterInput');
  const isChapters = L040.switchStep === 'chapters';

  if (moreBtn) {
    moreBtn.style.display = (!isChapters && L040.switchIsSingle && L040.switchHasMore) ? 'inline-flex' : 'none';
    moreBtn.disabled = shelfGroupsLocked() || L040.switchLoading || L040.switchBusy;
  }
  if (backBtn) {
    backBtn.style.display = isChapters ? 'inline-flex' : 'none';
    backBtn.disabled = L040.switchBusy;
  }
  if (filterInp) {
    filterInp.placeholder = isChapters ? '搜索章节名称或序号…' : '筛选书源名称…';
  }
  if (!box) return;

  if (isChapters) {
    const allChaps = Array.isArray(L040.switchChapters) ? L040.switchChapters : [];
    const q = (filterInp?.value || '').trim().toLowerCase();
    let list = allChaps;
    let truncatedNote = '';
    let showExpandAll = false;
    if (q) {
      const matched = allChaps.filter(ch =>
        (ch.title || '').toLowerCase().includes(q) || String((ch.index ?? 0) + 1).includes(q)
      );
      if (matched.length > 150) {
        list = matched.slice(0, 150);
        truncatedNote = `仅显示前 150 条匹配章节（共 ${matched.length} 条）`;
      } else {
        list = matched;
      }
    } else if (!L040.switchShowAllChapters && allChaps.length > 120) {
      const b = S.shelf.find(x => x.id === L040.switchTargetIds[0]);
      const curIdx = (b && b.chapterIndex > 0) ? Math.min(allChaps.length - 1, b.chapterIndex - 1) : -1;
      if (curIdx >= 0) {
        const start = Math.max(0, curIdx - 40);
        const end = Math.min(allChaps.length, curIdx + 41);
        list = allChaps.slice(start, end);
        truncatedNote = `当前显示第 ${start + 1}–${end} 章（共 ${allChaps.length} 章）`;
      } else {
        list = allChaps.slice(0, 80).concat(allChaps.slice(-20));
        truncatedNote = `当前显示前 80 章与末尾 20 章（共 ${allChaps.length} 章）`;
      }
      showExpandAll = true;
    }

    if (!list.length) {
      box.innerHTML = '<div class="empty" style="padding:18px 8px">暂无匹配章节</div>';
      return;
    }
    const disAttr = (locked || L040.switchBusy) ? ' disabled' : '';
    const rowsHtml = list.map(ch => {
      const num = (ch.index ?? 0) + 1;
      return `<div class="switch-row">
        <div class="switch-row-main">
          <div class="switch-row-name">${esc(ch.title || `第 ${num} 章`)}</div>
          <div class="switch-row-meta">第 ${num} 章</div>
        </div>
        <button type="button" class="btn btn-xs" data-chap-idx="${ch.index}"${disAttr} onclick="applyManualChapterSwitch(Number(this.dataset.chapIdx))">选定</button>
      </div>`;
    }).join('');
    const footHtml = (truncatedNote || showExpandAll)
      ? `<div class="switch-row" style="justify-content:space-between;background:transparent;border-style:dashed">
          <span class="switch-row-meta">${esc(truncatedNote)}</span>
          ${showExpandAll ? `<button type="button" class="btn btn-soft btn-xs"${disAttr} onclick="expandAllSwitchChapters()">展开全部 ${allChaps.length} 章</button>` : ''}
        </div>`
      : '';
    box.innerHTML = rowsHtml + footHtml;
    return;
  }

  if (L040.switchLoading && !L040.switchItems.length) {
    box.innerHTML = '<div class="empty" style="padding:20px 8px">正在检索可用书源…</div>';
    return;
  }
  const q = (filterInp?.value || '').trim().toLowerCase();
  const filtered = L040.switchItems.filter(it => {
    if (!q) return true;
    return (it.sourceName || '').toLowerCase().includes(q)
      || (it.source || '').toLowerCase().includes(q)
      || (it.lastChapter || '').toLowerCase().includes(q);
  });
  if (!filtered.length) {
    box.innerHTML = '<div class="empty" style="padding:18px 8px">暂无匹配书源</div>';
    return;
  }
  const disAttr = (locked || L040.switchBusy) ? ' disabled' : '';
  box.innerHTML = filtered.map(it => {
    const meta = [it.lastChapter, it.wordCount].filter(Boolean).join(' · ') || it.author || it.source;
    const origIdx = L040.switchItems.indexOf(it);
    const clickAttr = locked ? '' : L040.switchIsSingle
      ? `data-idx="${origIdx}" onclick="applyBookSourceSwitchByIdx(Number(this.dataset.idx))"`
      : `data-source="${esc(it.source)}" onclick="applyBookSourceSwitch(this.dataset.source)"`;
    return `<div class="switch-row">
      <div class="switch-row-main">
        <div class="switch-row-name">${esc(it.sourceName || it.source)}</div>
        <div class="switch-row-meta">${esc(meta)}</div>
      </div>
      <button type="button" class="btn btn-xs"${disAttr} ${clickAttr}>${locked ? '仅查看' : '切换'}</button>
    </div>`;
  }).join('');
}

function expandAllSwitchChapters() {
  L040.switchShowAllChapters = true;
  renderBookSwitchList();
}

function backToSwitchSourceList() {
  if (L040.switchBusy) return;
  L040.switchStep = 'sources';
  L040.switchTarget = null;
  L040.switchChapters = [];
  L040.switchShowAllChapters = false;
  const filterInp = document.getElementById('bookSwitchFilterInput');
  if (filterInp) filterInp.value = '';
  const descEl = document.getElementById('bookSwitchModalDesc');
  if (descEl && L040.switchDescBackup) {
    descEl.textContent = L040.switchDescBackup;
  }
  renderBookSwitchList();
}

function applyBookSourceSwitchByIdx(idx) {
  const item = L040.switchItems[idx];
  if (!item) return;
  applyBookSourceSwitch(item);
}

async function applyBookSourceSwitch(sourceOrItem) {
  if (L040.switchBusy || !L040.switchTargetIds.length || isLegadoLocked()) return;
  const isObj = sourceOrItem && typeof sourceOrItem === 'object';
  const source = isObj ? (sourceOrItem.source || '') : String(sourceOrItem || '');
  const sourceName = isObj ? (sourceOrItem.sourceName || source) : source;
  const bookUrl = isObj ? (sourceOrItem.bookUrl || '') : '';
  if (!source) return;

  if (L040.switchIsSingle && L040.switchTargetIds.length === 1 && bookUrl) {
    const descEl = document.getElementById('bookSwitchModalDesc');
    if (descEl && L040.switchStep === 'sources' && !L040.switchDescBackup) {
      L040.switchDescBackup = descEl.textContent;
    }
    L040.switchBusy = true;
    L040.switchSelectedSourceName = sourceName;
    if (descEl) descEl.textContent = `正在向「${sourceName}」获取目录并对齐阅读进度…`;
    renderBookSwitchList();
    toast(`正在获取「${sourceName}」目录…`);
    try {
      const r = await fetch('/api/shelf/switch-prepare', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ id: L040.switchTargetIds[0], source, bookUrl, autoApply: true }),
      });
      if (r.status === 401) { closeModal('bookSwitchModal'); showAuthGate(); return; }
      const d = await r.json().catch(() => ({}));
      if (!r.ok || !d.ok) throw new Error(d.error || '换源失败');
      if (d.switched) {
        apply040ShelfPayload(d);
        renderShelf();
        refreshStatus();
        closeModal('bookSwitchModal');
        const msg = d.chapterTitle
          ? `已切换至「${sourceName}」 · 定位到「${d.chapterTitle}」`
          : `已切换至「${sourceName}」`;
        toast(msg, 'ok');
        return;
      }
      if (d.needsChapter) {
        L040.switchStep = 'chapters';
        L040.switchTarget = d.target || { source, bookUrl, tocUrl: (isObj ? sourceOrItem.tocUrl : '') || '' };
        L040.switchChapters = Array.isArray(d.chapters) ? d.chapters : [];
        L040.switchShowAllChapters = false;
        const filterInp = document.getElementById('bookSwitchFilterInput');
        if (filterInp) filterInp.value = '';
        const b = S.shelf.find(x => x.id === L040.switchTargetIds[0]);
        if (descEl) {
          descEl.textContent = b && b.chapterTitle
            ? `当前进度：${b.chapterTitle}；未能自动对齐，请从「${sourceName}」选择对应章节（共 ${L040.switchChapters.length} 章）。`
            : `未能自动对齐当前进度，请从「${sourceName}」选择章节（共 ${L040.switchChapters.length} 章）。`;
        }
        toast('未自动对齐章节，请在列表中手动选择', 'warn');
        return;
      }
      throw new Error('换源返回异常');
    } catch (e) {
      if (descEl && L040.switchStep === 'sources' && L040.switchDescBackup) {
        descEl.textContent = L040.switchDescBackup;
      }
      toast(e.message || '换源失败', 'err');
    } finally {
      L040.switchBusy = false;
      renderBookSwitchList();
    }
    return;
  }

  closeModal('bookSwitchModal');
  toast(`正在换源（${L040.switchTargetIds.length} 本）…`);
  try {
    const r = await fetch('/api/shelf/batch-switch', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ ids: L040.switchTargetIds, source }),
    });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok) throw new Error(d.error || '换源失败');
    apply040ShelfPayload(d);
    renderShelf();
    refreshStatus();
    const results = Array.isArray(d.results) ? d.results : [];
    const firstFailErr = results.find(x => x && x.status === 'failed' && x.error)?.error || '';
    const firstSkipErr = results.find(x => x && (x.status === 'skipped' || x.status === 'unchanged') && x.error)?.error || '';
    if (L040.switchTargetIds.length === 1 && d.failed === 1 && !d.switched) {
      toast(firstFailErr ? `换源失败：${firstFailErr}` : '换源失败', 'err');
    } else if (L040.switchTargetIds.length === 1 && d.skipped === 1 && !d.switched && !d.failed) {
      toast(firstSkipErr || '跳过 1 本');
    } else {
      const parts = [];
      if (d.switched) parts.push(`已换源 ${d.switched} 本`);
      if (d.skipped) parts.push(`跳过 ${d.skipped} 本`);
      if (d.failed) parts.push(`失败 ${d.failed} 本`);
      let msg = parts.join(' · ') || '换源完成';
      if (d.failed > 0 && firstFailErr) msg += `（${firstFailErr}）`;
      toast(msg, d.failed ? 'warn' : 'ok');
    }
  } catch (e) {
    toast(e.message || '换源失败', 'err');
  }
}

async function applyManualChapterSwitch(chapIdx) {
  if (L040.switchBusy || !L040.switchTarget || !L040.switchTargetIds.length || isLegadoLocked()) return;
  const ch = L040.switchChapters.find(c => c && c.index === chapIdx);
  if (!ch || !ch.url) return;
  L040.switchBusy = true;
  renderBookSwitchList();
  toast(`正在切换至「${ch.title}」…`);
  try {
    const r = await fetch('/api/shelf/switch-apply', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        id: L040.switchTargetIds[0],
        target: L040.switchTarget,
        chapter: ch.url,
        chapterTitle: ch.title,
        manual: true,
      }),
    });
    if (r.status === 401) { closeModal('bookSwitchModal'); showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok) throw new Error(d.error || '换源失败');
    apply040ShelfPayload(d);
    renderShelf();
    refreshStatus();
    closeModal('bookSwitchModal');
    toast(`已切换至「${L040.switchSelectedSourceName || L040.switchTarget.source}」 · ${ch.title}`, 'ok');
  } catch (e) {
    toast(e.message || '换源失败', 'err');
  } finally {
    L040.switchBusy = false;
    renderBookSwitchList();
  }
}

/* Android Shelf Exchange */
async function handleExchangeFile(files, mode = 'shelf') {
  if (!files?.length || L040.exchangeBusy) return;
  const f = files[0];
  L040.exchangeBusy = true;
  L040.exchangeMode = mode === 'history' ? 'history' : 'shelf';
  sync040RunningUI(isLegadoLocked());
  const box = document.getElementById('exchangePreviewBox');
  if (box) {
    box.style.display = 'flex';
    box.innerHTML = `<div style="font-size:12.5px;color:var(--muted)">正在上传并解析 ${esc(f.name)}…</div>`;
  }
  try {
    const fd = new FormData();
    fd.append('file', f);
    fd.append('mode', L040.exchangeMode);
    const r = await fetch('/api/exchange/preview?mode=' + encodeURIComponent(L040.exchangeMode), { method: 'POST', body: fd });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok) {
      if (r.status === 409 && d.code === 'legado_running') refreshStatus();
      throw new Error(d.error || '解析 Android 书架文件失败');
    }
    const pv = d.preview || {};
    L040.exchangeFile = d.file || f.name;
    L040.exchangeMode = d.mode || L040.exchangeMode;
    L040.exchangeToken = pv.token || '';
    renderExchangePreview(pv);
  } catch (e) {
    if (box) box.innerHTML = `<div style="font-size:12.5px;color:var(--err)">${esc(e.message || '解析失败')}</div>`;
    toast(e.message || '解析失败', 'err');
  } finally {
    L040.exchangeBusy = false;
    sync040RunningUI(isLegadoLocked());
  }
}

function countField(obj, ...keys) {
  if (!obj) return 0;
  for (const k of keys) {
    const v = obj[k];
    if (typeof v === 'number') return v;
    if (Array.isArray(v)) return v.length;
  }
  return 0;
}

function renderExchangePreview(pv) {
  const box = document.getElementById('exchangePreviewBox');
  if (!box) return;
  const isHist = L040.exchangeMode === 'history';
  const matched = countField(pv, 'matched', 'ready');
  const missing = countField(pv, 'missing', 'missingLocal');
  const groups = countField(pv, 'groups');
  const sources = countField(pv, 'sources');
  const bookmarks = countField(pv, 'bookmarks');
  const highlights = countField(pv, 'highlights', 'annotations');
  const conflicts = countField(pv, 'conflicts');
  const records = countField(pv, 'records', 'imported', 'total');

  const chips = isHist
    ? [
        records ? `<span class="chip sm ok">阅读记录 ${records} 条</span>` : '',
        matched ? `<span class="chip sm">匹配书籍 ${matched} 本</span>` : '',
      ].filter(Boolean).join('')
    : [
        `<span class="chip sm ok">可导入 ${matched} 本</span>`,
        groups ? `<span class="chip sm">分组 ${groups} 个</span>` : '',
        sources ? `<span class="chip sm">书源 ${sources} 条</span>` : '',
        bookmarks ? `<span class="chip sm">书签 ${bookmarks} 条</span>` : '',
        highlights ? `<span class="chip sm">划线笔记 ${highlights} 条</span>` : '',
        missing ? `<span class="chip sm warn">未匹配 ${missing} 本</span>` : '',
        conflicts ? `<span class="chip sm warn">书源冲突 ${conflicts}</span>` : '',
      ].filter(Boolean).join('');

  const canApply = !!L040.exchangeToken;
  box.style.display = 'flex';
  box.innerHTML = `<div class="ex-preview-meta">${isHist ? '阅读历史' : '文件'}：<strong>${esc(L040.exchangeFile)}</strong></div>
    <div class="ex-preview-chips">${chips || '<span class="chip sm">已解析完成</span>'}</div>
    <div style="display:flex;justify-content:flex-end;gap:8px;margin-top:4px">
      <button type="button" class="btn btn-soft btn-xs" onclick="clearExchangePreview()">取消</button>
      <button type="button" class="btn btn-xs" id="exchangeApplyBtn" ${canApply ? '' : 'disabled'} onclick="confirmExchangeApply()">确认导入</button>
    </div>`;
}

function clearExchangePreview() {
  L040.exchangeFile = '';
  L040.exchangeToken = '';
  L040.exchangeMode = 'shelf';
  const box = document.getElementById('exchangePreviewBox');
  if (box) { box.style.display = 'none'; box.innerHTML = ''; }
}

async function confirmExchangeApply() {
  if (!L040.exchangeFile || !L040.exchangeToken || L040.exchangeBusy || isLegadoLocked()) return;
  L040.exchangeBusy = true;
  const btn = document.getElementById('exchangeApplyBtn');
  if (btn) { btn.disabled = true; btn.textContent = '导入中…'; }
  try {
    const r = await fetch('/api/exchange/apply', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ file: L040.exchangeFile, token: L040.exchangeToken, mode: L040.exchangeMode || 'shelf' }),
    });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok) throw new Error(d.error || '导入失败');
    const wasHist = L040.exchangeMode === 'history';
    apply040ShelfPayload(d);
    clearExchangePreview();
    renderShelf();
    loadSources();
    refreshStatus();
    if (wasHist) {
      toast('Android 阅读历史已导入', 'ok');
    } else {
      const mk = d.result && d.result.marks ? d.result.marks : null;
      if (mk && (mk.imported || mk.matched || mk.pending)) {
        toast(`Android 数据已导入（标注匹配 ${mk.matched || mk.imported || 0} · 待核对 ${mk.pending || 0}）`, 'ok', 4200);
      } else {
        toast('Android 书架数据已导入', 'ok');
      }
    }
  } catch (e) {
    toast(e.message || '导入失败', 'err');
    if (btn) { btn.disabled = false; btn.textContent = '确认导入'; }
  } finally {
    L040.exchangeBusy = false;
    sync040RunningUI(isLegadoLocked());
  }
}

async function runExchangeExport(modeOrAnnOnly = false) {
  if (L040.exchangeBusy || isLegadoLocked()) return;
  const mode = modeOrAnnOnly === 'history' ? 'history' : (modeOrAnnOnly ? 'annotations' : 'shelf');
  const btnId = mode === 'history' ? 'exchangeExportHistBtn' : (mode === 'annotations' ? 'exchangeExportAnnBtn' : 'exchangeExportBtn');
  const defaultLbl = mode === 'history' ? '导出历史' : (mode === 'annotations' ? '导出笔记' : '导出书架');
  L040.exchangeBusy = true;
  const btn = document.getElementById(btnId);
  if (btn) { btn.disabled = true; btn.textContent = '导出中…'; }
  try {
    const r = await fetch('/api/exchange/export', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ annotationsOnly: mode === 'annotations', mode }),
    });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok) throw new Error(d.error || '导出失败');
    const files = Array.isArray(d.files) ? d.files : [];
    if (files.length) {
      const primary = files.find(f => f.name.endsWith('.zip')) || files[0];
      const a = document.createElement('a');
      a.href = '/api/exchange/download?file=' + encodeURIComponent(primary.name);
      a.download = primary.name;
      document.body.appendChild(a);
      a.click();
      a.remove();
      toast(`已开始下载 ${primary.name}`, 'ok');
    } else {
      toast('没有可导出的内容', 'warn');
    }
  } catch (e) {
    toast(e.message || '导出失败', 'err');
  } finally {
    L040.exchangeBusy = false;
    if (btn) { btn.textContent = defaultLbl; }
    sync040RunningUI(isLegadoLocked());
  }
}

function closeShelfBookMoreMenu() {
  const menu = document.getElementById('shelfBookMoreMenu');
  const backdrop = document.getElementById('shelfBookMoreBackdrop');
  if (menu) menu.classList.remove('is-open');
  if (backdrop) backdrop.classList.remove('is-open');
  const btn = document.getElementById('shelfMoreBtn');
  if (btn) btn.setAttribute('aria-expanded', 'false');
}

function toggleShelfBookMoreMenu(e, bookId) {
  if (e) e.stopPropagation();
  const menu = document.getElementById('shelfBookMoreMenu');
  const backdrop = document.getElementById('shelfBookMoreBackdrop');
  const anchor = e?.currentTarget || document.getElementById('shelfMoreBtn');
  if (!menu || !anchor) return;

  if (menu.classList.contains('is-open')) {
    closeShelfBookMoreMenu();
    return;
  }

  const b = (S.shelf || []).find(x => x.id === bookId);
  if (!b) return;

  if (typeof closeAllCSelects === 'function') closeAllCSelects();
  document.getElementById('serviceMenu')?.classList.remove('is-open');
  document.getElementById('deviceCtrlMenu')?.classList.remove('is-open');

  const locked = isLegadoLocked();
  const disAttr = locked ? 'disabled aria-disabled="true"' : '';
  const liveDisAttr = shelfGroupsLocked() ? disAttr : '';
  const bid = esc(b.id);
  const parts = [];
  const topActs = [];

  const is050 = typeof isLegadoVersion050Plus === 'function' && isLegadoVersion050Plus();
  const is060 = typeof isLegadoVersion060Plus === 'function' && isLegadoVersion060Plus();
  const is070 = typeof isLegadoVersion070Plus === 'function' && isLegadoVersion070Plus();
  if (b.cloudOnly && is060) {
    topActs.push(
      `<button type="button" class="popover-item" role="menuitem" ${disAttr} onclick="closeShelfBookMoreMenu();downloadCloudShelfBook('${bid}')">` +
        `<span class="popover-item-l"><svg class="ic ic-sm" viewBox="0 0 24 24"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="7 10 12 15 17 10"/><line x1="12" y1="15" x2="12" y2="3"/></svg><span>保存离线副本</span></span>` +
      `</button>`
    );
  }
  if (b.hasLocalFile) {
    topActs.push(
      `<a class="popover-item" role="menuitem" href="/api/shelf/download?id=${encodeURIComponent(b.id)}" onclick="closeShelfBookMoreMenu()">` +
        `<span class="popover-item-l"><svg class="ic ic-sm" viewBox="0 0 24 24"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="7 10 12 15 17 10"/><line x1="12" y1="15" x2="12" y2="3"/></svg><span>下载原书</span></span>` +
      `</a>`
    );
    if (is050) {
      topActs.push(
        `<button type="button" class="popover-item" role="menuitem" ${liveDisAttr} onclick="closeShelfBookMoreMenu();uploadBookToAndroidWebDav('${bid}')">` +
          `<span class="popover-item-l"><svg class="ic ic-sm" viewBox="0 0 24 24"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="17 8 12 3 7 8"/><line x1="12" y1="3" x2="12" y2="15"/></svg><span>上传到${bookUploadLibrary()}</span></span>` +
        `</button>`
      );
    }
  }
  if (!b.isLocal) {
    topActs.push(
      `<button type="button" class="popover-item" role="menuitem" ${liveDisAttr} onclick="closeShelfBookMoreMenu();refreshSingleBookCatalog('${bid}')">` +
        `<span class="popover-item-l"><svg class="ic ic-sm" viewBox="0 0 24 24"><polyline points="23 4 23 10 17 10"/><path d="M20.49 15a9 9 0 1 1-2.12-9.36L23 10"/></svg><span>刷新目录</span></span>` +
      `</button>`,
      `<button type="button" class="popover-item" role="menuitem" ${liveDisAttr} onclick="closeShelfBookMoreMenu();openBookSwitchModal(['${bid}'])">` +
        `<span class="popover-item-l"><svg class="ic ic-sm" viewBox="0 0 24 24"><polyline points="17 1 21 5 17 9"/><path d="M3 11V9a4 4 0 0 1 4-4h14"/><polyline points="7 23 3 19 7 15"/><path d="M21 13v2a4 4 0 0 1-4 4H3"/></svg><span>更换书源</span></span>` +
      `</button>`
    );
    if (is050) {
      const skipLabel = b.skipShelfRefresh ? '参与整架刷新' : '跳过整架刷新';
      topActs.push(
        `<button type="button" class="popover-item" role="menuitem" ${liveDisAttr} onclick="closeShelfBookMoreMenu();toggleBookSkipShelfRefresh('${bid}', ${!b.skipShelfRefresh})">` +
          `<span class="popover-item-l"><svg class="ic ic-sm" viewBox="0 0 24 24"><circle cx="12" cy="12" r="10"/><line x1="4.93" y1="4.93" x2="19.07" y2="19.07"/></svg><span>${skipLabel}</span></span>` +
        `</button>`,
        `<button type="button" class="popover-item" role="menuitem" ${liveDisAttr} onclick="closeShelfBookMoreMenu();exportCachedBook('${bid}', 'epub')">` +
          `<span class="popover-item-l"><svg class="ic ic-sm" viewBox="0 0 24 24"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="7 10 12 15 17 10"/><line x1="12" y1="15" x2="12" y2="3"/></svg><span>导出缓存 EPUB</span></span>` +
        `</button>`,
        `<button type="button" class="popover-item" role="menuitem" ${liveDisAttr} onclick="closeShelfBookMoreMenu();exportCachedBook('${bid}', 'txt')">` +
          `<span class="popover-item-l"><svg class="ic ic-sm" viewBox="0 0 24 24"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><polyline points="14 2 14 8 20 8"/></svg><span>导出缓存 TXT</span></span>` +
        `</button>`
      );
    }
  }
  if (topActs.length) {
    parts.push(...topActs, '<div class="popover-sep"></div>');
  }

  const finishLabel = b.finished ? '取消已读完' : '标记为已读完';
  if (is070 && typeof getShelfPageState === 'function') {
    const ordered = getShelfPageState().list.filter(item => !item.group && !!item.pinned === !!b.pinned);
    const curIdx = ordered.findIndex(x => x.id === b.id);
    if (curIdx > 0) {
      const firstId = ordered[0]?.id || '';
      const prevId = ordered[curIdx - 1]?.id || '';
      if (curIdx > 1 && firstId) {
        parts.push(
          `<button type="button" class="popover-item" role="menuitem" ${liveDisAttr} onclick="closeShelfBookMoreMenu();moveShelfBookBefore('${bid}', '${esc(firstId)}')">` +
            `<span class="popover-item-l"><svg class="ic ic-sm" viewBox="0 0 24 24"><polyline points="17 11 12 6 7 11"/><polyline points="17 18 12 13 7 18"/></svg><span>移至最前</span></span>` +
          `</button>`
        );
      }
      if (prevId) {
        parts.push(
          `<button type="button" class="popover-item" role="menuitem" ${liveDisAttr} onclick="closeShelfBookMoreMenu();moveShelfBookBefore('${bid}', '${esc(prevId)}')">` +
            `<span class="popover-item-l"><svg class="ic ic-sm" viewBox="0 0 24 24"><polyline points="18 15 12 9 6 15"/></svg><span>前移一位</span></span>` +
          `</button>`
        );
      }
    }
  }
  parts.push(
    `<button type="button" class="popover-item" role="menuitem" ${disAttr} onclick="closeShelfBookMoreMenu();toggleBookFinished('${bid}', ${!b.finished})">` +
      `<span class="popover-item-l"><svg class="ic ic-sm" viewBox="0 0 24 24"><path d="M22 11.08V12a10 10 0 1 1-5.93-9.14"/><polyline points="22 4 12 14.01 9 11.01"/></svg><span>${finishLabel}</span></span>` +
    `</button>`,
    `<button type="button" class="popover-item" role="menuitem" ${liveDisAttr} onclick="closeShelfBookMoreMenu();startBookRename()">` +
      `<span class="popover-item-l"><svg class="ic ic-sm" viewBox="0 0 24 24"><path d="M12 20h9"/><path d="M16.5 3.5a2.121 2.121 0 0 1 3 3L7 19l-4 1 1-4L16.5 3.5z"/></svg><span>编辑书籍与封面</span></span>` +
    `</button>`
  );

  const inCurrentGroup = !!(S.shelfGroupId && Array.isArray(b.groupIds) && b.groupIds.includes(S.shelfGroupId));
  parts.push(
    '<div class="popover-sep"></div>',
    ...(inCurrentGroup ? [
      `<button type="button" class="popover-item" role="menuitem" ${shelfGroupsLocked() ? disAttr : ''} onclick="closeShelfBookMoreMenu();removeBooksFromCurrentGroup(['${bid}'])">` +
        `<span class="popover-item-l"><svg class="ic ic-sm" viewBox="0 0 24 24"><path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"/><line x1="9" y1="14" x2="15" y2="14"/></svg><span>移出当前分组</span></span>` +
      `</button>`
    ] : []),
    ...(b.hasLocalFile && is060 ? [
      `<button type="button" class="popover-item danger" role="menuitem" ${disAttr} onclick="closeShelfBookMoreMenu();confirmDeleteLocalBookCopy('${bid}')">` +
        `<span class="popover-item-l"><svg class="ic ic-sm" viewBox="0 0 24 24"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><line x1="9" y1="15" x2="15" y2="15"/></svg><span>仅删本地副本（留进度笔记）</span></span>` +
      `</button>`
    ] : []),
    `<button type="button" class="popover-item danger" role="menuitem" ${disAttr} onclick="closeShelfBookMoreMenu();confirmDeleteShelfBook()">` +
      `<span class="popover-item-l"><svg class="ic ic-sm" viewBox="0 0 24 24"><polyline points="3 6 5 6 21 6"/><path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/></svg><span>从书架移除</span></span>` +
    `</button>`
  );

  if (locked) {
    parts.push(
      '<div class="popover-note">' +
        '<svg class="ic ic-xs" viewBox="0 0 24 24"><rect x="3" y="11" width="18" height="11" rx="2"/><path d="M7 11V7a5 5 0 0 1 10 0v4"/></svg>' +
        '<span>开源阅读运行中，书籍编辑与删除已锁定</span>' +
      '</div>'
    );
  }

  menu.innerHTML = parts.join('');
  menu.scrollTop = 0;

  const rect = anchor.getBoundingClientRect();
  const menuW = Math.min(232, window.innerWidth - 24);
  const left = Math.max(12, Math.min(window.innerWidth - menuW - 12, rect.right - menuW));
  menu.style.left = left + 'px';
  menu.style.right = 'auto';
  menu.style.width = menuW + 'px';
  menu.style.maxHeight = Math.min(Math.floor(window.innerHeight * 0.68), 420) + 'px';

  const menuH = Math.max(menu.offsetHeight || 0, 140);
  // The action row can be near the bottom edge, especially in landscape.
  const above = rect.top > window.innerHeight - rect.bottom;
  const preferred = above ? rect.top - menuH - 6 : rect.bottom + 6;
  menu.style.top = Math.max(10, Math.min(preferred, window.innerHeight - menuH - 10)) + 'px';
  menu.style.bottom = 'auto';
  menu.style.transformOrigin = above ? 'bottom right' : 'top right';

  menu.classList.add('is-open');
  if (backdrop) backdrop.classList.add('is-open');
  anchor.setAttribute('aria-expanded', 'true');
}

if (!window._shelfMoreMenuListenersBound) {
  window._shelfMoreMenuListenersBound = true;
  document.addEventListener('keydown', (e) => {
    if (e.key === 'Escape') closeShelfBookMoreMenu();
  });
  window.addEventListener('resize', () => {
    closeShelfBookMoreMenu();
  });
}

async function moveShelfBookBefore(bookId, beforeId) {
  if (!bookId || !beforeId || bookId === beforeId || shelfGroupsLocked()) return;
  try {
    const payload = { action: 'move_before', id: bookId, before: beforeId };
    if (isLegadoLocked()) {
      payload.group = S.shelfGroupId || '';
      payload.expectedOrder = [bookId, beforeId].map(id => {
        const book = S.shelf.find(x => x.id === id);
        if (!book) throw new Error('书架已变化，请刷新后重新排序');
        const {pinned, manualRank, lastOpened, groupIds} = book;
        return {id, pinned, manualRank, lastOpened, groupIds};
      });
    }
    await postShelfEdit(payload);
    toast('已调整书籍排序', 'ok');
  } catch (e) {
    toast(e.message || '调整排序失败', 'err');
  }
}

async function toggleBookSkipShelfRefresh(bookId, skip) {
  if (!bookId || shelfGroupsLocked()) return;
  try {
    const r = await fetch('/api/shelf/refresh-skip', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ id: bookId, skip: !!skip }),
    });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok) {
      if (r.status === 409 && d.code === 'legado_running') refreshStatus();
      throw new Error(d.error || '设置失败');
    }
    apply040ShelfPayload(d);
    renderShelf();
    toast(skip ? '已设为跳过整架刷新' : '已恢复参与整架刷新', 'ok');
  } catch (e) {
    toast(e.message || '设置失败', 'err');
  }
}

async function exportCachedBook(bookId, format) {
  if (!bookId || shelfGroupsLocked()) return;
  if (L040.exportBusy) return toast('正在导出，请稍候');
  L040.exportBusy = true;
  toast(`正在导出 ${String(format).toUpperCase()}…`);
  try {
    const r = await fetch('/api/shelf/export-cached', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ id: bookId, format }),
    });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok) {
      if (r.status === 409 && d.code === 'legado_running') refreshStatus();
      throw new Error(d.error || '导出失败');
    }
    if (d.fileName) {
      const {exported, total} = d.result || {};
      if (exported > 0 && exported < total) toast(`已导出缓存的 ${exported} / ${total} 章`, 'warn');
      else toast(`已导出 ${d.fileName}`, 'ok');
      const a = document.createElement('a');
      a.href = '/api/shelf/export-cached/download?file=' + encodeURIComponent(d.fileName) + (d.native ? '&native=1' : '');
      a.download = d.fileName;
      document.body.appendChild(a);
      a.click();
      a.remove();
    } else {
      toast('导出完成', 'ok');
    }
  } catch (e) {
    toast(e.message || '导出失败', 'err');
  } finally {
    L040.exportBusy = false;
  }
}

function bookUploadLibrary() {
  return (S.syncCfg?.lanSyncEnabled ?? S.status?.lanSyncEnabled) ? 'Kindle 本机书库' : 'WebDAV 同步书库';
}

async function uploadBookToAndroidWebDav(bookId) {
  if (!bookId || shelfGroupsLocked()) return;
  if (L040.bookUploadBusy) return toast('正在上传书籍，请稍候');
  L040.bookUploadBusy = true;
  const library = bookUploadLibrary();
  toast(`正在上传到${library}…`);
  try {
    const r = await fetch('/api/android-books/upload', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ id: bookId }),
    });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (r.status === 409 && d.code === 'legado_running') refreshStatus();
    const target = d.target || library;
    const status = d.result?.status;
    // Older servers return HTTP 200 even for conflicts and missing originals.
    if (status === 'name_conflict') {
      toast(`${target} 已有同名文件，内容不同，未覆盖`, 'warn', 5000);
      return;
    }
    if (status === 'original_missing') throw new Error('找不到本地原书，请检查书籍文件');
    if (status === 'changed') throw new Error('书籍信息已变化，请刷新书架后重试');
    if (r.ok && d.ok === true && d.result?.ok !== false) {
      if (status === 'uploaded') return toast(`已上传到 ${target}`, 'ok', 3600);
      if (status === 'already_uploaded') return toast(`${target} 已有相同文件，无需重复上传`, '', 4200);
    }
    throw new Error(d.error || `未能确认上传结果，请检查 ${target}`);
  } catch (e) {
    toast(e.message || '上传失败', 'err');
  } finally {
    L040.bookUploadBusy = false;
  }
}

function openAndroidBooksModal() {
  openModal('androidBooksModal');
  loadAndroidBooks('');
}

function androidBooksGoUp() {
  const cur = String(L040.androidBooksFolder || '').replace(/\/+$/, '');
  if (!cur) return;
  const idx = cur.lastIndexOf('/');
  loadAndroidBooks(idx > 0 ? cur.slice(0, idx) : '');
}

async function loadAndroidBooks(folder = '') {
  if (L040.androidBooksBusy) return;
  L040.androidBooksBusy = true;
  L040.androidBooksFolder = folder || '';
  const pathBar = document.getElementById('androidBooksPathBar');
  const upBtn = document.getElementById('androidBooksUpBtn');
  const listEl = document.getElementById('androidBooksList');
  if (pathBar) pathBar.textContent = '/' + (L040.androidBooksFolder || '');
  if (upBtn) upBtn.style.display = L040.androidBooksFolder ? 'inline-flex' : 'none';
  if (listEl) listEl.innerHTML = '<div class="empty">正在读取手机 WebDAV 书库…</div>';

  try {
    const q = new URLSearchParams({ folder: L040.androidBooksFolder, offset: '0' });
    const r = await fetch('/api/android-books?' + q.toString(), { cache: 'no-store' });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok) throw new Error(d.error || '读取失败');
    const res = d.result || {};
    const entries = Array.isArray(res.entries) ? res.entries : (Array.isArray(res.items) ? res.items : []);
    if (!entries.length) {
      if (listEl) listEl.innerHTML = '<div class="empty">当前目录没有书籍文件</div>';
      return;
    }
    if (listEl) {
      listEl.innerHTML = entries.map(it => {
        const isDir = !!(it.isDir || it.dir || it.type === 'dir');
        const name = it.name || it.fileName || (it.path ? it.path.split('/').pop() : '-');
        const targetPath = it.path || (L040.androidBooksFolder ? `${L040.androidBooksFolder}/${name}` : name);
        if (isDir) {
          return `<div class="sync-box" style="display:flex;align-items:center;justify-content:space-between;gap:8px;padding:8px 10px">
            <span style="font-size:13px;font-weight:500">📁 ${esc(name)}</span>
            <button type="button" class="btn btn-soft btn-xs" onclick="loadAndroidBooks('${esc(targetPath)}')">打开</button>
          </div>`;
        }
        const sz = it.size ? ` (${fmtBytes(it.size)})` : '';
        return `<div class="sync-box" style="display:flex;align-items:center;justify-content:space-between;gap:8px;padding:8px 10px">
          <span style="font-size:13px;word-break:break-all">${esc(name)}${sz}</span>
          <button type="button" class="btn btn-xs" ${isLegadoLocked() ? 'disabled' : ''} onclick="importAndroidBook('${esc(targetPath)}', this)">下载入架</button>
        </div>`;
      }).join('');
    }
  } catch (e) {
    if (listEl) listEl.innerHTML = `<div class="empty">${esc(e.message || '读取手机书库失败')}</div>`;
  } finally {
    L040.androidBooksBusy = false;
  }
}

async function importAndroidBook(path, btn) {
  if (!path || isLegadoLocked()) return;
  if (btn) { btn.disabled = true; btn.textContent = '下载中…'; }
  try {
    const r = await fetch('/api/android-books/import', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ path }),
    });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok) {
      if (r.status === 409 && d.code === 'legado_running') refreshStatus();
      throw new Error(d.error || '导入失败');
    }
    apply040ShelfPayload(d);
    renderShelf();
    refreshStatus();
    if (btn) btn.textContent = '已入架';
    toast('已从云端书库导入书架', 'ok');
  } catch (e) {
    toast(e.message || '导入失败', 'err');
    if (btn) { btn.disabled = false; btn.textContent = '下载入架'; }
  }
}

async function downloadCloudShelfBook(bookId) {
  if (!bookId || isLegadoLocked()) return;
  toast('正在从云端下载离线副本…');
  try {
    const r = await fetch('/api/shelf/cloud-download', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ id: bookId }),
    });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok) {
      if (r.status === 409 && d.code === 'legado_running') refreshStatus();
      throw new Error(d.error || '下载失败');
    }
    apply040ShelfPayload(d);
    renderShelf();
    refreshStatus();
    toast('已保存离线副本到本地', 'ok');
  } catch (e) {
    toast(e.message || '下载失败', 'err');
  }
}

function confirmDeleteLocalBookCopy(bookId) {
  if (!bookId || isLegadoLocked()) return;
  const b = (S.shelf || []).find(x => x.id === bookId);
  if (!b) return;
  openConfirm('删除本地副本', `仅删除「${b.name || '此书'}」的本机副本并移出本机书架，不影响其他已同步设备，保留阅读进度和笔记。`, '删除副本', true, async () => {
    try {
      const r = await fetch('/api/shelf?id=' + encodeURIComponent(bookId) + '&deleteLocal=1', { method: 'DELETE' });
      const d = await r.json();
      if (!r.ok || !d.ok) throw new Error(d.error || '删除失败');
      closeShelfMezzanine();
      S.shelf = S.shelf.filter(x => x.id !== bookId);
      toast('已删除本地副本并保留进度与笔记', 'ok');
      loadBooks();
      refreshStatus();
    } catch (e) {
      toast(e.message || '删除失败', 'err');
    }
  });
}

async function downloadAllCloudBooks() {
  if (isLegadoLocked() || L040.androidBooksBusy) return;
  const btn = document.getElementById('androidBooksDownloadAllBtn');
  if (btn) { btn.disabled = true; btn.textContent = '下载中…'; }
  try {
    const r = await fetch('/api/android-books/download-all', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ folder: L040.androidBooksFolder || '' }),
    });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok) {
      if (r.status === 409 && d.code === 'legado_running') refreshStatus();
      throw new Error(d.error || '批量下载失败');
    }
    apply040ShelfPayload(d);
    renderShelf();
    refreshStatus();
    const res = d.result || {};
    const dl = Number(res.downloaded || 0);
    const ex = Number(res.alreadyLocal || 0);
    toast(dl || ex ? `云端目录下载完成（新下载 ${dl} 本 · 本机已有 ${ex} 本）` : '当前目录已全部下载', 'ok');
  } catch (e) {
    toast(e.message || '批量下载失败', 'err');
  } finally {
    if (btn) { btn.disabled = false; btn.textContent = '全部下载'; }
  }
}
