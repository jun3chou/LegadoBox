// Touch & Tap gestures (drag-follow paged + cover slide + anti-conflict brightness)
let touchStartX = 0, touchStartY = 0, touchTime = 0, draggingBright = false, brightStart = 0.5;
let brightCandidate = false, dragAxis = '', pageDragging = false, lastDragDx = 0;
let selActiveBeforeTap = false, selDismissedAt = 0;

function hasActiveSelection() {
  const sel = window.getSelection();
  return !!(state.pendingSel || isSheetOpen('selBar') || (sel && !sel.isCollapsed));
}

function dismissActiveSelection(recordCooldown) {
  clearTimeout(selCheckTimer);
  lastSelKey = '';
  syncSelectionActive(false);
  state.pendingSel = null;
  selDismissedAt = recordCooldown ? Date.now() : 0;
  const sel = window.getSelection();
  if (sel && !sel.isCollapsed) sel.removeAllRanges();
  hideSelectionBar();
}

$('viewport').addEventListener('mousedown', () => {
  selActiveBeforeTap = hasActiveSelection();
}, { passive: true });

// No timer or second-finger wait on the single-touch path. Only take
// ownership after a second contact or a directional drag.
let gesture = null;
let suppressGestureClick = false;
let previewFrame = 0;
let pullCandidate = false;
let rebound = null;

function readingTouch(type, handler, passive) {
  for (const id of ['viewport', 'runningHead', 'statusStrip']) {
    $(id).addEventListener(type, handler, { passive });
  }
}

function gestureHint(title, text = '', ratio = null, size = null) {
  const el = $('gestureHint');
  el.classList.remove('is-brightness');
  el.classList.toggle('is-seeking', ratio !== null);
  el.classList.toggle('is-sizing', size !== null);
  $('gestureTitle').style.fontSize = size ? size + 'px' : '';
  el.classList.add('is-visible');
  $('gestureTitle').textContent = title;
  $('gestureText').textContent = text;
  $('seekRail').hidden = ratio === null;
  if (ratio !== null) $('seekRail').firstElementChild.style.transform = 'scaleX(' + ratio + ')';
}

function stopRebound() {
  if (!rebound) return;
  rebound.cancel();
  rebound = null;
}

function clearGesture() {
  if (!gesture) return;
  cancelAnimationFrame(previewFrame);
  previewFrame = 0;
  if (gesture.kind === 'bookmark') {
    const page = $('readerPage');
    renderBookmark();
    const transform = page.style.transform;
    page.style.removeProperty('transform');
    if (transform && state.settings.motion && !reducedMotion.matches && page.animate) {
      rebound = page.animate([{ transform }, { transform: 'translateY(0)' }],
        { duration: 220, easing: 'cubic-bezier(.22,.7,.2,1)' });
    }
  }
  gesture = null;
  const hint = $('gestureHint');
  hint.classList.remove('is-visible', 'is-brightness');
}

function startTwoTouch(e) {
  const interrupted = gesture || dragAxis || nativeCurlActive;
  if (pageDragging && !nativeCurlActive) setStageX(-state.pageIndex * state.pageStep, true);
  pageDragging = draggingBright = brightCandidate = false;
  clearGesture();
  suppressGestureClick = true;
  gesture = { kind: 'cancel' };
  if (interrupted || e.touches.length !== 2 || state.hudOpen || selActiveBeforeTap ||
      (!state.settings.pinchFont && !state.settings.twoTapNight)) return;
  const [a, b] = e.touches;
  if (a.target.closest('a, mark, button, #scrollNav') || b.target.closest('a, mark, button, #scrollNav')) return;
  gesture = {
    kind: 'two', chapter: state.chapterIndex, a, b, tap: true,
    distance: Math.hypot(a.clientX - b.clientX, a.clientY - b.clientY),
    size: state.settings.fontSize
  };
}

function moveTwoTouch(g, touches) {
  if (touches.length !== 2) {
    g.tap = false;
    return;
  }
  const [a, b] = touches[0].identifier === g.a.identifier ? touches : [touches[1], touches[0]];
  if (Math.hypot(a.clientX - g.a.clientX, a.clientY - g.a.clientY) > 10 ||
      Math.hypot(b.clientX - g.b.clientX, b.clientY - g.b.clientY) > 10) g.tap = false;
  const change = Math.hypot(a.clientX - b.clientX, a.clientY - b.clientY) - g.distance;
  if (!g.pinching && Math.abs(change) < 12) return;
  g.tap = false;
  if (!state.settings.pinchFont) return;
  g.pinching = true;
  const size = Math.max(13, Math.min(30, state.settings.fontSize + Math.round(change / 18)));
  if (size === g.size && g.previewed) return;
  g.size = size;
  g.previewed = true;
  gestureHint('字号 ' + size, '', null, size);
}

function moveRibbon(g, dy) {
  const armed = dy >= g.threshold;
  if (armed !== g.armed) {
    if (armed) triggerHapticTick();
    g.armed = armed;
    renderBookmark(armed);
  }
  // Keep the page under the finger, then add resistance beyond the trigger.
  const distance = armed ? g.threshold + Math.min(40, (dy - g.threshold) * .22) : Math.max(0, dy);
  $('readerPage').style.transform = 'translateY(' + distance + 'px)';
}

function moveSeek(g, x, dy) {
  const railInset = Math.min(32, window.innerWidth * .08);
  const ratio = Math.max(0, Math.min(1, (x - railInset) / (window.innerWidth - 2 * railInset)));
  const target = Math.round(ratio * g.max);
  const cancel = dy < -48;
  if (g.target === target && g.cancel === cancel) return;
  g.target = target;
  g.cancel = cancel;
  if (previewFrame) return;
  previewFrame = requestAnimationFrame(() => {
    previewFrame = 0;
    if (gesture !== g) return;
    const fraction = g.target / g.max;
    if (g.cancel) return gestureHint('松手取消跳转', '', fraction);
    const delta = g.scroll ? g.target - $('viewport').scrollTop : 0;
    const snippet = visibleSnippetAt(g.scroll ? 0 : g.target, delta);
    const page = g.scroll ? '本章' : (g.target + 1) + ' / ' + (g.max + 1) + ' 页';
    gestureHint(page + ' · ' + Math.round(fraction * 100) + '%', snippet.context || $('runningChap').textContent, fraction);
  });
}

function finishGesture(e) {
  if (e.cancelable) e.preventDefault();
  if (e.touches.length) return;
  const g = gesture;
  clearGesture();
  if (state.hudOpen || nativeCurlActive || g.chapter !== state.chapterIndex || hasActiveSelection()) return;
  if (g.kind === 'two') {
    if (g.pinching && g.size !== state.settings.fontSize) {
      state.settings.fontSize = g.size;
      persistSettings();
      triggerHapticTick();
    } else if (g.tap && state.settings.twoTapNight && Date.now() - touchTime <= 280) {
      toggleNightMode();
      triggerHapticTick();
    }
  } else if (g.kind === 'bookmark' && g.armed) {
    toggleBookmark();
  } else if (g.kind === 'seek' && !g.cancel) {
    if (!g.scroll) jumpToChapterPage(g.target);
    else {
      recordJumpOrigin();
      $('viewport').scrollTop = g.target;
    }
  }
}

function directionalGesture(e, dx, dy) {
  const s = state.settings;
  const scroll = s.pageMode === 'scroll';
  const pull = pullCandidate && dy > 8 && dy > Math.abs(dx) * 1.35;
  const seek = s.swipeProgress && Math.abs(dx) > 10 && Math.abs(dx) > Math.abs(dy) * 1.4 &&
    (e.currentTarget === $('statusStrip') || touchStartY >= window.innerHeight - 55);
  if ((!pull && !seek) || e.target.closest('a, mark, button:not(#statusRight), #scrollNav')) return null;
  if (pull) {
    const inset = parseFloat(getComputedStyle(document.documentElement).getPropertyValue('--rb-safe-top')) || 0;
    return { kind: 'bookmark', chapter: state.chapterIndex, threshold: Math.max(64, inset + 36) };
  }
  const vp = $('viewport');
  const max = scroll ? vp.scrollHeight - vp.clientHeight : state.totalPages - 1;
  return max > 0 ? { kind: 'seek', chapter: state.chapterIndex, max, scroll } : null;
}

readingTouch('touchstart', e => {
  if (e.touches.length > 1) {
    startTwoTouch(e);
    return;
  }
  suppressGestureClick = false;
  clearGesture();
  stopRebound();
  touchActivity();
  ignoreScrollUntilMs = 0;
  selActiveBeforeTap = hasActiveSelection();
  draggingBright = false;
  brightCandidate = false;
  dragAxis = '';
  pageDragging = false;
  lastDragDx = 0;
  if (e.touches.length !== 1) return;
  const t = e.touches[0];
  touchStartX = t.clientX;
  touchStartY = t.clientY;
  touchTime = Date.now();
  // Avoid Xiaomi/Android system edge-back gesture zone (<22px) and require vertical lock before dragging brightness.
  brightCandidate = e.currentTarget === $('viewport') && state.settings.pageMode !== 'scroll' && t.clientX >= 22 && t.clientX <= 64 && !selActiveBeforeTap && !state.hudOpen;
  // Decide at contact. Scrolling back to the start must not arm a bookmark mid-swipe.
  pullCandidate = state.settings.pullBookmark && !brightCandidate &&
    (state.settings.pageMode !== 'scroll' || e.currentTarget !== $('viewport') || $('viewport').scrollTop <= 0);
  if (brightCandidate && bridge && bridge.getBrightness) {
    brightStart = bridge.getBrightness();
    state.brightness = brightStart;
  }
}, true);

readingTouch('touchmove', e => {
  if (gesture && (gesture.kind === 'two' || gesture.kind === 'cancel')) {
    if (e.cancelable) e.preventDefault();
    if (gesture.kind === 'two') moveTwoTouch(gesture, e.touches);
    return;
  }
  if (e.touches.length !== 1 || selActiveBeforeTap || state.hudOpen || nativeCurlActive) return;
  const sel = window.getSelection();
  if (sel && !sel.isCollapsed) return;
  const t = e.touches[0];
  const dx = t.clientX - touchStartX;
  const dy = t.clientY - touchStartY;

  if (!gesture && !dragAxis && (e.cancelable || state.settings.pageMode !== 'scroll' || e.currentTarget !== $('viewport'))) {
    gesture = directionalGesture(e, dx, dy);
  }
  if (gesture) {
    suppressGestureClick = true;
    if (e.cancelable) e.preventDefault();
    if (gesture.kind === 'bookmark') moveRibbon(gesture, dy);
    else moveSeek(gesture, t.clientX, dy);
    return;
  }
  if (e.currentTarget !== $('viewport')) return;
  if (!dragAxis) {
    if (brightCandidate && Math.abs(dy) > 14 && Math.abs(dy) > Math.abs(dx) * 1.8) {
      dragAxis = 'bright';
      draggingBright = true;
    } else if (state.settings.pageMode !== 'scroll' && Math.abs(dx) > 10 && Math.abs(dx) > Math.abs(dy) * 1.2) {
      dragAxis = 'page';
      pageDragging = true;
      clearSyncAnchorHighlights();
    } else if (Math.abs(dy) > 14 && Math.abs(dy) > Math.abs(dx) * 1.2) {
      dragAxis = 'scroll';
    }
  }

  if (draggingBright && bridge && bridge.setBrightness) {
    e.preventDefault();
    const next = Math.max(0.02, Math.min(1, brightStart - dy / 320));
    state.brightness = next;
    bridge.setBrightness(next);
    syncSlidersToState();
    gestureHint(`亮度 ${Math.round(next * 100)}%`, '', next);
    const hint = $('gestureHint');
    hint.classList.remove('is-seeking');
    hint.classList.add('is-brightness');
    clearTimeout(brightTimer);
    brightTimer = setTimeout(() => {
      hint.classList.remove('is-visible', 'is-brightness');
    }, 900);
    return;
  }

  if (pageDragging && state.settings.pageMode !== 'scroll') {
    e.preventDefault();
    lastDragDx = dx;
    const vpW = $('viewport').clientWidth || window.innerWidth || 390;
    const dir = dx < 0 ? 1 : -1;
    const atEdge = (dir < 0 && state.pageIndex === 0 && state.chapterIndex === 0)
      || (dir > 0 && state.pageIndex >= state.totalPages - 1 && state.chapterIndex + 1 >= state.chapters.length);
    if (!animateTurns()) return;
    const dampedDx = atEdge ? dx * 0.25 : dx;

    if (!state.spread && state.settings.pageMode === 'curl') {
      if (canUseNativeCurl() && canTurnDirection(dir)) {
        startNativeCurl(dir, touchStartX, touchStartY, t.clientX, t.clientY, true);
        pageDragging = false;
        dragAxis = '';
      }
      return;
    } else {
      const stage = $('stage');
      if (stage) {
        stage.style.transition = 'none';
        stage.style.transform = `translateX(${-state.pageIndex * state.pageStep + dampedDx}px)`;
      }
    }
  }
}, false);

readingTouch('touchcancel', () => {
  clearGesture();
  if (pageDragging && !nativeCurlActive) setStageX(-state.pageIndex * state.pageStep, true);
  pageDragging = draggingBright = brightCandidate = false;
  dragAxis = '';
}, true);

readingTouch('touchend', e => {
  if (gesture) return finishGesture(e);
  if (suppressGestureClick || e.currentTarget !== $('viewport') || nativeCurlActive) return;
  if (state.hudOpen || e.changedTouches.length !== 1) return;
  const sel = window.getSelection();
  if (selActiveBeforeTap) {
    dismissActiveSelection(true);
    return;
  }
  if (sel && !sel.isCollapsed) {
    scheduleSelectionBarShow(160);
    return;
  }
  if (draggingBright) {
    draggingBright = false;
    brightCandidate = false;
    dragAxis = '';
    return;
  }
  const t = e.changedTouches[0];
  const dx = t.clientX - touchStartX;
  const dt = Date.now() - touchTime;
  const vpW = $('viewport').clientWidth || window.innerWidth || 390;
  const threshold = Math.min(84, vpW * 0.22);
  const velocity = Math.abs(dx) / Math.max(1, dt);
  const commit = Math.abs(dx) > threshold || (Math.abs(dx) > 28 && velocity > 0.45);

  if (pageDragging && state.settings.pageMode !== 'scroll') {
    pageDragging = false;
    dragAxis = '';
    const dir = dx < 0 ? 1 : -1;
    if (!state.spread && state.settings.pageMode === 'curl') {
      if (commit) turnPage(dir, touchStartX, touchStartY);
      return;
    }
    if (commit && canTurnDirection(dir)) {
      turnPage(dir, touchStartX, touchStartY);
    } else {
      setStageX(-state.pageIndex * state.pageStep, true);
    }
    return;
  }

  const dy = t.clientY - touchStartY;
  if (state.settings.pageMode !== 'scroll' && Math.abs(dx) > 42 && Math.abs(dx) > Math.abs(dy) * 1.4 && dt < 500) {
    turnPage(dx < 0 ? 1 : -1, touchStartX, touchStartY);
  }
}, false);

function tapTurnDirection(x) {
  if (x < window.innerWidth * 0.3) return state.settings.tapLeftNext ? 1 : -1;
  return x > window.innerWidth * 0.7 ? 1 : 0;
}

$('viewport').addEventListener('click', (e) => {
  if (suppressGestureClick || e.target.closest('#scrollNav')) return;
  if (nativeCurlActive) {
    // The preview DOM can contain links or annotations from another page.
    // Only use the tap zone, never activate the obscured content.
    if (state.hudOpen || state.pendingSel || selActiveBeforeTap || hasActiveSelection()) return;
    const dir = tapTurnDirection(e.clientX);
    if (dir) turnPage(dir, e.clientX, e.clientY);
    return;
  }
  touchActivity();
  if (selActiveBeforeTap || state.pendingSel || (selDismissedAt && Date.now() - selDismissedAt < 350)) {
    selActiveBeforeTap = false;
    dismissActiveSelection(false);
    return;
  }
  const sel = window.getSelection();
  if (sel && !sel.isCollapsed) return;
  const link = e.target.closest('a[href]');
  if (link && $('content').contains(link)) {
    e.preventDefault();
    e.stopPropagation();
    if (handleContentLinkClick(link)) return;
  }
  const mark = e.target.closest('mark.rb-hl');
  if (mark) {
    const ann = state.annotations.find(a => a.id === mark.dataset.annId);
    if (ann) {
      state.editingAnnId = ann.id;
      state.draftNoteTarget = null;
      $('noteModalTitle').textContent = ann.note ? '编辑想法' : '添加想法';
      $('noteQuotePreview').textContent = ann.quote || '';
      $('noteTextarea').value = ann.note || '';
      $('noteDeleteBtn').hidden = false;
      openSheet('noteModal');
      return;
    }
  }
  if (state.hudOpen) {
    setHud(false);
    return;
  }
  if (state.settings.pageMode !== 'scroll') {
    const dir = tapTurnDirection(e.clientX);
    if (dir) { turnPage(dir, e.clientX, e.clientY); return; }
  }
  setHud(true);
});

$('viewport').addEventListener('scroll', () => {
  touchActivity();
  if (state.settings.pageMode === 'scroll') {
    if (Date.now() >= ignoreScrollUntilMs) {
      clearSyncAnchorHighlights();
      initialRestoreAnchor = null;
      state.progressTouched = true;
      scheduleSaveProgress();
    }
    if (!scrollFrame) scrollFrame = requestAnimationFrame(() => {
      scrollFrame = 0;
      // During an unfinished scroll keep a cheap text anchor. Defer UTF-8
      // conversion and uniqueness checks until rotation or the normal save.
      if (!initialRestoreAnchor && !readingPosition && saveTimer && state.settings.pageMode === 'scroll') {
        const { charOffset, context } = visibleSnippetAt(0, 0);
        scrollCandidate = { charOffset, context, finished: atBookEnd() };
      }
      updateStatusStrip();
    });
  }
}, { passive: true });

document.addEventListener('selectionchange', () => {
  clearTimeout(selCheckTimer);
  const key = getContentSelectionKey();
  if (!key) {
    lastSelKey = '';
    syncSelectionActive(false);
    hideSelectionBar();
    state.pendingSel = null;
    return;
  }
  syncSelectionActive(true);
  if (key !== lastSelKey) {
    lastSelKey = key;
    hideSelectionBar();
  }
  scheduleSelectionBarShow(450);
});
