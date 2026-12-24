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
    { device: 'b', label: 'KPW5', live: false, profile: 'cloud' },
  ],
  profiles: [{ id: 'cloud', url: 'https://dav.example.org/', user: 'reader', dir: 'legado/books' }],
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
      cloud: i === 0,
      dirty: i === 1,
      groups: ['g1'],
    }),
  ),
}
async function longPressBook(page, selector = '.grid .book') {
  const tile = page.locator(selector).first()
  await tile.scrollIntoViewIfNeeded()
  const box = await tile.boundingBox()
  await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2)
  await page.mouse.down()
  await page.locator('.pickFoot').waitFor()
  await page.mouse.up()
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
      .locator('[data-act="' + action + '"]')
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
  return { page, emit, click, last, snap }
}

test('旧版 WebView 的阅读导航与原生触区对齐，动画不可用也能切页和打开书籍', async t => {
  const { page, emit, click, last } = await setup(t, 360, false, true)
  assert.equal((await last('tab')).reading, true)
  assert.equal(await page.locator('.app').evaluate(el => el.offsetHeight), 844)
  const cover = await page.locator('.grid .book .cover').first().boundingBox()
  assert.ok(Math.abs(cover.height - cover.width * 1.5) < 1)
  await emit('back')
  assert.equal((await last('tab')).reading, false)
  await emit('insets', { top: 24, bottom: 48 })
  const nav = await page.locator('.nav-wrap').boundingBox()
  assert.ok(Math.abs(nav.x + nav.width / 2 - 180) < 1)
  assert.equal(nav.y, 844 - 48 - 77)
  await page.touchscreen.tap(225, 844 - 48 - 44)
  assert.equal((await last('tab')).reading, true)
  await click('read:1')
  await page.locator('.panel.show').waitFor()
  await emit('result', { op: 'fetch', key: 'k0', cached: { ready: true } })
  await page.waitForFunction(() => requests.some(r => r.op === 'open'))
  assert.equal((await last('open')).key, 'k0')
  assert.ok(await page.locator('.panel').isHidden())
})

test('已关联的 WebDAV 直接展示简洁表单，编辑时保留同步选项且解除需二次确认', async (t) => {
  const { page, click, emit, last, snap } = await setup(t, 400)
  const profile = { ...state.profiles[0], dual: true, url: 'https://dav.example.org/dav' }
  await emit('state', { ...state, devices: [{ ...state.devices[0], label: 'Kindle 2024 青春版', profile: profile.id }], profiles: [profile] })
  await click('manage')
  await click('section:sync')
  await click('webdav')
  const sub = page.locator('.panel .page-sub')
  assert.equal(await sub.locator('[name=url]').inputValue(), profile.url)
  assert.equal(await sub.locator('[name=dual]').isChecked(), true)
  assert.equal(await sub.locator('[name=password]').inputValue(), '')
  assert.equal(await sub.locator('[name=password]').getAttribute('placeholder'), '留空沿用旧密码')
  await snap('dav-linked')
  await sub.locator('[name=dual]').uncheck()
  await click('unlink')
  assert.equal(await sub.locator('[data-act="remove"]').isVisible(), true)
  await emit('back')
  assert.equal(await sub.locator('[data-act="remove"]').count(), 0)
  assert.equal(await sub.locator('[name=dual]').isChecked(), true)
  assert.equal(await last('configure'), undefined)
  assert.equal(await last('import'), undefined)
})

test('WebDAV 小屏深色模式下离线禁用导入，返回不请求 Kindle', async (t) => {
  const { page, click, emit, last, snap } = await setup(t, 320, true)
  await emit('state', { ...state, devices: [state.devices[0], { ...state.devices[1], label: 'Kindle 测试设备'.repeat(4) }] })
  await click('manage')
  await click('section:sync')
  await click('webdav')
  await click('davFor:1')
  const sub = page.locator('.panel .page-sub')
  assert.equal(await sub.locator('[name=dual]').isChecked(), false)
  assert.equal(await sub.locator('[data-act=import]').isDisabled(), true)
  await snap('dav-dark')
  assert.ok(await sub.evaluate(el => el.scrollWidth <= el.clientWidth))
  await emit('back')
  assert.equal(await sub.locator('[data-act="davFor:1"]').count(), 1)
  assert.equal(await last('import'), undefined)
})

test('WebDAV import, validation, shared library and back', async (t) => {
  const { page, click, emit, last, snap } = await setup(t)
  await snap('shelf-live')
  assert.equal(await page.locator('.grid .book').count(), 7)
  assert.equal(await page.locator('.hero').getAttribute('data-book'), '2')
  assert.equal(await page.locator('img').count(), 0)
  await click('manage')
  await snap('shelf-manage')
  await click('section:sync')
  await click('webdav')
  await click('davFor:0')
  await snap('shelf-import')
  await click('import')
  const msg = await last('import')
  assert.equal(msg.device, 'a')
  await emit('result', {
    ...msg,
    config: { url: 'https://dav.example.org/', user: 'first', dir: 'legado/books' },
  })
  await snap('shelf-form')
  const dual = page.locator('.page-sub input[name=dual]')
  assert.equal(await dual.isChecked(), false)
  await dual.check()
  assert.equal(await page.locator('.page-sub input[name=password]').inputValue(), '')
  await page.locator('.page-sub input[name=password]').fill('testing')
  await click('verify')
  const cmd = await last('configure')
  assert.equal(cmd.password, 'testing')
  assert.equal(cmd.dual, true)
  assert.equal(cmd.dir, 'legado/books')
  await emit('result', { ticket: cmd.ticket, op: 'configure', error: '请检查账号' })
  assert.equal(await page.locator('.page-sub .error').first().textContent(), '请检查账号')
  await click('reuse:0')
  const reuse = await last('configure')
  assert.equal(reuse.profile, 'cloud')
  assert.equal(reuse.password, undefined)
  await emit('result', reuse)
  assert.equal(await page.locator('.library').count(), 1)
  assert.equal((await last('prefs'))?.password, undefined)
})

test('cloud download opens only while requested, no duplicate cache job', async (t) => {
  const { page, click, emit, last } = await setup(t)
  await click('read:1')
  assert.deepEqual(await last('fetch'), { op: 'fetch', key: 'k0', cloud: true })
  await emit('progress', { key: 'k0', value: 41 })
  assert.equal(await page.locator('.panel [data-pct]').textContent(), '41%')
  await emit('state', { ...state, rows: state.rows.map((r, i) => (i ? r : { ...r, ready: true })) })
  await emit('result', { op: 'fetch', key: 'k0' })
  await page.waitForFunction(() => requests.some(r => r.op === 'open'))
  assert.equal((await last('open')).key, 'k0')
  assert.deepEqual((await last('prefs')).options.jobs, [])
  assert.equal((await last('prefs')).startup, 0)
})

test('下载后从原书架封面展开，截取的返回背景不含弹窗和遮罩', async t => {
  const { page, click, emit, last } = await setup(t)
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
  await page.locator('.panel').waitFor({ state: 'visible' })
  await page.evaluate(() => Promise.all(document.querySelector('.panel').getAnimations().map(a => a.finished)))
  const top = await tile.evaluate(el => el.getBoundingClientRect().top / innerHeight)
  await emit('result', { op: 'fetch', key: 'k0', cached: { ready: true } })
  await page.waitForFunction(() => framesAtOpen.length)
  assert.deepEqual(await page.evaluate(() => framesAtOpen), [['hidden', 'hidden']])
  assert.equal((await last('open')).cover.t, top)
  assert.equal(await page.locator('.dlmini .ring-svg.show').count(), 0)
  await emit('stop')
  await emit('state', { ...state, rows: state.rows.map(r => r.key === 'k0' ? { ...r, ready: true } : r) })
  assert.equal(await page.locator('.hero').getAttribute('data-book'), '1')
  assert.equal(await page.locator('.grid .book[data-book="1"]').count(), 0)
  assert.equal(await page.locator('.panel.show, .dim.show').count(), 0)
})

test('下载弹窗正在收起时返回或切后台，待打开的阅读页失效', async t => {
  const { page, click, emit, last } = await setup(t)
  for (const event of ['back', 'stop']) {
    await emit('state', state)
    await click('read:1')
    await page.evaluate(event => {
      shelfEvent('result', { op: 'fetch', key: 'k0', cached: { ready: true } })
      shelfEvent(event)
    }, event)
    await page.waitForTimeout(420)
    assert.equal(await last('open'), undefined)
    assert.equal(await page.locator('.library').count(), 1)
  }
})

test('protected cache, batch, pause, strategy and offline waiting', async (t) => {
  const { page, click, emit, last, snap } = await setup(t, 320, true)
  await snap('shelf-dark')
  await click('read:4')
  await click('queue:4')
  assert.equal(await last('fetch'), undefined)
  await click('manage')
  await click('section:cache')
  await click('clean')
  await click('selectClean')
  assert.equal(await page.locator('[data-act="purgePick:2"]').first().isDisabled(), true)
  await click('purge')
  assert.deepEqual((await last('clean')).keys, ['k2', 'k4'])
  await click('plans')
  await click('plan:4')
  await click('savePlan')
  assert.equal((await last('prefs')).options.group, '随笔')
  await click('pause')
  assert.equal((await last('prefs')).options.paused, true)
  await emit('stop')
  await page.locator('.soft-close').tap()
  await longPressBook(page)
  await click('pickAll')
  await click('review')
  await click('commit')
  assert.ok((await last('prefs')).options.jobs.length >= 4)
})

test('search, devices, interrupted form, reduced motion', async (t) => {
  const { page, click, emit, last } = await setup(t, 430)
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await click('find')
  await page.locator('.bar-search input').fill('沿河')
  assert.equal(await page.locator('.book').count(), 1)
  await emit('back')
  await click('devices')
  await click('filter:2')
  assert.equal(await page.locator('.book').count(), 3)
  await click('manage')
  await click('section:sync')
  await click('webdav')
  await click('davFor:0')
  await click('import')
  const request = await last('import')
  await emit('back')
  await emit('result', { ...request, config: { url: 'https://example.org/' } })
  assert.equal(await page.locator('.page-sub input[name="url"]').count(), 0)
})

test('dismissed download never launches reader, cancel advances queue, retry after error', async (t) => {
  const { click, emit, last } = await setup(t)
  await click('read:1')
  await click('close')
  await emit('result', { op: 'fetch', key: 'k0', cached: { ready: true } })
  assert.equal(await last('open'), undefined)
  await longPressBook(page)
  await click('pickAll')
  await click('review')
  await click('commit')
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
  await click('manage')
  await click('section:cache')
  const fetches = () => page.evaluate(() => requests.filter((r) => r.op === 'fetch').map((r) => r.key))
  await emit('resumeQueue')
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
  await click('manage')
  await click('section:cache')
  await emit('resumeQueue')
  await click('drop:6')
  await emit('stop')
  await emit('resumeQueue')
  await emit('result', { op: 'fetch', key: 'k5', error: '网络连接异常', pauseQueue: true })
  assert.equal((await last('prefs')).options.paused, false)
  await emit('result', { op: 'fetch', key: 'k6', cached: { ready: true } })
  assert.equal((await last('fetch')).key, 'k8')
})

test('grip drag closes once, manage sheet dismisses smoothly', async (t) => {
  const { page, click } = await setup(t)
  await click('manage')
  await click('section:cache')
  await click('plans')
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

test('最近阅读先在读、再未读、最后读完，合并同版本后按实际显示的书排序', async (t) => {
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
  assert.deepEqual(await names(), ['在读乙','未读甲','未读乙','读完甲','读完乙'])
  assert.equal(await page.locator('.hero .headline').textContent(),'在读甲')
  await click('sort')
  await click('order:2')
  assert.deepEqual(await names(), ['读完甲','读完乙','在读乙','未读甲','未读乙'])
  await click('sort')
  await click('order:0')
  books[4].last = 85
  await emit('state', {...state, rows:books})
  assert.deepEqual(await names(), ['在读甲','未读甲','未读乙','读完甲','读完乙'])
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
  assert.equal(await bottom('.nav-wrap'),844-24-12)
  await click('sort')
  assert.equal((await box('.dim')).y,0)
  assert.equal(await bottom('.dim'),844)
  assert.equal(await bottom('.panel'),844)
  assert.ok(await bottom('.panel .content') <= 844-24)
  await click('close')
  await longPressBook(page)
  assert.ok(await bottom('.pickFoot button')<=844-24)
  await click('endPick')
  await emit('insets',{top:24,bottom:0})
  await page.setViewportSize({width:400,height:540})
  assert.equal((await box('.library .line')).y,24)
  assert.equal(await bottom('.nav-wrap'),528)
  await click('manage')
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
  await page.evaluate(() => document.querySelector('.app [data-act="manage"]').click())
  await emit('back')
  assert.deepEqual(await anchor(), saved)
  await page.setViewportSize({ width: 844, height: 390 })
  await page.waitForFunction(() => document.querySelector('.app .shelfRow').childElementCount > 3)
  const first = Number((await anchor())[1].slice(2))
  assert.ok(Math.abs(first - Number(saved[1].slice(2))) < 6)
})

test('虚拟书架在全量数据中搜索和全选，屏外选择随书卡恢复', async (t) => {
  const { page, emit, click } = await setup(t, 320, true)
  await emit('state', largeShelf())
  await click('find')
  await page.locator('.bar-search input').fill('藏书999')
  assert.deepEqual(await page.locator('.grid strong').allTextContents(), ['藏书999'])
  await page.locator('.bar-search input').fill('')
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
  const { page, emit, click } = await setup(t)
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
  await page.locator('.bar-search input').fill('沿河')
  await check(1, 1)
  await emit('back')
  await longPressBook(page, '.hero')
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

test('手动更新只针对原设备，移除本地字体需要确认', async t => {
  const { page, emit, last, click } = await setup(t)
  await emit('state', { ...state, fonts: [{ name:'demo.ttf', displayName:'示例字体', size: 3145728 }] })
  await longPressBook(page, '.grid .book[data-book="3"]')
  await click('source:3')
  await click('renew:3')
  assert.deepEqual(await last('renew'), { op: 'renew', key:'k2' })
  await emit('result', { op:'renew', key:'k2' })
  await emit('back')
  await click('endPick')
  await click('manage')
  assert.equal(await page.locator('#m-cache-summary').textContent(), '9.6 MB')
  await click('section:cache')
  assert.deepEqual(await page.locator('#m-cache > .row-item > .flex').allTextContents(),
    ['书籍缓存', '字体缓存', '自动缓存'])
  assert.equal(await page.locator('#mFontsVal').textContent(), '1 款 · 3.0 MB')
  await click('fonts')
  await click('font:0')
  assert.equal(await last('removeFont'), undefined)
  await click('removeFont:0')
  assert.deepEqual(await last('removeFont'), { op:'removeFont', name:'demo.ttf' })
})

test('双入口底栏居中，封面按下不缩放，来源状态在作者行', async t => {
  const { page, click } = await setup(t, 400)
  await page.waitForTimeout(320)
  const dock = await page.locator('.nav-wrap').boundingBox()
  assert.equal(dock.width, 208)
  assert.equal(dock.x, 96)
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
  assert.deepEqual(await page.locator('.book .readingPct').allTextContents(), ['33%', '17%'])
  assert.equal(await page.locator('.book .author').count(), 7)
  assert.equal(await page.locator('.filters, [data-act^="tab:"]').count(), 0)
  assert.equal(await page.locator('.shelfhead .deviceFilter').count(), 1)
  assert.ok(await page.locator('.book .meta .availability').count() > 0)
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
  assert.equal(await page.locator('.bar-normal button').count(), 2)
  await click('manage')
  assert.equal(await page.locator('.page-root h2').textContent(), '阅读管理')
  await page.locator('.soft-close').tap()
  await longPressBook(page)
  assert.ok(await page.locator('.bookFace .checkcircle').count() > 0)
  assert.equal(await page.locator('.bookFace .finished-mark').count(), 0)
})

test('搜索平滑展开并同步筛选排序，支持清空与筛选范围重置', async (t) => {
  const { page, click } = await setup(t)
  await page.evaluate(() => { window.keptCard = document.querySelector('.grid .book[data-book="3"]') })
  await click('devices')
  await click('filter:1')
  assert.equal(await page.evaluate(() => document.querySelector('.grid .book[data-book="3"]') === window.keptCard), true)
  await click('devices')
  await click('filter:0')
  assert.equal(await page.evaluate(() => document.querySelector('.grid .book[data-book="3"]') === window.keptCard), true)
  await click('find')
  assert.equal(await page.locator('.app.is-searching').count(), 1)
  assert.equal(await page.locator('.hero-inner .hero').count(), 1)
  await page.locator('.bar-search input').fill('沿河')
  assert.equal(await page.locator('.search-clear.show').count(), 1)
  assert.equal(await page.locator('.grid .book').count(), 1)
  await page.locator('.bar-search input').fill('三体')
  await click('devices')
  await click('filter:2')
  assert.equal(await page.locator('.deviceFilter').textContent(), 'KPW5')
  assert.match(await page.locator('.gridEmpty').textContent(), /当前仅在「KPW5」中搜索/)
  await click('sort')
  await click('order:1')
  assert.match(await page.locator('[data-act="sort"]').textContent(), /书名排序/)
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

test('阅读管理只移动弹窗，书架保持原位，低频选项默认收起', async t => {
  const { page, emit, click } = await setup(t)
  const sheet = page.locator('.panel')
  const bounds = () => page.locator('.hero').boundingBox()
  const color = selector => page.locator(selector).evaluate(el => getComputedStyle(el).backgroundColor)
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await emit('state', { ...state, devices: [state.devices[0]], rows: [state.rows[1]] })
  assert.equal(await page.locator('.deviceFilter').isHidden(), true)
  assert.equal(await page.locator('.shelfhead [data-act="pick"]').count(), 0)
  assert.equal(await color('.library'), 'rgb(255, 255, 255)')
  await page.locator('.app').evaluate(el => Promise.all(el.getAnimations().map(a => a.finished)))
  const start = await bounds()
  await click('manage')
  assert.equal(await color('.panel'), 'rgb(255, 255, 255)')
  assert.deepEqual(await sheet.locator('.section-label').allTextContents(), ['缓存', '同步'])
  assert.equal(await sheet.locator('.section-options:visible').count(), 0)
  assert.equal(await sheet.locator('#m-cache-summary').textContent(), '2.2 MB')
  assert.equal(await sheet.locator('#m-sync-summary').textContent(), '1 本待同步')
  await click('section:cache')
  assert.doesNotMatch(await sheet.innerText(), /批量缓存/)
  assert.equal(await sheet.locator('#mBookCount').textContent(), '1 本 · 2.2 MB')
  assert.equal(await sheet.locator('#m-cache').isVisible(), true)
  assert.equal(await sheet.locator('[data-act="fonts"]').isHidden(), true)
  await click('section:sync')
  assert.equal(await sheet.locator('#m-sync').isVisible(), true)
  assert.equal(await sheet.locator('.section-options:visible').count(), 1)
  await click('section:sync')
  assert.equal(await sheet.locator('.section-options:visible').count(), 0)
  assert.deepEqual(await bounds(), start)
  await emit('back')
  assert.equal(await sheet.isHidden(), true)
  await page.emulateMedia({ colorScheme: 'dark', reducedMotion: 'no-preference' })
  await click('manage')
  await sheet.evaluate(el => Promise.all(el.getAnimations().map(a => a.finished)))
  assert.equal(await color('.library'), 'rgb(11, 12, 14)')
  assert.equal(await color('.panel'), 'rgb(18, 20, 24)')
  assert.equal(await sheet.locator('.section-options:visible').count(), 0)
  assert.deepEqual(await bounds(), start)
})

test('阅读管理底板：无任务自动隐形、进度环与重试清空、清理切换及横向推页', async (t) => {
  const { page, emit, click, last } = await setup(t, 390, true)
  await emit('state', { ...state, rows: state.rows.map(r => ({ ...r, dirty: false })) })
  await click('manage')
  assert.equal(await page.locator('#mQueue').evaluate(el => el.hidden), true)
  assert.equal(await page.locator('[data-act="pending"]').evaluate(el => el.hidden), true)
  const panelBox = await page.locator('.panel').boundingBox()
  assert.ok(panelBox.height < 480, 'idle manage panel should hug content, got ' + panelBox.height)
  assert.equal(await page.locator('[data-act^="launch:"], #mSegRail').count(), 0)
  await click('section:cache')
  await click('clean')
  assert.equal(await page.locator('.stack-stage.has-sub').count(), 1)
  await click('finished')
  assert.equal(await page.locator('[data-act="finished"]').evaluate(el => el.classList.contains('on')), true)
  await click('finished')
  assert.equal(await page.locator('[data-act="finished"]').evaluate(el => el.classList.contains('on')), false)
  assert.equal(await page.locator('[data-act="purge"]').isDisabled(), true)
  await emit('back')
  assert.equal(await page.locator('.stack-stage.has-sub').count(), 0)
  await page.locator('.soft-close').tap()
  await emit('init', { reading: true, startup: 2, options: { jobs: ['k5', 'k6'] } })
  await emit('resumeQueue')
  await emit('progress', { key: 'k5', value: 60 })
  assert.equal(await page.locator('.dlmini .ring-svg.show').count(), 1)
  await emit('result', { op: 'fetch', key: 'k5', error: '超时了' })
  assert.equal(await page.locator('.dlmini .ring-dot.show').count(), 1)
  await click('manage')
  assert.equal(await page.locator('#m-cache-summary').textContent(), '1 本失败')
  await click('section:cache')
  assert.equal(await page.locator('#mQueue').isVisible(), true)
  assert.equal(await page.locator('.q-err').textContent(), '超时了')
  assert.equal(await page.locator('[data-act="retry:6"]').isVisible(), true)
  await click('clearJobs')
  assert.deepEqual((await last('prefs')).options.jobs, [])
  assert.equal((await last('prefs')).startup, 2)
  assert.equal(await page.locator('#mQueue').evaluate(el => el.hidden), true)
})

test('待同步推页显示具体原因，编辑 WebDAV 可显隐密码并留空保留', async (t) => {
  const { page, emit, click, last } = await setup(t)
  const profile = { ...state.profiles[0], dual: true, url: 'https://dav.example.org/dav' }
  await emit('state', {
    ...state,
    devices: [{ ...state.devices[0], profile: profile.id }],
    profiles: [profile],
    rows: state.rows.map((r, i) => (i === 1 ? { ...r, dirty: true, dirtyLabel: '进度与划线笔记待同步' } : r)),
  })
  await click('manage')
  await click('section:sync')
  assert.equal(await page.locator('[data-act="pending"]').isVisible(), true)
  await click('pending')
  assert.match(await page.locator('.page-sub').textContent(), /进度与划线笔记待同步/)
  await emit('back')
  assert.equal(await page.locator('.stack-stage.has-sub').count(), 0)
  await click('webdav')
  const pwd = page.locator('.page-sub input[name="password"]')
  assert.equal(await pwd.getAttribute('type'), 'password')
  assert.equal(await pwd.getAttribute('placeholder'), '留空沿用旧密码')
  await click('togglePwd')
  assert.equal(await pwd.getAttribute('type'), 'text')
  await click('verify')
  const cmd = await last('configure')
  assert.equal(cmd.editProfile, profile.id)
  assert.equal(cmd.password, '')
})
