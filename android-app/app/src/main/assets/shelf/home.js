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
  cloud: 'M6 17.5a4.9 4.9 0 0 1-.7-9.7A7 7 0 0 1 18.7 10a4 4 0 0 1-.5 7.5M8 14l4-4 4 4m-4-4v11',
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
  '<button class="nav-btn" data-act="home"><svg class="nav-icon" viewBox="0 0 32 32" aria-hidden="true">\n          <defs>\n            <linearGradient id="navReaderGradient" x2=".68" y2="1">\n              <stop stop-color="#b491ff"/><stop offset="1" stop-color="#6942cf"/>\n            </linearGradient>\n          </defs>\n          <g class="nav-outline">\n            <path d="M26 15v11a3 3 0 0 1-3 3H9a3 3 0 0 1-3-3V6a3 3 0 0 1 3-3h9M15 25h2"/>\n            <path d="M11 11h6m-6 4h9m-9 4h6" stroke-width="1.9"/>\n            <path d="M25 2q.8 4.2 5 5-4.2.8-5 5-.8-4.2-5-5 4.2-.8 5-5Z" fill="currentColor" stroke-width="1.3"/>\n          </g>\n          <g class="nav-color">\n            <rect x="4.4" y="2.2" width="22.4" height="27.6" rx="4" fill="url(#navReaderGradient)"/>\n            <rect x="7.5" y="5.6" width="16.2" height="17.6" rx="1.6" fill="#f1ebff"/>\n            <path class="nav-line" d="M10.5 11h6.5m-6.5 4H20m-9.5 4h5" fill="none" stroke="#9774e7" stroke-linecap="round" stroke-width="1.8"/><path d="M14 26.4h3.2" stroke="white" stroke-width="1.6" stroke-linecap="round"/>\n            <path class="nav-shine" d="M25 1q1.1 5 6 6-4.9 1-6 6-1.1-5-6-6 4.9-1 6-6Z" stroke="white" stroke-width="1.1" fill="#ffd06f"/>\n          </g>\n        </svg><span>设备</span></button><button class="nav-btn" data-act="library"><svg class="nav-icon" viewBox="0 0 32 32" aria-hidden="true">\n          <defs>\n            <linearGradient id="navBookGradient" x2=".68" y2="1">\n              <stop stop-color="#27d6ae"/><stop offset="1" stop-color="#00846f"/>\n            </linearGradient>\n          </defs>\n          <g class="nav-outline">\n            <path d="M16 8Q10 4 3 5v20q6-1 13 2 7-3 13-2V5Q22 4 16 8v19"/>\n            <path d="M7 11q3 0 5 1M7 16q3 0 5 1M21 6v8l2-1.5 2 1.5V5" stroke-width="1.8"/>\n          </g>\n          <g class="nav-color">\n            <path fill="#007563" d="M1.5 8q0-2 2-2 7 0 12.5 3 6-3 12.5-3 2 0 2 2v17q0 1.6-2 1.5Q21 25.5 16 29q-5-3.5-12.5-2.5Q1.5 27 1.5 25z"/>\n            <path fill="url(#navBookGradient)" d="M3 5.6Q3 4 5 4q6 0 11 3.3V27Q11 23.5 3 24Z"/>\n            <path fill="#35caae" d="M16 7.3Q21 4 27 4q2 0 2 1.6V24q-8-.5-13 3z"/>\n            <path fill="#03786c" opacity=".4" d="M16 7.3 18 6v20l-2 1z"/>\n            <path d="M6.5 10q3 .2 6 1.7m-6 3q3 .2 6 1.7" fill="none" stroke="#e5fff8" stroke-width="1.8" stroke-linecap="round"/>\n            <path class="nav-leaf" d="M16 7.3Q20 3 26 2.5V22q-6 .6-10 5Z" fill="#c6f9e9"/>\n            <path d="M21 4.2q2-1.1 4-1.4v10.8l-2-1.1-2 2Z" fill="#f69929"/>\n          </g>\n        </svg><span>阅读</span></button>'
Object.assign(icons, {
  tray: 'M4 14v4a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-4M12 3v12m-5-5 5 5 5-5',
  dav: 'M6 16H5a4.2 4.2 0 0 1 .6-8.3A6.6 6.6 0 0 1 18 8a4 4 0 0 1 .9 8H18M12 10v11m-4-4 4 4 4-4',
  funnel: 'M3 5h18l-7 8v6l-4 2v-8Z',
  checkBox: 'M4 10V5q0-1 2-1h6M20 12v6q0 2-2 2H6q-2 0-2-2v-4m4-4 4 4L21 4',
  clock: 'M12 2a10 10 0 1 0 .01 0M12 6v6l4 2',
  trash: 'M3 6h18m-12 0V3h6v3M5 6l1 15h12l1-15M10 10v7m4-7v7',
  disk: 'M3 14l3-9h12l3 9v5H3zm0 0h18m-4 2.5h.1',
  auto: 'M20 8a9 9 0 0 0-16-1l-1 2m0-5v5h5m-4 7a9 9 0 0 0 16 1l1-2m0 5v-5h-5',
  pause: 'M9 5v14m6-14v14',
  resume: 'M6 4v16l13-8z',
  home: 'M3 10.5 12 3l9 7.5V20a1 1 0 0 1-1 1h-5v-6H9v6H4a1 1 0 0 1-1-1Z',
  eye: 'M2 12s3.8-6.5 10-6.5S22 12 22 12s-3.8 6.5-10 6.5S2 12 2 12Zm10-3a3 3 0 1 0 .01 0',
  eyeOff:
    'M3 3l18 18M10.6 10.6a2 2 0 0 0 2.8 2.8M9.9 5.2A9.8 9.8 0 0 1 12 5c6.2 0 10 7 10 7a17.6 17.6 0 0 1-3.1 4.1M6.3 6.3A17.7 17.7 0 0 0 2 12s3.8 7 10 7c1.6 0 3-.4 4.3-1',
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
    run(
      '.nav-shine',
      [
        { transform: 'scale(0) rotate(-40deg)' },
        { transform: 'scale(1.4) rotate(5deg)', offset: 0.63 },
        { transform: 'none' },
      ],
      395,
      140,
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
const options = { jobs: [], paused: false, sources: {} }
let nativeHold = false, reviewMode = '', sourceChoice = 'auto', transfer = ''
let phoneProfile = '', davDevice = '', cloudItems = [], cloudQuery = '', cloudPick = false
let cloudSelected = new Set(), cloudAction = [], cloudBusy = '', cloudError = '', cloudOK = false, cloudOkTimer = 0
function clearCloudOK() {
  clearTimeout(cloudOkTimer)
  cloudOkTimer = 0
  cloudOK = false
}
function markCloudOK() {
  clearTimeout(cloudOkTimer)
  cloudOK = true
  cloudOkTimer = setTimeout(() => {
    cloudOkTimer = 0
    cloudOK = false
    syncManageBadge()
  }, 2600)
}
let appFolder = false, exportProgress = 0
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
  profiles = [],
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
  davEditProfile = '',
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
const kindle = r => device(r)?.live && !r.localOnly
const route = r => r.cloud ? 'cloud' : kindle(r) ? 'kindle' : ''
const via = r => route(r) === 'cloud' ? 'WebDAV' : label(r)
const pendingRows = () => rows.filter(r => r.dirty)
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
// Keep the shelf and each WebDAV page mounted while navigating deeper.
const pages = []
const currentPage = () => pages[pages.length - 1]
const onPage = name => currentPage()?.dataset.page === name
function syncLayers() {
  setInert(app, !reading || !!pages.length || !panel.inert)
  setInert(dock, !!pages.length || !panel.inert)
  dock.classList.toggle('hidden', !!pages.length || search || choosing)
  for (const page of pages) setInert(page, page !== currentPage() || !panel.inert)
}
function pushPage(name, html) {
  ticket++
  const page = document.createElement('section')
  page.className = 'davPage'
  page.dataset.page = name
  page.innerHTML = html
  page.setAttribute('aria-label', page.querySelector('h2').textContent)
  pages.push(page)
  root.insertBefore(page, q('.dim'))
  syncLayers()
  motion(page, [{ transform: 'translateX(100%)' }, { transform: 'translateX(0)' }], 255)
  return page
}
function popPage(animate = true) {
  const page = pages.pop()
  if (!page) return
  ticket++
  setInert(page, true)
  if (page.dataset.page === 'davForm') {
    page.querySelector('input[name="password"]').value = ''
    davEditProfile = ''
  }
  page.querySelectorAll('[id]').forEach(node => node.removeAttribute('id'))
  const exit = animate && motion(page, [{ transform: 'translateX(0)' }, { transform: 'translateX(100%)' }], 220)
  if (exit) exit.onfinish = exit.oncancel = () => page.remove()
  else page.remove()
  syncLayers()
  if (onPage('cloud')) paintCloud()
  if (!pages.length) nextCover()
}
function clearPages() {
  while (pages.length) popPage(false)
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
    pages.length ||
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
  const score = (r) => (r.ready ? 4 : queued(r) ? 3 : r.cloud ? 2 : kindle(r) ? 1 : 0)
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
    btn('manage', '', '', 'naked-btn dlmini', 'WebDAV') +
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
    '<div class="pullSlot" aria-hidden="true"><span class="pullIcon"></span><span class="pullText"></span></div>' +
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
const PULL_HOLD_Y = 48
const PULL_ARM_Y = 52
const PULL_MAX_Y = 92
const PULL_EASE = '220ms cubic-bezier(0.22, 1, 0.36, 1)'
let pendingPull = null
let pullCleanup = 0
function resetPullVisual(content, slot) {
  if (content) {
    content.style.transition = ''
    content.style.transform = ''
  }
  if (slot) {
    slot.classList.remove('running', 'done')
    slot.style.transition = ''
    slot.style.opacity = ''
    const ic = slot.querySelector('.pullIcon')
    if (ic) ic.style.transform = ''
  }
}
function settlePullBack(content, slot) {
  if (content) {
    content.style.transition = 'transform ' + PULL_EASE
    content.style.transform = 'translate3d(0,0,0)'
  }
  if (slot) {
    slot.style.transition = 'opacity 180ms ease'
    slot.style.opacity = '0'
  }
  clearTimeout(pullCleanup)
  pullCleanup = setTimeout(() => {
    pullCleanup = 0
    resetPullVisual(content, slot)
  }, 240)
}
function cancelPullImmediate() {
  clearTimeout(pullCleanup)
  pullCleanup = 0
  if (pendingPull) {
    resetPullVisual(pendingPull.content, pendingPull.slot)
    pendingPull = null
  }
  for (const stage of document.querySelectorAll('.pullStage')) {
    resetPullVisual(stage.querySelector('.pullContent'), stage.querySelector('.pullSlot'))
  }
}
function endPull(op, ok = false) {
  if (!pendingPull || (op && pendingPull.op !== op)) return
  const { content, slot, op: kind } = pendingPull
  pendingPull = null
  clearTimeout(pullCleanup)
  if (ok && slot?.isConnected) {
    slot.classList.remove('running')
    slot.classList.add('done')
    slot.querySelector('.pullIcon').innerHTML = icon('done')
    slot.querySelector('.pullIcon').style.transform = ''
    slot.querySelector('.pullText').textContent = kind === 'cloudList' ? '已刷新' : '已同步'
    slot.style.opacity = '1'
    pullCleanup = setTimeout(() => settlePullBack(content, slot), 420)
  } else {
    settlePullBack(content, slot)
  }
}
function bindPull(surface, list, op, stage = surface) {
  const cloud = op === 'cloudList'
  const slot = stage.querySelector('.pullSlot')
  const content = stage.querySelector('.pullContent')
  let start, dragging = false, ready = false
  const allowed = () => reading && panel.inert && !openPending && !pendingPull && !cloudBusy &&
    (cloud ? onPage('cloud') && !cloudPick : !pages.length && !choosing && !search)
  function cancelDrag(animate = false) {
    start = null
    if (dragging) {
      if (animate) settlePullBack(content, slot)
      else resetPullVisual(content, slot)
    }
    dragging = false
    ready = false
  }
  surface.addEventListener('touchstart', event => {
    if (pullCleanup && !pendingPull) {
      clearTimeout(pullCleanup)
      pullCleanup = 0
      resetPullVisual(content, slot)
    }
    cancelDrag(false)
    if (!allowed() || event.touches.length !== 1 || list.scrollTop > 0 || event.target.closest('input, textarea')) return
    const touch = event.touches[0]
    start = { x: touch.clientX, y: touch.clientY }
  }, { passive: true })
  surface.addEventListener('touchmove', event => {
    if (!start) return
    if (!allowed() || event.touches.length !== 1 || list.scrollTop > 0 || !event.cancelable) return cancelDrag(true)
    const touch = event.touches[0]
    const rawY = touch.clientY - start.y
    const x = Math.abs(touch.clientX - start.x)
    if (!dragging && Math.max(Math.abs(rawY), x) < 6) return
    if (!dragging && (rawY <= 0 || x >= rawY)) return cancelDrag(false)
    event.preventDefault()
    cancelHold()
    if (!dragging) {
      dragging = true
      clearTimeout(pullCleanup)
      pullCleanup = 0
      slot.classList.remove('running', 'done')
      slot.querySelector('.pullIcon').innerHTML = icon('sync')
      slot.querySelector('.pullText').textContent = cloud ? '下拉刷新' : '下拉同步'
      slot.style.transition = 'none'
      content.style.transition = 'none'
    }
    const dy = Math.round(PULL_MAX_Y * (1 - Math.exp(-Math.max(0, rawY) / 115)))
    const fraction = Math.max(0, Math.min(dy / PULL_ARM_Y, 1))
    content.style.transform = 'translate3d(0,' + dy + 'px,0)'
    slot.style.opacity = String(fraction)
    slot.querySelector('.pullIcon').style.transform = 'rotate(' + Math.round(fraction * 270) + 'deg)'
    const armed = dy >= PULL_ARM_Y
    if (ready !== armed) {
      ready = armed
      slot.querySelector('.pullText').textContent = (ready ? '松开' : '下拉') + (cloud ? '刷新' : '同步')
    }
  }, { passive: false })
  surface.addEventListener('touchcancel', () => cancelDrag(true), { passive: true })
  surface.addEventListener('touchend', () => {
    if (dragging) blockedUntil = performance.now() + 200
    if (!ready || !surface.isConnected || !allowed()) return cancelDrag(true)
    start = null
    dragging = false
    ready = false
    pendingPull = { op, content, slot }
    slot.classList.remove('done')
    slot.classList.add('running')
    slot.style.transition = 'opacity 140ms ease'
    slot.style.opacity = '1'
    slot.querySelector('.pullIcon').style.transform = ''
    slot.querySelector('.pullText').textContent = cloud ? '刷新中…' : '同步中…'
    content.style.transition = 'transform ' + PULL_EASE
    content.style.transform = 'translate3d(0,' + PULL_HOLD_Y + 'px,0)'
    if (cloud) cloudRequest('cloudList')
    else {
      readingOrder = null
      seenCovers.clear()
      send('refresh')
      syncManageBadge()
    }
  }, { passive: true })
}
function syncManageBadge() {
  const el = app.querySelector('.dlmini')
  if (!el) return
  const busy = cloudBusy || transfer === 'cloud' ||
    ((refreshing || pendingPull?.op === 'refresh') && profiles.some(p => p.dual))
  const status = busy ? 'busy' : !profiles.length ? 'off' : cloudError ? 'error'
    : pendingRows().length ? 'pending' : cloudOK ? 'ok' : 'idle'
  const labels = { busy: '同步中', ok: '已同步', error: '连接失败', pending: '待同步', idle: '已配置', off: '未配置' }
  const marks = { pending: 'M12 10v3m0 3h.01', error: 'M10 11l4 4m0-4-4 4' }
  el.dataset.status = status
  el.setAttribute('aria-label', 'WebDAV ' + labels[status])
  setHtml(el, '<svg class="i" viewBox="0 0 24 24" aria-hidden="true"><path d="M6.3 18.8a5 5 0 0 1-.8-9.9 6.8 6.8 0 0 1 13.1.9 4.5 4.5 0 0 1-.6 9Z' +
    (marks[status] || '') + '"/>' +
    (status === 'ok' ? '<path class="cloudOk" d="M8.8 13.3l2.1 2.1 4.6-4.8"/>' : '') +
    (busy ? '<path class="spinCloud" d="M9 13a3 3 0 1 1 3 3"/>' : '') + '</svg>')
}
function setHtml(el, html) {
  if (el && el.dataset.sig !== html) {
    el.dataset.sig = html
    el.innerHTML = html
  }
}
function clearSearchState() {
  cancelAnimationFrame(searchFrame)
  search = false
  searchIndex = null
  query = ''
  const input = app.querySelector('.bar-search input')
  if (input) {
    input.value = ''
    input.blur()
  }
}
function stopShelfAnimations(main) {
  for (const el of main.querySelectorAll('.shelf-body, .hero-collapse')) {
    el.getAnimations?.().forEach(a => a.cancel())
  }
  main.querySelectorAll('.hero-ghost').forEach(el => el.remove())
}
function transitionShelf(applyState, opts = {}) {
  const main = app.querySelector('main.library')
  const body = main?.querySelector('.shelf-body')
  const content = main?.querySelector('.pullContent')
  const heroWrap = main?.querySelector('.hero-collapse')
  if (!main || !body || navReducedMotion.matches || !body.animate) {
    applyState()
    return
  }
  cancelPullImmediate()
  stopShelfAnimations(main)
  const mainRect = main.getBoundingClientRect()
  const contentRect = content?.getBoundingClientRect() || mainRect
  const beforeBodyTop = body.getBoundingClientRect().top
  const heroRect = heroWrap?.getBoundingClientRect()
  const hadHero = Boolean(
    heroWrap &&
      getComputedStyle(heroWrap).display !== 'none' &&
      heroRect &&
      heroRect.height > 0 &&
      heroRect.bottom > mainRect.top + 8,
  )
  let heroGhost = null
  if (hadHero && heroWrap.firstElementChild?.childElementCount) {
    heroGhost = heroWrap.cloneNode(true)
    heroGhost.classList.add('hero-ghost')
    heroGhost.setAttribute('aria-hidden', 'true')
    heroGhost.style.top = heroRect.top - contentRect.top + 'px'
    heroGhost.style.height = heroRect.height + 'px'
  }
  applyState()
  const afterHeroRect = heroWrap?.getBoundingClientRect()
  const hasHeroNow = Boolean(
    heroWrap &&
      getComputedStyle(heroWrap).display !== 'none' &&
      afterHeroRect &&
      afterHeroRect.height > 0 &&
      afterHeroRect.bottom > mainRect.top + 8,
  )
  if (hadHero && !hasHeroNow && heroGhost) {
    (content || main).appendChild(heroGhost)
    const ghostAnim = heroGhost.animate(
      [
        { opacity: 1, transform: 'translate3d(0, 0, 0) scale(1)' },
        { opacity: 0, transform: 'translate3d(0, -14px, 0) scale(0.985)' },
      ],
      { duration: 190, easing: 'cubic-bezier(0.22, 1, 0.36, 1)' },
    )
    ghostAnim.finished.catch(() => {}).finally(() => heroGhost.remove())
  } else if (!hadHero && hasHeroNow && heroWrap) {
    heroWrap.animate(
      [
        { opacity: 0, transform: 'translate3d(0, -12px, 0) scale(0.985)' },
        { opacity: 1, transform: 'translate3d(0, 0, 0) scale(1)' },
      ],
      { duration: 220, easing: 'cubic-bezier(0.22, 1, 0.36, 1)' },
    )
  }
  const dy = Math.round(beforeBodyTop - body.getBoundingClientRect().top)
  const limit = hadHero || hasHeroNow ? 420 : 120
  if (Math.abs(dy) >= 4 && Math.abs(dy) <= limit) {
    body.animate(
      [{ transform: 'translate3d(0,' + dy + 'px,0)' }, { transform: 'translate3d(0,0,0)' }],
      { duration: 220, easing: 'cubic-bezier(0.22, 1, 0.36, 1)' },
    )
  }
  if (opts.popChecks) {
    for (const circle of main.querySelectorAll('.grid .checkcircle')) {
      circle.animate?.(
        [
          { opacity: 0, transform: 'scale(0.6)' },
          { opacity: 1, transform: 'scale(1)' },
        ],
        { duration: 180, easing: 'cubic-bezier(0.22, 1, 0.36, 1)' },
      )
    }
  }
}
function syncShelfChrome() {
  const source = devices.find((x) => x.device === filter)
  const isSearch = search && !choosing
  app.classList.toggle('picking', choosing)
  app.classList.toggle('is-searching', isSearch)
  app.classList.toggle('has-nav', !isSearch && !choosing)
  const barNormal = app.querySelector('.bar-normal')
  const barSearch = app.querySelector('.bar-search')
  const barPick = app.querySelector('.bar-pick')
  const foot = app.querySelector('.pickFoot')
  if (barNormal) setInert(barNormal, isSearch || choosing)
  if (barSearch) setInert(barSearch, !isSearch)
  if (barPick) setInert(barPick, !choosing)
  if (foot) {
    setInert(foot, !choosing)
    foot.setAttribute('aria-hidden', String(!choosing))
  }
  syncLayers()
  const heading = app.querySelector('.shelfHeading')
  if (heading) heading.textContent = isSearch ? '搜索结果' : '我的书架'
  const pickBtn = app.querySelector('.shelfPickBtn')
  if (pickBtn) pickBtn.hidden = !rows.length
  const task = app.querySelector('.taskLink')
  task.hidden = choosing || !options.jobs.length
  task.textContent = (options.paused ? '已暂停' : active ? '正在缓存' : '缓存队列') + ' · ' + options.jobs.length + ' 本'

  const devBtn = app.querySelector('.deviceFilter')
  if (devBtn) {
    devBtn.hidden = devices.length < 2
    devBtn.classList.toggle('filtered', Boolean(source))
    devBtn.setAttribute('aria-label', source ? '按设备筛选，当前为' + source.label : '按设备筛选')
    setHtml(devBtn, icon('funnel') + (source ? '<span class="cut">' + esc(source.label) + '</span>' : ''))
  }
  const clrBtn = app.querySelector('.search-clear')
  if (clrBtn) clrBtn.classList.toggle('show', Boolean(query))
  if (!isSearch && !choosing) setHtml(app.querySelector('.hero-inner'), feature())
  syncManageBadge()
}
function bindSearchInput() {
  const input = app.querySelector('.bar-search input')
  if (!input) return
  input.value = query
  function scheduleSearch() {
    if (!search || !input.isConnected) return
    app.querySelector('.search-clear')?.classList.toggle('show', !!input.value)
    cancelAnimationFrame(searchFrame)
    searchFrame = requestAnimationFrame(() => {
      if (!search || choosing || !input.isConnected || query === input.value) return
      query = input.value
      grid(0)
    })
  }
  input.oninput = e => { if (!e.isComposing) scheduleSearch() }
  input.oncompositionend = scheduleSearch
  input.onkeydown = (e) => {
    if (e.key === 'Enter') {
      e.preventDefault()
      input.blur()
    }
  }
}
function queueRow(r) {
  const running = active === r.key,
    isFailed = !r.ready && !running && failed.has(r.key)
  const status = running
    ? '<span class="q-bar"><span data-transfer style="--pc:' + progress + '%"></span></span>'
    : isFailed
      ? '<span class="q-err cut">' + esc(failed.get(r.key)) + '</span>'
      : '<span class="q-wait cut">' + (options.paused ? '已暂停' : route(r) ? '等待下载' : '等待上线') + '</span>'
  return (
    '<div class="row-item static q-row">' +
    '<button type="button" class="q-info" data-act="source:' + r.i + '">' +
    '<strong class="cut">' + esc(r.name) + '</strong>' + status +
    '</button>' +
    (running
      ? '<span class="q-pct" data-pct>' + progress + '%</span>'
      : isFailed
        ? '<button type="button" class="soft-btn err" data-act="retry:' + r.i + '">重试</button>'
        : '') +
    '<button type="button" class="q-cancel" data-act="drop:' + r.i + '" aria-label="取消缓存">' +
    icon('close') +
    '</button></div>'
  )
}
function syncOpenManage() {
  if (screen === 'tasks') taskSheet(true)
  if (onPage('cloud')) paintCloud()
  if (onPage('pending')) pendingMenu(true)
}
function render(keep = false, restoreY = 0) {
  searchIndex = null
  const main = app.querySelector('main.library')
  if (main) {
    syncShelfChrome()
    grid(keep ? main.scrollTop : restoreY)
    syncOpenManage()
    return
  }
  releaseGrid?.()
  app.innerHTML = shelf()
  syncShelfChrome()
  bindSearchInput()
  bindPull(app.querySelector('main'), app.querySelector('main'), 'refresh', app.querySelector('.pullStage'))
  grid(restoreY)
  syncOpenManage()
}

const pickList = (kind = '') =>
  rows.filter((r) => selected.has(r.key) && (kind === 'clean' ? canClean(r) : kind === 'cache' ? canCache(r) : eligiblePick(r)))
function enqueue(list, open = false, mode = 'auto') {
  const keys = list.filter((r) => !r.ready).map((r) => r.key)
  if (!keys.length) return
  keys.forEach((k) => failed.delete(k))
  for (const r of list) {
    if (r.ready) continue
    options.sources[r.key] = { source: mode, file: r.remote || '', profile: device(r)?.profile || '' }
  }
  options.jobs = [...new Set(open ? [...keys, ...options.jobs] : [...options.jobs, ...keys])]
  if (open) {
    autoOpen = keys[0]
    options.paused = false
  }
  save()
  pump()
  render(true)
}
function pump() {
  if (active || options.paused || !reading || openPending) return
  const r = jobs().find(r => {
    const mode = options.sources[r.key]?.source
    return !r.ready && !failed.has(r.key) && (mode === 'cloud' || (mode === 'kindle' ? kindle(r) : route(r)))
  })
  if (!r) return
  active = r.key
  progress = 0
  const choice = options.sources[active] || { source: 'auto' }
  transfer = choice.source === 'auto' ? route(r) : choice.source
  send('fetch', { key: active, ...choice, cloud: transfer === 'cloud' })
}
function state(data) {
  phoneProfile = data.phoneProfile || ''
  devices = data.devices
  profiles = data.profiles
  if (!profiles.length) {
    clearCloudOK()
    cloudError = ''
  }
  if (devices.length < 2 || !devices.some((d) => d.device === filter)) filter = ''
  rows = data.rows.sort(recentFirst)
  map.clear()
  byIndex.clear()
  for (const r of rows) {
    if (!indices.has(r.key)) indices.set(r.key, ++serial)
    r.i = indices.get(r.key)
    map.set(r.key, r)
    byIndex.set(r.i, r)
  }
  const pending = options.jobs.filter((k) => map.has(k) && !map.get(k).ready)
  if (pending.length !== options.jobs.length) {
    for (const key of options.jobs) if (!pending.includes(key)) delete options.sources[key]
    options.jobs = pending
    if (!pending.length) options.paused = false
    save()
  }
  render(true)
  if (data.warning) toast(data.warning)
  if (detail && map.has(detail)) source(map.get(detail), true)
}
function coverBounds(el) {
  if (!el || navReducedMotion.matches) return
  const { left, top, right, bottom } = el.getBoundingClientRect()
  if (left < 0 || top < 0 || right > innerWidth || bottom > innerHeight) return
  return { l: left / innerWidth, t: top / innerHeight, r: right / innerWidth, b: bottom / innerHeight }
}
async function openBook(r, trigger) {
  const request = { waiting: !panel.inert }
  openPending = request
  const tile = trigger?.closest('.book, .hero, .taskRow')
  if (app.querySelector('.library')) {
    const prevHero = heroBook()
    readingOrder = new Map([
      ...(prevHero ? [[prevHero.key, -1]] : []),
      ...shelfList.map((book, i) => [book.key, i]),
    ])
  }
  if (autoOpen === r.key) {
    // Clear the transfer progress without replacing the hero or moving the source book.
    grid()
    syncManageBadge()
  }
  if (request.waiting) {
    close()
    // Android reuses this frame on return. Wait until the sheet and scrim leave it.
    const layers = [panel, q('.dim')]
    if (panel.getAnimations && window.Animation && 'finished' in Animation.prototype) {
      const transitions = layers.flatMap(el => el.getAnimations())
      await Promise.all(transitions.map(a => a.finished.catch(() => {})))
    } else if (!navReducedMotion.matches) {
      await new Promise(resolve => setTimeout(resolve, 430))
    }
    await new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve)))
    if (openPending !== request) return
    request.waiting = false
    if (!reading || !panel.inert) {
      openPending = false
      pinnedHeroKey = null
      return
    }
  }
  if (choosing) {
    choosing = false
    selected.clear()
    syncShelfChrome()
    grid(beforePickY)
  }
  const source = tile?.isConnected ? tile : app.querySelector('.grid [data-book="' + r.i + '"], .hero[data-book="' + r.i + '"]')
  send('open', { key: r.key, cover: coverBounds(source?.querySelector('.cover')) })
}
function read(r, trigger) {
  if (!r || openPending) return
  if (r.ready) return openBook(r, trigger)
  if (queued(r)) return taskSheet()
  source(r)
}
const head = (r) =>
  '<div class="row sheetbook">' +
  cover(r) +
  '<div class="flex"><h2 class="cut">' +
  esc(r.name) +
  '</h2><p>' +
  esc(r.author) +
  ' · ' +
  mb(r.size) +
  ' MB</p><small>' +
  label(r) +
  ' · ' +
  pc(r) +
  '</small></div></div>'

function taskSheet(update = false) {
  const list = jobs()
  if (!list.length) return close()
  sheet(
    '<div class="sheetTitle"><h2>缓存队列</h2>' +
    btn('pause', '', options.paused ? '继续' : '暂停', 'text-btn') +
    '</div>' +
    list.map(queueRow).join('') +
    btn('clearJobs', '', '清空队列', 'minor'),
    'tasks',
    update,
  )
}
function source(r, update = false) {
  if (!r.ready && queued(r) && !failed.has(r.key)) return taskSheet()
  if (!update) sourceChoice = 'auto'
  const both = r.cloud && kindle(r)
  if (!both) sourceChoice = 'auto'
  const useCloud = r.cloud && sourceChoice !== 'kindle'
  const note = failed.get(r.key) || (route(r) ? '本机尚未缓存，下载后即可离线阅读。' : '暂时无法下载，可加入队列等待连接。')
  const controls = r.ready
    ? btn('read:' + r.i, '', '继续阅读', 'primary-btn') +
      (kindle(r) ? btn('renew:' + r.i, '', renewing ? '更新中…' : '从 Kindle 更新缓存', 'minor') : '')
    : '<p class="explain">' + esc(note) + '</p>' +
      (route(r) ? '<div class="origin"><span>下载来源</span>' +
        (both ? '<div class="switch-source">' +
          btn('origin:auto', '', 'WebDAV', useCloud ? 'on' : '') +
          btn('origin:kindle', '', 'Kindle', useCloud ? '' : 'on') + '</div>' : '<strong>' + via(r) + '</strong>') +
        '</div>' + (both && useCloud ? '<small class="fallback-note">WebDAV 不可用时自动从 Kindle 下载</small>' : '') +
        btn('direct:' + r.i, '', '下载并阅读', 'primary-btn') : '') +
      btn('queue:' + r.i, '', route(r) ? '仅缓存到手机' : '加入待缓存', route(r) ? 'minor' : 'primary-btn')
  sheet(head(r) + controls, 'source', update)
  detail = r.key
}
function direct(r) {
  if (r.ready) return read(r)
  if (active !== r.key) progress = 0
  sheet(head(r) + '<div class="statusline"><h3 id="originLabel">' +
    (active && active !== r.key ? '等待下载' : '正在从 ' + (sourceChoice === 'kindle' ? label(r) : via(r)) + ' 下载') +
    '</h3>' + progressBar() + '</div>' +
    btn('close', '', '留在队列中', 'primary-btn') + btn('drop:' + r.i, '', '取消下载', 'minor'), 'direct')
  enqueue([r], true, sourceChoice)
}
const titleBar = (text, back = 'pageBack', extra = '') =>
  '<div class="cloudTitle">' + btn(back, 'left', '', 'naked-btn', '返回') + '<h2>' + text + '</h2>' + extra + '</div>'
const accounts = () => [
  ...devices,
  ...(!devices.length || phoneProfile ? [{ device: '@phone', label: '本机', profile: phoneProfile }] : []),
]
const currentDAV = () => accounts().find(d => d.device === davDevice)
const linked = () => profiles.find(p => p.id === currentDAV()?.profile)
function cloudBook(item) {
  const matches = rows.filter(r => r.device === davDevice && r.remote === item.file)
  return matches.find(r => r.ready) || matches[0]
}
const cloudRequest = (op, args = {}) => {
  if (cloudBusy) return
  cloudBusy = op
  cloudError = ''
  send(op, { device: davDevice, ticket, ...args })
  syncManageBadge()
  syncOpenManage()
}
function openCloud(index) {
  if (cloudBusy) {
    if (!pages.length && linked() && ['cloudExport', 'cloudDelete', 'cloudList', 'retryRecords'].includes(cloudBusy)) {
      cloudPick = false
      cloudSelected.clear()
      return cloudPage()
    }
    return toast('WebDAV 正在处理，请稍候')
  }
  const list = accounts()
  const d = list[index] || list.find(d => d.device === filter) || list.find(d => d.profile) || list[0]
  davDevice = d.device
  cloudItems = []
  cloudQuery = ''
  clearPages()
  cloudSelected.clear()
  cloudPick = false
  if (!linked()) return davForm()
  cloudPage()
  cloudRequest('cloudList')
}
function cloudPage() {
  if (!linked()) return davForm()
  pushPage('cloud', titleBar('云端书库', 'pageBack',
    btn('cloudSearch', 'search', '', 'naked-btn', '搜索云端原书') +
    btn('davForm', 'gear', '', 'naked-btn', '连接设置')) +
    '<div class="cloudBody pullStage">' +
    '<div class="pullSlot" aria-hidden="true"><span class="pullIcon"></span><span class="pullText"></span></div>' +
    '<div class="pullContent cloudPull">' +
    '<div class="cloudSearchWrap" hidden>' +
    icon('search') +
    '<input id="cloudQuery" type="search" enterkeyhint="search" aria-label="搜索云端原书" placeholder="搜索书名或文件名">' +
    '<button type="button" class="search-clear" data-act="clearCloudFind" aria-label="清空搜索">' +
    icon('close') +
    '</button></div>' +
    '<div id="cloudInfo"></div><div id="cloudList"></div>' +
    '</div><div id="cloudFoot"></div></div>')
  bindPull(q('.cloudBody'), q('#cloudList'), 'cloudList', q('.cloudBody'))
  const wrap = q('.cloudSearchWrap')
  const input = q('#cloudQuery')
  const clr = wrap.querySelector('.search-clear')
  input.value = cloudQuery
  wrap.hidden = !cloudQuery
  clr.classList.toggle('show', Boolean(cloudQuery))
  function syncCloudQuery() {
    cloudQuery = input.value
    clr.classList.toggle('show', Boolean(cloudQuery))
    paintCloud()
  }
  input.oninput = (e) => {
    clr.classList.toggle('show', Boolean(input.value))
    if (!e.isComposing) syncCloudQuery()
  }
  input.oncompositionend = syncCloudQuery
  input.onkeydown = (e) => {
    if (e.key === 'Enter') {
      e.preventDefault()
      input.blur()
    }
  }
  paintCloud()
}
const remoteSize = f => f.size > 0 ? mb(f.size) + ' MB' : '大小未知'
const scopedItems = () => cloudItems.filter(f => f.file.toLowerCase().includes(cloudQuery.toLowerCase().trim()))
function paintCloud() {
  if (!onPage('cloud')) return
  const pending = pendingRows().length
  const byFile = new Map()
  for (const r of rows) {
    if (r.device === davDevice && r.remote && (!byFile.has(r.remote) || r.ready)) byFile.set(r.remote, r)
  }
  const visible = scopedItems().sort((a,b) =>
    Number(!!byFile.get(b.file)?.ready) - Number(!!byFile.get(a.file)?.ready) || a.i - b.i)
  if (cloudPick) {
    const visibleIds = new Set(visible.map(f => f.id))
    for (const id of cloudSelected) if (!visibleIds.has(id)) cloudSelected.delete(id)
  }
  const scope = accounts().length > 1
    ? btn('accounts', '', '<span class="cut">' + esc(currentDAV()?.label) + '</span>' + icon('down'), 'account', '选择书架')
    : ''
  const status = cloudBusy === 'cloudList' ? '正在读取' : cloudBusy === 'cloudDelete' ? '正在删除'
    : cloudBusy === 'cloudExport' ? '正在保存' : cloudBusy ? '正在同步' : ''
  setHtml(q('#cloudInfo'),
    '<div class="cloudTools">' + scope + '<small>' + visible.length + ' 本' +
    (status && pendingPull?.op !== 'cloudList' ? ' · ' + status : '') + '</small><span class="sp"></span>' +
    (cloudPick ? btn('cloudAll', '', visible.length && visible.every(f => cloudSelected.has(f.id)) ? '取消全选' : '全选', 'text-btn') : '') +
    btn('cloudPick', '', cloudPick ? '取消' : '多选', 'text-btn') + '</div>' +
    (pending ? btn('pending', 'clock', pending + ' 本阅读记录待同步<span>查看</span>', 'pendingLink', '查看待同步记录') : '') +
    (cloudError ? '<div class="cloudError">' + esc(cloudError) + '</div>' : ''))
  const html = visible.map(f => {
    const r = byFile.get(f.file)
    const running = (r && active === r.key) || (cloudBusy === 'cloudExport' && cloudAction[0] === f)
    const status = running ? '下载 <span ' + (r ? 'data-pct' : 'data-export') + '>' + (r ? progress : exportProgress) + '%</span>'
      : r?.ready ? '已缓存' : r && queued(r) ? '排队中' : ''
    const name = esc(r?.name || f.file.replace(/\.(txt|epub)$/i, ''))
    const info = (r ? cover(r) : '<span class="fileBook">' + icon('book') + '</span>') +
      '<span class="flex"><strong class="cut">' + name +
      '</strong><small>' + esc(f.file.split('.').pop().toUpperCase()) + ' · ' + remoteSize(f) + '</small></span>'
    const badge = status ? '<span class="cloudState' + (r?.ready ? ' saved' : '') + '">' + status + '</span>' : ''
    if (cloudPick) return '<button class="cloudRow" data-act="cloudItem:' + f.i + '" aria-pressed="' + cloudSelected.has(f.id) +
      '">' + info + badge + '<i class="pickMark' + (cloudSelected.has(f.id) ? ' on' : '') + '">' + icon('done') + '</i></button>'
    return '<div class="cloudRow">' + info + (badge || btn('cloudItem:' + f.i, '', '下载', 'downloadBook', '下载' + name)) + '</div>'
  }).join('')
  setHtml(q('#cloudList'), html || '<p class="emptyCloud">' +
    (cloudBusy ? '正在连接 WebDAV…' : cloudQuery ? '没有匹配的原书' : cloudError ? '书库暂不可用' : '此目录没有 EPUB 或 TXT 原书') + '</p>')
  const foot = q('#cloudFoot')
  setHtml(foot, cloudPick ?
    '<span>已选 ' + cloudSelected.size + ' 本</span>' + btn('cloudRemove', '', '删除云端', 'text-btn err') +
    btn('cloudGet', '', '批量下载', 'soft-btn on') : '')
  if (cloudPick) {
    foot.querySelector('[data-act="cloudRemove"]').disabled = !cloudSelected.size || !!cloudBusy
    foot.querySelector('[data-act="cloudGet"]').disabled = !!cloudBusy || !cloudItems.some(f => {
      if (!cloudSelected.has(f.id)) return false
      const r = byFile.get(f.file)
      return !r || (!r.ready && !queued(r))
    })
  }
}
function cloudItem(f) {
  if (cloudPick) {
    toggle(cloudSelected, f.id)
    return paintCloud()
  }
  downloadCloud([f])
}
function downloadCloud(items) {
  if (cloudBusy) return
  const books = new Map()
  const files = []
  for (const f of items) {
    const r = cloudBook(f)
    if (!r) files.push(f)
    else if (!r.ready && !queued(r)) books.set(r.key, r)
  }
  if (!books.size && !files.length) return
  cloudPick = false
  cloudSelected.clear()
  cloudAction = files
  if (books.size) enqueue([...books.values()], false, 'cloud')
  if (files.length) exportNext()
}
function confirmCloudRemoval(items) {
  if (cloudBusy || !items.length) return
  const locked = items.filter(f => !f.deletable)
  if (locked.length) {
    const first = cloudBook(locked[0])?.name || locked[0].file.replace(/\.(txt|epub)$/i, '')
    return toast(
      locked.length === 1
        ? '《' + first + '》缺少服务器版本校验，暂不可删除云端文件'
        : '《' + first + '》等 ' + locked.length + ' 本缺少服务器版本校验，暂不可删除云端文件',
    )
  }
  cloudAction = items
  sheet('<h2>删除 ' + items.length + ' 本云端原书？</h2>' +
    '<p class="explain">将删除 WebDAV 上的原文件，无法在这里撤销。手机缓存、Kindle 原书和阅读记录都会保留。</p>' +
    '<div class="fileReview">' + items.map(f => '<div class="review"><span class="cut">' + esc(f.file) +
      '</span><small>' + remoteSize(f) + '</small></div>').join('') + '</div>' +
    btn('confirmRemove', '', '确认删除云端原书', 'primary-btn err') +
    btn('close', '', '取消', 'minor'), 'deleteCloud')
}
function pendingMenu(update = false) {
  const list = pendingRows()
  const page = update ? currentPage() : pushPage('pending', titleBar('待同步记录') +
    '<div class="pageScroll"></div><div class="pendingActions"></div>')
  setHtml(page.querySelector('.pageScroll'), list.length ? list.map(r =>
    '<div class="cloudRow">' + cover(r) + '<span class="flex"><strong class="cut">' + esc(r.name) +
    '</strong><small>' + esc(r.dirtyLabel || '阅读记录待同步') + '</small></span>' +
    btn('retryRecord:' + r.i, '', '重试', 'soft-btn') + '</div>').join('') : '<p class="emptyCloud">暂无待同步记录</p>')
  setHtml(page.querySelector('.pendingActions'), list.length ?
    btn('retryRecord', '', cloudBusy ? '同步中…' : '全部重试', 'primary-btn') : '')
}
function davForm() {
  const cfg = linked() || {}
  davEditProfile = cfg.id || ''
  const field = (key, name, value, placeholder, type = 'text') =>
    '<div class="davField"><label for="dav-' + key + '">' + name + '</label><div class="fieldInput">' +
    '<input id="dav-' + key + '" name="' + key + '" type="' + type + '" value="' + esc(value) +
    '" placeholder="' + placeholder + '" autocomplete="off" autocapitalize="off" spellcheck="false">' +
    (type === 'password' ? btn('togglePwd', 'eye', '', 'naked-btn davEye', '显示密码') : '') + '</div></div>'
  const page = pushPage('davForm', titleBar(cfg.id ? 'WebDAV 设置' : '连接 WebDAV', 'pageBack',
    '<button data-submit data-act="verify" class="text-btn">保存</button>') +
    '<div class="pageScroll davSettings">' +
    (accounts().length > 1 ? opt('accounts', 'device', '关联书架', esc(currentDAV()?.label)) : '') +
    field('url', '服务器地址', cfg.url, 'https://', 'url') + field('user', '账号', cfg.user, 'WebDAV 账号') +
    field('password', '密码', '', cfg.id ? '留空沿用旧密码' : '密码或授权码', 'password') +
    field('dir', '书库目录', cfg.dir ?? 'legado/books', '原书所在目录') +
    (davDevice === '@phone' ? '' :
      '<label class="davSync"><span>同步阅读记录</span><input type="checkbox" role="switch" name="dual" ' +
      (!cfg.id || cfg.dual ? 'checked' : '') + '></label>') +
    '<button data-submit data-act="testDav" class="verifyDav">测试连接</button>' +
    '<p class="error" role="alert"></p>' +
    (cfg.id ? '<button type="button" data-submit data-act="unlinkDav" class="minor err davUnlink">断开连接</button>' : '') +
    (!cfg.id && pendingRows().length ? btn('pending', '', '待同步记录', 'minor') : '') + '</div>')
  // Avoid moving focus to the button and dismissing the Android keyboard.
  const eye = page.querySelector('.davEye')
  eye.addEventListener('pointerdown', e => e.preventDefault())
  eye.addEventListener('mousedown', e => e.preventDefault())
  page.addEventListener('focusin', keepInputVisible)
}
function keepInputVisible() {
  const input = document.activeElement
  if (input?.matches('.fieldInput input')) requestAnimationFrame(() => {
    if (input === document.activeElement) input.scrollIntoView({ block: 'nearest', inline: 'nearest' })
  })
}
window.addEventListener('resize', keepInputVisible)
function davWaiting(page, op = '') {
  page.querySelectorAll('[data-submit]').forEach(b => b.disabled = !!op)
  page.querySelector('[data-act="testDav"]').textContent = op === 'testDav' ? '连接中…' : '测试连接'
  page.querySelector('[data-act="verify"]').textContent = op === 'configure' ? '保存中…' : '保存'
  const unlink = page.querySelector('[data-act="unlinkDav"]')
  if (unlink) unlink.textContent = op === 'remove' ? '断开中…' : '断开连接'
}
function submitDav(op) {
  if (cloudBusy) return
  const scope = currentPage()
  const form = Object.fromEntries([...scope.querySelectorAll('input')].map(i => [i.name, i.value]))
  form.dual = !!scope.querySelector('input[name="dual"]')?.checked
  if (davEditProfile) form.editProfile = davEditProfile
  const msg = scope.querySelector('.error')
  if (!/^https:\/\//i.test(form.url.trim())) {
    msg.textContent = '请填写 HTTPS 地址'
    return
  }
  msg.textContent = ''
  davWaiting(scope, op)
  cloudRequest(op, form)
}

function result(r) {
  if (cloudBusy && r.op === cloudBusy) {
    cloudBusy = ''
    cloudError = r.op === 'retryRecords' && r.pendingOnly ? '' : (r.error || '')
    if (!r.error && profiles.length) markCloudOK()
    else clearCloudOK()
    if (r.op === 'cloudList') {
      endPull('cloudList', !r.error)
      appFolder = !!r.appFolder
      cloudItems = (r.items || []).map((f,i) => ({ ...f, i }))
      cloudSelected.clear()
    } else if (r.op === 'cloudDelete') {
      const removed = new Set(r.removed || [])
      cloudItems = cloudItems.filter(f => !removed.has(f.id)).map((f,i) => ({ ...f, i }))
      toast(r.error || '已删除 ' + removed.size + ' 本云端原书')
    } else if (r.op === 'cloudExport') {
      cloudAction.shift()
      if (r.error) toast(r.error)
      else if (cloudAction.length) exportNext()
      else toast('原书已保存到' + (appFolder ? '应用' : '手机') + '下载文件夹')
    } else if (r.op === 'retryRecords') {
      toast(r.error || (pendingRows().length ? '仍有记录待同步' : '阅读记录已同步'))
    } else if (ticket === r.ticket || (r.op === 'configure' && onPage('cloud'))) {
      if (onPage('davForm')) {
        davWaiting(currentPage())
        currentPage().querySelector('.error').textContent = r.error || ''
      }
      if (r.error && !onPage('davForm')) toast(r.error)
      if (!r.error && r.op === 'configure') {
        if (linked()) {
          const prior = pages.find(p => p.dataset.page === 'cloud')
          if (prior) {
            if (onPage('davForm')) popPage()
            cloudPick = false
            cloudSelected.clear()
            cloudItems = []
            cloudRequest('cloudList')
          } else openCloud(accounts().findIndex(d => d.device === davDevice))
        } else {
          cloudItems = []
          cloudSelected.clear()
          cloudPick = false
          cloudError = ''
          clearCloudOK()
          clearPages()
        }
        toast(r.warning || (linked() ? '连接已保存' : '已断开 WebDAV 连接'))
      } else if (!r.error) toast('连接成功')
    }
    render(true)
    return
  }
  if (r.op === 'fetch') {
    if (active !== r.key) return
    if (transfer === 'cloud') {
      cloudError = r.error || ''
      if (!r.error && profiles.length) markCloudOK()
      else clearCloudOK()
    }
    transfer = ''
    if (r.cached && map.has(r.key)) {
      delete options.sources[r.key]
      if (autoOpen === r.key && pinnedHeroKey === null) pinnedHeroKey = heroBook()?.key || ''
      Object.assign(map.get(r.key), r.cached)
      rows.sort(recentFirst)
      options.jobs = options.jobs.filter((k) => k !== r.key)
      save()
    }
    active = ''
    if (r.error) {
      failed.set(r.key, r.error)
      if (r.pauseQueue && options.jobs.length > 1) {
        options.paused = true
        save()
      }
    }
    if (autoOpen === r.key) {
      const book = map.get(r.key)
      if (book?.ready) return read(book)
      close()
      if (book) source(book)
    } else if (r.error) toast(r.error)
    if (detail === r.key && map.has(r.key)) source(map.get(r.key), true)
  } else if (r.op === 'renew') {
    renewing = ''
    if (detail && map.has(detail)) source(map.get(detail), true)
    toast(r.error || '离线缓存已更新')
  } else if (r.op === 'refresh') {
    refreshing = false
    if (r.manual) endPull('refresh', !r.error)
    if (!options.paused && !r.error) failed.clear()
    if (r.error) toast(r.error)
    if (r.cloud) {
      if (r.pendingOnly) {
        cloudError = ''
        clearCloudOK()
      } else {
        cloudError = r.error || ''
        if (!r.error && profiles.length) markCloudOK()
        else clearCloudOK()
      }
    }
    // Native has already published the refreshed rows. Don't lay out that grid twice.
    if (!options.jobs.length) {
      syncManageBadge()
      syncOpenManage()
      nextCover()
      return
    }
  } else if (r.error) {
    if (r.op === 'open') openPending = false
    toast(r.error)
  } else if (r.op === 'clean') toast('已清理 ' + r.count + ' 本原书')
  pump()
  render(true)
}
window.shelfEvent = (event, payload) => {
  switch (event) {
    case 'message':
      toast(payload.text)
      break
    case 'insets':
      document.documentElement.style.setProperty('--system-top', payload.top + 'px')
      document.documentElement.style.setProperty('--system-bottom', payload.bottom + 'px')
      break
    case 'init':
      nativeHold = !!payload.nativeHold
      // Only restore queues created by an explicit action in this UI.
      if (payload.options?.sources) {
        options.sources = payload.options.sources
        options.jobs = payload.options.jobs || []
        options.paused = !!payload.options.paused
      } else if (payload.options?.jobs?.length && !payload.options.policy) {
        options.jobs = payload.options.jobs
        options.paused = !!payload.options.paused
      }
      startup = payload.startup
      if (!payload.options?.sources) save()
      tab(payload.reading, true)
      break
    case 'state':
      if (!openPending?.waiting) {
        openPending = false
        pinnedHeroKey = null
      }
      state(payload)
      break
    case 'cover':
      coverDone(payload)
      break
    case 'resumeQueue':
      pump()
      render(true)
      break
    case 'transfer':
      if (payload.key !== active) break
      transfer = payload.source
      progress = 0
      if (transfer === 'fallback') cloudError = 'WebDAV 取书失败，已尝试 Kindle'
      if (autoOpen === active && q('#originLabel')) q('#originLabel').textContent =
        transfer === 'cloud' ? '正在从 WebDAV 下载' : transfer === 'fallback' ? '已切换至 Kindle 下载' : '正在从 Kindle 下载'
      syncManageBadge()
      break
    case 'progress':
      if (cloudBusy === 'cloudExport' && !payload.key) {
        exportProgress = payload.value
        root.querySelectorAll('[data-export]').forEach(el => el.textContent = exportProgress + '%')
        break
      }
      if (payload.key !== active) break
      if (autoOpen && active !== autoOpen) break
      progress = payload.value
      document.querySelectorAll('[data-pct]').forEach((n) => (n.textContent = progress + '%'))
      document
        .querySelectorAll('[data-transfer]')
        .forEach((n) => n.style.setProperty('--pc', progress + '%'))
      syncManageBadge()
      break
    case 'result':
      result(payload)
      break
    case 'refreshing':
      refreshing = true
      syncManageBadge()
      break
    case 'stop':
      renewing = ''
      pendingCover = ''
      seenCovers.clear()
      active = ''
      pinnedHeroKey = null
      refreshing = openPending = false
      cancelPullImmediate()
      clearCloudOK()
      transfer = cloudBusy = ''
      cloudAction = []
      if (!panel.inert) close()
      for (const formPage of pages.filter(page => page.dataset.page === 'davForm')) {
        const password = formPage.querySelector('input[name="password"]')
        password.type = 'password'
        formPage.querySelector('.davEye').innerHTML = icon('eye')
        formPage.querySelector('.davEye').setAttribute('aria-label', '显示密码')
        davWaiting(formPage)
      }
      syncManageBadge()
      break
    case 'back':
      back()
      break
  }
}
function back() {
  if (openPending?.waiting) {
    openPending = false
    pinnedHeroKey = null
    pump()
    nextCover()
    return
  }
  if (!panel.inert) close()
  else if (pages.length) {
    if (onPage('cloud') && cloudPick) act('cloudPick')
    else if (onPage('cloud') && !q('.cloudSearchWrap')?.hidden) act('cloudSearch')
    else popPage()
  } else if (choosing) act('endPick')
  else if (search) act('cancel')
  else tab(false)
}
function toggle(set, k) {
  if (set.has(k)) set.delete(k)
  else set.add(k)
}
function exportNext() {
  exportProgress = 0
  cloudRequest('cloudExport', { token: cloudAction[0].id })
}
function act(action, trigger) {
  if (openPending?.waiting) return
  const [key, id] = action.split(':'),
    n = Number(id),
    r = byIndex.get(n)
  if (['home','manage','filter','find','cancel','pick','enterPick'].includes(key)) readingOrder = null
  switch (key) {
    case 'home':
      tab(false)
      break
    case 'library':
      tab(true)
      break
    case 'close':
      close()
      break
    case 'manage':
      openCloud()
      break
    case 'pageBack':
      back()
      break
    case 'accounts':
      if (cloudBusy) break
      pushPage('accounts', titleBar('选择书架', 'pageBack') + '<div class="pageScroll">' +
        accounts().map((d,i) => opt('account:' + i, 'device', esc(d.label), d.profile ? '已配置' : '未配置')).join('') + '</div>')
      break
    case 'account':
      if (accounts()[n]?.device === davDevice) popPage()
      else openCloud(n)
      break
    case 'cloudSearch': {
      const wrap = q('.cloudSearchWrap')
      const input = q('#cloudQuery')
      const clr = wrap?.querySelector('.search-clear')
      if (!wrap || !input) break
      wrap.hidden = !wrap.hidden
      if (!wrap.hidden) input.focus()
      else {
        input.value = cloudQuery = ''
        clr?.classList.remove('show')
        paintCloud()
      }
      break
    }
    case 'clearCloudFind': {
      const input = q('#cloudQuery')
      const clr = q('.cloudSearchWrap .search-clear')
      cloudQuery = ''
      if (input) {
        input.value = ''
        input.focus()
      }
      clr?.classList.remove('show')
      paintCloud()
      break
    }
    case 'cloudItem':
      if (cloudBusy) toast('WebDAV 正在处理，请稍候')
      else if (cloudItems[n]) cloudItem(cloudItems[n])
      break
    case 'cloudPick':
      if (cloudBusy) break
      cloudPick = !cloudPick
      cloudSelected.clear()
      paintCloud()
      break
    case 'cloudAll': {
      const items = scopedItems()
      const clear = items.every(f => cloudSelected.has(f.id))
      for (const f of items) clear ? cloudSelected.delete(f.id) : cloudSelected.add(f.id)
      paintCloud()
      break
    }
    case 'cloudGet':
    case 'cloudRemove': {
      if (!cloudPick || !onPage('cloud')) break
      const items = scopedItems().filter(f => cloudSelected.has(f.id))
      if (key === 'cloudGet') downloadCloud(items)
      else confirmCloudRemoval(items)
      break
    }
    case 'confirmRemove':
      if (cloudBusy || screen !== 'deleteCloud') break
      cloudPick = false
      cloudSelected.clear()
      close()
      cloudRequest('cloudDelete', { tokens: cloudAction.map(f => f.id), confirmed: true })
      break
    case 'pending':
      if (!cloudBusy) pendingMenu()
      break
    case 'retryRecord':
      cloudRequest('retryRecords', { keys: (r ? [r] : pendingRows()).map(b => b.key) })
      break
    case 'davForm':
      if (!cloudBusy) davForm()
      break
    case 'togglePwd': {
      const input = currentPage().querySelector('input[name="password"]')
      const focused = input === document.activeElement
      const start = input.selectionStart, end = input.selectionEnd, left = input.scrollLeft
      const show = input.type === 'password'
      input.type = show ? 'text' : 'password'
      if (focused) {
        input.focus({ preventScroll: true })
        input.setSelectionRange(start, end)
        input.scrollLeft = left
      }
      trigger.setAttribute('aria-label', show ? '隐藏密码' : '显示密码')
      trigger.innerHTML = icon(show ? 'eyeOff' : 'eye')
      break
    }
    case 'verify':
    case 'testDav':
      submitDav(key === 'verify' ? 'configure' : key)
      break
    case 'unlinkDav':
      if (!cloudBusy && linked()) {
        sheet(
          '<h2>断开 WebDAV 连接？</h2>' +
            '<p class="explain">仅解除当前书架与该 WebDAV 账号的关联并移除本机保存的凭据，不会删除云端原书、Kindle 书籍或手机本地缓存。</p>' +
            btn('confirmUnlinkDav', '', '确认断开连接', 'primary-btn err') +
            btn('close', '', '取消', 'minor'),
          'unlinkDav',
        )
      }
      break
    case 'confirmUnlinkDav':
      if (cloudBusy || screen !== 'unlinkDav') break
      close()
      if (onPage('davForm')) davWaiting(currentPage(), 'remove')
      cloudRequest('configure', { remove: true })
      break
    case 'tasks':
      taskSheet()
      break
    case 'origin':
      sourceChoice = id
      if (map.has(detail)) source(map.get(detail), true)
      break
    case 'renew':
      if (renewing || !r?.ready || !kindle(r)) break
      renewing = r.key
      source(r, true)
      send('renew', { key: r.key })
      break
    case 'devices':
      sheet(
        '<h2>书架来源</h2>' +
          [{ device: '', label: '全部设备' }, ...devices]
            .map((d, i) =>
              opt('filter:' + i, '', esc(d.label), '', filter === d.device ? 'checked' : 'choice'),
            )
            .join(''),
      )
      break
    case 'filter':
      filter = devices[n - 1]?.device || ''
      close()
      render(true)
      break
    case 'find': {
      if (choosing || search) break
      beforeSearchY = app.querySelector('main').scrollTop
      const input = app.querySelector('.bar-search input')
      transitionShelf(() => {
        search = true
        searchIndex = null
        input.value = query = ''
        syncShelfChrome()
        grid(0)
      })
      input.focus({ preventScroll: true })
      break
    }
    case 'clearFind': {
      cancelAnimationFrame(searchFrame)
      query = ''
      const inp = app.querySelector('.bar-search input')
      if (inp) {
        inp.value = ''
        inp.focus()
      }
      const clrBtn = app.querySelector('.search-clear')
      if (clrBtn) clrBtn.classList.remove('show')
      grid(0)
      break
    }
    case 'resetSearchFilter':
      filter = ''
      render(true)
      break
    case 'cancel': {
      transitionShelf(() => {
        clearSearchState()
        syncShelfChrome()
        grid(beforeSearchY)
      })
      break
    }
    case 'enterPick': {
      if (choosing) break
      if (!merged().some(eligiblePick)) {
        toast('当前没有可缓存或可删缓存的书籍')
        break
      }
      const main = app.querySelector('main')
      const wasSearch = search
      beforePickY = wasSearch ? beforeSearchY : main.scrollTop
      transitionShelf(() => {
        if (wasSearch) clearSearchState()
        choosing = true
        reviewMode = ''
        selected.clear()
        syncShelfChrome()
        grid(wasSearch ? beforeSearchY : main.scrollTop)
      }, { popChecks: true })
      break
    }
    case 'pick': {
      if (!r || choosing) break
      if (!eligiblePick(r)) {
        toast(lockReason(r))
        break
      }
      const main = app.querySelector('main')
      const wasSearch = search
      beforePickY = wasSearch ? beforeSearchY : main.scrollTop
      const top = trigger.getBoundingClientRect().top
      transitionShelf(() => {
        if (wasSearch) clearSearchState()
        choosing = true
        reviewMode = ''
        selected.clear()
        selected.add(r.key)
        syncShelfChrome()
        grid(wasSearch ? beforeSearchY : beforePickY)
        // Keep the pressed cover in view when the hero rejoins the grid.
        const tile = app.querySelector('.grid [data-book="' + r.i + '"]')
        if (tile) {
          const minY = main.querySelector('.topbar-wrap').getBoundingClientRect().bottom
          const maxY = main.getBoundingClientRect().bottom - tile.offsetHeight
          main.scrollTop += tile.getBoundingClientRect().top - Math.max(minY, Math.min(top, maxY))
        }
      }, { popChecks: true })
      break
    }
    case 'endPick':
      transitionShelf(() => {
        choosing = false
        reviewMode = ''
        selected.clear()
        syncShelfChrome()
        grid(beforePickY)
      })
      break
    case 'choose':
      if (!r) break
      if (!eligiblePick(r)) {
        toast(lockReason(r))
        break
      }
      toggle(selected, r.key)
      updateSelection(true)
      break
    case 'pickAll': {
      const l = shelfList.filter(eligiblePick),
        all = l.length > 0 && l.every((r) => selected.has(r.key))
      for (const r of l) {
        if (all) selected.delete(r.key)
        else selected.add(r.key)
      }
      updateSelection(true)
      break
    }
    case 'review': {
      const mode = id === 'clean' ? 'clean' : 'cache'
      const l = pickList(mode),
        count = l.filter(route).length
      if (!l.length) break
      reviewMode = mode
      if (mode === 'clean') {
        sheet('<h2>删除 ' + l.length + ' 本本机缓存？</h2>' +
          '<p class="explain">释放 ' + total(l) + ' MB。阅读记录、Kindle 和 WebDAV 上的原书都会保留。</p>' +
          '<div class="fileReview">' + l.map(r => '<div class="review"><span class="cut">' + esc(r.name) + '</span></div>').join('') +
          '</div>' + btn('commit', '', '确认删除本机缓存', 'primary-btn err') + btn('close', '', '取消', 'minor'))
        break
      }
      sheet(
        '<h2>缓存 ' +
          l.length +
          ' 本 · ' +
          total(l) +
          ' MB</h2><p>' +
          count +
          ' 本可下载，' +
          (l.length - count) +
          ' 本等待连接。</p><div class="fileReview">' +
          l
            .map(
              (r) =>
                '<div class="review"><span class="cut">' +
                esc(r.name) +
                '</span><small>' +
                (route(r) ? via(r) : '等待连接') +
                '</small></div>',
            )
            .join('') +
          '</div>' +
          btn('commit', '', '确认缓存', 'primary-btn') +
          btn('close', '', '返回选择', 'minor'),
      )
      break
    }
    case 'commit': {
      const mode = reviewMode
      const l = pickList(mode)
      close()
      transitionShelf(() => {
        choosing = false
        reviewMode = ''
        selected.clear()
        syncShelfChrome()
        grid(beforePickY)
      })
      if (!l.length) break
      if (mode === 'clean') send('clean', { keys: l.map(r => r.key) })
      else { enqueue(l); taskSheet() }
      break
    }
    case 'pause':
      options.paused = !options.paused
      save()
      if (options.paused && active) send('abort')
      else {
        failed.clear()
        pump()
      }
      render(true)
      break
    case 'retry':
      if (!r) break
      failed.delete(r.key)
      options.paused = false
      save()
      pump()
      render(true)
      break
    case 'clearJobs':
      if (!options.jobs.length) break
      options.sources = {}
      options.jobs = []
      options.paused = false
      failed.clear()
      save()
      if (active) send('abort')
      render(true)
      toast('已清空队列')
      break
    case 'source':
      if (r && queued(r)) {
        toast(failed.get(r.key) || (active === r.key ? '正在从 ' + (transfer === 'cloud' ? 'WebDAV' : 'Kindle') + ' 下载' : '已加入队列'))
      } else if (r) source(r)
      break
    case 'read':
      read(r, trigger)
      break
    case 'direct':
      if (r) direct(r)
      break
    case 'queue':
      close()
      if (r) enqueue([r], false, sourceChoice)
      toast('已加入缓存队列')
      break
    case 'drop':
      if (!r) break
      if (screen !== 'tasks') close()
      options.jobs = options.jobs.filter((k) => k !== r.key)
      if (!options.jobs.length) options.paused = false
      delete options.sources[r.key]
      save()
      if (active === r.key) send('abort')
      render(true)
      break
  }
}
let hold,
  drag,
  blockedUntil = 0,
  held = false,
  pointerDown = false,
  holdMoved = false,
  releasedAfterDown = false
document.addEventListener('click', (e) => {
  if (held || performance.now() < blockedUntil) return
  if (e.target.closest('[inert]')) return
  const b = e.target.closest('[data-act]')
  if (b && !b.disabled) act(b.dataset.act, b)
})
document.addEventListener('contextmenu', (e) => {
  if (!e.target.closest('input')) e.preventDefault()
})
document.addEventListener('pointerdown', (e) => {
  if (!e.isPrimary) { cancelHold(); return }
  pointerDown = true
  holdMoved = false
  releasedAfterDown = false
  held = false
  const { clientX: x, clientY: y } = e
  if (e.target.closest('.grip')) {
    drag = { y, time: performance.now(), dy: 0 }
    e.target.setPointerCapture(e.pointerId)
    panel.style.transition = 'none'
    return
  }
  const book = e.target.closest('.library [data-book]')
  if (!book || choosing || e.button !== 0) return
  cancelHold()
  hold = { x, y, id: book.dataset.book, timer: 0 }
  if (!nativeHold || e.pointerType === 'mouse') {
    hold.timer = setTimeout(() => selectHeldBook(x, y, false), 450)
  }
})
function selectHeldBook(x, y, fromNative = false) {
  if (choosing || app.inert || pages.length || !panel.inert || !reading || openPending) return false
  if (fromNative && (releasedAfterDown || holdMoved || (nativeHold && !pointerDown))) return false
  const book = document.elementFromPoint(x, y)?.closest('.library [data-book]')
  if (!book || (hold && hold.id !== book.dataset.book)) return false
  const target = byIndex.get(+book.dataset.book)
  cancelHold()
  if (pointerDown) held = true
  blockedUntil = performance.now() + 350
  if (!target || !eligiblePick(target)) {
    if (target) toast(lockReason(target))
    return false
  }
  act('pick:' + book.dataset.book, book)
  return choosing
}
window.shelfHold = (x, y) => selectHeldBook(x * innerWidth, y * innerHeight, true)
function cancelHold() {
  if (hold) clearTimeout(hold.timer)
  hold = null
}
document.addEventListener('pointermove', (e) => {
  if (!e.isPrimary) return
  if (hold && Math.hypot(e.clientX - hold.x, e.clientY - hold.y) > 9) {
    holdMoved = true
    cancelHold()
  }
  if (!drag) return
  drag.dy = Math.max(0, e.clientY - drag.y)
  panel.style.transform = 'translate3d(0,' + drag.dy + 'px,0)'
})
function release(e) {
  pointerDown = false
  releasedAfterDown = true
  if (held) {
    blockedUntil = performance.now() + 175
    held = false
  }
  cancelHold()
  if (!drag) return
  const dy = drag.dy,
    dt = performance.now() - drag.time
  drag = null
  panel.style.transition = ''
  panel.style.transform = ''
  if (dy > 6) blockedUntil = performance.now() + 250
  if (e.type === 'pointerup' && (dy > panel.offsetHeight * 0.28 || (dy > 24 && dy / dt > 0.6))) close()
}
document.addEventListener('pointerup', release)
document.addEventListener('pointercancel', release)
send('ready')
