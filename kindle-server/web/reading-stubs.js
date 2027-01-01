/* LegadoBox — 完读纪念票根墙 (Vertical Cover-Fused Collector Ticket Stub) */
(function () {
  'use strict';

  const STUB_COLOR_CACHE_KEY = 'kd_stub_colors_v1';
  const STUB_COLOR_CACHE_MAX = 300;
  const STUB_SERIF = '"Songti SC", "STSong", "Noto Serif SC", "SimSun", Georgia, serif';
  const STUB_SANS = '-apple-system, BlinkMacSystemFont, "SF Pro Text", "PingFang SC", "Microsoft YaHei", sans-serif';
  const STUB_MONO = 'ui-monospace, SFMono-Regular, Menlo, Consolas, monospace';

  const FALLBACK_PALETTES = [
    { base: '#1e3547', stub: '#13222f', rgb: '30, 53, 71', foil: '#e7cfa0', glow: 'rgba(30, 53, 71, .45)', gradA: '#355c78', gradB: '#1e3547' },
    { base: '#4a2926', stub: '#311a18', rgb: '74, 41, 38', foil: '#f0cfa3', glow: 'rgba(92, 46, 40, .46)', gradA: '#7d443c', gradB: '#4a2926' },
    { base: '#213c32', stub: '#152720', rgb: '33, 60, 50', foil: '#e4d5a6', glow: 'rgba(36, 72, 58, .44)', gradA: '#3c6b59', gradB: '#213c32' },
    { base: '#3d2536', stub: '#271723', rgb: '61, 37, 54', foil: '#edd2ae', glow: 'rgba(78, 42, 66, .46)', gradA: '#6b3e5e', gradB: '#3d2536' },
    { base: '#463420', stub: '#2d2113', rgb: '70, 52, 32', foil: '#f3d8a0', glow: 'rgba(98, 70, 38, .46)', gradA: '#7d5c36', gradB: '#463420' },
    { base: '#263448', stub: '#18212f', rgb: '38, 52, 72', foil: '#dfd0ad', glow: 'rgba(46, 66, 98, .45)', gradA: '#435b80', gradB: '#263448' },
    { base: '#2c3c3f', stub: '#1c2628', rgb: '44, 60, 63', foil: '#e2d7b4', glow: 'rgba(50, 74, 78, .44)', gradA: '#4d6c71', gradB: '#2c3c3f' },
    { base: '#472c21', stub: '#2e1b14', rgb: '71, 44, 33', foil: '#efd1a6', glow: 'rgba(94, 56, 38, .46)', gradA: '#7c4c36', gradB: '#472c21' },
    { base: '#322b44', stub: '#201b2d', rgb: '50, 43, 68', foil: '#e6d2b5', glow: 'rgba(62, 52, 92, .45)', gradA: '#594c79', gradB: '#322b44' },
    { base: '#2e3338', stub: '#1d2125', rgb: '46, 51, 56', foil: '#e5d4b0', glow: 'rgba(56, 64, 74, .44)', gradA: '#525b64', gradB: '#2e3338' },
  ];

  const state = {
    stubs: [],
    stubsById: Object.create(null),
    tickets: [],
    ticketsById: Object.create(null),
    yearFilter: 'all',
    sortMode: 'date',
    colorCache: null,
    imgCache: Object.create(null),
    imgPromises: Object.create(null),
    detail: {
      ticket: null,
      draft: null,
      quotes: [],
      quotesLoading: false,
      calOpen: false,
      calYear: 2026,
      calMonth: 0,
      saving: false,
    },
    mint: {
      ticket: null,
      rating: 0,
      note: '',
      saving: false,
    },
    exportCtx: {
      fileName: 'legadobox-ticket.png',
      title: '完读纪念票根',
    },
  };

  function htmlEsc(s) {
    if (typeof esc === 'function') return esc(s);
    return String(s ?? '').replace(/[&<>"']/g, c => ({
      '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;'
    }[c]));
  }

  function hashStr(str) {
    const s = String(str || '');
    let h = 2166136261;
    for (let i = 0; i < s.length; i++) {
      h ^= s.charCodeAt(i);
      h = Math.imul(h, 16777619);
    }
    return h >>> 0;
  }

  function clamp(v, lo, hi) {
    return Math.max(lo, Math.min(hi, v));
  }

  function todayCompact() {
    const d = new Date();
    return `${d.getFullYear()}${String(d.getMonth() + 1).padStart(2, '0')}${String(d.getDate()).padStart(2, '0')}`;
  }

  function normDate8(raw) {
    const s = String(raw || '').replace(/[^0-9]/g, '').slice(0, 8);
    if (!/^\d{8}$/.test(s)) return '';
    const y = Number(s.slice(0, 4));
    const m = Number(s.slice(4, 6));
    const d = Number(s.slice(6, 8));
    if (y < 1990 || y > 2100 || m < 1 || m > 12 || d < 1 || d > 31) return '';
    const dt = new Date(y, m - 1, d);
    if (dt.getFullYear() !== y || dt.getMonth() !== m - 1 || dt.getDate() !== d) return '';
    return s;
  }

  function dateFromTimestamp(raw) {
    const n = Number(raw || 0);
    if (!Number.isFinite(n) || n <= 0) return '';
    const ms = n > 1e12 ? n : n * 1000;
    const d = new Date(ms);
    if (Number.isNaN(d.getTime()) || d.getFullYear() < 2000) return '';
    return `${d.getFullYear()}${String(d.getMonth() + 1).padStart(2, '0')}${String(d.getDate()).padStart(2, '0')}`;
  }

  function fmtDateDot(d8) {
    const s = normDate8(d8);
    if (!s) return '未记日期';
    return `${s.slice(0, 4)}.${s.slice(4, 6)}.${s.slice(6, 8)}`;
  }

  function fmtYearMonth(d8) {
    const s = normDate8(d8);
    if (!s) return '纪念票根';
    return `${s.slice(0, 4)}.${s.slice(4, 6)}`;
  }

  function fmtSealYM(d8) {
    const s = normDate8(d8);
    if (!s) return 'MARK';
    return `${s.slice(2, 4)}.${s.slice(4, 6)}`;
  }

  function fmtShortDuration(sec) {
    const n = Math.max(0, Math.round(Number(sec || 0)));
    if (n <= 0) return '';
    if (n < 60) return '1分钟内';
    const h = Math.floor(n / 3600);
    const m = Math.round((n % 3600) / 60);
    if (h === 0) return `${m}分钟`;
    if (m === 0) return `${h}小时`;
    return `${h}小时${m}分`;
  }

  function fmtCompactDuration(sec) {
    const n = Math.max(0, Math.round(Number(sec || 0)));
    if (n <= 0) return '';
    if (n < 3600) return `${Math.max(1, Math.round(n / 60))}m`;
    const h = n / 3600;
    return h >= 10 ? `${Math.round(h)}h` : `${h.toFixed(1).replace(/\.0$/, '')}h`;
  }

  function fmtNo(seq) {
    const n = Math.max(1, Number(seq || 1));
    return `NO.${String(n).padStart(3, '0')}`;
  }

  function getSealNickname() {
    try {
      const nick = String(S?.status?.medals?.nickname || '').trim();
      if (nick) return nick.slice(0, 6);
    } catch {}
    return 'LEGADO';
  }

  function coverUrl(coverFile) {
    const f = String(coverFile || '').trim();
    if (!f) return '';
    return `/api/shelf/cover?file=${encodeURIComponent(f)}`;
  }

  /* === Color Conversion & Dominant Cover Extraction === */
  function rgbToHsl(r, g, b) {
    r /= 255; g /= 255; b /= 255;
    const max = Math.max(r, g, b), min = Math.min(r, g, b);
    let h = 0, s = 0;
    const l = (max + min) / 2;
    if (max !== min) {
      const d = max - min;
      s = l > 0.5 ? d / (2 - max - min) : d / (max + min);
      switch (max) {
        case r: h = (g - b) / d + (g < b ? 6 : 0); break;
        case g: h = (b - r) / d + 2; break;
        case b: h = (r - g) / d + 4; break;
      }
      h /= 6;
    }
    return [h, s, l];
  }

  function hslToRgb(h, s, l) {
    if (s === 0) {
      const v = Math.round(l * 255);
      return [v, v, v];
    }
    const q = l < 0.5 ? l * (1 + s) : l + s - l * s;
    const p = 2 * l - q;
    const hue2rgb = t => {
      if (t < 0) t += 1;
      if (t > 1) t -= 1;
      if (t < 1 / 6) return p + (q - p) * 6 * t;
      if (t < 1 / 2) return q;
      if (t < 2 / 3) return p + (q - p) * (2 / 3 - t) * 6;
      return p;
    };
    return [
      Math.round(hue2rgb(h + 1 / 3) * 255),
      Math.round(hue2rgb(h) * 255),
      Math.round(hue2rgb(h - 1 / 3) * 255),
    ];
  }

  function rgbToHex(r, g, b) {
    return '#' + [r, g, b].map(v => clamp(Math.round(v), 0, 255).toString(16).padStart(2, '0')).join('');
  }

  function hexToRgb(hex) {
    const m = /^#?([a-f0-9]{2})([a-f0-9]{2})([a-f0-9]{2})$/i.exec(String(hex || '').trim());
    if (!m) return null;
    return [parseInt(m[1], 16), parseInt(m[2], 16), parseInt(m[3], 16)];
  }

  function paletteFromRgb(r, g, b) {
    const [h, s, l] = rgbToHsl(r, g, b);
    const isGray = s < 0.08;
    const baseS = isGray ? clamp(s, 0, 0.05) : clamp(s * 0.96, 0.24, 0.52);
    const baseL = clamp(l * 0.58 + 0.08, 0.16, 0.27);
    const baseRgb = hslToRgb(h, baseS, baseL);
    const stubRgb = hslToRgb(h, clamp(baseS * 0.94, 0, 0.50), Math.max(0.10, baseL - 0.055));
    const gradARgb = hslToRgb(h, clamp(baseS * 0.88, 0, 0.48), clamp(baseL + 0.14, 0.28, 0.42));
    // Tinted warm champagne foil harmonized subtly with the cover hue
    const foilHue = isGray ? 0.11 : (h * 0.12 + 0.11 * 0.88);
    const foilRgb = hslToRgb(foilHue, 0.46, 0.81);
    return {
      base: rgbToHex(baseRgb[0], baseRgb[1], baseRgb[2]),
      stub: rgbToHex(stubRgb[0], stubRgb[1], stubRgb[2]),
      rgb: `${baseRgb[0]}, ${baseRgb[1]}, ${baseRgb[2]}`,
      foil: rgbToHex(foilRgb[0], foilRgb[1], foilRgb[2]),
      glow: `rgba(${baseRgb[0]}, ${baseRgb[1]}, ${baseRgb[2]}, .48)`,
      gradA: rgbToHex(gradARgb[0], gradARgb[1], gradARgb[2]),
      gradB: rgbToHex(baseRgb[0], baseRgb[1], baseRgb[2]),
    };
  }

  function loadColorCache() {
    if (state.colorCache) return state.colorCache;
    state.colorCache = Object.create(null);
    try {
      const raw = JSON.parse(localStorage.getItem(STUB_COLOR_CACHE_KEY) || '{}');
      for (const [k, pal] of Object.entries(raw).slice(-STUB_COLOR_CACHE_MAX)) {
        if (pal && typeof pal.base === 'string' && typeof pal.stub === 'string' && typeof pal.rgb === 'string') {
          state.colorCache[k] = pal;
        }
      }
    } catch {}
    return state.colorCache;
  }

  function saveColorCache() {
    try {
      const cache = loadColorCache();
      const keys = Object.keys(cache);
      if (keys.length > STUB_COLOR_CACHE_MAX) {
        for (let i = 0; i < keys.length - STUB_COLOR_CACHE_MAX; i++) delete cache[keys[i]];
      }
      localStorage.setItem(STUB_COLOR_CACHE_KEY, JSON.stringify(cache));
    } catch {}
  }

  function extractPaletteFromImage(img, cacheKey) {
    if (!img || !img.naturalWidth || !img.naturalHeight) return null;
    try {
      const cv = document.createElement('canvas');
      cv.width = 24;
      cv.height = 32;
      const ctx = cv.getContext('2d', { willReadFrequently: true });
      const nw = img.naturalWidth, nh = img.naturalHeight;
      const srcRatio = nw / nh;
      const dstRatio = 1 / 1.02;
      let sx = 0, sy = 0, sw = nw, sh = nh;
      if (srcRatio > dstRatio) {
        sw = nh * dstRatio;
        sx = (nw - sw) / 2;
      } else {
        sh = nw / dstRatio;
        sy = Math.min(nh - sh, (nh - sh) * 0.30);
      }
      ctx.drawImage(img, sx, sy, sw, sh, 0, 0, cv.width, cv.height);
      const data = ctx.getImageData(0, 0, cv.width, cv.height).data;
      let r = 0, g = 0, b = 0;
      const bottomStart = Math.floor(cv.height * 0.55);
      for (let pass = 0; pass < 2; pass++) {
        let rs = 0, gs = 0, bs = 0, total = 0;
        for (let y = 0; y < cv.height; y++) {
          const rowW = y >= bottomStart ? 4.0 : 1.0;
          for (let x = 0; x < cv.width; x++) {
            const idx = (y * cv.width + x) * 4;
            if (data[idx + 3] < 180) continue;
            let w = rowW;
            if (pass === 1) {
              const dist2 = (data[idx] - r) ** 2 + (data[idx + 1] - g) ** 2 + (data[idx + 2] - b) ** 2;
              w /= 1 + dist2 / (72 * 72);
            }
            rs += data[idx] * w;
            gs += data[idx + 1] * w;
            bs += data[idx + 2] * w;
            total += w;
          }
        }
        if (!total) return null;
        r = rs / total;
        g = gs / total;
        b = bs / total;
      }
      const pal = paletteFromRgb(r, g, b);
      if (cacheKey) {
        loadColorCache()[cacheKey] = pal;
        saveColorCache();
      }
      return pal;
    } catch {
      return null;
    }
  }

  function getTicketPalette(ticket) {
    if (ticket.coverFile) {
      const cached = loadColorCache()[ticket.coverFile];
      if (cached) return cached;
    }
    if (ticket.color) {
      const rgb = hexToRgb(ticket.color);
      if (rgb) return paletteFromRgb(rgb[0], rgb[1], rgb[2]);
    }
    return FALLBACK_PALETTES[hashStr(ticket.bookId || ticket.name) % FALLBACK_PALETTES.length];
  }

  function applyPaletteVars(el, pal) {
    if (!el || !pal) return;
    el.style.setProperty('--vt-base', pal.base);
    el.style.setProperty('--vt-stub', pal.stub);
    el.style.setProperty('--vt-rgb', pal.rgb);
    el.style.setProperty('--vt-foil', pal.foil);
    el.style.setProperty('--vt-glow', pal.glow);
  }

  function loadCoverImage(file) {
    if (!file) return Promise.resolve(null);
    if (state.imgCache[file]) return Promise.resolve(state.imgCache[file]);
    if (state.imgPromises[file]) return state.imgPromises[file];
    const p = new Promise(resolve => {
      const img = new Image();
      img.decoding = 'async';
      img.onload = () => {
        state.imgCache[file] = img;
        extractPaletteFromImage(img, file);
        delete state.imgPromises[file];
        resolve(img);
      };
      img.onerror = () => {
        delete state.imgPromises[file];
        resolve(null);
      };
      img.src = coverUrl(file);
    });
    state.imgPromises[file] = p;
    return p;
  }

  /* === Data Loading & Ticket Model === */
  async function fetchStubsFromServer() {
    try {
      const r = await fetch('/api/reading-stubs', { cache: 'no-store' });
      if (r.status === 401) { if (typeof showAuthGate === 'function') showAuthGate(); return false; }
      const d = await r.json().catch(() => null);
      if (r.ok && d && d.ok && Array.isArray(d.items)) {
        state.stubs = d.items;
        state.stubsById = Object.create(null);
        for (const it of d.items) {
          if (it && it.bookId) state.stubsById[it.bookId] = it;
        }
        return true;
      }
    } catch {}
    return false;
  }

  async function ensureShelfAndStatsLoaded() {
    const tasks = [];
    if (!Array.isArray(S?.shelf) || S.shelf.length === 0) {
      tasks.push(
        fetch('/api/shelf', { cache: 'no-store' })
          .then(r => (r.ok ? r.json() : null))
          .then(d => {
            if (d && d.ok && Array.isArray(d.items)) {
              S.shelf = d.items;
            }
          })
          .catch(() => {})
      );
    }
    if (!S?.readingStats && typeof loadReadingStats === 'function') {
      tasks.push(Promise.resolve(loadReadingStats(false)).catch(() => {}));
    }
    if (tasks.length) await Promise.all(tasks);
  }

  function findFirstDateFromStat(statBook) {
    if (!statBook) return '';
    if (statBook.firstDate) {
      const f = normDate8(statBook.firstDate);
      if (f) return f;
    }
    if (Array.isArray(statBook.daily) && statBook.daily.length) {
      let min = '';
      for (const d of statBook.daily) {
        const ds = normDate8(d?.date);
        if (ds && Number(d?.sec || 0) > 0 && (!min || ds < min)) min = ds;
      }
      if (min) return min;
    }
    return '';
  }

  function buildTicketList() {
    const shelfItems = Array.isArray(S?.shelf) ? S.shelf : [];
    const shelfMap = Object.create(null);
    for (const b of shelfItems) {
      if (b && b.id) shelfMap[b.id] = b;
    }
    const statBooks = Array.isArray(S?.readingStats?.books) ? S.readingStats.books : [];
    const statMap = Object.create(null);
    for (const sb of statBooks) {
      if (sb && sb.id) statMap[sb.id] = sb;
    }

    const included = new Map();

    // 1. Finished books currently on shelf
    for (const b of shelfItems) {
      if (!b || !b.id || !b.finished) continue;
      included.set(b.id, { shelf: b, stat: statMap[b.id] || null, stub: state.stubsById[b.id] || null, archived: false });
    }
    // 2. Finished books reported by stats that are no longer on shelf
    for (const sb of statBooks) {
      if (!sb || !sb.id || !sb.finished) continue;
      if (included.has(sb.id)) continue;
      if (shelfMap[sb.id]) continue; // on shelf but explicitly unmarked unfinished
      included.set(sb.id, { shelf: null, stat: sb, stub: state.stubsById[sb.id] || null, archived: true });
    }
    // 3. Archived stubs whose book is no longer on shelf
    for (const st of state.stubs) {
      if (!st || !st.bookId) continue;
      if (included.has(st.bookId)) continue;
      if (shelfMap[st.bookId]) continue; // never ghost an on-shelf book that was unmarked unfinished
      included.set(st.bookId, { shelf: null, stat: statMap[st.bookId] || null, stub: st, archived: true });
    }

    const list = [];
    for (const [id, src] of included.entries()) {
      const { shelf, stat, stub, archived } = src;
      const statLast = normDate8(stat?.lastDate);
      const stubFinished = normDate8(stub?.finishedDate);
      const shelfLast = dateFromTimestamp(shelf?.lastOpened);
      const finishedDate = stubFinished || statLast || shelfLast || '';
      const firstDate = normDate8(stub?.firstDate) || findFirstDateFromStat(stat) || '';
      const totalSec = Math.max(Number(stat?.totalSec || 0), Number(stub?.totalSec || 0));
      const activeDays = Math.max(Number(stat?.activeDays || 0), Number(stub?.activeDays || 0));
      const annotationsCount = Math.max(Number(shelf?.annotationsCount || 0), Number(stub?.annotationsCount || 0));
      const coverFile = (shelf?.hasCover && shelf?.coverFile)
        ? shelf.coverFile
        : (stat?.hasCover && stat?.coverFile)
          ? stat.coverFile
          : (stub?.coverFile || '');
      list.push({
        bookId: id,
        name: String(shelf?.name || stat?.name || stub?.name || '未命名书籍').trim(),
        author: String(shelf?.author || stat?.author || stub?.author || '').trim(),
        coverFile,
        finishedDate,
        statLastDate: statLast,
        firstDate,
        totalSec,
        activeDays,
        annotationsCount,
        rating: clamp(Number(stub?.rating || 0), 0, 5),
        note: String(stub?.note || '').trim(),
        quote: String(stub?.quote || '').trim(),
        color: String(stub?.color || '').trim(),
        seq: Number(stub?.seq || 0),
        archived,
        hasSavedStub: !!stub,
        updatedAt: Number(stub?.updatedAt || 0),
      });
    }

    // Assign stable chronological sequence numbers for tickets without persisted seq
    const byChrono = list.slice().sort((a, b) => {
      if (a.finishedDate && b.finishedDate && a.finishedDate !== b.finishedDate) {
        return a.finishedDate.localeCompare(b.finishedDate);
      }
      if (a.finishedDate && !b.finishedDate) return -1;
      if (!a.finishedDate && b.finishedDate) return 1;
      return a.name.localeCompare(b.name, 'zh-CN');
    });
    let maxSeq = 0;
    for (const t of list) if (t.seq > maxSeq) maxSeq = t.seq;
    let nextVirtual = maxSeq + 1;
    for (const t of byChrono) {
      if (t.seq <= 0) t.seq = nextVirtual++;
    }

    state.tickets = list;
    state.ticketsById = Object.create(null);
    for (const t of list) state.ticketsById[t.bookId] = t;
    return list;
  }

  /* === Ticket Markup Generators (Zero <defs> ID Collisions) === */
  function barcodeSvg(seed) {
    let h = hashStr(seed) || 1234567;
    let x = 0;
    const bars = [];
    while (x < 96) {
      h = Math.imul(h ^ (h >>> 15), 2246822507) >>> 0;
      const w = (h % 3) + 1;
      const gap = ((h >>> 4) % 2) + 1;
      if (x + w <= 96) bars.push(`<rect x="${x}" y="0" width="${w}" height="16" fill="currentColor"/>`);
      x += w + gap;
    }
    return `<svg class="vt-barcode" viewBox="0 0 96 16" preserveAspectRatio="none" aria-hidden="true">${bars.join('')}</svg>`;
  }

  function coverFallbackSvg(seed, gradA, gradB) {
    const h = hashStr(seed);
    const mode = h % 3;
    let shape = '';
    if (mode === 0) {
      shape = `<svg viewBox="0 0 120 120" fill="none" stroke="rgba(255,248,232,.75)" stroke-width="1.2" aria-hidden="true">
        <circle cx="60" cy="60" r="38" stroke-dasharray="3 4"/><circle cx="60" cy="60" r="24"/>
        <path d="M60 18v84M18 60h84" opacity=".45"/><circle cx="60" cy="60" r="6" fill="rgba(255,248,232,.25)"/>
      </svg>`;
    } else if (mode === 1) {
      shape = `<svg viewBox="0 0 120 120" fill="none" stroke="rgba(255,248,232,.75)" stroke-width="1.2" aria-hidden="true">
        <path d="M24 94C42 66 56 44 60 22c4 22 18 44 36 72"/><path d="M36 76c14-4 34-4 48 0"/>
        <circle cx="60" cy="48" r="10" opacity=".5"/><rect x="26" y="26" width="68" height="68" rx="34" opacity=".32"/>
      </svg>`;
    } else {
      shape = `<svg viewBox="0 0 120 120" fill="none" stroke="rgba(255,248,232,.75)" stroke-width="1.2" aria-hidden="true">
        <rect x="28" y="22" width="64" height="76" rx="4"/><line x1="42" y1="22" x2="42" y2="98" opacity=".45"/>
        <circle cx="66" cy="54" r="14" stroke-dasharray="2.5 3"/><line x1="52" y1="78" x2="80" y2="78" opacity=".55"/>
      </svg>`;
    }
    return `<div class="vt-cover-fallback" style="background:radial-gradient(circle at 50% 34%, ${gradA}, ${gradB} 78%)">${shape}</div>`;
  }

  function starsHtml(rating) {
    const r = clamp(Math.round(Number(rating || 0)), 0, 5);
    if (r <= 0) return '';
    let out = '<span class="vt-stars" aria-label="评分 ' + r + ' 星">';
    for (let i = 1; i <= 5; i++) {
      out += `<span class="${i <= r ? '' : 'is-off'}">★</span>`;
    }
    return out + '</span>';
  }

  function metricsLine(t, isLarge) {
    const parts = [];
    if (isLarge && t.firstDate && t.finishedDate && t.firstDate <= t.finishedDate) {
      parts.push(`${t.firstDate.slice(4, 6)}.${t.firstDate.slice(6, 8)}–${t.finishedDate.slice(4, 6)}.${t.finishedDate.slice(6, 8)}`);
    }
    const dur = isLarge ? fmtShortDuration(t.totalSec) : fmtCompactDuration(t.totalSec);
    if (dur) parts.push(dur);
    if (t.annotationsCount > 0) parts.push(`${t.annotationsCount}划线`);
    if (!parts.length) return t.activeDays > 0 ? `共 ${t.activeDays} 天` : '已完读收藏';
    return parts.join(' · ');
  }

  function renderTicketInnerHtml(t, opts) {
    const isLarge = !!opts?.large;
    const pal = getTicketPalette(t);
    const sig = getSealNickname();
    const pillRight = t.archived
      ? '<span class="vt-pill is-archived">已归档</span>'
      : `<span class="vt-pill">${htmlEsc(fmtYearMonth(t.finishedDate))}</span>`;
    const artHtml = t.coverFile
      ? `<img class="vt-cover" src="${htmlEsc(coverUrl(t.coverFile))}" alt="" decoding="async" data-stub-cover="${htmlEsc(t.coverFile)}">`
      : coverFallbackSvg(t.bookId || t.name, pal.gradA || pal.base, pal.gradB || pal.stub);
    const stubSub = t.activeDays > 0 ? `在读 ${t.activeDays} 天` : (t.archived ? '原书已移出书架' : '纪念存根');
    const noteHtml = t.note ? `<div class="vt-note">${htmlEsc(t.note)}</div>` : '';
    const quoteHtml = (isLarge && t.quote) ? `<div class="vt-quote">“${htmlEsc(t.quote)}”</div>` : '';

    return `
      <div class="vt">
        <div class="vt-art">
          ${artHtml}
          <div class="vt-top">
            <span class="vt-pill">${htmlEsc(fmtNo(t.seq))}</span>
            ${pillRight}
          </div>
        </div>
        <div class="vt-body">
          <div class="vt-title">${htmlEsc(t.name)}</div>
          <div class="vt-meta-row">
            <span class="vt-author">${htmlEsc(t.author || '佚名')}</span>
            ${starsHtml(t.rating)}
          </div>
          <div class="vt-metrics">${htmlEsc(metricsLine(t, isLarge))}</div>
          ${noteHtml}
          ${quoteHtml}
        </div>
        <div class="vt-perf"></div>
        <div class="vt-stub">
          <div class="vt-stub-left">
            <div class="vt-stub-date">${htmlEsc(fmtDateDot(t.finishedDate))}</div>
            <div class="vt-stub-sub">${htmlEsc(stubSub)}</div>
            ${barcodeSvg(t.bookId || t.name)}
          </div>
          <div class="vt-seal" aria-hidden="true">
            <span class="vt-seal-top">已读完</span>
            <span class="vt-seal-ym">${htmlEsc(fmtSealYM(t.finishedDate))}</span>
            <span class="vt-seal-sig">${htmlEsc(sig)}</span>
          </div>
        </div>
      </div>`;
  }

  function styleStringForPalette(pal) {
    return `--vt-base:${pal.base};--vt-stub:${pal.stub};--vt-rgb:${pal.rgb};--vt-foil:${pal.foil};--vt-glow:${pal.glow};`;
  }

  function bindCoverColorExtraction(container, onPalette) {
    if (!container) return;
    const imgs = container.querySelectorAll('img[data-stub-cover]');
    imgs.forEach(img => {
      const file = img.getAttribute('data-stub-cover') || '';
      const applyFromImg = () => {
        if (!file) return;
        let pal = loadColorCache()[file];
        if (!pal) pal = extractPaletteFromImage(img, file);
        if (pal) {
          const wrap = img.closest('.vt-wrap');
          applyPaletteVars(wrap, pal);
          if (typeof onPalette === 'function') onPalette(pal, file);
        }
      };
      if (img.complete && img.naturalWidth > 0) {
        applyFromImg();
      } else {
        img.addEventListener('load', () => {
          state.imgCache[file] = img;
          applyFromImg();
        }, { once: true });
        img.addEventListener('error', () => {
          const art = img.closest('.vt-art');
          const wrap = img.closest('.vt-wrap');
          const tid = wrap?.getAttribute('data-book-id') || file;
          const t = state.ticketsById[tid] || { bookId: tid, name: tid };
          const pal = FALLBACK_PALETTES[hashStr(tid) % FALLBACK_PALETTES.length];
          if (art) {
            img.outerHTML = coverFallbackSvg(t.bookId || t.name, pal.gradA, pal.gradB);
          }
          if (wrap) applyPaletteVars(wrap, pal);
        }, { once: true });
      }
    });
  }

  /* === Wall Modal Controller === */
  function initSortDropdown() {
    if (typeof setCSelectOptions !== 'function') return;
    setCSelectOptions(
      'stubSortSel',
      [
        { value: 'date', label: '完读时间' },
        { value: 'time', label: '阅读时长' },
        { value: 'rating', label: '星级评分' },
      ],
      state.sortMode,
      val => {
        state.sortMode = val || 'date';
        renderWall();
      }
    );
  }

  function getFilteredAndSortedTickets() {
    let list = state.tickets.slice();
    if (state.yearFilter === 'none') {
      list = list.filter(t => !t.finishedDate);
    } else if (state.yearFilter !== 'all') {
      list = list.filter(t => t.finishedDate && t.finishedDate.slice(0, 4) === state.yearFilter);
    }
    if (state.sortMode === 'time') {
      list.sort((a, b) => (b.totalSec - a.totalSec) || (b.finishedDate || '').localeCompare(a.finishedDate || '') || (b.seq - a.seq));
    } else if (state.sortMode === 'rating') {
      list.sort((a, b) => (b.rating - a.rating) || (b.finishedDate || '').localeCompare(a.finishedDate || '') || (b.totalSec - a.totalSec));
    } else {
      list.sort((a, b) => {
        if (a.finishedDate && b.finishedDate && a.finishedDate !== b.finishedDate) {
          return b.finishedDate.localeCompare(a.finishedDate);
        }
        if (a.finishedDate && !b.finishedDate) return -1;
        if (!a.finishedDate && b.finishedDate) return 1;
        return b.seq - a.seq;
      });
    }
    return list;
  }

  function renderYearPills() {
    const bar = document.getElementById('stubYearPills');
    if (!bar) return;
    const yearsSet = new Set();
    let hasEmpty = false;
    for (const t of state.tickets) {
      if (t.finishedDate) yearsSet.add(t.finishedDate.slice(0, 4));
      else hasEmpty = true;
    }
    const years = Array.from(yearsSet).sort((a, b) => b.localeCompare(a));
    if (state.yearFilter !== 'all' && state.yearFilter !== 'none' && !yearsSet.has(state.yearFilter)) {
      state.yearFilter = 'all';
    }
    if (state.yearFilter === 'none' && !hasEmpty) {
      state.yearFilter = 'all';
    }
    const pills = [{ val: 'all', label: '全部' }].concat(years.map(y => ({ val: y, label: y })));
    if (hasEmpty) pills.push({ val: 'none', label: '未记日期' });
    bar.innerHTML = pills.map(p =>
      `<button type="button" class="stub-year-pill${state.yearFilter === p.val ? ' is-active' : ''}" data-year="${htmlEsc(p.val)}">${htmlEsc(p.label)}</button>`
    ).join('');
    bar.querySelectorAll('.stub-year-pill').forEach(btn => {
      btn.addEventListener('click', () => {
        state.yearFilter = btn.getAttribute('data-year') || 'all';
        renderWall();
      });
    });
  }

  function renderWall() {
    const countEl = document.getElementById('stubWallCount');
    const body = document.getElementById('stubWallBody');
    const exportBtn = document.getElementById('stubExportWallBtn');
    if (!body) return;

    renderYearPills();
    const list = getFilteredAndSortedTickets();
    if (countEl) countEl.textContent = `${state.tickets.length} 张`;
    if (exportBtn) exportBtn.disabled = list.length === 0;

    if (!list.length) {
      body.innerHTML = `
        <div class="stub-empty">
          <div class="stub-empty-ic">
            <svg class="ic" viewBox="0 0 24 24" aria-hidden="true">
              <path d="M5 4h14a1.5 1.5 0 0 1 1.5 1.5V9a2.5 2.5 0 0 0 0 5v4.5A1.5 1.5 0 0 1 19 20H5a1.5 1.5 0 0 1-1.5-1.5V14a2.5 2.5 0 0 0 0-5V5.5A1.5 1.5 0 0 1 5 4Z"/>
              <path d="M8 14.5h8" stroke-dasharray="2 2"/>
            </svg>
          </div>
          <div class="stub-empty-title">${state.tickets.length ? '该年份暂无完读票根' : '还没有完读纪念票根'}</div>
          <div class="stub-empty-sub">${state.tickets.length ? '切换上方年份筛选，或继续阅读收集更多票根' : '在书架打开任意书籍详情并标为「已读完」，即可生成专属封面票根'}</div>
          ${state.tickets.length ? '' : '<button type="button" class="btn btn-sm" id="stubEmptyGoShelf">前往书架</button>'}
        </div>`;
      body.querySelector('#stubEmptyGoShelf')?.addEventListener('click', () => {
        closeModal('stubWallModal');
        if (typeof switchTab === 'function') switchTab(1);
      });
      return;
    }

    let html = '';
    let stagger = 0;
    const renderCard = t => {
      const pal = getTicketPalette(t);
      const s = stagger++;
      return `<button type="button" class="vt-wrap is-interactive" data-book-id="${htmlEsc(t.bookId)}" style="${styleStringForPalette(pal)}--stagger:${s}" aria-label="查看《${htmlEsc(t.name)}》纪念票根">${renderTicketInnerHtml(t, { large: false })}</button>`;
    };

    if (state.sortMode === 'date') {
      const groups = new Map();
      for (const t of list) {
        const key = t.finishedDate ? t.finishedDate.slice(0, 4) : '未记日期';
        if (!groups.has(key)) groups.set(key, []);
        groups.get(key).push(t);
      }
      for (const [yr, items] of groups.entries()) {
        const totalSec = items.reduce((acc, it) => acc + (it.totalSec || 0), 0);
        const meta = totalSec > 0 ? `${items.length} 本 · ${fmtCompactDuration(totalSec)}` : `${items.length} 本`;
        html += `<section class="stub-year-group">
          <div class="stub-year-head">
            <span class="stub-year-label">${htmlEsc(yr === '未记日期' ? yr : yr + ' 年')}</span>
            <span class="stub-year-meta">${htmlEsc(meta)}</span>
          </div>
          <div class="stub-grid">${items.map(renderCard).join('')}</div>
        </section>`;
      }
    } else {
      html = `<div class="stub-grid">${list.map(renderCard).join('')}</div>`;
    }

    body.innerHTML = html;
    body.querySelectorAll('.vt-wrap[data-book-id]').forEach(btn => {
      btn.addEventListener('click', () => {
        const id = btn.getAttribute('data-book-id') || '';
        if (id) openStubDetailModal(id);
      });
    });
    bindCoverColorExtraction(body);
  }

  async function openStubWallModal() {
    initSortDropdown();
    const modal = document.getElementById('stubWallModal');
    if (!modal) return;
    // Open immediately with whatever cached data we have, then refresh cleanly
    buildTicketList();
    renderWall();
    openModal('stubWallModal');

    await Promise.all([fetchStubsFromServer(), ensureShelfAndStatsLoaded()]);
    if (document.getElementById('stubWallModal')?.classList.contains('is-visible')) {
      buildTicketList();
      renderWall();
    }
  }

  /* === Custom Inline Calendar Popover (Zero OS Date Picker) === */
  function isStubCalendarOpen() {
    return !!state.detail.calOpen;
  }

  function closeStubCalendarPopover() {
    state.detail.calOpen = false;
    const pop = document.getElementById('stubCalPop');
    const btn = document.getElementById('stubDateBtn');
    if (pop) pop.classList.remove('is-open');
    if (btn) btn.setAttribute('aria-expanded', 'false');
  }

  function renderStubCalendar() {
    const pop = document.getElementById('stubCalPop');
    if (!pop) return;
    const { calYear: y, calMonth: m, draft, ticket } = state.detail;
    const today = todayCompact();
    const ty = Number(today.slice(0, 4)), tm = Number(today.slice(4, 6)) - 1;
    const sel = normDate8(draft?.finishedDate || '');

    const first = new Date(y, m, 1);
    const startOffset = (first.getDay() + 6) % 7; // Mon=0..Sun=6
    const daysInMonth = new Date(y, m + 1, 0).getDate();
    const prevDays = new Date(y, m, 0).getDate();

    const cells = [];
    for (let i = startOffset - 1; i >= 0; i--) {
      const py = m === 0 ? y - 1 : y;
      const pm = m === 0 ? 11 : m - 1;
      const day = prevDays - i;
      const d8 = `${py}${String(pm + 1).padStart(2, '0')}${String(day).padStart(2, '0')}`;
      cells.push(`<button type="button" class="stub-cal-day is-out${d8 === sel ? ' is-sel' : ''}" data-d8="${d8}"${d8 > today ? ' disabled' : ''}>${day}</button>`);
    }
    for (let day = 1; day <= daysInMonth; day++) {
      const d8 = `${y}${String(m + 1).padStart(2, '0')}${String(day).padStart(2, '0')}`;
      const cls = ['stub-cal-day'];
      if (d8 === today) cls.push('is-today');
      if (d8 === sel) cls.push('is-sel');
      cells.push(`<button type="button" class="${cls.join(' ')}" data-d8="${d8}"${d8 > today ? ' disabled' : ''}>${day}</button>`);
    }
    const rem = (7 - (cells.length % 7)) % 7;
    for (let day = 1; day <= rem; day++) {
      const ny = m === 11 ? y + 1 : y;
      const nm = m === 11 ? 0 : m + 1;
      const d8 = `${ny}${String(nm + 1).padStart(2, '0')}${String(day).padStart(2, '0')}`;
      cells.push(`<button type="button" class="stub-cal-day is-out${d8 === sel ? ' is-sel' : ''}" data-d8="${d8}"${d8 > today ? ' disabled' : ''}>${day}</button>`);
    }

    const disableNextMonth = y > ty || (y === ty && m >= tm);
    const statLast = normDate8(ticket?.statLastDate || '');

    pop.innerHTML = `
      <div class="stub-cal-head">
        <div class="stub-cal-nav">
          <button type="button" data-nav="prevY" aria-label="上一年">«</button>
          <button type="button" data-nav="prevM" aria-label="上个月">‹</button>
        </div>
        <div class="stub-cal-ym">${y} 年 ${m + 1} 月</div>
        <div class="stub-cal-nav">
          <button type="button" data-nav="nextM" aria-label="下个月"${disableNextMonth ? ' disabled' : ''}>›</button>
          <button type="button" data-nav="nextY" aria-label="下一年"${y >= ty ? ' disabled' : ''}>»</button>
        </div>
      </div>
      <div class="stub-cal-week"><span>一</span><span>二</span><span>三</span><span>四</span><span>五</span><span>六</span><span>日</span></div>
      <div class="stub-cal-days">${cells.join('')}</div>
      <div class="stub-cal-foot">
        <button type="button" class="stub-cal-quick" data-quick="clear">清空</button>
        ${statLast ? `<button type="button" class="stub-cal-quick" data-quick="last">末读日</button>` : ''}
        <button type="button" class="stub-cal-quick" data-quick="today">今天</button>
      </div>`;

    pop.querySelectorAll('[data-nav]').forEach(btn => {
      btn.addEventListener('click', e => {
        e.stopPropagation();
        const act = btn.getAttribute('data-nav');
        if (act === 'prevY') state.detail.calYear = Math.max(1990, y - 1);
        else if (act === 'nextY') state.detail.calYear = Math.min(ty, y + 1);
        else if (act === 'prevM') {
          if (m === 0) { state.detail.calYear = Math.max(1990, y - 1); state.detail.calMonth = 11; }
          else state.detail.calMonth = m - 1;
        } else if (act === 'nextM') {
          if (m === 11) { state.detail.calYear = y + 1; state.detail.calMonth = 0; }
          else state.detail.calMonth = m + 1;
        }
        if (state.detail.calYear > ty || (state.detail.calYear === ty && state.detail.calMonth > tm)) {
          state.detail.calYear = ty;
          state.detail.calMonth = tm;
        }
        renderStubCalendar();
      });
    });

    pop.querySelectorAll('.stub-cal-day[data-d8]').forEach(btn => {
      btn.addEventListener('click', e => {
        e.stopPropagation();
        if (btn.disabled) return;
        setDetailFinishedDate(btn.getAttribute('data-d8') || '');
        closeStubCalendarPopover();
      });
    });

    pop.querySelectorAll('[data-quick]').forEach(btn => {
      btn.addEventListener('click', e => {
        e.stopPropagation();
        const q = btn.getAttribute('data-quick');
        if (q === 'today') setDetailFinishedDate(today);
        else if (q === 'last' && statLast) setDetailFinishedDate(statLast);
        else if (q === 'clear') setDetailFinishedDate('');
        closeStubCalendarPopover();
      });
    });
  }

  function toggleStubCalendar(e) {
    if (e) e.stopPropagation();
    if (state.detail.calOpen) {
      closeStubCalendarPopover();
      return;
    }
    const sel = normDate8(state.detail.draft?.finishedDate || '') || todayCompact();
    state.detail.calYear = Number(sel.slice(0, 4));
    state.detail.calMonth = Number(sel.slice(4, 6)) - 1;
    state.detail.calOpen = true;
    renderStubCalendar();
    const pop = document.getElementById('stubCalPop');
    const btn = document.getElementById('stubDateBtn');
    if (pop) pop.classList.add('is-open');
    if (btn) btn.setAttribute('aria-expanded', 'true');
  }

  function setDetailFinishedDate(d8) {
    if (!state.detail.draft) return;
    state.detail.draft.finishedDate = normDate8(d8);
    const lbl = document.getElementById('stubDateLabel');
    if (lbl) lbl.textContent = fmtDateDot(state.detail.draft.finishedDate);
    refreshDetailPreview();
  }

  /* === Detail & Live Editor Modal Controller === */
  function refreshDetailPreview() {
    const stage = document.getElementById('stubDetailStage');
    const t = state.detail.ticket;
    const d = state.detail.draft;
    if (!stage || !t || !d) return;
    const merged = Object.assign({}, t, {
      rating: d.rating,
      finishedDate: d.finishedDate,
      note: d.note.trim(),
      quote: d.quote.trim(),
    });
    const pal = getTicketPalette(merged);
    stage.style.setProperty('--stage-glow', pal.glow);
    stage.innerHTML = `<div class="vt-wrap vt-lg" data-book-id="${htmlEsc(merged.bookId)}" style="${styleStringForPalette(pal)}">${renderTicketInnerHtml(merged, { large: true })}</div>`;
    bindCoverColorExtraction(stage, newPal => {
      stage.style.setProperty('--stage-glow', newPal.glow);
    });
  }

  function renderDetailStars() {
    const row = document.getElementById('stubDetailStars');
    if (!row || !state.detail.draft) return;
    const r = state.detail.draft.rating;
    row.querySelectorAll('.stub-star-btn').forEach(btn => {
      const v = Number(btn.getAttribute('data-star') || 0);
      btn.classList.toggle('is-on', v <= r);
      btn.setAttribute('aria-pressed', String(v <= r));
    });
  }

  function renderDetailQuoteChips() {
    const wrap = document.getElementById('stubQuoteWrap');
    const box = document.getElementById('stubQuoteChips');
    if (!wrap || !box || !state.detail.draft) return;
    const quotes = state.detail.quotes || [];
    const cur = state.detail.draft.quote || '';

    if (state.detail.quotesLoading) {
      wrap.hidden = false;
      box.innerHTML = '<span class="stub-field-count">加载本书划线中…</span>';
      return;
    }
    if (!quotes.length && !cur) {
      wrap.hidden = true;
      return;
    }
    wrap.hidden = false;
    const list = quotes.slice();
    if (cur && !list.includes(cur)) list.unshift(cur);

    const chips = [
      `<button type="button" class="stub-qchip${!cur ? ' is-active' : ''}" data-qidx="-1">不显示摘录</button>`
    ].concat(list.map((q, idx) =>
      `<button type="button" class="stub-qchip${q === cur ? ' is-active' : ''}" data-qidx="${idx}" title="${htmlEsc(q)}">${htmlEsc(q)}</button>`
    ));
    box.innerHTML = chips.join('');
    box.querySelectorAll('.stub-qchip').forEach(btn => {
      btn.addEventListener('click', () => {
        const idx = Number(btn.getAttribute('data-qidx'));
        state.detail.draft.quote = idx < 0 ? '' : list[idx];
        renderDetailQuoteChips();
        refreshDetailPreview();
      });
    });
  }

  async function loadQuotesForBook(bookId) {
    state.detail.quotes = [];
    state.detail.quotesLoading = true;
    renderDetailQuoteChips();
    try {
      const r = await fetch(`/api/shelf/annotations?id=${encodeURIComponent(bookId)}`, { cache: 'no-store' });
      const d = await r.json().catch(() => null);
      if (state.detail.ticket?.bookId !== bookId) return;
      const items = Array.isArray(d?.items) ? d.items : (Array.isArray(d?.annotations) ? d.annotations : []);
      const seen = new Set();
      const quotes = [];
      for (const it of items) {
        const raw = String(it?.selectedText || it?.quote || it?.content || it?.note || '').trim().replace(/\s+/g, ' ');
        if (!raw || raw.length < 4) continue;
        const clipped = raw.length > 240 ? raw.slice(0, 239) + '…' : raw;
        if (!seen.has(clipped)) {
          seen.add(clipped);
          quotes.push(clipped);
          if (quotes.length >= 20) break;
        }
      }
      state.detail.quotes = quotes;
    } catch {
      state.detail.quotes = [];
    } finally {
      if (state.detail.ticket?.bookId === bookId) {
        state.detail.quotesLoading = false;
        renderDetailQuoteChips();
      }
    }
  }

  function syncDetailNoteCounter() {
    const inp = document.getElementById('stubNoteInput');
    const cnt = document.getElementById('stubNoteCount');
    if (inp && cnt) cnt.textContent = `${Array.from(inp.value).length}/120`;
  }

  function openStubDetailModal(bookId) {
    const t = state.ticketsById[bookId];
    if (!t) return;
    closeStubCalendarPopover();
    state.detail.ticket = t;
    state.detail.draft = {
      rating: t.rating || 0,
      finishedDate: normDate8(t.finishedDate),
      note: t.note || '',
      quote: t.quote || '',
    };
    state.detail.quotes = [];
    state.detail.quotesLoading = false;

    const titleEl = document.getElementById('stubDetailTitle');
    if (titleEl) titleEl.textContent = t.archived ? '已归档票根' : '票根详情与编辑';
    const dateLbl = document.getElementById('stubDateLabel');
    if (dateLbl) dateLbl.textContent = fmtDateDot(state.detail.draft.finishedDate);
    const noteInp = document.getElementById('stubNoteInput');
    if (noteInp) noteInp.value = state.detail.draft.note;
    syncDetailNoteCounter();
    renderDetailStars();
    refreshDetailPreview();

    const delWrap = document.getElementById('stubDetailDangerRow');
    const delBtn = document.getElementById('stubDetailDeleteBtn');
    if (delWrap && delBtn) {
      if (t.archived) {
        delWrap.hidden = false;
        delBtn.textContent = '删除归档票根';
      } else if (t.hasSavedStub) {
        delWrap.hidden = false;
        delBtn.textContent = '重置自定义编辑';
      } else {
        delWrap.hidden = true;
      }
    }

    openModal('stubDetailModal');
    if (!t.archived) loadQuotesForBook(t.bookId);
    else renderDetailQuoteChips();
  }

  async function persistStub(payload) {
    const r = await fetch('/api/reading-stubs', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    });
    if (r.status === 401) { if (typeof showAuthGate === 'function') showAuthGate(); return null; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok) throw new Error(d.error || '保存票根失败');
    if (d.item && d.item.bookId) {
      state.stubsById[d.item.bookId] = d.item;
      const idx = state.stubs.findIndex(x => x.bookId === d.item.bookId);
      if (idx >= 0) state.stubs[idx] = d.item;
      else state.stubs.push(d.item);
    }
    buildTicketList();
    return d.item;
  }

  async function saveStubDetail() {
    const t = state.detail.ticket;
    const d = state.detail.draft;
    if (!t || !d || state.detail.saving) return;
    state.detail.saving = true;
    const btn = document.getElementById('stubDetailSaveBtn');
    if (btn) btn.disabled = true;
    try {
      const pal = getTicketPalette(t);
      const saved = await persistStub({
        bookId: t.bookId,
        name: t.name,
        author: t.author,
        coverFile: t.coverFile,
        finishedDate: d.finishedDate,
        firstDate: t.firstDate,
        totalSec: t.totalSec,
        activeDays: t.activeDays,
        annotationsCount: t.annotationsCount,
        rating: d.rating,
        note: d.note.trim(),
        quote: d.quote.trim(),
        color: pal.base || '',
      });
      if (!saved) return;
      state.detail.ticket = state.ticketsById[t.bookId] || t;
      renderWall();
      const delWrap = document.getElementById('stubDetailDangerRow');
      const delBtn = document.getElementById('stubDetailDeleteBtn');
      if (delWrap && delBtn) {
        delWrap.hidden = false;
        delBtn.textContent = state.detail.ticket.archived ? '删除归档票根' : '重置自定义编辑';
      }
      if (typeof toast === 'function') toast('已保存纪念票根', 'ok');
    } catch (e) {
      if (typeof toast === 'function') toast(e.message || '保存票根失败', 'err');
    } finally {
      state.detail.saving = false;
      if (btn) btn.disabled = false;
    }
  }

  function confirmDeleteOrResetStub() {
    const t = state.detail.ticket;
    if (!t || typeof openConfirm !== 'function') return;
    const isArch = !!t.archived;
    openConfirm(
      isArch ? '删除归档票根' : '重置自定义编辑',
      isArch
        ? `确定永久删除《${t.name}》的归档纪念票根吗？原书早已移出书架，删除后无法恢复。`
        : `确定清除《${t.name}》的评分、短评、摘录和自定义完读日期吗？书籍仍保留在书架已读完中。`,
      isArch ? '删除' : '重置',
      true,
      async () => {
        try {
          const r = await fetch(`/api/reading-stubs?id=${encodeURIComponent(t.bookId)}`, { method: 'DELETE' });
          if (r.status === 401) { if (typeof showAuthGate === 'function') showAuthGate(); return; }
          const d = await r.json().catch(() => ({}));
          if (!r.ok || !d.ok) throw new Error(d.error || '操作失败');
          delete state.stubsById[t.bookId];
          state.stubs = state.stubs.filter(x => x.bookId !== t.bookId);
          buildTicketList();
          renderWall();
          closeStubCalendarPopover();
          closeModal('stubDetailModal');
          if (typeof toast === 'function') toast(isArch ? '已删除归档票根' : '已重置票根编辑', 'ok');
        } catch (e) {
          if (typeof toast === 'function') toast(e.message || '操作失败', 'err');
        }
      }
    );
  }

  /* === Post-Finish Mint Ceremony (#stubMintModal) === */
  function refreshMintPreview(animateStamp) {
    const stage = document.getElementById('stubMintStage');
    const t = state.mint.ticket;
    if (!stage || !t) return;
    const merged = Object.assign({}, t, {
      rating: state.mint.rating,
      note: state.mint.note.trim(),
    });
    const pal = getTicketPalette(merged);
    stage.style.setProperty('--stage-glow', pal.glow);
    stage.innerHTML = `<div class="vt-wrap vt-lg${animateStamp ? ' is-minting' : ''}" data-book-id="${htmlEsc(merged.bookId)}" style="${styleStringForPalette(pal)}">${renderTicketInnerHtml(merged, { large: true })}</div>`;
    bindCoverColorExtraction(stage, newPal => {
      stage.style.setProperty('--stage-glow', newPal.glow);
    });
  }

  function renderMintStars() {
    const row = document.getElementById('stubMintStars');
    if (!row) return;
    row.querySelectorAll('.stub-star-btn').forEach(btn => {
      const v = Number(btn.getAttribute('data-star') || 0);
      btn.classList.toggle('is-on', v <= state.mint.rating);
      btn.setAttribute('aria-pressed', String(v <= state.mint.rating));
    });
  }

  async function openStubMintModal(bookId) {
    if (!bookId) return;
    await Promise.all([fetchStubsFromServer(), ensureShelfAndStatsLoaded()]);
    buildTicketList();
    const t = state.ticketsById[bookId];
    if (!t) {
      if (typeof toast === 'function') toast('已标记为已读完', 'ok');
      return;
    }
    if (!t.finishedDate) t.finishedDate = todayCompact();
    state.mint.ticket = t;
    state.mint.rating = t.rating || 0;
    state.mint.note = t.note || '';

    const noteInp = document.getElementById('stubMintNoteInput');
    if (noteInp) noteInp.value = state.mint.note;
    renderMintStars();
    refreshMintPreview(false);
    openModal('stubMintModal');
    requestAnimationFrame(() => {
      const wrap = document.querySelector('#stubMintStage .vt-wrap');
      if (wrap) {
        wrap.classList.remove('is-minting');
        wrap.getBoundingClientRect();
        wrap.classList.add('is-minting');
      }
    });
  }

  async function commitMintStub() {
    const t = state.mint.ticket;
    if (!t || state.mint.saving) return;
    state.mint.saving = true;
    const btn = document.getElementById('stubMintCommitBtn');
    if (btn) btn.disabled = true;
    try {
      const pal = getTicketPalette(t);
      await persistStub({
        bookId: t.bookId,
        name: t.name,
        author: t.author,
        coverFile: t.coverFile,
        finishedDate: normDate8(t.finishedDate) || todayCompact(),
        firstDate: t.firstDate,
        totalSec: t.totalSec,
        activeDays: t.activeDays,
        annotationsCount: t.annotationsCount,
        rating: state.mint.rating,
        note: state.mint.note.trim(),
        quote: t.quote || '',
        color: pal.base || '',
      });
      closeModal('stubMintModal');
      if (document.getElementById('stubWallModal')?.classList.contains('is-visible')) renderWall();
      if (typeof toast === 'function') toast('纪念票根已盖章入墙', 'ok');
    } catch (e) {
      if (typeof toast === 'function') toast(e.message || '保存票根失败', 'err');
    } finally {
      state.mint.saving = false;
      if (btn) btn.disabled = false;
    }
  }

  /* === High-DPI Canvas PNG Exporter === */
  function roundRectPath(ctx, x, y, w, h, r) {
    const rad = Math.min(r, w / 2, h / 2);
    ctx.beginPath();
    ctx.moveTo(x + rad, y);
    ctx.arcTo(x + w, y, x + w, y + h, rad);
    ctx.arcTo(x + w, y + h, x, y + h, rad);
    ctx.arcTo(x, y + h, x, y, rad);
    ctx.arcTo(x, y, x + w, y, rad);
    ctx.closePath();
  }

  function wrapLines(ctx, text, maxW, maxLines) {
    const s = String(text || '').replace(/\r/g, '').trim();
    if (!s) return [];
    const out = [];
    const paras = s.split('\n');
    for (const p of paras) {
      let line = '';
      for (const ch of Array.from(p)) {
        const test = line + ch;
        if (ctx.measureText(test).width > maxW && line) {
          out.push(line);
          line = ch;
          if (out.length >= maxLines) {
            out[out.length - 1] = out[out.length - 1].slice(0, -1) + '…';
            return out;
          }
        } else {
          line = test;
        }
      }
      if (line) {
        out.push(line);
        if (out.length >= maxLines) return out;
      }
    }
    return out;
  }

  function drawTicketToCanvas(targetCtx, t, img, dx, dy, w, h) {
    const scale = w / 288;
    const off = document.createElement('canvas');
    off.width = Math.round(w);
    off.height = Math.round(h);
    const ctx = off.getContext('2d');

    const pal = img ? (extractPaletteFromImage(img, t.coverFile) || getTicketPalette(t)) : getTicketPalette(t);
    const radius = 18 * scale;
    const stubH = 78 * scale;
    const notchY = h - stubH;
    const notchR = 11 * scale;
    const artH = Math.round(w * 0.90);

    // Clip whole ticket rounded body
    ctx.save();
    roundRectPath(ctx, 0, 0, w, h, radius);
    ctx.clip();

    // Base fill
    ctx.fillStyle = pal.base;
    ctx.fillRect(0, 0, w, h);

    // Cover image or Morandi gradient art
    if (img && img.naturalWidth && img.naturalHeight) {
      const nw = img.naturalWidth, nh = img.naturalHeight;
      const srcRatio = nw / nh, dstRatio = w / artH;
      let sx = 0, sy = 0, sw = nw, sh = nh;
      if (srcRatio > dstRatio) { sw = nh * dstRatio; sx = (nw - sw) / 2; }
      else { sh = nw / dstRatio; sy = Math.min(nh - sh, (nh - sh) * 0.30); }
      ctx.drawImage(img, sx, sy, sw, sh, 0, 0, w, artH);
    } else {
      const bg = ctx.createRadialGradient(w * 0.5, artH * 0.34, w * 0.05, w * 0.5, artH * 0.34, w * 0.78);
      bg.addColorStop(0, pal.gradA || pal.base);
      bg.addColorStop(1, pal.gradB || pal.stub);
      ctx.fillStyle = bg;
      ctx.fillRect(0, 0, w, artH);
      ctx.save();
      ctx.strokeStyle = 'rgba(255,248,232,0.28)';
      ctx.lineWidth = 1.6 * scale;
      ctx.beginPath();
      ctx.arc(w / 2, artH * 0.44, 42 * scale, 0, Math.PI * 2);
      ctx.stroke();
      ctx.setLineDash([4 * scale, 5 * scale]);
      ctx.beginPath();
      ctx.arc(w / 2, artH * 0.44, 58 * scale, 0, Math.PI * 2);
      ctx.stroke();
      ctx.restore();
    }

    // Multi-stop cover dissolve into dominant ticket hue
    const rgb = pal.rgb;
    const dissolve = ctx.createLinearGradient(0, 0, 0, artH + 4 * scale);
    dissolve.addColorStop(0, 'rgba(0,0,0,0.30)');
    dissolve.addColorStop(0.22, 'rgba(0,0,0,0.03)');
    dissolve.addColorStop(0.38, `rgba(${rgb},0)`);
    dissolve.addColorStop(0.58, `rgba(${rgb},0.30)`);
    dissolve.addColorStop(0.79, `rgba(${rgb},0.78)`);
    dissolve.addColorStop(0.96, `rgb(${rgb})`);
    dissolve.addColorStop(1, `rgb(${rgb})`);
    ctx.fillStyle = dissolve;
    ctx.fillRect(0, 0, w, artH + 4 * scale);

    // Top frosted pills
    const drawPill = (text, px, py, rightAlign, archived) => {
      ctx.font = `600 ${10.5 * scale}px ${STUB_MONO}`;
      const tw = ctx.measureText(text).width;
      const pw = tw + 16 * scale, ph = 20 * scale;
      const x0 = rightAlign ? px - pw : px;
      ctx.fillStyle = archived ? 'rgba(126,34,42,0.82)' : 'rgba(12,16,22,0.44)';
      roundRectPath(ctx, x0, py, pw, ph, ph / 2);
      ctx.fill();
      ctx.strokeStyle = archived ? 'rgba(255,198,198,0.45)' : 'rgba(255,255,255,0.22)';
      ctx.lineWidth = Math.max(1, scale * 0.8);
      ctx.stroke();
      ctx.fillStyle = archived ? '#ffe8e8' : 'rgba(255,250,240,0.95)';
      ctx.textBaseline = 'middle';
      ctx.textAlign = 'center';
      ctx.fillText(text, x0 + pw / 2, py + ph / 2 + 0.5 * scale);
    };
    drawPill(fmtNo(t.seq), 12 * scale, 12 * scale, false, false);
    drawPill(t.archived ? '已归档' : fmtYearMonth(t.finishedDate), w - 12 * scale, 12 * scale, true, !!t.archived);

    // Editorial body block
    const padX = 16 * scale;
    const innerW = w - padX * 2;
    let cy = artH - 18 * scale;

    ctx.textAlign = 'left';
    ctx.textBaseline = 'top';
    ctx.font = `700 ${19 * scale}px ${STUB_SERIF}`;
    ctx.fillStyle = '#fbf7ef';
    const titleLines = wrapLines(ctx, t.name, innerW, 2);
    for (const line of titleLines) {
      ctx.fillText(line, padX, cy);
      cy += 24 * scale;
    }
    cy += 3 * scale;

    // Author + warm foil stars
    const r = clamp(Math.round(Number(t.rating || 0)), 0, 5);
    const starsW = r > 0 ? 64 * scale : 0;
    ctx.font = `500 ${12 * scale}px ${STUB_SANS}`;
    ctx.fillStyle = 'rgba(248,242,232,0.74)';
    const authLine = wrapLines(ctx, t.author || '佚名', innerW - starsW, 1)[0] || '';
    ctx.fillText(authLine, padX, cy);
    if (r > 0) {
      ctx.textAlign = 'right';
      ctx.font = `${12.5 * scale}px ${STUB_SANS}`;
      for (let i = 5; i >= 1; i--) {
        ctx.fillStyle = i <= r ? pal.foil : 'rgba(248,242,232,0.28)';
        ctx.fillText('★', w - padX - (5 - i) * 12.5 * scale, cy - 0.5 * scale);
      }
      ctx.textAlign = 'left';
    }
    cy += 18 * scale;

    // Tabular metrics
    ctx.font = `400 ${11 * scale}px ${STUB_SANS}`;
    ctx.fillStyle = 'rgba(248,242,232,0.62)';
    ctx.fillText(metricsLine(t, true), padX, cy);
    cy += 19 * scale;

    // Review note
    const maxBodyBottom = notchY - 10 * scale;
    if (t.note && cy + 16 * scale < maxBodyBottom) {
      ctx.font = `400 ${12 * scale}px ${STUB_SANS}`;
      const noteLines = wrapLines(ctx, t.note, innerW - 10 * scale, 2);
      const nh = noteLines.length * 17.5 * scale;
      ctx.fillStyle = 'rgba(255,244,222,0.34)';
      ctx.fillRect(padX, cy + 2 * scale, 1.8 * scale, nh - 3 * scale);
      ctx.fillStyle = 'rgba(251,247,239,0.88)';
      for (const nl of noteLines) {
        ctx.fillText(nl, padX + 9 * scale, cy);
        cy += 17.5 * scale;
      }
      cy += 6 * scale;
    }

    // Optional highlight quote box
    if (t.quote && cy + 32 * scale < maxBodyBottom) {
      ctx.font = `400 ${11 * scale}px ${STUB_SERIF}`;
      const qLines = wrapLines(ctx, `“${t.quote}”`, innerW - 18 * scale, 2);
      const qh = qLines.length * 16.5 * scale + 14 * scale;
      if (cy + qh <= maxBodyBottom) {
        ctx.fillStyle = 'rgba(255,255,255,0.08)';
        roundRectPath(ctx, padX, cy, innerW, qh, 9 * scale);
        ctx.fill();
        ctx.strokeStyle = 'rgba(255,248,232,0.16)';
        ctx.lineWidth = Math.max(1, scale * 0.8);
        ctx.stroke();
        ctx.fillStyle = 'rgba(251,247,239,0.92)';
        let qy = cy + 7 * scale;
        for (const ql of qLines) {
          ctx.fillText(ql, padX + 9 * scale, qy);
          qy += 16.5 * scale;
        }
      }
    }

    // Deeper tonal lower tear-off stub
    ctx.fillStyle = pal.stub;
    ctx.fillRect(0, notchY, w, stubH);

    // Horizontal dashed perforation
    ctx.save();
    ctx.strokeStyle = 'rgba(255,248,232,0.28)';
    ctx.lineWidth = Math.max(1, scale);
    ctx.setLineDash([5 * scale, 4 * scale]);
    ctx.beginPath();
    ctx.moveTo(14 * scale, notchY);
    ctx.lineTo(w - 14 * scale, notchY);
    ctx.stroke();
    ctx.restore();

    // Stub left: date + active days + barcode
    ctx.textAlign = 'left';
    ctx.textBaseline = 'top';
    ctx.font = `600 ${12 * scale}px ${STUB_MONO}`;
    ctx.fillStyle = '#fbf7ef';
    ctx.fillText(fmtDateDot(t.finishedDate), padX, notchY + 13 * scale);

    ctx.font = `400 ${10 * scale}px ${STUB_SANS}`;
    ctx.fillStyle = 'rgba(248,242,232,0.58)';
    const subTxt = t.activeDays > 0 ? `在读 ${t.activeDays} 天` : (t.archived ? '原书已移出书架' : '纪念存根');
    ctx.fillText(subTxt, padX, notchY + 30 * scale);

    // Barcode
    let bh = hashStr(t.bookId || t.name) || 1234567;
    let bx = padX;
    const by = notchY + 48 * scale;
    const maxBx = padX + 100 * scale;
    ctx.fillStyle = 'rgba(251,247,239,0.58)';
    while (bx < maxBx) {
      bh = Math.imul(bh ^ (bh >>> 15), 2246822507) >>> 0;
      const bw = ((bh % 3) + 1) * scale;
      const gap = (((bh >>> 4) % 2) + 1) * scale;
      if (bx + bw <= maxBx) ctx.fillRect(bx, by, bw, 16 * scale);
      bx += bw + gap;
    }

    // Tilted circular foil seal
    ctx.save();
    ctx.translate(w - padX - 26 * scale, notchY + stubH / 2 + 1 * scale);
    ctx.rotate(-11 * Math.PI / 180);
    const sr = 25 * scale;
    ctx.fillStyle = 'rgba(255,245,222,0.06)';
    ctx.beginPath(); ctx.arc(0, 0, sr, 0, Math.PI * 2); ctx.fill();
    ctx.strokeStyle = pal.foil;
    ctx.lineWidth = 1.6 * scale;
    ctx.stroke();
    ctx.strokeStyle = 'rgba(255,240,200,0.45)';
    ctx.lineWidth = 0.85 * scale;
    ctx.beginPath(); ctx.arc(0, 0, sr - 3.6 * scale, 0, Math.PI * 2); ctx.stroke();
    ctx.fillStyle = pal.foil;
    ctx.textAlign = 'center';
    ctx.textBaseline = 'middle';
    ctx.font = `700 ${9.5 * scale}px ${STUB_SANS}`;
    ctx.fillText('已读完', 0, -7 * scale);
    ctx.font = `600 ${7.5 * scale}px ${STUB_MONO}`;
    ctx.fillText(fmtSealYM(t.finishedDate), 0, 4 * scale);
    ctx.font = `500 ${6.2 * scale}px ${STUB_SANS}`;
    ctx.globalAlpha = 0.78;
    ctx.fillText(getSealNickname(), 0, 12.5 * scale);
    ctx.restore();

    // Inner delicate border
    roundRectPath(ctx, 0.5 * scale, 0.5 * scale, w - scale, h - scale, radius);
    ctx.strokeStyle = 'rgba(255,248,232,0.14)';
    ctx.lineWidth = Math.max(1, scale * 0.9);
    ctx.stroke();

    ctx.restore();

    // Punch TRUE transparent left & right semicircular notches
    ctx.save();
    ctx.globalCompositeOperation = 'destination-out';
    ctx.fillStyle = '#000';
    ctx.beginPath(); ctx.arc(0, notchY, notchR, 0, Math.PI * 2); ctx.fill();
    ctx.beginPath(); ctx.arc(w, notchY, notchR, 0, Math.PI * 2); ctx.fill();
    ctx.restore();

    // Composite onto target canvas with ambient shadow
    targetCtx.save();
    targetCtx.shadowColor = 'rgba(0,0,0,0.34)';
    targetCtx.shadowBlur = 32 * scale;
    targetCtx.shadowOffsetY = 16 * scale;
    targetCtx.drawImage(off, dx, dy);
    targetCtx.restore();
  }

  async function openExportSingleTicket() {
    const t = state.detail.ticket;
    const d = state.detail.draft;
    if (!t || !d) return;
    const merged = Object.assign({}, t, {
      rating: d.rating,
      finishedDate: d.finishedDate,
      note: d.note.trim(),
      quote: d.quote.trim(),
    });
    const canvas = document.getElementById('stubExportCanvas');
    if (!canvas) return;

    const img = merged.coverFile ? await loadCoverImage(merged.coverFile) : null;
    const pal = img ? (extractPaletteFromImage(img, merged.coverFile) || getTicketPalette(merged)) : getTicketPalette(merged);

    const W = 760, H = 1160;
    canvas.width = W;
    canvas.height = H;
    const ctx = canvas.getContext('2d');

    // Soft book-color ambient gallery backdrop
    const bg = ctx.createLinearGradient(0, 0, 0, H);
    bg.addColorStop(0, '#f4f1ec');
    bg.addColorStop(1, '#e8e2d8');
    ctx.fillStyle = bg;
    ctx.fillRect(0, 0, W, H);

    const aura = ctx.createRadialGradient(W / 2, H * 0.48, 60, W / 2, H * 0.48, 460);
    aura.addColorStop(0, pal.glow);
    aura.addColorStop(1, 'rgba(0,0,0,0)');
    ctx.fillStyle = aura;
    ctx.fillRect(0, 0, W, H);

    const tw = 560, th = 930;
    drawTicketToCanvas(ctx, merged, img, (W - tw) / 2, (H - th) / 2 - 12, tw, th);

    // Subtle footer watermark
    ctx.fillStyle = 'rgba(36,30,24,0.42)';
    ctx.textAlign = 'center';
    ctx.textBaseline = 'middle';
    ctx.font = `500 20px ${STUB_MONO}`;
    ctx.fillText('LEGADOBOX · 完读纪念票根', W / 2, H - 56);

    const safe = merged.name.replace(/[\\/:*?"<>|\s]+/g, '-').slice(0, 24) || 'ticket';
    state.exportCtx = { fileName: `legadobox-stub-${safe}.png`, title: `《${merged.name}》完读票根` };
    const titleEl = document.getElementById('stubExportTitle');
    if (titleEl) titleEl.textContent = '高清票根预览';
    openModal('stubExportModal');
  }

  async function openExportWallPoster() {
    const list = getFilteredAndSortedTickets();
    if (!list.length) return;
    const canvas = document.getElementById('stubExportCanvas');
    if (!canvas) return;

    const shown = list.slice(0, 8);
    const imgs = await Promise.all(shown.map(t => (t.coverFile ? loadCoverImage(t.coverFile) : Promise.resolve(null))));

    const W = 1080;
    const padX = 64, gapX = 44, gapY = 46;
    const colW = (W - padX * 2 - gapX) / 2;
    const cardH = Math.round(colW * 1.62);
    const rows = Math.ceil(shown.length / 2);
    const headH = 190;
    const footH = list.length > shown.length ? 130 : 96;
    const H = headH + rows * cardH + (rows - 1) * gapY + footH;

    canvas.width = W;
    canvas.height = H;
    const ctx = canvas.getContext('2d');

    const dark = document.documentElement.getAttribute('data-theme') === 'dark';
    ctx.fillStyle = dark ? '#111419' : '#f4f1eb';
    ctx.fillRect(0, 0, W, H);

    // Header
    ctx.fillStyle = dark ? '#f3efe6' : '#1b1712';
    ctx.textAlign = 'left';
    ctx.textBaseline = 'top';
    ctx.font = `700 46px ${STUB_SERIF}`;
    const yearLabel = state.yearFilter === 'all' ? '完读纪念票根墙' : (state.yearFilter === 'none' ? '未记日期票根' : `${state.yearFilter} 完读票根墙`);
    ctx.fillText(yearLabel, padX, 58);

    const totalSec = list.reduce((a, b) => a + (b.totalSec || 0), 0);
    const subParts = [`共 ${list.length} 本`];
    if (totalSec > 0) subParts.push(`累计 ${fmtShortDuration(totalSec)}`);
    ctx.font = `500 24px ${STUB_SANS}`;
    ctx.fillStyle = dark ? 'rgba(243,239,230,0.58)' : 'rgba(27,23,18,0.56)';
    ctx.fillText(subParts.join(' · '), padX, 122);

    // Subtle divider
    ctx.strokeStyle = dark ? 'rgba(255,255,255,0.12)' : 'rgba(27,23,18,0.10)';
    ctx.lineWidth = 2;
    ctx.beginPath(); ctx.moveTo(padX, 166); ctx.lineTo(W - padX, 166); ctx.stroke();

    // Draw 2-col ticket gallery
    shown.forEach((t, i) => {
      const col = i % 2;
      const row = Math.floor(i / 2);
      const x = padX + col * (colW + gapX);
      const y = headH + row * (cardH + gapY);
      drawTicketToCanvas(ctx, t, imgs[i], x, y, colW, cardH);
    });

    // Footer
    ctx.textAlign = 'center';
    ctx.textBaseline = 'middle';
    if (list.length > shown.length) {
      ctx.font = `600 22px ${STUB_SANS}`;
      ctx.fillStyle = dark ? 'rgba(243,239,230,0.68)' : 'rgba(27,23,18,0.62)';
      ctx.fillText(`其余 ${list.length - shown.length} 张票根已收于 LegadoBox`, W / 2, H - 82);
    }
    ctx.font = `500 20px ${STUB_MONO}`;
    ctx.fillStyle = dark ? 'rgba(243,239,230,0.38)' : 'rgba(27,23,18,0.38)';
    ctx.fillText('LEGADOBOX · READING ARCHIVE', W / 2, H - 40);

    state.exportCtx = {
      fileName: `legadobox-stub-wall-${state.yearFilter}.png`,
      title: yearLabel,
    };
    const titleEl = document.getElementById('stubExportTitle');
    if (titleEl) titleEl.textContent = '票根墙长图预览';
    openModal('stubExportModal');
  }

  function downloadExportCanvas(canvas, fileName, okMsg) {
    canvas.toBlob(blob => {
      if (!blob) {
        if (typeof toast === 'function') toast('图片导出失败', 'err');
        return;
      }
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = fileName;
      document.body.appendChild(a);
      a.click();
      a.remove();
      setTimeout(() => URL.revokeObjectURL(url), 1500);
      if (typeof toast === 'function') toast(okMsg, 'ok');
    }, 'image/png');
  }

  function saveStubExportPng() {
    const canvas = document.getElementById('stubExportCanvas');
    if (!canvas) return;
    const bridge = (typeof window !== 'undefined') ? window.LegadoCompanion : null;
    if (bridge?.saveDownloadedDataUrl) {
      try {
        bridge.saveDownloadedDataUrl(canvas.toDataURL('image/png'), state.exportCtx.fileName, 'image/png');
        closeModal('stubExportModal');
      } catch {
        if (typeof toast === 'function') toast('图片导出失败', 'err');
      }
      return;
    }
    downloadExportCanvas(canvas, state.exportCtx.fileName, '已保存高清票根图片');
  }

  async function shareStubExportPng() {
    const canvas = document.getElementById('stubExportCanvas');
    if (!canvas) return;
    const bridge = (typeof window !== 'undefined') ? window.LegadoCompanion : null;
    if (bridge?.shareImageDataUrl) {
      try {
        bridge.shareImageDataUrl(canvas.toDataURL('image/png'), state.exportCtx.fileName, 'image/png');
      } catch {
        if (typeof toast === 'function') toast('分享失败', 'err');
      }
      return;
    }
    if (typeof navigator !== 'undefined' && typeof navigator.share === 'function' && typeof File === 'function') {
      const blob = await new Promise(resolve => canvas.toBlob(resolve, 'image/png'));
      if (blob) {
        const file = new File([blob], state.exportCtx.fileName, { type: 'image/png' });
        if (!navigator.canShare || navigator.canShare({ files: [file] })) {
          try {
            await navigator.share({ files: [file], title: state.exportCtx.title });
            return;
          } catch (e) {
            if (e?.name === 'AbortError') return;
          }
        }
      }
    }
    downloadExportCanvas(canvas, state.exportCtx.fileName, '当前浏览器不支持直接分享，已保存图片');
  }

  /* === DOM Event Wiring === */
  function bindStarRow(rowId, onPick) {
    const row = document.getElementById(rowId);
    if (!row) return;
    row.querySelectorAll('.stub-star-btn').forEach(btn => {
      btn.addEventListener('click', () => {
        const v = Number(btn.getAttribute('data-star') || 0);
        btn.classList.remove('is-pop');
        btn.getBoundingClientRect();
        btn.classList.add('is-pop');
        onPick(v);
      });
    });
  }

  function wireEvents() {
    initSortDropdown();

    document.getElementById('stubJumpShelfBtn')?.addEventListener('click', () => {
      closeModal('stubWallModal');
      if (typeof openFinishedInShelf === 'function') openFinishedInShelf();
    });
    document.getElementById('stubExportWallBtn')?.addEventListener('click', openExportWallPoster);

    document.getElementById('stubDateBtn')?.addEventListener('click', toggleStubCalendar);
    bindStarRow('stubDetailStars', v => {
      if (!state.detail.draft) return;
      state.detail.draft.rating = state.detail.draft.rating === v ? 0 : v;
      renderDetailStars();
      refreshDetailPreview();
    });

    const noteInp = document.getElementById('stubNoteInput');
    if (noteInp) {
      noteInp.addEventListener('input', () => {
        if (!state.detail.draft) return;
        state.detail.draft.note = noteInp.value;
        syncDetailNoteCounter();
        refreshDetailPreview();
      });
    }

    document.getElementById('stubDetailSaveBtn')?.addEventListener('click', saveStubDetail);
    document.getElementById('stubDetailExportBtn')?.addEventListener('click', openExportSingleTicket);
    document.getElementById('stubDetailDeleteBtn')?.addEventListener('click', confirmDeleteOrResetStub);

    bindStarRow('stubMintStars', v => {
      state.mint.rating = state.mint.rating === v ? 0 : v;
      renderMintStars();
      refreshMintPreview(false);
    });
    const mintNote = document.getElementById('stubMintNoteInput');
    if (mintNote) {
      mintNote.addEventListener('input', () => {
        state.mint.note = mintNote.value;
        refreshMintPreview(false);
      });
    }
    document.getElementById('stubMintCommitBtn')?.addEventListener('click', commitMintStub);
    document.getElementById('stubMintWallBtn')?.addEventListener('click', () => {
      closeModal('stubMintModal');
      openStubWallModal();
    });

    document.getElementById('stubExportSaveBtn')?.addEventListener('click', saveStubExportPng);
    document.getElementById('stubExportShareBtn')?.addEventListener('click', shareStubExportPng);

    // Close custom calendar popover when clicking outside it
    document.addEventListener('click', e => {
      if (!state.detail.calOpen) return;
      const target = e.target;
      if (target instanceof Element && (target.closest('#stubCalPop') || target.closest('#stubDateBtn'))) return;
      closeStubCalendarPopover();
    });
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', wireEvents, { once: true });
  } else {
    wireEvents();
  }

  window.openStubWallModal = openStubWallModal;
  window.openStubDetailModal = openStubDetailModal;
  window.openStubMintModal = openStubMintModal;
  window.closeStubCalendarPopover = closeStubCalendarPopover;
  window.isStubCalendarOpen = isStubCalendarOpen;
})();
