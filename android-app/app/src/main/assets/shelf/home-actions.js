function queueRow(r) {
  const running = active === r.key,
    isFailed = !r.ready && !running && failed.has(r.key)
  const status = running
    ? '<span class="q-bar"><span data-transfer style="--pc:' + progress + '%"></span></span>'
    : isFailed
      ? '<span class="q-err cut">' + esc(failed.get(r.key)) + '</span>'
      : '<span class="q-wait cut">' + (options.paused ? '已暂停' : kindle(r) ? '等待下载' : '等待上线') + '</span>'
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
function enqueue(list, open = false) {
  const keys = list.filter((r) => !r.ready).map((r) => r.key)
  if (!keys.length) return
  keys.forEach((k) => failed.delete(k))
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
  const r = jobs().find(r => !r.ready && !failed.has(r.key) && kindle(r))
  if (!r) return
  active = r.key
  progress = 0
  send('fetch', { key: active })
}
function state(data) {
  devices = data.devices || []
  if (devices.length < 2 || !devices.some((d) => d.device === filter)) filter = ''
  rows = (data.rows || []).sort(recentFirst)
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
  const note = failed.get(r.key) || (kindle(r) ? '本机尚未缓存，下载后即可离线阅读。' : '暂时无法下载，可加入队列等待连接。')
  const controls = r.ready
    ? btn('read:' + r.i, '', '继续阅读', 'primary-btn') +
      (kindle(r) ? btn('renew:' + r.i, '', renewing ? '更新中…' : '从 Kindle 更新缓存', 'minor') : '')
    : '<p class="explain">' + esc(note) + '</p>' +
      (kindle(r) ? '<div class="origin"><span>下载来源</span><strong>' + label(r) + '</strong></div>' +
        btn('direct:' + r.i, '', '下载并阅读', 'primary-btn') : '') +
      btn('queue:' + r.i, '', kindle(r) ? '仅缓存到手机' : '加入待缓存', kindle(r) ? 'minor' : 'primary-btn')
  sheet(head(r) + controls, 'source', update)
  detail = r.key
}
function direct(r) {
  if (r.ready) return read(r)
  if (active !== r.key) progress = 0
  sheet(head(r) + '<div class="statusline"><h3 id="originLabel">' +
    (active && active !== r.key ? '等待下载' : '正在从 ' + label(r) + ' 下载') +
    '</h3>' + progressBar() + '</div>' +
    btn('close', '', '留在队列中', 'primary-btn') + btn('drop:' + r.i, '', '取消下载', 'minor'), 'direct')
  enqueue([r], true)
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
  } else if (r.op === 'refresh') {
    refreshing = false
    if (r.manual) endPull('refresh', !r.error)
    if (!options.paused && !r.error) failed.clear()
    if (r.error) toast(r.error)
    // Native has already published the refreshed rows. Don't lay out that grid twice.
    if (!options.jobs.length) {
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
      if (payload.options?.jobs?.length && (!payload.options.policy || payload.options.sources)) {
        options.jobs = payload.options.jobs
        options.paused = !!payload.options.paused
      }
      startup = payload.startup
      if (payload.options?.sources || !payload.options) save()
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
      break
    case 'result':
      result(payload)
      break
    case 'refreshing':
      refreshing = true
      break
    case 'stop':
      renewing = ''
      pendingCover = ''
      seenCovers.clear()
      active = ''
      pinnedHeroKey = null
      refreshing = openPending = false
      cancelPullImmediate()
      if (!panel.inert) close()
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
  else if (choosing) act('endPick')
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
  if (['home','filter','find','cancel','pick','enterPick'].includes(key)) readingOrder = null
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
    case 'tasks':
      taskSheet()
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
        count = l.filter(kindle).length
      if (!l.length) break
      reviewMode = mode
      if (mode === 'clean') {
        sheet('<h2>删除 ' + l.length + ' 本本机缓存？</h2>' +
          '<p class="explain">释放 ' + total(l) + ' MB。阅读记录和 Kindle 上的原书都会保留。</p>' +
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
                (kindle(r) ? label(r) : '等待连接') +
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
        toast(failed.get(r.key) || (active === r.key ? '正在从 Kindle 下载' : '已加入队列'))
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
      if (r) enqueue([r], false)
      toast('已加入缓存队列')
      break
    case 'drop':
      if (!r) break
      if (screen !== 'tasks') close()
      options.jobs = options.jobs.filter((k) => k !== r.key)
      if (!options.jobs.length) options.paused = false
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
  if (choosing || app.inert || !panel.inert || !reading || openPending) return false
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
