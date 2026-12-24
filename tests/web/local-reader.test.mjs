import assert from 'node:assert/strict';
import { after, before, test } from 'node:test';
import { chromium } from 'playwright';

let browser;
before(async () => { browser = await chromium.launch(); });
after(async () => { await browser.close(); });

async function reader(t, mode = 'paged', width = 393, height = 851, titles = null, dual = false, txtParts = false, epub = null) {
  const page = await browser.newPage({
    viewport: { width, height }, deviceScaleFactor: 2.75, isMobile: true, hasTouch: true,
  });
  page.setDefaultTimeout(3000);
  const errors = [];
  page.on('pageerror', e => errors.push(e.message));
  t.after(async () => {
    await page.close();
    assert.deepEqual(errors, []);
  });
  await page.addInitScript(({ mode, dark, titles, dual, txtParts, epub }) => {
    window.writes = [];
    window.queries = [];
    const progress = { chapter: 'local://book/2', chapterIndex: 2, offset: 0, finished: false };
    const chapters = Array.from({ length: titles?.length || 3 }, (_, index) => ({
      index, title: titles?.[index] || '章节' + index, length: 24000
    }));
    if (titles) {
      progress.chapterIndex = 6;
      progress.chapter = 'local://book/6';
    }
    if (txtParts) {
      chapters.forEach((ch, i) => { ch.title = '第 ' + (i + 1) + ' 部分'; });
      progress.chapterIndex = Number(sessionStorage.getItem('resume') || (txtParts.rows ? 0 : 321));
      progress.chapter = 'local://book/' + progress.chapterIndex;
    }
    const annotations = JSON.parse(sessionStorage.getItem('testMarks')) || [{id: 'a', chapter: 'local://book/2', quote: '清晨的街道', note: '关于小城的记忆', start: 0, end: 5}];
    window.BoxReader = {
      getInitData: () => JSON.stringify({
        ok: true, bookId: 'book', name: '小城的春日', format: 'txt', online: !dual, dual, progress, chapters, annotations,
        txtParts: !!txtParts, txtToc: txtParts.rows,
        phoneReadingSec: 65000, bookReadingSec: 900000, safeBottomDp: 12,
        settings: JSON.parse(sessionStorage.getItem('readerTestSettings')) || { pageMode: mode, theme: dark ? 'dark' : 'light' },
      }),
      loadChapter: index => JSON.stringify({
        ok: true, index, title: chapters[index].title,
        html: txtParts.contents?.[index] || '<p>清晨的街道很安静。</p>' + Array.from({length: 150}, (_, i) =>
          '<p>第' + i + '段，石板路上飘着桂花的香气。小巷里偶尔传来清脆的车铃声。</p>').join(''),
      }),
      saveProgress: (chapter, index, offset, context, finished) => writes.push({index, offset, context, finished}),
      savePosition: (chapter, index, offset, context, finished, localOnly) => {
        writes.push({index, offset, context, finished, localOnly});
        return true;
      },
      closeReaderWithOptions: skip => { window.closedWithSkip = skip; },
      searchBook: query => queries.push(query),
      saveAnnotation: () => 'null',
      bookmarkText: html => Array.from(new DOMParser().parseFromString(html, 'text/html').querySelectorAll('p'), el => el.textContent).join('\n'),
      updateBookmarks: json => {
        for (const {chapter, start, quote, before, after, remove} of JSON.parse(json)) {
          const id = 'page-' + chapter + '-' + start;
          const index = annotations.findIndex(a => a.id === (remove || id));
          if (remove && index >= 0) annotations.splice(index, 1);
          if (!remove && index < 0) annotations.push({ id, chapter: String(chapter), start, end: start, quote, before, after, kind: 'bookmark' });
        }
        const data = JSON.stringify(annotations);
        sessionStorage.setItem('testMarks', data);
        return data;
      },
    };
    if (txtParts.recover) {
      BoxReader.syncOnOpen = () => sessionStorage.setItem('syncCount', String(1 + Number(sessionStorage.getItem('syncCount'))));
      if (sessionStorage.getItem('indexed')) {
        const init = JSON.parse(BoxReader.getInitData());
        chapters[1].title = '第二章 夏日';
        BoxReader.getInitData = () => JSON.stringify({
          ...init, txtParts: false, chapters, progress: {chapterIndex: 1, offset: 0},
          txtSyncResult: {ok: true, silent: true},
        });
      }
    }
    if (epub) {
      const init = JSON.parse(BoxReader.getInitData());
      BoxReader.getInitData = () => JSON.stringify({
        ...init, format: 'epub', chapters: epub.chapters, annotations: epub.annotations || [],
        progress: JSON.parse(sessionStorage.getItem('resume')) || { chapter: 'local://book/0', chapterIndex: 0 },
      });
      BoxReader.loadEpubResourceText = path => epub.files[path] || '';
      BoxReader.loadChapter = index => JSON.stringify({
        ok: true, index, title: epub.chapters[index].title, isEpub: true, html: epub.contents[index],
      });
    }
  }, {mode, dark: width > height, titles, dual, txtParts, epub});
  await page.goto(new URL('../../android-app/app/src/main/assets/reader/reader.html', import.meta.url).href);
  await page.waitForSelector('#content p');
  return page;
}

function splitEpub() {
  const body = '<p>路旁的树木渐渐染上秋色。</p>'.repeat(48);
  const point = (title, src, children = '') =>
    `<navPoint><navLabel><text>${title}</text></navLabel><content src="${src}"/>${children}</navPoint>`;
  return {
    chapters: [{ path: 'OPS/a.html', title: '序' }, { path: 'OPS/b.html', title: '下篇' }],
    annotations: [{ id: 'bookmark', kind: 'bookmark', chapter: 'local://book/0',
      start: Buffer.byteLength('开场\n' + '路旁的树木渐渐染上秋色。\n'.repeat(48)), after: '上篇的起点' }],
    contents: [
      `<a id="01"></a><p>开场</p>${body}<a id="02"></a><p>上篇的起点</p>${body}`,
      `${body}<a id="03"></a><p>下篇的起点</p>${body}<p id="04">尾声</p>${body}`,
    ],
    files: {
      'META-INF/container.xml': '<container><rootfiles><rootfile full-path="OPS/content.opf"/></rootfiles></container>',
      'OPS/content.opf': '<package><manifest><item id="n" href="nav/list.ncx" media-type="application/x-dtbncx+xml"/></manifest><spine toc="n"/></package>',
      'OPS/nav/list.ncx': `<ncx xmlns="http://www.daisy.org/z3986/2005/ncx/"><navMap>
        ${point('序', '../a.html#01', point('上篇', '../a.html#02'))}
        ${point('下篇', '../b.html#03')}${point('尾声', '../b.html#04')}
      </navMap></ncx>`,
    },
  };
}

test('EPUB 同一正文文件内的目录可分别跳转，倒序、跨文件和续读保留原同步索引', async t => {
  for (const mode of ['paged', 'scroll']) {
    const p = await reader(t, mode, 393, 851, null, false, false, splitEpub());
    const click = selector => p.locator(selector).evaluate(el => el.click());
    const visible = id => p.evaluate(id => {
      const r = document.getElementById(id).nextElementSibling.getBoundingClientRect();
      const v = document.getElementById('viewport').getBoundingClientRect();
      return r.left < v.right && r.right > v.left && r.top < v.bottom && r.bottom > v.top;
    }, id);
    await click('#dockTocBtn');
    const rows = p.locator('.rb-toc-row');
    assert.deepEqual(await rows.allTextContents(), ['序', '上篇', '下篇', '尾声']);
    assert.deepEqual(await p.locator('.rb-toc-row.is-bookmarked').allTextContents(), ['上篇']);
    await rows.nth(1).evaluate(el => el.click());
    assert.ok(await visible('02'));
    assert.equal(await p.textContent('#runningChap'), '上篇');
    const saved = await p.evaluate(() => { onBoxReaderFlush(); return writes.at(-1); });
    assert.equal(saved.index, 0);
    assert.ok(saved.offset > 0 && saved.context.startsWith('上篇的起点'));
    await click('#dockTocBtn');
    await click('#tocSortBtn');
    assert.deepEqual(await rows.allTextContents(), ['尾声', '下篇', '上篇', '序']);
    assert.equal(await p.textContent('.rb-toc-row.is-cur'), '上篇');
    await rows.nth(1).evaluate(el => el.click());
    assert.ok(await visible('03'));
    assert.match(await p.textContent('#statusProg'), /目录 3\/4/);
    assert.equal(await p.evaluate(() => { onBoxReaderFlush(); return writes.at(-1).index; }), 1);
    await click('#nextChapBtn');
    assert.equal(await p.textContent('#runningChap'), '尾声');
    await click('#prevChapBtn');
    assert.ok(await visible('03'));
    await p.evaluate(s => sessionStorage.setItem('resume', JSON.stringify({ ...s, chapter: 'local://book/0', chapterIndex: 0 })), saved);
    await p.reload();
    await p.waitForSelector('#content p');
    assert.ok(await visible('02'));
    assert.equal(await p.textContent('#runningChap'), '上篇');
    await p.evaluate(() => sessionStorage.setItem('resume', JSON.stringify({ chapter: 'local://book/1', chapterIndex: 1, offset: 0 })));
    await p.reload();
    await p.waitForSelector('#content p');
    assert.equal(await p.textContent('#runningChap'), '上篇', '文件开头还在上一节');
    assert.equal(await p.isVisible('#chapHead'), false);
    await click('#nextChapBtn');
    assert.ok(await visible('03'));
  }
});

test('EPUB 3 只读取正文导航，保留未列出的文件，导航损坏时回退原目录', async t => {
  const epub = splitEpub();
  epub.files['OPS/content.opf'] = '<package><manifest><item properties="nav" href="toc.xhtml"/></manifest></package>';
  epub.files['OPS/toc.xhtml'] = `<html xmlns:epub="http://www.idpf.org/2007/ops">
    <nav epub:type="landmarks"><a href="b.html">地标</a></nav>
    <nav epub:type="toc"><a href="a.html">序</a><a href="a.html#%30%32"><span>上篇</span></a>
    <a href="a.html#02">重复</a><a href="https://example.org/b.html">外部</a></nav></html>`;
  for (const valid of [true, false]) {
    if (!valid) epub.files['OPS/toc.xhtml'] = '<html><nav>';
    const p = await reader(t, 'scroll', 393, 851, null, false, false, epub);
    await p.locator('#dockTocBtn').evaluate(el => el.click());
    assert.deepEqual(await p.locator('.rb-toc-row').allTextContents(), valid ? ['序', '上篇', '下篇'] : ['序', '下篇']);
  }
});

test('TXT 标题导航跨分段、同段多章与续读仍使用原进度坐标', async t => {
  const body = '<p>院子里有一棵树，树下摆着长凳。</p>\n'.repeat(60);
  const txt = {
    rows: [
      { index: 0, paragraph: 1, title: '第一章 初春', searchOffset: 7 },
      { index: 0, paragraph: 62, title: '第二章 入夏', searchOffset: 3000 },
      { index: 2, paragraph: 60, title: '第三章 深秋', searchOffset: 2900 },
    ],
    contents: [
      '<p>书名</p>\n<p>第一章 初春</p>\n' + body + '<p>第二章 入夏</p>\n' + body,
      body, body + '<p>第三章 深秋</p>\n' + body,
    ],
  };
  for (const mode of ['paged', 'scroll']) {
    const p = await reader(t, mode, 393, 851, null, false, txt);
    const click = selector => p.locator(selector).evaluate(el => el.click());
    assert.equal(await p.isVisible('#chapHead'), false);
    await click('#dockTocBtn');
    const rows = p.locator('.rb-toc-row');
    assert.deepEqual(await rows.allTextContents(), ['开篇', '第一章 初春', '第二章 入夏', '第三章 深秋']);
    await p.fill('#drawerSearchInput', '树');
    await p.evaluate(() => onBoxReaderSearchResults('树', [
      { chapterIndex: 0, offset: 100 }, { chapterIndex: 0, offset: 3200 },
      { chapterIndex: 1, offset: 100 }, { chapterIndex: 2, offset: 3050 },
    ]));
    assert.deepEqual(await p.locator('.rb-search-chap').allTextContents(),
      ['第一章 初春', '第二章 入夏', '第二章 入夏', '第三章 深秋']);
    await click('#drawerSearchClear');
    await rows.nth(2).evaluate(el => el.click());
    assert.equal(await p.textContent('#runningChap'), '第二章 入夏');
    const saved = await p.evaluate(() => { onBoxReaderFlush(); return writes.at(-1); });
    assert.equal(saved.index, 0);
    assert.ok(saved.offset > 0 && saved.context.startsWith('第二章 入夏'));
    await click('#nextChapBtn');
    assert.equal(await p.textContent('#runningChap'), '第三章 深秋');
    assert.equal(await p.evaluate(() => { onBoxReaderFlush(); return writes.at(-1).index; }), 2);
    await p.evaluate(() => sessionStorage.setItem('resume', '1'));
    await p.reload();
    await p.waitForSelector('#content p');
    assert.equal(await p.textContent('#runningChap'), '第二章 入夏');
    assert.deepEqual(await p.evaluate(() => { onBoxReaderFlush(); return writes; }), []);
    await click('#nextChapBtn');
    assert.equal(await p.textContent('#runningChap'), '第三章 深秋');
  }
});

test('TXT 恢复 Kindle 目录时重载一次，旧分段不回写也不重复同步', async t => {
  const p = await reader(t, 'scroll', 393, 851, null, false, {recover: true});
  await p.evaluate(() => {
    sessionStorage.setItem('indexed', '1');
    onBoxReaderSyncResult({reloadTxt: true});
  });
  await p.waitForFunction(() => document.querySelector('#runningChap')?.textContent === '第二章 夏日');
  assert.equal(await p.evaluate(() => sessionStorage.getItem('syncCount')), '1');
  assert.deepEqual(await p.evaluate(() => { onBoxReaderFlush(); return writes; }), []);
});

test('无目录 TXT 按分段续读和翻页，越界的同步位置不会落到末段或被误恢复', async t => {
  const p = await reader(t, 'scroll', 393, 851, null, false, true);
  assert.equal(await p.textContent('#runningChap'), '第 1 部分');
  assert.equal(await p.isDisabled('#nextChapBtn'), false);
  assert.deepEqual(await p.evaluate(() => { onBoxReaderFlush(); return writes; }), []);
  await p.evaluate(() => document.querySelector('#nextChapBtn').click());
  await p.evaluate(() => { onBoxReaderFlush(); document.querySelector('#quickSyncBtn').click(); });
  assert.equal(await p.textContent('#runningChap'), '第 2 部分');
  assert.equal(await p.evaluate(() => writes.at(-1).localOnly), true);
  assert.match(await p.textContent('#backJumpCurMeta'), /第 2\/3 部分/);
  assert.match(await p.textContent('#backJumpRefMeta'), /322.*超出/);
  assert.equal(await p.isDisabled('#backJumpRestoreBtn'), true);
  await p.evaluate(() => sessionStorage.setItem('resume', '1'));
  await p.reload();
  await p.waitForSelector('#content p');
  assert.equal(await p.textContent('#runningChap'), '第 2 部分');
  await p.evaluate(() => document.querySelector('#nextChapBtn').click());
  assert.equal(await p.textContent('#runningChap'), '第 3 部分');
  assert.equal(await p.isDisabled('#nextChapBtn'), true);
});

test('滚动到末章开头仍在读，到底才完成，末章按钮不会重置进度', async t => {
  const p = await reader(t, 'scroll');
  await p.waitForTimeout(250);
  await p.evaluate(() => { document.querySelector('#viewport').scrollTop = 160; });
  await p.waitForFunction(() => writes.length > 0);
  assert.equal(await p.evaluate(() => writes.at(-1).finished), false);
  await p.evaluate(() => { const v = document.querySelector('#viewport'); v.scrollTop = v.scrollHeight; });
  await p.waitForFunction(() => writes.at(-1).finished);
  assert.equal(await p.isDisabled('#nextChapBtn'), true);
  await p.locator('#prevChapBtn').tap();
  assert.equal(await p.textContent('#chapHead'), '章节1');
  assert.equal(await p.getAttribute('#bottomHud', 'aria-hidden'), 'true');
});

test('EPUB 图片脚注跟随字号行内显示，保留编号、点击和普通插图布局', async t => {
  for (const mode of ['paged', 'scroll']) {
    const p = await reader(t, mode);
    await p.evaluate(() => {
      const src = 'data:image/svg+xml,' + encodeURIComponent('<svg xmlns="http://www.w3.org/2000/svg" width="56" height="56"/>');
      BoxReader.loadEpubResourceText = path => path === 'notes.xhtml' ? '<aside id="n">跨章注释内容</aside>' : '';
      BoxReader.loadChapter = index => JSON.stringify({
        ok: true, index, title: '章节' + index, isEpub: true,
        html: `<p><span>正文。</span><a href="#n"><img src="${src}"/><span>[42]</span></a></p>
          <p><span>相邻。</span><img src="${src}"/> <a href="https://reader.local/book-res/notes.xhtml#n">[43]</a></p>
          <p><span>上标。</span><sup><a href="#n"><img src="${src}"/></a></sup></p>
          <p><span>图注。</span><a epub:type="noteref" href="#n"><img src="${src}"/></a></p>
          <p><a href="#figure"><img id="art" src="${src}"/></a></p>
          <aside id="n">对应的脚注内容</aside>`
      });
      document.querySelector('#prevChapBtn').click();
    });
    await p.locator('#art').evaluate(img => img.decode());
    for (const size of [18, 26]) {
      await p.locator('#content').evaluate((el, size) => { el.style.fontSize = size + 'px'; }, size);
      const rows = await p.locator('#content p').evaluateAll(ps => ps.map(row => {
        const img = row.querySelector('img');
        const rect = img.getBoundingClientRect();
        const line = row.querySelector('span')?.getBoundingClientRect();
        return {
          display: getComputedStyle(img).display, height: rect.height,
          inline: line && rect.left >= line.right && rect.bottom > line.top && rect.top < line.bottom,
          lines: row.querySelector('a').getClientRects().length,
        };
      }));
      const art = rows.pop();
      assert.equal(art.display, 'block');
      assert.equal(art.height, 56);
      for (const row of rows) {
        assert.ok(row.inline && row.height >= size * 0.6 && row.height <= size, JSON.stringify(row));
        assert.equal(row.lines, 1);
      }
    }
    await p.locator('#content p:first-child img').tap();
    await p.locator('#footnoteSheet[aria-hidden="false"]').waitFor();
    assert.equal(await p.textContent('#footnoteTitle'), '注释 [42]');
    assert.equal(await p.textContent('#footnoteBody'), '对应的脚注内容');
    await p.locator('[data-close="footnoteSheet"]').tap();
    await p.locator('#content p:nth-child(2) img').tap();
    await p.locator('#footnoteSheet[aria-hidden="false"]').waitFor();
    assert.equal(await p.textContent('#footnoteTitle'), '注释 [43]');
    assert.equal(await p.textContent('#footnoteBody'), '跨章注释内容');
  }
});

test('翻页和滚动均跳过页内重复短句，选取同屏唯一原文', async t => {
  for (const mode of ['paged', 'scroll']) {
    const p = await reader(t, mode);
    await p.evaluate(() => {
      const repeated = '<p>屋子周围很安静。</p>';
      BoxReader.loadChapter = index => JSON.stringify({
        ok: true, index, title: '章节' + index,
        html: repeated + '<p>小路尽头有一棵开满花的树。</p>' + repeated
      });
      document.querySelector('#prevChapBtn').click();
    });
    await p.waitForFunction(() => writes.length > 0);
    assert.equal(await p.evaluate(() => writes.at(-1).context), '小路尽头有一棵开满花的树。');
  }
});

test('阅读设置按需显示同步前的位置，找回后立即退出仍保留原文', async t => {
  const p = await reader(t);
  await p.evaluate(() => {
    BoxReader.positionBeforeSync = () => JSON.stringify({
      chapter: 'local://book/1', chapterIndex: 1, offset: 27, context: '第0段，石板路上', finished: false
    });
  });
  await p.touchscreen.tap(190, 380);
  await p.locator('#openMoreSheetBtn').tap();
  assert.equal(await p.textContent('#undoSyncChapter'), '章节1');
  await p.locator('#undoSyncPosition').tap();
  await p.evaluate(() => onBoxReaderFlush());
  assert.deepEqual(await p.evaluate(() => writes.at(-1)),
    {index: 1, offset: 27, context: '第0段，石板路上', finished: false, localOnly: false});
});

test('回到已同步位置后立即退出会写回原位置', async t => {
  const p = await reader(t);
  await p.touchscreen.tap(190, 380);
  await p.locator('#dockTocBtn').tap();
  await p.locator('.rb-toc-row').first().tap();
  await p.waitForFunction(() => writes.at(-1)?.index === 0);
  assert.equal(await p.evaluate(() => writes.at(-1).localOnly), true);
  await p.evaluate(() => onBoxReaderBack());
  await p.locator('#backJumpRestoreBtn').tap();
  await p.waitForFunction(() => writes.at(-1)?.index === 2);
  await p.evaluate(() => { onBoxReaderBack(); onBoxReaderFlush(); });
  assert.deepEqual(await p.evaluate(() => [writes.at(-1).index, writes.at(-1).offset, closedWithSkip]), [2, 0, false]);
});

test('慢同步不会打断翻页，点目录当前章保持页码，音量键不会穿透目录', async t => {
  const p = await reader(t);
  await p.evaluate(() => {
    onBoxReaderVolumeKey('next');
    onBoxReaderSyncResult({ok: true, silent: true, progress: {chapterIndex: 0, offset: 0}});
  });
  await p.waitForFunction(() => writes.at(-1)?.offset > 0);
  const label = await p.textContent('#statusProg');
  assert.equal(await p.textContent('#chapHead'), '章节2');
  await p.touchscreen.tap(190, 380);
  await p.locator('#dockTocBtn').tap();
  await p.evaluate(() => onBoxReaderVolumeKey('next'));
  await p.locator('.rb-toc-row.is-cur').tap();
  assert.equal(await p.textContent('#statusProg'), label);
});

test('笔记内搜索只筛选摘录与想法，保存失败保留草稿', async t => {
  const p = await reader(t);
  await p.touchscreen.tap(190, 380);
  await p.locator('#dockTocBtn').tap();
  await p.locator('#tabAnnBtn').tap();
  await p.fill('#drawerSearchInput', '不存在');
  assert.equal(await p.locator('.rb-ann-row').count(), 0);
  await p.fill('#drawerSearchInput', '记忆');
  await p.locator('.rb-ann-row').tap();
  assert.deepEqual(await p.evaluate(() => queries), []);
  await p.locator('mark.rb-hl').first().tap();
  await p.fill('#noteTextarea', '未保存的草稿');
  await p.locator('#noteSaveBtn').tap();
  assert.equal(await p.getAttribute('#noteModal', 'aria-hidden'), 'false');
  assert.equal(await p.inputValue('#noteTextarea'), '未保存的草稿');
});

for (const [width, height] of [[320,568], [740,360]]) {
  test('工具栏、设置与进度边界 ' + width + '×' + height, async t => {
    const p = await reader(t, 'paged', width, height);
    await p.touchscreen.tap(width / 2, height / 2);
    await p.locator('#dockProgressBtn').tap();
    assert.equal(await p.textContent('#progressPosition'), '3 / 3 章');
    assert.equal(await p.isDisabled('#hudNextBtn'), true);
    await p.locator('#progModeBtn').tap();
    assert.match(await p.textContent('#progressPosition'), /^1 \/ \d+ 页$/);
    assert.equal(await p.isDisabled('#hudPrevBtn'), true);
    await p.locator('#dockTypographyBtn').tap();
    assert.equal(await p.getAttribute('#topBar','aria-hidden'), 'true');
    await p.locator('#dockTypographyBtn').tap();
    await p.locator('#openMoreSheetBtn').tap();
    await p.locator('[data-mode="scroll"]').tap();
    assert.equal(await p.isVisible('#tapLeftNextSwitch'), false);
    await p.evaluate(() => onBoxReaderBack());
    await p.locator('#dockProgressBtn').tap();
    assert.equal(await p.isVisible('#progModeBtn'), false);
    assert.equal(await p.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true);
  });
}

test('确认覆盖与仅保留本地会保存不同的同步选择', async t => {
  for (const skip of [true, false]) {
    const p = await reader(t);
    await p.touchscreen.tap(190, 380);
    await p.locator('#dockTocBtn').tap();
    await p.locator('.rb-toc-row').first().tap();
    await p.evaluate(() => onBoxReaderBack());
    await p.locator(skip ? '#backJumpLocalOnlyBtn' : '#backJumpOverwriteBtn').tap();
    await p.evaluate(() => onBoxReaderFlush());
    assert.deepEqual(await p.evaluate(() => [writes.at(-1).index, writes.at(-1).localOnly, closedWithSkip]), [0, skip, skip]);
  }
});

test('长章节切换滚动和分页保留阅读段落，进度条首尾可达', async t => {
  const p = await reader(t);
  await p.touchscreen.tap(190, 380);
  await p.locator('#dockProgressBtn').tap();
  await p.locator('#progModeBtn').tap();
  const track = p.locator('#chapTrack');
  const rect = await track.boundingBox();
  await track.tap({position: {x: rect.width - 2, y: rect.height / 2}});
  await p.waitForFunction(() => writes.at(-1)?.finished);
  const before = await p.evaluate(() => writes.at(-1));
  assert.ok(before.offset > 9000);
  await p.locator('#dockTypographyBtn').tap();
  await p.locator('#dockTypographyBtn').tap();
  await p.locator('#openMoreSheetBtn').tap();
  await p.locator('[data-mode="scroll"]').tap();
  assert.ok(await p.evaluate(() => document.querySelector('#viewport').scrollTop > 3000));
  await p.locator('[data-mode="paged"]').tap();
  await p.evaluate(() => onBoxReaderBack());
  await p.locator('#dockProgressBtn').tap();
  assert.equal(await p.isDisabled('#hudNextBtn'), true);
  await track.tap({position: {x: 2, y: rect.height / 2}});
  await p.waitForFunction(() => writes.at(-1)?.offset === 0);
  assert.equal(await p.isDisabled('#hudPrevBtn'), true);
});

test('排版预设、独立微调和重置不会更改主题', async t => {
  const p = await reader(t);
  await p.evaluate(() => { BoxReader.saveSettings = raw => { window.saved = JSON.parse(raw); }; });
  await p.touchscreen.tap(190, 380);
  await p.locator('#dockTypographyBtn').tap();
  await p.locator('[data-preset="2"]').tap();
  assert.deepEqual(await p.evaluate(() => [saved.fontSize, saved.lineHeight, saved.marginH, saved.marginTop, saved.marginBottom]), [21, 2, 30, 12, 12]);
  await p.locator('#mgBottomDecBtn').tap();
  assert.equal(await p.locator('#presets .is-active').count(), 0);
  await p.locator('#lhIncBtn').tap();
  assert.equal(await p.textContent('#lhPct'), '2.05');
  const bar = p.locator('#mgTrack');
  const rect = await bar.boundingBox();
  await bar.tap({position: {x: rect.width - 2, y: 22}});
  assert.equal(await p.evaluate(() => saved.marginH), 44);
  assert.equal(await p.locator('#presets .is-active').count(), 0);
  await p.locator('#resetType').tap();
  assert.deepEqual(await p.evaluate(() => [saved.theme, saved.fontSize, saved.lineHeight, saved.marginH, saved.marginTop, saved.marginBottom]), ['light',19,1.85,25,8,8]);
});

test('顶栏避开刘海，上下边距在安全区之外调节，重新分页保留原文', async t => {
  const p = await reader(t);
  const top = async () => (await p.locator('#runningSys').boundingBox()).y;
  const bottom = async () => {
    const box = await p.locator('#statusStrip').boundingBox();
    return 851 - box.y - box.height;
  };
  assert.ok(await top() >= 32);
  await p.evaluate(() => {
    BoxReader.saveSettings = raw => { window.saved = JSON.parse(raw); };
    onBoxReaderInsets(52, 28);
    onBoxReaderVolumeKey('next');
  });
  await p.waitForFunction(() => writes.at(-1)?.offset > 0);
  const before = await p.evaluate(() => writes.at(-1).context);
  const y = await top();
  assert.ok(y >= 60);
  assert.equal(await bottom(), 36);
  await p.touchscreen.tap(190, 380);
  await p.locator('#dockTypographyBtn').tap();
  const slider = p.getByRole('slider', {name: '上边距'});
  const lower = p.getByRole('slider', {name: '下边距'});
  const rect = await slider.boundingBox();
  await slider.tap({position: {x: 2, y: 20}});
  assert.equal(await slider.getAttribute('aria-valuenow'), '0');
  assert.equal(await top(), y - 8);
  assert.ok(await top() >= 52);
  assert.equal(await bottom(), 36);
  await lower.tap({position: {x: 2, y: 20}});
  assert.equal(await bottom(), 28);
  await slider.tap({position: {x: rect.width - 2, y: 20}});
  assert.deepEqual(await p.evaluate(() => [saved.marginH, saved.marginTop, saved.marginBottom]), [25, 120, 0]);
  assert.equal(await top(), y + 112);
  assert.equal(await bottom(), 28);
  await lower.tap({position: {x: rect.width - 2, y: 20}});
  assert.equal(await lower.getAttribute('aria-valuenow'), '120');
  assert.equal(await top(), y + 112);
  assert.equal(await bottom(), 148);
  assert.equal(await p.locator('#presets .is-active').count(), 0);
  await p.evaluate(() => onBoxReaderInsets(58, 28));
  assert.equal(await top(), y + 118);
  assert.ok(await p.evaluate(text => Array.from(document.querySelectorAll('#content p')).some(el => {
    const {left} = el.getBoundingClientRect();
    return left >= 0 && left < innerWidth && el.textContent.includes(text.slice(0, 10));
  }), before));
});

test('滚动隐藏页眉页脚后，正文仍在安全区域内，上下边距不会随滚动消失', async t => {
  const p = await reader(t, 'scroll', 320, 568);
  await p.evaluate(() => sessionStorage.setItem('readerTestSettings', JSON.stringify({
    pageMode: 'scroll', showTopStatus: false, showClock: false, showProgress: false, marginV: 17
  })));
  await p.reload();
  await p.waitForSelector('#content p');
  const bounds = await p.evaluate(() => {
    onBoxReaderInsets(45, 22);
    const vp = document.querySelector('#viewport');
    vp.scrollTop = 1000;
    const {top, bottom} = vp.getBoundingClientRect();
    return [top, innerHeight - bottom, vp.scrollTop];
  });
  assert.deepEqual(bounds, [62, 39, 1000]);
  assert.equal(await p.isVisible('#runningSys'), false);
  const f = await touches(t, p);
  await f.start([280, 54]);
  await f.move([280, 145]);
  await f.end();
  assert.equal(await p.isVisible('#pageBookmark'), true);
  await f.start([72, 537]);
  await f.move([160, 537]);
  await f.paint();
  assert.match(await p.textContent('#gestureTitle'), /本章/);
  await f.end();
});

test('旧自定排版沿用上下边距，滚动模式单独调整下边距不移动顶栏', async t => {
  const p = await reader(t, 'scroll', 320, 568);
  await p.evaluate(() => sessionStorage.setItem('readerTestSettings', JSON.stringify({
    pageMode: 'scroll', customTypes: [{marginV: 31}, null]
  })));
  await p.reload();
  await p.waitForSelector('#content p');
  await p.evaluate(() => { BoxReader.saveSettings = raw => { window.saved = JSON.parse(raw); }; });
  await p.touchscreen.tap(160, 284);
  await p.locator('#dockTypographyBtn').tap();
  await p.locator('[data-preset="3"]').tap();
  assert.deepEqual(await p.evaluate(() => [saved.marginTop, saved.marginBottom]), [31, 31]);
  const vp = p.locator('#viewport');
  const before = await vp.boundingBox();
  await p.getByRole('button', {name: '增大下边距'}).tap();
  const after = await vp.boundingBox();
  assert.equal(after.y, before.y);
  assert.equal(after.height, before.height - 1);
  assert.deepEqual(await p.evaluate(() => [saved.customTypes[0].marginTop, saved.customTypes[0].marginBottom]), [31, 32]);
});

test('短屏横放时最大边距仍留出正文，转回竖屏恢复设定值', async t => {
  const p = await reader(t, 'paged', 640, 320);
  await p.evaluate(() => sessionStorage.setItem('readerTestSettings', JSON.stringify({
    marginTop: 120, marginBottom: 120
  })));
  await p.reload();
  await p.waitForSelector('#content p');
  assert.ok((await p.locator('#stage').boundingBox()).height >= 100);
  await p.setViewportSize({width: 320, height: 640});
  await p.waitForFunction(() => innerHeight === 640);
  assert.ok((await p.locator('#runningSys').boundingBox()).y >= 144);
  const footer = await p.locator('#statusStrip').boundingBox();
  assert.equal(640 - footer.y - footer.height, 132);
});

test('夜间切换和触感设置不会改变滚动位置，系统返回逐层退出', async t => {
  const p = await reader(t, 'scroll');
  await p.evaluate(() => { document.querySelector('#viewport').scrollTop = 1362; });
  await p.touchscreen.tap(190, 380);
  await p.locator('#dockAppearanceBtn').tap();
  assert.equal(await p.locator('#themeSwatches button').count(), 6);
  for (const name of ['gray','black']) await p.locator('[data-theme-val="'+name+'"]').tap();
  assert.equal(await p.textContent('#toggleNight span'), '日间');
  await p.locator('#toggleNight').tap();
  assert.equal(await p.getAttribute('html','data-theme'), 'gray');
  await p.locator('#dockAppearanceBtn').tap();
  await p.locator('#openMoreSheetBtn').tap();
  await p.locator('#openMotion').tap();
  assert.equal(await p.isVisible('#turnSpeed'), false);
  await p.locator('#hapticSwitch').tap({position: {x: 20, y: 20}});
  assert.equal(await p.getAttribute('#hapticSwitch','aria-checked'), 'false');
  await p.evaluate(() => onBoxReaderBack());
  assert.equal(await p.getAttribute('#motionSheet','aria-hidden'), 'true');
  assert.equal(await p.getAttribute('#moreSheet','aria-hidden'), 'false');
  await p.evaluate(() => onBoxReaderBack());
  assert.equal(await p.evaluate(() => document.querySelector('#viewport').scrollTop), 1362);
});

test('阅读设置、章首、无动画翻页和书签章节标记', async t => {
  const p = await reader(t);
  const f = await touches(t,p);
  await f.start([182,315]);
  await f.move([182,405]);
  await f.end();
  await p.reload();
  await p.waitForSelector('#content p');
  await p.touchscreen.tap(190, 380);
  assert.equal(await p.isVisible('#pageBookmark'), true);
  await p.locator('#openMoreSheetBtn').tap();
  await p.locator('[data-mode="instant"]').tap();
  await p.locator('#chapterStyle [data-choice="plain"]').tap();
  assert.equal(await p.isVisible('.rb-land'), false);
  await p.locator('#footerPreset [data-choice="hidden"]').tap();
  await p.locator('#showLineSwitch').tap();
  await p.evaluate(() => onBoxReaderBack());
  await p.locator('#dockTocBtn').tap();
  assert.equal(await p.locator('.rb-toc-row.is-bookmarked.is-cur').count(), 1);
  await p.locator('.rb-toc-row.is-cur').tap();
  await p.touchscreen.tap(350, 385);
  assert.equal(await p.evaluate(() => document.querySelector('#stage').style.transition), 'none');
  assert.equal(await p.isVisible('#readingLine'), true);
  assert.equal(await p.isVisible('#statusClock'), false);
});

test('目录第七项的第三章只显示一次，打开菜单不改变山水和标题位置', async t => {
  const titles = Array(17).fill('序');
  titles[6] = '第三章';
  titles[7] = '第四章　小城的春天';
  const p = await reader(t, 'paged', 393, 883, titles);
  assert.equal(await p.isVisible('#chapNumber'), false);
  assert.equal(await p.textContent('#chapHead'), '第三章');
  assert.match(await p.textContent('#statusProg'), /目录 7\/17/);
  const bounds = () => p.evaluate(() => ['.rb-land','#chapHead','#content p','.rb-land circle'].map(s => {
    const {x,y,width,height} = document.querySelector(s).getBoundingClientRect();
    return [x,y,width,height];
  }));
  const before = await bounds();
  const [, , sunWidth, sunHeight] = before[3];
  assert.ok(sunWidth > 0 && Math.abs(sunWidth - sunHeight) < 0.1);
  await p.touchscreen.tap(190, 380);
  await p.locator('#dockTypographyBtn').waitFor();
  assert.deepEqual(await bounds(), before);
  await p.locator('#dockTypographyBtn').tap();
  assert.deepEqual(await bounds(), before);
  await p.locator('#dockTypographyBtn').tap();
  await p.locator('#openMoreSheetBtn').tap();
  await p.locator('#moreSheet .rb-sheet').waitFor();
  assert.deepEqual(await bounds(), before);
  await p.evaluate(() => onBoxReaderBack());
  await p.locator('#dockTocBtn').tap();
  await p.locator('.rb-toc-row').nth(7).tap();
  assert.equal(await p.textContent('#chapNumber'), '第四章');
  assert.equal(await p.textContent('#chapHead'), '小城的春天');
});

async function dragPanel(page, selector, dy, end = 'touchEnd') {
  const el = page.locator(selector);
  const cdp = await page.context().newCDPSession(page);
  const box = await el.boundingBox();
  const x = box.x + box.width / 2, y = box.y + box.height / 2;
  const send = (type, touchPoints) => cdp.send('Input.dispatchTouchEvent', {type, touchPoints});
  try {
    await send('touchStart', [{x,y}]);
    for (let i = 1; i <= 5; i++) await send('touchMove', [{x,y:y + dy * i / 5}]);
    await page.evaluate(() => new Promise(r => requestAnimationFrame(() => requestAnimationFrame(r))));
    const moved = (await el.boundingBox()).y - box.y;
    await send(end, []);
    return moved;
  } finally {
    await cdp.detach();
  }
}

test('长目录滑到顶部后再次下拉不关闭，仍可点击选章', async t => {
  const titles = Array.from({length: 80}, (_, i) => '章节' + i);
  const p = await reader(t, 'paged', 393, 851, titles);
  await p.touchscreen.tap(190, 380);
  await p.locator('#dockTocBtn').tap();
  await p.locator('.rb-drawer').evaluate(el => Promise.all(el.getAnimations().map(a => a.finished)));
  const list = p.locator('#drawerList');
  await list.evaluate(el => { el.scrollTop = 60; });
  assert.equal(await list.evaluate(el => el.scrollTop), 60);
  await dragPanel(p, '#drawerList', 120);
  await p.waitForFunction(() => document.querySelector('#drawerList').scrollTop === 0);
  assert.equal(await p.getAttribute('#drawerSheet', 'aria-hidden'), 'false');
  assert.equal(await dragPanel(p, '#drawerList', 110), 0);
  assert.equal(await p.getAttribute('#drawerSheet', 'aria-hidden'), 'false');
  assert.equal(await p.textContent('#chapHead'), titles[6]);
  await p.locator('.rb-toc-row').first().tap();
  assert.equal(await p.getAttribute('#drawerSheet', 'aria-hidden'), 'true');
  assert.equal(await p.textContent('#chapHead'), titles[0]);
});

test('短目录下拉不关闭，标题栏和拖动条仍可下拉关闭', async t => {
  const p = await reader(t, 'scroll');
  await p.touchscreen.tap(190, 380);
  for (const handle of ['.rb-drawer-head', '.rb-sheet-grabber']) {
    await p.locator('#dockTocBtn').tap();
    await p.locator('.rb-drawer').evaluate(el => Promise.all(el.getAnimations().map(a => a.finished)));
    assert.equal(await dragPanel(p, '#drawerList', 110), 0);
    assert.equal(await p.getAttribute('#drawerSheet', 'aria-hidden'), 'false');
    await dragPanel(p, '.rb-drawer ' + handle, 110);
    assert.equal(await p.getAttribute('#drawerSheet', 'aria-hidden'), 'true');
  }
});

test('设置半屏预览，列表可滚动，拖动跟手并从松手处继续下移', async t => {
  const p = await reader(t);
  await p.touchscreen.tap(190, 380);
  await p.locator('#openMoreSheetBtn').tap();
  const card = p.locator('#moreSheet .rb-sheet');
  const head = '#readingOptions .rb-sheet-head';
  const settle = () => card.evaluate(el => Promise.all(el.getAnimations().map(a => a.finished)));
  await settle();
  const box = await card.boundingBox();
  assert.ok(box.height <= 851 * .53);
  const status = await p.locator('#statusStrip').boundingBox();
  assert.ok(status.y + status.height <= box.y + 1);
  assert.ok(await dragPanel(p, head, 38) > 30);
  await settle();
  assert.equal((await card.boundingBox()).y, box.y);
  await dragPanel(p, head, 110, 'touchCancel');
  await settle();
  assert.equal(await p.getAttribute('#moreSheet','aria-hidden'), 'false');
  const list = p.locator('#readingOptions .rb-options');
  await list.evaluate(el => { el.scrollTop = 185; });
  await dragPanel(p, '#readingOptions .rb-options', 94);
  assert.equal(await p.getAttribute('#moreSheet','aria-hidden'), 'false');
  assert.ok(await list.evaluate(el => el.scrollTop < 185));
  assert.ok(await dragPanel(p, head, 128) > 110);
  assert.equal(await p.getAttribute('#moreSheet','aria-hidden'), 'true');
  assert.ok((await card.boundingBox()).y >= box.y + 110);
  await settle();
  assert.ok((await card.boundingBox()).y >= 851);
});

test('排版开关只反馈在开关上，面板下拉关闭期间保留内容高度', async t => {
  const p = await reader(t);
  await p.touchscreen.tap(190, 380);
  await p.locator('#dockTypographyBtn').tap();
  const button = p.locator('#indentToggleBtn');
  await button.scrollIntoViewIfNeeded();
  const b = await button.boundingBox();
  const initial = await button.evaluate(el => getComputedStyle(el).backgroundColor);
  await p.mouse.move(b.x + b.width - 20, b.y + b.height/2);
  await p.mouse.down();
  assert.equal(await button.evaluate(el => getComputedStyle(el).backgroundColor), initial);
  await p.mouse.up();
  assert.equal(await button.getAttribute('aria-checked'), 'false');
  const hud = p.locator('#bottomHud');
  const height = (await hud.boundingBox()).height;
  assert.ok(await dragPanel(p, '#panelTypography .rb-panel-title', 102) > 88);
  assert.equal(await hud.getAttribute('aria-hidden'), 'true');
  assert.equal((await hud.boundingBox()).height, height);
});

test('底栏保持固定，切换时原面板淡出、新内容淡入，快速切换只保留最终选择', async t => {
  const p = await reader(t);
  await p.evaluate(() => { window.barCalls = 0; BoxReader.setHudVisible = () => window.barCalls++; });
  await p.touchscreen.tap(190, 380);
  const dock = p.locator('.rb-dock-bar');
  await p.locator('#bottomHud').evaluate(el => Promise.all(el.getAnimations().map(a => a.finished)));
  const y = (await dock.boundingBox()).y;
  await p.locator('#dockProgressBtn').tap();
  await p.waitForFunction(() => !document.querySelector('.rb-hud-body').getAnimations().length);
  const transition = await p.evaluate(() => {
    const host = document.querySelector('.rb-hud-body');
    const old = host.querySelector(':scope > .is-active');
    const from = host.clientHeight;
    document.querySelector('#dockTypographyBtn').click();
    const active = host.querySelector(':scope > .is-active');
    const animations = host.getAnimations({subtree: true}).filter(a => a instanceof Animation && !a.transitionProperty);
    for (const a of animations) { a.pause(); a.currentTime = 45; }
    const mid = host.clientHeight;
    const opacity = +getComputedStyle(old).opacity;
    for (const a of animations) a.currentTime = 128;
    const incoming = +getComputedStyle(active).opacity;
    const to = active.offsetHeight;
    for (const a of animations) a.finish();
    return {from, mid, to, opacity, incoming, dock: document.querySelector('.rb-dock-bar').getBoundingClientRect().y};
  });
  assert.ok(transition.opacity > 0 && transition.opacity < 1);
  assert.ok(transition.incoming > 0 && transition.incoming < 1);
  assert.ok(transition.mid > transition.from && transition.mid < transition.to);
  assert.ok(Math.abs(transition.dock - y) < 1);
  await p.evaluate(() => {
    for (const n of ['Appearance','Progress','Typography','Appearance']) document.getElementById('dock' + n + 'Btn').click();
  });
  await p.waitForFunction(() => !document.querySelector('.rb-hud-body').getAnimations().length);
  assert.equal(await p.locator('.rb-hud-panel:not([hidden])').count(), 1);
  assert.equal(await p.isVisible('#panelAppearance'), true);
  assert.equal(await p.getAttribute('#topBar', 'aria-hidden'), 'true');
  assert.equal(await p.evaluate(() => window.barCalls), 0);
  await p.locator('#dockAppearanceBtn').tap();
  assert.equal(await p.getAttribute('#topBar', 'aria-hidden'), 'false');
});

test('动画和阅读设置共用一个面板，完成直接回到正文且不闪回设置', async t => {
  const p = await reader(t);
  await p.touchscreen.tap(190, 380);
  await p.locator('#openMoreSheetBtn').tap();
  await p.locator('#openMotion').tap();
  await p.waitForFunction(() => document.querySelector('#readingOptions').hidden);
  assert.equal(await p.locator('#moreSheet .rb-sheet').count(),1);
  await p.locator('#motionDone').tap();
  assert.equal(await p.getAttribute('#moreSheet','aria-hidden'), 'true');
  assert.equal(await p.getAttribute('#bottomHud','aria-hidden'), 'true');
  assert.equal(await p.getAttribute('#topBar','aria-hidden'), 'true');
  assert.equal(await p.evaluate(() => new Promise(resolve => {
    let frames = 0;
    function sample() {
      if (!document.querySelector('#readingOptions').hidden) return resolve(false);
      if (++frames >= 18) return resolve(true);
      requestAnimationFrame(sample);
    }
    sample();
  })), true);
  await p.touchscreen.tap(190,380);
  await p.locator('#openMoreSheetBtn').tap();
  await p.locator('#openMotion').tap();
  await p.locator('#motionSwitch').tap();
  await p.locator('#motionBack').tap();
  assert.equal(await p.isVisible('#motionSheet'), false);
  assert.equal(await p.isVisible('#readingOptions'), true);
  assert.equal(await p.evaluate(() => document.querySelector('.rb-settings-stack').getAnimations().length), 0);
});

test('两组自定义排版独立保存，字重支持滑动和微调，段间距可关闭', async t => {
  const p = await reader(t);
  await p.evaluate(() => { BoxReader.saveSettings = raw => { window.saved = JSON.parse(raw); }; });
  await p.touchscreen.tap(190,380);
  await p.locator('#dockTypographyBtn').tap();
  const first = p.locator('[data-preset="3"]');
  const second = p.locator('[data-preset="4"]');
  await first.tap();
  await p.locator('#mgTopIncBtn').tap();
  await p.locator('#weightIncBtn').tap();
  assert.equal(await p.textContent('#weightPct'), '450');
  await p.locator('#spacingToggleBtn').tap();
  const margin = () => p.locator('#content p').first().evaluate(el => parseFloat(getComputedStyle(el).marginBottom));
  assert.equal(await margin(), 0);
  await second.tap();
  await p.locator('#mgBottomDecBtn').tap();
  await p.locator('#fontIncBtn').tap();
  const track = p.locator('#weightTrack');
  const rect = await track.boundingBox();
  await p.mouse.move(rect.x + 10, rect.y + 20);
  await p.mouse.down();
  await p.mouse.move(rect.x + rect.width - 5, rect.y + 20, {steps: 5});
  await p.mouse.up();
  await p.locator('#spacingToggleBtn').tap();
  assert.ok(await margin() > 0);
  assert.equal(await track.getAttribute('aria-valuenow'), '700');
  await first.tap();
  assert.deepEqual(await p.evaluate(() => [saved.activeType,saved.fontSize,saved.fontWeight,saved.paragraphSpacing]), [0,19,450,false]);
  await p.locator('#resetType').tap();
  await second.tap();
  assert.deepEqual(await p.evaluate(() => [saved.activeType,saved.fontSize,saved.fontWeight,saved.paragraphSpacing]), [1,20,700,true]);
  assert.equal(await p.evaluate(() => Object.hasOwn(saved.customTypes[0], 'theme')), false);
  await p.evaluate(() => sessionStorage.setItem('readerTestSettings', JSON.stringify(window.saved)));
  await p.reload();
  await p.waitForSelector('#content p');
  await p.touchscreen.tap(190,380);
  await p.locator('#dockTypographyBtn').tap();
  assert.equal(await second.getAttribute('aria-pressed'), 'true');
  assert.equal(await p.textContent('#weightPct'), '700');
  assert.equal(await p.textContent('#mgTopPct'), '9');
  assert.equal(await p.textContent('#mgBottomPct'), '7');
  await first.tap();
  assert.equal(await p.textContent('#mgTopPct'), '9');
  assert.equal(await p.textContent('#mgBottomPct'), '8');
  assert.equal(await p.textContent('#weightPct'), '450');
  assert.equal(await margin(), 0);
});

test('翻页保留普通 Kindle 图标，进度菜单提示待同步，同步时仅设备屏幕内的圆弧旋转', async t => {
  const p = await reader(t);
  await p.evaluate(() => {
    window.syncCalls = 0;
    BoxReader.syncNow = () => window.syncCalls++;
  });
  const icon = p.locator('#sysKindleSync');
  assert.equal(await p.isVisible('#sysDavSync'), false);
  const spinner = icon.locator('.rb-ks-spin');
  const device = icon.locator('.rb-ks-device');
  const appearance = () => icon.evaluate(el => {
    const css = getComputedStyle(el);
    return [css.color, css.opacity, ...Array.from(el.querySelectorAll('svg, g'), n => getComputedStyle(n).display)];
  });
  await icon.evaluate(el => Promise.all(el.getAnimations().map(a => a.finished)));
  const online = await appearance();
  await p.touchscreen.tap(345,380);
  await p.waitForFunction(() => writes.length > 0);
  assert.deepEqual(await appearance(), online);
  assert.equal(await p.evaluate(() => window.syncCalls), 0);
  await p.touchscreen.tap(190,380);
  await p.locator('#dockProgressBtn').tap();
  assert.equal(await p.textContent('#quickSyncLabel'), '待同步');
  await p.locator('#quickSyncBtn').tap();
  assert.equal(await p.evaluate(() => window.syncCalls), 1);
  assert.equal(await device.isVisible(), true);
  assert.equal(await spinner.isVisible(), true);
  assert.equal(await device.evaluate(svg => {
    const frame = svg.querySelector('rect').getBoundingClientRect();
    const line = svg.querySelector('path').getBoundingClientRect();
    const loader = svg.querySelector('.rb-ks-spin');
    const bounds = loader.getBoundingClientRect();
    if (loader.querySelectorAll('path').length !== 1 || getComputedStyle(loader).animationTimingFunction !== 'linear') return false;
    return getComputedStyle(svg).transform === 'none' && bounds.left > frame.left &&
      bounds.right < frame.right && bounds.top > frame.top && bounds.bottom < line.top;
  }), true);
  assert.equal(await spinner.evaluate(el => getComputedStyle(el).animationName), 'rbSyncSpin');
  await p.emulateMedia({reducedMotion: 'reduce'});
  assert.equal(await spinner.evaluate(el => getComputedStyle(el).animationName), 'none');
  await p.evaluate(() => onBoxReaderSyncResult({ok:true, silent:true}));
  assert.equal(await spinner.isVisible(), false);
  assert.equal(await icon.locator('.rb-ks-ok').isVisible(), true);
  await p.evaluate(() => onBoxReaderSyncResult({ok:false, silent:true}));
  assert.equal(await icon.locator('.rb-ks-err').isVisible(), true);
  await p.evaluate(() => onBoxReaderSyncResult({ok:false, silent:true, unreachable:true}));
  assert.equal(await icon.locator('.rb-ks-slash').isVisible(), true);
});

test('状态栏区分 Wi-Fi 和 Kindle 连接，电量、充电与省电提示不改变图标位置', async t => {
  const p = await reader(t, 'paged', 320, 568);
  await p.clock.install();
  await p.reload();
  await p.waitForSelector('#content p');
  const battery = p.locator('#sysBatWrap');
  const wifi = p.locator('#sysWifiIcon');
  const fill = () => p.locator('#sysBatFill').evaluate(el => el.width.baseVal.value);
  async function status(value) {
    await p.evaluate(ds => { BoxReader.getDeviceStatus = () => JSON.stringify(ds); }, value);
    await p.clock.fastForward(5100);
  }
  await status({wifi: true, batteryPct: 80});
  const bounds = await p.locator('#runningSys').boundingBox();
  assert.equal(await wifi.getAttribute('aria-label'), 'Wi-Fi 已连接');
  assert.ok(Math.abs(await fill() - 12.4) < .01);
  await status({wifi: false, connected: true, batteryPct: 15, powerSave: true});
  assert.equal(await p.isVisible('.rb-wifi-off'), true);
  assert.equal(await p.isVisible('.rb-wifi-signal'), false);
  assert.equal(await p.isVisible('#sysKindleSync.is-online'), true);
  assert.equal(await battery.getAttribute('aria-label'), '低电量 15%');
  await status({wifi: true, batteryPct: 5, charging: true, powerSave: true});
  assert.equal(await p.isVisible('.rb-bat-bolt'), true);
  assert.equal(await battery.getAttribute('aria-label'), '充电中 5%');
  await status({wifi: true, batteryPct: 50, powerSave: true});
  assert.equal(await p.isVisible('.rb-bat-bolt'), false);
  assert.equal(await battery.getAttribute('aria-label'), '省电模式 50%');
  await status({wifi: true, batteryPct: 100});
  assert.equal(await fill(), 15.5);
  await status({wifi: false, batteryPct: 0});
  assert.equal(await fill(), 0);
  assert.deepEqual(await p.locator('#runningSys').boundingBox(), bounds);
  await status({batteryPct: -1});
  assert.equal(await wifi.isVisible(), false);
  assert.equal(await battery.isVisible(), false);
});

async function touches(t,p) {
  const session = await p.context().newCDPSession(p);
  t.after(() => session.detach().catch(() => {}));
  const send = (type, points) => session.send('Input.dispatchTouchEvent', {
    type, touchPoints: points.map(([x,y], id) => ({x,y,id})),
  });
  return {
    start: (...points) => send('touchStart',points),
    move: (...points) => send('touchMove',points),
    end: () => send('touchEnd',[]),
    cancel: () => send('touchCancel',[]),
    paint: () => p.evaluate(() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve)))),
  };
}

test('手势：整页下拉跟手，短拉、回撤和取消不收藏，重复下拉移除', async t => {
  const p = await reader(t);
  const f = await touches(t,p);
  const saved = () => p.evaluate(() => JSON.parse(sessionStorage.getItem('testMarks') || '[]').some(a => a.kind === 'bookmark'));
  await p.evaluate(() => { window.vibes = 0; BoxReader.hapticTick = () => window.vibes++; });
  const positions = () => p.evaluate(() => ['readerPage','runningHead','content','statusStrip']
    .map(id => document.getElementById(id).getBoundingClientRect().top));
  const before = await positions();
  await f.start([185,365]);
  await f.move([185,406]);
  await f.paint();
  const delta = (await positions()).map((v,i)=>v-before[i]);
  assert.ok(delta.every(d=>Math.abs(d-41)<1));
  assert.equal(await p.isVisible('#pageBookmark'),false);
  await f.end();
  assert.equal(await saved(), false);
  await f.start([350,42]);
  await f.move([350,132]);
  await f.move([350,65]);
  await f.end();
  assert.equal(await saved(), false);
  await f.start([350,42]);
  await f.move([350,130]);
  await f.cancel();
  assert.equal(await saved(), false);
  for (const [x,y,value] of [[175,425,true],[89,610,false],[350,15,true],[330,310,false]]) {
    await f.start([x,y]);
    await f.move([x+5,y+102]);
    await f.paint();
    assert.equal(await p.isVisible('#pageBookmark'),value);
    assert.equal(await saved(),!value);
    await f.end();
    assert.equal(await saved(),value);
    assert.equal(await p.isVisible('#pageBookmark'),value);
    assert.equal(await p.getAttribute('#toast','aria-hidden'),'true');
    assert.equal(await p.getAttribute('#bottomHud','aria-hidden'),'true');
  }
  await p.waitForFunction(() => !document.querySelector('#readerPage').getAnimations().length);
  assert.deepEqual(await positions(),before);
  assert.ok(await p.evaluate(() => window.vibes > 0));
  assert.match(await p.textContent('#statusProg'), /· 1\//);
});

test('书签：松手立即开菜单，四个底栏面板内均可点按，红色书签不拦截触摸', async t => {
  for (const [width,height,mode] of [[393,851,'paged'],[740,360,'curl']]) {
    const p = await reader(t,mode,width,height);
    const f = await touches(t,p);
    const tap = selector => p.locator(selector).tap();
    await p.evaluate(() => onBoxReaderInsets(innerWidth>innerHeight?0:42, 17, 0, innerWidth>innerHeight?40:0));
    assert.equal(await p.locator('#bookmarkBtn, #pullRibbon').count(),0);
    const pull = async () => {
      await f.start([width*.42,height*.44]);
      await f.move([width*.42,height*.44+104]);
      await f.paint();
      // The page can move, but the containing block of fixed menus must not.
      assert.equal(await p.locator('#readerApp').evaluate(el=>getComputedStyle(el).transform),'none');
      assert.ok((await p.locator('#readerPage').boundingBox()).y > 64);
      await f.end();
      assert.equal(await p.getAttribute('#toast','aria-hidden'),'true');
    };
    await pull();
    await p.touchscreen.tap(width/2,height/2);
    await tap('#dockAppearanceBtn');
    await tap('[data-theme-val="gray"]');
    assert.equal(await p.getAttribute('html','data-theme'),'gray');
    await tap('#openBackground');
    await tap('[data-background="sample"]');
    await p.waitForSelector('#readerBackground img');
    assert.ok(await p.locator('#backgroundImage').evaluate(el => el.naturalWidth > 0));
    await tap('#backgroundDone');
    await tap('#dockTypographyBtn');
    await tap('#fontIncBtn');
    assert.equal(await p.textContent('#fontPct'),'20');
    await tap('#dockProgressBtn');
    await tap('#progModeBtn');
    assert.equal(await p.textContent('#progModeLabel'),'按页调节');
    await tap('#dockTocBtn');
    await tap('#tabAnnBtn');
    assert.ok(await p.isVisible('#tabAnnBtn.is-active'));
    await tap('#tabTocBtn');
    await tap('.rb-toc-row.is-cur.is-bookmarked');
    await p.waitForSelector('#bottomHud:not(.is-open)', {state:'attached'});
    const ribbon = await p.locator('#pageBookmark').evaluate(el => {
      const r = el.getBoundingClientRect();
      return [r.top, innerWidth-r.right, r.bottom <= document.querySelector('#runningSys').getBoundingClientRect().top,
        getComputedStyle(el).backgroundColor, document.elementFromPoint(r.left+8, r.top+8) !== el];
    });
    assert.deepEqual(ribbon,[0,width>height?63:23,true,'rgb(206, 64, 56)',true]);
    await pull();
    assert.equal(await p.isVisible('#pageBookmark'),false);
    await p.touchscreen.tap(width/2,height/2);
    await tap('#dockTypographyBtn');
    await tap('#fontDecBtn');
    assert.equal(await p.textContent('#fontPct'),'19');
  }
});

test('书签：同章多页互不影响，改排版后从目录定位，移除只影响目标页', async t => {
  const p = await reader(t, 'instant');
  const f = await touches(t, p);
  const pull = async () => {
    await f.start([175,411]);
    await f.move([175,521]);
    await f.end();
    await p.waitForFunction(() => !document.querySelector('#readerPage').getAnimations().length);
  };
  const saved = () => p.evaluate(() => JSON.parse(sessionStorage.testMarks).filter(a => a.kind === 'bookmark'));
  const ribbon = () => p.isVisible('#pageBookmark');
  await pull();
  await p.touchscreen.tap(350,385);
  assert.equal(await ribbon(), false);
  await p.touchscreen.tap(350,385);
  await pull();
  assert.equal(await ribbon(), true);
  const [first, third] = await saved();
  assert.equal(first.start, 0);
  assert.ok(third.start > 0 && third.end === third.start);
  assert.ok(third.quote && Buffer.byteLength(third.quote) <= 96);
  assert.ok(third.after);
  await p.touchscreen.tap(85,385);
  assert.equal(await ribbon(), false);
  await p.touchscreen.tap(85,385);
  assert.equal(await ribbon(), true);

  await p.reload();
  await p.waitForSelector('#pageBookmark');
  await p.touchscreen.tap(190,380);
  await p.locator('#dockTypographyBtn').tap();
  await p.locator('#fontIncBtn').tap();
  await p.locator('#dockTocBtn').tap();
  await p.locator('#tabBookmarks').tap();
  assert.equal(await p.locator('.rb-ann-row').count(), 2);
  await p.fill('#drawerSearchInput', third.after);
  assert.deepEqual(await p.evaluate(() => queries), []);
  await p.locator('.rb-ann-row').last().tap();
  await p.waitForSelector('#pageBookmark');
  await p.waitForFunction(() => writes.at(-1)?.offset > 0);
  assert.equal(await p.textContent('#statAnnCount'), '1 条');
  await pull();
  assert.deepEqual(await saved(), [first]);
  assert.equal(await ribbon(), false);
});

test('书签：同步进来的无摘录书签按原文 UTF-8 位置定位，不变成划线，远端删除即消失', async t => {
  const p = await reader(t, 'instant');
  await p.evaluate(() => {
    const all = Array.from(document.querySelectorAll('#content p'), el => el.textContent);
    const start = new TextEncoder().encode(all.slice(0, 72).join('\n') + '\n').length;
    const point = {kind:'bookmark', chapter:'local://book/2', start, end:start, id:'fromKindle'};
    onBoxReaderSyncResult({ok:true, silent:true, annotations:[point]});
  });
  assert.equal(await p.locator('mark.rb-hl').count(), 0);
  assert.equal(await p.isVisible('#pageBookmark'), false);
  await p.touchscreen.tap(190,380);
  await p.locator('#dockTocBtn').tap();
  await p.locator('#tabBookmarks').tap();
  await p.locator('.rb-ann-row').tap();
  await p.waitForSelector('#pageBookmark');
  const {x} = await p.locator('#content p').nth(72).boundingBox();
  assert.ok(x >= 0 && x < 393);
  await p.waitForFunction(() => writes.length > 0);
  await p.evaluate(() => onBoxReaderSyncResult({ok:true, silent:true, annotations:[]}));
  assert.equal(await p.isVisible('#pageBookmark'), false);
});

test('书签：旧版章节书签可显示，换章同步更新，保存失败恢复原状态', async t => {
  const p = await reader(t);
  await p.evaluate(() => localStorage.setItem('rb_marks:["","book"]','[2]'));
  await p.reload();
  await p.waitForSelector('#pageBookmark');
  assert.equal(await p.evaluate(() => localStorage.getItem('rb_marks:["","book"]')), null);
  await p.touchscreen.tap(190,380);
  await p.locator('#dockProgressBtn').tap();
  await p.locator('#hudPrevBtn').tap();
  assert.equal(await p.isVisible('#pageBookmark'),false);
  await p.locator('#hudNextBtn').tap();
  assert.equal(await p.isVisible('#pageBookmark'),true);
  await p.touchscreen.tap(190,244);
  await p.evaluate(() => { Storage.prototype.setItem = () => { throw Error('storage unavailable'); }; });
  const f = await touches(t,p);
  await f.start([152,421]);
  await f.move([152,542]);
  await f.paint();
  assert.equal(await p.isVisible('#pageBookmark'),false);
  await f.end();
  assert.equal(await p.isVisible('#pageBookmark'),true);
  assert.equal(await p.getAttribute('#toast','aria-hidden'),'true');
});

test('手势：横屏双开页下拉保留进度，重开后下拉移除，系统减少动态效果时直接归位', async t => {
  const p = await reader(t,'instant',851,393);
  await p.emulateMedia({reducedMotion:'reduce'});
  await p.evaluate(() => sessionStorage.setItem('readerTestSettings',JSON.stringify({
    pageMode:'instant',landscapeLayout:'spread',background:{source:'sample'}
  })));
  await p.reload();
  await p.waitForSelector('#readerApp.is-spread');
  await p.touchscreen.tap(781,175);
  await p.waitForFunction(()=>writes.at(-1)?.offset > 0);
  const f = await touches(t,p);
  const before = await p.textContent('#statusProg');
  const count = await p.evaluate(()=>writes.length);
  await f.start([651,187]);
  await f.move([651,282]);
  await f.paint();
  const shift = (await p.locator('#readerBackground').boundingBox()).y;
  assert.ok(shift >= 64 && shift < 95);
  await f.end();
  assert.equal((await p.locator('#readerPage').boundingBox()).y,0);
  assert.equal(await p.textContent('#statusProg'),before);
  assert.equal(await p.evaluate(()=>writes.length),count);
  await p.reload();
  await p.waitForSelector('#content p');
  assert.equal(await p.isVisible('#pageBookmark'), false);
  await p.touchscreen.tap(781,175);
  await p.waitForSelector('#pageBookmark');
  await f.start([184,88]);
  await f.move([184,180]);
  await f.end();
  assert.equal(await p.isVisible('#pageBookmark'), false);
});

// A CDP move acknowledgement can precede compositor scrolling and the reader's
// next animation frame. Keep the finger down until the viewport actually moves.
async function dragBack(p, f, from, middle, to) {
  const prior = await p.locator('#viewport').evaluate(v => v.scrollTop);
  assert.ok(prior > 0);
  await f.start(from);
  await f.move(middle);
  await f.paint();
  await f.move(to);
  try {
    await p.waitForFunction(y => document.querySelector('#viewport').scrollTop < y, prior);
    // Model a drag that stops under the finger. Releasing just after the last
    // CDP move can generate a reverse fling even when scrollTop already hit 0.
    await p.waitForTimeout(120);
  } finally {
    await f.end();
  }
}

test('手势：滚动模式在章首可从正文下拉，回读过程中不会误加书签', async t => {
  const p = await reader(t,'scroll');
  const f = await touches(t,p);
  await f.start([156,382]);
  await f.move([156,407]);
  await f.move([156,483]);
  await f.end();
  assert.equal(await p.isVisible('#pageBookmark'), true);
  const marks = () => p.evaluate(() => JSON.parse(sessionStorage.testMarks)
    .filter(a => a.kind === 'bookmark').map(a => [a.chapter, a.start]));
  assert.deepEqual(await marks(), [['2', 0]]);
  await p.locator('#viewport').evaluate(v => v.scrollTop = 50);
  await p.waitForSelector('#pageBookmark', {state:'hidden'});
  await dragBack(p, f, [175,351], [175,411], [175,518]);
  await p.waitForFunction(() => document.querySelector('#viewport').scrollTop === 0);
  await p.waitForSelector('#pageBookmark');
  assert.deepEqual(await marks(), [['2', 0]]);
  assert.equal(await p.isVisible('#pageBookmark'), true);
  assert.equal(await p.locator('#viewport').evaluate(v=>v.scrollTop),0);
});

test('手势：整页下拉不抢左侧调光、选字和第二指', async t => {
  const p = await reader(t);
  const f = await touches(t,p);
  await p.evaluate(() => {
    BoxReader.getBrightness = () => .8;
    BoxReader.setBrightness = value => { window.dragBrightness = value; };
  });
  const untouched = async () => {
    assert.equal(await p.isVisible('#pageBookmark'), false);
    assert.equal(await p.locator('#readerPage').evaluate(el=>el.style.transform),'');
  };
  await f.start([40,340]);
  await f.move([40,445]);
  await f.end();
  assert.ok(await p.evaluate(()=>dragBrightness < .8));
  await untouched();
  await f.start([172,380]);
  await f.move([172,465]);
  await f.start([172,465],[232,475]);
  await f.end();
  await untouched();
  await p.evaluate(() => getSelection().selectAllChildren(document.querySelector('#content p')));
  assert.equal(await p.evaluate(() => getSelection().isCollapsed), false);
  await f.start([216,544]);
  await f.move([216,640]);
  await f.end();
  await untouched();
  assert.equal(await p.getAttribute('#bottomHud','aria-hidden'), 'true');
});

// A tap while text is selected can dismiss the selection instead of opening the menu.
// Start from a fresh page so this case always exercises a visible menu.
test('手势：打开菜单后整页下拉不添加书签或移动正文', async t => {
  const p = await reader(t);
  const f = await touches(t,p);
  await p.touchscreen.tap(190,380);
  await p.waitForSelector('#bottomHud.is-open');
  await f.start([184,390]);
  await f.move([184,500]);
  await f.paint();
  assert.equal(await p.locator('#readerPage').evaluate(el=>el.style.transform),'');
  await f.end();
  assert.equal(await p.isVisible('#pageBookmark'), false);
  assert.equal(await p.locator('#readerPage').evaluate(el=>el.style.transform),'');
});

test('手势：捏合只在松手时排版一次，双指轻点切换日夜且不会连带翻页', async t => {
  const p = await reader(t);
  const f = await touches(t,p);
  await p.evaluate(() => { window.prefs=[]; BoxReader.saveSettings = raw => prefs.push(JSON.parse(raw)); });
  await f.start([120,365],[270,365]);
  await f.move([96,365],[294,365]);
  await f.paint();
  assert.match(await p.textContent('#gestureTitle'),/字号 22/);
  assert.equal(await p.evaluate(() => prefs.length),0);
  assert.equal(await p.locator('#content').evaluate(el => getComputedStyle(el).fontSize),'19px');
  await f.end();
  assert.deepEqual(await p.evaluate(() => prefs.map(s=>s.fontSize)),[22]);
  await f.start([120,365],[270,365]);
  await f.move([144,365],[246,365]);
  await f.end();
  assert.deepEqual(await p.evaluate(() => prefs.map(s=>s.fontSize)),[22,19]);
  await f.start([120,365],[270,365]);
  await f.move([85,365],[305,365]);
  await f.cancel();
  assert.equal(await p.evaluate(() => prefs.length),2);
  for (const expected of ['dark','light']) {
    await f.start([80,360],[290,380]);
    await f.end();
    assert.equal(await p.getAttribute('html','data-theme'),expected);
    assert.equal(await p.getAttribute('#bottomHud','aria-hidden'),'true');
    assert.match(await p.textContent('#statusProg'), /· 1\//);
  }
  await p.touchscreen.tap(340, 360);
  assert.match(await p.textContent('#statusProg'), /· 2\//);
});

test('手势：底部横滑预览实际正文、上移取消、松手跳转，轻点页码仍切换进度', async t => {
  const p = await reader(t);
  const f = await touches(t,p);
  const initial = await p.textContent('#statusProg');
  const max = Number(initial.match(/\/(\d+)页/)[1]);
  await f.start([310,825]);
  await f.move([190,821]);
  await f.paint();
  assert.match(await p.textContent('#gestureTitle'), /页 · \d+%/);
  assert.match(await p.textContent('#gestureText'), /石板路|桂花|车铃|巷里/);
  assert.equal(await p.textContent('#statusProg'),initial);
  await f.move([160,740]);
  await f.paint();
  assert.equal(await p.textContent('#gestureTitle'),'松手取消跳转');
  await f.end();
  assert.equal(await p.textContent('#statusProg'),initial);
  await f.start([90,810]);
  await f.move([373,810]);
  await f.end();
  assert.match(await p.textContent('#statusProg'),new RegExp('· '+max+'/'+max+'页'));
  await p.waitForFunction(() => writes.at(-1)?.finished);
  await p.locator('#statusRight').tap();
  assert.match(await p.textContent('#statusProg'), /100%/);
});

test('手势：滚动模式支持跳转、双指和下拉书签，正文纵滑保持自然滚动', async t => {
  const p = await reader(t,'scroll');
  const f = await touches(t,p);
  await f.start([336,40]);
  await f.move([336,140]);
  await f.end();
  assert.equal(await p.isVisible('#pageBookmark'), true);
  await f.start([100,813]);
  await f.move([185,813]);
  await f.paint();
  assert.match(await p.textContent('#gestureTitle'), /本章 · 4\d%/);
  await f.end();
  await f.paint();
  const y = () => p.locator('#viewport').evaluate(el => el.scrollTop);
  const prior = await y();
  assert.ok(prior > 1500);
  await f.start([146,380],[233,390]);
  await f.end();
  assert.equal(await p.getAttribute('html','data-theme'),'dark');
  assert.equal(await y(),prior);
  assert.equal(await p.isVisible('#pageBookmark'), false);
  await p.locator('#viewport').evaluate((v, start) => {
    // Ignore a pending scrollend from the earlier chapter jump at the same offset.
    function onScrollEnd() {
      if (v.scrollTop >= start) return;
      v.removeEventListener('scrollend', onScrollEnd);
      window.finishedScroll = true;
    }
    v.addEventListener('scrollend', onScrollEnd);
  }, prior);
  await dragBack(p, f, [335,55], [334,98], [333,150]);
  // Wait for the touch fling to finish before jumping back to the first page.
  await p.waitForFunction(() => window.finishedScroll);
  assert.ok(await y() < prior);
  await p.locator('#viewport').evaluate(v => v.scrollTop = 0);
  await p.waitForSelector('#pageBookmark');
});

test('书签：滚动中从页眉下拉定位到当前可见行，离开再回到该行可以取消', async t => {
  const p = await reader(t, 'scroll');
  const f = await touches(t,p);
  const moveTo = async top => {
    await p.locator('#viewport').evaluate((v, y) => v.scrollTop = y, top);
    await f.paint();
  };
  const pull = async () => {
    await f.start([240,14]);
    await f.move([240,128]);
    await f.end();
    await f.paint();
  };
  await p.waitForTimeout(260);
  await moveTo(2023);
  await pull();
  assert.equal(await p.isVisible('#pageBookmark'), true);
  await moveTo(0);
  assert.equal(await p.isVisible('#pageBookmark'), false);
  await moveTo(2023);
  assert.equal(await p.isVisible('#pageBookmark'), true);
  await pull();
  assert.equal(await p.isVisible('#pageBookmark'), false);
});

test('手势：四个开关单独生效并能保存，关闭后底部横滑仍为常规翻页', async t => {
  const p = await reader(t);
  await p.evaluate(() => { BoxReader.saveSettings = raw => sessionStorage.setItem('readerTestSettings', raw); });
  await p.touchscreen.tap(190,380);
  await p.locator('#openMoreSheetBtn').tap();
  const keys=['pullBookmark','pinchFont','swipeProgress','twoTapNight'];
  for (const [i,k] of keys.entries()) {
    await p.locator('#'+k+'Switch').tap();
    const settings = await p.evaluate(() => JSON.parse(sessionStorage.getItem('readerTestSettings')));
    assert.deepEqual(keys.map(key=>settings[key]),keys.map((_,j)=>j>i));
  }
  await p.reload();
  await p.waitForSelector('#content p');
  for (const k of keys) assert.equal(await p.getAttribute('#'+k+'Switch','aria-checked'),'false');
  const f = await touches(t,p);
  await f.start([355,50]); await f.move([355,130]); await f.end();
  assert.equal(await p.isVisible('#pageBookmark'), false);
  await f.start([120,365],[270,365]); await f.move([80,365],[310,365]); await f.end();
  assert.equal(await p.locator('#content').evaluate(el => getComputedStyle(el).fontSize),'19px');
  await f.start([120,365],[270,365]); await f.end();
  assert.equal(await p.getAttribute('html','data-theme'),'light');
  await f.start([310,804]); await f.move([90,804]); await f.end();
  assert.match(await p.textContent('#statusProg'),/· 2\//);
  await p.touchscreen.tap(75,375);
  assert.match(await p.textContent('#statusProg'),/· 1\//);
});


test('手势：中途调字号保留当前段落，单指触摸结束时已翻页，不等第二指', async t => {
  const p = await reader(t,'instant');
  const f = await touches(t,p);
  await p.evaluate(() => {
    window.turnTrace = [];
    document.addEventListener('click', () => turnTrace.push(document.querySelector('#statusProg').textContent));
    document.addEventListener('touchend', () => turnTrace.push(document.querySelector('#statusProg').textContent));
  });
  await p.touchscreen.tap(340,425);
  assert.match(await p.evaluate(() => turnTrace.at(-1)), /· 2\//);
  await f.start([300,405]); await f.move([90,410]); await f.end();
  assert.match(await p.evaluate(() => turnTrace.at(-1)), /· 3\//);
  await p.waitForFunction(() => writes.at(-1)?.offset > 0);
  const original = await p.evaluate(() => writes.at(-1).context);
  await f.start([120,385],[260,385]);
  await f.move([75,385],[305,385]);
  await f.end();
  assert.equal(await p.locator('#content').evaluate(el => getComputedStyle(el).fontSize),'24px');
  assert.ok(await p.evaluate(text => {
    const content = document.querySelector('#content');
    const walker = document.createTreeWalker(content,NodeFilter.SHOW_TEXT);
    for (let node; (node=walker.nextNode());) {
      const at = node.data.indexOf(text);
      if (at < 0) continue;
      const r = document.createRange();
      r.setStart(node,at);
      r.setEnd(node,at+1);
      const box = r.getBoundingClientRect();
      if (box.left >= 0 && box.right < innerWidth) return true;
    }
    return false;
  },original),original);
});

test('手势：取消、第三指和双指平移不触发日夜、翻页或菜单，选区优先', async t => {
  const p = await reader(t);
  const f = await touches(t,p);
  await f.start([135,420],[250,420]); await f.cancel();
  await f.start([135,420],[250,420],[280,320]); await f.end();
  await f.start([135,420],[250,420]); await f.move([175,420],[290,420]); await f.end();
  assert.equal(await p.getAttribute('html','data-theme'),'light');
  assert.equal(await p.getAttribute('#bottomHud','aria-hidden'),'true');
  assert.match(await p.textContent('#statusProg'), /· 1\//);
  await p.evaluate(() => {
    const r = document.createRange();
    r.selectNodeContents(document.querySelector('#content p'));
    getSelection().removeAllRanges();
    getSelection().addRange(r);
  });
  await f.start([120,410],[280,410]); await f.move([60,410],[340,410]); await f.end();
  assert.equal(await p.locator('#content').evaluate(el => getComputedStyle(el).fontSize),'19px');
  assert.equal(await p.getAttribute('html','data-theme'),'light');
});

async function curlReader(t) {
  const page = await reader(t, 'curl');
  await page.evaluate(() => {
    window.turns = [];
    window.ready = [];
    window.hiddenTurns = [];
    Object.assign(window.BoxReader, {
      beginNativeCurl(seq, dir, sx, sy, cx, cy, interactive, theme, top, bottom, from, to) {
        turns.push({seq, dir, top, bottom, from, to});
        queueMicrotask(() => window.__rbOnCurlCurCaptured(seq));
      },
      onNativeCurlTargetReady(seq) { ready.push(seq); },
      hideNativeCurl(seq) { hiddenTurns.push(seq); }
    });
  });
  return page;
}

test('仿真慢拖超过 1.5 秒不抢先写进度，取消回原页，提交一次且可复用相邻页', async t => {
  const p = await curlReader(t);
  const start = await p.textContent('#statusProg');
  await p.evaluate(() => onBoxReaderVolumeKey('next'));
  await p.waitForFunction(() => ready.length === 1);
  await p.waitForTimeout(1600);
  assert.equal(await p.textContent('#statusProg'), start);
  assert.equal(await p.evaluate(() => writes.length), 0);
  assert.equal(await p.evaluate(() => turns[0].bottom * innerHeight <= document.querySelector('#statusStrip').getBoundingClientRect().top), true);
  await p.evaluate(() => __rbOnCurlFinish(1, false));
  await p.waitForFunction(() => hiddenTurns.includes(1));
  assert.equal(await p.textContent('#statusProg'), start);
  await p.evaluate(() => onBoxReaderVolumeKey('next'));
  await p.waitForFunction(() => ready.length === 2);
  await p.evaluate(() => { __rbOnCurlFinish(1, true); __rbOnCurlFinish(2, true); });
  await p.waitForFunction(() => writes.length === 1);
  assert.notEqual(await p.textContent('#statusProg'), start);
  await p.evaluate(() => onBoxReaderVolumeKey('prev'));
  await p.waitForFunction(() => ready.length === 3);
  assert.equal(await p.evaluate(() => !!turns[1].from && turns[1].from === turns[2].to), true);
  await p.evaluate(() => __rbOnCurlFinish(3, true));
  assert.equal(await p.textContent('#statusProg'), start);
});

test('仿真跨章取消与退后台恢复原章节，迟到回调不覆盖位置', async t => {
  const p = await curlReader(t);
  const start = await p.textContent('#statusProg');
  await p.evaluate(() => onBoxReaderVolumeKey('prev'));
  await p.waitForFunction(() => ready.length === 1);
  assert.equal(await p.textContent('#chapHead'), '章节1');
  assert.equal(await p.textContent('#statusProg'), start);
  await p.evaluate(() => { onBoxReaderFlush(); __rbOnCurlFinish(1, true); });
  assert.equal(await p.textContent('#chapHead'), '章节2');
  assert.equal(await p.textContent('#statusProg'), start);
  assert.equal(await p.evaluate(() => writes.length), 0);
  await p.evaluate(() => onBoxReaderVolumeKey('prev'));
  await p.waitForFunction(() => ready.length === 2);
  await p.evaluate(() => __rbOnCurlFinish(2, true));
  await p.waitForFunction(() => writes.at(-1)?.index === 1);
  assert.equal(await p.textContent('#chapHead'), '章节1');
});

test('回翻停在半途重新排版仍预览上一页，取消只恢复原页', async t => {
  const p = await curlReader(t);
  const x = () => p.locator('#stage').evaluate(el => el.getBoundingClientRect().left);
  const previous = await x();
  await p.evaluate(() => onBoxReaderVolumeKey('next'));
  await p.waitForFunction(() => ready.length === 1);
  await p.evaluate(() => __rbOnCurlFinish(1, true));
  const original = await x();
  const label = await p.textContent('#statusProg');
  assert.ok(original < previous);
  await p.evaluate(() => onBoxReaderVolumeKey('prev'));
  await p.waitForFunction(() => ready.length === 2);
  await p.evaluate(() => window.dispatchEvent(new Event('resize')));
  assert.equal(await x(), previous);
  assert.equal(await p.textContent('#statusProg'), label);
  await p.evaluate(() => __rbOnCurlFinish(2, false));
  await p.waitForFunction(() => hiddenTurns.includes(2));
  assert.equal(await x(), original);
  assert.equal(await p.textContent('#statusProg'), label);
});

test('连点同一翻页区依次播放，异步回调只推进一次', async t => {
  const p = await curlReader(t);
  await p.evaluate(() => {
    window.spedUp = [];
    BoxReader.speedUpNativeCurl = seq => spedUp.push(seq);
  });
  const tap = () => p.touchscreen.tap(345, 432);
  await tap();
  await p.waitForFunction(() => ready.length === 1);
  for (const gap of [105, 190]) {
    await p.waitForTimeout(gap);
    await tap();
  }
  assert.equal(await p.evaluate(() => turns.length), 1);
  await p.evaluate(() => __rbOnCurlFinish(1, true));
  assert.equal(await p.evaluate(() => turns.length), 2);
  await p.waitForFunction(() => ready.length === 2);
  await p.evaluate(() => { __rbOnCurlFinish(1, true); __rbOnCurlFinish(2, true); });
  await p.waitForFunction(() => ready.length === 3);
  await p.evaluate(() => __rbOnCurlFinish(3, true));
  assert.deepEqual(await p.evaluate(() => turns.map(t => t.dir)), [1,1,1]);
  assert.equal(await p.evaluate(() => turns[0].to === turns[1].from && turns[1].to === turns[2].from), true);
  assert.deepEqual(await p.evaluate(() => spedUp), [1,2]);
});

test('连点可反向，点中间不插入翻页，取消时清空待翻请求', async t => {
  const p = await curlReader(t);
  const start = await p.textContent('#statusProg');
  const tap = x => p.touchscreen.tap(x, 433);
  await tap(345);
  await tap(185);
  await tap(42);
  await p.waitForFunction(() => ready.length === 1);
  await p.evaluate(() => __rbOnCurlFinish(1, true));
  await p.waitForFunction(() => ready.length === 2);
  assert.deepEqual(await p.evaluate(() => turns.map(t => t.dir)), [1,-1]);
  await p.evaluate(() => __rbOnCurlFinish(2, true));
  assert.equal(await p.textContent('#statusProg'), start);
  await tap(345);
  await tap(345);
  await p.evaluate(() => __rbOnCurlFinish(3, false));
  assert.equal(await p.evaluate(() => turns.length), 3);
  await tap(345);
  await p.waitForFunction(() => ready.includes(4));
  await p.evaluate(() => __rbOnCurlFinish(4, true));
  assert.equal(await p.evaluate(() => turns.length), 4);
});

test('连点最多等待三次，退后台清空剩余请求', async t => {
  const p = await curlReader(t);
  await p.evaluate(() => {
    for (let i = 0; i < 8; i++) onBoxReaderVolumeKey('next');
  });
  for (let seq = 1; seq <= 4; seq++) {
    await p.waitForFunction(n => ready.includes(n), seq);
    await p.evaluate(n => __rbOnCurlFinish(n, true), seq);
  }
  assert.equal(await p.evaluate(() => turns.length), 4);
  await p.evaluate(() => {
    onBoxReaderVolumeKey('next');
    onBoxReaderVolumeKey('next');
    onBoxReaderFlush();
    __rbOnCurlFinish(5, true);
    onBoxReaderVolumeKey('next');
  });
  await p.waitForFunction(() => ready.includes(6));
  await p.evaluate(() => __rbOnCurlFinish(6, true));
  assert.equal(await p.evaluate(() => turns.length), 6);
});

test('云端笔记冲突显示各版内容，点击只确认所见版本', async t => {
  const p = await reader(t);
  await p.evaluate(() => {
    BoxReader.syncNow = (id) => { window.resolved = id; };
    window.onBoxReaderSyncResult({dual:true, dualConflict:{title:'选择要保留的笔记',options:[
      {source:'手机',text:'第一版',action:'a'},
      {source:'Kindle',text:'第二版',action:'b'},
      {source:'WebDAV',text:'<em>第三版</em>',action:'c'}
    ]}});
  });
  const cards = p.locator('#conflictModal .rb-conflict-card');
  assert.equal(await cards.count(),3);
  assert.equal(await cards.nth(2).locator('em').count(),0);
  await cards.nth(2).tap();
  assert.equal(await p.evaluate(() => window.resolved),'c');
});

test('Kindle 写锁不误报冲突，WebDAV 成功后保留手动重试', async t => {
  const p = await reader(t, 'paged', 393, 851, null, true);
  const message = '已同步到 WebDAV，Kindle 待同步';
  await p.evaluate(message => {
    window.syncCalls = 0;
    BoxReader.syncNow = () => { window.syncCalls++; };
    window.onBoxReaderSyncResult({dual:true, online:true, ok:true, silent:false,
      partial:true, hasUnsynced:true, lanPending:true, davComplete:true, message});
  }, message);
  assert.equal(await p.textContent('#toast.is-warn'), message);
  assert.equal(await p.getAttribute('#sysKindleSync','aria-label'), 'Kindle 待同步');
  assert.equal(await p.isVisible('#sysKindleSync .rb-ks-ok'), false);
  assert.equal(await p.isVisible('#sysDavSync .rb-ks-ok'), true);
  assert.equal(await p.textContent('#quickSyncLabel'), '待同步');
  assert.equal(await p.getAttribute('#conflictModal', 'aria-hidden'), 'true');
  assert.equal(await p.locator('#conflictModal.is-open').count(), 0);
  assert.equal(await p.evaluate(() => window.syncCalls), 0);
  await p.touchscreen.tap(190,380);
  await p.locator('#dockProgressBtn').tap();
  await p.locator('#quickSyncBtn').tap();
  assert.equal(await p.evaluate(() => window.syncCalls), 1);
  await p.evaluate(() => window.onBoxReaderSyncResult({
    ok:true, dual:true, online:true, davComplete:true, message:'已同步到 Kindle 和 WebDAV'
  }));
  assert.equal(await p.textContent('#quickSyncLabel'), '已同步');
});

test('仅 WebDAV 成功不会把离线 Kindle 显示为在线', async t => {
  const p = await reader(t, 'paged', 393, 851, null, true);
  await p.evaluate(() => window.onBoxReaderSyncStart());
  assert.equal(await p.isVisible('#sysKindleSync .rb-ks-slash'), true);
  assert.equal(await p.isVisible('#sysDavSync .rb-ks-spin'), true);
  await p.evaluate(() => window.onBoxReaderSyncResult({
    dual: true, online: false, ok: true, silent: true, davComplete:true, message: '已同步到 WebDAV'
  }));
  assert.equal(await p.getAttribute('#sysKindleSync','aria-label'),'Kindle 离线');
  assert.equal(await p.isVisible('#sysKindleSync .rb-ks-slash'), true);
  assert.equal(await p.isVisible('#sysKindleSync .rb-ks-ok'), false);
  assert.equal(await p.getAttribute('#sysDavSync','aria-label'),'已同步到 WebDAV');
  assert.equal(await p.isVisible('#sysDavSync .rb-ks-ok'), true);
  assert.equal(await p.textContent('#quickSyncLabel'),'已同步');
  assert.equal(await p.locator('#quickSyncBtn.is-online').count(),0);
});

test('双通道图标分别显示成功、错误和待处理状态，对勾复位不清除另一端的错误', async t => {
  const p = await reader(t, 'paged', 320, 568, null, true);
  await p.clock.install();
  const result = data => p.evaluate(data => onBoxReaderSyncResult({dual:true, silent:true, ...data}), data);
  const icons = () => p.evaluate(() => ['sysKindleSync','sysDavSync'].map(id =>
    Array.from(document.getElementById(id).querySelectorAll('.rb-ks-g'))
      .filter(el => getComputedStyle(el).display !== 'none').map(el => el.classList[1]).join()));
  await p.evaluate(() => { onBoxReaderOnlineChanged(true); onBoxReaderSyncStart(); });
  assert.deepEqual(await icons(), ['rb-ks-spin','rb-ks-spin']);
  assert.deepEqual(await p.locator('#sysDavSync svg').evaluate(el => {
    const {width, height} = el.getBoundingClientRect();
    return [width, height, getComputedStyle(el).strokeWidth];
  }), [15, 15, '1.55px']);
  const rings = await p.locator('#runningSys .rb-ks-spin').evaluateAll(nodes => nodes.map(el => {
    const css = getComputedStyle(el);
    const path = el.querySelector('path');
    const matrix = path.getScreenCTM();
    return [css.animationName, css.animationDuration, css.animationTimingFunction,
      Math.round(path.getTotalLength() * Math.hypot(matrix.a, matrix.b) * 10)];
  }));
  assert.deepEqual(rings[0], rings[1]);
  await result({ok:true, online:true, davComplete:true});
  assert.deepEqual(await icons(), ['rb-ks-ok','rb-ks-ok']);
  await result({ok:true, online:true, partial:true, davComplete:false, hasUnsynced:true});
  assert.deepEqual(await icons(), ['rb-ks-ok','rb-ks-err']);
  await p.clock.runFor(2600);
  assert.deepEqual(await icons(), ['','rb-ks-err']);
  await result({ok:false, online:false, davComplete:false});
  assert.deepEqual(await icons(), ['rb-ks-slash','rb-ks-err']);
  await result({ok:true, online:false, davComplete:true});
  await p.clock.runFor(2600);
  assert.deepEqual(await icons(), ['rb-ks-slash','']);
  await result({ok:false, online:true, davComplete:true, dualConflict:{
    title:'选择阅读位置', options:[{source:'手机', action:'p', text:'示例'}]}});
  assert.deepEqual(await icons(), ['','']);
  assert.equal(await p.getAttribute('#conflictModal','aria-hidden'),'false');
});

test('阅读位置冲突弹窗暂停计时，选定后继续累计', async t => {
  const p = await reader(t);
  await p.clock.install();
  await p.reload();
  await p.waitForSelector('#content p');
  await p.evaluate(() => {
    window.elapsed = 0;
    BoxReader.recordReadingSeconds = n => { window.elapsed += n; };
    BoxReader.syncNow = () => {};
  });
  await p.clock.runFor(10200);
  await p.evaluate(() => window.onBoxReaderSyncResult({
    dual:true, dualConflict:{title:'选择阅读位置',options:[{source:'手机',text:'正文',action:'a'}]}
  }));
  await p.clock.runFor(35000);
  assert.equal(await p.evaluate(() => elapsed), 0);
  await p.locator('#conflictModal .rb-conflict-card').first().tap();
  await p.clock.runFor(26000);
  assert.equal(await p.evaluate(() => elapsed), 30);
});

test('双通道冲突显示实际章名和进度，百分比相同时按原文位置比较，允许选回较早处', async t => {
  const p = await reader(t, 'paged', 320, 680, ['封面','序','一','二','三','四','第三章'], true);
  await p.evaluate(() => {
    BoxReader.syncNow = id => { window.chosen = id; };
    const choice = (source, offset, action) => ({
      source, action, bookPct: 38, chapterPct: 69, progress: {chapterIndex: 6, offset, context: '一段正文'}
    });
    window.onBoxReaderSyncResult({dual: true, dualConflict: {
      title: '选择阅读位置', options: [choice('手机', 1800, 'a'), choice('Kindle', 1801, 'b')]
    }});
  });
  const cards = p.locator('#conflictModal .rb-conflict-card');
  assert.equal(await cards.count(), 2);
  assert.equal(await cards.nth(1).locator('.rb-conflict-tag').textContent(), '读得更远');
  assert.equal(await cards.nth(0).locator('.rb-conflict-tag').count(), 0);
  assert.equal(await cards.nth(1).locator('.rb-conflict-percent').textContent(), '全书 38%');
  assert.equal(await cards.nth(1).locator('.rb-conflict-meta').textContent(), '第三章 · 本章 69%');
  assert.ok(await cards.evaluateAll(list => list.every(el => el.scrollWidth <= el.clientWidth)));
  await cards.first().tap();
  assert.equal(await p.evaluate(() => window.chosen), 'a');
});

test('读完优先于更大偏移，切回局域网时手机也可领先', async t => {
  const p = await reader(t);
  await p.evaluate(() => {
    BoxReader.syncNow = id => { window.chosen = id; };
    window.onBoxReaderSyncResult({dual:true, dualConflict:{title:'选择阅读位置', options:[
      {source:'手机',progress:{chapterIndex:1,offset:900},bookPct:40,chapterPct:80},
      {source:'Kindle',progress:{chapterIndex:2,offset:800},bookPct:90,chapterPct:70},
      {source:'WebDAV',progress:{chapterIndex:2,offset:0,finished:true},bookPct:100,chapterPct:100}
    ]}});
  });
  const ahead = p.locator('#conflictModal .is-ahead');
  assert.equal(await ahead.locator('strong').textContent(),'WebDAV');
  assert.equal(await ahead.locator('.rb-conflict-percent').textContent(),'已读完');
  await p.evaluate(() => window.onBoxReaderSyncResult({conflict:{
    localProgress:{chapterIndex:2,offset:0},remoteProgress:{chapterIndex:1,offset:19000},
    localPct:67,remotePct:65,localChapterPct:0,remoteChapterPct:95
  }}));
  assert.equal(await ahead.locator('strong').textContent(),'手机');
  await ahead.tap();
  assert.equal(await p.evaluate(() => window.chosen),'local');
});

// A paragraph may span two columns, so test the target text itself.
async function textOnScreen(p, text) {
  return p.evaluate(needle => {
    const walker = document.createTreeWalker(document.querySelector('#content'), NodeFilter.SHOW_TEXT);
    const viewport = document.querySelector('#viewport').getBoundingClientRect();
    for (let node; (node = walker.nextNode());) {
      const i = node.data.indexOf(needle);
      if (i < 0) continue;
      const range = document.createRange();
      range.setStart(node, i);
      range.setEnd(node, i + 1);
      const r = range.getBoundingClientRect();
      if (r.left >= 0 && r.right <= innerWidth && r.bottom > viewport.top && r.top < viewport.bottom) return true;
    }
    return false;
  }, text);
}

test('横屏双开页保留已读原文，旋转和安全区变化不改写进度', async t => {
  const p = await reader(t);
  const spread = p.locator('#readerApp.is-spread');
  await p.evaluate(() => { for (let i = 0; i < 6; i++) onBoxReaderVolumeKey('next'); });
  await p.waitForFunction(() => writes.at(-1)?.offset > 0);
  const original = await p.evaluate(() => writes.at(-1));
  assert.ok(await textOnScreen(p, original.context));
  await p.setViewportSize({width: 851, height: 393});
  await spread.waitFor();
  for (const [left,right] of [[36,0],[0,38]]) {
    await p.evaluate(([l,r]) => onBoxReaderInsets(0,12,l,r), [left,right]);
    const head = await p.locator('#runningHead').evaluate(el => getComputedStyle(el).paddingLeft);
    assert.equal(head, (25 + left) + 'px');
    const stage = await p.locator('#stage').boundingBox();
    assert.equal(stage.width, 851 - 50 - left - right);
    assert.ok(await textOnScreen(p, original.context));
    await p.evaluate(() => onBoxReaderFlush());
    assert.deepEqual(await p.evaluate(() => writes.at(-1)), original);
  }
  await p.setViewportSize({width: 393, height: 851});
  await spread.waitFor({state:'detached'});
  await p.evaluate(() => { onBoxReaderInsets(24,12,0,0); onBoxReaderFlush(); });
  assert.ok(await textOnScreen(p, original.context));
  assert.deepEqual(await p.evaluate(() => writes.at(-1)), original);
});

test('横屏排版与方向独立保存，滚动、大字窄屏回退单栏，重置恢复默认', async t => {
  const p = await reader(t, 'paged', 851,393);
  const columns = () => p.locator('#stage').evaluate(el => getComputedStyle(el).columnCount);
  assert.equal(await columns(), '2');
  await p.evaluate(() => { BoxReader.saveSettings = raw => { window.saved = JSON.parse(raw); }; });
  await p.touchscreen.tap(420,180);
  await p.locator('#openMoreSheetBtn').tap();
  for (const direction of ['left','right','portrait','system']) {
    await p.locator('#screenDirection [data-choice="' + direction + '"]').tap();
    assert.equal(await p.evaluate(() => saved.screenDirection), direction);
  }
  await p.locator('#landscapeLayout [data-choice="single"]').tap();
  assert.equal(await columns(),'1');
  assert.equal(await p.evaluate(() => saved.landscapeLayout),'single');
  await p.locator('#landscapeLayout [data-choice="spread"]').tap();
  assert.equal(await columns(),'2');
  await p.locator('[data-mode="scroll"]').tap();
  assert.equal(await p.isVisible('#landscapeLayout'),false);
  assert.equal(await columns(),'auto');
  await p.locator('[data-mode="paged"]').tap();
  assert.equal(await columns(),'2');
  await p.locator('#resetReader').tap();
  assert.deepEqual(await p.evaluate(() => [saved.screenDirection,saved.landscapeLayout]),['system','spread']);
  await p.evaluate(() => sessionStorage.setItem('readerTestSettings',JSON.stringify({...saved,fontSize:30})));
  await p.setViewportSize({width:640,height:360});
  await p.reload();
  await p.waitForSelector('#content p');
  assert.equal(await columns(),'1');
  await p.setViewportSize({width:960,height:480});
  await p.locator('#readerApp.is-spread').waitFor();
  assert.equal(await columns(),'2');
});

test('横屏双开页一屏翻两栏，奇数栏章末留白且跨章回翻一致', async t => {
  const p = await reader(t,'instant',851,393);
  await p.evaluate(() => {
    BoxReader.loadChapter = index => JSON.stringify({
      ok: true, index, title: '章节' + index,
      html: [1,2,3].map(n => '<p' + (n > 1 ? ' style="break-before:column"' : '') + '>第' + n + '栏的正文在这里。</p>').join('')
    });
    document.querySelector('#prevChapBtn').click();
  });
  const positions = () => p.locator('#content p').evaluateAll(ps => ps.map(p=>p.getBoundingClientRect().left));
  const [left, right, next] = await positions();
  assert.ok(left >= 0 && left < 425 && right > 425 && right < 851 && next > 851);
  await p.touchscreen.tap(740,180);
  const after = await positions();
  assert.ok(after[1] < 0 && Math.abs(after[2] - left) < 1);
  assert.match(await p.textContent('#statusProg'),/2\/2页/);
  await p.evaluate(() => onBoxReaderVolumeKey('next'));
  assert.equal(await p.textContent('#chapHead'), '章节2');
  await p.evaluate(() => onBoxReaderVolumeKey('prev'));
  assert.equal(await p.textContent('#chapHead'), '章节1');
  assert.deepEqual(await positions(),after);
});

test('横屏双开页退出仿真预览，竖屏恢复原仿真设置', async t => {
  const p = await curlReader(t);
  await p.evaluate(() => onBoxReaderVolumeKey('next'));
  await p.waitForFunction(() => ready.length === 1);
  await p.setViewportSize({width:851,height:393});
  await p.locator('#readerApp.is-spread').waitFor();
  await p.waitForFunction(() => hiddenTurns.includes(1));
  await p.evaluate(() => { __rbOnCurlFinish(1,true); onBoxReaderVolumeKey('next'); });
  await p.waitForFunction(() => writes.at(-1)?.offset > 0);
  assert.equal(await p.evaluate(() => turns.length),1);
  await p.setViewportSize({width:393,height:851});
  await p.locator('#readerApp.is-curl').waitFor();
  await p.evaluate(() => onBoxReaderVolumeKey('next'));
  await p.waitForFunction(() => ready.includes(2));
  await p.evaluate(() => __rbOnCurlFinish(2,false));
});

test('横屏旋转发生在滚动保存前仍定位原文', async t => {
  const p = await reader(t,'scroll');
  await p.waitForTimeout(250);
  const original = await p.evaluate(async () => {
    const vp = document.querySelector('#viewport');
    const target = document.querySelectorAll('#content p')[50];
    vp.scrollTop += target.getBoundingClientRect().top - vp.getBoundingClientRect().top - 8;
    await new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve)));
    return target.textContent.slice(0,5);
  });
  await p.setViewportSize({width:851,height:393});
  await p.waitForFunction(() => writes.length > 0);
  assert.ok(await textOnScreen(p,original));
  assert.equal(await p.locator('#readerApp.is-spread').count(),0);
  await p.setViewportSize({width:393,height:851});
  await p.waitForFunction(() => document.querySelector('#viewport').scrollTop > 4000);
  assert.ok(await textOnScreen(p,original));
});

test('横屏双开页同步到右栏，切单页再返回仍能看到目标', async t => {
  const p = await reader(t, 'instant', 851, 393);
  const target = await p.evaluate(() => {
    const content = document.querySelector('#content');
    const stage = document.querySelector('#stage');
    const step = stage.getBoundingClientRect().width + parseFloat(getComputedStyle(stage).columnGap);
    const para = Array.from(content.querySelectorAll('p')).find(el => {
      const x = el.getClientRects()[0].left - 4 * step;
      return x > innerWidth / 2 && x < innerWidth;
    });
    const context = para.textContent.slice(0, 12);
    const offset = new TextEncoder().encode(content.textContent.split(context)[0]).length;
    onBoxReaderSyncResult({ok:true, progress:{chapter:'local://book/2',chapterIndex:2,context,offset}});
    return context;
  });
  assert.ok(await textOnScreen(p, target));
  assert.match(await p.textContent('#statusProg'), /· 5\//);
  for (const layout of ['single', 'spread']) {
    await p.evaluate(choice => document.querySelector('#landscapeLayout [data-choice="' + choice + '"]').click(), layout);
    assert.ok(await textOnScreen(p, target));
  }
  await p.evaluate(() => onBoxReaderFlush());
  assert.equal(await p.evaluate(() => writes.length), 0);
});

test('外观保留原有纸面，墨夜之后为纯黑白字，旧暮色自动迁移', async t => {
  const p = await reader(t);
  await p.evaluate(() => sessionStorage.setItem('readerTestSettings', JSON.stringify({theme:'dusk', paperStyle:'pure'})));
  await p.reload();
  await p.waitForSelector('#content p');
  assert.equal(await p.getAttribute('html','data-theme'), 'black');
  await p.touchscreen.tap(190,380);
  await p.locator('#dockAppearanceBtn').tap();
  assert.deepEqual(await p.locator('#themeSwatches .rb-theme-name').allTextContents(), ['素白','暖纸','青笺','雾灰','墨夜','纯黑']);
  assert.equal(await p.locator('#paperSwatches button').count(), 4);
  for (const name of ['dark','black']) await p.locator('[data-theme-val="' + name + '"]').tap();
  assert.deepEqual(await p.evaluate(() => [
    getComputedStyle(document.querySelector('#readerApp')).backgroundColor,
    getComputedStyle(document.querySelector('#content p')).color,
    document.querySelector('#toggleNight span').textContent
  ]), ['rgb(0, 0, 0)','rgb(255, 255, 255)','日间']);
});

test('背景图二级菜单进退方向相反，底栏和正文不动，快速返回不残留面板', async t => {
  const p = await reader(t);
  await p.touchscreen.tap(190,380);
  await p.locator('#dockAppearanceBtn').tap();
  const settle = () => p.waitForFunction(() => !document.querySelector('.rb-hud-body').getAnimations().length);
  await settle();
  const measure = () => p.evaluate(() => ['.rb-dock-bar','#content p'].map(s=>document.querySelector(s).getBoundingClientRect().y));
  const initial = await measure();
  for (const direction of [1,-1]) {
    const result = await p.evaluate(dir => {
      const host = document.querySelector('.rb-hud-body');
      const old = host.querySelector(':scope > .is-active');
      const from = host.clientHeight;
      if (dir === 1) document.querySelector('#openBackground').click();
      else onBoxReaderBack();
      const next = host.querySelector(':scope > .is-active');
      const h = next.clientHeight;
      const animations = host.getAnimations({subtree:true}).filter(a=>!a.transitionProperty);
      for (const a of animations) { a.pause(); a.currentTime=75; }
      const x = el => new DOMMatrix(getComputedStyle(el).transform).m41;
      const mid = [x(old), x(next), host.clientHeight, document.querySelector('.rb-dock-bar').getBoundingClientRect().y];
      for (const a of animations) a.finish();
      return {mid,from,h};
    }, direction);
    const [oldX,newX,mid,dock] = result.mid;
    assert.ok(oldX * direction < 0 && newX * direction > 0, JSON.stringify({direction,result}));
    assert.ok(mid > Math.min(result.from,result.h) && mid < Math.max(result.from,result.h));
    assert.ok(Math.abs(initial[0]-dock) < 1);
    await settle();
    assert.deepEqual(await measure(), initial);
    assert.equal(await p.getAttribute('#dockAppearanceBtn','aria-expanded'),'true');
  }
  await p.evaluate(() => {
    for (let i=0;i<8;i++) {
      document.querySelector('#openBackground').click();
      document.querySelector('#backgroundBack').click();
    }
  });
  await settle();
  assert.equal(await p.locator('.rb-hud-panel:not([hidden])').count(),1);
  assert.equal(await p.locator('.rb-hud-body .is-leaving').count(),0);
  assert.equal(await p.isVisible('#panelAppearance'),true);
  await p.emulateMedia({reducedMotion:'reduce'});
  await p.locator('#openBackground').tap();
  assert.equal(await p.locator('.rb-hud-body').evaluate(e=>e.getAnimations().length),0);
  await p.locator('#backgroundDone').tap();
  assert.equal(await p.isVisible('#panelAppearance'),true);
});

test('选图、裁剪取消、替换及移除只影响本地背景，重开保留参数', async t => {
  const p=await reader(t,'scroll');
  await p.route('https://reader.local/**', route=>{
    const name = new URL(route.request().url()).pathname.slice(1);
    const asset = name.endsWith('.jpg') ? 'mountains.webp' : name;
    return route.fulfill({path:new URL('../../android-app/app/src/main/assets/reader/'+asset,import.meta.url).pathname});
  });
  await p.addInitScript(()=>{
    window.photoLog=[];
    const install=()=>{
      const get=BoxReader.getInitData;
      Object.assign(BoxReader,{
        getInitData:()=>JSON.stringify({...JSON.parse(get()),hasBackgroundPhoto:!!sessionStorage.photo}),
        saveSettings:raw=>{sessionStorage.readerTestSettings=raw;},
        chooseBackgroundPhoto:()=>onReaderPhoto('ready'),
        finishBackgroundPhoto:apply=>{photoLog.push(apply);if(apply)sessionStorage.photo='1';return true;},
        removeBackgroundPhoto:()=>{sessionStorage.removeItem('photo');return true;}
      });
    };
    window.installPhotoMock=install;
  });
  await p.route('https://reader.local/reader.html',async route=>{
    const {readFileSync}=await import('node:fs');
    const html=readFileSync(new URL('../../android-app/app/src/main/assets/reader/reader.html',import.meta.url),'utf8');
    await route.fulfill({contentType:'text/html',body:html.replace('<script src="reader.js">','<script>installPhotoMock()</script><script src="reader.js">')});
  });
  await p.goto('https://reader.local/reader.html');
  await p.waitForSelector('#content p');
  const tap=s=>p.locator(s).tap();
  const open=async()=>{await p.touchscreen.tap(190,380);await tap('#dockAppearanceBtn');await tap('#openBackground');};
  await p.locator('#viewport').evaluate(el=>el.scrollTop=1290);
  await open();
  await tap('[data-background="photo"]');
  await p.waitForSelector('#cropApply:enabled');
  await p.evaluate(()=>onBoxReaderBack());
  assert.deepEqual(await p.evaluate(()=>photoLog),[false]);
  assert.equal(await p.isVisible('#readerBackground'),false);
  await tap('[data-background="photo"]');
  await p.waitForSelector('#cropApply:enabled');
  await p.locator('#backgroundZoom').press('End');
  await p.mouse.move(125,240);
  await p.mouse.down();
  await p.mouse.move(195,290,{steps:3});
  await p.mouse.up();
  await tap('#cropApply');
  await p.locator('#backgroundBlur').press('ArrowRight');
  await p.locator('#backgroundAlpha').press('ArrowRight');
  const settings=()=>p.evaluate(()=>JSON.parse(sessionStorage.readerTestSettings).background);
  const saved=await settings();
  assert.equal(saved.source,'photo');
  assert.equal(saved.blur,1);
  assert.equal(saved.alpha,25);
  assert.equal(saved.photo.zoom,300);
  assert.ok(saved.photo.x<.5 && saved.photo.y<.5);
  await tap('#backgroundReplace');
  await tap('#cropCancel');
  assert.deepEqual(await settings(),saved);
  assert.equal(await p.locator('#viewport').evaluate(el=>el.scrollTop),1290);
  await p.reload();
  await p.waitForSelector('#readerBackground img');
  assert.equal(await p.locator('#backgroundImage').evaluate(el=>el.style.width),'300%');
  await open();
  // A slow or corrupt replacement must leave the previous photo on screen.
  await p.evaluate(() => {
    const decode = HTMLImageElement.prototype.decode;
    HTMLImageElement.prototype.decode = function() {
      HTMLImageElement.prototype.decode = decode;
      return new Promise((_,reject) => { window.rejectImage = reject; });
    };
  });
  await tap('[data-background="sample"]');
  await p.waitForFunction(() => !!window.rejectImage);
  assert.match(await p.getAttribute('#backgroundImage','src'), /^background\.jpg/);
  await p.evaluate(() => rejectImage());
  await p.waitForFunction(() => JSON.parse(sessionStorage.readerTestSettings).background.source === 'photo');
  assert.match(await p.getAttribute('#backgroundImage','src'), /^background\.jpg/);
  await tap('#backgroundRemove');
  assert.equal((await settings()).source,'none');
  assert.equal(await p.isVisible('#readerBackground'),false);
  await tap('[data-background="sample"]');
  assert.equal((await settings()).source,'sample');
  await tap('#backgroundCrop');
  await p.waitForSelector('#cropApply:enabled');
  await tap('#cropApply');
  await tap('[data-background="none"]');
  assert.equal(await p.isVisible('#readerBackground'),false);
});

test('背景图片延迟、失败和快速切换均保留最后有效选择，加载期间仍能翻页', async t => {
  const p = await curlReader(t);
  await p.evaluate(() => {
    window.decodes = [];
    HTMLImageElement.prototype.decode = function() {
      return new Promise((resolve,reject) => decodes.push({resolve,reject}));
    };
    BoxReader.saveSettings = raw => { window.savedBackground = JSON.parse(raw).background; };
  });
  const select = name => p.evaluate(name => document.querySelector('[data-background="'+name+'"]').click(), name);
  await select('sample');
  await p.waitForFunction(() => decodes.length === 1);
  await p.evaluate(() => onBoxReaderVolumeKey('next'));
  assert.match(await p.textContent('#statusProg'), /· 2\//);
  assert.equal(await p.evaluate(() => turns.length), 0);
  await select('none');
  await select('sample');
  await p.waitForFunction(() => decodes.length === 2);
  await p.evaluate(() => { decodes[1].resolve(); decodes[0].reject(); });
  await p.waitForSelector('#readerBackground img');
  assert.equal(await p.evaluate(() => savedBackground.source),'sample');
  await p.evaluate(() => {
    for (let i=0; i<60; i++) document.querySelector('[data-background="'+(i%2?'sample':'none')+'"]').click();
  });
  await p.waitForFunction(() => decodes.length > 2);
  await p.evaluate(() => decodes.at(-1).reject());
  await p.waitForFunction(() => savedBackground.source === 'none');
  assert.equal(await p.isVisible('#readerBackground'),false);
  await p.evaluate(() => onBoxReaderVolumeKey('next'));
  await p.waitForFunction(() => ready.length === 1);
  await p.evaluate(() => __rbOnCurlFinish(turns[0].seq,true));
  assert.match(await p.textContent('#statusProg'), /· 3\//);
});

test('自定义背景仿真只采集底图，取消和迟到回调恢复正文，反翻复用，模糊变化失效', async t => {
  const p = await curlReader(t);
  await p.evaluate(() => {
    window.paperKeys = [];
    window.captures = [];
    let cached = '';
    Object.assign(BoxReader, {
      beginNativeCurl(seq,dir,sx,sy,cx,cy,drag,theme,top,bottom,from,to,key) {
        paperKeys.push(key);
        queueMicrotask(() => __rbOnCurlCurCaptured(seq, !!key && key !== cached));
      },
      onNativeCurlPaperReady(seq) {
        const visibility = id => getComputedStyle(document.getElementById(id)).visibility;
        captures.push(['runningHead','statusStrip','content','readerBackground'].map(visibility));
        if (seq === 1) return;
        cached = paperKeys.at(-1);
        __rbOnCurlCurCaptured(seq,false);
      }
    });
    document.querySelector('[data-background="sample"]').click();
  });
  await p.waitForSelector('#readerBackground img');
  const start = await p.textContent('#statusProg');
  await p.evaluate(() => onBoxReaderVolumeKey('next'));
  await p.waitForFunction(() => captures.length === 1);
  assert.deepEqual(await p.evaluate(() => captures[0]), ['hidden','hidden','hidden','visible']);
  await p.evaluate(() => { onBoxReaderFlush(); __rbOnCurlCurCaptured(1,false); });
  assert.equal(await p.isVisible('#content'),true);
  assert.equal(await p.textContent('#statusProg'),start);
  for (const [n,dir] of [[2,'next'],[3,'prev'],[4,'next']]) {
    if (n === 4) await p.evaluate(() => {
      const slider = document.getElementById('backgroundBlur');
      slider.value = 8;
      slider.dispatchEvent(new Event('input'));
      slider.dispatchEvent(new Event('change'));
    });
    await p.evaluate(dir => onBoxReaderVolumeKey(dir), dir);
    await p.waitForFunction(n => ready.includes(n),n);
    assert.equal(await p.isVisible('#content'),true);
    await p.evaluate(n => __rbOnCurlFinish(n,n !== 4),n);
  }
  const keys = await p.evaluate(() => paperKeys);
  assert.ok(keys[1] && keys[1] === keys[2] && keys[2] !== keys[3]);
  assert.equal(await p.evaluate(() => captures.length),3);
  assert.equal(await p.textContent('#statusProg'),start);
});

test('改背景翻三页，外观展开途中点原来的背景图入口仍能打开', async t => {
  const p = await curlReader(t);
  const tap = id => p.locator('#' + id).tap();
  const open = async () => {
    await p.touchscreen.tap(190,380);
    await tap('dockAppearanceBtn');
  };
  await open();
  const row = p.locator('#openBackground');
  await p.waitForFunction(() => !document.querySelector('.rb-hud-body').getAnimations().length);
  const box = await row.boundingBox();
  await row.tap();
  await p.locator('[data-background="sample"]').tap();
  await p.waitForSelector('#readerBackground img');
  await tap('backgroundDone');
  await p.touchscreen.tap(190,300);
  await p.waitForSelector('#bottomHud[aria-hidden="true"]', {state:'attached'});
  for (let n=1; n<=3; n++) {
    await p.touchscreen.tap(345,380);
    await p.waitForFunction(n => ready.includes(n),n);
    await p.evaluate(n => __rbOnCurlFinish(n,true),n);
  }
  const status = await p.textContent('#statusProg');
  await open();
  // Pin the 215 ms reveal before its first half, so no locator can wait for
  // the moving button or scroll it into view on behalf of the reader.
  await p.evaluate(() => {
    for (const a of document.querySelector('.rb-hud-body').getAnimations({subtree:true})) {
      a.pause();
      a.currentTime = 80;
    }
  });
  await p.touchscreen.tap(box.x + box.width - 22,box.y + box.height/2);
  assert.equal(await p.getAttribute('#openBackground','aria-expanded'),'true');
  await p.waitForSelector('#panelBackground.is-active');
  await tap('backgroundBack');
  await row.tap();
  await tap('backgroundDone');
  assert.equal(await p.textContent('#statusProg'),status);
});

test('背景图返回时淡出回调迟到，再次进入不残留透明面板', async t => {
  const p = await reader(t,'curl');
  await p.touchscreen.tap(190,380);
  await p.locator('#dockAppearanceBtn').tap();
  await p.locator('#openBackground').tap();
  const settle = () => p.waitForFunction(() => !document.querySelector('.rb-hud-body').getAnimations().length);
  await settle();
  // Simulate an outgoing compositor effect finishing after the height animation.
  await p.evaluate(() => {
    document.querySelector('#backgroundDone').click();
    window.outgoing = document.querySelector('#panelBackground').getAnimations()[0];
    outgoing.pause();
  });
  await settle();
  await p.evaluate(() => {
    if (outgoing.playState !== 'idle') outgoing.finish();
  });
  await p.touchscreen.tap(190,300);
  await p.waitForTimeout(240);
  await p.touchscreen.tap(190,380);
  await p.locator('#dockAppearanceBtn').tap();
  await p.locator('#openBackground').tap();
  await settle();
  assert.equal(await p.locator('#panelBackground').evaluate(el => getComputedStyle(el).opacity),'1');
  assert.equal(await p.locator('.rb-hud-body .is-leaving').count(),0);
  await p.locator('[data-background="sample"]').tap();
  await p.waitForSelector('#readerBackground img');
});

test('从外观整行触摸打开背景图，不依赖 WebView 补发点击，滑动和取消不误开', async t => {
  const p = await curlReader(t);
  const f = await touches(t,p);
  await p.touchscreen.tap(190,380);
  await p.locator('#dockAppearanceBtn').tap();
  const row = p.locator('#openBackground');
  const settle = () => p.waitForFunction(() => !document.querySelector('.rb-hud-body').getAnimations().length);
  await settle();
  const {x,y,width,height} = await row.boundingBox();
  const center = y + height/2;
  await f.start([x+45,center]); await f.cancel();
  await f.start([x+45,center]); await f.move([x+45,center+36]); await f.move([x+45,center]); await f.end();
  assert.equal(await row.getAttribute('aria-expanded'),'false');
  await p.evaluate(() => {
    // Reproduce an Android touch sequence without a compatibility mouse click.
    document.querySelector('#openBackground').addEventListener('touchstart', e => e.preventDefault(), {passive:false});
  });
  for (const dx of [15,width/2,width-18]) {
    await f.start([x+dx,center]);
    await f.move([x+dx,center+8]);
    await f.end();
    assert.equal(await row.getAttribute('aria-expanded'),'true');
    await p.locator('#backgroundDone').tap();
    await settle();
  }
});

test('Kindle 离线时红云保留 WebDAV 失败原因，静默同步不打断阅读，重试成功后清除', async t => {
  const p = await reader(t, 'paged', 320, 568, null, true);
  const message = 'WebDAV 标注 · 写入 429，请求过于频繁，请稍后重试';
  await p.evaluate(message => onBoxReaderSyncResult({
    dual:true, online:false, ok:false, silent:true, davComplete:false, message
  }), message);
  assert.equal(await p.getAttribute('#sysDavSync', 'aria-label'), message);
  assert.equal(await p.getAttribute('#sysKindleSync', 'aria-label'), 'Kindle 离线');
  assert.equal(await p.textContent('#quickSyncLabel'), '重试同步');
  assert.equal(await p.textContent('#davSyncReason'), message);
  assert.notEqual(await p.textContent('#toast'), message);
  await p.evaluate(() => onBoxReaderSyncResult({
    dual:true, online:false, ok:true, silent:true, davComplete:true, message:'已同步到 WebDAV'
  }));
  assert.equal(await p.textContent('#davSyncReason'), '');
  assert.equal(await p.getAttribute('#sysDavSync', 'aria-label'), '已同步到 WebDAV');
});
