/* Kmoe Manga Integration */
const KMOE_COVER_MAX_CONCURRENCY = 2;
const KMOE_LARGE_WARN_MB = 32;
const KMOE_ICON_SEARCH = '<svg class="ic ic-sm" viewBox="0 0 24 24"><circle cx="11" cy="11" r="7"/><line x1="21" y1="21" x2="16.65" y2="16.65"/></svg>';
const KMOE_ICON_SPIN = '<svg class="ic ic-sm is-spin" viewBox="0 0 24 24"><path d="M21 12a9 9 0 1 1-6.22-8.56"/></svg>';
const KMOE_COVER_FALLBACK_SVG = '<svg class="ic zlib-thumb-ph" viewBox="0 0 24 24" aria-hidden="true"><rect x="3" y="4" width="18" height="16" rx="2"/><line x1="12" y1="4" x2="12" y2="20"/></svg>';

const KM = {
  statusLoaded: false,
  configured: false,
  loggedIn: false,
  domains: [],
  activeDomain: '',
  proxyUrl: '',
  showCover: false,
  preferFormat: localStorage.getItem('kd_kmoe_fmt') === 'mobi' ? 'mobi' : 'epub',
  useVipLine: false,
  accountLabel: '',
  account: null,
  throttleUntil: 0,
  throttleHost: '',
  freeDiskBytes: 0,
  query: '',
  page: 1,
  totalPages: 0,
  searching: false,
  searched: false,
  books: [],
  history: typeof loadDiscoverSearchHistory === 'function' ? loadDiscoverSearchHistory() : [],
  quotaAutoRefreshed: false,
  comicLoading: false,
  comicDetail: null,
  comicTypeFilter: 'all',
  comicFormat: 'epub',
  selectedVolIds: {},
  activeTask: null,
  cancelPending: false,
  failedRetryItems: [],
  followedLoaded: false,
  followedLoading: false,
  followedError: '',
  followedBooks: [],
  pollTimer: 0,
  coverGen: 0,
  coverInFlight: 0,
  coverQueue: [],
  coverActive: [],
  modalAuthMode: 'password',
  modalDomains: [''],
  modalProbeByIdx: {},
  modalAdvOpen: false,
  modalSaving: false,
  modalProbing: false,
  pendingWarnAction: null,
};

function initKmoeFormatSelect() {
  if (typeof setCSelectOptions !== 'function') return;
  const opts = [
    { value: 'epub', label: 'EPUB' },
    { value: 'mobi', label: 'MOBI' },
  ];
  setCSelectOptions('kmoeFormatSel', opts, KM.preferFormat, (val) => {
    KM.preferFormat = val === 'mobi' ? 'mobi' : 'epub';
    try { localStorage.setItem('kd_kmoe_fmt', KM.preferFormat); } catch (_) {}
  });
}

function syncKmoeSearchButton() {
  if (typeof ZL === 'undefined' || ZL.engine !== 'kmoe') return;
  const goBtn = document.getElementById('discoverSearchGoBtn');
  if (!goBtn) return;
  goBtn.classList.remove('is-stop');
  goBtn.disabled = !!KM.searching;
  goBtn.title = '搜索';
  goBtn.setAttribute('aria-label', '搜索');
  goBtn.textContent = KM.searching ? '搜索中' : '搜索';
}

function formatKmoeMB(mb) {
  const n = Number(mb || 0);
  if (n >= 1024) return (n / 1024).toFixed(1) + 'G';
  return Math.round(n) + 'M';
}

function kmoeEffectiveQuota() {
  const acct = KM.account;
  if (!acct) return null;
  if (KM.useVipLine && acct.isVip && acct.vipQuota && acct.vipQuota.known) return acct.vipQuota;
  if (acct.freeQuota && acct.freeQuota.known) return acct.freeQuota;
  if (acct.isVip && acct.vipQuota && acct.vipQuota.known) return acct.vipQuota;
  return null;
}

function formatKmoeQuotaLabel() {
  if (!KM.loggedIn) return '未配置';
  const q = kmoeEffectiveQuota();
  if (q && q.known) {
    return `余 ${formatKmoeMB(q.remainingMb)}`;
  }
  return KM.accountLabel || '已连接';
}

function isKmoeQuotaExhausted() {
  const q = kmoeEffectiveQuota();
  return !!(q && q.known && Number(q.remainingMb) <= 0.1);
}

function shouldAutoRefreshKmoeQuota() {
  const acct = KM.account;
  if (!acct) return true;
  if (!acct.isVip && (!acct.freeQuota || !acct.freeQuota.known)) return true;
  const ts = Number(acct.updatedAt || 0);
  if (!ts) return true;
  if (Math.floor(Date.now() / 1000) - ts > 3600) return true;
  const prev = new Date(ts * 1000);
  const now = new Date();
  return prev.getFullYear() !== now.getFullYear() || prev.getMonth() !== now.getMonth() || prev.getDate() !== now.getDate();
}

function renderKmoeQuotaBadges() {
  const sumQuota = document.getElementById('kmoeSummaryQuota');
  if (sumQuota) {
    sumQuota.innerHTML = `<span class="dtune-dot${isKmoeQuotaExhausted() ? ' is-err' : ''}"></span>${esc(formatKmoeQuotaLabel())}`;
  }
  if (typeof syncDiscoverTuneDot === 'function') syncDiscoverTuneDot();
  if (document.getElementById('discoverTuneMenu')?.classList.contains('is-open') && typeof renderDiscoverTuneMenu === 'function') {
    renderDiscoverTuneMenu();
  }
}

function renderKmoeEntryState(forceRender) {
  renderKmoeQuotaBadges();
  positionDiscoverAccount('kmoe', KM.configured, KM.statusLoaded);
  const emptyBox = document.getElementById('kmoeEmptyBox');
  const readyBox = document.getElementById('kmoeReadyBox');
  if (!emptyBox || !readyBox) return;

  if (!KM.statusLoaded) {
    emptyBox.style.display = 'none';
    readyBox.style.display = 'none';
    return;
  }
  if (!KM.configured) {
    emptyBox.style.display = 'flex';
    readyBox.style.display = 'none';
  } else {
    const wasHidden = readyBox.style.display === 'none';
    emptyBox.style.display = 'none';
    readyBox.style.display = 'block';
    const listEl = document.getElementById('kmoeResultList');
    if (forceRender || wasHidden || !listEl || !listEl.children.length) {
      renderKmoeResults();
    } else {
      renderKmoeActiveTaskBar();
    }
  }
  if (typeof syncDiscoverUnifiedBar === 'function') syncDiscoverUnifiedBar();
}

async function loadKmoeStatus(refreshOnline) {
  try {
    const q = refreshOnline ? '?refresh=1' : '';
    const r = await fetch('/api/kmoe/status' + q, { cache: 'no-store' });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json();
    if (!r.ok || typeof d?.configured !== 'boolean') return false;
    applyKmoeStatusData(d);
    if (!refreshOnline && KM.configured && !KM.quotaAutoRefreshed && shouldAutoRefreshKmoeQuota()) {
      KM.quotaAutoRefreshed = true;
      loadKmoeStatus(true);
    }
    if (!KM.activeTask || KM.activeTask.state !== 'running') {
      checkKmoeActiveDownload();
    }
    return true;
  } catch (_) {}
}

function applyKmoeStatusData(d) {
  const prevCover = KM.showCover;
  KM.statusLoaded = true;
  KM.configured = !!d.configured;
  KM.loggedIn = !!d.loggedIn;
  KM.domains = Array.isArray(d.domains) ? d.domains.slice(0, 3) : [];
  KM.activeDomain = d.activeDomain || '';
  KM.proxyUrl = d.proxyUrl || '';
  KM.showCover = !!d.showCover;
  if (d.preferFormat === 'mobi' || d.preferFormat === 'epub') {
    KM.preferFormat = d.preferFormat;
    if (typeof setCSelectValue === 'function') setCSelectValue('kmoeFormatSel', KM.preferFormat);
  }
  KM.useVipLine = !!d.useVipLine;
  KM.accountLabel = d.accountLabel || '';
  KM.account = d.account || null;
  KM.throttleUntil = Number(d.throttleUntil || 0);
  KM.throttleHost = d.throttleHost || '';
  KM.freeDiskBytes = Number(d.freeDiskBytes || 0);

  renderKmoeEntryState(prevCover !== KM.showCover);
}

async function checkKmoeActiveDownload() {
  try {
    const r = await fetch('/api/kmoe/download/status', { cache: 'no-store' });
    if (!r.ok) return;
    const d = await r.json().catch(() => ({}));
    if (d && d.task) {
      KM.activeTask = d.task;
      syncKmoeTaskUI();
      if (d.task.state === 'running') {
        startKmoeTaskPolling();
      }
    }
  } catch (_) {}
}

function setKmoeStatusBanner(text, isError) {
  const box = document.getElementById('kmoeStatusBox');
  const txt = document.getElementById('kmoeStatusText');
  if (!box || !txt) return;
  if (!text) {
    box.style.display = 'none';
    box.classList.remove('is-error');
    txt.textContent = '';
    return;
  }
  box.style.display = 'block';
  box.classList.toggle('is-error', !!isError);
  txt.textContent = text;
}

function renderKmoeEmptyHome() {
  const listEl = document.getElementById('kmoeResultList');
  const moreWrap = document.getElementById('kmoeMoreWrap');
  if (moreWrap) moreWrap.style.display = 'none';
  if (!listEl) return;
  resetKmoeCoverQueue();
  if (KM.throttleUntil > Date.now()) {
    const mins = Math.max(1, Math.ceil((KM.throttleUntil - Date.now()) / 60000));
    setKmoeStatusBanner(`Kmoe 暂时限制访问频率（转至 ${KM.throttleHost || '外部'}），约 ${mins} 分钟后恢复`, true);
  } else {
    setKmoeStatusBanner('', false);
  }
  const histHtml = typeof buildDiscoverHistorySectionHtml === 'function' ? buildDiscoverHistorySectionHtml() : '';
  const followLink = `
    <div class="zlib-dl-link-wrap">
      <button type="button" class="zlib-dl-link" onclick="openKmoeFollowedModal()">
        <span>订阅收藏</span>
        <svg class="ic ic-xs" viewBox="0 0 24 24" aria-hidden="true"><polyline points="9 6 15 12 9 18"/></svg>
      </button>
    </div>`;
  if (!histHtml) {
    listEl.innerHTML = `<div class="zlib-empty-home"><div class="zlib-home-note">输入漫画名或作者搜索 Kmoe 单行本</div>${followLink}</div>`;
    return;
  }
  listEl.innerHTML = `<div class="zlib-empty-home">${histHtml}${followLink}</div>`;
}

function kmoeCoverSrc(url) {
  return '/api/kmoe/cover?url=' + encodeURIComponent(url);
}

function resetKmoeCoverQueue() {
  KM.coverGen++;
  KM.coverInFlight = 0;
  KM.coverQueue = [];
  KM.coverActive.forEach(img => {
    try {
      img.onload = null;
      img.onerror = null;
      img.src = '';
    } catch (_) {}
  });
  KM.coverActive = [];
}

function pumpKmoeCoverQueue(gen) {
  if (gen !== KM.coverGen) return;
  while (KM.coverInFlight < KMOE_COVER_MAX_CONCURRENCY && KM.coverQueue.length > 0) {
    const item = KM.coverQueue.shift();
    if (!item || !item.img || !item.img.isConnected) continue;
    KM.coverInFlight++;
    KM.coverActive.push(item.img);
    let settled = false;
    let timer = 0;
    const finish = (ok) => {
      if (settled) return;
      settled = true;
      if (timer) clearTimeout(timer);
      KM.coverInFlight = Math.max(0, KM.coverInFlight - 1);
      KM.coverActive = KM.coverActive.filter(x => x !== item.img);
      if (gen === KM.coverGen && item.img.isConnected) {
        if (ok) {
          item.img.classList.add('is-loaded');
        } else {
          try { item.img.remove(); } catch (_) {}
        }
      }
      pumpKmoeCoverQueue(gen);
    };
    timer = setTimeout(() => {
      item.img.onload = null;
      item.img.onerror = null;
      finish(false);
    }, 10000);
    item.img.onload = () => finish(true);
    item.img.onerror = () => finish(false);
    item.img.removeAttribute('data-cover-src');
    item.img.src = item.src;
    if (item.img.complete && item.img.naturalWidth > 0) {
      finish(true);
    }
  }
}

function scheduleKmoeCovers(rootSel) {
  resetKmoeCoverQueue();
  if (!KM.showCover) return;
  const gen = KM.coverGen;
  document.querySelectorAll((rootSel || '#kmoeResultList') + ' img.zlib-cover-img[data-cover-src]').forEach(img => {
    const src = img.getAttribute('data-cover-src') || '';
    if (src) {
      KM.coverQueue.push({ img, src });
    }
  });
  pumpKmoeCoverQueue(gen);
}

function openKmoeCoverPreview(idx) {
  const b = KM.books[idx];
  if (!b || !b.cover) return;
  openKmoeCoverPreviewUrl(b.cover, b.title || '漫画封面');
}

function openKmoeCoverPreviewUrl(coverUrl, title) {
  if (!coverUrl) return;
  const img = document.getElementById('kmoeCoverPreviewImg');
  const titleEl = document.getElementById('kmoeCoverPreviewTitle');
  if (img) img.src = kmoeCoverSrc(coverUrl);
  if (titleEl) titleEl.textContent = title || '漫画封面';
  openModal('kmoeCoverModal');
}

function closeKmoeCoverModal() {
  closeModal('kmoeCoverModal');
  const img = document.getElementById('kmoeCoverPreviewImg');
  if (img) img.src = '';
}

function renderKmoeSkeleton() {
  const list = document.getElementById('kmoeResultList');
  const moreWrap = document.getElementById('kmoeMoreWrap');
  if (moreWrap) moreWrap.style.display = 'none';
  if (!list) return;
  resetKmoeCoverQueue();
  let html = '';
  for (let i = 0; i < 3; i++) {
    html += `
      <div class="zlib-skel-row">
        <div class="zlib-skel-main">
          <div class="zlib-skel-line w-title"></div>
          <div class="zlib-skel-line w-meta"></div>
        </div>
      </div>`;
  }
  list.classList.remove('is-loading');
  list.innerHTML = html;
}

function renderKmoeResults() {
  const listEl = document.getElementById('kmoeResultList');
  const moreWrap = document.getElementById('kmoeMoreWrap');
  const moreBtn = document.getElementById('kmoeMoreBtn');
  if (!listEl) return;

  renderKmoeActiveTaskBar();
  if (!KM.searched) {
    renderKmoeEmptyHome();
    return;
  }
  if (!KM.books.length) {
    resetKmoeCoverQueue();
    listEl.innerHTML = '<div class="zlib-home-note">未找到相关漫画，请尝试更换关键词</div>';
    if (moreWrap) moreWrap.style.display = 'none';
    return;
  }

  const quotaExtra = KM.configured
    ? `<span class="bs-summary-quota" id="kmoeSummaryQuota"><span class="dtune-dot${isKmoeQuotaExhausted() ? ' is-err' : ''}"></span>${esc(formatKmoeQuotaLabel())}</span>` : '';
  listEl.innerHTML = discoverCount(KM.books.length, quotaExtra) + KM.books.map((b, idx) => {
    const metaParts = [];
    if (b.author) metaParts.push(b.author);
    if (b.latest) metaParts.push(b.latest);
    if (!b.latest && b.updatedAt) metaParts.push(b.updatedAt);
    const metaText = metaParts.join(' · ') || '点击查看分卷';

    let badge = '';
    const marks = Array.isArray(b.marks) ? b.marks : [];
    if (marks.includes('完結') || marks.includes('完结')) badge = '<span class="chip sm">完结</span>';
    else if (marks.includes('停更')) badge = '<span class="chip sm">停更</span>';
    else if (b.language) badge = `<span class="chip sm">${esc(b.language)}</span>`;

    let coverHtml = '';
    if (KM.showCover) {
      const imgTag = b.cover ? `<img class="zlib-cover-img" data-cover-src="${esc(kmoeCoverSrc(b.cover))}" alt="">` : '';
      const clickAttr = b.cover ? `onclick="openKmoeCoverPreview(${idx})"` : `onclick="openKmoeComicModal(${idx})"`;
      const zoomCls = b.cover ? ' kmoe-thumb-zoom' : '';
      const titleAttr = b.cover ? 'title="点击查看大图"' : '';
      coverHtml = `<div class="zlib-thumb${zoomCls}" ${titleAttr} ${clickAttr}>${KMOE_COVER_FALLBACK_SVG}${imgTag}</div>`;
    }

    return `
      <div class="bs-res-row zlib-res-row kmoe-res-row">
        ${coverHtml}
        <button type="button" class="bs-res-main bs-open" onclick="openKmoeComicModal(${idx})">
          <span class="bs-res-head">
            <span class="bs-res-title">${esc(b.title)}</span>
            ${badge}
          </span>
          <span class="bs-res-meta">${esc(metaText)}</span>
        </button>
      </div>`;
  }).join('');

  if (moreWrap && moreBtn) {
    const hasMore = KM.page < KM.totalPages;
    moreWrap.style.display = hasMore ? 'flex' : 'none';
    moreBtn.disabled = !!KM.searching;
    moreBtn.textContent = KM.searching ? '加载中…' : `加载更多（第 ${KM.page}/${KM.totalPages} 页）`;
  }
  scheduleKmoeCovers('#kmoeResultList');
}

async function startKmoeSearch(page, append) {
  const inp = document.getElementById('discoverQueryInput');
  const q = (inp?.value || '').trim();
  if (!q) {
    toast('请输入搜索关键词', 'warn');
    inp?.focus();
    return;
  }
  if (!KM.configured) {
    openKmoeModal();
    return;
  }
  if (KM.searching) return;

  if (inp && !append) inp.blur();
  if (!append && typeof pushDiscoverSearchHistory === 'function') {
    pushDiscoverSearchHistory(q);
  }
  KM.searching = true;
  KM.query = q;
  const listEl = document.getElementById('kmoeResultList');
  const moreBtn = document.getElementById('kmoeMoreBtn');
  syncKmoeSearchButton();
  if (!append) {
    if (!KM.books.length) {
      renderKmoeSkeleton();
    } else if (listEl) {
      listEl.classList.add('is-loading');
    }
  } else if (moreBtn) {
    moreBtn.disabled = true;
    moreBtn.textContent = '加载中…';
  }
  setKmoeStatusBanner('', false);

  try {
    const r = await fetch(`/api/kmoe/search?q=${encodeURIComponent(q)}&page=${page || 1}`);
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok) {
      throw new Error(d.error || '搜索失败');
    }
    KM.searched = true;
    KM.page = Number(d.page || page || 1);
    KM.totalPages = Number(d.totalPages || KM.page);
    const incoming = Array.isArray(d.books) ? d.books : [];
    if (append) {
      const seen = new Set(KM.books.map(x => x.key));
      KM.books = KM.books.concat(incoming.filter(x => !seen.has(x.key)));
    } else {
      KM.books = incoming;
    }
    setKmoeStatusBanner('', false);
    renderKmoeResults();
  } catch (e) {
    setKmoeStatusBanner(e.message || '搜索失败', true);
    if (!append && !KM.books.length) {
      renderKmoeResults();
    }
  } finally {
    KM.searching = false;
    if (listEl) listEl.classList.remove('is-loading');
    syncKmoeSearchButton();
    if (moreBtn) {
      moreBtn.disabled = false;
      if (KM.page < KM.totalPages) {
        moreBtn.textContent = `加载更多（第 ${KM.page}/${KM.totalPages} 页）`;
      }
    }
  }
}

function loadNextKmoePage() {
  if (KM.page < KM.totalPages) {
    startKmoeSearch(KM.page + 1, true);
  }
}

async function openKmoeComicModal(idx) {
  const book = KM.books[idx];
  if (book) openKmoeComicByBook(book);
}

async function openKmoeComicByBook(book) {
  if (!book || !book.key) return;
  KM.comicLoading = true;
  KM.comicDetail = null;
  KM.comicTypeFilter = 'all';
  KM.comicFormat = KM.preferFormat || 'epub';
  KM.selectedVolIds = {};
  document.getElementById('kmoeComicModalTitle').textContent = book.title || '漫画分卷';
  const metaEl = document.getElementById('kmoeComicMeta');
  metaEl.className = 'kmoe-comic-head';
  metaEl.style.marginBottom = '';
  metaEl.innerHTML = `<div>正在加载章节列表…</div>`;
  const descEl = document.getElementById('kmoeComicDesc');
  const descTextEl = document.getElementById('kmoeComicDescText');
  const descToggleEl = document.getElementById('kmoeComicDescToggle');
  if (descEl) {
    descEl.style.display = 'none';
    descEl.classList.remove('is-expanded');
  }
  if (descTextEl) {
    descTextEl.textContent = '';
    descTextEl.scrollTop = 0;
  }
  if (descToggleEl) descToggleEl.textContent = '展开 ▾';
  document.getElementById('kmoeTypePills').innerHTML = '';
  document.getElementById('kmoeVolList').innerHTML = '';
  document.getElementById('kmoeComicFooter').style.display = 'none';
  syncKmoeModalFormatSeg();
  openModal('kmoeComicModal');

  try {
    const r = await fetch(`/api/kmoe/comic?key=${encodeURIComponent(book.key)}`);
    if (r.status === 401) { closeKmoeComicModal(); showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok) throw new Error(d.error || '加载分卷失败');
    KM.comicDetail = d.comic || null;
    if (typeof d.freeDiskBytes === 'number') {
      KM.freeDiskBytes = d.freeDiskBytes;
    }
    renderKmoeComicModalBody();
  } catch (e) {
    document.getElementById('kmoeComicMeta').innerHTML = `<div style="color:var(--warn)">${esc(e.message || '加载失败')}</div>`;
  } finally {
    KM.comicLoading = false;
  }
}

function closeKmoeComicModal() {
  closeModal('kmoeComicModal');
}

function setKmoeModalFormat(fmt) {
  KM.comicFormat = fmt === 'mobi' ? 'mobi' : 'epub';
  syncKmoeModalFormatSeg();
  renderKmoeComicVolumes();
}

function syncKmoeModalFormatSeg() {
  const seg = document.getElementById('kmoeModalFmtSeg');
  const ind = document.getElementById('kmoeModalFmtInd');
  const hint = document.getElementById('kmoeMobiHint');
  const isMobi = KM.comicFormat === 'mobi';
  if (hint) hint.style.display = isMobi ? '' : 'none';
  if (!seg) return;
  seg.querySelectorAll('button').forEach((b, i) => b.classList.toggle('active', isMobi ? i === 1 : i === 0));
  if (ind) ind.style.transform = `translateX(${isMobi ? 100 : 0}%)`;
}

function kmoeFilteredVolumes() {
  const d = KM.comicDetail;
  if (!d || !Array.isArray(d.volumes)) return [];
  if (KM.comicTypeFilter === 'all') return d.volumes;
  return d.volumes.filter(v => v.type === KM.comicTypeFilter);
}

function setKmoeTypeFilter(typ) {
  KM.comicTypeFilter = typ || 'all';
  renderKmoeComicModalBody();
}

function toggleKmoeComicDesc() {
  const descEl = document.getElementById('kmoeComicDesc');
  const toggleEl = document.getElementById('kmoeComicDescToggle');
  const textEl = document.getElementById('kmoeComicDescText');
  if (!descEl) return;
  const expanded = descEl.classList.toggle('is-expanded');
  if (toggleEl) toggleEl.textContent = expanded ? '收起 ▴' : '展开 ▾';
  if (!expanded && textEl) textEl.scrollTop = 0;
}

function renderKmoeComicModalBody() {
  const d = KM.comicDetail;
  if (!d) return;
  document.getElementById('kmoeComicModalTitle').textContent = d.title || '漫画分卷';
  const metaRows = [];
  if (d.author) metaRows.push(`<div class="zlib-detail-kv"><strong>作者：</strong>${esc(d.author)}</div>`);
  const statParts = [];
  if (d.status) statParts.push(d.status);
  if (d.language) statParts.push(d.language);
  const vols = d.volumes || [];
  statParts.push(`共 ${vols.length} 卷`);
  const onShelfCount = vols.filter(v => v.onShelfEpub).length;
  const onKindleCount = vols.filter(v => v.onShelfMobi).length;
  if (onShelfCount > 0) statParts.push(`已在书架 ${onShelfCount} 卷`);
  if (onKindleCount > 0) statParts.push(`已在 Kindle ${onKindleCount} 卷`);
  metaRows.push(`<div class="zlib-detail-kv">${esc(statParts.join(' · '))}</div>`);

  const metaEl = document.getElementById('kmoeComicMeta');
  if (KM.showCover && d.cover) {
    metaEl.className = 'zlib-detail-top';
    metaEl.style.marginBottom = '8px';
    metaEl.innerHTML = `
      <div class="zlib-detail-cover kmoe-thumb-zoom" title="点击查看大图" onclick="openKmoeCoverPreviewUrl('${esc(d.cover)}', '${esc(d.title || '')}')">
        ${KMOE_COVER_FALLBACK_SVG}
        <img class="zlib-cover-img" data-cover-src="${esc(kmoeCoverSrc(d.cover))}" alt="">
      </div>
      <div class="zlib-detail-meta">${metaRows.join('')}</div>`;
    scheduleKmoeCovers('#kmoeComicMeta');
  } else {
    metaEl.className = 'kmoe-comic-head';
    metaEl.style.marginBottom = '8px';
    metaEl.innerHTML = `
      <div>${esc([d.author, ...statParts].filter(Boolean).join(' · '))}</div>`;
  }

  const descEl = document.getElementById('kmoeComicDesc');
  const descTextEl = document.getElementById('kmoeComicDescText');
  const descToggleEl = document.getElementById('kmoeComicDescToggle');
  if (descEl) {
    const desc = (d.description || '').trim();
    if (desc) {
      if (descTextEl) {
        descTextEl.textContent = desc;
        descTextEl.scrollTop = 0;
      }
      descEl.style.display = '';
      descEl.classList.remove('is-expanded');
      if (descToggleEl) descToggleEl.textContent = '展开 ▾';
    } else {
      if (descTextEl) {
        descTextEl.textContent = '';
        descTextEl.scrollTop = 0;
      }
      descEl.style.display = 'none';
      descEl.classList.remove('is-expanded');
      if (descToggleEl) descToggleEl.textContent = '展开 ▾';
    }
  }

  const types = new Set((d.volumes || []).map(v => v.type));
  const pillsEl = document.getElementById('kmoeTypePills');
  if (types.size > 1) {
    const defs = [['all', '全部'], ['volume', '单行本'], ['serial', '话'], ['extra', '番外']];
    pillsEl.innerHTML = defs
      .filter(([k]) => k === 'all' || types.has(k))
      .map(([k, lbl]) => `<button type="button" class="kmoe-type-pill${KM.comicTypeFilter === k ? ' is-active' : ''}" onclick="setKmoeTypeFilter('${k}')">${lbl}</button>`)
      .join('');
  } else {
    pillsEl.innerHTML = '';
  }

  renderKmoeComicVolumes();
}

function findKmoeTaskItem(bookID, volID, fmt) {
  if (!KM.activeTask || !Array.isArray(KM.activeTask.items)) return null;
  return KM.activeTask.items.find(it => it.bookId === bookID && it.volId === volID && it.format === fmt) || null;
}

function renderKmoeComicVolumes() {
  const d = KM.comicDetail;
  const listEl = document.getElementById('kmoeVolList');
  const footer = document.getElementById('kmoeComicFooter');
  if (!d || !listEl) return;

  const vols = kmoeFilteredVolumes();
  const fmt = KM.comicFormat;
  if (!vols.length) {
    listEl.innerHTML = '<div class="bs-empty-box"><div class="bs-empty-sub">暂无匹配分卷</div></div>';
    if (footer) footer.style.display = 'none';
    return;
  }

  listEl.innerHTML = vols.map((v, idx) => {
    const sizeMb = fmt === 'mobi' ? Number(v.mobiMb || 0) : Number(v.epubMb || 0);
    const isOver32 = sizeMb > KMOE_LARGE_WARN_MB;
    const onShelf = fmt === 'mobi' ? !!v.onShelfMobi : !!v.onShelfEpub;
    const downloaded = fmt === 'mobi' ? !!v.downloadedMobi : !!v.downloadedEpub;
    const taskItem = findKmoeTaskItem(d.bookId, v.id, fmt);
    const checked = !!KM.selectedVolIds[v.id];

    const subParts = [];
    if (v.pages > 0) subParts.push(`${v.pages}页`);
    if (sizeMb > 0) subParts.push(`${sizeMb.toFixed(1)} MB`);
    const tags = [];
    if (isOver32) {
      tags.push('<span class="kmoe-warn-tag">大卷</span>');
    }
    if (onShelf) {
      tags.push(fmt === 'mobi' ? '<span class="kmoe-done-tag">已在 Kindle</span>' : '<span class="kmoe-done-tag">已在书架</span>');
    } else if (downloaded) {
      tags.push('<span class="kmoe-past-tag">曾下载</span>');
    }

    let btnText = '下载';
    let btnDisabled = false;
    if (taskItem) {
      if (taskItem.state === 'downloading') {
        btnText = taskItem.percent > 0 ? `${taskItem.percent}%` : '下载中';
        btnDisabled = true;
      } else if (taskItem.state === 'importing') {
        btnText = '导入中…';
        btnDisabled = true;
      } else if (taskItem.state === 'queued') {
        btnText = '排队中';
        btnDisabled = true;
      } else if (taskItem.state === 'done') {
        btnText = fmt === 'mobi' ? '已存 Kindle' : '已入书架';
      }
    } else if (KM.activeTask && KM.activeTask.state === 'running') {
      btnDisabled = true;
    }

    return `
      <div class="kmoe-vol-row">
        <div class="kmoe-vol-left">
          <input type="checkbox" class="kmoe-vol-check" ${checked ? 'checked' : ''} onchange="toggleKmoeVolSelect('${esc(v.id)}', this.checked)">
          <div class="kmoe-vol-info">
            <div class="kmoe-vol-name" title="${esc(v.name)}">${v.siteDownloaded ? '<span class="kmoe-site-dot" title="官网90天内曾下载/推送"></span>' : ''}<span class="kmoe-vol-name-text">${esc(v.name)}</span></div>
            <div class="kmoe-vol-sub">
              <span>${esc(subParts.join(' · '))}</span>
              ${tags.join('')}
            </div>
          </div>
        </div>
        <button type="button" class="btn btn-soft btn-xs" ${btnDisabled ? 'disabled' : ''} onclick="triggerSingleKmoeVol(${idx})">${btnText}</button>
      </div>`;
  }).join('');

  if (footer) {
    footer.style.display = 'flex';
    const selVols = vols.filter(v => KM.selectedVolIds[v.id]);
    const selCount = selVols.length;
    const totalSelMB = selVols.reduce((s, v) => s + (fmt === 'mobi' ? Number(v.mobiMb || 0) : Number(v.epubMb || 0)), 0);
    const allBox = document.getElementById('kmoeSelAllBox');
    const lbl = document.getElementById('kmoeSelCountLabel');
    const unreadBtn = document.getElementById('kmoeSelUnreadBtn');
    const budgetEl = document.getElementById('kmoeSelBudget');
    const btn = document.getElementById('kmoeBatchDlBtn');
    if (allBox) allBox.checked = selCount > 0 && selCount === vols.length;
    if (lbl) lbl.textContent = '全选';
    if (unreadBtn) {
      const hasUnread = vols.some(v => !(fmt === 'mobi' ? (v.onShelfMobi || v.downloadedMobi) : (v.onShelfEpub || v.downloadedEpub)));
      unreadBtn.style.display = hasUnread ? '' : 'none';
    }
    if (budgetEl) {
      if (selCount > 0 && totalSelMB > 0) {
        const q = kmoeEffectiveQuota();
        const overQuota = !!(q && q.known && totalSelMB > Number(q.remainingMb || 0));
        budgetEl.style.display = '';
        budgetEl.classList.toggle('is-over', overQuota);
        budgetEl.textContent = `${formatKmoeMB(totalSelMB)}${overQuota ? ' 超额' : ''}`;
        budgetEl.title = `已选 ${selCount} 卷 · 约 ${formatKmoeMB(totalSelMB)}${overQuota ? '（超剩余额度）' : ''}`;
      } else {
        budgetEl.style.display = 'none';
        budgetEl.classList.remove('is-over');
        budgetEl.textContent = '';
        budgetEl.title = '';
      }
    }
    if (btn) {
      const busy = KM.activeTask && KM.activeTask.state === 'running';
      btn.disabled = selCount === 0 || !!busy;
      btn.textContent = selCount > 0 ? `下载所选 (${selCount})` : '下载所选';
    }
  }
}

function selectUnreadKmoeVols() {
  const vols = kmoeFilteredVolumes();
  const fmt = KM.comicFormat;
  KM.selectedVolIds = {};
  let picked = 0;
  vols.forEach(v => {
    const has = fmt === 'mobi' ? (v.onShelfMobi || v.downloadedMobi) : (v.onShelfEpub || v.downloadedEpub);
    if (!has) {
      KM.selectedVolIds[v.id] = true;
      picked++;
    }
  });
  if (!picked) {
    toast('当前列表分卷均已下载过', 'ok');
  }
  renderKmoeComicVolumes();
}

function toggleKmoeVolSelect(volId, checked) {
  if (checked) KM.selectedVolIds[volId] = true;
  else delete KM.selectedVolIds[volId];
  renderKmoeComicVolumes();
}

function toggleKmoeSelectAll(checked) {
  const vols = kmoeFilteredVolumes();
  vols.forEach(v => {
    if (checked) KM.selectedVolIds[v.id] = true;
    else delete KM.selectedVolIds[v.id];
  });
  renderKmoeComicVolumes();
}

function triggerSingleKmoeVol(filteredIdx) {
  const v = kmoeFilteredVolumes()[filteredIdx];
  if (!v) return;
  prepareKmoeDownload([v], KM.comicFormat);
}

function downloadSelectedKmoeVols() {
  const vols = kmoeFilteredVolumes().filter(v => KM.selectedVolIds[v.id]);
  if (!vols.length) return;
  prepareKmoeDownload(vols, KM.comicFormat);
}

function prepareKmoeDownload(vols, format) {
  const d = KM.comicDetail;
  if (!d || !vols.length) return;
  const fmt = format === 'mobi' ? 'mobi' : 'epub';
  const items = vols.map(v => ({
    key: d.key,
    bookId: d.bookId,
    bookTitle: d.title,
    volId: v.id,
    volName: v.name,
    format: fmt,
    sizeMb: fmt === 'mobi' ? Number(v.mobiMb || 0) : Number(v.epubMb || 0),
    epubMb: Number(v.epubMb || 0),
  }));

  const over32 = items.filter(it => it.sizeMb > KMOE_LARGE_WARN_MB);
  if (over32.length > 0) {
    openKmoeSizeWarnModal('large_confirm', items, over32);
    return;
  }
  startKmoeDownloadRequest(items);
}

function openKmoeSizeWarnModal(kind, items, over32) {
  const titleEl = document.getElementById('kmoeWarnTitle');
  const bodyEl = document.getElementById('kmoeWarnBody');
  const actsEl = document.getElementById('kmoeWarnActions');
  if (!titleEl || !bodyEl || !actsEl) return;

  const totalMB = items.reduce((s, it) => s + (it.sizeMb || 0), 0);
  const q = kmoeEffectiveQuota();
  const quotaLine = q && q.known ? `Kmoe 剩余额度：${formatKmoeMB(q.remainingMb)}` : 'Kmoe 剩余额度：未知';
  const freeGB = KM.freeDiskBytes > 0 ? (KM.freeDiskBytes / (1024 * 1024 * 1024)).toFixed(2) + ' GB' : '未知';
  const isMobi = items[0] && items[0].format === 'mobi';

  titleEl.textContent = '大体积分卷提醒';
  const maxMB = Math.max(...over32.map(it => it.sizeMb));
  KM.pendingWarnAction = () => {
    closeKmoeWarnModal();
    startKmoeDownloadRequest(items);
  };
  bodyEl.innerHTML = `
    <div>所选分卷单卷最大 <strong>${maxMB.toFixed(1)} MB</strong>（共 ${items.length} 卷${totalMB > 0 ? `，合计约 ${totalMB.toFixed(1)} MB` : ''}），超过 32 MB 可能会消耗较多月额度。</div>
    <div class="kmoe-warn-meta">
      ${isMobi ? '<div>保存位置：Kindle 原生书库（documents/Kmoe）</div>' : ''}
      <div>${esc(quotaLine)}</div>
      <div>Kindle 可用空间：${esc(freeGB)}</div>
    </div>`;
  actsEl.innerHTML = `
    <button class="btn btn-soft" type="button" onclick="closeKmoeWarnModal()">取消</button>
    <button class="btn" type="button" onclick="confirmKmoeWarnAction()">继续下载</button>`;
  openModal('kmoeWarnModal');
}

function closeKmoeWarnModal() {
  KM.pendingWarnAction = null;
  closeModal('kmoeWarnModal');
}

function confirmKmoeWarnAction() {
  const fn = KM.pendingWarnAction;
  KM.pendingWarnAction = null;
  if (typeof fn === 'function') fn();
}

async function startKmoeDownloadRequest(items) {
  try {
    const r = await fetch('/api/kmoe/download', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ items, useVipLine: KM.useVipLine }),
    });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok) {
      throw new Error(d.error || '启动下载失败');
    }
    KM.activeTask = d.task;
    syncKmoeTaskUI();
    startKmoeTaskPolling();
    toast(`已加入下载队列（${items.length} 卷）`, 'ok');
  } catch (e) {
    toast(e.message || '下载失败', 'err');
  }
}

function syncKmoeDownloadedFromTask(task) {
  if (!task || !Array.isArray(task.items) || !KM.comicDetail || !Array.isArray(KM.comicDetail.volumes)) return;
  task.items.forEach(it => {
    if (it.state !== 'done' || it.bookId !== KM.comicDetail.bookId) return;
    const v = KM.comicDetail.volumes.find(x => x.id === it.volId);
    if (!v) return;
    v.siteDownloaded = true;
    if (it.format === 'mobi') {
      v.downloadedMobi = true;
      if (!it.pendingImport) v.onShelfMobi = true;
    } else {
      v.downloadedEpub = true;
      if (!it.pendingImport) v.onShelfEpub = true;
    }
  });
}

function collectKmoeFailedItems(task) {
  if (!task || !Array.isArray(task.items) || task.state === 'running') return [];
  return task.items
    .filter(it => it.state === 'error' && it.bookId && it.volId)
    .map(it => ({
      key: it.key || task.bookKey || '',
      bookId: it.bookId,
      bookTitle: it.bookTitle || task.bookTitle || '',
      volId: it.volId,
      volName: it.volName,
      format: it.format || 'epub',
      sizeMb: Number(it.sizeMb || 0),
    }));
}

function retryFailedKmoeItems() {
  if (!KM.failedRetryItems.length) return;
  const items = KM.failedRetryItems.slice();
  KM.failedRetryItems = [];
  renderKmoeActiveTaskBar();
  startKmoeDownloadRequest(items);
}

function dismissKmoeFailedBar() {
  KM.failedRetryItems = [];
  renderKmoeActiveTaskBar();
}

function startKmoeTaskPolling() {
  stopKmoeTaskPolling();
  KM.pollTimer = setTimeout(pollKmoeDownloadStatus, 600);
}

async function pollKmoeDownloadStatus() {
  KM.pollTimer = 0;
  try {
    const r = await fetch('/api/kmoe/download/status', { cache: 'no-store' });
    if (!r.ok) {
      if (KM.activeTask && KM.activeTask.state === 'running') {
        KM.pollTimer = setTimeout(pollKmoeDownloadStatus, 1000);
      }
      return;
    }
    const d = await r.json().catch(() => ({}));
    if (d && d.task) {
      const prevState = KM.activeTask ? KM.activeTask.state : '';
      KM.activeTask = d.task;
      syncKmoeDownloadedFromTask(d.task);
      if (d.task.state !== 'running') {
        stopKmoeTaskPolling();
        KM.failedRetryItems = collectKmoeFailedItems(d.task);
        if (prevState === 'running') {
          if (d.task.state === 'done' && !KM.failedRetryItems.length) toast(d.task.message || '下载完成', 'ok');
          else if (d.task.state === 'error' || KM.failedRetryItems.length) toast(d.task.message || '部分分卷下载失败', 'err');
          else if (d.task.state === 'cancelled') toast(d.task.message || '已取消下载', 'warn');
        }
        syncKmoeTaskUI();
        loadKmoeStatus(false);
        if (typeof loadShelf === 'function') loadShelf();
      } else {
        syncKmoeTaskUI();
        KM.pollTimer = setTimeout(pollKmoeDownloadStatus, 600);
      }
    } else {
      stopKmoeTaskPolling();
    }
  } catch (_) {
    if (KM.activeTask && KM.activeTask.state === 'running') {
      KM.pollTimer = setTimeout(pollKmoeDownloadStatus, 1000);
    }
  }
}

function stopKmoeTaskPolling() {
  if (KM.pollTimer) {
    clearTimeout(KM.pollTimer);
    KM.pollTimer = 0;
  }
}

function renderKmoeActiveTaskBar() {
  const bar = document.getElementById('kmoeActiveTaskBar');
  const titleEl = document.getElementById('kmoeTaskTitle');
  const metaEl = document.getElementById('kmoeTaskMeta');
  const progEl = document.getElementById('kmoeTaskProg');
  const fillEl = document.getElementById('kmoeTaskProgFill');
  const cancelBtn = document.getElementById('kmoeTaskCancelBtn');
  const retryBtn = document.getElementById('kmoeTaskRetryBtn');
  const closeBtn = document.getElementById('kmoeTaskCloseBtn');
  if (!bar) return;

  const t = KM.activeTask;
  if (t && t.state === 'running') {
    bar.style.display = 'flex';
    if (titleEl) titleEl.textContent = t.bookTitle || 'Kmoe 下载任务';
    if (metaEl) metaEl.textContent = KM.cancelPending ? '取消中…' : (t.message || '准备下载…');
    let pct = 0;
    let hasWritten = false;
    if (t.totalCount > 0 && Array.isArray(t.items)) {
      const cur = t.items[t.currentIdx];
      hasWritten = !!(cur && cur.written > 0);
      let curFrac = cur ? (cur.percent || 0) / 100 : 0;
      if (cur && cur.written > 0 && cur.total > 0) {
        curFrac = Math.max(curFrac, Math.min(0.99, cur.written / cur.total));
      }
      pct = Math.round(((t.doneCount + curFrac) / t.totalCount) * 100);
    }
    if (progEl && fillEl) {
      progEl.style.display = '';
      if (pct > 0 || hasWritten) {
        progEl.classList.remove('is-indeterminate');
        fillEl.style.width = Math.max(4, Math.min(99, pct)) + '%';
      } else {
        progEl.classList.add('is-indeterminate');
        fillEl.style.width = '';
      }
    }
    if (cancelBtn) {
      cancelBtn.style.display = '';
      cancelBtn.disabled = !!KM.cancelPending;
      cancelBtn.textContent = KM.cancelPending ? '取消中…' : '取消';
    }
    if (retryBtn) retryBtn.style.display = 'none';
    if (closeBtn) closeBtn.style.display = 'none';
    return;
  }

  if (KM.failedRetryItems.length > 0) {
    bar.style.display = 'flex';
    const errItem = (t && Array.isArray(t.items)) ? t.items.find(x => x.state === 'error') : null;
    if (titleEl) titleEl.textContent = `${t?.bookTitle || 'Kmoe'} · ${KM.failedRetryItems.length} 卷失败`;
    if (metaEl) metaEl.textContent = (errItem && errItem.message) || (t && t.message) || '点击右侧重试失败分卷';
    if (progEl) progEl.style.display = 'none';
    if (cancelBtn) cancelBtn.style.display = 'none';
    if (retryBtn) retryBtn.style.display = '';
    if (closeBtn) closeBtn.style.display = '';
    return;
  }

  bar.style.display = 'none';
}

function syncKmoeTaskUI() {
  renderKmoeActiveTaskBar();
  if (KM.comicDetail) renderKmoeComicVolumes();
}

async function cancelKmoeDownload() {
  if (KM.cancelPending) return;
  KM.cancelPending = true;
  renderKmoeActiveTaskBar();
  try {
    const r = await fetch('/api/kmoe/download/cancel', { method: 'POST' });
    const d = await r.json().catch(() => ({}));
    if (d && d.task) {
      KM.activeTask = d.task;
    }
    stopKmoeTaskPolling();
  } catch (_) {
  } finally {
    KM.cancelPending = false;
    syncKmoeTaskUI();
  }
}

// ==================== Config Modal ====================

function openKmoeModal() {
  KM.modalDomains = KM.domains.length ? KM.domains.slice(0, 3) : [''];
  KM.modalProbeByIdx = {};
  KM.modalAuthMode = 'password';
  KM.modalAdvOpen = false;

  const emailEl = document.getElementById('kmoeEmailInput');
  const pwdEl = document.getElementById('kmoePasswordInput');
  const cookieEl = document.getElementById('kmoeCookieInput');
  const proxyEl = document.getElementById('kmoeProxyInput');
  const covSw = document.getElementById('kmoeCoverSwitch');
  const vipSw = document.getElementById('kmoeVipSwitch');
  if (emailEl) emailEl.value = '';
  if (pwdEl) pwdEl.value = '';
  if (cookieEl) cookieEl.value = '';
  if (proxyEl) proxyEl.value = KM.proxyUrl || '';
  if (covSw) {
    covSw.classList.toggle('is-on', !!KM.showCover);
    covSw.setAttribute('aria-checked', KM.showCover ? 'true' : 'false');
  }
  if (vipSw) {
    vipSw.classList.toggle('is-on', !!KM.useVipLine);
    vipSw.setAttribute('aria-checked', KM.useVipLine ? 'true' : 'false');
  }

  syncKmoeModalView();
  renderKmoeDomainRows();
  openModal('kmoeModal');
  if (KM.loggedIn) {
    loadKmoeStatus(true).then(() => syncKmoeModalView());
  }
}

function closeKmoeModal() {
  closeModal('kmoeModal');
}

function switchKmoeAuthMode(mode) {
  KM.modalAuthMode = mode === 'cookie' ? 'cookie' : 'password';
  syncKmoeModalView();
}

function toggleKmoeAdvanced() {
  KM.modalAdvOpen = !KM.modalAdvOpen;
  syncKmoeModalView();
}

function toggleKmoeCoverSwitch() {
  const sw = document.getElementById('kmoeCoverSwitch');
  if (!sw) return;
  const next = !sw.classList.contains('is-on');
  sw.classList.toggle('is-on', next);
  sw.setAttribute('aria-checked', next ? 'true' : 'false');
}

function toggleKmoeVipSwitch() {
  const sw = document.getElementById('kmoeVipSwitch');
  if (!sw) return;
  const next = !sw.classList.contains('is-on');
  sw.classList.toggle('is-on', next);
  sw.setAttribute('aria-checked', next ? 'true' : 'false');
}

function syncKmoeModalView() {
  const inCard = document.getElementById('kmoeLoggedInCard');
  const outCard = document.getElementById('kmoeLoggedOutCard');
  const saveBtn = document.getElementById('kmoeSaveBtn');
  if (inCard) inCard.style.display = KM.loggedIn ? 'flex' : 'none';
  if (outCard) outCard.style.display = KM.loggedIn ? 'none' : 'block';
  if (saveBtn) saveBtn.textContent = KM.loggedIn ? '保存设置' : '登录并保存';

  if (KM.loggedIn) {
    const nameEl = document.getElementById('kmoeModalAccount');
    const quotaEl = document.getElementById('kmoeModalQuota');
    const acct = KM.account || {};
    const lvl = acct.level ? `Lv${acct.level}` : '';
    const vipTag = acct.isVip ? ' · VIP' : '';
    if (nameEl) nameEl.textContent = `${KM.accountLabel || '已登录'}${lvl || vipTag ? ` (${lvl}${vipTag})` : ''}`;
    if (quotaEl) {
      const parts = [];
      if (acct.freeQuota && acct.freeQuota.known) {
        let s = `免费余 ${formatKmoeMB(acct.freeQuota.remainingMb)}/${formatKmoeMB(acct.freeQuota.totalMb)}`;
        if (acct.freeQuota.resetDay > 0) s += `（每月${acct.freeQuota.resetDay}日重置）`;
        parts.push(s);
      }
      if (!acct.isVip && acct.dailyLimitMb > 0) {
        parts.push(`今日余 ${formatKmoeMB(acct.dailyRemainingMb)}/${formatKmoeMB(acct.dailyLimitMb)}`);
      }
      if (acct.vipQuota && acct.vipQuota.known) {
        let s = `VIP余 ${formatKmoeMB(acct.vipQuota.remainingMb)}/${formatKmoeMB(acct.vipQuota.totalMb)}`;
        if (acct.vipQuota.resetDay > 0) s += `（每月${acct.vipQuota.resetDay}日重置）`;
        parts.push(s);
      }
      quotaEl.textContent = parts.join(' · ') || '凭证有效';
    }
  }

  const seg = document.getElementById('kmoeAuthSeg');
  const ind = document.getElementById('kmoeAuthInd');
  const isCookie = KM.modalAuthMode === 'cookie';
  if (seg) seg.querySelectorAll('button').forEach((b, i) => b.classList.toggle('active', isCookie ? i === 1 : i === 0));
  if (ind) ind.style.transform = `translateX(${isCookie ? 100 : 0}%)`;
  document.getElementById('kmoeAuthPwdFields')?.classList.toggle('is-active', !isCookie);
  document.getElementById('kmoeAuthCookieFields')?.classList.toggle('is-active', isCookie);

  const advCol = document.getElementById('kmoeAdvCollapse');
  const advArrow = document.getElementById('kmoeAdvArrow');
  if (advCol) advCol.classList.toggle('is-open', KM.modalAdvOpen);
  if (advArrow) advArrow.classList.toggle('is-open', KM.modalAdvOpen);

  const vipRow = document.getElementById('kmoeVipLineRow');
  if (vipRow) vipRow.style.display = (KM.account && KM.account.isVip) ? 'flex' : 'none';
}

function renderKmoeDomainRows() {
  const wrap = document.getElementById('kmoeDomainRows');
  const addBtn = document.getElementById('kmoeAddDomainBtn');
  if (!wrap) return;
  if (!KM.modalDomains.length) KM.modalDomains = [''];
  wrap.innerHTML = KM.modalDomains.map((d, idx) => {
    const pr = KM.modalProbeByIdx[idx];
    let badgeHtml = '';
    if (pr) {
      const cls = pr.pending ? 'is-pending' : (pr.ok ? 'is-ok' : 'is-err');
      badgeHtml = `<span class="zlib-probe-tag ${cls}">${esc(pr.message || (pr.ok ? '可用' : '不可用'))}</span>`;
    }
    return `
      <div class="zlib-domain-row" data-idx="${idx}">
        <div class="zlib-domain-field">
          <input class="sync-input" type="url" autocapitalize="none" autocorrect="off" spellcheck="false" value="${esc(d)}" placeholder="https://你的镜像地址" oninput="onKmoeDomainInput(${idx}, this.value)">
          ${badgeHtml}
        </div>
        ${KM.modalDomains.length > 1 ? `<button type="button" class="mini-btn zlib-domain-del" title="移除" onclick="removeKmoeDomainRow(${idx})"><svg class="ic ic-xs" viewBox="0 0 24 24"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg></button>` : ''}
      </div>`;
  }).join('');
  if (addBtn) addBtn.style.display = KM.modalDomains.length >= 3 ? 'none' : 'inline-flex';
}

function onKmoeDomainInput(idx, val) {
  KM.modalDomains[idx] = val;
  if (KM.modalProbeByIdx[idx]) {
    delete KM.modalProbeByIdx[idx];
    const row = document.querySelector(`#kmoeDomainRows .zlib-domain-row[data-idx="${idx}"]`);
    row?.querySelector('.zlib-probe-tag')?.remove();
  }
}

function addKmoeDomainRow() {
  if (KM.modalDomains.length >= 3) return;
  KM.modalDomains.push('');
  renderKmoeDomainRows();
}

function removeKmoeDomainRow(idx) {
  if (KM.modalDomains.length <= 1) return;
  KM.modalDomains.splice(idx, 1);
  const shifted = {};
  Object.keys(KM.modalProbeByIdx).forEach(k => {
    const i = Number(k);
    if (i < idx) shifted[i] = KM.modalProbeByIdx[i];
    else if (i > idx) shifted[i - 1] = KM.modalProbeByIdx[i];
  });
  KM.modalProbeByIdx = shifted;
  renderKmoeDomainRows();
}

async function probeKmoeDomainsUI() {
  if (KM.modalProbing) return;
  const nonEmptyEntries = [];
  KM.modalDomains.forEach((v, idx) => {
    const trimmed = String(v || '').trim();
    if (trimmed) nonEmptyEntries.push({ idx, value: trimmed });
  });
  if (!nonEmptyEntries.length) {
    toast('请先填写至少一个镜像地址', 'warn');
    return;
  }

  KM.modalProbeByIdx = {};
  nonEmptyEntries.forEach(item => {
    KM.modalProbeByIdx[item.idx] = { pending: true, ok: false, message: '检测中…' };
  });
  renderKmoeDomainRows();

  const btn = document.getElementById('kmoeProbeBtn');
  const proxyUrl = (document.getElementById('kmoeProxyInput')?.value || '').trim();
  KM.modalProbing = true;
  if (btn) {
    btn.disabled = true;
    btn.textContent = '测活中…';
  }
  try {
    const r = await fetch('/api/kmoe/probe', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ domains: nonEmptyEntries.map(x => x.value), proxyUrl }),
    });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok) throw new Error(d.error || '测活失败');
    const res = Array.isArray(d.results) ? d.results : [];
    KM.modalProbeByIdx = {};
    nonEmptyEntries.forEach((entry, i) => {
      if (res[i]) KM.modalProbeByIdx[entry.idx] = res[i];
    });
    renderKmoeDomainRows();
  } catch (e) {
    toast(e.message || '测活失败', 'err');
  } finally {
    KM.modalProbing = false;
    if (btn) {
      btn.disabled = false;
      btn.textContent = '测活';
    }
  }
}

async function saveKmoeModal() {
  if (KM.modalSaving) return;
  const btn = document.getElementById('kmoeSaveBtn');
  const domains = KM.modalDomains.map(x => String(x || '').trim()).filter(Boolean);
  const proxyUrl = (document.getElementById('kmoeProxyInput')?.value || '').trim();
  const covSw = document.getElementById('kmoeCoverSwitch');
  const vipSw = document.getElementById('kmoeVipSwitch');
  const showCover = !!(covSw && (covSw.classList.contains('is-on') || covSw.getAttribute('aria-checked') === 'true'));
  const useVipLine = !!(vipSw && (vipSw.classList.contains('is-on') || vipSw.getAttribute('aria-checked') === 'true'));

  KM.modalSaving = true;
  if (btn) btn.disabled = true;
  try {
    if (!domains.length) throw new Error('请至少填写一个 Kmoe 镜像地址');
    let r;
    if (KM.loggedIn) {
      r = await fetch('/api/kmoe/config', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ domains, proxyUrl, showCover, useVipLine }),
      });
    } else {
      const payload = {
        mode: KM.modalAuthMode,
        domains,
        proxyUrl,
        showCover,
        preferFormat: KM.preferFormat,
      };
      if (KM.modalAuthMode === 'password') {
        payload.email = (document.getElementById('kmoeEmailInput')?.value || '').trim();
        payload.password = document.getElementById('kmoePasswordInput')?.value || '';
        if (!payload.email || !payload.password) throw new Error('请输入 Kmoe 邮箱和密码');
      } else {
        payload.cookieText = (document.getElementById('kmoeCookieInput')?.value || '').trim();
        if (!payload.cookieText) throw new Error('请粘贴 Cookie 内容');
      }
      r = await fetch('/api/kmoe/login', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload),
      });
    }
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok) throw new Error(d.error || '保存失败');
    applyKmoeStatusData(d.status || {});
    closeKmoeModal();
    toast(KM.loggedIn ? 'Kmoe 配置已保存' : '已保存', 'ok');
  } catch (e) {
    toast(e.message || '保存失败', 'err');
  } finally {
    KM.modalSaving = false;
    if (btn) btn.disabled = false;
  }
}

async function logoutKmoe() {
  try {
    const r = await fetch('/api/kmoe/logout', { method: 'POST' });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok) throw new Error(d.error || '退出失败');
    KM.books = [];
    KM.searched = false;
    KM.activeTask = null;
    KM.comicDetail = null;
    KM.failedRetryItems = [];
    KM.followedLoaded = false;
    KM.followedBooks = [];
    KM.followedError = '';
    stopKmoeTaskPolling();
    applyKmoeStatusData(d.status || {});
    KM.modalDomains = KM.domains.length ? KM.domains.slice(0, 3) : [''];
    syncKmoeModalView();
    renderKmoeDomainRows();
    toast('已退出 Kmoe 账号', 'ok');
  } catch (e) {
    toast(e.message || '退出失败', 'err');
  }
}

// ==================== Followed Comics Modal ====================

function openKmoeFollowedModal() {
  if (!KM.configured) {
    openKmoeModal();
    return;
  }
  renderKmoeFollowedBody();
  openModal('kmoeFollowedModal');
  if (!KM.followedLoaded && !KM.followedLoading) {
    loadKmoeFollowed(false);
  }
}

function closeKmoeFollowedModal() {
  closeModal('kmoeFollowedModal');
}

async function loadKmoeFollowed(force) {
  if (KM.followedLoading) return;
  if (KM.followedLoaded && !force) {
    renderKmoeFollowedBody();
    return;
  }
  KM.followedLoading = true;
  KM.followedError = '';
  const refBtn = document.getElementById('kmoeFollowRefreshBtn');
  if (refBtn) {
    refBtn.disabled = true;
    refBtn.classList.add('is-spinning');
  }
  renderKmoeFollowedBody();
  try {
    const r = await fetch('/api/kmoe/followed');
    if (r.status === 401) { closeKmoeFollowedModal(); showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok) throw new Error(d.error || '加载订阅收藏失败');
    KM.followedBooks = Array.isArray(d.books) ? d.books : [];
    KM.followedLoaded = true;
  } catch (e) {
    KM.followedError = e.message || '加载失败';
  } finally {
    KM.followedLoading = false;
    if (refBtn) {
      refBtn.disabled = false;
      refBtn.classList.remove('is-spinning');
    }
    renderKmoeFollowedBody();
  }
}

function renderKmoeFollowedBody() {
  const wrap = document.getElementById('kmoeFollowedList');
  if (!wrap) return;
  if (KM.followedLoading && !KM.followedBooks.length) {
    wrap.innerHTML = `
      <div class="zlib-skel-row"><div class="zlib-skel-main"><div class="zlib-skel-line w-title"></div><div class="zlib-skel-line w-meta"></div></div></div>
      <div class="zlib-skel-row"><div class="zlib-skel-main"><div class="zlib-skel-line w-title"></div><div class="zlib-skel-line w-meta"></div></div></div>`;
    return;
  }
  if (KM.followedError) {
    wrap.innerHTML = `<div class="zlib-home-note" style="color:var(--warn)">${esc(KM.followedError)}</div>`;
    return;
  }
  if (!KM.followedBooks.length) {
    wrap.innerHTML = '<div class="zlib-home-note">Kmoe 账号暂无订阅收藏的漫画</div>';
    return;
  }
  wrap.innerHTML = KM.followedBooks.map((b, idx) => {
    const meta = [b.author, b.latest, b.updatedAt].filter(Boolean).join(' · ') || '点击查看分卷';
    return `
      <div class="bs-res-row zlib-res-row kmoe-res-row" onclick="openKmoeFollowedComic(${idx})">
        <div class="bs-res-main">
          <div class="bs-res-head">
            <span class="bs-res-title">${esc(b.title)}</span>
          </div>
          <div class="bs-res-meta">${esc(meta)}</div>
        </div>
      </div>`;
  }).join('');
}

function openKmoeFollowedComic(idx) {
  const b = KM.followedBooks[idx];
  if (!b) return;
  closeKmoeFollowedModal();
  openKmoeComicByBook(b);
}

initKmoeFormatSelect();
if (typeof syncSearchEngineUI === 'function') syncSearchEngineUI();
