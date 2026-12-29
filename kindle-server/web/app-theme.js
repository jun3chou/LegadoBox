const ICON_SUN = '<circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M2 12h2M20 12h2M6.34 17.66l-1.41 1.41M19.07 4.93l-1.41 1.41"/>';
const ICON_MOON = '<path d="M21 12.79A9 9 0 1 1 11.21 3 7 7 0 0 0 21 12.79z"/>';
const ICON_AUTO = '<circle cx="12" cy="12" r="9"/><path d="M12 3v18"/><path d="M12 3a9 9 0 0 1 0 18z" fill="currentColor"/>';

let _themeVtSeq = 0;
let _themeBridgeTimer = null;
let _themeFadeTimer = null;
let _themeSafetyTimer = null;

function resolveThemePref(pref) {
  const sysDark = window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches;
  return pref === 'auto' ? (sysDark ? 'dark' : 'light') : pref;
}

function syncCompanionTheme(resolved) {
  const cb = getCompanionBridge();
  if (cb && typeof cb.syncTheme === 'function') {
    try { cb.syncTheme(resolved); } catch {}
  }
}

function applyTheme({ deferBridge = false } = {}) {
  const resolved = resolveThemePref(S.themePref);
  document.documentElement.setAttribute('data-theme', resolved);
  document.documentElement.style.colorScheme = resolved === 'dark' ? 'dark' : 'light';
  document.getElementById('metaTheme').setAttribute('content', resolved === 'dark' ? '#0b0c0e' : '#ffffff');
  document.getElementById('metaColorScheme').setAttribute('content', resolved === 'dark' ? 'dark' : 'only light');
  document.getElementById('metaStatusBar').setAttribute('content', resolved === 'dark' ? 'black-translucent' : 'default');
  const icon = S.themePref === 'auto' ? ICON_AUTO : (S.themePref === 'dark' ? ICON_MOON : ICON_SUN);
  const themeIcon = document.getElementById('themeIcon');
  if (themeIcon) themeIcon.innerHTML = icon;
  const themeBtn = document.getElementById('themeBtn');
  if (themeBtn) themeBtn.title = S.themePref === 'auto' ? '主题：自动' : (S.themePref === 'dark' ? '主题：深色模式' : '主题：浅色模式');
  document.querySelectorAll('#menuThemeSeg button[data-theme-pref]').forEach((btn) => {
    const active = btn.dataset.themePref === S.themePref;
    btn.classList.toggle('is-active', active);
    btn.setAttribute('aria-pressed', active ? 'true' : 'false');
  });
  if (!deferBridge) syncCompanionTheme(resolved);
  return resolved;
}

function getThemeOrigin(pref, e) {
  if (e && typeof e.clientX === 'number' && typeof e.clientY === 'number' && (e.clientX > 0 || e.clientY > 0)) {
    return { x: e.clientX, y: e.clientY };
  }
  const btn = document.querySelector(`#menuThemeSeg button[data-theme-pref="${pref}"]`) || document.getElementById('connBtn');
  if (btn && typeof btn.getBoundingClientRect === 'function') {
    const r = btn.getBoundingClientRect();
    if (r.width > 0 || r.height > 0) {
      return { x: r.left + r.width / 2, y: r.top + r.height / 2 };
    }
  }
  return { x: Math.max(0, window.innerWidth - 48), y: 32 };
}

function runThemeTransition(origin, applyFn, resolved, changed) {
  const root = document.documentElement;
  const prefersReduced = window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
  clearTimeout(_themeBridgeTimer);
  clearTimeout(_themeFadeTimer);
  clearTimeout(_themeSafetyTimer);
  const seq = ++_themeVtSeq;

  if (!changed || prefersReduced) {
    root.classList.remove('is-theme-vt', 'is-theme-transitioning', 'is-theme-fade');
    applyFn();
    syncCompanionTheme(resolved);
    return;
  }

  if (typeof document.startViewTransition === 'function') {
    root.classList.remove('is-theme-fade');
    root.classList.add('is-theme-vt', 'is-theme-transitioning');
    const x = origin.x;
    const y = origin.y;
    const endRadius = Math.hypot(Math.max(x, window.innerWidth - x), Math.max(y, window.innerHeight - y));
    let vt = null;
    try {
      vt = document.startViewTransition(() => { applyFn(); });
    } catch {
      root.classList.remove('is-theme-vt', 'is-theme-transitioning');
      applyFn();
      syncCompanionTheme(resolved);
      return;
    }
    _themeBridgeTimer = setTimeout(() => {
      if (seq === _themeVtSeq) syncCompanionTheme(resolved);
    }, 160);
    const cleanup = () => {
      if (seq !== _themeVtSeq) return;
      clearTimeout(_themeSafetyTimer);
      root.classList.remove('is-theme-vt', 'is-theme-transitioning');
    };
    _themeSafetyTimer = setTimeout(cleanup, 900);
    if (vt && vt.ready && typeof vt.ready.then === 'function') {
      vt.ready.then(() => {
        if (seq !== _themeVtSeq || typeof root.animate !== 'function') return;
        const anim = root.animate(
          {
            clipPath: [
              `circle(0px at ${x}px ${y}px)`,
              `circle(${endRadius}px at ${x}px ${y}px)`,
            ],
          },
          {
            duration: 400,
            easing: 'cubic-bezier(0.22, 1, 0.36, 1)',
            pseudoElement: '::view-transition-new(root)',
          }
        );
        if (anim && anim.finished && typeof anim.finished.catch === 'function') {
          anim.finished.catch(() => {});
        }
      }).catch(() => {});
    }
    if (vt && vt.finished && typeof vt.finished.then === 'function') {
      vt.finished.then(cleanup, cleanup);
    } else {
      cleanup();
    }
    return;
  }

  root.classList.add('is-theme-fade');
  void root.offsetWidth;
  applyFn();
  syncCompanionTheme(resolved);
  _themeFadeTimer = setTimeout(() => {
    if (seq === _themeVtSeq) root.classList.remove('is-theme-fade');
  }, 280);
}

function setThemePref(pref, e) {
  if (e) e.stopPropagation();
  if (pref !== 'auto' && pref !== 'light' && pref !== 'dark') return;
  const prevResolved = document.documentElement.getAttribute('data-theme') || resolveThemePref(S.themePref);
  const nextResolved = resolveThemePref(pref);
  const origin = getThemeOrigin(pref, e);
  S.themePref = pref;
  localStorage.setItem('kd_theme', S.themePref);
  runThemeTransition(origin, () => applyTheme({ deferBridge: true }), nextResolved, prevResolved !== nextResolved);
  toast(S.themePref === 'auto' ? '已切换：自动' : (S.themePref === 'dark' ? '已切换：深色模式' : '已切换：浅色模式'));
}
function cycleTheme() {
  const order = ['auto', 'light', 'dark'];
  setThemePref(order[(order.indexOf(S.themePref) + 1) % 3]);
}
