// Offline-only entry point. Android serves all resources locally, without a native bridge.
(() => {
  const device = savedDevice;
  let localLibData = (typeof offlineLibrary !== 'undefined' && offlineLibrary && typeof offlineLibrary === 'object')
    ? offlineLibrary
    : { books: {}, stats: {}, fonts: [] };
  let localLib = (localLibData.books && typeof localLibData.books === 'object') ? localLibData.books : {};
  let localStats = (localLibData.stats && typeof localLibData.stats === 'object') ? localLibData.stats : {};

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
    #topScreenshotBtn,#topDeviceCtrlBtn,.top-pill-group,#heroLegadoOpenBtn,#openReportBtn,#recentEmptyRow,
    #shelfMoreWrap,#shelfUploadBtn,#bookcaseOpenBtn,#runningAlert,#inboxAlert,#legadoMissingBanner,
    #shelfMenuActions,.shelf-menu-act-sep,#deviceCard .device-more,#metricBatCard .ic-sm,#metricStoreCard .ic-sm,#metricBatCard .battery-trend-link,
    #shelfModeSeg button+button,#shelfModeSeg .seg-ind,#view3>.stack>:not(#deviceCard):not(.offline-note),
    #view2>.stack,#metricWifiCard,#connBtn svg,#metricBatCard .metric-badge {display:none!important}
    html #shelfModeSeg {display:inline-flex!important;align-items:center;width:auto!important;max-width:none!important;height:auto!important;background:none!important;border:none!important;box-shadow:none!important;padding:0!important}
    #shelfModeSeg button {pointer-events:none;padding:0!important;height:auto!important;font-size:16px;font-weight:650;color:var(--ink)!important}
    #deviceCard summary,#metricBatCard,#metricStoreCard {pointer-events:none}
    #deviceCard .dev-metrics {grid-template-columns:repeat(2,minmax(0,1fr))}
    #recentQuote,.rank-list {pointer-events:none}
    .offline-note {font-size:13px;line-height:1.6;color:var(--muted);padding:12px 14px}
    #view2 .offline-note {margin-top:2px}
    #view3 #deviceCard {overflow-y:auto}
    .book-author .dirty {flex:0 0 6px;height:6px;border-radius:50%;background:#d97706}
    .offline-title {font-size:15px;font-weight:650;color:var(--ink)}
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

  const statusNoteEl = null;

  const shelfNoteEl = makeNoteEl('', '');
  byId('view1').prepend(shelfNoteEl);

  function findShelfSnapItem(bookId) {
    if (!bookId || !cached?.shelf?.items?.length) return null;
    return cached.shelf.items.find(b => b.id === bookId) || null;
  }

  function localYmd(d) {
    const dt = d instanceof Date ? d : new Date();
    return `${dt.getFullYear()}${String(dt.getMonth() + 1).padStart(2, '0')}${String(dt.getDate()).padStart(2, '0')}`;
  }

  function parseYmdLocalOffline(s) {
    const clean = String(s || '').replaceAll('-', '');
    if (!/^\d{8}$/.test(clean)) return null;
    return new Date(Number(clean.slice(0, 4)), Number(clean.slice(4, 6)) - 1, Number(clean.slice(6, 8)));
  }

  function weekStartYmd(d) {
    const dt = new Date(d.getFullYear(), d.getMonth(), d.getDate());
    const wd = dt.getDay() === 0 ? 7 : dt.getDay();
    dt.setDate(dt.getDate() - (wd - 1));
    return localYmd(dt);
  }

  function monthStartYmd(d) {
    return `${d.getFullYear()}${String(d.getMonth() + 1).padStart(2, '0')}01`;
  }

  function computeOfflineStreaks(dailyArr, todayYmd) {
    const todayDt = parseYmdLocalOffline(todayYmd);
    const todayDay = todayDt
      ? Math.floor(Date.UTC(todayDt.getFullYear(), todayDt.getMonth(), todayDt.getDate()) / 86400000)
      : null;
    const nums = Array.from(new Set(
      (Array.isArray(dailyArr) ? dailyArr : [])
        .filter(it => it && Number(it.sec || 0) > 0)
        .map(it => String(it.date || '').replaceAll('-', ''))
        .filter(d => /^\d{8}$/.test(d) && (!todayYmd || d <= todayYmd))
        .map(d => Math.floor(Date.UTC(Number(d.slice(0, 4)), Number(d.slice(4, 6)) - 1, Number(d.slice(6, 8))) / 86400000))
    )).sort((a, b) => a - b);
    let longest = 0;
    let run = 0;
    let prev = null;
    for (let i = 0; i < nums.length; i++) {
      run = (prev !== null && nums[i] === prev + 1) ? run + 1 : 1;
      if (run > longest) longest = run;
      prev = nums[i];
    }
    let current = 0;
    if (todayDay !== null && nums.length > 0) {
      const last = nums[nums.length - 1];
      if (last === todayDay || last === todayDay - 1) {
        current = 1;
        for (let i = nums.length - 2; i >= 0; i--) {
          if (nums[i] === nums[i + 1] - 1) current++;
          else break;
        }
      }
    }
    return { current, longest };
  }

  function applyOfflineReadingStats() {
    const pendingToday = Math.max(0, Number(localStats.pendingTodaySec || 0));
    const pendingWeek = Math.max(0, Number(localStats.pendingWeekSec || 0));
    const pendingTotal = Math.max(0, Number(localStats.pendingTotalSec || 0));
    const pendingDays = (localStats.pendingDays && typeof localStats.pendingDays === 'object') ? localStats.pendingDays : {};
    const pendingDayKeys = Object.keys(pendingDays);
    const now = new Date();
    const nowTodayYmd = localYmd(now);
    const nowWeekStart = weekStartYmd(now);

    if (baseReadingStats) {
      const merged = cloneJson(baseReadingStats);
      const baseToday = String(merged.today || '').replaceAll('-', '');
      const effectiveToday = (baseToday && baseToday > nowTodayYmd) ? baseToday : nowTodayYmd;
      const effectiveDt = parseYmdLocalOffline(effectiveToday) || now;
      const effWeekStart = weekStartYmd(effectiveDt);
      const effMonthStart = monthStartYmd(effectiveDt);
      const effYear = effectiveToday.slice(0, 4);
      const sameDay = baseToday === effectiveToday;
      const sameWeek = !!(baseToday && baseToday >= effWeekStart && baseToday <= effectiveToday);
      const sameMonth = !!(baseToday && baseToday >= effMonthStart && baseToday <= effectiveToday);

      merged.today = effectiveToday;
      merged.totalSec = (merged.totalSec || 0) + pendingTotal;
      if (pendingTotal > 0) merged.hasData = true;

      if (pendingDayKeys.length > 0) {
        if (!Array.isArray(merged.daily)) merged.daily = [];
        const dayMap = new Map();
        merged.daily.forEach(it => {
          if (it && it.date) {
            it.date = String(it.date).replaceAll('-', '');
            dayMap.set(it.date, it);
          }
        });
        const yearAdd = new Map();
        pendingDayKeys.forEach(rawYmd => {
          const ymd = String(rawYmd || '').replaceAll('-', '');
          const add = Math.max(0, Number(pendingDays[rawYmd] || 0));
          if (!/^\d{8}$/.test(ymd) || !add) return;
          const existing = dayMap.get(ymd);
          if (existing) existing.sec = (existing.sec || 0) + add;
          else {
            const rec = { date: ymd, sec: add };
            merged.daily.push(rec);
            dayMap.set(ymd, rec);
          }
          const yrNum = Number(ymd.slice(0, 4));
          yearAdd.set(yrNum, (yearAdd.get(yrNum) || 0) + add);
        });
        merged.daily.sort((a, b) => String(a.date || '').localeCompare(String(b.date || '')));

        if (yearAdd.size > 0) {
          if (!Array.isArray(merged.years)) merged.years = [];
          const yearMap = new Map();
          merged.years.forEach(y => {
            if (y && Number(y.year) > 0) yearMap.set(Number(y.year), y);
          });
          yearAdd.forEach((add, yrNum) => {
            const existing = yearMap.get(yrNum);
            if (existing) existing.sec = (existing.sec || 0) + add;
            else {
              const rec = { year: yrNum, sec: add };
              merged.years.push(rec);
              yearMap.set(yrNum, rec);
            }
          });
          merged.years.sort((a, b) => Number(a.year) - Number(b.year));
        }
      }

      if (Array.isArray(merged.daily) && merged.daily.length > 0) {
        let dailyToday = 0;
        let dailyWeek = 0;
        let dailyMonth = 0;
        let activeDays = 0;
        let sumDaily = 0;
        merged.daily.forEach(it => {
          const d = String(it?.date || '').replaceAll('-', '');
          const sec = Math.max(0, Number(it?.sec || 0));
          if (!/^\d{8}$/.test(d) || d > effectiveToday || sec <= 0) return;
          activeDays++;
          sumDaily += sec;
          if (d === effectiveToday) dailyToday += sec;
          if (d >= effWeekStart && d <= effectiveToday) dailyWeek += sec;
          if (d >= effMonthStart && d <= effectiveToday) dailyMonth += sec;
        });
        if (sameDay) {
          merged.todaySec = Math.max(dailyToday, (baseReadingStats.todaySec || 0) + pendingToday);
          merged.weekSec = Math.max(dailyWeek, (baseReadingStats.weekSec || 0) + pendingWeek);
          merged.monthSec = Math.max(dailyMonth, (baseReadingStats.monthSec || 0) + pendingToday);
        } else {
          merged.todaySec = Math.max(dailyToday, pendingToday);
          merged.weekSec = Math.max(dailyWeek, pendingWeek);
          merged.monthSec = Math.max(dailyMonth, pendingToday);
        }
        merged.activeDays = activeDays;
        merged.avgDailySec = activeDays > 0 ? Math.floor(sumDaily / activeDays) : 0;
        const streaks = computeOfflineStreaks(merged.daily, effectiveToday);
        merged.currentStreak = streaks.current;
        merged.longestStreak = Math.max(Number(baseReadingStats.longestStreak || 0), streaks.longest);
      } else {
        merged.todaySec = (sameDay ? (baseReadingStats.todaySec || 0) : 0) + pendingToday;
        merged.weekSec = (sameWeek ? (baseReadingStats.weekSec || 0) : 0) + pendingWeek;
        merged.monthSec = (sameMonth ? (baseReadingStats.monthSec || 0) : 0) + pendingToday;
      }

      const yearChanged = !!(baseToday && baseToday.slice(0, 4) !== effYear);
      if (Array.isArray(merged.books)) {
        merged.books = merged.books.map(b => {
          const lr = b && b.id ? localLib[b.id] : null;
          let baseBookYearSec = Number(b.yearSec || 0);
          if (yearChanged) {
            baseBookYearSec = 0;
            if (Array.isArray(b.daily)) {
              b.daily.forEach(d => {
                const dk = String(d?.date || '').replaceAll('-', '');
                if (dk.startsWith(effYear) && Number(d?.sec || 0) > 0) baseBookYearSec += Number(d.sec);
              });
            }
          }
          if (!lr) {
            return { ...b, yearSec: baseBookYearSec, hasCover: false, coverFile: '' };
          }
          const addSec = Math.max(0, Number(lr.pendingReadingSec || 0));
          const addYearSec = Math.max(0, Number(lr.pendingYearSec != null ? lr.pendingYearSec : addSec));
          return {
            ...b,
            totalSec: (b.totalSec || 0) + addSec,
            yearSec: baseBookYearSec + addYearSec,
            ...coverFieldsFor(b.id, lr)
          };
        });
      }

      if (baseReadingTime || pendingTotal > 0 || merged.hasData) {
        status.readingTime = Object.assign({}, baseReadingTime || { hasData: true }, {
          hasData: !!(baseReadingTime?.hasData || merged.hasData || pendingTotal > 0),
          date: merged.today,
          todaySec: merged.todaySec,
          weekSec: merged.weekSec,
          totalSec: Math.max(merged.totalSec || 0, (baseReadingTime?.totalSec || 0) + pendingTotal)
        });
      }

      S.readingStats = merged;
      S.authenticated = true;
      renderReadingStatsCard();
    } else {
      if (baseReadingTime || pendingTotal > 0) {
        const rtDay = String(baseReadingTime?.date || '').replaceAll('-', '')
          || (snapshotSavedAtSec ? localYmd(new Date(snapshotSavedAtSec * 1000)) : '');
        const sameDay = rtDay === nowTodayYmd;
        const sameWeek = !!(rtDay && rtDay >= nowWeekStart && rtDay <= nowTodayYmd);
        status.readingTime = Object.assign({}, baseReadingTime || { hasData: true }, {
          hasData: !!(baseReadingTime?.hasData || pendingTotal > 0),
          date: nowTodayYmd,
          todaySec: (sameDay ? (baseReadingTime?.todaySec || 0) : 0) + pendingToday,
          weekSec: (sameWeek ? (baseReadingTime?.weekSec || 0) : 0) + pendingWeek,
          totalSec: (baseReadingTime?.totalSec || 0) + pendingTotal
        });
      }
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

    const cardBtn = byId('recentBookCard');
    const hasShelfMatch = !!(recentId && (lr || cached?.shelf?.items?.some(b => b.id === recentId)));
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
    grid.inert = true;
    grid.querySelectorAll('[data-book-id]').forEach(el => {
      const bid = el.getAttribute('data-book-id');
      el.onclick = null;
      const meta = el.querySelector('.book-author');
      if (!meta) return;
      meta.querySelector('.dirty')?.remove();
      if (bid && localLib[bid]?.dirty) {
        const dot = document.createElement('i');
        dot.className = 'dirty';
        dot.setAttribute('role', 'img');
        dot.setAttribute('aria-label', '待同步');
        meta.append(dot);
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
  window.__onShelfBatchAppend = applyOfflineShelfBindings;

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
      setNoteText(shelfNoteEl, '连接 Kindle 后可同步书架。');
    }
  }

  const conn = byId('connBtn');
  conn.title = '返回设备列表';
  conn.onclick = () => { location.href = 'box:devices'; };
  byId('connText').textContent = '离线 · 返回';

  applyOfflineRecentState();
  renderOfflineShelf();

  note(byId('view2'), '找书和书源管理需要连接 Kindle。', '找书');
  function note(parent, text, title) {
    parent.prepend(makeNoteEl(text, title));
  }
  if (cached) {
    byId('chipUptime').textContent = stamp;
    const devCard = byId('deviceCard');
    if (devCard) devCard.open = true;
  } else {
    byId('deviceCard').style.display = 'none';
    byId('view3').firstElementChild.prepend(makeNoteEl([device.model, device.firmware, stamp].filter(Boolean).join(' · '), device.name));
  }
})();
