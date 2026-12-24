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
const policies = [
  '仅手动',
  '最近在读 1 本',
  '最近在读 5 本',
  '最近在读 10 本',
  '指定书架分组',
  '全部书籍',
]
const policyShort = ['仅手动', '最近 1 本', '最近 5 本', '最近 10 本', '指定分组', '全部']
const tabs = ['全部', '已缓存', '在读', '已读完']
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
// Older WebViews do not reflect the initial inert attribute as a property.
panel.inert = true
const sorts = ['最近阅读', '书名排序', '阅读进度', '最近缓存'],
  launches = ['设备', '阅读', '上次']
const esc = (v) =>
  String(v ?? '').replace(
    /[&<>"']/g,
    (k) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[k],
  )
const send = (op, args = {}) => ShelfHost.send(JSON.stringify({ op, ...args }))
const options = { jobs: [], paused: false, policy: 0, group: '', skip: [], sort: 0 }
let startup = 0,
  reading = false,
  view = 'shelf',
  search = false,
  query = '',
  filter = '',
  stateTab = 0,
  taskTab = 0,
  choosing = false
let fonts = [],
  renewing = '',
  readingOrder = null,
  devices = [],
  profiles = [],
  rows = [],
  map = new Map(),
  groups = [],
  indices = new Map(),
  byIndex = new Map(),
  serial = 0
let active = '',
  autoOpen = '',
  failed = new Map(),
  progress = 0,
  refreshing = false,
  selected = new Set(),
  clearing = new Set()
let detail = '',
  draft = 0,
  draftGroup = '',
  davDevice = '',
  davEditProfile = '',
  manageSub = '',
  confirmFont = '',
  confirmUnlink = false,
  popTimer = 0,
  resizeTimer = 0,
  stageObserver = null,
  pinnedHeroKey = null,
  ticket = 0,
  timeout,
  shelfY = 0,
  screen = '',
  openPending = false
q('.nav-bar').innerHTML = navButtons
document.documentElement.dataset.theme = matchMedia('(prefers-color-scheme:dark)').matches ? 'dark' : 'light'
const save = () => send('prefs', { startup, options })
const device = (r) => devices.find((d) => d.device === r.device)
const label = (r) => esc(device(r)?.label || 'Kindle')
const ready = () => rows.filter((r) => r.ready)
const mb = (bytes) => (bytes / 1048576).toFixed(1)
const total = (list) => mb(list.reduce((n, r) => n + r.size, 0))
const pc = (r) => (r.pc === 100 ? '已读完' : r.pc ? r.pc + '%' : '未读')
const route = (r) => (device(r)?.live && !r.localOnly ? 'kindle' : r.cloud ? 'cloud' : '')
const via = (r) => (route(r) === 'cloud' ? 'WebDAV' : label(r))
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
let heightMotion
function sheet(html, name = '', update = false) {
  if (!update) ticket++
  clearTimeout(popTimer)
  clearTimeout(resizeTimer)
  stageObserver?.disconnect()
  stageObserver = null
  const wasManage = panel.classList.contains('is-manage')
  panel.classList.remove('is-manage')
  manageSub = ''
  confirmFont = ''
  confirmUnlink = false
  const old = q('.content'),
    wasOpen = panel.classList.contains('show') && !wasManage,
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
    ghost.inert = true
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
  panel.inert = false
  app.inert = dock.inert = true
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
  clearTimeout(popTimer)
  clearTimeout(resizeTimer)
  ticket++
  screen = detail = autoOpen = manageSub = confirmFont = davEditProfile = ''
  confirmUnlink = false
  if (drag) {
    drag = null
    panel.style.transition = panel.style.transform = ''
  }
  panel.inert = true
  app.inert = !reading
  dock.inert = false
  panel.classList.remove('show')
  q('.dim').classList.remove('show')
  panel.querySelectorAll('input').forEach((n) => (n.value = ''))
  nextCover()
}
function tab(next, init = false) {
  reading = next
  root.classList.toggle('reading', next)
  app.inert = !next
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
function go(target) {
  close()
  if (view === target) return
  const old = app.firstElementChild,
    dir = target === 'manager' ? 1 : -1
  if (view === 'shelf') shelfY = q('main')?.scrollTop || 0
  const y = old?.scrollTop || 0
  view = target
  choosing = false
  search = false
  query = ''
  selected.clear()
  render(false, view === 'shelf' ? shelfY : 0)
  if (old && !navReducedMotion.matches) {
    old.inert = true
    old.style.cssText = 'position:absolute;top:var(--top);right:0;bottom:0;left:0;pointer-events:none;z-index:1'
    app.after(old)
    old.scrollTop = y
    const a = motion(old, [{ opacity: 1 }, { opacity: 0, transform: 'translateX(' + -dir * 24 + 'px)' }], 175)
    if (a) a.onfinish = () => old.remove()
    else old.remove()
  }
  motion(
    app.firstElementChild,
    [
      { opacity: 0, transform: 'translateX(' + dir * 32 + 'px)' },
      { opacity: 1, transform: 'none' },
    ],
    275,
  )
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
    view !== 'shelf' ||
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
// Group only the visible shelf. Automatic downloads still follow timestamps.
const readingGroup = (r) => (r.pc === 100 ? 2 : r.pc > 0 ? 0 : 1)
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
  const score = (r) => (r.ready ? 4 : queued(r) ? 3 : route(r) === 'kindle' ? 2 : r.cloud ? 1 : 0)
  for (const r of rows) {
    if (!all && filter && r.device !== filter) continue
    const k = edition(r),
      prev = list.get(k)
    if (!prev || score(prev) < score(r)) list.set(k, r)
  }
  return [...list.values()]
}
function bookList() {
  const term = query.toLowerCase().trim(),
    hero = search ? null : heroBook(),
    heroEdition = hero ? edition(hero) : ''
  const matchesTab = (r) => [true, r.ready, r.pc > 0 && r.pc < 100, r.pc === 100][stateTab]
  const l = merged().filter(
    (r) =>
      (!hero || (r.key !== hero.key && edition(r) !== heroEdition)) &&
      (!search || (r.name + ' ' + r.author).toLowerCase().includes(term)) &&
      matchesTab(r),
  )
  if (options.sort === 0) l.sort((a, b) => readingGroup(a) - readingGroup(b) || recentFirst(a, b))
  if (options.sort === 1) l.sort((a, b) => a.name.localeCompare(b.name, 'zh-CN'))
  if (options.sort === 2) l.sort((a, b) => b.pc - a.pc)
  if (options.sort === 3) l.sort((a, b) => (b.cached || 0) - (a.cached || 0))
  // Retain the source slot through the refresh triggered by returning from
  // the reader. The next deliberate sort/filter/tab change releases it.
  if (readingOrder) l.sort((a, b) => (readingOrder.get(a.key) ?? Infinity) - (readingOrder.get(b.key) ?? Infinity))
  return { list: l, heroMatchesTab: hero && matchesTab(hero) }
}
function shelf() {
  let h = '<main class="library">'
  if (choosing) {
    h +=
      '<div class="line">' +
      btn('endPick', '', '取消', 'cancel') +
      '<h3 class="selection-title">选择缓存书籍</h3>' +
      btn('pickAll', '', '全选', 'cancel') +
      '</div>'
  } else {
    h +=
      '<div class="line topbar-wrap">' +
      '<div class="bar-normal">' +
      '<h1>阅读</h1>' +
      '<button type="button" class="naked-btn" data-act="find" aria-label="搜索">' +
      icon('search') +
      '</button>' +
      '<button type="button" class="naked-btn dlmini" data-act="manage" aria-label="阅读管理">' +
      '<svg class="ring-svg" viewBox="0 0 36 36" aria-hidden="true">' +
      '<circle class="ring-track" cx="18" cy="18" r="15.5"/>' +
      '<circle class="ring-val" cx="18" cy="18" r="15.5" stroke-dasharray="97.4" stroke-dashoffset="97.4"/>' +
      '</svg>' +
      icon('slider') +
      '<span class="ring-dot" aria-hidden="true"></span>' +
      '</button>' +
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
      '</div>' +
      '<div class="hero-collapse"><div class="hero-inner"></div></div>'
  }
  const source = devices.find((x) => x.device === filter)
  return (
    h +
    '<div class="row shelfhead"><h2 class="shelfHeading">' +
    (search ? '搜索结果' : '我的书架') +
    '</h2><small class="num"></small><span class="sp"></span>' +
    btn('sort', 'sort', sorts[options.sort], 'sort') +
    '</div>' +
    '<div class="row filters">' +
    tabs.map((name, i) => btn('tab:' + i, '', name, i === stateTab ? 'chosen' : '')).join('') +
    btn('devices', 'funnel', esc(source?.label), 'deviceFilter' + (source ? ' filtered' : ''), '按设备筛选') +
    '</div>' +
    '<div class="grid"></div><button class="snapshot" data-act="refresh">' +
    icon('sync') +
    snapshotText(source) +
    '</button></main>' +
    (choosing ? '<div class="pickFoot"></div>' : '')
  )
}
function bookCard(r, deferImage = false) {
  const locked = choosing && (r.ready || queued(r))
  const flag =
    choosing && !locked
      ? '<span class="checkcircle ' +
        (selected.has(r.key) ? 'checked' : '') +
        '">' +
        (selected.has(r.key) ? icon('done') : '') +
        '</span>'
      : !choosing && r.pc === 100
        ? '<span class="finished-mark"><span>已读完</span></span>'
        : ''
  const meta = locked
    ? r.ready
      ? '已缓存'
      : '已加入队列'
    : active === r.key
      ? '<span data-pct>' + progress + '%</span>'
      : r.pc > 0 && r.pc < 100 ? r.pc + '%' : ''
  const availability = r.ready || choosing || active === r.key ? '' :
    '<span class="availability" role="img" aria-label="' + (queued(r) ? '待缓存' : '未缓存') +
    '">' + icon(queued(r) ? 'clock' : 'tray') + '</span>'
  return (
    '<button class="book ' +
    (locked ? 'locked' : '') +
    '" ' +
    (locked ? 'disabled' : '') +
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
    availability +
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
    const top = grid.offsetTop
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
  const heroWrap = main.querySelector('.hero-collapse')
  if (heroWrap) resize.observe(heroWrap)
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
  const { list, heroMatchesTab } = bookList()
  shelfList = list
  main.querySelector('.num').textContent = list.length + (heroMatchesTab ? 1 : 0) + ' 本'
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
      const scopeParts = []
      if (search) {
        if (stateTab !== 0) scopeParts.push(tabs[stateTab])
        const activeDev = devices.find((d) => d.device === filter)
        if (activeDev) scopeParts.push(activeDev.label)
      }
      const allCount =
        search && scopeParts.length
          ? merged(true).filter((r) => (r.name + ' ' + r.author).toLowerCase().includes(term)).length
          : 0
      container.innerHTML =
        '<div class="empty gridEmpty">' +
        icon('book') +
        '<br>' +
        (search
          ? scopeParts.length
            ? '当前仅在「' + esc(scopeParts.join(' · ')) + '」中搜索'
            : '没有找到这本书'
          : heroMatchesTab
            ? '当前阅读的书已显示在上方'
            : rows.length
              ? '暂无符合条件的书籍'
              : devices.length
                ? '连接 Kindle 后可在这里浏览书架'
                : '先绑定一台 Kindle') +
        (search && scopeParts.length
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
  if (hero && needsCover(byIndex.get(+hero.dataset.book))) visibleObserver.observe(hero)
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
      circle.classList.toggle('checked', checked)
      circle.innerHTML = checked ? icon('done') : ''
    }
  }
  if (choosing) {
    const items = pickList()
    app.querySelector('.pickFoot').innerHTML =
      '<span>已选 ' +
      items.length +
      ' 本<small>' +
      total(items) +
      ' MB</small></span><button class="solid" data-act="review" ' +
      (!items.length ? 'disabled' : '') +
      '>批量缓存</button>'
    app.querySelector('[data-act="pickAll"]').textContent = shelfList.some(
      (r) => !r.ready && !queued(r) && !selected.has(r.key),
    )
      ? '全选'
      : '取消全选'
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
function syncManageBadge() {
  const btnEl = app.querySelector('.dlmini')
  if (!btnEl) return
  const qJobs = jobs()
  const hasFailed = qJobs.some((r) => failed.has(r.key))
  const downloading = Boolean(active && !options.paused && qJobs.some((r) => r.key === active))
  const hasPending = rows.some((r) => r.dirty)
  const ring = btnEl.querySelector('.ring-svg')
  const arc = btnEl.querySelector('.ring-val')
  const dot = btnEl.querySelector('.ring-dot')
  if (ring && arc) {
    ring.classList.toggle('show', downloading)
    if (downloading) {
      const pct = Math.max(8, progress || 0)
      arc.setAttribute('stroke-dashoffset', (97.4 * (1 - pct / 100)).toFixed(1))
    }
  }
  if (dot) {
    const showDot = hasFailed || (!downloading && (qJobs.length > 0 || hasPending))
    dot.classList.toggle('show', showDot)
    dot.classList.toggle('calm', !hasFailed)
  }
}
function setHtml(el, html) {
  if (el && el.dataset.sig !== html) {
    el.dataset.sig = html
    el.innerHTML = html
  }
}
function syncShelfChrome() {
  const source = devices.find((x) => x.device === filter)
  app.classList.toggle('is-searching', search && !choosing)
  app.classList.toggle('has-nav', !search && !choosing)
  dock.classList.toggle('hidden', search || choosing)
  const heading = app.querySelector('.shelfHeading')
  if (heading) heading.textContent = search ? '搜索结果' : '我的书架'
  app.querySelectorAll('.filters [data-act^="tab:"]').forEach((b) => {
    const chosen = Number(b.dataset.act.split(':')[1]) === stateTab
    b.classList.toggle('chosen', chosen)
    b.setAttribute('aria-pressed', String(chosen))
  })
  setHtml(app.querySelector('[data-act="sort"]'), icon('sort') + sorts[options.sort])
  const devBtn = app.querySelector('.deviceFilter')
  if (devBtn) {
    devBtn.hidden = devices.length < 2
    devBtn.classList.toggle('filtered', Boolean(source))
    setHtml(devBtn, icon('funnel') + esc(source?.label || ''))
  }
  setHtml(app.querySelector('.snapshot'), icon('sync') + snapshotText(source))
  const clrBtn = app.querySelector('.search-clear')
  if (clrBtn) clrBtn.classList.toggle('show', Boolean(query))
  setHtml(app.querySelector('.hero-inner'), feature())
  syncManageBadge()
}
function bindSearchInput() {
  const input = app.querySelector('.bar-search input')
  if (!input) return
  input.value = query
  input.oninput = () => {
    query = input.value
    const clrBtn = app.querySelector('.search-clear')
    if (clrBtn) clrBtn.classList.toggle('show', Boolean(query))
    grid(0)
  }
  input.onkeydown = (e) => {
    if (e.key === 'Enter') {
      e.preventDefault()
      input.blur()
    }
  }
}
function snapshotText(source = devices.find((x) => x.device === filter)) {
  const updated = Math.max(0, ...devices.filter((d) => !source || d === source).map((d) => d.updated || 0))
  return refreshing
    ? '正在更新书架'
    : updated
      ? '书架快照 · ' +
        new Date(updated).toLocaleString('zh-CN', {
          month: 'numeric',
          day: 'numeric',
          hour: '2-digit',
          minute: '2-digit',
        })
      : '更新书架'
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
function manageRootHtml() {
  return (
    '<div class="stack-stage">' +
    '<div class="stack-page page-root"><div class="page-body">' +
    '<div class="sheet-head"><h2>阅读管理</h2>' +
    '<button type="button" class="soft-close" data-act="close" aria-label="关闭">' + icon('close') + '</button></div>' +
    '<div class="collapse-box is-hidden" id="mQueueCollapse"><div>' +
    '<div class="block m-queue-block">' +
    '<div class="m-queue-head"><span id="mQueueLabel">正在缓存</span>' +
    '<div class="m-queue-acts">' +
    '<button type="button" class="text-btn muted" id="mQueuePause" data-act="pause">暂停</button>' +
    '<button type="button" class="text-btn err" data-act="clearJobs">清空</button>' +
    '</div></div><div id="mQueueList"></div></div></div></div>' +
    '<div class="block">' +
    '<button type="button" class="row-item" data-act="pick">' + icon('checkBox') +
    '<span>批量缓存</span>' + icon('right') + '</button>' +
    '<button type="button" class="row-item" id="mCleanBtn" data-act="clean">' + icon('layers') +
    '<span>清理缓存</span><span class="row-val" id="mBookCount"></span>' + icon('right') + '</button>' +
    '<button type="button" class="row-item" data-act="webdav">' + icon('cloud') + '<span>WebDAV</span>' +
    '<span class="row-val" id="mDavVal">未配置</span>' + icon('right') + '</button>' +
    '<div class="collapse-box is-hidden m-inner-collapse" id="mPendingCollapse"><div>' +
    '<button type="button" class="row-item m-pending-row" data-act="pending">' + icon('sync') + '<span>待同步</span>' +
    '<span class="row-val accent" id="mPendingVal"></span>' + icon('right') + '</button>' +
    '</div></div>' +
    '</div>' +
    '<div class="block">' +
    '<button type="button" class="row-item" data-act="moreSettings" aria-expanded="false" aria-controls="mMore">' +
    icon('slider') + '<span>更多设置</span>' + icon('down') + '</button>' +
    '<div id="mMore" hidden>' +
    '<button type="button" class="row-item" data-act="plans"><span>自动缓存</span>' +
    '<span class="row-val" id="mPolicyVal">仅手动</span>' + icon('right') + '</button>' +
    '<button type="button" class="row-item" id="mFontsRow" data-act="fonts" hidden><span>本地字体</span>' +
    '<span class="row-val" id="mFontsVal"></span>' + icon('right') + '</button>' +
    '<div class="row-item static"><span>启动页</span>' +
    '<div class="seg-rail" id="mSegRail" style="--idx:0"><div class="seg-thumb"></div>' +
    launches.map((s, i) => '<button type="button" data-act="launch:' + i + '">' + s + '</button>').join('') +
    '</div></div>' +
    '</div>' +
    '</div>' +
    '</div></div>' +
    '<div class="stack-page page-sub" inert><div class="page-body"></div></div>' +
    '</div>'
  )
}
function syncStageHeight(animate = false) {
  const stage = panel.querySelector('.stack-stage')
  if (!stage) return
  const page = stage.classList.contains('has-sub')
    ? stage.querySelector('.page-sub')
    : stage.querySelector('.page-root')
  const body = page?.querySelector('.page-body')
  if (!body) return
  const cs = getComputedStyle(document.documentElement)
  const topIn = parseFloat(cs.getPropertyValue('--system-top')) || 0
  const botIn = parseFloat(cs.getPropertyValue('--system-bottom')) || 0
  const maxPanel = Math.min(innerHeight * 0.84, innerHeight - topIn - 24)
  const maxStage = Math.max(180, maxPanel - panel.querySelector('.grip').offsetHeight - botIn)
  const targetH = Math.ceil(Math.min(body.offsetHeight + 20, maxStage))
  clearTimeout(resizeTimer)
  if (animate && !navReducedMotion.matches) {
    stage.classList.add('is-resizing')
    resizeTimer = setTimeout(() => stage.classList.remove('is-resizing'), 380)
  } else {
    stage.classList.remove('is-resizing')
  }
  stage.style.height = targetH + 'px'
}
function updateManageRoot() {
  if (!panel.classList.contains('is-manage') || !panel.querySelector('.page-root')) return
  const queue = jobs(),
    saved = ready(),
    dirtyCount = rows.filter((r) => r.dirty).length
  const qBox = panel.querySelector('#mQueueCollapse')
  if (qBox) {
    qBox.inert = !queue.length
    qBox.classList.toggle('is-hidden', !queue.length)
    panel.querySelector('#mQueueLabel').textContent = options.paused ? '已暂停' : '正在缓存 · ' + queue.length
    panel.querySelector('#mQueuePause').textContent = options.paused ? '继续' : '暂停'
    panel.querySelector('#mQueueList').innerHTML = queue.map(queueRow).join('')
  }
  panel.querySelector('[data-act="pick"]').hidden = !shelfList.some((r) => !r.ready && !queued(r))
  panel.querySelector('#mCleanBtn').hidden = !saved.length
  panel.querySelector('#mBookCount').textContent = saved.length + ' 本 · ' + total(saved) + ' MB'
  panel.querySelector('#mPolicyVal').textContent =
    options.policy === 4 ? options.group || '指定分组' : policyShort[options.policy] || '仅手动'
  const fontsRow = panel.querySelector('#mFontsRow')
  fontsRow.hidden = !fonts.length
  panel.querySelector('#mFontsVal').textContent = fonts.length ? total(fonts) + ' MB' : ''
  panel.querySelector('#mDavVal').textContent =
    profiles.some((p) => p.dual) ? '已开启' : profiles.length ? profiles.length + ' 个书库' : '未配置'
  const pBox = panel.querySelector('#mPendingCollapse')
  pBox.inert = !dirtyCount
  pBox.classList.toggle('is-hidden', !dirtyCount)
  panel.querySelector('#mPendingVal').textContent = dirtyCount + ' 本'
  const rail = panel.querySelector('#mSegRail')
  rail.style.setProperty('--idx', String(startup))
  rail.querySelectorAll('button').forEach((b, i) => b.classList.toggle('on', i === startup))
}
function openManage() {
  clearTimeout(popTimer)
  heightMotion?.cancel()
  detail = autoOpen = confirmFont = davEditProfile = ''
  confirmUnlink = false
  manageSub = ''
  screen = 'manage'
  if (!panel.classList.contains('is-manage') || !panel.querySelector('.stack-stage')) {
    stageObserver?.disconnect()
    const old = q('.content')
    const next = document.createElement('div')
    next.className = 'content'
    next.innerHTML = manageRootHtml()
    old.replaceWith(next)
    panel.classList.add('is-manage')
    const rootBody = panel.querySelector('.page-root > .page-body')
    if (rootBody && window.ResizeObserver) {
      stageObserver = new ResizeObserver(() => {
        const st = panel.querySelector('.stack-stage')
        if (!manageSub && st && !st.classList.contains('is-resizing') && panel.classList.contains('show'))
          syncStageHeight(false)
      })
      stageObserver.observe(rootBody)
    }
  }
  const stage = panel.querySelector('.stack-stage')
  stage.classList.remove('has-sub')
  const rootPage = stage.querySelector('.page-root')
  rootPage.inert = false
  rootPage.scrollTop = 0
  rootPage.querySelector('#mMore').hidden = true
  rootPage.querySelector('[data-act="moreSettings"]').setAttribute('aria-expanded', 'false')
  stage.querySelector('.page-sub').inert = true
  updateManageRoot()
  syncStageHeight(false)
  if (!panel.classList.contains('show')) void panel.offsetHeight
  panel.inert = false
  app.inert = dock.inert = true
  panel.classList.add('show')
  q('.dim').classList.add('show')
}
function pushSub(name, html, update = false) {
  if (!update) ticket++
  clearTimeout(popTimer)
  if (!panel.classList.contains('is-manage') || !panel.querySelector('.stack-stage')) openManage()
  const stage = panel.querySelector('.stack-stage'),
    rootEl = stage.querySelector('.page-root'),
    subEl = stage.querySelector('.page-sub'),
    subBody = subEl.querySelector('.page-body'),
    scroll = update ? subEl.scrollTop : 0,
    alreadyInSub = stage.classList.contains('has-sub')
  manageSub = name
  screen = name
  detail = autoOpen = ''
  subBody.innerHTML = html
  subEl.scrollTop = scroll
  subEl.inert = false
  rootEl.inert = true
  if (!alreadyInSub && !navReducedMotion.matches) void subEl.offsetWidth
  stage.classList.add('has-sub')
  syncStageHeight(true)
}
function popSub() {
  const stage = panel.querySelector('.stack-stage')
  if (!stage) return close()
  confirmFont = ''
  confirmUnlink = false
  davEditProfile = ''
  manageSub = ''
  screen = 'manage'
  ticket++
  const rootEl = stage.querySelector('.page-root'),
    subEl = stage.querySelector('.page-sub'),
    subBody = subEl.querySelector('.page-body')
  rootEl.inert = false
  subEl.inert = true
  stage.classList.remove('has-sub')
  updateManageRoot()
  syncStageHeight(true)
  popTimer = setTimeout(() => {
    if (!manageSub && !stage.classList.contains('has-sub') && subBody) subBody.innerHTML = ''
  }, 380)
}
const subHead = (title, backAct = 'popSub', extra = '') =>
  '<div class="sheet-head is-sub">' +
  '<button type="button" class="naked-btn sub-back" data-act="' + backAct + '" aria-label="返回">' +
  icon('left') + '</button><h2 class="cut">' + title + '</h2>' + extra + '</div>'
function syncOpenManage() {
  if (panel.inert || !panel.classList.contains('is-manage')) return
  updateManageRoot()
  if (manageSub === 'clean') cleanMenu(true)
  else if (manageSub === 'fonts') {
    if (!fonts.length) popSub()
    else fontsMenu(true)
  } else if (manageSub === 'pending') {
    if (!rows.some((r) => r.dirty)) popSub()
    else pendingMenu(true)
  }
}
function render(keep = false, restoreY = 0) {
  const hasShelf = Boolean(app.querySelector('.library'))
  const sameMode = hasShelf && Boolean(app.querySelector('.pickFoot')) === choosing
  if (keep && sameMode) {
    syncShelfChrome()
    grid()
    syncOpenManage()
    return
  }
  const y = keep ? app.querySelector('main')?.scrollTop || 0 : restoreY
  releaseGrid?.()
  app.innerHTML = shelf()
  syncShelfChrome()
  bindSearchInput()
  grid(y)
  syncOpenManage()
}

const pickList = () => rows.filter((r) => selected.has(r.key) && !r.ready && !queued(r))
function enqueue(list, open = false) {
  const keys = list.filter((r) => !r.ready).map((r) => r.key)
  if (!keys.length) return
  keys.forEach((k) => failed.delete(k))
  options.skip = options.skip.filter((k) => !keys.includes(k))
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
  const r = jobs().find((r) => !r.ready && route(r) && !failed.has(r.key))
  if (!r) return
  active = r.key
  progress = 0
  send('fetch', { key: active, cloud: route(r) === 'cloud' })
}
function plan() {
  if (!options.policy) return
  const candidates = merged(true).filter((r) => device(r)?.live && !r.localOnly)
  let choices = candidates
  if (options.policy === 4)
    choices = candidates.filter((r) =>
      device(r)?.groups?.some((g) => g.name === options.group && r.groups?.includes(g.id)),
    )
  if (options.policy <= 3)
    choices = candidates.filter((r) => r.last && r.pc < 100).slice(0, [0, 1, 5, 10][options.policy])
  enqueue(choices.filter((r) => !queued(r) && !options.skip.includes(r.key)))
}
function state(data) {
  fonts = data.fonts || []
  devices = data.devices
  profiles = data.profiles
  if (filter && !devices.some((d) => d.device === filter)) filter = ''
  groups = [...new Set(devices.flatMap((d) => (d.groups || []).map((g) => g.name)))]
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
  if (view === 'shelf') {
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
  const source = tile?.isConnected ? tile : app.querySelector('.grid [data-book="' + r.i + '"]')
  send('open', { key: r.key, cover: coverBounds(source?.querySelector('.cover')) })
}
function read(r, trigger) {
  if (!r || openPending) return
  if (r.ready) return openBook(r, trigger)
  if (queued(r) || !route(r)) {
    source(r)
    return
  }
  direct(r)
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
function source(r, update = false) {
  const run = active === r.key,
    error = failed.get(r.key)
  const sources = rows.filter((x) => edition(x) === edition(r))
  const desc = r.ready
    ? r.dirty
      ? '有阅读记录待同步'
      : '可离线阅读'
    : error
      ? esc(error)
      : run
        ? '正在下载'
        : queued(r) && options.paused
          ? '缓存已暂停'
          : route(r)
            ? '可从 ' + via(r) + ' 下载'
            : '等待 ' + label(r) + ' 上线'
  let actions = r.ready
    ? btn('read:' + r.i, '', '继续阅读', 'primary') +
      (route(r) === 'kindle'
        ? btn('renew:' + r.i, 'sync', renewing === r.key ? '正在更新…' : '更新离线缓存', 'minor')
        : '')
    : (route(r) ? btn('direct:' + r.i, '', error ? '重试并阅读' : '下载并阅读', 'primary') : '') +
      (queued(r)
        ? btn('drop:' + r.i, '', '取消缓存任务', 'minor')
        : btn(
            'queue:' + r.i,
            'clock',
            route(r) ? '仅缓存到手机' : '加入待缓存',
            route(r) ? 'minor' : 'primary',
          ))
  sheet(
    head(r) +
      '<div class="statusline"><h3>' +
      desc +
      '</h3>' +
      (run ? progressBar() : '') +
      '</div>' +
      sources
        .filter((x) => x !== r)
        .map((x) => opt('source:' + x.i, 'device', label(x), pc(x)))
        .join('') +
      actions,
    'source',
    update,
  )
  detail = r.key
}
function direct(r) {
  if (r.ready) return read(r)
  if (active !== r.key) progress = 0
  sheet(
    head(r) +
      '<div class="statusline"><h3>正在从 ' +
      via(r) +
      ' 获取原书</h3>' +
      progressBar() +
      '</div>' +
      btn('close', '', '留在队列中', 'primary') +
      btn('drop:' + r.i, '', '取消下载', 'minor'),
    'direct',
  )
  enqueue([r], true)
}
function cleanMenu(update = false) {
  const saved = ready(),
    eligible = saved.filter((r) => !protectedCopy(r)),
    finishedEligible = eligible.filter((r) => r.pc === 100)
  clearing = new Set(eligible.filter((r) => clearing.has(r.key)).map((r) => r.key))
  const allFin = finishedEligible.length > 0 && finishedEligible.every((r) => clearing.has(r.key)),
    allElig = eligible.length > 0 && eligible.every((r) => clearing.has(r.key))
  pushSub(
    'clean',
    subHead('清理缓存') +
      '<div class="row quickClean">' +
      '<button type="button" data-act="finished" class="soft-btn ' +
      (allFin ? 'on' : 'neutral') +
      '"' +
      (finishedEligible.length ? '' : ' disabled') +
      '>已读完</button>' +
      '<button type="button" data-act="selectClean" class="soft-btn ' +
      (allElig ? 'on' : 'neutral') +
      '"' +
      (eligible.length ? '' : ' disabled') +
      '>全部可清理</button>' +
      '</div>' +
      '<div class="block">' +
      saved
        .map(
          (r) =>
            '<button type="button" class="row-item" data-act="purgePick:' +
            r.i +
            '" ' +
            (protectedCopy(r) ? 'disabled' : '') +
            '><span class="cut flex">' +
            esc(r.name) +
            '</span><span class="row-val">' +
            (protectedCopy(r) ? (r.dirty ? '待同步' : '已保护') : mb(r.size) + ' MB') +
            '</span><span class="chk ' +
            (clearing.has(r.key) ? 'on' : '') +
            '">' +
            icon('done') +
            '</span></button>',
        )
        .join('') +
      '</div>' +
      '<button type="button" data-act="purge" class="primary-btn m-sticky-cta" ' +
      (!clearing.size ? 'disabled' : '') +
      '>' +
      (clearing.size
        ? '清理 ' + clearing.size + ' 本 · ' + total(eligible.filter((r) => clearing.has(r.key))) + ' MB'
        : '选择要清理的书籍') +
      '</button>',
    update,
  )
}
function plans(update = false) {
  pushSub(
    'plans',
    subHead('自动缓存') +
      '<div class="block">' +
      policies
        .map(
          (name, i) =>
            '<button type="button" class="row-item' +
            (i === draft ? ' is-picked' : '') +
            '" data-act="plan:' +
            i +
            '"><span class="flex">' +
            name +
            '</span>' +
            (i === draft ? icon('done') : '') +
            '</button>',
        )
        .join('') +
      '</div>' +
      (draft === 4
        ? '<div class="row quickClean">' +
          (groups
            .map(
              (g, i) =>
                '<button type="button" data-act="group:' +
                i +
                '" class="soft-btn ' +
                (draftGroup === g ? 'on' : 'neutral') +
                '">' +
                esc(g) +
                '</button>',
            )
            .join('') || '<span class="row-val">暂无书架分组</span>') +
          '</div>' +
          '<button type="button" data-act="savePlan" class="primary-btn">保存</button>'
        : ''),
    update,
  )
}
function fontsMenu(update = false) {
  pushSub(
    'fonts',
    subHead('本地字体') +
      '<div class="block">' +
      fonts
        .map((f, i) => {
          const armed = confirmFont === f.name
          return (
            '<div class="row-item static"><span class="cut flex">' +
            esc(f.displayName || f.name) +
            '</span><span class="row-val m-font-sz">' +
            mb(f.size) +
            ' MB</span>' +
            (armed
              ? '<button type="button" class="soft-btn err" data-act="removeFont:' + i + '">确认移除</button>'
              : '<button type="button" class="text-btn err" data-act="font:' + i + '">移除</button>') +
            '</div>'
          )
        })
        .join('') +
      '</div>',
    update,
  )
}
function pendingMenu(update = false) {
  const list = rows.filter((r) => r.dirty)
  pushSub(
    'pending',
    subHead('待同步') +
      '<div class="block">' +
      list
        .map(
          (r) =>
            '<div class="row-item static"><span class="cut flex">' +
            esc(r.name) +
            '</span><span class="row-val m-font-sz">' +
            esc(r.dirtyLabel || '待同步') +
            '</span><button type="button" class="soft-btn" data-act="read:' +
            r.i +
            '">打开</button></div>',
        )
        .join('') +
      '</div>',
    update,
  )
}
function davMenu() {
  if (devices.length === 1) return davFor(0)
  confirmUnlink = false
  davEditProfile = ''
  pushSub(
    'dav',
    subHead('WebDAV') +
      (devices.length
        ? '<div class="block">' +
          devices
            .map((d, i) => {
              const linked = profiles.find((p) => p.id === d.profile)
              const status = linked ? (linked.dual ? '已开启' : '仅原书') : '未配置'
              return (
                '<button type="button" class="row-item" data-act="davFor:' +
                i +
                '"><span class="cut flex">' +
                esc(d.label) +
                '</span><span class="row-val">' +
                status +
                '</span>' +
                icon('right') +
                '</button>'
              )
            })
            .join('') +
          '</div>'
        : '<p class="m-empty">请先在设备页绑定 Kindle</p>'),
  )
}
function davFor(i, importedCfg = null, update = false) {
  const d = devices[i]
  if (!d) {
    popSub()
    return
  }
  davDevice = d.device
  const linked = profiles.find((p) => p.id === d.profile)
  const cfg = importedCfg || linked || {}
  const editingExisting = !importedCfg && Boolean(linked?.id)
  davEditProfile = editingExisting ? linked.id : ''
  if (!update) confirmUnlink = false
  const field = (k, name, value, placeholder = '', type = 'text') =>
    '<label class="field-row"><span>' +
    name +
    '</span><input name="' +
    k +
    '" type="' +
    type +
    '" value="' +
    esc(value) +
    '" placeholder="' +
    placeholder +
    '" autocomplete="off" autocapitalize="off" spellcheck="false"><span></span></label>'
  const others = profiles
    .map((p, j) =>
      p === linked
        ? ''
        : '<button type="button" class="row-item" data-act="reuse:' +
          j +
          '"><span class="cut flex">' +
          (p.dual ? '复用已有书库与同步' : '复用已有书库') +
          '</span><span class="row-val">' +
          esc(p.user) +
          '</span>' +
          icon('right') +
          '</button>',
    )
    .filter(Boolean)
    .join('')
  const importBtn =
    '<button type="button" class="text-btn dav-import" data-act="import"' +
    (d.live ? '' : ' disabled') +
    '>从 Kindle 导入</button>'
  pushSub(
    'davFor',
    subHead(devices.length > 1 ? esc(d.label) : 'WebDAV', devices.length > 1 ? 'webdav' : 'popSub', importBtn) +
      '<div class="block davFields">' +
      field('url', '地址', cfg.url, 'https://', 'url') +
      field('dir', '目录', cfg.dir ?? 'legado/books') +
      field('user', '账号', cfg.user, 'WebDAV 账号') +
      '<label class="field-row"><span>密码</span><input name="password" type="password" value="" placeholder="' +
      (editingExisting ? '留空沿用旧密码' : '密码或授权码') +
      '" autocomplete="off" autocapitalize="off" spellcheck="false">' +
      '<button type="button" class="naked-btn davEye" data-act="togglePwd" aria-label="显示密码">' +
      icon('eye') +
      '</button></label>' +
      '</div>' +
      '<div class="block"><label class="row-item static davSync"><span>阅读同步</span>' +
      '<input type="checkbox" role="switch" name="dual" ' +
      (cfg.dual ? 'checked' : '') +
      '></label></div>' +
      (others ? '<div class="block">' + others + '</div>' : '') +
      '<p class="error" role="alert"></p>' +
      '<button type="button" data-act="verify" class="primary-btn">保存</button>' +
      (linked
        ? '<div class="dav-foot">' +
          (confirmUnlink
            ? '<button type="button" data-act="remove" class="soft-btn err">确认解除关联</button>'
            : '<button type="button" data-act="unlink" class="text-btn err">解除关联</button>') +
          '</div>'
        : ''),
    update,
  )
}
function davRequest(op, args = {}) {
  const scope = panel.querySelector('.page-sub') || panel.querySelector('.content')
  const error = scope?.querySelector('.error')
  if (error) error.textContent = ''
  const trigger = scope?.querySelector('[data-act="' + (op === 'import' ? 'import' : 'verify') + '"]')
  if (trigger) {
    trigger.textContent = op === 'import' ? '导入中…' : '保存中…'
    trigger.disabled = true
  }
  scope?.querySelectorAll('.row-item, .dav-import, [data-act="unlink"], [data-act="remove"]').forEach((n) => (n.disabled = true))
  send(op, { device: davDevice, ticket: ++ticket, ...args })
}
function result(r) {
  if (r.op === 'fetch') {
    if (active !== r.key) return
    if (r.cached && map.has(r.key)) {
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
  } else if (r.op === 'removeFont') {
    toast(r.error || '已移除本地字体')
  } else if (r.op === 'configure' || r.op === 'import') {
    refreshing = false
    root.classList.remove('refreshing')
    if (ticket === r.ticket) {
      if (r.error) {
        const scope = panel.querySelector('.page-sub') || panel.querySelector('.content')
        scope?.querySelectorAll('.row-item, [data-act="unlink"], [data-act="remove"]').forEach((n) => (n.disabled = false))
        const imp = scope?.querySelector('.dav-import')
        if (imp) {
          imp.textContent = '从 Kindle 导入'
          imp.disabled = !devices.find((d) => d.device === davDevice)?.live
        }
        const button = scope?.querySelector('[data-act="verify"]')
        if (button) {
          button.textContent = '保存'
          button.disabled = false
        }
        const msg = scope?.querySelector('.error')
        if (msg) msg.textContent = r.error
        syncStageHeight(true)
      } else if (r.op === 'import') {
        const idx = devices.findIndex((d) => d.device === davDevice)
        if (idx >= 0) davFor(idx, r.config, true)
        toast('已读取配置，请填写密码')
      } else {
        close()
        toast(r.warning || '书库设置已更新')
      }
    }
  } else if (r.op === 'refresh') {
    refreshing = false
    root.classList.remove('refreshing')
    if (!options.paused) failed.clear()
    if (r.error) toast(r.error)
    plan()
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
      Object.assign(options, payload.options)
      startup = payload.startup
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
    case 'progress':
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
      root.classList.add('refreshing')
      render(true)
      break
    case 'stop':
      renewing = ''
      pendingCover = ''
      seenCovers.clear()
      active = ''
      pinnedHeroKey = null
      refreshing = openPending = false
      root.classList.remove('refreshing')
      if (['direct', 'davForm', 'davFor'].includes(screen)) close()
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
  if (!panel.inert) {
    if (screen === 'davFor' && confirmUnlink) {
      confirmUnlink = false
      const idx = devices.findIndex((d) => d.device === davDevice)
      if (idx >= 0) davFor(idx, null, true)
    } else if (screen === 'davFor' && devices.length > 1) davMenu()
    else if (manageSub) popSub()
    else close()
  } else if (choosing) act('endPick')
  else if (search) act('cancel')
  else tab(false)
}
function toggle(set, k) {
  if (set.has(k)) set.delete(k)
  else set.add(k)
}
function act(action, trigger) {
  if (openPending?.waiting) return
  const [key, id] = action.split(':'),
    n = Number(id),
    r = byIndex.get(n)
  if (['home','manage','refresh','filter','order','tab','find','cancel','pick'].includes(key)) readingOrder = null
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
      openManage()
      break
    case 'popSub':
      popSub()
      break
    case 'renew':
      if (renewing || !r?.ready || route(r) !== 'kindle') break
      renewing = r.key
      source(r, true)
      send('renew', { key: r.key })
      break
    case 'fonts':
      confirmFont = ''
      fontsMenu()
      break
    case 'font':
      if (fonts[n]) {
        confirmFont = fonts[n].name
        fontsMenu(true)
      }
      break
    case 'removeFont':
      if (manageSub === 'fonts' && fonts[n]?.name === confirmFont) {
        send('removeFont', { name: fonts[n].name })
        confirmFont = ''
      }
      break
    case 'refresh':
      if (!refreshing) {
        seenCovers.clear()
        send('refresh')
      }
      break
    case 'moreSettings': {
      const more = panel.querySelector('#mMore')
      more.hidden = !more.hidden
      trigger.setAttribute('aria-expanded', String(!more.hidden))
      syncStageHeight(true)
      if (!more.hidden) {
        const page = panel.querySelector('.page-root')
        page.scrollTop = page.scrollHeight
      }
      break
    }
    case 'launch':
      startup = n
      save()
      updateManageRoot()
      break
    case 'pending':
      pendingMenu()
      break
    case 'webdav':
      davMenu()
      break
    case 'davFor':
      davFor(n)
      break
    case 'togglePwd': {
      const inp = q('.page-sub input[name="password"]')
      const eye = q('.page-sub .davEye')
      if (!inp || !eye) break
      const showing = inp.type === 'text'
      inp.type = showing ? 'password' : 'text'
      eye.setAttribute('aria-label', showing ? '显示密码' : '隐藏密码')
      eye.innerHTML = icon(showing ? 'eye' : 'eyeOff')
      break
    }
    case 'import':
      davEditProfile = ''
      davRequest('import')
      break
    case 'reuse':
      davRequest('configure', { profile: profiles[n].id })
      break
    case 'unlink': {
      confirmUnlink = true
      const idx = devices.findIndex((d) => d.device === davDevice)
      if (idx >= 0) davFor(idx, null, true)
      break
    }
    case 'remove':
      if (!confirmUnlink) break
      davRequest('configure', { remove: true })
      break
    case 'verify': {
      const scope = panel.querySelector('.page-sub') || panel.querySelector('.content')
      const form = Object.fromEntries(
        [...scope.querySelectorAll('input')].map((i) => [i.name, i.value]),
      )
      form.dual = scope.querySelector('input[name="dual"]').checked
      if (davEditProfile) form.editProfile = davEditProfile
      if (!/^https:\/\//i.test(form.url.trim())) {
        scope.querySelector('.error').textContent = '请填写 HTTPS 地址'
        syncStageHeight(true)
        return
      }
      davRequest('configure', form)
      break
    }
    case 'clean':
      clearing.clear()
      cleanMenu()
      break
    case 'finished': {
      const fin = ready()
        .filter((r) => !protectedCopy(r) && r.pc === 100)
        .map((r) => r.key)
      const allSelected = fin.length > 0 && fin.every((k) => clearing.has(k))
      for (const k of fin) {
        if (allSelected) clearing.delete(k)
        else clearing.add(k)
      }
      cleanMenu(true)
      break
    }
    case 'selectClean': {
      const eligibleKeys = ready()
        .filter((r) => !protectedCopy(r))
        .map((r) => r.key)
      const allSelected = eligibleKeys.length > 0 && eligibleKeys.every((k) => clearing.has(k))
      clearing = allSelected ? new Set() : new Set(eligibleKeys)
      cleanMenu(true)
      break
    }
    case 'purgePick':
      if (r && !protectedCopy(r)) {
        toggle(clearing, r.key)
        cleanMenu(true)
      }
      break
    case 'purge':
      options.skip = [...new Set([...options.skip, ...clearing])]
      save()
      send('clean', { keys: [...clearing] })
      popSub()
      break
    case 'plans':
      draft = options.policy
      draftGroup = options.group || groups[0] || ''
      plans()
      break
    case 'plan':
      draft = n
      if (n !== 4) {
        options.policy = n
        options.skip = []
        save()
        plan()
        plans(true)
        updateManageRoot()
        if (navReducedMotion.matches) popSub()
        else setTimeout(() => { if (manageSub === 'plans') popSub() }, 150)
      } else {
        plans(true)
      }
      break
    case 'group':
      draftGroup = groups[n]
      plans(true)
      break
    case 'savePlan':
      if (draft === 4 && !groups.includes(draftGroup)) {
        toast('请选择分组')
        return
      }
      options.policy = draft
      options.group = draftGroup
      options.skip = []
      save()
      plan()
      popSub()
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
    case 'sort':
      sheet(
        '<h2>书架排序</h2>' +
          sorts
            .map((s, i) => opt('order:' + i, '', s, '', options.sort === i ? 'checked' : 'choice'))
            .join(''),
      )
      break
    case 'order':
      options.sort = n
      save()
      close()
      render(true)
      break
    case 'tab':
      if (stateTab === n) break
      stateTab = n
      render(true)
      break
    case 'find': {
      search = true
      query = ''
      const inp = app.querySelector('.bar-search input')
      if (inp && !choosing) {
        inp.value = ''
        syncShelfChrome()
        grid(0)
        inp.focus()
      } else {
        render()
        app.querySelector('.bar-search input')?.focus()
      }
      break
    }
    case 'clearFind': {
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
      stateTab = 0
      filter = ''
      render(true)
      break
    case 'cancel': {
      search = false
      query = ''
      const inp = app.querySelector('.bar-search input')
      if (inp && !choosing) {
        inp.value = ''
        inp.blur()
        syncShelfChrome()
        grid(0)
      } else render()
      break
    }
    case 'pick':
      close()
      search = false
      query = ''
      choosing = true
      selected.clear()
      render()
      break
    case 'endPick':
      choosing = false
      selected.clear()
      render()
      break
    case 'choose':
      if (r && !r.ready && !queued(r)) {
        toggle(selected, r.key)
        updateSelection(true)
      }
      break
    case 'pickAll': {
      const l = shelfList.filter((r) => !r.ready && !queued(r)),
        all = l.every((r) => selected.has(r.key))
      for (const r of l) {
        if (all) selected.delete(r.key)
        else selected.add(r.key)
      }
      updateSelection(true)
      break
    }
    case 'review': {
      const l = pickList(),
        count = l.filter(route).length
      sheet(
        '<h2>缓存 ' +
          l.length +
          ' 本 · ' +
          total(l) +
          ' MB</h2><p>' +
          count +
          ' 本可下载，' +
          (l.length - count) +
          ' 本等待连接。</p>' +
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
          btn('commit', '', '确认缓存', 'primary') +
          btn('close', '', '返回选择', 'minor'),
      )
      break
    }
    case 'commit': {
      const l = pickList()
      choosing = false
      selected.clear()
      close()
      render()
      enqueue(l)
      openManage()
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
      options.skip = [...new Set([...options.skip, ...options.jobs])]
      options.jobs = []
      options.paused = false
      failed.clear()
      save()
      if (active) send('abort')
      render(true)
      toast('已清空队列')
      break
    case 'source':
      if (r) source(r)
      break
    case 'read':
      read(r, trigger)
      break
    case 'direct':
      if (r) direct(r)
      break
    case 'queue':
      close()
      if (r) enqueue([r])
      toast('已加入缓存队列')
      break
    case 'drop':
      if (!r) break
      if (!panel.classList.contains('is-manage')) close()
      options.jobs = options.jobs.filter((k) => k !== r.key)
      if (!options.jobs.length) options.paused = false
      options.skip.push(r.key)
      save()
      if (active === r.key) send('abort')
      render(true)
      break
  }
}
let hold,
  drag,
  blockedUntil = 0,
  held = false
document.addEventListener('click', (e) => {
  if (performance.now() < blockedUntil) return
  const b = e.target.closest('[data-act]')
  if (b && !b.disabled) act(b.dataset.act, b)
})
document.addEventListener('contextmenu', (e) => {
  if (!e.target.closest('input')) e.preventDefault()
})
document.addEventListener('pointerdown', (e) => {
  if (!e.isPrimary) return
  const { clientX: x, clientY: y } = e
  if (e.target.closest('.grip')) {
    drag = { y, time: performance.now(), dy: 0 }
    e.target.setPointerCapture(e.pointerId)
    panel.style.transition = 'none'
    return
  }
  const book = e.target.closest('[data-book]')
  if (!book || choosing) return
  hold = {
    x,
    y,
    timer: setTimeout(() => {
      if (!book.isConnected) return
      held = true
      act('source:' + book.dataset.book)
    }, 450),
  }
})
function cancelHold() {
  if (hold) clearTimeout(hold.timer)
  hold = null
}
document.addEventListener('pointermove', (e) => {
  if (!e.isPrimary) return
  if (hold && Math.hypot(e.clientX - hold.x, e.clientY - hold.y) > 9) cancelHold()
  if (!drag) return
  drag.dy = Math.max(0, e.clientY - drag.y)
  panel.style.transform = 'translate3d(0,' + drag.dy + 'px,0)'
})
function release(e) {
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
