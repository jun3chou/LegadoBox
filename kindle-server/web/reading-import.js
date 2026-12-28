/* External Reading Data Import Workbench (Route A: Generic JSON + WeRead Prompt + Fuzzy Book Binding & Rollback) */
(() => {
  const WEREAD_PROMPT = [
    '请使用微信读书官方 Skill（只读接口）帮我导出个人阅读数据，用于导入 LegadoBox。',
    '安全要求：严禁输出、打印或保存任何 API Key / Token / 凭据。',
    '',
    '请按以下步骤获取数据（每次请求务必带 skill_version）：',
    '1. 调用 /readdata/detail（mode="overall"）获取累计总时长 totalReadTime（秒）、registTime 和年度分布 readTimes。',
    '2. 从注册年份到今年，按自然年逐年调用 /readdata/detail（mode="annually"，当年 baseTime 传 0，历史年份传该年任意时间戳），读取 dailyReadTimes 与 readLongest。若某活跃历史年份缺少 dailyReadTimes 或其中数值全为 0，再按该年活跃月份补充调用 mode="monthly" 获取每天的 readTimes。同时记录每一年 readLongest 中各本书（book.bookId）在该年的 readTime（秒），整理成可选的 yearly 映射（如 {"2026": 7200}，无记录的年份省略）。',
    '3. 计算 early extraTotalSec = max(0, overall.totalReadTime - 所有按日时长之和)。',
    '4. 调用 /shelf/sync 获取书架书籍，并与历年 readLongest 合并去重；对有阅读记录的书籍低频串行（间隔 300-500ms）查询 /book/getprogress，取各书累计阅读时长（秒，优先取 max(readingTime, recordReadingTime)），并保留第 2 步收集到的按年时长 yearly（如有）。',
    '',
    '最终只输出一个符合以下 legadobox-reading-import-v1 格式的 JSON（可同时帮我保存为 weread-reading.json），所有时长单位均为整数秒，日期键为 8 位 YYYYMMDD：',
    '{',
    '  "schema": "legadobox-reading-import-v1",',
    '  "sourceId": "weread",',
    '  "sourceName": "微信读书",',
    '  "exportedAt": "当前 ISO-8601 时间",',
    '  "totalSec": 0,',
    '  "extraTotalSec": 0,',
    '  "daily": { "20261201": 3600 },',
    '  "books": [',
    '    { "sourceBookId": "3300210401", "title": "书名", "author": "作者", "totalSec": 7200, "yearly": { "2026": 7200 } }',
    '  ]',
    '}'
  ].join('\n');

  const GENERIC_TEMPLATE = {
    schema: 'legadobox-reading-import-v1',
    sourceId: 'custom-reader',
    sourceName: '其他阅读器',
    exportedAt: '2026-12-09T12:00:00+08:00',
    totalSec: 36000,
    extraTotalSec: 3600,
    daily: {
      '20261120': 5400,
      '20261121': 7200,
      '20261125': 9000,
      '20261128': 10800
    },
    books: [
      { sourceBookId: 'ext-001', title: '书名示例', author: '作者名', totalSec: 14400 }
    ]
  };

  const RI = {
    status: null,
    loading: false,
    busy: false,
    view: 'platforms', // 'platforms' | 'weread' | 'koreader' | 'kindle' | 'generic' | 'preview' | 'rematch'
    promptExpanded: false,
    skillHintOpen: false,
    kindleHintOpen: false,
    genericSchemaOpen: false,
    backupsExpanded: false,
    koreaderLocal: null,
    koreaderFile: null,
    kindleFile: null,
    inputTab: { weread: 'upload', generic: 'upload' },
    uploadedText: { weread: '', generic: '' },
    // Preview state
    previewOrigin: 'weread',
    previewData: null,
    previewBooks: [],
    previewShelfBooks: [],
    previewOptions: { includeExtra: true, useCutoff: false, cutoffDate: '' },
    previewOptsExpanded: false,
    previewTab: 'matched', // 'matched' | 'standalone' | 'all'
    previewShowAll: false,
    previewOpenPickerKey: null,
    previewIsReimport: false,
    previewPreservedBindings: 0,
    // Rematch state
    rematchSourceId: '',
    rematchSourceName: '',
    rematchDraft: [],
    rematchOpenPickerKey: null,
    // Source books state
    booksSourceId: '',
    booksTab: 'missing', // 'missing' | 'bound'
    booksVisibleList: []
  };

  function isModalOpen() {
    return !!document.getElementById('readingImportModal')?.classList.contains('is-visible');
  }

  function todayIsoLocal() {
    const d = new Date();
    const y = d.getFullYear();
    const m = String(d.getMonth() + 1).padStart(2, '0');
    const day = String(d.getDate()).padStart(2, '0');
    return `${y}-${m}-${day}`;
  }

  function fmtTs(unixSec) {
    if (!unixSec || unixSec <= 0) return '-';
    const d = new Date(unixSec * 1000);
    const pad = n => String(n).padStart(2, '0');
    return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
  }

  function normTitle(t) {
    return String(t || '')
      .toLowerCase()
      .replace(/（[^）]*）/g, '')
      .replace(/\([^)]*\)/g, '')
      .split(/[：:]/)[0]
      .replace(/[\s·—\-_,.，。！？!?;:"'“”‘’《》〈〉「」『』]/g, '')
      .trim();
  }

  function normAuthor(a) {
    const raw = String(a || '');
    const stripped = raw.replace(/[\[\(（【][^\]\)）】]{1,12}[\]\)）】]/g, '').trim();
    return (stripped || raw)
      .toLowerCase()
      .replace(/[\s·—\-_.，,()（）\[\]【】]/g, '')
      .trim();
  }

  function authorsCompatible(a, b) {
    const na = normAuthor(a);
    const nb = normAuthor(b);
    if (!na || !nb || na === nb) return true;
    return na.length >= 2 && nb.length >= 2 && (na.includes(nb) || nb.includes(na));
  }

  function autoMatchShelfBook(title, author, shelfList) {
    const list = shelfList || [];
    const trimTitle = String(title || '').trim();
    if (trimTitle) {
      for (const sb of list) {
        if ((sb.name || '').trim() === trimTitle) {
          return { type: 'exact', shelfBook: sb };
        }
      }
    }
    const nt = normTitle(trimTitle);
    const na = normAuthor(author);
    if (!nt) return { type: 'standalone', shelfBook: null };
    for (const sb of list) {
      const sn = normTitle(sb.name);
      if (!sn) continue;
      if (nt === sn || (nt.length >= 2 && sn.length >= 2 && (sn.includes(nt) || nt.includes(sn)))) {
        return { type: 'fuzzy', shelfBook: sb };
      }
      if (na && normAuthor(sb.author) && authorsCompatible(author, sb.author) && nt.length >= 2 && sn.length >= 2 && nt.slice(0, 2) === sn.slice(0, 2)) {
        return { type: 'fuzzy', shelfBook: sb };
      }
    }
    return { type: 'standalone', shelfBook: null };
  }

  function fmtCompactDur(sec, withSec) {
    const s = Math.max(0, Math.floor(sec || 0));
    if (s === 0) return '0分钟';
    if (s < 60) return `${s}秒`;
    if (withSec) {
      const h = Math.floor(s / 3600);
      const m = Math.floor((s % 3600) / 60);
      const rem = s % 60;
      if (h === 0 && m > 0 && rem === 0) return `${m}分钟`;
      let out = '';
      if (h > 0) out += `${h}小时`;
      if (m > 0 || (h > 0 && rem > 0)) out += `${m}分`;
      if (rem > 0) out += `${rem}秒`;
      return out || '0分钟';
    }
    const totalMin = Math.floor(s / 60);
    const h = Math.floor(totalMin / 60);
    const m = totalMin % 60;
    if (h > 0) return m > 0 ? `${h}小时${m}分` : `${h}小时`;
    return `${m}分钟`;
  }

  function fmtMergeFormula(extSec, localSec) {
    const e = Math.max(0, Math.floor(extSec || 0));
    const l = Math.max(0, Math.floor(localSec || 0));
    if (l <= 0) {
      return `合并后 <strong>${esc(fmtCompactDur(e, false))}</strong>`;
    }
    const needSec = (e < 60 || l < 60)
      ? ((e + l) >= 60)
      : (Math.floor(e / 60) + Math.floor(l / 60) !== Math.floor((e + l) / 60));
    return `导入 ${esc(fmtCompactDur(e, needSec))} + 已有 ${esc(fmtCompactDur(l, needSec))} = <strong>${esc(fmtCompactDur(e + l, needSec))}</strong>`;
  }

  function parseIdxKey(idxKey) {
    return String(idxKey || '')
      .split(',')
      .map(n => parseInt(n, 10))
      .filter(n => Number.isInteger(n) && n >= 0);
  }

  function copyWithFeedback(text, okMsg) {
    if (navigator.clipboard && navigator.clipboard.writeText) {
      navigator.clipboard.writeText(text).then(
        () => toast(okMsg, 'ok'),
        () => fallbackCopy(text, okMsg)
      );
      return;
    }
    fallbackCopy(text, okMsg);
  }

  function fallbackCopy(text, okMsg) {
    const ta = document.createElement('textarea');
    ta.value = text;
    ta.style.position = 'fixed';
    ta.style.opacity = '0';
    document.body.appendChild(ta);
    ta.select();
    try {
      document.execCommand('copy');
      toast(okMsg, 'ok');
    } catch {
      toast('复制失败，请手动全选复制', 'err');
    }
    document.body.removeChild(ta);
  }

  function applyStatusToEntries() {
    const st = RI.status;
    // 1. Status page match strip (ONLY visible when totalRematchable > 0; no persistent badges/banners)
    const matchStrip = document.getElementById('readingImportMatchStrip');
    const matchText = document.getElementById('readingImportMatchText');
    if (matchStrip && matchText) {
      const cnt = st?.totalRematchable || 0;
      if (cnt > 0) {
        matchText.textContent = `发现 ${cnt} 本新书可关联外部阅读历史`;
        matchStrip.style.display = 'flex';
      } else {
        matchStrip.style.display = 'none';
      }
    }

    // 2. Settings row summary & optional match chip
    const rowSum = document.getElementById('readingImportRowSummary');
    const rowChip = document.getElementById('readingImportMatchChip');
    const srcs = st?.sources || [];
    if (rowSum) {
      if (!st) rowSum.textContent = '-';
      else if (srcs.length === 0) rowSum.textContent = '未导入';
      else rowSum.textContent = `${srcs.length} 个来源`;
      if (st && typeof window.saveUiSnapshotSummary === 'function') {
        window.saveUiSnapshotSummary('readingImport', rowSum.textContent);
      }
    }
    if (rowChip) {
      const cnt = st?.totalRematchable || 0;
      if (cnt > 0) {
        rowChip.textContent = `${cnt} 本可匹配`;
        rowChip.style.display = 'inline-flex';
      } else {
        rowChip.style.display = 'none';
      }
      if (st && typeof window.saveUiSnapshotSummary === 'function') {
        window.saveUiSnapshotSummary('readingImportWarn', cnt > 0 ? `${cnt} 本可匹配` : '');
      }
    }
  }

  async function loadReadingImportStatus(force) {
    if (!S.authenticated) return null;
    if (RI.loading && !force) return RI.status;
    RI.loading = true;
    try {
      const r = await fetch('/api/reading-import/status', { cache: 'no-store' });
      if (r.status === 401) {
        if (typeof showAuthGate === 'function') showAuthGate();
        return null;
      }
      const d = await r.json().catch(() => null);
      if (!r.ok || !d || !d.ok) return null;
      RI.status = d;
      S.readingImportStatus = d;
      applyStatusToEntries();
      if (isModalOpen()) {
        if (RI.view === 'platforms') renderPlatformsView();
        else if (RI.view === 'rematch') renderRematchView();
        else if (RI.view === 'books') renderSourceBooksView();
      }
      return d;
    } catch {
      return null;
    } finally {
      RI.loading = false;
    }
  }

  const RI_VIEW_DEPTH = { platforms: 0, weread: 1, koreader: 1, kindle: 1, rematch: 1, books: 1, preview: 2 };
  function showView(view, dir) {
    if (view === 'generic') view = 'platforms';
    const prev = RI.view;
    const modalOpen = !!document.getElementById('readingImportModal')?.classList.contains('is-open');
    RI.view = view;
    const views = ['platforms', 'weread', 'koreader', 'kindle', 'preview', 'rematch', 'books'];
    const motionClass = modalOpen && prev && prev !== view && !window.matchMedia?.('(prefers-reduced-motion: reduce)').matches
      ? ((dir || ((RI_VIEW_DEPTH[view] ?? 1) >= (RI_VIEW_DEPTH[prev] ?? 0) ? 'fwd' : 'back')) === 'back' ? 'ri-enter-back' : 'ri-enter-fwd')
      : '';
    views.forEach(v => {
      const el = document.getElementById('riView_' + v);
      if (!el) return;
      el.classList.remove('ri-enter-fwd', 'ri-enter-back');
      if (v === view) {
        el.style.display = 'flex';
        if (motionClass) {
          void el.offsetWidth;
          el.classList.add(motionClass);
          el.addEventListener('animationend', () => el.classList.remove(motionClass), { once: true });
          setTimeout(() => el.classList.remove(motionClass), 260);
        }
      } else {
        el.style.display = 'none';
      }
    });
  }
  function stepBackReadingImport() {
    if (!isModalOpen() || RI.view === 'platforms') return false;
    if (RI.view === 'preview') backFromReadingImportPreview();
    else openReadingImportView('platforms');
    return true;
  }

  function renderKOReaderLocalBadge() {
    const chip = document.getElementById('riKoLocalChip');
    if (chip) {
      chip.style.display = RI.koreaderLocal?.found ? 'inline-flex' : 'none';
    }
  }

  async function loadKOReaderLocalInfo() {
    if (!S.authenticated) return null;
    try {
      const r = await fetch('/api/reading-import/koreader/local', { cache: 'no-store' });
      if (!r.ok) return null;
      const d = await r.json().catch(() => null);
      if (d && d.ok) {
        RI.koreaderLocal = d;
        renderKOReaderLocalBadge();
        if (isModalOpen() && RI.view === 'koreader') renderKOReaderView();
      }
      return d;
    } catch {
      return null;
    }
  }

  function openReadingImportModal(view) {
    if (!S.online) return;
    RI.promptExpanded = false;
    openModal('readingImportModal');
    renderPromptBox();
    if (view === 'rematch') {
      const srcs = RI.status?.sources || [];
      const firstMatch = srcs.find(s => (s.rematchableCount || 0) > 0) || srcs[0];
      if (firstMatch) {
        openRematchView(firstMatch.sourceId);
        return;
      }
    }
    openReadingImportView(view || 'platforms');
    loadReadingImportStatus(true);
    loadKOReaderLocalInfo();
  }

  function closeReadingImportModal() {
    closeModal('readingImportModal');
  }

  function openPrimaryRematchModal() {
    const srcs = RI.status?.sources || [];
    const target = srcs.find(s => (s.rematchableCount || 0) > 0) || srcs[0];
    openModal('readingImportModal');
    if (target) {
      openRematchView(target.sourceId);
    } else {
      openReadingImportView('platforms');
      loadReadingImportStatus(true).then(st => {
        const s2 = (st?.sources || []).find(s => (s.rematchableCount || 0) > 0) || st?.sources?.[0];
        if (s2 && isModalOpen()) openRematchView(s2.sourceId);
      });
    }
  }

  function openReadingImportView(view) {
    showView(view);
    if (view === 'platforms') renderPlatformsView();
    else if (view === 'weread') renderPromptBox();
    else if (view === 'koreader') {
      renderKOReaderView();
      if (!RI.koreaderLocal) loadKOReaderLocalInfo();
    }
    else if (view === 'kindle') renderKindleImportView();
    else if (view === 'generic') renderGenericSchemaBox();
    else if (view === 'preview') renderPreviewView();
    else if (view === 'rematch') renderRematchView();
    else if (view === 'books') renderSourceBooksView();
  }

  function renderPlatformsView() {
    renderKOReaderLocalBadge();
    const kindleCardSub = document.querySelector("#riView_platforms button.ri-platform-card[onclick*=\"openReadingImportView('kindle')\"] .ri-platform-sub");
    if (kindleCardSub) kindleCardSub.textContent = '上传亚马逊导出 Kindle.zip';
    const st = RI.status;
    const srcs = st?.sources || [];
    const srcSec = document.getElementById('riSourcesSection');
    const cntEl = document.getElementById('riSourcesCount');
    const listEl = document.getElementById('riSourcesList');
    if (srcSec) srcSec.style.display = srcs.length > 0 ? 'flex' : 'none';
    if (cntEl) cntEl.textContent = `${srcs.length} 个`;

    if (listEl) {
      if (!srcs.length) {
        listEl.innerHTML = '';
      } else {
        listEl.innerHTML = srcs.map(src => {
          const rematchHtml = (src.rematchableCount || 0) > 0
            ? `<div class="ri-inline-alert is-warn">
                 <span>发现 ${src.rematchableCount} 本新书可关联外部阅读历史</span>
                 <button type="button" class="btn btn-xs" onclick="openReadingImportRematch('${esc(src.sourceId)}')">立即匹配</button>
               </div>`
            : '';
          const booksBtnText = (src.standaloneCount || 0) > 0 ? `未入书架 (${src.standaloneCount})` : '查看书单';
          return `<div class="ri-source-card">
            <div class="ri-source-head">
              <div style="min-width:0">
                <div class="ri-source-title">${esc(src.sourceName || src.sourceId)}</div>
                <div class="ri-source-meta">${esc(fmtReadingTime(src.totalSec))} · 绑定 ${src.boundCount || 0} 本 · 独立 ${src.standaloneCount || 0} 本</div>
              </div>
            </div>
            ${rematchHtml}
            <div class="ri-source-actions">
              <button type="button" class="btn btn-soft btn-xs" ${RI.busy ? 'disabled' : ''} onclick="openReadingSourceBooks('${esc(src.sourceId)}')">${booksBtnText}</button>
              <button type="button" class="btn btn-danger btn-xs" ${RI.busy ? 'disabled' : ''} onclick="confirmRemoveReadingSource('${esc(src.sourceId)}', '${esc(src.sourceName || src.sourceId)}')">移除</button>
            </div>
          </div>`;
        }).join('');
      }
    }

    // Backups section
    const backups = st?.backups || [];
    const bkSec = document.getElementById('riBackupsSection');
    const bkCnt = document.getElementById('riBackupsCount');
    const bkBody = document.getElementById('riBackupsBody');
    const bkChev = document.getElementById('riBackupsChev');
    if (bkSec) bkSec.style.display = backups.length > 0 ? 'flex' : 'none';
    if (bkCnt) bkCnt.textContent = `历史快照（${backups.length}）`;
    if (bkChev) bkChev.style.transform = RI.backupsExpanded ? 'rotate(180deg)' : '';
    if (bkBody) {
      bkBody.style.display = RI.backupsExpanded ? 'flex' : 'none';
      if (RI.backupsExpanded) {
        const runningWarn = st?.legadoRunning
          ? '<div class="ri-inline-alert is-warn"><span>开源阅读正在运行中，执行回滚前请先退出开源阅读，避免退出时覆盖已恢复文件。</span></div>'
          : '';
        bkBody.innerHTML = runningWarn + backups.map(b => `
          <div class="ri-backup-row">
            <div style="min-width:0;flex:1">
              <div class="ri-backup-title">${esc(b.summary || b.id)}</div>
              <div class="ri-backup-meta">${esc(fmtTs(b.createdAtUnix))}</div>
            </div>
            <div class="ri-backup-actions">
              <button type="button" class="btn btn-soft btn-xs" ${RI.busy ? 'disabled' : ''} onclick="confirmRollbackReadingBackup('${esc(b.id)}', '${esc(b.summary || b.id)}')">回滚</button>
              <button type="button" class="btn btn-danger btn-xs" ${RI.busy ? 'disabled' : ''} onclick="confirmDeleteReadingBackup('${esc(b.id)}', '${esc(b.summary || b.id)}')">删除</button>
            </div>
          </div>
        `).join('');
      }
    }
  }

  function toggleReadingImportBackups() {
    RI.backupsExpanded = !RI.backupsExpanded;
    renderPlatformsView();
  }

  function renderPromptBox() {
    const pre = document.getElementById('riWereadPromptPre');
    const btn = document.getElementById('riWereadPromptToggleBtn');
    if (!pre || !btn) return;
    pre.textContent = WEREAD_PROMPT;
    pre.classList.toggle('is-expanded', !!RI.promptExpanded);
    btn.textContent = RI.promptExpanded ? '收起' : '展开全文';
    if (!RI.promptExpanded) pre.scrollTop = 0;
  }

  function toggleReadingPromptExpand() {
    RI.promptExpanded = !RI.promptExpanded;
    renderPromptBox();
  }

  function copyReadingWereadPrompt() {
    copyWithFeedback(WEREAD_PROMPT, '已复制提示词');
  }

  function toggleReadingSkillHint() {
    RI.skillHintOpen = !RI.skillHintOpen;
    const body = document.getElementById('riSkillHintBody');
    const chev = document.getElementById('riSkillHintChev');
    if (body) body.style.display = RI.skillHintOpen ? 'flex' : 'none';
    if (chev) chev.style.transform = RI.skillHintOpen ? 'rotate(180deg)' : '';
  }

  function renderGenericSchemaBox() {
    const pre = document.getElementById('riGenericSchemaPre');
    const chev = document.getElementById('riGenericSchemaChev');
    if (pre) {
      if (RI.genericSchemaOpen) pre.textContent = JSON.stringify(GENERIC_TEMPLATE, null, 2);
      pre.style.display = RI.genericSchemaOpen ? 'block' : 'none';
    }
    if (chev) chev.style.transform = RI.genericSchemaOpen ? 'rotate(180deg)' : '';
  }

  function toggleReadingGenericSchema() {
    RI.genericSchemaOpen = !RI.genericSchemaOpen;
    renderGenericSchemaBox();
  }

  function copyReadingGenericTemplate() {
    copyWithFeedback(JSON.stringify(GENERIC_TEMPLATE, null, 2), '已复制格式模板');
  }

  function setReadingInputTab(origin, tab, idx) {
    RI.inputTab[origin] = tab;
    const ind = document.getElementById(`ri_${origin}TabInd`);
    if (ind) ind.style.transform = `translateX(${idx * 100}%)`;
    document.querySelectorAll(`#ri_${origin}TabSeg button`).forEach((b, i) => b.classList.toggle('active', i === idx));
    const up = document.getElementById(`ri_${origin}UploadPane`);
    const pa = document.getElementById(`ri_${origin}PastePane`);
    if (up) up.style.display = tab === 'upload' ? 'block' : 'none';
    if (pa) pa.style.display = tab === 'paste' ? 'block' : 'none';
    setInputError(origin, '');
  }

  function handleReadingJsonFile(origin, files) {
    if (!files || !files.length) return;
    const file = files[0];
    const reader = new FileReader();
    reader.onload = e => {
      RI.uploadedText[origin] = String(e.target?.result || '');
      const lbl = document.getElementById(`ri_${origin}FileLabel`);
      if (lbl) {
        const kb = Math.max(1, Math.round(file.size / 1024));
        lbl.textContent = `已选择：${file.name}（${kb} KB）`;
      }
      setInputError(origin, '');
    };
    reader.onerror = () => {
      setInputError(origin, '文件读取失败，请检查文件权限或改用粘贴 JSON');
    };
    reader.readAsText(file);
  }

  function setInputError(origin, msg) {
    const el = document.getElementById(`ri_${origin}Error`);
    if (!el) return;
    if (msg) {
      el.textContent = msg;
      el.style.display = 'block';
    } else {
      el.textContent = '';
      el.style.display = 'none';
    }
  }

  function applyPreviewResponse(origin, d) {
    RI.previewOrigin = origin;
    RI.previewData = d.data;
    RI.previewBooks = (d.books || []).map(b => ({ ...b }));
    RI.previewShelfBooks = d.shelfBooks || [];
    const hasExtra = (d.data?.extraTotalSec || 0) > 0;
    RI.previewOptions = {
      includeExtra: hasExtra,
      useCutoff: false,
      cutoffDate: todayIsoLocal()
    };
    RI.previewOptsExpanded = false;
    const matchedCount = RI.previewBooks.filter(b => String(b.target || '').startsWith('shelf:')).length;
    RI.previewTab = matchedCount > 0 ? 'matched' : 'all';
    RI.previewShowAll = false;
    RI.previewOpenPickerKey = null;
    RI.previewIsReimport = !!d.isReimport;
    RI.previewPreservedBindings = Number(d.preservedBindings || 0);
    openReadingImportView('preview');
  }

  function renderKOReaderView() {
    const loc = RI.koreaderLocal;
    const found = !!(loc && loc.found);
    const card = document.getElementById('riKoLocalCard');
    const meta = document.getElementById('riKoLocalMeta');
    const upHead = document.getElementById('riKoUploadHeading');
    const hint = document.getElementById('ri_koreaderFileHint');
    if (card) card.style.display = found ? 'flex' : 'none';
    if (upHead) upHead.style.display = found ? 'flex' : 'none';
    if (hint) hint.style.display = found ? 'none' : 'inline';
    if (meta && found) {
      const sz = loc.sizeBytes >= 1048576
        ? `${(loc.sizeBytes / 1048576).toFixed(1)} MB`
        : `${Math.max(1, Math.round((loc.sizeBytes || 0) / 1024))} KB`;
      meta.textContent = `${sz} · 更新于 ${fmtTs(loc.modTimeUnix)}`;
    }
    const lbl = document.getElementById('ri_koreaderFileLabel');
    if (lbl && !RI.koreaderFile) {
      lbl.textContent = '点击选择 statistics.sqlite3';
    }
  }

  function handleKOReaderFile(files) {
    if (!files || !files.length) return;
    const file = files[0];
    RI.koreaderFile = file;
    const lbl = document.getElementById('ri_koreaderFileLabel');
    if (lbl) {
      const kb = Math.max(1, Math.round(file.size / 1024));
      lbl.textContent = `已选择：${file.name}（${kb} KB）`;
    }
    setInputError('koreader', '');
  }

  async function runKOReaderPreview(activeBtnId, defaultLabel, fetchOpts) {
    if (RI.busy) return;
    setInputError('koreader', '');
    RI.busy = true;
    const localBtn = document.getElementById('riKoLocalBtn');
    const fileBtn = document.getElementById('ri_koreaderPreviewBtn');
    const activeBtn = document.getElementById(activeBtnId);
    if (localBtn) localBtn.disabled = true;
    if (fileBtn) fileBtn.disabled = true;
    if (activeBtn) activeBtn.textContent = '解析读取中…';
    try {
      const r = await fetch('/api/reading-import/koreader/preview', fetchOpts);
      if (r.status === 401) { showAuthGate(); return; }
      const d = await r.json().catch(() => null);
      if (!r.ok || !d || !d.ok) {
        setInputError('koreader', d?.error || '解析 KOReader 数据库失败');
        return;
      }
      applyPreviewResponse('koreader', d);
    } catch (e) {
      setInputError('koreader', '请求失败: ' + e.message);
    } finally {
      RI.busy = false;
      if (localBtn) localBtn.disabled = false;
      if (fileBtn) fileBtn.disabled = false;
      if (activeBtn) activeBtn.textContent = defaultLabel;
    }
  }

  function submitKOReaderLocalPreview() {
    if (!RI.koreaderLocal?.found) {
      setInputError('koreader', '本机未检测到 KOReader 数据库');
      return;
    }
    runKOReaderPreview('riKoLocalBtn', '一键读取并预览', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ useLocal: true })
    });
  }

  function submitKOReaderFilePreview() {
    if (!RI.koreaderFile) {
      setInputError('koreader', '请先选择 statistics.sqlite3 文件');
      return;
    }
    const fd = new FormData();
    fd.append('file', RI.koreaderFile, RI.koreaderFile.name || 'statistics.sqlite3');
    runKOReaderPreview('ri_koreaderPreviewBtn', '解析并预览', {
      method: 'POST',
      body: fd
    });
  }

  function renderKindleImportView() {
    const lbl = document.getElementById('ri_kindleFileLabel');
    if (lbl) {
      if (!RI.kindleFile) {
        lbl.textContent = '点击选择 Kindle.zip 文件';
      }
      const sub = lbl.nextElementSibling;
      if (sub) {
        sub.textContent = '直接上传亚马逊下载的 Kindle.zip，自动还原书名';
      }
    }
    const hintToggle = document.querySelector('#riView_kindle .ri-collapse-toggle span');
    if (hintToggle) hintToggle.textContent = '如何获取 Kindle.zip？';
    const hintBody = document.getElementById('riKindleHintBody');
    if (hintBody && hintBody.children.length >= 2) {
      hintBody.children[1].innerHTML = '2. 收到邮件打开下载页后，直接下载 <b>Kindle.zip</b> 上传即可，无需解压。';
    }
  }

  function toggleKindleCsvHint() {
    RI.kindleHintOpen = !RI.kindleHintOpen;
    const body = document.getElementById('riKindleHintBody');
    const chev = document.getElementById('riKindleHintChev');
    if (body) body.style.display = RI.kindleHintOpen ? 'flex' : 'none';
    if (chev) chev.style.transform = RI.kindleHintOpen ? 'rotate(180deg)' : '';
  }

  function handleKindleCsvFile(files) {
    if (!files || !files.length) return;
    const file = files[0];
    const lbl = document.getElementById('ri_kindleFileLabel');
    if (file.name && !/\.zip$/i.test(file.name)) {
      RI.kindleFile = null;
      if (lbl) lbl.textContent = '点击选择 Kindle.zip 文件';
      setInputError('kindle', '请直接上传亚马逊导出的 Kindle.zip 文件（无需解压）');
      return;
    }
    RI.kindleFile = file;
    if (lbl) {
      const kb = Math.max(1, Math.round(file.size / 1024));
      lbl.textContent = `已选择：${file.name}（${kb} KB）`;
    }
    setInputError('kindle', '');
  }

  async function submitKindleCsvPreview() {
    if (RI.busy) return;
    setInputError('kindle', '');
    if (!RI.kindleFile) {
      setInputError('kindle', '请先选择 Kindle.zip 文件');
      return;
    }
    RI.busy = true;
    const btn = document.getElementById('ri_kindlePreviewBtn');
    const oldText = btn ? btn.textContent : '';
    if (btn) {
      btn.disabled = true;
      btn.textContent = '解析中…';
    }
    try {
      const fd = new FormData();
      fd.append('file', RI.kindleFile, RI.kindleFile.name || 'Kindle.zip');
      const r = await fetch('/api/reading-import/kindle/preview', {
        method: 'POST',
        body: fd
      });
      if (r.status === 401) { showAuthGate(); return; }
      const d = await r.json().catch(() => null);
      if (!r.ok || !d || !d.ok) {
        setInputError('kindle', d?.error || '解析 Kindle.zip 失败');
        return;
      }
      applyPreviewResponse('kindle', d);
    } catch (e) {
      setInputError('kindle', '请求失败: ' + e.message);
    } finally {
      RI.busy = false;
      if (btn) {
        btn.disabled = false;
        btn.textContent = oldText || '解析并预览';
      }
    }
  }

  async function submitReadingImportPreview(origin) {
    if (RI.busy) return;
    setInputError(origin, '');
    const tab = RI.inputTab[origin] || 'upload';
    const rawText = tab === 'upload'
      ? RI.uploadedText[origin]
      : (document.getElementById(`ri_${origin}PasteText`)?.value || '');
    if (!rawText || !rawText.trim()) {
      setInputError(origin, tab === 'upload' ? '请先选择一个 .json 文件' : '请先粘贴 JSON 内容');
      return;
    }

    RI.busy = true;
    const btn = document.getElementById(`ri_${origin}PreviewBtn`);
    const oldText = btn ? btn.textContent : '';
    if (btn) {
      btn.disabled = true;
      btn.textContent = '解析校验中…';
    }
    try {
      const r = await fetch('/api/reading-import/preview', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ rawText })
      });
      if (r.status === 401) { showAuthGate(); return; }
      const d = await r.json().catch(() => null);
      if (!r.ok || !d || !d.ok) {
        setInputError(origin, d?.error || '解析失败，请检查 JSON 格式');
        return;
      }
      applyPreviewResponse(origin, d);
    } catch (e) {
      setInputError(origin, '请求失败: ' + e.message);
    } finally {
      RI.busy = false;
      if (btn) {
        btn.disabled = false;
        btn.textContent = oldText || '解析并预览';
      }
    }
  }

  function backFromReadingImportPreview() {
    openReadingImportView(RI.previewOrigin || 'platforms');
  }

  function buildInlinePickerHtml(mode, idxKey, bookItem, currentTarget) {
    const candidates = bookItem.candidates || [];
    const listHtml = candidates.length > 0
      ? candidates.map(sb => {
          const isBound = currentTarget === `shelf:${sb.id}`;
          return `<button type="button" class="ri-picker-item${isBound ? ' is-bound' : ''}" onclick="${mode}SelectShelfBook('${idxKey}', '${esc(sb.id)}')">
            <div style="min-width:0;flex:1">
              <div class="ri-picker-name">${esc(sb.name || sb.id)}</div>
              <div class="ri-picker-meta">${esc(sb.author || '未知作者')} · 已有 ${esc(fmtCompactDur(sb.mergedSec ?? sb.localSec ?? 0, false))}</div>
            </div>
            <span class="chip sm ${isBound ? 'ok' : ''}">${isBound ? '当前绑定' : '选择'}</span>
          </button>`;
        }).join('')
      : '<div class="ri-picker-empty">书架中暂无相关书籍</div>';

    const isShelf = String(currentTarget || '').startsWith('shelf:');
    const isSkip = currentTarget === 'skip';
    let footBtns = `<button type="button" class="btn btn-soft btn-xs" onclick="${mode}SetSpecialTarget('${idxKey}', 'skip')">跳过此书</button>`;
    if (isShelf) {
      footBtns = `<button type="button" class="btn btn-soft btn-xs" onclick="${mode}SetSpecialTarget('${idxKey}', 'standalone')">转为独立历史</button>` + footBtns;
    } else if (isSkip) {
      footBtns = `<button type="button" class="btn btn-soft btn-xs" onclick="${mode}SetSpecialTarget('${idxKey}', 'standalone')">恢复为独立历史</button>`;
    }

    return `<div class="ri-picker-box">
      <div class="ri-picker-head">
        <span>选择书架书籍</span>
        <button type="button" class="btn btn-soft btn-xs" onclick="${mode}ClosePicker()">收起</button>
      </div>
      <div class="ri-picker-list">${listHtml}</div>
      <div class="ri-picker-foot">${footBtns}</div>
    </div>`;
  }

  function togglePreviewOptions() {
    RI.previewOptsExpanded = !RI.previewOptsExpanded;
    renderPreviewView();
  }

  function effectiveBookSec(bk, cutoffKey, includeExtra) {
    const daily = bk && bk.daily;
    const keys = daily ? Object.keys(daily) : [];
    if (!keys.length) {
      return Math.max(0, bk?.totalSec || 0);
    }
    let origDailySum = 0;
    let keptDailySum = 0;
    for (const d of keys) {
      const sec = Math.max(0, daily[d] || 0);
      origDailySum += sec;
      if (!cutoffKey || d < cutoffKey) {
        keptDailySum += sec;
      }
    }
    const origExtra = Math.max(0, (bk.totalSec || 0) - origDailySum);
    return keptDailySum + (includeExtra ? origExtra : 0);
  }
  function togglePreviewIncludeExtra() {
    if (!RI.previewData || !(RI.previewData.extraTotalSec > 0)) return;
    RI.previewOptions.includeExtra = !RI.previewOptions.includeExtra;
    renderPreviewView();
  }

  function togglePreviewUseCutoff() {
    RI.previewOptions.useCutoff = !RI.previewOptions.useCutoff;
    if (RI.previewOptions.useCutoff && !RI.previewOptions.cutoffDate) {
      RI.previewOptions.cutoffDate = todayIsoLocal();
    }
    renderPreviewView();
  }

  function onPreviewCutoffChange(val) {
    RI.previewOptions.cutoffDate = val || '';
    renderPreviewView();
  }

  function setPreviewBookTab(tab, idx) {
    RI.previewTab = tab;
    RI.previewShowAll = false;
    RI.previewOpenPickerKey = null;
    const ind = document.getElementById('riPvTabInd');
    if (ind) ind.style.transform = `translateX(${idx * 100}%)`;
    document.querySelectorAll('#riPvTabSeg button').forEach((b, i) => b.classList.toggle('active', i === idx));
    renderPreviewView();
  }

  function expandPreviewBooks() {
    RI.previewShowAll = true;
    renderPreviewView();
  }

  window.riPvTogglePicker = idxKey => {
    const k = String(idxKey);
    RI.previewOpenPickerKey = RI.previewOpenPickerKey === k ? null : k;
    renderPreviewView();
  };
  window.riPvClosePicker = () => {
    RI.previewOpenPickerKey = null;
    renderPreviewView();
  };
  window.riPvSelectShelfBook = (idxKey, shelfId) => {
    const sb = RI.previewShelfBooks.find(x => x.id === shelfId);
    if (!sb) return;
    for (const idx of parseIdxKey(idxKey)) {
      const bk = RI.previewBooks[idx];
      if (!bk) continue;
      bk.target = `shelf:${sb.id}`;
      bk.matchType = (sb.name || '').trim() === (bk.title || '').trim() ? 'exact' : 'manual';
      bk.matchedShelfId = sb.id;
      bk.matchedName = sb.name;
      bk.matchedBaseSec = sb.mergedSec ?? sb.localSec ?? 0;
    }
    RI.previewOpenPickerKey = null;
    renderPreviewView();
  };
  window.riPvSetSpecialTarget = (idxKey, target) => {
    for (const idx of parseIdxKey(idxKey)) {
      const bk = RI.previewBooks[idx];
      if (!bk) continue;
      bk.target = target;
      bk.matchType = target === 'skip' ? 'skip' : 'standalone';
    }
    RI.previewOpenPickerKey = null;
    renderPreviewView();
  };

  function mergeCandidateLists(existing, next) {
    const byID = new Map();
    for (const c of (existing || [])) {
      if (c && c.id) byID.set(c.id, { ...c });
    }
    for (const c of (next || [])) {
      if (!c || !c.id) continue;
      const prev = byID.get(c.id);
      if (!prev || (c.score || 0) > (prev.score || 0)) {
        byID.set(c.id, { ...c });
      }
    }
    return Array.from(byID.values())
      .sort((a, b) => (b.score || 0) - (a.score || 0) || (b.mergedSec ?? b.localSec ?? 0) - (a.mergedSec ?? a.localSec ?? 0))
      .slice(0, 6);
  }

  function renderPreviewView() {
    const data = RI.previewData;
    if (!data) return;

    const titleEl = document.getElementById('riPreviewTitle');
    if (titleEl) {
      const srcTitle = data.sourceName || data.sourceId;
      titleEl.textContent = RI.previewIsReimport ? `覆盖更新 · ${srcTitle}` : `导入预览 · ${srcTitle}`;
    }

    const cutoffKey = RI.previewOptions.useCutoff
      ? String(RI.previewOptions.cutoffDate || '').replace(/-/g, '')
      : '';
    let dailySum = 0;
    let daysCount = 0;
    for (const [d, sec] of Object.entries(data.daily || {})) {
      if (cutoffKey && d >= cutoffKey) continue;
      if (sec > 0) {
        dailySum += sec;
        daysCount++;
      }
    }
    const extraSec = RI.previewOptions.includeExtra ? (data.extraTotalSec || 0) : 0;
    const totalImportSec = dailySum + extraSec;

    const matchedMap = new Map();
    const matchedItems = [];
    const standaloneItems = [];
    const skippedItems = [];

    RI.previewBooks.forEach((bk, idx) => {
      const edCnt = Math.max(1, bk.editionCount || 1);
      const effSec = effectiveBookSec(bk, cutoffKey, !!RI.previewOptions.includeExtra);
      if (String(bk.target || '').startsWith('shelf:')) {
        let g = matchedMap.get(bk.target);
        if (!g) {
          g = {
            idxs: [idx],
            books: [bk],
            title: bk.title,
            author: bk.author || '',
            maxSec: effSec,
            totalSec: effSec,
            editionCount: edCnt,
            target: bk.target,
            matchType: bk.matchType || 'fuzzy',
            candidates: (bk.candidates || []).slice()
          };
          matchedMap.set(bk.target, g);
          matchedItems.push(g);
        } else {
          g.idxs.push(idx);
          g.books.push(bk);
          g.totalSec += effSec;
          g.editionCount += edCnt;
          g.candidates = mergeCandidateLists(g.candidates, bk.candidates);
          if (effSec > g.maxSec) {
            g.title = bk.title;
            g.author = bk.author || g.author;
            g.maxSec = effSec;
          } else if (!g.author && bk.author) {
            g.author = bk.author;
          }
          if (bk.matchType === 'manual') g.matchType = 'manual';
          else if (bk.matchType !== 'exact' && g.matchType === 'exact') g.matchType = bk.matchType || 'fuzzy';
        }
      } else if (bk.target === 'skip') {
        skippedItems.push({
          idxs: [idx],
          books: [bk],
          title: bk.title,
          author: bk.author || '',
          totalSec: effSec,
          editionCount: edCnt,
          target: 'skip',
          matchType: 'skip',
          candidates: bk.candidates || []
        });
      } else {
        standaloneItems.push({
          idxs: [idx],
          books: [bk],
          title: bk.title,
          author: bk.author || '',
          totalSec: effSec,
          editionCount: edCnt,
          target: 'standalone',
          matchType: 'standalone',
          candidates: bk.candidates || []
        });
      }
    });

    matchedItems.forEach(g => { g.key = g.idxs.join(','); });
    standaloneItems.forEach(g => { g.key = g.idxs.join(','); });
    skippedItems.forEach(g => { g.key = g.idxs.join(','); });

    const allGroups = [...matchedItems, ...standaloneItems, ...skippedItems];
    const activeBooksCount = matchedItems.length + standaloneItems.length;

    const setEl = (id, v) => { const el = document.getElementById(id); if (el) el.textContent = v; };
    setEl('riPvTotalDur', fmtCompactDur(totalImportSec, false));
    setEl('riPvDays', `${daysCount} 天`);
    setEl('riPvBooksCount', `${activeBooksCount} 本`);

    const optsBody = document.getElementById('riPvOptsBody');
    const optsChev = document.getElementById('riPvOptsChev');
    const optsSum = document.getElementById('riPvOptsSummary');
    if (optsBody) optsBody.style.display = RI.previewOptsExpanded ? 'block' : 'none';
    if (optsChev) optsChev.style.transform = RI.previewOptsExpanded ? 'rotate(180deg)' : '';
    if (optsSum) {
      const parts = [];
      if (RI.previewIsReimport) {
        parts.push(`覆盖更新（不叠加时长${RI.previewPreservedBindings > 0 ? `，已保留 ${RI.previewPreservedBindings} 条上次绑定` : ''}）`);
      }
      if ((data.extraTotalSec || 0) > 0 && !RI.previewOptions.includeExtra) parts.push('不含早期补差');
      if (RI.previewOptions.useCutoff && RI.previewOptions.cutoffDate) parts.push(`截断至 ${RI.previewOptions.cutoffDate}`);
      optsSum.textContent = parts.length > 0 ? parts.join(' · ') : '默认全部计入';
    }

    const extraRow = document.getElementById('riPvExtraRow');
    const extraSw = document.getElementById('riPvExtraSwitch');
    if (extraRow && extraSw) {
      if ((data.extraTotalSec || 0) > 0) {
        extraRow.style.display = 'flex';
        setEl('riPvExtraDesc', `${fmtCompactDur(data.extraTotalSec, false)} · 无按日明细的早期时长`);
        extraSw.classList.toggle('is-on', !!RI.previewOptions.includeExtra);
        extraSw.setAttribute('aria-checked', String(!!RI.previewOptions.includeExtra));
      } else {
        extraRow.style.display = 'none';
      }
    }

    const cutSw = document.getElementById('riPvCutoffSwitch');
    const cutWrap = document.getElementById('riPvCutoffDateWrap');
    const cutInput = document.getElementById('riPvCutoffDate');
    if (cutSw) {
      cutSw.classList.toggle('is-on', !!RI.previewOptions.useCutoff);
      cutSw.setAttribute('aria-checked', String(!!RI.previewOptions.useCutoff));
    }
    if (cutWrap) cutWrap.style.display = RI.previewOptions.useCutoff ? 'flex' : 'none';
    if (cutInput && RI.previewOptions.cutoffDate) cutInput.value = RI.previewOptions.cutoffDate;

    setEl('riPvTabMatched', `已匹配 (${matchedItems.length})`);
    setEl('riPvTabStandalone', `独立历史 (${standaloneItems.length})`);
    setEl('riPvTabAll', `全部 (${allGroups.length})`);

    const tabOrder = ['matched', 'standalone', 'all'];
    const tIdx = Math.max(0, tabOrder.indexOf(RI.previewTab));
    const ind = document.getElementById('riPvTabInd');
    if (ind) ind.style.transform = `translateX(${tIdx * 100}%)`;
    document.querySelectorAll('#riPvTabSeg button').forEach((b, i) => b.classList.toggle('active', i === tIdx));

    let pool = allGroups;
    if (RI.previewTab === 'matched') pool = matchedItems;
    else if (RI.previewTab === 'standalone') pool = standaloneItems;

    const limit = RI.previewShowAll ? pool.length : 5;
    const visible = pool.slice(0, limit);
    const hiddenCount = Math.max(0, pool.length - visible.length);

    const moreWrap = document.getElementById('riPvBooksMoreWrap');
    const moreBtn = document.getElementById('riPvBooksMoreBtn');
    if (moreWrap && moreBtn) {
      moreWrap.style.display = hiddenCount > 0 ? 'flex' : 'none';
      moreBtn.textContent = `展开其余 ${hiddenCount} 本`;
    }

    const listEl = document.getElementById('riPvBooksList');
    if (!listEl) return;
    if (!visible.length) {
      listEl.innerHTML = '<div class="empty" style="padding:12px">当前分组暂无书籍条目</div>';
      return;
    }

    const shelfByID = new Map(RI.previewShelfBooks.map(s => [s.id, s]));
    listEl.innerHTML = visible.map(g => {
      const isShelf = String(g.target || '').startsWith('shelf:');
      const isSkip = g.target === 'skip';
      const sb = isShelf ? shelfByID.get(g.target.slice(6)) : null;

      let statusChip = '';
      if (isSkip) {
        statusChip = '<span class="chip sm">已跳过</span>';
      } else if (isShelf) {
        if (g.matchType === 'exact') statusChip = '<span class="chip ok sm">精确匹配</span>';
        else if (g.matchType === 'manual') statusChip = '<span class="chip info sm">已绑定</span>';
        else statusChip = '<span class="chip warn sm">建议匹配</span>';
      } else if (RI.previewTab !== 'standalone') {
        statusChip = '<span class="chip sm">独立历史</span>';
      }

      const edChip = g.editionCount > 1 ? `<span class="chip info sm">含 ${g.editionCount} 版</span>` : '';
      const chipsHtml = statusChip + edChip;

      let metaHtml = '';
      let mergeHtml = '';
      if (isShelf && sb) {
        const metaParts = [g.author, g.editionCount > 1 ? `已汇总 ${g.editionCount} 个版本` : ''].filter(Boolean);
        if (metaParts.length > 0) {
          metaHtml = `<div class="ri-book-meta">${esc(metaParts.join(' · '))}</div>`;
        }
        mergeHtml = `<div class="ri-merge-box">
          <div class="ri-merge-target">→ 《${esc(sb.name)}》</div>
          <div class="ri-merge-math">${fmtMergeFormula(g.totalSec, sb.mergedSec ?? sb.localSec ?? 0)}</div>
        </div>`;
      } else if (isSkip) {
        const metaParts = [g.author, fmtCompactDur(g.totalSec, false)].filter(Boolean);
        metaHtml = metaParts.length > 0 ? `<div class="ri-book-meta">${esc(metaParts.join(' · '))}</div>` : '';
      } else {
        const metaParts = [
          g.author,
          fmtCompactDur(g.totalSec, false),
          g.editionCount > 1 ? `已汇总 ${g.editionCount} 版` : ''
        ].filter(Boolean);
        metaHtml = `<div class="ri-book-meta">${esc(metaParts.join(' · '))}</div>`;
      }

      let actionsHtml = '';
      if (isSkip) {
        actionsHtml = `<button type="button" class="btn btn-soft btn-xs" onclick="riPvSetSpecialTarget('${g.key}', 'standalone')">恢复</button>`;
      } else if (isShelf) {
        actionsHtml = `<button type="button" class="btn btn-soft btn-xs" onclick="riPvTogglePicker('${g.key}')">更改</button>`;
      } else {
        const hasCands = (g.candidates || []).length > 0;
        actionsHtml = `${hasCands ? `<button type="button" class="btn btn-soft btn-xs" onclick="riPvTogglePicker('${g.key}')">绑定书籍</button>` : ''}<button type="button" class="btn btn-soft btn-xs" onclick="riPvSetSpecialTarget('${g.key}', 'skip')">跳过</button>`;
      }

      const pickerHtml = RI.previewOpenPickerKey === g.key
        ? `<div>${buildInlinePickerHtml('riPv', g.key, g, g.target)}</div>`
        : '';

      return `<div class="ri-book-row${isSkip ? ' is-skip' : ''}">
        <div class="ri-book-top">
          <div style="min-width:0;flex:1">
            <div class="ri-book-title-row">
              <span class="ri-book-title">${esc(g.title)}</span>
              ${chipsHtml}
            </div>
            ${metaHtml}
          </div>
          <div class="ri-book-actions">${actionsHtml}</div>
        </div>
        ${mergeHtml}
        ${pickerHtml}
      </div>`;
    }).join('');
  }

  async function confirmReadingImportApply() {
    if (RI.busy || !RI.previewData) return;
    RI.busy = true;
    const btn = document.getElementById('riPvConfirmBtn');
    const oldText = btn ? btn.textContent : '';
    if (btn) {
      btn.disabled = true;
      btn.textContent = '写入中…';
    }
    try {
      const bindings = RI.previewBooks.map(b => ({
        sourceBookId: b.sourceBookId,
        target: b.target || 'standalone'
      }));
      const r = await fetch('/api/reading-import/apply', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          data: RI.previewData,
          includeExtra: !!RI.previewOptions.includeExtra,
          cutoffDate: RI.previewOptions.useCutoff ? (RI.previewOptions.cutoffDate || '') : '',
          bindings
        })
      });
      if (r.status === 401) { showAuthGate(); return; }
      const d = await r.json().catch(() => null);
      if (!r.ok || !d || !d.ok) {
        toast(d?.error || '导入失败', 'err');
        return;
      }
      if (d.status) {
        RI.status = d.status;
        S.readingImportStatus = d.status;
        applyStatusToEntries();
      }
      closeReadingImportModal();
      await Promise.all([loadReadingStats(true), refreshStatus()]);
      window.absorbMedalClaimBaseline?.();
      const suffix = d.pendingFlush ? '（开源阅读退出后写入本机）' : '';
      toast(`已合并「${d.sourceName}」${fmtReadingTime(d.importedSec)}${suffix}`, 'ok', 3200);
    } catch (e) {
      toast('导入失败: ' + e.message, 'err');
    } finally {
      RI.busy = false;
      if (btn) {
        btn.disabled = false;
        btn.textContent = oldText || '确认合并导入';
      }
    }
  }

  // ==================== REMATCH VIEW ====================
  function openRematchView(sourceId) {
    const src = (RI.status?.sources || []).find(s => s.sourceId === sourceId);
    if (!src) {
      openReadingImportView('platforms');
      return;
    }
    RI.rematchSourceId = src.sourceId;
    RI.rematchSourceName = src.sourceName || src.sourceId;
    const shelf = RI.status?.shelfBooks || [];
    RI.rematchDraft = (src.books || []).map((b, i) => {
      const origTarget = b.target || 'standalone';
      const m = origTarget === 'standalone' ? autoMatchShelfBook(b.title, b.author, shelf) : { shelfBook: null };
      const suggested = m.shelfBook;
      let target = origTarget;
      let matchType = b.matchType || 'standalone';
      if (suggested) {
        target = `shelf:${suggested.id}`;
        matchType = (suggested.name || '').trim() === (b.title || '').trim() ? 'exact' : 'manual';
      }
      return {
        ...b,
        origTarget,
        origIdx: i,
        suggestedShelfId: suggested ? suggested.id : '',
        target,
        matchType
      };
    });
    RI.rematchOpenPickerKey = null;
    openReadingImportView('rematch');
  }

  window.openReadingImportRematch = sourceId => {
    openRematchView(sourceId);
  };

  window.riRmTogglePicker = idxKey => {
    const k = String(idxKey);
    RI.rematchOpenPickerKey = RI.rematchOpenPickerKey === k ? null : k;
    renderRematchView();
  };
  window.riRmClosePicker = () => {
    RI.rematchOpenPickerKey = null;
    renderRematchView();
  };
  window.riRmSelectShelfBook = (idxKey, shelfId) => {
    const sb = (RI.status?.shelfBooks || []).find(x => x.id === shelfId);
    if (!sb) return;
    for (const idx of parseIdxKey(idxKey)) {
      const bk = RI.rematchDraft[idx];
      if (!bk) continue;
      bk.target = `shelf:${sb.id}`;
      bk.matchType = (sb.name || '').trim() === (bk.title || '').trim() ? 'exact' : 'manual';
    }
    RI.rematchOpenPickerKey = null;
    renderRematchView();
  };
  window.riRmSetSpecialTarget = (idxKey, target) => {
    for (const idx of parseIdxKey(idxKey)) {
      const bk = RI.rematchDraft[idx];
      if (!bk) continue;
      bk.target = target;
      bk.matchType = target === 'skip' ? 'skip' : 'standalone';
    }
    RI.rematchOpenPickerKey = null;
    renderRematchView();
  };

  function renderRematchView() {
    const shelf = RI.status?.shelfBooks || [];
    const shelfByID = new Map(shelf.map(s => [s.id, s]));
    const titleEl = document.getElementById('riRematchTitle');
    if (titleEl) titleEl.textContent = `关联新书 · ${RI.rematchSourceName}`;

    const items = [];
    RI.rematchDraft.forEach((bk, idx) => {
      if (bk.origTarget !== 'standalone' || !bk.suggestedShelfId) return;
      items.push({ bk, idxKey: String(idx) });
    });

    const bindCount = items.filter(({ bk }) => String(bk.target || '').startsWith('shelf:') && bk.target !== bk.origTarget).length;
    const saveBtn = document.getElementById('riRmSaveBtn');
    if (saveBtn && !RI.busy) {
      saveBtn.disabled = bindCount === 0;
      saveBtn.textContent = bindCount > 1 ? `一键关联 (${bindCount})` : '一键关联';
    }

    const listEl = document.getElementById('riRmBooksList');
    if (!listEl) return;
    if (!items.length) {
      listEl.innerHTML = '<div class="empty" style="padding:16px 10px">暂无可关联的新增书架书籍</div>';
      return;
    }

    listEl.innerHTML = items.map(({ bk, idxKey }) => {
      const isShelf = String(bk.target || '').startsWith('shelf:');
      const boundShelf = isShelf ? shelfByID.get(bk.target.slice(6)) : null;
      const edCnt = bk.editionCount || 1;
      const edChip = edCnt > 1 ? `<span class="chip info sm">含 ${edCnt} 版</span>` : '';

      const metaParts = [bk.author, isShelf ? '' : fmtCompactDur(bk.totalSec, false)].filter(Boolean);
      const metaHtml = metaParts.length > 0 ? `<div class="ri-book-meta">${esc(metaParts.join(' · '))}</div>` : '';

      let noteHtml = '';
      let actionsHtml = '';
      if (boundShelf) {
        noteHtml = `<div class="ri-merge-box">
          <div class="ri-merge-target">→ 《${esc(boundShelf.name)}》</div>
          <div class="ri-merge-math">${fmtMergeFormula(bk.totalSec, boundShelf.mergedSec ?? boundShelf.localSec ?? 0)}</div>
        </div>`;
        const canChange = (bk.candidates || []).length > 1;
        actionsHtml = `${canChange ? `<button type="button" class="btn btn-soft btn-xs" onclick="riRmTogglePicker('${idxKey}')">更改</button>` : ''}<button type="button" class="btn btn-soft btn-xs" onclick="riRmSetSpecialTarget('${idxKey}', 'standalone')">不关联</button>`;
      } else {
        noteHtml = '<div class="ri-book-meta">暂不关联</div>';
        actionsHtml = `<button type="button" class="btn btn-xs" onclick="riRmSelectShelfBook('${idxKey}', '${esc(bk.suggestedShelfId)}')">关联</button>`;
      }

      const pickerHtml = RI.rematchOpenPickerKey === idxKey
        ? `<div>${buildInlinePickerHtml('riRm', idxKey, bk, bk.target)}</div>`
        : '';

      return `<div class="ri-book-row${boundShelf ? '' : ' is-skip'}">
        <div class="ri-book-top">
          <div style="min-width:0;flex:1">
            <div class="ri-book-title-row">
              <span class="ri-book-title">${esc(bk.title)}</span>
              ${edChip}
            </div>
            ${metaHtml}
          </div>
          <div class="ri-book-actions">${actionsHtml}</div>
        </div>
        ${noteHtml}
        ${pickerHtml}
      </div>`;
    }).join('');
  }

  async function saveReadingImportRematch() {
    if (RI.busy || !RI.rematchSourceId) return;
    const changed = RI.rematchDraft.filter(b => b.target !== b.origTarget);
    if (!changed.length) {
      closeReadingImportModal();
      return;
    }

    RI.busy = true;
    const btn = document.getElementById('riRmSaveBtn');
    const oldText = btn ? btn.textContent : '';
    if (btn) {
      btn.disabled = true;
      btn.textContent = '关联中…';
    }
    try {
      const bindings = RI.rematchDraft.map(b => ({
        sourceBookId: b.sourceBookId,
        target: b.target || 'standalone'
      }));
      const r = await fetch('/api/reading-import/rematch', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ sourceId: RI.rematchSourceId, bindings })
      });
      if (r.status === 401) { showAuthGate(); return; }
      const d = await r.json().catch(() => null);
      if (!r.ok || !d || !d.ok) {
        toast(d?.error || '关联失败', 'err');
        return;
      }
      if (d.status) {
        RI.status = d.status;
        S.readingImportStatus = d.status;
        applyStatusToEntries();
      }
      closeReadingImportModal();
      await Promise.all([loadReadingStats(true), refreshStatus()]);
      window.absorbMedalClaimBaseline?.();
      toast(`已关联 ${d.changedCount} 本书籍`, 'ok', 2800);
    } catch (e) {
      toast('关联失败: ' + e.message, 'err');
    } finally {
      RI.busy = false;
      if (btn) {
        btn.disabled = false;
        btn.textContent = oldText || '一键关联';
      }
    }
  }

  // ==================== SOURCE BOOKS VIEW ====================
  function openReadingSourceBooks(sourceId) {
    const src = (RI.status?.sources || []).find(s => s.sourceId === sourceId);
    if (!src) {
      openReadingImportView('platforms');
      return;
    }
    RI.booksSourceId = src.sourceId;
    const hasMissing = (src.books || []).some(b => !b.target || b.target === 'standalone');
    RI.booksTab = hasMissing ? 'missing' : 'bound';
    openReadingImportView('books');
  }

  function setReadingSourceBooksTab(tab, idx) {
    RI.booksTab = tab;
    const ind = document.getElementById('riBkTabInd');
    if (ind) ind.style.transform = `translateX(${idx * 100}%)`;
    document.querySelectorAll('#riBkTabSeg button').forEach((b, i) => b.classList.toggle('active', i === idx));
    renderSourceBooksView();
  }

  function copyReadingSourceBookTitle(idx) {
    const bk = RI.booksVisibleList[idx];
    if (!bk || !bk.title) return;
    copyWithFeedback(bk.title, `已复制《${bk.title}》`);
  }

  function renderSourceBooksView() {
    const src = (RI.status?.sources || []).find(s => s.sourceId === RI.booksSourceId);
    if (!src) {
      openReadingImportView('platforms');
      return;
    }
    const titleEl = document.getElementById('riBooksTitle');
    if (titleEl) titleEl.textContent = `${src.sourceName || src.sourceId} · 书单`;

    const allBooks = (src.books || []).slice().sort((a, b) => {
      const diff = (b.totalSec || 0) - (a.totalSec || 0);
      if (diff !== 0) return diff;
      return String(a.title || '').localeCompare(String(b.title || ''), 'zh-Hans-CN');
    });
    const missing = allBooks.filter(b => !b.target || b.target === 'standalone');
    const bound = allBooks.filter(b => String(b.target || '').startsWith('shelf:'));

    const missingBtn = document.getElementById('riBkTabMissing');
    const boundBtn = document.getElementById('riBkTabBound');
    if (missingBtn) missingBtn.textContent = `未在书架 (${missing.length})`;
    if (boundBtn) boundBtn.textContent = `已绑定 (${bound.length})`;

    const tIdx = RI.booksTab === 'bound' ? 1 : 0;
    const ind = document.getElementById('riBkTabInd');
    if (ind) ind.style.transform = `translateX(${tIdx * 100}%)`;
    document.querySelectorAll('#riBkTabSeg button').forEach((b, i) => b.classList.toggle('active', i === tIdx));

    const pool = RI.booksTab === 'bound' ? bound : missing;
    RI.booksVisibleList = pool;

    const listEl = document.getElementById('riBkList');
    if (!listEl) return;
    if (!pool.length) {
      listEl.innerHTML = `<div class="empty" style="padding:16px 10px">${RI.booksTab === 'bound' ? '暂无已绑定书籍' : '已全部加入书架'}</div>`;
      return;
    }

    const shelfByID = new Map((RI.status?.shelfBooks || []).map(s => [s.id, s]));
    listEl.innerHTML = pool.map((bk, idx) => {
      const metaParts = [bk.author, fmtCompactDur(bk.totalSec, false)].filter(Boolean);
      const metaHtml = metaParts.length > 0 ? `<div class="ri-book-meta">${esc(metaParts.join(' · '))}</div>` : '';
      let extraLine = '';
      let actionHtml = '';
      if (RI.booksTab === 'missing') {
        actionHtml = `<button type="button" class="btn btn-soft btn-xs" onclick="copyReadingSourceBookTitle(${idx})">复制书名</button>`;
      } else {
        const boundShelf = shelfByID.get(String(bk.target || '').slice(6));
        if (boundShelf && (boundShelf.name || '').trim() !== (bk.title || '').trim()) {
          extraLine = `<div class="ri-book-meta">→ 《${esc(boundShelf.name)}》</div>`;
        }
      }
      return `<div class="ri-book-row">
        <div class="ri-book-top">
          <div style="min-width:0;flex:1">
            <div class="ri-book-title">${esc(bk.title)}</div>
            ${metaHtml}
            ${extraLine}
          </div>
          ${actionHtml ? `<div class="ri-book-actions">${actionHtml}</div>` : ''}
        </div>
      </div>`;
    }).join('');
  }

  function confirmRemoveReadingSource(sourceId, sourceName) {
    if (RI.busy) return;
    openConfirm(
      '移除外部导入来源',
      `确定移除「${sourceName}」的导入记录吗？操作前会自动创建快照备份，本机及导入后新增的阅读时长不受影响。`,
      '移除',
      true,
      async () => {
        RI.busy = true;
        renderPlatformsView();
        try {
          const r = await fetch('/api/reading-import/remove', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ sourceId })
          });
          if (r.status === 401) { showAuthGate(); return; }
          const d = await r.json().catch(() => null);
          if (!r.ok || !d || !d.ok) {
            toast(d?.error || '移除失败', 'err');
            return;
          }
          if (d.status) {
            RI.status = d.status;
            S.readingImportStatus = d.status;
            applyStatusToEntries();
          }
          renderPlatformsView();
          await Promise.all([loadReadingStats(true), refreshStatus()]);
          window.absorbMedalClaimBaseline?.();
          toast(`已移除「${sourceName}」导入记录`, 'ok');
        } catch (e) {
          toast('移除失败: ' + e.message, 'err');
        } finally {
          RI.busy = false;
          if (isModalOpen() && RI.view === 'platforms') renderPlatformsView();
        }
      }
    );
  }

  function confirmRollbackReadingBackup(backupId, summary) {
    if (RI.busy) return;
    if (RI.status?.legadoRunning) {
      toast('开源阅读正在运行中，请先退出开源阅读后再回滚', 'warn', 3600);
      return;
    }
    openConfirm(
      '回滚阅读记录快照',
      `确定还原至「${summary}」吗？回滚前会再自动保存当前状态，快照之后新增的本机阅读时长请改用「移除」保留。`,
      '确认回滚',
      true,
      async () => {
        RI.busy = true;
        renderPlatformsView();
        try {
          const r = await fetch('/api/reading-import/rollback', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ backupId })
          });
          if (r.status === 401) { showAuthGate(); return; }
          const d = await r.json().catch(() => null);
          if (!r.ok || !d || !d.ok) {
            toast(d?.error || '回滚失败', 'err', 3800);
            return;
          }
          if (d.status) {
            RI.status = d.status;
            S.readingImportStatus = d.status;
            applyStatusToEntries();
          }
          renderPlatformsView();
          await Promise.all([loadReadingStats(true), refreshStatus()]);
          window.absorbMedalClaimBaseline?.();
          toast('已回滚至所选快照', 'ok', 2800);
        } catch (e) {
          toast('回滚失败: ' + e.message, 'err');
        } finally {
          RI.busy = false;
          if (isModalOpen() && RI.view === 'platforms') renderPlatformsView();
        }
      }
    );
  }

  function confirmDeleteReadingBackup(backupId, summary) {
    if (RI.busy) return;
    openConfirm(
      '删除历史快照',
      `确定永久删除快照「${summary}」吗？删除后不会影响当前阅读数据，但无法再通过该快照回滚。`,
      '删除',
      true,
      async () => {
        RI.busy = true;
        renderPlatformsView();
        try {
          const r = await fetch('/api/reading-import/delete-backup', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ backupId })
          });
          if (r.status === 401) { showAuthGate(); return; }
          const d = await r.json().catch(() => null);
          if (!r.ok || !d || !d.ok) {
            toast(d?.error || '删除失败', 'err');
            return;
          }
          if (d.status) {
            RI.status = d.status;
            S.readingImportStatus = d.status;
            applyStatusToEntries();
          }
          renderPlatformsView();
          toast('已删除历史快照', 'ok');
        } catch (e) {
          toast('删除失败: ' + e.message, 'err');
        } finally {
          RI.busy = false;
          if (isModalOpen() && RI.view === 'platforms') renderPlatformsView();
        }
      }
    );
  }

  async function exportReadingImportJSON() {
    if (RI.busy) return;
    const btn = document.getElementById('riExportJsonBtn');
    const oldText = btn ? btn.textContent : '';
    if (btn) {
      btn.disabled = true;
      btn.textContent = '导出中…';
    }
    try {
      const r = await fetch('/api/reading-import/export', { cache: 'no-store' });
      if (r.status === 401) { showAuthGate(); return; }
      if (!r.ok) {
        const d = await r.json().catch(() => null);
        toast(d?.error || '导出失败', 'err');
        return;
      }
      const blob = await r.blob();
      const disp = r.headers.get('Content-Disposition') || '';
      const m = disp.match(/filename="?([^";]+)"?/i);
      const filename = (m && m[1]) ? m[1] : `legadobox-reading-${todayIsoLocal().replace(/-/g, '')}.json`;
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = filename;
      document.body.appendChild(a);
      a.click();
      document.body.removeChild(a);
      setTimeout(() => URL.revokeObjectURL(url), 1000);
      toast('已导出阅读数据 JSON', 'ok');
    } catch (e) {
      toast('导出失败: ' + e.message, 'err');
    } finally {
      if (btn) {
        btn.disabled = false;
        btn.textContent = oldText || '导出 JSON';
      }
    }
  }

  // Expose public handlers to global scope for inline HTML bindings & app.js hooks
  window.loadReadingImportStatus = loadReadingImportStatus;
  window.openReadingImportModal = openReadingImportModal;
  window.closeReadingImportModal = closeReadingImportModal;
  window.openPrimaryRematchModal = openPrimaryRematchModal;
  window.openReadingImportView = openReadingImportView;
  window.stepBackReadingImport = stepBackReadingImport;
  window.toggleReadingImportBackups = toggleReadingImportBackups;
  window.toggleReadingPromptExpand = toggleReadingPromptExpand;
  window.copyReadingWereadPrompt = copyReadingWereadPrompt;
  window.toggleReadingSkillHint = toggleReadingSkillHint;
  window.toggleReadingGenericSchema = toggleReadingGenericSchema;
  window.copyReadingGenericTemplate = copyReadingGenericTemplate;
  window.setReadingInputTab = setReadingInputTab;
  window.handleReadingJsonFile = handleReadingJsonFile;
  window.handleKOReaderFile = handleKOReaderFile;
  window.submitKOReaderLocalPreview = submitKOReaderLocalPreview;
  window.submitKOReaderFilePreview = submitKOReaderFilePreview;
  window.toggleKindleCsvHint = toggleKindleCsvHint;
  window.handleKindleCsvFile = handleKindleCsvFile;
  window.submitKindleCsvPreview = submitKindleCsvPreview;
  window.togglePreviewOptions = togglePreviewOptions;
  window.submitReadingImportPreview = submitReadingImportPreview;
  window.backFromReadingImportPreview = backFromReadingImportPreview;
  window.togglePreviewIncludeExtra = togglePreviewIncludeExtra;
  window.togglePreviewUseCutoff = togglePreviewUseCutoff;
  window.onPreviewCutoffChange = onPreviewCutoffChange;
  window.setPreviewBookTab = setPreviewBookTab;
  window.expandPreviewBooks = expandPreviewBooks;
  window.confirmReadingImportApply = confirmReadingImportApply;
  window.saveReadingImportRematch = saveReadingImportRematch;
  window.openReadingSourceBooks = openReadingSourceBooks;
  window.setReadingSourceBooksTab = setReadingSourceBooksTab;
  window.copyReadingSourceBookTitle = copyReadingSourceBookTitle;
  window.confirmRemoveReadingSource = confirmRemoveReadingSource;
  window.confirmRollbackReadingBackup = confirmRollbackReadingBackup;
  window.confirmDeleteReadingBackup = confirmDeleteReadingBackup;
  window.exportReadingImportJSON = exportReadingImportJSON;
})();
