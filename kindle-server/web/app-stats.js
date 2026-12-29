/* Status Metric Cards & Battery Trend */
function openStorageFiles() {
  if (!S.online) return;
  openMgmtTab('files');
}

function openBatteryTrendModal() {
  if (S.online) batteryDetails.open();
}

const batteryDetails = (() => {
  const panel = document.getElementById('batteryTrendModal');
  const $ = (sel) => panel.querySelector(sel);
  const plot = $('#batPlot'),
    svg = $('#batGraph');
  const ranges = ['since_charge', '24h', '7d'];
  let history = null,
    live = null,
    points = [],
    current = -1,
    pressed = false;
  const gapSeconds = 9000;
  const bolt =
    '<svg viewBox="0 0 16 20" aria-hidden="true"><path fill="currentColor" d="M9.7.8 1 11h5.6l-1 8.2L15 7.7H9.1Z"/></svg>';
  const check = '<svg class="ic" viewBox="0 0 24 24"><path d="m4 12 5 5L20 6"/></svg>';
  function metric(label, num, unit = '', cl = '') {
    return (
      '<div class="measure"><span>' +
      label +
      '</span><b class="' +
      cl +
      '">' +
      num +
      (unit ? '<small>' + unit + '</small>' : '') +
      '</b></div>'
    );
  }
  function fact(icon, label, value) {
    return (
      '<div class="fact"><span class="metriclabel"><svg class="ic" viewBox="0 0 24 24">' +
      icon +
      '</svg>' +
      label +
      '</span><b>' +
      value +
      '</b></div>'
    );
  }

  const isCharging = (d) => String(d.batteryStatus).toLowerCase() === 'charging';
  const isFull = (d) => String(d.batteryStatus).toLowerCase() === 'full';
  const validLevel = (n) => Number.isFinite(n) && n >= 0 && n <= 100;
  const watts = (d) =>
    isCharging(d) && Number.isFinite(d.batteryCurrentMa) && d.batteryVoltageMv > 0
      ? ((d.batteryCurrentMa * d.batteryVoltageMv) / 1e6).toFixed(2)
      : null;
  const pad = (v) => String(v).padStart(2, '0');
  function stamp(t, format) {
    const date = new Date(t * 1000);
    const day = date.getMonth() + 1 + '/' + date.getDate();
    const time = pad(date.getHours()) + ':' + pad(date.getMinutes());
    return format === 'day'
      ? day
      : format === 'time'
        ? time
        : format === 'short'
          ? date.getDate() + '日' + pad(date.getHours()) + '时'
          : day + ' ' + time;
  }
  function duration(sec) {
    if (!(sec >= 0)) return '—';
    if (sec < 60) return '不足 1 分钟';
    const d = Math.floor(sec / 86400),
      h = Math.floor(sec / 3600) % 24,
      m = Math.floor(sec / 60) % 60;
    const unit = (n, label) => (n ? n + '<small>' + label + '</small>' : '');
    return d ? unit(d, '天') + unit(h, '小时') : unit(h, '小时') + unit(m, '分钟');
  }
  function renderSummary(d) {
    const w = watts(d);
    document.getElementById('batPower').innerHTML = w !== null ? bolt + w + ' W' : '';
    document.getElementById('mBatState').textContent = isFull(d) ? '已充满' : isCharging(d) ? '充电中' : '';
  }
  const historyTime = d => d.windowEnd + Math.floor((performance.now() - d.receivedAt) / 1000);

  // While the dialog is open, reuse status updates. Never poll history, or
  // persist the browser's observations as Kindle samples.
  function advanceSession(status) {
    const d = history;
    if (!d || !validLevel(status.batteryLevel)) return;
    const now = historyTime(d);
    const connected = isCharging(status) || isFull(status);
    if (connected !== d.currentCharging) {
      if (connected) {
        d.chargeStartAt = now;
        d.chargeStartLevel = status.batteryLevel;
        d.chargeFullAt = 0;
      } else {
        d.hasChargeRecord = true;
        d.lastChargeAt = now;
        d.lastChargeLevel = status.batteryLevel;
      }
      d.currentCharging = connected;
    }
    if (isFull(status) && !d.chargeFullAt && !isFull(live)) d.chargeFullAt = now;
  }
  function update(d, fromHistory = false) {
    renderSummary(d);
    if (!_openModals.has('batteryTrendModal')) return;
    if (!fromHistory) advanceSession(d);
    live = d;
    const active = isCharging(d),
      full = isFull(d),
      w = watts(d);
    $('.hero').dataset.mode = active || full ? 'charge' : 'use';
    $('#batLevel').innerHTML = validLevel(d.batteryLevel) ? d.batteryLevel + '<small>%</small>' : '—';
    $('.pill').innerHTML = active
      ? bolt + '充电中'
      : full
        ? check + '已充满'
        : String(d.batteryStatus).toLowerCase() === 'discharging'
          ? '使用电池'
          : '未充电';
    $('.therm').hidden = !(Number.isFinite(d.batteryTempC) && (d.batteryTempValid || d.batteryTempC !== 0));
    $('#batTemp').textContent = d.batteryTempC + ' °C';
    const ma = d.batteryCurrentMa,
      mv = d.batteryVoltageMv;
    $('#batReadings').hidden = !active;
    $('#batReadings').innerHTML = active
      ? [
          w !== null ? metric('功率', w, 'W', 'powerVal') : '',
          Number.isFinite(ma)
            ? metric('电流', Math.round(ma), 'mA')
            : metric('电流', '暂无读数', '', 'unavailable'),
          mv > 0 ? metric('电压', (mv / 1000).toFixed(2), 'V') : metric('电压', '暂无读数', '', 'unavailable'),
        ].join('')
      : '';
    stats();
  }
  function stats() {
    const d = history;
    const connected = isCharging(live) || isFull(live);
    $('.footer').hidden = !d || connected !== d.currentCharging;
    if ($('.footer').hidden) return;
    const now = historyTime(d),
      level = live.batteryLevel;
    const footer = $('#batStats'),
      context = $('#batContext');
    footer.className = connected ? 'chargeStats' : 'useStats';
    $('h3').textContent = connected ? '本次充电' : '续航统计';
    $('#batExplain').textContent = '';
    if (connected) {
      const start = d.chargeStartAt,
        initial = d.chargeStartLevel,
        full = isFull(live);
      const end = full ? d.chargeFullAt : now;
      const known = start > 0 && validLevel(initial);
      context.textContent = known ? stamp(start, 'time') + ' 开始' : '起始时间未知';
      footer.innerHTML =
        metric('起始电量', known ? initial + '<small>%</small>' : '—') +
        metric(
          '充入电量',
          known && validLevel(level) && level >= initial ? '+' + (level - initial) + '<small>%</small>' : '—',
        ) +
        metric('充电时长', known && end >= start ? duration(end - start) : '—');
      if (!full && watts(live) === null) $('#batExplain').textContent = '读数不完整，暂时无法计算功率。';
      else if (known) $('#batExplain').textContent = '起始电量与时长按采样记录估算';
      return;
    }
    // The summary always describes the discharge cycle, even when the chart range changes.
    const has = d.hasChargeRecord && d.lastChargeAt > 0 && validLevel(d.lastChargeLevel);
    const elapsed = has ? now - d.lastChargeAt : -1;
    const drop = has && validLevel(level) && level <= d.lastChargeLevel ? d.lastChargeLevel - level : null;
    const daily = elapsed >= 14400 && drop >= 2 ? (drop * 86400) / elapsed : 0;
    const days = daily > 0 ? level / daily : 0;
    context.textContent = has ? '自上次充至 ' + d.lastChargeLevel + '%' : '暂无充电记录';
    footer.innerHTML =
      fact('<circle cx="12" cy="12" r="9"/><path d="M12 6v6l4 2"/>', '已使用', duration(elapsed)) +
      fact(
        '<path d="M3 5l7 7 4-4 7 9M14 17h7v-7"/>',
        '累计耗电',
        drop === null ? '—' : drop + '<small>%</small>',
      ) +
      fact(
        '<path d="M4 20V9m8 11V4m8 16v-7"/>',
        '日均耗电',
        daily ? daily.toFixed(1) + '<small>%</small>' : '—',
      ) +
      fact(
        '<rect x="2" y="6" width="17" height="12" rx="3"/><path d="M22 10v4M6 10v4m4-4v4"/>',
        '预计可用',
        days > 0 ? '约 ' + (days >= 1 ? days.toFixed(1) + '<small>天</small>' : duration(days * 86400)) : '—',
      );
    if (!daily && has) $('#batExplain').textContent = '记录不足，暂不估算续航';
  }
  function message(text) {
    $('#batMessage').hidden = !text;
    $('#batMessage').textContent = text;
    $('.legend').hidden = plot.hidden = !!text;
  }
  const card = document.getElementById('metricBatCard');
  const buttons = Array.from(panel.querySelectorAll('#batRange button'));
  const charts = new Map();
  let pending = null;
  let selected = -1;
  let motion = null;

  function cancelRequest() {
    if (!pending) return;
    const { controller } = pending;
    finishRequest();
    controller.abort();
  }

  function finishRequest() {
    clearTimeout(pending.delay);
    clearTimeout(pending.timeout);
    pending.target.removeAttribute('aria-busy');
    pending = null;
  }

  // Keep the current frame intact until both the next range and its points are ready.
  function present(i, chart, opening) {
    const changed = i !== selected;
    selected = i;
    $('#batRange').style.setProperty('--range-index', i);
    buttons.forEach((el, k) => el.setAttribute('aria-pressed', k === i));
    motion?.cancel();
    draw(chart);
    if (!opening && changed && !navReducedMotion.matches && !document.hidden) {
      motion = $('#batChart').animate?.([
        { transform: 'scale(.985)', opacity: 0.78 },
        { transform: 'scale(1)', opacity: 1 }
      ], { duration: 180, easing: 'cubic-bezier(.22,1,.36,1)' });
    }
  }

  async function load(i, opening = false) {
    if (pending?.index === i) return;
    cancelRequest();
    // Only reuse plot data within this dialog. Live readings never roll back on a cache hit.
    const chart = charts.get(i);
    if (chart && performance.now() - chart.receivedAt < 30000 && chart.samples.length >= 2 &&
        chart.currentLevel === live?.batteryLevel && chart.currentStatus === live?.batteryStatus) {
      if (i !== selected) present(i, chart, false);
      return;
    }
    const target = opening ? card : buttons[i];
    const controller = new AbortController();
    const timeout = setTimeout(() => controller.abort(), 8000);
    const delay = setTimeout(() => target.setAttribute('aria-busy', 'true'), 150);
    const request = { index: i, target, controller, timeout, delay };
    pending = request;
    try {
      const r = await fetch('/api/battery/history?range=' + ranges[i], {
        cache: 'no-store', signal: controller.signal
      });
      if (pending !== request) return;
      if (r.status === 401) {
        showAuthGate();
        return;
      }
      if (!r.ok) throw new Error();
      const d = await r.json();
      if (pending !== request || !S.online) return;
      if (!d.ok) throw new Error();
      if (opening && (S.tab !== 3 || !card.closest('details').open || _openModals.size || document.hidden)) return;
      d.samples = (d.samples || []).filter(p => validLevel(p.pct) && Number.isFinite(p.t) && p.t >= d.windowStart && p.t <= d.windowEnd);
      d.receivedAt = performance.now();
      history = d;
      charts.set(i, d);
      // openModal schedules the entrance for the next frame. Measure and draw
      // synchronously before that frame, including after a rapid close/reopen.
      if (opening) {
        openModal('batteryTrendModal');
        $('.settings-modal-body').scrollTop = 0;
      }
      update({
        batteryLevel: d.currentLevel,
        batteryStatus: d.currentStatus,
        batteryTempC: d.currentTempC,
        batteryTempValid: d.currentTempValid,
        batteryCurrentMa: d.currentMa,
        batteryVoltageMv: d.currentVoltageMv,
      }, true);
      present(i, d, opening);
    } catch (e) {
      if (pending === request) toast('电量记录加载失败，请重试', 'warn');
    } finally {
      if (pending === request) finishRequest();
    }
  }
  function open() {
    if (pending || _openModals.has('batteryTrendModal')) return;
    load(isCharging(S.status) || isFull(S.status) ? 1 : 0, true);
  }
  function close() {
    cancelRequest();
    charts.clear();
    selected = -1;
    history = null;
    live = null;
    points = [];
    pressed = false;
  }
  buttons.forEach((el, i) => (el.onclick = () => load(i)));
  // A tap elsewhere while the initial request is pending must not open a late dialog.
  document.addEventListener('pointerdown', e => {
    if (pending?.target === card && !card.contains(e.target)) cancelRequest();
  }, true);
  document.addEventListener('keydown', e => {
    if (e.key !== 'Escape') return;
    if (pending?.target === card) cancelRequest();
    else if (Array.from(_openModals).pop() === panel.id) {
      e.stopPropagation();
      closeModal(panel.id);
    }
  }, true);
  window.addEventListener('resize', () => {
    const chart = charts.get(selected);
    if (chart) draw(chart);
  });
  function draw(chart) {
    const { samples: data, windowStart: start, windowEnd: end } = chart;
    points = [];
    if (!Array.isArray(data) || data.length < 2 || !(end > start)) {
      message('电量记录不足，稍后再来看看');
      return;
    }
    message('');
    current = -1;
    $('#batBubble').hidden = true;
    const span = end - start;
    const runs = [];
    for (let i = 1; i < data.length; i++) {
      const a = data[i - 1],
        b = data[i];
      if (b.t - a.t > gapSeconds || (!a.reading && !b.reading)) continue;
      const prev = runs[runs.length - 1];
      if (prev && prev[1] === a.t) prev[1] = b.t;
      else runs.push([a.t, b.t]);
    }
    const W = plot.clientWidth;
    if (!W) return;
    const H = window.innerHeight < 660 ? 154 : 184,
      L = 35,
      R = W - 8,
      T = 13,
      B = H - 43;
    const low = Math.min(...data.map((p) => p.pct)),
      high = Math.max(...data.map((p) => p.pct));
    const step = [2, 3, 4, 5, 10, 15, 20, 25].find((s) => s * 4 >= high - low + 2) || 25;
    const top = Math.max(
        4 * step,
        Math.min(
          100,
          Math.max(high, Math.min(low + 4 * step, Math.round(((high + low) / 2 + 2 * step) / step) * step)),
        ),
      ),
      bottom = top - 4 * step;
    const X = (t) => L + ((R - L) * (t - start)) / span,
      Y = (v) => T + ((top - v) * (B - T)) / (top - bottom);
    points = data.map((p) => ({
      t: p.t,
      v: p.pct,
      charge: !!p.charging,
      read: !!p.reading,
      full: p.full,
      x: X(p.t),
      y: Y(p.pct),
    }));
    svg.setAttribute('viewBox', '0 0 ' + W + ' ' + H);
    svg.setAttribute('height', H);
    const gradient = color => `<linearGradient id="bat${color}" x1="0" y1="0" x2="0" y2="1">
      <stop stop-color="var(--${color})" stop-opacity=".20"/>
      <stop offset="1" stop-color="var(--${color})" stop-opacity=".015"/>
    </linearGradient>`;
    let out = `<defs>${gradient('line')}${gradient('electric')}</defs>`;
    const line = (x, y, x2, y2, color, width, extra = '') =>
      `<line x1="${x}" y1="${y}" x2="${x2}" y2="${y2}" stroke="${color}" stroke-width="${width}" ${extra}/>`;
    const label = (x, y, value, anchor) =>
      `<text x="${x}" y="${y}" fill="var(--muted)" font-size="10.5" text-anchor="${anchor}">${value}</text>`;
    for (let i = 0; i <= 4; i++) {
      const v = top - i * step,
        y = Y(v);
      out +=
        line(L, y, R, y, 'var(--bgline)', 1, i === 4 ? '' : 'stroke-dasharray="3 3"') +
        label(L - 7, y + 3.5, v + '%', 'end');
    }
    const count = span < 240 ? 2 : W < 295 || (span > 86400 && span < 345600) ? 4 : 5;
    for (let i = 0; i < count; i++) {
      const t = start + (span * i) / (count - 1);
      const fmt = span >= 86400 * Math.max(2, count - 1) ? 'day' : span > 86400 ? 'short' : 'time';
      const txt = i === count - 1 ? '现在' : stamp(t, fmt);
      out += label(X(t), H - 4, txt, i === 0 ? 'start' : i === count - 1 ? 'end' : 'middle');
    }
    let segs = [],
      hasGap = false,
      hasCharge = false;
    for (let i = 1; i < points.length; i++) {
      const p = points[i - 1],
        q = points[i],
        gap = q.t - p.t > gapSeconds,
        c = gap ? 'gap' : q.charge && (p.charge || q.v > p.v) ? 'electric' : 'line';
      hasGap = hasGap || gap;
      hasCharge = hasCharge || c === 'electric';
      if (gap || !segs.length || segs[segs.length - 1].c !== c) segs.push({ c, pts: [p] });
      segs[segs.length - 1].pts.push(q);
    }
    for (const { c, pts } of segs) {
      const a = pts[0],
        b = pts[pts.length - 1];
      if (c === 'gap') {
        out += line(a.x, a.y, b.x, b.y, 'var(--muted)', 1.5, 'stroke-dasharray="3 4"');
        continue;
      }
      const clean = pts.filter(
        (p, i) => !i || i === pts.length - 1 || pts[i - 1].v !== p.v || pts[i + 1].v !== p.v,
      );
      const d = 'M' + clean.map((p) => p.x.toFixed(2) + ' ' + p.y.toFixed(2)).join(' L');
      out += `<path d="${d} L${b.x} ${B} H${a.x}Z" fill="url(#bat${c})"/>
        <path d="${d}" stroke="var(--${c})" fill="none" stroke-linejoin="round" stroke-linecap="round" stroke-width="2.25"/>`;
    }
    out += line(L, B + 11, R, B + 11, 'var(--bgline)', 3, 'stroke-linecap="round"');
    for (const [a, b] of runs)
      out += line(X(a), B + 11, X(b), B + 11, 'var(--gold)', 4, 'stroke-linecap="round"');
    const last = points[points.length - 1],
      endColor = last.charge ? 'var(--electric)' : 'var(--line)';
    svg.innerHTML = out + `
      <circle cx="${last.x}" cy="${last.y}" r="7" opacity=".16" fill="${endColor}"/>
      <circle cx="${last.x}" cy="${last.y}" r="4.5" stroke="var(--card)" stroke-width="1.6" fill="${endColor}"/>
      <g id="batMarker" visibility="hidden">
        <line y1="${T}" y2="${B + 14}" stroke="var(--text2)" stroke-dasharray="3 3" opacity=".65"/>
        <circle r="5" stroke="var(--card)" stroke-width="2"/>
      </g>`;
    const key = (name, color) =>
      `<span class="key"><i ${color ? 'style="background:var(--' + color + ')"' : 'class="missing"'}></i>${name}</span>`;
    $('.legend').innerHTML =
      key('电量', 'line') +
      (hasCharge ? key('充电', 'electric') : '') +
      (runs.length ? key('阅读', 'gold') : '') +
      (hasGap ? key('无记录') : '');
    plot.setAttribute('aria-valuemin', '0');
    plot.setAttribute('aria-valuemax', points.length - 1);
    reset();
  }

  function reset() {
    if (!points.length) return;
    current = -1;
    $('#batBubble').hidden = true;
    $('#batMarker')?.setAttribute('visibility', 'hidden');
    plot.setAttribute('aria-valuenow', points.length - 1);
    plot.setAttribute(
      'aria-valuetext',
      stamp(points[points.length - 1].t) + ' ' + points[points.length - 1].v + '%',
    );
  }
  function show(i) {
    const p = points[i];
    if (!p) return;
    current = i;
    const mark = $('#batMarker'),
      bubble = $('#batBubble');
    mark.setAttribute('visibility', 'visible');
    mark.setAttribute('transform', 'translate(' + p.x + ' 0)');
    mark.lastElementChild.removeAttribute('visibility');
    mark.lastElementChild.setAttribute('cy', p.y);
    mark.lastElementChild.setAttribute('fill', p.charge ? 'var(--electric)' : 'var(--line)');
    const state = (p.charge ? (p.full ? ' · 已充满' : ' · 充电') : '') + (p.read ? ' · 阅读' : '');
    bubble.innerHTML = stamp(p.t) + '<b>' + p.v + '%' + state + '</b>';
    bubble.hidden = false;
    bubble.style.left =
      Math.max(0, Math.min(plot.clientWidth - bubble.offsetWidth, p.x - bubble.offsetWidth / 2)) + 'px';
    bubble.style.top = (p.y < 48 ? p.y + 12 : p.y - 42) + 'px';
    plot.setAttribute('aria-valuenow', i);
    plot.setAttribute('aria-valuetext', bubble.textContent);
  }
  function pick(e) {
    if (!points.length) return;
    const x = e.clientX - plot.getBoundingClientRect().left;
    let i = points.findIndex((p) => p.x >= x);
    if (i < 0) i = points.length - 1;
    if (i > 0 && points[i].t - points[i - 1].t > gapSeconds && x - points[i - 1].x > 2 && points[i].x - x > 2) {
      const a = points[i - 1],
        b = points[i],
        t = a.t + ((b.t - a.t) * (x - a.x)) / (b.x - a.x);
      const bubble = $('#batBubble'),
        mark = $('#batMarker');
      mark.setAttribute('visibility', 'visible');
      mark.setAttribute('transform', 'translate(' + x + ' 0)');
      mark.lastElementChild.setAttribute('visibility', 'hidden');
      bubble.hidden = false;
      bubble.innerHTML = stamp(t) + '<b>无记录</b>';
      bubble.style.left =
        Math.max(0, Math.min(plot.clientWidth - bubble.offsetWidth, x - bubble.offsetWidth / 2)) + 'px';
      bubble.style.top = '4px';
      current = i;
      plot.setAttribute('aria-valuenow', i);
      plot.setAttribute('aria-valuetext', bubble.textContent);
      return;
    }
    if (i > 0 && x - points[i - 1].x < points[i].x - x) i--;
    show(i);
  }
  plot.onpointerdown = (e) => {
    pressed = true;
    try { plot.setPointerCapture(e.pointerId); } catch {}
    pick(e);
  };
  plot.onpointermove = (e) => {
    if (pressed || e.pointerType === 'mouse') pick(e);
  };
  plot.onpointerup = () => (pressed = false);
  plot.onpointercancel = () => {
    pressed = false;
    reset();
  };
  plot.onpointerleave = (e) => {
    if (!pressed && e.pointerType === 'mouse') reset();
  };
  plot.onkeydown = (e) => {
    if (['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(e.key)) {
      e.preventDefault();
      const last = points.length - 1,
        index = current === -1 ? last : current;
      show(
        e.key === 'End'
          ? last
          : e.key === 'Home'
            ? 0
            : Math.max(0, Math.min(last, index + (e.key === 'ArrowLeft' ? -1 : 1))),
      );
    }
  };
  panel.addEventListener('pointerdown', (e) => {
    if (!plot.contains(e.target)) reset();
  });

  return { open, close, update };
})();
/* Reading Stats (KPIs, Trend Chart, Reading Rank) */
let _statsReqLock = null;
async function loadReadingStats(force) {
  if (!S.authenticated) return false;
  if (_statsReqLock && !force) return _statsReqLock;
  statsFreshUntil = 0;
  const request = fetchTabData('/api/reading-stats').then(async r => {
    if (request !== _statsReqLock) return false;
    if (r.status === 401) { showAuthGate(); return false; }
    const data = r.ok && await r.json();
    if (!data?.ok || request !== _statsReqLock) return false;
    if (JSON.stringify(S.readingStats) !== JSON.stringify(data)) {
      S.readingStats = data;
      renderReadingStatsCard();
      saveUiSnapshotPatch('readingStats', compactReadingStatsForSnap(data));
    }
    statsFreshUntil = Date.now() + TAB_FRESH_MS;
    return true;
  }).catch(() => false).finally(() => {
    if (_statsReqLock === request) _statsReqLock = null;
  });
  _statsReqLock = request;
  return request;
}

function parseYmdLocal(ymd) {
  if (!ymd || ymd.length !== 8) return null;
  return new Date(Number(ymd.slice(0, 4)), Number(ymd.slice(4, 6)) - 1, Number(ymd.slice(6, 8)));
}

function fmtYmdDate(d) {
  const y = d.getFullYear();
  const m = String(d.getMonth() + 1).padStart(2, '0');
  const day = String(d.getDate()).padStart(2, '0');
  return `${y}${m}${day}`;
}

function fmtYmdHuman(ymd) {
  if (!ymd || ymd.length !== 8) return '-';
  const dt = parseYmdLocal(ymd);
  const wds = ['周日', '周一', '周二', '周三', '周四', '周五', '周六'];
  return `${ymd.slice(0, 4)}-${ymd.slice(4, 6)}-${ymd.slice(6, 8)} ${dt ? wds[dt.getDay()] : ''}`;
}

function heatmapLevel(sec) {
  if (!sec || sec <= 0) return 0;
  if (sec < 900) return 1;
  if (sec < 2700) return 2;
  if (sec < 5400) return 3;
  return 4;
}

function renderReadingStatsCard() {
  const card = document.getElementById('readingStatsCard');
  const d = S.readingStats;
  if (!card || !d) return;
  renderRecentDuration(S.status?.recentBook);
  card.style.display = 'flex';

  const badges = [];
  if (d.currentStreak > 0) badges.push(`<span class="chip ok sm">连续 ${d.currentStreak} 天</span>`);
  document.getElementById('statsBadges').innerHTML = badges.join('');

  const setKpi = (id, html, zero) => {
    const el = document.getElementById(id);
    if (!el) return;
    el.innerHTML = html;
    el.classList.toggle('is-zero', !!zero);
  };
  if (d.hasData) {
    setKpi('mReadToday', fmtKpiReadingTimeHtml(d.todaySec), !(d.todaySec > 0));
    setKpi('mReadTotal', fmtKpiReadingTimeHtml(d.totalSec), !(d.totalSec > 0));
  }
  setKpi('stWeek', fmtKpiReadingTimeHtml(d.weekSec), !(d.weekSec > 0));
  setKpi('stAvg', fmtKpiReadingTimeHtml(d.avgDailySec), !(d.avgDailySec > 0));
  setKpi('stStreak', `${d.longestStreak || 0}<span class="kpi-u">天</span>`, !(d.longestStreak > 0));

  const noticeEl = document.getElementById('statsNotice');
  const richBody = document.getElementById('statsRichBody');
  if (richBody) richBody.classList.remove('is-placeholder');

  if (!d.hasData || d.format === 'none') {
    noticeEl.style.display = 'flex';
    noticeEl.textContent = '暂无阅读记录';
    richBody.style.display = 'none';
    return;
  }
  if (d.format === 'v1') {
    noticeEl.style.display = 'flex';
    noticeEl.textContent = '当前为旧版统计格式，升级开源阅读 0.3.0 后可查看趋势与排行';
    richBody.style.display = 'none';
    return;
  }

  noticeEl.style.display = 'none';
  richBody.classList.remove('is-placeholder');
  richBody.style.display = 'flex';

  renderStatsBarChart(d);
  renderStatsRank(d);
}

function switchStatsChartMode(mode, idx) {
  S.statsChartMode = mode;
  S.chartPeriodStart = '';
  S.chartSelectedIdx = -1;
  document.getElementById('statsChartInd').style.transform = `translateX(${idx * 100}%)`;
  document.querySelectorAll('#statsChartSeg button').forEach((b, i) => b.classList.toggle('active', i === idx));
  if (S.readingStats) renderStatsBarChart(S.readingStats);
}

// Use the device's calendar day and local calendar arithmetic, including at DST boundaries.
function chartStart(date, mode, offset = 0) {
  const year = date.getFullYear(), month = date.getMonth();
  if (mode === 'year') return new Date(year + offset, 0, 1);
  if (mode === 'month') return new Date(year, month + offset, 1);
  return new Date(year, month, date.getDate() - (date.getDay() + 6) % 7 + offset * 7);
}

function moveChartPeriod(offset) {
  const d = S.readingStats;
  if (!d || S.statsChartMode === 'total') return;
  const start = parseYmdLocal(S.chartPeriodStart || d.today) || new Date();
  S.chartPeriodStart = offset ? fmtYmdDate(chartStart(start, S.statsChartMode, offset)) : '';
  S.chartSelectedIdx = -1;
  renderStatsBarChart(d);
}

function renderChartPeriod(d, mode) {
  const controls = document.getElementById('chartPeriod');
  controls.hidden = mode === 'total';
  if (controls.hidden) return;
  const today = parseYmdLocal(d.today) || new Date();
  const current = fmtYmdDate(chartStart(today, mode));
  const firstDay = (d.daily || []).reduce((first, day) =>
    day.sec > 0 && day.date < first ? day.date : first, fmtYmdDate(today));
  const first = fmtYmdDate(chartStart(parseYmdLocal(firstDay) || today, mode));
  const requested = S.chartPeriodStart || current;
  const key = requested < first ? first : requested > current ? current : requested;
  const start = parseYmdLocal(key);
  const isCurrent = key === current;
  S.chartPeriodStart = isCurrent ? '' : key;
  const unit = { week: '周', month: '月', year: '年' }[mode];
  const prev = document.getElementById('chartPrev');
  const next = document.getElementById('chartNext');
  const reset = document.getElementById('chartCurrent');
  prev.disabled = key === first;
  next.disabled = reset.disabled = isCurrent;
  prev.setAttribute('aria-label', '上一' + unit);
  next.setAttribute('aria-label', '下一' + unit);
  reset.textContent = (isCurrent ? '本' : '回本') + unit;
  let label = start.getFullYear() + ' 年';
  if (mode === 'week') {
    const end = new Date(start);
    end.setDate(start.getDate() + 6);
    const md = date => (date.getMonth() + 1) + '.' + String(date.getDate()).padStart(2, '0');
    const mdPad = date => String(date.getMonth() + 1).padStart(2, '0') + '.' + String(date.getDate()).padStart(2, '0');
    const ymd = date => date.getFullYear() + '.' + mdPad(date);
    if (start.getFullYear() !== end.getFullYear()) {
      label = ymd(start) + ' – ' + ymd(end);
    } else if (start.getFullYear() !== today.getFullYear()) {
      label = ymd(start) + ' – ' + mdPad(end);
    } else {
      label = md(start) + ' – ' + md(end);
    }
  } else if (mode === 'month') label += ' ' + (start.getMonth() + 1) + ' 月';
  document.getElementById('chartPeriodLabel').textContent = label;
  return start;
}

const minReadingSeconds = 60;

// Group the visible period once. Scrubbing then only needs to display an existing bucket.
function fillChartBooks(buckets, books, today) {
  const groups = new Map(buckets.map(b => [b.key, new Map()]));
  const length = buckets[0].key.length;
  for (const book of books) {
    const name = String(book.name || book.id || '').trim();
    const sums = new Map();
    for (const day of book.daily || []) {
      if (!day?.date || day.date > today || !(day.sec > 0)) continue;
      const key = day.date.slice(0, length);
      if (groups.has(key)) sums.set(key, (sums.get(key) || 0) + day.sec);
    }
    for (const [key, sec] of sums) {
      const group = groups.get(key);
      const row = group.get(name) || { name, sec: 0, totalSec: 0 };
      row.sec += sec;
      row.totalSec += book.totalSec || 0;
      group.set(name, row);
    }
  }
  for (const b of buckets) {
    // Apply the threshold after aggregation. Hidden books still account for their time.
    const booksInPeriod = [...groups.get(b.key).values()];
    b.unattributed = b.sec - booksInPeriod.reduce((sum, book) => sum + book.sec, 0);
    b.books = booksInPeriod.filter(book => book.sec >= minReadingSeconds)
      .sort((a, b) => b.sec - a.sec || b.totalSec - a.totalSec);
    if (b.sec < minReadingSeconds) b.sec = 0;
  }
}

function buildChartBuckets(d, mode, start) {
  const today = d.today || fmtYmdDate(new Date());
  const buckets = [];
  if (mode === 'total') {
    const years = (d.years || []).slice(-10);
    if (!years.length) years.push({ year: today.slice(0, 4), sec: d.totalSec || 0 });
    for (const y of years) {
      const key = String(y.year);
      buckets.push({ key, label: key, title: key + '年', sec: y.sec, isCurrent: key === today.slice(0, 4) });
    }
  } else {
    const year = start.getFullYear(), month = start.getMonth();
    const byMonth = mode === 'year';
    const count = byMonth ? 12 : mode === 'week' ? 7 : new Date(year, month + 1, 0).getDate();
    const length = byMonth ? 6 : 8;
    const totals = new Map();
    for (const day of d.daily || []) {
      if (!day.date || day.date > today) continue;
      const key = day.date.slice(0, length);
      totals.set(key, (totals.get(key) || 0) + day.sec);
    }
    for (let i = 0; i < count; i++) {
      const n = i + 1;
      const date = byMonth ? new Date(year, i, 1) : new Date(year, month, start.getDate() + i);
      const key = fmtYmdDate(date).slice(0, length);
      const isCurrent = key === today.slice(0, length);
      let label;
      if (byMonth) label = n + '月';
      else if (mode === 'week') label = '周' + '一二三四五六日'[i];
      else label = n === 1 || n === count || (n % 5 === 0 && count - n >= 3) ? (month + 1) + '/' + n : '';
      const title = byMonth ? year + '年' + label : fmtYmdHuman(key);
      buckets.push({ key, label, title: title + (isCurrent ? (byMonth ? '（本月）' : '（今日）') : ''),
        sec: totals.get(key) || 0, isCurrent });
    }
  }
  fillChartBooks(buckets, d.books?.length ? d.books : d.topBooksTotal || [], today);
  return buckets;
}

function defaultStatsBarIdx(buckets) {
  if (!buckets || !buckets.length) return -1;
  const curIdx = buckets.findIndex(b => b.isCurrent);
  if (curIdx >= 0) return curIdx;
  for (let i = buckets.length - 1; i >= 0; i--) if (buckets[i].sec > 0) return i;
  return buckets.length - 1;
}

let _lastChartBuckets = [];
function renderStatsBarChart(d) {
  const start = renderChartPeriod(d, S.statsChartMode);
  const buckets = buildChartBuckets(d, S.statsChartMode, start);
  _lastChartBuckets = buckets;
  const maxSec = Math.max(1, ...buckets.map(b => b.sec));
  const barsEl = document.getElementById('chartBars');
  barsEl.classList.toggle('is-wide', buckets.length <= 12);
  barsEl.setAttribute('aria-valuemax', buckets.length - 1);

  if (S.chartSelectedIdx >= buckets.length) S.chartSelectedIdx = -1;
  barsEl.innerHTML = buckets.map((b, i) => {
    const pct = b.sec > 0 ? Math.max(6, Math.round((b.sec / maxSec) * 100)) : 3;
    const zeroCls = b.sec > 0 ? '' : ' is-zero';
    return `<div class="chart-col" data-idx="${i}" title="${esc(b.title)} · ${fmtReadingTime(b.sec)}">
      <div class="chart-bar-wrap"><div class="chart-bar${zeroCls}" style="height:${pct}%"></div></div>
      <div class="chart-lbl">${esc(b.label)}</div>
    </div>`;
  }).join('');

  restoreStatsBarReadout();
}

function updateChartReadout(idx) {
  const ro = document.getElementById('chartReadout');
  const b = _lastChartBuckets[idx];
  if (!ro || !b) return;
  ro.innerHTML = `<span><strong>${esc(b.title)}</strong></span><span class="chart-readout-val">${b.sec > 0 ? fmtReadingTime(b.sec) : '0 分钟'}</span>`;
}

function renderChartBooks(idx) {
  const el = document.getElementById('chartBooks');
  const b = _lastChartBuckets[idx];
  if (!el) return;
  const books = b?.books || [];
  const unattributed = b?.unattributed || 0;
  const limit = 5;
  const shown = books.slice(0, limit);
  let html = shown.map(bk => `<div class="chart-book-row">
    <span class="chart-book-dot"></span>
    <span class="chart-book-name">${esc(bk.name)}</span>
    <span class="chart-book-dur">${fmtReadingTime(bk.sec)}</span>
  </div>`).join('');
  if (books.length > limit) {
    const rest = books.slice(limit);
    const restSec = rest.reduce((acc, it) => acc + (it.sec || 0), 0);
    html += `<div class="chart-book-more"><span>其余 ${rest.length} 本</span><span>${fmtReadingTime(restSec)}</span></div>`;
  }
  if (unattributed >= minReadingSeconds) {
    html += `<div class="chart-book-more"><span>未归属书目时长</span><span>${fmtReadingTime(unattributed)}</span></div>`;
  }
  el.innerHTML = html;
  el.classList.toggle('is-open', !!html);
}

function previewStatsBar(idx) {
  const bars = document.getElementById('chartBars');
  const col = bars.children[idx];
  const b = _lastChartBuckets[idx];
  if (!b || !col || col.classList.contains('is-selected')) return;
  bars.querySelector('.is-selected')?.classList.remove('is-selected');
  col.classList.add('is-selected');
  bars.setAttribute('aria-valuenow', idx);
  bars.setAttribute('aria-valuetext', b.title + '，' + fmtReadingTime(b.sec));
  updateChartReadout(idx);
  renderChartBooks(idx);
}

function restoreStatsBarReadout() {
  previewStatsBar(S.chartSelectedIdx < 0 ? defaultStatsBarIdx(_lastChartBuckets) : S.chartSelectedIdx);
}

function selectStatsBar(idx) {
  if (!_lastChartBuckets[idx]) return;
  S.chartSelectedIdx = idx;
  previewStatsBar(idx);
}

(function bindChartSelection(bars) {
  let drag;
  function indexAt(x) {
    const rect = bars.getBoundingClientRect();
    const count = _lastChartBuckets.length;
    return Math.max(0, Math.min(count - 1, Math.floor((x - rect.left) * count / rect.width)));
  }
  bars.onpointerdown = e => {
    if (!e.isPrimary || e.button !== 0 || !_lastChartBuckets.length) return;
    drag = { id: e.pointerId, x: e.clientX, y: e.clientY, moving: false };
    bars.setPointerCapture(e.pointerId);
  };
  bars.onpointermove = e => {
    if (!drag) {
      if (e.pointerType === 'mouse' && !e.buttons) previewStatsBar(indexAt(e.clientX));
      return;
    }
    if (drag.id !== e.pointerId) return;
    if (!drag.moving) {
      const dx = Math.abs(e.clientX - drag.x);
      if (dx < 4 || dx < Math.abs(e.clientY - drag.y)) return;
      drag.moving = true;
    }
    previewStatsBar(indexAt(e.clientX));
  };
  bars.onpointerup = e => {
    if (drag?.id !== e.pointerId) return;
    if (drag.moving || Math.abs(e.clientY - drag.y) < 8) selectStatsBar(indexAt(e.clientX));
    drag = null;
  };
  bars.onpointercancel = bars.onlostpointercapture = e => {
    if (drag?.id !== e.pointerId) return;
    drag = null;
    restoreStatsBarReadout();
  };
  bars.onpointerleave = () => { if (!drag) restoreStatsBarReadout(); };
  bars.onkeydown = e => {
    const current = Number(bars.getAttribute('aria-valuenow'));
    const last = _lastChartBuckets.length - 1;
    const idx = { ArrowLeft: current - 1, ArrowRight: current + 1, Home: 0, End: last }[e.key];
    if (idx == null) return;
    e.preventDefault();
    selectStatsBar(Math.max(0, Math.min(last, idx)));
  };
})(document.getElementById('chartBars'));

function fmtRankDayLabel(ymd, todayStr) {
  if (!ymd || ymd.length !== 8) return '-';
  if (todayStr && ymd === todayStr) return '今日';
  const todayDt = parseYmdLocal(todayStr || fmtYmdDate(new Date()));
  if (todayDt) {
    const yest = new Date(todayDt);
    yest.setDate(todayDt.getDate() - 1);
    if (ymd === fmtYmdDate(yest)) return '昨天';
  }
  if (todayStr && ymd.slice(0, 4) === todayStr.slice(0, 4)) {
    const dt = parseYmdLocal(ymd);
    const wds = ['周日', '周一', '周二', '周三', '周四', '周五', '周六'];
    const wd = dt ? wds[dt.getDay()] : '';
    return `${ymd.slice(4, 6)}-${ymd.slice(6, 8)}${wd ? ' ' + wd : ''}`;
  }
  return `${ymd.slice(0, 4)}-${ymd.slice(4, 6)}-${ymd.slice(6, 8)}`;
}

function toggleRankBookDetail(bookId) {
  if (!bookId) return;
  if (S.statsExpandedBookId === bookId) {
    S.statsExpandedBookId = null;
    S.statsExpandedBookShowAll = false;
  } else {
    S.statsExpandedBookId = bookId;
    S.statsExpandedBookShowAll = false;
  }
  if (S.readingStats) renderStatsRank(S.readingStats);
}

function toggleRankBookShowAll(event) {
  if (event) event.stopPropagation();
  S.statsExpandedBookShowAll = !S.statsExpandedBookShowAll;
  if (S.readingStats) renderStatsRank(S.readingStats);
}

function toggleStatsRankShowAll() {
  S.statsRankShowAll = !S.statsRankShowAll;
  if (S.readingStats) renderStatsRank(S.readingStats);
}

function switchStatsRankMode(mode, idx) {
  S.statsRankMode = mode;
  S.statsRankShowAll = false;
  S.statsExpandedBookShowAll = false;
  document.getElementById('statsRankInd').style.transform = `translateX(${idx * 100}%)`;
  document.querySelectorAll('#statsRankSeg button').forEach((b, i) => b.classList.toggle('active', i === idx));
  if (S.readingStats) renderStatsRank(S.readingStats);
}

const rankPreviewSize = 5;
function renderStatsRank(d) {
  const listEl = document.getElementById('statsRankList');
  if (!listEl) return;
  const isRecent = S.statsRankMode === 'recent';
  const todayStr = d.today || fmtYmdDate(new Date());
  const cutoff = parseYmdLocal(todayStr) || new Date();
  cutoff.setDate(cutoff.getDate() - 29);
  const firstDay = fmtYmdDate(cutoff);
  const inScope = day => day && day.sec > 0 && (!isRecent || (day.date >= firstDay && day.date <= todayStr));
  const seconds = b => isRecent ? b.recentSec : b.totalSec;
  const hasBooks = Array.isArray(d.books) && d.books.length > 0;
  const source = hasBooks ? d.books : (isRecent ? d.topBooksRecent : d.topBooksTotal);
  // The server's recent sum has a lower bound only. Ignore future entries after clock corrections.
  const allItems = [];
  for (let book of source || []) {
    if (isRecent && book.daily?.length && book.daily[book.daily.length - 1].date > todayStr) {
      const recentSec = book.daily.reduce((sum, day) => sum + (inScope(day) ? day.sec : 0), 0);
      book = { ...book, recentSec };
    }
    if (seconds(book) >= minReadingSeconds) allItems.push(book);
  }
  if (isRecent && hasBooks) {
    allItems.sort((a, b) => seconds(b) - seconds(a) || String(b.lastDate || '').localeCompare(String(a.lastDate || '')));
  }
  const items = S.statsRankShowAll ? allItems : allItems.slice(0, rankPreviewSize);
  if (S.statsExpandedBookId && !items.some(it => it.id === S.statsExpandedBookId)) {
    S.statsExpandedBookId = null;
    S.statsExpandedBookShowAll = false;
  }
  if (!items.length) {
    const scope = isRecent ? '近30天' : '';
    listEl.innerHTML = `<div class="stats-notice">${scope}暂无阅读满 1 分钟的书籍</div>`;
    return;
  }
  const maxSec = Math.max(...allItems.map(seconds));
  const rowsHtml = items.map((b, idx) => {
    const val = seconds(b);
    const pct = Math.max(4, Math.round((val / maxSec) * 100));
    const coverHtml = b.hasCover && b.coverFile
      ? `<img src="/api/shelf/cover?file=${encodeURIComponent(b.coverFile)}" loading="lazy" alt="${esc(b.name)}">`
      : `<span>${esc((b.name || '书').slice(0, 2))}</span>`;
    const expanded = S.statsExpandedBookId === b.id;
    const days = (expanded || (isRecent && !b.author)) && Array.isArray(b.daily) ? b.daily.filter(inScope) : [];
    const activeDays = isRecent ? days.length : b.activeDays;
    const subText = b.author || (activeDays > 0 ? `读过 ${activeDays} 天` : '');
    const subHtml = subText ? `<div class="rank-sub">${esc(subText)}</div>` : '';

    let detailHtml = '';
    if (expanded) {
      days.sort((x, y) => String(y.date || '').localeCompare(String(x.date || '')));
      const dailySum = days.reduce((acc, it) => acc + (it.sec || 0), 0);
      const extraSec = isRecent ? 0 : Math.max(0, (b.totalSec || 0) - dailySum);
      const todayEntry = days.find(it => it.date === todayStr);
      let headSummary = extraSec > 0 ? '外部导入历史时长（无按日明细）' : '暂无按日明细';
      if (days.length > 0) {
        if (todayEntry) {
          headSummary = `今日 ${fmtReadingTime(todayEntry.sec)} · 共读 ${days.length} 天`;
        } else {
          const recent = days[0].date || '';
          const recentFmt = recent.length === 8
            ? (recent.slice(0, 4) === todayStr.slice(0, 4) ? `${recent.slice(4, 6)}-${recent.slice(6, 8)}` : `${recent.slice(0, 4)}-${recent.slice(4, 6)}-${recent.slice(6, 8)}`)
            : '-';
          headSummary = `共读 ${days.length} 天 · 最近 ${recentFmt}`;
        }
      }
      const shelfBtn = b.inShelf
        ? `<button type="button" class="rank-shelf-link" data-book-id="${esc(b.id)}" onclick="event.stopPropagation(); openBookInShelfById(this.dataset.bookId)">在书架查看 ›</button>`
        : '';
      const delBtn = `<button type="button" class="rank-del-link" data-book-id="${esc(b.id)}" data-book-name="${esc(b.name || b.id)}" onclick="event.stopPropagation(); confirmDeleteReadingBook(this.dataset.bookId, this.dataset.bookName)">删除记录</button>`;
      let daysBodyHtml = '';
      if (days.length > 0) {
        const maxDaySec = Math.max(1, ...days.map(it => it.sec || 0));
        const shownDays = S.statsExpandedBookShowAll ? days : days.slice(0, 7);
        const dayRows = shownDays.map(it => {
          const dpct = (it.sec || 0) > 0 ? Math.max(4, Math.round((it.sec / maxDaySec) * 100)) : 0;
          return `<div class="rank-day-row">
            <span class="rank-day-date">${esc(fmtRankDayLabel(it.date, todayStr))}</span>
            <div class="rank-day-bar"><i style="width:${dpct}%"></i></div>
            <span class="rank-day-dur">${fmtReadingTime(it.sec)}</span>
          </div>`;
        }).join('');
        const moreBtn = days.length > 7
          ? `<button type="button" class="rank-days-toggle" onclick="toggleRankBookShowAll(event)">${S.statsExpandedBookShowAll ? '收起' : `展开全部 ${days.length} 天`}</button>`
          : '';
        daysBodyHtml = `<div class="rank-days">${dayRows}</div>${moreBtn}`;
      }
      if (days.length > 0 && extraSec >= 60) {
        daysBodyHtml += `<div class="chart-book-more" style="margin-top:6px;padding-left:0"><span>另含外部导入 / 无日期历史时长</span><span>${fmtReadingTime(extraSec)}</span></div>`;
      }
      detailHtml = `<div class="rank-detail">
        <div class="rank-detail-head"><span>${esc(headSummary)}</span><div class="rank-detail-actions">${shelfBtn}${delBtn}</div></div>
        ${daysBodyHtml}
      </div>`;
    }

    return `<div class="rank-item${expanded ? ' is-expanded' : ''}">
      <div class="rank-row" role="button" tabindex="0" aria-expanded="${expanded ? 'true' : 'false'}" data-book-id="${esc(b.id)}" onclick="toggleRankBookDetail(this.dataset.bookId)" onkeydown="if(event.key==='Enter'||event.key===' '){event.preventDefault();toggleRankBookDetail(this.dataset.bookId)}" title="${expanded ? '收起每日明细' : '查看每日阅读时长'}">
        <span class="rank-no${idx < 3 ? ' is-top' : ''}">${idx + 1}</span>
        <div class="rank-cover">${coverHtml}</div>
        <div class="rank-meta">
          <div class="rank-name">${esc(b.name || b.id)}</div>
          ${subHtml}
          <div class="rank-bar"><i style="width:${pct}%"></i></div>
        </div>
        <span class="rank-dur">${fmtReadingTime(val)}</span>
        <svg class="ic ic-xs rank-chev" viewBox="0 0 24 24"><polyline points="6 9 12 15 18 9"/></svg>
      </div>
      ${detailHtml}
    </div>`;
  }).join('');
  const listToggleHtml = allItems.length > rankPreviewSize
    ? `<button type="button" class="rank-list-toggle" onclick="toggleStatsRankShowAll()">${S.statsRankShowAll ? '收起排行' : `展开全部 ${allItems.length} 本`}</button>`
    : '';
  listEl.innerHTML = rowsHtml + listToggleHtml;
}

function confirmDeleteReadingBook(bookId, bookName) {
  if (!bookId) return;
  const label = bookName || bookId;
  openConfirm(
    '删除阅读记录',
    `确定删除「${label}」的阅读记录吗？仅移除该书记录，保留每日与总阅读时长，删除前会自动创建备份快照。`,
    '删除记录',
    true,
    async () => {
      try {
        const r = await fetch('/api/reading-stats/book/delete', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ bookId, name: bookName || '' })
        });
        if (r.status === 401) { showAuthGate(); return; }
        const data = await r.json().catch(() => ({}));
        if (!r.ok || !data.ok) {
          toast(data?.error || '删除阅读记录失败', 'err');
          return;
        }
        S.statsExpandedBookId = null;
        S.statsExpandedBookShowAll = false;
        await loadReadingStats(true);
        if (typeof loadReadingImportStatus === 'function') loadReadingImportStatus(true);
        toast(
          data.peerResidual
            ? '已删除本机记录（其他设备的同步记录需在对应设备删除）'
            : '已删除该书阅读记录，阅读时长已保留',
          'ok'
        );
      } catch {
        toast('删除阅读记录失败', 'err');
      }
    }
  );
}

function openFinishedInShelf() {
  S.shelfPendingInspect = '';
  if (S.shelfMode !== 'books') switchShelfMode('books');
  if (S.shelfMultiMode) toggleShelfMultiMode(true);
  S.shelfFilter = 'finished';
  S.shelfVisibleCount = SHELF_LAZY_BATCH;
  document.getElementById('shelfSearch').value = '';
  syncClearBtn('shelfSearch', 'shelfSearchClear');
  S.shelfGroupId = '';
  syncShelfTypeUI('finished');
  S.shelfSelectedId = null;
  S.shelfEditingId = null;
  if (S.tab === 1) renderShelf();
  else switchTab(1);
}
