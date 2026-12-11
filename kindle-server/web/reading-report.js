/* Editorial Paper & Ink Reading Report Poster (2x HD Canvas) */
const REPORT_PALETTE = {
  paper: '#FAF8F4',
  paperSoft: '#F2EEE6',
  ink: '#18181B',
  inkSoft: '#3F3F46',
  muted: '#71717A',
  line: '#DDD7CB',
  accent: '#9A3412',
  hm: ['#ECE8DF', '#CBC5B9', '#969187', '#52525B', '#18181B']
};

const _reportCoverCache = {};

async function openReportModal() {
  if (!S.online) return;
  openModal('reportModal');
  const pMap = { year: 0, all: 1 };
  if (!(S.reportPeriod in pMap)) S.reportPeriod = 'year';
  const pIdx = pMap[S.reportPeriod];
  const pInd = document.getElementById('reportPeriodInd');
  if (pInd) pInd.style.transform = `translateX(${pIdx * 100}%)`;
  document.querySelectorAll('#reportPeriodSeg button').forEach((b, i) => b.classList.toggle('active', i === pIdx));

  if (!S.readingStats && typeof loadReadingStats === 'function') {
    await loadReadingStats(true);
  }
  if (!S.reportQuotes.length) {
    loadReportQuotes();
  }
  renderReadingReport();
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

function setReportPeriod(period, idx) {
  S.reportPeriod = (period === 'year' || period === 'all') ? period : 'year';
  const targetIdx = idx !== undefined ? idx : (S.reportPeriod === 'all' ? 1 : 0);
  const ind = document.getElementById('reportPeriodInd');
  if (ind) ind.style.transform = `translateX(${targetIdx * 100}%)`;
  document.querySelectorAll('#reportPeriodSeg button').forEach((b, i) => b.classList.toggle('active', i === targetIdx));
  renderReadingReport();
}

function cycleReportQuote() {
  if (!S.reportQuotes.length) {
    toast('暂无可抽取的划线或笔记');
    return;
  }
  S.reportQuoteIdx = (S.reportQuoteIdx + 1) % S.reportQuotes.length;
  S.reportShowQuote = true;
  renderReadingReport();
}

function toggleReportQuote() {
  S.reportShowQuote = !S.reportShowQuote;
  renderReadingReport();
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
  for (const size of [25, 23, 21]) {
    ctx.font = `500 ${size}px ${serif}`;
    const lines = wrapCanvasText(ctx, text, maxW, maxLines);
    const lastLen = lines.length ? Array.from(lines[lines.length - 1]).length : 0;
    if (lines.length === 1 || lastLen > 3) {
      return { fontSize: size, lineHeight: Math.round(size * 1.44), lines };
    }
  }
  ctx.font = `500 25px ${serif}`;
  return { fontSize: 25, lineHeight: 36, lines: wrapCanvasText(ctx, text, maxW, maxLines) };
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

function computeReportData(period) {
  const isYear = period !== 'all';
  const st = S.status || {};
  const rs = S.readingStats || {};
  const todayStr = rs.today || fmtYmdDate(new Date());
  const todayDt = parseYmdLocal(todayStr) || new Date();
  const yr = todayStr.slice(0, 4);
  const daily = rs.daily || [];

  const title = isYear ? `${yr} 阅读报告` : '全部阅读报告';
  const subLabel = isYear ? `${yr} 全年` : '全部阅读历程';
  const filtered = isYear ? daily.filter(it => (it.date || '').startsWith(yr)) : daily;

  let datedSec = 0;
  let activeDays = 0;
  filtered.forEach(it => {
    const s = it.sec || 0;
    if (s > 0) {
      datedSec += s;
      activeDays++;
    }
  });
  let periodSec = datedSec;
  if (isYear) {
    const yrStat = (rs.years || []).find(y => String(y.year) === yr);
    if (yrStat && yrStat.sec > periodSec) periodSec = yrStat.sec;
  } else {
    const totalAllSec = Math.max(rs.totalSec || 0, st.readingTime?.totalSec || 0);
    if (totalAllSec > periodSec) periodSec = totalAllSec;
  }
  const avgSec = isYear
    ? (activeDays > 0 ? Math.round(periodSec / activeDays) : 0)
    : (activeDays > 0 ? Math.round(datedSec / activeDays) : (rs.avgDailySec || 0));
  const longestStreak = isYear
    ? computeStreakFromDaily(filtered)
    : (rs.longestStreak || computeStreakFromDaily(daily));

  const shelfById = {};
  (S.shelf || []).forEach(b => { shelfById[b.id] = b; });
  const rawBooks = (rs.books && rs.books.length) ? rs.books : (rs.topBooksTotal || []);
  const enriched = rawBooks.map(b => {
    const sb = shelfById[b.id] || {};
    return {
      id: b.id,
      name: b.name || sb.name || b.id,
      author: b.author || sb.author || '',
      totalSec: b.totalSec || 0,
      yearSec: b.yearSec || 0,
      lastDate: b.lastDate || '',
      coverFile: b.coverFile || sb.coverFile || '',
      hasCover: !!(b.hasCover || sb.hasCover),
      finished: !!(b.finished || sb.finished)
    };
  });

  const books = isYear
    ? enriched
      .filter(b => b.yearSec > 0 || b.lastDate.startsWith(yr))
      .sort((a, b) => (b.yearSec - a.yearSec) || b.lastDate.localeCompare(a.lastDate))
    : enriched
      .filter(b => b.totalSec > 0)
      .sort((a, b) => (b.totalSec - a.totalSec) || b.lastDate.localeCompare(a.lastDate));

  const totalBooksCount = books.length;
  const periodFinished = books.filter(b => b.finished).length;
  const finishedBooksCount = isYear ? periodFinished : Math.max(st.finishedCount || 0, periodFinished);
  const annCount = st.totalAnnotationsCount ?? (S.notesHub ? S.notesHub.total : 0) ?? 0;

  return {
    isYear,
    title,
    subLabel,
    periodSec,
    activeDays,
    avgSec,
    longestStreak,
    totalBooksCount,
    finishedBooksCount,
    annCount,
    deviceName: st.deviceAlias || st.deviceName || 'Kindle',
    daily,
    todayStr,
    todayDt,
    books
  };
}

function renderReadingReport() {
  const canvas = document.getElementById('reportCanvas');
  if (!canvas) return;

  const quoteObj = S.reportQuotes.length ? S.reportQuotes[S.reportQuoteIdx % S.reportQuotes.length] : null;
  const toggleBtn = document.getElementById('reportToggleQuoteBtn');
  const nextBtn = document.getElementById('reportNextQuoteBtn');
  const statusEl = document.getElementById('reportQuoteStatus');
  if (toggleBtn) toggleBtn.textContent = S.reportShowQuote ? '隐藏书摘' : '显示书摘';
  if (nextBtn) nextBtn.disabled = !S.reportQuotes.length;
  if (statusEl) {
    statusEl.textContent = S.reportShowQuote
      ? (quoteObj ? `书摘 ${S.reportQuoteIdx + 1}/${S.reportQuotes.length} · 《${quoteObj.bookName}》` : '默认阅读寄语')
      : '书摘已隐藏';
  }

  const W = 1080;
  const P = REPORT_PALETTE;
  const data = computeReportData(S.reportPeriod);
  const pad = 76;
  const innerW = W - pad * 2;
  const sans = '"PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", system-ui, sans-serif';
  const serif = '"Songti SC", "Noto Serif SC", "Source Han Serif CN", "SimSun", Georgia, serif';

  // Compute heatmap geometry ahead so total canvas height adapts cleanly to bookshelf rows
  const cols = 26;
  const gapX = 11;
  const cellW = Math.floor((innerW - gapX * (cols - 1)) / cols);
  const stepX = cellW + gapX;
  const gridLeft = pad + Math.floor((innerW - (cols * cellW + (cols - 1) * gapX)) / 2);
  const monthY = 558;
  const gridTop = 574;
  const gapY = 9;
  const hmBottom = gridTop + 7 * cellW + 6 * gapY;

  const shelfHeadY = hmBottom + 76;
  const gridStartY = shelfHeadY + 28;
  const shownBooks = data.books.slice(0, 12);
  const covW = 211;
  const covH = 274;
  const colGap = 28;
  const rowGap = 24;
  const cellH = covH + 46;

  let shelfEndY = gridStartY;
  if (!shownBooks.length) {
    shelfEndY = gridStartY + 110;
  } else {
    const rows = Math.ceil(shownBooks.length / 4);
    const gridH = rows * cellH + (rows - 1) * rowGap;
    const moreNoteH = data.totalBooksCount > 12 ? 38 : 0;
    shelfEndY = gridStartY + gridH + moreNoteH;
  }

  const quoteTop = shelfEndY + 22;
  const qH = 224;
  const footerTop = S.reportShowQuote ? (quoteTop + qH + 28) : (shelfEndY + 28);
  const H = footerTop + 78;

  if (canvas.height !== H) canvas.height = H;
  canvas.style.aspectRatio = `${W} / ${H}`;
  const ctx = canvas.getContext('2d');
  if (!ctx) return;

  // Background paper
  ctx.fillStyle = P.paper;
  ctx.fillRect(0, 0, W, H);

  // Subtle editorial border frame
  ctx.strokeStyle = P.line;
  ctx.lineWidth = 2;
  ctx.strokeRect(26, 26, W - 52, H - 52);

  // 1. Masthead (y = 66 .. 204)
  drawRule(ctx, pad, 66, W - pad, P.ink, 3);

  ctx.fillStyle = P.accent;
  ctx.font = `700 20px ${sans}`;
  ctx.fillText('LEGADOBOX  ·  READING REPORT', pad, 102);

  ctx.fillStyle = P.muted;
  ctx.font = `600 21px ${sans}`;
  ctx.textAlign = 'right';
  ctx.fillText(data.deviceName, W - pad, 102);
  ctx.textAlign = 'left';

  ctx.fillStyle = P.ink;
  ctx.font = `700 58px ${serif}`;
  ctx.fillText(data.title, pad, 174);

  ctx.fillStyle = P.muted;
  ctx.font = `500 24px ${sans}`;
  ctx.textAlign = 'right';
  ctx.fillText(data.subLabel, W - pad, 172);
  ctx.textAlign = 'left';

  drawRule(ctx, pad, 204, W - pad, P.line, 1.5);

  // 2. Open Hero Stats (y = 236 .. 476)
  ctx.fillStyle = P.muted;
  ctx.font = `600 22px ${sans}`;
  ctx.fillText(data.isYear ? '本年阅读时长' : '累计阅读时长', pad, 254);

  const totalSec = Math.max(0, Math.round(data.periodSec || 0));
  const hrs = Math.floor(totalSec / 3600);
  const mins = Math.floor((totalSec % 3600) / 60);
  let curX = pad;
  const numY = 338;

  if (hrs > 0) {
    ctx.fillStyle = P.ink;
    ctx.font = `800 84px ${sans}`;
    const hStr = String(hrs);
    ctx.fillText(hStr, curX, numY);
    curX += ctx.measureText(hStr).width + 10;

    ctx.fillStyle = P.muted;
    ctx.font = `500 28px ${sans}`;
    ctx.fillText('小时', curX, numY - 6);
    curX += ctx.measureText('小时').width + 22;
  }
  const mVal = hrs > 0 ? String(mins) : String(totalSec > 0 ? Math.max(1, mins) : 0);
  ctx.fillStyle = P.ink;
  ctx.font = `800 84px ${sans}`;
  ctx.fillText(mVal, curX, numY);
  curX += ctx.measureText(mVal).width + 10;

  ctx.fillStyle = P.muted;
  ctx.font = `500 28px ${sans}`;
  ctx.fillText('分', curX, numY - 6);

  // Clean 4-column summary strip
  drawRule(ctx, pad, 370, W - pad, P.line, 1.5);
  const kpis = [
    { label: '活跃天数', value: `${data.activeDays} 天` },
    { label: '最长连续', value: `${data.longestStreak} 天` },
    { label: '日均阅读', value: fmtReadingTime(data.avgSec) },
    { label: '划线笔记', value: `${data.annCount} 条` }
  ];
  const colW = innerW / 4;
  kpis.forEach((k, idx) => {
    const kx = pad + idx * colW;
    ctx.fillStyle = P.muted;
    ctx.font = `500 21px ${sans}`;
    ctx.fillText(k.label, kx, 408);
    ctx.fillStyle = P.ink;
    ctx.font = `700 30px ${sans}`;
    ctx.fillText(k.value, kx, 448);
  });
  drawRule(ctx, pad, 476, W - pad, P.line, 1.5);

  // 3. 26-Week Monochrome Heatmap
  ctx.fillStyle = P.ink;
  ctx.font = `700 25px ${sans}`;
  ctx.fillText('近期阅读足迹', pad, 522);

  ctx.font = `500 20px ${sans}`;
  ctx.fillStyle = P.muted;
  const legRight = W - pad;
  ctx.textAlign = 'right';
  ctx.fillText('多', legRight, 521);
  const legBoxStart = legRight - 34 - 5 * 24;
  for (let lv = 0; lv < 5; lv++) {
    fillRoundRect(ctx, legBoxStart + lv * 24, 504, 18, 18, 4, P.hm[lv], null);
  }
  ctx.fillText('少', legBoxStart - 10, 521);
  ctx.textAlign = 'left';

  const dailyMap = {};
  data.daily.forEach(it => { dailyMap[it.date] = it.sec || 0; });
  const todayDowMon0 = (data.todayDt.getDay() + 6) % 7;
  const endSunday = new Date(data.todayDt);
  endSunday.setDate(data.todayDt.getDate() + (6 - todayDowMon0));
  const startMonday = new Date(endSunday);
  startMonday.setDate(endSunday.getDate() - (26 * 7 - 1));

  let prevM = -1;
  for (let w = 0; w < cols; w++) {
    const colStart = new Date(startMonday);
    colStart.setDate(startMonday.getDate() + w * 7);
    let mLabel = '';
    for (let d = 0; d < 7; d++) {
      const dt = new Date(colStart);
      dt.setDate(colStart.getDate() + d);
      const ymd = fmtYmdDate(dt);
      if ((d === 0 || dt.getDate() === 1) && !mLabel && dt <= data.todayDt) {
        const m = dt.getMonth() + 1;
        if (m !== prevM) {
          mLabel = `${m}月`;
          prevM = m;
        }
      }
      const isFuture = ymd > data.todayStr;
      const sec = isFuture ? 0 : (dailyMap[ymd] || 0);
      const lv = isFuture ? 0 : heatmapLevel(sec);
      const cx = gridLeft + w * stepX;
      const cy = gridTop + d * (cellW + gapY);
      ctx.globalAlpha = isFuture ? 0.35 : 1;
      fillRoundRect(ctx, cx, cy, cellW, cellW, 5, P.hm[lv], null);
    }
    if (mLabel) {
      ctx.globalAlpha = 1;
      ctx.fillStyle = P.muted;
      ctx.font = `500 18px ${sans}`;
      ctx.fillText(mLabel, gridLeft + w * stepX, monthY);
    }
  }
  ctx.globalAlpha = 1;

  drawRule(ctx, pad, hmBottom + 34, W - pad, P.line, 1.5);

  // 4. Reading Bookshelf Cover Grid
  ctx.fillStyle = P.ink;
  ctx.font = `700 25px ${sans}`;
  ctx.fillText(data.isYear ? '本年书架' : '全部书架', pad, shelfHeadY);

  const countText = data.finishedBooksCount > 0
    ? `共读 ${data.totalBooksCount} 本 · 读完 ${data.finishedBooksCount} 本`
    : `共读 ${data.totalBooksCount} 本`;
  ctx.fillStyle = P.muted;
  ctx.font = `500 20px ${sans}`;
  ctx.textAlign = 'right';
  ctx.fillText(countText, W - pad, shelfHeadY);
  ctx.textAlign = 'left';

  if (!shownBooks.length) {
    ctx.fillStyle = P.muted;
    ctx.font = `500 23px ${sans}`;
    ctx.fillText('本周期暂无阅读书目', pad, gridStartY + 56);
  } else {
    shownBooks.forEach((b, idx) => {
      const col = idx % 4;
      const row = Math.floor(idx / 4);
      const bx = pad + col * (covW + colGap);
      const by = gridStartY + row * (cellH + rowGap);

      ctx.save();
      ctx.shadowColor = 'rgba(24, 24, 27, 0.10)';
      ctx.shadowBlur = 14;
      ctx.shadowOffsetY = 5;
      fillRoundRect(ctx, bx, by, covW, covH, 10, P.paperSoft, null);
      ctx.restore();

      const img = b.hasCover ? getCoverImageCached(b.coverFile) : null;
      if (img) {
        ctx.save();
        roundRectPath(ctx, bx, by, covW, covH, 10);
        ctx.clip();
        const ir = img.width / Math.max(1, img.height);
        const cr = covW / covH;
        let dw = covW, dh = covH, dx = bx, dy = by;
        if (ir > cr) {
          dh = covH; dw = dh * ir; dx = bx - (dw - covW) / 2;
        } else {
          dw = covW; dh = dw / ir; dy = by - (dh - covH) / 2;
        }
        ctx.drawImage(img, dx, dy, dw, dh);
        ctx.restore();
        roundRectPath(ctx, bx, by, covW, covH, 10);
        ctx.strokeStyle = P.line;
        ctx.lineWidth = 1.5;
        ctx.stroke();
      } else {
        fillRoundRect(ctx, bx, by, covW, covH, 10, P.paperSoft, P.line);
        ctx.beginPath();
        ctx.moveTo(bx + 18, by + 16);
        ctx.lineTo(bx + 18, by + covH - 16);
        ctx.strokeStyle = P.line;
        ctx.lineWidth = 1.5;
        ctx.stroke();

        ctx.fillStyle = P.ink;
        ctx.font = `700 22px ${serif}`;
        const coverLines = wrapCanvasText(ctx, b.name, covW - 48, 4);
        coverLines.forEach((ln, li) => {
          ctx.fillText(ln, bx + 30, by + 56 + li * 30);
        });
        if (b.author) {
          ctx.fillStyle = P.muted;
          ctx.font = `500 16px ${sans}`;
          const authLines = wrapCanvasText(ctx, b.author, covW - 48, 1);
          if (authLines[0]) ctx.fillText(authLines[0], bx + 30, by + covH - 24);
        }
      }

      if (b.finished) {
        const badgeTxt = '已读完';
        ctx.font = `600 15px ${sans}`;
        const bw = Math.ceil(ctx.measureText(badgeTxt).width) + 18;
        fillRoundRect(ctx, bx + covW - bw - 8, by + 8, bw, 26, 13, 'rgba(24,24,27,0.82)', null);
        ctx.fillStyle = '#FFFFFF';
        ctx.textAlign = 'center';
        ctx.fillText(badgeTxt, bx + covW - bw / 2 - 8, by + 26);
        ctx.textAlign = 'left';
      }

      ctx.fillStyle = P.ink;
      ctx.font = `600 19px ${sans}`;
      ctx.textAlign = 'center';
      const capLines = wrapCanvasText(ctx, b.name, covW - 6, 1);
      ctx.fillText(capLines[0] || '', bx + covW / 2, by + covH + 28);
      ctx.textAlign = 'left';
    });

    if (data.totalBooksCount > 12) {
      ctx.fillStyle = P.muted;
      ctx.font = `500 19px ${sans}`;
      ctx.textAlign = 'center';
      ctx.fillText(`… 等共 ${data.totalBooksCount} 本`, W / 2, shelfEndY - 8);
      ctx.textAlign = 'left';
    }
  }

  // 5. Literary Excerpt Block (vertically centered, orphan-guarded)
  if (S.reportShowQuote) {
    const qY = quoteTop;
    fillRoundRect(ctx, pad, qY, innerW, qH, 14, P.paperSoft, null);
    fillRoundRect(ctx, pad + 26, qY + 28, 4, qH - 56, 2, P.accent, null);

    const hasCustom = !!quoteObj;
    const qText = hasCustom
      ? (quoteObj.quote || quoteObj.note)
      : '阅读不是为了雄辩与盲从，而是为了思考与权衡。';
    const pNote = (hasCustom && quoteObj.quote && quoteObj.note) ? quoteObj.note : '';
    const srcText = hasCustom ? `—— 《${quoteObj.bookName}》` : '—— 弗朗西斯·培根';

    const qLayout = layoutReportQuote(ctx, qText, innerW - 92, pNote ? 2 : 3, serif);
    const noteGap = pNote ? 34 : 0;
    const blockH = qLayout.lines.length * qLayout.lineHeight + noteGap;
    const contentTop = qY + 26;
    const bandH = qH - 80;
    const baseStartY = contentTop + Math.max(0, Math.floor((bandH - blockH) / 2)) + qLayout.fontSize;

    ctx.fillStyle = P.ink;
    ctx.font = `500 ${qLayout.fontSize}px ${serif}`;
    qLayout.lines.forEach((ln, li) => {
      ctx.fillText(ln, pad + 52, baseStartY + li * qLayout.lineHeight);
    });

    if (pNote) {
      const noteY = baseStartY + (qLayout.lines.length - 1) * qLayout.lineHeight + 36;
      ctx.fillStyle = P.inkSoft;
      ctx.font = `500 21px ${sans}`;
      const nLines = wrapCanvasText(ctx, `批注：${pNote}`, innerW - 92, 1);
      if (nLines[0]) ctx.fillText(nLines[0], pad + 52, noteY);
    }

    ctx.fillStyle = P.muted;
    ctx.font = `500 21px ${sans}`;
    ctx.textAlign = 'right';
    ctx.fillText(srcText, W - pad - 32, qY + qH - 26);
    ctx.textAlign = 'left';
  }

  // 6. Footer (no bottom-left timestamp; right brand lockup)
  drawRule(ctx, pad, H - 78, W - pad, P.line, 1.5);
  ctx.fillStyle = P.muted;
  ctx.font = `500 20px ${sans}`;
  ctx.textAlign = 'right';
  ctx.fillText('Kindle Legado × LegadoBox', W - pad, H - 44);
  ctx.textAlign = 'left';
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
    a.href = url;
    a.download = `legadobox-report-${S.reportPeriod || 'year'}.png`;
    document.body.appendChild(a);
    a.click();
    a.remove();
    setTimeout(() => URL.revokeObjectURL(url), 1500);
    toast('阅读报告长图已导出', 'ok');
  }, 'image/png');
}
