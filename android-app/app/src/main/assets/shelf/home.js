const icons = {
  book: 'M3 4Q8 3 12 6Q16 3 21 4V19Q16 18 12 21Q8 18 3 19Z M12 6V21 M16 3V1',
  toc: 'M8 5h13M8 12h13M8 19h13M3 5h.7M3 12h.7M3 19h.7',
  progress: 'M12 3a9 9 0 1 1-6.36 2.64M12 3v9l5 3',
  sun: 'M12 7a5 5 0 1 1-.01 0M12 2v2m0 16v2M2 12h2m16 0h2M5 5l1.5 1.5m11 11L19 19M5 19l1.5-1.5m11-11L19 5',
  type: 'M2 19 8.5 4 15 19M4 14h9M15 7h7m-3.5 0v12',
  mark: 'M6 4q0-1 1-1h10q1 0 1 1v17l-6-4-6 4Z',
  gear: 'M10 2h4l.7 2.4 2 .9 2.4-1 2.3 3.4-1.7 2.1v4.4l1.7 2.1-2.3 3.4-2.4-1-2 .9L14 22h-4l-.7-2.4-2-.9-2.4 1-2.3-3.4 1.7-2.1V9.8L2.6 7.7l2.3-3.4 2.4 1 2-.9ZM12 8.5a3.5 3.5 0 1 0 .01 0',
  left: 'm15 5-7 7 7 7',
  right: 'm9 5 7 7-7 7',
  down: 'm6 9 6 6 6-6',
  done: 'm4 12 5 5L20 6',
  reset: 'M4 11a8 8 0 1 1 1.5 6M4 5v6h6',
  focus: 'M8 3H4v4M16 3h4v4M4 17v4h4M20 17v4h-4',
  grid: 'M3 3h5v18H3zM10 3h4v18h-4zM16 3h5v18h-5z',
  search: 'M10.5 3.5a7 7 0 1 1-.01 0M16 16l5 5',
  sync: 'M4 10a8 8 0 0 1 15-2l1 2m0-5v5h-5M20 14a8 8 0 0 1-15 2l-1-2m0 5v-5h5',
  slider: 'M3 7h5m4 0h9M3 17h11m4 0h3M10 5a2 2 0 1 0 .01 0M16 15a2 2 0 1 0 .01 0',
  pen: 'M4 17 17 4l3 3L7 20H4ZM14 7l3 3M12 20h9',
  note: 'M19 13v6q0 2-2 2H5q-2 0-2-2V7q0-2 2-2h6M9 12l9-9 3 3-9 9-4 1z',
  copy: 'M9 8h12v13H9zM5 16H3V3h12v2',
  spark: 'M11 3Q11 12 2 12Q11 12 11 21Q11 12 20 12Q11 12 11 3ZM19 2v6M16 5h6',
  close: 'M6 6l12 12M6 18 18 6',
  moon: 'M20 15A9 9 0 0 1 9 3a9 9 0 1 0 11 12Z',
}
const icon = (k) => '<svg aria-hidden="true" class="i" viewBox="0 0 24 24"><path d="' + icons[k] + '"/></svg>'
Object.assign(icons, {
  device:
    'M5 2.5h14q1.6 0 1.6 1.8v15.4q0 1.8-1.6 1.8H5q-1.6 0-1.6-1.8V4.3Q3.4 2.5 5 2.5ZM7 6h10v10H7zm4 13h2',
  layers: 'm2 7 10-5 10 5-10 5ZM2 12l10 5 10-5M2 17l10 5 10-5',
  plus: 'M12 4v16M4 12h16',
  sort: 'M3 6h12M3 11h9M3 16h6M18 5v15m-4-4 4 4 4-4',
  phone: 'M7 2h10q1 0 1 2v16q0 2-1 2H7q-1 0-1-2V4q0-2 1-2ZM11 19h2',
  list: 'M4 5h16M4 12h16M4 19h16',
  info: 'M12 2a10 10 0 1 0 .01 0M12 11v6m0-10v.3',
  battery: 'M3 6h16v12H3zM22 10v4M6 9h9v6H6z',
  signal: 'M3 8Q12 0 21 8M6 12q6-6 12 0M9 16q3-3 6 0M12 20h.01',
  more: 'M4 11a1 1 0 1 0 .01 0M12 11a1 1 0 1 0 .01 0M20 11a1 1 0 1 0 .01 0',
})
let seed = 127
const rand = () => (seed = (seed * 16807) % 2147483647) / 2147483647,
  rep = (n, f) => Array.from({ length: n }, (_, i) => f(i)).join(''),
  c = (x, y, r, col, op = 1) =>
    '<circle cx="' + x + '" cy="' + y + '" r="' + r + '" fill="' + col + '" opacity="' + op + '"/>',
  path = (d, col) => '<path d="' + d + '" fill="' + col + '"/>',
  stroke = (d, col, w = 1) =>
    '<path d="' + d + '" fill="none" stroke="' + col + '" stroke-width="' + w + '"/>'
function mountains(k) {
  let id = 'fog' + k,
    ink = '#325a51',
    s =
      '<svg class="art" viewBox="0 0 360 178" preserveAspectRatio="none"><defs><linearGradient id="' +
      id +
      '" x2="0" y2="1"><stop stop-color="' +
      ink +
      '"/><stop offset="1" stop-color="' +
      ink +
      '" stop-opacity="0"/></linearGradient></defs>'
  s += c(324, 59, 12, '#c95a3c', 0.74)
  function ridge(ys, op, base, trees) {
    let d = 'M0 ' + base,
      forest = ''
    for (let x = 0; x <= 360; x += 1.5) {
      let u = (x / 360) * (ys.length - 1),
        i = u | 0,
        f = u - i,
        y =
          ys[i] + ((ys[i + 1] ?? ys[i]) - ys[i]) * (f * f * (3 - 2 * f)) + Math.sin(x / 5) * 1.6 + rand() * 2
      d += 'L' + x + ' ' + y.toFixed(1)
      if (trees && rand() > 0.22 && y < base - 7) {
        let h = 2 + rand() * 9
        forest += 'M' + x + ' ' + y.toFixed(1) + 'l1 -' + h.toFixed(1) + ' 1 ' + h.toFixed(1)
      }
    }
    s +=
      '<g opacity="' +
      op +
      '">' +
      path(d + 'L360 ' + base + 'Z', 'url(#' + id + ')') +
      path(forest, ink) +
      '</g>'
  }
  ridge([104, 100, 116, 122, 124, 125, 123, 119, 110, 93, 77, 84, 58, 68, 44], 0.27, 139, false)
  ridge([77, 88, 107, 117, 128, 132, 138, 123, 122, 112, 96, 86, 90, 68], 0.35, 147, false)
  ridge([100, 116, 119, 135, 142, 151, 152, 154, 145, 141, 135, 122, 110, 97, 90], 0.43, 166, true)
  s += stroke(
    rep(39, () => 'M' + ((rand() * 360) | 0) + ' ' + ((141 + rand() * 36) | 0) + 'h' + ((rand() * 32) | 0)),
    '#385e5130',
    0.65,
  )
  // Keep the hull inside the channel. Paint the near bank last so
  // ripples never run across its trees.
  const hero = k === 'hero'
  s +=
    '<g transform="translate(' + (hero ? '278 151) scale(.8)' : '192 151)') + '">' +
    stroke('M-19 4h35M-10 6h14m4 0h13M-4 8h12', '#36594d55', .8) +
    path('M-13 0Q1 2 15 0L10 3H-9ZM0-2L0-22Q-7-14-8-3ZM2-2V-17L8-2Z', '#334d43') +
    '</g>'
  ridge(hero
    ? [146, 154, 160, 163, 170, 176, 181, 176, 173, 170, 173, 175, 171, 153, 127]
    : [146, 154, 160, 163, 170, 176, 181, 176, 173, 169, 163, 145, 133, 122, 112], .6, 187, true)
  return s + '</svg>'
}
const heroArt = mountains('hero')
const btn = (act, ic, txt = '', cls = 'mini', label = txt) =>
  '<button data-act="' +
  act +
  '" class="' +
  cls +
  '" aria-label="' +
  label +
  '">' +
  (ic ? icon(ic) : '') +
  txt +
  '</button>'
const opt = (act, ic, label, value = '', kind = '', sub = '') =>
  '<button class="opt ' +
  kind +
  '" data-act="' +
  act +
  '">' +
  (ic ? icon(ic) : '') +
  '<span>' +
  label +
  (sub ? '<span class="sub">' + sub + '</span>' : '') +
  '</span>' +
  (value ? '<small>' + value + '</small>' : '') +
  (kind === 'checked' ? icon('done') : kind === 'choice' ? '' : icon('right')) +
  '</button>'
const navButtons =
  '<button class="nav-btn" data-act="home"><svg class="nav-icon" viewBox="0 0 24 24" aria-hidden="true"><g class="nav-outline"><rect x="5" y="2" width="14" height="20" rx="3"/><line class="nav-line" x1="10" y1="18" x2="14" y2="18"/></g></svg><span>设备</span></button><button class="nav-btn" data-act="library"><svg class="nav-icon" viewBox="0 0 24 24" aria-hidden="true"><g class="nav-outline"><path d="M2 5.5A2.5 2.5 0 0 1 4.5 3H10a2 2 0 0 1 2 2v15.5a1.5 1.5 0 0 0-1.5-1.5H4.5A2.5 2.5 0 0 1 2 16.5Z"/><path class="nav-leaf" d="M22 5.5A2.5 2.5 0 0 0 19.5 3H14a2 2 0 0 0-2 2v15.5a1.5 1.5 0 0 1 1.5-1.5h6a2.5 2.5 0 0 0 2.5-2.5Z"/></g></svg><span>阅读</span></button>'
Object.assign(icons, {
  tray: 'M4 14v4a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-4M12 3v12m-5-5 5 5 5-5',
  funnel: 'M3 5h18l-7 8v6l-4 2v-8Z',
  checkBox: 'M4 10V5q0-1 2-1h6M20 12v6q0 2-2 2H6q-2 0-2-2v-4m4-4 4 4L21 4',
  trash: 'M3 6h18m-12 0V3h6v3M5 6l1 15h12l1-15M10 10v7m4-7v7',
  disk: 'M3 14l3-9h12l3 9v5H3zm0 0h18m-4 2.5h.1',
  auto: 'M20 8a9 9 0 0 0-16-1l-1 2m0-5v5h5m-4 7a9 9 0 0 0 16 1l1-2m0 5v-5h-5',
  pause: 'M9 5v14m6-14v14',
  resume: 'M6 4v16l13-8z',
  home: 'M3 10.5 12 3l9 7.5V20a1 1 0 0 1-1 1h-5v-6H9v6H4a1 1 0 0 1-1-1Z',
})
const navReducedMotion = window.matchMedia('(prefers-reduced-motion: reduce)')
const navAnimations = []
function stopNavMotion() {
  for (const animation of navAnimations) animation.cancel()
  navAnimations.length = 0
}
navReducedMotion.addEventListener?.('change', stopNavMotion)

function playNavIcon(idx) {
  stopNavMotion()
  const icon = root.querySelector('.nav-btn.active .nav-icon')
  if (navReducedMotion.matches || !icon?.animate || document.hidden) return
  function run(selector, frames, duration, delay) {
    icon.querySelectorAll(selector).forEach((part, i) => {
      navAnimations.push(
        part.animate(frames, {
          duration,
          delay: delay + i * 60,
          easing: 'cubic-bezier(.32,.08,.18,1)',
        }),
      )
    })
  }
  if (idx === 0) {
    run(
      '.nav-leaf',
      [
        { transform: 'scaleX(1)' },
        { transform: 'scaleX(.2) skewY(-16deg)', offset: 0.24 },
        { transform: 'scaleX(-.95) skewY(2deg)', offset: 0.5 },
        { transform: 'scaleX(-.95)', opacity: 0, offset: 0.59 },
        { transform: 'scaleX(.26)', opacity: 0.5, offset: 0.6 },
        { transform: 'scaleX(1)', opacity: 1 },
      ],
      545,
      40,
    )
  } else if (idx === 3) {
    run(
      '.nav-line',
      [
        { transform: 'scaleX(.05)', opacity: 0 },
        { transform: 'none', opacity: 1 },
      ],
      310,
      60,
    )
  }
}

const root = document.body,
  q = (s) => document.querySelector(s),
  app = q('.app'),
  panel = q('.panel'),
  dock = q('.nav-wrap')
// Old WebViews store .inert as a plain property. Keep the attribute used by
// CSS and the delegated click guard in sync with the layer state.
const nativeInert = 'inert' in HTMLElement.prototype
function setInert(el, value) {
  el.inert = value
  if (!nativeInert) {
    if (value) el.setAttribute('inert', '')
    else el.removeAttribute('inert')
  }
}
setInert(panel, true)
const esc = (v) =>
  String(v ?? '').replace(
    /[&<>"']/g,
    (k) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[k],
  )
const send = (op, args = {}) => ShelfHost.send(JSON.stringify({ op, ...args }))
const options = { jobs: [], paused: false }
let nativeHold = false, reviewMode = ''
let startup = 0,
  reading = false,
  search = false,
  beforeSearchY = 0,
  searchFrame = 0,
  searchIndex = null,
  query = '',
  filter = '',
  choosing = false
let renewing = '',
  readingOrder = null,
  devices = [],
  rows = [],
  map = new Map(),
  indices = new Map(),
  byIndex = new Map(),
  serial = 0
let active = '',
  autoOpen = '',
  failed = new Map(),
  progress = 0,
  refreshing = false,
  selected = new Set(),
  beforePickY = 0
let detail = '',
  pinnedHeroKey = null,
  ticket = 0,
  timeout,
  screen = '',
  openPending = false
q('.nav-bar').innerHTML = navButtons
const darkScheme = matchMedia('(prefers-color-scheme:dark)')
const syncTheme = () => { document.documentElement.dataset.theme = darkScheme.matches ? 'dark' : 'light' }
syncTheme()
darkScheme.addEventListener?.('change', syncTheme)
const save = () => send('prefs', { startup, options })
const device = (r) => devices.find((d) => d.device === r.device)
const label = (r) => esc(device(r)?.label || 'Kindle')
const mb = (bytes) => (bytes / 1048576).toFixed(1)
const total = (list) => mb(list.reduce((n, r) => n + r.size, 0))
const pc = (r) => (r.pc === 100 ? '已读完' : r.pc ? r.pc + '%' : '未读')
const kindle = r => Boolean(device(r)?.live && !r.localOnly)
const canClean = r => r.ready && !protectedCopy(r)
const canCache = r => !r.ready && !queued(r)
const eligiblePick = r => canClean(r) || canCache(r)
const lockReason = r => r.dirty ? '阅读记录待同步，暂不可删缓存' : r.localOnly ? '仅本机有原书，暂不可删缓存' : '已加入缓存队列'
const jobs = () => options.jobs.map((k) => map.get(k)).filter(Boolean)
const protectedCopy = (r) => r.dirty || r.localOnly
const edition = (r) => (r.edition ? r.edition + '|' + r.size : r.key)
const queued = (r) => options.jobs.includes(r.key)

function toast(text) {
  const n = q('.notice')
  n.textContent = text
  n.classList.add('show')
  clearTimeout(timeout)
  timeout = setTimeout(() => n.classList.remove('show'), 2500)
}
function motion(el, frames, duration = 240) {
  if (!navReducedMotion.matches && el?.animate)
    return el.animate(frames, { duration, easing: 'cubic-bezier(.21,.72,.22,1)' })
}
function syncLayers() {
  setInert(app, !reading || !panel.inert)
  setInert(dock, !panel.inert)
  dock.classList.toggle('hidden', search || choosing)
}
let heightMotion
function sheet(html, name = '', update = false) {
  if (!update) ticket++
  const old = q('.content'),
    wasOpen = panel.classList.contains('show'),
    before = panel.getBoundingClientRect().height
  const next = document.createElement('div')
  next.className = 'content'
  next.innerHTML = html
  const scroll = old.scrollTop
  heightMotion?.cancel()
  if (wasOpen && !update) {
    const ghost = old.cloneNode(true)
    ghost.classList.remove('content')
    ghost.classList.add('leaving')
    ghost.querySelectorAll('input').forEach((n) => {
      n.value = ''
      n.removeAttribute('value')
    })
    ghost.querySelectorAll('[data-act]').forEach((n) => n.removeAttribute('data-act'))
    setInert(ghost, true)
    Object.assign(ghost.style, { position: 'absolute', top: '36px', right: 0, bottom: 0, left: 0, pointerEvents: 'none' })
    panel.append(ghost)
    ghost.scrollTop = scroll
    const a = motion(ghost, [{ opacity: 1 }, { opacity: 0 }], 135)
    if (a) a.onfinish = () => ghost.remove()
    else ghost.remove()
  }
  old.replaceWith(next)
  if (update) next.scrollTop = scroll
  screen = name
  detail = ''
  autoOpen = ''
  setInert(panel, false)
  syncLayers()
  panel.classList.add('show')
  q('.dim').classList.add('show')
  if (wasOpen) {
    let after = panel.offsetHeight
    if (Math.abs(after - before) > 2)
      heightMotion = motion(panel, [{ height: before + 'px' }, { height: after + 'px' }], 265)
    if (!update)
      motion(
        next,
        [
          { opacity: 0, transform: 'translateY(6px)' },
          { opacity: 0, offset: 0.22 },
          { opacity: 1, transform: 'none' },
        ],
        245,
      )
  }
}
function close() {
  if (panel.inert) return
  document.activeElement?.blur()
  ticket++
  screen = detail = autoOpen = ''
  if (drag) {
    drag = null
    panel.style.transition = panel.style.transform = ''
  }
  setInert(panel, true)
  syncLayers()
  panel.classList.remove('show')
  q('.dim').classList.remove('show')
  panel.querySelectorAll('input').forEach((n) => (n.value = ''))
  nextCover()
}
function tab(next, init = false) {
  reading = next
  root.classList.toggle('reading', next)
  setInert(app, !next)
  document.querySelectorAll('.nav-btn').forEach((b, i) => {
    const selected = i === Number(next)
    b.classList.toggle('active', selected)
    b.setAttribute('aria-current', selected ? 'page' : 'false')
  })
  if (!init) send('tab', { reading: next })
  if (next && !app.firstChild) render()
  if (next) nextCover()
  // SVG animation support varies. It must never block the native tab switch.
  if (!init) {
    try {
      playNavIcon(next ? 0 : 3)
    } catch {
      stopNavMotion()
    }
  }
}
// Keep showing cached art while a visible, changed cover waits behind book transfers.
const needsCover = r => r?.hasCover && (!r.cover || (r.coverFile && r.coverFile !== r.coverSource))
let pendingCover = '',
  coverIdle
const seenCovers = new Map(),
  visibleBooks = new Set()
const visibleObserver = new IntersectionObserver((changes) => {
  for (const change of changes) {
    const book = change.target
    if (change.isIntersecting && app.contains(book)) visibleBooks.add(book)
    else visibleBooks.delete(book)
  }
  nextCover()
})
function deferCovers() {
  clearTimeout(coverIdle)
  coverIdle = setTimeout(() => {
    coverIdle = 0
    nextCover()
  }, 120)
}
function nextCover() {
  if (
    coverIdle ||
    openPending ||
    pendingCover ||
    active ||
    refreshing ||
    !reading ||
    !panel.inert ||
    document.hidden
  )
    return
  for (const book of visibleBooks) {
    const r = byIndex.get(+book.dataset.book)
    if (!needsCover(r) || !device(r)?.live) continue
    const coverFile = r.coverFile || ''
    if (seenCovers.get(r.key) === coverFile) continue
    seenCovers.set(r.key, coverFile)
    pendingCover = r.key
    send('cover', { key: r.key, coverFile })
    return
  }
}
function coverDone(data) {
  if (pendingCover === data.key) pendingCover = ''
  const r = map.get(data.key)
  if (data.ok && r && (data.coverFile || '') === (r.coverFile || '')) {
    r.cover = true
    r.coverSource = data.coverFile
    app.querySelectorAll('[data-book="' + r.i + '"] .cover').forEach((n) => (n.outerHTML = cover(r)))
    const cached = cardCache.get(r.key)
    if (cached && cached.node.isConnected) cached.html = bookCard(r)
    else cardCache.delete(r.key)
  }
  nextCover()
}
function cover(r, deferImage = false) {
  if (r.cover)
    return (
      '<span class="cover" data-title="' +
      esc(r.name) +
      '"><img alt="" loading="lazy" decoding="' +
      (deferImage ? 'async' : 'sync') +
      '" ' +
      (deferImage ? 'data-src' : 'src') +
      '="/cover?k=' +
      encodeURIComponent(r.key) +
      (r.coverSource ? '&amp;v=' + encodeURIComponent(r.coverSource) : '') +
      '"></span>'
    )
  const hue = [161, 203, 17, 38, 221, 102, 345][
    Math.abs([...r.name].reduce((n, c) => (n * 31 + c.codePointAt(0)) | 0, 0)) % 7
  ]
  return (
    '<span class="cover fallback" style="--h:' +
    hue +
    '"><b>' +
    esc(r.name) +
    '</b><i></i><em>' +
    esc(r.author) +
    '</em></span>'
  )
}
const recentFirst = (a, b) => (b.last || 0) - (a.last || 0)
function heroBook() {
  if (choosing) return null
  if (pinnedHeroKey !== null) return pinnedHeroKey ? map.get(pinnedHeroKey) || null : null
  const eligible = (r) => r.ready && r.last && r.pc < 100 && (!filter || r.device === filter)
  return rows.find((r) => eligible(r) && r.pc > 0) || rows.find(eligible) || null
}
function feature() {
  const r = heroBook()
  if (!r) return ''
  return (
    '<button class="hero" data-book="' +
    r.i +
    '" data-act="read:' +
    r.i +
    '">' +
    heroArt +
    cover(r) +
    '<div class="info"><div class="headline">' +
    esc(r.name) +
    '</div><div class="by">' +
    esc(r.author || device(r)?.label) +
    '</div><div class="progress"><span>' +
    esc(r.chapter || '开篇') +
    '</span><i></i><b>' +
    r.pc +
    '%</b></div><div class="track"><em style="width:' +
    r.pc +
    '%"></em></div><div class="cta">继续阅读' +
    icon('right') +
    '</div></div></button>'
  )
}
function merged(all = false) {
  const list = new Map()
  const score = (r) => (r.ready ? 4 : queued(r) ? 3 : kindle(r) ? 1 : 0)
  for (const r of rows) {
    if (!all && filter && r.device !== filter) continue
    const k = edition(r),
      prev = list.get(k)
    if (!prev || score(prev) < score(r)) list.set(k, r)
  }
  return [...list.values()]
}
function sortedShelf() {
  return merged().sort((a, b) => Number(b.ready) - Number(a.ready) ||
    (readingOrder && (readingOrder.get(a.key) ?? Infinity) - (readingOrder.get(b.key) ?? Infinity)) ||
    recentFirst(a, b))
}
function bookList() {
  if (search) {
    // Reuse the current shelf order and normalized text across keystrokes.
    if (!searchIndex) searchIndex = sortedShelf().map(r => ({ r, text: (r.name + ' ' + r.author).toLowerCase() }))
    const term = query.trim().toLowerCase()
    return { list: searchIndex.filter(item => item.text.includes(term)).map(item => item.r), hero: null }
  }
  const hero = heroBook()
  const featured = hero && edition(hero)
  return { list: sortedShelf().filter(r => !hero || edition(r) !== featured), hero }
}
function shelf() {
  return (
    '<main class="library">' +
    '<div class="line topbar-wrap">' +
    '<div class="bar-normal">' +
    '<h1>阅读</h1>' +
    '</div>' +
    '<div class="bar-search">' +
    '<div class="search-pill">' +
    icon('search') +
    '<input type="search" enterkeyhint="search" aria-label="搜索书名或作者" placeholder="书名或作者">' +
    '<button type="button" class="search-clear" data-act="clearFind" aria-label="清空搜索">' +
    icon('close') +
    '</button></div>' +
    '<button type="button" class="text-btn" data-act="cancel">取消</button>' +
    '</div>' +
    '<div class="bar-pick pick-header">' +
    btn('endPick', '', '取消', 'cancel') +
    '<h3 class="selection-title">选择书籍</h3>' +
    btn('pickAll', '', '全选', 'cancel') +
    '</div>' +
    '</div>' +
    '<div class="pullStage">' +
    '<div class="pullSlot" aria-hidden="true"><span class="pullKindle"></span><span class="pullText">下拉同步</span></div>' +
    '<div class="pullContent">' +
    '<div class="hero-collapse"><div class="hero-inner"></div></div>' +
    '<div class="shelf-body">' +
    '<div class="row shelfhead"><h2 class="shelfHeading">' +
    (search ? '搜索结果' : '我的书架') +
    '</h2><small class="num"></small><span class="sp"></span>' +
    btn('find', 'search', '', 'naked-btn shelfSearch', '搜索书架') +
    btn('devices', 'funnel', '', 'deviceFilter', '按设备筛选') +
    btn('enterPick', '', '多选', 'text-btn shelfPickBtn', '多选书籍') +
    '</div>' +
    '<button class="taskLink" data-act="tasks" hidden></button><div class="grid"></div>' +
    '</div></div></div></main>' +
    '<div class="pickFoot" aria-hidden="true" inert></div>'
  )
}
function bookCard(r, deferImage = false) {
  const flag =
    choosing
      ? '<span class="checkcircle ' +
        (selected.has(r.key) ? 'checked' : '') +
        '">' +
        (selected.has(r.key) ? icon('done') : '') +
        '</span>'
      : !choosing && r.pc === 100
        ? '<span class="finished-mark"><span>已读完</span></span>'
        : ''
  const meta = choosing && (r.ready || queued(r))
    ? r.ready
      ? '已缓存'
      : '已加入队列'
    : active === r.key
      ? '<span data-pct>' + progress + '%</span>'
      : r.pc > 0 && r.pc < 100 ? r.pc + '%' : ''
  const locked = choosing && !eligiblePick(r)
  return (
    '<button class="book' + (r.ready ? '' : ' uncached') + (locked ? ' locked' : '') + '"' +
    (locked ? ' aria-disabled="true"' : '') +
    (r.ready ? '' : ' aria-label="' + esc(r.name) + '，未缓存"') +
    (choosing ? ' aria-pressed="' + selected.has(r.key) + '"' : '') +
    ' data-act="' +
    (choosing ? 'choose:' : 'read:') +
    r.i +
    '" data-book="' +
    r.i +
    '"><span class="bookFace">' +
    flag +
    cover(r, deferImage) +
    '</span><strong>' +
    esc(r.name) +
    '</strong><span class="meta"><span class="author">' +
    esc(r.author) +
    '</span>' +
    (meta ? '<span class="readingPct">' + meta + '</span>' : '') +
    (r.dirty ? '<i class="dirty" role="img" aria-label="待同步"></i>' : '') +
    '</span></button>'
  )
}

function observeBooks(container) {
  for (const book of container.querySelectorAll('[data-book]')) {
    const r = byIndex.get(+book.dataset.book)
    if (needsCover(r)) visibleObserver.observe(book)
  }
}

// Use the same CSS tracks and card dimensions as the non-virtual shelf. Measure
// only on layout changes; scrolling only needs scrollTop and cached geometry.
function virtualRows(main, grid, list, restoreY) {
  grid.classList.add('virtual')
  const probe = document.createElement('div')
  probe.className = 'gridProbe'
  probe.setAttribute('aria-hidden', 'true')
  probe.innerHTML = '<span class="cover"></span><strong>书</strong><span class="meta">0%</span>'
  grid.replaceChildren(probe)
  const mounted = new Map()
  let columns, step, offset, height, count, buffer, first, end, lastY, imageTimer

  // WebView's native lazy-load distance can exceed our whole buffer. Avoid
  // opening local cover files for rows that only flash by during a fling.
  function loadNearbyImages() {
    for (const img of grid.querySelectorAll('img[data-src]')) {
      img.decoding = 'sync'
      img.src = img.dataset.src
      img.removeAttribute('data-src')
      if (!choosing) {
        const book = img.closest('[data-book]')
        const r = book && byIndex.get(+book.dataset.book)
        if (r) cacheBookNode(r.key, bookCard(r, false), book)
      }
    }
  }

  function remove(index, row) {
    for (const book of row.children) {
      visibleObserver.unobserve(book)
      visibleBooks.delete(book)
    }
    row.remove()
    mounted.delete(index)
  }

  function paint() {
    const y = main.scrollTop - offset
    const fast = lastY != null && Math.abs(y - lastY) > step / 3
    lastY = y
    if (fast) {
      clearTimeout(imageTimer)
      imageTimer = setTimeout(loadNearbyImages, 80)
    }
    const from = Math.max(0, Math.floor(y / step) - buffer)
    const to = Math.min(count, Math.ceil((y + height) / step) + buffer)
    if (from === first && to === end) return
    first = from
    end = to
    // Keep overlapping cards and their decoded images. Mount before pruning,
    // in reading order, even when a fling jumps past the whole previous window.
    let previous = probe
    for (let i = first; i < end; i++) {
      let row = mounted.get(i)
      if (!row) {
        row = document.createElement('div')
        row.className = 'shelfRow'
        row.style.top = i * step + 'px'
        row.append(...list.slice(i * columns, (i + 1) * columns).map((r) => bookNode(r, fast)))
        previous.after(row)
        mounted.set(i, row)
        observeBooks(row)
      }
      previous = row
    }
    for (const [i, row] of mounted) {
      if (i < first || i >= end) remove(i, row)
    }
  }

  function measure() {
    const css = getComputedStyle(grid)
    const cols = css.gridTemplateColumns.split(' ').length
    const gap = parseFloat(css.rowGap)
    const pitch = probe.getBoundingClientRect().height + gap
    const top = Math.round(grid.getBoundingClientRect().top - main.getBoundingClientRect().top + main.scrollTop)
    const viewport = main.clientHeight
    if (!viewport || !pitch) return
    if (columns === cols && pitch === step && offset === top && height === viewport) return
    let y = columns ? main.scrollTop : restoreY
    if (columns && y >= offset) {
      const anchor = Math.floor((y - offset) / step) * columns
      y = top + Math.floor(anchor / cols) * pitch + ((y - offset) % step)
    }
    if (columns !== cols || step !== pitch) {
      for (const [i, row] of mounted) remove(i, row)
      first = end = undefined
    }
    columns = cols
    step = pitch
    offset = top
    height = viewport
    count = Math.ceil(list.length / columns)
    buffer = Math.ceil(height / step) + 1
    grid.style.height = count * step - gap + 'px'
    main.scrollTop = y
    lastY = undefined
    paint()
  }

  measure()
  const resize = new ResizeObserver(measure)
  resize.observe(probe)
  resize.observe(main)
  return {
    paint,
    dispose() {
      clearTimeout(imageTimer)
      resize.disconnect()
    },
  }
}

let releaseGrid,
  shelfList = []
const CARD_CACHE_LIMIT = 80
const cardCache = new Map()
const cardTpl = document.createElement('template')
function cacheBookNode(key, html, node) {
  cardCache.delete(key)
  cardCache.set(key, { html, node })
  if (cardCache.size <= CARD_CACHE_LIMIT) return
  for (const [k, v] of cardCache) {
    if (cardCache.size <= CARD_CACHE_LIMIT) break
    if (!v.node.isConnected) cardCache.delete(k)
  }
}
function bookNode(r, deferImage = false) {
  const html = bookCard(r, deferImage)
  if (choosing || deferImage) {
    cardTpl.innerHTML = html
    return cardTpl.content.firstElementChild
  }
  const hit = cardCache.get(r.key)
  if (hit && hit.html === html) {
    cardCache.delete(r.key)
    cardCache.set(r.key, hit)
    return hit.node
  }
  cardTpl.innerHTML = html
  const node = cardTpl.content.firstElementChild
  cacheBookNode(r.key, html, node)
  return node
}
function grid(y = app.querySelector('main').scrollTop) {
  releaseGrid?.()
  const main = app.querySelector('main')
  const container = main.querySelector('.grid')
  const { list, hero: featured } = bookList()
  shelfList = list
  if (choosing) {
    const visibleKeys = new Set(list.filter(eligiblePick).map(r => r.key))
    for (const key of selected) if (!visibleKeys.has(key)) selected.delete(key)
  }
  main.querySelector('.num').textContent = list.length + (featured ? 1 : 0) + ' 本'
  updateSelection()
  for (const k of cardCache.keys()) if (!map.has(k)) cardCache.delete(k)
  let virtual
  if (list.length > 36) {
    virtual = virtualRows(main, container, list, y)
  } else {
    container.classList.remove('virtual')
    container.style.height = ''
    if (list.length) {
      container.replaceChildren(...list.map((r) => bookNode(r)))
    } else {
      const term = query.toLowerCase().trim()
      const scope = search && devices.find((d) => d.device === filter)
      const allCount =
        scope
          ? merged(true).filter((r) => (r.name + ' ' + r.author).toLowerCase().includes(term)).length
          : 0
      container.innerHTML =
        '<div class="empty gridEmpty">' +
        icon('book') +
        '<br>' +
        (search
          ? scope
            ? '当前仅在「' + esc(scope.label) + '」中搜索'
            : '没有找到这本书'
          : featured
            ? '当前阅读的书已显示在上方'
            : rows.length
              ? '暂无符合条件的书籍'
              : devices.length
                ? '连接 Kindle 后可在这里浏览书架'
                : '先绑定一台 Kindle') +
        (scope
          ? btn('resetSearchFilter', '', allCount ? '查看全部 ' + allCount + ' 条结果' : '重置筛选', '')
          : !rows.length
            ? btn('home', '', '前往设备', '')
            : '') +
        '</div>'
    }
    main.scrollTop = y
    observeBooks(container)
  }
  const hero = main.querySelector('.hero')
  if (!search && hero && needsCover(byIndex.get(+hero.dataset.book))) visibleObserver.observe(hero)
  function onScroll() {
    virtual?.paint()
    deferCovers()
  }
  main.addEventListener('scroll', onScroll, { passive: true })
  releaseGrid = () => {
    main.removeEventListener('scroll', onScroll)
    virtual?.dispose()
    visibleObserver.disconnect()
    visibleObserver.takeRecords()
    visibleBooks.clear()
    clearTimeout(coverIdle)
    coverIdle = 0
    releaseGrid = null
    shelfList = []
  }
}

function updateSelection(refresh = false) {
  if (refresh) {
    for (const circle of app.querySelectorAll('.grid .checkcircle')) {
      const r = byIndex.get(+circle.closest('[data-book]').dataset.book)
      const checked = selected.has(r.key)
      if (circle.classList.contains('checked') === checked) continue
      circle.closest('[data-book]').setAttribute('aria-pressed', String(checked))
      circle.classList.toggle('checked', checked)
      circle.innerHTML = checked ? icon('done') : ''
    }
  }
  if (choosing) {
    const items = pickList()
    const cleanItems = items.filter(canClean)
    const cacheItems = items.filter(canCache)
    const choices = shelfList.filter(eligiblePick)
    const oneClean = items.length === 1 && cleanItems.length === 1 ? cleanItems[0] : null
    const foot = app.querySelector('.pickFoot')
    if (foot) {
      let meta = '可混选已缓存与未缓存'
      let acts =
        '<button class="solid destructive compact" data-act="review:clean" disabled>删缓存</button>' +
        '<button class="solid compact" data-act="review:cache" disabled>批量缓存</button>'
      if (cleanItems.length && cacheItems.length) {
        meta = '已缓存 ' + cleanItems.length + ' · 未缓存 ' + cacheItems.length
        acts =
          '<button class="solid destructive compact" data-act="review:clean">删缓存(' + cleanItems.length + ')</button>' +
          '<button class="solid compact" data-act="review:cache">缓存(' + cacheItems.length + ')</button>'
      } else if (cleanItems.length) {
        meta = total(cleanItems) + ' MB'
        acts =
          (oneClean ? btn('source:' + oneClean.i, '', '详情', 'text-btn') : '') +
          '<button class="solid destructive" data-act="review:clean">删除缓存</button>'
      } else if (cacheItems.length) {
        meta = total(cacheItems) + ' MB'
        acts = '<button class="solid" data-act="review:cache">批量缓存</button>'
      }
      foot.innerHTML =
        '<span class="pickStat">已选 ' + items.length + ' 本<small>' + meta + '</small></span>' +
        '<div class="pickActs">' + acts + '</div>'
    }
    const all = app.querySelector('[data-act="pickAll"]')
    if (all) {
      all.textContent = choices.length && choices.every(r => selected.has(r.key)) ? '取消全选' : '全选'
      all.setAttribute('aria-label', all.textContent)
      all.disabled = !choices.length
    }
    const title = app.querySelector('.selection-title')
    if (title) title.textContent = '选择书籍'
  }
}
function progressBar() {
  return (
    '<span class="tx"><span data-transfer style="--pc:' +
    progress +
    '%"></span><small data-pct>' +
    progress +
    '%</small></span>'
  )
}
// Only intercept a downward drag that starts at the top of the visible list.
const PULL_THRESHOLD = 66
const PULL_HOLD_Y = 64
const PULL_MAX_Y = 112
const PULL_EASE = '260ms cubic-bezier(0.22, 1, 0.36, 1)'
const PULL_KINDLE_VARIANTS = [
  {
    id: 'kt6-matcha',
    screen: { x: 6.8, y: 4.5, w: 10.4, h: 12.6, rx: 0.9 },
    check: 'M9.3 10.9l1.8 1.8 3.6-3.8',
    body: '<rect x="4.5" y="2.2" width="15" height="19.6" rx="2.6" fill="#8DAA7E" stroke="rgba(255,255,255,0.42)" stroke-width="0.7"/>' +
      '<rect x="6.8" y="4.5" width="10.4" height="12.6" rx="0.9" fill="#F4F2EC" stroke="#6B855D" stroke-width="0.5"/>' +
      '<path d="M8.6 7.8h6.8M8.6 10.4h5.6M8.6 13h4.2" stroke="#9AA396" stroke-width="1" stroke-linecap="round"/>' +
      '<rect x="10" y="18.9" width="4" height="1" rx="0.5" fill="rgba(34,48,28,0.42)"/>',
  },
  {
    id: 'oasis-champagne',
    screen: { x: 4.5, y: 5.5, w: 11.4, h: 13, rx: 0.9 },
    check: 'M7.5 12.1l1.9 1.9 3.8-4',
    body: '<rect x="2.4" y="3.5" width="19.2" height="17" rx="2.4" fill="#CBB899" stroke="rgba(255,255,255,0.48)" stroke-width="0.7"/>' +
      '<rect x="4.5" y="5.5" width="11.4" height="13" rx="0.9" fill="#F4F2EC" stroke="#A69476" stroke-width="0.45"/>' +
      '<path d="M6.4 9h7.6M6.4 11.7h6.4M6.4 14.4h5" stroke="#A8A193" stroke-width="1" stroke-linecap="round"/>' +
      '<rect x="18" y="8.2" width="1.6" height="3.1" rx="0.8" fill="#8C7A5C"/>' +
      '<rect x="18" y="12.7" width="1.6" height="3.1" rx="0.8" fill="#8C7A5C"/>',
  },
  {
    id: 'pw6-raspberry',
    screen: { x: 5.9, y: 3.9, w: 12.2, h: 14.2, rx: 1 },
    check: 'M9.2 11.1l1.9 1.9 3.8-4',
    body: '<rect x="4" y="2" width="16" height="20" rx="2.8" fill="#A3405E" stroke="rgba(255,255,255,0.34)" stroke-width="0.7"/>' +
      '<rect x="5.9" y="3.9" width="12.2" height="14.2" rx="1" fill="#F4F2EC"/>' +
      '<path d="M7.9 7.2h8.2M7.9 9.8h6.8M7.9 12.4h7.4M7.9 15h4.5" stroke="#A89BA0" stroke-width="1" stroke-linecap="round"/>' +
      '<rect x="10.2" y="19.6" width="3.6" height="0.95" rx="0.48" fill="rgba(255,235,240,0.62)"/>',
  },
  {
    id: 'scribe-jade',
    screen: { x: 5.6, y: 5.2, w: 9.8, h: 13.6, rx: 0.7 },
    check: 'M7.9 12.1l1.7 1.7 3.5-3.7',
    body: '<rect x="2.2" y="2.4" width="16.2" height="19.2" rx="2.4" fill="#53766B" stroke="rgba(255,255,255,0.36)" stroke-width="0.7"/>' +
      '<rect x="3.9" y="3.8" width="12.8" height="16.4" rx="1.2" fill="#F4F2EC"/>' +
      '<rect x="5.6" y="5.2" width="9.8" height="13.6" rx="0.7" fill="#EAE7DE" stroke="#CBC7BC" stroke-width="0.45"/>' +
      '<path d="M7.3 8.4h6.4M7.3 11h5.1M7.3 13.6h5.8" stroke="#9AA39F" stroke-width="0.95" stroke-linecap="round"/>' +
      '<rect x="19.8" y="3.5" width="2.1" height="14.5" rx="1" fill="#46685D" stroke="rgba(255,255,255,0.28)" stroke-width="0.5"/>' +
      '<path d="M19.8 18h2.1l-1.05 2.4z" fill="#E6E4DC"/>',
  },
  {
    id: 'kt7-alpine',
    screen: { x: 6.4, y: 4.1, w: 11.2, h: 13.6, rx: 1 },
    check: 'M9.3 11l1.8 1.8 3.6-3.8',
    body: '<rect x="4.5" y="2.2" width="15" height="19.6" rx="2.6" fill="#7496B6" stroke="rgba(255,255,255,0.44)" stroke-width="0.7"/>' +
      '<rect x="6.4" y="4.1" width="11.2" height="13.6" rx="1" fill="#F4F2EC"/>' +
      '<path d="M8.3 7.5h7.4M8.3 10.1h6.2M8.3 12.7h4.8" stroke="#96A4B2" stroke-width="1" stroke-linecap="round"/>' +
      '<rect x="8.3" y="15.3" width="7.4" height="1.1" rx="0.55" fill="#DCE4EC"/>' +
      '<rect x="8.3" y="15.3" width="4.4" height="1.1" rx="0.55" fill="#5B80A3"/>' +
      '<rect x="10" y="19.1" width="4" height="0.95" rx="0.48" fill="rgba(24,42,58,0.42)"/>',
  },
  {
    id: 'voyage-black',
    screen: { x: 7.2, y: 4.4, w: 9.6, h: 13.6, rx: 0.8 },
    check: 'M9.3 11.3l1.8 1.8 3.6-3.8',
    body: '<rect x="4" y="2" width="16" height="20" rx="2.6" fill="#2E323A" stroke="rgba(255,255,255,0.34)" stroke-width="0.8"/>' +
      '<rect x="7.2" y="4.4" width="9.6" height="13.6" rx="0.8" fill="#F4F2EC"/>' +
      '<path d="M8.8 7.8h6.4M8.8 10.5h5.2M8.8 13.2h5.8" stroke="#9CA3AF" stroke-width="0.95" stroke-linecap="round"/>' +
      '<circle cx="5.6" cy="8.7" r="0.65" fill="rgba(255,255,255,0.58)"/>' +
      '<rect x="5.3" y="11" width="0.6" height="4.2" rx="0.3" fill="rgba(255,255,255,0.58)"/>' +
      '<circle cx="18.4" cy="8.7" r="0.65" fill="rgba(255,255,255,0.58)"/>' +
      '<rect x="18.1" y="11" width="0.6" height="4.2" rx="0.3" fill="rgba(255,255,255,0.58)"/>' +
      '<rect x="10.2" y="19.6" width="3.6" height="0.9" rx="0.45" fill="rgba(255,255,255,0.42)"/>',
  },
]
