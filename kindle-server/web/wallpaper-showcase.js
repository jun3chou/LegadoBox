/* Dedicated Kindle-Shell Lockscreen Wallpaper Showcase & Filmstrip Controller */

let _wpSwitchGen = 0;
let _wpQueueRunning = false;
let _wpQueuedTask = null;
let _wpCoalesceTimer = null;
let _wpFadeSeq = 0;
const _wpPreloadedUrls = new Set();
const _wpReceiptPreviewCache = new Map();
const WP_RECEIPT_CACHE_MAX = 8;
let _wpReceiptInlinePreview = { key: '', optKey: '', dataUrl: '', isLive: false };

function buildReceiptOptionKey(cfg) {
  const c = cfg || (typeof getEffectiveReceiptConfig === 'function' ? getEffectiveReceiptConfig() : {});
  const style = String(c.style || 'current_book');
  let optsPart = '';
  if (style === 'current_book') {
    optsPart = [
      c.showNote ? 1 : 0,
      c.showEstRemain ? 1 : 0,
      c.leftMetric || 'today',
      c.rightMetric || 'book'
    ].join('|');
  } else if (style === 'period_receipt') {
    optsPart = [
      c.billPeriod || 'week',
      c.billLimit || 5,
      c.billShowExcerpt ? 1 : 0,
      c.billShowProgress ? 1 : 0
    ].join('|');
  } else if (style === 'reading_calendar') {
    optsPart = [
      c.calWeekStart || 'mon',
      c.calShowDailyMin ? 1 : 0,
      c.calMaxBars || 2
    ].join('|');
  } else {
    optsPart = [
      c.pulseRange || '16w',
      c.pulseShowTodayWeek ? 1 : 0,
      c.pulseShowCurrent ? 1 : 0,
      c.pulseShowTop ? 1 : 0,
      c.pulseTopMode || 'year'
    ].join('|');
  }
  return style + '::' + optsPart;
}

function buildReceiptPreviewCacheKey(cfg) {
  const c = cfg || (typeof getEffectiveReceiptConfig === 'function' ? getEffectiveReceiptConfig() : {});
  const st = (typeof S !== 'undefined' && S && S.status) ? S.status : {};
  const ra = (typeof S !== 'undefined' && S && S.wpReceiptAuto) ? S.wpReceiptAuto : {};
  const book = st.recentBook || {};
  const rt = st.readingTime || {};
  const bookId = String(book.id || ra.lastRenderedBook || '');
  const pct = Number(book.progressPct != null ? book.progressPct : (book.progress || 0));
  const todaySec = Number(rt.todaySec || 0);
  const totalSec = Number(rt.totalSec || 0);
  const style = String(c.style || 'current_book');
  const optKey = buildReceiptOptionKey(c);
  const noteSuffix = style === 'current_book' ? ('|' + String(ra.lastNoteQuote || '')) : '';
  return [bookId, pct, todaySec, totalSec, optKey + noteSuffix].join('::');
}

function rememberReceiptPreviewDataUrl(cfg, dataUrl) {
  if (typeof dataUrl !== 'string' || !dataUrl.startsWith('data:image/png;base64,')) return '';
  const key = buildReceiptPreviewCacheKey(cfg);
  const optKey = buildReceiptOptionKey(cfg);
  if (_wpReceiptPreviewCache.has(key)) {
    _wpReceiptPreviewCache.delete(key);
  }
  _wpReceiptPreviewCache.set(key, dataUrl);
  while (_wpReceiptPreviewCache.size > WP_RECEIPT_CACHE_MAX) {
    const oldestKey = _wpReceiptPreviewCache.keys().next().value;
    if (oldestKey === undefined) break;
    _wpReceiptPreviewCache.delete(oldestKey);
  }
  _wpReceiptInlinePreview = { key, optKey, dataUrl, isLive: false };
  return key;
}

function refreshReceiptLivePreviewOnCoverReady() {
  if (!_wpReceiptInlinePreview.isLive || typeof renderReceiptLivePreviewDataUrl !== 'function') return;
  if (typeof getShowcaseWallpaperMode === 'function' && getShowcaseWallpaperMode() !== 'receipt') return;
  const cfg = getEffectiveReceiptConfig();
  const cacheKey = buildReceiptPreviewCacheKey(cfg);
  const optKey = buildReceiptOptionKey(cfg);
  if (_wpReceiptInlinePreview.optKey !== optKey) return;
  const nextUrl = renderReceiptLivePreviewDataUrl(cfg);
  if (!nextUrl) return;
  _wpReceiptInlinePreview = { key: cacheKey, optKey, dataUrl: nextUrl, isLive: true };
  swapShowcaseScreenLayer(buildShowcaseScreenState('receipt'), false);
}

function cancelReceiptCoalesceTimer() {
  if (_wpCoalesceTimer) {
    clearTimeout(_wpCoalesceTimer);
    _wpCoalesceTimer = null;
  }
}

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

const SHOWCASE_APPEARANCE_KEY = 'kd_shell_appearance_v1';

// Official Kindle colorway & finish profiles for realistic bezel preview.
const SHOWCASE_MODEL_PROFILES = {
  kt6: {
    id: 'kt6',
    shortLabel: '2024 青春版 (KT6)',
    shellKind: 'kt6',
    recessed: true,
    defaultColor: 'matcha',
    colors: [
      {
        id: 'matcha', name: '抹茶绿', material: '哑光磨砂',
        hi: '#AEC69F', mid: '#96B186', lo: '#7E996D', well: '#5B724E',
        border: 'rgba(255,255,255,0.34)', chin: 'rgba(34,48,28,0.58)',
        defaultSheen: 26, grain: 0.06,
        swatch: 'radial-gradient(circle at 32% 28%, #C4DCBA 0%, #98B287 58%, #779266 100%)'
      },
      {
        id: 'black', name: '经典黑', material: '哑光磨砂',
        hi: '#282A2F', mid: '#1E1F23', lo: '#141518', well: '#0E0F12',
        border: 'rgba(255,255,255,0.11)', chin: 'rgba(255,255,255,0.46)',
        defaultSheen: 24, grain: 0.065,
        swatch: 'radial-gradient(circle at 32% 28%, #3B3E45 0%, #202226 60%, #121316 100%)'
      },
      {
        id: 'denim', name: '牛仔蓝', material: '哑光磨砂',
        hi: '#566E8B', mid: '#435873', lo: '#30435B', well: '#1F2D3F',
        border: 'rgba(255,255,255,0.18)', chin: 'rgba(255,255,255,0.52)',
        defaultSheen: 26, grain: 0.06,
        swatch: 'radial-gradient(circle at 32% 28%, #6B84A3 0%, #445974 58%, #2C3D54 100%)'
      }
    ]
  },
  kt7: {
    id: 'kt7',
    shortLabel: '2026 青春版 (KT7)',
    shellKind: 'kt7',
    recessed: false,
    defaultColor: 'alpine_sky',
    colors: [
      {
        id: 'graphite', name: '石墨黑', material: '细腻哑光',
        hi: '#373940', mid: '#2A2C32', lo: '#1D1F23',
        border: 'rgba(255,255,255,0.12)', chin: 'rgba(255,255,255,0.48)',
        defaultSheen: 30, grain: 0.05,
        swatch: 'radial-gradient(circle at 32% 28%, #4C4F57 0%, #2C2E34 60%, #1B1C20 100%)'
      },
      {
        id: 'ube', name: '香芋紫', material: '细腻哑光',
        hi: '#88779F', mid: '#716087', lo: '#5B4B70',
        border: 'rgba(255,255,255,0.22)', chin: 'rgba(255,255,255,0.54)',
        defaultSheen: 32, grain: 0.05,
        swatch: 'radial-gradient(circle at 32% 28%, #A08FB8 0%, #736289 58%, #544568 100%)'
      },
      {
        id: 'alpine_sky', name: '高山蓝', material: '阳极氧化铝',
        hi: '#ACC5DC', mid: '#8FAAC4', lo: '#7491AD',
        border: 'rgba(255,255,255,0.46)', chin: 'rgba(26,42,58,0.56)',
        defaultSheen: 64, grain: 0.032,
        swatch: 'radial-gradient(circle at 32% 28%, #C7DDF0 0%, #8FAAC4 58%, #6D8AA6 100%)'
      },
      {
        id: 'seaglass', name: '海玻璃绿', material: '阳极氧化铝',
        hi: '#B3D0C9', mid: '#97B7AE', lo: '#7C9E95',
        border: 'rgba(255,255,255,0.48)', chin: 'rgba(26,48,42,0.56)',
        defaultSheen: 68, grain: 0.032,
        swatch: 'radial-gradient(circle at 32% 28%, #CBE5DE 0%, #96B7AE 58%, #73958C 100%)'
      }
    ]
  },
  pw5: {
    id: 'pw5',
    shortLabel: 'Paperwhite 5',
    shellKind: 'pw5',
    recessed: false,
    defaultColor: 'black',
    colors: [
      {
        id: 'black', name: '经典黑', material: '类肤哑光',
        hi: '#26282D', mid: '#1B1C20', lo: '#111215',
        border: 'rgba(255,255,255,0.12)', chin: 'rgba(255,255,255,0.45)',
        defaultSheen: 34, grain: 0.042,
        swatch: 'radial-gradient(circle at 32% 28%, #393C44 0%, #1D1F24 60%, #101114 100%)'
      },
      {
        id: 'agave', name: '龙舌兰绿', material: '类肤哑光',
        hi: '#6B857B', mid: '#4E665D', lo: '#384D45',
        border: 'rgba(255,255,255,0.22)', chin: 'rgba(240,248,244,0.54)',
        defaultSheen: 36, grain: 0.04,
        swatch: 'radial-gradient(circle at 32% 28%, #839D93 0%, #4E665D 58%, #344941 100%)'
      },
      {
        id: 'denim', name: '牛仔蓝', material: '类肤哑光',
        hi: '#516682', mid: '#3E5069', lo: '#2C3B50',
        border: 'rgba(255,255,255,0.20)', chin: 'rgba(255,255,255,0.52)',
        defaultSheen: 36, grain: 0.04,
        swatch: 'radial-gradient(circle at 32% 28%, #677E9C 0%, #3E5069 58%, #29384D 100%)'
      }
    ]
  },
  pw6: {
    id: 'pw6',
    shortLabel: 'Paperwhite 6 / 2026',
    shellKind: 'pw6',
    recessed: false,
    defaultColor: 'm_jade',
    colors: [
      {
        id: 'm_black', name: '金属黑', material: '金属漆',
        hi: '#272930', mid: '#191B20', lo: '#0F1013',
        border: 'rgba(255,255,255,0.14)', chin: 'rgba(255,255,255,0.45)',
        defaultSheen: 56, grain: 0.03,
        swatch: 'radial-gradient(circle at 32% 28%, #3B3E47 0%, #1B1D22 60%, #0E0F12 100%)'
      },
      {
        id: 'm_jade', name: '金属翡翠绿', material: '金属漆',
        hi: '#61877B', mid: '#4A6B60', lo: '#365249',
        border: 'rgba(255,255,255,0.25)', chin: 'rgba(240,250,246,0.58)',
        defaultSheen: 64, grain: 0.03,
        swatch: 'radial-gradient(circle at 32% 28%, #79A093 0%, #4C6E63 58%, #324C43 100%)'
      },
      {
        id: 'm_raspberry', name: '金属树莓红', material: '金属漆',
        hi: '#AF4967', mid: '#923450', lo: '#73223B',
        border: 'rgba(255,255,255,0.24)', chin: 'rgba(255,235,240,0.58)',
        defaultSheen: 64, grain: 0.03,
        swatch: 'radial-gradient(circle at 32% 28%, #C75D7D 0%, #943551 58%, #6D2037 100%)'
      },
      {
        id: 'pw_seaglass', name: '海玻璃绿 (2026)', material: '阳极氧化铝',
        hi: '#B1CFC7', mid: '#95B5AC', lo: '#7B9C93',
        border: 'rgba(255,255,255,0.46)', chin: 'rgba(26,48,42,0.56)',
        defaultSheen: 68, grain: 0.032,
        swatch: 'radial-gradient(circle at 32% 28%, #C8E3DC 0%, #95B5AC 58%, #71938A 100%)'
      }
    ]
  },
  colorsoft: {
    id: 'colorsoft',
    shortLabel: 'Colorsoft',
    shellKind: 'colorsoft',
    recessed: false,
    defaultColor: 'm_black',
    colors: [
      {
        id: 'm_black', name: '金属黑', material: '金属漆',
        hi: '#272930', mid: '#191B20', lo: '#0F1013',
        border: 'rgba(255,255,255,0.14)', chin: 'rgba(255,255,255,0.45)',
        defaultSheen: 56, grain: 0.03,
        swatch: 'radial-gradient(circle at 32% 28%, #3B3E47 0%, #1B1D22 60%, #0E0F12 100%)'
      },
      {
        id: 'm_jade', name: '金属翡翠绿', material: '金属漆',
        hi: '#61877B', mid: '#4A6B60', lo: '#365249',
        border: 'rgba(255,255,255,0.25)', chin: 'rgba(240,250,246,0.58)',
        defaultSheen: 64, grain: 0.03,
        swatch: 'radial-gradient(circle at 32% 28%, #79A093 0%, #4C6E63 58%, #324C43 100%)'
      },
      {
        id: 'fig', name: '无花果', material: '金属磨砂',
        hi: '#764B5E', mid: '#5D3748', lo: '#462635',
        border: 'rgba(255,255,255,0.20)', chin: 'rgba(255,236,244,0.52)',
        defaultSheen: 54, grain: 0.036,
        swatch: 'radial-gradient(circle at 32% 28%, #8E5F74 0%, #5E3849 58%, #3F212F 100%)'
      }
    ]
  },
  oasis: {
    id: 'oasis',
    shortLabel: 'Oasis',
    shellKind: 'oasis',
    recessed: false,
    defaultColor: 'o_champagne',
    colors: [
      {
        id: 'o_graphite', name: '石墨灰', material: '阳极氧化铝',
        hi: '#4E525C', mid: '#3A3D44', lo: '#27292E',
        btnHi: '#5F636E', btnLo: '#2A2C32',
        border: 'rgba(255,255,255,0.20)', chin: 'rgba(255,255,255,0.48)',
        defaultSheen: 66, grain: 0.03,
        swatch: 'radial-gradient(circle at 32% 28%, #636874 0%, #3C3F46 58%, #25272C 100%)'
      },
      {
        id: 'o_champagne', name: '香槟金', material: '阳极氧化铝',
        hi: '#E2D5BD', mid: '#CBB899', lo: '#B39E7B',
        btnHi: '#ECE2CE', btnLo: '#AB9775',
        border: 'rgba(255,255,255,0.54)', chin: 'rgba(68,54,34,0.58)',
        defaultSheen: 74, grain: 0.028,
        swatch: 'radial-gradient(circle at 32% 28%, #F0E6D3 0%, #CBB899 58%, #A99371 100%)'
      }
    ]
  },
  voyage: {
    id: 'voyage',
    shortLabel: 'Voyage',
    shellKind: 'voyage',
    recessed: false,
    defaultColor: 'v_black',
    colors: [
      {
        id: 'v_black', name: '镁合金黑', material: '镁合金哑光',
        hi: '#282A30', mid: '#1E2025', lo: '#131418',
        border: 'rgba(255,255,255,0.15)', chin: 'rgba(255,255,255,0.48)',
        defaultSheen: 38, grain: 0.04,
        swatch: 'radial-gradient(circle at 32% 28%, #3B3E47 0%, #1E2025 60%, #101114 100%)'
      }
    ]
  },
  scribe: {
    id: 'scribe',
    shortLabel: 'Scribe',
    shellKind: 'scribe',
    recessed: false,
    defaultColor: 's_jade_white',
    colors: [
      {
        id: 's_tungsten', name: '钨灰', material: '阳极氧化铝',
        hi: '#4B4F57', mid: '#373940', lo: '#26282D',
        spineBg: 'rgba(255,255,255,0.035)', spineBorder: 'rgba(255,255,255,0.09)',
        whiteMat: false,
        border: 'rgba(255,255,255,0.18)', chin: 'rgba(255,255,255,0.46)',
        defaultSheen: 62, grain: 0.03,
        swatch: 'radial-gradient(circle at 32% 28%, #5D616B 0%, #393B42 58%, #23252A 100%)'
      },
      {
        id: 's_jade_white', name: '翡翠绿 · 白框', material: '阳极氧化铝',
        hi: '#61867A', mid: '#4B6B60', lo: '#365248',
        spineBg: 'rgba(255,255,255,0.09)', spineBorder: 'rgba(255,255,255,0.20)',
        whiteMat: true,
        border: 'rgba(255,255,255,0.30)', chin: 'rgba(38,56,48,0.60)',
        defaultSheen: 66, grain: 0.03,
        swatch: 'linear-gradient(135deg, #5F8377 0%, #5F8377 52%, #F3F2ED 54%, #EAE8E1 100%)'
      }
    ]
  }
};

const RECEIPT_STYLE_META = [
  { key: 'current_book', name: '在读小票', sub: '当前在读、进度与双栏摘要' },
  { key: 'period_receipt', name: '周期账单', sub: '本周 / 近7天 / 本月书目明细' },
  { key: 'reading_calendar', name: '月度书历', sub: '全月真实分书连续轨迹' },
  { key: 'reading_pulse', name: '阅读脉搏', sub: '今日与本周、热力图与书目排行' }
];

const RECEIPT_LEFT_METRICS = [
  { val: 'today', label: '今日' },
  { val: 'week', label: '本周' },
  { val: 'total', label: '累计' },
  { val: 'streak', label: '连续' }
];

const RECEIPT_RIGHT_METRICS = [
  { val: 'book', label: '本书' },
  { val: 'week', label: '本周' },
  { val: 'total', label: '累计' },
  { val: 'streak', label: '连续' }
];

const RECEIPT_PAUSE_REASONS = {
  no_book: '暂无在读书籍，可切换「周期账单 / 月度书历 / 阅读脉搏」或先开始阅读',
  template_missing: '正在准备小票模板，请稍候',
  template_size_mismatch: '屏幕尺寸变化，正在重建小票模板',
  render_failed: '小票生成失败，请点击下方「立即刷新」重试'
};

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

function resolveKindleShellProfile() {
  const st = S.status || {};
  const fam = String(st.modelFamily || '').toLowerCase();
  const code = String(st.modelCode || '').toUpperCase();
  const rawModel = String(st.model || st.deviceName || '').toLowerCase();
  if (fam === 'oasis' || code.startsWith('KOA')) return SHOWCASE_MODEL_PROFILES.oasis;
  if (fam === 'voyage' || code === 'KV') return SHOWCASE_MODEL_PROFILES.voyage;
  if (fam === 'scribe' || code.startsWith('KS')) return SHOWCASE_MODEL_PROFILES.scribe;
  if (fam === 'colorsoft' || code === 'KCS') return SHOWCASE_MODEL_PROFILES.colorsoft;
  if (code === 'PW5' || code === 'PW5SE' || code === 'PW4' || code === 'PW3' || code === 'PW2' || code === 'PW1') {
    return SHOWCASE_MODEL_PROFILES.pw5;
  }
  if (fam === 'paperwhite' || code.startsWith('PW')) return SHOWCASE_MODEL_PROFILES.pw6;
  if (fam === 'basic2026' || code === 'KT7' || rawModel.includes('kt7') || rawModel.includes('2026')) {
    return SHOWCASE_MODEL_PROFILES.kt7;
  }
  return SHOWCASE_MODEL_PROFILES.kt6;
}

function loadShowcaseAppearanceStore() {
  try {
    const raw = localStorage.getItem(SHOWCASE_APPEARANCE_KEY);
    const parsed = raw ? JSON.parse(raw) : null;
    if (parsed && typeof parsed === 'object' && parsed.byProfile) return parsed;
  } catch {
    // Ignore storage read errors in restricted environments.
  }
  return { byProfile: {} };
}

function saveShowcaseAppearanceStore(store) {
  try {
    localStorage.setItem(SHOWCASE_APPEARANCE_KEY, JSON.stringify(store));
  } catch {
    // Ignore quota/private-mode storage failures.
  }
}

function resolveShowcaseAppearance(profile) {
  const store = loadShowcaseAppearanceStore();
  const entry = (store.byProfile && store.byProfile[profile.id]) || {};
  const color = profile.colors.find(c => c.id === entry.colorId)
    || profile.colors.find(c => c.id === profile.defaultColor)
    || profile.colors[0];
  const savedSheen = entry.sheen && typeof entry.sheen[color.id] === 'number'
    ? entry.sheen[color.id]
    : null;
  const sheenPct = savedSheen !== null
    ? Math.max(0, Math.min(100, Math.round(savedSheen)))
    : color.defaultSheen;
  return { profile, color, sheenPct };
}

function applyShowcaseAppearanceVars(appearance) {
  const shell = document.getElementById('wpShowcaseShell');
  const { color, sheenPct } = appearance;
  if (shell) {
    shell.style.setProperty('--bezel-hi', color.hi);
    shell.style.setProperty('--bezel-mid', color.mid);
    shell.style.setProperty('--bezel-lo', color.lo);
    shell.style.setProperty('--well-bg', color.well || color.lo);
    shell.style.setProperty('--chin-color', color.chin || 'rgba(255,255,255,0.48)');
    shell.style.setProperty('--shell-border', color.border || 'rgba(255,255,255,0.14)');
    shell.style.setProperty('--grain-op', String(color.grain != null ? color.grain : 0.045));
    shell.style.setProperty('--shell-sheen', (sheenPct / 100).toFixed(2));
    if (color.btnHi) shell.style.setProperty('--btn-hi', color.btnHi);
    else shell.style.removeProperty('--btn-hi');
    if (color.btnLo) shell.style.setProperty('--btn-lo', color.btnLo);
    else shell.style.removeProperty('--btn-lo');
    if (color.spineBg) shell.style.setProperty('--spine-bg', color.spineBg);
    else shell.style.removeProperty('--spine-bg');
    if (color.spineBorder) shell.style.setProperty('--spine-border', color.spineBorder);
    else shell.style.removeProperty('--spine-border');
  }
  const slider = document.getElementById('wpSheenSlider');
  const valEl = document.getElementById('wpSheenVal');
  if (slider) slider.value = String(sheenPct);
  if (valEl) valEl.textContent = `${sheenPct}%`;
}

function buildEinkScreenInnerMarkup() {
  return `<div class="wp-eink-layer" id="wpEinkLayer"></div>
    <div class="wp-eink-bar" id="wpEinkBar" aria-hidden="true"></div>
    <div class="wp-eink-loading" id="wpEinkLoading" aria-live="polite">
      <span class="wp-eink-spinner"></span>
      <span class="wp-eink-load-text" id="wpEinkLoadText"></span>
    </div>`;
}

function buildKindleShellMarkup(profile, color, aspectW, aspectH) {
  const aspectStyle = `aspect-ratio:${aspectW}/${aspectH}`;
  const inner = buildEinkScreenInnerMarkup();
  const overlays = `<div class="kindle-grain-layer" aria-hidden="true"></div>
    <div class="kindle-sheen-layer" aria-hidden="true"></div>`;
  const kind = profile.shellKind;

  let shellClass = 'kindle-shell-kt6';
  let bodyMarkup = '';
  if (kind === 'oasis') {
    shellClass = 'kindle-shell-oasis';
    bodyMarkup = `<div class="kindle-oasis-grid">
      <div class="kindle-oasis-left">
        <div class="kindle-eink kindle-eink-flush" id="wpEinkScreen" style="${aspectStyle}">${inner}</div>
        <div class="kindle-brand-chin">kindle</div>
      </div>
      <div class="kindle-oasis-grip" aria-hidden="true">
        <span class="kindle-oasis-btn"></span>
        <span class="kindle-oasis-btn"></span>
      </div>
    </div>`;
  } else if (kind === 'voyage') {
    shellClass = 'kindle-shell-voyage';
    bodyMarkup = `<div class="kindle-voyage-stage">
      <div class="kindle-voyage-press is-left" aria-hidden="true"><i></i><span></span></div>
      <div class="kindle-eink kindle-eink-flush" id="wpEinkScreen" style="${aspectStyle}">${inner}</div>
      <div class="kindle-voyage-press is-right" aria-hidden="true"><i></i><span></span></div>
    </div>
    <div class="kindle-brand-chin">kindle</div>`;
  } else if (kind === 'scribe') {
    shellClass = color && color.whiteMat ? 'kindle-shell-scribe kindle-scribe-mat' : 'kindle-shell-scribe';
    bodyMarkup = `<div class="kindle-scribe-grid">
      <div class="kindle-scribe-spine" aria-hidden="true"></div>
      <div class="kindle-eink kindle-eink-flush" id="wpEinkScreen" style="${aspectStyle}">${inner}</div>
    </div>
    <div class="kindle-brand-chin">kindle</div>`;
  } else if (kind === 'pw5' || kind === 'pw6' || kind === 'colorsoft') {
    shellClass = 'kindle-shell-pw5';
    bodyMarkup = `<div class="kindle-eink kindle-eink-flush" id="wpEinkScreen" style="${aspectStyle}">${inner}</div>
      <div class="kindle-brand-chin">kindle</div>
      <div class="kindle-glass-sheen" aria-hidden="true"></div>`;
  } else if (kind === 'kt7') {
    shellClass = 'kindle-shell-kt7';
    bodyMarkup = `<div class="kindle-eink kindle-eink-flush" id="wpEinkScreen" style="${aspectStyle}">${inner}</div>
      <div class="kindle-brand-chin">kindle</div>
      <div class="kindle-glass-sheen" aria-hidden="true"></div>`;
  } else {
    bodyMarkup = `<div class="kindle-recess-well">
      <div class="kindle-eink kindle-eink-recessed" id="wpEinkScreen" style="${aspectStyle}">${inner}</div>
    </div>
    <div class="kindle-brand-chin">kindle</div>`;
  }

  return `<div class="kindle-shell ${shellClass}" id="wpShowcaseShell" role="button" tabindex="0"
    title="点击放大查看高清壁纸" aria-label="点击放大查看休眠壁纸"
    onclick="openShowcaseZoomModal()"
    onkeydown="if(event.key==='Enter'||event.key===' '){event.preventDefault();openShowcaseZoomModal();}">
    ${overlays}
    <div class="kindle-inner-content">${bodyMarkup}</div>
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
    const ver = [
      ra.lastRenderedAt || 0,
      ra.style || 'current_book',
      ra.templateVersion || 0,
      ra.templateFont || '',
      ra.showNote === false ? 0 : 1,
      ra.showEstRemain === false ? 0 : 1,
      ra.leftMetric || 'today',
      ra.rightMetric || 'book',
      ra.billPeriod || 'week',
      ra.billLimit || 5,
      ra.billShowExcerpt === false ? 0 : 1,
      ra.billShowProgress === false ? 0 : 1,
      ra.calWeekStart || 'mon',
      ra.calShowDailyMin === false ? 0 : 1,
      ra.calMaxBars || 2,
      ra.pulseRange || '16w',
      ra.pulseShowTodayWeek === false ? 0 : 1,
      ra.pulseShowCurrent === false ? 0 : 1,
      ra.pulseShowTop === false ? 0 : 1,
      ra.pulseTopMode || 'year',
      ra.lastNoteQuote || ''
    ].join('-');
    if (ra.enabled && ra.active) {
      const cfg = getEffectiveReceiptConfig();
      const cacheKey = buildReceiptPreviewCacheKey(cfg);
      const optKey = buildReceiptOptionKey(cfg);
      const activeInlineMatched = !!(_wpReceiptInlinePreview.dataUrl && (_wpReceiptInlinePreview.key === cacheKey || (_wpReceiptInlinePreview.isLive && _wpReceiptInlinePreview.optKey === optKey)));
      const cachedTrueUrl = !activeInlineMatched ? (_wpReceiptPreviewCache.get(cacheKey) || '') : '';
      const pendingLiveUrl = (!activeInlineMatched && !cachedTrueUrl && S.wpReceiptPending && typeof renderReceiptLivePreviewDataUrl === 'function')
        ? renderReceiptLivePreviewDataUrl(cfg)
        : '';
      const instantUrl = activeInlineMatched ? _wpReceiptInlinePreview.dataUrl : (cachedTrueUrl || pendingLiveUrl);
      if (instantUrl) {
        const isLive = activeInlineMatched ? !!_wpReceiptInlinePreview.isLive : !cachedTrueUrl;
        const verTag = (isLive ? 'live:' : 'true:') + instantUrl.length;
        return {
          key: 'receipt:inline:' + optKey + ':' + verTag,
          preloadSrc: '',
          html: `<img class="wp-eink-img" src="${instantUrl}" alt="阅读小票休眠壁纸">`
        };
      }
      const src = '/api/wallpapers/file?name=' + encodeURIComponent('reading-receipt.png') + '&v=' + encodeURIComponent(ver);
      return {
        key: 'receipt:' + ver,
        preloadSrc: src,
        html: `<img class="wp-eink-img" src="${src}" alt="阅读小票休眠壁纸">`
      };
    }
    const pausedReason = ra.pausedReason || '';
    const pausedSub = ra.enabled && !ra.active && pausedReason
      ? (RECEIPT_PAUSE_REASONS[pausedReason] || '已暂停自动更新，可在下方调整样式后刷新')
      : '实时展示阅读进度、周期账单或月度书历';
    return {
      key: 'receipt:pending:' + pausedReason,
      html: `<div class="wp-eink-placeholder">
        <div class="wp-eink-ph-title">READ RECEIPT</div>
        <div class="wp-eink-ph-sub">${esc(pausedSub)}</div>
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
    const hasPng = /\.png$/i.test(activeItem.name || '');
    return {
      key: 'custom:' + activeItem.name + ':' + ver,
      preloadSrc: src,
      html: `<img class="wp-eink-img is-mono${hasPng ? ' is-png-overlay' : ''}" src="${src}" alt="${esc(activeItem.name)}">`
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
  const bar = document.getElementById('wpEinkBar');
  const label = S.wpLoadingLabel || '';
  if (overlay) {
    if (txt && label) txt.textContent = label;
    overlay.classList.toggle('is-visible', !!label);
  }
  if (bar) {
    bar.classList.toggle('is-visible', !!S.wpSoftBusy && !label);
  }
}

function swapShowcaseScreenLayer(nextScreen, animateFade) {
  const layer = document.getElementById('wpEinkLayer');
  if (!layer || !nextScreen) return;
  if (S._wpScreenKey === nextScreen.key) return;

  const applySwap = () => {
    if (S._wpScreenKey === nextScreen.key) return;
    S._wpScreenKey = nextScreen.key;
    const prevImg = layer.querySelector('img.wp-eink-img:not(.wp-eink-img-fade)');
    const canCrossFadeImg = !!(animateFade && prevImg && nextScreen.preloadSrc && /^<img\b/i.test(nextScreen.html));
    if (canCrossFadeImg) {
      const fadeSeq = ++_wpFadeSeq;
      layer.querySelectorAll('.wp-eink-img-fade').forEach(el => el.remove());
      const nextImg = document.createElement('img');
      nextImg.className = nextScreen.html.includes('is-mono') ? 'wp-eink-img is-mono wp-eink-img-fade' : 'wp-eink-img wp-eink-img-fade';
      nextImg.src = nextScreen.preloadSrc;
      nextImg.alt = prevImg.alt || '';
      layer.appendChild(nextImg);
      requestAnimationFrame(() => {
        requestAnimationFrame(() => {
          if (fadeSeq === _wpFadeSeq) nextImg.classList.add('is-ready');
        });
      });
      setTimeout(() => {
        if (fadeSeq !== _wpFadeSeq || !nextImg.parentNode) return;
        nextImg.classList.remove('wp-eink-img-fade', 'is-ready');
        Array.from(layer.children).forEach(ch => {
          if (ch !== nextImg) ch.remove();
        });
      }, 220);
      return;
    }

    ++_wpFadeSeq;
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

function renderShowcaseAppearanceControls(appearance) {
  const { profile, color } = appearance;
  const bar = document.getElementById('wpAppearanceBar');
  const swatchList = document.getElementById('wpSwatchList');
  const sep = document.getElementById('wpAppearanceSep');
  if (!bar) return;

  bar.style.display = 'flex';
  const showSwatches = profile.colors.length > 1;
  if (swatchList) {
    swatchList.style.display = showSwatches ? 'flex' : 'none';
    if (showSwatches) {
      swatchList.innerHTML = profile.colors.map(c => `
        <button type="button"
          class="wp-swatch${c.id === color.id ? ' is-active' : ''}"
          style="background:${c.swatch}"
          title="${esc(c.name)}"
          aria-label="${esc(c.name)}"
          aria-checked="${c.id === color.id ? 'true' : 'false'}"
          role="radio"
          onclick="selectShowcaseColor('${c.id}')"></button>
      `).join('');
    }
  }
  if (sep) sep.style.display = showSwatches ? '' : 'none';
  applyShowcaseAppearanceVars(appearance);
}

function syncCompanionAppearance(profileId, pendingColor) {
  const profile = SHOWCASE_MODEL_PROFILES[profileId];
  if (!profile || !Array.isArray(profile.colors)) return;
  if (pendingColor) {
    selectShowcaseColor(pendingColor, profile);
    return;
  }
  const saved = loadShowcaseAppearanceStore().byProfile[profile.id]?.colorId;
  if (saved && profile.colors.some(c => c.id === saved)) {
    getCompanionBridge()?.syncShellColor?.(saved);
  }
}

function selectShowcaseColor(colorId, profile = resolveKindleShellProfile()) {
  const nextColor = profile.colors.find(c => c.id === colorId);
  if (!nextColor) return;
  const store = loadShowcaseAppearanceStore();
  if (!store.byProfile || typeof store.byProfile !== 'object') store.byProfile = {};
  const prevEntry = store.byProfile[profile.id] || {};
  store.byProfile[profile.id] = {
    colorId: nextColor.id,
    sheen: Object.assign({}, prevEntry.sheen || {})
  };
  saveShowcaseAppearanceStore(store);
  getCompanionBridge()?.syncShellColor?.(nextColor.id);
  renderWallpaperShowcase(false);
}

function onShowcaseSheenInput(val) {
  const pct = Math.max(0, Math.min(100, Math.round(Number(val) || 0)));
  const shell = document.getElementById('wpShowcaseShell');
  if (shell) shell.style.setProperty('--shell-sheen', (pct / 100).toFixed(2));
  const valEl = document.getElementById('wpSheenVal');
  if (valEl) valEl.textContent = `${pct}%`;
}

function onShowcaseSheenCommit(val) {
  const pct = Math.max(0, Math.min(100, Math.round(Number(val) || 0)));
  const profile = resolveKindleShellProfile();
  const appearance = resolveShowcaseAppearance(profile);
  const store = loadShowcaseAppearanceStore();
  if (!store.byProfile || typeof store.byProfile !== 'object') store.byProfile = {};
  const prevEntry = store.byProfile[profile.id] || {};
  const sheenMap = Object.assign({}, prevEntry.sheen || {});
  sheenMap[appearance.color.id] = pct;
  store.byProfile[profile.id] = {
    colorId: appearance.color.id,
    sheen: sheenMap
  };
  saveShowcaseAppearanceStore(store);
  onShowcaseSheenInput(pct);
}

function openShowcaseZoomModal() {
  if (S.wpLoadingLabel) return;
  const activeTab = getShowcaseWallpaperMode();
  const scr = buildShowcaseScreenState(activeTab);
  const titleEl = document.getElementById('wpZoomTitle');
  const bodyEl = document.getElementById('wpZoomBody');
  if (titleEl) {
    if (activeTab === 'receipt') {
      const cfg = getEffectiveReceiptConfig();
      const meta = RECEIPT_STYLE_META.find(m => m.key === cfg.style) || RECEIPT_STYLE_META[0];
      titleEl.textContent = `阅读小票 · ${meta.name}`;
    } else if (activeTab === 'calendar') {
      titleEl.textContent = '阅读日历预览';
    } else if (activeTab === 'cover') {
      titleEl.textContent = '书籍封面预览';
    } else if (activeTab === 'custom') {
      titleEl.textContent = '自定义壁纸预览';
    } else {
      titleEl.textContent = '系统壁纸预览';
    }
  }
  if (bodyEl && scr) {
    const size = typeof parseKindleScreenSize === 'function' ? parseKindleScreenSize() : { w: 1072, h: 1448 };
    const pw = Math.min(size.w, size.h);
    const ph = Math.max(size.w, size.h);
    bodyEl.style.aspectRatio = scr.preloadSrc ? '' : `${pw} / ${ph}`;
    bodyEl.innerHTML = scr.html;
  }
  if (typeof openModal === 'function') openModal('wpZoomModal');
}

function getEffectiveReceiptConfig() {
  const ra = S.wpReceiptAuto || {};
  const pending = S.wpReceiptPending || {};
  const merged = Object.assign({}, ra, pending);
  return {
    style: String(merged.style || 'current_book'),
    showNote: merged.showNote !== false,
    showEstRemain: merged.showEstRemain !== false,
    leftMetric: String(merged.leftMetric || 'today'),
    rightMetric: String(merged.rightMetric || 'book'),
    billPeriod: String(merged.billPeriod || 'week'),
    billLimit: Number(merged.billLimit) === 3 ? 3 : 5,
    billShowExcerpt: merged.billShowExcerpt !== false,
    billShowProgress: merged.billShowProgress !== false,
    calWeekStart: merged.calWeekStart === 'sun' ? 'sun' : 'mon',
    calShowDailyMin: merged.calShowDailyMin !== false,
    calMaxBars: Number(merged.calMaxBars) === 3 ? 3 : 2,
    pulseRange: merged.pulseRange === 'year' ? 'year' : '16w',
    pulseShowTodayWeek: merged.pulseShowTodayWeek !== false,
    pulseShowCurrent: merged.pulseShowCurrent !== false,
    pulseShowTop: merged.pulseShowTop !== false,
    pulseTopMode: merged.pulseTopMode === 'total' ? 'total' : 'year',
    noteCount: Number(ra.noteCount || 0)
  };
}

function drawReceiptSchematicThumb(canvas, styleKey, cfg) {
  if (!canvas) return;
  const ctx = canvas.getContext('2d');
  if (!ctx) return;
  const w = canvas.width;
  const h = canvas.height;
  ctx.clearRect(0, 0, w, h);

  const fillPillBar = (x, y, bw, bh, r, color) => {
    ctx.fillStyle = color;
    ctx.beginPath();
    if (typeof ctx.roundRect === 'function') {
      ctx.roundRect(x, y, bw, bh, r);
    } else {
      ctx.rect(x, y, bw, bh);
    }
    ctx.fill();
  };

  if (styleKey === 'current_book') {
    ctx.fillStyle = '#DEDCD7';
    ctx.fillRect(0, 0, w, h);
    ctx.fillStyle = '#C9C6BE';
    ctx.fillRect(14, 18, w - 28, h - 36);
    ctx.fillStyle = '#FFFFFF';
    ctx.fillRect(26, 20, w - 52, h - 40);
    ctx.fillStyle = '#222222';
    ctx.fillRect(38, 34, 48, 7);
    ctx.fillStyle = '#888888';
    ctx.fillRect(38, 46, 30, 4);
    ctx.fillRect(38, 58, w - 76, 1.5);
    ctx.fillStyle = '#1C1C1C';
    ctx.fillRect(38, 70, w - 84, 9);
    ctx.fillRect(38, 84, w - 102, 9);
    ctx.fillStyle = '#D8D8D5';
    ctx.fillRect(38, 102, w - 76, 4);
    ctx.fillStyle = '#222222';
    ctx.fillRect(38, 102, Math.round((w - 76) * 0.68), 4);
    if (cfg.showNote) {
      ctx.fillStyle = '#7A7A7A';
      ctx.fillRect(38, 118, w - 78, 4);
      ctx.fillRect(38, 126, w - 92, 4);
      ctx.fillRect(38, 134, w - 108, 4);
    }
    ctx.fillStyle = '#C8C8C4';
    ctx.fillRect(38, 152, w - 76, 1.5);
    ctx.fillStyle = '#2A2A2A';
    ctx.fillRect(38, 162, 34, 4);
    ctx.fillRect(38, 172, 42, 10);
    ctx.fillRect(w / 2 + 10, 162, 34, 4);
    ctx.fillRect(w / 2 + 10, 172, 42, 10);
    ctx.fillRect(w / 2 + 1, 160, 1.5, 28);
    ctx.fillStyle = '#222222';
    for (let bx = 42; bx < w - 46; bx += 5) {
      ctx.fillRect(bx, h - 48, (bx % 3) ? 2 : 3, 18);
    }
    return;
  }

  if (styleKey === 'period_receipt') {
    ctx.fillStyle = '#EAE9E4';
    ctx.fillRect(0, 0, w, h);
    ctx.fillStyle = '#FFFFFF';
    ctx.fillRect(20, 14, w - 40, h - 28);
    ctx.fillStyle = '#181818';
    ctx.fillRect(34, 28, 66, 9);
    ctx.fillStyle = '#888888';
    ctx.fillRect(34, 42, 42, 4);
    ctx.fillRect(34, 52, w - 68, 2);

    const rows = cfg.billLimit === 3 ? 3 : 5;
    const stepY = rows === 3 ? 36 : 24;
    let ry = 64;
    for (let i = 0; i < rows; i++) {
      ctx.fillStyle = '#202020';
      ctx.fillRect(34, ry, 58 + (i % 2) * 14, 6);
      ctx.fillRect(w - 58, ry, 24, 6);
      if (cfg.billShowProgress) {
        ctx.fillStyle = '#DDDDD8';
        ctx.fillRect(34, ry + 10, w - 68, 3);
        ctx.fillStyle = '#404040';
        ctx.fillRect(34, ry + 10, Math.round((w - 68) * (0.88 - i * 0.14)), 3);
      } else if (cfg.billShowExcerpt && rows === 3) {
        ctx.fillStyle = '#999999';
        ctx.fillRect(34, ry + 11, w - 82, 3);
      }
      ry += stepY;
    }
    ctx.fillStyle = '#222222';
    ctx.fillRect(34, h - 62, w - 68, 2);
    ctx.fillRect(34, h - 52, 44, 7);
    ctx.fillRect(w - 64, h - 52, 30, 7);
    return;
  }

  if (styleKey === 'reading_calendar') {
    ctx.fillStyle = '#F7F6F2';
    ctx.fillRect(0, 0, w, h);
    ctx.fillStyle = '#181818';
    ctx.fillRect(16, 18, 52, 12);
    ctx.fillStyle = '#888888';
    ctx.fillRect(w - 56, 22, 40, 6);
    const gx = 16;
    const gy = 44;
    const cw = (w - 32) / 7;
    const ch = 36;
    ctx.strokeStyle = '#DCDAD3';
    ctx.lineWidth = 1;
    for (let col = 0; col < 7; col++) {
      ctx.fillStyle = col >= 5 && cfg.calWeekStart === 'mon' ? '#999999' : '#444444';
      ctx.fillRect(gx + col * cw + 4, gy - 8, cw - 8, 3);
    }
    for (let r = 0; r <= 5; r++) {
      ctx.beginPath();
      ctx.moveTo(gx, gy + r * ch);
      ctx.lineTo(w - 16, gy + r * ch);
      ctx.stroke();
    }
    for (let c = 0; c <= 7; c++) {
      ctx.beginPath();
      ctx.moveTo(gx + c * cw, gy);
      ctx.lineTo(gx + c * cw, gy + 5 * ch);
      ctx.stroke();
    }
    fillPillBar(gx + 2, gy + 12, cw * 4 - 4, 7, 3, '#1C1C1C');
    fillPillBar(gx + cw * 2 + 2, gy + 22, cw * 4 - 4, 7, 3, '#6D6D6D');
    fillPillBar(gx + cw + 2, gy + ch + 12, cw * 5 - 4, 7, 3, '#1C1C1C');
    fillPillBar(gx + 2, gy + ch * 2 + 12, cw * 6 - 4, 7, 3, '#3B3B3B');
    if (cfg.calMaxBars === 3) {
      fillPillBar(gx + cw * 2 + 2, gy + ch * 2 + 22, cw * 3 - 4, 6, 3, '#888888');
    }
    fillPillBar(gx + cw * 2 + 2, gy + ch * 3 + 12, cw * 4 - 4, 7, 3, '#1C1C1C');
    return;
  }

  // reading_pulse schematic
  ctx.fillStyle = '#F7F6F2';
  ctx.fillRect(0, 0, w, h);
  ctx.fillStyle = '#181818';
  ctx.fillRect(18, 20, 74, 8);
  const kpiW = Math.floor((w - 36 - 12) / 3);
  ctx.fillStyle = '#1E1E1E';
  ctx.fillRect(18, 40, kpiW, 24);
  ctx.fillStyle = '#555555';
  ctx.fillRect(18 + kpiW + 6, 40, kpiW, 24);
  ctx.fillRect(18 + (kpiW + 6) * 2, 40, kpiW, 24);

  if (cfg.pulseRange === 'year') {
    const bx = 20;
    const base = 152;
    const step = (w - 40) / 12;
    const heights = [28, 38, 22, 46, 54, 40, 62, 50, 34, 58, 48, 66];
    heights.forEach((bh, idx) => {
      ctx.fillStyle = idx % 3 === 0 ? '#1C1C1C' : '#555555';
      ctx.fillRect(bx + idx * step + 1, base - bh, Math.max(4, step - 4), bh);
    });
  } else {
    const sx = 18;
    const sy = 80;
    const cs = 7;
    const gap = 2.5;
    for (let col = 0; col < 16; col++) {
      for (let row = 0; row < 7; row++) {
        const shade = (col * 3 + row * 5) % 4;
        ctx.fillStyle = shade === 0 ? '#E3E2DC' : (shade === 1 ? '#B0B0AA' : (shade === 2 ? '#686868' : '#181818'));
        ctx.fillRect(sx + col * (cs + gap), sy + row * (cs + gap), cs, cs);
      }
    }
  }
  ctx.fillStyle = '#D0CFC8';
  ctx.fillRect(18, 162, w - 36, 1.5);
  if (cfg.pulseShowCurrent && !cfg.pulseShowTop) {
    ctx.fillStyle = '#DCDCD6';
    ctx.fillRect(18, 170, 22, 30);
    ctx.fillStyle = '#222222';
    ctx.fillRect(46, 175, w - 68, 6);
    ctx.fillStyle = '#7A7A7A';
    ctx.fillRect(46, 186, w - 90, 4);
    ctx.fillStyle = '#D0CFC8';
    ctx.fillRect(18, 204, w - 36, 3);
    ctx.fillStyle = '#222222';
    ctx.fillRect(18, 204, Math.round((w - 36) * 0.64), 3);
  } else if (cfg.pulseShowTop) {
    ctx.fillStyle = '#222222';
    ctx.fillRect(18, 172, w - 58, 6);
    ctx.fillStyle = '#6A6A6A';
    ctx.fillRect(18, 184, w - 72, 5);
    ctx.fillRect(18, 195, w - 88, 5);
  }
  if (cfg.pulseShowTodayWeek !== false) {
    const mid = Math.round(w / 2);
    ctx.fillStyle = '#D0CFC8';
    ctx.fillRect(18, 214, w - 36, 1.5);
    ctx.fillStyle = '#1E1E1E';
    ctx.fillRect(18, 222, mid - 26, 10);
    ctx.fillRect(mid + 8, 222, w - 18 - (mid + 8), 10);
    ctx.fillStyle = '#CFCFC8';
    ctx.fillRect(mid, 220, 1.5, 14);
  }
}

function makeReceiptSwitchRow(title, checked, field) {
  return `<div class="wp-rs-row"><span class="wp-rs-lbl">${title}</span><button type="button" class="switch${checked ? ' is-on' : ''}" data-rs-switch="${field}" role="switch" aria-checked="${checked ? 'true' : 'false'}" onclick="toggleReceiptDockBool('${field}')"></button></div>`;
}

function makeReceiptPillRow(title, options, activeVal, field) {
  const btns = options.map(op => `<button type="button" class="pill-mini${String(op.val) === String(activeVal) ? ' active' : ''}" data-rs-pill="${field}" data-rs-val="${op.val}" onclick="setReceiptDockOption('${field}','${op.val}')">${op.label}</button>`).join('');
  return `<div class="wp-rs-row"><span class="wp-rs-lbl">${title}</span><div class="pill-mini-group">${btns}</div></div>`;
}

function renderReceiptDock(visible) {
  const dock = document.getElementById('wpReceiptDock');
  if (!dock) return;
  dock.classList.toggle('is-open', !!visible);
  if (!visible) return;
  if (typeof prewarmReceiptLiveAssets === 'function') prewarmReceiptLiveAssets();

  const cfg = getEffectiveReceiptConfig();
  const strip = document.getElementById('wpReceiptStyleStrip');
  if (strip) {
    if (strip.children.length !== RECEIPT_STYLE_META.length) {
      strip.innerHTML = RECEIPT_STYLE_META.map(m => `
        <button type="button" class="wp-style-chip-card${cfg.style === m.key ? ' is-active' : ''}" data-style="${m.key}" onclick="selectReceiptDockStyle('${m.key}')">
          <div class="wp-film-thumb">
            <canvas id="wpStyleThumb_${m.key}" width="192" height="260"></canvas>
            <span class="wp-film-check" aria-hidden="true"><svg viewBox="0 0 24 24"><polyline points="20 6 9 17 4 12"/></svg></span>
          </div>
          <span class="wp-style-label">${m.name}</span>
        </button>
      `).join('');
    } else {
      Array.from(strip.children).forEach(btn => {
        btn.classList.toggle('is-active', btn.dataset.style === cfg.style);
      });
    }

    const thumbSig = [
      cfg.showNote ? 1 : 0,
      cfg.billLimit, cfg.billShowProgress ? 1 : 0, cfg.billShowExcerpt ? 1 : 0,
      cfg.calWeekStart, cfg.calMaxBars,
      cfg.pulseRange,
      cfg.pulseShowTodayWeek ? 1 : 0,
      cfg.pulseShowCurrent ? 1 : 0,
      cfg.pulseShowTop ? 1 : 0
    ].join(':');
    if (strip.dataset.thumbSig !== thumbSig) {
      strip.dataset.thumbSig = thumbSig;
      RECEIPT_STYLE_META.forEach(m => {
        drawReceiptSchematicThumb(document.getElementById(`wpStyleThumb_${m.key}`), m.key, cfg);
      });
    }
  }

  const meta = RECEIPT_STYLE_META.find(m => m.key === cfg.style) || RECEIPT_STYLE_META[0];
  const nameEl = document.getElementById('rsCurStyleName');
  const subEl = document.getElementById('rsCurStyleSub');
  const actBtn = document.getElementById('rsActionBtn');
  if (nameEl) nameEl.textContent = meta.name;
  if (subEl) subEl.textContent = meta.sub;
  if (actBtn) {
    if (cfg.style === 'current_book' && cfg.showNote) {
      actBtn.textContent = cfg.noteCount > 1 ? `换一条 (${cfg.noteCount} 条)` : '换一条';
    } else {
      actBtn.textContent = '立即刷新';
    }
  }

  const listEl = document.getElementById('wpReceiptSettingsList');
  if (!listEl) return;
  if (listEl.dataset.renderedStyle !== cfg.style) {
    listEl.dataset.renderedStyle = cfg.style;
    if (cfg.style === 'current_book') {
      listEl.innerHTML = [
        makeReceiptSwitchRow('书摘划线', cfg.showNote, 'showNote'),
        makeReceiptSwitchRow('预计剩余时长', cfg.showEstRemain, 'showEstRemain'),
        makeReceiptPillRow('底部左栏', RECEIPT_LEFT_METRICS, cfg.leftMetric, 'leftMetric'),
        makeReceiptPillRow('底部右栏', RECEIPT_RIGHT_METRICS, cfg.rightMetric, 'rightMetric')
      ].join('');
    } else if (cfg.style === 'period_receipt') {
      listEl.innerHTML = [
        makeReceiptPillRow('统计周期', [{ val: 'week', label: '本周' }, { val: '7d', label: '近7天' }, { val: 'month', label: '本月' }], cfg.billPeriod, 'billPeriod'),
        makeReceiptPillRow('展示书目', [{ val: '3', label: '3 本' }, { val: '5', label: '5 本' }], cfg.billLimit, 'billLimit'),
        makeReceiptSwitchRow('附带最新划线', cfg.billShowExcerpt, 'billShowExcerpt'),
        makeReceiptSwitchRow('附带阅读进度', cfg.billShowProgress, 'billShowProgress')
      ].join('');
    } else if (cfg.style === 'reading_calendar') {
      listEl.innerHTML = [
        makeReceiptPillRow('周起始日', [{ val: 'mon', label: '周一' }, { val: 'sun', label: '周日' }], cfg.calWeekStart, 'calWeekStart'),
        makeReceiptSwitchRow('每日阅读时长', cfg.calShowDailyMin, 'calShowDailyMin'),
        makeReceiptPillRow('单日书条', [{ val: '2', label: '最多 2 本' }, { val: '3', label: '最多 3 本' }], cfg.calMaxBars, 'calMaxBars')
      ].join('');
    } else {
      listEl.innerHTML = [
        makeReceiptPillRow('节奏图表', [{ val: '16w', label: '近 16 周热力' }, { val: 'year', label: '全年 12 月柱图' }], cfg.pulseRange, 'pulseRange'),
        makeReceiptPillRow('统计口径', [{ val: 'year', label: '年度统计' }, { val: 'total', label: '累计统计' }], cfg.pulseTopMode, 'pulseTopMode'),
        makeReceiptSwitchRow('今日与本周', cfg.pulseShowTodayWeek, 'pulseShowTodayWeek'),
        makeReceiptSwitchRow('当前在读进度', cfg.pulseShowCurrent, 'pulseShowCurrent'),
        makeReceiptSwitchRow('书目排行', cfg.pulseShowTop, 'pulseShowTop')
      ].join('');
    }
  } else {
    listEl.querySelectorAll('[data-rs-switch]').forEach(btn => {
      const on = !!cfg[btn.dataset.rsSwitch];
      btn.classList.toggle('is-on', on);
      btn.setAttribute('aria-checked', on ? 'true' : 'false');
    });
    listEl.querySelectorAll('[data-rs-pill]').forEach(btn => {
      const on = String(cfg[btn.dataset.rsPill]) === String(btn.dataset.rsVal);
      btn.classList.toggle('active', on);
    });
  }
}

function applyReceiptOptionPatch(patch, opts = {}) {
  const gen = ++_wpSwitchGen;
  S.wpOptimisticTab = 'receipt';
  S.wpReceiptPending = Object.assign({}, S.wpReceiptPending || {}, patch || {});
  const ra = S.wpReceiptAuto || {};
  const hasLiveReceipt = !!(ra.enabled && ra.active && String(S._wpScreenKey || '').startsWith('receipt:'));
  const isOptionAdjust = !patch?.cycleNote && !patch?.refresh && !opts.forceOverlay;
  const effCfg = getEffectiveReceiptConfig();
  const cacheKey = buildReceiptPreviewCacheKey(effCfg);
  const optKey = buildReceiptOptionKey(effCfg);
  const cachedTrueUrl = isOptionAdjust ? (_wpReceiptPreviewCache.get(cacheKey) || '') : '';
  const liveLocalUrl = (!cachedTrueUrl && isOptionAdjust && ra.enabled && ra.active && typeof renderReceiptLivePreviewDataUrl === 'function')
    ? renderReceiptLivePreviewDataUrl(effCfg)
    : '';
  const instantUrl = cachedTrueUrl || liveLocalUrl;
  const keepCurrentPreview = !!(instantUrl && ra.enabled && ra.active);

  if (keepCurrentPreview) {
    _wpReceiptInlinePreview = { key: cacheKey, optKey, dataUrl: instantUrl, isLive: !cachedTrueUrl };
    swapShowcaseScreenLayer(buildShowcaseScreenState('receipt'), false);
    S.wpSoftBusy = false;
    S.wpLoadingLabel = '';
  } else if (hasLiveReceipt && !opts.forceOverlay) {
    S.wpSoftBusy = true;
    S.wpLoadingLabel = '';
  } else {
    S.wpSoftBusy = false;
    S.wpLoadingLabel = opts.loadingLabel || '正在更新小票…';
  }
  renderReceiptDock(true);
  syncShowcaseLoadingOverlay();

  const runTask = () => enqueueWallpaperTask(async () => {
    if (gen !== _wpSwitchGen) return;
    try {
      if (typeof updateReceiptAutoOptions !== 'function') return;
      const sendPatch = Object.assign({}, S.wpReceiptPending || {});
      const res = await updateReceiptAutoOptions(sendPatch, {
        inlinePreview: !keepCurrentPreview,
        isCurrentGen: () => gen === _wpSwitchGen,
        onStage: (lbl) => {
          if (gen === _wpSwitchGen && S.wpLoadingLabel) {
            S.wpLoadingLabel = lbl;
            syncShowcaseLoadingOverlay();
          }
        }
      });
      if (!res || res.aborted || gen !== _wpSwitchGen) return;
      const d = res.data || {};
      if (d.receiptAuto) S.wpReceiptAuto = d.receiptAuto;
      S.wpCalendarAuto = d.calendarAuto || { enabled: false, active: false };
      if (d.settings) {
        S.wpSettings = { mode: d.settings.mode, rotate: !!d.settings.rotate, name: d.settings.name || '' };
      }
      S.wpUiTabOverride = '';
      if (Array.isArray(S.wallpapers)) S.wallpapers.forEach(w => { w.active = false; });
      if (d.status && typeof syncRunModePillFromStatus === 'function') syncRunModePillFromStatus(d.status);

      clearShowcaseOptimistic();
      if (keepCurrentPreview) {
        const latestCfg = getEffectiveReceiptConfig();
        _wpReceiptInlinePreview.key = buildReceiptPreviewCacheKey(latestCfg);
        _wpReceiptInlinePreview.optKey = buildReceiptOptionKey(latestCfg);
        renderWallpaperShowcase(false);
      } else {
        if (d.previewDataUrl) {
          rememberReceiptPreviewDataUrl(getEffectiveReceiptConfig(), d.previewDataUrl);
        }
        const nextScr = buildShowcaseScreenState('receipt');
        if (nextScr.preloadSrc) await preloadImageUrl(nextScr.preloadSrc);
        if (gen !== _wpSwitchGen) return;

        renderWallpaperShowcase(false);
      }
      if (opts.toastOk) toast(opts.toastOk, 'ok');
    } catch (e) {
      if (gen !== _wpSwitchGen) return;
      if (keepCurrentPreview) {
        _wpReceiptInlinePreview = { key: '', optKey: '', dataUrl: '', isLive: false };
      }
      clearShowcaseOptimistic();
      renderWallpaperShowcase(false);
      toast(e.message || '更新阅读小票失败', 'err');
    }
  });

  cancelReceiptCoalesceTimer();
  const waitMs = opts.coalesceMs > 0 ? opts.coalesceMs : (instantUrl ? 650 : (_wpQueueRunning ? 140 : 0));
  if (waitMs > 0) {
    _wpCoalesceTimer = setTimeout(() => {
      _wpCoalesceTimer = null;
      if (gen === _wpSwitchGen) runTask();
    }, waitMs);
  } else {
    runTask();
  }
}

function selectReceiptDockStyle(styleKey) {
  const cfg = getEffectiveReceiptConfig();
  if (cfg.style === styleKey && !S.wpLoadingLabel && !S.wpSoftBusy) return;
  applyReceiptOptionPatch({ style: styleKey }, { coalesceMs: 650 });
}

function toggleReceiptDockBool(field) {
  const cfg = getEffectiveReceiptConfig();
  applyReceiptOptionPatch({ [field]: !cfg[field] }, { coalesceMs: 650 });
}

function setReceiptDockOption(field, rawVal) {
  const cfg = getEffectiveReceiptConfig();
  const nextVal = (field === 'billLimit' || field === 'calMaxBars') ? Number(rawVal) : rawVal;
  if (cfg[field] === nextVal && !S.wpLoadingLabel && !S.wpSoftBusy) return;
  applyReceiptOptionPatch({ [field]: nextVal }, { coalesceMs: 650 });
}

function onReceiptDockQuickAction() {
  const cfg = getEffectiveReceiptConfig();
  if (cfg.style === 'current_book' && cfg.showNote) {
    applyReceiptOptionPatch({ cycleNote: true }, { loadingLabel: '正在切换书摘…' });
  } else {
    applyReceiptOptionPatch({ refresh: true }, { loadingLabel: '正在刷新小票…', toastOk: '已刷新当前小票壁纸' });
  }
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

  // Render hardware bezel only when model/mat/screen geometry changes
  const stage = document.getElementById('wpDeviceStage');
  const profile = resolveKindleShellProfile();
  const appearance = resolveShowcaseAppearance(profile);
  const { color } = appearance;

  if (stage) {
    const rawSize = typeof parseKindleScreenSize === 'function' ? parseKindleScreenSize() : { w: 1072, h: 1448 };
    const pw = Math.min(rawSize.w, rawSize.h);
    const ph = Math.max(rawSize.w, rawSize.h);
    const matKey = color && color.whiteMat ? 1 : 0;
    const shellKey = `${profile.id}:${matKey}:${pw}x${ph}`;
    if (S._wpShellKey !== shellKey || !document.getElementById('wpEinkLayer')) {
      stage.innerHTML = buildKindleShellMarkup(profile, color, pw, ph);
      S._wpShellKey = shellKey;
      S._wpScreenKey = '';
    }

    syncShowcaseLoadingOverlay();

    // While waiting for calendar/receipt generation, keep the current screen layer under the indicator.
    const waitingDynamicGen = (!!S.wpLoadingLabel || !!S.wpSoftBusy) && (activeTab === 'calendar' || activeTab === 'receipt');
    if (!waitingDynamicGen) {
      const nextScreen = buildShowcaseScreenState(activeTab);
      swapShowcaseScreenLayer(nextScreen, animateFade !== false);
    }
  }

  renderShowcaseAppearanceControls(appearance);

  renderReceiptDock(activeTab === 'receipt');
  renderCustomFilmstripDock(activeTab === 'custom');
  renderSystemScreensaverBar(activeTab);
  renderWallpaperManageModal();
}

const SYS_SS_TIP_DISMISSED_KEY = 'kd_sys_ss_cover_tip_dismissed';

function renderSystemScreensaverBar(activeTab) {
  const bar = document.getElementById('wpSysSsBar');
  const sw = document.getElementById('wpSysSsSwitch');
  if (!bar || !sw) return;
  const visible = activeTab === 'receipt' || activeTab === 'calendar' || activeTab === 'custom';
  bar.classList.toggle('is-open', visible);
  const enabled = !!(S.wpSystemScreensaver && S.wpSystemScreensaver.enabled);
  sw.classList.toggle('is-on', enabled);
  sw.setAttribute('aria-checked', enabled ? 'true' : 'false');
}

function toggleSystemScreensaver() {
  const cur = !!(S.wpSystemScreensaver && S.wpSystemScreensaver.enabled);
  if (cur) {
    applySystemScreensaverToggle(false);
    return;
  }
  let dismissed = false;
  try {
    dismissed = localStorage.getItem(SYS_SS_TIP_DISMISSED_KEY) === '1';
  } catch (_) {}
  if (dismissed || typeof openConfirm !== 'function') {
    applySystemScreensaverToggle(true);
    return;
  }
  openConfirm(
    '开启系统锁屏同步',
    '请在 Kindle「设置 → 屏幕和亮度」中关闭「显示封面」，否则原生书封会优先显示。开启后退出开源阅读锁屏即可直接显示当前壁纸。',
    '知道了，开启',
    false,
    (dontRemind) => {
      if (dontRemind) {
        try { localStorage.setItem(SYS_SS_TIP_DISMISSED_KEY, '1'); } catch (_) {}
      }
      applySystemScreensaverToggle(true);
    },
    { label: '下次不再提醒', checked: false }
  );
}

async function applySystemScreensaverToggle(next) {
  const prev = !!(S.wpSystemScreensaver && S.wpSystemScreensaver.enabled);
  S.wpSystemScreensaver = Object.assign({}, S.wpSystemScreensaver || {}, { enabled: next });
  renderSystemScreensaverBar(getShowcaseWallpaperMode());

  try {
    const r = await fetch('/api/wallpapers/system-screensaver', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ enabled: next }),
    });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok) {
      throw new Error(d.error || '切换系统锁屏同步失败');
    }
    if (d.systemScreensaver) S.wpSystemScreensaver = d.systemScreensaver;
    if (d.status && typeof syncRunModePillFromStatus === 'function') syncRunModePillFromStatus(d.status);
    renderSystemScreensaverBar(getShowcaseWallpaperMode());
    toast(next ? '已开启系统锁屏同步' : '已关闭系统锁屏同步，原厂壁纸已恢复', 'ok');
  } catch (e) {
    S.wpSystemScreensaver = Object.assign({}, S.wpSystemScreensaver || {}, { enabled: prev });
    renderSystemScreensaverBar(getShowcaseWallpaperMode());
    toast(e.message || '设置失败', 'err');
  }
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
  cancelReceiptCoalesceTimer();
  S.wpOptimisticTab = '';
  S.wpOptimisticCustomName = '';
  S.wpOptimisticRotate = null;
  S.wpReceiptPending = null;
  S.wpLoadingLabel = '';
  S.wpSoftBusy = false;
}

function selectShowcaseWallpaperMode(tab) {
  const curTab = getShowcaseWallpaperMode();
  if (tab === curTab && !S.wpLoadingLabel && !S.wpSoftBusy) return;
  cancelReceiptCoalesceTimer();
  S.wpSoftBusy = false;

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
        const targetStyle = (S.wpReceiptAuto && S.wpReceiptAuto.style) || 'current_book';
        const res = await enableReceiptAutoWallpaper({
          fromShowcase: true,
          silent: true,
          inlinePreview: true,
          style: targetStyle,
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

        clearShowcaseOptimistic();
        if (d.previewDataUrl) {
          rememberReceiptPreviewDataUrl(getEffectiveReceiptConfig(), d.previewDataUrl);
        }
        const nextScr = buildShowcaseScreenState('receipt');
        if (nextScr.preloadSrc) await preloadImageUrl(nextScr.preloadSrc);
        if (gen !== _wpSwitchGen) return;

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
