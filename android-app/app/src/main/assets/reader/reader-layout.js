function buildTextMap() {
  const content = $('content');
  const group = tocGroups?.[state.chapterIndex];
  const anchors = new Map();
  if (group) {
    for (const row of group) {
      row.start = 0;
      row.segment = 0;
      if (row.fragment) anchors.set(row.fragment, row);
    }
  }
  const walker = document.createTreeWalker(content, NodeFilter.SHOW_TEXT | (anchors.size ? NodeFilter.SHOW_ELEMENT : 0));
  const map = [];
  let full = '';
  let norm = '';
  const normToPlain = [];
  let node;
  while ((node = walker.nextNode())) {
    if (node.nodeType === Node.ELEMENT_NODE) {
      const key = node.id || node.getAttribute('name');
      const row = anchors.get(key);
      if (row) {
        // Converted MOBI uses empty <a id="..."></a> before the heading.
        row.start = full.length;
        row.segment = map.length;
        anchors.delete(key);
      }
      continue;
    }
    const val = node.nodeValue || '';
    if (!val) continue;
    const start = full.length;
    for (let i = 0; i < val.length; i++) {
      const ch = val[i];
      if (!/\s/.test(ch)) {
        norm += ch;
        normToPlain.push(start + i);
      }
    }
    full += val;
    map.push({ node, start, end: full.length });
  }
  state.plainText = full;
  state.normText = norm;
  state.normToPlain = normToPlain;
  state.textMap = map;
  if (group) {
    for (const row of group) {
      if (!row.start) continue;
      while (row.start < full.length && /\s/.test(full[row.start])) row.start++;
      while (map[row.segment]?.end <= row.start) row.segment++;
      if (!map[row.segment]) row.start = 0;
    }
  }
}

function resolveRangeFromOffsets(startOff, endOff) {
  const map = state.textMap;
  if (!map.length) return null;
  let startNode = null, startLocal = 0, endNode = null, endLocal = 0;
  for (const seg of map) {
    // At a paragraph/column boundary the previous text node contributes
    // a zero-width rectangle on the previous page. Use a half-open range.
    if (!startNode && (startOff < seg.end || (startOff === seg.end && startOff === endOff))) {
      startNode = seg.node;
      startLocal = Math.max(0, startOff - seg.start);
    }
    if (endOff <= seg.end) {
      endNode = seg.node;
      endLocal = Math.max(0, endOff - seg.start);
      break;
    }
  }
  if (!startNode || !endNode) return null;
  const range = document.createRange();
  range.setStart(startNode, Math.min(startLocal, startNode.nodeValue.length));
  range.setEnd(endNode, Math.min(endLocal, endNode.nodeValue.length));
  return range;
}

function resolveAnnotationChapterIndex(ann) {
  const chap = (ann && ann.chapter ? String(ann.chapter) : '').trim();
  if (!chap) return 0;
  const slash = chap.lastIndexOf('/');
  if (slash >= 0) {
    const tail = chap.slice(slash + 1);
    if (/^\d+$/.test(tail)) return Number(tail);
  }
  if (/^\d+$/.test(chap)) return Number(chap);
  const normChap = chap.replace(/\\/g, '/').replace(/^\/+/, '');
  for (let i = 0; i < state.chapters.length; i++) {
    const c = state.chapters[i];
    if (c.path) {
      const p = String(c.path).replace(/\\/g, '/').replace(/^\/+/, '');
      if (p === normChap || p.endsWith('/' + normChap) || normChap.endsWith('/' + p)) return i;
    }
    if (c.title && String(c.title).trim() === chap) return i;
  }
  return -1;
}

function findQuoteSpanInChapter(ann) {
  const quote = ann.quote ? String(ann.quote).trim() : '';
  if (quote) {
    let s = ann.start || 0;
    let e = ann.end || 0;
    if (e > s && s >= 0 && e <= state.plainText.length && state.plainText.slice(s, e) === quote) {
      return { s, e };
    }
    const byteStart = utf8ByteOffsetToCharIndex(state.plainText, s);
    if (state.plainText.slice(byteStart, byteStart + quote.length) === quote) {
      return { s: byteStart, e: byteStart + quote.length };
    }
    const exactIdx = state.plainText.indexOf(quote);
    if (exactIdx >= 0) {
      return { s: exactIdx, e: exactIdx + quote.length };
    }
    const normQ = quote.replace(/\s+/g, '');
    if (normQ && state.normText) {
      const ns = state.normText.indexOf(normQ);
      if (ns >= 0) {
        const ps = state.normToPlain[ns];
        const pe = state.normToPlain[ns + normQ.length - 1] + 1;
        if (ps !== undefined && pe > ps) return { s: ps, e: pe };
      }
      if (normQ.length >= 12) {
        const head = normQ.slice(0, 12);
        const tail = normQ.slice(-8);
        const hs = state.normText.indexOf(head);
        if (hs >= 0) {
          const ts = state.normText.indexOf(tail, hs + head.length);
          if (ts >= 0 && (ts + tail.length - hs) <= normQ.length * 2 + 80) {
            const ps = state.normToPlain[hs];
            const pe = state.normToPlain[ts + tail.length - 1] + 1;
            if (ps !== undefined && pe > ps) return { s: ps, e: pe };
          }
        }
      }
    }
    return null;
  }
  if ((ann.end || 0) > (ann.start || 0) && (ann.start || 0) < state.plainText.length) {
    return { s: ann.start, e: Math.min(ann.end, state.plainText.length) };
  }
  return null;
}

function wrapPlainSpanWithMark(s, e, ann) {
  // Wrap per overlapping text-node segment so multi-paragraph quotes never break DOM structure.
  const hits = [];
  for (const seg of state.textMap) {
    if (seg.end <= s || seg.start >= e) continue;
    const localStart = Math.max(0, s - seg.start);
    const localEnd = Math.min(seg.node.nodeValue.length, e - seg.start);
    if (localEnd > localStart) {
      hits.push({ node: seg.node, localStart, localEnd });
    }
  }
  for (let i = hits.length - 1; i >= 0; i--) {
    const h = hits[i];
    try {
      const range = document.createRange();
      range.setStart(h.node, h.localStart);
      range.setEnd(h.node, h.localEnd);
      const mark = document.createElement('mark');
      mark.className = 'rb-hl' + (ann.note ? ' is-note' : '');
      mark.dataset.annId = ann.id;
      mark.appendChild(range.extractContents());
      range.insertNode(mark);
    } catch (_) {}
  }
}

function applyAnnotationsToChapter() {
  curlLayout++;
  const chapKey = currentChapterKey();
  const candidates = state.annotations.filter(a => {
    if (a.deleted || isBookmark(a)) return false;
    if (chapKey && a.chapter === chapKey) return true;
    const resolvedIdx = resolveAnnotationChapterIndex(a);
    if (resolvedIdx === state.chapterIndex) return true;
    if (resolvedIdx === -1 && a.quote) return true;
    return false;
  });
  if (!candidates.length) return;

  const resolved = [];
  for (const ann of candidates) {
    const span = findQuoteSpanInChapter(ann);
    if (span && span.e > span.s) {
      resolved.push({ ann, s: span.s, e: span.e });
    }
  }
  if (!resolved.length) return;
  resolved.sort((a, b) => b.s - a.s);
  for (const item of resolved) {
    wrapPlainSpanWithMark(item.s, item.e, item.ann);
  }
  buildTextMap();
}

function currentChapterKey() {
  if (state.progress && state.progress.chapter && state.progress.chapter.includes('/')) {
    const prefix = state.progress.chapter.slice(0, state.progress.chapter.lastIndexOf('/') + 1);
    return prefix + state.chapterIndex;
  }
  return String(state.chapterIndex);
}

function stripDuplicateLeadingTitle(title) {
  const normTitle = String(title || '').replace(/\s+/g, '');
  if (!normTitle) return;
  const content = $('content');
  let container = content;
  while (container) {
    let firstEl = null;
    for (const child of container.children) {
      if (child.textContent && child.textContent.trim()) {
        firstEl = child;
        break;
      }
    }
    if (!firstEl) return;
    const tag = firstEl.tagName;
    if (tag === 'DIV' || tag === 'SECTION' || tag === 'HEADER') {
      const inner = firstEl.textContent.replace(/\s+/g, '');
      if (inner === normTitle) {
        firstEl.remove();
        return;
      }
      container = firstEl;
      continue;
    }
    const normText = firstEl.textContent.replace(/\s+/g, '');
    if (normText === normTitle && (tag === 'H1' || tag === 'H2' || tag === 'H3' || tag === 'H4' || tag === 'P')) {
      firstEl.remove();
    }
    return;
  }
}

function isStandaloneSectionText(text) {
  const t = (text || '').trim();
  if (!t || t.length > 28) return false;
  if (/[。！？，、；：“”"'.,!?;:]$/.test(t)) return false;
  return /^[一二三四五六七八九十百千万零〇两兩]{1,5}$/.test(t)
    || /^[（(][一二三四五六七八九十百0-9]{1,4}[）)]$/.test(t)
    || /^(?:\d{1,3}|[IVXLCDM]{1,6})$/.test(t)
    || /^第[一二三四五六七八九十百千万零〇0-9]{1,6}[节回篇部幕辑卷](?:[\s：:·\-—].*)?$/.test(t);
}

function hasBlockChild(el) {
  const re = /^(H1|H2|H3|H4|H5|H6|P|DIV|SECTION|ARTICLE|BLOCKQUOTE|UL|OL|LI|TABLE|FIGURE|PRE|ASIDE)$/;
  for (let i = 0; i < el.children.length; i++) {
    if (re.test(el.children[i].tagName)) return true;
  }
  return false;
}

function markFootnoteImages(content) {
  if (!content.querySelector('img')) return;
  for (const link of content.querySelectorAll('a[href*="#"]')) {
    const href = link.getAttribute('href');
    if (!href.startsWith('#') && !href.startsWith('https://reader.local/book-res/')) continue;
    const label = link.textContent.trim();
    const numbered = /^(?:\[\s*\d+\s*\]|【\s*\d+\s*】)$/.test(label);
    let img = link.querySelector('img');
    if (!img && numbered) {
      // Keep a separate icon and its number on one line and in one tap target.
      let prev = link.previousSibling;
      if (!prev && link.parentElement.tagName === 'SUP') prev = link.parentElement.previousSibling;
      while (prev?.nodeType === Node.TEXT_NODE && !prev.textContent.trim()) prev = prev.previousSibling;
      if (prev?.nodeName === 'IMG' && !prev.closest('figure')) {
        img = prev;
        link.prepend(img);
      }
    }
    if (!img) continue;
    const note = img.closest('sup, [role="doc-noteref"], [epub\\:type~="noteref"]')
      || /^(注|注释|脚注)$/.test(img.alt) || /#(?:fn|footnote|endnote|note)[-_]?\d+$/i.test(href);
    if (!numbered && !note) continue;
    img.classList.add('rb-footnote-icon');
    link.classList.add('rb-footnote-ref');
  }
}

function markSectionBreaks() {
  const content = $('content');
  if (!content) return;
  const nodes = content.querySelectorAll('h1,h2,h3,h4,p,div,blockquote,ul,ol,table,figure,img,hr');
  let seenBodyContent = false;
  for (const el of nodes) {
    if (el.closest('aside')) continue;
    const tag = el.tagName;
    if (tag === 'DIV' && hasBlockChild(el)) continue;
    const text = (el.textContent || '').trim();
    const inlineBreak = el.style && (
      el.style.breakBefore === 'page'
      || el.style.breakBefore === 'column'
      || el.style.pageBreakBefore === 'always'
    );
    const isHeading = (tag === 'H1' || tag === 'H2' || tag === 'H3' || tag === 'H4') && text.length > 0 && text.length <= 60;
    const isShortSec = (tag === 'P' || tag === 'DIV') && isStandaloneSectionText(text);
    if (isHeading || isShortSec || inlineBreak) {
      if (seenBodyContent) {
        el.classList.add('rb-sec-break');
        seenBodyContent = false;
      }
    } else if (text.length > 0 || tag === 'IMG' || el.querySelector('img')) {
      seenBodyContent = true;
    }
  }
}

function setStageX(px, animate) {
  const stage = $('stage');
  if (!stage) return;
  if (animate && animateTurns()) {
    const ms = { slow: 300, normal: 210, fast: 135 }[state.settings.turnSpeed];
    stage.style.transition = 'transform ' + ms + 'ms cubic-bezier(0.22, 1, 0.36, 1)';
    stage.style.transform = `translateX(${px}px)`;
  } else {
    stage.style.transition = 'none';
    stage.style.transform = `translateX(${px}px)`;
    void stage.offsetWidth;
  }
}

function layoutPages() {
  curlLayout++;
  chapAnimSeq++;
  const vp = $('viewport');
  const stage = $('stage');
  const heading = $('chapHead');
  // Move the illustration below titles wide enough to reach the sun.
  const titleWidth = heading.textContent.length * parseFloat(getComputedStyle(heading).fontSize) * 1.06;
  heading.parentElement.classList.toggle('is-long', titleWidth > (vp.clientWidth * 0.62 - state.settings.marginH));
  layoutWidth = window.innerWidth;
  layoutHeight = window.innerHeight;
  const settings = state.settings;
  const scroll = settings.pageMode === 'scroll';
  const width = stage.getBoundingClientRect().width;
  const spreadGap = Math.max(38, settings.marginH + 2);
  state.spread = !scroll && layoutWidth > layoutHeight && settings.landscapeLayout === 'spread'
    && (width - spreadGap) / 2 >= Math.max(200, settings.fontSize * 12);
  $('readerApp').classList.toggle('is-spread', state.spread);
  $('readerApp').classList.toggle('is-curl', settings.pageMode === 'curl' && !state.spread);
  if (scroll) {
    stage.style.transition = 'none';
    stage.style.transform = '';
    state.totalPages = 1;
    updateStatusStrip();
    return;
  }
  const gap = state.spread ? spreadGap : Math.max(24, settings.marginH * 2);
  stage.style.setProperty('--rb-columns', state.spread ? '2' : '1');
  stage.style.setProperty('--rb-col-gap', gap + 'px');
  // A page index represents one screen. Two columns and their gutter
  // occupy the same width as a single page, with one gap between screens.
  state.pageStep = width + gap;
  const totalW = stage.scrollWidth;
  state.totalPages = Math.max(1, Math.ceil((totalW - 2) / state.pageStep));
  if (state.pageIndex >= state.totalPages) state.pageIndex = state.totalPages - 1;
  if (state.pageIndex < 0) state.pageIndex = 0;
  // A delayed font or viewport relayout must not put the origin back
  // underneath a half-open leaf. Keep the saved index unchanged until commit.
  if (nativeCurlOrigin?.preview != null) {
    nativeCurlOrigin.preview = Math.min(nativeCurlOrigin.preview, state.totalPages - 1);
  }
  setStageX(-(nativeCurlOrigin?.preview ?? state.pageIndex) * state.pageStep, false);
  updateStatusStrip();
}

function findClosestIndex(haystack, needle, hintOffset) {
  if (!haystack || !needle) return -1;
  let best = -1;
  let bestDist = Infinity;
  let pos = 0;
  while (pos <= haystack.length - needle.length) {
    const idx = haystack.indexOf(needle, pos);
    if (idx < 0) break;
    const dist = Math.abs(idx - hintOffset);
    if (dist < bestDist) {
      bestDist = dist;
      best = idx;
    }
    pos = idx + 1;
  }
  return best;
}

function findClosestNormPlainIndex(nNeedle, hintPlainOffset) {
  if (!state.normText || !nNeedle) return -1;
  let best = -1;
  let bestDist = Infinity;
  let pos = 0;
  while (pos <= state.normText.length - nNeedle.length) {
    const nIdx = state.normText.indexOf(nNeedle, pos);
    if (nIdx < 0) break;
    const pIdx = state.normToPlain[nIdx];
    if (pIdx !== undefined) {
      const dist = Math.abs(pIdx - hintPlainOffset);
      if (dist < bestDist) {
        bestDist = dist;
        best = pIdx;
      }
    }
    pos = nIdx + 1;
  }
  return best;
}

function utf8ByteLen(str, endIdx) {
  if (!str) return 0;
  const limit = Math.max(0, Math.min(str.length, endIdx == null ? str.length : endIdx));
  let bytes = 0;
  for (let i = 0; i < limit; i++) {
    const code = str.charCodeAt(i);
    if (code < 0x80) {
      bytes += 1;
    } else if (code < 0x800) {
      bytes += 2;
    } else if (code >= 0xD800 && code <= 0xDBFF && i + 1 < limit) {
      const next = str.charCodeAt(i + 1);
      if (next >= 0xDC00 && next <= 0xDFFF) {
        bytes += 4;
        i++;
      } else {
        bytes += 3;
      }
    } else {
      bytes += 3;
    }
  }
  return bytes;
}

function utf8ByteOffsetToCharIndex(str, byteOffset) {
  if (!str || !byteOffset || byteOffset <= 0) return 0;
  let bytes = 0;
  for (let i = 0; i < str.length; i++) {
    if (bytes >= byteOffset) return i;
    const code = str.charCodeAt(i);
    let step = 3;
    let charStep = 1;
    if (code < 0x80) {
      step = 1;
    } else if (code < 0x800) {
      step = 2;
    } else if (code >= 0xD800 && code <= 0xDBFF && i + 1 < str.length) {
      const next = str.charCodeAt(i + 1);
      if (next >= 0xDC00 && next <= 0xDFFF) {
        step = 4;
        charStep = 2;
      }
    }
    if (bytes + step > byteOffset) return i;
    bytes += step;
    if (charStep === 2) i++;
  }
  return str.length;
}

function isSkippedContextNode(node) {
  const parent = node && node.parentElement;
  return !!(parent && parent.closest('rt,rp,aside,sup,script,style'));
}

function getEnclosingTextBlock(node) {
  const content = $('content');
  const blockRe = /^(P|H1|H2|H3|H4|H5|H6|LI|BLOCKQUOTE|PRE|TD|TH|DT|DD|FIGCAPTION)$/;
  let el = node && node.parentElement;
  while (el && el !== content) {
    if (blockRe.test(el.tagName)) return el;
    if (el.tagName === 'DIV' && !hasBlockChild(el)) return el;
    el = el.parentElement;
  }
  return content;
}

function hasBreakBetween(block, nodeA, nodeB) {
  if (!block || !nodeA || !nodeB || nodeA === nodeB) return false;
  try {
    const r = document.createRange();
    r.setStartAfter(nodeA);
    r.setEndBefore(nodeB);
    const frag = r.cloneContents();
    return !!(frag && frag.querySelector && frag.querySelector('br,hr'));
  } catch (_) {
    return false;
  }
}

function extractBlockSnippet(segIdx, localCharIdx) {
  const firstSeg = state.textMap[segIdx];
  if (!firstSeg) return { charOffset: 0, context: '', nonWsLen: 0 };
  const block = getEnclosingTextBlock(firstSeg.node);
  const startLocal = Math.max(0, localCharIdx || 0);
  let raw = (firstSeg.node.nodeValue || '').slice(startLocal);
  let prevNode = firstSeg.node;
  let baseCharOffset = firstSeg.start + startLocal;
  for (let j = segIdx + 1; j < state.textMap.length && raw.length < 64; j++) {
    const nextSeg = state.textMap[j];
    if (isSkippedContextNode(nextSeg.node)) continue;
    if (getEnclosingTextBlock(nextSeg.node) !== block) break;
    if (hasBreakBetween(block, prevNode, nextSeg.node)) break;
    raw += (nextSeg.node.nodeValue || '');
    prevNode = nextSeg.node;
  }
  // Skip leading whitespace while keeping charOffset aligned to the first verbatim char.
  const leadMatch = raw.match(/^[ \t\r\n\u3000\u00A0]+/);
  if (leadMatch) {
    baseCharOffset += leadMatch[0].length;
    raw = raw.slice(leadMatch[0].length);
  }
  // Collapse ASCII whitespace only so ideographic spaces (\u3000) remain intact.
  const collapsed = raw.replace(/[ \t\r\n]+/g, ' ');
  const snippet = collapsed.slice(0, 20).replace(/[ \t\r\n\u3000\u00A0]+$/, '');
  const nonWsLen = snippet.replace(/[ \t\r\n\u3000\u00A0]+/g, '').length;
  return { charOffset: baseCharOffset, context: snippet, nonWsLen, block };
}

function clearSyncAnchorHighlights() {
  clearTimeout(syncAnchorTimer);
  syncAnchorTimer = null;
  const vp = $('viewport');
  if (vp) vp.querySelectorAll('.rb-sync-anchor-hl, .rb-sync-anchor-tag').forEach(el => el.remove());
  const appEl = $('readerApp');
  if (appEl) appEl.querySelectorAll('.rb-sync-anchor-tag').forEach(el => el.remove());
}

function clampAnchorEndToSameBlock(startOff, endOff) {
  const map = state.textMap;
  if (!map || !map.length || endOff <= startOff) return endOff;
  let startIdx = -1;
  for (let i = 0; i < map.length; i++) {
    if (startOff < map[i].end) {
      startIdx = i;
      break;
    }
  }
  if (startIdx < 0) return endOff;
  const startSeg = map[startIdx];
  const block = getEnclosingTextBlock(startSeg.node);
  let clampedEnd = Math.min(endOff, startSeg.end);
  let prevNode = startSeg.node;
  for (let i = startIdx + 1; i < map.length && map[i].start < endOff; i++) {
    const seg = map[i];
    if (isSkippedContextNode(seg.node)) continue;
    if (getEnclosingTextBlock(seg.node) !== block) break;
    if (hasBreakBetween(block, prevNode, seg.node)) break;
    clampedEnd = Math.min(endOff, seg.end);
    prevNode = seg.node;
  }
  return Math.max(startOff + 1, clampedEnd);
}

function flashSyncAnchorRange(startOff, endOff) {
  clearSyncAnchorHighlights();
  const vp = $('viewport');
  if (!vp || endOff <= startOff) return;
  const safeEnd = clampAnchorEndToSameBlock(startOff, endOff);
  requestAnimationFrame(() => {
    const range = resolveRangeFromOffsets(startOff, safeEnd);
    if (!range) return;
    const vpRect = vp.getBoundingClientRect();
    const rects = range.getClientRects();
    const lines = [];
    for (let i = 0; i < rects.length; i++) {
      const rc = rects[i];
      if (rc.width <= 0 || rc.height <= 0) continue;
      if (rc.right < vpRect.left + 2 || rc.left > vpRect.right - 2) continue;
      if (rc.bottom < vpRect.top + 2 || rc.top > vpRect.bottom - 2) continue;
      const visLeft = Math.max(rc.left, vpRect.left + 2);
      const visRight = Math.min(rc.right, vpRect.right - 2);
      if (visRight <= visLeft) continue;
      const last = lines.length > 0 ? lines[lines.length - 1] : null;
      if (last && Math.abs(last.top - rc.top) <= Math.max(6, rc.height * 0.45)) {
        last.left = Math.min(last.left, visLeft);
        last.right = Math.max(last.right, visRight);
        last.top = Math.min(last.top, rc.top);
        last.bottom = Math.max(last.bottom, rc.bottom);
      } else {
        lines.push({ left: visLeft, top: rc.top, right: visRight, bottom: rc.bottom });
      }
    }
    const shown = lines.slice(0, 2);
    if (!shown.length) return;
    for (const ln of shown) {
      const hl = document.createElement('div');
      hl.className = 'rb-sync-anchor-hl';
      hl.style.left = Math.round(ln.left - vpRect.left + vp.scrollLeft - 2) + 'px';
      hl.style.top = Math.round(ln.top - vpRect.top + vp.scrollTop - 1) + 'px';
      hl.style.width = Math.round((ln.right - ln.left) + 4) + 'px';
      hl.style.height = Math.round((ln.bottom - ln.top) + 2) + 'px';
      vp.appendChild(hl);
    }

    const appEl = $('readerPage');
    const appRect = appEl.getBoundingClientRect();
    const tag = document.createElement('div');
    tag.className = 'rb-sync-anchor-tag';
    tag.textContent = '上次读到这里';
    appEl.appendChild(tag);
    const tagW = tag.offsetWidth || 82;
    const tagH = tag.offsetHeight || 22;
    const firstLn = shown[0];
    const topGap = firstLn.top - vpRect.top;
    const anchorX = firstLn.left - appRect.left + Math.min(20, (firstLn.right - firstLn.left) / 2);
    let tagLeft;
    let tagTop;
    if (topGap >= tagH + 10) {
      tagLeft = Math.max(10, Math.min(appRect.width - tagW - 10, anchorX - 18));
      tagTop = firstLn.top - appRect.top - tagH - 6;
    } else {
      const chapEl = $('runningChap');
      const sysEl = $('runningSys');
      const minX = (!appEl.classList.contains('is-chap-top') && chapEl && chapEl.offsetWidth > 0)
        ? Math.round(chapEl.getBoundingClientRect().right - appRect.left + 8)
        : 12;
      const maxX = (sysEl && sysEl.offsetWidth > 0)
        ? Math.round(sysEl.getBoundingClientRect().left - appRect.left - 8)
        : Math.round(appRect.width - 12);
      const avail = maxX - minX;
      if (avail >= tagW) {
        tagLeft = Math.max(minX, Math.min(maxX - tagW, anchorX - 18));
      } else {
        tagLeft = Math.max(10, Math.min(appRect.width - tagW - 10, minX + (avail - tagW) / 2));
      }
      tagTop = Math.max(4, firstLn.top - appRect.top - tagH - 6);
    }
    const arrowX = Math.max(10, Math.min(tagW - 10, anchorX - tagLeft));
    tag.style.left = Math.round(tagLeft) + 'px';
    tag.style.top = Math.round(tagTop) + 'px';
    tag.style.setProperty('--rb-tag-arrow-x', Math.round(arrowX) + 'px');

    syncAnchorTimer = setTimeout(clearSyncAnchorHighlights, 2250);
  });
}

function jumpToProgress(prog, opts) {
  clearSyncAnchorHighlights();
  chapAnimSeq++;
  if (!prog) return;
  const stage = $('stage');
  stage.style.transition = 'none';
  void stage.offsetWidth;
  let rect = null;
  let targetOffset = 0;
  let matchLen = 0;
  if (prog.annId) {
    const marks = document.querySelectorAll('mark.rb-hl[data-ann-id]');
    const hitMarks = [];
    for (const m of marks) {
      if (m.dataset.annId === prog.annId) hitMarks.push(m);
    }
    if (hitMarks.length > 0) {
      const rects = hitMarks[0].getClientRects();
      rect = (rects && rects.length > 0) ? rects[0] : hitMarks[0].getBoundingClientRect();
      clearTimeout(flashTimer);
      hitMarks.forEach(m => m.classList.add('is-flash'));
      flashTimer = setTimeout(() => {
        hitMarks.forEach(m => m.classList.remove('is-flash'));
      }, 1200);
    }
  }
  if (!rect) {
    // prog.offset is a UTF-8 byte offset aligned with kindle-legado.
    targetOffset = prog.tocRow ? prog.tocRow.start
      : prog.bookmark ? bookmarkOffset(prog.bookmark) : utf8ByteOffsetToCharIndex(state.plainText, prog.offset || 0);
    matchLen = Math.min(20, Math.max(1, state.plainText.length - targetOffset));
    if (prog.context && state.plainText) {
      const ctx = prog.context.trim();
      let idx = findClosestIndex(state.plainText, ctx, targetOffset);
      if (idx >= 0) {
        matchLen = Math.max(6, Math.min(ctx.length, 32));
      } else if (ctx.length > 14) {
        idx = findClosestIndex(state.plainText, ctx.slice(0, 14), targetOffset);
        if (idx >= 0) matchLen = Math.max(6, Math.min(ctx.length, 32));
      }
      if (idx < 0 && state.normText) {
        const nctx = ctx.replace(/\s+/g, '');
        const nNeedle = nctx.slice(0, Math.min(18, nctx.length));
        idx = findClosestNormPlainIndex(nNeedle, targetOffset);
        if (idx >= 0) matchLen = Math.max(6, Math.min(nNeedle.length, 28));
      }
      if (idx >= 0) targetOffset = idx;
    }
    const range = resolveRangeFromOffsets(targetOffset, Math.min(targetOffset + 1, state.plainText.length));
    if (!range) return;
    const rects = range.getClientRects();
    rect = (rects && rects.length > 0) ? rects[0] : range.getBoundingClientRect();
  }
  const vpRect = $('viewport').getBoundingClientRect();
  if (state.settings.pageMode === 'scroll') {
    ignoreScrollUntilMs = Date.now() + 200;
    const vp = $('viewport');
    if (targetOffset === 0 && !prog.annId) vp.scrollTop = 0;
    else vp.scrollTop += rect.top - vpRect.top - 8;
  } else if (state.pageStep > 0) {
    const stageRect = stage.getBoundingClientRect();
    const relLeft = rect.left - stageRect.left;
    const p = Math.floor(Math.max(0, relLeft + 4) / state.pageStep);
    state.pageIndex = Math.max(0, Math.min(state.totalPages - 1, p));
    setStageX(-(nativeCurlOrigin?.preview ?? state.pageIndex) * state.pageStep, false);
  }
  updateStatusStrip();
  if (opts && opts.flashAnchor && !prog.annId && state.plainText && matchLen > 0) {
    const appEl = $('readerApp');
    if (appEl && appEl.classList.contains('is-font-loading')) {
      pendingSyncFlash = true;
    } else {
      flashSyncAnchorRange(targetOffset, Math.min(state.plainText.length, targetOffset + matchLen));
    }
  }
}

const BIONIC_STOPWORDS = new Set([
  '的','了','着','过','地','得','在','和','与','及','或','而','但','却','也','都','就','又','再','才',
  '把','被','给','向','从','到','为','以','于','之','啊','呢','吧','吗','呀','哦','嘛','哈','啦','么',
  '这','那','个','只','些','很','更','最','不','没','有','是','我','你','他','她','它','们','们',
  '一个','这种','那种','这个','那个','什么','怎么','因为','所以','但是','可是','如果','时候','已经',
  '就是','还是','或者','而且','并且','只是','不过','虽然','然而','于是','然后','觉得','知道','可以',
  '不会','没有','不是','自己','我们','他们','她们','它们','你们','里边','里面','上面','下面','旁边',
  '这里','那里','这么','那么','那样','这样','起来','出来','过来','进去','下去','一些','一样','一定',
  '一直','正在','曾经','为了','由于','关于','按照','通过','似乎','好像','仿佛','大概','也许','可能'
]);
const bionicSegmenter = (typeof Intl !== 'undefined' && typeof Intl.Segmenter === 'function')
  ? new Intl.Segmenter('zh-CN', { granularity: 'word' })
  : null;
const BIONIC_FALLBACK_RE = /[A-Za-z][A-Za-z0-9'’-]*|[\u4e00-\u9fff]+|[^A-Za-z\u4e00-\u9fff]+/g;

function unwrapBionicSpans() {
  const content = $('content');
  if (!content) {
    state.bionicWrapped = false;
    return;
  }
  const bolds = content.querySelectorAll('b.rb-bio-b');
  if (!bolds.length) {
    state.bionicWrapped = false;
    return;
  }
  const stage = $('stage');
  const prevDisplay = stage ? stage.style.display : '';
  if (stage) stage.style.display = 'none';
  bolds.forEach(b => {
    const parent = b.parentNode;
    if (!parent) return;
    while (b.firstChild) parent.insertBefore(b.firstChild, b);
    parent.removeChild(b);
  });
  content.normalize();
  if (stage) stage.style.display = prevDisplay;
  state.bionicWrapped = false;
}

function appendBionicPrefix(frag, word, boldLen) {
  if (boldLen <= 0 || boldLen >= word.length) {
    const el = document.createElement('b');
    el.className = 'rb-bio-b';
    el.textContent = word;
    frag.appendChild(el);
    return;
  }
  const el = document.createElement('b');
  el.className = 'rb-bio-b';
  el.textContent = word.slice(0, boldLen);
  frag.appendChild(el);
  frag.appendChild(document.createTextNode(word.slice(boldLen)));
}

function buildBionicFragment(text) {
  const frag = document.createDocumentFragment();
  let changed = false;
  let charsSinceAnchor = 99;
  const handleToken = (s, isWord) => {
    if (!s) return;
    if (!isWord) {
      frag.appendChild(document.createTextNode(s));
      if (/[，。！？；：、.!?;:\n]/.test(s)) charsSinceAnchor = 99;
      return;
    }
    const ch = s.charCodeAt(0);
    if (ch >= 0x4e00 && ch <= 0x9fff) {
      const len = s.length;
      if (len === 1) {
        frag.appendChild(document.createTextNode(s));
        charsSinceAnchor += 1;
      } else if (BIONIC_STOPWORDS.has(s) || (len === 2 && /[着了过]$/.test(s))) {
        frag.appendChild(document.createTextNode(s));
        charsSinceAnchor += len;
      } else if (charsSinceAnchor >= 4) {
        const boldLen = len <= 3 ? len : (len === 4 ? 2 : Math.ceil(len * 0.45));
        appendBionicPrefix(frag, s, boldLen);
        changed = true;
        charsSinceAnchor = 0;
      } else {
        frag.appendChild(document.createTextNode(s));
        charsSinceAnchor += len;
      }
    } else if ((ch >= 65 && ch <= 90) || (ch >= 97 && ch <= 122)) {
      const len = s.length;
      if (len <= 1) {
        frag.appendChild(document.createTextNode(s));
      } else {
        const boldLen = len <= 3 ? 1 : Math.ceil(len * 0.45);
        appendBionicPrefix(frag, s, boldLen);
        changed = true;
      }
      charsSinceAnchor = 0;
    } else {
      frag.appendChild(document.createTextNode(s));
    }
  };

  if (bionicSegmenter) {
    for (const seg of bionicSegmenter.segment(text)) {
      handleToken(seg.segment, !!seg.isWordLike);
    }
  } else {
    BIONIC_FALLBACK_RE.lastIndex = 0;
    let m;
    while ((m = BIONIC_FALLBACK_RE.exec(text)) !== null) {
      const s = m[0];
      const ch = s.charCodeAt(0);
      const isWord = (ch >= 0x4e00 && ch <= 0x9fff) || (ch >= 65 && ch <= 90) || (ch >= 97 && ch <= 122);
      handleToken(s, isWord);
    }
  }
  return changed ? frag : null;
}

function buildFragmentFromRanges(text, rangeSpec) {
  if (!text || !rangeSpec) return null;
  const parts = rangeSpec.split(';');
  const frag = document.createDocumentFragment();
  let cursor = 0;
  let changed = false;
  for (let i = 0; i < parts.length; i++) {
    const p = parts[i];
    const comma = p.indexOf(',');
    if (comma <= 0) continue;
    const st = parseInt(p.slice(0, comma), 10);
    const en = parseInt(p.slice(comma + 1), 10);
    if (isNaN(st) || isNaN(en) || st < cursor || en <= st || en > text.length) continue;
    if (st > cursor) {
      frag.appendChild(document.createTextNode(text.slice(cursor, st)));
    }
    const el = document.createElement('b');
    el.className = 'rb-bio-b';
    el.textContent = text.slice(st, en);
    frag.appendChild(el);
    cursor = en;
    changed = true;
  }
  if (!changed) return null;
  if (cursor < text.length) {
    frag.appendChild(document.createTextNode(text.slice(cursor)));
  }
  return frag;
}

function applyBionicToChapter() {
  const content = $('content');
  if (!content) return;
  if (state.bionicWrapped) return;
  const t0 = (typeof performance !== 'undefined' && performance.now) ? performance.now() : Date.now();
  const stage = $('stage');
  const prevDisplay = stage ? stage.style.display : '';
  if (stage) stage.style.display = 'none';
  const walker = document.createTreeWalker(content, NodeFilter.SHOW_TEXT, null);
  const targets = [];
  let node;
  while ((node = walker.nextNode())) {
    const val = node.nodeValue || '';
    if (!val || !/[A-Za-z\u4e00-\u9fff]/.test(val)) continue;
    const parent = node.parentElement;
    if (!parent) continue;
    if (parent.closest('h1,h2,h3,h4,h5,h6,rt,rp,script,style,code,pre,b.rb-bio-b')) continue;
    targets.push(node);
  }
  if (bridge && bridge.segmentBionicBatch && targets.length > 0) {
    const joined = targets.map(n => (n.nodeValue || '').replace(/\u0001/g, ' ')).join('\u0001');
    let specs = [];
    try {
      const raw = bridge.segmentBionicBatch(joined) || '';
      specs = raw.split('|');
    } catch (_) {
      specs = [];
    }
    for (let i = 0; i < targets.length; i++) {
      const textNode = targets[i];
      const spec = i < specs.length ? specs[i] : '';
      if (!spec) continue;
      const frag = buildFragmentFromRanges(textNode.nodeValue || '', spec);
      if (frag && textNode.parentNode) {
        textNode.parentNode.replaceChild(frag, textNode);
      }
    }
  } else {
    for (const textNode of targets) {
      const frag = buildBionicFragment(textNode.nodeValue || '');
      if (frag && textNode.parentNode) {
        textNode.parentNode.replaceChild(frag, textNode);
      }
    }
  }
  if (stage) stage.style.display = prevDisplay;
  state.bionicWrapped = true;
  const t1 = (typeof performance !== 'undefined' && performance.now) ? performance.now() : Date.now();
  try { console.log('[bionic] wrapMs=' + Math.round(t1 - t0) + ' nodes=' + targets.length); } catch (_) {}
}

function toggleBionicInPlace() {
  const next = !state.settings.bionicReading;
  const needWrap = next && !state.bionicWrapped;
  const anchor = needWrap ? (initialRestoreAnchor || readingPosition || computeCurrentPosition()) : null;
  state.settings.bionicReading = next;
  persistSettings();
  if (needWrap) {
    applyBionicToChapter();
    buildTextMap();
    layoutPages();
    if (anchor && (anchor.offset > 0 || anchor.context || anchor.tocRow)) {
      jumpToProgress(anchor);
    }
  }
  showToast(next ? '已开启仿生阅读' : '已关闭仿生阅读');
}

function refreshChapterMarksInPlace() {
  const content = $('content');
  if (!content) return;
  unwrapBionicSpans();
  const marks = content.querySelectorAll('mark.rb-hl');
  marks.forEach(m => {
    const parent = m.parentNode;
    if (!parent) return;
    while (m.firstChild) parent.insertBefore(m.firstChild, m);
    parent.removeChild(m);
  });
  content.normalize();
  buildTextMap();
  applyAnnotationsToChapter();
  state.bionicWrapped = false;
  if (state.settings.bionicReading) {
    applyBionicToChapter();
    buildTextMap();
  }
  updateStatusStrip();
}

function firstNonZeroRect(rects) {
  for (let i = 0; i < rects.length; i++) {
    if (rects[i].width > 0 || rects[i].height > 0) return rects[i];
  }
  return null;
}

function findCharIndexAtColStart(textNode, stageLeft, pageStart) {
  const str = textNode.nodeValue || '';
  const len = str.length;
  if (len <= 1) return 0;
  let lo = 0, hi = len - 1, ans = 0;
  const cr = document.createRange();
  while (lo <= hi) {
    const mid = (lo + hi) >> 1;
    cr.setStart(textNode, mid);
    cr.setEnd(textNode, Math.min(len, mid + 1));
    const rc = firstNonZeroRect(cr.getClientRects());
    if (!rc) {
      lo = mid + 1;
      continue;
    }
    const localLeft = rc.left - stageLeft;
    if (localLeft >= pageStart - 4) {
      ans = mid;
      hi = mid - 1;
    } else {
      lo = mid + 1;
    }
  }
  return ans;
}

function findCharIndexAtScrollTop(textNode, minBottom) {
  const str = textNode.nodeValue || '';
  const len = str.length;
  if (len <= 1) return 0;
  let lo = 0, hi = len - 1, ans = 0;
  const cr = document.createRange();
  while (lo <= hi) {
    const mid = (lo + hi) >> 1;
    cr.setStart(textNode, mid);
    cr.setEnd(textNode, Math.min(len, mid + 1));
    const rc = firstNonZeroRect(cr.getClientRects());
    if (!rc) {
      lo = mid + 1;
      continue;
    }
    if (rc.bottom >= minBottom) {
      ans = mid;
      hi = mid - 1;
    } else {
      lo = mid + 1;
    }
  }
  return ans;
}

// Text segments are in document order. Skip whole columns/paragraphs
// before the viewport, falling back to a linear scan for hidden nodes.
function firstVisibleCandidate(isScroll, edge, pageIndex) {
  const map = state.textMap;
  if (map.length < 24 || (!isScroll && pageIndex === 0)) return 0;
  const range = document.createRange();
  let lo = 0, hi = map.length;
  while (lo < hi) {
    const mid = (lo + hi) >>> 1;
    range.selectNodeContents(map[mid].node);
    const box = range.getBoundingClientRect();
    if (!box.width && !box.height) break;
    if (isScroll ? box.bottom < edge : box.right <= edge) lo = mid + 1;
    else hi = mid;
  }
  return Math.max(0, lo - 1);
}

function computeCurrentPosition() {
  const target = initialRestoreAnchor?.tocRow;
  if (target && target.index === state.chapterIndex) {
    const start = target.start;
    const context = state.plainText.slice(start, start + 24).trim().replace(/[\uD800-\uDBFF]$/, '');
    return { offset: utf8ByteLen(state.plainText, start), context };
  }
  const pos = visibleSnippetAt(state.pageIndex, 0, true);
  return { offset: utf8ByteLen(state.plainText, pos.charOffset), context: pos.context };
}

// Look up the actual rendered column or scroll window without moving the book.
function visibleSnippetAt(pageIndex, scrollDelta, preferUnique = false) {
  const vpRect = $('viewport').getBoundingClientRect();
  const isScroll = $('readerApp').classList.contains('is-scroll');
  const stageEl = $('stage');
  const stageLeft = stageEl ? stageEl.getBoundingClientRect().left : 0;
  const pageStart = pageIndex * state.pageStep;
  const pageEnd = pageStart + Math.max(100, state.pageStep - 4);
  let firstTextIdx = -1;
  let bestCand = null;
  // Search only the visible page. If all its paragraphs repeat, keep
  // the first usable offset instead of advancing to a different page.
  function usable(cand) {
    if (!bestCand || (bestCand.nonWsLen < 6 && cand.nonWsLen > bestCand.nonWsLen)) bestCand = cand;
    if (cand.nonWsLen < 6) return false;
    if (!preferUnique) return true;
    const needle = cand.context.replace(/\s+/g, '');
    const start = state.normText.indexOf(needle);
    return start >= 0 && state.normText.indexOf(needle, start + 1) < 0;
  }

  const first = firstVisibleCandidate(isScroll, isScroll ? vpRect.top + 8 + scrollDelta : stageLeft + pageStart + 2, pageIndex);
  for (let i = first; i < state.textMap.length; i++) {
    const seg = state.textMap[i];
    if (isSkippedContextNode(seg.node)) continue;
    const txt = seg.node.nodeValue || '';
    if (!/\S/.test(txt)) continue;
    if (firstTextIdx < 0) firstTextIdx = i;
    const r = document.createRange();
    r.selectNodeContents(seg.node);
    const rects = r.getClientRects();
    if (isScroll) {
      let firstRc = null;
      let hit = false;
      const minBottom = vpRect.top + 8 + scrollDelta;
      for (let k = 0; k < rects.length; k++) {
        const rc = rects[k];
        if (rc.width <= 0 && rc.height <= 0) continue;
        if (!firstRc) firstRc = rc;
        if (rc.bottom >= minBottom && rc.top < vpRect.bottom + scrollDelta) {
          hit = true;
          break;
        }
      }
      if (bestCand && firstRc && firstRc.top >= vpRect.bottom + scrollDelta) break;
      if (hit && firstRc) {
        let localIdx = 0;
        if (firstRc.bottom < minBottom) {
          localIdx = findCharIndexAtScrollTop(seg.node, minBottom);
        }
        const cand = extractBlockSnippet(i, localIdx);
        if (usable(cand)) return cand;
      }
    } else {
      let firstRc = null;
      let hit = false;
      for (let k = 0; k < rects.length; k++) {
        const rc = rects[k];
        if (rc.width <= 0 && rc.height <= 0) continue;
        if (!firstRc) firstRc = rc;
        const localLeft = rc.left - stageLeft;
        const localRight = rc.right - stageLeft;
        if (localRight > pageStart + 2 && localLeft < pageEnd) {
          hit = true;
          break;
        }
      }
      if (bestCand && firstRc && firstRc.left - stageLeft >= pageEnd) break;
      if (hit && firstRc) {
        let localIdx = 0;
        if (firstRc.left - stageLeft < pageStart - 4) {
          localIdx = findCharIndexAtColStart(seg.node, stageLeft, pageStart);
        }
        const cand = extractBlockSnippet(i, localIdx);
        if (usable(cand)) return cand;
      }
    }
  }
  if (bestCand && bestCand.context) {
    return bestCand;
  }
  if (firstTextIdx >= 0) {
    const fb = extractBlockSnippet(firstTextIdx, 0);
    return fb;
  }
  return { charOffset: 0, context: '' };
}

function scheduleSaveProgress() {
  if (nativeCurlActive) return;
  scrollCandidate = null;
  readingPosition = state.settings.pageMode === 'scroll' ? null : measureProgress();
  markSyncPendingIfOnline();
  clearTimeout(saveTimer);
  saveTimer = setTimeout(flushProgressNow, 350);
}

let syncedResetTimer = null;

function showSyncIcon(el, status, label) {
  el.classList.remove('is-offline', 'is-online', 'is-synced', 'is-pending', 'is-syncing', 'is-error');
  el.classList.add('is-' + status);
  el.setAttribute('aria-label', label);
}

function showKindleStatus(status) {
  const labels = {
    offline: 'Kindle 离线', online: 'Kindle 在线', synced: '已与 Kindle 同步',
    pending: 'Kindle 待同步', syncing: '正在与 Kindle 同步', error: 'Kindle 同步异常'
  };
  const error = status === 'error' && state.lastSyncError;
  showSyncIcon($('sysKindleSync'), status, error ? '同步异常：' + error : labels[status]);
}

function setSyncStatus(status) {
  clearTimeout(syncedResetTimer);
  state.syncStatus = status;
  updateSyncAction();
  showKindleStatus(status);
  if (status === 'synced') {
    syncedResetTimer = setTimeout(() => {
      if (state.syncStatus === 'synced') {
        const next = state.online ? 'online' : 'offline';
        state.syncStatus = next;
        showKindleStatus(next);
        updateSyncAction();
      }
    }, 2500);
  }
}

function markSyncPendingIfOnline() {
  if (state.online && (state.syncStatus === 'online' || state.syncStatus === 'synced')) {
    setSyncStatus('pending');
  }
}

function atBookEnd() {
  if (state.chapterIndex < state.chapters.length - 1) return false;
  if (state.settings.pageMode !== 'scroll') return state.pageIndex >= state.totalPages - 1;
  const vp = $('viewport');
  return vp.scrollHeight - vp.clientHeight - vp.scrollTop <= 2;
}

function savePosition(pos, localOnly = false) {
  clearTimeout(saveTimer);
  saveTimer = null;
  if (!bridge || !bridge.saveProgress) return false;
  const args = [pos.chapter, pos.chapterIndex, pos.offset, pos.context || '', !!pos.finished];
  const saved = bridge.savePosition ? bridge.savePosition(...args, localOnly) : bridge.saveProgress(...args);
  if (saved === false) {
    showToast('进度保存失败，请检查手机存储', 'err');
    return false;
  }
  state.progress = { ...pos, localOnly };
  return true;
}

function flushProgressNow() {
  if (!state.progressTouched || nativeCurlActive) return;
  const pos = currentProgressSnapshot();
  readingPosition = pos;
  const localOnly = detectLargeBackwardJump(pos, state.syncedAnchor);
  if (state.progress && !!state.progress.localOnly === localOnly && state.progress.chapterIndex === pos.chapterIndex
      && state.progress.offset === pos.offset && !!state.progress.finished === pos.finished
      && state.progress.context === pos.context) {
    clearTimeout(saveTimer);
    saveTimer = null;
    return;
  }
  if (savePosition(pos, localOnly)) markSyncPendingIfOnline();
}

function chapterWeight(ch) {
  if (!ch) return 0;
  if (typeof ch.length === 'number' && ch.length > 0) return ch.length;
  if (typeof ch.end === 'number' && typeof ch.start === 'number' && ch.end > ch.start) {
    return ch.end - ch.start;
  }
  return 0;
}

function computeBookPageStats() {
  const totalCh = Math.max(1, state.chapters.length);
  const chapIdx = Math.max(0, Math.min(totalCh - 1, state.chapterIndex));
  const chapPage = Math.max(1, state.pageIndex + 1);
  const chapPages = Math.max(1, state.totalPages);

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

  let bookCurPage;
  let bookTotalPages;
  if (hasAllWeights && totalWeight > 0) {
    const unitPerPage = curW / chapPages;
    bookTotalPages = Math.max(totalCh, Math.round(totalWeight / unitPerPage));
    const pagesBefore = Math.round(beforeWeight / unitPerPage);
    bookCurPage = Math.max(1, Math.min(bookTotalPages, pagesBefore + chapPage));
  } else {
    bookTotalPages = Math.max(1, totalCh * chapPages);
    bookCurPage = Math.max(1, Math.min(bookTotalPages, chapIdx * chapPages + chapPage));
  }

  let ratio = bookCurPage / Math.max(1, bookTotalPages);
  if (state.settings.pageMode === 'scroll') {
    const vp = $('viewport');
    const extent = vp.scrollHeight - vp.clientHeight;
    const within = extent > 0 ? Math.min(1, Math.max(0, vp.scrollTop / extent)) : 1;
    ratio = hasAllWeights && totalWeight > 0 ? (beforeWeight + curW * within) / totalWeight
      : (chapIdx + within) / totalCh;
  }
  const bookPct = atBookEnd() ? 100 : Math.max(0, Math.min(99, Math.round(ratio * 100)));
  return { totalCh, chapIdx, chapPage, chapPages, bookCurPage, bookTotalPages, bookPct };
}

function updateSyncAction() {
  const btn = $('quickSyncBtn');
  const busy = state.syncStatus === 'syncing';
  btn.disabled = busy;
  btn.classList.toggle('is-online', !!state.online);
  btn.dataset.sync = state.syncStatus;
  $('quickSyncLabel').textContent = busy ? '同步中' : !state.online ? '尝试同步'
    : state.syncStatus === 'error' ? '重试同步' : state.syncStatus === 'synced' ? '已同步'
    : state.syncStatus === 'pending' ? '待同步' : '同步进度';
}

function currentTocIndex() {
  const group = tocGroups?.[state.chapterIndex];
  if (!group) return state.chapterIndex;
  if (!group.length) return group.previous;
  const selected = initialRestoreAnchor?.tocRow;
  if (selected && selected.index === state.chapterIndex) return selected.number;
  // Fonts and images can reflow without a resize. Compare live positions
  // with the top of the scroll window or the end of the visible spread.
  const scroll = state.settings.pageMode === 'scroll';
  const edge = scroll ? $('viewport').getBoundingClientRect().top + 10
    : $('stage').getBoundingClientRect().left + (state.pageIndex + 1) * state.pageStep - 4;
  const range = document.createRange();
  let lo = 0, hi = group.length;
  while (lo < hi) {
    const mid = (lo + hi) >>> 1;
    const row = group[mid];
    const seg = state.textMap[row.segment];
    if (row.start && seg) {
      range.setStart(seg.node, row.start - seg.start);
      range.setEnd(seg.node, row.start - seg.start + 1);
      const rect = range.getBoundingClientRect();
      if ((scroll ? rect.top : rect.left) > edge) {
        hi = mid;
        continue;
      }
    }
    lo = mid + 1;
  }
  // A document may begin midway through a section from the previous file.
  return Math.max(0, group[0].number + lo - 1);
}

function openTocRow(number, remember = true) {
  const row = toc[number];
  if (!row || number === tocIndex) return;
  if (remember) recordJumpOrigin();
  if (!row.fragment) return openChapter(row.index, null);
  state.progressTouched = true;
  const anchor = { tocRow: row };
  if (row.index !== state.chapterIndex) return openChapter(row.index, anchor);
  initialRestoreAnchor = anchor;
  jumpToProgress(anchor);
  scheduleSaveProgress();
}

function updateStatusStrip() {
  renderBookmark(false, nativeCurlActive ? nativeCurlOrigin?.preview : state.pageIndex);
  if (nativeCurlActive) return;
  tocIndex = currentTocIndex();
  const chapTitle = toc[tocIndex]?.title || `第 ${tocIndex + 1} 章`;
  const st = computeBookPageStats();

  $('runningChap').textContent = chapTitle;
  $('chapSub').textContent = chapTitle + ' · ' + st.bookPct + '%';

  if (state.settings.showLine) $('readingLine').firstElementChild.style.transform = 'scaleX(' + st.bookPct / 100 + ')';
  if (!state.settings.showClock && !state.settings.showTopStatus && state.settings.showProgress) {
    $('statusProg').textContent = st.bookPct + '%';
  } else if (state.statusMode === 'book') {
    $('statusProg').textContent = state.settings.pageMode === 'scroll' ? st.bookPct + '%' : `${st.bookCurPage}/${st.bookTotalPages}·${st.bookPct}%`;
  } else {
    $('statusProg').textContent = state.settings.pageMode !== 'scroll'
      ? `目录 ${tocIndex + 1}/${toc.length} · ${st.chapPage}/${st.chapPages}页`
      : `目录 ${tocIndex + 1}/${toc.length}`;
  }

  const isChapTop = state.settings.pageMode !== 'scroll'
    ? state.pageIndex === 0
    : $('viewport').scrollTop < 48;
  $('readerApp').classList.toggle('is-chap-top', isChapTop);

  const phoneSec = state.phoneReadingSec + state.activeSeconds;
  const totalSec = Math.max(state.bookReadingSec + state.activeSeconds, phoneSec);
  $('statReadMin').textContent = formatReadingDuration(totalSec);
  const readLabelEl = $('statReadLabel');
  if (readLabelEl) {
    readLabelEl.textContent = phoneSec > 0 && totalSec >= phoneSec + 60
      ? `本书累计 · 手机 ${formatReadingDuration(phoneSec)}`
      : '本书累计时长';
  }

  const activeAnnCnt = state.annotations.filter(a => !a.deleted && !isBookmark(a)).length;
  $('statAnnCount').textContent = `${activeAnnCnt} 条`;

  updateSyncAction();
  $('prevChapBtn').disabled = tocIndex === 0;
  $('nextChapBtn').disabled = tocIndex >= toc.length - 1;
  $('jumpBackRow').hidden = !state.lastJumpFrom;

  if (state.hudOpen && state.hudPanelOpen) syncSlidersToState();
  if (state.settings.pageMode !== 'scroll') scheduleAdjacentPreload();
}

function recordJumpOrigin() {
  state.lastJumpFrom = {
    chapterIndex: state.chapterIndex,
    progress: computeCurrentPosition()
  };
}

function openChapter(index, restoreProg, startAtEnd, turnDir, opts) {
  if (missingTxtPart(index)) {
    showToast('上次位置超出当前 TXT 分段范围', 'warn');
    return false;
  }
  clearSyncAnchorHighlights();
  if (!(opts && opts.fromNativeCurl)) cancelNativeCurlIfActive();
  if (!bridge || !bridge.loadChapter) return;
  const idx = Math.max(0, Math.min(Math.max(0, state.chapters.length - 1), index));
  const res = loadChapterCached(idx);
  if (!res || !res.ok) {
    showToast((res && res.error) || '加载章节失败', 'err');
    return;
  }
  readingPosition = scrollCandidate = null;
  state.chapterIndex = res.index;
  state.pageIndex = 0;
  initialRestoreAnchor = restoreProg;
  // A TOC index includes covers, prefaces and other non-chapter entries.
  // Only split an explicit number when the title has a separate name.
  const chapTitle = res.title?.trim() || state.chapters[idx]?.title?.trim() || ('第 ' + (idx + 1) + ' 章');
  const parts = chapTitle.match(/^(第[\s\d０-９〇零一二三四五六七八九十百千万两壹贰叁肆伍陆柒捌玖拾]+[章节回卷篇部集])[\s：:、.·—-]*(.*)$/u);
  const title = parts?.[2].trim();
  $('chapNumber').textContent = title ? parts[1] : '';
  $('chapNumber').hidden = !title;
  $('chapHead').textContent = title || chapTitle;
  bookmarkSource = null;
  $('content').innerHTML = res.html || '';
  if (txtToc) markTxtHeadings(idx);
  else stripDuplicateLeadingTitle(chapTitle);
  if (res.isEpub) markFootnoteImages($('content'));
  markSectionBreaks();
  $('viewport').scrollTop = 0;
  buildTextMap();
  // Do not insert a future heading at an arbitrary file split.
  $('chapHead').parentElement.hidden = txtToc || !!tocGroups?.[idx]?.[0].start;
  applyAnnotationsToChapter();
  state.bionicWrapped = false;
  if (state.settings.bionicReading) {
    applyBionicToChapter();
    buildTextMap();
  }
  layoutPages();
  if (restoreProg) {
    ignoreScrollUntilMs = Date.now() + 200;
    jumpToProgress(restoreProg, opts);
  } else if (startAtEnd && state.settings.pageMode !== 'scroll') {
    state.progressTouched = true;
    state.pageIndex = Math.max(0, state.totalPages - 1);
    setStageX(-state.pageIndex * state.pageStep, false);
    if (!opts?.restoring) scheduleSaveProgress();
  } else {
    state.progressTouched = true;
    if (!opts?.restoring) scheduleSaveProgress();
  }
  const stage = $('stage');
  const dir = turnDir || 0;
  const targetX = -state.pageIndex * state.pageStep;
  const canSlide = !restoreProg
    && (state.settings.pageMode === 'paged' || (state.spread && state.settings.pageMode === 'curl')) && animateTurns()
    && state.pageStep > 0
    && ((dir > 0 && state.pageIndex === 0)
      || (dir < 0 && state.pageIndex === state.totalPages - 1));
  if (canSlide) {
    stage.classList.remove('is-entering');
    const startX = targetX + (dir > 0 ? state.pageStep : -state.pageStep);
    const mySeq = ++chapAnimSeq;
    setStageX(startX, false);
    requestAnimationFrame(() => {
      if (chapAnimSeq !== mySeq) return;
      setStageX(targetX, true);
    });
  } else {
    chapAnimSeq++;
    stage.classList.remove('is-entering');
    if (state.settings.motion && state.settings.pageMode !== 'curl' && animateTurns()) {
      void stage.offsetWidth;
      stage.classList.add('is-entering');
    }
  }
  if (restoreProg && state.progressTouched && !(opts && opts.fromSync)) scheduleSaveProgress();
  updateStatusStrip();
  return true;
}

function canUseNativeCurl() {
  return !state.spread && state.settings.pageMode === 'curl' && animateTurns() && !background.busy()
    && !!(bridge && typeof bridge.beginNativeCurl === 'function'
      && typeof bridge.onNativeCurlTargetReady === 'function'
      && typeof bridge.hideNativeCurl === 'function');
}

function canTurnDirection(dir) {
  if (dir > 0) {
    return (state.pageIndex + 1 < state.totalPages) || (state.chapterIndex + 1 < state.chapters.length);
  }
  return (state.pageIndex > 0) || (state.chapterIndex > 0);
}

function restoreCurlOrigin(origin) {
  if (!origin) return;
  if (origin.chapterIndex !== state.chapterIndex) {
    openChapter(origin.chapterIndex, null, false, 0, { fromNativeCurl: true, restoring: true });
  }
  state.pageIndex = Math.min(state.totalPages - 1, origin.pageIndex);
  state.progressTouched = origin.touched;
  initialRestoreAnchor = origin.anchor;
  readingPosition = origin.position;
  setStageX(-state.pageIndex * state.pageStep, false);
  updateStatusStrip();
  if (state.progressTouched && saveTimer) flushProgressNow();
}

function cancelNativeCurlIfActive() {
  queuedCurlTaps.length = 0;
  if (!nativeCurlActive) return;
  clearTimeout(nativeCurlWatchdog);
  nativeCurlWatchdog = null;
  const seq = nativeCurlSeq;
  const origin = nativeCurlOrigin;
  $('readerApp').classList.remove('is-capturing-paper');
  nativeCurlActive = false;
  restoreCurlOrigin(origin);
  nativeCurlOrigin = null;
  nativeCurlTarget = null;
  if (bridge && typeof bridge.hideNativeCurl === 'function') {
    try { bridge.hideNativeCurl(seq); } catch (_) {}
  }
}

function startNativeCurl(dir, startX, startY, curX, curY, interactive) {
  if (!canUseNativeCurl()) return false;
  if (!canTurnDirection(dir)) {
    if (!interactive) showToast(dir > 0 ? '已经是最后一页' : '已经是第一页');
    return false;
  }
  if (nativeCurlActive) return true;

  const vw = window.innerWidth || 390;
  const vh = window.innerHeight || 844;
  const vpEl = $('viewport');
  const vpRect = vpEl ? vpEl.getBoundingClientRect() : { top: 0, bottom: vh };
  const topRatio = Math.max(0, Math.min(0.4, vpRect.top / vh));
  const footer = $('statusStrip').getBoundingClientRect();
  const bodyEnd = footer.height ? Math.min(footer.top - 4, vpRect.bottom) : vpRect.bottom;
  const bottomRatio = Math.max(0.6, Math.min(1, bodyEnd / vh));

  const seq = ++nativeCurlSeq;
  nativeCurlActive = true;
  nativeCurlOrigin = { chapterIndex: state.chapterIndex, pageIndex: state.pageIndex,
    touched: state.progressTouched, anchor: initialRestoreAnchor, position: readingPosition };
  // Restrict snapshot reuse to the same layout and stable text-only chapter.
  const stable = !$('stage').querySelector('img,video,canvas') && document.fonts.status === 'loaded';
  const key = stable ? [curlLayout, state.chapterIndex, vw, vh, document.documentElement.dataset.theme,
    JSON.stringify(state.settings), state.annotations.length].join('|') : '';
  const next = state.pageIndex + dir;
  const fromKey = stable ? key + ':' + state.pageIndex : null;
  const toKey = stable && next >= 0 && next < state.totalPages ? key + ':' + next : null;
  nativeCurlTarget = { seq, dir, interactive: !!interactive };

  const sx = Math.max(0, Math.min(1, (Number.isFinite(startX) ? startX : (dir > 0 ? vw * 0.92 : vw * 0.12)) / vw));
  const sy = Math.max(0, Math.min(1, (Number.isFinite(startY) ? startY : vh * 0.72) / vh));
  const cx = Math.max(0, Math.min(1, (Number.isFinite(curX) ? curX : (dir > 0 ? vw * 0.92 : vw * 0.12)) / vw));
  const cy = Math.max(0, Math.min(1, (Number.isFinite(curY) ? curY : vh * 0.72) / vh));

  try {
    // Freeze the origin before changing any visible layers.
    bridge.beginNativeCurl(seq, dir, sx, sy, cx, cy, !!interactive, document.documentElement.dataset.theme || 'light', topRatio, bottomRatio, fromKey, toKey, background.paperKey());
  } catch (_) {
    nativeCurlActive = false;
    nativeCurlOrigin = null;
    nativeCurlTarget = null;
    return false;
  }

  clearTimeout(nativeCurlWatchdog);
  nativeCurlWatchdog = setTimeout(() => {
    if (nativeCurlSeq === seq && nativeCurlActive) {
      cancelNativeCurlIfActive();
    }
  }, 1500);
  return true;
}

window.__rbOnCurlCurCaptured = (seq, needPaper = false) => {
  if (seq !== nativeCurlSeq || !nativeCurlActive || !nativeCurlTarget || nativeCurlTarget.seq !== seq) return;
  if (needPaper) {
    // The frozen origin covers this one clean WebView draw. Keep the watchdog
    // armed until the native layer has captured it, even on interruption.
    $('readerApp').classList.add('is-capturing-paper');
    requestAnimationFrame(() => {
      if (nativeCurlTarget?.seq !== seq || !nativeCurlActive) return;
      try { bridge.onNativeCurlPaperReady(seq); } catch (_) { cancelNativeCurlIfActive(); }
    });
    return;
  }
  $('readerApp').classList.remove('is-capturing-paper');
  // Once Java owns the gesture only preparation can time out. A long drag is valid.
  clearTimeout(nativeCurlWatchdog);
  nativeCurlWatchdog = null;
  const dir = nativeCurlTarget.dir;
  nativeCurlTarget = null;

  // Step 2: curBitmap is safely captured on screen — now switch WebView underneath to target page/chapter.
  const next = state.pageIndex + dir;
  if (next >= 0 && next < state.totalPages) {
    nativeCurlOrigin.preview = next;
    renderBookmark(false, next);
    setStageX(-next * state.pageStep, false);
  } else if (!openChapter(state.chapterIndex + dir, null, dir < 0, 0, { fromNativeCurl: true })) {
    cancelNativeCurlIfActive();
    return;
  }

  const st = $('stage');
  if (st) void st.offsetWidth;
  requestAnimationFrame(() => {
    if (nativeCurlSeq !== seq || !nativeCurlActive) return;
    try { bridge.onNativeCurlTargetReady(seq); } catch (_) { cancelNativeCurlIfActive(); }
  });
};

window.__rbOnCurlFinish = (seq, committed) => {
  if (seq !== nativeCurlSeq || !nativeCurlActive) return;
  clearTimeout(nativeCurlWatchdog);
  nativeCurlWatchdog = null;
  const origin = nativeCurlOrigin;
  $('readerApp').classList.remove('is-capturing-paper');
  nativeCurlActive = false;
  nativeCurlOrigin = null;
  nativeCurlTarget = null;

  if (committed) {
    if (origin && origin.preview != null) state.pageIndex = origin.preview;
    initialRestoreAnchor = null;
    state.progressTouched = true;
    updateStatusStrip();
    scheduleSaveProgress();
    // Resolve the next direction against the committed page, including
    // chapter boundaries. A stale completion cannot consume another tap.
    while (queuedCurlTaps.length && !nativeCurlActive) {
      const tap = queuedCurlTaps.shift();
      if (!canUseNativeCurl() || state.hudOpen) {
        queuedCurlTaps.length = 0;
        break;
      }
      if (canTurnDirection(tap.dir)) turnPage(tap.dir, tap.x, tap.y);
    }
    if (nativeCurlActive && queuedCurlTaps.length) speedUpCurl();
    return;
  }

  queuedCurlTaps.length = 0;
  restoreCurlOrigin(origin);
  // Android releases the cover after the restored WebView has drawn.
  if (bridge && typeof bridge.hideNativeCurl === 'function') {
    try { bridge.hideNativeCurl(seq); } catch (_) {}
  }
};

function speedUpCurl() {
  try { bridge.speedUpNativeCurl?.(nativeCurlSeq); } catch (_) {}
}

function turnPage(dir, tapX, tapY) {
  if (nativeCurlActive) {
    if (queuedCurlTaps.length < maxQueuedCurlTaps) {
      queuedCurlTaps.push({dir, x: tapX, y: tapY});
      if (queuedCurlTaps.length === 1) speedUpCurl();
    }
    return;
  }
  clearSyncAnchorHighlights();
  touchActivity();
  chapAnimSeq++;
  if (state.settings.pageMode === 'scroll') {
    ignoreScrollUntilMs = 0;
    const vp = $('viewport');
    if (dir > 0 && vp.scrollTop + vp.clientHeight >= vp.scrollHeight - 2) {
      if (state.chapterIndex + 1 < state.chapters.length) openChapter(state.chapterIndex + 1, null);
    } else if (dir < 0 && vp.scrollTop <= 1) {
      if (state.chapterIndex > 0 && openChapter(state.chapterIndex - 1, null)) vp.scrollTop = vp.scrollHeight;
    } else {
      vp.scrollBy(0, dir * Math.max(1, vp.clientHeight - state.settings.fontSize * state.settings.lineHeight));
    }
    return;
  }
  if (canUseNativeCurl()) {
    const vw = window.innerWidth || 390;
    const vh = window.innerHeight || 844;
    const defX = dir > 0 ? vw * 0.92 : vw * 0.12;
    const defY = vh * 0.72;
    startNativeCurl(dir, tapX !== undefined ? tapX : defX, tapY !== undefined ? tapY : defY,
      tapX !== undefined ? tapX : defX, tapY !== undefined ? tapY : defY, false);
    return;
  }
  const next = state.pageIndex + dir;
  if (next >= 0 && next < state.totalPages) {
    state.progressTouched = true;
    initialRestoreAnchor = null;
    state.pageIndex = next;
    setStageX(-state.pageIndex * state.pageStep, true);
    updateStatusStrip();
    scheduleSaveProgress();
  } else if (dir > 0 && state.chapterIndex + 1 < state.chapters.length) {
    openChapter(state.chapterIndex + 1, null, false, 1);
  } else if (dir < 0 && state.chapterIndex > 0) {
    openChapter(state.chapterIndex - 1, null, true, -1);
  } else {
    showToast(dir > 0 ? '已经是最后一页' : '已经是第一页');
  }
}
