/* LegadoBox Self-Update */
function formatReleaseNotes(raw) {
  const lines = String(raw || '').replace(/\r\n/g, '\n').split('\n');
  const inline = (s) => esc(s)
    .replace(/`([^`]+)`/g, '<code>$1</code>')
    .replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>');
  const out = [];
  for (const line of lines) {
    const t = line.trim();
    if (!t) continue;
    let m = t.match(/^#{1,6}\s+(.+)$/);
    if (m) { out.push(`<div class="rn-h">${inline(m[1])}</div>`); continue; }
    m = t.match(/^[-*+]\s+(.+)$/);
    if (m) { out.push(`<div class="rn-li">${inline(m[1])}</div>`); continue; }
    out.push(`<div class="rn-p">${inline(t)}</div>`);
  }
  return out.join('');
}

function availableReleaseVersion(d, installed = true) {
  if (!d?.downloadUrl || (installed && !d.hasUpdate)) return '';
  return String(d.latestVersion || '').trim().replace(/^v/i, '');
}

function renderUpdateActions(prefix, d, installed = true) {
  const next = document.getElementById(prefix + 'NextVer');
  const row = next.closest('.release-row');
  const version = availableReleaseVersion(d, installed);
  const ready = !!version;
  row.classList.toggle('has-update', ready);
  next.hidden = !ready;
  next.textContent = ready ? 'v' + version : '';
  row.querySelector('.release-link').hidden = !installed && !ready;
  row.querySelector('.chip').style.display = installed && d?.latestVersion && !d.hasUpdate ? 'inline-flex' : 'none';
  document.getElementById(prefix + 'CheckBtn').style.display = ready ? 'none' : 'inline-flex';
  document.getElementById(prefix + 'RemoteBtn').style.display = ready ? 'inline-flex' : 'none';
  return version;
}

function applySelfUpdateResult(d, showToast) {
  const navDot = document.getElementById('navUpdateDot');
  const setDot = document.getElementById('settingsTabDot');
  const setBanner = document.getElementById('settingsUpdateBanner');
  const setBannerText = document.getElementById('settingsUpdateBannerText');

  S.selfUpdateInfo = d || null;
  const version = renderUpdateActions('self', d);
  if (navDot) navDot.classList.toggle('is-on', !!version);
  if (setDot) setDot.classList.toggle('is-on', !!version);
  if (setBanner) setBanner.style.display = version ? 'flex' : 'none';
  if (setBannerText && version) setBannerText.textContent = `LegadoBox 有新版本 v${version}`;
  if (!version && showToast && d) toast(d.message || '当前已是最新版本', d.hasUpdate ? 'warn' : 'ok');
}

async function checkSelfUpdate() {
  const checkBtn = document.getElementById('selfCheckBtn');
  const recheckBtn = document.getElementById('selfRecheckBtn');
  const remoteBtn = document.getElementById('selfRemoteBtn');

  S.selfUpdateManualChecking = true;
  checkBtn.disabled = true;
  checkBtn.textContent = remoteBtn.textContent = '检查中…';
  recheckBtn.disabled = true;
  recheckBtn.classList.add('is-spinning');
  remoteBtn.disabled = true;
  try {
    const r = await fetch('/api/self-update/check', { cache: 'no-store' });
    const d = await r.json();
    if (!r.ok || !d.ok) throw new Error(d.error || '检查更新失败');
    applySelfUpdateResult(d, true);
  } catch (e) {
    toast(e.message, 'err');
  } finally {
    S.selfUpdateManualChecking = false;
    checkBtn.disabled = false;
    checkBtn.textContent = '检查更新';
    remoteBtn.textContent = '立即更新';
    recheckBtn.disabled = false;
    recheckBtn.classList.remove('is-spinning');
    remoteBtn.disabled = false;
  }
}

async function runRemoteSelfUpdate() {
  if (S.isBusy || !S.selfUpdateInfo?.downloadUrl) return;
  const info = S.selfUpdateInfo;
  openConfirm('在线更新 LegadoBox', `确定更新到 v${info.latestVersion} 吗？更新后服务会自动重启（约 3~5 秒）。`, '立即更新', false, async () => {
    S.isBusy = true;
    const btn = document.getElementById('selfRemoteBtn');
    const recheckBtn = document.getElementById('selfRecheckBtn');
    const uploadBtn = document.getElementById('selfUploadBtn');
    const wrap = document.getElementById('selfUpProgWrap');
    const track = document.getElementById('selfUpProgTrack');
    btn.disabled = true;
    recheckBtn.disabled = true;
    if (uploadBtn) uploadBtn.disabled = true;
    wrap.classList.add('is-open');
    track.classList.add('is-indeterminate');
    document.getElementById('selfUpProgName').textContent = '正在从加速源下载并校验…';
    document.getElementById('selfUpProgPct').textContent = '进行中';
    try {
      const r = await fetch('/api/self-update/remote', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ url: info.downloadUrl, sha256: info.expectedSha256 || '' })
      });
      const d = await r.json();
      if (!r.ok || !d.ok) throw new Error(d.error || '更新失败');
      toast(d.message || '更新成功，正在重启服务…', 'ok');
      waitForSelfRestart(S.status?.bootId || '', { forceReload: true, prevVersion: S.status?.version || '' });
    } catch (e) {
      toast(e.message, 'err');
      btn.disabled = false;
      recheckBtn.disabled = false;
      if (uploadBtn) uploadBtn.disabled = false;
    } finally {
      S.isBusy = false;
      track.classList.remove('is-indeterminate');
      wrap.classList.remove('is-open');
    }
  });
}

function waitForSelfRestart(prevBootId, opts = {}) {
  stopPolling();
  S.restarting = true;
  connLog('waitForSelfRestart start');
  const prev = prevBootId || S.status?.bootId || '';
  const forceReload = !!opts.forceReload;
  const prevVersion = opts.prevVersion || S.status?.version || '';
  let sawDisconnect = false;
  let tries = 0;
  let cancelled = false;
  document.getElementById('connDot').classList.add('warn');
  document.getElementById('connText').textContent = '重启中';

  const scheduleNext = (delayMs) => {
    if (cancelled) return;
    setTimeout(probeOnce, delayMs);
  };

  const probeOnce = async () => {
    if (cancelled) return;
    tries++;
    if (tries > 60) {
      cancelled = true;
      S.restarting = false;
      toast('重启耗时较长，请稍后手动刷新', 'warn');
      return;
    }
    const ctrl = typeof AbortController === 'function' ? new AbortController() : null;
    const abortTimer = ctrl ? setTimeout(() => ctrl.abort(), 1000) : null;
    try {
      let r = await fetch('/api/health', {
        cache: 'no-store',
        signal: ctrl ? ctrl.signal : undefined
      });
      if (r.status === 404) {
        r = await fetch('/api/status?passive=1', {
          cache: 'no-store',
          signal: ctrl ? ctrl.signal : undefined
        });
      }
      if (r.status === 401) {
        cancelled = true;
        location.reload();
        return;
      }
      if (r.ok) {
        const d = await r.json().catch(() => null);
        if (_pageDeviceId && d?.deviceId && d.deviceId !== _pageDeviceId) {
          cancelled = true;
          S.restarting = false;
          markStatusOffline();
          return;
        }
        const booted = (prev && d?.bootId && d.bootId !== prev) || (sawDisconnect && (!prev || !d?.bootId)) || (!prev && tries >= 3);
        if (booted) {
          cancelled = true;
          const versionChanged = !!(prevVersion && d?.version && d.version !== prevVersion);
          if (forceReload || versionChanged) {
            location.reload();
            return;
          }
          S.restarting = false;
          S.online = true;
          await refreshStatus();
          startPolling();
          toast('服务已重启', 'ok');
          return;
        }
      }
    } catch {
      sawDisconnect = true;
    } finally {
      if (abortTimer) clearTimeout(abortTimer);
    }
    scheduleNext(350);
  };

  scheduleNext(350);
}

function handleSelfUpdateFile(file) {
  if (!file || S.isBusy) return;
  openConfirm('本地更新 LegadoBox', `确定使用「${file.name}」更新 LegadoBox 吗？更新后服务会自动重启（约 2~3 秒）。`, '立即更新', false, async () => {
    S.isBusy = true;
    const uploadBtn = document.getElementById('selfUploadBtn');
    if (uploadBtn) uploadBtn.disabled = true;
    try {
      const d = await xhrPost('/api/self-update', file, 'selfUpProgWrap', 'selfUpProgName', 'selfUpProgPct', 'selfUpProgBar', {
        trackId: 'selfUpProgTrack',
        parsingText: '正在校验并安装更新…'
      });
      toast(d.message || '更新成功，正在重启服务…', 'ok');
      waitForSelfRestart(S.status?.bootId || '', { forceReload: true, prevVersion: S.status?.version || '' });
    } catch (e) {
      toast(e.message, 'err');
      if (uploadBtn) uploadBtn.disabled = false;
    } finally {
      S.isBusy = false;
    }
  });
}

/* Legado Update, Rollback, Wallpapers, Fonts */
function setLegadoUpdateNote(text, kind = '') {
  const el = document.getElementById('upResultNote');
  if (!el) return;
  el.className = 'up-result-note';
  if (!text) {
    el.textContent = '';
    return;
  }
  el.textContent = text;
  el.classList.add('is-open');
  if (kind === 'ok') el.classList.add('is-ok');
  else if (kind === 'err') el.classList.add('is-err');
}
let _legadoUpdateXhr = null;
function cancelLegadoUpdateUpload() {
  if (_legadoUpdateXhr) {
    try { _legadoUpdateXhr.abort(); } catch {}
    _legadoUpdateXhr = null;
  }
}

async function pollLegadoUpdateJob(jobId) {
  const wrap = document.getElementById('upProgWrap');
  const nameEl = document.getElementById('upProgName');
  const pctEl = document.getElementById('upProgPct');
  const barEl = document.getElementById('upProgBar');
  const trackEl = document.getElementById('upProgTrack');
  if (trackEl) trackEl.classList.remove('is-indeterminate');
  if (wrap) wrap.classList.add('is-open');

  let failStreak = 0;
  while (true) {
    const ctrl = typeof AbortController === 'function' ? new AbortController() : null;
    const t = ctrl ? setTimeout(() => ctrl.abort(), 4000) : null;
    try {
      const r = await fetch('/api/update/status', {
        cache: 'no-store',
        signal: ctrl ? ctrl.signal : undefined
      });
      if (r.status === 401) { showAuthGate(); throw new Error('登录状态已过期，请重新验证'); }
      const d = await r.json().catch(() => ({}));
      if (!r.ok || !d.ok) throw new Error(d.error || '查询更新进度失败');
      failStreak = 0;
      const job = d.job;
      if (!job || (jobId && job.id !== jobId)) {
        throw new Error('更新任务状态已重置，请查看当前版本');
      }
      if (nameEl && job.detail) nameEl.textContent = job.detail;
      if (typeof job.progress === 'number') {
        const pct = Math.max(0, Math.min(100, job.progress));
        if (pctEl) pctEl.textContent = `${pct}%`;
        if (barEl) barEl.style.width = `${pct}%`;
      }
      if (job.status === 'done') {
        if (wrap) setTimeout(() => wrap.classList.remove('is-open'), 450);
        return job.result || {};
      }
      if (job.status === 'error') {
        if (wrap) wrap.classList.remove('is-open');
        throw new Error(job.error || job.detail || '更新失败');
      }
    } catch (e) {
      if (e && e.message && (
        e.message.includes('登录状态') || e.message.includes('更新任务') ||
        e.message.includes('校验') || e.message.includes('缺少') ||
        e.message.includes('正在运行') || e.message.includes('失败') ||
        e.message.includes('CNB') || e.message.includes('空间不足') ||
        e.message.includes('超时') || e.message.includes('停滞') ||
        e.message.includes('无数据') || e.message.includes('不支持') ||
        e.message.includes('压缩包')
      )) {
        if (wrap) wrap.classList.remove('is-open');
        throw e;
      }
      failStreak++;
      if (failStreak >= 3) {
        if (wrap) wrap.classList.remove('is-open');
        throw new Error('与 Kindle 失去连接（设备可能已休眠或断网），请唤醒 Kindle 后查看当前版本或重试');
      }
    } finally {
      if (t) clearTimeout(t);
    }
    await new Promise(res => setTimeout(res, 900));
  }
}

function syncLegadoMissingNotice(statusData) {
  const missing = !!(statusData && !String(statusData.legadoVersion || '').trim());
  const banner = document.getElementById('legadoMissingBanner');
  if (banner) banner.style.display = missing ? 'flex' : 'none';
  if (!missing) {
    S.legadoMissingAcknowledged = false;
    closeModal('legadoMissingModal');
    return;
  }
  const authOpen = document.getElementById('authGate')?.classList.contains('is-open');
  if (!authOpen && !S.legadoMissingAcknowledged && !S.legadoUpdating) {
    openModal('legadoMissingModal');
    if (!S.legadoRemote && !S.legadoRemoteChecking && !S.legadoRemoteError) {
      checkLegadoRemoteUpdate(false);
    }
  }
}

function renderLegadoRemoteUI() {
  const d = S.legadoRemote;
  const installed = !S.status || isLegadoInstalled();
  // Local installation can change the current version without a new remote check.
  if (d?.hasUpdate && d.latestVersion && S.status?.legadoVersion &&
      d.latestVersion.replace(/^v/i, '') === S.status.legadoVersion.replace(/^v/i, '')) {
    S.legadoRemote = { ...d, currentVersion: S.status.legadoVersion, installed: true, hasUpdate: false };
  }
  renderUpdateActions('up', S.legadoRemote, installed);
  const error = document.getElementById('upSourceError');
  error.classList.toggle('is-open', !!S.legadoRemoteError);
  if (S.legadoRemoteError) {
    error.textContent = '无法连接 CNB 下载源，可点右侧箭头选择「本地' + (installed ? '更新' : '安装') + '」。';
  }

  const modalOnlineBtn = document.getElementById('legadoMissingOnlineBtn');
  const modalGoBtn = document.getElementById('legadoMissingGoBtn');
  const bannerText = document.getElementById('legadoMissingBannerText');
  if (modalOnlineBtn && modalGoBtn) {
    if (!installed && d && d.downloadUrl) {
      modalOnlineBtn.style.display = 'inline-flex';
      modalOnlineBtn.disabled = !!S.legadoUpdating;
      modalOnlineBtn.textContent = `在线安装 v${String(d.latestVersion || '').replace(/^v/i, '')}`;
      modalGoBtn.classList.add('btn-soft');
      modalGoBtn.textContent = '或本地上传安装包';
    } else {
      modalOnlineBtn.style.display = 'none';
      modalGoBtn.classList.remove('btn-soft');
      modalGoBtn.textContent = '前往设置';
    }
  }
  if (bannerText && !installed) {
    if (d && d.downloadUrl) {
      bannerText.textContent = `未检测到开源阅读，可前往设置一键在线安装 v${String(d.latestVersion || '').replace(/^v/i, '')}`;
    } else if (S.legadoRemoteError) {
      bannerText.textContent = '未检测到开源阅读（CNB 暂不可达），请前往设置上传本地安装包';
    } else {
      bannerText.textContent = '未检测到开源阅读，请准备好安装包后前往设置上传安装';
    }
  }

  syncRunningLockUI(isLegadoLocked());
}

function promptStopLegadoForUpdate() {
  if (typeof closeUpdateMenu === 'function') closeUpdateMenu(false);
  openConfirm(
    '开源阅读运行中',
    '更新前需先退出 Kindle 上的开源阅读，是否现在退出？',
    '退出开源阅读',
    false,
    () => stopLegadoApp()
  );
}

function triggerLegadoLocalUpload() {
  if (isLegadoLocked()) {
    promptStopLegadoForUpdate();
    return;
  }
  if (S.legadoUpdating) return;
  if (typeof closeUpdateMenu === 'function') closeUpdateMenu(false);
  document.getElementById('upInput')?.click();
}

async function checkLegadoRemoteUpdate(force = false) {
  if (force && isLegadoLocked()) {
    promptStopLegadoForUpdate();
    return;
  }
  if (S.legadoRemoteChecking) return;
  if (!force && S.legadoRemote) {
    renderLegadoRemoteUI();
    return;
  }
  S.legadoRemoteChecking = true;
  if (force) S.legadoRemoteError = '';
  renderLegadoRemoteUI();
  try {
    const r = await fetch(force ? '/api/legado/remote-check?force=1' : '/api/legado/remote-check', { cache: 'no-store' });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok) throw new Error(d.error || '无法连接 CNB 下载源');
    S.legadoRemote = d;
    S.legadoRemoteError = '';
    if (force) {
      toast(d.message || '检查完成', d.hasUpdate ? 'warn' : 'ok');
    }
  } catch (e) {
    S.legadoRemote = null;
    S.legadoRemoteError = e?.message || '无法连接 CNB 下载源，请改用本地上传';
    if (force) {
      toast(S.legadoRemoteError, 'warn');
    }
  } finally {
    S.legadoRemoteChecking = false;
    renderLegadoRemoteUI();
  }
}

async function runRemoteLegadoUpdate() {
  if (S.isBusy || S.legadoUpdating || !S.legadoRemote?.downloadUrl) return;
  if (isLegadoLocked()) {
    promptStopLegadoForUpdate();
    return;
  }
  const info = S.legadoRemote;
  const installed = isLegadoInstalled();
  const fmtVer = (v) => (v && v !== 'none' && v !== 'unknown') ? ('v' + String(v).replace(/^v/i, '')) : v;
  const prevVer = (S.status?.legadoVersion || '').trim();
  const wrap = document.getElementById('upProgWrap');
  const nameEl = document.getElementById('upProgName');
  const pctEl = document.getElementById('upProgPct');
  const barEl = document.getElementById('upProgBar');
  const trackEl = document.getElementById('upProgTrack');
  const cancelBtn = document.getElementById('upCancelBtn');

  setLegadoUpdateNote('');
  S.isBusy = true;
  S.legadoUpdating = true;
  syncRunningLockUI(isLegadoLocked());
  if (cancelBtn) cancelBtn.style.display = 'none';
  if (wrap) wrap.classList.add('is-open');
  if (trackEl) trackEl.classList.remove('is-indeterminate');
  if (nameEl) nameEl.textContent = '正在连接 CNB 下载安装包…';
  if (pctEl) pctEl.textContent = '2%';
  if (barEl) barEl.style.width = '2%';

  try {
    const r = await fetch('/api/legado/remote-update?async=1', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        url: info.downloadUrl,
        sha256: info.expectedSha256 || '',
        assetSize: info.assetSize || 0
      })
    });
    if (r.status === 401) { showAuthGate(); throw new Error('登录状态已过期，请重新验证'); }
    const upRes = await r.json().catch(() => ({}));
    if (!r.ok || !upRes.ok) {
      throw new Error(upRes.error || (installed ? '在线更新失败' : '在线安装失败'));
    }
    const d = (upRes && upRes.async && upRes.job)
      ? await pollLegadoUpdateJob(upRes.job.id)
      : upRes;
    const extraNote = Array.isArray(d.newTopDirs) && d.newTopDirs.length
      ? `（含自动同步新增目录：${d.newTopDirs.join('、')}）`
      : '';
    const msg = ((d.oldVersion && d.oldVersion !== 'none')
      ? `更新完成：${fmtVer(d.oldVersion)} → ${fmtVer(d.newVersion)}（旧程序已轻量备份）`
      : `安装完成：${fmtVer(d.newVersion)}`) + extraNote;
    toast(msg, 'ok', 4200);
    setLegadoUpdateNote(msg, 'ok');
    S.legadoRemote = null;
    await refreshStatus();
    checkLegadoRemoteUpdate(false);
  } catch (e) {
    if (wrap) wrap.classList.remove('is-open');
    const errMsg = e?.message || (prevVer ? '在线更新失败' : '在线安装失败');
    toast(errMsg, 'err');
    setLegadoUpdateNote((prevVer ? '更新失败：' : '安装失败：') + errMsg + '（可改用本地上传）', 'err');
  } finally {
    S.legadoUpdating = false;
    S.isBusy = false;
    syncRunningLockUI(isLegadoLocked());
    renderLegadoRemoteUI();
  }
}

function startOnlineLegadoInstallFromModal() {
  if (!S.legadoRemote?.downloadUrl) return;
  S.legadoMissingAcknowledged = true;
  closeModal('legadoMissingModal');
  goToLegadoInstallEntry();
  setTimeout(() => runRemoteLegadoUpdate(), 260);
}

function goToLegadoInstallEntry() {
  switchTab(3);
  if (typeof setMgmtTab === 'function') setMgmtTab('settings', 2);
  setTimeout(() => {
    const el = document.getElementById('sysLegadoItem');
    if (!el) return;
    el.scrollIntoView({ behavior: 'smooth', block: 'center' });
    el.classList.remove('is-highlight-pulse');
    void el.offsetWidth;
    el.classList.add('is-highlight-pulse');
    setTimeout(() => el.classList.remove('is-highlight-pulse'), 2300);
  }, 220);
}

function ackLegadoMissingAndGo() {
  S.legadoMissingAcknowledged = true;
  closeModal('legadoMissingModal');
  goToLegadoInstallEntry();
}

async function handleUpdateFile(files) {
  if (!files?.length || S.isBusy) return;
  if (isLegadoLocked()) {
    toast('开源阅读运行中，请退出后再更新', 'warn');
    document.getElementById('upInput').value = '';
    return;
  }
  const fmtVer = (v) => (v && v !== 'none' && v !== 'unknown') ? ('v' + String(v).replace(/^v/i, '')) : v;
  const prevVer = (S.status?.legadoVersion || '').trim();
  const cancelBtn = document.getElementById('upCancelBtn');
  setLegadoUpdateNote('');
  S.isBusy = true;
  S.legadoUpdating = true;
  syncRunningLockUI(isLegadoLocked());
  try {
    toast('正在上传安装包…');
    if (cancelBtn) cancelBtn.style.display = 'inline-flex';
    const upRes = await xhrPost('/api/update?async=1', files[0], 'upProgWrap', 'upProgName', 'upProgPct', 'upProgBar', {
      trackId: 'upProgTrack',
      keepOpen: true,
      stallMs: 12000,
      parsingText: '正在准备解压安装包…',
      parsingLabel: '准备中…',
      onXhr: (x) => { _legadoUpdateXhr = x; },
      onUploadDone: () => {
        _legadoUpdateXhr = null;
        if (cancelBtn) cancelBtn.style.display = 'none';
      }
    });
    _legadoUpdateXhr = null;
    if (cancelBtn) cancelBtn.style.display = 'none';
    const d = (upRes && upRes.async && upRes.job)
      ? await pollLegadoUpdateJob(upRes.job.id)
      : upRes;
    const extraNote = Array.isArray(d.newTopDirs) && d.newTopDirs.length
      ? `（含自动同步新增目录：${d.newTopDirs.join('、')}）`
      : '';
    const msg = ((d.oldVersion && d.oldVersion !== 'none')
      ? `更新完成：${fmtVer(d.oldVersion)} → ${fmtVer(d.newVersion)}（旧程序已轻量备份）`
      : `安装完成：${fmtVer(d.newVersion)}`) + extraNote;
    toast(msg, 'ok', 4200);
    setLegadoUpdateNote(msg, 'ok');
    await refreshStatus();
  } catch (e) {
    if (e?.message === '网络连接中断') {
      await refreshStatus();
      const curVer = (S.status?.legadoVersion || '').trim();
      if (curVer && curVer !== prevVer) {
        const msg = (prevVer && prevVer !== 'none')
          ? `更新完成：${fmtVer(prevVer)} → ${fmtVer(curVer)}（旧程序已轻量备份）`
          : `安装完成：${fmtVer(curVer)}`;
        toast(msg, 'ok', 4200);
        setLegadoUpdateNote(msg, 'ok');
        return;
      }
    }
    const errMsg = e?.message || (prevVer ? '更新失败' : '安装失败');
    toast(errMsg, errMsg === '已取消上传' ? 'warn' : 'err');
    setLegadoUpdateNote((errMsg === '已取消上传' ? '' : (prevVer ? '更新失败：' : '安装失败：')) + errMsg, errMsg === '已取消上传' ? '' : 'err');
  } finally {
    _legadoUpdateXhr = null;
    if (cancelBtn) cancelBtn.style.display = 'none';
    S.legadoUpdating = false;
    S.isBusy = false;
    document.getElementById('upInput').value = '';
    syncRunningLockUI(isLegadoLocked());
  }
}
function syncLegadoStorageRow() {
  const row = document.getElementById('legadoStorageRow');
  if (!row) return;
  const show = isLegadoVersion070Plus();
  row.style.display = show ? '' : 'none';
  if (show && S.legadoStorage) {
    renderLegadoStorageModal();
  }
}

function showStoragePane(pane) {
  const overview = pane === 'overview';
  const marks = pane === 'marks';
  document.getElementById('stOverview').style.display = overview ? '' : 'none';
  document.getElementById('stCleanup').style.display = pane === 'cleanup' ? '' : 'none';
  document.getElementById('stMarks').style.display = marks ? '' : 'none';
  document.getElementById('stTitle').textContent = overview ? '存储与备份' : marks ? '检查旧标注' : '清理缓存与备份';
  document.getElementById('stBackBtn').style.display = overview ? 'none' : '';
  document.getElementById('legadoStorageChip').style.display = overview ? '' : 'none';
  document.querySelector('#legadoStorageModal .settings-modal-body').scrollTop = 0;
  if (marks) checkNativeMarks();
  if (pane === 'cleanup') renderStorageCleanup();
}

function renderStorageCleanup() {
  const st = S.legadoStorage;
  if (!st?.supported || document.getElementById('stCleanup').style.display === 'none') return;
  const disabled = st.legadoRunning || isLegadoLocked() || S.legadoStorageBusy || st.restorePending;
  function row(id, label, bytes, action, group) {
    const item = document.createElement('div');
    item.className = 'dict-pack-row';
    item.innerHTML = `<div class="dict-pack-info">
      <div class="dict-pack-title">${label}</div>
      <div class="dict-pack-meta">${fmtBytes(bytes || 0)}</div></div>`;
    const button = document.createElement('button');
    button.id = id;
    button.className = 'btn btn-soft btn-sm';
    button.textContent = '清理';
    button.setAttribute('aria-label', '清理' + label);
    button.disabled = !!disabled || (action === 'clear_backup' && !(st.backupClearable ?? st.backupReady));
    button.onclick = () => runLegadoStorageAction(action, group);
    item.appendChild(button);
    return item;
  }
  const cacheRows = document.getElementById('stCacheRows');
  cacheRows.textContent = '';
  cacheRows.append(
    row('stClearCacheBtn', '正文缓存', st.cacheBytes, 'clear_cache'),
    row('stClearMetaBtn', '章节与书源元信息', st.metadataBytes, 'clear_metadata')
  );
  const groups = st.backupGroups;
  const rows = [];
  if (groups) {
    for (const [key, label] of Object.entries({snapshots:'本机备份（含上一份）', copies:'恢复前副本', temporary:'临时快照'})) {
      if (groups[key] == null) continue;
      const id = key === 'snapshots' ? 'stClearBackupBtn' : 'clear-' + key;
      rows.push(row(id, label, groups[key], 'clear_backup', key));
    }
  } else if (st.backupClearable || st.backupReady) {
    rows.push(row('stClearBackupBtn', '本机备份', st.backupBytes, 'clear_backup'));
  }
  const backupRows = document.getElementById('stBackupRows');
  backupRows.textContent = '';
  backupRows.append(...rows);
  document.getElementById('stBackupSection').style.display = rows.length ? '' : 'none';
}

function openLegadoStorageModal() {
  showStoragePane('overview');
  openModal('legadoStorageModal');
  loadLegadoStorage();
}

async function loadLegadoStorage() {
  try {
    const r = await fetch('/api/legado/storage', { cache: 'no-store' });
    if (r.status === 401) { showAuthGate(); return false; }
    const d = await r.json().catch(() => null);
    if (!r.ok || !d?.ok) return false;
    S.legadoStorage = d;
    renderLegadoStorageModal();
    return true;
  } catch { return false; }
}

function formatBackupTimeLabel(ts) {
  const n = Number(ts || 0);
  if (!Number.isFinite(n) || n <= 0) return '';
  const d = new Date(n * 1000);
  const pad = v => String(v).padStart(2, '0');
  return `${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

function renderLegadoStorageModal() {
  const st = S.legadoStorage;
  const sumEl = document.getElementById('legadoStorageSummary');
  if (!st || !st.supported) {
    if (sumEl) sumEl.textContent = '-';
    return;
  }
  const dataBytes = st.dataBytes || 0;
  const backupBytes = st.backupBytes || 0;
  const totalFootprint = dataBytes + backupBytes;
  const dataTxt = fmtBytes(dataBytes);
  const footprintTxt = fmtBytes(totalFootprint);
  if (sumEl) {
    if (st.backupReady) {
      sumEl.textContent = `${footprintTxt} · 已备份`;
    } else if (st.backupClearable) {
      sumEl.textContent = `${footprintTxt} · 未完成备份`;
    } else {
      sumEl.textContent = `${dataTxt} · 未备份`;
    }
  }

  const chip = document.getElementById('legadoStorageChip');
  if (chip) chip.textContent = footprintTxt;

  const running = !!(st.legadoRunning || isLegadoLocked());
  const busy = !!S.legadoStorageBusy;
  const alertEl = document.getElementById('legadoStorageRunningAlert');
  if (alertEl) alertEl.style.display = running ? 'flex' : 'none';

  const statsEl = document.getElementById('legadoStorageStats');
  if (statsEl) {
    const hasBackup = !!(st.backupReady || st.backupClearable);
    const bakLabel = st.backupReady
      ? fmtBytes(backupBytes)
      : (st.backupClearable ? `${fmtBytes(backupBytes)}（未完成）` : '暂无备份');
    const bakTime = hasBackup ? formatBackupTimeLabel(st.backupModTime) : '';
    const bakSub = bakTime ? `<div class="storage-stat-sub">${st.backupSource === "previous" ? "上一份可恢复" : "备份于"} ${esc(bakTime)}</div>` : '';
    statsEl.innerHTML = `
      <div class="storage-stat"><div class="storage-stat-lbl">阅读数据</div><div class="storage-stat-val">${esc(dataTxt)}</div></div>
      <div class="storage-stat"><div class="storage-stat-lbl">正文缓存</div><div class="storage-stat-val">${esc(fmtBytes(st.cacheBytes || 0))}</div></div>
      <div class="storage-stat"><div class="storage-stat-lbl">章节与书源元信息</div><div class="storage-stat-val">${esc(fmtBytes(st.metadataBytes || 0))}</div></div>
      <div class="storage-stat"><div class="storage-stat-lbl">备份及副本合计</div><div class="storage-stat-val">${esc(bakLabel)}</div>${bakSub}</div>`;
  }

  const locked = running || busy || st.restorePending;
  document.getElementById('stBackupBtn').disabled = !!locked;
  document.getElementById('stRestoreBtn').disabled = locked || !st.backupReady;
  document.getElementById('stMarksBtn').disabled = busy;
  renderStorageCleanup();
  const expSec = document.getElementById('legadoExportsSection');
  const expList = document.getElementById('legadoExportsList');
  const exports = Array.isArray(st.exports) ? st.exports : [];
  if (expSec) expSec.style.display = exports.length > 0 ? '' : 'none';
  if (expList && exports.length > 0) {
    expList.innerHTML = exports.map(f => `
      <div class="dict-pack-row">
        <div class="dict-pack-info">
          <div class="dict-pack-title"><span>${esc(f.name)}</span></div>
          <div class="dict-pack-meta">${esc(fmtBytes(f.size || 0))}</div>
        </div>
        <a class="btn btn-soft btn-xs" href="/api/legado/exports/download?file=${encodeURIComponent(f.name)}" download="${esc(f.name)}">下载</a>
      </div>`).join('');
  }
}

function runLegadoStorageAction(action, group) {
  if (S.legadoStorageBusy || isLegadoLocked() || S.legadoStorage?.legadoRunning || S.legadoStorage?.restorePending) return;
  const actionLabels = {
    clear_cache: '正在清理正文缓存…',
    clear_metadata: '正在清理元信息缓存…',
    backup: '正在备份并校验，请勿关机…',
    restore: '正在校验并恢复，请勿关机…',
    clear_backup: '正在清理本机备份…',
  };
  const execAction = async () => {
    S.legadoStorageBusy = true;
    renderLegadoStorageModal();
    const wrap = document.getElementById('legadoStorageProgWrap');
    const track = document.getElementById('legadoStorageProgTrack');
    const nameEl = document.getElementById('legadoStorageProgName');
    const pctEl = document.getElementById('legadoStorageProgPct');
    const barEl = document.getElementById('legadoStorageProgBar');
    const startedAt = Date.now();
    if (wrap && track && nameEl && pctEl && barEl) {
      wrap.classList.add('is-open');
      track.classList.add('is-indeterminate');
      barEl.style.width = '100%';
      nameEl.textContent = actionLabels[action] || '正在处理…';
      pctEl.textContent = '0s';
    }
    const timer = setInterval(() => {
      if (pctEl) pctEl.textContent = `${Math.max(0, Math.floor((Date.now() - startedAt) / 1000))}s`;
    }, 1000);
    try {
      const r = await fetch('/api/legado/storage', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ action, group }),
      });
      if (r.status === 401) { showAuthGate(); return; }
      const d = await r.json().catch(() => ({}));
      if (!r.ok || !d.ok) {
        if (r.status === 409 && d.code === 'legado_running') refreshStatus();
        throw new Error(d.error || '操作失败');
      }
      if (d.storage) S.legadoStorage = d.storage;
      renderLegadoStorageModal();
      toast(d.message || '操作已完成', 'ok');
      refreshStatus();
    } catch (e) {
      toast(e.message || '操作失败', 'err');
    } finally {
      clearInterval(timer);
      S.legadoStorageBusy = false;
      if (track) track.classList.remove('is-indeterminate');
      if (wrap) wrap.classList.remove('is-open');
      renderLegadoStorageModal();
    }
  };

  if (action === 'clear_cache') {
    openConfirm('清理正文缓存', '将删除在线书籍的离线正文、章节目录、简介和书源缓存，并重置下载记录。书架、阅读进度和封面保留。', '清理', true, execAction);
  } else if (action === 'clear_metadata') {
    openConfirm('清理元信息缓存', '将删除章节目录、简介和书源缓存。保留正文和封面。', '清理', true, execAction);
  } else if (action === 'restore') {
    const source = S.legadoStorage?.backupSource === 'previous' ? '上一份备份' : '最新备份';
    openConfirm('恢复本机备份', `确定从本机${source}恢复阅读数据吗？当前未备份的变动将被覆盖。`, '确认恢复', true, execAction);
  } else if (action === 'clear_backup') {
    const target = {snapshots:'本机备份（含上一份，清理后无法从备份恢复）',copies:'历次恢复前保留的原数据副本',temporary:'临时快照'}[group] || '本机备份';
    const title = {copies:'清理恢复前副本', temporary:'清理临时快照'}[group] || '清理本机备份';
    openConfirm(title, '确认删除' + target + '吗？当前阅读数据保留。', '清理', true, execAction);
  } else {
    execAction();
  }
}

function renderWallpaperSettingsUI() {
  if (typeof renderWallpaperShowcase === 'function') {
    renderWallpaperShowcase(false);
  }
}

function renderWallpapersGrid() {
  if (typeof renderWallpaperShowcase === 'function') {
    renderWallpaperShowcase(false);
  }
}

async function loadWallpapers() {
  const r = await fetch('/api/wallpapers', { cache: 'no-store' }).catch(() => null);
  if (!r) return;
  if (r.status === 401) { showAuthGate(); return; }
  const d = await r.json();
  if (!r.ok || !d?.ok) return false;
  S.wallpapers = d.items || [];
  S.wpReceiptAuto = d.receiptAuto || null;
  S.wpCalendarAuto = d.calendarAuto || null;
  S.wpSystemScreensaver = d.systemScreensaver || null;
  if (d.settings && typeof d.settings.mode === 'number') {
    S.wpSettings = {
      mode: d.settings.mode,
      rotate: !!d.settings.rotate,
      name: d.settings.name || '',
    };
  } else {
    S.wpSettings = {
      mode: d.activeName ? 2 : 0,
      rotate: false,
      name: d.activeName || '',
    };
  }
  if (S.wallpapers.length > 0 && S.wpUiTabOverride === 'custom' && S.wpSettings.mode === 2) {
    S.wpUiTabOverride = '';
  }
  if (typeof renderWallpaperShowcase === 'function') {
    renderWallpaperShowcase(false);
  }
  saveUiSnapshotPatch('wallpapers', {
    items: S.wallpapers.slice(0, 24),
    settings: S.wpSettings,
    receiptAuto: S.wpReceiptAuto,
    calendarAuto: S.wpCalendarAuto,
    systemScreensaver: S.wpSystemScreensaver
  });
  return true;
}

function syncRunModePillFromStatus(d) {
  if (!d || typeof d.mode !== 'string') return;
  if (S.status) {
    S.status.mode = d.mode;
    if (typeof d.idleTimeoutSec === 'number') S.status.idleTimeoutSec = d.idleTimeoutSec;
    if (typeof d.idleRemainingSec === 'number') S.status.idleRemainingSec = d.idleRemainingSec;
  }
  const connText = document.getElementById('connText');
  const connBtn = document.getElementById('connBtn');
  if (connText && S.online && S.status) {
    connText.textContent = getTopbarDeviceLabel(S.status);
  }
  if (connBtn && S.status) {
    const modeTip = d.mode === 'daemon' ? '常驻在线' : `约 ${Math.max(1, Math.ceil((d.idleRemainingSec || 0) / 60))} 分钟后休眠`;
    connBtn.title = `${S.status.deviceAlias || S.status.model || S.status.deviceName || 'Kindle'} · ${modeTip}`;
  }
  const badge = document.getElementById('modeMenuBadge');
  if (badge) {
    const isDaemon = d.mode === 'daemon';
    badge.textContent = isDaemon ? '已开' : '已关';
    badge.className = isDaemon ? 'chip sm ok' : 'chip sm';
  }
}

async function patchWallpaperSettings(payload, okMsg, opts = {}) {
  const silent = !!opts.silent;
  const isStale = () => typeof opts.isCurrentGen === 'function' && !opts.isCurrentGen();
  if (!silent && S.wpSaving) return null;
  if (!silent) {
    S.wpSaving = true;
    if (typeof renderWallpaperShowcase === 'function') renderWallpaperShowcase(false);
  }
  try {
    const r = await fetch('/api/wallpapers', {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    });
    if (r.status === 401) { showAuthGate(); return { ok: false, aborted: true }; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok) throw new Error(d.error || '更新壁纸设置失败');
    if (isStale()) return { ok: false, aborted: true };
    if (d.receiptAuto) {
      S.wpReceiptAuto = d.receiptAuto;
    }
    if (d.calendarAuto) {
      S.wpCalendarAuto = d.calendarAuto;
    }
    if (d.settings) {
      S.wpSettings = {
        mode: d.settings.mode,
        rotate: !!d.settings.rotate,
        name: d.settings.name || '',
      };
    }
    S.wpUiTabOverride = '';
    const activeName = (S.wpSettings.mode === 2 ? S.wpSettings.name : '') || d.activeName || '';
    S.wallpapers.forEach(w => {
      w.active = !!activeName && w.name.toLowerCase() === activeName.toLowerCase();
    });
    if (d.status) {
      syncRunModePillFromStatus(d.status);
    }
    if (!silent) {
      if (typeof renderWallpaperShowcase === 'function') renderWallpaperShowcase(true);
      if (S.imgIdx >= 0 && document.getElementById('imgModal')?.classList.contains('is-open')) {
        updateLightboxContent(S.imgIdx);
      }
      if (okMsg) toast(okMsg, 'ok');
    }
    return { ok: true, data: d };
  } catch (e) {
    if (silent) throw e;
    toast(e.message || '更新壁纸设置失败', 'err');
    return { ok: false, error: e };
  } finally {
    if (!silent) {
      S.wpSaving = false;
      if (typeof renderWallpaperShowcase === 'function') renderWallpaperShowcase(false);
    }
  }
}

function setWallpaperMode(mode) {
  const cur = S.wpSettings || { mode: 0, rotate: false, name: '' };
  if (cur.mode === mode) return;
  if (mode === 2 && !S.wallpapers.length) {
    toast('请先上传至少一张自定义壁纸', 'warn');
  }
  const labels = { 0: '已切到系统壁纸，锁屏即生效', 1: '已切到书籍封面，锁屏即生效', 2: '已切到自定义壁纸，锁屏即生效' };
  patchWallpaperSettings({ mode }, labels[mode] || '已更新壁纸模式');
}

function toggleWallpaperRotate() {
  const next = !(S.wpSettings && S.wpSettings.rotate);
  patchWallpaperSettings(
    { mode: 2, rotate: next },
    next ? '已开启每次休眠轮换壁纸' : '已关闭轮换，固定使用当前壁纸'
  );
}

function selectWallpaper(idx) {
  const it = S.wallpapers[idx];
  if (!it) return;
  patchWallpaperSettings(
    { mode: 2, rotate: false, name: it.name },
    '已设为当前休眠壁纸：' + it.name.replace(/\.[^.]+$/, '')
  );
}

function setPreviewImgAsActive() {
  const it = S.wallpapers[S.imgIdx];
  if (!it) return;
  const wasRotate = !!(S.wpSettings && S.wpSettings.mode === 2 && S.wpSettings.rotate);
  const shortName = it.name.replace(/\.[^.]+$/, '');
  patchWallpaperSettings(
    { mode: 2, rotate: false, name: it.name },
    wasRotate ? `已关闭轮换并固定为：${shortName}` : `已设为当前休眠壁纸：${shortName}`
  );
}

function updateLightboxContent(idx) {
  const it = S.wallpapers[idx];
  if (!it) return;
  S.imgIdx = idx;
  const cfg = S.wpSettings || { mode: 0, rotate: false, name: '' };
  const isCurrent = cfg.mode === 2 && !cfg.rotate && (it.active || (cfg.name && it.name.toLowerCase() === cfg.name.toLowerCase()));
  const img = document.getElementById('imgModalEl');
  img.src = '/api/wallpapers/file?name=' + encodeURIComponent(it.name) + '&v=' + encodeURIComponent(it.modTime || it.size || '');
  img.classList.toggle('is-eink', S.imgEink);
  document.getElementById('imgEinkBtn').className = 'btn btn-xs ' + (S.imgEink ? '' : 'btn-soft');
  document.getElementById('imgMetaName').textContent = it.name;
  document.getElementById('imgMetaSize').textContent = fmtBytes(it.size);
  document.getElementById('imgActiveChip').style.display = isCurrent ? 'inline-flex' : 'none';
  const setBtn = document.getElementById('imgSetActiveBtn');
  if (setBtn) {
    setBtn.style.display = isCurrent ? 'none' : 'inline-flex';
    setBtn.textContent = (cfg.mode === 2 && cfg.rotate) ? '固定为此壁纸' : '设为当前壁纸';
  }
  const total = S.wallpapers.length;
  const prevBtn = document.getElementById('imgPrevBtn');
  const nextBtn = document.getElementById('imgNextBtn');
  const ctr = document.getElementById('imgMetaCounter');
  if (prevBtn) prevBtn.style.display = total > 1 ? 'inline-grid' : 'none';
  if (nextBtn) nextBtn.style.display = total > 1 ? 'inline-grid' : 'none';
  if (ctr) {
    if (total > 1) { ctr.style.display = 'inline'; ctr.textContent = `${idx + 1} / ${total}`; }
    else { ctr.style.display = 'none'; }
  }
}
function previewImg(idx) {
  if (!S.wallpapers[idx]) return;
  updateLightboxContent(idx);
  openModal('imgModal');
}
function stepPreviewImg(delta) {
  const total = S.wallpapers.length;
  if (total <= 1) return;
  const next = (S.imgIdx + delta + total) % total;
  updateLightboxContent(next);
}
function toggleImgEink() {
  S.imgEink = !S.imgEink;
  document.getElementById('imgModalEl').classList.toggle('is-eink', S.imgEink);
  document.getElementById('imgEinkBtn').className = 'btn btn-xs ' + (S.imgEink ? '' : 'btn-soft');
}
function deletePreviewImg() {
  const idx = S.imgIdx;
  if (idx < 0) return;
  closeModal('imgModal');
  deleteWallpaper(idx);
}
function parseKindleScreenSize() {
  const raw = S.status?.screen || '';
  const m = raw.match(/(\d+)\s*[xX×]\s*(\d+)/);
  if (m) {
    const w = parseInt(m[1], 10), h = parseInt(m[2], 10);
    if (w >= 400 && h >= 400 && w <= 3000 && h <= 4000) return { w, h };
  }
  return { w: 1072, h: 1448 };
}
function renderWpCropPreview() {
  const file = S.wpPendingFiles[0];
  const canvas = document.getElementById('wpCropCanvas');
  if (!file || !canvas) return;
  const { w, h } = parseKindleScreenSize();
  const prevW = 240;
  const prevH = Math.round(prevW * (h / w));
  const url = URL.createObjectURL(file);
  const img = new Image();
  img.onload = () => {
    drawCroppedImageToCanvas(img, canvas, prevW, prevH, S.wpCropMode);
    URL.revokeObjectURL(url);
  };
  img.onerror = () => URL.revokeObjectURL(url);
  img.src = url;
  canvas.classList.toggle('is-eink', S.wpCropEink);
  document.getElementById('wpCropEinkBtn').className = 'btn btn-xs ' + (S.wpCropEink ? '' : 'btn-soft');
}
function setWpCropMode(mode, idx) {
  S.wpCropMode = mode;
  document.getElementById('wpCropSegInd').style.transform = `translateX(${idx * 100}%)`;
  document.querySelectorAll('#wpCropModeSeg button').forEach((b, i) => b.classList.toggle('active', i === idx));
  renderWpCropPreview();
}
function toggleWpCropEink() {
  S.wpCropEink = !S.wpCropEink;
  document.getElementById('wpCropCanvas')?.classList.toggle('is-eink', S.wpCropEink);
  document.getElementById('wpCropEinkBtn').className = 'btn btn-xs ' + (S.wpCropEink ? '' : 'btn-soft');
}
function closeWpCropModal() {
  S.wpPendingFiles = [];
  document.getElementById('wpInput').value = '';
  closeModal('wpCropModal');
}
function handleWallpaperFiles(files) {
  if (!files?.length || S.isBusy) return;
  S.wpPendingFiles = Array.from(files);
  S.wpCropMode = 'center';
  document.getElementById('wpCropSegInd').style.transform = 'translateX(0%)';
  document.querySelectorAll('#wpCropModeSeg button').forEach((b, i) => b.classList.toggle('active', i === 0));
  const { w, h } = parseKindleScreenSize();
  const n = S.wpPendingFiles.length;
  document.getElementById('wpCropTitle').textContent = n > 1 ? `壁纸裁剪与预览 (共 ${n} 张)` : '壁纸裁剪与预览';
  document.getElementById('wpCropSub').textContent = `目标分辨率 ${w}×${h}` + (n > 1 ? '（将对全部图片应用相同裁切方式）' : '');
  openModal('wpCropModal');
  renderWpCropPreview();
}
async function confirmWallpaperUpload() {
  if (!S.wpPendingFiles.length || S.isBusy) return;
  const files = S.wpPendingFiles.slice();
  const mode = S.wpCropMode;
  closeModal('wpCropModal');
  S.wpPendingFiles = [];

  S.isBusy = true;
  const { w, h } = parseKindleScreenSize();
  let okCount = 0;
  let errCount = 0;
  let lastUploadedName = '';
  try {
    for (let i = 0; i < files.length; i++) {
      const f = files[i];
      const disp = files.length > 1 ? `(${i + 1}/${files.length}) ${f.name}` : f.name;
      try {
        let uploadFile = f;
        const cropped = await cropWallpaperImage(f, w, h, 0.90, mode);
        if (cropped && cropped.blob) {
          const base = (f.name || 'wallpaper').replace(/\.[^.]+$/, '');
          uploadFile = cropped.isPng
            ? new File([cropped.blob], base + '.png', { type: 'image/png' })
            : new File([cropped.blob], base + '.jpg', { type: 'image/jpeg' });
        }
        const uploadUrl = files.length > 1 ? '/api/wallpapers?batch=1' : '/api/wallpapers';
        const upRes = await xhrPost(uploadUrl, uploadFile, 'wpProgWrap', 'wpProgName', 'wpProgPct', 'wpProgBar', { displayName: disp });
        if (upRes && upRes.fileName) lastUploadedName = upRes.fileName;
        okCount++;
      } catch {
        errCount++;
      }
    }
    if (lastUploadedName) {
      S.wpUiTabOverride = '';
      await patchWallpaperSettings({ mode: 2, rotate: false, name: lastUploadedName, disableAuto: true }, '');
    }
    if (okCount > 0 && errCount === 0) toast(`壁纸已适配并设为当前休眠壁纸 (${okCount} 张)`, 'ok');
    else if (okCount > 0) toast(`已上传 ${okCount} 张，${errCount} 张失败`, 'warn');
    else toast('壁纸上传失败', 'err');
    await loadWallpapers();
    refreshStatus();
  } finally {
    S.isBusy = false;
    document.getElementById('wpInput').value = '';
  }
}
function deleteWallpaper(idx) {
  const it = S.wallpapers[idx];
  if (!it) return;
  openConfirm('删除壁纸', `删除自定义壁纸「${it.name}」？`, '删除', true, async () => {
    const r = await fetch('/api/wallpapers?name=' + encodeURIComponent(it.name), { method: 'DELETE' });
    const d = await r.json();
    if (d.ok) {
      if (S.wallpapers.length <= 1) {
        S.wpUiTabOverride = 'custom';
      }
      toast('已删除');
      await loadWallpapers();
      refreshStatus();
    } else toast(d.error || '删除失败', 'err');
  });
}

function fontDisplayInfo(fileName) {
  const dot = fileName.lastIndexOf('.');
  const base = dot > 0 ? fileName.slice(0, dot) : fileName;
  const ext = dot > 0 ? fileName.slice(dot + 1).toUpperCase() : '';
  return { base, ext };
}

const DEFAULT_FONT_SAMPLE = '纵浪大化中，不喜亦不惧。';
function onFontSampleInput(inp) {
  S.fontSampleText = inp.value;
  localStorage.setItem('kd_font_sample', S.fontSampleText);
  const resetBtn = document.getElementById('fontSampleResetBtn');
  if (resetBtn) {
    resetBtn.style.display = S.fontSampleText !== DEFAULT_FONT_SAMPLE ? 'inline-flex' : 'none';
  }
}
function resetFontSample() {
  S.fontSampleText = DEFAULT_FONT_SAMPLE;
  localStorage.setItem('kd_font_sample', S.fontSampleText);
  renderFontsList();
}
function renderFontsList() {
  const box = document.getElementById('fontsList');
  if (!box) return;
  if (!S.fonts.length) { box.innerHTML = '<div class="empty">暂无自定义字体</div>'; return; }
  box.innerHTML = S.fonts.map((it, idx) => {
    const label = it.displayName || fontDisplayInfo(it.name).base;
    const isPrev = S.fontPreviewName === it.name;
    const fam = S.fontLoaded[it.name] || '';
    const isLoading = S.fontLoadingName === it.name && !fam;
    let sampleHtml = '';
    if (isPrev) {
      if (fam) {
        const showReset = S.fontSampleText !== DEFAULT_FONT_SAMPLE;
        sampleHtml = `<div class="font-sample">
          <div class="font-sample-input-row">
            <input class="font-sample-input" style="font-family:'${fam}',sans-serif" value="${esc(S.fontSampleText)}" placeholder="输入自定义测试文字…" oninput="onFontSampleInput(this)">
            <button type="button" class="btn btn-soft btn-xs" id="fontSampleResetBtn" style="display:${showReset ? 'inline-flex' : 'none'};flex-shrink:0" onclick="resetFontSample()">重置</button>
          </div>
          <div class="font-sample-sub" style="font-family:'${fam}',sans-serif">LegadoBox · ABC 0123 · 📖 ✨ 🌙 ☕</div>
        </div>`;
      } else {
        sampleHtml = `<div class="font-sample">
          <div class="font-loading">${isLoading ? '<span class="spin-dot"></span>' : ''}<span>正在加载字体样张（约 ${fmtBytes(it.size)}）…</span></div>
        </div>`;
      }
    }
    const roleLabel = it.roleHint === '正文优先字体'
      ? '正文优先'
      : (it.roleHint === '菜单优先字体' ? '菜单优先' : it.roleHint);
    const roleChip = roleLabel ? `<span class="chip sm">${esc(roleLabel)}</span>` : '';
    const protChip = (it.protected || it.name === 'LXGWWenKai-Regular.ttf') ? '<span class="chip sm warn">启动必需</span>' : '';
    return `<div class="font-row-wrap">
      <div class="list-row font-list-row">
        <div class="font-info">
          <div class="list-name" title="${esc(it.name)}">${esc(label)}</div>
          <div class="font-sub">
            <span class="list-meta">${fmtBytes(it.size)}</span>
            ${roleChip}${protChip}
          </div>
        </div>
        <div class="row-actions">
          <button class="mini-btn" title="样字预览" onclick="previewFont(${idx})">
            <svg class="ic ic-sm" viewBox="0 0 24 24"><path d="M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z"/><circle cx="12" cy="12" r="3"/></svg>
          </button>
          <button class="mini-btn del" title="删除字体" onclick="deleteFont(${idx})"><svg class="ic ic-sm" viewBox="0 0 24 24"><polyline points="3 6 5 6 21 6"/><path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/></svg></button>
        </div>
      </div>${sampleHtml}
    </div>`;
  }).join('');
}

async function previewFont(idx) {
  const it = S.fonts[idx];
  if (!it) return;
  if (S.fontPreviewName === it.name) {
    S.fontPreviewName = null;
    renderFontsList();
    return;
  }
  S.fontPreviewName = it.name;
  if (!S.fontLoaded[it.name]) {
    S.fontLoadingName = it.name;
    renderFontsList();
    try {
      const fam = 'LBF_' + idx + '_' + Date.now();
      const ff = new FontFace(fam, `url(/api/fonts/file?name=${encodeURIComponent(it.name)})`);
      await ff.load();
      document.fonts.add(ff);
      S.fontLoaded[it.name] = fam;
    } catch {
      toast('字体预览加载失败', 'warn');
    } finally {
      if (S.fontLoadingName === it.name) S.fontLoadingName = null;
      if (S.fontPreviewName === it.name) renderFontsList();
    }
  } else {
    renderFontsList();
  }
}

async function loadFonts() {
  const r = await fetch('/api/fonts', { cache: 'no-store' }).catch(() => null);
  if (!r) return;
  if (r.status === 401) { showAuthGate(); return; }
  const d = await r.json();
  if (!r.ok || !d?.ok) return false;
  S.fonts = d.items || [];
  const fc = document.getElementById('fontCount');
  if (fc) fc.textContent = S.fonts.length + ' 个';
  const frs = document.getElementById('fontsRowSummary');
  if (frs) {
    const label = S.fonts.length ? (S.fonts.length + ' 套') : '暂无';
    frs.textContent = label;
    saveUiSnapshotSummary('fonts', label);
  }
  renderFontsList();
  return true;
}
function openFontsModal() {
  openModal('fontsModal');
  loadFonts();
}
async function handleFontFile(files) {
  if (!files?.length || S.isBusy) return;
  const arr = Array.from(files);
  S.isBusy = true;
  let okCount = 0;
  let errMsg = '';
  try {
    for (let i = 0; i < arr.length; i++) {
      const f = arr[i];
      const disp = arr.length > 1 ? `(${i + 1}/${arr.length}) ${f.name}` : f.name;
      try {
        await xhrPost('/api/fonts', f, 'fontProgWrap', 'fontProgName', 'fontProgPct', 'fontProgBar', { displayName: disp });
        okCount++;
      } catch (e) {
        errMsg = e.message;
      }
    }
    if (okCount > 0 && !errMsg) {
      toast(arr.length > 1 ? `已上传 ${okCount} 套字体` : '字体已上传：' + arr[0].name, 'ok');
    } else if (okCount > 0) {
      toast(`已上传 ${okCount} 套字体，部分失败`, 'warn');
    } else if (errMsg) {
      toast(errMsg, 'err');
    }
    loadFonts(); refreshStatus();
  } finally {
    S.isBusy = false;
    document.getElementById('fontInput').value = '';
  }
}
function isLegadoVersion040Plus() {
  const v = String(S.status?.legadoVersion || '').trim().replace(/^v/i, '').split(/[-+ ]/)[0];
  const p = v.split('.').map(n => parseInt(n, 10));
  if (p.length < 2 || Number.isNaN(p[0]) || Number.isNaN(p[1])) return false;
  if (p[0] !== 0) return p[0] > 0;
  return p[1] >= 4;
}
function isLegadoVersion050Plus() {
  const v = String(S.status?.legadoVersion || '').trim().replace(/^v/i, '').split(/[-+ ]/)[0];
  const p = v.split('.').map(n => parseInt(n, 10));
  if (p.length < 2 || Number.isNaN(p[0]) || Number.isNaN(p[1])) return false;
  if (p[0] !== 0) return p[0] > 0;
  return p[1] >= 5;
}
function isLegadoVersion060Plus() {
  const v = String(S.status?.legadoVersion || '').trim().replace(/^v/i, '').split(/[-+ ]/)[0];
  const p = v.split('.').map(n => parseInt(n, 10));
  if (p.length < 2 || Number.isNaN(p[0]) || Number.isNaN(p[1])) return false;
  if (p[0] !== 0) return p[0] > 0;
  return p[1] >= 6;
}
function isLegadoVersion070Plus() {
  const v = String(S.status?.legadoVersion || '').trim().replace(/^v/i, '').split(/[-+ ]/)[0];
  const p = v.split('.').map(n => parseInt(n, 10));
  if (p.length < 2 || Number.isNaN(p[0]) || Number.isNaN(p[1])) return false;
  if (p[0] !== 0) return p[0] > 0;
  return p[1] >= 7;
}

function deleteFont(idx) {
  const it = S.fonts[idx];
  if (!it) return;
  const isProtected = !!(it.protected || it.name === 'LXGWWenKai-Regular.ttf');
  const requireForce = isProtected && isLegadoVersion040Plus();
  const opt = requireForce
    ? { label: '我已知晓删除后开源阅读 0.4.0 将无法启动，仍要强制删除', checked: false }
    : undefined;
  const desc = requireForce
    ? `「${it.displayName || it.name}」是开源阅读 0.4.0 启动必需的默认正文字体，确定要删除吗？`
    : `删除自装字体「${it.displayName || it.name}」？`;
  openConfirm('删除字体', desc, '删除', true, async (forceChecked) => {
    if (requireForce && !forceChecked) {
      toast('请先勾选确认风险后再删除默认正文字体', 'warn');
      return;
    }
    const q = '/api/fonts?name=' + encodeURIComponent(it.name) + (forceChecked ? '&force=1' : '');
    const r = await fetch(q, { method: 'DELETE' });
    const d = await r.json();
    if (d.ok) { toast('已删除'); loadFonts(); refreshStatus(); }
    else toast(d.error || '删除失败', 'err');
  }, opt);
}

/* Kindle Remote Screenshot (Topbar Trigger + Modal) */
let _shotBusy = false;

function canNativeSharePng(blob) {
  if (!blob || typeof navigator === 'undefined') return false;
  if (typeof navigator.share !== 'function' || typeof navigator.canShare !== 'function') return false;
  try {
    const file = new File([blob], 'kindle-screenshot.png', { type: 'image/png' });
    return !!navigator.canShare({ files: [file] });
  } catch {
    return false;
  }
}

async function captureKindleScreenshot() {
  if (!S.online) return;
  if (_shotBusy) return;
  _shotBusy = true;
  openModal('screenshotModal');

  const topBtn = document.getElementById('topScreenshotBtn');
  const retryBtn = document.getElementById('screenshotRetryBtn');
  const saveBtn = document.getElementById('screenshotSaveBtn');
  const shareBtn = document.getElementById('screenshotShareBtn');
  const loadingEl = document.getElementById('screenshotLoading');
  const img = document.getElementById('screenshotImg');
  const metaEl = document.getElementById('screenshotMeta');

  if (topBtn) topBtn.disabled = true;
  if (retryBtn) { retryBtn.disabled = true; retryBtn.textContent = '截图中…'; }
  if (!S.shotBlobUrl) {
    if (saveBtn) saveBtn.disabled = true;
    if (shareBtn) { shareBtn.disabled = true; shareBtn.style.display = 'none'; }
    if (loadingEl) { loadingEl.style.display = 'block'; loadingEl.textContent = '正在截取 Kindle 屏幕…'; }
    if (img) img.style.display = 'none';
    if (metaEl) metaEl.textContent = '正在获取图像…';
  } else if (metaEl) {
    metaEl.textContent = '正在重新截取…';
  }

  try {
    const r = await fetch('/api/screenshot?t=' + Date.now(), { cache: 'no-store' });
    if (r.status === 401) { closeModal('screenshotModal'); showAuthGate(); return; }
    if (!r.ok) {
      let msg = '截取失败';
      try { const j = await r.json(); if (j && j.error) msg = j.error; } catch {}
      throw new Error(msg);
    }
    const blob = await r.blob();
    if (!blob || blob.size === 0) throw new Error('截图数据为空');
    if (S.shotBlobUrl) URL.revokeObjectURL(S.shotBlobUrl);
    S.shotBlob = blob;
    S.shotBlobUrl = URL.createObjectURL(blob);
    const shareOk = canNativeSharePng(blob);
    if (shareBtn) {
      shareBtn.style.display = shareOk ? 'inline-flex' : 'none';
      shareBtn.disabled = !shareOk;
    }
    const nowStr = new Date().toTimeString().slice(0, 8);
    if (img) {
      img.onload = () => {
        if (metaEl) {
          const baseMeta = `${nowStr} · ${img.naturalWidth}×${img.naturalHeight} · ${fmtBytes(blob.size)}`;
          metaEl.textContent = shareOk ? baseMeta : `${baseMeta} · 长按图片可转发`;
        }
      };
      img.src = S.shotBlobUrl;
      img.style.display = 'block';
    }
    if (loadingEl) loadingEl.style.display = 'none';
    if (saveBtn) saveBtn.disabled = false;
  } catch (e) {
    const msg = e.message || '截取失败';
    if (!S.shotBlobUrl && loadingEl) {
      loadingEl.style.display = 'block';
      loadingEl.textContent = msg;
    }
    if (metaEl) metaEl.textContent = msg;
    toast(msg, 'err');
  } finally {
    _shotBusy = false;
    if (topBtn) topBtn.disabled = false;
    if (retryBtn) { retryBtn.disabled = false; retryBtn.textContent = '重新截图'; }
  }
}

async function shareScreenshot() {
  if (!S.shotBlob || !canNativeSharePng(S.shotBlob)) {
    toast('当前环境不支持直接分享，可长按图片转发或保存图片');
    return;
  }
  const ts = new Date().toISOString().replace(/[-:T]/g, '').slice(0, 14);
  const file = new File([S.shotBlob], `kindle-screenshot-${ts}.png`, { type: 'image/png' });
  try {
    await navigator.share({
      files: [file],
      title: 'Kindle 屏幕截图'
    });
  } catch (e) {
    if (e && e.name === 'AbortError') return;
    toast('分享失败，请改用保存图片或长按转发', 'err');
  }
}

function downloadScreenshot() {
  if (!S.shotBlobUrl) return;
  const a = document.createElement('a');
  a.href = S.shotBlobUrl;
  const ts = new Date().toISOString().replace(/[-:T]/g, '').slice(0, 14);
  a.download = `kindle-screenshot-${ts}.png`;
  document.body.appendChild(a);
  a.click();
  a.remove();
}

/* Service Actions */
async function showQrOnKindle() {
  const r = await fetch('/api/show-qr', { method: 'POST' }).catch(() => null);
  if (r && r.status === 401) { showAuthGate(); return; }
  if (r && r.ok) toast('已在 Kindle 屏幕显示二维码', 'ok');
  else toast('触发失败', 'err');
}
async function toggleRunMode() {
  document.getElementById('serviceMenu').classList.remove('is-open');
  const next = S.status?.mode === 'daemon' ? 'manual' : 'daemon';
  const r = await fetch('/api/mode?mode=' + next, { method: 'POST' }).catch(() => null);
  if (r && r.status === 401) { showAuthGate(); return; }
  if (r && r.ok) {
    toast(next === 'daemon' ? '已切换为常驻后台模式' : '已切换为 15 分钟无操作自动关闭', 'ok');
    refreshStatus();
  }
}
function confirmRestart() {
  document.getElementById('serviceMenu').classList.remove('is-open');
  openConfirm('重启服务', '重启约需 2~3 秒，将保持当前运行模式并重新加载最新程序。确定重启吗？', '立即重启', false, async () => {
    const prevBootId = S.status?.bootId || '';
    const prevVersion = S.status?.version || '';
    const r = await fetch('/api/restart', { method: 'POST' }).catch(() => null);
    if (!r) { toast('请求重启失败', 'err'); return; }
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || d.ok === false) { toast(d.error || '重启失败', 'err'); return; }
    toast('正在重启服务…', 'ok');
    waitForSelfRestart(prevBootId, { forceReload: false, prevVersion });
  });
}
function confirmShutdown() {
  document.getElementById('serviceMenu').classList.remove('is-open');
  const defaultAirplane = localStorage.getItem('kd_shutdown_airplane') === '1';
  openConfirm(
    '关闭服务',
    '关闭后需重新在 Kindle 书库点击「开源阅读工具箱」开启。确定关闭吗？',
    '关闭服务',
    true,
    async (airplaneMode) => {
      const enableAirplane = !!airplaneMode;
      localStorage.setItem('kd_shutdown_airplane', enableAirplane ? '1' : '0');
      await fetch('/api/shutdown', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ airplaneMode: enableAirplane })
      }).catch(() => {});
      stopPolling();
      S.online = false;
      syncOfflineLockUI(false);
      toast(enableAirplane ? 'LegadoBox 已关闭，并正在开启飞行模式' : 'LegadoBox 服务已关闭');
      document.getElementById('connDot').classList.add('offline');
      document.getElementById('connText').textContent = '已关闭';
      const banner = document.getElementById('offlineBanner');
      if (banner) {
        document.getElementById('offlineBannerText').textContent = enableAirplane
          ? '服务已关闭并开启飞行模式'
          : '服务已关闭，请在 Kindle 重启';
        banner.classList.add('is-open');
      }
    },
    { label: '同时开启飞行模式（省电）', checked: defaultAirplane }
  );
}
