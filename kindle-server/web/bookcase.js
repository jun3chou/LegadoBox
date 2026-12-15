/* LegadoBox bookcase: on-demand shelf rows and interactive hardcover preview. */
(function () {
  'use strict';

  const BC_COLOR_CACHE_KEY = 'kd_bookcase_colors_v2';
  const COVER_HEIGHT_RATIO = 1.38;
  const BC_COLOR_CACHE_MAX = 300;
  const BC_COLOR_CONCURRENCY = 2;
  const BC_ENTRY_SAMPLES = 36;
  const ENTER_DURATION_MS = 820;
  const TURN_PAUSE_MS = 550;
  const TURN_DEG_PER_SEC = 20;
  const EXIT_DURATION_MS = 720;
  const MAX_PITCH_DEG = 55;
  const DRAG_DEG_PER_PX = 0.48;
  const FOLLOW_STIFFNESS = 9.5;
  const FLING_VEL_SCALE = 0.20;
  const FLING_DECAY = 4.2;
  const VEL_WINDOW_MS = 80;
  const TOUCH_SLOP_PX = 8;
  const WOOD_KEY = 'kd_bookcase_wood';
  const themes = document.getElementById('bookcaseThemes');

  function bcSetWood(wood) {
    const buttons = Array.from(themes.querySelectorAll('[data-wood]'));
    if (!buttons.some(b => b.dataset.wood === wood)) wood = 'auto';
    document.getElementById('shelfBookcase').dataset.wood = wood;
    buttons.forEach(b => b.setAttribute('aria-pressed', String(b.dataset.wood === wood)));
  }
  if (themes) {
    let saved;
    try { saved = localStorage.getItem(WOOD_KEY); } catch {}
    bcSetWood(saved);
    themes.addEventListener('click', event => {
      const button = event.target.closest('[data-wood]');
      if (!button) return;
      bcSetWood(button.dataset.wood);
      try { localStorage.setItem(WOOD_KEY, button.dataset.wood); } catch {}
    });
  }

  const MORANDI_PALETTES = [
    { bg: '#22384f', bg2: '#162535', fg: '#f2ece0', accent: '#d8b77a' },
    { bg: '#9b5239', bg2: '#7a3c27', fg: '#f7eee2', accent: '#ebd0a0' },
    { bg: '#3e624e', bg2: '#2d4a3a', fg: '#eff2e8', accent: '#d8cfa6' },
    { bg: '#6e2829', bg2: '#4d1a1b', fg: '#f5e8d8', accent: '#e1bc7a' },
    { bg: '#5a7d73', bg2: '#436058', fg: '#f3f5f1', accent: '#d9e3d8' },
    { bg: '#3f6270', bg2: '#2f4b56', fg: '#eef3f2', accent: '#c9e0e5' },
    { bg: '#b87d4b', bg2: '#946134', fg: '#fdf5e9', accent: '#f0d8a8' },
    { bg: '#5a4a66', bg2: '#42354c', fg: '#f1ecf4', accent: '#d8c8e2' },
    { bg: '#2e343c', bg2: '#1f2329', fg: '#eef1f4', accent: '#9bb3cc' },
    { bg: '#68734d', bg2: '#4d5638', fg: '#f4f4ec', accent: '#e0d3a1' },
    { bg: '#d8cbb2', bg2: '#c0b092', fg: '#2a241c', accent: '#8c5a2b' },
    { bg: '#384673', bg2: '#273257', fg: '#edf0f7', accent: '#c9d4ee' },
  ];

  // Directional key and fill lights
  const KEY_LIGHT = [-0.3198, -0.4197, 0.8494];
  const FILL_LIGHT = [0.4528, 0.2516, 0.8554];

  let _bcColorCache = null;
  let saveTimer = 0;
  let shelf = null;
  let _bcActive = null;
  const samples = new Map();
  const pending = new Set();

  /* === Math & Smooth Curves === */
  function bcClamp(v, lo, hi) {
    return Math.max(lo, Math.min(hi, v));
  }

  function bcLerp(a, b, t) {
    return a + (b - a) * t;
  }

  function bcSmoothstep(edge0, edge1, x) {
    const t = bcClamp((x - edge0) / Math.max(1e-6, edge1 - edge0), 0, 1);
    return t * t * (3 - 2 * t);
  }

  function bcNormalizeAngleDeg(deg) {
    let d = deg % 360;
    if (d > 180) d -= 360;
    if (d <= -180) d += 360;
    return d;
  }

  function bcClampPitch(p) {
    return bcClamp(p, -MAX_PITCH_DEG, MAX_PITCH_DEG);
  }

  function makeCubicBezier(p1x, p1y, p2x, p2y) {
    const cx = 3 * p1x;
    const bx = 3 * (p2x - p1x) - cx;
    const ax = 1 - cx - bx;
    const cy = 3 * p1y;
    const by = 3 * (p2y - p1y) - cy;
    const ay = 1 - cy - by;
    const sampleX = t => ((ax * t + bx) * t + cx) * t;
    const sampleY = t => ((ay * t + by) * t + cy) * t;
    const derivX = t => (3 * ax * t + 2 * bx) * t + cx;
    return x => {
      if (x <= 0) return 0;
      if (x >= 1) return 1;
      let t = x;
      for (let i = 0; i < 6; i++) {
        const dx = sampleX(t) - x;
        const d = derivX(t);
        if (Math.abs(dx) < 1e-4 || Math.abs(d) < 1e-5) break;
        t = bcClamp(t - dx / d, 0, 1);
      }
      return sampleY(t);
    };
  }

  const EASE_ENTER_GENTLE = makeCubicBezier(0.22, 0.80, 0.28, 1);

  function bcTurntableMatrix3(yawDeg, pitchDeg, m) {
    const yr = yawDeg * Math.PI / 180;
    const pr = pitchDeg * Math.PI / 180;
    const cy = Math.cos(yr);
    const sy = Math.sin(yr);
    const cp = Math.cos(pr);
    const sp = Math.sin(pr);
    // CSS rotateX(pitch) rotateY(yaw), applied right to left.
    m[0] = cy;       m[1] = 0;  m[2] = sy;
    m[3] = sp * sy;  m[4] = cp; m[5] = -sp * cy;
    m[6] = -cp * sy; m[7] = sp; m[8] = cp * cy;
  }

  function bcFaceShade(m, nx, ny, nz) {
    const sx = m[0] * nx + m[1] * ny + m[2] * nz;
    const sy = m[3] * nx + m[4] * ny + m[5] * nz;
    const sz = m[6] * nx + m[7] * ny + m[8] * nz;
    const key = Math.max(0, sx * KEY_LIGHT[0] + sy * KEY_LIGHT[1] + sz * KEY_LIGHT[2]);
    const fill = Math.max(0, sx * FILL_LIGHT[0] + sy * FILL_LIGHT[1] + sz * FILL_LIGHT[2]);
    const light = bcClamp(0.30 + 0.62 * key + 0.18 * fill, 0.18, 1.0);
    return { light, darkOverlay: bcClamp((1 - light) * 0.52, 0, 0.44), sheenX: bcClamp(50 + sx * 42, 6, 94) };
  }

  function bcSetScrollLocked(locked) {
    if (locked) _openModals.add('bcInspectOverlay');
    else _openModals.delete('bcInspectOverlay');
    syncModalScrollLock();
  }

  /* === Helpers & Typography === */
  function bcHash(str) {
    const s = String(str || '');
    let h = 2166136261;
    for (let i = 0; i < s.length; i++) {
      h ^= s.charCodeAt(i);
      h = Math.imul(h, 16777619);
    }
    return h >>> 0;
  }

  function bcEscape(s) {
    if (typeof esc === 'function') return esc(s);
    return String(s || '').replace(/[&<>"']/g, ch => ({
      '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;'
    }[ch]));
  }

  function bcCleanSpineTitle(raw) {
    const orig = String(raw || '').trim();
    // Keep volume and edition identifiers, including numbers in brackets.
    const name = orig.replace(/[（(【\[]([^）)】\]]*)[）)】\]]/g, (_, part) => {
      const text = part.trim();
      if (/^(?:电子书|精校版|完整无删减|免费试读|全本|完结|附赠.*)$/.test(text)) return '';
      return text ? ' ' + text + ' ' : '';
    }).replace(/^(?:经典文库|名著译丛|世界名著)[:：]\s*/, '').replace(/\s+/g, ' ').trim();
    return name || orig;
  }

  function bcFormatSpineAuthor(author) {
    const raw = String(author || '').replace(/[（(【\[][^）)】\]]*[）)】\]]/g, '')
      .replace(/\s*(著|译|编|绘|等)\s*$/g, '').trim();
    const first = raw.split(/[,，、/&]+/)[0].trim();
    const surname = first.split(/[·•\s]+/).pop() || '';
    return Array.from(surname).length <= 4 && !/^[A-Za-z.]+$/.test(surname) ? surname : '';
  }

  // Binding belongs to the book, independent of its neighbours and reading state.
  function bcBaseBindingStyle(b) {
    const name = b.name || '';
    if (/线装|古籍|古典文库/.test(name)) return 'thread';
    if (/典藏|珍藏|烫金/.test(name)) return 'gilt';
    if (/精装/.test(name)) return 'cloth-ribbed';
    if (/平装|文库本/.test(name)) return 'plain';
    if (/皮装|皮面/.test(name)) return 'leather';
    const h = bcHash('style:' + (b.id || b.name)) % 100;
    if (h < 24) return 'cloth-ribbed';
    if (h < 44) return 'leather';
    if (h < 69) return 'plain';
    if (h < 82) return 'gilt';
    return 'paper-cap';
  }

  function bcSoftCover(binding) {
    return binding === 'plain' || binding === 'paper-cap' || binding === 'thread';
  }

  let latinMetrics;
  function bcLatinWidth(title) {
    if (!latinMetrics) {
      const cv = document.createElement('canvas');
      cv.width = cv.height = 1;
      latinMetrics = cv.getContext('2d');
      if (!latinMetrics) return title.length * 0.55;
      latinMetrics.font = '600 100px Georgia, "Times New Roman", serif';
    }
    return latinMetrics.measureText(title).width / 100;
  }

  function bcSpineContent(b, width, height, style) {
    const title = bcCleanSpineTitle(b.name);
    const latin = /^[\x20-\x7E\u00C0-\u024F’“”–—]+$/.test(title);
    const chars = Array.from(title);
    const length = latin ? bcLatinWidth(title) : chars.length;
    const usable = height - (style === 'paper-cap' ? 53 : 47);
    // Keep the ink inside the raised rules, even on a two-column binding.
    const inset = width < 23 ? 3 : style === 'plain' || style === 'paper-cap' ? 4 : 5;
    const printWidth = width - 2 * inset;
    const leading = latin ? 1.25 : 1.14;
    const maxFont = bcClamp(width * 0.46, 12.5, 17);
    const minFont = latin ? 9 : 10.5;
    const author = bcFormatSpineAuthor(b.author);
    const authorCost = Array.from(author).length * 10.5 + 4;
    const volume = /\s(?:第.{1,6}[册部卷辑集篇]|[上中下]册|卷[一二三四五六七八九十0-9]+)$/.test(title);
    const minSecondary = volume ? 9.5 : minFont;
    const double = !latin && (volume || length * (minFont + 0.7) > usable) &&
      printWidth >= (minFont + minSecondary) * leading + 1;
    const lines = double ? 2 : 1;
    if (volume && !double && length * (minFont + 0.6) > usable) chars.splice(chars.lastIndexOf(' '), 1);
    const breakAt = volume && double ? chars.lastIndexOf(' ') : -1;
    const longest = breakAt > 0 ? Math.max(breakAt, length - breakAt - 1) : length;
    const showAuthor = author && longest * (minFont + 1) + authorCost <= usable;
    const available = Math.max(48, usable - (showAuthor ? authorCost : 0));
    const capacity = Math.floor(available / (minFont + 0.6)) * lines;
    // Middle ellipsis preserves the volume number at the end.
    if (!latin && chars.length > capacity && capacity > 4) {
      const tail = Math.min(4, Math.floor(capacity / 2));
      chars.splice(capacity - tail - 1, chars.length - capacity + 1, '…');
    }
    let middle = Math.ceil(chars.length / lines);
    if (double) {
      const split = volume ? chars.lastIndexOf(' ') : chars.findIndex(c => /[\s：:]/.test(c));
      if (split > 1 && Math.max(split, chars.length - split - 1) <= capacity / 2) {
        middle = split;
        chars.splice(split, 1);
      }
    }
    const parts = [chars.slice(0, middle), chars.slice(middle)].map(c => c.join('').trim()).filter(Boolean);
    const maxLen = latin ? length : Math.max(...parts.map(c => Array.from(c).length));
    const spacing = latin ? 0 : maxLen <= 3 ? 0.18 : maxLen <= 5 ? 0.11 : 0.045;
    const budget = (printWidth - (lines - 1)) / leading;
    const hasVolumeColumn = double && volume && /^(第|[上中下]册|卷)/.test(parts[1]);
    const volumeScale = 0.78;
    const mainWidth = hasVolumeColumn ? Math.min(budget / (1 + volumeScale), budget - minSecondary) : budget / lines;
    const size = bcClamp(Math.min(available / Math.max(1, maxLen) / (1 + spacing), mainWidth), minFont, maxFont);
    const columns = parts.map((c, idx) => {
      const secondary = idx && (hasVolumeColumn || /^(增订|修订)/.test(c));
      const font = secondary ? Math.max(minSecondary, size * volumeScale) : size;
      const text = bcEscape(c).replace(/(第|卷)(\d{2})(?=[册部卷辑集篇]|$)/, '$1<span class="bc-volume-number">$2</span>');
      return `<span class="bc-spine-title${latin ? ' is-latin' : ''}${secondary ? ' is-volume' : ''}" style="font-size:${font.toFixed(1)}px">${text}</span>`;
    }).join('');
    return `<span class="bc-spine-grain" aria-hidden="true"></span>
      ${style === 'paper-cap' ? '<span class="bc-spine-cap" aria-hidden="true"></span>' : ''}
      <span class="bc-spine-band top" aria-hidden="true"></span>
      <div class="bc-spine-title-box" style="--bc-tracking:${spacing}em;--bc-leading:${leading}">${columns}</div>
      <span class="bc-spine-divider" aria-hidden="true"></span>
      <div class="bc-spine-foot">
        ${showAuthor ? `<span class="bc-spine-author">${bcEscape(author)}</span>` : ''}
        <span class="bc-colophon-dot" aria-hidden="true"></span>
      </div>`;
  }

  // Estimate a printed edition from existing shelf metadata. Fixed-layout
  // pages are more useful than OCR counts, and image-heavy files are a weak hint.
  const BOOK_HEIGHT_MM = 210;
  function bcBookDepthMm(b, binding) {
    const count = Number(b.chapterTotal);
    const words = Number(b.wordCount);
    let pages;
    if (b.pageMode && count > 0) pages = count;
    else if (words > 0) pages = words / 500;
    else if (count > 0) pages = 60 + 28 * Math.sqrt(count);
    else if (b.fileSize > 0) pages = 80 + 240 * Math.sqrt(b.fileSize / 1000000);
    else pages = 220 + bcHash(b.id || b.name) % 201;

    // Paper caliper per printed page, plus both covers. Keep short works
    // legible and gently compress omnibus editions above 40 mm.
    const mm = pages * 0.0572 + (bcSoftCover(binding) ? 0.6 : 3.6);
    return mm > 40 ? 40 + 24 * (1 - Math.exp((40 - mm) / 32)) : Math.max(10, mm);
  }

  function bcBookSize(book, narrow) {
    const binding = bcBaseBindingStyle(book);
    const depthMm = bcBookDepthMm(book, binding);
    // Reserve a readable column on the shelf. The extra width tapers away
    // for thick books. Trim size stays stable as chapter counts change.
    const width = 16 + depthMm * (0.32 + 0.0025 * depthMm);
    const thicknessPx = Math.round(width * (narrow ? 1 : 1.12));
    const jitter = bcHash('h:' + (book.id || book.name)) % 21 - 10;
    const bias = binding === 'paper-cap' ? -7 : binding === 'gilt' ? 5 : 0;
    const heightPx = (narrow ? 153 : 173) + jitter + bias;
    return {book, thicknessPx, heightPx, depthMm};
  }

  /* === Cover Color Sampling & Cache === */
  function bcLoadColorCache() {
    if (_bcColorCache) return _bcColorCache;
    _bcColorCache = Object.create(null);
    try {
      const parsed = JSON.parse(localStorage.getItem(BC_COLOR_CACHE_KEY) || '{}');
      for (const [file, pal] of Object.entries(parsed).slice(-BC_COLOR_CACHE_MAX)) {
        if (pal && ['bg','bg2','fg','accent'].every(k => /^#[a-f0-9]{6}$/i.test(pal[k]))) {
          _bcColorCache[file] = pal;
        }
      }
    } catch {}
    return _bcColorCache;
  }

  function bcSaveColorCache() {
    if (!saveTimer) return;
    clearTimeout(saveTimer);
    saveTimer = 0;
    try { localStorage.setItem(BC_COLOR_CACHE_KEY, JSON.stringify(_bcColorCache)); } catch {}
  }

  function bcPaletteFromRgb(r, g, b) {
    // Leave a little room for highlights and shadows, without forcing neutral
    // covers to have a hue or splitting light and dark covers into two ranges.
    const rgb = [r, g, b].map(c => Math.round(7 + c * 0.94));
    const hex = values => '#' + values.map(c => Math.round(c).toString(16).padStart(2, '0')).join('');
    const [lr, lg, lb] = rgb.map(c => c <= 10 ? c / 3294.6 : ((c / 255 + 0.055) / 1.055) ** 2.4);
    const luminance = 0.2126 * lr + 0.7152 * lg + 0.0722 * lb;
    const light = luminance > 0.18;
    // Ease off the gradient near middle grey to keep small titles readable
    // at both ends of the spine, including the foil letters.
    const depth = bcSmoothstep(0, 0.12, Math.abs(luminance - 0.18));
    return {
      bg: hex(rgb),
      bg2: hex(rgb.map(c => c * (1 - 0.10 * depth))),
      fg: light ? '#030303' : '#ffffff',
      accent: hex(rgb.map(c => bcLerp(light ? 0 : 255, c, 0.17 * depth)))
    };
  }

  function bcGetPalette(b) {
    const cached = b.hasCover && b.coverFile && bcLoadColorCache()[b.coverFile];
    if (cached) return cached;
    const binding = bcBaseBindingStyle(b);
    if (binding === 'leather') return {bg:'#663622', bg2:'#361c15', fg:'#f4ddb2', accent:'#f1cf91'};
    if (binding === 'thread') return {bg:'#2e4868', bg2:'#203454', fg:'#f7ecd6', accent:'#ebe2c6'};
    return MORANDI_PALETTES[bcHash(b.id || b.name) % MORANDI_PALETTES.length];
  }

  function bcSetPalette(el, pal) {
    for (const key of ['bg', 'bg2', 'fg', 'accent']) el.style.setProperty('--sp-' + key, pal[key]);
    if (!el.classList.contains('bc-book3d')) return;

    // Derive paper from the same sampled colour as the binding. Limit the
    // chroma so white stays neutral and even vivid covers give legible pages.
    const rgb = pal.bg.slice(1).match(/../g).map(v => parseInt(v,16));
    const high = Math.max(...rgb), low = Math.min(...rgb);
    const tint = Math.min(.27, 20 / Math.max(1, high-low));
    const antique = el.dataset.binding === 'thread';
    const warm = rgb[0] > rgb[2] + 12 && rgb[0] >= rgb[1];
    const paper = antique ? [245,233,202] : rgb.map((c,i) =>
      248 - (high-c)*tint - (warm && i===2 ? 4 : 0));
    const dye = antique ? [163,112,59] : rgb;
    const colour = channels => 'rgb(' + channels.map(Math.round).join(',') + ')';
    const mix = (a,b,t) => colour(a.map((v,i) => bcLerp(v,b[i],t)));
    const ink = dye.map(c => 26 + c*.23);
    const colours = {
      paper:colour(paper), guard:mix(paper,dye,.09),
      note:mix(paper,[255,255,255],.56), pocket:mix(paper,dye,.29),
      ink:colour(ink), rule:mix(paper,ink,.28), imprint:mix(paper,ink,.76)
    };
    for (const [key,value] of Object.entries(colours)) el.style.setProperty('--bc-'+key,value);
  }

  function bcSampleCover(img, coverFile) {
    const targets = shelf?.covers.get(coverFile);
    if (!targets || bcLoadColorCache()[coverFile] || document.hidden) return;
    const cv = document.createElement('canvas');
    cv.width = 16;
    cv.height = 24;
    const ctx = cv.getContext('2d', { willReadFrequently: true });
    // Match the visible portion of the cover (object-fit: cover).
    const w = Math.min(img.naturalWidth, img.naturalHeight / COVER_HEIGHT_RATIO);
    const h = w * COVER_HEIGHT_RATIO;
    ctx.drawImage(img, (img.naturalWidth - w) / 2, (img.naturalHeight - h) / 2, w, h, 0, 0, cv.width, cv.height);
    const data = ctx.getImageData(0, 0, cv.width, cv.height).data;
    // Emphasize the fold next to the spine. A second pass over the same tiny
    // buffer reduces the influence of contrasting text and illustration.
    let r = 0, g = 0, b = 0;
    const fold = [16, 12, 8, 4];
    for (let pass = 0; pass < 2; pass++) {
      let rs = 0, gs = 0, bs = 0, total = 0;
      for (let i = 0; i < data.length; i += 4) {
        if (data[i + 3] < 180) continue;
        let weight = fold[(i / 4) % cv.width] || 1;
        if (pass) {
          const distance = (data[i] - r) ** 2 + (data[i + 1] - g) ** 2 + (data[i + 2] - b) ** 2;
          weight /= 1 + distance / (64 * 64);
        }
        rs += data[i] * weight;
        gs += data[i + 1] * weight;
        bs += data[i + 2] * weight;
        total += weight;
      }
      if (!total) return;
      r = rs / total;
      g = gs / total;
      b = bs / total;
    }
    const pal = bcPaletteFromRgb(r, g, b);
    const cache = bcLoadColorCache();
    cache[coverFile] = pal;
    const keys = Object.keys(cache);
    if (keys.length > BC_COLOR_CACHE_MAX) delete cache[keys[0]];
    if (!saveTimer) saveTimer = setTimeout(bcSaveColorCache, 600);
    for (const sp of targets) {
      bcSetPalette(sp, pal);
      // The original spine may already have moved into the preview.
      const book = sp.closest('.bc-book3d');
      if (book) bcSetPalette(book, pal);
    }
  }

  function bcCancelSamples() {
    pending.clear();
    for (const img of samples.values()) {
      img.onload = img.onerror = null;
      img.removeAttribute('src');
    }
    samples.clear();
    bcSaveColorCache();
  }

  function bcVisible() {
    return shelf && !document.hidden && S.tab === 1 && S.shelfMode === 'books' &&
      useBookcaseView() && shelf.stage.offsetWidth > 0;
  }

  function bcPumpSampleQueue() {
    if (!pending.size || !bcVisible() || S.bookcaseSession.overview) return;
    while (samples.size < BC_COLOR_CONCURRENCY && pending.size && shelf.sampleBudget > 0) {
      const coverFile = pending.values().next().value;
      pending.delete(coverFile);
      if (!shelf.covers.has(coverFile) || samples.has(coverFile) || bcLoadColorCache()[coverFile]) continue;
      shelf.sampleBudget--;
      const img = new Image();
      samples.set(coverFile, img);
      img.decoding = 'async';
      const done = () => {
        if (samples.get(coverFile) !== img) return;
        samples.delete(coverFile);
        bcPumpSampleQueue();
      };
      img.onload = () => {
        try {
          if (samples.get(coverFile) === img) bcSampleCover(img, coverFile);
        } catch {} finally { done(); }
      };
      img.onerror = done;
      img.src = `/api/shelf/cover?file=${encodeURIComponent(coverFile)}`;
    }
  }

  /* === Bookcase Shelf Packing & Rendering === */
  // Plan in shelf coordinates. A flat book is still the original upright spine,
  // rotated around its centre, so pulling it out needs no replacement artwork.
  function bcPlace(item, x, base, angle) {
    const rad = Math.abs(angle) * Math.PI / 180;
    const w = item.thicknessPx, h = item.heightPx;
    const width = w * Math.cos(rad) + h * Math.sin(rad);
    const height = h * Math.cos(rad) + w * Math.sin(rad);
    item.left = x + (width - w) / 2;
    item.bottom = base + (height - h) / 2;
    item.angle = angle;
    return x + width;
  }

  // A pile belongs to a device and an exact set of books. A different filter
  // or viewport can reuse it only when it produces the same set again.
  const PILE_LIMIT = 80;
  const bcPileKey = ids => JSON.stringify([...ids].sort());

  function bcLoadPiles() {
    const session = S.bookcaseSession;
    const device = S.status?.deviceId;
    const key = device ? 'kd_bookcase_piles_v1:' + device : '';
    if (session.pileStorage === key) return;
    session.pileStorage = key;
    session.piles.clear();
    if (!key) return;
    try {
      const saved = JSON.parse(localStorage.getItem(key) || '[]');
      if (!Array.isArray(saved)) return;
      for (const ids of saved.slice(-PILE_LIMIT)) {
        if (Array.isArray(ids) && ids.length >= 2 && ids.length <= 5 &&
            ids.every(id => typeof id === 'string') && new Set(ids).size === ids.length) {
          session.piles.set(bcPileKey(ids), ids);
        }
      }
    } catch {} // Private browsing can disable storage.
  }

  function bcRememberPile(row) {
    const {piles, pileStorage} = S.bookcaseSession;
    const ids = row.items.filter(item => item.angle === -90).map(item => item.book.id);
    piles.delete(row.pileKey);
    piles.set(row.pileKey, ids);
    if (piles.size > PILE_LIMIT) piles.delete(piles.keys().next().value);
    if (pileStorage) {
      try { localStorage.setItem(pileStorage, JSON.stringify([...piles.values()])); } catch {}
    }
  }

  // Read only the stats the page already has. Limit the bias to 7px so a
  // substantially larger book still forms the base of a new pile.
  function bcRecentReading(stats) {
    const recent = new Map();
    if (!stats) return recent;
    const from = parseYmdLocal(stats.today) || new Date();
    from.setDate(from.getDate() - 29);
    const cutoff = fmtYmdDate(from);
    for (const list of [stats.topBooksRecent, stats.books]) {
      for (const b of list || []) {
        if (!(b.recentSec > 0)) continue;
        const days = b.daily?.slice(-30).filter(d => d.date >= cutoff && d.sec > 0).length || 0;
        recent.set(b.id, Math.min(7, days + Math.log2(1 + b.recentSec / 300)));
      }
    }
    return recent;
  }

  function bcOrderPile(stack, recent) {
    const key = bcPileKey(stack.map(item => item.book.id));
    const order = S.bookcaseSession.piles.get(key);
    const size = item => item.heightPx - (recent.get(item.book.id) || 0);
    stack.sort((a, b) => order ? order.indexOf(a.book.id) - order.indexOf(b.book.id)
      : size(a) - size(b) || (b.book.lastOpened || 0) - (a.book.lastOpened || 0));
    return key;
  }

  // Try the fullest row first, taking consecutive books at the selected
  // position. Leave space for staggered ends and both neighbouring groups.
  function bcPlanPile(items, start, uprightCount, availW, availH, side, wanted) {
    const left = items.length - start;
    const minUpright = left <= wanted ? 0 : 1;
    for (let n = Math.min(uprightCount, left - 2); n >= minUpright; n--) {
      const split = side === 0 ? 0 : side === 1 ? n : Math.floor(n / 2);
      for (let count = Math.min(wanted, left - n); count >= 2; count--) {
        const standing = items.slice(start, start + n + count);
        const stack = standing.splice(split, count);
        if (stack.reduce((sum, b) => sum + b.thicknessPx, 0) > availH - 4) continue;
        const span = Math.max(...stack.map(b => b.heightPx)) + 6;
        const used = standing.reduce((sum, b) => sum + b.thicknessPx + 3, span) +
          (split > 0 ? 3 : 0) + (split < n ? 3 : 0);
        if (used <= availW) return {standing, stack, split, span, used};
      }
    }
    return null;
  }

  function bcPlacePile(plan, x) {
    // Place from bottom up, but keep focus order top to bottom.
    let y = 0;
    for (let j = plan.stack.length - 1; j >= 0; j--) {
      const item = plan.stack[j];
      item.pile = plan.stack;
      const seed = bcHash('pile:' + item.book.id);
      const offset = seed % 7 - 3;
      item.projection = 1 + ((seed >>> 6) % 4);
      bcPlace(item, x + (plan.span - item.heightPx) / 2 + offset, y, -90);
      y += item.thicknessPx;
    }
    return x + plan.span;
  }

  function bcPackRows(items, availW, availH) {
    const recent = bcRecentReading(S.readingStats);
    const rows = [];
    let start = 0, nextPile = 1, lastSide = -1;
    while (start < items.length) {
      let end = start, used = 0;
      while (end < items.length) {
        const next = used + (end === start ? 0 : 3) + items[end].thicknessPx;
        if (end > start && next > availW - 12) break;
        used = next;
        end++;
      }
      let plan = null;
      if (rows.length === nextPile || items.length - start <= 4) {
        // Stable variation without randomising the layout on every refresh.
        const seed = bcHash('bay:' + items[start].book.id);
        let side = seed % 3; // left, right or between two upright groups
        if (side === lastSide) side = (side + 1 + ((seed >>> 3) % 2)) % 3;
        plan = bcPlanPile(items, start, end - start, availW, availH, side, 2 + ((seed >>> 11) % 4));
        if (plan) lastSide = side;
        nextPile = rows.length + 2 + ((seed >>> 8) % 3);
      }
      const standing = plan ? plan.standing : items.slice(start, end);
      const pileKey = plan ? bcOrderPile(plan.stack, recent) : null;
      const split = plan ? plan.split : standing.length;
      const free = availW - (plan ? plan.used : used);
      const lean = standing.length > 1 && free >= 30;
      const leanRight = lean && rows.length % 4 === 2;
      let x = 0;
      const rowItems = plan ? [...standing.slice(0, split), ...plan.stack, ...standing.slice(split)] : standing;
      for (let i = 0; i < standing.length; i++) {
        if (plan && i === split) {
          x = bcPlacePile(plan, x + (i ? 6 : 0)) + 6;
        }
        const item = standing[i];
        const seed = bcHash('seat:' + item.book.id);
        const tilted = lean && i === (leanRight ? 0 : standing.length - 1);
        const angle = tilted ? (leanRight ? 1 : -1) * (6 + seed % 4) : 0;
        if (i > 0 && i !== split) x += tilted || (leanRight && i === 1) ? 0 : 1 + seed % 3;
        x = bcPlace(item, x, 0, angle);
      }
      if (plan && split === standing.length) bcPlacePile(plan, x + (split ? 6 : 0));
      rows.push({items: rowItems, pileKey, availW});
      start += rowItems.length;
    }
    return rows;
  }

  // Rows contain upright IDs or arrays of IDs (one pile, top first). Keeping
  // columns explicit lets two piles touch without merging on the next visit.
  const resetOrder = document.getElementById('bookcaseResetOrder');
  const topbar = document.getElementById('bookcaseTop');
  const save = document.getElementById('bcSave');
  const saveExit = document.getElementById('bcSaveExit');
  const localExit = document.getElementById('bcLocalExit');
  const endpoint = '/api/shelf/bookcase';

  function bcSaveState(session) {
    resetOrder.hidden = !session.order;
    save.disabled = saveExit.disabled = !!session.saving || !session.orderKey;
    localExit.disabled = !!session.localFailed || !!session.saving;
    save.textContent = session.saving ? '保存中…' : session.dirty ? '保存 •' : session.saved ? '已保存' : '保存';
  }

  function bcCache(session) {
    session.localFailed = !session.orderKey;
    if (!session.orderKey) return;
    try {
      if (session.order || session.dirty) {
        localStorage.setItem(session.orderKey, JSON.stringify({...session.order, dirty:session.dirty}));
      } else localStorage.removeItem(session.orderKey);
    } catch {
      session.localFailed = true;
      toast('本机存储不可用，请保存到 Kindle', 'warn');
    }
  }

  function bcWriteOrder(order) {
    const session = S.bookcaseSession;
    session.order = order;
    session.dirty = true;
    session.revision++;
    bcCache(session);
    bcSaveState(session);
  }

  async function bcRequest(deviceId, order) {
    const controller = new AbortController();
    const timer = setTimeout(() => controller.abort(), 10000);
    try {
      const options = order === undefined ? {cache:'no-store'} : {
        method:'POST', headers:{'Content-Type':'application/json'}, body:JSON.stringify({deviceId,order})
      };
      const response = await fetch(endpoint, {...options, signal:controller.signal});
      const data = await response.json();
      if (!response.ok || !data.ok || data.deviceId !== deviceId) throw Error();
      return data.order;
    } finally {
      clearTimeout(timer);
    }
  }

  async function bcLoadOrder(session, device) {
    const revision = session.revision;
    try {
      const order = await bcRequest(device);
      if (S.bookcaseSession !== session || S.status?.deviceId !== device ||
          session.revision !== revision || session.dirty || session.saving) return;
      const changed = JSON.stringify(order) !== JSON.stringify(session.order);
      session.saved = !!order;
      session.order = order;
      bcSaveState(session);
      if (changed) {
        bcCache(session);
        if (shelf?.drag) session.pendingLayout = true;
        else renderShelf();
      }
    } catch { /* The device cache remains usable offline. */ }
  }

  function bcReadOrder() {
    const session = S.bookcaseSession;
    const device = S.status?.deviceId;
    const key = device ? 'kd_bookcase_order_v1:' + device : '';
    if (session.orderKey !== key) {
      Object.assign(session, {orderKey:key, order:null, dirty:false, saved:false, saving:false, localFailed:!key, pendingLayout:false,
        bay:0, overview:false, revision:(session.revision || 0) + 1});
      try {
        const saved = key && JSON.parse(localStorage.getItem(key));
        if (Array.isArray(saved?.rows) && saved.rows.every(row => Array.isArray(row) &&
            row.every(col => typeof col === 'string' || (Array.isArray(col) &&
              col.every(id => typeof id === 'string'))))) {
          session.order = {width:saved.width, rows:saved.rows, sides:saved.sides};
        }
        // Pre-sync releases only wrote local orders. Treat them as drafts.
        session.dirty = !!saved && saved.dirty !== false;
      } catch {}
      if (device && !session.dirty) bcLoadOrder(session, device);
    }
    bcSaveState(session);
    return session.order;
  }

  async function bcSave(exit) {
    const session = S.bookcaseSession;
    if (!session || session.saving || !session.orderKey || !shelf) return;
    const deviceId = S.status?.deviceId;
    if (session.orderKey !== 'kd_bookcase_order_v1:' + deviceId) return;
    // Save the current automatic arrangement too, unless explicitly reset.
    const order = session.order || (session.dirty ? null : bcSnapshot());
    const revision = ++session.revision;
    session.saving = true;
    bcSaveState(session);
    try {
      await bcRequest(deviceId, order);
      if (session !== S.bookcaseSession || S.status?.deviceId !== deviceId || revision !== session.revision) return;
      Object.assign(session, {order, dirty:false, saved:true});
      bcCache(session);
      if (exit && _openModals.has('bcExitPrompt')) {
        closeModal('bcExitPrompt');
        transitionBookcase(false, false, true);
      } else toast('书柜已保存到 Kindle');
    } catch {
      if (session === S.bookcaseSession && S.status?.deviceId === deviceId) {
        document.getElementById('bcExitHint').textContent = '保存失败，请检查 Kindle 连接后重试。';
        toast('未能保存到 Kindle，当前布局已保留', 'warn');
      }
    } finally {
      if (session === S.bookcaseSession && session.orderKey === 'kd_bookcase_order_v1:' + deviceId) {
        session.saving = false;
        bcSaveState(session);
        showBookcaseTools();
      }
    }
  }

  save.onclick = () => bcSave(false);
  saveExit.onclick = () => bcSave(true);
  localExit.onclick = () => {
    closeModal('bcExitPrompt');
    transitionBookcase(false, false, true);
  };

  resetOrder.addEventListener('click', () => {
    const session = S.bookcaseSession;
    const key = session?.orderKey;
    openConfirm('恢复自动排列？', '恢复后可重新保存到 Kindle，普通书架保持不变。', '恢复', false, () => {
      if (!session || session !== S.bookcaseSession || key !== session.orderKey) return;
      bcWriteOrder(null);
      session.piles.clear();
      try { if (session.pileStorage) localStorage.removeItem(session.pileStorage); } catch {}
      renderShelf();
      showBookcaseTools();
    });
  });

  function bcColumns(row) {
    const cols = [];
    for (const item of row.items) {
      if (!item.pile) cols.push(item.book.id);
      else if (item === item.pile[0]) cols.push(item.pile.map(i => i.book.id));
    }
    return cols;
  }

  // Replay only IDs present in this view. Pack overflow forward, split piles
  // at the headroom limit and append new books without disturbing saved ones.
  function bcManualRows(order, items, availW, availH) {
    const remaining = new Map(items.map(item => [item.book.id, item]));
    const rows = [];
    let row, x, overflow = false;
    function place(group, flat) {
      const span = flat ? Math.max(...group.map(i => i.heightPx)) + 6 : group[0].thicknessPx;
      const gap = flat || row?.items[row.items.length - 1]?.pile ? 6 : 2;
      if (!row || x + gap + span > availW) {
        if (row) overflow = true;
        row = {items: [], availW};
        rows.push(row);
        x = 0;
      } else x += gap;
      if (flat) x = bcPlacePile({stack:group, span}, x);
      else x = bcPlace(group[0], x, 0, 0);
      row.items.push(...group);
    }
    for (const [n, cols] of order.rows.entries()) {
      const start = rows.length;
      if (!overflow) row = null;
      overflow = false;
      for (const col of cols) {
        const flat = Array.isArray(col);
        let group = [], height = 0;
        for (const id of flat ? col : [col]) {
          const item = remaining.get(id);
          if (!item) continue;
          remaining.delete(id);
          if (height + item.thicknessPx > availH - 4 && group.length) {
            place(group, flat);
            group = [];
            height = 0;
          }
          group.push(item);
          height += item.thicknessPx;
        }
        if (group.length) place(group, flat);
      }
      if (!cols.length && !row) rows.push({items:[], availW});
      if (rows[start]) rows[start].side = order.sides?.[n] || 0;
    }
    for (const item of remaining.values()) place([item], false);
    for (const bay of rows) {
      const last = bay.items[bay.items.length - 1];
      if (!last) continue;
      const seed = bcHash('seat:' + last.book.id);
      const single = bay.items.length === 1;
      if (last.pile && last.pile.length === bay.items.length) {
        const offset = (availW - Math.max(...bay.items.map(i => i.heightPx)) - 6) / 2;
        for (const item of bay.items) item.left += offset;
        continue;
      }
      if (bay.side === 1) {
        const end = last.left + (last.thicknessPx + (last.pile ? last.heightPx : last.thicknessPx))/2;
        const shift = Math.max(0, availW - end - (last.pile ? 4 : 0));
        for (const item of bay.items) item.left += shift;
        const first = bay.items[0];
        if (!first.pile && shift >= 30) {
          const right = first.left + first.thicknessPx;
          const span = bcPlace(first,0,first.bottom,7);
          first.left += right - span;
        }
        continue;
      }
      if (single && bay.side === -1) bcPlace(last, 0, last.bottom, -7);
      if (!last.pile && bay.items.length > 1 && availW - last.left - last.thicknessPx >= 30) {
        bcPlace(last, last.left, last.bottom, -(6 + seed % 4));
      }
    }
    return rows;
  }

  function bcSnapshot() {
    const rows = shelf.rows.slice(0, shelf.actual ? shelf.actual * ROWS : shelf.rows.length);
    return {width:shelf.availW, rows:rows.map(bcColumns), sides:rows.map(r => r.side || 0)};
  }

  // Reinsert hidden IDs in their original slots when arranging a filtered
  // shelf. Moves of entire rows carry the hidden part of those rows too.
  function bcSaveOrder(order, permutation) {
    const old = S.bookcaseSession.order;
    if (old && (shelf.items.size < S.shelf.length || S.shelfSnapshotTotal > S.shelf.length)) {
      old.rows.forEach((cols, n) => {
        const index = permutation?.[n] ?? n;
        while (order.rows.length <= index) {
          order.rows.push([]);
          order.sides.push(0);
        }
        const dest = order.rows[index];
        cols.forEach((col, at) => {
          if (Array.isArray(col)) {
            const hidden = col.filter(id => !shelf.items.has(id));
            if (!hidden.length) return;
            const pile = dest.find(c => Array.isArray(c) && c.some(id => col.includes(id)));
            if (pile) hidden.forEach(id => pile.splice(col.indexOf(id), 0, id));
            else dest.splice(at, 0, hidden);
          } else if (!shelf.items.has(col)) dest.splice(at, 0, col);
        });
      });
    }
    // Keep intentional gaps. A wholly empty trailing cabinet is provisional.
    while (order.rows.length > ROWS && order.rows.slice(-ROWS).every(r => !r.length)) {
      order.rows.splice(-ROWS);
      order.sides.splice(-ROWS);
    }
    bcWriteOrder(order);
  }

  const BC_LEDGE = '<div class="bc-ledge" title="拖动交换整层" aria-hidden="true"><div class="bc-ledge-top"></div><div class="bc-ledge-front"></div></div>';

  function bcMountRow(row) {
    if (row.el.classList.contains('is-mini')) {
      row.el.classList.remove('is-mini');
      row.el.replaceChildren();
    }
    if (row.el.firstChild) return;
    row.el.innerHTML = '<div class="bc-row-inner">' + row.items.map(item => {
      const { book: b, thicknessPx: width, heightPx: height, angle } = item;
      const flat = angle === -90;
      const depth = flat ? `;--bc-projection:${item.projection}px` : '';
      const distance = Math.abs((item.left + width / 2) / row.availW - 0.5);
      const light = 1 - 0.78 * bcSmoothstep(0.1, 0.5, distance);
      const pose = flat ? ' is-flat' : angle ? ' is-tilted' : '';
      const pal = bcGetPalette(b);
      const style = bcBaseBindingStyle(b);
      const label = [b.name, b.author].filter(Boolean).join(' · ');
      return `<div class="bc-spine-wrap${pose}" data-book-id="${bcEscape(b.id)}" data-angle="${angle}"
          style="left:${item.left}px;bottom:${item.bottom}px;width:${width}px;height:${height}px;--bc-angle:${angle}deg${depth}"
          role="button" tabindex="0" aria-haspopup="dialog" aria-label="${bcEscape(label)}">
        <div class="bc-spine-unit${flat ? ' is-flat' : ''}" style="--bc-light:${light.toFixed(2)}${depth}">
          <div class="bc-spine style-${style}${width < 23 ? ' is-slim' : ''}${flat ? ' is-flat' : ''}" style="width:${width}px;height:${height}px;--sp-bg:${pal.bg};--sp-bg2:${pal.bg2};--sp-fg:${pal.fg};--sp-accent:${pal.accent}">
            ${bcSpineContent(b, width, height, style)}
          </div>
        </div>
      </div>`;
    }).join('') + '</div>' + BC_LEDGE;
    Array.from(row.el.firstElementChild.children).forEach((wrap, i) => {
      const item = row.items[i];
      item.wrap = wrap;
      const b = item.book;
      if (!b.hasCover || !b.coverFile) return;
      if (!shelf.covers.has(b.coverFile)) shelf.covers.set(b.coverFile, new Set());
      shelf.covers.get(b.coverFile).add(wrap.querySelector('.bc-spine'));
      if (!bcLoadColorCache()[b.coverFile]) pending.add(b.coverFile);
    });
    bcPumpSampleQueue();
  }

  function bcUnmountRow(row) {
    if (shelf.drag?.sourceEl && row.el.contains(shelf.drag.sourceEl)) return;
    if (row.el.classList.contains('is-mini')) {
      row.el.classList.remove('is-mini');
      row.el.replaceChildren();
      return;
    }
    if (!row.el.firstChild || row.el.contains(document.activeElement) ||
        row.el.contains(_bcActive?.spineWrapEl || null)) return;
    if (shelf.peek && row.el.contains(shelf.peek)) bcEndPeek();
    for (const item of row.items) {
      const file = item.book.coverFile;
      const targets = shelf.covers.get(file);
      if (targets) {
        targets.delete(item.wrap.querySelector('.bc-spine'));
        if (!targets.size) {
          shelf.covers.delete(file);
          pending.delete(file);
        }
      }
      item.wrap = null;
    }
    row.el.replaceChildren();
  }

  function bookcaseSpineById(id) {
    const item = shelf?.items.get(id);
    if (!item) return null;
    bcMountRow(item.row);
    return item.wrap;
  }

  const bcPointerEvents = ['pointerdown', 'pointermove', 'pointerup', 'pointercancel', 'pointerleave'];

  function bcPeekAt(target) {
    const wrap = target?.closest('.bc-spine-wrap');
    if (shelf.peek === wrap) return;
    shelf.peek?.classList.remove('is-peeking');
    shelf.peek = wrap;
    wrap?.classList.add('is-peeking');
  }

  function bcEndPeek() {
    if (!shelf) return;
    bcPeekAt(null);
  }

  // Hit-test the original layout, not the animated neighbours. Otherwise
  // opening a gap would change the drop target under a stationary finger.
  function bcDropAt(d) {
    const {rows, availW, scale} = shelf;
    const index = bcRowAt(d.x,d.y);
    if (index < 0) return null;
    const row = rows[index];
    const inner = row.el.firstElementChild.getBoundingClientRect();
    // Use the final slot even while the new cabinet is sliding in.
    const x = (d.x - (shelf.width - inner.width) / 2) / scale;
    const y = (inner.bottom - d.y) / scale;
    const cols = d.rows[index];
    if (!cols.length || (cols.length === 1 && cols.flat().length === 1 && cols.flat()[0] === d.item.book.id)) {
      const side = x < availW * .4 ? -1 : x > availW * .6 ? 1 : 0;
      return {index, at:0, flat:side === 0, side};
    }

    let at = 0, end = 0;
    for (const col of cols) {
      const pile = Array.isArray(col);
      const item = shelf.items.get(pile ? col[0] : col);
      const center = item.left + item.thicknessPx / 2;
      const half = (pile ? item.heightPx : item.thicknessPx) / 2;
      if (pile && Math.abs(x - center) < half - 9) {
        const stack = item.pile;
        const level = stack.findIndex(b => y >= b.bottom + b.heightPx / 2);
        return {index, at, level:level < 0 ? stack.length : level, flat:true};
      }
      if (x < center) break;
      end = center + half;
      at++;
    }
    return {index, at, flat:at === cols.length && x > end + 16};
  }

  function bcInsertColumn(cols, id, target) {
    // Insert a unique marker before removing the source, including when
    // moving down inside the same pile or forward inside the same row.
    const marker = {};
    const copy = cols.slice();
    if (target) {
      if (target.level != null) {
        copy[target.at] = [...copy[target.at]];
        copy[target.at].splice(target.level, 0, marker);
      } else copy.splice(target.at, 0, target.flat ? [marker] : marker);
    }
    const move = values => values.filter(v => v !== id).map(v => v === marker ? id : v);
    return move(copy).map(c => Array.isArray(c) ? move(c) : c).filter(c => c.length);
  }

  function bcClearGap(d) {
    d.slot.remove();
    for (const el of d.shifted) {
      el.style.removeProperty('transform');
    }
    d.shifted.clear();
  }

  function bcPreviewGap(d, target) {
    bcClearGap(d);
    d.target = target;
    if (!target) return;
    const {index} = target;
    const {rows, availW, availH, rowHeight} = shelf;
    const source = Number(d.item.row.el.dataset.row);
    if (source !== index && d.item.pile) {
      // Close the old gap under the books that have lost support.
      for (const above of d.item.pile) {
        if (above === d.item) break;
        if (!above.wrap) continue;
        above.wrap.style.transform = `translateY(${d.item.thicknessPx}px) rotate(-90deg)`;
        d.shifted.add(above.wrap);
      }
    }

    // Only project mounted rows, without re-rendering them or fetching covers.
    const plan = [bcInsertColumn(d.rows[index] || [], d.item.book.id, target)];
    for (let i = index + 1; i < (S.bookcaseSession.bay+1)*ROWS; i++) {
      plan.push(i === source ? bcInsertColumn(d.rows[i], d.item.book.id, null) : d.rows[i]);
    }
    const items = plan.flat(2).map(id => ({...shelf.items.get(id), pile:null}));
    const sides = d.sides.slice(index);
    if (target.side != null) sides[0] = target.side;
    const preview = bcManualRows({width:availW, rows:plan, sides}, items, availW, availH);
    preview.forEach((bay, offset) => {
      const inner = rows[index + offset]?.el.firstElementChild;
      for (const next of bay.items) {
        const orig = shelf.items.get(next.book.id);
        if (orig === d.item) {
          if (!inner) continue;
          d.slot.style.cssText = `left:${next.left}px;bottom:${next.bottom}px;width:${next.thicknessPx}px;height:${next.heightPx}px;transform:rotate(${next.angle}deg)`;
          inner.appendChild(d.slot);
        } else if (orig.wrap) {
          const dy = (index + offset - Number(orig.row.el.dataset.row)) * rowHeight / shelf.scale;
          orig.wrap.style.transform = `translate(${next.left-orig.left}px,${dy+orig.bottom-next.bottom}px) rotate(${next.angle}deg)`;
          d.shifted.add(orig.wrap);
        }
      }
    });
  }

  function bcRowAt(x,y) {
    const {bay,overview} = S.bookcaseSession;
    const i = overview ? Number(document.elementFromPoint(x,y)?.closest('.bc-bay')?.dataset.bay) : bay;
    if (!shelf.bays[i] || x < 0 || x > innerWidth) return -1;
    for (let n = i*ROWS; n < (i+1)*ROWS; n++) {
      const r = shelf.rows[n].el.getBoundingClientRect();
      if (y >= r.top && y <= r.bottom) return n;
    }
    return -1;
  }

  function bcEdge(d) {
    if (S.bookcaseSession.overview) return;
    const dir = d.x < 28 ? -1 : d.x > innerWidth - 28 ? 1 : 0;
    if (dir === d.edge) return;
    clearTimeout(d.timer);
    d.edge = dir;
    if (!dir) return;
    d.timer = setTimeout(() => {
      if (d !== shelf?.drag) return;
      const to = S.bookcaseSession.bay + dir;
      if (to < 0) return;
      if (to === shelf.bays.length) {
        if (d.provisional) return;
        d.provisional = bcAddBay();
        for (let i = 0; i < ROWS; i++) {
          d.rows.push([]);
          d.sides.push(0);
        }
        bcNavigate(to-1, false, true);
      }
      bcNavigate(to);
      bcMoveDrag(d);
    }, 500);
  }

  function bcMoveDrag(d) {
    if (d !== shelf?.drag) return;
    d.raf = 0;
    bcEdge(d);
    const {ghost, item} = d;
    ghost.style.left = d.x + d.dx + 'px';
    ghost.style.top = d.y + d.dy + 'px';
    if (!item) {
      const index = bcRowAt(d.x,d.y);
      const bay = document.elementFromPoint(d.x,d.y)?.closest('.bc-bay');
      d.dest = d.whole ? Number(bay?.dataset.bay) * ROWS : index;
      d.highlight?.classList.remove('is-target');
      d.highlight = d.whole ? bay : shelf.rows[index]?.el;
      d.highlight?.classList.add('is-target');
      return;
    }
    const target = bcDropAt(d);
    const key = JSON.stringify(target);
    if (d.key !== key) {
      d.key = key;
      bcPreviewGap(d, target);
    }
    const flat = target ? target.flat : !!item.pile;
    d.angle = flat ? -90 : 0;
    ghost.style.transform = 'translate(-50%, -50%) rotate('+d.angle+'deg) scale('+shelf.scale*1.065+')';
    ghost.classList.toggle('is-flat', flat);
    ghost.querySelector('.bc-spine').classList.toggle('is-flat', flat);
  }

  function bcLift(d) {
    try { shelf.stage.setPointerCapture(d.pointer); } catch { return; }
    bcEndPeek();
    shelf.swept = true;
    shelf.touchTarget = null;
    if (d.swipe) return;
    showBookcaseTools(false);
    Object.assign(d, bcSnapshot());
    while (d.rows.length < shelf.rows.length) {
      d.rows.push([]);
      d.sides.push(0);
    }
    d.shifted = new Set();
    d.slot = document.createElement('div');
    d.slot.className = 'bc-drop-slot';
    const src = d.sourceEl;
    const r = src.getBoundingClientRect();
    d.dx = r.left + r.width/2 - d.startX;
    d.dy = r.top + r.height/2 - d.startY;
    if (d.item) {
      d.ghost = src.firstElementChild.cloneNode(true);
      d.ghost.classList.add('bc-drag-book');
      d.ghost.style.transform = 'translate(-50%, -50%) rotate('+d.item.angle+'deg) scale('+shelf.scale+')';
    } else {
      // Carry a small wooden shelf with its books, including the current finish.
      const ghost = d.ghost = shelf.stage.cloneNode(false);
      ghost.removeAttribute('id');
      ghost.classList.remove('is-wide');
      ghost.classList.add('bc-drag-shelf');
      ghost.style.width = shelf.width+'px';
      ghost.style.height = (d.whole ? shelf.height : shelf.rowHeight)+'px';
      ghost.style.transform = 'translate(-50%, -50%) scale('+shelf.zoom*.91+')';
      const bay = document.createElement('div');
      bay.className = 'bc-bay';
      if (d.whole) bay.appendChild(src.firstElementChild.cloneNode(true));
      for (const row of shelf.rows.slice(d.source,d.source+(d.whole ? ROWS : 1))) {
        const el = document.createElement('div');
        el.className = 'bc-row';
        bcMiniRow({el,items:row.items});
        bay.appendChild(el);
      }
      ghost.appendChild(bay);
    }
    d.ghost.setAttribute('aria-hidden','true');
    shelf.stage.classList.add('is-arranging');
    src.classList.add('is-carried');
    document.body.appendChild(d.ghost);
    bcMoveDrag(d);
  }

  function bcCommitDrag(d) {
    const {rows, sides, width, source} = d;
    const order = {rows,sides,width};
    if (!d.item) {
      const dest = d.dest;
      if (!rows[dest] || source === dest) return false;
      const permutation = {};
      for (let i = 0; i < (d.whole ? ROWS : 1); i++) {
        const a = source+i, b = dest+i;
        permutation[a] = b;
        permutation[b] = a;
        [rows[a],rows[b]] = [rows[b],rows[a]];
        [sides[a],sides[b]] = [sides[b],sides[a]];
      }
      bcSaveOrder(order, permutation);
      return true;
    }
    const target = bcDropAt(d);
    if (!target) return false;
    const id = d.item.book.id;
    const index = target.index;
    const before = rows[source];
    if (source !== index) {
      rows[source] = bcInsertColumn(before, id, null);
      if (!rows[source].length) sides[source] = 0;
    }
    rows[index] = bcInsertColumn(rows[index], id, target);
    if (source === index && JSON.stringify(before) === JSON.stringify(rows[index]) &&
        (target.side == null || target.side === sides[index])) return false;
    if (target.side != null) sides[index] = target.side;
    bcSaveOrder(order);
    return true;
  }

  function bcFinishDrag(commit = false) {
    const d = shelf?.drag;
    if (!d) return false;
    const {stage} = shelf;
    const session = S.bookcaseSession;
    if (d.ghost && commit) {
      cancelAnimationFrame(d.raf);
      bcMoveDrag(d);
    }
    shelf.drag = null;
    clearTimeout(d.timer);
    cancelAnimationFrame(d.raf);
    if (stage.hasPointerCapture(d.pointer)) stage.releasePointerCapture(d.pointer);
    if (d.swipe && d.moved && commit && Math.abs(d.x-d.startX) > Math.max(36,Math.abs(d.y-d.startY))) {
      bcNavigate(session.bay + Math.sign(d.startX-d.x));
    }
    if (!d.ghost) {
      if (session?.pendingLayout) {
        session.pendingLayout = false;
        queueMicrotask(() => { if (session === S.bookcaseSession) renderShelf(); });
      }
      return !!d.moved;
    }
    const from = d.ghost.getBoundingClientRect();
    d.ghost.remove();
    d.highlight?.classList.remove('is-target');
    bcClearGap(d);
    stage.classList.remove('is-arranging');
    d.sourceEl.classList.remove('is-carried');
    if (!session) return true;
    const changed = commit && bcCommitDrag(d);
    if (!changed && !session.overview && session.bay !== d.startBay) bcNavigate(d.startBay);
    if (changed || d.provisional || session.pendingLayout) {
      session.pendingLayout = false;
      renderShelf();
      if (!shelf) return true;
      shelf.swept = true;
    }
    showBookcaseTools();
    const wrap = d.item && shelf.items.get(d.item.book.id)?.wrap;
    if (wrap && !bcReducedMotion()) {
      const to = wrap.getBoundingClientRect();
      const x = (from.left + from.width/2 - to.left - to.width/2) / shelf.scale;
      const y = (from.top + from.height/2 - to.top - to.height/2) / shelf.scale;
      if (Math.abs(y) < innerHeight && wrap.animate) wrap.animate([
        {transform:'translate('+x+'px,'+y+'px) rotate('+d.angle+'deg) scale(1.065)'},
        {transform:'rotate('+wrap.dataset.angle+'deg)'}
      ], {duration:240, easing:'ease-out'});
    }
    return true;
  }

  function bcDragPointer(e) {
    const x = e.clientX, y = e.clientY;
    if (e.type === 'pointerdown') {
      bcFinishDrag();
      if (!e.isPrimary || e.button !== 0 || _openModals.size) return false;
      const hit = document.elementFromPoint(x,y);
      const {overview, bay} = S.bookcaseSession;
      const item = !overview && shelf.items.get(hit?.closest('.bc-spine-wrap')?.dataset.bookId);
      const cabinet = hit?.closest('.bc-bay');
      let source = item ? Number(item.row.el.dataset.row) : bcRowAt(x,y);
      const row = shelf.rows[source];
      const ledge = row && y >= row.el.getBoundingClientRect().bottom - Math.max(12,22*shelf.zoom);
      const whole = overview && cabinet && !ledge;
      if (whole) {
        source = Number(cabinet.dataset.bay)*ROWS;
        if (Number(cabinet.dataset.bay) >= shelf.actual) return false;
      }
      const sourceEl = whole ? cabinet : item ? item.wrap : ledge && row.items.length ? row.el : null;
      if (!sourceEl && overview) return false;
      shelf.drag = {item, source, sourceEl, whole, swipe:!sourceEl, startBay:bay,
        touch:e.pointerType !== 'mouse', pointer:e.pointerId, x,y,startX:x,startY:y};
      return false;
    }
    const d = shelf.drag;
    if (!d || e.pointerId !== d.pointer) return false;
    if (e.type === 'pointerleave' && d.moved) return true;
    if (e.type === 'pointermove' || e.type === 'pointerup') {
      d.x = x;
      d.y = y;
      if (!d.moved && Math.hypot(x-d.startX,y-d.startY) >= 6) {
        d.moved = true;
        bcLift(d);
      }
      if (e.type === 'pointermove') {
        if (d.ghost && !d.raf) d.raf = requestAnimationFrame(() => bcMoveDrag(d));
        return !!d.moved;
      }
    }
    return bcFinishDrag(e.type === 'pointerup');
  }

  function bcBlockPan(e) {
    if (shelf?.drag?.ghost && e.cancelable) {
      e.preventDefault();
      e.stopPropagation();
    }
  }

  function bcLostCapture(e) {
    if (e.target === shelf?.stage && e.pointerId === shelf.drag?.pointer) bcFinishDrag();
  }

  function bcBlockCallout(e) {
    if (shelf?.drag?.touch) e.preventDefault();
  }

  function bcShelfPointer(e) {
    if (_bcActive || bcDragPointer(e)) return;
    if (e.type === 'pointerdown') {
      // Mobile browsers may snap a tap on the ledge to a nearby thin spine.
      // Preserve the real contact point before the synthetic click is adjusted.
      shelf.touchTarget = e.pointerType === 'touch' ? document.elementFromPoint(e.clientX, e.clientY) : null;
      shelf.swept = !e.isPrimary;
      if (e.pointerType !== 'mouse') bcEndPeek();
    } else if (e.pointerType === 'mouse' && !S.bookcaseSession.overview) {
      if (e.type === 'pointermove') bcPeekAt(e.target);
      if (e.type === 'pointerleave' || e.type === 'pointercancel') bcEndPeek();
    }
  }

  function bcActivateSpine(event) {
    if (event.type === 'keydown' && (event.repeat || !['Enter', ' '].includes(event.key))) return;
    if (_bcActive || (event.type === 'click' && event.detail && shelf.swept)) return;
    const target = event.type === 'click' && event.detail && shelf.touchTarget?.isConnected
      ? shelf.touchTarget : event.target;
    shelf.touchTarget = null;
    if (S.bookcaseSession.overview && target.closest('.bc-bay')) {
      event.preventDefault();
      if (Number(target.closest('.bc-bay').dataset.bay) >= shelf.actual) return;
      bcNavigate(Number(target.closest('.bc-bay').dataset.bay));
      return;
    }
    const wrap = target.closest('.bc-spine-wrap');
    if (!wrap) {
      if (event.type === 'click') {
        showBookcaseTools(!bookcaseToolbar.classList.contains('is-shown'));
      }
      return;
    }
    event.preventDefault();
    event.stopPropagation();
    bcPullSpine(wrap);
  }

  function bcPullSpine(wrap) {
    const item = shelf.items.get(wrap.dataset.bookId);
    if (!item) return;
    S.shelfPendingInspect = '';
    closeShelfMezzanine();
    openBookcaseInspect(item.book, wrap);
  }

  function bcClearRows() {
    if (!shelf) return;
    if (shelf.drag) {
      shelf.drag.provisional = null;
      if (S.bookcaseSession) S.bookcaseSession.pendingLayout = false;
    }
    bcFinishDrag();
    bcEndPeek();
    const old = shelf;
    shelf = null;
    clearTimeout(old.trim);
    old.resize?.disconnect();
    cancelAnimationFrame(old.raf);
    bcCancelSamples();
    old.stage.removeEventListener('lostpointercapture', bcLostCapture);
    old.stage.removeEventListener('touchmove', bcBlockPan);
    old.stage.removeEventListener('contextmenu', bcBlockCallout);
    old.stage.removeEventListener('click', bcActivateSpine);
    old.stage.removeEventListener('keydown', bcActivateSpine);
    for (const type of bcPointerEvents) old.stage.removeEventListener(type, bcShelfPointer);
    old.stage.replaceChildren();
  }

  function suspendBookcase() {
    bcClearRows();
    if (_bcActive) bcCleanupOverlay(_bcActive);
  }

  function renderShelfBookcase(list) {
    const current = _bcActive && list.find(b => b.id === _bcActive.book.id);
    if (current) {
      // Repack under the scrim before the return, never as the spine lands.
      const ctx = _bcActive;
      ctx.pendingList = list;
      ctx.book = current;
      bcUpdateCaption(ctx);
      bcLayoutPreview(ctx);
      return false;
    }
    suspendBookcase();
    return bcLayoutRows(list);
  }

  const ROWS = 3;
  const prev = document.getElementById('bcPrev');
  const next = document.getElementById('bcNext');
  const overview = document.getElementById('bcOverview');
  prev.onclick = () => bcNavigate(S.bookcaseSession.bay - 1);
  next.onclick = () => bcNavigate(S.bookcaseSession.bay + 1);
  overview.onclick = () => bcNavigate(S.bookcaseSession.bay, !S.bookcaseSession.overview);
  topbar.onclick = () => showBookcaseTools();

  // One continuous piece of woodwork. Bays share edges even during zoom.
  function bcAddBay() {
    const {stage, bays, rows, items, availW} = shelf;
    const bay = document.createElement('div');
    bay.className = 'bc-bay';
    bay.dataset.bay = bays.length;
    bay.innerHTML = '<div class="bc-rail" title="拖动交换整柜"></div>';
    for (let n = 0; n < ROWS; n++) {
      const index = bays.length * ROWS + n;
      const row = rows[index] ||= {items:[], availW};
      row.el = document.createElement('div');
      row.el.className = 'bc-row';
      row.el.dataset.row = index;
      row.items.forEach(item => {
        item.row = row;
        items.set(item.book.id, item);
      });
      bay.appendChild(row.el);
    }
    bays.push(bay);
    stage.appendChild(bay);
    return bay;
  }

  // The distant shelves use cached pigments and one strip per spine. Never
  // enqueue cover requests or build the 3D lettering just to see the wall.
  function bcMiniRow(row) {
    if (row.el.firstChild) return;
    row.el.classList.add('is-mini');
    row.el.innerHTML = '<div class="bc-row-inner">' + row.items.map(i => {
      const pal = bcGetPalette(i.book);
      return '<i style="left:'+i.left+'px;bottom:'+i.bottom+'px;width:'+i.thicknessPx+
        'px;height:'+i.heightPx+'px;transform:rotate('+i.angle+'deg);background-color:'+pal.bg+';color:'+pal.fg+'">'+bcEscape(bcCleanSpineTitle(i.book.name).slice(0,9))+'</i>';
    }).join('') + '</div>' + BC_LEDGE;
  }

  function bcNavigate(index, wide = false, instant = false) {
    const session = S.bookcaseSession;
    const {stage, bays, rows, width, height} = shelf;
    // Complete the rectangle with empty woodwork. A spare bay becomes real
    // only if a row or cabinet is dropped there.
    const actual = shelf.actual || bays.length;
    const cols = Math.ceil(Math.sqrt(actual));
    const levels = Math.ceil(actual / cols);
    if (wide) {
      shelf.actual = actual;
      while (bays.length < cols * levels) bcAddBay();
    } else if (shelf.actual) {
      while (bays.length > actual) bays.pop().remove();
      rows.length = actual * ROWS;
      shelf.actual = 0;
    }
    const count = bays.length;
    session.bay = bcClamp(index, 0, count - 1);
    session.overview = wide;
    bcEndPeek();
    // Give newly added woodwork a starting position for the zoom.
    if (wide && count > actual && !instant) {
      for (let i = actual; i < count; i++) bays[i].style.transform = 'translateX('+width+'px)';
      void stage.offsetWidth;
    }
    if (instant) stage.classList.add('is-still');
    stage.classList.toggle('is-wide', wide);
    overview.textContent = wide ? '返回' : '全览';
    overview.setAttribute('aria-pressed', String(wide));
    prev.disabled = !session.bay || wide;
    next.disabled = session.bay === count - 1 || wide;
    document.getElementById('bcCount').textContent = wide ? actual + ' 柜' : (session.bay + 1) + ' / ' + count;
    const scale = wide ? Math.min(.88, .96 / cols, .98 / levels) : 1;
    shelf.zoom = scale;
    const left = (width - cols * width * scale) / 2;
    const top = (height - levels * height * scale) / 2;
    for (let i = 0; i < count; i++) {
      const bay = bays[i];
      const active = i === session.bay;
      const x = wide ? left + (i % cols) * width * scale : (i - session.bay) * width;
      const y = wide ? top + Math.floor(i / cols) * height * scale : 0;
      bay.style.transform = 'translate3d('+x+'px,'+y+'px,0) scale('+scale+')';
      bay.inert = !wide && !active;
      if (wide && i < actual) {
        bay.setAttribute('role','button');
        bay.setAttribute('aria-label','进入第 '+(i+1)+' 柜');
        bay.tabIndex = 0;
      } else {
        bay.removeAttribute('role');
        bay.removeAttribute('aria-label');
        bay.removeAttribute('tabindex');
      }
      for (const row of rows.slice(i * ROWS, (i+1) * ROWS)) {
        if (active && !wide) bcMountRow(row);
        else if (wide) bcMiniRow(row);
        row.el.inert = wide;
      }
    }
    // Defer disposal until the outgoing bay has slid out of sight.
    const state = shelf;
    clearTimeout(state.trim);
    state.trim = setTimeout(() => {
      if (state !== shelf || session.overview) return;
      rows.forEach((row,i) => {
        if (Math.floor(i / ROWS) !== session.bay) bcUnmountRow(row);
      });
    }, instant || bcReducedMotion() ? 0 : 410);
    if (instant) {
      void stage.offsetWidth;
      stage.classList.remove('is-still');
    }
    if (!wide) bcPumpSampleQueue();
    if (!shelf.drag && !instant) showBookcaseTools();
  }

  function bcReveal(item) {
    if (!item) return;
    const index = Math.floor(Number(item.row.el.dataset.row) / ROWS);
    if (S.bookcaseSession.bay !== index || S.bookcaseSession.overview) bcNavigate(index, false, true);
  }

  function bcLayoutRows(list) {
    const stage = document.getElementById('shelfBookcase');
    const width = stage.clientWidth;
    const screenH = stage.clientHeight;
    const styles = getComputedStyle(stage);
    const height = screenH - parseFloat(styles.paddingTop) - parseFloat(styles.paddingBottom);
    const narrow = width < 460;
    const rowHeight = (height - 12) / ROWS;
    const availH = narrow ? 174 : 198;
    const scale = Math.min(1, Math.max(0.15,(rowHeight - 40) / availH));
    const availW = Math.floor((width - (narrow ? 38 : 54)) / scale);
    const items = list.map(book => bcBookSize(book, narrow));
    bcLoadPiles();
    const order = bcReadOrder();
    const rows = order ? bcManualRows(order, items, availW, availH) : bcPackRows(items, availW, availH);
    const state = shelf = {stage, width, height, scale, rows, rowHeight, availW, availH, bays:[],
      items:new Map(), covers:new Map(), raf:0, sampleBudget:BC_ENTRY_SAMPLES};
    stage.classList.toggle('is-narrow', narrow);
    stage.style.setProperty('--bc-row-height', rowHeight + 'px');
    stage.style.setProperty('--bc-inner-w', availW + 'px');
    stage.style.setProperty('--bc-scale', scale);
    stage.style.setProperty('--bc-bay-height', height + 'px');
    while (state.bays.length * ROWS < rows.length) bcAddBay();
    const session = S.bookcaseSession;
    bcNavigate(session.bay, session.overview, true);
    stage.addEventListener('lostpointercapture', bcLostCapture);
    stage.addEventListener('touchmove', bcBlockPan, {passive:false});
    stage.addEventListener('contextmenu', bcBlockCallout);
    stage.addEventListener('click', bcActivateSpine);
    stage.addEventListener('keydown', bcActivateSpine);
    for (const type of bcPointerEvents) stage.addEventListener(type, bcShelfPointer, {passive:true});
    if (typeof ResizeObserver === 'function') {
      state.resize = new ResizeObserver(() => {
        if (shelf !== state || !bcVisible() || (stage.clientWidth === width && stage.clientHeight === screenH)) return;
        if (_bcActive) {
          if (!_bcActive.pendingList) _bcActive.pendingList = list;
          return;
        }
        cancelAnimationFrame(state.raf);
        state.raf = requestAnimationFrame(() => { if (shelf === state) renderShelf(); });
      });
      state.resize.observe(stage);
    }
    return true;
  }

  // Only use catalogue metadata or an exact match from an existing search.
  // Progress context may contain spoilers and is never a synopsis.
  function bcUpdateBlurb({book, bookEl}) {
    const frame = bookEl.querySelector('.bc-3d-back-frame');
    if (!frame) return;
    let text = book.intro;
    if (!text && book.source && book.bookUrl && typeof BS !== 'undefined') {
      const key = bsBookKey(book);
      text = BS.detailCache[key]?.intro || BS.results.find(b => bsBookKey(b) === key)?.intro;
    }
    const blurb = frame.querySelector('.bc-3d-blurb');
    blurb.textContent = typeof text === 'string' ? text.replace(/<[^>]*>/g, ' ').replace(/\s+/g, ' ').trim() : '';
  }

  // Fit the existing spine as one face, preserving every glyph and decoration.
  function bcBuildBook3DHtml(b, coverW, coverH, spineW, spineH, depth) {
    const zoom = coverH / spineH;
    const half = depth / 2;
    const soft = bcSoftCover(bcBaseBindingStyle(b));
    const overhangV = soft ? 1.5 : 5;
    const overhangH = soft ? 1.5 : 5;
    const boardDepth = soft ? 1 : 2.5;
    const pageDepth = depth - 2 * boardDepth;
    const pageH = coverH - overhangV * 2;
    const pageW = coverW - overhangH;
    // The far board shows its lining and three exposed edges. The outer artwork
    // stays single-sided so neither the title nor the barcode appears mirrored.
    function boardFaces(side) {
      const z = side * (half - boardDepth / 2);
      const liningZ = side * pageDepth / 2;
      const edge = `transform:translateZ(${z}px)`;
      return `
        <span class="bc-3d-face bc-3d-lining" data-side="1" style="transform:translateZ(${liningZ}px) rotateY(${side > 0 ? 180 : 0}deg)"></span>
        <span class="bc-3d-face bc-3d-edge is-top" data-side="1" style="top:${-boardDepth / 2}px;height:${boardDepth}px;${edge} rotateX(90deg)"></span>
        <span class="bc-3d-face bc-3d-edge is-bottom" data-side="1" style="bottom:${-boardDepth / 2}px;height:${boardDepth}px;${edge} rotateX(-90deg)"></span>
        <span class="bc-3d-face bc-3d-edge is-fore" data-side="1" style="right:${-boardDepth / 2}px;width:${boardDepth}px;${edge} rotateY(90deg)"></span>`;
    }
    const cleanTitle = bcCleanSpineTitle(b.name);
    const image = b.hasCover && b.coverFile
      ? `<img class="bc-3d-cover-img" src="/api/shelf/cover?file=${encodeURIComponent(b.coverFile)}" alt="" draggable="false">`
      : '';
    const frontInner = `<div class="bc-3d-typo">
          <div class="bc-3d-typo-rule"></div>
          <div class="bc-3d-typo-title">${bcEscape(cleanTitle)}</div>
          <div class="bc-3d-typo-bar"></div>
          <div class="bc-3d-typo-author">${bcEscape(b.author || '')}</div>
        </div>
        ${image}
        <span class="bc-3d-grain"></span>
        <span class="bc-3d-groove is-left"></span>
        <span class="bc-3d-sheen" data-face="front"></span>
        <span class="bc-3d-shade" data-face="front"></span>`;

    return `
      <div class="bc-cover-hinge" style="transform-origin:0 50% ${pageDepth/2}px">
        ${boardFaces(1)}
        <div class="bc-3d-face bc-3d-front" data-side="1" style="width:${coverW}px;height:${coverH}px;transform:translateZ(${half}px)">
          ${frontInner}
        </div>
      </div>

      <div class="bc-3d-face bc-3d-back" data-side="1" style="width:${coverW}px;height:${coverH}px;transform:rotateY(180deg) translateZ(${half}px)">
        <span class="bc-3d-grain"></span>
        <span class="bc-3d-groove is-right"></span>
        <div class="bc-3d-back-frame">
          <div class="bc-3d-blurb"></div>
          <div class="bc-3d-back-barcode" aria-hidden="true"></div>
        </div>
        <span class="bc-3d-sheen" data-face="back"></span>
        <span class="bc-3d-shade" data-face="back"></span>
      </div>

      ${boardFaces(-1)}
      <span class="bc-3d-face bc-3d-lining bc-3d-spine-lining" data-side="1" style="width:${pageDepth}px;height:${coverH}px;left:${(coverW - pageDepth) / 2}px;top:0;transform:rotateY(90deg) translateZ(${boardDepth - coverW / 2}px)"></span>
      <span class="bc-3d-face bc-3d-edge is-spine-top" data-side="1" style="left:0;top:${-pageDepth / 2}px;width:${boardDepth}px;height:${pageDepth}px;transform:rotateX(90deg)"></span>
      <span class="bc-3d-face bc-3d-edge is-spine-bottom" data-side="1" style="left:0;bottom:${-pageDepth / 2}px;width:${boardDepth}px;height:${pageDepth}px;transform:rotateX(-90deg)"></span>
      <div class="bc-3d-face bc-3d-spine" style="width:${spineW}px;height:${spineH}px;left:${(coverW - spineW) / 2}px;top:${(coverH - spineH) / 2}px;transform:rotateY(-90deg) translateZ(${coverW / 2}px) scale(${depth / spineW}, ${zoom})">
        <span class="bc-3d-sheen" data-face="spine"></span>
        <span class="bc-3d-shade" data-face="spine"></span>
      </div>

      <div class="bc-3d-face bc-3d-pages" data-side="1" style="width:${pageDepth}px;height:${pageH}px;top:${overhangV}px;left:${(coverW - pageDepth) / 2}px;transform:rotateY(90deg) translateZ(${(coverW / 2) - overhangH}px)">
        <span class="bc-3d-pages-inner-shadow"></span>
        <span class="bc-3d-shade" data-face="pages"></span>
      </div>

      <div class="bc-3d-face bc-3d-top" data-side="1" style="width:${pageW - boardDepth}px;height:${pageDepth}px;left:${boardDepth}px;top:${overhangV - pageDepth / 2}px;transform:rotateX(90deg)">
        <span class="bc-3d-headband is-top"></span>
      </div>

      <div class="bc-3d-face bc-3d-bottom" data-side="1" style="width:${pageW - boardDepth}px;height:${pageDepth}px;left:${boardDepth}px;top:${coverH - overhangV - pageDepth / 2}px;transform:rotateX(-90deg)">
        <span class="bc-3d-headband is-bottom"></span>
      </div>
    `;
  }

  function bcBindSpine(ctx, wrap, unit) {
    const { bookEl, book, coverW, coverH } = ctx;
    const w = unit.offsetWidth;
    const h = unit.offsetHeight;
    // Most refreshes only move the slot. Keep the cover and its lighting intact.
    const binding = bcBaseBindingStyle(book);
    const file = book.hasCover && book.coverFile;
    const depth = coverH * shelf.items.get(book.id).depthMm / BOOK_HEIGHT_MM;
    ctx.shelfDepthScale = (w * coverH / h) / depth;
    if (ctx.depth !== depth || !ctx.spineUnitEl || ctx.spineUnitEl.offsetWidth !== w || ctx.spineUnitEl.offsetHeight !== h ||
        bookEl.dataset.binding !== binding || ctx.coverFile !== file) {
      ctx.inkScale = null;
      ctx.depth = depth;
      ctx.coverFile = file;
      bookEl.dataset.binding = binding;
      bookEl.innerHTML = bcBuildBook3DHtml(book, coverW, coverH, w, h, depth);
      const cover = bookEl.querySelector('.bc-3d-cover-img');
      if (cover) {
        const reveal = () => {
          if (!cover.isConnected) return;
          cover.style.visibility = 'visible';
          // On a slow shelf the preview can load before its turn in the queue.
          try { bcSampleCover(cover, file); } catch {}
        };
        cover.addEventListener('load', reveal, {once: true});
        if (cover.complete && cover.naturalWidth) reveal();
      }
      ctx.spineFace = bookEl.querySelector('.bc-3d-spine');
      ctx.sideFaces = bookEl.querySelectorAll('.bc-3d-face[data-side]');
      ctx.shades = {};
      ctx.sheens = {};
      for (const el of bookEl.querySelectorAll('.bc-3d-shade')) ctx.shades[el.dataset.face] = el;
      for (const el of bookEl.querySelectorAll('.bc-3d-sheen')) ctx.sheens[el.dataset.face] = el;
    }
    // Move the original binding. Its contact shadow stays on the shelf.
    ctx.spineUnitEl?.remove();
    wrap.classList.add('is-pulled');
    ctx.spineFace.prepend(unit);
    bcSetPalette(bookEl, bcGetPalette(book));
    ctx.spineWrapEl = wrap;
    ctx.sideOpacity = null;
    ctx.spineUnitEl = unit;
    ctx.rotZ0 = Number(wrap.dataset.angle);
    bcUpdateBlurb(ctx);
    ctx.neighbours = [];
    if (!bcReducedMotion()) {
      if (ctx.rotZ0 === -90) {
        const item = shelf.items.get(book.id);
        for (const above of item.pile.slice(0, item.pile.indexOf(item))) {
          ctx.neighbours.push({el: above.wrap, drop: w});
        }
      } else {
        for (const [el, dir] of [[wrap.previousElementSibling, 1], [wrap.nextElementSibling, -1]]) {
          if (!el || el.classList.contains('is-flat')) continue;
          const angle = Number(el.dataset.angle);
          const tip = dir * (angle * dir > 0 ? 5 : 2.6);
          // Compensate for the centre pivot to keep the lower edge seated.
          const shift = shelf.items.get(el.dataset.bookId).heightPx * Math.sin(tip * Math.PI / 180) / 2;
          ctx.neighbours.push({el, angle, tip, shift});
        }
      }
    }
    ctx.vacancy = null;
  }

  // Move only the books losing support, using the existing pull/return clock.
  function bcSetVacancy(ctx, amount) {
    if (ctx.vacancy === amount) return;
    ctx.vacancy = amount;
    if (amount) ctx.spineWrapEl.style.setProperty('--bc-contact', (1 - amount).toFixed(3));
    else ctx.spineWrapEl.style.removeProperty('--bc-contact');
    for (const {el, angle, tip, shift, drop} of ctx.neighbours) {
      if (!amount) el.style.removeProperty('transform');
      else if (drop) el.style.transform = `translateY(${amount * drop}px) rotate(-90deg)`;
      else el.style.transform = `translateX(${shift * amount}px) rotate(${angle + tip * amount}deg)`;
    }
  }

  // Commit the drop to the row geometry before aiming the return animation.
  // The wrapper stays empty and transparent, with the book's original dimensions.
  function bcReturnOnTop(ctx) {
    if (ctx.rotZ0 !== -90 || !shelf) return false;
    const item = shelf.items.get(ctx.book.id);
    const row = item?.row;
    if (!item?.pile) return false;
    const first = row.items.indexOf(item.pile[0]);
    const index = row.items.indexOf(item);
    if (index <= first) return false;
    const above = row.items.slice(first, index);
    for (const other of above) {
      other.bottom -= item.thicknessPx;
      other.wrap.style.bottom = other.bottom + 'px';
      other.wrap.style.removeProperty('transform');
      item.bottom += other.thicknessPx;
    }
    item.wrap.style.bottom = item.bottom + 'px';
    above[0].wrap.before(item.wrap);
    row.items.splice(index, 1);
    row.items.splice(first, 0, item);
    item.pile.splice(index - first, 1);
    item.pile.unshift(item);
    if (S.bookcaseSession.order) bcSaveOrder(bcSnapshot());
    else bcRememberPile(row);
    ctx.neighbours = [];
    return true;
  }

  function bcPrepareReturn(ctx) {
    const list = ctx.pendingList;
    ctx.pendingList = null;
    bcClearRows();
    bcLayoutRows(list);
    const target = bookcaseSpineById(ctx.book.id);
    if (!target) return;
    bcBindSpine(ctx, target, target.querySelector('.bc-spine-unit'));
    bcReveal(shelf.items.get(ctx.book.id));
  }

  /* === Unified Pose Application + Real-Time Lighting + Seamless Handoff === */
  function bcApplyPoseAndLighting(ctx, tx, ty, tz, scale, rotZ, spineOffsetZ, pitch, yaw, scrimAlpha, capAlpha, shadowAlpha, sideOpacity) {
    bcSetVacancy(ctx, sideOpacity);
    ctx.curTx = tx;
    ctx.curTy = ty;
    ctx.curTz = tz;
    ctx.curScale = scale;
    ctx.curRotZ = rotZ;
    ctx.curSpineOffsetZ = spineOffsetZ;
    ctx.displayPitch = pitch;
    ctx.displayYaw = yaw;

    // Restore the exact slot width as the spine seats. Scale all faces
    // together along the local depth axis so no gaps open at the boards.
    const depthScale = bcLerp(1, ctx.shelfDepthScale, -2 * spineOffsetZ / ctx.coverW);
    // Shorten the printed column with the narrowing spine so thin editions
    // retain the shape of the glyphs. No per-frame style changes while turning.
    const inkScale = bcClamp(depthScale / ctx.shelfDepthScale, 0.55, 1).toFixed(3);
    if (ctx.inkScale !== inkScale) {
      ctx.inkScale = inkScale;
      ctx.spineFace.style.setProperty('--bc-ink-scale', inkScale);
    }
    ctx.bookEl.style.transform =
      `translate3d(${tx.toFixed(3)}px, ${ty.toFixed(3)}px, ${tz.toFixed(1)}px) ` +
      `scale(${scale.toFixed(6)}) ` +
      `rotateZ(${rotZ.toFixed(2)}deg) ` +
      `translateZ(${spineOffsetZ.toFixed(1)}px) ` +
      `rotateX(${pitch.toFixed(2)}deg) ` +
      `rotateY(${yaw.toFixed(2)}deg) scaleZ(${depthScale.toFixed(6)})`;

    // Occlude non-spine 3D faces smoothly inside the shelf gap so they never snap off
    const sOp = sideOpacity.toFixed(3);
    if (sOp !== ctx.sideOpacity) {
      ctx.sideOpacity = sOp;
      for (const face of ctx.sideFaces) face.style.opacity = sOp;
    }

    // Dissolve 3D directional shade & sheen into static shelf lighting as book enters slot
    const lightFactor = bcSmoothstep(0.06, 0.45, ctx.expandProgress);
    ctx.spineUnitEl.style.setProperty('--bc-wash', (1 - lightFactor).toFixed(3));
    bcTurntableMatrix3(yaw, pitch, ctx.rotMat);
    const frontL = bcFaceShade(ctx.rotMat, 0, 0, 1);
    const backL = bcFaceShade(ctx.rotMat, 0, 0, -1);
    const spineL = bcFaceShade(ctx.rotMat, -1, 0, 0);
    const pagesL = bcFaceShade(ctx.rotMat, 1, 0, 0);

    if (ctx.shades.front) ctx.shades.front.style.opacity = (frontL.darkOverlay * lightFactor).toFixed(3);
    if (ctx.shades.back) ctx.shades.back.style.opacity = (backL.darkOverlay * lightFactor).toFixed(3);
    if (ctx.shades.spine) ctx.shades.spine.style.opacity = (spineL.darkOverlay * lightFactor).toFixed(3);
    if (ctx.shades.pages) ctx.shades.pages.style.opacity = (pagesL.darkOverlay * 0.72 * lightFactor).toFixed(3);

    if (ctx.sheens.front) {
      ctx.sheens.front.style.opacity = lightFactor.toFixed(3);
      ctx.sheens.front.style.backgroundPosition = `${frontL.sheenX.toFixed(1)}% 0%`;
    }
    if (ctx.sheens.back) {
      ctx.sheens.back.style.opacity = lightFactor.toFixed(3);
      ctx.sheens.back.style.backgroundPosition = `${backL.sheenX.toFixed(1)}% 0%`;
    }
    if (ctx.sheens.spine) {
      ctx.sheens.spine.style.opacity = lightFactor.toFixed(3);
      ctx.sheens.spine.style.backgroundPosition = `${spineL.sheenX.toFixed(1)}% 0%`;
    }

    ctx.scrim.style.opacity = ctx.closeButton.style.opacity = scrimAlpha.toFixed(3);

    const cosY = Math.abs(Math.cos(yaw * Math.PI / 180));
    const shadowScaleX = (0.48 + 0.52 * cosY) * (0.55 + 0.45 * shadowAlpha);
    ctx.shadowEl.style.opacity = (shadowAlpha * 0.92).toFixed(3);
    ctx.shadowEl.style.transform = `scaleX(${shadowScaleX.toFixed(3)}) scaleY(${(0.5 + 0.5 * shadowAlpha).toFixed(3)})`;

    ctx.caption.style.opacity = capAlpha.toFixed(3);
    ctx.caption.style.transform = `translateY(${((1 - capAlpha) * 10).toFixed(1)}px)`;
  }

  /* === Stage 1-2-3 Realistic Pull-Out (top tilts forward first → pull out → turn cover) === */
  function bcEvaluateEnter(ctx, u) {
    ctx.enterPhase = u;
    const t = EASE_ENTER_GENTLE(u);
    const tiltEnv = Math.sin(bcSmoothstep(0.0, 0.78, u) * Math.PI);
    const tiltForward = -12 * tiltEnv;

    const posT = bcSmoothstep(0.12, 0.94, u);
    const yawT = bcSmoothstep(0.22, 0.98, u);
    const spineT = bcSmoothstep(0.14, 0.84, u);

    const pullZ = 82 * Math.sin(bcSmoothstep(0.0, 0.88, u) * Math.PI);
    const bottomAnchorCompY = Math.abs(tiltForward) * 0.55 * (1 - posT);

    const tx = ctx.dx * (1 - posT);
    const ty = ctx.dy * (1 - posT) + bottomAnchorCompY - Math.sin(posT * Math.PI) * 8;
    const tz = pullZ;
    // Continue from the hovered size. A quick dismissal lands at normal size.
    const peek = ctx.rewindFrom == null ? ctx.peekScale :
      bcLerp(1, ctx.peekScale, u / Math.max(ctx.rewindFrom, 1e-6));
    const scale = bcLerp(ctx.scale0 * peek, 1, posT);
    const rotZ = ctx.rotZ0 * (1 - posT);
    const spineOffsetZ = (-ctx.coverW / 2) * (1 - spineT);
    const yaw = bcLerp(90, 0, yawT);
    const pitch = tiltForward;

    const scrimAlpha = bcSmoothstep(0.0, 0.58, u);
    const capAlpha = bcSmoothstep(0.55, 0.96, u);
    const shadowAlpha = bcSmoothstep(0.16, 0.92, u);
    const sideOpacity = bcSmoothstep(0.04, 0.22, u);

    ctx.expandProgress = t;
    bcApplyPoseAndLighting(ctx, tx, ty, tz, scale, rotZ, spineOffsetZ, pitch, yaw, scrimAlpha, capAlpha, shadowAlpha, sideOpacity);
  }

  /* Return to the landing position on the shelf. */
  function bcEvaluateExit(ctx, u) {
    const yawT = bcSmoothstep(0.0, 0.72, u);
    const posT = bcSmoothstep(0.0, 0.79, u);
    const spineT = bcSmoothstep(0.14, 0.81, u);
    const pushT = bcSmoothstep(0.57, 0.96, u);

    const hoverZ = bcLerp(ctx.exitStartTz, 36, posT);
    const tz = hoverZ * (1 - pushT);

    const tipEnv = Math.sin(bcSmoothstep(0.39, 0.92, u) * Math.PI);
    const tipAngle = -8 * tipEnv * (1 - pushT);
    const basePitch = bcLerp(ctx.exitStartPitch, 0, bcSmoothstep(0.0, 0.67, u));
    const pitch = basePitch + tipAngle;

    const tx = bcLerp(ctx.exitStartTx, ctx.dx, posT);
    const ty = bcLerp(ctx.exitStartTy, ctx.dy, posT) + Math.abs(tipAngle) * 0.32 * (1 - pushT);
    const scale = bcLerp(ctx.exitStartScale, ctx.scale0, posT);
    const rotZ = bcLerp(ctx.exitStartRotZ, ctx.rotZ0, bcSmoothstep(0.22, 0.90, u));
    const spineOffsetZ = bcLerp(ctx.exitStartSpineOffsetZ, -ctx.coverW / 2, spineT);
    const yaw = bcLerp(ctx.exitStartYaw, ctx.exitTargetYaw, yawT);

    const scrimAlpha = ctx.exitStartScrim * (1 - bcSmoothstep(0.06, 0.90, u));
    const capAlpha = ctx.exitStartCap * (1 - bcSmoothstep(0.0, 0.32, u));
    const shadowAlpha = ctx.exitStartShadow * (1 - bcSmoothstep(0.04, 0.78, u));
    const sideOpacity = 1 - bcSmoothstep(0.74, 0.92, u);

    ctx.expandProgress = ctx.exitStartProgress * (1 - u);
    bcApplyPoseAndLighting(ctx, tx, ty, tz, scale, rotZ, spineOffsetZ, pitch, yaw, scrimAlpha, capAlpha, shadowAlpha, sideOpacity);
  }

  function bcHoldTurn(ctx) {
    ctx.mode = 'idle';
    ctx.targetYaw = ctx.displayYaw;
    ctx.targetPitch = ctx.displayPitch;
  }

  function bcStartLoop(ctx) {
    if (ctx.rafId) return;
    ctx.lastTs = performance.now();
    const step = ts => {
      if (_bcActive !== ctx) { ctx.rafId = 0; return; }
      const dt = bcClamp((ts - ctx.lastTs) / 1000, 0.001, 0.05);
      ctx.lastTs = ts;

      let keepRunning = false;

      if (ctx.mode === 'enter') {
        const u = bcClamp((ts - ctx.animStartTs) / ENTER_DURATION_MS, 0, 1);
        bcEvaluateEnter(ctx, u);
        if (ctx.closeAfterDrop && ctx.vacancy === 1) {
          closeBookcaseInspect(false);
          keepRunning = true;
        } else if (u >= 1) {
          keepRunning = !ctx.touched;
          ctx.mode = keepRunning ? 'turn' : 'idle';
          ctx.turnTime = -TURN_PAUSE_MS;
          if (ctx.openAfterEnter) {
            ctx.openAfterEnter = false;
            bcOpenFolio(ctx);
            keepRunning = true;
          }
        } else {
          keepRunning = true;
        }
      } else if (ctx.mode === 'folio') {
        keepRunning = bcStepFolio(ctx,ts);
      } else if (ctx.mode === 'turn') {
        // Integrate only visible frames. Never catch up after a background pause.
        if (bcReducedMotion()) bcHoldTurn(ctx);
        else if (!document.hidden) {
          ctx.turnTime += dt * 1000;
          if (ctx.turnTime > 0) {
            const speed = TURN_DEG_PER_SEC * bcSmoothstep(0, 750, ctx.turnTime);
            const yaw = (ctx.displayYaw - speed * dt) % 360;
            const pitch = bcLerp(ctx.displayPitch, -4, 1 - Math.exp(-dt * 1.5));
            bcApplyPoseAndLighting(ctx, 0, 0, 0, 1, 0, 0, pitch, yaw, 1, 1, 1, 1);
          }
          keepRunning = true;
        }
      } else if (ctx.mode === 'exit') {
        // A quick dismissal retraces the partial pull, without flashing the other faces.
        const elapsed = Math.max(0, ts - ctx.animStartTs);
        const reverse = ctx.rewindFrom != null;
        const duration = reverse ? ctx.rewindFrom * ENTER_DURATION_MS : EXIT_DURATION_MS;
        if (reverse) bcEvaluateEnter(ctx, Math.max(0, ctx.rewindFrom - elapsed / ENTER_DURATION_MS));
        else bcEvaluateExit(ctx, Math.min(1, elapsed / EXIT_DURATION_MS));
        if (elapsed >= duration) {
          ctx.rafId = 0;
          bcCleanupOverlay(ctx);
          return;
        }
        keepRunning = true;
      } else {
        if (ctx.flinging) {
          ctx.targetYaw += ctx.velDegX * dt;
          const nextPitch = ctx.targetPitch + ctx.velDegY * dt;
          if (nextPitch > MAX_PITCH_DEG || nextPitch < -MAX_PITCH_DEG) {
            ctx.targetPitch = bcClampPitch(nextPitch);
            ctx.velDegY = 0;
          } else {
            ctx.targetPitch = nextPitch;
          }
          const decay = Math.exp(-FLING_DECAY * dt);
          ctx.velDegX *= decay;
          ctx.velDegY *= decay;
          if (Math.hypot(ctx.velDegX, ctx.velDegY) < 4) {
            ctx.flinging = false;
            ctx.velDegX = 0;
            ctx.velDegY = 0;
          }
        }
        const followAlpha = bcReducedMotion() ? 1 : 1 - Math.exp(-FOLLOW_STIFFNESS * dt);
        const yaw = ctx.displayYaw + (ctx.targetYaw - ctx.displayYaw) * followAlpha;
        const pitch = ctx.displayPitch + (ctx.targetPitch - ctx.displayPitch) * followAlpha;
        const tx = ctx.curTx * (1 - followAlpha);
        const ty = ctx.curTy * (1 - followAlpha);
        const tz = ctx.curTz * (1 - followAlpha);
        const scale = ctx.curScale + (1 - ctx.curScale) * followAlpha;
        const rotZ = ctx.curRotZ * (1 - followAlpha);
        const spineOffsetZ = ctx.curSpineOffsetZ * (1 - followAlpha);
        bcApplyPoseAndLighting(ctx, tx, ty, tz, scale, rotZ, spineOffsetZ, pitch, yaw, 1, 1, 1, 1);

        if (ctx.flinging || Math.abs(ctx.targetYaw - yaw) > 0.08 || Math.abs(ctx.targetPitch - pitch) > 0.08 || Math.abs(1 - scale) > 0.002) {
          keepRunning = true;
        } else {
          bcApplyPoseAndLighting(ctx, 0, 0, 0, 1, 0, 0, ctx.targetPitch, ctx.targetYaw, 1, 1, 1, 1);
        }
      }

      if (keepRunning) {
        ctx.rafId = requestAnimationFrame(step);
      } else {
        ctx.rafId = 0;
      }
    };
    ctx.rafId = requestAnimationFrame(step);
  }

  function bcCleanupOverlay(ctx) {
    bcSetVacancy(ctx, 0);
    if (ctx.rafId) {
      cancelAnimationFrame(ctx.rafId);
      ctx.rafId = 0;
    }
    // Reattach before closing the dialog. No frame has two sets of spine text.
    ctx.spineUnitEl.style.removeProperty('--bc-wash');
    ctx.spineWrapEl.appendChild(ctx.spineUnitEl);
    ctx.spineWrapEl.classList.remove('is-pulled');
    if (ctx.overlay.open) ctx.overlay.close?.();
    ctx.overlay.remove();
    if (_bcActive !== ctx) return;
    _bcActive = null;
    bcSetScrollLocked(false);
    if (!shelf) return;
    if (ctx.pendingList) renderShelf();
    const target = bookcaseSpineById(ctx.book.id);
    if (!target) return;
    if (ctx.pendingList) bcReveal(shelf.items.get(ctx.book.id));
    target.focus({ preventScroll: true });
  }

  function bcRefreshAnchorMetrics(ctx) {
    if (!ctx.spineWrapEl.isConnected) return false;
    const rect = ctx.spineWrapEl.getBoundingClientRect();
    const stage = ctx.stage.getBoundingClientRect();
    const scale = stage.height / ctx.coverH;
    if (!scale || rect.height <= 0) return false;
    ctx.dx = (rect.left + rect.width / 2 - stage.left - stage.width / 2) / scale;
    ctx.dy = (rect.top + rect.height / 2 - stage.top - stage.height / 2) / scale;
    ctx.scale0 = ctx.spineWrapEl.offsetHeight * shelf.scale / stage.height;
    return true;
  }

  function bcLayoutPreview(ctx) {
    const width = ctx.overlay.clientWidth;
    const height = ctx.overlay.clientHeight;
    const side = width > 480 && width > height * 1.18;
    ctx.overlay.classList.toggle('is-wide', side);
    const h = height - (side ? 60 : ctx.caption.offsetHeight + 120);
    const scale = Math.min(1, Math.max(36, h) / ctx.coverH, width * (side ? 0.38 : 0.68) / ctx.coverW);
    ctx.stage.style.transform = `scale(${scale})`;
    ctx.holder.style.width = `${ctx.coverW * scale}px`;
    ctx.holder.style.height = `${ctx.coverH * scale}px`;
    bcRefreshAnchorMetrics(ctx);
    if (ctx.fold) {
      bcMeasureSpread(ctx);
      bcDrawFolio(ctx);
    }
  }

  function bcReadingSlip(ctx) {
    const {book, folio} = ctx;
    const stats = S.readingStats;
    const stat = [stats?.books, stats?.topBooksTotal, stats?.topBooksRecent]
      .map(list => list?.find(b => b.id === book.id)).find(Boolean);
    const validDay = day => typeof day === 'string' && /^\d{8}$/.test(day) &&
      fmtYmdDate(parseYmdLocal(day)) === day;
    const days = (stat?.daily || []).filter(d => d?.sec > 0 && validDay(d.date));
    const dates = [...new Set(days.map(d => d.date))].sort();
    const count = stat?.activeDays || dates.length;
    const total = stat?.totalSec || 0;
    // Snapshots may only have the last 45 days. Imported reading time may
    // have no dates at all. Neither establishes when this book was started.
    const complete = count === dates.length && days.reduce((sum,d) => sum + d.sec, 0) === total;
    const first = complete ? dates[0] : '';
    const last = validDay(stat?.lastDate) ? stat.lastDate : dates[dates.length-1];
    const opened = Number(book.lastOpened);
    const openedDay = opened > 1e9 ? fmtYmdDate(new Date(opened > 1e12 ? opened : opened * 1000)) : '';
    const date = d => d ? d.slice(0,4) + '.' + d.slice(4,6) + '.' + d.slice(6) : '';
    const entries = [
      ['开始阅读', date(first)],
      last ? ['最近阅读', date(last)] : ['上次翻阅', validDay(openedDay) ? date(openedDay) : ''],
      ['累计时长', total > 0 ? fmtReadingTime(total) : ''],
      ['已读天数', count > 0 ? count + ' 天' : ''],
    ];
    const history = folio.querySelector('.bc-history');
    history.replaceChildren();
    for (const [label, value] of entries) {
      if (!value) continue;
      const line = document.createElement('span');
      const title = document.createElement('span');
      title.textContent = label;
      line.append(title, value);
      history.appendChild(line);
    }
    const started = book.progressPct > 0 || book.chapterIndex > 0 || book.context?.trim() || total > 0 || count > 0;
    const position = book.chapterIndex > 0 && book.chapterTotal > 0
      ? book.chapterIndex+' / '+book.chapterTotal+(book.pageMode?' 页':' 章') : '';
    folio.querySelector('.bc-stamp').textContent = book.finished ? '读完' : started ? '在读' : '未读';
    folio.querySelector('.bc-read-position').textContent = [book.finished ? '100%' :
      book.progressPct > 0 ? book.progressPct+'%' : '', position].filter(Boolean).join('　');
    folio.querySelector('.bc-read-chapter').textContent = book.chapterTitle || '';
  }

  function bcFillFolio(ctx) {
    const {book:b, folio} = ctx;
    folio.querySelector('h3').textContent = b.name;
    folio.querySelector('.bc-byline').textContent = b.author || '';
    folio.querySelector('.bc-intro').textContent = ctx.bookEl.querySelector('.bc-3d-blurb')?.textContent || '';
    const meta = [];
    if (b.wordCount > 0) meta.push(Number(b.wordCount).toLocaleString('zh-CN')+' 字');
    if (b.chapterTotal > 0) meta.push(b.chapterTotal + (b.pageMode ? ' 页' : ' 章'));
    folio.querySelector('.bc-imprint').textContent = meta.join('　·　');
    bcReadingSlip(ctx);
  }

  // Fit the spread on wide screens. In portrait keep the title page large
  // and let the open board extend beyond the left edge of the viewport.
  function bcMeasureSpread(ctx) {
    const {holder, overlay, fold} = ctx;
    holder.style.transform = '';
    const rect = holder.getBoundingClientRect();
    const w = overlay.clientWidth, h = overlay.clientHeight;
    const spread = w >= 590;
    const width = Math.min(374, Math.max(90, h - 70) / COVER_HEIGHT_RATIO, spread ? (w - 44) / 2 : w * .82);
    const center = spread ? (w + width) / 2 : w * .95 - width / 2;
    fold.scale = width / rect.width;
    fold.x = center - rect.left - rect.width / 2;
    fold.y = (h - rect.height) / 2 - rect.top;
  }

  // The guard leaf trails the front board. Adjacent ribbons share both
  // edge coordinates, so the sheet bends without stretching its outer edge.
  function bcBendGuard(fold, angle) {
    // Keep the same sheet throughout. Once the bend has faded out, the
    // first strip covers the whole page with exactly the same grain.
    fold.guard.hidden = angle === 0;
    if (angle === 0) return;
    const flat = angle === Math.PI;
    fold.guard.classList.toggle('is-flat', flat);
    const bend = Math.sin(angle);
    let x = 0, z = fold.z;
    const step = fold.pageWidth / fold.strips.length;
    for (const [i, strip] of fold.strips.entries()) {
      if (flat && i) break;
      const t = (i+.5) / fold.strips.length;
      const a = angle - bend * (.06 + .68*t*t);
      strip.style.transform = 'translate3d('+x+'px,0,'+z+'px) rotateY('+(-a)+'rad)';
      strip.style.setProperty('--bend-shade', (.21*bend*t).toFixed(3));
      x += Math.cos(a)*step;
      z += Math.sin(a)*step;
    }
  }

  function bcDrawFolio(ctx) {
    const f = ctx.fold;
    const move = bcSmoothstep(0, 1, f.u);
    const open = bcSmoothstep(.04, .97, f.u);
    const angle = Math.PI * open;
    const level = f.align ? 1 - bcSmoothstep(0, f.align, f.time) : 0;
    // Scale inside the 3D scene so the browser rasterizes the text at its
    // reading size, instead of enlarging a bitmap of the preview.
    const scale = bcLerp(1,f.scale,move);
    const caption = f.toShelf ? f.exitCaption * (1-bcSmoothstep(0, 130, f.elapsed))
      : 1-bcSmoothstep(0, .34, f.u);
    bcApplyPoseAndLighting(ctx, 0, 0, -f.z * move, scale, 0, 0, f.pitch*level, f.yaw*level,
      1, caption, 1, 1);
    ctx.holder.style.transform = 'translate('+f.x*move+'px,'+f.y*move+'px)';
    ctx.shadowEl.style.opacity = .92 * (1 - move);
    f.board.style.transform = 'rotateY('+(-angle)+'rad)';
    ctx.folio.style.setProperty('--bc-page-shade', (.72 * (1-bcSmoothstep(.12,.62,open))).toFixed(3));
    if (angle > 0) {
      const shade = Number(ctx.shades.front.style.opacity);
      ctx.shades.front.style.opacity = (shade + .36 * Math.sin(angle)).toFixed(3);
    }
    bcBendGuard(f,angle);
  }

  const FOLD_MS = 820;
  function bcStepFolio(ctx, ts) {
    const f = ctx.fold;
    const end = f.align + FOLD_MS;
    // Closing always ends face-on. If interrupted during alignment, finish
    // that motion without opening the board or replaying the old rotation.
    const elapsed = f.elapsed = Math.max(0, ts-f.start);
    if (bcReducedMotion()) f.time = f.closing ? f.align : end;
    else if (!f.closing) f.time = Math.min(end,elapsed);
    else if (f.startTime < f.align) f.time = Math.min(f.align, f.startTime + elapsed);
    else f.time = Math.max(f.align, f.startTime - elapsed * (f.toShelf ? 1.6 : 1));
    f.u = bcClamp((f.time - f.align) / FOLD_MS, 0, 1);
    bcDrawFolio(ctx);
    if (f.closing && f.time === f.align) {
      f.board.style.transform = '';
      ctx.holder.style.transform = '';
      f.guard.remove();
      ctx.folio.remove();
      ctx.folio = ctx.fold = null;
      ctx.overlay.classList.remove('is-reading');
      ctx.caption.inert = false;
      bcHoldTurn(ctx);
      if (f.toShelf) {
        // Hand the same book to the return animation in this frame. Keep
        // the caption hidden and let the normal pile/resize logic run.
        closeBookcaseInspect(false);
        return ctx.mode === 'exit';
      }
      ctx.caption.querySelector('.bc-details').focus({preventScroll:true});
      return false;
    }
    if (f.time === end && !f.closing) {
      ctx.folio.inert = false;
      ctx.folio.classList.add('is-open');
      ctx.folio.querySelector('.bc-leaf').focus({preventScroll:true});
      return false;
    }
    return true;
  }

  function bcOpenFolio(ctx) {
    if (ctx.mode === 'exit' || ctx.folio || ctx.closeAfterDrop) return;
    if (ctx.mode === 'enter') {
      ctx.openAfterEnter = true;
      return;
    }
    const board = ctx.bookEl.querySelector('.bc-cover-hinge');
    const pages = ctx.bookEl.querySelector('.bc-3d-pages');
    const z = parseFloat(pages.style.width) / 2;
    const pageWidth = ctx.coverW - parseFloat(pages.style.top);
    const folio = ctx.folio = document.createElement('section');
    folio.className = 'bc-folio';
    folio.inert = true;
    folio.setAttribute('aria-label','扉页');
    const scale = pageWidth / 340;
    folio.style.top = pages.style.top;
    folio.style.height = parseFloat(pages.style.height) / scale + 'px';
    folio.style.transform = 'translateZ('+(z-.35)+'px) scale('+scale+')';
    folio.innerHTML = '<div class="bc-leaf" tabindex="0"><span class="bc-seal">私人藏书</span>'+
      '<h3></h3><div class="bc-byline"></div><div class="bc-imprint"></div><div class="bc-intro"></div></div>'+
      '<button class="bc-slip" aria-expanded="false" type="button"><strong>阅读笺</strong>'+
      '<span class="bc-stamp"></span><span class="bc-read-position"></span>'+
      '<span class="bc-read-chapter"></span><span class="bc-history"></span></button><div class="bc-pocket"></div>';
    bcFillFolio(ctx);
    const guard = document.createElement('div');
    guard.className = 'bc-guard';
    guard.setAttribute('aria-hidden','true');
    guard.style.top = pages.style.top;
    guard.style.height = pages.style.height;
    guard.style.width = pageWidth+'px';
    guard.style.setProperty('--sheet-width', pageWidth+'px');
    const stripCount = 12;
    const strips = Array.from({length:stripCount}, (_,i) => {
      const strip = document.createElement('i');
      const offset = i*pageWidth/stripCount;
      strip.style.setProperty('--strip-width', Math.min(pageWidth-offset, pageWidth/stripCount+.72)+'px');
      strip.style.backgroundPosition = -offset+'px 0';
      guard.appendChild(strip);
      return strip;
    });
    const yaw = bcNormalizeAngleDeg(ctx.displayYaw);
    const pitch = ctx.displayPitch;
    const align = Math.min(540, Math.hypot(yaw,pitch)*5);
    ctx.fold = {board, guard, strips, z, pageWidth, yaw, pitch, align,
      time:0, start:performance.now(), startTime:0, u:0};
    ctx.mode = 'folio';
    ctx.flinging = ctx.pointerDown = false;
    ctx.bookEl.append(folio, guard);
    ctx.overlay.classList.add('is-reading');
    ctx.caption.inert = true;
    const slip = folio.querySelector('.bc-slip');
    const pull = open => {
      slip.setAttribute('aria-expanded',String(open));
      folio.classList.toggle('is-pulled-up',open);
    };
    let startY, dragged = false;
    slip.onpointerdown = e => {
      startY = e.clientY;
      dragged = false;
      slip.setPointerCapture(e.pointerId);
    };
    slip.onpointerup = e => {
      if (Math.abs(e.clientY-startY) < 10) return;
      dragged = true;
      pull(e.clientY < startY);
    };
    slip.onclick = e => {
      if (!dragged || !e.detail) pull(slip.getAttribute('aria-expanded') !== 'true');
    };
    bcMeasureSpread(ctx);
    if (bcStepFolio(ctx,ctx.fold.start)) bcStartLoop(ctx);
  }

  function bcCloseFolio(ctx, toShelf = false) {
    const f = ctx.fold;
    if (f.closing && (!toShelf || f.toShelf)) return;
    // If × is pressed during a normal close, continue from its current pose.
    f.toShelf = toShelf;
    f.exitCaption = Number(ctx.caption.style.opacity);
    f.closing = true;
    f.startTime = f.time;
    f.start = performance.now();
    ctx.folio.inert = true;
    ctx.folio.classList.remove('is-open','is-pulled-up');
    ctx.folio.querySelector('.bc-slip').setAttribute('aria-expanded','false');
    if (bcStepFolio(ctx,f.start)) bcStartLoop(ctx);
  }

  function bcUpdateCaption(ctx) {
    const {book, caption} = ctx;
    bcUpdateBlurb(ctx);
    const started = book.progressPct > 0 || book.chapterIndex > 0 || book.context?.trim();
    caption.querySelector('.bc-cap-title').textContent = book.name;
    caption.querySelector('.bc-cap-sub').textContent = (book.author || '').trim();
    caption.querySelector('.bc-progress').textContent = book.finished ? '读完' : started ? '在读' : '未读';
    if (ctx.folio) bcFillFolio(ctx);
  }

  const reducedMotion = window.matchMedia?.('(prefers-reduced-motion: reduce)');
  function bcReducedMotion() {
    return reducedMotion?.matches === true;
  }

  function openBookcaseInspectById(bookId) {
    if (!bookId || !bcVisible()) return false;
    const target = bookcaseSpineById(bookId);
    if (!target) return false;
    bcReveal(shelf.items.get(bookId));
    openBookcaseInspect(shelf.items.get(bookId).book, target);
    return true;
  }

  function openBookcaseInspect(book, spineWrapEl) {
    if (_bcActive) {
      if (_bcActive.book && _bcActive.book.id === book.id) {
        closeBookcaseInspect(false);
        return;
      }
      bcCleanupOverlay(_bcActive);
    }
    const spineUnitEl = spineWrapEl?.querySelector('.bc-spine-unit');
    if (!spineUnitEl) return;
    const h0 = spineUnitEl.offsetHeight;
    if (!h0 || !spineUnitEl.offsetWidth) return;
    const peekScale = spineUnitEl.getBoundingClientRect().height / spineWrapEl.getBoundingClientRect().height;
    bcEndPeek();

    const vw = window.innerWidth;
    const coverW = Math.min(192, Math.max(148, Math.round(vw * 0.50)));
    const coverH = Math.round(coverW * COVER_HEIGHT_RATIO);
    const overlay = document.createElement('dialog');
    overlay.id = 'bcInspectOverlay';
    overlay.className = 'bc-inspect-overlay';
    overlay.setAttribute('role', 'dialog');
    overlay.setAttribute('aria-modal', 'true');
    overlay.setAttribute('aria-label', book.name || '书籍详情');
    overlay.innerHTML = `
      <div class="bc-scrim"></div>
      <button type="button" class="bc-close" aria-label="关闭预览" autofocus>×</button>
      <div class="bc-stage-holder">
        <div class="bc-3d-stage" style="width:${coverW}px;height:${coverH}px">
          <div class="bc-book-shadow"></div>
          <div class="bc-book3d" style="width:${coverW}px;height:${coverH}px"></div>
        </div>
      </div>
      <div class="bc-caption">
        <div class="bc-cap-title"></div>
        <div class="bc-cap-sub"></div>
        <div class="bc-progress"></div>
        <button type="button" class="bc-details" aria-label="查看详情，翻开扉页">翻开扉页</button>
      </div>
    `;

    document.body.appendChild(overlay);
    if (overlay.showModal) overlay.showModal();
    else overlay.setAttribute('open', '');
    bcSetScrollLocked(true);
    // Block overscroll even on older embedded browsers.
    overlay.addEventListener('touchmove', e => {
      if (e.target.closest('.bc-leaf')) return e.stopPropagation();
      e.preventDefault();
    }, { passive: false });

    overlay.addEventListener('wheel', e => { if (e.target.closest('.bc-leaf')) e.stopPropagation(); });
    const bookEl = overlay.querySelector('.bc-book3d');
    const ctx = {
      book,
      overlay,
      scrim: overlay.querySelector('.bc-scrim'),
      closeButton: overlay.querySelector('.bc-close'),
      bookEl,
      shadowEl: overlay.querySelector('.bc-book-shadow'),
      caption: overlay.querySelector('.bc-caption'),
      rotMat: new Float32Array(9),
      coverW,
      coverH,
      holder: overlay.querySelector('.bc-stage-holder'),
      stage: overlay.querySelector('.bc-3d-stage'),
      scale0: h0 / coverH,
      peekScale,
      expandProgress: 0,
      curTx: 0,
      curTy: 0,
      curTz: 0,
      curScale: h0 / coverH,
      curRotZ: 0,
      curSpineOffsetZ: -coverW / 2,
      displayYaw: 90,
      displayPitch: 0,
      targetYaw: 0,
      targetPitch: 0,
      exitStartProgress: 1,
      exitStartTx: 0,
      exitStartTy: 0,
      exitStartTz: 0,
      exitStartScale: 1,
      exitStartRotZ: 0,
      exitStartSpineOffsetZ: 0,
      exitStartYaw: 0,
      exitTargetYaw: 90,
      exitStartPitch: 0,
      exitStartScrim: 1,
      exitStartCap: 1,
      exitStartShadow: 1,
      velDegX: 0,
      velDegY: 0,
      flinging: false,
      pointerDown: false,
      dragging: false,
      downOnBook: false,
      moved: false,
      downX: 0,
      downY: 0,
      lastX: 0,
      lastY: 0,
      samples: [],
      mode: 'enter',
      animStartTs: performance.now(),
      lastTs: performance.now(),
      rafId: 0,
    };

    bcUpdateCaption(ctx);
    bcBindSpine(ctx, spineWrapEl, spineUnitEl);
    _bcActive = ctx;
    bcLayoutPreview(ctx);
    const close = ctx.closeButton;
    const detail = overlay.querySelector('.bc-details');
    close.focus({ preventScroll: true });
    close.addEventListener('click', () => {
      if (ctx.fold) bcCloseFolio(ctx, true);
      else closeBookcaseInspect(false);
    });
    detail.addEventListener('click', e => {
      e.stopPropagation();
      bcOpenFolio(ctx);
    });
    overlay.addEventListener('cancel', e => {
      e.preventDefault();
      closeBookcaseInspect(false);
    });
    overlay.addEventListener('keydown', e => {
      if (e.key !== 'Tab' || ctx.folio) return;
      e.preventDefault();
      (document.activeElement === close ? detail : close).focus({ preventScroll: true });
    });

    if (bcReducedMotion()) {
      ctx.expandProgress = 1;
      ctx.targetYaw = 0;
      ctx.targetPitch = 0;
      ctx.mode = 'idle';
      bcApplyPoseAndLighting(ctx, 0, 0, 0, 1, 0, 0, 0, 0, 1, 1, 1, 1);
    } else {
      bcEvaluateEnter(ctx, 0);
      bcStartLoop(ctx);
    }

    overlay.addEventListener('pointerdown', e => {
      if (_bcActive !== ctx || ctx.closeAfterDrop || e.target.closest('.bc-folio') || !e.isPrimary || e.target.closest('button') || ctx.mode === 'exit') return;
      if (ctx.fold) {
        if (e.target === overlay || e.target === ctx.scrim) bcCloseFolio(ctx);
        return;
      }
      ctx.touched = true;
      ctx.resumeOnTap = ctx.mode === 'idle' && !ctx.flinging;
      if (ctx.mode === 'turn') bcHoldTurn(ctx);
      ctx.pointerId = e.pointerId;
      ctx.pointerDown = true;
      ctx.downX = e.clientX;
      ctx.downY = e.clientY;
      ctx.lastX = e.clientX;
      ctx.lastY = e.clientY;
      ctx.moved = false;
      ctx.dragging = false;
      ctx.downOnBook = !!e.target.closest('.bc-book3d');
      ctx.samples = [{ t: performance.now(), x: e.clientX, y: e.clientY }];
      try { overlay.setPointerCapture(e.pointerId); } catch {}
    });

    overlay.addEventListener('pointermove', e => {
      if (_bcActive !== ctx || !ctx.pointerDown || e.pointerId !== ctx.pointerId) return;
      const now = performance.now();
      const x = e.clientX;
      const y = e.clientY;
      if (!ctx.moved && Math.hypot(x - ctx.downX, y - ctx.downY) >= TOUCH_SLOP_PX) {
        ctx.moved = true;
      }
      if (ctx.moved && ctx.mode !== 'exit' && ctx.expandProgress >= 0.45) {
        if (!ctx.dragging) {
          ctx.dragging = true;
          ctx.mode = 'idle';
          ctx.flinging = false;
          ctx.velDegX = 0;
          ctx.velDegY = 0;
          ctx.targetYaw = ctx.displayYaw;
          ctx.targetPitch = ctx.displayPitch;
          bookEl.classList.add('is-dragging');
        }
        const ddx = x - ctx.lastX;
        const ddy = y - ctx.lastY;
        ctx.targetYaw += ddx * DRAG_DEG_PER_PX;
        ctx.targetPitch = bcClampPitch(ctx.targetPitch - ddy * DRAG_DEG_PER_PX);
        ctx.samples.push({ t: now, x, y });
        const cutoff = now - VEL_WINDOW_MS;
        while (ctx.samples.length > 2 && ctx.samples[0].t < cutoff) ctx.samples.shift();
        bcStartLoop(ctx);
      }
      ctx.lastX = x;
      ctx.lastY = y;
    });

    const onPointerFinish = e => {
      if (_bcActive !== ctx || !ctx.pointerDown || e.pointerId !== ctx.pointerId) return;
      ctx.pointerDown = false;
      const wasDragging = ctx.dragging;
      const wasMoved = ctx.moved;
      const wasOnBook = ctx.downOnBook;
      ctx.dragging = false;
      ctx.downOnBook = false;
      bookEl.classList.remove('is-dragging');

      if (!wasMoved && !wasOnBook && e.type === 'pointerup' && ctx.mode !== 'exit') {
        closeBookcaseInspect(false);
        return;
      }
      if (!wasMoved && wasOnBook && e.type === 'pointerup' && ctx.resumeOnTap && ctx.mode === 'idle' && !bcReducedMotion()) {
        ctx.turnTime = 0;
        ctx.mode = 'turn';
        bcStartLoop(ctx);
        return;
      }

      if (wasDragging && !bcReducedMotion() && e.type === 'pointerup' && ctx.samples.length >= 2 &&
          performance.now() - ctx.samples[ctx.samples.length - 1].t < VEL_WINDOW_MS) {
        const first = ctx.samples[0];
        const last = ctx.samples[ctx.samples.length - 1];
        const dtSec = Math.max(0.016, (last.t - first.t) / 1000);
        const vx = (last.x - first.x) / dtSec;
        const vy = (last.y - first.y) / dtSec;
        const candX = bcClamp(vx * FLING_VEL_SCALE, -220, 220);
        const candY = bcClamp(-vy * FLING_VEL_SCALE, -220, 220);
        if (Math.hypot(candX, candY) > 18) {
          ctx.velDegX = candX;
          ctx.velDegY = candY;
          ctx.flinging = true;
          bcStartLoop(ctx);
        }
      }
    };

    overlay.addEventListener('pointerup', onPointerFinish);
    overlay.addEventListener('pointercancel', onPointerFinish);
  }

  function closeBookcaseInspect(immediate) {
    if (!_bcActive) return;
    const ctx = _bcActive;
    if (!immediate && ctx.folio) return bcCloseFolio(ctx);
    ctx.openAfterEnter = false;
    if (ctx.mode === 'exit' && !immediate) return;
    const animate = !immediate && !bcReducedMotion();
    // A lower book must clear the pile before it can return to the top.
    if (animate && ctx.mode === 'enter' && ctx.rotZ0 === -90 && ctx.neighbours.length && ctx.vacancy < 1) {
      ctx.closeAfterDrop = true;
      ctx.pointerDown = false;
      return;
    }
    if (!immediate && ctx.pendingList && shelf) bcPrepareReturn(ctx);
    const restacked = !immediate && bcReturnOnTop(ctx);
    if (!animate || !bcRefreshAnchorMetrics(ctx)) {
      bcCleanupOverlay(ctx);
      return;
    }
    ctx.rewindFrom = !restacked && ctx.mode === 'enter' ? ctx.enterPhase : null;
    ctx.pointerDown = false;
    ctx.dragging = false;
    ctx.flinging = false;

    ctx.exitStartProgress = bcClamp(ctx.expandProgress, 0.05, 1);
    ctx.exitStartTx = ctx.curTx;
    ctx.exitStartTy = ctx.curTy;
    ctx.exitStartTz = ctx.curTz;
    ctx.exitStartScale = ctx.curScale;
    ctx.exitStartRotZ = ctx.curRotZ;
    ctx.exitStartSpineOffsetZ = ctx.curSpineOffsetZ;
    ctx.exitStartYaw = bcNormalizeAngleDeg(ctx.displayYaw);
    ctx.exitTargetYaw = ctx.exitStartYaw + bcNormalizeAngleDeg(90 - ctx.exitStartYaw);
    ctx.exitStartPitch = ctx.displayPitch;
    ctx.exitStartScrim = parseFloat(ctx.scrim.style.opacity || '1') || ctx.exitStartProgress;
    ctx.exitStartCap = parseFloat(ctx.caption.style.opacity || '0') || 0;
    ctx.exitStartShadow = bcClamp(ctx.exitStartProgress, 0, 1);

    ctx.mode = 'exit';
    ctx.animStartTs = performance.now();
    bcStartLoop(ctx);
  }

  window.addEventListener('resize', () => {
    if (_bcActive) bcLayoutPreview(_bcActive);
    else if (shelf && !shelf.resize && bcVisible()) renderShelf();
  });
  function bcCancelGesture() {
    bcFinishDrag();
    bcEndPeek();
  }
  window.addEventListener('blur', bcCancelGesture);
  window.cancelBookcaseDrag = () => bcFinishDrag();
  document.addEventListener('visibilitychange', () => {
    if (document.hidden) {
      bcCancelGesture();
      bcCancelSamples();
    } else if (bcVisible()) {
      renderShelf();
      if (_bcActive?.mode === 'turn') bcStartLoop(_bcActive);
    }
  });
  window.addEventListener('pagehide', bcCancelGesture);
  window.addEventListener('pagehide', bcCancelSamples);
  window.refreshBookcaseSlip = () => { if (_bcActive?.folio) bcReadingSlip(_bcActive); };
  window.bookcaseSpineById = bookcaseSpineById;
  window.suspendBookcase = suspendBookcase;
  window.renderShelfBookcase = renderShelfBookcase;
  window.openBookcaseInspectById = openBookcaseInspectById;
  window.closeBookcaseInspect = closeBookcaseInspect;
})();
