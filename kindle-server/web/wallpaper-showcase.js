/* Dedicated Kindle-Shell Lockscreen Wallpaper Showcase & Filmstrip Controller */

let _wpSwitchGen = 0;
let _wpQueueRunning = false;
let _wpQueuedTask = null;
const _wpPreloadedUrls = new Set();

function enqueueWallpaperTask(taskFn) {
  _wpQueuedTask = taskFn;
  if (_wpQueueRunning) return;
  _wpQueueRunning = true;
  (async () => {
    try {
      while (_wpQueuedTask) {
        const next = _wpQueuedTask;
        _wpQueuedTask = null;
        try {
          await next();
        } catch {
          // Individual tasks handle their own rollback and toast.
        }
      }
    } finally {
      _wpQueueRunning = false;
    }
  })();
}

function preloadImageUrl(url, timeoutMs = 6000) {
  if (!url) return Promise.resolve();
  if (_wpPreloadedUrls.has(url)) return Promise.resolve();
  return new Promise(resolve => {
    let settled = false;
    const finish = (ok) => {
      if (settled) return;
      settled = true;
      clearTimeout(timer);
      if (ok) _wpPreloadedUrls.add(url);
      resolve();
    };
    const timer = setTimeout(() => finish(false), timeoutMs);
    const img = new Image();
    img.onload = () => {
      if (typeof img.decode === 'function') {
        img.decode().catch(() => {}).finally(() => finish(true));
      } else {
        finish(true);
      }
    };
    img.onerror = () => finish(false);
    img.src = url;
  });
}

function getShowcaseWallpaperMode() {
  if (S.wpOptimisticTab) return S.wpOptimisticTab;
  if (S.wpUiTabOverride === 'custom') return 'custom';
  if (S.wpCalendarAuto && S.wpCalendarAuto.enabled && S.wpCalendarAuto.active) return 'calendar';
  if (S.wpReceiptAuto && S.wpReceiptAuto.enabled && S.wpReceiptAuto.active) return 'receipt';
  const mode = S.wpSettings && typeof S.wpSettings.mode === 'number' ? S.wpSettings.mode : 0;
  if (mode === 0) return 'system';
  if (mode === 1) return 'cover';
  return 'custom';
}

function resolveKindleShellVariant() {
  const st = S.status || {};
  const fam = String(st.modelFamily || '').toLowerCase();
  const code = String(st.modelCode || '').toUpperCase();
  if (fam === 'oasis' || code.startsWith('KOA')) return 'oasis';
  if (fam === 'voyage' || code === 'KV') return 'voyage';
  if (fam === 'scribe' || code.startsWith('KS')) return 'scribe';
  if (fam === 'paperwhite' || fam === 'colorsoft' || code.startsWith('PW') || code === 'KCS') return 'paperwhite';
  return 'basic';
}

function buildEinkScreenInnerMarkup() {
  return `<div class="wp-eink-layer" id="wpEinkLayer"></div>
    <div class="wp-eink-loading" id="wpEinkLoading" aria-live="polite">
      <span class="wp-eink-spinner"></span>
      <span class="wp-eink-load-text" id="wpEinkLoadText"></span>
    </div>`;
}

function buildKindleShellMarkup(variant, aspectW, aspectH) {
  const aspectStyle = `aspect-ratio:${aspectW}/${aspectH}`;
  const inner = buildEinkScreenInnerMarkup();
  if (variant === 'oasis') {
    return `<div class="kindle-shell kindle-shell-oasis">
      <div class="kindle-oasis-grid">
        <div class="kindle-oasis-left">
          <div class="kindle-eink kindle-eink-flush" id="wpEinkScreen" style="${aspectStyle}">${inner}</div>
          <div class="kindle-brand-chin">kindle</div>
        </div>
        <div class="kindle-oasis-grip" aria-hidden="true">
          <span class="kindle-oasis-btn"></span>
          <span class="kindle-oasis-btn"></span>
        </div>
      </div>
    </div>`;
  }
  if (variant === 'voyage') {
    return `<div class="kindle-shell kindle-shell-voyage">
      <div class="kindle-voyage-stage">
        <div class="kindle-voyage-press is-left" aria-hidden="true"><i></i><span></span></div>
        <div class="kindle-eink kindle-eink-flush" id="wpEinkScreen" style="${aspectStyle}">${inner}</div>
        <div class="kindle-voyage-press is-right" aria-hidden="true"><i></i><span></span></div>
      </div>
      <div class="kindle-brand-chin">kindle</div>
    </div>`;
  }
  if (variant === 'paperwhite') {
    return `<div class="kindle-shell kindle-shell-pw5">
      <div class="kindle-eink kindle-eink-flush" id="wpEinkScreen" style="${aspectStyle}">${inner}</div>
      <div class="kindle-brand-chin">kindle</div>
      <div class="kindle-glass-sheen" aria-hidden="true"></div>
    </div>`;
  }
  if (variant === 'scribe') {
    return `<div class="kindle-shell kindle-shell-scribe">
      <div class="kindle-scribe-grid">
        <div class="kindle-scribe-spine" aria-hidden="true"></div>
        <div class="kindle-eink kindle-eink-flush" id="wpEinkScreen" style="${aspectStyle}">${inner}</div>
      </div>
      <div class="kindle-brand-chin">kindle</div>
    </div>`;
  }
  return `<div class="kindle-shell kindle-shell-kt6">
    <div class="kindle-recess-well">
      <div class="kindle-eink kindle-eink-recessed" id="wpEinkScreen" style="${aspectStyle}">${inner}</div>
    </div>
    <div class="kindle-brand-chin">kindle</div>
  </div>`;
}

function resolveEffectiveCustomState() {
  const list = Array.isArray(S.wallpapers) ? S.wallpapers : [];
  const cfg = S.wpSettings || { mode: 0, rotate: false, name: '' };
  const canRotate = list.length >= 2;
  const rotating = (S.wpOptimisticRotate !== null && S.wpOptimisticRotate !== undefined)
    ? (!!S.wpOptimisticRotate && canRotate)
    : (cfg.mode === 2 && !!cfg.rotate && canRotate);
  const targetName = S.wpOptimisticCustomName || (cfg.mode === 2 ? cfg.name : '') || '';
  const activeItem = list.find(it => (
    targetName ? it.name.toLowerCase() === targetName.toLowerCase() : !!it.active
  )) || list[0] || null;
  return {
    list,
    count: list.length,
    canRotate,
    rotating,
    activeName: rotating ? '' : (activeItem ? activeItem.name : ''),
    activeItem
  };
}

function buildShowcaseScreenState(tab) {
  if (tab === 'calendar') {
    const ca = S.wpCalendarAuto || {};
    const ver = [ca.lastRenderedAt || 0, ca.lastQuoteHash || '', ca.lastDate || ''].join('-');
    if (ca.enabled && ca.active) {
      const src = '/api/wallpapers/file?name=' + encodeURIComponent('daily-calendar.png') + '&v=' + encodeURIComponent(ver);
      return {
        key: 'calendar:' + ver,
        preloadSrc: src,
        html: `<img class="wp-eink-img" src="${src}" alt="阅读日历休眠壁纸">`
      };
    }
    return {
      key: 'calendar:pending',
      html: `<div class="wp-eink-placeholder">
        <div class="wp-eink-ph-title">阅读日历</div>
        <div class="wp-eink-ph-sub">每次锁屏自动换一句你的书摘</div>
      </div>`
    };
  }

  if (tab === 'receipt') {
    const ra = S.wpReceiptAuto || {};
    const ver = [ra.lastRenderedAt || 0, ra.templateFont || ''].join('-');
    if (ra.enabled && ra.active) {
      const src = '/api/wallpapers/file?name=' + encodeURIComponent('reading-receipt.png') + '&v=' + encodeURIComponent(ver);
      return {
        key: 'receipt:' + ver,
        preloadSrc: src,
        html: `<img class="wp-eink-img" src="${src}" alt="阅读小票休眠壁纸">`
      };
    }
    return {
      key: 'receipt:pending',
      html: `<div class="wp-eink-placeholder">
        <div class="wp-eink-ph-title">READ RECEIPT</div>
        <div class="wp-eink-ph-sub">实时展示阅读进度与统计</div>
      </div>`
    };
  }

  if (tab === 'custom') {
    const { activeItem } = resolveEffectiveCustomState();
    if (!activeItem) {
      return {
        key: 'custom:empty',
        html: `<div class="wp-eink-placeholder">
          <svg class="ic" style="width:28px;height:28px;opacity:0.55" viewBox="0 0 24 24"><rect x="3" y="3" width="18" height="18" rx="2"/><circle cx="8.5" cy="8.5" r="1.5"/><polyline points="21 15 16 10 5 21"/></svg>
          <div class="wp-eink-ph-title">暂无自定义壁纸</div>
          <div class="wp-eink-ph-sub">请在下方点击「+ 上传」</div>
        </div>`
      };
    }
    const ver = activeItem.modTime || activeItem.size || '';
    const src = '/api/wallpapers/file?name=' + encodeURIComponent(activeItem.name) + '&v=' + encodeURIComponent(ver);
    return {
      key: 'custom:' + activeItem.name + ':' + ver,
      preloadSrc: src,
      html: `<img class="wp-eink-img is-mono" src="${src}" alt="${esc(activeItem.name)}">`
    };
  }

  if (tab === 'cover') {
    const rb = S.status && S.status.recentBook;
    if (rb && rb.hasCover && rb.coverFile) {
      const src = '/api/shelf/cover?file=' + encodeURIComponent(rb.coverFile);
      return {
        key: 'cover:img:' + rb.coverFile,
        preloadSrc: src,
        html: `<img class="wp-eink-img is-mono" src="${src}" alt="${esc(rb.name || '书籍封面')}">`
      };
    }
    if (rb && rb.name) {
      return {
        key: 'cover:typo:' + rb.name + ':' + (rb.author || ''),
        html: `<div class="wp-eink-cover-typo">
          <div class="wp-eink-cover-kicker">CURRENTLY READING</div>
          <div class="wp-eink-cover-center">
            <span class="wp-eink-cover-rule"></span>
            <div class="wp-eink-cover-title">${esc(rb.name)}</div>
            ${rb.author ? `<div class="wp-eink-cover-author">${esc(rb.author)}</div>` : ''}
            <span class="wp-eink-cover-rule"></span>
          </div>
          <div class="wp-eink-cover-foot">KINDLE LEGADO · 书籍封面</div>
        </div>`
      };
    }
    return {
      key: 'cover:empty',
      html: `<div class="wp-eink-placeholder">
        <div class="wp-eink-ph-title">书籍封面</div>
        <div class="wp-eink-ph-sub">休眠时自动展示当前在读书籍封面</div>
      </div>`
    };
  }

  return {
    key: 'system:default',
    html: `<div class="wp-eink-system">
      <svg class="wp-eink-sys-svg" viewBox="0 0 200 260" fill="none">
        <rect x="16" y="16" width="168" height="228" stroke="#c8c6bf" stroke-width="1"/>
        <path d="M100 58 L126 118 L112 160 L88 160 L74 118 Z" fill="#2d2f33"/>
        <line x1="100" y1="58" x2="100" y2="112" stroke="#f0efe9" stroke-width="2"/>
        <circle cx="100" cy="114" r="5" fill="#f0efe9"/>
        <rect x="84" y="164" width="32" height="8" rx="2" fill="#6f7176"/>
        <line x1="56" y1="196" x2="144" y2="196" stroke="#8a8c91" stroke-width="1"/>
        <line x1="72" y1="208" x2="128" y2="208" stroke="#b3b4b8" stroke-width="1"/>
      </svg>
      <div class="wp-eink-sys-label">KINDLE SYSTEM SCREENSAVER</div>
    </div>`
  };
}

function syncShowcaseLoadingOverlay() {
  const overlay = document.getElementById('wpEinkLoading');
  const txt = document.getElementById('wpEinkLoadText');
  if (!overlay) return;
  const label = S.wpLoadingLabel || '';
  if (txt && label) txt.textContent = label;
  overlay.classList.toggle('is-visible', !!label);
}

function swapShowcaseScreenLayer(nextScreen, animateFade) {
  const layer = document.getElementById('wpEinkLayer');
  if (!layer || !nextScreen) return;
  if (S._wpScreenKey === nextScreen.key) return;

  const applySwap = () => {
    if (S._wpScreenKey === nextScreen.key) return;
    S._wpScreenKey = nextScreen.key;
    if (animateFade) {
      layer.classList.add('is-entering');
      layer.innerHTML = nextScreen.html;
      requestAnimationFrame(() => {
        requestAnimationFrame(() => {
          layer.classList.remove('is-entering');
        });
      });
    } else {
      layer.classList.remove('is-entering');
      layer.innerHTML = nextScreen.html;
    }
  };

  if (nextScreen.preloadSrc && !_wpPreloadedUrls.has(nextScreen.preloadSrc)) {
    const targetKey = nextScreen.key;
    preloadImageUrl(nextScreen.preloadSrc).then(() => {
      if (getShowcaseWallpaperMode() && S._wpScreenKey !== targetKey) {
        const curNext = buildShowcaseScreenState(getShowcaseWallpaperMode());
        if (curNext.key === targetKey) {
          applySwap();
        }
      }
    });
    return;
  }
  applySwap();
}

function renderWallpaperShowcase(animateFade) {
  const card = document.getElementById('wpShowcaseCard');
  if (!card) return;

  const activeTab = getShowcaseWallpaperMode();

  document.querySelectorAll('#wpModePillBar .wp-pill').forEach(btn => {
    const isSel = btn.dataset.wpTab === activeTab;
    btn.classList.toggle('is-active', isSel);
    btn.setAttribute('aria-selected', isSel ? 'true' : 'false');
    btn.disabled = false;
  });

  // Render hardware bezel only when model/screen geometry changes
  const stage = document.getElementById('wpDeviceStage');
  const caption = document.getElementById('wpDeviceCaption');
  if (stage) {
    const variant = resolveKindleShellVariant();
    const rawSize = typeof parseKindleScreenSize === 'function' ? parseKindleScreenSize() : { w: 1072, h: 1448 };
    const pw = Math.min(rawSize.w, rawSize.h);
    const ph = Math.max(rawSize.w, rawSize.h);
    const shellKey = `${variant}:${pw}x${ph}`;
    if (S._wpShellKey !== shellKey || !document.getElementById('wpEinkLayer')) {
      stage.innerHTML = buildKindleShellMarkup(variant, pw, ph);
      S._wpShellKey = shellKey;
      S._wpScreenKey = '';
    }

    syncShowcaseLoadingOverlay();

    // While waiting for calendar/receipt generation, keep the current screen layer under the spinner overlay.
    const waitingDynamicGen = !!S.wpLoadingLabel && (activeTab === 'calendar' || activeTab === 'receipt');
    if (!waitingDynamicGen) {
      const nextScreen = buildShowcaseScreenState(activeTab);
      swapShowcaseScreenLayer(nextScreen, animateFade !== false);
    }
  }

  if (caption) {
    const st = S.status || {};
    const modelBase = String(st.model || st.deviceName || 'Kindle').trim();
    const code = String(st.modelCode || '').trim();
    if (code && !modelBase.toUpperCase().includes(code.toUpperCase())) {
      caption.textContent = `${modelBase} · ${code}`;
    } else {
      caption.textContent = modelBase;
    }
  }

  renderCustomFilmstripDock(activeTab === 'custom');
  renderWallpaperManageModal();
}

function renderCustomFilmstripDock(visible) {
  const dock = document.getElementById('wpCustomDock');
  if (!dock) return;
  dock.classList.toggle('is-open', !!visible);
  if (!visible) return;

  const { list, count, canRotate, rotating, activeName } = resolveEffectiveCustomState();

  const countEl = document.getElementById('wpDockCount');
  if (countEl) countEl.textContent = `共 ${count} 张`;

  const manageBtn = document.getElementById('wpManageAllBtn');
  if (manageBtn) manageBtn.style.display = count >= 6 ? 'inline-flex' : 'none';

  const rotHint = document.getElementById('wpRotateHint');
  if (rotHint) rotHint.style.display = canRotate ? 'none' : 'inline';

  const rotSw = document.getElementById('wpRotateSwitch');
  if (rotSw) {
    rotSw.classList.toggle('is-on', rotating);
    rotSw.setAttribute('aria-checked', rotating ? 'true' : 'false');
    rotSw.disabled = !canRotate;
    rotSw.title = !canRotate ? '至少上传 2 张壁纸才可开启轮换' : (rotating ? '关闭自动轮换' : '开启自动轮换');
  }

  const strip = document.getElementById('wpFilmstrip');
  if (!strip) return;

  const uploadBtnHtml = `<button type="button" class="wp-film-upload" title="上传自定义壁纸" onclick="document.getElementById('wpInput').click()">
    <svg class="ic ic-sm" viewBox="0 0 24 24"><line x1="12" y1="5" x2="12" y2="19"/><line x1="5" y1="12" x2="19" y2="12"/></svg>
    <span>上传</span>
  </button>`;

  if (count === 0) {
    strip.innerHTML = uploadBtnHtml + `<span class="wp-film-empty-hint">上传图片后即刻设为休眠壁纸</span>`;
    return;
  }

  const thumbsHtml = list.map((it, idx) => {
    const ver = it.modTime || it.size || '';
    const src = '/api/wallpapers/file?name=' + encodeURIComponent(it.name) + '&v=' + encodeURIComponent(ver);
    const isActive = !rotating && activeName && it.name.toLowerCase() === activeName.toLowerCase();
    const shortName = it.name.replace(/\.[^.]+$/, '');
    const checkHtml = isActive
      ? `<span class="wp-film-check" aria-hidden="true"><svg viewBox="0 0 24 24"><polyline points="20 6 9 17 4 12"/></svg></span>`
      : '';
    return `<div class="wp-film-thumb${isActive ? ' is-active' : ''}" data-film-idx="${idx}" title="${esc(shortName)}" onclick="selectShowcaseWallpaper(${idx})">
      <img src="${src}" loading="lazy" alt="${esc(shortName)}">
      ${checkHtml}
      <button type="button" class="wp-film-del" title="删除壁纸" aria-label="删除 ${esc(shortName)}" onclick="event.stopPropagation();deleteWallpaper(${idx})">
        <svg viewBox="0 0 24 24"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>
      </button>
    </div>`;
  }).join('');

  strip.innerHTML = uploadBtnHtml + thumbsHtml;
}

function renderWallpaperManageModal() {
  const modal = document.getElementById('wpManageModal');
  if (!modal || !modal.classList.contains('is-open')) return;

  const { list, count, rotating, activeName } = resolveEffectiveCustomState();
  const titleEl = document.getElementById('wpManageTitle');
  if (titleEl) titleEl.textContent = `全部自定义壁纸 (${count})`;

  const grid = document.getElementById('wpManageGrid');
  if (!grid) return;
  if (!count) {
    grid.innerHTML = `<div class="empty" style="grid-column:1/-1">暂无自定义壁纸</div>`;
    return;
  }

  grid.innerHTML = list.map((it, idx) => {
    const ver = it.modTime || it.size || '';
    const src = '/api/wallpapers/file?name=' + encodeURIComponent(it.name) + '&v=' + encodeURIComponent(ver);
    const isCurrent = !rotating && activeName && it.name.toLowerCase() === activeName.toLowerCase();
    const shortName = it.name.replace(/\.[^.]+$/, '');
    const badgeHtml = isCurrent ? `<span class="wp-active-badge">使用中</span>` : '';
    return `<div class="wp-item${isCurrent ? ' is-active' : ''}" onclick="selectShowcaseWallpaper(${idx})" title="${esc(shortName)}">
      ${badgeHtml}
      <button type="button" class="wp-del-btn" title="删除壁纸" aria-label="删除 ${esc(shortName)}" onclick="event.stopPropagation();deleteWallpaper(${idx})">
        <svg class="ic" viewBox="0 0 24 24"><polyline points="3 6 5 6 21 6"/><path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/></svg>
      </button>
      <img src="${src}" loading="lazy" alt="${esc(shortName)}">
      <div class="wp-item-bar">
        <span class="wp-item-name">${esc(shortName)}</span>
      </div>
    </div>`;
  }).join('');
}

function openWallpaperManageModal() {
  openModal('wpManageModal');
  renderWallpaperManageModal();
}

function clearShowcaseOptimistic() {
  S.wpOptimisticTab = '';
  S.wpOptimisticCustomName = '';
  S.wpOptimisticRotate = null;
  S.wpLoadingLabel = '';
}

function selectShowcaseWallpaperMode(tab) {
  const curTab = getShowcaseWallpaperMode();
  if (tab === curTab && !S.wpLoadingLabel) return;

  const gen = ++_wpSwitchGen;
  S.wpOptimisticTab = tab;
  S.wpOptimisticCustomName = '';
  S.wpOptimisticRotate = null;
  S.wpUiTabOverride = (tab === 'custom' && (!S.wallpapers || S.wallpapers.length === 0)) ? 'custom' : '';
  S.wpLoadingLabel = tab === 'calendar' ? '正在生成日历…' : (tab === 'receipt' ? '正在生成小票…' : '');
  renderWallpaperShowcase(true);

  if (tab === 'custom' && (!S.wallpapers || S.wallpapers.length === 0)) {
    enqueueWallpaperTask(async () => {
      if (gen !== _wpSwitchGen) return;
      S.wpUiTabOverride = 'custom';
      clearShowcaseOptimistic();
      renderWallpaperShowcase(false);
    });
    return;
  }

  enqueueWallpaperTask(async () => {
    if (gen !== _wpSwitchGen) return;
    try {
      if (tab === 'system' || tab === 'cover' || tab === 'custom') {
        const modeMap = { system: 0, cover: 1, custom: 2 };
        const res = await patchWallpaperSettings(
          { mode: modeMap[tab], disableAuto: true },
          '',
          { silent: true, isCurrentGen: () => gen === _wpSwitchGen }
        );
        if (!res || res.aborted || gen !== _wpSwitchGen) return;
        clearShowcaseOptimistic();
        renderWallpaperShowcase(true);
        return;
      }

      if (tab === 'calendar') {
        const r = await fetch('/api/wallpapers/calendar-auto', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ enabled: true })
        });
        if (r.status === 401) { showAuthGate(); return; }
        const d = await r.json().catch(() => ({}));
        if (!r.ok || !d.ok) throw new Error(d.error || '切换日历失败');
        if (gen !== _wpSwitchGen) return;

        if (d.calendarAuto) S.wpCalendarAuto = d.calendarAuto;
        if (d.receiptAuto) S.wpReceiptAuto = d.receiptAuto;
        if (d.settings) {
          S.wpSettings = { mode: d.settings.mode, rotate: !!d.settings.rotate, name: d.settings.name || '' };
        }
        S.wpUiTabOverride = '';
        S.wallpapers.forEach(w => { w.active = false; });
        if (d.status && typeof syncRunModePillFromStatus === 'function') syncRunModePillFromStatus(d.status);

        const nextScr = buildShowcaseScreenState('calendar');
        if (nextScr.preloadSrc) await preloadImageUrl(nextScr.preloadSrc);
        if (gen !== _wpSwitchGen) return;

        clearShowcaseOptimistic();
        renderWallpaperShowcase(true);
        return;
      }

      if (tab === 'receipt') {
        if (typeof enableReceiptAutoWallpaper !== 'function') return;
        const res = await enableReceiptAutoWallpaper({
          fromShowcase: true,
          isCurrentGen: () => gen === _wpSwitchGen,
          onStage: (lbl) => {
            if (gen === _wpSwitchGen) {
              S.wpLoadingLabel = lbl;
              syncShowcaseLoadingOverlay();
            }
          }
        });
        if (!res || res.aborted || gen !== _wpSwitchGen) return;
        const d = res.data || {};
        S.wpReceiptAuto = d.receiptAuto || { enabled: true, active: true };
        S.wpCalendarAuto = d.calendarAuto || { enabled: false, active: false };
        if (d.settings) {
          S.wpSettings = { mode: d.settings.mode, rotate: !!d.settings.rotate, name: d.settings.name || '' };
        }
        S.wpUiTabOverride = '';
        S.wallpapers.forEach(w => { w.active = false; });
        if (d.status && typeof syncRunModePillFromStatus === 'function') syncRunModePillFromStatus(d.status);

        const nextScr = buildShowcaseScreenState('receipt');
        if (nextScr.preloadSrc) await preloadImageUrl(nextScr.preloadSrc);
        if (gen !== _wpSwitchGen) return;

        clearShowcaseOptimistic();
        renderWallpaperShowcase(true);
      }
    } catch (e) {
      if (gen !== _wpSwitchGen) return;
      clearShowcaseOptimistic();
      S.wpUiTabOverride = '';
      renderWallpaperShowcase(true);
      toast(e.message || '切换失败', 'err');
    }
  });
}

function selectShowcaseWallpaper(idx) {
  const it = S.wallpapers[idx];
  if (!it) return;

  const gen = ++_wpSwitchGen;
  S.wpOptimisticTab = 'custom';
  S.wpOptimisticCustomName = it.name;
  S.wpOptimisticRotate = false;
  S.wpLoadingLabel = '';
  S.wpUiTabOverride = '';
  renderWallpaperShowcase(true);

  enqueueWallpaperTask(async () => {
    if (gen !== _wpSwitchGen) return;
    try {
      const res = await patchWallpaperSettings(
        { mode: 2, rotate: false, name: it.name, disableAuto: true },
        '',
        { silent: true, isCurrentGen: () => gen === _wpSwitchGen }
      );
      if (!res || res.aborted || gen !== _wpSwitchGen) return;
      clearShowcaseOptimistic();
      renderWallpaperShowcase(false);
    } catch (e) {
      if (gen !== _wpSwitchGen) return;
      clearShowcaseOptimistic();
      renderWallpaperShowcase(true);
      toast(e.message || '更新壁纸设置失败', 'err');
    }
  });
}

function toggleShowcaseWallpaperRotate() {
  if (!Array.isArray(S.wallpapers) || S.wallpapers.length < 2) return;
  const { rotating } = resolveEffectiveCustomState();
  const next = !rotating;

  const gen = ++_wpSwitchGen;
  S.wpOptimisticTab = 'custom';
  S.wpOptimisticRotate = next;
  S.wpOptimisticCustomName = '';
  S.wpLoadingLabel = '';
  S.wpUiTabOverride = '';
  renderWallpaperShowcase(false);

  enqueueWallpaperTask(async () => {
    if (gen !== _wpSwitchGen) return;
    try {
      const res = await patchWallpaperSettings(
        { mode: 2, rotate: next, disableAuto: true },
        '',
        { silent: true, isCurrentGen: () => gen === _wpSwitchGen }
      );
      if (!res || res.aborted || gen !== _wpSwitchGen) return;
      clearShowcaseOptimistic();
      renderWallpaperShowcase(false);
    } catch (e) {
      if (gen !== _wpSwitchGen) return;
      clearShowcaseOptimistic();
      renderWallpaperShowcase(false);
      toast(e.message || '更新壁纸设置失败', 'err');
    }
  });
}
