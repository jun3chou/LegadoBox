// Top & Dock controls
const statusRightBtn = $('statusRight');
if (statusRightBtn) {
  statusRightBtn.addEventListener('click', (e) => {
    if (suppressGestureClick && e.detail) return;
    e.stopPropagation();
    touchActivity();
    state.statusMode = state.statusMode === 'chapter' ? 'book' : 'chapter';
    try { localStorage.setItem('rb_status_mode', state.statusMode); } catch (_) {}
    updateStatusStrip();
  });
}

function currentProgressSnapshot() {
  return readingPosition || measureProgress();
}

function measureProgress() {
  const pos = computeCurrentPosition();
  const finished = atBookEnd();
  return {
    chapter: currentChapterKey(),
    chapterIndex: state.chapterIndex,
    offset: pos.offset || 0,
    context: pos.context || '',
    finished
  };
}

function computeWeightedPercentForProgress(p) {
  if (!p) return 0;
  if (p.finished) return 100;
  const totalCh = Math.max(1, state.chapters.length);
  const chapIdx = Math.max(0, Math.min(totalCh - 1, Number(p.chapterIndex || 0)));
  const curW = chapterWeight(state.chapters[chapIdx]);
  let hasAllWeights = curW > 0;
  let totalWeight = 0;
  let beforeWeight = 0;
  if (hasAllWeights) {
    for (let i = 0; i < state.chapters.length; i++) {
      const w = chapterWeight(state.chapters[i]);
      if (w <= 0) { hasAllWeights = false; break; }
      totalWeight += w;
      if (i < chapIdx) beforeWeight += w;
    }
  }
  if (hasAllWeights && totalWeight > 0) {
    const ratio = Math.max(0, Math.min(1, Number(p.offset || 0) / curW));
    return Math.max(0, Math.min(100, Math.round(((beforeWeight + curW * ratio) / totalWeight) * 100)));
  }
  return Math.max(0, Math.min(100, Math.round((chapIdx / totalCh) * 100)));
}

function missingTxtPart(index) {
  return state.txtParts && index >= state.chapters.length;
}

function formatProgressSummary(p) {
  if (!p) return '未知位置';
  const chapIdx = Number(p.chapterIndex || 0);
  if (missingTxtPart(chapIdx)) return `第 ${chapIdx + 1} 章 · 超出当前 TXT 分段范围`;
  if (state.txtParts) return `第 ${chapIdx + 1}/${state.chapters.length} 部分 · ${computeWeightedPercentForProgress(p)}%`;
  const ch = state.chapters[chapIdx];
  const title = (ch && ch.title) ? ch.title : `第 ${chapIdx + 1} 章`;
  const total = state.chapters.length || 1;
  const pct = computeWeightedPercentForProgress(p);
  return `${title} · 第 ${chapIdx + 1}/${total} 章 · ${pct}%`;
}

function detectLargeBackwardJump(cur, ref) {
  if (!cur || !ref) return false;
  if (missingTxtPart(ref.chapterIndex)) return true;
  const curIdx = Number(cur.chapterIndex || 0);
  const refIdx = Number(ref.chapterIndex || 0);
  if (refIdx < curIdx) return false;
  if (refIdx - curIdx >= 2) return true;
  const curOff = Number(cur.offset || 0);
  const refOff = Number(ref.offset || 0);
  if (refIdx - curIdx === 1) {
    const prevLen = chapterWeight(state.chapters[curIdx]) || 0;
    const rollback = (prevLen > 0 ? Math.max(0, prevLen - curOff) : 3000) + refOff;
    return rollback >= 3000;
  }
  return (refOff - curOff) >= 9000;
}

function openBackJumpModal(mode, cur, ref) {
  state.pendingBackJumpAction = { mode, cur, ref };
  const descEl = $('backJumpDesc');
  const curMetaEl = $('backJumpCurMeta');
  const refMetaEl = $('backJumpRefMeta');
  const localOnlyEl = $('backJumpLocalOnlyMeta');
  const restoreTitleEl = $('backJumpRestoreTitle');
  if (descEl) {
    descEl.textContent = mode === 'exit'
      ? '你当前位置明显早于上次已同步进度，退出前是否用它覆盖双端？'
      : '你当前位置明显早于上次已同步进度，是否确认将双端都同步回这里？';
  }
  if (curMetaEl) curMetaEl.textContent = formatProgressSummary(cur);
  if (refMetaEl) refMetaEl.textContent = formatProgressSummary(ref);
  $('backJumpRestoreBtn').disabled = missingTxtPart(ref.chapterIndex);
  if (localOnlyEl) localOnlyEl.textContent = mode === 'exit' ? '保留当前浏览位置并退出，暂不覆盖 Kindle' : '取消本次同步，仅保留本地位置';
  if (restoreTitleEl) restoreTitleEl.textContent = '回到上次位置';
  if (state.hudOpen) setHud(false);
  openSheet('backJumpModal');
}

function executeCloseReader(skipSync) {
  flushProgressNow();
  if (bridge && bridge.recordReadingSeconds && state.activeSeconds > 0) {
    bridge.recordReadingSeconds(state.activeSeconds);
    state.activeSeconds = 0;
  }
  if (bridge && bridge.closeReaderWithOptions) {
    bridge.closeReaderWithOptions(!!skipSync);
  } else if (bridge && bridge.closeReader) {
    bridge.closeReader();
  }
}

function executeSyncNow() {
  flushProgressNow();
  if (state.hudOpen) setHud(false);
  if (bridge && bridge.recordReadingSeconds && state.activeSeconds > 0) {
    bridge.recordReadingSeconds(state.activeSeconds);
    state.bookReadingSec += state.activeSeconds;
    state.phoneReadingSec += state.activeSeconds;
    state.activeSeconds = 0;
  }
  if (bridge && bridge.syncNow) {
    setSyncStatus('syncing');
    showToast('正在同步…');
    bridge.syncNow('');
  }
}

$('backBtn').onclick = () => {
  const cur = currentProgressSnapshot();
  if (state.online && state.progressTouched && detectLargeBackwardJump(cur, state.syncedAnchor)) {
    openBackJumpModal('exit', cur, state.syncedAnchor);
    return;
  }
  executeCloseReader(false);
};

function triggerSyncNow() {
  const cur = currentProgressSnapshot();
  if (state.online && detectLargeBackwardJump(cur, state.syncedAnchor)) {
    openBackJumpModal('sync', cur, state.syncedAnchor);
    return;
  }
  executeSyncNow();
}
const isBookmark = a => !a.deleted && a.kind === 'bookmark';

// The native stream has paragraph separators and may include a title hidden
// by the WebView. Match non-space characters even in repeated paragraphs.
function bookmarkStream() {
  if (bookmarkSource) return bookmarkSource;
  const chapter = chapterCache.get(state.chapterIndex);
  const text = (chapter && bridge.bookmarkText?.(chapter.html, !!chapter.isEpub)) || state.plainText;
  const base = text.replace(/\s/g, '').indexOf(state.normText);
  bookmarkSource = { text, base };
  return bookmarkSource;
}

function bookmarkOffset(a) {
  if (!a.start) return 0;
  const { text, base } = bookmarkStream();
  const pos = utf8ByteOffsetToCharIndex(text, a.start);
  if (base >= 0) {
    const n = text.slice(0, pos).replace(/\s/g, '').length - base;
    return n < 0 ? 0 : state.normToPlain[n] ?? Math.max(0, state.plainText.length - 1);
  }
  const needle = (a.quote || a.after || text.slice(pos, pos + 20)).replace(/\s/g, '');
  const match = findClosestNormPlainIndex(needle, pos);
  return match >= 0 ? match : Math.min(pos, Math.max(0, state.plainText.length - 1));
}

function pointAnchor(chapter, text, pos) {
  let end = pos;
  while (end < text.length) {
    const next = end + (text.codePointAt(end) > 65535 ? 2 : 1);
    if (utf8ByteLen(text.slice(pos, next), next - pos) > 96) break;
    end = next;
  }
  const quote = text.slice(pos, end);
  if (!quote) return null;
  return { chapter, start: utf8ByteLen(text, pos), quote,
    before: text.slice(Math.max(0, pos - 48), pos).replace(/^[\uDC00-\uDFFF]/, ''),
    after: text.slice(end, end + 48).replace(/[\uD800-\uDBFF]$/, ''),
    uniqueQuote: text.indexOf(quote) === text.lastIndexOf(quote) };
}

function newBookmark() {
  const chapter = state.chapterIndex;
  const scroll = state.settings.pageMode === 'scroll';
  if (scroll ? !$('viewport').scrollTop : !state.pageIndex) {
    return pointAnchor(chapter, bookmarkStream().text, 0);
  }
  const { charOffset, context } = visibleSnippetAt(state.pageIndex, 0);
  if (!context || !charOffset) return null;
  const { text, base } = bookmarkStream();
  let pos = 0;
  if (base >= 0) {
    let remaining = base + state.plainText.slice(0, charOffset).replace(/\s/g, '').length;
    while (pos < text.length) {
      if (!/\s/.test(text[pos]) && remaining-- === 0) break;
      pos++;
    }
  } else {
    pos = findClosestIndex(text, context, charOffset);
    if (pos < 0) pos = charOffset;
  }
  return pointAnchor(chapter, text, pos);
}

function pageBookmarks(page = state.pageIndex) {
  const scroll = state.settings.pageMode === 'scroll';
  const vp = $('viewport');
  if (bookmarkLayout !== curlLayout || bookmarkList !== state.annotations) {
    bookmarkLayout = curlLayout;
    bookmarkList = state.annotations;
    bookmarkPoints = [];
    for (const a of state.annotations) {
      if (!isBookmark(a) || resolveAnnotationChapterIndex(a) !== state.chapterIndex) continue;
      let at = 0, bottom = 0;
      if (a.start) {
        const i = bookmarkOffset(a);
        const group = tocGroups?.[state.chapterIndex];
        if (group?.length > 1 || (txtToc && group?.[0]?.paragraph)) {
          let number = Math.max(0, group[0].number - 1);
          for (const row of group) {
            if (row.start > i) break;
            number = row.number;
          }
          bookmarkTocRows.set(a, number);
        }
        const range = resolveRangeFromOffsets(i, i + 1);
        const rect = range && firstNonZeroRect(range.getClientRects());
        if (!rect) continue;
        if (scroll) {
          at = rect.top - vp.getBoundingClientRect().top + vp.scrollTop;
          bottom = at + rect.height;
        } else {
          at = Math.floor(Math.max(0, rect.left - $('stage').getBoundingClientRect().left + 4) / state.pageStep);
        }
      }
      bookmarkPoints.push({ a, at, bottom });
    }
  }
  if (!scroll) return bookmarkPoints.filter(point => point.at === page);
  const top = vp.scrollTop;
  return bookmarkPoints.filter(({ at, bottom }) => bottom >= top && at < top + vp.clientHeight);
}

function renderBookmark(previewToggle = false, page = state.pageIndex) {
  const marked = pageBookmarks(page).length > 0;
  $('pageBookmark').hidden = previewToggle ? marked : !marked;
}

function writeBookmarks(changes) {
  try {
    const updated = JSON.parse(bridge.updateBookmarks(JSON.stringify(changes)));
    if (!Array.isArray(updated)) return false;
    state.annotations = updated;
    curlLayout++;
    markSyncPendingIfOnline();
    return true;
  } catch (_) { return false; }
}

function migrateBookmarks(init) {
  const key = 'rb_marks:' + JSON.stringify([init.deviceId || '', init.bookId]);
  try {
    const old = JSON.parse(localStorage.getItem(key));
    if (!Array.isArray(old)) return;
    const chapters = [...new Set(old)].filter(i => Number.isInteger(i) && state.chapters[i]);
    if (chapters.length && writeBookmarks(chapters.map(chapter => ({ chapter, start: 0 })))) {
      localStorage.removeItem(key);
    }
  } catch (_) { /* Leave the chapter list intact for a later retry. */ }
}

function toggleBookmark() {
  const points = pageBookmarks();
  if (points.length) {
    writeBookmarks(points.map(({ a }) => ({ chapter: state.chapterIndex, start: a.start, remove: a.id })));
  } else {
    const point = newBookmark();
    if (point) writeBookmarks([point]);
  }
  renderBookmark();
}
$('quickSyncBtn').onclick = triggerSyncNow;
// Native callbacks
window.onBoxReaderVolumeKey = (dir) => {
  if (state.hudOpen || state.pendingSel || document.querySelector('.rb-sheet-backdrop.is-open')
      || isEditableTarget(document.activeElement) || getContentSelectionKey()) return;
  turnPage(dir === 'prev' ? -1 : 1);
};
window.onBoxReaderBack = () => {
  if (background.cancelCrop()) return;
  if (nativeCurlActive) { cancelNativeCurlIfActive(); return; }
  if (isSheetOpen('lookupSheet')) { closeSheet('lookupSheet'); return; }
  if (isSheetOpen('backJumpModal')) { state.pendingBackJumpAction = null; closeSheet('backJumpModal'); return; }
  if (isSheetOpen('conflictModal')) { closeSheet('conflictModal'); return; }
  if (isSheetOpen('footnoteSheet')) { closeSheet('footnoteSheet'); return; }
  if (isSheetOpen('fontSheet')) { closeSheet('fontSheet'); return; }
  if (isSheetOpen('moreSheet') && ($('motionSheet').classList.contains('is-active') || $('footerCustomSheet').classList.contains('is-active'))) {
    showOptionsPage('readingOptions'); return;
  }
  if (isSheetOpen('moreSheet')) { closeSheet('moreSheet'); return; }
  if (isSheetOpen('drawerSheet')) { closeSheet('drawerSheet'); return; }
  if (isSheetOpen('noteModal')) { closeSheet('noteModal'); return; }
  if (hasActiveSelection()) { dismissActiveSelection(false); return; }
  if (state.hudOpen && state.hudPanelOpen) {
    openHudPanel(state.hudPanelOpen === 'background' ? 'appearance' : (state.hudPanelOpen === 'typography-advanced' ? 'typography' : null));
    return;
  }
  if (state.hudOpen) { setHud(false); return; }
  $('backBtn').click();
};
window.onBoxReaderFlush = () => {
  cancelNativeCurlIfActive();
  flushProgressNow();
  if (bridge && bridge.recordReadingSeconds && state.activeSeconds > 0) {
    bridge.recordReadingSeconds(state.activeSeconds);
    state.bookReadingSec += state.activeSeconds;
    state.phoneReadingSec += state.activeSeconds;
    state.activeSeconds = 0;
  }
};
window.onBoxReaderFontsLoaded = (fonts) => {
  renderFontList(fonts);
};
window.onBoxReaderSearchResults = (query, results) => {
  if (String(query || '').trim() !== String(state.searchQuery || '').trim()) return;
  if (isSheetOpen('lookupSheet') && lookupSearchMode) {
    renderLookupSearchHits(query, results);
    return;
  }
  if (state.drawerTab !== 'toc' || !isSheetOpen('drawerSheet')) return;
  state.searchLoading = false;
  state.searchResults = Array.isArray(results) ? results : [];
  renderDrawerList();
};
window.onBoxReaderLookupResult = (reqId, res) => {
  if (reqId !== lookupReqSeq) return;
  renderLookupDictResult(res);
};
window.onBoxReaderSystemThemeChanged = (isDark) => {
  const next = !!isDark;
  if (state.systemDark !== next) {
    state.systemDark = next;
    if (state.settings.followSystemDark) applySettingsToDom();
  }
};
window.onBoxReaderOnlineChanged = (online) => {
  state.online = !!online;
  if (state.online) {
    if (state.syncStatus === 'offline' || state.syncStatus === 'error') {
      state.lastSyncError = '';
      setSyncStatus(state.progressTouched ? 'pending' : 'online');
    }
  } else {
    state.lastSyncError = '';
    setSyncStatus('offline');
  }
  updateStatusStrip();
};
window.onBoxReaderFontReady = (name, ok) => {
  if (ok) {
    state.settings.fontFamily = name;
    for (const f of state.fonts) if (f.name === name) f.downloaded = true;
    persistSettings();
    renderFontList();
    relayoutAfterFontChange(name);
    showToast('字体已下载并应用', 'ok');
  } else {
    showToast('字体下载失败', 'err');
  }
};
// A native position has no reliable edit time. Compare unrounded locations
// within the bound book, even if two percentages happen to look identical.
function compareLocations(a, b) {
  return Number(!!a.finished) - Number(!!b.finished)
    || a.chapterIndex - b.chapterIndex || a.offset - b.offset;
}

function conflictPart(tag, name, text) {
  const el = document.createElement(tag);
  el.className = name;
  el.textContent = text;
  return el;
}

function showReaderConflict(c) {
  const modal = $('conflictModal');
  const cards = modal.querySelector('.rb-conflict-cards');
  const positions = c.options.every(v => v.progress && Number.isFinite(v.bookPct) && Number.isInteger(v.progress.chapterIndex)
    && v.progress.chapterIndex >= 0 && Number.isFinite(v.progress.offset));
  modal.querySelector('.rb-sheet-head strong').textContent = c.title;
  modal.querySelector('.rb-conflict-desc').textContent = positions
    ? '选择要保留的进度，时长和笔记不受影响。'
    : '其他记录独立同步，稍后处理会保留各版本。';
  cards.replaceChildren();
  for (const version of c.options) {
    const button = document.createElement('button');
    button.type = 'button';
    button.className = 'rb-conflict-card';
    const top = conflictPart('div', 'rb-conflict-top', '');
    top.appendChild(conflictPart('strong', '', version.source));
    button.appendChild(top);
    if (positions) {
      const p = version.progress;
      const chapter = state.chapters[p.chapterIndex];
      const ahead = c.options.length > 1 && c.options.every(other =>
        other === version || compareLocations(p, other.progress) > 0);
      if (ahead) {
        button.classList.add('is-ahead');
        top.appendChild(conflictPart('span', 'rb-conflict-tag', '读得更远'));
      }
      const summary = p.finished ? '已读完' : '全书 ' + version.bookPct + '%';
      top.appendChild(conflictPart('span', 'rb-conflict-percent', summary));
      const title = chapter?.title || version.chapterTitle || ('第 ' + (p.chapterIndex + 1) + ' 章');
      const meta = !p.finished && version.chapterPct >= 0
        ? title + ' · 本章 ' + version.chapterPct + '%' : title;
      button.appendChild(conflictPart('span', 'rb-conflict-meta', meta));
      const excerpt = (p.context || '').replace(/\s+/g, ' ').trim();
      if (excerpt) button.appendChild(conflictPart('span', 'rb-conflict-quote', excerpt));
      else if (!p.finished && p.offset === 0)
        button.appendChild(conflictPart('span', 'rb-conflict-quote', '章首 · 缺少定位原文'));
    } else {
      button.appendChild(conflictPart('span', 'rb-conflict-meta rb-conflict-note', version.text));
    }
    button.onclick = () => {
      closeSheet('conflictModal');
      setSyncStatus('syncing');
      bridge && bridge.syncNow(version.action);
    };
    cards.appendChild(button);
  }
  openSheet('conflictModal');
}

window.onBoxReaderSyncStart = () => setSyncStatus('syncing');
window.onBoxReaderSyncResult = (res) => {
  if (!res) return;
  if (res.reloadTxt) {
    clearTimeout(saveTimer);
    state.progressTouched = false;
    location.reload();
    return;
  }
  if (typeof res.online === 'boolean') {
    state.online = res.online;
  }
  if (typeof res.bookReadingSec === 'number' && res.bookReadingSec >= 0) {
    state.bookReadingSec = res.bookReadingSec;
  }
  if (typeof res.readingSecIsTotal === 'boolean') {
    state.readingSecIsTotal = res.readingSecIsTotal;
  }
  if (typeof res.phoneReadingSec === 'number' && res.phoneReadingSec >= 0) {
    state.phoneReadingSec = res.phoneReadingSec;
  } else if (!state.readingSecIsTotal && typeof res.bookReadingSec === 'number' && res.bookReadingSec >= 0) {
    state.phoneReadingSec = res.bookReadingSec;
  }
  if (typeof res.name === 'string' && res.name.trim()) {
    state.name = res.name.trim();
    $('bookTitle').textContent = state.name;
  }
  if (typeof res.author === 'string') {
    state.author = res.author;
  }
  updateStatusStrip();
  if (res.conflict) {
    state.lastSyncError = '';
    setSyncStatus('pending');
    const c = res.conflict;
    showReaderConflict({
      title: '选择阅读位置',
      options: [
        {source: '手机', action: 'local', progress: c.localProgress, chapterTitle: c.localChapterTitle,
          bookPct: c.localPct, chapterPct: c.localChapterPct},
        {source: 'Kindle', action: 'remote', progress: c.remoteProgress, chapterTitle: c.remoteChapterTitle,
          bookPct: c.remotePct, chapterPct: c.remoteChapterPct}
      ]
    });
    return;
  }
  if (res.ok && (res.hasUnsynced || saveTimer !== null || isSheetOpen('noteModal') || hasActiveSelection())) {
    if (res.remoteProgress) state.syncedAnchor = { ...res.remoteProgress };
    state.lastSyncError = '';
    setSyncStatus('pending');
    if (!res.silent) showToast('新修改待同步', 'warn');
    return;
  }
  if (res.silent) {
    if (!res.ok) {
      if (res.unreachable) {
        state.lastSyncError = '';
        setSyncStatus('offline');
        updateStatusStrip();
        return;
      }
      state.lastSyncError = res.message || '同步未完成';
      setSyncStatus('error');
      updateStatusStrip();
      if (res.needsAuth) {
        showToast(res.message || '需要重新验证 Kindle', 'warn');
      }
      return;
    }
    state.lastSyncError = '';
    setSyncStatus('synced');
    const annsChanged = Array.isArray(res.annotations)
      && JSON.stringify(res.annotations) !== JSON.stringify(state.annotations);
    if (annsChanged) {
      state.annotations = res.annotations;
      if (isSheetOpen('drawerSheet')) renderDrawerList();
    }
    const prev = state.progress || {};
    const next = res.progress;
    const posChanged = !!(next && (
      (next.chapterIndex || 0) !== (prev.chapterIndex || 0)
      || (next.offset || 0) !== (prev.offset || 0)
      || !!next.finished !== !!prev.finished
    ));
    if (next) {
      state.progress = next;
      state.syncedAnchor = { ...next };
    }
    if (posChanged) {
      if (state.hudOpen) setHud(false);
      const opened = openChapter(next.chapterIndex || 0, next, false, 0, { flashAnchor: true, fromSync: true });
      state.progressTouched = false;
      if (opened) showToast('已更新到 Kindle 最新进度', 'ok');
    } else if (annsChanged) {
      refreshChapterMarksInPlace();
    }
    state.progressTouched = false;
    return;
  }
  if (res.ok) {
    state.lastSyncError = '';
    setSyncStatus('synced');
    const annsChanged = Array.isArray(res.annotations)
      && JSON.stringify(res.annotations) !== JSON.stringify(state.annotations);
    if (annsChanged) {
      state.annotations = res.annotations;
      if (isSheetOpen('drawerSheet')) renderDrawerList();
    }
    if (res.progress) {
      const prev = state.progress || {};
      const next = res.progress;
      const posChanged = !!(
        (next.chapterIndex || 0) !== (prev.chapterIndex || 0)
        || (next.offset || 0) !== (prev.offset || 0)
        || !!next.finished !== !!prev.finished
      );
      state.progress = next;
      state.syncedAnchor = { ...next };
      if (posChanged) {
        if (state.hudOpen) setHud(false);
        if ((next.chapterIndex || 0) === state.chapterIndex) {
          if (annsChanged) refreshChapterMarksInPlace();
          readingPosition = scrollCandidate = null;
          initialRestoreAnchor = next;
          jumpToProgress(next, { flashAnchor: true });
        } else {
          openChapter(next.chapterIndex || 0, next, false, 0, { flashAnchor: true, fromSync: true });
        }
      } else if (annsChanged) {
        refreshChapterMarksInPlace();
      }
      state.progressTouched = false;
    } else if (annsChanged) {
      refreshChapterMarksInPlace();
    }
    updateStatusStrip();
    if (res.partial) {
      showToast(res.message, 'warn');
    } else if (res.legadoRunning) {
      showToast('已同步，Kindle 退回书架重进生效', 'ok');
    } else {
      showToast(res.message || '已同步最新进度', 'ok');
    }
  } else if (res.unreachable) {
    state.lastSyncError = '';
    setSyncStatus('offline', res);
    updateStatusStrip();
    showToast(res.message || 'Kindle 当前离线，进度已暂存本地', 'warn');
  } else {
    state.lastSyncError = res.message || '同步未完成';
    setSyncStatus('error', res);
    updateStatusStrip();
    showToast(res.message || '同步未完成', 'err');
  }
};

setInterval(() => {
  updateClock();
  if (bridge && bridge.getDeviceStatus) {
    try { updateDeviceStatus(JSON.parse(bridge.getDeviceStatus())); } catch (_) {}
  }
  // A version picker may stay open indefinitely. Count only full reading
  // intervals after it closes, preserving seconds earned before the conflict.
  if (!document.hidden && !$('conflictModal').classList.contains('is-open')
      && Date.now() - (state.conflictClosedAt || 0) >= 5000 && Date.now() - state.lastActivityMs < 60000) {
    state.activeSeconds += 5;
    if (state.activeSeconds >= 30 && bridge && bridge.recordReadingSeconds) {
      bridge.recordReadingSeconds(state.activeSeconds);
      state.bookReadingSec += state.activeSeconds;
      state.phoneReadingSec += state.activeSeconds;
      state.activeSeconds = 0;
    }
  }
}, 5000);

document.addEventListener('visibilitychange', () => {
  if (document.hidden && window.onBoxReaderFlush) window.onBoxReaderFlush();
});
window.addEventListener('pagehide', () => {
  if (window.onBoxReaderFlush) window.onBoxReaderFlush();
});

function relayoutViewport() {
  if (layoutWidth !== window.innerWidth || layoutHeight !== window.innerHeight) {
    cancelNativeCurlIfActive();
    clearGesture();
    pageDragging = draggingBright = brightCandidate = false;
    dragAxis = '';
  }
  if (!initialRestoreAnchor && !readingPosition && scrollCandidate) {
    readingPosition = {
      chapter: currentChapterKey(), chapterIndex: state.chapterIndex,
      offset: utf8ByteLen(state.plainText, scrollCandidate.charOffset),
      context: scrollCandidate.context, finished: scrollCandidate.finished
    };
  }
  const anchor = initialRestoreAnchor || readingPosition;
  layoutPages();
  if (anchor && (anchor.offset || anchor.context || anchor.annId || anchor.tocRow)) jumpToProgress(anchor);
  syncSlidersToState();
}

window.addEventListener('resize', relayoutViewport);
window.onBoxReaderInsets = (top, bottom, left, right) => {
  const root = document.documentElement.style;
  let changed = false;
  for (const [side, value] of Object.entries({top, bottom, left, right})) {
    const name = '--rb-safe-' + side;
    const px = typeof value === 'number' ? value + 'px' : '';
    if (root.getPropertyValue(name) === px) continue;
    root.setProperty(name, px);
    changed = true;
  }
  if (changed && state.textMap.length) relayoutViewport();
};

// Bootstrap
updateClock();
if (bridge && bridge.getInitData) {
  const init = JSON.parse(bridge.getInitData());
  if (init && init.ok) {
    state.bookId = init.bookId;
    state.name = init.name;
    state.author = init.author;
    state.format = init.format;
    state.online = !!init.online;
    state.chapters = init.chapters || [];
    state.txtParts = !!init.txtParts;
    txtToc = state.txtParts && !!init.txtToc?.length;
    tocGroups = txtToc ? readTxtToc(init.txtToc) : readEpubToc();
    state.chapters.forEach((ch, index) => {
      const group = tocGroups?.[index];
      const fallback = { index, title: ch.title };
      if (txtToc) group.previous = Math.max(0, toc.length - 1);
      else if (group && !group.length) group.push(fallback);
      for (const row of group || [fallback]) {
        row.number = toc.length;
        toc.push(row);
      }
    });
    state.progress = init.progress || state.progress;
    state.syncedAnchor = init.remoteProgress || (init.progress ? { ...init.progress } : null);
    state.annotations = init.annotations || [];
    setSyncStatus(!state.online ? 'offline' : (init.hasUnsynced ? 'pending' : 'online'));
    migrateBookmarks(init);
    state.fonts = init.fonts || [];
    state.bookReadingSec = Number(init.bookReadingSec || 0);
    state.readingSecIsTotal = !!init.readingSecIsTotal;
    state.phoneReadingSec = typeof init.phoneReadingSec === 'number'
      ? Math.max(0, init.phoneReadingSec)
      : (state.readingSecIsTotal ? 0 : state.bookReadingSec);
    state.systemDark = !!init.systemDark;
    if (typeof init.brightness === 'number' && init.brightness >= 0) {
      state.brightness = init.brightness;
    }
    if (init.deviceStatus) {
      updateDeviceStatus(init.deviceStatus);
    }
    window.onBoxReaderInsets(init.safeTopDp, init.safeBottomDp, init.safeLeftDp, init.safeRightDp);
    const settings = init.settings || {};
    state.settings = { ...state.settings, ...settings, ...verticalMargins(settings) };
    delete state.settings.marginV;
    if (state.settings.theme === 'dusk') state.settings.theme = 'black';
    background.restore(init.hasBackgroundPhoto);
    const s = state.settings;
    s.customTypes = [0, 1].map(i => s.customTypes?.[i] || null);
    if (![0, 1].includes(s.activeType) || !s.customTypes[s.activeType]) s.activeType = -1;
    $('bookTitle').textContent = state.name || '阅读';
    const customFont = isCustomFont(state.settings.fontFamily) ? state.settings.fontFamily : '';
    const appEl = $('readerApp');
    if (customFont && appEl) {
      appEl.classList.add('is-font-loading');
    }
    applySettingsToDom();
    const hasResumeAnchor = !!(
      (state.progress.chapterIndex || 0) > 0
      || (state.progress.offset || 0) > 0
      || (state.progress.context && state.progress.context.trim())
    );
    if (missingTxtPart(state.progress.chapterIndex)) {
      // Keep the sync anchor intact. Clamping to the last part can mark the book finished.
      openChapter(0, null, false, 0, { restoring: true });
      showToast('上次位置超出当前 TXT 分段范围，暂从开头阅读', 'warn');
    } else {
      openChapter(state.progress.chapterIndex || 0, state.progress, false, 0, hasResumeAnchor ? { flashAnchor: true } : undefined);
    }
    state.progressTouched = false;
    if (customFont) {
      waitForCustomFont(customFont, 450).then(() => {
        layoutPages();
        if (appEl) appEl.classList.remove('is-font-loading');
        const doFlash = pendingSyncFlash;
        pendingSyncFlash = false;
        if (initialRestoreAnchor) {
          jumpToProgress(initialRestoreAnchor, doFlash ? { flashAnchor: true } : undefined);
        }
      });
    }
    if (document.fonts && document.fonts.ready) {
      document.fonts.ready.then(() => {
        if (!initialRestoreAnchor) return;
        const keepFlash = !!syncAnchorTimer && !(appEl && appEl.classList.contains('is-font-loading'));
        layoutPages();
        jumpToProgress(initialRestoreAnchor, keepFlash ? { flashAnchor: true } : undefined);
      });
    }
    if (init.txtSyncResult) {
      window.onBoxReaderSyncResult(init.txtSyncResult);
    } else if (state.online && bridge && bridge.syncOnOpen) {
      setSyncStatus('syncing');
      bridge.syncOnOpen();
    }
  }
}
