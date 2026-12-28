/* Button Mapper (BT Manager) Bridge UI */
(() => {
  let _state = null;
  let _loading = false;
  let _busy = false;
  let _customPath = '';

  const el = id => document.getElementById(id);

  function badgeMeta(st) {
    if (!st) return { text: '', cls: 'chip sm', rowCls: 'settings-val', summary: '-' };
    if (st.state === 'active') return { text: '已接入', cls: 'chip sm ok', rowCls: 'chip sm ok', summary: '' };
    if (st.state === 'ready') {
      const unbridged = (st.mappings || []).filter(m => !m.bridged).length;
      if (unbridged > 0) return { text: '可一键接入', cls: 'chip sm info', rowCls: 'chip sm info', summary: '' };
      return { text: '未绑定翻页', cls: 'chip sm', rowCls: 'settings-val', summary: '' };
    }
    return { text: '未检测到', cls: 'chip sm', rowCls: 'settings-val', summary: '' };
  }

  function applyBadge(node, meta, useRowCls = false) {
    if (!node) return;
    if (!meta.text) {
      node.style.display = 'none';
      node.textContent = '';
      node.className = useRowCls ? 'settings-val' : 'chip sm';
      return;
    }
    node.style.display = '';
    node.textContent = meta.text;
    node.className = useRowCls ? (meta.rowCls || meta.cls) : meta.cls;
  }

  function syncRow() {
    const badge = el('btMapperRowBadge');
    const summary = el('btMapperRowSummary');
    if (!_state) {
      applyBadge(badge, { text: '', cls: 'chip sm', rowCls: 'settings-val' }, true);
      if (summary) summary.textContent = '-';
      return;
    }
    const meta = badgeMeta(_state);
    applyBadge(badge, meta, true);
    if (summary) summary.textContent = meta.summary || '';
  }

  function syncBtMapperKeepAliveUI() {
    const bar = el('btMapperKeepAliveBar');
    if (!bar) return;
    const isDaemon = S.status?.mode === 'daemon';
    const autoOn = !!S.legadoAutoStartEnabled;
    const shouldShow = !isDaemon && !autoOn;
    bar.hidden = !shouldShow;
  }

  function dirLabel(dir) {
    return dir === 'prev' ? '上一页' : '下一页';
  }

  function renderManualCommands(st) {
    const nextCmd = st?.nextCmd || 'sh /mnt/us/legado-box/bm.sh next';
    const prevCmd = st?.prevCmd || 'sh /mnt/us/legado-box/bm.sh prev';
    const nextBox = el('btMapperNextCmd');
    const prevBox = el('btMapperPrevCmd');
    if (nextBox) nextBox.textContent = nextCmd;
    if (prevBox) prevBox.textContent = prevCmd;
  }

  function renderBody() {
    const body = el('btMapperBody');
    const chip = el('btMapperModalChip');
    if (!body) return;
    syncBtMapperKeepAliveUI();

    if (_loading && !_state) {
      applyBadge(chip, { text: '检测中', cls: 'chip sm' });
      body.innerHTML = '<div class="bm-card"><div class="bm-muted">正在检测 Kindle 上的 Button Mapper 配置…</div></div>';
      return;
    }

    const st = _state || {
      state: 'missing',
      daemonRunning: false,
      configPath: '',
      mappings: [],
      nextCmd: 'sh /mnt/us/legado-box/bm.sh next',
      prevCmd: 'sh /mnt/us/legado-box/bm.sh prev',
    };
    const meta = badgeMeta(st);
    applyBadge(chip, meta);
    renderManualCommands(st);

    const pathVal = esc(_customPath || st.configPath || '/mnt/us/kindle-button-mapper/config.ini');
    const mappings = Array.isArray(st.mappings) ? st.mappings : [];
    const unbridged = mappings.filter(m => !m.bridged);
    const bridged = mappings.filter(m => m.bridged);
    const errLine = st.error ? `<div class="bm-err">${esc(st.error)}</div>` : '';
    const disabledAttr = _busy ? ' disabled' : '';

    if (st.state === 'active') {
      const rows = mappings.map(m => `
        <div class="bm-map-row is-compact">
          <span class="bm-map-key">${esc(dirLabel(m.direction))}（<code>${esc(m.key)}</code>）</span>
          <code class="bm-code-ok">${esc(m.direction === 'prev' ? 'bm.sh prev' : 'bm.sh next')}</code>
        </div>`).join('');
      body.innerHTML = `
        <div class="bm-card">
          <div class="bm-card-head">
            <span class="bm-title-ok">已接入开源阅读翻页桥接</span>
            <span class="bm-sub">${st.backupExists ? '已备份原配置' : '手动/外部接入'}</span>
          </div>
          <div class="bm-path">${esc(st.configPath || '')}</div>
          <div class="bm-muted">翻页方式：开源阅读内优先翻页键，无翻页键机型自动适配横竖屏点按；原系统与 KOReader 保持原样。</div>
        </div>
        ${rows ? `<div class="bm-list">${rows}</div>` : ''}
        <div class="bm-actions">
          <button type="button" class="btn bm-btn-main" id="btMapperTestBtn"${disabledAttr}>测试下一页</button>
          ${st.backupExists
            ? `<button type="button" class="btn btn-soft bm-btn-danger" id="btMapperRestoreBtn"${disabledAttr}>还原原配置</button>`
            : `<button type="button" class="btn btn-soft" id="btMapperRescanBtn"${disabledAttr}>重新检测</button>`}
        </div>`;
      el('btMapperTestBtn')?.addEventListener('click', runTestTurn);
      el('btMapperRestoreBtn')?.addEventListener('click', confirmRestore);
      el('btMapperRescanBtn')?.addEventListener('click', () => loadBtMapperStatus(true, _customPath));
      return;
    }

    if (st.state === 'ready' && unbridged.length > 0) {
      const rows = unbridged.map(m => `
        <div class="bm-map-row">
          <div class="bm-map-title">${esc(dirLabel(m.direction))} · <code>${esc(m.section)} / ${esc(m.key)}</code></div>
          <div class="bm-map-old">原：${esc(m.current)}</div>
          <div class="bm-map-new">改：${esc(m.target)}</div>
        </div>`).join('');
      body.innerHTML = `
        <div class="bm-card">
          <div class="bm-card-head">
            <span class="bm-title">已检测到 Button Mapper</span>
            <span class="bm-sub ${st.daemonRunning ? 'is-ok' : ''}">${st.daemonRunning ? '进程运行中' : '进程未运行'}</span>
          </div>
          <div class="bm-path">${esc(st.configPath || '')}</div>
          <div class="bm-muted">接入后开源阅读内自动走 Box 翻页，退出开源阅读仍自动回退原系统 / KOReader。</div>
        </div>
        <div class="bm-sec">
          <div class="bm-sec-head">
            <span>将替换的翻页映射（${unbridged.length} 项）</span>
            <span>${bridged.length > 0 ? `已接入 ${bridged.length} 项 · ` : ''}改前自动备份</span>
          </div>
          <div class="bm-list">${rows}</div>
        </div>
        <div class="bm-actions">
          <button type="button" class="btn bm-btn-main" id="btMapperApplyBtn"${disabledAttr}>一键接入开源阅读</button>
          <button type="button" class="btn btn-soft" id="btMapperRescanBtn"${disabledAttr}>重新检测</button>
        </div>`;
      el('btMapperApplyBtn')?.addEventListener('click', () => runAction('apply'));
      el('btMapperRescanBtn')?.addEventListener('click', () => loadBtMapperStatus(true, _customPath));
      return;
    }

    if (st.state === 'ready' && mappings.length === 0) {
      body.innerHTML = `
        <div class="bm-card">
          <div class="bm-card-head">
            <span class="bm-title">已找到配置文件，未匹配到翻页映射</span>
            <span class="bm-sub ${st.daemonRunning ? 'is-ok' : ''}">${st.daemonRunning ? '进程运行中' : '进程未运行'}</span>
          </div>
          <div class="bm-path">${esc(st.configPath || '')}</div>
          <div class="bm-muted">请先在 Button Mapper 中将翻页按键绑定到 auto.sh / kindle.sh 翻页动作，或展开下方「手动配置命令」直接填入。</div>
        </div>
        <div class="bm-field">
          <label class="bm-field-label" for="btMapperPathInput">自定义 config.ini 路径</label>
          <div class="bm-path-row">
            <input id="btMapperPathInput" class="input bm-path-input" type="text" value="${pathVal}" placeholder="/mnt/us/kindle-button-mapper/config.ini" />
            <button type="button" class="btn btn-sm" id="btMapperProbeBtn"${disabledAttr}>检测</button>
          </div>
          ${errLine}
        </div>`;
      bindProbeInput();
      return;
    }

    body.innerHTML = `
      <div class="bm-card">
        <div class="bm-title">未自动检测到 Button Mapper</div>
        <div class="bm-muted">需先在 Kindle 安装 BT Manager（kindle-hid-passthrough）与 Button Mapper。若已安装但目录不同，可在下方指定 <code>config.ini</code> 路径。</div>
      </div>
      <div class="bm-field">
        <label class="bm-field-label" for="btMapperPathInput">自定义 config.ini 路径（可选）</label>
        <div class="bm-path-row">
          <input id="btMapperPathInput" class="input bm-path-input" type="text" value="${pathVal}" placeholder="/mnt/us/kindle-button-mapper/config.ini" />
          <button type="button" class="btn btn-sm" id="btMapperProbeBtn"${disabledAttr}>检测</button>
        </div>
        ${errLine}
      </div>`;
    bindProbeInput();
  }

  function bindProbeInput() {
    const input = el('btMapperPathInput');
    const btn = el('btMapperProbeBtn');
    const submit = () => {
      const val = (input?.value || '').trim();
      _customPath = val;
      loadBtMapperStatus(true, val);
    };
    btn?.addEventListener('click', submit);
    input?.addEventListener('keydown', e => {
      if (e.key === 'Enter') {
        e.preventDefault();
        submit();
      }
    });
  }

  async function loadBtMapperStatus(force = false, customPath = '') {
    if (_loading && !force) return _state;
    _loading = true;
    if (el('btMapperModal')?.classList.contains('is-open') && !_state) renderBody();
    try {
      const qs = customPath ? '?path=' + encodeURIComponent(customPath) : '';
      const r = await fetch('/api/device/button-mapper' + qs, { cache: 'no-store' });
      if (r.status === 401) {
        showAuthGate();
        return null;
      }
      const d = await r.json().catch(() => ({}));
      if (d && (d.state || d.ok)) {
        _state = d;
        if (customPath) _customPath = customPath;
        else if (d.configPath) _customPath = d.configPath;
        syncRow();
        if (el('btMapperModal')?.classList.contains('is-open')) renderBody();
      }
      return _state;
    } catch {
      return null;
    } finally {
      _loading = false;
    }
  }

  async function runAction(action) {
    if (_busy) return;
    _busy = true;
    renderBody();
    try {
      const path = (_customPath || _state?.configPath || '').trim();
      const r = await fetch('/api/device/button-mapper', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ action, path }),
      });
      if (r.status === 401) {
        showAuthGate();
        return;
      }
      const d = await r.json().catch(() => ({}));
      if (d && d.state) {
        _state = d;
        if (d.configPath) _customPath = d.configPath;
        syncRow();
      }
      if (!r.ok || d.ok === false) {
        toast(d.error || '操作失败', 'err');
      } else {
        toast(d.message || '操作已完成', 'ok');
      }
    } catch (e) {
      toast(e.message || '网络请求失败', 'err');
    } finally {
      _busy = false;
      renderBody();
    }
  }

  async function runTestTurn() {
    if (_busy) return;
    _busy = true;
    renderBody();
    try {
      const r = await fetch('/api/device/button-mapper', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ action: 'test' }),
      });
      if (r.status === 401) {
        showAuthGate();
        return;
      }
      const d = await r.json().catch(() => ({}));
      if (!r.ok || d.ok === false) {
        toast(d.error || '测试翻页失败', 'warn');
      } else {
        toast(d.message || '已发送一次「下一页」测试指令', 'ok');
      }
    } catch (e) {
      toast(e.message || '网络请求失败', 'err');
    } finally {
      _busy = false;
      renderBody();
    }
  }

  function confirmRestore() {
    openConfirm(
      '还原原配置',
      '将从备份文件恢复 Button Mapper 原有的 config.ini，并热重载守护进程。确定还原吗？',
      '还原原配置',
      true,
      () => runAction('restore')
    );
  }

  async function enableAutoStartFromModal() {
    const btn = el('btMapperKeepAliveBtn');
    if (btn) btn.disabled = true;
    try {
      if (typeof toggleLegadoAutoStart === 'function') {
        await toggleLegadoAutoStart(false);
      }
    } finally {
      if (btn) btn.disabled = false;
      syncBtMapperKeepAliveUI();
    }
  }

  function openBtMapperModal() {
    renderBody();
    openModal('btMapperModal');
    if (!S.legadoAutoStartLoaded && typeof loadLegadoAutoStart === 'function') {
      loadLegadoAutoStart().then(() => syncBtMapperKeepAliveUI());
    }
    loadBtMapperStatus(true, '');
  }

  document.addEventListener('DOMContentLoaded', () => {
    el('btMapperKeepAliveBtn')?.addEventListener('click', enableAutoStartFromModal);
    el('btMapperCopyNextBtn')?.addEventListener('click', () => {
      copyText(_state?.nextCmd || 'sh /mnt/us/legado-box/bm.sh next', '已复制下一页命令');
    });
    el('btMapperCopyPrevBtn')?.addEventListener('click', () => {
      copyText(_state?.prevCmd || 'sh /mnt/us/legado-box/bm.sh prev', '已复制上一页命令');
    });
  });

  window.loadBtMapperStatus = loadBtMapperStatus;
  window.openBtMapperModal = openBtMapperModal;
  window.syncBtMapperKeepAliveUI = syncBtMapperKeepAliveUI;
})();
