// Run before app.js reads the initial snapshot, including on a second device.
(() => {
  const stamp = document.currentScript.dataset.scenario;
  try {
    if (localStorage.getItem('boxSimScenario') === stamp) return;
    for (const k of ['kd_ui_snap_v1:' + location.host, 'kd_release_notes_v1_box', 'kd_release_notes_v1_legado']) {
      localStorage.removeItem(k);
    }
    localStorage.setItem('boxSimScenario', stamp);
  } catch (_) {}
})();
