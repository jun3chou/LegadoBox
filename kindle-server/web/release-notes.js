// Read-only release history. Neither opening nor switching versions runs an update check.
(() => {
  const byId = id => document.getElementById(id);
  const modal = byId('releaseModal');
  const body = byId('releaseBody');
  const text = byId('releaseText');
  const menu = byId('releaseMenu');
  const list = byId('releaseList');
  const select = byId('releaseSelect');
  const retry = byId('releaseRetry');
  const top = byId('releaseTop');
  const versionOf = value => String(value || '').trim().replace(/^v/i, '');
  function versionLabel(version) {
    const build = splitTestVersion(version);
    return build ? 'v' + build[1] + ' · ' + build[3] : 'v' + version;
  }
  const menuOpen = () => select.getAttribute('aria-expanded') === 'true';
  let session = null;

  function updateProgress() {
    const range = body.scrollHeight - body.clientHeight;
    const fraction = range > 1 ? Math.min(1, Math.max(0, body.scrollTop / range)) : 0;
    byId('releaseProgress').style.transform = 'scaleX(' + fraction + ')';
  }

  function layout() {
    top.hidden = true;
    top.hidden = body.scrollHeight <= body.clientHeight + 1;
    updateProgress();
  }

  function showMenu(visible) {
    if (visible) session.positions.set(session.selected, body.scrollTop);
    menu.setAttribute('aria-hidden', String(!visible));
    menu.inert = !visible;
    body.inert = visible;
    select.setAttribute('aria-expanded', String(visible));
    if (visible) {
      const active = list.querySelector('[aria-current="true"]');
      active?.focus({ preventScroll: true });
      // Preserve the list position when reopening it to pick a nearby version.
      if (active) {
        const y = active.offsetTop - list.offsetTop;
        if (y < list.scrollTop || y + active.offsetHeight > list.scrollTop + list.clientHeight) {
          list.scrollTop = y - (list.clientHeight - active.offsetHeight) / 2;
        }
      }
    } else {
      if (session) body.scrollTop = session.positions.get(session.selected) || 0;
      select.focus({ preventScroll: true });
    }
  }

  // Keep publisher headings and bullets. Box releases usually have bold leads
  // instead of headings, so give long sections the same visual hierarchy.
  function renderNotes(raw) {
    let markdown = raw.replace(/^#\s+[^\r\n]*更新(?:说明|日志|内容)[ \t]*(?:\r?\n|$)/, '');
    if (!/^#{1,6}\s/m.test(markdown)) {
      markdown = markdown.replace(/^[-*+] +\*\*([^*\n]{2,26})\*\*[。:：] *(?=\S)/gm, '## $1\n');
    }
    text.innerHTML = formatReleaseNotes(markdown);
    for (const heading of text.querySelectorAll('.rn-h')) {
      const title = heading.textContent;
      let symbol = 'M5 3h14v18H5zM9 8h6m-6 4h6m-6 4h3';
      if (/书柜|书架|分组/.test(title)) symbol = 'M4 4v16m5-16v16m4-15 5 15m-2-16 5 15';
      else if (/云端|WebDAV/.test(title)) symbol = 'M6 18a4 4 0 1 1 0-8 6 6 0 0 1 11.8-1.4A4.8 4.8 0 1 1 18 18z';
      else if (/休眠|唤醒/.test(title)) symbol = 'M20 15A9 9 0 0 1 9 3a9 9 0 1 0 11 12Z';
      else if (/阅读|词典/.test(title)) symbol = 'M12 6c-3-2-7-2-10-1v14c3-1 7-1 10 1 3-2 7-2 10-1V5c-3-1-7-1-10 1v14';
      else if (/搜书|发现/.test(title)) symbol = 'M10 3a7 7 0 1 0 0 14 7 7 0 1 0 0-14m5 12 6 6';
      else if (/评论/.test(title)) symbol = 'M4 4h16v13H9l-5 4zM8 9h8m-8 4h5';
      heading.setAttribute('role', 'heading');
      heading.setAttribute('aria-level', '3');
      heading.insertAdjacentHTML('afterbegin', '<svg class="ic" aria-hidden="true" viewBox="0 0 24 24"><path d="' + symbol + '"/></svg>');
    }
  }

  function showVersion(version) {
    const { items, current, available, remote, positions } = session;
    const previous = session.selected;
    session.selected = version;
    const entry = items.find(row => row.version === version);
    byId('releaseVersion').textContent = versionLabel(version);
    select.title = 'v' + version;
    byId('releaseCurrent').hidden = version !== current;
    const badge = byId('releaseAvailable');
    badge.hidden = version !== available;
    badge.textContent = current ? '可更新' : '可安装';
    const size = byId('releaseSize');
    size.hidden = version !== available || !(remote?.assetSize > 0);
    size.textContent = size.hidden ? '' : '安装包大小　' + fmtBytes(remote.assetSize);
    byId('releaseDate').textContent = entry.date || '';
    select.disabled = items.length <= 1;
    select.setAttribute('aria-label', '切换版本，当前查看 v' + version);
    const listOffset = list.scrollTop;
    list.replaceChildren();
    for (const row of items) {
      const option = document.createElement('button');
      option.type = 'button';
      option.setAttribute('aria-current', String(row === entry));
      option.innerHTML = '<span class="release-version">' + esc(versionLabel(row.version)) + '</span>' +
        (row.version === current ? '<span class="chip ok sm">当前版本</span>' : '') +
        (row.version === available ? '<span class="chip info sm">' + badge.textContent + '</span>' : '') +
        '<time>' + esc(row.date || '') + '</time>' + (row === entry ? '✓' : '');
      option.onclick = () => {
        showMenu(false);
        if (row !== entry) showVersion(row.version);
      };
      list.append(option);
    }

    list.scrollTop = listOffset;
    renderNotes(entry.body);
    if (!text.childElementCount) {
      const message = document.createElement('div');
      message.className = 'release-message';
      message.textContent = session.message || '暂无此版本的更新日志';
      text.append(message);
    }
    if (versionLabel(version) !== 'v' + version) {
      const full = document.createElement('div');
      full.className = 'release-message';
      full.textContent = 'v' + version;
      text.prepend(full);
    }
    retry.hidden = !session.failed || !!entry.body;
    layout();
    body.scrollTop = positions.get(version) || 0;
    updateProgress();
    if (previous && previous !== version && body.animate && !matchMedia('(prefers-reduced-motion: reduce)').matches) {
      const direction = items.findIndex(row => row.version === previous) < items.indexOf(entry) ? 1 : -1;
      session.motion?.cancel();
      session.motion = body.animate([
        { opacity: 0, transform: 'translateX(' + (direction * 16) + 'px)' },
        { opacity: 1, transform: 'translateX(0)' },
      ], { duration: 220, easing: 'cubic-bezier(.22, 1, .36, 1)' });
    }
  }

  function readCache(key) {
    try {
      const data = JSON.parse(localStorage.getItem(key));
      if (Array.isArray(data?.items)) return data;
    } catch {}
    return { items: [] };
  }

  function saveCache(key, view, saved) {
    try {
      const items = view.items.filter(row => row.body);
      localStorage.setItem(key, JSON.stringify({ current: view.current, items, saved }));
    } catch {}
  }

  function merge({ current, available, remote }, ...sources) {
    const versions = new Map();
    for (const rows of sources) {
      for (const row of rows) {
        const version = versionOf(row?.version);
        if (!/^\d+(?:\.\d+){1,3}$/.test(version) || versions.has(version) ||
            typeof row.body !== 'string' || !row.body.trim()) continue;
        versions.set(version, { version, body: row.body, date: String(row.date || '').slice(0, 10) });
      }
    }
    // Keep both entries even when the history is full or the check has no notes.
    const pinned = [];
    for (const version of [available, current]) {
      if (!version) continue;
      const entry = versions.get(version) || { version, body: '' };
      if (version === available) {
        if (remote.releaseNotes?.trim()) entry.body = remote.releaseNotes;
        if (remote.publishedAt) entry.date = remote.publishedAt.slice(0, 10);
      }
      pinned.push(entry);
      versions.delete(version);
    }
    const rest = [...versions.values()].sort((a, b) =>
      b.version.localeCompare(a.version, 'en', { numeric: true }));
    return [...pinned, ...rest].slice(0, 10);
  }

  async function load(force) {
    const view = session;
    const { app, current, available, remote } = view;
    const key = 'kd_release_notes_v1_' + app;
    const cache = readCache(key);
    const latest = { version: remote?.latestVersion, date: remote?.publishedAt, body: remote?.releaseNotes };
    // Box history ships with the binary. Reader history can change independently.
    const fresh = cache.current === current && (app === 'box' || Date.now() - cache.saved < 24 * 60 * 60 * 1000);
    view.items = merge(view, cache.items, [latest]);
    view.failed = false;
    view.message = '正在加载更新日志…';
    const cached = !force && fresh && cache.items.length > 0;
    if (cached) view.message = '';
    showVersion(view.selected || available || current);
    if (cached) {
      // Remember new notes for offline reading without extending the history TTL.
      if (available && latest.body && !cache.items.some(row => row?.version === available && row.body === latest.body)) {
        saveCache(key, view, cache.saved);
      }
      return;
    }
    const controller = new AbortController();
    view.controller = controller;
    const timeout = setTimeout(() => controller.abort(), 12000);
    try {
      const response = await fetch('/api/release-notes?app=' + app, { signal: controller.signal, cache: 'no-store' });
      if (session !== view) return;
      if (response.status === 401) { close(); showAuthGate(); return; }
      const result = await response.json();
      if (session !== view) return;
      if (!response.ok || !result.ok || !Array.isArray(result.items)) throw new Error();
      view.items = merge(view, result.items, cache.items, [latest]);
      view.message = '';
      saveCache(key, view, Date.now());
    } catch {
      if (session !== view) return;
      view.failed = true;
      view.message = '暂时无法获取此版本的更新日志';
    } finally {
      clearTimeout(timeout);
    }
    if (!menuOpen()) view.positions.set(view.selected, body.scrollTop);
    showVersion(view.items.some(row => row.version === view.selected) ? view.selected : available || current);
    if (menuOpen()) showMenu(true);
  }

  function open(trigger) {
    const app = trigger.dataset.releases;
    const current = versionOf(app === 'box' ? S.status?.version : S.status?.legadoVersion);
    const remote = app === 'box' ? S.selfUpdateInfo : S.legadoRemote;
    const next = availableReleaseVersion(remote, !!current);
    const available = next === current ? '' : next;
    if ((!current && !available) || session) return;
    session = { trigger, app, current, available, remote, positions: new Map() };
    byId('releaseTitle').textContent = (app === 'box' ? 'LegadoBox' : '开源阅读') + ' 更新日志';
    list.scrollTop = 0;
    openModal(modal.id);
    load(false);
    byId('releaseClose').focus({ preventScroll: true });
  }

  function close() {
    if (!session) return;
    const { trigger, controller } = session;
    session.motion?.cancel();
    session = null;
    controller?.abort();
    if (menuOpen()) showMenu(false);
    closeModal(modal.id);
    trigger.focus({ preventScroll: true });
  }

  document.querySelectorAll('.release-link').forEach(button => button.onclick = () => open(button));
  byId('releaseClose').onclick = close;
  modal.onclick = event => { if (event.target === modal) close(); };
  menu.onclick = event => { if (event.target === menu) showMenu(false); };
  select.onclick = () => showMenu(!menuOpen());
  retry.onclick = () => load(true);
  top.onclick = () => body.scrollTo({ top: 0, behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth' });
  body.addEventListener('scroll', updateProgress, { passive: true });
  window.addEventListener('resize', () => { if (session) layout(); });
  modal.addEventListener('keydown', event => {
    if (event.key === 'Escape') {
      event.stopPropagation();
      if (!menuOpen()) close();
      else showMenu(false);
    } else if (event.key === 'Tab') {
      const targets = [...modal.querySelectorAll('button:not(:disabled), [tabindex="0"]')]
        .filter(el => el.getClientRects().length && !el.closest('[inert]'));
      const first = targets[0], last = targets[targets.length - 1];
      if (event.shiftKey ? event.target === first : event.target === last) {
        event.preventDefault();
        (event.shiftKey ? last : first).focus();
      }
    }
  });
})();
