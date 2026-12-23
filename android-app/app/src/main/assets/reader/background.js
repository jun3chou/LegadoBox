// A single local wallpaper, independent of typography, pagination and sync.
window.installReaderBackground = ({ state, bridge, savePreferences, showToast, invalidateSnapshot }) => {
  const $ = id => document.getElementById(id);
  const app = $('readerApp'), thumb = $('backgroundThumb');
  let image = $('backgroundImage'), loading = null, visibleSource = 'none', previewFrame = 0;
  const editor = $('backgroundEditor'), frame = $('backgroundFrame'), draftImage = $('backgroundDraft');
  const choices = Array.from($('panelBackground').querySelectorAll('[data-background]'));
  const photoButton = thumb.parentElement;
  const names = { none: '无', sample: '远山', photo: '我的图片' };
  const bound = (v, min, max, fallback) => Number.isFinite(v) ? Math.min(max, Math.max(min, v)) : fallback;
  const crop = (v = {}) => ({
    x: bound(v?.x, 0, 1, .5), y: bound(v?.y, 0, 1, .5), zoom: bound(v?.zoom, 100, 300, 100)
  });
  let config, photoUrl = '', draft = null, drag = null, choosing = false;
  const sourceUrl = source => source === 'sample' ? 'mountains.webp' : photoUrl;
  const privateUrl = preview => (preview ? 'background-preview.jpg?' : 'background.jpg?') + Date.now();

  function restore(hasPhoto) {
    if (hasPhoto) photoUrl = privateUrl(false);
    const saved = state.settings.background;
    config = state.settings.background = {
      source: saved?.source === 'sample' || (saved?.source === 'photo' && photoUrl) ? saved.source : 'none',
      alpha: bound(saved?.alpha, 0, 100, 24),
      blur: bound(saved?.blur, 0, 20, 0),
      sample: crop(saved?.sample), photo: crop(saved?.photo)
    };
    render();
  }

  // Set both the cover alignment and the zoom origin to the same normalized
  // point. The crop then adapts to a rotated viewport without another bitmap.
  function position(img, value) {
    img.style.objectPosition = value.x * 100 + '% ' + value.y * 100 + '%';
    img.style.width = img.style.height = value.zoom + '%';
    img.style.left = (100 - value.zoom) * value.x + '%';
    img.style.top = (100 - value.zoom) * value.y + '%';
  }

  function range(id, value, enabled = true) {
    const input = $(id);
    if (input.valueAsNumber !== value) input.value = value;
    input.style.setProperty('--fill', (value - input.min) / (input.max - input.min) * 100 + '%');
    input.disabled = !enabled;
    input.nextElementSibling.textContent = value + (id === 'backgroundBlur' ? ' px' : '%');
  }

  function preview() {
    const enabled = config.source !== 'none';
    if (!loading) paint(enabled);
    range('backgroundAlpha', enabled ? config.alpha : 0, enabled);
    range('backgroundBlur', enabled ? config.blur : 0, enabled);
  }

  function paint(enabled) {
    $('readerBackground').hidden = !enabled || !config.alpha;
    app.classList.toggle('has-background', enabled && config.alpha > 0);
    if (enabled) {
      $('readerBackground').style.opacity = config.alpha / 100;
      $('readerBackground').style.filter = config.blur ? 'blur(' + config.blur + 'px)' : '';
    }
  }

  // Keep the displayed element alive until the new image is decoded. A stale
  // success, error or timeout cannot change the selection or undo a newer crop.
  function selectImage(source) {
    const url = source === 'none' ? '' : sourceUrl(source);
    if (loading && loading.url === url) return;
    if (loading) {
      clearTimeout(loading.timer);
      loading.img.removeAttribute('src');
      loading = null;
    }
    if (!url) {
      visibleSource = 'none';
      image.removeAttribute('src');
      return;
    }
    if (image.getAttribute('src') === url) {
      position(image, config[source]);
      return;
    }
    const img = new Image();
    img.decoding = 'async';
    const fail = () => {
      if (loading?.img !== img) return;
      clearTimeout(loading.timer);
      loading = null;
      // A replacement may already have overwritten the saved file.
      if (source === 'photo') photoUrl = '';
      config.source = visibleSource === source ? 'none' : visibleSource;
      commit();
      showToast('背景图读取失败，请重新选择', 'err');
    };
    loading = { url, img, timer: setTimeout(fail, 8000) };
    const ready = () => {
      if (loading?.img !== img) return;
      clearTimeout(loading.timer);
      loading = null;
      position(img, config[source]);
      img.id = 'backgroundImage';
      img.alt = '';
      image.replaceWith(img);
      image = img;
      visibleSource = source;
      paint(true);
      invalidateSnapshot();
    };
    img.onerror = fail;
    img.onload = () => {
      if (typeof img.decode === 'function') img.decode().then(ready, fail);
      else ready();
    };
    img.src = url;
  }

  function render() {
    const { source } = config;
    $('backgroundName').textContent = names[source];
    for (const button of choices) button.setAttribute('aria-pressed', String(button.dataset.background === source));
    thumb.hidden = !photoUrl;
    photoButton.querySelector('svg').toggleAttribute('hidden', !!photoUrl);
    photoButton.querySelector('span').textContent = photoUrl ? names.photo : '从相册选';
    if (!photoUrl) thumb.removeAttribute('src');
    else if (thumb.getAttribute('src') !== photoUrl) thumb.src = photoUrl;
    $('backgroundReplace').hidden = $('backgroundRemove').hidden = source !== 'photo';
    $('backgroundCrop').disabled = source === 'none';
    $('backgroundCrop').querySelector('span').textContent = source === 'photo' ? '裁剪' : '裁剪与位置';
    selectImage(source);
    preview();
  }

  function commit() {
    render();
    invalidateSnapshot();
    savePreferences();
  }

  for (const key of ['alpha', 'blur']) {
    const input = $(key === 'alpha' ? 'backgroundAlpha' : 'backgroundBlur');
    input.oninput = () => {
      config[key] = input.valueAsNumber;
      if (!previewFrame) previewFrame = requestAnimationFrame(() => { previewFrame = 0; preview(); });
    };
    input.onchange = commit;
  }

  function choosePhoto() {
    if (choosing) return;
    if (!bridge?.chooseBackgroundPhoto) return showToast('无法打开相册', 'err');
    choosing = true;
    try { bridge.chooseBackgroundPhoto(); }
    catch (_) { choosing = false; showToast('无法打开相册', 'err'); }
  }

  for (const button of choices) {
    button.onclick = () => {
      const source = button.dataset.background;
      if (source === 'photo' && !photoUrl) return choosePhoto();
      if (config.source === source) return;
      config.source = source;
      if (!config.alpha && source !== 'none') config.alpha = 24;
      commit();
    };
  }
  $('backgroundReplace').onclick = choosePhoto;
  $('backgroundRemove').onclick = () => {
    if (!bridge.removeBackgroundPhoto()) return showToast('移除失败', 'err');
    photoUrl = '';
    config.photo = crop();
    config.source = 'none';
    commit();
  };

  function beginCrop(pending) {
    const source = pending ? 'photo' : config.source;
    draft = { source, pending, ...crop(pending ? null : config[source]) };
    $('cropApply').disabled = true;
    draftImage.src = pending ? privateUrl(true) : sourceUrl(source);
    position(draftImage, draft);
    range('backgroundZoom', draft.zoom);
    $('bottomHud').inert = true;
    editor.hidden = false;
  }

  function finishCrop(apply) {
    if (!draft) return false;
    if (draft.pending) {
      const ok = bridge.finishBackgroundPhoto(apply);
      if (apply && !ok) {
        showToast('保存失败，请重新选图', 'err');
        return true;
      }
      if (apply) photoUrl = privateUrl(false);
    }
    if (apply) {
      config.source = draft.source;
      config[draft.source] = crop(draft);
      if (!config.alpha) config.alpha = 24;
      commit();
    }
    editor.hidden = true;
    draftImage.removeAttribute('src');
    $('bottomHud').inert = !state.hudOpen;
    draft = drag = null;
    return true;
  }

  window.onReaderPhoto = result => {
    choosing = false;
    if (result === 'cancel') return;
    if (result !== 'ready') return showToast('无法读取图片，请换一张试试', 'err');
    if (!state.hudOpen || state.hudPanelOpen !== 'background' || draft) {
      bridge.finishBackgroundPhoto(false);
      return;
    }
    beginCrop(true);
  };
  draftImage.onload = () => { $('cropApply').disabled = false; };
  draftImage.onerror = () => {
    if (finishCrop(false)) showToast('图片预览失败', 'err');
  };
  $('backgroundCrop').onclick = () => beginCrop(false);
  $('cropApply').onclick = () => finishCrop(true);
  $('cropCancel').onclick = () => finishCrop(false);
  $('backgroundZoom').oninput = e => {
    draft.zoom = e.target.valueAsNumber;
    range('backgroundZoom', draft.zoom);
    position(draftImage, draft);
  };

  frame.onpointerdown = e => {
    if (!e.isPrimary || !draftImage.naturalWidth) return;
    frame.setPointerCapture(e.pointerId);
    const w = frame.clientWidth, h = frame.clientHeight;
    const scale = Math.max(w / draftImage.naturalWidth, h / draftImage.naturalHeight) * draft.zoom / 100;
    drag = { x: e.clientX, y: e.clientY, left: draft.x, top: draft.y,
      dx: draftImage.naturalWidth * scale - w, dy: draftImage.naturalHeight * scale - h };
  };
  frame.onpointermove = e => {
    if (!drag || !e.isPrimary) return;
    if (drag.dx > .5) draft.x = bound(drag.left - (e.clientX - drag.x) / drag.dx, 0, 1, .5);
    if (drag.dy > .5) draft.y = bound(drag.top - (e.clientY - drag.y) / drag.dy, 0, 1, .5);
    position(draftImage, draft);
  };
  frame.onlostpointercapture = () => { drag = null; };

  function paperKey() {
    if (loading || !config?.alpha || visibleSource === 'none') return '';
    const { theme, paper } = document.documentElement.dataset;
    return JSON.stringify([theme, paper, image.getAttribute('src'), config[visibleSource],
      config.alpha, config.blur, window.innerWidth, window.innerHeight, window.devicePixelRatio]);
  }

  return { restore, paperKey, busy: () => !!loading, reset: () => restore(false), cancelCrop: () => finishCrop(false) };
};
