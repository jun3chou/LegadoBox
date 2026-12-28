/* Kindle-side Automatic Reading Receipt Wallpaper Switch & Template Generator */
const RECEIPT_TEMPLATE_VERSION = 3;

const RECEIPT_AUTO_STATE = {
  busy: false,
  busyDir: '', // 'enable' | 'disable' | ''
  typewriterStatus: 'idle', // idle | loading | ready | err
  typewriterPromise: null,
  kindleSerifFamily: '',
  kindleSerifLoadedName: '',
  kindleSerifPromise: null,
  logoStatus: 'idle', // idle | loading | ready | err
  logoPromise: null,
  logoImg: null
};

const RECEIPT_SERIF_PRIMARY_RE = /(汇文|huiwen|明朝|mincho|古籍)/i;
const RECEIPT_SERIF_SECONDARY_RE = /(臻宋|书宋|标宋|方正.*宋|思源宋|宋体|song|serif)/i;
const RECEIPT_BASE_SERIF = '"Songti SC", "STSong", "Noto Serif SC", "Source Han Serif SC", "Source Han Serif CN", "SimSun", Georgia, serif';

function pickReceiptKindleSerifFont() {
  const fonts = Array.isArray(S.fonts) ? S.fonts : [];
  const match = (re) => fonts.find(it => re.test(it.displayName || '') || re.test(it.name || ''));
  return match(RECEIPT_SERIF_PRIMARY_RE) || match(RECEIPT_SERIF_SECONDARY_RE) || null;
}

function isReceiptPrimarySerifFont(fontItem) {
  if (!fontItem) return false;
  return RECEIPT_SERIF_PRIMARY_RE.test(fontItem.displayName || '') || RECEIPT_SERIF_PRIMARY_RE.test(fontItem.name || '');
}

async function scanReceiptKindleFonts() {
  const r = await fetch('/api/fonts', { cache: 'no-store' }).catch(() => null);
  if (!r) return null;
  if (r.status === 401) {
    showAuthGate();
    return null;
  }
  const d = await r.json().catch(() => null);
  if (r.ok && d && Array.isArray(d.items)) {
    S.fonts = d.items;
  }
  return Array.isArray(S.fonts) ? S.fonts : null;
}

function receiptStampFont() {
  const parts = [];
  if (RECEIPT_AUTO_STATE.typewriterStatus === 'ready') parts.push('"ReceiptTypewriter"');
  if (RECEIPT_AUTO_STATE.kindleSerifFamily) parts.push(`"${RECEIPT_AUTO_STATE.kindleSerifFamily}"`);
  parts.push(RECEIPT_BASE_SERIF);
  return parts.join(', ');
}

function receiptBodySerif() {
  if (RECEIPT_AUTO_STATE.kindleSerifFamily) {
    return `"${RECEIPT_AUTO_STATE.kindleSerifFamily}", ${RECEIPT_BASE_SERIF}`;
  }
  return RECEIPT_BASE_SERIF;
}

function ensureReceiptTypewriterFont() {
  if (RECEIPT_AUTO_STATE.typewriterStatus === 'ready') return Promise.resolve();
  if (RECEIPT_AUTO_STATE.typewriterPromise) return RECEIPT_AUTO_STATE.typewriterPromise;
  const row = document.getElementById('wpShowcaseCard') || document.getElementById('wpReceiptAutoRow');
  const url = row?.dataset?.fontUrl || '/assets/receipt-typewriter.woff2';
  if (typeof FontFace !== 'function' || !document.fonts) {
    RECEIPT_AUTO_STATE.typewriterStatus = 'err';
    return Promise.resolve();
  }
  RECEIPT_AUTO_STATE.typewriterStatus = 'loading';
  const ff = new FontFace('ReceiptTypewriter', `url("${url}")`);
  RECEIPT_AUTO_STATE.typewriterPromise = ff.load().then(loaded => {
    document.fonts.add(loaded);
    RECEIPT_AUTO_STATE.typewriterStatus = 'ready';
  }).catch(() => {
    RECEIPT_AUTO_STATE.typewriterStatus = 'err';
  });
  return RECEIPT_AUTO_STATE.typewriterPromise;
}

function ensureReceiptKindleSerifFont() {
  const candidate = pickReceiptKindleSerifFont();
  if (!candidate) return Promise.resolve();
  if (RECEIPT_AUTO_STATE.kindleSerifLoadedName === candidate.name && RECEIPT_AUTO_STATE.kindleSerifFamily) {
    return Promise.resolve();
  }
  if (RECEIPT_AUTO_STATE.kindleSerifLoadedName === candidate.name && RECEIPT_AUTO_STATE.kindleSerifPromise) {
    return RECEIPT_AUTO_STATE.kindleSerifPromise;
  }
  if (typeof FontFace !== 'function' || !document.fonts) return Promise.resolve();

  const targetName = candidate.name;
  RECEIPT_AUTO_STATE.kindleSerifLoadedName = targetName;
  RECEIPT_AUTO_STATE.kindleSerifFamily = '';

  const fam = 'ReceiptKindleSerif_' + Date.now();
  const ff = new FontFace(fam, `url("/api/fonts/file?name=${encodeURIComponent(targetName)}")`, {
    weight: 'normal',
    style: 'normal'
  });
  const loadTask = ff.load().then(loaded => {
    document.fonts.add(loaded);
    if (RECEIPT_AUTO_STATE.kindleSerifLoadedName === targetName) {
      RECEIPT_AUTO_STATE.kindleSerifFamily = fam;
    }
  }).catch(() => {
    if (RECEIPT_AUTO_STATE.kindleSerifLoadedName === targetName) {
      RECEIPT_AUTO_STATE.kindleSerifLoadedName = '';
      RECEIPT_AUTO_STATE.kindleSerifFamily = '';
      RECEIPT_AUTO_STATE.kindleSerifPromise = null;
    }
  });

  RECEIPT_AUTO_STATE.kindleSerifPromise = loadTask;
  return loadTask;
}

function ensureReceiptLogo() {
  if (RECEIPT_AUTO_STATE.logoStatus === 'ready') return Promise.resolve();
  if (RECEIPT_AUTO_STATE.logoPromise) return RECEIPT_AUTO_STATE.logoPromise;
  const row = document.getElementById('wpShowcaseCard') || document.getElementById('wpReceiptAutoRow');
  const url = row?.dataset?.logoUrl || '/assets/legado-logo.png';
  RECEIPT_AUTO_STATE.logoStatus = 'loading';
  RECEIPT_AUTO_STATE.logoPromise = new Promise(resolve => {
    const img = new Image();
    img.onload = () => {
      RECEIPT_AUTO_STATE.logoImg = img;
      RECEIPT_AUTO_STATE.logoStatus = 'ready';
      resolve();
    };
    img.onerror = () => {
      RECEIPT_AUTO_STATE.logoStatus = 'err';
      resolve();
    };
    img.src = url;
  });
  return RECEIPT_AUTO_STATE.logoPromise;
}

function drawReceiptLogoMark(ctx, x, y, size) {
  const drawH = Math.max(8, Math.round(size * 0.90));
  const drawW = Math.max(10, Math.round(drawH * (214 / 168)));
  const drawY = y + Math.round((size - drawH) * 0.80);
  const img = RECEIPT_AUTO_STATE.logoImg;
  if (img && img.width && img.height) {
    // Legado plus v0.7.4 launch-icon.png is 256x256 grayscale; content bounds are (22,45)-(233,210).
    const sx = Math.round(img.width * 21 / 256);
    const sy = Math.round(img.height * 44 / 256);
    const sw = Math.round(img.width * 214 / 256);
    const sh = Math.round(img.height * 168 / 256);
    ctx.drawImage(img, sx, sy, sw, sh, x, drawY, drawW, drawH);
    return drawW;
  }
  // Fallback open-book + white plus vector mark (standard Canvas 2D primitives only).
  const midX = x + drawW * 0.50;
  const spineHalf = Math.max(1, drawW * 0.018);
  const lEdge = x;
  const rEdge = x + drawW;
  const topOutY = drawY + drawH * 0.02;
  const topDipY = drawY + drawH * 0.14;
  const botTipY = drawY + drawH;
  const botOutY = drawY + drawH * 0.83;
  const cr = drawH * 0.09;

  ctx.save();
  ctx.fillStyle = '#0F0F0F';
  // Left page
  ctx.beginPath();
  ctx.moveTo(lEdge, topOutY + cr);
  ctx.quadraticCurveTo(lEdge, topOutY, lEdge + cr, topOutY);
  ctx.quadraticCurveTo(midX - drawW * 0.12, topOutY, midX - spineHalf, topDipY);
  ctx.lineTo(midX - spineHalf, botTipY);
  ctx.quadraticCurveTo(midX - drawW * 0.14, botOutY - drawH * 0.02, lEdge + cr, botOutY);
  ctx.quadraticCurveTo(lEdge, botOutY, lEdge, botOutY - cr);
  ctx.closePath();
  ctx.fill();
  // Right page
  ctx.beginPath();
  ctx.moveTo(rEdge, topOutY + cr);
  ctx.quadraticCurveTo(rEdge, topOutY, rEdge - cr, topOutY);
  ctx.quadraticCurveTo(midX + drawW * 0.12, topOutY, midX + spineHalf, topDipY);
  ctx.lineTo(midX + spineHalf, botTipY);
  ctx.quadraticCurveTo(midX + drawW * 0.14, botOutY - drawH * 0.02, rEdge - cr, botOutY);
  ctx.quadraticCurveTo(rEdge, botOutY, rEdge, botOutY - cr);
  ctx.closePath();
  ctx.fill();
  // Curved bottom-right page flourish
  ctx.fillStyle = '#FFFFFF';
  ctx.beginPath();
  ctx.moveTo(midX + spineHalf + drawW * 0.03, drawY + drawH * 0.89);
  ctx.quadraticCurveTo(rEdge - drawW * 0.24, drawY + drawH * 0.66, rEdge - drawW * 0.03, drawY + drawH * 0.56);
  ctx.quadraticCurveTo(rEdge - drawW * 0.10, drawY + drawH * 0.77, midX + spineHalf + drawW * 0.03, drawY + drawH * 0.89);
  ctx.closePath();
  ctx.fill();
  // White plus sign on right page upper-center
  const pCX = midX + drawW * 0.26;
  const pCY = drawY + drawH * 0.35;
  const pLen = drawW * 0.26;
  const pThick = Math.max(2, drawH * 0.12);
  ctx.fillRect(pCX - pLen / 2, pCY - pThick / 2, pLen, pThick);
  ctx.fillRect(pCX - pThick / 2, pCY - pLen / 2, pThick, pLen);
  ctx.restore();
  return drawW;
}

function renderReceiptTemplatePngBlob() {
  const raw = typeof parseKindleScreenSize === 'function' ? parseKindleScreenSize() : { w: 1072, h: 1448 };
  const W = Math.min(raw.w, raw.h);
  const H = Math.max(raw.w, raw.h);
  const s = W / 1072;

  const canvas = document.createElement('canvas');
  canvas.width = W;
  canvas.height = H;
  const ctx = canvas.getContext('2d');
  if (!ctx) return Promise.resolve(null);

  const ticket = document.createElement('canvas');
  ticket.width = W;
  ticket.height = H;
  const tctx = ticket.getContext('2d');
  if (!tctx) return Promise.resolve(null);

  const stampFont = receiptStampFont();
  const bodySerif = receiptBodySerif();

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

  // --- A. Header Static Labels ---
  const logoY = cardTop + Math.round(38 * s);
  const logoSize = Math.round(46 * s);
  const drawnLogoW = drawReceiptLogoMark(tctx, innerL, logoY, logoSize);

  tctx.fillStyle = '#1E1E1E';
  tctx.font = `400 ${Math.round(21 * s)}px ${stampFont}`;
  tctx.fillText('LEGADO PLUS', innerL + drawnLogoW + Math.round(14 * s), logoY + Math.round(31 * s));

  const titleY = logoY + logoSize + Math.round(58 * s);
  tctx.fillStyle = '#0D0D0D';
  tctx.font = `400 ${Math.round(58 * s)}px ${stampFont}`;
  tctx.fillText('READ RECEIPT', innerL, titleY);

  const subY = titleY + Math.round(40 * s);
  const headRuleY = subY + Math.round(28 * s);
  drawRule(tctx, innerL, headRuleY, innerR, '#C8C8C8', Math.max(1, 1.5 * s));

  // --- B. Progress Zone Static Label & Track ---
  const progBarY = notchY - Math.round(66 * s);
  const progHeadY = notchY - Math.round(92 * s);

  tctx.fillStyle = '#111111';
  tctx.font = `700 ${Math.round(24 * s)}px ${bodySerif}`;
  tctx.fillText('阅读进度', innerL, progHeadY);

  const trackH = Math.max(3, Math.round(5 * s));
  const fillH = Math.max(6, Math.round(9 * s));
  tctx.fillStyle = '#C0C0C0';
  tctx.fillRect(innerL, progBarY + Math.round((fillH - trackH) / 2), innerW, trackH);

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

  // --- E. Today Summary Static Labels & Dividers ---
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

  // --- F. Bottom Dashed Separator ---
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

  // Draw finished transparent ticket with subtle drop shadow so Kindle composites cleanly over blurred cover backdrop.
  ctx.clearRect(0, 0, W, H);
  ctx.save();
  ctx.shadowColor = 'rgba(0, 0, 0, 0.36)';
  ctx.shadowBlur = Math.round(24 * s);
  ctx.shadowOffsetY = Math.round(6 * s);
  ctx.drawImage(ticket, 0, 0);
  ctx.restore();

  return new Promise(resolve => {
    canvas.toBlob(blob => resolve(blob), 'image/png');
  });
}

function renderReceiptAutoRowUI() {
  const sw = document.getElementById('wpReceiptAutoSwitch');
  const sub = document.getElementById('wpReceiptAutoSub');
  const st = S.wpReceiptAuto || {};
  const enabled = !!st.enabled;

  if (sw) {
    sw.classList.toggle('is-on', enabled);
    sw.setAttribute('aria-checked', enabled ? 'true' : 'false');
    sw.disabled = !!RECEIPT_AUTO_STATE.busy;
    sw.title = enabled ? '关闭阅读小票自动更新' : '开启阅读小票自动更新';
  }
  if (sub) {
    let subText = '';
    if (RECEIPT_AUTO_STATE.busy) {
      subText = RECEIPT_AUTO_STATE.busyDir === 'generate'
        ? '生成模板中…'
        : (RECEIPT_AUTO_STATE.busyDir === 'enable' ? '开启中…' : '关闭中…');
    } else if (enabled && !st.active) {
      subText = '已暂停';
    }
    sub.textContent = subText;
    sub.style.display = subText ? '' : 'none';
  }
  if (typeof renderWallpaperShowcase === 'function') {
    renderWallpaperShowcase(false);
  }
}

function applyReceiptEnableSuccess(d, opts = {}) {
  S.wpReceiptAuto = d.receiptAuto || { enabled: true, active: true };
  if (d.calendarAuto) S.wpCalendarAuto = d.calendarAuto;
  else S.wpCalendarAuto = { enabled: false, active: false };
  if (d.settings) {
    S.wpSettings = { mode: d.settings.mode, rotate: !!d.settings.rotate, name: d.settings.name || '' };
  }
  S.wpUiTabOverride = '';
  if (Array.isArray(S.wallpapers)) S.wallpapers.forEach(w => { w.active = false; });
  if (d.status && typeof syncRunModePillFromStatus === 'function') syncRunModePillFromStatus(d.status);
  if (typeof renderWallpaperShowcase === 'function') renderWallpaperShowcase(true);
  if (!opts.silent) {
    toast('已切换为阅读小票，已切为常驻后台', 'ok');
  }
}

function hasUsableCurrentBookTemplate(st) {
  if (!st || !st.hasTemplate) return false;
  if (Number(st.templateVersion || 0) < RECEIPT_TEMPLATE_VERSION) return false;
  const screenRaw = typeof parseKindleScreenSize === 'function' ? parseKindleScreenSize() : { w: 1072, h: 1448 };
  const wantW = Math.min(screenRaw.w, screenRaw.h);
  const wantH = Math.max(screenRaw.w, screenRaw.h);
  return !st.templateWidth || !st.templateHeight || (st.templateWidth === wantW && st.templateHeight === wantH);
}

function appendReceiptPatchToFormData(fd, patch) {
  if (!patch || typeof patch !== 'object') return;
  const skip = { enabled: true, style: true, templateVersion: true };
  Object.keys(patch).forEach(k => {
    if (skip[k]) return;
    const v = patch[k];
    if (v === undefined || v === null) return;
    fd.append(k, String(v));
  });
}

async function enableReceiptAutoWallpaper(opts = {}) {
  const fromShowcase = !!opts.fromShowcase;
  const isStale = () => typeof opts.isCurrentGen === 'function' && !opts.isCurrentGen();
  const reportStage = (label) => {
    if (typeof opts.onStage === 'function') opts.onStage(label);
  };

  if (!fromShowcase && (RECEIPT_AUTO_STATE.busy || S.wpSaving)) return null;

  RECEIPT_AUTO_STATE.busy = true;
  RECEIPT_AUTO_STATE.busyDir = 'enable';
  if (!fromShowcase) renderReceiptAutoRowUI();

  try {
    if (!S.wpReceiptAuto) {
      const sr = await fetch('/api/wallpapers/receipt-auto', { cache: 'no-store' }).catch(() => null);
      if (sr && sr.status === 401) { showAuthGate(); return { ok: false, aborted: true }; }
      const sd = sr ? await sr.json().catch(() => null) : null;
      if (sr && sr.ok && sd && sd.ok) {
        S.wpReceiptAuto = sd;
      }
    }
    if (isStale()) return { ok: false, aborted: true };

    const st = S.wpReceiptAuto || {};
    const patch = opts.patch && typeof opts.patch === 'object' ? opts.patch : {};
    const targetStyle = String(opts.style || patch.style || st.style || 'current_book').trim() || 'current_book';
    const needsTemplate = targetStyle === 'current_book';
    const hasUsableTemplate = hasUsableCurrentBookTemplate(st);
    const savedFont = (st.templateFont || '').trim();

    let needGenerate = false;
    let candidateFont = null;

    if (needsTemplate) {
      if (hasUsableTemplate && savedFont) {
        const fontsArr = Array.isArray(S.fonts) ? S.fonts : [];
        const savedItem = fontsArr.find(it => it && it.name === savedFont) || null;
        const savedIsPrimary = RECEIPT_SERIF_PRIMARY_RE.test(savedFont) || isReceiptPrimarySerifFont(savedItem);
        if (!savedIsPrimary) {
          await scanReceiptKindleFonts();
          candidateFont = pickReceiptKindleSerifFont();
          if (candidateFont && candidateFont.name !== savedFont && isReceiptPrimarySerifFont(candidateFont)) {
            needGenerate = true;
          }
        }
      } else {
        await scanReceiptKindleFonts();
        candidateFont = pickReceiptKindleSerifFont();
        if (candidateFont || !hasUsableTemplate) {
          needGenerate = true;
        }
      }
    }
    if (isStale()) return { ok: false, aborted: true };

    let uploaded = false;
    let resultData = null;
    if (needGenerate) {
      RECEIPT_AUTO_STATE.busyDir = 'generate';
      reportStage('正在生成小票模板…');
      if (!fromShowcase) renderReceiptAutoRowUI();

      const prepTasks = [
        ensureReceiptTypewriterFont(),
        ensureReceiptLogo()
      ];
      await Promise.allSettled(prepTasks);
      if (candidateFont) {
        await ensureReceiptKindleSerifFont().catch(() => {});
      }
      if (isStale()) return { ok: false, aborted: true };

      const loadedSerifName = (
        candidateFont &&
        RECEIPT_AUTO_STATE.kindleSerifLoadedName === candidateFont.name &&
        RECEIPT_AUTO_STATE.kindleSerifFamily
      ) ? candidateFont.name : '';

      if (hasUsableTemplate && candidateFont && !loadedSerifName) {
        needGenerate = false;
      } else {
        const blob = await renderReceiptTemplatePngBlob();
        if (!blob) throw new Error('生成小票模板失败');
        if (isStale()) return { ok: false, aborted: true };

        reportStage('正在生成阅读小票…');
        const fd = new FormData();
        fd.append('enabled', 'true');
        fd.append('style', targetStyle);
        fd.append('templateVersion', String(RECEIPT_TEMPLATE_VERSION));
        fd.append('templateFont', loadedSerifName);
        appendReceiptPatchToFormData(fd, patch);
        fd.append('template', blob, 'receipt-template.png');
        const reqUrl = (opts.inlinePreview !== false)
          ? '/api/wallpapers/receipt-auto?inlinePreview=1'
          : '/api/wallpapers/receipt-auto';
        const r = await fetch(reqUrl, { method: 'POST', body: fd });
        if (r.status === 401) { showAuthGate(); return { ok: false, aborted: true }; }
        const d = await r.json().catch(() => ({}));
        if (!r.ok || !d.ok) throw new Error(d.error || '开启小票自动更新失败');
        resultData = d;
        uploaded = true;
        if (!fromShowcase) applyReceiptEnableSuccess(d, opts);
      }
    }

    if (!uploaded) {
      RECEIPT_AUTO_STATE.busyDir = 'enable';
      reportStage('正在生成阅读小票…');
      if (!fromShowcase) renderReceiptAutoRowUI();
      const body = Object.assign({ enabled: true, style: targetStyle }, patch);
      const reqUrl = (opts.inlinePreview !== false)
        ? '/api/wallpapers/receipt-auto?inlinePreview=1'
        : '/api/wallpapers/receipt-auto';
      const r = await fetch(reqUrl, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(body)
      });
      if (r.status === 401) { showAuthGate(); return { ok: false, aborted: true }; }
      const d = await r.json().catch(() => ({}));
      if (!r.ok || !d.ok) throw new Error(d.error || '开启小票自动更新失败');
      resultData = d;
      if (!fromShowcase) applyReceiptEnableSuccess(d, opts);
    }
    return { ok: true, data: resultData };
  } catch (e) {
    if (fromShowcase) throw e;
    toast(e.message || '操作失败', 'err');
    return { ok: false, error: e };
  } finally {
    RECEIPT_AUTO_STATE.busy = false;
    RECEIPT_AUTO_STATE.busyDir = '';
    if (!fromShowcase) renderReceiptAutoRowUI();
  }
}

async function updateReceiptAutoOptions(patch = {}, opts = {}) {
  const isStale = () => typeof opts.isCurrentGen === 'function' && !opts.isCurrentGen();
  const st = S.wpReceiptAuto || {};
  const targetStyle = String((patch && patch.style) || st.style || 'current_book').trim() || 'current_book';
  if (targetStyle === 'current_book' && !hasUsableCurrentBookTemplate(st)) {
    return enableReceiptAutoWallpaper({
      fromShowcase: true,
      silent: true,
      style: 'current_book',
      patch,
      isCurrentGen: opts.isCurrentGen,
      onStage: opts.onStage
    });
  }
  const payload = Object.assign({}, patch || {});
  if (!st.enabled) {
    payload.enabled = true;
  }
  if (typeof opts.onStage === 'function') {
    opts.onStage('正在更新小票…');
  }
  const reqUrl = (opts.inlinePreview !== false)
    ? '/api/wallpapers/receipt-auto?inlinePreview=1'
    : '/api/wallpapers/receipt-auto';
  const r = await fetch(reqUrl, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload)
  });
  if (r.status === 401) { showAuthGate(); return { ok: false, aborted: true }; }
  if (isStale()) return { ok: false, aborted: true };
  const d = await r.json().catch(() => ({}));
  if (!r.ok || !d.ok) throw new Error(d.error || '更新阅读小票设置失败');
  return { ok: true, data: d };
}

async function toggleReceiptAutoWallpaper() {
  if (RECEIPT_AUTO_STATE.busy) return;
  const wasEnabled = !!(S.wpReceiptAuto && S.wpReceiptAuto.enabled);
  if (!wasEnabled) {
    await enableReceiptAutoWallpaper();
    return;
  }

  RECEIPT_AUTO_STATE.busy = true;
  RECEIPT_AUTO_STATE.busyDir = 'disable';
  renderReceiptAutoRowUI();

  try {
    const r = await fetch('/api/wallpapers/receipt-auto', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ enabled: false })
    });
    if (r.status === 401) { showAuthGate(); return; }
    const d = await r.json().catch(() => ({}));
    if (!r.ok || !d.ok) throw new Error(d.error || '关闭小票自动更新失败');

    S.wpReceiptAuto = d.receiptAuto || { enabled: false, active: false };
    if (d.calendarAuto) S.wpCalendarAuto = d.calendarAuto;
    if (d.settings) S.wpSettings = { mode: d.settings.mode, rotate: !!d.settings.rotate, name: d.settings.name || '' };
    if (typeof loadWallpapers === 'function') loadWallpapers();
    if (typeof refreshStatus === 'function') refreshStatus();
    toast(
      d.restoredMode === 'manual' ? '已关闭自动更新，已恢复 15 分钟自动关闭' : '已关闭阅读小票自动更新',
      'ok'
    );
  } catch (e) {
    toast(e.message || '操作失败', 'err');
  } finally {
    RECEIPT_AUTO_STATE.busy = false;
    RECEIPT_AUTO_STATE.busyDir = '';
    renderReceiptAutoRowUI();
  }
}


/* Client-Side 1:1 Live Receipt Preview (536x724 Canvas, aligned with Go receipt_auto.go / receipt_styles.go) */
const _receiptLiveCoverCache = { file: '', img: null, loading: false };
let _receiptLiveCanvas = null;
let _receiptLiveTicketCanvas = null;
let _receiptLiveBackdropCanvas = null;
let _receiptLiveAssetsPrewarmed = false;

function ensureReceiptLiveCover(coverFile) {
  const file = String(coverFile || '').trim();
  if (!file || typeof Image === 'undefined') return null;
  if (_receiptLiveCoverCache.file === file) {
    return _receiptLiveCoverCache.img;
  }
  _receiptLiveCoverCache.file = file;
  _receiptLiveCoverCache.img = null;
  _receiptLiveCoverCache.loading = true;
  const img = new Image();
  img.onload = () => {
    if (_receiptLiveCoverCache.file !== file) return;
    _receiptLiveCoverCache.img = img;
    _receiptLiveCoverCache.loading = false;
    if (typeof refreshReceiptLivePreviewOnCoverReady === 'function') {
      refreshReceiptLivePreviewOnCoverReady();
    }
  };
  img.onerror = () => {
    if (_receiptLiveCoverCache.file === file) {
      _receiptLiveCoverCache.loading = false;
    }
  };
  img.src = '/api/shelf/cover?file=' + encodeURIComponent(file);
  return null;
}

function prewarmReceiptLiveAssets() {
  if (_receiptLiveAssetsPrewarmed) return;
  _receiptLiveAssetsPrewarmed = true;
  const triggerRedraw = () => {
    if (typeof refreshReceiptLivePreviewOnCoverReady === 'function') {
      refreshReceiptLivePreviewOnCoverReady();
    }
  };
  if (typeof ensureReceiptTypewriterFont === 'function') {
    Promise.resolve(ensureReceiptTypewriterFont()).then(triggerRedraw).catch(() => {});
  }
  if (typeof ensureReceiptLogo === 'function') {
    Promise.resolve(ensureReceiptLogo()).then(triggerRedraw).catch(() => {});
  }
}

function fmtLiveYmd(d) {
  const y = d.getFullYear();
  const m = String(d.getMonth() + 1).padStart(2, '0');
  const day = String(d.getDate()).padStart(2, '0');
  return `${y}${m}${day}`;
}

function fmtLiveShortMin(sec) {
  const s = Number(sec) || 0;
  if (s <= 0) return '0m';
  let mTotal = Math.round(s / 60);
  if (mTotal < 1) mTotal = 1;
  const h = Math.floor(mTotal / 60);
  const m = mTotal % 60;
  if (h > 0) return m > 0 ? `${h}h${m}m` : `${h}h`;
  return `${mTotal}m`;
}

function fmtLiveCompactDuration(sec) {
  const s = Number(sec) || 0;
  let totalMin = Math.floor(s / 60);
  if (totalMin < 1) totalMin = 1;
  const h = Math.floor(totalMin / 60);
  const m = totalMin % 60;
  if (h > 0) return m > 0 ? `${h} 小时 ${m} 分` : `${h} 小时`;
  return `${m} 分钟`;
}

function getLiveDurationSegments(sec) {
  const s = Math.max(0, Math.floor(Number(sec) || 0));
  if (s <= 0) return [{ text: '0', num: true }, { text: ' 分钟', num: false }];
  if (s < 60) return [{ text: String(s), num: true }, { text: ' 秒', num: false }];
  const totalMin = Math.floor(s / 60);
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

function drawLiveDurationValue(ctx, sec, x, baseline, maxW, s, stampFont, bodySerif, baseNumPx, minNumPx) {
  const segs = getLiveDurationSegments(sec);
  let numSize = baseNumPx > 0 ? baseNumPx : Math.round(48 * s);
  let unitSize = Math.round(numSize * 0.56);
  const minNumSize = minNumPx > 0 ? minNumPx : Math.round(28 * s);
  const measureTotal = (ns, us) => {
    let total = 0;
    segs.forEach(seg => {
      ctx.font = seg.num ? `400 ${ns}px ${stampFont}` : `700 ${us}px ${bodySerif}`;
      total += ctx.measureText(seg.text).width;
    });
    return total;
  };
  const step = Math.max(2, Math.round(2 * s));
  while (measureTotal(numSize, unitSize) > maxW && numSize > minNumSize) {
    numSize -= step;
    unitSize = Math.round(numSize * 0.56);
  }
  let curX = x;
  ctx.textAlign = 'left';
  ctx.fillStyle = '#0D0D0D';
  segs.forEach(seg => {
    ctx.font = seg.num ? `400 ${numSize}px ${stampFont}` : `700 ${unitSize}px ${bodySerif}`;
    ctx.fillText(seg.text, Math.round(curX), baseline);
    curX += ctx.measureText(seg.text).width;
  });
}

function drawLiveStreakValue(ctx, days, x, baseline, s, stampFont, bodySerif) {
  const numSize = Math.round(46 * s);
  const unitSize = Math.round(26 * s);
  const numStr = String(Math.max(0, Math.round(Number(days) || 0)));
  ctx.textAlign = 'left';
  ctx.fillStyle = '#0D0D0D';
  ctx.font = `400 ${numSize}px ${stampFont}`;
  ctx.fillText(numStr, x, baseline);
  const w = ctx.measureText(numStr).width;
  ctx.font = `700 ${unitSize}px ${bodySerif}`;
  ctx.fillText(' 天', x + Math.round(w), baseline);
}

function liveMetricLabel(metric) {
  switch (metric) {
    case 'book': return '本书阅读时长';
    case 'week': return '本周阅读时长';
    case 'total': return '累计阅读时长';
    case 'streak': return '连续阅读天数';
    default: return '今日阅读时长';
  }
}

function drawLiveMetricValue(ctx, metric, x, baseline, maxW, s, data, stampFont, bodySerif) {
  switch (metric) {
    case 'streak':
      drawLiveStreakValue(ctx, data.currentStreak, x, baseline, s, stampFont, bodySerif);
      break;
    case 'book':
      drawLiveDurationValue(ctx, data.bookTotalSec, x, baseline, maxW, s, stampFont, bodySerif);
      break;
    case 'week':
      drawLiveDurationValue(ctx, data.weekSec, x, baseline, maxW, s, stampFont, bodySerif);
      break;
    case 'total':
      drawLiveDurationValue(ctx, data.totalSec, x, baseline, maxW, s, stampFont, bodySerif);
      break;
    default:
      drawLiveDurationValue(ctx, data.todaySec, x, baseline, maxW, s, stampFont, bodySerif);
      break;
  }
}

function fillLiveRoundedRect(ctx, x, y, w, h, r, fillColor, strokeColor, lineW) {
  if (w <= 0 || h <= 0) return;
  const rad = Math.min(Math.max(0, r), w / 2, h / 2);
  ctx.beginPath();
  if (typeof ctx.roundRect === 'function') {
    ctx.roundRect(x, y, w, h, rad);
  } else {
    ctx.moveTo(x + rad, y);
    ctx.lineTo(x + w - rad, y);
    ctx.arcTo(x + w, y, x + w, y + rad, rad);
    ctx.lineTo(x + w, y + h - rad);
    ctx.arcTo(x + w, y + h, x + w - rad, y + h, rad);
    ctx.lineTo(x + rad, y + h);
    ctx.arcTo(x, y + h, x, y + h - rad, rad);
    ctx.lineTo(x, y + rad);
    ctx.arcTo(x, y, x + rad, y, rad);
    ctx.closePath();
  }
  if (fillColor) {
    ctx.fillStyle = fillColor;
    ctx.fill();
  }
  if (strokeColor) {
    ctx.strokeStyle = strokeColor;
    ctx.lineWidth = lineW || 1;
    ctx.stroke();
  }
}

function drawLiveDashedHLine(ctx, x1, y, x2, color, thick, dashLen, gapLen) {
  if (x2 <= x1) return;
  ctx.save();
  ctx.beginPath();
  ctx.setLineDash([dashLen, gapLen]);
  ctx.moveTo(x1, y);
  ctx.lineTo(x2, y);
  ctx.strokeStyle = color;
  ctx.lineWidth = thick;
  ctx.stroke();
  ctx.restore();
}

function drawLiveDashedRect(ctx, x, y, w, h, color) {
  if (w <= 4 || h <= 4) return;
  const step = Math.max(4, Math.floor(Math.min(w, h) / 6));
  ctx.fillStyle = color;
  for (let px = x; px < x + w; px += step * 2) {
    const sw = Math.min(step, x + w - px);
    ctx.fillRect(px, y, sw, 1);
    ctx.fillRect(px, y + h - 1, sw, 1);
  }
  for (let py = y; py < y + h; py += step * 2) {
    const sh = Math.min(step, y + h - py);
    ctx.fillRect(x, py, 1, sh);
    ctx.fillRect(x + w - 1, py, 1, sh);
  }
}

function drawLiveLegadoLogoMark(ctx, x, y, size) {
  return drawReceiptLogoMark(ctx, x, y, size);
}

function drawLivePerforatedPaperCard(ctx, W, H) {
  const s = W / 1072.0;
  const grad = ctx.createLinearGradient(0, 0, 0, H);
  grad.addColorStop(0, 'rgb(230,230,230)');
  grad.addColorStop(1, 'rgb(218,218,218)');
  ctx.fillStyle = grad;
  ctx.fillRect(0, 0, W, H);

  const cardX = Math.round(W * 0.022);
  const cardW = W - cardX * 2;
  const cardTop = Math.round(H * 0.024);
  const cardBottom = Math.round(H * 0.976);
  const cardH = cardBottom - cardTop;
  const padX = Math.round(cardW * 0.052);
  const innerL = cardX + padX;
  const innerR = cardX + cardW - padX;

  const shOff = Math.max(2, Math.round(4 * s));
  ctx.fillStyle = '#B8B8B8';
  ctx.fillRect(cardX + shOff, cardTop + shOff, cardW, cardH);
  ctx.fillStyle = '#C6C6C6';
  ctx.fillRect(cardX + 1, cardTop + 1, cardW, cardH);
  ctx.fillStyle = '#FFFFFF';
  ctx.fillRect(cardX, cardTop, cardW, cardH);

  const teethCount = Math.max(16, Math.round((cardW - 20 * s) / Math.max(1, 42 * s)));
  const toothStep = cardW / teethCount;
  const toothR = 12 * s;
  const topShade = Math.round(230 - 12 * (cardTop / Math.max(1, H - 1)));
  const botShade = Math.round(230 - 12 * (cardBottom / Math.max(1, H - 1)));
  for (let i = 0; i < teethCount; i++) {
    const cx = cardX + (i + 0.5) * toothStep;
    ctx.fillStyle = `rgb(${topShade},${topShade},${topShade})`;
    ctx.beginPath();
    ctx.arc(cx, cardTop, toothR, 0, Math.PI * 2);
    ctx.fill();
    ctx.fillStyle = `rgb(${botShade},${botShade},${botShade})`;
    ctx.beginPath();
    ctx.arc(cx, cardBottom, toothR, 0, Math.PI * 2);
    ctx.fill();
  }

  return {
    s,
    cardX,
    cardW,
    cardTop,
    cardBottom,
    cardH,
    innerL,
    innerR,
    innerW: innerR - innerL
  };
}

function wrapLiveText(ctx, text, maxW, maxLines) {
  const s = String(text || '').trim();
  if (!s) return [];
  const chars = Array.from(s);
  const lines = [];
  let cur = '';
  let truncated = false;
  for (let i = 0; i < chars.length; i++) {
    const ch = chars[i];
    if (ch === '\r') continue;
    if (ch === '\n') {
      lines.push(cur);
      cur = '';
      if (lines.length >= maxLines) {
        truncated = i < chars.length - 1;
        break;
      }
      continue;
    }
    const next = cur + ch;
    if (ctx.measureText(next).width > maxW && cur.length > 0) {
      lines.push(cur);
      cur = ch;
      if (lines.length >= maxLines) {
        truncated = true;
        break;
      }
    } else {
      cur = next;
    }
  }
  if (!truncated && cur && lines.length < maxLines) {
    lines.push(cur);
  } else if (cur && lines.length >= maxLines) {
    truncated = true;
  }
  if (truncated && lines.length > 0) {
    let last = lines[lines.length - 1];
    while (last.length > 1 && ctx.measureText(last + '…').width > maxW) {
      last = last.slice(0, -1);
    }
    lines[lines.length - 1] = last + '…';
  }
  return lines;
}

function truncateLiveLine(ctx, text, maxW) {
  const lines = wrapLiveText(ctx, text, maxW, 1);
  return lines.length > 0 ? lines[0] : '';
}

function computeLiveBarcodeBars(seedStr, x, w) {
  let hval = 2166136261 >>> 0;
  const s = String(seedStr || 'legado');
  for (let i = 0; i < s.length; i++) {
    hval ^= s.charCodeAt(i);
    hval = Math.imul(hval, 16777619) >>> 0;
  }
  let state = hval >>> 0;
  if (state === 0) state = 135792468;
  const nextRand = () => {
    state ^= (state << 13) >>> 0;
    state ^= (state >>> 17) >>> 0;
    state ^= (state << 5) >>> 0;
    state = state >>> 0;
    return state / 4294967296.0;
  };
  const modules = [2, 1, 1, 2, 1, 4];
  for (let i = 0; i < 48; i++) {
    const bar = 1 + Math.floor(nextRand() * 3.6);
    const sp = 1 + Math.floor(nextRand() * 2.8);
    modules.push(bar, sp);
  }
  modules.push(2, 3, 1, 1, 1, 2);
  let totalUnits = 0;
  for (let i = 0; i < modules.length; i++) totalUnits += modules[i];
  const unitPx = w / totalUnits;
  let acc = 0;
  const bars = [];
  for (let i = 0; i < modules.length; i++) {
    const nextAcc = acc + modules[i];
    if (i % 2 === 0) {
      const bx = Math.round(x + acc * unitPx);
      const bxEnd = Math.round(x + nextAcc * unitPx);
      bars.push([bx, Math.max(1, bxEnd - bx)]);
    }
    acc = nextAcc;
  }
  return bars;
}

function drawLiveBarcode(ctx, x, y, w, h, seedStr) {
  ctx.fillStyle = '#0D0D0D';
  computeLiveBarcodeBars(seedStr, x, w).forEach(b => {
    ctx.fillRect(b[0], y, b[1], h);
  });
}

function collectReceiptLivePreviewData() {
  const now = new Date();
  const todayStr = fmtLiveYmd(now);
  const st = (typeof S !== 'undefined' && S && S.status) ? S.status : {};
  const ra = (typeof S !== 'undefined' && S && S.wpReceiptAuto) ? S.wpReceiptAuto : {};
  const rs = (typeof S !== 'undefined' && S && S.readingStats && S.readingStats.hasData) ? S.readingStats : null;
  const rt = st.readingTime || {};
  const rb = st.recentBook && st.recentBook.name ? st.recentBook : null;

  const book = rb ? {
    id: String(rb.id || ''),
    name: String(rb.name || '当前在读'),
    author: String(rb.author || ''),
    pct: Math.max(0, Math.min(100, Number(rb.progressPct != null ? rb.progressPct : (rb.progress || 0)))),
    chapterIndex: Number(rb.chapterIndex || 0),
    chapterTotal: Number(rb.chapterTotal || 0),
    pageMode: !!rb.pageMode,
    finished: !!rb.finished,
    hasCover: !!rb.hasCover,
    coverFile: String(rb.coverFile || '')
  } : {
    id: 'demo-book',
    name: '人类群星闪耀时',
    author: '斯蒂芬·茨威格',
    pct: 64,
    chapterIndex: 12,
    chapterTotal: 19,
    pageMode: false,
    finished: false,
    hasCover: false,
    coverFile: ''
  };

  const shelfById = new Map();
  if (typeof S !== 'undefined' && S && Array.isArray(S.shelf)) {
    S.shelf.forEach(sb => {
      if (sb && sb.id) shelfById.set(String(sb.id), sb);
    });
  }

  const hasRealStats = !!rs;
  const hasRealRt = !!(rt && rt.hasData);
  const rtSameDay = hasRealRt && (!rt.date || String(rt.date).replaceAll('-', '') === todayStr);
  const todaySec = hasRealStats
    ? Math.max(0, Number(rs.todaySec != null ? rs.todaySec : 0), rtSameDay ? Number(rt.todaySec || 0) : 0)
    : (rtSameDay ? Math.max(0, Number(rt.todaySec || 0)) : (hasRealRt ? 0 : 2520));
  const totalSec = hasRealStats
    ? Math.max(0, Number(rs.totalSec != null ? rs.totalSec : (rt.totalSec || 0)))
    : (hasRealRt ? Math.max(0, Number(rt.totalSec || 0)) : 126000);
  const weekSec = hasRealStats ? Math.max(0, Number(rs.weekSec || 0)) : Math.max(todaySec, 11400);
  const monthSec = hasRealStats ? Math.max(0, Number(rs.monthSec || 0)) : Math.max(weekSec, 34200);
  const currentStreak = hasRealStats ? Math.max(0, Number(rs.currentStreak || 0)) : 7;
  const longestStreak = hasRealStats ? Math.max(currentStreak, Number(rs.longestStreak || 0)) : Math.max(currentStreak, 14);

  let bookTotalSec = 0;
  if (rs && Array.isArray(rs.books) && book.id) {
    const matched = rs.books.find(b => String(b.id) === book.id);
    if (matched) bookTotalSec = Number(matched.totalSec || 0);
  }
  if (!hasRealStats && bookTotalSec <= 0) bookTotalSec = Math.max(todaySec, 8400);

  const noteQuote = String(ra.lastNoteQuote || '').trim()
    || '一个人生命中最大的幸运，莫过于在他年富力强时发现了自己的人生使命。';
  const noteText = String(ra.lastNoteText || '').trim();

  return {
    now,
    todayStr,
    book,
    shelfById,
    todaySec,
    bookTotalSec,
    weekSec,
    monthSec,
    totalSec,
    currentStreak,
    longestStreak,
    stats: rs,
    noteQuote,
    noteText
  };
}

function boxBlurLiveGray(buf, w, h, radius) {
  const tmp = new Uint8Array(w * h);
  for (let y = 0; y < h; y++) {
    const row = y * w;
    for (let x = 0; x < w; x++) {
      let sum = 0;
      let cnt = 0;
      for (let dx = -radius; dx <= radius; dx++) {
        const nx = x + dx;
        if (nx >= 0 && nx < w) {
          sum += buf[row + nx];
          cnt++;
        }
      }
      tmp[row + x] = Math.round(sum / cnt);
    }
  }
  for (let y = 0; y < h; y++) {
    const row = y * w;
    for (let x = 0; x < w; x++) {
      let sum = 0;
      let cnt = 0;
      for (let dy = -radius; dy <= radius; dy++) {
        const ny = y + dy;
        if (ny >= 0 && ny < h) {
          sum += tmp[ny * w + x];
          cnt++;
        }
      }
      buf[row + x] = Math.round(sum / cnt);
    }
  }
}

function drawLiveBlurredBackdrop(ctx, W, H, coverImg) {
  if (!coverImg || !(coverImg.width > 0) || !(coverImg.height > 0) || typeof document === 'undefined') {
    const bgGrad = ctx.createLinearGradient(0, 0, 0, H);
    bgGrad.addColorStop(0, '#1F1F1F');
    bgGrad.addColorStop(0.5, '#2E2E2E');
    bgGrad.addColorStop(1, '#1D1D1D');
    ctx.fillStyle = bgGrad;
    ctx.fillRect(0, 0, W, H);
    return;
  }

  if (!_receiptLiveBackdropCanvas) _receiptLiveBackdropCanvas = document.createElement('canvas');
  const dw = Math.max(48, Math.round(W / 12));
  const dh = Math.max(64, Math.round(H / 12));
  _receiptLiveBackdropCanvas.width = dw;
  _receiptLiveBackdropCanvas.height = dh;
  const bctx = _receiptLiveBackdropCanvas.getContext('2d');
  if (bctx) {
    const scale = Math.max(dw / coverImg.width, dh / coverImg.height);
    const sw = coverImg.width * scale;
    const sh = coverImg.height * scale;
    bctx.clearRect(0, 0, dw, dh);
    bctx.drawImage(coverImg, (dw - sw) / 2, (dh - sh) / 2, sw, sh);
    try {
      const imgData = bctx.getImageData(0, 0, dw, dh);
      const px = imgData.data;
      const gray = new Uint8Array(dw * dh);
      for (let i = 0, p = 0; i < gray.length; i++, p += 4) {
        const lum = 0.299 * px[p] + 0.587 * px[p + 1] + 0.114 * px[p + 2];
        gray[i] = Math.max(0, Math.min(255, Math.round(18 + lum * 0.42)));
      }
      boxBlurLiveGray(gray, dw, dh, 2);
      boxBlurLiveGray(gray, dw, dh, 2);
      for (let i = 0, p = 0; i < gray.length; i++, p += 4) {
        const v = Math.max(0, Math.min(255, Math.round(gray[i] * 0.66 + 18 * 0.34)));
        px[p] = v;
        px[p + 1] = v;
        px[p + 2] = v;
        px[p + 3] = 255;
      }
      bctx.putImageData(imgData, 0, 0);
      ctx.save();
      ctx.imageSmoothingEnabled = true;
      ctx.drawImage(_receiptLiveBackdropCanvas, 0, 0, W, H);
      ctx.restore();
      return;
    } catch {
      // Fall through to CSS filter fallback if getImageData is unavailable.
    }
  }

  ctx.fillStyle = '#121212';
  ctx.fillRect(0, 0, W, H);
  const fScale = Math.max(W / coverImg.width, H / coverImg.height);
  const fw = coverImg.width * fScale;
  const fh = coverImg.height * fScale;
  ctx.save();
  ctx.globalAlpha = 0.42;
  ctx.filter = 'grayscale(1) blur(14px)';
  ctx.drawImage(coverImg, (W - fw) / 2, (H - fh) / 2, fw, fh);
  ctx.restore();
  ctx.fillStyle = 'rgba(18, 18, 18, 0.34)';
  ctx.fillRect(0, 0, W, H);
}

function drawLiveCurrentBook(ctx, W, H, cfg, data) {
  const s = W / 1072.0;
  const stampFont = receiptStampFont();
  const bodySerif = receiptBodySerif();
  const coverImg = data.book.hasCover && data.book.coverFile ? ensureReceiptLiveCover(data.book.coverFile) : null;

  // Blurred grayscale cover backdrop (aligned with drawBlurredGrayBackdropGo + upsampleBilinearGray)
  drawLiveBlurredBackdrop(ctx, W, H, coverImg);

  // Offscreen perforated white ticket (aligned with renderReceiptTemplatePngBlob + receipt_auto.go)
  if (!_receiptLiveTicketCanvas && typeof document !== 'undefined') {
    _receiptLiveTicketCanvas = document.createElement('canvas');
  }
  const ticket = _receiptLiveTicketCanvas || ctx.canvas;
  ticket.width = W;
  ticket.height = H;
  const tctx = ticket.getContext('2d');
  if (!tctx) return;
  tctx.clearRect(0, 0, W, H);

  const cardX = Math.round(W * 0.016);
  const cardW = W - cardX * 2;
  const cardTop = Math.round(H * 0.024);
  const cardBottom = Math.round(H * 0.976);
  const cardH = cardBottom - cardTop;
  const notchY = Math.round(cardTop + cardH * 0.625);
  const padX = Math.round(cardW * 0.052);
  const innerL = cardX + padX;
  const innerR = cardX + cardW - padX;
  const innerW = innerR - innerL;

  tctx.fillStyle = '#FFFFFF';
  tctx.fillRect(cardX, cardTop, cardW, cardH);

  // A. Header
  const logoY = cardTop + Math.round(38 * s);
  const logoSize = Math.round(46 * s);
  const drawnLogoW = drawLiveLegadoLogoMark(tctx, innerL, logoY, logoSize);

  tctx.fillStyle = '#1E1E1E';
  tctx.font = `400 ${Math.round(21 * s)}px ${stampFont}`;
  tctx.textAlign = 'left';
  tctx.fillText('LEGADO PLUS', innerL + drawnLogoW + Math.round(14 * s), logoY + Math.round(31 * s));
  tctx.textAlign = 'right';
  tctx.fillText('NO.' + data.todayStr, innerR, logoY + Math.round(31 * s));

  const titleY = logoY + logoSize + Math.round(58 * s);
  tctx.textAlign = 'left';
  tctx.fillStyle = '#0D0D0D';
  tctx.font = `400 ${Math.round(58 * s)}px ${stampFont}`;
  tctx.fillText('READ RECEIPT', innerL, titleY);

  const dateDot = `${data.todayStr.slice(0, 4)}.${data.todayStr.slice(4, 6)}.${data.todayStr.slice(6, 8)}`;
  const subY = titleY + Math.round(40 * s);
  tctx.fillStyle = '#2B2B2B';
  tctx.font = `400 ${Math.round(22 * s)}px ${stampFont}`;
  tctx.fillText('今日阅读轨迹  ·  ' + dateDot, innerL, subY);

  const headRuleY = subY + Math.round(28 * s);
  tctx.fillStyle = '#C8C8C8';
  tctx.fillRect(innerL, headRuleY, innerW, Math.max(1, Math.round(1.5 * s)));

  // B. Progress Zone
  const progSubY = notchY - Math.round(36 * s);
  const progBarY = notchY - Math.round(66 * s);
  const progHeadY = notchY - Math.round(92 * s);

  tctx.fillStyle = '#111111';
  tctx.font = `700 ${Math.round(24 * s)}px ${bodySerif}`;
  tctx.textAlign = 'left';
  tctx.fillText('阅读进度', innerL, progHeadY);

  tctx.textAlign = 'right';
  tctx.fillStyle = '#0D0D0D';
  tctx.font = `400 ${Math.round(36 * s)}px ${stampFont}`;
  tctx.fillText(`${data.book.pct}%`, innerR, progHeadY);

  const trackH = Math.max(3, Math.round(5 * s));
  const fillH = Math.max(6, Math.round(9 * s));
  tctx.fillStyle = '#C0C0C0';
  tctx.fillRect(innerL, progBarY + Math.round((fillH - trackH) / 2), innerW, trackH);
  if (data.book.pct > 0) {
    tctx.fillStyle = '#0D0D0D';
    tctx.fillRect(innerL, progBarY, Math.round(innerW * data.book.pct / 100), fillH);
  }

  let leftMeta = '';
  if (data.book.pageMode && data.book.chapterTotal > 0 && data.book.chapterIndex > 0) {
    leftMeta = `${data.book.chapterIndex} / ${data.book.chapterTotal} 页`;
  } else if (data.book.chapterTotal > 0 && data.book.chapterIndex > 0) {
    leftMeta = `第 ${data.book.chapterIndex} / ${data.book.chapterTotal} 章`;
  }
  let rightMeta = '';
  if (data.book.finished) {
    rightMeta = '已读完';
  } else if (cfg.showEstRemain && data.bookTotalSec >= 300 && data.book.pct >= 5 && data.book.pct < 100) {
    const estRemain = Math.round((data.bookTotalSec * (100 - data.book.pct)) / data.book.pct);
    if (estRemain > 0 && estRemain < 1000 * 3600) {
      rightMeta = '预计剩余 ' + fmtLiveCompactDuration(estRemain);
    }
  }
  tctx.fillStyle = '#4A4A4A';
  tctx.font = `400 ${Math.round(19 * s)}px ${stampFont}`;
  if (leftMeta) {
    tctx.textAlign = 'left';
    tctx.fillText(leftMeta, innerL, progSubY);
  }
  if (rightMeta) {
    tctx.textAlign = 'right';
    tctx.fillText(rightMeta, innerR, progSubY);
  }

  // C. Middle Book Block (aligned with drawGrayscaleCoverGo + layoutRightBookBlockGo)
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

  if (coverImg && coverImg.width > 0) {
    const covRad = Math.round(12 * s);
    tctx.save();
    fillLiveRoundedRect(tctx, covX, covY, covW, covH, covRad, null, null, 0);
    tctx.clip();
    tctx.filter = 'grayscale(1) contrast(1.06)';
    tctx.drawImage(coverImg, covX, covY, covW, covH);
    tctx.restore();
    fillLiveRoundedRect(tctx, covX, covY, covW, covH, covRad, null, '#BDBDBD', Math.max(1, s));
  } else {
    fillLiveRoundedRect(tctx, covX, covY, covW, covH, Math.round(12 * s), '#EDEDED', '#888888', Math.max(1, 1.5 * s));
    tctx.fillStyle = '#181818';
    tctx.font = `700 ${Math.round(28 * s)}px ${bodySerif}`;
    tctx.textAlign = 'left';
    const covLines = wrapLiveText(tctx, data.book.name, covW - Math.round(44 * s), 4);
    covLines.forEach((ln, idx) => {
      tctx.fillText(ln, covX + Math.round(22 * s), covY + Math.round(56 * s) + idx * Math.round(36 * s));
    });
    if (data.book.author) {
      tctx.fillStyle = '#666666';
      tctx.font = `400 ${Math.round(19 * s)}px ${bodySerif}`;
      tctx.fillText(truncateLiveLine(tctx, data.book.author, covW - Math.round(44 * s)), covX + Math.round(22 * s), covY + covH - Math.round(24 * s));
    }
  }

  const rightX = covX + covW + Math.round(34 * s);
  const rightW = innerR - rightX;
  const rightMaxH = Math.min(covH + Math.round(10 * s), midBottom - covY);
  const eyeFontSize = Math.round(21 * s);
  let bookTitleSize = Math.round(42 * s);
  let titleLines = [];
  const rawLen = Array.from(data.book.name).length;
  for (const cand of [42, 36, 32, 28]) {
    bookTitleSize = Math.round(cand * s);
    tctx.font = `700 ${bookTitleSize}px ${bodySerif}`;
    const lines = wrapLiveText(tctx, data.book.name, rightW, 2);
    titleLines = lines;
    const lastLen = lines.length > 0 ? Array.from(lines[lines.length - 1]).length : 0;
    const clipped = lines.length >= 2 && lines[1].endsWith('…');
    if (lines.length <= 2 && (rawLen <= 12 || !clipped) && (lines.length === 1 || lastLen > 2)) {
      break;
    }
  }
  const titleLH = Math.round(bookTitleSize * 1.24);
  const authorSize = Math.round(20 * s);
  tctx.font = `400 ${authorSize}px ${stampFont}`;
  const authorLine = data.book.author ? truncateLiveLine(tctx, data.book.author, rightW) : '';

  let noteLines = [];
  let noteExtraLines = [];
  let noteSize = Math.round(21 * s);
  let noteLH = Math.round(31 * s);
  let noteExtraLH = Math.round(26 * s);
  if (cfg.showNote && (data.noteQuote || data.noteText)) {
    const mainText = data.noteQuote ? `“${data.noteQuote}”` : data.noteText;
    const secondary = (data.noteQuote && data.noteText) ? `注：${data.noteText}` : '';
    let usedHeaderH = eyeFontSize + Math.round(14 * s) + titleLines.length * titleLH;
    usedHeaderH += authorLine ? Math.round(34 * s) : Math.round(10 * s);
    usedHeaderH += Math.round(26 * s);
    const availNoteH = Math.max(Math.round(70 * s), rightMaxH - usedHeaderH);
    const maxMainLines = secondary ? 3 : 5;
    for (const sz of [21, 19, 17]) {
      noteSize = Math.round(sz * s);
      noteLH = Math.round(noteSize * 1.46);
      tctx.font = `400 ${noteSize}px ${bodySerif}`;
      const candLines = wrapLiveText(tctx, mainText, rightW, maxMainLines);
      let secLines = [];
      if (secondary) {
        tctx.font = `400 ${Math.round(noteSize * 0.9)}px ${bodySerif}`;
        secLines = wrapLiveText(tctx, secondary, rightW, 2);
      }
      const secLH = Math.round(noteSize * 1.32);
      let needH = candLines.length * noteLH;
      if (secLines.length > 0) needH += Math.round(6 * s) + secLines.length * secLH;
      noteLines = candLines;
      noteExtraLines = secLines;
      noteExtraLH = secLH;
      if (needH <= availNoteH || sz === 17) break;
    }
  }

  let totalBlockH = eyeFontSize + Math.round(14 * s) + titleLines.length * titleLH;
  if (authorLine) totalBlockH += Math.round(34 * s);
  if (noteLines.length > 0) {
    totalBlockH += Math.round(28 * s) + noteLines.length * noteLH;
    if (noteExtraLines.length > 0) totalBlockH += Math.round(6 * s) + noteExtraLines.length * noteExtraLH;
  }

  const rightStartTop = covY + Math.max(0, Math.round((covH - totalBlockH) * 0.42));
  let curY = rightStartTop + eyeFontSize;
  tctx.textAlign = 'left';
  tctx.fillStyle = '#333333';
  tctx.font = `700 ${eyeFontSize}px ${bodySerif}`;
  tctx.fillText('当前阅读', rightX, curY);
  curY += Math.round(14 * s) + bookTitleSize;

  tctx.fillStyle = '#0D0D0D';
  tctx.font = `700 ${bookTitleSize}px ${bodySerif}`;
  titleLines.forEach((ln, idx) => {
    tctx.fillText(ln, rightX, curY + idx * titleLH);
  });
  curY += (titleLines.length - 1) * titleLH;

  if (authorLine) {
    curY += Math.round(34 * s);
    tctx.fillStyle = '#555555';
    tctx.font = `400 ${authorSize}px ${stampFont}`;
    tctx.fillText(authorLine, rightX, curY);
  }
  if (noteLines.length > 0) {
    curY += Math.round(18 * s);
    tctx.fillStyle = '#222222';
    tctx.fillRect(rightX, curY, Math.round(32 * s), Math.max(2, Math.round(2.5 * s)));
    curY += Math.round(26 * s) + Math.round(noteSize * 0.25);
    tctx.font = `400 ${noteSize}px ${bodySerif}`;
    noteLines.forEach((ln, idx) => {
      tctx.fillText(ln, rightX, curY + idx * noteLH);
    });
    curY += (noteLines.length - 1) * noteLH;
    if (noteExtraLines.length > 0) {
      curY += Math.round(8 * s);
      tctx.fillStyle = '#4A4A4A';
      tctx.font = `400 ${Math.round(noteSize * 0.9)}px ${bodySerif}`;
      noteExtraLines.forEach((ln, idx) => {
        tctx.fillText(ln, rightX, curY + (idx + 1) * noteExtraLH - Math.round(6 * s));
      });
    }
  }

  // D. Tear Line
  drawLiveDashedHLine(tctx, cardX + Math.round(24 * s), notchY, cardX + cardW - Math.round(24 * s), '#9E9E9E', Math.max(1.5, 2 * s), Math.round(10 * s), Math.round(8 * s));

  // E. Today Summary
  const sumHeadY = notchY + Math.round(58 * s);
  tctx.textAlign = 'left';
  tctx.fillStyle = '#0D0D0D';
  tctx.font = `700 ${Math.round(27 * s)}px ${bodySerif}`;
  tctx.fillText('今日摘要', innerL, sumHeadY);
  const sumZhW = tctx.measureText('今日摘要').width;
  tctx.font = `400 ${Math.round(25 * s)}px ${stampFont}`;
  tctx.fillText('SUMMARY', innerL + sumZhW + Math.round(14 * s), sumHeadY);

  const sumRuleY = sumHeadY + Math.round(20 * s);
  tctx.fillStyle = '#C8C8C8';
  tctx.fillRect(innerL, sumRuleY, innerW, Math.max(1, Math.round(1.5 * s)));

  const midX = Math.round(cardX + cardW / 2);
  const colTop = sumRuleY + Math.round(30 * s);
  const colBot = colTop + Math.round(126 * s);
  tctx.fillStyle = '#9E9E9E';
  tctx.fillRect(midX, colTop, Math.max(1, Math.round(1.5 * s)), colBot - colTop);

  const labelY = colTop + Math.round(24 * s);
  const valY = colTop + Math.round(104 * s);
  const leftMaxW = midX - innerL - Math.round(24 * s);
  const rightColX = midX + Math.round(34 * s);
  const rightMaxW = innerR - rightColX;

  tctx.textAlign = 'left';
  tctx.fillStyle = '#333333';
  tctx.font = `400 ${Math.round(21 * s)}px ${bodySerif}`;
  tctx.fillText(liveMetricLabel(cfg.leftMetric), innerL, labelY);
  tctx.fillText(liveMetricLabel(cfg.rightMetric), rightColX, labelY);

  drawLiveMetricValue(tctx, cfg.leftMetric, innerL, valY, leftMaxW, s, data, stampFont, bodySerif);
  drawLiveMetricValue(tctx, cfg.rightMetric, rightColX, valY, rightMaxW, s, data, stampFont, bodySerif);

  // F. Bottom Dashed Separator + Barcode + Footer
  const footTextY = cardBottom - Math.round(42 * s);
  const barcodeH = Math.round(76 * s);
  const barcodeY = footTextY - Math.round(40 * s) - barcodeH;
  const botDashY = Math.round((colBot + barcodeY) / 2);
  drawLiveDashedHLine(tctx, innerL, botDashY, innerR, '#CCCCCC', Math.max(1, 1.5 * s), Math.round(7 * s), Math.round(6 * s));

  drawLiveBarcode(tctx, innerL, barcodeY, innerW, barcodeH, data.todayStr + '|' + (data.book.id || data.book.name || 'legado'));
  tctx.textAlign = 'center';
  tctx.fillStyle = '#333333';
  tctx.font = `400 ${Math.round(19 * s)}px ${stampFont}`;
  tctx.fillText(`阅读记录  ·  READING LOG  ·  ${data.todayStr}`, cardX + cardW / 2, footTextY);

  // G. Punch scalloped teeth & side tear notches with destination-out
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

  ctx.save();
  ctx.shadowColor = 'rgba(0, 0, 0, 0.36)';
  ctx.shadowBlur = Math.round(24 * s);
  ctx.shadowOffsetY = Math.round(6 * s);
  ctx.drawImage(ticket, 0, 0);
  ctx.restore();
}

function drawLivePeriodBill(ctx, W, H, cfg, data) {
  const g = drawLivePerforatedPaperCard(ctx, W, H);
  const s = g.s;
  const stampFont = receiptStampFont();
  const bodySerif = receiptBodySerif();

  const fmtDot = (dt) => `${dt.getFullYear()}.${String(dt.getMonth() + 1).padStart(2, '0')}.${String(dt.getDate()).padStart(2, '0')}`;
  const fmtMd = (dt) => `${String(dt.getMonth() + 1).padStart(2, '0')}.${String(dt.getDate()).padStart(2, '0')}`;
  const fmtRange = (a, b) => a.getFullYear() !== b.getFullYear()
    ? `${fmtDot(a)} – ${fmtDot(b)}`
    : `${fmtDot(a)} – ${fmtMd(b)}`;
  let startDt, endDt, titleLabel, subLabel;
  if (cfg.billPeriod === '7d') {
    startDt = new Date(data.now.getFullYear(), data.now.getMonth(), data.now.getDate() - 6);
    endDt = data.now;
    titleLabel = '近七日书单';
    subLabel = fmtRange(startDt, endDt);
  } else if (cfg.billPeriod === 'month') {
    startDt = new Date(data.now.getFullYear(), data.now.getMonth(), 1);
    endDt = data.now;
    titleLabel = '本月书单';
    subLabel = fmtRange(startDt, endDt);
  } else {
    const wd = data.now.getDay() === 0 ? 7 : data.now.getDay();
    startDt = new Date(data.now.getFullYear(), data.now.getMonth(), data.now.getDate() - (wd - 1));
    endDt = new Date(startDt.getFullYear(), startDt.getMonth(), startDt.getDate() + 6);
    titleLabel = '本周书单';
    subLabel = fmtRange(startDt, endDt);
  }
  const startStr = fmtLiveYmd(startDt);
  const endStr = fmtLiveYmd(endDt);

  let items = [];
  if (data.stats && Array.isArray(data.stats.books)) {
    data.stats.books.forEach(bs => {
      let pSec = 0;
      let pLast = '';
      if (Array.isArray(bs.daily) && bs.daily.length > 0) {
        bs.daily.forEach(d => {
          if (d.date >= startStr && d.date <= endStr && d.sec > 0) {
            pSec += Number(d.sec);
            if (d.date > pLast) pLast = d.date;
          }
        });
      } else if (bs.lastDate >= startStr && bs.lastDate <= endStr) {
        pSec = Number(bs.recentSec || bs.totalSec || 0);
        pLast = bs.lastDate;
      }
      if (pSec <= 0) return;
      const sb = data.shelfById.get(String(bs.id));
      const pct = sb ? (sb.finished ? 100 : (sb.progressPct >= 0 ? Math.min(100, sb.progressPct) : null)) : (bs.finished ? 100 : null);
      items.push({
        id: String(bs.id || ''),
        name: String((sb && sb.name) || bs.name || '未命名书籍'),
        author: String((sb && sb.author) || bs.author || ''),
        sec: pSec,
        lastDate: pLast,
        finished: !!(sb ? sb.finished : bs.finished),
        pct,
        hasPct: pct != null,
        quote: String(bs.id) === data.book.id ? data.noteQuote : ''
      });
    });
    items.sort((a, b) => b.sec - a.sec || b.lastDate.localeCompare(a.lastDate) || a.name.localeCompare(b.name));
  }
  if (!data.stats && items.length === 0) {
    items = [
      { id: 'd1', name: data.book.name, author: data.book.author || '茨威格', sec: Math.max(data.todaySec, 5400), pct: data.book.pct, hasPct: true, finished: false, quote: data.noteQuote },
      { id: 'd2', name: '百年孤独', author: '马尔克斯', sec: 3900, pct: 48, hasPct: true, finished: false, quote: '过去都是假的，回忆没有归路。' },
      { id: 'd3', name: '卡拉马佐夫兄弟', author: '陀思妥耶夫斯基', sec: 2820, pct: 31, hasPct: true, finished: false, quote: '要爱具体的人，不要爱抽象的人。' },
      { id: 'd4', name: '局外人', author: '加缪', sec: 1620, pct: 100, hasPct: true, finished: true, quote: '' },
      { id: 'd5', name: '悉达多', author: '黑塞', sec: 960, pct: 22, hasPct: true, finished: false, quote: '' }
    ];
  }

  const totalBookCount = items.length;
  const allBooksSec = items.reduce((acc, it) => acc + it.sec, 0);
  const limit = cfg.billLimit === 3 ? 3 : 5;
  const shown = items.slice(0, limit);

  let periodDailySec = 0;
  let activeDays = 0;
  if (data.stats && Array.isArray(data.stats.daily)) {
    data.stats.daily.forEach(d => {
      if (d.date >= startStr && d.date <= endStr && d.sec > 0) {
        periodDailySec += Number(d.sec);
        activeDays++;
      }
    });
  }
  const totalBillSec = Math.max(periodDailySec, allBooksSec);
  if (!data.stats && activeDays === 0) activeDays = Math.min(7, Math.max(1, shown.length));
  const avgSec = activeDays > 0 ? Math.round(totalBillSec / activeDays) : 0;

  // Header (aligned with renderPeriodBillGray L428-455)
  const topY = g.cardTop + Math.round(44 * s);
  const logoSize = Math.round(44 * s);
  const drawnW = drawLiveLegadoLogoMark(ctx, g.innerL, topY, logoSize);
  ctx.fillStyle = '#1E1E1E';
  ctx.font = `400 ${Math.round(20 * s)}px ${stampFont}`;
  ctx.textAlign = 'left';
  ctx.fillText('LEGADO PLUS', g.innerL + drawnW + Math.round(12 * s), topY + Math.round(29 * s));

  ctx.fillStyle = '#444444';
  ctx.font = `400 ${Math.round(21 * s)}px ${stampFont}`;
  ctx.fillText('统计周期：' + subLabel, g.innerL, topY + Math.round(86 * s));
  ctx.fillText(`阅读活跃：${activeDays} 天  ·  书目 ${totalBookCount} 本`, g.innerL, topY + Math.round(120 * s));

  ctx.textAlign = 'right';
  ctx.fillStyle = '#0D0D0D';
  ctx.font = `700 ${Math.round(60 * s)}px ${bodySerif}`;
  ctx.fillText('阅读账单', g.innerR, topY + Math.round(62 * s));
  ctx.fillStyle = '#333333';
  ctx.font = `700 ${Math.round(23 * s)}px ${stampFont}`;
  ctx.fillText('READING BILL · ' + titleLabel, g.innerR, topY + Math.round(102 * s));

  const rule1Y = topY + Math.round(150 * s);
  ctx.fillStyle = '#141414';
  ctx.fillRect(g.innerL, rule1Y, g.innerW, Math.max(2, Math.round(2.5 * s)));

  const thY = rule1Y + Math.round(34 * s);
  const colAuthorR = g.innerR - Math.round(176 * s);
  const thPx = Math.round(20 * s);
  ctx.fillStyle = '#555555';
  ctx.font = `700 ${thPx}px ${bodySerif}`;
  ctx.textAlign = 'left';
  ctx.fillText('书目明细', g.innerL, thY);
  ctx.textAlign = 'right';
  ctx.fillText('作者', colAuthorR, thY);
  ctx.fillText('阅读时长', g.innerR, thY);

  const rule2Y = thY + Math.round(18 * s);
  ctx.fillStyle = '#BDBDBD';
  ctx.fillRect(g.innerL, rule2Y, g.innerW, Math.max(1, Math.round(1.5 * s)));

  const footY = g.cardBottom - Math.round(36 * s);
  const botAreaTop = g.cardBottom - Math.round(208 * s);
  ctx.fillStyle = '#141414';
  ctx.fillRect(g.innerL, botAreaTop, g.innerW, Math.max(2, Math.round(2.5 * s)));

  const listTop = rule2Y + Math.round(26 * s);
  const listBot = botAreaTop - Math.round(16 * s);
  if (shown.length === 0) {
    const midY = Math.round((listTop + listBot) / 2);
    const emptyBillText = totalBillSec > 0 ? '本周期记录均来自未分书外部导入' : `${titleLabel}暂无阅读记录`;
    ctx.textAlign = 'center';
    ctx.fillStyle = '#555555';
    ctx.font = `400 ${Math.round(28 * s)}px ${bodySerif}`;
    ctx.fillText(emptyBillText, g.cardX + g.cardW / 2, midY);
  } else {
  const slotH = Math.max(Math.round(110 * s), Math.floor((listBot - listTop) / shown.length));
  const quoteMaxLines = limit <= 3 ? 2 : 1;
  const numPx = Math.round(24 * s);
  const titlePx = Math.round(28 * s);
  const authorPx = Math.round(20 * s);
  const quotePx = Math.round(20 * s);
  const progPx = Math.round(18 * s);

  shown.forEach((bk, idx) => {
    const y0 = listTop + idx * slotH;
    const numStr = `NO.${idx + 1}`;
    ctx.textAlign = 'left';
    ctx.fillStyle = '#0D0D0D';
    ctx.font = `700 ${numPx}px ${stampFont}`;
    ctx.fillText(numStr, g.innerL, y0 + Math.round(28 * s));
    const numW = Math.round(ctx.measureText(numStr).width) + Math.round(14 * s);

    ctx.textAlign = 'right';
    ctx.fillStyle = '#111111';
    ctx.font = `700 ${numPx}px ${stampFont}`;
    ctx.fillText(fmtLiveCompactDuration(bk.sec), g.innerR, y0 + Math.round(28 * s));

    if (bk.author) {
      ctx.fillStyle = '#555555';
      ctx.font = `400 ${authorPx}px ${bodySerif}`;
      ctx.fillText(truncateLiveLine(ctx, bk.author, 170 * s), colAuthorR, y0 + Math.round(27 * s));
    }

    const titleMaxW = Math.max(200 * s, colAuthorR - Math.round(190 * s) - (g.innerL + numW));
    ctx.textAlign = 'left';
    ctx.fillStyle = '#0D0D0D';
    ctx.font = `700 ${titlePx}px ${bodySerif}`;
    ctx.fillText(truncateLiveLine(ctx, bk.name, titleMaxW), g.innerL + numW, y0 + Math.round(29 * s));

    let subY = y0 + Math.round(62 * s);
    if (cfg.billShowExcerpt && bk.quote) {
      ctx.fillStyle = '#4A4A4A';
      ctx.font = `400 ${quotePx}px ${bodySerif}`;
      const qLines = wrapLiveText(ctx, '摘：' + bk.quote, g.innerW - 24 * s, quoteMaxLines);
      qLines.forEach((ln, li) => {
        ctx.fillText(ln, g.innerL, subY + li * Math.round(27 * s));
      });
      subY += qLines.length * Math.round(27 * s) + Math.round(6 * s);
    }
    if (cfg.billShowProgress && bk.hasPct) {
      const progText = bk.finished ? '进度 100% · 已读完' : `进度 ${bk.pct}%`;
      ctx.fillStyle = '#444444';
      ctx.font = `400 ${progPx}px ${stampFont}`;
      ctx.fillText(progText, g.innerL, subY + Math.round(4 * s));
      const pw = Math.round(ctx.measureText(progText).width) + Math.round(14 * s);
      const barW = Math.min(Math.round(200 * s), g.innerW - pw - Math.round(20 * s));
      if (barW > Math.round(60 * s)) {
        const barH = Math.max(4, Math.round(6 * s));
        const barY = subY - Math.round(4 * s);
        ctx.fillStyle = '#D8D8D8';
        ctx.fillRect(g.innerL + pw, barY, barW, barH);
        const fillW = Math.round(barW * bk.pct / 100);
        if (fillW > 0) {
          ctx.fillStyle = '#181818';
          ctx.fillRect(g.innerL + pw, barY, fillW, barH);
        }
      }
    }

    if (idx < shown.length - 1) {
      drawLiveDashedHLine(ctx, g.innerL, y0 + slotH - Math.round(12 * s), g.innerR, '#D4D4D4', Math.max(1, Math.round(1.2 * s)), Math.max(3, Math.round(5 * s)), Math.max(3, Math.round(5 * s)));
    }
  });
  }

  // Bottom Barcode + Total
  const bcW = Math.round(g.innerW * 0.48);
  const bcH = Math.round(74 * s);
  const bcY = botAreaTop + Math.round(34 * s);
  drawLiveBarcode(ctx, g.innerL, bcY, bcW, bcH, `${data.todayStr}|${cfg.billPeriod}|${shown.length}`);
  ctx.textAlign = 'left';
  ctx.fillStyle = '#444444';
  ctx.font = `400 ${Math.round(17 * s)}px ${stampFont}`;
  ctx.fillText(`周期阅读明细 · ${data.todayStr}`, g.innerL, footY);

  const sumBoxX = g.innerL + bcW + Math.round(38 * s);
  const sumBoxW = g.innerR - sumBoxX;
  ctx.fillStyle = '#444444';
  ctx.font = `700 ${Math.round(22 * s)}px ${bodySerif}`;
  ctx.fillText('账单合计', sumBoxX, botAreaTop + Math.round(48 * s));
  drawLiveDurationValue(ctx, totalBillSec, sumBoxX, botAreaTop + Math.round(108 * s), sumBoxW, s, stampFont, bodySerif);
  ctx.fillStyle = '#666666';
  ctx.font = `400 ${Math.round(19 * s)}px ${bodySerif}`;
  ctx.fillText('活跃日均 ' + fmtLiveCompactDuration(avgSec), sumBoxX, footY);
}

function drawLiveCalendarContArrow(ctx, x, y, h, color, s) {
  // Keep the pixel geometry in sync with drawCalendarContArrowGray.
  const armW = Math.max(6, Math.round(8 * s));
  const inset = Math.round(3 * s);
  const t = Math.max(1, Math.round(1.8 * s));
  const head = Math.max(2, Math.round(4 * s));
  const stem = Math.round(7 * s);
  const top = y + Math.floor((h - stem - t - head) / 2);
  const mid = top + stem;
  ctx.fillStyle = color;
  ctx.fillRect(x - inset, top, t, stem);
  ctx.fillRect(x - inset, mid, armW + inset, t);
  for (let d = 1; d <= head; d++) {
    const left = x + armW - d - t;
    ctx.fillRect(left, mid - d, t, 1);
    ctx.fillRect(left, mid + t - 1 + d, t, 1);
  }
  return armW + Math.round(4 * s);
}

function drawLiveReadingCalendar(ctx, W, H, cfg, data) {
  const s = W / 1072.0;
  const stampFont = receiptStampFont();
  const bodySerif = receiptBodySerif();
  ctx.fillStyle = '#FFFFFF';
  ctx.fillRect(0, 0, W, H);

  const yr = data.now.getFullYear();
  const mon = data.now.getMonth() + 1;
  const todayDay = data.now.getDate();
  const daysInMonth = new Date(yr, mon, 0).getDate();
  const firstSun0 = new Date(yr, mon - 1, 1).getDay();
  const monEn = ['JAN', 'FEB', 'MAR', 'APR', 'MAY', 'JUN', 'JUL', 'AUG', 'SEP', 'OCT', 'NOV', 'DEC'][mon - 1];
  const ymPrefix = `${yr}${String(mon).padStart(2, '0')}`;

  const daySums = new Array(daysInMonth + 1).fill(0);
  const hasGlobalDay = new Array(daysInMonth + 1).fill(false);
  if (data.stats && Array.isArray(data.stats.daily)) {
    data.stats.daily.forEach(d => {
      if (String(d.date).startsWith(ymPrefix) && String(d.date).length === 8 && d.sec > 0) {
        const dayNum = Number(String(d.date).slice(6, 8));
        if (dayNum >= 1 && dayNum <= daysInMonth) {
          daySums[dayNum] += Number(d.sec);
          hasGlobalDay[dayNum] = true;
        }
      }
    });
  }

  let monthBooks = [];
  if (data.stats && Array.isArray(data.stats.books)) {
    data.stats.books.forEach(bs => {
      if (!Array.isArray(bs.daily)) return;
      const daily = new Array(daysInMonth + 1).fill(0);
      let mSec = 0;
      bs.daily.forEach(d => {
        if (String(d.date).startsWith(ymPrefix) && String(d.date).length === 8 && d.sec > 0) {
          const dayNum = Number(String(d.date).slice(6, 8));
          if (dayNum >= 1 && dayNum <= daysInMonth) {
            daily[dayNum] += Number(d.sec);
            mSec += Number(d.sec);
            if (!hasGlobalDay[dayNum]) daySums[dayNum] += Number(d.sec);
          }
        }
      });
      if (mSec > 0) {
        const sb = data.shelfById.get(String(bs.id));
        monthBooks.push({ id: String(bs.id || ''), name: String((sb && sb.name) || bs.name || ''), monthSec: mSec, daily });
      }
    });
    monthBooks.sort((a, b) => b.monthSec - a.monthSec || a.name.localeCompare(b.name));
  }

  let monthTotalSec = 0;
  let monthActiveDays = 0;
  for (let d = 1; d <= daysInMonth; d++) {
    if (daySums[d] > 0) {
      monthTotalSec += daySums[d];
      monthActiveDays++;
    }
  }
  if (!data.stats && monthActiveDays === 0) {
    const b1Daily = new Array(daysInMonth + 1).fill(0);
    const b2Daily = new Array(daysInMonth + 1).fill(0);
    const b3Daily = new Array(daysInMonth + 1).fill(0);
    for (let d = 1; d <= todayDay; d++) {
      if (d <= Math.min(todayDay, 9) || d >= Math.max(1, todayDay - 4)) {
        b1Daily[d] = 1800;
        daySums[d] += 1800;
      }
      if (d >= 2 && d <= Math.min(todayDay, 7)) {
        b2Daily[d] = 1200;
        daySums[d] += 1200;
      }
      if (d >= Math.max(1, todayDay - 2) && d <= todayDay) {
        b3Daily[d] = 900;
        daySums[d] += 900;
      }
    }
    monthBooks = [
      { id: 'd1', name: data.book.name, monthSec: 18000, daily: b1Daily },
      { id: 'd2', name: '百年孤独', monthSec: 7200, daily: b2Daily },
      { id: 'd3', name: '局外人', monthSec: 3600, daily: b3Daily }
    ];
    for (let d = 1; d <= daysInMonth; d++) {
      if (daySums[d] > 0) {
        monthTotalSec += daySums[d];
        monthActiveDays++;
      }
    }
  }

  const padX = Math.round(54 * s);
  const innerL = padX;
  const innerR = W - padX;
  const innerW = innerR - innerL;
  const topY = Math.round(58 * s);

  ctx.textAlign = 'left';
  ctx.fillStyle = '#0D0D0D';
  ctx.font = `700 ${Math.round(58 * s)}px ${bodySerif}`;
  ctx.fillText(`${mon}月 · ${monEn} ${yr}`, innerL, topY + Math.round(48 * s));
  ctx.fillStyle = '#555555';
  ctx.font = `400 ${Math.round(20 * s)}px ${stampFont}`;
  ctx.fillText('LEGADO PLUS  ·  READING CALENDAR', innerL, topY + Math.round(86 * s));

  const statW = Math.round(350 * s);
  const statX = innerR - statW;
  const statH = Math.round(86 * s);
  fillLiveRoundedRect(ctx, statX, topY + Math.round(4 * s), statW, statH, Math.round(8 * s), null, '#181818', Math.max(1, 1.5 * s));
  const statCols = [
    ['本月活跃', `${monthActiveDays} 天`],
    ['本月时长', fmtLiveShortMin(monthTotalSec)],
    ['连续阅读', `${data.currentStreak} 天`]
  ];
  statCols.forEach((sc, i) => {
    const cx = statX + Math.round((statW / 3) * i + statW / 6);
    if (i > 0) {
      ctx.fillStyle = '#D4D4D4';
      ctx.fillRect(statX + Math.round((statW / 3) * i), topY + Math.round(18 * s), Math.max(1, Math.round(s)), Math.round(58 * s));
    }
    ctx.textAlign = 'center';
    ctx.fillStyle = '#666666';
    ctx.font = `400 ${Math.round(17 * s)}px ${bodySerif}`;
    ctx.fillText(sc[0], cx, topY + Math.round(34 * s));
    ctx.fillStyle = '#0D0D0D';
    ctx.font = `700 ${Math.round(24 * s)}px ${stampFont}`;
    ctx.fillText(sc[1], cx, topY + Math.round(68 * s));
  });

  const weekLabels = cfg.calWeekStart === 'sun'
    ? ['日', '一', '二', '三', '四', '五', '六']
    : ['一', '二', '三', '四', '五', '六', '日'];
  const headerY = topY + Math.round(136 * s);
  const colW = innerW / 7.0;
  ctx.fillStyle = '#222222';
  ctx.font = `700 ${Math.round(22 * s)}px ${bodySerif}`;
  ctx.textAlign = 'center';
  weekLabels.forEach((lbl, idx) => {
    ctx.fillText(lbl, innerL + Math.round((idx + 0.5) * colW), headerY);
  });

  const gridTop = headerY + Math.round(18 * s);
  const footRuleY = H - Math.round(102 * s);
  const gridBot = footRuleY - Math.round(22 * s);
  const startOffset = cfg.calWeekStart === 'sun' ? firstSun0 : (firstSun0 === 0 ? 6 : firstSun0 - 1);
  const numRows = Math.floor((startOffset + daysInMonth + 6) / 7);
  const totalCells = numRows * 7;
  const rowH = (gridBot - gridTop) / numRows;

  ctx.fillStyle = '#141414';
  ctx.fillRect(innerL, gridTop, innerW, Math.max(2, Math.round(2.5 * s)));
  ctx.fillStyle = '#CFCFCF';
  for (let r = 1; r < numRows; r++) {
    ctx.fillRect(innerL, gridTop + Math.round(r * rowH), innerW, Math.max(1, Math.round(1.2 * s)));
  }
  ctx.fillStyle = '#141414';
  ctx.fillRect(innerL, gridBot, innerW, Math.max(2, Math.round(2.5 * s)));
  for (let col = 0; col <= 7; col++) {
    const gx = innerL + Math.round(col * colW);
    ctx.fillStyle = (col === 0 || col === 7) ? '#D6D6D6' : '#E0E0E0';
    ctx.fillRect(gx, gridTop, Math.max(1, Math.round(s)), gridBot - gridTop);
  }

  for (let cell = 0; cell < totalCells; cell++) {
    const r = Math.floor(cell / 7);
    const col = cell % 7;
    const day = cell - startOffset + 1;
    if (day < 1 || day > daysInMonth) continue;
    const cx = innerL + Math.round(col * colW);
    const cy = gridTop + Math.round(r * rowH);
    const isToday = day === todayDay;
    const isFuture = day > todayDay;
    if (isToday) {
      const bx = cx + Math.round(8 * s);
      const by = cy + Math.round(8 * s);
      const bw = Math.round(34 * s);
      const bh = Math.round(30 * s);
      fillLiveRoundedRect(ctx, bx, by, bw, bh, Math.round(6 * s), '#111111', null, 0);
      ctx.textAlign = 'center';
      ctx.fillStyle = '#FFFFFF';
      ctx.font = `700 ${Math.round(20 * s)}px ${stampFont}`;
      ctx.fillText(String(day), bx + bw / 2, cy + Math.round(30 * s));
    } else {
      ctx.textAlign = 'left';
      ctx.fillStyle = isFuture ? '#AEAEAE' : '#111111';
      ctx.font = `400 ${Math.round(21 * s)}px ${stampFont}`;
      ctx.fillText(String(day), cx + Math.round(10 * s), cy + Math.round(30 * s));
    }
    if (cfg.calShowDailyMin && daySums[day] > 0) {
      const rightEdge = innerL + Math.round((col + 1) * colW) - Math.round(8 * s);
      ctx.textAlign = 'right';
      ctx.fillStyle = '#555555';
      ctx.font = `400 ${Math.round(17 * s)}px ${stampFont}`;
      ctx.fillText(fmtLiveShortMin(daySums[day]), rightEdge, cy + Math.round(29 * s));
    }
  }

  // Book span bars per week row (aligned with renderReadingCalendarGray L780-912)
  const barStyles = [
    { bg: '#161616', fg: '#FFFFFF', border: null },
    { bg: '#666666', fg: '#FFFFFF', border: null },
    { bg: '#EBEBEB', fg: '#111111', border: '#9E9E9E' },
    { bg: '#383838', fg: '#FFFFFF', border: null },
    { bg: '#F7F7F7', fg: '#111111', border: '#333333' }
  ];
  const maxBars = cfg.calMaxBars === 3 ? 3 : 2;
  const barAreaTopOff = Math.round(46 * s);
  let barH = maxBars === 3 ? Math.round(34 * s) : Math.round(42 * s);
  let barGap = maxBars === 3 ? Math.round(6 * s) : Math.round(9 * s);
  if (numRows >= 6) {
    barH = Math.round(barH * 0.84);
    barGap = Math.max(4, Math.round(barGap * 0.8));
  }
  const barFontPx = maxBars === 3 ? Math.round(17 * s) : Math.round(18 * s);

  for (let r = 0; r < numRows; r++) {
    const rowY = gridTop + Math.round(r * rowH);
    const rowDays = new Array(7).fill(0);
    for (let col = 0; col < 7; col++) {
      const d = r * 7 + col - startOffset + 1;
      if (d >= 1 && d <= daysInMonth) rowDays[col] = d;
    }

    const segments = [];
    monthBooks.forEach((bk, bIdx) => {
      let startCol = -1;
      for (let col = 0; col <= 7; col++) {
        const active = col < 7 && rowDays[col] > 0 && bk.daily[rowDays[col]] > 0;
        if (active && startCol === -1) {
          startCol = col;
        } else if (!active && startCol !== -1) {
          const endCol = col - 1;
          const firstDay = rowDays[startCol];
          const continued = firstDay > 1 && bk.daily[firstDay - 1] > 0;
          segments.push({ bIdx, name: bk.name, startCol, endCol, span: endCol - startCol + 1, isContinued: continued });
          startCol = -1;
        }
      }
    });
    segments.sort((a, b) => a.startCol - b.startCol || b.span - a.span || a.bIdx - b.bIdx);

    const laneBusy = Array.from({ length: 7 }, () => [false, false, false]);
    segments.forEach(seg => {
      let chosenLane = -1;
      for (let lane = 0; lane < maxBars; lane++) {
        let ok = true;
        for (let col = seg.startCol; col <= seg.endCol; col++) {
          if (laneBusy[col][lane]) { ok = false; break; }
        }
        if (ok) { chosenLane = lane; break; }
      }
      if (chosenLane === -1) return;
      for (let col = seg.startCol; col <= seg.endCol; col++) laneBusy[col][chosenLane] = true;

      const bx = innerL + Math.round(seg.startCol * colW) + Math.round(4 * s);
      const bxEnd = innerL + Math.round((seg.endCol + 1) * colW) - Math.round(4 * s);
      const bw = Math.max(Math.round(24 * s), bxEnd - bx);
      const by = rowY + barAreaTopOff + chosenLane * (barH + barGap);
      const st = barStyles[seg.bIdx % barStyles.length];
      fillLiveRoundedRect(ctx, bx, by, bw, barH, Math.max(2, Math.round(4 * s)), st.bg, st.border, Math.max(1, 1.2 * s));

      let textX = bx + Math.round(7 * s);
      let availTextW = bw - 14 * s;
      if (seg.isContinued) {
        const arrowW = drawLiveCalendarContArrow(ctx, textX, by, barH, st.fg, s);
        textX += arrowW;
        availTextW -= arrowW;
      }
      if (availTextW > 12 * s) {
        ctx.textAlign = 'left';
        ctx.fillStyle = st.fg;
        ctx.font = `400 ${barFontPx}px ${bodySerif}`;
        ctx.fillText(truncateLiveLine(ctx, seg.name, availTextW), textX, by + Math.round(barH * 0.68));
      }
    });
  }

  ctx.fillStyle = '#141414';
  ctx.fillRect(innerL, footRuleY, innerW, Math.max(2, Math.round(2 * s)));
  const avgMin = monthActiveDays > 0 ? Math.round(monthTotalSec / monthActiveDays / 60) : 0;
  const footSummary = `本月阅读 ${monthActiveDays} 天  ·  ${fmtLiveCompactDuration(monthTotalSec)}  ·  ${monthBooks.length} 本书  ·  日均 ${avgMin} 分钟`;
  ctx.textAlign = 'left';
  ctx.fillStyle = '#111111';
  ctx.font = `400 ${Math.round(22 * s)}px ${bodySerif}`;
  ctx.fillText(footSummary, innerL, footRuleY + Math.round(46 * s));
  ctx.textAlign = 'right';
  ctx.fillStyle = '#555555';
  ctx.font = `400 ${Math.round(20 * s)}px ${stampFont}`;
  ctx.fillText(`${yr}.${String(mon).padStart(2, '0')}`, innerR, footRuleY + Math.round(46 * s));
}

function drawLiveReadingPulse(ctx, W, H, cfg, data) {
  const g = drawLivePerforatedPaperCard(ctx, W, H);
  const s = g.s;
  const stampFont = receiptStampFont();
  const bodySerif = receiptBodySerif();
  const yr = data.now.getFullYear();
  const yrPrefix = String(yr);
  const dateDot = `${data.todayStr.slice(0, 4)}.${data.todayStr.slice(4, 6)}.${data.todayStr.slice(6, 8)}`;

  const dailyMap = new Map();
  let yearSec = 0;
  let totalDailySec = 0;
  let yearActiveDays = 0;
  const monthlySec = new Array(12).fill(0);
  if (data.stats && Array.isArray(data.stats.daily)) {
    data.stats.daily.forEach(d => {
      if (d.sec <= 0) return;
      dailyMap.set(String(d.date), Number(d.sec));
      totalDailySec += Number(d.sec);
      if (String(d.date).startsWith(yrPrefix) && String(d.date).length === 8) {
        yearSec += Number(d.sec);
        yearActiveDays++;
        const mIdx = Number(String(d.date).slice(4, 6)) - 1;
        if (mIdx >= 0 && mIdx < 12) monthlySec[mIdx] += Number(d.sec);
      }
    });
  }
  if (yearSec === 0 && data.stats && Array.isArray(data.stats.years)) {
    const ys = data.stats.years.find(y => Number(y.year) === yr && Number(y.sec) > 0);
    if (ys) yearSec = Number(ys.sec);
  }
  if (!data.stats && yearSec === 0) {
    yearSec = data.totalSec;
    yearActiveDays = Math.max(12, data.currentStreak);
    for (let i = 0; i < 12; i++) monthlySec[i] = 1800 + ((i * 7 + 3) % 9) * 1200;
  }
  const isTotalScope = cfg.pulseTopMode === 'total';
  let totalSec = Math.max(0, Number(data.totalSec || 0));
  if (totalSec < totalDailySec) totalSec = totalDailySec;
  if (totalSec < yearSec) totalSec = yearSec;
  let totalActiveDays = Number((data.stats && data.stats.activeDays) || 0);
  if (totalActiveDays <= 0) totalActiveDays = dailyMap.size;
  if (totalActiveDays < yearActiveDays) totalActiveDays = yearActiveDays;

  const scopeSec = isTotalScope ? totalSec : yearSec;
  const scopeActiveDays = isTotalScope ? totalActiveDays : yearActiveDays;
  const scopeBadge = isTotalScope ? 'ALL TIME' : `YEAR ${yr}`;
  const scopeMidLabel = isTotalScope ? '全部累计阅读' : '今年累计阅读';
  const scopeMidSub = isTotalScope ? `累计活跃 ${totalActiveDays} 天` : `年内活跃 ${yearActiveDays} 天`;
  let avgMin = 0;
  if (scopeActiveDays > 0) {
    avgMin = Math.round(scopeSec / scopeActiveDays / 60);
  } else if (isTotalScope && data.stats && Number(data.stats.avgDailySec) > 0) {
    avgMin = Math.round(Number(data.stats.avgDailySec) / 60);
  }
  const showTodayWeek = cfg.pulseShowTodayWeek !== false;
  let todaySec = Math.max(0, Number(data.todaySec || 0));
  if (todaySec === 0) todaySec = dailyMap.get(data.todayStr) || 0;
  let weekSec = Math.max(0, Number(data.weekSec || 0));
  if (weekSec < todaySec) weekSec = todaySec;
  let monthSec = Math.max(0, Number(data.monthSec || 0));
  if (monthSec === 0) {
    const monthPrefix = data.todayStr.slice(0, 6);
    dailyMap.forEach((sec, d) => {
      if (String(d).startsWith(monthPrefix)) monthSec += sec;
    });
  }
  if (monthSec === 0 && todaySec > 0) monthSec = todaySec;

  // Header
  const logoY = g.cardTop + Math.round((showTodayWeek ? 28 : 38) * s);
  const logoSize = Math.round((showTodayWeek ? 40 : 44) * s);
  const headTextOff = Math.round((showTodayWeek ? 27 : 30) * s);
  const headTextPx = Math.round((showTodayWeek ? 20 : 21) * s);
  const drawnW = drawLiveLegadoLogoMark(ctx, g.innerL, logoY, logoSize);
  ctx.fillStyle = '#1E1E1E';
  ctx.font = `400 ${headTextPx}px ${stampFont}`;
  ctx.textAlign = 'left';
  ctx.fillText('LEGADO PLUS', g.innerL + drawnW + Math.round(14 * s), logoY + headTextOff);
  ctx.textAlign = 'right';
  ctx.fillText(scopeBadge, g.innerR, logoY + headTextOff);

  const titleY = logoY + logoSize + Math.round((showTodayWeek ? 46 : 54) * s);
  ctx.textAlign = 'left';
  ctx.fillStyle = '#0D0D0D';
  ctx.font = `700 ${Math.round((showTodayWeek ? 48 : 52) * s)}px ${stampFont}`;
  ctx.fillText('READING PULSE', g.innerL, titleY);

  const subY = titleY + Math.round((showTodayWeek ? 32 : 38) * s);
  ctx.fillStyle = '#333333';
  ctx.font = `400 ${Math.round((showTodayWeek ? 21 : 22) * s)}px ${stampFont}`;
  ctx.fillText('阅读脉搏与长期节奏  ·  截至 ' + dateDot, g.innerL, subY);

  const rule1Y = subY + Math.round((showTodayWeek ? 20 : 26) * s);
  ctx.fillStyle = '#181818';
  ctx.fillRect(g.innerL, rule1Y, g.innerW, Math.max(2, Math.round(2 * s)));

  // Top KPI Area: always keep the clean single-row 3-column KPI layout.
  const kpiTop = rule1Y + Math.round((showTodayWeek ? 18 : 24) * s);
  const kpiBot = kpiTop + Math.round((showTodayWeek ? 112 : 120) * s);
  const vLinePad = Math.round((showTodayWeek ? 4 : 6) * s);
  const lblOff = Math.round((showTodayWeek ? 22 : 26) * s);
  const valOff = Math.round((showTodayWeek ? 70 : 76) * s);
  const subKpiOff = Math.round((showTodayWeek ? 100 : 108) * s);
  const rule2Y = kpiBot + Math.round((showTodayWeek ? 14 : 20) * s);
  const colW = g.innerW / 3.0;
  const kpis = [
    ['当前连续阅读', `${data.currentStreak} 天`, `最长连续 ${data.longestStreak} 天`],
    [scopeMidLabel, fmtLiveShortMin(scopeSec), scopeMidSub],
    ['日均阅读时长', `${avgMin} 分钟`, showTodayWeek ? ('本月 ' + fmtLiveShortMin(monthSec)) : ('本周 ' + fmtLiveShortMin(data.weekSec))]
  ];
  kpis.forEach((kp, idx) => {
    let kx = g.innerL + Math.round(idx * colW);
    if (idx > 0) {
      ctx.fillStyle = '#C8C8C8';
      ctx.fillRect(kx, kpiTop + vLinePad, Math.max(1, Math.round(1.2 * s)), kpiBot - kpiTop - vLinePad * 2);
      kx += Math.round(18 * s);
    }
    ctx.textAlign = 'left';
    ctx.fillStyle = '#4A4A4A';
    ctx.font = `400 ${Math.round(20 * s)}px ${bodySerif}`;
    ctx.fillText(kp[0], kx, kpiTop + lblOff);
    ctx.fillStyle = '#0D0D0D';
    ctx.font = `700 ${Math.round(40 * s)}px ${stampFont}`;
    ctx.fillText(kp[1], kx, kpiTop + valOff);
    ctx.fillStyle = '#666666';
    ctx.font = `400 ${Math.round(18 * s)}px ${bodySerif}`;
    ctx.fillText(kp[2], kx, kpiTop + subKpiOff);
  });
  ctx.fillStyle = '#CCCCCC';
  ctx.fillRect(g.innerL, rule2Y, g.innerW, Math.max(1, Math.round(1.5 * s)));
  let curY = rule2Y + Math.round((showTodayWeek ? 32 : 38) * s);

  if (cfg.pulseRange === 'year') {
    const hText = `${yr} 年度月度趋势`;
    ctx.textAlign = 'left';
    ctx.fillStyle = '#0D0D0D';
    ctx.font = `700 ${Math.round(24 * s)}px ${bodySerif}`;
    ctx.fillText(hText, g.innerL, curY);
    const zw = ctx.measureText(hText).width;
    ctx.fillStyle = '#555555';
    ctx.font = `400 ${Math.round(20 * s)}px ${stampFont}`;
    ctx.fillText('MONTHLY HOURS', g.innerL + Math.round(zw) + Math.round(12 * s), curY);

    curY += Math.round(28 * s);
    const chartH = Math.round(264 * s);
    const baseLineY = curY + chartH;
    const maxM = Math.max(3600, ...monthlySec);
    [0.33, 0.66, 1.0].forEach(r => {
      const gy = baseLineY - Math.round(chartH * r);
      drawLiveDashedHLine(ctx, g.innerL, gy, g.innerR, '#DFDFDF', 1, Math.max(3, Math.round(4 * s)), Math.max(3, Math.round(5 * s)));
    });
    ctx.fillStyle = '#181818';
    ctx.fillRect(g.innerL, baseLineY, g.innerW, Math.max(2, Math.round(2 * s)));

    const stepW = g.innerW / 12.0;
    const barW = Math.round(stepW * 0.56);
    const curMonthIdx = data.now.getMonth();
    monthlySec.forEach((sec, idx) => {
      let bh = Math.max(Math.round(8 * s), Math.round((sec / maxM) * (chartH - Math.round(34 * s))));
      const bx = g.innerL + Math.round(idx * stepW + (stepW - barW) / 2.0);
      let shade = idx === curMonthIdx ? '#0D0D0D' : '#555555';
      if (sec === 0) {
        shade = '#D8D8D8';
        bh = Math.max(4, Math.round(6 * s));
      }
      const by = baseLineY - bh;
      fillLiveRoundedRect(ctx, bx, by, barW, bh, Math.max(2, Math.round(4 * s)), shade, null, 0);
      if (sec > 0) {
        const lbl = sec < 3600 ? `${Math.max(1, Math.floor(sec / 60))}m` : `${Math.round(sec / 3600)}h`;
        ctx.textAlign = 'center';
        ctx.fillStyle = shade;
        ctx.font = `400 ${Math.round(15 * s)}px ${stampFont}`;
        ctx.fillText(lbl, bx + barW / 2, by - Math.round(8 * s));
      }
      ctx.textAlign = 'center';
      ctx.fillStyle = '#444444';
      ctx.font = `400 ${Math.round(17 * s)}px ${bodySerif}`;
      ctx.fillText(`${idx + 1}月`, bx + barW / 2, baseLineY + Math.round(26 * s));
    });
    curY = baseLineY + Math.round(54 * s);
  } else {
    ctx.textAlign = 'left';
    ctx.fillStyle = '#0D0D0D';
    ctx.font = `700 ${Math.round(24 * s)}px ${bodySerif}`;
    ctx.fillText('近 16 周阅读热力', g.innerL, curY);
    const zw = ctx.measureText('近 16 周阅读热力').width;
    ctx.fillStyle = '#555555';
    ctx.font = `400 ${Math.round(20 * s)}px ${stampFont}`;
    ctx.fillText('16 WEEKS HEATMAP', g.innerL + Math.round(zw) + Math.round(12 * s), curY);

    const shades = ['#F0F0F0', '#C4C4C4', '#6E6E6E', '#141414'];
    ctx.fillStyle = '#666666';
    ctx.font = `400 ${Math.round(17 * s)}px ${bodySerif}`;
    ctx.fillText('少', g.innerR - Math.round(142 * s), curY - Math.round(2 * s));
    const boxSz = Math.round(17 * s);
    shades.forEach((sh, si) => {
      const bx = g.innerR - Math.round(114 * s) + si * Math.round(23 * s);
      const by = curY - Math.round(17 * s);
      fillLiveRoundedRect(ctx, bx, by, boxSz, boxSz, Math.max(2, Math.round(3 * s)), sh, si === 0 ? '#CFCFCF' : null, 1);
    });
    ctx.fillStyle = '#666666';
    ctx.fillText('多', g.innerR - Math.round(18 * s), curY - Math.round(2 * s));

    curY += Math.round((showTodayWeek ? 28 : 32) * s);
    const labelLeftW = Math.round(34 * s);
    const cellGap = Math.round(8 * s);
    const colsCount = 16;
    const cellSize = Math.max(16, Math.floor((g.innerW - labelLeftW - (colsCount - 1) * cellGap) / colsCount));
    const gridLeft = g.innerL + labelLeftW;

    const wd = data.now.getDay() === 0 ? 7 : data.now.getDay();
    const today = new Date(data.now.getFullYear(), data.now.getMonth(), data.now.getDate());
    const curMon = new Date(today.getFullYear(), today.getMonth(), today.getDate() - (wd - 1));
    const startMon = new Date(curMon.getFullYear(), curMon.getMonth(), curMon.getDate() - (colsCount - 1) * 7);

    let lastLabelX = -1000;
    let lastMonth = 0;
    ctx.textAlign = 'left';
    ctx.fillStyle = '#666666';
    ctx.font = `400 ${Math.round(17 * s)}px ${bodySerif}`;
    for (let col = 0; col < colsCount; col++) {
      const colMon = new Date(startMon.getFullYear(), startMon.getMonth(), startMon.getDate() + col * 7);
      let ref = new Date(colMon.getFullYear(), colMon.getMonth(), colMon.getDate() + 3);
      if (ref > today) ref = today;
      const colMonth = ref.getMonth() + 1;
      if (col === 0 || colMonth !== lastMonth) {
        const px = gridLeft + col * (cellSize + cellGap);
        if (px - lastLabelX >= Math.round(44 * s)) {
          ctx.fillText(`${colMonth}月`, px, curY);
          lastLabelX = px;
          lastMonth = colMonth;
        }
      }
    }
    curY += Math.round((showTodayWeek ? 12 : 14) * s);

    const dayRowLbls = ['一', '', '三', '', '五', '', '日'];
    for (let row = 0; row < 7; row++) {
      const py = curY + row * (cellSize + cellGap);
      if (dayRowLbls[row]) {
        ctx.textAlign = 'left';
        ctx.fillStyle = '#666666';
        ctx.font = `400 ${Math.round(16 * s)}px ${bodySerif}`;
        ctx.fillText(dayRowLbls[row], g.innerL, py + Math.round(cellSize * 0.72));
      }
      for (let col = 0; col < colsCount; col++) {
        const px = gridLeft + col * (cellSize + cellGap);
        const cellDt = new Date(startMon.getFullYear(), startMon.getMonth(), startMon.getDate() + col * 7 + row);
        const dStr = fmtLiveYmd(cellDt);
        if (dStr > data.todayStr) {
          drawLiveDashedRect(ctx, px + 1, py + 1, cellSize - 2, cellSize - 2, '#DFDFDF');
          continue;
        }
        const sec = dailyMap.get(dStr) || 0;
        let shade = '#F0F0F0';
        if (!data.stats && dailyMap.size === 0) {
          shade = shades[(col * 3 + row * 5) % 4];
        } else if (sec >= 4200) {
          shade = '#141414';
        } else if (sec >= 2100) {
          shade = '#6E6E6E';
        } else if (sec > 0) {
          shade = '#C4C4C4';
        }
        fillLiveRoundedRect(ctx, px, py, cellSize, cellSize, Math.max(3, Math.round(6 * s)), shade, shade === '#F0F0F0' ? '#D8D8D8' : null, 1);
      }
    }
    curY += 7 * (cellSize + cellGap) + Math.round((showTodayWeek ? 14 : 18) * s);
  }

  const footTextY = g.cardBottom - Math.round((showTodayWeek ? 30 : 36) * s);
  const barcodeH = Math.round((showTodayWeek ? 56 : 68) * s);
  const barcodeY = footTextY - Math.round((showTodayWeek ? 30 : 34) * s) - barcodeH;
  const maxContentBot = barcodeY - Math.round((showTodayWeek ? 26 : 34) * s);
  const botDashOff = Math.round((showTodayWeek ? 16 : 18) * s);

  // Reserve space at the bottom for the receipt-style "今日摘要 SUMMARY" block when enabled.
  const sumBlockH = Math.round(154 * s);
  let midBot = maxContentBot;
  let sumDashY = 0;
  if (showTodayWeek) {
    if (!cfg.pulseShowCurrent && !cfg.pulseShowTop) {
      sumDashY = curY + Math.max(0, Math.floor((maxContentBot - curY - sumBlockH) / 2));
    } else {
      sumDashY = maxContentBot - sumBlockH;
    }
    midBot = sumDashY - Math.round(10 * s);
  }

  const tightAll = showTodayWeek && cfg.pulseShowTop;
  const curCheckH = tightAll ? 98 : (showTodayWeek ? 118 : 128);
  const curPreGap = tightAll ? 14 : (showTodayWeek ? 18 : 22);
  const curCardH = tightAll ? 82 : (showTodayWeek ? 96 : 102);
  const curMetaOff = tightAll ? 25 : (showTodayWeek ? 30 : 32);
  const curTitleOff = tightAll ? 55 : (showTodayWeek ? 64 : 68);
  const curPctOff = tightAll ? 48 : (showTodayWeek ? 56 : 58);
  const curBarOff = tightAll ? 68 : (showTodayWeek ? 79 : 84);
  const curAfterH = tightAll ? 94 : (showTodayWeek ? 114 : 124);
  const curMetaPx = tightAll ? 17 : 18;
  const curTitlePx = tightAll ? 24 : 26;
  const curPctPx = tightAll ? 28 : 32;
  const curBarH = tightAll ? 4 : 5;

  const expandedCurrent = cfg.pulseShowCurrent && !cfg.pulseShowTop && (midBot - curY) >= Math.round(216 * s);
  if (expandedCurrent) {
    drawLiveDashedHLine(ctx, g.innerL, curY, g.innerR, '#CCCCCC', 1, Math.max(4, Math.round(6 * s)), Math.max(4, Math.round(6 * s)));
    const availH = midBot - curY;
    const maxSecH = showTodayWeek ? 272 : 312;
    const minSecH = showTodayWeek ? 216 : 228;
    const secPad = showTodayWeek ? 22 : 28;
    const barOff = showTodayWeek ? 28 : 30;
    const headOff = showTodayWeek ? 48 : 52;
    const upperGap = showTodayWeek ? 38 : 44;
    const maxCovH = showTodayWeek ? 178 : 204;

    const sectionH = Math.min(Math.round(maxSecH * s), Math.max(Math.round(minSecH * s), availH - Math.round(secPad * s)));
    const topY = curY + Math.max(Math.round(12 * s), Math.floor((availH - sectionH) / 2));
    const botY = topY + sectionH;

    // Lower band: open full-width progress bar aligned with current_book receipt style.
    const progMetaY = botY;
    const progBarY = botY - Math.round(barOff * s);
    const progHeadY = botY - Math.round(headOff * s);

    ctx.textAlign = 'left';
    ctx.fillStyle = '#111111';
    ctx.font = `700 ${Math.round(22 * s)}px ${bodySerif}`;
    ctx.fillText('阅读进度', g.innerL, progHeadY);
    ctx.textAlign = 'right';
    ctx.fillStyle = '#0D0D0D';
    ctx.font = `700 ${Math.round(34 * s)}px ${stampFont}`;
    ctx.fillText(`${data.book.pct}%`, g.innerR, progHeadY);

    const trackH = Math.max(3, Math.round(4 * s));
    const fillH = Math.max(6, Math.round(8 * s));
    ctx.fillStyle = '#C8C8C8';
    ctx.fillRect(g.innerL, progBarY + Math.round((fillH - trackH) / 2), g.innerW, trackH);
    if (data.book.pct > 0) {
      ctx.fillStyle = '#0D0D0D';
      ctx.fillRect(g.innerL, progBarY, Math.round(g.innerW * data.book.pct / 100), fillH);
    }

    const leftParts = [];
    if (data.book.pageMode && data.book.chapterTotal > 0 && data.book.chapterIndex > 0) {
      leftParts.push(`${data.book.chapterIndex} / ${data.book.chapterTotal} 页`);
    } else if (data.book.chapterTotal > 0 && data.book.chapterIndex > 0) {
      leftParts.push(`第 ${data.book.chapterIndex} / ${data.book.chapterTotal} 章`);
    }
    const bookTotalSec = Number(data.bookTotalSec || 0);
    if (bookTotalSec > 0) leftParts.push('本书已读 ' + fmtLiveCompactDuration(bookTotalSec));
    ctx.fillStyle = '#4A4A4A';
    ctx.font = `400 ${Math.round(18 * s)}px ${stampFont}`;
    if (leftParts.length > 0) {
      ctx.textAlign = 'left';
      ctx.fillText(leftParts.join('  ·  '), g.innerL, progMetaY);
    }
    let rightMeta = '';
    if (data.book.finished) {
      rightMeta = '已读完';
    } else if (bookTotalSec >= 300 && data.book.pct >= 5 && data.book.pct < 100) {
      const estRemain = Math.round((bookTotalSec * (100 - data.book.pct)) / data.book.pct);
      if (estRemain > 0 && estRemain < 1000 * 3600) {
        rightMeta = '预计剩余 ' + fmtLiveCompactDuration(estRemain);
      }
    }
    if (rightMeta) {
      ctx.textAlign = 'right';
      ctx.fillText(rightMeta, g.innerR, progMetaY);
    }

    // Upper band: borderless cover + right title/author/quote directly on white paper.
    const upperBot = progHeadY - Math.round(upperGap * s);
    const availUpperH = Math.max(Math.round(116 * s), upperBot - topY);
    const covH = Math.min(Math.round(maxCovH * s), availUpperH);
    const covW = Math.round(covH / 1.36);
    const covX = g.innerL;
    const covY = topY + Math.max(0, Math.floor((availUpperH - covH) / 2));
    const covRad = Math.max(4, Math.round(6 * s));
    const coverImg = data.book.hasCover && data.book.coverFile ? ensureReceiptLiveCover(data.book.coverFile) : null;
    if (coverImg && coverImg.width > 0) {
      ctx.save();
      fillLiveRoundedRect(ctx, covX, covY, covW, covH, covRad, null, null, 0);
      ctx.clip();
      ctx.filter = 'grayscale(1) contrast(1.06)';
      ctx.drawImage(coverImg, covX, covY, covW, covH);
      ctx.restore();
      fillLiveRoundedRect(ctx, covX, covY, covW, covH, covRad, null, '#C8C8C8', Math.max(1, 1.5 * s));
    } else {
      const cs = Math.min(s, covW / 240);
      fillLiveRoundedRect(ctx, covX, covY, covW, covH, covRad, '#F2F2F2', '#C8C8C8', Math.max(1, 1.5 * s));
      ctx.fillStyle = '#CFCFCF';
      ctx.fillRect(covX + Math.round(20 * cs), covY + Math.round(16 * cs), Math.max(1, Math.round(1.5 * cs)), covH - Math.round(32 * cs));
      ctx.fillStyle = '#181818';
      ctx.font = `700 ${Math.round(28 * cs)}px ${bodySerif}`;
      ctx.textAlign = 'left';
      const covLines = wrapLiveText(ctx, data.book.name || '暂无书名', covW - Math.round(52 * cs), 5);
      covLines.forEach((ln, idx) => {
        ctx.fillText(ln, covX + Math.round(32 * cs), covY + Math.round(64 * cs) + idx * Math.round(38 * cs));
      });
      if (data.book.author) {
        ctx.fillStyle = '#666666';
        ctx.font = `400 ${Math.round(18 * cs)}px ${bodySerif}`;
        ctx.fillText(truncateLiveLine(ctx, data.book.author, covW - Math.round(52 * cs)), covX + Math.round(32 * cs), covY + covH - Math.round(28 * cs));
      }
    }

    const rightX = covX + covW + Math.round(30 * s);
    const rightW = g.innerR - rightX;
    const eyeSize = Math.round(20 * s);

    const displayTitle = String(data.book.name || '').trim() || '暂无在读书籍';
    const cands = showTodayWeek ? [34, 30, 26] : [36, 32, 28];
    let titleSize = Math.round(cands[0] * s);
    let titleLines = [];
    const rawLen = Array.from(displayTitle).length;
    for (const cand of cands) {
      titleSize = Math.round(cand * s);
      ctx.font = `700 ${titleSize}px ${bodySerif}`;
      const lines = wrapLiveText(ctx, displayTitle, rightW, 2);
      titleLines = lines;
      const lastLen = lines.length > 0 ? Array.from(lines[lines.length - 1]).length : 0;
      const clipped = lines.length >= 2 && lines[1].endsWith('…');
      if (lines.length <= 2 && (rawLen <= 14 || !clipped) && (lines.length === 1 || lastLen > 2)) {
        break;
      }
    }
    const titleLH = Math.round(titleSize * 1.24);
    const authorPx = Math.round(20 * s);
    ctx.font = `400 ${authorPx}px ${stampFont}`;
    const authorLine = data.book.author ? truncateLiveLine(ctx, data.book.author, rightW) : '';

    const noteQuote = String(data.noteQuote || '').trim();
    let headH = eyeSize + Math.round(14 * s) + titleLines.length * titleLH;
    if (authorLine) headH += Math.round(32 * s);
    let quoteLines = [];
    const quotePx = Math.round(20 * s);
    const quoteLH = Math.round(28 * s);
    if (noteQuote && covH - headH >= Math.round(48 * s)) {
      const maxLines = covH - headH < Math.round(80 * s) ? 1 : 2;
      ctx.font = `400 ${quotePx}px ${bodySerif}`;
      quoteLines = wrapLiveText(ctx, `“${noteQuote}”`, rightW, maxLines);
    }

    let totalBlockH = headH;
    if (quoteLines.length > 0) totalBlockH += Math.round(24 * s) + quoteLines.length * quoteLH;
    const rightStartTop = covY + Math.max(0, Math.round((covH - totalBlockH) * 0.42));
    let textY = rightStartTop + eyeSize;
    ctx.textAlign = 'left';
    ctx.fillStyle = '#333333';
    ctx.font = `700 ${eyeSize}px ${bodySerif}`;
    ctx.fillText('当前在读', rightX, textY);
    textY += Math.round(14 * s) + titleSize;
    ctx.fillStyle = '#0D0D0D';
    ctx.font = `700 ${titleSize}px ${bodySerif}`;
    titleLines.forEach((ln, idx) => {
      ctx.fillText(ln, rightX, textY + idx * titleLH);
    });
    textY += (titleLines.length - 1) * titleLH;
    if (authorLine) {
      textY += Math.round(32 * s);
      ctx.fillStyle = '#555555';
      ctx.font = `400 ${authorPx}px ${stampFont}`;
      ctx.fillText(authorLine, rightX, textY);
    }
    if (quoteLines.length > 0) {
      textY += Math.round(16 * s);
      ctx.fillStyle = '#222222';
      ctx.fillRect(rightX, textY, Math.round(30 * s), Math.max(2, Math.round(2.5 * s)));
      textY += Math.round(26 * s);
      ctx.fillStyle = '#222222';
      ctx.font = `400 ${quotePx}px ${bodySerif}`;
      quoteLines.forEach((ln, idx) => {
        ctx.fillText(ln, rightX, textY + idx * quoteLH);
      });
    }

    curY = botY + Math.round(12 * s);
  } else if (cfg.pulseShowCurrent && curY + Math.round(curCheckH * s) < midBot) {
    drawLiveDashedHLine(ctx, g.innerL, curY, g.innerR, '#CCCCCC', 1, Math.max(4, Math.round(6 * s)), Math.max(4, Math.round(6 * s)));
    curY += Math.round(curPreGap * s);
    const cardH = Math.round(curCardH * s);
    fillLiveRoundedRect(ctx, g.innerL, curY, g.innerW, cardH, Math.round(10 * s), '#F5F5F5', '#CFCFCF', Math.max(1, 1.2 * s));

    let metaLine = '当前在读';
    if (data.book.author) metaLine += '  ·  ' + data.book.author;
    if (data.book.pageMode && data.book.chapterTotal > 0 && data.book.chapterIndex > 0) {
      metaLine += `  ·  ${data.book.chapterIndex}/${data.book.chapterTotal} 页`;
    } else if (data.book.chapterTotal > 0 && data.book.chapterIndex > 0) {
      metaLine += `  ·  第 ${data.book.chapterIndex}/${data.book.chapterTotal} 章`;
    }
    ctx.textAlign = 'left';
    ctx.fillStyle = '#4A4A4A';
    ctx.font = `400 ${Math.round(curMetaPx * s)}px ${bodySerif}`;
    ctx.fillText(truncateLiveLine(ctx, metaLine, g.innerW - 140 * s), g.innerL + Math.round(20 * s), curY + Math.round(curMetaOff * s));

    ctx.fillStyle = '#0D0D0D';
    ctx.font = `700 ${Math.round(curTitlePx * s)}px ${bodySerif}`;
    ctx.fillText(truncateLiveLine(ctx, data.book.name, g.innerW - 140 * s), g.innerL + Math.round(20 * s), curY + Math.round(curTitleOff * s));
    ctx.textAlign = 'right';
    ctx.font = `700 ${Math.round(curPctPx * s)}px ${stampFont}`;
    ctx.fillText(`${data.book.pct}%`, g.innerR - Math.round(20 * s), curY + Math.round(curPctOff * s));

    const barW = g.innerW - Math.round(40 * s);
    const barY = curY + Math.round(curBarOff * s);
    const barH = Math.max(4, Math.round(curBarH * s));
    ctx.fillStyle = '#D5D5D5';
    ctx.fillRect(g.innerL + Math.round(20 * s), barY, barW, barH);
    if (data.book.pct > 0) {
      ctx.fillStyle = '#141414';
      ctx.fillRect(g.innerL + Math.round(20 * s), barY, Math.round(barW * data.book.pct / 100), barH);
    }
    curY += Math.round(curAfterH * s);
  }

  if (cfg.pulseShowTop && curY + Math.round(126 * s) < midBot) {
    drawLiveDashedHLine(ctx, g.innerL, curY, g.innerR, '#CCCCCC', 1, Math.max(4, Math.round(6 * s)), Math.max(4, Math.round(6 * s)));
    curY += Math.round(((showTodayWeek && cfg.pulseShowCurrent) ? 24 : (showTodayWeek ? 28 : 32)) * s);
    const isTotal = cfg.pulseTopMode === 'total';
    const topHeading = isTotal ? '累计书目排行' : '年度书目排行';
    ctx.textAlign = 'left';
    ctx.fillStyle = '#0D0D0D';
    ctx.font = `700 ${Math.round(23 * s)}px ${bodySerif}`;
    ctx.fillText(topHeading, g.innerL, curY);
    const zw = ctx.measureText(topHeading).width;
    ctx.fillStyle = '#555555';
    ctx.font = `400 ${Math.round(19 * s)}px ${stampFont}`;
    ctx.fillText('TOP 3 BOOKS', g.innerL + Math.round(zw) + Math.round(12 * s), curY);
    curY += Math.round(((showTodayWeek && cfg.pulseShowCurrent) ? 14 : (showTodayWeek ? 20 : 22)) * s);

    let topList = [];
    if (data.stats && Array.isArray(data.stats.books)) {
      topList = data.stats.books
        .map(b => ({ name: String(b.name || ''), sec: Number(isTotal ? b.totalSec : b.yearSec) || 0 }))
        .filter(b => b.sec > 0)
        .sort((a, b) => b.sec - a.sec)
        .slice(0, 3);
    }
    if (!data.stats && topList.length === 0) {
      topList = [
        { name: data.book.name, sec: data.bookTotalSec },
        { name: '百年孤独', sec: 18400 },
        { name: '卡拉马佐夫兄弟', sec: 12600 }
      ];
    }
    if (topList.length === 0) {
      ctx.textAlign = 'left';
      ctx.fillStyle = '#666666';
      ctx.font = `400 ${Math.round(19 * s)}px ${bodySerif}`;
      ctx.fillText(isTotal ? '暂无阅读书目记录' : '暂无年度阅读书目记录', g.innerL, curY + Math.round(24 * s));
    } else {
    const maxTopSec = Math.max(1, topList[0].sec);
    const spacePerItem = Math.min(Math.round(54 * s), Math.max(Math.round(38 * s), Math.floor((midBot - curY) / topList.length)));
    const barOff = spacePerItem < Math.round(44 * s) ? 29 : 32;
    const barShades = ['#111111', '#555555', '#888888'];
    topList.forEach((bk, idx) => {
      const y0 = curY + idx * spacePerItem;
      ctx.textAlign = 'left';
      ctx.fillStyle = '#0D0D0D';
      ctx.font = `700 ${Math.round(20 * s)}px ${stampFont}`;
      ctx.fillText(`${idx + 1}.`, g.innerL, y0 + Math.round(22 * s));
      ctx.font = `700 ${Math.round(22 * s)}px ${bodySerif}`;
      ctx.fillText(truncateLiveLine(ctx, bk.name, g.innerW - 210 * s), g.innerL + Math.round(34 * s), y0 + Math.round(22 * s));
      ctx.textAlign = 'right';
      ctx.fillStyle = '#333333';
      ctx.font = `400 ${Math.round(20 * s)}px ${stampFont}`;
      ctx.fillText(fmtLiveCompactDuration(bk.sec), g.innerR, y0 + Math.round(22 * s));

      const barLeft = g.innerL + Math.round(34 * s);
      const barMaxW = g.innerW - Math.round(34 * s);
      const barY = y0 + Math.round(barOff * s);
      const barH = Math.max(4, Math.round(5 * s));
      ctx.fillStyle = '#EAEAEA';
      ctx.fillRect(barLeft, barY, barMaxW, barH);
      const fillW = Math.max(4, Math.round(barMaxW * (bk.sec / maxTopSec)));
      ctx.fillStyle = barShades[idx % barShades.length];
      ctx.fillRect(barLeft, barY, fillW, barH);
    });
    }
  }

  if (showTodayWeek) {
    drawLiveDashedHLine(ctx, g.innerL, sumDashY, g.innerR, '#CCCCCC', 1, Math.max(4, Math.round(6 * s)), Math.max(4, Math.round(6 * s)));
    const sumHeadY = sumDashY + Math.round(36 * s);
    ctx.textAlign = 'left';
    ctx.fillStyle = '#0D0D0D';
    ctx.font = `700 ${Math.round(24 * s)}px ${bodySerif}`;
    ctx.fillText('今日摘要', g.innerL, sumHeadY);
    const sumZhW = ctx.measureText('今日摘要').width;
    ctx.fillStyle = '#333333';
    ctx.font = `400 ${Math.round(21 * s)}px ${stampFont}`;
    ctx.fillText('SUMMARY', g.innerL + Math.round(sumZhW) + Math.round(12 * s), sumHeadY);
    const sumRuleY = sumHeadY + Math.round(16 * s);
    ctx.fillStyle = '#CCCCCC';
    ctx.fillRect(g.innerL, sumRuleY, g.innerW, Math.max(1, Math.round(1.5 * s)));

    const midX = Math.round(g.cardX + g.cardW / 2);
    const leftMaxW = midX - g.innerL - Math.round(22 * s);
    const rightColX = midX + Math.round(26 * s);
    const rightMaxW = g.innerR - rightColX;
    const sumColTop = sumRuleY + Math.round(18 * s);
    ctx.fillStyle = '#B8B8B8';
    ctx.fillRect(midX, sumColTop, Math.max(1, Math.round(1.2 * s)), Math.round(80 * s));
    ctx.textAlign = 'left';
    ctx.fillStyle = '#4A4A4A';
    ctx.font = `400 ${Math.round(20 * s)}px ${bodySerif}`;
    ctx.fillText('今日阅读时长', g.innerL, sumColTop + Math.round(20 * s));
    ctx.fillText('本周阅读时长', rightColX, sumColTop + Math.round(20 * s));
    drawLiveDurationValue(ctx, todaySec, g.innerL, sumColTop + Math.round(74 * s), leftMaxW, s, stampFont, bodySerif, Math.round(44 * s), Math.round(26 * s));
    drawLiveDurationValue(ctx, weekSec, rightColX, sumColTop + Math.round(74 * s), rightMaxW, s, stampFont, bodySerif, Math.round(44 * s), Math.round(26 * s));
  }

  drawLiveDashedHLine(ctx, g.innerL, barcodeY - botDashOff, g.innerR, '#CCCCCC', 1, Math.max(4, Math.round(6 * s)), Math.max(4, Math.round(6 * s)));
  drawLiveBarcode(ctx, g.innerL, barcodeY, g.innerW, barcodeH, `pulse|${data.todayStr}|${cfg.pulseRange}`);
  ctx.textAlign = 'center';
  ctx.fillStyle = '#333333';
  ctx.font = `400 ${Math.round(19 * s)}px ${stampFont}`;
  ctx.fillText(`READING PULSE  ·  LEGADO PLUS  ·  ${data.todayStr}`, g.cardX + g.cardW / 2, footTextY);
}

function renderReceiptLivePreviewDataUrl(cfg) {
  if (typeof document === 'undefined' || !document.createElement) return '';
  if (!_receiptLiveCanvas) _receiptLiveCanvas = document.createElement('canvas');
  const W = 536;
  const H = 724;
  _receiptLiveCanvas.width = W;
  _receiptLiveCanvas.height = H;
  const ctx = _receiptLiveCanvas.getContext('2d');
  if (!ctx) return '';

  const c = cfg || {};
  const data = collectReceiptLivePreviewData();
  ctx.clearRect(0, 0, W, H);
  switch (c.style) {
    case 'period_receipt':
      drawLivePeriodBill(ctx, W, H, c, data);
      break;
    case 'reading_calendar':
      drawLiveReadingCalendar(ctx, W, H, c, data);
      break;
    case 'reading_pulse':
      drawLiveReadingPulse(ctx, W, H, c, data);
      break;
    default:
      drawLiveCurrentBook(ctx, W, H, c, data);
      break;
  }
  try {
    return _receiptLiveCanvas.toDataURL('image/png');
  } catch {
    return '';
  }
}
