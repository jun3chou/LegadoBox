let pullVariantIdx = 0
let pullCycleTimer = 0
let pullCycleIntervalMs = 0
let pullWaitTimer = 0
let pullResetTimer = 0
let pendingPull = null
let pullCleanup = 0
function renderPullKindle(slot, idx, mode = 'normal', animateSwap = false) {
  const holder = slot?.querySelector('.pullKindle')
  if (!holder) return
  const v = PULL_KINDLE_VARIANTS[((idx % PULL_KINDLE_VARIANTS.length) + PULL_KINDLE_VARIANTS.length) % PULL_KINDLE_VARIANTS.length]
  const doneOverlay = mode === 'done'
    ? '<rect x="' + v.screen.x + '" y="' + v.screen.y + '" width="' + v.screen.w + '" height="' + v.screen.h + '" rx="' + v.screen.rx + '" fill="var(--green)"/>' +
      '<path d="' + v.check + '" stroke="#ffffff" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" fill="none"/>'
    : ''
  holder.innerHTML = '<svg class="pullKindleSvg" viewBox="0 0 24 24" data-variant="' + v.id + '" aria-hidden="true">' + v.body + doneOverlay + '</svg>'
  if (animateSwap) {
    holder.classList.remove('is-swap')
    void holder.offsetWidth
    holder.classList.add('is-swap')
  } else {
    holder.classList.remove('is-swap')
  }
}
function stopPullCycle() {
  if (pullCycleTimer) {
    clearInterval(pullCycleTimer)
    pullCycleTimer = 0
  }
  pullCycleIntervalMs = 0
}
function startPullCycle(slot, intervalMs) {
  const effective = navReducedMotion.matches ? 650 : intervalMs
  if (pullCycleTimer && pullCycleIntervalMs === effective) return
  stopPullCycle()
  pullCycleIntervalMs = effective
  pullCycleTimer = setInterval(() => {
    if (!slot?.isConnected || slot.classList.contains('done')) return
    pullVariantIdx = (pullVariantIdx + 1) % PULL_KINDLE_VARIANTS.length
    renderPullKindle(slot, pullVariantIdx, 'normal', !navReducedMotion.matches)
  }, effective)
}
function resetPullVisual(stage, content, slot) {
  stopPullCycle()
  stage?.style.removeProperty('--pull-y')
  if (content) {
    content.style.transition = ''
    content.style.transform = ''
  }
  if (slot) {
    slot.classList.remove('running', 'done', 'is-ready', 'is-wobbling')
    slot.style.transition = ''
    slot.style.opacity = '0'
    renderPullKindle(slot, pullVariantIdx, 'normal', false)
    const txt = slot.querySelector('.pullText')
    if (txt) txt.textContent = '下拉同步'
  }
}
function settlePullBack(stage, content, slot) {
  stopPullCycle()
  if (stage) stage.style.setProperty('--pull-y', '0px')
  if (content) {
    content.style.transition = 'transform ' + PULL_EASE
    content.style.transform = 'translate3d(0,0,0)'
  }
  if (slot) {
    slot.classList.remove('is-wobbling', 'is-ready', 'running')
    slot.style.transition = 'opacity 180ms ease'
    slot.style.opacity = '0'
  }
  clearTimeout(pullCleanup)
  pullCleanup = setTimeout(() => {
    pullCleanup = 0
    resetPullVisual(stage, content, slot)
  }, 280)
}
function cancelPullImmediate() {
  stopPullCycle()
  clearTimeout(pullCleanup)
  clearTimeout(pullWaitTimer)
  clearTimeout(pullResetTimer)
  pullCleanup = pullWaitTimer = pullResetTimer = 0
  pendingPull = null
  for (const stage of document.querySelectorAll('.pullStage')) {
    resetPullVisual(stage, stage.querySelector('.pullContent'), stage.querySelector('.pullSlot'))
  }
}
function endPull(op, ok = false) {
  if (!pendingPull || (op && pendingPull.op !== op)) return
  const { stage, content, slot, startedAt } = pendingPull
  clearTimeout(pullCleanup)
  clearTimeout(pullWaitTimer)
  clearTimeout(pullResetTimer)
  const wait = Math.max(0, 480 - (Date.now() - startedAt))
  pullWaitTimer = setTimeout(() => {
    pullWaitTimer = 0
    stopPullCycle()
    if (ok && slot?.isConnected) {
      slot.classList.remove('running', 'is-wobbling', 'is-ready')
      slot.classList.add('done')
      renderPullKindle(slot, pullVariantIdx, 'done', false)
      const txt = slot.querySelector('.pullText')
      if (txt) txt.textContent = '已同步'
      slot.style.opacity = '1'
      pullCleanup = setTimeout(() => {
        pullCleanup = 0
        pendingPull = null
        settlePullBack(stage, content, slot)
        pullResetTimer = setTimeout(() => {
          pullResetTimer = 0
          if (slot?.isConnected) {
            slot.classList.remove('done')
            renderPullKindle(slot, pullVariantIdx, 'normal', false)
          }
        }, 300)
      }, 650)
    } else {
      pendingPull = null
      settlePullBack(stage, content, slot)
    }
  }, wait)
}
function bindPull(surface, list, op, stage = surface) {
  const slot = stage.querySelector('.pullSlot')
  const content = stage.querySelector('.pullContent')
  renderPullKindle(slot, pullVariantIdx, 'normal', false)
  let start, dragging = false, ready = false
  const allowed = () => reading && panel.inert && !openPending && !pendingPull && !choosing && !search
  function cancelDrag(animate = false) {
    start = null
    if (dragging) {
      if (animate) settlePullBack(stage, content, slot)
      else resetPullVisual(stage, content, slot)
    }
    dragging = false
    ready = false
  }
  surface.addEventListener('touchstart', event => {
    if (pullCleanup && !pendingPull) {
      clearTimeout(pullCleanup)
      pullCleanup = 0
      resetPullVisual(stage, content, slot)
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
    if (!dragging && (rawY < 0 || x > Math.abs(rawY))) return cancelDrag(false)
    if (!dragging && !(rawY > 8 && rawY > x * 1.25)) return
    event.preventDefault()
    cancelHold()
    if (!dragging) {
      dragging = true
      clearTimeout(pullCleanup)
      clearTimeout(pullResetTimer)
      pullCleanup = pullResetTimer = 0
      slot.classList.remove('running', 'done')
      renderPullKindle(slot, pullVariantIdx, 'normal', false)
      slot.querySelector('.pullText').textContent = '下拉同步'
      slot.style.transition = 'none'
      content.style.transition = 'none'
    }
    const dy = Math.min(PULL_MAX_Y, Math.max(0, rawY - 8) * 0.48)
    const fraction = Math.max(0, Math.min(dy / PULL_THRESHOLD, 1))
    stage.style.setProperty('--pull-y', dy > 0.5 ? dy.toFixed(1) + 'px' : '0px')
    content.style.transform = 'translate3d(0,' + (dy > 0.5 ? dy.toFixed(1) : '0') + 'px,0)'
    slot.style.opacity = dy > 2 ? String(Math.min(1, fraction * 1.15)) : '0'
    slot.classList.toggle('is-wobbling', dy > 4)
    const armed = dy >= PULL_THRESHOLD
    slot.classList.toggle('is-ready', armed)
    if (dy > 4) startPullCycle(slot, armed ? 320 : 380)
    else stopPullCycle()
    if (ready !== armed) {
      ready = armed
      slot.querySelector('.pullText').textContent = ready ? '松手同步' : '下拉同步'
    }
  }, { passive: false })
  surface.addEventListener('touchcancel', () => cancelDrag(true), { passive: true })
  surface.addEventListener('touchend', () => {
    if (dragging) blockedUntil = performance.now() + 200
    if (!ready || !surface.isConnected || !allowed()) return cancelDrag(true)
    start = null
    dragging = false
    ready = false
    pendingPull = { op, stage, content, slot, startedAt: Date.now() }
    slot.classList.remove('done', 'is-ready')
    slot.classList.add('running', 'is-wobbling')
    slot.style.transition = 'opacity 140ms ease'
    slot.style.opacity = '1'
    slot.querySelector('.pullText').textContent = '正在同步'
    stage.style.setProperty('--pull-y', PULL_HOLD_Y + 'px')
    content.style.transition = 'transform ' + PULL_EASE
    content.style.transform = 'translate3d(0,' + PULL_HOLD_Y + 'px,0)'
    startPullCycle(slot, 320)
    readingOrder = null
    seenCovers.clear()
    send('refresh')
  }, { passive: true })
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
