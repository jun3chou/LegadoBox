/* LAN Sync & WebDav Config Linkage */
function isLanSyncEnabled() {
  return !!(S.syncCfg && S.syncCfg.lanSyncEnabled);
}

function syncWebdavReadonlyState() {
  const on = isLanSyncEnabled();
  document.getElementById('cloudLibrarySource').textContent = on ? '局域网书库'
    : S.webdavCfg?.configured && !S.webdavCfg.matchesBox ? '外部 WebDAV' : '未配置';
  const sw = document.getElementById('lanSyncSwitch');
  const body = document.getElementById('lanSyncBody');
  if (sw) {
    sw.classList.toggle('is-on', on);
    sw.setAttribute('aria-checked', on ? 'true' : 'false');
  }
  if (body) body.classList.toggle('is-open', on);

  const row = document.getElementById('webdavSettingRow');
  if (row) row.classList.toggle('is-readonly', on);
  const modal = document.getElementById('webdavModal');
  if (modal) {
    modal.querySelectorAll('.settings-modal-body input, .settings-modal-body button, #davCfgSaveAllBtn').forEach(el => {
      el.disabled = on;
    });
  }

  const chip = document.getElementById('webdavCfgChip');
  const rowSyncBtn = document.getElementById('webdavRowSyncBtn');
  if (on) {
    if (chip) {
      chip.style.display = 'inline-flex';
      chip.textContent = '局域网同步中';
      chip.className = 'chip sm ok';
    }
    if (rowSyncBtn) rowSyncBtn.style.display = 'none';
  } else if (S.webdavCfg?.configured) {
    if (chip) chip.style.display = 'none';
    if (rowSyncBtn) rowSyncBtn.style.display = 'inline-flex';
  } else {
    if (chip) {
      chip.style.display = 'inline-flex';
      chip.textContent = '未配置';
      chip.className = 'settings-val';
    }
    if (rowSyncBtn) rowSyncBtn.style.display = 'none';
  }
  const modalSyncBtn = document.getElementById('davManualSyncBtn');
  const modalActions = document.getElementById('webdavModalActions');
  const showModalSync = !on && !!S.webdavCfg?.configured;
  if (modalSyncBtn) modalSyncBtn.style.display = showModalSync ? 'inline-flex' : 'none';
  if (modalActions) modalActions.classList.toggle('is-3col', showModalSync);
}

function openWebdavModal() {
  if (isLanSyncEnabled()) {
    toast('「局域网同步」已开启，关闭上方开关后可编辑 WebDAV 配置', 'warn');
    return;
  }
  syncRunningLockUI(isLegadoLocked());
  loadWebdavConfig();
  openModal('webdavModal');
}

function openExchangeModal() {
  if (typeof sync040RunningUI === 'function') sync040RunningUI(isLegadoLocked());
  openModal('exchangeModal');
}

async function loadSyncPanel(waitPeers = true) {
  if (!await loadSyncConfig()) return false;
  if (!isLanSyncEnabled()) return true;
  const p = loadSyncPeers(false);
  if (!waitPeers) { p.catch(() => {}); return true; }
  return p;
}

async function loadSyncConfig() {
  try {
    const r = await fetch('/api/sync/config', { cache: 'no-store' });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json();
    if (!r.ok || !d.ok) return;
    S.syncCfg = d;
    renderSyncConfig();
    saveUiSnapshotPatch('sync', {
      lanSyncEnabled: isLanSyncEnabled(),
      peers: (S.syncPeers || []).slice(0, 10)
    });
    return true;
  } catch {}
}

function renderSyncConfig() {
  const c = S.syncCfg;
  if (!c) return;
  syncWebdavReadonlyState();

  const wrap = document.getElementById('syncReadingContribWrap');
  const listEl = document.getElementById('syncReadingDevList');
  const pendBadge = document.getElementById('syncReadingPendingBadge');
  const devs = (c.readingDevices || []).filter(dv => !dv.isExternal);
  if (wrap && listEl) {
    if (devs.length > 1) {
      wrap.style.display = 'flex';
      if (pendBadge) pendBadge.style.display = c.pendingReadingFlush ? 'inline-flex' : 'none';
      listEl.innerHTML = devs.map(dv => {
        const isPhone = String(dv.deviceId || '').startsWith('phone:');
        const displayName = isPhone ? String(dv.deviceName || '手机').replace(/（手机）$/, '') : (dv.deviceName || '');
        const roleBadge = dv.isSelf ? ' <span class="chip sm ok">本机</span>' : (isPhone ? ' <span class="chip sm">手机</span>' : '');
        const subRaw = isPhone && dv.modelCode === '手机阅读' ? '' : [dv.modelCode, dv.serialTail].filter(Boolean).join(' · ');
        const sub = subRaw && subRaw !== displayName.trim() ? subRaw : '';
        return `<div class="sync-dev-row">
          <div style="min-width:0">
            <div style="font-weight:600">${esc(displayName)}${roleBadge}</div>
            ${sub ? `<div style="font-size:11px;color:var(--muted)">${esc(sub)}</div>` : ''}
          </div>
          <div style="text-align:right;font-size:12px;white-space:nowrap">
            <div style="font-weight:600">今日 ${fmtReadingTime(dv.todaySec)}</div>
            <div style="font-size:11px;color:var(--muted)">累计 ${fmtReadingTime(dv.totalSec)}</div>
          </div>
        </div>`;
      }).join('');
    } else {
      wrap.style.display = 'none';
    }
  }
}

async function doToggleLanSync(next) {
  if (S.isBusy) return;
  S.isBusy = true;
  try {
    const r = await fetch('/api/sync/apply-legado-webdav', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ enabled: next })
    });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json();
    if (!r.ok || !d.ok) throw new Error(d.error || '切换失败');
    if (S.syncCfg) {
      S.syncCfg.lanSyncEnabled = !!d.lanSyncEnabled;
      S.syncCfg.legadoWebdav = d.legadoWebdav;
    } else {
      S.syncCfg = { lanSyncEnabled: !!d.lanSyncEnabled, legadoWebdav: d.legadoWebdav, readingDevices: [] };
    }
    await loadWebdavConfig();
    renderSyncConfig();
    toast(d.message || (next ? '已开启局域网同步' : '已关闭局域网同步'), 'ok');
    if (next) loadSyncPeers(false);
  } catch (e) {
    toast(e.message, 'err');
  } finally {
    S.isBusy = false;
  }
}

async function toggleLanSync() {
  if (S.isBusy) return;
  const next = !isLanSyncEnabled();
  if (next && S.status?.mode !== 'daemon') {
    openConfirm(
      '需要切换为常驻后台',
      '开启「局域网同步」需要 LegadoBox 保持后台常驻运行，以便其他设备随时发现并同步。确定切换为「常驻后台」并开启局域网同步吗？',
      '切换并开启',
      false,
      async () => {
        const modeResp = await fetch('/api/mode?mode=daemon', { method: 'POST' }).catch(() => null);
        if (modeResp && modeResp.status === 401) { showAuthGate(); return; }
        if (!modeResp || !modeResp.ok) {
          toast('切换常驻后台失败，请重试', 'err');
          return;
        }
        if (S.status) S.status.mode = 'daemon';
        await doToggleLanSync(true);
        refreshStatus();
      }
    );
    return;
  }
  await doToggleLanSync(next);
}

let syncPeersRequest = null;
function loadSyncPeers(manual) {
  if (!syncPeersRequest) {
    syncPeersRequest = fetchSyncPeers(manual).finally(() => { syncPeersRequest = null; });
  }
  return syncPeersRequest;
}

async function fetchSyncPeers(manual) {
  const btn = document.getElementById('syncScanBtn');
  if (btn) { btn.disabled = true; btn.textContent = '扫描中…'; }
  S.syncPeersScanning = true;
  renderMenuPeers();
  try {
    const url = manual ? '/api/sync/peers?manual=1' : '/api/sync/peers';
    const r = await fetch(url, { cache: 'no-store' });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json();
    if (!r.ok || !d.ok) throw new Error(d.error || '扫描失败');
    S.syncPeers = d.peers || [];
    S.syncPeersLoadedAt = Date.now();
    S.syncPeersScannedOnce = true;
    renderSyncPeers();
    renderMenuPeers();
    saveUiSnapshotPatch('sync', {
      lanSyncEnabled: isLanSyncEnabled(),
      peers: (S.syncPeers || []).slice(0, 10)
    });
    if (manual) {
      const onlineCnt = S.syncPeers.filter(p => p.online).length;
      toast(onlineCnt > 0 ? `发现 ${onlineCnt} 台在线 Kindle` : '暂未发现其他在线 Kindle', onlineCnt > 0 ? 'ok' : '');
    }
    return true;
  } catch (e) {
    if (manual) toast(e.message, 'err');
  } finally {
    S.syncPeersScanning = false;
    if (btn) { btn.disabled = false; btn.textContent = '扫描'; }
    renderMenuPeers();
  }
}

function renderMenuPeers() {
  const wrap = document.getElementById('menuSwitchSec');
  if (!wrap) return;
  if (IS_COMPANION_APP) {
    const cb = getCompanionBridge();
    const sep = wrap.nextElementSibling;
    if (cb && typeof cb.openDeviceSwitcher === 'function') {
      wrap.style.display = '';
      if (sep && sep.classList.contains('popover-sep')) sep.style.display = '';
      wrap.innerHTML = `<button class="popover-item" type="button" onclick="closePopovers();window.LegadoCompanion.openDeviceSwitcher()">
        <span class="popover-item-l">
          <svg class="ic ic-sm" viewBox="0 0 24 24"><rect x="4" y="3" width="16" height="18" rx="2"/><line x1="9" y1="18" x2="15" y2="18"/></svg>
          <span>切换 Kindle</span>
        </span>
      </button>
      <button class="popover-item" type="button" onclick="closePopovers();if(window.LegadoCompanion.openQrScanner)window.LegadoCompanion.openQrScanner()">
        <span class="popover-item-l">
          <svg class="ic ic-sm" viewBox="0 0 24 24"><path d="M3 7V5a2 2 0 0 1 2-2h2M17 3h2a2 2 0 0 1 2 2v2M21 17v2a2 2 0 0 1-2 2h-2M7 21H5a2 2 0 0 1-2-2v-2"/><line x1="7" y1="12" x2="17" y2="12"/></svg>
          <span>扫码绑定</span>
        </span>
      </button>`;
      return;
    }
    wrap.style.display = 'none';
    if (sep && sep.classList.contains('popover-sep')) sep.style.display = 'none';
    return;
  }
  wrap.style.display = '';
  const sep = wrap.nextElementSibling;
  if (sep && sep.classList.contains('popover-sep')) sep.style.display = '';
  const peers = S.syncPeers || [];
  const curName = getMenuCurrentDeviceName(S.status);
  if (peers.length === 0) {
    const rightTag = !S.online
      ? '<span class="menu-peer-tag">当前离线</span>'
      : (S.syncPeersScanning
        ? '<span class="menu-peer-tag">扫描中…</span>'
        : (S.syncPeersScannedOnce ? '<span class="menu-peer-tag">仅本机</span>' : ''));
    wrap.innerHTML = `<button class="popover-item menu-scan-only-btn" type="button" ${(S.syncPeersScanning || !S.online) ? 'disabled' : ''} onclick="event.stopPropagation();loadSyncPeers(true)">
      <span class="popover-item-l">
        <svg class="ic ic-sm" viewBox="0 0 24 24"><path d="M5 12.55a11 11 0 0 1 14.08 0"/><path d="M8.53 16.11a6 6 0 0 1 6.95 0"/><line x1="12" y1="20" x2="12.01" y2="20"/></svg>
        <span>${S.syncPeersScanning ? '正在扫描…' : '扫描其他 Kindle'}</span>
      </span>
      ${rightTag}
    </button>`;
    return;
  }

  const rowsHtml = [
    `<div class="menu-peer-row is-current">
      <span class="menu-peer-l">
        <span class="menu-peer-dot ${S.online ? 'is-on' : ''}"></span>
        <span class="menu-peer-name">${esc(curName)}</span>
      </span>
      <span class="menu-peer-tag">${S.online ? '当前' : '当前 · 离线'}</span>
    </div>`
  ];
  peers.forEach((p, idx) => {
    const label = p.deviceAlias || p.deviceName || p.modelCode || p.ip;
    const canDirect = !!buildDirectPeerUrl(p);
    if (p.online) {
      rowsHtml.push(`<button class="menu-peer-row" type="button" onclick="switchToPeerByIndex(${idx})">
        <span class="menu-peer-l">
          <span class="menu-peer-dot is-on"></span>
          <span class="menu-peer-name">${esc(label)}</span>
        </span>
        <span class="menu-peer-tag">${!S.online ? '直连' : (p.needsPin ? '需验证' : '切换')}</span>
      </button>`);
    } else if (!S.online && canDirect) {
      rowsHtml.push(`<button class="menu-peer-row is-offline-try" type="button" onclick="switchToPeerByIndex(${idx})">
        <span class="menu-peer-l">
          <span class="menu-peer-dot"></span>
          <span class="menu-peer-name">${esc(label)}</span>
        </span>
        <span class="menu-peer-tag">直连</span>
      </button>`);
    } else {
      rowsHtml.push(`<div class="menu-peer-row is-offline">
        <span class="menu-peer-l">
          <span class="menu-peer-dot"></span>
          <span class="menu-peer-name">${esc(label)}</span>
        </span>
        <span class="menu-peer-tag">未发现</span>
      </div>`);
    }
  });

  wrap.innerHTML = `<div class="menu-switch-head">
      <span>切换 Kindle</span>
      <button class="menu-switch-scan" type="button" title="刷新设备列表" ${(S.syncPeersScanning || !S.online) ? 'disabled' : ''} onclick="event.stopPropagation();loadSyncPeers(true)">
        <svg class="ic ic-xs" viewBox="0 0 24 24"><polyline points="23 4 23 10 17 10"/><path d="M20.49 15a9 9 0 1 1-2.12-9.36L23 10"/></svg>
      </button>
    </div>
    <div class="menu-switch-list">${rowsHtml.join('')}</div>${
      peers.some(p => p.online)
        ? `<button class="popover-item menu-batch-update-btn" type="button" ${!S.online ? 'disabled' : ''} onclick="closePopovers();openBatchUpdateModal()" style="margin-top:4px">
            <span class="popover-item-l">
              <svg class="ic ic-sm" viewBox="0 0 24 24"><polyline points="23 4 23 10 17 10"/><polyline points="1 20 1 14 7 14"/><path d="M3.51 9a9 9 0 0 1 14.85-3.36L23 10M1 14l4.64 4.36A9 9 0 0 0 20.49 15"/></svg>
              <span>批量更新多台 Kindle</span>
            </span>
          </button>`
        : ''
    }`;
  const settingsBuBtn = document.getElementById('settingsBatchUpdateBtn');
  if (settingsBuBtn) {
    settingsBuBtn.style.display = (!IS_COMPANION_APP && peers.some(p => p.online)) ? '' : 'none';
  }
}
if (getCompanionBridge()) renderMenuPeers();

let lanRunController = null;
let lanTransferStart = 0;

function renderSyncPeers() {
  const list = document.getElementById('syncPeersList');
  if (!list) return;
  const peers = S.syncPeers || [];
  const allBtn = document.getElementById('syncAllPeersBtn');
  const syncableCount = peers.filter(p => p.online && !p.needsPin).length;
  if (allBtn) allBtn.disabled = !!lanRunController || syncableCount === 0;
  list.inert = !!lanRunController;
  const checkBtn = document.getElementById('lanCheckBtn');
  if (checkBtn) checkBtn.disabled = !!lanRunController;

  if (peers.length === 0) {
    list.innerHTML = '<div class="empty" style="padding:12px 10px">暂无其他 Kindle，请确认对方已开启 LegadoBox 且在同一 Wi-Fi 下</div>';
    return;
  }
  list.innerHTML = peers.map((p, idx) => {
    const idTag = [p.modelCode, p.serialTail].filter(Boolean).join(' · ');
    const showIdTag = idTag && idTag !== (p.deviceName || '').trim();
    const metaParts = [p.online ? esc(p.ip) : `上次地址 ${esc(p.ip)}`];
    if (p.online) {
      metaParts.push(`今日 ${fmtReadingTime(p.todaySec)} / 累计 ${fmtReadingTime(p.totalSec)}`);
    } else if (p.lastSyncStatus) {
      metaParts.push(esc(p.lastSyncStatus));
    }

    let actionHtml = '';
    if (p.online && p.needsPin) {
      actionHtml = `<button class="btn btn-xs" type="button" onclick="openPairPeerModal(${idx},'sync')">输 PIN 同步</button>`;
    } else if (p.online) {
      actionHtml = `<button class="btn btn-xs" type="button" onclick="runSyncPeer(${idx},'auto')">同步</button>`;
    } else {
      actionHtml = `<span class="chip sm">未发现</span><button class="btn btn-soft btn-xs" type="button" onclick="removeKnownPeer(${idx})">移除</button>`;
    }

    return `<div class="sync-peer-card">
      <div class="sync-peer-head">
        <div class="sync-peer-title">
          <span class="sync-peer-dot ${p.online ? 'is-on' : ''}"></span>
          <span class="sync-peer-name">${esc(p.deviceName)}</span>
          ${showIdTag ? `<span class="chip sm">${esc(idTag)}</span>` : ''}
        </div>
        <div class="sync-peer-actions">${actionHtml}</div>
      </div>
      <div class="sync-peer-meta">${metaParts.join(' · ')}</div>
    </div>`;
  }).join('');
}

async function removeKnownPeer(idx) {
  const p = S.syncPeers?.[idx];
  if (!p?.deviceId) return;
  try {
    const r = await fetch('/api/sync/peers?deviceId=' + encodeURIComponent(p.deviceId), { method: 'DELETE' });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json();
    if (!r.ok || !d.ok) throw new Error(d.error || '移除失败');
    await loadSyncPeers(false);
  } catch (e) {
    toast(e.message, 'err');
  }
}

function formatUrlHostPort(host, port) {
  const h = String(host || '').trim();
  if (!h) return '';
  const p = Number(port) > 0 ? Number(port) : 9527;
  const wrapped = (h.includes(':') && !h.startsWith('[')) ? `[${h}]` : h;
  return `http://${wrapped}:${p}/`;
}

function buildDirectPeerUrl(peer, curHostname) {
  if (!peer) return '';
  const port = Number(peer.port) > 0 ? Number(peer.port) : 9527;
  const mdnsUrl = formatUrlHostPort(peer.mdnsHost, port);
  const ipUrl = formatUrlHostPort(peer.ip, port);
  const host = typeof curHostname === 'string'
    ? curHostname
    : (typeof location !== 'undefined' ? (location.hostname || '') : '');
  const preferMdns = host.toLowerCase().endsWith('.local') && !!mdnsUrl;
  return preferMdns ? mdnsUrl : (ipUrl || mdnsUrl);
}

function switchToPeerByIndex(idx) {
  const p = S.syncPeers?.[idx];
  if (!p) return;
  document.getElementById('serviceMenu')?.classList.remove('is-open');
  if (!S.online) {
    const directUrl = buildDirectPeerUrl(p);
    if (directUrl) {
      location.href = directUrl;
    } else {
      toast('未记录目标设备地址，无法切换', 'err');
    }
    return;
  }
  if (p.needsPin) {
    openPairPeerModal(idx, 'switch');
    return;
  }
  switchToPeer(p.deviceId, idx);
}

async function switchToPeer(deviceId, idx) {
  const peers = S.syncPeers || [];
  const peerIdx = typeof idx === 'number' ? idx : peers.findIndex(item => item.deviceId === deviceId);
  const p = peers[peerIdx];
  if (!p) return;
  if (!S.online) {
    const directUrl = buildDirectPeerUrl(p);
    if (directUrl) {
      location.href = directUrl;
    } else {
      toast('未记录目标设备地址，无法切换', 'err');
    }
    return;
  }
  const ctrl = typeof AbortController === 'function' ? new AbortController() : null;
  const abortTimer = ctrl ? setTimeout(() => ctrl.abort(), 3500) : null;
  try {
    const r = await fetch('/api/sync/peers/handoff', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ deviceId: p.deviceId, ip: p.ip, port: p.port || 9527 }),
      signal: ctrl ? ctrl.signal : undefined
    });
    if (r.status === 401) {
      const d = await r.json().catch(() => ({}));
      if (d.needsPin) {
        openPairPeerModal(peerIdx, 'switch');
        return;
      }
      showAuthGate();
      return;
    }
    const d = await r.json();
    if (!r.ok || !d.ok) throw new Error(d.error || '切换失败');
    const preferMdns = location.hostname.endsWith('.local') && d.mdnsUrl;
    const targetUrl = preferMdns ? d.mdnsUrl : (d.ipUrl || d.mdnsUrl);
    if (!targetUrl) throw new Error('未获取到目标设备地址');
    location.href = targetUrl;
  } catch (e) {
    const fallbackUrl = buildDirectPeerUrl(p);
    if (fallbackUrl) {
      location.href = fallbackUrl;
      return;
    }
    toast(e.message || '切换失败', 'err');
  } finally {
    if (abortTimer) clearTimeout(abortTimer);
  }
}

function openPairPeerModal(idx, mode = 'sync') {
  const p = S.syncPeers?.[idx];
  if (!p) return;
  S.pairModalMode = mode === 'switch' ? 'switch' : (mode === 'batch' ? 'batch' : 'sync');
  S.pairTarget = { deviceId: p.deviceId, ip: p.ip, port: p.port || 9527, name: p.deviceName, idx };
  const isSwitch = S.pairModalMode === 'switch';
  const isBatch = S.pairModalMode === 'batch';
  document.getElementById('pairModalTitle').textContent = `${isSwitch ? '验证并切换' : (isBatch ? '验证并允许批量更新' : '验证并同步')}「${p.deviceName || p.ip}」`;
  document.getElementById('pairModalDesc').textContent = `输入目标 Kindle 屏幕上的 4 位验证码（验证一次后后续免输）。`;
  const btn = document.getElementById('pairPinSubmitBtn');
  if (btn) btn.textContent = isSwitch ? '验证并切换' : (isBatch ? '验证并保存' : '验证并同步');
  clearPinInputsBy('pairPinBoxes');
  const errEl = document.getElementById('pairPinErr');
  if (errEl) errEl.textContent = '';
  openModal('pairPinModal');
  setTimeout(() => getPinDigitsBy('pairPinBoxes')[0]?.focus(), 80);
}

async function submitPairPeer() {
  if (!S.pairTarget) return;
  const btn = document.getElementById('pairPinSubmitBtn');
  if (btn && btn.disabled) return;
  const targetId = S.pairTarget.deviceId;
  const targetIdx = S.pairTarget.idx;
  const isSwitch = S.pairModalMode === 'switch';
  const isBatch = S.pairModalMode === 'batch';
  const pin = getPinValueBy('pairPinBoxes');
  const errEl = document.getElementById('pairPinErr');
  if (!/^\d{4}$/.test(pin)) {
    if (errEl) errEl.textContent = '请输入完整的 4 位数字验证码';
    shakePinBoxesBy('pairPinBoxes');
    return;
  }
  if (errEl) errEl.textContent = '';
  if (btn) { btn.disabled = true; btn.textContent = isSwitch ? '切换中…' : (isBatch ? '验证中…' : '同步中…'); }
  try {
    const r = await fetch('/api/sync/peers/pair', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        ip: S.pairTarget.ip,
        port: S.pairTarget.port,
        pin
      })
    });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json();
    if (!r.ok || !d.ok) throw new Error(d.error || '验证码错误');
    closeModal('pairPinModal');
    if (typeof targetIdx === 'number' && S.syncPeers?.[targetIdx]) {
      S.syncPeers[targetIdx].needsPin = false;
    }
    if (isSwitch) {
      await switchToPeer(targetId, targetIdx);
    } else if (isBatch) {
      S.batchUpdate.boxSelected[targetId] = true;
      const p = S.syncPeers?.[targetIdx];
      if (!p?.legadoRunning || S.batchUpdate.autoStopLegado) {
        S.batchUpdate.legSelected[targetId] = true;
      }
      renderMenuPeers();
      renderBatchUpdateModal();
      toast('已配对，可参与批量更新', 'ok');
    } else {
      await executeSyncRun([targetId], 'auto');
    }
  } catch (e) {
    if (errEl) errEl.textContent = e.message || '验证码错误';
    shakePinBoxesBy('pairPinBoxes');
    clearPinInputsBy('pairPinBoxes');
    setTimeout(() => getPinDigitsBy('pairPinBoxes')[0]?.focus(), 60);
  } finally {
    if (btn) { btn.disabled = false; btn.textContent = isSwitch ? '验证并切换' : (isBatch ? '验证并保存' : '验证并同步'); }
  }
}

async function runSyncPeer(idx, direction) {
  const p = S.syncPeers?.[idx];
  if (!p?.deviceId) return;
  await executeSyncRun([p.deviceId], direction, idx);
}

async function runSyncAllPeers() {
  await executeSyncRun([], 'auto');
}

function cancelSyncRun() {
  lanRunController?.abort();
}

function showSyncProgress(event) {
  const status = document.getElementById('lanRunStatus');
  const meter = document.getElementById('lanRunMeter');
  const prefix = event.peers > 1 ? '设备 ' + event.peer + '/' + event.peers + ' · ' : '';
  let text = prefix + event.phase;
  if (event.files) {
    text += ' ' + event.done + '/' + event.files;
    if (event.total) text += ' · ' + fmtBytes(event.bytes) + ' / ' + fmtBytes(event.total);
    if (event.phase === '传输') {
      if (!lanTransferStart) lanTransferStart = performance.now();
      const elapsed = (performance.now() - lanTransferStart) / 1000;
      if (elapsed >= 1 && event.bytes) text += ' · ' + fmtBytes(event.bytes / elapsed) + '/s';
    }
    meter.max = event.total || event.files;
    meter.value = event.total ? event.bytes : event.done;
  } else {
    lanTransferStart = 0;
    meter.removeAttribute('value');
  }
  status.textContent = text;
  document.getElementById('lanRunCancel').disabled = event.phase === '提交';
}

async function readSyncResult(response) {
  if (!response.headers.get('Content-Type')?.includes('application/x-ndjson')) return response.json();
  const reader = response.body.getReader();
  const decoder = new TextDecoder();
  let pending = '';
  try {
    while (true) {
      const { value, done } = await reader.read();
      pending += decoder.decode(value, { stream: !done });
      const lines = pending.split('\n');
      pending = done ? '' : lines.pop();
      for (const line of lines) {
        if (!line.trim()) continue;
        const event = JSON.parse(line);
        if (typeof event.ok === 'boolean') return event;
        showSyncProgress(event);
      }
      if (done) throw new Error('同步连接中断，请重试');
    }
  } finally {
    reader.releaseLock();
  }
}

function renderLibraryCheck(result, report) {
  const groups = [
    ['local', '本机正文已校验'], ['store', 'WebDAV 有完整原件'],
    ['part', '暂存文件可恢复'], ['cloud', '云端书目 · 按需下载'], ['missing', '尚未找到原书'], ['unknown', '未能核实']
  ];
  const books = report.books || [];
  result.textContent = '已检查 ' + books.length + ' 本本地书';
  if (report.skipped) result.append(' · 跳过 ' + report.skipped + ' 条无校验值记录');
  if (report.incomplete) result.append(' · 部分文件无法读取');
  for (const [source, label] of groups) {
    const items = books.filter(b => b.source === source);
    if (!items.length) continue;
    const group = document.createElement('details');
    const summary = document.createElement('summary');
    summary.style.cursor = 'pointer';
    summary.textContent = label + ' · ' + items.length;
    group.append(summary);
    const names = document.createElement('div');
    names.style.whiteSpace = 'pre-line';
    names.textContent = items.map(b => b.name).join('\n');
    group.append(names);
    result.append(group);
  }
}

async function checkLanLibrary() {
  if (lanRunController) return;
  const run = lanRunController = new AbortController();
  const result = document.getElementById('lanCheckResult');
  const panel = document.getElementById('lanRunProgress');
  result.replaceChildren();
  panel.hidden = false;
  showSyncProgress({ phase: '读取书架…' });
  renderSyncPeers();
  try {
    const response = await fetch('/api/sync/library-check', {
      method: 'POST', headers: { Accept: 'application/x-ndjson' }, signal: run.signal
    });
    if (response.status === 401) { showAuthGate(); return; }
    const data = await readSyncResult(response);
    if (!response.ok || !data.ok) throw new Error(data.error || '书库检查失败');
    renderLibraryCheck(result, data.report);
  } catch (e) {
    result.textContent = run.signal.aborted ? '已取消检查' : e.message;
  } finally {
    panel.hidden = true;
    lanRunController = null;
    renderSyncPeers();
  }
}

function lanSyncNotice(d) {
  const lines = [];
  if (d.localReading?.hint) lines.push('本机\n' + d.localReading.hint);
  let deferred = false;
  for (const o of d.outcomes || []) {
    const issues = [];
    if (!o.ok) issues.push(o.error || '同步失败');
    if (o.ok && o.keptShelfOrder) issues.push('已同步，书架排序有冲突，已各自保留');
    if (o.ok && o.deferredOriginals > 0) {
      deferred = true;
      const local = o.deferredLocal || 0;
      if (local) issues.push('本机新增 ' + local + ' 项按需下载书目');
      if (o.deferredOriginals > local) issues.push('对端新增 ' + (o.deferredOriginals - local) + ' 项按需下载书目');
    }
    if (o.readingHint) issues.push(o.readingHint);
    const name = o.deviceName || o.deviceId;
    if (issues.length) lines.push((name ? name + '\n' : '') + issues.join('\n'));
  }
  if (deferred) lines.push('原设备在线时，点书架封面或从「导入 → 云端书库」下载。打开后可保存离线副本。');
  return lines.join('\n\n');
}

async function executeSyncRun(deviceIds, direction, peerIdx) {
  if (lanRunController) return;
  const run = lanRunController = new AbortController();
  const panel = document.getElementById('lanRunProgress');
  panel.hidden = false;
  showSyncProgress({ phase: '连接设备…' });
  renderSyncPeers();
  const btn = document.getElementById('syncAllPeersBtn');
  if (btn) { btn.disabled = true; btn.textContent = '同步中…'; }
  try {
    const r = await fetch('/api/sync/run', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Accept: 'application/x-ndjson' },
      signal: run.signal,
      body: JSON.stringify({
        deviceIds, direction,
        listed: deviceIds.length ? undefined : (S.syncPeers || []).filter(p => p.online && !p.needsPin).map(p => p.deviceId)
      })
    });
    const d = await readSyncResult(r);
    panel.hidden = true;
    if (r.status === 401 || d.status === 401) {
      if (typeof peerIdx === 'number' && S.syncPeers?.[peerIdx]) {
        openPairPeerModal(peerIdx);
        toast('请重新输入对方 4 位验证码', 'warn');
        return;
      }
      throw new Error(d.error || '需要输入对方 4 位验证码');
    }
    const okList = (d.outcomes || []).filter(o => o.ok);
    const kept = okList.filter(o => o.keptShelfOrder);
    const failed = !r.ok || !d.ok;
    const pending = d.localReading?.hint || okList.some(o => o.readingHint);
    if (failed || pending) {
      if (failed && !(d.outcomes || []).some(o => !o.ok)) throw new Error(d.error || '同步失败');
      const details = lanSyncNotice(d);
      const title = failed ? (d.syncedPeers ? '部分设备同步失败' : '同步失败') : '同步库已更新，部分内容待完成';
      openConfirm(title, '', '关闭', false, null, { notice: true });
      const body = document.createElement('span');
      body.style.cssText = 'display:block;text-align:left;white-space:pre-wrap;overflow-wrap:anywhere;max-height:min(52vh, calc(100vh - 180px));overflow-y:auto';
      body.textContent = details;
      document.getElementById('confirmDesc').append(body);
      if (!okList.length) return;
    } else if (kept.length) {
      toast('同步完成，已保留各自的书架排序', 'ok');
    } else if (okList.some(o => o.deferredOriginals)) {
      toast('同步完成，原设备在线时点书架封面按需下载', 'ok');
    } else if (okList.length === 1) {
      toast(`${okList[0].deviceName}：${okList[0].summary}`, 'ok');
    } else {
      toast(`已同步 ${d.syncedPeers} 台 Kindle`, 'ok');
    }
    if (typeof invalidateFilesCache === 'function') invalidateFilesCache();
    if (d.localReading?.applied) {
      S.notesHub = null;
      shelfData.until = 0;
      if (S.tab === 1 && S.shelfMode === 'notes' && typeof loadAllNotesHub === 'function') await loadAllNotesHub(true);
    }
    await Promise.all([refreshStatus(), loadReadingStats(true), loadSyncPanel()]);
  } catch (e) {
    if (run.signal.aborted) toast('已取消同步，已提交的内容保留', 'warn');
    else toast(e.message, 'err');
  } finally {
    lanRunController = null;
    panel.hidden = true;
    if (btn) { btn.textContent = '全部同步'; }
    renderSyncPeers();
  }
}

/* WebDav Config */
function setSwitchState(id, on) {
  const el = document.getElementById(id);
  if (!el) return;
  el.classList.toggle('is-on', !!on);
  el.setAttribute('aria-checked', on ? 'true' : 'false');
}

function getSwitchState(id) {
  return document.getElementById(id)?.classList.contains('is-on') || false;
}

function toggleDavCfgSwitch(id) {
  if (isLanSyncEnabled()) return;
  setSwitchState(id, !getSwitchState(id));
}

async function loadWebdavConfig() {
  try {
    const r = await fetch('/api/webdav-config', { cache: 'no-store' });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json();
    if (!r.ok || !d.ok) return;
    S.webdavCfg = d.config;
    if (d.config?.warning) toast(d.config.warning,'warn');
    renderWebdavConfig();
    saveUiSnapshotPatch('webdav', { configured: !!(d.config && d.config.configured) });
    return true;
  } catch {}
}

const DAV_PASS_MASK = '••••••••';

function onDavPassFocus(el) {
  if (el && el.dataset.unchanged === '1') {
    el.select();
  }
}

function onDavPassInput(el) {
  if (el) el.dataset.unchanged = '0';
}

function renderWebdavConfig() {
  const c = S.webdavCfg;
  if (!c) return;
  const urlInp = document.getElementById('davCfgUrl');
  if (urlInp && document.activeElement !== urlInp) urlInp.value = c.url || '';
  const userInp = document.getElementById('davCfgUser');
  if (userInp && document.activeElement !== userInp) userInp.value = c.username || '';
  const passInp = document.getElementById('davCfgPass');
  if (passInp && document.activeElement !== passInp) {
    passInp.placeholder = '请输入密码';
    if (c.hasPassword) {
      passInp.value = DAV_PASS_MASK;
      passInp.dataset.unchanged = '1';
    } else {
      passInp.value = '';
      passInp.dataset.unchanged = '0';
    }
  }
  setSwitchState('davCfgAutoSync', c.autoSync !== false);
  setSwitchState('davCfgAllowHttp', !!c.allowHttp);

  const scBox = document.getElementById('davSyncContentBox');
  if (scBox) scBox.style.display = 'flex';
  const sc = c.syncContent || {};
  setSwitchState('davCfgSyncLibrary', sc.library !== false);
  setSwitchState('davCfgSyncShelfData', sc.shelfData !== false);
  setSwitchState('davCfgSyncAnnotations', sc.annotations !== false);
  setSwitchState('davCfgSyncFonts', !!sc.fonts);
  setSwitchState('davCfgSyncDictionaries', !!sc.dictionaries);

  syncWebdavReadonlyState();
}

async function saveWebdavConfig() {
  if (isLanSyncEnabled()) {
    toast('「局域网同步」已开启，关闭上方开关后可编辑 WebDAV 配置', 'warn');
    return;
  }
  const passInp = document.getElementById('davCfgPass');
  const passVal = passInp?.value || '';
  const keepPassword = !!(passInp && passInp.dataset.unchanged === '1' && passVal === DAV_PASS_MASK);
  const payload = {
    url: (document.getElementById('davCfgUrl')?.value || '').trim(),
    username: (document.getElementById('davCfgUser')?.value || '').trim(),
    password: keepPassword ? '' : passVal,
    keepPassword,
    autoSync: getSwitchState('davCfgAutoSync'),
    allowHttp: getSwitchState('davCfgAllowHttp'),
    syncContent: {
      library: getSwitchState('davCfgSyncLibrary'),
      shelfData: getSwitchState('davCfgSyncShelfData'),
      annotations: getSwitchState('davCfgSyncAnnotations'),
      fonts: getSwitchState('davCfgSyncFonts'),
      dictionaries: getSwitchState('davCfgSyncDictionaries')
    }
  };
  try {
    const r = await fetch('/api/webdav-config', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload)
    });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json();
    if (!r.ok || !d.ok) throw new Error(d.error || '保存失败');
    S.webdavCfg = d.config;
    if (d.config?.warning) toast(d.config.warning,'warn');
    renderWebdavConfig();
    loadSyncConfig();
    closeModal('webdavModal');
    if (d.historyPending) {
      toast('配置已保存，手机时长未补齐，请点「立即同步」重试', 'warn');
      return;
    }
    toast(isLegadoLocked() ? 'WebDAV 配置已保存，开源阅读下次同步即生效' : 'WebDAV 配置已保存', 'ok');
  } catch (e) {
    toast(e.message, 'err');
  }
}

function webDavOutcome(result = {}) {
  const messages = { no_content:'未开启任何同步内容', unconfigured:'尚未配置 WebDAV',
    disabled:'同步已关闭', busy:'同步正在使用中', failed:'同步失败', deferred:'已推迟，请稍后重试',
    partial:'部分未完成', skipped:'已跳过' };
  const issues = [];
  if (result.status && result.status !== 'synced') issues.push(messages[result.status] || '无法确认同步状态');
  if (result.conflicts > 0) issues.push(result.conflicts + ' 本书有进度冲突，请在 Kindle 的开源阅读中打开对应书籍');
  if (result.missingLocal > 0) issues.push(result.missingLocal + ' 本缺少本地文件');
  for (const [field,label] of [['shelfData','分组与置顶'],['annotations','标注'],['readingStats','阅读时长']]) {
    const item = result[field];
    if (!item) continue;
    if (item.status && item.status !== 'synced' || item.skipped > 0 || item.failed) {
      issues.push(label + (messages[item.status] || '未完成') + (item.skipped > 0 ? '（跳过 ' + item.skipped + '）' : ''));
    }
  }
  if (result.coversFailed) issues.push('封面未同步完整');
  if (result.editionsFailed) issues.push('换源记录未同步完整');
  if (result.migrationPending) issues.push('部分旧版原书待继续迁移');
  if (result.resources?.status === 'failed') issues.push('字体或词典同步失败');
  if (issues.length) return [issues.join('，'), result.status === 'failed' ? 'err' : 'warn'];
  if (result.status === 'synced') {
    return [result.migrated > 0 ? `WebDAV 云端同步完成（已迁移 ${result.migrated} 本原书到 V2）` : 'WebDAV 云端同步完成', 'ok'];
  }
  return ['未返回可确认的同步结果','warn'];
}

async function runManualWebDavSync(triggerBtn) {
  if (isLegadoLocked()) {
    toast('开源阅读运行中，请先退出后再触发云端同步', 'warn');
    return;
  }
  const btn = triggerBtn || document.getElementById('davManualSyncBtn');
  const prevText = btn ? btn.textContent : '立即同步';
  if (btn) { btn.disabled = true; btn.textContent = '同步中…'; }
  try {
    const r = await fetch('/api/webdav/sync', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({})
    });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok) {
      if (r.status === 409 && d.code === 'legado_running') refreshStatus();
      throw new Error(d.error || '云端同步失败');
    }
    if (typeof apply040ShelfPayload === 'function') apply040ShelfPayload(d);
    if (typeof renderShelf === 'function') renderShelf();
    if (typeof loadSources === 'function') loadSources(false);
    refreshStatus();
    toast(...webDavOutcome(d.result));
  } catch (e) {
    toast(e.message || '云端同步失败', 'err');
  } finally {
    if (btn) { btn.disabled = false; btn.textContent = prevText || '立即同步'; }
  }
}

/* Management Tab 3-Way Sub-Tabs */
function loadSettingsRows(includeReadingImport) {
  const tasks = [loadFonts()];
  if (typeof loadBtMapperStatus === 'function') tasks.push(loadBtMapperStatus(false));
  if (typeof loadNativeDict === 'function' && isLegadoInstalled()) tasks.push(loadNativeDict(false));
  if (isLegadoInstalled()) tasks.push(loadLegadoStorage());
  if (includeReadingImport && typeof loadReadingImportStatus === 'function') tasks.push(loadReadingImportStatus(false));
  return tasks;
}

function setMgmtTab(name, idx) {
  const keys = ['wallpaper', 'files', 'settings'];
  const next = normalizeMgmtTab(name);
  const targetIdx = idx !== undefined ? idx : keys.indexOf(next);
  const direction = Math.sign(targetIdx - keys.indexOf(S.mgmtTab));
  document.getElementById('deviceCard').open = false;
  if (S.mgmtTab === 'files' && next !== 'files') {
    if (typeof saveFilesViewMemory === 'function') saveFilesViewMemory();
    if (typeof closeFilesPopovers === 'function') closeFilesPopovers();
  }
  S.mgmtTab = next;
  localStorage.setItem('kd_mgmt_tab', next);
  syncFilesViewportLock();
  const ind = document.getElementById('mgmtTabInd');
  if (ind) ind.style.transform = `translateX(${targetIdx * 100}%)`;
  document.querySelectorAll('#mgmtTabSeg button').forEach((b, i) => b.classList.toggle('active', i === targetIdx));
  keys.forEach(k => {
    document.getElementById('mgmtPane_' + k)?.classList.toggle('is-active', k === next);
  });
  if (direction && S.tab === 3) animateSubPane(document.getElementById('mgmtPane_' + next), direction);
  if (next === 'files' && typeof loadFilesDir === 'function') {
    loadFilesDir(S.filesPath || '', false);
  }
  if (next === 'settings') {
    loadSettingsRows(true);
    if (typeof checkLegadoRemoteUpdate === 'function' && !S.legadoRemote && !S.legadoRemoteChecking && !S.legadoRemoteError) {
      checkLegadoRemoteUpdate(false);
    }
  }
}

function openMgmtTab(name) {
  if (S.tab !== 3) {
    S.mgmtTab = normalizeMgmtTab(name);
    localStorage.setItem('kd_mgmt_tab', S.mgmtTab);
    switchTab(3);
    return;
  }
  setMgmtTab(name);
}

/* Full-Page Pull-To-Refresh (Frameless cycling mini Kindle silhouettes) */
(function initPullToRefresh() {
  const THRESHOLD = 66;
  const HOLD_Y = 64;
  const MAX_PULL = 112;

  const PTR_KINDLE_VARIANTS = [
    {
      id: 'kt6-matcha',
      screen: { x: 6.8, y: 4.5, w: 10.4, h: 12.6, rx: 0.9 },
      check: 'M9.3 10.9l1.8 1.8 3.6-3.8',
      body: `<rect x="4.5" y="2.2" width="15" height="19.6" rx="2.6" fill="#8DAA7E" stroke="rgba(255,255,255,0.42)" stroke-width="0.7"/>
        <rect x="6.8" y="4.5" width="10.4" height="12.6" rx="0.9" fill="#F4F2EC" stroke="#6B855D" stroke-width="0.5"/>
        <path d="M8.6 7.8h6.8M8.6 10.4h5.6M8.6 13h4.2" stroke="#9AA396" stroke-width="1" stroke-linecap="round"/>
        <rect x="10" y="18.9" width="4" height="1" rx="0.5" fill="rgba(34,48,28,0.42)"/>`,
    },
    {
      id: 'oasis-champagne',
      screen: { x: 4.5, y: 5.5, w: 11.4, h: 13, rx: 0.9 },
      check: 'M7.5 12.1l1.9 1.9 3.8-4',
      body: `<rect x="2.4" y="3.5" width="19.2" height="17" rx="2.4" fill="#CBB899" stroke="rgba(255,255,255,0.48)" stroke-width="0.7"/>
        <rect x="4.5" y="5.5" width="11.4" height="13" rx="0.9" fill="#F4F2EC" stroke="#A69476" stroke-width="0.45"/>
        <path d="M6.4 9h7.6M6.4 11.7h6.4M6.4 14.4h5" stroke="#A8A193" stroke-width="1" stroke-linecap="round"/>
        <rect x="18" y="8.2" width="1.6" height="3.1" rx="0.8" fill="#8C7A5C"/>
        <rect x="18" y="12.7" width="1.6" height="3.1" rx="0.8" fill="#8C7A5C"/>`,
    },
    {
      id: 'pw6-raspberry',
      screen: { x: 5.9, y: 3.9, w: 12.2, h: 14.2, rx: 1 },
      check: 'M9.2 11.1l1.9 1.9 3.8-4',
      body: `<rect x="4" y="2" width="16" height="20" rx="2.8" fill="#A3405E" stroke="rgba(255,255,255,0.34)" stroke-width="0.7"/>
        <rect x="5.9" y="3.9" width="12.2" height="14.2" rx="1" fill="#F4F2EC"/>
        <path d="M7.9 7.2h8.2M7.9 9.8h6.8M7.9 12.4h7.4M7.9 15h4.5" stroke="#A89BA0" stroke-width="1" stroke-linecap="round"/>
        <rect x="10.2" y="19.6" width="3.6" height="0.95" rx="0.48" fill="rgba(255,235,240,0.62)"/>`,
    },
    {
      id: 'scribe-jade',
      screen: { x: 5.6, y: 5.2, w: 9.8, h: 13.6, rx: 0.7 },
      check: 'M7.9 12.1l1.7 1.7 3.5-3.7',
      body: `<rect x="2.2" y="2.4" width="16.2" height="19.2" rx="2.4" fill="#53766B" stroke="rgba(255,255,255,0.36)" stroke-width="0.7"/>
        <rect x="3.9" y="3.8" width="12.8" height="16.4" rx="1.2" fill="#F4F2EC"/>
        <rect x="5.6" y="5.2" width="9.8" height="13.6" rx="0.7" fill="#EAE7DE" stroke="#CBC7BC" stroke-width="0.45"/>
        <path d="M7.3 8.4h6.4M7.3 11h5.1M7.3 13.6h5.8" stroke="#9AA39F" stroke-width="0.95" stroke-linecap="round"/>
        <rect x="19.8" y="3.5" width="2.1" height="14.5" rx="1" fill="#46685D" stroke="rgba(255,255,255,0.28)" stroke-width="0.5"/>
        <path d="M19.8 18h2.1l-1.05 2.4z" fill="#E6E4DC"/>`,
    },
    {
      id: 'kt7-alpine',
      screen: { x: 6.4, y: 4.1, w: 11.2, h: 13.6, rx: 1 },
      check: 'M9.3 11l1.8 1.8 3.6-3.8',
      body: `<rect x="4.5" y="2.2" width="15" height="19.6" rx="2.6" fill="#7496B6" stroke="rgba(255,255,255,0.44)" stroke-width="0.7"/>
        <rect x="6.4" y="4.1" width="11.2" height="13.6" rx="1" fill="#F4F2EC"/>
        <path d="M8.3 7.5h7.4M8.3 10.1h6.2M8.3 12.7h4.8" stroke="#96A4B2" stroke-width="1" stroke-linecap="round"/>
        <rect x="8.3" y="15.3" width="7.4" height="1.1" rx="0.55" fill="#DCE4EC"/>
        <rect x="8.3" y="15.3" width="4.4" height="1.1" rx="0.55" fill="#5B80A3"/>
        <rect x="10" y="19.1" width="4" height="0.95" rx="0.48" fill="rgba(24,42,58,0.42)"/>`,
    },
    {
      id: 'voyage-black',
      screen: { x: 7.2, y: 4.4, w: 9.6, h: 13.6, rx: 0.8 },
      check: 'M9.3 11.3l1.8 1.8 3.6-3.8',
      body: `<rect x="4" y="2" width="16" height="20" rx="2.6" fill="#2E323A" stroke="rgba(255,255,255,0.34)" stroke-width="0.8"/>
        <rect x="7.2" y="4.4" width="9.6" height="13.6" rx="0.8" fill="#F4F2EC"/>
        <path d="M8.8 7.8h6.4M8.8 10.5h5.2M8.8 13.2h5.8" stroke="#9CA3AF" stroke-width="0.95" stroke-linecap="round"/>
        <circle cx="5.6" cy="8.7" r="0.65" fill="rgba(255,255,255,0.58)"/>
        <rect x="5.3" y="11" width="0.6" height="4.2" rx="0.3" fill="rgba(255,255,255,0.58)"/>
        <circle cx="18.4" cy="8.7" r="0.65" fill="rgba(255,255,255,0.58)"/>
        <rect x="18.1" y="11" width="0.6" height="4.2" rx="0.3" fill="rgba(255,255,255,0.58)"/>
        <rect x="10.2" y="19.6" width="3.6" height="0.9" rx="0.45" fill="rgba(255,255,255,0.42)"/>`,
    },
  ];

  let startX = 0;
  let startY = 0;
  let tracking = false;
  let pulling = false;
  let pullY = 0;
  let springTimer = null;
  let snapTimer = null;
  let ptrVariantIdx = 0;
  let ptrCycleTimer = null;
  let ptrCycleIntervalMs = 0;

  function renderPtrKindle(idx, mode = 'normal', animateSwap = false) {
    const slot = document.getElementById('ptrKindle');
    if (!slot) return;
    const v = PTR_KINDLE_VARIANTS[((idx % PTR_KINDLE_VARIANTS.length) + PTR_KINDLE_VARIANTS.length) % PTR_KINDLE_VARIANTS.length];
    const doneOverlay = mode === 'done'
      ? `<rect x="${v.screen.x}" y="${v.screen.y}" width="${v.screen.w}" height="${v.screen.h}" rx="${v.screen.rx}" fill="var(--ok)"/>
         <path d="${v.check}" stroke="#ffffff" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" fill="none"/>`
      : '';
    slot.innerHTML = `<svg class="ptr-kindle-svg" viewBox="0 0 24 24" data-variant="${v.id}" aria-hidden="true">${v.body}${doneOverlay}</svg>`;
    if (animateSwap) {
      slot.classList.remove('is-swap');
      void slot.offsetWidth;
      slot.classList.add('is-swap');
    } else {
      slot.classList.remove('is-swap');
    }
  }

  function startPtrCycle(intervalMs) {
    const reduced = window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    const effective = reduced ? 650 : intervalMs;
    if (ptrCycleTimer && ptrCycleIntervalMs === effective) return;
    stopPtrCycle();
    ptrCycleIntervalMs = effective;
    ptrCycleTimer = setInterval(() => {
      const bg = document.getElementById('ptrBg');
      if (bg && bg.classList.contains('is-done')) return;
      ptrVariantIdx = (ptrVariantIdx + 1) % PTR_KINDLE_VARIANTS.length;
      renderPtrKindle(ptrVariantIdx, 'normal', !reduced);
    }, effective);
  }

  function stopPtrCycle() {
    if (ptrCycleTimer) {
      clearInterval(ptrCycleTimer);
      ptrCycleTimer = null;
    }
    ptrCycleIntervalMs = 0;
  }

  renderPtrKindle(ptrVariantIdx, 'normal', false);

  function pullBlocked() {
    return useBookcaseView() || S.isBusy || S.restarting || document.hidden ||
      document.documentElement.classList.contains('is-modal-open') ||
      !!document.querySelector('.modal-backdrop.is-open, .popover.is-open, .auth-gate.is-open, .wp-lightbox.is-open');
  }

  function syncPtrPosition() {
    const bg = document.getElementById('ptrBg');
    const views = document.querySelector('main.views');
    if (!bg || !views) return;
    bg.style.top = `${views.offsetTop}px`;
  }
  window._syncPtrPosition = syncPtrPosition;
  window.addEventListener('resize', syncPtrPosition, { passive: true });

  function canStartPull(target) {
    if (S.pullRefreshing || pullBlocked()) return false;
    if (target && target.closest && target.closest('.nav-wrap, .topbar')) return false;
    let el = target && target.nodeType === 1 ? target : (target ? target.parentElement : null);
    while (el && el !== document.body && el !== document.documentElement) {
      if (el.scrollTop > 1 && el.scrollHeight > el.clientHeight + 1) {
        return false;
      }
      el = el.parentElement;
    }
    if ((window.scrollY || document.documentElement.scrollTop || 0) > 1) return false;
    return true;
  }

  function applyPullVisual(y, isRefreshingState) {
    const shell = document.querySelector('.shell');
    const views = document.querySelector('main.views');
    const bg = document.getElementById('ptrBg');
    const txt = document.getElementById('ptrText');
    if (!shell || !views || !bg) return;
    syncPtrPosition();
    const doneState = bg.classList.contains('is-done');

    const yPx = y > 0.5 ? `${y.toFixed(1)}px` : '0px';
    shell.style.setProperty('--ptr-y', yPx);
    views.style.transform = y > 0.5 ? `translate3d(0, ${yPx}, 0)` : '';
    shell.classList.toggle('is-pulling', y > 0.5 && !isRefreshingState);
    shell.classList.toggle('is-ptr-refreshing', !!isRefreshingState);

    const progress = Math.max(0, Math.min(1, y / THRESHOLD));
    bg.style.opacity = y > 2 ? String(Math.min(1, progress * 1.15)) : '0';
    bg.classList.toggle('is-ready', !isRefreshingState && y >= THRESHOLD);
    bg.classList.toggle('is-refreshing', !!isRefreshingState);
    bg.classList.toggle('is-wobbling', y > 4 && !doneState);

    if (!doneState) {
      if (isRefreshingState) {
        startPtrCycle(320);
      } else if (y > 4) {
        startPtrCycle(y >= THRESHOLD ? 320 : 380);
      } else {
        stopPtrCycle();
      }
    }
    if (txt && !doneState) {
      if (isRefreshingState) {
        txt.textContent = '正在刷新';
      } else if (y >= THRESHOLD) {
        txt.textContent = '松手刷新';
      } else {
        txt.textContent = '下拉刷新';
      }
    }
  }

  function springBack() {
    const shell = document.querySelector('.shell');
    const bg = document.getElementById('ptrBg');
    stopPtrCycle();
    if (!shell) return;
    clearTimeout(springTimer);
    clearTimeout(snapTimer);
    shell.classList.remove('is-ptr-snap');
    shell.classList.add('is-ptr-spring');
    applyPullVisual(0, false);
    if (bg) {
      bg.classList.remove('is-wobbling');
      bg.style.opacity = '0';
    }
    springTimer = setTimeout(() => {
      shell.classList.remove('is-ptr-spring');
      shell.style.removeProperty('--ptr-y');
    }, 300);
  }

  function refreshVisibleTab() {
    if (S.tab === 0) return [loadReadingStats(true)];
    if (S.tab === 1) {
      const tasks = [loadBooks()];
      if (S.shelfMode === 'notes' && typeof loadAllNotesHub === 'function') tasks.push(loadAllNotesHub(true));
      return tasks;
    }
    if (S.tab === 2) {
      if (typeof ZL !== 'undefined' && ZL.engine === 'webdav' && typeof loadWebdavStatus === 'function') {
        return [loadWebdavStatus(true)];
      }
      return [loadSources(false)];
    }
    if (S.mgmtTab === 'files') return [loadFilesDir(S.filesPath || '', true)];
    if (S.mgmtTab === 'wallpaper') return [loadWallpapers()];
    return [loadSecuritySettings(), loadSyncPanel(false), loadWebdavConfig(), ...loadSettingsRows(true)];
  }

  async function runRefreshAction() {
    const startAt = Date.now();
    const wasOnline = !!S.online;
    let message = '刷新失败';
    let success = false;
    let timer;
    const statusDeadline = new Promise(resolve => { timer = setTimeout(() => resolve(null), 4200); });
    try {
      const status = await Promise.race([wasOnline ? refreshStatus(3500) : retryConnection(), statusDeadline]);
      clearTimeout(timer);
      timer = null;
      if (status === null) { message = '刷新超时'; return; }
      if (!status || !S.authenticated) {
        if (!S.online) message = '仍未连上 Kindle';
        return;
      }
      // Compare against the HTML we loaded, not S.status, which polling can overwrite.
      const page = document.documentElement.dataset;
      if ((page.uiHash && status.uiHash && page.uiHash !== status.uiHash) ||
          (page.boxVersion && status.version && page.boxVersion !== status.version)) {
        if (pullBlocked()) {
          message = '操作完成后请再次下拉';
        } else {
          message = '正在更新页面…';
          location.reload();
        }
        return;
      }
      const tabDeadline = new Promise(resolve => { timer = setTimeout(() => resolve(null), 5500); });
      const results = await Promise.race([Promise.allSettled(refreshVisibleTab()), tabDeadline]);
      if (results === null) { message = '刷新超时'; return; }
      success = results.every(r => r.status === 'fulfilled' && r.value) && S.authenticated && S.online;
      message = success ? '刷新成功' : '部分数据未刷新';
    } catch (_) {
      message = '刷新失败';
    } finally {
      clearTimeout(timer);
      const elapsed = Date.now() - startAt;
      const wait = Math.max(0, 480 - elapsed);
      setTimeout(() => {
        stopPtrCycle();
        const bg = document.getElementById('ptrBg');
        const txt = document.getElementById('ptrText');
        if (bg) {
          bg.classList.remove('is-refreshing', 'is-wobbling');
          bg.classList.toggle('is-done', success);
        }
        if (success) renderPtrKindle(ptrVariantIdx, 'done', false);
        if (txt) txt.textContent = message;
        setTimeout(() => {
          S.pullRefreshing = false;
          springBack();
          setTimeout(() => {
            if (bg) bg.classList.remove('is-done');
            renderPtrKindle(ptrVariantIdx, 'normal', false);
          }, 320);
        }, 650);
      }, wait);
    }
  }

  document.addEventListener('touchstart', (e) => {
    if (!e.touches || e.touches.length !== 1) return;
    if (!canStartPull(e.target)) {
      tracking = false;
      return;
    }
    startX = e.touches[0].clientX;
    startY = e.touches[0].clientY;
    tracking = true;
    pulling = false;
    pullY = 0;
    const shell = document.querySelector('.shell');
    clearTimeout(springTimer);
    clearTimeout(snapTimer);
    syncPtrPosition();
    if (shell) shell.classList.remove('is-ptr-spring', 'is-ptr-snap');
  }, { passive: true });

  document.addEventListener('touchmove', (e) => {
    if (!tracking || S.pullRefreshing || !e.touches || e.touches.length !== 1) return;
    const dx = e.touches[0].clientX - startX;
    const dy = e.touches[0].clientY - startY;
    if (!pulling) {
      if (dy < 0 || Math.abs(dx) > Math.abs(dy)) {
        tracking = false;
        return;
      }
      if (dy > 8 && Math.abs(dy) > Math.abs(dx) * 1.25) {
        if (!canStartPull(e.target)) {
          tracking = false;
          return;
        }
        pulling = true;
      } else {
        return;
      }
    }
    e.preventDefault();
    const effective = Math.max(0, dy - 8);
    pullY = Math.min(MAX_PULL, effective * 0.48);
    applyPullVisual(pullY, false);
  }, { passive: false });

  function finishTouch() {
    if (!tracking) return;
    tracking = false;
    if (!pulling) return;
    pulling = false;
    if (pullY >= THRESHOLD) {
      S.pullRefreshing = true;
      const shell = document.querySelector('.shell');
      clearTimeout(snapTimer);
      if (shell) {
        shell.classList.remove('is-ptr-spring');
        shell.classList.add('is-ptr-snap');
      }
      applyPullVisual(HOLD_Y, true);
      snapTimer = setTimeout(() => {
        if (shell) shell.classList.remove('is-ptr-snap');
      }, 260);
      runRefreshAction();
    } else {
      springBack();
    }
  }

  document.addEventListener('touchend', finishTouch, { passive: true });
  document.addEventListener('touchcancel', finishTouch, { passive: true });
})();

/* Horizontal Swipe Switching for Shelf (Books/Notes) & Device Sub-Tabs */
(function initSubTabSwipe() {
  const MGMT_KEYS = ['wallpaper', 'files', 'settings'];
  let active = false;
  let lock = '';
  let startX = 0;
  let startY = 0;
  let startT = 0;
  let lastDx = 0;
  let lastOffset = 0;
  let tab = -1;
  let curIdx = 0;
  let maxIdx = 0;
  let paneEl = null;

  function swipeBlocked() {
    return S.pullRefreshing || S.isBusy || S.restarting || document.hidden ||
      document.documentElement.classList.contains('is-modal-open') ||
      !!document.querySelector('.modal-backdrop.is-open, .popover.is-open, .auth-gate.is-open, .wp-lightbox.is-open, .csel.is-open');
  }

  function hasHorizScroller(target, boundary) {
    let el = target && target.nodeType === 1 ? target : target?.parentElement;
    while (el && el !== boundary && el !== document.body) {
      const ox = getComputedStyle(el).overflowX;
      if ((ox === 'auto' || ox === 'scroll') && el.scrollWidth > el.clientWidth + 2) return true;
      el = el.parentElement;
    }
    return false;
  }

  function shouldIgnoreTarget(target, curTab) {
    if (!target?.closest) return false;
    if (target.closest('input, textarea, select, [contenteditable], .nav-wrap, .topbar, .shelf-batch-actions, .csel-menu, [data-no-swipe]')) return true;
    if (curTab === 1) {
      if (useBookcaseView() || S.shelfMultiMode) return true;
      if (target.closest('#shelfModeSeg')) return true;
      return hasHorizScroller(target, document.getElementById('view1'));
    }
    if (curTab === 3) {
      if (target.closest('#wpDeviceStage, #wpAppearanceBar, #wpModePillBar, .wp-filmstrip, #fmCrumb, #deviceCard, #mgmtTabSeg')) return true;
      return hasHorizScroller(target, document.getElementById('view3'));
    }
    return true;
  }

  function getActivePane(curTab) {
    if (curTab === 1) return document.getElementById(S.shelfMode === 'notes' ? 'shelfNotesPane' : 'shelfBooksPane');
    if (curTab === 3) return document.getElementById('mgmtPane_' + S.mgmtTab);
    return null;
  }

  document.addEventListener('touchstart', (e) => {
    active = false;
    lock = '';
    lastDx = 0;
    lastOffset = 0;
    paneEl = null;
    if (!e.touches || e.touches.length !== 1) return;
    if ((S.tab !== 1 && S.tab !== 3) || swipeBlocked()) return;
    if (shouldIgnoreTarget(e.target, S.tab)) return;
    const viewEl = document.getElementById(S.tab === 1 ? 'view1' : 'view3');
    if (!viewEl?.contains(e.target)) return;
    tab = S.tab;
    if (tab === 1) {
      curIdx = S.shelfMode === 'notes' ? 1 : 0;
      maxIdx = 1;
    } else {
      curIdx = Math.max(0, MGMT_KEYS.indexOf(S.mgmtTab));
      maxIdx = MGMT_KEYS.length - 1;
    }
    paneEl = getActivePane(tab);
    if (!paneEl) return;
    startX = e.touches[0].clientX;
    startY = e.touches[0].clientY;
    startT = Date.now();
    active = true;
  }, { passive: true });

  document.addEventListener('touchmove', (e) => {
    if (!active || !e.touches || e.touches.length !== 1) return;
    const dx = e.touches[0].clientX - startX;
    const dy = e.touches[0].clientY - startY;
    if (!lock) {
      if (Math.hypot(dx, dy) < 10) return;
      if (Math.abs(dx) > Math.abs(dy) * 1.35) {
        if (swipeBlocked()) { active = false; return; }
        lock = 'h';
      } else {
        lock = 'v';
        active = false;
        return;
      }
    }
    if (lock !== 'h') return;
    e.preventDefault();
    lastDx = dx;
    if (navReducedMotion.matches || !paneEl) return;
    const step = dx < 0 ? 1 : -1;
    const hasNeighbor = curIdx + step >= 0 && curIdx + step <= maxIdx;
    lastOffset = hasNeighbor
      ? Math.max(-36, Math.min(36, dx * 0.22))
      : Math.max(-14, Math.min(14, dx * 0.08));
    paneEl.style.transform = `translate3d(${lastOffset.toFixed(1)}px, 0, 0)`;
    paneEl.style.opacity = hasNeighbor ? String((1 - Math.min(0.18, Math.abs(lastOffset) / 180)).toFixed(3)) : '1';
  }, { passive: false });

  function finishSwipe(cancelled) {
    if (!active) return;
    const wasH = lock === 'h';
    const dx = lastDx;
    const off = lastOffset;
    const el = paneEl;
    const curTab = tab;
    const idx = curIdx;
    const max = maxIdx;
    const elapsed = Date.now() - startT;
    active = false;
    lock = '';
    paneEl = null;
    if (!wasH || !el) return;
    el.style.transform = '';
    el.style.opacity = '';
    const step = dx < 0 ? 1 : -1;
    const nextIdx = idx + step;
    const hasNeighbor = nextIdx >= 0 && nextIdx <= max;
    const triggered = !cancelled && hasNeighbor &&
      (Math.abs(dx) >= 48 || (Math.abs(dx) >= 28 && elapsed < 260));
    if (triggered && S.tab === curTab && !swipeBlocked()) {
      if (curTab === 1) switchShelfMode(nextIdx === 1 ? 'notes' : 'books', { animate: true });
      else if (curTab === 3) setMgmtTab(MGMT_KEYS[nextIdx], nextIdx);
      return;
    }
    if (!navReducedMotion.matches && Math.abs(off) > 1 && el.animate) {
      el.animate([
        { transform: `translate3d(${off.toFixed(1)}px, 0, 0)`, opacity: el.style.opacity || 1 },
        { transform: 'translate3d(0, 0, 0)', opacity: 1 }
      ], { duration: 180, easing: 'cubic-bezier(.22,.75,.25,1)' });
    }
  }

  document.addEventListener('touchend', () => finishSwipe(false), { passive: true });
  document.addEventListener('touchcancel', () => finishSwipe(true), { passive: true });
})();

/* Batch Update Modal (Multi-Kindle Host Relay) */
function collectBatchDevices() {
  const selfName = getMenuCurrentDeviceName(S.status);
  const selfDev = {
    isSelf: true,
    deviceId: 'self',
    name: selfName,
    version: S.status?.version || '',
    legadoVersion: S.status?.legadoVersion || '',
    legadoRunning: !!(S.status?.legadoRunning),
    needsPin: false,
    peerIdx: -1,
    ip: S.status?.ip || '',
    port: S.status?.port || 9527
  };
  const out = [selfDev];
  (S.syncPeers || []).forEach((p, idx) => {
    if (!p || !p.online) return;
    out.push({
      isSelf: false,
      deviceId: p.deviceId,
      name: p.deviceAlias || p.deviceName || p.modelCode || p.ip,
      version: p.version || '',
      legadoVersion: p.legadoVersion || '',
      legadoRunning: !!p.legadoRunning,
      needsPin: !!p.needsPin,
      peerIdx: idx,
      ip: p.ip || '',
      port: p.port || 9527
    });
  });
  return out;
}

function openBatchUpdateModal() {
  const bu = S.batchUpdate;
  bu.rowStatus = {};
  const devs = collectBatchDevices();
  devs.forEach(d => {
    if (bu.boxSelected[d.deviceId] === undefined) {
      bu.boxSelected[d.deviceId] = !d.needsPin;
    }
    if (bu.legSelected[d.deviceId] === undefined) {
      bu.legSelected[d.deviceId] = !d.needsPin && (!d.legadoRunning || bu.autoStopLegado);
    }
  });
  openModal('batchUpdateModal');
  renderBatchUpdateModal();
  loadSyncPeers(false).then(() => {
    if (document.getElementById('batchUpdateModal')?.classList.contains('is-open')) {
      const freshDevs = collectBatchDevices();
      freshDevs.forEach(d => {
        if (bu.boxSelected[d.deviceId] === undefined) bu.boxSelected[d.deviceId] = !d.needsPin;
        if (bu.legSelected[d.deviceId] === undefined) bu.legSelected[d.deviceId] = !d.needsPin && (!d.legadoRunning || bu.autoStopLegado);
      });
      renderBatchUpdateModal();
    }
  }).catch(() => {});
  checkBatchBoxRelease(false);
  checkBatchLegadoRelease(false);
}

function closeBatchUpdateModal() {
  if (S.batchUpdate?.running) {
    toast('批量更新进行中，请稍候', 'warn');
    return;
  }
  closeModal('batchUpdateModal');
}

function toggleBatchChangelog() {
  S.batchUpdate.changelogOpen = !S.batchUpdate.changelogOpen;
  renderBatchUpdateModal();
}

function toggleBatchLegChangelog() {
  S.batchUpdate.legChangelogOpen = !S.batchUpdate.legChangelogOpen;
  renderBatchUpdateModal();
}

async function checkBatchBoxRelease(force) {
  const bu = S.batchUpdate;
  if (bu.checking) return;
  if (!force && bu.release) {
    renderBatchUpdateModal();
    return;
  }
  bu.checking = true;
  renderBatchUpdateModal();
  try {
    const r = await fetch('/api/self-update/check', { cache: 'no-store' });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json();
    if (!r.ok || !d.ok) throw new Error(d.error || '检查更新失败');
    bu.release = d;
  } catch (e) {
    if (force) toast(e.message || '检查更新失败', 'err');
  } finally {
    bu.checking = false;
    renderBatchUpdateModal();
  }
}

async function checkBatchLegadoRelease(force) {
  const bu = S.batchUpdate;
  if (bu.legChecking) return;
  if (!force && bu.legRelease) {
    renderBatchUpdateModal();
    return;
  }
  bu.legChecking = true;
  renderBatchUpdateModal();
  try {
    const r = await fetch(force ? '/api/legado/remote-check?force=1' : '/api/legado/remote-check', { cache: 'no-store' });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok) throw new Error(d.error || '无法连接 CNB 下载源');
    bu.legRelease = d;
    if (!S.legadoRemote) S.legadoRemote = d;
  } catch (e) {
    bu.legRelease = null;
    if (force) toast((e?.message || '无法连接 CNB 下载源') + '（可使用本地安装包更新）', 'warn');
  } finally {
    bu.legChecking = false;
    renderBatchUpdateModal();
  }
}

function toggleBatchAutoStop() {
  const bu = S.batchUpdate;
  if (bu.running) return;
  bu.autoStopLegado = !bu.autoStopLegado;
  if (!bu.autoStopLegado) {
    collectBatchDevices().forEach(d => {
      if (d.legadoRunning) bu.legSelected[d.deviceId] = false;
    });
  }
  renderBatchUpdateModal();
}

function toggleBatchDevice(scope, devId) {
  const bu = S.batchUpdate;
  if (bu.running) return;
  const devs = collectBatchDevices();
  const d = devs.find(x => x.deviceId === devId);
  if (!d) return;
  if (d.needsPin) {
    openPairPeerModal(d.peerIdx, 'batch');
    return;
  }
  if (scope === 'box') {
    bu.boxSelected[devId] = !bu.boxSelected[devId];
  } else {
    if (d.legadoRunning && !bu.autoStopLegado) {
      toast('请先开启「自动停止运行中的开源阅读」', 'warn');
      return;
    }
    bu.legSelected[devId] = !bu.legSelected[devId];
  }
  renderBatchUpdateModal();
}

function toggleBatchSelectAll(scope) {
  const bu = S.batchUpdate;
  if (bu.running) return;
  const devs = collectBatchDevices();
  if (scope === 'box') {
    const eligible = devs.filter(d => !d.needsPin);
    const allOn = eligible.length > 0 && eligible.every(d => !!bu.boxSelected[d.deviceId]);
    eligible.forEach(d => { bu.boxSelected[d.deviceId] = !allOn; });
  } else {
    const eligible = devs.filter(d => !d.needsPin && (!d.legadoRunning || bu.autoStopLegado));
    const allOn = eligible.length > 0 && eligible.every(d => !!bu.legSelected[d.deviceId]);
    eligible.forEach(d => { bu.legSelected[d.deviceId] = !allOn; });
  }
  renderBatchUpdateModal();
}

function renderBatchUpdateModal() {
  const modal = document.getElementById('batchUpdateModal');
  if (!modal) return;
  const bu = S.batchUpdate;
  const devs = collectBatchDevices();

  const badge = document.getElementById('buReleaseBadge');
  const chToggle = document.getElementById('buChangelogToggle');
  const chBody = document.getElementById('buChangelogBody');
  if (badge) {
    if (bu.checking) {
      badge.textContent = '检查更新…';
      badge.className = 'bu-badge';
    } else if (bu.release?.latestVersion) {
      badge.textContent = `最新 v${bu.release.latestVersion.replace(/^v/i, '')}`;
      badge.className = bu.release.hasUpdate ? 'bu-badge is-info' : 'bu-badge is-ok';
    } else {
      badge.textContent = '未能获取版本';
      badge.className = 'bu-badge is-warn';
    }
  }
  const notes = (bu.release?.releaseNotes || '').trim();
  if (chToggle && chBody) {
    if (notes) {
      chToggle.style.display = '';
      chToggle.textContent = bu.changelogOpen ? '更新日志 ▴' : '更新日志 ▾';
      chBody.style.display = bu.changelogOpen ? '' : 'none';
      chBody.textContent = notes;
    } else {
      chToggle.style.display = 'none';
      chBody.style.display = 'none';
    }
  }

  const legBadge = document.getElementById('buLegReleaseBadge');
  const legChToggle = document.getElementById('buLegChangelogToggle');
  const legChBody = document.getElementById('buLegChangelogBody');
  if (legBadge) {
    if (bu.legChecking) {
      legBadge.textContent = '检查更新…';
      legBadge.className = 'bu-badge';
    } else if (bu.legRelease?.latestVersion) {
      legBadge.textContent = `最新 v${bu.legRelease.latestVersion.replace(/^v/i, '')}`;
      legBadge.className = bu.legRelease.hasUpdate ? 'bu-badge is-info' : 'bu-badge is-ok';
    } else {
      legBadge.textContent = 'CNB 不可达 · 可用本地包';
      legBadge.className = 'bu-badge is-warn';
    }
  }
  const legNotes = (bu.legRelease?.releaseNotes || '').trim();
  if (legChToggle && legChBody) {
    if (legNotes) {
      legChToggle.style.display = '';
      legChToggle.textContent = bu.legChangelogOpen ? '更新日志 ▴' : '更新日志 ▾';
      legChBody.style.display = bu.legChangelogOpen ? '' : 'none';
      legChBody.textContent = legNotes;
    } else {
      legChToggle.style.display = 'none';
      legChBody.style.display = 'none';
    }
  }

  const sw = document.getElementById('buAutoStopSwitch');
  const hint = document.getElementById('buAutoStopHint');
  if (sw) {
    sw.classList.toggle('is-on', !!bu.autoStopLegado);
    sw.setAttribute('aria-checked', bu.autoStopLegado ? 'true' : 'false');
    sw.disabled = !!bu.running;
  }
  if (hint) {
    hint.textContent = bu.autoStopLegado ? '已开启：推送前将先自动退出阅读' : '关闭时将自动跳过正在阅读的机器';
  }

  const checkSvg = '<svg class="ic ic-xs" viewBox="0 0 24 24"><polyline points="20 6 9 17 4 12"/></svg>';
  const renderRows = (scope) => devs.map(d => {
    const map = scope === 'box' ? bu.boxSelected : bu.legSelected;
    const blockedRunning = scope === 'legado' && d.legadoRunning && !bu.autoStopLegado;
    const disabled = d.needsPin || blockedRunning;
    const selected = !disabled && !!map[d.deviceId];
    const st = bu.rowStatus[`${scope}:${d.deviceId}`];
    const verTxt = scope === 'box'
      ? (d.version ? `v${d.version.replace(/^v/i, '')}` : '未知版本')
      : (d.legadoVersion ? `v${d.legadoVersion.replace(/^v/i, '')}` : '未安装');

    let rightHtml = '';
    if (st) {
      const cls = st.state === 'ok' ? 'is-ok' : (st.state === 'err' ? 'is-err' : (st.state === 'run' ? 'is-run' : ''));
      rightHtml = `<span class="bu-status-tag ${cls}" title="${esc(st.text)}">${esc(st.text)}</span>`;
    } else if (d.needsPin) {
      rightHtml = `<button class="bu-chip-btn" type="button" onclick="event.stopPropagation();openPairPeerModal(${d.peerIdx},'batch')">去配对</button>`;
    } else if (blockedRunning) {
      rightHtml = `<span class="bu-status-tag">阅读中跳过</span>`;
    }

    return `<div class="bu-dev-row ${selected ? 'is-selected' : ''} ${disabled ? 'is-disabled' : ''}" onclick="toggleBatchDevice('${scope}','${esc(d.deviceId)}')">
      <div class="bu-dev-l">
        <span class="bu-check">${selected ? checkSvg : ''}</span>
        <div class="bu-dev-meta">
          <div class="bu-dev-name">${esc(d.name)}</div>
          <div class="bu-dev-sub">
            <span>${esc(verTxt)}</span>
            ${d.isSelf ? '<span class="bu-badge">本机</span>' : ''}
            ${scope === 'legado' && d.legadoRunning ? '<span class="bu-badge is-warn">阅读中</span>' : ''}
            ${d.needsPin ? '<span class="bu-badge is-warn">需验证</span>' : ''}
          </div>
        </div>
      </div>
      <div class="bu-dev-r">${rightHtml}</div>
    </div>`;
  }).join('');

  const boxListEl = document.getElementById('buBoxDevList');
  const legListEl = document.getElementById('buLegDevList');
  if (boxListEl) boxListEl.innerHTML = renderRows('box');
  if (legListEl) legListEl.innerHTML = renderRows('legado');

  const boxEligible = devs.filter(d => !d.needsPin);
  const boxChecked = boxEligible.filter(d => !!bu.boxSelected[d.deviceId]);
  const legEligible = devs.filter(d => !d.needsPin && (!d.legadoRunning || bu.autoStopLegado));
  const legChecked = legEligible.filter(d => !!bu.legSelected[d.deviceId]);

  const boxAllBtn = document.getElementById('buBoxSelectAllBtn');
  if (boxAllBtn) {
    boxAllBtn.textContent = (boxEligible.length > 0 && boxChecked.length === boxEligible.length) ? '取消全选' : '全选';
    boxAllBtn.disabled = !!bu.running || boxEligible.length === 0;
  }
  const legAllBtn = document.getElementById('buLegSelectAllBtn');
  if (legAllBtn) {
    legAllBtn.textContent = (legEligible.length > 0 && legChecked.length === legEligible.length) ? '取消全选' : '全选';
    legAllBtn.disabled = !!bu.running || legEligible.length === 0;
  }
  const recheckBtn = document.getElementById('buRecheckBtn');
  if (recheckBtn) recheckBtn.disabled = !!bu.running || !!bu.checking;
  const legRecheckBtn = document.getElementById('buLegRecheckBtn');
  if (legRecheckBtn) legRecheckBtn.disabled = !!bu.running || !!bu.legChecking;

  const boxOnlineBtn = document.getElementById('buBoxOnlineBtn');
  const boxLocalBtn = document.getElementById('buBoxLocalBtn');
  const legOnlineBtn = document.getElementById('buLegOnlineBtn');
  const legLocalBtn = document.getElementById('buLegLocalBtn');
  const closeBtn = document.getElementById('buCloseBtn');

  if (boxOnlineBtn) {
    boxOnlineBtn.disabled = !!bu.running || boxChecked.length === 0 || !bu.release?.downloadUrl;
    boxOnlineBtn.textContent = boxChecked.length > 0 ? `在线更新 (${boxChecked.length} 台)` : '在线更新';
  }
  if (boxLocalBtn) boxLocalBtn.disabled = !!bu.running || boxChecked.length === 0;
  if (legOnlineBtn) {
    legOnlineBtn.disabled = !!bu.running || legChecked.length === 0 || !bu.legRelease?.downloadUrl;
    legOnlineBtn.textContent = legChecked.length > 0 ? `在线更新 (${legChecked.length} 台)` : '在线更新';
  }
  if (legLocalBtn) legLocalBtn.disabled = !!bu.running || legChecked.length === 0;
  if (closeBtn) closeBtn.disabled = !!bu.running;
}

function stageBatchZipFile(file, scope) {
  return new Promise((resolve, reject) => {
    const wrap = document.getElementById(scope === 'box' ? 'buBoxProgWrap' : 'buLegProgWrap');
    const nameEl = document.getElementById(scope === 'box' ? 'buBoxProgName' : 'buLegProgName');
    const pctEl = document.getElementById(scope === 'box' ? 'buBoxProgPct' : 'buLegProgPct');
    const barEl = document.getElementById(scope === 'box' ? 'buBoxProgBar' : 'buLegProgBar');
    if (wrap) wrap.classList.add('is-open');
    if (nameEl) nameEl.textContent = `正在上传 ${file.name} 到宿主…`;
    if (pctEl) pctEl.textContent = '0%';
    if (barEl) barEl.style.width = '0%';

    const xhr = new XMLHttpRequest();
    xhr.open('POST', '/api/batch-update/stage');
    xhr.setRequestHeader('X-Filename', encodeURIComponent(file.name));
    xhr.upload.onprogress = (ev) => {
      if (ev.lengthComputable && ev.total > 0) {
        const pct = Math.min(99, Math.round((ev.loaded * 100) / ev.total));
        if (pctEl) pctEl.textContent = `${pct}%`;
        if (barEl) barEl.style.width = `${pct}%`;
      }
    };
    xhr.onload = () => {
      if (wrap) wrap.classList.remove('is-open');
      let d = {};
      try { d = JSON.parse(xhr.responseText || '{}'); } catch {}
      if (xhr.status === 401) {
        showAuthGate();
        reject(new Error('需要重新验证'));
        return;
      }
      if (xhr.status >= 200 && xhr.status < 300 && d.ok && d.stageId) {
        resolve(d.stageId);
      } else {
        reject(new Error(d.error || '上传安装包失败'));
      }
    };
    xhr.onerror = () => {
      if (wrap) wrap.classList.remove('is-open');
      reject(new Error('上传安装包时网络断开'));
    };
    xhr.send(file);
  });
}

function handleBatchBoxFile(files) {
  const f = files && files[0];
  if (!f) return;
  if (!f.name.toLowerCase().endsWith('.zip')) {
    toast('请选择 .zip 格式的 LegadoBox 安装包', 'warn');
    return;
  }
  runBatchUpdateFlow('box_local', { file: f });
}

function handleBatchLegadoFile(files) {
  const f = files && files[0];
  if (!f) return;
  if (!f.name.toLowerCase().endsWith('.zip')) {
    toast('请选择 .zip 格式的开源阅读安装包', 'warn');
    return;
  }
  runBatchUpdateFlow('legado_local', { file: f });
}

async function runBatchUpdateFlow(kind, opts = {}) {
  const bu = S.batchUpdate;
  if (bu.running) return;
  const scope = (kind === 'legado_local' || kind === 'legado_remote') ? 'legado' : 'box';
  const devs = collectBatchDevices();
  const selMap = scope === 'box' ? bu.boxSelected : bu.legSelected;
  const selected = devs.filter(d => {
    if (d.needsPin) return false;
    if (scope === 'legado' && d.legadoRunning && !bu.autoStopLegado) return false;
    return !!selMap[d.deviceId];
  });
  if (selected.length === 0) {
    toast('请先选择至少一台设备', 'warn');
    return;
  }

  const queue = selected.filter(d => !d.isSelf).concat(selected.filter(d => d.isSelf));
  if (kind === 'box_remote' && !bu.release?.downloadUrl) {
    toast('未获取到在线更新包地址，请先点重检', 'warn');
    return;
  }
  if (kind === 'legado_remote' && !bu.legRelease?.downloadUrl) {
    toast('未获取到 CNB 在线安装包地址，请点重检或使用本地安装包更新', 'warn');
    return;
  }

  bu.running = true;
  queue.forEach(d => {
    bu.rowStatus[`${scope}:${d.deviceId}`] = { state: 'wait', text: '排队中' };
  });
  renderBatchUpdateModal();

  let stageId = '';
  let okCount = 0;
  let failCount = 0;
  let selfRestarting = false;

  try {
    if (kind === 'box_local' || kind === 'legado_local') {
      if (!opts.file) throw new Error('未选择安装包');
      stageId = await stageBatchZipFile(opts.file, scope);
    }

    for (const d of queue) {
      bu.rowStatus[`${scope}:${d.deviceId}`] = {
        state: 'run',
        text: (kind === 'box_remote' || kind === 'legado_remote') ? '下载更新中…' : '推送更新中…'
      };
      renderBatchUpdateModal();

      const payload = {
        kind,
        deviceId: d.deviceId,
        ip: d.ip,
        port: d.port,
        stageId,
        autoStopLegado: !!bu.autoStopLegado
      };
      if (kind === 'box_remote') {
        payload.url = bu.release.downloadUrl;
        payload.sha256 = bu.release.expectedSha256 || '';
      } else if (kind === 'legado_remote') {
        payload.url = bu.legRelease.downloadUrl;
        payload.sha256 = bu.legRelease.expectedSha256 || '';
      }

      try {
        const r = await fetch('/api/batch-update/run', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(payload)
        });
        if (r.status === 401) {
          showAuthGate();
          throw new Error('会话已过期');
        }
        const res = await r.json().catch(() => ({}));
        if (!r.ok || !res.ok) {
          if (res.needsPin && d.peerIdx >= 0 && S.syncPeers?.[d.peerIdx]) {
            S.syncPeers[d.peerIdx].needsPin = true;
          }
          throw new Error(res.error || `更新失败 (${r.status})`);
        }
        okCount++;
        const doneText = d.isSelf && scope === 'box'
          ? '已写入，重启中…'
          : (res.newVersion ? `已更新 v${String(res.newVersion).replace(/^v/i, '')}` : '已完成');
        bu.rowStatus[`${scope}:${d.deviceId}`] = { state: 'ok', text: doneText };
        if (d.isSelf && scope === 'box') {
          selfRestarting = true;
        }
      } catch (err) {
        failCount++;
        bu.rowStatus[`${scope}:${d.deviceId}`] = { state: 'err', text: err.message || '失败' };
      }
      renderBatchUpdateModal();
    }

    if (selfRestarting) {
      toast(`批量更新完成（成功 ${okCount} 台${failCount ? `，失败 ${failCount} 台` : ''}），本机正在重启…`, failCount ? 'warn' : 'ok');
      waitForSelfRestart(S.status?.bootId || '', { forceReload: true, prevVersion: S.status?.version || '' });
    } else if (failCount === 0) {
      toast(`已成功更新 ${okCount} 台 Kindle`, 'ok');
    } else {
      toast(`批量更新完成：成功 ${okCount} 台，失败 ${failCount} 台`, 'warn');
    }
  } catch (e) {
    toast(e.message || '批量更新失败', 'err');
  } finally {
    if (stageId && !selfRestarting) {
      fetch(`/api/batch-update/stage?stageId=${encodeURIComponent(stageId)}`, { method: 'DELETE' }).catch(() => {});
    }
    bu.running = false;
    renderBatchUpdateModal();
    if (!selfRestarting) {
      refreshStatus();
      loadSyncPeers(false).catch(() => {});
    }
  }
}

async function checkNativeMarks(repair) {
  const list = document.getElementById('nativeMarkIssues');
  const retry = document.getElementById('stRecheckBtn');
  if (retry.disabled || S.legadoStorageBusy) return;
  retry.disabled = true;
  list.textContent = '';
  async function submit(payload) {
    const response = await fetch('/api/reader/repair', {
      method: 'POST', headers: {'Content-Type':'application/json'},
      body: JSON.stringify(payload)
    });
    const data = await response.json();
    if (!response.ok || !data.ok) throw new Error(data.error || '检查失败');
    return data;
  }
  try {
    if (repair) {
      retry.textContent = '正在备份并修复…';
      await submit(repair);
      toast('已备份并修复本书标注', 'ok');
    }
    retry.textContent = '正在检查…';
    const {rows} = await submit({});
    if (!rows.length) list.innerHTML = '<div class="sync-box">当前书架未发现异常标注</div>';
    for (const row of rows) {
      const line = document.createElement('div');
      line.className = 'dict-pack-row';
      line.innerHTML = `<div class="dict-pack-info" style="overflow-wrap:anywhere">
        <div class="dict-pack-title">${esc(row.name)}</div>
        <div class="dict-pack-meta">${esc(row.error || row.count + ' 条可修复')}</div></div>`;
      if (row.revision) {
        const fix = document.createElement('button');
        fix.className = 'btn btn-soft btn-sm';
        fix.textContent = '备份并修复';
        fix.onclick = () => openConfirm('修复本书标注', '先保存原件，再按原文补全书签或缩短超限前后文。笔记全文保留。', '修复', false,
          () => checkNativeMarks({id: row.id, revision: row.revision}));
        line.appendChild(fix);
      }
      list.appendChild(line);
    }
  } catch (e) {
    list.innerHTML = `<div class="sync-box">${esc(e.message)}</div>`;
  } finally {
    retry.disabled = false;
    retry.textContent = '重新检查';
  }
}
