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
  openModal('reportModal');
  const pInd = document.getElementById('reportPeriodInd');
  const pMap = { month: 0, halfYear: 1, year: 2, all: 3 };
  const pIdx = pMap[S.reportPeriod] ?? 1;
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
  S.reportPeriod = period || 'halfYear';
  const ind = document.getElementById('reportPeriodInd');
  if (ind) ind.style.transform = `translateX(${(idx || 0) * 100}%)`;
  document.querySelectorAll('#reportPeriodSeg button').forEach((b, i) => b.classList.toggle('active', i === idx));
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

function computeReportData(period) {
  const st = S.status || {};
  const rs = S.readingStats || {};
  const todayStr = rs.today || fmtYmdDate(new Date());
  const todayDt = parseYmdLocal(todayStr) || new Date();
  const daily = rs.daily || [];

  let title = '半年阅读志';
  let subLabel = '最近 26 周';
  let filtered = daily;

  if (period === 'month') {
    title = '本月阅读志';
    const ym = todayStr.slice(0, 6);
    subLabel = `${todayDt.getFullYear()} 年 ${todayDt.getMonth() + 1} 月`;
    filtered = daily.filter(it => (it.date || '').startsWith(ym));
  } else if (period === 'year') {
    title = '年度阅读志';
    const yr = todayStr.slice(0, 4);
    subLabel = `${yr} 全年`;
    filtered = daily.filter(it => (it.date || '').startsWith(yr));
  } else if (period === 'all') {
    title = '累计阅读志';
    subLabel = '全部阅读历程';
    filtered = daily;
  } else {
    title = '半年阅读志';
    const cutoff = new Date(todayDt);
    cutoff.setDate(todayDt.getDate() - 181);
    const cutStr = fmtYmdDate(cutoff);
    subLabel = `${cutStr.slice(0, 4)}.${cutStr.slice(4, 6)} — ${todayStr.slice(0, 4)}.${todayStr.slice(4, 6)}`;
    filtered = daily.filter(it => (it.date || '') >= cutStr);
  }

  let periodSec = 0;
  let activeDays = 0;
  filtered.forEach(it => {
    const s = it.sec || 0;
    if (s > 0) {
      periodSec += s;
      activeDays++;
    }
  });
  const totalAllSec = Math.max(rs.totalSec || 0, st.readingTime?.totalSec || 0);
  if (period === 'all' && totalAllSec > periodSec) {
    periodSec = totalAllSec;
  }
  const avgSec = activeDays > 0 ? Math.round(periodSec / activeDays) : 0;

  const useRecent = period === 'month' || period === 'halfYear';
  const shelfById = {};
  (S.shelf || []).forEach(b => { shelfById[b.id] = b; });

  const rawBookRank = useRecent
    ? (rs.topBooksRecent?.length ? rs.topBooksRecent : rs.topBooksTotal)
    : (rs.topBooksTotal?.length ? rs.topBooksTotal : rs.topBooksRecent);

  const books = (rawBookRank || []).slice().sort((a, b) => {
    const sa = useRecent ? (a.recentSec || a.totalSec || 0) : (a.totalSec || 0);
    const sb = useRecent ? (b.recentSec || b.totalSec || 0) : (b.totalSec || 0);
    return sb - sa;
  }).slice(0, 3).map(b => {
    const sb = shelfById[b.id] || {};
    return {
      id: b.id,
      name: b.name || sb.name || b.id,
      author: b.author || sb.author || '',
      sec: useRecent ? (b.recentSec || b.totalSec || 0) : (b.totalSec || 0),
      coverFile: b.coverFile || sb.coverFile || '',
      hasCover: !!(b.hasCover || sb.hasCover)
    };
  });

  const annCount = st.totalAnnotationsCount ?? (S.notesHub ? S.notesHub.total : 0) ?? 0;

  return {
    title,
    subLabel,
    periodSec,
    activeDays,
    avgSec,
    longestStreak: rs.longestStreak || 0,
    finishedCount: st.finishedCount || 0,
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
  const H = S.reportShowQuote ? 1600 : 1340;
  if (canvas.height !== H) canvas.height = H;
  const ctx = canvas.getContext('2d');
  if (!ctx) return;

  const P = REPORT_PALETTE;
  const data = computeReportData(S.reportPeriod);
  const pad = 76;
  const innerW = W - pad * 2;
  const sans = '"PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", system-ui, sans-serif';
  const serif = '"Songti SC", "Noto Serif SC", "Source Han Serif CN", "SimSun", Georgia, serif';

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
  ctx.fillText('LEGADOBOX  ·  READING JOURNAL', pad, 102);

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

  // 2. Open Hero Stats (y = 236 .. 462)
  ctx.fillStyle = P.muted;
  ctx.font = `600 22px ${sans}`;
  ctx.fillText('累计阅读时长', pad, 254);

  if (data.finishedCount > 0) {
    ctx.textAlign = 'right';
    ctx.fillStyle = P.inkSoft;
    ctx.fillText(`已读完 ${data.finishedCount} 本`, W - pad, 254);
    ctx.textAlign = 'left';
  }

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

  // 3. 26-Week Monochrome Heatmap (y = 508 .. 826)
  ctx.fillStyle = P.ink;
  ctx.font = `700 25px ${sans}`;
  ctx.fillText('半年阅读足迹', pad, 522);

  // Legend neatly on the right side of the header row (zero overlap with squares)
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

  // Compute exact cell pitch to span full innerW evenly across 26 weeks
  const cols = 26;
  const gapX = 11;
  const cellW = Math.floor((innerW - gapX * (cols - 1)) / cols);
  const stepX = cellW + gapX;
  const gridLeft = pad + Math.floor((innerW - (cols * cellW + (cols - 1) * gapX)) / 2);
  const monthY = 558;
  const gridTop = 574;
  const gapY = 9;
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

  const hmBottom = gridTop + 7 * cellW + 6 * gapY;
  drawRule(ctx, pad, hmBottom + 34, W - pad, P.line, 1.5);

  // 4. Editorial Top 3 Book Rows (y = hmBottom + 66 .. )
  const topHeadY = hmBottom + 76;
  ctx.fillStyle = P.ink;
  ctx.font = `700 25px ${sans}`;
  ctx.fillText('精读排行', pad, topHeadY);

  ctx.fillStyle = P.muted;
  ctx.font = `500 20px ${sans}`;
  ctx.textAlign = 'right';
  ctx.fillText('TOP 3', W - pad, topHeadY);
  ctx.textAlign = 'left';

  const rowStartY = topHeadY + 26;
  const rowH = 114;
  const rowGap = 16;
  const books = data.books;
  const maxBookSec = Math.max(1, ...books.map(b => b.sec || 0));

  if (!books.length) {
    ctx.fillStyle = P.muted;
    ctx.font = `500 23px ${sans}`;
    ctx.fillText('暂无单本阅读记录', pad, rowStartY + 54);
  } else {
    books.forEach((b, idx) => {
      const ry = rowStartY + idx * (rowH + rowGap);

      // Rank numeral outside left of cover (never overlaps cover title)
      ctx.fillStyle = idx === 0 ? P.accent : P.muted;
      ctx.font = `700 24px ${serif}`;
      ctx.fillText(`0${idx + 1}`, pad, ry + 62);

      const covX = pad + 54;
      const covY = ry + 4;
      const covW = 76;
      const covH = 104;
      const img = b.hasCover ? getCoverImageCached(b.coverFile) : null;
      if (img) {
        ctx.save();
        roundRectPath(ctx, covX, covY, covW, covH, 8);
        ctx.clip();
        const ir = img.width / Math.max(1, img.height);
        const cr = covW / covH;
        let dw = covW, dh = covH, dx = covX, dy = covY;
        if (ir > cr) {
          dh = covH; dw = dh * ir; dx = covX - (dw - covW) / 2;
        } else {
          dw = covW; dh = dw / ir; dy = covY - (dh - covH) / 2;
        }
        ctx.drawImage(img, dx, dy, dw, dh);
        ctx.restore();
        roundRectPath(ctx, covX, covY, covW, covH, 8);
        ctx.strokeStyle = P.line;
        ctx.lineWidth = 1.5;
        ctx.stroke();
      } else {
        fillRoundRect(ctx, covX, covY, covW, covH, 8, P.paperSoft, P.line);
        // Subtle vertical spine crease
        ctx.beginPath();
        ctx.moveTo(covX + 10, covY + 12);
        ctx.lineTo(covX + 10, covY + covH - 12);
        ctx.strokeStyle = P.line;
        ctx.lineWidth = 1.5;
        ctx.stroke();

        ctx.fillStyle = P.ink;
        ctx.font = `700 17px ${serif}`;
        const miniLines = wrapCanvasText(ctx, b.name, covW - 22, 3);
        miniLines.forEach((ln, li) => {
          ctx.fillText(ln, covX + 16, covY + 34 + li * 21);
        });
      }

      // Meta right of cover
      const metaX = covX + covW + 24;
      const metaW = W - pad - metaX;
      const durText = fmtReadingTime(b.sec);

      ctx.font = `600 22px ${sans}`;
      const durW = ctx.measureText(durText).width + 20;
      ctx.fillStyle = P.inkSoft;
      ctx.textAlign = 'right';
      ctx.fillText(durText, W - pad, ry + 36);
      ctx.textAlign = 'left';

      ctx.fillStyle = P.ink;
      ctx.font = `700 26px ${sans}`;
      const titleLines = wrapCanvasText(ctx, b.name, metaW - durW, 1);
      ctx.fillText(titleLines[0] || '', metaX, ry + 36);

      ctx.fillStyle = P.muted;
      ctx.font = `500 20px ${sans}`;
      const authorStr = b.author || '本地书籍';
      const aLines = wrapCanvasText(ctx, authorStr, metaW, 1);
      ctx.fillText(aLines[0] || '', metaX, ry + 68);

      // Monochrome proportion bar
      const barY = ry + 90;
      fillRoundRect(ctx, metaX, barY, metaW, 5, 3, P.paperSoft, null);
      const ratio = Math.max(0.06, Math.min(1, (b.sec || 0) / maxBookSec));
      fillRoundRect(ctx, metaX, barY, Math.round(metaW * ratio), 5, 3, idx === 0 ? P.ink : P.hm[3], null);
    });
  }

  // 5. Literary Excerpt Block (Quote + Personal Note clearly separated)
  if (S.reportShowQuote) {
    const qY = 1280;
    const qH = 224;
    fillRoundRect(ctx, pad, qY, innerW, qH, 14, P.paperSoft, null);
    // Left vertical bar
    fillRoundRect(ctx, pad + 26, qY + 30, 4, qH - 60, 2, P.accent, null);

    const hasCustom = !!quoteObj;
    const qText = hasCustom
      ? (quoteObj.quote || quoteObj.note)
      : '阅读不是为了雄辩与驳斥，也不是为了轻信与盲从，而是为了思考与权衡。';
    const pNote = (hasCustom && quoteObj.quote && quoteObj.note) ? quoteObj.note : '';
    const srcText = hasCustom ? `—— 《${quoteObj.bookName}》` : '—— 弗朗西斯·培根';

    ctx.fillStyle = P.ink;
    ctx.font = `500 25px ${serif}`;
    const qLines = wrapCanvasText(ctx, qText, innerW - 92, pNote ? 2 : 3);
    qLines.forEach((ln, li) => {
      ctx.fillText(ln, pad + 52, qY + 60 + li * 36);
    });

    if (pNote) {
      const noteY = qY + 60 + qLines.length * 36 + 8;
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

  // 6. Footer
  drawRule(ctx, pad, H - 78, W - pad, P.line, 1.5);
  ctx.fillStyle = P.muted;
  ctx.font = `500 20px ${sans}`;
  ctx.fillText(new Date().toLocaleDateString('zh-CN'), pad, H - 44);
  ctx.textAlign = 'right';
  ctx.fillText('LegadoBox · 私人阅读志', W - pad, H - 44);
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
    a.download = `legadobox-report-${S.reportPeriod || 'summary'}.png`;
    document.body.appendChild(a);
    a.click();
    a.remove();
    setTimeout(() => URL.revokeObjectURL(url), 1500);
    toast('阅读报告长图已导出', 'ok');
  }, 'image/png');
}
