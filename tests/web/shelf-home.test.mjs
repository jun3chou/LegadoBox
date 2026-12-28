import { chromium } from 'playwright'
import { test, before, after } from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { fileURLToPath } from 'node:url'

let browser
before(async () => {
  browser = await chromium.launch()
})
after(async () => browser.close())

const state = {
  devices: [
    { device: 'a', label: 'KT6', live: true, updated: 1723000000000, groups: [{ id: 'g1', name: '随笔' }] },
    { device: 'b', label: 'KPW5', live: false },
  ],
  rows: ['长安的荔枝', '沿河慢行', '三体', '边城', '飞鸟集', '山月记', '故乡', '沿河慢行', '<img src=x>'].map(
    (name, i) => ({
      name,
      author: '作者',
      key: 'k' + i,
      device: [0, 3, 7].includes(i) ? 'b' : 'a',
      size: 2293944,
      edition: 'local://' + (i === 7 ? 1 : i),
      pc: [33, 26, 17, 0, 100][i] || 0,
      chapter: '第一章',
      last: 100 - i,
      ready: [1, 2, 4].includes(i),
      dirty: i === 1,
      groups: ['g1'],
    }),
  ),
}
const allOnline = { ...state, devices: state.devices.map((d) => ({ ...d, live: true })) }
async function longPressBook(page, selector = '.grid .book') {
  const tile = page.locator(selector).first()
  await tile.click({ trial: true })
  const box = await tile.boundingBox()
  await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2)
  await page.mouse.down()
  await page.locator('.app.picking .pickFoot[aria-hidden="false"]').waitFor()
  await page.mouse.up()
  // Releasing a long press suppresses the synthetic click for 175 ms.
  await page.waitForTimeout(200)
}

async function setup(t, width = 390, dark = false, legacy = false) {
  const page = await browser.newPage({
    viewport: { width, height: 844 },
    isMobile: true,
    hasTouch: true,
    colorScheme: dark ? 'dark' : 'light',
  })
  page.setDefaultTimeout(2700)
  const errors = []
  page.on('pageerror', (e) => errors.push(e.message))
  t.after(async () => {
    await page.close()
    assert.deepEqual(errors, [])
  })
  await page.addInitScript(() => {
    window.requests = []
    window.ShelfHost = { send: (s) => requests.push(JSON.parse(s)) }
  })
  if (legacy) await page.addInitScript(() => {
    delete HTMLElement.prototype.inert
    delete Element.prototype.getAnimations
    SVGElement.prototype.animate = () => { throw new DOMException('Unsupported SVG animation') }
  })
  await page.route('https://shelf.invalid/**', async (route) => {
    const file = new URL(route.request().url()).pathname.substring(1)
    const path = fileURLToPath(new URL('../../android-app/app/src/main/assets/shelf/' + file, import.meta.url))
    if (legacy && file.endsWith('.css')) {
      const body = (await readFile(path, 'utf8')).replace(/\b(inset(?:-inline)?|aspect-ratio)\s*:/g, 'unsupported-$1:')
      return route.fulfill({ contentType: 'text/css', body })
    }
    return route.fulfill({ path })
  })
  await page.goto('https://shelf.invalid/index.html')
  assert.deepEqual(errors, [])
  const emit = (event, payload = {}) =>
    page.evaluate(([type, data]) => shelfEvent(type, data), [event, payload])
  const click = (action) =>
    page
      .locator('[data-act="' + action + '"]:visible')
      .first()
      .tap()
  const last = (op) => page.evaluate((op) => requests.filter((x) => x.op === op).at(-1), op)
  const snap = async (name) => {
    if (process.env.SHELF_SHOTS) {
      await page.waitForTimeout(360)
      await page.screenshot({ path: process.env.SHELF_SHOTS + '/' + name + '.png' })
    }
  }
  await emit('init', { reading: false, startup: 0, options: {} })
  await click('library')
  await emit('state', state)
  await emit('result', { op: 'refresh' })
  const searchFor = async (query, count) => {
    await page.locator('.bar-search input').fill(query)
    // The shelf applies input once per animation frame.
    await page.waitForFunction(n => document.querySelector('.shelfhead .num').textContent === n + ' 本', count)
  }
  return { page, emit, click, last, snap, searchFor }
}

test('旧版 WebView 的阅读导航与原生触区对齐，动画不可用也能切页和打开书籍', async t => {
  const { page, emit, click, last } = await setup(t, 360, false, true)
  await emit('state', allOnline)
  assert.equal((await last('tab')).reading, true)
  assert.equal(await page.locator('.app').evaluate(el => el.offsetHeight), 844)
  const cover = await page.locator('.grid .book .cover').first().boundingBox()
  assert.ok(Math.abs(cover.height - cover.width * 1.5) < 1)
  await emit('back')
  assert.equal((await last('tab')).reading, false)
  await emit('insets', { top: 24, bottom: 48 })
  const nav = await page.locator('.nav-wrap').boundingBox()
  assert.ok(Math.abs(nav.x + nav.width / 2 - 180) < 1)
  assert.equal(nav.y, 844 - 48 - 16 - 54)
  await page.touchscreen.tap(225, 844 - 48 - 44)
  assert.equal((await last('tab')).reading, true)
  await click('read:1')
  await page.locator('.panel.show:not([inert])').waitFor()
  await page.locator('[data-act="read:3"]').dispatchEvent('click')
  assert.equal(await last('open'), undefined)
  await click('direct:1')
  assert.equal((await last('fetch')).key, 'k0')
  await emit('result', { op: 'fetch', key: 'k0', cached: { ready: true } })
  await page.waitForFunction(() => requests.some(r => r.op === 'open'))
  assert.equal((await last('open')).key, 'k0')
  assert.ok(await page.locator('.panel').isHidden())
})

test('Kindle direct download opens only while requested, no duplicate cache job', async (t) => {
  const { page, click, emit, last, snap } = await setup(t)
  await snap('shelf-live')
  assert.equal(await page.locator('.grid .book').count(), 7)
  assert.equal(await page.locator('.hero').getAttribute('data-book'), '2')
  assert.equal(await page.locator('img').count(), 0)
  await emit('state', allOnline)
  await click('read:1')
  assert.equal(await last('fetch'), undefined)
  await click('direct:1')
  assert.deepEqual(await last('fetch'), { op: 'fetch', key: 'k0' })
  assert.deepEqual((await last('prefs')).options.jobs, ['k0'])
  await emit('progress', { key: 'k0', value: 41 })
  assert.equal(await page.locator('.panel [data-pct]').textContent(), '41%')
  await emit('state', { ...allOnline, rows: allOnline.rows.map((r, i) => (i ? r : { ...r, ready: true })) })
  await emit('result', { op: 'fetch', key: 'k0' })
  await page.waitForFunction(() => requests.some(r => r.op === 'open'))
  assert.equal((await last('open')).key, 'k0')
  assert.deepEqual((await last('prefs')).options.jobs, [])
  assert.equal((await last('prefs')).startup, 0)
})

test('下载后从原书架封面展开，截取的返回背景不含弹窗和遮罩', async t => {
  const { page, click, emit, last } = await setup(t)
  await emit('state', allOnline)
  const tile = page.locator('.grid .book[data-book="1"] .cover')
  await page.evaluate(() => {
    const send = ShelfHost.send
    window.framesAtOpen = []
    ShelfHost.send = data => {
      if (JSON.parse(data).op === 'open') {
        framesAtOpen.push(['.panel', '.dim'].map(sel => getComputedStyle(document.querySelector(sel)).visibility))
      }
      send(data)
    }
  })
  await click('read:1')
  await click('direct:1')
  await page.locator('.panel').waitFor({ state: 'visible' })
  await page.evaluate(() => Promise.all(document.querySelector('.panel').getAnimations().map(a => a.finished)))
  const top = await tile.evaluate(el => el.getBoundingClientRect().top / innerHeight)
  await emit('result', { op: 'fetch', key: 'k0', cached: { ready: true } })
  await page.waitForFunction(() => framesAtOpen.length)
  assert.deepEqual(await page.evaluate(() => framesAtOpen), [['hidden', 'hidden']])
  assert.equal((await last('open')).cover.t, top)
  await emit('stop')
  await emit('state', { ...allOnline, rows: allOnline.rows.map(r => r.key === 'k0' ? { ...r, ready: true } : r) })
  assert.equal(await page.locator('.hero').getAttribute('data-book'), '1')
  assert.equal(await page.locator('.grid .book[data-book="1"]').count(), 0)
  assert.equal(await page.locator('.panel.show, .dim.show').count(), 0)
})

test('下载弹窗正在收起时返回或切后台，待打开的阅读页失效', async t => {
  const { page, click, emit, last } = await setup(t)
  for (const event of ['back', 'stop']) {
    await emit('state', allOnline)
    await click('read:1')
    await click('direct:1')
    assert.equal((await last('fetch')).key, 'k0')
    await page.evaluate(event => {
      shelfEvent('result', { op: 'fetch', key: 'k0', cached: { ready: true } })
      shelfEvent(event)
    }, event)
    await page.waitForTimeout(420)
    assert.equal(await last('open'), undefined)
    assert.equal(await page.locator('.library').count(), 1)
  }
})

test('旧 WebView 混选分流，离线任务等待上线，待同步和仅本机原书不可清理', async t => {
  const { page, click, emit, last } = await setup(t, 320, true, true)
  await emit('state', { ...state, rows: state.rows.map(r => r.key === 'k4' ? { ...r, localOnly: true } : r) })
  await click('read:4')
  await click('queue:4')
  assert.equal(await last('fetch'), undefined)
  await click('tasks')
  assert.equal(await page.locator('.q-wait').textContent(), '等待上线')
  await click('pause')
  assert.equal((await last('prefs')).options.paused, true)
  await emit('back')
  await click('enterPick')
  await click('pickAll')
  for (const id of [2, 4, 5]) {
    assert.equal(await page.locator('[data-act="choose:' + id + '"]').getAttribute('aria-disabled'), 'true')
  }
  await click('review:cache')
  assert.equal(await page.locator('.review').count(), 4)
  assert.equal(await last('clean'), undefined)
  await emit('back')
  await click('review:clean')
  assert.deepEqual(await page.locator('.review').allTextContents(), ['三体'])
  await click('commit')
  assert.deepEqual((await last('clean')).keys, ['k2'])
  assert.deepEqual((await last('prefs')).options.jobs, ['k3'])
  assert.equal(await page.locator('.pickFoot[inert]').count(), 1)
})

test('搜索与设备筛选，支持减少动态效果', async t => {
  const { page, click, emit, searchFor } = await setup(t, 430)
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await click('find')
  await searchFor('沿河', 1)
  assert.equal(await page.locator('.book').count(), 1)
  await emit('back')
  await click('devices')
  await click('filter:2')
  assert.equal(await page.locator('.book').count(), 3)
})

test('关闭下载不自动打开，混选仅缓存未缓存书，取消后继续下一本', async t => {
  const { page, click, emit, last } = await setup(t)
  await emit('state', allOnline)
  await click('read:1')
  await click('direct:1')
  await emit('back')
  await emit('result', { op: 'fetch', key: 'k0', cached: { ready: true } })
  assert.equal(await last('open'), undefined)
  await emit('state', { ...state, rows: state.rows.map(r => r.key === 'k0' ? { ...r, ready: true } : r) })
  await longPressBook(page, '.grid [data-book="3"]')
  await click('pickAll')
  await click('review:cache')
  assert.equal(await page.locator('.review').count(), 4)
  await click('commit')
  assert.deepEqual((await last('prefs')).options.jobs, ['k3', 'k5', 'k6', 'k8'])
  assert.equal((await last('fetch')).key, 'k5')
  await click('drop:6')
  assert.ok(await last('abort'))
  await emit('stop')
  await emit('resumeQueue')
  assert.equal((await last('fetch')).key, 'k6')
  await emit('result', { op: 'fetch', key: 'k6', error: '下载失败' })
  assert.equal((await last('fetch')).key, 'k8')
})

test('batch stops on shared failure, survives refresh and resumes from the failed book', async (t) => {
  const { page, emit, click, last } = await setup(t, 320)
  const jobs = ['k5', 'k6', 'k8']
  await emit('init', { reading: true, startup: 1, options: { jobs } })
  const fetches = () => page.evaluate(() => requests.filter((r) => r.op === 'fetch').map((r) => r.key))
  await emit('resumeQueue')
  await click('tasks')
  assert.deepEqual(await fetches(), ['k5'])
  const error = '无法解析 Kindle 返回的书籍信息'
  await emit('result', { op: 'fetch', key: 'k5', error, pauseQueue: true })
  const saved = (await last('prefs')).options
  assert.equal(saved.paused, true)
  assert.deepEqual(saved.jobs, jobs)
  await emit('result', { op: 'refresh' })
  await emit('resumeQueue')
  assert.deepEqual(await fetches(), ['k5'])
  assert.equal(await page.locator('.q-err').first().textContent(), error)
  assert.equal(await page.locator('[data-act="pause"]').textContent(), '继续')
  await click('pause')
  assert.equal((await last('prefs')).options.paused, false)
  assert.deepEqual(await fetches(), ['k5', 'k5'])
  await emit('result', { op: 'fetch', key: 'k5', cached: { ready: true } })
  assert.deepEqual(await fetches(), ['k5', 'k5', 'k6'])
  await emit('result', { op: 'fetch', key: 'k6', error: '未找到书籍' })
  assert.equal((await last('fetch')).key, 'k8')
})

test('late failure after cancellation does not pause the next transfer', async (t) => {
  const { emit, click, last } = await setup(t)
  await emit('init', { reading: true, startup: 1, options: { jobs: ['k5', 'k6', 'k8'] } })
  await emit('resumeQueue')
  await click('tasks')
  await click('drop:6')
  await emit('stop')
  await emit('resumeQueue')
  await emit('result', { op: 'fetch', key: 'k5', error: '网络连接异常', pauseQueue: true })
  assert.equal((await last('prefs')).options.paused, false)
  await emit('result', { op: 'fetch', key: 'k6', cached: { ready: true } })
  assert.equal((await last('fetch')).key, 'k8')
})

test('下拉下载来源面板的把手关闭弹窗，书架保持显示', async (t) => {
  const { page, click } = await setup(t)
  await click('read:1')
  await page.waitForTimeout(380)
  const b = await page.locator('.grip').boundingBox()
  await page.mouse.move(180, b.y + 12)
  await page.mouse.down()
  await page.mouse.move(180, b.y + 180, { steps: 8 })
  await page.mouse.up()
  await page.waitForTimeout(420)
  assert.equal(await page.locator('.panel.show').count(), 0)
  assert.equal(await page.locator('.library').count(), 1)
})

test('已缓存优先，同组按最近阅读排序，同版本以已缓存副本为准', async (t) => {
  const {page, emit, click} = await setup(t)
  const books = [
    ['读完甲', 100, 60, true],
    ['未读甲', 0, 50, true],
    ['读完乙', 100, 40, false],
    ['在读甲', 13, 30, true],
    ['在读乙', 21, 20, true],
    ['未读乙', 0, 10, false],
    ['在读乙', 95, 70, false],
  ].map(([name, pc, last, ready], i) => ({
    name, pc, last, ready, key: 'book' + i, device: i === 6 ? 'b' : 'a',
    author: '作者', size: 128, edition: 'local://' + name, chapter: '第三章',
  }))
  const names = () => page.locator('.grid strong').allTextContents()
  await emit('state', {...state, rows:books})
  assert.deepEqual(await names(), ['读完甲','未读甲','在读乙','读完乙','未读乙'])
  assert.equal(await page.locator('.hero .headline').textContent(),'在读甲')
  books[4].last = 85
  await emit('state', {...state, rows:books})
  assert.deepEqual(await names(), ['读完甲','未读甲','在读甲','读完乙','未读乙'])
  assert.equal(await page.locator('.hero .headline').textContent(),'在读乙')
})

test('系统栏下延伸背景和遮罩，导航、面板和多选按钮避开安全区', async (t) => {
  const {page, emit, click} = await setup(t,400,true)
  await page.emulateMedia({reducedMotion:'reduce'})
  await emit('insets',{top:48,bottom:24})
  const box = (selector) => page.locator(selector).first().boundingBox()
  const bottom = async (selector) => {const r = await box(selector); return r.y+r.height}
  assert.equal((await box('.app')).y,0)
  assert.equal(await bottom('.app'),844)
  assert.equal((await box('.library .line')).y,48)
  assert.equal(await bottom('.nav-wrap'),844-24-16)
  await click('devices')
  assert.equal((await box('.dim')).y,0)
  assert.equal(await bottom('.dim'),844)
  assert.equal(await bottom('.panel'),844)
  assert.ok(await bottom('.panel .content') <= 844-24)
  await emit('back')
  await longPressBook(page)
  assert.ok(await bottom('.pickFoot button')<=844-24)
  await click('endPick')
  await emit('insets',{top:24,bottom:0})
  await page.setViewportSize({width:400,height:540})
  assert.equal((await box('.library .line')).y,24)
  assert.equal(await bottom('.nav-wrap'),540-24)
  await click('read:1')
  assert.ok((await box('.panel')).y >= 24)
})

function largeShelf(extra = {}) {
  return {
    ...state,
    rows: Array.from({ length: 1000 }, (_, i) => ({
      ...state.rows[2],
      name: '藏书' + i,
      key: 'v' + i,
      edition: 'local://v' + i,
      ready: false,
      last: 5000 - i,
      ...extra,
    })),
  }
}

test('千本书架逐帧快滑、反向和跳底无缺行，旋转和返回保留阅读位置', async (t) => {
  const { page, emit, click } = await setup(t)
  const library = largeShelf({ ready: true })
  await emit('insets', { top: 48, bottom: 24 })
  await emit('state', library)
  assert.equal(await page.locator('.hero .headline').textContent(), '藏书0')
  const keptVirtualId = await page.evaluate(() => {
    const el = document.querySelector('.grid .book')
    window.keptVirtualCard = el
    return el?.dataset.book
  })
  await click('devices')
  await click('filter:1')
  assert.equal(
    await page.evaluate((id) => document.querySelector(`.grid .book[data-book="${id}"]`) === window.keptVirtualCard, keptVirtualId),
    true,
  )
  await click('devices')
  await click('filter:0')
  assert.equal(
    await page.evaluate((id) => document.querySelector(`.grid .book[data-book="${id}"]`) === window.keptVirtualCard, keptVirtualId),
    true,
  )
  const stats = await page.evaluate(async () => {
    const main = document.querySelector('.app main')
    const grid = main.querySelector('.grid')
    const height = main.scrollHeight
    const gap = parseFloat(getComputedStyle(grid).rowGap)
    const step = grid.querySelector('.book').getBoundingClientRect().height + gap
    const frame = () => new Promise(requestAnimationFrame)
    const keep = grid.querySelectorAll('button')[6]
    let peak = 0
    const path = [
      0,
      step,
      ...Array.from({ length: 40 }, (_, i) => i * 430),
      height,
      height / 3,
      height * 0.95,
      ...Array.from({ length: 40 }, (_, i) => height - i * 630),
      0,
      height,
    ]
    await frame()
    for (const y of path) {
      main.scrollTop = y
      await frame()
      const cards = [...grid.querySelectorAll('button')]
      if (main.scrollHeight !== height) throw Error('书架高度跳变')
      if (y === step && !keep.isConnected) throw Error('相邻滚动重复创建书卡')
      peak = Math.max(peak, cards.length)
      const visible = cards.filter((card) => {
        const box = card.getBoundingClientRect()
        return box.top < main.clientHeight && box.bottom > 0
      })
      const top = grid.getBoundingClientRect().top
      const start = Math.max(0, Math.floor(-top / step))
      const end = Math.min(333, Math.ceil((main.clientHeight - top) / step))
      for (let i = start; i < end; i++) {
        const rowY = top + i * step
        if (rowY + step - gap <= 1 || rowY >= main.clientHeight - 1) continue
        for (let j = 3 * i + 1; j < Math.min(3 * i + 4, 1000); j++) {
          const card = visible.find((b) => b.querySelector('strong').textContent === '藏书' + j)
          if (!card || Math.abs(card.getBoundingClientRect().top - rowY) > 1)
            throw Error(
              '可见书卡缺失或偏移 ' +
                JSON.stringify({ j, y, rowY, step, actual: card?.getBoundingClientRect().top }),
            )
        }
      }
    }
    return { peak, last: [...grid.querySelectorAll('.book strong')].at(-1).textContent }
  })
  assert.ok(stats.peak < 60)
  assert.equal(stats.last, '藏书999')
  const anchor = () =>
    page.evaluate(() => {
      const main = document.querySelector('.app main')
      const card = [...main.querySelectorAll('.book')].find((b) => b.getBoundingClientRect().bottom > 0)
      return [main.scrollTop, card?.querySelector('strong').textContent]
    })
  await page.evaluate(() => (document.querySelector('.app main').scrollTop = 31850))
  await page.evaluate(() => new Promise(requestAnimationFrame))
  const saved = await anchor()
  assert.ok(saved[1])
  await emit('state', library)
  assert.deepEqual(await anchor(), saved)
  await page.setViewportSize({ width: 844, height: 390 })
  await page.waitForFunction(() => document.querySelector('.app .shelfRow').childElementCount > 3)
  const first = Number((await anchor())[1].slice(2))
  assert.ok(Math.abs(first - Number(saved[1].slice(2))) < 6)
})

test('虚拟书架在全量数据中搜索和全选，屏外选择随书卡恢复', async (t) => {
  const { page, emit, click, searchFor } = await setup(t, 320, true)
  await emit('state', largeShelf())
  await click('find')
  await searchFor('藏书999', 1)
  assert.deepEqual(await page.locator('.grid strong').allTextContents(), ['藏书999'])
  await searchFor('', 1000)
  assert.equal(await page.locator('.num').textContent(), '1000 本')
  await emit('back')
  await longPressBook(page)
  await click('pickAll')
  assert.match(await page.locator('.pickFoot').textContent(), /已选 1000 本/)
  const scroll = async (y) =>
    page.evaluate(async (y) => {
      document.querySelector('.app main').scrollTop = y
      await new Promise(requestAnimationFrame)
    }, y)
  await scroll(1e6)
  const last = page.locator('.book').last()
  assert.equal(await last.locator('strong').textContent(), '藏书999')
  assert.equal(await last.locator('.checked').count(), 1)
  await last.tap()
  assert.match(await page.locator('.pickFoot').textContent(), /已选 999 本/)
  await scroll(0)
  await scroll(1e6)
  assert.equal(await last.locator('.checked').count(), 0)
})

test('换封时保留离线旧图，按文件名去重，大卡片和网格同步换图', async t => {
  const { page, emit, last } = await setup(t)
  await page.route('https://shelf.invalid/cover?*', route => route.fulfill({
    contentType: 'image/svg+xml', body: '<svg xmlns="http://www.w3.org/2000/svg" width="8" height="10"/>',
  }))
  const shelf = (live, coverSource, coverFile) => emit('state', {
    ...state, devices: state.devices.map(d => ({ ...d, live })),
    rows: state.rows.map(r => r.key === 'k1' ? { ...r, cover: true, hasCover: true, coverSource, coverFile } : r),
  })
  const images = page.locator('[data-book="2"] .cover img')
  const sources = () => images.evaluateAll(nodes => nodes.map(el => el.getAttribute('src')))
  const count = () => page.evaluate(() => requests.filter(r => r.op === 'cover').length)
  await shelf(false, '', 'A.png')
  await page.waitForTimeout(220)
  assert.equal(await count(), 0)
  assert.deepEqual(await sources(), ['/cover?k=k1'])
  await shelf(true, '', 'A.png')
  await page.waitForFunction(() => requests.some(r => r.op === 'cover'))
  assert.deepEqual(await last('cover'), { op: 'cover', key: 'k1', coverFile: 'A.png' })
  await shelf(true, '', 'B.png')
  await emit('cover', { key: 'k1', ok: true, coverFile: 'A.png' })
  await page.waitForFunction(() => requests.some(r => r.coverFile === 'B.png'))
  assert.deepEqual(await sources(), ['/cover?k=k1'])
  await emit('cover', { key: 'k1', ok: true, coverFile: 'B.png' })
  const updated = ['/cover?k=k1&v=B.png']
  assert.deepEqual(await sources(), updated)
  await shelf(true, 'B.png', 'B.png')
  // Releasing a long press suppresses the synthetic click for 175 ms.
  await page.waitForTimeout(200)
  assert.equal(await count(), 2)
  await shelf(true, 'B.png', 'C.png')
  await page.waitForFunction(() => requests.some(r => r.coverFile === 'C.png'))
  await emit('cover', { key: 'k1', ok: false, coverFile: 'C.png' })
  assert.deepEqual(await sources(), updated)
  assert.equal(await count(), 3)
})

test('快滑不补取途经封面，过期回调不串书，返回时仍懒加载本地封面', async (t) => {
  const { page, emit, last } = await setup(t)
  await page.route('https://shelf.invalid/cover?*', (route) =>
    route.fulfill({
      contentType: 'image/svg+xml',
      body: '<svg xmlns="http://www.w3.org/2000/svg" width="8" height="10"/>',
    }),
  )
  await emit('state', largeShelf({ hasCover: true }))
  await page.waitForFunction(() => requests.some((r) => r.op === 'cover'))
  const first = await last('cover')
  assert.equal(first.key, 'v0')
  const count = await page.evaluate(async (key) => {
    const main = document.querySelector('.app main')
    for (let i = 1; i <= 18; i++) {
      main.scrollTop = i * 1250
      await new Promise(requestAnimationFrame)
      if (i === 2) shelfEvent('cover', { key, ok: true })
    }
    main.scrollTop = main.scrollHeight
    await new Promise(requestAnimationFrame)
    return requests.filter((r) => r.op === 'cover').length
  }, first.key)
  assert.equal(count, 1)
  assert.equal(await page.locator('.grid img').count(), 0)
  await page.waitForFunction(() => requests.filter((r) => r.op === 'cover').length === 2)
  const next = await last('cover')
  const target = page.locator('.book').filter({ hasText: '藏书' + next.key.slice(1) })
  const box = await target.boundingBox()
  assert.ok(box.y + box.height > 0 && box.y < 844)
  await page.evaluate(() => (document.querySelector('.app main').scrollTop = 0))
  const img = page.locator('.grid img[src]')
  assert.equal(await img.getAttribute('src'), '/cover?k=' + first.key)
  assert.equal(await img.getAttribute('loading'), 'lazy')
})

test('本地封面快滑时保留书名，停稳后只加载附近图片', async (t) => {
  const { page, emit } = await setup(t)
  const files = []
  await page.route('https://shelf.invalid/cover?*', (route) => {
    files.push(new URL(route.request().url()).searchParams.get('k'))
    return route.fulfill({
      contentType: 'image/svg+xml',
      body: '<svg xmlns="http://www.w3.org/2000/svg" width="12" height="18"/>',
    })
  })
  await emit('state', largeShelf({ cover: true, ready: true }))
  await page.waitForFunction(() => document.querySelector('.grid img')?.naturalWidth)
  const result = await page.evaluate(async () => {
    const main = document.querySelector('.app main')
    for (let i = 1; i <= 50; i++) {
      main.scrollTop = i * 625
      await new Promise(requestAnimationFrame)
    }
    const cards = [...main.querySelectorAll('.book')]
    return (
      cards.length > 0 &&
      cards.every((b) => {
        const cover = b.querySelector('.cover')
        return (
          cover.dataset.title === b.querySelector('strong').textContent &&
          cover.querySelector('img[data-src]:not([src])') &&
          cover.clientHeight > 0
        )
      })
    )
  })
  assert.equal(result, true)
  await page.waitForFunction(() =>
    [...document.querySelectorAll('.grid img')].every((img) => img.naturalWidth > 0),
  )
  assert.ok(files.length < 100)
  assert.ok(files.every((key) => Number(key.slice(1)) < 40 || Number(key.slice(1)) > 380))
})

test('书架计数包含符合筛选的继续阅读大卡，同版、搜索和多选都只计一次', async t => {
  const { page, emit, click, searchFor } = await setup(t)
  const check = async (total, tiles) => {
    assert.equal(await page.locator('.shelfhead .num').textContent(), total + ' 本')
    assert.equal(await page.locator('.grid .book').count(), tiles)
  }
  // 两台设备都有《沿河慢行》，合并后它只在大卡上显示。
  await check(8, 7)
  await click('devices')
  await click('filter:1')
  await check(6, 5)
  await click('devices')
  await click('filter:2')
  await check(3, 3)
  await click('devices')
  await click('filter:0')
  await click('find')
  await searchFor('沿河', 1)
  await check(1, 1)
  await emit('back')
  await longPressBook(page, '.grid [data-book="3"]')
  await check(8, 8)
  await click('endPick')
  await emit('state', { ...state, rows: [state.rows[1]] })
  await check(1, 0)
  assert.match(await page.locator('.gridEmpty').textContent(), /当前阅读的书已显示在上方/)
  await click('devices')
  await click('filter:2')
  await check(0, 0)
})

test('继续阅读只在大卡显示，不重复出现在书架网格，各自使用实际封面位置', async t => {
  const { page, emit, last } = await setup(t)
  const coverBox = selector => page.locator(selector + ' .cover').evaluate(el => {
    const b = el.getBoundingClientRect()
    return { l: b.left / innerWidth, r: b.right / innerWidth, t: b.top / innerHeight, b: b.bottom / innerHeight }
  })
  await page.evaluate(() => Promise.all(document.getAnimations()
    .filter(a => Number.isFinite(a.effect.getComputedTiming().endTime)).map(a => a.finished.catch(() => {}))))
  assert.equal(await page.locator('.grid .book[data-book="2"]').count(), 0)
  const hero = await coverBox('.hero')
  await page.locator('.hero .cta').tap()
  assert.deepEqual(await last('open'), { op: 'open', key: 'k1', cover: hero })
  await emit('state', state)
  const tile = '.grid .book[data-book="3"]'
  const grid = await coverBox(tile)
  assert.notDeepEqual(hero, grid)
  await page.locator(tile).tap()
  assert.deepEqual(await last('open'), { op: 'open', key: 'k2', cover: grid })
})

test('长按单本已缓存书打开详情，只从原设备更新缓存', async t => {
  const { page, emit, last, click } = await setup(t)
  await longPressBook(page, '.grid .book[data-book="3"]')
  await click('source:3')
  await click('renew:3')
  assert.deepEqual(await last('renew'), { op: 'renew', key:'k2' })
  await emit('result', { op:'renew', key:'k2' })
  await emit('back')
  await click('endPick')
  assert.equal(await page.locator('.app.picking').count(), 0)
  assert.equal(await last('clean'), undefined)
})

test('双入口底栏居中，封面按下不缩放，进度在作者行', async t => {
  const { page, click } = await setup(t, 400)
  await page.waitForTimeout(320)
  const dock = await page.locator('.nav-wrap').boundingBox()
  assert.equal(dock.width, 176)
  assert.equal(dock.x, 112)
  assert.equal(await page.locator('.bookFace > :not(.cover, .finished-mark)').count(), 0)
  assert.equal(await page.locator('.bookFace .finished-mark').count(), 1)
  const ribbon = page.locator('.book[data-book="5"] .finished-mark > span')
  assert.equal(await ribbon.innerText(), '已读完')
  const angle = await ribbon.evaluate(el => {
    const m = new DOMMatrix(getComputedStyle(el).transform)
    return Math.atan2(m.b, m.a) * 180 / Math.PI
  })
  assert.ok(Math.abs(angle - 45) < 0.1)
  assert.doesNotMatch((await page.locator('.book .meta').allTextContents()).join(''), /未读|已读完|100%/)
  assert.deepEqual(await page.locator('.book .readingPct').allTextContents(), ['17%', '33%'])
  assert.equal(await page.locator('.book .author').count(), 7)
  assert.equal(await page.locator('.filters, [data-act^="tab:"]').count(), 0)
  assert.equal(await page.locator('.shelfhead .deviceFilter').count(), 1)
  assert.equal(await page.locator('.book.uncached').count(), 5)
  const tile = page.locator('.book .cover').first()
  const bounds = await tile.boundingBox()
  assert.ok(Math.abs(bounds.width * 1.5 - bounds.height) < 1)
  const hero = page.locator('.hero')
  const start = await hero.boundingBox()
  await page.mouse.move(start.x + 34, start.y + 36)
  await page.mouse.down()
  await page.waitForTimeout(175)
  assert.deepEqual(await hero.boundingBox(), start)
  await page.mouse.move(2, 2)
  await page.mouse.up()
  assert.equal(await page.locator('.bar-normal button').count(), 0)
  assert.equal(await page.locator('.dlmini').count(), 0)
  await longPressBook(page)
  assert.ok(await page.locator('.bookFace .checkcircle').count() > 0)
  assert.equal(await page.locator('.bookFace .finished-mark').count(), 0)
})

test('搜索平滑展开并同步设备筛选，支持清空与筛选范围重置', async (t) => {
  const { page, click, searchFor } = await setup(t)
  await page.evaluate(() => { window.keptCard = document.querySelector('.grid .book[data-book="3"]') })
  await click('devices')
  await click('filter:1')
  assert.equal(await page.evaluate(() => document.querySelector('.grid .book[data-book="3"]') === window.keptCard), true)
  await click('devices')
  await click('filter:0')
  assert.equal(await page.evaluate(() => document.querySelector('.grid .book[data-book="3"]') === window.keptCard), true)
  await click('find')
  assert.equal(await page.locator('.app.is-searching').count(), 1)
  await page.locator('.hero-ghost').waitFor({ state: 'detached' })
  assert.equal(await page.locator('.hero-inner .hero').isHidden(), true)
  await searchFor('沿河', 1)
  assert.equal(await page.locator('.search-clear.show').count(), 1)
  assert.equal(await page.locator('.grid .book').count(), 1)
  await page.locator('.bar-search input').fill('三体')
  await page.locator('.grid strong').filter({ hasText: /^三体$/ }).waitFor()
  await click('devices')
  await click('filter:2')
  assert.equal(await page.locator('.deviceFilter').textContent(), 'KPW5')
  assert.match(await page.locator('.gridEmpty').textContent(), /当前仅在「KPW5」中搜索/)
  await click('resetSearchFilter')
  assert.equal(await page.locator('.grid .book').count(), 1)
  await click('clearFind')
  assert.equal(await page.locator('.bar-search input').inputValue(), '')
  assert.equal(await page.locator('.search-clear.show').count(), 0)
  await click('cancel')
  assert.equal(await page.locator('.app.is-searching').count(), 0)
  assert.equal(await page.locator('.grid .book[data-book="2"]').count(), 0)
})

test('书架只有大卡时给出提示，切书返回后旧大卡排在书架首位', async (t) => {
  const { page, emit, click } = await setup(t)
  const solo = {
    ...state,
    rows: [
      { ...state.rows[1], last: 100, ready: true, pc: 26 },
      { ...state.rows[2], last: 90, ready: true, pc: 17 },
    ],
  }
  await emit('state', { ...solo, rows: [solo.rows[0]] })
  assert.equal(await page.locator('.grid .book').count(), 0)
  assert.match(await page.locator('.gridEmpty').textContent(), /当前阅读的书已显示在上方/)
  await emit('state', solo)
  assert.equal(await page.locator('.hero .headline').textContent(), '沿河慢行')
  await page.locator('.grid .book').first().tap()
  await emit('stop')
  await emit('state', {
    ...solo,
    rows: [
      solo.rows[0],
      { ...solo.rows[1], last: 110, pc: 20 },
    ],
  })
  assert.equal(await page.locator('.hero .headline').textContent(), '三体')
  assert.equal(await page.locator('.grid .book strong').first().textContent(), '沿河慢行')
})

test('阅读页移除 WebDAV 入口与文案，仅保留 Kindle 直连下载与清理提示', async t => {
  const { page, click, emit } = await setup(t)
  assert.equal(await page.locator('.dlmini, .davPage, [data-act="manage"]').count(), 0)
  assert.equal(await page.locator('.bar-normal button').count(), 0)
  await emit('state', allOnline)
  await click('read:1')
  const sheetText = await page.locator('.panel.show').textContent()
  assert.doesNotMatch(sheetText, /WebDAV|云端/)
  assert.match(sheetText, /下载来源KPW5/)
  await emit('back')
  await longPressBook(page, '.grid .book[data-book="3"]')
  await click('review:clean')
  const cleanText = await page.locator('.panel.show').textContent()
  assert.doesNotMatch(cleanText, /WebDAV|云端/)
  assert.match(cleanText, /阅读记录和 Kindle 上的原书都会保留/)
})

test('阅读页下拉刷新同步为 6 款无胶囊小 Kindle 轮换轻晃与绿屏对勾，顶栏固定', async t => {
  const { page, emit, last } = await setup(t)
  const topBefore = await page.locator('.topbar-wrap').boundingBox()
  const cdp = await page.context().newCDPSession(page)
  const send = (type, touchPoints) => cdp.send('Input.dispatchTouchEvent', { type, touchPoints })
  try {
    await send('touchStart', [{ x: 180, y: 260 }])
    await send('touchMove', [{ x: 180, y: 310 }])
    await page.waitForFunction(() => document.querySelector('.pullSlot')?.classList.contains('is-wobbling'))
    const initialVariant = await page.locator('.pullKindleSvg').getAttribute('data-variant')
    assert.equal(initialVariant, 'kt6-matcha')
    assert.equal(await page.locator('.pullText').textContent(), '下拉同步')
    assert.equal((await page.locator('.topbar-wrap').boundingBox()).y, topBefore.y)
    await send('touchMove', [{ x: 180, y: 440 }])
    await page.waitForFunction(() => document.querySelector('.pullSlot')?.classList.contains('is-ready'))
    assert.equal(await page.locator('.pullText').textContent(), '松手同步')
    await page.waitForTimeout(420)
    const cycledVariant = await page.locator('.pullKindleSvg').getAttribute('data-variant')
    assert.notEqual(cycledVariant, initialVariant)
    await send('touchEnd', [])
    await page.waitForFunction(() => document.querySelector('.pullSlot')?.classList.contains('running'))
    assert.equal(await page.locator('.pullText').textContent(), '正在同步')
    assert.ok(await last('refresh'))
    await emit('result', { op: 'refresh', manual: true })
    await page.waitForFunction(() => document.querySelector('.pullSlot')?.classList.contains('done'), { timeout: 2000 })
    assert.equal(await page.locator('.pullText').textContent(), '已同步')
    assert.equal(await page.locator('.pullKindleSvg rect[fill="var(--green)"]').count(), 1)
    await page.waitForFunction(() => !document.querySelector('.pullSlot')?.classList.contains('done'), { timeout: 2500 })
    assert.equal(await page.locator('.pullText').textContent(), '下拉同步')
    assert.equal((await page.locator('.topbar-wrap').boundingBox()).y, topBefore.y)
  } finally {
    await cdp.detach()
  }
})

test('无任务隐藏队列，显示进度和失败原因，重试后清空并保留启动选项', async t => {
  const { page, emit, click, last } = await setup(t, 390, true)
  assert.equal(await page.locator('.taskLink').isHidden(), true)
  await emit('init', { reading: true, startup: 2, options: { jobs: ['k5', 'k6'] } })
  await emit('resumeQueue')
  await click('tasks')
  await emit('progress', { key: 'k5', value: 60 })
  assert.equal(await page.locator('.q-pct').textContent(), '60%')
  await emit('result', { op: 'fetch', key: 'k5', error: '超时了' })
  assert.equal(await page.locator('.q-err').textContent(), '超时了')
  assert.equal((await last('fetch')).key, 'k6')
  await click('retry:6')
  await emit('result', { op: 'fetch', key: 'k6', cached: { ready: true } })
  assert.equal((await last('fetch')).key, 'k5')
  await click('clearJobs')
  assert.ok(await last('abort'))
  assert.deepEqual((await last('prefs')).options.jobs, [])
  assert.equal((await last('prefs')).startup, 2)
  assert.equal(await page.locator('.taskLink').isHidden(), true)
  assert.equal(await page.locator('.panel.show').count(), 0)
})
