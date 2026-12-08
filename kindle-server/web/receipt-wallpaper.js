/* Thermal Reading Receipt Wallpaper Generator for Kindle Legado */
const RECEIPT_STATE = {
  showNote: true,
  notes: [],
  noteIdx: 0,
  notesBookId: '',
  applying: false,
  typewriterStatus: 'idle', // idle | loading | ready | err
  typewriterPromise: null,
  kindleSerifFamily: '',
  kindleSerifLoadedName: '',
  kindleSerifLoading: false,
  kindleSerifPromise: null,
  logoStatus: 'idle', // idle | loading | ready | err
  logoPromise: null,
  logoImg: null,
  coverCache: {}
};

const RECEIPT_SERIF_PRIMARY_RE = /(汇文|huiwen|明朝|mincho|古籍)/i;
const RECEIPT_SERIF_SECONDARY_RE = /(臻宋|书宋|标宋|方正.*宋|思源宋|宋体|song|serif)/i;
const RECEIPT_BASE_SERIF = '"Songti SC", "STSong", "Noto Serif SC", "Source Han Serif SC", "Source Han Serif CN", "SimSun", Georgia, serif';
const RECEIPT_KIN_HEAD = /^[）)》」』】〕〉\]｝}.,，。、；;：:！？!?…—·～~]/;
const RECEIPT_KIN_TAIL = /^[（(《「『【〔〈\[｛{]$/;

function pickReceiptKindleSerifFont() {
  const fonts = Array.isArray(S.fonts) ? S.fonts : [];
  const match = (re) => fonts.find(it => re.test(it.displayName || '') || re.test(it.name || ''));
  return match(RECEIPT_SERIF_PRIMARY_RE) || match(RECEIPT_SERIF_SECONDARY_RE) || null;
}

function receiptStampFont() {
  const parts = [];
  if (RECEIPT_STATE.typewriterStatus === 'ready') parts.push('"ReceiptTypewriter"');
  if (RECEIPT_STATE.kindleSerifFamily) parts.push(`"${RECEIPT_STATE.kindleSerifFamily}"`);
  parts.push(RECEIPT_BASE_SERIF);
  return parts.join(', ');
}

function receiptBodySerif() {
  if (RECEIPT_STATE.kindleSerifFamily) {
    return `"${RECEIPT_STATE.kindleSerifFamily}", ${RECEIPT_BASE_SERIF}`;
  }
  return RECEIPT_BASE_SERIF;
}

function ensureReceiptTypewriterFont() {
  if (RECEIPT_STATE.typewriterStatus === 'ready') return Promise.resolve();
  if (RECEIPT_STATE.typewriterPromise) return RECEIPT_STATE.typewriterPromise;
  const modal = document.getElementById('receiptWpModal');
  const url = modal?.dataset?.fontUrl || '/assets/receipt-typewriter.woff2';
  if (typeof FontFace !== 'function' || !document.fonts) {
    RECEIPT_STATE.typewriterStatus = 'err';
    return Promise.resolve();
  }
  RECEIPT_STATE.typewriterStatus = 'loading';
  const ff = new FontFace('ReceiptTypewriter', `url("${url}")`);
  RECEIPT_STATE.typewriterPromise = ff.load().then(loaded => {
    document.fonts.add(loaded);
    RECEIPT_STATE.typewriterStatus = 'ready';
  }).catch(() => {
    RECEIPT_STATE.typewriterStatus = 'err';
  });
  return RECEIPT_STATE.typewriterPromise;
}

function ensureReceiptKindleSerifFont() {
  const candidate = pickReceiptKindleSerifFont();
  if (!candidate) {
    RECEIPT_STATE.kindleSerifLoading = false;
    updateReceiptControlsUI();
    return Promise.resolve();
  }
  if (RECEIPT_STATE.kindleSerifLoadedName === candidate.name && RECEIPT_STATE.kindleSerifFamily) {
    RECEIPT_STATE.kindleSerifLoading = false;
    updateReceiptControlsUI();
    return Promise.resolve();
  }
  if (RECEIPT_STATE.kindleSerifLoadedName === candidate.name && RECEIPT_STATE.kindleSerifPromise) {
    return RECEIPT_STATE.kindleSerifPromise;
  }
  if (typeof FontFace !== 'function' || !document.fonts) return Promise.resolve();

  const targetName = candidate.name;
  RECEIPT_STATE.kindleSerifLoadedName = targetName;
  RECEIPT_STATE.kindleSerifLoading = true;
  updateReceiptControlsUI();

  const fam = 'ReceiptKindleSerif_' + Date.now();
  const ff = new FontFace(fam, `url("/api/fonts/file?name=${encodeURIComponent(targetName)}")`, {
    weight: 'normal',
    style: 'normal'
  });
  const loadTask = ff.load().then(loaded => {
    document.fonts.add(loaded);
    if (RECEIPT_STATE.kindleSerifLoadedName === targetName) {
      RECEIPT_STATE.kindleSerifFamily = fam;
      RECEIPT_STATE.kindleSerifLoading = false;
      updateReceiptControlsUI();
      if (document.getElementById('receiptWpModal')?.classList.contains('is-open')) {
        renderReceiptWallpaper();
      }
    }
  }).catch(() => {
    if (RECEIPT_STATE.kindleSerifLoadedName === targetName) {
      RECEIPT_STATE.kindleSerifLoadedName = '';
      RECEIPT_STATE.kindleSerifPromise = null;
      RECEIPT_STATE.kindleSerifLoading = false;
      updateReceiptControlsUI();
    }
  });

  RECEIPT_STATE.kindleSerifPromise = loadTask;
  return loadTask;
}

function ensureReceiptLogo() {
  if (RECEIPT_STATE.logoStatus === 'ready') return Promise.resolve();
  if (RECEIPT_STATE.logoPromise) return RECEIPT_STATE.logoPromise;
  const modal = document.getElementById('receiptWpModal');
  const url = modal?.dataset?.logoUrl || '/assets/legado-logo.png';
  RECEIPT_STATE.logoStatus = 'loading';
  RECEIPT_STATE.logoPromise = new Promise(resolve => {
    const img = new Image();
    img.onload = () => {
      RECEIPT_STATE.logoImg = img;
      RECEIPT_STATE.logoStatus = 'ready';
      resolve();
    };
    img.onerror = () => {
      RECEIPT_STATE.logoStatus = 'err';
      resolve();
    };
    img.src = url;
  });
  return RECEIPT_STATE.logoPromise;
}

function getReceiptCoverImage(coverFile) {
  if (!coverFile) return null;
  const cached = RECEIPT_STATE.coverCache[coverFile];
  if (cached) return cached.status === 'ok' ? cached.img : null;
  const img = new Image();
  img.crossOrigin = 'anonymous';
  RECEIPT_STATE.coverCache[coverFile] = { status: 'loading', img };
  img.onload = () => {
    RECEIPT_STATE.coverCache[coverFile].status = 'ok';
    if (document.getElementById('receiptWpModal')?.classList.contains('is-open')) {
      renderReceiptWallpaper();
    }
  };
  img.onerror = () => {
    RECEIPT_STATE.coverCache[coverFile].status = 'err';
  };
  img.src = '/api/shelf/cover?file=' + encodeURIComponent(coverFile);
  return null;
}

function getCurrentReceiptBook() {
  const list = Array.isArray(S.shelf) ? S.shelf.slice() : [];
  if (list.length) {
    list.sort((a, b) => {
      const la = Number(a.lastOpened || 0);
      const lb = Number(b.lastOpened || 0);
      if (lb !== la) return lb - la;
      if (!!b.pinned !== !!a.pinned) return b.pinned ? 1 : -1;
      return String(a.name || '').localeCompare(String(b.name || ''), 'zh-CN');
    });
    return list[0];
  }
  if (S.status?.recentBook?.id || S.status?.recentBook?.name) {
    return {
      id: S.status.recentBook.id || '',
      name: S.status.recentBook.name || '暂无在读书籍',
      author: S.status.recentBook.author || '',
      coverFile: S.status.recentBook.coverFile || '',
      hasCover: !!S.status.recentBook.hasCover,
      progressPct: Number(S.status.recentBook.progressPct || 0),
      finished: !!S.status.recentBook.finished
    };
  }
  return {
    id: '',
    name: '暂无在读书籍',
    author: '',
    progressPct: 0,
    hasCover: false
  };
}

function extractReceiptNotes(items) {
  const out = [];
  (items || []).forEach(it => {
    if (!it || it.kind === 'bookmark') return;
    const quote = String(it.quote || '').replace(/\s+/g, ' ').trim();
    const note = String(it.note || '').replace(/\s+/g, ' ').trim();
    if (quote.length < 2 && note.length < 2) return;
    out.push({ quote, note });
  });
  return out;
}

async function loadReceiptNotesForBook(bookId) {
  RECEIPT_STATE.notesBookId = bookId || '';
  RECEIPT_STATE.notes = [];
  RECEIPT_STATE.noteIdx = 0;

  if (!bookId) {
    renderReceiptWallpaper();
    return;
  }

  try {
    const r = await fetch('/api/shelf/annotations?id=' + encodeURIComponent(bookId), { cache: 'no-store' });
    if (r.status === 401) { showAuthGate(); return; }
    if (r.ok) {
      const d = await r.json();
      if (d && d.ok) {
        if (S.shelfAnnCache) S.shelfAnnCache[bookId] = d;
        if (RECEIPT_STATE.notesBookId !== bookId) return;
        const bookNotes = extractReceiptNotes(d.items);
        RECEIPT_STATE.notes = bookNotes;
        if (bookNotes.length > 0) {
          RECEIPT_STATE.noteIdx = Math.floor(Math.random() * bookNotes.length);
        }
      }
    }
  } catch {
  } finally {
    if (RECEIPT_STATE.notesBookId === bookId) {
      renderReceiptWallpaper();
    }
  }
}

function updateReceiptControlsUI() {
  const resChip = document.getElementById('receiptWpRes');
  const noteSwitch = document.getElementById('receiptNoteSwitch');
  const applyBtn = document.getElementById('receiptApplyBtn');

  const { w, h } = parseKindleScreenSize();
  if (resChip) resChip.textContent = `${w}×${h}`;

  if (noteSwitch) {
    noteSwitch.classList.toggle('is-on', !!RECEIPT_STATE.showNote);
    noteSwitch.setAttribute('aria-checked', RECEIPT_STATE.showNote ? 'true' : 'false');
  }

  if (applyBtn) {
    if (RECEIPT_STATE.applying) {
      applyBtn.disabled = true;
      applyBtn.textContent = '应用中…';
    } else if (RECEIPT_STATE.kindleSerifLoading) {
      applyBtn.disabled = true;
      applyBtn.textContent = '字体加载中…';
    } else {
      applyBtn.disabled = false;
      applyBtn.textContent = '设为壁纸';
    }
  }
}

async function openReceiptWallpaperModal() {
  openModal('receiptWpModal');
  updateReceiptControlsUI();

  // Start font load immediately if S.fonts is already populated so the button reflects loading state right away.
  ensureReceiptKindleSerifFont();

  const tasks = [
    ensureReceiptTypewriterFont(),
    ensureReceiptLogo()
  ];
  if (typeof loadBooks === 'function') tasks.push(loadBooks());
  if (typeof loadReadingStats === 'function') tasks.push(loadReadingStats(true));
  if (typeof loadFonts === 'function') tasks.push(loadFonts());

  await Promise.allSettled(tasks);
  ensureReceiptKindleSerifFont();

  const book = getCurrentReceiptBook();
  updateReceiptControlsUI();
  renderReceiptWallpaper();
  loadReceiptNotesForBook(book.id);
}

function toggleReceiptNote() {
  RECEIPT_STATE.showNote = !RECEIPT_STATE.showNote;
  if (RECEIPT_STATE.showNote && RECEIPT_STATE.notes.length > 1) {
    let next = Math.floor(Math.random() * RECEIPT_STATE.notes.length);
    if (next === RECEIPT_STATE.noteIdx) {
      next = (RECEIPT_STATE.noteIdx + 1) % RECEIPT_STATE.notes.length;
    }
    RECEIPT_STATE.noteIdx = next;
  }
  updateReceiptControlsUI();
  renderReceiptWallpaper();
}

function getReceiptBookRecord() {
  const book = getCurrentReceiptBook();
  const rs = S.readingStats || {};
  const stRt = S.status?.readingTime || {};
  const todayStr = (rs.today && /^\d{8}$/.test(rs.today)) ? rs.today : fmtYmdDate(new Date());
  const todaySec = Math.max(0, Number(rs.todaySec ?? stRt.todaySec ?? 0));

  let bookTotalSec = 0;
  if (book.id && Array.isArray(rs.books)) {
    const matched = rs.books.find(it => it.id === book.id);
    if (matched) bookTotalSec = Math.max(0, Number(matched.totalSec || 0));
  }

  return { book, todayStr, todaySec, bookTotalSec };
}

function drawBlurredGrayBackdrop(ctx, coverImg, W, H) {
  ctx.fillStyle = '#252525';
  ctx.fillRect(0, 0, W, H);

  if (!coverImg || !coverImg.width || !coverImg.height) {
    const grad = ctx.createLinearGradient(0, 0, 0, H);
    grad.addColorStop(0, '#1F1F1F');
    grad.addColorStop(0.5, '#2E2E2E');
    grad.addColorStop(1, '#1D1D1D');
    ctx.fillStyle = grad;
    ctx.fillRect(0, 0, W, H);
    return;
  }

  // Downsample -> grayscale -> upsample creates a reliable soft blur across all browsers (incl. iOS Safari).
  const dw = Math.max(48, Math.round(W / 12));
  const dh = Math.max(64, Math.round(H / 12));
  const blurCanvas = document.createElement('canvas');
  blurCanvas.width = dw;
  blurCanvas.height = dh;
  const bctx = blurCanvas.getContext('2d');
  if (!bctx) return;

  const ir = coverImg.width / coverImg.height;
  const cr = dw / dh;
  let drawW = dw, drawH = dh, drawX = 0, drawY = 0;
  if (ir > cr) {
    drawH = dh;
    drawW = dh * ir;
    drawX = (dw - drawW) / 2;
  } else {
    drawW = dw;
    drawH = dw / ir;
    drawY = (dh - drawH) / 2;
  }
  bctx.drawImage(coverImg, drawX, drawY, drawW, drawH);

  try {
    const imgData = bctx.getImageData(0, 0, dw, dh);
    const data = imgData.data;
    for (let i = 0; i < data.length; i += 4) {
      const lum = 0.299 * data[i] + 0.587 * data[i + 1] + 0.114 * data[i + 2];
      // Compress highlights so white covers still leave a moody dark backdrop around the ticket.
      const toned = Math.round(18 + lum * 0.42);
      data[i] = toned;
      data[i + 1] = toned;
      data[i + 2] = toned;
    }
    bctx.putImageData(imgData, 0, 0);
  } catch {}

  ctx.save();
  ctx.imageSmoothingEnabled = true;
  ctx.imageSmoothingQuality = 'high';
  ctx.drawImage(blurCanvas, 0, 0, dw, dh, 0, 0, W, H);
  ctx.fillStyle = 'rgba(18, 18, 18, 0.34)';
  ctx.fillRect(0, 0, W, H);
  ctx.restore();
}

function drawReceiptLogoMark(ctx, x, y, size) {
  const img = RECEIPT_STATE.logoImg;
  if (img && img.width && img.height) {
    // Official 0.4.0 launch-icon.png is 256x256 with white margin; icon bounds are (40,32)-(205,223).
    const sx = Math.round(img.width * 34 / 256);
    const sy = Math.round(img.height * 26 / 256);
    const sw = Math.round(img.width * 180 / 256);
    const sh = Math.round(img.height * 204 / 256);
    const drawW = Math.round(size * (sw / sh));
    ctx.drawImage(img, sx, sy, sw, sh, x, y, drawW, size);
    return drawW;
  }
  // Vector fallback matching 0.4.0 dark book + bookmark ribbon icon.
  const w = Math.round(size * 0.86);
  fillRoundRect(ctx, x, y, w, size, Math.round(size * 0.14), '#1C1C1C', null);
  ctx.fillStyle = '#FFFFFF';
  ctx.fillRect(x + Math.round(w * 0.64), y, Math.round(w * 0.18), Math.round(size * 0.28));
  ctx.fillRect(x + Math.round(w * 0.22), y + Math.round(size * 0.34), Math.round(w * 0.44), Math.round(size * 0.08));
  ctx.fillStyle = '#B8B8B8';
  ctx.fillRect(x + Math.round(w * 0.22), y + Math.round(size * 0.48), Math.round(w * 0.34), Math.round(size * 0.07));
  fillRoundRect(ctx, x + Math.round(w * 0.18), y + Math.round(size * 0.72), Math.round(w * 0.72), Math.round(size * 0.2), Math.round(size * 0.06), '#EAEAEA', null);
  return w;
}

function drawGrayscaleCover(ctx, img, x, y, w, h, radius, book, bodySerif, s) {
  ctx.save();
  roundRectPath(ctx, x, y, w, h, radius);
  ctx.clip();

  if (img && img.width && img.height) {
    const tmpW = Math.max(120, Math.round(w));
    const tmpH = Math.max(160, Math.round(h));
    const off = document.createElement('canvas');
    off.width = tmpW;
    off.height = tmpH;
    const octx = off.getContext('2d');
    if (octx) {
      octx.fillStyle = '#F2F2F2';
      octx.fillRect(0, 0, tmpW, tmpH);
      const ir = img.width / img.height;
      const cr = tmpW / tmpH;
      let dw = tmpW, dh = tmpH, dx = 0, dy = 0;
      if (ir > cr) {
        dh = tmpH; dw = dh * ir; dx = (tmpW - dw) / 2;
      } else {
        dw = tmpW; dh = dw / ir; dy = (tmpH - dh) / 2;
      }
      octx.drawImage(img, dx, dy, dw, dh);
      try {
        const id = octx.getImageData(0, 0, tmpW, tmpH);
        const px = id.data;
        for (let i = 0; i < px.length; i += 4) {
          let lum = 0.299 * px[i] + 0.587 * px[i + 1] + 0.114 * px[i + 2];
          // Mild e-ink contrast curve.
          lum = Math.max(0, Math.min(255, Math.round((lum - 128) * 1.12 + 128)));
          px[i] = lum;
          px[i + 1] = lum;
          px[i + 2] = lum;
        }
        octx.putImageData(id, 0, 0);
      } catch {}
      ctx.drawImage(off, x, y, w, h);
    }
  } else {
    ctx.fillStyle = '#F3F3F1';
    ctx.fillRect(x, y, w, h);
    ctx.beginPath();
    ctx.moveTo(x + Math.round(20 * s), y + Math.round(16 * s));
    ctx.lineTo(x + Math.round(20 * s), y + h - Math.round(16 * s));
    ctx.strokeStyle = '#CFCFC9';
    ctx.lineWidth = Math.max(1, 1.5 * s);
    ctx.stroke();

    ctx.fillStyle = '#181818';
    const titleSize = Math.round(28 * s);
    ctx.font = `700 ${titleSize}px ${bodySerif}`;
    const cLines = wrapReceiptText(ctx, book.name || '暂无书名', w - Math.round(52 * s), 5);
    cLines.forEach((ln, idx) => {
      ctx.fillText(ln, x + Math.round(32 * s), y + Math.round(64 * s) + idx * Math.round(38 * s));
    });
    if (book.author) {
      ctx.fillStyle = '#666666';
      ctx.font = `500 ${Math.round(18 * s)}px ${bodySerif}`;
      const aLines = wrapReceiptText(ctx, book.author, w - Math.round(52 * s), 1);
      if (aLines[0]) ctx.fillText(aLines[0], x + Math.round(32 * s), y + h - Math.round(28 * s));
    }
  }
  ctx.restore();

  roundRectPath(ctx, x, y, w, h, radius);
  ctx.strokeStyle = '#C8C8C8';
  ctx.lineWidth = Math.max(1, 1.5 * s);
  ctx.stroke();
}

function getDurationSegments(sec) {
  const n = Math.max(0, Math.round(Number(sec || 0)));
  if (n <= 0) return [{ text: '0', num: true }, { text: ' 分钟', num: false }];
  if (n < 60) return [{ text: String(n), num: true }, { text: ' 秒', num: false }];
  const totalMin = Math.floor(n / 60);
  const h = Math.floor(totalMin / 60);
  const m = totalMin % 60;
  if (h > 0) {
    if (m > 0) {
      return [
        { text: String(h), num: true },
        { text: ' 小时 ', num: false },
        { text: String(m), num: true },
        { text: ' 分', num: false }
      ];
    }
    return [{ text: String(h), num: true }, { text: ' 小时', num: false }];
  }
  return [{ text: String(m), num: true }, { text: ' 分钟', num: false }];
}

function drawReceiptDurationValue(ctx, sec, x, baseline, maxW, stampFont, bodySerif, s) {
  const segs = getDurationSegments(sec);
  let numSize = Math.round(48 * s);
  let unitSize = Math.round(27 * s);

  const measureTotal = (ns, us) => {
    let total = 0;
    segs.forEach(seg => {
      ctx.font = seg.num ? `400 ${ns}px ${stampFont}` : `700 ${us}px ${bodySerif}`;
      total += ctx.measureText(seg.text).width;
    });
    return total;
  };

  let width = measureTotal(numSize, unitSize);
  while (width > maxW && numSize > Math.round(28 * s)) {
    numSize -= Math.max(2, Math.round(2 * s));
    unitSize = Math.round(numSize * 0.56);
    width = measureTotal(numSize, unitSize);
  }

  let curX = x;
  ctx.fillStyle = '#0D0D0D';
  segs.forEach(seg => {
    ctx.font = seg.num ? `400 ${numSize}px ${stampFont}` : `700 ${unitSize}px ${bodySerif}`;
    ctx.fillText(seg.text, curX, baseline);
    curX += ctx.measureText(seg.text).width;
  });
}

function fmtCompactDuration(sec) {
  const n = Math.max(0, Math.round(Number(sec || 0)));
  const totalMin = Math.max(1, Math.floor(n / 60));
  const h = Math.floor(totalMin / 60);
  const m = totalMin % 60;
  if (h > 0) return m > 0 ? `${h} 小时 ${m} 分` : `${h} 小时`;
  return `${m} 分钟`;
}

function drawReceiptBarcode(ctx, x, y, w, h, seedStr) {
  // Deterministic 32-bit FNV-1a + xorshift32 to build sharp Code-128-style bars.
  let hval = 2166136261;
  for (let i = 0; i < seedStr.length; i++) {
    hval ^= seedStr.charCodeAt(i);
    hval = Math.imul(hval, 16777619) >>> 0;
  }
  let state = hval || 135792468;
  const nextRand = () => {
    state ^= state << 13;
    state ^= state >>> 17;
    state ^= state << 5;
    return (state >>> 0) / 4294967296;
  };

  const modules = [2, 1, 1, 2, 1, 4]; // start guard
  for (let i = 0; i < 48; i++) {
    const bar = 1 + Math.floor(nextRand() * 3.6);
    const sp = 1 + Math.floor(nextRand() * 2.8);
    modules.push(bar, sp);
  }
  modules.push(2, 3, 1, 1, 1, 2); // stop guard

  let totalUnits = 0;
  for (let i = 0; i < modules.length; i++) totalUnits += modules[i];

  const unitPx = w / totalUnits;
  let acc = 0;
  ctx.fillStyle = '#0D0D0D';
  for (let i = 0; i < modules.length; i++) {
    const nextAcc = acc + modules[i];
    if (i % 2 === 0) {
      const bx = Math.round(x + acc * unitPx);
      const bxEnd = Math.round(x + nextAcc * unitPx);
      const bw = Math.max(1, bxEnd - bx);
      ctx.fillRect(bx, Math.round(y), bw, Math.round(h));
    }
    acc = nextAcc;
  }
}

function wrapReceiptText(ctx, text, maxW, maxLines) {
  const chars = Array.from(String(text || '').replace(/\r?\n+/g, ' '));
  const lines = [];
  let line = '';
  for (let i = 0; i < chars.length; i++) {
    const ch = chars[i];
    const test = line + ch;
    if (ctx.measureText(test).width > maxW && line) {
      let nextLine = ch;
      const lineArr = Array.from(line);
      if (lineArr.length > 1) {
        if (RECEIPT_KIN_HEAD.test(ch)) {
          const moved = lineArr.pop();
          nextLine = moved + ch;
          if (lineArr.length > 1 && RECEIPT_KIN_TAIL.test(lineArr[lineArr.length - 1])) {
            nextLine = lineArr.pop() + nextLine;
          }
          line = lineArr.join('');
        } else if (RECEIPT_KIN_TAIL.test(lineArr[lineArr.length - 1])) {
          nextLine = lineArr.pop() + ch;
          line = lineArr.join('');
        }
      }
      lines.push(line);
      line = nextLine;
      if (maxLines && lines.length >= maxLines) {
        if (i < chars.length) {
          const lastArr = Array.from(lines[lines.length - 1]);
          while (lastArr.length > 1 && ctx.measureText(lastArr.join('') + '…').width > maxW) {
            lastArr.pop();
          }
          lines[lines.length - 1] = lastArr.join('') + '…';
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

function layoutRightBookBlock(ctx, book, noteObj, rightW, maxH, stampFont, bodySerif, s) {
  const eyeFontSize = Math.round(21 * s);
  let titleSize = Math.round(42 * s);
  let titleLines = [];
  for (const cand of [42, 36, 32, 28]) {
    titleSize = Math.round(cand * s);
    ctx.font = `700 ${titleSize}px ${bodySerif}`;
    const lines = wrapReceiptText(ctx, book.name || '暂无在读书籍', rightW, 2);
    titleLines = lines;
    const rawLen = Array.from(book.name || '').length;
    const lastLen = lines.length ? Array.from(lines[lines.length - 1]).length : 0;
    if (lines.length <= 2 && (rawLen <= 12 || !lines[1]?.endsWith('…')) && (lines.length === 1 || lastLen > 2)) break;
  }
  const titleLH = Math.round(titleSize * 1.24);

  const authorText = (book.author || '').trim();
  const authorSize = Math.round(20 * s);
  let authorLine = '';
  if (authorText) {
    ctx.font = `400 ${authorSize}px ${stampFont}`;
    authorLine = wrapReceiptText(ctx, authorText, rightW, 1)[0] || '';
  }

  let noteLines = [];
  let noteSize = Math.round(21 * s);
  let noteLH = Math.round(31 * s);
  let noteExtraLines = [];
  let noteExtraLH = Math.round(26 * s);

  if (RECEIPT_STATE.showNote && noteObj) {
    const quote = noteObj.quote || '';
    const note = noteObj.note || '';
    const mainText = quote ? `“${quote}”` : note;
    const secondary = (quote && note) ? `注：${note}` : '';

    const usedHeaderH =
      eyeFontSize + Math.round(14 * s) +
      titleLines.length * titleLH +
      (authorLine ? Math.round(34 * s) : Math.round(10 * s)) +
      Math.round(26 * s);

    const availNoteH = Math.max(Math.round(70 * s), maxH - usedHeaderH);
    const maxMainLines = secondary ? 3 : 5;

    for (const sz of [21, 19, 17]) {
      noteSize = Math.round(sz * s);
      noteLH = Math.round(noteSize * 1.46);
      ctx.font = `500 ${noteSize}px ${bodySerif}`;
      const candidateLines = wrapReceiptText(ctx, mainText, rightW, maxMainLines);

      let secLines = [];
      if (secondary) {
        ctx.font = `500 ${Math.round(noteSize * 0.9)}px ${bodySerif}`;
        secLines = wrapReceiptText(ctx, secondary, rightW, 2);
      }
      const needH =
        candidateLines.length * noteLH +
        (secLines.length ? Math.round(6 * s) + secLines.length * Math.round(noteSize * 1.32) : 0);

      noteLines = candidateLines;
      noteExtraLines = secLines;
      noteExtraLH = Math.round(noteSize * 1.32);
      if (needH <= availNoteH || sz === 17) break;
    }

    const maxAllowedMainH = availNoteH - (noteExtraLines.length ? noteExtraLines.length * noteExtraLH + Math.round(8 * s) : 0);
    while (noteLines.length > 1 && noteLines.length * noteLH > maxAllowedMainH) {
      noteLines.pop();
      const lastArr = Array.from(noteLines[noteLines.length - 1]);
      if (lastArr[lastArr.length - 1] !== '…') {
        if (lastArr.length > 1) lastArr.pop();
        noteLines[noteLines.length - 1] = lastArr.join('') + '…';
      }
    }
  }

  let totalH = eyeFontSize + Math.round(14 * s) + titleLines.length * titleLH;
  if (authorLine) totalH += Math.round(34 * s);
  if (noteLines.length) {
    totalH += Math.round(28 * s) + noteLines.length * noteLH;
    if (noteExtraLines.length) totalH += Math.round(6 * s) + noteExtraLines.length * noteExtraLH;
  }

  return {
    eyeFontSize,
    titleSize,
    titleLH,
    titleLines,
    authorSize,
    authorLine,
    noteSize,
    noteLH,
    noteLines,
    noteExtraLines,
    noteExtraLH,
    totalH
  };
}

function renderReceiptWallpaper() {
  const canvas = document.getElementById('receiptWpCanvas');
  if (!canvas) return;

  const { w: W, h: H } = parseKindleScreenSize();
  const s = W / 1072;
  if (canvas.width !== W || canvas.height !== H) {
    canvas.width = W;
    canvas.height = H;
  }
  canvas.style.aspectRatio = `${W} / ${H}`;
  const ctx = canvas.getContext('2d');
  if (!ctx) return;

  const stampFont = receiptStampFont();
  const bodySerif = receiptBodySerif();
  const { book, todayStr, todaySec, bookTotalSec } = getReceiptBookRecord();
  const coverImg = book.hasCover ? getReceiptCoverImage(book.coverFile) : null;
  const noteObj = RECEIPT_STATE.notes.length
    ? RECEIPT_STATE.notes[RECEIPT_STATE.noteIdx % RECEIPT_STATE.notes.length]
    : null;

  // 1. Dark Blurred Cover Outer Backdrop
  drawBlurredGrayBackdrop(ctx, coverImg, W, H);

  // 2. White Receipt Sheet on offscreen canvas so scalloped cutouts & notches punch cleanly
  const ticket = document.createElement('canvas');
  ticket.width = W;
  ticket.height = H;
  const tctx = ticket.getContext('2d');
  if (!tctx) return;

  const cardX = Math.round(W * 0.016);
  const cardW = W - cardX * 2;
  const cardTop = Math.round(H * 0.024);
  const cardBottom = Math.round(H * 0.976);
  const cardH = cardBottom - cardTop;
  const notchY = Math.round(cardTop + cardH * 0.625);

  tctx.fillStyle = '#FFFFFF';
  tctx.fillRect(cardX, cardTop, cardW, cardH);

  const padX = Math.round(cardW * 0.052);
  const innerL = cardX + padX;
  const innerR = cardX + cardW - padX;
  const innerW = innerR - innerL;

  // --- A. Header Zone ---
  const dateDot = `${todayStr.slice(0, 4)}.${todayStr.slice(4, 6)}.${todayStr.slice(6, 8)}`;
  const logoY = cardTop + Math.round(38 * s);
  const logoSize = Math.round(46 * s);
  const drawnLogoW = drawReceiptLogoMark(tctx, innerL, logoY, logoSize);

  tctx.fillStyle = '#1E1E1E';
  tctx.font = `400 ${Math.round(21 * s)}px ${stampFont}`;
  tctx.fillText('KINDLE LEGADO', innerL + drawnLogoW + Math.round(14 * s), logoY + Math.round(31 * s));

  tctx.textAlign = 'right';
  tctx.fillText(`NO.${todayStr}`, innerR, logoY + Math.round(31 * s));
  tctx.textAlign = 'left';

  const titleY = logoY + logoSize + Math.round(58 * s);
  tctx.fillStyle = '#0D0D0D';
  tctx.font = `400 ${Math.round(58 * s)}px ${stampFont}`;
  tctx.fillText('READ RECEIPT', innerL, titleY);

  const subY = titleY + Math.round(40 * s);
  tctx.fillStyle = '#2B2B2B';
  tctx.font = `500 ${Math.round(22 * s)}px ${stampFont}`;
  tctx.fillText(`今日阅读轨迹  ·  ${dateDot}`, innerL, subY);

  const headRuleY = subY + Math.round(28 * s);
  drawRule(tctx, innerL, headRuleY, innerR, '#C8C8C8', Math.max(1, 1.5 * s));

  // --- B. Progress Zone (anchored above tear-line notchY) ---
  const pct = book.finished ? 100 : Math.max(0, Math.min(100, Math.round(Number(book.progressPct || 0))));
  const progSubY = notchY - Math.round(36 * s);
  const progBarY = notchY - Math.round(66 * s);
  const progHeadY = notchY - Math.round(92 * s);

  tctx.fillStyle = '#111111';
  tctx.font = `700 ${Math.round(24 * s)}px ${bodySerif}`;
  tctx.fillText('阅读进度', innerL, progHeadY);

  tctx.fillStyle = '#0D0D0D';
  tctx.font = `400 ${Math.round(36 * s)}px ${stampFont}`;
  tctx.textAlign = 'right';
  tctx.fillText(`${pct}%`, innerR, progHeadY);
  tctx.textAlign = 'left';

  const trackH = Math.max(3, Math.round(5 * s));
  const fillH = Math.max(6, Math.round(9 * s));
  tctx.fillStyle = '#C0C0C0';
  tctx.fillRect(innerL, progBarY + Math.round((fillH - trackH) / 2), innerW, trackH);
  if (pct > 0) {
    tctx.fillStyle = '#0D0D0D';
    tctx.fillRect(innerL, progBarY, Math.round((innerW * pct) / 100), fillH);
  }

  let leftProgressMeta = '';
  if (book.pageMode && book.chapterTotal > 0 && book.chapterIndex > 0) {
    leftProgressMeta = `${book.chapterIndex} / ${book.chapterTotal} 页`;
  } else if (book.chapterTotal > 0 && book.chapterIndex > 0) {
    leftProgressMeta = `第 ${book.chapterIndex} / ${book.chapterTotal} 章`;
  }

  let rightProgressMeta = '';
  if (book.finished) {
    rightProgressMeta = '已读完';
  } else if (bookTotalSec >= 300 && pct >= 5 && pct < 100) {
    const estRemainSec = Math.round((bookTotalSec * (100 - pct)) / pct);
    if (estRemainSec > 0 && estRemainSec < 1000 * 3600) {
      rightProgressMeta = `预计剩余 ${fmtCompactDuration(estRemainSec)}`;
    }
  }

  tctx.fillStyle = '#4A4A4A';
  tctx.font = `500 ${Math.round(19 * s)}px ${stampFont}`;
  if (leftProgressMeta) {
    tctx.fillText(leftProgressMeta, innerL, progSubY);
  }
  if (rightProgressMeta) {
    tctx.textAlign = 'right';
    tctx.fillText(rightProgressMeta, innerR, progSubY);
    tctx.textAlign = 'left';
  }

  // --- C. Middle Book Section (Cover LEFT, Name + Random Note RIGHT) ---
  const midTop = headRuleY + Math.round(30 * s);
  const midBottom = progHeadY - Math.round(52 * s);
  const availMidH = Math.max(Math.round(240 * s), midBottom - midTop);

  let covW = Math.round(innerW * 0.32);
  let covH = Math.round(covW * 1.36);
  if (covH > availMidH) {
    covH = availMidH;
    covW = Math.round(covH / 1.36);
  }
  const covX = innerL;
  const covY = midTop + Math.max(0, Math.round((availMidH - covH) / 2));

  drawGrayscaleCover(tctx, coverImg, covX, covY, covW, covH, Math.round(4 * s), book, bodySerif, s);

  const rightX = covX + covW + Math.round(34 * s);
  const rightW = innerR - rightX;
  const rightMaxH = Math.min(covH + Math.round(10 * s), midBottom - covY);
  const rLayout = layoutRightBookBlock(tctx, book, noteObj, rightW, rightMaxH, stampFont, bodySerif, s);

  const rightStartTop = covY + Math.max(0, Math.round((covH - rLayout.totalH) * 0.42));
  let curY = rightStartTop + rLayout.eyeFontSize;

  tctx.fillStyle = '#333333';
  tctx.font = `700 ${rLayout.eyeFontSize}px ${bodySerif}`;
  tctx.fillText('当前阅读', rightX, curY);
  curY += Math.round(14 * s) + rLayout.titleSize;

  tctx.fillStyle = '#0D0D0D';
  tctx.font = `700 ${rLayout.titleSize}px ${bodySerif}`;
  rLayout.titleLines.forEach((ln, idx) => {
    tctx.fillText(ln, rightX, curY + idx * rLayout.titleLH);
  });
  curY += (rLayout.titleLines.length - 1) * rLayout.titleLH;

  if (rLayout.authorLine) {
    curY += Math.round(34 * s);
    tctx.fillStyle = '#555555';
    tctx.font = `400 ${rLayout.authorSize}px ${stampFont}`;
    tctx.fillText(rLayout.authorLine, rightX, curY);
  }

  if (rLayout.noteLines.length) {
    curY += Math.round(18 * s);
    tctx.fillStyle = '#222222';
    tctx.fillRect(rightX, curY, Math.round(32 * s), Math.max(2, Math.round(2.5 * s)));
    curY += Math.round(26 * s) + Math.round(rLayout.noteSize * 0.25);

    tctx.fillStyle = '#222222';
    tctx.font = `500 ${rLayout.noteSize}px ${bodySerif}`;
    rLayout.noteLines.forEach((ln, idx) => {
      tctx.fillText(ln, rightX, curY + idx * rLayout.noteLH);
    });
    curY += (rLayout.noteLines.length - 1) * rLayout.noteLH;

    if (rLayout.noteExtraLines.length) {
      curY += Math.round(8 * s);
      tctx.fillStyle = '#4A4A4A';
      tctx.font = `500 ${Math.round(rLayout.noteSize * 0.9)}px ${bodySerif}`;
      rLayout.noteExtraLines.forEach((ln, idx) => {
        tctx.fillText(ln, rightX, curY + (idx + 1) * rLayout.noteExtraLH - Math.round(6 * s));
      });
    }
  }

  // --- D. Tear Line ---
  tctx.save();
  tctx.beginPath();
  tctx.setLineDash([Math.round(10 * s), Math.round(8 * s)]);
  tctx.moveTo(cardX + Math.round(24 * s), notchY);
  tctx.lineTo(cardX + cardW - Math.round(24 * s), notchY);
  tctx.strokeStyle = '#9E9E9E';
  tctx.lineWidth = Math.max(1.5, 2 * s);
  tctx.stroke();
  tctx.restore();

  // --- E. Today Summary (LEFT: 今日阅读时长, RIGHT: 本书阅读时长) ---
  const sumHeadY = notchY + Math.round(58 * s);
  tctx.fillStyle = '#0D0D0D';
  tctx.font = `700 ${Math.round(27 * s)}px ${bodySerif}`;
  const sumZh = '今日摘要';
  tctx.fillText(sumZh, innerL, sumHeadY);
  const sumZhW = tctx.measureText(sumZh).width;
  tctx.font = `400 ${Math.round(25 * s)}px ${stampFont}`;
  tctx.fillText('SUMMARY', innerL + sumZhW + Math.round(14 * s), sumHeadY);

  const sumRuleY = sumHeadY + Math.round(20 * s);
  drawRule(tctx, innerL, sumRuleY, innerR, '#C8C8C8', Math.max(1, 1.5 * s));

  const midX = Math.round(cardX + cardW / 2);
  const colTop = sumRuleY + Math.round(30 * s);
  const colBot = colTop + Math.round(126 * s);

  tctx.beginPath();
  tctx.moveTo(midX, colTop);
  tctx.lineTo(midX, colBot);
  tctx.strokeStyle = '#9E9E9E';
  tctx.lineWidth = Math.max(1, 1.5 * s);
  tctx.stroke();

  const labelY = colTop + Math.round(24 * s);
  const valY = colTop + Math.round(104 * s);
  const leftMaxW = midX - innerL - Math.round(24 * s);
  const rightColX = midX + Math.round(34 * s);
  const rightMaxW = innerR - rightColX;

  tctx.fillStyle = '#333333';
  tctx.font = `500 ${Math.round(21 * s)}px ${bodySerif}`;
  tctx.fillText('今日阅读时长', innerL, labelY);
  tctx.fillText('本书阅读时长', rightColX, labelY);

  drawReceiptDurationValue(tctx, todaySec, innerL, valY, leftMaxW, stampFont, bodySerif, s);
  drawReceiptDurationValue(tctx, bookTotalSec, rightColX, valY, rightMaxW, stampFont, bodySerif, s);

  // --- F. Barcode & Footer ---
  const footTextY = cardBottom - Math.round(42 * s);
  const barcodeH = Math.round(76 * s);
  const barcodeY = footTextY - Math.round(40 * s) - barcodeH;

  const botDashY = Math.round((colBot + barcodeY) / 2);
  tctx.save();
  tctx.beginPath();
  tctx.setLineDash([Math.round(7 * s), Math.round(6 * s)]);
  tctx.moveTo(innerL, botDashY);
  tctx.lineTo(innerR, botDashY);
  tctx.strokeStyle = '#CCCCCC';
  tctx.lineWidth = Math.max(1, 1.5 * s);
  tctx.stroke();
  tctx.restore();

  const barcodeSeed = `${todayStr}|${book.id || book.name || 'legado'}`;
  drawReceiptBarcode(tctx, innerL, barcodeY, innerW, barcodeH, barcodeSeed);

  tctx.fillStyle = '#333333';
  tctx.font = `500 ${Math.round(19 * s)}px ${stampFont}`;
  tctx.textAlign = 'center';
  tctx.fillText(`阅读记录  ·  READING LOG  ·  ${todayStr}`, cardX + cardW / 2, footTextY);
  tctx.textAlign = 'left';

  // --- G. Punch Scalloped Perforation Edges & Side Tear Notches ---
  tctx.save();
  tctx.globalCompositeOperation = 'destination-out';

  const teethCount = Math.max(16, Math.round((cardW - 20 * s) / (42 * s)));
  const toothStep = cardW / teethCount;
  const toothR = 12 * s;
  for (let i = 0; i < teethCount; i++) {
    const cx = cardX + (i + 0.5) * toothStep;
    tctx.beginPath();
    tctx.arc(cx, cardTop, toothR, 0, Math.PI * 2);
    tctx.fill();

    tctx.beginPath();
    tctx.arc(cx, cardBottom, toothR, 0, Math.PI * 2);
    tctx.fill();
  }

  const notchR = 20 * s;
  tctx.beginPath();
  tctx.arc(cardX, notchY, notchR, 0, Math.PI * 2);
  tctx.fill();
  tctx.beginPath();
  tctx.arc(cardX + cardW, notchY, notchR, 0, Math.PI * 2);
  tctx.fill();
  tctx.restore();

  // Composite finished receipt ticket with subtle drop shadow
  ctx.save();
  ctx.shadowColor = 'rgba(0, 0, 0, 0.36)';
  ctx.shadowBlur = Math.round(24 * s);
  ctx.shadowOffsetY = Math.round(6 * s);
  ctx.drawImage(ticket, 0, 0);
  ctx.restore();
}

function receiptCanvasToPngBlob(canvas) {
  return new Promise(resolve => {
    if (!canvas) { resolve(null); return; }
    canvas.toBlob(blob => resolve(blob), 'image/png');
  });
}

async function applyReceiptWallpaper() {
  if (RECEIPT_STATE.applying || RECEIPT_STATE.kindleSerifLoading) return;
  const canvas = document.getElementById('receiptWpCanvas');
  if (!canvas) return;

  RECEIPT_STATE.applying = true;
  updateReceiptControlsUI();

  try {
    if (RECEIPT_STATE.kindleSerifPromise) {
      try { await RECEIPT_STATE.kindleSerifPromise; } catch {}
    }
    renderReceiptWallpaper();
    const blob = await receiptCanvasToPngBlob(canvas);
    if (!blob) throw new Error('生成壁纸图片失败');

    const fd = new FormData();
    fd.append('file', blob, 'reading-receipt.png');
    const upResp = await fetch('/api/wallpapers', { method: 'POST', body: fd });
    if (upResp.status === 401) { showAuthGate(); return; }
    const upData = await upResp.json().catch(() => ({}));
    if (!upResp.ok || !upData.ok) throw new Error(upData.error || '上传壁纸失败');

    const fileName = upData.fileName || 'reading-receipt.png';
    const patchResp = await fetch('/api/wallpapers', {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ mode: 2, rotate: false, name: fileName })
    });
    if (patchResp.status === 401) { showAuthGate(); return; }
    const patchData = await patchResp.json().catch(() => ({}));
    if (!patchResp.ok || !patchData.ok) throw new Error(patchData.error || '应用壁纸配置失败');

    closeModal('receiptWpModal');
    if (typeof loadWallpapers === 'function') loadWallpapers();
    if (typeof refreshStatus === 'function') refreshStatus();
    toast('阅读小票已设为当前休眠壁纸，锁屏即生效', 'ok');
  } catch (e) {
    toast(e.message || '设置壁纸失败', 'err');
  } finally {
    RECEIPT_STATE.applying = false;
    updateReceiptControlsUI();
  }
}
