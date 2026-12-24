// Run before app.js reads the initial snapshot, including on a second device.
(() => {
  const stamp = document.currentScript.dataset.scenario;
  const sample = document.currentScript.dataset.sample;
  try {
    if (localStorage.getItem('boxSimScenario') === stamp) return;
    for (const k of ['kd_ui_snap_v1:' + location.host, 'kd_release_notes_v1_box', 'kd_release_notes_v1_legado']) {
      localStorage.removeItem(k);
    }
    if (localStorage.getItem('boxSimSample') !== sample) {
      localStorage.setItem('boxSimSample', sample);
      localStorage.setItem('kd_zlib_history', JSON.stringify(['山海', '星', '旅行', '海', '程夏', '山']));
    }
    localStorage.setItem('boxSimScenario', stamp);
  } catch (_) {}
})();
