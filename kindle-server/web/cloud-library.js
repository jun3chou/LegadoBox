// The sync endpoint owns the source and revision. Only read it on explicit use.
(() => {
  const el = id => document.getElementById(id);
  const modal = el('cloudLibrary'), confirm = el('cloudConfirm'), list = el('cloudList');
  const query = el('cloudQuery'), order = el('cloudOrder'), detach = el('cloudDetach');
  const action = name => document.querySelector(`[data-cloud="${name}"]`);
  const endpoint = '/api/sync/cloud-library';
  const sources = { lan: '局域网共享书库', dav: '外部 WebDAV', none: '未配置' };
  let library, request, pending, previous, deleting = false, selecting = false;
  let sort = 'recent', filtered = [], shown = 0;
  const selected = new Set();
  const bytes = books => fmtBytes(books.reduce((n, b) => n + b.size, 0));
  const focus = node => node?.focus({ preventScroll: true });
  const cover = b => `<span class="cloud-cover">${shelfCoverArt(b)}</span>`;
  const source = () => library.mode === 'lan'
    ? (library.books.length ? `${sources.lan} · 共 ${bytes(library.books)}` : `${sources.lan} · ${library.host || '已配对设备'}`)
    : sources[library.mode] + ' · ' + library.host;
  const chosen = () => library.books.filter(b => selected.has(b.id));
  const message = text => {
    el('cloudFeedback').textContent = text;
    el('cloudFeedback').hidden = !text;
  };

  // A view owns its requests. Reuse loaded covers across sorting and selection.
  let covers;
  function watchCovers(data) {
    if (!data.coverSource || !window.IntersectionObserver) return;
    const base = endpoint + '/cover?source=' + encodeURIComponent(data.coverSource);
    const controller = new AbortController(), { signal } = controller;
    const visible = new Map(), books = new WeakMap(), cache = new Map();
    let index, active = 0;
    async function metadata(suffix) {
      const r = await fetch(base + suffix, { signal });
      return r.ok ? r.json() : null;
    }
    async function image(url) {
      const img = new Image();
      img.alt = '';
      img.decoding = 'async';
      img.src = url;
      const cancel = () => img.removeAttribute('src');
      signal.addEventListener('abort', cancel, { once: true });
      try {
        await img.decode();
        const canvas = document.createElement('canvas');
        return drawShelfThumbnail(img, canvas, 120) ? canvas : null;
      } catch { return null; }
      finally { signal.removeEventListener('abort', cancel); }
    }
    async function resolve(book, node) {
      const key = book.coverKey;
      if (book.verifyFile && await metadata('&book=' + key) !== book.file) return null;
      if (!visible.has(node)) return;
      if (book.coverFile) {
        const local = await image('/api/shelf/cover?file=' + encodeURIComponent(book.coverFile));
        if (local) return local;
      }
      if (!visible.has(node)) return;
      if (!index) index = metadata('');
      const hash = (await index)?.[key];
      if (!hash || !/^[a-f0-9]{64}$/.test(hash)) return null;
      if (visible.has(node)) return image(base + '&image=' + hash);
    }
    function drain() {
      for (const [node, book] of visible) {
        if (active >= 2) break;
        if (node.firstElementChild?.tagName === 'CANVAS' || book.loadingCover) continue;
        if (cache.has(book)) {
          const img = cache.get(book);
          if (img) node.prepend(img);
          continue;
        }
        book.loadingCover = true;
        active++;
        resolve(book, node).catch(() => null).then(img => {
          active--;
          book.loadingCover = false;
          if (signal.aborted) return;
          if (img !== undefined) {
            if (cache.size >= 32) cache.delete(cache.keys().next().value);
            cache.set(book, img);
          }
          drain();
        });
      }
    }
    const observer = new IntersectionObserver(entries => {
      for (const { target, isIntersecting } of entries) {
        if (isIntersecting && list.contains(target)) visible.set(target, books.get(target));
        else {
          visible.delete(target);
          target.querySelector('canvas')?.remove();
        }
      }
      drain();
    });
    function reset() { observer.disconnect(); visible.clear(); }
    return {
      watch(row, book) {
        if (!book.coverKey) return;
        const node = row.querySelector('.cloud-cover');
        books.set(node, book);
        observer.observe(node);
      },
      preview(node, book) {
        const image = cache.get(book);
        if (!image) return;
        const canvas = document.createElement('canvas');
        if (drawShelfThumbnail(image, canvas, 120)) node.prepend(canvas);
      },
      reset,
      stop() { reset(); controller.abort(); cache.clear(); }
    };
  }

  function sortMenu(open) {
    action('sort').setAttribute('aria-expanded', String(open));
    order.classList.toggle('is-open', open);
    modal.classList.toggle('sorting', open);
    order.toggleAttribute('inert', !open);
    if (open) focus(order.querySelector('[aria-pressed="true"]'));
  }

  function closePrompt() {
    pending = null;
    modal.removeAttribute('inert');
    closeModal(confirm.id);
    focus(previous?.isConnected ? previous : action('back'));
  }

  function dismiss() {
    if (pending) return closePrompt();
    if (deleting) return;
    if (order.classList.contains('is-open')) {
      sortMenu(false);
      focus(action('sort'));
      return;
    }
    request?.abort();
    request = null;
    covers?.stop();
    covers = null;
    closeModal(modal.id);
    focus(el('cloudLibraryRow'));
  }

  function empty(text, label, task) {
    list.innerHTML = `<div class="cloud-empty"><svg class="ic" viewBox="0 0 24 24" aria-hidden="true"><path d="M6 19a5 5 0 0 1-.9-9.9 7 7 0 0 1 13.3 1.3A4.4 4.4 0 0 1 18 19Z"/></svg>
      <span>${esc(text)}</span>${label ? `<button type="button" class="btn btn-soft" data-cloud="${task}">${label}</button>` : ''}</div>`;
  }

  function updateBatch() {
    const books = chosen();
    const checkable = filtered.filter(b => !b.readOnly);
    action('all').disabled = !checkable.length;
    action('all').textContent = checkable.length && checkable.every(b => selected.has(b.id))
      ? '取消全选' : query.value.trim() ? '全选结果' : '全选';
    el('cloudPicked').textContent = library.mode === 'lan'
      ? `已选 ${books.length} 本 · 本机 ${bytes(books.filter(b => b.local))}`
      : `已选 ${books.length} 本 · ${bytes(books)}`;
    action('remove').disabled = !books.length;
  }

  function appendBooks() {
    const batch = filtered.slice(shown, shown + 60);
    shown += batch.length;
    list.insertAdjacentHTML('beforeend', batch.map(b => {
      const picking = selecting && !b.readOnly;
      const ext = b.file.split('.').pop().toUpperCase();
      const meta = [b.author, ext].filter(Boolean).join(' · ');
      const place = library.mode === 'lan' ? (b.local ? '<em>本机已存</em>' : '<em>仅对端</em>') : '';
      const more = '<svg class="ic" viewBox="0 0 24 24" aria-hidden="true"><path stroke-width="3.5" d="M5 12h.1M12 12h.1M19 12h.1"/></svg>';
      return `<button type="button" class="cloud-book" data-id="${b.id}" ${b.readOnly ? 'disabled' : ''}
        aria-label="${picking ? '选择' : '管理'}《${esc(b.name)}》 · ${esc(b.file)}" ${picking ? `aria-pressed="${selected.has(b.id)}"` : ''}>
        ${picking ? '<span class="cloud-check"></span>' : ''}${cover(b)}
        <span class="cloud-info"><strong>${esc(b.name)}</strong>
          <span><span>${esc(meta)}</span>${place}${b.removed ? '<em>已移出书架</em>' : ''}</span></span>
        <span class="cloud-size">${fmtBytes(b.size)}</span>
        ${b.readOnly ? '<small>只读</small>' : picking ? '' : more}</button>`;
    }).join(''));
    if (covers) batch.forEach((book, i) => covers.watch(list.children[shown - batch.length + i], book));
  }

  function renderList(reset = true) {
    const term = query.value.trim().toLowerCase();
    action('clear').hidden = !term;
    filtered = library.books.filter(b => !term || [b.file, b.name, b.author].join(' ').toLowerCase().includes(term));
    filtered.sort((a, b) => sort === 'name' ? a.name.localeCompare(b.name, 'zh-CN')
      : sort === 'size' ? b.size - a.size : b.modified - a.modified);
    action('select').textContent = selecting ? '取消' : '选择';
    el('cloudBatch').hidden = !selecting;
    if (selecting) updateBatch();
    const keep = reset ? 0 : list.scrollTop;
    const count = reset ? 0 : Math.min(shown, filtered.length);
    shown = 0;
    covers?.reset();
    list.textContent = '';
    if (!filtered.length) {
      if (term) empty('没有找到相关书籍', '清空搜索', 'clear');
      else empty('暂无云端原书');
    } else {
      do { appendBooks(); } while (shown < count);
    }
    list.scrollTop = keep;
  }

  function render() {
    selecting = false;
    selected.clear();
    const configured = library.mode !== 'none';
    const books = library.books;
    el('cloudLibrarySource').textContent = sources[library.mode];
    modal.classList.toggle('is-cloud-unconfigured', !configured);
    el('cloudHero').hidden = !configured;
    el('cloudTools').hidden = !books.length;
    action('select').hidden = !books.some(b => !b.readOnly);
    el('cloudBatch').hidden = true;
    if (!configured) return empty('开启局域网同步，或配置外部 WebDAV 后再管理书库。', '前往数据同步', 'back');
    el('cloudHero').classList.toggle('external', library.mode === 'dav');
    el('cloudOrigin').textContent = source();
    if (library.mode === 'lan') {
      const [ln, lunit] = bytes(books.filter(b => b.local)).split(' ');
      el('cloudTotals').innerHTML = `<b>${books.length}</b> 本 <i></i> 本机 <b>${ln}</b> ${lunit}`;
    } else {
      const [n, unit] = bytes(books).split(' ');
      el('cloudTotals').innerHTML = `<b>${books.length}</b> 本 <i></i> <b>${n}</b> ${unit}`;
    }
    if (!books.length) query.value = '';
    renderList();
  }

  async function readResponse(response) {
    if (response.status === 401) { showAuthGate(); throw new Error('请先解锁设备'); }
    const data = await response.json();
    if (!response.ok || !data.ok) throw new Error(data.error || '无法读取书库');
    return data;
  }

  async function load(keepUnconfigured = false) {
    covers?.stop();
    covers = null;
    request?.abort();
    const current = request = new AbortController();
    library = null;
    filtered = [];
    shown = 0;
    selected.clear();
    sortMenu(false);
    message('');
    query.value = '';
    for (const id of ['cloudHero', 'cloudTools', 'cloudBatch']) el(id).hidden = true;
    action('select').hidden = true;
    if (!keepUnconfigured) {
      modal.classList.remove('is-cloud-unconfigured');
      empty('正在读取书库…');
    }
    try {
      const data = await readResponse(await fetch(endpoint, { cache: 'no-store', signal: current.signal }));
      if (current !== request) return;
      library = data.library;
      covers = watchCovers(library);
      render();
      if (library.books.some(b => b.readOnly)) message('部分文件缺少版本信息，仅可查看。');
    } catch (e) {
      if (current === request) empty(e.message || '读取失败', '重新加载', 'refresh');
    } finally {
      if (current === request) request = null;
    }
  }

  function promptDelete(books) {
    if (!books.length) return;
    previous = document.activeElement;
    pending = books;
    const n = books.length, linked = books.filter(b => b.onShelf).length;
    el('cloudPrompt').textContent = n === 1 ? '删除云端原书？' : `删除 ${n} 本云端原书？`;
    el('cloudFiles').innerHTML = books.slice(0, 12).map(b =>
      `<div>${cover(b)}<span>${esc(b.file)}</span></div>`
    ).join('') + (n > 12 ? `<div>另有 ${n - 12} 本</div>` : '');
    el('cloudFiles').querySelectorAll('.cloud-cover').forEach((node, i) => covers?.preview(node, books[i]));
    let impact;
    if (library.mode === 'lan') {
      const remoteN = books.filter(b => !b.local).length;
      if (remoteN === n) impact = '这些原书仅存于其他设备，不占本机空间。确认后将从所有已配对设备的局域网书库同步删除，保留各设备已下载的本地副本。';
      else if (remoteN > 0) impact = `将从所有已配对设备的局域网书库同步删除（含 ${remoteN} 本仅存于对端），保留各设备已下载的本地副本。`;
      else impact = '将从所有已配对设备的局域网书库同步删除原书，保留各设备已下载的本地副本。';
    } else {
      impact = '各设备将无法再从此书库下载。';
    }
    el('cloudImpact').textContent = impact;
    detach.hidden = !linked;
    detach.setAttribute('aria-checked', 'false');
    detach.lastElementChild.textContent = linked === n ? '同时从各设备书架移出' : `同时从各设备书架移出 ${linked} 本`;
    modal.setAttribute('inert', '');
    openModal(confirm.id);
    confirm.querySelector('.cloud-confirm-body').scrollTop = 0;
    el('cloudFiles').scrollTop = 0;
    focus(action('cancel'));
  }

  async function commit() {
    if (!pending || deleting) return;
    const ids = pending.map(b => b.id);
    const remove = !detach.hidden && detach.getAttribute('aria-checked') === 'true';
    deleting = true;
    closePrompt();
    message('正在删除云端原书…');
    modal.setAttribute('aria-busy', 'true');
    query.disabled = true;
    try {
      const data = await readResponse(await fetch(endpoint, {
        method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ ids, remove })
      }));
      const done = new Set(data.deleted);
      library.books = library.books.filter(b => !done.has(b.id));
      if (remove) shelfData.until = 0;
      render();
      const shelf = !remove ? '，书架不变' : data.warning ? '' : '，其他设备将在书架同步后更新';
      const summary = `已删除 ${done.size} 本云端原书${shelf}`;
      message(data.warning ? summary + '。' + data.warning : '');
      if (!data.warning) toast(summary, 'ok');
    } catch (e) {
      message((e.message || '删除结果未确认') + '。请刷新书库核对。');
    } finally {
      deleting = false;
      query.disabled = false;
      modal.removeAttribute('aria-busy');
      focus(action('back'));
    }
  }

  function click(e) {
    if (deleting || !_openModals.has(e.currentTarget.id)) return;
    if (e.target === confirm || e.target === modal) return dismiss();
    if (!e.target.closest('#cloudOrder,[data-cloud="sort"]')) sortMenu(false);
    const button = e.target.closest('button');
    if (!button || button.disabled) return;
    const { cloud, id, sort: next } = button.dataset;
    if (id) {
      const b = filtered.find(item => item.id === id);
      if (!b || b.readOnly) return;
      if (!selecting) return promptDelete([b]);
      if (selected.has(id)) selected.delete(id); else selected.add(id);
      button.setAttribute('aria-pressed', String(selected.has(id)));
      return updateBatch();
    }
    if (next) {
      sort = next;
      order.querySelectorAll('button').forEach(b => b.setAttribute('aria-pressed', String(b === button)));
      action('sort').querySelector('span').textContent = button.textContent;
      sortMenu(false);
      focus(action('sort'));
      return renderList();
    }
    switch (cloud) {
      case 'back': case 'cancel': dismiss(); break;
      case 'refresh': load(); break;
      case 'clear': query.value = ''; renderList(); focus(query); break;
      case 'sort': sortMenu(!order.classList.contains('is-open')); break;
      case 'select': selecting = !selecting; selected.clear(); renderList(false); break;
      case 'all': {
        const ids = filtered.filter(b => !b.readOnly).map(b => b.id);
        const clear = ids.every(id => selected.has(id));
        ids.forEach(id => clear ? selected.delete(id) : selected.add(id));
        list.querySelectorAll('[aria-pressed]').forEach(b => b.setAttribute('aria-pressed', String(selected.has(b.dataset.id))));
        updateBatch();
        break;
      }
      case 'remove': promptDelete(chosen()); break;
      case 'detach': detach.setAttribute('aria-checked', String(detach.getAttribute('aria-checked') !== 'true')); break;
      case 'commit': commit(); break;
    }
  }

  el('cloudLibraryRow').addEventListener('click', () => {
    const preUnconfigured = el('cloudLibrarySource')?.textContent?.trim() === '未配置';
    modal.classList.toggle('is-cloud-unconfigured', preUnconfigured);
    if (preUnconfigured) {
      for (const id of ['cloudHero', 'cloudTools', 'cloudBatch']) el(id).hidden = true;
      action('select').hidden = true;
      empty('开启局域网同步，或配置外部 WebDAV 后再管理书库。', '前往数据同步', 'back');
    }
    openModal(modal.id);
    focus(action('back'));
    load(preUnconfigured);
  });
  modal.addEventListener('click', click);
  confirm.addEventListener('click', click);
  query.addEventListener('input', () => { if (library) renderList(); });
  list.addEventListener('scroll', () => {
    if (library && shown < filtered.length && list.scrollHeight - list.scrollTop - list.clientHeight < 240) appendBooks();
  }, { passive: true });
  window.addEventListener('keydown', e => {
    const layer = pending ? confirm : modal;
    if (!S.authenticated || !_openModals.has(layer.id) || e.isComposing) return;
    if (e.key === 'Escape') {
      e.stopPropagation();
      e.preventDefault();
      if (!e.repeat) dismiss();
    } else if (e.key === 'Tab') {
      const buttons = Array.from(layer.querySelectorAll('button:enabled,input:enabled'))
        .filter(b => b.getClientRects().length && !b.closest('[inert]'));
      const first = buttons[0], last = buttons[buttons.length - 1];
      const cur = document.activeElement;
      if (!layer.contains(cur) || cur === (e.shiftKey ? first : last)) {
        e.preventDefault();
        focus(e.shiftKey ? last : first);
      }
    }
  }, true);
})();
