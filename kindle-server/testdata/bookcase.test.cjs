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
async function box(t, {tab='shelf',mode='bookcase',covers=false,slow=0,broken=false,reduced=false}={}) {
  const ctx = await browser.newContext({viewport:{width:390,height:844},isMobile:true,hasTouch:true,
    reducedMotion:reduced?'reduce':'no-preference',serviceWorkers:'block'});
  const p = await ctx.newPage();
  p.setDefaultTimeout(4500);
  const errors=[];
  p.on('pageerror',e=>errors.push(e.message));
  t.after(async()=>{ await ctx.close(); assert.deepEqual(errors,[]); });
  const state={requests:[],delay:slow, items:Array.from({length:120},(_,i)=>({
    id:'b'+i,name:titles[i]||'月光下的漫步 第'+i+'卷',author:authors[i]||'李小明',
    wordCount:75000+(i*47210)%540000,chapterIndex:3,chapterTitle:'夏日',chapterTotal:12+i,
    finished:i%5===4,progressPct:i%5===4?100:29,isLocal:i%3!==0,
    pinned:i===0,groupIds:i%2?['g1']:[],lastOpened:10000-i,
    hasCover:covers,coverFile:covers?'c'+i+'.png':''
  }))};
  if (mode) await p.addInitScript(v=>localStorage.setItem('kd_shelf_view_mode',v),mode);
  await p.route('**/*',async r=>{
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
  });
  await p.goto(origin+'/#'+tab);
  await p.waitForFunction(()=>S.authenticated && S.status?.shelfCount===120);
  if (tab==='shelf') await p.waitForFunction(()=>S.shelf.length===120);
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

test('分卷、英文书脊、预览和原有详情操作',async t=>{
  const {p}=await box(t);
  await p.locator(spine('b1')).waitFor();
  await shot(p,'shelf');
  for (const [id,vol] of [['b1','第一部'],['b2','第二部']])
    assert.ok((await p.locator(spine(id)+' .bc-spine-title-box').textContent()).includes(vol));
  const english=p.locator(spine('b11')+' .is-latin');
  assert.equal(await english.textContent(),titles[11]);
  assert.ok(await english.evaluate(e=>e.scrollHeight<=e.clientHeight+1));
  assert.equal(await p.locator(spine('b1')+' .bc-spine-title').first().textContent(),'明朝那些事儿');
  await p.locator(spine('b1')).tap();
  await waitForFront(p);
  await shot(p,'inspect');
  assert.deepEqual(await p.locator('.bc-caption > *').allTextContents(),[titles[1],authors[1],'在读','查看详情']);
  const pose=()=>p.locator('.bc-book3d').evaluate(e=>e.style.transform);
  const front=await pose();
  await p.waitForTimeout(350);
  assert.equal(await pose(),front);
  await p.keyboard.press('Tab');
  assert.equal(await p.evaluate(()=>document.activeElement.className),'bc-details');
  await p.locator('.bc-details').tap();
  await closed(p);
  await p.locator('#shelfMezz').waitFor();
  assert.equal(await p.locator('.mezz-title').textContent(),titles[1]);
  assert.match(await p.locator('.mezz-prog-meta').textContent(),/29%.*3\/13.*夏日/);
  assert.ok(await p.locator('#shelfAnnBtn').isVisible());
  await p.waitForTimeout(400);
  await shot(p,'details');
  await p.locator('#shelfAnnBtn').tap();
  await p.waitForFunction(()=>S.shelfAnnBookId==='b1');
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

test('书脊外观与进度无关，预览只显示书名、作者、阅读状态和详情按钮',async t=>{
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
    assert.deepEqual(await p.locator('.bc-caption > *').allTextContents(),[titles[1],authors[1],label,'查看详情']);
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
  await p.locator(spine('b1')).tap();
  assert.equal(await p.evaluate(()=>S.shelf.length),60);
  assert.equal(await p.locator('.bc-progress').textContent(),'在读');
  await p.waitForFunction(()=>S.shelf.length===120);
  assert.deepEqual(await p.locator('.bc-caption > :visible').allTextContents(),[titles[1],'读完','查看详情']);
  await p.locator('.bc-close').tap();
  await closed(p);
  assert.equal(await p.locator(spine('b1')+' .bc-spine-unit').evaluate(el=>getComputedStyle(el).opacity),'1');
  assert.equal(await p.evaluate(()=>document.activeElement.dataset.bookId),'b1');
});

test('最近阅读慢网跨页定位、分组外定位和取消',async t=>{
  const {p}=await box(t,{tab:'status',slow:450,reduced:true});
  await p.locator('#recentBookCard').tap();
  await p.locator('.bc-cap-title').waitFor();
  assert.match(await p.locator('.bc-cap-title').textContent(),/119卷/);
  await p.keyboard.press('Escape');
  await closed(p);
  const box119=await p.locator(spine('b119')).boundingBox();
  assert.ok(box119.y>=0 && box119.y+box119.height<844);
  await p.evaluate(()=>{setShelfGroupFilter('g1');openBookInShelfById('b0');});
  assert.equal(await p.locator('.bc-cap-title').textContent(),titles[0]);
  await p.keyboard.press('Escape');
  await p.locator('#navBar button').first().tap();
  await p.locator('#recentBookCard').tap();
  await p.locator('#view1.is-active').waitFor();
  await p.locator('#navBar button').first().tap();
  await p.waitForTimeout(650);
  await closed(p);
});

test('转屏重新排版，窄屏传书可见',async t=>{
  const {p}=await box(t);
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
  await p.locator('#shelfSearch').fill('月光');
  for (const width of [320,360,390]) {
    await p.setViewportSize({width,height:760});
    await p.waitForTimeout(230);
    const btn=await p.locator('#shelfUploadBtn').boundingBox();
    assert.ok(btn.x+btn.width<=width-14);
    await shot(p,'filtered'+width);
  }
});

test('两种模式下多选均保留，完成后恢复视图',async t=>{
  const {p}=await box(t,{mode:''});
  for (const view of ['grid','bookcase']) {
    if(view==='bookcase') await p.locator('#shelfViewToggleBtn').tap();
    await p.locator('#shelfHeadMoreBtn').tap();
    await p.locator('#shelfMoreMultiItem').tap();
    await p.locator('.shelf-item').first().tap();
    assert.ok(!await p.locator('#shelfViewToggleBtn').isVisible());
    await p.evaluate(()=>toggleShelfViewMode());
    assert.deepEqual(await p.evaluate(()=>S.shelfSelectedIds),['b0']);
    await p.locator('#shelfBatchDoneBtn').tap();
    assert.equal(await p.evaluate(()=>S.shelfViewMode),view);
  }
});

test('书柜资源失败仍显示卡片',async t=>{
  const {p}=await box(t,{broken:true});
  assert.equal(await p.locator('.shelf-item:visible').count(),12);
  assert.ok(!await p.locator('#shelfViewToggleBtn').isVisible());
});

test('按层加载，离开后停止请求，状态页不取色',async t=>{
  const {p,state}=await box(t,{covers:true});
  await p.waitForTimeout(1100);
  const first=state.requests.length;
  const dom=await p.locator('#shelfBookcase *').count();
  console.log({first,dom});
  assert.ok(first>0 && first<40 && dom<650);
  await p.evaluate(()=>document.querySelector('#view1').scrollTop=100000);
  await p.locator(spine('b119')).waitFor();
  await p.locator('#navBar button').first().tap();
  await p.locator('#view0.is-active').waitFor();
  const count=state.requests.length;
  await p.waitForTimeout(500);
  assert.equal(state.requests.length,count);
  await p.evaluate(()=>localStorage.removeItem('kd_bookcase_colors_v1'));
  await p.reload();
  await p.waitForTimeout(450);
  assert.equal(state.requests.length,count);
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
  const {p}=await box(t);
  await p.locator(spine('b11')).waitFor();
  await freezeBookcase(p);
  assert.ok(await p.locator(spine('b5')).evaluate(el=>el.classList.contains('is-tilted')));
  for(const id of ['b1','b2','b4','b5','b11']) {
    const book=p.locator(spine(id));
    const unit=await book.locator('.bc-spine-unit').elementHandle();
    const original=await bindingGeometry(unit);
    await book.evaluate(el=>el.click());
    const inPreview=()=>unit.evaluate(el=>document.querySelector('.bc-3d-spine .bc-spine-unit')===el);
    assert.ok(await inPreview());
    assert.equal(await book.locator('.bc-spine').count(),0);
    sameBinding(original,await bindingGeometry(unit));
    if(id==='b1')await shot(p,'lift');
    await p.clock.runFor(ENTER_MS+40);
    await p.evaluate(()=>document.querySelector('.bc-close').click());
    await p.clock.runFor(EXIT_MS-16);
    assert.ok(await inPreview());
    sameBinding(original,await bindingGeometry(unit));
    assert.equal(await p.locator('.bc-close').evaluate(el=>getComputedStyle(el).opacity),'0');
    assert.equal(await book.locator('.bc-slot-gap').evaluate(el=>getComputedStyle(el).opacity),'0');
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
  const {p}=await box(t);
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
  await p.locator('#shelfModeSeg button').last().tap();
  assert.equal(await p.locator('.bc-spine-wrap').count(),0);
  await p.locator('#shelfModeSeg button').first().tap();
  await p.locator(spine('b1')).waitFor();
  await p.locator('#shelfSearch').fill('不存在的书名');
  await p.locator('#shelfGrid .empty').waitFor();
  await p.locator('#shelfSearchClear').tap();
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

test('暗色模式支持翻转，返回后恢复卡片视图偏好',async t=>{
  const {p}=await box(t,{mode:''});
  await p.evaluate(()=>document.documentElement.dataset.theme='dark');
  await p.locator('#shelfViewToggleBtn').tap();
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
  await p.locator('#shelfViewToggleBtn').tap();
  assert.equal(await p.evaluate(()=>localStorage.getItem('kd_shelf_view_mode')),'grid');
  await p.reload();
  await p.locator('.shelf-item').first().waitFor();
});

test('书柜主题只在书柜菜单展示，自动跟随，手选跨刷新保留', async t => {
  // No init script: reloading must use the actual persisted view mode.
  const {p}=await box(t,{mode:''});
  const menu=p.locator('#shelfHeadMoreBtn');
  const themes=p.locator('#bookcaseThemes');
  await menu.tap();
  assert.ok(!await themes.isVisible());
  await menu.tap();
  await p.locator('#shelfViewToggleBtn').tap();
  await p.locator(spine('b0')).waitFor();
  const wall=()=>p.locator('#shelfBookcase').evaluate(e=>getComputedStyle(e).getPropertyValue('--bc-wall'));
  const oak=await wall();
  await p.evaluate(()=>document.documentElement.dataset.theme='dark');
  const night=await wall();
  assert.notEqual(oak,night);
  const colors=[];
  for (const wood of ['night','oak','walnut']) {
    await menu.tap();
    if(wood==='walnut') {
      await p.waitForTimeout(260);
      await shot(p,'themes');
    }
    await themes.locator('[data-wood="'+wood+'"]').tap();
    await p.waitForTimeout(220);
    colors.push(await wall());
    await shot(p,wood);
  }
  assert.deepEqual(colors.slice(0,2),[night,oak]);
  assert.equal(new Set(colors).size,3);
  await p.reload();
  await p.locator(spine('b0')).waitFor();
  assert.equal(await wall(),colors[2]);
  await menu.tap();
  assert.equal(await themes.locator('[aria-checked=true]').textContent(),'胡桃');
  await menu.tap();
  await p.locator('#shelfViewToggleBtn').tap();
  await menu.tap();
  assert.ok(!await themes.isVisible());
});

test('混排与层宽适配，布局稳定，所有书均可命中',async t=>{
  const {p}=await box(t,{reduced:true});
  for (const width of [320,360,390,428,768,1024]) {
    await p.setViewportSize({width,height:880});
    await p.waitForTimeout(200);
    const verify=()=>p.evaluate(()=>{
      const items=S.shelf.map(b=>bookcaseSpineById(b.id));
      const wrong=[];
      for(const row of document.querySelectorAll('.bc-row-inner')) {
        const r=row.getBoundingClientRect();
        const books=[...row.children].map(el=>el.getBoundingClientRect());
        for(const [i,b] of books.entries()) {
          if (b.left<r.left-0.5 || b.right>r.right+0.5 || b.bottom>r.bottom+4 || b.top<r.top-3) wrong.push(['bounds',row.parentElement.dataset.row,i]);
          for(const other of books.slice(0,i)) {
            if(Math.min(other.right,b.right)-Math.max(other.left,b.left)>0.5 &&
               Math.min(other.bottom,b.bottom)-Math.max(other.top,b.top)>0.5) wrong.push(['overlap',row.parentElement.dataset.row,i]);
          }
          const y=b.top+b.height/2;
          if(y>260 && y<730 && !row.children[i].contains(document.elementFromPoint(b.left+b.width/2,y))) wrong.push(['hit',i]);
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

test('抽走横叠底册时上册下落，归位复原，竖书邻册联动也能快速收回',async t=>{
  const {p}=await box(t);
  const bottom=p.locator('.bc-row[data-row="1"] .bc-spine-wrap.is-flat').last();
  await p.locator('.bc-row[data-row="1"] .is-flat').first().waitFor();
  await freezeBookcase(p);
  const unit=await bottom.locator('.bc-spine-unit').elementHandle();
  const before=await bindingGeometry(unit);
  const top=bottom.locator('xpath=preceding-sibling::*[1]');
  const origin=await top.boundingBox();
  const thick=(await bottom.boundingBox()).height;
  await bottom.evaluate(e=>e.click());
  sameBinding(before,await bindingGeometry(unit));
  await p.clock.runFor(240);
  assert.ok(Math.abs((await top.boundingBox()).y-origin.y-thick)<0.5);
  await shot(p,'unstack');
  await p.clock.runFor(ENTER_MS);
  await p.keyboard.press('Escape');
  await p.clock.runFor(EXIT_MS-16);
  sameBinding(before,await bindingGeometry(unit));
  await p.clock.runFor(50);
  await closed(p);
  sameBinding(before,await bindingGeometry(unit));
  assert.deepEqual(await top.boundingBox(),origin);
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
