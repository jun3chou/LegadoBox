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
          <label>书架<select name="books"><option value="0">空书架</option><option value="8">8 本书</option><option value="24">24 本 · 完整样例</option><option value="60">60 本书</option></select></label>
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
        <p>各模拟器独立。切换书架数量或重置会还原样例。</p>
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
        <p>手机和 Mac 接入同一 Wi-Fi，用 LegadoBox 手机版或手机浏览器扫码。也可以手动输入地址和验证码。</p>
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

// Opt-in visual fixture for the Mac simulator. Never shipped in web assets.
// Library references exist only for this page. No actual transfers or logins.
(() => {
  const scene = new URLSearchParams(location.search).get('find');
  if (!['demo', 'empty', 'disabled', 'webdav'].includes(scene)) return;
  const library = { id: 'sample', name: '家庭书库' };
  const device = { revision: 'sample-device', url: 'https://dav.example.test/Books', username: 'reader' };
  const libraries = { sources: scene === 'demo' ? [library] : [], activeId: scene === 'demo' ? library.id : '' };
  const sources = ['青山书库', '知远阅读', '古籍书屋', '山水文库', '远山读书', '藏书楼',
    '墨池书屋', '竹简', '行旅', '南风书屋', '知新', '读书集'].map((name, i) =>
    ({ source: 'demo-' + i, name, enabled: scene === 'demo' }));
  const novels = [
    ['山海经', '佚名'], ['山海之间', '陈野'], ['山海经', '佚名'], ['山海经图鉴', '徐客'],
    ['山海经译注', '林青'], ['山海经笺疏', '郝懿行'], ['山海异兽录', '程夏'], ['山海经校注', '袁珂'],
    ['沿河散步', '林青'], ['天文台的来信', '程夏'],
  ].map(([name, author], i) => ({
    name, author, bookUrl: 'local://sample/' + i, source: sources[i % 9].source,
    sourceName: sources[i % 9].name, wordCount: '12 万字', kind: i === 1 ? '旅行' : '文学',
    lastChapter: i === 1 ? '第十二章 · 海岸' : '卷十八 · 海内经',
    onShelf: i === 1, shelfId: i === 1 ? 'demo-001' : '',
    intro: '模拟书籍简介。沿着古地图上的山脉和河流，探访传说中的草木、鸟兽与远方的城池。',
  }));
  const comics = ['山海漫游记', '山海图志', '山海之间'].map((title, i) => ({
    title, author: ['周舟', '一川', '陈野'][i], key: 'comic-' + i,
    marks: i === 1 ? ['完結'] : [], latest: '第 ' + (i + 3) + ' 卷',
  }));
  const matches = (book, q) => [book.name, book.title, book.author].some(v => v?.includes(q));
  const response = data => Response.json({ ok: true, ...data });
  const original = window.fetch.bind(window);
  window.fetch = async (url, opts) => {
    if (typeof url !== 'string' || !url.startsWith('/api/')) return original(url, opts);
    const { pathname, searchParams } = new URL(url, location.href);
    if (pathname === '/api/search/sources' || pathname === '/api/sources') {
      return response({ items: scene === 'empty' ? [] : sources, backing: 'worker' });
    }
    if (scene !== 'demo' && scene !== 'webdav') return original(url, opts);
    switch (pathname) {
      case '/api/search': {
        const { key, source, page } = JSON.parse(opts.body);
        const books = page > 1 ? [] : novels.filter(b => (!source || b.source === source) && matches(b, key));
        return response({ books, stats: source ? { successful: 1 } :
          { total: 12, successful: 9, failed: 3, webViewRequired: 1, jsTimedOut: 2 } });
      }
      case '/api/search/detail':
        return response({ book: novels.find(b => b.bookUrl === JSON.parse(opts.body).bookUrl) });
      case '/api/search/toc':
        return response({ total: 3, chapters: ['南山经', '西山经', '北山经'].map(title => ({ title })) });
      case '/api/zlib/status':
        return response({ configured: true, loggedIn: true, quota: { known: true, limit: 10, remaining: 8, updatedAt: Date.now()/1000 } });
      case '/api/zlib/search':
      case '/api/zlib/downloaded': {
        const { query, ext } = opts?.body ? JSON.parse(opts.body) : { query: '山海之间' };
        const books = novels.map((b, i) => ({
          title: b.name, author: b.author, id: String(i + 1), hash: 'sample-' + i, year: String(2025 - i),
          extension: ext === 'kindle' ? 'MOBI' : ext === 'pdf' || (ext === 'all' && i % 2) ? 'PDF' : 'EPUB',
          publisher: '远山出版社', language: '中文', filesize: (2.8 + i * 1.5).toFixed(1) + ' MB', onShelf: b.onShelf,
        })).filter(b => matches(b, query));
        return response({ books });
      }
      case '/api/zlib/detail':
        return response({ book: { description: novels[0].intro, pages: 268 } });
      case '/api/zlib/comments':
        return response({ comments: [{ id: '1', name: '一川', text: '这个版本的插图很细致。' }] });
      case '/api/kmoe/status':
        return response({ configured: true, loggedIn: true, account: {
          updatedAt: Date.now()/1000, freeQuota: { known: true, remainingMb: 512 },
        } });
      case '/api/kmoe/search':
        return response({ books: comics.filter(b => matches(b, searchParams.get('q'))) });
      case '/api/kmoe/comic': {
        const book = comics.find(b => b.key === searchParams.get('key'));
        const volumes = Array.from({ length: comics.indexOf(book) + 3 }, (_, i) => ({
          id: String(i + 1), name: '第 ' + (i + 1) + ' 卷', pages: 128, type: 'volume', epubMb: 18 + i, mobiMb: 20 + i,
        }));
        return response({ comic: { ...book, bookId: book.key, description: novels[0].intro, volumes } });
      }
      case '/api/webdav-books/status':
        return response(searchParams.has('device') ? device : libraries);
      case '/api/webdav-books/source/save':
      case '/api/webdav-books/source/test': {
        const req = JSON.parse(opts.body);
        if (req.deviceRevision !== device.revision) return original(url, opts);
        if (pathname.endsWith('/test')) return response({ count: 4 });
        const id = req.id || 'linked-' + Date.now();
        const src = { name: req.name || '设备 WebDAV', id, useDevice: true, revision: device.revision };
        libraries.sources = libraries.sources.filter(s => s.id !== id).concat(src);
        libraries.activeId = id;
        return response({ ...libraries, savedId: id });
      }
      case '/api/webdav-books/active':
        libraries.activeId = JSON.parse(opts.body).id;
        return response(libraries);
      case '/api/webdav-books/source/delete': {
        const id = JSON.parse(opts.body).id;
        libraries.sources = libraries.sources.filter(s => s.id !== id);
        if (id === libraries.activeId) libraries.activeId = libraries.sources[0]?.id || '';
        return response(libraries);
      }
      case '/api/webdav-books/list': {
        const path = searchParams.get('path');
        const items = (path === '/' ? novels.slice(0, 3) : novels.slice(3, 8)).map(b => ({
          type: 'file', name: b.name + '.epub', path: path + '/' + b.bookUrl.split('/').pop() + '.epub',
          ext: 'EPUB', sizeText: '2.8 MB', imported: b.onShelf,
        }));
        if (path === '/') items.unshift({ type: 'dir', name: '古籍', path: '/古籍' });
        return response({ items, path, sourceId: searchParams.get('id'), revision: searchParams.get('revision') });
      }
      default: return original(url, opts);
    }
  };

  // Enter only on a direct preview link. Never auto-search an external catalog.
  window.addEventListener('load', () => {
    if (S.tab !== 2) return;
    if (scene === 'webdav') {
      switchSearchEngine('webdav');
      openWebdavBooksModal('add');
      return;
    }
    switchSearchEngine('custom');
    bsSyncFromManageSources(scene === 'empty' ? [] : sources);
    if (scene !== 'demo') return;
    document.getElementById('discoverQueryInput').value = '山海';
    onDiscoverQueryInput();
    startBookSearch();
  }, { once: true });
})();
