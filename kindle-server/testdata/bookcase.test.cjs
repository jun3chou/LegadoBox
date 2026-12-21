const {chromium} = require('playwright');
const {test, before, after} = require('node:test');
const assert = require('node:assert/strict');
const path = require('node:path');
const origin = process.env.BOX_TEST_URL;
assert.match(origin, /^http:\/\/127\.0\.0\.1:\d+$/);
let browser;
before(async () => { browser = await chromium.launch(); });
after(async () => { await browser?.close(); });

const titles = ['长安的荔枝', '明朝那些事儿（第一部）', '明朝那些事儿（第二部）', '时间简史', '百年孤独', '活着',
  '被讨厌的勇气', '人类简史：从动物到上帝', '人生海海', '献给阿尔吉侬的花束', '追风筝的人', 'The Lord of the Rings',
  '深入理解计算机系统（原书第3版）', '我在北京送快递', '克拉拉与太阳', '银河帝国：基地', '天才在左，疯子在右',
  '局外人', '设计中的设计', '娱乐至死', '八十天环游地球', '一九八四', '置身事内：中国政府与经济发展', '月亮与六便士', '三体', '夜晚的潜水艇'];
const authors = ['马伯庸','当年明月','当年明月','史蒂芬·霍金','加西亚·马尔克斯','余华','岸见一郎','尤瓦尔·赫拉利','麦家','丹尼尔·凯斯','卡勒德·胡赛尼','J. R. R. Tolkien'];
const sleep = ms => new Promise(r => setTimeout(r, ms));
async function shot(p,name) {
  if (process.env.BOOKCASE_SHOTS) await p.screenshot({path:path.join(process.env.BOOKCASE_SHOTS,name+'.png')});
}
async function box(t, {tab='shelf',mode='bookcase',covers=false,slow=0,broken=false,reduced=false,companion=false,deviceScaleFactor=1}={}) {
  const ctx = await browser.newContext({viewport:{width:390,height:844},isMobile:true,hasTouch:true,deviceScaleFactor,
    ...(companion ? {userAgent:'Mozilla/5.0 (Android) LegadoBoxCompanion'} : {}),
    reducedMotion:reduced?'reduce':'no-preference',serviceWorkers:'block'});
  const p = await ctx.newPage();
  p.setDefaultTimeout(4500);
  const errors=[];
  const pending=new Set();
  p.on('pageerror',e=>errors.push(e.message));
  t.after(async()=>{
    // Keep the interceptor installed until delayed replies have completed.
    // Removing it while several are pending can continue one before fulfill.
    await Promise.all(pending);
    await p.unrouteAll({behavior:'wait'});
    await ctx.close();
    assert.deepEqual(errors,[]);
  });
  const state={requests:[],delay:slow, items:Array.from({length:120},(_,i)=>({
    id:'b'+i,name:titles[i]||'月光下的漫步 第'+i+'卷',author:authors[i]||'李小明',
    wordCount:75000+(i*47210)%540000,chapterIndex:3,chapterTitle:'夏日',chapterTotal:12+i,
    finished:i%5===4,progressPct:i%5===4?100:29,isLocal:i%3!==0,
    pinned:i===0,groupIds:i%2?['g1']:[],lastOpened:10000-i,
    hasCover:covers,coverFile:covers?'c'+i+'.png':''
  }))};
  async function reply(r) {
    const u=new URL(r.request().url()),url=u.pathname;
    if (u.origin!==origin || r.request().method()!=='GET') return r.abort();
    if (broken && url==='/assets/bookcase.js') return r.abort();
    if (url==='/api/shelf') {
      await sleep(state.delay);
      return r.fulfill({json:{ok:true,items:state.items,supports040:true,groups:[{id:'g1',name:'甲组',count:60}]}});
    }
    if (url==='/api/status') {
      const res=await r.fetch();
      return r.fulfill({json:{...await res.json(),shelfCount:120,recentBook:{...state.items[119],hasCover:false}}});
    }
    if (url==='/api/shelf/cover') {
      state.requests.push(u.searchParams.get('file'));
      await sleep(25);
      return r.fulfill({contentType:'image/png',body:Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAIAAACQd1PeAAAADElEQVR42mNgYPgPAAEDAQAIicLsAAAAAElFTkSuQmCC','base64')});
    }
    if (['/api/legado/remote-check','/api/self-update/check','/api/search/sources','/api/sources'].includes(url))
      return r.fulfill({json:{ok:true,hasUpdate:false,items:[]}});
    return r.continue();
  }
  await p.route('**/*',async r=>{
    const response=reply(r);
    pending.add(response);
    try { await response; } finally { pending.delete(response); }
  });
  await p.goto(origin+'/#'+tab);
  await p.waitForFunction(()=>S.authenticated && S.status?.shelfCount===120);
  if (tab==='shelf') await p.waitForFunction(()=>S.shelf.length===120);
  if (tab==='shelf' && mode==='bookcase' && !broken) {
    await p.locator('#bookcaseOpenBtn').tap();
    await p.waitForFunction(()=>useBookcaseView() && !document.documentElement.classList.contains('bc-switching'));
    // Only the current cabinet needs fully typeset spines.
    await p.locator('.bc-row[data-row="0"] .bc-spine-wrap').first().waitFor();
  }
  return {p,state};
}

const spine = id=>'.bc-spine-wrap[data-book-id="'+id+'"]';
const ENTER_MS=820, EXIT_MS=720;
const waitForFront = p=>p.waitForFunction(()=>{
  const book=document.querySelector('.bc-book3d');
  return book && new DOMMatrixReadOnly(getComputedStyle(book).transform).isIdentity;
});
const closed = async p=>{
  await p.locator('#bcInspectOverlay').waitFor({state:'detached'});
  assert.equal(await p.locator('.is-pulled,html.is-modal-open').count(),0);
};

async function expectToolsHidden(p) {
  for (const selector of ['#bookcaseTop','#bookcaseToolbar']) {
    const bar=p.locator(selector);
    assert.equal(await bar.evaluate(el=>el.classList.contains('is-shown')),false,selector);
    await bar.waitFor({state:'hidden'});
  }
}

async function revealTools(p) {
  await expectToolsHidden(p);
  await p.touchscreen.tap(195,26);
  await p.locator('#bookcaseTop.is-shown').waitFor();
  await p.locator('#bookcaseToolbar.is-shown').waitFor();
}

test('分卷、英文书脊、扉页和阅读笺',async t=>{
  const {p}=await box(t);
  await p.locator(spine('b1')).waitFor();
  await shot(p,'shelf');
  for (const [id,vol] of [['b1','第一部'],['b2','第二部']])
    assert.ok((await p.locator(spine(id)+' .bc-spine-title-box').textContent()).includes(vol));
  const english=p.locator(spine('b11')+' .is-latin');
  assert.equal(await english.textContent(),titles[11]);
  assert.ok(await english.evaluate(e=>{
    const range=new Range();
    range.selectNodeContents(e);
    return range.getBoundingClientRect().height<=e.getBoundingClientRect().height;
  }));
  assert.equal((await p.locator(spine('b1')+' .bc-spine-title-box').textContent()).replace(/\s/g,''),'明朝那些事儿第一部');
  const digits=p.locator('.bc-spine:not(.is-flat) .bc-volume-number').first();
  assert.match(await digits.textContent(),/^\d{2}$/);
  assert.equal(await digits.evaluate(el=>getComputedStyle(el).textCombineUpright),'all');
  await p.locator(spine('b1')).tap();
  await waitForFront(p);
  await shot(p,'inspect');
  assert.deepEqual(await p.locator('.bc-caption > *').allTextContents(),[titles[1],authors[1],'在读','翻开扉页']);
  const pose=()=>p.locator('.bc-book3d').evaluate(e=>e.style.transform);
  const front=await pose();
  await p.waitForTimeout(350);
  assert.equal(await pose(),front);
  await p.keyboard.press('Tab');
  assert.equal(await p.evaluate(()=>document.activeElement.className),'bc-details');
  await p.locator('.bc-details').tap();
  const folio=p.locator('.bc-folio.is-open');
  await folio.waitFor();
  assert.equal(await folio.locator('h3').textContent(),titles[1]);
  assert.equal(await p.locator('#shelfMezz').count(),0);
  await shot(p,'details');
  const slip=folio.locator('.bc-slip');
  const r=await slip.boundingBox();
  await p.mouse.move(r.x+45,r.y+22);
  await p.mouse.down();
  await p.mouse.move(r.x+46,r.y-100,{steps:4});
  await p.mouse.up();
  assert.equal(await slip.getAttribute('aria-expanded'),'true');
  await p.waitForTimeout(450);
  assert.equal(await slip.textContent(),'阅读笺29%3 / 13 章');
  await shot(p,'reading-slip');
  await slip.tap();
  assert.equal(await slip.getAttribute('aria-expanded'),'false');
  await p.keyboard.press('Escape');
  await p.locator('.bc-folio').waitFor({state:'detached'});
  assert.ok(await p.locator('.bc-book3d').isVisible());
  await p.keyboard.press('Escape');
  await closed(p);
});

test('原封面先回正，再绕书脊打开，中途合上停在正面',async t=>{
  const {p}=await box(t,{companion:true});
  await freezeBookcase(p);
  await p.locator(spine('b1')).evaluate(el=>el.click());
  await p.clock.runFor(ENTER_MS+3300);
  const front=await p.locator('.bc-3d-front').elementHandle();
  const open=()=>p.locator('.bc-details').evaluate(el=>el.click());
  const state=()=>front.evaluate(el=>{
    const board=el.closest('.bc-cover-hinge'),book=el.closest('.bc-book3d');
    const matrix=e=>new DOMMatrixReadOnly(getComputedStyle(e).transform);
    return {visible:el.isConnected && getComputedStyle(el).visibility==='visible',
      hinge:parseFloat(getComputedStyle(board).transformOrigin),angle:matrix(board).m11,
      rotation:matrix(book).m13,leaf:!!book.querySelector('.bc-folio'),open:!!book.querySelector('.bc-folio.is-open')};
  });
  assert.ok(Math.abs((await state()).rotation)>.5);
  await open();
  await p.clock.runFor(130);
  const turning=await state();
  assert.ok(turning.visible && turning.leaf && turning.angle===1 && Math.abs(turning.rotation)>.01);
  await p.clock.runFor(480);
  const mid=await state();
  assert.ok(mid.visible && mid.hinge===0 && mid.angle>-.8 && mid.angle<.8 && Math.abs(mid.rotation)<.001);
  await shot(p,'turning-cover');
  await p.keyboard.press('Escape');
  await p.clock.runFor(180);
  assert.ok((await state()).angle>mid.angle);
  await p.clock.runFor(550);
  const back=await state();
  assert.ok(back.visible && !back.leaf && back.angle===1 && Math.abs(back.rotation)<.001);
  await open();
  await p.clock.runFor(1500);
  const flat=await state();
  assert.ok(flat.open && flat.visible && flat.angle<-.999);
  assert.equal(await p.locator('.bc-3d-front').count(),1);
  await p.keyboard.press('Escape');
  await p.clock.runFor(410);
  assert.ok(Math.abs((await state()).angle)<.2);
  await p.clock.runFor(1100);
  assert.ok(!(await state()).leaf && (await state()).visible);
  await p.keyboard.press('Escape');
  await p.clock.runFor(EXIT_MS+50);
  await closed(p);
});

test('扉页点空白回到正面停住，点关闭一次连续合书回架，不闪出标题',async t=>{
  const {p}=await box(t,{companion:true});
  await freezeBookcase(p);
  const click=sel=>p.locator(sel).evaluate(el=>el.click());
  const pose=()=>p.locator('.bc-book3d').evaluate(el=>new DOMMatrixReadOnly(getComputedStyle(el).transform).isIdentity);
  await click(spine('b2'));
  await p.clock.runFor(ENTER_MS+3800);
  assert.ok(!await pose());
  await click('.bc-details');
  await p.clock.runFor(1550);
  await p.touchscreen.tap(12,102);
  await p.clock.runFor(880);
  assert.ok(await pose());
  await p.clock.runFor(2100);
  assert.ok(await pose());
  await click('.bc-details');
  await p.clock.runFor(870);
  await click('.bc-close');
  for(const ms of [200,260,160,250]) {
    await p.clock.runFor(ms);
    assert.equal(await p.locator('.bc-caption').evaluate(el=>Number(el.style.opacity)),0);
  }
  assert.equal(await p.locator('.bc-folio').count(),0);
  assert.ok(!await pose());
  await p.clock.runFor(EXIT_MS);
  await closed(p);
  assert.ok(await p.locator(spine('b2')+' .bc-spine').isVisible());
});

test('减少动效时扉页关闭键直接回架，横摞底册回顶，阅读笺每行居中',async t=>{
  const {p}=await box(t,{companion:true,reduced:true});
  const pile=p.locator('.bc-row[data-row="1"] .bc-spine-wrap.is-flat');
  const id=await pile.last().getAttribute('data-book-id');
  await pile.last().tap();
  await p.locator('.bc-details').tap();
  await p.locator('.bc-slip').tap();
  const rows=await p.locator('.bc-slip').evaluate(el=>{
    const style=getComputedStyle(el),h=parseFloat(style.getPropertyValue('--ruling'));
    const origin=parseFloat(style.backgroundPositionY.split(',')[0]);
    return [...el.querySelectorAll('strong,.bc-read-line')].map(row=>
      [row.offsetTop-origin,row.offsetHeight,h]);
  });
  assert.equal(rows.length,2);
  rows.forEach(([start,height,h],i)=>assert.deepEqual([start,height],[i*h,h]));
  await p.locator('.bc-close').tap();
  await closed(p);
  assert.equal(await pile.first().getAttribute('data-book-id'),id);
});

test('封面决定纸张、阅读笺和纸袋的色调，线装保留暖黄，左右页共用装帧配色',async t=>{
  const {p}=await box(t,{companion:true,reduced:true});
  const covers=['#18438a','#196741','#a5512d','#ededed','#18438a'];
  for(const [i,color] of covers.entries()) {
    await p.route('**/api/shelf/cover?file=paper'+i+'.svg',route=>route.fulfill({contentType:'image/svg+xml',
      body:'<svg xmlns="http://www.w3.org/2000/svg" width="100" height="138"><rect width="100" height="138" fill="'+color+'"/></svg>'}));
  }
  await p.evaluate(n=>{
    for(let i=0;i<n;i++) Object.assign(S.shelf[i],{
      name:i===4?'线装':'精装',hasCover:true,coverFile:'paper'+i+'.svg'});
    renderShelf();
  },covers.length);
  await p.waitForFunction(n=>Object.keys(JSON.parse(localStorage.getItem('kd_bookcase_colors_v2')||'{}')).length===n,covers.length);
  const sets=[];
  for(let i=0;i<covers.length;i++) {
    await p.locator(spine('b'+i)).tap();
    await p.locator('.bc-details').tap();
    await p.locator('.bc-slip').tap();
    sets.push(await p.evaluate(()=>['.bc-folio','.bc-guard i','.bc-slip','.bc-pocket'].map(sel=>
      getComputedStyle(document.querySelector(sel)).backgroundColor.match(/\d+/g).map(Number))));
    await p.locator('.bc-close').tap();
    await closed(p);
  }
  for(let i=0;i<4;i++){
    const [blue,green,warm,white,antique]=sets.map(set=>set[i]);
    assert.ok(blue[2]>blue[0] && green[1]>green[0] && green[1]>green[2]);
    assert.ok(warm[0]>warm[2] && antique[0]>antique[2]);
    assert.equal(Math.max(...white)-Math.min(...white),0);
  }
  assert.ok(sets[4][0][0]-sets[4][0][2]>30);
});

test('扉页停稳后才自动抽笺，手动收回不再自动打开，转屏保留状态',async t=>{
  const {p}=await box(t,{companion:true});
  await freezeBookcase(p);
  const click=selector=>p.locator(selector).evaluate(el=>el.click());
  await click(spine('b1'));
  await p.clock.runFor(ENTER_MS+3500);
  await click('.bc-details');
  const slip=p.locator('.bc-slip');
  const expanded=()=>slip.getAttribute('aria-expanded');
  await p.clock.runFor(800);
  assert.equal(await expanded(),'false');
  const opened=p.locator('.bc-folio.is-open');
  for(let i=0;i<12 && !await opened.count();i++) await p.clock.runFor(64);
  assert.equal(await opened.count(),1);
  await p.clock.runFor(330);
  assert.equal(await expanded(),'false');
  await p.clock.runFor(120);
  assert.equal(await expanded(),'true');
  assert.equal(await p.locator('.bc-seal').textContent(),'私人藏书');
  assert.equal(await slip.textContent(),'阅读笺29%3 / 13 章');
  await click('.bc-slip');
  await p.clock.runFor(1000);
  assert.equal(await expanded(),'false');
  await click('.bc-slip');
  await p.clock.resume();
  for (const [width,height] of [[844,390],[320,640],[1024,768]]) {
    await p.setViewportSize({width,height});
    await p.waitForTimeout(100);
    const r=await p.locator('.bc-folio').boundingBox();
    assert.ok(r.x>=0 && r.y>=0 && r.x+r.width<=width && r.y+r.height<=height,JSON.stringify(r));
    assert.equal(await slip.getAttribute('aria-expanded'),'true');
  }
  await p.keyboard.press('Escape');
  await p.locator('.bc-folio').waitFor({state:'detached'});
  await p.keyboard.press('Escape');
  await closed(p);
});

test('手动开合取消自动抽笺，未读和读完都不留章节名空行',async t=>{
  const {p}=await box(t,{companion:true,reduced:true});
  await p.evaluate(()=>{
    Object.assign(S.shelf[0],{progressPct:0,chapterIndex:0,chapterTitle:''});
    Object.assign(S.shelf[1],{finished:true,chapterTitle:'山路蜿蜒'.repeat(16)});
    renderShelf();
  });
  for (const [id,progress] of [['b0','0%'],['b1','100%3 / 13 章']]) {
    await p.locator(spine(id)).tap();
    await p.locator('.bc-details').tap();
    const slip=p.locator('.bc-slip');
    await slip.tap();
    assert.equal(await slip.textContent(),'阅读笺'+progress);
    assert.equal(await slip.evaluate(el=>el.offsetHeight),80);
    const end=await slip.locator('.bc-read-line').boundingBox();
    const pocket=await p.locator('.bc-pocket').boundingBox();
    assert.ok(end.y+end.height<=pocket.y && pocket.y-end.y-end.height<12);
    await slip.tap();
    await p.waitForTimeout(500);
    assert.equal(await slip.getAttribute('aria-expanded'),'false');
    await p.locator('.bc-close').tap();
    await closed(p);
  }
});

test('窄脊、分卷和横放书的字形完整，去掉裁切不改变实际像素',async t=>{
  const {p}=await box(t,{reduced:true,deviceScaleFactor:2});
  await p.evaluate(()=>{
    const names=['锦绣江南 第十二册','银河帝国：基地','国富论 第28卷','苏东坡传','雪国','围城',
      '理想国','失落的文明：消失的城市与古代世界','平凡的世界 第二部','山海经','晚明','瓦尔登湖',
      '昨日的世界','钢铁是怎样炼成的','时间简史','三体','人类简史：从动物到上帝'];
    S.shelf.forEach((b,i)=>Object.assign(b,{name:i===3?'苏东坡传 第二册':names[i%names.length],author:'林语堂',
      wordCount:i===3?810000:[34000,48000,37000,210000,380000,82000,350000,85000,39000][i%9]}));
    renderShelf();
  });
  await p.locator(spine('b0')).waitFor();
  assert.ok(await p.locator('.bc-spine.is-flat').count());
  assert.ok(await p.locator('.bc-spine-title.is-volume').count());
  assert.equal(await p.locator(spine('b0')+' .bc-spine-title').count(),1);
  assert.deepEqual(await p.locator('.bc-spine-title,.bc-spine-author').evaluateAll(els=>els.filter(el=>{
    const r=el.getBoundingClientRect(),s=el.closest('.bc-spine').getBoundingClientRect();
    return r.left<s.left+2 || r.right>s.right-2 || el.scrollHeight>el.clientHeight+1;
  }).map(el=>el.textContent)),[]);
  // Isolate the ink. Changing the binding's overflow also changes how the
  // browser composites the grain and the highlights along the edges.
  await p.addStyleTag({content:`
    /* Compare local glyphs before rotation, which changes subpixel antialiasing. */
    .bc-spine-wrap.is-tilted {transform:none!important}
    .bc-spine,.bc-spine-unit {background:white!important;box-shadow:none!important}
    .bc-spine {isolation:isolate}
    .bc-spine-grain,.bc-spine::before,.bc-spine::after,.bc-spine-unit::after,
    .bc-spine-cap,.bc-spine-band,.bc-spine-divider,.bc-colophon-dot {visibility:hidden}
    .bc-spine-title,.bc-spine-author {color:black!important;-webkit-text-fill-color:black!important}`});
  await p.evaluate(()=>document.fonts.ready);
  const capture=()=>p.screenshot({animations:'disabled',clip:{x:0,y:0,width:390,height:660}});
  const original=await capture();
  await p.addStyleTag({content:'.bc-spine,.bc-spine-title-box,.bc-spine-title,.bc-spine-author{overflow:visible!important}'});
  assert.ok(original.equals(await capture()),'glyphs extend beyond clipping bounds');
});

test('明暗主题下书名直接印在书脊上，立体预览也没有白色书名签',async t=>{
  const {p}=await box(t,{reduced:true});
  const plain=p.locator('.bc-spine-wrap .style-plain').first();
  await plain.waitFor();
  assert.ok(await p.locator('.style-paper-cap').count());
  async function checkTitles(selector) {
    const titles=p.locator(selector+' .bc-spine-title-box');
    assert.ok(await titles.count());
    assert.deepEqual(await titles.evaluateAll(nodes=>nodes.filter(el=>{
      const style=getComputedStyle(el);
      return style.backgroundColor!=='rgba(0, 0, 0, 0)' || style.backgroundImage!=='none' ||
        style.boxShadow!=='none' ||
        getComputedStyle(el.querySelector('.bc-spine-title')).color!==getComputedStyle(el.closest('.bc-spine')).color;
    }).map(el=>el.textContent.trim())),[]);
  }
  for(const theme of ['light','dark']) {
    await p.evaluate(v=>document.documentElement.dataset.theme=v,theme);
    await checkTitles('.bc-spine-wrap');
    await plain.tap();
    await checkTitles('.bc-3d-spine .style-plain');
    await p.keyboard.press('Escape');
    await closed(p);
  }
});

test('书脊外观与进度无关，预览只显示书名、作者、阅读状态和扉页书签',async t=>{
  const {p}=await box(t,{reduced:true});
  const book=p.locator(spine('b1'));
  await book.waitFor();
  const binding=await book.locator('.bc-spine').innerHTML();
  for(const [progress,label] of [
    [{cloudOnly:true},'未读'],
    [{progressPct:16,chapterIndex:27,chapterTotal:116},'在读'],
    [{pageMode:true,chapterIndex:1,chapterTotal:350},'在读'],
    [{context:'上次阅读位置'},'在读'],
    [{finished:true,progressPct:100},'读完']
  ]) {
    await p.evaluate(fields=>{
      Object.assign(S.shelf.find(b=>b.id==='b1'),{
        progressPct:0,finished:false,chapterIndex:0,pageMode:false,cloudOnly:false,context:''
      },fields);
      renderShelf();
    },progress);
    assert.equal(await book.locator('.bc-spine').innerHTML(),binding);
    await book.tap();
    assert.equal(await p.locator('.bc-3d-spine .bc-spine').innerHTML(),binding);
    assert.deepEqual(await p.locator('.bc-caption > *').allTextContents(),[titles[1],authors[1],label,'翻开扉页']);
    await p.keyboard.press('Escape');
    await closed(p);
  }
});

test('缓存打开预览，后台数据刷新后无空槽',async t=>{
  const {p,state}=await box(t);
  await p.waitForFunction(()=>readUiSnapshot()?.shelf?.items?.length===60);
  state.delay=1200;
  Object.assign(state.items[1],{author:'',finished:true,progressPct:100});
  await p.reload();
  await p.locator('#bookcaseOpenBtn').tap();
  await p.locator(spine('b1')).tap();
  assert.equal(await p.evaluate(()=>S.shelf.length),60);
  assert.equal(await p.locator('.bc-progress').textContent(),'在读');
  await p.waitForFunction(()=>S.shelf.length===120);
  assert.deepEqual(await p.locator('.bc-caption > :visible').allTextContents(),[titles[1],'读完','翻开扉页']);
  await p.locator('.bc-close').tap();
  await closed(p);
  assert.equal(await p.locator(spine('b1')+' .bc-spine-unit').evaluate(el=>getComputedStyle(el).opacity),'1');
  assert.equal(await p.evaluate(()=>document.activeElement.dataset.bookId),'b1');
});

test('最近阅读慢网跨页定位、分组外定位和取消',async t=>{
  const {p}=await box(t,{tab:'status',slow:450,reduced:true});
  await p.locator('#recentBookCard').tap();
  await p.locator('#shelfMezz').waitFor();
  assert.match(await p.locator('.mezz-title').textContent(),/119卷/);
  assert.equal(await p.evaluate(()=>S.shelfPage),10);
  await p.keyboard.press('Escape');
  await p.locator('#bookcaseOpenBtn').tap();
  await p.locator(spine('b0')).waitFor();
  await p.evaluate(()=>openBookInShelfById('b119'));
  assert.match(await p.locator('.bc-cap-title').textContent(),/119卷/);
  await p.keyboard.press('Escape');
  await closed(p);
  const box119=await p.locator(spine('b119')).boundingBox();
  assert.ok(box119.y>=0 && box119.y+box119.height<844);
  await p.evaluate(()=>{setShelfGroupFilter('g1');openBookInShelfById('b0');});
  assert.equal(await p.locator('.bc-cap-title').textContent(),titles[0]);
  await p.keyboard.press('Escape');
  await closed(p);
  await revealTools(p);
  await p.locator('#bookcaseExitBtn').tap();
  await p.locator('#navBar button').first().tap();
  await p.locator('#recentBookCard').tap();
  await p.locator('#view1.is-active').waitFor();
  await p.locator('#navBar button').first().tap();
  await p.waitForTimeout(650);
  await closed(p);
});

test('转屏重新排版，窄屏传书可见',async t=>{
  const {p}=await box(t,{companion:true});
  await p.locator(spine('b0')).tap();
  await p.setViewportSize({width:844,height:390});
  await waitForFront(p);
  for (const sel of ['.bc-caption','.bc-3d-stage','.bc-details']) {
    const b=await p.locator(sel).boundingBox();
    assert.ok(b.y>=0 && b.y+b.height<390 && b.x>=0 && b.x+b.width<844,JSON.stringify(b));
  }
  await shot(p,'land');
  await p.touchscreen.tap(10,14);
  await closed(p);
  await p.waitForFunction(()=>document.querySelector('.bc-row-inner')?.childElementCount>8);
  if (!await p.locator('#bookcaseExitBtn').isVisible()) await p.locator('.bc-ledge').first().tap();
  await p.locator('#bookcaseExitBtn').tap();
  await p.locator('#shelfSearch').fill('月光');
  for (const width of [320,360,390]) {
    await p.setViewportSize({width,height:760});
    await p.waitForTimeout(230);
    const btn=await p.locator('#shelfUploadBtn').boundingBox();
    assert.ok(btn.x+btn.width<=width-14);
    await shot(p,'filtered'+width);
  }
});

test('多选隐藏书柜入口，完成后仍是普通书架',async t=>{
  const {p}=await box(t,{mode:'grid'});
  await p.locator('#shelfHeadMoreBtn').tap();
  await p.locator('#shelfMoreMultiItem').tap();
  await p.locator('.shelf-item').first().tap();
  assert.ok(!await p.locator('#bookcaseOpenBtn').isVisible());
  await p.evaluate(()=>enterShelfBookcase());
  assert.deepEqual(await p.evaluate(()=>S.shelfSelectedIds),['b0']);
  await p.locator('#shelfBatchDoneBtn').tap();
  assert.ok(await p.locator('#bookcaseOpenBtn').isVisible());
  assert.ok(!await p.locator('#shelfBookcase').isVisible());
});

test('书柜资源失败仍显示卡片',async t=>{
  const {p}=await box(t,{broken:true});
  assert.equal(await p.locator('.shelf-item:visible').count(),12);
  assert.ok(!await p.locator('#bookcaseOpenBtn').isVisible());
  await p.locator('#shelfHeadMoreBtn').tap();
  assert.ok(!await p.locator('#bookcaseThemes').isVisible());
});

test('旧布局偏好不再自动进入，书柜占满视口，返回保留分组、搜索、页码和滚动位置',async t=>{
  const {p}=await box(t,{mode:'grid',companion:true,reduced:true});
  await p.evaluate(()=>localStorage.setItem('kd_shelf_view_mode','bookcase'));
  await p.reload();
  await p.waitForFunction(()=>S.shelf.length===120);
  const enter=p.locator('#bookcaseOpenBtn');
  assert.equal(await enter.innerText(),'书柜');
  assert.equal(await p.locator('#shelfViewToggleBtn').count(),0);
  await shot(p,'entry');
  await p.locator('#shelfSearch').fill('月光');
  await p.evaluate(()=>{setShelfGroupFilter('g1');setShelfPage(1);});
  const current=()=>p.evaluate(()=>[S.shelfGroupId,document.getElementById('shelfSearch').value,
    S.shelfPage,document.getElementById('view1').scrollTop]);
  await p.evaluate(()=>document.getElementById('view1').scrollTop=10);
  const original=await current();
  assert.deepEqual(original,['g1','月光',2,10]);
  await enter.tap();
  await p.locator(spine('b27')).waitFor();
  assert.equal(await p.locator(spine('b28')).count(),0);
  assert.equal(await p.locator('.topbar:visible,.nav-wrap:visible,#shelfGrid:visible,.shelf-card-head:visible,.shelf-filter-bar:visible,#shelfPager:visible').count(),0);
  assert.ok(await p.locator('.bc-spine-wrap').count()>12);
  assert.deepEqual(await p.locator('#view1').boundingBox(),{x:0,y:0,width:390,height:844});
  await p.locator(spine('b27')).tap();
  await p.goBack();
  await closed(p);
  await expectToolsHidden(p);
  await p.evaluate(()=>document.getElementById('view1').scrollTop=460);
  await p.goBack();
  await enter.waitFor();
  assert.deepEqual(await current(),original);
  assert.equal(await p.locator('.bc-row').count(),0);
  assert.equal(await p.evaluate(()=>document.activeElement.id),'bookcaseOpenBtn');
  await p.goForward();
  await p.locator(spine('b27')).waitFor();
  await p.reload();
  await enter.waitFor();
  await p.waitForFunction(()=>!history.state?.bookcase);
  assert.ok(!await p.locator('#shelfBookcase').isVisible());
});

test('单本书补空层且不滚动，减少动效时扉页和预览逐层返回',async t=>{
  const {p}=await box(t,{mode:'grid',reduced:true,companion:true});
  await p.locator('#shelfSearch').fill('荔枝');
  await p.locator('#bookcaseOpenBtn').tap();
  await p.locator(spine('b0')).waitFor();
  assert.equal(await p.locator('.bc-spine-wrap').count(),1);
  assert.ok(await p.locator('.bc-row .bc-ledge').count()>=2);
  assert.ok(await p.locator('#view1').evaluate(el=>el.scrollHeight===el.clientHeight));
  await p.locator(spine('b0')).tap();
  await p.locator('.bc-details').tap();
  assert.ok(await p.locator('.bc-folio').isVisible());
  await p.goBack();
  await p.locator('.bc-folio').waitFor({state:'detached'});
  assert.equal(await p.locator('#shelfMezz').count(),0);
  assert.ok(await p.locator('.bc-book3d').isVisible());
  await p.goBack();
  await closed(p);
  await expectToolsHidden(p);
  await p.goBack();
  await p.locator('#bookcaseOpenBtn').waitFor();
  assert.equal(await p.locator('#shelfSearch').inputValue(),'荔枝');
});

test('书柜默认铺满网页，手动全屏、缩小或浏览器退出全屏均保留当前柜位',async t=>{
  const {p}=await box(t);
  const toggle=p.locator('#bookcaseFullscreenBtn');
  const native=()=>p.evaluate(()=>document.fullscreenElement===document.documentElement);
  assert.equal(await native(),false);
  assert.equal(await toggle.innerText(),'全屏');
  await p.locator('#bcNext').tap();
  const count=await p.locator('#bcCount').innerText();
  assert.match(count,/^2 /);
  for (const exit of ['button','browser','Escape']) {
    await toggle.tap();
    await p.locator('#bookcaseFullscreenBtn[aria-label="退出全屏"]').waitFor();
    assert.ok(await native());
    if (exit==='button') await toggle.tap();
    if (exit==='browser') await p.evaluate(()=>document.exitFullscreen());
    if (exit==='Escape') await p.keyboard.press('Escape');
    await p.locator('#bookcaseFullscreenBtn[aria-label="进入全屏"]').waitFor();
    assert.equal(await native(),false);
    assert.equal(await p.locator('#bcCount').innerText(),count);
    assert.ok(await p.evaluate(()=>history.state?.bookcase));
  }
  await toggle.tap();
  await p.locator('#bookcaseFullscreenBtn.is-fullscreen').waitFor();
  await p.locator('#bookcaseExitBtn').tap();
  await p.locator('#bookcaseOpenBtn').waitFor();
  await p.waitForFunction(()=>!history.state?.bookcase);
  assert.equal(await native(),false);
  await p.goForward();
  await toggle.waitFor();
  assert.equal(await native(),false);
});

test('浏览器拒绝全屏时仍可使用网页书柜，Esc 返回书架，加载失败恢复网格',async t=>{
  const {p}=await box(t,{mode:'grid'});
  const enter=p.locator('#bookcaseOpenBtn');
  await p.evaluate(()=>document.documentElement.requestFullscreen=()=>Promise.reject(new Error('denied')));
  await enter.tap();
  await p.locator(spine('b0')).waitFor();
  await p.locator('#bookcaseFullscreenBtn').tap();
  await p.getByText('浏览器未允许全屏').waitFor();
  assert.equal(await p.evaluate(()=>!!document.fullscreenElement),false);
  await p.keyboard.press('Escape');
  await enter.waitFor();
  await p.waitForFunction(()=>!history.state?.bookcase);
  await p.evaluate(()=>window.renderShelfBookcase=()=>{throw new Error('render failed');});
  await enter.tap();
  await p.waitForFunction(()=>!document.documentElement.classList.contains('bc-switching'));
  assert.ok(await p.locator('#shelfGrid').isVisible());
  assert.ok(!await p.locator('#bookcaseExitBtn').isVisible());
  assert.ok(!await p.evaluate(()=>history.state?.bookcase));
});

test('按层加载，离开后停止请求，状态页不取色',async t=>{
  const {p,state}=await box(t,{mode:'grid',covers:true});
  await p.waitForFunction(()=>[...document.querySelectorAll('#shelfGrid img')].every(img=>img.naturalWidth));
  const gridRequests=state.requests.length;
  await p.locator('#bookcaseOpenBtn').tap();
  await p.waitForFunction(()=>document.getAnimations().some(a=>a.animationName==='bc-unfold'));
  assert.equal(state.requests.length,gridRequests,'进入动画期间不启动封面取色');
  await p.waitForFunction(()=>!document.documentElement.classList.contains('bc-switching'));
  await p.waitForTimeout(900);
  const first=state.requests.length-gridRequests;
  const dom=await p.locator('#shelfBookcase *').count();
  console.log({gridRequests,first,dom});
  assert.ok(new Set(state.requests).size<40);
  assert.ok(first>0 && first<40 && dom<650);
  await p.locator('#bcOverview').tap();
  await p.waitForTimeout(450);
  assert.equal(state.requests.length-gridRequests,first);
  await p.locator('.bc-bay[role=button]').last().tap();
  await p.waitForTimeout(430);
  await p.locator(spine('b119')).waitFor();
  await revealTools(p);
  await p.locator('#bookcaseExitBtn').tap();
  await p.locator('#navBar button').first().tap();
  await p.locator('#view0.is-active').waitFor();
  const count=state.requests.length;
  await p.waitForTimeout(500);
  assert.equal(state.requests.length,count);
  await p.evaluate(()=>localStorage.removeItem('kd_bookcase_colors_v2'));
  await p.reload();
  await p.waitForTimeout(450);
  assert.equal(state.requests.length,count);
});

test('页数优先，装帧计入厚度，薄书保留可点书脊，抽出按开本比例显示',async t=>{
  const {p}=await box(t,{reduced:true,companion:true});
  await p.evaluate(()=>{
    [100,200,400,600,400,0,0].forEach((pages,i)=>Object.assign(S.shelf[i],{
      name:(i===4?'精装':'平装')+'第'+i+'册',pageMode:!!pages,chapterTotal:pages,
      wordCount:i===6?3000000:200000,fileSize:40000000
    }));
    renderShelf();
  });
  const slots=[],depths=[];
  for(let i=0;i<7;i++) {
    const slot=p.locator(spine('b'+i));
    slots.push(await slot.evaluate(el=>el.offsetWidth));
    await slot.tap();
    assert.equal(await p.locator('.bc-cap-title').textContent(),(i===4?'精装':'平装')+'第'+i+'册');
    const depth=await p.locator('.bc-book3d').evaluate(el=>{
      const face=name=>el.querySelector('.bc-3d-'+name);
      const matrix=node=>new DOMMatrixReadOnly(getComputedStyle(node).transform);
      const outer=2*matrix(face('front')).m43;
      const spine=Math.abs(matrix(face('spine')).m13)*face('spine').offsetWidth;
      const paper=parseFloat(face('pages').style.width);
      return {mm:outer*210/el.offsetHeight,outer,spine,paper};
    });
    assert.ok(Math.abs(depth.spine-depth.outer)<0.01 && depth.paper>0 && depth.paper<depth.outer);
    depths.push(depth.mm);
    await p.keyboard.press('Escape');
    await closed(p);
    assert.equal(await slot.evaluate(el=>el.offsetWidth),slots[i]);
  }
  assert.ok(slots[0]>=18 && slots[0]<slots[1] && slots[1]<slots[2] && slots[2]<slots[3]);
  assert.ok(slots[4]>slots[2] && slots[5]===slots[2] && slots[6]<=48);
  for(const [i,mm] of [10,12.04,23.48,34.92,26.48,23.48,64].entries())
    assert.ok(Math.abs(depths[i]-mm)<0.1,JSON.stringify(depths));
});

test('减少动效时拖动后停住，短篇厚度不反转',async t=>{
  const {p}=await box(t,{reduced:true});
  await p.evaluate(()=>{S.shelf[0].wordCount=17999;S.shelf[1].wordCount=18000;renderShelf();});
  const a=await p.locator(spine('b0')).boundingBox();
  const b=await p.locator(spine('b1')).boundingBox();
  assert.ok(a.width<=b.width);
  await p.locator(spine('b0')).tap();
  const pose=()=>p.locator('.bc-book3d').evaluate(e=>e.style.transform);
  const before=await pose();
  await p.mouse.move(175,330);
  await p.mouse.down();
  await p.mouse.move(250,325,{steps:5});
  await p.mouse.up();
  await p.waitForTimeout(250);
  const after=await pose();
  assert.notEqual(before,after);
  await p.waitForTimeout(3900);
  assert.equal(await pose(),after);
});

for (const covers of [false,true]) {
  test('拖动一周实际露出书脊、封底、书页和封面（'+(covers?'有封面':'文字封面')+'）',async t=>{
    const {p}=await box(t,{covers,reduced:true});
    await p.locator(spine('b4')).tap();
    if (covers) await p.locator('.bc-3d-cover-img').waitFor({state:'visible'});
    const stage=await p.locator('.bc-3d-stage').boundingBox();
    const cy=stage.y+stage.height/2;
    // Each drag turns the book a quarter turn, with no inertial motion.
    for (const face of ['spine','back','pages','front']) {
      await p.mouse.move(105,cy);
      await p.mouse.down();
      await p.mouse.move(292.5,cy,{steps:6});
      await p.mouse.up();
      const result=await p.locator('.bc-3d-'+face).evaluate(async el=>{
        await new Promise(done=>requestAnimationFrame(()=>requestAnimationFrame(done)));
        const rect=el.getBoundingClientRect();
        const hit=document.elementFromPoint(rect.left+rect.width/2,rect.top+rect.height/2);
        return {width:rect.width, natural:el.offsetWidth, hit:el.contains(hit)};
      });
      assert.ok(result.width>result.natural*0.85,face+' projected width '+result.width);
      assert.ok(result.hit,face+' must face the viewer');
      if (face==='back') {
        assert.ok(await p.locator('.bc-3d-back-barcode').isVisible());
        assert.equal((await p.locator('.bc-3d-back').textContent()).trim(),'');
      }
      if (!covers) await shot(p,'rotation-'+face);
    }
    await p.keyboard.press('Escape');
    await closed(p);
  });
}

test('从封面和封底斜看，远侧封皮的上下沿和外沿均能遮住书页外的空隙',async t=>{
  const {p}=await box(t,{reduced:true});
  await p.locator(spine('b4')).tap();
  const book=p.locator('.bc-book3d');
  const {y,height}=await p.locator('.bc-3d-stage').boundingBox();
  const cy=y+height/2;
  // Drag between the four views, then project points just inside the far board.
  for(const [dx,dy,side,vertical] of [[-125,54,-1,-1],[0,-108,-1,1],[-125,0,1,1],[0,108,1,-1]]) {
    await p.mouse.move(230,cy);
    await p.mouse.down();
    await p.mouse.move(230+dx,cy+dy,{steps:6});
    await p.mouse.up();
    const hits=await book.evaluate(async (el,[side,vertical])=>{
      await new Promise(done=>requestAnimationFrame(()=>requestAnimationFrame(done)));
      const stage=el.parentElement;
      const rect=stage.getBoundingClientRect();
      const distance=parseFloat(getComputedStyle(stage).perspective);
      const pose=new DOMMatrixReadOnly(getComputedStyle(el).transform);
      const innerZ=side*parseFloat(getComputedStyle(el.querySelector('.bc-3d-pages')).width)/2;
      function faceAt(x,y) {
        const v=pose.transformPoint(new DOMPoint(x,y,innerZ));
        const scale=distance/(distance-v.z);
        return document.elementFromPoint(rect.x+rect.width/2+v.x*scale,rect.y+rect.height/2+v.y*scale)
          ?.closest('.bc-3d-face')?.className;
      }
      return [faceAt(0,vertical*(el.offsetHeight/2-2)),faceAt(el.offsetWidth/2-2,0)];
    },[side,vertical]);
    for(const hit of hits) assert.match(hit||'',/bc-3d-lining/,JSON.stringify({side,vertical,hits}));
    const bottom=await book.locator('.bc-3d-face').evaluateAll(faces=>Math.max(...faces.map(el=>el.getBoundingClientRect().bottom)));
    assert.ok((await p.locator('.bc-cap-title').boundingBox()).y-bottom>8,'book overlaps the title');
    await shot(p,'board-'+(side<0?'front':'back')+'-'+(vertical<0?'top':'bottom'));
  }
});

async function freezeBookcase(p) {
  const start=new Date('2026-01-01T00:00:00Z');
  await p.clock.install({time:start});
  await p.clock.pauseAt(new Date(start.getTime()+1000));
}

// Compare rendered positions, not just transforms. A second set of glyphs or
// a translucent ancestor used to produce a visible flash at the end of the trip.
async function bindingGeometry(unit) {
  return unit.evaluate(node=>{
    const parts=[...node.querySelectorAll('.bc-spine,.bc-spine-title,.bc-spine-author,.bc-spine-divider,.bc-colophon-dot')];
    let opacity=1;
    for(let el=node;el;el=el.parentElement) opacity*=Number(getComputedStyle(el).opacity);
    return {opacity,parts:parts.map(el=>{
      const {x,y,width,height}=el.getBoundingClientRect();
      return {label:el.className+' '+el.textContent.trim(),rect:[x,y,width,height]};
    })};
  });
}

function sameBinding(before,after) {
  assert.equal(after.opacity,1);
  assert.deepEqual(after.parts.map(x=>x.label),before.parts.map(x=>x.label));
  for (const [i,part] of after.parts.entries()) {
    const original=before.parts[i].rect;
    assert.ok(part.rect.every((v,k)=>Math.abs(v-original[k])<0.5),
      part.label+' '+JSON.stringify([original,part.rect]));
  }
}

test('六种装帧的书脊与封板齐高，装订边无圆角，纸张收在封板以内',async t=>{
  const {p}=await box(t,{reduced:true});
  await p.evaluate(()=>{
    ['精装','平装','皮装','古籍','典藏','随笔'].forEach((name,i)=>S.shelf[i].name=name);
    renderShelf();
  });
  await p.locator(spine('b0')).waitFor();
  assert.equal(await p.locator('.bc-top-lip').count(),0);
  const kinds=new Set();
  for(let i=0;i<6;i++) {
    await p.locator(spine('b'+i)).tap();
    const book=p.locator('.bc-book3d');
    kinds.add(await book.getAttribute('data-binding'));
    assert.ok(await book.evaluate(el=>{
      const face=name=>el.querySelector('.bc-3d-'+name);
      const pages=face('pages'),spine=face('spine');
      const front=getComputedStyle(face('front')),back=getComputedStyle(face('back'));
      const scale=new DOMMatrixReadOnly(getComputedStyle(spine).transform).m22;
      const inset=parseFloat(pages.style.top);
      return getComputedStyle(spine.querySelector('.bc-spine')).borderRadius==='0px' &&
        [front.borderTopLeftRadius,front.borderBottomLeftRadius,back.borderTopRightRadius,back.borderBottomRightRadius]
          .every(r=>r==='0px') &&
        Math.abs(spine.offsetHeight*scale-el.offsetHeight)<0.1 &&
        inset>0 && inset+pages.offsetHeight<el.offsetHeight;
    }));
    await p.keyboard.press('Escape');
    await closed(p);
  }
  assert.equal(kinds.size,6);
});

test('慢转跨过一整圈，轻点暂停和续转，拖动接手后保留手选角度',async t=>{
  const {p}=await box(t);
  await freezeBookcase(p);
  const open=()=>p.locator(spine('b4')).evaluate(el=>el.click());
  const book=p.locator('.bc-book3d');
  const pose=()=>book.evaluate(el=>el.style.transform);
  const face=()=>p.locator('.bc-3d-stage').evaluate(el=>{
    const r=el.getBoundingClientRect();
    return document.elementFromPoint(r.x+r.width/2,r.y+r.height/2)?.closest('.bc-3d-face')?.className;
  });
  await open();
  await p.clock.runFor(ENTER_MS+930);
  for(const side of ['pages','back','spine','front']) {
    await p.clock.runFor(4500);
    assert.ok((await face())?.includes('bc-3d-'+side),side);
    await shot(p,'auto-'+side);
  }
  const front=await pose();
  await p.clock.runFor(1000);
  const held=await pose();
  assert.notEqual(held,front);
  const angle=()=>book.evaluate(el=>Math.acos(new DOMMatrixReadOnly(getComputedStyle(el).transform).m11)*180/Math.PI);
  assert.ok(Math.abs(await angle()-20)<2);
  const r=await book.boundingBox();
  await p.mouse.move(r.x+r.width/2,r.y+r.height/2);
  await p.mouse.down();
  await p.clock.runFor(800);
  assert.equal(await pose(),held);
  await p.mouse.up();
  await p.clock.runFor(1000);
  assert.equal(await pose(),held);
  await p.mouse.click(r.x+r.width/2,r.y+r.height/2);
  await p.clock.runFor(1200);
  assert.ok(await angle()>30);
  await p.mouse.down();
  const resumed=await pose();
  await p.mouse.move(r.x+r.width/2+50,r.y+r.height/2);
  await p.clock.runFor(100);
  assert.notEqual(await pose(),resumed);
  await p.mouse.up();
  await p.clock.runFor(1000);
  const manual=await pose();
  await p.clock.runFor(1600);
  assert.equal(await pose(),manual);
  await p.keyboard.press('Escape');
  await p.clock.runFor(EXIT_MS+32);
  await closed(p);
});

test('慢转在页面隐藏时暂停，恢复时不跳角度，切换减少动效时停止',async t=>{
  const {p}=await box(t);
  await freezeBookcase(p);
  const hidden=value=>p.evaluate(hidden=>{
    Object.defineProperty(document,'hidden',{configurable:true,value:hidden});
    document.dispatchEvent(new Event('visibilitychange'));
  },value);
  const pose=()=>p.locator('.bc-book3d').evaluate(el=>el.style.transform);
  await p.locator(spine('b2')).evaluate(el=>el.click());
  await p.clock.runFor(ENTER_MS+1900);
  const turning=await pose();
  await hidden(true);
  await p.clock.runFor(6000);
  assert.equal(await pose(),turning);
  await hidden(false);
  await p.clock.runFor(200);
  assert.notEqual(await pose(),turning);
  await p.emulateMedia({reducedMotion:'reduce'});
  await p.clock.runFor(64);
  const still=await pose();
  await p.clock.runFor(1800);
  assert.equal(await pose(),still);
  await p.keyboard.press('Escape');
  await closed(p);
});

test('回架时投影逐渐恢复，交接前后保持一致，静止鼠标不会重新探出书脊',async t=>{
  const {p}=await box(t);
  const wrap=p.locator(spine('b1'));
  await wrap.hover();
  await freezeBookcase(p);
  const shadow=()=>wrap.evaluate(el=>{
    const s=getComputedStyle(el,'::before');
    return [Number(s.opacity),s.boxShadow];
  });
  const rest=await shadow();
  assert.notEqual(rest[1],'none');
  await wrap.evaluate(el=>el.click());
  await p.clock.runFor(ENTER_MS+720);
  assert.equal((await shadow())[0],0);
  await p.keyboard.press('Escape');
  await p.clock.runFor(560);
  const early=(await shadow())[0];
  await p.clock.runFor(48);
  const late=(await shadow())[0];
  assert.ok(early>0 && early<late && late<1);
  await p.clock.runFor(EXIT_MS-608-16);
  assert.deepEqual(await shadow(),rest);
  await p.clock.runFor(160);
  await closed(p);
  assert.deepEqual(await shadow(),rest);
  assert.equal(await p.locator('.is-peeking').count(),0);
});

test('抽书和回架的转向分散在整个行程中，最后平缓落位',async t=>{
  const {p}=await box(t);
  const book=p.locator(spine('b1'));
  await book.waitFor();
  await freezeBookcase(p);
  // The angle of the book's horizontal axis is independent of the changing scale.
  const angle=()=>p.locator('.bc-book3d').evaluate(el=>{
    const m=new DOMMatrixReadOnly(getComputedStyle(el).transform);
    return Math.acos(Math.min(1,m.m11/Math.hypot(m.m11,m.m12,m.m13)))*180/Math.PI;
  });
  await book.evaluate(el=>el.click());
  await p.clock.runFor(400);
  const opening=await angle();
  assert.ok(opening>55 && opening<75, 'opening '+opening);
  await p.clock.runFor(160);
  const turning=await angle();
  assert.ok(turning>25 && turning<45, 'turning '+turning);
  await p.clock.runFor(ENTER_MS-560+32);
  assert.equal(await angle(),0);
  await p.evaluate(()=>document.querySelector('.bc-close').click());
  await p.clock.runFor(224);
  const returning=await angle();
  assert.ok(returning>25 && returning<45, 'returning '+returning);
  await p.clock.runFor(208);
  const settling=await angle();
  assert.ok(settling>75 && settling<88, 'settling '+settling);
  await p.clock.runFor(EXIT_MS-432+32);
  await closed(p);
});

test('抽书和回架全程共用原书脊，分卷、英文、倾斜和装饰落位不跳动',async t=>{
  const {p}=await box(t,{companion:true});
  await p.setViewportSize({width:400,height:844});
  await p.locator('.bc-spine-wrap.is-tilted').first().waitFor();
  await p.locator(spine('b11')).waitFor();
  await freezeBookcase(p);
  const tilted=await p.locator('.bc-spine-wrap.is-tilted:not(.is-flat)').first().getAttribute('data-book-id');
  for(const id of ['b1','b2','b4',tilted,'b11']) {
    const book=p.locator(spine(id));
    const unit=await book.locator('.bc-spine-unit').elementHandle();
    const original=await bindingGeometry(unit);
    // Every glyph of a lower volume rises by the thickness of the books above it.
    const rise=await book.evaluate(el=>{
      if(!el.classList.contains('is-flat')) return 0;
      let dy=0;
      for(let above=el.previousElementSibling;above?.classList.contains('is-flat');above=above.previousElementSibling)
        dy+=above.getBoundingClientRect().height;
      return dy;
    });
    await book.evaluate(el=>el.click());
    const inPreview=()=>unit.evaluate(el=>document.querySelector('.bc-3d-spine .bc-spine-unit')===el);
    assert.ok(await inPreview());
    assert.equal(await book.locator('.bc-spine').count(),0);
    sameBinding(original,await bindingGeometry(unit));
    for(const part of original.parts) part.rect[1]-=rise;
    if(id==='b1')await shot(p,'lift');
    await p.clock.runFor(ENTER_MS+40);
    await p.evaluate(()=>document.querySelector('.bc-close').click());
    await p.clock.runFor(EXIT_MS-16);
    assert.ok(await inPreview());
    sameBinding(original,await bindingGeometry(unit));
    assert.equal(await p.locator('.bc-close').evaluate(el=>getComputedStyle(el).opacity),'0');
    assert.equal(await book.locator('.bc-slot-gap').count(),0);
    if(id==='b1')await shot(p,'landing');
    await p.clock.runFor(80);
    await closed(p);
    assert.ok(await book.evaluate((wrap,el)=>wrap.querySelector('.bc-spine-unit')===el,unit));
    sameBinding(original,await bindingGeometry(unit));
    if(id==='b1')await shot(p,'rest');
    await unit.dispose();
  }
});

test('快速收回按原路退回，书脊不闪空也不重复',async t=>{
  const {p}=await box(t,{covers:true});
  const book=p.locator(spine('b0'));
  await book.waitFor();
  await freezeBookcase(p);
  for (const delay of [0,80,280,600]) {
    await book.evaluate(el=>el.click());
    await p.clock.runFor(delay);
    await p.keyboard.press('Escape');
    await p.clock.runFor(delay+48);
    await closed(p);
    assert.equal(await book.locator('.bc-spine-unit').count(),1);
  }
});

test('转屏后回架先定位新书槽，落位后不再换行',async t=>{
  const {p}=await box(t,{companion:true});
  const book=p.locator(spine('b7'));
  await book.waitFor();
  await freezeBookcase(p);
  await book.evaluate(el=>el.click());
  await p.clock.runFor(ENTER_MS+40);
  await p.setViewportSize({width:844,height:390});
  await p.clock.runFor(100);
  await p.waitForTimeout(80);
  await p.evaluate(()=>document.querySelector('.bc-close').click());
  await p.clock.runFor(EXIT_MS-16);
  const landing=await bindingGeometry(p.locator('.bc-3d-spine .bc-spine-unit'));
  await p.clock.runFor(120);
  await closed(p);
  sameBinding(landing,await bindingGeometry(book.locator('.bc-spine-unit')));
});

test('封面显示、失效时回退、笔记页暂停和空结果恢复', async t=>{
  const {p}=await box(t,{covers:true,reduced:true});
  await p.locator(spine('b0')).tap();
  await p.locator('.bc-3d-cover-img').waitFor({state:'visible'});
  await shot(p,'cover');
  await p.locator('.bc-close').tap();
  await p.route('**/api/shelf/cover?file=c1.png',r=>r.abort());
  await p.locator(spine('b1')).tap();
  await p.waitForTimeout(170);
  assert.ok(!await p.locator('.bc-3d-cover-img').isVisible());
  assert.match(await p.locator('.bc-3d-typo-title').textContent(),/第一部/);
  await p.keyboard.press('Escape');
  await closed(p);
  await revealTools(p);
  await p.locator('#bookcaseExitBtn').tap();
  await p.locator('#shelfModeSeg button').last().tap();
  assert.equal(await p.locator('.bc-spine-wrap').count(),0);
  assert.ok(!await p.locator('#bookcaseOpenBtn').isVisible());
  await p.locator('#shelfModeSeg button').first().tap();
  await p.locator('#shelfSearch').fill('不存在的书名');
  await p.locator('#shelfGrid .empty').waitFor();
  await p.locator('#bookcaseOpenBtn').tap();
  assert.ok(await p.locator('#shelfGrid .empty').isVisible());
  await p.locator('#shelfSearchClear').tap();
  await p.locator('#bookcaseOpenBtn').tap();
  await p.locator(spine('b1')).waitFor();
});

test('预览中的书被移除时关闭并释放滚动锁',async t=>{
  const {p,state}=await box(t,{reduced:true});
  await p.locator(spine('b1')).tap();
  state.items=state.items.filter(b=>b.id!=='b1');
  await p.evaluate(()=>loadBooks());
  await closed(p);
  await p.locator(spine('b2')).waitFor();
  assert.equal(await p.locator(spine('b1')).count(),0);
});

test('暗色模式支持翻转，退出时不写入布局偏好',async t=>{
  const {p}=await box(t,{mode:'grid'});
  await p.evaluate(()=>document.documentElement.dataset.theme='dark');
  await p.locator('#bookcaseOpenBtn').tap();
  await p.locator(spine('b0')).waitFor();
  await p.waitForTimeout(350);
  await shot(p,'dark');
  await p.locator(spine('b0')).tap();
  await waitForFront(p);
  const pose=()=>p.locator('.bc-book3d').evaluate(e=>e.style.transform);
  const front=await pose();
  await p.mouse.move(170,310);
  await p.mouse.down();
  await p.mouse.move(320,360,{steps:8});
  await p.mouse.up();
  await p.waitForTimeout(1900);
  const moved=await pose();
  assert.notEqual(moved,front);
  await p.waitForTimeout(380);
  assert.equal(moved,await pose());
  await p.keyboard.press('Escape');
  await closed(p);
  await p.locator('.bc-ledge').first().tap();
  await p.locator('#bookcaseExitBtn').tap();
  await p.locator('#bookcaseOpenBtn').waitFor();
  assert.equal(await p.evaluate(()=>localStorage.getItem('kd_shelf_view_mode')),null);
  await p.reload();
  await p.locator('.shelf-item').first().waitFor();
});

test('底部工具栏切换四种主题，自动跟随，手选跨刷新保留，普通菜单移除主题', async t => {
  const {p}=await box(t,{mode:'grid',companion:true});
  assert.equal(await p.locator('#shelfHeadMoreMenu [data-wood]').count(),0);
  await p.locator('#bookcaseOpenBtn').tap();
  await p.locator(spine('b0')).waitFor();
  const toolbar=p.locator('#bookcaseToolbar');
  const themes=toolbar.locator('#bookcaseThemes');
  assert.deepEqual(await toolbar.locator('button:visible').allInnerTexts(),['自动','原木','胡桃','深夜','退出']);
  const wall=()=>p.locator('#shelfBookcase').evaluate(e=>getComputedStyle(e).getPropertyValue('--bc-wall'));
  const oak=await wall();
  await p.evaluate(()=>document.documentElement.dataset.theme='dark');
  const night=await wall();
  assert.notEqual(oak,night);
  const colors=[];
  for (const wood of ['night','oak','walnut']) {
    await themes.locator('[data-wood="'+wood+'"]').tap();
    await p.waitForTimeout(220);
    colors.push(await wall());
    await shot(p,wood);
  }
  assert.deepEqual(colors.slice(0,2),[night,oak]);
  assert.equal(new Set(colors).size,3);
  await p.reload();
  await p.locator('#bookcaseOpenBtn').tap();
  await p.locator(spine('b0')).waitFor();
  assert.equal(await themes.locator('[aria-pressed=true]').textContent(),'胡桃');
  assert.equal(await wall(),colors[2]);
  await p.waitForFunction(()=>!document.documentElement.classList.contains('bc-switching'));
  for(const width of [320,390,844,1280]) {
    await p.setViewportSize({width,height:width===844?390:810});
    await p.waitForTimeout(140);
    const rect=await toolbar.boundingBox();
    assert.ok(Math.abs(rect.x+rect.width/2-width/2)<1);
    assert.ok(await toolbar.locator('button:visible').evaluateAll(btns=>btns.every(btn=>btn.offsetWidth>=44 && btn.scrollWidth<=btn.offsetWidth)));
    await shot(p,'toolbar-'+width);
  }
});

test('底栏定时收起，点击木板或空白处切换显隐，键盘可唤回',async t=>{
  const {p}=await box(t,{companion:true});
  const bar=p.locator('#bookcaseToolbar'),ledge=p.locator('.bc-ledge').first();
  const rect=await bar.boundingBox();
  assert.ok(rect.y>740 && rect.y+rect.height<844);
  await bar.waitFor({state:'hidden'});
  await ledge.tap();
  await bar.waitFor();
  await p.touchscreen.tap(160,22);
  await bar.waitFor({state:'hidden'});
  await p.keyboard.press('Tab');
  await bar.waitFor();
  assert.equal(await p.evaluate(()=>document.activeElement.dataset.wood),'auto');
  await p.locator('#bookcaseExitBtn').tap();
  await p.locator('#bookcaseOpenBtn').waitFor();
  assert.ok(!await bar.isVisible());
});

test('混排与层宽适配，布局稳定，所有书均可命中',async t=>{
  const {p}=await box(t,{reduced:true,companion:true});
  for (const width of [320,360,390,428,768,1024]) {
    await p.setViewportSize({width,height:880});
    await p.waitForTimeout(200);
    const verify=()=>p.evaluate(()=>{
      const items=S.shelf.map(b=>bookcaseSpineById(b.id));
      const wrong=[];
      for(const row of document.querySelectorAll('.bc-row-inner')) {
        const r=row.getBoundingClientRect();
        const books=[...row.children].map(el=>el.getBoundingClientRect());
        const top=row.parentElement.querySelector('.bc-ledge-top').getBoundingClientRect().top;
        if(books.length && Math.abs(Math.max(...books.map(b=>b.bottom))-top)>.05) wrong.push(['seat',row.parentElement.dataset.row]);
        for(const [i,b] of books.entries()) {
          if (b.left<r.left-0.5 || b.right>r.right+0.5 || b.bottom>r.bottom+.05 || b.top<r.top-3) wrong.push(['bounds',row.parentElement.dataset.row,i]);
          for(const other of books.slice(0,i)) {
            if(Math.min(other.right,b.right)-Math.max(other.left,b.left)>0.5 &&
               Math.min(other.bottom,b.bottom)-Math.max(other.top,b.top)>0.5) wrong.push(['overlap',row.parentElement.dataset.row,i]);
          }
          const y=b.top+b.height/2;
          if(b.left>=0 && b.right<=innerWidth && y>70 && y<innerHeight-80 && !row.children[i].contains(document.elementFromPoint(b.left+b.width/2,y))) wrong.push(['hit',i]);
        }
      }
      return {wrong,ids:items.map(e=>e.dataset.bookId),layout:items.map(e=>e.getAttribute('style'))};
    });
    const before=await verify();
    assert.deepEqual(before.wrong,[],String(width)+' '+JSON.stringify(before.wrong));
    assert.deepEqual(before.ids,Array.from({length:120},(_,i)=>'b'+i));
    await p.evaluate(()=>renderShelf());
    assert.deepEqual((await verify()).layout,before.layout);
  }
});

test('左中右混排，大开本垫底，薄书可叠五本而厚书不碰层板',async t=>{
  const {p}=await box(t,{reduced:true,companion:true});
  const inspect=words=>p.evaluate(words=>{
    if (words) S.shelf.forEach(b=>b.wordCount=words);
    S.readingStats=null;
    renderShelf();
    S.shelf.forEach(b=>bookcaseSpineById(b.id));
    return [...document.querySelectorAll('.bc-row[data-row] .bc-row-inner')].flatMap(row=>{
      const pile=[...row.querySelectorAll('.bc-spine-wrap.is-flat')];
      if (!pile.length) return [];
      const side=pile[0]===row.firstElementChild?'left':pile.at(-1)===row.lastElementChild?'right':'middle';
      return [{side,spans:pile.map(b=>b.offsetHeight),
        depths:pile.map(b=>b.style.getPropertyValue('--bc-projection')),
        centers:pile.map(b=>b.getBoundingClientRect().left+b.offsetHeight/2),
        fits:pile.reduce((h,b)=>h+b.offsetWidth,0)<=row.offsetHeight}];
    });
  },words);
  const normal=await inspect(0),thick=await inspect(1300000);
  // This viewport places a five-book group within the 120-book fixture.
  await p.setViewportSize({width:320,height:844});
  const thin=await inspect(18000);
  assert.deepEqual(new Set(normal.map(r=>r.side)),new Set(['left','middle','right']));
  assert.ok(thin.some(r=>r.spans.length===5));
  assert.ok(thick.length && thick.every(r=>r.spans.length<=3));
  for(const r of [...normal,...thin,...thick]) {
    assert.ok(r.fits && r.spans.length>=2 && r.spans.length<=5);
    assert.deepEqual(r.spans,[...r.spans].sort((a,b)=>a-b));
  }
  assert.ok(normal.some(r=>new Set(r.depths).size>1 && new Set(r.centers).size>1));
});

test('同摞优先近期常读，手动调整优先于统计，换设备不串序',async t=>{
  const {p}=await box(t,{companion:true,reduced:true});
  const arrange=async(device,active)=>{
    await p.evaluate(({device,active})=>{
      S.status.deviceId=device;
      S.shelf.forEach(b=>b.wordCount=230000);
      S.readingStats=active ? {today:'20261215',books:active.map(id=>({id,recentSec:1800,
        daily:['20261212','20261213','20261214','20261215'].map(date=>({date,sec:450}))}))} : null;
      renderShelf();
    },{device,active});
    const pile=p.locator('.bc-row[data-row="1"] .bc-spine-wrap.is-flat');
    await pile.first().waitFor();
    return pile.evaluateAll(els=>els.map(e=>e.dataset.bookId));
  };
  const original=await arrange('reader-a',null);
  const [a,b,c,...rest]=original;
  assert.ok(c);
  assert.deepEqual(await arrange('reader-a',[b]),[b,a,c,...rest]);
  await p.locator(spine(c)).tap();
  await p.locator('.bc-close').tap();
  await closed(p);
  assert.deepEqual(await arrange('reader-a',null),[c,b,a,...rest]);
  assert.deepEqual(await arrange('reader-b',null),original);
  assert.deepEqual(await arrange('reader-a',[b]),[c,b,a,...rest]);
});

test('本地存储被禁用时仍可叠放，转屏后恢复同一摞的本次手动顺序',async t=>{
  const {p}=await box(t,{mode:'grid',companion:true,reduced:true});
  await p.evaluate(()=>{
    for(const op of ['getItem','setItem']) {
      const original=Storage.prototype[op];
      Storage.prototype[op]=function(key,...args){
        if(key.startsWith('kd_bookcase_piles')) throw new Error('storage disabled');
        return original.call(this,key,...args);
      };
    }
  });
  await p.locator('#bookcaseOpenBtn').tap();
  const pile=p.locator('.bc-row[data-row="1"] .bc-spine-wrap.is-flat');
  const last=await pile.last().getAttribute('data-book-id');
  await pile.last().tap();
  await p.keyboard.press('Escape');
  await closed(p);
  assert.equal(await pile.first().getAttribute('data-book-id'),last);
  for(const width of [768,390]) {
    await p.setViewportSize({width,height:844});
    await p.waitForFunction(narrow=>document.querySelector('#shelfBookcase').classList.contains('is-narrow')===narrow,width===390);
    await pile.first().waitFor();
  }
  assert.equal(await pile.first().getAttribute('data-book-id'),last);
});

test('抽走横叠底册时上册下落，回架落在最上面，竖书仍支持快速收回',async t=>{
  const {p}=await box(t);
  const pile=p.locator('.bc-row[data-row="1"] .bc-spine-wrap.is-flat');
  const ids=()=>pile.evaluateAll(els=>els.map(el=>el.dataset.bookId));
  const original=await ids();
  assert.ok(original.length>=2);
  const bottom=p.locator(spine(original.at(-1))),top=p.locator(spine(original[0]));
  await freezeBookcase(p);
  const unit=await bottom.locator('.bc-spine-unit').elementHandle();
  const before=await bindingGeometry(unit);
  const origin=await top.boundingBox();
  const thick=(await bottom.boundingBox()).height;
  await bottom.evaluate(e=>e.click());
  sameBinding(before,await bindingGeometry(unit));
  await p.clock.runFor(240);
  const dropped=await top.boundingBox();
  assert.ok(Math.abs(dropped.y-origin.y-thick)<0.5);
  assert.equal(await bottom.locator('.bc-slot-gap').count(),0);
  assert.equal(await bottom.evaluate(e=>getComputedStyle(e).boxShadow),'none');
  await shot(p,'unstack');
  await p.clock.runFor(ENTER_MS);
  await p.keyboard.press('Escape');
  await p.clock.runFor(EXIT_MS-16);
  const landing=await bindingGeometry(unit);
  await p.clock.runFor(50);
  await closed(p);
  sameBinding(landing,await bindingGeometry(unit));
  assert.deepEqual(await top.boundingBox(),dropped);
  assert.ok(Math.abs((await bottom.boundingBox()).y-origin.y)<0.5);
  const reordered=[original.at(-1),...original.slice(0,-1)];
  assert.deepEqual(await ids(),reordered);
  await shot(p,'restacked');
  await p.evaluate(()=>renderShelf());
  await p.clock.runFor(80);
  await pile.first().waitFor();
  assert.deepEqual(await ids(),reordered);
  const last=p.locator(spine(reordered.at(-1)));
  await last.evaluate(el=>el.click());
  await p.clock.runFor(55);
  const falling=await bottom.boundingBox();
  await p.keyboard.press('Escape');
  assert.deepEqual(await bottom.boundingBox(),falling);
  await p.clock.runFor(EXIT_MS+280);
  await closed(p);
  assert.equal((await ids())[0],reordered.at(-1));
  await p.locator(spine('b4')).evaluate(e=>e.click());
  await p.clock.runFor(160);
  assert.ok(await p.locator(spine('b5')).evaluate(e=>e.style.transform!==''));
  await shot(p,'lean');
  await p.keyboard.press('Escape');
  await p.clock.runFor(230);
  await closed(p);
  assert.equal(await p.locator('.bc-spine-wrap').evaluateAll(a=>a.filter(e=>e.style.transform).length),0);
});

test('装帧随书走，减少动效时相邻书静止，封底只显示匹配的简介与条码',async t=>{
  const {p}=await box(t,{reduced:true});
  await p.evaluate(()=>{
    const titles=['精装','平装','皮面','古籍','典藏'];
    titles.forEach((label,i)=>S.shelf[i].name='山川记（'+label+'）');
    S.shelf[1].context='不应泄露的正文';
    S.shelf[2].intro='<p>一个旅人沿江而行，在渡口与山城之间，记录下四季的光影。</p><img src=x onerror="throw 7">';
    S.shelf[3].bookUrl='demo://third';
    S.shelf[3].source='src';
    BS.results=[{source:'other',bookUrl:'demo://third',intro:'非本书简介'},{source:'src',bookUrl:'demo://third',intro:'同源简介'}];
    renderShelf();
  });
  for (const [i,style] of ['cloth-ribbed','plain','leather','thread','gilt'].entries()) {
    await p.locator(spine('b'+i)+' .style-'+style).tap();
    assert.equal(await p.locator('.bc-book3d').getAttribute('data-binding'),style);
    assert.equal(await p.locator('.bc-spine-wrap').evaluateAll(a=>a.filter(e=>e.style.transform).length),0);
    const back=p.locator('.bc-3d-back');
    assert.equal(await back.locator('img').count(),0);
    assert.equal((await back.textContent()).trim(),i===2?'一个旅人沿江而行，在渡口与山城之间，记录下四季的光影。':i===3?'同源简介':'');
    if (i===2) {
      const {y,height}=await p.locator('.bc-3d-stage').boundingBox();
      for(let n=0;n<2;n++) {
        await p.mouse.move(105,y+height/2);
        await p.mouse.down();
        await p.mouse.move(292.5,y+height/2,{steps:6});
        await p.mouse.up();
      }
      await p.waitForTimeout(80);
      const rect=await back.locator('.bc-3d-blurb').boundingBox();
      assert.ok(rect.y+rect.height<(await back.locator('.bc-3d-back-barcode').boundingBox()).y);
      await shot(p,'blurb');
    }
    await p.keyboard.press('Escape');
    await closed(p);
  }
});

test('六种装帧共用封面左缘色，慢网抽书时书脊、封底、板边和衬纸同步更新',async t=>{
  const {p}=await box(t,{reduced:true});
  let release;
  const delayed=new Promise(resolve=>{release=resolve;});
  await p.route('**/api/shelf/cover?file=fold.svg',async route=>{
    await delayed;
    await route.fulfill({contentType:'image/svg+xml',body:
      '<svg xmlns="http://www.w3.org/2000/svg" width="100" height="138">'+
      '<rect width="100" height="138" fill="#d04035"/><rect width="25" height="138" fill="#179a72"/></svg>'});
  });
  await p.evaluate(()=>{
    ['精装','平装','皮装','古籍','典藏','随笔'].forEach((name,i)=>{
      Object.assign(S.shelf[i],{name,hasCover:true,coverFile:'fold.svg'});
    });
    renderShelf();
  });
  const leather=p.locator(spine('b2')+' .style-leather');
  const before=await leather.evaluate(el=>el.style.getPropertyValue('--sp-bg'));
  await leather.tap();
  await p.locator('.bc-book3d').waitFor();
  release();
  await p.locator('.bc-3d-cover-img').waitFor({state:'visible'});
  const colors=await p.locator('.bc-book3d').evaluate(book=>{
    const style=selector=>getComputedStyle(book.querySelector(selector));
    return {bg:style('.bc-spine').getPropertyValue('--sp-bg'),back:style('.bc-3d-back').backgroundImage,
      edge:style('.bc-3d-edge').backgroundColor,lining:style('.bc-3d-lining').backgroundColor};
  });
  assert.notEqual(colors.bg,before);
  const [r,g,b]=colors.bg.slice(1).match(/../g).map(c=>parseInt(c,16));
  assert.ok(g>r+70 && g>b+20,'left edge should stay green '+colors.bg);
  assert.equal(colors.lining,'rgb('+[r,g,b].join(', ')+')');
  assert.ok(colors.back.includes(colors.lining) && colors.back.includes(colors.edge));
  await p.keyboard.press('Escape');
  await closed(p);
  for (const [i,style] of ['cloth-ribbed','plain','leather','thread','gilt','paper-cap'].entries()) {
    const sp=p.locator(spine('b'+i)+' .style-'+style);
    assert.ok((await sp.evaluate(el=>getComputedStyle(el).backgroundImage)).includes(colors.lining),style);
  }
  await shot(p,'palette-bindings');
});

test('封面取色保留黑白灰与相近浅蓝，文字按亮度选色，旧缓存不再影响新配色',async t=>{
  const {p}=await box(t,{reduced:true});
  const swatches=['#ffffff','#000000','#808080','#aacce3','#aacce4'];
  for(const [i,color] of swatches.entries()) {
    await p.route('**/api/shelf/cover?file=tone'+i+'.svg',route=>route.fulfill({contentType:'image/svg+xml',
      body:'<svg xmlns="http://www.w3.org/2000/svg" width="100" height="138"><rect width="100" height="138" fill="'+color+'"/></svg>'}));
  }
  await p.evaluate(count=>{
    const old={};
    for(let i=0;i<count;i++) {
      const coverFile='tone'+i+'.svg';
      Object.assign(S.shelf[i],{name:i%2?'皮面':'线装',hasCover:true,coverFile});
      old[coverFile]={bg:'#ff0000',bg2:'#990000',fg:'#ffffff',accent:'#ffcccc'};
    }
    localStorage.setItem('kd_bookcase_colors_v1',JSON.stringify(old));
    renderShelf();
  },swatches.length);
  await p.waitForFunction(n=>Object.keys(JSON.parse(localStorage.getItem('kd_bookcase_colors_v2')||'{}')).length===n,swatches.length);
  const palettes=await p.locator('.bc-spine').evaluateAll((els,n)=>els.slice(0,n).map(el=>{
    const rgb=key=>getComputedStyle(el).getPropertyValue(key).slice(1).match(/../g).map(c=>parseInt(c,16));
    return {bg:rgb('--sp-bg'),fg:rgb('--sp-fg')};
  }),swatches.length);
  const [white,black,grey,blue1,blue2]=palettes;
  for(const {bg} of [white,black,grey]) assert.equal(new Set(bg).size,1);
  assert.ok(white.bg[0]>230 && white.fg[0]<30 && black.bg[0]<25 && black.fg[0]>230);
  assert.ok(Math.abs(grey.bg[0]-128)<=2);
  assert.ok(blue1.bg[0]>150 && blue1.bg[2]>blue1.bg[0]+40);
  assert.ok(blue1.bg.every((v,i)=>Math.abs(v-blue2.bg[i])<=2));
});

test('鼠标掠过直立、斜靠和横叠书时轻探，移出复位，抽书衔接不跳',async t=>{
  const {p}=await box(t,{companion:true});
  await p.setViewportSize({width:400,height:844});
  await p.locator('.bc-spine-wrap.is-tilted').first().waitFor();
  const hovered=p.locator('.bc-spine-wrap.is-peeking');
  for(const sel of [spine('b1'),'.bc-spine-wrap.is-tilted','.bc-spine-wrap.is-flat']) {
    const wrap=p.locator(sel).first(),unit=wrap.locator('.bc-spine-unit');
    await wrap.evaluate(e=>e.scrollIntoView({block:'center',behavior:'instant'}));
    const original=await unit.boundingBox();
    await wrap.hover();
    assert.equal(await hovered.getAttribute('data-book-id'),await wrap.getAttribute('data-book-id'));
    await p.waitForFunction(el=>getComputedStyle(el).transform!=='none' && !el.getAnimations().length,await unit.elementHandle());
    assert.ok((await unit.boundingBox()).width>original.width);
    await p.mouse.move(4,10);
    assert.equal(await hovered.count(),0);
    await p.waitForFunction(el=>getComputedStyle(el).transform==='none',await unit.elementHandle());
    assert.deepEqual(await unit.boundingBox(),original);
  }
  const wrap=p.locator(spine('b1')),unit=await wrap.locator('.bc-spine-unit').elementHandle();
  await wrap.hover();
  await p.waitForFunction(el=>getComputedStyle(el).transform!=='none' && !el.getAnimations().length,unit);
  await shot(p,'peek');
  await freezeBookcase(p);
  const before=await bindingGeometry(unit);
  await wrap.evaluate(el=>el.click());
  sameBinding(before,await bindingGeometry(unit));
  assert.equal(await hovered.count(),0);
  await p.mouse.move(4,10);
  await p.clock.runFor(200);
  await p.keyboard.press('Escape');
  await p.clock.runFor(260);
  await closed(p);
  assert.equal(await unit.evaluate(el=>getComputedStyle(el).transform),'none');
});

test('手指直接拖动，起点不跳，停留不抽书，取消后轻点照常抽书',async t=>{
  const {p}=await box(t,{companion:true});
  const touch=await touchInput(p);
  const [x,y]=await slotPoint(p,'b2',.5,.15);
  const start=await p.locator(spine('b2')).boundingBox();
  await touch('touchStart',x,y);
  await touch('touchMove',x+12,y+1);
  const ghost=await p.locator('.bc-drag-book').boundingBox();
  assert.ok(Math.abs(ghost.y+ghost.height/2-start.y-start.height/2-1)<2);
  await touch('touchMove',...await slotPoint(p,'b4'));
  await sleep(570);
  assert.equal(await p.locator('#bcInspectOverlay').count(),0);
  await touch('touchCancel');
  assert.equal(await p.locator('.bc-drag-book,.is-carried,.bc-drop-slot').count(),0);
  await p.locator(spine('b2')).tap();
  await waitForFront(p);
});

test('减少动效时悬停只提亮，键盘抽书与归位照常可用',async t=>{
  const {p}=await box(t,{reduced:true});
  const book=p.locator(spine('b1')),unit=book.locator('.bc-spine-unit');
  const before=await unit.boundingBox();
  await book.hover();
  assert.equal(await unit.evaluate(el=>getComputedStyle(el).transform),'none');
  assert.deepEqual(await unit.boundingBox(),before);
  assert.match(await unit.locator('.bc-spine').evaluate(el=>getComputedStyle(el).filter),/brightness/);
  await book.press('Enter');
  await waitForFront(p);
  await p.mouse.move(4,10);
  await p.keyboard.press('Escape');
  await closed(p);
  assert.deepEqual(await unit.boundingBox(),before);
});

async function touchInput(p) {
  const session=await p.context().newCDPSession(p);
  return (type,x,y)=>session.send('Input.dispatchTouchEvent',{type,touchPoints:x==null?[]:[{x,y}]});
}

test('空白区横扫翻柜，整柜缩放与选择，回到原柜不改序',async t=>{
  const {p}=await box(t,{companion:true,reduced:true});
  const touch=await touchInput(p);
  const before=await rowIds(p,0);
  await touch('touchStart',305,97);
  await touch('touchMove',75,98);
  await touch('touchEnd');
  await p.waitForFunction(()=>S.bookcaseSession.bay===1);
  await revealTools(p);
  await p.locator('#bcOverview').tap();
  const bays=p.locator('.bc-bay');
  const a=await bays.first().boundingBox(),b=await bays.nth(1).boundingBox();
  assert.ok(a.width<195 && Math.abs(a.x+a.width-b.x)<1);
  await shot(p,'wall');
  await bays.first().tap();
  await expectToolsHidden(p);
  assert.deepEqual(await rowIds(p,0),before);
  assert.ok(!await p.evaluate(()=>S.bookcaseSession.dirty));
});

test('中间册与底册依次回到顶层，离屏、退出和刷新后恢复手动顺序，不改普通书架',async t=>{
  const {p}=await box(t,{companion:true,reduced:true});
  const pile=p.locator('.bc-row[data-row="1"] .bc-spine-wrap.is-flat');
  const ids=()=>pile.evaluateAll(nodes=>nodes.map(el=>el.dataset.bookId));
  await pile.first().waitFor();
  const initial=await ids();
  assert.ok(initial.length>=3);
  const middle=initial[Math.floor(initial.length/2)],bottom=initial.at(-1);
  let order=initial;
  for (const id of [middle,bottom,bottom]) {
    order=[id,...order.filter(item=>item!==id)];
    await p.locator(spine(id)).tap();
    await p.locator('.bc-close').tap();
    await closed(p);
    assert.deepEqual(await ids(),order);
    const bounds=await pile.evaluateAll(nodes=>nodes.map(el=>el.getBoundingClientRect()));
    for(let i=1;i<bounds.length;i++)assert.ok(Math.abs(bounds[i].top-bounds[i-1].bottom)<.5);
  }
  await revealTools(p);
  await p.locator('#bcNext').tap();
  await pile.first().waitFor({state:'detached'});
  await p.locator('#bcPrev').tap();
  await pile.first().waitFor();
  assert.deepEqual(await ids(),order);
  await p.keyboard.press('Escape');
  await p.locator('#bookcaseOpenBtn').tap();
  await pile.first().waitFor();
  assert.deepEqual(await ids(),order);
  await p.reload();
  await p.locator('#bookcaseOpenBtn').tap();
  await pile.first().waitFor();
  assert.deepEqual(await ids(),order);
  assert.deepEqual(await p.evaluate(()=>getFilteredShelf().map(b=>b.id)),Array.from({length:120},(_,i)=>'b'+i));
});

test('退出书柜复用未变化的普通书架封面，书籍有更新时刷新卡片',async t=>{
  const {p}=await box(t,{mode:'grid',covers:true,companion:true});
  const card=p.locator('#shelfGrid [data-book-id="b0"]');
  const cover=await card.locator('img').elementHandle();
  const settle=()=>p.waitForFunction(()=>!document.documentElement.classList.contains('bc-switching'));
  for (const updated of [false,true]) {
    await p.locator('#bookcaseOpenBtn').tap();
    await settle();
    if (updated) await p.evaluate(()=>{
      const book=S.shelf.find(b=>b.id==='b0');
      book.name='更新后的书名';
      book.progressPct=68;
      renderShelf();
    });
    await p.locator('#bookcaseExitBtn').tap();
    await settle();
    if (!updated) assert.ok(await cover.evaluate(el=>el.isConnected && el.complete && !!el.naturalWidth));
    else {
      assert.equal(await card.locator('.book-title').textContent(),'更新后的书名');
      assert.equal(await card.locator('.book-author strong').textContent(),'68%');
      assert.equal(await card.locator('.book-cover .book-prog').count(),0);
    }
  }
});

test('书柜从入口展开并收回，兼容缺少视图过渡接口的浏览器',async t=>{
  const {p}=await box(t,{mode:'grid',companion:true});
  for (const native of [true,false]) {
    if (!native) await p.evaluate(()=>{document.startViewTransition=undefined;});
    const button=await p.locator('#bookcaseOpenBtn').boundingBox();
    for (const enter of [true,false]) {
      await p.locator(enter?'#bookcaseOpenBtn':'#bookcaseExitBtn').tap();
      await p.waitForFunction(()=>document.getAnimations().some(a=>a.animationName==='bc-unfold'));
      const motion=await p.evaluate(()=>{
        const a=document.getAnimations().find(a=>a.animationName==='bc-unfold');
        const grid=document.getAnimations().find(anim=>anim.animationName==='bc-grid-depth');
        const {direction,duration}=a.effect.getTiming();
        // Inspect the visible endpoint, not just the CSS variables on the root.
        const time=a.currentTime;
        a.currentTime=duration*(direction==='normal' ? .05 : .95);
        const style=getComputedStyle(a.effect.target,a.effect.pseudoElement);
        const m=new DOMMatrixReadOnly(style.transform);
        const w=parseFloat(style.width), h=parseFloat(style.height);
        const rect={cx:w/2+m.e,cy:h/2+m.f,width:w*m.a,height:h*m.d,opacity:Number(style.opacity)};
        a.currentTime=time;
        return {
          direction,rect,
          clips:a.effect.getKeyframes().some(k=>'clipPath' in k),
          scalesGrid:!!grid?.effect.getKeyframes().some(k=>'transform' in k),
          buttonTransition:getComputedStyle(document.getElementById('bookcaseOpenBtn')).transitionProperty
        };
      });
      assert.equal(motion.direction,enter?'normal':'reverse');
      const {cx,cy,width,height,opacity}=motion.rect;
      assert.ok(Math.abs(cx-button.x-button.width/2)<1 && Math.abs(cy-button.y-button.height/2)<1);
      assert.ok(width>0 && width<=button.width && height>0 && height<=button.height && opacity>.95);
      assert.equal(motion.clips,false);
      assert.equal(motion.scalesGrid,false);
      assert.equal(motion.buttonTransition,'none');
      if (native) await shot(p,enter?'entering':'leaving');
      await p.waitForFunction(()=>!document.documentElement.classList.contains('bc-switching') &&
        !document.querySelector('.shell').getAnimations().length);
      assert.equal(await p.evaluate(()=>useBookcaseView()),enter);
    }
  }
});

const slotPoint=async(p,id,x=.5,y=.5)=>{
  const r=await p.locator(spine(id)).boundingBox();
  return [r.x+r.width*x,r.y+r.height*y];
};
const rowIds=(p,i)=>p.locator('.bc-row[data-row="'+i+'"] .bc-spine-wrap')
  .evaluateAll(els=>els.map(el=>el.dataset.bookId));
async function carry(p,id,point) {
  await p.mouse.move(...await slotPoint(p,id));
  await p.mouse.down();
  await p.mouse.move(...point,{steps:5});
  await p.locator('.bc-drag-book').waitFor();
  await p.locator('.bc-drop-slot').waitFor();
}
async function dropBook(p) {
  await p.mouse.up();
  assert.equal(await p.locator('.bc-drag-book,.bc-drop-slot,.is-carried,#bcInspectOverlay').count(),0);
}

test('鼠标拖动插入，重载保留，分设备隔离，恢复自动排列不改动普通书架',async t=>{
  const {p}=await box(t,{companion:true,reduced:true});
  const reset=p.locator('#bookcaseResetOrder');
  assert.ok(!await reset.isVisible());
  const original=await rowIds(p,0);
  await carry(p,'b0',await slotPoint(p,'b4',.2));
  await shot(p,'drag-standing');
  await dropBook(p);
  const order=['b1','b2','b3','b0',...original.slice(4)];
  assert.deepEqual(await rowIds(p,0),order);
  await revealTools(p);
  assert.ok(await reset.isVisible());
  await p.reload();
  await p.locator('#bookcaseOpenBtn').tap();
  await p.locator(spine('b0')).waitFor();
  assert.deepEqual(await rowIds(p,0),order);
  const device=await p.evaluate(()=>S.status.deviceId);
  for(const id of ['other-reader',device]) {
    await p.evaluate(id=>{S.status.deviceId=id;renderShelf();},id);
    await p.locator(spine('b0')).waitFor();
    assert.deepEqual(await rowIds(p,0),id===device?order:original);
  }
  assert.deepEqual(await p.evaluate(()=>getFilteredShelf().slice(0,10).map(b=>b.id)),original);
  await reset.tap();
  await p.locator('#confirmOkBtn').tap();
  await p.locator('#confirmModal').waitFor({state:'hidden'});
  await p.locator(spine('b0')).waitFor();
  assert.deepEqual(await rowIds(p,0),original);
  await revealTools(p);
  assert.ok(!await reset.isVisible());
});

test('跨层插入满摞，溢出的书顺延；回顶、横转竖和新建书摞',async t=>{
  const {p}=await box(t,{companion:true,reduced:true});
  const pile=p.locator('.bc-row[data-row="1"] .bc-spine-wrap.is-flat');
  const flat=()=>pile.evaluateAll(els=>els.map(el=>el.dataset.bookId));
  const initial=await flat();
  assert.ok(initial.length>=3);
  await carry(p,'b1',await slotPoint(p,initial[1],.5,.2));
  await shot(p,'drag-into-pile');
  const slot=await p.locator('.bc-drop-slot').boundingBox();
  await dropBook(p);
  assert.deepEqual((await flat()).slice(0,3),[initial[0],'b1',initial[1]]);
  const placed=await p.locator(spine('b1')).boundingBox();
  assert.ok(Math.abs(slot.y-placed.y)<1 && Math.abs(slot.x-placed.x)<1 && placed.width>placed.height);
  assert.equal((await rowIds(p,2))[0],initial.at(-1));
  await p.locator(spine('b1')).tap();
  await p.keyboard.press('Escape');
  await closed(p);
  assert.equal((await flat())[0],'b1');
  await carry(p,'b1',await slotPoint(p,'b3',.25));
  await dropBook(p);
  assert.deepEqual((await rowIds(p,0)).slice(0,3),['b0','b2','b1']);
  assert.ok(!await p.locator(spine('b1')).evaluate(el=>el.classList.contains('is-flat')));
  await carry(p,'b0',[364,335]);
  await dropBook(p);
  assert.ok(await p.locator(spine('b0')).evaluate(el=>el.classList.contains('is-flat')));
  const all=await p.evaluate(()=>S.shelf.map(b=>bookcaseSpineById(b.id).dataset.bookId));
  assert.equal(new Set(all).size,120);
});

test('按住不跳，右侧停留翻到新柜，取消不留空柜，移入后才落盘',async t=>{
  const {p}=await box(t,{companion:true,reduced:true});
  await p.evaluate(()=>{S.shelf=S.shelf.slice(0,5);renderShelf();});
  const touch=await touchInput(p);
  for(const end of ['touchCancel','touchEnd']) {
    await touch('touchStart',...await slotPoint(p,'b2'));
    await sleep(420);
    assert.equal(await p.locator('.bc-drag-book').count(),0);
    await touch('touchMove',383,202);
    await p.waitForFunction(()=>S.bookcaseSession.bay===1);
    await touch('touchMove',310,440);
    await p.locator('.bc-drop-slot').waitFor();
    await touch(end);
    if (end==='touchCancel') {
      assert.equal(await p.locator('.bc-bay').count(),1);
      assert.equal(await p.evaluate(()=>S.bookcaseSession.bay),0);
    }
  }
  assert.deepEqual(await rowIds(p,4),['b2']);
  assert.equal(await p.locator(spine('b2')).getAttribute('data-angle'),'7');
  assert.ok((await p.locator(spine('b2')).boundingBox()).x>290);
  await revealTools(p);
  await p.locator('#bcPrev').tap();
  assert.deepEqual(await rowIds(p,0),['b0','b1','b3','b4']);
  assert.equal(await p.locator('#bcInspectOverlay').count(),0);
});

test('拖动时 Esc 撤销，转屏再转回不丢布局，新书排在末尾',async t=>{
  const {p}=await box(t,{companion:true});
  const original=await rowIds(p,0);
  await carry(p,'b1',await slotPoint(p,'b3',.75));
  await p.keyboard.press('Escape');
  await dropBook(p);
  assert.deepEqual(await rowIds(p,0),original);
  await p.locator(spine('b1')).evaluate(el=>Promise.all(el.getAnimations().map(a=>a.finished)));
  await carry(p,'b1',await slotPoint(p,'b3',.75));
  await dropBook(p);
  const manual=await rowIds(p,0);
  assert.deepEqual(manual.slice(0,4),['b0','b2','b3','b1']);
  for (const width of [768,390]) {
    await p.setViewportSize({width,height:844});
    await p.waitForFunction(n=>document.querySelector('#shelfBookcase').classList.contains('is-narrow')===n,width===390);
    await p.locator(spine('b1')).waitFor();
    assert.deepEqual((await rowIds(p,0)).slice(0,manual.length),manual);
  }
  await p.evaluate(()=>{S.shelf.unshift({...S.shelf[0],id:'new',lastOpened:1e9});renderShelf();});
  await p.locator(spine('b0')).waitFor();
  assert.deepEqual(await rowIds(p,0),manual);
  assert.equal(await p.evaluate(()=>bookcaseSpineById('new').parentElement.lastElementChild.dataset.bookId),'new');
});

test('筛选中整理保留未显示书籍，空层可新建横摞，相邻两摞独立回顶',async t=>{
  const {p}=await box(t,{companion:true,reduced:true});
  await p.evaluate(()=>{
    S.shelf.forEach((b,i)=>b.groupIds=i<5?['g1']:[]);
    S.shelfGroupId='g1';
    renderShelf();
  });
  await p.locator(spine('b0')).waitFor();
  await carry(p,'b0',[220,350]);
  await dropBook(p);
  assert.deepEqual(await rowIds(p,1),['b0']);
  await carry(p,'b1',[345,350]);
  await dropBook(p);
  await carry(p,'b2',await slotPoint(p,'b1',.5,.2));
  await dropBook(p);
  assert.deepEqual(await rowIds(p,1),['b0','b2','b1']);
  await p.locator(spine('b1')).tap();
  await p.keyboard.press('Escape');
  await closed(p);
  assert.deepEqual(await rowIds(p,1),['b0','b1','b2']);
  await p.evaluate(()=>{S.shelfGroupId='';renderShelf();});
  await p.locator(spine('b0')).waitFor();
  const all=await p.evaluate(()=>{
    S.shelf.forEach(b=>bookcaseSpineById(b.id));
    return [...document.querySelectorAll('.bc-spine-wrap')].map(el=>el.dataset.bookId);
  });
  assert.equal(all.length,120);
  assert.equal(new Set(all).size,120);
  assert.deepEqual(all.slice(0,5),['b3','b4','b0','b1','b2']);
});

async function swapShelf(p,from,to) {
  const a=await p.locator(from).boundingBox(),b=await p.locator(to).boundingBox();
  await p.mouse.move(a.x+a.width/2,a.y+a.height/2);
  await p.mouse.down();
  await p.mouse.move(b.x+b.width/2,b.y+b.height*.35,{steps:5});
  await p.locator('.is-target').waitFor();
  await p.mouse.up();
}

test('整层互换、移到空层，左侧直立和居中平放，空层在重载后仍存在',async t=>{
  const {p}=await box(t,{companion:true,reduced:true});
  await p.evaluate(()=>{S.shelf=S.shelf.slice(0,15);renderShelf();});
  const a=await rowIds(p,0),b=await rowIds(p,1);
  const row=i=>'.bc-row[data-row="'+i+'"]';
  await swapShelf(p,row(1)+' .bc-ledge',row(0));
  assert.deepEqual(await rowIds(p,0),b);
  assert.deepEqual(await rowIds(p,1),a);
  await swapShelf(p,row(1)+' .bc-ledge',row(2));
  assert.deepEqual(await rowIds(p,2),a);
  assert.deepEqual(await rowIds(p,1),[]);
  await p.evaluate(()=>renderShelf());
  assert.deepEqual(await rowIds(p,1),[]);
  await carry(p,a[0],[88,400]);
  await dropBook(p);
  assert.equal(await p.locator(spine(a[0])).getAttribute('data-angle'),'-7');
  await carry(p,a[0],[187,400]);
  await dropBook(p);
  assert.equal(await p.locator(spine(a[0])).getAttribute('data-angle'),'-90');
});

test('全览拖动交换整柜和跨柜层板，点立柱间放大到指定柜',async t=>{
  const {p}=await box(t,{companion:true,reduced:true});
  const a=await rowIds(p,0), b=await rowIds(p,1);
  await p.locator('#bcOverview').tap();
  const bay=i=>'.bc-bay[data-bay="'+i+'"]';
  await swapShelf(p,bay(0),bay(1));
  await expectToolsHidden(p);
  await swapShelf(p,'.bc-row[data-row="4"] .bc-ledge','.bc-row[data-row="2"]');
  await expectToolsHidden(p);
  await p.locator(bay(1)).tap();
  assert.deepEqual(await rowIds(p,3),a);
  await revealTools(p);
  await p.locator('#bcPrev').tap();
  assert.deepEqual(await rowIds(p,2),b);
  assert.equal(new Set(await p.evaluate(()=>S.bookcaseSession.order.rows.flat(2))).size,120);
});

test('旧布局延迟到达，不覆盖刚整理的布局，也不串到另一台设备',async t=>{
  const {p}=await box(t,{mode:'grid',companion:true,reduced:true});
  const deviceId=await p.evaluate(()=>S.status.deviceId);
  let release;
  const pending=new Promise(resolve=>{release=resolve;});
  await p.route('**/api/shelf/bookcase',async r=>{
    await pending;
    await r.fulfill({json:{ok:true,deviceId,order:{width:352,rows:[['b5','b6']],sides:[1]}}});
  });
  await p.locator('#bookcaseOpenBtn').tap();
  await carry(p,'b0',await slotPoint(p,'b4',.25));
  await dropBook(p);
  const manual=await rowIds(p,0);
  const done=p.waitForResponse('**/api/shelf/bookcase');
  release();
  await done;
  await p.waitForTimeout(80);
  assert.deepEqual(await rowIds(p,0),manual);
  assert.ok(await p.evaluate(()=>S.bookcaseSession.dirty));
  await p.evaluate(()=>{S.status.deviceId='another';renderShelf();});
  await p.waitForTimeout(100);
  assert.equal((await rowIds(p,0))[0],'b0');
  assert.ok(!await p.evaluate(()=>S.bookcaseSession.dirty));
});

test('退出提醒可取消或仅留本机，失败留在书柜，主动保存和保存退出可在其他浏览器恢复',async t=>{
  const {p}=await box(t,{companion:true,reduced:true});
  let writes=0, fail=true;
  await p.route('**/api/shelf/bookcase',r=>{
    if(r.request().method()==='GET') return r.continue();
    writes++;
    if(fail) return r.fulfill({status:500,json:{ok:false}});
    return r.continue();
  });
  await carry(p,'b0',await slotPoint(p,'b4',.25));
  await dropBook(p);
  const before=await rowIds(p,0);
  const exit=p.locator('#bookcaseExitBtn'),dialog=p.locator('#bcExitPrompt.is-open');
  await revealTools(p);
  await exit.tap();
  await dialog.waitFor();
  await p.waitForTimeout(320);
  await shot(p,'save-exit');
  await dialog.getByText('取消').tap();
  await p.goBack();
  await dialog.waitFor();
  await p.locator('#bcLocalExit').tap();
  await p.locator('#bookcaseOpenBtn').tap();
  assert.deepEqual(await rowIds(p,0),before);
  assert.equal(writes,0);
  await exit.tap();
  await p.locator('#bcSaveExit').tap();
  await p.waitForFunction(()=>document.querySelector('#bcExitHint').textContent.includes('失败'));
  assert.ok(await dialog.isVisible());
  await dialog.getByText('取消').tap();
  fail=false;
  await p.locator('#bcExitPrompt').waitFor({state:'hidden'});
  await revealTools(p);
  await p.locator('#bcSave').tap();
  await p.waitForFunction(()=>!S.bookcaseSession.dirty);
  assert.equal(writes,2);
  assert.equal(await p.locator('#bcSave').textContent(),'保存');
  await carry(p,'b1',await slotPoint(p,'b5',.25));
  await dropBook(p);
  const saved=await rowIds(p,0);
  await revealTools(p);
  await exit.tap();
  await p.locator('#bcSaveExit').tap();
  await p.locator('#bookcaseOpenBtn').waitFor();
  assert.equal(writes,3);
  const {p:other}=await box(t,{companion:true,reduced:true});
  await other.waitForFunction(()=>S.bookcaseSession.order && !S.bookcaseSession.dirty);
  assert.equal(await other.locator('#bcSave').textContent(),'保存');
  assert.deepEqual(await rowIds(other,0),saved);
  await other.locator('#bookcaseExitBtn').tap();
  await other.locator('#bookcaseOpenBtn').waitFor();
});

test('工具栏手动收起后，保存完成和横滑翻柜都不会唤回',async t=>{
  const {p}=await box(t,{companion:true,reduced:true});
  let release;
  const pending=new Promise(resolve=>{release=resolve;});
  await p.route('**/api/shelf/bookcase',async route=>{
    if(route.request().method()==='POST') await pending;
    await route.continue();
  });
  await p.locator('#bcSave').tap();
  try {
    assert.equal(await p.locator('#bcSave').textContent(),'保存中…');
    await p.touchscreen.tap(195,96);
    await expectToolsHidden(p);
  } finally {
    release();
  }
  await p.waitForFunction(()=>!S.bookcaseSession.saving);
  assert.equal(await p.locator('#bcSave').textContent(),'保存');
  await expectToolsHidden(p);
  const touch=await touchInput(p);
  await touch('touchStart',305,97);
  await touch('touchMove',75,98);
  await touch('touchEnd');
  await p.waitForFunction(()=>S.bookcaseSession.bay===1);
  await revealTools(p);
  await p.locator('#bcPrev').tap();
  assert.ok(await p.locator('#bookcaseToolbar.is-shown').isVisible());
  assert.ok(await p.locator('#bookcaseTop.is-shown').isVisible());
});
