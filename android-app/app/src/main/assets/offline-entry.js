// Offline-only entry point. Android serves all resources locally, without a native bridge.
(() => {
  const device = savedDevice;
  let localLibData = (typeof offlineLibrary !== 'undefined' && offlineLibrary && typeof offlineLibrary === 'object')
    ? offlineLibrary
    : { books: {}, stats: {}, fonts: [] };
  let localLib = (localLibData.books && typeof localLibData.books === 'object') ? localLibData.books : {};
  let localStats = (localLibData.stats && typeof localLibData.stats === 'object') ? localLibData.stats : {};
  let localFonts = Array.isArray(localLibData.fonts) ? localLibData.fonts : [];

  const byId = (id) => document.getElementById(id);
  const snap = readUiSnapshot();
  // An IP may be reassigned. Never hydrate an unverified or PIN-locked snapshot.
  const matches = snap?.savedAt && snap.status && device.serialTail && snap.status.serialTail === device.serialTail
    && (!device.modelCode || snap.status.modelCode === device.modelCode)
    && (device.trusted || (!device.requirePin && !snap.requirePin && !snap.status.requirePin));
  const cached = matches ? snap : null;
  const snapshotSavedAtSec = cached?.savedAt ? Math.floor(cached.savedAt / 1000) : 0;

  function cloneJson(v) {
    if (!v || typeof v !== 'object') return null;
    try { return JSON.parse(JSON.stringify(v)); } catch { return null; }
  }

  function fmtLocalBytes(n) {
    const b = Math.max(0, Number(n) || 0);
    if (b >= 1024 * 1024 * 1024) return (b / (1024 * 1024 * 1024)).toFixed(1) + ' GB';
    if (b >= 1024 * 1024) return (b / (1024 * 1024)).toFixed(1) + ' MB';
    if (b >= 1024) return Math.round(b / 1024) + ' KB';
    return b + ' B';
  }

  function coverFieldsFor(bookId, localRec) {
    if (bookId && localRec && localRec.hasLocalCover) {
      return { hasCover: true, coverFile: 'offline:' + bookId };
    }
    return { hasCover: false, coverFile: '' };
  }

  // Immutable snapshot baselines so repeated offline refreshes never double-count.
  const baseRecentBook = cloneJson(cached?.status?.recentBook)
    || (device.recent ? { id: 'offline', name: device.recent } : null);
  const baseReadingTime = cloneJson(cached?.status?.readingTime) || null;
  const baseReadingStats = cached?.readingStats?.ok ? cloneJson(cached.readingStats) : null;

  // Limit the offline session to cached reading information. No network lifecycle,
  // pairing, background refresh, or management actions. Only manual pull-to-refresh
  // asks native Android to probe/rediscover this saved Kindle once.
  loadTabData = startPolling = refreshStatus = () => {};
  let pendingReconnect = null;
  let pendingReconnectTimer = null;
  window.__onOfflineReconnectResult = (ok) => {
    if (pendingReconnectTimer) {
      clearTimeout(pendingReconnectTimer);
      pendingReconnectTimer = null;
    }
    const done = pendingReconnect;
    pendingReconnect = null;
    if (done) done(!!ok);
  };
  retryConnection = () => new Promise((resolve) => {
    if (pendingReconnect) {
      window.__onOfflineReconnectResult(false);
    }
    pendingReconnect = resolve;
    pendingReconnectTimer = setTimeout(() => {
      window.__onOfflineReconnectResult(false);
    }, 4000);
    location.href = 'box://reconnect';
  });

  const status = {
    deviceId: device.deviceId, deviceAlias: device.name, model: device.model,
    firmware: device.firmware, shelfCount: device.shelfCount, batteryLevel: -1,
    ...(cloneJson(cached?.status) || {})
  };
  S.legadoMissingAcknowledged = true;

  const style = document.createElement('style');
  style.textContent = `
    .brand {min-width:0}
    .brand-title {overflow:hidden;text-overflow:ellipsis}
    #topScreenshotBtn,#topDeviceCtrlBtn,#heroLegadoOpenBtn,#openReportBtn,#recentEmptyRow,
    #shelfMoreWrap,#shelfUploadBtn,#bookcaseOpenBtn,#runningAlert,#inboxAlert,#legadoMissingBanner,
    #shelfModeSeg button+button,#shelfModeSeg .seg-ind,#view3>.stack>:not(#deviceCard):not(.offline-note):not(.offline-cache-card),
    #view2>.stack,#metricWifiCard,#connBtn svg,#metricBatCard .metric-badge {display:none!important}
    #shelfModeSeg {display:block;background:none;border:none;text-align:left}
    #shelfModeSeg button {pointer-events:none;padding:0;font-weight:600}
    #deviceCard .dev-metrics {grid-template-columns:repeat(2,minmax(0,1fr))}
    #metricStoreCard {grid-column:1/-1}
    #recentQuote,.rank-list {pointer-events:none}
    .offline-note {font-size:13px;line-height:1.6;color:var(--muted);padding:12px 14px}
    #view2 .offline-note {margin-top:2px}
    #view3 #deviceCard {overflow-y:auto}
    .offline-title {font-size:15px;font-weight:650;color:var(--ink)}
    .book-card.is-offline-locked {opacity:.58;pointer-events:none}
    .book-card.is-offline-readable {cursor:pointer}
    .book-pill.is-offline-local {background:rgba(22,163,74,.88);color:#fff}
    .book-pill.is-offline-dirty {background:rgba(217,119,6,.92);color:#fff}
    .offline-cache-card {padding:12px 14px;display:flex;flex-direction:column;gap:8px}
    .offline-cache-head {display:flex;align-items:baseline;justify-content:space-between;gap:10px}
    .offline-cache-head .offline-title {font-size:15px;font-weight:650;color:var(--ink)}
    .offline-cache-sum {font-size:12px;color:var(--muted);white-space:nowrap}
    .offline-cache-list {display:flex;flex-direction:column}
    .offline-cache-row {display:flex;align-items:center;justify-content:space-between;gap:10px;padding:9px 0;border-top:1px solid var(--border)}
    .offline-cache-row:first-child {border-top:0;padding-top:2px}
    .offline-cache-info {min-width:0;flex:1;display:flex;flex-direction:column;gap:2px}
    .offline-cache-name {font-size:13.5px;font-weight:600;color:var(--ink);white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
    .offline-cache-meta {font-size:11.5px;color:var(--muted);white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
    .offline-cache-subhead {font-size:11.5px;font-weight:600;color:var(--muted);padding-top:6px;border-top:1px solid var(--border)}
    .offline-cache-empty {font-size:12.5px;color:var(--muted);padding:6px 0}
    .offline-cache-tag {color:#d97706;font-weight:600}
  `;
  document.head.append(style);

  function makeNoteEl(text, title) {
    const box = document.createElement('div');
    box.className = 'card offline-note';
    if (title) {
      const heading = document.createElement('div');
      heading.className = 'offline-title';
      heading.textContent = title;
      box.append(heading);
    }
    const body = document.createElement('span');
    body.className = 'offline-note-body';
    body.textContent = text;
    box.append(body);
    return box;
  }

  function setNoteText(box, text) {
    const body = box?.querySelector('.offline-note-body');
    if (body) body.textContent = text;
  }

  const time = cached?.savedAt || device.lastSeen * 1000;
  const stamp = time ? (cached ? '上次同步于 ' : '上次发现于 ') + new Date(time).toLocaleString('zh-CN', {
    month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit'
  }) : '设备离线';

  function buildStatusNoteText(hasStats) {
    const parts = [stamp];
    const cachedCnt = Number(localStats.cachedBooksCount || Object.keys(localLib).length || 0);
    const dirtyCnt = Number(localStats.dirtyBooksCount || Object.values(localLib).filter(x => x && x.dirty).length || 0);
    if (cachedCnt > 0) parts.push(`已缓存 ${cachedCnt} 本`);
    if (dirtyCnt > 0) parts.push(`${dirtyCnt} 本待同步`);
    const prefix = hasStats ? '' : '连接 Kindle 后可同步阅读统计和勋章。';
    return prefix ? `${prefix} ${parts.join(' · ')}` : parts.join(' · ');
  }

  const statusNoteEl = makeNoteEl(buildStatusNoteText(!!baseReadingStats));
  byId('view0').firstElementChild.prepend(statusNoteEl);

  const shelfNoteEl = makeNoteEl('', '');
  byId('view1').prepend(shelfNoteEl);

  function findShelfSnapItem(bookId) {
    if (!bookId || !cached?.shelf?.items?.length) return null;
    return cached.shelf.items.find(b => b.id === bookId) || null;
  }

  function applyOfflineReadingStats() {
    const pendingToday = Math.max(0, Number(localStats.pendingTodaySec || 0));
    const pendingWeek = Math.max(0, Number(localStats.pendingWeekSec || 0));
    const pendingTotal = Math.max(0, Number(localStats.pendingTotalSec || 0));
    const pendingDays = (localStats.pendingDays && typeof localStats.pendingDays === 'object') ? localStats.pendingDays : {};

    if (baseReadingTime || pendingTotal > 0) {
      status.readingTime = Object.assign({}, baseReadingTime || { hasData: true }, {
        hasData: !!(baseReadingTime?.hasData || pendingTotal > 0),
        todaySec: (baseReadingTime?.todaySec || 0) + pendingToday,
        weekSec: (baseReadingTime?.weekSec || 0) + pendingWeek,
        totalSec: (baseReadingTime?.totalSec || 0) + pendingTotal
      });
    }

    if (baseReadingStats) {
      const merged = cloneJson(baseReadingStats);
      merged.todaySec = (merged.todaySec || 0) + pendingToday;
      merged.weekSec = (merged.weekSec || 0) + pendingWeek;
      merged.totalSec = (merged.totalSec || 0) + pendingTotal;
      if (pendingTotal > 0) merged.hasData = true;

      if (Object.keys(pendingDays).length > 0 && Array.isArray(merged.daily)) {
        const dayMap = new Map();
        merged.daily.forEach(it => { if (it && it.date) dayMap.set(it.date, it); });
        Object.keys(pendingDays).forEach(ymd => {
          const add = Math.max(0, Number(pendingDays[ymd] || 0));
          if (!add) return;
          const existing = dayMap.get(ymd);
          if (existing) existing.sec = (existing.sec || 0) + add;
          else {
            const rec = { date: ymd, sec: add };
            merged.daily.push(rec);
            dayMap.set(ymd, rec);
          }
        });
        merged.daily.sort((a, b) => String(a.date || '').localeCompare(String(b.date || '')));
      }

      if (Array.isArray(merged.books)) {
        merged.books = merged.books.map(b => {
          const lr = b && b.id ? localLib[b.id] : null;
          if (!lr) return { ...b, hasCover: false, coverFile: '' };
          const addSec = Math.max(0, Number(lr.pendingReadingSec || 0));
          return {
            ...b,
            totalSec: (b.totalSec || 0) + addSec,
            ...coverFieldsFor(b.id, lr)
          };
        });
      }

      S.readingStats = merged;
      S.authenticated = true;
      renderReadingStatsCard();
    } else {
      byId('readingStatsCard').style.display = 'none';
    }
    setNoteText(statusNoteEl, buildStatusNoteText(!!baseReadingStats));
  }

  function resolveEffectiveRecentBook() {
    const latestId = localStats.recentBookId || '';
    const latestAt = Number(localStats.recentBookOpenedAt || 0);
    const latestRec = latestId ? localLib[latestId] : null;
    const useLatestLocal = !!(latestRec && (
      !baseRecentBook
      || latestAt > snapshotSavedAtSec
      || (latestId !== baseRecentBook.id && latestRec.dirty)
    ));
    if (useLatestLocal) {
      const snapItem = findShelfSnapItem(latestId);
      return {
        ...(snapItem ? cloneJson(snapItem) : {}),
        id: latestId,
        name: latestRec.name || snapItem?.name || latestId,
        author: latestRec.author || snapItem?.author || '',
        isLocal: true,
        hasLocalFile: true,
        chapterIndex: latestRec.chapterIndex,
        chapterTotal: latestRec.chapterTotal,
        chapterTitle: latestRec.chapterTitle,
        progressPct: latestRec.progressPct,
        finished: latestRec.finished,
        context: latestRec.context || snapItem?.context || '',
        ...coverFieldsFor(latestId, latestRec)
      };
    }
    if (!baseRecentBook) return null;
    const rb = cloneJson(baseRecentBook);
    const lr = rb.id ? localLib[rb.id] : null;
    if (lr) {
      Object.assign(rb, {
        chapterIndex: lr.chapterIndex,
        chapterTotal: lr.chapterTotal,
        chapterTitle: lr.chapterTitle,
        progressPct: lr.progressPct,
        finished: lr.finished,
        context: lr.context || rb.context,
        ...coverFieldsFor(rb.id, lr)
      });
    } else {
      rb.hasCover = false;
      rb.coverFile = '';
    }
    return rb;
  }

  function applyOfflineRecentState() {
    status.recentBook = resolveEffectiveRecentBook();
    applyOfflineReadingStats();
    applyStatusData(status, true);
    markStatusOffline();
    byId('connText').textContent = '离线 · 返回';
    document.querySelector('.brand-title').textContent = device.name;

    if (!status.recentBook) {
      byId('readingHubCard').style.display = 'none';
      return;
    }
    byId('readingHubCard').style.display = '';
    const recentId = status.recentBook.id || '';
    const lr = recentId ? localLib[recentId] : null;
    if (!cached?.status?.recentBook && !lr) byId('recentAuthor').textContent = '上次在读';

    const phoneBtn = byId('heroPhoneReadBtn');
    const cardBtn = byId('recentBookCard');
    const hasShelfMatch = !!(recentId && (lr || cached?.shelf?.items?.some(b => b.id === recentId)));
    if (lr) {
      if (phoneBtn) {
        phoneBtn.hidden = false;
        phoneBtn.onclick = (ev) => {
          ev.stopPropagation();
          location.href = 'box://read?id=' + encodeURIComponent(recentId);
        };
      }
    } else if (phoneBtn) {
      phoneBtn.hidden = true;
      phoneBtn.onclick = null;
    }

    byId('readingHubCard').inert = !(lr || hasShelfMatch);
    if (hasShelfMatch) {
      cardBtn.disabled = false;
      cardBtn.onclick = () => {
        switchTab(1);
        requestAnimationFrame(() => {
          const sel = '#shelfGrid [data-book-id="' + (typeof CSS !== 'undefined' && CSS.escape ? CSS.escape(recentId) : recentId.replace(/"/g, '\\"')) + '"]';
          const el = document.querySelector(sel);
          if (el) el.scrollIntoView({ block: 'center', behavior: 'smooth' });
        });
      };
    } else {
      cardBtn.disabled = true;
      cardBtn.onclick = null;
    }
  }

  function applyOfflineShelfBindings() {
    const grid = byId('shelfGrid');
    if (!grid) return;
    const hasAnyCached = Object.keys(localLib).length > 0;
    if (!hasAnyCached) {
      grid.inert = true;
      return;
    }
    grid.inert = false;
    grid.querySelectorAll('[data-book-id]').forEach(el => {
      const bid = el.getAttribute('data-book-id');
      el.classList.remove('is-offline-readable', 'is-offline-locked');
      el.querySelectorAll('.book-pill.is-offline-local, .book-pill.is-offline-dirty').forEach(p => p.remove());
      const lr = bid ? localLib[bid] : null;
      if (lr) {
        el.classList.add('is-offline-readable');
        const cover = el.querySelector('.book-cover');
        if (cover) {
          let pills = cover.querySelector('.book-cover-pills');
          if (!pills) {
            pills = document.createElement('div');
            pills.className = 'book-cover-pills';
            cover.append(pills);
          }
          const badge = document.createElement('span');
          badge.className = lr.dirty ? 'book-pill is-offline-dirty' : 'book-pill is-offline-local';
          badge.textContent = lr.dirty ? '待同步' : '本地';
          pills.prepend(badge);
        }
        el.onclick = (ev) => {
          ev.preventDefault();
          ev.stopPropagation();
          location.href = 'box://read?id=' + encodeURIComponent(bid);
        };
      } else {
        el.classList.add('is-offline-locked');
        el.onclick = null;
      }
    });
  }

  const origGetFilteredShelf = getFilteredShelf;
  getFilteredShelf = (...args) => {
    const arr = origGetFilteredShelf(...args);
    arr.sort((a, b) => {
      const la = localLib[a.id];
      const lb = localLib[b.id];
      const ha = !!la;
      const hb = !!lb;
      if (ha !== hb) return ha ? -1 : 1;
      if (ha && hb) {
        const ta = Number(la.lastOpenedAt || a.lastOpened || 0);
        const tb = Number(lb.lastOpenedAt || b.lastOpened || 0);
        if (ta !== tb) return tb - ta;
      }
      return 0;
    });
    return arr;
  };

  const origRenderShelf = renderShelf;
  renderShelf = (...args) => {
    origRenderShelf(...args);
    applyOfflineShelfBindings();
  };

  function mergeOfflineShelfProgress() {
    const snapItems = Array.isArray(cached?.shelf?.items) ? cached.shelf.items : [];
    const seen = new Set();
    const merged = snapItems.map(b => {
      seen.add(b.id);
      const lr = localLib[b.id];
      return lr ? {
        ...b,
        ...coverFieldsFor(b.id, lr),
        chapterIndex: lr.chapterIndex,
        chapterTotal: lr.chapterTotal,
        chapterTitle: lr.chapterTitle,
        progressPct: lr.progressPct,
        finished: lr.finished
      } : { ...b, hasCover: false, coverFile: '' };
    });
    // Fallback: include any locally cached books missing from the shelf snapshot.
    Object.keys(localLib).forEach(bid => {
      if (seen.has(bid)) return;
      const lr = localLib[bid];
      if (!lr) return;
      merged.push({
        id: bid,
        name: lr.name || bid,
        author: lr.author || '',
        format: lr.format || '',
        isLocal: true,
        hasLocalFile: true,
        pageMode: false,
        chapterIndex: lr.chapterIndex,
        chapterTotal: lr.chapterTotal,
        chapterTitle: lr.chapterTitle,
        progressPct: lr.progressPct,
        finished: lr.finished,
        lastOpened: Number(lr.lastOpenedAt || lr.cachedAt || 0),
        ...coverFieldsFor(bid, lr)
      });
    });
    S.shelf = merged;
    S.shelfGroups = snapItems.length ? (cached.shelf.groups || []) : [];
    S.shelfSnapshotTotal = snapItems.length ? cached.shelf.totalCount : merged.length;
    return { hasSnap: snapItems.length > 0, count: merged.length, localCount: Object.keys(localLib).length };
  }

  function renderOfflineShelf() {
    const info = mergeOfflineShelfProgress();
    const stack = byId('view1').querySelector('.stack');
    if (info.count > 0) {
      if (stack) stack.style.display = '';
      if (info.hasSnap) {
        shelfNoteEl.style.display = 'none';
      } else {
        shelfNoteEl.style.display = '';
        shelfNoteEl.querySelector('.offline-title')?.remove();
        setNoteText(shelfNoteEl, `当前显示手机已缓存的 ${info.localCount} 本书，连接 Kindle 后可同步完整书架。`);
      }
      renderShelf();
    } else {
      if (stack) stack.style.display = 'none';
      shelfNoteEl.style.display = '';
      let title = shelfNoteEl.querySelector('.offline-title');
      if (!title) {
        title = document.createElement('div');
        title.className = 'offline-title';
        shelfNoteEl.prepend(title);
      }
      title.textContent = '书架 · ' + device.shelfCount + ' 本';
      setNoteText(shelfNoteEl, '连接 Kindle 后可同步书架或缓存书籍到手机离线阅读。');
    }
  }

  const cacheCard = document.createElement('div');
  cacheCard.className = 'card offline-cache-card';
  cacheCard.id = 'offlineCacheCard';
  byId('view3').firstElementChild.append(cacheCard);

  function renderOfflineCacheCard() {
    cacheCard.replaceChildren();
    const entries = Object.values(localLib).sort((a, b) => Number(b.lastOpenedAt || b.cachedAt || 0) - Number(a.lastOpenedAt || a.cachedAt || 0));
    const head = document.createElement('div');
    head.className = 'offline-cache-head';
    const title = document.createElement('div');
    title.className = 'offline-title';
    title.textContent = '手机离线缓存';
    const sum = document.createElement('span');
    sum.className = 'offline-cache-sum';
    const totalBytes = Number(localStats.totalBytes || (
      entries.reduce((acc, it) => acc + Number(it.localBytes || 0), 0)
      + localFonts.reduce((acc, f) => acc + Number(f.size || 0), 0)
    ));
    sum.textContent = (entries.length || localFonts.length)
      ? `${entries.length} 本${localFonts.length ? ` · ${localFonts.length} 字体` : ''} · ${fmtLocalBytes(totalBytes)}`
      : '暂无缓存';
    head.append(title, sum);
    cacheCard.append(head);

    if (!entries.length && !localFonts.length) {
      const empty = document.createElement('div');
      empty.className = 'offline-cache-empty';
      empty.textContent = '连接 Kindle 后可将书籍缓存到手机，离线随时阅读。';
      cacheCard.append(empty);
      return;
    }

    const list = document.createElement('div');
    list.className = 'offline-cache-list';
    entries.forEach(item => {
      const row = document.createElement('div');
      row.className = 'offline-cache-row';
      const info = document.createElement('div');
      info.className = 'offline-cache-info';
      const name = document.createElement('div');
      name.className = 'offline-cache-name';
      name.textContent = item.name || item.bookId;
      const meta = document.createElement('div');
      meta.className = 'offline-cache-meta';
      const parts = [];
      if (item.format) parts.push(String(item.format).toUpperCase());
      if (item.localBytes > 0) parts.push(fmtLocalBytes(item.localBytes));
      parts.push(item.finished ? '已读完' : `进度 ${Math.min(100, Math.max(0, Number(item.progressPct || 0)))}%`);
      meta.textContent = parts.join(' · ');
      if (item.dirty) {
        const sep = document.createTextNode(' · ');
        const tag = document.createElement('span');
        tag.className = 'offline-cache-tag';
        tag.textContent = '待同步';
        meta.append(sep, tag);
      }
      info.append(name, meta);

      const btn = document.createElement('button');
      btn.type = 'button';
      btn.className = 'btn btn-soft btn-xs';
      btn.textContent = '移除';
      btn.onclick = () => {
        if (item.dirty && !confirm('这本书有尚未同步到 Kindle 的进度或笔记，移除后将丢失。确定移除吗？')) {
          return;
        }
        location.href = 'box://delete-cache?id=' + encodeURIComponent(item.bookId);
      };
      row.append(info, btn);
      list.append(row);
    });

    if (localFonts.length) {
      const sub = document.createElement('div');
      sub.className = 'offline-cache-subhead';
      sub.textContent = '已缓存字体';
      list.append(sub);
      localFonts.forEach(f => {
        const row = document.createElement('div');
        row.className = 'offline-cache-row';
        const info = document.createElement('div');
        info.className = 'offline-cache-info';
        const name = document.createElement('div');
        name.className = 'offline-cache-name';
        name.textContent = f.displayName || f.name;
        const meta = document.createElement('div');
        meta.className = 'offline-cache-meta';
        meta.textContent = fmtLocalBytes(f.size || 0);
        info.append(name, meta);

        const btn = document.createElement('button');
        btn.type = 'button';
        btn.className = 'btn btn-soft btn-xs';
        btn.textContent = '移除';
        btn.onclick = () => {
          location.href = 'box://delete-font?name=' + encodeURIComponent(f.name);
        };
        row.append(info, btn);
        list.append(row);
      });
    }
    cacheCard.append(list);
  }

  window.__refreshOfflineLibrary = (nextLib) => {
    if (nextLib && typeof nextLib === 'object') {
      localLibData = nextLib;
      localLib = (nextLib.books && typeof nextLib.books === 'object') ? nextLib.books : {};
      localStats = (nextLib.stats && typeof nextLib.stats === 'object') ? nextLib.stats : {};
      localFonts = Array.isArray(nextLib.fonts) ? nextLib.fonts : [];
    }
    applyOfflineRecentState();
    renderOfflineShelf();
    renderOfflineCacheCard();
  };

  const conn = byId('connBtn');
  conn.title = '返回设备列表';
  conn.onclick = () => { location.href = 'box:devices'; };
  byId('connText').textContent = '离线 · 返回';

  applyOfflineRecentState();
  renderOfflineShelf();
  renderOfflineCacheCard();

  note(byId('view2'), '找书、链接加书和书源管理需要连接 Kindle。', '找书');
  function note(parent, text, title) {
    parent.prepend(makeNoteEl(text, title));
  }
  if (cached) {
    byId('chipUptime').textContent = stamp;
  } else {
    byId('deviceCard').style.display = 'none';
    byId('view3').firstElementChild.prepend(makeNoteEl([device.model, device.firmware, stamp].filter(Boolean).join(' · '), device.name));
  }
})();
