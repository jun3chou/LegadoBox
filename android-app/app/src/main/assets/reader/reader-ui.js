function syncHudHeightVar() {
  const hud = $('bottomHud');
  const appEl = $('readerApp');
  if (!hud || !appEl) return;
  const bottomGap = parseFloat(window.getComputedStyle(hud).bottom) || 0;
  const h = (hud.offsetHeight || 290) + bottomGap;
  appEl.style.setProperty('--rb-hud-h', Math.round(h) + 'px');
}

// Keep the same shell and bottom edge. Only the outgoing and incoming pages
// overlap during a switch. Rapid reversals start from the current visible height.
const panelTransitions = new WeakMap();
function transitionPage(host, next, animate = true, direction = 0) {
  const previous = host.querySelector(':scope > .is-active');
  const moving = animate && state.settings.motion && host.animate && !reducedMotion.matches;
  const from = moving ? host.getBoundingClientRect().height : 0;
  const opacity = moving && previous ? getComputedStyle(previous).opacity : '1';
  // A quick back tap can reverse a push before either page has settled.
  const slide = moving && direction && previous && next;
  const outgoing = slide ? getComputedStyle(previous).transform : null;
  const returning = slide && next.classList.contains('is-leaving');
  const start = slide ? (returning
    ? { opacity: getComputedStyle(next).opacity, transform: getComputedStyle(next).transform }
    : { opacity: 0, transform: 'translateX(' + direction * 30 + 'px)' }) : null;
  const running = panelTransitions.get(host);
  if (running) running.forEach(a => a.cancel());
  panelTransitions.delete(host);
  for (const page of host.children) {
    const active = page === next;
    const leaving = moving && page === previous && !active;
    page.hidden = !active && !leaving;
    page.inert = !active;
    page.setAttribute('aria-hidden', String(!active));
    page.classList.toggle('is-active', active);
    page.classList.toggle('is-leaving', leaving);
  }
  if (next && direction >= 0 && next.classList.contains('rb-hud-panel')) next.scrollTop = 0;
  if (!moving || previous === next) return;
  const to = next ? next.getBoundingClientRect().height : 0;
  const animations = [];
  panelTransitions.set(host, animations);
  if (previous) {
    const fade = slide
      ? previous.animate([{ opacity, transform: outgoing }, { opacity: 0, transform: 'translateX(' + -direction * 24 + 'px)' }],
        { duration: 135, easing: 'ease-out', fill: 'forwards' })
      : previous.animate([{ opacity }, { opacity: 0 }], { duration: 85, fill: 'forwards' });
    fade.onfinish = () => {
      if (panelTransitions.get(host) !== animations) return;
      previous.hidden = true;
      previous.classList.remove('is-leaving');
      fade.cancel();
    };
    animations.push(fade);
  }
  const resize = host.animate([{ height: from + 'px' }, { height: to + 'px' }],
    { duration: 215, easing: 'cubic-bezier(.22,.7,.2,1)' });
  animations.push(resize);
  if (slide) {
    animations.push(next.animate([start, { opacity: 1, transform: 'translateX(0)' }],
      { delay: returning ? 0 : 40, duration: returning ? 215 : 175, easing: 'cubic-bezier(.22,.7,.2,1)', fill: 'backwards' }));
  } else if (next) animations.push(next.animate([{ opacity: 0 }, { opacity: 1 }],
    { delay: previous ? 72 : 30, duration: 140, easing: 'ease-out', fill: 'backwards' }));
  resize.onfinish = resize.oncancel = () => {
    if (panelTransitions.get(host) !== animations) return;
    // A late fade with forwards fill can otherwise keep this page transparent
    // the next time it opens, even after hidden and inert have been reset.
    panelTransitions.delete(host);
    if (previous) {
      previous.hidden = true;
      previous.classList.remove('is-leaving');
    }
    for (const animation of animations) animation.cancel();
  };
}

function showOptionsPage(target, animate = true) {
  const pageId = target === true ? 'motionSheet' : (target === false || !target ? 'readingOptions' : target);
  const page = $(pageId);
  transitionPage(page.parentElement, page, animate);
  const label = pageId === 'motionSheet' ? '手势与触感' : (pageId === 'footerCustomSheet' ? '自定义页眉页脚' : '阅读设置');
  $('moreSheet').querySelector('.rb-sheet').setAttribute('aria-label', label);
}

function syncTopMenu() {
  const visible = state.hudOpen && !state.hudPanelOpen && !isSheetOpen('drawerSheet') && !isSheetOpen('moreSheet');
  const bar = $('topBar');
  bar.classList.toggle('is-open', visible);
  bar.setAttribute('aria-hidden', String(!visible));
  bar.inert = !visible;
  $('readerApp').classList.toggle('has-top-menu', visible);
}

function setHud(open) {
  if (open) {
    cancelNativeCurlIfActive();
    clearGesture();
    stopRebound();
    suppressGestureClick = false;
  }
  state.hudOpen = open;
  const hud = $('bottomHud');
  $('readerApp').classList.toggle('is-hud-open', open);
  // Reset the last page only on re-entry so dismissal keeps its full height.
  if (open && state.hudPanelOpen) openHudPanel(null, false);
  hud.classList.toggle('is-open', open);
  hud.setAttribute('aria-hidden', String(!open));
  hud.inert = !open;
  syncTopMenu();
}

function openHudPanel(panel, animate = true) {
  const prev = state.hudPanelOpen;
  const direction = (panel === 'background' || panel === 'typography-advanced') ? 1
    : ((prev === 'background' && panel === 'appearance') || (prev === 'typography-advanced' && panel === 'typography')) ? -1 : 0;
  state.hudPanelOpen = panel;
  const body = $('bottomHud').querySelector('.rb-hud-body');
  const next = panel ? body.querySelector('[data-panel="' + panel + '"]') : null;
  if (next) syncSlidersToState();
  body.classList.toggle('is-appearance', panel === 'appearance' || panel === 'background');
  transitionPage(body, next, animate, direction);
  $('openBackground').setAttribute('aria-expanded', String(panel === 'background'));
  const advBtn = $('openTypeAdvanced');
  if (advBtn) advBtn.setAttribute('aria-expanded', String(panel === 'typography-advanced'));
  const dockPanel = panel === 'background' ? 'appearance' : (panel === 'typography-advanced' ? 'typography' : panel);
  document.querySelectorAll('.rb-dock-btn[data-panel]').forEach(btn => {
    const active = btn.dataset.panel === dockPanel;
    btn.classList.toggle('is-active', active);
    btn.setAttribute('aria-expanded', String(active));
  });
  syncTopMenu();
}

function renderFontList(fonts) {
  if (Array.isArray(fonts)) state.fonts = fonts;
  const list = $('fontList');
  list.innerHTML = '';
  const builtins = [
    { id: 'system-sans', label: '系统黑体', ff: '-apple-system, BlinkMacSystemFont, "PingFang SC", sans-serif' },
    { id: 'system-serif', label: '系统宋体', ff: '"Songti SC", "STSong", "Noto Serif CJK SC", Georgia, serif' }
  ];
  for (const b of builtins) {
    const btn = document.createElement('button');
    btn.type = 'button';
    const active = state.settings.fontFamily === b.id;
    btn.className = 'rb-font-item' + (active ? ' is-active' : '');
    btn.innerHTML = `<span class="rb-font-name" style="font-family:${b.ff}">${b.label}</span><small>${active ? '使用中' : '内置'}</small>`;
    btn.onclick = () => { state.settings.fontFamily = b.id; persistSettings(); renderFontList(); };
    list.appendChild(btn);
  }
  for (const f of state.fonts) {
    const checkName = `${f.displayName || ''} ${f.name || ''}`;
    if (/emoji|symbol|dingbat|wingding|webding|marlett/i.test(checkName) && state.settings.fontFamily !== f.name) {
      continue;
    }
    const btn = document.createElement('button');
    btn.type = 'button';
    const active = state.settings.fontFamily === f.name;
    btn.className = 'rb-font-item' + (active ? ' is-active' : '');
    const sizeStr = (!f.downloaded && f.size > 0) ? ` ${(f.size / 1048576).toFixed(1)}M` : '';
    const status = active ? '使用中' : (f.downloaded ? '已缓存' : (state.online ? `下载${sizeStr}` : '需连 Kindle'));
    let nameStyle = '';
    if (f.downloaded) {
      ensureFontFace(f.name);
      nameStyle = ` style="font-family:'${fontCssName(f.name)}', sans-serif"`;
    }
    btn.innerHTML = `<span class="rb-font-name"${nameStyle}>${escHtml(f.displayName || f.name)}</span><small>${status}</small>`;
    btn.onclick = () => {
      if (f.downloaded) {
        state.settings.fontFamily = f.name;
        persistSettings();
        renderFontList();
        relayoutAfterFontChange(f.name);
      } else if (state.online && bridge && bridge.downloadKindleFont) {
        showToast('正在下载字体…');
        bridge.downloadKindleFont(f.name);
      } else {
        showToast('连接 Kindle 后可下载该字体', 'warn');
      }
    };
    list.appendChild(btn);
  }
  $('curFontLabel').textContent = resolveFontDisplayName(state.settings.fontFamily);
}

function highlightSnippetHtml(snippet, query) {
  const safe = escHtml(snippet || '');
  const q = String(query || '').trim();
  if (!q) return safe;
  const escapedQ = q.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  try {
    return safe.replace(new RegExp(escapedQ, 'gi'), (m) => `<mark class="rb-search-hit">${m}</mark>`);
  } catch (_) {
    return safe;
  }
}

function renderDrawerList() {
  const list = $('drawerList');
  if (!list) return;
  list.innerHTML = '';
  const q = (state.searchQuery || '').trim();
  const sortBtn = $('tocSortBtn');
  if (sortBtn) {
    sortBtn.hidden = !(state.drawerTab === 'toc' && !q);
    sortBtn.textContent = state.tocReversed ? '正序' : '倒序';
  }
  const clearBtn = $('drawerSearchClear');
  if (clearBtn) clearBtn.hidden = !q;

  if (q && state.drawerTab === 'toc') {
    if (state.searchLoading) {
      const loading = document.createElement('div');
      loading.style.cssText = 'padding:36px 20px;text-align:center;color:var(--rb-muted);font-size:13.5px';
      loading.textContent = '正在搜索本书…';
      list.appendChild(loading);
      return;
    }
    if (!state.searchResults.length) {
      const empty = document.createElement('div');
      empty.style.cssText = 'padding:36px 20px;text-align:center;color:var(--rb-muted);font-size:13.5px';
      empty.textContent = `未找到包含“${q}”的内容`;
      list.appendChild(empty);
      return;
    }
    for (const hit of state.searchResults) {
      const btn = document.createElement('button');
      btn.type = 'button';
      btn.className = 'rb-search-row';
      const chLabel = searchTitle(hit);
      btn.innerHTML = `<div class="rb-search-chap">${escHtml(chLabel)}</div><div class="rb-search-snip">${highlightSnippetHtml(hit.snippet, hit.query || q)}</div>`;
      btn.onclick = () => {
        closeSheet('drawerSheet');
        recordJumpOrigin();
        setHud(false);
        state.progressTouched = true;
        openChapter(hit.chapterIndex || 0, { offset: hit.offset || 0, context: hit.query || q }, false, 0, { flashAnchor: true });
      };
      list.appendChild(btn);
    }
    return;
  }

  if (state.drawerTab === 'toc') {
    const bookmarks = new Set(state.annotations.filter(isBookmark).map(a => {
      const index = resolveAnnotationChapterIndex(a);
      const group = tocGroups?.[index];
      if (!group) return index;
      if (!group.length || (txtToc && !a.start && group[0].paragraph)) return group.previous;
      if (txtToc && group[0].paragraph) return bookmarkTocRows.get(a);
      if (group.length === 1 || !a.start) return group[0].number;
      // Only the loaded document has an exact native bookmark -> text map.
      // Do not open other files to paint badges, or mark every sibling.
      return bookmarkTocRows.get(a);
    }));
    let curEl = null;
    const rows = state.tocReversed ? [...toc].reverse() : toc;
    for (const row of rows) {
      const btn = document.createElement('button');
      btn.type = 'button';
      const isCur = row.number === tocIndex;
      btn.className = 'rb-toc-row' + (isCur ? ' is-cur' : '');
      btn.classList.toggle('is-bookmarked', bookmarks.has(row.number));
      btn.textContent = row.title || `第 ${row.number + 1} 章`;
      if (isCur) curEl = btn;
      btn.onclick = () => {
        closeSheet('drawerSheet');
        setHud(false);
        openTocRow(row.number);
      };
      list.appendChild(btn);
    }
    if (curEl) {
      requestAnimationFrame(() => {
        try { curEl.scrollIntoView({ block: 'center' }); } catch (_) {}
      });
    }
  } else {
    const needle = q.toLowerCase().replace(/\s/g,'');
    const points = state.drawerTab === 'bookmark';
    const active = state.annotations.filter(a => {
      if (a.deleted || points !== isBookmark(a)) return false;
      const fields = points ? [a.quote, a.after, state.chapters[resolveAnnotationChapterIndex(a)]?.title] : [a.quote, a.note];
      return !needle || fields.some(text => (text || '').replace(/\s/g, '').toLowerCase().includes(needle));
    });
    if (points) active.sort((a, b) => resolveAnnotationChapterIndex(a) - resolveAnnotationChapterIndex(b) || a.start - b.start);
    if (!active.length) {
      const empty = document.createElement('div');
      empty.style.cssText = 'padding:40px 20px;text-align:center;color:var(--rb-muted);font-size:13.5px';
      empty.textContent = points ? (q ? '没有匹配的书签' : '暂无书签，下拉正文即可添加')
        : q ? '没有匹配的划线或笔记' : '暂无划线或想法，长按正文即可添加';
      list.appendChild(empty);
    } else {
      for (const a of active) {
        const btn = document.createElement('button');
        btn.type = 'button';
        btn.className = 'rb-ann-row';
        const resolved = resolveAnnotationChapterIndex(a);
        const chObj = resolved >= 0 ? state.chapters[resolved] : null;
        const chName = (chObj && chObj.title) ? chObj.title : '';
        const isNote = !!(a.note && a.note.trim());
        const metaHtml = `<div class="rb-ann-meta"><span>${escHtml(chName || '正文')}</span><span class="rb-ann-badge${isNote ? ' is-note' : ''}">${points ? '书签' : isNote ? '想法' : '划线'}</span></div>`;
        const excerpt = points ? a.quote || a.after || (a.start ? '位置 ' + a.start : '章节开头') : a.quote;
        btn.innerHTML = `${metaHtml}<div class="rb-ann-quote">${escHtml(excerpt || '')}</div>${isNote ? `<div class="rb-ann-note">${escHtml(a.note)}</div>` : ''}`;
        btn.onclick = () => {
          closeSheet('drawerSheet');
          recordJumpOrigin();
          setHud(false);
          const idx = resolved >= 0 ? resolved : state.chapterIndex;
          state.progressTouched = true;
          openChapter(idx, points ? { offset: a.start, bookmark: a } : { offset: a.start || 0, context: a.quote || '', annId: a.id });
        };
        list.appendChild(btn);
      }
    }
  }
}

function openDrawer(tab, focusSearch) {
  clearTimeout(searchTimer);
  if (state.searchLoading && bridge && bridge.searchBook) bridge.searchBook('');
  $('drawerSearchInput').placeholder = tab === 'bookmark' ? '搜索书签或章节' : tab === 'ann' ? '搜索划线或笔记' : '搜索本书关键词';
  state.drawerTab = tab;
  $('tabTocBtn').classList.toggle('is-active', tab === 'toc');
  $('tabBookmarks').classList.toggle('is-active', tab === 'bookmark');
  $('tabAnnBtn').classList.toggle('is-active', tab === 'ann');
  if (!focusSearch) {
    state.searchQuery = '';
    state.searchResults = [];
    state.searchLoading = false;
    const inp = $('drawerSearchInput');
    if (inp) inp.value = '';
  }
  renderDrawerList();
  openSheet('drawerSheet');

  if (focusSearch) {
    setTimeout(() => { if (isSheetOpen('drawerSheet')) $('drawerSearchInput')?.focus(); }, 180);
  }
}

function hideSelectionBar() {
  const bar = $('selBar');
  bar.classList.remove('is-open');
  bar.setAttribute('aria-hidden', 'true');
}

function showSelectionBarNearRect(rect) {
  const bar = $('selBar');
  const vw = window.innerWidth || 390;
  const vh = window.innerHeight || 844;
  const barW = bar.offsetWidth || 210;
  const barH = bar.offsetHeight || 40;
  const selCx = (rect.left + rect.right) / 2;
  const safe = getComputedStyle(document.documentElement);
  const left = parseFloat(safe.getPropertyValue('--rb-safe-left')) || 0;
  const right = parseFloat(safe.getPropertyValue('--rb-safe-right')) || 0;
  const cx = Math.max(left + barW / 2 + 12, Math.min(vw - right - barW / 2 - 12, selCx));
  const safeTop = parseFloat(window.getComputedStyle(document.documentElement).getPropertyValue('--rb-safe-top')) || 0;
  let top = rect.top - barH - 12;
  let isBelow = false;
  if (top < safeTop + 14) {
    isBelow = true;
    top = Math.min(vh - barH - 24, rect.bottom + 28);
  }
  bar.style.left = `${Math.round(cx)}px`;
  bar.style.top = `${Math.round(Math.max(12, top))}px`;
  bar.classList.toggle('is-below', isBelow);
  bar.classList.add('is-open');
  bar.setAttribute('aria-hidden', 'false');
}

let lastSelKey = '';
let lastSelectionActiveSent = false;
let jsTouchDown = false;

function syncSelectionActive(active) {
  const next = !!active;
  if (next === lastSelectionActiveSent) return;
  lastSelectionActiveSent = next;
  if (bridge && typeof bridge.setSelectionActive === 'function') {
    try { bridge.setSelectionActive(next); } catch (_) {}
  }
}

function isUserTouching() {
  if (jsTouchDown) return true;
  if (bridge && typeof bridge.isTouchDown === 'function') {
    try { return !!bridge.isTouchDown(); } catch (_) {}
  }
  return false;
}

function getContentSelectionKey() {
  const sel = window.getSelection();
  if (!sel || sel.isCollapsed || sel.rangeCount === 0) return '';
  const range = sel.getRangeAt(0);
  const contentEl = $('content');
  if (!contentEl || !contentEl.contains(range.commonAncestorContainer)) return '';
  const quote = sel.toString().trim();
  if (!quote) return '';
  const start = computeRangeCharOffset(range.startContainer, range.startOffset, false);
  const end = computeRangeCharOffset(range.endContainer, range.endOffset, true);
  const first = quote.charAt(0);
  const last = quote.charAt(quote.length - 1);
  return `${start}:${end}:${quote.length}:${first}:${last}`;
}

function scheduleSelectionBarShow(delayMs) {
  clearTimeout(selCheckTimer);
  if (isUserTouching()) return;
  selCheckTimer = setTimeout(() => {
    if (!isUserTouching()) handleSelectionCheck();
  }, delayMs);
}

window.__rbOnTouchEnd = () => {
  jsTouchDown = false;
  if (isSheetOpen('selBar')) return;
  const key = getContentSelectionKey();
  if (key) scheduleSelectionBarShow(160);
};

document.addEventListener('touchstart', () => { jsTouchDown = true; }, { capture: true, passive: true });
document.addEventListener('mousedown', () => { jsTouchDown = true; }, { capture: true, passive: true });
document.addEventListener('touchend', () => { jsTouchDown = false; }, { capture: true, passive: true });
document.addEventListener('touchcancel', () => { jsTouchDown = false; }, { capture: true, passive: true });
document.addEventListener('mouseup', () => { jsTouchDown = false; }, { capture: true, passive: true });

function handleSelectionCheck() {
  const sel = window.getSelection();
  if (!sel || sel.isCollapsed || sel.rangeCount === 0) {
    lastSelKey = '';
    syncSelectionActive(false);
    hideSelectionBar();
    state.pendingSel = null;
    return;
  }
  const range = sel.getRangeAt(0);
  if (!$('content').contains(range.commonAncestorContainer)) {
    lastSelKey = '';
    syncSelectionActive(false);
    hideSelectionBar();
    return;
  }
  const quote = sel.toString().trim();
  if (!quote) {
    lastSelKey = '';
    syncSelectionActive(false);
    hideSelectionBar();
    return;
  }
  if (isUserTouching()) return;
  const start = computeRangeCharOffset(range.startContainer, range.startOffset, false);
  const end = computeRangeCharOffset(range.endContainer, range.endOffset, true);
  let s = Math.min(start, end);
  let e = Math.max(start, end);
  if (e <= s) {
    const idx = state.plainText.indexOf(quote);
    if (idx >= 0) {
      s = idx;
      e = idx + quote.length;
    }
  }
  state.pendingSel = { quote, start: s, end: e };
  showSelectionBarNearRect(range.getBoundingClientRect());
}

function computeRangeCharOffset(container, offset, isEnd) {
  if (container.nodeType === Node.TEXT_NODE) {
    const seg = state.textMap.find(s => s.node === container);
    if (seg) return seg.start + offset;
  }
  const children = container.childNodes;
  if (children && children.length) {
    const target = children[Math.max(0, Math.min(children.length - 1, isEnd ? offset - 1 : offset))];
    if (target) {
      const walker = document.createTreeWalker(target, NodeFilter.SHOW_TEXT, null);
      let node = null;
      let last = null;
      while ((node = walker.nextNode())) {
        if (!isEnd) {
          const seg = state.textMap.find(s => s.node === node);
          if (seg) return seg.start;
        }
        last = node;
      }
      if (last) {
        const seg = state.textMap.find(s => s.node === last);
        if (seg) return seg.end;
      }
    }
  }
  return 0;
}

function saveSelectedAnnotation(kind, noteText, existingId, draftTarget) {
  if (!bridge || !bridge.saveAnnotation) return;
  const id = existingId || '';
  let quote = '';
  let start = 0;
  let end = 0;
  let chap = currentChapterKey();
  if (existingId) {
    const cur = state.annotations.find(a => a.id === existingId);
    if (!cur) return;
    quote = cur.quote;
    start = cur.start;
    end = cur.end;
    chap = cur.chapter || chap;
  } else if (draftTarget) {
    quote = draftTarget.quote;
    start = draftTarget.start;
    end = draftTarget.end;
    chap = draftTarget.chapter || chap;
  } else if (state.pendingSel) {
    quote = state.pendingSel.quote;
    start = state.pendingSel.start;
    end = state.pendingSel.end;
  } else {
    return;
  }
  if (!existingId && state.plainText && start >= 0 && end > start) {
    start = utf8ByteLen(state.plainText, start);
    end = start + utf8ByteLen(quote, quote.length);
  }
  const raw = bridge.saveAnnotation(id, kind, chap, quote, noteText || '', start, end);
  const updated = JSON.parse(raw || 'null');
  if (!Array.isArray(updated)) {
    showToast('保存失败，请检查手机存储后重试', 'err');
    return false;
  }
  state.annotations = updated;
  state.pendingSel = null;
  window.getSelection()?.removeAllRanges();
  hideSelectionBar();
  refreshChapterMarksInPlace();
  markSyncPendingIfOnline();
  if (utf8ByteLen(noteText || '', (noteText || '').length) > 256 || utf8ByteLen(quote, quote.length) > 2048)
    showToast('超过 Kindle 标注长度限制，全文已保存在手机', 'warn');
  else showToast(kind === 'note' ? '想法已保存' : '已划线', 'ok');
  return true;
}

function findElementByIdOrName(root, id) {
  if (!root || !id) return null;
  try {
    const escaped = typeof CSS !== 'undefined' && CSS.escape ? CSS.escape(id) : id.replace(/([^\w-])/g, '\\$1');
    const byId = root.querySelector('#' + escaped);
    if (byId) return byId;
    return root.querySelector('[name="' + id.replace(/"/g, '\\"') + '"]');
  } catch (_) {
    return null;
  }
}

function extractFootnoteTextFromRoot(root, fragId) {
  const el = findElementByIdOrName(root, fragId);
  if (!el) return '';
  let container = el;
  let text = (container.textContent || '').trim();
  if (!text && container.parentElement) {
    container = container.parentElement;
    text = (container.textContent || '').trim();
  }
  const block = container.closest ? container.closest('aside, li, p, dd, div') : null;
  if (block && text.length < 6) {
    text = (block.textContent || '').trim();
  }
  return text.replace(/[↩↑⇧]\s*$/g, '').trim();
}

function showFootnotePopup(title, bodyText) {
  $('footnoteTitle').textContent = title || '注释';
  $('footnoteBody').textContent = bodyText || '未找到对应注释内容';
  openSheet('footnoteSheet');
}

function handleContentLinkClick(link) {
  const rawHref = (link.getAttribute('href') || '').trim();
  if (!rawHref) return false;
  const linkLabel = (link.textContent || '').trim();
  const title = linkLabel ? `注释 ${linkLabel}` : '注释';

  if (rawHref.startsWith('#')) {
    const frag = decodeURIComponent(rawHref.slice(1));
    const text = extractFootnoteTextFromRoot($('content'), frag);
    if (text) {
      showFootnotePopup(title, text);
    } else {
      showToast('未在本章找到对应注释', 'warn');
    }
    return true;
  }

  const prefix = 'https://reader.local/book-res/';
  if (rawHref.startsWith(prefix)) {
    const rest = rawHref.slice(prefix.length);
    const hashIdx = rest.indexOf('#');
    const zipPath = decodeURIComponent(hashIdx >= 0 ? rest.slice(0, hashIdx) : rest);
    const frag = hashIdx >= 0 ? decodeURIComponent(rest.slice(hashIdx + 1)) : '';

    if (frag) {
      let text = '';
      const curChap = state.chapters[state.chapterIndex];
      const curPath = curChap && curChap.path ? String(curChap.path).replace(/\\/g, '/') : '';
      if (curPath && (curPath === zipPath || curPath.endsWith('/' + zipPath) || zipPath.endsWith('/' + curPath))) {
        text = extractFootnoteTextFromRoot($('content'), frag);
      }
      if (!text && bridge && bridge.loadEpubResourceText) {
        const html = bridge.loadEpubResourceText(zipPath);
        if (html) {
          const doc = new DOMParser().parseFromString(html, 'text/html');
          text = extractFootnoteTextFromRoot(doc, frag);
        }
      }
      if (text) {
        showFootnotePopup(title, text);
        return true;
      }
    }

    const normZip = zipPath.replace(/\\/g, '/').replace(/^\/+/, '');
    for (let i = 0; i < state.chapters.length; i++) {
      const cp = state.chapters[i].path ? String(state.chapters[i].path).replace(/\\/g, '/').replace(/^\/+/, '') : '';
      if (cp && (cp === normZip || cp.endsWith('/' + normZip) || normZip.endsWith('/' + cp))) {
        recordJumpOrigin();
        openChapter(i, null, false);
        return true;
      }
    }
    if (frag) {
      showToast('未找到对应注释内容', 'warn');
      return true;
    }
  }
  return false;
}

function escHtml(s) {
  return String(s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
}

function jumpToChapterPage(index) {
  if (index === state.pageIndex) return;
  recordJumpOrigin();
  clearSyncAnchorHighlights();
  initialRestoreAnchor = null;
  state.progressTouched = true;
  state.pageIndex = index;
  setStageX(-index * state.pageStep, true);
  updateStatusStrip();
  scheduleSaveProgress();
}

const progModeBtn = $('progModeBtn');
if (progModeBtn) {
  progModeBtn.onclick = () => {
    if (state.settings.pageMode === 'scroll') {
      showToast('上下滚动模式下仅支持按章调节', 'warn');
      return;
    }
    state.progSliderMode = state.progSliderMode === 'page' ? 'chapter' : 'page';
    syncSlidersToState();
  };
}
const quickSearchBtn = $('quickSearchBtn');
if (quickSearchBtn) {
  quickSearchBtn.onclick = () => openDrawer('toc', true);
}

$('statNotesBtn').onclick = () => openDrawer('ann');
$('dockTocBtn').onclick = () => openDrawer('toc');
// Android can drop the compatibility click after a slight finger movement.
// Recognize a single tap on release and keep click for keyboard and mouse.
const backgroundRow = $('openBackground');
const rowSlop = 12;
let rowTouch = null;
backgroundRow.onclick = () => {
  if (state.hudOpen && state.hudPanelOpen === 'appearance') openHudPanel('background');
};
const withinRowTap = t => rowTouch && t && t.identifier === rowTouch.identifier
  && Math.hypot(t.clientX - rowTouch.clientX, t.clientY - rowTouch.clientY) < rowSlop;
backgroundRow.addEventListener('touchstart', e => {
  rowTouch = e.touches.length === 1 ? e.touches[0] : null;
}, { passive: true });
backgroundRow.addEventListener('touchmove', e => {
  if (e.touches.length !== 1 || !withinRowTap(e.touches[0])) rowTouch = null;
}, { passive: true });
backgroundRow.addEventListener('touchcancel', () => { rowTouch = null; }, { passive: true });
backgroundRow.addEventListener('touchend', e => {
  const tap = !e.touches.length && withinRowTap(e.changedTouches[0]);
  rowTouch = null;
  if (!tap) return;
  if (e.cancelable) e.preventDefault();
  backgroundRow.click();
}, { passive: false });
$('backgroundDone').onclick = $('backgroundBack').onclick = () => openHudPanel('appearance');
const background = window.installReaderBackground({
  state, bridge, savePreferences, showToast,
  invalidateSnapshot: () => { curlLayout++; }
});
document.querySelectorAll('.rb-dock-btn[data-panel]').forEach(btn => {
  btn.onclick = () => {
    const p = btn.dataset.panel;
    openHudPanel(state.hudPanelOpen === p ? null : p);
  };
});
$('hudPrevBtn').onclick = () => {
  if (state.progSliderMode === 'page' && state.settings.pageMode !== 'scroll') {
    turnPage(-1);
    syncSlidersToState();
  } else openTocRow(tocIndex - 1, false);
};
$('hudNextBtn').onclick = () => {
  if (state.progSliderMode === 'page' && state.settings.pageMode !== 'scroll') {
    turnPage(1);
    syncSlidersToState();
  } else openTocRow(tocIndex + 1, false);
};
$('prevChapBtn').onclick = () => openTocRow(tocIndex - 1, false);
$('nextChapBtn').onclick = () => openTocRow(tocIndex + 1, false);
$('jumpBackBtn').onclick = () => {
  if (!state.lastJumpFrom) return;
  const target = state.lastJumpFrom;
  state.lastJumpFrom = null;
  state.progressTouched = true;
  openChapter(target.chapterIndex, target.progress);
  setHud(false);
};

// Reading controls
let lastDragChapIdx = -1;
bindSlider('chapTrack', {
  onInput: (ratio) => {
    if (state.progSliderMode === 'page' && state.settings.pageMode !== 'scroll') {
      const total = Math.max(1, state.totalPages);
      const pIdx = Math.round(ratio * (total - 1));
      if (lastDragChapIdx !== pIdx) {
        lastDragChapIdx = pIdx;
        triggerHapticTick();
      }
      setSliderVisual('chapTrack', 'chapFill', 'chapThumb', ratio, `${pIdx + 1}`);
      $('progPreview').textContent = `本章第 ${pIdx + 1} / ${total} 页`;
      $('progressPosition').textContent = (pIdx + 1) + ' / ' + total + ' 页';
      return;
    }
    const total = Math.max(1, toc.length);
    const idx = Math.round(ratio * (total - 1));
    if (lastDragChapIdx !== idx) {
      lastDragChapIdx = idx;
      triggerHapticTick();
    }
    setSliderVisual('chapTrack', 'chapFill', 'chapThumb', ratio, '');
    const ch = toc[idx];
    $('progPreview').textContent = (ch && ch.title) ? ch.title : `第 ${idx + 1} 章`;
    $('progressPosition').textContent = (idx + 1) + ' / ' + total + ' 章';
  },
  onCommit: (ratio) => {
    lastDragChapIdx = -1;
    syncSlidersToState();
    if (state.progSliderMode === 'page' && state.settings.pageMode !== 'scroll') {
      const total = Math.max(1, state.totalPages);
      const pIdx = Math.round(ratio * (total - 1));
      jumpToChapterPage(pIdx);
      return;
    }
    openTocRow(Math.round(ratio * Math.max(0, toc.length - 1)));
  }
});

let lastBrightBucket = -1;
function setBrightness(value) {
  const next = Math.max(0.02, Math.min(1, value));
  const bucket = Math.round(next * 20);
  if (lastBrightBucket !== bucket) triggerHapticTick();
  lastBrightBucket = bucket;
  state.brightness = next;
  if (bridge && bridge.setBrightness) bridge.setBrightness(next);
  syncSlidersToState();
}
bindSlider('brightTrack', {
  onInput: ratio => setBrightness(0.02 + ratio * 0.98),
  onStep: delta => setBrightness(state.brightness + delta * 0.05),
  onCommit: () => { lastBrightBucket = -1; }
});

function bindTypeSlider(prefix, key, min, max, step) {
  function setValue(value) {
    const next = Math.max(min, Math.min(max, Number(value.toFixed(2))));
    if (next === state.settings[key]) return;
    state.settings[key] = next;
    triggerHapticTick();
    applySettingsToDom();
  }
  bindSlider(prefix + 'Track', {
    onInput: ratio => setValue(min + Math.round(ratio * (max - min) / step) * step),
    onStep: delta => { setValue(state.settings[key] + delta * step); savePreferences(); },
    onCommit: savePreferences
  });
}
bindTypeSlider('font', 'fontSize', 13, 30, 1);
bindTypeSlider('mg', 'marginH', 12, 44, 1);
bindTypeSlider('mgTop', 'marginTop', 0, maxVerticalMargin, 1);
bindTypeSlider('mgBottom', 'marginBottom', 0, maxVerticalMargin, 1);
bindTypeSlider('lh', 'lineHeight', 1.4, 2.4, 0.05);

bindTypeSlider('weight', 'fontWeight', 300, 700, 50);

document.querySelectorAll('[data-preset]').forEach(btn => {
  btn.onclick = () => {
    const s = state.settings;
    const index = Number(btn.dataset.preset);
    const oldFont = s.fontFamily;
    if (index < presets.length) {
      s.activeType = -1;
      [s.fontSize, s.lineHeight, s.marginH, s.marginTop] = presets[index];
      s.marginBottom = s.marginTop;
    } else {
      s.activeType = index - presets.length;
      const saved = s.customTypes[s.activeType];
      if (saved) Object.assign(s, typographyOf(saved));
      else showToast('已复制当前排版，调整将自动保存到自定 ' + (s.activeType + 1));
    }
    persistSettings();
    if (s.fontFamily !== oldFont) relayoutAfterFontChange(s.fontFamily);
  };
});
$('resetType').onclick = () => {
  state.settings.activeType = -1;
  Object.assign(state.settings, typographyOf(defaultSettings));
  persistSettings();
};
$('resetReader').onclick = () => {
  state.settings = { ...defaultSettings, customTypes: state.settings.customTypes };
  background.reset();
  persistSettings();
  closeSheet('moreSheet');
  showToast('已恢复默认阅读设置');
};
function selectTheme(theme) {
  if (state.systemDark && state.settings.followSystemDark && !isNight(theme)) {
    state.settings.followSystemDark = false;
    showToast('已关闭深色模式跟随系统');
  }
  state.settings.theme = theme;
  persistSettings();
}
function toggleNightMode() {
  selectTheme(isNight(document.documentElement.dataset.theme) ? state.lastDayTheme : 'dark');
}
$('toggleNight').onclick = toggleNightMode;
document.querySelectorAll('#themeSwatches .rb-theme-card').forEach(btn => {
  btn.onclick = () => selectTheme(btn.dataset.themeVal);
});
document.querySelectorAll('#paperSwatches .rb-paper-chip').forEach(btn => {
  btn.onclick = () => { state.settings.paperStyle = btn.dataset.paperVal; persistSettings(); };
});

$('spacingToggleBtn').onclick = () => {
  state.settings.paragraphSpacing = !state.settings.paragraphSpacing;
  persistSettings();
};
$('indentToggleBtn').onclick = () => {
  state.settings.firstLineIndent = !state.settings.firstLineIndent;
  persistSettings();
};
$('openFontSheetBtn').onclick = () => {
  renderFontList();
  openSheet('fontSheet');
  if (bridge && bridge.listKindleFonts) bridge.listKindleFonts();
};
$('openMoreSheetBtn').onclick = () => {
  const undo = $('undoSyncPosition');
  undo.hidden = true;
  const raw = bridge?.positionBeforeSync?.();
  if (raw) {
    const previous = JSON.parse(raw);
    const chapter = state.chapters[previous.chapterIndex];
    if (chapter) {
      $('undoSyncChapter').textContent = chapter.title || ('第 ' + (previous.chapterIndex + 1) + ' 章');
      undo.hidden = false;
      undo.onclick = () => {
        if (state.syncStatus === 'syncing' || raw !== bridge.positionBeforeSync()) {
          showToast('进度正在更新，请重新打开设置', 'warn');
          return;
        }
        if (!openChapter(previous.chapterIndex, previous, false, 0, { flashAnchor: true, fromSync: true })) return;
        if (!savePosition(previous)) return;
        state.progressTouched = false;
        markSyncPendingIfOnline();
        $('settingsDone').click();
        showToast('已找回同步前的位置', 'ok');
      };
    }
  }
  openSheet('moreSheet');
  $('readingOptions').querySelector('.rb-options').scrollTop = 0;
};
document.querySelectorAll('#pageModeSeg button').forEach(btn => {
  btn.onclick = () => {
    state.settings.pageMode = btn.dataset.mode;
    persistSettings();
  };
});
const typeAdvBtn = $('openTypeAdvanced');
if (typeAdvBtn) typeAdvBtn.onclick = () => openHudPanel('typography-advanced');
const typeAdvBack = $('typeAdvancedBack');
const typeAdvDone = $('typeAdvancedDone');
if (typeAdvBack) typeAdvBack.onclick = () => openHudPanel('typography');
if (typeAdvDone) typeAdvDone.onclick = () => openHudPanel('typography');
$('openMotion').onclick = () => showOptionsPage('motionSheet');
$('motionBack').onclick = () => showOptionsPage('readingOptions');
const footerCustomBtn = $('openFooterCustom');
if (footerCustomBtn) footerCustomBtn.onclick = () => showOptionsPage('footerCustomSheet');
const footerCustomBack = $('footerCustomBack');
if (footerCustomBack) footerCustomBack.onclick = () => showOptionsPage('readingOptions');
$('settingsDone').onclick = $('motionDone').onclick = () => {
  setHud(false);
  closeSheet('moreSheet');
};
const footerCustomDone = $('footerCustomDone');
if (footerCustomDone) footerCustomDone.onclick = $('settingsDone').onclick;
document.querySelectorAll('[data-choice]').forEach(btn => {
  btn.onclick = () => {
    const key = btn.parentElement.id;
    const value = btn.dataset.choice;
    const s = state.settings;
    if (key === 'footerPreset') {
      [s.showTopStatus, s.showClock, s.showProgress] = footerPresets[value];
      s.showLine = false;
    } else {
      s[key] = value;
    }
    persistSettings();
  };
});
const switchSettings = {
  pullBookmark: 'pullBookmark', pinchFont: 'pinchFont', swipeProgress: 'swipeProgress', twoTapNight: 'twoTapNight',
  volTurn: 'volumeTurn', keepScreen: 'keepScreenOn', tapLeftNext: 'tapLeftNext',
  showTopStatus: 'showTopStatus', showClock: 'showClock', showProgress: 'showProgress',
  showLine: 'showLine', followSysDark: 'followSystemDark', motion: 'motion', haptic: 'haptic'
};
for (const [id, key] of Object.entries(switchSettings)) {
  $(id + 'Switch').onclick = () => {
    state.settings[key] = !state.settings[key];
    triggerHapticTick();
    persistSettings();
  };
}
$('bionicSwitch').onclick = toggleBionicInPlace;

// Drawer & Modal controls
$('tabTocBtn').onclick = () => openDrawer('toc', false);
$('tabBookmarks').onclick = () => openDrawer('bookmark', false);
$('tabAnnBtn').onclick = () => openDrawer('ann', false);
const tocSortBtn = $('tocSortBtn');
if (tocSortBtn) {
  tocSortBtn.onclick = () => {
    state.tocReversed = !state.tocReversed;
    renderDrawerList();
  };
}
const drawerSearchInput = $('drawerSearchInput');
if (drawerSearchInput) {
  drawerSearchInput.addEventListener('input', () => {
    const q = drawerSearchInput.value.trim();
    state.searchQuery = q;
    clearTimeout(searchTimer);
    if (state.searchLoading && bridge && bridge.searchBook) bridge.searchBook('');
    if (!q || state.drawerTab !== 'toc') {
      state.searchResults = [];
      state.searchLoading = false;
      renderDrawerList();
      return;
    }
    state.searchLoading = true;
    renderDrawerList();
    searchTimer = setTimeout(() => {
      if (bridge && bridge.searchBook) {
        bridge.searchBook(q);
      }
    }, 220);
  });
}
const drawerSearchClear = $('drawerSearchClear');
if (drawerSearchClear) {
  drawerSearchClear.onclick = () => {
    clearTimeout(searchTimer);
    if (state.searchLoading && bridge && bridge.searchBook) bridge.searchBook('');
    state.searchQuery = '';
    state.searchResults = [];
    state.searchLoading = false;
    if (drawerSearchInput) drawerSearchInput.value = '';
    renderDrawerList();
  };
}

// Latch direction once. A gesture that starts in a scrolled list always
// belongs to the list, including when that gesture reaches its top.
function bindPanelDrag(panel, close) {
  const drawer = panel.classList.contains('rb-drawer');
  let start = null;
  let dragging = false;
  let offset = 0;
  let frame = 0;
  function paint() {
    frame = 0;
    panel.style.transform = 'translate3d(0,' + offset + 'px,0)';
  }
  function finish(cancelled) {
    start = null;
    if (!dragging) return;
    dragging = false;
    cancelAnimationFrame(frame);
    frame = 0;
    const dismiss = !cancelled && offset >= 68;
    // Remove the inline override and set the destination in one style update.
    // The transition starts at the last painted offset, without snapping back.
    panel.classList.remove('is-dragging');
    panel.style.removeProperty('transform');
    if (dismiss) close();
    offset = 0;
  }
  panel.addEventListener('touchstart', e => {
    finish(true);
    if (e.touches.length !== 1 || e.target.closest('input, textarea, select, [contenteditable], .rb-cap-slider')) return;
    const handle = e.target.closest('.rb-sheet-grabber, .rb-sheet-head, .rb-drawer-head, .rb-dock-bar, .rb-panel-title');
    if (!handle) {
      // Only the drawer header and grabber can dismiss it, even when the list fits on screen.
      if (drawer) return;
      for (let node = e.target; node && node !== panel.parentElement; node = node.parentElement) {
        if (node.scrollTop > 0) return;
      }
    }
    const touch = e.touches[0];
    start = { x: touch.clientX, y: touch.clientY };
  }, { passive: true });
  panel.addEventListener('touchmove', e => {
    if (!start) return;
    if (e.touches.length !== 1) return finish(true);
    const dx = e.touches[0].clientX - start.x;
    const dy = e.touches[0].clientY - start.y;
    if (!dragging) {
      if (e.target.closest('#openBackground') && Math.hypot(dx, dy) < rowSlop) return;
      if (Math.max(Math.abs(dx), Math.abs(dy)) < 6) return;
      // Drawer handles have touch-action: none. After a fling Chromium can
      // still mark their first move non-cancelable.
      if (dy <= Math.abs(dx) || (!drawer && !e.cancelable)) {
        start = null;
        return;
      }
      dragging = true;
      panel.classList.add('is-dragging');
    }
    if (e.cancelable) e.preventDefault();
    offset = Math.max(0, dy);
    if (!frame) frame = requestAnimationFrame(paint);
  }, { passive: false });
  panel.addEventListener('touchend', () => finish(false), { passive: true });
  panel.addEventListener('touchcancel', () => finish(true), { passive: true });
}
bindPanelDrag($('bottomHud'), () => setHud(false));
document.querySelectorAll('.rb-sheet-backdrop').forEach(bd => {
  const panel = bd.querySelector('.rb-sheet');
  if (panel) bindPanelDrag(panel, () => closeSheet(bd.id));
});
document.querySelectorAll('[data-close]').forEach(btn => {
  btn.onclick = () => closeSheet(btn.dataset.close);
});
document.querySelectorAll('.rb-sheet-backdrop').forEach(bd => {
  bd.addEventListener('click', (e) => {
    if (e.target === bd) closeSheet(bd.id);
  });
});

$('selHighlightBtn').onclick = () => saveSelectedAnnotation('highlight', '', '');
$('selNoteBtn').onclick = () => {
  if (!state.pendingSel) return;
  state.editingAnnId = null;
  state.draftNoteTarget = {
    chapter: currentChapterKey(),
    quote: state.pendingSel.quote,
    start: state.pendingSel.start,
    end: state.pendingSel.end
  };
  $('noteModalTitle').textContent = '写想法';
  $('noteQuotePreview').textContent = state.pendingSel.quote;
  $('noteTextarea').value = '';
  $('noteDeleteBtn').hidden = true;
  openSheet('noteModal');
  setTimeout(() => $('noteTextarea')?.focus(), 80);
};
async function copyReaderText(text, message) {
  try {
    if (bridge && bridge.copyText && bridge.copyText(text)) return showToast(message, 'ok');
    await navigator.clipboard.writeText(text);
    showToast(message, 'ok');
  } catch (_) {
    showToast('复制失败，请重试', 'err');
  }
}

$('selCopyBtn').onclick = () => {
  if (state.pendingSel && state.pendingSel.quote) {
    const text = state.pendingSel.quote;
    copyReaderText(text, '已复制');
  }
  state.pendingSel = null;
  window.getSelection()?.removeAllRanges();
  hideSelectionBar();
};

function escapeTextHtml(s) {
  return String(s || '').replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');
}

function switchLookupTab(tab) {
  const isSearch = tab === 'search';
  lookupSearchMode = isSearch;
  $('lookupTabDict').classList.toggle('is-active', !isSearch);
  $('lookupTabSearch').classList.toggle('is-active', isSearch);
  $('lookupDictPane').hidden = isSearch;
  $('lookupSearchPane').hidden = !isSearch;
  if (isSearch && lookupTargetQuery) {
    runLookupBookSearch(lookupTargetQuery);
  }
}

function runLookupBookSearch(q) {
  const clean = String(q || '').trim();
  const listEl = $('lookupSearchList');
  if (!clean || !listEl) return;
  lookupSearchLoading = true;
  state.searchQuery = clean;
  listEl.innerHTML = '<div class="rb-lookup-empty">正在检索本书…</div>';
  if (bridge && bridge.searchBook) {
    bridge.searchBook(clean);
  }
}

function renderLookupSearchHits(q, results) {
  const listEl = $('lookupSearchList');
  if (!listEl) return;
  lookupSearchLoading = false;
  const hits = Array.isArray(results) ? results : [];
  if (!hits.length) {
    listEl.innerHTML = `<div class="rb-lookup-empty">书中未找到「${escapeTextHtml(q)}」</div>`;
    return;
  }
  listEl.replaceChildren();
  hits.slice(0, 20).forEach(hit => {
    const btn = document.createElement('button');
    btn.type = 'button';
    btn.className = 'rb-search-row';
    const chap = document.createElement('div');
    chap.className = 'rb-search-chap';
    chap.textContent = searchTitle(hit);
    const snip = document.createElement('div');
    snip.className = 'rb-search-snip';
    const raw = String(hit.snippet || '');
    const hitQ = String(hit.query || q);
    const pos = raw.toLowerCase().indexOf(hitQ.toLowerCase());
    if (pos >= 0) {
      snip.append(
        document.createTextNode(raw.slice(0, pos)),
        Object.assign(document.createElement('mark'), { className: 'rb-search-hit', textContent: raw.slice(pos, pos + hitQ.length) }),
        document.createTextNode(raw.slice(pos + hitQ.length))
      );
    } else {
      snip.textContent = raw;
    }
    btn.append(chap, snip);
    btn.onclick = () => {
      closeSheet('lookupSheet');
      recordJumpOrigin();
      setHud(false);
      state.progressTouched = true;
      openChapter(hit.chapterIndex || 0, { offset: hit.offset || 0, context: hitQ }, false, 0, { flashAnchor: true });
    };
    listEl.append(btn);
  });
}

function renderLookupDictResult(res) {
  const body = $('lookupDictBody');
  const phEl = $('lookupPhonetic');
  if (!body) return;
  if (res && res.phonetic) {
    phEl.textContent = res.phonetic;
    phEl.hidden = false;
  } else if (phEl) {
    phEl.hidden = true;
  }
  if (!res || !res.ok) {
    body.innerHTML = `<div class="rb-lookup-empty">${escapeTextHtml((res && res.message) || '暂无释义')}</div>`;
    return;
  }
  const parts = [];
  if (Array.isArray(res.glosses) && res.glosses.length) {
    parts.push('<div class="rb-lookup-sec"><div class="rb-lookup-sec-title">简明释义</div>'
      + res.glosses.map(g => `<div class="rb-lookup-gloss"><strong>${escapeTextHtml(g.entry)}</strong>${escapeTextHtml(g.explain)}</div>`).join('')
      + '</div>');
  }
  if (Array.isArray(res.definitions) && res.definitions.length) {
    parts.push('<div class="rb-lookup-sec"><div class="rb-lookup-sec-title">英英释义</div>'
      + res.definitions.map(d => `<div class="rb-lookup-gloss">${d.pos ? `<span class="rb-lookup-pos">${escapeTextHtml(d.pos)}</span>` : ''}${escapeTextHtml(d.text)}${d.example ? `<div class="rb-lookup-example">${escapeTextHtml(d.example)}</div>` : ''}</div>`).join('')
      + '</div>');
  }
  if (res.baike && res.baike.summary) {
    parts.push('<div class="rb-lookup-sec"><div class="rb-lookup-sec-title">百科参考</div>'
      + `<div class="rb-lookup-baike-summary">${escapeTextHtml(res.baike.summary)}</div></div>`);
  }
  body.innerHTML = parts.length ? parts.join('') : '<div class="rb-lookup-empty">暂无释义</div>';
}

function openLookupForText(rawText) {
  const clean = String(rawText || '').trim();
  if (!clean) return;
  lookupTargetQuery = clean;
  $('lookupWordTitle').textContent = clean.length > 22 ? clean.slice(0, 22) + '…' : clean;
  $('lookupPhonetic').hidden = true;
  $('lookupGoSearchLabel').textContent = `在本书中搜索「${clean.length > 10 ? clean.slice(0, 10) + '…' : clean}」`;
  $('lookupOpenDrawerLabel').textContent = `在完整搜索中打开「${clean.length > 10 ? clean.slice(0, 10) + '…' : clean}」`;
  $('lookupDictBody').innerHTML = '<div class="rb-lookup-empty">正在查询词典…</div>';
  switchLookupTab('dict');
  openSheet('lookupSheet');
  const reqId = ++lookupReqSeq;
  if (bridge && bridge.lookupWord) {
    bridge.lookupWord(reqId, clean);
  } else {
    renderLookupDictResult({ ok: false, message: '词典查询仅支持在 LegadoBox 手机版中使用' });
  }
}

if ($('selLookupBtn')) {
  $('selLookupBtn').onclick = () => {
    const sel = state.pendingSel;
    if (!sel || !sel.quote) return;
    state.pendingSel = null;
    window.getSelection()?.removeAllRanges();
    hideSelectionBar();
    openLookupForText(sel.quote);
  };
}
if ($('lookupTabDict')) $('lookupTabDict').onclick = () => switchLookupTab('dict');
if ($('lookupTabSearch')) $('lookupTabSearch').onclick = () => switchLookupTab('search');
if ($('lookupGoSearchBtn')) $('lookupGoSearchBtn').onclick = () => switchLookupTab('search');
if ($('lookupOpenDrawerBtn')) {
  $('lookupOpenDrawerBtn').onclick = () => {
    const q = lookupTargetQuery;
    closeSheet('lookupSheet');
    openDrawer('toc', false);
    const inp = $('drawerSearchInput');
    if (inp) {
      inp.value = q;
      $('drawerSearchClear').hidden = !q;
      state.searchQuery = q;
      state.searchLoading = true;
      renderDrawerList();
      bridge && bridge.searchBook && bridge.searchBook(q);
    }
  };
}
const noteCopyBtn = $('noteCopyBtn');
if (noteCopyBtn) {
  noteCopyBtn.onclick = () => {
    const text = ($('noteQuotePreview') && $('noteQuotePreview').textContent) || '';
    if (!text) return;
    copyReaderText(text, '已复制原文');
  };
}
$('noteSaveBtn').onclick = () => {
  const note = $('noteTextarea').value.trim();
  const kind = note ? 'note' : 'highlight';
  const targetId = state.editingAnnId;
  const draft = state.draftNoteTarget;
  if (saveSelectedAnnotation(kind, note, targetId, draft)) closeSheet('noteModal');
};
$('noteDeleteBtn').onclick = () => {
  if (!state.editingAnnId || !bridge || !bridge.deleteAnnotation) return;
  const updated = JSON.parse(bridge.deleteAnnotation(state.editingAnnId));
  if (!Array.isArray(updated)) return showToast('删除失败，请重试', 'err');
  state.annotations = updated;
  closeSheet('noteModal');
  refreshChapterMarksInPlace();
  markSyncPendingIfOnline();
};


const bjOverwrite = $('backJumpOverwriteBtn');
if (bjOverwrite) {
  bjOverwrite.onclick = () => {
    const act = state.pendingBackJumpAction;
    state.pendingBackJumpAction = null;
    closeSheet('backJumpModal');
    if (!act) return;
    if (!savePosition(act.cur)) return;
    state.progressTouched = false;
    if (act.mode === 'exit') executeCloseReader(false);
    else executeSyncNow();
  };
}
const bjRestore = $('backJumpRestoreBtn');
if (bjRestore) {
  bjRestore.onclick = () => {
    const act = state.pendingBackJumpAction;
    state.pendingBackJumpAction = null;
    closeSheet('backJumpModal');
    if (!act || !act.ref) return;
    if (!openChapter(act.ref.chapterIndex || 0, act.ref, false, 0, { flashAnchor: true })) return;
    if (!savePosition(act.ref)) return;
    state.lastJumpFrom = null;
    updateStatusStrip();
    state.progressTouched = false;
    showToast('已回到上次位置', 'ok');
  };
}
const bjLocalOnly = $('backJumpLocalOnlyBtn');
if (bjLocalOnly) {
  bjLocalOnly.onclick = () => {
    const act = state.pendingBackJumpAction;
    state.pendingBackJumpAction = null;
    closeSheet('backJumpModal');
    if (!act) return;
    if (!savePosition(act.cur, true)) return;
    state.progressTouched = false;
    if (act.mode === 'exit') executeCloseReader(true);
  };
}
