(() => {
  const trigger = document.querySelector('#simOpen');
  const dialog = document.createElement('dialog');
  dialog.id = 'simPanel';
  dialog.setAttribute('aria-labelledby', 'simTitle');
  const updates = `
    <option value="long">有新版 · 长日志</option>
    <option value="update">有新版 · 短日志</option>
    <option value="empty">有新版 · 无日志</option>
    <option value="latest">已是最新</option>
    <option value="installed">模拟更新后</option>`;
  dialog.innerHTML = `
    <header><h2 id="simTitle">Mac 模拟器</h2>
      <button id="simClose" aria-label="关闭模拟器面板">×</button></header>
    <p id="simError" role="alert" hidden></p>
    <form id="simForm">
      <div class="simScroll">
        <div class="simGrid">
          <label>模拟机型<select name="model">
            <option value="KT6">KT6</option><option value="PW5">KPW5</option>
            <option value="PW6">KPW6</option><option value="KOA3">Oasis 3</option>
          </select></label>
          <label>书架<select name="books"><option value="0">空书架</option><option value="8">8 本书</option><option value="60">60 本书</option></select></label>
          <label>电量 <output></output><input type="range" min="0" max="100" name="battery"></label>
          <label>剩余空间 <output></output><input type="range" min="0" max="16" name="free"></label>
          <label>开源阅读<select name="reader">
            <option value="stopped">已停止</option><option value="running">运行中</option><option value="missing">未安装</option>
          </select></label>
          <label>网络与故障<select name="network">
            <option value="online">正常</option><option value="slow">慢速 · 1.2 秒</option>
            <option value="offline">设备离线</option><option value="error">更新源异常</option><option value="fail">安装失败</option>
          </select></label>
        </div>
        <div class="simLine"><b>版本与更新</b><label><input type="checkbox" name="testBuild"> Box 测试包</label></div>
        <div class="simGrid">
          <label>LegadoBox<select name="boxUpdate">${updates}</select></label>
          <label>开源阅读<select name="readerUpdate">${updates}</select></label>
        </div>
        <p>仅操作临时数据。切换书架数量会重建书架。</p>
        <div class="simLine" id="simLocal" hidden>
          <button id="simPhone" type="button">手机连接</button>
          <button id="simStop" type="button">停止服务</button>
        </div>
      </div>
      <footer><button type="button" id="simReset">重置</button>
        <button type="submit" id="simVersions">应用并看更新</button>
        <button type="submit" class="simPrimary">应用</button></footer>
    </form>
    <section id="simPair" hidden>
      <div class="simScroll">
        <b>手机连接</b>
        <p>手机和 Mac 接入同一 Wi-Fi，用 box安卓端或手机浏览器扫码。也可以手动输入地址和验证码。</p>
        <img alt="模拟设备配对二维码">
        <strong></strong>
        <p>二维码单次有效，10 分钟后过期。关闭面板会保留局域网连接。</p>
      </div>
      <footer><button id="simBack">返回</button><button id="simOff">关闭连接</button><button id="simRefresh" class="simPrimary">刷新二维码</button></footer>
    </section>`;
  document.body.appendChild(dialog);
  const find = sel => dialog.querySelector(sel);
  const form = find('form');
  const fields = form.elements;
  const pair = find('#simPair');
  const error = find('#simError');

  async function request(action, data) {
    const response = await fetch('/__sim/' + action, data ? {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', 'X-Box-Simulator': '1' },
      body: JSON.stringify(data)
    } : { cache: 'no-store' });
    const result = await response.json();
    if (!response.ok) throw Error(result.error || '模拟器未响应');
    return result;
  }
  function run(fn) {
    if (dialog.hasAttribute('aria-busy')) return;
    dialog.setAttribute('aria-busy', 'true');
    error.hidden = true;
    Promise.resolve().then(fn).catch(e => {
      error.textContent = e.message;
      error.hidden = false;
    }).finally(() => dialog.removeAttribute('aria-busy'));
  }
  function showForm() {
    form.hidden = false;
    pair.hidden = true;
  }
  function labels() {
    fields.battery.previousElementSibling.value = fields.battery.value + '%';
    fields.free.previousElementSibling.value = fields.free.value + ' / 16 GB';
  }
  function phoneLabel(state) {
    find('#simPhone').textContent = state.url ? '手机连接 · 已开启' : '开启手机连接';
  }
  trigger.onclick = () => run(async () => {
    showForm();
    dialog.showModal();
    const state = await request('config');
    find('#simLocal').hidden = !state.local;
    phoneLabel(state);
    for (const [key, value] of Object.entries(state.config)) {
      if (typeof value === 'boolean') fields[key].checked = value;
      else fields[key].value = value;
    }
    labels();
  });
  find('#simClose').onclick = () => dialog.close();
  dialog.onclick = e => { if (e.target === dialog) dialog.close(); };
  form.oninput = labels;
  function refresh(versions) {
    if (versions) {
      localStorage.setItem('kd_mgmt_tab', 'settings');
      localStorage.setItem('kd_tab', '3');
      sessionStorage.setItem('simUpdates', '1');
      history.replaceState(null, '', '/#manage');
    }
    location.reload();
  }
  form.onsubmit = e => {
    e.preventDefault();
    run(async () => {
      const c = Object.fromEntries(new FormData(form));
      for (const k of ['battery', 'books', 'free']) c[k] = Number(c[k]);
      c.testBuild = fields.testBuild.checked;
      await request('config', c);
      refresh(e.submitter === find('#simVersions'));
    });
  };
  find('#simReset').onclick = () => run(async () => {
    await request('reset', {});
    history.replaceState(null, '', '/#status');
    refresh(false);
  });
  find('#simPhone').onclick = find('#simRefresh').onclick = () => run(async () => {
    const state = await request('phone', {});
    phoneLabel(state);
    pair.querySelector('img').src = 'data:image/png;base64,' + state.qr;
    pair.querySelector('strong').textContent = state.url + '　' + state.pin;
    form.hidden = true;
    pair.hidden = false;
  });
  find('#simBack').onclick = showForm;
  find('#simOff').onclick = () => run(async () => {
    phoneLabel(await request('disconnect', {}));
    showForm();
  });
  find('#simStop').onclick = () => run(async () => {
    if (!confirm('停止 Mac 模拟服务并清空临时书架？')) return;
    await request('stop', {});
    dialog.innerHTML = '<header><h2>模拟服务已停止</h2></header><p>双击 box-sim.command 后刷新此页即可重新打开。</p>';
  });
  // Keep a way back when the app is showing a blocking offline/install prompt.
  if (new URLSearchParams(location.search).get('sim') === '1') {
    history.replaceState(null, '', location.pathname + location.hash);
    trigger.click();
  }
  if (sessionStorage.getItem('simUpdates')) {
    sessionStorage.removeItem('simUpdates');
    window.addEventListener('load', () => {
      const row = document.querySelector('#selfCurVer');
      const observer = new IntersectionObserver(() => {
        if (!row.getClientRects().length) return;
        observer.disconnect();
        row.scrollIntoView({block: 'center'});
      });
      observer.observe(row);
    });
  }
})();
