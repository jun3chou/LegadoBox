// Offline-only entry point. Android serves all resources locally, without a native bridge.
(() => {
  const device = savedDevice;
  const byId = (id) => document.getElementById(id);
  const snap = readUiSnapshot();
  // An IP may be reassigned. Never hydrate an unverified or PIN-locked snapshot.
  const matches = snap?.savedAt && snap.status && device.serialTail && snap.status.serialTail === device.serialTail
    && (!device.modelCode || snap.status.modelCode === device.modelCode)
    && (device.trusted || (!device.requirePin && !snap.requirePin && !snap.status.requirePin));
  const cached = matches ? snap : null;

  // Limit the offline session to cached reading information. No network lifecycle,
  // pairing, background refresh, or management actions.
  loadTabData = startPolling = refreshStatus = retryConnection = () => {};
  const status = {
    deviceId: device.deviceId, deviceAlias: device.name, model: device.model,
    firmware: device.firmware, shelfCount: device.shelfCount, batteryLevel: -1,
    ...(cached?.status || {})
  };
  if (!status.recentBook && device.recent) status.recentBook = { id: 'offline', name: device.recent };
  if (status.recentBook) status.recentBook.hasCover = false;
  S.legadoMissingAcknowledged = true;
  applyStatusData(status, true);
  markStatusOffline();
  const conn = byId('connBtn');
  conn.title = '返回设备列表';
  conn.onclick = () => { location.href = 'box:devices'; };
  byId('connText').textContent = '离线 · 返回';
  const style = document.createElement('style');
  style.textContent = `
    .brand {min-width:0}
    .brand-title {overflow:hidden;text-overflow:ellipsis}
    #topScreenshotBtn,#topDeviceCtrlBtn,#heroLegadoOpenBtn,#openReportBtn,#recentEmptyRow,
    #shelfMoreWrap,#shelfUploadBtn,#bookcaseOpenBtn,#runningAlert,#inboxAlert,#legadoMissingBanner,
    #shelfModeSeg button+button,#shelfModeSeg .seg-ind,#view3>.stack>:not(#deviceCard):not(.offline-note),
    #view2>.stack,#metricWifiCard,#connBtn svg,#metricBatCard .metric-badge {display:none!important}
    #shelfModeSeg {display:block;background:none;border:none;text-align:left}
    #shelfModeSeg button {pointer-events:none;padding:0;font-weight:600}
    #deviceCard .dev-metrics {grid-template-columns:repeat(2,minmax(0,1fr))}
    #metricStoreCard {grid-column:1/-1}
    #recentBookCard,#recentQuote,#shelfGrid,.rank-list {pointer-events:none}
    .offline-note {font-size:13px;line-height:1.6;color:var(--muted);padding:12px 14px}
    #view2 .offline-note {margin-top:2px}
    #view3 #deviceCard {overflow-y:auto}
    .offline-title {font-size:15px;font-weight:650;color:var(--ink)}
  `;
  document.head.append(style);
  function note(parent, text, title) {
    const box = document.createElement('div');
    box.className = 'card offline-note';
    if (title) {
      const heading = document.createElement('div');
      heading.className = 'offline-title';
      heading.textContent = title;
      box.append(heading);
    }
    box.append(document.createTextNode(text));
    parent.prepend(box);
  }

  const time = cached?.savedAt || device.lastSeen * 1000;
  const stamp = time ? (cached ? '上次同步于 ' : '上次发现于 ') + new Date(time).toLocaleString('zh-CN', {
    month:'numeric', day:'numeric', hour:'2-digit', minute:'2-digit'
  }) : '设备离线';
  document.querySelector('.brand-title').textContent = device.name;
  if (!status.recentBook) byId('readingHubCard').style.display = 'none';
  if (!cached?.status?.recentBook) byId('recentAuthor').textContent = '上次在读';
  byId('readingHubCard').inert = true;
  if (cached?.readingStats?.ok) {
    S.readingStats = cached.readingStats;
    // The medal viewer requires a previously authorized local reading record.
    S.authenticated = true;
    renderReadingStatsCard();
    note(byId('view0').firstElementChild, stamp);
  } else {
    byId('readingStatsCard').style.display = 'none';
    note(byId('view0').firstElementChild, '连接 Kindle 后可同步阅读统计和勋章。', stamp);
  }
  if (cached?.shelf?.items?.length) {
    S.shelf = cached.shelf.items.map(b => ({ ...b, hasCover:false }));
    S.shelfGroups = cached.shelf.groups || [];
    S.shelfSnapshotTotal = cached.shelf.totalCount;
    renderShelf();
    byId('shelfGrid').inert = true;
  } else {
    byId('view1').firstElementChild.style.display = 'none';
    note(byId('view1'), '连接 Kindle 后可同步书架。', '书架 · ' + device.shelfCount + ' 本');
  }
  note(byId('view2'), '找书、链接加书和书源管理需要连接 Kindle。', '找书');
  if (cached) {
    byId('chipUptime').textContent = stamp;
  } else {
    byId('deviceCard').style.display = 'none';
    note(byId('view3').firstElementChild, [device.model, device.firmware, stamp].filter(Boolean).join(' · '), device.name);
  }
})();
