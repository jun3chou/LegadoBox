/* One 1080px canvas for both the preview and the saved poster. */
const REPORT_PALETTE = {
  paper: '#f9faf6', ink: '#132f36', muted: '#607478', line: '#dce6df',
  accent: '#14766b', hm: ['#e6eeea', '#bbe0ce', '#73c4aa', '#339989', '#12605f']
};
const REPORT_SANS = 'system-ui, "PingFang SC", "Microsoft YaHei", sans-serif';
const REPORT_SERIF = '"Songti SC", "Noto Serif SC", "SimSun", Georgia, serif';
const _reportCoverCache = Object.create(null);
// Covers, quotes and the medal mask can finish loading in any order. Reuse the
// same dated ledger until the source snapshot changes.
let reportSummary;
let reportSelectedYear = '';
let showReportMedals = true;
try { showReportMedals = localStorage.getItem('kd_report_medals') !== 'off'; } catch {}

function ensureReportYearStyle() {
  if (document.getElementById('reportYearStyle')) return;
  const style = document.createElement('style');
  style.id = 'reportYearStyle';
  style.textContent = `
    .report-year-bar {
      display: flex; align-items: center; gap: 6px; overflow-x: auto;
      max-width: 100%; flex: 0 0 auto; scrollbar-width: none; padding: 1px 0;
    }
    .report-year-bar::-webkit-scrollbar { display: none; }
    .report-year-bar[hidden] { display: none; }
    .report-year-btn {
      appearance: none; -webkit-appearance: none; flex: 0 0 auto;
      border: 1px solid var(--border, #dce6df); background: transparent;
      color: var(--muted, #607478); border-radius: 999px;
      padding: 4px 10px; font-size: 12px; font-weight: 600;
      line-height: 1.3; cursor: pointer; white-space: nowrap;
    }
    .report-year-btn[aria-selected="true"] {
      background: #14766b; border-color: #14766b; color: #fff;
    }
  `;
  document.head.appendChild(style);
}

function getReportAvailableYears(rs, currentTodayStr) {
  const currentYr = currentTodayStr.slice(0, 4);
  const set = new Set();
  if (/^\d{4}$/.test(currentYr)) set.add(currentYr);
  if (rs && Array.isArray(rs.years)) {
    rs.years.forEach(y => {
      const ys = String(y?.year || '');
      if (/^\d{4}$/.test(ys) && Number(y?.sec || 0) > 0 && ys <= currentYr) set.add(ys);
    });
  }
  if (rs && Array.isArray(rs.daily)) {
    rs.daily.forEach(d => {
      const ds = String(d?.date || '').replaceAll('-', '');
      const ys = ds.slice(0, 4);
      if (/^\d{8}$/.test(ds) && Number(d?.sec || 0) > 0 && ys <= currentYr) set.add(ys);
    });
  }
  return Array.from(set).sort((a, b) => b.localeCompare(a));
}

function syncReportYearBar(years, activeYr) {
  const head = document.querySelector('#reportModal .report-modal-head');
  if (!head) return;
  ensureReportYearStyle();
  let bar = document.getElementById('reportYearBar');
  if (!bar) {
    bar = document.createElement('div');
    bar.className = 'report-year-bar';
    bar.id = 'reportYearBar';
    bar.setAttribute('role', 'tablist');
    bar.setAttribute('aria-label', '报告年份');
    head.insertAdjacentElement('afterend', bar);
  }
  if (!Array.isArray(years) || years.length <= 1) {
    bar.hidden = true;
    bar.textContent = '';
    return;
  }
  bar.hidden = false;
  const sig = years.join(',') + '|' + activeYr;
  if (bar.dataset.sig === sig) return;
  bar.dataset.sig = sig;
  bar.textContent = '';
  years.forEach(y => {
    const btn = document.createElement('button');
    btn.type = 'button';
    btn.className = 'report-year-btn';
    btn.dataset.reportYear = y;
    btn.setAttribute('role', 'tab');
    btn.setAttribute('aria-selected', y === activeYr ? 'true' : 'false');
    btn.textContent = y + ' 年';
    btn.onclick = () => {
      if (reportSelectedYear === y) return;
      reportSelectedYear = y;
      const preview = document.querySelector('.report-preview-wrap');
      if (preview) preview.scrollTop = 0;
      renderReadingReport();
    };
    bar.appendChild(btn);
  });
}

function buildReportSummaryInput(rs, yr, todayStr, isCurrentYear) {
  if (isCurrentYear) return rs;
  const input = { ...rs, today: todayStr };
  if (Array.isArray(rs.years) && Number.isSafeInteger(rs.totalSec)) {
    const yrNum = Number(yr);
    const dailyByYear = new Map();
    (Array.isArray(rs.daily) ? rs.daily : []).forEach(it => {
      const d = String(it?.date || '').replaceAll('-', '');
      if (/^\d{8}$/.test(d) && Number(it?.sec) > 0) {
        const y = Number(d.slice(0, 4));
        dailyByYear.set(y, (dailyByYear.get(y) || 0) + Number(it.sec));
      }
    });
    let futureExtra = 0;
    rs.years.forEach(y => {
      const yNum = Number(y?.year);
      const ySec = Number(y?.sec || 0);
      if (yNum > yrNum && ySec > 0) {
        futureExtra += Math.max(0, ySec - (dailyByYear.get(yNum) || 0));
      }
    });
    if (futureExtra > 0) {
      input.totalSec = Math.max(0, rs.totalSec - futureExtra);
    }
  }
  return input;
}

async function openReportModal() {
  if (!S.online) return;
  reportSummary = null;
  reportSelectedYear = '';
  openModal('reportModal');
  if (!S.readingStats && typeof loadReadingStats === 'function') {
    await loadReadingStats(true);
  }
  document.querySelector('.report-preview-wrap').scrollTop = 0;
  renderReadingReport();
  if (!S.reportQuotes.length) loadReportQuotes();
}

async function loadReportQuotes() {
  try {
    let hub = S.notesHub;
    if (!hub) {
      const r = await fetch('/api/annotations', { cache: 'no-store' });
      if (r.ok) {
        const d = await r.json();
        if (d && d.ok) {
          S.notesHub = d;
          hub = d;
        }
      }
    }
    if (hub && Array.isArray(hub.items)) {
      const list = [];
      hub.items.forEach(it => {
        if (it.kind === 'bookmark') return;
        const quote = (it.quote || '').trim();
        const note = (it.note || '').trim();
        if (quote.length >= 4 || note.length >= 4) {
          list.push({
            quote,
            note,
            bookName: it.bookName || it.bookId || ''
          });
        }
      });
      S.reportQuotes = list;
      S.reportQuoteIdx = 0;
      renderReadingReport();
    }
  } catch {}
}

function toggleReportMedals(show) {
  showReportMedals = show;
  try { localStorage.setItem('kd_report_medals', show ? 'on' : 'off'); } catch {}
  renderReadingReport();
  document.querySelector('.report-preview-wrap').scrollTop = 0;
}

function cycleReportQuote() {
  if (!S.reportQuotes.length) {
    toast('暂无可抽取的划线或笔记');
    return;
  }
  S.reportQuoteIdx = (S.reportQuoteIdx + 1) % S.reportQuotes.length;
  S.reportShowQuote = true;
  renderReadingReport();
  showReportExcerpt();
}

function toggleReportQuote() {
  S.reportShowQuote = !S.reportShowQuote;
  renderReadingReport();
  if (S.reportShowQuote) showReportExcerpt();
}

function showReportExcerpt() {
  const preview = document.querySelector('.report-preview-wrap');
  preview.scrollTop = preview.scrollHeight;
}

function roundRectPath(ctx, x, y, w, h, r) {
  const rad = Math.min(r, w / 2, h / 2);
  ctx.beginPath();
  ctx.moveTo(x + rad, y);
  ctx.lineTo(x + w - rad, y);
  ctx.quadraticCurveTo(x + w, y, x + w, y + rad);
  ctx.lineTo(x + w, y + h - rad);
  ctx.quadraticCurveTo(x + w, y + h, x + w - rad, y + h);
  ctx.lineTo(x + rad, y + h);
  ctx.quadraticCurveTo(x, y + h, x, y + h - rad);
  ctx.lineTo(x, y + rad);
  ctx.quadraticCurveTo(x, y, x + rad, y);
  ctx.closePath();
}

function fillRoundRect(ctx, x, y, w, h, r, fillStyle, strokeStyle) {
  roundRectPath(ctx, x, y, w, h, r);
  if (fillStyle) {
    ctx.fillStyle = fillStyle;
    ctx.fill();
  }
  if (strokeStyle) {
    ctx.strokeStyle = strokeStyle;
    ctx.lineWidth = 1.5;
    ctx.stroke();
  }
}

function wrapCanvasText(ctx, text, maxW, maxLines) {
  const chars = Array.from((text || '').replace(/\r?\n+/g, ' '));
  const lines = [];
  let line = '';
  for (let i = 0; i < chars.length; i++) {
    const ch = chars[i];
    const test = line + ch;
    if (ctx.measureText(test).width > maxW && line) {
      lines.push(line);
      line = ch;
      if (maxLines && lines.length >= maxLines) {
        if (i < chars.length) {
          let last = lines[lines.length - 1];
          while (last.length > 1 && ctx.measureText(last + '…').width > maxW) {
            last = last.slice(0, -1);
          }
          lines[lines.length - 1] = last + '…';
        }
        return lines;
      }
    } else {
      line = test;
    }
  }
  if (line) lines.push(line);
  return lines;
}

function layoutReportQuote(ctx, text, maxW, maxLines, serif) {
  for (const size of [40, 38, 36]) {
    ctx.font = `500 ${size}px ${serif}`;
    const lines = wrapCanvasText(ctx, text, maxW, maxLines);
    const lastLen = lines.length ? Array.from(lines[lines.length - 1]).length : 0;
    if (lines.length === 1 || lastLen > 3) {
      return { fontSize: size, lineHeight: Math.round(size * 1.44), lines };
    }
  }
  ctx.font = `500 38px ${serif}`;
  return { fontSize: 38, lineHeight: 55, lines: wrapCanvasText(ctx, text, maxW, maxLines) };
}

function getCoverImageCached(coverFile) {
  if (!coverFile) return null;
  const cached = _reportCoverCache[coverFile];
  if (cached) return cached.status === 'ok' ? cached.img : null;
  const img = new Image();
  img.crossOrigin = 'anonymous';
  _reportCoverCache[coverFile] = { status: 'loading', img };
  img.onload = () => {
    _reportCoverCache[coverFile].status = 'ok';
    if (document.getElementById('reportModal')?.classList.contains('is-open')) {
      renderReadingReport();
    }
  };
  img.onerror = () => {
    _reportCoverCache[coverFile].status = 'err';
  };
  img.src = '/api/shelf/cover?file=' + encodeURIComponent(coverFile);
  return null;
}

function drawRule(ctx, x1, y, x2, color, width = 1.5) {
  ctx.beginPath();
  ctx.moveTo(x1, y);
  ctx.lineTo(x2, y);
  ctx.strokeStyle = color;
  ctx.lineWidth = width;
  ctx.stroke();
}

function computeStreakFromDaily(items) {
  const days = Array.from(new Set(
    (items || [])
      .filter(it => (it.sec || 0) > 0 && /^\d{8}$/.test(it.date || ''))
      .map(it => {
        const d = it.date;
        return Math.floor(Date.UTC(+d.slice(0, 4), +d.slice(4, 6) - 1, +d.slice(6, 8)) / 86400000);
      })
  )).sort((a, b) => a - b);
  let best = 0;
  let cur = 0;
  let prev = null;
  days.forEach(v => {
    cur = (prev !== null && v === prev + 1) ? cur + 1 : 1;
    if (cur > best) best = cur;
    prev = v;
  });
  return best;
}

function computeReportData(overrideYear) {
  const st = S.status || {};
  const rs = S.readingStats || {};
  const currentTodayStr = String(rs.today || fmtYmdDate(new Date())).replaceAll('-', '');
  const currentYr = currentTodayStr.slice(0, 4);
  const years = getReportAvailableYears(rs, currentTodayStr);
  const yr = (overrideYear && years.includes(overrideYear))
    ? overrideYear
    : (reportSelectedYear && years.includes(reportSelectedYear) ? reportSelectedYear : currentYr);
  const isCurrentYear = yr === currentYr;
  const todayStr = isCurrentYear ? currentTodayStr : (yr + '1231');
  const todayDt = parseYmdLocal(todayStr) || new Date();
  if (reportSummary?.stats !== rs || reportSummary?.yr !== yr) {
    const summaryInput = buildReportSummaryInput(rs, yr, todayStr, isCurrentYear);
    reportSummary = {stats: rs, yr, ...window.readingReportSummary(summaryInput)};
  }
  const {daily, awards} = reportSummary;
  const title = `${yr} 阅读报告`;
  const filtered = daily.filter(it => it.date.startsWith(yr));
  const datedSec = filtered.reduce((sum, it) => sum + it.sec, 0);
  const activeDays = filtered.length;
  const yrStat = (rs.years || []).find(y => String(y.year) === yr);
  const periodSec = Math.max(datedSec, yrStat?.sec || 0);
  const avgSec = activeDays ? Math.round(periodSec / activeDays) : 0;
  const longestStreak = computeStreakFromDaily(filtered);

  const shelfById = {};
  (S.shelf || []).forEach(b => { shelfById[b.id] = b; });
  const rawBooks = (rs.books && rs.books.length) ? rs.books : (rs.topBooksTotal || []);
  const enriched = rawBooks.map(b => {
    const sb = shelfById[b.id] || {};
    let dailyYrSec = 0;
    let dailyLastDate = '';
    if (Array.isArray(b.daily)) {
      b.daily.forEach(d => {
        const dk = String(d?.date || '').replaceAll('-', '');
        const ds = Number(d?.sec || 0);
        if (dk.startsWith(yr) && ds > 0) {
          dailyYrSec += ds;
          if (dk > dailyLastDate) dailyLastDate = dk;
        }
      });
    }
    const yearlyMapSec = Number((b.yearly && b.yearly[yr]) || 0);
    const yearSec = isCurrentYear
      ? Math.max(Number(b.yearSec || 0), yearlyMapSec, dailyYrSec)
      : Math.max(yearlyMapSec, dailyYrSec);
    const rawLast = String(b.lastDate || '').replaceAll('-', '');
    const lastDate = isCurrentYear ? rawLast : (dailyLastDate || (rawLast.startsWith(yr) ? rawLast : ''));
    return {
      id: b.id,
      name: b.name || sb.name || b.id,
      author: b.author || sb.author || '',
      yearSec,
      lastDate,
      coverFile: b.coverFile || sb.coverFile || '',
      hasCover: !!(b.hasCover || sb.hasCover),
      finished: !!(b.finished || sb.finished)
    };
  });

  const books = enriched
    .filter(b => b.yearSec > 0 || b.lastDate.startsWith(yr))
    .sort((a, b) => (b.yearSec - a.yearSec) || b.lastDate.localeCompare(a.lastDate));

  const totalBooksCount = books.length;
  const finishedBooksCount = books.filter(b => b.finished).length;
  const annCount = st.totalAnnotationsCount ?? S.notesHub?.total ?? 0;

  return {
    title,
    yr,
    years,
    isCurrentYear,
    awards,
    periodSec,
    activeDays,
    avgSec,
    longestStreak,
    totalBooksCount,
    finishedBooksCount,
    annCount,
    daily,
    todayStr,
    todayDt,
    books
  };
}

function reportText(ctx, label, x, y, size, weight, color, align = 'left', width) {
  ctx.font = `${weight} ${size}px ${REPORT_SANS}`;
  ctx.fillStyle = color;
  ctx.textAlign = align;
  ctx.fillText(String(label), x, y, width || 1080);
  return ctx.measureText(String(label)).width;
}

function drawReportHero(ctx, data) {
  const sky = ctx.createLinearGradient(360, 0, 870, 400);
  sky.addColorStop(0, '#102c42');
  sky.addColorStop(.62, '#176065');
  sky.addColorStop(1, '#72b9a0');
  ctx.fillStyle = sky;
  ctx.fillRect(0, 0, 1080, 518);
  const fill = (path, color) => {
    ctx.fillStyle = color;
    ctx.fill(new Path2D(path));
  };
  const moon = ctx.createRadialGradient(850, 162, 60, 850, 162, 230);
  moon.addColorStop(0, '#ffe7a968');
  moon.addColorStop(1, '#ffe7a900');
  ctx.fillStyle = moon;
  ctx.fillRect(615, 0, 465, 390);
  for (const radius of [72, 100, 148]) {
    ctx.beginPath();
    ctx.arc(850, 162, radius, 0, Math.PI * 2);
    if (radius === 72) {
      ctx.fillStyle = '#ffe6aa';
      ctx.fill();
    } else {
      ctx.strokeStyle = '#fff1bc55';
      ctx.lineWidth = 1.6;
      ctx.stroke();
    }
  }
  for (let i = 1; i <= 36; i++) {
    const x = 410 + (i * 419) % 665, y = 20 + (i * i * 17) % 195;
    if (Math.hypot(x - 850, y - 162) < 85) continue;
    const r = i % 6 ? 2 : 8;
    ctx.save();
    ctx.translate(x, y);
    ctx.scale(r, r);
    fill('M0 -1L.25 -.25 1 0 .25 .25 0 1 -.25 .25 -1 0 -.25 -.25Z', '#ffe7af');
    ctx.restore();
  }
  // Mountain ridges meet at the fold of an open book.
  fill('M410 351L625 190 655 205 744 132 820 210 909 165 969 208 1080 120V380H410Z', '#63a49a');
  fill('M620 246L744 132 820 210 763 172 774 189 737 164Z', '#ffedbb85');
  fill('M460 365L694 211 733 230 786 193 880 248 982 163 1080 210V400H460Z', '#347e78');
  fill('M305 369Q570 244 747 301L963 226 1080 174V385H305Z', '#19595a');
  for (let i = 0; i < 32; i++) {
    const x = 548 + i * 18, y = 320 - Math.max(0, x - 795) * .35;
    const h = 12 + (i * i * 13) % 45 + (i > 24 ? 28 : 0);
    ctx.save();
    ctx.translate(x, y);
    ctx.scale(h / 80, h / 80);
    fill('M0 -80L-12 -48H-6L-18 -24H-10L-22 0H22L10 -24H18L6 -48H12Z', '#0f434b');
    ctx.restore();
  }
  fill('M0 290C330 320 455 230 760 323Q932 214 1080 238V518H0Z', '#0f434b');
  fill('M0 311C330 363 465 249 760 335Q922 232 1080 267V518H0Z', '#0b333f');
  for (let i = 0; i < 4; i++) {
    ctx.save();
    ctx.translate(0, i * 12);
    ctx.strokeStyle = i ? '#8bcfbc66' : '#ffe4a6';
    ctx.lineWidth = i ? 1.6 : 3;
    ctx.stroke(new Path2D('M0 311C330 363 465 249 760 335Q922 232 1080 267'));
    ctx.restore();
  }
  reportText(ctx, data.title, 65, 96, 49, 650, '#fff8e9');
  ctx.save();
  ctx.letterSpacing = '5px';
  reportText(ctx, 'READING REPORT', 68, 141, 23, 550, '#9bd7ce');
  ctx.restore();
  const seconds = Math.max(0, Math.floor(data.periodSec));
  const hours = Math.floor(seconds / 3600);
  const minutes = Math.floor(seconds / 60) % 60;
  const parts = [];
  if (hours) parts.push([hours, '小时']);
  if (minutes || !hours) parts.push(seconds > 0 && seconds < 60 ? [seconds, '秒'] : [minutes, '分钟']);
  // Scale the full time lockup together so long hour totals clear the mountains.
  ctx.font = '650 116px ' + REPORT_SANS;
  const digits = parts.reduce((sum, [n]) => sum + ctx.measureText(String(n)).width, 0);
  ctx.font = '500 36px ' + REPORT_SANS;
  const units = parts.reduce((sum, [, unit]) => sum + ctx.measureText(unit).width + 34, 0);
  const scale = Math.min(1, 472 / (digits + units - 24));
  ctx.save();
  ctx.translate(62, 268);
  ctx.scale(scale, scale);
  let x = 0;
  for (const [number, unit] of parts) {
    x += reportText(ctx, number, x, 0, 116, 650, '#fffbed') + 10;
    x += reportText(ctx, unit, x, -4, 36, 500, '#d4ece6') + 24;
  }
  ctx.restore();
  const stats = [
    ['阅读天数', data.activeDays + ' 天'], ['最长连续', data.longestStreak + ' 天'],
    ['日均阅读', fmtReadingTime(data.avgSec)], ['全部笔记', data.annCount + ' 条']
  ];
  stats.forEach(([label, value], i) => {
    const cx = 168 + i * 248;
    reportText(ctx, label, cx, 422, 31, 500, '#acd2cd', 'center');
    reportText(ctx, value, cx, 478, 42, 650, '#fffbed', 'center', 224);
  });
}

// The banner's local alpha atlas has 14 columns and 10 rows. No 3D assets or
// network requests are needed to include the actual earned designs in a PNG.
let reportAtlas;
function getReportAtlas() {
  if (!reportAtlas) {
    const coin = document.querySelector('.weekly-coin');
    const mask = getComputedStyle(coin, '::before').getPropertyValue('--weekly-mask');
    const src = mask.match(/data:image\/png;base64,[\w+/=]+/)?.[0];
    if (!src) return null;
    reportAtlas = new Image();
    reportAtlas.onload = reportAtlas.onerror = () => renderReadingReport();
    reportAtlas.src = src;
  }
  return reportAtlas;
}

function drawReportMedal(ctx, award, center, top, atlas, mask) {
  ctx.save();
  ctx.translate(center, top + 84);
  ctx.scale(.94, .94);
  const sides = {week: 0, month: 8, hours: 6, secret: 10}[award.family];
  const shape = new Path2D();
  if (!sides) shape.arc(0, 0, 83, 0, 2 * Math.PI);
  for (let j = 0; j < sides; j++) {
    const a = (j * 2 + (sides === 8 ? 1 : 0)) * Math.PI / sides - (sides === 10 ? Math.PI / 2 : 0);
    const radius = sides === 10 && j % 2 ? 62 : 84;
    shape.lineTo(radius * Math.cos(a), radius * Math.sin(a));
  }
  shape.closePath();
  const gold = ctx.createLinearGradient(-62, -70, 36, 76);
  gold.addColorStop(0, '#ffecaf');
  gold.addColorStop(.5, '#e9aa53');
  gold.addColorStop(1, '#ffdb93');
  ctx.shadowBlur = 13;
  ctx.shadowOffsetY = 7;
  ctx.shadowColor = '#1c363a36';
  ctx.fillStyle = award.enamel;
  ctx.fill(shape);
  ctx.shadowColor = 'transparent';
  ctx.lineWidth = 5;
  ctx.lineJoin = 'round';
  ctx.strokeStyle = gold;
  ctx.stroke(shape);
  ctx.clip(shape);
  const glow = ctx.createLinearGradient(0, -80, 0, 80);
  glow.addColorStop(0, '#ffffff22');
  glow.addColorStop(1, '#00000035');
  ctx.fillStyle = glow;
  ctx.fill(shape);
  if (mask) {
    const tile = atlas.naturalWidth / 14;
    mask.globalCompositeOperation = 'copy';
    mask.drawImage(atlas, award.tile % 14 * tile, Math.floor(award.tile / 14) * tile, tile, tile, 0, 0, 168, 168);
    mask.globalCompositeOperation = 'source-in';
    mask.fillStyle = '#ffe1a1';
    mask.fillRect(0, 0, 168, 168);
    ctx.drawImage(mask.canvas, -84, -84);
  } else {
    reportText(ctx, '✦', 0, 14, 54, 600, gold, 'center');
  }
  if (award.family === 'week') {
    ctx.fillStyle = gold;
    ctx.fill(new Path2D('M-62 18Q-30 12 0 34Q30 12 62 18L68 49Q34 44 0 65Q-34 44-68 49Z'));
    ctx.strokeStyle = award.enamel;
    ctx.lineWidth = 2;
    for (let i = 0; i < 3; i++) {
      ctx.stroke(new Path2D('M-58 24Q-30 20 0 40Q30 20 58 24'));
      ctx.translate(0, 8);
    }
  }
  ctx.restore();
}

const REPORT_MEDAL_GROUPS = {
  week: ['周纪念章', '#225d80'], month: ['月纪念章', '#865033'],
  hours: ['累计阅读', '#176557'], secret: ['隐藏彩蛋', '#824262']
};
const REPORT_MEDAL_COLUMNS = 4, REPORT_MEDAL_ROW = 286;

function layoutReportMedals(awards) {
  let height = awards.length ? 110 : 0;
  const groups = awards.map(group => {
    const offset = height;
    height += 102 + Math.ceil(group.count / REPORT_MEDAL_COLUMNS) * REPORT_MEDAL_ROW;
    return {group, offset};
  });
  return {groups, height:height ? height + 24 : 0};
}

function drawReportMedals(ctx, groups, top, atlas, reportYear) {
  const p = REPORT_PALETTE;
  const step = 984 / REPORT_MEDAL_COLUMNS;
  // Reuse one scratch surface for every design, including long collections.
  const layer = document.createElement('canvas');
  layer.width = layer.height = 168;
  const mask = atlas?.naturalWidth ? layer.getContext('2d') : null;
  for (const {group, offset} of groups) {
    const [name, tone] = REPORT_MEDAL_GROUPS[group.family];
    const y = top + offset;
    fillRoundRect(ctx, 64, y + 21, 8, 35, 4, tone);
    reportText(ctx, name, 91, y + 51, 36, 650, tone);
    drawRule(ctx, 261, y + 38, 900, p.line, 2);
    reportText(ctx, group.count + ' 枚', 1016, y + 50, 32, 550, tone, 'right');
    const columns = Math.min(group.count, REPORT_MEDAL_COLUMNS);
    group.items.forEach((award, i) => {
      const x = 540 + (i % REPORT_MEDAL_COLUMNS - (columns - 1) / 2) * step;
      const row = y + 92 + Math.floor(i / REPORT_MEDAL_COLUMNS) * REPORT_MEDAL_ROW;
      const [title, period] = award.title.split(' · ');
      let detail = period;
      if (award.family === 'week') {
        const mWeek = String(award.id || '').match(/^week-(\d{4})-W\d+$/);
        if (mWeek && reportYear && mWeek[1] !== String(reportYear)) detail = mWeek[1] + ' ' + period;
      }
      if (award.family === 'month') detail += '  ' + '★'.repeat(award.level);
      if (award.family === 'hours') detail = award.hours + ' 小时';
      if (award.family === 'secret') detail = Number(award.date.slice(5, 7)) + ' 月 ' + Number(award.date.slice(8)) + ' 日';
      drawReportMedal(ctx, award, x, row, atlas, mask);
      reportText(ctx, title, x, row + 213, 36, 600, p.ink, 'center', step - 15);
      reportText(ctx, detail, x, row + 254, 30, 500, award.family === 'month' ? '#956526' : p.muted, 'center', step - 14);
    });
  }
}

function drawReportHeatmap(ctx, data, top) {
  const colors = REPORT_PALETTE.hm;
  const days = new Map(data.daily.map(it => [it.date, it.sec]));
  const date = new Date(data.todayDt);
  date.setDate(date.getDate() - (date.getDay() + 6) % 7 - 25 * 7);
  let month = 0;
  let labelEnd = 0;
  for (let week = 0; week < 26; week++) {
    const x = 63 + week * 37;
    const m = date.getMonth() + 1;
    if (m !== month && x >= labelEnd && week < 25) {
      reportText(ctx, m + '月', x, top + 32, 28, 500, REPORT_PALETTE.muted);
      month = m;
      labelEnd = x + 76;
    }
    for (let day = 0; day < 7; day++) {
      const key = fmtYmdDate(date);
      if (key <= data.todayStr) {
        fillRoundRect(ctx, x, top + 52 + day * 37, 29, 29, 7, colors[heatmapLevel(days.get(key))]);
      }
      date.setDate(date.getDate() + 1);
    }
  }
}

function drawReportBook(ctx, book, index, top) {
  const p = REPORT_PALETTE;
  const sec = book.yearSec;
  const cover = book.hasCover ? getCoverImageCached(book.coverFile) : null;
  ctx.save();
  ctx.translate(64, top);
  roundRectPath(ctx, 0, 0, 80, 108, 7);
  ctx.clip();
  if (cover) {
    const scale = Math.max(80 / cover.width, 108 / cover.height);
    const w = cover.width * scale, h = cover.height * scale;
    ctx.drawImage(cover, (80 - w) / 2, (108 - h) / 2, w, h);
  } else {
    ctx.fillStyle = ['#276977', '#776387', '#347965', '#b36743', '#40567d'][index];
    ctx.fillRect(0, 0, 80, 108);
    ctx.strokeStyle = '#fff2c583';
    ctx.lineWidth = 2;
    for (let r = 35; r < 70; r += 8) {
      ctx.beginPath();
      ctx.arc(index % 2 ? 72 : 8, 118, r, 0, 2 * Math.PI);
      ctx.stroke();
    }
    reportText(ctx, '0' + (index + 1), 44, 43, 31, 650, '#fff5dc', 'center');
    ctx.fillStyle = '#0002';
    ctx.fillRect(6, 0, 4, 108);
  }
  ctx.restore();
  const meta = [book.author, book.finished ? '已读完' : ''].filter(Boolean).join('   ·   ');
  ctx.font = '600 39px ' + REPORT_SANS;
  const title = wrapCanvasText(ctx, book.name || '未命名书籍', 580, 1)[0];
  reportText(ctx, title, 173, top + (meta ? 44 : 68), 39, 600, p.ink);
  if (meta) {
    ctx.font = '500 31px ' + REPORT_SANS;
    reportText(ctx, wrapCanvasText(ctx, meta, 600, 1)[0], 173, top + 90, 31, 500, p.muted);
  }
  if (sec) reportText(ctx, fmtReadingTime(sec), 1016, top + 67, 35, 600, p.accent, 'right', 245);
}

function renderReadingReport() {
  const canvas = document.getElementById('reportCanvas');
  if (!canvas) return;
  const p = REPORT_PALETTE;
  const data = computeReportData();
  syncReportYearBar(data.years, data.yr);
  const toggle = document.getElementById('reportShowMedals');
  toggle.disabled = !data.awards.length;
  toggle.checked = showReportMedals && !toggle.disabled;
  toggle.parentElement.classList.toggle('is-empty', toggle.disabled);
  toggle.parentElement.title = toggle.disabled ? '本年度暂无已获得的勋章' : '';
  const awards = toggle.checked ? data.awards : [];
  const books = data.books.slice(0, 5);
  const atlas = awards.length ? getReportAtlas() : null;
  const quote = S.reportShowQuote && S.reportQuotes[S.reportQuoteIdx];
  document.getElementById('reportSaveBtn').disabled = !!atlas && !atlas.complete;
  document.getElementById('reportQuoteControls').hidden = !S.reportQuotes.length;
  document.getElementById('reportNextQuoteBtn').disabled = S.reportQuotes.length < 2 || !S.reportShowQuote;
  document.getElementById('reportToggleQuoteBtn').textContent = S.reportShowQuote ? '隐藏书摘' : '显示书摘';
  const count = awards.reduce((sum, award) => sum + award.count, 0);
  canvas.setAttribute('aria-label', [data.title, fmtReadingTime(data.periodSec),
    '阅读 ' + data.activeDays + ' 天', count ? '获得 ' + count + ' 枚勋章' : '',
    '共读 ' + data.totalBooksCount + ' 本'].filter(Boolean).join('，'));

  const ctx = canvas.getContext('2d');
  const note = quote?.quote && quote.note;
  const excerpt = quote && layoutReportQuote(ctx, quote.quote || quote.note, 814, note ? 2 : 3, REPORT_SERIF);
  const quoteHeight = excerpt ? 165 + excerpt.lineHeight * excerpt.lines.length + (note ? 50 : 0) : 0;
  const medals = layoutReportMedals(awards);
  const shelfHeight = books.length ? 112 + books.length * 142 : 0;
  const footTop = 518 + medals.height + 448 + shelfHeight + quoteHeight;
  if (canvas.height !== footTop + 102) canvas.height = footTop + 102;
  ctx.fillStyle = p.paper;
  ctx.fillRect(0, 0, canvas.width, canvas.height);
  drawReportHero(ctx, data);
  function section(y, title, detail) {
    reportText(ctx, title, 64, y, 45, 700, p.ink);
    if (detail) reportText(ctx, detail, 1016, y, 32, 500, p.muted, 'right');
  }

  let top = 518;
  if (count) {
    section(top + 83, '勋章收藏', '共获得 ' + count + ' 枚');
    drawReportMedals(ctx, medals.groups, top, atlas, data.yr);
    top += medals.height;
    drawRule(ctx, 64, top + 20, 1016, p.line, 2);
  }

  section(top + 101, data.isCurrentYear ? '近 26 周阅读足迹' : '下半年阅读足迹');
  reportText(ctx, '少', 772, top + 100, 29, 500, p.muted);
  p.hm.forEach((color, i) => fillRoundRect(ctx, 816 + i * 33, top + 76, 26, 26, 6, color));
  reportText(ctx, '多', 1016, top + 100, 29, 500, p.muted, 'right');
  drawReportHeatmap(ctx, data, top + 125);
  top += 448;
  if (books.length) {
    section(top + 70, '本年书架',
      '共读 ' + data.totalBooksCount + ' 本 · 读完 ' + data.finishedBooksCount + ' 本');
    if (data.totalBooksCount > books.length) {
      fillRoundRect(ctx, 268, top + 29, 159, 50, 25, '#e2f0e9');
      reportText(ctx, '时长前 ' + books.length, 347, top + 64, 29, 600, p.accent, 'center');
    }
    top += 112;
    books.forEach((book, i) => {
      drawReportBook(ctx, book, i, top);
      top += 142;
    });
  }
  if (excerpt) {
    fillRoundRect(ctx, 64, top + 12, 952, quoteHeight - 24, 30, '#e6f1eb');
    ctx.fillStyle = p.accent;
    ctx.textAlign = 'left';
    ctx.font = 'bold 98px Georgia, serif';
    ctx.fillText('“', 97, top + 105);
    ctx.fillStyle = p.ink;
    ctx.font = '500 ' + excerpt.fontSize + 'px ' + REPORT_SERIF;
    excerpt.lines.forEach((line, i) => ctx.fillText(line, 161, top + 88 + i * excerpt.lineHeight));
    if (note) {
      ctx.font = '500 31px ' + REPORT_SANS;
      reportText(ctx, wrapCanvasText(ctx, '批注 · ' + note, 809, 1)[0], 161, top + quoteHeight - 115, 31, 500, p.accent);
    }
    ctx.font = '500 30px ' + REPORT_SANS;
    const source = quote.bookName ? '《' + wrapCanvasText(ctx, quote.bookName, 760, 1)[0] + '》' : '我的书摘';
    reportText(ctx, source, 971, top + quoteHeight - 53, 30, 500, p.muted, 'right');
  }
  drawRule(ctx, 64, footTop + 15, 1016, p.line, 2);
  reportText(ctx, 'Kindle Legado × LegadoBox', 64, footTop + 70, 28, 600, p.muted);
  reportText(ctx, fmtYmdHuman(data.todayStr), 1016, footTop + 70, 28, 500, p.muted, 'right');
}

function downloadReportPng() {
  const canvas = document.getElementById('reportCanvas');
  if (!canvas) return;
  canvas.toBlob((blob) => {
    if (!blob) {
      toast('图片导出失败', 'err');
      return;
    }
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    const data = computeReportData();
    a.href = url;
    a.download = data.isCurrentYear ? 'legadobox-report-year.png' : ('legadobox-report-' + data.yr + '.png');
    document.body.appendChild(a);
    a.click();
    a.remove();
    setTimeout(() => URL.revokeObjectURL(url), 1500);
    toast('阅读报告长图已导出', 'ok');
  }, 'image/png');
}
