/* Kindle-side Automatic Reading Receipt Wallpaper Switch & Template Generator */
const RECEIPT_TEMPLATE_VERSION = 2;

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
  const img = RECEIPT_AUTO_STATE.logoImg;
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
  tctx.fillText('KINDLE LEGADO', innerL + drawnLogoW + Math.round(14 * s), logoY + Math.round(31 * s));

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
        const r = await fetch('/api/wallpapers/receipt-auto', { method: 'POST', body: fd });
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
      const r = await fetch('/api/wallpapers/receipt-auto', {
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
  const r = await fetch('/api/wallpapers/receipt-auto', {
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
